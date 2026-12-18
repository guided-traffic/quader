//go:build integration

package coordination

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
)

// heldEnqueue enqueues in a transaction of the replica that stays open until release is closed; done carries the enqueue's result
// once it returned (enqueued) and the transaction's end (done). committing is the moment the transaction's function returned and
// its commit began: a run may start once the commit is visible, which is before InTx returns to the enqueuer (Test and Release
// 49849598060 saw a run start 0.27 ms before that return), so a run that started after committing started after the enqueue
// stopped being open.
type heldEnqueue struct {
	enqueued   chan jobs.Result
	committing time.Time
	done       chan error
	// pid is the backend of the enqueue's transaction, set before enqueued carries the result: what a statement that waits for the
	// enqueue names among its blockers (pg_blocking_pids).
	pid int64
}

func (rep *replica) holdEnqueue(ctx context.Context, spec jobs.EnqueueSpec, release <-chan struct{}) *heldEnqueue {
	h := &heldEnqueue{enqueued: make(chan jobs.Result, 1), done: make(chan error, 1)}
	go func() {
		err := rep.db.InTx(ctx, func(tx meta.Tx) error {
			res, err := rep.queue.Enqueue(ctx, tx, spec)
			if err != nil {
				return err
			}
			ptx, _ := postgres.Unwrap(tx)
			if err := ptx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&h.pid); err != nil {
				return err
			}
			h.enqueued <- res
			<-release
			h.committing = time.Now()
			return nil
		})
		h.done <- err
	}()
	return h
}

