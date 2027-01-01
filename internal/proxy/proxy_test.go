package proxy

import (
	"bytes"
	"context"
	"crypto/x509"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/repository"
)

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func TestCacheStatusHeader(t *testing.T) {
	for name, tc := range map[string]struct {
		cs   CacheStatus
		want string
	}{
		"fresh hit":      {hitStatus(300*time.Second + 900*time.Millisecond), "quader; hit; ttl=300"},
		"artifact hit":   {CacheStatus{Hit: true, TTL: -1}, "quader; hit"},
		"miss stored":    {CacheStatus{Forwarded: "uri-miss", FwdStatus: 200, Stored: true}, "quader; fwd=uri-miss; fwd-status=200; stored"},
		"revalidated":    {CacheStatus{Forwarded: "stale", FwdStatus: 304}, "quader; fwd=stale; fwd-status=304"},
		"refreshed":      {CacheStatus{Forwarded: "stale", FwdStatus: 200, Stored: true}, "quader; fwd=stale; fwd-status=200; stored"},
		"stale failure":  {staleAfterFailure(503), "quader; fwd=stale; fwd-status=503; detail=served-stale"},
		"stale slow":     {staleAfterFailure(0), "quader; fwd=stale; detail=served-stale"},
		"stale unasked":  {servedStale(), "quader; hit; detail=served-stale"},
		"negative":       {CacheStatus{Hit: true, Negative: true, Detail: detailNegative}, "quader; hit; detail=negative"},
		"collapsed hit":  {CacheStatus{Hit: true, TTL: 5 * time.Second, Collapsed: true}, "quader; hit; ttl=5; collapsed"},
		"collapsed miss": {CacheStatus{Hit: true, TTL: -1, Collapsed: true}, "quader; hit; collapsed"},
		"expired":        {hitStatus(-time.Second), "quader; hit; ttl=0"},
	} {
		t.Run("R-REPO-047 "+name, func(t *testing.T) {
			if got := tc.cs.Header(); got != tc.want {
				t.Fatalf("%q, want %q", got, tc.want)
			}
		})
	}
}

func rq(policy string, always bool, want Digests) Request {
	r := Request{Expected: want, AlwaysVerify: always}
	r.Remote.Settings.Integrity.ChecksumPolicy = policy
	return r
}

func TestVerify(t *testing.T) {
	sum := blob.Digests{}
	sum.SHA256[0], sum.SHA512[0], sum.SHA1[0], sum.MD5[0] = 1, 2, 3, 4
	same := Digests{
		SHA256: append([]byte(nil), sum.SHA256[:]...), SHA512: append([]byte(nil), sum.SHA512[:]...), SHA1: append([]byte(nil), sum.SHA1[:]...),
		MD5: append([]byte(nil), sum.MD5[:]...),
	}
	other := Digests{SHA512: bytes.Repeat([]byte{9}, 64)}
	t.Run("R-REPO-041 verify-if-available compares what is announced and accepts what is not", func(t *testing.T) {
		if verify(rq(repository.ChecksumVerifyIfAvailable, false, same), sum) != verdictOK || verify(rq(repository.ChecksumVerifyIfAvailable, false, Digests{}), sum) != verdictOK {
			t.Fatal("matching or absent digests were refused")
		}
		if verify(rq(repository.ChecksumVerifyIfAvailable, false, other), sum) != verdictMismatch {
			t.Fatal("a mismatch was accepted")
		}
	})
	t.Run("R-REPO-041 ignore and pass-through do not compare, a format that always verifies does", func(t *testing.T) {
		for _, p := range []string{repository.ChecksumIgnore, repository.ChecksumPassThrough} {
			if verify(rq(p, false, other), sum) != verdictOK {
				t.Errorf("%s compared", p)
			}
			if verify(rq(p, true, other), sum) != verdictMismatch {
				t.Errorf("%s with AlwaysVerify did not compare", p)
			}
		}
	})
	// A format announces the one digest it trusts (npm: sha512, else sha256, else sha1 of the integrity, R-NPM-025): each is
	// compared on its own.
	t.Run("R-REPO-041 each announced digest is compared on its own", func(t *testing.T) {
		for name, c := range map[string]struct{ right, wrong Digests }{
			"sha512": {Digests{SHA512: same.SHA512}, Digests{SHA512: other.SHA512}},
			"sha256": {Digests{SHA256: same.SHA256}, Digests{SHA256: bytes.Repeat([]byte{9}, 32)}},
			"sha1":   {Digests{SHA1: same.SHA1}, Digests{SHA1: bytes.Repeat([]byte{9}, 20)}},
			// A CRAN index's MD5sum, the one digest CRAN and Bioconductor announce (formats/cran.md R-CRAN-017).
			"md5": {Digests{MD5: same.MD5}, Digests{MD5: bytes.Repeat([]byte{9}, 16)}},
		} {
			if verify(rq(repository.ChecksumVerifyIfAvailable, false, c.right), sum) != verdictOK {
				t.Errorf("%s: the matching digest was refused", name)
			}
			if verify(rq(repository.ChecksumVerifyIfAvailable, false, c.wrong), sum) != verdictMismatch {
				t.Errorf("%s: a mismatch was accepted", name)
			}
		}
	})
	t.Run("R-REPO-041 require wants an announced SHA-256 or stronger", func(t *testing.T) {
		if admitsDigests(rq(repository.ChecksumRequire, false, Digests{SHA1: []byte{1}})) ||
			admitsDigests(rq(repository.ChecksumRequire, false, Digests{MD5: []byte{1}})) || !admitsDigests(rq(repository.ChecksumRequire, false, Digests{SHA512: []byte{1}})) {
			t.Fatal("the require rule is wrong")
		}
		if !admitsDigests(rq(repository.ChecksumVerifyIfAvailable, false, Digests{})) {
			t.Fatal("verify-if-available needs no digest")
		}
	})
}

