package identity

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/klubhub/dj/api/internal/platform/audit"
	"github.com/klubhub/dj/api/internal/platform/auth"
	"github.com/klubhub/dj/api/internal/platform/authz"
	"github.com/klubhub/dj/api/internal/promoter/retention"
	"github.com/klubhub/dj/api/internal/promoter/sealed"
)

const (
	maxPINAttempts = 5
	pinLockout     = 15 * time.Minute
	maxPINWindow   = 36 * time.Hour
	// maxLockedDevices phones locked at once lock the staff PIN for every
	// phone: one phone cannot close the door, a group cannot keep guessing.
	maxLockedDevices = 4
	// doorEventGrace is how long after its event's end a paired phone still
	// works (parties run late). The door app erases its list at the same
	// moment (EVENT_GRACE_HOURS).
	doorEventGrace = 6 * time.Hour
)

// ErrPINExpired: the event's staff PIN window has ended. Only reported to
// a registered, unrevoked device (an unknown device always gets
// ErrInvalidCredentials), so it reveals nothing to a stranger.
var ErrPINExpired = errors.New("identity: door PIN expired")

// ErrDeviceRevoked: the token belongs to a door device that was revoked.
// Only the holder of that 256-bit token can learn it, and the door app needs
// it to erase its cached guest list.
var ErrDeviceRevoked = errors.New("identity: door device revoked")

// ErrDeviceWrongEvent: the phone was set up for one event, and this is another
// event or that one is over. Only reported to a registered device.
var ErrDeviceWrongEvent = errors.New("identity: door device not set up for this event")

// PINLockedError: too many wrong PINs; the event's staff PIN refuses logins
// from this device (or from every device, see maxLockedDevices) until Until. A manager unlocks it early by generating a new staff PIN.
// Like ErrPINExpired it is only reported to a registered device.
type PINLockedError struct {
	Until time.Time
	// Wait is Until minus the service clock's now (for Retry-After).
	Wait time.Duration
}

func (e *PINLockedError) Error() string {
	return "identity: door PIN locked until " + e.Until.UTC().Format(time.RFC3339)
}

// DoorDevice is a registered door phone/tablet. Token is shown once and
// stored on the device; only its hash is kept.
type DoorDevice struct {
	ID    uuid.UUID `json:"id"`
	Label string    `json:"label"`
	Token string    `json:"token,omitempty"`
}

// RegisterDoorDevice registers a device for the caller's organisation.
func (s *Service) RegisterDoorDevice(ctx context.Context, by authz.Principal, label string) (DoorDevice, error) {
	return s.RegisterDoorDeviceWithKey(ctx, by, label, nil)
}

