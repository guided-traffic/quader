package deb

import (
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// DefaultIndexDelay is deb.index_delay's default, used when Options.IndexDelay is zero.
const DefaultIndexDelay = 2 * time.Second

// enqueue enqueues an automatic build in the caller's transaction (Q-ARCH-384): a waiting build is moved to the earlier time. Without
// a queue nothing is enqueued.
func (g *group) enqueue(ctx context.Context, tx meta.Tx, repoID int64, delay time.Duration) error {
	if g.o.Jobs == nil {
		return nil
	}
	return indexjob.Enqueue(ctx, tx, g.o.Jobs, IndexJobKind, repoID, delay)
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
// the transaction's pre-commit step on the shared frame (indexjob.Raiser, Q-DEB-157). changed says that a change happened that a build
// must publish; after, when not nil, reads the numbers a client waits on once the suites are raised.
func (g *group) raise(tx meta.Tx, repoID int64, suites []string, changed bool, after afterRaise) {
	var fn indexjob.After[rows.SuiteSeq]
	if after != nil {
		fn = func(ctx context.Context, tx meta.Tx, raised map[string]rows.SuiteSeq) error {
			qs, err := txQueries(tx)
			if err != nil {
				return err
			}
			return after(ctx, qs, raised)
		}
	}
	g.raiser().Add(tx, repoID, suites, changed, fn)
}

// withhold is, in a restore's replay, the pre-commit step that withholds the index files of the suites a file left, here and in the
// virtual repositories above, until the next build published (R-DEB-032, Q-ARCH-1526): their generation is the backup's and names the
// file. Outside a replay it is nil: a deletion of the running system reaches the indexes with its build, after deb.index_delay.
func (g *group) withhold(repoID int64, suites []string) afterRaise {
	if !g.o.Replay || len(suites) == 0 {
		return nil
	}
	return func(ctx context.Context, qs *q.Queries, _ map[string]rows.SuiteSeq) error {
		return qs.DebWithholdIndexes(ctx, q.DebWithholdIndexesParams{RepoID: repoID, Suites: suites})
	}
}

// raiser is the frame's raiser of the Debian suites.
func (g *group) raiser() indexjob.Raiser[rows.SuiteSeq] {
	return indexjob.Raiser[rows.SuiteSeq]{
		Slot: "deb",
		Raise: func(ctx context.Context, tx meta.Tx, repoID int64, suites []string) (map[string]rows.SuiteSeq, error) {
			qs, err := txQueries(tx)
			if err != nil {
				return nil, err
			}
			return raise(ctx, qs, repoID, suites)
		},
		Enqueue: g.enqueueDefault,
	}
}

// afterRaise runs in the pre-commit step after the raise of a repository's suites, with the numbers of the suites it raised.
type afterRaise func(ctx context.Context, qs *q.Queries, raised map[string]rows.SuiteSeq) error

// EnqueueFullBuilds enqueues a full build of every local and virtual Debian repository, in tx: the fix-up of a restore (R-DEB-032).
// It needs no queue: it writes the declared kind, whose rows the workers find by polling.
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
		if _, err := jobs.EnqueueTx(ctx, tx, indexKind, indexjob.Spec(IndexJobKind, id, 0, indexjob.Args{Full: true}, nil, "")); err != nil {
			return err
		}
	}
	return nil
}

// Queries gives the statements of the store a transaction of the composition root runs (the lookup of a repository for a build).
func (s *Store) Queries(tx meta.Tx) (*q.Queries, error) { return txQueries(tx) }