// TestR_ARCH_016_ACoalescedEnqueueSharesTheWaitingJob: an enqueue of a coalesce kind that finds the key's waiting job and neither moves
// nor merges it takes the job's row FOR KEY SHARE (Q-ARCH-1310). Two such enqueues do not wait for each other, which every upload into
// one Debian repository did for its index job. The claim takes the job while enqueues share it, and the run waits for those before its
// handler starts, so it reads the enqueuer's change (Q-ARCH-384, Q-ARCH-1313).
//
// Integration, in process against the stack; a few job rows, about 10 s.
func TestR_ARCH_016_ACoalescedEnqueueSharesTheWaitingJob(t *testing.T) {
	e := newEnv(t)
	type run struct {
		id string
		at time.Time
	}
	started := make(chan run, 32)
	kinds := func(r *jobs.Registry, rep *replica) {
		r.RegisterKind("it.share", jobs.KindSpec{DedupMode: jobs.Coalesce, Handler: func(_ context.Context, rn *jobs.Run) error {
			select {
			case started <- run{rn.ID, time.Now()}:
			default:
			}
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

	t.Run("the run of the waiting job does not start while an enqueue that coalesced into it is open", func(t *testing.T) {
		e := e.at(t)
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
		// The job is due after 1 s and the worker polls every second, so two polls at least find it due in the window. The claim may take
		// it; its handler must not start before the enqueuer commits.
		select {
		case r := <-started:
			close(release)
			<-held.done
			t.Fatalf("the job ran at %s while the enqueue that coalesced into it was open", r.at.Format(time.RFC3339Nano))
		case <-time.After(3 * time.Second):
		}
		close(release)
		if err := <-held.done; err != nil {
			t.Fatal(err)
		}
		select {
		case r := <-started:
			if r.at.Before(held.committing) {
				t.Fatalf("the job ran at %s, before the enqueuer began its commit at %s", r.at, held.committing)
			}
		case <-time.After(15 * time.Second):
			t.Fatal("the job did not run after the enqueuer committed")
		}
		e.waitState(web, first.Job.ID, jobs.StateSucceeded, 10*time.Second)
	})

	t.Run("the waiting job runs while enqueues keep sharing it, after those that shared it before the claim committed", func(t *testing.T) {
		e := e.at(t)
		spec := jobs.EnqueueSpec{Kind: "it.share", DedupKey: "share:3", Delay: time.Second}
		first, err := web.enqueueTx(ctx, spec)
		if err != nil || !first.Created {
			t.Fatalf("first: %+v, %v", first, err)
		}
		// An enqueue every 200 ms, each open for 600 ms: from the first one on, the job's row is never without a holder of FOR KEY SHARE
		// until the stream stops. A claim that passes a shared job by never takes it.
		type enqueue struct {
			res  jobs.Result
			held *heldEnqueue
		}
		var (
			mu    sync.Mutex
			seen  []enqueue
			stop  = make(chan struct{})
			ended = make(chan struct{})
		)
		go func() {
			defer close(ended)
			tick := time.NewTicker(200 * time.Millisecond)
			defer tick.Stop()
			var wg sync.WaitGroup
			defer wg.Wait()
			for {
				select {
				case <-stop:
					return
				case <-tick.C:
				}
				release := make(chan struct{})
				h := web.holdEnqueue(ctx, spec, release)
				wg.Add(1)
				go func() {
					defer wg.Done()
					time.AfterFunc(600*time.Millisecond, func() { close(release) })
					select {
					case r := <-h.enqueued:
						if err := <-h.done; err != nil {
							t.Errorf("an enqueue of the stream: %v", err)
						}
						mu.Lock()
						seen = append(seen, enqueue{r, h})
						mu.Unlock()
					case err := <-h.done:
						t.Errorf("an enqueue of the stream: %v", err)
					}
				}()
			}
		}()
		var ran run
		select {
		case ran = <-started:
		case <-time.After(8 * time.Second):
		}
		close(stop)
		<-ended
		if ran.id == "" {
			t.Fatal("the waiting job did not run in 8 s while enqueues kept sharing its row")
		}
		if ran.id != first.Job.ID {
			t.Fatalf("job %s ran first, want the waiting job %s", ran.id, first.Job.ID)
		}
		var shared, after int
		for _, x := range seen {
			if x.res.Job.ID != first.Job.ID {
				after++
				continue
			}
			shared++
			if x.held.committing.After(ran.at) {
				t.Errorf("the run started at %s, before an enqueue that shared the job began its commit at %s", ran.at, x.held.committing)
			}
		}
		if shared == 0 {
			t.Fatal("no enqueue of the stream shared the waiting job")
		}
		t.Logf("%d enqueues shared the job, %d came after its claim and queued the next one", shared, after)
		e.waitState(web, first.Job.ID, jobs.StateSucceeded, 10*time.Second)
	})
}

// TestR_ARCH_016_TheRunOfAScheduledJobWaitsForTheEnqueuesThatSharedIt: the scheduler writes a task's job in the exclusive mode, also
// of a coalesce kind (signature-verify, signing, malware-scan), and an enqueue of the kind's coalesce mode in a commit shares that
// waiting job as it shares any waiting job of its key (Q-ARCH-1310). Its run waits for that enqueue before the handler starts, whatever
// mode its row has, so the handler reads the commit it was enqueued for (Q-ARCH-1361). Only a run of the coalesce mode waited before:
// an upload whose commit shared the waiting signature-verify of the replica's first scheduler tick was read by a run that started
// before the commit, and its signature stayed pending until the task's next slot (rpmlocal's TestR_RPM_030, Test and Release
// 50286953007). The worker claims nothing until the test makes it ready, as a replica between its first scheduler tick and its
// readiness, so the enqueue meets the scheduler's job; the run's wait is seen as a statement that waits for the enqueue's backend.
//
// Integration, in process against the stack; one job row, about 2 s.
func TestR_ARCH_016_TheRunOfAScheduledJobWaitsForTheEnqueuesThatSharedIt(t *testing.T) {
	e := newEnv(t)
	const kind = "it.share-task"
	started := make(chan time.Time, 4)
	kinds := func(r *jobs.Registry, rep *replica) {
		r.RegisterKind(kind, jobs.KindSpec{DedupMode: jobs.Coalesce, Handler: func(context.Context, *jobs.Run) error {
			select {
			case started <- time.Now():
			default:
			}
			return nil
		}})
		r.RegisterTask(kind, jobs.TaskSpec{Schedule: "* * * * *"})
	}
	var ready atomic.Bool
	web := e.newReplica("task-web", replicaOpts{role: "web", kinds: kinds})
	e.newReplica("task-worker", replicaOpts{role: "worker", kinds: kinds, ready: ready.Load})
	ctx := context.Background()

	waitFor(t, "the scheduler's job of the task", 15*time.Second, func() bool {
		return e.scalar(`SELECT count(*) FROM job WHERE task = $1 AND state = 'queued' AND dedup_mode = 'exclusive'`, kind) == 1
	})
	var scheduled string
	if err := e.admin.QueryRow(ctx, `SELECT id::text FROM job WHERE task = $1`, kind).Scan(&scheduled); err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	held := web.holdEnqueue(ctx, jobs.EnqueueSpec{Kind: kind}, release)
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	if r := <-held.enqueued; r.Created || r.Job.ID != scheduled {
		t.Fatalf("the enqueue did not share the scheduler's job %s: %+v", scheduled, r)
	}

	ready.Store(true)
	deadline := time.Now().Add(15 * time.Second)
	for waiting := int64(0); waiting == 0; {
		select {
		case at := <-started:
			t.Fatalf("the scheduler's job ran at %s while the enqueue that shared it was open", at.Format(time.RFC3339Nano))
		default:
		}
		if time.Now().After(deadline) {
			t.Fatalf("the scheduler's job did not start in 15 s after the worker became ready: %s", e.job(web, scheduled).State)
		}
		time.Sleep(20 * time.Millisecond)
		waiting = e.scalar(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'
			AND $1::int = ANY(pg_blocking_pids(pid)) AND query LIKE '%AwaitJobEnqueuers%'`, held.pid)
	}
	close(release)
	if err := <-held.done; err != nil {
		t.Fatal(err)
	}
	select {
	case at := <-started:
		if at.Before(held.committing) {
			t.Fatalf("the job ran at %s, before the enqueuer began its commit at %s", at, held.committing)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("the job did not run after the enqueuer committed")
	}
	e.waitState(web, scheduled, jobs.StateSucceeded, 10*time.Second)
}
