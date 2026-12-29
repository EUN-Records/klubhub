package identity_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/klubhub/dj/api/internal/platform/auth"
	"github.com/klubhub/dj/api/internal/platform/authz"
	"github.com/klubhub/dj/api/internal/promoter/identity"
)

// newEvent inserts a minimal event for the owner's organisation (fixture,
// as the schema owner; the events service is tested in its own package).
func newEvent(t *testing.T, org string) uuid.UUID {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	start := time.Now().Add(24 * time.Hour)
	if _, err := testDB.Owner.Exec(context.Background(), `INSERT INTO events (id, tenant_id, title, slug, starts_at, ends_at, timezone, city)
	  VALUES ($1, $2, 'Night', $3, $4, $5, 'UTC', 'Berlin')`, id, org, "night-"+id.String()[24:], start, start.Add(6*time.Hour)); err != nil {
		t.Fatal(err)
	}
	return id
}

func ownerPrincipal(t *testing.T, svc *identity.Service) authz.Principal {
	t.Helper()
	bootstrapOwner(t, svc)
	res, err := svc.Login(context.Background(), identity.LoginInput{Email: "owner@nachtwerk.example", Password: ownerPass})
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: res.Cookie})
	p, err := svc.Authenticate(r)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestDoorDeviceAndPinYieldEventScopedSession(t *testing.T) {
	svc, c := fresh(t)
	owner := ownerPrincipal(t, svc)
	ctx := context.Background()
	event := newEvent(t, owner.OrgID)

	device, err := svc.RegisterDoorDevice(ctx, owner, "Door iPhone 1")
	if err != nil {
		t.Fatal(err)
	}
	pin, err := svc.SetDoorPIN(ctx, owner, event, c.t.Add(18*time.Hour))
	if err != nil || len(pin) != 6 {
		t.Fatalf("pin %q %v", pin, err)
	}
	res, err := svc.DoorLogin(ctx, device.Token, event, pin)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: res.Cookie})
	p, err := svc.Authenticate(r)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Roles) != 1 || p.Roles[0] != "door" || p.EventScope != event.String() || p.DeviceID == "" {
		t.Fatalf("door principal %+v", p)
	}
	if !res.Expires.Equal(c.t.Add(18 * time.Hour)) {
		t.Fatalf("door session must end with the PIN window, got %v", res.Expires)
	}
}

func TestDoorLoginRefusesUnknownDevicesAndLocksOutPINGuessing(t *testing.T) {
	svc, c := fresh(t)
	owner := ownerPrincipal(t, svc)
	ctx := context.Background()
	event := newEvent(t, owner.OrgID)
	device, _ := svc.RegisterDoorDevice(ctx, owner, "Door 1")
	pin, _ := svc.SetDoorPIN(ctx, owner, event, c.t.Add(10*time.Hour))

	fake, _ := auth.NewSessionToken(uuid.MustParse(owner.OrgID))
	if _, err := svc.DoorLogin(ctx, fake.Cookie, event, pin); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatalf("an unregistered device must be refused, got %v", err)
	}
	wrong := "000000"
	if wrong == pin {
		wrong = "111111"
	}
	for range 4 {
		if _, err := svc.DoorLogin(ctx, device.Token, event, wrong); !errors.Is(err, identity.ErrInvalidCredentials) {
			t.Fatalf("wrong pin: %v", err)
		}
	}
	// The 5th wrong try locks the PIN and already says so.
	var locked *identity.PINLockedError
	if _, err := svc.DoorLogin(ctx, device.Token, event, wrong); !errors.As(err, &locked) || !locked.Until.Equal(c.t.Add(15*time.Minute)) {
		t.Fatalf("the 5th wrong PIN must lock for 15 minutes, got %v", err)
	}
	if _, err := svc.DoorLogin(ctx, device.Token, event, pin); !errors.As(err, &locked) || locked.Wait != 15*time.Minute {
		t.Fatalf("PIN guessing must lock the device out, even for the right PIN, got %v", err)
	}
	// An unknown device still learns nothing about the lock.
	if _, err := svc.DoorLogin(ctx, fake.Cookie, event, pin); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatalf("an unregistered device must not see the lock, got %v", err)
	}
	st, err := svc.DoorPINStatus(ctx, owner, event)
	if err != nil || st.Staff == nil || st.Staff.LockedUntil == nil || !st.Staff.LockedUntil.Equal(c.t.Add(15*time.Minute)) {
		t.Fatalf("pin status must report the lock: %+v %v", st, err)
	}
	c.t = c.t.Add(16 * time.Minute)
	if st, _ = svc.DoorPINStatus(ctx, owner, event); st.Staff == nil || st.Staff.LockedUntil != nil {
		t.Fatalf("a lock in the past is not reported: %+v", st)
	}
	if _, err := svc.DoorLogin(ctx, device.Token, event, pin); err != nil {
		t.Fatalf("lockout must expire: %v", err)
	}
}

