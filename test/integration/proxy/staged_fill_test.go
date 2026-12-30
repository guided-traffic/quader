//go:build integration

package proxy

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/proxy/proxytest"
	"github.com/guided-traffic/quader/internal/repository"
)

// A fill above one part is staged in the object store as an upload session is (storage.md R-STOR-118): the smallest part S3 takes is
// 5 MiB, so a body of one part and a little more is the least that shows it.

const stagedPart = 5 << 20

// stagingReplica is a replica whose fills above 5 MiB are staged, on a spool budget of 1 GiB.
func (e *env) stagingReplica(name string) *replica { return e.windowReplica(name, nil) }

// windowReplica is a stagingReplica whose proxy configuration set changes.
func (e *env) windowReplica(name string, set func(*config.Proxy)) *replica {
	return e.newReplica(name, replicaOpts{stager: true, proxy: set, storage: func(s *config.Storage) {
		s.Uploads.PartSize = stagedPart
		s.Spool.MaxBytes = 1 << 30
	}})
}

// nothingStaged fails the test while a fill's session row or a multipart upload of the test's prefix is left.
func (e *env) nothingStaged(t *testing.T) {
	t.Helper()
	waitFor(t, "the staged fill's session to end", slotsBound, func() bool {
		return e.number("SELECT count(*) FROM upload_sessions WHERE origin = 'fill'") == 0
	})
	ups, err := e.obj.ListMultipart(context.Background(), blob.UploadsPrefix(e.s3.Connections[0].KeyPrefix()))
	if err != nil {
		t.Fatal(err)
	}
	if len(ups) != 0 {
		t.Fatalf("%d multipart uploads left", len(ups))
	}
}

func fiftyGB(s *repository.RemoteSettings) {
	lim := int64(50_000_000_000)
	s.Limits.MaxArtifactBytes = &lim
}

// TestR_STOR_118_AFillAboveOnePartIsStoredThroughItsSession: the leader's client receives every byte of a body of one part and 1 KiB
// as it arrives, the stored item is the body, and a body whose digest differs stores nothing; neither leaves a session or a multipart
// upload behind.
func TestR_STOR_118_AFillAboveOnePartIsStoredThroughItsSession(t *testing.T) {
	e := newEnv(t)
	up := e.upstream()
	body := make([]byte, stagedPart+1<<10)
	_, _ = rand.Read(body)
	sum := sha256.Sum256(body)
	up.Set("/pkg/m/-/m-1.tgz", proxytest.Route{Body: body, Type: "application/octet-stream"})
	up.Set("/pkg/m/-/m-2.tgz", proxytest.Route{Body: body, Type: "application/octet-stream"})
	rem := e.remote("staged", up, fiftyGB)
	r := e.stagingReplica("a")

	w := newStreamed()
	rq := r.request(rem, "pkg/m/-/m-1.tgz", proxy.Artifact, func(rq *proxy.Request) {
		rq.Expected, rq.AlwaysVerify, rq.DigestFixed = proxy.Digests{SHA256: sum[:]}, true, true
		rq.Serve = r.serveFunc()
	})
	if err := r.engine.Artifact(context.Background(), rq, w, httptest.NewRequest(http.MethodGet, "/pkg/m/-/m-1.tgz", nil)); err != nil {
		t.Fatal(err)
	}
	if w.code != http.StatusOK || !bytes.Equal(w.body.Bytes(), body) {
		t.Fatalf("the leader's client: %d, %d of %d bytes", w.code, w.body.Len(), len(body))
	}
	if s := r.artifact(rem, "pkg/m/-/m-1.tgz"); s.status != http.StatusOK || !bytes.Equal(s.body, body) {
		t.Fatalf("the stored item: %d, %d bytes, %v", s.status, len(s.body), s.err)
	}
	if n := up.Count("GET", "/pkg/m/-/m-1.tgz"); n != 1 {
		t.Fatalf("the upstream saw %d downloads", n)
	}

	wrong := sha256.Sum256([]byte("x"))
	bad := r.artifact(rem, "pkg/m/-/m-2.tgz", func(rq *proxy.Request) {
		rq.Expected, rq.AlwaysVerify = proxy.Digests{SHA256: wrong[:]}, true
	})
	if bad.status == http.StatusOK {
		t.Fatal("a body whose digest differs was answered 200")
	}
	if n := e.number("SELECT count(*) FROM items WHERE path = 'pkg/m/-/m-2.tgz'"); n != 0 {
		t.Fatalf("a body whose digest differs was stored: %d items", n)
	}
	e.nothingStaged(t)
}

