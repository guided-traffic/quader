package testenv

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/vuln"
)

// EvaluateQueued requires that a change of the configuration made through r queued the advisory and its evaluation, and runs that
// evaluation to the end. The change delays it past the change-log bound (claimSettle of internal/repository); r is the replica that made
// the change, so the helper waits until its snapshot and claim index applied the change log and takes the delay away.
func (s *Stack) EvaluateQueued(tb testing.TB, r *Replica, advisory string) {
	tb.Helper()
	if got := s.Number(`SELECT count(*) FROM vuln_pending_evaluation WHERE advisory_id = $1`, advisory); got != 1 {
		tb.Fatalf("the change queued %s %d times, want once", advisory, got)
	}
	job := s.Text(`SELECT COALESCE((SELECT id::text FROM job WHERE kind = $1 AND state = 'queued' LIMIT 1), '')`, vuln.KindEvaluate)
	if job == "" {
		tb.Fatal("the change enqueued no evaluation")
	}
	if err := r.App.Changes().PollNow(context.Background()); err != nil {
		tb.Fatal(err)
	}
	// The waiting job absorbs an enqueue without a delay, which brings it forward and wakes the workers.
	res, err := r.App.Queue().EnqueueNow(context.Background(), jobs.EnqueueSpec{Kind: vuln.KindEvaluate, DedupKey: vuln.DedupEvaluate})
	if err != nil || res.Job.ID != job {
		tb.Fatalf("bring the evaluation %s forward: job %s, %v", job, res.Job.ID, err)
	}
	s.WaitJob(tb, job)
}
