package claims_test

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/ci/reason"
)

// The model and the save rules of the grant kinds derived from the job's subject (R-CI-024, Q-CI-99 to Q-CI-103) and the
// `value` source of R-CI-014. Every test is pure: no I/O, microseconds, claims of a few bytes.

const gitlabIssuer = "https://gitlab.example.com"

// pinnedWrite is a condition that pins the project and requires a protected ref: the write rules pass.
const pinnedWrite = `{"all": [{"claim": "project_id", "equals": "4242"}, {"claim": "ref_protected", "equals": true}, {"claim": "pipeline_source", "equals": "push"}]}`

// derivedIssuer is a private GitLab issuer whose `iss` is gitlabIssuer.
func derivedIssuer() claims.IssuerFacts {
	f := privateIssuer()
	f.Issuer = gitlabIssuer
	return f
}

// loginIssuers knows the login provider "gitlab" of the CI issuer and "corp" of another issuer.
func loginIssuers(provider string) (string, bool) {
	switch provider {
	case "gitlab":
		return gitlabIssuer, true
	case "corp":
		return "https://login.example.com/realms/acme", true
	}
	return "", false
}

func claimGroups() *claims.ClaimGroups {
	return &claims.ClaimGroups{Claim: "groups_direct", Template: "gitlab-{{ value | slug }}", Allowed: []string{"gitlab-*"}}
}

func derivedInput(t testing.TB, match string, g claims.Spec) claims.SaveInput {
	t.Helper()
	in := input(t, match, g)
	in.LoginIssuer = loginIssuers
	return in
}

// R-CI-024: the wire form of the three members decodes into the model, and a save carries the resolved ifUnknown; a
// triggering user grants nothing, so a spec of it alone is empty_grant.
func TestR_CI_024_TheDerivedGrantKindsDecodeAndCheck(t *testing.T) {
	var g claims.Spec
	if err := json.Unmarshal([]byte(`{"serviceAccounts": ["deploy-bot", "web/publisher"],
		"groupsFromClaim": {"claim": "groups_direct", "template": "gitlab-{{ value | slug }}", "allowed": ["gitlab-*"]},
		"triggeringUser": {"loginProvider": "gitlab"}}`), &g); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(g.ServiceAccounts, []string{"deploy-bot", "web/publisher"}) || g.GroupsFromClaim == nil ||
		g.GroupsFromClaim.Claim != "groups_direct" || g.TriggeringUser == nil || g.TriggeringUser.LoginProvider != "gitlab" {
		t.Fatalf("decoded %+v", g)
	}
	checked, _, err := check(t, derivedIssuer(), derivedInput(t, pinnedWrite, g))
	if err != nil {
		t.Fatal(err)
	}
	if tu := checked.Grants.TriggeringUser; tu == nil || tu.IfUnknown != claims.IfUnknownDeny {
		t.Fatalf("the saved triggering user %+v, want ifUnknown deny", tu)
	}
	if !slices.Equal(checked.Grants.ServiceAccounts, g.ServiceAccounts) || checked.Grants.GroupsFromClaim.Template != g.GroupsFromClaim.Template {
		t.Fatalf("checked %+v", checked.Grants)
	}
	refused(t, derivedIssuer(), derivedInput(t, pinnedWrite, claims.Spec{TriggeringUser: g.TriggeringUser}), reason.EmptyGrant, "/grants")
	if _, _, err := check(t, derivedIssuer(), derivedInput(t, pinnedWrite, claims.Spec{ServiceAccounts: g.ServiceAccounts})); err != nil {
		t.Fatalf("service accounts alone grant: %v", err)
	}
	// Q-CI-101: at most MaxServiceAccounts service accounts.
	many := make([]string, claims.MaxServiceAccounts+1)
	for i := range many {
		many[i] = "bot-" + strconv.Itoa(i)
	}
	if _, _, err := check(t, derivedIssuer(), derivedInput(t, pinnedWrite, claims.Spec{ServiceAccounts: many[1:]})); err != nil {
		t.Fatalf("%d service accounts refused: %v", claims.MaxServiceAccounts, err)
	}
	refused(t, derivedIssuer(), derivedInput(t, pinnedWrite, claims.Spec{ServiceAccounts: many}), reason.InvalidValue, "/grants/serviceAccounts")
}

