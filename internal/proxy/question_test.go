package proxy

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/qname"
)

// namingAdapter keeps the redirect of every document as a name.
type namingAdapter struct{ sharingAdapter }

func (namingAdapter) NamesByRedirect(string, string) bool { return true }

// TestR_GENERIC_021_AnUpstreamThatTakesNoHeadIsAskedWithAGet: the question of a name by the status its HEAD gets, what the adapter reads
// of the answer, and how long the replica remembers. Two loopback listeners, bodies of a few bytes; milliseconds.
func TestR_GENERIC_021_AnUpstreamThatTakesNoHeadIsAskedWithAGet(t *testing.T) {
	var asked []string
	there := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { asked = append(asked, "the other origin") }))
	t.Cleanup(there.Close)
	head, get := http.StatusOK, http.StatusOK
	w := newLargeWorld(t, func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.Method+" "+r.URL.Path)
		switch {
		case r.Method == http.MethodHead && head != http.StatusOK:
			w.WriteHeader(head)
		case r.URL.Path == "/latest/x":
			http.Redirect(w, r, "/v1/x", http.StatusFound)
		case r.URL.Path == "/past/x":
			http.Redirect(w, r, there.URL+"/x", http.StatusFound)
		default:
			w.Header().Set("ETag", `"v1"`)
			w.WriteHeader(get)
			_, _ = io.WriteString(w, "a file")
		}
	})
	now := time.Now()
	w.e.o.Now = func() time.Time { return now }
	w.rem.Settings.Cache.MetadataTTLSeconds = 60
	type reading struct {
		status int
		header http.Header
		body   string
		req    *http.Request
	}
	question := func(path string) reading {
		t.Helper()
		cl, err := w.e.o.Clients.For(context.Background(), w.rem.Repo, w.rem.Settings)
		if err != nil {
			t.Fatal(err)
		}
		rq := Request{Remote: w.rem, Path: path, Kind: Metadata, Adapter: namingAdapter{}}
		f := &fetcher{e: w.e, cl: cl, rq: rq, st: &reqState{role: roleLeader}, fl: &flight{done: make(chan struct{})}}
		req, err := http.NewRequestWithContext(context.Background(), http.MethodHead, cl.Origin().String()+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		asked = nil
		resp, cancel, _, err := f.ask(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		defer cancel()
		defer func() { _ = resp.Body.Close() }()
		b, _ := io.ReadAll(resp.Body)
		return reading{status: resp.StatusCode, header: resp.Header, body: string(b), req: resp.Request}
	}
	sent := func(what string, want ...string) {
		t.Helper()
		if !slices.Equal(asked, want) {
			t.Errorf("%s: the upstream was asked %q, want %q", what, asked, want)
		}
	}

	for _, status := range []int{http.StatusForbidden, http.StatusNotFound, http.StatusInternalServerError} {
		head = status
		if got := question("v1/x"); got.status != status {
			t.Errorf("a HEAD answered %d is read as %d", status, got.status)
		}
		sent(http.StatusText(status), "HEAD /v1/x")
	}

	// A path that answers neither method says nothing of the upstream's others.
	head, get = http.StatusMethodNotAllowed, http.StatusNotFound
	for range 2 {
		question("none/x")
		sent("a path without a file", "HEAD /none/x", "GET /none/x")
	}
	get = http.StatusOK

	for _, status := range []int{http.StatusMethodNotAllowed, http.StatusNotImplemented} {
		head = status
		got := question("latest/x")
		sent("the first question", "HEAD /latest/x", "GET /latest/x", "GET /v1/x")
		if got.body != "" {
			t.Errorf("the body is handed on: %q", got.body)
		}
		r := got.req
		if got.status != http.StatusOK || got.header.Get("ETag") != `"v1"` || r.Method != http.MethodHead || r.URL.Path != "/v1/x" ||
			r.Response == nil || !strings.HasSuffix(r.Response.Request.URL.Path, "/latest/x") {
			t.Errorf("the adapter reads %d, %v and %s %s", got.status, got.header, r.Method, r.URL)
		}
		question("v1/x")
		sent("within the period", "GET /v1/x")
		if got := question("past/x"); got.status != http.StatusFound || got.req.Method != http.MethodHead {
			t.Errorf("a redirect to another origin is read as %d", got.status)
		}
		sent("a redirect to another origin", "GET /past/x")
		now = now.Add(time.Minute)
	}
	head = http.StatusOK
	question("v1/x")
	sent("after the period", "HEAD /v1/x")
}

// TestR_REPO_025_AHeadOfAFileIsAnsweredWhereTheUpstreamTakesNoHead: a client's HEAD of a file the remote does not hold, by the status the
// upstream gives a HEAD. After a 405 or a 501 the file is asked for once with a GET, whose head alone answers the client: a 200 with the
// length and the tag, a 404 that leaves no negative entry, the upstream's failure. Until the metadata period ends the GET goes first. Any
// other status is the HEAD's answer. The refused HEAD counts toward no circuit and is no failed download, both requests are the caller's
// upstream requests, and nothing is stored. A loopback upstream, in-memory counters, bodies of a few bytes; milliseconds.
func TestR_REPO_025_AHeadOfAFileIsAnsweredWhereTheUpstreamTakesNoHead(t *testing.T) {
	const a = "pkg/a.tgz"
	type answer struct {
		client *clientWriter
		err    *errs.Error
	}
	type world struct {
		*largeWorld
		asked     []string
		head, get int
		now       time.Time
		rec       *recordedFailures
		le        *limits.Engine
	}
	start := func(t *testing.T, head, get int) *world {
		w := &world{head: head, get: get, now: time.Now(), rec: &recordedFailures{}, le: requestsPerHour(100)}
		w.largeWorld = newLargeWorld(t, func(rw http.ResponseWriter, r *http.Request) {
			w.asked = append(w.asked, r.Method)
			rw.Header().Set("ETag", `"v1"`)
			if r.Method == http.MethodHead {
				rw.WriteHeader(w.head)
				return
			}
			rw.Header().Set("Content-Length", "6")
			rw.WriteHeader(w.get)
			_, _ = io.WriteString(rw, "a file")
		})
		w.e.o.Now = func() time.Time { return w.now }
		w.e.o.ClientFailures = w.rec
		w.rem.Settings.Cache.MetadataTTLSeconds = 60
		return w
	}
	// ask sends one client's HEAD and returns what the client reads and what the upstream was asked.
	ask := func(w *world) (answer, []string) {
		w.asked = nil
		ctx := context.Background()
		c := w.le.Begin(limits.Caller{Kind: limits.CallerAnonymous, Anonymous: true, Client: netip.MustParseAddr("198.51.100.40")}, qname.Repo{})
		cw := &clientWriter{header: http.Header{}}
		rq := w.artifact(a)
		rq.Serve = func(context.Context, http.ResponseWriter, items.Item) error { return nil }
		err := w.e.Artifact(limits.WithCharge(ctx, c), rq, cw, httptest.NewRequest(http.MethodHead, "/x", nil))
		w.le.Finish(c)
		w.le.Flush(ctx)
		ee, _ := errs.As(err)
		return answer{client: cw, err: ee}, w.asked
	}
	// The transactions of a HEAD its upstream answers at once: one that counts toward the circuit opens another.
	transactions := func(t *testing.T, head int) int64 {
		w := start(t, head, http.StatusOK)
		ask(w)
		return w.runner.n.Load()
	}
	untouched := func(t *testing.T, w *world) {
		t.Helper()
		if _, hit := w.e.neg.lookup(context.Background(), w.rem, a, ""); hit || w.items.commits.Load() != 0 {
			t.Errorf("a HEAD left a negative entry (%v) or an item (%d)", hit, w.items.commits.Load())
		}
	}

	for _, status := range []int{http.StatusMethodNotAllowed, http.StatusNotImplemented} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			w := start(t, status, http.StatusOK)
			for _, want := range [][]string{{http.MethodHead, http.MethodGet}, {http.MethodGet}} {
				got, asked := ask(w)
				h := got.client.header
				if got.err != nil || h.Get("Content-Length") != "6" || h.Get("ETag") != `"v1"` || len(got.client.body) != 0 {
					t.Fatalf("the HEAD: %v, %v, a body of %d bytes", got.err, h, len(got.client.body))
				}
				if !slices.Equal(asked, want) {
					t.Errorf("the upstream was asked %q, want %q", asked, want)
				}
			}
			w.now = w.now.Add(time.Minute)
			if _, asked := ask(w); !slices.Equal(asked, []string{http.MethodHead, http.MethodGet}) {
				t.Errorf("after the period the upstream was asked %q", asked)
			}
			if n, want := w.runner.n.Load(), 3*transactions(t, http.StatusOK); n != want || len(w.rec.got) != 0 {
				t.Errorf("three HEADs opened %d transactions, want %d without a step of the circuit; %d failed downloads", n, want, len(w.rec.got))
			}
			untouched(t, w)
		})
	}
	t.Run("both requests are the caller's", func(t *testing.T) {
		w := start(t, http.StatusMethodNotAllowed, http.StatusOK)
		w.le = requestsPerHour(2)
		if got, _ := ask(w); got.err != nil {
			t.Fatal(got.err)
		}
		if got, asked := ask(w); got.err == nil || got.err.Code != errs.CodeUpstreamLimitReached || len(asked) != 0 {
			t.Errorf("after two upstream requests of two: %v, the upstream asked %q", got.err, asked)
		}
	})
	for _, c := range []struct {
		name      string
		head, get int
		code      string
		asked     []string
		failures  int
	}{
		{"the GET finds no file", http.StatusMethodNotAllowed, http.StatusNotFound, errs.CodeNotFound, []string{http.MethodHead, http.MethodGet}, 0},
		{"the GET fails", http.StatusMethodNotAllowed, http.StatusInternalServerError, errs.CodeUpstreamError, []string{http.MethodHead, http.MethodGet}, 1},
		{"the GET is refused as the HEAD was", http.StatusMethodNotAllowed, http.StatusMethodNotAllowed, errs.CodeUpstreamUnexpectedStatus, []string{http.MethodHead, http.MethodGet}, 1},
		{"a HEAD that is forbidden", http.StatusForbidden, http.StatusOK, errs.CodeUpstreamAuthFailed, []string{http.MethodHead}, 1},
		{"a HEAD that finds no file", http.StatusNotFound, http.StatusOK, errs.CodeNotFound, []string{http.MethodHead}, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := start(t, c.head, c.get)
			for i := range int64(2) { // a file without an answer says nothing of the upstream's others
				got, asked := ask(w)
				if got.err == nil || got.err.Code != c.code || !slices.Equal(asked, c.asked) {
					t.Errorf("%v, the upstream asked %q; want %s after %q", got.err, asked, c.code, c.asked)
				}
				if c.get == http.StatusInternalServerError {
					break // its next answer is the circuit's
				}
				if n, want := w.runner.n.Load(), (i+1)*transactions(t, http.StatusNotFound); n != want {
					t.Errorf("%d transactions, want %d without a step of the circuit", n, want)
				}
			}
			if c.failures == 0 && len(w.rec.got) != 0 || c.failures > 0 && len(w.rec.got) == 0 {
				t.Errorf("%d failed downloads are recorded", len(w.rec.got))
			}
			untouched(t, w)
		})
	}
}

// TestR_GENERIC_021_WhatIsRememberedOfAnUpstreamWithoutHeadsIsBounded: another address of the repository is another upstream, a period of
// 0 remembers nothing, and the map holds a bounded number. Microseconds.
func TestR_GENERIC_021_WhatIsRememberedOfAnUpstreamWithoutHeadsIsBounded(t *testing.T) {
	var n noHeads
	now := time.Now()
	a := noHeadKey{repo: 1, upstream: "https://a.example.com/"}
	n.learn(a, now, 0)
	if n.known(a, now) {
		t.Error("a period of 0 is remembered")
	}
	n.learn(a, now, time.Minute)
	if !n.known(a, now) || n.known(a, now.Add(time.Minute)) {
		t.Error("the upstream is not remembered for its period")
	}
	if n.known(noHeadKey{repo: 1, upstream: "https://b.example.com/"}, now) || n.known(noHeadKey{repo: 2, upstream: a.upstream}, now) {
		t.Error("what one upstream takes is said of another")
	}
	for i := range int64(maxNoHeads + 10) {
		n.learn(noHeadKey{repo: 10 + i}, now, time.Minute)
	}
	if len(n.until) > maxNoHeads {
		t.Errorf("%d upstreams are remembered", len(n.until))
	}
}
