//go:build integration

package coordination

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The errors of the jobs below, and how the waiting kinds read them: one waits without a bound, one for an hour, one counts.
var (
	errStoreFull = errors.New("the store is full")
	errStoreCall = errors.New("a call to the store failed")
	errTheJobs   = errors.New("the job's own failure")
)

func waitsForStore(err error) jobs.Wait {
	switch {
	case errors.Is(err, errStoreFull):
		return jobs.Wait{Reason: "store_full"}
	case errors.Is(err, errStoreCall):
		return jobs.Wait{Reason: "store_unavailable", AtMost: time.Hour}
	}
	return jobs.Wait{}
}

// waitedJob is what the tests below read of a job's row.
type waitedJob struct {
	state                string
	attempt              int
	runIn                time.Duration
	code, reason, detail string
	since                time.Time
	tries                int
	checkpoint           string
}

// waited is the job's row once no worker holds it and until accepts it.
func (e *env) waited(id string, until func(waitedJob) bool) waitedJob {
	e.t.Helper()
	var j waitedJob
	for end := time.Now().Add(15 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		var runIn float64
		var held bool
		var raw *string
		if err := e.admin.QueryRow(context.Background(), `SELECT state::text, attempt, extract(epoch FROM run_at - now())::float8, error::text,
				coalesce(checkpoint::text, ''), locked_by IS NOT NULL FROM job WHERE id = $1::uuid`, id).
			Scan(&j.state, &j.attempt, &runIn, &raw, &j.checkpoint, &held); err != nil {
			e.t.Fatal(err)
		}
		j.runIn = time.Duration(runIn * float64(time.Second))
		var body struct {
			Code, Reason, Detail string
			Since                time.Time
			Tries                int
		}
		if raw != nil {
			if err := json.Unmarshal([]byte(*raw), &body); err != nil {
				e.t.Fatalf("error %s: %v", *raw, err)
			}
		}
		j.code, j.reason, j.detail, j.since, j.tries = body.Code, body.Reason, body.Detail, body.Since, body.Tries
		if !held && until(j) {
			return j
		}
	}
	e.t.Fatalf("the job did not get there: %+v", j)
	return j
}

func ended(j waitedJob) bool {
	return j.state == jobs.StateFailed || j.state == jobs.StateSucceeded || j.state == jobs.StateCancelled
}

func triedTimes(n int) func(waitedJob) bool {
	return func(j waitedJob) bool { return ended(j) || j.tries == n }
}

