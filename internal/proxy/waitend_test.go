package proxy

import (
	"context"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	dto "github.com/prometheus/client_model/go"

	"github.com/guided-traffic/quader/internal/cluster/kv"
)

// endingFlights is the flight lock of a replica whose flight another replica holds. The wait for that holder ends without its outcome,
// with end; before it does, the holder does stores and releases the flight, as one does whose fetch ends in the same moment.
type endingFlights struct {
	kv.FlightLock
	end    error
	stores func()
}

func (endingFlights) Acquire(context.Context, kv.FlightKey) (*kv.FlightHold, bool, error) {
	return nil, false, nil
}

func (f endingFlights) Wait(context.Context, kv.FlightKey) (kv.Outcome, error) {
	f.stores()
	return "", f.end
}

func (endingFlights) HeldInBackground(context.Context, kv.FlightKey) (bool, error) { return false, nil }

func (endingFlights) Watched(context.Context, kv.FlightKey) (bool, error) { return false, nil }

// R-REPO-026 step 4: a wait for another replica's fetch that ends without its outcome (the bound proxy.fetch_wait_timeout_seconds is
// over, or Valkey gave the call up) fetches without the lock only when the holder left nothing to answer with. The holder may have ended
// its fetch and released the flight in that moment, and its lock then says no more than that nobody holds it. Unit tier, milliseconds;
// the stand-in for what the holder stored is a negative entry, which the same checks read. Bodies of 1 KiB.
func TestR_REPO_026_AWaitThatEndsAsTheHolderStoresFetchesNothing(t *testing.T) {
	for _, c := range []struct {
		name   string
		end    error
		reason string
		drain  bool
	}{
		{"the wait bound ends", context.DeadlineExceeded, bypassWaitTimeout, false},
		{"Valkey gives the wait up", kv.ErrUnavailable, bypassValkey, false},
		{"the wait bound ends on a draining replica", context.DeadlineExceeded, bypassWaitTimeout, true},
	} {
		t.Run("R-REPO-026 "+c.name, func(t *testing.T) {
			var gets atomic.Int64
			w := newLargeWorld(t, func(rw http.ResponseWriter, _ *http.Request) {
				gets.Add(1)
				_, _ = rw.Write(bodyOf(1 << 10))
			})
			if c.drain {
				w.e.Drain(context.Background())
			}
			bypassed := func() float64 {
				var m dto.Metric
				if err := w.e.m.bypass.WithLabelValues(c.reason).Write(&m); err != nil {
					t.Fatal(err)
				}
				return m.GetCounter().GetValue()
			}
			ask := func(path string, stores func()) flightResult {
				w.e.o.Flights = endingFlights{end: c.end, stores: stores}
				_, answers := w.client(w.artifact(path))
				return within(t, "the client's answer", 5*time.Second, answers)
			}

			res := ask("stored", func() {
				if err := w.e.neg.record(context.Background(), w.rem, "stored", "", http.StatusNotFound, w.e.now()); err != nil {
					t.Error(err)
				}
			})
			if n := gets.Load(); !res.negative || n != 0 || bypassed() != 0 {
				t.Errorf("the holder left its answer: %+v, the upstream was asked %d times and %v fetches ran without the lock, want none", res, n, bypassed())
			}
			gets.Store(0)
			if res := ask("missing", func() {}); !res.stored || gets.Load() != 1 || bypassed() != 1 {
				t.Errorf("the holder left nothing: %+v, the upstream was asked %d times, %v fetches without the lock, want its own fetch", res, gets.Load(), bypassed())
			}
		})
	}
}
