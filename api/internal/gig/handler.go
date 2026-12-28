package gig

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/klubhub/dj/api/internal/settings"
	"github.com/klubhub/dj/api/internal/tracklist"
	"github.com/shopspring/decimal"
)

// Handler handles HTTP requests for the gig package.
//
// icalSecret holds the high-entropy shared secret that gates the
// unauthenticated calendar.ics and per-gig booking PDF endpoints. It is
// injected via NewHandler from config (Plan B.5) and MUST NOT be compared
// against a hard-coded literal — the previous version of this handler
// compared against the string "ICAL_SECRET" itself, which meant every
// request that supplied the literal "ICAL_SECRET" as `?secret=...` was
// accepted. The secret is now read from config.ICALSecret and the
// comparison uses crypto/subtle.ConstantTimeCompare to mitigate timing
// attacks.
type Handler struct {
	svc             ServiceIface
	settingsRepo    settingsRepoIface
	icalSecret      []byte
	raImportHandler *RAImportHandler
}

// ServiceIface defines the interface exposed by the gig service to the HTTP layer.
type ServiceIface interface {
	GetGigWithRelations(ctx context.Context, id uuid.UUID) (*GigWithRelations, error)
	ListGigsWithRelations(ctx context.Context, f GigFilter) ([]*GigWithRelations, error)
	Tracklists(ctx context.Context, id uuid.UUID) ([]*tracklist.Tracklist, error)
	CreateGig(ctx context.Context, req *GigCreate) (*Gig, error)
	GetGig(ctx context.Context, id uuid.UUID) (*Gig, error)
	ListGigs(ctx context.Context, f GigFilter) ([]*Gig, error)
	UpdateGig(ctx context.Context, id uuid.UUID, req *GigUpdate) (*Gig, error)
	DeleteGig(ctx context.Context, id uuid.UUID) error
	LinkVenue(ctx context.Context, gigID, venueID uuid.UUID, isPrimary bool) error
	LinkContact(ctx context.Context, gigID, contactID uuid.UUID, role string) error
	LinkTracklist(ctx context.Context, gigID, tracklistID uuid.UUID) error
	UnlinkTracklist(ctx context.Context, gigID, tracklistID uuid.UUID) error
	GenerateCalendar(ctx context.Context, config CalendarConfig) (string, error)
	GenerateBookingPDF(ctx context.Context, gigID uuid.UUID, djName string) ([]byte, string, error)
	GetGigDetail(ctx context.Context, id uuid.UUID) (*GigDetailResponse, error)
}

// settingsRepoIface reads the existing server-side settings singleton.
type settingsRepoIface interface {
	GetOrCreate(context.Context) (*settings.UserSettings, error)
	CalendarToken(context.Context) (string, error)
	NewCalendarToken(context.Context) (string, error)
}

// NewHandler creates a Handler backed by the given service. The icalSecret
// is the high-entropy shared secret gating the calendar.ics and booking
// PDF endpoints; an empty secret is rejected at construction so a
// misconfigured deployment fails fast rather than silently disabling
// authentication.
func NewHandler(svc ServiceIface, icalSecret string, settingsRepo settingsRepoIface) *Handler {
	if icalSecret == "" {
		// Fail loud rather than letting every request through. This is
		// almost certainly a deployment misconfiguration: the secret is
		// loaded from config.ICALSecret, which is required by envconfig.
		panic("gig.NewHandler: icalSecret must not be empty (config.ICALSecret unset?")
	}
	return &Handler{svc: svc, icalSecret: []byte(icalSecret), settingsRepo: settingsRepo}
}

// validateICalSecret checks the provided bearer against the configured
// secret using a constant-time comparison. Empty bearers and the
// historical placeholder "ICAL_SECRET" both fail.
func (h *Handler) validateICalSecret(provided string) bool {
	return secretMatches(provided, h.icalSecret)
}

func secretMatches(provided string, want []byte) bool {
	if provided == "" || len(want) == 0 {
		return false
	}
	// Reject the legacy placeholder literal that the previous broken
	// implementation accepted as a valid token.
	if subtle.ConstantTimeCompare([]byte(provided), []byte("ICAL_SECRET")) == 1 {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(provided), want) == 1
}

