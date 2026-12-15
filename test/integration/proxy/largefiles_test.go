//go:build integration

package proxy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/proxy/proxytest"
)

// What a remote of large files needs of the engine (R-REPO-078), across two replicas that meet through PostgreSQL and Valkey.

// streamed is a client's connection: it records the bytes as they arrive and when the first one did.
type streamed struct {
	mu     sync.Mutex
	header http.Header
	code   int
	body   bytes.Buffer
	first  time.Time
}

func newStreamed() *streamed { return &streamed{header: http.Header{}} }

func (s *streamed) Header() http.Header { return s.header }

func (s *streamed) WriteHeader(code int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.code == 0 {
		s.code = code
	}
}

func (s *streamed) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.code == 0 {
		s.code = http.StatusOK
	}
	if s.first.IsZero() && len(p) > 0 {
		s.first = time.Now()
	}
	return s.body.Write(p)
}

func (s *streamed) Flush() {}

// got returns how many bytes arrived and when the first one did.
func (s *streamed) got() (int, time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.body.Len(), s.first
}

func TestR_REPO_078_AClientTakesALargeArtifactFromTheWorkersBackgroundDownload(t *testing.T) {
	e := newEnv(t)
	up := e.upstream()
	const path = "pkg/model/-/model-1.tgz"
	body := bytes.Repeat([]byte("0123456789abcdef"), 6*1024) // 96 KiB: more than the withheld 64 KiB
	sum := sha256.Sum256(body)
	// The worker's download arrives at 1 KiB per 100 ms; the client's fetch that follows it is answered at once.
	up.Set("/"+path, proxytest.Route{Body: body, Type: "application/octet-stream", Chunk: 1024, ChunkDelay: 100 * time.Millisecond})
	rem := e.remote("large", up)
	gate := newCommitGate(t, only(path))
	clients := e.newReplica("clients", replicaOpts{signals: true, items: gate.items()})
	worker := e.newReplica("worker", replicaOpts{signals: true})

	background := make(chan error, 1)
	go func() { _, err := worker.fill(rem, path, 1); background <- err }()
	waitFor(t, "the worker's download to reach the upstream", 5*time.Second, func() bool { return up.Count("GET", "/"+path) == 1 })
	up.Set("/"+path, proxytest.Route{Body: body, Type: "application/octet-stream"})

	// Rule 1: the client's request finds the flight lock held by a background download, raises flight_takeover, and leads a fetch of
	// its own once the worker released the lock, instead of waiting for the trickle's 10 s and its commit.
	w := newStreamed()
	done := make(chan error, 1)
	start := time.Now()
	go func() {
		rq := clients.request(rem, path, proxy.Artifact, func(rq *proxy.Request) {
			rq.Expected, rq.AlwaysVerify, rq.DigestFixed = proxy.Digests{SHA256: sum[:]}, true, true
			rq.Serve = clients.serveFunc()
		})
		done <- clients.engine.Artifact(context.Background(), rq, w, httptest.NewRequest(http.MethodGet, "/"+path, nil))
	}()
	select {
	case err := <-background:
		if !errors.Is(err, proxy.ErrPreempted) {
			t.Fatalf("the worker's download returned %v, want a pre-emption", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the worker did not pre-empt its download for the client")
	}
	// The take-over opens no yield window (Q-REPO-604): the worker's next background fill of the remote starts at once, where the
	// mirror_yield the take-over raised before held it back for 30 s.
	const other = "pkg/other/-/other-1.tgz"
	up.Set("/"+other, proxytest.Route{Body: []byte("tarball"), Type: "application/octet-stream"})
	next := time.Now()
	if _, err := worker.fill(rem, other, 1); err != nil || time.Since(next) > 2*time.Second {
		t.Fatalf("the worker's next background fill: %v after %v, want it stored at once", err, time.Since(next))
	}
	waitFor(t, "the client's first byte", 2*time.Second, func() bool { _, first := w.got(); return !first.IsZero() })
	if _, first := w.got(); first.Sub(start) > 2*time.Second {
		t.Fatalf("the client's first byte came after %v", first.Sub(start))
	}

	// Rule 2: the address fixes the SHA-256 the body is verified against, so the client holds the whole body while the commit is held.
	waitFor(t, "the client's commit to be held", 5*time.Second, func() bool { return gate.count() == 1 })
	waitFor(t, "the client's last byte before the commit", 2*time.Second, func() bool { n, _ := w.got(); return n == len(body) })
	select {
	case err := <-done:
		t.Fatalf("the client's request ended before the commit was let go: %v", err)
	default:
	}
	gate.let()
	if err := <-done; err != nil || w.code != http.StatusOK || !bytes.Equal(w.body.Bytes(), body) {
		t.Fatalf("the client: %v, %d, %d bytes", err, w.code, w.body.Len())
	}
	if n := up.Count("GET", "/"+path); n != 2 {
		t.Fatalf("the upstream saw %d downloads, want the worker's cut one and the client's", n)
	}
	if n := e.number("SELECT count(*) FROM items WHERE path = '" + path + "'"); n != 1 {
		t.Fatalf("items = %d", n)
	}
}
