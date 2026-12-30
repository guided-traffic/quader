//go:build integration

package coordination

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
)

// turnGates are advisory locks a statement of an enqueue waits at, one after the other: its n-th wait is at the n-th lock, which the test
// holds until it has changed the key's jobs.
type turnGates struct {
	e *env
	n int
}

const gateBase, gateCount = 52480, 12

func newTurnGates(e *env) *turnGates {
	e.t.Helper()
	e.exec(`CREATE SEQUENCE IF NOT EXISTS public.it_turn`)
	e.exec(`ALTER SEQUENCE public.it_turn RESTART`)
	e.exec(`GRANT USAGE ON SEQUENCE public.it_turn TO PUBLIC`)
	e.exec(`SELECT pg_advisory_lock($1::bigint + g) FROM generate_series(1, $2::int) g`, gateBase, gateCount)
	e.t.Cleanup(func() { _, _ = e.admin.Exec(context.Background(), `SELECT pg_advisory_unlock_all()`) })
	return &turnGates{e: e}
}

// wait is the SQL expression that waits at the next lock; it is never NULL.
func (*turnGates) wait() string {
	return fmt.Sprintf("pg_advisory_xact_lock_shared(%d + nextval('public.it_turn'))::text", gateBase)
}

// after is the statement sent with a wait after it has run and before its rows return, when it returned none: the next statement of the
// enqueue sees what the test did meanwhile.
func (g *turnGates) after(sent string) string {
	return "WITH sent AS MATERIALIZED (\n" + sent + "\n) SELECT sent.* FROM sent UNION ALL SELECT job.* FROM job WHERE " +
		"CASE WHEN EXISTS (SELECT 1 FROM sent) THEN false ELSE (SELECT " + g.wait() + ") IS NULL END"
}

// drive runs step at every wait of the enqueue until the enqueue answered.
func (g *turnGates) drive(done <-chan struct{}, step func(turn int)) {
	g.e.t.Helper()
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(2 * time.Millisecond) {
		select {
		case <-done:
			return
		default:
		}
		if g.e.scalar(`SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND NOT granted AND objid = $1
			AND database = (SELECT oid FROM pg_database WHERE datname = current_database())`, gateBase+g.n+1) == 0 {
			continue
		}
		g.n++
		if g.n == gateCount {
			g.e.t.Fatalf("the enqueue went round %d times", g.n)
		}
		step(g.n)
		g.e.exec(`SELECT pg_advisory_unlock($1)`, gateBase+g.n)
	}
	g.e.t.Fatal("the enqueue did not end")
}