func TestANewStaffPINUnlocksTheDoorAtOnce(t *testing.T) {
	svc, c := fresh(t)
	owner := ownerPrincipal(t, svc)
	ctx := context.Background()
	event := newEvent(t, owner.OrgID)
	device, _ := svc.RegisterDoorDevice(ctx, owner, "Door 1")
	pin, _ := svc.SetDoorPIN(ctx, owner, event, c.t.Add(10*time.Hour))
	wrong := "000000"
	if wrong == pin {
		wrong = "111111"
	}
	for range 5 {
		_, _ = svc.DoorLogin(ctx, device.Token, event, wrong)
	}
	var locked *identity.PINLockedError
	if _, err := svc.DoorLogin(ctx, device.Token, event, pin); !errors.As(err, &locked) {
		t.Fatalf("locked: %v", err)
	}
	pin, _ = svc.SetDoorPIN(ctx, owner, event, c.t.Add(10*time.Hour))
	if _, err := svc.DoorLogin(ctx, device.Token, event, pin); err != nil {
		t.Fatalf("a manager unlocks the door by generating a new PIN: %v", err)
	}
}

func TestRevokedDeviceAndExpiredPINAreRefused(t *testing.T) {
	svc, c := fresh(t)
	owner := ownerPrincipal(t, svc)
	ctx := context.Background()
	event := newEvent(t, owner.OrgID)
	device, _ := svc.RegisterDoorDevice(ctx, owner, "Door 1")
	pin, _ := svc.SetDoorPIN(ctx, owner, event, c.t.Add(time.Hour))

	c.t = c.t.Add(2 * time.Hour)
	if _, err := svc.DoorLogin(ctx, device.Token, event, pin); !errors.Is(err, identity.ErrPINExpired) {
		t.Fatalf("an expired PIN must be refused as expired, got %v", err)
	}
	fake, _ := auth.NewSessionToken(uuid.MustParse(owner.OrgID))
	if _, err := svc.DoorLogin(ctx, fake.Cookie, event, pin); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatalf("an unregistered device must not learn that the PIN expired, got %v", err)
	}
	pin, _ = svc.SetDoorPIN(ctx, owner, event, c.t.Add(time.Hour))
	if err := svc.RevokeDoorDevice(ctx, owner, device.ID); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{pin, ""} {
		if _, err := svc.DoorLogin(ctx, device.Token, event, p); !errors.Is(err, identity.ErrDeviceRevoked) {
			t.Fatalf("a revoked device must be told so (pin %q), got %v", p, err)
		}
	}
	if _, err := svc.DoorLogin(ctx, fake.Cookie, event, ""); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatalf("an unregistered device must learn nothing, got %v", err)
	}
}

