package proxy

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/cluster"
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
		o:       Options{Runner: nothingStored{}, Flights: cluster.NewFlightLock(nil, cluster.FlightLockOptions{})},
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
		rq := Request{Remote: Remote{id: 1}, Path: "pkg/a", Kind: Metadata, Adapter: panickingAdapter{}}
		f := cluster.NewFlightKey(1, rq.Path, rq.Variant)
		key := f.String()
		fl, leader := e.joinOrLead(key)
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
		key := cluster.NewFlightKey(1, rq.Path, rq.Variant).String()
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
