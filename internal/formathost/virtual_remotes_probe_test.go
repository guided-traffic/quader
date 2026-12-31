package formathost

import (
	"context"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/npm"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/virtual"
)

// probedEngine keeps the paths its Probe was asked for and answers each as served.
type probedEngine struct {
	askedEngine
	probed []string
}

func (e *probedEngine) Probe(_ context.Context, _ proxy.Remote, path string, _ proxy.Adapter) (proxy.ProbeResult, error) {
	e.probed = append(e.probed, path)
	return proxy.ProbeResult{Outcome: proxy.Served}, nil
}

// TestR_CUR_002_TheShadowingProbeAsksNoUpstreamForANameTheRulesBlock: a remote member whose rules do not deliver a name does not serve
// it, and its upstream is not asked, whoever publishes; a name the rules deliver is asked once, the stem of a blocked prefix too. Unit
// tier, no upstream, microseconds.
func TestR_CUR_002_TheShadowingProbeAsksNoUpstreamForANameTheRulesBlock(t *testing.T) {
	f := npm.New()
	base, err := repository.Build(7, 1, qr("npm-remote"), repository.Remote, "npm", []byte(`{"remote":{"url":"https://upstream.example.org/"}}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	section := func(pattern string, e remotecuration.Effect) rules.Rule {
		return rules.Rule{Kind: remotecuration.KindSection, Pattern: pattern, Effect: e}
	}
	blocked := []rules.Rule{section("acme-*", remotecuration.Block)}
	for _, c := range []struct {
		what  string
		mode  remotecuration.Mode
		rules []rules.Rule
		name  string
		asked bool
	}{
		{"a blocked section", remotecuration.AllExceptBlocked, blocked, "acme-ui", false},
		{"no allow in mode onlyAllowed", remotecuration.OnlyAllowed, nil, "lodash", false},
		{"an allowed name in mode onlyAllowed", remotecuration.OnlyAllowed, []rules.Rule{section("lodash", remotecuration.Allow)}, "lodash", true},
		{"a delivered name", remotecuration.AllExceptBlocked, blocked, "lodash", true},
		{"the stem of a blocked prefix", remotecuration.AllExceptBlocked, blocked, "acme", true},
	} {
		for _, kind := range []principal.Kind{principal.KindUser, principal.KindSystem} {
			t.Run(c.what+", published by "+string(kind), func(t *testing.T) {
				repo, err := repository.WithRules(base, c.mode, c.rules, rules.Canon{})
				if err != nil {
					t.Fatal(err)
				}
				eng := &probedEngine{}
				r, err := NewVirtualRemotes(VirtualRemotesOptions{
					Engine: eng, Repos: noRepos{}, Decider: &fakeDecider{},
					Deps: Deps{Formats: func(string) (formats.Format, bool) { return f, true }},
				})
				if err != nil {
					t.Fatal(err)
				}
				res, err := r.Probe(t.Context(), virtual.RemoteCall{Remote: repo, Path: c.name, Package: c.name, Subject: authz.Subject{Kind: kind}})
				if err != nil {
					t.Fatal(err)
				}
				want, requests := virtual.NotServed, 0
				if c.asked {
					want, requests = virtual.Served, 1
				}
				if res.Outcome != want || len(eng.probed) != requests {
					t.Fatalf("outcome %v after %d upstream questions, want %v after %d", res.Outcome, len(eng.probed), want, requests)
				}
			})
		}
	}
}

// answeredEngine answers every Probe with one result.
type answeredEngine struct {
	askedEngine
	result proxy.ProbeResult
}

func (e *answeredEngine) Probe(context.Context, proxy.Remote, string, proxy.Adapter) (proxy.ProbeResult, error) {
	return e.result, nil
}

// TestR_REPO_048_TheCheckGetsTheReasonOfAProbe: what the engine says of an undetermined probe, its reason and that the upstream refused the
// request, reaches the shadowing check (Q-REPO-153600). Unit tier, no upstream, microseconds.
func TestR_REPO_048_TheCheckGetsTheReasonOfAProbe(t *testing.T) {
	f := npm.New()
	repo, err := repository.Build(7, 1, qr("npm-remote"), repository.Remote, "npm", []byte(`{"remote":{"url":"https://upstream.example.org/"}}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		engine proxy.ProbeResult
		want   virtual.ProbeResult
	}{
		{proxy.ProbeResult{Outcome: proxy.Undetermined, RetryAfter: time.Minute, Why: proxy.WhyLate}, virtual.ProbeResult{Outcome: virtual.Undetermined, RetryAfter: time.Minute, Why: virtual.WhyLate}},
		{proxy.ProbeResult{Outcome: proxy.Undetermined, Why: proxy.WhyFailed, Refused: true}, virtual.ProbeResult{Outcome: virtual.Undetermined, Why: virtual.WhyFailed, Refused: true}},
		{proxy.ProbeResult{Outcome: proxy.Undetermined}, virtual.ProbeResult{Outcome: virtual.Undetermined}},
	} {
		r, err := NewVirtualRemotes(VirtualRemotesOptions{
			Engine: &answeredEngine{result: c.engine}, Repos: noRepos{}, Decider: &fakeDecider{},
			Deps: Deps{Formats: func(string) (formats.Format, bool) { return f, true }},
		})
		if err != nil {
			t.Fatal(err)
		}
		if got, err := r.Probe(t.Context(), virtual.RemoteCall{Remote: repo, Path: "lodash", Package: "lodash"}); err != nil || got != c.want {
			t.Errorf("%+v: %+v, %v; want %+v", c.engine, got, err, c.want)
		}
	}
}
