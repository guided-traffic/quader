package formathost

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/virtual"
)

// The states of a stored index: past its period, and covered by an invalidation.
var (
	past   = virtual.IndexState{Stored: true, Age: 2 * time.Hour}
	voided = virtual.IndexState{Stored: true, Voided: true, Age: time.Hour}
	fresh  = virtual.IndexState{Stored: true, Current: true, Age: time.Hour}
)

// TestR_REPO_048_ADueIndexIsRenewedBeforeANameCountsAsNotServed: a stored index past its period, or one an invalidation covers, is renewed
// with one request before the check answers "not served"; one that lists the name answers without a request. Where the renewal fails, the
// index past its period decides, and the covered one leaves the name undetermined with the wait and the reason; neither is asked for again
// while the failure is held. An offline remote and a name the member does not deliver ask nothing, and a period of zero is one request that
// decides (R-REPO-048). Milliseconds on a fake clock, no data.
func TestR_REPO_048_ADueIndexIsRenewedBeforeANameCountsAsNotServed(t *testing.T) {
	const served, not, open = virtual.Served, virtual.NotServed, virtual.Undetermined
	refuses := func(context.Context, string) (*virtual.RemoteDoc, error) {
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream refused.", errs.WithRetryAfter(40*time.Second))
	}
	keeps := func(context.Context, string) (*virtual.RemoteDoc, error) {
		return &virtual.RemoteDoc{Stale: true, RetryAfter: 40 * time.Second, Why: virtual.WhyFailed}, nil
	}
	hangs := func(ctx context.Context, _ string) (*virtual.RemoteDoc, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	for name, c := range map[string]struct {
		state           virtual.IndexState
		lists, gains    bool // the stored index lists the name, the upstream's does
		renew           func(context.Context, string) (*virtual.RemoteDoc, error)
		offline, period bool
		undelivered     bool
		want            virtual.ProbeOutcome
		retry           time.Duration
		why             virtual.Why
		took            time.Duration
		renewed, again  int // the renewals after the first question, and after a second one
	}{
		"past its period, the upstream's lists the name":     {state: past, gains: true, want: served, renewed: 1, again: 1},
		"covered by a change, the upstream's lists the name": {state: voided, gains: true, want: served, renewed: 1, again: 1},
		"past its period, the stored one lists the name":     {state: past, lists: true, want: served},
		"covered by a change, the stored one lists the name": {state: voided, lists: true, want: served},
		"past its period, the upstream's is the same":        {state: past, want: not, renewed: 1, again: 1},
		"within its period":                                 {state: fresh, gains: true, want: not},
		"past its period, the upstream refuses":             {state: past, gains: true, renew: refuses, want: not, renewed: 1, again: 1},
		"past its period, the remote keeps what it has":     {state: past, gains: true, renew: keeps, want: not, renewed: 1, again: 1},
		"covered by a change, the upstream refuses":         {state: voided, renew: refuses, want: open, retry: 40 * time.Second, why: virtual.WhyFailed, renewed: 1, again: 1},
		"covered by a change, the remote keeps what it has": {state: voided, renew: keeps, want: open, retry: 40 * time.Second, why: virtual.WhyFailed, renewed: 1, again: 1},
		"past its period, no answer in time":                {state: past, gains: true, renew: hangs, want: not, took: 5 * time.Second, renewed: 1, again: 1},
		"covered by a change, no answer in time":            {state: voided, renew: hangs, want: open, retry: nameServersRetry, why: virtual.WhyLate, took: 5 * time.Second, renewed: 1, again: 1},
		"past its period, offline":                          {state: past, gains: true, offline: true, want: not},
		"covered by a change, offline":                      {state: voided, gains: true, offline: true, want: not},
		"past a period of zero":                             {state: past, period: true, want: not, renewed: 1, again: 2},
		"a name the member does not deliver":                {state: past, gains: true, undelivered: true, want: not},
	} {
		// Of a format whose indexes stand beside its packages, and of one whose names lie in rows.
		for _, beside := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, beside the packages %v", name, beside), func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					s := &dirNameServer{stored: map[string]bool{"d": true}, lists: map[string]bool{"d": c.lists}}
					u := &dirUpstream{s: s, states: map[string]virtual.IndexState{"d/v2": c.state}, noPeriod: c.period}
					u.refused = map[string]bool{"mine": c.undelivered}
					u.renew = func(ctx context.Context, p string) (*virtual.RemoteDoc, error) {
						if c.renew != nil {
							return c.renew(ctx, p)
						}
						s.list("d", c.gains)
						return &virtual.RemoteDoc{}, nil
					}
					n := dirServers(t, u, func() bool { return c.offline })
					if !beside {
						n.indexes = nil
					}
					ask := func(most time.Duration) {
						t.Helper()
						start := time.Now()
						pr, err := n.ServesName(t.Context(), virtual.Caller{Publish: "d"}, dirExposure(t, 1, 600), "mine", virtual.Asking{})
						if err != nil || pr.Outcome != c.want || pr.Why != c.why {
							t.Errorf("%+v %v, want %v because of %v", pr, err, c.want, c.why)
						}
						if c.want == open && (pr.RetryAfter <= 0 || pr.RetryAfter > c.retry) {
							t.Errorf("Retry-After %s, want at most %s", pr.RetryAfter, c.retry)
						}
						if took := time.Since(start); took > most {
							t.Errorf("answered after %s, want within %s", took, most)
						}
					}
					ask(c.took)
					if len(u.renewed) != c.renewed || len(u.probed) != 0 {
						t.Errorf("renewed %v and probed %v, want %d renewals and no probe", u.renewed, u.paths(), c.renewed)
					}
					ask(0)
					if len(u.renewed) != c.again {
						t.Errorf("after a second question renewed %v, want %d", u.renewed, c.again)
					}
				})
			})
		}
	}
}

