package server_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base32"
	"encoding/json"
	"flag"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog"

	"github.com/klubhub/dj/api/internal/platform/auth"
	"github.com/klubhub/dj/api/internal/platform/authz"
	"github.com/klubhub/dj/api/internal/platform/envelope"
	"github.com/klubhub/dj/api/internal/platform/pgtest"
	"github.com/klubhub/dj/api/internal/platform/tenantdb"
	"github.com/klubhub/dj/api/internal/promoter/bookings"
	"github.com/klubhub/dj/api/internal/promoter/door"
	"github.com/klubhub/dj/api/internal/promoter/event"
	"github.com/klubhub/dj/api/internal/promoter/audience"
	"github.com/klubhub/dj/api/internal/promoter/guest"
	"github.com/klubhub/dj/api/internal/promoter/identity"
	"github.com/klubhub/dj/api/internal/promoter/marketing"
	"github.com/klubhub/dj/api/internal/promoter/report"
	"github.com/klubhub/dj/api/internal/promoter/retention"
	"github.com/klubhub/dj/api/internal/promoter/sealed"
	"github.com/klubhub/dj/api/internal/promoter/server"
)

var testDB *pgtest.DB

func TestMain(m *testing.M) {
	flag.Parse()
	db, err := pgtest.StartPromoter()
	if err != nil {
		panic(err)
	}
	testDB = db
	code := m.Run()
	db.Close()
	os.Exit(code)
}

const origin = "https://promoter.example"

type client struct {
	t      *testing.T
	h      http.Handler
	cookie string
}

func (c *client) do(method, path string, body any, csrf bool) *httptest.ResponseRecorder {
	c.t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, r)
	req.Header.Set("Content-Type", "application/json")
	if csrf {
		req.Header.Set("Origin", origin)
		req.Header.Set(auth.CSRFHeader, "1")
	}
	if c.cookie != "" {
		req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: c.cookie})
	}
	rec := httptest.NewRecorder()
	c.h.ServeHTTP(rec, req)
	for _, ck := range rec.Result().Cookies() {
		if ck.Name == auth.SessionCookie {
			c.cookie = ck.Value
		}
	}
	return rec
}

