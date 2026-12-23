package proxy

import (
	"context"
	"errors"
	"io"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
)

// chargingAdapter is a format whose read of a fetched document asks for work memory first: prepare is its PrepareFill.
type chargingAdapter struct {
	quietAdapter
	prepare func(ctx context.Context) error
}

func (chargingAdapter) UpstreamRequest(ctx context.Context, b UpstreamBase, path, _ string) (*http.Request, error) {
	return http.NewRequestWithContext(ctx, http.MethodGet, b.URL.String()+path, nil)
}

func (chargingAdapter) AcceptResponse(string, *http.Response) error { return nil }

func (a chargingAdapter) PrepareFill(ctx context.Context, _, _ string, _ io.ReaderAt, _ int64) (Prepared, error) {
	return Prepared{}, a.prepare(ctx)
}

// noRoom is the memory guard's refusal of a charge (httpserver.Ticket.ChargeWork).
func noRoom() error {
	return errs.E(errs.Unavailable, errs.CodeServerBusy, "The replica is at the limit of what its memory holds; retry.", errs.WithRetryAfter(time.Second))
}

// R-ARCH-005: a fill whose read of the fetched document finds no room in the replica's memory is Quader's own refusal: the client reads
// 503 server_busy with Retry-After, it is recorded as no failed download of the upstream and moves no circuit, a stored copy answers
// in its place, and a background request is told to wait and asks again. Unit tier, a loopback upstream, documents of two bytes,
// milliseconds.
func TestR_ARCH_005_AFillWithoutRoomInTheMemoryIsNoFailureOfTheUpstream(t *testing.T) {
	upstream := func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("{}")) }
	document := func(w *largeWorld, prepare func(context.Context) error) Request {
		return Request{Remote: w.rem, Path: "index", Kind: Metadata, Adapter: chargingAdapter{prepare: prepare}, Populate: mayPopulate{}}
	}

	t.Run("a client reads 503 server_busy, and neither a failed download nor the circuit counts it", func(t *testing.T) {
		w := newLargeWorld(t, upstream)
		rec := &recordedFailures{}
		w.e.o.ClientFailures = rec
		var before atomic.Int64
		_, err := w.e.Metadata(context.Background(), document(w, func(context.Context) error {
			before.Store(w.runner.n.Load())
			return noRoom()
		}))
		ee, ok := errs.As(err)
		if !ok || ee.Code != errs.CodeServerBusy || ee.Status() != http.StatusServiceUnavailable || ee.RetryAfter != time.Second {
			t.Fatalf("the client got %v, want 503 server_busy with Retry-After: 1", err)
		}
		if len(rec.got) != 0 {
			t.Errorf("recorded as a failed download: %+v", rec.got)
		}
		if n := w.runner.n.Load(); n != before.Load() {
			t.Errorf("%d transactions after the refusal, want none: the circuit counts it", n-before.Load())
		}
	})

	t.Run("a stored copy answers in place of the refusal", func(t *testing.T) {
		w := newLargeWorld(t, upstream)
		held := heldCopy{found: true, doc: func(cs CacheStatus) *Document { return &Document{Status: cs} }}
		d, err := w.e.metadataAnswer(context.Background(), document(w, nil), &reqState{}, held, flightResult{err: noRoom()}, endDone)
		if err != nil || !d.Status.Stale {
			t.Fatalf("the client got %+v, %v, want the stale copy", d, err)
		}
	})

	t.Run("a background request waits and asks again", func(t *testing.T) {
		w := newLargeWorld(t, upstream)
		rq := document(w, func(context.Context) error { return noRoom() })
		rq.Priority, rq.Ceiling = PriorityBackground, 1
		_, err := w.e.Metadata(context.Background(), rq)
		var wait *BackgroundWait
		if !errors.As(err, &wait) || wait.After != 5*time.Second {
			t.Fatalf("the pass got %v, want a wait of 5 s", err)
		}
	})

	t.Run("the shutdown that ends the wait for room is no failed download either", func(t *testing.T) {
		w := newLargeWorld(t, upstream)
		rec := &recordedFailures{}
		w.e.o.ClientFailures = rec
		_, err := w.e.Metadata(context.Background(), document(w, func(ctx context.Context) error {
			w.e.cancel()
			<-ctx.Done()
			return ctx.Err()
		}))
		if ee, ok := errs.As(err); !ok || ee.Code != errs.CodeShuttingDown {
			t.Errorf("the client got %v, want %s", err, errs.CodeShuttingDown)
		}
		if len(rec.got) != 0 {
			t.Errorf("recorded as a failed download: %+v", rec.got)
		}
	})
}
