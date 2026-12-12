package formattest_test

import (
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
)

// TestR_ARCH_005_TheKitTakesAFormatServedAtFiles: a format whose protocol is /files/ and whose routes serve its remote and virtual
// reads (the fixture testformat.Files) passes the route ambiguity check, which runs Register's own checks on a private catalog, and the
// traversal check; checks 22, 23 and 28 may be skipped for it, since a format without package names declares no catalogue, has no
// version a rule names and no version to plan, while a format with package names and a remote adapter still may not skip them
// (Q-ARCH-1172, Q-REPO-545, ADR-410, R-GENERIC-023).
func TestR_ARCH_005_TheKitTakesAFormatServedAtFiles(t *testing.T) {
	versionless := []formattest.Check{formattest.CheckCatalogue, formattest.CheckDelivery, formattest.CheckVersionPlan}
	fx := formattest.Fixture{Skip: map[formattest.Check]string{
		formattest.CheckCatalogue:   "no package names: no catalogue (Q-REPO-545)",
		formattest.CheckDelivery:    "no package names: no version a rule names",
		formattest.CheckVersionPlan: "no package names: no version to plan",
	}}
	rep := formattest.EvaluateChecks(testformat.Files{}, fx, append([]formattest.Check{formattest.CheckAmbiguity, formattest.CheckTraversal}, versionless...)...)
	for _, c := range []formattest.Check{formattest.CheckAmbiguity, formattest.CheckTraversal} {
		if res := rep.Result(c); !res.Passed() || res.Skipped != "" {
			t.Errorf("%v: %+v", c, res)
		}
	}
	for _, c := range versionless {
		if res := rep.Result(c); res.Skipped == "" || len(res.Failures) != 0 {
			t.Errorf("%v: %+v", c, res)
		}
		if res := formattest.EvaluateChecks(testformat.New(), fx, c).Result(c); res.Passed() {
			t.Errorf("a format with package names and a remote adapter skipped %v: %+v", c, res)
		}
	}
	if !testformat.New().Descriptor().PackageNames || testformat.New().Remote() == nil {
		t.Fatal("the kit's test format no longer has package names and a remote adapter")
	}
}
