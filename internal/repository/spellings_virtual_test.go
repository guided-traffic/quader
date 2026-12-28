package repository

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/qname"
)

// TestR_OCI_025_AVirtualRepositoryHasTheSpellingsOfItsDockerHubMember (R-REPO-005, R-REPO-018, Q-OCI-279): a virtual repository whose
// effective members hold a remote with two spellings of an official image names that image once, `library/<n>`, and its own patterns
// decide it in either spelling; without such a member, or where the member is of another format, every name keeps one spelling. The
// members are linked as the snapshot links them, no database, microseconds.
func TestR_OCI_025_AVirtualRepositoryHasTheSpellingsOfItsDockerHubMember(t *testing.T) {
	reg := catalog.NewRegistry()
	for _, id := range []catalog.ID{"img", "any"} {
		reg.Register(catalog.Entry{
			Facts: catalog.Facts{ID: id, Classes: []catalog.Class{catalog.Local, catalog.Remote, catalog.Virtual}, Layout: "img", PatternSubject: catalog.SubjectName, PackageNames: true},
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
			SpellingRewrite: func(up string) []catalog.Rewrite {
				if up != "https://hub.test" {
					return []catalog.Rewrite{}
				}
				return []catalog.Rewrite{{Pattern: `(?s)^([^/]+)$`, Replacement: `library/\1`}, {Pattern: `(?s)^library/([^/]+)$`, Replacement: `\1`}}
			},
		})
	}
	id := int64(0)
	build := func(key string, class Class, format, doc string) Repository {
		t.Helper()
		id++
		r, err := Build(id, 1, qname.Repo{Project: "web", Key: key}, class, format, []byte(doc), reg)
		if err != nil {
			t.Fatal(err)
		}
		r.Lifecycle = Active
		return r
	}
	local := build("own", Local, "img", `{}`)
	hub := build("hub", Remote, "img", `{"remote":{"url":"https://hub.test"}}`)
	other := build("other", Remote, "img", `{"remote":{"url":"https://other.test"}}`)
	foreign := build("foreign", Remote, "any", `{"remote":{"url":"https://hub.test"}}`)
	virtual := func(key, doc string, members ...Repository) Repository {
		return Assemble(build(key, Virtual, "img", doc), members, nil, 0)
	}
	inner := virtual("inner", `{}`, other, hub)
	for _, c := range []struct {
		name, canonical, other string
		repo                   Repository
		typed                  string
	}{
		{"a direct member", "library/busybox", "busybox", virtual("v1", `{}`, local, hub), "busybox"},
		{"typed in full", "library/busybox", "busybox", virtual("v2", `{}`, local, hub), "library/busybox"},
		{"a member of a nested virtual repository", "library/busybox", "busybox", virtual("v3", `{}`, local, inner), "busybox"},
		{"a name below a namespace", "acme/app", "", virtual("v4", `{}`, local, hub), "acme/app"},
		{"no member with two spellings", "busybox", "", virtual("v5", `{}`, local, other), "busybox"},
		{"a member of another format", "busybox", "", virtual("v6", `{}`, foreign), "busybox"},
	} {
		if canonical, second := c.repo.Spellings(c.typed); canonical != c.canonical || second != c.other {
			t.Errorf("%s: %s is %q and %q, want %q and %q", c.name, c.typed, canonical, second, c.canonical, c.other)
		}
	}
	include := virtual("inc", `{"includePatterns":["busybox"]}`, local, hub)
	exclude := virtual("exc", `{"excludePatterns":["busybox"]}`, local, hub)
	for _, n := range []string{"busybox", "library/busybox"} {
		if !include.Admits(n, false) || exclude.Admits(n, false) {
			t.Errorf("%s: an include of the short spelling admits it %v, an exclude of it admits it %v", n, include.Admits(n, false), exclude.Admits(n, false))
		}
	}
	if include.Admits("library/alpine", false) || !exclude.Admits("library/alpine", false) {
		t.Error("a pattern of one image decides another")
	}
	// The plan of a pull asks the same patterns.
	info, _ := reg.Lookup("img")
	if !admits(include, info, RouteRequest{Name: "library/busybox"}) || admits(exclude, info, RouteRequest{Name: "library/busybox"}) {
		t.Error("the plan decides an official image on the typed spelling alone")
	}
}
