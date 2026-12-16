package formattest

import (
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_REPO_079_TheKitTakesAVersionAsDroppedOnlyFromAListThatSpeaksForIt holds the version case of check 24 to what a listing says:
// only a whole list of the package that covers the version and leaves it out, or a list of every package without the package, drops it.
func TestR_REPO_079_TheKitTakesAVersionAsDroppedOnlyFromAListThatSpeaksForIt(t *testing.T) {
	stable := func(v string) bool { return v != "2.0.0" }
	for _, c := range []struct {
		name string
		l    formats.VersionListing
		want bool
	}{
		{"a whole list without the version", formats.VersionListing{Packages: []formats.ListedPackage{{Name: "p", Versions: []string{"1.0.0"}}}}, true},
		{"a whole list with the version", formats.VersionListing{Packages: []formats.ListedPackage{{Name: "p", Versions: []string{"1.0.0", "2.0.0"}}}}, false},
		{"a partial list", formats.VersionListing{Packages: []formats.ListedPackage{{Name: "p", Versions: []string{"1.0.0"}}}, Partial: true}, false},
		{"a list that does not cover the version", formats.VersionListing{Packages: []formats.ListedPackage{{Name: "p", Versions: []string{"1.0.0"}, Covers: stable}}}, false},
		{"a list of another package", formats.VersionListing{Packages: []formats.ListedPackage{{Name: "q", Versions: []string{"1.0.0"}}}}, false},
		{"a list of every package without it", formats.VersionListing{Packages: []formats.ListedPackage{{Name: "q"}}, Every: true}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := (listing{c.l}).drops("p", "2.0.0"); got != c.want {
				t.Errorf("drops = %v, want %v", got, c.want)
			}
		})
	}
}
