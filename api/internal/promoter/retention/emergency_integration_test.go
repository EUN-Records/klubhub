package retention_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/klubhub/dj/api/internal/platform/auth"
	"github.com/klubhub/dj/api/internal/platform/authz"
	"github.com/klubhub/dj/api/internal/promoter/guest"
	"github.com/klubhub/dj/api/internal/promoter/identity"
)

// live is an event that is running now, with a guest and an open door phone.
func (o *org) live(title string) (id uuid.UUID, phone identity.DoorDevice, session string) {
	o.t.Helper()
	ctx := context.Background()
	mgr := authz.Principal{OrgID: o.id.String(), Roles: []string{"owner"}}
	id = o.night(title, time.Now().UTC().Add(-2*time.Hour)).ID
	list := must(o.s.guests.CreateList(o.ctx, id, guest.ListInput{Name: "Comp", Type: "comp"}))
	must(o.s.guests.AddGuests(o.ctx, id, guest.AddInput{ListID: list.ID, Guests: []guest.GuestInput{{Name: "Lena Vogt"}}}, staffSub))
	phone = must(o.s.id.RegisterDoorDevice(ctx, mgr, "Door"))
	pin := must(o.s.id.SetDoorPIN(ctx, mgr, id, time.Now().Add(10*time.Hour)))
	return id, phone, must(o.s.id.DoorLogin(ctx, phone.Token, id, pin)).Cookie
}

func (o *org) signedIn(cookie string) bool {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: cookie})
	_, err := o.s.id.Authenticate(r)
	return err == nil
}

// staffSession signs a member in (fixture: only the row matters here).
func (o *org) staffSession() string {
	o.t.Helper()
	user := uuid.Must(uuid.NewV7())
	tok := must(auth.NewSessionToken(o.id))
	ctx := context.Background()
	must(testDB.Owner.Exec(ctx, `INSERT INTO users (id, tenant_id, email_enc, email_bidx, display_name_enc) VALUES ($1, $2, 'x', $3, 'x')`, user, o.id, user[:]))
	must(testDB.Owner.Exec(ctx, `INSERT INTO sessions (id, tenant_id, token_hash, user_id, amr, auth_time, last_seen_at, expires_at)
	  VALUES ($1, $2, $3, $4, '{pwd}', now(), now(), now() + interval '1 hour')`, uuid.Must(uuid.NewV7()), o.id, tok.Hash, user))
	return tok.Cookie
}

func (o *org) emergency(p authz.Principal, id uuid.UUID, confirm string) *httptest.ResponseRecorder {
	return o.call(p, http.MethodPost, "/api/v1/events/"+id.String()+"/emergency-erase", map[string]string{"confirm": confirm})
}