// TestR_REPO_048_WhatEndsAFailedRenewal: a failed renewal is held for a minute at most and for the remote as it is configured, so the next
// question after that, or after a stored change of the remote, asks again; several due indexes are renewed four at a time; an index the
// upstream no longer has decides as the remote serves it; and a replica that contacts no upstream sends a publish on (R-REPO-048).
// Milliseconds on a fake clock, no data.
func TestR_REPO_048_WhatEndsAFailedRenewal(t *testing.T) {
	const not, open = virtual.NotServed, virtual.Undetermined
	ask := func(t *testing.T, n nameServers, version int64, want virtual.ProbeOutcome) {
		t.Helper()
		if pr, err := n.ServesName(t.Context(), virtual.Caller{Publish: "d"}, dirExposure(t, version, 600), "mine", virtual.Asking{}); err != nil || pr.Outcome != want {
			t.Errorf("%+v %v, want %v", pr, err, want)
		}
	}
	run := func(name string, f func(t *testing.T)) {
		t.Run(name, func(t *testing.T) { synctest.Test(t, f) })
	}
	run("the hold ends", func(t *testing.T) {
		u := &dirUpstream{s: &dirNameServer{stored: map[string]bool{"d": true}}, states: map[string]virtual.IndexState{"d/v2": voided}}
		u.renew = func(context.Context, string) (*virtual.RemoteDoc, error) {
			return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream refused.", errs.WithRetryAfter(time.Hour))
		}
		n := dirServers(t, u, nil)
		for i, c := range []struct {
			after   time.Duration
			version int64
			renewed int
		}{{0, 1, 1}, {59 * time.Second, 1, 1}, {time.Second, 1, 2}, {0, 2, 3}} {
			time.Sleep(c.after)
			ask(t, n, c.version, open)
			if len(u.renewed) != c.renewed {
				t.Errorf("question %d: %d renewals, want %d", i+1, len(u.renewed), c.renewed)
			}
		}
	})
	run("eight indexes at once", func(t *testing.T) {
		s := &dirNameServer{stored: map[string]bool{"d": true}}
		u := &dirUpstream{s: s, states: map[string]virtual.IndexState{"d/v2": past}}
		for i := range 7 {
			d := fmt.Sprintf("e%d", i)
			s.dirs, s.stored[d], u.states[d+"/v2"] = append(s.dirs, d), true, past
		}
		var now, most atomic.Int32
		u.renew = func(context.Context, string) (*virtual.RemoteDoc, error) {
			most.Store(max(most.Load(), now.Add(1)))
			time.Sleep(time.Second)
			now.Add(-1)
			return &virtual.RemoteDoc{}, nil
		}
		start := time.Now()
		ask(t, dirServers(t, u, nil), 1, not)
		if took := time.Since(start); most.Load() != nameIndexSetsAtOnce || len(u.renewed) != 8 || took != 2*time.Second {
			t.Errorf("%d renewals in %s, %d at a time, want 8 in 2s, %d at a time", len(u.renewed), took, most.Load(), nameIndexSetsAtOnce)
		}
	})
	run("an index the upstream no longer has", func(t *testing.T) {
		u := &dirUpstream{s: &dirNameServer{stored: map[string]bool{"d": true}}, states: map[string]virtual.IndexState{"d/v2": voided}}
		u.renew = func(context.Context, string) (*virtual.RemoteDoc, error) { return &virtual.RemoteDoc{Gone: true}, nil }
		ask(t, dirServers(t, u, nil), 1, not)
	})
	run("a replica that contacts no upstream", func(t *testing.T) {
		u := &dirUpstream{s: &dirNameServer{stored: map[string]bool{"d": true}}, states: map[string]virtual.IndexState{"d/v2": past}}
		u.renew = func(context.Context, string) (*virtual.RemoteDoc, error) { return nil, errs.UpstreamElsewhere() }
		for _, beside := range []bool{true, false} {
			n := dirServers(t, u, nil)
			if !beside {
				n.indexes = nil
			}
			if _, err := n.ServesName(t.Context(), virtual.Caller{Publish: "d"}, dirExposure(t, 1, 600), "mine", virtual.Asking{}); !errs.IsUpstreamElsewhere(err) {
				t.Errorf("beside the packages %v: %v, want the error that sends the write to a replica that can ask", beside, err)
			}
		}
	})
}

