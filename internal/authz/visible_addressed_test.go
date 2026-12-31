package authz

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/auth/scope"
)

// addressedFixture has two npm repositories and a virtual one over the first, with the rule of
// the endpoint customers on the virtual repository and none on its member: a listing through
// the virtual repository must decide its rows on the virtual repository's rule (Q-EP-11).
//
//	bot reads everything
func addressedFixture() *fixture {
	f := newFixture().
		repo("npm-a", "local", "npm", "").
		repo("npm-b", "local", "npm", "").
		repo("npm-v", "virtual", "npm", `{"virtual": {"members": ["npm-a"]}}`)
	f.policy(policyDef{name: "bot", selectors: []string{"@any"}, entries: map[string][]string{idBot: {"read"}}})
	f.exposure(ruleDef{endpoint: "customers", name: "acme-v", repo: "npm-v", dims: ruleDims{
		Packages: PatternLists{Include: []string{"@acme/*"}}, Versions: VersionLists{Range: ptr(">=2.0.0")},
	}})
	return f
}

// scopeOn is ReadScopeOn on a fresh index of the subject.
func scopeOn(t *testing.T, e *Engine, sub Subject, addressed string, keys ...string) ReadScope {
	t.Helper()
	idx, err := e.Begin(context.Background(), sub, append([]qname.Repo{qr("npm-v")}, qrs(keys)...)...)
	if err != nil {
		t.Fatal(err)
	}
	rs, err := e.ReadScopeOn(context.Background(), idx, sub, qr(addressed), qrs(keys))
	if err != nil {
		t.Fatal(err)
	}
	return rs
}

// TestR_AUTHZ_009_AListingThroughAVirtualRepositoryAppliesItsExposure: the rows of a member read
// for a virtual repository are exposed by the rule on the virtual repository, as its documents
// are (R-EP-012, Q-EP-11); the same rows listed on their own are decided on the member, which
// has no rule on that endpoint.
func TestR_AUTHZ_009_AListingThroughAVirtualRepositoryAppliesItsExposure(t *testing.T) {
	e := newTestEngine(t, addressedFixture(), func(o *Options) { o.Ceiling = exposureCeiling() })
	sub := onEP(botSub, "customers")
	through := scopeOn(t, e, sub, "npm-v", "npm-a")
	if got := through.Shape(qr("npm-a")); got != ReadRows {
		t.Fatalf("shape of the member through the virtual repository: %s", got)
	}
	for _, c := range []struct {
		pkg, version string
		want         bool
	}{
		{"@acme/sdk", "2.1.0", true},
		{"@acme/sdk", "1.9.0", false},
		{"@acme/sdk", "3.0.0-beta", false},
		{"other", "2.1.0", false},
	} {
		if got := through.MayRead(qr("npm-a"), c.pkg, c.version); got != c.want {
			t.Errorf("through npm-v: %s@%s = %v, want %v", c.pkg, c.version, got, c.want)
		}
	}
	direct := scopeOn(t, e, sub, "", "npm-a")
	if direct.MayRead(qr("npm-a"), "@acme/sdk", "2.1.0") {
		t.Error("a listing of the member on its own applies the rule of the virtual repository")
	}
}

// TestR_AUTHZ_009_AListingThroughAVirtualRepositoryLiftsATokenScopeThatNamesIt: a token scoped
// to the virtual repository by its key lists the member's rows through it (Q-AUTHZ-163) and
// not on their own.
func TestR_AUTHZ_009_AListingThroughAVirtualRepositoryLiftsATokenScopeThatNamesIt(t *testing.T) {
	e := newTestEngine(t, addressedFixture(), func(o *Options) { o.Ceiling = exposureCeiling() })
	sub := onEP(tokenScop(bearer(botSub), scope.Scope{Repositories: []scope.Grant{{Repositories: []string{"it/npm-v"}, Actions: []string{"read"}}}}), "default")
	through := scopeOn(t, e, sub, "npm-v", "npm-a")
	if through.Shape(qr("npm-a")) != ReadRows || !through.MayRead(qr("npm-a"), "left-pad", "1.0.0") {
		t.Fatalf("through npm-v: shape %s, read %v", through.Shape(qr("npm-a")), through.MayRead(qr("npm-a"), "left-pad", "1.0.0"))
	}
	if scopeOn(t, e, sub, "", "npm-a").MayRead(qr("npm-a"), "left-pad", "1.0.0") {
		t.Error("the scope on the virtual repository opened the member addressed on its own")
	}
}

