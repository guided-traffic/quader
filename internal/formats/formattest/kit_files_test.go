package formattest_test

import (
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
)

// TestR_ARCH_005_TheKitTakesAFormatServedAtFiles: a format whose protocol is /files/ and whose routes serve its remote and virtual
// reads (the fixture testformat.Files) passes the route ambiguity check, which runs Register's own checks on a private catalog, and the
// traversal check; check 22 may be skipped for it, since a format without package names declares no catalogue, while a format with
// package names and a remote adapter still may not skip it (Q-ARCH-1172, Q-REPO-545, ADR-410).
func TestR_ARCH_005_TheKitTakesAFormatServedAtFiles(t *testing.T) {
	fx := formattest.Fixture{Skip: map[formattest.Check]string{formattest.CheckCatalogue: "no package names: no catalogue (Q-REPO-545)"}}
	rep := formattest.EvaluateChecks(testformat.Files{}, fx, formattest.CheckAmbiguity, formattest.CheckTraversal, formattest.CheckCatalogue)
	for _, c := range []formattest.Check{formattest.CheckAmbiguity, formattest.CheckTraversal} {
		if res := rep.Result(c); !res.Passed() || res.Skipped != "" {
			t.Errorf("%v: %+v", c, res)
		}
	}
	if res := rep.Result(formattest.CheckCatalogue); res.Skipped == "" || len(res.Failures) != 0 {
		t.Errorf("check 22: %+v", res)
	}
	if res := formattest.EvaluateChecks(testformat.New(), fx, formattest.CheckCatalogue).Result(formattest.CheckCatalogue); res.Passed() {
		t.Errorf("a format with package names and a remote adapter skipped check 22: %+v", res)
	}
	if !testformat.New().Descriptor().PackageNames || testformat.New().Remote() == nil {
		t.Fatal("the kit's test format no longer has package names and a remote adapter")
	}
}