func TestStreamWithholdsTheTail(t *testing.T) {
	body := bytes.Repeat([]byte("x"), 3*withheldTail)
	t.Run("R-REPO-041 the last 64 KiB are released by finish and not before", func(t *testing.T) {
		rec := httptest.NewRecorder()
		s := newStream(rec, time.Now)
		s.begin("application/octet-stream", int64(len(body)), "quader", nil)
		for i := 0; i < len(body); i += 10_000 {
			_, _ = s.Write(body[i:min(i+10_000, len(body))])
		}
		if got := rec.Body.Len(); got != len(body)-withheldTail {
			t.Fatalf("%d bytes written before finish, want %d", got, len(body)-withheldTail)
		}
		if started, done := s.state(); !started || done {
			t.Fatalf("started %v done %v", started, done)
		}
		if !s.finish() || rec.Body.Len() != len(body) {
			t.Fatalf("finish: %d bytes", rec.Body.Len())
		}
		if _, done := s.state(); !done || rec.Header().Get("Cache-Status") != "quader" {
			t.Fatal("the response is not complete")
		}
	})
	t.Run("R-REPO-041 a body that ends inside the withheld tail has not started a response", func(t *testing.T) {
		rec := httptest.NewRecorder()
		s := newStream(rec, time.Now)
		s.begin("", -1, "quader", nil)
		_, _ = s.Write(body[:1000])
		if started, _ := s.state(); started || rec.Code != 200 && rec.Body.Len() != 0 {
			t.Fatalf("started %v", started)
		}
	})
	t.Run("R-REPO-026 a client that goes away does not stop the fetch, and nothing is written after detach", func(t *testing.T) {
		rec := httptest.NewRecorder()
		s := newStream(rec, time.Now)
		s.begin("", -1, "quader", nil)
		_, _ = s.Write(body[:2*withheldTail])
		s.detach()
		n := rec.Body.Len()
		if m, err := s.Write(body); m != len(body) || err != nil || rec.Body.Len() != n || s.finish() {
			t.Fatalf("write after detach: %d %v, %d -> %d bytes", m, err, n, rec.Body.Len())
		}
	})
}

