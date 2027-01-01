package bastionmain

import (
	"context"
	"maps"
	"math"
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
// memory and nothing else; every watchFlush each replica adds its part to the shared counters in one round trip, reads the sums and judges
// them by the registration's limits. A part is never larger than the whole, so a Valkey that is missing or fails can hide that a Bastion
// takes too much and never invent it.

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

// The bounds of the rules over_limits and over_throughput. They follow from what a healthy Bastion reaches: docs/developer/bastion.md, "A healthy Bastion at the
// main installation", section "The thresholds".
const (
	// overFactor is how often a window holds the configured figure before it is a sign: a rollout, a restart and a deployment that joins
	// pass the figure itself.
	overFactor = 2
	// slotBytes is added to the bound of the bytes for each slot: what a proxy before the main installation takes ahead of the Bastion.
	slotBytes = 1 << 30
	// slotReserve keeps few slots apart from their shares, which every replica rounds up to one. requestReserve is for the shares of the
	// hour, which are rounded up, and for the requests in flight together, which pass it by their number.
	slotReserve    = 32
	requestReserve = 1000
	// limitsSettle is how long after a change of the registration a window begins to be judged.
	limitsSettle = 2 * time.Minute
)

// bound is what the limits allow in a window: the configured figure over it, the figure a second it follows from (0 for none), and what a
// window holds at most without a sign.
type bound struct{ figure, perSecond, threshold int64 }

// measured is how a measure is counted and judged.
type measured struct {
	// name is the measure's in the shared counters and in a sign.
	name string
	// rule is the sign a window above the bound is.
	rule   SignRule
	window time.Duration
	// samples is how often a window adds up a state, whose mean, rounded up, is then the value; 1 for what is counted.
	samples int64
	// bound is the measure's under a registration's limits; false where they set none.
	bound func(l iface.Limits) (bound, bool)
}

func measureTable() [measureCount]measured {
	return [measureCount]measured{
		// The forwards and checks without a credential.
		anon5m: {"anon5m", SignOverLimits, 5 * time.Minute, 1, func(l iface.Limits) (bound, bool) {
			rate := l.AnonymousCeiling.RequestsPerSecond
			if rate == nil {
				return bound{}, false
			}
			burst := *rate // as the Bastion reads a rate without a burst
			if b := l.AnonymousCeiling.Burst; b != nil {
				burst = *b
			}
			return requestBound(linear(*rate, 300, burst), *rate), true
		}},
		anon1h: {"anon1h", SignOverLimits, time.Hour, 1, func(l iface.Limits) (bound, bool) {
			hour := l.AnonymousCeiling.RequestsPerHour
			if hour == nil {
				return bound{}, false
			}
			return requestBound(*hour, 0), true
		}},
		// The body bytes of the forwards, as the main installation sent them: a download that is broken off counts with all of them, so they
		// are a sign of their own that does not say who caused it.
		bytes10m: {"bytes10m", SignOverThroughput, 10 * time.Minute, 1, func(l iface.Limits) (bound, bool) {
			rate := l.Throughput.BytesPerSecond
			if rate == nil {
				return bound{}, false
			}
			figure := linear(*rate, 600, 0)
			return bound{figure, *rate, linear(figure, overFactor, linear(int64(l.Slots.MaxConcurrent), slotBytes, 0))}, true
		}},
		// The forwards in flight, added up once every flightEvery.
		flights5m: {"flights5m", SignOverLimits, 5 * time.Minute, int64(5 * time.Minute / flightEvery), func(l iface.Limits) (bound, bool) {
			slots := int64(l.Slots.MaxConcurrent)
			return bound{slots, 0, linear(slots, overFactor, slotReserve)}, true
		}},
	}
}

func requestBound(figure, perSecond int64) bound {
	return bound{figure, perSecond, linear(figure, overFactor, requestReserve)}
}

// linear is a × n + b of numbers that are not negative, at most the largest number: a configured figure has no upper bound.
func linear(a, n, b int64) int64 {
	if n > 0 && a > (math.MaxInt64-b)/n {
		return math.MaxInt64
	}
	return a*n + b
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

// flushTaken moves the additions since the last flush into the windows of now, the shared ones in one round trip, and judges each window it
// added to. An addition the shared counters did not take is not sent again: it may have arrived, and a sum never holds one twice.
func (w *Watch) flushTaken(ctx context.Context) {
	now, table := w.o.Now(), measureTable()
	w.takenMu.Lock()
	all := maps.Clone(w.taken)
	w.takenMu.Unlock()
	var adds []kv.WindowAdd
	var added []addedWindow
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
			added = append(added, addedWindow{t, measure(m), s})
		}
		if now.Sub(t.last) > time.Hour { // no window holds anything of it
			w.takenMu.Lock()
			delete(w.taken, id)
			w.takenMu.Unlock()
		}
	}
	if w.o.Windows != nil && len(adds) > 0 {
		// The store counts a failure; this replica's own sums go on.
		if shared, err := w.o.Windows.AddWindows(ctx, adds); err == nil {
			for i, a := range added {
				a.sum.shared = shared[i]
			}
		}
	}
	for i, a := range added {
		w.judgeTaken(adds[i].ID, a.t.bastion, table[a.m], *a.sum, now)
	}
}

// addedWindow is a running window this replica added to at a flush.
type addedWindow struct {
	t   *taken
	m   measure
	sum *windowSum
}

// judgeTaken notes a running window that holds clearly more than the registration's limits allow. A window that began before the limits'
// last change had settled is not judged, nor is a registration whose limits are not known.
func (w *Watch) judgeTaken(bastionID, bastion string, m measured, sum windowSum, now time.Time) {
	if w.o.Limits == nil {
		return
	}
	l, changed, ok := w.o.Limits(bastionID)
	from := time.Unix(sum.index*int64(m.window/time.Second), 0).UTC()
	if !ok || from.Before(changed.Add(limitsSettle)) {
		return
	}
	b, ok := m.bound(l)
	if !ok || sum.value() <= linear(b.threshold, m.samples, 0) {
		return
	}
	w.add(Case{
		Bastion: bastion, BastionID: bastionID, Rule: m.rule, At: now, Window: from,
		Seen: SignSeen{
			Measure: m.name, Value: (sum.value() + m.samples - 1) / m.samples, WindowSeconds: int(m.window / time.Second), From: &from,
		},
		Expected: SignExpected{Figure: b.figure, PerSecond: b.perSecond, Threshold: b.threshold},
	}, 1, now)
}