// Q-CI-99: service accounts and claim groups only in the system tier, the triggering user in every tier but the every-job
// one; a refusal is derived_grant_not_allowed_in_tier at the member. Each row fails when its tier's rule is removed.
func TestR_CI_024_TheTiersOfTheDerivedGrantKinds(t *testing.T) {
	tiers := map[string]func() (claims.IssuerFacts, string){
		"system":     func() (claims.IssuerFacts, string) { return derivedIssuer(), pinnedWrite },
		"project":    func() (claims.IssuerFacts, string) { f := derivedIssuer(); f.Project = "web"; return f, pinnedWrite },
		"delegation": func() (claims.IssuerFacts, string) { f := derivedIssuer(); f.Delegation = true; return f, pinnedWrite },
		"every-job": func() (claims.IssuerFacts, string) {
			f := derivedIssuer()
			f.EveryJob = true
			return f, `{"everyJob": true}`
		},
	}
	kinds := map[string]func(*claims.Spec){
		"serviceAccounts": func(g *claims.Spec) { g.ServiceAccounts = []string{"deploy-bot"} },
		"groupsFromClaim": func(g *claims.Spec) { g.GroupsFromClaim = claimGroups() },
		"triggeringUser":  func(g *claims.Spec) { g.TriggeringUser = &claims.TriggeringUser{LoginProvider: "gitlab"} },
	}
	allowed := map[string][]string{
		"serviceAccounts": {"system"},
		"groupsFromClaim": {"system"},
		"triggeringUser":  {"system", "project", "delegation"},
	}
	for kind, set := range kinds {
		for tier, facts := range tiers {
			t.Run(kind+" in the "+tier+" tier", func(t *testing.T) {
				f, match := facts()
				g := claims.Spec{Policies: []string{"ci-read"}}
				set(&g)
				in := derivedInput(t, match, g)
				in.PolicyActions = []claims.Action{claims.Read}
				if slices.Contains(allowed[kind], tier) {
					if _, _, err := check(t, f, in); err != nil {
						t.Fatalf("refused: %v", err)
					}
					return
				}
				refused(t, f, in, reason.DerivedGrantNotAllowedInTier, "/grants/"+kind)
			})
		}
	}
}

// R-CI-024's criterion and Q-CI-103: the login provider of a triggering user is configured (unknown_login_provider) and has
// the CI issuer's issuer (login_provider_issuer_mismatch); ifUnknown is deny or mapping_only.
func TestR_CI_024_ATriggeringUserNeedsALoginProviderOfTheCIIssuer(t *testing.T) {
	with := func(tu claims.TriggeringUser) claims.SaveInput {
		return derivedInput(t, pinnedWrite, claims.Spec{Inline: []claims.InlineGrant{npmPublish()}, TriggeringUser: &tu})
	}
	const ptr = "/grants/triggeringUser"
	refused(t, derivedIssuer(), with(claims.TriggeringUser{LoginProvider: "corp"}), reason.LoginProviderIssuerMismatch, ptr+"/loginProvider")
	refused(t, derivedIssuer(), with(claims.TriggeringUser{LoginProvider: "keycloak"}), reason.UnknownLoginProvider, ptr+"/loginProvider")
	refused(t, derivedIssuer(), with(claims.TriggeringUser{}), reason.UnknownLoginProvider, ptr+"/loginProvider")
	refused(t, derivedIssuer(), with(claims.TriggeringUser{LoginProvider: "gitlab", IfUnknown: "allow"}), reason.InvalidValue, ptr+"/ifUnknown")
	noLookup := with(claims.TriggeringUser{LoginProvider: "gitlab"})
	noLookup.LoginIssuer = nil
	refused(t, derivedIssuer(), noLookup, reason.UnknownLoginProvider, ptr+"/loginProvider")
	checked, _, err := check(t, derivedIssuer(), with(claims.TriggeringUser{LoginProvider: "gitlab", IfUnknown: claims.IfUnknownMappingOnly}))
	if err != nil || checked.Grants.TriggeringUser.IfUnknown != claims.IfUnknownMappingOnly {
		t.Fatalf("mapping_only: %+v %v", checked.Grants.TriggeringUser, err)
	}
}

