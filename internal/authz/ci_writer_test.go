package authz

import (
	"testing"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/ci/claims"
)

// A CI token reads as internal only through a contribution whose mapping a user who is not external wrote (R-AUTHZ-030,
// Q-AUTHZ-430): the writer's status as the stage read it with the request, so marking the writer external, by its flag or a group,
// takes the level away and unmarking gives it back; a writer the stage no longer finds, or one deleted while external, gives none.
// The mapping's grants stay, a public read stays, and a mapping that records no writer reads as before. The fixture is
// derivedFixture: npm-inside is internal, npm-public public, the mapping's inline grant reads npm-loose. Milliseconds, no data beyond
// the snapshot.
func TestR_AUTHZ_030_ACITokenReadsInternalOnlyThroughAMappingAnInternalUserWrote(t *testing.T) {
	e := newTestEngine(t, derivedFixture(), nil)
	idx, err := e.Begin(t.Context(), aliceSub)
	if err != nil {
		t.Fatal(err)
	}
	written := func(name, writer string, gone bool) claims.FrozenMapping {
		m := systemTier(name, nil, inline([]string{"it/npm-loose"}, nil, claims.OwnershipNone, claims.Read))
		m.Writer, m.WriterWasExternal = writer, gone
		return m
	}
	bob := active(idBob, principal.KindUser)
	marked := bob
	marked.External = true
	reads := func(s Subject) (internal, grant, public bool) {
		return s.Internal() && ciAllows(e, idx, s, npmRead("npm-inside", "x")),
			ciAllows(e, idx, s, npmRead("npm-loose", "x")), ciAllows(e, idx, s, npmRead("npm-public", "x"))
	}
	for _, c := range []struct {
		name     string
		sub      Subject
		internal bool
	}{
		{"an internal writer", withPrincipals(frozenOf("101", written("gitlab-internal/a", idBob, false)), bob), true},
		{"the writer marked external", withPrincipals(frozenOf("101", written("gitlab-internal/a", idBob, false)), marked), false},
		{"a writer the stage no longer finds", withPrincipals(frozenOf("101", written("gitlab-internal/a", idBob, false))), false},
		{"a writer deleted while external", withPrincipals(frozenOf("101", written("gitlab-internal/a", "", true))), false},
		{"no recorded writer", withPrincipals(frozenOf("101", written("gitlab-internal/a", "", false))), true},
		{
			"another contribution an internal user wrote",
			withPrincipals(frozenOf("101", written("gitlab-internal/a", idBob, false), written("gitlab-internal/b", idAlice, false)),
				marked, active(idAlice, principal.KindUser)),
			true,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			internal, grant, public := reads(c.sub)
			if internal != c.internal || !grant || !public {
				t.Errorf("internal %v, the mapping's grant %v, public %v; want %v, true, true", internal, grant, public, c.internal)
			}
		})
	}
	t.Run("a bound contribution needs both an internal writer and an internal triggering user", func(t *testing.T) {
		m := boundTo("gitlab-internal/bound", idAlice, claims.Read)
		m.Writer = idBob
		if withPrincipals(frozenOf("101", m), active(idAlice, principal.KindUser), marked).Internal() {
			t.Error("an external writer's bound contribution is internal")
		}
		if !withPrincipals(frozenOf("101", m), active(idAlice, principal.KindUser), bob).Internal() {
			t.Error("an internal writer's bound contribution to an internal user is not internal")
		}
	})
}
