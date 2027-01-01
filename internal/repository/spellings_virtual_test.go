package repository

import (
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
)

// spelledCatalog knows the format img, whose names have two spellings on the upstream https://hub.test, as OCI's on Docker Hub.
func spelledCatalog() *catalog.Registry {
	reg := catalog.NewRegistry()
	reg.Register(catalog.Entry{
		Facts: catalog.Facts{ID: "img", Classes: []catalog.Class{catalog.Local, catalog.Remote, catalog.Virtual}, Layout: "img", PatternSubject: catalog.SubjectName, PackageNames: true, PinsAndClaims: true},
		Names: lower{},
		Spellings: func(up, name string) (string, string) {
			rest, full := strings.CutPrefix(name, "library/")
			switch {
			case up != "https://hub.test" || strings.Contains(rest, "/"):
				return name, ""
			case full:
				return name, rest
			}
			return "library/" + name, name
		},
	})
	return reg
}

// TestR_REPO_005_AVirtualRepositorysPatternsDecideEachMemberInItsNames (R-REPO-018, R-REPO-019, formats/oci.md Q-OCI-29060): the patterns
// of a virtual repository, and of a nested one on the way, decide the Docker Hub member's image in either spelling and every other
// member's under the name as written; the repository itself admits what one of its members could be asked for, and has no spellings of its
// own. The members are linked as the snapshot links them, no database, milliseconds.
func TestR_REPO_005_AVirtualRepositorysPatternsDecideEachMemberInItsNames(t *testing.T) {
	reg := spelledCatalog()
	id := int64(0)
	build := func(key string, class Class, doc string) Repository {
		t.Helper()
		id++
		r, err := Build(id, 1, qname.Repo{Project: "web", Key: key}, class, "img", []byte(doc), reg)
		if err != nil {
			t.Fatal(err)
		}
		r.Lifecycle = Active
		return r
	}
	own := build("own", Local, `{}`)
	hub := build("hub", Remote, `{"remote":{"url":"https://hub.test"}}`)
	ghcr := build("ghcr", Remote, `{"remote":{"url":"https://ghcr.test"}}`)
	off := build("off", Remote, `{"disabled":true,"remote":{"url":"https://hub.test"}}`)
	info, _ := reg.Lookup("img")
	names := []string{"busybox", "library/busybox", "billing"}
	virtual := func(doc string, members ...Repository) Repository {
		return Assemble(build("v", Virtual, doc), members, nil, 0)
	}
	// Each row says for each of names the members that are asked, own (o), hub (h) and ghcr (g).
	for _, c := range []struct{ name, patterns, asked string }{
		{"an include of the short name", `{"includePatterns":["busybox"]}`, "ohg h -"},
		{"an include of the full name", `{"includePatterns":["library/busybox"]}`, "h ohg -"},
		{"an include of the namespace", `{"includePatterns":["library/*"]}`, "h ohg h"},
		{"an exclude of the short name", `{"excludePatterns":["busybox"]}`, "- og ohg"},
		{"an exclude of the full name", `{"excludePatterns":["library/busybox"]}`, "og - ohg"},
		{"an exclude of the namespace", `{"excludePatterns":["library/*"]}`, "og - og"},
		{"no pattern", `{}`, "ohg ohg ohg"},
	} {
		want := strings.Fields(c.asked)
		inner := Assemble(build("inner", Virtual, c.patterns), []Repository{own, hub, ghcr}, nil, 0)
		for form, v := range map[string]Repository{
			"its own patterns": virtual(c.patterns, own, hub, ghcr), "a nested repository's patterns": virtual(`{}`, inner),
			"a disabled member counts for nothing": virtual(c.patterns, off, own, hub, ghcr),
		} {
			for i, n := range names {
				r := routeOf(reg, buildClaimIndex(nil, nil), false, nil, v, RouteRequest{Name: n})
				got := "-"
				if len(r.Members) > 0 {
					got = ""
				}
				for _, m := range r.Members {
					got += m.Name.Key[:1]
				}
				if got != want[i] {
					t.Errorf("%s, %s: %s asks %s, want %s", c.name, form, n, got, want[i])
				}
				if form != "a nested repository's patterns" && (r.Admitted != (want[i] != "-") || v.Admits(n, false) != r.Admitted) {
					t.Errorf("%s, %s: %s is admitted %v and %v, and asks %s", c.name, form, n, r.Admitted, v.Admits(n, false), want[i])
				}
				if canonical, other := v.Spellings(n); canonical != n || other != "" {
					t.Errorf("%s: the virtual repository spells %s as %q and %q", form, n, canonical, other)
				}
			}
		}
	}
	// Without a member that takes part and has two spellings the names are as written, with that member alone they are its own.
	exclude := `{"excludePatterns":["busybox"]}`
	for _, c := range []struct {
		name string
		v    Repository
		want []bool
	}{
		{"no such member", virtual(exclude, own, ghcr), []bool{false, true, true}},
		{"such a member that is disabled", virtual(exclude, own, off), []bool{false, true, true}},
		{"such a member alone", virtual(exclude, hub), []bool{false, false, true}},
	} {
		got := []bool{}
		for _, n := range names {
			got = append(got, c.v.Admits(n, false))
			if admits(c.v, info, RouteRequest{Name: n}) != got[len(got)-1] {
				t.Errorf("%s: the plan and the repository differ on %s", c.name, n)
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %v is admitted %v, want %v", c.name, names, got, c.want)
		}
	}
}

// TestR_CUR_002_AnExcludePatternKeepsAnImageInBothItsNamesFromDockerHub (formats/oci.md R-OCI-027): an exclude pattern of a virtual
// repository on either name of an official image keeps the image from the list and the search of its Docker Hub member under both, and from
// a member whose names have one spelling under the name as written. The fixture's in-memory snapshot; microseconds, no data.
func TestR_CUR_002_AnExcludePatternKeepsAnImageInBothItsNamesFromDockerHub(t *testing.T) {
	f := newRouteFixture(t)
	f.cat = spelledCatalog()
	info, _ := f.cat.Lookup("img")
	f.repo("ghcr", Remote, "img")
	f.repo("hub", Remote, "img", func(r *Repository, _ *admLists) { r.spell, _ = SpellingsOn(info, "https://hub.test") })
	rt := &Routing{cat: f.cat, refusal: func() bool { return true }}
	idx := buildClaimIndex(nil, nil)
	for _, pattern := range []string{"busybox", "library/busybox"} {
		v := f.virtual("without-"+strings.ReplaceAll(pattern, "/", "-"), "img", []string{"ghcr", "hub"}, nil, exclude(pattern, "library/tool-*"))
		for name, want := range map[string]struct{ list, word map[string]bool }{
			"busybox":         {map[string]bool{"hub": true, "ghcr": pattern == "busybox"}, map[string]bool{"hub": true, "ghcr": pattern == "busybox"}},
			"library/busybox": {map[string]bool{"hub": true, "ghcr": pattern != "busybox"}, map[string]bool{"hub": true, "ghcr": pattern != "busybox"}},
			"tool":            {map[string]bool{}, map[string]bool{"hub": true}},
			"billing":         {map[string]bool{}, map[string]bool{}},
		} {
			for _, m := range []string{"hub", "ghcr"} {
				if got := keepsPackage(rt, idx, v, f.repos[m], name); got != want.list[m] {
					t.Errorf("without %s, %s in the list of %s is kept: %v, want %v", pattern, name, m, got, want.list[m])
				}
				if got := keepsAway(rt, idx, &v, f.repos[m], name, true); got != want.word[m] {
					t.Errorf("without %s, the word %s is kept from %s: %v, want %v", pattern, name, m, got, want.word[m])
				}
			}
		}
	}
}

// hubFixture is a local repository own, a remote of another registry ghcr, a Docker Hub remote hub, whose names have two spellings, and one
// below a namespace of Docker Hub, scoped, whose names have one.
func hubFixture(t *testing.T) *routeFixture {
	f := newRouteFixture(t)
	f.cat = spelledCatalog()
	info, _ := f.cat.Lookup("img")
	at := func(url string) func(*Repository, *admLists) {
		return func(r *Repository, _ *admLists) { r.spell, _ = SpellingsOn(info, url) }
	}
	f.repo("own", Local, "img")
	f.repo("other", Local, "img")
	f.repo("ghcr", Remote, "img", at("https://ghcr.test"))
	f.repo("scoped", Remote, "img", at("https://hub.test/acme"))
	f.repo("hub", Remote, "img", at("https://hub.test"))
	if canonical, other := f.repos["hub"].Spellings("busybox"); canonical != "library/busybox" || other != "busybox" {
		t.Fatalf("the remote spells busybox as %q and %q", canonical, other)
	}
	return f
}

// TestR_OCI_027_APinRuleAndAClaimOnEitherNameDecideTheDockerHubMember: a pin rule of a virtual repository and a claim in effect in it on
// either name of an official image decide the Docker Hub member under both; every other member is decided by the name as typed. The
// fixture's in-memory snapshot; microseconds, no data.
func TestR_OCI_027_APinRuleAndAClaimOnEitherNameDecideTheDockerHubMember(t *testing.T) {
	f := hubFixture(t)
	members := []string{"own", "ghcr", "scoped", "hub"}
	pinned := f.virtual("pinned", "img", members, []PinRule{{Packages: []string{"library/busybox"}, Members: []string{"own"}}})
	claimed := f.virtual("claimed", "img", members, nil)
	check := func(v Repository, typed, kind, dropped string, asked ...string) {
		t.Helper()
		if r := f.route(v, typed); !slices.Equal(memberKeys(r), asked) || r.Decision.Kind != kind || r.Dropped[rn("hub")] != dropped {
			t.Errorf("%s through %s asks %v, decided by %q, the remote dropped as %q; want %v, %q, %q", typed, v.Name, memberKeys(r), r.Decision.Kind, r.Dropped[rn("hub")], asked, kind, dropped)
		}
	}
	check(pinned, "library/busybox", DecidedByPin, DropPinnedOut, "own")
	check(pinned, "busybox", "", DropPinnedOut, "own", "ghcr", "scoped")
	f.claim("own", "busybox", ScopeMembers)
	check(claimed, "busybox", DecidedByClaim, DropClaimedElsewhere, "own")
	check(claimed, "library/busybox", "", DropClaimedElsewhere, "own", "ghcr", "scoped")
	check(claimed, "library/nginx", "", "", members...)
}

// TestR_OCI_027_TheMostSpecificRuleOfEitherNameDecidesTheDockerHubMember: a pin rule on either name comes before a claim on either, the
// most specific match is compared on the canonical name, and the name as typed decides a tie (Q-OCI-37920). The fixture's in-memory
// snapshot; microseconds, no data.
func TestR_OCI_027_TheMostSpecificRuleOfEitherNameDecidesTheDockerHubMember(t *testing.T) {
	pin := func(pattern string, members ...string) PinRule {
		return PinRule{Packages: []string{pattern}, Members: members}
	}
	for _, c := range []struct {
		name string
		pins []PinRule
		// own and other are the names a claim of each repository covers, "" for none.
		own, other string
		typed      string
		asked      string
		// hub is the rule that decides the Docker Hub member where it is another one than the name's, as kind, pattern and claimants.
		hub string
	}{
		{"a pin rule on one name comes before a claim on the other", []PinRule{pin("library/nginx", "hub")}, "nginx", "", "nginx", "own hub", "pin library/nginx []"},
		{"a pin rule that leaves the member out, as well", []PinRule{pin("nginx", "own")}, "library/nginx", "", "library/nginx", "own", "pin nginx []"},
		{"an exact name comes before a wildcard of the other", []PinRule{pin("ngin*", "own"), pin("library/nginx", "hub")}, "", "", "nginx", "own hub", "pin library/nginx []"},
		{"a claim, exact, before a wildcard of the other", nil, "library/ngin*", "nginx", "library/nginx", "own", "claim nginx [it/other]"},
		{"a longer literal comes first, whatever the longer name has more", []PinRule{pin("library/*", "own"), pin("ngi*", "hub")}, "", "", "library/nginx", "own hub", "pin ngi* []"},
		{"two wildcards of one length tie, the short name typed", []PinRule{pin("*", "own"), pin("library/*", "hub")}, "", "", "nginx", "own", ""},
		{"two wildcards of one length tie, the long name typed", []PinRule{pin("*", "own"), pin("library/*", "hub")}, "", "", "library/nginx", "hub", ""},
		{"two exact names tie, the short name typed", []PinRule{pin("nginx", "own"), pin("library/nginx", "hub")}, "", "", "nginx", "own", ""},
		{"two exact names tie, the long name typed", []PinRule{pin("nginx", "own"), pin("library/nginx", "hub")}, "", "", "library/nginx", "hub", ""},
		{"two exact claims tie by the name typed", nil, "nginx", "library/nginx", "nginx", "own", ""},
		{"another registry and a namespace of Docker Hub keep the name as written", nil, "nginx", "", "library/nginx", "own other ghcr scoped", "claim nginx [it/own]"},
		{"a name of two segments has one spelling", nil, "library/acme/tool", "", "acme/tool", "own other ghcr scoped hub", ""},
	} {
		t.Run("R-OCI-027 "+c.name, func(t *testing.T) {
			f := hubFixture(t)
			v := f.virtual("v", "img", []string{"own", "other", "ghcr", "scoped", "hub"}, c.pins)
			if c.own != "" {
				f.claim("own", c.own, ScopeMembers)
			}
			if c.other != "" {
				f.claim("other", c.other, ScopeMembers)
			}
			r := f.route(v, c.typed)
			got := ""
			if d, ok := r.MemberDecisions[rn("hub")]; ok {
				got = fmt.Sprintf("%s %s %v", d.Kind, d.Pattern, d.ClaimedBy)
			}
			if asked := strings.Join(memberKeys(r), " "); asked != c.asked || got != c.hub {
				t.Errorf("%s asks %q, the Docker Hub member decided by %q; want %q, %q", c.typed, asked, got, c.asked, c.hub)
			}
			if d, ok := r.MemberDecisions[rn("ghcr")]; ok {
				t.Errorf("a member with one spelling has a rule of its own: %+v", d)
			}
		})
	}
}

// TestR_REPO_018_ANestedPinRuleOnEitherNameDecidesTheDockerHubMember: a pin rule of a nested virtual repository is read in the member's
// names too, and pin rules on either name that lead a globally claimed image to the remote lift its refusal (R-REPO-023). The
// fixture's in-memory snapshot; microseconds, no data.
func TestR_REPO_018_ANestedPinRuleOnEitherNameDecidesTheDockerHubMember(t *testing.T) {
	f := hubFixture(t)
	f.virtual("inner", "img", []string{"own", "hub"}, []PinRule{{Packages: []string{"nginx"}, Members: []string{"own"}}, {Packages: []string{"library/redis"}, Members: []string{"hub"}}})
	outer := f.virtual("outer", "img", []string{"inner", "ghcr"}, nil)
	for typed, want := range map[string][]string{
		"nginx": {"own", "ghcr"}, "library/nginx": {"own", "ghcr"},
		"library/redis": {"hub", "ghcr"}, "redis": {"own", "hub", "ghcr"},
	} {
		if r := f.route(outer, typed); !slices.Equal(memberKeys(r), want) {
			t.Errorf("%s asks %v, want %v", typed, memberKeys(r), want)
		}
	}
	for _, claimed := range []string{"nginx", "library/redis"} {
		f.claim("other", claimed, ScopeGlobal)
	}
	handing := f.virtual("handing", "img", []string{"inner", "ghcr"}, []PinRule{{Packages: []string{"redis", "nginx"}, Members: []string{"inner"}}})
	idx := buildClaimIndex(f.rows, slog.New(slog.DiscardHandler))
	for typed, want := range map[string]bool{"nginx": true, "library/nginx": true, "redis": false, "library/redis": false} {
		if got := remoteRefused(f.cat, idx, f.repos["hub"], typed, &handing); got != want {
			t.Errorf("%s through the repository that hands it down is refused at the remote: %v, want %v", typed, got, want)
		}
		if !remoteRefused(f.cat, idx, f.repos["hub"], typed, &outer) {
			t.Errorf("%s through a repository without a rule is not refused at the remote", typed)
		}
		if !remoteRefused(f.cat, idx, f.repos["hub"], typed, nil) {
			t.Errorf("%s addressed at the remote itself is not refused", typed)
		}
	}
}

// TestR_REPO_018_APatternBesideAPinRuleChangesTheReasonAlone: a pin rule of a nested virtual repository on either name of an official image
// keeps the image from the Docker Hub member under both, and a prefix pin rule on the namespace as well, whatever the patterns of the outer
// repository say: a pattern that refuses the name too is the reason shown, and the member stays left out by the rule, so its word is kept
// from the upstream with or without the pattern. The fixture's in-memory snapshot; microseconds, no data.
func TestR_REPO_018_APatternBesideAPinRuleChangesTheReasonAlone(t *testing.T) {
	both := []string{"busybox", "library/busybox"}
	for _, pattern := range []string{"busybox", "library/busybox", "library/*"} {
		f := hubFixture(t)
		f.virtual("inner", "img", []string{"own", "hub"}, []PinRule{{Packages: []string{pattern}, Members: []string{"own"}}})
		for key, c := range map[string]struct {
			patterns []repoOpt
			refused  []string // the names the outer patterns refuse for the Docker Hub member
		}{
			"plain": {}, "admitting": {[]repoOpt{include("busybox")}, nil}, "elsewhere": {[]repoOpt{exclude("billing")}, nil},
			"excluding": {[]repoOpt{exclude("busybox")}, both}, "narrow": {[]repoOpt{include("billing")}, both},
		} {
			outer := f.virtual(key, "img", []string{"inner"}, nil, c.patterns...)
			for _, typed := range both {
				want := DropPinnedOut
				if slices.Contains(c.refused, typed) {
					want = DropNotAdmitted
				}
				r := f.route(outer, typed)
				if r.Dropped[rn("hub")] != want || r.keptOut[rn("hub")] != DropPinnedOut {
					t.Errorf("pin %s, %s: %s is dropped at the remote as %q and left out as %q, want %q and %q", pattern, key, typed,
						r.Dropped[rn("hub")], r.keptOut[rn("hub")], want, DropPinnedOut)
				}
				if !f.keeps(&outer, f.repos["hub"], typed, true) {
					t.Errorf("pin %s, %s: the word %s is not kept from the remote", pattern, key, typed)
				}
			}
		}
	}
}

// TestR_OCI_027_APrefixPinRuleBesidePatternsReadsTheLocalMemberAsTyped: a pin rule on library/* that lists the Docker Hub member decides that
// member for both names of an official image, and the local member, which it leaves out, for the name as typed alone; a pattern of the same
// repository that refuses the name is the reason shown instead. The fixture's in-memory snapshot; microseconds, no data.
func TestR_OCI_027_APrefixPinRuleBesidePatternsReadsTheLocalMemberAsTyped(t *testing.T) {
	f := hubFixture(t)
	members, toHub := []string{"own", "hub"}, []PinRule{{Packages: []string{"library/*"}, Members: []string{"hub"}}}
	toOwn := []PinRule{{Packages: []string{"library/*"}, Members: []string{"own"}}}
	for _, c := range []struct {
		key      string
		rules    []PinRule
		patterns []repoOpt
		typed    string
		asked    []string
		own, hub string // why each member is dropped, "" where it is asked
	}{
		{"to-hub", toHub, nil, "busybox", members, "", ""},
		{"to-hub", toHub, nil, "library/busybox", []string{"hub"}, DropPinnedOut, ""},
		{"to-hub-short", toHub, []repoOpt{include("busybox")}, "busybox", members, "", ""},
		{"to-hub-short", toHub, []repoOpt{include("busybox")}, "library/busybox", []string{"hub"}, DropNotAdmitted, ""},
		{"to-own", toOwn, nil, "busybox", []string{"own"}, "", DropPinnedOut},
		{"to-own", toOwn, nil, "library/busybox", []string{"own"}, "", DropPinnedOut},
		{"to-own-without", toOwn, []repoOpt{exclude("library/busybox")}, "busybox", []string{"own"}, "", DropNotAdmitted},
		{"to-own-without", toOwn, []repoOpt{exclude("library/busybox")}, "library/busybox", []string{}, DropNotAdmitted, DropNotAdmitted},
	} {
		r := f.route(f.virtual(c.key, "img", members, c.rules, c.patterns...), c.typed)
		if !slices.Equal(memberKeys(r), c.asked) || r.Dropped[rn("own")] != c.own || r.Dropped[rn("hub")] != c.hub {
			t.Errorf("%s asks %v for %s, own dropped as %q and hub as %q; want %v, %q, %q", c.key, memberKeys(r), c.typed,
				r.Dropped[rn("own")], r.Dropped[rn("hub")], c.asked, c.own, c.hub)
		}
	}
}

// TestR_REPO_023_AClaimHoldsWhateverTheClaimantsIncludeListAdmits: a claim of a local repository on either name of an official image keeps
// both names from the Docker Hub member, as a search word, in a merged list and for a download, whether or not the repository's own include
// list admits the image: a claim never opens the way to the upstream. The fixture's in-memory snapshot; microseconds, no data.
func TestR_REPO_023_AClaimHoldsWhateverTheClaimantsIncludeListAdmits(t *testing.T) {
	for _, claimed := range []string{"nginx", "library/nginx"} {
		for list, opts := range map[string][]repoOpt{"no list": nil, "a list with the image": {include("nginx", "library/nginx")}, "a list without it": {include("billing")}} {
			f := hubFixture(t)
			f.repo("team", Local, "img", opts...)
			v := f.virtual("v", "img", []string{"team", "hub"}, nil)
			f.claim("team", claimed, ScopeMembers)
			rt, idx := &Routing{cat: f.cat, refusal: func() bool { return true }}, buildClaimIndex(f.rows, slog.New(slog.DiscardHandler))
			for name, kept := range map[string]bool{"nginx": true, "library/nginx": true, "redis": false} {
				word, listed := keepsAway(rt, idx, &v, f.repos["hub"], name, true), keepsPackage(rt, idx, v, f.repos["hub"], name)
				if asked := slices.Contains(memberKeys(f.route(v, name)), "hub"); word != kept || listed != kept || asked == kept {
					t.Errorf("claim %s, %s: %s is kept from the remote as a word %v and in the list %v, and asked there %v; want kept %v", claimed, list, name, word, listed, asked, kept)
				}
			}
		}
	}
}

// refusingNames folds as lower does and takes no name with a space.
type refusingNames struct{ lower }

func (n refusingNames) Normalize(name string) (string, bool) {
	folded, ok := n.lower.Normalize(name)
	return folded, ok && !strings.Contains(name, " ")
}

// TestR_ARCH_008_ANameThatCannotBeFoldedHasNoRuleInEitherSpelling: a name the format cannot fold finds no pin rule and no claim under either
// name of an image, not even one on everything below library/: no member has a decision, the virtual repository does not admit it and the
// Docker Hub member is not asked. The fixture's in-memory snapshot; microseconds, no data.
func TestR_ARCH_008_ANameThatCannotBeFoldedHasNoRuleInEitherSpelling(t *testing.T) {
	f := hubFixture(t)
	entry, _ := f.cat.Lookup("img")
	entry.Names = refusingNames{}
	f.cat = catalog.NewRegistry()
	f.cat.Register(entry)
	members := []string{"own", "hub"}
	pinned := f.virtual("pinned", "img", members, []PinRule{{Packages: []string{"library/*"}, Members: []string{"hub"}}})
	claimed := f.virtual("claimed", "img", members, nil)
	nested := f.virtual("nested", "img", []string{"pinned"}, nil)
	f.claim("own", "library/*", ScopeMembers)
	for _, v := range []Repository{pinned, claimed, nested} {
		for _, name := range []string{"busy box", "library/busy box"} {
			r := f.route(v, name)
			if r.Admitted || r.Decision.Kind != "" || len(r.MemberDecisions) != 0 || len(r.keptOut) != 0 || r.Dropped[rn("hub")] != DropNotAdmitted {
				t.Errorf("%q through %s: %+v, want it not admitted, no decision and the remote not asked", name, v.Name, r)
			}
		}
		if r := f.route(v, "busybox"); !r.Admitted || len(r.MemberDecisions) == 0 {
			t.Errorf("busybox through %s: %+v, want it admitted and the remote decided by the rule on library/*", v.Name, r)
		}
	}
}

// TestR_CUR_002_AClaimOnEitherNameKeepsBothWordsFromDockerHub: what a search sends to the Docker Hub member follows the route, for a claim
// on either name of an official image, and a word that a claimed name of either spelling starts with stays here as well. The fixture's
// in-memory snapshot; microseconds, no data.
func TestR_CUR_002_AClaimOnEitherNameKeepsBothWordsFromDockerHub(t *testing.T) {
	for _, claimed := range []string{"nginx", "library/nginx", "nginx-*", "library/nginx-*"} {
		f := hubFixture(t)
		v := f.virtual("v", "img", []string{"own", "ghcr", "hub"}, nil)
		f.claim("own", claimed, ScopeMembers)
		for word, away := range map[string]bool{"nginx": true, "library/nginx": true, "redis": false} {
			if got := f.keeps(&v, f.repos["hub"], word, true); got != away {
				t.Errorf("claim %s: the word %s is kept from the Docker Hub member: %v, want %v", claimed, word, got, away)
			}
		}
	}
}

// TestR_CUR_002_AnExcludePatternOfADockerHubRemoteKeepsBothWords: an exclude pattern of the remote itself on either name of an official
// image, or on what one starts with, keeps both words from its upstream, addressed directly and through a virtual repository. The fixture's
// in-memory snapshot; microseconds, no data.
func TestR_CUR_002_AnExcludePatternOfADockerHubRemoteKeepsBothWords(t *testing.T) {
	f := hubFixture(t)
	for i, pattern := range []string{"nginx", "library/nginx", "nginx-*", "library/nginx-*"} {
		key := fmt.Sprintf("hub-%d", i)
		f.repo(key, Remote, "img", func(r *Repository, a *admLists) { r.spell = f.repos["hub"].spell; a.exclude = []string{pattern} })
		v := f.virtual("over-"+key, "img", []string{"own", key}, nil)
		for word, away := range map[string]bool{"nginx": true, "library/nginx": true, "redis": false} {
			if direct, through := f.keeps(nil, f.repos[key], word, true), f.keeps(&v, f.repos[key], word, true); direct != away || through != away {
				t.Errorf("without %s, the word %s is kept: %v addressed directly, %v through a virtual repository; want %v", pattern, word, direct, through, away)
			}
		}
	}
}

// hubSnapshot is a virtual repository over a local repository and a remote of Docker Hub.
func hubSnapshot(t *testing.T, cat *catalog.Registry) *snapshot {
	t.Helper()
	sr := snapshotRows{projects: map[string]string{"": "it"}, rels: map[int64]*virtualRel{
		rowInner: {members: []relRef{{rowLocal, "own"}, {rowRemote, "hub"}}},
	}}
	add := func(id int64, key string, class Class, config string) {
		sr.rows = append(sr.rows, q.Repository{ID: id, Key: key, Format: "img", Class: string(class), Config: []byte(config), Lifecycle: string(Active), ConfigVersion: 7})
	}
	add(rowLocal, "own", Local, "{}")
	add(rowRemote, "hub", Remote, `{"remote":{"url":"https://hub.test"}}`)
	add(rowInner, "v", Virtual, "{}")
	snap, _ := buildSnapshot(sr, cat, slog.New(slog.DiscardHandler))
	if hub, ok := snap.byID(rowRemote); !ok || hub.spell == nil {
		t.Fatal("the snapshot's remote has one spelling")
	}
	return snap
}

// TestR_REPO_048_AClaimOnEitherNameCountsForTheShadowingChecks: where nginx is claimed, a first publish of library/nginx shadows nothing at
// the Docker Hub member and its basis records the claim, so that one removed in between is noticed; and a change that removes the claim
// asks about a held library/nginx, as about a held nginx. An in-memory snapshot; microseconds, no data.
func TestR_REPO_048_AClaimOnEitherNameCountsForTheShadowingChecks(t *testing.T) {
	cat := spelledCatalog()
	snap := hubSnapshot(t, cat)
	local, _ := snap.byID(rowLocal)
	index := func(patterns ...string) *claimIndex {
		var rows []q.ListNamespaceClaimsRow
		for _, p := range patterns {
			rows = append(rows, q.ListNamespaceClaimsRow{RepoID: rowLocal, Format: "img", Pattern: p, Source: SourceAuto, Scope: ScopeMembers})
		}
		return buildClaimIndex(rows, slog.New(slog.DiscardHandler))
	}
	for name, other := range map[string]string{"nginx": "library/nginx", "library/nginx": "nginx"} {
		basis := shadowBasisOf(snap, rowLocal)
		if set, claims := exposuresOf(cat, index(), true, snap, basis, local, name); len(set) != 1 || len(claims) != 0 {
			t.Errorf("unclaimed, %s is exposed as %v on the claims %v", name, set, claims)
		}
		set, claims := exposuresOf(cat, index(other), true, snap, basis, local, name)
		if want := []basisClaim{{repo: rowLocal, pattern: other, scope: ScopeMembers}}; len(set) != 0 || !slices.Equal(claims, want) {
			t.Errorf("with a claim on %s, %s is exposed as %v on the claims %v; want none, %v", other, name, set, claims, want)
		}

		s := &Service{cat: cat}
		held := q.New(heldNames{names: []string{name, "redis"}})
		cands, err := s.shadowCandidates(t.Context(), held, &shadowBase{before: snap, claims: index(other)}, snap, index(),
			shadowScope{changed: []int64{rowLocal}, cause: causeClaims, names: s.coveredNames(snap, "img", []string{other})})
		if err != nil {
			t.Fatal(err)
		}
		if len(cands) != 1 || cands[0].Name != name || len(cands[0].Remotes) != 1 || cands[0].Remotes[0].Name != rn("hub") {
			t.Errorf("without the claim on %s the change asks %+v, want %s at the Docker Hub member", other, cands, name)
		}
	}
}
