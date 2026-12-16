package packages

import (
	"slices"
	"strings"
	"testing"
)

// held builds held versions: "name@version" unmarked, "name@version!" marked; the package id is the name's length.
func held(specs ...string) []heldVersion {
	out := make([]heldVersion, len(specs))
	for i, s := range specs {
		marked := strings.HasSuffix(s, "!")
		name, version, _ := strings.Cut(strings.TrimSuffix(s, "!"), "@")
		out[i] = heldVersion{pkg: int64(len(name)), name: name, version: version, marked: marked}
	}
	return out
}

func keys(ks []versionKey) []string {
	out := make([]string, len(ks))
	for i, k := range ks {
		out[i] = k.version
	}
	slices.Sort(out)
	return out
}

// TestR_REPO_079_ADocumentMarksTheHeldVersionsItLeavesOutAndClearsTheOnesItNamesAgain: the decision of a stored document's listing over
// the versions a remote holds (Q-REPO-620): a complete list marks a held version it does not name and clears a marked one it names; a
// partial list (one version's document, a page) only clears; a list that covers some versions (Go's tagged versions) marks only those;
// a document of every package (a Helm index) marks every version of a held package it does not name; a mark already set is not set
// again, so it keeps the time it was first learned.
func TestR_REPO_079_ADocumentMarksTheHeldVersionsItLeavesOutAndClearsTheOnesItNamesAgain(t *testing.T) {
	for _, tc := range []struct {
		name        string
		held        []heldVersion
		listing     UpstreamListing
		mark, clear []string
	}{
		{
			name:    "a complete list",
			held:    held("lib@1.0.0", "lib@1.1.0", "lib@2.0.0!", "lib@3.0.0!"),
			listing: UpstreamListing{Packages: []UpstreamPackage{{Name: "lib", Versions: []string{"1.0.0", "2.0.0"}}}},
			mark:    []string{"1.1.0"}, clear: []string{"2.0.0"},
		},
		{
			name:    "a partial list only clears",
			held:    held("lib@1.0.0", "lib@2.0.0!"),
			listing: UpstreamListing{Packages: []UpstreamPackage{{Name: "lib", Versions: []string{"2.0.0"}}}, Partial: true},
			clear:   []string{"2.0.0"},
		},
		{
			name: "a list that covers the tagged versions alone",
			held: held("mod@v1.0.0", "mod@v0.0.0-20260101000000-abcdefabcdef", "mod@v1.1.0"),
			listing: UpstreamListing{Packages: []UpstreamPackage{{
				Name: "mod", Versions: []string{"v1.0.0"}, Covers: func(v string) bool { return !strings.Contains(v, "-2026") },
			}}},
			mark: []string{"v1.1.0"},
		},
		{
			name:    "a document of every package",
			held:    held("web@1.0.0", "db@2.0.0", "db@2.1.0", "api@1.0.0!"),
			listing: UpstreamListing{Packages: []UpstreamPackage{{Name: "web", Versions: []string{"1.0.0"}}}, Every: true},
			mark:    []string{"2.0.0", "2.1.0"},
		},
		{
			name:    "a document of some packages leaves the others alone",
			held:    held("web@1.0.0", "db@2.0.0"),
			listing: UpstreamListing{Packages: []UpstreamPackage{{Name: "web", Versions: []string{"1.0.0"}}}},
		},
		{
			name:    "an empty list of a package marks every held version",
			held:    held("lib@1.0.0", "lib@1.1.0!"),
			listing: UpstreamListing{Packages: []UpstreamPackage{{Name: "lib"}}},
			mark:    []string{"1.0.0"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mark, clear := upstreamChanges(tc.held, tc.listing)
			if got := keys(mark); !slices.Equal(got, nonNil(tc.mark)) {
				t.Errorf("marked %v, want %v", got, tc.mark)
			}
			if got := keys(clear); !slices.Equal(got, nonNil(tc.clear)) {
				t.Errorf("cleared %v, want %v", got, tc.clear)
			}
		})
	}
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
