//go:build integration

package proxy

import (
	"bytes"
	"context"
	"crypto/rand"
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
// question after a wait waits for the holder to have heard of the client first: the signal has the whole wait bound for that, 120 s by default and 1 s in
// the test that sets it. The look before the wait, which raises that signal, is answered at once.
type watchedFlights struct {
	kv.FlightLock
	n, taken atomic.Int64
	waited   atomic.Bool
}

func (w *watchedFlights) Wait(ctx context.Context, f kv.FlightKey) (kv.Outcome, error) {
	defer w.waited.Store(true)
	return w.FlightLock.Wait(ctx, f)
}

func (w *watchedFlights) Marks(ctx context.Context, f kv.FlightKey) (kv.Marks, error) {
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		m, err := w.FlightLock.Marks(ctx, f)
		if !w.waited.Load() {
			return m, err
		}
		if m.Watched {
			w.n.Add(1)
		}
		if m.Watched || err != nil || w.n.Load() > 0 || time.Now().After(deadline) {
			return m, err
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

// R-REPO-026 across two replicas (Q-REPO-85320): replica a fetches two files for its clients, a spooled one of 256 KiB and one of a part
// and 1 KiB that it stages, and the upstream holds the end of each. a says on both flight locks that it goes on. On replica b, while a's
// fetches are held, a request for a part of the first file is answered from b's own fetch once proxy.fetch_wait_timeout_seconds (1 s here)
// has ended, and one for the whole second file from b's own fetch beside a's, without a look at the stage a fills: that would last until a
// renews its claim or gives it back. Both fills of the staged file end, with one item and nothing staged.
func TestR_REPO_026_AnotherReplicaFollowsAFetchThatGoesOn(t *testing.T) {
	const (
		ranged, whole = "pkg/goeson/-/goeson-1.tgz", "pkg/goeson/-/goeson-2.tgz"
		atOnce        = 10 * time.Second // a look at the stage lasts longer
	)
	e := newEnv(t)
	up := e.upstream()
	body := make([]byte, stagedPart+1<<10)
	_, _ = rand.Read(body)
	bodies := map[string][]byte{ranged: body[:256<<10], whole: body}
	rest := make(chan struct{})
	for path, sent := range map[string]int{ranged: 128 << 10, whole: stagedPart + 512} {
		var asked atomic.Int64
		file := bodies[path]
		up.Set("/"+path, proxytest.Route{Handler: func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Length", strconv.Itoa(len(file)))
			w.Header().Set("ETag", `"v1"`) // without one no fill goes on behind a stage, and none looks at it for long
			first := asked.Add(1) == 1
			_, _ = w.Write(file[:sent])
			if first {
				w.(http.Flusher).Flush()
				select {
				case <-rest:
				case <-r.Context().Done():
					return
				}
			}
			_, _ = w.Write(file[sent:])
		}})
	}
	rem := e.remote("goeson", up, fiftyGB)
	bound := func(p *config.Proxy) { p.FetchWaitTimeoutSeconds = 1 }
	flights := &watchedFlights{}
	a := e.newReplica("a", replicaOpts{stager: true, storage: staging, proxy: bound})
	b := e.newReplica("b", replicaOpts{stager: true, storage: staging, proxy: bound, flights: func(l kv.FlightLock) kv.FlightLock {
		flights.FlightLock = l
		return flights
	}})
	check := func(who string, s served, status int, want []byte) {
		t.Helper()
		if s.err != nil || s.status != status || !bytes.Equal(s.body, want) {
			t.Fatalf("%s: %v, %d, %d of %d bytes", who, s.err, s.status, len(s.body), len(want))
		}
	}
	type answer struct {
		path string
		served
	}
	held := make(chan answer, 2)
	admin := e.valkeyAdmin(a)
	for path := range bodies {
		go func() { held <- answer{path, a.artifact(rem, path)} }()
	}
	for path := range bodies {
		waitFor(t, "replica a to say that its fetch goes on", slotsBound, func() bool {
			token, ok := getKey(t, admin, e.lockKey(rem, path, ""))
			return ok && strings.Contains(token, ".watched")
		})
	}
	waitFor(t, "replica a's first part to be staged", slotsBound, func() bool { _, received := e.stages(); return received == stagedPart })

	part := make(chan served, 1)
	go func() { part <- b.artifactWith(rem, http.MethodGet, ranged, http.Header{"Range": {"bytes=16-31"}}) }()
	began := time.Now()
	check("the whole file on replica b, while replica a's fetch is held", b.artifact(rem, whole), http.StatusOK, body)
	if took := time.Since(began); took > atOnce {
		t.Fatalf("the whole file on replica b took %s, want less than %s (%s)", took, atOnce, bypasses(b))
	} else {
		t.Logf("the whole file on replica b took %s", took)
	}
	check("the part on replica b, while replica a's fetch is held", <-part, http.StatusPartialContent, body[16:32])
	if flights.taken.Load() > 0 || b.metric("quader_flight_lock_bypass_total", "reason", "valkey_unavailable") > 0 {
		// A lock that was not renewed for a second, or a call given up on: b fetched with the lock, or without asking for it.
		t.Logf("replica b took a flight %d times; %s", flights.taken.Load(), bypasses(b))
	} else {
		for _, reason := range []string{"holder_long", "wait_timeout"} {
			if n := b.metric("quader_flight_lock_bypass_total", "reason", reason); n != 1 {
				t.Errorf("replica b fetched %v times for %s, want once (%s)", n, reason, bypasses(b))
			}
		}
	}
	select {
	case s := <-held:
		t.Fatalf("a client of replica a was answered %d with %d bytes of %s while the upstream held the file", s.status, len(s.body), s.path)
	default:
	}
	close(rest)
	for range bodies {
		s := <-held
		check("replica a's client of "+s.path, s.served, http.StatusOK, bodies[s.path])
	}
	for path := range bodies {
		if n := up.Count("GET", "/"+path); n != 2 {
			t.Errorf("the upstream saw %d downloads of %s, want one for each replica (%s)", n, path, bypasses(b))
		}
	}
	if n := e.number("SELECT count(*) FROM items WHERE kind = 'file'"); n != 2 {
		t.Errorf("%d items are stored, want one of each file", n)
	}
	e.nothingStaged(t)
}

// followedFlights counts the times a waiter found that the holder's fetch moves unpaced, and the flights it took itself.
type followedFlights struct {
	kv.FlightLock
	free, taken atomic.Int64
}

func (f *followedFlights) Marks(ctx context.Context, k kv.FlightKey) (kv.Marks, error) {
	m, err := f.FlightLock.Marks(ctx, k)
	if m.Free {
		f.free.Add(1)
	}
	return m, err
}

func (f *followedFlights) Acquire(ctx context.Context, k kv.FlightKey) (*kv.FlightHold, bool, error) {
	h, ok, err := f.FlightLock.Acquire(ctx, k)
	if ok {
		f.taken.Add(1)
	}
	return h, ok, err
}

// R-REPO-026 across two replicas (Q-REPO-142110): replica a fetches a file of 96 KiB for its client, 256 bytes every 50 ms, and says on the
// flight lock that its fetch moves unpaced. A part of it that begins at replica b's part size (1 KiB here) waits on beside that fetch
// past proxy.fetch_wait_timeout_seconds (1 s here) and has its bytes from the stored file: the upstream is asked once. The rest of the file
// comes at once when the bound has ended for the second time, about 2 s after the part was asked for.
func TestR_REPO_026_APartFarIntoAFileFollowsTheFetchOfAnotherReplica(t *testing.T) {
	const path, from = "pkg/far/-/far-1.tgz", 1 << 10
	e := newEnv(t)
	up := e.upstream()
	body := make([]byte, 96<<10)
	_, _ = rand.Read(body)
	twice := make(chan struct{})
	up.Set("/"+path, proxytest.Route{Handler: func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		rest := body
		for len(rest) > 256 {
			_, _ = w.Write(rest[:256])
			w.(http.Flusher).Flush()
			rest = rest[256:]
			select {
			case <-twice:
				_, _ = w.Write(rest)
				return
			case <-r.Context().Done():
				return
			case <-time.After(50 * time.Millisecond):
			}
		}
		_, _ = w.Write(rest)
	}})
	rem := e.remote("far", up)
	bound := func(p *config.Proxy) { p.FetchWaitTimeoutSeconds = 1 }
	flights := &followedFlights{}
	a := e.newReplica("a", replicaOpts{proxy: bound})
	b := e.newReplica("b", replicaOpts{
		stager: true, storage: func(s *config.Storage) { s.Uploads.PartSize = from }, proxy: bound,
		flights: func(l kv.FlightLock) kv.FlightLock { flights.FlightLock = l; return flights },
	})
	first, part := make(chan served, 1), make(chan served, 1)
	go func() { first <- a.artifact(rem, path) }()
	admin, key := e.valkeyAdmin(a), e.lockKey(rem, path, "")
	waitFor(t, "replica a to say that its fetch moves unpaced", slotsBound, func() bool {
		token, ok := getKey(t, admin, key)
		return ok && strings.HasSuffix(token, ".watched.free")
	})
	began := time.Now()
	go func() {
		part <- b.artifactWith(rem, http.MethodGet, path, http.Header{"Range": {"bytes=" + strconv.Itoa(from) + "-" + strconv.Itoa(from+15)}})
	}()
	// The end of the bound reads the mark, the wait that goes on reads it as it begins, and so does the next end of the bound.
	waitFor(t, "replica b's wait to go on for the second time", slotsBound, func() bool { return flights.free.Load() >= 3 || len(part) == 1 })
	t.Logf("replica b's bound ended twice after %s", time.Since(began))
	close(twice)
	// The rig's serve point answers the stored item whole; only a fetch of b's own, which the count below judges, answers the range.
	if s := <-part; s.err != nil || !bytes.Equal(s.body, body) && !bytes.Equal(s.body, body[from:from+16]) {
		t.Fatalf("the part on replica b: %v, %d, %d bytes", s.err, s.status, len(s.body))
	}
	if s := <-first; s.err != nil || s.status != http.StatusOK || !bytes.Equal(s.body, body) {
		t.Fatalf("the file on replica a: %v, %d, %d bytes", s.err, s.status, len(s.body))
	}
	most := 1
	if flights.taken.Load() > 0 || b.metric("quader_flight_lock_bypass_total", "reason", "valkey_unavailable") > 0 {
		// A lock that was not renewed for a second, or a call given up on: b fetched with the lock, or without asking for it.
		most = 2
		t.Logf("replica b took the flight %d times; %s", flights.taken.Load(), bypasses(b))
	}
	if n := up.Count("GET", "/"+path); n > most {
		t.Fatalf("the upstream saw %d downloads, want replica a's alone (%s)", n, bypasses(b))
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
