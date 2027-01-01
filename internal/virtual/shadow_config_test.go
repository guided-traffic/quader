package virtual_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/virtual"
	vt "github.com/guided-traffic/quader/internal/virtual/virtualtest"
)

// asStored gives each remote member as its own stored row, as a change that leaves it alone does.
func asStored(rems ...repository.Repository) map[int64]repository.AskedAs {
	out := map[int64]repository.AskedAs{}
	for _, r := range rems {
		out[r.NumericID()] = repository.AskedAs{Row: &r}
	}
	return out
}

// TestR_REPO_048_ConfigurationChangeReadsStoredStateFirstAndBoundsItsProbes holds the bounds of the shadowing check of a
// configuration change (Q-REPO-502): a name the remote member stores is answered without a probe, at most ConfigShadowProbes names
// are probed, and every name beyond the bound is unchecked, never "not served".
func TestR_REPO_048_ConfigurationChangeReadsStoredStateFirstAndBoundsItsProbes(t *testing.T) {
	rem := vt.NewRemote()
	rem.Register(remote)
	rem.SetProbe("npm-remote", virtual.ProbeResult{Outcome: virtual.Served})
	rem.SetPathState("npm-remote", "stored", virtual.EntryState{Stored: true})
	r, err := virtual.New(virtual.Options{
		Router: &vt.Router{}, Decider: vt.NewDecider(t, specs("read"), grants()), Locals: vt.NewRows(), Remotes: rem,
		Documents: func(_, name string) (string, bool) { return name, true },
	})
	if err != nil {
		t.Fatal(err)
	}
	v := vt.VirtualRepo(5, "npm-all", 7200, nil, local, remote)
	extra := 10
	cands := []repository.ShadowCandidate{{Virtual: v, Local: local, Name: "stored", Remotes: []repository.Repository{remote}, AsStored: asStored(remote)}}
	for i := range virtual.ConfigShadowProbes + extra {
		cands = append(cands, repository.ShadowCandidate{Virtual: v, Local: local, Name: fmt.Sprintf("n-%03d", i), Remotes: []repository.Repository{remote}, AsStored: asStored(remote)})
	}
	answers, err := r.ShadowAnswers(t.Context(), repository.Caller{}, cands, time.Now().Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	count := map[repository.ShadowAnswer]int{}
	for _, a := range answers {
		count[a]++
	}
	if probes := rem.Count("probe:"); probes != virtual.ConfigShadowProbes {
		t.Fatalf("%d probes, want %d", probes, virtual.ConfigShadowProbes)
	}
	if count[repository.ShadowServed] != virtual.ConfigShadowProbes+1 || count[repository.ShadowUnchecked] != extra || len(answers) != len(cands) {
		t.Fatalf("answers %v", count)
	}
	if a := answers[repository.ShadowKey{Virtual: v.Name, Remote: idRemote, Version: remote.Version, Name: "stored"}]; a != repository.ShadowServed {
		t.Fatalf("the stored name answered %v", a)
	}
	if rem.MaxInflight > 8 {
		t.Fatalf("%d probes ran at once", rem.MaxInflight)
	}
}

// silentRemote is a remote engine whose probes wait until their context ends, but for the names in answers. It returns the cut probe as
// the engine does: undetermined, without an error.
type silentRemote struct {
	*vt.Remote
	answers map[string]virtual.ProbeOutcome
	whys    map[string]virtual.Why

	mu       sync.Mutex
	asked    int
	deadline bool
	ends     []error
}

func (s *silentRemote) Probe(ctx context.Context, rc virtual.RemoteCall) (virtual.ProbeResult, error) {
	if o, ok := s.answers[rc.Path]; ok {
		return virtual.ProbeResult{Outcome: o, Why: s.whys[rc.Path]}, nil
	}
	s.mu.Lock()
	s.asked++
	_, has := ctx.Deadline()
	s.deadline = s.deadline || has
	s.mu.Unlock()
	<-ctx.Done()
	s.mu.Lock()
	s.ends = append(s.ends, context.Cause(ctx))
	s.mu.Unlock()
	return virtual.ProbeResult{Outcome: virtual.Undetermined}, nil
}

// indexServer is a name server whose remote has read its index once readAt has come; it waits as the format host's does.
type indexServer struct {
	readAt time.Time
	served func(name string) bool

	mu    sync.Mutex
	asked int
	// waited counts the questions that waited for the index.
	waited int
	// of are the pairs the questions named.
	of []virtual.Exposure
}

func (*indexServer) Directories(string) bool { return false }

func (*indexServer) Held(context.Context, virtual.Caller, virtual.Exposure, []virtual.HeldName) virtual.HeldQuestion {
	panic("a format without directories has no question of held names")
}

func (s *indexServer) ServesName(ctx context.Context, _ virtual.Caller, x virtual.Exposure, name string, as virtual.Asking) (virtual.ProbeResult, error) {
	end := as.End // of a look none
	s.mu.Lock()
	s.asked++
	s.of = append(s.of, x)
	unread := time.Now().Before(s.readAt)
	if unread && time.Now().Before(end) {
		s.waited++
	}
	s.mu.Unlock()
	if unread {
		t := time.NewTimer(min(time.Until(s.readAt), time.Until(end)))
		defer t.Stop()
		select {
		case <-ctx.Done():
			return virtual.ProbeResult{Outcome: virtual.Undetermined}, ctx.Err()
		case <-t.C:
		}
		if time.Now().Before(s.readAt) {
			return virtual.ProbeResult{Outcome: virtual.Undetermined}, nil
		}
	}
	if s.served(name) {
		return virtual.ProbeResult{Outcome: virtual.Served}, nil
	}
	return virtual.ProbeResult{Outcome: virtual.NotServed}, nil
}

// slowReads is an indexServer each of whose answers takes time to read.
type slowReads struct {
	*indexServer
	took time.Duration
}

func (s slowReads) ServesName(ctx context.Context, c virtual.Caller, x virtual.Exposure, name string, as virtual.Asking) (virtual.ProbeResult, error) {
	select {
	case <-ctx.Done():
		return virtual.ProbeResult{Outcome: virtual.Undetermined}, ctx.Err()
	case <-time.After(s.took):
	}
	return s.indexServer.ServesName(ctx, c, x, name, as)
}

// shadowQuestions asks n names of the local member of one pair, "n-000" on, until end; names is nil for a format with a document per
// package. It returns the answers by name.
func shadowQuestions(ctx context.Context, t *testing.T, remotes virtual.Remotes, names virtual.NameServers, n int, end time.Time) (map[string]repository.ShadowAnswer, error) {
	t.Helper()
	r, err := virtual.New(virtual.Options{
		Router: &vt.Router{}, Decider: vt.NewDecider(t, specs("read"), grants()), Locals: vt.NewRows(), Remotes: remotes, Names: names,
		Documents: func(_, name string) (string, bool) {
			if names != nil {
				return "", true
			}
			return name, true
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	v := vt.VirtualRepo(5, "npm-all", 7200, nil, local, remote)
	var cands []repository.ShadowCandidate
	for i := range n {
		cands = append(cands, repository.ShadowCandidate{Virtual: v, Local: local, Name: fmt.Sprintf("n-%03d", i), Remotes: []repository.Repository{remote}, AsStored: asStored(remote)})
	}
	answers, err := r.ShadowAnswers(ctx, repository.Caller{}, cands, end)
	out := map[string]repository.ShadowAnswer{}
	for k, a := range answers {
		out[k.Name] = a
	}
	return out, err
}

// TestR_REPO_048_TheAskingOfAConfigurationChangeEndsAtItsBound: the check answers at its bound whatever a remote member does
// (Q-REPO-45760). A name without an answer then is late where a remote member was waited for on its account, unsettled where the index a job
// reads was, else unread, also beside a late one; an undetermined probe is late or failed by its reason (Q-REPO-153600); one answered before keeps its answer, no question starts afterwards, and the probes end by a cancel, which no circuit counts. The end
// of the request itself fails the check. On a test clock: no real wait, no data.
func TestR_REPO_048_TheAskingOfAConfigurationChangeEndsAtItsBound(t *testing.T) {
	const bound = 10 * time.Second
	t.Run("a remote that answers no document", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			rem := &silentRemote{Remote: vt.NewRemote(), answers: map[string]virtual.ProbeOutcome{
				"n-000": virtual.Served, "n-001": virtual.NotServed, "n-002": virtual.Undetermined, "n-003": virtual.Undetermined, "n-004": virtual.Undetermined,
			}, whys: map[string]virtual.Why{"n-003": virtual.WhyFailed, "n-004": virtual.WhyLate}}
			rem.Register(remote)
			start := time.Now()
			answers, err := shadowQuestions(t.Context(), t, rem, nil, 20, start.Add(bound))
			if err != nil || time.Since(start) != bound {
				t.Fatalf("%v after %s, want the answers at the bound of %s", err, time.Since(start), bound)
			}
			want := map[string]repository.ShadowAnswer{
				"n-000": repository.ShadowServed, "n-001": repository.ShadowNotServed, "n-002": repository.ShadowUnchecked,
				"n-003": repository.ShadowFailed, "n-004": repository.ShadowLate,
			}
			for name, a := range answers {
				w, ok := want[name]
				switch {
				case ok:
				case name <= "n-012":
					w = repository.ShadowLate // the eight that were asked in vain
				default:
					w = repository.ShadowUnread // their turn did not come
				}
				if a != w {
					t.Errorf("%s answered %v, want %v", name, a, w)
				}
			}
			if len(answers) != 20 || rem.asked != 8 {
				t.Errorf("%d answers after %d silent probes, want 20 after the 8 that run at once", len(answers), rem.asked)
			}
			if rem.deadline {
				t.Error("a probe carried a deadline, which the engine would count as the upstream's timeout")
			}
			for _, cause := range rem.ends {
				if !errors.Is(cause, context.Canceled) {
					t.Errorf("a probe ended with %v, want a cancel", cause)
				}
			}
		})
	})
	t.Run("a remote that never reads its index", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			start := time.Now()
			ns := &indexServer{readAt: start.Add(time.Hour)}
			answers, err := shadowQuestions(t.Context(), t, vt.NewRemote(), ns, 120, start.Add(bound))
			if err != nil || time.Since(start) != bound || len(answers) != 120 {
				t.Fatalf("%d answers and %v after %s, want 120 at the bound of %s", len(answers), err, time.Since(start), bound)
			}
			for name, a := range answers {
				if a != repository.ShadowUnsettled {
					t.Errorf("%s answered %v, want unsettled", name, a)
				}
			}
			if ns.asked != 2 || ns.waited != 1 {
				t.Errorf("%d questions, %d of them waited; want one without a wait and one wait", ns.asked, ns.waited)
			}
		})
	})
	t.Run("a bound that has passed asks nothing and blames no remote", func(t *testing.T) {
		rem := &silentRemote{Remote: vt.NewRemote()}
		rem.Register(remote)
		answers, err := shadowQuestions(t.Context(), t, rem, nil, 1, time.Now().Add(-time.Second))
		if err != nil || answers["n-000"] != repository.ShadowUnread || len(rem.Calls()) != 0 || rem.asked != 0 {
			t.Errorf("%v %v after the calls %v, want unread without a call", answers, err, rem.Calls())
		}
	})
	t.Run("a reading of a read index that takes the time", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			start := time.Now()
			ns := slowReads{&indexServer{readAt: start, served: func(string) bool { return false }}, 3 * time.Second}
			answers, err := shadowQuestions(t.Context(), t, vt.NewRemote(), ns, 40, start.Add(bound))
			if err != nil || time.Since(start) != bound || len(answers) != 40 {
				t.Fatalf("%d answers and %v after %s, want 40 at the bound of %s", len(answers), err, time.Since(start), bound)
			}
			got := map[repository.ShadowAnswer]int{}
			for _, a := range answers {
				got[a]++
			}
			// The first name alone, then eight at a time: two rounds of 3 s end before the bound.
			if want := map[repository.ShadowAnswer]int{repository.ShadowNotServed: 17, repository.ShadowUnread: 23}; !maps.Equal(got, want) {
				t.Errorf("answers %v, want %v and none late", got, want)
			}
		})
	})
	t.Run("the end of the request fails the check", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			rem := &silentRemote{Remote: vt.NewRemote()}
			rem.Register(remote)
			if answers, err := shadowQuestions(ctx, t, rem, nil, 1, time.Now().Add(bound)); !errors.Is(err, context.DeadlineExceeded) || answers["n-000"] != 0 {
				t.Errorf("%v %v, want the request's own end", answers, err)
			}
		})
	})
}

