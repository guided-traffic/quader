package virtual_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/virtual"
	vt "github.com/guided-traffic/quader/internal/virtual/virtualtest"
)

var ciBot, lead = subjectFor("user-ci-bot"), subjectFor("user-lead")

// shadowWorld: npm-local is in npm-all (with npm-remote) and in npm-ops (with npm-remote2, which
// ci-bot cannot read). ci-bot holds deploy but not manage on npm-local, lead holds both.
func shadowWorld(t *testing.T, mods ...func(*worldOpts)) *world {
	t.Helper()
	repos := specs("read")
	repos = append(repos, vt.RepoSpec{Key: "npm-ops", Class: "virtual", Members: []string{"npm-local", "npm-remote2"}})
	gs := []vt.Grant{
		{Repos: []string{"npm-all", "npm-local", "npm-remote"}, Principal: "user-ci-bot", Actions: []string{"read"}},
		{Repos: []string{"npm-local"}, Principal: "user-ci-bot", Actions: []string{"deploy"}},
		{Repos: []string{"npm-all", "npm-ops", "npm-local", "npm-remote", "npm-remote2"}, Principal: "user-lead", Actions: []string{"read"}},
		{Repos: []string{"npm-local"}, Principal: "user-lead", Actions: []string{"deploy", "manage"}},
	}
	w := newWorld(t, append([]func(*worldOpts){func(o *worldOpts) { o.grants, o.repos = gs, repos }}, mods...)...)
	w.router.Exposure = map[string][]repository.Exposure{
		"npm-local": {{Virtual: w.v, Remote: remote}},
	}
	return w
}

// released asks where a name of npm-local comes from once the repository's own claim of it is gone.
func (w *world) released(sub authz.Subject, name string) (virtual.ReleasedName, bool, error) {
	w.t.Helper()
	idx, err := w.authz.Begin(w.t.Context(), sub, qr("npm-local"), qr("npm-all"))
	if err != nil {
		w.t.Fatal(err)
	}
	return w.r.ReleasedName(w.t.Context(), virtual.Caller{Subject: sub, Index: idx}, local, name)
}

func (w *world) shadow(sub authz.Subject, name string) (virtual.ShadowOutcome, error) {
	w.t.Helper()
	return w.shadowOf(sub, name, repository.OwnName)
}

func (w *world) shadowOf(sub authz.Subject, name string, origin repository.NameOrigin) (virtual.ShadowOutcome, error) {
	w.t.Helper()
	idx, err := w.authz.Begin(w.t.Context(), sub, qr("npm-local"), qr("npm-all"))
	if err != nil {
		w.t.Fatal(err)
	}
	return w.r.ShadowCheck(w.t.Context(), virtual.Caller{Subject: sub, Index: idx}, local, name, name, origin)
}

func shadowCount(t *testing.T, w *world, outcome string) float64 {
	return counter(t, w.reg, "quader_shadow_checks_total", map[string]string{"repo": "it/npm-local", "outcome": outcome})
}

