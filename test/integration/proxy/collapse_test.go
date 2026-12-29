//go:build integration

package proxy

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/proxy/proxytest"
	"github.com/guided-traffic/quader/internal/repository"
)

// advisorySample watches the database while a test runs: R-REPO-026 allows no advisory lock (R-ARCH-017).
type advisorySample struct {
	seen       atomic.Int64
	stop, done chan struct{}
}

func (e *env) sampleAdvisoryLocks() *advisorySample {
	s := &advisorySample{stop: make(chan struct{}), done: make(chan struct{})}
	go func() {
		defer close(s.done)
		for {
			select {
			case <-s.stop:
				return
			case <-time.After(25 * time.Millisecond):
			}
			e.mu.Lock()
			var n int64
			_ = e.admin.QueryRow(context.Background(),
				`SELECT count(*) FROM pg_locks l JOIN pg_database d ON d.oid = l.database WHERE l.locktype = 'advisory' AND d.datname = $1`, e.db).Scan(&n)
			e.mu.Unlock()
			s.seen.Add(n)
		}
	}()
	return s
}

func (s *advisorySample) finish() int64 {
	close(s.stop)
	<-s.done
	return s.seen.Load()
}

// transactionsEnd waits until every transaction that is open on the database now has ended, while the caller holds the upstream back:
// one that waits for the upstream, or for the replica that asks it, cannot end before the upstream goes on (R-REPO-026 step 5,
// R-ARCH-019). A short transaction whose goroutine waits for a processor ends as soon as it gets one, however busy the host is.
func (e *env) transactionsEnd(t *testing.T, while string) {
	t.Helper()
	e.mu.Lock()
	defer e.mu.Unlock()
	var since time.Time
	if err := e.admin.QueryRow(t.Context(), `SELECT clock_timestamp()`).Scan(&since); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(slotsBound); ; time.Sleep(20 * time.Millisecond) {
		var open int64
		var which string
		if err := e.admin.QueryRow(t.Context(), `SELECT count(*), COALESCE(string_agg(application_name || ' | ' || state || ' | ' || left(query, 200), E'\n'), '')
			FROM pg_stat_activity WHERE datname = $1 AND pid <> pg_backend_pid() AND backend_type = 'client backend' AND xact_start <= $2`,
			e.db, since).Scan(&open, &which); err != nil {
			t.Fatal(err)
		}
		if open == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d transactions stay open while %s:\n%s", open, while, which)
		}
	}
}

// countedWaits counts the waits for another replica's flight that began.
type countedWaits struct {
	kv.FlightLock
	n *atomic.Int64
}

func (w countedWaits) Wait(ctx context.Context, f kv.FlightKey) (kv.Outcome, error) {
	w.n.Add(1)
	return w.FlightLock.Wait(ctx, f)
}

// burst sends n requests for one artifact, half to each replica, and returns what the
// clients got.
func burst(n int, reps []*replica, rem proxy.Remote, path string, mutate ...func(*proxy.Request)) []served {
	out := make([]served, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out[i] = reps[i%len(reps)].artifact(rem, path, mutate...)
		}()
	}
	wg.Wait()
	return out
}

// bypasses names the fetches each replica ran without the cross-replica lock, by reason (quader_flight_lock_bypass_total).
func bypasses(reps ...*replica) string {
	var parts []string
	for _, r := range reps {
		for _, reason := range []string{"valkey_unavailable", "wait_timeout", "draining", "holder_long"} {
			if n := r.metric("quader_flight_lock_bypass_total", "reason", reason); n > 0 {
				parts = append(parts, fmt.Sprintf("%s bypassed for %s %v times", r.name, reason, n))
			}
		}
	}
	if len(parts) == 0 {
		return "no replica fetched without the lock"
	}
	return strings.Join(parts, ", ")
}

// givenUpFlights answers Acquire or Wait as a Valkey call given up on at valkey.command_timeout does: the cluster layer turns the
// deadline into kv.ErrUnavailable (F-135).
type givenUpFlights struct {
	kv.FlightLock
	acquire, wait bool
}

var errGivenUp = fmt.Errorf("%w: %w", kv.ErrUnavailable, context.DeadlineExceeded)

