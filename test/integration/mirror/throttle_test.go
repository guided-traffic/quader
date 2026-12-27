//go:build integration

package mirror

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/npmstub"
	"github.com/guided-traffic/quader/test/stubkit"
)

// The engine against the throttling stub (E6b.4; R-REPO-054, R-REPO-059): the answers of a registry that rate-limits a client, with
// the real clock, the real stack and the stub's own record of what it was asked when.

const throttleScope = "@acme"

// sampler reads one series of a replica's metrics every 100 ms.
type sampler struct {
	mu     sync.Mutex
	series string
	at     []time.Time
	val    []float64
	cancel context.CancelFunc
	done   chan struct{}
}

func (r *rig) sample(rep *testenv.Replica, name string) *sampler {
	ctx, cancel := context.WithCancel(context.Background())
	s := &sampler{series: series(name), cancel: cancel, done: make(chan struct{})}
	url := "http://" + rep.OpsAddr() + "/metrics"
	go func() {
		defer close(s.done)
		for ctx.Err() == nil {
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
			if err == nil {
				if res, err := testenv.Client.Do(req); err == nil {
					b, _ := io.ReadAll(res.Body)
					res.Body.Close()
					if v := testenv.MetricValue(string(b), s.series); v >= 0 {
						s.mu.Lock()
						s.at, s.val = append(s.at, time.Now()), append(s.val, v)
						s.mu.Unlock()
					}
				}
			}
			select {
			case <-ctx.Done():
			case <-time.After(100 * time.Millisecond):
			}
		}
	}()
	r.t.Cleanup(s.stop)
	return s
}

func (s *sampler) stop() { s.cancel(); <-s.done }

// between returns the samples taken in [from, to].
func (s *sampler) between(from, to time.Time) (out []float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, at := range s.at {
		if !at.Before(from) && !at.After(to) {
			out = append(out, s.val[i])
		}
	}
	return out
}

func maxOf(v []float64) (m float64) {
	for _, x := range v {
		m = max(m, x)
	}
	return m
}

// throttleRig is a public registry with n packages under @acme, a runner and a client-serving replica, the stub throttling as the
// mode says, and a mirror of the given concurrency.
func throttleRig(t *testing.T, n, concurrency int, th stubkit.Throttle, clock mirrorClock) (*rig, *testenv.Replica, *testenv.Replica) {
	t.Helper()
	o := rigOptions{public: true, include: []string{throttleScope + "/*"}, mirror: settings{"concurrency": concurrency}}
	if clock != nil {
		o.clock = clock
	}
	r := newRig(t, o)
	r.publishMany(throttleScope, n)
	r.setStub(npmstub.Mode{Throttle: &th})
	return r, r.runner("runner"), r.web("web")
}

type mirrorClock interface {
	Now() time.Time
	Sleep(ctx context.Context, d time.Duration) error
}

// tarballTimes are the arrival times of the tarball requests, in order.
func (r *rig) tarballTimes() (out []time.Time) {
	for _, h := range tarballHits(r.traf.since(0)) {
		out = append(out, h.at)
	}
	return out
}

// waitTarballs waits until the stub has received n tarball requests and returns the time of the n-th.
func (r *rig) waitTarballs(n int) time.Time {
	r.t.Helper()
	var at time.Time
	testenv.WaitFor(r.t, fmt.Sprintf("the stub to receive %d tarball requests", n), passWithin, func() bool {
		ts := r.tarballTimes()
		if len(ts) < n {
			return false
		}
		at = ts[n-1]
		return true
	})
	return at
}

// resumeAfter is how long after t the next request of any kind arrived, ignoring the 300 ms after t in which requests that were
// in flight when the wait began may still arrive.
func (r *rig) resumeAfter(t time.Time) time.Duration {
	r.t.Helper()
	for _, h := range r.traf.since(0) {
		if h.at.After(t.Add(300 * time.Millisecond)) {
			return h.at.Sub(t)
		}
	}
	r.t.Fatalf("no request arrived after %s", t)
	return 0
}

func within(t *testing.T, what string, got, lo, hi time.Duration) {
	t.Helper()
	if got < lo || got > hi {
		t.Errorf("%s: %s, want between %s and %s", what, got.Round(10*time.Millisecond), lo, hi)
	}
}

