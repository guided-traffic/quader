package deb

import (
	"context"
	"errors"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/repokeys"
)

// keysStore is the group of the data port that reads the signing keys of the local and virtual repositories from the platform's custody
// (internal/repokeys, R-REPO-080): the public block of signing-key.asc and the keys a build signs with (R-DEB-016, R-DEB-018). Their
// management, rotation and journal are the custody's; the format's part of a key change is KeysChanged.
type keysStore struct{ *group }

// KeyCustody is what the data port reads of the custody.
type KeyCustody interface {
	PublicBlock(ctx context.Context, repoID int64) ([]byte, [32]byte, error)
	Signers(ctx context.Context, repoID int64) ([]repokeys.SigningKey, error)
}

var errForeignTx = errors.New("deb: the transaction is not one of internal/meta/postgres")

func queries(tx meta.Tx) (*q.Queries, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return nil, errForeignTx
	}
	return q.New(ptx), nil
}

// stamp renders a time for a statement that casts it to timestamptz.
func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func (s keysStore) custody() (KeyCustody, error) {
	if s.o.Keys == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "deb: the data port reads the signing keys from a custody it was not given")
	}
	return s.o.Keys, nil
}

// PublicCertificates returns what signing-key.asc serves (R-DEB-018).
func (s keysStore) PublicCertificates(ctx context.Context, repoID int64) ([]byte, [32]byte, error) {
	c, err := s.custody()
	if err != nil {
		return nil, [32]byte{}, err
	}
	return c.PublicBlock(ctx, repoID)
}

// SigningKeys returns the keys that sign a build, the primary first, the next key after it while one exists (R-DEB-016, R-DEB-017).
func (s keysStore) SigningKeys(ctx context.Context, repoID int64) ([]rows.SigningKey, error) {
	c, err := s.custody()
	if err != nil {
		return nil, err
	}
	signers, err := c.Signers(ctx, repoID)
	if err != nil {
		return nil, err
	}
	out := make([]rows.SigningKey, 0, len(signers))
	for _, k := range signers {
		out = append(out, rows.SigningKey{Fingerprint: k.Fingerprint, Secret: k.Secret})
	}
	return out, nil
}

// KeysChanged is the format's part of a change of a repository's keys, the custody's hook (repokeys.Format.Changed): it raises
// change_seq of every suite, so the next build signs with the keys now in force (R-DEB-017), and enqueues that build without delay
// where the queue runs; a restore's replay raises the sequence only.
func (s *Store) KeysChanged(ctx context.Context, tx meta.Tx, repoID int64) error {
	qs, err := queries(tx)
	if err != nil {
		return err
	}
	if _, err := qs.DebRaiseChangeSeq(ctx, repoID); err != nil {
		return err
	}
	if s.o.Jobs == nil {
		return nil
	}
	return s.EnqueueBuild(ctx, tx, repoID, 0)
}

// RepositoryCreated is the format's part of the creation of a repository after its first key, the custody's hook
// (repokeys.Format.Created): the first index of a virtual repository is built at once (R-DEB-026).
func (s *Store) RepositoryCreated(ctx context.Context, tx meta.Tx, repoID int64, class string) error {
	if class != "virtual" {
		return nil
	}
	return s.EnqueueBuild(ctx, tx, repoID, 0)
}