// TestR_REPO_048_AConfigurationChangeRenewsWhatItsHeldNamesRestOn: a due index counts among the sets of a pair of held names and is renewed
// once for all of them; where the change may not ask for it, or the renewal fails, one past its period decides as it is and one an
// invalidation covers leaves its names open (R-REPO-048, Q-REPO-8360). Milliseconds on a fake clock, no data.
func TestR_REPO_048_AConfigurationChangeRenewsWhatItsHeldNamesRestOn(t *testing.T) {
	const served, not, open = virtual.Served, virtual.NotServed, virtual.Undetermined
	for name, c := range map[string]struct {
		state         virtual.IndexState
		fails         bool
		most, renewed int
		want          virtual.HeldAnswer // of the name the upstream's index lists
	}{
		"past its period":                      {past, false, 50, 1, virtual.HeldAnswer{Outcome: served}},
		"covered by a change":                  {voided, false, 50, 1, virtual.HeldAnswer{Outcome: served}},
		"past its period, not to be asked":     {past, false, 0, 0, virtual.HeldAnswer{Outcome: not}},
		"covered by a change, not to be asked": {voided, false, 0, 0, virtual.HeldAnswer{Outcome: open}},
		"past its period, refused":             {past, true, 50, 1, virtual.HeldAnswer{Outcome: not}},
		"covered by a change, refused":         {voided, true, 50, 1, virtual.HeldAnswer{Outcome: open, Why: virtual.WhyFailed}},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := &dirNameServer{stored: map[string]bool{"a": true}, lists: map[string]bool{"a/listed": true}}
				u := &dirUpstream{s: s, states: map[string]virtual.IndexState{"a/v2": c.state}}
				u.renew = func(context.Context, string) (*virtual.RemoteDoc, error) {
					if c.fails {
						return &virtual.RemoteDoc{Stale: true, Why: virtual.WhyFailed}, nil
					}
					s.list("a/gained", true)
					return &virtual.RemoteDoc{}, nil
				}
				n := dirServers(t, u, nil)
				n.of = func(formats.ID) formats.NameServer { return folderNames{s} }
				n.indexes = func(formats.ID) formats.NameIndexer { return folderNames{s} }
				q := n.Held(t.Context(), virtual.Caller{}, dirExposure(t, 1, 600), []virtual.HeldName{
					{Name: "listed", Path: "a/listed-1.0-r0.apk"}, {Name: "gained", Path: "a/gained-1.0-r0.apk"},
				})
				if q.Sets() != 1 {
					t.Errorf("%d sets wanted, want the one due index", q.Sets())
				}
				got := q.Ask(t.Context(), c.most, time.Now().Add(10*time.Second))
				if !slices.Equal(got, []virtual.HeldAnswer{{Outcome: served}, c.want}) || len(u.renewed) != c.renewed {
					t.Errorf("%+v after %d renewals, want the listed name served and %+v after %d", got, len(u.renewed), c.want, c.renewed)
				}
			})
		})
	}
}

// listNames is a format whose names lie in lists a stored document names, the document at doc; renews are the renewals it was asked to queue.
// between runs when one is.
type listNames struct {
	answer  formats.NameAnswer
	renews  [][]formats.Path
	between func()
}