// RegisterDoorDeviceWithKey registers a device together with the X25519
// public key it generated for the sealed tier (P2.6); publicKey may be nil
// and is exactly 32 bytes otherwise.
func (s *Service) RegisterDoorDeviceWithKey(ctx context.Context, by authz.Principal, label string, publicKey []byte) (DoorDevice, error) {
	tenant, err := uuid.Parse(by.OrgID)
	label = strings.TrimSpace(label)
	if err != nil || label == "" || len(label) > 80 || (publicKey != nil && len(publicKey) != sealed.PublicKeyLen) {
		return DoorDevice{}, ErrInvalidInput
	}
	tok, err := auth.NewSessionToken(tenant)
	if err != nil {
		return DoorDevice{}, err
	}
	d := DoorDevice{ID: uuid.Must(uuid.NewV7()), Label: label, Token: tok.Cookie}
	err = s.db.WithTenant(ctx, tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO door_devices (id, tenant_id, label, token_hash, created_by, public_key) VALUES ($1, $2, $3, $4, $5, $6)`,
			d.ID, tenant, label, tok.Hash, userIDFromSub(by.Sub), publicKey)
		if err != nil {
			return err
		}
		return auditDevice(ctx, tx, tenant, by.Sub, "added", d.ID, "signed-in browser, any event")
	})
	return d, err
}

// auditDevice records what happened to a door device. The label stays out: it
// may hold a person's name, and audit entries cannot be erased.
func auditDevice(ctx context.Context, tx pgx.Tx, tenant uuid.UUID, actor, what string, device uuid.UUID, reason string) error {
	return audit.Record(ctx, tx, tenant, audit.Entry{
		ActorID: actor, Action: "door_device." + what, Resource: "door_device:" + device.String(), Allowed: true, Reason: reason,
	})
}

// RevokeDoorDevice revokes a device; its open door sessions stop working.
// Its wraps of the organisation's sealed key are deleted, and if it held
// one the org key is marked for rotation (P2.6, reason device_revoked).
// The id of an unused pairing code cancels that code.
func (s *Service) RevokeDoorDevice(ctx context.Context, by authz.Principal, deviceID uuid.UUID) error {
	tenant, err := uuid.Parse(by.OrgID)
	if err != nil {
		return ErrInvalidInput
	}
	return s.db.WithTenant(ctx, tenant, func(tx pgx.Tx) error {
		code, err := tx.Exec(ctx, `DELETE FROM door_pairings WHERE id = $1`, deviceID)
		if err != nil {
			return err
		}
		if code.RowsAffected() > 0 {
			if err := auditDevice(ctx, tx, tenant, by.Sub, "code_cancelled", deviceID, ""); err != nil {
				return err
			}
		}
		device, err := tx.Exec(ctx, `UPDATE door_devices SET revoked_at = $2 WHERE id = $1 AND revoked_at IS NULL`, deviceID, s.now())
		if err != nil {
			return err
		}
		if device.RowsAffected() > 0 {
			if err := auditDevice(ctx, tx, tenant, by.Sub, "revoked", deviceID, ""); err != nil {
				return err
			}
		}
		_, err = sealed.ForgetDevice(ctx, tx, tenant, deviceID, by.Sub, s.now())
		return err
	})
}

// SetDoorPIN generates a random 6-digit staff PIN for event, valid until
// validUntil (at most 36h ahead), replacing any previous staff PIN. Staff
// never choose PINs, so they cannot be weak or reused.
func (s *Service) SetDoorPIN(ctx context.Context, by authz.Principal, event uuid.UUID, validUntil time.Time) (string, error) {
	return s.setPIN(ctx, by, event, validUntil, false)
}

// SetManagerPIN generates the event's manager PIN, which gates on-the-spot
// adds at the door (P2.3). Besides the Argon2id hash it stores a sealed
// PBKDF2 verifier that the door bundle hands to devices, so they can check
// the PIN offline; the server still re-verifies every add.
func (s *Service) SetManagerPIN(ctx context.Context, by authz.Principal, event uuid.UUID, validUntil time.Time) (string, error) {
	return s.setPIN(ctx, by, event, validUntil, true)
}

// pinColumn binds the sealed hash to its row kind, so a staff hash copied
// into the manager row does not open.
func pinColumn(manager bool) string {
	if manager {
		return "pin_hash_enc#manager"
	}
	return "pin_hash_enc"
}

func (s *Service) setPIN(ctx context.Context, by authz.Principal, event uuid.UUID, validUntil time.Time, manager bool) (string, error) {
	tenant, err := uuid.Parse(by.OrgID)
	now := s.now()
	if err != nil || event == uuid.Nil || !validUntil.After(now) || validUntil.Sub(now) > maxPINWindow {
		return "", ErrInvalidInput
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	pin := fmt.Sprintf("%06d", n.Int64())
	hash, err := auth.HashPassword(pin, s.argon)
	if err != nil {
		return "", err
	}
	var check []byte
	if manager {
		v, err := NewPINCheck(pin)
		if err != nil {
			return "", err
		}
		if check, err = json.Marshal(v); err != nil {
			return "", err
		}
	}
	err = s.db.WithTenant(ctx, tenant, func(tx pgx.Tx) error {
		sealed, err := s.seal(ctx, tx, tenant, "door_pins", pinColumn(manager), event, []byte(hash))
		if err != nil {
			return err
		}
		var sealedCheck []byte
		if check != nil {
			if sealedCheck, err = s.seal(ctx, tx, tenant, "door_pins", "check_enc", event, check); err != nil {
				return err
			}
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM events WHERE id = $1)`, event).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrInvalidInput
		}
		// No door for an erased event: its list is gone (P2.5).
		if err := retention.EnsureNotPurged(ctx, tx, event); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO door_pins (tenant_id, event_id, manager, pin_hash_enc, check_enc, expires_at, created_by)
		  VALUES ($1, $2, $3, $4, $5, $6, $7)
		  ON CONFLICT (tenant_id, event_id, manager) DO UPDATE
		  SET pin_hash_enc = EXCLUDED.pin_hash_enc, check_enc = EXCLUDED.check_enc, expires_at = EXCLUDED.expires_at,
		      failed_attempts = 0, locked_until = NULL, created_by = EXCLUDED.created_by, created_at = now()`,
			tenant, event, manager, sealed, sealedCheck, validUntil, userIDFromSub(by.Sub))
		if err != nil || manager {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM door_pin_tries WHERE event_id = $1`, event)
		return err
	})
	return pin, err
}

