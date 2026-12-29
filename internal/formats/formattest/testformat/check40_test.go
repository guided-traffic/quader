package testformat_test

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
)

// TestR_UI_221_KitCheck40: a format whose package files carry scripts passes check 40 when the host keeps what the fixture names, and
// fails it when it keeps other text, keeps none, or has no fixture; a fixture of a format that carries none fails, and such a format is
// skipped. Unit, in process, files of 200 bytes, milliseconds.
func TestR_UI_221_KitCheck40(t *testing.T) {
	with := sharedFixture()
	with.Scripts = testformat.ScriptsFixture()
	keeps, cuts := testformat.KeepsScripts, testformat.Option(testformat.CutsScripts)
	check := func(f formats.Format, fx formattest.Fixture) formattest.Result {
		return formattest.EvaluateChecks(f, fx, formattest.CheckScripts).Result(formattest.CheckScripts)
	}
	if res := check(testformat.With[testformat.Option](), sharedFixture()); len(res.Failures) != 0 || !strings.Contains(res.Skipped, "carry no scripts") {
		t.Errorf("a format without scripts: %+v, want it skipped", res)
	}
	if res := check(testformat.Carrying(testformat.With(keeps)), with); !res.Passed() || res.Skipped != "" {
		t.Errorf("a format whose scripts are kept: %+v, want it judged and passed", res)
	}
	for _, c := range []struct {
		name string
		f    formats.Format
		fx   formattest.Fixture
		want string
	}{
		{"no fixture", testformat.Carrying(testformat.With(keeps)), sharedFixture(), "its fixture has no Scripts"},
		{"a fixture without the interface", testformat.With(keeps), with, "does not implement formats.ScriptCarrier"},
		{"nothing handed over", testformat.Carrying(testformat.With[testformat.Option]()), with, `are "pending"`},
		{"a cut text", testformat.Carrying(testformat.With(keeps, cuts)), with, "the file yields the scripts"},
	} {
		if got := strings.Join(check(c.f, c.fx).Failures, "\n"); !strings.Contains(got, c.want) {
			t.Errorf("%s: %q, want a failure that says %q", c.name, got, c.want)
		}
	}
}