func (l *listNames) ServesName(context.Context, formats.Host, formats.NameQuery) (formats.NameAnswer, error) {
	return l.answer, nil
}

func (l *listNames) RenewNames(_ context.Context, _ formats.Host, _ formats.NameQuery, docs []formats.Path) error {
	l.renews = append(l.renews, docs)
	if l.between != nil {
		l.between()
	}
	return nil
}

// listUpstream is the remote of listNames: how its document stands, and when an invalidation covered everything it had read. It answers no
// request.
type listUpstream struct {
	virtual.Remotes
	state       func() virtual.IndexState
	invalidated time.Time
}

func (u listUpstream) IndexStates(_ context.Context, _ repository.Repository, paths []string) (map[string]virtual.IndexState, error) {
	out := map[string]virtual.IndexState{}
	for _, p := range paths {
		out[p] = u.state()
	}
	return out, nil
}

func (u listUpstream) IndexValid(_ int64, _ string, at time.Time) bool {
	return at.After(u.invalidated)
}

// TestR_REPO_048_ListsOfARenewedDocument: of a format that queues its renewals (formats.NameRenewer), a publish queues one at most once a
// minute and goes by the rows there are, a configuration change queues it once and waits: for the document's confirmation after the change
// began and the parse of its lists, else until its time for that ends, when the rows it has decide. A document an invalidation covers decides
// nothing. While lists are not parsed the names parsed before decide, at a publish at once and at a change when its time ends, where each
// list was read after the last invalidation (R-REPO-048). Milliseconds on a fake clock, no data.
func TestR_REPO_048_ListsOfARenewedDocument(t *testing.T) {
	const served, not, open = virtual.Served, virtual.NotServed, virtual.Undetermined
	const publishWait, changeWait = 5 * time.Second, 10 * time.Second
	readBy := changeWait - changeWait/heldReadShare
	doc := []formats.Path{{Path: "dists/stable/InRelease"}}
	known := formats.NameAnswer{Known: true, Rests: doc}
	former := func(age time.Duration) formats.NameAnswer {
		return formats.NameAnswer{Rests: doc, Former: []formats.FormerList{{Path: formats.Path{Path: "main/Packages"}, ParsedAt: time.Now().Add(-age)}}}
	}
	for name, c := range map[string]struct {
		state   virtual.IndexState
		answer  func() formats.NameAnswer
		change  bool // a configuration change asks, not a publish
		settles bool // the queued renewal confirms the document after a second
		stored  bool // the change an hour ago is told by the stored document alone, its invalidation is gone
		want    virtual.ProbeOutcome
		took    time.Duration
		renews  int
	}{
		"a publish, current":                                                     {state: fresh, want: not},
		"a publish, past its period":                                             {state: past, want: not, renews: 1},
		"a publish, covered by a change":                                         {state: voided, want: open, took: publishWait, renews: 1},
		"a publish, covered and renewed in time":                                 {state: voided, settles: true, want: not, took: publishWait, renews: 1},
		"a change, current":                                                      {state: fresh, change: true, want: not},
		"a change, renewed in time":                                              {state: past, change: true, settles: true, want: not, took: 3 * time.Second, renews: 1},
		"a change, past its period to the end":                                   {state: past, change: true, want: not, took: readBy, renews: 1},
		"a change, covered to the end":                                           {state: voided, change: true, want: open, took: changeWait, renews: 1},
		"a publish, lists parsed before":                                         {state: fresh, answer: func() formats.NameAnswer { return former(time.Minute) }, want: not},
		"a change, lists parsed before":                                          {state: fresh, answer: func() formats.NameAnswer { return former(time.Minute) }, change: true, want: not, took: readBy},
		"a publish, lists parsed before a change":                                {state: fresh, answer: func() formats.NameAnswer { return former(2 * time.Hour) }, want: open, took: publishWait},
		"a change, lists parsed before a change":                                 {state: fresh, answer: func() formats.NameAnswer { return former(2 * time.Hour) }, change: true, want: open, took: changeWait},
		"a publish, lists parsed before a change that only the document records": {state: fresh, stored: true, answer: func() formats.NameAnswer { return former(2 * time.Hour) }, want: open, took: publishWait},
		"a publish, lists parsed after a change that only the document records":  {state: fresh, stored: true, answer: func() formats.NameAnswer { return former(time.Minute) }, want: not},
		"a publish, lists never parsed":                                          {state: fresh, answer: func() formats.NameAnswer { return formats.NameAnswer{Rests: doc} }, want: open, took: publishWait},
		"a publish, a name of the lists parsed before":                           {state: voided, answer: func() formats.NameAnswer { return formats.NameAnswer{Served: true, Known: true} }, want: served},
		"a publish, lists parsed before, document void":                          {state: voided, answer: func() formats.NameAnswer { return former(time.Minute) }, want: open, took: publishWait, renews: 1},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l, settled := &listNames{answer: known}, time.Now().Add(time.Hour)
				if c.answer != nil {
					l.answer = c.answer()
				}
				if c.settles {
					l.between = func() { settled = time.Now().Add(time.Second) }
				}
				start := time.Now()
				up := listUpstream{invalidated: start.Add(-time.Hour)}
				up.state = func() virtual.IndexState {
					st := c.state
					if !time.Now().Before(settled) {
						st = virtual.IndexState{Stored: true, Current: true}
					}
					if c.stored {
						st.VoidedAt = start.Add(-time.Hour)
					}
					return st
				}
				if c.stored {
					up.invalidated = time.Time{}
				}
				n := listServers(t, l, up)
				as := virtual.Asking{}
				if c.change {
					as = virtual.Asking{Mode: virtual.AskUntil, Since: start, End: start.Add(changeWait)}
				}
				x := dirExposure(t, 1, 600)
				pr, err := n.ServesName(t.Context(), virtual.Caller{}, x, "mine", as)
				if err != nil || pr.Outcome != c.want || len(l.renews) != c.renews {
					t.Errorf("%+v %v after %d renewals queued, want %v after %d", pr, err, len(l.renews), c.want, c.renews)
				}
				if took := time.Since(start); took > c.took || !c.settles && took != c.took {
					t.Errorf("answered after %s, want %s", took, c.took)
				}
				if c.renews == 0 || c.change || c.state.Voided {
					return
				}
				// The next publish within the minute queues nothing, the one after it does.
				for i, wait := range []time.Duration{59 * time.Second, time.Second} {
					time.Sleep(wait)
					if _, err := n.ServesName(t.Context(), virtual.Caller{}, x, "mine", as); err != nil || len(l.renews) != 1+i {
						t.Errorf("%d renewals queued after %s more, %v; want %d", len(l.renews), wait, err, 1+i)
					}
				}
			})
		})
	}
}

