package conan

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/conan/recipe"
	"github.com/guided-traffic/quader/internal/packages/dependents"
)

// TestR_CONAN_027_TheDependenciesOfARecipeAreItsRequirements reads the rows of package_dependencies from a recipe revision's facts
// (R-API-086): each requirement the reader took with its kind, its name and its version or range with the user and channel, without the
// revision; a requirement that names no package or no version is no row, and neither is a recipe without facts. Bytes, microseconds.
func TestR_CONAN_027_TheDependenciesOfARecipeAreItsRequirements(t *testing.T) {
	facts, err := json.Marshal(recipe.Facts{Requirements: []recipe.Requirement{
		{Kind: recipe.Requires, Ref: "acme-core/[>=1.2 <2]"},
		{Kind: recipe.Requires, Ref: "zlib/1.3.1#b8bc2603263cf7eccbd6e17e66b0ed76"},
		{Kind: recipe.ToolRequires, Ref: "cmake/[>=3.20]@acme/stable"},
		{Kind: recipe.TestRequires, Ref: "Bad/1.0"},
		{Kind: recipe.BuildRequires, Ref: "nover/@acme"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	want := []dependents.Dependency{
		{Name: "acme-core", Kind: "requires", Range: "[>=1.2 <2]"},
		{Name: "zlib", Kind: "requires", Range: "1.3.1"},
		{Name: "cmake", Kind: "tool_requires", Range: "[>=3.20]@acme/stable"},
	}
	if got := Dependencies(facts); !slices.Equal(got, want) {
		t.Fatalf("Dependencies = %+v, want %+v", got, want)
	}
	if got := Dependencies(nil); got != nil {
		t.Fatalf("Dependencies(nil) = %+v", got)
	}
}