// Routes returns an http.Handler with all gig routes registered.
func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()

	r.Get("/", h.handleListGigs)
	r.Post("/", h.handleCreateGig)
	r.Get("/autocomplete", h.handleAutocomplete)
	r.Get("/calendar.ics", h.handleCalendarICS)
	r.Get("/calendar-link", h.handleGetCalendarLink)
	r.Post("/calendar-link", h.handleNewCalendarLink)
	r.Get("/{id}", h.handleGetGig)
	r.Put("/{id}", h.handleUpdateGig)
	r.Delete("/{id}", h.handleDeleteGig)
	r.Post("/{id}/link-venue", h.handleLinkVenue)
	r.Post("/{id}/link-contact", h.handleLinkContact)
	r.Get("/{id}/tracklists", h.handleGetGigTracklists)
	r.Post("/{id}/tracklists/{tracklistId}", h.handleLinkTracklist)
	r.Delete("/{id}/tracklists/{tracklistId}", h.handleUnlinkTracklist)
	r.Get("/{id}/pdf", h.handleGetBookingPDF)
	r.Get("/{id}/detail", h.handleGetGigDetail)

	// RA import sub-router. Only mount when it was injected: Routes() on a
	// nil handler mounts fine, then panics on the first request.
	//
	// RA import is on by default and can be turned off (FEATURE_RA_IMPORT=false).
	// When it is off the RA paths answer an explicit 404 — otherwise
	// POST /import-ra would fall through to the /{id} pattern and chi
	// would report 405, leaking that the path shape exists.
	if h.raImportHandler != nil {
		r.Mount("/", h.raImportHandler.Routes())
	} else {
		r.Post("/import-ra", http.NotFound)
		r.Get("/info/{artistSlug}", http.NotFound)
	}

	return r
}

// SetRAImportHandler sets the RA import handler (for dependency injection)
func (h *Handler) SetRAImportHandler(handler *RAImportHandler) {
	h.raImportHandler = handler
}

// handleListGigs returns gigs with optional query filters.
func (h *Handler) handleListGigs(w http.ResponseWriter, r *http.Request) {
	f := GigFilter{}

	if status := r.URL.Query().Get("status"); status != "" {
		s := GigStatus(status)
		f.Status = &s
	}
	if venueID := r.URL.Query().Get("venue_id"); venueID != "" {
		if id, err := uuid.Parse(venueID); err == nil {
			f.VenueID = &id
		}
	}
	if city := r.URL.Query().Get("city"); city != "" {
		f.City = &city
	}
	if feeMin := r.URL.Query().Get("fee_min"); feeMin != "" {
		if amt, err := decimal.NewFromString(feeMin); err == nil {
			f.FeeMin = &amt
		}
	}
	if feeMax := r.URL.Query().Get("fee_max"); feeMax != "" {
		if amt, err := decimal.NewFromString(feeMax); err == nil {
			f.FeeMax = &amt
		}
	}
	if from := r.URL.Query().Get("from"); from != "" {
		if t, err := time.Parse("2006-01-02", from); err == nil {
			f.From = &t
		}
	}
	if to := r.URL.Query().Get("to"); to != "" {
		if t, err := time.Parse("2006-01-02", to); err == nil {
			f.To = &t
		}
	}

	gigs, err := h.svc.ListGigsWithRelations(r.Context(), f)
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.writeJSON(w, http.StatusOK, map[string]interface{}{"data": gigs})
}

// handleCreateGig creates a new gig.
func (h *Handler) handleCreateGig(w http.ResponseWriter, r *http.Request) {
	var body GigCreate
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	gig, err := h.svc.CreateGig(r.Context(), &body)
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.writeJSON(w, http.StatusCreated, map[string]interface{}{"data": gig})
}

// handleGetGig returns a single gig by ID.
func (h *Handler) handleGetGig(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid gig id")
		return
	}

	gig, err := h.svc.GetGigWithRelations(r.Context(), id)
	if errors.Is(err, ErrNotFound) {
		h.writeError(w, http.StatusNotFound, "gig not found")
		return
	}
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.writeJSON(w, http.StatusOK, map[string]interface{}{"data": gig})
}

