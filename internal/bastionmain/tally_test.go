package bastionmain

import (
	"context"
	"errors"
	"math"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth"
	"github.com/guided-traffic/quader/internal/bastion/forwardable"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/maintest"
	"github.com/guided-traffic/quader/internal/cluster/kv"
)

// windowBook is the shared counters of a test: the sums by key, and every addition it was sent. While err is set it fails.
type windowBook struct {
	sums map[kv.WindowAdd]int64
	sent []kv.WindowAdd
	err  error
}

func (b *windowBook) AddWindows(_ context.Context, adds []kv.WindowAdd, reads []kv.WindowRead) (sums, values []int64, err error) {
	b.sent = append(b.sent, adds...)
	if b.err != nil {
		return nil, nil, b.err
	}
	if b.sums == nil {
		b.sums = map[kv.WindowAdd]int64{}
	}
	out := make([]int64, len(adds))
	for i, a := range adds {
		n := a.N
		a.N = 0
		b.sums[a] += n
		out[i] = b.sums[a]
	}
	for _, r := range reads {
		values = append(values, b.sums[kv.WindowAdd{Measure: r.Measure, ID: r.ID, Index: r.Index, Window: windowLength}])
	}
	return out, values, nil
}

// counted is what the watch holds of the fakeTokens' registration in the running window of a measure.
func counted(w *Watch, m measure) int64 {
	w.flushTaken(context.Background())
	if t := w.taken[partnersID]; t != nil {
		return t.sums[m].value()
	}
	return 0
}

// TestR_BAS_9350_AForwardWithoutACredentialIsCountedByWhatItCarries: a forward counts as one without a credential by what it carries, as
// the Bastion tells its anonymous callers apart, whatever the main installation makes of the credential. A check about the anonymous caller
// counts as one, an interface call as none.
func TestR_BAS_9350_AForwardWithoutACredentialIsCountedByWhatItCarries(t *testing.T) {
	const npm = "/api/npm/web/npm-all/lodash"
	with := func(path string, kv ...string) *http.Request {
		r := aForward(http.MethodGet, path, nil)
		for i := 0; i+1 < len(kv); i += 2 {
			r.Header.Set(kv[i], kv[i+1])
		}
		return r
	}
	query := func(q string) *http.Request {
		r := aForward(http.MethodGet, npm, nil)
		r.URL.RawQuery = q
		return r
	}
	images := RecognizeOptions{Binding: bindingOf(forwardable.Bind("web/images", "oci", maintest.Formats()))}
	for name, c := range map[string]struct {
		o       RecognizeOptions
		r       *http.Request
		want    int64
		refused bool
	}{
		"nothing":                               {r: with(npm), want: 1},
		"an empty Authorization":                {r: with(npm, "Authorization", " "), want: 1},
		"a query of the format":                 {r: query("write=true"), want: 1},
		"a registry's version check":            {o: images, r: with("/v2/"), want: 1},
		"a login the main installation refuses": {o: images, r: with("/v2/_token", "Authorization", "Basic eDp5")},
		"a token request without a login":       {o: images, r: with("/v2/_token")},
		"a credential the route does not read":  {r: with("/api/terraform/web/tf-all/.well-known/terraform.json", "Authorization", "Bearer x")},
		"an API key":                            {r: with(npm, auth.HeaderAPIKey, "x"), refused: true},
		"a link":                                {r: with("/files/-/qdr_lnk_x/a.bin")},
		"a download grant":                      {r: query("qdr_tid=x")},
		"an interface call":                     {r: interfaceCall(http.MethodGet, iface.PathHandshake)},
	} {
		t.Run(name, func(t *testing.T) {
			w := NewWatch(WatchOptions{Signs: &signBook{}, Now: newTestClock().now})
			c.o.Tokens, c.o.Watch = &fakeTokens{}, w
			if _, seen := run(t, c.o, c.r); (seen == nil) != c.refused {
				t.Fatalf("the stage refused it: %t, want %t", seen == nil, c.refused)
			}
			if a, b := counted(w, anon5m), counted(w, anon1h); a != c.want || b != c.want {
				t.Fatalf("counted %d and %d, want %d", a, b, c.want)
			}
		})
	}
	w := NewWatch(WatchOptions{Signs: &signBook{}, Now: newTestClock().now})
	w.AnonymousCheck(partner)
	if got := counted(w, anon5m); got != 1 {
		t.Fatalf("a check about the anonymous caller counted %d, want 1", got)
	}
}

