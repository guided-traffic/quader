package authz

import (
	"testing"

	"github.com/guided-traffic/quader/internal/qname"
)

// TestR_AUTHZ_009_ANestedVirtualRepositoryAppliesItsGate: rule 2 of R-AUTHZ-009, "nested virtual repositories apply rule 1 at each
// level" (repositories-and-proxy.md R-REPO-018): a member reached through npm-team is consulted through npm-all only when the subject
// holds read on npm-team as well, on the path the resolver takes, each repository at its first occurrence.
func TestR_AUTHZ_009_ANestedVirtualRepositoryAppliesItsGate(t *testing.T) {
	build := func(allMembers string, readers ...string) *fixture {
		f := newFixture().
			repo("npm-team-local", "local", "npm", "").
			repo("npm-remote", "remote", "npm", `{"remote":{"cacheFillAction":"read"}}`).
			repo("npm-team", "virtual", "npm", `{"virtual":{"members":["npm-team-local"]}}`).
			repo("npm-all", "virtual", "npm", `{"virtual":{"members":`+allMembers+`}}`)
		f.policy(policyDef{name: "readers", selectors: readers, entries: map[string][]string{idBob: {"read"}}})
		return f
	}
	usable := func(t *testing.T, f *fixture, member string) bool {
		t.Helper()
		e := newTestEngine(t, f, nil)
		idx, err := e.Begin(t.Context(), bobSub)
		if err != nil {
			t.Fatal(err)
		}
		r, _ := e.MemberUsableOn(t.Context(), idx, bearer(bobSub), qr(member), read("npm-all", "left-pad", ""))
		return r
	}
	t.Run("R-AUTHZ-009 without read on the nested repository its member is skipped", func(t *testing.T) {
		f := build(`["npm-team","npm-remote"]`, "npm-all", "npm-team-local", "npm-remote")
		if usable(t, f, "npm-team-local") {
			t.Fatal("a member was consulted through a nested repository whose gate refuses")
		}
		if !usable(t, f, "npm-remote") {
			t.Fatal("a direct member was refused for the nested repository's gate")
		}
	})
	t.Run("R-AUTHZ-009 with read on the nested repository its member is consulted", func(t *testing.T) {
		if !usable(t, build(`["npm-team","npm-remote"]`, "npm-all", "npm-team", "npm-team-local"), "npm-team-local") {
			t.Fatal("the member was skipped although every gate on its path admits")
		}
	})
	t.Run("R-REPO-018 a member listed directly after the nested repository is decided on its first occurrence", func(t *testing.T) {
		if usable(t, build(`["npm-team","npm-team-local"]`, "npm-all", "npm-team-local"), "npm-team-local") {
			t.Fatal("the direct listing let the member past the gate of the nested repository it is first reached through")
		}
		if !usable(t, build(`["npm-team-local","npm-team"]`, "npm-all", "npm-team-local"), "npm-team-local") {
			t.Fatal("a member first listed directly was refused for a later nested repository's gate")
		}
	})
}

// TestR_AUTHZ_009_TheReachThroughNestedVirtualRepositoriesIsComputedOnce: the lift of rule 2 asks whether the addressed virtual
// repository reaches a repository (Index.reaches); with nesting (repositories-and-proxy.md R-REPO-018) that is every repository below
// it, a nested one and its members included, once each, and nothing below a disabled nested repository, which the resolution does not
// enter. The index is built in memory; microseconds.
func TestR_AUTHZ_009_TheReachThroughNestedVirtualRepositoriesIsComputedOnce(t *testing.T) {
	f := newFixture().
		repo("npm-team-local", "local", "npm", "").
		repo("npm-old-local", "local", "npm", "").
		repo("npm-team", "virtual", "npm", `{"virtual":{"members":["npm-team-local"]}}`).
		repo("npm-team-2", "virtual", "npm", `{"virtual":{"members":["npm-team-local"]}}`).
		repo("npm-old", "virtual", "npm", `{"disabled":true,"virtual":{"members":["npm-old-local"]}}`).
		repo("npm-all", "virtual", "npm", `{"virtual":{"members":["npm-team","npm-team-2","npm-old"]}}`)
	e := newTestEngine(t, f, nil)
	idx, err := e.Begin(t.Context(), bobSub)
	if err != nil {
		t.Fatal(err)
	}
	all := idx.repo(qr("npm-all"))
	for key, want := range map[string]bool{"npm-team": true, "npm-team-2": true, "npm-team-local": true, "npm-old": true, "npm-old-local": false} {
		if got := idx.reaches(all, qr(key)); got != want {
			t.Errorf("npm-all reaches %s: %v, want %v", key, got, want)
		}
	}
}

// TestR_AUTHZ_009_AReadScopeStatesTheNestedGateOnlyWhereItIsAsked: the shape of a member whose rows are decided one by one is none
// through the virtual repository that reaches it through a nested one the subject may not read, and rows where the member is addressed. A
// subject that a fixed rule decides (R-AUTHZ-002) meets no gate, so its read scope keeps the shape of its rule there and leaves the rows
// to Go.
func TestR_AUTHZ_009_AReadScopeStatesTheNestedGateOnlyWhereItIsAsked(t *testing.T) {
	scopeOf := func(t *testing.T, e *Engine, sub Subject, addressed string, key qname.Repo) ReadScope {
		t.Helper()
		idx, err := e.Begin(t.Context(), sub)
		if err != nil {
			t.Fatal(err)
		}
		rs, err := e.ReadScopeOn(t.Context(), idx, sub, qr(addressed), []qname.Repo{key})
		if err != nil {
			t.Fatal(err)
		}
		return rs
	}
	t.Run("a reader of some names of the member", func(t *testing.T) {
		e := newTestEngine(t, nestedRowsFixture(), nil)
		for addressed, want := range map[string]ReadShape{"outer": ReadNone, "npm-x": ReadRows} {
			if got := scopeOf(t, e, bobSub, addressed, qr("npm-x")).Shape(qr("npm-x")); got != want {
				t.Errorf("npm-x through %s: shape %v, want %v", addressed, got, want)
			}
		}
	})
	t.Run("a subject that a fixed rule decides", func(t *testing.T) {
		f := certificateFixture("internal", true).
			repo("inner", "virtual", "clamav", `{"virtual":{"members":["clamav"]}}`).
			repo("outer", "virtual", "clamav", `{"virtual":{"members":["inner"]}}`)
		e := newTestEngine(t, f, func(o *Options) { o.Formats = certificateRegistry() })
		rs := scopeOf(t, e, certSub("default"), "outer", upClamav)
		if rs.Shape(upClamav) != ReadAll || !rs.MayRead(upClamav, "daily", "") {
			t.Errorf("shape %v, MayRead %v: want the certificate subject's rule", rs.Shape(upClamav), rs.MayRead(upClamav, "daily", ""))
		}
		if _, ok := rs.(RowCompiler).CompileRows(upClamav); ok {
			t.Error("the rows of a subject that a fixed rule decides were compiled")
		}
	})
}
