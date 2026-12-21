// Package db opens the KlubHub DJ connection pool.
//
// Tenant isolation (ADR 0008): every connection runs as klubhub_dj_app, which
// row level security applies to, and carries the tenant of the context it was
// acquired with in app.tenant_id. Repositories use the pool as usual; a query
// without a tenant fails in the database instead of returning another
// tenant's rows.
package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/klubhub/dj/api/internal/platform/tenantdb"
)

// ErrNotSingleTenant means the database does not hold exactly one tenant.
// Serving several needs a login that says which tenant a request is for.
var ErrNotSingleTenant = errors.New("db: expected exactly one tenant")

// NewPool opens the pool for a self-hosted, single-tenant install: work whose
// context carries no tenant belongs to the install's only one. Run the
// migrations first. Caller is responsible for calling Close().
func NewPool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	tenant, err := onlyTenant(ctx, databaseURL)
	if err != nil {
		return nil, err
	}
	return newPool(ctx, databaseURL, tenant)
}

// onlyTenant reads the tenant as the login user; the app role cannot.
func onlyTenant(ctx context.Context, databaseURL string) (uuid.UUID, error) {
	conn, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		return uuid.Nil, err
	}
	defer conn.Close(ctx)
	rows, _ := conn.Query(ctx, `SELECT id FROM tenants LIMIT 2`) // CollectRows returns the error
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return uuid.Nil, fmt.Errorf("db: read tenant: %w", err)
	}
	if len(ids) != 1 {
		return uuid.Nil, ErrNotSingleTenant
	}
	return ids[0], nil
}

// newPool opens the pool. fallback is the tenant for contexts that carry none;
// uuid.Nil means there is none and such queries fail.
func newPool(ctx context.Context, databaseURL string, fallback uuid.UUID) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, err
	}
	cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, `SET ROLE klubhub_dj_app`)
		return err
	}
	// Set on every acquire, so a connection never keeps the last user's tenant.
	cfg.PrepareConn = func(ctx context.Context, conn *pgx.Conn) (bool, error) {
		tenant, ok := tenantdb.TenantFromContext(ctx)
		if !ok {
			tenant = fallback
		}
		value := ""
		if tenant != uuid.Nil {
			value = tenant.String()
		}
		if _, err := conn.Exec(ctx, `SELECT set_config('app.tenant_id', $1, false)`, value); err != nil {
			return false, fmt.Errorf("db: set tenant: %w", err)
		}
		return true, nil
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := tenantdb.AssertRuntimeRole(ctx, pool); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}