// pinLock is a phone that is locked out of an event's staff PIN.
type pinLock struct {
	Device uuid.UUID
	Label  string
	Until  time.Time
}

// staffPINLocks lists the phones locked out of event's staff PIN, longest
// lock first. Revoked phones do not count, so revoking one lifts its share.
func staffPINLocks(ctx context.Context, tx pgx.Tx, event uuid.UUID, now time.Time) ([]pinLock, error) {
	rows, err := tx.Query(ctx, `SELECT d.id, d.label, t.locked_until FROM door_pin_tries t JOIN door_devices d ON d.id = t.device_id
	  WHERE t.event_id = $1 AND t.locked_until > $2 AND d.revoked_at IS NULL ORDER BY t.locked_until DESC, d.id`, event, now)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[pinLock])
}

// lockedForAll reports until when enough phones are locked to lock them all.
func lockedForAll(locks []pinLock) (time.Time, bool) {
	if len(locks) < maxLockedDevices {
		return time.Time{}, false
	}
	return locks[maxLockedDevices-1].Until, true
}

// DoorLogin exchanges a registered device token plus the event PIN for a
// door session that ends when the PIN window ends
// (or, on a paired phone, when its event is over, if that is sooner). Errors: an unknown device,
// an event without a staff PIN and a wrong PIN are all ErrInvalidCredentials;
// a registered device additionally learns ErrPINExpired and *PINLockedError
// (the 5th wrong try locks the PIN for that device), a revoked one ErrDeviceRevoked,
// and a paired phone ErrDeviceWrongEvent for another event or once its own is over. An empty
// PIN only asks whether the device is revoked and never counts as a try.
func (s *Service) DoorLogin(ctx context.Context, deviceToken string, event uuid.UUID, pin string) (LoginResult, error) {
	tenant, deviceHash, err := auth.ParseSessionToken(deviceToken)
	if err != nil {
		return LoginResult{}, ErrInvalidCredentials
	}
	now := s.now()
	var res LoginResult
	var outcome error
	err = s.db.WithTenant(ctx, tenant, func(tx pgx.Tx) error {
		var deviceID uuid.UUID
		var revoked bool
		var onlyEvent *uuid.UUID // set for a paired phone, with the event's end
		var ends *time.Time
		err := tx.QueryRow(ctx, `SELECT d.id, d.revoked_at IS NOT NULL, d.event_id, e.ends_at
		  FROM door_devices d LEFT JOIN events e ON e.id = d.event_id WHERE d.token_hash = $1`, deviceHash).Scan(&deviceID, &revoked, &onlyEvent, &ends)
		if errors.Is(err, pgx.ErrNoRows) {
			outcome = ErrInvalidCredentials
			return nil
		}
		if err != nil {
			return err
		}
		if revoked {
			outcome = ErrDeviceRevoked
			return nil
		}
		if strings.TrimSpace(pin) == "" {
			outcome = ErrInvalidCredentials
			return nil
		}
		if onlyEvent != nil && (*onlyEvent != event || !now.Before(ends.Add(doorEventGrace))) {
			outcome = ErrDeviceWrongEvent
			return nil
		}
		var hashEnc []byte
		var expires time.Time
		// FOR UPDATE makes the event's logins take turns, so tries cannot race past the limit.
		err = tx.QueryRow(ctx, `SELECT pin_hash_enc, expires_at FROM door_pins WHERE event_id = $1 AND NOT manager FOR UPDATE`, event).Scan(&hashEnc, &expires)
		if errors.Is(err, pgx.ErrNoRows) {
			outcome = ErrInvalidCredentials
			return nil
		}
		if err != nil {
			return err
		}
		if !now.Before(expires) {
			outcome = ErrPINExpired
			return nil
		}
		locks, err := staffPINLocks(ctx, tx, event, now)
		if err != nil {
			return err
		}
		until, locked := lockedForAll(locks)
		for _, l := range locks {
			if l.Device == deviceID {
				until, locked = l.Until, true
			}
		}
		if locked {
			outcome = &PINLockedError{Until: until, Wait: until.Sub(now)}
			return nil
		}
		hash, err := s.open(ctx, tx, tenant, "door_pins", pinColumn(false), event, hashEnc)
		if err != nil {
			return err
		}
		if ok, _ := auth.VerifyPassword(strings.TrimSpace(pin), string(hash)); !ok {
			outcome = ErrInvalidCredentials
			var failed int
			if err := tx.QueryRow(ctx, `INSERT INTO door_pin_tries (tenant_id, event_id, device_id, failed_attempts) VALUES ($1, $2, $3, 1)
			  ON CONFLICT (tenant_id, event_id, device_id) DO UPDATE SET failed_attempts = door_pin_tries.failed_attempts + 1
			  RETURNING failed_attempts`, tenant, event, deviceID).Scan(&failed); err != nil {
				return err
			}
			if failed < maxPINAttempts {
				return nil
			}
			// The try that locks the PIN already says so.
			t := now.Add(pinLockout)
			outcome = &PINLockedError{Until: t, Wait: pinLockout}
			_, err := tx.Exec(ctx, `UPDATE door_pin_tries SET failed_attempts = 0, locked_until = $3 WHERE event_id = $1 AND device_id = $2`, event, deviceID, t)
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM door_pin_tries WHERE event_id = $1 AND device_id = $2`, event, deviceID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE door_devices SET last_seen_at = $2 WHERE id = $1`, deviceID, now); err != nil {
			return err
		}
		if ends != nil && ends.Add(doorEventGrace).Before(expires) {
			expires = ends.Add(doorEventGrace)
		}
		tok, err := auth.NewSessionToken(tenant)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO sessions (id, tenant_id, token_hash, device_id, event_scope, amr, auth_time, last_seen_at, expires_at)
		  VALUES ($1, $2, $3, $4, $5, $6, $7, $7, $8)`,
			uuid.Must(uuid.NewV7()), tenant, tok.Hash, deviceID, event, []string{"pin", "dev"}, now, expires); err != nil {
			return err
		}
		res = LoginResult{Cookie: tok.Cookie, Expires: expires}
		return s.emit(ctx, tx, tenant, "door", "session_started", map[string]uuid.UUID{"device_id": deviceID, "event_id": event})
	})
	if err != nil {
		return LoginResult{}, err
	}
	if outcome != nil {
		return LoginResult{}, outcome
	}
	return res, nil
}