func TestR_REPO_048_Outcomes(t *testing.T) {
	t.Run("R-REPO-048 an empty exposure set proceeds without any upstream request", func(t *testing.T) {
		w := shadowWorld(t)
		w.router.Exposure = nil
		out, err := w.shadow(ciBot, "react")
		if err != nil || !out.Proceed || out.Outcome != virtual.OutcomeNoExposure || len(w.remote.Calls()) != 0 || shadowCount(t, w, "no-exposure") != 1 {
			t.Fatalf("out %+v err %v calls %v", out, err, w.remote.Calls())
		}
	})

	t.Run("R-REPO-048 the check does not run when the local repository already holds a version", func(t *testing.T) {
		w := shadowWorld(t)
		w.rows.Publish(idLocal, "lodash", "1.0.0")
		out, err := w.shadow(ciBot, "lodash")
		if err != nil || !out.Proceed || out.Outcome != "" || len(w.remote.Calls()) != 0 {
			t.Fatalf("out %+v err %v calls %v", out, err, w.remote.Calls())
		}
	})

	t.Run("R-REPO-048 a package row without a live version does not count as held", func(t *testing.T) {
		w := shadowWorld(t)
		w.rows.Publish(idLocal, "lodash", "1.0.0")
		w.rows.Unpublish(idLocal, "lodash", "1.0.0")
		w.remote.SetProbe("npm-remote", virtual.ProbeResult{Outcome: virtual.Served})
		out, err := w.shadow(ciBot, "lodash")
		if err != nil || out.Proceed {
			t.Fatalf("out %+v err %v", out, err)
		}
	})

	t.Run("R-REPO-048 a name held only as copies of an upstream's versions is checked for an own version and not for a further copy", func(t *testing.T) {
		w := shadowWorld(t)
		w.rows.PublishCopy(idLocal, "lodash", "1.0.0")
		w.remote.SetProbe("npm-remote", virtual.ProbeResult{Outcome: virtual.Served})
		out, err := w.shadowOf(ciBot, "lodash", repository.FetchedName)
		if err != nil || !out.Proceed || len(w.remote.Calls()) != 0 {
			t.Fatalf("a further copy: out %+v err %v calls %v", out, err, w.remote.Calls())
		}
		out, err = w.shadow(ciBot, "lodash")
		if err != nil || out.Proceed || out.Code != errs.CodeShadowsRemotePackage || !out.Copies {
			t.Fatalf("an own version by a deploy holder: out %+v err %v", out, err)
		}
		// The refusal says what the name holds and what follows, the claim only where the repository claims by itself.
		out.AutoClaims = false
		plain, _ := errs.As(out.Err("lodash"))
		out.AutoClaims = true
		claims, _ := errs.As(out.Err("lodash"))
		const held, follows = "This repository holds lodash only as copies of versions a remote repository fetched.", "with the automatic claim only the versions stored here"
		if plain == nil || claims == nil || !containsAny(plain.Detail, held) || !containsAny(claims.Detail, held) ||
			containsAny(plain.Detail, follows) || !containsAny(claims.Detail, follows) || containsAny(claims.Detail, "npm-remote") {
			t.Fatalf("the refusals: %v; %v", plain, claims)
		}
		if out, err = w.shadow(lead, "lodash"); err != nil || !out.Proceed || out.Outcome != virtual.OutcomeShadowingApproved || len(out.Shadowed) != 1 {
			t.Fatalf("an own version by a manage holder: out %+v err %v", out, err)
		}
		w.router.Covered = map[string]bool{"npm-local/lodash": true}
		if out, err = w.shadow(ciBot, "lodash"); err != nil || !out.Proceed {
			t.Fatalf("under a claim of the repository: out %+v err %v", out, err)
		}
		w.router.Covered = nil
		w.rows.Publish(idLocal, "lodash", "2.0.0")
		if out, err = w.shadow(ciBot, "lodash"); err != nil || !out.Proceed || out.Outcome != "" {
			t.Fatalf("beside an own version: out %+v err %v", out, err)
		}
	})

	t.Run("R-REPO-048 a manual claim of the local repository that covers the name satisfies the check", func(t *testing.T) {
		w := shadowWorld(t)
		w.router.Covered = map[string]bool{"npm-local/left-pad": true}
		w.remote.SetProbe("npm-remote", virtual.ProbeResult{Outcome: virtual.Served})
		out, err := w.shadow(ciBot, "left-pad")
		if err != nil || !out.Proceed || len(w.remote.Calls()) != 0 {
			t.Fatalf("out %+v err %v calls %v", out, err, w.remote.Calls())
		}
	})

	t.Run("R-REPO-048 a remote member serves the name: a deploy holder is refused with 403 and a manage holder proceeds", func(t *testing.T) {
		w := shadowWorld(t)
		w.remote.SetProbe("npm-remote", virtual.ProbeResult{Outcome: virtual.Served})
		out, err := w.shadow(ciBot, "lodash")
		if err != nil || out.Proceed || out.Code != errs.CodeShadowsRemotePackage || out.Outcome != virtual.OutcomeRefused {
			t.Fatalf("ci-bot: out %+v err %v", out, err)
		}
		refusal, _ := errs.As(out.Err("lodash"))
		if refusal == nil || refusal.Kind != errs.Forbidden || refusal.Code != errs.CodeShadowsRemotePackage {
			t.Fatalf("refusal = %v", out.Err("lodash"))
		}
		if !slices.Equal(out.Virtuals, []string{"it/npm-all"}) {
			t.Fatalf("virtual repositories named: %v", out.Virtuals)
		}
		if refusal.Detail == "" || containsAny(refusal.Detail, "npm-remote") {
			t.Fatalf("detail names a remote member: %q", refusal.Detail)
		}

		out, err = w.shadow(lead, "lodash")
		if err != nil || !out.Proceed || out.Outcome != virtual.OutcomeShadowingApproved || out.Undetermined || out.Err("lodash") != nil {
			t.Fatalf("lead: out %+v err %v", out, err)
		}
		if len(out.Shadowed) != 1 || out.Shadowed[0].Virtual.Name.Key != "npm-all" || out.Shadowed[0].Remote.Name.Key != "npm-remote" {
			t.Fatalf("the audit event lacks the pairs: %+v", out.Shadowed)
		}
	})

	t.Run("R-REPO-048 a stored document that is not gone serves the name without a probe", func(t *testing.T) {
		w := shadowWorld(t)
		w.remote.SetState("npm-remote", virtual.EntryState{Stored: true})
		out, err := w.shadow(ciBot, "lodash")
		if err != nil || out.Proceed || w.remote.Count("probe:") != 0 {
			t.Fatalf("out %+v err %v calls %v", out, err, w.remote.Calls())
		}
	})

	t.Run("R-REPO-048 R-REPO-029 a stored document the upstream deleted still serves the name, and nothing is probed", func(t *testing.T) {
		w := shadowWorld(t)
		w.remote.SetState("npm-remote", virtual.EntryState{Stored: true})
		w.remote.SetProbe("npm-remote", virtual.ProbeResult{Outcome: virtual.NotServed})
		out, err := w.shadow(ciBot, "lodash")
		if err != nil || out.Proceed || w.remote.Count("probe:") != 0 {
			t.Fatalf("out %+v err %v calls %v", out, err, w.remote.Calls())
		}
	})

	t.Run("R-REPO-048 no remote member serves the name: the publish proceeds after one probe", func(t *testing.T) {
		w := shadowWorld(t)
		out, err := w.shadow(ciBot, "acme-brand-new")
		if err != nil || !out.Proceed || out.Outcome != virtual.OutcomeClear || w.remote.Count("probe:") != 1 || shadowCount(t, w, "clear") != 1 {
			t.Fatalf("out %+v err %v calls %v", out, err, w.remote.Calls())
		}
	})

	t.Run("R-REPO-048 a negative entry is never read: it neither refuses nor admits", func(t *testing.T) {
		w := shadowWorld(t)
		// A negative entry for the path says "not found" ...
		w.remote.SetState("npm-remote", virtual.EntryState{Negative: true})
		// ... and the probe says the upstream serves it: refused, after one probe.
		w.remote.SetProbe("npm-remote", virtual.ProbeResult{Outcome: virtual.Served})
		out, err := w.shadow(ciBot, "acme-brand-new-3")
		if err != nil || out.Proceed || out.Code != errs.CodeShadowsRemotePackage || w.remote.Count("probe:") != 1 {
			t.Fatalf("out %+v err %v calls %v", out, err, w.remote.Calls())
		}
		// And the reverse: a probe that finds nothing admits although the entry is there.
		w.remote.SetProbe("npm-remote", virtual.ProbeResult{Outcome: virtual.NotServed})
		if out, err = w.shadow(ciBot, "acme-brand-new-3"); err != nil || !out.Proceed {
			t.Fatalf("out %+v err %v", out, err)
		}
	})

	t.Run("R-REPO-048 a circuit that is open is undetermined: 503 with Retry-After for deploy, proceed for manage", func(t *testing.T) {
		w := shadowWorld(t)
		w.remote.SetProbe("npm-remote", virtual.ProbeResult{Outcome: virtual.Undetermined, RetryAfter: 20 * time.Second})
		out, err := w.shadow(ciBot, "brand-new-2")
		if err != nil || out.Proceed || out.Code != errs.CodeShadowCheckUnavailable || out.RetryAfter != 20*time.Second || out.Outcome != virtual.OutcomeUnavailable {
			t.Fatalf("ci-bot: out %+v err %v", out, err)
		}
		e, _ := errs.As(out.Err("brand-new-2"))
		if e == nil || e.Kind != errs.Unavailable || e.RetryAfter != 20*time.Second {
			t.Fatalf("refusal = %v", out.Err("brand-new-2"))
		}
		out, err = w.shadow(lead, "brand-new-2")
		if err != nil || !out.Proceed || !out.Undetermined || out.Outcome != virtual.OutcomeUndeterminedAllowed {
			t.Fatalf("lead: out %+v err %v", out, err)
		}
	})

	t.Run("R-REPO-048 without a remaining circuit time Retry-After is 30 seconds", func(t *testing.T) {
		w := shadowWorld(t)
		w.remote.SetProbe("npm-remote", virtual.ProbeResult{Outcome: virtual.Undetermined})
		out, _ := w.shadow(ciBot, "x")
		if out.RetryAfter != 30*time.Second {
			t.Fatalf("RetryAfter = %v", out.RetryAfter)
		}
	})

	t.Run("R-REPO-048 the 503 says whether a remote member was late or failed, failed before late, and names none", func(t *testing.T) {
		const intro = "Whether a remote repository already serves the package x could not be determined: "
		late, failed := intro+"a remote repository did not answer in time; retry later.",
			intro+"a remote repository refused the request, or its answer could not be used. Trying again does not help until that is mended: "+
				"test the connection of the remote repositories. A holder of manage can publish the name, or claims it first."
		neither := intro + "a remote repository gave no usable answer in time; retry later."
		for _, c := range []struct {
			whys [2]virtual.Why
			want string
		}{
			{[2]virtual.Why{virtual.WhyLate, virtual.WhyUnknown}, late},
			{[2]virtual.Why{virtual.WhyFailed, virtual.WhyLate}, failed},
			{[2]virtual.Why{virtual.WhyLate, virtual.WhyFailed}, failed},
			{[2]virtual.Why{}, neither},
		} {
			w := shadowWorld(t)
			w.router.Exposure["npm-local"] = []repository.Exposure{{Virtual: w.v, Remote: remote}, {Virtual: w.v, Remote: remote2}}
			for i, key := range []string{"npm-remote", "npm-remote2"} {
				w.remote.SetProbe(key, virtual.ProbeResult{Outcome: virtual.Undetermined, Why: c.whys[i], RetryAfter: 20 * time.Second})
			}
			out, err := w.shadow(ciBot, "x")
			e, _ := errs.As(out.Err("x"))
			if err != nil || e == nil || e.Code != errs.CodeShadowCheckUnavailable || e.RetryAfter != 20*time.Second || e.Detail != c.want {
				t.Errorf("%v: %v %v, want the 503 %q", c.whys, err, e, c.want)
			}
		}
	})

	t.Run("R-REPO-048 a name that one member serves and another cannot answer for is refused, not unavailable", func(t *testing.T) {
		w := shadowWorld(t)
		w.router.Exposure["npm-local"] = []repository.Exposure{{Virtual: w.v, Remote: remote}, {Virtual: w.v, Remote: remote2}}
		w.remote.SetProbe("npm-remote", virtual.ProbeResult{Outcome: virtual.Served})
		w.remote.SetProbe("npm-remote2", virtual.ProbeResult{Outcome: virtual.Undetermined})
		out, _ := w.shadow(ciBot, "x")
		if out.Code != errs.CodeShadowsRemotePackage {
			t.Fatalf("out %+v", out)
		}
	})

	t.Run("R-REPO-048 a probe that fails in a way nobody classified is undetermined", func(t *testing.T) {
		w := shadowWorld(t)
		w.remote.ProbeErr["npm-remote"] = errors.New("boom")
		out, err := w.shadow(ciBot, "x")
		if err != nil || out.Proceed || out.Code != errs.CodeShadowCheckUnavailable {
			t.Fatalf("out %+v err %v", out, err)
		}
	})

	t.Run("R-REPO-048 a replica that contacts no upstream leaves the question unasked, for a holder of manage too, and counts nothing", func(t *testing.T) {
		w := shadowWorld(t)
		w.remote.ProbeErr["npm-remote"] = errs.UpstreamElsewhere()
		for _, sub := range []authz.Subject{ciBot, lead} {
			out, err := w.shadow(sub, "x")
			if err != nil || out.Proceed || !out.Unasked || out.Undetermined || !errs.IsUpstreamElsewhere(out.Err("x")) {
				t.Fatalf("%s: out %+v err %v", sub.Name, out, err)
			}
		}
		if n := shadowCount(t, w, virtual.OutcomeUnavailable) + shadowCount(t, w, virtual.OutcomeUndeterminedAllowed); n != 0 {
			t.Errorf("%v checks counted", n)
		}
		// Another remote that is known to serve the name answers the check.
		w.router.Exposure["npm-local"] = []repository.Exposure{{Virtual: w.v, Remote: remote}, {Virtual: w.v, Remote: remote2}}
		w.remote.SetProbe("npm-remote2", virtual.ProbeResult{Outcome: virtual.Served})
		if out, err := w.shadow(ciBot, "x"); err != nil || out.Unasked || out.Code != errs.CodeShadowsRemotePackage {
			t.Fatalf("beside a remote that serves it: out %+v err %v", out, err)
		}
	})

	t.Run("R-REPO-048 a replica without the remote engine fails closed", func(t *testing.T) {
		w := shadowWorld(t)
		r, err := virtual.New(virtual.Options{Router: w.router, Decider: w.authz, Locals: w.rows})
		if err != nil {
			t.Fatal(err)
		}
		idx, _ := w.authz.Begin(t.Context(), ciBot, qr("npm-local"))
		out, err := r.ShadowCheck(t.Context(), virtual.Caller{Subject: ciBot, Index: idx}, local, "x", "x", repository.OwnName)
		if err != nil || out.Proceed || out.Code != errs.CodeShadowCheckUnavailable {
			t.Fatalf("out %+v err %v", out, err)
		}
	})

	t.Run("R-REPO-048 a repository that is not local is not checked", func(t *testing.T) {
		w := shadowWorld(t)
		idx, _ := w.authz.Begin(t.Context(), ciBot, qr("npm-all"))
		out, err := w.r.ShadowCheck(t.Context(), virtual.Caller{Subject: ciBot, Index: idx}, remote, "x", "x", repository.OwnName)
		if err != nil || !out.Proceed {
			t.Fatalf("out %+v err %v", out, err)
		}
	})
}

