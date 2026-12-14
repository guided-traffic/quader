package testformat_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
)

// TestR_STOR_045_KitCheck34: a format whose remote fill writes rows it parsed from a metadata document states it (Descriptor.DocumentRows)
// and drops them with the document (formats.DocumentRowsDropper), so the task remote-cache-cleanup takes them with the cache entry
// (storage.md R-STOR-045, Q-STOR-787). The test format, which states nothing, skips check 34 with the reason; with DropsDocumentRows it
// passes check 34 and every other check; the defect KeepsDocumentRows, the statement without the hook, and DropsUndeclaredRows, the hook
// without the statement, each fail check 34 and no other check. That npm, Helm and Debian pass it is their TestR_ARCH_010_Conformance.
// Unit tier, in process, no data: every check but check 6 runs, a few hundred milliseconds.
func TestR_STOR_045_KitCheck34(t *testing.T) {
	notInspect := slices.DeleteFunc(formattest.Checks(), func(c formattest.Check) bool { return c == formattest.CheckInspect })
	fx := sharedFixture()
	t.Run("R-STOR-045 a format that states no rows of its documents skips check 34", func(t *testing.T) {
		res := formattest.EvaluateChecks(testformat.New(), fx, formattest.CheckDocumentRows).Result(formattest.CheckDocumentRows)
		if len(res.Failures) != 0 || !strings.Contains(res.Skipped, "does not state that its remote fill writes rows") {
			t.Fatalf("check 34 = %+v, want it skipped", res)
		}
	})
	t.Run("R-STOR-045 a format that states the rows and drops them passes check 34 and every other check", func(t *testing.T) {
		rep := formattest.EvaluateChecks(testformat.With(testformat.DropsDocumentRows), fx, notInspect...)
		if failed := rep.Failed(); len(failed) != 0 {
			t.Fatalf("failed checks = %v:\n%v", failed, rep)
		}
		if res := rep.Result(formattest.CheckDocumentRows); res.Skipped != "" {
			t.Fatalf("check 34 is skipped: %s", res.Skipped)
		}
	})
	for _, c := range []struct {
		defect testformat.Defect
		says   string
	}{
		{testformat.KeepsDocumentRows, "has no DocumentRowsDropper"},
		{testformat.DropsUndeclaredRows, "does not state Descriptor.DocumentRows"},
	} {
		t.Run("R-STOR-045 "+string(c.defect)+" fails check 34 and no other check", func(t *testing.T) {
			rep := formattest.EvaluateChecks(testformat.With(c.defect), fx, notInspect...)
			if failed := rep.Failed(); !slices.Equal(failed, []formattest.Check{formattest.CheckDocumentRows}) {
				t.Fatalf("failed checks = %v, want check 34 alone:\n%v", failed, rep)
			}
			if got := strings.Join(rep.Result(formattest.CheckDocumentRows).Failures, "\n"); !strings.Contains(got, c.says) {
				t.Fatalf("failures do not say %q:\n%s", c.says, got)
			}
		})
	}
}