// R-CI-024's criterion and Q-CI-102: groups_from_claim is refused on a public issuer; its claim is a top-level name, its
// template parses and substitutes `value`, and allowed holds 1 to 256 valid globs, each with a literal character.
func TestR_CI_024_TheRulesOfGroupsFromAClaim(t *testing.T) {
	const ptr = "/grants/groupsFromClaim"
	with := func(f func(*claims.ClaimGroups)) claims.SaveInput {
		cg := claimGroups()
		f(cg)
		return derivedInput(t, pinnedWrite, claims.Spec{GroupsFromClaim: cg})
	}
	public := publicIssuer()
	public.Issuer = "https://gitlab.com"
	refused(t, public, with(func(*claims.ClaimGroups) {}), reason.ClaimGroupsOnPublicIssuer, ptr)
	for _, tc := range []struct {
		name    string
		change  func(*claims.ClaimGroups)
		want    reason.Reason
		pointer string
	}{
		{"no allowed glob", func(g *claims.ClaimGroups) { g.Allowed = nil }, reason.InvalidValue, ptr + "/allowed"},
		{"a bare star", func(g *claims.ClaimGroups) { g.Allowed = []string{"gitlab-*", "*"} }, reason.ClaimGroupsAllowedUnanchored, ptr + "/allowed/1"},
		{"wildcards only", func(g *claims.ClaimGroups) { g.Allowed = []string{"?*"} }, reason.ClaimGroupsAllowedUnanchored, ptr + "/allowed/0"},
		{"an invalid glob", func(g *claims.ClaimGroups) { g.Allowed = []string{"gitlab-**"} }, reason.InvalidPattern, ptr + "/allowed/0"},
		{"a template without value", func(g *claims.ClaimGroups) { g.Template = "gitlab-{{ namespace_path | slug }}" }, reason.TemplateInvalid, ptr + "/template"},
		{"a template that does not parse", func(g *claims.ClaimGroups) { g.Template = "gitlab-{{ value | upper }}" }, reason.TemplateInvalid, ptr + "/template"},
		{"a claim path", func(g *claims.ClaimGroups) { g.Claim = "groups.direct" }, reason.InvalidValue, ptr + "/claim"},
	} {
		t.Run(tc.name, func(t *testing.T) { refused(t, derivedIssuer(), with(tc.change), tc.want, tc.pointer) })
	}
	if _, _, err := check(t, derivedIssuer(), with(func(g *claims.ClaimGroups) { g.Allowed = []string{`\*`, "ci-?"} })); err != nil {
		t.Fatalf("an escaped character and a literal beside ? anchor: %v", err)
	}
}