// TestR_REPO_048_ALookAsksForNothing: the reading a configuration change begins with sends no request and queues nothing, and leaves a name
// whose answer rests on a due index open; the one of a pair the bound of the probes left out takes an index past its period as it is, and
// none an invalidation covers (R-REPO-048). Microseconds, no data.
func TestR_REPO_048_ALookAsksForNothing(t *testing.T) {
	const not, open = virtual.NotServed, virtual.Undetermined
	for _, c := range []struct {
		state virtual.IndexState
		mode  virtual.AskMode
		want  virtual.ProbeOutcome
	}{
		{fresh, virtual.AskLook, not},
		{past, virtual.AskLook, open},
		{voided, virtual.AskLook, open},
		{fresh, virtual.AskStored, not},
		{past, virtual.AskStored, not},
		{voided, virtual.AskStored, open},
	} {
		l := &listNames{answer: formats.NameAnswer{Known: true, Rests: []formats.Path{{Path: "repodata/repomd.xml"}}}}
		n := listServers(t, l, listUpstream{state: func() virtual.IndexState { return c.state }})
		pr, err := n.ServesName(t.Context(), virtual.Caller{}, dirExposure(t, 1, 600), "mine", virtual.Asking{Mode: c.mode})
		if err != nil || pr.Outcome != c.want || len(l.renews) != 0 {
			t.Errorf("%+v, mode %d: %+v %v after %d renewals, want %v and none", c.state, c.mode, pr, err, len(l.renews), c.want)
		}
	}
}

// listServers are the name servers of the format l over the remote u, which wait 5 s, with a note of their own.
func listServers(t *testing.T, l *listNames, u listUpstream) nameServers {
	t.Helper()
	reg, err := cache.NewRegistry(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	n := NewNameServers(nil, u, nil, reg, slog.New(slog.DiscardHandler)).(nameServers)
	n.of, n.indexes = func(formats.ID) formats.NameServer { return l }, nil
	n.renewals = func(formats.ID) formats.NameRenewer { return l }
	n.wait = 5 * time.Second
	return n
}