// TestR_BAS_9350_WhatABastionTakesIsAddedUpOverTheReplicas: each flush adds to the shared windows what is new since the last one; two
// replicas read one sum. An addition the store failed on stays in the replica's own sum and is never sent again, a window starts at zero,
// and what rests for an hour is forgotten.
func TestR_BAS_9350_WhatABastionTakesIsAddedUpOverTheReplicas(t *testing.T) {
	rec, clock, shared := partner, newTestClock(), &windowBook{}
	replica := func() *Watch {
		return NewWatch(WatchOptions{Signs: &signBook{}, Now: clock.now, Windows: shared, InFlight: NewInFlight()})
	}
	a, b := replica(), replica()
	want := func(step string, w *Watch, m measure, n int64) {
		t.Helper()
		if got := counted(w, m); got != n {
			t.Fatalf("%s: %d, want %d", step, got, n)
		}
	}
	a.BytesOf(rec).Add(600)
	want("the first replica", a, bytes10m, 600)
	b.BytesOf(rec).Add(500)
	want("the second", b, bytes10m, 1100)
	want("the first, which added nothing since", a, bytes10m, 600)

	shared.err = errors.New("no Valkey")
	a.BytesOf(rec).Add(700)
	want("its own sum while the store fails", a, bytes10m, 1300)
	shared.err, shared.sent = nil, nil
	a.BytesOf(rec).Add(1)
	want("the store is back", a, bytes10m, 1301)
	if len(shared.sent) != 1 || shared.sent[0].N != 1 {
		t.Fatalf("sent after the failure: %+v, want the one byte that is new", shared.sent)
	}

	_, done := a.o.InFlight.Track(context.Background(), partnersID)
	_, second := a.o.InFlight.Track(context.Background(), partnersID)
	a.sampleFlights()
	second()
	a.sampleFlights()
	done()
	a.sampleFlights()
	want("the forwards in flight, sampled three times", a, flights5m, 3)

	clock.add(10 * time.Minute)
	a.BytesOf(rec).Add(5)
	want("the next window", a, bytes10m, 5)
	clock.add(time.Hour + time.Second)
	a.flushTaken(context.Background())
	if len(a.taken) != 0 {
		t.Fatal("a registration that takes nothing is held")
	}
	if (*Watch)(nil).BytesOf(rec) != nil {
		t.Fatal("no watch counts bytes")
	}
	(*Watch)(nil).AnonymousCheck(rec)
}

// limitRig is replicas of the main installation that count one Bastion with the limits l, over shared counters or, where it is nil, each alone.
type limitRig struct {
	t       *testing.T
	l       iface.Limits
	changed time.Time
	off     bool
	// broken is a registration whose configuration cannot be built: it has no limits.
	broken bool
	clock  *testClock
	shared *windowBook
	book   *signBook
}

var partner = Recognition{Bastion: "partners", BastionID: partnersID}

// newLimitRig stands at the start of a window of every measure.
func newLimitRig(t *testing.T) *limitRig {
	rate, burst, hour, bytes := int64(100), int64(2000), int64(36_000), int64(1000)
	return &limitRig{
		t: t, clock: &testClock{at: time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC)}, shared: &windowBook{}, book: &signBook{},
		l: iface.Limits{
			AnonymousCeiling: iface.Ceiling{RequestsPerSecond: &rate, Burst: &burst, RequestsPerHour: &hour},
			Throughput:       iface.Throughput{BytesPerSecond: &bytes}, Slots: iface.Slots{MaxConcurrent: 64},
		},
	}
}

func (r *limitRig) replica() *Watch {
	o := WatchOptions{Signs: r.book, Now: r.clock.now, InFlight: NewInFlight(), Limits: func(id string) (iface.Limits, time.Time, bool) {
		return r.l, r.changed, id == partnersID && !r.off && !r.broken
	}, Changed: func(id string) (time.Time, bool) { return r.changed, id == partnersID && !r.off }}
	if r.shared != nil {
		o.Windows = r.shared
	}
	return NewWatch(o)
}

// takes lets a replica count n of a measure and judge.
func (r *limitRig) takes(w *Watch, m measure, n int64) {
	w.takenOf(partner).adds[m][0].Add(n)
	w.flushTaken(context.Background())
	w.write(context.Background(), true)
}

// signs are the cases that were written since the last call.
func (r *limitRig) signs() []Cases {
	out := r.book.raised
	r.book.raised = nil
	return out
}

