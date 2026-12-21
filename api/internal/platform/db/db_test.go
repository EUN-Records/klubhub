package db

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/klubhub/dj/api/internal/platform/migrations"
	"github.com/klubhub/dj/api/internal/platform/tenantdb"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

func TestPoolTenantScope(t *testing.T) {
	if testing.Short() || os.Getenv("SKIP_INTEGRATION") == "1" {
		t.Skip("integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	container, err := tcpostgres.Run(ctx, "postgres:16-alpine",
		testcontainers.WithWaitStrategy(wait.ForLog("database system is ready to accept connections").
			WithOccurrence(2).WithStartupTimeout(60*time.Second)))
	if err != nil {
		t.Skip("postgres unavailable:", err)
	}
	defer container.Terminate(context.Background())
	url, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	owner, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	// Twice: every boot runs it again.
	for range 2 {
		if err := migrations.RunMigrations(owner); err != nil {
			t.Fatal(err)
		}
	}

	// Every table with a tenant_id must have row level security and the policy.
	var open string
	if err := owner.QueryRowContext(ctx, `
		SELECT coalesce(string_agg(c.relname, ', '), '') FROM pg_class c
		JOIN pg_attribute a ON a.attrelid = c.oid AND a.attname = 'tenant_id' AND NOT a.attisdropped
		WHERE c.relkind = 'r' AND NOT (c.relrowsecurity AND EXISTS (
			SELECT 1 FROM pg_policy p WHERE p.polrelid = c.oid AND p.polname = 'tenant_isolation'))`).Scan(&open); err != nil || open != "" {
		t.Fatalf("tables without tenant isolation: %q, err = %v", open, err)
	}

	const insertGig = `INSERT INTO gigs (date) VALUES (now())`

	// Single tenant: a context without a tenant uses the install's own.
	single, err := NewPool(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := single.Exec(ctx, insertGig); err != nil {
		t.Fatalf("single-tenant insert: %v", err)
	}
	if _, err := single.Exec(ctx, `SELECT * FROM tenants`); err == nil {
		t.Error("the app role can read the tenants table")
	}
	single.Close()

	// After ./klubhub rollback, an older version writes as the login user.
	older, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := older.Exec(ctx, insertGig); err != nil {
		t.Errorf("an older version cannot create gigs: %v", err)
	}
	older.Close(ctx)

	// Shared: no fallback. One connection, so each step reuses the last one's.
	shared, err := newPool(ctx, url+"&pool_max_conns=1", uuid.Nil)
	if err != nil {
		t.Fatal(err)
	}
	defer shared.Close()
	other := uuid.New()
	if _, err := owner.ExecContext(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'other')`, other); err != nil {
		t.Fatal(err)
	}
	if _, err := shared.Exec(tenantdb.ContextWithTenant(ctx, other), insertGig); err != nil {
		t.Fatalf("insert as other: %v", err)
	}
	var n int
	if err := shared.QueryRow(tenantdb.ContextWithTenant(ctx, other), `SELECT count(*) FROM gigs`).Scan(&n); err != nil || n != 1 {
		t.Errorf("other sees %d gigs, want 1, err = %v", n, err)
	}
	if err := shared.QueryRow(ctx, `SELECT count(*) FROM gigs`).Scan(&n); err == nil {
		t.Errorf("a query without a tenant returned %d gigs", n)
	}
	if _, err := shared.Exec(ctx, insertGig); err == nil {
		t.Error("an insert without a tenant succeeded")
	}
	if err := owner.QueryRowContext(ctx, `SELECT count(*) FROM gigs`).Scan(&n); err != nil || n != 3 {
		t.Errorf("owner sees %d gigs, want 3, err = %v", n, err)
	}

	if _, err := NewPool(ctx, url); !errors.Is(err, ErrNotSingleTenant) {
		t.Errorf("NewPool with two tenants: err = %v", err)
	}
}
