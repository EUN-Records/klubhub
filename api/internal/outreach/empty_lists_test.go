package outreach

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/klubhub/dj/api/internal/platform/tenantdb"
)

// A new DJ has no outreach data. The page reads the length of every list, so
// null instead of [] crashes it.
func TestIntegration_EmptyListsAreNotNull(t *testing.T) {
	r := newRig(t, 1)
	tenant := uuid.New()
	ctx := tenantdb.ContextWithTenant(context.Background(), tenant)
	if _, err := testDB.Exec(`INSERT INTO tenants (id, name) VALUES ($1, 'New DJ')`, tenant); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, q := range []string{`DELETE FROM outreach_availability_slots WHERE tenant_id = $1`, `DELETE FROM tenants WHERE id = $1`} {
			if _, err := testDB.Exec(q, tenant); err != nil {
				t.Errorf("clean up: %v", err)
			}
		}
	})
	get := func(path string) string {
		t.Helper()
		w := httptest.NewRecorder()
		NewHandler(r.svc).Routes().ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil).WithContext(ctx))
		if w.Code != http.StatusOK {
			t.Fatalf("GET %s = %d %s", path, w.Code, w.Body)
		}
		return strings.TrimSpace(w.Body.String())
	}
	for _, path := range []string{"/availability/slots", "/availability/matches", "/templates", "/requests", "/suppressions"} {
		if got := get(path); got != "[]" {
			t.Errorf("GET %s = %s, want []", path, got)
		}
	}

	// A date in a city without contacts or venues.
	if _, err := r.repo.CreateSlot(ctx, &SlotCreate{Date: Date(time.Now().AddDate(0, 1, 0)), City: "Nowhere", Country: "DE", Genres: []string{}}); err != nil {
		t.Fatal(err)
	}
	if got := get("/availability/matches"); !strings.Contains(got, `"contacts":[]`) || !strings.Contains(got, `"venues":[]`) {
		t.Errorf("match without contacts or venues = %s, want empty lists", got)
	}
}