func TestLimitReader(t *testing.T) {
	t.Run("R-REPO-040 a body that crosses the limit fails and one at the limit does not", func(t *testing.T) {
		r := &limitReader{r: bytes.NewReader(make([]byte, 100)), max: 100}
		if _, err := readAll(r); err != nil {
			t.Fatalf("at the limit: %v", err)
		}
		r = &limitReader{r: bytes.NewReader(make([]byte, 101)), max: 100}
		if _, err := readAll(r); !errors.Is(err, errTooLargeBody) {
			t.Fatalf("over the limit: %v", err)
		}
		r = &limitReader{r: bytes.NewReader(make([]byte, 5000)), max: 0}
		if _, err := readAll(r); err != nil {
			t.Fatalf("no limit: %v", err)
		}
	})
}

func readAll(r *limitReader) (int, error) {
	n := 0
	buf := make([]byte, 64)
	for {
		m, err := r.Read(buf)
		n += m
		if err != nil {
			if errors.Is(err, io.EOF) {
				return n, nil
			}
			return n, err
		}
	}
}

func TestIdleBody(t *testing.T) {
	t.Run("R-REPO-024 a body that stops sending ends the transfer after readTimeoutMs, one that keeps sending does not", func(t *testing.T) {
		pr, pw := io.Pipe()
		var fired atomic.Bool
		ctx, cancel := context.WithCancel(context.Background())
		// A write every 10 ms against a 500 ms timer: a margin of 50, because a CPU-limited runner under the race
		// detector oversleeps a short sleep several times over.
		b := newIdleBody(pr, 500*time.Millisecond, cancel, &fired, func() {})
		go func() {
			for range 5 {
				time.Sleep(10 * time.Millisecond)
				_, _ = pw.Write([]byte("x"))
			}
		}()
		buf := make([]byte, 1)
		for range 5 {
			if _, err := b.Read(buf); err != nil {
				t.Fatalf("a steady body failed: %v", err)
			}
		}
		if fired.Load() || ctx.Err() != nil {
			t.Fatal("the timer fired on a steady body")
		}
		go func() { _, _ = b.Read(buf) }()
		select {
		case <-ctx.Done():
		case <-time.After(2 * time.Second):
			t.Fatal("a silent body was not cut")
		}
		if !fired.Load() {
			t.Fatal("the idle flag is not set")
		}
		_ = pw.Close()
	})
}

