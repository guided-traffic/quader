package repository

import (
	"slices"
	"testing"
)

// The routing through a nested virtual repository (R-REPO-018, Q-REPO-588): npm-all lists npm-team, a virtual repository over
// npm-team-local and npm-team-remote, and npm-remote. A request reaches a member of npm-team only as npm-team itself would admit it.
func TestR_REPO_018_ANestedVirtualRepositoryKeepsItsRulesForItsSubtree(t *testing.T) {
	nested := func(teamOpts []repoOpt, teamRules []PinRule, allRules []PinRule) (*routeFixture, Repository) {
		f := newRouteFixture(t)
		f.repo("npm-team-local", Local, "npmlike")
		f.repo("npm-team-remote", Remote, "npmlike")
		f.repo("npm-remote", Remote, "npmlike")
		f.virtual("npm-team", "npmlike", []string{"npm-team-local", "npm-team-remote"}, teamRules, teamOpts...)
		return f, f.virtual("npm-all", "npmlike", []string{"npm-team", "npm-remote"}, allRules)
	}
	t.Run("R-REPO-018 the effective members take part in their order, the nested repository never", func(t *testing.T) {
		f, all := nested(nil, nil, nil)
		r := f.route(all, "left-pad")
		if want := []string{"npm-team-local", "npm-team-remote", "npm-remote"}; !r.Admitted || !slices.Equal(memberKeys(r), want) {
			t.Fatalf("route = %+v, want %v", r, want)
		}
	})
	t.Run("R-REPO-018 the inner repository's exclude pattern holds through the outer one", func(t *testing.T) {
		f, all := nested([]repoOpt{exclude("internal-*")}, nil, nil)
		r := f.route(all, "internal-tool")
		if !slices.Equal(memberKeys(r), []string{"npm-remote"}) || r.Dropped[rn("npm-team-local")] != DropNotAdmitted || r.Dropped[rn("npm-team-remote")] != DropNotAdmitted {
			t.Fatalf("route = %+v", r)
		}
		if r := f.route(all, "left-pad"); len(r.Members) != 3 {
			t.Fatalf("a name the pattern does not match is narrowed: %+v", r)
		}
	})
	t.Run("R-REPO-018 the inner repository's pin rule restricts its own subtree only", func(t *testing.T) {
		f, all := nested(nil, []PinRule{{Packages: []string{"@acme/*"}, Members: []string{"npm-team-local"}}}, nil)
		r := f.route(all, "@acme/ui")
		if !slices.Equal(memberKeys(r), []string{"npm-team-local", "npm-remote"}) || r.Dropped[rn("npm-team-remote")] != DropPinnedOut {
			t.Fatalf("route = %+v", r)
		}
	})
	t.Run("R-REPO-018 a pin rule of the outer repository that lists the nested one admits its subtree", func(t *testing.T) {
		f, all := nested(nil, nil, []PinRule{{Packages: []string{"@acme/*"}, Members: []string{"npm-team"}}})
		r := f.route(all, "@acme/ui")
		if !slices.Equal(memberKeys(r), []string{"npm-team-local", "npm-team-remote"}) || r.Dropped[rn("npm-remote")] != DropPinnedOut || r.Decision.Kind != DecidedByPin {
			t.Fatalf("route = %+v", r)
		}
	})
	t.Run("R-REPO-018 an outer pin rule that lists a member of the nested repository itself admits that member", func(t *testing.T) {
		f, all := nested(nil, nil, []PinRule{{Packages: []string{"@acme/*"}, Members: []string{"npm-team-local"}}})
		if r := f.route(all, "@acme/ui"); !slices.Equal(memberKeys(r), []string{"npm-team-local"}) {
			t.Fatalf("route = %+v", r)
		}
	})
	t.Run("R-REPO-018 a disabled nested repository is not expanded", func(t *testing.T) {
		f, all := nested([]repoOpt{disabled()}, nil, nil)
		if got := memberKeysOf(all.Members()); !slices.Equal(got, []string{"npm-remote"}) {
			t.Fatalf("effective members = %v", got)
		}
		if r := f.route(all, "left-pad"); !slices.Equal(memberKeys(r), []string{"npm-remote"}) {
			t.Fatalf("route = %+v", r)
		}
	})
	t.Run("R-REPO-018 a repository below a disabled nested one is a member where the list reaches it again", func(t *testing.T) {
		f := newRouteFixture(t)
		f.repo("npm-team-local", Local, "npmlike")
		f.virtual("npm-team", "npmlike", []string{"npm-team-local"}, nil, disabled())
		all := f.virtual("npm-all", "npmlike", []string{"npm-team", "npm-team-local"}, nil)
		if got := memberKeysOf(all.Members()); !slices.Equal(got, []string{"npm-team-local"}) || len(all.virt.chainOf(rn("npm-team-local"))) != 0 {
			t.Fatalf("effective members = %v, chain %v", got, all.virt.chainOf(rn("npm-team-local")))
		}
	})
	t.Run("R-REPO-023 a members claim of a repository reached through the nested one is in effect in the outer one", func(t *testing.T) {
		f, all := nested(nil, nil, nil)
		f.claim("npm-team-local", "@acme/*", ScopeMembers)
		r := f.route(all, "@acme/ui")
		if !slices.Equal(memberKeys(r), []string{"npm-team-local"}) || r.Decision.Kind != DecidedByClaim {
			t.Fatalf("route = %+v", r)
		}
	})
	t.Run("R-REPO-018 a repository reached twice is routed by its first occurrence's chain", func(t *testing.T) {
		f := newRouteFixture(t)
		f.repo("lib", Local, "npmlike")
		f.virtual("team", "npmlike", []string{"lib"}, nil, exclude("left-*"))
		all := f.virtual("all", "npmlike", []string{"team", "lib"}, nil)
		if r := f.route(all, "left-pad"); len(r.Members) != 0 || r.Dropped[rn("lib")] != DropNotAdmitted {
			t.Fatalf("route = %+v", r)
		}
	})
}