// TestR_AUTHZ_009_ARepositoryTheAddressedOneDoesNotReachIsNotListed: a key that is not the
// addressed repository and not a member it resolves through is no read the client asked for.
func TestR_AUTHZ_009_ARepositoryTheAddressedOneDoesNotReachIsNotListed(t *testing.T) {
	e := newTestEngine(t, addressedFixture(), func(o *Options) { o.Ceiling = exposureCeiling() })
	sub := onEP(botSub, "default")
	for _, addressed := range []string{"npm-v", "npm-a", "ghost"} {
		rs := scopeOn(t, e, sub, addressed, "npm-b")
		if rs.Shape(qr("npm-b")) != ReadNone || rs.MayRead(qr("npm-b"), "left-pad", "1.0.0") {
			t.Errorf("addressed %s: npm-b is %s, read %v", addressed, rs.Shape(qr("npm-b")), rs.MayRead(qr("npm-b"), "left-pad", "1.0.0"))
		}
	}
	if rs := scopeOn(t, e, sub, "npm-b", "npm-b"); rs.Shape(qr("npm-b")) != ReadAll {
		t.Errorf("the addressed repository itself: %s", rs.Shape(qr("npm-b")))
	}
}

// TestR_AUTHZ_009_AReadScopeThroughAVirtualRepositoryAgreesWithTheDecisionPoint: MayRead through
// the virtual repository is the decision of DecideOn for the coordinate whose Addressed is the
// virtual repository, and the shape never promises more or less.
func TestR_AUTHZ_009_AReadScopeThroughAVirtualRepositoryAgreesWithTheDecisionPoint(t *testing.T) {
	e := newTestEngine(t, addressedFixture(), func(o *Options) { o.Ceiling = exposureCeiling() })
	subjects := map[string]Subject{
		"bot": botSub, "carol": carolSub, "admin": adminSub,
		"scoped to the virtual repository": tokenScop(bearer(botSub), scope.Scope{Repositories: []scope.Grant{{Repositories: []string{"it/npm-v"}, Actions: []string{"read"}}}}),
		"scoped to the member":             tokenScop(bearer(botSub), scope.Scope{Repositories: []scope.Grant{{Repositories: []string{"it/npm-a"}, Actions: []string{"read"}}}}),
	}
	checked := 0
	for name, base := range subjects {
		for _, ep := range []string{"", "default", "customers"} {
			sub := onEP(base, ep)
			ctx := context.Background()
			idx, err := e.Begin(ctx, sub, qr("npm-a"), qr("npm-v"))
			if err != nil {
				t.Fatal(err)
			}
			rs, err := e.ReadScopeOn(ctx, idx, sub, qr("npm-v"), []qname.Repo{qr("npm-a")})
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range []string{"@acme/sdk", "left-pad"} {
				for _, v := range []string{"", "1.9.0", "2.1.0", "3.0.0-beta"} {
					c := Coordinate{Repository: qr("npm-a"), Package: p, Version: v, Kind: KindMetadata, Actions: []Action{Read}, Addressed: qr("npm-v")}
					decided := e.DecideOn(ctx, idx, sub, c).Outcome == Allow
					if got := rs.MayRead(qr("npm-a"), p, v); got != decided {
						t.Errorf("%s on %q reads npm-a %s@%s through npm-v: MayRead %v, DecideOn %v", name, ep, p, v, got, decided)
					}
					switch rs.Shape(qr("npm-a")) {
					case ReadAll:
						if !decided {
							t.Errorf("%s on %q: ReadAll and %s@%s is refused", name, ep, p, v)
						}
					case ReadNone:
						if decided {
							t.Errorf("%s on %q: ReadNone and %s@%s is allowed", name, ep, p, v)
						}
					}
					checked++
				}
			}
		}
	}
	if checked == 0 {
		t.Fatal("nothing was checked")
	}
}

// TestR_EP_018_AnAnswerNamesTheHolderOrTheAddressedRepository: the name an answer uses for a repository a read was served from. Unit,
// microseconds.
func TestR_EP_018_AnAnswerNamesTheHolderOrTheAddressedRepository(t *testing.T) {
	front, holder := qr("npm-v"), qr("npm-a")
	for _, c := range []struct {
		rules           bool
		addressed, want qname.Repo
	}{{false, front, holder}, {true, front, front}, {true, holder, holder}, {true, qname.Repo{}, holder}, {false, qname.Repo{}, holder}} {
		if got := (Subject{ExposureRules: c.rules}).Shown(c.addressed, holder); got != c.want {
			t.Errorf("rules %v, addressed %q: %s, want %s", c.rules, c.addressed, got, c.want)
		}
	}
}