// TestR_ARCH_016_AJobWaitsForTheStoreWithoutSpendingAttempts: a job whose kind waits for the object store returns to queued with the
// attempts it had when the store is at fault, says since when and how often it was tried, and is tried again after a quarter of the time it
// has waited; an error of its own, a permanent one, a run that reached its timeout, a lost lease and a kind that does not wait count as
// ever. One web and one worker replica, some fifteen jobs without data, about 2 s past the replicas' start.
func TestR_ARCH_016_AJobWaitsForTheStoreWithoutSpendingAttempts(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	var room atomic.Bool
	marked, goOn := make(chan struct{}), make(chan struct{})
	fails := map[string]error{"full": errStoreFull, "call": errStoreCall, "own": errTheJobs, "permanent": jobs.Permanent(errStoreFull)}
	handler := func(ctx context.Context, run *jobs.Run) error {
		var does string
		if err := json.Unmarshal(run.Args, &does); err != nil {
			return err
		}
		switch {
		case does == "mark":
			if err := run.SaveCheckpoint(ctx, 7); err != nil {
				return err
			}
			close(marked)
			<-goOn
			return errStoreFull
		case does == "slow":
			<-ctx.Done()
			return errors.Join(ctx.Err(), errStoreFull)
		case does == "full" && room.Load():
			return nil
		}
		return fmt.Errorf("the index: %w", fails[does])
	}
	kinds := func(r *jobs.Registry, rep *replica) {
		r.RegisterKind("it.waits", jobs.KindSpec{DedupMode: jobs.Coalesce, HandsOver: true, MaxAttempts: 5, Waits: waitsForStore, Handler: handler})
		r.RegisterKind("it.waits-briefly", jobs.KindSpec{DedupMode: jobs.Coalesce, MaxAttempts: 1, Timeout: 200 * time.Millisecond, Waits: waitsForStore, Handler: handler})
		r.RegisterKind("it.counts", jobs.KindSpec{DedupMode: jobs.Coalesce, MaxAttempts: 5, Handler: handler})
	}
	quick := defaultJobs()
	quick.PollInterval = 100 * time.Millisecond
	web := e.newReplica("wait-web", replicaOpts{role: "web", jobs: quick, kinds: kinds})
	e.newReplica("wait-worker", replicaOpts{role: "worker", jobs: quick, kinds: kinds})

	// put writes a job that is due, as the engine left it after attempt attempts, with the error of its last one.
	put := func(t *testing.T, kind, does string, attempt int, lastError string) string {
		t.Helper()
		id := uuidV4()
		e.at(t).exec(`INSERT INTO job (id, kind, state, args, attempt, max_attempts, dedup_key, dedup_mode, error)
			VALUES ($1::uuid, $2, 'queued', to_jsonb($3::text), $4, 5, $1::text, 'coalesce', NULLIF($5, '')::jsonb)`, id, kind, does, attempt, lastError)
		return id
	}
	waiting := func(since time.Duration, tries int) string {
		return fmt.Sprintf(`{"code":"waiting_for_store","reason":"store_unavailable","detail":"d","since":%q,"tries":%d}`,
			time.Now().Add(-since).UTC().Format(time.RFC3339), tries)
	}
	about := func(t *testing.T, j waitedJob, want time.Duration) {
		t.Helper()
		if slack := 2 * time.Second; j.runIn < want*8/10-slack || j.runIn > want*12/10+slack {
			t.Errorf("the next try is in %s, want %s within a fifth", j.runIn, want)
		}
	}

	t.Run("a full store for longer than the attempts, then room", func(t *testing.T) {
		e, start := e.at(t), time.Now()
		first, err := web.enqueueTx(ctx, jobs.EnqueueSpec{Kind: "it.waits", DedupKey: "full", Args: "full"})
		if err != nil || !first.Created {
			t.Fatalf("%+v, %v", first, err)
		}
		var since time.Time
		for n := 1; n <= 6; n++ {
			j := e.waited(first.Job.ID, triedTimes(n))
			if n == 1 {
				since = j.since
			}
			if j.state != jobs.StateQueued || j.attempt != 0 || j.code != "waiting_for_store" || j.reason != "store_full" || j.tries != n ||
				j.detail != "the index: the store is full" || !j.since.Equal(since) || since.Sub(start).Abs() > time.Minute {
				t.Fatalf("after try %d: %+v, want it queued with no attempt spent, waiting since %s", n, j, since)
			}
			about(t, j, 15*time.Second)
			if n == 6 {
				room.Store(true)
			}
			// The next enqueue of the key shares the waiting job and moves it to now.
			if res, err := web.enqueueTx(ctx, jobs.EnqueueSpec{Kind: "it.waits", DedupKey: "full", Args: "full"}); err != nil || res.Created || !res.Moved || res.Job.ID != first.Job.ID {
				t.Fatalf("an enqueue of the key: %+v, %v; want the waiting job moved to now", res, err)
			}
		}
		if j := e.waited(first.Job.ID, ended); j.state != jobs.StateSucceeded || j.code != "" {
			t.Errorf("with room: %+v", j)
		}
	})

	t.Run("what counts as ever", func(t *testing.T) {
		e := e.at(t)
		for _, c := range []struct {
			name, kind, does string
			attempt          int
			last, code       string
		}{
			{"the job's own error on its last attempt", "it.waits", "own", 4, "", "job_failed"},
			{"a permanent error", "it.waits", "permanent", 0, "", "job_failed"},
			{"a run that reached its timeout", "it.waits-briefly", "slow", 4, "", "job_timeout"},
			{"a kind that does not wait", "it.counts", "call", 4, "", "job_failed"},
			{"failed calls for more than an hour", "it.waits", "call", 4, waiting(2*time.Hour, 20), "job_failed"},
		} {
			if j := e.waited(put(t, c.kind, c.does, c.attempt, c.last), ended); j.state != jobs.StateFailed || j.code != c.code {
				t.Errorf("%s: %+v, want it failed with %s", c.name, j, c.code)
			}
		}
		// Before the last attempt the ordinary backoff follows, and the hour does not begin anew.
		j := e.waited(put(t, "it.waits", "call", 2, waiting(2*time.Hour, 20)), func(j waitedJob) bool { return j.attempt == 3 })
		if j.state != jobs.StateQueued || j.code != "job_failed" || j.tries != 21 || time.Since(j.since) < time.Hour {
			t.Errorf("a failed call after the hour: %+v, want the attempt counted", j)
		}
		about(t, j, 8*time.Second)
	})

	t.Run("the next try follows after a quarter of the time waited", func(t *testing.T) {
		e := e.at(t)
		room.Store(false)
		for _, c := range []struct {
			does         string
			waited, next time.Duration
		}{{"call", 0, 15 * time.Second}, {"call", 20 * time.Minute, 5 * time.Minute}, {"full", 10 * time.Hour, 10 * time.Minute}} {
			j := e.waited(put(t, "it.waits", c.does, 2, waiting(c.waited, 6)), triedTimes(7))
			if j.state != jobs.StateQueued || j.attempt != 2 || j.code != "waiting_for_store" {
				t.Errorf("after %s: %+v", c.waited, j)
			}
			about(t, j, c.next)
		}
	})

	t.Run("a lost lease counts", func(t *testing.T) {
		e, id := e.at(t), uuidV4()
		e.exec(`INSERT INTO job (id, kind, state, args, attempt, max_attempts, dedup_key, dedup_mode, error, locked_by, locked_until, started_at)
			VALUES ($1::uuid, 'it.waits', 'running', '"full"', 5, 5, $1::text, 'coalesce', $2::text::jsonb, $1::uuid, now() - interval '1 second', now())`, id, waiting(time.Minute, 3))
		if j := e.waited(id, ended); j.state != jobs.StateFailed || j.code != "attempts_exhausted" {
			t.Errorf("%+v, want it ended by the reaper", j)
		}
	})

	t.Run("a newer job behind it takes its place and its checkpoint", func(t *testing.T) {
		e := e.at(t)
		older, err := web.enqueueTx(ctx, jobs.EnqueueSpec{Kind: "it.waits", DedupKey: "behind", Args: "mark"})
		if err != nil || !older.Created {
			t.Fatalf("%+v, %v", older, err)
		}
		<-marked
		newer, err := web.enqueueTx(ctx, jobs.EnqueueSpec{Kind: "it.waits", DedupKey: "behind", Args: "full", Delay: time.Hour})
		if err != nil || !newer.Created {
			t.Fatalf("%+v, %v", newer, err)
		}
		close(goOn)
		if j := e.waited(older.Job.ID, ended); j.state != jobs.StateCancelled || j.code != "superseded" {
			t.Errorf("the older job: %+v, want it superseded", j)
		}
		if j := e.waited(newer.Job.ID, func(waitedJob) bool { return true }); j.state != jobs.StateQueued || j.checkpoint != "7" {
			t.Errorf("the job behind it: %+v, want it queued with the checkpoint", j)
		}
	})
}

