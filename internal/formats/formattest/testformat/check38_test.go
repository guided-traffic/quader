package testformat_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
)

// TestR_BAS_013_KitCheck38: a route that names its signed-in caller passes check 38 as Volatile and no-store, and fails it with a kind a
// Bastion keeps or with an answer an HTTP cache may keep, also where the fixture lists the route in NoContent because it refuses the kit's
// anonymous caller; a format without such a route is skipped. Unit, in process, bytes.
func TestR_BAS_013_KitCheck38(t *testing.T) {
	fx := sharedFixture()
	fx.NoContent = maps.Clone(fx.NoContent)
	if fx.NoContent == nil {
		fx.NoContent = map[string]string{}
	}
	fx.NoContent["tf.whoami"] = "it answers 401 to the anonymous caller"
	check := func(f testformat.Format) formattest.Result {
		return formattest.EvaluateChecks(f, fx, formattest.CheckCaller).Result(formattest.CheckCaller)
	}
	if res := check(testformat.New()); len(res.Failures) != 0 || !strings.Contains(res.Skipped, "no route of the format") {
		t.Errorf("a format whose answers name no caller: %+v, want it skipped", res)
	}
	if res := check(testformat.With(testformat.NamesCaller)); !res.Passed() || res.Skipped != "" {
		t.Errorf("a Volatile route that names its caller: %+v, want it judged and passed", res)
	}
	for defect, want := range map[testformat.Defect]string{
		testformat.WhoamiComputed: "make the route Volatile",
		testformat.WhoamiPublic:   "says Cache-Control: public",
	} {
		res := check(testformat.With(testformat.NamesCaller, testformat.Option(defect)))
		if got := strings.Join(res.Failures, "\n"); len(res.Failures) != 1 || !strings.Contains(got, want) {
			t.Errorf("%s: %q, want one failure that says %q", defect, got, want)
		}
	}
}
