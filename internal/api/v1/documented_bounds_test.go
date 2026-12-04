package v1

import (
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/vuln/report"
)

// documentedMaxItems returns the maxItems of the array at the path below components.schemas of the embedded document.
func documentedMaxItems(t *testing.T, path ...string) int {
	t.Helper()
	var node any
	if err := yaml.Unmarshal(EmbeddedYAML(), &node); err != nil {
		t.Fatal(err)
	}
	for _, key := range append([]string{"components", "schemas"}, path...) {
		m, ok := node.(map[string]any)
		if !ok {
			t.Fatalf("%v: %q is not below an object", path, key)
		}
		node = m[key]
	}
	n, ok := node.(map[string]any)["maxItems"].(int)
	if !ok {
		t.Fatalf("%v: no maxItems", path)
	}
	return n
}

// TestR_LIM_045_TheDocumentedUsageRowsAreTheIntakesBound (Q-BAS-552): the document bounds a batch's usage rows by what the
// intake refuses beyond.
func TestR_LIM_045_TheDocumentedUsageRowsAreTheIntakesBound(t *testing.T) {
	if got := documentedMaxItems(t, "BastionDownloadsRequest", "properties", "usage", "properties", "rows"); got != iface.MaxUsageRows {
		t.Fatalf("usage rows: documented maxItems %d, the intake bounds %d", got, iface.MaxUsageRows)
	}
}

// TestR_VULN_020_TheDocumentedVersionsAreTheScopesBound: a package's report lists at most the versions one request decides.
func TestR_VULN_020_TheDocumentedVersionsAreTheScopesBound(t *testing.T) {
	if got := documentedMaxItems(t, "VulnerabilityPackageReport", "properties", "versions"); got != report.DefaultMaxScopeRows {
		t.Fatalf("package versions: documented maxItems %d, a request decides %d", got, report.DefaultMaxScopeRows)
	}
}
