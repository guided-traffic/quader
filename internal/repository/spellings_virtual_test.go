package repository

import (
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/qname"
)

// spelledCatalog knows the format img, whose names have two spellings on the upstream https://hub.test, as OCI's on Docker Hub.
func spelledCatalog() *catalog.Registry {
	reg := catalog.NewRegistry()
	reg.Register(catalog.Entry{
		Facts: catalog.Facts{ID: "img", Classes: []catalog.Class{catalog.Local, catalog.Remote, catalog.Virtual}, Layout: "img", PatternSubject: catalog.SubjectName, PackageNames: true},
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

// TestR_OCI_027_APinRuleAndAClaimDecideAnImageUnderTheNameAsTyped: a pin rule of a virtual repository and a claim in effect in it are
// looked up for the image name the client typed, for every member: they join the two spellings of an official image for none, the Docker Hub
// member included. The fixture's in-memory snapshot; microseconds, no data.
func TestR_OCI_027_APinRuleAndAClaimDecideAnImageUnderTheNameAsTyped(t *testing.T) {
	f := newRouteFixture(t)
	f.cat = spelledCatalog()
	info, _ := f.cat.Lookup("img")
	f.repo("own", Local, "img")
	f.repo("hub", Remote, "img", func(r *Repository, _ *admLists) { r.spell, _ = SpellingsOn(info, "https://hub.test") })
	if canonical, other := f.repos["hub"].Spellings("busybox"); canonical != "library/busybox" || other != "busybox" {
		t.Fatalf("the remote spells busybox as %q and %q", canonical, other)
	}
	members := []string{"own", "hub"}
	pinned := f.virtual("pinned", "img", members, []PinRule{{Packages: []string{"library/busybox"}, Members: []string{"own"}}})
	claimed := f.virtual("claimed", "img", members, nil)
	check := func(v Repository, typed, kind, dropped string) {
		t.Helper()
		want := members
		if dropped != "" {
			want = members[:1]
		}
		if r := f.route(v, typed); !slices.Equal(memberKeys(r), want) || r.Decision.Kind != kind || r.Dropped[rn("hub")] != dropped {
			t.Errorf("%s through %s asks %v, decided by %q, the remote dropped as %q; want %v, %q, %q", typed, v.Name, memberKeys(r), r.Decision.Kind, r.Dropped[rn("hub")], want, kind, dropped)
		}
	}
	check(pinned, "library/busybox", DecidedByPin, DropPinnedOut)
	check(pinned, "busybox", "", "")
	f.claim("own", "busybox", ScopeMembers)
	check(claimed, "busybox", DecidedByClaim, DropClaimedElsewhere)
	check(claimed, "library/busybox", "", "")
}