func TestEmergencyEraseDuringALiveEvent(t *testing.T) {
	s := newStack(t)
	a, other := s.newOrg(t), s.newOrg(t)
	id, phone, doorCookie := a.live("Live Night")
	nextWeek := a.night("Next Week", time.Now().UTC().Add(7*24*time.Hour)).ID
	staff := a.staffSession()
	code := must(s.id.CreateDoorPairing(context.Background(), authz.Principal{OrgID: a.id.String()}, nextWeek, "Later"))
	otherID, _, otherCookie := other.live("Live Night")

	admin, stale := a.owner(), a.owner()
	admin.Roles, stale.AuthTime = []string{"admin"}, time.Now().Add(-16*time.Minute)
	for _, c := range []struct {
		name    string
		p       authz.Principal
		event   uuid.UUID
		confirm string
		status  int
		err     string
	}{
		{"admin", admin, id, "Live Night", http.StatusForbidden, "no_role_grant"},
		{"old sign-in", stale, id, "Live Night", http.StatusForbidden, "reauthentication_required"},
		{"wrong title", a.owner(), id, "Live", http.StatusUnprocessableEntity, "invalid"},
		{"another organisation's event", a.owner(), otherID, "Live Night", http.StatusNotFound, "not_found"},
	} {
		if rec := a.emergency(c.p, c.event, c.confirm); rec.Code != c.status || errorOf(rec) != c.err {
			t.Fatalf("%s: %d %s", c.name, rec.Code, rec.Body)
		}
	}
	if !a.signedIn(staff) || !a.signedIn(doorCookie) || personalLeft(t, id)["guests"] != 1 {
		t.Fatal("a refused emergency erase must change nothing")
	}

	rec := a.emergency(a.owner(), id, "live night")
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if c := rec.Result().Cookies(); len(c) != 1 || c[0].Name != auth.SessionCookie || c[0].Value != "" {
		t.Fatalf("the caller is signed out too: %+v", c)
	}
	for table, n := range personalLeft(t, id) {
		if n != 0 {
			t.Errorf("%s: %d rows still hold guest data", table, n)
		}
	}
	if a.signedIn(staff) || a.signedIn(doorCookie) {
		t.Error("every session must end")
	}
	// What a connected phone asks after its next sync is refused: it then erases its list.
	if _, err := s.id.DoorLogin(context.Background(), phone.Token, id, ""); err != identity.ErrDeviceRevoked {
		t.Errorf("door phone: %v", err)
	}
	if _, err := s.id.PairDoorDevice(context.Background(), code.Code, nil); err == nil {
		t.Error("an unused setup code must stop working")
	}
	if n := count(t, `SELECT count(*) FROM audit_log WHERE tenant_id = $1 AND action = 'event.emergency_erased'`, a.id); n != 1 {
		t.Errorf("audit entries: %d", n)
	}
	if !other.signedIn(otherCookie) || personalLeft(t, otherID)["guests"] != 1 {
		t.Error("other organisations are not touched")
	}
	if rec := a.emergency(a.owner(), id, "Live Night"); rec.Code != http.StatusConflict || errorOf(rec) != "event_purged" {
		t.Errorf("again: %d %s", rec.Code, rec.Body)
	}
}

// A phone that is logging in holds the PIN row and then needs the event; the
// erase holds the event and needs the PIN row. It must still go through.
func TestEmergencyEraseSurvivesADeadlockWithTheDoor(t *testing.T) {
	s := newStack(t)
	a := s.newOrg(t)
	id, _, _ := a.live("Live Night")
	ctx := context.Background()
	tx := must(testDB.Owner.Begin(ctx))
	defer func() { _ = tx.Rollback(ctx) }()
	must(tx.Exec(ctx, `SELECT 1 FROM door_pins WHERE event_id = $1 FOR UPDATE`, id))
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- a.emergency(a.owner(), id, "Live Night") }()
	for deadline := time.Now().Add(5 * time.Second); count(t, `SELECT count(*) FROM pg_locks WHERE NOT granted`) == 0; {
		if time.Now().After(deadline) {
			t.Fatal("the erase never reached the PIN row")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := tx.Exec(ctx, `SELECT 1 FROM events WHERE id = $1 FOR KEY SHARE`, id); err != nil {
		t.Fatalf("this side should win the deadlock: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if rec := <-done; rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

// The owner's phone loses signal right after sending the request.
func TestEmergencyEraseFinishesWithoutItsCaller(t *testing.T) {
	s := newStack(t)
	a := s.newOrg(t)
	id, _, cookie := a.live("Live Night")
	ctx, cancel := context.WithCancel(a.ctx)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/events/"+id.String()+"/emergency-erase", hangUp{strings.NewReader(`{"confirm":"Live Night"}`), cancel})
	s.mux.ServeHTTP(httptest.NewRecorder(), req.WithContext(authz.ContextWithPrincipal(ctx, a.owner())))
	if ctx.Err() == nil || personalLeft(t, id)["guests"] != 0 || a.signedIn(cookie) {
		t.Fatal("the erase must finish after the caller is gone")
	}
}

// hangUp is a request body whose sender disconnects once it is read.
type hangUp struct {
	io.Reader
	cancel context.CancelFunc
}

func (h hangUp) Read(b []byte) (int, error) {
	n, err := h.Reader.Read(b)
	h.cancel()
	return n, err
}
