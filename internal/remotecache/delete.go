package remotecache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/repository"
)

// DeleteKind is the job that deletes the cache of a disabled remote repository on a person's request
// (repositories-and-proxy.md R-REPO-045, Q-REPO-505): every cached file, whatever its last use, in batches as remote-cache-cleanup
// removes the unused ones. The cleanup rules and remote-cache-cleanup stay the automatic path; this one is asked for.
const DeleteKind = "remote-cache-delete"

// DeleteKindSpec is the registration of the kind: queue maintenance, one job per repository at a time (the key is DeleteKey), three
// attempts; a job that stops continues from its checkpoint.
func DeleteKindSpec(h jobs.Handler) jobs.KindSpec {
	return jobs.KindSpec{Queue: "maintenance", DedupMode: jobs.Exclusive, MaxAttempts: 3, Handler: h}
}

// DeleteKey is the job key of a repository's deletion: a second request while one waits or runs finds that one.
func DeleteKey(repoID int64) string { return DeleteKind + ":" + strconv.FormatInt(repoID, 10) }

// DeleteArgs are the arguments of a deletion: the repository and who asked, whom every removal names in the audit trail.
type DeleteArgs struct {
	RepoID int64       `json:"repoId"`
	Key    string      `json:"key"`
	Actor  audit.Actor `json:"actor"`
}

// DeleteResult is what a deletion records for the job API.
type DeleteResult struct {
	// Removed is the number of files the job removed.
	Removed int `json:"removed"`
	// Paused is set when the deletion pause (R-HA-025) stopped the job; a new request after the resume deletes the rest.
	Paused bool `json:"paused,omitempty"`
	// Enabled is set when the repository serves again: the job stopped and the files left stay (Q-REPO-505).
	Enabled bool `json:"enabled,omitempty"`
}

// Reader finds a repository by its ID; *repository.SnapshotReader implements it.
type Reader interface {
	ByID(ctx context.Context, id int64) (repository.Repository, error)
}

// DeleterOptions configure [NewDeleter].
type DeleterOptions struct {
	DB meta.Runner
	// Repos finds the repository of a job; *repository.SnapshotReader implements it.
	Repos Reader
	// Items gives the item store when a job starts (it is built after the kind's registration); nil fails the job.
	Items func() Remover
	// Batch is the number of files per transaction; 0 is 500.
	Batch int
	// Removed is told how many files a batch removed, for the counter; nil is ignored.
	Removed func(n int)
	Log     *slog.Logger
}

// Deleter runs the kind.
type Deleter struct{ o DeleterOptions }

// NewDeleter creates the deleter.
func NewDeleter(o DeleterOptions) (*Deleter, error) {
	if o.DB == nil || o.Repos == nil || o.Items == nil {
		return nil, errors.New("remote-cache-delete: the job needs a database, the repositories and the item store")
	}
	if o.Batch <= 0 {
		o.Batch = batchSize
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	return &Deleter{o: o}, nil
}

// Run is the handler of the kind.
func (d *Deleter) Run(ctx context.Context, run *jobs.Run) error {
	var a DeleteArgs
	if err := json.Unmarshal(run.Args, &a); err != nil || a.RepoID == 0 {
		return jobs.Permanent(fmt.Errorf("remote-cache-delete: the arguments name no repository: %w", err))
	}
	var cp Checkpoint
	if _, err := run.LoadCheckpoint(&cp); err != nil {
		return err
	}
	res, err := d.Delete(ctx, a, cp.Path, func(done int, after string) error {
		if err := run.SaveCheckpoint(ctx, Checkpoint{Repo: a.RepoID, Path: after}); err != nil {
			return err
		}
		// The total is unknown: the files of an examination stay, and a switch-on ends the job early.
		return run.SaveProgress(ctx, int64(done), 0, jobs.UnitItems)
	})
	if serr := run.SetResult(res); err == nil {
		err = serr
	}
	return err
}

// Delete removes the cached files of the repository after the path after, in batches of their own transactions. Each batch reads the
// deletion pause and takes only files of a remote that is still disabled, with its row locked against a switch-on until the batch
// commits (RemoteCacheDeletable), so a repository that serves again loses no file; the files an examination names and the image
// scanning's database in use stay, as the cleanup leaves them. save is called after every batch with the files removed so far and the
// last path.
func (d *Deleter) Delete(ctx context.Context, a DeleteArgs, after string, save func(done int, after string) error) (DeleteResult, error) {
	var res DeleteResult
	rm := d.o.Items()
	if rm == nil {
		return res, errors.New("remote-cache-delete: this replica has not wired the item store")
	}
	repo, err := d.o.Repos.ByID(ctx, a.RepoID)
	if err != nil {
		return res, err
	}
	ref := items.RepoOf(repo)
	for {
		if err := ctx.Err(); err != nil {
			return res, context.Cause(ctx)
		}
		var paths []string
		err := d.o.DB.InTx(ctx, func(tx meta.Tx) error {
			ptx, ok := postgres.Unwrap(tx)
			if !ok {
				return errors.New("remote-cache-delete: the transaction is not one of internal/meta/postgres")
			}
			qs := q.New(ptx)
			p, err := qs.DeletionsPaused(ctx)
			if err != nil {
				return err
			}
			if res.Paused = len(p) > 0; res.Paused {
				return nil
			}
			paths, err = qs.RemoteCacheDeletable(ctx, q.RemoteCacheDeletableParams{
				RepoID: a.RepoID, AfterPath: after, MaxRows: int32(d.o.Batch), //nolint:gosec // bounded by the option
			})
			if err != nil || len(paths) == 0 {
				return err
			}
			return rm.RemoveIn(ctx, tx, items.RemoveSpec{Repo: ref, Paths: paths, Actor: a.Actor})
		})
		if err != nil || res.Paused || len(paths) == 0 {
			if err == nil && !res.Paused {
				res.Enabled = d.serves(ctx, a.RepoID)
			}
			d.log(a, res, err)
			return res, err
		}
		res.Removed += len(paths)
		if d.o.Removed != nil {
			d.o.Removed(len(paths))
		}
		after = paths[len(paths)-1]
		if err := save(res.Removed, after); err != nil {
			return res, err
		}
	}
}

// serves reports whether the repository is enabled again, which ended the job before its files did; a failed read says no.
func (d *Deleter) serves(ctx context.Context, id int64) bool {
	repo, err := d.o.Repos.ByID(ctx, id)
	return err == nil && !repo.Disabled
}

func (d *Deleter) log(a DeleteArgs, res DeleteResult, err error) {
	switch {
	case err != nil:
		d.o.Log.Warn("remote-cache-delete failed", "repository", a.Key, "removed", res.Removed, "error", err)
	case res.Paused:
		d.o.Log.Info("remote-cache-delete stopped: deletions are paused", "repository", a.Key, "removed", res.Removed)
	default:
		d.o.Log.Info("remote-cache-delete ended", "repository", a.Key, "removed", res.Removed, "enabled", res.Enabled)
	}
}
