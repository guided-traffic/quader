package proxy

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
)

// cutSwitch stands for the global offline switch of a replica (offline.Switch): On and the epoch that ends when it takes hold.
type cutSwitch struct {
	mu    sync.Mutex
	on    bool
	epoch context.Context
	end   context.CancelCauseFunc
}

func newCutSwitch() *cutSwitch {
	s := &cutSwitch{}
	s.epoch, s.end = context.WithCancelCause(context.Background())
	return s
}

func (s *cutSwitch) On() bool { s.mu.Lock(); defer s.mu.Unlock(); return s.on }

func (s *cutSwitch) Cut() context.Context { s.mu.Lock(); defer s.mu.Unlock(); return s.epoch }

func (s *cutSwitch) set(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case on == s.on:
	case on:
		s.end(errors.New("the global offline switch turned on"))
	default:
		s.epoch, s.end = context.WithCancelCause(context.Background())
	}
	s.on = on
}

// entryItems is the item store of a fill whose own writes run as the real store runs them, in the commit's transaction: the entry's
// writer is asked before the item counts as stored. The test has no transaction to hand it, so only the writer's refusal of a cut
// fill is read; any other answer of it is the missing transaction's.
type entryItems struct{ *spoolingItems }

func (s entryItems) Commit(ctx context.Context, spec items.CommitSpec) (items.CommitResult, error) {
	if s.committing != nil {
		s.committing <- spec.Path.Path
	}
	if s.gate != nil {
		<-s.gate
	}
	if err := spec.Extra(ctx, nil, items.Ref{}); errors.Is(err, errOfflineCut) {
		return items.CommitResult{}, err
	}
	s.commits.Add(1)
	return items.CommitResult{Created: true, Item: items.Item{Path: spec.Path.Path, Size: spec.Spooled.Size, Digest: spec.Spooled.SHA256}}, nil
}

// R-REPO-031 (Q-REPO-606): turning the global offline switch on cuts the upstream fetches already running on the replica. A transfer
// held by the upstream ends at the switch's epoch and stores nothing; a fill whose body arrived before the epoch and that commits after
// it stores nothing; a fetch that decided before the switch and sends after it sends nothing. Every one of them answers as a request after
// the switch does, 404 not_cached_offline, and none counts toward the circuit. Unit tier, about 0.1 s, bodies of 8 KiB from a loopback
// stub.
func TestR_REPO_031_TheOfflineSwitchCutsTheFetchesAlreadyRunning(t *testing.T) {
	const size = 8 << 10
	var gets atomic.Int64
	w := newLargeWorld(t, func(rw http.ResponseWriter, r *http.Request) {
		gets.Add(1)
		rw.Header().Set("Content-Length", strconv.Itoa(size))
		if r.URL.Path == "/held" { // one KiB, then nothing until the request ends
			_, _ = rw.Write(bodyOf(1 << 10))
			rw.(http.Flusher).Flush()
			<-r.Context().Done()
			return
		}
		if r.URL.Path == "/absent" {
			rw.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = rw.Write(bodyOf(size))
	})
	sw := newCutSwitch()
	w.e.o.GlobalOffline, w.e.o.OfflineCut = sw.On, sw.Cut
	w.e.o.Items = entryItems{w.items}
	// txs is the number of transactions a fetch opened: the address lookup opens one, a failure that counts toward the circuit two more.
	var txs int64
	fetch := func(path string) <-chan flightResult {
		out := make(chan flightResult, 1)
		go func() {
			before := w.runner.n.Load()
			res, _ := w.e.fetchDirect(context.Background(), w.artifact(path), &reqState{role: roleLeader}, time.Time{})
			w.e.bg.Wait()
			txs = w.runner.n.Load() - before
			out <- res
		}()
		return out
	}
	cut := func(t *testing.T, what string, res flightResult) {
		t.Helper()
		if ee, ok := errs.As(res.err); !ok || ee.Code != errs.CodeNotCachedOffline || !isOfflineCut(res.err) || res.usableStored() {
			t.Fatalf("%s: %+v, want the cut's 404 not_cached_offline and nothing to read", what, res)
		}
	}
	within(t, "the baseline fetch", 2*time.Second, fetch("absent")) // a 404 moves no circuit: its transactions are the baseline
	base := txs

	t.Run("R-REPO-031 a transfer the upstream holds ends at the switch's epoch and stores nothing", func(t *testing.T) {
		results := fetch("held")
		waitFor(t, func() bool { return gets.Load() == 2 })
		time.Sleep(20 * time.Millisecond) // the first KiB is in the spool
		sw.set(true)
		cut(t, "the held transfer", within(t, "the cut fetch's end", 2*time.Second, results))
		if w.items.commits.Load() != 0 || txs != base {
			t.Fatalf("%d commits and %d transactions (baseline %d): the cut stored something or counted toward the circuit", w.items.commits.Load(), txs, base)
		}
	})
	t.Run("R-REPO-031 a fetch that decided before the switch and sends after it sends nothing", func(t *testing.T) {
		before := gets.Load()
		cut(t, "the late fetch", within(t, "the late fetch's end", 2*time.Second, fetch("late")))
		if gets.Load() != before {
			t.Fatalf("the upstream saw %d requests after the switch", gets.Load()-before)
		}
	})
	t.Run("R-REPO-031 a fill whose body arrived before the epoch and commits after it stores nothing", func(t *testing.T) {
		sw.set(false)
		w.items.gate, w.items.committing = make(chan struct{}), make(chan string, 1)
		defer func() { w.items.gate, w.items.committing = nil, nil }()
		results := fetch("whole")
		within(t, "the commit", 2*time.Second, w.items.committing)
		sw.set(true)
		close(w.items.gate)
		cut(t, "the fill committed after the epoch", within(t, "the fill's end", 2*time.Second, results))
		if w.items.commits.Load() != 0 {
			t.Fatal("a fill committed after the switch's epoch was stored")
		}
	})
	t.Run("R-REPO-031 with the switch off again a fetch stores", func(t *testing.T) {
		sw.set(false)
		if res := within(t, "the fetch", 2*time.Second, fetch("again")); !res.stored || w.items.commits.Load() != 1 {
			t.Fatalf("the fetch after the switch went off: %+v, %d commits", res, w.items.commits.Load())
		}
	})
}
