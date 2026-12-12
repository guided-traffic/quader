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

// TestR_REPO_043_AnArtifactNamedByItsDocumentIsFetchedAfterThatDocument is Q-REPO-552 and Q-REPO-570 at the engine: an artifact whose
// upstream address only its package's document gives (PyPI's hashed file paths), asked before that document, is fetched after one
// request of the document and one of the file; a file the document does not name is 404 without a request, and the address the format
// derives is never asked. Two files asked at once share the document's flight. The repository's one document (a Helm chart repository's
// index.yaml) names the archives of two packages: the second archive follows from the document the first one's fill read, its row kept
// although it equals the derived address, and an entry for a path no document names records nothing. Bodies of a few bytes; about 0.7 s.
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
	// The repository's one document names an archive on the file host and one at the address the format derives.
	charts, a1, b1 := e.upstream(), []byte("archive-a"), []byte("archive-b")
	files.Set("/releases/a-1.tgz", proxytest.Route{Body: a1, Type: "application/octet-stream"})
	charts.Set("/pkg/b/-/b-1.tgz", proxytest.Route{Body: b1, Type: "application/octet-stream"})
	charts.Set("/index.yaml", proxytest.Route{Type: "application/json", Body: []byte("{}\nmap pkg/a/-/a-1.tgz " + files.URL + "/releases/a-1.tgz\n" +
		"map pkg/b/-/b-1.tgz " + charts.URL + "/pkg/b/-/b-1.tgz\nmap pkg/c " + files.URL + "/c\n")})
	extra := func(s *repository.RemoteSettings) { s.ExtraHosts = []repository.ExtraHost{{Pattern: "127.0.0.1"}} }
	rem, repoDoc := e.remote("docnamed", up, extra), e.remote("repodoc", charts, extra)
	r := e.newReplica("a", replicaOpts{ups: []*proxytest.Upstream{files}})
	byDocument := func(rq *proxy.Request) { rq.Adapter = &proxytest.Adapter{ByDocument: true} }
	byIndex := func(rq *proxy.Request) { rq.Adapter = &proxytest.Adapter{RepoDocument: "index.yaml"} }
	row := func(path string) string {
		return e.text("SELECT m.upstream_url FROM remote_url_map m JOIN repositories r ON r.id = m.repo_id WHERE r.key = 'repodoc' AND m.path = $1", path)
	}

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
	t.Run("R-REPO-043 an archive asked before the repository's document is served after one request of each", func(t *testing.T) {
		if s := r.artifact(repoDoc, "pkg/a/-/a-1.tgz", byIndex); s.status != 200 || !bytes.Equal(s.body, a1) {
			t.Fatalf("%d %s", s.status, s.body)
		}
		if d, f := charts.Count("GET", "/index.yaml"), files.Count("GET", "/releases/a-1.tgz"); d != 1 || f != 1 {
			t.Fatalf("document requests %d, archive requests %d, want 1 and 1", d, f)
		}
	})
	t.Run("R-REPO-043 another package's archive follows from the same document, its row kept where it equals the derived address", func(t *testing.T) {
		if got := row("pkg/b/-/b-1.tgz"); got != charts.URL+"/pkg/b/-/b-1.tgz" {
			t.Fatalf("row %q", got)
		}
		if s := r.artifact(repoDoc, "pkg/b/-/b-1.tgz", byIndex); s.status != 200 || !bytes.Equal(s.body, b1) {
			t.Fatalf("%d %s", s.status, s.body)
		}
		if d := charts.Count("GET", "/index.yaml"); d != 1 {
			t.Fatalf("document requests %d, want 1", d)
		}
	})
	t.Run("R-REPO-043 an entry of the repository's document for a path no document names records no row", func(t *testing.T) {
		if got := row("pkg/c"); got != "" {
			t.Fatalf("row %q", got)
		}
	})
	for _, p := range []string{"/pkg/six/-/six-1.whl", "/pkg/six/-/six-2.whl", "/pkg/gone/-/gone-1.whl", "/pkg/pair/-/a.whl", "/pkg/pair/-/b.whl"} {
		if n := up.Count("", p); n != 0 {
			t.Errorf("the derived address %s was asked %d times", p, n)
		}
	}
	if n := charts.Count("", "/pkg/a/-/a-1.tgz"); n != 0 {
		t.Errorf("the derived address of a named archive was asked %d times", n)
	}
}