// TestR_REPO_048_AReadIndexAnswersEveryNameOfAConfigurationChange: a format without a package document answers every name from the index
// its remote holds, beyond the bound of the probes, and an index the remote has not read is waited for once for all its names
// (Q-REPO-45760). On a test clock: no real wait, no data.
func TestR_REPO_048_AReadIndexAnswersEveryNameOfAConfigurationChange(t *testing.T) {
	for _, c := range []struct {
		name   string
		fill   time.Duration
		asked  int
		waited int
	}{{"read before", 0, 120, 0}, {"read while the check waits", 3 * time.Second, 121, 1}} {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				ns := &indexServer{readAt: start.Add(c.fill), served: func(name string) bool { return name == "n-077" }}
				answers, err := shadowQuestions(t.Context(), t, vt.NewRemote(), ns, 120, start.Add(10*time.Second))
				if err != nil || time.Since(start) != c.fill || len(answers) != 120 {
					t.Fatalf("%d answers and %v after %s, want 120 after %s", len(answers), err, time.Since(start), c.fill)
				}
				for name, a := range answers {
					want := repository.ShadowNotServed
					if name == "n-077" {
						want = repository.ShadowServed
					}
					if a != want {
						t.Errorf("%s answered %v, want %v", name, a, want)
					}
				}
				if ns.asked != c.asked || ns.waited != c.waited {
					t.Errorf("%d questions, %d of them waited; want %d and %d", ns.asked, ns.waited, c.asked, c.waited)
				}
			})
		})
	}
}

