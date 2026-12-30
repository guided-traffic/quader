package engine

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/cache"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
	"github.com/guided-traffic/quader/internal/bastion/shared"
)

// gatedBody serves its bytes up to a point, waits for the gate and serves the rest.
type gatedBody struct {
	head, tail *bytes.Reader
	gate       chan struct{}
	closed     chan struct{}
	once       sync.Once
}

func newGatedBody(b []byte, at int) *gatedBody {
	return &gatedBody{head: bytes.NewReader(b[:at]), tail: bytes.NewReader(b[at:]), gate: make(chan struct{}), closed: make(chan struct{})}
}

func (g *gatedBody) Read(p []byte) (int, error) {
	if g.head.Len() > 0 {
		return g.head.Read(p)
	}
	select {
	case <-g.gate:
	case <-g.closed:
		return 0, io.ErrClosedPipe
	}
	return g.tail.Read(p)
}

func (g *gatedBody) Close() error { g.once.Do(func() { close(g.closed) }); return nil }

// firstWrite is a recorder that tells when the first bytes of the body reach the client.
type firstWrite struct {
	*httptest.ResponseRecorder
	once  sync.Once
	wrote chan struct{}
}

func (w *firstWrite) Write(p []byte) (int, error) {
	w.once.Do(func() { close(w.wrote) })
	return w.ResponseRecorder.Write(p)
}

func eventuallyTrue(t *testing.T, within time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(within)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("not within %v: %s", within, what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// TestR_BAS_021_R_BAS_025_TheFillOutlivesTheClientThatStartedIt: the fill reads the main installation's body
// into the spool whatever the client does. A client that goes away mid-transfer leaves the entry committed and
// the budget slot freed (the body closed); the next request is a hit (Q-BAS-123).
func TestR_BAS_021_R_BAS_025_TheFillOutlivesTheClientThatStartedIt(t *testing.T) {
	s := newSiteHarness(t, options{})
	body := payload(300 << 10)
	gb := newGatedBody(body, 100<<10)
	started := make(chan struct{}, 1)
	viaSite := s.main.doFn
	s.site.artifacts[tgz] = body
	var once sync.Once
	s.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		r, err := viaSite(f)
		if err == nil && r.Marking.Class == "artifact" && f.IfNoneMatch == "" {
			once.Do(func() { r.Body = gb; started <- struct{}{} })
		}
		return r, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodGet, "https://packages.example.com"+tgz, nil).WithContext(ctx)
	req.RemoteAddr = "203.0.113.7:4711"
	req.Header.Set("Authorization", bearer(s.full))
	done := make(chan struct{})
	client := &firstWrite{ResponseRecorder: httptest.NewRecorder(), wrote: make(chan struct{})}
	go func() {
		defer close(done)
		s.e.ServeHTTP(client, req)
	}()
	<-started
	<-client.wrote // the fill has taken over the request to the main installation and streams to the client
	cancel()       // the client goes away with at most 100 KiB of 300 read
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the request did not end with its client")
	}
	if s.cache.entryCount() != 0 {
		t.Fatal("the entry exists before the body ended")
	}
	close(gb.gate)
	eventuallyTrue(t, 10*time.Second, "the fill to commit after its client left", func() bool { return s.cache.entryCount() == 1 })
	before := s.main.count()
	w := s.get(tgz, "Authorization", bearer(s.full))
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), body) {
		t.Fatalf("the next request: %d, %d bytes", w.Code, w.Body.Len())
	}
	if s.main.count() != before {
		t.Fatal("the next request went to the main installation: the fill was lost with its client")
	}
	select {
	case <-gb.closed:
	default:
		t.Fatal("the body of the fill, which holds the budget slot, was not closed")
	}
}

