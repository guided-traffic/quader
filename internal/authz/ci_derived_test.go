package authz

import (
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/ci/claims"
)

// The grants derived from the job's subject at use time (ci-federation.md R-CI-024): the triggering user bounds each contribution
// it is frozen for with that user's own decision (Q-AUTHZ-421, Q-AUTHZ-422), the levels and the read shape keep the bound
// (Q-AUTHZ-423, Q-AUTHZ-424), and the service accounts and claim groups add their live grants under DerivedReadOnly. The fixture is
// ci_test.go's with: bob deploys to npm-internal, carol is an administrator, alice reads npm-loose through her group; the account
// sa-ci-bot is an administrator and reads and deploys npm-shop; npm-public is public and npm-inside internal. Milliseconds, no data
// beyond the snapshot.

// derivedFixture is ciFixture with the principals and repositories of the derived grants' tests.
func derivedFixture() *fixture {
	f := ciFixture().
		repo("npm-public", "local", "npm", `{"local":{"packageOwnership":"off"}}`).
		repo("npm-inside", "local", "npm", `{"local":{"packageOwnership":"off"}}`).
		levels("npm-public", "public", "public").
		levels("npm-inside", "internal", "internal").
		bind(RoleAdmin, idCarol).
		bind(RoleAdmin, idBot)
	f.policy(policyDef{name: "bob-deploy", selectors: []string{"npm-internal"}, entries: map[string][]string{idBob: {"read", "deploy"}}})
	f.policy(policyDef{name: "bot-shop", selectors: []string{"npm-shop"}, entries: map[string][]string{idBot: {"read", "deploy"}}})
	f.policy(policyDef{name: "ops-web", selectors: []string{"npm-web"}, entries: map[string][]string{idOps: {"read", "deploy"}}})
	return f
}

// boundTo is a system contribution with inline grants on every repository, bound to the user with the ID.
func boundTo(name, user string, acts ...claims.Action) claims.FrozenMapping {
	m := systemTier(name, nil, inline([]string{"*/*"}, []string{"*"}, claims.OwnershipNone, acts...))
	if user != "" {
		m.TriggeringUser = &user
	}
	return m
}

// withPrincipals is the CI subject of the bundle with the principals the stage read.
func withPrincipals(f *claims.Frozen, ps ...CIPrincipal) Subject {
	s := ciSubject(f)
	s.CIPrincipals = ps
	return s
}

func active(id string, kind principal.Kind, groups ...string) CIPrincipal {
	p := CIPrincipal{ID: id, Kind: kind, Name: id, Active: true}
	for _, g := range groups {
		p.Groups = append(p.Groups, principal.GroupRef{ID: g, Name: g})
	}
	return p
}

