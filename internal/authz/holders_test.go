package authz

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/repository"
)

// holdersFixture: npm-internal (project it) with ownership enforced. team-web holds read and deploy on @acme/** through a policy,
// developers (idDevs) read and deploy on every name but @acme/secret, bob read alone through a policy narrowed to @tools/*, carol is
// a Maintainer of the project, the repository's own account deploys, platform-admins hold admin. npm-other is another repository of
// the project, which only the role reaches.
func holdersFixture() *fixture {
	return newFixture().
		repo("npm-internal", "local", "npm", `{"local":{"packageOwnership":"enforce"}}`).
		repo("npm-other", "local", "npm", "").
		policy(policyDef{name: "team-web-publish", selectors: []string{"npm-internal"}, pkgInc: []string{"@acme/**"}, entries: map[string][]string{idWeb: {"read", "deploy"}}}).
		policy(policyDef{name: "devs", selectors: []string{"npm-internal"}, pkgExc: []string{"@acme/secret"}, entries: map[string][]string{idDevs: {"read", "deploy"}}}).
		policy(policyDef{name: "bob-tools", selectors: []string{"npm-internal"}, pkgInc: []string{"@tools/*"}, entries: map[string][]string{idBob: {"read"}}}).
		member("project-it", idCarol, "maintainer").
		accountGrant("npm-internal", idRepoBot, "it/npm-internal/ci", "read", "deploy").
		bind(RoleAdmin, idOps)
}

func holderOf(hs []Holder, id string) *Holder {
	for i := range hs {
		if hs[i].PrincipalID == id {
			return &hs[i]
		}
	}
	return nil
}

