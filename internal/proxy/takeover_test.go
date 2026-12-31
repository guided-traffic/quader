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

	dto "github.com/prometheus/client_model/go"

	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/errs"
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

func (heldFlights) Marks(context.Context, kv.FlightKey) (kv.Marks, error) {
	return kv.Marks{Background: true}, nil
}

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
		clients := &Engine{o: Options{Signals: bus, Flights: heldFlights{}, Now: clk.now}, slots: newSlots(64, nil), throttled: map[string]time.Time{}}
		f, st := w.rem.flightKey("trickle-a", ""), &reqState{stream: &stream{}, reader: &taker{}}
		rq := w.artifact("trickle-a")
		rq.Arriving = &ArrivingAnswer{}
		clients.raiseTakeover(t.Context(), f, rq, st)
		clients.raiseTakeover(t.Context(), f, rq, st) // a second round within the second raises nothing
		bgRq := w.artifact("trickle-a")
		bgRq.Priority = PriorityBackground
		clients.raiseTakeover(t.Context(), f, bgRq, st) // a background request takes nothing over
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

		// A key of no flight of this process does nothing, nor does a batch that names none.
		w.e.onTakeover([]string{w.rem.flightKey("elsewhere", "").String(), "not a key"}, false)
		if preempted(beside.ctx) {
			t.Fatal("a key of another flight pre-empted the fetch")
		}
		w.e.onTakeover(nil, true)
		if preempted(beside.ctx) {
			t.Fatal("a batch that names no flight pre-empted the fetch")
		}
	})
}

// takingFlights is a flight lock whose background acquisition is on its way until its caller leaves, and then answers the caller's
// error, as kv.FlightLock does once it gave back the key its SET took (Q-REPO-618). A client's Acquire finds Valkey unavailable.
type takingFlights struct {
	kv.FlightLock
	taking chan struct{}
}

func (f takingFlights) AcquireBackground(ctx context.Context, _ kv.FlightKey) (*kv.FlightHold, bool, error) {
	close(f.taking)
	<-ctx.Done()
	return nil, false, ctx.Err()
}

// A client's request that pre-empts a background fetch while it takes the flight lock (R-REPO-078 rule 1, Q-REPO-618): the pre-empted
// flight stops there, fetches nothing and counts no bypass of the lock, since Valkey did not fail; the client fetches for itself. Before,
// the flight read the error as an unavailable Valkey, logged that it fetched without the lock and counted
// quader_flight_lock_bypass_total{reason="valkey_unavailable"}. Bodies of 1 KiB, a few milliseconds.
func TestR_REPO_078_AFetchPreemptedWhileItTakesTheLockStopsThere(t *testing.T) {
	var gets atomic.Int64
	w := newLargeWorld(t, func(rw http.ResponseWriter, _ *http.Request) {
		gets.Add(1)
		_, _ = rw.Write(bodyOf(1 << 10))
	})
	fl := takingFlights{FlightLock: w.e.o.Flights, taking: make(chan struct{})}
	w.e.o.Flights = fl
	ended, results := w.background(t, "layer")
	within(t, "the background fetch taking the lock", 2*time.Second, fl.taking)
	_, answers := w.client(w.artifact("layer"))
	if sctx := within(t, "the background request's end", 2*time.Second, ended); !errors.Is(context.Cause(sctx), ErrPreempted) {
		t.Fatalf("the background request ended with %v, want a pre-emption", context.Cause(sctx))
	}
	if res := within(t, "the background request's result", 2*time.Second, results); res.usable() {
		t.Fatalf("the background request's result: %+v, want none: it was pre-empted", res)
	}
	if res := within(t, "the client's answer", 5*time.Second, answers); !res.stored {
		t.Fatalf("the client's fetch: %+v", res)
	}
	if n := gets.Load(); n != 1 {
		t.Fatalf("the upstream was asked %d times, want once: by the client alone", n)
	}
	var m dto.Metric
	if err := w.e.m.bypass.WithLabelValues(bypassValkey).Write(&m); err != nil || m.GetCounter().GetValue() != 1 {
		t.Fatalf("quader_flight_lock_bypass_total{reason=valkey_unavailable} = %v (%v), want 1: the client's own fetch, not the pre-empted one",
			m.GetCounter().GetValue(), err)
	}
}

