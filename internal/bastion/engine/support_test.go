package engine

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/bastion/answers"
	"github.com/guided-traffic/quader/internal/bastion/budget"
	"github.com/guided-traffic/quader/internal/bastion/cache"
	"github.com/guided-traffic/quader/internal/bastion/guard"
	"github.com/guided-traffic/quader/internal/bastion/handover"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/link"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
	"github.com/guided-traffic/quader/internal/bastion/maintest"
	"github.com/guided-traffic/quader/internal/bastion/metrics"
	"github.com/guided-traffic/quader/internal/bastion/shared"
	"github.com/guided-traffic/quader/internal/bastion/throughput"
	"github.com/guided-traffic/quader/internal/config"
)

// ---- configuration ----------------------------------------------------------------------------------------

type configT = config.BastionConfig

func testConfig(t *testing.T, mods ...func(*config.BastionConfig)) *config.BastionConfig {
	t.Helper()
	l, err := config.LoadBastion(config.Options{
		File: "/etc/quader/quader.yaml", Command: config.CommandServe,
		ReadFile: func(name string) ([]byte, error) {
			if name == "/etc/quader/quader.yaml" {
				return []byte("server:\n  base_url: https://packages.example.com\nbastion:\n  main:\n    url: https://quader.example.com\n    token_file: /nonexistent\n  signing_key_file: /nonexistent\n"), nil
			}
			return nil, os.ErrNotExist
		},
	})
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	l.Config.Bastion.Cache.Volume.Dir = t.TempDir()
	for _, m := range mods {
		m(l.Config)
	}
	return l.Config
}

// ---- tokens -----------------------------------------------------------------------------------------------

func newToken(t *testing.T, typ token.Type) string {
	t.Helper()
	raw, err := token.Generate(typ)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func sha(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// ---- the main installation's double -----------------------------------------------------------------------

// recorded is one request the double of the main installation received.
type recorded struct {
	Kind   mainclient.Kind
	Class  mainclient.Class
	Method string
	Target string
	Header http.Header
	INM    string
	Body   []byte
	Addr   string
	Check  *iface.CheckRequest
	// Offer, RangeFrom and IfRange are the handover's offer and the Bastion's own continuation of a fill (R-BAS-072,
	// R-BAS-075).
	Offer     iface.HandoverOffer
	RangeFrom int64
	IfRange   string
	// ForHead is the statement that the GET answers a HEAD (R-BAS-059, Q-BAS-479).
	ForHead bool
	// Source and SourceRange are the ask for a route's source and the caller's range sent with it (Q-BAS-570).
	Source      iface.SourceAsk
	SourceRange string
}

// fakeMain is the small double of mainclient.Client the tests use: handlers answer, every request is recorded.
type fakeMain struct {
	mu       sync.Mutex
	reqs     []recorded
	refused  []string // the forwards the main installation would refuse
	doFn     func(f mainclient.Forward) (*mainclient.Response, error)
	checkFn  func(req iface.CheckRequest) (iface.CheckAnswer, error)
	delay    time.Duration
	inflight atomic.Int64
	peak     atomic.Int64
	anon     atomic.Int64
	peakAnon atomic.Int64
	// budget, when set, is taken like the real client takes it.
	budget mainclient.Budget

	// The handshake and the feed, which the real link under the engine reads.
	hs      iface.Handshake
	hsErr   error
	feedAns iface.FeedAnswer
	feedErr error
}

var _ mainclient.Client = (*fakeMain)(nil)

func (m *fakeMain) record(r recorded) {
	m.mu.Lock()
	m.reqs = append(m.reqs, r)
	m.mu.Unlock()
}

func (m *fakeMain) requests() []recorded {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]recorded(nil), m.reqs...)
}

func (m *fakeMain) count(kinds ...mainclient.Kind) int {
	n := 0
	for _, r := range m.requests() {
		if len(kinds) == 0 {
			n++
			continue
		}
		for _, k := range kinds {
			if r.Kind == k {
				n++
			}
		}
	}
	return n
}

func (m *fakeMain) Handshake(context.Context) (iface.Handshake, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.hs, m.hsErr
}