// TestR_BAS_025_AWaiterThatWaitsTooLongForTheLeaderAnswers503WithRetryAfter: a request that joined a fetch does
// not wait for ever behind it. After collapseWait it answers 503 busy with Retry-After: 1 and makes no
// request of its own; the leader is not affected (Q-BAS-123, security finding P3).
func TestR_BAS_025_AWaiterThatWaitsTooLongForTheLeaderAnswers503WithRetryAfter(t *testing.T) {
	s := newSiteHarness(t, options{})
	s.e.collapseWait = 200 * time.Millisecond
	body := payload(2000)
	s.site.artifacts[tgz] = body
	gate := make(chan struct{})
	viaSite := s.main.doFn
	s.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		<-gate
		return viaSite(f)
	}
	leader := make(chan *httptest.ResponseRecorder, 1)
	go func() { leader <- s.get(tgz, "Authorization", bearer(s.full)) }()
	eventuallyTrue(t, 5*time.Second, "the leader's request", func() bool { return s.main.count() == 1 })
	w := s.get(tgz, "Authorization", bearer(s.full))
	if w.Code != http.StatusServiceUnavailable || problemCode(w) != "busy" || w.Header().Get("Retry-After") != "1" {
		t.Fatalf("the waiter: %d %s %v", w.Code, w.Body, w.Header())
	}
	if counterValue(t, s.harness, "refused", "busy") != 1 {
		t.Fatal("the refusal is not counted as busy")
	}
	close(gate)
	if lw := <-leader; lw.Code != 200 || !strings.HasPrefix(lw.Body.String(), string(body[:16])) {
		t.Fatalf("the leader: %d", lw.Code)
	}
	if n := s.main.count(); n != 1 {
		t.Fatalf("%d requests to the main installation, want 1", n)
	}
}

// hookedAnswers is the shared answer store with a hook on the write of a URL answer: the write the engine makes between the main
// installation's answer and the fill's start (putURL), a round trip to Valkey on a Bastion that shares its state.
type hookedAnswers struct {
	shared.AnswerStore
	onURL func()
}

func (a *hookedAnswers) Put(ctx context.Context, kind shared.AnswerKind, key string, record []byte, ttl time.Duration) error {
	if kind == shared.AnswerURL && a.onURL != nil {
		a.onURL()
	}
	return a.AnswerStore.Put(ctx, kind, key, record, ttl)
}

// TestR_BAS_021_R_BAS_025_AClientThatLeavesWhileTheAnswerIsHandledLeavesTheFill: the request to the main installation is the
// fill's from the moment its answer is in, not from the moment the fill starts. A client that goes away while the engine still
// handles the answer (here during the write of its URL answer to the shared state, before the spool exists) leaves a fill that
// reads the body to its end and commits it; the next request is a hit.
func TestR_BAS_021_R_BAS_025_AClientThatLeavesWhileTheAnswerIsHandledLeavesTheFill(t *testing.T) {
	clock := &testClock{t: epoch}
	st := shared.NewLocal(1, clock.now)
	hooked := &hookedAnswers{AnswerStore: st.Answers}
	st.Answers, st.Shared = hooked, func() bool { return true }
	s := newSiteHarness(t, options{clock: clock, state: st})
	body := payload(8 << 10)
	gb := newGatedBody(body, 4<<10)
	s.site.artifacts[tgz] = body
	viaSite := s.main.doFn
	var once sync.Once
	s.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		r, err := viaSite(f)
		if err == nil && r.Marking.Class == "artifact" && f.IfNoneMatch == "" {
			once.Do(func() { r.Body = gb })
		}
		return r, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	left := make(chan struct{})
	var leave sync.Once
	hooked.onURL = func() { leave.Do(func() { cancel(); close(left) }) } // the client goes away in the window
	req := httptest.NewRequest(http.MethodGet, "https://packages.example.com"+tgz, nil).WithContext(ctx)
	req.RemoteAddr = "203.0.113.7:4711"
	req.Header.Set("Authorization", bearer(s.full))
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.e.ServeHTTP(httptest.NewRecorder(), req)
	}()
	select {
	case <-left:
	case <-time.After(10 * time.Second):
		t.Fatal("the engine wrote no URL answer between the main installation's answer and the fill")
	}
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the request did not end with its client")
	}
	if s.cache.entryCount() != 0 {
		t.Fatal("the entry exists before the body ended")
	}
	close(gb.gate)
	eventuallyTrue(t, 10*time.Second, "the fill to commit after its client left before it started", func() bool { return s.cache.entryCount() == 1 })
	before := s.main.count()
	w := s.get(tgz, "Authorization", bearer(s.full))
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), body) {
		t.Fatalf("the next request: %d, %d bytes", w.Code, w.Body.Len())
	}
	if s.main.count() != before {
		t.Fatal("the next request went to the main installation: the fill was lost with its client")
	}
}

