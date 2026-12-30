package formathost

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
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

// changingNames is a format whose stored indexes change while the check reads them: sets and rows are the answers to its reads in turn,
// the last one for every further read.
type changingNames struct {
	sets               [][]string // the directories of which no index is stored
	rows               []rowsAnswer
	setsErr            int // the read of the sets that fails, 0 for none
	setsRead, rowsRead int
}

type rowsAnswer struct{ served, known bool }

func (c *changingNames) NameIndexes(context.Context, formats.Host, formats.NameQuery) ([][]formats.Path, error) {
	c.setsRead++
	if c.setsRead == c.setsErr {
		return nil, errors.New("the rows do not read")
	}
	var out [][]formats.Path
	for _, d := range c.sets[min(c.setsRead, len(c.sets))-1] {
		out = append(out, []formats.Path{{Path: d + "/v2"}, {Path: d + "/v3"}})
	}
	return out, nil
}

func (c *changingNames) ServesName(context.Context, formats.Host, formats.NameQuery) (served, known bool, err error) {
	c.rowsRead++
	a := c.rows[min(c.rowsRead, len(c.rows))-1]
	return a.served, a.known, nil
}

// TestR_REPO_048_NotServedNeedsAReadingThatStayedTheSame: the check answers "not served" only where the index sets a format names were the
// same before and after its rows were read; a difference is read again once and is undetermined after that. A set that the second
// reading alone names is asked for, once (R-REPO-048, ADR-945). Microseconds, no data.
func TestR_REPO_048_NotServedNeedsAReadingThatStayedTheSame(t *testing.T) {
	const served, not, open = virtual.Served, virtual.NotServed, virtual.Undetermined
	unread, lists, listsNot := rowsAnswer{}, rowsAnswer{served: true, known: true}, rowsAnswer{known: true}
	for name, c := range map[string]struct {
		format     *changingNames
		absent     []string // the directories noted as ones the upstream lacks
		want       virtual.ProbeOutcome
		fails      bool
		sets, rows int
		asked      []string // the requests, none but for a set that the second reading alone names
	}{
		"a set that is gone when the rows are read": {
			format: &changingNames{sets: [][]string{{"b"}, {"a", "b"}}, rows: []rowsAnswer{unread}}, absent: []string{"b"}, want: open, sets: 3, rows: 2,
			asked: []string{"a/v2"},
		},
		"a set stored once the rows were read": {
			format: &changingNames{sets: [][]string{{"a"}, {}}, rows: []rowsAnswer{unread, lists}}, absent: []string{"a"}, want: served, sets: 3, rows: 2,
		},
		"nothing changes": {
			format: &changingNames{sets: [][]string{{"a", "b"}, {"b", "a"}}, rows: []rowsAnswer{unread}}, absent: []string{"a", "b"}, want: not, sets: 2, rows: 1,
		},
		"a set stored while a format reads its rows first": {
			format: &changingNames{sets: [][]string{{"a"}, {}}, rows: []rowsAnswer{listsNot, lists}}, want: served, sets: 2, rows: 2,
		},
		"a format that answers though it names a set": {
			format: &changingNames{sets: [][]string{{"a"}}, rows: []rowsAnswer{listsNot}}, want: open, sets: 2, rows: 2,
		},
		"the sets do not read": {
			format: &changingNames{sets: [][]string{{"a"}}, rows: []rowsAnswer{unread}, setsErr: 1}, want: open, fails: true, sets: 1, rows: 0,
		},
		"the sets do not read after the rows": {
			format: &changingNames{sets: [][]string{{"a"}}, rows: []rowsAnswer{unread}, setsErr: 2}, absent: []string{"a"}, want: open, fails: true, sets: 2, rows: 1,
		},
		"every read of the sets differs": {
			format: &changingNames{sets: [][]string{{"a"}, {"b"}, {"c"}, {"d"}}, rows: []rowsAnswer{unread}}, absent: []string{"a", "b", "c", "d"}, want: open, sets: 4, rows: 2,
		},
	} {
		t.Run(name, func(t *testing.T) {
			u := &dirUpstream{s: &dirNameServer{}}
			n, x := dirServers(t, u, nil), dirExposure(t, 1, 600)
			n.of, n.indexes = func(formats.ID) formats.NameServer { return c.format }, func(formats.ID) formats.NameIndexer { return c.format }
			for _, d := range c.absent {
				n.upstream.absent.Set(keyOfSet(x.Remote, []formats.Path{{Path: d + "/v2"}}), time.Now().Add(time.Minute))
			}
			pr, err := n.ServesName(t.Context(), virtual.Caller{Publish: "a"}, x, "mine", time.Time{})
			if (err != nil) != c.fails || pr.Outcome != c.want || c.want == open && pr.RetryAfter != nameServersRetry {
				t.Errorf("%+v %v, want %v, an error %v", pr, err, c.want, c.fails)
			}
			if c.format.setsRead != c.sets || c.format.rowsRead != c.rows || !slices.Equal(u.paths(), c.asked) {
				t.Errorf("%d reads of the sets, %d of the rows and the requests %v, want %d, %d and %v", c.format.setsRead, c.format.rowsRead, u.paths(), c.sets, c.rows, c.asked)
			}
		})
	}
}
