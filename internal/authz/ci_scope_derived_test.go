package authz

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/ci/claims"
)

// The exchange's scope questions on the grants derived from the job's subject (R-CI-024, Q-CI-108): a contribution's claim
// groups and its active service accounts, with the accounts' groups and an account's actions on its own repository, count like
// its listed groups; DerivedReadOnly and the contribution's cap keep them to read; an account the exchange did not read as
// active gives nothing. The fixture is ci_test.go's with: sa-ci-bot (read, deploy, manage on npm-loose), its group
// group-developers (read, deploy on npm-shop), the repository account sa-web-npm-ci of npm-internal (read, deploy) and the
// claim group group-platform-admins (read, deploy on npm-web). Milliseconds, no data beyond the snapshot.
func TestR_CI_024_TheExchangeScopeCountsTheDerivedPrincipals(t *testing.T) {
	f := ciFixture().
		accountGrant("npm-internal", idRepoBot, "it/npm-internal/ci", "read", "deploy")
	f.policy(policyDef{name: "bot-loose", selectors: []string{"npm-loose"}, entries: map[string][]string{idBot: {"read", "deploy", "manage"}}})
	f.policy(policyDef{name: "devs-shop", selectors: []string{"npm-shop"}, entries: map[string][]string{idDevs: {"read", "deploy"}}})
	f.policy(policyDef{name: "ops-web", selectors: []string{"npm-web"}, entries: map[string][]string{idOps: {"read", "deploy"}}})
	e := newTestEngine(t, f, nil)
	if _, err := e.Begin(t.Context(), aliceSub); err != nil {
		t.Fatal(err)
	}
	derived := func(readOnly bool, accounts ...string) claims.FrozenMapping {
		m := systemTier("gitlab-internal/none", nil)
		m.ServiceAccounts, m.ClaimGroups, m.DerivedReadOnly = accounts, []string{idOps}, readOnly
		return m
	}
	active := map[string][]string{idBot: {idDevs}, idRepoBot: nil}
	repos := []string{"it/npm-loose", "shop/npm-shop", "it/npm-internal", "web/npm-web"}

	t.Run("R-CI-024 the accounts, their groups, a repository's account and the claim groups hold read and deploy", func(t *testing.T) {
		s := e.CIScopeOf(frozenOf("101", derived(false, idBot, idRepoBot)), active)
		items := s.PolicyItems()
		for _, r := range repos {
			if !s.Held(claims.Deploy, r) || !slices.Contains(items, "deploy:"+r) || !slices.Contains(items, "read:"+r) {
				t.Errorf("deploy on %s: held %v, items %v", r, s.Held(claims.Deploy, r), items)
			}
		}
		if slices.Contains(items, "manage:it/npm-loose") {
			t.Errorf("an account's manage reached the items %v", items)
		}
	})
	t.Run("R-CI-024 DerivedReadOnly keeps every derived principal to read", func(t *testing.T) {
		s := e.CIScopeOf(frozenOf("101", derived(true, idBot, idRepoBot)), active)
		for _, r := range repos {
			if s.Held(claims.Deploy, r) || !s.Held(claims.Read, r) {
				t.Errorf("%s under DerivedReadOnly: deploy %v, read %v", r, s.Held(claims.Deploy, r), s.Held(claims.Read, r))
			}
		}
		if items := s.PolicyItems(); slices.ContainsFunc(items, func(it string) bool { return it[:5] != "read:" }) {
			t.Errorf("items under DerivedReadOnly %v", items)
		}
	})
	t.Run("R-CI-012 the contribution's cap read bounds the derived principals too", func(t *testing.T) {
		s := e.CIScopeOf(frozenOf("101", capped(derived(false, idBot, idRepoBot))), active)
		if s.Held(claims.Deploy, "it/npm-loose") || s.Held(claims.Deploy, "it/npm-internal") || !s.Held(claims.Read, "it/npm-loose") {
			t.Error("the cap read does not bound the accounts")
		}
	})
	t.Run("R-CI-024 an account the exchange did not read as active gives nothing", func(t *testing.T) {
		s := e.CIScopeOf(frozenOf("101", derived(false, idBot, idRepoBot)), map[string][]string{})
		for _, r := range []string{"it/npm-loose", "shop/npm-shop", "it/npm-internal"} {
			if s.Held(claims.Read, r) {
				t.Errorf("an inactive account reads %s", r)
			}
		}
		if !s.Held(claims.Deploy, "web/npm-web") {
			t.Error("the claim group lost its grant with the accounts")
		}
	})
}
