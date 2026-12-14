package authz

import "testing"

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
