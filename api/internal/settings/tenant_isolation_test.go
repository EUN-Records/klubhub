package settings_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/klubhub/dj/api/internal/platform/db"
	"github.com/klubhub/dj/api/internal/platform/tenantdb"
	"github.com/klubhub/dj/api/internal/settings"
)

// Each DJ gets exactly one settings row, even when their first requests arrive
// at once, and DJ B can neither see nor change DJ A's profile and calendar link.
func TestSettingsAreIsolatedPerTenant(t *testing.T) {
	ctx := context.Background()
	pool, err := db.NewPool(ctx, testPool.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	repo := settings.NewRepository(pool)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	newDJ := func() (context.Context, uuid.UUID) {
		id := uuid.New()
		_, err := testPool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'isolation test')`, id)
		must(err)
		t.Cleanup(func() {
			for _, sql := range []string{`DELETE FROM user_settings WHERE tenant_id = $1`, `DELETE FROM tenants WHERE id = $1`} {
				if _, err := testPool.Exec(ctx, sql, id); err != nil {
					t.Errorf("%s: %v", sql, err)
				}
			}
		})
		return tenantdb.ContextWithTenant(ctx, id), id
	}

	// First requests at once, several times over because it is a race.
	for range 10 {
		dj, id := newDJ()
		var wg sync.WaitGroup
		for range 4 {
			wg.Go(func() {
				if _, err := repo.GetOrCreate(dj); err != nil {
					t.Errorf("first request: %v", err)
				}
			})
		}
		wg.Wait()
		var rows int
		must(testPool.QueryRow(ctx, `SELECT count(*) FROM user_settings WHERE tenant_id = $1`, id).Scan(&rows))
		if rows != 1 {
			t.Fatalf("%d settings rows for one DJ, want 1", rows)
		}
	}

	ctxA, a := newDJ()
	ctxB, b := newDJ()
	first, err := repo.GetOrCreate(ctxA)
	must(err)
	saved, err := repo.Update(ctxA, settings.UpdateSettingsRequest{DJName: "DJ A", UpdatedAt: first.UpdatedAt})
	must(err)
	must(repo.SetCalendarToken(ctxA, "token-a"))

	if _, err := repo.Get(ctxB); !errors.Is(err, settings.ErrNotFound) {
		t.Errorf("B read A's settings: err = %v", err)
	}
	if token, err := repo.CalendarToken(ctxB); err != nil || token != "" {
		t.Errorf("B's calendar token = %q, err = %v, want none", token, err)
	}
	if _, err := repo.Update(ctxB, settings.UpdateSettingsRequest{DJName: "changed by B", UpdatedAt: saved.UpdatedAt}); !errors.Is(err, settings.ErrConflict) {
		t.Errorf("B updated A's settings: err = %v", err)
	}
	must(repo.SetCalendarToken(ctxB, "token-b"))
	_, err = pool.Exec(ctxB, `UPDATE user_settings SET tenant_id = $1`, a)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
		t.Errorf("B gave their settings to A: err = %v", err)
	}
	var foreign int
	if err := pool.QueryRow(ctxB, `SELECT count(*) FROM user_settings WHERE tenant_id <> $1`, b).Scan(&foreign); err != nil || foreign != 0 {
		t.Errorf("B sees %d rows of others, err = %v", foreign, err)
	}

	got, err := repo.Get(ctxA)
	must(err)
	if token, err := repo.CalendarToken(ctxA); err != nil || token != "token-a" || got.DJName != "DJ A" {
		t.Errorf("A's name = %q, token = %q, err = %v", got.DJName, token, err)
	}
}