func (m *fakeMain) Feed(context.Context, iface.Cursor, int) (iface.FeedAnswer, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.feedErr != nil {
		return iface.FeedAnswer{}, m.feedErr
	}
	ans := m.feedAns
	if ans.Cursor == "" {
		ans.Cursor = iface.Cursor{At: epoch}.String()
	}
	return ans, nil
}

func (m *fakeMain) Downloads(context.Context, iface.DownloadsRequest) error { return nil }

func (m *fakeMain) enter(ctx context.Context, class mainclient.Class) (func(), error) {
	var release func()
	if m.budget != nil {
		var err error
		if release, err = m.budget.Acquire(ctx, class); err != nil {
			return nil, err
		}
	}
	bump := func(c *atomic.Int64, peak *atomic.Int64) {
		n := c.Add(1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
	}
	bump(&m.inflight, &m.peak)
	if class == mainclient.Anonymous {
		bump(&m.anon, &m.peakAnon)
	}
	return func() {
		m.inflight.Add(-1)
		if class == mainclient.Anonymous {
			m.anon.Add(-1)
		}
		if release != nil {
			release()
		}
	}, nil
}

func (m *fakeMain) Check(ctx context.Context, class mainclient.Class, req iface.CheckRequest) (iface.CheckAnswer, error) {
	done, err := m.enter(ctx, class)
	if err != nil {
		return iface.CheckAnswer{}, err
	}
	defer done()
	cp := req
	m.record(recorded{Kind: mainclient.KindCheck, Class: class, Check: &cp, Addr: req.ClientAddress})
	if m.delay > 0 {
		select {
		case <-time.After(m.delay):
		case <-ctx.Done():
			return iface.CheckAnswer{}, ctx.Err()
		}
	}
	if m.checkFn == nil {
		return iface.CheckAnswer{}, errors.New("no check handler")
	}
	return m.checkFn(req)
}

// judge keeps a forward the main installation would refuse (R-BAS-014); the harness's stop fails the test with it.
func (m *fakeMain) judge(r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if reason := maintest.Unforwardable(r.Method, r.URL.EscapedPath(), r.Header, m.hs.Formats, m.hs.BoundRepository, m.hs.BoundFormat); reason != "" {
		m.refused = append(m.refused, r.Method+" "+r.URL.EscapedPath()+": "+string(reason))
	}
}

func (m *fakeMain) Do(ctx context.Context, f mainclient.Forward) (*mainclient.Response, error) {
	done, err := m.enter(ctx, f.Class)
	if err != nil {
		return nil, err
	}
	defer done()
	// The main installation receives what the real client sends of the caller's header (mainclient.ForwardedHeader).
	f.Request = f.Request.Clone(ctx)
	f.Request.Header = mainclient.ForwardedHeader(f.Request.Header, f.Body != nil)
	m.judge(f.Request)
	r := recorded{
		Kind: f.Kind, Class: f.Class, Method: f.Request.Method, Target: f.Request.URL.RequestURI(), Header: f.Request.Header.Clone(), INM: f.IfNoneMatch, Addr: f.ClientAddress,
		Offer: f.Offer, RangeFrom: f.RangeFrom, IfRange: f.IfRange, ForHead: f.ForHead, Source: f.Source, SourceRange: f.SourceRange,
	}
	if f.Body != nil {
		r.Body, _ = io.ReadAll(f.Body)
	}
	m.record(r)
	if m.delay > 0 {
		select {
		case <-time.After(m.delay):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if m.doFn == nil {
		return nil, errors.New("no do handler")
	}
	r2, err := m.doFn(f)
	if r2 != nil && r2.Body != nil {
		r2.Body = boundBody(ctx, r2.Body)
	}
	return r2, err
}

// boundBody ends a response body with the context of its request, as the body of net/http's client does: a read after the end
// fails with the context's error, and a read the body blocks in (a pipe a test holds) is released by closing the body. Without it
// a fill whose request a hard disable or the engine's stop cancelled would read a held body for ever.
func boundBody(ctx context.Context, body io.ReadCloser) io.ReadCloser {
	b := &ctxBody{ctx: ctx, ReadCloser: body}
	b.stop = context.AfterFunc(ctx, func() { _ = body.Close() })
	return b
}

type ctxBody struct {
	io.ReadCloser
	ctx  context.Context
	stop func() bool
}

func (b *ctxBody) Read(p []byte) (int, error) {
	if err := b.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := b.ReadCloser.Read(p)
	if err != nil && err != io.EOF && b.ctx.Err() != nil {
		return n, b.ctx.Err()
	}
	return n, err
}

func (b *ctxBody) Close() error {
	b.stop()
	return b.ReadCloser.Close()
}

// resp builds a marked response.
func resp(status int, m iface.Marking, hdr http.Header, body string) *mainclient.Response {
	if hdr == nil {
		hdr = http.Header{}
	}
	m.Set(hdr)
	hdr.Set("Content-Length", fmt.Sprint(len(body)))
	return &mainclient.Response{Status: status, Header: hdr, Body: io.NopCloser(strings.NewReader(body)), Marking: m, Marked: true}
}

// resp2 builds an unmarked response (a proxy in front of the main installation).
func respUnmarked(status int, hdr http.Header, body string) *mainclient.Response {
	if hdr == nil {
		hdr = http.Header{}
	}
	return &mainclient.Response{Status: status, Header: hdr, Body: io.NopCloser(strings.NewReader(body))}
}

func marking(class iface.Class, read iface.Read, repo string, sub iface.Subject) iface.Marking {
	return iface.Marking{Class: class, Repository: repo, Read: read, Subject: sub, Interface: iface.InterfaceVersion}
}

func tokenSubject(id string, exp *time.Time) iface.Subject {
	return iface.Subject{Kind: iface.SubjectToken, TokenID: id, PrincipalID: "p-" + id, ExpiresAt: exp}
}

// ---- the cache -------------------------------------------------------------------------------------------

// testCache is the real cache of package 5 on a volume in a temporary directory, with the helpers the tests
// use to see and to change what it holds.
type testCache struct {
	*cache.Cache
	dir   string
	fault *cache.Fault
}

func newTestCache(t *testing.T, cfg *config.BastionConfig, m *metrics.Metrics, now func() time.Time) *testCache {
	t.Helper()
	signer, err := cache.NewSigner(bytes.Repeat([]byte{7}, cache.MinKeyBytes))
	if err != nil {
		t.Fatal(err)
	}
	f := &cache.Fault{}
	cc := cfg.Bastion.Cache
	cc.Backend = "volume" // a test that sets the bucket backend in the configuration (for the cross-replica lock) still runs on a volume
	c, err := cache.New(context.Background(), cc, signer, cache.Options{Metrics: m, Fault: f, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	return &testCache{Cache: c, dir: cfg.Bastion.Cache.Volume.Dir, fault: f}
}

// files lists the regular files below one top-level directory of the volume.
func (c *testCache) files(top string) []string {
	var out []string
	_ = filepath.WalkDir(filepath.Join(c.dir, top), func(p string, d os.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			out = append(out, p)
		}
		return nil
	})
	return out
}

func (c *testCache) objectCount() int { return len(c.files("sha256")) + len(c.files("documents")) }
func (c *testCache) entryCount() int  { return len(c.files("entries")) }

// objectPath is where the volume keeps the bytes of a content address.
func (c *testCache) objectPath(top, sum string) string {
	return filepath.Join(c.dir, top, sum[0:2], sum[2:4], sum)
}

// object reads the bytes of a content address from either area.
func (c *testCache) object(sum string) ([]byte, bool) {
	for _, top := range []string{"sha256", "documents"} {
		if b, err := os.ReadFile(c.objectPath(top, sum)); err == nil {
			return b, true
		}
	}
	return nil, false
}

// deleteObject removes the bytes behind an entry without touching the entry.
func (c *testCache) deleteObject(sum string) {
	for _, top := range []string{"sha256", "documents"} {
		_ = os.Remove(c.objectPath(top, sum))
	}
}

// putRaw replaces the bytes of an artifact's content address by other bytes: a replaced object.
func (c *testCache) putRaw(sum string, b []byte) {
	p := c.objectPath("sha256", sum)
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		panic(err)
	}
	if err := os.WriteFile(p, b, 0o640); err != nil {
		panic(err)
	}
}

// entryRecords returns the stored entry records by file.
func (c *testCache) entryRecords() map[string][]byte {
	out := map[string][]byte{}
	for _, p := range c.files("entries") {
		b, _ := os.ReadFile(p)
		out[p] = b
	}
	return out
}

// ---- the link, the guard and the download buffer ----------------------------------------------------------

// The link is the real one (internal/bastion/link) over the double of the main installation, on the test clock:
// the tests move it through its states the way the main installation would, with the handshake and the feed.

// handshake is the answer of a main installation that admits anonymous requests and records downloads, with the
// format table of the formats of today (R-BAS-057).
func handshake() iface.Handshake {
	return iface.Handshake{
		InterfaceVersion: iface.InterfaceVersion, ResponseBaseURL: "https://packages.example.com",
		AnonymousReads: true, RecordDownloads: true, ServerTime: epoch, Formats: formatTable(), Configuration: maintest.Configuration(false),
	}
}

// formatTable is the handshake's format table as the main installation fills it from catalog.Facts for the formats of
// today (R-BAS-057), the one maintest sends.
func formatTable() iface.HandshakeFormats { return maintest.Formats() }

// fakeGuard is a guard double: a verdict per step, and a record of what it was asked.
type fakeGuard struct {
	mu      sync.Mutex
	blocked guard.Verdict
	request guard.Verdict
	miss    guard.Verdict
	timeout guard.Verdict
	addrs   []string
	failed  []string
	misses  int
	reqs    int
	// challenges counts the requests asked for in the class challenge.
	challenges int
	// challengeHook, when set, is called once a request took the class challenge, outside the lock.
	challengeHook func()
	// class is the class of the last request asked for.
	class guard.Credentialed
	// missLimit, when positive, refuses every miss from the missLimit+1st.
	missLimit int
	// missHook, when set, is called with the number of the miss before the verdict is given, outside the lock.
	missHook func(n int)
}

func newGuard() *fakeGuard {
	return &fakeGuard{blocked: guard.Allow(), request: guard.Allow(), miss: guard.Allow(), timeout: guard.Allow()}
}

func (g *fakeGuard) Blocked(_ context.Context, addr string) guard.Verdict {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.addrs = append(g.addrs, addr)
	return g.blocked
}

func (g *fakeGuard) Request(_ context.Context, _ string, class guard.Credentialed) guard.Verdict {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.reqs++
	g.class = class
	return g.request
}

func (g *fakeGuard) Challenge(context.Context, string) guard.Verdict {
	g.mu.Lock()
	g.challenges++
	hook, v := g.challengeHook, g.request
	g.mu.Unlock()
	if hook != nil {
		hook()
	}
	return v
}

func (g *fakeGuard) Page(context.Context, string) guard.Verdict { return guard.Allow() }

func (g *fakeGuard) Miss(context.Context, string, guard.Credentialed) guard.Verdict {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.misses++
	n := g.misses
	if g.missHook != nil {
		g.mu.Unlock()
		g.missHook(n)
		g.mu.Lock()
	}
	if g.missLimit > 0 && g.misses > g.missLimit {
		return guard.Verdict{Status: 429, Code: iface.CodeRateLimited, RetryAfter: 10 * time.Second, Reason: metrics.RefusedMissLimited}
	}
	return g.miss
}

func (g *fakeGuard) AuthTimeout(context.Context, string) guard.Verdict {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.timeout
}

func (g *fakeGuard) FailedAuth(_ context.Context, addr string) {
	g.mu.Lock()
	g.failed = append(g.failed, addr)
	g.mu.Unlock()
}

func (g *fakeGuard) failedCount() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.failed)
}

type fakeDownloads struct {
	mu     sync.Mutex
	events []iface.DownloadEvent
}

func (d *fakeDownloads) Add(e iface.DownloadEvent) {
	d.mu.Lock()
	d.events = append(d.events, e)
	d.mu.Unlock()
}
func (d *fakeDownloads) SetEnabled(bool)               {}
func (d *fakeDownloads) Run(ctx context.Context) error { <-ctx.Done(); return nil }
func (d *fakeDownloads) Drain(context.Context) error   { return nil }
func (d *fakeDownloads) list() []iface.DownloadEvent {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]iface.DownloadEvent(nil), d.events...)
}