// TestR_REPO_048_ACopyIsNotCheckedAgainstItsSource: an upstream's version copied out of a remote repository is not checked against that
// remote where the copy hides nothing of it, and every other remote beside the target is asked; out of a local repository, in a format
// that declares no fixed versions, into a priority member in front of a remote that is none, and for an own version, the source is asked
// as well (Q-REPO-233980). Whether the target is a priority member is what the exposure set was read with (Q-REPO-249710). Unit tier,
// fakes, microseconds.
func TestR_REPO_048_ACopyIsNotCheckedAgainstItsSource(t *testing.T) {
	first := func(r repository.Repository) repository.Repository { r.PriorityMember = true; return r }
	for _, tc := range []struct {
		name          string
		moving        bool
		local, remote repository.Repository // local as the virtual repository of the exposure set holds it
		beside        bool                  // npm-remote2 stands beside the target in npm-ops
		switched      bool                  // priorityMember of the target was switched after the copy read it and before the check read the exposure set
		from          int64
		origin        repository.NameOrigin
		asked         []string // the remotes that serve the name as the check found it
	}{
		{"out of the remote beside", false, local, remote, false, false, idRemote, repository.FetchedName, nil},
		{"out of the remote beside, with another remote", false, local, remote, true, false, idRemote, repository.FetchedName, []string{"npm-remote2"}},
		{"out of a remote that stands beside nothing", false, local, remote, false, false, idRemote2, repository.FetchedName, []string{"npm-remote"}},
		{"out of a local repository", false, local, remote, false, false, 0, repository.FetchedName, []string{"npm-remote"}},
		{"in a format whose versions are not shown fixed", true, local, remote, false, false, idRemote, repository.FetchedName, []string{"npm-remote"}},
		{"into a priority member", false, first(local), remote, false, false, idRemote, repository.FetchedName, []string{"npm-remote"}},
		{"into a priority member beside a remote that is one", false, first(local), first(remote), false, false, idRemote, repository.FetchedName, nil},
		{"into a member switched to priority since the copy read it", false, first(local), remote, false, true, idRemote, repository.FetchedName, []string{"npm-remote"}},
		{"into a member switched back since the copy read it", false, local, remote, false, true, idRemote, repository.FetchedName, nil},
		{"an own version", false, local, remote, false, false, idRemote, repository.OwnName, []string{"npm-remote"}},
	} {
		t.Run("R-REPO-048 "+tc.name, func(t *testing.T) {
			w := shadowWorld(t, func(o *worldOpts) { o.fixed = !tc.moving })
			set := []repository.Exposure{{Virtual: vt.VirtualRepo(5, "npm-all", 7200, nil, tc.local, tc.remote), Remote: tc.remote}}
			if tc.beside {
				set = append(set, repository.Exposure{Virtual: vt.VirtualRepo(6, "npm-ops", 7200, nil, local, remote2), Remote: remote2})
			}
			w.router.Exposure = map[string][]repository.Exposure{"npm-local": slices.Clone(set)}
			for _, r := range []string{"npm-remote", "npm-remote2"} {
				w.remote.SetProbe(r, virtual.ProbeResult{Outcome: virtual.Served})
			}
			read := tc.local
			read.PriorityMember = read.PriorityMember != tc.switched
			check := func(sub authz.Subject) virtual.ShadowOutcome {
				t.Helper()
				idx, err := w.authz.Begin(t.Context(), sub, qr("npm-local"), qr("npm-all"))
				if err != nil {
					t.Fatal(err)
				}
				out, err := w.r.ShadowCheck(t.Context(), virtual.Caller{Subject: sub, Index: idx, CopiedFrom: tc.from}, read, "lodash", "lodash", tc.origin)
				if err != nil {
					t.Fatal(err)
				}
				return out
			}
			out := check(ciBot)
			var served []string
			for _, x := range out.Shadowed {
				served = append(served, x.Remote.Name.Key)
			}
			if out.Proceed != (tc.asked == nil) || !slices.Equal(served, tc.asked) || w.remote.Count("probe:") != len(tc.asked) {
				t.Errorf("a deploy holder: proceeds %v, code %q, served by %q, %v; want the check to ask %q alone", out.Proceed, out.Code, served, w.remote.Calls(), tc.asked)
			}
			if out = check(lead); !out.Proceed || len(out.Shadowed) != len(tc.asked) {
				t.Errorf("a manage holder: proceeds %v in front of %d", out.Proceed, len(out.Shadowed))
			}
			if got := w.router.Exposure["npm-local"]; len(got) != len(set) || got[0].Remote.Name != set[0].Remote.Name {
				t.Errorf("the check changed the exposure set it was handed: %v", got)
			}
		})
	}
}

