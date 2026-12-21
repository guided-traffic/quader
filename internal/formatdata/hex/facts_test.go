package hex

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/hex/rows"
	"github.com/guided-traffic/quader/internal/packages/dependents"
)

// TestR_HEX_024_TheDependenciesAreTheRequirements: a release depends on each package its requirements name, by its name as written and
// not by its app, the range the requirement as written, an optional one of the kind optional; a name no repository could hold is no
// row. Values only, microseconds.
func TestR_HEX_024_TheDependenciesAreTheRequirements(t *testing.T) {
	got := Dependencies([]rows.Requirement{
		{Name: "plug", Requirement: "~> 1.15"},
		{Name: "jason", Requirement: ">= 1.0.0 and < 2.0.0", Optional: true, App: "json"},
		{Name: "addressBook"},
		{Name: "no/name", Requirement: "~> 1.0"},
	})
	want := []dependents.Dependency{
		{Name: "plug", Range: "~> 1.15"}, {Name: "jason", Kind: "optional", Range: ">= 1.0.0 and < 2.0.0"}, {Name: "addressBook"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("dependencies %+v, want %+v", got, want)
	}
}
