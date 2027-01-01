package formathost

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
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
		pr, err := n.ServesName(t.Context(), virtual.Caller{Publish: "a"}, x, name, virtual.Asking{})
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
		if _, err := n.ServesName(ctx, virtual.Caller{Publish: "a"}, x, "mine", virtual.Asking{}); !errors.Is(err, context.Canceled) {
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
		wg.Go(func() { _, _ = n.ServesName(ctx, virtual.Caller{Publish: "a"}, x, "mine", virtual.Asking{}) })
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
				if pr, err := n.ServesName(t.Context(), virtual.Caller{Publish: "a"}, x, name, virtual.Asking{}); err == nil || pr.Outcome != open {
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
	sets               [][]string // the directories, "=" at the end of one of which an index is stored
	rows               []rowsAnswer
	setsErr            int // the read of the sets that fails, 0 for none
	setsRead, rowsRead int
}

type rowsAnswer struct{ served, known bool }

func (c *changingNames) NameIndexes(context.Context, formats.Host, formats.NameQuery) ([]formats.IndexSet, error) {
	c.setsRead++
	if c.setsRead == c.setsErr {
		return nil, errors.New("the rows do not read")
	}
	var out []formats.IndexSet
	for _, d := range c.sets[min(c.setsRead, len(c.sets))-1] {
		d, stored := strings.CutSuffix(d, "=")
		set := formats.IndexSet{Paths: []formats.Path{{Path: d + "/v2"}, {Path: d + "/v3"}}}
		if stored {
			set.Stored = d + "/v2"
		}
		out = append(out, set)
	}
	return out, nil
}

func (c *changingNames) ServesName(context.Context, formats.Host, formats.NameQuery) (formats.NameAnswer, error) {
	c.rowsRead++
	a := c.rows[min(c.rowsRead, len(c.rows))-1]
	return formats.NameAnswer{Served: a.served, Known: a.known}, nil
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
			format: &changingNames{sets: [][]string{{"b"}, {"a", "b"}}, rows: []rowsAnswer{unread}}, absent: []string{"b"}, want: open, sets: 4, rows: 3,
			asked: []string{"a/v2"},
		},
		"a set stored once the rows were read": {
			format: &changingNames{sets: [][]string{{"a"}, {"a="}}, rows: []rowsAnswer{unread, lists}}, absent: []string{"a"}, want: served, sets: 3, rows: 2,
		},
		"nothing changes": {
			format: &changingNames{sets: [][]string{{"a", "b"}, {"b", "a"}}, rows: []rowsAnswer{unread}}, absent: []string{"a", "b"}, want: not, sets: 2, rows: 1,
		},
		"a set stored while a format reads its rows first": {
			format: &changingNames{sets: [][]string{{"a"}, {"a="}}, rows: []rowsAnswer{listsNot, lists}}, want: served, sets: 2, rows: 2,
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
			u := &dirUpstream{s: &dirNameServer{stored: map[string]bool{"a": true}}}
			n, x := dirServers(t, u, nil), dirExposure(t, 1, 600)
			n.of, n.indexes = func(formats.ID) formats.NameServer { return c.format }, func(formats.ID) formats.NameIndexer { return c.format }
			for _, d := range c.absent {
				for _, f := range []string{"/v2", "/v3"} {
					n.upstream.absent.Set(keyOfFile(x.Remote, formats.Path{Path: d + f}), time.Now().Add(time.Minute))
				}
			}
			pr, err := n.ServesName(t.Context(), virtual.Caller{Publish: "a"}, x, "mine", virtual.Asking{})
			if (err != nil) != c.fails || pr.Outcome != c.want || c.want == open && pr.RetryAfter != nameServersRetry {
				t.Errorf("%+v %v, want %v, an error %v", pr, err, c.want, c.fails)
			}
			if c.format.setsRead != c.sets || c.format.rowsRead != c.rows || !slices.Equal(u.paths(), c.asked) {
				t.Errorf("%d reads of the sets, %d of the rows and the requests %v, want %d, %d and %v", c.format.setsRead, c.format.rowsRead, u.paths(), c.sets, c.rows, c.asked)
			}
		})
	}
}

