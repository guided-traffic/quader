package oidc

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/session"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/secrets"
)

// fingerprintKeyColumn holds the key of the break-glass password fingerprints, sealed by the stored-secret key ring (R-ARCH-021,
// Q-AUTH-610). The key is random and only sealed by the ring, so a rotation of the ring reseals it and every fingerprint stays.
var fingerprintKeyColumn = secrets.Register("break_glass_fingerprint_key", "singleton", "sealed_key")

// fingerprintKeyRow is the row key of the one row of break_glass_fingerprint_key.
var fingerprintKeyRow = secrets.Row("true")

// FingerprintKeyColumn is the sealed column of the fingerprint key, for the walk of secrets-reencrypt.
func FingerprintKeyColumn() secrets.Column { return fingerprintKeyColumn }

// recorded is what a replica learns when it records the password it mounts (Q-AUTH-610): the generation of its password and
// the newest generation any replica has recorded. The two differ when the replica mounts a password that was replaced.
type recorded struct{ generation, newest int64 }

// passwordLedger is the record of the break-glass passwords the replicas have mounted, in PostgreSQL (Q-AUTH-610).
type passwordLedger interface {
	// record records the keyed fingerprint of a password file's content. A password no replica had recorded is the newest from
	// then on: the same transaction ends every break-glass session, and opens the rotation hold when it replaced another one.
	record(ctx context.Context, content []byte) (recorded, error)
	// unusable ends every break-glass session and opens the rotation hold, for a rotated file that holds no usable password.
	unusable(ctx context.Context) error
}

// sighting is what the record of a password decides: which generation is the newest afterwards, and whether the break-glass
// sessions end and the rotation hold opens. prev is the newest generation before the record, gen the generation of the
// recorded password and inserted whether this record added it. Generations count up in the order of the records' commits, so
// the decision needs no replica's clock: the password first recorded later is the newer one.
type sighting struct {
	newest              int64
	endSessions, opened bool
}

func decide(prev, gen int64, inserted bool) sighting {
	if !inserted {
		// A password some replica recorded before: the newest one, or one that was replaced.
		return sighting{newest: max(prev, gen)}
	}
	// A password no replica had recorded: every session was opened with another one. The hold opens only for a rotation, not
	// for the first password of an installation.
	return sighting{newest: gen, endSessions: true, opened: prev > 0}
}

// pgLedger is the passwordLedger in PostgreSQL.
type pgLedger struct {
	db       *postgres.DB
	ring     *secrets.KeyRing
	sessions *session.Store
	holdS    float64
}

func (l *pgLedger) record(ctx context.Context, content []byte) (recorded, error) {
	var out recorded
	err := l.db.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errors.New("break-glass: the transaction does not come from the PostgreSQL store")
		}
		qs := q.New(ptx)
		// The break-glass principal's row lock serializes the records with each other and with every break-glass sign-in, which
		// checks the newest generation under the same lock (session.Store.Create).
		if _, err := qs.LockBreakGlassPrincipal(ctx); err != nil {
			return err
		}
		key, err := l.key(ctx, qs)
		if err != nil {
			return err
		}
		prev, err := qs.NewestBreakGlassGeneration(ctx)
		if err != nil {
			return err
		}
		fp := fingerprint(key, content)
		ins, err := qs.InsertBreakGlassPassword(ctx, fp)
		if err != nil {
			return err
		}
		gen := int64(0)
		if len(ins) == 1 {
			gen = ins[0]
		} else if gen, err = qs.BreakGlassPasswordGeneration(ctx, fp); err != nil {
			return err
		}
		s := decide(prev, gen, len(ins) == 1)
		if s.opened {
			if _, err := qs.OpenRotationHold(ctx, q.OpenRotationHoldParams{AccountKey: LockoutKey, HoldS: l.holdS}); err != nil {
				return err
			}
		}
		if s.endSessions {
			if _, err := l.sessions.EndBreakGlassTx(ctx, tx, session.EndPasswordChanged, audit.Actor{Kind: "system"}); err != nil {
				return err
			}
		}
		out = recorded{generation: gen, newest: s.newest}
		return nil
	})
	return out, err
}

func (l *pgLedger) unusable(ctx context.Context) error {
	return l.db.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errors.New("break-glass: the transaction does not come from the PostgreSQL store")
		}
		if _, err := q.New(ptx).OpenRotationHold(ctx, q.OpenRotationHoldParams{AccountKey: LockoutKey, HoldS: l.holdS}); err != nil {
			return err
		}
		_, err := l.sessions.EndBreakGlassTx(ctx, tx, session.EndPasswordChanged, audit.Actor{Kind: "system"})
		return err
	})
}

// key returns the fingerprint key; the first replica that records a password creates it.
func (l *pgLedger) key(ctx context.Context, qs *q.Queries) ([]byte, error) {
	rows, err := qs.BreakGlassFingerprintKey(ctx)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		k := make([]byte, sha256.Size)
		if _, err := rand.Read(k); err != nil {
			return nil, err
		}
		sealed, err := l.ring.Seal(fingerprintKeyColumn, fingerprintKeyRow, k)
		if err != nil {
			return nil, err
		}
		if err := qs.InsertBreakGlassFingerprintKey(ctx, sealed); err != nil {
			return nil, err
		}
		if rows, err = qs.BreakGlassFingerprintKey(ctx); err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			return nil, errors.New("break-glass: the fingerprint key was not written")
		}
	}
	k, err := l.ring.Open(fingerprintKeyColumn, fingerprintKeyRow, rows[0])
	if err != nil {
		return nil, fmt.Errorf("opening the break-glass fingerprint key with the key ring: %w", err)
	}
	return k, nil
}

// fingerprint is the keyed fingerprint of a password file's content: HMAC-SHA-256, so the database alone gives no offline
// guess of a plaintext password.
func fingerprint(key, content []byte) []byte {
	h := hmac.New(sha256.New, key)
	h.Write(content)
	return h.Sum(nil)
}

// ResealResult counts what a run of [ResealFingerprintKey] did with the one sealed value.
type ResealResult struct{ Resealed, Current, Failed int64 }

// ResealFingerprintKey seals the fingerprint key under the active key of the ring (R-ARCH-021 rotation step 3): the walk of the
// task secrets-reencrypt over break_glass_fingerprint_key.sealed_key. The key itself stays, so every fingerprint stays valid.
func ResealFingerprintKey(ctx context.Context, run meta.Runner, ring *secrets.KeyRing) (ResealResult, error) {
	var res ResealResult
	err := run.InTx(ctx, func(tx meta.Tx) error {
		res = ResealResult{}
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errors.New("break-glass: the transaction does not come from the PostgreSQL store")
		}
		qs := q.New(ptx)
		rows, err := qs.BreakGlassFingerprintKey(ctx)
		if err != nil || len(rows) == 0 {
			return err
		}
		sealed, changed, err := ring.Reseal(fingerprintKeyColumn, fingerprintKeyRow, rows[0])
		switch {
		case err != nil:
			res.Failed++
		case !changed:
			res.Current++
		default:
			if err := qs.UpdateBreakGlassFingerprintKey(ctx, sealed); err != nil {
				return err
			}
			res.Resealed++
		}
		return nil
	})
	return res, err
}