// Q-CI-100: service accounts and claim groups write only where the mapping could write through a group, so a mapping that
// fails a write rule as if it wrote is saved with derived_grants_read_only; a pinned and protected one, one without those
// kinds and one with a triggering user alone are saved without it. The test fails when the warning or the rule is removed.
func TestR_CI_024_DerivedGrantsWriteOnlyWhereTheMappingCould(t *testing.T) {
	readsInline := claims.InlineGrant{Repositories: []string{"web/npm-all"}, Packages: &claims.PatternSet{Include: []string{"*"}}, Actions: []claims.Action{claims.Read}}
	unprotected := `{"all": [{"claim": "project_id", "equals": "4242"}, {"claim": "pipeline_source", "equals": "push"}]}`
	unpinned := `{"all": [{"claim": "project_path", "glob": "acme/**"}, {"claim": "ref_protected", "equals": true}]}`
	for _, tc := range []struct {
		name  string
		match string
		g     claims.Spec
		want  bool
		rule  reason.Reason
	}{
		{"accounts, unprotected", unprotected, claims.Spec{ServiceAccounts: []string{"deploy-bot"}}, true, reason.UnprotectedWrite},
		{"claim groups, unpinned", unpinned, claims.Spec{GroupsFromClaim: claimGroups()}, true, reason.UnpinnedWrite},
		{"accounts, pinned and protected", pinnedWrite, claims.Spec{ServiceAccounts: []string{"deploy-bot"}}, false, ""},
		{"no derived kind, unprotected", unprotected, claims.Spec{Inline: []claims.InlineGrant{readsInline}}, false, ""},
		{"a triggering user alone, unprotected", unprotected, claims.Spec{Inline: []claims.InlineGrant{readsInline}, TriggeringUser: &claims.TriggeringUser{LoginProvider: "gitlab"}}, false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := derivedInput(t, tc.match, tc.g)
			_, warnings, err := check(t, derivedIssuer(), in)
			if err != nil {
				t.Fatal(err)
			}
			if got := slices.Contains(codes(warnings), string(reason.WarnDerivedGrantsReadOnly)); got != tc.want {
				t.Fatalf("derived_grants_read_only = %v, want %v (%v)", got, tc.want, codes(warnings))
			}
			err = claims.DerivedWriteRule(derivedIssuer(), in)
			if tc.rule == "" {
				if err != nil && tc.g.Derived() {
					t.Fatalf("DerivedWriteRule = %v", err)
				}
				return
			}
			if r, _ := reasonOf(t, err); r != tc.rule {
				t.Fatalf("DerivedWriteRule = %v, want %s", err, tc.rule)
			}
		})
	}
	allowed := derivedInput(t, unprotected, claims.Spec{ServiceAccounts: []string{"deploy-bot"}})
	allowed.Options.AllowUnprotectedRefs = true
	if err := claims.DerivedWriteRule(derivedIssuer(), allowed); err != nil {
		t.Fatalf("allowUnprotectedRefs is the mapping's opt-in for its derived grants too: %v", err)
	}
}

// R-CI-010's unguarded_template_claim covers the claim of groups_from_claim, never the `value` of its template: the claim
// warns until a top-level present: true guards it.
func TestR_CI_024_AnUnguardedGroupsClaimWarns(t *testing.T) {
	g := claims.Spec{GroupsFromClaim: claimGroups()}
	_, warnings, err := check(t, derivedIssuer(), derivedInput(t, pinnedWrite, g))
	if err != nil {
		t.Fatal(err)
	}
	var at []string
	for _, w := range warnings {
		if w.Code == reason.WarnUnguardedTemplateClaim {
			at = append(at, w.Pointer+" "+strings.Join(w.Names, ","))
		}
	}
	if !slices.Equal(at, []string{"/grants/groupsFromClaim/claim groups_direct"}) {
		t.Fatalf("unguarded_template_claim at %v", at)
	}
	guarded := strings.Replace(pinnedWrite, `{"claim": "project_id"`, `{"claim": "groups_direct", "present": true}, {"claim": "project_id"`, 1)
	_, warnings, err = check(t, derivedIssuer(), derivedInput(t, guarded, g))
	if err != nil || slices.Contains(codes(warnings), string(reason.WarnUnguardedTemplateClaim)) {
		t.Fatalf("guarded: %v %v", codes(warnings), err)
	}
}