// TestR_BAS_021_AClientThatLeavesBeforeTheAnswerIsInStartsNoFill: a client that goes away while the answer is still awaited ends
// the request to the main installation; when the answer arrives all the same, the fill that would take it starts nothing. No
// spool file is left, the body (which holds the budget slot) is closed, nothing is kept, and the next request fetches again.
func TestR_BAS_021_AClientThatLeavesBeforeTheAnswerIsInStartsNoFill(t *testing.T) {
	s := newSiteHarness(t, options{})
	body := payload(4 << 10)
	gb := newGatedBody(body, 1<<10)
	s.site.artifacts[tgz] = body
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	viaSite := s.main.doFn
	var once sync.Once
	s.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		r, err := viaSite(f)
		if err == nil && r.Marking.Class == "artifact" && f.IfNoneMatch == "" {
			once.Do(func() { r.Body = gb; cancel() }) // the client goes away as the answer arrives
		}
		return r, err
	}
	req := httptest.NewRequest(http.MethodGet, "https://packages.example.com"+tgz, nil).WithContext(ctx)
	req.RemoteAddr = "203.0.113.7:4711"
	req.Header.Set("Authorization", bearer(s.full))
	s.e.ServeHTTP(httptest.NewRecorder(), req)
	select {
	case <-gb.closed:
	default:
		t.Fatal("the body of the answer, which holds the budget slot, was not closed")
	}
	var spooled []string
	_ = filepath.WalkDir(s.cache.dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && strings.HasPrefix(d.Name(), "fill-") {
			spooled = append(spooled, p)
		}
		return nil
	})
	if len(spooled) != 0 || s.cache.entryCount() != 0 {
		t.Fatalf("spool files %v and %d entries after a fill that never started", spooled, s.cache.entryCount())
	}
	before := s.main.count()
	w := s.get(tgz, "Authorization", bearer(s.full))
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), body) {
		t.Fatalf("the next request: %d, %d bytes", w.Code, w.Body.Len())
	}
	if s.main.count() == before {
		t.Fatal("the next request was served without the main installation: something was kept of a fill that never started")
	}
}

