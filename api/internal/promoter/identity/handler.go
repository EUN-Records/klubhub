package identity

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/klubhub/dj/api/internal/platform/auth"
	"github.com/klubhub/dj/api/internal/platform/authz"
	"github.com/klubhub/dj/api/internal/promoter/retention"
	"github.com/klubhub/dj/api/internal/promoter/sealed"
)

const maxBody = 16 << 10

// Handler exposes the identity endpoints under /api/v1.
type Handler struct{ svc *Service }

// NewHandler builds the HTTP adapter for svc.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Mount registers every identity route through the authz guard.
func (h *Handler) Mount(r chi.Router, e *authz.Engine, reg *authz.Registry, onDeny authz.Denied) {
	pub := func(method, pattern string, fn http.HandlerFunc) {
		e.Handle(r, reg, authz.Route{Method: method, Pattern: pattern, Public: true}, fn, onDeny)
	}
	guarded := func(method, pattern, action, resource string, fn http.HandlerFunc) {
		e.Handle(r, reg, authz.Route{Method: method, Pattern: pattern, Action: action, ResourceType: resource}, fn, onDeny)
	}
	pub(http.MethodPost, "/api/v1/auth/login", h.login)
	pub(http.MethodPost, "/api/v1/auth/logout", h.logout)
	pub(http.MethodGet, "/api/v1/auth/me", h.me)
	pub(http.MethodPost, "/api/v1/auth/setup", h.setup)
	pub(http.MethodPost, "/api/v1/auth/invites/accept", h.acceptInvite)
	pub(http.MethodPost, "/api/v1/door/login", h.doorLogin)
	pub(http.MethodPost, "/api/v1/door/pair", h.pairDevice)

	guarded(http.MethodGet, "/api/v1/org", "org.read", "org", h.org)
	guarded(http.MethodPut, "/api/v1/org/profile", "org.update", "org", h.updateProfile)
	guarded(http.MethodPost, "/api/v1/auth/totp/enroll", "account.self", "account", h.totpEnroll)
	guarded(http.MethodPost, "/api/v1/auth/totp/confirm", "account.self", "account", h.totpConfirm)
	guarded(http.MethodPost, "/api/v1/members/invites", "member.manage", "member", h.invite)
	guarded(http.MethodDelete, "/api/v1/members/{userID}", "member.manage", "member", h.removeMember)
	guarded(http.MethodPost, "/api/v1/events/{eventID}/emergency-erase", "event.emergency_erase", "event", h.emergencyErase)
	guarded(http.MethodPost, "/api/v1/door/devices", "door.device.manage", "door_device", h.registerDevice)
	guarded(http.MethodPost, "/api/v1/door/pairings", "door.device.manage", "door_device", h.createPairing)
	guarded(http.MethodDelete, "/api/v1/door/devices/{deviceID}", "door.device.manage", "door_device", h.revokeDevice)
	guarded(http.MethodGet, "/api/v1/door/devices", "door.device.manage", "door_device", h.listDevices)
	guarded(http.MethodPost, "/api/v1/door/events/{eventID}/pin", "door.device.manage", "door_pin", h.setPIN)
	guarded(http.MethodGet, "/api/v1/door/events/{eventID}/pin", "door.device.manage", "door_pin", h.pinStatus)
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_body"})
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, err error) {
	var perr *ProfileError
	var locked *PINLockedError
	var inv *retention.InvalidError
	switch {
	case errors.As(err, &inv):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "invalid", "field": inv.Field, "problem": inv.Problem})
	case errors.As(err, &locked):
		// 429 (not 423): the lock is a rate limit on PIN guessing and lifts by
		// itself; Retry-After (seconds) and retry_after (RFC 3339) say when.
		secs := int(math.Ceil(locked.Wait.Seconds()))
		w.Header().Set("Retry-After", strconv.Itoa(max(secs, 1)))
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "pin_locked", "retry_after": locked.Until.UTC().Format(time.RFC3339)})
	case errors.Is(err, ErrMemberNotFound), errors.Is(err, retention.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
	case errors.Is(err, ErrCannotRemoveSelf):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "cannot_remove_self"})
	case errors.Is(err, ErrLastOwner):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "last_owner"})
	case errors.Is(err, ErrOwnerRequired):
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "owner_required"})
	case errors.Is(err, retention.ErrEventPurged):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "event_purged"})
	case errors.Is(err, ErrPINExpired):
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "pin_expired"})
	case errors.Is(err, ErrDeviceRevoked):
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "device_revoked"})
	case errors.Is(err, ErrDeviceWrongEvent):
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "device_wrong_event"})
	case errors.Is(err, ErrEventOver):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "event_over"})
	case errors.As(err, &perr):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "invalid", "field": perr.Field, "problem": perr.Problem})
	case errors.Is(err, ErrTOTPRequired):
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "totp_required"})
	case errors.Is(err, ErrInvalidCredentials):
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_credentials"})
	case errors.Is(err, ErrInvalidLink):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_link"})
	case errors.Is(err, ErrWeakPassword):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "weak_password"})
	case errors.Is(err, ErrInvalidRole), errors.Is(err, ErrInvalidInput):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_input"})
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal"})
	}
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		TOTP     string `json:"totp"`
	}
	if !decode(w, r, &in) {
		return
	}
	res, err := h.svc.Login(r.Context(), LoginInput{Email: in.Email, Password: in.Password, TOTP: in.TOTP})
	if err != nil {
		fail(w, err)
		return
	}
	auth.SetSessionCookie(w, res.Cookie, res.Expires)
	writeJSON(w, http.StatusOK, map[string]bool{"totp_enrolled": res.TOTPEnrolled})
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(auth.SessionCookie); err == nil {
		_ = h.svc.Logout(r.Context(), c.Value)
	}
	auth.ClearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	p, ok := authz.PrincipalFrom(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthenticated"})
		return
	}
	mfa := slices.ContainsFunc(p.AMR, func(m string) bool { return m == "otp" || m == "mfa" || m == "totp" })
	writeJSON(w, http.StatusOK, map[string]any{
		"sub": p.Sub, "org_id": p.OrgID, "roles": p.Roles, "mfa": mfa,
		"auth_time": p.AuthTime.UTC().Format(time.RFC3339), "event_scope": p.EventScope,
	})
}