// R-CI-014's criterion: with groups_from_claim on the claim groups, an array ["a", "b"] renders two names, the string "a,b"
// one value, which slug turns into a-b; another type, an element that is no string, a missing claim and more than 256
// elements are render errors. Nothing is escaped in the groups context. R-CI-024's criterion: allowed ["gitlab-*"] and a
// claim value admins add no group.
func TestR_CI_014_ValueRendersEachElementOfAGroupsClaim(t *testing.T) {
	slugged := claims.ClaimGroups{Claim: "groups", Template: "{{ value | slug }}", Allowed: []string{"gitlab-*"}}
	render := func(g claims.ClaimGroups, v any) ([]string, error) {
		return g.Render(claims.Claims{"groups": v, "project_id": "4242"})
	}
	if got, err := render(slugged, []any{"a", "b"}); err != nil || !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("an array: %v %v", got, err)
	}
	if got, err := render(slugged, "a,b"); err != nil || !slices.Equal(got, []string{"a-b"}) {
		t.Fatalf("a string: %v %v", got, err)
	}
	plain := slugged
	plain.Template = "{{ value }}-{{ project_id }}"
	if got, err := render(plain, []any{"a*b"}); err != nil || !slices.Equal(got, []string{"a*b-4242"}) {
		t.Fatalf("the groups context escapes nothing and reads the other claims: %v %v", got, err)
	}
	many := make([]any, claims.MaxClaimGroupElements+1)
	for i := range many {
		many[i] = "g" + strconv.Itoa(i)
	}
	for name, v := range map[string]any{
		"a number": json.Number("7"), "an object": map[string]any{"a": "b"}, "a number element": []any{"a", json.Number("7")},
		"null": nil, "257 elements": many, "an element whose slug is empty": []any{"a", "--"},
	} {
		if _, err := render(slugged, v); err == nil {
			t.Errorf("%s rendered", name)
		} else if r, _ := reasonOf(t, err); r != reason.GrantRenderFailed {
			t.Errorf("%s: %v, want grant_render_failed", name, err)
		}
	}
	if _, err := slugged.Render(claims.Claims{}); err == nil {
		t.Error("a missing claim rendered")
	}
	if got, err := render(slugged, many[:claims.MaxClaimGroupElements]); err != nil || len(got) != claims.MaxClaimGroupElements {
		t.Fatalf("256 elements: %d %v", len(got), err)
	}
	asIs := claims.ClaimGroups{Claim: "groups", Template: "{{ value }}", Allowed: []string{"gitlab-*"}}
	names, err := render(asIs, []any{"admins", "gitlab-web"})
	if err != nil {
		t.Fatal(err)
	}
	if asIs.Allows(names[0]) || !asIs.Allows(names[1]) || asIs.Allows("gitlab") || asIs.Allows("xgitlab-web") {
		t.Fatalf("allowed gitlab-* admits %v", slices.DeleteFunc(slices.Clone(names), func(n string) bool { return !asIs.Allows(n) }))
	}
}

