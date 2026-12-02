//go:build integration

package proxy

import (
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

// TestR_REPO_025_ARemoteWhoseUpstreamIsItsOwnRouteEndsAtTheSecondHop: a remote repository whose url names the installation's own
// route for that repository ends with its first client's miss, at once and not at a timeout. The remote's request carries the
// installation's loop mark, and the installation's edge (httpserver.RefuseLoops, the stage of the chain) answers a request that
// carries it with 502 upstream_loop before the engine sees it; the client gets the remote's upstream error.
//
// The upstream of the remote is a listener with the edge's loop check in front of the engine's own Metadata for the same remote and
// path, the way the installation's route is. Without the mark the inner request would join the outer one's flight and the client
// would wait for the remote's read timeout (the test measured 1 s with a read timeout of 1 s before the mark existed); the read
// timeout here is 30 s, so an answer within 5 s is the mark's. Integration tier, a few seconds, no payload.
func TestR_REPO_025_ARemoteWhoseUpstreamIsItsOwnRouteEndsAtTheSecondHop(t *testing.T) {
	e := newEnv(t)
	var self hopmark.Self
	self.Set(hopmark.Of("selfloop-" + randHex(4)))
	var (
		hits, reached atomic.Int64
		r             *replica
		rem           proxy.Remote
		ready         = make(chan struct{})
	)
	route := httpserver.RefuseLoops(&self)(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		reached.Add(1)
		rq := r.request(rem, strings.TrimPrefix(req.URL.Path, "/"), proxy.Metadata)
		doc, err := r.engine.Metadata(req.Context(), rq)
		s := r.document(doc, err)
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
	rem = e.remote("selfloop", e.upstream(), func(s *repository.RemoteSettings) {
		s.URL = listener.URL + "/"
		s.ConnectTimeoutMs, s.ReadTimeoutMs = 1000, 30000
	})
	r = e.newReplica("a", replicaOpts{hop: &self})
	close(ready)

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
	if hits.Load() != 1 || reached.Load() != 0 {
		t.Fatalf("the listener was asked %d times and its route reached %d times, want once and never", hits.Load(), reached.Load())
	}
	time.Sleep(2 * time.Second)
	if later := hits.Load(); later != 1 {
		t.Fatalf("the remote asked itself %d more times after its client had the answer", later-1)
	}
}