// changer makes the changes heldServer is asked for, and changedBy is what it has to be told of them (R-AUTHZ-008).
var (
	changer   = repository.Caller{Actor: audit.Actor{Kind: "user", Name: "alice"}, Source: audit.Source{TraceID: "trace-1"}}
	changedBy = authz.AskedBy{Principal: changer.Actor, TraceID: "trace-1"}
)

// heldServer is a name server of one format, whose indexes stand beside its packages: each pair needs sets index sets, whatever its
// names, and its stored indexes list the names of listed.
type heldServer struct {
	// directories is the format, apk where it is empty.
	directories string
	sets        int
	listed      map[string]bool
	// answer is what the pair answers for a held name, given how many sets it may ask.
	answer func(n virtual.HeldName, most int) virtual.HeldAnswer

	mu sync.Mutex
	// read are the pairs whose stored indexes were read, asked those of the questions of held names.
	read, asked []virtual.Exposure
	names       []virtual.HeldName
	most        int
}

func (s *heldServer) Directories(format string) bool { return format == cmp.Or(s.directories, "apk") }

func (s *heldServer) ServesName(_ context.Context, c virtual.Caller, x virtual.Exposure, name string, _ virtual.Asking) (virtual.ProbeResult, error) {
	if c.Publish != "" {
		panic("the stored indexes are read with a path")
	}
	if c.AskedBy != changedBy {
		panic("the question does not say who makes the change")
	}
	s.mu.Lock()
	s.read = append(s.read, x)
	s.mu.Unlock()
	if s.listed[name] {
		return virtual.ProbeResult{Outcome: virtual.Served}, nil
	}
	return virtual.ProbeResult{Outcome: virtual.NotServed}, nil
}

func (s *heldServer) Held(_ context.Context, c virtual.Caller, x virtual.Exposure, names []virtual.HeldName) virtual.HeldQuestion {
	if c.AskedBy != changedBy {
		panic("the question does not say who makes the change")
	}
	s.asked, s.names = append(s.asked, x), append(s.names, names...)
	return heldPair{s, names}
}

type heldPair struct {
	s     *heldServer
	names []virtual.HeldName
}

func (p heldPair) Sets() int { return p.s.sets }

func (p heldPair) Ask(_ context.Context, most int, _ time.Time) []virtual.HeldAnswer {
	p.s.mu.Lock()
	p.s.most += most
	p.s.mu.Unlock()
	out := make([]virtual.HeldAnswer, len(p.names))
	for i, n := range p.names {
		out[i] = p.s.answer(n, most)
	}
	return out
}

