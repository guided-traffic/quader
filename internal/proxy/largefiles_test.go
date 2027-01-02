package proxy

import (
	"bytes"
	"context"
	"crypto/sha1" //nolint:gosec // G505: the test announces a SHA-1 alone, which is what it is about
	"crypto/sha256"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/proxy/upstream"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The engine's rules for a remote of large files (R-REPO-078), at the unit tier: a loopback upstream, a real spool and an item store
// whose commit the test holds. Bodies of 80 KiB, just past the withheld tail of 64 KiB; about 0.3 s in all.

// bodyOf is a body of n bytes.
func bodyOf(n int) []byte { return bytes.Repeat([]byte("q"), n) }

// spoolingItems spools a body for real and holds every commit until gate is closed (nil holds none); committing receives the path of
// each commit as it starts.
type spoolingItems struct {
	ItemStore
	spool      *blob.Spool
	gate       chan struct{}
	committing chan string
	commits    atomic.Int64
	committed  sync.Map // the paths of the commits
	// onCommit, when set, sees every commit's spec.
	onCommit func(items.CommitSpec)
}

func (s *spoolingItems) Spool(ctx context.Context, body io.Reader, o items.IngestOptions) (*items.Spooled, error) {
	return s.spool.Ingest(ctx, body, blob.IngestOptions{ContentLength: o.ContentLength, Caller: o.Caller, Arriving: o.Arriving})
}

func (s *spoolingItems) Commit(ctx context.Context, spec items.CommitSpec) (items.CommitResult, error) {
	if s.committing != nil {
		s.committing <- spec.Path.Path
	}
	if s.gate != nil {
		select {
		case <-s.gate:
		case <-ctx.Done():
			return items.CommitResult{}, ctx.Err()
		}
	}
	s.commits.Add(1)
	s.committed.Store(spec.Path.Path, true)
	if s.onCommit != nil {
		s.onCommit(spec)
	}
	return items.CommitResult{Created: true, Item: items.Item{Path: spec.Path.Path, Size: spec.Spooled.Size, Digest: spec.Spooled.SHA256}}, nil
}

func (*spoolingItems) Live(context.Context, items.RepoRef, string) (items.Item, bool, error) {
	return items.Item{}, false, nil
}

// clientWriter is the leader's own client: it keeps what reaches it and when the first byte did.
type clientWriter struct {
	mu     sync.Mutex
	header http.Header
	body   []byte
	first  time.Time
}

func (w *clientWriter) Header() http.Header { return w.header }
func (w *clientWriter) WriteHeader(int)     {}
func (w *clientWriter) Flush()              {}

func (w *clientWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(p) > 0 && w.first.IsZero() {
		w.first = time.Now()
	}
	w.body = append(w.body, p...)
	return len(p), nil
}

func (w *clientWriter) got() (int, time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.body), w.first
}

// raised records the signals the engine raises.
type raised struct {
	mu  sync.Mutex
	got []string
}

func (r *raised) Publish(area, payload string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.got = append(r.got, area+" "+payload)
}

func (*raised) Subscribe(context.Context, string, cluster.SignalHandler) (func(), error) {
	return func() {}, nil
}

func (r *raised) all() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.got...)
}

// txCounter counts the transactions the engine opens and finds nothing in them: a failure that counts toward the circuit opens one.
type txCounter struct{ n atomic.Int64 }

func (r *txCounter) InTx(context.Context, func(meta.Tx) error) error { r.n.Add(1); return nil }

// largeWorld is an engine in front of handler.
type largeWorld struct {
	e      *Engine
	rem    Remote
	items  *spoolingItems
	sig    *raised
	runner *txCounter
	reader *clientWriter // of the latest [largeWorld.miss]
}

