//go:build integration

package coordination

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/jobs"
)

type startInfo struct {
	replica string
	resumed bool
	cursor  int
	attempt int
}

// attemptsEnded counts the attempts of a kind that ended on the worker of a registry, however they ended: the counter is raised once
// the attempt's last write is done.
func attemptsEnded(t *testing.T, reg *prometheus.Registry, kind string) (n float64) {
	t.Helper()
	for _, o := range []string{
		jobs.OutcomeSucceeded, jobs.OutcomeFailed, jobs.OutcomeRetried, jobs.OutcomeWaited, jobs.OutcomeCancelled, jobs.OutcomeReleased, jobs.OutcomeLost,
	} {
		n += counterValue(t, reg, "quader_jobs_completed_total", map[string]string{"kind": kind, "outcome": o})
	}
	return n
}

// counterValue reads a counter series from a replica's registry.
func counterValue(t *testing.T, reg *prometheus.Registry, name string, labels map[string]string) float64 {
	t.Helper()
	fams, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range fams {
		if f.GetName() != name {
			continue
		}
	metric:
		for _, m := range f.GetMetric() {
			for k, v := range labels {
				found := false
				for _, l := range m.GetLabel() {
					if l.GetName() == k && l.GetValue() == v {
						found = true
					}
				}
				if !found {
					continue metric
				}
			}
			return m.GetCounter().GetValue()
		}
	}
	return 0
}

// TestDrainResumesFromCursor is E0.14 at the level of two replicas: a job that
// saves its cursor every 100 ms is released by the graceful shutdown of its
// worker and finishes on the other worker from its cursor, its attempt count
// unchanged (R-ARCH-016, R-ARCH-024).
//
// The other worker claims nothing until the test has read the released row: from the release on any worker may take the job. The first
// run does not count past half of the total, so that it cannot finish before it is released.
func TestDrainResumesFromCursor(t *testing.T) {
	e := newEnv(t)
	const total = 40
	starts := make(chan startInfo, 8)
	var mu sync.Mutex
	finished := map[string]int{}
	kinds := func(r *jobs.Registry, rep *replica) {
		r.RegisterKind("it.cursor", jobs.KindSpec{MaxAttempts: 3, Handler: func(ctx context.Context, run *jobs.Run) error {
			var st struct{ N int }
			resumed, err := run.LoadCheckpoint(&st)
			if err != nil {
				return err
			}
			starts <- startInfo{replica: rep.name, resumed: resumed, cursor: st.N, attempt: run.Attempt}
			for st.N < total {
				var step <-chan time.Time // none for a first run at half of the total: it waits for the shutdown
				if resumed || st.N < total/2 {
					step = time.After(100 * time.Millisecond)
				}
				select {
				case <-ctx.Done():
					// The shutdown: persist the cursor, then return.
					_ = run.SaveCheckpoint(context.WithoutCancel(ctx), st)
					return ctx.Err()
				case <-step:
				}
				st.N++
				if err := run.SaveCheckpoint(ctx, st); err != nil {
					return err
				}
			}
			mu.Lock()
			finished[rep.name] = st.N
			mu.Unlock()
			return nil
		}})
	}
	web := e.newReplica("drain-web", replicaOpts{role: "web", kinds: kinds})
	var otherReady atomic.Bool
	claimer := e.newReplica("drain-a", replicaOpts{role: "worker", kinds: kinds})
	other := e.newReplica("drain-b", replicaOpts{role: "worker", kinds: kinds, ready: otherReady.Load})
	res, err := web.enqueueTx(context.Background(), jobs.EnqueueSpec{Kind: "it.cursor"})
	if err != nil {
		t.Fatal(err)
	}
	id := res.Job.ID

	var first startInfo
	select {
	case first = <-starts:
	case <-time.After(15 * time.Second):
		t.Fatal("the job did not start")
	}
	if first.replica != claimer.name || first.resumed || first.attempt != 1 {
		t.Fatalf("first start: %+v, want attempt 1 on %s", first, claimer.name)
	}

	cursor := func() int {
		var n int
		err := e.admin.QueryRow(context.Background(), `SELECT coalesce((checkpoint->>'N')::int, 0) FROM job WHERE id = $1::uuid`, id).Scan(&n)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			t.Fatal(err)
		}
		return n
	}
	waitFor(t, "the cursor to move", 10*time.Second, func() bool { return cursor() >= 8 })

	t.Run("R-ARCH-016 the graceful shutdown releases the job with its cursor and without counting the attempt", func(t *testing.T) {
		claimer.stop() // Drain, Settle, Quiesce, Stop: the order of R-ARCH-024
		var state string
		var attempt int
		var lockedBy string
		if err := e.admin.QueryRow(context.Background(), `SELECT state, attempt, coalesce(locked_by::text, '') FROM job WHERE id = $1::uuid`, id).Scan(&state, &attempt, &lockedBy); err != nil {
			t.Fatal(err)
		}
		if state != jobs.StateQueued || attempt != 0 || lockedBy != "" {
			t.Fatalf("after the release: state %s attempt %d locked_by %q (%s is %s, %s is %s), want queued, 0 (the interrupted attempt is not counted), none",
				state, attempt, lockedBy, claimer.name, claimer.uid, other.name, other.uid)
		}
		if c := cursor(); c < 8 || c >= total {
			t.Fatalf("checkpoint at the release = %d", c)
		}
		if n := counterValue(t, claimer.reg, "quader_jobs_completed_total", map[string]string{"kind": "it.cursor", "outcome": "released"}); n != 1 {
			t.Fatalf("quader_jobs_completed_total{outcome=\"released\"} = %v, want 1", n)
		}
	})

	released := cursor()
	otherReady.Store(true)
	t.Run("E0.14 the job finishes on the other worker from its cursor with attempt unchanged", func(t *testing.T) {
		e := e.at(t)
		var second startInfo
		select {
		case second = <-starts:
		case <-time.After(15 * time.Second):
			t.Fatal("the other worker did not pick the job up")
		}
		if second.replica != other.name || !second.resumed || second.cursor != released {
			t.Fatalf("second start %+v, want a resume on %s at cursor %d", second, other.name, released)
		}
		if second.attempt != first.attempt {
			t.Fatalf("attempt %d after the drain, was %d: a drain must not cost an attempt", second.attempt, first.attempt)
		}
		j := e.waitState(web, id, jobs.StateSucceeded, 30*time.Second)
		if j.Attempt != 1 {
			t.Fatalf("final attempt = %d, want 1", j.Attempt)
		}
		mu.Lock()
		defer mu.Unlock()
		if finished[other.name] != total {
			t.Fatalf("finished = %v", finished)
		}
		t.Logf("released at cursor %d on %s, resumed and finished on %s, attempt %d", released, claimer.name, other.name, j.Attempt)
	})
}
