package epk_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/klubhub/dj/api/internal/epk"
	appdb "github.com/klubhub/dj/api/internal/platform/db"
	"github.com/klubhub/dj/api/internal/platform/migrations"
	"github.com/klubhub/dj/api/internal/platform/tenantdb"
)

// Each DJ has one press kit and their own exports. DJ B must not see, change
// or delete DJ A's, even knowing the ids.
func TestPressKitsAreIsolatedPerTenant(t *testing.T) {
	if testing.Short() || os.Getenv("SKIP_INTEGRATION") == "1" {
		t.Skip("integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	container, err := tcpostgres.Run(ctx, "postgres:16-alpine",
		testcontainers.WithWaitStrategy(wait.ForLog("database system is ready to accept connections").
			WithOccurrence(2).WithStartupTimeout(60*time.Second)))
	if err != nil {
		t.Skip("postgres unavailable:", err)
	}
	defer container.Terminate(context.Background())
	url, err := container.ConnectionString(ctx, "sslmode=disable")
	must(err)
	owner, err := sql.Open("pgx", url)
	must(err)
	defer owner.Close()
	must(migrations.RunMigrations(owner))
	pool, err := appdb.NewPool(ctx, url)
	must(err)
	defer pool.Close()
	repo := epk.NewRepository(pool)

	newDJ := func(bio string) (context.Context, uuid.UUID, *epk.EPKContent, *epk.EPKExport) {
		id := uuid.New()
		_, err := owner.ExecContext(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2)`, id, bio)
		must(err)
		dj := tenantdb.ContextWithTenant(ctx, id)
		if got, err := repo.GetContent(dj); err != nil || got != nil {
			t.Errorf("%s starts with press kit %+v, err = %v", bio, got, err)
		}
		content, err := repo.UpsertContent(dj, epk.UpsertEPKContentRequest{BioShort: &bio, PhotoPaths: []string{bio + ".jpg"}})
		must(err)
		export, err := repo.InsertExport(dj, bio+".pdf")
		must(err)
		return dj, id, content, export
	}
	ctxA, tenantA, contentA, exportA := newDJ("DJ A")
	ctxB, tenantB, contentB, exportB := newDJ("DJ B")

	changed := "changed by B"
	_, err = repo.UpsertContent(ctxB, epk.UpsertEPKContentRequest{BioLong: &changed})
	must(err)
	if got, err := repo.GetContent(ctxB); err != nil || got.ID != contentB.ID || got.BioShort != "DJ B" || got.BioLong != changed {
		t.Errorf("B's press kit = %+v, err = %v", got, err)
	}
	if err := repo.DeleteExport(ctxB, exportA.ID); !errors.Is(err, epk.ErrNotFound) {
		t.Errorf("B deleted A's export: err = %v, want ErrNotFound", err)
	}
	if got, err := repo.ListExports(ctxB); err != nil || len(got) != 1 || got[0].ID != exportB.ID {
		t.Errorf("B listed exports %+v, err = %v", got, err)
	}

	wantPgError := func(what, code, constraint, sql string, args ...any) {
		t.Helper()
		_, err := pool.Exec(ctxB, sql, args...)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != code || pgErr.ConstraintName != constraint {
			t.Errorf("%s: err = %v, want %s %s", what, err, code, constraint)
		}
	}
	wantPgError("B's second press kit", "23505", "epk_content_singleton", `INSERT INTO epk_content DEFAULT VALUES`)
	for _, table := range []string{"epk_content", "epk_exports"} {
		wantPgError(table+": B gave a row to A", "42501", "", `UPDATE `+table+` SET tenant_id = $1`, tenantA)
		var foreign int
		if err := pool.QueryRow(ctxB, `SELECT count(*) FROM `+table+` WHERE tenant_id <> $1`, tenantB).Scan(&foreign); err != nil || foreign != 0 {
			t.Errorf("%s: B sees %d rows of others, err = %v", table, foreign, err)
		}
	}

	if got, err := repo.GetContent(ctxA); err != nil || !reflect.DeepEqual(got, contentA) {
		t.Errorf("A's press kit = %+v, want %+v, err = %v", got, contentA, err)
	}
	if got, err := repo.ListExports(ctxA); err != nil || len(got) != 1 || got[0].ID != exportA.ID {
		t.Errorf("A's exports = %+v, err = %v", got, err)
	}
}
