package terraform

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
)

// queueRecorder records the jobs a store enqueues; a job runs under every key.
type queueRecorder struct{ specs []jobs.EnqueueSpec }

func (r *queueRecorder) Enqueue(_ context.Context, _ meta.Tx, e jobs.EnqueueSpec) (jobs.Result, error) {
	r.specs = append(r.specs, e)
	return jobs.Result{Created: true}, nil
}

func (r *queueRecorder) Running(context.Context, meta.Tx, string) (jobs.Job, bool, error) {
	return jobs.Job{ID: "1"}, true, nil
}

// TestR_TF_021_ARestoreQueuesTheReindexBehindARunningOne: the queue a restore uses enqueues the repository's reindex under its key even
// while one runs, where the reindex endpoint answers the running job as a conflict; a replica without the queue answers 501
// (R-TF-021, R-TF-011). Unit, microseconds.
func TestR_TF_021_ARestoreQueuesTheReindexBehindARunningOne(t *testing.T) {
	rec := &queueRecorder{}
	s := &Store{o: Options{Jobs: rec}}
	if err := s.QueueReindex(context.Background(), nil, 7); err != nil {
		t.Fatal(err)
	}
	got := func(e jobs.EnqueueSpec) [4]string { return [4]string{e.Kind, e.DedupKey, e.TargetKind, e.TargetKey} }
	want := [4]string{ReindexJobKind, "index:7", "repository", "7"}
	if len(rec.specs) != 1 || got(rec.specs[0]) != want {
		t.Errorf("enqueued %+v, want %+v", rec.specs, want)
	}
	if _, conflict, err := s.Reindex(context.Background(), nil, 7, ""); err != nil || !conflict {
		t.Errorf("the endpoint's reindex beside a running one: conflict %v, %v", conflict, err)
	}
	if err := (&Store{}).QueueReindex(context.Background(), nil, 7); errs.KindOf(err) != errs.NotImplemented {
		t.Errorf("without the queue: %v", err)
	}
}