// TestR_REPO_048_AnAbsenceIsKeptFileByFile: an upstream that lacks every index the check asks for and answers them one after another is
// settled over several checks, however few of the files the time of one allows: each file it said it lacks is asked for once
// (R-REPO-048, Q-REPO-8170). Milliseconds on a fake clock, no data.
func TestR_REPO_048_AnAbsenceIsKeptFileByFile(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		slot := make(chan struct{}, 1)
		u := &dirUpstream{s: &dirNameServer{dirs: []string{"b", "c", "d"}, files: []string{"v1", "v2", "v3"}}, has: map[string]virtual.ProbeOutcome{}}
		for _, d := range []string{"a", "b", "c", "d"} {
			for _, f := range u.s.files {
				u.has[d+"/"+f] = virtual.NotServed
			}
		}
		n, x := dirServers(t, u, nil), dirExposure(t, 1, 600)
		u.probe = func(ctx context.Context) error {
			select {
			case slot <- struct{}{}:
			case <-ctx.Done():
				return ctx.Err()
			}
			defer func() { <-slot }()
			select {
			case <-time.After(2 * n.wait / 13): // six in the time of a check
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		var last virtual.ProbeResult
		for range 4 {
			pr, err := n.ServesName(t.Context(), virtual.Caller{Publish: "a"}, x, "mine", virtual.Asking{})
			if err != nil {
				t.Fatal(err)
			}
			if last = pr; pr.Outcome != virtual.Undetermined {
				break
			}
			time.Sleep(nameServersRetry)
		}
		if last.Outcome != virtual.NotServed {
			t.Errorf("the last of four checks answered %+v after %d requests, want not served", last, len(u.paths()))
		}
	})
}

