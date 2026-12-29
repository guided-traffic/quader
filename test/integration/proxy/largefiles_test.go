//go:build integration

package proxy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/proxy/proxytest"
	"github.com/guided-traffic/quader/internal/remotecuration"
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
	waitFor(t, "the worker's download to reach the upstream", slotsBound, func() bool { return up.Count("GET", "/"+path) == 1 })
	up.Set("/"+path, proxytest.Route{Body: body, Type: "application/octet-stream"})

	// Rule 1: the client's request finds the flight lock held by a background download, raises flight_takeover, and leads a fetch of
	// its own once the worker released the lock, instead of waiting for the trickle's 10 s and its commit.
	w := newStreamed()
	done := make(chan error, 1)
	start := time.Now()
	go func() {
		req := httptest.NewRequest(http.MethodGet, "/"+path, nil)
		rq := clients.request(rem, path, proxy.Artifact, func(rq *proxy.Request) {
			rq.Expected, rq.AlwaysVerify, rq.DigestFixed = proxy.Digests{SHA256: sum[:]}, true, true
			rq.Serve, rq.Arriving = clients.serveFunc(), arrivingAnswer(req)
		})
		done <- clients.engine.Artifact(context.Background(), rq, w, req)
	}()
	select {
	case err := <-background:
		if !errors.Is(err, proxy.ErrPreempted) {
			t.Fatalf("the worker's download returned %v, want a pre-emption", err)
		}
	case <-time.After(slotsBound):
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
	waitFor(t, "the client's first byte", slotsBound, func() bool { _, first := w.got(); return !first.IsZero() })
	if _, first := w.got(); first.Sub(start) > 2*time.Second {
		t.Fatalf("the client's first byte came after %v", first.Sub(start))
	}

	// Rule 2: the address fixes the SHA-256 the body is verified against, so the client holds the whole body while the commit is held.
	waitFor(t, "the client's commit to be held", slotsBound, func() bool { return gate.count() == 1 })
	waitFor(t, "the client's last byte before the commit", slotsBound, func() bool { n, _ := w.got(); return n == len(body) })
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

// receivedBytes counts what a replica's downloads received.
type receivedBytes struct{ n atomic.Int64 }

func (r *receivedBytes) Begin(proxy.DownloadStart) proxy.Download { return r }
func (r *receivedBytes) Hold(string) proxy.DownloadHold           { return nil }
func (r *receivedBytes) End(string, *remotecuration.Failure)      {}
func (r *receivedBytes) Reader(rd io.Reader) io.Reader            { return io.TeeReader(rd, r) }
func (r *receivedBytes) Write(p []byte) (int, error)              { r.n.Add(int64(len(p))); return len(p), nil }

// watchedFlights counts the times a waiter found that the holder answers for its wait, and the flights it took itself. The first such
// question waits for the holder to have heard of the client: the signal has the whole wait bound for that, 120 s by default and 1 s in the
// test that sets it.
type watchedFlights struct {
	kv.FlightLock
	n, taken atomic.Int64
}

func (w *watchedFlights) Watched(ctx context.Context, f kv.FlightKey) (bool, error) {
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		ok, err := w.FlightLock.Watched(ctx, f)
		if ok {
			w.n.Add(1)
		}
		if ok || err != nil || w.n.Load() > 0 || time.Now().After(deadline) {
			return ok, err
		}
	}
}

func (w *watchedFlights) Acquire(ctx context.Context, f kv.FlightKey) (*kv.FlightHold, bool, error) {
	h, ok, err := w.FlightLock.Acquire(ctx, f)
	if ok {
		w.taken.Add(1)
	}
	return h, ok, err
}

