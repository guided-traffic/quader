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
}