// TestR_EP_018_ARepositoryWithoutARuleIsReadByNoListing: on an endpoint with exposure rules a listing reads nothing of a repository that
// no enabled rule is on, so no answer counts it among what its caller reads: a member on its own, and a
// repository whose one rule is disabled. Unit, microseconds.
func TestR_EP_018_ARepositoryWithoutARuleIsReadByNoListing(t *testing.T) {
	f := addressedFixture()
	f.exposure(ruleDef{endpoint: "customers", name: "off", repo: "npm-b", disabled: true})
	e := newTestEngine(t, f, func(o *Options) { o.Ceiling = exposureCeiling() })
	onRules, onAll := scopeOn(t, e, onEP(botSub, "customers"), "", "npm-a", "npm-b"), scopeOn(t, e, onEP(botSub, "default"), "", "npm-a", "npm-b")
	for _, repo := range []string{"npm-a", "npm-b"} {
		if onRules.Shape(qr(repo)) != ReadNone || onAll.Shape(qr(repo)) != ReadAll {
			t.Errorf("%s: %s with rules and %s without", repo, onRules.Shape(qr(repo)), onAll.Shape(qr(repo)))
		}
	}
}

// TestR_EP_018_AHolderIsToldOnlyWhereARuleIsOnIt: an answer to a read through a virtual repository may name the member that holds the file
// (Engine.TellsHolder, ExposureView.TellsHolder) where an enabled rule of the endpoint is on the member, whatever the rule admits, and in
// mode all; a disabled rule, one of another endpoint and none tell nothing, a read of the member itself always names it, and a decision
// point without the rules of the endpoint tells nothing. The view the format contract's kit builds without an index agrees. Fakes,
// no data, milliseconds.
func TestR_EP_018_AHolderIsToldOnlyWhereARuleIsOnIt(t *testing.T) {
	dims := ruleDims{Packages: PatternLists{Include: []string{"@other/*"}}}
	for _, c := range []struct {
		name, endpoint string
		rule           *ruleDef
		told           bool
	}{
		{"no rule on the member", "customers", nil, false},
		{"a rule", "customers", &ruleDef{endpoint: "customers", name: "a", repo: "npm-a", dims: dims}, true},
		{"a disabled rule", "customers", &ruleDef{endpoint: "customers", name: "a", repo: "npm-a", dims: dims, disabled: true}, false},
		{"a rule of another endpoint", "customers", &ruleDef{endpoint: "resellers", name: "a", repo: "npm-a", dims: dims}, false},
		{"mode all", "partners", nil, true},
	} {
		f := addressedFixture()
		if c.rule != nil {
			f.exposure(*c.rule)
		}
		ceiling := exposureCeiling()
		e := newTestEngine(t, f, func(o *Options) { o.Ceiling = ceiling })
		sub := onEP(botSub, c.endpoint)
		sub.ExposureRules = c.endpoint == "customers"
		idx, err := e.Begin(t.Context(), sub, qrs([]string{"npm-v", "npm-a", "npm-b"})...)
		if err != nil {
			t.Fatal(err)
		}
		if got := e.TellsHolder(idx, sub, qr("npm-v"), qr("npm-a")); got != c.told {
			t.Errorf("%s: the member is told through the virtual repository: %v, want %v", c.name, got, c.told)
		}
		if !e.TellsHolder(idx, sub, qr("npm-a"), qr("npm-a")) || !e.TellsHolder(idx, sub, qname.Repo{}, qr("npm-a")) {
			t.Errorf("%s: a read of the member itself does not name it", c.name)
		}
		if !sub.ExposureRules {
			continue
		}
		if e.TellsHolder(idx, sub, qr("npm-v"), qr("ghost")) || newTestEngine(t, f, nil).TellsHolder(idx, sub, qr("npm-v"), qr("npm-a")) {
			t.Errorf("%s: a repository nobody knows, or a decision point without the endpoint's rules, tells a holder", c.name)
		}
		v := ceiling.View(idx, c.endpoint, qr("npm-v"))
		kit, err := NewRepositoryExposure(testRegistry(), ExposedRepository{
			Name: qr("npm-v"), Class: "virtual", Format: "npm", Members: []ExposedRepository{{Name: qr("npm-a"), Class: "local", Format: "npm", Ruled: c.told}},
		}, []ExposureRuleInput{{Name: "acme-v", Enabled: true, Packages: PatternLists{Include: []string{"@acme/*"}}}})
		if err != nil {
			t.Fatal(err)
		}
		for from, v := range map[string]*ExposureView{"the index": v, "the kit": kit.View()} {
			if v.ForMember(qr("npm-a")).TellsHolder() != c.told || !v.TellsHolder() || v.ForMember(qr("ghost")).TellsHolder() {
				t.Errorf("%s: the view of %s: member %v, itself %v", c.name, from, v.ForMember(qr("npm-a")).TellsHolder(), v.TellsHolder())
			}
		}
	}
	if (&ExposureView{}).TellsHolder() || (*ExposureView)(nil).TellsHolder() {
		t.Error("a view that exposes nothing tells a holder")
	}
}