// ---- the harness ------------------------------------------------------------------------------------------

type harness struct {
	t     *testing.T
	e     *engine
	cfg   *config.BastionConfig
	main  *fakeMain
	cache *testCache
	link  *link.Link
	guard *fakeGuard
	dl    *fakeDownloads
	feed  *answers.FeedLog
	m     *metrics.Metrics
	state *shared.State
	clock *testClock
}

type testClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *testClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *testClock) advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

var epoch = time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC)

// options tweak a harness before the engine is built.
type options struct {
	cfg   []func(*config.BastionConfig)
	state *shared.State
	cache *testCache
	main  *fakeMain
	guard *fakeGuard
	// realGuard, when set, is the engine's guard instead of the double (a test that counts with guard.New).
	realGuard guard.Guard
	clock     *testClock
	m         *metrics.Metrics
	// down makes the handshake fail from the start: the link is unreachable and has never handshaken.
	down bool
	// noFeed makes the feed fail from the start, so that the link has no history and is not reachable.
	noFeed bool
	// wrapMain wraps the client the engine is given (below the link's guard), for a test that counts bodies.
	wrapMain func(mainclient.Client) mainclient.Client
	// handover is the link client of the handover per blob; nil offers none (R-BAS-074). log is the engine's logger.
	handover *handover.Client
	log      *slog.Logger
	// throughput paces a handover's direct read (R-BAS-097); nil paces nothing.
	throughput *throughput.Pacer
	// budgets charges every request at the Bastion's place (R-BAS-096); nil charges nothing.
	budgets *budget.Budgets
	// catalogue is the public catalogue the anonymous catalog reads (R-BAS-099 row 14); nil answers as one that is off.
	catalogue PublicNames
}

