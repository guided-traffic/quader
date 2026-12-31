package docssearch

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
)

// clock is a test's time, moved by hand.
type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func addr(s string) netip.Addr { return netip.MustParseAddr(s) }

// TestR_AGENT_022_TheLimiterRefusesTheTwentyFirstRequestOfAnAddress: within a second an address makes 20 requests and the 21st is
// refused with the two seconds its next token takes, while another address passes; an IPv6 client's /64 is one bucket.
func TestR_AGENT_022_TheLimiterRefusesTheTwentyFirstRequestOfAnAddress(t *testing.T) {
	c := &clock{t: time.Unix(1_800_000_000, 0)}
	l := NewLimiter(DefaultRate, DefaultBurst, DefaultMaxBuckets, c.now)
	for i := range DefaultBurst {
		if ok, _ := l.Allow(addr("203.0.113.7")); !ok {
			t.Fatalf("request %d refused", i+1)
		}
		c.t = c.t.Add(40 * time.Millisecond)
	}
	ok, wait := l.Allow(addr("203.0.113.7"))
	// The 20 requests took 0.8 s, which earned 0.4 of a token: the next is 1.2 s away.
	if ok || wait != 1200*time.Millisecond {
		t.Errorf("the 21st request: %v, wait %s", ok, wait)
	}
	if ok, _ := l.Allow(addr("203.0.113.8")); !ok {
		t.Error("another address is refused")
	}
	c.t = c.t.Add(2 * time.Second)
	if ok, _ := l.Allow(addr("203.0.113.7")); !ok {
		t.Error("the address is refused after its token refilled")
	}
	if ok, _ := l.Allow(addr("203.0.113.7")); ok {
		t.Error("the refill gave more than one token")
	}

	for i := range DefaultBurst {
		if ok, _ := l.Allow(addr("2001:db8:1:2::" + string(rune('a'+i%6)))); !ok {
			t.Fatalf("IPv6 request %d refused", i+1)
		}
	}
	if ok, _ := l.Allow(addr("2001:db8:1:2:ffff::1")); ok {
		t.Error("another address of the same /64 has a bucket of its own")
	}
	if ok, _ := l.Allow(addr("2001:db8:1:3::1")); !ok {
		t.Error("an address of another /64 is refused")
	}
	if k := clientKey(netip.Addr{}); k.IsValid() {
		t.Errorf("no address has the bucket %s", k)
	}
}

// TestR_AGENT_022_TheLimiterHoldsItsBoundOfBuckets: beyond its bound new addresses share one bucket, and a bucket that has
// refilled is dropped.
func TestR_AGENT_022_TheLimiterHoldsItsBoundOfBuckets(t *testing.T) {
	c := &clock{t: time.Unix(1_800_000_000, 0)}
	l := NewLimiter(1, 2, 2, c.now)
	l.Allow(addr("192.0.2.1"))
	l.Allow(addr("192.0.2.2"))
	for _, a := range []string{"192.0.2.3", "192.0.2.4"} {
		if ok, _ := l.Allow(addr(a)); !ok {
			t.Fatalf("%s refused", a)
		}
	}
	if ok, _ := l.Allow(addr("192.0.2.5")); ok || l.Len() != 2 {
		t.Errorf("the shared bucket gave a third token, or the limiter holds %d buckets", l.Len())
	}
	c.t = c.t.Add(2 * time.Second)
	if ok, _ := l.Allow(addr("192.0.2.6")); !ok || l.Len() != 1 {
		t.Errorf("the refilled buckets were not dropped: %v, %d buckets", ok, l.Len())
	}
}

