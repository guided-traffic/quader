package filelinks

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/visibility"
)

// DB is what the store needs of PostgreSQL: transactions and reads with the failover retry. *postgres.DB implements it.
type DB interface {
	meta.Runner
	Read(ctx context.Context, fn func(q.DBTX) error) error
}

// PG is the [Store] over PostgreSQL.
type PG struct {
	db  DB
	rec audit.Recorder
}

// NewPG returns the store; rec records the events in the transactions of the changes.
func NewPG(db DB, rec audit.Recorder) *PG {
	if rec == nil {
		rec = audit.Nop{}
	}
	return &PG{db: db, rec: rec}
}

var _ Store = (*PG)(nil)

var errForeignTx = errors.New("filelinks: not a PostgreSQL transaction")

func (s *PG) in(ctx context.Context, fn func(qs *q.Queries, tx meta.Tx) error) error {
	err := s.db.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errForeignTx
		}
		return fn(q.New(ptx), tx)
	})
	return dbErr(err)
}

func (s *PG) read(ctx context.Context, fn func(qs *q.Queries) error) error {
	return dbErr(s.db.Read(ctx, func(db q.DBTX) error { return fn(q.New(db)) }))
}

// dbErr keeps an error the product answers with and turns any other into the 503 of a database that does not answer: a link's lookup
// that fails is never a refusal of the link.
func dbErr(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := errs.As(err); ok {
		return err
	}
	return errs.E(errs.Unavailable, errs.CodeDatabaseUnavailable, "The links of files cannot be read right now.", errs.WithCause(err))
}

// Insert implements [Store]: the installation's restricted levels are read in the transaction that writes the row, as for every
// choice of a level (R-AUTHZ-037).
func (s *PG) Insert(ctx context.Context, r Row, ev audit.Event, admin bool) error {
	return s.in(ctx, func(qs *q.Queries, tx meta.Tx) error {
		rules, err := visibility.ReadRules(ctx, qs)
		if err != nil {
			return err
		}
		if !rules.Allows(visibility.Public, admin) {
			return PublicRestricted()
		}
		if err := qs.FileLinkInsert(ctx, q.FileLinkInsertParams{
			ID: r.ID, RepositoryID: r.RepositoryID, ItemID: r.ItemID, Path: r.Path, SecretSha256: r.Hash[:], Hint: r.Hint,
			SealedSecret: r.Sealed, CreatedBy: r.CreatedBy,
		}); err != nil {
			return err
		}
		return s.rec.RecordTx(ctx, tx, ev)
	})
}

// BySecret implements [Store].
func (s *PG) BySecret(ctx context.Context, hash [32]byte) (Found, bool, error) {
	var rows []q.FileLinkBySecretRow
	err := s.read(ctx, func(qs *q.Queries) (err error) {
		rows, err = qs.FileLinkBySecret(ctx, hash[:])
		return err
	})
	if err != nil || len(rows) == 0 {
		return Found{}, false, err
	}
	r := rows[0]
	return Found{
		ID: r.ID, Hint: r.Hint, Revoked: r.Revoked, RepositoryID: r.RepositoryID, ItemID: r.ItemID, Path: r.Path,
		Repo: qname.Repo{Project: r.ProjectKey, Key: r.RepositoryKey}, CreatedBy: r.CreatedBy,
	}, true, nil
}

// List implements [Store].
func (s *PG) List(ctx context.Context, repoID int64, path string, after *Position, limit int) ([]Link, error) {
	p := q.FileLinksOfRepositoryParams{RepositoryID: repoID, Path: path, RowLimit: int32(min(limit, math.MaxInt32))} //nolint:gosec // bounded here
	if after != nil {
		p.AfterLive, p.AfterAt, p.AfterID = !after.Revoked, after.CreatedAt.UTC().Format(time.RFC3339Nano), after.ID
	}
	return s.links(ctx, p)
}

// Count implements [Store].
func (s *PG) Count(ctx context.Context, repoID int64, path string) (int64, error) {
	var n int64
	err := s.read(ctx, func(qs *q.Queries) (err error) {
		n, err = qs.FileLinksOfPathCount(ctx, q.FileLinksOfPathCountParams{RepositoryID: repoID, Path: path})
		return err
	})
	return n, err
}

// Get implements [Store].
func (s *PG) Get(ctx context.Context, repoID int64, id string) (Link, bool, error) {
	ls, err := s.links(ctx, q.FileLinksOfRepositoryParams{RepositoryID: repoID, ID: id, RowLimit: 1})
	if err != nil || len(ls) == 0 {
		return Link{}, false, err
	}
	return ls[0], true, nil
}

