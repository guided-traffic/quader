//go:build integration

package coordination

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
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
	return rep.holdEnqueueAs(ctx, spec, release, "", "")
}

// gatedEnqueue is the text of EnqueueCoalesced as the product sends it, and the same with one condition more: it waits for the advisory lock
// of the key gate before it takes the waiting job's row.
func gatedEnqueue(t *testing.T, gate int) (sent, gated string) {
	t.Helper()
	const before = "AND NOT EXISTS (SELECT 1 FROM ins)"
	sent = generatedQuery(t, "jobs.sql.go", "enqueueCoalesced")
	gated = strings.Replace(sent, before, before+" AND pg_advisory_xact_lock_shared("+strconv.Itoa(gate)+")::text IS NOT NULL", 1)
	if gated == sent {
		t.Fatalf("EnqueueCoalesced has no %q: put the gate where it takes the waiting job's row", before)
	}
	return sent, gated
}

// holdEnqueueAs is holdEnqueue with the statement run in place of sent, when that is not "": the connection prepares run under the text the
// product sends, and pgx takes a prepared statement of that name first.
func (rep *replica) holdEnqueueAs(ctx context.Context, spec jobs.EnqueueSpec, release <-chan struct{}, sent, run string) *heldEnqueue {
	h := &heldEnqueue{enqueued: make(chan jobs.Result, 1), done: make(chan error, 1)}
	go func() {
		err := rep.db.InTx(ctx, func(tx meta.Tx) error {
			ptx, _ := postgres.Unwrap(tx)
			if sent != "" {
				if _, err := ptx.Conn().Prepare(ctx, sent, run); err != nil {
					return err
				}
				defer func() { _ = ptx.Conn().Deallocate(ctx, sent) }()
			}
			res, err := rep.queue.Enqueue(ctx, tx, spec)
			if err != nil {
				return err
			}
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

// generatedQuery is the text of a constant of the generated queries, as the product sends it.
func generatedQuery(t *testing.T, file, name string) string {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), filepath.Join("../../../internal/meta/postgres/q", file), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range f.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != token.CONST {
			continue
		}
		for _, sp := range g.Specs {
			v := sp.(*ast.ValueSpec)
			if v.Names[0].Name != name {
				continue
			}
			text, err := strconv.Unquote(v.Values[0].(*ast.BasicLit).Value)
			if err != nil {
				t.Fatal(err)
			}
			return text
		}
	}
	t.Fatalf("%s holds no constant %s", file, name)
	return ""
}

// TestR_ARCH_016_ACoalescedEnqueueSharesTheWaitingJob: an enqueue of a coalesce kind that finds the key's waiting job and neither moves
// nor merges it takes the job's row FOR KEY SHARE (Q-ARCH-1310). Two such enqueues do not wait for each other, which every upload into
// one Debian repository did for its index job. The claim takes the job while enqueues share it, and the run waits for those before its
// handler starts, so it reads the enqueuer's change (Q-ARCH-384, Q-ARCH-1313). An enqueue that meets a job whose run has begun already
// queues the next one.
//
// Integration, in process against the stack; a few job rows, about 12 s.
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

	// The job's run began while the enqueue's statement ran, which waits at a lock of the test: that run read before the enqueue commits, so
	// another one has to follow (Q-ARCH-131440).
	runOf := func(t *testing.T, id string) run {
		t.Helper()
		for deadline := time.After(15 * time.Second); ; {
			select {
			case r := <-started:
				if r.id == id { // else a job the stream above left behind
					return r
				}
			case <-deadline:
				t.Fatalf("the job %s did not run", id)
			}
		}
	}
	for _, tc := range []struct {
		name  string
		delay time.Duration // the enqueue's; the waiting job is due in an hour
	}{
		{"an enqueue that shares a job whose run has begun leaves a job of its own", 2 * time.Hour},
		{"so does one that would move the job to an earlier time", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := e.at(t)
			key := "share:claimed:" + tc.delay.String()
			first, err := web.enqueueTx(ctx, jobs.EnqueueSpec{Kind: "it.share", DedupKey: key, Delay: time.Hour})
			if err != nil || !first.Created {
				t.Fatalf("first: %+v, %v", first, err)
			}
			const gate = 5248
			e.exec(`SELECT pg_advisory_lock($1)`, gate)
			release := make(chan struct{})
			sent, gated := gatedEnqueue(t, gate)
			held := web.holdEnqueueAs(ctx, jobs.EnqueueSpec{Kind: "it.share", DedupKey: key, Delay: tc.delay}, release, sent, gated)
			t.Cleanup(func() {
				_, _ = e.admin.Exec(context.Background(), `SELECT pg_advisory_unlock_all()`)
				select {
				case <-release:
				default:
					close(release)
				}
			})
			waitFor(t, "the enqueue waiting between its insert and the row's lock", 10*time.Second, func() bool {
				return e.scalar(`SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND NOT granted
					AND database = (SELECT oid FROM pg_database WHERE datname = current_database())`) == 1
			})
			e.exec(`UPDATE job SET run_at = now() WHERE id = $1`, first.Job.ID)
			runOf(t, first.Job.ID)
			e.exec(`SELECT pg_advisory_unlock($1)`, gate)
			var res jobs.Result
			select {
			case res = <-held.enqueued:
			case err := <-held.done:
				t.Fatalf("the enqueue: %v", err)
			}
			close(release)
			if err := <-held.done; err != nil {
				t.Fatal(err)
			}
			if !res.Created || res.Job.ID == first.Job.ID {
				t.Fatalf("the enqueue shares job %s, whose run began before the enqueue committed, and %d other jobs of the key exist: no run reads its change",
					res.Job.ID, e.scalar(`SELECT count(*) FROM job WHERE dedup_key = $1 AND id <> $2`, key, first.Job.ID))
			}
			e.exec(`UPDATE job SET run_at = now() WHERE id = $1`, res.Job.ID)
			if r := runOf(t, res.Job.ID); r.at.Before(held.committing) {
				t.Fatalf("the next job ran at %s, before the enqueuer began its commit at %s", r.at, held.committing)
			}
		})
	}
}

