package authz

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/ci/claims"
)

// fillFixture is two remotes, open (filled on read) and frozen (filled on deploy), and the virtual repository all over both. The endpoint
// customers exposes left-pad of each, the Bastion partners distributes each. The bot deploys; the developers, and everybody by the public
// level, read.
func fillFixture() *fixture {
	f := newFixture().
		repo("frozen", "remote", "npm", `{"remote":{"cacheFillAction":"deploy"}}`).
		repo("open", "remote", "npm", `{"remote":{"cacheFillAction":"read"}}`).
		repo("all", "virtual", "npm", `{"virtual":{"members":["open","frozen"]}}`)
	f.policy(policyDef{name: "ci", selectors: []string{"@any"}, entries: map[string][]string{idBot: {"read", "deploy"}, idDevs: {"read"}}})
	for _, r := range []string{"frozen", "open", "all"} {
		f.exposure(ruleDef{endpoint: "customers", name: r, repo: r, dims: ruleDims{Packages: PatternLists{Include: []string{"left-pad"}}}})
		f.levels(r, "public", "public")
	}
	return f.distribute(bastionPartners, "frozen", "open", "all")
}

// fillRoads are the ways in the populate check is asked on: an endpoint that exposes everything, one with exposure rules, and a Bastion's
// forward. Each fills caches.
var fillRoads = map[string]func(Subject) Subject{
	"default":   func(s Subject) Subject { return onFillingEP(s, "default", true) },
	"customers": func(s Subject) Subject { return onFillingEP(s, "customers", true) },
	"a Bastion": func(s Subject) Subject { return onFillingEP(through(s, bastionPartners), "default", true) },
}

func leftPad(repo string) Coordinate { return read(repo, "left-pad", "left-pad/-/left-pad-1.3.0.tgz") }

// TestR_EP_019_ACallerWhoMayDeployFillsOnAnEndpointWithRules: with cache_fill the subject's populate check decides on every endpoint and
// through a Bastion as on the default endpoint (R-EP-019, R-AUTHZ-008): the action cacheFillAction names is asked of what the caller
// holds, and a CI token bound to its triggering user is asked of both.
func TestR_EP_019_ACallerWhoMayDeployFillsOnAnEndpointWithRules(t *testing.T) {
	f := fillFixture()
	f.policy(policyDef{name: "bob", selectors: []string{"@any"}, entries: map[string][]string{idBob: {"read", "deploy"}}})
	e := newTestEngine(t, f, func(o *Options) { o.Ceiling = exposureCeiling() })
	idx, err := e.Begin(t.Context(), botSub)
	if err != nil {
		t.Fatal(err)
	}
	job := func(user string, groups ...string) Subject {
		return withPrincipals(frozenOf("101", boundTo("gitlab-internal/bound", user, claims.Read, claims.Deploy)), active(user, principal.KindUser, groups...))
	}
	readOnly := tokenScop(botSub, scope.Scope{Repositories: []scope.Grant{{Repositories: []string{"it/frozen"}, Actions: []string{"read"}}}})
	noFill := func(s Subject) Subject { s.CacheFill = false; return s }
	same := func(s Subject) Subject { return s }
	cases := []struct {
		name string
		sub  Subject
		then func(Subject) Subject
		fill bool
	}{
		{"a token that holds deploy", bearer(botSub), same, true},
		{"a job whose user holds deploy", job(idBob), same, true},
		{"a job whose user only reads", job(idAlice, idDevs), same, false},
		{"a token that holds read alone", bearer(aliceSub), same, false},
		{"a token whose scope leaves deploy out", bearer(readOnly), same, false},
		{"the anonymous caller of a public frozen mirror", anonSub, same, false},
		{"a browser session that holds deploy", session(botSub), same, false},
		{"an endpoint that fills no cache", bearer(botSub), noFill, false},
	}
	for road, by := range fillRoads {
		for _, c := range cases {
			t.Run(road+": "+c.name, func(t *testing.T) {
				sub := c.then(by(c.sub))
				if d := e.Decide(t.Context(), sub, leftPad("frozen")); d.Outcome != Allow {
					t.Fatalf("the read is refused: %+v", d)
				}
				d := e.MayPopulateOn(t.Context(), idx, sub, leftPad("frozen"))
				if (d.Outcome == Allow) != c.fill || (!c.fill && d.Reason != ReasonPopulate) {
					t.Fatalf("fills %v: %+v", c.fill, d)
				}
				if c.name == "a token that holds read alone" && d.Missing != Deploy {
					t.Errorf("missing %q, want deploy", d.Missing)
				}
				if r, fill := e.MemberUsableOn(t.Context(), idx, sub, qr("frozen"), leftPad("all")); c.sub.Scope == nil && (!r || fill != c.fill) {
					t.Errorf("as a member of a virtual repository: read %v, fills %v, want %v", r, fill, c.fill)
				}
			})
		}
	}
	t.Run("the explanation says the same", func(t *testing.T) {
		o, err := NewOwnership(OwnershipOptions{Engine: e})
		if err != nil {
			t.Fatal(err)
		}
		for name, c := range map[string]struct {
			sub  Subject
			want string
		}{"deploy": {bearer(botSub), ResultAllow}, "read alone": {bearer(aliceSub), ResultDeny}} {
			x := explainOf(t, o, idx, c.sub, ExplainQuery{Repository: qr("frozen"), Package: "left-pad", Actions: []Action{Read}, Endpoint: "customers"}, nil)
			if s := stepOf(x, CheckPopulate, Read); s == nil || s.Result != c.want {
				t.Errorf("%s: %+v, want %s", name, s, c.want)
			}
		}
	})
	t.Run("the fixed subjects fill nothing anywhere", func(t *testing.T) {
		for _, sub := range []Subject{certSub("customers"), linkSub("customers", "frozen", "left-pad/-/left-pad-1.3.0.tgz"), {Kind: principal.KindSystem, Name: "vuln-scanner-trivy"}} {
			sub.CacheFill = true
			if d := e.MayPopulateOn(t.Context(), idx, sub, leftPad("frozen")); d.Outcome == Allow {
				t.Errorf("%s fills: %+v", sub.Kind, d)
			}
		}
	})
}

