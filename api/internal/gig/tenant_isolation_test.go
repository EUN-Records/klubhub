package gig_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/klubhub/dj/api/internal/gig"
	"github.com/klubhub/dj/api/internal/platform/tenantdb"
)

// DJ B must not see, change or link to DJ A's gigs, even knowing their ids.
func TestIntegration_GigsAreIsolatedPerTenant(t *testing.T) {
	if testPool == nil {
		t.Skip("postgres unavailable")
	}
	ctx := context.Background()
	owner := func(sql string, args ...any) {
		t.Helper()
		if _, err := testDB.ExecContext(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	tenants := [2]uuid.UUID{uuid.New(), uuid.New()}
	for _, id := range tenants {
		owner(`INSERT INTO tenants (id, name) VALUES ($1, 'isolation test')`, id)
	}
	venueID := uuid.New()
	owner(`INSERT INTO venues (id, name) VALUES ($1, 'Isolation Club')`, venueID)
	t.Cleanup(func() {
		for _, id := range tenants {
			owner(`DELETE FROM gigs WHERE tenant_id = $1`, id)
			owner(`DELETE FROM tenants WHERE id = $1`, id)
		}
		owner(`DELETE FROM venues WHERE id = $1`, venueID)
	})
	ctxA := tenantdb.ContextWithTenant(ctx, tenants[0])
	ctxB := tenantdb.ContextWithTenant(ctx, tenants[1])
	repo := gig.NewRepository(testPool)

	a, err := repo.Create(ctxA, &gig.GigCreate{Date: time.Now(), Venue: "Isolation A"})
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.LinkVenue(ctxA, a.ID, venueID, true); err != nil {
		t.Fatal(err)
	}

	if _, err := repo.GetByID(ctxB, a.ID); !errors.Is(err, gig.ErrNotFound) {
		t.Errorf("B read A's gig: err = %v", err)
	}
	if got, err := repo.List(ctxB, gig.GigFilter{}); err != nil || len(got) != 0 {
		t.Errorf("B listed %d gigs, err = %v", len(got), err)
	}
	if got, err := repo.Autocomplete(ctxB, "isolation", 10); err != nil || len(got) != 0 {
		t.Errorf("B autocompleted %d gigs, err = %v", len(got), err)
	}
	if got, err := repo.LinkedVenues(ctxB, a.ID); err != nil || len(got) != 0 {
		t.Errorf("B read %d of A's gig venues, err = %v", len(got), err)
	}
	notes := "changed by B"
	if _, err := repo.Update(ctxB, a.ID, &gig.GigUpdate{Notes: &notes, UpdatedAt: a.UpdatedAt}); !errors.Is(err, gig.ErrNotFound) {
		t.Errorf("B updated A's gig: err = %v", err)
	}
	if err := repo.SoftDelete(ctxB, a.ID); !errors.Is(err, gig.ErrNotFound) {
		t.Errorf("B deleted A's gig: err = %v", err)
	}
	if err := repo.LinkVenue(ctxB, a.ID, venueID, false); err == nil {
		t.Error("B linked a venue to A's gig")
	}
	if _, err := testPool.Exec(ctxB, `INSERT INTO gigs (date, tenant_id) VALUES (now(), $1)`, tenants[0]); err == nil {
		t.Error("B created a gig owned by A")
	}

	got, err := repo.GetByID(ctxA, a.ID)
	if err != nil {
		t.Fatalf("A lost their gig: %v", err)
	}
	if got.Notes != "" || !got.UpdatedAt.Equal(a.UpdatedAt) {
		t.Errorf("A's gig changed: %+v", got)
	}
}
