package formattest_test

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
)

// TestR_ARCH_005_TheKitTakesAFormatServedAtFiles: a format whose protocol is /files/ and whose routes serve its remote and virtual
// reads (the fixture testformat.Files) passes the route ambiguity check, which runs Register's own checks on a private catalog, and the
// traversal check; checks 22 and 28 may be skipped for it, since a format without package names declares no catalogue and has no
// version to plan, while a format with package names and a remote adapter still may not skip them (Q-ARCH-1172, Q-REPO-545, ADR-410,
// R-GENERIC-023). Check 23 may be skipped by neither: a remote without package names runs its path variant (R-GENERIC-024).
func TestR_ARCH_005_TheKitTakesAFormatServedAtFiles(t *testing.T) {
	versionless := []formattest.Check{formattest.CheckCatalogue, formattest.CheckVersionPlan}
	fx := formattest.Fixture{Skip: map[formattest.Check]string{
		formattest.CheckCatalogue:   "no package names: no catalogue (Q-REPO-545)",
		formattest.CheckDelivery:    "no package names: no version a rule names",
		formattest.CheckVersionPlan: "no package names: no version to plan",
	}}
	rep := formattest.EvaluateChecks(testformat.Files{}, fx, append([]formattest.Check{formattest.CheckAmbiguity, formattest.CheckTraversal}, versionless...)...)
	if res := formattest.EvaluateChecks(testformat.Files{}, fx, formattest.CheckDelivery).Result(formattest.CheckDelivery); res.Passed() {
		t.Errorf("a format without package names and a remote adapter skipped check 23: %+v", res)
	}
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

// TestR_GENERIC_024_KitCheck23PathVariant: a format without package names runs check 23's path variant (R-CUR-001, R-GENERIC-024,
// Q-REPO-545). The fixture testformat.Files, whose remote's GET reads through the host's remote fetcher, passes it: with the section
// blocked/** blocked, blocked/x.bin answers the refusal with Cache-Control: no-store and the fake upstream records no request, and in
// mode onlyAllowed with ok/** allowed, ok/x.bin is served and other/x.bin refused. A route that answers without the engine fails it.
func TestR_GENERIC_024_KitCheck23PathVariant(t *testing.T) {
	fx := formattest.Fixture{Delivery: &formattest.DeliveryFixture{}}
	rep := formattest.EvaluateChecks(testformat.Files{Upstream: true}, fx, formattest.CheckDelivery)
	if got := strings.Join(rep.Result(formattest.CheckDelivery).Failures, "\n"); got != "" {
		t.Fatalf("check 23 fails:\n%s", got)
	}
	rep = formattest.EvaluateChecks(testformat.Files{}, fx, formattest.CheckDelivery)
	got := strings.Join(rep.Result(formattest.CheckDelivery).Failures, "\n")
	if !strings.Contains(got, "the file blocked/x.bin below the section blocked/** that a rule blocks answered 204, want 403") ||
		!strings.Contains(got, "the file other/x.bin in mode onlyAllowed") {
		t.Fatalf("a route that answers without the engine's rules does not fail check 23's path variant:\n%s", got)
	}
}
