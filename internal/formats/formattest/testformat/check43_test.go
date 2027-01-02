package testformat_test

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
)

// TestR_REPO_025_KitCheck43: a format that refuses what it finds in no row with the refusal of the document the object store did not take
// passes check 43; one that answers 404 or a list without versions fails it, and so do a fixture whose gap names no heading, one whose gap
// is closed or asks nothing, and a format with the class remote and no Delivery fixture. Unit, in process, documents of some bytes,
// milliseconds.
func TestR_REPO_025_KitCheck43(t *testing.T) {
	with := func(gaps map[string]string) formattest.Fixture {
		fx := sharedFixture()
		d := *fx.Delivery
		d.NeverStored = gaps
		fx.Delivery = &d
		return fx
	}
	none := sharedFixture()
	none.Delivery = nil
	const file, gap = "left-pad/-/left-pad-1.0.0.tgz", "says so in other words (remote-repositories.md H-1)"
	missing := map[string]string{file: gap, "left-pad/-/left-pad-2.0.0.tgz": gap}
	for _, c := range []struct {
		name string
		f    formats.Format
		fx   formattest.Fixture
		want string // "" for a passed check
	}{
		{"a format that refuses what no row names", testformat.New(), sharedFixture(), ""},
		{"a file answered 404", testformat.With(testformat.MissesUnstored), sharedFixture(), file + " of a document the object store did not take answered 404"},
		{"a file answered 404 as a documented gap", testformat.With(testformat.MissesUnstored), with(missing), ""},
		{"a list without versions", testformat.With(testformat.EmptiesUnstored), sharedFixture(), "left-pad of a document the object store did not take answered 200"},
		{"a gap without a heading", testformat.With(testformat.MissesUnstored), with(map[string]string{file: "later"}), "without the H-<n> of the documented gap"},
		{"a gap that is closed", testformat.New(), with(missing), "the entry goes"},
		{"a gap of a path nobody asks", testformat.New(), with(map[string]string{"other": gap}), "which check 43 does not ask"},
		{"no fixture", testformat.New(), none, "no Delivery fixture"},
	} {
		res := formattest.EvaluateChecks(c.f, c.fx, formattest.CheckNeverStored).Result(formattest.CheckNeverStored)
		got := strings.Join(res.Failures, "\n")
		if c.want == "" && !res.Passed() || !strings.Contains(got, c.want) {
			t.Errorf("%s: %+v, want it passed or a failure that says %q", c.name, res, c.want)
		}
	}
}
