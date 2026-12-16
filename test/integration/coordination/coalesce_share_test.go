//go:build integration

package coordination

import (
	"context"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
)

// heldEnqueue enqueues in a transaction of the replica that stays open until release is closed; done carries the enqueue's result
// once it returned (enqueued) and the transaction's end (done).
type heldEnqueue struct {
	enqueued  chan jobs.Result
	committed time.Time
	done      chan error
}

func (rep *replica) holdEnqueue(ctx context.Context, spec jobs.EnqueueSpec, release <-chan struct{}) *heldEnqueue {
	h := &heldEnqueue{enqueued: make(chan jobs.Result, 1), done: make(chan error, 1)}
	go func() {
		err := rep.db.InTx(ctx, func(tx meta.Tx) error {
			res, err := rep.queue.Enqueue(ctx, tx, spec)
			if err != nil {
				return err
			}
			h.enqueued <- res
			<-release
			return nil
		})
		h.committed = time.Now()
		h.done <- err
	}()
	return h
}

// TestR_ARCH_016_ACoalescedEnqueueSharesTheWaitingJob: an enqueue of a coalesce kind that finds the key's waiting job and neither moves
// nor merges it takes the job's row FOR KEY SHARE (Q-ARCH-1310). Two such enqueues do not wait for each other, which every upload into
// one Debian repository did for its index job; the claim still passes the job by until the enqueuer commits, so the run reads the
// enqueuer's change (Q-ARCH-384).
func TestR_ARCH_016_ACoalescedEnqueueSharesTheWaitingJob(t *testing.T) {
	e := newEnv(t)
	started := make(chan time.Time, 4)
	kinds := func(r *jobs.Registry, rep *replica) {
		r.RegisterKind("it.share", jobs.KindSpec{DedupMode: jobs.Coalesce, Handler: func(context.Context, *jobs.Run) error {
			started <- time.Now()
			return nil
		}})
	}
	web := e.newReplica("share-web", replicaOpts{role: "web", valkey: vkLive, kinds: kinds})
	e.newReplica("share-worker", replicaOpts{role: "worker", valkey: vkLive, kinds: kinds})
	ctx := context.Background()

	t.Run("enqueues that coalesce into the waiting job without moving it do not wait for each other", func(t *testing.T) {
		first, err := web.enqueueTx(ctx, jobs.EnqueueSpec{Kind: "it.share", DedupKey: "share:1", Delay: time.Hour})
		if err != nil || !first.Created {
			t.Fatalf("first: %+v, %v", first, err)
		}
		release := make(chan struct{})
		held := web.holdEnqueue(ctx, jobs.EnqueueSpec{Kind: "it.share", DedupKey: "share:1", Delay: time.Hour}, release)
		t.Cleanup(func() {
			select {
			case <-release:
			default:
				close(release)
			}
		})
		if r := <-held.enqueued; r.Created || r.Moved || r.Job.ID != first.Job.ID {
			t.Fatalf("the held enqueue: %+v", r)
		}
		start := time.Now()
		second, err := web.enqueueTx(ctx, jobs.EnqueueSpec{Kind: "it.share", DedupKey: "share:1", Delay: time.Hour})
		took := time.Since(start)
		close(release)
		if err := <-held.done; err != nil {
			t.Fatal(err)
		}
		if err != nil || second.Created || second.Moved || second.Job.ID != first.Job.ID {
			t.Fatalf("second: %+v, %v", second, err)
		}
		if took > 2*time.Second {
			t.Fatalf("the second enqueue took %s: it waited for the open one", took)
		}
	})

	t.Run("the claim passes the waiting job by while an enqueue that coalesced into it is open", func(t *testing.T) {
		first, err := web.enqueueTx(ctx, jobs.EnqueueSpec{Kind: "it.share", DedupKey: "share:2", Delay: time.Second})
		if err != nil || !first.Created {
			t.Fatalf("first: %+v, %v", first, err)
		}
		release := make(chan struct{})
		held := web.holdEnqueue(ctx, jobs.EnqueueSpec{Kind: "it.share", DedupKey: "share:2", Delay: time.Second}, release)
		if r := <-held.enqueued; r.Created || r.Moved || r.Job.ID != first.Job.ID {
			close(release)
			t.Fatalf("the held enqueue: %+v", r)
		}
		// The job is due after 1 s and the worker polls every second, so two polls at least find it due in the window. It must not run
		// before the enqueuer commits.
		select {
		case at := <-started:
			close(release)
			<-held.done
			t.Fatalf("the job ran at %s while the enqueue that coalesced into it was open", at.Format(time.RFC3339Nano))
		case <-time.After(3 * time.Second):
		}
		close(release)
		if err := <-held.done; err != nil {
			t.Fatal(err)
		}
		select {
		case at := <-started:
			if at.Before(held.committed) {
				t.Fatalf("the job ran at %s, before the enqueuer committed at %s", at, held.committed)
			}
		case <-time.After(15 * time.Second):
			t.Fatal("the job did not run after the enqueuer committed")
		}
		e.waitState(web, first.Job.ID, jobs.StateSucceeded, 10*time.Second)
	})
}
