package authz

import (
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// provisioningTier is a contribution of the provisioning tier at grant version 1 that administers p.
func provisioningTier(name string, p claims.Provisioning, inline ...claims.InlineGrant) claims.FrozenMapping {
	return claims.FrozenMapping{
		Ref: "ci:" + name, ID: "m-" + name, Tier: claims.TierProvisioning, Inline: inline, GrantVersion: 1, Provisioning: &p,
	}
}

// R-CI-040, Q-AUTHZ-445: a CI token exercises the bundle of a provisioning token while its scope holds admin and one of its
// provisioning contributions counts, and nothing of it otherwise; the bundle never holds what administers content,
// credentials, roles, security settings, the audit, usage or the triage of findings. What a narrowed choice administers is
// the union of its live contributions' projects, the bound the API's gate applies.
func TestR_CI_040_TheBundleHoldsWithinItsProjects(t *testing.T) {
	f := ciFixture()
	// The index holds the choices deploy and web as active at grant version 1; gone was deleted before the index was built.
	f.s.CIMappings = []q.CiMappingsActiveRow{
		{ID: "m-gitlab-internal/acme", GrantVersion: 1},
		{ID: "m-gitlab-internal/deploy", GrantVersion: 1},
		{ID: "m-gitlab-internal/web", GrantVersion: 1},
	}
	e := newTestEngine(t, f, nil)
	idx, err := e.Begin(t.Context(), aliceSub)
	if err != nil {
		t.Fatal(err)
	}
	all := provisioningTier("gitlab-internal/deploy", claims.Provisioning{All: true})
	web := provisioningTier("gitlab-internal/web", claims.Provisioning{Projects: []string{"web", "team-*"}})
	gone := provisioningTier("gitlab-internal/gone", claims.Provisioning{All: true})
	sys := systemTier("gitlab-internal/acme", nil, inline([]string{"it/npm-internal"}, []string{"*"}, "", claims.Read))
	at := func(admin bool, ms ...claims.FrozenMapping) Subject {
		b := frozenOf("101", ms...)
		b.AuthzEpoch = idx.Epoch()
		sub := ciSubject(b)
		sub.Scope = &scope.Scope{Admin: admin}
		return sub
	}
	holds := func(sub Subject) []Capability {
		var out []Capability
		for _, c := range Capabilities() {
			if e.HoldsOn(idx, sub, string(c)) {
				out = append(out, c)
			}
		}
		return out
	}
	bundle := ProvisioningCapabilities()

	t.Run("with admin and a live choice the token holds the bundle", func(t *testing.T) {
		if got := holds(at(true, all, sys)); !slices.Equal(got, bundle) {
			t.Errorf("held %v, want the bundle %v", got, bundle)
		}
	})
	t.Run("never what the bundle leaves out", func(t *testing.T) {
		for _, c := range []Capability{ContentBypass, ContentMetadataRead, TokensRead, TokensRevoke, RolesWrite, SecuritySettingsWrite, AuditRead, UsageRead, VulnerabilitiesTriage} {
			if slices.Contains(bundle, c) {
				t.Errorf("the bundle holds %s", c)
			}
		}
	})
	for _, tc := range []struct {
		name string
		sub  Subject
	}{
		{"without admin in the scope the choice gives nothing", at(false, all, sys)},
		{"without a provisioning contribution admin gives nothing", at(true, sys)},
		{"the contribution of a deleted choice gives nothing", at(true, gone, sys)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := holds(tc.sub); len(got) != 0 {
				t.Errorf("held %v", got)
			}
		})
	}
	t.Run("an expired contribution gives nothing", func(t *testing.T) {
		past := time.Now().Add(-time.Second)
		ended := all
		ended.ExpiresAt = &past
		if got := holds(at(true, ended, sys)); len(got) != 0 {
			t.Errorf("held %v", got)
		}
	})
	t.Run("a narrowed choice administers its projects only", func(t *testing.T) {
		p, ok := idx.provisioned(at(true, web, sys), time.Now())
		if !ok {
			t.Fatal("the narrowed choice does not count")
		}
		for project, want := range map[string]bool{"web": true, "team-a": true, "shop": false, "": false} {
			if p.Covers(project) != want {
				t.Errorf("covers %q = %v, want %v", project, !want, want)
			}
		}
	})
	t.Run("a live choice for all widens a narrowed one, a deleted one does not", func(t *testing.T) {
		if p, _ := idx.provisioned(at(true, web, all), time.Now()); !p.Covers("shop") || !p.Covers("") {
			t.Error("the union with a choice for all does not cover every project")
		}
		if p, _ := idx.provisioned(at(true, web, gone), time.Now()); p.Covers("shop") {
			t.Error("a deleted choice for all still widens the bound")
		}
	})
}
