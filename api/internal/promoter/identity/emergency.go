package identity

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/klubhub/dj/api/internal/platform/audit"
	"github.com/klubhub/dj/api/internal/platform/auth"
	"github.com/klubhub/dj/api/internal/platform/authz"
	"github.com/klubhub/dj/api/internal/promoter/retention"
	"github.com/klubhub/dj/api/internal/promoter/sealed"
)

const (
	emergencyTries   = 5
	emergencyTimeout = 30 * time.Second
	deadlockDetected = "40P01"
)

// EmergencyErase erases event's guest data whether or not it has ended,
// revokes every door device and unused setup code of the organisation and
// ends every session, the caller's too: all of it or nothing. confirm is
// the event title. Door phones erase their list when they next sync.
func (s *Service) EmergencyErase(ctx context.Context, by authz.Principal, event uuid.UUID, confirm string) (retention.PurgeResult, error) {
	tenant, err := uuid.Parse(by.OrgID)
	if err != nil {
		return retention.PurgeResult{}, ErrInvalidInput
	}
	for try := 1; ; try++ {
		var res retention.PurgeResult
		err := s.db.WithTenant(ctx, tenant, func(tx pgx.Tx) error {
			var err error
			res, err = s.emergencyErase(ctx, tx, tenant, by, event, confirm)
			return err
		})
		// Phones logging in or pairing right now hold rows this needs and wait
		// for the event it has locked; Postgres then cancels one of the two.
		var pg *pgconn.PgError
		if try < emergencyTries && errors.As(err, &pg) && pg.Code == deadlockDetected {
			continue
		}
		return res, err
	}
}

func (s *Service) emergencyErase(ctx context.Context, tx pgx.Tx, tenant uuid.UUID, by authz.Principal, event uuid.UUID, confirm string) (retention.PurgeResult, error) {
	now := s.now()
	res, err := retention.PurgeUnended(ctx, tx, tenant, event, confirm, by.Sub, now)
	if err != nil {
		return res, err
	}
	// Codes first, as in RemoveMember: a phone using one right now either
	// loses it here, or has committed its device before the next statement.
	if _, err := tx.Exec(ctx, `DELETE FROM door_pairings`); err != nil {
		return res, err
	}
	rows, err := tx.Query(ctx, `UPDATE door_devices SET revoked_at = $1 WHERE revoked_at IS NULL RETURNING id`, now)
	if err != nil {
		return res, err
	}
	devices, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return res, err
	}
	for _, d := range devices {
		if err := auditDevice(ctx, tx, tenant, by.Sub, "revoked", d, "emergency erase"); err != nil {
			return res, err
		}
		if _, err := sealed.ForgetDevice(ctx, tx, tenant, d, by.Sub, now); err != nil {
			return res, err
		}
	}
	sessions, err := tx.Exec(ctx, `UPDATE sessions SET revoked_at = $1 WHERE revoked_at IS NULL`, now)
	if err != nil {
		return res, err
	}
	return res, audit.Record(ctx, tx, tenant, audit.Entry{
		ActorID: by.Sub, Action: "event.emergency_erased", Resource: "event:" + event.String(), Allowed: true,
		Reason: fmt.Sprintf("%d door devices revoked, %d more sessions ended", len(devices), sessions.RowsAffected()),
	})
}

func (h *Handler) emergencyErase(w http.ResponseWriter, r *http.Request) {
	p, _ := authz.PrincipalFrom(r.Context())
	event, err := uuid.Parse(chi.URLParam(r, "eventID"))
	if err != nil {
		fail(w, retention.ErrNotFound)
		return
	}
	var in struct {
		Confirm string `json:"confirm"`
	}
	if !decode(w, r, &in) {
		return
	}
	// Once asked for it finishes, even if the caller's phone loses signal.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), emergencyTimeout)
	defer cancel()
	res, err := h.svc.EmergencyErase(ctx, p, event, in.Confirm)
	if err != nil {
		fail(w, err)
		return
	}
	auth.ClearSessionCookie(w)
	writeJSON(w, http.StatusOK, res)
}
