package bastionmain

import (
	"context"
	"errors"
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

func (b *windowBook) AddWindows(_ context.Context, adds []kv.WindowAdd) ([]int64, error) {
	b.sent = append(b.sent, adds...)
	if b.err != nil {
		return nil, b.err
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
	return out, nil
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
	w.AnonymousCheck(Recognition{Bastion: "partners", BastionID: partnersID})
	if got := counted(w, anon5m); got != 1 {
		t.Fatalf("a check about the anonymous caller counted %d, want 1", got)
	}
}

// TestR_BAS_9350_WhatABastionTakesIsAddedUpOverTheReplicas: each flush adds to the shared windows what is new since the last one; two
// replicas read one sum. An addition the store failed on stays in the replica's own sum and is never sent again, a window starts at zero,
// and what rests for an hour is forgotten.
func TestR_BAS_9350_WhatABastionTakesIsAddedUpOverTheReplicas(t *testing.T) {
	rec, clock, shared := Recognition{Bastion: "partners", BastionID: partnersID}, newTestClock(), &windowBook{}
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
