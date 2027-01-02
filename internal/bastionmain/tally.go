package bastionmain

import (
	"context"
	"hash/maphash"
	"maps"
	"math"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/forwardable"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/qname"
)

// What each registration does at the main installation, counted in windows of time over all its replicas (R-BAS-9350): a request adds to
// memory and nothing else; every watchFlush each replica adds its part to the shared counters in one round trip, reads the sums and judges
// them. A part is never larger than the whole, so a Valkey that is missing or fails can hide a sign and never invent one.

// flightEvery is how often the forwards in flight are added up; a window's sum divided by its length is their mean.
const flightEvery = time.Second

// WindowStore adds up what the replicas counted; *kv.WindowStore implements it.
type WindowStore interface {
	AddWindows(ctx context.Context, adds []kv.WindowAdd, reads []kv.WindowRead) (sums, values []int64, err error)
}

// measure is one thing that is counted of a registration.
type measure int

// The measures. A new one is a constant here and a row of measureTable.
const (
	anon5m measure = iota
	anon1h
	bytes10m
	flights5m
	// The checks that were answered, but those of a caller that is held back, and those of them whose credential this installation
	// does not know.
	checks10m
	unknown10m
	// The calls from an address the registration lists and from any other, only while it lists one.
	listed10m
	unlisted10m
	// The names of repositories the registration does not distribute, each once for a replica and window.
	names10m
	// The forwards whose credential was refused.
	credentials10m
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

// The bounds of the other rules, from the same page.
const (
	// unknownMost is how many checks of a window are about a credential this installation does not know without a sign; above it they are one when they
	// are more than half of all checks.
	unknownMost = 60
	// namesMost and refusedMost are the names and the refused credentials of a window without a sign.
	namesMost   = 300
	refusedMost = 500
	// namesKept bounds the names a replica remembers of a registration in a window.
	namesKept = 512
	// judgeAfter is how long after its end a window is judged: every replica of a Bastion calls once a minute
	// (config.BastionMaxHandshakeInterval), and every replica of the main installation has added its part by then.
	judgeAfter = 90 * time.Second
	// endMargin is how long before its end a window that is over counts as seen last, so that the clocks of two replicas do not put it into
	// the next one.
	endMargin = time.Minute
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
	// bound is the measure's under a registration's limits; false where they set none. Nil for a measure no limit bounds.
	bound func(l iface.Limits) (bound, bool)
	// timed counts a call in the window it came in, the others' in the one it is added in.
	timed bool
	// most is what a window of a measure no limit bounds holds without a sign; 0 for one that is judged once its window ended (judgeEnded).
	most int64
}

func measureTable() [measureCount]measured {
	return [measureCount]measured{
		// The forwards and checks without a credential.
		anon5m: {name: "anon5m", rule: SignOverLimits, window: 5 * time.Minute, samples: 1, bound: func(l iface.Limits) (bound, bool) {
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
		anon1h: {name: "anon1h", rule: SignOverLimits, window: time.Hour, samples: 1, bound: func(l iface.Limits) (bound, bool) {
			hour := l.AnonymousCeiling.RequestsPerHour
			if hour == nil {
				return bound{}, false
			}
			return requestBound(*hour, 0), true
		}},
		// The body bytes of the forwards, as the main installation sent them: a download that is broken off counts with all of them, so they
		// are a sign of their own that does not say who caused it.
		bytes10m: {name: "bytes10m", rule: SignOverThroughput, window: windowLength, samples: 1, bound: func(l iface.Limits) (bound, bool) {
			rate := l.Throughput.BytesPerSecond
			if rate == nil {
				return bound{}, false
			}
			figure := linear(*rate, 600, 0)
			return bound{figure, *rate, linear(figure, overFactor, linear(int64(l.Slots.MaxConcurrent), slotBytes, 0))}, true
		}},
		// The forwards in flight, added up once every flightEvery.
		flights5m: {name: "flights5m", rule: SignOverLimits, window: 5 * time.Minute, samples: int64(5 * time.Minute / flightEvery), bound: func(l iface.Limits) (bound, bool) {
			slots := int64(l.Slots.MaxConcurrent)
			return bound{slots, 0, linear(slots, overFactor, slotReserve)}, true
		}},
		checks10m:      {name: "checks10m", rule: SignChecksRefused, window: windowLength, samples: 1, timed: true},
		unknown10m:     {name: "unknown10m", rule: SignChecksRefused, window: windowLength, samples: 1, timed: true},
		listed10m:      {name: "listed10m", rule: SignAddress, window: windowLength, samples: 1, timed: true},
		unlisted10m:    {name: "unlisted10m", rule: SignAddress, window: windowLength, samples: 1, timed: true},
		names10m:       {name: "names10m", rule: SignNamesWalked, window: windowLength, samples: 1, timed: true, most: namesMost},
		credentials10m: {name: "credentials10m", rule: SignCredentialsTried, window: windowLength, samples: 1, timed: true, most: refusedMost},
	}
}

// windowLength is the window of every measure of ten minutes, which the rules that are judged at its end share.
const windowLength = 10 * time.Minute

// windowAt is the index of the window of length d that at lies in, and windowStart when the window of an index began.
func windowAt(at time.Time, d time.Duration) int64 { return at.Unix() / int64(d/time.Second) }

func windowStart(index int64, d time.Duration) time.Time {
	return time.Unix(index*int64(d/time.Second), 0).UTC()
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
	// adds are the additions since the last flush, of a timed measure in the windows of an even and of an odd index apart, of every other in
	// the first place.
	adds [measureCount][2]atomic.Int64
	// names are the names this replica counted in the running window.
	names nameSet
	// unlisted is the last address the registration does not list, the zero one where nobody could read it, nil for none.
	unlisted atomic.Pointer[netip.Addr]
	// The writer's own: the running windows and those before them, the last window judged after its end, and when something was added last.
	sums   [measureCount]windowSum
	past   [measureCount]windowSum
	judged int64
	last   time.Time
}

// nameSet tells the names of one window apart by hashes with a seed of the process: it holds no name, and a bounded number of them.
type nameSet struct {
	mu    sync.Mutex
	index int64
	seen  map[uint64]struct{}
}

var nameSeed = maphash.MakeSeed()

// add reports whether the name is new in the window of the index.
func (s *nameSet) add(index int64, name qname.Repo) bool {
	h := maphash.Comparable(nameSeed, name)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.index != index || s.seen == nil {
		s.index, s.seen = index, map[uint64]struct{}{}
	}
	if _, ok := s.seen[h]; ok || len(s.seen) >= namesKept {
		return false
	}
	s.seen[h] = struct{}{}
	return true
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

// PresentsCredential reports whether a forward carries a credential that its 401 can be about: a request for a registry token does with a
// login or a form, whose password is one; any other with what makes it none of the anonymous callers'.
func PresentsCredential(r *http.Request) bool {
	if forwardable.CoreRoute(r.URL.EscapedPath()) == forwardable.CoreToken {
		return r.Method == http.MethodPost || strings.TrimSpace(r.Header.Get("Authorization")) != ""
	}
	return !withoutCredential(r)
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
		t.adds[anon5m][0].Add(1)
		t.adds[anon1h][0].Add(1)
	}
}

// count adds one to a timed measure in the window of now.
func (w *Watch) count(t *taken, m measure) {
	t.adds[m][windowAt(w.o.Now(), windowLength)&1].Add(1)
}

// connected takes a recognized call for the rule address: only of a registration that lists networks. A call from an address nobody can read
// counts as its label says, as one that is not listed.
func (w *Watch) connected(rec Recognition) {
	if w == nil || !rec.EgressListed {
		return
	}
	t := w.takenOf(rec)
	if rec.FromEgress {
		w.count(t, listed10m)
		return
	}
	if kept := t.unlisted.Load(); kept == nil || *kept != rec.From {
		from := rec.From // a copy, so that the recognition does not live as long as the address
		t.unlisted.Store(&from)
	}
	w.count(t, unlisted10m)
}

// Checked takes a check that was answered; unknown says that this installation does not know its credential.
func (w *Watch) Checked(rec Recognition, unknown bool) {
	if w == nil {
		return
	}
	t := w.takenOf(rec)
	w.count(t, checks10m)
	if unknown {
		w.count(t, unknown10m)
	}
}

// NotDistributed takes the name of a repository that a forward asked for and the registration does not distribute, whether it exists or
// not.
func (w *Watch) NotDistributed(rec Recognition, name qname.Repo) {
	if w == nil {
		return
	}
	t := w.takenOf(rec)
	if t.names.add(windowAt(w.o.Now(), windowLength), name) {
		w.count(t, names10m)
	}
}

// CredentialRefused takes a forward whose credential was refused.
func (w *Watch) CredentialRefused(rec Recognition) {
	if w != nil {
		w.count(w.takenOf(rec), credentials10m)
	}
}

// AnonymousCheck takes a check about the anonymous caller, which the Bastion's anonymous ceiling counts as a forward.
func (w *Watch) AnonymousCheck(rec Recognition) { w.Forwarded(rec, true) }

// BytesOf is where the body bytes of a registration's forward are added; nil for a nil watch.
func (w *Watch) BytesOf(rec Recognition) *atomic.Int64 {
	if w == nil {
		return nil
	}
	return &w.takenOf(rec).adds[bytes10m][0]
}

// sampleFlights adds the forwards in flight now.
func (w *Watch) sampleFlights() {
	w.o.InFlight.Each(func(bastionID string, n int) {
		w.takenMu.RLock()
		t := w.taken[bastionID]
		w.takenMu.RUnlock()
		if t != nil {
			t.adds[flights5m][0].Add(int64(n))
		}
	})
}

// flushTaken moves the additions since the last flush into their windows, the shared ones in one round trip, and judges each window it
// added to and, once, each that ended. An addition the shared counters did not take is not sent again: it may have arrived, and a sum never
// holds one twice.
func (w *Watch) flushTaken(ctx context.Context) {
	now, table := w.o.Now(), measureTable()
	w.takenMu.Lock()
	all := maps.Clone(w.taken)
	w.takenMu.Unlock()
	var f flush
	for _, id := range slices.Sorted(maps.Keys(all)) {
		t := all[id]
		for m := range table {
			s, past, index := &t.sums[m], &t.past[m], windowAt(now, table[m].window)
			if s.index != index {
				if *past = *s; past.index != index-1 {
					*past = windowSum{index: index - 1}
				}
				*s = windowSum{index: index}
			}
			place := int64(0)
			if table[m].timed {
				place = index & 1
				f.add(id, t, measure(m), past, t.adds[m][1-place].Swap(0))
			}
			f.add(id, t, measure(m), s, t.adds[m][place].Swap(0))
		}
		f.end(id, t, now)
		if len(f.adds) > 0 && f.adds[len(f.adds)-1].ID == id {
			t.last = now
		}
		if now.Sub(t.last) > time.Hour { // no window holds anything of it
			w.takenMu.Lock()
			delete(w.taken, id)
			w.takenMu.Unlock()
		}
	}
	if w.o.Windows != nil && len(f.adds)+len(f.reads) > 0 {
		// The store counts a failure; this replica's own sums go on.
		if sums, values, err := w.o.Windows.AddWindows(ctx, f.adds, f.reads); err == nil {
			for i, a := range f.added {
				a.sum.shared = sums[i]
			}
			for i, e := range f.ended {
				e.take(values[i*endedReads : (i+1)*endedReads])
			}
		}
	}
	for i, a := range f.added {
		w.judgeTaken(f.adds[i].ID, a.t.bastion, table[a.m], *a.sum, now)
	}
	for _, e := range f.ended {
		w.judgeEnded(e)
	}
}

// flush is what one flush sends: the additions with the windows they belong to, and the reads of the windows that ended.
type flush struct {
	adds  []kv.WindowAdd
	added []addedWindow
	reads []kv.WindowRead
	ended []*endedWindow
}

// addedWindow is a window this replica added to at a flush.
type addedWindow struct {
	t   *taken
	m   measure
	sum *windowSum
}

func (f *flush) add(id string, t *taken, m measure, sum *windowSum, n int64) {
	if n <= 0 {
		return
	}
	sum.own += n
	row := measureTable()[m]
	f.adds = append(f.adds, kv.WindowAdd{Measure: row.name, ID: id, Index: sum.index, Window: row.window, N: n})
	f.added = append(f.added, addedWindow{t, m, sum})
}

// endedWindow is a window that ended, with what it held, and whether a listed address called in the one after it.
type endedWindow struct {
	id                                string
	t                                 *taken
	index                             int64
	checks, unknown, listed, unlisted int64
	listedSince                       int64
}

// endedReads is how many counters an ended window is judged by, in the order of take.
const endedReads = 5

// take reads the shared counters; this replica's own part stands where it is larger.
func (e *endedWindow) take(v []int64) {
	e.checks, e.unknown, e.listed = max(e.checks, v[0]), max(e.unknown, v[1]), max(e.listed, v[2])
	e.unlisted, e.listedSince = max(e.unlisted, v[3]), max(e.listedSince, v[4])
}

// end judges the last window of the registration once, judgeAfter after its end, where this replica counted in it what a sign can be made
// of.
func (f *flush) end(id string, t *taken, now time.Time) {
	running := windowAt(now, windowLength)
	index := running - 1
	if t.judged == index || now.Before(windowStart(running, windowLength).Add(judgeAfter)) {
		return
	}
	t.judged = index
	if t.past[unknown10m].own == 0 && t.past[unlisted10m].own == 0 {
		return
	}
	f.ended = append(f.ended, &endedWindow{
		id: id, t: t, index: index, checks: t.past[checks10m].own, unknown: t.past[unknown10m].own, listed: t.past[listed10m].own,
		unlisted: t.past[unlisted10m].own, listedSince: t.sums[listed10m].own,
	})
	read := func(m measure, index int64) {
		f.reads = append(f.reads, kv.WindowRead{Measure: measureTable()[m].name, ID: id, Index: index})
	}
	for _, m := range []measure{checks10m, unknown10m, listed10m, unlisted10m} {
		read(m, index)
	}
	read(listed10m, running)
}

// judgeTaken notes a window that holds more than its measure's bound: what the registration's limits allow, or the measure's own.
func (w *Watch) judgeTaken(bastionID, bastion string, m measured, sum windowSum, now time.Time) {
	from := windowStart(sum.index, m.window)
	seen := SignSeen{Value: (sum.value() + m.samples - 1) / m.samples, WindowSeconds: int(m.window / time.Second), From: &from}
	var b bound
	switch {
	case m.bound != nil:
		l, ok := w.settledLimits(bastionID, from)
		if !ok {
			return
		}
		if b, ok = m.bound(l); !ok {
			return
		}
		seen.Measure = m.name
	case m.most > 0:
		b.threshold = m.most
	default:
		return
	}
	if sum.value() <= linear(b.threshold, m.samples, 0) {
		return
	}
	w.addWindow(Case{
		Bastion: bastion, BastionID: bastionID, Rule: m.rule, Window: from, Seen: seen,
		Expected: SignExpected{Figure: b.figure, PerSecond: b.perSecond, Threshold: b.threshold},
	}, m.window, now)
}

// judgeEnded judges a window that is over. checks_refused is judged by the share of all checks, which a window that runs does not tell yet.
// address says whether listed addresses went on calling: a Bastion that moved has none in the window after, so one that still has them
// calls from two places.
func (w *Watch) judgeEnded(e *endedWindow) {
	from, now := windowStart(e.index, windowLength), w.o.Now()
	c := Case{Bastion: e.t.bastion, BastionID: e.id, Window: from}
	if e.unknown > unknownMost && e.unknown > e.checks-e.unknown {
		c.Rule, c.Expected = SignChecksRefused, SignExpected{Threshold: unknownMost}
		c.Seen = SignSeen{Value: e.unknown, Checks: e.checks, WindowSeconds: int(windowLength / time.Second), From: &from}
		w.addWindow(c, windowLength, now)
	}
	addr := e.t.unlisted.Load()
	if e.t.past[unlisted10m].own == 0 || addr == nil {
		return // another replica heard the address
	}
	if w.o.Changed == nil {
		return
	}
	if changed, ok := w.o.Changed(e.id); !ok || !settled(changed, from) {
		return
	}
	c.Rule, c.Address, c.Expected = SignAddress, *addr, SignExpected{}
	c.Seen = SignSeen{What: AddressMoved, Listed: e.listed, Unlisted: e.unlisted, WindowSeconds: int(windowLength / time.Second), From: &from}
	if e.listed > 0 && e.listedSince > 0 {
		c.Seen.What = AddressSecond
	}
	w.addWindow(c, windowLength, now)
}

// settledLimits are the registration's limits where a window that began at from is judged by what the registration says: not before its
// last change had settled, and not of one that is disabled or not known.
func (w *Watch) settledLimits(bastionID string, from time.Time) (iface.Limits, bool) {
	if w.o.Limits == nil {
		return iface.Limits{}, false
	}
	l, changed, ok := w.o.Limits(bastionID)
	return l, ok && settled(changed, from)
}

// settled reports whether a window that began at from holds only what came after a registration's change had settled.
func settled(changed, from time.Time) bool { return !from.Before(changed.Add(limitsSettle)) }

// addWindow adds the case of a window of length d; one that is over was seen last before its end.
func (w *Watch) addWindow(c Case, d time.Duration, now time.Time) {
	if c.At = now; now.Sub(c.Window) >= d {
		c.At = c.Window.Add(d - endMargin)
	}
	w.add(c, 1, c.At)
}
