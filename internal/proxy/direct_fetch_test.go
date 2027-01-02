package proxy

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// directWorld is a [largeWorld] whose upstream answers a GET once held is closed, with a client's request that has waited for as many fetches
// as it may and fetches outside any flight.
type directWorld struct {
	*largeWorld
	gets atomic.Int64
	held chan struct{}
	let  func()
}

func newDirectWorld(t *testing.T) *directWorld {
	t.Helper()
	w := &directWorld{held: make(chan struct{})}
	w.let = sync.OnceFunc(func() { close(w.held) })
	w.largeWorld = newLargeWorld(t, func(rw http.ResponseWriter, r *http.Request) {
		w.gets.Add(1)
		select {
		case <-w.held:
			_, _ = rw.Write([]byte("bytes"))
		case <-r.Context().Done():
		}
	})
	t.Cleanup(w.let) // before the server's Close, which waits for its handlers
	w.rem.Settings.Limits.MaxConcurrentFetches = 1
	return w
}

// asks starts a request for the file under ctx that is past [maxRounds] flights, each of which left nothing to read. Its result is how its
// wait ended.
func (w *directWorld) asks(t *testing.T, ctx context.Context, refresh time.Duration) <-chan waitEnd {
	t.Helper()
	const path = "pkg/a.tgz"
	key := w.rem.flightKey(path, "").String()
	lead := func() *flight {
		w.e.fmu.Lock()
		delete(w.e.flights, key)
		w.e.fmu.Unlock()
		fl, _ := w.e.joinOrLead(key, Request{})
		return fl
	}
	fl := lead()
	ended := make(chan waitEnd, 1)
	go func() {
		_, end := w.e.collapse(ctx, w.artifact(path), &reqState{role: roleLeader, refresh: refresh})
		ended <- end
	}()
	for range maxRounds {
		w.joinedBy(t, path, 1)
		next := lead()
		fl.res = flightResult{own: errors.New("the outcome of another request")}
		w.e.endFlight(key, fl)
		fl = next
	}
	w.e.endFlight(key, fl)
	return ended
}

// R-REPO-026: a request that fetches outside any flight waits for its fetch as it does for a flight's: its handler returns when its client
// has gone or its refresh bound ends, and the fetch that holds its slot goes on and stores the file; one that waits for its slot gives its
// place up. Unit tier, a loopback upstream, about 0.3 s, bodies of bytes.
func TestR_REPO_026_ARequestLeavesItsFetchOutsideAnyFlight(t *testing.T) {
	stored := func(w *directWorld) func() bool {
		return func() bool { _, ok := w.items.committed.Load("pkg/a.tgz"); return ok }
	}
	t.Run("its client has gone", func(t *testing.T) {
		w := newDirectWorld(t)
		ctx, leave := context.WithCancel(context.Background())
		defer leave()
		ended := w.asks(t, ctx, 0)
		waitFor(t, func() bool { return w.gets.Load() == 1 })
		leave()
		if end := within(t, "the handler's return", 2*time.Second, ended); end != endGone {
			t.Errorf("the wait ended with %v, want the client's leaving", end)
		}
		w.let()
		waitFor(t, stored(w))
	})
	t.Run("its refresh bound ends", func(t *testing.T) {
		w := newDirectWorld(t)
		ended := w.asks(t, context.Background(), 200*time.Millisecond)
		if end := within(t, "the end of the refresh bound", 2*time.Second, ended); end != endTimeout {
			t.Errorf("the wait ended with %v, want the refresh bound", end)
		}
		w.let()
		waitFor(t, stored(w))
	})
	t.Run("its client has gone before the fetch holds its slot", func(t *testing.T) {
		w := newDirectWorld(t)
		busy, _, err := w.e.slots.acquire(context.Background(), w.rem.id, 1, time.Second)
		if err != nil {
			t.Fatal(err)
		}
		defer busy.release()
		ctx, leave := context.WithCancel(context.Background())
		defer leave()
		ended := w.asks(t, ctx, 0)
		waitFor(t, func() bool { return w.e.direct.Load() == 1 })
		leave()
		if end := within(t, "the handler's return", 2*time.Second, ended); end != endGone {
			t.Errorf("the wait ended with %v, want the client's leaving", end)
		}
		waitFor(t, func() bool { return w.e.direct.Load() == 0 })
		if n := w.gets.Load(); n != 0 {
			t.Errorf("the upstream saw %d GETs, want none", n)
		}
	})
	t.Run("the shutdown waits for the fetch its client left", func(t *testing.T) {
		w := newDirectWorld(t)
		ctx, leave := context.WithCancel(context.Background())
		defer leave()
		ended := w.asks(t, ctx, 0)
		waitFor(t, func() bool { return w.gets.Load() == 1 })
		leave()
		within(t, "the handler's return", 2*time.Second, ended)
		bound, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		w.e.Quiesce(bound)
		if n := w.e.direct.Load(); n != 0 || bound.Err() != nil {
			t.Errorf("%d fetches run after the shutdown's wait (%v)", n, bound.Err())
		}
	})
}