// TestR_BAS_025_AnArtifactAnswerPassedThroughEndsWithItsClient: an answer a fill could have taken but that is passed through (here
// an artifact above max_object_bytes) is bound to its client again: a client that goes away mid-body ends the request to the main
// installation and closes the body that holds the budget slot, as for every other pass-through.
func TestR_BAS_025_AnArtifactAnswerPassedThroughEndsWithItsClient(t *testing.T) {
	s := newSiteHarness(t, options{cfg: []func(*configT){func(c *configT) { c.Bastion.Cache.MaxObjectBytes = 2048 }}})
	body := payload(4 << 10)
	gb := newGatedBody(body, 1<<10)
	s.site.artifacts[tgz] = body
	viaSite := s.main.doFn
	s.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		r, err := viaSite(f)
		if err == nil && r.Marking.Class == "artifact" {
			r.Body = gb
		}
		return r, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req := httptest.NewRequest(http.MethodGet, "https://packages.example.com"+tgz, nil).WithContext(ctx)
	req.RemoteAddr = "203.0.113.7:4711"
	req.Header.Set("Authorization", bearer(s.full))
	client := &firstWrite{ResponseRecorder: httptest.NewRecorder(), wrote: make(chan struct{})}
	done := make(chan any, 1)
	go func() {
		defer func() { done <- recover() }() // the cut pass-through panics with http.ErrAbortHandler, which net/http recovers
		s.e.ServeHTTP(client, req)
	}()
	<-client.wrote // the pass-through streams the first KiB and waits for the rest
	cancel()
	select {
	case v := <-done:
		if err, ok := v.(error); v != nil && (!ok || !errors.Is(err, http.ErrAbortHandler)) {
			panic(v)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the pass-through did not end with its client")
	}
	select {
	case <-gb.closed:
	default:
		t.Fatal("the body of the pass-through, which holds the budget slot, was not closed")
	}
}

// ended reports whether a request of serveAsync has ended, without waiting for it.
func ended(done <-chan bool) bool {
	select {
	case <-done:
		return true
	default:
		return false
	}
}

// passedCase is an answer the Bastion passes through without keeping it.
type passedCase struct {
	cfg    func(*configT)
	setup  func(t *testing.T, h *harness)
	class  iface.Class
	repo   string
	status int
	etag   string
	// header changes the answer's header after its length and its marking are set.
	header func(http.Header)
	// shares says that the answer marks nothing, so the later callers share the next one, a 200 that can be kept.
	shares bool
	// path is the request of the caller n and key the cache key they share.
	path func(n int) string
	key  string
}

// TestR_BAS_025_APassThroughHoldsNoOtherCallerOfItsKey: an answer the Bastion passes through without keeping it ends its flight, and
// the fetch lock of the other replicas, before its first byte reaches the leader's client. A caller that waited for it is answered
// while that client still reads, by a request of its own with its own credential; the key is then not collapsed, so of two later callers
// the second does not wait for the first one's answer; an answer that is no whole file says nothing of the file, and the later callers
// share one request. Every wait is for a state of the bubble (synctest), none for a time. Over the
// double of the main installation, the leader's body held; payloads are 4 KiB.
func TestR_BAS_025_APassThroughHoldsNoOtherCallerOfItsKey(t *testing.T) {
	const doc = "/api/clamav/upstream/clamav/daily.cvd"
	body := payload(4 << 10)
	address := `"` + sha(body) + `"`
	same := func(path string) func(int) string { return func(int) string { return path } }
	file := strings.Repeat("b", 64)
	for name, c := range map[string]passedCase{
		"an artifact above the largest object": {
			cfg:   func(c *configT) { c.Bastion.Cache.MaxObjectBytes = 2048 },
			class: iface.ClassArtifact, repo: "web/npm-all", status: http.StatusOK, etag: address, path: same(tgz), key: tgz,
		},
		"an artifact whose fill cannot be started": {
			setup: func(t *testing.T, h *harness) {
				if err := os.RemoveAll(filepath.Join(h.cache.dir, "tmp")); err != nil {
					t.Fatal(err)
				}
			},
			class: iface.ClassArtifact, repo: "web/npm-all", status: http.StatusOK, etag: address, path: same(tgz), key: tgz,
		},
		"an artifact the spool has no room for": {
			cfg: smallSpool,
			setup: func(t *testing.T, h *harness) {
				beside, err := h.cache.NewFill(cache.EntryArtifact, 1<<20-1<<10)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(beside.Abort)
			},
			class: iface.ClassArtifact, repo: "web/npm-all", status: http.StatusOK, etag: address, path: same(tgz), key: tgz,
		},
		"an artifact without a length": {
			header: func(h http.Header) { h.Del("Content-Length") },
			class:  iface.ClassArtifact, repo: "web/npm-all", status: http.StatusOK, etag: address, path: same(tgz), key: tgz,
		},
		"an artifact without a content address": {
			class: iface.ClassArtifact, repo: "web/npm-all", status: http.StatusOK, etag: `"v1"`, path: same(tgz), key: tgz,
		},
		"an artifact that varies by what cannot be keyed": {
			header: func(h http.Header) { h.Set("Vary", "Cookie") },
			class:  iface.ClassArtifact, repo: "web/npm-all", status: http.StatusOK, etag: address, path: same(tgz), key: tgz,
		},
		"an artifact's answer that is no whole file": {
			shares: true,
			class:  iface.ClassArtifact, repo: "web/npm-all", status: http.StatusPartialContent, etag: address, path: same(tgz), key: tgz,
		},
		"a document above its bound without a content address": {
			setup: func(_ *testing.T, h *harness) { h.e.docMemory = 512 },
			class: iface.ClassShared, repo: "upstream/clamav", status: http.StatusOK, etag: `"d1"`, path: same(doc), key: doc,
		},
		"the xorbs of a file above the largest object": {
			class: iface.ClassPass, repo: xetRepo, status: http.StatusPartialContent, key: xorbTarget(xetRepo, file),
			path: func(n int) string {
				return xetBase() + "xorbs/" + file + "/" + itoa(n) + "?" + grantQuery(epoch.Add(time.Hour))
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) { passedThroughAlone(t, c, body) })
		})
	}
}