func (h *Handler) setup(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := h.svc.CompleteSetup(r.Context(), in.Token, in.Password); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) acceptInvite(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token       string `json:"token"`
		DisplayName string `json:"display_name"`
		Password    string `json:"password"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := h.svc.AcceptInvite(r.Context(), in.Token, in.DisplayName, in.Password); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) org(w http.ResponseWriter, r *http.Request) {
	p, _ := authz.PrincipalFrom(r.Context())
	o, err := h.svc.Org(r.Context(), p)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, o)
}

func (h *Handler) updateProfile(w http.ResponseWriter, r *http.Request) {
	p, _ := authz.PrincipalFrom(r.Context())
	var in Profile
	if !decode(w, r, &in) {
		return
	}
	o, err := h.svc.UpdateProfile(r.Context(), p, in)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, o)
}

func (h *Handler) totpEnroll(w http.ResponseWriter, r *http.Request) {
	p, _ := authz.PrincipalFrom(r.Context())
	_, uri, err := h.svc.EnrollTOTP(r.Context(), p)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"otpauth_uri": uri})
}

func (h *Handler) totpConfirm(w http.ResponseWriter, r *http.Request) {
	p, _ := authz.PrincipalFrom(r.Context())
	var in struct {
		Code string `json:"code"`
	}
	if !decode(w, r, &in) {
		return
	}
	c, err := r.Cookie(auth.SessionCookie)
	if err != nil {
		fail(w, ErrInvalidInput)
		return
	}
	if err := h.svc.ConfirmTOTP(r.Context(), p, c.Value, in.Code); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) invite(w http.ResponseWriter, r *http.Request) {
	p, _ := authz.PrincipalFrom(r.Context())
	var in struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if !decode(w, r, &in) {
		return
	}
	tok, err := h.svc.Invite(r.Context(), p, in.Email, in.Role)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"invite_token": tok})
}

func (h *Handler) registerDevice(w http.ResponseWriter, r *http.Request) {
	p, _ := authz.PrincipalFrom(r.Context())
	var in struct {
		Label     string  `json:"label"`
		PublicKey *string `json:"public_key"` // optional X25519 key for the sealed tier (P2.6)
	}
	if !decode(w, r, &in) {
		return
	}
	pub, err := devicePublicKey(in.PublicKey)
	if err != nil {
		fail(w, err)
		return
	}
	d, err := h.svc.RegisterDoorDeviceWithKey(r.Context(), p, in.Label, pub)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, d)
}

func devicePublicKey(in *string) ([]byte, error) {
	if in == nil {
		return nil, nil
	}
	pub, err := sealed.DecodePublicKey("public_key", *in)
	if err != nil {
		return nil, &ProfileError{Field: "public_key", Problem: "X25519 public key: 32 bytes, base64url"}
	}
	return pub, nil
}

func (h *Handler) createPairing(w http.ResponseWriter, r *http.Request) {
	p, _ := authz.PrincipalFrom(r.Context())
	var in struct {
		EventID uuid.UUID `json:"event_id"`
		Label   string    `json:"label"`
	}
	if !decode(w, r, &in) {
		return
	}
	pairing, err := h.svc.CreateDoorPairing(r.Context(), p, in.EventID, in.Label)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, pairing)
}

func (h *Handler) pairDevice(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code      string  `json:"code"`
		PublicKey *string `json:"public_key"`
	}
	if !decode(w, r, &in) {
		return
	}
	pub, err := devicePublicKey(in.PublicKey)
	if err != nil {
		fail(w, err)
		return
	}
	d, err := h.svc.PairDoorDevice(r.Context(), in.Code, pub)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, d)
}

func (h *Handler) revokeDevice(w http.ResponseWriter, r *http.Request) {
	p, _ := authz.PrincipalFrom(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "deviceID"))
	if err != nil {
		fail(w, ErrInvalidInput)
		return
	}
	if err := h.svc.RevokeDoorDevice(r.Context(), p, id); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) removeMember(w http.ResponseWriter, r *http.Request) {
	p, _ := authz.PrincipalFrom(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "userID"))
	if err != nil {
		fail(w, ErrMemberNotFound)
		return
	}
	if err := h.svc.RemoveMember(r.Context(), p, id); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listDevices(w http.ResponseWriter, r *http.Request) {
	p, _ := authz.PrincipalFrom(r.Context())
	list, err := h.svc.DoorDevices(r.Context(), p)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) setPIN(w http.ResponseWriter, r *http.Request) {
	p, _ := authz.PrincipalFrom(r.Context())
	event, err := uuid.Parse(chi.URLParam(r, "eventID"))
	if err != nil {
		fail(w, ErrInvalidInput)
		return
	}
	var in struct {
		ValidUntil time.Time `json:"valid_until"`
		Manager    bool      `json:"manager"`
	}
	if !decode(w, r, &in) {
		return
	}
	set := h.svc.SetDoorPIN
	if in.Manager {
		set = h.svc.SetManagerPIN
	}
	pin, err := set(r.Context(), p, event, in.ValidUntil)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"pin": pin, "valid_until": in.ValidUntil, "manager": in.Manager})
}

func (h *Handler) pinStatus(w http.ResponseWriter, r *http.Request) {
	p, _ := authz.PrincipalFrom(r.Context())
	event, err := uuid.Parse(chi.URLParam(r, "eventID"))
	if err != nil {
		fail(w, ErrInvalidInput)
		return
	}
	st, err := h.svc.DoorPINStatus(r.Context(), p, event)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (h *Handler) doorLogin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		DeviceToken string    `json:"device_token"`
		EventID     uuid.UUID `json:"event_id"`
		PIN         string    `json:"pin"`
	}
	if !decode(w, r, &in) {
		return
	}
	res, err := h.svc.DoorLogin(r.Context(), in.DeviceToken, in.EventID, in.PIN)
	if err != nil {
		fail(w, err)
		return
	}
	auth.SetSessionCookie(w, res.Cookie, res.Expires)
	w.WriteHeader(http.StatusNoContent)
}