// The HTTP contract of the door login errors (see handler.go fail).
func TestDoorLoginErrorResponses(t *testing.T) {
	svc, c := fresh(t)
	owner := ownerPrincipal(t, svc)
	ctx := context.Background()
	event := newEvent(t, owner.OrgID)
	device, _ := svc.RegisterDoorDevice(ctx, owner, "Door 1")
	pin, _ := svc.SetDoorPIN(ctx, owner, event, c.t.Add(time.Hour))
	engine, err := authz.New(ctx)
	if err != nil {
		t.Fatal(err)
	}
	mux := chi.NewRouter()
	identity.NewHandler(svc).Mount(mux, engine, authz.NewRegistry(), nil)
	login := func(p string) (*httptest.ResponseRecorder, map[string]string) {
		body, _ := json.Marshal(map[string]string{"device_token": device.Token, "event_id": event.String(), "pin": p})
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/door/login", bytes.NewReader(body)))
		var out map[string]string
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w, out
	}
	wrong := "000000"
	if wrong == pin {
		wrong = "111111"
	}
	if w, out := login(wrong); w.Code != http.StatusUnauthorized || out["error"] != "invalid_credentials" {
		t.Fatalf("wrong PIN: %d %v", w.Code, out)
	}
	for range 3 {
		login(wrong)
	}
	// The door app's "am I revoked?" check must not use up a PIN try.
	for range 5 {
		if w, out := login(""); w.Code != http.StatusUnauthorized || out["error"] != "invalid_credentials" {
			t.Fatalf("empty PIN: %d %v", w.Code, out)
		}
	}
	w, out := login(wrong)
	if w.Code != http.StatusTooManyRequests || out["error"] != "pin_locked" || w.Header().Get("Retry-After") != "900" {
		t.Fatalf("locked: %d %v %q", w.Code, out, w.Header().Get("Retry-After"))
	}
	if until, err := time.Parse(time.RFC3339, out["retry_after"]); err != nil || !until.Equal(c.t.Add(15*time.Minute)) {
		t.Fatalf("retry_after %q %v", out["retry_after"], err)
	}
	c.t = c.t.Add(2 * time.Hour)
	if w, out := login(pin); w.Code != http.StatusUnauthorized || out["error"] != "pin_expired" {
		t.Fatalf("expired: %d %v", w.Code, out)
	}
	if err := svc.RevokeDoorDevice(ctx, owner, device.ID); err != nil {
		t.Fatal(err)
	}
	if w, out := login(""); w.Code != http.StatusUnauthorized || out["error"] != "device_revoked" {
		t.Fatalf("revoked: %d %v", w.Code, out)
	}
}

func TestManagerPINIsSeparateFromTheStaffPIN(t *testing.T) {
	svc, c := fresh(t)
	owner := ownerPrincipal(t, svc)
	ctx := context.Background()
	event := newEvent(t, owner.OrgID)
	device, _ := svc.RegisterDoorDevice(ctx, owner, "Door 1")

	st, err := svc.DoorPINStatus(ctx, owner, event)
	if err != nil || st.Staff != nil || st.Manager != nil {
		t.Fatalf("no PINs yet: %+v %v", st, err)
	}
	staff, _ := svc.SetDoorPIN(ctx, owner, event, c.t.Add(10*time.Hour))
	manager, err := svc.SetManagerPIN(ctx, owner, event, c.t.Add(8*time.Hour))
	if err != nil || len(manager) != 6 {
		t.Fatalf("manager pin %q %v", manager, err)
	}
	if manager != staff {
		if _, err := svc.DoorLogin(ctx, device.Token, event, manager); !errors.Is(err, identity.ErrInvalidCredentials) {
			t.Fatalf("the manager PIN must not open a door session, got %v", err)
		}
	}
	if _, err := svc.DoorLogin(ctx, device.Token, event, staff); err != nil {
		t.Fatalf("setting the manager PIN must keep the staff PIN: %v", err)
	}
	st, _ = svc.DoorPINStatus(ctx, owner, event)
	if st.Staff == nil || !st.Staff.ValidUntil.Equal(c.t.Add(10*time.Hour)) || st.Manager == nil || !st.Manager.ValidUntil.Equal(c.t.Add(8*time.Hour)) {
		t.Fatalf("pin status: %+v", st)
	}
	c.t = c.t.Add(9 * time.Hour)
	if st, _ = svc.DoorPINStatus(ctx, owner, event); st.Manager != nil || st.Staff == nil {
		t.Fatalf("an expired PIN is reported as none: %+v", st)
	}
}