// passedThroughAlone sends four requests of one key: the leader (0), a waiter (1), and once both are decided two later ones (2, 3).
func passedThroughAlone(t *testing.T, c passedCase, body []byte) {
	clock := &testClock{t: epoch}
	st := shared.NewLocal(1, clock.now)
	st.Shared = func() bool { return true }
	cfg := []func(*configT){func(c *configT) { c.Bastion.Cache.Backend = "bucket" }}
	if c.cfg != nil {
		cfg = append(cfg, c.cfg)
	}
	h := newHarness(t, options{clock: clock, state: st, cfg: cfg})
	if c.setup != nil {
		c.setup(t, h)
	}
	// The answers to the leader and to the third request wait for their gates, and the leader's body after its first KiB.
	held := newGatedBody(body, 1<<10)
	first, third := make(chan struct{}), make(chan struct{})
	open := func(ch chan struct{}) func() { return sync.OnceFunc(func() { close(ch) }) }
	openFirst, openThird, openBody := open(first), open(third), open(held.gate)
	defer func() { openFirst(); openThird(); openBody() }()
	var sent atomic.Int64
	h.main.doFn = func(mainclient.Forward) (*mainclient.Response, error) {
		n, status := sent.Add(1), c.status
		if c.shares && n > 2 {
			status = http.StatusOK
		}
		r := resp(status, marking(c.class, iface.ReadFull, c.repo, tokenSubject("t", nil)), http.Header{"Etag": {c.etag}}, string(body))
		if c.header != nil {
			c.header(r.Header)
		}
		switch n {
		case 1:
			<-first
			r.Body = held
		case 3:
			<-third
		}
		return r, nil
	}
	tokens := [4]string{}
	ask := func(n int) (*liveWriter, <-chan bool) {
		if strings.Contains(c.path(n), "?") {
			return serveAsync(h, c.path(n)) // the grant in the query is the credential
		}
		tokens[n] = bearer(newToken(t, "pat"))
		if c.shares && n >= 2 {
			tokens[n] = tokens[n-2] // known as a full reader by now, so it follows the fill without a request
		}
		return serveAsync(h, c.path(n), "Authorization", tokens[n])
	}
	answered := func(what string, w *liveWriter, want int) {
		t.Helper()
		if status, got := w.got(); status != want || !bytes.Equal(got, body) {
			t.Errorf("%s: %d with %d bytes, want %d with %d", what, status, len(got), want, len(body))
		}
	}
	whole := func(what string, w *liveWriter) { t.Helper(); answered(what, w, c.status) }

	leader, leaderDone := ask(0)
	synctest.Wait()
	waiter, waiterDone := ask(1)
	synctest.Wait()
	if n := h.main.count(); n != 1 || ended(waiterDone) {
		t.Fatalf("%d requests to the main installation before the first is answered, want the second caller to wait for it", n)
	}
	openFirst()
	synctest.Wait()
	if _, got := leader.got(); len(got) != 1<<10 || ended(leaderDone) {
		t.Fatalf("the leader holds %d bytes, want the first KiB of a transfer that goes on", len(got))
	}
	if !ended(waiterDone) {
		t.Fatal("the caller that waited is not answered while the leader's client reads")
	}
	whole("the caller that waited", waiter)
	reqs := h.main.requests()
	if len(reqs) != 2 || reqs[1].Target != c.path(1) || reqs[1].Header.Get("Authorization") != tokens[1] {
		t.Fatalf("the main installation received %+v, want a request of the waiter's own", reqs)
	}
	if free, release, err := st.Flights.TryAcquire(t.Context(), hashKey(c.key)); err != nil || !free {
		t.Fatalf("the fetch lock of the key is still held for the other replicas: %v", err)
	} else {
		release()
	}

	_, thirdDone := ask(2)
	synctest.Wait()
	fourth, fourthDone := ask(3)
	synctest.Wait()
	if ended(thirdDone) || ended(fourthDone) == c.shares {
		t.Fatalf("a later caller of the key waits for another one's answer: %v, want %v", !ended(fourthDone), c.shares)
	}
	if !c.shares {
		whole("the later caller", fourth)
	}
	openThird()
	openBody()
	synctest.Wait()
	if !ended(leaderDone) || !ended(thirdDone) {
		t.Fatal("a transfer did not end")
	}
	whole("the leader", leader)
	if c.shares {
		answered("the later caller", fourth, http.StatusOK)
		if n := h.main.count(); n != 3 {
			t.Errorf("%d requests to the main installation, want the later callers to share the third", n)
		}
	}
}

