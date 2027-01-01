package proxy

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/proxy/upstream"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// countingRunner counts the transactions the engine opens and runs none: the repository's circuit of R-REPO-029 is written only
// in one, so a count of zero proves that it was not moved.
type countingRunner struct{ n atomic.Int32 }

func (r *countingRunner) InTx(context.Context, func(meta.Tx) error) error {
	r.n.Add(1)
	return errors.New("no database in this test")
}

// queryWorld is an engine whose remote's upstream is a stub, with the repository's circuit held closed in the state cache.
type queryWorld struct {
	e   *Engine
	rem Remote
	run *countingRunner
	now time.Time
	// clients makes a client of other settings.
	clients *upstream.Clients
}

func newQueryWorld(t *testing.T, h http.HandlerFunc, mutate ...func(*repository.RemoteSettings)) *queryWorld {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	s := repository.RemoteSettings{
		Cache: repository.RemoteCache{StoreArtifacts: true},
		URL:   srv.URL + "/", AuthMode: repository.AuthNone, Headers: []repository.Header{},
		OutboundProxy: repository.OutboundProxy{Mode: repository.ProxyDirect}, ConnectTimeoutMs: 10000, ReadTimeoutMs: 15000,
		CacheFillAction: repository.FillRead,
		Availability:    repository.Availability{Mode: repository.AvailabilityOnline, FailureThreshold: 5, CircuitOpenSeconds: 300},
		Limits:          repository.RemoteLimits{MaxConcurrentFetches: 64},
	}
	for _, m := range mutate {
		m(&s)
	}
	reg, err := cache.NewRegistry(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Outbound{TLS: config.OutboundTLS{UseSystemRoots: true, MinVersion: "1.2"}}
	cfg.AddressPolicy.AllowCIDRs = []string{"127.0.0.0/8", "::1/128"}
	pcfg := hsProxyConfig(t)
	clients, err := upstream.New(upstream.Options{Factory: outbound.New(cfg), Caches: reg, Proxy: pcfg, SafetyTTL: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	cl, err := clients.Ephemeral("search", s, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cl.Close)
	w := &queryWorld{run: &countingRunner{}, clients: clients, now: time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)}
	w.e, err = newEngine(Options{Runner: w.run, Items: noItems{}, Caches: reg, Clients: staticClients{cl}, Config: pcfg, Now: func() time.Time { return w.now }}, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(w.e.cancel)
	w.rem = Remote{Repo: repository.Repository{ID: "7", Name: qname.Repo{Project: "it", Key: "search"}, Class: repository.Remote}, Settings: s, id: 7}
	w.e.state.Set(w.rem.id, &repoState{gone: map[string]goneMark{}})
	return w
}

// query sends a pass-through query for /search?q=<q> and returns the engine's code, "" for an answer.
func (w *queryWorld) query(t *testing.T, q string) string {
	t.Helper()
	cl, err := w.e.o.Clients.For(context.Background(), w.rem.Repo, w.rem.Settings)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, cl.Origin().String()+"search?q="+q, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = w.e.queryFetch(context.Background(), QueryRequest{Remote: w.rem, Path: "search"}, cl, req, 0, nil)
	if ee, ok := errs.As(err); ok {
		return ee.Code
	}
	if err != nil {
		t.Fatalf("query %s: %v", q, err)
	}
	return ""
}

// R-ARCH-013 step 6, R-REPO-029 (Q-REPO-498): forwarded searches have a circuit of their own. A search host that answers 503 opens
// it after five distinct searches, repeating one search does not, and the repository's circuit is neither read for a probe nor
// written: the downloads of the remote stay unaffected. A stub on loopback, eleven requests of a few bytes; milliseconds.
func TestR_ARCH_013_AFailingSearchHostOpensTheCircuitOfTheSearchesAlone(t *testing.T) {
	var asked atomic.Int32
	w := newQueryWorld(t, func(rw http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		http.Error(rw, "down", http.StatusServiceUnavailable)
	})
	for i := range 6 {
		if code := w.query(t, "same"); code != errs.CodeUpstreamError {
			t.Fatalf("repetition %d of one search: %s, want %s: one search counts once", i+1, code, errs.CodeUpstreamError)
		}
	}
	for i := range 4 {
		if code := w.query(t, "q"+strconv.Itoa(i)); code != errs.CodeUpstreamError {
			t.Fatalf("distinct search %d: %s", i+2, code)
		}
	}
	if n := asked.Load(); n != 10 {
		t.Fatalf("the search host was asked %d times, want 10", n)
	}
	if code := w.query(t, "after"); code != errs.CodeUpstreamAssumedOffline || asked.Load() != 10 {
		t.Fatalf("after five distinct failed searches: %s, %d requests; want %s and none", code, asked.Load(), errs.CodeUpstreamAssumedOffline)
	}
	if n := w.run.n.Load(); n != 0 {
		t.Fatalf("the failed searches opened %d transactions: the repository's circuit was written", n)
	}
	if circuit, err := w.e.circuitPeek(context.Background(), w.rem); err != nil || circuit.open {
		t.Fatalf("the repository's circuit: %+v, %v", circuit, err)
	}
}

// R-REPO-029 (Q-REPO-498): the rules of the queries' circuit, on a clock of the test. Microseconds.
func TestR_REPO_029_TheCircuitOfTheQueriesCountsDistinctURLs(t *testing.T) {
	rem := Remote{id: 9}
	rem.Settings.Availability = repository.Availability{FailureThreshold: 3, CircuitOpenSeconds: 60}
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	admitted := func(c *queryCircuits) bool {
		hold, release := c.admit(rem, now)
		release()
		return !hold.open
	}
	t.Run("one URL counts once until a success; a 429 opens at once for its Retry-After", func(t *testing.T) {
		var c queryCircuits
		for range 10 {
			if d := c.failure(rem, 1, 0, now); d != 0 {
				t.Fatalf("a repeated URL opened the circuit for %s", d)
			}
		}
		c.failure(rem, 2, 0, now)
		if !admitted(&c) {
			t.Fatal("two distinct URLs opened a circuit of threshold 3")
		}
		c.success(rem)
		c.failure(rem, 1, 0, now)
		c.failure(rem, 2, 0, now)
		if !admitted(&c) || len(c.m[rem.id].failed) != 2 {
			t.Fatalf("a success did not forget the URLs: %+v", c.m[rem.id])
		}
		if d := c.failure(rem, 3, 0, now); d != time.Minute || admitted(&c) {
			t.Fatalf("the third distinct URL: open for %s", d)
		}
		var r queryCircuits
		if d := r.failure(rem, 1, 5*time.Second, now); d != 5*time.Second || admitted(&r) {
			t.Fatalf("a 429: open for %s", d)
		}
	})
	t.Run("after the period one query probes; its failure reopens, a success closes", func(t *testing.T) {
		var c queryCircuits
		for k := range int64(3) {
			c.failure(rem, k, 0, now)
		}
		now = now.Add(61 * time.Second)
		hold, release := c.admit(rem, now)
		if hold.open {
			t.Fatal("the half-open circuit admitted no probe")
		}
		if again, _ := c.admit(rem, now); !again.open || again.retryAfter != time.Second || again.paused {
			t.Fatalf("a second query during the probe: %+v", again)
		}
		if d := c.failure(rem, 0, 0, now); d != time.Minute {
			t.Fatalf("the probe failed on a URL that had failed before: open for %s, want a minute", d)
		}
		release()
		now = now.Add(61 * time.Second)
		if !admitted(&c) {
			t.Fatal("no probe after the second period")
		}
		c.success(rem)
		if len(c.m) != 0 || !admitted(&c) {
			t.Fatal("a success kept the circuit")
		}
	})
	t.Run("the circuit remembers at most min(threshold, 100) URLs", func(t *testing.T) {
		big := Remote{id: 10}
		big.Settings.Availability = repository.Availability{FailureThreshold: 100, CircuitOpenSeconds: 60}
		var c queryCircuits
		for k := range int64(150) {
			c.failure(big, k, 0, now)
		}
		if n := len(c.m[big.id].failed); n != maxFailedKeys {
			t.Fatalf("%d keys remembered", n)
		}
	})
	t.Run("circuitOpenSeconds 0 turns it off", func(t *testing.T) {
		off := Remote{id: 11}
		off.Settings.Availability = repository.Availability{FailureThreshold: 1}
		var c queryCircuits
		if d := c.failure(off, 1, time.Second, now); d != 0 || len(c.m) != 0 || !admitted(&c) {
			t.Fatal("a circuit turned off counted")
		}
	})
}

// R-REPO-040 (Q-REPO-498): the pass-through queries of a repository hold at most a quarter of its share of a replica's slots; a
// query that waits for that share pre-empts nothing and leaves the downloads' slots free. In-memory counters; one 50 ms wait.
func TestR_REPO_040_QueriesHoldAtMostAQuarterOfTheRepositorysShare(t *testing.T) {
	for _, tc := range []struct{ limit, n, budget, want int }{
		{256, 1, 64, 16}, // the defaults on one replica
		{256, 3, 64, 5},  // on three: a share of 22
		{256, 1, 4096, 16},
		{16, 1, 64, 1},
		{3, 1, 1, 1},
	} {
		s := newSlots(tc.limit, func() int { return tc.n })
		if got := s.queryLimit(tc.budget); got != tc.want {
			t.Errorf("limit %d, n %d, budget %d: %d queries, want %d", tc.limit, tc.n, tc.budget, got, tc.want)
		}
	}
	ctx := context.Background()
	s := newSlots(16, nil) // a share of 4, a query share of 1
	q, _, err := s.acquireFor(ctx, slotAsk{repo: 1, budget: 64, query: true}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.acquireFor(ctx, slotAsk{repo: 1, budget: 64, query: true}, 50*time.Millisecond); err == nil || err.(*errs.Error).Code != errs.CodeFetchQueueTimeout { //nolint:errorlint // acquire returns the error itself
		t.Fatalf("a second query: %v", err)
	}
	if s.waiting[1] != 0 {
		t.Fatal("a query that waited for the query share counted as a waiting download")
	}
	var holds []*slotHold
	for range 3 {
		h, _, err := s.acquire(ctx, 1, 64, 10*time.Millisecond)
		if err != nil {
			t.Fatalf("a download beside the query: %v", err)
		}
		holds = append(holds, h)
	}
	q.exchanged()
	for _, h := range holds {
		h.release()
	}
	if q2, _, err := s.acquireFor(ctx, slotAsk{repo: 1, budget: 64, query: true}, 10*time.Millisecond); err != nil {
		t.Fatalf("the query's share did not come back with its exchange: %v", err)
	} else {
		q2.release()
	}
	q.release()
	if s.held() != 0 || len(s.query) != 0 {
		t.Fatalf("held %d, query counts %v", s.held(), s.query)
	}
}