// TestR_REPO_018_ARemoteReachedThroughANestedRepositoryIsRefusedUnlessAPinNamesIt: remote refusal (R-REPO-023) through a nested
// virtual repository is lifted by a pin rule that lists the remote itself, of the requested repository or of the nested one; a
// rule that lists the nested repository does not name the remote.
func TestR_REPO_018_ARemoteReachedThroughANestedRepositoryIsRefusedUnlessAPinNamesIt(t *testing.T) {
	setup := func(teamRules, allRules []PinRule) (*routeFixture, Repository, Repository) {
		f := newRouteFixture(t)
		f.repo("owner", Local, "npmlike")
		remote := f.repo("npmjs", Remote, "npmlike")
		f.virtual("team", "npmlike", []string{"npmjs"}, teamRules)
		all := f.virtual("all", "npmlike", []string{"team"}, allRules)
		f.claim("owner", "@acme/*", ScopeGlobal)
		return f, remote, all
	}
	refused := func(f *routeFixture, remote, via Repository) bool {
		return remoteRefused(f.cat, buildClaimIndex(f.rows, nil), remote, "@acme/ui", &via)
	}
	if f, remote, all := setup(nil, nil); !refused(f, remote, all) {
		t.Fatal("a globally claimed name was not refused at the remote")
	}
	if f, remote, all := setup(nil, []PinRule{{Packages: []string{"@acme/*"}, Members: []string{"team"}}}); !refused(f, remote, all) {
		t.Fatal("a pin rule that lists the nested repository lifted the refusal")
	}
	if f, remote, all := setup([]PinRule{{Packages: []string{"@acme/*"}, Members: []string{"npmjs"}}}, nil); refused(f, remote, all) {
		t.Fatal("the nested repository's pin rule that lists the remote did not lift the refusal")
	}
}

func memberKeysOf(rs []Repository) []string {
	out := make([]string, 0, len(rs))
	for _, r := range rs {
		out = append(out, r.Name.Key)
	}
	return out
}

// KeepsAway through a nested virtual repository (R-REPO-018, R-REPO-023, Q-REPO-588): a format that lists a virtual repository's
// members itself (a search, a project list) asks it per name, and the nested repository's exclude patterns and pin rules hold there
// as they hold in the routing.
func TestR_REPO_018_KeepsAwayHoldsTheRulesOfANestedRepository(t *testing.T) {
	f := newRouteFixture(t)
	remote := f.repo("npm-team-remote", Remote, "npmlike")
	local := f.repo("npm-team-local", Local, "npmlike")
	f.virtual("npm-team", "npmlike", []string{"npm-team-local", "npm-team-remote"},
		[]PinRule{{Packages: []string{"vendor-*"}, Members: []string{"npm-team-local"}}}, exclude("internal-*"))
	all := f.virtual("npm-all", "npmlike", []string{"npm-team"}, nil)
	for _, term := range []string{"internal-tool", "internal"} {
		if !f.keeps(&all, local, term, true) || !f.keeps(&all, remote, term, true) {
			t.Errorf("%q, which npm-team excludes, is not kept away from its members through npm-all", term)
		}
	}
	if !f.keeps(&all, remote, "vendor-sdk", true) || f.keeps(&all, local, "vendor-sdk", true) {
		t.Error("npm-team's pin rule does not hold through npm-all")
	}
	if f.keeps(&all, remote, "left-pad", true) {
		t.Error("a name nothing protects is kept away")
	}
}
