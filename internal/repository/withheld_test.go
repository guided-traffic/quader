package repository

import (
	"log/slog"
	"slices"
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

// TestR_CUR_008_TheCatalogueGuardProtectsANamespaceABlockCoversWhole: the catalogue's guard (Protects) withholds a namespace whose every
// name a block or a global claim covers (Q-CUR-278): `corp` of `corp/**`, npm's scope `@acme` and its word `acme` of `@acme/*`, in any
// case and with a trailing `/`, a term that is no name of the format included, while a namespace a block covers in part is sent. What a
// remote serves is not changed by it: KeepsAway still passes a package named `acme`. A global claim of a namespace protects it only under
// the remote refusal. ProtectsSome says whether anything can be protected at all (Q-CUR-279). The fixture's in-memory snapshot;
// microseconds, no data.
func TestR_CUR_008_TheCatalogueGuardProtectsANamespaceABlockCoversWhole(t *testing.T) {
	f := newRouteFixture(t)
	f.claim(f.repo("other", Local, "npmlike").ID, "@partner/*", ScopeGlobal)
	remote, err := WithRules(f.repo("remote", Remote, "npmlike"), rc.AllExceptBlocked, []rules.Rule{
		{Kind: rc.KindSection, Pattern: "@acme/*", Effect: rc.Block},
		{Kind: rc.KindSection, Pattern: "corp/**", Effect: rc.Block},
		{Kind: rc.KindSection, Pattern: "@tools/lib-*", Effect: rc.Block},
	}, DeliveryCanon(f.cat, "npmlike"))
	if err != nil {
		t.Fatal(err)
	}
	idx := buildClaimIndex(f.rows, slog.New(slog.DiscardHandler))
	on := &Routing{cat: f.cat, refusal: func() bool { return true }}
	off := &Routing{cat: f.cat, refusal: func() bool { return false }}
	protects := func(rt *Routing, term string) bool {
		return keepsAway(rt, idx, nil, remote, term, false) || namespaceKept(rt, idx, remote, term)
	}
	for term, want := range map[string]bool{
		"@acme": true, "acme": true, "@ACME": true, "@acme/": true, " acme ": true, "corp": true, "@corp": true,
		"@tools": false, "tools": false, "left-pad": false, "acme/": true, "": false,
		"@partner": true, "partner": true,
	} {
		if got := protects(on, term); got != want {
			t.Errorf("the catalogue's guard withholds %q: %v, want %v", term, got, want)
		}
	}
	if protects(off, "@partner") {
		t.Error("a global claim of a namespace protects it with the remote refusal off")
	}
	if f.ask(nil, remote, "acme", true, true) {
		t.Error("a package named acme is kept from a remote whose rules block @acme/*")
	}

	plain, err := WithRules(f.repo("plain", Remote, "npmlike"), rc.OnlyAllowed, []rules.Rule{
		{Kind: rc.KindPackage, Name: "left-pad", Effect: rc.Allow},
		{Kind: rc.KindVersion, Name: "lodash", Version: "4.17.20", Effect: rc.Block},
	}, DeliveryCanon(f.cat, "npmlike"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name   string
		rt     *Routing
		member Repository
		want   bool
	}{
		{"a block of a section", off, remote, true},
		{"an allow and a version's block protect no name", off, plain, false},
		{"a global claim under the remote refusal", on, plain, true},
		{"an exclude pattern of a local repository", off, f.repo("excluding", Local, "npmlike", exclude("internal-*")), true},
	} {
		if got := protectsSome(c.rt, idx, c.member); got != c.want {
			t.Errorf("%s: ProtectsSome %v, want %v", c.name, got, c.want)
		}
	}
}

// TestR_CUR_002_AMergeKeepsAnExactNameOnlyWhereItIsProtectedItself: the build of a merged index keeps a package from a member that a
// claim, a pin rule, an exclude pattern or a delivery rule keeps from it, and not the stem of the protected prefix, which KeepsAway keeps
// for a typed word: each name is kept exactly where its own route leaves the member out or the member's rules do not deliver it. The
// fixture's in-memory snapshot; microseconds, no data.
func TestR_CUR_002_AMergeKeepsAnExactNameOnlyWhereItIsProtectedItself(t *testing.T) {
	f := newRouteFixture(t)
	local := f.repo("local", Local, "npmlike")
	remote, err := WithRules(f.repo("remote", Remote, "npmlike", exclude("inner-*")), rc.AllExceptBlocked, []rules.Rule{
		{Kind: rc.KindSection, Pattern: "corp-*", Effect: rc.Block}, {Kind: rc.KindPackage, Name: "corp-open", Effect: rc.Allow},
	}, DeliveryCanon(f.cat, "npmlike"))
	if err != nil {
		t.Fatal(err)
	}
	f.repos["remote"] = remote
	f.claim("local", "partner-*", ScopeMembers)
	v := f.virtual("all", "npmlike", []string{"local", "remote"}, []PinRule{{Packages: []string{"vendor-*"}, Members: []string{"local"}}})
	rt := &Routing{cat: f.cat, refusal: func() bool { return true }}
	idx := buildClaimIndex(f.rows, slog.New(slog.DiscardHandler))
	for name, want := range map[string]struct{ exact, typed bool }{
		"partner-sdk": {true, true}, "partner": {false, true},
		"vendor-sdk": {true, true}, "vendor": {false, true},
		"inner-sdk": {true, true}, "inner": {false, true},
		"corp-sdk": {true, true}, "corp": {false, true}, "corp-open": {false, true},
		"left-pad": {false, false},
	} {
		if got := keepsPackage(rt, idx, v, remote, name); got != want.exact {
			t.Errorf("%q is kept from the remote: %v, want %v", name, got, want.exact)
		}
		if got := f.keeps(&v, remote, name, true); got != want.typed {
			t.Errorf("the typed word %q is kept from the remote: %v, want %v", name, got, want.typed)
		}
		if keepsPackage(rt, idx, v, local, name) {
			t.Errorf("%q is kept from the claimant", name)
		}
	}
}

// TestR_CUR_002_AVirtualRepositorysPatternsDecideItsListsAndItsSearchWords (R-REPO-005, R-REPO-018): a merged list keeps every name that
// the patterns of the addressed virtual repository, of a nested one on the member's chain or of the member refuse, so that it names what
// the name's own request serves; an exclude pattern also keeps its name and its stem from the member as search words, an include list keeps
// no word. The fixture's in-memory snapshot; microseconds, no data.
func TestR_CUR_002_AVirtualRepositorysPatternsDecideItsListsAndItsSearchWords(t *testing.T) {
	f := newRouteFixture(t)
	f.repo("local", Local, "npmlike")
	f.repo("remote", Remote, "npmlike")
	f.repo("narrow", Local, "npmlike", include("react*"))
	members := []string{"local", "remote", "narrow"}
	f.virtual("plain", "npmlike", members, nil)
	for key, opt := range map[string]repoOpt{"shut": exclude("corp-*"), "view": include("react*"), "tail": exclude("*-corp")} {
		f.virtual(key, "npmlike", members, nil, opt)
		f.virtual("over-"+key, "npmlike", []string{key}, nil)
	}
	rt := &Routing{cat: f.cat, refusal: func() bool { return true }}
	idx := buildClaimIndex(f.rows, slog.New(slog.DiscardHandler))
	for _, c := range []struct {
		via, name    string
		listed, word bool // kept from the list, kept as a word
	}{
		{"plain", "corp-x", false, false},
		{"shut", "corp-x", true, true},
		{"shut", "corp", false, true},
		{"shut", "left-pad", false, false},
		{"view", "left-pad", true, false},
		{"view", "react", false, false},
		{"tail", "x-corp", true, true},
		{"tail", "corp", false, false},
	} {
		for _, key := range []string{c.via, "over-" + c.via} {
			via, ok := f.repos[key]
			if !ok {
				continue // plain has no repository above it
			}
			for _, m := range []string{"local", "remote"} {
				member := f.repos[m]
				if got := keepsPackage(rt, idx, via, member, c.name); got != c.listed {
					t.Errorf("through %s the package %q is kept from the list of %s: %v, want %v", key, c.name, m, got, c.listed)
				}
				if got := keepsAway(rt, idx, &via, member, c.name, true); got != c.word {
					t.Errorf("through %s the word %q is kept from %s: %v, want %v", key, c.name, m, got, c.word)
				}
				r := f.route(via, c.name)
				if serves := r.Admitted && slices.Contains(memberKeys(r), m); serves == c.listed {
					t.Errorf("through %s the request of %q asks %s: %v, and its list keeps it: %v", key, c.name, m, serves, c.listed)
				}
			}
		}
	}
	if !keepsPackage(rt, idx, f.repos["plain"], f.repos["narrow"], "left-pad") || keepsPackage(rt, idx, f.repos["plain"], f.repos["narrow"], "react") {
		t.Error("a list names a member's package that the member's own include list refuses, or lacks one it admits")
	}
}

// TestR_CUR_002_APathPatternDecidesNoName: the patterns of a format that match paths say nothing of a name. In memory; microseconds.
func TestR_CUR_002_APathPatternDecidesNoName(t *testing.T) {
	f := newRouteFixture(t)
	f.repo("remote", Remote, "pathfmt")
	v := f.virtual("all", "pathfmt", []string{"remote"}, nil, exclude("corp-x", "corp-*"), include("releases/**"))
	rt := &Routing{cat: f.cat, refusal: func() bool { return true }}
	idx := buildClaimIndex(f.rows, slog.New(slog.DiscardHandler))
	if keepsPackage(rt, idx, v, f.repos["remote"], "corp-x") || keepsAway(rt, idx, &v, f.repos["remote"], "corp-x", true) {
		t.Error("a path pattern keeps a name")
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

// guardedVirtuals are the virtual repositories over the claiming repository own and the remote up, whose own patterns say different things
// about the names that a prefix claim (corp-*), an exact claim (partner) and an exact pin rule (vendor-sdk) give to own: plain has none,
// view includes none of the names, shut excludes them, and outer reaches the pair own2 and up2 through a nested one that includes none.
func guardedVirtuals(t *testing.T) *routeFixture {
	f := newRouteFixture(t)
	over := func(own, up string) []string {
		f.repo(own, Local, "npmlike")
		f.repo(up, Remote, "npmlike")
		f.claim(own, "corp-*", ScopeMembers)
		f.claim(own, "partner", ScopeMembers)
		return []string{own, up}
	}
	pin := func(own string) []PinRule {
		return []PinRule{{Packages: []string{"vendor-sdk"}, Members: []string{own}}}
	}
	members := over("own", "up")
	f.virtual("plain", "npmlike", members, pin("own"))
	f.virtual("view", "npmlike", members, pin("own"), include("react*", "lodash"))
	f.virtual("shut", "npmlike", members, pin("own"), exclude("corp-*", "partner", "vendor-*"))
	f.virtual("team", "npmlike", over("own2", "up2"), nil, include("react*"))
	f.virtual("outer", "npmlike", []string{"team"}, pin("own2"))
	return f
}

// TestR_REPO_023_AClaimOrAPinRuleKeepsANameWhateverThePatternsSay: a name a claim or a pin rule keeps from a member of a virtual
// repository is kept from it as a search word and in a merged list, whether or not the patterns of the repository or of a nested one refuse
// the name as well. It is kept from the claimant only where those patterns refuse it: both lists in a merged list, an exclude list alone as
// a word (R-CUR-002). The fixture's in-memory snapshot; microseconds, no data.
func TestR_REPO_023_AClaimOrAPinRuleKeepsANameWhateverThePatternsSay(t *testing.T) {
	f := guardedVirtuals(t)
	rt := &Routing{cat: f.cat, refusal: func() bool { return true }}
	idx := buildClaimIndex(f.rows, slog.New(slog.DiscardHandler))
	held := []string{"corp-billing", "partner", "vendor-sdk"}
	every := append([]string{"left-pad"}, held...)
	for _, c := range []struct {
		via, claimant, remote string
		excluded, refused     []string // the names an exclude pattern of the way refuses, and those any pattern of it does
	}{
		{"plain", "own", "up", nil, nil}, {"view", "own", "up", nil, every}, {"shut", "own", "up", held, held}, {"outer", "own2", "up2", nil, every},
	} {
		via := f.repos[c.via]
		for _, name := range every {
			for member, claimed := range map[string]bool{c.remote: slices.Contains(held, name), c.claimant: false} {
				if got, want := keepsAway(rt, idx, &via, f.repos[member], name, true), claimed || slices.Contains(c.excluded, name); got != want {
					t.Errorf("through %s the word %q is kept from %s: %v, want %v", c.via, name, member, got, want)
				}
				if got, want := keepsPackage(rt, idx, via, f.repos[member], name), claimed || slices.Contains(c.refused, name); got != want {
					t.Errorf("through %s the package %q is kept from the list of %s: %v, want %v", c.via, name, member, got, want)
				}
			}
		}
	}
}