// Contract test of R-REPO-055 (the mirror mode, not built yet): the IDs stay out of the test names, so the
// coverage evidence does not count a requirement whose engine is missing (Q-ROAD-5).
func TestSlots(t *testing.T) {
	t.Run("R-REPO-040 a repository's share is ceil(budget / n), at least 1", func(t *testing.T) {
		n := 2
		s := newSlots(256, func() int { return n })
		for budget, want := range map[int]int{4: 2, 5: 3, 1: 1, 64: 32} {
			if got := s.repoLimit(budget); got != want {
				t.Errorf("n=2 budget %d: %d, want %d", budget, got, want)
			}
		}
		n = 3
		if got := s.repoLimit(4); got != 2 {
			t.Errorf("n=3 budget 4: %d, want 2", got)
		}
		n = 0
		if got := s.repoLimit(4); got != 4 {
			t.Errorf("n=0 counts as 1: %d", got)
		}
	})
	t.Run("R-REPO-040 only the replicas that fill share the budget: two api, three packages and two worker replicas give each packages replica 22 of 64", func(t *testing.T) {
		live := []string{"api", "api", "packages", "packages", "packages", "worker", "worker"}
		n := 0
		for _, role := range live {
			if cluster.FillsClientMisses(role) {
				n++
			}
		}
		s := newSlots(256, func() int { return n })
		if got := s.repoLimit(64); n != 3 || got != 22 {
			t.Fatalf("n = %d, share = %d, want 3 and 22", n, got)
		}
		// The development roles fill too: a web or all replica next to the packages replicas shares the budget.
		n = 0
		for _, role := range append(live, "web", "all") {
			if cluster.FillsClientMisses(role) {
				n++
			}
		}
		if got := newSlots(256, func() int { return n }).repoLimit(64); n != 5 || got != 13 {
			t.Fatalf("with web and all: n = %d, share = %d, want 5 and 13", n, got)
		}
	})
	t.Run("R-REPO-040 a fetch waits for a free slot and answers 503 with Retry-After 5 after the queue timeout", func(t *testing.T) {
		s := newSlots(10, nil)
		rel, _, err := s.acquire(context.Background(), 1, 1, time.Second)
		if err != nil {
			t.Fatal(err)
		}
		_, _, err = s.acquire(context.Background(), 1, 1, 100*time.Millisecond)
		ee, ok := errs.As(err)
		if !ok || ee.Code != errs.CodeFetchQueueTimeout || ee.RetryAfter != 5*time.Second || ee.Kind != errs.Unavailable {
			t.Fatalf("%v", err)
		}
		got := make(chan error, 1)
		go func() {
			r2, _, err := s.acquire(context.Background(), 1, 1, 2*time.Second)
			if err == nil {
				r2.release()
			}
			got <- err
		}()
		time.Sleep(50 * time.Millisecond)
		rel.release()
		if err := <-got; err != nil {
			t.Fatalf("a waiter was not served after the release: %v", err)
		}
		if s.held() != 0 {
			t.Fatalf("held = %d", s.held())
		}
	})
	t.Run("R-REPO-040 the replica's own bound holds across repositories", func(t *testing.T) {
		s := newSlots(2, nil)
		a, _, _ := s.acquire(context.Background(), 1, 100, time.Second)
		b, _, _ := s.acquire(context.Background(), 2, 100, time.Second)
		if _, _, err := s.acquire(context.Background(), 3, 100, 50*time.Millisecond); err == nil {
			t.Fatal("a third fetch got a slot")
		}
		a.release()
		b.release()
	})
	t.Run("the background share is min(concurrency, max(1, budget / 4))", func(t *testing.T) {
		for _, tc := range []struct{ budget, concurrency, want int }{
			{64, 4, 4}, {64, 32, 16}, {8, 4, 2}, {2, 4, 1}, {1, 1, 1}, {4096, 64, 64}, {64, 0, 1},
		} {
			if got := BackgroundShare(tc.budget, tc.concurrency); got != tc.want {
				t.Errorf("BackgroundShare(%d, %d) = %d, want %d", tc.budget, tc.concurrency, got, tc.want)
			}
		}
	})
	t.Run("background slots stop at their ceiling, count in the replica and repository limits and never queue", func(t *testing.T) {
		// A quarter of 32 is 8: the cap of Q-REPO-496 leaves the repository its share of 8.
		s := newSlots(32, nil)
		joined := func() bool { return true } // a joined fetch is not pre-empted (R-REPO-055): the client share below is the R-REPO-040 one
		ctx := context.Background()
		_, r1, err := s.acquireBackgroundJoined(ctx, 1, 8, 2, joined, false)
		if err != nil {
			t.Fatal(err)
		}
		_, r2, err := s.acquireBackgroundJoined(ctx, 1, 8, 2, joined, false)
		if err != nil {
			t.Fatal(err)
		}
		short, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
		defer cancel()
		if _, _, err := s.acquireBackground(short, 1, 8, 2); err == nil {
			t.Fatal("a third background fetch got a slot above the ceiling")
		}
		if s.background(1) != 2 || s.held() != 2 {
			t.Fatalf("background %d, held %d", s.background(1), s.held())
		}
		// The client path is the one of R-REPO-040: the repository's share (8 on one replica) has six slots left.
		var rels []*slotHold
		for range 6 {
			rel, _, err := s.acquire(ctx, 1, 8, 50*time.Millisecond)
			if err != nil {
				t.Fatalf("a client fetch found no slot: %v", err)
			}
			rels = append(rels, rel)
		}
		if _, _, err := s.acquire(ctx, 1, 8, 50*time.Millisecond); err == nil {
			t.Fatal("a client fetch got a slot above the repository's share")
		}
		r1.release()
		r2.release()
		for _, r := range rels {
			r.release()
		}
		if s.background(1) != 0 || s.held() != 0 {
			t.Fatalf("after release: background %d, held %d", s.background(1), s.held())
		}
	})
}

