package formathost

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/guided-traffic/quader/internal/virtual"
)

// TestR_REPO_048_ASetThatWasNotSettledIsHeld: an index set whose asking ended with neither "there" nor "missing", or whose answer was out
// when the check ended, is not asked for again for the time the answer named, 10 s to a minute: a question that needs it meanwhile is
// undetermined with the rest of that time. The hold lets nothing pass, belongs to the remote's configuration as it stands and is written
// for no caller that left (R-REPO-048, Q-REPO-8240). Milliseconds on a fake clock, no data.
func TestR_REPO_048_ASetThatWasNotSettledIsHeld(t *testing.T) {
	const served, not, open = virtual.Served, virtual.NotServed, virtual.Undetermined
	type probes = map[string]virtual.ProbeOutcome
	hangs := func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }
	// question asks for a publish into the directory a; retry is the wait an undetermined answer has to name.
	question := func(t *testing.T, n nameServers, x virtual.Exposure, name string, want virtual.ProbeOutcome, retry time.Duration) {
		t.Helper()
		pr, err := n.ServesName(t.Context(), virtual.Caller{Publish: "a"}, x, name, time.Time{})
		if err != nil || pr.Outcome != want || want == open && pr.RetryAfter != retry {
			t.Errorf("%s: %+v %v, want %v with Retry-After %s", name, pr, err, want, retry)
		}
	}
	requests := func(t *testing.T, u *dirUpstream, want int) {
		t.Helper()
		if got := u.paths(); len(got) != want {
			t.Errorf("asked %v, want %d requests", got, want)
		}
	}
	run := func(name string, f func(t *testing.T)) {
		t.Run(name, func(t *testing.T) { synctest.Test(t, f) })
	}

	run("a set in doubt is asked again once the wait is over", func(t *testing.T) {
		u := &dirUpstream{s: &dirNameServer{}, has: probes{"a/v2": open}}
		n, x := dirServers(t, u, nil), dirExposure(t, 1, 600)
		question(t, n, x, "mine", open, 10*time.Second)
		question(t, n, x, "another", open, 10*time.Second)
		time.Sleep(9500 * time.Millisecond)
		question(t, n, x, "another", open, time.Second)
		requests(t, u, 1)
		time.Sleep(500 * time.Millisecond)
		question(t, n, x, "another", open, 10*time.Second)
		requests(t, u, 2)
	})
	for _, named := range []time.Duration{time.Minute, 5 * time.Minute} {
		run(fmt.Sprintf("an answer that names %s holds a minute", named), func(t *testing.T) {
			u := &dirUpstream{s: &dirNameServer{}, has: probes{"a/v2": open}, retry: map[string]time.Duration{"a/v2": named}}
			n, x := dirServers(t, u, nil), dirExposure(t, 1, 600)
			question(t, n, x, "mine", open, named)
			time.Sleep(59 * time.Second)
			question(t, n, x, "another", open, time.Second)
			requests(t, u, 1)
			time.Sleep(time.Second)
			question(t, n, x, "another", open, named)
			requests(t, u, 2)
		})
	}
	for _, period := range []int{600, 0} {
		run(fmt.Sprintf("the hold is no absence, notFoundTtlSeconds %d", period), func(t *testing.T) {
			u := &dirUpstream{s: &dirNameServer{}, has: probes{"a/v2": open, "a/v3": not}}
			n, x := dirServers(t, u, nil), dirExposure(t, 1, period)
			question(t, n, x, "mine", open, 10*time.Second)
			u.has["a/v2"] = not
			question(t, n, x, "mine", open, 10*time.Second)
			requests(t, u, 1)
			time.Sleep(10 * time.Second)
			question(t, n, x, "mine", not, 0)
			requests(t, u, 3)
		})
	}
	run("another configuration of the remote is asked at once", func(t *testing.T) {
		u := &dirUpstream{s: &dirNameServer{}, has: probes{"a/v2": open}}
		n := dirServers(t, u, nil)
		question(t, n, dirExposure(t, 1, 600), "mine", open, 10*time.Second)
		question(t, n, dirExposure(t, 2, 600), "mine", open, 10*time.Second)
		requests(t, u, 2)
	})
	run("a set stored meanwhile is decided by its rows", func(t *testing.T) {
		for lists, want := range map[bool]virtual.ProbeOutcome{true: served, false: not} {
			u := &dirUpstream{s: &dirNameServer{lists: map[string]bool{"a": lists}}, has: probes{"a/v2": open}}
			n, x := dirServers(t, u, nil), dirExposure(t, 1, 600)
			question(t, n, x, "mine", open, 10*time.Second)
			u.s.store("a")
			question(t, n, x, "mine", want, 0)
			requests(t, u, 1)
		}
	})
	run("an answer still out when the check ends", func(t *testing.T) {
		u := &dirUpstream{s: &dirNameServer{}, probe: hangs}
		n, x := dirServers(t, u, nil), dirExposure(t, 1, 600)
		question(t, n, x, "mine", open, 10*time.Second)
		time.Sleep(9 * time.Second)
		question(t, n, x, "another", open, time.Second)
		requests(t, u, 1)
		time.Sleep(time.Second)
		question(t, n, x, "another", open, 10*time.Second)
		requests(t, u, 2)
	})
	run("a caller that leaves holds nothing", func(t *testing.T) {
		u := &dirUpstream{s: &dirNameServer{}, has: probes{"a/v2": not, "a/v3": not}, probe: hangs}
		n, x := dirServers(t, u, nil), dirExposure(t, 1, 600)
		ctx, leave := context.WithCancel(t.Context())
		time.AfterFunc(time.Second, leave)
		if _, err := n.ServesName(ctx, virtual.Caller{Publish: "a"}, x, "mine", time.Time{}); !errors.Is(err, context.Canceled) {
			t.Errorf("%v, want the end of the caller's request", err)
		}
		u.probe = nil
		question(t, n, x, "another", not, 0)
		requests(t, u, 3)
	})
	run("a question that waits for another's meets its hold", func(t *testing.T) {
		u := &dirUpstream{s: &dirNameServer{}, probe: hangs}
		n, x := dirServers(t, u, nil), dirExposure(t, 1, 600)
		start := time.Now()
		var wg sync.WaitGroup
		wg.Go(func() { question(t, n, x, "mine", open, 10*time.Second) })
		time.Sleep(2 * time.Second)
		question(t, n, x, "another", open, 10*time.Second)
		if took := time.Since(start); took != n.wait {
			t.Errorf("answered after %s, want the end of the first question's check, %s", took, n.wait)
		}
		wg.Wait()
		requests(t, u, 1)
	})
	run("a question that waits for one whose caller leaves asks itself", func(t *testing.T) {
		var asked atomic.Int32
		u := &dirUpstream{s: &dirNameServer{}, has: probes{"a/v2": not, "a/v3": not}, probe: func(ctx context.Context) error {
			if asked.Add(1) == 1 {
				return hangs(ctx)
			}
			return nil
		}}
		n, x := dirServers(t, u, nil), dirExposure(t, 1, 600)
		ctx, leave := context.WithCancel(t.Context())
		time.AfterFunc(3*time.Second, leave)
		var wg sync.WaitGroup
		wg.Go(func() { _, _ = n.ServesName(ctx, virtual.Caller{Publish: "a"}, x, "mine", time.Time{}) })
		time.Sleep(2 * time.Second)
		question(t, n, x, "another", not, 0)
		wg.Wait()
		requests(t, u, 3)
	})
	run("nine sets are asked four at a time, and those not reached are held", func(t *testing.T) {
		u := &dirUpstream{s: &dirNameServer{dirs: []string{"b", "c", "d", "e", "f", "g", "h", "i"}}, probe: hangs}
		n, x := dirServers(t, u, nil), dirExposure(t, 1, 600)
		question(t, n, x, "mine", open, 10*time.Second)
		requests(t, u, nameIndexSetsAtOnce)
		question(t, n, x, "another", open, 10*time.Second)
		requests(t, u, nameIndexSetsAtOnce)
	})
	run("a probe that panics leaves no note and nobody waiting", func(t *testing.T) {
		answer := make(chan struct{})
		u := &dirUpstream{s: &dirNameServer{}, has: probes{"a/v2": not, "a/v3": not}, probe: func(context.Context) error { <-answer; panic("a probe") }}
		n, x := dirServers(t, u, nil), dirExposure(t, 1, 600)
		var wg sync.WaitGroup
		for _, name := range []string{"mine", "another"} {
			wg.Go(func() {
				if pr, err := n.ServesName(t.Context(), virtual.Caller{Publish: "a"}, x, name, time.Time{}); err == nil || pr.Outcome != open {
					t.Errorf("%s: %+v %v, want undetermined with the error", name, pr, err)
				}
			})
		}
		synctest.Wait()
		close(answer)
		wg.Wait()
		requests(t, u, 1)
		u.probe = nil
		question(t, n, x, "mine", not, 0)
		requests(t, u, 3)
	})
	run("notFoundTtlSeconds 0 notes no absence, and a doubt is held", func(t *testing.T) {
		u := &dirUpstream{s: &dirNameServer{dirs: []string{"b"}}, has: probes{"a/v2": open, "b/v2": not, "b/v3": not}}
		n, x := dirServers(t, u, nil), dirExposure(t, 1, 0)
		question(t, n, x, "mine", open, 10*time.Second)
		question(t, n, x, "another", open, 10*time.Second)
		if a, b := len(u.asked("a")), len(u.asked("b")); a != 1 || b != 4 {
			t.Errorf("a was asked %d times and b %d, want 1 and 4", a, b)
		}
	})
	run("an index that is there and is not kept", func(t *testing.T) {
		u := &dirUpstream{s: &dirNameServer{}, has: probes{"a/v2": served}, fetch: errors.New("no key verifies it")}
		n, x := dirServers(t, u, nil), dirExposure(t, 1, 600)
		question(t, n, x, "mine", open, 10*time.Second)
		question(t, n, x, "another", open, 10*time.Second)
		requests(t, u, 1)
		if len(u.fetched) != 1 {
			t.Errorf("%d fetches, want one", len(u.fetched))
		}
	})
}
