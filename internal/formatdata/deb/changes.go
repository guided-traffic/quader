package deb

import (
	"context"
	"maps"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// DefaultIndexDelay is deb.index_delay's default, used when Options.IndexDelay is zero.
const DefaultIndexDelay = 2 * time.Second

// indexSpec is the registration of the deb-index kind, without its handler (jobs.go registers the same).
func indexSpec() jobs.KindSpec {
	return jobs.KindSpec{Queue: "index", DedupMode: jobs.Coalesce, MaxAttempts: 5, Timeout: indexTimeout}
}

// enqueue enqueues an automatic build in the caller's transaction (Q-ARCH-384): a waiting build is moved to the earlier time. Without
// a queue nothing is enqueued (the restore's replay, whose fix-up enqueues the full builds).
func (g *group) enqueue(ctx context.Context, tx meta.Tx, repoID int64, delay time.Duration) error {
	if g.o.Jobs == nil {
		return nil
	}
	_, err := g.o.Jobs.Enqueue(ctx, tx, buildSpec(repoID, delay, IndexJobArgs{}, nil, ""))
	return err
}

// enqueueDefault enqueues the build of a change after deb.index_delay (R-DEB-010).
func (g *group) enqueueDefault(ctx context.Context, tx meta.Tx, repoID int64) error {
	delay := g.o.IndexDelay
	if delay <= 0 {
		delay = DefaultIndexDelay
	}
	return g.enqueue(ctx, tx, repoID, delay)
}

// raise raises change_seq of the suites and enqueues the build that publishes the change after deb.index_delay (R-DEB-010), both in
// the transaction's pre-commit step (Q-DEB-157): the row of a suite and the waiting build of the repository are what every change of
// the repository writes, so they are taken in the stage of the repository's rows, after the work of every other step, and held for
// the commit only (meta.StageRepositoryRows, Q-REPO-624). changed says that a change happened that a build must
// publish: a suite created by it starts with change_seq 1 and is not raised, but it needs its build as much as a raised one. after,
// when not nil, runs in the same step once the suites are raised: the reading of the numbers a client waits on, given the numbers
// of the suites the step raised, which the raise returns, so that only the others are read while the rows are held.
func (g *group) raise(tx meta.Tx, repoID int64, suites []string, changed bool, after afterRaise) {
	p, _ := tx.Value(raisesKey{}).(*pendingRaises)
	if p == nil {
		p = &pendingRaises{repos: map[int64]*pendingRaise{}}
		tx.SetValue(raisesKey{}, p)
		tx.BeforeAt(meta.StageRepositoryRows, func(ctx context.Context, tx meta.Tx) error { return g.raiseAtCommit(ctx, tx, p) })
	}
	r := p.repos[repoID]
	if r == nil {
		r = &pendingRaise{suites: map[string]bool{}}
		p.repos[repoID] = r
	}
	for _, s := range suites {
		r.suites[s] = true
	}
	r.changed = r.changed || changed
	if after != nil {
		r.after = append(r.after, after)
	}
}

// raisesKey is the key of the transaction's slot that holds what its pre-commit step raises.
type raisesKey struct{}

// pendingRaises are the raises of one transaction attempt, per repository. They live in the attempt's value slot and in the closure of
// its pre-commit step, so a retried attempt starts empty, and they rewind with a savepoint (meta.Rewindable): the raise of a copy's
// refused unit leaves no change_seq raise and no build in the target (storage.md Q-STOR-776).
type pendingRaises struct{ repos map[int64]*pendingRaise }

var _ meta.Rewindable = (*pendingRaises)(nil)

// Checkpoint implements meta.Rewindable: a copy of every repository's raise, put back by the function it returns.
func (p *pendingRaises) Checkpoint() func() {
	saved := make(map[int64]*pendingRaise, len(p.repos))
	for id, r := range p.repos {
		saved[id] = &pendingRaise{suites: maps.Clone(r.suites), changed: r.changed, after: slices.Clone(r.after)}
	}
	return func() { p.repos = saved }
}

type pendingRaise struct {
	suites  map[string]bool
	changed bool
	after   []afterRaise
}

// afterRaise runs in the pre-commit step after the raise of a repository's suites, with the numbers of the suites it raised.
type afterRaise func(ctx context.Context, qs *q.Queries, raised map[string]rows.SuiteSeq) error

// raiseAtCommit is the pre-commit step of raise: per repository in the order of its id, one raise of the suites, the build, and then
// the readers of the numbers.
func (g *group) raiseAtCommit(ctx context.Context, tx meta.Tx, p *pendingRaises) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	ids := slices.Sorted(maps.Keys(p.repos))
	for _, id := range ids {
		r := p.repos[id]
		raised, err := raise(ctx, qs, id, slices.Sorted(maps.Keys(r.suites)))
		if err != nil {
			return err
		}
		if r.changed {
			if err := g.enqueueDefault(ctx, tx, id); err != nil {
				return err
			}
		}
		for _, fn := range r.after {
			if err := fn(ctx, qs, raised); err != nil {
				return err
			}
		}
	}
	return nil
}

// EnqueueFullBuilds enqueues a full build of every local and virtual Debian repository, in tx: the fix-up of a restore (R-DEB-032).
// It needs no queue: the restore holds none, and the workers find the rows by polling.
func EnqueueFullBuilds(ctx context.Context, tx meta.Tx) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	ids, err := qs.DebIndexedRepositories(ctx)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := jobs.EnqueueTx(ctx, tx, indexSpec(), buildSpec(id, 0, IndexJobArgs{Full: true}, nil, "")); err != nil {
			return err
		}
	}
	return nil
}

// Queries gives the statements of the store a transaction of the composition root runs (the lookup of a repository for a build).
func (s *Store) Queries(tx meta.Tx) (*q.Queries, error) { return txQueries(tx) }