func newLargeWorld(t *testing.T, handler http.HandlerFunc) *largeWorld {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	reg, err := cache.NewRegistry(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg := hsProxyConfig(t)
	s := repository.RemoteSettings{
		URL: srv.URL + "/", AuthMode: repository.AuthNone, OutboundProxy: repository.OutboundProxy{Mode: repository.ProxyDirect},
		ConnectTimeoutMs: 1000, ReadTimeoutMs: 5000, Limits: repository.RemoteLimits{MaxConcurrentFetches: 4},
		Cache:        repository.RemoteCache{StoreArtifacts: true, NotFoundTTLSeconds: 60},
		Availability: repository.Availability{CircuitOpenSeconds: 30},
	}
	clients, err := upstream.New(upstream.Options{Factory: outbound.New(allowLoopbackOutbound()), Caches: reg, Proxy: cfg, SafetyTTL: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	cl, err := clients.Ephemeral("r", s, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cl.Close)
	sp, err := blob.NewSpool(config.StorageSpool{Dir: t.TempDir(), MaxBytes: 16 << 20, MemoryThreshold: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	w := &largeWorld{items: &spoolingItems{spool: sp}, sig: &raised{}, runner: &txCounter{}}
	w.e, err = newEngine(Options{Runner: w.runner, Items: w.items, Caches: reg, Clients: staticClients{cl}, Config: cfg, Signals: w.sig}, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(w.e.cancel)
	w.rem = Remote{Repo: repository.Repository{ID: "7", Name: qname.Repo{Project: "it", Key: "r"}, Class: repository.Remote}, Settings: s, id: 7}
	w.e.state.Set(w.rem.id, &repoState{gone: map[string]goneMark{}})
	return w
}

// artifact is a client's request for path.
func (w *largeWorld) artifact(path string) Request {
	return Request{Remote: w.rem, Path: path, Kind: Artifact, Adapter: sharingAdapter{}, Populate: mayPopulate{}}
}

// background starts a pass's request for path as Fill runs it: the slot first, then the flights. The channel receives the context the
// request waited under once its wait ended, and the result.
func (w *largeWorld) background(t *testing.T, path string) (<-chan context.Context, <-chan flightResult) {
	t.Helper()
	rq := w.artifact(path)
	rq.Priority, rq.Ceiling = PriorityBackground, 1
	rq, sctx, release, err := w.e.holdBackground(context.Background(), rq)
	if err != nil {
		t.Fatal(err)
	}
	ended, results := make(chan context.Context, 1), make(chan flightResult, 1)
	go func() {
		defer release()
		res, _ := w.e.collapse(sctx, rq, &reqState{role: roleLeader})
		ended <- sctx
		results <- res
	}()
	return ended, results
}

// errCut is the result of a client whose answer was cut after its status line.
var errCut = errors.New("the client's answer was cut")

// client starts a client's GET of the whole file of rq. Its result is its flight's, or, where it read the arriving file, what became of
// its answer, with whether the file was stored.
func (w *largeWorld) client(rq Request) (*clientWriter, <-chan flightResult) {
	cw := &clientWriter{header: http.Header{}}
	st := &reqState{role: roleLeader, get: true, reader: cw}
	st.stream = newStream(cw, w.e.now)
	rq.Arriving = arrivingAnswer(httptest.NewRequest(http.MethodGet, "/"+rq.Path, nil))
	if !mayRead(rq) {
		st.reader = nil
	}
	results := make(chan flightResult, 1)
	go func() {
		var res flightResult
		defer func() {
			if p := recover(); p != nil {
				res = flightResult{err: errCut}
			}
			results <- res
		}()
		var end waitEnd
		if res, end = w.e.collapse(context.Background(), rq, st); end == endAnswered {
			_, res.stored = w.items.committed.Load(rq.Path)
			res.err = st.answer
		}
	}()
	return cw, results
}

// arrivingAnswer answers r from an arriving file as the format host does; nil for a request that only the stored file answers.
func arrivingAnswer(r *http.Request) *ArrivingAnswer {
	a, ok := edge.AsksArriving(r)
	if !ok {
		return nil
	}
	return &ArrivingAnswer{Tagged: a.Tagged, Suffix: a.Suffix, Serve: func(_ context.Context, rw http.ResponseWriter, f ArrivingFile) error {
		return edge.ServeArriving(rw, r, edge.ArrivingFile{Path: r.URL.Path, MediaType: f.MediaType, Size: f.Size, SHA256: f.SHA256},
			func(rng *items.Range) (io.ReadCloser, error) {
				if rng == nil {
					return f.Open(0, f.Size)
				}
				return f.Open(rng.Offset, rng.Length)
			}, edge.ServeOptions{Served: f.Served})
	}}
}

func within[T any](t *testing.T, what string, d time.Duration, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(d):
		t.Fatalf("%s did not happen within %v", what, d)
		var zero T
		return zero
	}
}

// R-REPO-078 rule 1: only the flight of the item a background slot was taken for is led in the background; a discovery document
// resolved under the slot is not, so a client that asks for it leaves the item's fetch alone.
func TestR_REPO_078_OnlyTheItemOfABackgroundSlotLeadsItsFlightInTheBackground(t *testing.T) {
	b := &bgSlot{path: "pkg/a.tgz", kind: Artifact}
	for _, c := range []struct {
		rq   Request
		want *bgSlot
	}{
		{Request{Path: "pkg/a.tgz", Kind: Artifact, slot: b}, b},
		{Request{Path: "index.json", Kind: Metadata, slot: b}, nil},
		{Request{Path: "pkg/a.tgz", Kind: Artifact}, nil},
	} {
		if got := slotLeader(c.rq); got != c.want {
			t.Errorf("%s: %p, want %p", c.rq.Path, got, c.want)
		}
	}
}

// R-REPO-078 rule 1 (Q-REPO-510): a client's request for an artifact a background fetch transfers pre-empts that fetch at once and gets
// its first byte from a fetch of its own, instead of waiting for the background transfer (or 120 s); a background fetch past its
// exchange is not pre-empted, and the client is served from its commit.
func TestR_REPO_078_AClientsRequestTakesAnArtifactFromABackgroundFetch(t *testing.T) {
	const size = 80 << 10
	var gets atomic.Int64
	w := newLargeWorld(t, func(rw http.ResponseWriter, r *http.Request) {
		n := gets.Add(1)
		rw.Header().Set("Content-Length", strconv.Itoa(size))
		if r.URL.Path == "/trickle" && n == 1 { // the background fetch: one KiB, then nothing until it is cancelled
			_, _ = rw.Write(bodyOf(1 << 10))
			rw.(http.Flusher).Flush()
			<-r.Context().Done()
			return
		}
		_, _ = rw.Write(bodyOf(size))
	})

	t.Run("R-REPO-078 the client pre-empts a background fetch in its exchange, raises no signal and streams its own fetch", func(t *testing.T) {
		ended, bgResults := w.background(t, "trickle")
		waitFor(t, func() bool { return gets.Load() == 1 })
		start := time.Now()
		cw, results := w.client(w.artifact("trickle"))
		if sctx := within(t, "the background request's end", 2*time.Second, ended); !errors.Is(context.Cause(sctx), ErrPreempted) {
			t.Fatalf("the background request ended with %v, want a pre-emption", context.Cause(sctx))
		}
		if res := within(t, "the background flight's end", 2*time.Second, bgResults); res.usable() {
			t.Fatalf("the pre-empted flight left %+v for its waiters", res)
		}
		if res := within(t, "the client's answer", 5*time.Second, results); !res.stored {
			t.Fatalf("the client's fetch: %+v", res)
		}
		n, first := cw.got()
		if n != size || first.Sub(start) > time.Second {
			t.Fatalf("the client got %d bytes, the first after %v; want %d, the first within a second", n, first.Sub(start), size)
		}
		if gets.Load() != 2 {
			t.Fatalf("the upstream saw %d requests, want the background's and the client's", gets.Load())
		}
		if got := w.sig.all(); len(got) != 0 {
			t.Fatalf("signals %v, want none: a take-over on the fetch's own replica needs none and opens no yield window (Q-REPO-604)", got)
		}
	})

	t.Run("R-REPO-078 a background fetch past its exchange is not pre-empted and the client is served from its commit", func(t *testing.T) {
		w.items.gate, w.items.committing = make(chan struct{}), make(chan string, 1)
		defer func() { w.items.gate, w.items.committing = nil, nil }()
		before, signals := gets.Load(), len(w.sig.all())
		ended, bgResults := w.background(t, "whole")
		within(t, "the background commit", 2*time.Second, w.items.committing)
		_, results := w.client(w.artifact("whole"))
		waitFor(t, func() bool {
			w.e.fmu.Lock()
			defer w.e.fmu.Unlock()
			fl := w.e.flights[flightKeyOf(w.artifact("whole"))]
			return fl != nil && fl.joined.Load() == 1
		})
		close(w.items.gate)
		if sctx := within(t, "the background request's end", 2*time.Second, ended); context.Cause(sctx) != nil && errors.Is(context.Cause(sctx), ErrPreempted) {
			t.Fatal("a background fetch past its exchange was pre-empted")
		}
		if res := within(t, "the background flight's end", 2*time.Second, bgResults); !res.stored {
			t.Fatalf("the background flight: %+v", res)
		}
		if res := within(t, "the client's answer", 2*time.Second, results); !res.stored {
			t.Fatalf("the client: %+v", res)
		}
		if gets.Load()-before != 1 || len(w.sig.all()) != signals {
			t.Fatalf("%d upstream requests and %d signals, want the background's request alone", gets.Load()-before, len(w.sig.all())-signals)
		}
	})
}

// R-REPO-078 rule 2 (Q-REPO-511): with the commit held on purpose, the leader's client of a body verified against a SHA-256 its address
// fixes receives its last byte; with a SHA-1 alone, an address that fixes nothing, or a body the gate of an unstored body refuses, the
// last 64 KiB wait for the commit.
func TestR_REPO_078_TheWithheldTailLeavesAtVerificationWhenTheAddressFixesTheDigest(t *testing.T) {
	const size = 80 << 10
	body := bodyOf(size)
	sum256, sum1 := sha256.Sum256(body), sha1.Sum(body) //nolint:gosec // G401: see the import
	w := newLargeWorld(t, func(rw http.ResponseWriter, _ *http.Request) {
		rw.Header().Set("Content-Length", strconv.Itoa(size))
		_, _ = rw.Write(body)
	})
	refusal := errs.E(errs.Forbidden, errs.CodeForbidden, "The gate refuses the body.")
	for i, c := range []struct {
		name     string
		expected Digests
		fixed    bool
		unstored func(context.Context, [32]byte) error
		early    bool
	}{
		{"a SHA-256 the address fixes", Digests{SHA256: sum256[:]}, true, nil, true},
		{"a SHA-256 the address fixes, the gate passes it", Digests{SHA256: sum256[:]}, true, func(context.Context, [32]byte) error { return nil }, true},
		{"a SHA-1 alone", Digests{SHA1: sum1[:]}, true, nil, false},
		{"a SHA-256 the address does not fix", Digests{SHA256: sum256[:]}, false, nil, false},
		{"a SHA-256 the address fixes, the gate refuses it", Digests{SHA256: sum256[:]}, true, func(context.Context, [32]byte) error { return refusal }, false},
	} {
		t.Run("R-REPO-078 "+c.name, func(t *testing.T) {
			w.items.gate, w.items.committing = make(chan struct{}), make(chan string, 1)
			rq := w.artifact("file/" + strconv.Itoa(i))
			rq.Expected, rq.AlwaysVerify, rq.DigestFixed, rq.BodyGate = c.expected, true, c.fixed, c.unstored
			cw, results := w.client(rq)
			within(t, "the commit", 2*time.Second, w.items.committing)
			if c.early {
				waitFor(t, func() bool { n, _ := cw.got(); return n == size })
			} else {
				time.Sleep(50 * time.Millisecond)
				if n, _ := cw.got(); n != size-withheldTail {
					t.Fatalf("the client has %d bytes while the commit is held, want all but the withheld tail (%d)", n, size-withheldTail)
				}
			}
			close(w.items.gate)
			want := size
			res := within(t, "the client's end", 2*time.Second, results)
			if c.unstored != nil && !c.early {
				want = size - withheldTail // a refused body never completes: its client is cut
				if !errors.Is(res.err, errCut) {
					t.Fatalf("the refused client ended %+v, want it cut", res)
				}
			} else if !res.stored {
				t.Fatalf("the client ended %+v", res)
			}
			if n, _ := cw.got(); n != want {
				t.Fatalf("the client has %d bytes after the commit, want %d", n, want)
			}
		})
	}
}

// refusing reads an upstream's 401 as missing and a 403 with the upstream's code as a refusal of the format's own.
type refusing struct{ sharingAdapter }

func (refusing) ReadRefusal(_ string, status int, h http.Header) (bool, *errs.Error) {
	switch {
	case status == http.StatusUnauthorized:
		return true, nil
	case h.Get("X-Error-Code") == "GatedRepo":
		return false, errs.E(errs.Forbidden, errs.CodeForbidden, "The model is gated.")
	}
	return false, nil
}

// R-REPO-078 rule 3 (Q-REPO-512): an adapter's reader turns an upstream's 401 into a 404 with a negative entry and a 403 into its own
// refusal, which is not cached; neither moves the circuit, and without the reader, or when it reads nothing, the 502 upstream_auth_failed
// of R-REPO-029 stands.
func TestR_REPO_078_AFormatReadsAnUpstreamsRefusalAsAnAnswerOfItsOwn(t *testing.T) {
	w := newLargeWorld(t, func(rw http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/private":
			rw.WriteHeader(http.StatusUnauthorized)
		case "/gated":
			rw.Header().Set("X-Error-Code", "GatedRepo")
			rw.WriteHeader(http.StatusForbidden)
		case "/absent":
			rw.WriteHeader(http.StatusNotFound)
		case "/failing":
			rw.WriteHeader(http.StatusServiceUnavailable)
		default:
			rw.WriteHeader(http.StatusForbidden)
		}
	})
	// txs is the number of transactions a fetch opened, its background work included: the address lookup opens one, a failure that
	// counts toward the circuit two more. The counter finds no circuit row, so the engine reads the failure as a circuit another
	// replica opened and reloads the state in the background; the count waits for that reload, else it races with it.
	var txs int64
	fetch := func(path string, a Adapter) flightResult {
		rq := w.artifact(path)
		rq.Adapter = a
		before := w.runner.n.Load()
		res, _ := w.e.fetchDirect(context.Background(), rq, &reqState{role: roleLeader}, time.Time{})
		w.e.bg.Wait()
		txs = w.runner.n.Load() - before
		return res
	}
	code := func(err error) string {
		if ee, ok := errs.As(err); ok {
			return ee.Code
		}
		return ""
	}
	fetch("absent", refusing{}) // a 404 moves no circuit: the count of its transactions is the baseline
	base := txs
	if res := fetch("private", refusing{}); !res.negative || res.err != nil || txs != base {
		t.Fatalf("a 401 the format reads as missing: %+v, %d transactions (baseline %d)", res, txs, base)
	}
	if _, hit := w.e.neg.lookup(context.Background(), w.rem, "private", ""); !hit {
		t.Fatal("a 401 the format reads as missing left no negative entry")
	}
	res := fetch("gated", refusing{})
	if res.negative || errs.KindOf(res.err) != errs.Forbidden || code(res.err) != errs.CodeForbidden || txs != base {
		t.Fatalf("a 403 the format reads as its own refusal: %+v, %d transactions (baseline %d)", res, txs, base)
	}
	if _, hit := w.e.neg.lookup(context.Background(), w.rem, "gated", ""); hit {
		t.Fatal("the format's refusal was cached as a negative entry")
	}
	if res := fetch("other", refusing{}); code(res.err) != errs.CodeUpstreamAuthFailed {
		t.Fatalf("a 403 the format reads nothing of: %+v", res)
	}
	if res := fetch("private", sharingAdapter{}); code(res.err) != errs.CodeUpstreamAuthFailed {
		t.Fatalf("a 401 without the reader: %+v", res)
	}
	// The control, last because its failure makes the next fetch load the circuit's state again: a failure that counts opens two more.
	if fetch("failing", refusing{}); txs != base+2 {
		t.Fatalf("a 503 opened %d transactions, the baseline %d: the count does not see the circuit", txs, base)
	}
}

// R-REPO-078 rule 4 (Q-REPO-513) on a client's path: the circuit a 429 opens stays open for the upstream's Retry-After, else for the t of
// the structured field RateLimit, as huggingface.co sends its wait; either is capped at the circuit's open period, and without both the
// circuit's open period applies. Unit tier, microseconds, no data.
func TestR_REPO_078_TheClientCircuitReadsTheWaitOfTheFieldRateLimit(t *testing.T) {
	const open = 10 * time.Minute
	hdr := func(kv ...string) http.Header {
		h := http.Header{}
		for i := 0; i+1 < len(kv); i += 2 {
			h.Set(kv[i], kv[i+1])
		}
		return h
	}
	for _, c := range []struct {
		name string
		h    http.Header
		want time.Duration
	}{
		{"the field's t", hdr("RateLimit", `"api";r=0;t=120`), 120 * time.Second},
		{"Retry-After wins", hdr("Retry-After", "30", "RateLimit", `"api";r=0;t=120`), 30 * time.Second},
		{"capped at the open period", hdr("RateLimit", `"api";r=0;t=3600`), open},
		{"a t of zero is one second", hdr("RateLimit", `"api";r=0;t=0`), time.Second},
		{"neither", hdr("RateLimit", `"api";r=0`), open},
	} {
		if got := retryAfterOf(c.h, open); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
