//go:build integration

package proxy

import (
	"bytes"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/proxy/proxytest"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestCircuit is R-REPO-029: the classification of upstream failures, the stale copy,
// the circuit that every replica shares through PostgreSQL and the change log, and its
// probe. The second replica has no Valkey, so every bound here is the change log's.
func TestCircuit(t *testing.T) {
	t.Run("R-REPO-029 five 503 for one path count once; for five distinct paths they open the circuit for both replicas, which then serve stale and answer 503 without asking", func(t *testing.T) {
		e := newEnv(t)
		up := e.upstream()
		doc := []byte(`{"name":"cached"}`)
		up.Set("/pkg/cached", proxytest.Route{Body: doc, Type: "application/json", ETag: `"c1"`})
		rem := e.remote("circuit", up, func(s *repository.RemoteSettings) {
			s.Cache.MetadataTTLSeconds = 1
			s.Availability.FailureThreshold, s.Availability.CircuitOpenSeconds = 5, 3
		})
		a, b := e.newReplica("a", replicaOpts{valkey: vkUnreachable}), e.newReplica("b", replicaOpts{valkey: vkUnreachable})
		if s := a.metadata(rem, "pkg/cached"); s.status != 200 {
			t.Fatalf("%d", s.status)
		}
		_ = b.metadata(rem, "pkg/cached")   // b knows the repository: its gauge follows the circuit
		time.Sleep(1200 * time.Millisecond) // the stored document expires
		up.Set("/pkg/cached", proxytest.Route{Status: http.StatusServiceUnavailable})
		for i := range 5 {
			s := a.metadata(rem, "pkg/cached")
			if s.status != 200 || !bytes.Equal(s.body, doc) || s.cacheStatus() != "quader; fwd=stale; fwd-status=503; detail=served-stale" {
				t.Fatalf("failure %d: %d %q", i+1, s.status, s.cacheStatus())
			}
		}
		// One path counts once until a success (Q-REPO-498): a caller who repeats it does not open the circuit for everyone.
		if n := e.number("SELECT consecutive_failures FROM remote_upstream_state"); n != 1 {
			t.Fatalf("five failures of one path counted %d", n)
		}
		if g := a.metric("quader_remote_upstream_up", "repo", "circuit"); g != 1 {
			t.Fatalf("five failures of one path opened the circuit: quader_remote_upstream_up = %v", g)
		}
		for i := range 4 {
			p := "pkg/down-" + strconv.Itoa(i)
			up.Set("/"+p, proxytest.Route{Status: http.StatusServiceUnavailable})
			if s := a.metadata(rem, p); s.status != 502 || !strings.Contains(string(s.body), "upstream_error") {
				t.Fatalf("distinct path %d: %d %s", i+2, s.status, s.body)
			}
		}
		asked := up.Total()
		for _, r := range []*replica{a, b} {
			waitFor(t, r.name+" to hold the circuit open", slotsBound, func() bool {
				return r.metric("quader_remote_upstream_up", "repo", "circuit") == 0
			})
		}
		for _, r := range []*replica{a, b} {
			s := r.metadata(rem, "pkg/cached")
			if s.status != 200 || !bytes.Equal(s.body, doc) || s.cacheStatus() != "quader; hit; detail=served-stale" {
				t.Fatalf("%s: %d %q", r.name, s.status, s.cacheStatus())
			}
			u := r.artifact(rem, "pkg/cached/-/cached-1.tgz")
			if u.status != 503 || u.header.Get("Retry-After") == "" || !strings.Contains(string(u.body), "upstream_assumed_offline") {
				t.Fatalf("%s: %d %v %s", r.name, u.status, u.header, u.body)
			}
		}
		if up.Total() != asked {
			t.Fatalf("an open circuit sent %d requests", up.Total()-asked)
		}
		if g := b.metric("quader_remote_upstream_up", "repo", "circuit"); g != 0 {
			t.Fatalf("quader_remote_upstream_up on b = %v", g)
		}

		t.Run("R-REPO-029 a failed probe reopens the circuit, also on a path that failed before", func(t *testing.T) {
			e := e.at(t)
			waitFor(t, "the open period to pass", slotsBound, func() bool {
				return a.metadata(rem, "pkg/cached").cacheStatus() != "quader; hit; detail=served-stale"
			})
			if n := e.number("SELECT consecutive_failures FROM remote_upstream_state"); n != 6 {
				t.Fatalf("consecutive_failures = %d after the probe failed, want 6", n)
			}
			if s := a.artifact(rem, "pkg/cached/-/cached-1.tgz"); s.status != 503 || !strings.Contains(string(s.body), "upstream_assumed_offline") {
				t.Fatalf("after the failed probe: %d %s", s.status, s.body)
			}
		})

		t.Run("R-REPO-029 after the open period the first request probes, and a 200 closes the circuit for both", func(t *testing.T) {
			b := b.at(t)
			e := e.at(t)
			up.Set("/pkg/cached", proxytest.Route{Body: []byte(`{"name":"cached","v":2}`), Type: "application/json", ETag: `"c2"`})
			waitFor(t, "the open period to pass", slotsBound, func() bool {
				return a.metadata(rem, "pkg/cached").cacheStatus() != "quader; hit; detail=served-stale"
			})
			if s := a.metadata(rem, "pkg/cached"); s.status != 200 || !strings.Contains(string(s.body), `"v":2`) {
				t.Fatalf("%d %s", s.status, s.body)
			}
			waitFor(t, "b to see the circuit closed", slotsBound, func() bool { return b.metric("quader_remote_upstream_up", "repo", "circuit") == 1 })
			if n := e.number("SELECT consecutive_failures FROM remote_upstream_state"); n != 0 {
				t.Fatalf("consecutive_failures = %d after a success", n)
			}
		})
	})

	t.Run("R-REPO-029 a 401 answers 502 upstream_auth_failed, keeps the circuit closed and caches nothing negatively", func(t *testing.T) {
		e := newEnv(t)
		up := e.upstream()
		up.Set("/pkg/secret", proxytest.Route{Status: http.StatusUnauthorized})
		rem := e.remote("circuit-401", up)
		a := e.newReplica("a", replicaOpts{})
		for range 7 {
			s := a.metadata(rem, "pkg/secret")
			if s.status != 502 || !strings.Contains(string(s.body), "upstream_auth_failed") {
				t.Fatalf("%d %s", s.status, s.body)
			}
		}
		if n := up.Count("GET", "/pkg/secret"); n != 7 {
			t.Fatalf("the upstream saw %d requests: a 401 must not be negatively cached", n)
		}
		if n := e.number("SELECT count(*) FROM remote_upstream_state WHERE consecutive_failures > 0 OR open_until IS NOT NULL"); n != 0 {
			t.Fatalf("a 401 was counted toward the circuit")
		}
		if g := a.metric("quader_remote_upstream_up", "repo", "circuit-401"); g == 0 {
			t.Fatal("the circuit opened")
		}
	})

	t.Run("R-REPO-029 a 429 with Retry-After opens the circuit at once", func(t *testing.T) {
		e := newEnv(t)
		up := e.upstream()
		up.Set("/pkg/busy", proxytest.Route{Status: http.StatusTooManyRequests, Header: map[string]string{"Retry-After": "4"}})
		rem := e.remote("circuit-429", up)
		a := e.newReplica("a", replicaOpts{})
		s := a.metadata(rem, "pkg/busy")
		if s.status != 503 || s.header.Get("Retry-After") == "" {
			t.Fatalf("%d %v", s.status, s.header)
		}
		waitFor(t, "the circuit to open", slotsBound, func() bool { return a.metric("quader_remote_upstream_up", "repo", "circuit-429") == 0 })
		before := up.Total()
		for _, r := range []*replica{a, e.newReplica("b", replicaOpts{})} { // b reads the circuit and its reason from PostgreSQL
			if s := r.metadata(rem, "pkg/other"); s.status != 503 || !strings.Contains(string(s.body), "upstream_pause") || up.Total() != before {
				t.Fatalf("%s: %d %s, %d requests", r.name, s.status, s.body, up.Total()-before)
			}
		}
		waitFor(t, "the Retry-After (4 s, not the 300 s period) to pass", slotsBound, func() bool {
			up.Set("/pkg/other", proxytest.Route{Body: []byte("{}"), Type: "application/json"})
			return a.metadata(rem, "pkg/other").status == 200
		})
	})

	t.Run("R-REPO-029 a refused connection, a timeout and a content-type refusal count toward the circuit, a size refusal does not", func(t *testing.T) {
		e := newEnv(t)
		up := e.upstream()
		up.Set("/pkg/html", proxytest.Route{Body: []byte("<html>portal</html>"), Type: "text/html; charset=utf-8"})
		up.Set("/pkg/big", proxytest.Route{Body: proxytest.Body("big", 4096), Type: "application/json"})
		rem := e.remote("circuit-count", up, func(s *repository.RemoteSettings) {
			s.Availability.FailureThreshold = 100
			m := int64(1024)
			s.Limits.MaxMetadataBytes = &m
		})
		a := e.newReplica("a", replicaOpts{})
		count := func() int64 {
			return e.number("SELECT COALESCE(max(consecutive_failures), 0) FROM remote_upstream_state")
		}
		if s := a.metadata(rem, "pkg/html"); s.status != 502 || !strings.Contains(string(s.body), "upstream_content_type_blocked") {
			t.Fatalf("%d %s", s.status, s.body)
		}
		if count() != 1 {
			t.Fatalf("a blocked content type must count: %d", count())
		}
		if s := a.metadata(rem, "pkg/big"); s.status != 502 || !strings.Contains(string(s.body), "upstream_item_too_large") {
			t.Fatalf("%d %s", s.status, s.body)
		}
		if count() != 1 {
			t.Fatalf("a size refusal must not count: %d", count())
		}
		up.Close()
		if s := a.metadata(rem, "pkg/anything"); s.status != 502 || !strings.Contains(string(s.body), "upstream_unreachable") {
			t.Fatalf("%d %s", s.status, s.body)
		}
		if count() != 2 {
			t.Fatalf("a refused connection must count: %d", count())
		}
	})
}

// TestGonePackages is the upstream-gone rule of R-REPO-029 and the gone packages in memory of R-REPO-049: what the cache holds
// stays served when the upstream deletes the package (Q-REPO-494), what it does not hold is not asked of the upstream.
func TestGonePackages(t *testing.T) {
	e := newEnv(t)
	up := e.upstream()
	doc := []byte(`{"name":"gone"}`)
	tarball := proxytest.Body("gone", 100_000)
	up.Set("/pkg/gone", proxytest.Route{Body: doc, Type: "application/json"})
	up.Set("/pkg/gone/-/gone-1.0.0.tgz", proxytest.Route{Body: tarball, Type: "application/octet-stream"})
	// The upstream still answers for a file it never lists any more (a CDN's copy): a request that reaches it is a fetch.
	up.Set("/pkg/gone/-/gone-2.0.0.tgz", proxytest.Route{Body: []byte("late"), Type: "application/octet-stream"})
	rem := e.remote("gone", up, func(s *repository.RemoteSettings) {
		s.Cache.MetadataTTLSeconds, s.Cache.NotFoundTTLSeconds = 1, 2
	})
	// The second replica has no Valkey: the mark reaches it through the change area alone.
	a, b := e.newReplica("a", replicaOpts{}), e.newReplica("b", replicaOpts{valkey: vkUnreachable})

	if s := a.metadata(rem, "pkg/gone"); s.status != 200 {
		t.Fatalf("%d", s.status)
	}
	if s := a.artifact(rem, "pkg/gone/-/gone-1.0.0.tgz"); s.status != 200 || !bytes.Equal(s.body, tarball) {
		t.Fatalf("%d", s.status)
	}
	if s := b.artifact(rem, "pkg/gone/-/gone-1.0.0.tgz"); s.status != 200 {
		t.Fatalf("b: %d", s.status)
	}
	time.Sleep(1200 * time.Millisecond) // the document expires
	up.Remove("/pkg/gone")
	asked := up.Count("GET", "/pkg/gone/-/gone-1.0.0.tgz")

	t.Run("R-REPO-029 the upstream's 404 marks the stored document gone, writes proxy.upstream_gone once and the stored copy answers", func(t *testing.T) {
		e := e.at(t)
		s := a.metadata(rem, "pkg/gone")
		if s.status != 200 || !bytes.Equal(s.body, doc) || s.cacheStatus() != "quader; fwd=stale; fwd-status=404; detail=upstream-gone" {
			t.Fatalf("%d %q", s.status, s.cacheStatus())
		}
		if n := e.number("SELECT count(*) FROM remote_cache_entries WHERE upstream_gone_at IS NOT NULL"); n != 1 {
			t.Fatalf("gone marks = %d", n)
		}
		if n := len(a.rec.ofType(audit.EventProxyUpstreamGone)); n != 1 {
			t.Fatalf("proxy.upstream_gone events = %d", n)
		}
		before := up.Count("GET", "/pkg/gone")
		if s := a.metadata(rem, "pkg/gone"); s.status != 200 || s.cacheStatus() != "quader; hit; detail=upstream-gone" {
			t.Fatalf("while the negative entry stands: %d %q", s.status, s.cacheStatus())
		}
		if up.Count("GET", "/pkg/gone") != before {
			t.Fatal("the upstream was asked again while the negative entry stands")
		}
		if n := len(a.rec.ofType(audit.EventProxyUpstreamGone)); n != 1 {
			t.Fatalf("a second answer wrote a second event: %d", n)
		}
	})

	t.Run("R-REPO-029 the cached artifact stays served on both replicas, and the upstream is not asked for it", func(t *testing.T) {
		for _, r := range []*replica{a, b} {
			if s := r.artifact(rem, "pkg/gone/-/gone-1.0.0.tgz"); s.status != 200 || !bytes.Equal(s.body, tarball) {
				t.Fatalf("%s: %d", r.name, s.status)
			}
		}
		if up.Count("GET", "/pkg/gone/-/gone-1.0.0.tgz") != asked {
			t.Fatal("the upstream was asked for a cached artifact")
		}
	})

	t.Run("R-REPO-029 an artifact the cache does not hold answers 404 on both replicas within 2 s, and the upstream is not asked for it", func(t *testing.T) {
		for _, r := range []*replica{a, b} {
			// The 2 s are the promise the test is about. A HEAD stores nothing: before the mark reached the replica it is the upstream's answer.
			waitFor(t, r.name+" to know the mark", 2*time.Second, func() bool {
				return r.artifactWith(rem, http.MethodHead, "pkg/gone/-/gone-2.0.0.tgz", nil).status == 404
			})
			if s := r.artifact(rem, "pkg/gone/-/gone-2.0.0.tgz"); s.status != 404 {
				t.Fatalf("%s: %d", r.name, s.status)
			}
		}
		if n := up.Count("GET", "/pkg/gone/-/gone-2.0.0.tgz"); n != 0 {
			t.Fatalf("the upstream was asked %d times for an artifact of a gone package", n)
		}
	})

	t.Run("R-REPO-032 the cache view serves the gone package's cached artifact and its document", func(t *testing.T) {
		for _, path := range []string{"pkg/gone/-/gone-1.0.0.tgz", "pkg/gone"} {
			var s served
			if strings.HasSuffix(path, ".tgz") {
				s = b.artifactWith(rem, http.MethodGet, path, nil, func(rq *proxy.Request) { rq.Mode = proxy.CacheView })
			} else {
				s = b.metadata(rem, path, func(rq *proxy.Request) { rq.Mode = proxy.CacheView })
			}
			if s.status != 200 {
				t.Fatalf("%s: %d", path, s.status)
			}
		}
	})

	t.Run("R-REPO-025 R-REPO-029 a request for an uncached artifact alone heals the mark when the package comes back", func(t *testing.T) {
		e := e.at(t)
		up.Set("/pkg/gone", proxytest.Route{Body: doc, Type: "application/json"})
		time.Sleep(2200 * time.Millisecond) // the negative entry of the document expires
		before := up.Count("GET", "/pkg/gone")
		s := a.artifact(rem, "pkg/gone/-/gone-2.0.0.tgz")
		if s.status != 200 || string(s.body) != "late" {
			t.Fatalf("%d %s", s.status, s.body)
		}
		if n := up.Count("GET", "/pkg/gone") - before; n != 1 {
			t.Fatalf("the heal caused %d requests for the document, want 1", n)
		}
		if n := e.number("SELECT count(*) FROM remote_cache_entries WHERE upstream_gone_at IS NOT NULL"); n != 0 {
			t.Fatalf("the mark stayed: %d", n)
		}
	})
}