// TestR_ARCH_016_AnEnqueueEndsHoweverOftenTheKeysJobChanges: the jobs of a key are claimed and end between the statements of an enqueue, at
// every one of them, as many short runs beside many writers do. The enqueue never fails for that (Q-ARCH-131440): a coalesced one leaves a
// job that runs after its commit, an exclusive one names the job it met. One that merges arguments holds the waiting job from the claim
// until it commits.
//
// Integration, in process against the stack; about ten job rows, about 2.5 s.
func TestR_ARCH_016_AnEnqueueEndsHoweverOftenTheKeysJobChanges(t *testing.T) {
	e := newEnv(t)
	const coalesce, exclusive = "it.turn", "it.turn-exclusive"
	type run struct {
		id, args string
		at       time.Time
	}
	started := make(chan run, 32)
	kinds := func(r *jobs.Registry, _ *replica) {
		h := func(_ context.Context, rn *jobs.Run) error {
			started <- run{rn.ID, string(rn.Args), time.Now()}
			return nil
		}
		r.RegisterKind(coalesce, jobs.KindSpec{DedupMode: jobs.Coalesce, Handler: h})
		r.RegisterKind(exclusive, jobs.KindSpec{DedupMode: jobs.Exclusive, Handler: h})
	}
	web := e.newReplica("turn-web", replicaOpts{role: "web", kinds: kinds})
	e.newReplica("turn-worker", replicaOpts{role: "worker", kinds: kinds})
	ctx := context.Background()

	// next queues a job of the key, due in an hour, so that only the test claims it.
	next := func(e *env, kind, mode, key string) {
		e.t.Helper()
		e.exec(`INSERT INTO job (id, kind, dedup_key, dedup_mode, run_at) VALUES (gen_random_uuid(), $1, $2, $3, now() + interval '1 hour')`, kind, key, mode)
	}
	// ended ends the key's running job, and claimed starts the waiting one after it: what short runs do to the key's jobs.
	ended := func(e *env, key string) {
		e.t.Helper()
		e.exec(`UPDATE job SET state = 'succeeded', finished_at = now(), locked_until = NULL WHERE dedup_key = $1 AND state = 'running'`, key)
	}
	claimed := func(e *env, key string) {
		e.t.Helper()
		ended(e, key)
		e.exec(`UPDATE job SET state = 'running', attempt = 1, locked_until = now() + interval '1 hour' WHERE dedup_key = $1 AND state = 'queued'`, key)
	}
	// claimable counts the job when the claim's lock would take it.
	claimable := func(e *env, id string) int64 {
		return e.scalar(`WITH j AS (SELECT id FROM job WHERE id = $1 AND state = 'queued' FOR NO KEY UPDATE SKIP LOCKED) SELECT count(*) FROM j`, id)
	}
	// enqueue runs spec in a transaction that stays open until commit is called, with the statements of replaced in place of the product's.
	enqueue := func(t *testing.T, spec jobs.EnqueueSpec, replaced map[string]string) (done chan struct{}, answer func() jobs.Result, commit func() time.Time) {
		var res jobs.Result
		var enqErr error
		done = make(chan struct{})
		release, closed := make(chan struct{}), make(chan error, 1)
		go func() {
			closed <- web.db.InTx(ctx, func(tx meta.Tx) error {
				ptx, _ := postgres.Unwrap(tx)
				for sent, run := range replaced {
					if _, err := ptx.Conn().Prepare(ctx, sent, run); err != nil {
						enqErr = err
						close(done)
						return err
					}
					defer func() { _ = ptx.Conn().Deallocate(ctx, sent) }()
				}
				res, enqErr = web.queue.Enqueue(ctx, tx, spec)
				close(done)
				if enqErr != nil {
					return enqErr
				}
				<-release
				return nil
			})
		}()
		answer = func() jobs.Result {
			t.Helper()
			<-done
			if enqErr != nil {
				t.Fatalf("the enqueue: %v", enqErr)
			}
			return res
		}
		commit = func() time.Time {
			t.Helper()
			at := time.Now()
			close(release)
			if err := <-closed; err != nil {
				t.Fatal(err)
			}
			return at
		}
		return done, answer, commit
	}
	// runsAfter lets the worker take the job and checks that it starts after the enqueue's commit began.
	runsAfter := func(t *testing.T, e *env, key, id string, commit time.Time) run {
		t.Helper()
		ended(e, key)
		e.exec(`UPDATE job SET run_at = now() WHERE id = $1`, id)
		for deadline := time.After(15 * time.Second); ; {
			select {
			case r := <-started:
				if r.id == id {
					if r.at.Before(commit) {
						t.Fatalf("the job ran at %s, before the enqueue began its commit at %s", r.at, commit)
					}
					return r
				}
			case <-deadline:
				t.Fatalf("no run of the job %s followed the enqueue", id)
			}
		}
	}

	t.Run("a coalesced enqueue whose waiting job is claimed at every turn", func(t *testing.T) {
		e := e.at(t)
		const key = "turn:coalesced"
		next(e, coalesce, "coalesce", key)
		gates := newTurnGates(e)
		const lock = "AND NOT EXISTS (SELECT 1 FROM ins)"
		sent := generatedQuery(t, "jobs.sql.go", "enqueueCoalesced")
		gated := strings.Replace(sent, lock, lock+" AND "+gates.wait()+" IS NOT NULL", 1)
		if gated == sent {
			t.Fatalf("EnqueueCoalesced has no %q: put the gate where it takes the waiting job's row", lock)
		}
		done, answer, commit := enqueue(t, jobs.EnqueueSpec{Kind: coalesce, DedupKey: key, Delay: 2 * time.Hour}, map[string]string{sent: gated})
		gates.drive(done, func(int) { claimed(e, key); next(e, coalesce, "coalesce", key) })
		res := answer()
		if gates.n == 0 {
			t.Fatal("the enqueue met no job that was claimed meanwhile")
		}
		if !res.Created && claimable(e, res.Job.ID) != 0 {
			t.Error("the job the enqueue met last can be claimed before the enqueue commits")
		}
		runsAfter(t, e, key, res.Job.ID, commit())
	})

	t.Run("an exclusive enqueue whose job ends at every turn", func(t *testing.T) {
		e := e.at(t)
		const key = "turn:exclusive"
		next(e, exclusive, "exclusive", key)
		claimed(e, key)
		gates := newTurnGates(e)
		insert, find := generatedQuery(t, "jobs.sql.go", "insertJob"), generatedQuery(t, "jobs.sql.go", "findActiveJobByKey")
		done, answer, commit := enqueue(t, jobs.EnqueueSpec{Kind: exclusive, DedupKey: key, Delay: time.Hour},
			map[string]string{insert: gates.after(insert), find: gates.after(find)})
		gates.drive(done, func(turn int) {
			if turn%2 == 1 { // after the insert the job refused
				ended(e, key)
				return
			}
			next(e, exclusive, "exclusive", key)
			claimed(e, key)
		})
		if res := answer(); res.Created || res.Job.DedupKey != key {
			t.Fatalf("the enqueue names %+v, want a job of the key it met", res)
		}
		commit()
	})

	t.Run("an enqueue that merges arguments", func(t *testing.T) {
		e := e.at(t)
		const key = "turn:merged"
		next(e, coalesce, "coalesce", key)
		spec := jobs.EnqueueSpec{
			Kind: coalesce, DedupKey: key, Delay: 2 * time.Hour, Args: map[string]bool{"full": true},
			MergeArgs: func(json.RawMessage) (json.RawMessage, bool) { return json.RawMessage(`{"full": true}`), true },
		}
		if _, err := web.queue.EnqueueNow(ctx, spec); err == nil {
			t.Error("EnqueueNow took MergeArgs: a claim between its statements would lose them")
		}
		_, answer, commit := enqueue(t, spec, nil)
		res := answer()
		if res.Created || !res.Merged {
			t.Fatalf("the enqueue did not merge into the waiting job: %+v", res)
		}
		if n := claimable(e, res.Job.ID); n != 0 {
			t.Error("the waiting job can be claimed before the enqueue that merged into it commits")
		}
		if r := runsAfter(t, e, key, res.Job.ID, commit()); !strings.Contains(r.args, "full") {
			t.Fatalf("the run read the arguments %s, not the enqueue's", r.args)
		}
	})
}
