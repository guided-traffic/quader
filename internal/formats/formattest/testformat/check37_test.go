package testformat_test

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
)

// TestR_ARCH_010_KitCheck37: a login whose answer holds addresses drawn per start passes check 37, one that answers a name without a
// record otherwise fails it, and a format without an identity route is skipped. That npm and Conan pass is their conformance test. Unit,
// in process, bytes.
func TestR_ARCH_010_KitCheck37(t *testing.T) {
	check := func(f testformat.Format) formattest.Result {
		return formattest.EvaluateChecks(f, sharedFixture(), formattest.CheckIdentity).Result(formattest.CheckIdentity)
	}
	if res := check(testformat.New()); len(res.Failures) != 0 || !strings.Contains(res.Skipped, "no identity route") {
		t.Errorf("a format without a login: %+v, want it skipped", res)
	}
	if res := check(testformat.With(testformat.LogsIn)); !res.Passed() {
		t.Errorf("a login that answers from the address: %+v", res)
	}
	res := check(testformat.With(testformat.LogsIn, testformat.Option(testformat.TellsLoginNames)))
	if got := strings.Join(res.Failures, "\n"); !strings.Contains(got, "status 200 and 404") {
		t.Errorf("a login that tells names: %q, want the two statuses", got)
	}
}
