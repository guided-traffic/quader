package httpserver

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/workmem"
)

// workGuard is chargeGuard with a heap the test sets and a short wait for room.
func workGuard(heap *atomic.Uint64, wait time.Duration) *MemoryGuard {
	g := NewMemoryGuard(MemoryGuardConfig{
		Limit: 100 << 20, RequestBytes: 1 << 20, Overhead: 128 << 10,
		Read: func() (uint64, uint64) { return heap.Load(), 0 },
	})
	g.workWait = wait
	g.Sample()
	return g
}

// waitFor polls cond for up to 5 s.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !cond(); {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

// The work memory of a request is charged to the guard beside its download (Q-ARCH-1080). The guard's budget is 80 MiB; a
// charge is a number, so no test allocates what it charges.
func TestR_ARCH_005_WorkMemoryIsChargedToTheGuard(t *testing.T) {
	t.Run("a charge above the free room waits and then refuses the request as the door does", func(t *testing.T) {
		var heap atomic.Uint64
		g := workGuard(&heap, 50*time.Millisecond)
		_, releaseA, _ := g.Admit()
		defer releaseA()
		b, releaseB, _ := g.Admit()
		defer releaseB()
		var reasons []string
		b.onShed = func(r string) { reasons = append(reasons, r) }

		start := time.Now()
		_, err := b.ChargeWork(t.Context(), 79<<20) // 2 MiB held, 78 MiB free
		waited := time.Since(start)
		e, ok := errs.As(err)
		if !ok || e.Kind != errs.Unavailable || e.Code != CodeServerBusy || e.RetryAfter != time.Second {
			t.Fatalf("err = %v, want 503 server_busy with Retry-After: 1", err)
		}
		if waited < 50*time.Millisecond {
			t.Fatalf("refused after %v, before the wait of 50ms", waited)
		}
		if len(reasons) != 1 || reasons[0] != ShedMemorySlots {
			t.Fatalf("shed reasons %v, want [%s]", reasons, ShedMemorySlots)
		}
		if g.used.Load() != 2<<20 {
			t.Fatalf("%d bytes charged after the refusal, want the two admissions", g.used.Load())
		}
	})

	t.Run("a waiting charge takes the room another request gives back, and gives it back itself", func(t *testing.T) {
		var heap atomic.Uint64
		g := workGuard(&heap, 5*time.Second)
		_, releaseA, _ := g.Admit()
		b, releaseB, _ := g.Admit()
		type result struct {
			release func()
			err     error
		}
		got := make(chan result, 1)
		go func() {
			r, err := b.ChargeWork(t.Context(), 79<<20)
			got <- result{r, err}
		}()
		waitFor(t, "the charge to wait", func() bool { return g.waiting.Load() == 1 })
		releaseA()
		r := <-got
		if r.err != nil {
			t.Fatalf("the charge was refused after the room came free: %v", r.err)
		}
		if g.used.Load() != 1<<20+79<<20 {
			t.Fatalf("%d bytes charged, want the admission and the work", g.used.Load())
		}
		r.release()
		r.release() // once
		if g.used.Load() != 1<<20 {
			t.Fatalf("%d bytes charged after the work, want the admission", g.used.Load())
		}
		releaseB()
		if g.used.Load() != 0 {
			t.Fatalf("%d bytes charged after the request", g.used.Load())
		}
	})

	t.Run("work that must not wait gets the room there is and is refused at once where there is none", func(t *testing.T) {
		var heap atomic.Uint64
		g := workGuard(&heap, time.Hour)
		_, releaseA, _ := g.Admit()
		defer releaseA()
		b, releaseB, _ := g.Admit()
		defer releaseB()
		var reasons []string
		b.onShed = func(r string) { reasons = append(reasons, r) }
		ctx := workmem.With(t.Context(), b)
		if release, ok := workmem.ChargeNow(ctx, 79<<20); ok || release != nil || g.used.Load() != 2<<20 {
			t.Fatalf("a charge above the free room: taken %v, %d bytes charged", ok, g.used.Load())
		}
		if len(reasons) != 1 || reasons[0] != ShedMemorySlots {
			t.Fatalf("shed reasons %v, want [%s]", reasons, ShedMemorySlots)
		}
		release, ok := workmem.ChargeNow(ctx, 70<<20)
		if !ok || g.used.Load() != 2<<20+70<<20 || len(reasons) != 1 {
			t.Fatalf("a charge there is room for: taken %v, %d bytes charged, shed reasons %v", ok, g.used.Load(), reasons)
		}
		release()
		if g.used.Load() != 2<<20 {
			t.Fatalf("%d bytes charged after the work", g.used.Load())
		}
		heap.Store(90 << 20) // above the high-water mark of 80 MiB
		g.Sample()
		if _, ok := workmem.ChargeNow(ctx, 1); ok || len(reasons) != 2 || reasons[1] != ShedHeap {
			t.Fatalf("a charge at a closed heap gate: taken %v, shed reasons %v", ok, reasons)
		}
	})

	t.Run("a request alone gets a charge above the budget, as at the door", func(t *testing.T) {
		var heap atomic.Uint64
		g := workGuard(&heap, time.Hour)
		a, releaseA, _ := g.Admit()
		release, err := a.ChargeWork(t.Context(), 200<<20)
		if err != nil {
			t.Fatalf("a request alone was refused its charge: %v", err)
		}
		release()
		releaseA()
		if g.used.Load() != 0 {
			t.Fatalf("%d bytes charged after the request", g.used.Load())
		}
	})

	t.Run("a closed heap gate holds a charge until it opens", func(t *testing.T) {
		var heap atomic.Uint64
		g := workGuard(&heap, 5*time.Second)
		a, releaseA, _ := g.Admit()
		defer releaseA()
		heap.Store(90 << 20) // above the high-water mark of 80 MiB
		g.Sample()
		got := make(chan error, 1)
		go func() {
			_, err := a.ChargeWork(t.Context(), 1<<20)
			got <- err
		}()
		waitFor(t, "the charge to wait", func() bool { return g.waiting.Load() == 1 })
		heap.Store(10 << 20)
		g.Sample()
		if err := <-got; err != nil {
			t.Fatalf("the charge was refused after the heap gate opened: %v", err)
		}
	})

	t.Run("the end of a request gives back what its work did not, and a later release changes nothing", func(t *testing.T) {
		var heap atomic.Uint64
		g := workGuard(&heap, time.Hour)
		a, releaseA, _ := g.Admit()
		release, _ := a.ChargeWork(t.Context(), 10<<20)
		releaseA()
		release()
		if g.used.Load() != 0 {
			t.Fatalf("%d bytes charged after the request", g.used.Load())
		}
		if r, err := a.ChargeWork(t.Context(), 10<<20); err != nil || g.used.Load() != 0 {
			t.Fatalf("a charge after the request's end: err %v, %d bytes charged", err, g.used.Load())
		} else {
			r()
		}
	})

	t.Run("a request that ends while its charge waits gets its context's error", func(t *testing.T) {
		var heap atomic.Uint64
		g := workGuard(&heap, time.Hour)
		_, releaseA, _ := g.Admit()
		defer releaseA()
		b, releaseB, _ := g.Admit()
		defer releaseB()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := b.ChargeWork(ctx, 79<<20); !errors.Is(err, ctx.Err()) {
			t.Fatalf("err = %v, want the context's error", err)
		}
	})

	t.Run("work outside a request, and a flight on a replica without a guard, charges nothing", func(t *testing.T) {
		var heap atomic.Uint64
		g := workGuard(&heap, time.Hour)
		a, releaseA, _ := g.Admit()
		defer releaseA()
		r, err := workmem.Charge(t.Context(), 1<<30)
		if err != nil {
			t.Fatal(err)
		}
		r()
		var none *MemoryGuard
		ctx, end := none.Flight(workmem.With(t.Context(), a))
		r, err = workmem.Charge(ctx, 1<<30)
		if err != nil || g.used.Load() != 1<<20 {
			t.Fatalf("a flight without a guard: err %v, %d bytes charged", err, g.used.Load())
		}
		r()
		end()
	})

	t.Run("the chain hands the ticket to the handler's work, and a refused charge is the request's 503 counted as shed", func(t *testing.T) {
		var heap atomic.Uint64
		g := workGuard(&heap, 50*time.Millisecond)
		other, releaseOther, _ := g.Admit()
		defer releaseOther()
		keep, err := other.ChargeWork(t.Context(), 70<<20) // another request's parse holds 70 MiB
		if err != nil {
			t.Fatal(err)
		}
		defer keep()
		var reasons []string
		h := Chain{Router: newTestRouter("PUT /m", func(w http.ResponseWriter, r *http.Request) {
			release, err := workmem.Charge(r.Context(), 10<<20) // 72 MiB held with this request's admission
			if err != nil {
				Problem(w, r, err)
				return
			}
			defer release()
			w.WriteHeader(http.StatusCreated)
		}), Memory: g, OnShed: func(r string) { reasons = append(reasons, r) }}.Handler()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("PUT", "/m", nil))
		if w.Code != http.StatusServiceUnavailable || w.Header().Get("Retry-After") != "1" {
			t.Fatalf("status %d, Retry-After %q, want 503 and 1", w.Code, w.Header().Get("Retry-After"))
		}
		if len(reasons) != 1 || reasons[0] != ShedMemorySlots {
			t.Fatalf("shed reasons %v", reasons)
		}
		if g.used.Load() != 1<<20+70<<20 {
			t.Fatalf("%d bytes charged after the refused request, want the other's", g.used.Load())
		}
	})
}