func TestClassification(t *testing.T) {
	rem := Remote{Repo: repository.Repository{Name: qr("r")}}
	rem.Settings.Availability.CircuitOpenSeconds = 300
	resp := func(status int, h ...string) *http.Response {
		r := &http.Response{StatusCode: status, Header: http.Header{}, Body: http.NoBody}
		for i := 0; i+1 < len(h); i += 2 {
			r.Header.Set(h[i], h[i+1])
		}
		return r
	}
	classify := func(status int, h ...string) failure {
		r := resp(status, h...)
		defer func() { _ = r.Body.Close() }()
		return classifyStatus(rem, r)
	}
	for name, tc := range map[string]struct {
		status int
		code   string
		count  bool
	}{
		"401":   {401, errs.CodeUpstreamAuthFailed, false},
		"403":   {403, errs.CodeUpstreamAuthFailed, false},
		"429":   {429, errs.CodeUpstreamRateLimited, true},
		"500":   {500, errs.CodeUpstreamError, true},
		"502":   {502, errs.CodeUpstreamError, true},
		"503":   {503, errs.CodeUpstreamError, true},
		"504":   {504, errs.CodeUpstreamError, true},
		"other": {418, errs.CodeUpstreamUnexpectedStatus, false},
		"3xx":   {300, errs.CodeUpstreamUnexpectedStatus, false},
	} {
		t.Run("R-REPO-029 "+name, func(t *testing.T) {
			f := classify(tc.status)
			if f.err.Code != tc.code || f.count != tc.count {
				t.Fatalf("%s count=%v, want %s %v", f.err.Code, f.count, tc.code, tc.count)
			}
		})
	}
	t.Run("R-REPO-029 an unexpected status is marked as a request the upstream does not serve, a server's failure is not", func(t *testing.T) {
		for status, want := range map[int]bool{300: true, 400: true, 405: true, 418: true, 501: true, 408: false, 500: false, 503: false, 521: false, 429: false, 401: false} {
			if got := errs.IsUpstreamNotServed(classify(status).err); got != want {
				t.Errorf("%d: marked %t, want %t", status, got, want)
			}
		}
	})
	t.Run("R-REPO-029 only a 403 without Retry-After is marked as a refusal of the path", func(t *testing.T) {
		for _, c := range []struct {
			status int
			header []string
			want   bool
		}{{403, nil, true}, {401, nil, false}, {403, []string{"Retry-After", "5"}, false}, {403, []string{"Retry-After", "soon"}, false}} {
			f := classify(c.status, c.header...)
			if got := errs.IsUpstreamForbidden(f.err); got != c.want || f.err.Code != errs.CodeUpstreamAuthFailed {
				t.Errorf("%d %v: marked %t with %s, want %t", c.status, c.header, got, f.err.Code, c.want)
			}
		}
		// A token service that refuses the credential says nothing of the path.
		treq := &http.Request{URL: must(url.Parse("https://token.example/t"))}
		r := resp(403)
		defer func() { _ = r.Body.Close() }()
		if he := tokenFailure(treq, classifyStatus(rem, r)); errs.IsUpstreamForbidden(he.err) || errs.IsUpstreamForbidden(he.fail.err) {
			t.Error("the token service's 403 is marked")
		}
	})
	t.Run("R-REPO-029 a 429 opens the circuit for its Retry-After, capped at the period", func(t *testing.T) {
		if f := classify(429, "Retry-After", "7"); f.retryAfter != 7*time.Second {
			t.Fatalf("%s", f.retryAfter)
		}
		if f := classify(429, "Retry-After", "100000"); f.retryAfter != 300*time.Second {
			t.Fatalf("%s", f.retryAfter)
		}
		if f := classify(429); f.retryAfter != 300*time.Second {
			t.Fatalf("without the header: %s", f.retryAfter)
		}
	})
	e := &Engine{}
	target := must(url.Parse("https://up.example/x"))
	t.Run("R-REPO-029 egress, source network, certificate and redirect failures do not count; connection and timeout do", func(t *testing.T) {
		for name, tc := range map[string]struct {
			err   error
			code  string
			count bool
		}{
			"egress":      {&outbound.EgressDeniedError{Rule: "deny"}, errs.CodeEgressDenied, false},
			"source":      {outbound.ErrSourceNetworkUnavailable, errs.CodeSourceNetworkUnavailable, false},
			"redirects":   {outbound.ErrTooManyRedirects, errs.CodeTooManyRedirects, false},
			"insecure":    {outbound.ErrInsecureRedirect, errs.CodeInsecureRedirect, false},
			"certificate": {x509.UnknownAuthorityError{}, errs.CodeTLSUntrusted, false},
			"refused":     {errors.New("dial tcp: connection refused"), errs.CodeUpstreamUnreachable, true},
			"deadline":    {context.DeadlineExceeded, errs.CodeUpstreamTimeout, true},
			"secret":      {errs.E(errs.UpstreamFailed, errs.CodeUpstreamSecretUnavailable, "x"), errs.CodeUpstreamSecretUnavailable, false},
			// R-REPO-025: the remote client did not send a request whose client request came back (wrapped as http.Client wraps it).
			"loop": {&url.Error{Op: "Get", URL: "https://up.example/x", Err: errs.E(errs.UpstreamFailed, errs.CodeUpstreamLoop, "x")}, errs.CodeUpstreamLoop, false},
			// R-TF-017: a module source's host, which is not the upstream, whose sentence is kept.
			"source host": {errs.E(errs.UpstreamFailed, errs.CodeUpstreamUnreachable, "x"), errs.CodeUpstreamUnreachable, false},
			"unreachable": {errors.New("boom"), errs.CodeUpstreamUnreachable, true},
		} {
			f := e.classifyError(context.Background(), rem, target, tc.err, false)
			if f.err.Code != tc.code || f.count != tc.count {
				t.Errorf("%s: %s count=%v, want %s %v", name, f.err.Code, f.count, tc.code, tc.count)
			}
		}
		// R-REPO-035: an untrusted certificate answers 502 tls_untrusted, is logged as a security event and is not counted.
		if f := e.classifyError(context.Background(), rem, target, x509.UnknownAuthorityError{}, false); f.err.Code != "tls_untrusted" || f.err.Status() != http.StatusBadGateway || f.event != "tls" {
			t.Errorf("an untrusted certificate: %s %d event=%q", f.err.Code, f.err.Status(), f.event)
		}
		if f := e.classifyError(context.Background(), rem, target, errors.New("x"), true); f.err.Code != errs.CodeUpstreamTimeout || !f.count {
			t.Errorf("a silent body: %+v", f)
		}
	})
}