func TestDoorDeviceList(t *testing.T) {
	svc, _ := fresh(t)
	owner := ownerPrincipal(t, svc)
	ctx := context.Background()
	a, _ := svc.RegisterDoorDevice(ctx, owner, "Door A")
	b, _ := svc.RegisterDoorDevice(ctx, owner, "Door B")
	if err := svc.RevokeDoorDevice(ctx, owner, a.ID); err != nil {
		t.Fatal(err)
	}
	list, err := svc.DoorDevices(ctx, owner)
	if err != nil || len(list) != 2 || list[0].ID != b.ID || list[0].RevokedAt != nil || list[1].RevokedAt == nil {
		t.Fatalf("devices (active first): %+v %v", list, err)
	}
}

func TestPairingCodeRegistersOnePhoneOnce(t *testing.T) {
	svc, c := fresh(t)
	owner := ownerPrincipal(t, svc)
	ctx := context.Background()
	event := newEvent(t, owner.OrgID)
	pin, err := svc.SetDoorPIN(ctx, owner, event, c.t.Add(10*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	newCode := func() identity.DoorPairing {
		t.Helper()
		p, err := svc.CreateDoorPairing(ctx, owner, event, " Back door ")
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	refused := func(why, code string) {
		t.Helper()
		if _, err := svc.PairDoorDevice(ctx, code, nil); !errors.Is(err, identity.ErrInvalidLink) {
			t.Fatalf("%s: want ErrInvalidLink, got %v", why, err)
		}
	}

	p := newCode()
	// Typed by hand: lower case and spaces instead of the dash.
	d, err := svc.PairDoorDevice(ctx, " "+strings.ToLower(strings.ReplaceAll(p.Code, "-", " ")), bytes.Repeat([]byte{7}, 32))
	if err != nil || d.ID != p.ID || d.Label != "Back door" || d.Event.ID != event || d.Event.Title != "Night" || d.OrgID.String() != owner.OrgID {
		t.Fatalf("paired: %+v %v", d, err)
	}
	if _, err := svc.DoorLogin(ctx, d.Token, event, pin); err != nil {
		t.Fatalf("the paired phone logs in with the PIN: %v", err)
	}
	refused("used", p.Code)
	refused("unknown", "00000-00000")
	refused("malformed", "")

	p = newCode()
	if err := svc.RevokeDoorDevice(ctx, owner, p.ID); err != nil {
		t.Fatal(err)
	}
	refused("cancelled", p.Code)

	p = newCode()
	c.t = c.t.Add(10 * time.Minute)
	refused("expired", p.Code)

	if err := svc.RevokeDoorDevice(ctx, owner, d.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.DoorLogin(ctx, d.Token, event, pin); !errors.Is(err, identity.ErrDeviceRevoked) {
		t.Fatalf("a revoked paired phone: %v", err)
	}
	if _, err := svc.CreateDoorPairing(ctx, owner, uuid.New(), "Door"); !errors.Is(err, identity.ErrInvalidInput) {
		t.Fatalf("an unknown event: %v", err)
	}
	if _, err := svc.CreateDoorPairing(ctx, owner, event, " "); !errors.Is(err, identity.ErrInvalidInput) {
		t.Fatalf("an empty label: %v", err)
	}
}

func wrongPIN(pin string) string {
	if pin == "000000" {
		return "111111"
	}
	return "000000"
}

func TestWrongPINsLockOnlyThePhoneThatTypedThem(t *testing.T) {
	svc, c := fresh(t)
	owner := ownerPrincipal(t, svc)
	ctx := context.Background()
	event, other := newEvent(t, owner.OrgID), newEvent(t, owner.OrgID)
	pin, _ := svc.SetDoorPIN(ctx, owner, event, c.t.Add(10*time.Hour))
	otherPIN, _ := svc.SetDoorPIN(ctx, owner, other, c.t.Add(10*time.Hour))
	phones := make([]identity.DoorDevice, 5)
	for i := range phones {
		phones[i], _ = svc.RegisterDoorDevice(ctx, owner, "Door "+string(rune('1'+i)))
	}
	try := func(d identity.DoorDevice, p string) error {
		_, err := svc.DoorLogin(ctx, d.Token, event, p)
		return err
	}
	isLocked := func(err error) bool {
		var locked *identity.PINLockedError
		return errors.As(err, &locked)
	}
	status := func() identity.PINWindow {
		t.Helper()
		st, err := svc.DoorPINStatus(ctx, owner, event)
		if err != nil || st.Staff == nil {
			t.Fatalf("status %+v %v", st, err)
		}
		return *st.Staff
	}

	// Logging in to another event must not reset the count for this one.
	for range 4 {
		_ = try(phones[0], wrongPIN(pin))
	}
	if _, err := svc.DoorLogin(ctx, phones[0].Token, other, otherPIN); err != nil {
		t.Fatal(err)
	}
	if err := try(phones[0], wrongPIN(pin)); !isLocked(err) {
		t.Fatalf("the 5th wrong try locks: %v", err)
	}
	if err := try(phones[0], pin); !isLocked(err) {
		t.Fatalf("the locked phone is refused even with the right PIN: %v", err)
	}
	if err := try(phones[4], pin); err != nil {
		t.Fatalf("the other phones still log in: %v", err)
	}
	if st := status(); st.LockedUntil == nil || len(st.LockedDevices) != 1 || st.LockedDevices[0] != "Door 1" {
		t.Fatalf("the status names the locked phone: %+v", st)
	}

	// Four phones locked at once lock the PIN for every phone.
	for _, d := range phones[1:4] {
		c.t = c.t.Add(time.Minute)
		for range 5 {
			_ = try(d, wrongPIN(pin))
		}
	}
	var locked *identity.PINLockedError
	if err := try(phones[4], pin); !errors.As(err, &locked) || locked.Wait != 12*time.Minute {
		t.Fatalf("four locked phones lock all, until the first lock ends: %v", err)
	}
	if st := status(); st.LockedUntil == nil || !st.LockedUntil.Equal(locked.Until) || st.LockedDevices != nil {
		t.Fatalf("a lock for every phone names none: %+v", st)
	}

	// Revoking one of them opens the door again for the others.
	if err := svc.RevokeDoorDevice(ctx, owner, phones[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := try(phones[4], pin); err != nil {
		t.Fatalf("after revoking a locked phone: %v", err)
	}
	if err := try(phones[1], pin); !isLocked(err) {
		t.Fatalf("the remaining locks stand: %v", err)
	}
	// A new manager PIN changes nothing for the staff PIN's locks.
	if _, err := svc.SetManagerPIN(ctx, owner, event, c.t.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := try(phones[1], pin); !isLocked(err) {
		t.Fatalf("a manager PIN must not lift the staff lock: %v", err)
	}
}

func TestParallelWrongPINsCannotPassTheLimit(t *testing.T) {
	svc, c := fresh(t)
	owner := ownerPrincipal(t, svc)
	ctx := context.Background()
	event := newEvent(t, owner.OrgID)
	device, _ := svc.RegisterDoorDevice(ctx, owner, "Door 1")
	pin, _ := svc.SetDoorPIN(ctx, owner, event, c.t.Add(10*time.Hour))
	errs := make(chan error, 12)
	for range cap(errs) {
		go func() {
			_, err := svc.DoorLogin(ctx, device.Token, event, wrongPIN(pin))
			errs <- err
		}()
	}
	wrong := 0
	for range cap(errs) {
		if err := <-errs; errors.Is(err, identity.ErrInvalidCredentials) {
			wrong++
		} else if locked := new(identity.PINLockedError); !errors.As(err, &locked) {
			t.Fatal(err)
		}
	}
	if wrong != 4 {
		t.Fatalf("%d tries were judged before the lock, want 4 and the one that locks", wrong)
	}
}

func TestRemovingAMemberRevokesTheDoorPhonesTheyAdded(t *testing.T) {
	svc, c := fresh(t)
	owner := ownerPrincipal(t, svc)
	ctx := context.Background()
	event := newEvent(t, owner.OrgID)
	pin, _ := svc.SetDoorPIN(ctx, owner, event, c.t.Add(10*time.Hour))
	invite, err := svc.Invite(ctx, owner, "booker@nachtwerk.example", "booker")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.AcceptInvite(ctx, invite, "Bo Booker", "the booker's own passphrase"); err != nil {
		t.Fatal(err)
	}
	res, err := svc.Login(ctx, identity.LoginInput{Email: "booker@nachtwerk.example", Password: "the booker's own passphrase"})
	if err != nil {
		t.Fatal(err)
	}
	r, _ := authenticate(svc, res.Cookie)
	booker, err := svc.Authenticate(r)
	if err != nil {
		t.Fatal(err)
	}
	pair := func(by authz.Principal) identity.PairedDevice {
		t.Helper()
		p, err := svc.CreateDoorPairing(ctx, by, event, "Door")
		if err != nil {
			t.Fatal(err)
		}
		d, err := svc.PairDoorDevice(ctx, p.Code, nil)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	theirs, ours := pair(booker), pair(owner)
	registered, err := svc.RegisterDoorDevice(ctx, booker, "Browser")
	if err != nil {
		t.Fatal(err)
	}
	session, err := svc.DoorLogin(ctx, theirs.Token, event, pin)
	if err != nil {
		t.Fatal(err)
	}
	theirCode, _ := svc.CreateDoorPairing(ctx, booker, event, "Later")
	ourCode, _ := svc.CreateDoorPairing(ctx, owner, event, "Later")

	if err := svc.RemoveMember(ctx, owner, uuid.MustParse(strings.TrimPrefix(booker.Sub, "local:"))); err != nil {
		t.Fatal(err)
	}
	r, _ = authenticate(svc, session.Cookie)
	if p, err := svc.Authenticate(r); err == nil {
		t.Fatalf("the open door session must end: %+v", p)
	}
	for _, token := range []string{theirs.Token, registered.Token} {
		if _, err := svc.DoorLogin(ctx, token, event, pin); !errors.Is(err, identity.ErrDeviceRevoked) {
			t.Fatalf("their phone: %v", err)
		}
	}
	if _, err := svc.PairDoorDevice(ctx, theirCode.Code, nil); !errors.Is(err, identity.ErrInvalidLink) {
		t.Fatalf("their unused code: %v", err)
	}
	if _, err := svc.DoorLogin(ctx, ours.Token, event, pin); err != nil {
		t.Fatalf("other phones keep working: %v", err)
	}
	if _, err := svc.PairDoorDevice(ctx, ourCode.Code, nil); err != nil {
		t.Fatalf("other codes keep working: %v", err)
	}
}

func TestPairedPhoneOnlyWorksForItsEvent(t *testing.T) {
	svc, c := fresh(t)
	owner := ownerPrincipal(t, svc)
	ctx := context.Background()
	event, other := newEvent(t, owner.OrgID), newEvent(t, owner.OrgID)
	ends := c.t.Add(8 * time.Hour).Truncate(time.Second)
	if _, err := testDB.Owner.Exec(ctx, `UPDATE events SET starts_at = $2, ends_at = $3 WHERE id = $1`, event, c.t, ends); err != nil {
		t.Fatal(err)
	}
	pin, err := svc.SetDoorPIN(ctx, owner, event, c.t.Add(30*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	otherPIN, err := svc.SetDoorPIN(ctx, owner, other, c.t.Add(30*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	code, err := svc.CreateDoorPairing(ctx, owner, event, "Door")
	if err != nil {
		t.Fatal(err)
	}
	phone, err := svc.PairDoorDevice(ctx, code.Code, nil)
	if err != nil {
		t.Fatal(err)
	}
	browser, err := svc.RegisterDoorDevice(ctx, owner, "Browser")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := svc.DoorLogin(ctx, phone.Token, other, otherPIN); !errors.Is(err, identity.ErrDeviceWrongEvent) {
		t.Fatalf("another event: %v", err)
	}
	over := ends.Add(6 * time.Hour)
	c.t = over.Add(-time.Second) // the party ran late
	res, err := svc.DoorLogin(ctx, phone.Token, event, pin)
	if err != nil || !res.Expires.Equal(over) {
		t.Fatalf("its event, late: session until %v, want %v: %v", res.Expires, over, err)
	}
	c.t = over
	r, _ := authenticate(svc, res.Cookie)
	if p, err := svc.Authenticate(r); err == nil {
		t.Fatalf("the session ends with the event: %+v", p)
	}
	if _, err := svc.DoorLogin(ctx, phone.Token, event, pin); !errors.Is(err, identity.ErrDeviceWrongEvent) {
		t.Fatalf("the event is over: %v", err)
	}
	if _, err := svc.CreateDoorPairing(ctx, owner, event, "Late"); !errors.Is(err, identity.ErrEventOver) {
		t.Fatalf("a code for an event that is over: %v", err)
	}
	for id, p := range map[uuid.UUID]string{event: pin, other: otherPIN} {
		if _, err := svc.DoorLogin(ctx, browser.Token, id, p); err != nil {
			t.Fatalf("a browser registered by a member works for any event: %v", err)
		}
	}
	list, err := svc.DoorDevices(ctx, owner)
	if err != nil || len(list) != 2 {
		t.Fatalf("devices: %+v %v", list, err)
	}
	for _, d := range list {
		if bound := d.EventID != nil && *d.EventID == event && d.EventTitle != nil && *d.EventTitle == "Night"; bound != (d.ID == phone.ID) {
			t.Fatalf("event of %s: %+v", d.Label, d)
		}
	}
}

func TestAddingAndRevokingADoorDeviceIsAudited(t *testing.T) {
	svc, _ := fresh(t)
	owner := ownerPrincipal(t, svc)
	ctx := context.Background()
	event := newEvent(t, owner.OrgID)
	newCode := func() identity.DoorPairing {
		t.Helper()
		p, err := svc.CreateDoorPairing(ctx, owner, event, "Anna's phone")
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	revoke := func(id uuid.UUID) {
		t.Helper()
		if err := svc.RevokeDoorDevice(ctx, owner, id); err != nil {
			t.Fatal(err)
		}
	}
	used, cancelled := newCode(), newCode()
	if _, err := svc.PairDoorDevice(ctx, used.Code, nil); err != nil {
		t.Fatal(err)
	}
	browser, err := svc.RegisterDoorDevice(ctx, owner, "Browser")
	if err != nil {
		t.Fatal(err)
	}
	revoke(cancelled.ID)
	revoke(used.ID)
	revoke(used.ID) // changes nothing, so it is not logged again
	revoke(uuid.New())

	phone := "device:" + used.ID.String()
	for id, want := range map[uuid.UUID][]string{
		used.ID:      {owner.Sub + " code_created", phone + " added", owner.Sub + " revoked"},
		cancelled.ID: {owner.Sub + " code_created", owner.Sub + " code_cancelled"},
		browser.ID:   {owner.Sub + " added"},
	} {
		var got []string
		if err := testDB.Owner.QueryRow(ctx, `SELECT array_agg(actor_id || ' ' || replace(action, 'door_device.', '') ORDER BY id)
		  FROM audit_log WHERE resource = $1`, "door_device:"+id.String()).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("audit of %s: %v, want %v", id, got, want)
		}
	}
	var all, named int
	if err := testDB.Owner.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE audit_log::text LIKE '%Anna%') FROM audit_log
	  WHERE action LIKE 'door_device.%' AND tenant_id = $1`, owner.OrgID).Scan(&all, &named); err != nil || all != 6 || named != 0 {
		t.Fatalf("%d entries, %d with the phone's name: %v", all, named, err)
	}
}
