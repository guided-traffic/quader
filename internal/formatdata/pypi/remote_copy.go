package pypi

import (
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formatdata/stored"
	"github.com/guided-traffic/quader/internal/formats/pypi/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// What a copy out of a remote reads of it (formats/pypi.md R-PYPI-012): the project page the remote stores, which holds the upstream's
// yank (Q-PYPI-61), and the remote's upstream for the background requests that renew that page and fetch the core metadata of a copied
// wheel the remote has not stored (Q-PYPI-62).

// Background gives the upstream of one remote repository for background requests (Host.BackgroundUpstream, Q-REPO-272).
type Background interface {
	Upstream(ctx context.Context, repoID int64, jobID string) (discover.Upstream, error)
}

// BindBackground sets the upstream a copy out of a remote asks (Q-PYPI-62). The composition root binds it once, before the store
// serves; a store without it asks no upstream.
func (s *Store) BindBackground(bg Background) { s.o.Background = bg }

// BackgroundUpstream implements the port: the remote's upstream for the background requests of a copy, with the egress rules, the
// offline switch and the background share of the repository (R-REPO-055).
func (s *Store) BackgroundUpstream(ctx context.Context, repoID int64) (discover.Upstream, error) {
	if s.o.Background == nil {
		return nil, errs.E(errs.NotImplemented, errs.CodeNotImplemented, "This replica asks no upstream for a copy.")
	}
	return s.o.Background.Upstream(ctx, repoID, "")
}

// StoredPage implements the port: the project page a remote stores at path, read whole from the blob store, outside every transaction, and
// verified against its digest; none when it is not stored or larger than limit.
func (s *Store) StoredPage(ctx context.Context, repoID int64, path string, limit int64) (doc []byte, sum [32]byte, found bool, err error) {
	return s.pageRow(ctx, nil, repoID, path).Read(ctx, s.o.Blobs, limit)
}

// PageDigest implements the port.
func (s *Store) PageDigest(ctx context.Context, tx meta.Tx, repoID int64, path string) ([32]byte, error) {
	return s.pageRow(ctx, tx, repoID, path).Digest()
}

// HoldPageDigest implements the port.
func (s *Store) HoldPageDigest(ctx context.Context, tx meta.Tx, repoID int64, path string) ([32]byte, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return [32]byte{}, err
	}
	sum, err := qs.PyPIHoldRemotePage(ctx, q.PyPIHoldRemotePageParams{RepoID: repoID, Path: path})
	return stored.RowOf(sum, 0, err).Digest()
}

func (s *Store) pageRow(ctx context.Context, tx meta.Tx, repoID int64, path string) stored.Row {
	var r q.PyPIRemotePageRow
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		r, err = qs.PyPIRemotePage(ctx, q.PyPIRemotePageParams{RepoID: repoID, Path: path})
		return err
	})
	return stored.RowOf(r.BlobSha256, r.Size, err)
}

// StoredPageState implements the port: whether the project page a remote stores at path is current on the database clock, and when it
// was last validated (Q-PYPI-64).
func (s *Store) StoredPageState(ctx context.Context, repoID int64, path string) (rows.PageState, error) {
	var r q.PyPIRemotePageStateRow
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		r, err = qs.PyPIRemotePageState(ctx, q.PyPIRemotePageStateParams{RepoID: repoID, Path: path})
		return err
	})
	switch {
	case postgres.IsNoRows(err):
		return rows.PageState{}, nil
	case err != nil:
		return rows.PageState{}, err
	}
	return rows.PageState{Stored: true, Current: r.Current, ValidatedAt: time.UnixMicro(r.ValidatedUs).UTC()}, nil
}
