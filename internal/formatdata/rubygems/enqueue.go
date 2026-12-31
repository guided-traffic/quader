package rubygems

import (
	"context"
	"maps"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// Who asks for a build of the index (formats/rubygems.md R-GEMS-020, Q-GEMS-19940), each through the job rubygems-index and its one key
// per repository:
//
//	a push, yank, deletion, restore, copy in a local ─▶ in the change's transaction, at once: the virtual repositories above it
//	a repository created, its settings, rules, claims ─▶ in the change's transaction, at once: its own and those of the virtuals above
//	a read that finds the members moved on            ─▶ after rubygems.virtual_index_interval since the last build (RequestBuild)
//	a run a changed gem asked for, too soon           ─▶ as long after the last build as that one took, at most the interval (BuildPause)
//
// "At once" moves a build that waits for the interval to now. Without a queue (the item store of a restore) nothing is enqueued: a restore
// brings back no build, and the first read asks for one. The replay of a yank brings the queue of declared kinds (journal_marks.go).

// changedLists are the local repositories whose lists one transaction attempt changed. They live in the attempt's value slot and in its
// pre-commit step, so a retried attempt starts empty, and they rewind with a savepoint (meta.Rewindable): a copy's refused gem asks for no
// build.
type changedLists struct{ repos map[int64]bool }

// Checkpoint implements meta.Rewindable.
func (c *changedLists) Checkpoint() func() {
	saved := maps.Clone(c.repos)
	return func() { c.repos = saved }
}

type changedListsKey struct{}

// listChanged asks, in tx, for the builds a change of a gem's list in the local repository calls for. They are enqueued in the
// transaction's pre-commit step, in the stage of the repositories' rows and in the order of the repositories: the waiting build of a
// virtual repository is a row every push below it writes, so it is held for the commit only.
func (s *Store) listChanged(tx meta.Tx, repoID int64) {
	if s.b.Jobs == nil || tx == nil {
		return
	}
	c, _ := tx.Value(changedListsKey{}).(*changedLists)
	if c == nil {
		c = &changedLists{repos: map[int64]bool{}}
		tx.SetValue(changedListsKey{}, c)
		tx.BeforeAt(meta.StageRepositoryRows, func(ctx context.Context, tx meta.Tx) error {
			for _, id := range slices.Sorted(maps.Keys(c.repos)) {
				if err := s.EnqueueAbove(ctx, tx, id); err != nil {
					return err
				}
			}
			return nil
		})
	}
	c.repos[repoID] = true
}

// EnqueueBuild enqueues the build of a repository's index in tx, to run at once. A repository that serves no build has nothing to do in
// its run.
func (s *Store) EnqueueBuild(ctx context.Context, tx meta.Tx, repoID int64) error {
	if s.b.Jobs == nil {
		return nil
	}
	return indexjob.Enqueue(ctx, tx, s.b.Jobs, IndexJobKind, repoID, 0)
}

// EnqueueAbove enqueues in tx the build of every virtual repository that contains the repository, directly or through nested ones.
func (s *Store) EnqueueAbove(ctx context.Context, tx meta.Tx, repoID int64) error {
	return s.enqueueThe(ctx, tx, func(qs *q.Queries) ([]int64, error) { return qs.RubyGemsVirtualsOfMember(ctx, repoID) })
}

// EnqueueVirtuals enqueues in tx the build of every virtual RubyGems repository: a change of a global claim is in effect in each.
func (s *Store) EnqueueVirtuals(ctx context.Context, tx meta.Tx) error {
	return s.enqueueThe(ctx, tx, func(qs *q.Queries) ([]int64, error) { return qs.RubyGemsVirtualRepositories(ctx) })
}

func (s *Store) enqueueThe(ctx context.Context, tx meta.Tx, ids func(qs *q.Queries) ([]int64, error)) error {
	if s.b.Jobs == nil {
		return nil
	}
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	repos, err := ids(qs)
	if err != nil {
		return err
	}
	for _, id := range repos {
		if err := s.EnqueueBuild(ctx, tx, id); err != nil {
			return err
		}
	}
	return nil
}

// RequestBuild implements the port. A job that waits under the key moves to the earlier run time and keeps its arguments, a reindex's
// too; a running one is not touched, and the new job waits behind it for the interval, since the running one stores a build. Without a
// queue it does nothing.
func (s *Store) RequestBuild(ctx context.Context, repoID int64, now bool) error {
	if s.b.Jobs == nil {
		return nil
	}
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		if now {
			return s.EnqueueBuild(ctx, tx, repoID)
		}
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		rest, err := qs.RubyGemsBuildDelay(ctx, q.RubyGemsBuildDelayParams{IntervalUs: s.b.Interval.Microseconds(), RepoID: repoID})
		if err != nil {
			return err
		}
		_, running, err := s.b.Jobs.Running(ctx, tx, indexjob.DedupKey(repoID))
		if err != nil {
			return err
		}
		delay := requestDelay(time.Duration(rest)*time.Microsecond, s.b.Interval, running)
		return indexjob.Enqueue(ctx, tx, s.b.Jobs, IndexJobKind, repoID, delay)
	})
}

// requestDelay is how long the build a read asks for waits: the rest of the interval since the last build, the whole of it while one
// runs.
func requestDelay(rest, interval time.Duration, running bool) time.Duration {
	if running {
		return max(rest, interval)
	}
	return rest
}

// BuildPause implements the port. The run that calls it holds the key's running job, so the one enqueued here is the one that waits; where
// a change has enqueued one already, that one stays due and, when it runs, waits here in its turn. Without a queue there is no pause.
func (s *Store) BuildPause(ctx context.Context, repoID int64) (rest time.Duration, err error) {
	if s.b.Jobs == nil {
		return 0, nil
	}
	err = s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		us, err := qs.RubyGemsBuildPause(ctx, q.RubyGemsBuildPauseParams{IntervalUs: s.b.Interval.Microseconds(), RepoID: repoID})
		if rest = time.Duration(us) * time.Microsecond; err != nil || rest <= 0 {
			return err
		}
		return indexjob.Enqueue(ctx, tx, s.b.Jobs, IndexJobKind, repoID, rest)
	})
	return rest, err
}
