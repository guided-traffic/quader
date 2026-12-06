package backup

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/guided-traffic/quader/internal/backup/format"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// PoolMark is a pool object of a target that verify found damaged (R-BAK-019, R-BAK-032 item 8): missing, of another size, or not
// hashing or authenticating to its digest. The next create run of the target inherits no marked object; it copies the blob again.
type PoolMark struct {
	Digest format.Digest
	// Pool is the pool the object's lines name: format.PoolPlain or a storage key's identifier.
	Pool   string
	Kind   FindingKind
	Detail string
	// RunID is the verification that found it (its backup_verification ID, Q-BAK-85); empty when none was given.
	RunID   string
	FoundAt time.Time
}

// Name is the pool object's name below pool/sha256/ (R-BAK-032).
func (m PoolMark) Name() string { return format.BlobEntry{Digest: m.Digest, Pool: m.Pool}.PoolName() }

// CorruptCopy is a copy of a blob that a read or the scrub of the installation found corrupt (storage.md R-STOR-108): a pool object
// the backups took from that copy may carry the same damage (R-BAK-032 item 8).
type CorruptCopy struct {
	Digest     format.Digest
	Connection string
	// Encrypted is the connection's flag: a copy on an encrypted connection gives a pool object under one of its storage keys, one on
	// a plain connection the plain pool object.
	Encrypted bool
	// Source and Reason are the finding's: which reader marked it and why.
	Source, Reason string
	DetectedAt     time.Time
}

// PoolMarker records what verify found damaged in a target's pool. PGFacts implements it.
type PoolMarker interface {
	MarkPool(ctx context.Context, location, runID string, marks []PoolMark) error
}

// PoolDamage is what a create run reads of the damage of its target's pool, and the end of a mark (R-BAK-032 item 8). PGFacts
// implements it.
type PoolDamage interface {
	PoolMarks(ctx context.Context, location string) ([]PoolMark, error)
	CorruptCopiesSince(ctx context.Context, since time.Time) ([]CorruptCopy, error)
	// ClearPoolMarks deletes the marks whose objects a backup's manifest names written again; a mark found again since it was read stays.
	ClearPoolMarks(ctx context.Context, location string, marks []PoolMark) error
}

var (
	_ PoolMarker = (*PGFacts)(nil)
	_ PoolDamage = (*PGFacts)(nil)
)

func micros(t time.Time) int64 { return t.UnixMicro() }

func fromMicros(us int64) time.Time { return time.UnixMicro(us).UTC() }

func (f *PGFacts) write(ctx context.Context, fn func(qs *q.Queries) error) error {
	return f.db.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errors.New("backup: the transaction is not a PostgreSQL transaction")
		}
		return fn(q.New(ptx))
	})
}

// MarkPool implements PoolMarker: one statement for every mark of a verification.
func (f *PGFacts) MarkPool(ctx context.Context, location, runID string, marks []PoolMark) error {
	if len(marks) == 0 {
		return nil
	}
	p := q.MarkBackupPoolDamageParams{Location: location, RunID: runID}
	for _, m := range marks {
		p.Digests = append(p.Digests, m.Digest[:])
		p.Pools = append(p.Pools, m.Pool)
		p.Kinds = append(p.Kinds, string(m.Kind))
		p.Details = append(p.Details, m.Detail)
	}
	return f.write(ctx, func(qs *q.Queries) error { return qs.MarkBackupPoolDamage(ctx, p) })
}

// PoolMarks implements PoolDamage.
func (f *PGFacts) PoolMarks(ctx context.Context, location string) ([]PoolMark, error) {
	var out []PoolMark
	err := f.read(ctx, func(qs *q.Queries) error {
		rows, err := qs.ListBackupPoolDamage(ctx, location)
		if err != nil {
			return err
		}
		out = make([]PoolMark, 0, len(rows))
		for _, r := range rows {
			m := PoolMark{Pool: r.Pool, Kind: FindingKind(r.Kind), Detail: r.Detail, RunID: r.RunID, FoundAt: fromMicros(r.FoundUs)}
			if copy(m.Digest[:], r.Sha256) != len(m.Digest) {
				return fmt.Errorf("a pool mark has a digest of %d bytes", len(r.Sha256))
			}
			out = append(out, m)
		}
		return nil
	})
	return out, err
}

// CorruptCopiesSince implements PoolDamage.
func (f *PGFacts) CorruptCopiesSince(ctx context.Context, since time.Time) ([]CorruptCopy, error) {
	var out []CorruptCopy
	err := f.read(ctx, func(qs *q.Queries) error {
		rows, err := qs.BackupCorruptCopyFindings(ctx, micros(since))
		if err != nil {
			return err
		}
		out = make([]CorruptCopy, 0, len(rows))
		for _, r := range rows {
			c := CorruptCopy{Connection: r.ConnectionID, Encrypted: r.Encrypted, Source: r.Source, Reason: r.Reason, DetectedAt: fromMicros(r.DetectedUs)}
			if copy(c.Digest[:], r.Sha256) != len(c.Digest) {
				return fmt.Errorf("a storage finding has a digest of %d bytes", len(r.Sha256))
			}
			out = append(out, c)
		}
		return nil
	})
	return out, err
}

// ClearPoolMarks implements PoolDamage.
func (f *PGFacts) ClearPoolMarks(ctx context.Context, location string, marks []PoolMark) error {
	if len(marks) == 0 {
		return nil
	}
	return f.write(ctx, func(qs *q.Queries) error {
		for _, m := range marks {
			if _, err := qs.DeleteBackupPoolDamage(ctx, q.DeleteBackupPoolDamageParams{
				Location: location, Sha256: m.Digest[:], Pool: m.Pool, FoundUs: micros(m.FoundAt),
			}); err != nil {
				return err
			}
		}
		return nil
	})
}