// endingAdapter is the format of a background fetch whose run ends while its answer is checked: it says that the check began, waits for
// the end of the fetch's context, says so, and goes on once held is closed.
type endingAdapter struct {
	sharingAdapter
	checking, ended chan<- struct{}
	held            <-chan struct{}
}

func (a endingAdapter) AcceptResponse(_ string, resp *http.Response) error {
	close(a.checking)
	<-resp.Request.Context().Done()
	close(a.ended)
	<-a.held
	return nil
}

// R-REPO-078 rule 1: a client that joins a background download whose run has ended, before that download is over, gets the file by a fetch
// of its own, and not the end of the run. The adapter holds the download in between. A file of 80 KiB asked for twice, milliseconds.
func TestR_REPO_078_AClientThatJoinsADownloadAsItsRunEndsFetchesForItself(t *testing.T) {
	var gets atomic.Int64
	w := newLargeWorld(t, func(rw http.ResponseWriter, _ *http.Request) {
		gets.Add(1)
		rw.Header().Set("Content-Length", strconv.Itoa(80<<10))
		_, _ = rw.Write(bodyOf(80 << 10))
	})
	run, end := context.WithCancel(context.Background())
	defer end()
	checking, ended, held := make(chan struct{}), make(chan struct{}), make(chan struct{})
	rq := w.artifact("file")
	rq.Priority, rq.Ceiling, rq.Adapter = PriorityBackground, 1, endingAdapter{checking: checking, ended: ended, held: held}
	rq, sctx, release, err := w.e.holdBackground(run, rq)
	if err != nil {
		t.Fatal(err)
	}
	background := make(chan waitEnd, 1)
	go func() {
		defer release()
		_, how := w.e.collapse(sctx, rq, &reqState{role: roleLeader})
		background <- how
	}()
	within(t, "the background fetch's answer", 5*time.Second, checking)
	end()
	within(t, "the end of the background fetch's context", 5*time.Second, ended)
	_, results := w.client(w.artifact("file"))
	w.joinedBy(t, "file", 1)
	close(held)
	if res := within(t, "the client's answer", 5*time.Second, results); !res.stored {
		t.Errorf("the client's answer: %+v, want the file", res)
	}
	if how := within(t, "the end of the background request", 5*time.Second, background); how != endGone {
		t.Errorf("the background request ended with %d, want the end of its run", how)
	}
	if n := gets.Load(); n != 2 {
		t.Errorf("the upstream was asked %d times, want 2", n)
	}
}

// The other side of it: a client that joined before the run ended is waited for, and what the upstream answered then is its answer too,
// a failure included. Bytes, milliseconds.
func TestR_REPO_078_AClientThatJoinedBeforeItsRunEndedReadsWhatTheUpstreamAnswered(t *testing.T) {
	var gets atomic.Int64
	asked, answer := make(chan struct{}), make(chan struct{})
	w := newLargeWorld(t, func(rw http.ResponseWriter, _ *http.Request) {
		gets.Add(1)
		close(asked)
		<-answer
		rw.WriteHeader(http.StatusForbidden)
	})
	bg := w.backgroundUnder(t, "file", 1)
	within(t, "the background fetch's request", 5*time.Second, asked)
	rq := w.artifact("file")
	results := make(chan flightResult, 1)
	w.e.fmu.Lock()
	fl := w.e.flights[flightKeyOf(rq)]
	w.e.fmu.Unlock()
	fl.joined.Add(1) // a client whose take-over is not what this is about
	bg.stop()
	within(t, "the end of the run", 5*time.Second, bg.ended)
	go func() {
		res, _ := w.e.collapse(context.Background(), rq, &reqState{role: roleLeader, get: true})
		results <- res
	}()
	w.joinedBy(t, "file", 2)
	close(answer)
	if res := within(t, "the client's answer", 5*time.Second, results); res.err == nil || errs.KindOf(res.err) != errs.UpstreamFailed {
		t.Errorf("the client's answer: %+v, want the upstream's refusal", res)
	}
	if n := gets.Load(); n != 1 {
		t.Errorf("the upstream was asked %d times, want once", n)
	}
}