// TestR_REPO_048_ARefusedDirectoryIsMissingOnlyWithAProof: a 403 does not end the asking of a directory's indexes; a directory of which every
// index is missing or refused is one the upstream lacks where the remote reads the upstream after its last 403, by another directory's index
// or by one control probe for all such directories, and then refuses the index refused last again; else it is undetermined. The proof is
// noted with the directory, a 403 alone never, and a question that meets a directory without its proof goes on with that
// (R-REPO-048, Q-REPO-153590). Milliseconds on a fake clock, no data.
func TestR_REPO_048_ARefusedDirectoryIsMissingOnlyWithAProof(t *testing.T) {
	const served, not, open = virtual.Served, virtual.NotServed, virtual.Undetermined
	const s = time.Second
	hang := time.Hour
	forbids := func(paths ...string) map[string]bool {
		out := map[string]bool{}
		for _, p := range paths {
			out[p] = true
		}
		return out
	}
	for name, c := range map[string]struct {
		dirs    []string // beside a
		has     map[string]virtual.ProbeOutcome
		forbids map[string]bool
		took    map[string]time.Duration
		index   string
		want    virtual.ProbeOutcome
		why     virtual.Why
		probes  int
		control string // the control probe, "" for none
		again   int    // the directories asked once more after the proof
	}{
		"the set's next index is there": {has: map[string]virtual.ProbeOutcome{"a/v3": served}, forbids: forbids("a/v2"), want: not, probes: 2},
		"another directory is read after the last 403": {
			dirs: []string{"b"}, has: map[string]virtual.ProbeOutcome{"b/v2": served}, forbids: forbids("a/v2", "a/v3"),
			took: map[string]time.Duration{"b/v2": s}, index: "c/v2", want: not, probes: 4, again: 1,
		},
		"another directory was read before it": {
			dirs: []string{"b"}, has: map[string]virtual.ProbeOutcome{"b/v2": served}, forbids: forbids("a/v2", "a/v3"),
			took: map[string]time.Duration{"a/v3": s}, index: "c/v2", want: not, probes: 5, control: "b/v2", again: 1,
		},
		"a missing index beside a refused one": {
			has: map[string]virtual.ProbeOutcome{"a/v2": not, "c/v2": served}, forbids: forbids("a/v3"), index: "c/v2", want: not, probes: 4, control: "c/v2", again: 1,
		},
		"three refused directories and one control": {
			dirs: []string{"b", "d"}, has: map[string]virtual.ProbeOutcome{"c/v2": served},
			forbids: forbids("a/v2", "a/v3", "b/v2", "b/v3", "d/v2", "d/v3"), index: "c/v2", want: not, probes: 10, control: "c/v2", again: 3,
		},
		"no index is stored": {forbids: forbids("a/v2", "a/v3"), want: open, why: virtual.WhyFailed, probes: 2},
		"the control is refused": {
			forbids: forbids("a/v2", "a/v3", "c/v2"), index: "c/v2", want: open, why: virtual.WhyFailed, probes: 3, control: "c/v2",
		},
		"the control is missing": {
			has: map[string]virtual.ProbeOutcome{"c/v2": not}, forbids: forbids("a/v2", "a/v3"), index: "c/v2", want: open, why: virtual.WhyFailed, probes: 3, control: "c/v2",
		},
		"the control is late": {
			has: map[string]virtual.ProbeOutcome{"c/v2": open}, forbids: forbids("a/v2", "a/v3"), index: "c/v2", want: open, why: virtual.WhyLate, probes: 3, control: "c/v2",
		},
		"the control has no answer at the end": {
			has: map[string]virtual.ProbeOutcome{"c/v2": served}, forbids: forbids("a/v2", "a/v3"), took: map[string]time.Duration{"c/v2": hang},
			index: "c/v2", want: open, why: virtual.WhyLate, probes: 3, control: "c/v2",
		},
		"an answer that is no refusal of the path ends the set": {
			has: map[string]virtual.ProbeOutcome{"a/v3": open}, forbids: forbids("a/v2"), index: "c/v2", want: open, why: virtual.WhyLate, probes: 2,
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				u := &dirUpstream{s: &dirNameServer{dirs: c.dirs}, has: c.has, forbids: c.forbids, took: c.took, index: c.index}
				n, x := dirServers(t, u, nil), dirExposure(t, 1, 600)
				for i := range 2 { // the second question asks nothing: the note, or the hold, answers it
					pr, err := n.ServesName(t.Context(), virtual.Caller{Publish: "a"}, x, "mine", virtual.Asking{})
					if err != nil || pr.Outcome != c.want || pr.Why != c.why {
						t.Errorf("question %d: %+v %v, want %v for the reason %v", i+1, pr, err, c.want, c.why)
					}
				}
				asked := u.paths()
				if len(asked) != c.probes || c.control != "" && asked[len(asked)-1-c.again] != c.control {
					t.Errorf("asked %v, want %d requests, the control probe of %q before the last %d", asked, c.probes, c.control, c.again)
				}
				if c.control == "c/v2" && !slices.Equal(u.indexNames, []string{"v2", "v3"}) {
					t.Errorf("a stored index was looked for by %v", u.indexNames)
				}
				for _, p := range u.probed {
					if p.Package != "" || p.MayFill {
						t.Errorf("the probe %+v names a package or may fill", p)
					}
				}
			})
		})
	}

	// refused is a directory that is refused, by one control probe of c/v2 one the upstream lacks.
	refused := func() *dirUpstream {
		return &dirUpstream{s: &dirNameServer{}, has: map[string]virtual.ProbeOutcome{"c/v2": served}, forbids: forbids("a/v2", "a/v3"), index: "c/v2"}
	}
	ask := func(t *testing.T, n nameServers, x virtual.Exposure, want virtual.ProbeOutcome) {
		t.Helper()
		if pr, err := n.ServesName(t.Context(), virtual.Caller{Publish: "a"}, x, "mine", virtual.Asking{}); err != nil || pr.Outcome != want {
			t.Errorf("%+v %v, want %v", pr, err, want)
		}
	}
	requests := func(t *testing.T, u *dirUpstream, want int) {
		t.Helper()
		if got := u.paths(); len(got) != want {
			t.Errorf("asked %v, want %d requests", got, want)
		}
	}
	t.Run("the proof is noted as an absence is", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			u := refused()
			n := dirServers(t, u, nil)
			for i, c := range []struct {
				after   time.Duration
				version int64
				period  int
			}{{0, 1, 600}, {600 * s, 1, 600}, {0, 2, 600}, {0, 3, 0}, {0, 3, 0}} { // its period over, another configuration, no note kept
				time.Sleep(c.after)
				ask(t, n, dirExposure(t, c.version, c.period), not)
				requests(t, u, 4*(i+1))
			}
		})
	})
	t.Run("a directory refused for a moment is asked for anew", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			u := refused()
			u.has["a/v2"], u.has["a/v3"], u.once = served, served, forbids("a/v2", "a/v3")
			n, x := dirServers(t, u, nil), dirExposure(t, 1, 600)
			for i := range 2 { // the second question meets the hold
				if pr, err := n.ServesName(t.Context(), virtual.Caller{Publish: "a"}, x, "mine", virtual.Asking{}); err != nil || pr.Outcome != open || pr.Why != virtual.WhyLate {
					t.Errorf("question %d: %+v %v, want undetermined and late: the directory's index is there", i+1, pr, err)
				}
			}
			time.Sleep(nameServersRetry)
			ask(t, n, x, not) // the stored index does not list the name
			if got, want := u.paths(), []string{"a/v2", "a/v3", "c/v2", "a/v3", "a/v2"}; !slices.Equal(got, want) || len(u.fetched) != 1 {
				t.Errorf("asked %v and fetched %v, want %v and one fetch", got, u.fetched, want)
			}
		})
	})
	for name, c := range map[string]struct {
		answer func(ctx context.Context) error // of the request after the proof
		retry  time.Duration
		why    virtual.Why
		fails  bool
		next   int // the requests after the next question
	}{
		"another answer": {retry: 30 * s, why: virtual.WhyFailed, next: 4},
		"no answer":      {answer: func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }, retry: nameServersRetry, why: virtual.WhyLate, next: 4},
		"no upstream":    {answer: func(context.Context) error { return errs.ErrUpstreamElsewhere }, retry: nameServersRetry, fails: true, next: 8},
	} {
		t.Run("the file refused last is asked for once more: "+name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				u := refused()
				u.has["a/v3"], u.once = open, forbids("a/v3")
				u.why, u.retry = map[string]virtual.Why{"a/v3": virtual.WhyFailed}, map[string]time.Duration{"a/v3": 30 * s}
				u.probe = func(ctx context.Context) error {
					if c.answer != nil && len(u.paths()) == 4 {
						return c.answer(ctx)
					}
					return nil
				}
				n, x := dirServers(t, u, nil), dirExposure(t, 1, 600)
				pr, err := n.ServesName(t.Context(), virtual.Caller{Publish: "a"}, x, "mine", virtual.Asking{})
				if (err != nil) != c.fails || pr.Outcome != open || pr.Why != c.why || pr.RetryAfter != c.retry {
					t.Errorf("%+v %v, want undetermined for the reason %v and %v, an error %v", pr, err, c.why, c.retry, c.fails)
				}
				if c.fails {
					u.once = nil
					ask(t, n, x, not) // nothing was held
				} else {
					ask(t, n, x, open)
				}
				requests(t, u, c.next)
			})
		})
	}
	t.Run("a directory read between two refusals proves nothing once the control is refused", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			u := refused()
			u.s.dirs, u.has["b/v2"], u.forbids = []string{"b", "d"}, served, forbids("a/v2", "a/v3", "d/v2", "d/v3")
			u.took = map[string]time.Duration{"b/v2": s, "d/v3": 2 * s}
			u.probe = func(context.Context) error {
				if len(u.paths()) == 6 { // the control: the upstream refuses the remote now, so its 403 for a file says nothing
					u.forbids["b/v2"] = true
				}
				return nil
			}
			n, x := dirServers(t, u, nil), dirExposure(t, 1, 600)
			ask(t, n, x, open)
			requests(t, u, 6) // a's index is not asked for once more
			time.Sleep(nameServersRetry)
			u.probe = nil
			ask(t, n, x, not)
			requests(t, u, 13) // a and d with their four indexes, the control, both once more: nothing of a was noted
		})
	})
	t.Run("a question beside the proof asks for no index of the directory again", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			u := refused()
			u.took = map[string]time.Duration{"c/v2": 2 * s}
			n, x := dirServers(t, u, nil), dirExposure(t, 1, 600)
			var wg sync.WaitGroup
			wg.Go(func() { ask(t, n, x, not) })
			time.Sleep(s)
			ask(t, n, x, not)
			wg.Wait()
			if got := u.paths(); !slices.Equal(got[:3], []string{"a/v2", "a/v3", "c/v2"}) || slices.Contains(got[3:], "a/v2") {
				t.Errorf("asked %v, want each index of the directory once before the proof", got)
			}
		})
	})
	t.Run("a 403 is not noted without the proof", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			u := refused()
			u.index, u.has["a/v2"], u.forbids = "", not, forbids("a/v3")
			n, x := dirServers(t, u, nil), dirExposure(t, 1, 600)
			ask(t, n, x, open)
			time.Sleep(nameServersRetry)
			ask(t, n, x, open)
			if got, want := u.paths(), []string{"a/v2", "a/v3", "a/v3"}; !slices.Equal(got, want) {
				t.Errorf("asked %v, want %v: the 404 is noted and the 403 is not", got, want)
			}
		})
	})
	t.Run("a stored state that does not read is no answer of the upstream", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			u := refused()
			n, x := dirServers(t, u, nil), dirExposure(t, 1, 600)
			n.upstream.remotes = unreadStore{u}
			if pr, err := n.ServesName(t.Context(), virtual.Caller{Publish: "a"}, x, "mine", virtual.Asking{}); err == nil || pr.Outcome != open || pr.Why != virtual.WhyUnknown {
				t.Errorf("%+v %v, want undetermined with the error and no reason", pr, err)
			}
			n.upstream.remotes = u
			ask(t, n, x, not) // nothing was held
		})
	})
	t.Run("a caller that leaves during the control leaves the proof to the next question", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			u := refused()
			u.took = map[string]time.Duration{"c/v2": 3 * s}
			n, x := dirServers(t, u, nil), dirExposure(t, 1, 600)
			ctx, leave := context.WithCancel(t.Context())
			time.AfterFunc(s, leave)
			if _, err := n.ServesName(ctx, virtual.Caller{Publish: "a"}, x, "mine", virtual.Asking{}); !errors.Is(err, context.Canceled) {
				t.Errorf("%v, want the end of the caller's request", err)
			}
			ask(t, n, x, not)
			if got, want := u.paths(), []string{"a/v2", "a/v3", "c/v2", "c/v2", "a/v3"}; !slices.Equal(got, want) {
				t.Errorf("asked %v, want %v", got, want)
			}
		})
	})
}