// TestR_AUTHZ_024_TheHoldersOfACoordinate: the effective read lists every principal that holds actions on a package, with the
// actions and the sources (a policy, a role, the repository's account, a system role, a CI inline grant), leaves out a principal
// whose patterns miss the package, and marks a CI grant that renders from a job's claims conditional. On a namespace it says
// whether each principal's actions reach every name of it. Unit tier, an index fixture, no data, < 100 ms.
func TestR_AUTHZ_024_TheHoldersOfACoordinate(t *testing.T) {
	e := newTestEngine(t, holdersFixture(), nil)
	idx := e.Index()
	mappings := []CIMappingGrants{
		{PrincipalID: idMapAcm, Inline: []claims.InlineGrant{
			{Repositories: []string{"it/npm-internal"}, Packages: &claims.PatternSet{Include: []string{"@acme/*"}}, Actions: []claims.Action{claims.Read, claims.Deploy}},
			{Repositories: []string{"it/{{ project_path }}"}, Packages: &claims.PatternSet{Include: []string{"@acme/*"}}, Actions: []claims.Action{claims.Deploy}},
			{Repositories: []string{"it/npm-other"}, Actions: []claims.Action{claims.Deploy}},
		}},
		{PrincipalID: "ci-other-project", ProjectID: "project-shop", ProjectKey: "shop", Inline: []claims.InlineGrant{
			{Repositories: []string{"*"}, Actions: []claims.Action{claims.Deploy}},
		}},
	}

	t.Run("a package: every source that reaches it, none that misses it", func(t *testing.T) {
		hs, ok := e.HoldersOn(idx, HoldersQuery{Repository: qr("npm-internal"), Package: "@acme/ui"}, mappings)
		if !ok {
			t.Fatal("the repository is unknown")
		}
		want := map[string]struct {
			actions ActionSet
			kind    HolderSourceKind
		}{
			idWeb:     {SetOf(Read, Deploy), HolderPolicy},
			idDevs:    {SetOf(Read, Deploy), HolderPolicy},
			idCarol:   {ProjectRoleMaintainer.Actions(), HolderRole},
			idRepoBot: {SetOf(Read, Deploy), HolderAccount},
			idOps:     {everyAction, HolderSystemRole},
			idMapAcm:  {SetOf(Read, Deploy), HolderCIInline},
		}
		if len(hs) != len(want) {
			t.Fatalf("holders %+v", hs)
		}
		for id, w := range want {
			h := holderOf(hs, id)
			if h == nil || h.Actions != w.actions || !slices.ContainsFunc(h.Sources, func(s HolderSource) bool { return s.Kind == w.kind }) {
				t.Fatalf("%s: %+v", id, h)
			}
		}
		if h := holderOf(hs, idOps); !h.Bypass || h.Sources[0].SystemRole != RoleAdmin {
			t.Fatalf("admin %+v", h)
		}
		if h := holderOf(hs, idCarol); h.Sources[0].Project != "it" || h.Sources[0].Role != "maintainer" {
			t.Fatalf("role %+v", h.Sources)
		}
		if h := holderOf(hs, idWeb); h.Sources[0].Policy != "team-web-publish" || h.Sources[0].Project != "" {
			t.Fatalf("policy %+v", h.Sources)
		}
		ci := holderOf(hs, idMapAcm)
		if !ci.Conditional || !ci.Binds || len(ci.Sources) != 2 || ci.Sources[0].Template != nil || ci.Sources[1].Ordinal != 1 ||
			!slices.Contains(ci.Sources[1].Template, "it/{{ project_path }}") {
			t.Fatalf("CI mapping %+v", ci)
		}
	})

	t.Run("a mapping binds only where a grant with ownership bind_project gives deploy", func(t *testing.T) {
		grant := func(a claims.Action, own claims.Ownership) CIMappingGrants {
			return CIMappingGrants{PrincipalID: idMapAcm, Inline: []claims.InlineGrant{{Repositories: []string{"it/npm-internal"}, Actions: []claims.Action{a}, Ownership: own}}}
		}
		for want, ms := range map[bool][]CIMappingGrants{
			true:  {grant(claims.Deploy, ""), grant(claims.Deploy, claims.OwnershipBindProject)},
			false: {grant(claims.Deploy, claims.OwnershipNone), grant(claims.Delete, claims.OwnershipBindProject)},
		} {
			for _, m := range ms {
				hs, _ := e.HoldersOn(idx, HoldersQuery{Repository: qr("npm-internal"), Package: "@acme/ui"}, []CIMappingGrants{m})
				if h := holderOf(hs, idMapAcm); h == nil || h.Binds != want {
					t.Errorf("%+v: %+v, want binds %v", m.Inline[0], h, want)
				}
			}
		}
	})

	t.Run("an exclude and a narrower include leave the principal out", func(t *testing.T) {
		hs, _ := e.HoldersOn(idx, HoldersQuery{Repository: qr("npm-internal"), Package: "@acme/secret"}, nil)
		if holderOf(hs, idDevs) != nil || holderOf(hs, idBob) != nil || holderOf(hs, idWeb) == nil {
			t.Fatalf("holders %+v", hs)
		}
	})

	t.Run("a namespace: all where every action reaches every name, some where a pattern narrows inside it", func(t *testing.T) {
		hs, _ := e.HoldersOn(idx, HoldersQuery{Repository: qr("npm-internal"), Namespace: "@acme/"}, mappings)
		for id, covers := range map[string]string{
			idWeb: repository.CoversAll, idDevs: repository.CoversSome, idCarol: repository.CoversAll, idOps: repository.CoversAll,
			idMapAcm: repository.CoversAll,
		} {
			if h := holderOf(hs, id); h == nil || h.Covers != covers {
				t.Fatalf("%s: %+v", id, h)
			}
		}
		if holderOf(hs, idBob) != nil {
			t.Fatal("a grant narrowed to another scope reaches no name of the namespace")
		}
	})

	t.Run("the repository itself: every grant of it, a CI mapping of another project none", func(t *testing.T) {
		hs, _ := e.HoldersOn(idx, HoldersQuery{Repository: qr("npm-other")}, mappings)
		if len(hs) != 3 || holderOf(hs, idCarol) == nil || holderOf(hs, idOps) == nil || holderOf(hs, idMapAcm) == nil {
			t.Fatalf("holders %+v", hs)
		}
		if _, ok := e.HoldersOn(idx, HoldersQuery{Repository: qr("npm-missing")}, nil); ok {
			t.Fatal("a repository the index does not hold has holders")
		}
	})
}

