package repokeys

import (
	"context"
	"errors"
	"time"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// repoRef is the repository an operation names.
type repoRef struct {
	ID      int64
	Project string
	// Ref is "<project>/<key>".
	Ref    string
	Format string
	Class  string
}

// sealedRow is the sealed private key of a key that may sign.
type sealedRow struct {
	ID, Fingerprint, Sealed string
}

// newRow is a key about to be stored, its secret sealed under its id.
type newRow struct {
	ID, Format, Kind, State, Origin, Sealed, By string
	RepoID                                      int64
	Material                                    Material
}

// rowStore is what the custody asks of the database inside one transaction: queries/repo_keys.sql in production (pgRows), a map in the
// unit tests.
type rowStore interface {
	// repo reads a repository; lock takes the row lock every change of a repository's keys starts with. false for an unknown id.
	repo(ctx context.Context, id int64, lock bool) (repoRef, bool, error)
	// now is the transaction's time, to the second.
	now(ctx context.Context) (time.Time, error)
	// keys reads the keys of a repository, oldest first; lock locks their rows.
	keys(ctx context.Context, repoID int64, lock bool) (keySet, error)
	sealed(ctx context.Context, repoID int64) ([]sealedRow, error)
	known(ctx context.Context, fingerprint string) (bool, error)
	insert(ctx context.Context, r newRow) error
	// setState moves a key that is not retired to a state without erasing anything; actor is who promoted it.
	setState(ctx context.Context, id, state, actor string) error
	// retire erases the private key.
	retire(ctx context.Context, id, actor string) error
}

var errForeignTx = errors.New("repokeys: the transaction is not one of internal/meta/postgres")

// pgRowsOf is the production rowStore of a transaction.
func pgRowsOf(tx meta.Tx) (rowStore, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return nil, errForeignTx
	}
	return pgRows{q.New(ptx)}, nil
}

type pgRows struct{ qs *q.Queries }

func (p pgRows) repo(ctx context.Context, id int64, lock bool) (repoRef, bool, error) {
	if lock {
		list, err := postgres.TakeRows(ctx, postgres.RepositoryWait("The repository is being changed"), func() ([]q.RepoKeysRepoLockedRow, error) {
			return p.qs.RepoKeysRepoLocked(ctx, id)
		})
		if err != nil || len(list) == 0 {
			return repoRef{}, false, err
		}
		r := list[0]
		return repoRef{ID: r.ID, Project: r.Project, Ref: r.Ref, Format: r.Format, Class: r.Class}, true, nil
	}
	list, err := p.qs.RepoKeysRepo(ctx, id)
	if err != nil || len(list) == 0 {
		return repoRef{}, false, err
	}
	r := list[0]
	return repoRef{ID: r.ID, Project: r.Project, Ref: r.Ref, Format: r.Format, Class: r.Class}, true, nil
}

func (p pgRows) now(ctx context.Context) (time.Time, error) {
	text, err := p.qs.RepoKeysNow(ctx)
	if err != nil {
		return time.Time{}, err
	}
	return time.Parse(time.RFC3339, text)
}

func (p pgRows) keys(ctx context.Context, repoID int64, lock bool) (keySet, error) {
	if lock {
		wait := postgres.ChangeWait(postgres.WaitedForRepositoryKeys, "The signing keys of the repository are being changed")
		if err := wait.Take(ctx, func() error { return p.qs.RepoKeysLock(ctx, repoID) }); err != nil {
			return nil, err
		}
	}
	list, err := p.qs.RepoKeysOf(ctx, repoID)
	if err != nil {
		return nil, err
	}
	out := make(keySet, 0, len(list))
	for _, r := range list {
		out = append(out, Key{
			ID: r.ID, RepoID: r.RepoID, Format: r.Format, Kind: r.Kind, Fingerprint: r.Fingerprint, KeyName: r.KeyName,
			Algorithm: int(r.Algorithm), Bits: int(r.Bits), KeyCreated: parseTime(r.KeyCreated), BoundSince: parseTime(r.BoundSince),
			State: r.State, Origin: r.Origin, PublicKey: r.PublicKey, CreatedAt: parseTime(r.CreatedAt), CreatedBy: r.CreatedBy,
			PromotedAt: optTime(r.PromotedAt), PromotedBy: r.PromotedBy, WithheldAt: optTime(r.WithheldAt), RetiredAt: optTime(r.RetiredAt),
			RetiredBy: r.RetiredBy,
		})
	}
	return out, nil
}

func (p pgRows) sealed(ctx context.Context, repoID int64) ([]sealedRow, error) {
	list, err := p.qs.RepoKeysSealed(ctx, repoID)
	out := make([]sealedRow, 0, len(list))
	for _, r := range list {
		out = append(out, sealedRow{ID: r.ID, Fingerprint: r.Fingerprint, Sealed: r.Sealed})
	}
	return out, err
}

func (p pgRows) known(ctx context.Context, fingerprint string) (bool, error) {
	return p.qs.RepoKeysFingerprintKnown(ctx, fingerprint)
}

func (p pgRows) insert(ctx context.Context, r newRow) error {
	m := r.Material
	bound := ""
	if !m.BoundSince.IsZero() {
		bound = stamp(m.BoundSince)
	}
	return p.qs.RepoKeysInsert(ctx, q.RepoKeysInsertParams{
		ID: r.ID, RepoID: r.RepoID, Format: r.Format, Kind: r.Kind, Fingerprint: m.Fingerprint, KeyName: m.KeyName,
		Algorithm: int16(m.Algorithm), Bits: int32(m.Bits), //nolint:gosec // the kind's algorithm number and key size: small
		KeyCreated: stamp(m.Created), BoundSince: bound, State: r.State, Origin: r.Origin, PublicKey: m.Public, PrivateKey: r.Sealed,
		CreatedBy: r.By,
	})
}

func (p pgRows) setState(ctx context.Context, id, state, actor string) error {
	_, err := p.qs.RepoKeysSetState(ctx, q.RepoKeysSetStateParams{ID: id, State: state, Actor: actor})
	return err
}

func (p pgRows) retire(ctx context.Context, id, actor string) error {
	_, err := p.qs.RepoKeysRetire(ctx, q.RepoKeysRetireParams{ID: id, RetiredBy: actor})
	return err
}

// stamp renders a time for a statement that casts it to timestamptz.
func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

// parseTime reads a time of the statements' text form; the empty string is no time.
func parseTime(text string) time.Time {
	if text == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339Nano, text)
	if err != nil {
		return time.Time{}
	}
	return t.UTC()
}

func optTime(text string) *time.Time {
	t := parseTime(text)
	if t.IsZero() {
		return nil
	}
	return &t
}
