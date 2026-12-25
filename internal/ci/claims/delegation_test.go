package claims_test

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/ci/reason"
)

// The bounds of a delegation over the mappings of its tier (R-CI-023): pure, no database, microseconds.

func delegationRoles() claims.Roles {
	r := gitlabRoles()
	r.TenantID = claims.ClaimRef{"namespace_id"}
	return r
}

// teamA is the delegation of the acceptance criterion: GitLab project 4242, repository web/npm-team-a, read and deploy.
func teamA() claims.Bounds {
	ttl := int64(1800)
	return claims.Bounds{
		RepositoryIDs: []string{"4242"}, Repositories: []string{"web/npm-team-a", "web/npm-shared-*"},
		Actions: []claims.Action{claims.Read, claims.Deploy}, MaxTTLSeconds: &ttl,
	}
}

func grantOn(repo string, actions ...claims.Action) claims.Spec {
	return claims.Spec{Inline: []claims.InlineGrant{{
		Repositories: []string{repo}, Packages: &claims.PatternSet{Include: []string{"*"}}, Actions: actions,
	}}}
}

func pointersOf(v []*claims.Error) []string {
	out := make([]string, 0, len(v))
	for _, e := range v {
		if e.Reason != reason.OutsideDelegation {
			panic("a violation of another reason: " + string(e.Reason))
		}
		out = append(out, e.Pointer)
	}
	return out
}

func TestR_CI_023_AMappingWithinItsDelegationPasses(t *testing.T) {
	ttl := int64(900)
	for name, match := range map[string]string{
		"an equals leaf on the repository ID": `{"all": [{"claim": "project_id", "equals": "4242"}, {"claim": "ref_protected", "equals": true}]}`,
		"an in leaf, the root leaf":           `{"claim": "project_id", "in": ["4242"]}`,
	} {
		t.Run(name, func(t *testing.T) {
			v := claims.CheckDelegated(delegationRoles(), teamA(), parse(t, match), grantOn("web/npm-team-a", claims.Deploy), &ttl)
			if len(v) > 0 {
				t.Fatalf("refused %v", pointersOf(v))
			}
		})
	}
	t.Run("a repository the delegation's pattern covers", func(t *testing.T) {
		if v := claims.CheckDelegated(delegationRoles(), teamA(), parse(t, `{"claim": "project_id", "equals": "4242"}`), grantOn("web/npm-shared-ui", claims.Read), &ttl); len(v) > 0 {
			t.Fatalf("refused %v", pointersOf(v))
		}
	})
	t.Run("a tenant ID of a delegation that names tenants", func(t *testing.T) {
		b := teamA()
		b.RepositoryIDs, b.TenantIDs = nil, []string{"4711"}
		if v := claims.CheckDelegated(delegationRoles(), b, parse(t, `{"claim": "namespace_id", "equals": "4711"}`), grantOn("web/npm-team-a", claims.Read), &ttl); len(v) > 0 {
			t.Fatalf("refused %v", pointersOf(v))
		}
	})
}