func newHarness(t *testing.T, o options) *harness {
	t.Helper()
	cfg := testConfig(t, o.cfg...)
	h := &harness{t: t, cfg: cfg, main: o.main, cache: o.cache, guard: o.guard, clock: o.clock, m: o.m, state: o.state}
	if h.main == nil {
		h.main = &fakeMain{}
	}
	if h.guard == nil {
		h.guard = newGuard()
	}
	if h.clock == nil {
		h.clock = &testClock{t: epoch}
	}
	if h.m == nil {
		m, err := metrics.New(nil)
		if err != nil {
			t.Fatal(err)
		}
		h.m = m
	}
	if h.state == nil {
		h.state = shared.NewLocal(1, h.clock.now)
	}
	if h.cache == nil {
		h.cache = newTestCache(t, cfg, h.m, h.clock.now)
	}
	h.main.mu.Lock()
	if h.main.hs.InterfaceVersion == 0 {
		h.main.hs = handshake()
	}
	if o.down {
		h.main.hsErr = errors.New("the main installation is down")
	}
	if o.noFeed {
		h.main.feedErr = errors.New("the feed is not available")
	}
	h.main.mu.Unlock()
	h.link = link.New(link.Options{Client: h.main, Config: link.ConfigFrom(cfg), Metrics: h.m, Now: h.clock.now})
	h.feed = h.link.Feed()
	h.dl = &fakeDownloads{}
	var client mainclient.Client = h.main
	if o.wrapMain != nil {
		client = o.wrapMain(client)
	}
	d := Deps{
		Config: cfg, Metrics: h.m, Replica: "bastion-0", Release: "test", Now: h.clock.now, Main: h.link.Guard(client),
		Cache: h.cache.Cache, Shared: h.state, Guard: h.guard, Downloads: h.dl, Link: h.link, Handover: o.handover, Log: o.log,
		Throughput: o.throughput, Budgets: o.budgets, Catalogue: o.catalogue,
	}
	if o.realGuard != nil {
		d.Guard = o.realGuard
	}
	e, err := newFlow(d)
	if err != nil {
		t.Fatal(err)
	}
	d.Link.SetSink(e.answers)
	h.e = e
	h.tick()
	// The test ends with the engine's stop, which waits for the work its requests left in the background (a fill's commit and
	// entry, a check): nothing writes into the cache's directory once the test returned and its removal began. Registered after
	// that directory (testConfig), it runs before the directory is removed.
	t.Cleanup(h.stop)
	return h
}