// unreadStore is an upstream whose remote's stored state does not read.
type unreadStore struct{ *dirUpstream }

func (unreadStore) StoredIndex(context.Context, int64, []string) (string, bool, error) {
	return "", false, errors.New("the rows do not read")
}

// TestR_AUTHZ_008_AnIndexTheCheckHasStoredNamesWhoAsked: the fetch of an index a remote stores none of and the renewal of one that is due
// carry the caller of the check, a publish's and a configuration change's alike, whom the event of the fill names. Milliseconds, no data.
func TestR_AUTHZ_008_AnIndexTheCheckHasStoredNamesWhoAsked(t *testing.T) {
	by := authz.AskedBy{Principal: audit.Actor{Kind: "user", ID: "u-1", Name: "alice"}, TraceID: "trace-1"}
	publish := func(t *testing.T, n nameServers, x virtual.Exposure) {
		if _, err := n.ServesName(t.Context(), virtual.Caller{Publish: "a/mine-1.0-r0.apk", AskedBy: by}, x, "mine", virtual.Asking{}); err != nil {
			t.Error(err)
		}
	}
	change := func(t *testing.T, n nameServers, x virtual.Exposure) {
		n.Held(t.Context(), virtual.Caller{AskedBy: by}, x, []virtual.HeldName{{Name: "mine", Path: "a/mine-1.0-r0.apk"}}).Ask(t.Context(), 1, time.Now().Add(10*time.Second))
	}
	for act, ask := range map[string]func(*testing.T, nameServers, virtual.Exposure){"a publish": publish, "a configuration change": change} {
		for name, u := range map[string]*dirUpstream{
			"a first fetch": {s: &dirNameServer{}, has: map[string]virtual.ProbeOutcome{"a/v2": virtual.Served}},
			"a renewal": {
				s:      &dirNameServer{stored: map[string]bool{"a": true}},
				states: map[string]virtual.IndexState{"a/v2": {Stored: true, Age: time.Hour}},
			},
		} {
			t.Run("R-AUTHZ-008 "+act+", "+name, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					n := dirServers(t, u, nil)
					n.of = func(formats.ID) formats.NameServer { return folderNames{u.s} }
					n.indexes = func(formats.ID) formats.NameIndexer { return folderNames{u.s} }
					ask(t, n, dirExposure(t, 1, 600))
					if len(u.fetched)+len(u.renewed) != 1 || u.askedBy != by {
						t.Errorf("fetched %d, renewed %v, asked by %+v; want one for %+v", len(u.fetched), u.renewed, u.askedBy, by)
					}
				})
			})
		}
	}
}