func stack(t *testing.T) (http.Handler, *identity.Service, func() []error) {
	t.Helper()
	if testing.Short() || testDB == nil {
		t.Skip("integration: postgres unavailable or -short")
	}
	if _, err := testDB.Owner.Exec(context.Background(), "TRUNCATE organizations CASCADE"); err != nil {
		t.Fatal(err)
	}
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	kek, _ := envelope.NewKEK("kek-test", raw)
	db := tenantdb.New(testDB.App)
	svc := identity.NewService(db, envelope.NewKeyring(kek), identity.Options{
		Argon2: auth.Argon2Params{MemoryKiB: 8 * 1024, Iterations: 1, Parallelism: 1, SaltLen: 16, KeyLen: 32},
	})
	engine, err := authz.New(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	keys := envelope.NewKeyring(kek)
	events := event.NewService(db, keys, nil)
	guests := guest.NewService(db, keys, nil)
	events.OnCreate(guests.CopyStandingLists)
	mux, reg := server.New(server.Deps{
		Log: zerolog.Nop(), DB: db, Authz: engine, Authn: svc,
		Identity: identity.NewHandler(svc), Origins: []string{origin},
		Events: event.NewHandler(events), Guests: guest.NewHandler(guests),
		Audience:  audience.NewHandler(audience.NewService(db, keys, nil)),
		Marketing: marketing.NewHandler(marketing.Checker{Resolver: net.DefaultResolver, Timeout: time.Second}),
		Door:      door.NewHandler(door.NewService(db, keys, svc, nil)),
		Reports:   report.NewHandler(report.NewService(db, keys, nil)),
		Retention: retention.NewHandler(retention.NewService(db, nil)),
		Sealed:    sealed.NewHandler(sealed.NewService(db, keys, nil)),
		// Emails are nil (Plunk unconfigured): reads work, sends answer 503.
		Bookings: bookings.NewHandler(bookings.NewService(db, keys, nil, bookings.ServiceConfig{}, nil)),
	})
	lastRegistry = reg
	return mux, svc, func() []error { return authz.VerifyCoverage(context.Background(), mux, reg) }
}

// lastRegistry is the registry of the latest stack (route assertions).
var lastRegistry *authz.Registry

func TestEveryRouteHasAPolicyDecision(t *testing.T) {
	_, _, coverage := stack(t)
	for _, err := range coverage() {
		t.Error(err)
	}
	// P2.5 routes are mounted with their contract actions.
	for _, want := range []authz.Route{
		{Method: http.MethodGet, Pattern: "/api/v1/org/retention", Action: "org.read"},
		{Method: http.MethodGet, Pattern: "/api/v1/org/retention/preview", Action: "org.read"},
		{Method: http.MethodPut, Pattern: "/api/v1/org/retention", Action: "org.update"},
		{Method: http.MethodPost, Pattern: "/api/v1/events/{eventID}/purge", Action: "event.purge"},
		{Method: http.MethodPost, Pattern: "/api/v1/events/{eventID}/emergency-erase", Action: "event.emergency_erase"},
		{Method: http.MethodGet, Pattern: "/api/v1/events/{eventID}/privacy", Action: "event.read"},
		// P2.6 sealed tier and ban list.
		{Method: http.MethodGet, Pattern: "/api/v1/keys/me", Action: "account.self"},
		{Method: http.MethodPut, Pattern: "/api/v1/keys/me", Action: "account.self"},
		{Method: http.MethodGet, Pattern: "/api/v1/keys/org", Action: "account.self"},
		{Method: http.MethodGet, Pattern: "/api/v1/keys/org/recipients", Action: "security.manage"},
		{Method: http.MethodPost, Pattern: "/api/v1/keys/org/setup", Action: "security.manage"},
		{Method: http.MethodPost, Pattern: "/api/v1/keys/org/wraps", Action: "security.manage"},
		{Method: http.MethodPost, Pattern: "/api/v1/keys/org/rotate", Action: "security.manage"},
		{Method: http.MethodGet, Pattern: "/api/v1/keys/org/recovery", Action: "security.manage"},
		{Method: http.MethodPut, Pattern: "/api/v1/keys/devices/{deviceID}/wrap", Action: "door.device.manage"},
		{Method: http.MethodDelete, Pattern: "/api/v1/members/{userID}", Action: "member.manage"},
		{Method: http.MethodGet, Pattern: "/api/v1/ban-list", Action: "guestlist.read"},
		{Method: http.MethodPost, Pattern: "/api/v1/ban-list", Action: "guestlist.write"},
		{Method: http.MethodPut, Pattern: "/api/v1/ban-list/{entryID}", Action: "guestlist.write"},
		{Method: http.MethodDelete, Pattern: "/api/v1/ban-list/{entryID}", Action: "guestlist.write"},
		// P3.1 audience CRM.
		{Method: http.MethodGet, Pattern: "/api/v1/audience/contacts", Action: "audience.read"},
		{Method: http.MethodPost, Pattern: "/api/v1/audience/contacts", Action: "audience.write"},
		{Method: http.MethodPut, Pattern: "/api/v1/audience/contacts/{contactID}", Action: "audience.write"},
		{Method: http.MethodPost, Pattern: "/api/v1/audience/contacts/{contactID}/status", Action: "audience.write"},
		{Method: http.MethodDelete, Pattern: "/api/v1/audience/contacts/{contactID}", Action: "audience.write"},
		{Method: http.MethodPost, Pattern: "/api/v1/audience/contacts/import", Action: "audience.write"},
		{Method: http.MethodGet, Pattern: "/api/v1/audience/contacts/export.csv", Action: "audience.export"},
		{Method: http.MethodGet, Pattern: "/api/v1/audience/segments", Action: "audience.read"},
		{Method: http.MethodPost, Pattern: "/api/v1/audience/segments", Action: "audience.write"},
		{Method: http.MethodPut, Pattern: "/api/v1/audience/segments/{segmentID}", Action: "audience.write"},
		{Method: http.MethodDelete, Pattern: "/api/v1/audience/segments/{segmentID}", Action: "audience.write"},
		// P3.2 sending-domain DNS checker.
		{Method: http.MethodGet, Pattern: "/api/v1/marketing/dns-status", Action: "campaign.read"},
		// P4 bookings outreach (04.10): talent.* guards talent PII, booking.* the booking work.
		{Method: http.MethodGet, Pattern: "/api/v1/bookings/talent", Action: "talent.read"},
		{Method: http.MethodPost, Pattern: "/api/v1/bookings/talent", Action: "talent.write"},
		{Method: http.MethodPut, Pattern: "/api/v1/bookings/talent/{contactID}", Action: "talent.write"},
		{Method: http.MethodDelete, Pattern: "/api/v1/bookings/talent/{contactID}", Action: "talent.write"},
		{Method: http.MethodPost, Pattern: "/api/v1/bookings/talent/{contactID}/suppress", Action: "talent.write"},
		{Method: http.MethodGet, Pattern: "/api/v1/bookings/events/{eventID}/slots", Action: "booking.read"},
		{Method: http.MethodPost, Pattern: "/api/v1/bookings/events/{eventID}/slots", Action: "booking.write"},
		{Method: http.MethodDelete, Pattern: "/api/v1/bookings/slots/{slotID}", Action: "booking.write"},
		{Method: http.MethodGet, Pattern: "/api/v1/bookings/slots/{slotID}/matches", Action: "talent.read"},
		{Method: http.MethodGet, Pattern: "/api/v1/bookings/templates", Action: "booking.read"},
		{Method: http.MethodPost, Pattern: "/api/v1/bookings/templates", Action: "booking.write"},
		{Method: http.MethodPut, Pattern: "/api/v1/bookings/templates/{templateID}", Action: "booking.write"},
		{Method: http.MethodDelete, Pattern: "/api/v1/bookings/templates/{templateID}", Action: "booking.write"},
		{Method: http.MethodPost, Pattern: "/api/v1/bookings/offers", Action: "talent.write"},
		{Method: http.MethodGet, Pattern: "/api/v1/bookings/offers", Action: "talent.read"},
		{Method: http.MethodGet, Pattern: "/api/v1/bookings/offers/{offerID}", Action: "talent.read"},
		{Method: http.MethodGet, Pattern: "/api/v1/bookings/suppressions", Action: "talent.read"},
		{Method: http.MethodPost, Pattern: "/api/v1/bookings/suppressions", Action: "talent.write"},
		{Method: http.MethodDelete, Pattern: "/api/v1/bookings/suppressions/{suppressionID}", Action: "talent.write"},
	} {
		got, ok := lastRegistry.Lookup(want.Method, want.Pattern)
		if !ok || got.Public || got.Action != want.Action {
			t.Errorf("%s %s: registered=%v %+v, want action %s", want.Method, want.Pattern, ok, got, want.Action)
		}
	}
}

func TestEndToEndSelfHostedFlow(t *testing.T) {
	h, svc, _ := stack(t)
	ctx := context.Background()
	setup, err := svc.Bootstrap(ctx, identity.BootstrapInput{
		OrgName: "Nachtwerk Collective", Slug: "nachtwerk", Timezone: "Europe/Berlin",
		OwnerEmail: "owner@nachtwerk.example", OwnerName: "Mara",
	})
	if err != nil {
		t.Fatal(err)
	}
	owner := &client{t: t, h: h}

	if rec := owner.do(http.MethodPost, "/api/v1/auth/setup", map[string]string{"token": setup, "password": "the owner passphrase"}, false); rec.Code != http.StatusForbidden {
		t.Fatalf("state change without CSRF proof must be refused, got %d", rec.Code)
	}
	if rec := owner.do(http.MethodPost, "/api/v1/auth/setup", map[string]string{"token": setup, "password": "the owner passphrase"}, true); rec.Code != http.StatusNoContent {
		t.Fatalf("setup: %d %s", rec.Code, rec.Body)
	}
	if rec := owner.do(http.MethodGet, "/api/v1/org", nil, false); rec.Code != http.StatusUnauthorized {
		t.Fatalf("org without a session must be 401, got %d", rec.Code)
	}

	rec := owner.do(http.MethodPost, "/api/v1/auth/login", map[string]string{"email": "owner@nachtwerk.example", "password": "the owner passphrase"}, true)
	if rec.Code != http.StatusOK {
		t.Fatalf("login: %d %s", rec.Code, rec.Body)
	}
	setCookie := rec.Header().Get("Set-Cookie")
	for _, want := range []string{"__Host-kh_session=", "HttpOnly", "Secure", "SameSite=Lax", "Path=/"} {
		if !strings.Contains(setCookie, want) {
			t.Fatalf("session cookie missing %q: %s", want, setCookie)
		}
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("security headers missing on API responses")
	}

	rec = owner.do(http.MethodGet, "/api/v1/org", nil, false)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"slug":"nachtwerk"`) {
		t.Fatalf("org: %d %s", rec.Code, rec.Body)
	}

	// Managing members needs a second factor the owner does not have yet.
	rec = owner.do(http.MethodPost, "/api/v1/members/invites", map[string]string{"email": "booker@nachtwerk.example", "role": "booker"}, true)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "mfa_required") {
		t.Fatalf("invite before MFA must be 403 mfa_required, got %d %s", rec.Code, rec.Body)
	}

	rec = owner.do(http.MethodPost, "/api/v1/auth/totp/enroll", nil, true)
	var enrol struct {
		URI string `json:"otpauth_uri"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &enrol)
	u, err := url.Parse(enrol.URI)
	if err != nil || rec.Code != http.StatusOK {
		t.Fatalf("enrol: %d %s", rec.Code, rec.Body)
	}
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(u.Query().Get("secret"))
	if err != nil {
		t.Fatal(err)
	}
	if rec := owner.do(http.MethodPost, "/api/v1/auth/totp/confirm", map[string]string{"code": auth.TOTPCode(secret, time.Now())}, true); rec.Code != http.StatusNoContent {
		t.Fatalf("confirm: %d %s", rec.Code, rec.Body)
	}
	rec = owner.do(http.MethodPost, "/api/v1/members/invites", map[string]string{"email": "booker@nachtwerk.example", "role": "booker"}, true)
	if rec.Code != http.StatusCreated {
		t.Fatalf("invite after MFA: %d %s", rec.Code, rec.Body)
	}

	// Door: register a device, set an event PIN, log in on the device.
	rec = owner.do(http.MethodPost, "/api/v1/door/devices", map[string]string{"label": "Door iPhone"}, true)
	var device struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &device)
	var orgID string
	if err := testDB.Owner.QueryRow(ctx, `SELECT id::text FROM organizations`).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	event := uuid.Must(uuid.NewV7())
	start := time.Now().Add(time.Hour)
	if _, err := testDB.Owner.Exec(ctx, `INSERT INTO events (id, tenant_id, title, slug, starts_at, ends_at, timezone, city)
	  VALUES ($1, $2, 'Night', 'night', $3, $4, 'UTC', 'Berlin')`, event, orgID, start, start.Add(6*time.Hour)); err != nil {
		t.Fatal(err)
	}
	rec = owner.do(http.MethodPost, "/api/v1/door/events/"+event.String()+"/pin", map[string]any{"valid_until": time.Now().Add(8 * time.Hour)}, true)
	var pin struct {
		PIN string `json:"pin"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &pin)
	if rec.Code != http.StatusCreated || len(pin.PIN) != 6 {
		t.Fatalf("pin: %d %s", rec.Code, rec.Body)
	}
	door := &client{t: t, h: h}
	if rec := door.do(http.MethodPost, "/api/v1/door/login", map[string]any{"device_token": device.Token, "event_id": event, "pin": pin.PIN}, true); rec.Code != http.StatusNoContent {
		t.Fatalf("door login: %d %s", rec.Code, rec.Body)
	}
	rec = door.do(http.MethodGet, "/api/v1/org", nil, false)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("door staff must not read org settings, got %d", rec.Code)
	}
	rec = door.do(http.MethodGet, "/api/v1/auth/me", nil, false)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), event.String()) {
		t.Fatalf("door me: %d %s", rec.Code, rec.Body)
	}

	// Side effects: the refusal is audited, and domain changes reached the outbox.
	var denials int
	if err := testDB.Owner.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE decision = 'deny' AND reason = 'mfa_required' AND action = 'member.manage'`).Scan(&denials); err != nil || denials != 1 {
		t.Fatalf("the MFA refusal must be in the audit log once, got %d (%v)", denials, err)
	}
	var subjects []string
	rows, _ := testDB.Owner.Query(ctx, `SELECT subject FROM outbox ORDER BY created_at`)
	for rows.Next() {
		var s string
		_ = rows.Scan(&s)
		subjects = append(subjects, s[strings.LastIndex(s[:strings.LastIndex(s, ".")], ".")+1:])
	}
	rows.Close()
	if strings.Join(subjects, ",") != "member.invited,door.session_started" {
		t.Fatalf("outbox events: %v", subjects)
	}

	// Offline door: the device downloads its event; staff cannot.
	rec = door.do(http.MethodGet, "/api/v1/door/bundle", nil, false)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"id":"`+event.String()+`"`) || !strings.Contains(rec.Body.String(), `"manager_pin":null`) {
		t.Fatalf("door bundle: %d %s", rec.Code, rec.Body)
	}
	rec = door.do(http.MethodPost, "/api/v1/door/checkins", map[string]any{"since": nil, "ops": []map[string]any{
		{"nonce": "walkup-0001", "type": "counter", "kind": "walkup", "delta": 2, "at": time.Now()}}}, true)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"walkups":2`) {
		t.Fatalf("door sync: %d %s", rec.Code, rec.Body)
	}
	if rec := owner.do(http.MethodGet, "/api/v1/door/bundle", nil, false); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "door_session_required") {
		t.Fatalf("staff on the door bundle: %d %s", rec.Code, rec.Body)
	}
	if rec := door.do(http.MethodGet, "/api/v1/door/devices", nil, false); rec.Code != http.StatusForbidden {
		t.Fatalf("door staff must not list devices: %d", rec.Code)
	}
	rec = owner.do(http.MethodPost, "/api/v1/door/events/"+event.String()+"/pin", map[string]any{"valid_until": time.Now().Add(4 * time.Hour), "manager": true}, true)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"manager":true`) {
		t.Fatalf("manager pin: %d %s", rec.Code, rec.Body)
	}
	rec = owner.do(http.MethodGet, "/api/v1/door/events/"+event.String()+"/pin", nil, false)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"staff":{"valid_until"`) || !strings.Contains(rec.Body.String(), `"manager":{"valid_until"`) ||
		strings.Contains(rec.Body.String(), `"pin"`) {
		t.Fatalf("pin status (never the PIN): %d %s", rec.Code, rec.Body)
	}
	rec = owner.do(http.MethodGet, "/api/v1/door/devices", nil, false)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"label":"Door iPhone"`) || !strings.Contains(rec.Body.String(), `"last_seen_at":"`) ||
		strings.Contains(rec.Body.String(), "token") {
		t.Fatalf("devices: %d %s", rec.Code, rec.Body)
	}

	if rec := owner.do(http.MethodPost, "/api/v1/auth/logout", nil, true); rec.Code != http.StatusNoContent {
		t.Fatalf("logout: %d", rec.Code)
	}
	if rec := owner.do(http.MethodGet, "/api/v1/org", nil, false); rec.Code != http.StatusUnauthorized {
		t.Fatalf("after logout the session must be gone, got %d", rec.Code)
	}
	if rec := owner.do(http.MethodGet, "/api/v1/does-not-exist", nil, false); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown API route: %d", rec.Code)
	}
}