func TestR_REPO_054_RetryAfterSecondsPausesThePassAndHalvesItsWindow(t *testing.T) {
	r, run, web := throttleRig(t, 20, 4, stubkit.Throttle{Mode: stubkit.ThrottleTooManyRequests, Class: npmstub.KindTarball, Nth: 11, RetryAfterSeconds: 7}, nil)
	window := r.sample(run, "quader_mirror_concurrency")
	// A client read before the pass: the client-serving replica has touched the repository, so it exports its upstream gauge.
	if a := r.get(web, throttleScope+"%2fp000"); a.Status != http.StatusOK {
		t.Fatalf("GET %s/p000: %d %s", throttleScope, a.Status, a.Body)
	}
	t0 := r.pass(run)
	hit11 := r.waitTarballs(11)

	t.Run("R-REPO-054 the pass sends no request for 7 s, a client reads a stored version meanwhile, and the upstream stays up", func(t *testing.T) {
		r := r.at(t)
		time.Sleep(1500 * time.Millisecond)
		stored := r.storedItems()
		if stored == 0 {
			t.Fatal("nothing is stored before the rate limit, so the client read below proves nothing")
		}
		var first string
		r.st.Query(`SELECT i.path FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1 AND i.path LIKE '%.tgz' ORDER BY i.path LIMIT 1`,
			func(rows pgx.Rows) error { return rows.Scan(&first) }, repoKey)
		doc := first[:strings.Index(first, "/-/")]
		mark := r.traf.mark()
		if a := r.get(web, first); a.Status != http.StatusOK {
			t.Errorf("GET %s while the upstream throttles the pass: %d %.200s", first, a.Status, a.Body)
		}
		if a := r.get(web, strings.Replace(doc, "/", "%2f", 1)); a.Status != http.StatusOK {
			t.Errorf("GET the document of %s: %d %.200s", doc, a.Status, a.Body)
		}
		if hits := r.traf.since(mark); len(hits) != 0 {
			t.Errorf("a client read of a stored version reached the upstream while the pass waits: %+v", hits)
		}
		for _, rep := range []*testenv.Replica{web, run} {
			if v := testenv.MetricValue(rep.Metrics(t), series("quader_remote_upstream_up")); v != 1 {
				t.Errorf("quader_remote_upstream_up on %s is %v while the upstream throttles the pass, want 1", rep.Name, v)
			}
		}
	})

	r.waitPass(t0, "full", "complete", passWithin)
	window.stop()

	t.Run("R-REPO-054 the first request after the answer comes 7 s later, and the pass completes with every tarball stored", func(t *testing.T) {
		r := r.at(t)
		within(t, "the pause after Retry-After: 7", r.resumeAfter(hit11), 6700*time.Millisecond, 9*time.Second)
		if n := r.storedItems(); n != 20 {
			t.Errorf("%d tarballs stored, want 20", n)
		}
		if n := r.stub.Throttled(); n != 1 {
			t.Errorf("the stub throttled %d requests, want 1", n)
		}
		if st := r.summary(); st["outcome"] != "complete" || st["itemsStored"] != float64(20) {
			t.Errorf("summary %v", st)
		}
	})

	t.Run("R-REPO-054 quader_mirror_concurrency is at most half of its value before the answer while the pass waits", func(t *testing.T) {
		r := r.at(t)
		before := maxOf(window.between(t0, hit11.Add(100*time.Millisecond)))
		during := window.between(hit11.Add(time.Second), hit11.Add(6*time.Second))
		if before < 2 || len(during) == 0 {
			t.Fatalf("the window was %v before the answer, %d samples during the wait", before, len(during))
		}
		if m := maxOf(during); m > before/2 {
			t.Errorf("the window during the wait is %v, before the answer it was %v: want at most half", m, before)
		}
		if got := r.metric(run, "quader_mirror_rate_limited_total", "reason", "too_many_requests"); got < 1 {
			t.Errorf("quader_mirror_rate_limited_total{reason=too_many_requests} = %v", got)
		}
		if got := r.metric(run, "quader_mirror_rate_limit_wait_seconds_total"); got < 6.5 || got > 7.5 {
			t.Errorf("quader_mirror_rate_limit_wait_seconds_total = %v, want 7", got)
		}
	})

	t.Run("R-REPO-057 the upstream log records of the throttled pass carry flight_role mirror and the job", func(t *testing.T) {
		seen429 := false
		var n int
		for _, line := range strings.Split(run.Logs.String(), "\n") {
			var rec map[string]any
			if json.Unmarshal([]byte(line), &rec) != nil || rec["log"] != "upstream" || rec["purpose"] != "remote" {
				continue
			}
			n++
			if rec["flight_role"] != "mirror" || rec["job_id"] == nil || rec["job_id"] == "" {
				t.Errorf("an upstream record of the pass: flight_role %v job_id %v: %.200s", rec["flight_role"], rec["job_id"], line)
			}
			if rec["status"] == float64(429) {
				seen429 = true
			}
		}
		if n == 0 || !seen429 {
			t.Errorf("%d upstream records, 429 seen: %v", n, seen429)
		}
	})
}

