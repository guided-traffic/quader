package proxy

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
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
