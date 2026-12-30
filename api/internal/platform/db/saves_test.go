package db_test

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/klubhub/dj/api/internal/epk"
	appdb "github.com/klubhub/dj/api/internal/platform/db"
	"github.com/klubhub/dj/api/internal/platform/migrations"
	"github.com/klubhub/dj/api/internal/release"
	"github.com/klubhub/dj/api/internal/social"
)

// tenantKeys gives the three tables a tenant and a unique key per tenant, as
// their own migrations will (ADR 0008). Drop each part when its migration lands.
const tenantKeys = `
	DROP INDEX epk_content_singleton;
	ALTER TABLE epk_content ADD COLUMN tenant_id UUID NOT NULL, ALTER COLUMN tenant_id SET DEFAULT current_setting('app.tenant_id')::uuid;
	CREATE UNIQUE INDEX epk_content_singleton ON epk_content (tenant_id);
	DROP INDEX release_checklist_templates_singleton_idx;
	ALTER TABLE release_checklist_templates ADD COLUMN tenant_id UUID NOT NULL, ALTER COLUMN tenant_id SET DEFAULT current_setting('app.tenant_id')::uuid;
	CREATE UNIQUE INDEX release_checklist_templates_singleton_idx ON release_checklist_templates (tenant_id);
	ALTER TABLE social_accounts DROP CONSTRAINT social_accounts_platform_unique;
	ALTER TABLE social_accounts ADD COLUMN tenant_id UUID NOT NULL, ALTER COLUMN tenant_id SET DEFAULT current_setting('app.tenant_id')::uuid;
	ALTER TABLE social_accounts ADD CONSTRAINT social_accounts_platform_unique UNIQUE (tenant_id, platform);`

// The single-row saves must work with today's unique keys and, after a
// rollback, with keys that include the tenant.
func TestSavesWorkWithTodaysAndTenantKeys(t *testing.T) {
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
	if err := migrations.RunMigrations(owner); err != nil {
		t.Fatal(err)
	}
	pool, err := appdb.NewPool(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	t.Run("today", func(t *testing.T) { checkSaves(t, ctx, owner, pool) })
	if _, err := owner.ExecContext(ctx, `TRUNCATE epk_content, release_checklist_templates, social_accounts CASCADE;`+tenantKeys); err != nil {
		t.Fatal(err)
	}
	pool.Reset() // the tables changed under the cached statements
	t.Run("tenant keys", func(t *testing.T) { checkSaves(t, ctx, owner, pool) })
}

func checkSaves(t *testing.T, ctx context.Context, owner *sql.DB, pool *pgxpool.Pool) {
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	epks, releases, accounts := epk.NewRepository(pool), release.NewRepository(pool), social.NewRepository(pool)
	account := func(token string, user *uuid.UUID) social.SocialAccount {
		return social.SocialAccount{Platform: "instagram", AccountName: token, IgUserID: token, AccessToken: token, Status: "connected", UserID: user}
	}

	// Several first saves at once: all succeed, on one row.
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if _, err := epks.UpsertContent(ctx, epk.UpsertEPKContentRequest{PhotoPaths: []string{"a.jpg"}}); err != nil {
				t.Errorf("epk: %v", err)
			}
			if err := releases.SaveChecklistTemplate(ctx, []string{"first"}); err != nil {
				t.Errorf("checklist: %v", err)
			}
			if _, err := accounts.UpsertAccount(ctx, account("first", nil)); err != nil {
				t.Errorf("account: %v", err)
			}
		})
	}
	wg.Wait()

	// A later save changes only what it carries.
	bio, empty := "bio", ""
	_, err := epks.UpsertContent(ctx, epk.UpsertEPKContentRequest{BioShort: &bio, BioLong: &bio})
	must(err)
	content, err := epks.UpsertContent(ctx, epk.UpsertEPKContentRequest{BioLong: &empty, SectionVisibility: map[string]bool{"bio": true}})
	must(err)
	if content.BioShort != "bio" || content.BioLong != "" || len(content.PhotoPaths) != 1 || !content.SectionVisibility["bio"] {
		t.Errorf("EPK after partial saves = %+v", content)
	}
	must(releases.SaveChecklistTemplate(ctx, []string{"second", "third"}))
	if labels, err := releases.GetChecklistTemplate(ctx); err != nil || strings.Join(labels, " ") != "second third" {
		t.Errorf("checklist template = %v, err = %v", labels, err)
	}
	before, err := accounts.GetAccount(ctx)
	must(err)
	other := uuid.New()
	after, err := accounts.UpsertAccount(ctx, account("second", &other))
	must(err)
	if after.ID != before.ID || after.AccessToken != "second" || after.AccountName != "second" || after.UserID != nil {
		t.Errorf("reconnected account = %+v, was %+v", after, before)
	}

	for _, table := range []string{"epk_content", "release_checklist_templates", "social_accounts"} {
		var n int
		if err := owner.QueryRowContext(ctx, `SELECT count(*) FROM `+table).Scan(&n); err != nil || n != 1 {
			t.Errorf("%s has %d rows, want 1, err = %v", table, n, err)
		}
	}
}
