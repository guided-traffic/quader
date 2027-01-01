package bastionmain

import (
	"context"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/forwardable"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/cluster/kv"
)

// What each registration takes of the main installation, counted in windows of time over all its replicas (R-BAS-9350): a request adds to
// memory and nothing else; every watchFlush each replica adds its part to the shared counters in one round trip and reads the sums.
// A part is never larger than the whole, so a Valkey that is missing or fails can hide that a Bastion takes too much and never invent it.

// flightEvery is how often the forwards in flight are added up; a window's sum divided by its length is their mean.
const flightEvery = time.Second

// WindowStore adds up what the replicas counted; *kv.WindowStore implements it.
type WindowStore interface {
	AddWindows(ctx context.Context, adds []kv.WindowAdd) ([]int64, error)
}

// measure is one thing that is counted of a registration.
type measure int

// The measures. A new one is a constant here and a row of measureTable.
const (
	anon5m measure = iota
	anon1h
	bytes10m
	flights5m
	measureCount
)

// measured is how a measure is counted.
type measured struct {
	// name is the measure's in the shared counters and in a sign.
	name   string
	window time.Duration
}

func measureTable() [measureCount]measured {
	return [measureCount]measured{
		// The forwards and checks without a credential.
		anon5m: {"anon5m", 5 * time.Minute},
		anon1h: {"anon1h", time.Hour},
		// The body bytes of the forwards.
		bytes10m: {"bytes10m", 10 * time.Minute},
		// The forwards in flight, added up once every flightEvery.
		flights5m: {"flights5m", 5 * time.Minute},
	}
}

// taken is what this replica counted of a registration.
type taken struct {
	bastion string
	// adds are the additions since the last flush.
	adds [measureCount]atomic.Int64
	// The writer's own: the running windows, and when something was added last.
	sums [measureCount]windowSum
	last time.Time
}

// windowSum is the sum of one window: this replica's own and the last one it read of all replicas.
type windowSum struct{ index, own, shared int64 }

// value is the larger of the two: the shared one may have been lost with Valkey's data or not be reachable.
func (s windowSum) value() int64 { return max(s.own, s.shared) }

// withoutCredential reports whether a forward carries nothing that names a caller, as the Bastion tells its anonymous callers apart
// before it takes one from its anonymous ceiling (R-BAS-094). What the main installation makes of a credential plays no part: a token it
// refuses, or one on a route that reads none, was a signed-in request at the Bastion. A link and a download grant are credentials, and the
// Bastion answers an anonymous token request itself.
func withoutCredential(r *http.Request) bool {
	path := r.URL.EscapedPath()
	return strings.TrimSpace(r.Header.Get("Authorization")) == "" && !forwardable.HoldsCredential(r.Header) &&
		!iface.DownloadGrantPresent(r.URL.RawQuery) && !strings.HasPrefix(path, iface.LinkPrefix) &&
		forwardable.CoreRoute(path) != forwardable.CoreToken
}

// takenOf is the registration's counters, made by its first call.
func (w *Watch) takenOf(rec Recognition) *taken {
	w.takenMu.RLock()
	t := w.taken[rec.BastionID]
	w.takenMu.RUnlock()
	if t != nil {
		return t
	}
	w.takenMu.Lock()
	defer w.takenMu.Unlock()
	if t = w.taken[rec.BastionID]; t == nil {
		t = &taken{bastion: rec.Bastion, last: w.o.Now()}
		w.taken[rec.BastionID] = t
	}
	return t
}

// Forwarded takes a forward of a Bastion; anonymous says that it carries no credential.
func (w *Watch) Forwarded(rec Recognition, anonymous bool) {
	if w == nil {
		return
	}
	t := w.takenOf(rec)
	if anonymous {
		t.adds[anon5m].Add(1)
		t.adds[anon1h].Add(1)
	}
}

// AnonymousCheck takes a check about the anonymous caller, which the Bastion's anonymous ceiling counts as a forward.
func (w *Watch) AnonymousCheck(rec Recognition) { w.Forwarded(rec, true) }

// BytesOf is where the body bytes of a registration's forward are added; nil for a nil watch.
func (w *Watch) BytesOf(rec Recognition) *atomic.Int64 {
	if w == nil {
		return nil
	}
	return &w.takenOf(rec).adds[bytes10m]
}

// sampleFlights adds the forwards in flight now.
func (w *Watch) sampleFlights() {
	w.o.InFlight.Each(func(bastionID string, n int) {
		w.takenMu.RLock()
		t := w.taken[bastionID]
		w.takenMu.RUnlock()
		if t != nil {
			t.adds[flights5m].Add(int64(n))
		}
	})
}

// flushTaken moves the additions since the last flush into the windows of now, the shared ones in one round trip. An addition the shared
// counters did not take is not sent again: it may have arrived, and a sum never holds one twice.
func (w *Watch) flushTaken(ctx context.Context) {
	now, table := w.o.Now(), measureTable()
	w.takenMu.Lock()
	all := maps.Clone(w.taken)
	w.takenMu.Unlock()
	var adds []kv.WindowAdd
	var sums []*windowSum
	for _, id := range slices.Sorted(maps.Keys(all)) {
		t := all[id]
		for m := range table {
			s, index := &t.sums[m], now.Unix()/int64(table[m].window/time.Second)
			if s.index != index {
				*s = windowSum{index: index}
			}
			n := t.adds[m].Swap(0)
			if n <= 0 {
				continue
			}
			s.own += n
			t.last = now
			adds = append(adds, kv.WindowAdd{Measure: table[m].name, ID: id, Index: index, Window: table[m].window, N: n})
			sums = append(sums, s)
		}
		if now.Sub(t.last) > time.Hour { // no window holds anything of it
			w.takenMu.Lock()
			delete(w.taken, id)
			w.takenMu.Unlock()
		}
	}
	if w.o.Windows == nil || len(adds) == 0 {
		return
	}
	shared, err := w.o.Windows.AddWindows(ctx, adds)
	if err != nil {
		return // the store counts the failure; this replica's own sums go on
	}
	for i, s := range sums {
		s.shared = shared[i]
	}
}
