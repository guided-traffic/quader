package testformat_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
)

// TestR_REPO_029_KitCheck24: a remote whose upstream deleted a package keeps serving what its cache holds of it (repositories-and-proxy.md
// R-REPO-029, Q-REPO-494). The test format passes check 24; with HidesDeletedPackage, a document handler that answers 404 when the engine
// says the upstream deleted the package, it fails check 24 and no other check. That the formats with the class remote pass it is each
// format's conformance test. Unit, the kit's in-memory host, tarballs of a few hundred bytes; milliseconds.
func TestR_REPO_029_KitCheck24(t *testing.T) {
	notInspect := slices.DeleteFunc(formattest.Checks(), func(c formattest.Check) bool { return c == formattest.CheckInspect })
	t.Run("R-REPO-029 the test format passes check 24", func(t *testing.T) {
		res := formattest.EvaluateChecks(testformat.New(), sharedFixture(), formattest.CheckUpstreamDeleted).Result(formattest.CheckUpstreamDeleted)
		if !res.Passed() {
			t.Fatalf("check 24 fails: %v", res.Failures)
		}
	})
	t.Run("R-REPO-029 a document that hides a package its upstream deleted fails check 24 and no other check", func(t *testing.T) {
		rep := formattest.EvaluateChecks(testformat.With(testformat.HidesDeletedPackage), sharedFixture(), notInspect...)
		if failed := rep.Failed(); !slices.Equal(failed, []formattest.Check{formattest.CheckUpstreamDeleted}) {
			t.Fatalf("failed checks = %v, want [24]:\n%v", failed, rep)
		}
		want := "document left-pad of a package the upstream deleted answered 404, want 200 with the stored copy"
		if got := strings.Join(rep.Result(formattest.CheckUpstreamDeleted).Failures, "\n"); !strings.Contains(got, want) {
			t.Fatalf("failures do not say %q:\n%s", want, got)
		}
	})
}