// TestR_AUTHZ_024_ThePublishVerdict: each holder's verdict applies R-AUTHZ-018 and the reservation in judge's order. Unit tier, no
// data, < 10 ms.
func TestR_AUTHZ_024_ThePublishVerdict(t *testing.T) {
	deploy := Holder{PrincipalID: idAlice, Actions: SetOf(Read, Deploy)}
	team := Owner{principalID: idWeb}
	for _, c := range []struct {
		name     string
		h        Holder
		own      EffectiveOwnership
		inGroups map[string]bool
		want     string
	}{
		{"bypass", Holder{Bypass: true, Actions: everyAction}, EffectiveOwnership{Checked: true, Owners: []Owner{team}}, nil, PublishBypass},
		{"no deploy", Holder{Actions: SetOf(Read)}, EffectiveOwnership{}, nil, PublishNone},
		{"manage", Holder{Actions: SetOf(Deploy, Manage)}, EffectiveOwnership{Checked: true, Owners: []Owner{team}}, nil, PublishManage},
		{"not checked", deploy, EffectiveOwnership{}, nil, PublishFree},
		{"owner directly", Holder{PrincipalID: idWeb, Actions: SetOf(Deploy)}, EffectiveOwnership{Checked: true, Owners: []Owner{team}}, nil, PublishOwner},
		{"owner through a group", deploy, EffectiveOwnership{Checked: true, Owners: []Owner{team}}, map[string]bool{idWeb: true}, PublishOwner},
		{"other owners", deploy, EffectiveOwnership{Checked: true, Owners: []Owner{team}}, nil, PublishNotOwner},
		{"claimed without owners", deploy, EffectiveOwnership{Checked: true, State: StateClaimed}, nil, PublishNotOwner},
		{"versions without a claim", deploy, EffectiveOwnership{Checked: true, State: StateUnclaimed, Versions: true}, nil, PublishNotOwner},
		{"reservation of the group", deploy, EffectiveOwnership{Checked: true, State: StateUnclaimed, Reservation: &EffectiveReservation{Owners: []Owner{team}}}, map[string]bool{idWeb: true}, PublishOwner},
		{"reservation of others", deploy, EffectiveOwnership{Checked: true, State: StateReleased, Reservation: &EffectiveReservation{Owners: []Owner{team}}}, nil, PublishNotOwner},
		{"reservation without owners", deploy, EffectiveOwnership{Checked: true, Reservation: &EffectiveReservation{}}, nil, PublishNotOwner},
		{"free", deploy, EffectiveOwnership{Checked: true, State: StateReleased}, nil, PublishFree},
		{"owners withheld", deploy, EffectiveOwnership{Checked: true, State: StateClaimed, withheld: true}, nil, ""},
		{"owners withheld, manage", Holder{Actions: SetOf(Deploy, Manage)}, EffectiveOwnership{Checked: true, State: StateClaimed, withheld: true}, nil, PublishManage},
	} {
		if got, ids := publishVerdict(c.h, c.own, c.inGroups, nil); got != c.want || ids != nil {
			t.Errorf("%s: %s %v, want %s", c.name, got, ids, c.want)
		}
	}
}

