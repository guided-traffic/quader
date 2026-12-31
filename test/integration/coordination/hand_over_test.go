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
)

// TestR_ARCH_016_TheWaitingJobGoesOnWhereTheOneItReplacesStopped: a coalesced job that ends superseded (its attempt failed, its worker shut
// down, its lease ran out) gives its checkpoint to the job that waits behind it when its kind says so, and no other kind's job does
// (Q-VULN-64190). Two workers and one web replica, eight jobs without data, about 2 s past the replicas' start.
func TestR_ARCH_016_TheWaitingJobGoesOnWhereTheOneItReplacesStopped(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	type mark struct{ N int }
	type start struct {
		replica, kind string
		mark          mark
	}
	starts := make(chan start, 16)
	fail := make(chan struct{})
	// The arguments say what a job does: "last" ends well, "fail" ends when the test says so, "hold" stays until its worker stops.
	handler := func(rep *replica, kind string) jobs.Handler {
		return func(ctx context.Context, run *jobs.Run) error {
			var does string
			if err := json.Unmarshal(run.Args, &does); err != nil {
				return err
			}
			var m mark
			if _, err := run.LoadCheckpoint(&m); err != nil {
				return err
			}
			if does != "last" {
				if err := run.SaveCheckpoint(ctx, mark{N: 7}); err != nil {
					return err
				}
			}
			starts <- start{rep.name, kind, m}
			switch does {
			case "fail":
				<-fail
				return errors.New("the attempt ended")
			case "hold":
				<-ctx.Done()
				return ctx.Err()
			}
			return nil
		}
	}
	handsOver := map[string]bool{"it.goes-on": true, "it.starts-over": false}
	kinds := func(r *jobs.Registry, rep *replica) {
		for kind, yes := range handsOver {
			r.RegisterKind(kind, jobs.KindSpec{DedupMode: jobs.Coalesce, HandsOver: yes, Handler: handler(rep, kind)})
		}
	}
	web := e.newReplica("hand-web", replicaOpts{role: "web", kinds: kinds})
	var secondReady atomic.Bool
	first := e.newReplica("hand-a", replicaOpts{role: "worker", kinds: kinds})
	second := e.newReplica("hand-b", replicaOpts{role: "worker", kinds: kinds, ready: secondReady.Load})
	next := func(t *testing.T) start {
		t.Helper()
		select {
		case s := <-starts:
			return s
		case <-time.After(15 * time.Second):
			t.Fatal("no job started")
			return start{}
		}
	}
	enqueue := func(t *testing.T, kind, does string) {
		t.Helper()
		if res, err := web.enqueueTx(ctx, jobs.EnqueueSpec{Kind: kind, Args: does}); err != nil || !res.Created {
			t.Fatalf("enqueue %s %s: created %v, %v", kind, does, res.Created, err)
		}
	}
	want := func(t *testing.T, replica string, n int) {
		t.Helper()
		for range handsOver {
			s := next(t)
			w := start{replica: replica, kind: s.kind}
			if handsOver[s.kind] {
				w.mark.N = n
			}
			if s != w {
				t.Errorf("the job that waited started as %+v, want %+v", s, w)
			}
		}
	}

	t.Run("an attempt that failed", func(t *testing.T) {
		for kind := range handsOver {
			enqueue(t, kind, "fail")
			next(t)
			enqueue(t, kind, "last")
		}
		close(fail)
		want(t, first.name, 7)
	})
	t.Run("a lease that ran out", func(t *testing.T) {
		e := e.at(t)
		for kind := range handsOver {
			e.exec(`INSERT INTO job (id, kind, state, args, attempt, dedup_key, dedup_mode, checkpoint, locked_by, locked_until, started_at) VALUES
				(gen_random_uuid(), $1, 'running', '"hold"', 1, $1, 'coalesce', '{"N":9}', $2::uuid, now() - interval '1 second', now()),
				(gen_random_uuid(), $1, 'queued', '"last"', 0, $1, 'coalesce', NULL, NULL, NULL, NULL)`, kind, uuidV4())
		}
		want(t, first.name, 9)
	})
	t.Run("a worker that shut down", func(t *testing.T) {
		for kind := range handsOver {
			enqueue(t, kind, "hold")
			next(t)
			enqueue(t, kind, "last")
		}
		first.stop()
		secondReady.Store(true)
		want(t, second.name, 7)
	})
}