// handleUpdateGig updates a gig.
func (h *Handler) handleUpdateGig(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid gig id")
		return
	}

	var body GigUpdate
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	gig, err := h.svc.UpdateGig(r.Context(), id, &body)
	if errors.Is(err, ErrConflict) {
		h.writeError(w, http.StatusConflict, "conflict: gig was modified by another request")
		return
	}
	if errors.Is(err, ErrForbidden) {
		h.writeError(w, http.StatusForbidden, "cannot change status of cancelled gig")
		return
	}
	if errors.Is(err, ErrNotFound) {
		h.writeError(w, http.StatusNotFound, "gig not found")
		return
	}
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.writeJSON(w, http.StatusOK, map[string]interface{}{"data": gig})
}

// handleDeleteGig soft-deletes a gig.
func (h *Handler) handleDeleteGig(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid gig id")
		return
	}

	if err := h.svc.DeleteGig(r.Context(), id); err != nil {
		h.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleLinkVenue links a gig to a venue.
func (h *Handler) handleLinkVenue(w http.ResponseWriter, r *http.Request) {
	gigID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid gig id")
		return
	}

	var body struct {
		VenueID   string `json:"venue_id"`
		IsPrimary bool   `json:"is_primary"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	venueID, err := uuid.Parse(body.VenueID)
	if err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid venue_id")
		return
	}

	if err := h.svc.LinkVenue(r.Context(), gigID, venueID, body.IsPrimary); err != nil {
		h.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleLinkContact links a gig to a contact.
func (h *Handler) handleLinkContact(w http.ResponseWriter, r *http.Request) {
	gigID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid gig id")
		return
	}

	var body struct {
		ContactID string `json:"contact_id"`
		Role      string `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	contactID, err := uuid.Parse(body.ContactID)
	if err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid contact_id")
		return
	}

	if err := h.svc.LinkContact(r.Context(), gigID, contactID, body.Role); err != nil {
		h.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleGetGigTracklists returns the linked tracklists as a bare array.
func (h *Handler) handleGetGigTracklists(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid gig id")
		return
	}
	rows, err := h.svc.Tracklists(r.Context(), id)
	if errors.Is(err, ErrNotFound) {
		h.writeError(w, http.StatusNotFound, "gig not found")
		return
	}
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if rows == nil {
		rows = make([]*tracklist.Tracklist, 0)
	}
	h.writeJSON(w, http.StatusOK, rows)
}

// handleLinkTracklist links a tracklist to a gig.
func (h *Handler) handleLinkTracklist(w http.ResponseWriter, r *http.Request) {
	gigID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid gig id")
		return
	}

	tracklistID, err := uuid.Parse(chi.URLParam(r, "tracklistId"))
	if err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid tracklist id")
		return
	}

	if err := h.svc.LinkTracklist(r.Context(), gigID, tracklistID); err != nil {
		if errors.Is(err, ErrNotFound) {
			h.writeError(w, http.StatusNotFound, "gig not found")
			return
		}
		if errors.Is(err, tracklist.ErrNotFound) {
			h.writeError(w, http.StatusNotFound, "tracklist not found")
			return
		}
		h.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleUnlinkTracklist unlinks a tracklist from a gig.
func (h *Handler) handleUnlinkTracklist(w http.ResponseWriter, r *http.Request) {
	gigID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid gig id")
		return
	}

	tracklistID, err := uuid.Parse(chi.URLParam(r, "tracklistId"))
	if err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid tracklist id")
		return
	}

	if err := h.svc.UnlinkTracklist(r.Context(), gigID, tracklistID); err != nil {
		h.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleAutocomplete returns gigs for "Copy from Previous Gig" dropdown.
func (h *Handler) handleAutocomplete(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	if len(q) < 2 {
		h.writeJSON(w, http.StatusOK, []*Gig{})
		return
	}

	// Filter by query - gigs matching venue or event name (case-insensitive)
	f := GigFilter{}
	nameFilter := "%" + q + "%"
	f.City = &nameFilter

	gigs, err := h.svc.ListGigs(r.Context(), f)
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.writeJSON(w, http.StatusOK, gigs)
}

// handleCalendarICS returns an RFC 5545 compliant iCal feed.
//
// Auth: the `secret` query parameter must be the current link's secret (the
// full feed) or the one derived from it (busy-only feed). Comparison is
// constant-time; the legacy "ICAL_SECRET" placeholder is explicitly rejected.
func (h *Handler) handleCalendarICS(w http.ResponseWriter, r *http.Request) {
	want, err := h.calendarSecret(r.Context())
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "could not check the calendar link")
		return
	}
	got := r.URL.Query().Get("secret")
	busyOnly := secretMatches(got, []byte(busyToken(want)))
	if !busyOnly && !secretMatches(got, want) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	calendar, err := h.svc.GenerateCalendar(r.Context(), CalendarConfig{BusyOnly: busyOnly})
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=klubhub-gigs.ics")
	_, _ = w.Write([]byte(calendar))
}

