package proxy

import (
	"bytes"
	"context"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
)

// nothingStored is a transaction runner whose reads find no cache entry: the flight goes on to fetch.
type nothingStored struct{}

func (nothingStored) InTx(context.Context, func(meta.Tx) error) error { return nil }

// panickingAdapter stands for a format's code that panics on what an upstream sent: the first adapter call of a fetch panics.
type panickingAdapter struct{ Adapter }

func (panickingAdapter) DiscoveryDocument() (string, string, bool) {
	panic("a format's fill code panicked on an upstream's bytes")
}

// panicEngine is an engine whose store finds nothing, so that a request fetches, and whose log the test reads.
func panicEngine(t *testing.T) (*Engine, *bytes.Buffer) {
	var buf bytes.Buffer
	return &Engine{
		o:       Options{Runner: nothingStored{}, Flights: kv.NewFlightLock(nil, kv.FlightLockOptions{})},
		log:     slog.New(slog.NewTextHandler(&lockedWriter{w: &buf}, nil)),
		m:       newMetrics(nil),
		neg:     &negatives{},
		flights: map[string]*flight{},
		base:    t.Context(),
	}, &buf
}

// lockedWriter serialises the log's writes: the flight logs on its own goroutine.
type lockedWriter struct {
	mu sync.Mutex
	w  *bytes.Buffer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

func wantInternal(t *testing.T, err error) {
	t.Helper()
	e, ok := errs.As(err)
	if !ok || e.Kind != errs.Internal || e.Code != errs.CodeInternal {
		t.Fatalf("the flight's error is %v, want the internal error a handler's panic answers", err)
	}
}

// R-ARCH-028: the flight runs in a goroutine of its own, outside the recovery of the format route and of the chain. A panic of the
// format's code under it ends the flight with the internal error (500) that the leader and every waiter answer, logged with its
// stack, and the flight is released; the process goes on. Unit tier, milliseconds, no data: an adapter whose first call panics.
func TestR_ARCH_028_APanicUnderARemotesFetchEndsTheFlightNotTheReplica(t *testing.T) {
	t.Run("R-ARCH-028 runFlight contains the panic, ends the flight with the internal error and releases its key", func(t *testing.T) {
		e, logs := panicEngine(t)
		var key string
		given := 0 // how often the flight gave its memory back while its waiters still waited
		e.o.Detach = func(ctx context.Context) (context.Context, func()) {
			return ctx, func() {
				if e.flights[key] != nil {
					given++
				}
			}
		}
		rq := Request{Remote: Remote{id: 1}, Path: "pkg/a", Kind: Metadata, Adapter: panickingAdapter{}}
		f := rq.Remote.flightKey(rq.Path, rq.Variant)
		key = f.String()
		fl, leader := e.joinOrLead(key, Request{})
		if !leader {
			t.Fatal("the first request does not lead the flight")
		}
		e.runFlight(t.Context(), f, key, fl, rq, &reqState{}) // a panic escaping here fails the test
		select {
		case <-fl.done:
		default:
			t.Fatal("the flight did not end")
		}
		wantInternal(t, fl.res.err)
		if given == 0 {
			t.Error("the flight kept the memory its panicked read had charged (Options.Detach)")
		}
		if len(e.flights) != 0 {
			t.Errorf("the flight's key is still held: %v", e.flights)
		}
		if out := logs.String(); !strings.Contains(out, "panic in a remote's fetch") || !strings.Contains(out, "stack=") {
			t.Errorf("the panic is not logged with its stack:\n%s", out)
		}
	})
	t.Run("R-ARCH-028 the leader and a request that joined its flight both answer the internal error", func(t *testing.T) {
		e, _ := panicEngine(t)
		release := make(chan struct{})
		rq := Request{Remote: Remote{id: 1}, Path: "pkg/b", Kind: Metadata, Adapter: heldPanic{release: release}}
		key := rq.Remote.flightKey(rq.Path, rq.Variant).String()
		var wg sync.WaitGroup
		results := make([]flightResult, 2)
		start := func(i int) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				results[i], _ = e.collapse(t.Context(), rq, &reqState{})
			}()
		}
		start(0)
		waitFor(t, func() bool { e.fmu.Lock(); defer e.fmu.Unlock(); return e.flights[key] != nil })
		start(1)
		waitFor(t, func() bool { e.fmu.Lock(); defer e.fmu.Unlock(); return e.flights[key].joined.Load() == 1 })
		close(release)
		wg.Wait()
		for _, r := range results {
			wantInternal(t, r.err)
		}
	})
}

