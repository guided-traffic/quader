//go:build integration

package coordination

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
)

// itMove is the kind the test writes with jobs.EnqueueTx as well as through the replicas' registries: declared (Q-ARCH-1392).
var itMove = jobs.DeclareKind("it.move", jobs.KindSpec{DedupMode: jobs.Coalesce})

// TestR_ARCH_016_ACoalescedEnqueueAdjustsTheWaitingJob: the enqueue of a coalesce kind that finds a waiting job under its key moves it
// to an earlier run time and merges its arguments into it (Q-ARCH-384), so "without delay" never waits behind a delayed job and a
// request for a full rebuild upgrades the incremental one that waits; with KeepRetry a job that waits for its retry keeps its run time
// (formats/debian.md Q-DEB-163). A running job is never touched; the other modes are unchanged.
func TestR_ARCH_016_ACoalescedEnqueueAdjustsTheWaitingJob(t *testing.T) {
	e := newEnv(t)
	var ran atomic.Int64
	argsSeen := make(chan string, 8)
	kinds := func(r *jobs.Registry, rep *replica) {
		r.Register(itMove, func(ctx context.Context, run *jobs.Run) error {
			ran.Add(1)
			argsSeen <- string(run.Args)
			return nil
		})
		r.RegisterKind("it.long", jobs.KindSpec{DedupMode: jobs.Coalesce, Handler: func(ctx context.Context, run *jobs.Run) error {
			select {
			case <-time.After(3 * time.Second):
			case <-ctx.Done():
			}
			return nil
		}})
		r.RegisterKind("it.excl", jobs.KindSpec{DedupMode: jobs.Exclusive, Handler: func(context.Context, *jobs.Run) error { return nil }})
	}
	web := e.newReplica("coalesce-web", replicaOpts{role: "web", valkey: vkLive, kinds: kinds})
	e.newReplica("coalesce-worker", replicaOpts{role: "worker", valkey: vkLive, kinds: kinds})
	waitValkey(t, web)
	ctx := context.Background()

	upgrade := func(waiting json.RawMessage) (json.RawMessage, bool) {
		var a map[string]any
		_ = json.Unmarshal(waiting, &a)
		if a["full"] == true {
			return waiting, false
		}
		a["full"] = true
		out, _ := json.Marshal(a)
		return out, true
	}
	runIn := func(id string) float64 {
		return float64(e.scalar(`SELECT extract(epoch FROM run_at - now())::bigint FROM job WHERE id = $1::uuid`, id))
	}

	t.Run("an enqueue with an earlier run time moves the waiting job there", func(t *testing.T) {
		e := e.at(t)
		first, err := web.enqueueTx(ctx, jobs.EnqueueSpec{Kind: "it.move", DedupKey: "index:1", Delay: time.Hour, Args: map[string]any{"full": false}})
		if err != nil || !first.Created {
			t.Fatalf("first: %+v, %v", first, err)
		}
		if d := runIn(first.Job.ID); d < 3500 {
			t.Fatalf("the first job runs in %.0f s, want about an hour", d)
		}
		// A later request does not push it back.
		later, err := web.enqueueTx(ctx, jobs.EnqueueSpec{Kind: "it.move", DedupKey: "index:1", Delay: 2 * time.Hour})
		if err != nil || later.Created || later.Moved || later.Job.ID != first.Job.ID {
			t.Fatalf("later: %+v, %v", later, err)
		}
		if d := runIn(first.Job.ID); d < 3500 || d > 3601 {
			t.Fatalf("a later request changed the run time to %.0f s", d)
		}
		// An earlier one moves it: the same job, now due.
		start := time.Now()
		moved, err := web.enqueueTx(ctx, jobs.EnqueueSpec{Kind: "it.move", DedupKey: "index:1"})
		if err != nil || moved.Created || !moved.Moved || moved.Merged || moved.Job.ID != first.Job.ID {
			t.Fatalf("moved: %+v, %v", moved, err)
		}
		if got := e.scalar(`SELECT count(*) FROM job WHERE kind = 'it.move' AND dedup_key = 'index:1' AND state = 'queued'`); got > 1 {
			t.Fatalf("%d jobs wait under the key", got)
		}
		// The worker takes it at once, not after an hour, with the arguments it had.
		select {
		case args := <-argsSeen:
			if args != `{"full": false}` && args != `{"full":false}` {
				t.Errorf("the job ran with %s", args)
			}
		case <-time.After(15 * time.Second):
			t.Fatal("the moved job did not run")
		}
		if time.Since(start) > 15*time.Second {
			t.Errorf("the moved job waited %s", time.Since(start))
		}
		e.waitState(web, first.Job.ID, jobs.StateSucceeded, 10*time.Second)
	})

	t.Run("MergeArgs upgrades the waiting job, and only that", func(t *testing.T) {
		e := e.at(t)
		auto, err := web.enqueueTx(ctx, jobs.EnqueueSpec{Kind: "it.move", DedupKey: "index:2", Delay: time.Hour, Args: map[string]any{"full": false}})
		if err != nil || !auto.Created {
			t.Fatal(err)
		}
		up, err := web.enqueueTx(ctx, jobs.EnqueueSpec{Kind: "it.move", DedupKey: "index:2", Delay: time.Hour, Args: map[string]any{"full": true}, MergeArgs: upgrade})
		if err != nil || up.Created || !up.Merged || up.Moved || up.Job.ID != auto.Job.ID {
			t.Fatalf("upgrade: %+v, %v", up, err)
		}
		var args map[string]any
		if err := json.Unmarshal(e.job(web, auto.Job.ID).Args, &args); err != nil || args["full"] != true {
			t.Errorf("args %v, %v", args, err)
		}
		// Asking again changes nothing.
		again, err := web.enqueueTx(ctx, jobs.EnqueueSpec{Kind: "it.move", DedupKey: "index:2", Delay: time.Hour, MergeArgs: upgrade})
		if err != nil || again.Created || again.Merged || again.Moved || again.Job.ID != auto.Job.ID {
			t.Fatalf("again: %+v, %v", again, err)
		}
		// The upgrade and the move together.
		both, err := web.enqueueTx(ctx, jobs.EnqueueSpec{Kind: "it.move", DedupKey: "index:3", Delay: time.Hour, Args: map[string]any{"full": false}})
		if err != nil {
			t.Fatal(err)
		}
		bm, err := web.enqueueTx(ctx, jobs.EnqueueSpec{Kind: "it.move", DedupKey: "index:3", MergeArgs: upgrade})
		if err != nil || bm.Created || !bm.Merged || !bm.Moved || bm.Job.ID != both.Job.ID {
			t.Fatalf("both: %+v, %v", bm, err)
		}
		// A kind that is not coalesce refuses MergeArgs.
		if _, err := web.enqueueTx(ctx, jobs.EnqueueSpec{Kind: "it.excl", MergeArgs: upgrade}); err == nil {
			t.Error("an exclusive kind took MergeArgs")
		}
	})

	t.Run("a running job is not touched: the enqueue waits as the one job behind it", func(t *testing.T) {
		e := e.at(t)
		running, err := web.enqueueTx(ctx, jobs.EnqueueSpec{Kind: "it.long", DedupKey: "index:4", Args: map[string]any{"n": 1}})
		if err != nil || !running.Created {
			t.Fatal(err)
		}
		e.waitState(web, running.Job.ID, jobs.StateRunning, 10*time.Second)
		// A run asks whether another waits for its end (Queue.Waiting): its own job is not one.
		if waits, err := web.queue.Waiting(ctx, "index:4"); err != nil || waits {
			t.Errorf("before a second enqueue a job waits: %v, %v", waits, err)
		}
		behind, err := web.enqueueTx(ctx, jobs.EnqueueSpec{Kind: "it.long", DedupKey: "index:4", Args: map[string]any{"n": 2}, MergeArgs: upgrade})
		if err != nil || !behind.Created || behind.Job.ID == running.Job.ID || behind.Merged || behind.Moved {
			t.Fatalf("behind: %+v, %v", behind, err)
		}
		if waits, err := web.queue.Waiting(ctx, "index:4"); err != nil || !waits {
			t.Errorf("behind the running job none waits: %v, %v", waits, err)
		}
		if got := e.job(web, running.Job.ID).Args; string(got) == "" || e.scalar(`SELECT count(*) FROM job WHERE dedup_key = 'index:4' AND state IN ('queued','running')`) != 2 {
			t.Errorf("running args %s", got)
		}
		// A third meets the waiting one and is merged into it, not queued.
		third, err := web.enqueueTx(ctx, jobs.EnqueueSpec{Kind: "it.long", DedupKey: "index:4", MergeArgs: func(w json.RawMessage) (json.RawMessage, bool) {
			return json.RawMessage(`{"n":3}`), true
		}})
		if err != nil || third.Created || !third.Merged || third.Job.ID != behind.Job.ID {
			t.Fatalf("third: %+v, %v", third, err)
		}
		if got := string(e.job(web, behind.Job.ID).Args); got != `{"n": 3}` && got != `{"n":3}` {
			t.Errorf("waiting args %s", got)
		}
		e.waitState(web, behind.Job.ID, jobs.StateSucceeded, 30*time.Second)
	})

	t.Run("KeepRetry leaves a job that waits for its retry or for the object store where it is, and moves one that waits for its first attempt", func(t *testing.T) {
		// In one transaction that is rolled back, so no worker sees the jobs; the statements alone, milliseconds.
		errRollback := errors.New("rolled back")
		err := web.db.InTx(ctx, func(tx meta.Tx) error {
			ptx, _ := postgres.Unwrap(tx)
			for _, j := range []struct {
				key     string
				attempt int
				error   any
			}{{"keep:retry", 1, nil}, {"keep:store", 0, `{"code":"waiting_for_store"}`}, {"keep:first", 0, nil}, {"keep:plain", 1, nil}} {
				if _, err := ptx.Exec(ctx, `INSERT INTO job (id, kind, state, attempt, run_at, dedup_key, dedup_mode, error)
					VALUES (gen_random_uuid(), 'it.move', 'queued', $1, now() + interval '1 hour', $2, 'coalesce', $3::text::jsonb)`, j.attempt, j.key, j.error); err != nil {
					return err
				}
			}
			runAt := func(key string) time.Time {
				var at time.Time
				if err := ptx.QueryRow(ctx, `SELECT run_at FROM job WHERE dedup_key = $1 AND state = 'queued'`, key).Scan(&at); err != nil {
					t.Fatal(err)
				}
				return at
			}
			for _, key := range []string{"keep:retry", "keep:store"} {
				before := runAt(key)
				res, err := jobs.EnqueueTx(ctx, tx, itMove, jobs.EnqueueSpec{DedupKey: key, KeepRetry: true})
				if err != nil || res.Created || res.Moved || !runAt(key).Equal(before) {
					t.Errorf("%s under KeepRetry: %+v, %v, run time %v; want the job found and its run time %v", key, res, err, runAt(key), before)
				}
			}
			res, err := jobs.EnqueueTx(ctx, tx, itMove, jobs.EnqueueSpec{DedupKey: "keep:first", KeepRetry: true})
			if err != nil || res.Created || !res.Moved {
				t.Errorf("a first attempt under KeepRetry: %+v, %v; want it moved to now", res, err)
			}
			res, err = jobs.EnqueueTx(ctx, tx, itMove, jobs.EnqueueSpec{DedupKey: "keep:plain"})
			if err != nil || res.Created || !res.Moved {
				t.Errorf("a retry without KeepRetry: %+v, %v; want it moved to now", res, err)
			}
			return errRollback
		})
		if !errors.Is(err, errRollback) {
			t.Fatal(err)
		}
		// A kind that is not coalesce refuses KeepRetry.
		if _, err := web.enqueueTx(ctx, jobs.EnqueueSpec{Kind: "it.excl", KeepRetry: true}); err == nil {
			t.Error("an exclusive kind took KeepRetry")
		}
	})

	t.Run("DueTx: a job of the key runs, or waits to run within the time asked for", func(t *testing.T) {
		// In one transaction that is rolled back, so no worker sees the jobs; the statements alone, milliseconds.
		errRollback := errors.New("rolled back")
		err := web.db.InTx(ctx, func(tx meta.Tx) error {
			ptx, _ := postgres.Unwrap(tx)
			due := func(key string, within time.Duration, want bool, when string) {
				t.Helper()
				if got, err := jobs.DueTx(ctx, tx, key, within); err != nil || got != want {
					t.Errorf("%s: due within %s = %t, %v; want %t", when, within, got, err, want)
				}
			}
			due("due:none", time.Hour, false, "a key without a job")
			for _, state := range []string{"queued", "running", "cancelling", "succeeded", "failed", "cancelled"} {
				if _, err := ptx.Exec(ctx, `INSERT INTO job (id, kind, state, run_at, dedup_key, dedup_mode)
					VALUES (gen_random_uuid(), 'it.move', $1::job_state, now() + interval '1 hour', 'due:' || $1, 'coalesce')`, state); err != nil {
					return err
				}
			}
			for _, state := range []string{"running", "cancelling"} {
				due("due:"+state, 0, true, "a "+state+" job")
			}
			for _, state := range []string{"succeeded", "failed", "cancelled"} {
				due("due:"+state, 2*time.Hour, false, "a "+state+" job")
			}
			due("due:queued", 30*time.Second, false, "a job that waits for an hour")
			due("due:queued", 2*time.Hour, true, "a job that waits for an hour")
			// An enqueue that asks for the work sooner moves the one waiting job of the key, which is due from then on.
			if _, err := jobs.EnqueueTx(ctx, tx, itMove, jobs.EnqueueSpec{DedupKey: "due:queued", Delay: 2 * time.Second}); err != nil {
				return err
			}
			due("due:queued", 0, false, "the job moved to 2 s from now")
			due("due:queued", 30*time.Second, true, "the job moved to 2 s from now")
			return errRollback
		})
		if !errors.Is(err, errRollback) {
			t.Fatal(err)
		}
	})

	t.Run("the exclusive mode is unchanged: an earlier request returns the existing job as it is", func(t *testing.T) {
		a, err := web.enqueueTx(ctx, jobs.EnqueueSpec{Kind: "it.excl", DedupKey: "x:1", Delay: time.Hour})
		if err != nil || !a.Created {
			t.Fatal(err)
		}
		b, err := web.enqueueTx(ctx, jobs.EnqueueSpec{Kind: "it.excl", DedupKey: "x:1"})
		if err != nil || b.Created || b.Moved || b.Merged || b.Job.ID != a.Job.ID {
			t.Fatalf("b: %+v, %v", b, err)
		}
		if d := runIn(a.Job.ID); d < 3500 {
			t.Errorf("the exclusive job was moved to %.0f s", d)
		}
	})
}