func TestHealth(t *testing.T) {
	h, _, _ := stack(t)
	c := &client{t: t, h: h}
	rec := c.do(http.MethodGet, "/api/v1/health", nil, false)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"database":"ok"`) {
		t.Fatalf("health: %d %s", rec.Code, rec.Body)
	}
}

func TestEventsAPI(t *testing.T) {
	h, svc, _ := stack(t)
	ctx := context.Background()
	setup, _ := svc.Bootstrap(ctx, identity.BootstrapInput{OrgName: "Nachtwerk", Slug: "nachtwerk", OwnerEmail: "o@n.example", OwnerName: "O"})
	_ = svc.CompleteSetup(ctx, setup, "the owner passphrase")
	c := &client{t: t, h: h}
	c.do(http.MethodPost, "/api/v1/auth/login", map[string]string{"email": "o@n.example", "password": "the owner passphrase"}, true)

	rec := c.do(http.MethodPost, "/api/v1/venues", map[string]any{"name": "Tresor.West", "city": "Berlin", "timezone": "Europe/Berlin",
		"rooms": []map[string]any{{"name": "Main Room"}}, "protected": map[string]string{"address": "Unterstraße 3"}}, true)
	var venue struct {
		ID        string          `json:"id"`
		Protected map[string]bool `json:"protected"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &venue)
	if rec.Code != http.StatusCreated || !venue.Protected["address"] || strings.Contains(rec.Body.String(), "Unterstraße") {
		t.Fatalf("create venue must mask protected fields: %d %s", rec.Code, rec.Body)
	}
	if rec := c.do(http.MethodPost, "/api/v1/venues/"+venue.ID+"/reveal", nil, true); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "mfa_required") {
		t.Fatalf("reveal without a second factor must be refused: %d %s", rec.Code, rec.Body)
	}

	start := time.Unix(time.Now().Add(72*time.Hour).Unix()/3600*3600, 0).UTC()
	rec = c.do(http.MethodPost, "/api/v1/events", map[string]any{"title": "Klubnacht", "starts_at": start, "ends_at": start.Add(8 * time.Hour),
		"timezone": "Europe/Berlin", "venue_id": venue.ID}, true)
	var ev struct {
		ID      string `json:"id"`
		Version int    `json:"version"`
		Stages  []struct {
			ID string `json:"id"`
		} `json:"stages"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &ev)
	if rec.Code != http.StatusCreated || len(ev.Stages) != 1 {
		t.Fatalf("create event: %d %s", rec.Code, rec.Body)
	}
	if rec := c.do(http.MethodPost, "/api/v1/events", map[string]any{"title": ""}, true); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid event must be 422, got %d", rec.Code)
	}

	lineup := []map[string]any{
		{"display_name": "A", "stage_id": ev.Stages[0].ID, "set_start": start, "set_end": start.Add(3 * time.Hour)},
		{"display_name": "B", "stage_id": ev.Stages[0].ID, "set_start": start.Add(2 * time.Hour), "set_end": start.Add(5 * time.Hour)},
	}
	rec = c.do(http.MethodPut, "/api/v1/events/"+ev.ID+"/lineup", map[string]any{"version": ev.Version, "lineup": lineup}, true)
	_ = json.Unmarshal(rec.Body.Bytes(), &ev)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"code":"overlap"`) {
		t.Fatalf("conflicted lineup saves with issues: %d %s", rec.Code, rec.Body)
	}
	rec = c.do(http.MethodPost, "/api/v1/events/"+ev.ID+"/status", map[string]any{"version": ev.Version, "status": "published"}, true)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "timetable_errors") {
		t.Fatalf("publish must be blocked: %d %s", rec.Code, rec.Body)
	}
	if rec := c.do(http.MethodGet, "/api/v1/events/"+ev.ID+"/export/ics", nil, false); rec.Code != http.StatusConflict {
		t.Fatalf("export must be blocked while conflicted: %d", rec.Code)
	}
	lineup[1]["set_start"] = start.Add(3 * time.Hour)
	rec = c.do(http.MethodPut, "/api/v1/events/"+ev.ID+"/lineup", map[string]any{"version": ev.Version, "lineup": lineup}, true)
	_ = json.Unmarshal(rec.Body.Bytes(), &ev)
	rec = c.do(http.MethodGet, "/api/v1/events/"+ev.ID+"/export/ics", nil, false)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "text/calendar; charset=utf-8" || !strings.Contains(rec.Body.String(), "BEGIN:VEVENT") {
		t.Fatalf("ics: %d %s", rec.Code, rec.Header())
	}
	rec = c.do(http.MethodGet, "/api/v1/events/"+ev.ID+"/export/jsonld", nil, false)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"@type":"MusicEvent"`) {
		t.Fatalf("jsonld: %d %s", rec.Code, rec.Body)
	}
	if rec := c.do(http.MethodGet, "/api/v1/events?view=drafts", nil, false); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"act_count":2`) {
		t.Fatalf("list drafts: %d %s", rec.Code, rec.Body)
	}
}