// R-REPO-078 rule 1 across two replicas (Q-REPO-733, Q-REPO-734): a client that asks for a range gets no byte before the file is stored,
// so it leaves the worker's download alone while that moves, past proxy.fetch_wait_timeout_seconds (1 s here), and is served from the
// store. The download sends 256 bytes every 50 ms until the client's wait was renewed, then the rest. The upstream is asked once as long as
// Valkey keeps the worker's lock and answers: a lock not renewed for a second and a call given up on cost one download more (R-REPO-026,
// Q-REPO-732), and the test then says which it was. 96 KiB.
func TestR_REPO_078_ARangeOfAFileAWorkerDownloadsWaitsForTheDownload(t *testing.T) {
	e := newEnv(t)
	up := e.upstream()
	const path = "pkg/ranged/-/ranged-1.tgz"
	body := bytes.Repeat([]byte("0123456789abcdef"), 6*1024)
	renewed := make(chan struct{})
	up.Set("/"+path, proxytest.Route{Handler: func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		rest := body
		for len(rest) > 256 {
			_, _ = w.Write(rest[:256])
			w.(http.Flusher).Flush()
			rest = rest[256:]
			select {
			case <-renewed:
				_, _ = w.Write(rest)
				return
			case <-r.Context().Done():
				return
			case <-time.After(50 * time.Millisecond):
			}
		}
		_, _ = w.Write(rest)
	}})
	rem := e.remote("ranged", up)
	flights := &watchedFlights{}
	clients := e.newReplica("clients", replicaOpts{
		signals: true, proxy: func(p *config.Proxy) { p.FetchWaitTimeoutSeconds = 1 },
		flights: func(l kv.FlightLock) kv.FlightLock { flights.FlightLock = l; return flights },
	})
	got := &receivedBytes{}
	worker := e.newReplica("worker", replicaOpts{signals: true, downloads: got})
	background := make(chan error, 1)
	go func() { _, err := worker.fill(rem, path, 1); background <- err }()
	waitFor(t, "the worker's download to begin", slotsBound, func() bool { return got.n.Load() > 0 })

	w := newStreamed()
	done := make(chan error, 1)
	go func() {
		r := httptest.NewRequest(http.MethodGet, "/"+path, nil)
		r.Header.Set("Range", "bytes=16-31")
		rq := clients.request(rem, path, proxy.Artifact, func(rq *proxy.Request) { rq.Serve = clients.serveFunc() })
		done <- clients.engine.Artifact(context.Background(), rq, w, r)
	}()
	waitFor(t, "the client's wait to be renewed", slotsBound, func() bool { return flights.n.Load() > 0 })
	close(renewed)
	if err := <-background; err != nil {
		t.Fatalf("the worker's download: %v", err)
	}
	// The rig's serve point answers the stored item whole; the range is cut out of it by the host's (internal/api/edge).
	if err := <-done; err != nil || w.code != http.StatusOK || !bytes.Equal(w.body.Bytes(), body) {
		t.Fatalf("the client: %v, %d, %d bytes", err, w.code, w.body.Len())
	}
	most := 1
	if flights.taken.Load() > 0 || clients.metric("quader_flight_lock_bypass_total", "reason", "valkey_unavailable") > 0 {
		most = 2
		t.Logf("the client took the flight %d times; %s", flights.taken.Load(), bypasses(clients))
	}
	if n := up.Count("GET", "/"+path); n > most {
		t.Fatalf("the upstream saw %d downloads, want the worker's alone (%s)", n, bypasses(clients))
	}
}

// R-REPO-026 across two replicas (Q-REPO-85320): replica a fetches two files for its clients, and the upstream holds the second half of
// each. a says on both flight locks that it goes on. On replica b a request for a part of the first file waits past
// proxy.fetch_wait_timeout_seconds (1 s here) and is served from the store, with one download; one for the whole second file is answered
// from b's own fetch while a's is still held. As above, a lock not renewed for a second costs one download more, and the test says so.
// Twice 256 KiB, about 2 s.
func TestR_REPO_026_AnotherReplicaFollowsAFetchThatGoesOn(t *testing.T) {
	e := newEnv(t)
	up := e.upstream()
	const ranged, whole = "pkg/goeson/-/goeson-1.tgz", "pkg/goeson/-/goeson-2.tgz"
	body := bytes.Repeat([]byte("0123456789abcdef"), 16*1024)
	rest := make(chan struct{})
	for _, path := range []string{ranged, whole} {
		var asked atomic.Int64
		up.Set("/"+path, proxytest.Route{Handler: func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
			first := asked.Add(1) == 1
			_, _ = w.Write(body[:len(body)/2])
			if first {
				w.(http.Flusher).Flush()
				select {
				case <-rest:
				case <-r.Context().Done():
					return
				}
			}
			_, _ = w.Write(body[len(body)/2:])
		}})
	}
	rem := e.remote("goeson", up)
	bound := func(p *config.Proxy) { p.FetchWaitTimeoutSeconds = 1 }
	flights := &watchedFlights{}
	a := e.newReplica("a", replicaOpts{proxy: bound})
	b := e.newReplica("b", replicaOpts{proxy: bound, flights: func(l kv.FlightLock) kv.FlightLock { flights.FlightLock = l; return flights }})
	check := func(who string, s served) {
		t.Helper()
		if s.err != nil || s.status != http.StatusOK || !bytes.Equal(s.body, body) {
			t.Fatalf("%s: %v, %d, %d bytes", who, s.err, s.status, len(s.body))
		}
	}
	held := make(chan served, 2)
	admin := e.valkeyAdmin(a)
	for _, path := range []string{ranged, whole} {
		go func() { held <- a.artifact(rem, path) }()
	}
	for _, path := range []string{ranged, whole} {
		waitFor(t, "replica a to say that its fetch goes on", slotsBound, func() bool {
			token, ok := getKey(t, admin, e.lockKey(rem, path, ""))
			return ok && strings.HasSuffix(token, ".watched")
		})
	}

	part := make(chan served, 1)
	go func() { part <- b.artifactWith(rem, http.MethodGet, ranged, http.Header{"Range": {"bytes=16-31"}}) }()
	waitFor(t, "the part's wait to go on past the bound", slotsBound, func() bool { return flights.n.Load() > 0 })
	check("the whole file on replica b, while replica a's fetch is held", b.artifact(rem, whole))
	if n := b.metric("quader_flight_lock_bypass_total", "reason", "holder_long"); n != 1 {
		t.Fatalf("%v fetches began beside replica a's, want one (%s)", n, bypasses(b))
	}
	most := 1
	if flights.taken.Load() > 0 || b.metric("quader_flight_lock_bypass_total", "reason", "valkey_unavailable") > 0 {
		most = 2
		t.Logf("replica b took a flight %d times; %s", flights.taken.Load(), bypasses(b))
	}
	if most == 1 {
		select {
		case s := <-part:
			t.Fatalf("the part was answered %d with %d bytes before the file was stored", s.status, len(s.body))
		default:
		}
	}
	close(rest)
	for range 2 {
		check("a client of replica a", <-held)
	}
	// The rig's serve point answers the stored item whole; the range is cut out of it by the host's (internal/api/edge).
	check("the part", <-part)
	if flights.taken.Load() > 0 {
		most = 2
	}
	if n := up.Count("GET", "/"+ranged); n > most {
		t.Fatalf("the upstream saw %d downloads of the file a part was asked of, want replica a's alone (%s)", n, bypasses(b))
	}
	if n := up.Count("GET", "/"+whole); n != 2 {
		t.Fatalf("the upstream saw %d downloads of the file both replicas were asked for whole, want two", n)
	}
}

