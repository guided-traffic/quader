package testformat_test

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
)

// TestR_ARCH_015_Check9HoldsTheExemptionFromLocalDocument: a fixture that says the merged-metadata cache never asks LocalDocument
// (Fixture.NoLocalDocument) is held to it, so the exemption cannot hide a LocalDocument that renders a document at a stale revision:
// the test format's LocalDocument renders one, and check 9 fails it with the exemption and passes it without.
func TestR_ARCH_015_Check9HoldsTheExemptionFromLocalDocument(t *testing.T) {
	check9 := func(noLocal string) formattest.Result {
		fx := sharedFixture() // a copy; NoLocalDocument is replaced, never written through
		fx.NoLocalDocument = noLocal
		return formattest.EvaluateChecks(testformat.New(), fx, formattest.CheckRevision).Result(formattest.CheckRevision)
	}
	res := check9("the kit's test")
	if got := strings.Join(res.Failures, "\n"); res.Passed() || !strings.Contains(got, `LocalDocument renders the document of "left-pad", and Fixture.NoLocalDocument says`) {
		t.Fatalf("check 9 with the exemption: %s", got)
	}
	if res := check9(""); !res.Passed() {
		t.Fatalf("check 9 without the exemption: %+v", res)
	}
}
