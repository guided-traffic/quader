package repository

import (
	"log/slog"
	"testing"

	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// keeps asks keepsAway on the fixture's claims, with the remote refusal on or off.
func (f *routeFixture) keeps(via *Repository, member Repository, term string, refusal bool) bool {
	f.t.Helper()
	return f.ask(via, member, term, refusal, true)
}

// ask is keeps with the allow list of mode onlyAllowed asked or left out (Protects).
func (f *routeFixture) ask(via *Repository, member Repository, term string, refusal, allowList bool) bool {
	f.t.Helper()
	rt := &Routing{cat: f.cat, refusal: func() bool { return refusal }}
	return keepsAway(rt, buildClaimIndex(f.rows, slog.New(slog.DiscardHandler)), via, member, term, allowList)
}

// TestR_CUR_008_TheCatalogueSearchIsGuardedByWhatProtectsANameNotByTheAllowList: in mode onlyAllowed a forwarded search keeps away
// every term no allow covers (KeepsAway, R-CUR-002), while the catalogue's search (Protects) keeps away only what a block, an exclude
// pattern, their stems or a global claim protects, so a decider and a reader of the tab Upstream find what no rule allows yet (R-CUR-009).
// The fixture's in-memory snapshot; microseconds, no data.
func TestR_CUR_008_TheCatalogueSearchIsGuardedByWhatProtectsANameNotByTheAllowList(t *testing.T) {
	f := newRouteFixture(t)
	f.claim(f.repo("other", Local, "npmlike").ID, "shared", ScopeGlobal)
	remote, err := WithRules(f.repo("remote", Remote, "npmlike"), rc.OnlyAllowed, []rules.Rule{
		{Kind: rc.KindPackage, Name: "left-pad", Effect: rc.Allow},
		{Kind: rc.KindSection, Pattern: "acme-*", Effect: rc.Block},
	}, DeliveryCanon(f.cat, "npmlike"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		term               string
		forwarded, catalog bool
	}{
		{"left-pad", false, false},
		{"right-pad", true, false},
		{"acme-sdk", true, true},
		{"acme", true, true},
		{"shared", true, true},
	} {
		if got := f.ask(nil, remote, c.term, true, true); got != c.forwarded {
			t.Errorf("a forwarded search of %q is kept away: %v, want %v", c.term, got, c.forwarded)
		}
		if got := f.ask(nil, remote, c.term, true, false); got != c.catalog {
			t.Errorf("the catalogue's search of %q is kept away: %v, want %v", c.term, got, c.catalog)
		}
	}
}

func TestR_REPO_023_KeepsAwayAWithheldTerm(t *testing.T) {
	f := newRouteFixture(t)
	local := f.repo("local", Local, "npmlike")
	f.repo("other", Local, "npmlike")
	remote := f.repo("remote", Remote, "npmlike", exclude("acme-*", "internal"))
	f.repo("pinned", Remote, "npmlike")
	f.claim("local", "partner-*", ScopeMembers)
	f.claim("other", "shared", ScopeGlobal)
	f.claim("local", "tools.*", ScopeMembers)
	rules := []PinRule{{Packages: []string{"vendor-*"}, Members: []string{"local"}}}
	v := f.virtual("all", "npmlike", []string{"local", "remote", "pinned"}, rules)
	pinned := f.repos["pinned"]

	t.Run("an exclude pattern of the member keeps the names it matches and its stem away", func(t *testing.T) {
		for _, term := range []string{"acme-sdk", "internal", "acme"} {
			if !f.keeps(nil, remote, term, true) {
				t.Errorf("%q is not kept away from the remote directly", term)
			}
			if !f.keeps(&v, remote, term, true) {
				t.Errorf("%q is not kept away from the remote through the virtual repository", term)
			}
		}
		if f.keeps(nil, remote, "left-pad", true) {
			t.Error("a name nothing protects is kept away")
		}
	})
	t.Run("a claim in effect in the virtual repository keeps its names away from a member that does not claim", func(t *testing.T) {
		for _, term := range []string{"partner-sdk", "partner", "tools.core", "tools"} {
			if !f.keeps(&v, remote, term, true) {
				t.Errorf("%q is not kept away from the remote", term)
			}
			if f.keeps(&v, local, term, true) {
				t.Errorf("%q is kept away from the claiming member", term)
			}
		}
	})
	t.Run("a claim of a repository outside the virtual repository, scope members, is not in effect in it", func(t *testing.T) {
		f.claim("other", "elsewhere-*", ScopeMembers)
		if f.keeps(&v, remote, "elsewhere-x", true) || f.keeps(&v, remote, "elsewhere", true) {
			t.Error("a members claim outside the virtual repository keeps a term away")
		}
	})
	t.Run("a global claim keeps a name away from a remote directly only while the remote refusal is on", func(t *testing.T) {
		if !f.keeps(nil, remote, "shared", true) {
			t.Error("a global claim does not keep the name away from the remote")
		}
		if f.keeps(nil, remote, "shared", false) {
			t.Error("a global claim keeps the name away with the remote refusal off")
		}
		if f.keeps(nil, local, "shared", true) {
			t.Error("a claim keeps a name away from a local repository addressed directly")
		}
	})
	t.Run("a pin rule that does not list the member keeps its names and their stem away from it", func(t *testing.T) {
		for _, term := range []string{"vendor-sdk", "vendor"} {
			if !f.keeps(&v, pinned, term, true) || !f.keeps(&v, remote, term, true) {
				t.Errorf("%q is not kept away from the members the rule does not list", term)
			}
			if f.keeps(&v, local, term, true) {
				t.Errorf("%q is kept away from the member the rule lists", term)
			}
		}
	})
	t.Run("an include pattern does not protect a term", func(t *testing.T) {
		g := newRouteFixture(t)
		r := g.repo("r", Remote, "npmlike", include("only-*"))
		if g.keeps(nil, r, "only", true) || g.keeps(nil, r, "only-this", true) {
			t.Error("a name the include pattern admits is kept away")
		}
		if g.keeps(nil, r, "else", true) {
			t.Error("a name the include pattern does not admit is kept away: include patterns restrict, they do not protect")
		}
	})
	t.Run("a term that is no name of the format keeps nothing away", func(t *testing.T) {
		if f.keeps(&v, remote, "", true) {
			t.Error("the empty term is kept away")
		}
	})
}
