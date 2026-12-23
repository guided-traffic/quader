package testformat_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
)

// TestR_STOR_022_KitCheck36: a file deleted twice comes back whole, and the purge of one deletion takes nothing of another. The test format
// passes check 36, also where its publish refuses coordinates that lie in the trash can and where a document carries a checksum over the
// publish times; a format that purges by the coordinates in a path fails it and no other check, and one that stores the coordinates again
// without a fixture that does so with other bytes is told. That every real format passes it is its TestR_ARCH_010_Conformance. Unit tier,
// in process, files of 200 bytes, a tenth of a second.
func TestR_STOR_022_KitCheck36(t *testing.T) {
	fx := sharedFixture()
	result := func(t *testing.T, f testformat.Format, fx formattest.Fixture) formattest.Result {
		t.Helper()
		return formattest.EvaluateChecks(f, fx, formattest.CheckTrashTwice).Result(formattest.CheckTrashTwice)
	}
	t.Run("R-STOR-022 the test format passes check 36", func(t *testing.T) {
		if res := result(t, testformat.New(), fx); !res.Passed() {
			t.Fatalf("check 36 = %+v", res)
		}
	})
	t.Run("R-STOR-022 a publish that refuses the coordinates in the trash can passes check 36", func(t *testing.T) {
		refusing := fx
		first := fx.Again.First
		store := func(h *formattest.Host) error {
			if h.Trashed("left-pad/-/left-pad-1.0.0.tgz") {
				return errs.E(errs.Conflict, errs.CodeConflict, "The version lies in the trash can.")
			}
			return first(h)
		}
		refusing.Again = &formattest.AgainFixture{First: store, Second: store}
		if res := result(t, testformat.New(), refusing); !res.Passed() {
			t.Fatalf("check 36 = %+v", res)
		}
	})
	t.Run("R-STOR-022 a checksum over the publish times differs in no history", func(t *testing.T) {
		if res := result(t, testformat.With(testformat.DigestsPublishTimes), fx); !res.Passed() {
			t.Fatalf("check 36 = %+v", res)
		}
	})
	t.Run("R-STOR-022 purge-by-coordinates fails check 36 and no other check", func(t *testing.T) {
		notInspect := slices.DeleteFunc(formattest.Checks(), func(c formattest.Check) bool { return c == formattest.CheckInspect })
		rep := formattest.EvaluateChecks(testformat.With(testformat.PurgeByCoordinates), fx, notInspect...)
		if failed := rep.Failed(); !slices.Equal(failed, []formattest.Check{formattest.CheckTrashTwice}) {
			t.Fatalf("failed checks = %v, want check 36 alone:\n%v", failed, rep)
		}
		got := strings.Join(rep.Result(formattest.CheckTrashTwice).Failures, "\n")
		if !strings.Contains(got, "store, trash, again, purge 1: the repository does not end as after again") {
			t.Fatalf("the failures do not name the history:\n%s", got)
		}
	})
	t.Run("R-STOR-022 a format that stores the coordinates again needs the fixture Again", func(t *testing.T) {
		without := fx
		without.Again = nil
		if got := strings.Join(result(t, testformat.New(), without).Failures, "\n"); !strings.Contains(got, "its fixture has no Again") {
			t.Fatalf("failures = %q", got)
		}
	})
}