// TestR_AGENT_022_TheLimiterForgetsAQuietAddressEveryMinute: with no call after it, an address called once is gone at the next minute's
// sweep; a bucket that has not refilled stays until the sweep after its refill; and Run ends with its context. The bubble's clock is
// fake, so the two minutes take no time.
func TestR_AGENT_022_TheLimiterForgetsAQuietAddressEveryMinute(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		l := NewLimiter(DefaultRate, DefaultBurst, DefaultMaxBuckets, nil)
		done := make(chan struct{})
		go func() {
			l.Run(ctx)
			close(done)
		}()
		l.Allow(addr("203.0.113.7")) // full again 2 s later
		time.Sleep(sweepEvery / 2)
		for range DefaultBurst {
			l.Allow(addr("203.0.113.8")) // empty: full again 40 s later, after the first sweep
		}
		time.Sleep(sweepEvery / 2)
		synctest.Wait()
		if l.Len() != 1 {
			t.Fatalf("after the first minute the limiter holds %d buckets, want the one not yet refilled", l.Len())
		}
		if ok, _ := l.Allow(addr("203.0.113.8")); !ok || l.Len() != 1 {
			t.Fatalf("the bucket not yet refilled was dropped or refused: %v, %d buckets", ok, l.Len())
		}
		time.Sleep(sweepEvery)
		synctest.Wait()
		if l.Len() != 0 {
			t.Errorf("after the second minute the limiter holds %d buckets", l.Len())
		}
		cancel()
		synctest.Wait()
		select {
		case <-done:
		default:
			t.Fatal("Run did not end with its context")
		}
	})
}

// TestR_AGENT_022_TheLimiterHoldsAnAddressAtMostItsRefillPlusAMinute: with the default limits a drained bucket refills 40 s after its
// last request and a bucket called once 2 s after it; the address is held until the first sweep after the refill, so at most 100 s
// and 62 s. Each last request lands where that sweep comes latest: its refill ends just after a sweep.
func TestR_AGENT_022_TheLimiterHoldsAnAddressAtMostItsRefillPlusAMinute(t *testing.T) {
	for _, c := range []struct {
		name   string
		calls  int
		at     time.Duration // the last request, counted from the limiter's start
		refill time.Duration
		sweep  time.Duration // the first sweep after the refill
		bound  time.Duration
	}{
		{"a drained bucket", DefaultBurst, 20500 * time.Millisecond, 40 * time.Second, 2 * sweepEvery, 100 * time.Second},
		{"an address called once", 1, 58500 * time.Millisecond, 2 * time.Second, 2 * sweepEvery, 62 * time.Second},
	} {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				start := time.Now()
				l := NewLimiter(DefaultRate, DefaultBurst, DefaultMaxBuckets, nil)
				go l.Run(ctx)
				held := func(at time.Duration) bool {
					time.Sleep(at - time.Since(start))
					synctest.Wait()
					return l.Len() == 1
				}
				time.Sleep(c.at)
				for range c.calls {
					l.Allow(addr("203.0.113.7"))
				}
				if !held(c.at + c.refill + time.Millisecond) {
					t.Error("the address is gone right after its refill, before a sweep")
				}
				if !held(c.sweep - time.Millisecond) {
					t.Error("the address is gone before the first sweep after its refill")
				}
				if held(c.sweep) {
					t.Errorf("the address is still held at the first sweep after its refill, %s after its last request", c.sweep-c.at)
				}
				if c.sweep-c.at > c.bound {
					t.Errorf("that sweep came %s after the last request, beyond %s", c.sweep-c.at, c.bound)
				}
			})
		})
	}
}

