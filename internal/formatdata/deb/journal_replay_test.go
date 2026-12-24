package deb

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/formats/deb/index"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_DEB_032_OnlyTheCoordinatesOfAFileAreReplayed: of Debian's events only deb.coordinates.changed has a replay of its own, because
// the package files follow the platform's journal (Q-DEB-302), and an entry that is not in its form, or names a suite or a component
// outside the grammar, is skipped before a statement reads it.
func TestR_DEB_032_OnlyTheCoordinatesOfAFileAreReplayed(t *testing.T) {
	if h, ok := journal.HandlerFor(audit.EventDebCoordinatesChanged); !ok || h.Domain != "deb" {
		t.Fatalf("handler = %+v, %v", h, ok)
	}
	if h, ok := journal.HandlerFor(audit.EventDebPackageDeleted); ok {
		t.Errorf("deb.package.deleted is replayed by %+v beside the platform's entry of the same file", h)
	}
	sum := strings.Repeat("a", 64)
	entry := func(repo int, path, digest, coords string) string {
		return fmt.Sprintf(`{"repository":%d,"path":%q,"sha256":%q,"coordinates":%s}`, repo, path, digest, coords)
	}
	const path, one = "pool/h/hello/hello_1.0-1_amd64.deb", `[{"distribution":"stable","component":"main"}]`
	many := make([]string, 0, maxFileCoordinates+1)
	for i := range maxFileCoordinates + 1 {
		many = append(many, fmt.Sprintf(`{"distribution":"s%d","component":"main"}`, i))
	}
	for name, raw := range map[string]string{
		"no object":                 `[]`,
		"no repository":             entry(0, path, sum, one),
		"no path":                   entry(7, "", sum, one),
		"a path beyond the bound":   entry(7, strings.Repeat("a", repository.MaxPathBytes+1), sum, one),
		"no digest":                 entry(7, path, "xyz", one),
		"no coordinate":             entry(7, path, sum, `[]`),
		"33 coordinates":            entry(7, path, sum, "["+strings.Join(many, ",")+"]"),
		"a suite with a slash":      entry(7, path, sum, `[{"distribution":"a/b","component":"main"}]`),
		"a component that climbs":   entry(7, path, sum, `[{"distribution":"stable","component":".."}]`),
		"an empty component":        entry(7, path, sum, `[{"distribution":"stable","component":""}]`),
		"a suite with a line break": entry(7, path, sum, `[{"distribution":"a\nOrigin: x","component":"main"}]`),
	} {
		res, err := replayCoordinatesChanged(context.Background(), nil, journal.Env{Now: time.Now()},
			journal.Object{V: 1, ID: "0197c2a4-1111-7000-8000-000000000003", At: time.Now(), Event: audit.EventDebCoordinatesChanged, Entry: json.RawMessage(raw)})
		if err != nil || res.Outcome != journal.Skipped {
			t.Errorf("%s: result %+v, error %v", name, res, err)
		}
	}
	longest := entry(7, strings.Repeat("a", repository.MaxPathBytes), sum, one)
	if _, _, want, why := decodeCoordinates(journal.Object{Entry: json.RawMessage(longest)}); why != "" || len(want) != 1 {
		t.Errorf("an entry with the longest path the store holds is refused: %q", why)
	}
}

// TestR_DEB_032_AReplayedChangeKeepsTheBoundsOfARepository: coordinates that would give the restored repository more suites, or a suite
// more components or architectures, than an upload may are refused; those a suite lists already count once.
func TestR_DEB_032_AReplayedChangeKeepsTheBoundsOfARepository(t *testing.T) {
	full := make([]rows.Coordinate, 0, maxSuiteComponents)
	for i := range maxSuiteComponents {
		full = append(full, rows.Coordinate{Suite: "stable", Component: fmt.Sprintf("c%d", i)})
	}
	want := func(suite, component string) []rows.Coordinate {
		return []rows.Coordinate{{Suite: suite, Component: component}}
	}
	// listedAt lists a file of amd64 at each coordinate, and one of each further architecture a suite may have in the component archs.
	listedAt := func(at []rows.Coordinate) listing {
		l := newListing()
		for _, c := range at {
			l.sums[indexKey{c.Suite, c.Component, "amd64"}] = indexSum{Paragraphs: 1}
			for i := len(l.configured); c.Component == "archs" && i < index.MaxArchitectures; i++ {
				l.sums[indexKey{c.Suite, c.Component, fmt.Sprintf("arch%d", i)}] = indexSum{Paragraphs: 1}
			}
		}
		return l
	}
	for _, c := range []struct {
		name   string
		suites int64
		listed []rows.Coordinate
		want   []rows.Coordinate
		refuse bool
	}{
		{"the last suite", maxRepoSuites, nil, want("stable", "main"), false},
		{"one suite too many", maxRepoSuites + 1, nil, want("stable", "main"), true},
		{"a component the full suite lists", 1, full, want("stable", "c3"), false},
		{"one component too many", 1, full, want("stable", "main"), true},
		{"the last component", 1, full[1:], want("stable", "main"), false},
		{"one architecture too many", 1, []rows.Coordinate{{Suite: "stable", Component: "archs"}}, want("stable", "main"), true},
	} {
		if why := crossed(c.suites, []string{"stable"}, listedAt(c.listed), "s390x", c.want); (why != "") != c.refuse {
			t.Errorf("%s: %q, want refused %t", c.name, why, c.refuse)
		}
	}
}
