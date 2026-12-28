package gig_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/klubhub/dj/api/internal/gig"
	"github.com/klubhub/dj/api/internal/settings"
)

// A leaked link must be replaceable, and the busy-only link must say when the
// DJ is away but never where.
func TestCalendarLinkCanBeReplacedAndBusyOnlyHidesThePlace(t *testing.T) {
	if testPool == nil {
		t.Skip("needs the test database")
	}
	ctx := context.Background()
	if _, err := testPool.Exec(ctx, `UPDATE user_settings SET calendar_token = ''`); err != nil {
		t.Fatal(err)
	}
	svc := gig.NewService(gig.NewRepository(testPool), nil, nil, nil, nil)
	g, err := svc.CreateGig(ctx, &gig.GigCreate{
		Date: time.Date(2027, 3, 6, 23, 0, 0, 0, time.UTC), Venue: "Secret Cellar", City: "Kharkiv", Country: "UA",
		EventName: "Quiet Night", PromoterEmail: "promoter@example.org", FeeCurrency: "EUR",
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.DeleteGig(ctx, g.ID) })

	const envSecret = "env-secret-for-the-calendar-test" // gitleaks:allow — test fixture
	h := gig.NewHandler(svc, envSecret, settings.NewService(settings.NewRepository(testPool))).Routes()
	do := func(method, path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, strings.TrimPrefix(path, "/api/v1/gigs"), nil))
		return w
	}
	link := func(method string) (out struct{ Full, Busy string }) {
		w := do(method, "/calendar-link")
		if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" || strings.Contains(w.Body.String(), envSecret) {
			t.Fatalf("%s calendar-link: %d %q %s", method, w.Code, w.Header().Get("Cache-Control"), w.Body)
		}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	const envLink = "/calendar.ics?secret=" + envSecret

	if l := link(http.MethodGet); l.Full != "" || l.Busy != "" {
		t.Fatalf("no link yet, got %+v", l)
	}
	if w := do(http.MethodGet, envLink); w.Code != http.StatusOK {
		t.Fatalf("links made with ICAL_SECRET must work until a new link is made: %d", w.Code)
	}

	first := link(http.MethodPost)
	if l := link(http.MethodGet); l != first {
		t.Fatalf("GET %+v, want %+v", l, first)
	}
	if w := do(http.MethodGet, envLink); w.Code != http.StatusForbidden {
		t.Fatalf("the ICAL_SECRET link must stop working: %d", w.Code)
	}
	if body := do(http.MethodGet, first.Full).Body.String(); !strings.Contains(body, "Secret Cellar") || !strings.Contains(body, "Quiet Night") {
		t.Fatalf("full feed: %s", body)
	}
	busy := do(http.MethodGet, first.Busy).Body.String()
	if !strings.Contains(busy, "DTSTART;VALUE=DATE:20270306\r\nSUMMARY:Busy\r\n") {
		t.Fatalf("busy feed: %s", busy)
	}
	for _, leak := range []string{"Secret Cellar", "Kharkiv", "UA", "Quiet Night", "promoter@", "EUR", "LOCATION", "DESCRIPTION", "T23"} {
		if strings.Contains(busy, leak) {
			t.Fatalf("busy feed leaks %q: %s", leak, busy)
		}
	}

	second := link(http.MethodPost)
	for _, old := range []string{first.Full, first.Busy, "/calendar.ics", "/calendar.ics?secret="} {
		if w := do(http.MethodGet, old); w.Code != http.StatusForbidden {
			t.Fatalf("old link %s still answers %d", old, w.Code)
		}
	}
	for _, current := range []string{second.Full, second.Busy} {
		if w := do(http.MethodGet, current); w.Code != http.StatusOK {
			t.Fatalf("new link answers %d", w.Code)
		}
	}
}
