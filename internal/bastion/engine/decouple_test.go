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
	"testing"
	"time"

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
