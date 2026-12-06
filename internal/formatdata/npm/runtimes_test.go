package npm

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/packages/runtimes"
)

// TestR_VULN_038_AnNPMVersionDeclaresEnginesNode: the extractor of the runtime an npm version declares (engines.node). One manifest of
// a few hundred bytes per case, microseconds.
func TestR_VULN_038_AnNPMVersionDeclaresEnginesNode(t *testing.T) {
	for manifest, want := range map[string][]runtimes.Need{
		`{"name":"a","version":"1.0.0","engines":{"node":"^14","npm":">=6"}}`: {{Product: "nodejs", Declared: "^14"}},
		`{"name":"a","version":"1.0.0","engines":{"node":">=0.10.0"}}`:        {{Product: "nodejs", Declared: ">=0.10.0"}},
		`{"name":"a","version":"1.0.0","engines":{"npm":">=6"}}`:              nil,
		`{"name":"a","version":"1.0.0","engines":["node >= 0.4"]}`:            nil,
		`{"name":"a","version":"1.0.0","engines":{"node":["0.4"]}}`:           nil,
		`{"name":"a","version":"1.0.0"}`:                                      nil,
		`not json`:                                                            nil,
	} {
		if got := Runtimes([]byte(manifest)); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", manifest, got, want)
		}
	}
}
