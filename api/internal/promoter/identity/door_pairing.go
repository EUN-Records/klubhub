package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/klubhub/dj/api/internal/platform/auth"
	"github.com/klubhub/dj/api/internal/platform/authz"
	"github.com/klubhub/dj/api/internal/promoter/retention"
	"github.com/klubhub/dj/api/internal/promoter/sealed"
)

const (
	pairingTTL     = 10 * time.Minute
	pairingCodeLen = 10
	// Crockford base32: no I, L, O or U, so a code can be read out and typed.
	pairingAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
)

// DoorPairing is a one-time code that registers one phone for one event.
// ID becomes the device's id, so the manager's screen can see it arrive.
type DoorPairing struct {
	ID        uuid.UUID `json:"id"`
	Code      string    `json:"code"` // shown once; only its hash is kept
	ExpiresAt time.Time `json:"expires_at"`
}

// PairedEvent is the event a paired phone opens the door for.
type PairedEvent struct {
	ID       uuid.UUID `json:"id"`
	Title    string    `json:"title"`
	StartsAt time.Time `json:"starts_at"`
}

// PairedDevice is what a phone learns when it uses a pairing code.
type PairedDevice struct {
	DoorDevice
	OrgID uuid.UUID   `json:"org_id"`
	Event PairedEvent `json:"event"`
}

// pairingHash normalises a typed code (case, spaces, dashes, look-alikes) and
// hashes it. ok is false when it cannot be a code.
func pairingHash(code string) (hash []byte, ok bool) {
	code = strings.NewReplacer("-", "", " ", "", "O", "0", "I", "1", "L", "1").Replace(strings.ToUpper(code))
	if len(code) != pairingCodeLen {
		return nil, false
	}
	sum := sha256.Sum256([]byte(code))
	return sum[:], true
}

// CreateDoorPairing makes a code that registers one phone as a door device
// for event. It works once, for ten minutes. Revoking its ID cancels it.
func (s *Service) CreateDoorPairing(ctx context.Context, by authz.Principal, event uuid.UUID, label string) (DoorPairing, error) {
	tenant, err := uuid.Parse(by.OrgID)
	label = strings.TrimSpace(label)
	if err != nil || event == uuid.Nil || label == "" || len(label) > 80 {
		return DoorPairing{}, ErrInvalidInput
	}
	raw := make([]byte, pairingCodeLen)
	if _, err := rand.Read(raw); err != nil {
		return DoorPairing{}, err
	}
	for i, b := range raw {
		raw[i] = pairingAlphabet[b&31]
	}
	code := string(raw)
	hash, _ := pairingHash(code)
	now := s.now()
	p := DoorPairing{ID: uuid.Must(uuid.NewV7()), Code: code[:5] + "-" + code[5:], ExpiresAt: now.Add(pairingTTL)}
	err = s.db.WithTenant(ctx, tenant, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM door_pairings WHERE expires_at <= $1`, now); err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM events WHERE id = $1)`, event).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrInvalidInput
		}
		if err := retention.EnsureNotPurged(ctx, tx, event); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO door_pairings (id, tenant_id, event_id, label, code_hash, created_by, expires_at)
		  VALUES ($1, $2, $3, $4, $5, $6, $7)`, p.ID, tenant, event, label, hash, userIDFromSub(by.Sub), p.ExpiresAt)
		return err
	})
	if err != nil {
		return DoorPairing{}, err
	}
	return p, nil
}

// PairDoorDevice uses a pairing code: it registers the calling phone and
// deletes the code. The phone still needs the door PIN to see any guest. An
// unknown, used, cancelled or expired code is always ErrInvalidLink. Codes
// carry 50 random bits and live ten minutes, so guessing one is hopeless.
func (s *Service) PairDoorDevice(ctx context.Context, code string, publicKey []byte) (PairedDevice, error) {
	hash, ok := pairingHash(code)
	if !ok {
		return PairedDevice{}, ErrInvalidLink
	}
	if publicKey != nil && len(publicKey) != sealed.PublicKeyLen {
		return PairedDevice{}, ErrInvalidInput
	}
	tenant, err := s.db.InstanceTenant(ctx) // as Login: a short code cannot name its organisation
	if err != nil {
		return PairedDevice{}, ErrInvalidLink
	}
	tok, err := auth.NewSessionToken(tenant)
	if err != nil {
		return PairedDevice{}, err
	}
	d := PairedDevice{OrgID: tenant}
	d.Token = tok.Cookie
	err = s.db.WithTenant(ctx, tenant, func(tx pgx.Tx) error {
		var by *uuid.UUID
		err := tx.QueryRow(ctx, `DELETE FROM door_pairings p USING events e
		  WHERE p.code_hash = $1 AND p.expires_at > $2 AND e.id = p.event_id
		  RETURNING p.id, p.label, p.created_by, e.id, e.title, e.starts_at`, hash, s.now()).
			Scan(&d.ID, &d.Label, &by, &d.Event.ID, &d.Event.Title, &d.Event.StartsAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvalidLink
		}
		if err != nil {
			return err
		}
		if err := retention.EnsureNotPurged(ctx, tx, d.Event.ID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO door_devices (id, tenant_id, label, token_hash, created_by, public_key) VALUES ($1, $2, $3, $4, $5, $6)`,
			d.ID, tenant, d.Label, tok.Hash, by, publicKey)
		return err
	})
	if err != nil {
		return PairedDevice{}, err
	}
	return d, nil
}