// slowClient is a client's connection that takes nothing after its status line until takes is closed.
type slowClient struct {
	*streamed
	once         sync.Once
	asked, takes chan struct{}
}

func (s *slowClient) Write(p []byte) (int, error) {
	s.once.Do(func() { close(s.asked) })
	<-s.takes
	return s.streamed.Write(p)
}

// TestR_REPO_026_AStagedFileIsReadFromItsWindowAndFromTheStore: with a window of 1 MiB, a request that joins the fetch of a body of one
// part and 1 KiB has its part while the upstream holds the last bytes, and one that began and fell behind the window gets the rest from
// the blob the fetch committed. The real stager, commit and store; one body, one second.
func TestR_REPO_026_AStagedFileIsReadFromItsWindowAndFromTheStore(t *testing.T) {
	const (
		size, sent = stagedPart + 1<<10, 2 << 20
		from       = sent - 512<<10
		path       = "pkg/m/-/m-3.tgz"
	)
	e := newEnv(t)
	up := e.upstream()
	body := make([]byte, size)
	_, _ = rand.Read(body)
	most, last := make(chan struct{}), make(chan struct{})
	up.Set("/"+path, proxytest.Route{Handler: func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", strconv.Itoa(size))
		at := 0
		for _, step := range []struct {
			to   int
			when <-chan struct{}
		}{{sent, nil}, {size - 100, most}, {size, last}} {
			if step.when != nil {
				select {
				case <-step.when:
				case <-r.Context().Done():
					return
				}
			}
			_, _ = w.Write(body[at:step.to])
			w.(http.Flusher).Flush()
			at = step.to
		}
	}})
	rem := e.remote("window", up, fiftyGB)
	r := e.windowReplica("a", func(c *config.Proxy) { c.StagedFills.ReadWindow = 1 << 20 })

	slow := &slowClient{streamed: newStreamed(), asked: make(chan struct{}), takes: make(chan struct{})}
	done := make(chan error, 1)
	go func() {
		req := httptest.NewRequest(http.MethodGet, "/"+path, nil)
		req.Header.Set("Range", "bytes="+strconv.Itoa(from)+"-")
		rq := r.request(rem, path, proxy.Artifact, func(rq *proxy.Request) { rq.Serve, rq.Arriving = r.serveFunc(), arrivingAnswer(req) })
		done <- r.engine.Artifact(context.Background(), rq, slow, req)
	}()
	<-slow.asked
	close(most)
	part := r.artifactWith(rem, http.MethodGet, path, http.Header{"Range": {"bytes=5000000-5009999"}})
	if part.status != http.StatusPartialContent || !bytes.Equal(part.body, body[5000000:5010000]) {
		t.Fatalf("a part before the end of the fetch: %d, %d bytes, %v", part.status, len(part.body), part.err)
	}
	close(last)
	close(slow.takes)
	if err := <-done; err != nil || slow.code != http.StatusPartialContent || !bytes.Equal(slow.body.Bytes(), body[from:]) {
		t.Fatalf("the reader the fetch passed: %v, %d, %d of %d bytes", err, slow.code, slow.body.Len(), size-from)
	}
	for outcome, want := range map[string]float64{"read": 1, "continued": 1, "stored": 0, "none": 0} {
		if n := r.metric("quader_remote_staged_window_readers_total", "outcome", outcome); n != want {
			t.Errorf("%v readers with the outcome %s, want %v", n, outcome, want)
		}
	}
	if n := up.Count("GET", "/"+path); n != 1 {
		t.Fatalf("the upstream saw %d downloads", n)
	}
	e.nothingStaged(t)
}