// R-REPO-054: a wait the upstream names in another form than Retry-After in seconds pauses the pass for that long, and the pass then
// stores every tarball. Each case is a stub of 10 packages that throttles one tarball request, a mirror of concurrency 4 and one pass;
// a form is a row. Data: 10 tarballs a case; about 6 and 4 s, most of it the wait.
func TestR_REPO_054_AWaitNamedAsADateOrAQuotaResetPausesThePassForThatLong(t *testing.T) {
	for _, c := range []struct {
		name     string
		throttle stubkit.Throttle
		lo, hi   time.Duration
		reason   string
	}{{
		// An HTTP date has whole seconds: the stub's date is the second 5 s ahead, cut down, so the wait is 4 to 5 s.
		name:     "R-REPO-054 a Retry-After date 5 s ahead pauses the pass for 5 s plus or minus 1 s",
		throttle: stubkit.Throttle{Mode: stubkit.ThrottleTooManyRequestsDate, Class: npmstub.KindTarball, Nth: 6, RetryAfterSeconds: 5},
		lo:       4 * time.Second,
		hi:       6 * time.Second,
		reason:   "too_many_requests",
	}, {
		// X-RateLimit-Reset is whole seconds since the epoch: the reset is cut down, so the wait is 3 to 4 s.
		name:     "R-REPO-054 a 403 with X-RateLimit-Remaining 0 and a reset 4 s ahead pauses the pass for about 4 s",
		throttle: stubkit.Throttle{Mode: stubkit.ThrottleQuota403, Class: npmstub.KindTarball, Nth: 5, RetryAfterSeconds: 4},
		lo:       2700 * time.Millisecond,
		hi:       5 * time.Second,
		reason:   "quota_header",
	}} {
		t.Run(c.name, func(t *testing.T) {
			r, run, _ := throttleRig(t, 10, 4, c.throttle, nil)
			t0 := r.pass(run)
			hit := r.waitTarballs(c.throttle.Nth)
			r.waitPass(t0, "full", "complete", passWithin)
			within(t, "the pause after the answer", r.resumeAfter(hit), c.lo, c.hi)
			if got := r.metric(run, "quader_mirror_rate_limited_total", "reason", c.reason); got < 1 {
				t.Errorf("quader_mirror_rate_limited_total{reason=%s} = %v", c.reason, got)
			}
			if n := r.storedItems(); n != 10 {
				t.Errorf("%d tarballs stored", n)
			}
		})
	}
}

// R-REPO-054: a pass that is told that its upstream's limit is almost used up, by the headers of an answer it wanted, sends nothing until
// the limit is renewed and then stores the rest; no request was refused, so none counts as a rate limit and the download queue of the
// repository is not held. Data: 10 tarballs; about 5 s, 3 of them the wait.
func TestR_REPO_054_APassWaitsUntilALimitThatIsAlmostUsedUpIsRenewed(t *testing.T) {
	const nth = 5
	r, run, _ := throttleRig(t, 10, 2, stubkit.Throttle{Mode: stubkit.ThrottleQuotaLow, Class: npmstub.KindTarball, Nth: nth, RetryAfterSeconds: 3}, nil)
	t0 := r.pass(run)
	hit := r.waitTarballs(nth)
	r.waitPass(t0, "full", "complete", passWithin)
	within(t, "the pause after the answer", r.resumeAfter(hit), 2700*time.Millisecond, 5*time.Second)
	if n := r.storedItems(); n != 10 {
		t.Errorf("%d tarballs stored, want 10", n)
	}
	if n := len(r.tarballTimes()); n != 10 {
		t.Errorf("the stub was asked for %d tarballs, want each of the 10 once", n)
	}
	for _, reason := range []string{"too_many_requests", "retry_after", "quota_header"} {
		if got := r.metric(run, "quader_mirror_rate_limited_total", "reason", reason); got > 0 {
			t.Errorf("quader_mirror_rate_limited_total{reason=%s} = %v, want none", reason, got)
		}
	}
	if got := r.metric(run, "quader_mirror_rate_limit_wait_seconds_total"); got < 2.5 || got > 3.5 {
		t.Errorf("quader_mirror_rate_limit_wait_seconds_total = %v, want 3", got)
	}
	if n := r.st.Number(`SELECT count(*) FROM remote_download_limits l JOIN repositories r ON r.id = l.repo_id WHERE r.key = $1`, repoKey); n != 0 {
		t.Errorf("%d limits hold the download queue, want none", n)
	}
}