// TestR_REPO_048_AConfigurationChangeCountsADirectorysListsAmongItsProbes: for a format whose indexes stand beside its packages the stored
// indexes answer first, and what they leave open is asked once per pair, each name with the first file of every local member that holds it
// and the remote member as it is stored; the index sets and the probes of a format with a document per package stay together at
// ConfigShadowProbes (Q-REPO-8360), and a remote member that is not asked is not read either: its names get the answer that says why, and
// the plain unchecked one where nothing does (Q-REPO-8370). Milliseconds, no data.
func TestR_REPO_048_AConfigurationChangeCountsADirectorysListsAmongItsProbes(t *testing.T) {
	apk := func(id int, key string, class repository.Class) repository.Repository {
		return repository.Repository{ID: fmt.Sprint(id), Name: qr(key), Class: class, Format: "apk"}
	}
	mine, theirs, up := apk(21, "apk-mine", repository.Local), apk(22, "apk-theirs", repository.Local), apk(23, "apk-remote", repository.Remote)
	first, second := apk(24, "apk-first", repository.Virtual), apk(25, "apk-second", repository.Virtual)
	stored := up
	stored.Version = 3
	npm := vt.VirtualRepo(5, "npm-all", 7200, nil, local, remote)
	run := func(t *testing.T, s *heldServer, cands []repository.ShadowCandidate) (map[repository.ShadowKey]repository.ShadowAnswer, *vt.Rows, *vt.Remote) {
		t.Helper()
		rows, rem := vt.NewRows(), vt.NewRemote()
		rem.Register(remote)
		rem.SetProbe("npm-remote", virtual.ProbeResult{Outcome: virtual.NotServed})
		r, err := virtual.New(virtual.Options{
			Router: &vt.Router{}, Decider: vt.NewDecider(t, specs("read"), grants()), Locals: rows, Remotes: rem, Names: s,
			Documents: func(format, name string) (string, bool) {
				if format == "apk" {
					return "", true
				}
				return name, true
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		answers, err := r.ShadowAnswers(t.Context(), changer, cands, time.Now().Add(time.Minute))
		if err != nil || len(answers) == 0 {
			t.Fatalf("%v %v", answers, err)
		}
		return answers, rows, rem
	}
	cand := func(v, l repository.Repository, name string, as *repository.Repository) repository.ShadowCandidate {
		return repository.ShadowCandidate{
			Virtual: v, Local: l, Name: name, Remotes: []repository.Repository{up},
			AsStored: map[int64]repository.AskedAs{23: {Row: as, Unasked: repository.ShadowUnsaved}},
		}
	}
	of := func(v repository.Repository, name string) repository.ShadowKey {
		return repository.ShadowKey{Virtual: v.Name, Remote: 23, Version: up.Version, Name: name}
	}

	t.Run("a path is read for the names the stored indexes leave open", func(t *testing.T) {
		s := &heldServer{sets: 1, listed: map[string]bool{"listed": true}, answer: func(n virtual.HeldName, _ int) virtual.HeldAnswer {
			switch n.Path {
			case "apk-theirs/both", "apk-mine/served":
				return virtual.HeldAnswer{Outcome: virtual.Served}
			case "apk-mine/open":
				return virtual.HeldAnswer{Outcome: virtual.Undetermined}
			case "apk-mine/late":
				return virtual.HeldAnswer{Outcome: virtual.Undetermined, Why: virtual.WhyLate}
			case "apk-mine/failed", "apk-theirs/late-failed":
				return virtual.HeldAnswer{Outcome: virtual.Undetermined, Why: virtual.WhyFailed}
			case "apk-mine/late-failed", "apk-theirs/failed":
				return virtual.HeldAnswer{Outcome: virtual.Undetermined, Why: virtual.WhyLate}
			case "apk-mine/unread":
				return virtual.HeldAnswer{Outcome: virtual.Undetermined, Unread: true}
			}
			return virtual.HeldAnswer{Outcome: virtual.NotServed}
		}}
		var cands []repository.ShadowCandidate
		for _, n := range []string{"listed", "both", "served", "open", "late", "unread", "clear", "failed", "late-failed"} {
			cands = append(cands, cand(first, mine, n, &stored))
		}
		answers, rows, _ := run(t, s, append(cands, cand(first, theirs, "both", &stored), cand(first, theirs, "open", &stored),
			cand(first, theirs, "failed", &stored), cand(first, theirs, "late-failed", &stored)))
		for name, want := range map[string]repository.ShadowAnswer{
			"listed": repository.ShadowServed, "both": repository.ShadowServed, "served": repository.ShadowServed,
			"open": repository.ShadowUnchecked, "late": repository.ShadowLate, "unread": repository.ShadowUnread, "clear": repository.ShadowNotServed,
			"failed": repository.ShadowFailed, "late-failed": repository.ShadowFailed, // whichever local member's directory failed
		} {
			if got := answers[of(first, name)]; got != want {
				t.Errorf("%s answered %v, want %v", name, got, want)
			}
		}
		if want := []string{"both", "served", "open", "late", "unread", "clear", "failed", "late-failed", "both", "open", "failed", "late-failed"}; !slices.Equal(rows.FirstAsked, want) {
			t.Errorf("the first files were read of %v, want %v", rows.FirstAsked, want)
		}
		if len(s.asked) != 1 || s.asked[0].Remote.Version != 3 || s.asked[0].Virtual.Name != first.Name || len(s.names) != 12 {
			t.Errorf("asked %+v of the names %v, want one question to the stored row", s.asked, s.names)
		}
	})
	t.Run("sets and probes share one bound", func(t *testing.T) {
		s := &heldServer{sets: 30, answer: func(_ virtual.HeldName, most int) virtual.HeldAnswer {
			if most < 30 {
				return virtual.HeldAnswer{Outcome: virtual.Undetermined}
			}
			return virtual.HeldAnswer{Outcome: virtual.NotServed}
		}}
		var cands []repository.ShadowCandidate
		for i := range 5 {
			cands = append(cands, repository.ShadowCandidate{Virtual: npm, Local: local, Name: fmt.Sprintf("n-%d", i), Remotes: []repository.Repository{remote}, AsStored: asStored(remote)})
		}
		cands = append(cands, cand(first, mine, "tool", &stored), cand(second, mine, "tool", &stored),
			repository.ShadowCandidate{Virtual: npm, Local: local, Name: "beyond", Remotes: []repository.Repository{remote}, AsStored: asStored(remote)})
		answers, _, rem := run(t, s, cands)
		if probes := rem.Count("probe:"); probes != 5 || s.most != virtual.ConfigShadowProbes-5 {
			t.Errorf("%d probes and %d sets, want %d together", probes, s.most, virtual.ConfigShadowProbes)
		}
		beyond := repository.ShadowKey{Virtual: npm.Name, Remote: idRemote, Version: remote.Version, Name: "beyond"}
		if answers[of(first, "tool")] != repository.ShadowNotServed || answers[of(second, "tool")] != repository.ShadowUnchecked ||
			answers[beyond] != repository.ShadowUnchecked {
			t.Errorf("%v, want the second pair and the last name unchecked", answers)
		}
	})
	t.Run("a virtual repository two entries of a batch hold in two scopes", func(t *testing.T) {
		s := &heldServer{sets: 1, answer: func(n virtual.HeldName, _ int) virtual.HeldAnswer {
			if n.Path == "apk-theirs/tool" { // asked in the wider scope
				return virtual.HeldAnswer{Outcome: virtual.Served}
			}
			return virtual.HeldAnswer{Outcome: virtual.NotServed}
		}}
		in := func(version int64, scope string, l repository.Repository, name string) repository.ShadowCandidate {
			v := first
			v.Version = version
			cd := cand(v, l, name, &stored)
			cd.Scope = scope
			return cd
		}
		narrow, same, wide := in(1, "a", mine, "tool"), in(2, "a", theirs, "app"), in(3, "a b", theirs, "tool")
		answers, _, _ := run(t, s, []repository.ShadowCandidate{narrow, in(1, "a", mine, "lib"), same, wide})
		if len(s.asked) != 2 || s.asked[0].Virtual.Version != 1 || s.asked[1].Virtual.Version != 3 {
			t.Errorf("asked %+v, want a question in each scope", s.asked)
		}
		if len(answers) != 4 || answers[narrow.Key(up)] != repository.ShadowNotServed || answers[wide.Key(up)] != repository.ShadowServed {
			t.Errorf("answers %v, want one of its own in each scope", answers)
		}
	})
	t.Run("a remote that is not asked", func(t *testing.T) {
		s := &heldServer{sets: 1, listed: map[string]bool{"listed": true}}
		disabled, unknown := cand(first, mine, "disabled", nil), cand(first, mine, "unknown", nil)
		disabled.AsStored = map[int64]repository.AskedAs{23: {Unasked: repository.ShadowUnchecked}} // disabled beside the change
		unknown.AsStored = nil
		answers, rows, _ := run(t, s, []repository.ShadowCandidate{cand(first, mine, "listed", nil), cand(first, mine, "tool", nil), disabled, unknown})
		for name, want := range map[string]repository.ShadowAnswer{
			"listed": repository.ShadowUnsaved, "tool": repository.ShadowUnsaved,
			"disabled": repository.ShadowUnchecked, "unknown": repository.ShadowUnchecked,
		} {
			if got := answers[of(first, name)]; got != want {
				t.Errorf("%s answered %v, want %v", name, got, want)
			}
		}
		if len(s.read) != 0 || len(s.asked) != 0 || len(rows.FirstAsked) != 0 {
			t.Errorf("read indexes %d times, asked %d questions and read the files of %v, want none", len(s.read), len(s.asked), rows.FirstAsked)
		}
	})
}

// dueServer is a name server whose stored index is due: a look leaves every name open, a question that may ask answers by renewed, and one
// that goes by what is stored by stored.
type dueServer struct {
	*indexServer
	renewed, stored map[string]virtual.ProbeResult

	mu        sync.Mutex
	questions map[virtual.Asking]int
}

func (s *dueServer) ServesName(_ context.Context, _ virtual.Caller, _ virtual.Exposure, name string, as virtual.Asking) (virtual.ProbeResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.questions[as]++
	switch as.Mode {
	case virtual.AskUntil:
		return s.renewed[name], nil
	case virtual.AskStored:
		return s.stored[name], nil
	}
	return virtual.ProbeResult{Outcome: virtual.Undetermined}, nil
}

// TestR_REPO_048_AConfigurationChangeRenewsADueIndexOncePerPair: a pair of a configuration change whose index is due is looked at without a
// request, then asked with the time the change began and its end; a name the renewal failed for says why and leaves the others of its pair
// their answers. A pair beyond the bound of the probes is answered by what is stored, and unchecked where that decides nothing (R-REPO-048).
// On a test clock, no data.
func TestR_REPO_048_AConfigurationChangeRenewsADueIndexOncePerPair(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		not, served := virtual.ProbeResult{Outcome: virtual.NotServed}, virtual.ProbeResult{Outcome: virtual.Served}
		s := &dueServer{
			renewed: map[string]virtual.ProbeResult{
				"failed": {Outcome: virtual.Undetermined, Why: virtual.WhyFailed}, "late": {Outcome: virtual.Undetermined, Why: virtual.WhyLate},
				"free": not, "gained": served,
			},
			stored:    map[string]virtual.ProbeResult{"free": not, "gained": not, "void": {Outcome: virtual.Undetermined}},
			questions: map[virtual.Asking]int{},
		}
		r, err := virtual.New(virtual.Options{
			Router: &vt.Router{}, Decider: vt.NewDecider(t, specs("read"), grants()), Locals: vt.NewRows(), Remotes: vt.NewRemote(), Names: s,
			Documents: func(string, string) (string, bool) { return "", true },
		})
		if err != nil {
			t.Fatal(err)
		}
		var cands []repository.ShadowCandidate
		pair := func(i int, names ...string) {
			v := vt.VirtualRepo(int64(100+i), fmt.Sprintf("v-%02d", i), 7200, nil, local, remote)
			for _, n := range names {
				cands = append(cands, repository.ShadowCandidate{Virtual: v, Local: local, Name: n, Remotes: []repository.Repository{remote}, AsStored: asStored(remote)})
			}
		}
		pair(0, "failed", "free", "gained", "late")
		for i := 1; i < virtual.ConfigShadowProbes; i++ {
			pair(i, "gained")
		}
		pair(virtual.ConfigShadowProbes, "free", "gained", "void")
		start := time.Now()
		end := start.Add(10 * time.Second)
		answers, err := r.ShadowAnswers(t.Context(), repository.Caller{}, cands, end)
		if err != nil {
			t.Fatal(err)
		}
		for i, want := range map[int]repository.ShadowAnswer{
			0: repository.ShadowFailed, 1: repository.ShadowNotServed, 2: repository.ShadowServed, 3: repository.ShadowLate, 4: repository.ShadowServed,
			len(cands) - 3: repository.ShadowNotServed, len(cands) - 2: repository.ShadowNotServed, len(cands) - 1: repository.ShadowUnchecked,
		} {
			if got := answers[cands[i].Key(remote)]; got != want {
				t.Errorf("%s in %s answered %v, want %v", cands[i].Name, cands[i].Virtual.Name, got, want)
			}
		}
		if want := map[virtual.Asking]int{
			{Mode: virtual.AskLook}: virtual.ConfigShadowProbes + 1, {Mode: virtual.AskStored}: 3,
			{Mode: virtual.AskUntil, Since: start, End: end}: virtual.ConfigShadowProbes + 3,
		}; !maps.Equal(s.questions, want) {
			t.Errorf("asked %v, want %v", s.questions, want)
		}
	})
}

// TestR_REPO_048_AConfigurationChangeAsksARemoteMemberAsItIsStoredOrNotAtAll: on every road of the check, a package's document, the index a
// name server reads and the indexes beside the packages, a remote member is asked as its stored row and never as the change leaves it. One
// without such a row is neither asked nor read, whatever it stores, and its name is unsaved; a format that asks nothing shadows nothing
// either way (Q-REPO-8370). Milliseconds, no data.
func TestR_REPO_048_AConfigurationChangeAsksARemoteMemberAsItIsStoredOrNotAtAll(t *testing.T) {
	const name = "acme-app"
	stored := remote
	stored.Version, stored.Config = 3, []byte(`{"remote":{"url":"https://stored.example.test/"}}`)
	after := remote
	after.Version, after.Config = 4, []byte(`{"remote":{"url":"https://unsaved.example.test/"}}`)
	v := vt.VirtualRepo(5, "npm-all", 7200, nil, local, after)
	v.Version = 9
	// A road asks for the name and returns the calls that name no remote member's row, and the pairs of those that do.
	type road func(t *testing.T, as repository.AskedAs) (got repository.ShadowAnswer, calls []string, pairs []virtual.Exposure)
	ask := func(t *testing.T, as repository.AskedAs, rem *vt.Remote, names virtual.NameServers, path string, asks bool) repository.ShadowAnswer {
		t.Helper()
		r, err := virtual.New(virtual.Options{
			Router: &vt.Router{}, Decider: vt.NewDecider(t, specs("read"), grants()), Locals: vt.NewRows(), Remotes: rem, Names: names,
			Documents: func(string, string) (string, bool) { return path, asks },
		})
		if err != nil {
			t.Fatal(err)
		}
		answers, err := r.ShadowAnswers(t.Context(), changer, []repository.ShadowCandidate{{
			Virtual: v, Local: local, Name: name, Remotes: []repository.Repository{after}, AsStored: map[int64]repository.AskedAs{idRemote: as},
		}}, time.Now().Add(time.Minute))
		if err != nil || len(answers) != 1 {
			t.Fatalf("%v %v", answers, err)
		}
		// The key holds the version of the candidate's remote member, never that of its stored row (Q-REPO-8380).
		return answers[repository.ShadowKey{Virtual: v.Name, Remote: idRemote, Version: after.Version, Name: name}]
	}
	document := func(held bool) road {
		return func(t *testing.T, as repository.AskedAs) (repository.ShadowAnswer, []string, []virtual.Exposure) {
			rem, pairs := vt.NewRemote(), []virtual.Exposure(nil)
			rem.Register(remote)
			rem.SetProbe("npm-remote", virtual.ProbeResult{Outcome: virtual.Served})
			rem.SetPathState("npm-remote", name, virtual.EntryState{Stored: held})
			rem.OnProbe = func(rc virtual.RemoteCall) {
				pairs = append(pairs, virtual.Exposure{Virtual: rc.Addressed, Remote: rc.Remote})
			}
			got := ask(t, as, rem, nil, name, true)
			return got, rem.Calls(), pairs
		}
	}
	beside := func(listed bool) road {
		return func(t *testing.T, as repository.AskedAs) (repository.ShadowAnswer, []string, []virtual.Exposure) {
			s := &heldServer{directories: vt.Format, sets: 1, listed: map[string]bool{name: listed}, answer: func(virtual.HeldName, int) virtual.HeldAnswer {
				return virtual.HeldAnswer{Outcome: virtual.Served}
			}}
			return ask(t, as, vt.NewRemote(), s, "", true), nil, append(s.read, s.asked...)
		}
	}
	for _, c := range []struct {
		name string
		ask  road
		want repository.ShadowAnswer // of the stored row
		// calls and pairs are how many there are for the stored row; one that is not asked has none.
		calls, pairs int
		unasked      repository.ShadowAnswer
	}{
		{"a document that is probed", document(false), repository.ShadowServed, 3, 1, repository.ShadowUnsaved},
		{"a document the remote stores", document(true), repository.ShadowServed, 1, 0, repository.ShadowUnsaved},
		{"an index a name server reads", func(t *testing.T, as repository.AskedAs) (repository.ShadowAnswer, []string, []virtual.Exposure) {
			s := &indexServer{served: func(string) bool { return false }}
			return ask(t, as, vt.NewRemote(), s, "", true), nil, s.of
		}, repository.ShadowNotServed, 0, 1, repository.ShadowUnsaved},
		{"indexes beside the packages, one stored that lists the name", beside(true), repository.ShadowServed, 0, 1, repository.ShadowUnsaved},
		{"indexes beside the packages, none stored that does", beside(false), repository.ShadowServed, 0, 2, repository.ShadowUnsaved},
		{"a format that asks nothing", func(t *testing.T, as repository.AskedAs) (repository.ShadowAnswer, []string, []virtual.Exposure) {
			rem := vt.NewRemote()
			return ask(t, as, rem, nil, "", false), rem.Calls(), nil
		}, repository.ShadowNotServed, 0, 0, repository.ShadowNotServed},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, calls, pairs := c.ask(t, repository.AskedAs{Row: &stored})
			if got != c.want || len(calls) != c.calls || len(pairs) != c.pairs {
				t.Errorf("stored: answered %v after the calls %v for %d pairs, want %v after %d for %d", got, calls, len(pairs), c.want, c.calls, c.pairs)
			}
			for _, x := range pairs {
				if x.Remote.Version != stored.Version || string(x.Remote.Config) != string(stored.Config) || x.Virtual.Version != v.Version {
					t.Errorf("asked version %d with %s in version %d of the virtual repository, want the stored row in the changed one",
						x.Remote.Version, x.Remote.Config, x.Virtual.Version)
				}
			}
			if got, calls, pairs := c.ask(t, repository.AskedAs{Unasked: repository.ShadowUnsaved}); got != c.unasked || len(calls) != 0 || len(pairs) != 0 {
				t.Errorf("not stored: answered %v after the calls %v for %d pairs, want %v and no call", got, calls, len(pairs), c.unasked)
			}
		})
	}
}