// TestR_AUTHZ_024_AMappingOwnsThroughItsCIProjects: a CI mapping with deploy is an owner through the CI projects among the deciding owners
// that its issuer and its condition admit, and the verdict names them (Q-AUTHZ-17000). Unit tier, milliseconds.
func TestR_AUTHZ_024_AMappingOwnsThroughItsCIProjects(t *testing.T) {
	mapping := Holder{PrincipalID: idAlice, Actions: SetOf(Read, Deploy)}
	project := func(issuer, id string) Owner {
		return Owner{Owner: "ci:" + issuer + ":repo:" + id, ciIssuerID: issuer, ciRepositoryID: id}
	}
	named := func(owners ...Owner) EffectiveOwnership {
		return EffectiveOwnership{Checked: true, State: StateClaimed, Versions: true, Owners: owners}
	}
	from := func(cond string) *jobOrigin {
		match, err := claims.ParseCondition([]byte(cond))
		if err != nil {
			t.Fatal(err)
		}
		return &jobOrigin{issuerID: "lab", project: claims.ClaimRef{"project_id"}, match: match}
	}
	group := from(`{"claim": "namespace_id", "equals": "7"}`)
	bound := Holder{PrincipalID: idAlice, Actions: SetOf(Read, Deploy), Binds: true}
	unchecked := func(own EffectiveOwnership) EffectiveOwnership {
		own.Checked = false
		return own
	}
	for _, c := range []struct {
		name   string
		h      Holder
		own    EffectiveOwnership
		origin *jobOrigin
		want   string
		ids    []string
	}{
		{"a condition on the group", mapping, named(project("lab", "101")), group, PublishOwner, []string{"ci:lab:repo:101"}},
		{"pinned to the owner", mapping, named(project("lab", "101")), from(`{"claim": "project_id", "equals": "101"}`), PublishOwner, []string{"ci:lab:repo:101"}},
		{"pinned to another project", mapping, named(project("lab", "101")), from(`{"claim": "project_id", "equals": "202"}`), PublishNotOwner, nil},
		{"two owning projects, one admitted", mapping, named(project("lab", "101"), project("lab", "202")), from(`{"claim": "project_id", "in": ["202", "303"]}`), PublishOwner, []string{"ci:lab:repo:202"}},
		{"another issuer's project", mapping, named(project("hub", "101")), group, PublishNotOwner, nil},
		{"the mapping is an owner itself", mapping, named(Owner{principalID: idAlice}, project("lab", "101")), group, PublishOwner, nil},
		{"a holder that is no mapping", mapping, named(project("lab", "101")), nil, PublishNotOwner, nil},
		{"the right is missing", Holder{Actions: SetOf(Read)}, named(project("lab", "101")), group, PublishNone, nil},
		{"a reservation for the project", mapping, EffectiveOwnership{Checked: true, State: StateUnclaimed, Reservation: &EffectiveReservation{Owners: []Owner{project("lab", "101")}}}, group, PublishOwner, []string{"ci:lab:repo:101"}},
		{"versions without a claim under it", mapping, EffectiveOwnership{Checked: true, State: StateUnclaimed, Versions: true, Reservation: &EffectiveReservation{Owners: []Owner{project("lab", "101")}}}, group, PublishNotOwner, nil},
		{"bound to the project, not checked, other owners", bound, unchecked(named(Owner{principalID: idWeb})), group, PublishNotOwner, nil},
		{"bound to the project, not checked, the owning project", bound, unchecked(named(project("lab", "101"))), group, PublishOwner, []string{"ci:lab:repo:101"}},
		{"bound to the project, not checked, a new name", bound, unchecked(EffectiveOwnership{State: StateUnclaimed}), group, PublishFree, nil},
		{"not bound, not checked, other owners", mapping, unchecked(named(Owner{principalID: idWeb})), group, PublishFree, nil},
	} {
		if got, ids := publishVerdict(c.h, c.own, nil, c.origin); got != c.want || !slices.Equal(ids, c.ids) {
			t.Errorf("%s: %s %v, want %s %v", c.name, got, ids, c.want, c.ids)
		}
	}
}
