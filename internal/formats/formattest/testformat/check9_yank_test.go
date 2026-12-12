package testformat_test

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
)

// TestR_API_085_KitCheck9HoldsTheYank: a format that yanks (formats.Yanker) passes check 9 when a yank, a changed reason and an unyank
// each raise the package's revision and a repeat changes nothing; one whose yank leaves the revision fails it, since a client's cached
// package document would never learn of the yank; and a format that yanks without the fixture's Yank fails it rather than pass
// unexamined. What the management operation does around the format is internal/api/v1's TestR_API_085_* of yank_api_test.go.
func TestR_API_085_KitCheck9HoldsTheYank(t *testing.T) {
	check9 := func(f formats.Format, fx formattest.Fixture) formattest.Result {
		return formattest.EvaluateChecks(f, fx, formattest.CheckRevision).Result(formattest.CheckRevision)
	}
	t.Run("R-API-085 a yank that raises the revision passes check 9", func(t *testing.T) {
		f := testformat.New()
		if formats.CapabilitiesOf(f).Yanker == nil {
			t.Fatal("the test format yanks nothing: the check would pass vacuously")
		}
		if res := check9(f, testformat.Fixture()); !res.Passed() {
			t.Fatalf("check 9: %s", strings.Join(res.Failures, "\n"))
		}
	})
	t.Run("R-API-085 a yank that leaves the revision fails check 9", func(t *testing.T) {
		res := check9(testformat.With(testformat.YankWithoutRevision), testformat.Fixture())
		if got := strings.Join(res.Failures, "\n"); res.Passed() ||
			!strings.Contains(got, `yank: a yank with a reason leaves rev_seq of "left-pad"`) || !strings.Contains(got, "an unyank leaves rev_seq") {
			t.Fatalf("check 9: %s", got)
		}
	})
	t.Run("R-API-085 a format that yanks without the fixture's Yank fails check 9", func(t *testing.T) {
		fx := testformat.Fixture()
		fx.Yank = nil
		res := check9(testformat.New(), fx)
		if got := strings.Join(res.Failures, "\n"); res.Passed() || !strings.Contains(got, "the fixture has no Yank") {
			t.Fatalf("check 9: %s", got)
		}
	})
}