// TestR_ARCH_016_TheRunOfAnExclusiveJobWaitsForTheEnqueuesThatSharedIt: an enqueue of a coalesce kind shares the waiting job of its
// key whatever that job's mode (Q-ARCH-1310), so it shares an exclusive one too. The run of that job waits for the enqueue before its
// handler starts, as a coalesce one does, so the handler reads the commit it was enqueued for (Q-ARCH-1361). Only a run of the coalesce
// mode waited before, and the scheduler wrote every task's job exclusive: an upload whose commit shared the waiting signature-verify of
// the replica's first scheduler tick was read by a run that started before the commit, and its signature stayed pending until the
// task's next slot (rpmlocal's TestR_RPM_030, Test and Release 50286953007). The worker claims nothing until the test makes it ready,
// so the enqueue meets the waiting job; the run's wait is seen as a statement that waits for the enqueue's backend.
//
// Integration, in process against the stack; one job row, about 1.5 s.
func TestR_ARCH_016_TheRunOfAnExclusiveJobWaitsForTheEnqueuesThatSharedIt(t *testing.T) {
	e := newEnv(t)
	const exclusive, coalesce, key = "it.share-exclusive", "it.share-coalesce", "share-mode:1"
	started := make(chan time.Time, 4)
	kinds := func(r *jobs.Registry, rep *replica) {
		r.RegisterKind(exclusive, jobs.KindSpec{DedupMode: jobs.Exclusive, Handler: func(context.Context, *jobs.Run) error {
			select {
			case started <- time.Now():
			default:
			}
			return nil
		}})
		r.RegisterKind(coalesce, jobs.KindSpec{DedupMode: jobs.Coalesce, Handler: func(context.Context, *jobs.Run) error { return nil }})
	}
	var ready atomic.Bool
	web := e.newReplica("mode-web", replicaOpts{role: "web", kinds: kinds})
	e.newReplica("mode-worker", replicaOpts{role: "worker", kinds: kinds, ready: ready.Load})
	ctx := context.Background()

	waiting, err := web.enqueueTx(ctx, jobs.EnqueueSpec{Kind: exclusive, DedupKey: key})
	if err != nil || !waiting.Created || waiting.Job.DedupMode != jobs.Exclusive {
		t.Fatalf("the exclusive job: %+v, %v", waiting, err)
	}
	release := make(chan struct{})
	held := web.holdEnqueue(ctx, jobs.EnqueueSpec{Kind: coalesce, DedupKey: key}, release)
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	if r := <-held.enqueued; r.Created || r.Job.ID != waiting.Job.ID {
		t.Fatalf("the enqueue did not share the exclusive job %s: %+v", waiting.Job.ID, r)
	}

	ready.Store(true)
	deadline := time.Now().Add(15 * time.Second)
	for blocked := int64(0); blocked == 0; {
		select {
		case at := <-started:
			t.Fatalf("the exclusive job ran at %s while the enqueue that shared it was open", at.Format(time.RFC3339Nano))
		default:
		}
		if time.Now().After(deadline) {
			t.Fatalf("the exclusive job did not start in 15 s after the worker became ready: %s", e.job(web, waiting.Job.ID).State)
		}
		time.Sleep(20 * time.Millisecond)
		blocked = e.scalar(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'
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
	e.waitState(web, waiting.Job.ID, jobs.StateSucceeded, 10*time.Second)
}