func TestR_CI_024_TheTriggeringUserBoundsEachContributionItIsFrozenFor(t *testing.T) {
	e := newTestEngine(t, derivedFixture(), nil)
	idx, err := e.Begin(t.Context(), aliceSub)
	if err != nil {
		t.Fatal(err)
	}
	deploy := publish("npm-internal", "left-pad")
	decide := func(s Subject, c Coordinate) Decision { return e.evaluate(idx, s, c) }

	t.Run("R-CI-024 a user without deploy keeps the job from publishing, one with it lets it", func(t *testing.T) {
		alice := withPrincipals(frozenOf("101", boundTo("gitlab-internal/bound", idAlice, claims.Read, claims.Deploy)), active(idAlice, principal.KindUser, idDevs, idWeb))
		if d := decide(alice, deploy); d.Outcome == Allow || d.Reason != ReasonTriggeringUser {
			t.Errorf("alice's job: %+v, want deny.triggering-user", d)
		}
		bob := withPrincipals(frozenOf("101", boundTo("gitlab-internal/bound", idBob, claims.Read, claims.Deploy)), active(idBob, principal.KindUser, idDevs))
		if d := decide(bob, deploy); d.Outcome != Allow || !slices.Contains(d.Sources, "ci-inline:gitlab-internal/bound#0") {
			t.Errorf("bob's job: %+v, want allowed by the inline grant", d)
		}
	})
	t.Run("R-CI-024 an administrator's job gets exactly the mapping's grant", func(t *testing.T) {
		carol := withPrincipals(frozenOf("101", boundTo("gitlab-internal/bound", idCarol, claims.Read)), active(idCarol, principal.KindUser))
		if !ciAllows(e, idx, carol, npmRead("npm-internal", "left-pad")) {
			t.Error("the mapping's read is lost")
		}
		if d := decide(carol, deploy); d.Outcome == Allow || d.Reason != ReasonNoGrant {
			t.Errorf("the administrator's own deploy reached the token: %+v", d)
		}
		if e.HoldsOn(idx, carol, string(RepositoriesRead)) {
			t.Error("the administrator's capability reached the token")
		}
	})
	t.Run("R-CI-024 the bound narrows only its own contribution", func(t *testing.T) {
		mixed := withPrincipals(frozenOf("101",
			boundTo("gitlab-internal/bound", idAlice, claims.Read, claims.Deploy),
			systemTier("gitlab-internal/reads", nil, inline([]string{"it/npm-internal"}, []string{"*"}, claims.OwnershipNone, claims.Read))),
			active(idAlice, principal.KindUser))
		if !ciAllows(e, idx, mixed, npmRead("npm-internal", "left-pad")) {
			t.Error("the unbound contribution's read is lost")
		}
		if d := decide(mixed, deploy); d.Reason != ReasonTriggeringUser {
			t.Errorf("deploy %+v, want deny.triggering-user", d)
		}
	})
	t.Run("R-CI-024 a user disabled since, or one the stage did not find, allows nothing", func(t *testing.T) {
		f := frozenOf("101", boundTo("gitlab-internal/bound", idBob, claims.Read, claims.Deploy))
		disabled := active(idBob, principal.KindUser)
		disabled.Active = false
		for name, s := range map[string]Subject{"disabled": withPrincipals(f, disabled), "unknown": withPrincipals(f)} {
			if ciAllows(e, idx, s, deploy) || ciAllows(e, idx, s, npmRead("npm-internal", "left-pad")) {
				t.Errorf("the %s user's job acts", name)
			}
		}
	})
	t.Run("R-CI-024 a public read is never bound, an internal one only while a bound user is internal", func(t *testing.T) {
		f := frozenOf("101", boundTo("gitlab-internal/bound", idAlice, claims.Read))
		alice := active(idAlice, principal.KindUser)
		external := alice
		external.External = true
		in, out := withPrincipals(f, alice), withPrincipals(f, external)
		if !ciAllows(e, idx, out, npmRead("npm-public", "x")) {
			t.Error("a public read was bound")
		}
		if !in.Internal() || !ciAllows(e, idx, in, npmRead("npm-inside", "x")) {
			t.Error("a job bound to an internal user does not read the internal level")
		}
		if out.Internal() || ciAllows(e, idx, out, npmRead("npm-inside", "x")) {
			t.Error("a job bound to an external user reads the internal level")
		}
		unbound := withPrincipals(frozenOf("101", boundTo("gitlab-internal/bound", idAlice, claims.Read),
			systemTier("gitlab-internal/reads", nil, inline([]string{"it/npm-loose"}, nil, claims.OwnershipNone, claims.Read))), external)
		if !unbound.Internal() {
			t.Error("an unbound contribution no longer makes the token internal")
		}
	})
	t.Run("R-CI-024 a contribution past its own expiry makes no token internal", func(t *testing.T) {
		external := active(idAlice, principal.KindUser)
		external.External = true
		reads := func(ends time.Duration) (bool, bool) {
			short := systemTier("gitlab-internal/reads", nil, inline([]string{"it/npm-loose"}, nil, claims.OwnershipNone, claims.Read))
			short.ExpiresAt = ptr(time.Now().Add(ends))
			s := withPrincipals(frozenOf("101", boundTo("gitlab-internal/bound", idAlice, claims.Read), short), external)
			return s.Internal(), ciAllows(e, idx, s, npmRead("npm-inside", "x"))
		}
		if internal, allowed := reads(time.Hour); !internal || !allowed {
			t.Errorf("before its end: internal %v, the internal level read %v, want both", internal, allowed)
		}
		if internal, allowed := reads(-time.Minute); internal || allowed {
			t.Errorf("after its end: internal %v, the internal level read %v, want neither", internal, allowed)
		}
	})
	t.Run("R-CI-024 a bound contribution takes no fast path and the user is no owner", func(t *testing.T) {
		s := withPrincipals(frozenOf("101", boundTo("gitlab-internal/bound", idBob, claims.Read, claims.Deploy)), active(idBob, principal.KindUser))
		g := idx.CIGrants(s)
		r := idx.repo(qr("npm-internal"))
		if any, every := e.ciReadShape(g, idx, r); !any || every {
			t.Errorf("read shape: any %v, every %v; want rows decided one by one", any, every)
		}
		if e.ciActsEverywhere(g, idx, r, Deploy) || !e.ciReadsByPath(g, idx, r) {
			t.Error("a bound contribution took a fast path")
		}
		if ids, _ := g.ciIdentities(); slices.Contains(ids, idBob) {
			t.Errorf("the triggering user is an owner identity: %v", ids)
		}
	})
}