// TestR_ARCH_016_TheWriteOfAWaitingJob: the statement alone, on rows no worker sees: a run of a quarter of an hour is followed by a wait of
// four times as long, a job whose cancellation was asked for while it ran ends cancelled, and the same write repeated after its answer was
// lost leaves the next run of the job alone, which has the same attempt number. Three rows, milliseconds.
func TestR_ARCH_016_TheWriteOfAWaitingJob(t *testing.T) {
	e := newEnv(t)
	ctx, worker := context.Background(), uuidV4()
	running := func(state string) q.WaitJobParams {
		id := uuidV4()
		e.exec(`INSERT INTO job (id, kind, state, attempt, max_attempts, locked_by, locked_until) VALUES ($1::uuid, 'it.waits', $2::text::job_state, 1, 5, $3::uuid, now() + interval '1 minute')`,
			id, state, worker)
		return q.WaitJobParams{WaitingError: `{"code":"waiting_for_store","reason":"store_full"}`, FailedError: `{"code":"job_failed"}`, ID: id, LockedBy: worker, Attempt: 1}
	}
	write := func(p q.WaitJobParams, want ...string) {
		t.Helper()
		if got, err := q.New(e.admin).WaitJob(ctx, p); err != nil || !slices.Equal(got, want) {
			t.Errorf("%+v: %v, %v, want %v", p, got, err, want)
		}
	}
	long := running("running")
	long.TookSecs = (15 * time.Minute).Seconds()
	write(long, jobs.OutcomeWaited)
	if j := e.waited(long.ID, triedTimes(1)); j.attempt != 0 || j.runIn < 59*time.Minute || j.runIn > 73*time.Minute {
		t.Errorf("after a run of a quarter of an hour: %+v, want the next try in an hour or a fifth more", j)
	}
	e.exec(`UPDATE job SET state = 'running', attempt = 1, locked_by = $2::uuid, locked_until = now() + interval '1 minute' WHERE id = $1::uuid`, long.ID, worker)
	write(long)
	cancelling := running("cancelling")
	write(cancelling, jobs.OutcomeCancelled)
	if j := e.waited(cancelling.ID, ended); j.state != jobs.StateCancelled || j.code != "cancelled" {
		t.Errorf("a job whose cancellation was asked for: %+v", j)
	}
}
