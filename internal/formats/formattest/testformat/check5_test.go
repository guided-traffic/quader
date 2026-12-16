package testformat_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
)

// TestR_REPO_020_KitCheck5AMemberThatCannotBeAsked: a remote member the core could not ask brings no part, and the merge of the others,
// one part or more, keeps the source rule and is answered with the core's partial mark (repositories-and-proxy.md R-REPO-020). The test
// format passes check 5, and each defect fails it and no other check. That npm, NuGet, OCI, Debian and Ansible Galaxy pass it is each
// format's TestR_ARCH_010_Conformance; what the core does with the member (it leaves the part out, marks the result partial and does not
// cache it) is internal/virtual's TestR_REPO_020_PartialMerge.
func TestR_REPO_020_KitCheck5AMemberThatCannotBeAsked(t *testing.T) {
	notInspect := slices.DeleteFunc(formattest.Checks(), func(c formattest.Check) bool { return c == formattest.CheckInspect })
	base := sharedFixture()
	t.Run("R-REPO-020 the test format passes check 5", func(t *testing.T) {
		rep := formattest.EvaluateChecks(testformat.New(), base, formattest.CheckMerge)
		if got := strings.Join(rep.Result(formattest.CheckMerge).Failures, "\n"); got != "" {
			t.Fatalf("check 5 fails:\n%s", got)
		}
	})
	for _, c := range []struct {
		name   string
		defect testformat.Defect
		match  string
	}{
		{
			"R-REPO-020 a merge that fails without a member the core could not ask", testformat.MergeNeedsEveryMember,
			`merge case "a local and a remote member, without remote-a": Merge fails (internal: A member's position names no part of the merge.)`,
		},
		{
			"R-REPO-020 a merged document answered without the partial mark", testformat.DropsPartialMark,
			`the partial merge is answered with Cache-Status "", want the core's "quader; detail=partial"`,
		},
	} {
		t.Run(c.name+" fails check 5 and no other check", func(t *testing.T) {
			rep := formattest.EvaluateChecks(testformat.With(c.defect), base, notInspect...)
			if failed := rep.Failed(); !slices.Equal(failed, []formattest.Check{formattest.CheckMerge}) {
				t.Fatalf("failed checks = %v, want [5]:\n%v", failed, rep)
			}
			if got := strings.Join(rep.Result(formattest.CheckMerge).Failures, "\n"); !strings.Contains(got, c.match) {
				t.Fatalf("failures do not say %q:\n%s", c.match, got)
			}
		})
	}
}

// TestR_REPO_020_KitChecks5And21AHandlerThatAbandonsTheMerge: a virtual handler that asks the core for the merge and answers a failure of
// its own instead of the document (AbandonsMerge, as Maven's and Go's handlers did on the kit's virtual Host while it had no members)
// fails check 5's partial mark and check 21's virtual class by the merge it asked for (repositories-and-proxy.md R-REPO-020, bastion.md
// R-BAS-086, architecture.md Q-ARCH-1305), and no other check. Before that guard both checks read a status of 500 as a document the
// Host could not serve and compared nothing. Unit, the kit's in-memory host, member documents of a few dozen bytes; milliseconds.
func TestR_REPO_020_KitChecks5And21AHandlerThatAbandonsTheMerge(t *testing.T) {
	notInspect := slices.DeleteFunc(formattest.Checks(), func(c formattest.Check) bool { return c == formattest.CheckInspect })
	rep := formattest.EvaluateChecks(testformat.With(testformat.AbandonsMerge), sharedFixture(), notInspect...)
	if failed, want := rep.Failed(), []formattest.Check{formattest.CheckMerge, formattest.CheckPackageShape}; !slices.Equal(failed, want) {
		t.Fatalf("failed checks = %v, want %v:\n%v", failed, want, rep)
	}
	for check, want := range map[formattest.Check]string{
		formattest.CheckMerge:        "the handler asked the core for the partial merge and answered 500",
		formattest.CheckPackageShape: "asked the core for the merged document and was not answered whole",
	} {
		if got := strings.Join(rep.Result(check).Failures, "\n"); !strings.Contains(got, want) {
			t.Errorf("check %d's failures do not say %q:\n%s", check, want, got)
		}
	}
}
