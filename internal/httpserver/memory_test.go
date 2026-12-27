package httpserver

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestMemoryGuard(t *testing.T) {
	t.Run("R-ARCH-005 the memory slots are high-water times the Go memory limit over the request bytes, and no known limit means no guard", func(t *testing.T) {
		g := NewMemoryGuard(MemoryGuardConfig{Limit: 100 << 20, RequestBytes: 1 << 20, Read: func() (uint64, uint64) { return 0, 0 }})
		if g.Slots() != 80 {
			t.Fatalf("slots = %d, want 80", g.Slots())
		}
		held := func(n int64) *MemoryGuard {
			g := NewMemoryGuard(MemoryGuardConfig{Limit: 100 << 20, RequestBytes: 1 << 20, Held: func() int64 { return n }, Read: func() (uint64, uint64) { return 0, 0 }})
			g.Sample()
			return g
		}
		if g := held(30 << 20); g.Slots() != 50 {
			t.Fatalf("with 30 MiB in the caches the slots are %d, want (80 - 30) MiB / 1 MiB = 50 (Q-ARCH-328)", g.Slots())
		}
		if g := held(90 << 20); g.Slots() != 1 {
			t.Fatalf("caches above the high-water mark give %d slots, want 1", g.Slots())
		}
		if g := NewMemoryGuard(MemoryGuardConfig{Limit: 1 << 20, RequestBytes: 4 << 20}); g.Slots() != 1 {
			t.Fatalf("a limit below one request gives %d slots, want 1", g.Slots())
		}
		for _, l := range []int64{0, math.MaxInt64} {
			g := NewMemoryGuard(MemoryGuardConfig{Limit: l, RequestBytes: 1 << 20})
			if g != nil || g.Slots() != 0 {
				t.Fatalf("limit %d: a guard without a known limit", l)
			}
			_, release, reason := g.Admit()
			if reason != "" {
				t.Fatalf("limit %d: a nil guard refused with %q", l, reason)
			}
			release()
			g.Run(t.Context(), MemorySampleInterval) // returns at once
		}
	})

	t.Run("R-ARCH-005 InUse counts the slots admitted requests hold, and a full guard sheds", func(t *testing.T) {
		g := NewMemoryGuard(MemoryGuardConfig{Limit: 5 << 20, RequestBytes: 2 << 20, Read: func() (uint64, uint64) { return 0, 0 }})
		_, r1, _ := g.Admit()
		_, r2, _ := g.Admit()
		if g.Slots() != 2 || g.InUse() != 2 {
			t.Fatalf("slots %d, in use %d, want 2 and 2", g.Slots(), g.InUse())
		}
		if _, _, reason := g.Admit(); reason != ShedMemorySlots {
			t.Fatalf("a full guard answered %q, want %q", reason, ShedMemorySlots)
		}
		r1()
		if g.InUse() != 1 {
			t.Fatalf("in use %d after one release, want 1", g.InUse())
		}
		r2()
		if (*MemoryGuard)(nil).InUse() != 0 {
			t.Fatal("a nil guard reports slots in use")
		}
	})

	t.Run("R-ARCH-005 the heap gate closes at the high-water mark, stays closed above the low-water mark and opens below it", func(t *testing.T) {
		var heap atomic.Uint64
		var changes []bool
		cycles := uint64(0)
		g := NewMemoryGuard(MemoryGuardConfig{
			Limit: 1000, RequestBytes: 1, Read: func() (uint64, uint64) { cycles++; return heap.Load(), cycles },
			OnChange: func(_ string, s bool, _ uint64) { changes = append(changes, s) },
		})
		steps := []struct {
			heap   uint64
			reason string
		}{
			{100, ""},
			{799, ""},
			{800, ShedHeap}, // 80 % of the limit
			{750, ShedHeap},
			{700, ShedHeap},
			{699, ""}, // below 70 %
			{790, ""},
		}
		for _, s := range steps {
			heap.Store(s.heap)
			g.Sample()
			_, release, reason := g.Admit()
			if reason != s.reason {
				t.Fatalf("heap %d: reason %q, want %q", s.heap, reason, s.reason)
			}
			if release != nil {
				release()
			}
		}
		if len(changes) != 2 || !changes[0] || changes[1] {
			t.Fatalf("OnChange calls %v, want [true false]", changes)
		}
	})

	t.Run("R-OPS-001 the heap gate makes no progress while memory that no request holds keeps it closed", func(t *testing.T) {
		clock, heap, cycles := time.Unix(0, 0), uint64(0), uint64(0)
		g := NewMemoryGuard(MemoryGuardConfig{
			Limit: 1000, RequestBytes: 100, Now: func() time.Time { return clock },
			Read: func() (uint64, uint64) { cycles++; return heap, cycles },
		})
		silent := func(at time.Duration, h uint64) time.Duration {
			clock, heap = time.Unix(0, 0).Add(at), h
			g.Sample()
			return clock.Sub(g.HeapGateProgress())
		}
		step := func(at time.Duration, h uint64, want time.Duration, what string) {
			t.Helper()
			if got := silent(at, h); got != want {
				t.Fatalf("%s: silent for %s, want %s", what, got, want)
			}
		}
		_, release, reason := g.Admit()
		if reason != "" {
			t.Fatal(reason)
		}
		step(0, 790, 0, "an open gate")
		step(time.Minute, 800, 0, "closed at 800, 700 without the request's 100: the first sample")
		step(3*time.Minute, 799, 0, "closed, 699 without the request's 100: it opens once the request ends")
		release()
		step(4*time.Minute, 750, 0, "closed, nothing admitted: the first sample")
		step(9*time.Minute, 700, 5*time.Minute, "still closed at the low-water mark")
		step(10*time.Minute, 699, 0, "open again")
		step(11*time.Minute, 790, 0, "open below the high-water mark")
		step(12*time.Minute, 900, 0, "closed again: the time counts from here")
		step(13*time.Minute, 900, time.Minute, "closed for a minute")
	})

	t.Run("R-ARCH-005 the memory slots bound the requests of every endpoint together: beyond them a request gets 503 server_busy with Retry-After 1 and the reason is counted", func(t *testing.T) {
		g := NewMemoryGuard(MemoryGuardConfig{Limit: 10 << 20, RequestBytes: 4 << 20, Read: func() (uint64, uint64) { return 0, 0 }})
		if g.Slots() != 2 {
			t.Fatalf("slots = %d", g.Slots())
		}
		started, release := make(chan struct{}, 2), make(chan struct{})
		slow := func(w http.ResponseWriter, r *http.Request) {
			started <- struct{}{}
			<-release
		}
		var mu sync.Mutex
		shed := map[string]int{}
		chain := func() http.Handler {
			return Chain{Router: newTestRouter("GET /slow", slow), MaxInFlight: 10, Memory: g, OnShed: func(r string) {
				mu.Lock()
				shed[r]++
				mu.Unlock()
			}}.Handler()
		}
		a, b := chain(), chain() // two endpoints of one replica
		var wg sync.WaitGroup
		for _, h := range []http.Handler{a, b} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/slow", nil))
			}()
		}
		<-started
		<-started
		w := httptest.NewRecorder()
		a.ServeHTTP(w, httptest.NewRequest("GET", "/slow", nil))
		if w.Code != 503 || w.Header().Get("Retry-After") != "1" || problemOf(t, w).Code != "server_busy" {
			t.Fatalf("status %d, Retry-After %q, body %s", w.Code, w.Header().Get("Retry-After"), w.Body)
		}
		if shed[ShedMemorySlots] != 1 || len(shed) != 1 {
			t.Fatalf("shed = %v", shed)
		}
		close(release)
		wg.Wait()
		w = httptest.NewRecorder()
		router := newTestRouter("GET /fast", func(http.ResponseWriter, *http.Request) {})
		Chain{Router: router, Memory: g}.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/fast", nil))
		if w.Code != 200 {
			t.Fatalf("slots not released: %d", w.Code)
		}
	})

	t.Run("R-ARCH-005 the endpoint's max_in_flight is asked first and counted as in_flight", func(t *testing.T) {
		g := NewMemoryGuard(MemoryGuardConfig{Limit: 100 << 20, RequestBytes: 1 << 20, Read: func() (uint64, uint64) { return 0, 0 }})
		started, release := make(chan struct{}), make(chan struct{})
		var reasons []string
		h := Chain{Router: newTestRouter("GET /slow", func(http.ResponseWriter, *http.Request) {
			close(started)
			<-release
		}), MaxInFlight: 1, Memory: g, OnShed: func(r string) { reasons = append(reasons, r) }}.Handler()
		done := make(chan struct{})
		go func() {
			defer close(done)
			h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/slow", nil))
		}()
		<-started
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/slow", nil))
		close(release)
		<-done
		if w.Code != 503 || len(reasons) != 1 || reasons[0] != ShedInFlight {
			t.Fatalf("status %d, reasons %v", w.Code, reasons)
		}
		if g.used.Load() != 0 {
			t.Fatalf("%d bytes still charged", g.used.Load())
		}
	})

	t.Run("R-ARCH-005 while the heap gate is closed a request is refused with the reason heap", func(t *testing.T) {
		g := NewMemoryGuard(MemoryGuardConfig{Limit: 1000, RequestBytes: 1, Read: func() (uint64, uint64) { return 900, 1 }})
		g.Sample()
		var reasons []string
		w := httptest.NewRecorder()
		Chain{
			Router: newTestRouter("GET /x", func(http.ResponseWriter, *http.Request) { t.Error("the handler ran") }),
			Memory: g, OnShed: func(r string) { reasons = append(reasons, r) },
		}.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/x", nil))
		if w.Code != 503 || w.Header().Get("Retry-After") != "1" || len(reasons) != 1 || reasons[0] != ShedHeap {
			t.Fatalf("status %d, reasons %v", w.Code, reasons)
		}
	})

	t.Run("R-ARCH-005 a gate closed without a GC cycle for a second runs one, so it opens once the load is gone", func(t *testing.T) {
		heap, cycles, collected := uint64(900), uint64(7), 0
		g := NewMemoryGuard(MemoryGuardConfig{Limit: 1000, RequestBytes: 1, Read: func() (uint64, uint64) { return heap, cycles }})
		clock := time.Unix(0, 0)
		g.now = func() time.Time { return clock }
		g.collect = func() { collected++; cycles++; heap = 100 }
		g.Sample()
		if _, _, r := g.Admit(); r != ShedHeap {
			t.Fatalf("reason %q, want heap", r)
		}
		clock = clock.Add(memoryRecheck / 2)
		g.Sample()
		if collected != 0 {
			t.Fatal("a GC ran before the recheck interval")
		}
		clock = clock.Add(memoryRecheck / 2)
		g.Sample()
		if collected != 1 {
			t.Fatalf("%d GC runs, want 1", collected)
		}
		_, release, r := g.Admit()
		if r != "" {
			t.Fatalf("the gate stayed closed after the GC showed the heap free: %q", r)
		}
		release()
		clock = clock.Add(10 * memoryRecheck)
		g.Sample()
		if collected != 1 {
			t.Fatal("an open gate ran a GC")
		}
	})

	t.Run("R-ARCH-005 the kernel gate closes at 80 % of the kernel's share, stays closed above 70 % and opens below it, whatever the heap and the charges say", func(t *testing.T) {
		// The forced reproduction of Q-ARCH-500: 860 downloads whose clients stopped reading held 383 MiB of send queues
		// (sock) beside 619 MiB of Go memory, the container was OOM-killed at 1 GiB, and the heap gate and the slots
		// never refused: the live heap stayed below its mark and the charges below the slots.
		var kern atomic.Int64
		type change struct {
			gate   string
			closed bool
			bytes  uint64
		}
		var changes []change
		var readErr error
		g := NewMemoryGuard(MemoryGuardConfig{
			Limit: 1000, RequestBytes: 1, Read: func() (uint64, uint64) { return 100, 1 },
			Kernel:       func() (int64, error) { return kern.Load(), readErr },
			KernelBudget: 200,
			OnChange:     func(gate string, closed bool, n uint64) { changes = append(changes, change{gate, closed, n}) },
		})
		steps := []struct {
			kernel int64
			err    error
			reason string
		}{
			{0, nil, ""},
			{159, nil, ""},
			{160, nil, ShedKernel}, // 80 % of the 200 bytes the Go limit leaves
			{150, nil, ShedKernel},
			{999, errors.New("memory.stat vanished"), ShedKernel}, // a failed reading keeps the state
			{140, nil, ShedKernel},
			{139, nil, ""}, // below 70 %
			{0, errors.New("memory.stat vanished"), ""},
		}
		for _, s := range steps {
			kern.Store(s.kernel)
			readErr = s.err
			g.Sample()
			_, release, reason := g.Admit()
			if reason != s.reason {
				t.Fatalf("kernel %d (err %v): reason %q, want %q", s.kernel, s.err, reason, s.reason)
			}
			if release != nil {
				release()
			}
		}
		want := []change{{ShedKernel, true, 160}, {ShedKernel, false, 139}}
		if len(changes) != len(want) || changes[0] != want[0] || changes[1] != want[1] {
			t.Fatalf("OnChange calls %v, want %v", changes, want)
		}
	})

	t.Run("R-ARCH-005 a response is charged its send buffer against the kernel's share when it starts, beside what the kernel holds beyond the charges, and waits for room: a burst cannot overfill the share and a request that writes nothing holds none of it", func(t *testing.T) {
		// Without the charge the gate alone let 640 downloads in during the 300 ms after it opened, and their send
		// queues took the kernel's memory from 112 to 237 MiB against a mark of 123 MiB.
		var kern atomic.Int64
		g := NewMemoryGuard(MemoryGuardConfig{
			Limit: 1000, RequestBytes: 1, Read: func() (uint64, uint64) { return 0, 1 },
			Kernel: func() (int64, error) { return kern.Load(), nil }, KernelBudget: 1000, KernelRequestBytes: 100,
		})
		g.Sample()
		if g.Writers() != 8 || g.Slots() != 800 {
			t.Fatalf("writers %d, slots %d: want 0.8 × 1000 / 100 = 8 writers and the Go slots unchanged", g.Writers(), g.Slots())
		}
		release := make(chan struct{})
		wrote := make(chan struct{}, 32)
		var waits sync.WaitGroup
		router := NewClientRouter()
		router.HandleFunc("GET /w", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("x")) // the first byte takes the charge
			wrote <- struct{}{}
			<-release
		})
		router.HandleFunc("GET /db", func(http.ResponseWriter, *http.Request) {
			wrote <- struct{}{} // a request that waits for the database writes nothing
			<-release
		})
		h := Chain{Router: router, Memory: g}.Handler()
		serve := func(path string) {
			waits.Add(1)
			go func() {
				defer waits.Done()
				h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", path, nil))
			}()
		}
		for range 8 {
			serve("/w")
			<-wrote
		}
		for range 20 {
			serve("/db")
			<-wrote
		}
		if got := g.kernUsed.Load(); got != 800 {
			t.Fatalf("kernel charges %d with 8 responses and 20 requests that wrote nothing, want 800: only a started response is charged", got)
		}
		serve("/w") // the ninth response: admitted, its first byte waits for room
		select {
		case <-wrote:
			t.Fatal("a ninth response wrote although the kernel's share holds eight")
		case <-time.After(100 * time.Millisecond):
		}
		kern.Store(0)
		g.Sample()
		close(release) // the eight end and give their charges back: the ninth writes
		select {
		case <-wrote:
		case <-time.After(5 * time.Second):
			t.Fatal("the waiting response did not write after the charges came back")
		}
		waits.Wait()
		if got := g.kernUsed.Load(); got != 0 {
			t.Fatalf("kernel charges %d after every request ended", got)
		}
		kern.Store(300) // finished responses whose bytes the clients have not read yet: no charge holds them
		g.Sample()
		if g.Writers() != 5 {
			t.Fatalf("writers %d, want (800 - 300 held beyond the charges) / 100 = 5", g.Writers())
		}
	})

	t.Run("R-ARCH-005 a response that waits for kernel room and whose request ends writes nothing and holds no charge", func(t *testing.T) {
		g := NewMemoryGuard(MemoryGuardConfig{
			Limit: 1 << 40, RequestBytes: 1, Read: func() (uint64, uint64) { return 0, 1 },
			Kernel: func() (int64, error) { return 0, nil }, KernelBudget: 125, KernelRequestBytes: 100,
		})
		g.Sample()
		first, _, _ := g.Admit()
		if err := first.waitKernel(t.Context()); err != nil {
			t.Fatal(err)
		}
		second, release, _ := g.Admit()
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() { done <- second.waitKernel(ctx) }()
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Fatalf("err %v, want the request's end", err)
		}
		release()
		if got := g.kernUsed.Load(); got != 100 {
			t.Fatalf("kernel charges %d, want the first response's 100 only", got)
		}
	})

	t.Run("R-ARCH-005 without a reader or a share for the kernel there is no kernel gate", func(t *testing.T) {
		for _, c := range []MemoryGuardConfig{
			{Limit: 1000, RequestBytes: 1, Read: func() (uint64, uint64) { return 0, 1 }},
			{Limit: 1000, RequestBytes: 1, Read: func() (uint64, uint64) { return 0, 1 }, Kernel: func() (int64, error) { return 1 << 40, nil }},
		} {
			g := NewMemoryGuard(c)
			g.Sample()
			_, release, reason := g.Admit()
			if reason != "" {
				t.Fatalf("refused with %q", reason)
			}
			release()
		}
	})

	t.Run("R-ARCH-005 the heap read from runtime/metrics is the live heap plus the stacks, with the GC cycles", func(t *testing.T) {
		runtime.GC()
		if heap, cycles := readHeap(); heap == 0 || cycles == 0 {
			t.Fatalf("runtime/metrics gave heap %d after %d cycles", heap, cycles)
		}
	})
}