// TestR_BAS_9350_ABastionOverItsLimitsIsASign: each measure is a sign above its bound and none at it, and says what was counted and what
// the limits allow. The bytes are one of the kind "through", the others one of the kind "likely". An unlimited figure, a registration that is disabled and a window that began before the last change had settled are not
// judged.
func TestR_BAS_9350_ABastionOverItsLimitsIsASign(t *testing.T) {
	five, unlimited := 5*time.Minute, func(l *iface.Limits) { l.AnonymousCeiling, l.Throughput = iface.Ceiling{}, iface.Throughput{} }
	one := func(l *iface.Limits) {
		n := int64(1)
		l.AnonymousCeiling = iface.Ceiling{RequestsPerSecond: &n, RequestsPerHour: &n}
		l.Throughput.BytesPerSecond, l.Slots.MaxConcurrent = &n, 1
	}
	for name, c := range map[string]struct {
		m      measure
		with   func(*iface.Limits)
		most   int64 // what the window holds without a sign; -1 for any number
		value  int64 // what the sign says of one more
		want   SignExpected
		window time.Duration
	}{
		"requests in five minutes": {m: anon5m, most: 65_000, value: 65_001, want: SignExpected{Figure: 32_000, PerSecond: 100, Threshold: 65_000}, window: five},
		"a rate without a burst": {
			m: anon5m, with: func(l *iface.Limits) { l.AnonymousCeiling.Burst = nil }, most: 61_200, value: 61_201,
			want: SignExpected{Figure: 30_100, PerSecond: 100, Threshold: 61_200}, window: five,
		},
		"requests in an hour": {m: anon1h, most: 73_000, value: 73_001, want: SignExpected{Figure: 36_000, Threshold: 73_000}, window: time.Hour},
		"bytes": {
			m: bytes10m, most: 1_200_000 + 64<<30, value: 1_200_001 + 64<<30,
			want: SignExpected{Figure: 600_000, PerSecond: 1000, Threshold: 1_200_000 + 64<<30}, window: 10 * time.Minute,
		},
		"requests at the same time": {m: flights5m, most: 160 * 300, value: 161, want: SignExpected{Figure: 64, Threshold: 160}, window: five},

		"requests in five minutes, one a second": {m: anon5m, with: one, most: 1602, value: 1603, want: SignExpected{Figure: 301, PerSecond: 1, Threshold: 1602}, window: five},
		"requests in an hour, one an hour":       {m: anon1h, with: one, most: 1002, value: 1003, want: SignExpected{Figure: 1, Threshold: 1002}, window: time.Hour},
		"bytes, one a second": {
			m: bytes10m, with: one, most: 1200 + 1<<30, value: 1201 + 1<<30,
			want: SignExpected{Figure: 600, PerSecond: 1, Threshold: 1200 + 1<<30}, window: 10 * time.Minute,
		},
		"requests at the same time, one slot": {m: flights5m, with: one, most: 34 * 300, value: 35, want: SignExpected{Figure: 1, Threshold: 34}, window: five},

		"no rate":       {m: anon5m, with: unlimited, most: -1},
		"no hour":       {m: anon1h, with: unlimited, most: -1},
		"no throughput": {m: bytes10m, with: unlimited, most: -1},
		"a throughput beyond every number": {m: bytes10m, most: -1, with: func(l *iface.Limits) {
			n := int64(math.MaxInt64 / 2)
			l.Throughput.BytesPerSecond = &n
		}},
	} {
		t.Run(name, func(t *testing.T) {
			r := newLimitRig(t)
			if c.with != nil {
				c.with(&r.l)
			}
			w, from := r.replica(), r.clock.now()
			r.clock.add(time.Minute)
			if c.most < 0 {
				if r.takes(w, c.m, math.MaxInt64/4); len(r.signs()) != 0 {
					t.Fatal("a sign of an unlimited figure")
				}
				return
			}
			if r.takes(w, c.m, c.most); len(r.signs()) != 0 {
				t.Fatal("a sign at the bound")
			}
			r.takes(w, c.m, 1)
			got := r.signs()
			if len(got) != 1 {
				t.Fatalf("%d signs above the bound, want 1", len(got))
			}
			rule, kind := SignOverLimits, SignLikely
			if c.m == bytes10m {
				rule, kind = SignOverThroughput, SignThrough
			}
			seen := got[0].Seen
			if got[0].Rule != rule || got[0].Rule.Kind() != kind || got[0].Count != 1 || got[0].Expected != c.want ||
				seen.Measure != measureTable()[c.m].name || seen.Value != c.value || seen.WindowSeconds != int(c.window/time.Second) ||
				!seen.From.Equal(from) || got[0].WindowAge != time.Minute || got[0].Bastion != "partners" || got[0].Replica != "" {
				t.Fatalf("the sign is %+v, seen from %v", got[0], seen.From)
			}
		})
	}

	// A change of the registration, a replica that starts after it, and a disabled registration.
	r := newLimitRig(t)
	from := r.clock.now()
	for name, c := range map[string]struct {
		changed time.Time
		off     bool
		want    int
	}{
		"two minutes before the window":    {from.Add(-2 * time.Minute), false, 1},
		"a second later":                   {from.Add(-2*time.Minute + time.Second), false, 0},
		"in the window":                    {from.Add(time.Minute), false, 0},
		"long ago":                         {time.Time{}, false, 1},
		"long ago, and it is switched off": {time.Time{}, true, 0},
	} {
		r.changed, r.off = c.changed, c.off
		r.shared = &windowBook{}
		r.takes(r.replica(), anon5m, 65_001)
		if got := r.signs(); len(got) != c.want {
			t.Errorf("changed %s: %d signs, want %d", name, len(got), c.want)
		}
	}
}

