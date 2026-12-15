package proxy

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/cluster/kv"
)

// A client's take-over of a background fetch opens no yield window (R-REPO-055, R-REPO-078 rule 1, Q-REPO-604), at the unit tier: the
// large-file world's loopback upstream, whose first request of each path under /trickle sends 1 KiB and then holds until it is
// cancelled, and a signal bus that hands a message to every subscriber at once, as cluster.Signals hands a replica its own. Bodies of
// 80 KiB; about 0.2 s in all.

// busSignals is a signal bus of one installation: a message reaches every handler subscribed to its area, the sender's own included.
type busSignals struct {
	mu        sync.Mutex
	handlers  map[string][]cluster.SignalHandler
	published []string
}

func (b *busSignals) Publish(area, payload string) {
	b.mu.Lock()
	b.published = append(b.published, area+" "+payload)
	hs := append([]cluster.SignalHandler(nil), b.handlers[area]...)
	b.mu.Unlock()
	for _, h := range hs {
		h([]string{payload}, false)
	}
}

func (b *busSignals) Subscribe(_ context.Context, area string, h cluster.SignalHandler) (func(), error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.handlers == nil {
		b.handlers = map[string][]cluster.SignalHandler{}
	}
	b.handlers[area] = append(b.handlers[area], h)
	return func() {}, nil
}

func (b *busSignals) all() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.published...)
}

// heldBackground is a pass's request whose wait the test reads while it runs: ctx is the context it waits under, ended receives it at
// its end, and stop cancels it.
type heldBackground struct {
	ctx   context.Context
	ended chan context.Context
	stop  context.CancelFunc
}

// backgroundUnder starts a pass's request for path with a background ceiling of its own, as background does.
func (w *largeWorld) backgroundUnder(t *testing.T, path string, ceiling int) *heldBackground {
	t.Helper()
	ctx, stop := context.WithCancel(context.Background())
	t.Cleanup(stop)
	rq := w.artifact(path)
	rq.Priority, rq.Ceiling = PriorityBackground, ceiling
	rq, sctx, release, err := w.e.holdBackground(ctx, rq)
	if err != nil {
		t.Fatal(err)
	}
	h := &heldBackground{ctx: sctx, ended: make(chan context.Context, 1), stop: stop}
	go func() {
		defer release()
		_, _ = w.e.collapse(sctx, rq, &reqState{role: roleLeader})
		h.ended <- sctx
	}()
	return h
}

// startsWithin reports whether another background request of the remote takes its slot within d.
func (w *largeWorld) startsWithin(t *testing.T, d time.Duration, ceiling int) (time.Duration, bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	rq := w.artifact("other")
	rq.Priority, rq.Ceiling = PriorityBackground, ceiling
	start := time.Now()
	_, _, release, err := w.e.holdBackground(ctx, rq)
	if err != nil {
		return time.Since(start), false
	}
	release()
	return time.Since(start), true
}

// trickleWorld is a large-file world on a signal bus whose upstream trickles the first request of each path under /trickle.
func trickleWorld(t *testing.T) (*largeWorld, *busSignals, func(path string) int64) {
	t.Helper()
	const size = 80 << 10
	var mu sync.Mutex
	gets := map[string]*atomic.Int64{}
	count := func(path string) *atomic.Int64 {
		mu.Lock()
		defer mu.Unlock()
		if gets[path] == nil {
			gets[path] = &atomic.Int64{}
		}
		return gets[path]
	}
	w := newLargeWorld(t, func(rw http.ResponseWriter, r *http.Request) {
		n := count(r.URL.Path).Add(1)
		rw.Header().Set("Content-Length", strconv.Itoa(size))
		if strings.HasPrefix(r.URL.Path, "/trickle") && n == 1 {
			_, _ = rw.Write(bodyOf(1 << 10))
			rw.(http.Flusher).Flush()
			<-r.Context().Done()
			return
		}
		_, _ = rw.Write(bodyOf(size))
	})
	bus := &busSignals{}
	w.e.o.Signals = bus
	w.e.listenSignals()
	return w, bus, func(path string) int64 { return count("/" + path).Load() }
}

