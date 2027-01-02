//go:build integration

package coordination

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/jobs"
)

// TestR_ARCH_016_ACancelAskedForWhileTheRunFails: a job whose cancellation is asked for while its run fails, before the handler hears of it,
// ends cancelled and keeps no time of a next run, whatever the failure is, with attempts left and on the last one; it counts as cancelled
// and hands nothing to the job behind it. So does one whose lease ran out. One web and one worker replica, six jobs without data, about 1 s
// past the replicas' start.
func TestR_ARCH_016_ACancelAskedForWhileTheRunFails(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	started, goOn := make(chan string, 10), make(chan struct{}, 10)
	handler := func(ctx context.Context, run *jobs.Run) error {
		var does string
		if err := json.Unmarshal(run.Args, &does); err != nil {
			return err
		}
		if err := run.SaveCheckpoint(ctx, 7); err != nil {
			return err
		}
		started <- run.ID
		<-goOn
		if does == "permanent" {
			return jobs.Permanent(errTheJobs)
		}
		return errTheJobs
	}
	kinds := func(r *jobs.Registry, rep *replica) {
		r.RegisterKind("it.cancelled", jobs.KindSpec{DedupMode: jobs.Coalesce, HandsOver: true, MaxAttempts: 5, Handler: handler})
	}
	// The heartbeat tells a handler of the cancellation: here it beats seldom, so that the run fails first.
	quick := defaultJobs()
	quick.PollInterval, quick.HeartbeatInterval = 100*time.Millisecond, 5*time.Second
	web := e.newReplica("cancel-web", replicaOpts{role: "web", jobs: quick, kinds: kinds})
	worker := e.newReplica("cancel-worker", replicaOpts{role: "worker", jobs: quick, kinds: kinds})

	cancelled := func(t *testing.T, id string) {
		t.Helper()
		j := e.at(t).waited(id, func(waitedJob) bool { return true })
		if j.state != jobs.StateCancelled || j.code != "cancelled" {
			t.Errorf("%+v, want it cancelled", j)
		}
	}
	runs := 0
	// fail runs a job that failed attempt times before, asks for its cancellation while it runs, calls meanwhile, and lets the run fail.
	fail := func(t *testing.T, does string, attempt int, meanwhile func(id string)) string {
		t.Helper()
		id := uuidV4()
		e.at(t).exec(`INSERT INTO job (id, kind, state, args, attempt, max_attempts, dedup_key, dedup_mode)
			VALUES ($1::uuid, 'it.cancelled', 'queued', to_jsonb($2::text), $3, 5, $1::text, 'coalesce')`, id, does, attempt)
		if got := <-started; got != id {
			t.Fatalf("the job %s runs, want %s", got, id)
		}
		runs++
		if j, ok, err := web.queue.Cancel(ctx, id); err != nil || !ok || j.State != jobs.StateCancelling {
			t.Fatalf("the cancellation: %+v, %v, %v", j, ok, err)
		}
		if meanwhile != nil {
			meanwhile(id)
		}
		goOn <- struct{}{}
		return id
	}

	t.Run("with attempts left", func(t *testing.T) { cancelled(t, fail(t, "own", 0, nil)) })
	t.Run("on the last attempt", func(t *testing.T) { cancelled(t, fail(t, "own", 4, nil)) })
	t.Run("a permanent failure", func(t *testing.T) { cancelled(t, fail(t, "permanent", 0, nil)) })
	t.Run("another job waits behind it", func(t *testing.T) {
		e := e.at(t)
		var behind string
		cancelled(t, fail(t, "own", 0, func(id string) {
			newer, err := web.enqueueTx(ctx, jobs.EnqueueSpec{Kind: "it.cancelled", DedupKey: id, Args: "own", Delay: time.Hour})
			if err != nil || !newer.Created {
				t.Fatalf("%+v, %v", newer, err)
			}
			behind = newer.Job.ID
		}))
		if j := e.waited(behind, func(waitedJob) bool { return true }); j.state != jobs.StateQueued || j.checkpoint != "" {
			t.Errorf("the job behind it: %+v, want it queued from the beginning", j)
		}
	})
	t.Run("the lease ran out", func(t *testing.T) {
		e, id := e.at(t), uuidV4()
		e.exec(`INSERT INTO job (id, kind, state, args, attempt, max_attempts, locked_by, locked_until, started_at)
			VALUES ($1::uuid, 'it.cancelled', 'cancelling', '"own"', 5, 5, $1::uuid, now() - interval '1 second', now())`, id)
		if j := e.waited(id, ended); j.state != jobs.StateCancelled || j.code != "cancelled" {
			t.Errorf("%+v, want it cancelled", j)
		}
	})
	if n := counterValue(t, worker.reg, "quader_jobs_completed_total", map[string]string{"kind": "it.cancelled", "outcome": jobs.OutcomeCancelled}); n != float64(runs) {
		t.Errorf("%v of %d runs count as cancelled", n, runs)
	}
	if n := len(started); n != 0 {
		t.Errorf("%d jobs run again", n)
	}
}
