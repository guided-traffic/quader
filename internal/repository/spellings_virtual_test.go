package repository

import (
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/qname"
)

// TestR_REPO_005_AVirtualRepositorysPatternsDecideEachMemberInItsNames (R-REPO-018, R-REPO-019, formats/oci.md Q-OCI-29060): the patterns
// of a virtual repository, and of a nested one on the way, decide the Docker Hub member's image in either spelling and every other
// member's under the name as written; the repository itself admits what one of its members could be asked for, and has no spellings of its
// own. The members are linked as the snapshot links them, no database, milliseconds.
func TestR_REPO_005_AVirtualRepositorysPatternsDecideEachMemberInItsNames(t *testing.T) {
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
