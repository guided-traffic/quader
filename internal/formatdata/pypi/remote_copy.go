package pypi

import (
	"context"
	"io"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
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

// StoredPage implements the port: the project page a remote stores at path, read in tx and whole from the blob store, verified against
// its digest; none when it is not stored or larger than limit.
func (s *Store) StoredPage(ctx context.Context, tx meta.Tx, repoID int64, path string, limit int64) ([]byte, bool, error) {
	if s.o.Blobs == nil {
		return nil, false, nil
	}
	var r q.PyPIRemotePageRow
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		r, err = qs.PyPIRemotePage(ctx, q.PyPIRemotePageParams{RepoID: repoID, Path: path})
		return err
	})
	switch {
	case postgres.IsNoRows(err):
		return nil, false, nil
	case err != nil:
		return nil, false, err
	case r.Size > limit || len(r.BlobSha256) != 32:
		return nil, false, nil
	}
	rc, err := s.o.Blobs.Open(ctx, digest(r.BlobSha256), r.Size)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = rc.Close() }()
	doc, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, false, err
	}
	return doc, int64(len(doc)) <= limit, nil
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