func TestR_REPO_054_SlowDownWithoutAHintBacksOffExponentially(t *testing.T) {
	clock := &offsetClock{}
	r, run, _ := throttleRig(t, 8, 1, stubkit.Throttle{Mode: stubkit.ThrottleSlowDown, Class: npmstub.KindTarball, Nth: 3, Count: 3}, clock)
	t0 := r.pass(run)
	r.waitPass(t0, "full", "complete", passWithin)

	t.Run("R-REPO-054 three SlowDown answers in a row pause the pass within [0.5, 1], [1, 2] and [2, 4] seconds", func(t *testing.T) {
		ts := r.tarballTimes()
		if len(ts) < 6 {
			t.Fatalf("%d tarball requests", len(ts))
		}
		// Requests 3, 4 and 5 are throttled, one at a time (the window is 1). The pause is the engine's wait, read from the
		// injected clock; the gap between two requests at the stub is that wait plus the time a request takes to reach the stub,
		// which a loaded host lengthens (1.67 s for a wait of at most 1 s on 2026-11-26), so the gap bounds nothing from above.
		var waits []sleep
		for _, s := range clock.sleeps() {
			if s.d >= 400*time.Millisecond {
				waits = append(waits, s)
			}
		}
		if len(waits) != 3 {
			t.Fatalf("the engine slept %v, want three waits", waits)
		}
		// The engine decides a wait when the answer arrives and sleeps what is left of it, so a sleep is a little shorter than
		// the wait (1.9986 s of a wait of at least 2 s on 2026-11-23). Each side is held where it is exact, whatever the host's
		// load: the wait ends no earlier than its floor after the refused request reached the stub, no sleep is longer than the
		// ceiling, and the next request reaches the stub only after the wait has ended (the pass sends nothing while it waits).
		// Every time is the test process's own clock: the stub and the engine run in it.
		for i, rng := range [][2]time.Duration{{500 * time.Millisecond, time.Second}, {time.Second, 2 * time.Second}, {2 * time.Second, 4 * time.Second}} {
			if got := waits[i].end.Sub(ts[2+i]); got < rng[0] {
				t.Errorf("wait %d ends %s after its refused request, want at least %s", i+1, got, rng[0])
			}
			if waits[i].d > rng[1] {
				t.Errorf("wait %d sleeps %s, want at most %s", i+1, waits[i].d, rng[1])
			}
			t.Logf("wait %d: sleeps %s, ends %s after its refused request; the next request reaches the stub %s after its end",
				i+1, waits[i].d.Round(time.Millisecond), waits[i].end.Sub(ts[2+i]).Round(time.Millisecond), ts[3+i].Sub(waits[i].end).Round(time.Millisecond))
			if ts[3+i].Before(waits[i].end) {
				t.Errorf("request %d reached the stub %s before wait %d ended", 4+i, waits[i].end.Sub(ts[3+i]), i+1)
			}
		}
	})

	t.Run("R-REPO-054 the pass then completes and every tarball is stored once", func(t *testing.T) {
		r := r.at(t)
		if n := r.storedItems(); n != 8 {
			t.Errorf("%d tarballs stored, want 8", n)
		}
		if n := len(r.tarballTimes()); n != 8+3 {
			t.Errorf("the stub received %d tarball requests, want the 8 and the 3 it refused", n)
		}
		if got := r.metric(run, "quader_mirror_rate_limited_total", "reason", "slow_down"); got != 3 {
			t.Errorf("quader_mirror_rate_limited_total{reason=slow_down} = %v, want 3", got)
		}
		if got := r.metric(run, "quader_mirror_items_total", "result", "stored"); got != 8 {
			t.Errorf("quader_mirror_items_total{result=stored} = %v, want 8", got)
		}
	})
}

