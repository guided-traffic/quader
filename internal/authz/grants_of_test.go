package authz

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/qname"
)

// The grants of a principal (R-CI-036) on the CI fixture (ciFixture): what the CI view shows per mapping, from the index alone.

func heldNames(g HeldGrant) []string {
	out := make([]string, 0, len(g.Repositories))
	for _, r := range g.Repositories {
		out = append(out, r.Name.String())
	}
	return out
}

type heldWant struct {
	kind    GrantSourceKind
	policy  string
	group   string
	actions []string
	repos   []string
	narrow  bool
	tmpl    bool
}

func checkHeldGrants(t *testing.T, got []HeldGrant, want []heldWant) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%d grants, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		g := got[i]
		if g.Kind != w.kind || g.Policy != w.policy || g.Group != w.group || !slices.Equal(g.Actions.Strings(), w.actions) ||
			!slices.Equal(heldNames(g), w.repos) || g.Narrowed != w.narrow || g.Templated != w.tmpl {
			t.Errorf("grant %d = %s %q %q %v %v narrowed=%v templated=%v, want %+v", i, g.Kind, g.Policy, g.Group, g.Actions.Strings(), heldNames(g),
				g.Narrowed, g.Templated, w)
		}
	}
}

// R-CI-036: a system mapping holds the policies that name it, the policies that name its groups and its inline grants, each
// with the repositories it reaches; a virtual repository's policy grant keeps read alone, so the same policy stands once
// per set of actions; an inline grant of a template names no repository.
func TestR_CI_036_TheGrantsOfAMappingComeFromTheIndex(t *testing.T) {
	e, _ := ciEngine(t)
	held := e.GrantsOf([]GrantHolder{{
		PrincipalID: idMapAcm, Groups: []string{idWeb},
		Inline: []claims.InlineGrant{
			inline([]string{inst("npm-internal"), "it/npm-lo*"}, []string{"@acme/*"}, "", claims.Read, claims.Deploy),
			inline([]string{"it/{{ project_path | slug }}"}, nil, "", claims.Read),
		},
	}})
	checkHeldGrants(t, held[0], []heldWant{
		{kind: SourcePolicy, policy: "ci-manage", actions: []string{"manage", "read"}, repos: []string{"it/npm-loose"}},
		{kind: SourcePolicy, policy: "ci-read-internal", actions: []string{"read"}, repos: []string{"it/npm-all", "it/npm-internal", "web/npm-web"}},
		{kind: SourcePolicy, policy: "web-ci", actions: []string{"deploy", "read"}, repos: []string{"web/npm-web"}},
		{kind: SourceGroup, policy: "ci-readers-loose", group: groupName(e, idWeb), actions: []string{"read"}, repos: []string{"it/npm-loose"}},
		{kind: SourceInline, actions: []string{"deploy", "read"}, repos: []string{"it/npm-internal", "it/npm-loose"}, narrow: true},
		{kind: SourceInline, actions: []string{"read"}, tmpl: true},
	})
	if held[0][5].Ordinal != 1 || !slices.Equal(held[0][5].Selectors, []string{"it/{{ project_path | slug }}"}) {
		t.Errorf("the templated grant is %+v", held[0][5])
	}
}

// R-CI-036, Q-CI-26: a mapping of a project's tier holds its project's policies only, and its inline grants reach its
// project's repositories only, read in the project's context; it carries no group.
func TestR_CI_036_AProjectMappingHoldsItsProjectsGrantsOnly(t *testing.T) {
	e, _ := ciEngine(t)
	held := e.GrantsOf([]GrantHolder{{
		PrincipalID: idMapAcm, ProjectID: idProjWeb, ProjectKey: "web",
		Inline: []claims.InlineGrant{inline([]string{"npm-*"}, nil, "", claims.Read)},
	}})
	checkHeldGrants(t, held[0], []heldWant{
		{kind: SourcePolicy, policy: "web-ci", actions: []string{"deploy", "read"}, repos: []string{"web/npm-web"}},
		{kind: SourceInline, actions: []string{"read"}, repos: []string{"web/npm-web"}},
	})
}

// R-CI-036: one call answers several holders in their order, a holder no entry names has none, and the internal repositories
// are the ones every CI token reads (H-1052).
func TestR_CI_036_GrantsOfSeveralHoldersAndTheInternalRepositories(t *testing.T) {
	f := ciFixture()
	f.levels("npm-loose", "internal", "internal")
	e := newTestEngine(t, f, nil)
	idx, err := e.Begin(t.Context(), aliceSub)
	if err != nil {
		t.Fatal(err)
	}
	held := e.GrantsOf([]GrantHolder{{PrincipalID: "nobody"}, {PrincipalID: idMapAcm, ProjectID: idProjShop, ProjectKey: "shop"}, {PrincipalID: idMapAcm}})
	if len(held) != 3 || len(held[0]) != 0 || len(held[1]) != 0 || len(held[2]) != 3 {
		t.Fatalf("held = %+v", held)
	}
	internal := idx.RepositoriesAt(LevelInternal)
	if len(internal) != 1 || internal[0].Name != (qname.Repo{Project: "it", Key: "npm-loose"}) || internal[0].Format != "npm" {
		t.Errorf("internal = %+v", internal)
	}
}

func groupName(e *Engine, id string) string { return e.Index().groupNames[id] }
