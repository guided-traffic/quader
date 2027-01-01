package all_test

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	_ "github.com/guided-traffic/quader/internal/formats/all"
)

// TestR_REPO_048_TheFormatsInWhichACopyHidesNothing: exactly these formats say that a copy of an upstream's version hides nothing of the
// upstream (catalog.Facts.VersionsFixed, Q-REPO-233980). Each of them never replaces a published version and merges the versions of a name
// from every member; a format added later that sets the fact shows both and is a change of this list. Unit, the registered descriptors,
// milliseconds.
func TestR_REPO_048_TheFormatsInWhichACopyHidesNothing(t *testing.T) {
	var got []string
	for _, f := range formats.List() {
		if d := f.Descriptor(); d.VersionsFixed {
			got = append(got, string(d.ID))
		}
	}
	slices.Sort(got)
	if want := []string{"cargo", "go", "npm", "nuget", "pub", "pypi"}; !slices.Equal(got, want) {
		t.Fatalf("formats with fixed versions: %v, want %v", got, want)
	}
}
