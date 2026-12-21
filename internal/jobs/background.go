package jobs

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// backgroundQueues are the queues whose jobs fetch from a remote repository in the background (R-REPO-055): the downloads ahead of a
// client and the index step (downloads), the mirror passes (mirror) and the parses of a remote's indexes (index).
var backgroundQueues = []string{"downloads", "mirror", "index"}

// backgroundRunsEvery is how old the count of the running jobs may be before a fetch reads it again.
const backgroundRunsEvery = 2 * time.Second

// BackgroundRuns divides a remote repository's background share B among the workers that work on it (repositories-and-proxy.md
// R-REPO-055, Q-HA-585), so that more slots or more workers never fetch more from one upstream: a worker that runs own of the runs
// jobs of the repository takes ceil(B × own ÷ runs), which over h workers is at most B + h − 1, and a repository only this worker
// works on keeps the whole share. The jobs are counted in PostgreSQL, one statement for every repository, at most every two seconds
// and only while background fetches start; nothing is written, and Valkey plays no part.
type BackgroundRuns struct {
	// count reads the repositories other workers work on too.
	count func(ctx context.Context) ([]q.BackgroundRunsRow, error)
	log   *slog.Logger
	now   func() time.Time

	mu     sync.Mutex
	read   time.Time
	shared map[int64]runs
	failed bool
}

// runs are the running jobs of a repository: those of this worker and those of every worker.
type runs struct{ own, all int }

// NewBackgroundRuns creates the count of the replica uid (job.locked_by) over the request pool.
func NewBackgroundRuns(db q.DBTX, uid string, log *slog.Logger) *BackgroundRuns {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &BackgroundRuns{log: log, now: time.Now, count: func(ctx context.Context) ([]q.BackgroundRunsRow, error) {
		return q.New(db).BackgroundRuns(ctx, q.BackgroundRunsParams{InstanceUid: uid, Queues: backgroundQueues})
	}}
}

// Share is this worker's part of the background share of a repository, at least 1. A read that fails keeps the last count: a share
// must not depend on PostgreSQL for the fetch at hand.
func (b *BackgroundRuns) Share(ctx context.Context, repoID int64, share int) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	if now := b.now(); b.read.IsZero() || now.Sub(b.read) >= backgroundRunsEvery {
		b.refresh(ctx)
		b.read = now
	}
	r, ok := b.shared[repoID]
	if !ok {
		return max(1, share)
	}
	// A job this worker claimed after the read is not in it: the fetch at hand belongs to one, so own is at least 1.
	if r.own == 0 {
		r.own, r.all = 1, r.all+1
	}
	return part(share, r.own, r.all)
}

// part is the share of a worker that runs own of all jobs, rounded up, at least 1.
func part(share, own, all int) int { return max(1, (share*own+all-1)/all) }

// refresh reads the repositories other workers work on; the caller holds mu, so the fetches that start together wait for one read.
func (b *BackgroundRuns) refresh(ctx context.Context) {
	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	rows, err := b.count(rctx)
	if err != nil {
		if !b.failed {
			b.log.Warn("the running background jobs were not counted; the shares of the remotes stay", "error", err)
		}
		b.failed = true
		return
	}
	b.failed = false
	b.shared = make(map[int64]runs, len(rows))
	for _, r := range rows {
		b.shared[r.RepoID] = runs{own: int(r.Own), all: int(r.Runs)}
	}
}
