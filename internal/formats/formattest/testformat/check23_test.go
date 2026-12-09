package testformat_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
)

// TestR_CUR_003_KitCheck23: under a remote's rules, in mode allExceptBlocked and in mode onlyAllowed, the documents list the delivered
// versions alone, a package or a file the rules refuse answers the refusal of R-CUR-004, and a refused request asks the upstream nothing
// (remote-curation.md R-CUR-001, R-CUR-003, R-CUR-004). The test format passes check 23, and each defect fails it and no other check. That
// npm, NuGet, OCI, Debian and Ansible Galaxy pass it, and that generic and the ClamAV definitions skip it, is each format's
// TestR_ARCH_010_Conformance.
func TestR_CUR_003_KitCheck23(t *testing.T) {
	notInspect := slices.DeleteFunc(formattest.Checks(), func(c formattest.Check) bool { return c == formattest.CheckInspect })
	base := sharedFixture()
	t.Run("R-CUR-003 the test format passes check 23", func(t *testing.T) {
		rep := formattest.EvaluateChecks(testformat.New(), base, formattest.CheckDelivery)
		if got := strings.Join(rep.Result(formattest.CheckDelivery).Failures, "\n"); got != "" {
			t.Fatalf("check 23 fails:\n%s", got)
		}
	})
	for _, c := range []struct {
		name   string
		defect testformat.Defect
		match  string
	}{
		{
			"R-CUR-004 a tarball route that asks the upstream before the rules decide", testformat.AsksUpstreamBeforeRules,
			"the file left-pad/-/left-pad-2.0.0.tgz of the refused version asked the upstream before it was refused (exchange HEAD left-pad/-/left-pad-2.0.0.tgz)",
		},
		{
			"R-CUR-001 a package document that applies the rules in mode allExceptBlocked alone", testformat.IgnoresOnlyAllowed,
			"lists 2.0.0 under mode onlyAllowed with an allow of 1.0.0 alone",
		},
	} {
		t.Run(c.name+" fails check 23 and no other check", func(t *testing.T) {
			rep := formattest.EvaluateChecks(testformat.With(c.defect), base, notInspect...)
			if failed := rep.Failed(); !slices.Equal(failed, []formattest.Check{formattest.CheckDelivery}) {
				t.Fatalf("failed checks = %v, want [23]:\n%v", failed, rep)
			}
			if got := strings.Join(rep.Result(formattest.CheckDelivery).Failures, "\n"); !strings.Contains(got, c.match) {
				t.Fatalf("failures do not say %q:\n%s", c.match, got)
			}
		})
	}
}
