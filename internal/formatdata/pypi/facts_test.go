package pypi

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/packages/dependents"
	"github.com/guided-traffic/quader/internal/packages/runtimes"
)

// TestR_VULN_038_APyPIVersionDeclaresRequiresPython: the extractor of the runtime a PyPI version declares (Requires-Python of its first
// file, as stored): a PEP 440 specifier set as written; none, and one pip would ignore because PEP 440 does not read it, declare nothing.
// Literals, microseconds.
func TestR_VULN_038_APyPIVersionDeclaresRequiresPython(t *testing.T) {
	python := func(s string) []runtimes.Need { return []runtimes.Need{{Product: "python", Declared: s}} }
	for in, want := range map[string][]runtimes.Need{
		">=3.8":     python(">=3.8"),
		">=3.8,<4":  python(">=3.8,<4"),
		" ~=3.10 ":  python("~=3.10"),
		"!=3.9.*":   python("!=3.9.*"),
		"":          nil,
		">=3.8,,<4": python(">=3.8,,<4"),
		">3.8.*":    nil,
		"python3":   nil,
	} {
		if got := Runtimes(in); !slices.Equal(got, want) {
			t.Errorf("%q: %v, want %v", in, got, want)
		}
	}
}

// TestR_API_086_APyPIVersionDependsOnItsRequiresDist: a Requires-Dist line is a row of its normalized project with the specifier set as
// its range, a direct reference's range is "@ <url>", and a line PEP 508 does not read is no row. Literals, microseconds.
func TestR_API_086_APyPIVersionDependsOnItsRequiresDist(t *testing.T) {
	got := Dependencies([]string{
		"Requests (>=2.8.1,<3)", `rich[jupyter]>=13; extra == "pretty"`, "acme_core @ https://files.example/acme_core-1.0.tar.gz", "zope.interface",
		">=1 broken",
	})
	want := []dependents.Dependency{
		{Name: "requests", Range: ">=2.8.1,<3"},
		{Name: "rich", Range: ">=13"},
		{Name: "acme-core", Range: "@ https://files.example/acme_core-1.0.tar.gz"},
		{Name: "zope-interface"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("%+v, want %+v", got, want)
	}
}
