package app

import (
	"maps"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	_ "github.com/guided-traffic/quader/internal/formats/all" // the formats the replica registers
	"github.com/guided-traffic/quader/internal/packages/runtimes"
)

// TestR_API_086_EveryFormatWithDependenciesHasItsRangeAndItsSource: a format declares that its versions name dependencies once, by
// formats.DependencyRanges (Q-API-490), and the task describe reads the dependencies of exactly those formats: each has a
// dependents.Source in the wiring, and no Source belongs to a format without the declaration. Unit, milliseconds, the registry.
func TestR_API_086_EveryFormatWithDependenciesHasItsRangeAndItsSource(t *testing.T) {
	var declared []string
	for _, f := range formats.List() {
		id := f.Descriptor().ID
		if formats.CapabilitiesFor(id).DependencyRanges != nil {
			declared = append(declared, string(id))
		}
	}
	slices.Sort(declared)
	wired := slices.Sorted(maps.Keys(dependencySources(nil)))
	if !slices.Equal(declared, wired) {
		t.Fatalf("formats with DependencyRanges %v, formats with a dependents.Source %v: the two are one list", declared, wired)
	}
	if len(declared) == 0 {
		t.Fatal("no format declares DependencyRanges")
	}
}

// TestR_VULN_038_EveryFormatThatDeclaresRuntimesHasItsSource: the task describe fills the runtimes of exactly the formats whose versions
// declare one in the table of internal/packages/runtimes, so a new format's declarations reach the versions stored before them.
func TestR_VULN_038_EveryFormatThatDeclaresRuntimesHasItsSource(t *testing.T) {
	if wired := slices.Sorted(maps.Keys(runtimeSources())); !slices.Equal(wired, runtimes.Formats()) {
		t.Fatalf("formats that declare runtimes %v, formats with a runtimes.Source %v: the two are one list", runtimes.Formats(), wired)
	}
}