// TestR_BAS_025_AKeyThatWasPassedThroughIsKeptAgain: a pass-through marks its key for a minute, and the file's next answer can be
// kept all the same. Two callers of that minute do not wait for each other and fill at once: both are answered whole and one entry
// stands. After the minute two callers share one request again. Every wait is for a state of the bubble (synctest). Over the double of
// the main installation, the bodies held; payloads are 4 KiB.
func TestR_BAS_025_AKeyThatWasPassedThroughIsKeptAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t, options{})
		file := payload(4 << 10)
		var bodies []*gatedBody
		h.main.doFn = func(mainclient.Forward) (*mainclient.Response, error) {
			r := resp(http.StatusOK, marking(iface.ClassArtifact, iface.ReadFull, "web/npm-all", tokenSubject("t", nil)),
				http.Header{"Etag": {`"` + sha(file) + `"`}}, string(file))
			if h.main.count() == 1 {
				r.Header.Del("Content-Length") // passed through
				return r, nil
			}
			body := newGatedBody(file, 1<<10)
			h.main.mu.Lock()
			bodies = append(bodies, body)
			h.main.mu.Unlock()
			r.Body = body
			return r, nil
		}
		tokens := [2]string{newToken(t, "pat"), newToken(t, "pat")} // two full readers, known as such from the first pair on
		ask := func(n int) (*liveWriter, <-chan bool) { return serveAsync(h, tgz, "Authorization", bearer(tokens[n])) }
		release := func() {
			for _, b := range bodies {
				close(b.gate)
			}
			bodies = nil
		}
		defer release()
		// pair sends two requests, the second while the first one's body is held, and expects both whole after n requests.
		pair := func(what string, n int) {
			t.Helper()
			before := h.main.count()
			one, oneDone := ask(0)
			synctest.Wait()
			two, twoDone := ask(1)
			synctest.Wait()
			if got := h.main.count() - before; got != n || ended(oneDone) || ended(twoDone) {
				t.Fatalf("%s: %d requests while the bodies are held, want %d", what, got, n)
			}
			release()
			synctest.Wait()
			for _, w := range []*liveWriter{one, two} {
				if status, got := w.got(); status != http.StatusOK || !bytes.Equal(got, file) {
					t.Errorf("%s: %d with %d bytes, want the whole file", what, status, len(got))
				}
			}
			if got := h.main.count() - before; got != n || h.cache.entryCount() != 1 {
				t.Errorf("%s: %d requests and %d entries, want %d and 1", what, got, h.cache.entryCount(), n)
			}
		}
		if _, done := ask(0); waitDone(t, done) || h.cache.entryCount() != 0 {
			t.Fatalf("the pass-through left %d entries", h.cache.entryCount())
		}
		pair("two callers of the marked key", 2)
		h.e.dropEntry(t.Context(), tgz)
		h.clock.advance(volatileTTL + time.Second)
		pair("two callers after the mark's minute", 1)
	})
}

// stuckWriter is a client that takes no byte of the body until the gate opens.
type stuckWriter struct {
	*liveWriter
	gate chan struct{}
}

func (w *stuckWriter) Write(p []byte) (int, error) { <-w.gate; return w.liveWriter.Write(p) }