// TestR_BAS_9350_AHealthyBastionStaysBelowItsBounds: a cold cache at the full figures, a rollout with twice the replicas, sixteen
// replicas of one slot each and a restart whose replicas begin the hour anew open no sign. They are arithmetic on the counters.
func TestR_BAS_9350_AHealthyBastionStaysBelowItsBounds(t *testing.T) {
	for name, c := range map[string]struct {
		replicas, each int64 // how many replicas the Bastion runs, and how many share a figure
		slots          int
	}{
		"a cold cache at the full figures":            {1, 1, 64},
		"a rollout, old and new side by side":         {8, 4, 64},
		"sixteen replicas of one slot":                {16, 16, 1},
		"one restart within the hour, seven replicas": {14, 7, 64},
	} {
		r := newLimitRig(t)
		r.l.Slots.MaxConcurrent = c.slots
		// What all replicas take together: a share is rounded up, one of the bytes down.
		share := func(n int64) int64 { return max((n+c.each-1)/c.each, 1) * c.replicas }
		bytes := max(600_000/c.each, 1) * c.replicas
		w := r.replica()
		for m, n := range map[measure]int64{
			anon5m: share(32_000), anon1h: share(36_000), bytes10m: bytes + int64(c.slots)<<30, flights5m: 300 * share(int64(c.slots)),
		} {
			r.takes(w, m, n)
		}
		if got := r.signs(); len(got) != 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// TestR_BAS_9350_TheReplicasJudgeTheirSumTogether: with Valkey two replicas with half of the bound each and one request more are a sign;
// without it each judges its own part, so they are none, and one that passes the bound alone is.
func TestR_BAS_9350_TheReplicasJudgeTheirSumTogether(t *testing.T) {
	for name, c := range map[string]struct {
		shared *windowBook
		want   int
	}{"with Valkey": {&windowBook{}, 1}, "without one": {nil, 0}, "with one that fails": {&windowBook{err: errors.New("no Valkey")}, 0}} {
		r := newLimitRig(t)
		r.shared = c.shared
		a, b := r.replica(), r.replica()
		r.takes(a, anon5m, 32_500)
		r.takes(b, anon5m, 32_501)
		if got := r.signs(); len(got) != c.want {
			t.Errorf("%s: two halves are %d signs, want %d", name, len(got), c.want)
		}
		r.takes(a, anon5m, 32_501)
		if got := r.signs(); len(got) != 1 {
			t.Errorf("%s: one replica alone is %d signs, want 1", name, len(got))
		}
	}
}

// TestR_BAS_9350_WhatWaitsCountsWindows: the cases of one window that wait for the writer are one, whichever measure passed; a later window
// is one more; the largest multiple of its own figure is shown, and the write says when the first window began.
func TestR_BAS_9350_WhatWaitsCountsWindows(t *testing.T) {
	r := newLimitRig(t)
	w, ctx := r.replica(), context.Background()
	flush := func(m measure, n int64) {
		w.takenOf(partner).adds[m][0].Add(n)
		w.flushTaken(ctx)
		r.clock.add(watchFlush)
	}
	r.clock.add(20 * time.Minute)
	flush(anon1h, 74_000) // since 03:00, twice
	flush(anon5m, 96_000) // since 03:20, three times
	flush(anon1h, 1000)
	flush(anon5m, 1)
	w.write(ctx, true)
	got := r.signs()
	if len(got) != 1 || got[0].Count != 1 || got[0].Seen.Measure != "anon5m" || got[0].Seen.Value != 96_001 || got[0].WindowAge != 40*time.Second {
		t.Fatalf("written %+v, want one window since 03:20 that holds the most", got)
	}
	flush(anon5m, 1)
	r.clock.add(5 * time.Minute)
	flush(anon5m, 65_001)
	r.clock.add(5 * time.Minute)
	flush(flights5m, 300*1000)
	w.write(ctx, true)
	got = r.signs()
	if len(got) != 1 || got[0].Count != 3 || got[0].Seen.Measure != "flights5m" || got[0].Seen.Value != 1000 || got[0].Window.Minute() != 20 {
		t.Fatalf("written %+v, want three windows, the first since 03:20, that show the last", got)
	}
}
