package gig_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/klubhub/dj/api/internal/contact"
	"github.com/klubhub/dj/api/internal/gig"
	"github.com/klubhub/dj/api/internal/platform/tenantdb"
	"github.com/klubhub/dj/api/internal/venue"
)

// twoTenants creates DJs A and B, removed again after the test.
func twoTenants(t *testing.T) (ctxA, ctxB context.Context, a uuid.UUID) {
	t.Helper()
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
	t.Cleanup(func() {
		for _, id := range tenants {
			owner(`DELETE FROM gigs WHERE tenant_id = $1`, id)
			owner(`DELETE FROM contacts WHERE tenant_id = $1`, id)
			owner(`DELETE FROM venues WHERE tenant_id = $1`, id)
			owner(`DELETE FROM tenants WHERE id = $1`, id)
		}
	})
	return tenantdb.ContextWithTenant(ctx, tenants[0]), tenantdb.ContextWithTenant(ctx, tenants[1]), tenants[0]
}

// DJ B must not see, change or link to DJ A's gigs, even knowing their ids.
func TestIntegration_GigsAreIsolatedPerTenant(t *testing.T) {
	ctxA, ctxB, tenantA := twoTenants(t)
	repo := gig.NewRepository(testPool)
	venues := venue.NewRepository(testPool)
	venueA, err := venues.Create(ctxA, &venue.VenueCreate{Name: "Isolation Club A"})
	if err != nil {
		t.Fatal(err)
	}
	venueB, err := venues.Create(ctxB, &venue.VenueCreate{Name: "Isolation Club B"})
	if err != nil {
		t.Fatal(err)
	}

	a, err := repo.Create(ctxA, &gig.GigCreate{Date: time.Now(), Venue: "Isolation A"})
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.LinkVenue(ctxA, a.ID, venueA.ID, true); err != nil {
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
	if err := repo.LinkVenue(ctxB, a.ID, venueB.ID, false); err == nil {
		t.Error("B linked a venue to A's gig")
	}
	if _, err := testPool.Exec(ctxB, `INSERT INTO gigs (date, tenant_id) VALUES (now(), $1)`, tenantA); err == nil {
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

// DJ B must not see, change or link DJ A's contacts and venues.
func TestIntegration_ContactsAndVenuesAreIsolatedPerTenant(t *testing.T) {
	ctxA, ctxB, tenantA := twoTenants(t)
	contacts, venues, gigs := contact.NewRepository(testPool), venue.NewRepository(testPool), gig.NewRepository(testPool)
	c, err := contacts.Create(ctxA, &contact.ContactCreate{Name: "Isolation Ana", Type: contact.ContactTypePromoter})
	if err != nil {
		t.Fatal(err)
	}
	v, err := venues.Create(ctxA, &venue.VenueCreate{Name: "Isolation Club"})
	if err != nil {
		t.Fatal(err)
	}
	gigA, err := gigs.Create(ctxA, &gig.GigCreate{Date: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	if err := gigs.LinkContact(ctxA, gigA.ID, c.ID, "promoter"); err != nil {
		t.Fatal(err)
	}
	if err := gigs.LinkVenue(ctxA, gigA.ID, v.ID, true); err != nil {
		t.Fatal(err)
	}
	gigB, err := gigs.Create(ctxB, &gig.GigCreate{Date: time.Now()})
	if err != nil {
		t.Fatal(err)
	}

	name := "changed by B"
	if _, err := contacts.GetByID(ctxB, c.ID); !errors.Is(err, contact.ErrNotFound) {
		t.Errorf("B read A's contact: err = %v", err)
	}
	if got, err := contacts.List(ctxB, nil, nil); err != nil || len(got) != 0 {
		t.Errorf("B listed %d contacts, err = %v", len(got), err)
	}
	if got, err := contacts.SearchByName(ctxB, "isolation", 10); err != nil || len(got) != 0 {
		t.Errorf("B found %d contacts, err = %v", len(got), err)
	}
	if _, err := contacts.Update(ctxB, c.ID, &contact.ContactUpdate{Name: &name}); !errors.Is(err, contact.ErrNotFound) {
		t.Errorf("B updated A's contact: err = %v", err)
	}
	if err := contacts.SoftDelete(ctxB, c.ID); !errors.Is(err, contact.ErrNotFound) {
		t.Errorf("B deleted A's contact: err = %v", err)
	}
	if err := gigs.LinkContact(ctxB, gigB.ID, c.ID, "promoter"); err == nil {
		t.Error("B linked A's contact to a gig")
	}

	if _, err := venues.GetByID(ctxB, v.ID); !errors.Is(err, venue.ErrNotFound) {
		t.Errorf("B read A's venue: err = %v", err)
	}
	if got, err := venues.List(ctxB, nil, nil); err != nil || len(got) != 0 {
		t.Errorf("B listed %d venues, err = %v", len(got), err)
	}
	if got, err := venues.SearchByName(ctxB, "isolation", 10); err != nil || len(got) != 0 {
		t.Errorf("B found %d venues, err = %v", len(got), err)
	}
	if _, err := venues.Update(ctxB, v.ID, &venue.VenueUpdate{Name: &name}); !errors.Is(err, venue.ErrNotFound) {
		t.Errorf("B updated A's venue: err = %v", err)
	}
	if err := venues.SoftDelete(ctxB, v.ID); !errors.Is(err, venue.ErrNotFound) {
		t.Errorf("B deleted A's venue: err = %v", err)
	}
	if err := gigs.LinkVenue(ctxB, gigB.ID, v.ID, true); err == nil {
		t.Error("B linked A's venue to a gig")
	}

	for _, table := range []string{"contacts", "venues"} {
		if _, err := testPool.Exec(ctxB, `INSERT INTO `+table+` (name, tenant_id) VALUES ('x', $1)`, tenantA); err == nil {
			t.Errorf("B created a row owned by A in %s", table)
		}
	}

	// A still has both, unchanged and linked.
	if got, err := gigs.LinkedContacts(ctxA, gigA.ID); err != nil || len(got) != 1 || got[0].Name != c.Name {
		t.Errorf("A's linked contacts = %+v, err = %v", got, err)
	}
	if got, err := gigs.LinkedVenues(ctxA, gigA.ID); err != nil || len(got) != 1 || got[0].Name != v.Name {
		t.Errorf("A's linked venues = %+v, err = %v", got, err)
	}
}