func TestR_CI_023_WhatLeavesTheDelegationIsRefusedAtItsMember(t *testing.T) {
	ttl := int64(900)
	pinned := `{"claim": "project_id", "equals": "4242"}`
	for _, tc := range []struct {
		name   string
		match  string
		grants claims.Spec
		ttl    *int64
		want   []string
	}{
		{"a pin on another project (5000)", `{"claim": "project_id", "equals": "5000"}`, grantOn("web/npm-team-a", claims.Deploy), &ttl, []string{"/match"}},
		{"an in leaf that adds another project", `{"claim": "project_id", "in": ["4242", "5000"]}`, grantOn("web/npm-team-a", claims.Read), &ttl, []string{"/match"}},
		{"a pin that ignores case is compared with more than the delegation's IDs", `{"claim": "project_id", "in": ["4242"], "ignoreCase": true}`, grantOn("web/npm-team-a", claims.Read), &ttl, []string{"/match"}},
		{"a pin under any does not confine", `{"any": [{"claim": "project_id", "equals": "4242"}, {"claim": "ref", "equals": "main"}]}`, grantOn("web/npm-team-a", claims.Read), &ttl, []string{"/match"}},
		{"a tenant the delegation does not name", `{"claim": "namespace_id", "equals": "4711"}`, grantOn("web/npm-team-a", claims.Read), &ttl, []string{"/match"}},
		{"a grant on web/npm-internal", pinned, grantOn("web/npm-internal", claims.Deploy), &ttl, []string{"/grants/inline/0/repositories/0"}},
		{"a pattern wider than the delegation's", pinned, grantOn("web/npm-*", claims.Read), &ttl, []string{"/grants/inline/0/repositories/0"}},
		{"a template, unknown until the exchange", pinned, grantOn("web/npm-{{ project_path | slug }}", claims.Read), &ttl, []string{"/grants/inline/0/repositories/0"}},
		{"an action the delegation does not allow", pinned, grantOn("web/npm-team-a", claims.Read, claims.Delete), &ttl, []string{"/grants/inline/0/actions/1"}},
		{"a policy and a group", pinned, claims.Spec{Policies: []string{"ci-read"}, Groups: []string{"admins"}}, &ttl, []string{"/grants/policies", "/grants/groups"}},
		{"a longer lifetime", pinned, grantOn("web/npm-team-a", claims.Read), ptr(3600), []string{"/maxTtlSeconds"}},
		{"no lifetime under a delegation that bounds it", pinned, grantOn("web/npm-team-a", claims.Read), nil, []string{"/maxTtlSeconds"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := pointersOf(claims.CheckDelegated(delegationRoles(), teamA(), parse(t, tc.match), tc.grants, tc.ttl))
			if !slices.Equal(got, tc.want) {
				t.Fatalf("refused at %v, want %v", got, tc.want)
			}
		})
	}
}

func ptr(v int64) *int64 { return &v }

func TestR_CI_023_ADelegationChangeThatOnlyWidensIsKnownAsOne(t *testing.T) {
	before := teamA()
	wider := teamA()
	wider.RepositoryIDs = append(wider.RepositoryIDs, "4243")
	wider.Actions = append(wider.Actions, claims.Annotate)
	wider.MaxTTLSeconds = nil
	if !claims.BoundsWiden(before, wider) {
		t.Error("adding an ID and an action and lifting the lifetime bound does not count as widening")
	}
	for name, change := range map[string]func(*claims.Bounds){
		"an ID removed":      func(b *claims.Bounds) { b.RepositoryIDs = nil; b.TenantIDs = []string{"4711"} },
		"a selector removed": func(b *claims.Bounds) { b.Repositories = b.Repositories[:1] },
		"an action removed":  func(b *claims.Bounds) { b.Actions = []claims.Action{claims.Read} },
		"a shorter lifetime": func(b *claims.Bounds) { b.MaxTTLSeconds = ptr(600) },
	} {
		after := teamA()
		change(&after)
		if claims.BoundsWiden(before, after) {
			t.Errorf("%s counts as widening", name)
		}
	}
	unbounded := teamA()
	unbounded.MaxTTLSeconds = nil
	if claims.BoundsWiden(unbounded, teamA()) {
		t.Error("a lifetime bound where none was counts as widening")
	}
}

func TestR_CI_023_ABundleOfADelegationsTierGrantsInlineOnly(t *testing.T) {
	f := claims.Frozen{
		Version: claims.FrozenVersion, Issuer: "gitlab-acme", IssuerID: "i-1", Mappings: []string{"ci:gitlab-acme/delegation:d-1/team-a"},
		MappingIDs:    []string{"m-1"},
		Contributions: []claims.FrozenMapping{{Ref: "ci:gitlab-acme/delegation:d-1/team-a", ID: "m-1", Tier: "delegation:d-1", GrantVersion: 1}},
	}
	if err := f.Check(); err != nil {
		t.Fatalf("a delegation's contribution is refused: %v", err)
	}
	f.Contributions[0].Groups = []string{"g-1"}
	if f.Check() == nil {
		t.Error("a delegation's contribution that lists groups is accepted")
	}
	f.Contributions[0].Groups, f.Contributions[0].Tier = nil, "delegation:"
	if f.Check() == nil {
		t.Error("a delegation tier without an ID is accepted")
	}
}