func (s *PG) links(ctx context.Context, p q.FileLinksOfRepositoryParams) ([]Link, error) {
	var rows []q.FileLinksOfRepositoryRow
	err := s.read(ctx, func(qs *q.Queries) (err error) {
		rows, err = qs.FileLinksOfRepository(ctx, p)
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make([]Link, 0, len(rows))
	for _, r := range rows {
		out = append(out, Link{
			ID: r.ID, ItemID: r.ItemID, Path: r.Path, Hint: r.Hint, CreatedAt: r.CreatedAt.UTC(), CreatedBy: r.CreatedByName, CreatorID: r.CreatedByID,
			RevokedAt: utc(r.RevokedAt), RevokedReason: r.RevokedReason, RevokedBy: r.RevokedByName,
			Downloads: r.Downloads, LastUsedAt: utc(r.LastUsedAt), FilePresent: r.FilePresent,
		})
	}
	return out, nil
}

func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

// Sealed implements [Store]: the installation's restricted levels are read with the secret, as a creation reads them (R-AUTHZ-037).
func (s *PG) Sealed(ctx context.Context, repoID int64, id string, admin bool) (string, bool, error) {
	var rows []string
	err := s.read(ctx, func(qs *q.Queries) error {
		rules, err := visibility.ReadRules(ctx, qs)
		if err != nil {
			return err
		}
		if !rules.Allows(visibility.Public, admin) {
			return PublicRestricted()
		}
		rows, err = qs.FileLinkSealedSecret(ctx, q.FileLinkSealedSecretParams{RepositoryID: repoID, ID: id})
		return err
	})
	if err != nil || len(rows) == 0 {
		return "", false, err
	}
	return rows[0], true, nil
}

// Revoke implements [Store].
func (s *PG) Revoke(ctx context.Context, repoID int64, id, by string, ev func(path string) audit.Event) (bool, error) {
	revoked := false
	err := s.in(ctx, func(qs *q.Queries, tx meta.Tx) error {
		rows, err := qs.FileLinkRevoke(ctx, q.FileLinkRevokeParams{RepositoryID: repoID, ID: id, RevokedBy: by})
		if err != nil || len(rows) == 0 {
			return err
		}
		revoked = true
		return s.rec.RecordTx(ctx, tx, ev(rows[0].Path))
	})
	return revoked, err
}

// RevokeBySecret implements [Store].
func (s *PG) RevokeBySecret(ctx context.Context, hash [32]byte, by string, ev func(Leaked) audit.Event) (Leaked, bool, error) {
	var out Leaked
	found := false
	err := s.in(ctx, func(qs *q.Queries, tx meta.Tx) error {
		rows, err := qs.FileLinkRevokeBySecret(ctx, q.FileLinkRevokeBySecretParams{SecretSha256: hash[:], RevokedBy: by})
		if err != nil || len(rows) == 0 {
			return err
		}
		r := rows[0]
		found = true
		out = Leaked{
			ID: r.ID, Repo: qname.Repo{Project: r.ProjectKey, Key: r.RepositoryKey}, Path: r.Path,
			Creator: principal.KindFromRow(r.CreatedByKind, false), CreatorName: r.CreatedByName,
		}
		return s.rec.RecordTx(ctx, tx, ev(out))
	})
	return out, found, err
}

// NoteUses implements [Store].
func (s *PG) NoteUses(ctx context.Context, uses []Use) error {
	type entry struct {
		ID string `json:"id"`
		N  int64  `json:"n"`
		At string `json:"at"`
	}
	entries := make([]entry, 0, len(uses))
	for _, u := range uses {
		entries = append(entries, entry{ID: u.ID, N: u.N, At: u.At.UTC().Format(time.RFC3339Nano)})
	}
	raw, err := json.Marshal(entries)
	if err != nil {
		return err
	}
	return s.in(ctx, func(qs *q.Queries, _ meta.Tx) error {
		_, err := qs.FileLinksNoteUses(ctx, raw)
		return err
	})
}

// RevokeRemoved revokes the live links of the removed items of a repository in the removing transaction tx and records
// file.link.revoked for them, journaled (R-STOR-018, R-STOR-112): the item store calls it after the rows were deleted. It records
// nothing when no link was live.
func RevokeRemoved(ctx context.Context, tx meta.Tx, rec audit.Recorder, actor audit.Actor, source audit.Source, endpoint string, repoID int64, repo qname.Repo, itemIDs []int64) error {
	if len(itemIDs) == 0 {
		return nil
	}
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return errForeignTx
	}
	ids, err := q.New(ptx).FileLinksRevokeItems(ctx, q.FileLinksRevokeItemsParams{ItemIds: itemIDs, RepositoryID: repoID, RevokedBy: principal.IDOrEmpty(actor.ID)})
	if err != nil || len(ids) == 0 {
		return err
	}
	if rec == nil {
		return nil
	}
	evs := make([]audit.Event, 0, len(ids)/maxPerEvent+1)
	for i := 0; i < len(ids); i += maxPerEvent {
		evs = append(evs, RevokedEvent(actor, source, endpoint, repo, "", ReasonFileDeleted, ids[i:min(i+maxPerEvent, len(ids))]))
	}
	return audit.RecordAllTx(ctx, rec, tx, evs)
}

// maxPerEvent is the most links one file.link.revoked names, the bound of its schema's array.
const maxPerEvent = 1000