// TestR_AGENT_022_TheClientAddressTrustsOnlyTheEdge: a peer outside --trusted-proxies is keyed by itself whatever X-Forwarded-For
// says; behind a trusted peer the right-most untrusted entry counts, an entry that is no address keeps the peer, and a chain of
// trusted proxies resolves to its left-most. A prefix of length 0 is refused.
func TestR_AGENT_022_TheClientAddressTrustsOnlyTheEdge(t *testing.T) {
	trusted, err := ParseTrustedProxies(" 10.0.0.0/8, 192.0.2.10 ,")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ peer, xff, want string }{
		{"203.0.113.9:5000", "198.51.100.1", "203.0.113.9"},
		{"10.1.2.3:5000", "198.51.100.1, 203.0.113.5", "203.0.113.5"},
		{"10.1.2.3:5000", "198.51.100.1, 203.0.113.5, 192.0.2.10", "203.0.113.5"},
		{"10.1.2.3:5000", "198.51.100.1, unknown", "10.1.2.3"},
		{"10.1.2.3:5000", "10.9.9.9, 192.0.2.10", "10.9.9.9"},
		{"10.1.2.3:5000", "", "10.1.2.3"},
		{"10.1.2.3:5000", "[2001:db8::1]:443", "2001:db8::1"},
		{"[::ffff:10.1.2.3]:5000", "203.0.113.5:1234", "203.0.113.5"},
	} {
		r := httptest.NewRequest(http.MethodPost, MCPPath, nil)
		r.RemoteAddr = c.peer
		if c.xff != "" {
			r.Header.Set("X-Forwarded-For", c.xff)
		}
		r.Header.Set("Forwarded", "for=198.51.100.99")
		r.Header.Set("X-Real-IP", "198.51.100.98")
		if got := ClientAddress(r, trusted); got != addr(c.want) {
			t.Errorf("peer %s, X-Forwarded-For %q: %s, want %s", c.peer, c.xff, got, c.want)
		}
	}
	for _, bad := range []string{"0.0.0.0/0", "::/0", "10.0.0.0/33", "edge"} {
		if _, err := ParseTrustedProxies(bad); err == nil {
			t.Errorf("%q is accepted", bad)
		}
	}
}

// counter is a counter's value.
func counter(t *testing.T, c prometheus.Counter) float64 {
	t.Helper()
	var m dto.Metric
	if err := c.Write(&m); err != nil {
		t.Fatal(err)
	}
	return m.GetCounter().GetValue()
}

// blocking is a Searcher whose search waits until release is closed.
type blocking struct{ entered, release chan struct{} }

func (b blocking) SearchDocs(context.Context, SearchArgs) (SearchResult, error) {
	b.entered <- struct{}{}
	<-b.release
	return SearchResult{Hits: []Hit{}}, nil
}

func (blocking) ReadPage(context.Context, ReadArgs) (PageText, error) {
	return PageText{}, ErrUnknownPage
}

func mcpPost(body string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, MCPPath, strings.NewReader(body))
	r.RemoteAddr = "203.0.113.7:40000"
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json, text/event-stream")
	return r
}

const searchCall = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"search_docs","arguments":{"query":"secret question"}}}`

// TestR_AGENT_022_TheEndpointRefusesBeyondItsBoundsAndLogsNoCaller: one request more than the bound at once answers 503 with
// Retry-After: 1, a body above 16 KiB answers 413, a JSON-RPC batch, which would make one token pay for many calls, answers 400, each
// counted by its reason; a path other than /mcp answers 404; and no log line holds the caller's address or the query.
func TestR_AGENT_022_TheEndpointRefusesBeyondItsBoundsAndLogsNoCaller(t *testing.T) {
	var logs bytes.Buffer
	reg := prometheus.NewRegistry()
	m, err := NewMetrics(reg)
	if err != nil {
		t.Fatal(err)
	}
	s := blocking{entered: make(chan struct{}), release: make(chan struct{})}
	h, err := NewEndpoint(t.Context(), s, EndpointOptions{
		Limits: Limits{MaxConcurrent: 1}, Version: "1.2.3", Metrics: m, Logger: slog.New(slog.NewJSONHandler(&logs, nil)),
	})
	if err != nil {
		t.Fatal(err)
	}
	first := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		h.ServeHTTP(first, mcpPost(searchCall))
		close(done)
	}()
	<-s.entered
	busy := httptest.NewRecorder()
	h.ServeHTTP(busy, mcpPost(searchCall))
	close(s.release)
	<-done
	if busy.Code != http.StatusServiceUnavailable || busy.Header().Get("Retry-After") != "1" {
		t.Errorf("the request beyond the bound: %d, Retry-After %q", busy.Code, busy.Header().Get("Retry-After"))
	}
	if first.Code != http.StatusOK || !strings.Contains(first.Body.String(), `"hits":[]`) {
		t.Errorf("the request within the bound: %d %s", first.Code, first.Body)
	}

	large := httptest.NewRecorder()
	h.ServeHTTP(large, mcpPost(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"search_docs","arguments":{"query":"`+
		strings.Repeat("x", MaxRequestBytes)+`"}}}`))
	if large.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("a body above %d bytes: %d", MaxRequestBytes, large.Code)
	}
	batch := httptest.NewRecorder()
	h.ServeHTTP(batch, mcpPost(" ["+searchCall+","+strings.Replace(searchCall, `"id":1`, `"id":2`, 1)+"]"))
	if batch.Code != http.StatusBadRequest || !strings.Contains(batch.Body.String(), "batch") {
		t.Errorf("a JSON-RPC batch: %d %s", batch.Code, batch.Body)
	}
	other := httptest.NewRecorder()
	h.ServeHTTP(other, httptest.NewRequest(http.MethodGet, "/mcp/x?query=secret+question", nil))
	if other.Code != http.StatusNotFound {
		t.Errorf("another path: %d", other.Code)
	}

	for reason, want := range map[string]float64{RefusedConcurrency: 1, RefusedBody: 1, RefusedBatch: 1, RefusedRate: 0} {
		if got := counter(t, m.refused.WithLabelValues(reason)); got != want {
			t.Errorf("refused{reason=%s} = %v, want %v", reason, got, want)
		}
	}
	if got := counter(t, m.requests.WithLabelValues("search_docs", OutcomeOK)); got != 1 {
		t.Errorf("requests{search_docs,ok} = %v", got)
	}
	out := logs.String()
	if strings.Count(out, `"msg":"request"`) != 5 || !strings.Contains(out, `"status":503`) || !strings.Contains(out, `"path":"/mcp"`) {
		t.Errorf("the request lines:\n%s", out)
	}
	for _, leak := range []string{"203.0.113.7", "secret", "question"} {
		if strings.Contains(out, leak) {
			t.Errorf("the log holds %q:\n%s", leak, out)
		}
	}
}

