package mirror

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/mirror/quota"
)

// The pace a pass takes from the upstream's own count of what is left of its rate limit (R-REPO-054, Q-REPO-38640): unit, on the fake
// clock, names of one version each.

// quotaRig is a pass over n names whose plans answer with the quota say gives for the n-th request, from 1.
func quotaRig(t *testing.T, n int, say func(call int) (quota.Quota, bool)) *rig {
	t.Helper()
	g := newRig(t, nil, `{"concurrency":1}`)
	names := make([]string, 0, n)
	for i := range n {
		name := string(rune('a' + i))
		names = append(names, name)
		g.plan(name, "1.0.0")
	}
	g.names(names...)
	calls := 0 // the window of one sends one request at a time
	g.host.lister.planHook = func(ctx context.Context, _ string) {
		calls++
		if q, ok := say(calls); ok {
			quota.Note(ctx, q)
		}
	}
	return g
}

func (g *rig) complete(t *testing.T) *result {
	t.Helper()
	res, err := g.run()
	if err != nil {
		t.Fatal(err)
	}
	mustEqual(t, "outcome", fmt.Sprint(res.get("outcome")), "complete")
	mustEqual(t, "failed items", g.item(ResultFailed), 0)
	return res
}

// TestR_REPO_054_APassPausesWhileOnlyTheClientsShareOfTheQuotaIsLeft: the pass sends at its own pace while more than a tenth of the limit
// is left; an answer that leaves no more makes it send nothing until the limit is renewed, before the upstream refuses anything. The pause
// is a wait of the pass and no rate-limit answer.
func TestR_REPO_054_APassPausesWhileOnlyTheClientsShareOfTheQuotaIsLeft(t *testing.T) {
	g := quotaRig(t, 4, func(call int) (quota.Quota, bool) {
		left := []int64{12, 11, 10, 99}[call-1]
		return quota.Quota{Limit: 100, Remaining: left, Reset: 40 * time.Second}, true
	})
	g.complete(t)
	if got := g.clock.slept(); !slices.Equal(got, []time.Duration{40 * time.Second}) {
		t.Fatalf("waits %v, want one of 40 s after the third answer", got)
	}
	mustContain(t, "each tarball stored once", g.host.stored(), g.paths("a", "b", "c", "d")...)
	mustEqual(t, "wait seconds counted", val(g.met.RateLimitWait.WithLabelValues("it/npm-mirror")), 40)
	mustEqual(t, "no rate-limit answer counted", val(g.met.RateLimited.WithLabelValues("it/npm-mirror", "quota_header")), 0)
	mustEqual(t, "no rate-limit event", len(g.rec.of(audit.EventMirrorRateLimited)), 0)
	mustEqual(t, "the pauses the status counts", g.store.pauses(), 1)
}

// TestR_REPO_054_AQuotaWithoutARenewalIsWaitedOutByTheBackoff: an answer that names no renewal makes the pass wait as after a rate-limit
// answer without a hint, longer from one low answer to the next; an answer with enough left starts the back-off again, one that says
// nothing of the limit, such as a file store's, does not.
func TestR_REPO_054_AQuotaWithoutARenewalIsWaitedOutByTheBackoff(t *testing.T) {
	low, enough := quota.Quota{Limit: 10800, Remaining: 1000}, quota.Quota{Limit: 10800, Remaining: 9000}
	g := quotaRig(t, 6, func(call int) (quota.Quota, bool) {
		return []quota.Quota{low, low, {}, low, enough, low}[call-1], call != 3
	})
	g.complete(t)
	// The draw is the middle of [d/2, d]; a wait is at least a second.
	want := []time.Duration{time.Second, 1500 * time.Millisecond, 3 * time.Second, time.Second}
	if got := g.clock.slept(); !slices.Equal(got, want) {
		t.Fatalf("waits %v, want %v", got, want)
	}
}

// TestR_REPO_054_ALongPauseForTheQuotaEndsTheJobAndTheNextContinues: a renewal more than 300 s ahead ends the job deferred until then, with
// what the request brought stored; the next job completes the pass.
func TestR_REPO_054_ALongPauseForTheQuotaEndsTheJobAndTheNextContinues(t *testing.T) {
	g := quotaRig(t, 3, func(call int) (quota.Quota, bool) {
		return quota.Quota{Limit: 100, Remaining: 5, Reset: time.Hour}, call == 1
	})
	start := g.clock.Now()
	res, err := g.run()
	if err != nil {
		t.Fatal(err)
	}
	mustEqual(t, "result", fmt.Sprint(res.get("deferred")), "rate_limited")
	mustEqual(t, "until", fmt.Sprint(res.get("until")), start.Add(time.Hour).Format(time.RFC3339))
	if got := g.clock.slept(); len(got) != 0 {
		t.Fatalf("the job slept through the pause: %v", got)
	}
	if st := g.store.state(rigRepoID); !st.InProgress() || !st.RateLimitedUntil.Equal(start.Add(time.Hour)) {
		t.Fatalf("the pass does not stay in progress until the renewal: %+v", st)
	}
	g.clock.advance(time.Hour + time.Second)
	g.complete(t)
	mustContain(t, "each tarball stored once", g.host.stored(), g.paths("a", "b", "c")...)
}

// TestR_REPO_054_ARefusedRequestIsPacedByItsRefusalAndAFailedOneByItsQuota: of a rate-limit answer the wait it names counts, not its
// quota; an answer that fails its item for another reason still says what is left.
func TestR_REPO_054_ARefusedRequestIsPacedByItsRefusalAndAFailedOneByItsQuota(t *testing.T) {
	g := quotaRig(t, 2, func(call int) (quota.Quota, bool) {
		return quota.Quota{Limit: 100, Remaining: 0, Reset: 50 * time.Second}, call <= 2
	})
	g.host.lister.planErr = func(name string, call int) error {
		switch {
		case name == "a" && call == 1:
			return &rateLimitErr{status: 429, after: 7 * time.Second, hinted: true}
		case name == "a" && call == 2:
			return fmt.Errorf("the document of %s is damaged", strings.ToUpper(name))
		}
		return nil
	}
	if _, err := g.run(); err != nil {
		t.Fatal(err)
	}
	if got := g.clock.slept(); len(got) < 2 || got[0] != 7*time.Second || got[1] != 50*time.Second {
		t.Fatalf("waits %v, want 7 s of the refusal, then 50 s of the quota", got)
	}
}

// TestR_REPO_054_AnswersInFlightStartOnePause: the answers of requests that were in flight when the pause began start no second one and
// halve the window once. Unit, the throttle alone.
func TestR_REPO_054_AnswersInFlightStartOnePause(t *testing.T) {
	c := newClock()
	th := newThrottle(c, fixedJitter(0.5), 8, nil)
	take := func(n int) (tks []ticket) {
		for range n {
			tk, err := th.acquire(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			tks = append(tks, tk)
		}
		return tks
	}
	for _, n := range []int{1, 2, 4} {
		for _, tk := range take(n) {
			th.success(tk)
		}
	}
	low := quota.Quota{Limit: 100, Remaining: 1, Reset: 30 * time.Second}
	started := 0
	for _, tk := range take(8) {
		if wait, ok := th.lowQuota(tk, low, true); ok {
			started++
			mustEqual(t, "the wait", wait, 30*time.Second)
		}
	}
	mustEqual(t, "pauses started", started, 1)
	mustEqual(t, "the window", th.Window(), 4)
	take(1)
	if got := c.slept(); !slices.Equal(got, []time.Duration{30 * time.Second}) {
		t.Errorf("waits %v, want one of 30 s", got)
	}
}