// R-CI-024 and Q-CI-99: the bundle of version 5 carries the triggering user, the service accounts, the claim groups and the
// read cap per contribution through a round trip, and Check holds the tier table and the bound of 64 claim groups.
func TestR_CI_024_TheBundleCarriesTheDerivedPrincipals(t *testing.T) {
	user := "0b5c6f7e-0000-4000-8000-0000000000u1"
	sys := mapping("ci:gitlab-com/acme", "m-1", "system", nil)
	sys.TriggeringUser, sys.ServiceAccounts, sys.ClaimGroups, sys.DerivedReadOnly = &user, []string{"sa-1"}, []string{"g-1", "g-2"}, true
	proj := mapping("ci:gitlab-com/web/publish", "m-2", "project:web", &claims.FrozenProject{Key: "web", ID: "p-7"})
	proj.TriggeringUser = &user
	f := frozenOf(t, sys, proj)
	raw, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	back, err := claims.DecodeFrozen(raw)
	if err != nil {
		t.Fatal(err)
	}
	got := back.Contributions[0]
	if got.TriggeringUser == nil || *got.TriggeringUser != user || !slices.Equal(got.ServiceAccounts, []string{"sa-1"}) ||
		!slices.Equal(got.ClaimGroups, []string{"g-1", "g-2"}) || !got.DerivedReadOnly || back.Contributions[1].TriggeringUser == nil {
		t.Fatalf("round trip %+v", back.Contributions)
	}
	tooMany := make([]string, claims.MaxFrozenClaimGroups+1)
	for i := range tooMany {
		tooMany[i] = "g-" + strconv.Itoa(i)
	}
	empty := ""
	for name, change := range map[string]func(*claims.FrozenMapping, *claims.FrozenMapping){
		"service accounts in a project tier": func(_, p *claims.FrozenMapping) { p.ServiceAccounts = []string{"sa-1"} },
		"claim groups in a project tier":     func(_, p *claims.FrozenMapping) { p.ClaimGroups = []string{"g-1"} },
		"a read cap in a delegation's tier": func(_, p *claims.FrozenMapping) {
			p.Tier, p.Project, p.Ref, p.DerivedReadOnly = "delegation:d-1", nil, "ci:gitlab-com/delegation:d-1/x", true
		},
		"a triggering user in the every-job tier": func(s, _ *claims.FrozenMapping) {
			s.Tier, s.ServiceAccounts, s.ClaimGroups, s.DerivedReadOnly = claims.TierEveryJob, nil, nil, false
		},
		"65 claim groups":          func(s, _ *claims.FrozenMapping) { s.ClaimGroups = tooMany },
		"an empty triggering user": func(s, _ *claims.FrozenMapping) { s.TriggeringUser = &empty },
	} {
		s, p := sys, proj
		change(&s, &p)
		bad := frozenOf(t, s, p)
		if err := bad.Check(); err == nil {
			t.Errorf("%s passed Check", name)
		}
	}
	del := mapping("ci:gitlab-com/delegation:d-1/x", "m-3", "delegation:d-1", nil)
	del.TriggeringUser = &user
	if err := frozenOf(t, del).Check(); err != nil {
		t.Fatalf("a triggering user in a delegation's tier: %v", err)
	}
}

// R-CI-024 and Q-CI-106: what the exchange resolved passes Freeze and a request's scope (NarrowFrozen) unchanged, so the
// bundle the token carries holds the user, the accounts, the claim groups and their read cap.
func TestR_CI_024_FreezeAndTheScopeKeepWhatTheExchangeResolved(t *testing.T) {
	user := "0b5c6f7e-0000-4000-8000-0000000000u1"
	m := mapping("ci:gitlab-com/acme", "m-1", "system", nil)
	m.TriggeringUser, m.ServiceAccounts, m.ClaimGroups, m.DerivedReadOnly = &user, []string{"sa-1"}, []string{"g-1"}, true
	read := claims.InlineGrant{Repositories: []string{"it/npm"}, Packages: &claims.PatternSet{Include: []string{"*"}}, Actions: []claims.Action{claims.Read}}
	frozen := claims.Freeze(m, claims.Rendered{Inline: []claims.InlineGrant{read}})
	f := frozenOf(t, frozen)
	narrowed, err := claims.NarrowFrozen(f, []claims.ScopeItem{{Action: claims.Read, Selector: "it/npm"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, got := range []claims.FrozenMapping{frozen, narrowed.Contributions[0]} {
		if got.TriggeringUser == nil || *got.TriggeringUser != user || !slices.Equal(got.ServiceAccounts, []string{"sa-1"}) ||
			!slices.Equal(got.ClaimGroups, []string{"g-1"}) || !got.DerivedReadOnly {
			t.Fatalf("lost what the exchange resolved: %+v", got)
		}
	}
}