// steadyClient is a client's connection that takes each write only after a moment.
type steadyClient struct{ *streamed }

func (s steadyClient) Write(p []byte) (int, error) {
	time.Sleep(3 * time.Millisecond)
	return s.streamed.Write(p)
}

// TestR_REPO_026_TheFirstClientOfAStagedFileReadsItsWindow: with a window of 1 MiB, a named caller's GET of a whole file of three parts has
// every byte from the window its fetch waits with, and the file is stored once. The real stager, commit and store; one body of 15 MiB,
// half a second.
func TestR_REPO_026_TheFirstClientOfAStagedFileReadsItsWindow(t *testing.T) {
	const path = "pkg/m/-/m-4.tgz"
	e := newEnv(t)
	up := e.upstream()
	body := make([]byte, 3*stagedPart)
	_, _ = rand.Read(body)
	up.Set("/"+path, proxytest.Route{Body: body, Type: "application/octet-stream"})
	rem := e.remote("first", up, fiftyGB)
	r := e.windowReplica("a", func(c *config.Proxy) { c.StagedFills.ReadWindow = 1 << 20 })

	w := steadyClient{newStreamed()}
	req := httptest.NewRequest(http.MethodGet, "/"+path, nil)
	rq := r.request(rem, path, proxy.Artifact, func(rq *proxy.Request) {
		rq.Serve, rq.Arriving, rq.Caller.SpoolKey = r.serveFunc(), arrivingAnswer(req), "user:alice"
	})
	if err := r.engine.Artifact(context.Background(), rq, w, req); err != nil || w.code != http.StatusOK || !bytes.Equal(w.body.Bytes(), body) {
		t.Fatalf("the first client: %v, %d, %d of %d bytes", err, w.code, w.body.Len(), len(body))
	}
	if w.Header().Get("Accept-Ranges") != "bytes" {
		t.Fatal("the first client was written to by the fetch, not answered from the window")
	}
	if s := r.artifact(rem, path); s.status != http.StatusOK || !bytes.Equal(s.body, body) {
		t.Fatalf("the stored item: %d, %d bytes, %v", s.status, len(s.body), s.err)
	}
	if n := up.Count("GET", "/"+path); n != 1 {
		t.Fatalf("the upstream saw %d downloads", n)
	}
	e.nothingStaged(t)
}

// TestR_STOR_118_AFillOfDeclared49GBIsAdmittedOnTheChartsSpool: a body that declares 49,000,000,000 bytes is admitted on a spool budget of
// 1 GiB; the upstream sends one part and 64 KiB and breaks off, and the fill's session and its multipart upload are gone.
func TestR_STOR_118_AFillOfDeclared49GBIsAdmittedOnTheChartsSpool(t *testing.T) {
	e := newEnv(t)
	up := e.upstream()
	sent := make([]byte, stagedPart+64<<10)
	_, _ = rand.Read(sent)
	up.Set("/pkg/big/-/big-1.tgz", proxytest.Route{Handler: func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", strconv.FormatInt(49_000_000_000, 10))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(sent) // the server closes the connection short of the announced length
	}})
	rem := e.remote("big", up, fiftyGB)
	r := e.stagingReplica("a")

	s := r.artifact(rem, "pkg/big/-/big-1.tgz")
	if ee, ok := errs.As(s.err); ok && ee.Code == errs.CodeUpstreamItemTooLarge {
		t.Fatalf("the fill was refused by the spool: %v", s.err)
	}
	if n := r.obj.parts.Load(); n != 1 {
		t.Fatalf("%d parts were staged, want the one the upstream sent whole", n)
	}
	if s.status == http.StatusOK && !s.aborted {
		t.Fatalf("a cut body was answered as complete: %d bytes", len(s.body))
	}
	if n := e.number("SELECT count(*) FROM items WHERE path = 'pkg/big/-/big-1.tgz'"); n != 0 {
		t.Fatalf("a cut body was stored: %d items", n)
	}
	e.nothingStaged(t)
}
