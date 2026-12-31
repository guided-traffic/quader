package repository

import (
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// A change that enables a remote member has the names in front of it compared while the remote is stored disabled (R-REPO-048). A format
// whose name server reads an index queues the fill of that index as a job, which reads the stored row (Q-REPO-142090):
//
//	the write rolls back to ask ──▶ asStored: remote_check_fills (repository, version stored, end)
//	                               └▶ the guard ──▶ the name server queues the fill
//	the fill ──▶ ForCheckFill ──▶ disabled, and a record that has not ended names its version: the row, switched on in memory
//	                          └─▶ else the row as it is stored: the engine refuses it while it is disabled
//
// checkFillKeep is how long a try of the change lets the fills of its check read the remote. No fill's timeout is longer than 10 minutes
// (the parses of Debian and RPM), so a fill that a failed attempt puts off runs again within it. Each try renews it.
const checkFillKeep = 15 * time.Minute

// allowCheckFills records that the fills of a shadowing check may read the remotes of the ids in the versions they are stored in.
func (s *Service) allowCheckFills(ctx context.Context, ids, versions []int64) error {
	if len(ids) == 0 {
		return nil
	}
	return s.run.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		return qs.AllowRemoteCheckFills(ctx, q.AllowRemoteCheckFillsParams{Ids: ids, Versions: versions, KeepSecs: checkFillKeep.Seconds()})
	})
}

// checkFillReader is a [Reader] that knows the records of allowCheckFills.
type checkFillReader interface {
	copyReader
	CheckFill(ctx context.Context, id int64) (version int64, ok bool, err error)
}

var _ checkFillReader = (*SnapshotReader)(nil)

// CheckFill returns the configuration version in which a fill of the shadowing check may read the repository of an id now; ok is false
// where no record holds. [ForCheckFill] calls it.
func (r *SnapshotReader) CheckFill(ctx context.Context, id int64) (version int64, ok bool, err error) {
	err = r.run.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		rows, err := qs.RemoteCheckFill(ctx, id)
		if err == nil && len(rows) > 0 {
			version, ok = rows[0], true
		}
		return err
	})
	return version, ok, err
}

// ForCheckFill returns the repository repo, read from r, as a fill of the shadowing check reads it (Q-REPO-142090): switched on where it
// is stored disabled and a try of the change that enables it recorded that version, else as it is stored. A copy of r that is behind the
// record is read again. Only the fill a name server queued asks it: every other run and every client's request take the row as it is.
func ForCheckFill(ctx context.Context, r Reader, repo Repository) (Repository, error) {
	c, ok := r.(checkFillReader)
	if !ok || !repo.Disabled || repo.Lifecycle == Deleting {
		return repo, nil
	}
	version, ok, err := c.CheckFill(ctx, repo.rid)
	if err != nil || !ok {
		return repo, err
	}
	if repo.Version != version {
		if repo, err = c.ByIDAfter(ctx, repo.rid, repo.Version); err != nil {
			return Repository{}, err
		}
	}
	if repo.Version == version && repo.Lifecycle != Deleting {
		repo.Disabled = false
	}
	return repo, nil
}
