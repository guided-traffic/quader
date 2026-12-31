package httpserver

import (
	"context"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/workmem"
)

// flightOf starts a flight of g from the request a.
func flightOf(t *testing.T, g *MemoryGuard, a *Ticket) (context.Context, func()) {
	t.Helper()
	ctx, end := g.Flight(workmem.With(t.Context(), a))
	t.Cleanup(end)
	return ctx, end
}

// R-ARCH-005: what a remote's fetch reads while it fills the repository counts against the replica's memory, though the fetch outlives
// the request that started it. Unit tier, milliseconds: the guard's budget is 80 MiB, a request holds 1 MiB, and a charge is a number,
// so no test allocates what it charges.
func TestR_ARCH_005_AFlightsWorkCountsAgainstTheReplicasMemory(t *testing.T) {
	const request = int64(1 << 20)

	t.Run("a flight's charge is held beside the requests until its work or the flight ends, also what its reader forgot", func(t *testing.T) {
		var heap atomic.Uint64
		g := workGuard(&heap, time.Hour)
		a, releaseA, _ := g.Admit()
		defer releaseA()
		ctx, end := flightOf(t, g, a)
		if g.used.Load() != request {
			t.Fatalf("%d bytes held by a flight without work, want the request's alone", g.used.Load())
		}
		release, err := workmem.Charge(ctx, 10<<20)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := workmem.Charge(ctx, 20<<20); err != nil { // never given back by its reader
			t.Fatal(err)
		}
		if got := g.used.Load(); got != request+30<<20 {
			t.Fatalf("%d bytes held, want the request's and the flight's 30 MiB", got)
		}
		release()
		end()
		end()
		if g.used.Load() != request {
			t.Fatalf("%d bytes held after the flight, want the request's alone", g.used.Load())
		}
		if _, err := workmem.Charge(ctx, 10<<20); err != nil || g.used.Load() != request {
			t.Fatalf("a charge after the flight's end: err %v, %d bytes held", err, g.used.Load())
		}
	})

	t.Run("one flight at a time reads a document larger than what is free, the door refuses new requests meanwhile, and the next flight has its turn", func(t *testing.T) {
		var heap atomic.Uint64
		g := workGuard(&heap, time.Hour)
		a, releaseA, _ := g.Admit()
		defer releaseA()
		first, _ := flightOf(t, g, a)
		second, _ := flightOf(t, g, a)
		release, err := workmem.Charge(first, 200<<20)
		if err != nil {
			t.Fatalf("the only flight was refused: %v", err)
		}
		more, err := workmem.Charge(first, 1<<20) // the flight that passes reads on
		if err != nil {
			t.Fatal(err)
		}
		if _, _, reason := g.Admit(); reason != ShedMemorySlots {
			t.Fatalf("the door answered %q beside a flight above the limit, want %q", reason, ShedMemorySlots)
		}

		g.flightWait = 20 * time.Millisecond
		_, err = workmem.Charge(second, 200<<20)
		if e, ok := errs.As(err); !ok || e.Code != CodeServerBusy || e.Status() != http.StatusServiceUnavailable || e.RetryAfter != time.Second {
			t.Fatalf("the second flight got %v, want 503 server_busy with Retry-After: 1", err)
		}

		g.flightWait = time.Hour
		got := make(chan error, 1)
		go func() { _, err := workmem.Charge(second, 200<<20); got <- err }()
		waitFor(t, "the second flight to wait", func() bool { return g.waiting.Load() == 1 })
		release()
		select {
		case err := <-got:
			t.Fatalf("the second flight went on (%v) while the first still holds work", err)
		case <-time.After(20 * time.Millisecond):
		}
		more()
		if err := <-got; err != nil {
			t.Fatalf("the second flight after the first: %v", err)
		}
	})

	t.Run("no flight passes a closed heap gate, and its wait is its own, not a request's", func(t *testing.T) {
		var heap atomic.Uint64
		g := workGuard(&heap, 0) // a request would be refused at once
		a, releaseA, _ := g.Admit()
		defer releaseA()
		ctx, _ := flightOf(t, g, a)
		heap.Store(90 << 20)
		g.Sample()
		got := make(chan error, 1)
		go func() { _, err := workmem.Charge(ctx, 1<<10); got <- err }()
		waitFor(t, "the flight to wait", func() bool { return g.waiting.Load() == 1 })
		if g.used.Load() != request {
			t.Fatalf("%d bytes held behind the closed gate", g.used.Load())
		}
		heap.Store(0)
		g.Sample()
		if err := <-got; err != nil {
			t.Fatalf("the flight after the gate opened: %v", err)
		}
	})

	t.Run("a heap gate that stays closed ends the flight's wait with server_busy", func(t *testing.T) {
		var heap atomic.Uint64
		g := workGuard(&heap, 0)
		g.flightWait = 20 * time.Millisecond
		ctx, _ := flightOf(t, g, nil)
		heap.Store(90 << 20)
		g.Sample()
		if _, err := workmem.Charge(ctx, 1<<10); !isBusy(err) || g.used.Load() != 0 {
			t.Fatalf("behind the closed gate: %v, %d bytes held", err, g.used.Load())
		}
	})
}

func isBusy(err error) bool {
	e, ok := errs.As(err)
	return ok && e.Code == CodeServerBusy
}

