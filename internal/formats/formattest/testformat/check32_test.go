package testformat_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
)

// TestR_REPO_044_KitCheck32: a format that declares pass-through answers the file a remote with cache.storeArtifacts false passes
// through from the engine's answer and keeps no copy (repositories-and-proxy.md R-REPO-044). The test format, which serves its remote's
// files from the rows its seed stored, is skipped with that reason, and fails check 32 and no other without it (SilentAboutPassThrough); with PassesThrough it passes check 32 and every other check; the
// defect ReadsStoredCopy, which declares pass-through and serves its remote's files from the store alone, fails check 32 and no other
// check, and ChecksStoredCopy, whose fill check reads a file its gate had the engine fetch from the store, fails check 32, and check 43 with it. That generic passes it is its TestR_ARCH_010_Conformance. Unit tier, in process, the fixture's tarball of a few hundred bytes.
func TestR_REPO_044_KitCheck32(t *testing.T) {
	notInspect := slices.DeleteFunc(formattest.Checks(), func(c formattest.Check) bool { return c == formattest.CheckInspect })
	fx := sharedFixture()
	check32 := func(rep formattest.Report) string {
		return strings.Join(rep.Result(formattest.CheckPassThrough).Failures, "\n")
	}
	t.Run("R-REPO-044 a format that neither declares pass-through nor says why not fails check 32 and no other check", func(t *testing.T) {
		rep := formattest.EvaluateChecks(testformat.With(testformat.SilentAboutPassThrough), fx, notInspect...)
		if failed := rep.Failed(); !slices.Equal(failed, []formattest.Check{formattest.CheckPassThrough}) {
			t.Fatalf("failed checks = %v, want check 32 alone:\n%v", failed, rep)
		}
		if got, want := check32(rep), "say in NoPassThrough why a remote needs a stored copy"; !strings.Contains(got, want) {
			t.Fatalf("failures do not say %q:\n%s", want, got)
		}
	})
	t.Run("R-REPO-044 a format that says why it cannot pass through skips check 32 with its reason", func(t *testing.T) {
		res := formattest.EvaluateChecks(testformat.New(), fx, formattest.CheckPassThrough).Result(formattest.CheckPassThrough)
		if len(res.Failures) != 0 || !strings.Contains(res.Skipped, testformat.New().Descriptor().NoPassThrough) {
			t.Fatalf("check 32 = %+v, want it skipped with the format's reason", res)
		}
	})
	t.Run("R-REPO-044 a format that answers the engine's answer passes check 32 and every other check", func(t *testing.T) {
		rep := formattest.EvaluateChecks(testformat.With(testformat.PassesThrough), fx, notInspect...)
		if failed := rep.Failed(); len(failed) != 0 {
			t.Fatalf("failed checks = %v:\n%v", failed, rep)
		}
		if res := rep.Result(formattest.CheckPassThrough); res.Skipped != "" {
			t.Fatalf("check 32 is skipped: %s", res.Skipped)
		}
	})
	t.Run("R-REPO-044 a format whose fill check reads a stored file fails checks 32 and 43", func(t *testing.T) {
		kept := probingFixture(fx)
		seed := kept.Delivery.Seed
		kept.Delivery.Seed = func(h *formattest.Host) error { // what a remote that keeps its files holds; PassSeed says nothing of it
			for _, v := range []string{"1.0.0", "2.0.0"} {
				h.FormatData(testformat.ID).(testformat.Store).KeepFile(testformat.SigPath("left-pad/-/left-pad-" + v + ".tgz"))
			}
			return seed(h)
		}
		rep := formattest.EvaluateChecks(testformat.With(testformat.ChecksStoredCopy), kept, notInspect...)
		if failed := rep.Failed(); !slices.Equal(failed, []formattest.Check{formattest.CheckPassThrough, formattest.CheckNeverStored}) {
			t.Fatalf("failed checks = %v, want checks 32 and 43:\n%v", failed, rep)
		}
		if got, want := check32(rep), "the format's fill check"; !strings.Contains(got, want) {
			t.Fatalf("failures do not say %q:\n%s", want, got)
		}
	})
	t.Run("R-REPO-044 a format that reads the stored copy fails check 32 and no other check", func(t *testing.T) {
		rep := formattest.EvaluateChecks(testformat.With(testformat.ReadsStoredCopy), fx, notInspect...)
		if failed := rep.Failed(); !slices.Equal(failed, []formattest.Check{formattest.CheckPassThrough}) {
			t.Fatalf("failed checks = %v, want check 32 alone:\n%v", failed, rep)
		}
		if got, want := check32(rep), "without asking the remote engine for the file"; !strings.Contains(got, want) {
			t.Fatalf("failures do not say %q:\n%s", want, got)
		}
	})
}