// R-ARCH-033: a hold the flight took is given back on every way out of lead, a panic of the re-check under it included. Left
// behind, its extension would renew the lock until the Valkey client closes, and every later fetch of the item would wait for a
// holder that never finishes. Unit tier, milliseconds, no data: a lock that grants every Acquire and a store that panics once the
// flight holds it. That Release deletes the key and stops the extension is the lock's own test (internal/cluster/kv).
func TestR_ARCH_033_APanicUnderTheFlightLockGivesTheHoldBack(t *testing.T) {
	e, logs := panicEngine(t)
	lock := &grantingFlights{hold: new(kv.FlightHold)}
	e.o.Flights = lock
	e.o.Runner = panicsUnderLock{locked: &lock.acquired}
	var released []kv.Outcome
	e.releaseHold = func(h *kv.FlightHold, o kv.Outcome) {
		if h != lock.hold {
			t.Errorf("released a hold the lock did not grant")
		}
		released = append(released, o)
	}
	rq := Request{Remote: Remote{id: 1}, Path: "pkg/c", Kind: Metadata, Adapter: panickingAdapter{}}
	f := rq.Remote.flightKey(rq.Path, rq.Variant)
	key := f.String()
	fl, _ := e.joinOrLead(key, Request{})
	e.runFlight(t.Context(), f, key, fl, rq, &reqState{}) // a panic escaping here fails the test
	wantInternal(t, fl.res.err)
	if !strings.Contains(logs.String(), "the re-check under the flight lock panicked") {
		t.Fatalf("the flight did not end on the re-check's panic:\n%s", logs.String())
	}
	if !slices.Equal(released, []kv.Outcome{kv.OutcomeFailed}) {
		t.Fatalf("releases = %v, want the hold given back once, failed", released)
	}
}

// grantingFlights grants every Acquire with its one hold, which no Valkey stands behind: the engine's releaseHold takes it back.
type grantingFlights struct {
	kv.FlightLock
	hold     *kv.FlightHold
	acquired atomic.Bool
}

func (g *grantingFlights) Acquire(context.Context, kv.FlightKey) (*kv.FlightHold, bool, error) {
	g.acquired.Store(true)
	return g.hold, true, nil
}

// panicsUnderLock is a store that finds nothing until the flight holds its lock, and then panics, as a fault of the re-check would.
type panicsUnderLock struct{ locked *atomic.Bool }

func (p panicsUnderLock) InTx(context.Context, func(meta.Tx) error) error {
	if p.locked.Load() {
		panic("the re-check under the flight lock panicked")
	}
	return nil
}

// heldPanic panics in the fetch once release is closed, so that a second request can join the flight first.
type heldPanic struct {
	Adapter
	release chan struct{}
}

func (h heldPanic) DiscoveryDocument() (string, string, bool) {
	<-h.release
	panic("a format's fill code panicked on an upstream's bytes")
}

// waitFor polls cond for up to five seconds.
func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("the condition did not hold within five seconds")
		}
		time.Sleep(time.Millisecond)
	}
}

// R-ARCH-028, R-REPO-026: a timer of the engine runs what looks at a fetch or a wait on a goroutine nothing recovers: a panic there is
// logged and ends that look alone. Unit tier, milliseconds, no data.
func TestR_ARCH_028_APanicInATimerOfTheEngineEndsItsLookAlone(t *testing.T) {
	e, _ := panicEngine(t)
	lines := make(logLines, 1)
	e.log = slog.New(slog.NewTextHandler(lines, nil))
	e.timer(time.Microsecond, func() { panic("a defect of the look") })
	if line := <-lines; !strings.Contains(line, "a defect of the look") || !strings.Contains(line, "stack=") {
		t.Fatalf("logged %q, want the panic with its stack", line)
	}
}

// logLines gives each line of a log to the test that waits for it.
type logLines chan string

func (l logLines) Write(p []byte) (int, error) { l <- string(p); return len(p), nil }