// stopWithin bounds how long the stop of a harness's engine may wait for its background work before the test fails.
const stopWithin = 30 * time.Second

// stop drains the engine (R-BAS-043): it returns once every fill, refresh and check the test's requests started has ended. Work
// that is still running after stopWithin fails the test, which left something blocked, instead of letting it write on.
func (h *harness) stop() {
	h.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), stopWithin)
	defer cancel()
	if err := h.e.Drain(ctx); err != nil {
		h.t.Errorf("the engine's background work still runs %s after the test: %v", stopWithin, err)
	}
	h.main.mu.Lock()
	defer h.main.mu.Unlock()
	if len(h.main.refused) > 0 {
		h.t.Errorf("the engine forwarded what the main installation refuses: %q", h.main.refused)
	}
}

// tick runs one round of the link: a handshake when due and a feed poll.
func (h *harness) tick() {
	h.t.Helper()
	h.link.Tick(context.Background())
}

// setUnreachable makes the main installation fail its handshake, or answer it again, and lets the link notice.
func (h *harness) setUnreachable(v bool) {
	h.t.Helper()
	h.main.mu.Lock()
	h.main.hsErr = nil
	if v {
		h.main.hsErr = errors.New("the main installation is down")
	}
	h.main.mu.Unlock()
	h.link.RequestHandshake()
	h.tick()
	if got := !h.link.Reachable(); got != v {
		h.t.Fatalf("unreachable = %v, want %v", got, v)
	}
}