func TestR_REPO_048_OneProbePerPublish(t *testing.T) {
	t.Run("R-REPO-048 a remote member in two virtual repositories is probed once", func(t *testing.T) {
		w := shadowWorld(t)
		ops := vt.VirtualRepo(6, "npm-ops", 7200, nil, local, remote)
		w.router.Exposure["npm-local"] = []repository.Exposure{{Virtual: w.v, Remote: remote}, {Virtual: ops, Remote: remote}}
		w.remote.SetProbe("npm-remote", virtual.ProbeResult{Outcome: virtual.Served})
		out, err := w.shadow(lead, "lodash")
		if err != nil || w.remote.Count("probe:") != 1 || w.remote.Count("state:") != 1 {
			t.Fatalf("calls %v err %v", w.remote.Calls(), err)
		}
		// Both pairs reach the audit event, the error names the virtual repositories the caller reads.
		if len(out.Shadowed) != 2 {
			t.Fatalf("pairs = %+v", out.Shadowed)
		}
		refused, _ := w.shadow(ciBot, "lodash")
		if !slices.Equal(refused.Virtuals, []string{"it/npm-all"}) {
			t.Fatalf("ci-bot is told about %v and may only read npm-all", refused.Virtuals)
		}
	})

	t.Run("R-REPO-048 the probes of one publish run concurrently", func(t *testing.T) {
		w := shadowWorld(t)
		w.router.Exposure["npm-local"] = []repository.Exposure{{Virtual: w.v, Remote: remote}, {Virtual: w.v, Remote: remote2}}
		w.remote.ProbeDelay = 100 * time.Millisecond
		if _, err := w.shadow(lead, "x"); err != nil {
			t.Fatal(err)
		}
		if w.remote.MaxInflight != 2 {
			t.Fatalf("at most %d probes at once", w.remote.MaxInflight)
		}
	})

	t.Run("R-REPO-048 a probe is made for the name's package document and on behalf of the publisher", func(t *testing.T) {
		w := shadowWorld(t)
		var got virtual.RemoteCall
		w.remote.OnProbe = func(rc virtual.RemoteCall) { got = rc }
		idx, _ := w.authz.Begin(t.Context(), ciBot, qr("npm-local"))
		_, err := w.r.ShadowCheck(t.Context(), virtual.Caller{Subject: ciBot, Index: idx}, local, "@acme/util", "@acme/util", repository.OwnName)
		if err != nil || got.Path != "@acme/util" || got.Package != "@acme/util" || got.MayFill || got.Subject.ID != ciBot.ID {
			t.Fatalf("probe call %+v err %v", got, err)
		}
	})

	t.Run("R-REPO-048 a failure to read the stored state is an error, not a verdict", func(t *testing.T) {
		w := shadowWorld(t)
		w.remote.StateErr["npm-remote"] = errors.New("database down")
		if out, err := w.shadow(lead, "x"); err == nil || out.Proceed {
			t.Fatalf("out %+v err %v", out, err)
		}
	})
}