// TestR_AUTHZ_008_TheCeilingsStillDecideTheReadAndEveryAct: the populate check lifts no ceiling. What no rule exposes or a Bastion does not
// distribute is the read's refusal for a holder of deploy too, and an act of the client stays refused there (R-EP-013, R-AUTHZ-043).
func TestR_AUTHZ_008_TheCeilingsStillDecideTheReadAndEveryAct(t *testing.T) {
	f := fillFixture().repo("kept", "remote", "npm", `{"remote":{"cacheFillAction":"deploy"}}`)
	f.policy(policyDef{name: "kept", selectors: []string{"kept"}, entries: map[string][]string{idBot: {"read", "deploy"}}})
	e := newTestEngine(t, f, func(o *Options) { o.Ceiling = exposureCeiling() })
	idx, err := e.Begin(t.Context(), botSub)
	if err != nil {
		t.Fatal(err)
	}
	customers, bastion := fillRoads["customers"](bearer(adminSub)), fillRoads["a Bastion"](bearer(adminSub))
	for _, sub := range []Subject{customers, fillRoads["customers"](bearer(botSub))} {
		if d := e.MayPopulateOn(t.Context(), idx, sub, read("frozen", "right-pad", "right-pad/-/right-pad-1.0.0.tgz")); d.Outcome != DenyHidden || d.Reason != ReasonExposure {
			t.Errorf("%s: a package no rule exposes: %+v, want the read's refusal", sub.Name, d)
		}
	}
	for _, sub := range []Subject{bastion, fillRoads["a Bastion"](bearer(botSub))} {
		if d := e.MayPopulateOn(t.Context(), idx, sub, leftPad("kept")); d.Outcome != DenyHidden || d.Reason != ReasonDistribution {
			t.Errorf("%s: a remote the Bastion does not distribute: %+v, want the read's refusal", sub.Name, d)
		}
	}
	for _, a := range []Action{Deploy, Delete, Manage} {
		act := write("frozen", "left-pad", "left-pad/-/left-pad-1.3.0.tgz", a)
		if d := e.Decide(t.Context(), customers, act); d.Reason != ReasonEndpointReadOnly {
			t.Errorf("%s on an endpoint with rules: %+v, want %s", a, d, ReasonEndpointReadOnly)
		}
		if d := e.Decide(t.Context(), bastion, act); d.Reason != ReasonDistribution {
			t.Errorf("%s through a Bastion: %+v, want %s", a, d, ReasonDistribution)
		}
	}
}

// TestR_AUTHZ_008_OnlyThePopulateCheckAsksWithoutTheCeilings: withoutCeilings has one caller, populate, where the read of the same coordinate
// has passed both ceilings.
func TestR_AUTHZ_008_OnlyThePopulateCheckAsksWithoutTheCeilings(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	calls := map[string]int{}
	for _, name := range files {
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(string(src), ".withoutCeilings"+"("); n > 0 {
			calls[name] = n
		}
	}
	if len(calls) != 1 || calls["populate.go"] != 1 {
		t.Fatalf("calls of withoutCeilings: %v, want one, in populate.go", calls)
	}
}

// TestR_BAS_012_AHolderOfDeployReadsAFrozenMirrorInFullThroughABastion: the reach of a frozen mirror through a Bastion is full for a holder
// of deploy on all of it, for the repository and for a package, and partial for a reader.
func TestR_BAS_012_AHolderOfDeployReadsAFrozenMirrorInFullThroughABastion(t *testing.T) {
	e := newTestEngine(t, fillFixture(), func(o *Options) { o.Ceiling = exposureCeiling() })
	for name, c := range map[string]struct {
		sub  Subject
		want Reach
	}{"a holder of deploy": {bearer(botSub), ReachFull}, "a reader": {bearer(aliceSub), ReachPartial}} {
		t.Run(name, func(t *testing.T) {
			sub := fillRoads["a Bastion"](c.sub)
			idx, err := e.Begin(t.Context(), sub)
			if err != nil {
				t.Fatal(err)
			}
			got, err := e.ReachOn(t.Context(), idx, sub, qrs([]string{"frozen", "all"}))
			if err != nil {
				t.Fatal(err)
			}
			for _, k := range []string{"frozen", "all"} {
				if got[qr(k)].Reach != c.want {
					t.Errorf("%s: %s, want %s", k, got[qr(k)].Reach, c.want)
				}
			}
			pkgs, err := e.PackageReachOn(t.Context(), idx, sub, qr("frozen"), []string{"left-pad"})
			if err != nil || pkgs["left-pad"] != c.want {
				t.Errorf("left-pad: %v %v, want %s", pkgs["left-pad"], err, c.want)
			}
		})
	}
}