// The work charges made in one holder's name hold a quarter of the guard's budget together at most, 20 of 80 MiB here, whichever of its
// requests make them (Q-BAS-37540).
func TestR_ARCH_005_TheChargesOfOneHolderAreAShareOfTheGuard(t *testing.T) {
	const share = 20 << 20
	type result struct {
		release func()
		err     error
	}
	// inWait asks for a charge on a goroutine of its own and returns once it waits for room.
	inWait := func(t *testing.T, g *MemoryGuard, k *Ticket, holder string, n int64) <-chan result {
		t.Helper()
		got := make(chan result, 1)
		go func() {
			r, err := k.ChargeWorkFor(t.Context(), holder, n)
			got <- result{r, err}
		}()
		waitFor(t, "the charge to wait", func() bool { return g.waiting.Load() == 1 })
		return got
	}
	admit := func(t *testing.T, g *MemoryGuard) (*Ticket, func()) {
		t.Helper()
		k, release, reason := g.Admit()
		if reason != "" {
			t.Fatalf("a request is refused at the door: %s", reason)
		}
		return k, release
	}
	charge := func(t *testing.T, k *Ticket, holder string, n int64) func() {
		t.Helper()
		release, err := k.ChargeWorkFor(t.Context(), holder, n)
		if err != nil {
			t.Fatalf("%d bytes for %q: %v", n, holder, err)
		}
		return release
	}
	empty := func(t *testing.T, g *MemoryGuard) {
		t.Helper()
		if g.used.Load() != 0 || len(g.holders) != 0 {
			t.Errorf("after the requests %d bytes are charged and the holders hold %v", g.used.Load(), g.holders)
		}
	}

	t.Run("a holder at its share waits, every other caller is served, and a charge given back wakes it", func(t *testing.T) {
		var heap atomic.Uint64
		g := workGuard(&heap, time.Hour)
		a, endA := admit(t, g)
		b, endB := admit(t, g)
		first := charge(t, a, "a", share/2)
		charge(t, b, "a", share/2)
		c, endC := admit(t, g)
		got := inWait(t, g, c, "a", 1<<20)

		other, endOther := admit(t, g) // the door is open
		charge(t, other, "b", share)
		charge(t, other, "", 30<<20) // a charge in no name knows no share

		first()
		first() // once
		if r := <-got; r.err != nil {
			t.Fatalf("the charge was refused after the holder gave one back: %v", r.err)
		}
		for _, end := range []func(){endA, endB, endC, endOther} {
			end() // the end of a request gives back what its work did not
		}
		empty(t, g)
	})

	t.Run("a charge beyond the share is refused as one without room, and counted as the share's", func(t *testing.T) {
		var heap atomic.Uint64
		g := workGuard(&heap, 20*time.Millisecond)
		a, endA := admit(t, g)
		b, endB := admit(t, g)
		var reasons []string
		b.onShed = func(r string) { reasons = append(reasons, r) }
		charge(t, a, "a", share)
		_, err := b.ChargeWorkFor(t.Context(), "a", 1)
		if e, ok := errs.As(err); !ok || e.Kind != errs.Unavailable || e.Code != CodeServerBusy || e.RetryAfter != time.Second {
			t.Errorf("err = %v, want 503 server_busy with Retry-After: 1", err)
		}
		if len(reasons) != 1 || reasons[0] != ShedWorkShare {
			t.Errorf("shed reasons %v, want [%s]", reasons, ShedWorkShare)
		}
		endA()
		endB()
		empty(t, g)
	})

	t.Run("one request of a holder always gets its charges, a second one waits for its end", func(t *testing.T) {
		var heap atomic.Uint64
		g := workGuard(&heap, time.Hour)
		a, endA := admit(t, g)
		charge(t, a, "a", share+1)
		charge(t, a, "a", share)
		b, endB := admit(t, g)
		got := inWait(t, g, b, "a", 1)
		endA()
		if r := <-got; r.err != nil {
			t.Fatalf("the charge was refused after the other request ended: %v", r.err)
		}
		endB()
		empty(t, g)
	})

	t.Run("a charge that fits the share and not the replica leaves nothing in the holder's name", func(t *testing.T) {
		var heap atomic.Uint64
		g := workGuard(&heap, 20*time.Millisecond)
		a, endA := admit(t, g)
		charge(t, a, "", 70<<20)
		b, endB := admit(t, g)
		var reasons []string
		b.onShed = func(r string) { reasons = append(reasons, r) }
		if _, err := b.ChargeWorkFor(t.Context(), "a", share); err == nil {
			t.Error("20 MiB were charged beside 72 of 80")
		}
		if len(reasons) != 1 || reasons[0] != ShedMemorySlots || len(g.holders) != 0 {
			t.Errorf("shed reasons %v, the holders hold %v", reasons, g.holders)
		}
		endA()
		endB()
		empty(t, g)
	})
}