func TestGuestsAPI(t *testing.T) {
	h, svc, _ := stack(t)
	ctx := context.Background()
	setup, _ := svc.Bootstrap(ctx, identity.BootstrapInput{OrgName: "Nachtwerk", Slug: "nachtwerk", OwnerEmail: "o@n.example", OwnerName: "O"})
	_ = svc.CompleteSetup(ctx, setup, "the owner passphrase")
	c := &client{t: t, h: h}
	c.do(http.MethodPost, "/api/v1/auth/login", map[string]string{"email": "o@n.example", "password": "the owner passphrase"}, true)

	if rec := c.do(http.MethodPost, "/api/v1/standing-lists", map[string]any{"name": "Residents", "type": "artist",
		"entry_terms": map[string]any{"cutoff_local": "01:00"}}, true); rec.Code != http.StatusCreated {
		t.Fatalf("standing list: %d %s", rec.Code, rec.Body)
	}
	start := time.Unix(time.Now().Add(72*time.Hour).Unix()/3600*3600, 0).UTC()
	rec := c.do(http.MethodPost, "/api/v1/events", map[string]any{"title": "Klubnacht", "starts_at": start, "ends_at": start.Add(8 * time.Hour),
		"timezone": "Europe/Berlin", "city": "Berlin"}, true)
	var ev struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &ev)
	base := "/api/v1/events/" + ev.ID

	rec = c.do(http.MethodGet, base+"/lists", nil, false)
	var lists []struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &lists)
	if rec.Code != http.StatusOK || len(lists) != 1 || !strings.Contains(rec.Body.String(), `"cutoff_at"`) {
		t.Fatalf("the standing list must be copied into the new event: %d %s", rec.Code, rec.Body)
	}
	rec = c.do(http.MethodPost, base+"/lists/"+lists[0].ID+"/allocations", map[string]any{"label": "Ben Klock", "quota": 2}, true)
	var alloc struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &alloc)
	if rec.Code != http.StatusCreated {
		t.Fatalf("allocation: %d %s", rec.Code, rec.Body)
	}
	rec = c.do(http.MethodPost, base+"/guests", map[string]any{"list_id": lists[0].ID, "allocation_id": alloc.ID, "source": "paste",
		"guests": []map[string]any{{"name": "=SUM(A1)", "plus_n": 0}, {"name": "Mara"}}}, true)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"status":"going"`) {
		t.Fatalf("add guests: %d %s", rec.Code, rec.Body)
	}
	rec = c.do(http.MethodPost, base+"/guests", map[string]any{"list_id": lists[0].ID, "allocation_id": alloc.ID, "guests": []map[string]any{{"name": "Kim"}}}, true)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"error":"quota_exceeded"`) {
		t.Fatalf("over quota must be 409 quota_exceeded: %d %s", rec.Code, rec.Body)
	}
	rec = c.do(http.MethodPost, base+"/guests", map[string]any{"list_id": lists[0].ID, "guests": []map[string]any{{"name": "Kim", "email": "kim@example.org"}}}, true)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "name-only") {
		t.Fatalf("email on a name-only list must be 422: %d %s", rec.Code, rec.Body)
	}
	rec = c.do(http.MethodGet, base+"/guests?status=going", nil, false)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"going":2`) {
		t.Fatalf("list guests: %d %s", rec.Code, rec.Body)
	}
	rec = c.do(http.MethodGet, base+"/guests/export.csv", nil, false)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "text/csv; charset=utf-8" ||
		!strings.Contains(rec.Header().Get("Content-Disposition"), `klubnacht-guests.csv`) ||
		!strings.HasPrefix(body, "\xef\xbb\xbfname,plus_n") || !strings.Contains(body, "'=SUM(A1)") {
		t.Fatalf("csv: %d %v %q", rec.Code, rec.Header(), body)
	}
	rec = c.do(http.MethodGet, base+"/report", nil, false)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"guests_going":2`) || !strings.Contains(rec.Body.String(), `"live":true`) ||
		strings.Contains(rec.Body.String(), "Mara") {
		t.Fatalf("report (no guest names): %d %s", rec.Code, rec.Body)
	}
	rec = c.do(http.MethodGet, base+"/report/list-back.csv?allocation_id="+alloc.ID, nil, false)
	if body := rec.Body.String(); rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "text/csv; charset=utf-8" ||
		!strings.Contains(rec.Header().Get("Content-Disposition"), `klubnacht-list-back-ben-klock.csv`) ||
		!strings.HasPrefix(body, "\xef\xbb\xbfname,plus_n,status,arrived,heads_admitted,first_in_local\n") || !strings.Contains(body, "'=SUM(A1),0,going,no,0,\n") {
		t.Fatalf("list-back csv: %d %v %q", rec.Code, rec.Header(), body)
	}
	if rec := c.do(http.MethodGet, "/api/v1/guests/overview", nil, false); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"going_heads":2`) {
		t.Fatalf("overview: %d %s", rec.Code, rec.Body)
	}
	if rec := c.do(http.MethodDelete, base+"/lists/"+lists[0].ID, nil, true); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "list_not_empty") {
		t.Fatalf("deleting a list with guests needs force: %d %s", rec.Code, rec.Body)
	}
	if rec := c.do(http.MethodGet, "/api/v1/events/"+uuid.NewString()+"/guests", nil, false); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown event: %d", rec.Code)
	}
}

func (c *client) upload(path, preset string, mapping map[string]string, csvText string) *httptest.ResponseRecorder {
	c.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("preset", preset)
	if mapping != nil {
		m, _ := json.Marshal(mapping)
		_ = mw.WriteField("mapping", string(m))
	}
	fw, _ := mw.CreateFormFile("file", "export.csv")
	_, _ = fw.Write([]byte(csvText))
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, path, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Origin", origin)
	req.Header.Set(auth.CSRFHeader, "1")
	req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: c.cookie})
	rec := httptest.NewRecorder()
	c.h.ServeHTTP(rec, req)
	return rec
}

func TestAttendeeImportAPI(t *testing.T) {
	h, svc, _ := stack(t)
	ctx := context.Background()
	setup, _ := svc.Bootstrap(ctx, identity.BootstrapInput{OrgName: "Nachtwerk", Slug: "nachtwerk", OwnerEmail: "o@n.example", OwnerName: "O"})
	_ = svc.CompleteSetup(ctx, setup, "the owner passphrase")
	c := &client{t: t, h: h}
	c.do(http.MethodPost, "/api/v1/auth/login", map[string]string{"email": "o@n.example", "password": "the owner passphrase"}, true)
	start := time.Unix(time.Now().Add(72*time.Hour).Unix()/3600*3600, 0).UTC()
	rec := c.do(http.MethodPost, "/api/v1/events", map[string]any{"title": "Klubnacht", "starts_at": start, "ends_at": start.Add(8 * time.Hour),
		"timezone": "Europe/Berlin", "city": "Berlin"}, true)
	var ev struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &ev)
	path := "/api/v1/events/" + ev.ID + "/attendees/import"
	csvText := "\xef\xbb\xbfOrder ID;Ticket ID;First name;Last name;Email;Ticket type;Barcode;Status\n9001;T-1;Lena;Vogt;lena@example.org;Tier 1;RA-1;Valid\n9002;T-2;Kofi;Mensah;;Tier 2;RA-2;Refunded\n"

	// Without dry_run=false nothing is written.
	rec = c.upload(path, "ra", nil, csvText)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"dry_run":true`) || !strings.Contains(rec.Body.String(), `"positions_new":2`) ||
		!strings.Contains(rec.Body.String(), `"name":"Le… V…"`) || strings.Contains(rec.Body.String(), "Vogt") {
		t.Fatalf("dry run: %d %s", rec.Code, rec.Body)
	}
	if rec := c.do(http.MethodGet, "/api/v1/events/"+ev.ID+"/guests", nil, false); !strings.Contains(rec.Body.String(), `"tickets":[]`) {
		t.Fatalf("dry run wrote tickets: %s", rec.Body)
	}
	rec = c.upload(path+"?dry_run=false", "ra", nil, csvText)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"dry_run":false`) || !strings.Contains(rec.Body.String(), `"import_id":"`) {
		t.Fatalf("import: %d %s", rec.Code, rec.Body)
	}
	rec = c.do(http.MethodGet, "/api/v1/events/"+ev.ID+"/guests", nil, false)
	if !strings.Contains(rec.Body.String(), `"name":"Lena Vogt"`) || !strings.Contains(rec.Body.String(), `"tickets":1`) || strings.Contains(rec.Body.String(), "RA-1") {
		t.Fatalf("tickets in the guest table (never their barcode): %s", rec.Body)
	}

	// JSON rows with an explicit generic mapping.
	rec = c.do(http.MethodPost, path+"?dry_run=true", map[string]any{"preset": "generic", "mapping": map[string]string{"name": "Guest", "order_ref": "Ref"},
		"rows": []map[string]string{{"Guest": "Anna", "Ref": "G1"}, {"Guest": "", "Ref": "G2"}}}, true)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"rejected":[{"line":2,"reason":"no name or email"}]`) {
		t.Fatalf("json rows: %d %s", rec.Code, rec.Body)
	}
	// A preset that finds no key column says what it saw.
	rec = c.upload(path, "dice", nil, "Guest,Notes\nA,b\n")
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"error":"mapping_incomplete"`) || !strings.Contains(rec.Body.String(), `"headers":["Guest","Notes"]`) {
		t.Fatalf("mapping error: %d %s", rec.Code, rec.Body)
	}
	if rec := c.upload(path, "dice", nil, "Name,Order ID\n"); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "no rows") {
		t.Fatalf("empty export: %d %s", rec.Code, rec.Body)
	}
	if rec := c.upload(path, "dice", nil, strings.Repeat("x", guest.MaxImportBytes+128<<10)); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized upload: %d %s", rec.Code, rec.Body)
	}
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader("a,b"))
	req.Header.Set("Content-Type", "text/csv")
	req.Header.Set("Origin", origin)
	req.Header.Set(auth.CSRFHeader, "1")
	req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: c.cookie})
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("raw CSV body: %d", rr.Code)
	}
	anon := &client{t: t, h: h}
	if rec := anon.upload(path, "ra", nil, csvText); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous import: %d", rec.Code)
	}
}