func containsAny(s string, subs ...string) bool {
	for _, x := range subs {
		for i := 0; i+len(x) <= len(s); i++ {
			if s[i:i+len(x)] == x {
				return true
			}
		}
	}
	return false
}

// nameServers answers the check of a format without a package document: by the pair, never by a probe of a document.
// The check asks the members of a virtual repository concurrently, so the record of the questions is guarded.
type nameServers struct {
	answer func(x virtual.Exposure) virtual.ProbeResult
	err    error
	mu     sync.Mutex
	asked  []string
}

func (*nameServers) Directories(string) bool { return false }

func (*nameServers) Held(context.Context, virtual.Caller, virtual.Exposure, []virtual.HeldName) virtual.HeldQuestion {
	return nil
}

func (n *nameServers) ServesName(_ context.Context, _ virtual.Caller, x virtual.Exposure, name string, _ virtual.Asking) (virtual.ProbeResult, error) {
	n.mu.Lock()
	n.asked = append(n.asked, x.Virtual.Name.String()+" "+x.Remote.Name.String()+" "+name)
	n.mu.Unlock()
	if n.err != nil {
		return virtual.ProbeResult{Outcome: virtual.Undetermined}, n.err
	}
	return n.answer(x), nil
}

// A format without a package document asks its name server once per pair of a virtual repository and a remote member, in the scope of the
// virtual repository (Q-REPO-270), and never reads or probes a document.
func TestNameServersAnswerTheCheckOfAFormatWithoutADocument(t *testing.T) {
	check := func(t *testing.T, w *world, names virtual.NameServers) (virtual.ShadowOutcome, error) {
		t.Helper()
		r, err := virtual.New(virtual.Options{Router: w.router, Decider: w.authz, Locals: w.rows, Remotes: w.remote, Names: names})
		if err != nil {
			t.Fatal(err)
		}
		idx, _ := w.authz.Begin(t.Context(), ciBot, qr("npm-local"), qr("npm-all"))
		return r.ShadowCheck(t.Context(), virtual.Caller{Subject: ciBot, Index: idx}, local, "acme-tool", "", repository.OwnName)
	}
	t.Run("a pair is asked once per virtual repository and a served name is refused", func(t *testing.T) {
		w := shadowWorld(t)
		ops := vt.VirtualRepo(6, "npm-ops", 7200, nil, local, remote)
		w.router.Exposure["npm-local"] = []repository.Exposure{{Virtual: w.v, Remote: remote}, {Virtual: ops, Remote: remote}}
		ns := &nameServers{answer: func(x virtual.Exposure) virtual.ProbeResult {
			if x.Virtual.Name.Key == "npm-ops" {
				return virtual.ProbeResult{Outcome: virtual.Served}
			}
			return virtual.ProbeResult{Outcome: virtual.NotServed}
		}}
		out, err := check(t, w, ns)
		if err != nil || out.Proceed || out.Code != errs.CodeShadowsRemotePackage || len(ns.asked) != 2 || len(out.Shadowed) != 1 {
			t.Fatalf("out %+v err %v asked %v", out, err, ns.asked)
		}
		if len(w.remote.Calls()) != 0 {
			t.Errorf("a document was read or probed: %v", w.remote.Calls())
		}
	})
	t.Run("a name no scope serves proceeds", func(t *testing.T) {
		w := shadowWorld(t)
		out, err := check(t, w, &nameServers{answer: func(virtual.Exposure) virtual.ProbeResult { return virtual.ProbeResult{Outcome: virtual.NotServed} }})
		if err != nil || !out.Proceed {
			t.Fatalf("out %+v err %v", out, err)
		}
	})
	t.Run("an unsettled scope is undetermined and refuses a caller without manage", func(t *testing.T) {
		w := shadowWorld(t)
		out, err := check(t, w, &nameServers{answer: func(virtual.Exposure) virtual.ProbeResult {
			return virtual.ProbeResult{Outcome: virtual.Undetermined, RetryAfter: 5 * time.Second, Why: virtual.WhyFailed}
		}})
		if err != nil || out.Proceed || out.Code != errs.CodeShadowCheckUnavailable || out.RetryAfter != 5*time.Second || out.Why != virtual.WhyFailed {
			t.Fatalf("out %+v err %v", out, err)
		}
	})
	t.Run("a replica that contacts no upstream has asked nobody, whoever writes", func(t *testing.T) {
		out, err := check(t, shadowWorld(t), &nameServers{err: errs.UpstreamElsewhere()})
		if err != nil || out.Proceed || !out.Unasked || !errs.IsUpstreamElsewhere(out.Err("acme-tool")) {
			t.Fatalf("out %+v err %v, want the write sent to a replica that can ask", out, err)
		}
	})
	t.Run("an engine without name servers is undetermined", func(t *testing.T) {
		out, err := check(t, shadowWorld(t), nil)
		if err != nil || out.Proceed || out.Code != errs.CodeShadowCheckUnavailable {
			t.Fatalf("out %+v err %v", out, err)
		}
	})
}

