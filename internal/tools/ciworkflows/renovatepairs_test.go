package ciworkflows

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// tiedPins is one set of pins that make versions-check holds to one version.
type tiedPins struct {
	group   string
	members []renovateUpdate
}

// tiedSets returns every set of pins that make versions-check ties together. The charts of the dev profile and their images are read
// from the calls of release in tools/check-server-pins.sh, which the target runs; the other ties are written here: the target compares
// them in shell code of its own (the Makefile, tools/sbom-generator/check-pins.sh, tools/check-docs-search-pins.sh and the check-pins.mjs
// of the npm and the NuGet clients). Left out is the major of DOCS_SEARCH_POSTGRES_IMAGE: Renovate keeps the suffix of its tag.
func tiedSets(t *testing.T, pins []renovatePin) []tiedPins {
	t.Helper()
	pinned := func(names ...string) []renovateUpdate {
		var members []renovateUpdate
		for _, name := range names {
			i := slices.IndexFunc(pins, func(p renovatePin) bool { return p.pin == name })
			if i < 0 {
				t.Fatalf("no custom manager of renovate.json reads %s", name)
			}
			members = append(members, pins[i].update)
		}
		return members
	}
	module := func(file, name string) renovateUpdate {
		return renovateUpdate{manager: "gomod", datasource: "go", depType: "require", file: file, name: name, current: "v1.0.0"}
	}
	node := renovateUpdate{manager: "nvm", datasource: "node-version", file: "web/.nvmrc", name: "node", current: "26.0.0"}
	sets := []tiedPins{
		{"Go version", pinned("go.mod", "GO_BUILD_IMAGE")},
		{"Node.js", append(pinned("NODE_BUILD_IMAGE", "E2E_CLIENTS_NODE_IMAGE"), node)},
		{"syft and grype", append(pinned("SYFT_VERSION", "SYFT_IMAGE"), module("cmd/quader-grype/go.mod", "github.com/anchore/syft"))},
		{"PostgreSQL", pinned("INTEGRATION_POSTGRES_IMAGE", "DEV_CNPG_POSTGRES_IMAGE")},
		{".NET SDK (NuGet tests)", pinned("NUGETVECTORS_SDK_IMAGE", "E2E_NUGETCLIENTS_SDK_IMAGE")},
	}
	for _, name := range []string{"github.com/knights-analytics/hugot", "github.com/gomlx/gomlx"} {
		sets = append(sets, tiedPins{"non-major dependencies", []renovateUpdate{module("go.mod", name), module("hack/docs-search-measure/go.mod", name)}})
	}

	script := strings.ReplaceAll(readRepoFile(t, "tools/check-server-pins.sh"), "\\\n", " ")
	releases := regexp.MustCompile(`(?m)^release (\S+) (\S+) \S+ (.+)$`).FindAllStringSubmatch(script, -1)
	if len(releases) < 5 {
		t.Fatalf("tools/check-server-pins.sh: %d calls of release read, want the five charts of the dev profile at least", len(releases))
	}
	for _, r := range releases {
		sets = append(sets, tiedPins{r[1], pinned(append([]string{r[2]}, strings.Fields(r[3])...)...)})
	}
	return sets
}

// TestPinsThatBelongTogetherMoveTogether holds that a new version of pins make versions-check ties together is one pull request, and
// that it carries all of them. Renovate opens a group without the members that still wait, so where one member has a release date and
// another has none, the group counts its members (the owner, 2026-12-26). A digest alone stays out of such a group: it would count as a
// member, and a version that joins an open branch is not counted. Syft's pins wait for nothing instead.
func TestPinsThatBelongTogetherMoveTogether(t *testing.T) {
	config := loadRenovateConfig(t)
	pins := config.pins(t, "go.mod", "tools/versions.env")
	counted := map[string]bool{"Go version": false, "cert-manager": false, "haproxy-ingress": false}
	for _, set := range tiedSets(t, pins) {
		_, counts := counted[set.group]
		size, group := "", strconv.Quote(set.group)
		if counts {
			counted[set.group] = true
			size = strconv.Itoa(len(set.members))
		}
		for _, u := range set.members {
			for _, updateType := range []string{"major", "minor", "patch"} {
				if updateType == "major" && set.group == "non-major dependencies" {
					continue // another major of a Go module is another module path
				}
				u.updateType = updateType
				got := config.effective(u)
				if got.group != group || got.size != size {
					t.Errorf("%+v: the rules combine to the group %s with minimumGroupSize %q, want %s with %q", u, got.group, got.size, group, size)
				}
				if set.group == "syft and grype" && got.age != "null" {
					t.Errorf("%+v: the rules combine to minimumReleaseAge %s, want none", u, got.age)
				}
			}
			u.updateType = "digest"
			if got := config.effective(u); counts && (got.group == group || got.size != "") {
				t.Errorf("%+v: a digest alone is in the group %s with minimumGroupSize %q, want it outside", u, got.group, got.size)
			}
		}
		if !counts {
			continue
		}
		inGroup := 0
		for _, p := range pins {
			p.update.updateType = "minor"
			if config.effective(p.update).group == group {
				inGroup++
			}
		}
		if inGroup != len(set.members) {
			t.Errorf("the group %s has %d pins, make versions-check ties %d: another member would stand in for a missing one", group, inGroup, len(set.members))
		}
	}
	for group, seen := range counted {
		if !seen {
			t.Errorf("make versions-check ties no set of the group %q: this test checks nothing for it", group)
		}
	}
	x := renovateUpdate{manager: "gomod", datasource: "go", depType: "require", file: "go.mod", name: "golang.org/x/net", current: "v0.1.0", updateType: "minor"}
	if got := config.effective(x); got.group != `"non-major dependencies"` {
		t.Errorf("%s is in the group %s: it would count as a member of a set it is not tied to", x.name, got.group)
	}
}
