package tracklist

import (
	"context"
	"database/sql"
	"flag"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	appdb "github.com/klubhub/dj/api/internal/platform/db"
	"github.com/klubhub/dj/api/internal/platform/migrations"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

// testPool is a pool on a disposable, fully migrated Postgres. It stays nil
// under -short / SKIP_INTEGRATION=1 or when no container runtime is
// available; integration tests skip themselves in that case (same pattern as
// internal/finance and internal/rider).
var testPool *pgxpool.Pool

// testDB is the same database as the owner, for rows the app role cannot touch.
var testDB *sql.DB

func TestMain(m *testing.M) {
	flag.Parse()
	if os.Getenv("SKIP_INTEGRATION") == "1" || testing.Short() {
		os.Exit(m.Run())
	}

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	container, err := tcpostgres.RunContainer(ctx,
		testcontainers.WithImage("postgres:16-alpine"),
		tcpostgres.WithDatabase("klubhub_test"),
		tcpostgres.WithUsername("klubhub"),
		tcpostgres.WithPassword("test"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(60*time.Second),
		),
	)
	if err != nil {
		println("testcontainers: cannot start postgres, skipping integration:", err.Error())
		os.Exit(m.Run())
	}

	connStr, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		_ = container.Terminate(ctx)
		println("testcontainers: connection string:", err.Error())
		os.Exit(1)
	}
	db, err := sql.Open("pgx", connStr)
	if err != nil {
		_ = container.Terminate(ctx)
		println("sql.Open:", err.Error())
		os.Exit(1)
	}
	if err := migrations.RunMigrations(db); err != nil {
		_ = db.Close()
		_ = container.Terminate(ctx)
		println("RunMigrations:", err.Error())
		os.Exit(1)
	}
	testDB = db

	testPool, err = appdb.NewPool(ctx, connStr)
	if err != nil {
		_ = container.Terminate(ctx)
		println("db.NewPool:", err.Error())
		os.Exit(1)
	}

	code := m.Run()
	testPool.Close()
	_ = testDB.Close()
	_ = container.Terminate(context.Background())
	os.Exit(code)
}