func TestR_REPO_054_ALongWaitEndsTheJobDeferredAndTheNextJobContinuesAtThatTime(t *testing.T) {
	clock := &offsetClock{}
	r, run, web := throttleRig(t, 10, 2, stubkit.Throttle{Mode: stubkit.ThrottleTooManyRequests, Class: npmstub.KindTarball, Nth: 4, Count: 1, RetryAfterSeconds: 3600}, clock)
	t0 := r.pass(run)
	deadline := time.Now().Add(passWithin)
	for {
		n, err := r.st.TryNumber(`SELECT count(*) FROM job WHERE kind = 'mirror-pass' AND state = 'succeeded' AND result->>'deferred' = 'rate_limited'`)
		if err == nil && n == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the job did not end deferred\n%s", r.diag())
		}
		time.Sleep(100 * time.Millisecond)
	}
	ended := time.Now()
	mark := r.traf.mark()

	t.Run("R-REPO-054 the job ends with the result deferred and the status shows rateLimit.until an hour ahead", func(t *testing.T) {
		r := r.at(t)
		res := r.jobResult("succeeded")
		until, err := time.Parse(time.RFC3339, fmt.Sprint(res["until"]))
		if res["deferred"] != "rate_limited" || err != nil {
			t.Fatalf("job result %v", res)
		}
		within(t, "the end of the wait", time.Until(until), 59*time.Minute, 61*time.Minute)
		a := r.api(web, http.MethodGet, "/api/v1/projects/it/repositories/"+repoKey+"/mirror", nil)
		doc := a.JSON(t)
		rl, _ := doc["rateLimit"].(map[string]any)
		statusUntil, err := time.Parse(time.RFC3339, fmt.Sprint(rl["until"]))
		if err != nil || doc["state"] != "waiting" {
			t.Fatalf("status %s", a.Body)
		}
		within(t, "rateLimit.until", time.Until(statusUntil), 59*time.Minute, 61*time.Minute)
		if rl["lastStatus"] != float64(429) || rl["waits"] != float64(1) {
			t.Errorf("rateLimit %v", rl)
		}
	})

	t.Run("R-REPO-054 the stub records no request of the mirror in the next 60 s", func(t *testing.T) {
		r := r.at(t)
		// The wait is an hour on the engine's clock. A dispatch now, a dispatch 59 s on and a few seconds of watching show that no
		// pass starts and nothing is sent; the 60 s themselves are not waited for.
		r.dispatch(run)
		time.Sleep(3 * time.Second)
		clock.advance(59 * time.Second)
		r.dispatch(run)
		time.Sleep(3 * time.Second)
		if hits := r.traf.since(mark); len(hits) != 0 {
			t.Errorf("%d requests after the job ended deferred: %+v", len(hits), hits[0])
		}
		if n := r.st.Number(`SELECT count(*) FROM job WHERE kind = 'mirror-pass'`); n != 1 {
			t.Errorf("%d mirror-pass jobs: the dispatch enqueued another before the wait was over", n)
		}
		if time.Since(ended) < 6*time.Second {
			t.Error("the observation was too short")
		}
	})

	t.Run("R-REPO-054 an hour on, the next job continues the pass from its pending names and completes it", func(t *testing.T) {
		r := r.at(t)
		r.setStub(npmstub.Mode{})
		clock.advance(time.Hour)
		r.dispatch(run)
		r.waitPass(t0, "full", "complete", passWithin)
		if n := r.storedItems(); n != 10 {
			t.Errorf("%d tarballs stored, want 10", n)
		}
		// The jobs of this pass, up to the one that completed it: the deferred one and its continuation. The pass started an hour
		// and a minute ago on the engine's clock, more than its interval, so the next pass is due at once (R-REPO-053), and the
		// dispatch of the next minute enqueues it as soon as the continuation has ended. That job belongs to the next pass and is
		// not counted; the exclusive key of the pass keeps it from starting before.
		var ends []string
		r.st.Query(`SELECT COALESCE(result->>'deferred', result->>'outcome', '') FROM job WHERE kind = 'mirror-pass'
			AND created_at <= (SELECT min(created_at) FROM job WHERE kind = 'mirror-pass' AND result->>'outcome' = 'complete')
			ORDER BY created_at`, func(rows pgx.Rows) error {
			var e string
			if err := rows.Scan(&e); err != nil {
				return err
			}
			ends = append(ends, e)
			return nil
		})
		if !slices.Equal(ends, []string{"rate_limited", "complete"}) {
			t.Errorf("the jobs of the pass ended %v, want the deferred one (rate_limited) and its continuation (complete)", ends)
		}
	})
}