// heldFlights is the flight lock of a client replica that finds every flight held by a background fetch of another process.
type heldFlights struct{ kv.FlightLock }

func (heldFlights) HeldInBackground(context.Context, kv.FlightKey) (bool, error) { return true, nil }

func TestR_REPO_055_AClientsTakeOverOfABackgroundFetchOpensNoYieldWindow(t *testing.T) {
	t.Run("R-REPO-078 on the fetch's own replica the take-over raises no signal, and the remote's next background request starts at once", func(t *testing.T) {
		w, bus, gets := trickleWorld(t)
		bg := w.backgroundUnder(t, "trickle", 1) // the probe's background download of the image's layer
		waitFor(t, func() bool { return gets("trickle") == 1 })
		_, results := w.client(w.artifact("trickle")) // the probing client's own pull of the layer
		if sctx := within(t, "the background request's end", 2*time.Second, bg.ended); !errors.Is(context.Cause(sctx), ErrPreempted) {
			t.Fatalf("the background request ended with %v, want a pre-emption", context.Cause(sctx))
		}
		if res := within(t, "the client's answer", 5*time.Second, results); !res.stored {
			t.Fatalf("the client's fetch: %+v", res)
		}
		// Before Q-REPO-604 the take-over raised mirror_yield, which kept every background fetch of the remote from starting for 30 s.
		if waited, ok := w.startsWithin(t, 2*time.Second, 1); !ok || waited > time.Second {
			t.Fatalf("the remote's next background request started %v (%v) after the take-over, want at once", ok, waited)
		}
		if got := bus.all(); len(got) != 0 {
			t.Fatalf("signals %v, want none", got)
		}
	})

	t.Run("R-REPO-078 from another replica the take-over pre-empts that flight's fetch alone and opens no window", func(t *testing.T) {
		w, bus, gets := trickleWorld(t)
		taken := w.backgroundUnder(t, "trickle-a", 2)
		beside := w.backgroundUnder(t, "trickle-b", 2) // another file of the same background download
		waitFor(t, func() bool { return gets("trickle-a") == 1 && gets("trickle-b") == 1 })

		clk := newFakeClock()
		clients := &Engine{o: Options{Signals: bus, Flights: heldFlights{}, Now: clk.now}, throttled: map[string]time.Time{}}
		f := kv.NewFlightKey(w.rem.id, "trickle-a", "")
		clients.raiseTakeover(t.Context(), f, w.artifact("trickle-a"))
		clients.raiseTakeover(t.Context(), f, w.artifact("trickle-a")) // a second round within the second raises nothing
		bgRq := w.artifact("trickle-a")
		bgRq.Priority = PriorityBackground
		clients.raiseTakeover(t.Context(), f, bgRq) // a background request takes nothing over
		if got := bus.all(); len(got) != 1 || got[0] != cluster.AreaFlightTakeover+" "+f.String() {
			t.Fatalf("signals %v, want one flight_takeover with the flight's key", got)
		}

		if sctx := within(t, "the taken fetch's end", 2*time.Second, taken.ended); !errors.Is(context.Cause(sctx), ErrPreempted) {
			t.Fatalf("the taken fetch ended with %v, want a pre-emption", context.Cause(sctx))
		}
		if preempted(beside.ctx) {
			t.Fatal("the take-over of one flight pre-empted another background fetch of the remote")
		}
		if waited, ok := w.startsWithin(t, 2*time.Second, 2); !ok || waited > time.Second {
			t.Fatalf("the remote's next background request started %v (%v) after the take-over, want at once", ok, waited)
		}

		// A key of no flight of this process does nothing; a coarse batch pre-empts every background fetch of it in its exchange.
		w.e.onTakeover([]string{kv.NewFlightKey(w.rem.id, "elsewhere", "").String(), "not a key"}, false)
		if preempted(beside.ctx) {
			t.Fatal("a key of another flight pre-empted the fetch")
		}
		w.e.onTakeover(nil, true)
		if sctx := within(t, "the fetch beside's end", 2*time.Second, beside.ended); !errors.Is(context.Cause(sctx), ErrPreempted) {
			t.Fatalf("a coarse batch left the fetch beside: %v", context.Cause(sctx))
		}
	})
}
