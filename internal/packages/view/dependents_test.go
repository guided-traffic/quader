package view

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// prefixRanges is a RangeReader whose range ">=x" holds a version from x on, "=x" exactly x, "" every version and "" too a name provided
// without a version only for a range ""; any other text is no range.
type prefixRanges struct{ reads *int }

func (p prefixRanges) RangeHolds(rng, v string) Holds {
	*p.reads++
	switch {
	case v == "" && rng == "":
		return HoldsYes
	case v == "":
		return HoldsNo
	case rng == "":
		return HoldsYes
	case strings.HasPrefix(rng, ">="):
		if v >= rng[2:] {
			return HoldsYes
		}
		return HoldsNo
	case strings.HasPrefix(rng, "="):
		if v == rng[1:] {
			return HoldsYes
		}
		return HoldsNo
	}
	return HoldsUnknown
}

// rangedAdapter is an Adapter with a RangeReader.
type rangedAdapter struct {
	Adapter
	prefixRanges
}

// TestR_API_086_UsedByShowsTheNewestVersionWhoseRangeHoldsThePagesVersion: the pick of Q-API-490 over the candidates the statement
// reads, newest first: the newest version with a relation that holds the page's version, else the newest that depends; every relation
// marked, a distinct relation read once; a name the version provides held against the version its Provides names (Debian), one provided
// without a version holding only a relation without a range, a name only another version provides holding nothing. Unit, structs,
// microseconds.
func TestR_API_086_UsedByShowsTheNewestVersionWhoseRangeHoldsThePagesVersion(t *testing.T) {
	reads := 0
	a := rangedAdapter{prefixRanges: prefixRanges{reads: &reads}}
	provided := []q.PackageViewProvidedByRow{{Name: "lib-api", Version: "1.4"}, {Name: "lib-any", Version: ""}}
	m := newMarker(a, "lib", "1.4", provided)
	rows := []q.PackageViewDependentRangesRow{
		// app: 4.0 asks >=2.0, 3.2 asks >=1.0 (and a development dependency that is no range): 3.2 stands.
		{Name: "app", Version: "4.0", VersionID: 40, RepoID: 1, Kind: "dependencies", Range: ">=2.0", Via: "lib"},
		{Name: "app", Version: "3.2", VersionID: 32, RepoID: 1, Kind: "dependencies", Range: ">=1.0", Via: "lib"},
		{Name: "app", Version: "3.2", VersionID: 32, RepoID: 1, Kind: "devDependencies", Range: "latest", Via: "lib"},
		// cli: no version holds 1.4: the newest that depends stands, marked.
		{Name: "cli", Version: "2.0", VersionID: 20, RepoID: 2, Range: ">=2.0", Via: "lib"},
		{Name: "cli", Version: "1.0", VersionID: 10, RepoID: 2, Range: "=1.0", Via: "lib"},
		// tool: through provided names.
		{Name: "tool", Version: "5", VersionID: 5, RepoID: 1, Range: ">=1.5", Via: "lib-api"},
		{Name: "tool", Version: "4", VersionID: 4, RepoID: 1, Range: ">=1.0", Via: "lib-api"},
		{Name: "tool", Version: "4", VersionID: 4, RepoID: 1, Range: ">=1.0", Via: "lib-any"},
		{Name: "tool", Version: "4", VersionID: 4, RepoID: 1, Range: "", Via: "lib-old"},
	}
	by := candidatesByName(rows)
	got := map[string]dependentVersion{}
	for _, n := range []string{"app", "cli", "tool"} {
		got[n] = m.pick(by[n], dependentVersion{version: "fallback-" + n})
	}
	marks := func(c dependentVersion) string {
		var out []string
		for _, r := range c.rels {
			out = append(out, r.Via+" "+r.Range+" "+string(r.Holds))
		}
		return c.version + ": " + strings.Join(out, ", ")
	}
	for name, want := range map[string]string{
		"app":  "3.2: lib >=1.0 yes, lib latest unknown",
		"cli":  "fallback-cli: ",
		"tool": "4: lib-api >=1.0 yes, lib-any >=1.0 no, lib-old  no",
	} {
		if s := marks(got[name]); s != want {
			t.Errorf("%s: %q, want %q", name, s, want)
		}
	}
	// The newest that depends, marked, where no candidate holds: the statement's newest with its relations.
	cli := m.pick(by["cli"], dependentVersion{version: "2.0", versionID: 20, repoID: 2, rels: []Relation{{Range: ">=2.0", Via: "lib"}}})
	if s := marks(cli); s != "2.0: lib >=2.0 no" {
		t.Errorf("cli: %q", s)
	}
	if got["app"].versionID != 32 || got["app"].repoID != 1 {
		t.Errorf("app stands by %+v", got["app"])
	}
	if reads != 7 {
		t.Errorf("%d reads of a range, want 7: each distinct relation once, none for a name not provided", reads)
	}
	// A format without a RangeReader marks nothing as held or outside.
	if h := newMarker(nil, "lib", "1.4", nil).holds(Relation{Range: ">=1.0", Via: "lib"}); h != HoldsUnknown {
		t.Errorf("no reader: %v", h)
	}
}
