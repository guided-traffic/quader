package testenv

import (
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// The bounds of [Stack.WaitJob]. jobStall is how long a job may stand still: due and unclaimed while nothing of its queue runs, or
// running under a lease nobody renews (a worker renews it every jobs.heartbeat_interval, 15 s by default). jobGuard ends a wait for a job
// that keeps moving: a job of a test's few bytes that runs for minutes is a defect, not a slow host.
const (
	jobStall = 30 * time.Second
	jobGuard = 5 * time.Minute
)

// JobEnd is how a job ended: the job table's result of a job that succeeded.
type JobEnd struct {
	ID, Kind string
	// Result is the job's result as JSON text, "" when it set none.
	Result string
}

// jobLook is one look at a job and its queue.
type jobLook struct {
	kind, queue, state, err, result string
	attempt, maxAttempts            int
	// delayed: the job waits for its run_at; leased: it runs under a lease that is still live; queueBusy: another job of its queue runs
	// under a live lease, so the queue's slots are taken.
	delayed, leased, queueBusy bool
	// running names the other jobs of its queue that run.
	running string
}

// moving reports whether the job is on its way: it waits for its time, runs under a live lease, or waits for its queue's slots while
// another job of the queue runs.
func (j jobLook) moving() bool {
	switch j.state {
	case "queued":
		return j.delayed || j.queueBusy
	case "running":
		return j.leased
	}
	return false
}

func (j jobLook) String() string {
	return fmt.Sprintf("%s in queue %s, %s, attempt %d of %d (delayed %t, lease live %t; running in its queue: %q)",
		j.kind, j.queue, j.state, j.attempt, j.maxAttempts, j.delayed, j.leased, j.running)
}

// WaitJob waits until the job id has succeeded and returns its result. It follows the job instead of a clock (architecture.md
// Q-ARCH-702): a slow host waits longer only while the job moves (it waits for its run_at, waits for its queue while another job of the
// queue runs, or runs under a live lease), and the wait fails at once with the job's state when the job errs: a failed or cancelled job,
// or an attempt that recorded an error and waits to try again. A job that stands still for jobStall, or keeps moving for jobGuard, fails
// the wait with its state and its queue's.
func (s *Stack) WaitJob(tb testing.TB, id string) JobEnd {
	tb.Helper()
	start := time.Now()
	moved := start
	for {
		j, ok := s.lookJob(tb, id)
		switch {
		case !ok:
			tb.Fatalf("no job %s", id)
		case j.state == "succeeded":
			return JobEnd{ID: id, Kind: j.kind, Result: j.result}
		case j.state != "queued" && j.state != "running":
			tb.Fatalf("the job %s ended %s: %s; error %s", id, j.state, j, j.err)
		case j.err != "":
			tb.Fatalf("the job %s failed an attempt and waits to try again: %s; error %s", id, j, j.err)
		}
		now := time.Now()
		if j.moving() {
			moved = now
		}
		switch {
		case now.Sub(moved) > jobStall:
			tb.Fatalf("the job %s has not moved for %s: %s", id, jobStall, j)
		case now.Sub(start) > jobGuard:
			tb.Fatalf("the job %s has not ended within %s: %s", id, jobGuard, j)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// WaitJobsOfKind waits, as [Stack.WaitJob] does, until no job of the kind is queued or running: every one there is, and every one they
// queue, has succeeded.
func (s *Stack) WaitJobsOfKind(tb testing.TB, kind string) {
	tb.Helper()
	for {
		var ids []string
		s.Query(`SELECT id::text FROM job WHERE kind = $1 AND state IN ('queued', 'running', 'cancelling') ORDER BY created_at`,
			func(r pgx.Rows) error {
				var id string
				err := r.Scan(&id)
				ids = append(ids, id)
				return err
			}, kind)
		if len(ids) == 0 {
			return
		}
		for _, id := range ids {
			s.WaitJob(tb, id)
		}
	}
}

// lookJob reads the job and its queue in one statement, on the database's clock, which the leases and run_at use.
func (s *Stack) lookJob(tb testing.TB, id string) (jobLook, bool) {
	tb.Helper()
	var j jobLook
	found := false
	s.Query(`SELECT j.kind, j.queue, j.state::text, COALESCE(j.error::text, ''), COALESCE(j.result::text, ''), j.attempt, j.max_attempts,
			j.run_at > now(), COALESCE(j.locked_until > now(), false),
			EXISTS (SELECT 1 FROM job o WHERE o.queue = j.queue AND o.id <> j.id AND o.state IN ('running', 'cancelling') AND o.locked_until > now()),
			COALESCE((SELECT string_agg(o.kind || ' ' || o.state::text, ', ' ORDER BY o.started_at) FROM job o
			           WHERE o.queue = j.queue AND o.id <> j.id AND o.state IN ('running', 'cancelling')), '')
		  FROM job j WHERE j.id = $1::uuid`, func(r pgx.Rows) error {
		found = true
		return r.Scan(&j.kind, &j.queue, &j.state, &j.err, &j.result, &j.attempt, &j.maxAttempts, &j.delayed, &j.leased, &j.queueBusy, &j.running)
	}, id)
	return j, found
}