func (g givenUpFlights) Acquire(ctx context.Context, f kv.FlightKey) (*kv.FlightHold, bool, error) {
	if g.acquire {
		return nil, false, errGivenUp
	}
	return g.FlightLock.Acquire(ctx, f)
}

func (g givenUpFlights) Wait(ctx context.Context, f kv.FlightKey) (kv.Outcome, error) {
	if g.wait {
		return "", errGivenUp
	}
	return g.FlightLock.Wait(ctx, f)
}

func collapsedOrHit(s served) bool {
	cs := s.cacheStatus()
	return strings.Contains(cs, "collapsed") || strings.HasPrefix(cs, "quader; hit")
}

// TestCollapse is the collapsing protocol of R-REPO-026 on two replicas that share
// PostgreSQL, the object store and Valkey.
func TestCollapse(t *testing.T) {
	const path = "pkg/big/-/big-1.0.0.tgz"
	tarball := proxytest.Body("big", 400_000)
	slow := proxytest.Route{Body: tarball, Type: "application/octet-stream", Delay: time.Second}

	t.Run("R-REPO-026 100 concurrent misses over two replicas cause one upstream GET and one populate event", func(t *testing.T) {
		e := newEnv(t)
		up := e.upstream()
		// The upstream answers, and sends the second half, when the test lets it.
		answer, rest := make(chan struct{}), make(chan struct{})
		held := func(r *http.Request, until <-chan struct{}) {
			select {
			case <-until:
			case <-r.Context().Done():
			}
		}
		up.Set("/"+path, proxytest.Route{Handler: func(w http.ResponseWriter, r *http.Request) {
			held(r, answer)
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Length", strconv.Itoa(len(tarball)))
			_, _ = w.Write(tarball[:len(tarball)/2])
			w.(http.Flusher).Flush()
			held(r, rest)
			_, _ = w.Write(tarball[len(tarball)/2:])
		}})
		rem := e.remote("collapse", up)
		var waits atomic.Int64
		received := &receivedBytes{}
		opts := replicaOpts{downloads: received, flights: func(l kv.FlightLock) kv.FlightLock { return countedWaits{l, &waits} }}
		a, b := e.newReplica("a", opts), e.newReplica("b", opts)
		pop := proxytest.Allowed()
		sample := e.sampleAdvisoryLocks()
		answers := make(chan []served, 1)
		go func() {
			answers <- burst(100, []*replica{a, b}, rem, path, func(rq *proxy.Request) { rq.Populate = pop })
		}()
		waitFor(t, "one replica to ask the upstream and the other to wait for it, all 100 requests past the cache", slotsBound, func() bool {
			return up.Count("GET", "/"+path) > 0 && waits.Load() > 0 && pop.Asks() >= 100
		})
		e.transactionsEnd(t, "the upstream has not answered")
		close(answer)
		waitFor(t, "the first half of the body", slotsBound, func() bool { return received.n.Load() >= int64(len(tarball)/2) })
		e.transactionsEnd(t, "the upstream sends the body")
		close(rest)
		got := <-answers
		advisory := sample.finish()

		if n := up.Count("GET", "/"+path); n != 1 {
			t.Fatalf("the upstream saw %d GETs, want exactly 1 (%s)", n, bypasses(a, b))
		}
		collapsed := 0
		for i, s := range got {
			if s.status != 200 || !bytes.Equal(s.body, tarball) {
				t.Fatalf("request %d: %d, %d bytes (%v)", i, s.status, len(s.body), s.err)
			}
			if collapsedOrHit(s) {
				collapsed++
			}
		}
		if collapsed < 99 {
			t.Fatalf("%d of 100 responses are collapsed or hits, want at least 99", collapsed)
		}
		if pop.Records() != 1 {
			t.Fatalf("populate events = %d, want exactly 1: the number follows the fetches, not the requesters", pop.Records())
		}
		if advisory != 0 {
			t.Fatalf("advisory locks seen %d times", advisory)
		}
		if _, ok := getKey(t, e.valkeyAdmin(a), e.lockKey(rem, path, "")); ok {
			t.Fatal("the flight lock outlived the fetch")
		}
		if a.metric("quader_remote_collapsed_requests_total", "repo", "collapse")+b.metric("quader_remote_collapsed_requests_total", "repo", "collapse") < 90 {
			t.Fatal("quader_remote_collapsed_requests_total did not count the waiters")
		}
	})

	t.Run("R-REPO-026 with Valkey unavailable 100 requests succeed and the upstream sees at most one GET per replica", func(t *testing.T) {
		e := newEnv(t)
		up := e.upstream()
		up.Set("/"+path, slow)
		rem := e.remote("collapse-down", up)
		a, b := e.newReplica("a", replicaOpts{valkey: vkUnreachable}), e.newReplica("b", replicaOpts{valkey: vkUnreachable})
		got := burst(100, []*replica{a, b}, rem, path)
		for i, s := range got {
			if s.status != 200 || !bytes.Equal(s.body, tarball) {
				t.Fatalf("request %d: %d (%v)", i, s.status, s.err)
			}
		}
		if n := up.Count("GET", "/"+path); n < 1 || n > 2 {
			t.Fatalf("the upstream saw %d GETs, want at most one per replica", n)
		}
		if got := a.metric("quader_flight_lock_bypass_total", "reason", "valkey_unavailable") + b.metric("quader_flight_lock_bypass_total", "reason", "valkey_unavailable"); got < 1 {
			t.Fatal("the bypass was not counted")
		}
	})

	t.Run("R-REPO-026 a holder that dies without releasing frees the flight within the lock TTL plus one poll", func(t *testing.T) {
		e := newEnv(t)
		up := e.upstream()
		up.Set("/"+path, proxytest.Route{Body: tarball, Type: "application/octet-stream"})
		const coldPath = "pkg/big/-/big-1.0.1.tgz"
		up.Set("/"+coldPath, proxytest.Route{Body: tarball, Type: "application/octet-stream"})
		rem := e.remote("collapse-kill", up)
		ttl := 3 * time.Second
		b := e.newReplica("b", replicaOpts{cluster: func(c *config.Cluster) { c.FlightLockTTL = ttl }})
		// The holder is another process that takes the flight and is killed: its client
		// closes, so nothing extends or releases the lock and its key expires by itself.
		holderVK, _ := e.valkeyClient("holder", vkReal)
		holder := kv.NewFlightLock(holderVK, kv.FlightLockOptions{TTL: ttl, PollInterval: 100 * time.Millisecond})
		h, ok, err := holder.Acquire(context.Background(), kv.NewFlightKey(rem.ID(), rem.Settings.URL, path, ""))
		if err != nil || !ok || h == nil {
			t.Fatalf("Acquire: %v %v", ok, err)
		}
		holderVK.Close()
		start := time.Now()
		got := b.artifact(rem, path)
		took := time.Since(start)
		if got.status != 200 || !bytes.Equal(got.body, tarball) {
			t.Fatalf("%d (%v)", got.status, got.err)
		}
		if n := e.number("SELECT count(*) FROM remote_cache_entries"); n != 1 {
			t.Fatalf("entries = %d, want one for the complete body", n)
		}
		// Once the key has expired the waiter's next poll (100 ms) finds it gone, and
		// the waiter fetches the body itself: an upstream GET of 400 kB, the object
		// store and the database. That is CPU work, and a fixed margin on it fails on
		// a loaded machine (4.6 s against a bound of 4.5 s beside seven agents on the
		// stack). What the test pins is that the waiter is woken by the expiry and
		// the poll, not by the wait bound. So the bound is the lock's life plus ten
		// polls (1 s) plus four times what the same fetch costs on a path nobody
		// holds, measured right after under the same load. A waiter that wakes on
		// the wait bound exceeds it.
		coldStart := time.Now()
		if cold := b.artifact(rem, coldPath); cold.status != 200 || !bytes.Equal(cold.body, tarball) {
			t.Fatalf("cold fetch: %d (%v)", cold.status, cold.err)
		}
		cold := time.Since(coldStart)
		if limit := ttl + time.Second + 4*cold; took < time.Second || took > limit {
			t.Fatalf("the waiter was served after %s; the lock lives %s, the poll is 100 ms and a cold fetch takes %s (limit %s)", took, ttl, cold, limit)
		}
		t.Logf("waiter served %s after the take, a cold fetch %s", took, cold)
	})

	// The graceful stop of a replica that leads a fill while the body streams (R-REPO-049's drain during a cold install, at the
	// engine): the drain, then the cancellation 5 s before the deadline (R-ARCH-024 steps 1 and 4).
	t.Run("R-REPO-026 R-REPO-049 R-ARCH-024 a holder that is drained and cancelled mid-body releases with failed, the waiter takes over at once and no partial body is stored", func(t *testing.T) {
		e := newEnv(t)
		up := e.upstream()
		up.Set("/"+path, proxytest.Route{Body: tarball, Type: "application/octet-stream", Chunk: 20_000, ChunkDelay: 300 * time.Millisecond})
		rem := e.remote("collapse-quiesce", up)
		var waits atomic.Int64
		a := e.newReplica("a", replicaOpts{})
		b := e.newReplica("b", replicaOpts{flights: func(l kv.FlightLock) kv.FlightLock { return countedWaits{l, &waits} }})
		first := make(chan served, 1)
		go func() { first <- a.artifact(rem, path) }()
		waitFor(t, "the first fetch to reach the upstream", slotsBound, func() bool { return up.Count("GET", "/"+path) == 1 })
		follower, joining := make(chan served, 1), proxytest.Allowed()
		go func() { follower <- a.artifact(rem, path, func(rq *proxy.Request) { rq.Populate = joining }) }()
		second := make(chan served, 1)
		go func() { second <- b.artifact(rem, path) }()
		waitFor(t, "the follower to join a's flight and the second request to wait on it from b", slotsBound, func() bool {
			return joining.Asks() > 0 && waits.Load() > 0
		})
		start := time.Now()
		a.engine.Drain(context.Background())
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		a.engine.Quiesce(ctx)
		cancel()
		// b fetches the whole body anew (20 chunks of 300 ms), so nothing it stores can be here yet: a row now is a's partial body.
		if n := e.number("SELECT count(*) FROM remote_cache_entries"); n != 0 {
			t.Fatalf("%d entries right after the cancelled fill, want none for its partial body", n)
		}
		// A client of the stopped replica gets the whole body or an answer it retries: the shutdown's 503 with Retry-After, or a
		// cut transfer whose tail was withheld (R-REPO-041).
		for name, ch := range map[string]chan served{"the leader's own client": first, "the follower on the drained replica": follower} {
			s := <-ch
			t.Logf("%s got %d, aborted %v, Retry-After %q", name, s.status, s.aborted, s.header.Get("Retry-After"))
			switch {
			case s.status == http.StatusOK && bytes.Equal(s.body, tarball):
				if name == "the leader's own client" {
					t.Fatal("the cancelled fetch's own client completed its download")
				}
			case s.aborted:
			case s.status == http.StatusServiceUnavailable && s.header.Get("Retry-After") != "":
			default:
				t.Fatalf("%s got %d (aborted %v, Retry-After %q, %v), want the whole body or a retryable answer",
					name, s.status, s.aborted, s.header.Get("Retry-After"), s.err)
			}
		}
		if s := next(t, "the answer of the waiter", second); s.status != 200 || !bytes.Equal(s.body, tarball) {
			t.Fatalf("the waiter got %d (%v)", s.status, s.err)
		}
		if n := up.Count("GET", "/"+path); n != 2 {
			t.Fatalf("the upstream saw %d GETs, want the cancelled one and the takeover", n)
		}
		// The waiter takes over when the holder releases the flight, not when the lock expires (cluster.flight_lock_ttl, 30 s). Its own
		// transfer, 20 chunks of 300 ms, is not part of that.
		if took := up.Seen()[1].At.Sub(start); took > 10*time.Second {
			t.Fatalf("the waiter asked the upstream %s after the holder's stop", took)
		}
		if n := e.number("SELECT count(*) FROM remote_cache_entries WHERE blob_sha256 = $1", proxytest.SHA256(tarball)); n != 1 ||
			e.number("SELECT count(*) FROM remote_cache_entries") != 1 {
			t.Fatalf("%d entries of the whole body, want exactly one entry and it the whole body", n)
		}
	})

	t.Run("R-REPO-026 a draining replica takes no lock and bypasses with reason draining", func(t *testing.T) {
		e := newEnv(t)
		up := e.upstream()
		up.Set("/"+path, slow)
		rem := e.remote("collapse-drain", up)
		a := e.newReplica("a", replicaOpts{})
		a.engine.Drain(context.Background())
		admin := e.valkeyAdmin(a)
		res := make(chan served, 1)
		go func() { res <- a.artifact(rem, path) }()
		waitFor(t, "the fetch to reach the upstream", slotsBound, func() bool { return up.Count("GET", "/"+path) == 1 })
		if v, ok := getKey(t, admin, e.lockKey(rem, path, "")); ok {
			t.Fatalf("a draining replica took the lock: %q", v)
		}
		if s := <-res; s.status != 200 || !bytes.Equal(s.body, tarball) {
			t.Fatalf("%d (%v)", s.status, s.err)
		}
		if got := a.metric("quader_flight_lock_bypass_total", "reason", "draining"); got != 1 {
			t.Fatalf("quader_flight_lock_bypass_total{reason=draining} = %v", got)
		}
	})

	t.Run("R-REPO-026 a draining replica joins a flight another replica holds as a waiter", func(t *testing.T) {
		e := newEnv(t)
		up := e.upstream()
		g := newGate(t) // the upstream holds b's fetch until a waits for it
		up.Set("/"+path, g.routeOf(tarball))
		rem := e.remote("collapse-drain-wait", up, patientUpstream)
		var waits atomic.Int64
		a := e.newReplica("a", replicaOpts{flights: func(l kv.FlightLock) kv.FlightLock { return countedWaits{l, &waits} }})
		b := e.newReplica("b", replicaOpts{})
		first := make(chan served, 1)
		go func() { first <- b.artifact(rem, path) }()
		// The subject is a waiter on a flight that Valkey shows held. A Valkey call given up on at valkey.command_timeout (500 ms,
		// the default this harness keeps) counts as Valkey unavailable for that call: the holder then fetches without the lock,
		// and a draining replica whose wait is given up on fetches under its own single-flight (R-REPO-026, Valkey unavailable).
		// Both are allowed and both answer the draining replica's request with a fetch of its own, the "uri-miss; stored" of Test
		// and Release 43179952672 (F-135); the forced subtests below pin them. When one of them happened here, this run did not
		// exercise its subject, and it says so instead of failing.
		admin := e.valkeyAdmin(a)
		waitFor(t, "the holder to reach the upstream", slotsBound, func() bool { return up.Count("GET", "/"+path) == 1 })
		if _, held := getKey(t, admin, e.lockKey(rem, path, "")); !held {
			if b.metric("quader_flight_lock_bypass_total", "reason", "valkey_unavailable") == 0 {
				t.Fatalf("b reached the upstream without the flight and without a Valkey call given up on (%s)", bypasses(a, b))
			}
			g.release()
			<-first
			t.Skipf("b's acquire was given up on and b fetched without the lock (%s): the subject needs Valkey to answer within valkey.command_timeout", bypasses(a, b))
		}
		a.engine.Drain(context.Background())
		second := make(chan served, 1)
		go func() { second <- a.artifact(rem, path) }()
		waitFor(t, "the draining replica to wait for the flight, or to fetch itself", slotsBound, func() bool {
			return waits.Load() > 0 || up.Count("GET", "/"+path) > 1
		})
		g.release()
		s := next(t, "the answer of the draining replica", second)
		<-first
		if s.status != 200 || !bytes.Equal(s.body, tarball) {
			t.Fatalf("%d %q (%v); %s", s.status, s.cacheStatus(), s.err, bypasses(a, b))
		}
		if !collapsedOrHit(s) {
			if a.metric("quader_flight_lock_bypass_total", "reason", "valkey_unavailable") == 0 {
				t.Fatalf("the draining replica fetched itself while b held the flight and Valkey answered: %q; %s", s.cacheStatus(), bypasses(a, b))
			}
			t.Skipf("the draining replica's wait was given up on and it fetched itself (%s): the subject needs Valkey to answer within valkey.command_timeout", bypasses(a, b))
		}
		if n := up.Count("GET", "/"+path); n != 1 {
			t.Fatalf("the upstream saw %d GETs", n)
		}
		if got := a.metric("quader_flight_lock_bypass_total", "reason", "draining"); got != 0 {
			t.Fatalf("the draining replica waited and still counted a bypass: %v", got)
		}
	})

	t.Run("R-REPO-026 a draining replica whose wait is given up on fetches under its own single-flight", func(t *testing.T) {
		e := newEnv(t)
		up := e.upstream()
		g := newGate(t) // the upstream holds both fetches until it has both
		up.Set("/"+path, g.routeOf(tarball))
		rem := e.remote("collapse-drain-wait-lost", up, patientUpstream)
		a := e.newReplica("a", replicaOpts{flights: func(l kv.FlightLock) kv.FlightLock { return givenUpFlights{FlightLock: l, wait: true} }})
		b := e.newReplica("b", replicaOpts{})
		first := make(chan served, 1)
		go func() { first <- b.artifact(rem, path) }()
		waitFor(t, "the holder to reach the upstream", slotsBound, func() bool { return up.Count("GET", "/"+path) == 1 })
		if _, held := getKey(t, e.valkeyAdmin(a), e.lockKey(rem, path, "")); !held {
			t.Fatalf("b reached the upstream without holding the flight (%s)", bypasses(a, b))
		}
		a.engine.Drain(context.Background())
		second := make(chan served, 1)
		go func() { second <- a.artifact(rem, path) }()
		waitFor(t, "the draining replica's own fetch beside the holder's", slotsBound, func() bool { return g.held.Load() == 2 })
		g.release()
		s := next(t, "the answer of the draining replica", second)
		<-first
		if s.status != 200 || !bytes.Equal(s.body, tarball) || collapsedOrHit(s) {
			t.Fatalf("%d %q (%v), want the draining replica's own fetch; %s", s.status, s.cacheStatus(), s.err, bypasses(a, b))
		}
		if got := a.metric("quader_flight_lock_bypass_total", "reason", "valkey_unavailable"); got != 1 {
			t.Fatalf("the own fetch was not counted as valkey_unavailable: %s", bypasses(a, b))
		}
		if n := up.Count("GET", "/"+path); n != 2 {
			t.Fatalf("the upstream saw %d GETs, want the holder's and the draining replica's own", n)
		}
	})

	t.Run("R-REPO-026 a draining replica fetches under its own single-flight when the holder's acquire was given up on", func(t *testing.T) {
		e := newEnv(t)
		up := e.upstream()
		g := newGate(t) // the upstream holds both fetches until it has both
		up.Set("/"+path, g.routeOf(tarball))
		rem := e.remote("collapse-drain-nolock", up, patientUpstream)
		a := e.newReplica("a", replicaOpts{})
		b := e.newReplica("b", replicaOpts{flights: func(l kv.FlightLock) kv.FlightLock { return givenUpFlights{FlightLock: l, acquire: true} }})
		first := make(chan served, 1)
		go func() { first <- b.artifact(rem, path) }()
		waitFor(t, "the holder to reach the upstream", slotsBound, func() bool { return up.Count("GET", "/"+path) == 1 })
		a.engine.Drain(context.Background())
		second := make(chan served, 1)
		go func() { second <- a.artifact(rem, path) }()
		waitFor(t, "the draining replica's own fetch beside the holder's", slotsBound, func() bool { return g.held.Load() == 2 })
		g.release()
		s := next(t, "the answer of the draining replica", second)
		<-first
		if s.status != 200 || !bytes.Equal(s.body, tarball) || collapsedOrHit(s) {
			t.Fatalf("%d %q (%v), want the draining replica's own fetch; %s", s.status, s.cacheStatus(), s.err, bypasses(a, b))
		}
		if b.metric("quader_flight_lock_bypass_total", "reason", "valkey_unavailable") != 1 || a.metric("quader_flight_lock_bypass_total", "reason", "draining") != 1 {
			t.Fatalf("want b's fetch counted as valkey_unavailable and a's as draining: %s", bypasses(a, b))
		}
		if n := up.Count("GET", "/"+path); n != 2 {
			t.Fatalf("the upstream saw %d GETs, want one per replica", n)
		}
	})

	t.Run("R-REPO-026 waiters complete by polling when the outcome message never arrives", func(t *testing.T) {
		e := newEnv(t)
		up := e.upstream()
		up.Set("/"+path, slow)
		rem := e.remote("collapse-poll", up)
		// The holder is a hand-written lock whose release publishes nothing; the entry is
		// stored by a replica that does not use the lock, and the key is then deleted.
		var waits atomic.Int64
		b := e.newReplica("b", replicaOpts{
			cluster: func(c *config.Cluster) { c.FlightLockTTL = 30 * time.Second },
			flights: func(l kv.FlightLock) kv.FlightLock { return countedWaits{l, &waits} },
		})
		plain := e.newReplica("plain", replicaOpts{valkey: vkUnreachable})
		admin := e.valkeyAdmin(b)
		setForeign(t, admin, e.lockKey(rem, path, ""), 30*time.Second)
		type finished struct {
			served
			at time.Time
		}
		results, pop := make(chan finished, 50), proxytest.Allowed()
		for range 50 {
			go func() {
				s := b.artifact(rem, path, func(rq *proxy.Request) { rq.Populate = pop })
				results <- finished{s, time.Now()}
			}()
		}
		waitFor(t, "all 50 requests past the cache and their flight to wait for the lock", slotsBound, func() bool {
			return waits.Load() > 0 && pop.Asks() >= 50
		})
		if s := plain.artifact(rem, path); s.status != 200 {
			t.Fatalf("%d", s.status)
		}
		released := time.Now()
		delKey(t, admin, e.lockKey(rem, path, ""))
		var last time.Time
		for range 50 {
			s := next(t, "the answer of a waiter", results)
			if s.status != 200 || !bytes.Equal(s.body, tarball) {
				t.Fatalf("%d (%v)", s.status, s.err)
			}
			if s.at.After(last) {
				last = s.at
			}
		}
		// Every waiter notices the missing key within one poll (100 ms) and then
		// serves the stored entry like a hit: 50 bodies of 400 kB through the
		// replica, the database and the object store. That serving is CPU work,
		// and a fixed bound on it fails on a loaded runner (the last waiter was
		// served 2 to 5 s after the delete with 30 busy processes beside the
		// test, while the poll itself is a timer of 100 ms). What the test pins is
		// that the waiters are woken by the poll and not by the lock's TTL (30 s)
		// or the wait bound. So the bound is ten polls (1 s) for the wake-up plus
		// four times what the same 50 requests cost as plain hits right now, under
		// the same load (the waiters were 0.4 to 2.5 times that in 42 runs under
		// load). A waiter that wakes on the TTL or the wait bound exceeds it.
		took := last.Sub(released)
		hitsStart := time.Now()
		for i, s := range burst(50, []*replica{b}, rem, path) {
			if s.status != 200 || !bytes.Equal(s.body, tarball) {
				t.Fatalf("hit %d: %d (%v)", i, s.status, s.err)
			}
		}
		hits := time.Since(hitsStart)
		if limit := time.Second + 4*hits; took > limit {
			t.Fatalf("the waiters needed %s after the lock vanished; the poll interval is 100 ms and 50 hits take %s (limit %s)", took, hits, limit)
		}
		t.Logf("waiters %s after the delete, 50 hits %s", took, hits)
		if n := up.Count("GET", "/"+path); n != 1 {
			t.Fatalf("the upstream saw %d GETs", n)
		}
	})

	t.Run("R-REPO-026 a foreign lock delays a fetch by proxy.fetch_wait_timeout_seconds and counts wait_timeout", func(t *testing.T) {
		e := newEnv(t)
		up := e.upstream()
		up.Set("/"+path, proxytest.Route{Body: tarball, Type: "application/octet-stream"})
		rem := e.remote("collapse-foreign", up)
		b := e.newReplica("b", replicaOpts{proxy: func(p *config.Proxy) { p.FetchWaitTimeoutSeconds = 5 }})
		setForeign(t, e.valkeyAdmin(b), e.lockKey(rem, path, ""), time.Minute)
		start := time.Now()
		s := b.artifact(rem, path)
		took := time.Since(start)
		if s.status != 200 || !bytes.Equal(s.body, tarball) {
			t.Fatalf("%d (%v)", s.status, s.err)
		}
		if took < 4*time.Second || took > 8*time.Second {
			t.Fatalf("served after %s, want about 5 s", took)
		}
		if got := b.metric("quader_flight_lock_bypass_total", "reason", "wait_timeout"); got != 1 {
			t.Fatalf("quader_flight_lock_bypass_total{reason=wait_timeout} = %v", got)
		}
	})

	t.Run("R-REPO-026 a foreign lock without expiry on an expired document serves it stale after the refresh timeout", func(t *testing.T) {
		e := newEnv(t)
		up := e.upstream()
		doc := []byte(`{"name":"held"}`)
		up.Set("/pkg/held", proxytest.Route{Body: doc, Type: "application/json", ETag: `"h1"`})
		rem := e.remote("collapse-stale", up, func(s *repository.RemoteSettings) {
			s.Cache.MetadataTTLSeconds, s.Cache.MetadataRefreshTimeoutSeconds = 1, 2
		})
		b := e.newReplica("b", replicaOpts{proxy: func(p *config.Proxy) { p.FetchWaitTimeoutSeconds = 5 }})
		if s := b.metadata(rem, "pkg/held"); s.status != 200 {
			t.Fatalf("%d", s.status)
		}
		time.Sleep(1200 * time.Millisecond) // the document expires
		admin := e.valkeyAdmin(b)
		setForeign(t, admin, e.lockKey(rem, "pkg/held", ""), 0)
		t.Cleanup(func() { delKey(t, admin, e.lockKey(rem, "pkg/held", "")) })
		start := time.Now()
		s := b.metadata(rem, "pkg/held")
		took := time.Since(start)
		if s.status != 200 || !bytes.Equal(s.body, doc) || !strings.Contains(s.cacheStatus(), "detail=served-stale") {
			t.Fatalf("%d %q", s.status, s.cacheStatus())
		}
		if took < 1500*time.Millisecond || took > 3*time.Second {
			t.Fatalf("served stale after %s, want about 2 s", took)
		}
		waitFor(t, "the revalidation without the lock", slotsBound, func() bool { return up.Conditional("/pkg/held") == 1 })
		if seen := up.Seen(); seen[len(seen)-1].At.Sub(start) < 4*time.Second {
			t.Fatalf("the conditional request came %s after the request, the wait bound is 5 s", seen[len(seen)-1].At.Sub(start))
		}
		// The upstream sees the conditional request before the replica has stored the refreshed entry, so a request in that
		// gap joins the revalidation in flight (fwd=stale, collapsed); once it is stored, the entry is a fresh hit again.
		waitFor(t, "the refreshed entry served as a fresh hit", slotsBound, func() bool {
			return strings.HasPrefix(b.metadata(rem, "pkg/held").cacheStatus(), "quader; hit; ttl=")
		})
	})

	t.Run("R-REPO-026 two fetches that return different bytes leave one entry and a proxy.upstream_digest_changed event", func(t *testing.T) {
		e := newEnv(t)
		up := e.upstream()
		var n atomic.Int64
		first, second := proxytest.Body("first", 300_000), proxytest.Body("second", 300_000)
		c := &concurrency{}
		c.expect(2) // each fetch waits in the upstream for the other, so neither replica finds what the other stored
		up.Set("/"+path, proxytest.Route{Handler: func(w http.ResponseWriter, r *http.Request) {
			body := first
			if n.Add(1) > 1 {
				body = second
			}
			c.enter()
			defer c.leave()
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write(body)
		}})
		rem := e.remote("collapse-dup", up, patientUpstream)
		a, b := e.newReplica("a", replicaOpts{valkey: vkUnreachable}), e.newReplica("b", replicaOpts{valkey: vkUnreachable})
		got := burst(2, []*replica{a, b}, rem, path)
		if c := e.number("SELECT count(*) FROM remote_cache_entries WHERE kind = 'artifact'"); c != 1 {
			t.Fatalf("entries = %d, want exactly one", c)
		}
		stored := first
		if e.number("SELECT count(*) FROM blobs WHERE sha256 = $1", proxytest.SHA256(second)) == 1 &&
			e.number("SELECT count(*) FROM remote_cache_entries WHERE blob_sha256 = $1", proxytest.SHA256(second)) == 1 {
			stored = second
		}
		completed := 0
		for i, s := range got {
			switch {
			case s.aborted:
			case s.status == 200 && bytes.Equal(s.body, stored):
				completed++
			default:
				t.Fatalf("response %d: %d, %d bytes, aborted %v: neither aborted nor the stored artifact", i, s.status, len(s.body), s.aborted)
			}
		}
		if completed == 0 {
			t.Fatal("no client completed")
		}
		changed := len(a.rec.ofType(audit.EventProxyUpstreamDigestChanged)) + len(b.rec.ofType(audit.EventProxyUpstreamDigestChanged))
		if changed < 1 {
			t.Fatal("no proxy.upstream_digest_changed event")
		}
	})
}