// TestR_REPO_048_AnAnswerIsNotSharedWithARemoteMemberThatIsNotAsked: two entries of a batch hold one remote member in two configuration
// versions, the first as it is stored, the second with other upstream settings. The answer of the stored row decides the first alone, in
// either order; two versions that are both asked as the stored row share one probe (Q-REPO-8370, Q-REPO-8380). Milliseconds, no data.
func TestR_REPO_048_AnAnswerIsNotSharedWithARemoteMemberThatIsNotAsked(t *testing.T) {
	const name = "acme-app"
	stored := remote
	stored.Version = 3
	cand := func(version int64, as repository.AskedAs) repository.ShadowCandidate {
		after := remote
		after.Version = version
		return repository.ShadowCandidate{
			Virtual: vt.VirtualRepo(5, "npm-all", 7200, nil, local, after), Local: local, Name: name,
			Remotes: []repository.Repository{after}, AsStored: map[int64]repository.AskedAs{idRemote: as},
		}
	}
	asked, unsaved := repository.AskedAs{Row: &stored}, repository.AskedAs{Unasked: repository.ShadowUnsaved}
	for what, c := range map[string]struct {
		cands []repository.ShadowCandidate
		want  map[int64]repository.ShadowAnswer // by the version of the remote member
	}{
		"the stored settings first": {
			[]repository.ShadowCandidate{cand(3, asked), cand(4, unsaved)},
			map[int64]repository.ShadowAnswer{3: repository.ShadowNotServed, 4: repository.ShadowUnsaved},
		},
		"the stored settings last": {
			[]repository.ShadowCandidate{cand(4, unsaved), cand(3, asked)},
			map[int64]repository.ShadowAnswer{3: repository.ShadowNotServed, 4: repository.ShadowUnsaved},
		},
		"both as stored": {
			[]repository.ShadowCandidate{cand(3, asked), cand(4, asked)},
			map[int64]repository.ShadowAnswer{3: repository.ShadowNotServed, 4: repository.ShadowNotServed},
		},
	} {
		rem := vt.NewRemote()
		rem.Register(remote)
		rem.SetProbe("npm-remote", virtual.ProbeResult{Outcome: virtual.NotServed})
		r, err := virtual.New(virtual.Options{
			Router: &vt.Router{}, Decider: vt.NewDecider(t, specs("read"), grants()), Locals: vt.NewRows(), Remotes: rem,
			Documents: func(_, name string) (string, bool) { return name, true },
		})
		if err != nil {
			t.Fatal(err)
		}
		answers, err := r.ShadowAnswers(t.Context(), changer, c.cands, time.Now().Add(time.Minute))
		if err != nil || rem.Count("probe:") != 1 || len(answers) != len(c.want) {
			t.Errorf("%s: %v %v after the calls %v, want one probe", what, answers, err, rem.Calls())
		}
		for version, want := range c.want {
			if got := answers[repository.ShadowKey{Virtual: qr("npm-all"), Remote: idRemote, Version: version, Name: name}]; got != want {
				t.Errorf("%s: version %d answered %v, want %v", what, version, got, want)
			}
		}
	}
}