// besideAStuckLeader sends two requests of $FULL for the path at once: a leader whose client takes nothing, and a caller that waits
// for it. The main installation answers once both are under way. It returns the caller, which is to be answered by then, the leader's
// client and what lets it read.
func besideAStuckLeader(t *testing.T, s *siteHarness, path string) (caller, leader *liveWriter, read func()) {
	t.Helper()
	answer, viaSite := make(chan struct{}), s.main.doFn
	s.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		<-answer
		return viaSite(f)
	}
	client := &stuckWriter{liveWriter: newLiveWriter(), gate: make(chan struct{})}
	req := httptest.NewRequest(http.MethodGet, "https://packages.example.com"+path, nil)
	req.RemoteAddr = "203.0.113.7:4711"
	req.Header.Set("Authorization", bearer(s.full))
	go s.e.ServeHTTP(client, req)
	synctest.Wait()
	w, done := serveAsync(s.harness, path, "Authorization", bearer(s.full))
	synctest.Wait()
	close(answer)
	synctest.Wait()
	if !ended(done) {
		t.Error("the caller that waited is not answered while the leader's client takes nothing")
	}
	return w, client.liveWriter, func() { close(client.gate); synctest.Wait() }
}

// TestR_BAS_025_ALeaderThatKeepsNothingLeavesItsWaiterAFetchOfItsOwn: a document the cache cannot store ends its flight all the same.
// The caller that waited finds no entry and fetches for itself, while the leader's client takes nothing; both get the document. Over
// the double of the main installation; payloads are bytes.
func TestR_BAS_025_ALeaderThatKeepsNothingLeavesItsWaiterAFetchOfItsOwn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newSiteHarness(t, options{})
		const path, doc = "/api/npm/web/npm-all/left-pad", `{"name":"left-pad"}`
		s.site.docs[path] = doc
		s.cache.fault.SetFailPut(true)
		caller, leader, read := besideAStuckLeader(t, s, path)
		if status, got := caller.got(); status != http.StatusOK || string(got) != doc || s.main.count() != 2 || s.cache.entryCount() != 0 {
			t.Errorf("the caller that waited: %d %s with %d requests and %d entries, want the document of the second request and no entry",
				status, got, s.main.count(), s.cache.entryCount())
		}
		read()
		if status, got := leader.got(); status != http.StatusOK || string(got) != doc {
			t.Errorf("the leader: %d %s", status, got)
		}
	})
}

// TestR_BAS_025_ADocumentServedFromMemoryHoldsNoOtherCallerOfItsKey: a document's flight ends once the document is kept, not when the
// leader's client has taken it from the Bastion's memory. A caller that waited is served from the entry while that client takes
// nothing, without a second request. Over the double of the main installation; payloads are bytes.
func TestR_BAS_025_ADocumentServedFromMemoryHoldsNoOtherCallerOfItsKey(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newSiteHarness(t, options{})
		const path, doc = "/api/npm/web/npm-all/left-pad", `{"name":"left-pad"}`
		s.site.docs[path] = doc
		answer, viaSite := make(chan struct{}), s.main.doFn
		s.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
			<-answer
			return viaSite(f)
		}
		client := &stuckWriter{liveWriter: newLiveWriter(), gate: make(chan struct{})}
		req := httptest.NewRequest(http.MethodGet, "https://packages.example.com"+path, nil)
		req.RemoteAddr = "203.0.113.7:4711"
		req.Header.Set("Authorization", bearer(s.full))
		go s.e.ServeHTTP(client, req)
		synctest.Wait()
		w, done := serveAsync(s.harness, path, "Authorization", bearer(s.full))
		synctest.Wait()
		close(answer)
		synctest.Wait()
		if !ended(done) {
			t.Error("the caller that waited is not answered while the leader's client takes nothing")
		} else if status, got := w.got(); status != http.StatusOK || string(got) != doc || s.main.count() != 1 {
			t.Errorf("the caller that waited: %d %s with %d requests to the main installation, want 1", status, got, s.main.count())
		}
		close(client.gate)
		synctest.Wait()
	})
}