func TestR_CI_024_ServiceAccountsAndClaimGroupsAddTheirLiveGrants(t *testing.T) {
	e := newTestEngine(t, derivedFixture().accountGrant("npm-internal", idRepoBot, "it/npm-internal/ci", "read", "deploy"), nil)
	idx, err := e.Begin(t.Context(), aliceSub)
	if err != nil {
		t.Fatal(err)
	}
	derived := func(readOnly bool) *claims.Frozen {
		m := systemTier("gitlab-internal/derived", nil)
		m.ServiceAccounts, m.ClaimGroups, m.DerivedReadOnly = []string{idBot, idRepoBot}, []string{idOps}, readOnly
		return frozenOf("101", m)
	}
	accounts := []CIPrincipal{active(idBot, principal.KindServiceAccount), active(idRepoBot, principal.KindServiceAccount)}

	t.Run("R-CI-024 the accounts, a repository's account and the claim groups publish, and an admin account gives no capability", func(t *testing.T) {
		s := withPrincipals(derived(false), accounts...)
		for _, repo := range []string{"npm-shop", "npm-internal", "npm-web"} {
			if !ciAllows(e, idx, s, publish(repo, "left-pad")) {
				t.Errorf("deploy on %s refused: %+v", repo, e.evaluate(idx, s, publish(repo, "left-pad")))
			}
		}
		if e.HoldsOn(idx, s, string(RepositoriesRead)) {
			t.Error("the administrator account's capability reached the token")
		}
		w := e.ciWriteOf(idx.CIGrants(s), idx, idx.repo(qr("npm-internal")), publish("npm-internal", "left-pad"))
		if !slices.Contains(w.principals, idRepoBot) {
			t.Errorf("the repository's account is no owner of its publish: %v", w.principals)
		}
	})
	t.Run("R-CI-024 DerivedReadOnly keeps them to read", func(t *testing.T) {
		s := withPrincipals(derived(true), accounts...)
		for _, repo := range []string{"npm-shop", "npm-internal", "npm-web"} {
			if ciAllows(e, idx, s, publish(repo, "left-pad")) || !ciAllows(e, idx, s, npmRead(repo, "left-pad")) {
				t.Errorf("%s under DerivedReadOnly", repo)
			}
		}
	})
	t.Run("R-CI-024 a disabled account gives nothing, the claim group keeps its grant", func(t *testing.T) {
		off := accounts[0]
		off.Active = false
		s := withPrincipals(derived(false), off)
		if ciAllows(e, idx, s, npmRead("npm-shop", "left-pad")) || ciAllows(e, idx, s, npmRead("npm-internal", "left-pad")) {
			t.Error("an account the stage read as disabled, or did not find, gives its grant")
		}
		if !ciAllows(e, idx, s, publish("npm-web", "left-pad")) {
			t.Error("the claim group lost its grant")
		}
	})
}
