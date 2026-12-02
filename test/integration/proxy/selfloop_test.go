//go:build integration

package proxy

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/hopmark"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_REPO_025_TheLoopMark: a remote repository whose url names the installation's own route for that repository ends with its
// first client's miss, at once and not at a timeout, and a remote whose url names a local repository of the same installation
// serves. The remote's request carries the installation's loop mark; the installation's edge (httpserver.RefuseLoops, the stage of
// the chain) passes it on, a local repository serves it, and the remote engine refuses it with 502 upstream_loop before it joins a
// flight; the client of the outer request gets the remote's upstream error.
//
// The installation is a listener with the edge's stage in front of a router: below /local/ a document as a local repository
// serves it (the engine never sees it), every other path the engine's own Metadata for the remote and path, the way the
// installation's route is. Without the refusal before the flight the inner request would join the outer one's flight and the client
// would wait for the remote's read timeout (the test measured 1 s with a read timeout of 1 s before the mark existed); the read
// timeout here is 30 s, so an answer within 5 s is the mark's. Integration tier, a few seconds, a 16-byte document.
func TestR_REPO_025_TheLoopMark(t *testing.T) {
	e := newEnv(t)
	var self hopmark.Self
	self.Set(hopmark.Of("selfloop-" + randHex(4)))
	var (
		hits, reached, served atomic.Int64
		inner                 atomic.Value // the code the remote engine answered the inner request with
		r                     *replica
		rem                   proxy.Remote
		ready                 = make(chan struct{})
	)
	local := []byte(`{"name":"local"}`)
	route := httpserver.RefuseLoops(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if strings.HasPrefix(req.URL.Path, "/local/") {
			served.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(local)
			return
		}
		reached.Add(1)
		rq := r.request(rem, strings.TrimPrefix(req.URL.Path, "/"), proxy.Metadata)
		doc, err := r.engine.Metadata(req.Context(), rq)
		s := r.document(doc, err)
		var p struct{ Code string }
		_ = json.Unmarshal(s.body, &p)
		inner.Store(p.Code)
		for k, vs := range s.header {
			for _, v := range vs {
				w.Header().Add(k, v)
			}
		}
		w.WriteHeader(s.status)
		_, _ = w.Write(s.body)
	}))
	listener := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		hits.Add(1)
		<-ready
		route.ServeHTTP(w, req)
	}))
	t.Cleanup(listener.Close)
	timeouts := func(s *repository.RemoteSettings) { s.ConnectTimeoutMs, s.ReadTimeoutMs = 1000, 30000 }
	rem = e.remote("selfloop", e.upstream(), timeouts, func(s *repository.RemoteSettings) { s.URL = listener.URL + "/" })
	toLocal := e.remote("selfloop-local", e.upstream(), timeouts, func(s *repository.RemoteSettings) { s.URL = listener.URL + "/local/" })
	r = e.newReplica("a", replicaOpts{hop: &self})
	close(ready)

	t.Run("R-REPO-025 a remote whose upstream is itself ends at the second hop", func(t *testing.T) {
		start := time.Now()
		got := r.metadata(rem, "pkg/selfloop")
		took := time.Since(start)
		t.Logf("the client's answer after %v: %d %s; the listener was asked %d times", took, got.status, got.body, hits.Load())
		if got.status != http.StatusBadGateway || !strings.Contains(string(got.body), errs.CodeUpstreamError) {
			t.Fatalf("the client's answer is %d %s, want the remote's 502 upstream_error", got.status, got.body)
		}
		if took > 5*time.Second {
			t.Fatalf("the loop ended after %v: by a timeout, not by the mark", took)
		}
		if hits.Load() != 1 || reached.Load() != 1 || inner.Load() != errs.CodeUpstreamLoop {
			t.Fatalf("the listener was asked %d times, the remote's route reached %d times and answered %v; want once, once, %s",
				hits.Load(), reached.Load(), inner.Load(), errs.CodeUpstreamLoop)
		}
		time.Sleep(2 * time.Second)
		if later := hits.Load(); later != 1 {
			t.Fatalf("the remote asked itself %d more times after its client had the answer", later-1)
		}
	})
	t.Run("R-REPO-025 a remote whose upstream is a local repository of the same installation serves", func(t *testing.T) {
		before := hits.Load()
		got := r.metadata(toLocal, "pkg/local")
		if got.status != http.StatusOK || string(got.body) != string(local) {
			t.Fatalf("the client's answer is %d %s, want the local repository's document", got.status, got.body)
		}
		if hits.Load()-before != 1 || served.Load() != 1 {
			t.Fatalf("the listener was asked %d times and the local repository served %d times, want once each", hits.Load()-before, served.Load())
		}
	})
}