type fakeNegatives struct {
	entry kv.NegativeEntry
	found bool
	err   error
	puts  int
}

func (f *fakeNegatives) Lookup(context.Context, int64, kv.FlightKey) (kv.NegativeEntry, bool, error) {
	return f.entry, f.found, f.err
}

func (f *fakeNegatives) Record(context.Context, int64, kv.FlightKey, kv.NegativeEntry, time.Duration) error {
	f.puts++
	return f.err
}

type fakeInvalid struct{ validAfter time.Time }

func (f fakeInvalid) MetadataValid(int64, string, time.Time) bool { return true }
func (f fakeInvalid) NegativeValid(_ int64, _ string, sentAt time.Time) bool {
	return !sentAt.Add(-5 * time.Second).Before(f.validAfter)
}

type countedLookups struct{ rejected int }

func (c *countedLookups) CountCacheLookup(_, result string) {
	if result == "rejected" {
		c.rejected++
	}
}

func TestNegativeReaders(t *testing.T) {
	now := time.Now()
	rem := Remote{id: 7}
	rem.Settings.Cache.NotFoundTTLSeconds = 60
	build := func(store kv.NegativeStore, inv fakeInvalid, c LookupCounter) *negatives {
		reg := must(cache.NewRegistry(nil, nil))
		return &negatives{
			l1:    cache.Register(reg, CacheNegativeL1, cache.Options[negKey, negEntry]{MaxEntries: 10, SafetyTTL: time.Hour}),
			store: store, inv: inv, counter: c, now: func() time.Time { return now },
		}
	}
	ctx := context.Background()
	t.Run("R-REPO-028 a Valkey hit is copied into the L1 and answers there afterwards", func(t *testing.T) {
		fs := &fakeNegatives{found: true, entry: kv.NegativeEntry{Status: 404, SentAt: now.Add(-time.Second)}}
		n := build(fs, fakeInvalid{}, nil)
		if _, ok := n.lookup(ctx, rem, "p", ""); !ok {
			t.Fatal("no hit")
		}
		fs.found = false
		if _, ok := n.lookup(ctx, rem, "p", ""); !ok {
			t.Fatal("the L1 did not answer")
		}
	})
	t.Run("R-REPO-028 an entry older than the period, or from the future beyond the allowance, does not count", func(t *testing.T) {
		for name, sent := range map[string]time.Time{"old": now.Add(-2 * time.Minute), "future": now.Add(10 * time.Second)} {
			c := &countedLookups{}
			n := build(&fakeNegatives{found: true, entry: kv.NegativeEntry{Status: 404, SentAt: sent}}, fakeInvalid{}, c)
			if _, ok := n.lookup(ctx, rem, "p", ""); ok || c.rejected != 1 {
				t.Errorf("%s: ok=%v rejected=%d", name, ok, c.rejected)
			}
		}
		n := build(&fakeNegatives{found: true, entry: kv.NegativeEntry{Status: 404, SentAt: now.Add(4 * time.Second)}}, fakeInvalid{}, nil)
		if _, ok := n.lookup(ctx, rem, "p", ""); !ok {
			t.Error("an entry 4 s ahead is inside the 5 s allowance")
		}
	})
	t.Run("R-REPO-028 an invalidation newer than the entry minus 5 s refuses it, in the L1 as well", func(t *testing.T) {
		c := &countedLookups{}
		fs := &fakeNegatives{found: true, entry: kv.NegativeEntry{Status: 404, SentAt: now.Add(-30 * time.Second)}}
		inv := fakeInvalid{validAfter: now.Add(-60 * time.Second)}
		n := build(fs, inv, c)
		if _, ok := n.lookup(ctx, rem, "p", ""); !ok {
			t.Fatal("no hit before the invalidation")
		}
		n.inv = fakeInvalid{validAfter: now} // an invalidation arrives
		if _, ok := n.lookup(ctx, rem, "p", ""); ok || c.rejected != 1 {
			t.Fatalf("ok=%v rejected=%d: the L1 entry must be refused and Valkey's too", ok, c.rejected)
		}
	})
	t.Run("R-REPO-028 with Valkey unavailable only the L1 answers, and notFoundTtlSeconds 0 records nothing", func(t *testing.T) {
		n := build(&fakeNegatives{err: kv.ErrUnavailable}, fakeInvalid{}, nil)
		if _, ok := n.lookup(ctx, rem, "p", ""); ok {
			t.Fatal("hit from an unavailable Valkey")
		}
		if err := n.record(ctx, rem, "p", "", 404, now); err != nil {
			t.Fatalf("an unavailable Valkey must not fail the request: %v", err)
		}
		if _, ok := n.lookup(ctx, rem, "p", ""); !ok {
			t.Fatal("the L1 did not keep the entry")
		}
		off := rem
		off.Settings.Cache.NotFoundTTLSeconds = 0
		fs := &fakeNegatives{}
		n = build(fs, fakeInvalid{}, nil)
		_ = n.record(ctx, off, "p", "", 404, now)
		if fs.puts != 0 {
			t.Fatal("a period of 0 recorded an entry")
		}
	})
}

func TestPrefixEnd(t *testing.T) {
	for in, want := range map[string]string{"pkg/e/": "pkg/e0", "a": "b", "": "", "\xff": "", "a\xff": "b"} {
		if got := prefixEnd(in); got != want {
			t.Errorf("prefixEnd(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestWithStatusKeepsTheError(t *testing.T) {
	t.Run("R-REPO-047 an error answer carries the Cache-Status header and keeps its code", func(t *testing.T) {
		orig := circuitHold{retryAfter: time.Minute}.miss()
		err := withStatus(orig, CacheStatus{Forwarded: "uri-miss", FwdStatus: 503})
		rec := httptest.NewRecorder()
		errs.Write(rec, httptest.NewRequest("GET", "/", nil), err, "id", nil)
		if rec.Code != 503 || rec.Header().Get("Cache-Status") != "quader; fwd=uri-miss; fwd-status=503" || rec.Header().Get("Retry-After") != "60" {
			t.Fatalf("%d %v", rec.Code, rec.Header())
		}
		if orig.Headers != nil {
			t.Fatal("the original error was changed")
		}
	})
}