// scopedServer is a name server that serves a name in a scope by a row; a scope it has not read leaves the name open. It counts the
// questions by the scope and what they may do.
type scopedServer struct {
	*indexServer
	listed map[string][]string // the names by scope

	mu        sync.Mutex
	questions map[string]map[virtual.AskMode]int
	fail      bool // an answer of rows alone fails
}

func (s *scopedServer) ServesName(_ context.Context, _ virtual.Caller, x virtual.Exposure, name string, as virtual.Asking) (virtual.ProbeResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	scope := string(x.Virtual.Config)
	if s.questions[scope] == nil {
		s.questions[scope] = map[virtual.AskMode]int{}
	}
	s.questions[scope][as.Mode]++
	names, read := s.listed[scope]
	switch {
	case s.fail && as.Mode == virtual.AskRows:
		return virtual.ProbeResult{}, errors.New("the rows cannot be read")
	case slices.Contains(names, name):
		return virtual.ProbeResult{Outcome: virtual.Served}, nil
	case !read, as.Mode == virtual.AskRows:
		return virtual.ProbeResult{Outcome: virtual.Undetermined}, nil
	}
	return virtual.ProbeResult{Outcome: virtual.NotServed}, nil
}

// TestR_REPO_048_ANameServedInTheFormerScopeIsNotAskedAbout: where a virtual repository serves more of a remote member than before, a name
// the member serves now is shadowed unless a stored row listed it in the scope before the change; that scope is read from the rows there
// are alone, and only for a name that is served now. A scope before it that was never read, or that cannot be read, takes no name off
// (Q-REPO-205360). A scope the change leaves alone and two changes of one batch ask for themselves. Milliseconds, no data.
func TestR_REPO_048_ANameServedInTheFormerScopeIsNotAskedAbout(t *testing.T) {
	const a, b, c = `"a"`, `"ab"`, `"abc"`
	listed := map[string][]string{a: {"old"}, b: {"old", "gained"}, c: {"old", "gained", "late"}}
	in := func(scope string) repository.Repository {
		v := vt.VirtualRepo(5, "all", 7200, nil, local, remote)
		v.Config = []byte(scope)
		return v
	}
	cand := func(name, scope, former string) repository.ShadowCandidate {
		cd := repository.ShadowCandidate{
			Virtual: in(scope), Scope: scope, Local: local, Name: name, Remotes: []repository.Repository{remote}, AsStored: asStored(remote),
		}
		if former != "" {
			cd.Former = map[int64]repository.FormerScope{idRemote: {Virtual: in(former), Scope: former}}
		}
		return cd
	}
	const served, not = repository.ShadowServed, repository.ShadowNotServed
	for _, tc := range []struct {
		name  string
		cands []repository.ShadowCandidate
		drop  string // a scope the remote has not read
		fail  bool
		want  []repository.ShadowAnswer
		rows  map[string]int // the reads of rows alone by scope
	}{
		{
			"served in both, in the new one alone, in none",
			[]repository.ShadowCandidate{cand("old", b, a), cand("gained", b, a), cand("free", b, a)},
			"", false,
			[]repository.ShadowAnswer{not, served, not},
			map[string]int{a: 2},
		},
		{"the former scope was never read", []repository.ShadowCandidate{cand("old", b, a)}, a, false, []repository.ShadowAnswer{served}, map[string]int{a: 1}},
		{"the former scope cannot be read", []repository.ShadowCandidate{cand("old", b, a)}, "", true, []repository.ShadowAnswer{served}, map[string]int{a: 1}},
		{"a remote member new to the pair", []repository.ShadowCandidate{cand("old", b, "")}, "", false, []repository.ShadowAnswer{served}, map[string]int{}},
		{
			"two entries of a batch, from a to b and from b to c",
			[]repository.ShadowCandidate{cand("gained", b, a), cand("gained", c, b), cand("gained", c, a)},
			"", false,
			[]repository.ShadowAnswer{served, not, served},
			map[string]int{a: 2, b: 1},
		},
	} {
		t.Run("R-REPO-048 "+tc.name, func(t *testing.T) {
			s := &scopedServer{listed: maps.Clone(listed), questions: map[string]map[virtual.AskMode]int{}, fail: tc.fail}
			delete(s.listed, tc.drop)
			r, err := virtual.New(virtual.Options{
				Router: &vt.Router{}, Decider: vt.NewDecider(t, specs("read"), grants()), Locals: vt.NewRows(), Remotes: vt.NewRemote(), Names: s,
				Documents: func(string, string) (string, bool) { return "", true },
			})
			if err != nil {
				t.Fatal(err)
			}
			answers, err := r.ShadowAnswers(t.Context(), repository.Caller{}, tc.cands, time.Now().Add(time.Minute))
			if err != nil {
				t.Fatal(err)
			}
			for i, cd := range tc.cands {
				if got := answers[cd.Key(remote)]; got != tc.want[i] {
					t.Errorf("%s from %s to %s answered %v, want %v", cd.Name, cd.Former[idRemote].Scope, cd.Scope, got, tc.want[i])
				}
			}
			rows := map[string]int{}
			for scope, modes := range s.questions {
				if n := modes[virtual.AskRows]; n > 0 {
					rows[scope] = n
				}
				if former := scope == a && len(modes) > 1; former {
					t.Errorf("the former scope was asked %v, want its rows alone", modes)
				}
			}
			if !maps.Equal(rows, tc.rows) {
				t.Errorf("read rows alone %v, want %v", rows, tc.rows)
			}
		})
	}
}
