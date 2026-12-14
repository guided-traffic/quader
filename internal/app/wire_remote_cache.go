package app

import (
	"context"
	"errors"

	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/remotecache"
	"github.com/guided-traffic/quader/internal/repository"
)

// registerRemoteCacheCleanup registers the task remote-cache-cleanup (storage.md R-STOR-045): daily at 03:00 UTC, queue maintenance,
// one run at a time. It removes content, so it is mutating: the scheduler does not start it in read-only maintenance mode (R-OPS-024).
// The handler finds the cleaner startRemoteCacheCleanup built on a replica that claims jobs.
func (a *App) registerRemoteCacheCleanup(r *jobs.Registry) {
	r.RegisterKind(remotecache.TaskName, remotecache.KindSpec(
		a.remoteCache.handler("remote cache cleanup", func(ctx context.Context, c *remotecache.Cleaner, run *jobs.Run) error {
			return c.Run(ctx, run)
		})))
	spec := jobs.TaskSpec{Schedule: remotecache.Schedule, Mutating: true}
	if t, ok := a.cfg.Maintenance.Tasks[remotecache.TaskName]; ok && t.Schedule != "" {
		spec.Schedule, spec.Disabled = t.Schedule, !t.Enabled
	}
	r.RegisterTask(remotecache.TaskName, spec)
	// The deletion of a disabled remote's cache a person asks for (DELETE …/cache, Q-REPO-505): a job of its own per repository, no
	// task.
	r.RegisterKind(remotecache.DeleteKind, remotecache.DeleteKindSpec(
		a.remoteCacheDelete.handler("remote cache deletion", func(ctx context.Context, d *remotecache.Deleter, run *jobs.Run) error {
			return d.Run(ctx, run)
		})))
}

// startRemoteCacheCleanup builds the cleaner, with its counter, and the deleter of a disabled remote's cache on a replica that claims
// jobs. The counter is the cleanup's alone: a deletion a person asks for is audited and its job says what it removed. The item store, the
// format hooks and the repositories are built later, so it asks for them when a run starts.
func (a *App) startRemoteCacheCleanup(in infra) error {
	removed := a.tele.metrics.NewCounterVec("quader_remote_cache_files_removed_total",
		"Cached files of remote repositories removed by remote-cache-cleanup after their repository's unused period.").WithLabelValues()
	c, err := remotecache.New(remotecache.Options{
		DB: in.db, Repos: lateRepositories{a}, Log: a.log.With("component", remotecache.TaskName),
		Items: func() remotecache.Remover {
			if s, ok := a.itemStore.get(); ok {
				return s
			}
			return nil
		},
		Documents: a.DocumentRows,
		Removed:   func(n int) { removed.Add(float64(n)) },
	})
	if err != nil {
		return err
	}
	a.remoteCache.set(c)
	d, err := remotecache.NewDeleter(remotecache.DeleterOptions{
		DB: in.db, Repos: lateRepositories{a}, Log: a.log.With("component", remotecache.DeleteKind),
		Items: func() remotecache.Remover {
			if s, ok := a.itemStore.get(); ok {
				return s
			}
			return nil
		},
	})
	if err != nil {
		return err
	}
	a.remoteCacheDelete.set(d)
	return nil
}

// DocumentRows returns the format hooks that drop the rows of the documents remote-cache-cleanup removes (storage.md R-STOR-045), nil
// before the formats are wired.
func (a *App) DocumentRows() remotecache.Documents {
	if h, ok := a.formatHooks.get(); ok && h != nil {
		return h
	}
	return nil
}

// lateRepositories reads the replica's repositories when a run asks, because the repository area is built after the task.
type lateRepositories struct{ a *App }

var errNoRepositories = errors.New("this replica has not wired the repositories")

func (l lateRepositories) List(ctx context.Context) ([]repository.Repository, error) {
	if r := l.a.Repositories(); r != nil {
		return r.List(ctx)
	}
	return nil, errNoRepositories
}

func (l lateRepositories) ByID(ctx context.Context, id int64) (repository.Repository, error) {
	if r := l.a.Repositories(); r != nil {
		return r.ByID(ctx, id)
	}
	return repository.Repository{}, errNoRepositories
}