// A client that waits for a worker's almost finished download is not held by the worker's death (Q-REPO-732): the worker shortened its
// lock's expiry when it let the client wait, so the client fetches for itself a second and a poll after the last renewal, and not after
// cluster.flight_lock_ttl (30 s). The worker dies by losing its Valkey client, which ends the renewals and releases nothing. 96 KiB.
func TestR_REPO_078_AWorkerThatDiesWhileAClientWaitsHoldsItNoLonger(t *testing.T) {
	e := newEnv(t)
	up := e.upstream()
	const path = "pkg/wheel/-/wheel-1.tgz"
	body := bytes.Repeat([]byte("0123456789abcdef"), 6*1024)
	const almost = 94 << 10
	up.Set("/"+path, proxytest.Route{Handler: func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		if up.Count("GET", "/"+path) > 1 {
			_, _ = w.Write(body)
			return
		}
		_, _ = w.Write(body[:almost])
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}})
	rem := e.remote("dying", up)
	got := &receivedBytes{}
	clients := e.newReplica("clients", replicaOpts{signals: true})
	worker := e.newReplica("worker", replicaOpts{signals: true, downloads: got})
	background := make(chan error, 1)
	go func() { _, err := worker.fill(rem, path, 1); background <- err }()
	waitFor(t, "the worker's download to be almost done", slotsBound, func() bool { return got.n.Load() == almost })

	answer := make(chan served, 1)
	go func() { answer <- clients.artifact(rem, path) }()
	admin, key := e.valkeyAdmin(clients), e.lockKey(rem, path, "")
	waitFor(t, "the worker to let the client wait", slotsBound, func() bool {
		ttl, err := admin.Do(t.Context(), admin.B().Pttl().Key(key).Build()).AsInt64()
		return err == nil && ttl > 0 && ttl <= 1000
	})
	if n := up.Count("GET", "/"+path); n != 1 {
		t.Fatalf("the upstream saw %d downloads while the client waits, want the worker's alone", n)
	}
	worker.vk.Close()
	select {
	case s := <-answer:
		if s.err != nil || s.status != http.StatusOK || !bytes.Equal(s.body, body) {
			t.Fatalf("the client: %v, %d, %d bytes", s.err, s.status, len(s.body))
		}
	case <-time.After(15 * time.Second):
		t.Fatal("the client waited for the dead worker's lock")
	}
	if err := <-background; !errors.Is(err, proxy.ErrPreempted) {
		t.Fatalf("the worker's download returned %v, want that it was cut when the wait was over", err)
	}
}
