package v1

import (
	"strings"
	"testing"

	_ "github.com/guided-traffic/quader/internal/formats/all"
)

// TestR_API_086_TheFiltersTakeTheLongestName: the package list's filters dependsOn and name take a package name of 1,024 bytes, the
// longest there is (Maven's), and namespace a text of that length (npm's scopes are the longest); of 1,025 bytes dependsOn and namespace
// refuse it, and in name it stands for nothing. Unit, strings of 1 KB, no request.
func TestR_API_086_TheFiltersTakeTheLongestName(t *testing.T) {
	maven, folder := []string{"maven"}, strings.Repeat("g", 200)+"."
	longest := strings.Repeat(folder, 5)
	longest += strings.Repeat("g", 1024-len(longest)-len(":lib")) + ":lib"

	if got, err := dependsOnFilter(maven, longest); err != nil || got != longest {
		t.Errorf("dependsOn refuses a name of 1,024 bytes: %v", err)
	}
	if _, err := dependsOnFilter(maven, "g"+longest); refusedValue(err) != "dependsOn" || !strings.Contains(err.Error(), "at most") {
		t.Errorf("dependsOn of 1,025 bytes: %v", err)
	}
	if got, err := namesFilter(maven, []string{longest, "g" + longest}); err != nil || len(got) != 1 || got[0] != longest {
		t.Errorf("name keeps %d of a name of 1,024 bytes and one of 1,025: %v", len(got), err)
	}
	scope := "@" + strings.Repeat("s", 1023)
	if got, err := namespaceFilter([]string{"npm"}, scope, ""); err != nil || got != scope+"/" {
		t.Errorf("namespace refuses 1,024 bytes: %v", err)
	}
	if _, err := namespaceFilter([]string{"npm"}, scope+"s", ""); refusedValue(err) != "namespace" || !strings.Contains(err.Error(), "at most") {
		t.Errorf("namespace of 1,025 bytes: %v", err)
	}
}