// calendarSecret is the DJ's own link secret, or config.ICALSecret until they
// first ask for a new link.
func (h *Handler) calendarSecret(ctx context.Context) ([]byte, error) {
	if h.settingsRepo == nil {
		return h.icalSecret, nil
	}
	token, err := h.settingsRepo.CalendarToken(ctx)
	if err != nil || token == "" {
		return h.icalSecret, err
	}
	return []byte(token), nil
}

// handleGetCalendarLink returns the paths of the full and the busy-only feed,
// both empty while there is no link yet. A feed that still runs on
// config.ICALSecret counts as none: that secret never goes to a browser.
func (h *Handler) handleGetCalendarLink(w http.ResponseWriter, r *http.Request) {
	if h.settingsRepo == nil {
		h.writeError(w, http.StatusInternalServerError, "calendar link settings unavailable")
		return
	}
	token, err := h.settingsRepo.CalendarToken(r.Context())
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "could not load the calendar link")
		return
	}
	h.writeCalendarLink(w, token)
}

// handleNewCalendarLink makes a new link; every older one stops working.
func (h *Handler) handleNewCalendarLink(w http.ResponseWriter, r *http.Request) {
	if h.settingsRepo == nil {
		h.writeError(w, http.StatusInternalServerError, "calendar link settings unavailable")
		return
	}
	token, err := h.settingsRepo.NewCalendarToken(r.Context())
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "could not make a new calendar link")
		return
	}
	h.writeCalendarLink(w, token)
}

func (h *Handler) writeCalendarLink(w http.ResponseWriter, token string) {
	link := map[string]string{"full": "", "busy": ""}
	if token != "" {
		const feed = "/api/v1/gigs/calendar.ics?secret="
		link["full"] = feed + url.QueryEscape(token)
		link["busy"] = feed + busyToken([]byte(token))
	}
	w.Header().Set("Cache-Control", "no-store")
	h.writeJSON(w, http.StatusOK, link)
}

// handleGetBookingPDF returns a booking confirmation PDF for a confirmed gig.
//
// Auth: constant-time compare against
// config.ICALSecret; legacy "ICAL_SECRET" placeholder rejected.
func (h *Handler) handleGetBookingPDF(w http.ResponseWriter, r *http.Request) {
	secret := r.URL.Query().Get("secret")
	if !h.validateICalSecret(secret) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid gig id")
		return
	}

	if h.settingsRepo == nil {
		h.writeError(w, http.StatusInternalServerError, "booking PDF settings unavailable")
		return
	}
	userSettings, err := h.settingsRepo.GetOrCreate(r.Context())
	if err != nil || userSettings == nil {
		h.writeError(w, http.StatusInternalServerError, "could not load booking PDF settings")
		return
	}
	if strings.TrimSpace(userSettings.DJName) == "" {
		h.writeError(w, http.StatusUnprocessableEntity, "set your DJ name in settings before downloading a booking PDF")
		return
	}

	pdfData, storagePath, err := h.svc.GenerateBookingPDF(r.Context(), id, userSettings.DJName)
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", "attachment; filename=booking-confirmation.pdf")
	_, _ = w.Write(pdfData)
	_ = storagePath // TODO: return storage path or presigned URL
}

// handleGetGigDetail returns a gig by ID with linked venues, contacts, and tracklists.
func (h *Handler) handleGetGigDetail(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid gig id")
		return
	}

	detail, err := h.svc.GetGigDetail(r.Context(), id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			h.writeError(w, http.StatusNotFound, err.Error())
			return
		}
		h.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	h.writeJSON(w, http.StatusOK, map[string]interface{}{"data": detail})
}

// ─── Response helpers ─────────────────────────────────────────────────────────

func (h *Handler) writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (h *Handler) writeError(w http.ResponseWriter, status int, msg string) {
	h.writeJSON(w, status, map[string]string{"error": msg})
}