// TestR_REPO_048_TheFurtherSpellingsOfADocumentAreReadAndProbed: a format whose upstream holds a package's document under one spelling of
// the name (Cargo's index file of acme-core for the canonical acme_core, ADR-701) names the further paths; the check reads the stored
// state of each and probes each until one is served. In memory, no data.
func TestR_REPO_048_TheFurtherSpellingsOfADocumentAreReadAndProbed(t *testing.T) {
	const doc, other = "ac/me/acme_core", "ac/me/acme-core"
	check := func(t *testing.T, w *world) (virtual.ShadowOutcome, error) {
		t.Helper()
		r, err := virtual.New(virtual.Options{
			Router: w.router, Decider: w.authz, Locals: w.rows, Remotes: w.remote,
			Spellings: func(format, p string) []string {
				if format != remote.Format || p != doc {
					t.Errorf("spellings asked for %s %s", format, p)
				}
				return []string{other}
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		idx, _ := w.authz.Begin(t.Context(), ciBot, qr("npm-local"), qr("npm-all"))
		return r.ShadowCheck(t.Context(), virtual.Caller{Subject: ciBot, Index: idx}, local, "acme_core", doc, repository.OwnName)
	}
	t.Run("R-REPO-048 the upstream's document under the other spelling serves the name", func(t *testing.T) {
		w := shadowWorld(t)
		w.remote.SetPathProbe("npm-remote", other, virtual.ProbeResult{Outcome: virtual.Served})
		out, err := check(t, w)
		if err != nil || out.Proceed || out.Code != errs.CodeShadowsRemotePackage {
			t.Fatalf("out %+v err %v", out, err)
		}
		if got := w.remote.Calls(); !slices.Equal(got, []string{
			"state:npm-remote:" + doc, "state:npm-remote:" + other, "probe:npm-remote:" + doc, "probe:npm-remote:" + other,
		}) {
			t.Fatalf("calls %v, want both paths' state, then both probes", got)
		}
	})
	t.Run("R-REPO-048 a document stored under the other spelling serves the name without a probe", func(t *testing.T) {
		w := shadowWorld(t)
		w.remote.SetPathState("npm-remote", other, virtual.EntryState{Stored: true})
		out, err := check(t, w)
		if err != nil || out.Proceed || w.remote.Count("probe:") != 0 {
			t.Fatalf("out %+v err %v calls %v", out, err, w.remote.Calls())
		}
	})
	t.Run("R-REPO-048 no spelling served proceeds; one undetermined is undetermined", func(t *testing.T) {
		w := shadowWorld(t)
		if out, err := check(t, w); err != nil || !out.Proceed || w.remote.Count("probe:") != 2 {
			t.Fatalf("out %+v err %v calls %v", out, err, w.remote.Calls())
		}
		w = shadowWorld(t)
		w.remote.SetPathProbe("npm-remote", other, virtual.ProbeResult{Outcome: virtual.Undetermined, RetryAfter: 7 * time.Second, Why: virtual.WhyLate})
		out, err := check(t, w)
		if err != nil || out.Proceed || out.Code != errs.CodeShadowCheckUnavailable || out.RetryAfter != 7*time.Second || out.Why != virtual.WhyLate {
			t.Fatalf("out %+v err %v", out, err)
		}
	})
}

// TestR_REPO_048_AWriterWhoManagesIsToldOfWhatTheyRead: a write that passes on manage names the virtual repositories the caller reads and
// of their remote members those the caller reads, at most repository.MaxInFrontPairs pairs; a virtual repository the caller does not read
// is neither named nor counted, and the pairs of the audit event stay whole.
func TestR_REPO_048_AWriterWhoManagesIsToldOfWhatTheyRead(t *testing.T) {
	ops := vt.VirtualRepo(6, "npm-ops", 7200, nil, local, remote2)
	world := func(t *testing.T, read ...string) *world {
		repos := append(specs("read"), vt.RepoSpec{Key: "npm-ops", Class: "virtual", Members: []string{"npm-local", "npm-remote2"}})
		for i := range repository.MaxInFrontPairs + 1 {
			repos = append(repos, vt.RepoSpec{Key: "npm-v" + strconv.Itoa(i), Class: "virtual", Members: []string{"npm-local", "npm-remote"}})
		}
		w := newWorld(t, func(o *worldOpts) {
			o.repos, o.grants = repos, []vt.Grant{{Repos: []string{"npm-local"}, Principal: "user-lead", Actions: []string{"read", "deploy", "manage"}}}
			if len(read) > 0 {
				o.grants = append(o.grants, vt.Grant{Repos: read, Principal: "user-lead", Actions: []string{"read"}})
			}
		})
		w.router.Exposure = map[string][]repository.Exposure{"npm-local": {{Virtual: w.v, Remote: remote}, {Virtual: ops, Remote: remote2}}}
		w.remote.SetProbe("npm-remote", virtual.ProbeResult{Outcome: virtual.Served})
		w.remote.SetProbe("npm-remote2", virtual.ProbeResult{Outcome: virtual.Served})
		return w
	}
	pair := func(v, r string) repository.InFrontPair { return repository.InFrontPair{Virtual: v, Remote: r} }
	for name, tc := range map[string]struct {
		read []string
		want []repository.InFrontPair
	}{
		"both pairs":                     {[]string{"npm-all", "npm-remote", "npm-ops", "npm-remote2"}, []repository.InFrontPair{pair("it/npm-all", "it/npm-remote"), pair("it/npm-ops", "it/npm-remote2")}},
		"a remote member not read":       {[]string{"npm-all", "npm-ops", "npm-remote2"}, []repository.InFrontPair{pair("it/npm-all", ""), pair("it/npm-ops", "it/npm-remote2")}},
		"a virtual repository not read":  {[]string{"npm-all", "npm-remote", "npm-remote2"}, []repository.InFrontPair{pair("it/npm-all", "it/npm-remote")}},
		"no virtual repository is read":  {[]string{"npm-remote", "npm-remote2"}, nil},
		"nothing but the local one read": {nil, nil},
	} {
		t.Run(name, func(t *testing.T) {
			out, err := world(t, tc.read...).shadow(lead, "lodash")
			if err != nil || !out.Proceed || len(out.Shadowed) != 2 {
				t.Fatalf("out %+v err %v", out, err)
			}
			if !slices.Equal(out.InFront, tc.want) || out.InFrontMore {
				t.Errorf("told of %+v (more %v), want %+v", out.InFront, out.InFrontMore, tc.want)
			}
		})
	}
	t.Run("more pairs than are named", func(t *testing.T) {
		read := []string{"npm-remote"}
		set := []repository.Exposure{{Virtual: ops, Remote: remote}}
		for i := range repository.MaxInFrontPairs + 1 {
			key := "npm-v" + strconv.Itoa(i)
			read = append(read, key)
			set = append(set, repository.Exposure{Virtual: vt.VirtualRepo(int64(20+i), key, 7200, nil, local, remote), Remote: remote})
		}
		w := world(t, read...)
		w.router.Exposure["npm-local"] = set
		out, err := w.shadow(lead, "lodash")
		if err != nil || len(out.InFront) != repository.MaxInFrontPairs || !out.InFrontMore || out.InFront[0].Virtual != "it/npm-v0" {
			t.Fatalf("out %+v err %v", out, err)
		}
		w.router.Exposure["npm-local"] = set[:repository.MaxInFrontPairs+1]
		if out, err = w.shadow(lead, "lodash"); err != nil || len(out.InFront) != repository.MaxInFrontPairs || out.InFrontMore {
			t.Fatalf("a pair beyond the bound that the caller does not read is counted: %+v err %v", out, err)
		}
	})
}

// TestR_REPO_023_AReleasedNameSaysWhoServesItThen: a holder of manage learns whether the repository holds the name and which remote members
// the virtual repositories they read then ask; whoever could not remove the claim learns nothing, and no upstream is asked. Unit,
// milliseconds, no data.
func TestR_REPO_023_AReleasedNameSaysWhoServesItThen(t *testing.T) {
	for name, tc := range map[string]struct {
		read  []string
		pairs []repository.InFrontPair
	}{
		"who reads both":    {[]string{"npm-all", "npm-remote"}, []repository.InFrontPair{{Virtual: "it/npm-all", Remote: "it/npm-remote"}}},
		"who reads neither": {nil, nil},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, func(o *worldOpts) {
				o.repos = specs("read")
				o.grants = []vt.Grant{
					{Repos: append([]string{"npm-local"}, tc.read...), Principal: "user-lead", Actions: []string{"read"}},
					{Repos: []string{"npm-local"}, Principal: "user-lead", Actions: []string{"manage"}},
				}
			})
			w.router.Exposure = map[string][]repository.Exposure{"npm-local": {{Virtual: w.v, Remote: remote}}}
			out, ok, err := w.released(lead, "lodash")
			if err != nil || !ok || !out.Asked || out.Holds || out.More || !slices.Equal(out.Pairs, tc.pairs) {
				t.Errorf("released = %+v, %v, %v, want the pairs %v", out, ok, err, tc.pairs)
			}
			w.router.Exposure = nil
			if out, ok, err = w.released(lead, "lodash"); err != nil || !ok || out.Asked || len(out.Pairs) != 0 {
				t.Errorf("without a remote member: %+v, %v, %v", out, ok, err)
			}
			if out, ok, err = w.released(ciBot, "lodash"); err != nil || ok || out.Asked {
				t.Errorf("a caller without manage: %+v, %v, %v", out, ok, err)
			}
			if calls := w.remote.Calls(); len(calls) != 0 {
				t.Errorf("an upstream or its stored state was read: %v", calls)
			}
		})
	}
}