// setAnonymous changes anonymousReads of the handshake and lets the link read it.
func (h *harness) setAnonymous(v bool) {
	h.t.Helper()
	h.main.mu.Lock()
	h.main.hs.AnonymousReads = v
	h.main.mu.Unlock()
	h.link.RequestHandshake()
	h.tick()
}

// get performs a request through the engine; header pairs are name, value.
func (h *harness) get(path string, hdr ...string) *httptest.ResponseRecorder {
	return h.do(http.MethodGet, path, nil, hdr...)
}

func (h *harness) do(method, path string, body io.Reader, hdr ...string) *httptest.ResponseRecorder {
	h.t.Helper()
	return h.doFrom("203.0.113.7", method, path, body, hdr...)
}

// doFrom sends a request as do, from the client address addr.
func (h *harness) doFrom(addr, method, path string, body io.Reader, hdr ...string) *httptest.ResponseRecorder {
	h.t.Helper()
	r := httptest.NewRequest(method, "https://packages.example.com"+path, body)
	r.RemoteAddr = net.JoinHostPort(addr, "4711")
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	w := httptest.NewRecorder()
	func() {
		// A cut response panics with http.ErrAbortHandler, which net/http's server recovers: the test that did not expect
		// it fails here, and the package's other tests still run.
		defer func() {
			if v := recover(); v != nil {
				if err, ok := v.(error); !ok || !errors.Is(err, http.ErrAbortHandler) {
					panic(v)
				}
				h.t.Errorf("%s %s: the response was cut after %d bytes", method, path, w.Body.Len())
			}
		}()
		h.e.ServeHTTP(w, r)
	}()
	return w
}

func bearer(tok string) string { return "Bearer " + tok }

// problemCode reads the code of one of the Bastion's own answers: the member code of a JSON shape, the line's prefix of the text shape.
func problemCode(w *httptest.ResponseRecorder) string {
	body := w.Body.String()
	if strings.HasPrefix(w.Header().Get("Content-Type"), "text/plain") {
		code, _, _ := strings.Cut(body, ": ")
		return code
	}
	i := strings.Index(body, `"code":"`)
	if i < 0 {
		return ""
	}
	rest := body[i+len(`"code":"`):]
	return rest[:strings.Index(rest, `"`)]
}

func counterValue(t *testing.T, h *harness, name string, labels ...string) float64 {
	t.Helper()
	var v float64
	switch name {
	case "requests":
		v = readCounter(h.m.Requests.WithLabelValues(labels...))
	case "refused":
		v = readCounter(h.m.Refused.WithLabelValues(labels...))
	case "bytes":
		v = readCounter(h.m.BytesServed.WithLabelValues(labels...))
	case "answers":
		v = readCounter(h.m.AnswersTotal.WithLabelValues(labels...))
	default:
		t.Fatalf("unknown counter %s", name)
	}
	return v
}
