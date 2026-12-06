package ansible

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/packages/runtimes"
)

// TestR_VULN_038_AnAnsibleVersionDeclaresRequiresAnsible: the extractor of the runtime a collection version declares (requires_ansible of
// meta/runtime.yml, as stored). Literals, microseconds.
func TestR_VULN_038_AnAnsibleVersionDeclaresRequiresAnsible(t *testing.T) {
	for requires, want := range map[string][]runtimes.Need{
		">=2.9,<2.11": {{Product: "ansible-core", Declared: ">=2.9,<2.11"}},
		">=2.15.0":    {{Product: "ansible-core", Declared: ">=2.15.0"}},
		"":            nil,
		"  ":          nil,
	} {
		if got := Runtimes(requires); !slices.Equal(got, want) {
			t.Errorf("%q: %v, want %v", requires, got, want)
		}
	}
}
