//go:build integration

package proxy

import (
	"bytes"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/proxy/proxytest"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_REPO_043_AnArtifactNamedByItsDocumentIsFetchedAfterThatDocument is Q-REPO-552 at the engine: an artifact whose upstream
// address only its package's document gives (PyPI's hashed file paths), asked before that document, is fetched after one request of
// the document and one of the file; a file the document does not name is 404 without a request, and the address the format derives is
// never asked. Two files asked at once share the document's flight. Bodies of a few bytes; about 0.5 s.
func TestR_REPO_043_AnArtifactNamedByItsDocumentIsFetchedAfterThatDocument(t *testing.T) {
	e := newEnv(t)
	up, files := e.upstream(), e.upstream()
	wheel, a, b := []byte("wheel-bytes"), []byte("file-a"), []byte("file-b")
	files.Set("/packages/ab/cd/six-1.whl", proxytest.Route{Body: wheel, Type: "application/octet-stream"})
	files.Set("/packages/01/a.whl", proxytest.Route{Body: a, Type: "application/octet-stream"})
	files.Set("/packages/02/b.whl", proxytest.Route{Body: b, Type: "application/octet-stream"})
	up.Set("/pkg/six", proxytest.Route{Type: "application/json", Body: []byte("{}\nmap pkg/six/-/six-1.whl " + files.URL + "/packages/ab/cd/six-1.whl\n")})
	// The document of pair arrives late, so that both of its files are asked while its fetch runs.
	up.Set("/pkg/pair", proxytest.Route{Type: "application/json", Delay: 300 * time.Millisecond, Body: []byte(
		"{}\nmap pkg/pair/-/a.whl " + files.URL + "/packages/01/a.whl\nmap pkg/pair/-/b.whl " + files.URL + "/packages/02/b.whl\n")})
	rem := e.remote("docnamed", up, func(s *repository.RemoteSettings) { s.ExtraHosts = []repository.ExtraHost{{Pattern: "127.0.0.1"}} })
	r := e.newReplica("a", replicaOpts{ups: []*proxytest.Upstream{files}})
	byDocument := func(rq *proxy.Request) { rq.Adapter = &proxytest.Adapter{ByDocument: true} }

	t.Run("R-REPO-043 a file asked before its document is served after one request of each", func(t *testing.T) {
		s := r.artifact(rem, "pkg/six/-/six-1.whl", byDocument)
		if s.status != 200 || !bytes.Equal(s.body, wheel) {
			t.Fatalf("%d %s", s.status, s.body)
		}
		if d, f := up.Count("GET", "/pkg/six"), files.Count("GET", "/packages/ab/cd/six-1.whl"); d != 1 || f != 1 {
			t.Fatalf("document requests %d, file requests %d, want 1 and 1", d, f)
		}
	})
	t.Run("R-REPO-043 a file the fresh document does not name is 404 without an upstream request", func(t *testing.T) {
		before, beforeFiles := up.Total(), files.Total()
		if s := r.artifact(rem, "pkg/six/-/six-2.whl", byDocument); s.status != 404 {
			t.Fatalf("%d %s", s.status, s.body)
		}
		if up.Total() != before || files.Total() != beforeFiles {
			t.Fatalf("upstream requests %d, file host %d: the fresh document answers alone", up.Total()-before, files.Total()-beforeFiles)
		}
	})
	t.Run("R-REPO-043 a package the upstream does not have is 404, then 404 from the document's negative entry", func(t *testing.T) {
		for range 2 {
			if s := r.artifact(rem, "pkg/gone/-/gone-1.whl", byDocument); s.status != 404 {
				t.Fatalf("%d %s", s.status, s.body)
			}
		}
		if n := up.Count("GET", "/pkg/gone"); n != 1 {
			t.Fatalf("document requests %d, want 1", n)
		}
	})
	t.Run("R-REPO-043 two files asked at once join one fetch of their document", func(t *testing.T) {
		var wg sync.WaitGroup
		got := make([]served, 2)
		for i, p := range []string{"pkg/pair/-/a.whl", "pkg/pair/-/b.whl"} {
			wg.Go(func() { got[i] = r.artifact(rem, p, byDocument) })
		}
		wg.Wait()
		if got[0].status != 200 || !bytes.Equal(got[0].body, a) || got[1].status != 200 || !bytes.Equal(got[1].body, b) {
			t.Fatalf("%d %s / %d %s", got[0].status, got[0].body, got[1].status, got[1].body)
		}
		if n := up.Count("GET", "/pkg/pair"); n != 1 {
			t.Fatalf("document requests %d, want 1", n)
		}
	})
	for _, p := range []string{"/pkg/six/-/six-1.whl", "/pkg/six/-/six-2.whl", "/pkg/gone/-/gone-1.whl", "/pkg/pair/-/a.whl", "/pkg/pair/-/b.whl"} {
		if n := up.Count("", p); n != 0 {
			t.Errorf("the derived address %s was asked %d times", p, n)
		}
	}
}
