package testformat_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
)

// TestR_STOR_020_KitCheck33: a format's keys that describe one file of a version (Descriptor.FileProperties, Q-UI-2065) lie below its
// property namespace (storage.md R-STOR-020). The test format, which declares none, skips check 33 with the reason; with DeclaresFileKey
// it passes check 33 and every other check; the defect FileKeyOutsideNamespace, a key outside the namespace, fails check 33 and check 1,
// whose Validate is Register's. That Terraform, the one format that declares file keys, passes it is its TestR_ARCH_010_Conformance. Unit
// tier, in process, no data: every check but check 6 runs, a few hundred milliseconds.
func TestR_STOR_020_KitCheck33(t *testing.T) {
	notInspect := slices.DeleteFunc(formattest.Checks(), func(c formattest.Check) bool { return c == formattest.CheckInspect })
	fx := sharedFixture()
	t.Run("R-STOR-020 a format that declares no file properties skips check 33", func(t *testing.T) {
		res := formattest.EvaluateChecks(testformat.New(), fx, formattest.CheckFileProperties).Result(formattest.CheckFileProperties)
		if len(res.Failures) != 0 || !strings.Contains(res.Skipped, "declares no file properties") {
			t.Fatalf("check 33 = %+v, want it skipped", res)
		}
	})
	t.Run("R-STOR-020 a file property below the namespace passes check 33 and every other check", func(t *testing.T) {
		rep := formattest.EvaluateChecks(testformat.With(testformat.DeclaresFileKey), fx, notInspect...)
		if failed := rep.Failed(); len(failed) != 0 {
			t.Fatalf("failed checks = %v:\n%v", failed, rep)
		}
		if res := rep.Result(formattest.CheckFileProperties); res.Skipped != "" {
			t.Fatalf("check 33 is skipped: %s", res.Skipped)
		}
	})
	t.Run("R-STOR-020 a file property outside the namespace fails check 33 and check 1", func(t *testing.T) {
		rep := formattest.EvaluateChecks(testformat.With(testformat.FileKeyOutsideNamespace), fx, notInspect...)
		want := []formattest.Check{formattest.CheckAmbiguity, formattest.CheckFileProperties}
		if failed := rep.Failed(); !slices.Equal(failed, want) {
			t.Fatalf("failed checks = %v, want %v:\n%v", failed, want, rep)
		}
		got := strings.Join(rep.Result(formattest.CheckFileProperties).Failures, "\n")
		if want := `the file property "os" is no key below the format's property namespace "tf."`; !strings.Contains(got, want) {
			t.Fatalf("failures do not say %q:\n%s", want, got)
		}
	})
}