// R-ARCH-005 (Q-ARCH-179560): the steps of a job hold parts of its ticket, so its charges do not add up over a long run, nothing a step
// leaves open outlives the job, and steps that run side by side do not pass the free share together. Unit tier, milliseconds; the
// guard's budget is 80 MiB and a charge is a number.
func TestR_ARCH_005_TheStepsOfAJobGiveBackWhatTheyCharge(t *testing.T) {
	const mib = int64(1 << 20)
	charge := func(t *testing.T, ctx context.Context, n int64) func() {
		t.Helper()
		release, err := workmem.Charge(ctx, n)
		if err != nil {
			t.Fatal(err)
		}
		return release
	}

	t.Run("a step's end gives back what its reader left, once, and a job of many steps holds one step's at a time", func(t *testing.T) {
		var heap atomic.Uint64
		g := workGuard(&heap, time.Hour)
		job, _ := flightOf(t, g, nil)
		charge(t, job, mib)
		for i := range 100 {
			step, end := workmem.Scope(job)
			release := charge(t, step, 10*mib)
			charge(t, step, 20*mib)
			if g.used.Load() != 31*mib {
				t.Fatalf("step %d: %d bytes held, want the job's 1 MiB and the step's 30", i, g.used.Load())
			}
			end()
			release()
			end()
			if charge(t, step, mib); g.used.Load() != mib {
				t.Fatalf("after step %d: %d bytes held, want the job's alone", i, g.used.Load())
			}
		}
		if from, _ := workmem.From(job).(*Ticket); len(from.parts) != 0 {
			t.Errorf("the job keeps %d ended steps", len(from.parts))
		}
	})

	t.Run("the end of the job ends the steps that are open, a step inside a step too, and a later step charges nothing", func(t *testing.T) {
		var heap atomic.Uint64
		g := workGuard(&heap, time.Hour)
		job, endJob := flightOf(t, g, nil)
		outer, endOuter := workmem.Scope(job)
		inner, endInner := workmem.Scope(outer)
		charge(t, outer, 100*mib) // past the free share
		charge(t, inner, mib)
		endJob()
		if g.used.Load() != 0 || g.pass.Load() != nil {
			t.Fatalf("%d bytes held after the job, the pass is %v", g.used.Load(), g.pass.Load())
		}
		endInner()
		endOuter()
		late, end := workmem.Scope(job)
		defer end()
		if charge(t, late, mib); g.used.Load() != 0 {
			t.Fatalf("%d bytes held by a step after the job", g.used.Load())
		}
	})

	t.Run("steps side by side pass the free share one at a time, and a fetch or a step under the one that does passes it with it", func(t *testing.T) {
		var heap atomic.Uint64
		g := workGuard(&heap, 0)
		g.flightWait = 20 * time.Millisecond
		job, _ := flightOf(t, g, nil)
		first, endFirst := workmem.Scope(job)
		second, endSecond := workmem.Scope(job)
		defer endSecond()
		charge(t, first, 100*mib)
		if _, err := workmem.Charge(second, mib); !isBusy(err) {
			t.Fatalf("the step beside the one above the limit: %v, want server_busy", err)
		}
		inner, endInner := workmem.Scope(first)
		charge(t, inner, mib)
		endInner()
		fetch, endFetch := g.Flight(first) // the step waits for this fetch: refused, both would
		charge(t, fetch, mib)
		endFetch()
		endFirst()
		charge(t, second, 100*mib)
	})

	t.Run("the run passes the free share with a step of its own that does, another run does not", func(t *testing.T) {
		var heap atomic.Uint64
		g := workGuard(&heap, 0)
		g.flightWait = 20 * time.Millisecond
		job, endJob := flightOf(t, g, nil)
		other, _ := flightOf(t, g, nil)
		step, endStep := workmem.Scope(job)
		charge(t, step, 100*mib)
		charge(t, job, mib) // what the step hands out (Q-ARCH-192350)
		if _, err := workmem.Charge(other, mib); !isBusy(err) {
			t.Fatalf("another run beside the one above the limit: %v, want server_busy", err)
		}
		endStep()
		endJob()
		charge(t, other, 100*mib)
	})

	t.Run("what a run was handed keeps the pass past the end of the step it was handed under", func(t *testing.T) {
		var heap atomic.Uint64
		g := workGuard(&heap, 0)
		g.flightWait = 20 * time.Millisecond
		job, _ := flightOf(t, g, nil)
		other, _ := flightOf(t, g, nil)
		step, endStep := workmem.Scope(job)
		charge(t, step, 100*mib)
		last := charge(t, job, 100*mib)
		charge(t, step, mib) // the step goes past it with its run
		endStep()
		if _, err := workmem.Charge(other, 100*mib); !isBusy(err) {
			t.Fatalf("another run beside the one that holds its last answer above the limit: %v, want server_busy", err)
		}
		last()
		charge(t, other, 100*mib)
	})

	t.Run("a request is one step: its scope is its own ticket", func(t *testing.T) {
		var heap atomic.Uint64
		g := workGuard(&heap, time.Hour)
		a, releaseA, _ := g.Admit()
		defer releaseA()
		ctx := workmem.With(t.Context(), a)
		if got, _ := workmem.Scope(ctx); got != ctx {
			t.Error("a request's scope is another context")
		}
		var none *MemoryGuard
		job, _ := none.Flight(t.Context())
		if got, _ := workmem.Scope(job); got != job {
			t.Error("the scope of a job without a guard is another context")
		}
	})
}