// slowBody is a request's body that has begun and does not arrive until release is closed.
type slowBody struct{ entered, release chan struct{} }

func (b slowBody) Read([]byte) (int, error) {
	close(b.entered)
	<-b.release
	return 0, io.ErrUnexpectedEOF
}

// TestR_AGENT_022_ASlowBodyHoldsNoSlot: with one slot, a request whose body does not arrive keeps nobody out, and a request with a
// body too large or a batch is refused for that also while the slot is taken.
func TestR_AGENT_022_ASlowBodyHoldsNoSlot(t *testing.T) {
	s := blocking{entered: make(chan struct{}), release: make(chan struct{})}
	h, err := NewEndpoint(t.Context(), s, EndpointOptions{Limits: Limits{MaxConcurrent: 1}})
	if err != nil {
		t.Fatal(err)
	}
	serve := func(r *http.Request) (*httptest.ResponseRecorder, chan struct{}) {
		rec, done := httptest.NewRecorder(), make(chan struct{})
		go func() {
			defer close(done)
			h.ServeHTTP(rec, r)
		}()
		return rec, done
	}
	body := slowBody{entered: make(chan struct{}), release: make(chan struct{})}
	r := mcpPost("")
	r.Body = io.NopCloser(body)
	slow, slowDone := serve(r)
	<-body.entered

	second, secondDone := serve(mcpPost(searchCall))
	select {
	case <-s.entered:
	case <-secondDone:
		t.Fatalf("a complete request beside a slow body: %d %s", second.Code, second.Body)
	}
	for want, b := range map[int]string{
		http.StatusRequestEntityTooLarge: strings.Repeat("x", MaxRequestBytes+1),
		http.StatusBadRequest:            "[" + searchCall + "]",
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, mcpPost(b))
		if rec.Code != want {
			t.Errorf("a body of %d bytes while the slot is taken: %d, want %d", len(b), rec.Code, want)
		}
	}
	close(s.release)
	<-secondDone
	if second.Code != http.StatusOK {
		t.Errorf("the complete request: %d %s", second.Code, second.Body)
	}
	close(body.release)
	<-slowDone
	if slow.Code != http.StatusBadRequest {
		t.Errorf("the body that broke off: %d", slow.Code)
	}
}
