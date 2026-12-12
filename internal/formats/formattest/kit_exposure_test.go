package formattest_test

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
)

// minimumRange is an exposure adapter whose range is ">=N" over whole numbers; each flag breaks one rule check 29 holds it to.
type minimumRange struct{ flag string }

func (m minimumRange) ValidateRange(expr string) error {
	if m.flag == "accepts-all" {
		return nil
	}
	if _, ok := m.minimum(expr); !ok {
		return errors.New("not >=N")
	}
	return nil
}

func (minimumRange) minimum(expr string) (int, bool) {
	rest, ok := strings.CutPrefix(expr, ">=")
	n, err := strconv.Atoi(rest)
	return n, ok && err == nil
}

func (m minimumRange) InRange(v, expr string) bool {
	if m.flag == "admits-all" {
		return true
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return m.flag == "admits-junk"
	}
	lo, ok := m.minimum(expr)
	return ok && n >= lo
}

func (minimumRange) Dimensions() formats.ExposureDimensions {
	return formats.ExposureDimensions{Packages: true, Versions: true}
}

// exposureFormat is the test format with an exposure adapter and a view adapter of its own.
type exposureFormat struct {
	testformat.Format
	x formats.ExposureAdapter
}

func (e exposureFormat) Exposure() formats.ExposureAdapter { return e.x }
func (e exposureFormat) View() formats.ViewAdapter         { return &memView{} }

// TestR_EP_018_KitCheck29: a format whose exposure adapter misplaces a version, accepts a refused text, admits a version by a refused
// text or by a range admits what the catalog's versioning calls no version fails check 29; a fixture missing for an adapter that
// narrows versions, or given for a format without one, fails it too, and a sound adapter passes.
func TestR_EP_018_KitCheck29(t *testing.T) {
	fixture := func(in ...string) formattest.Fixture {
		return formattest.Fixture{Exposure: &formattest.ExposureFixture{
			Ranges:  []formattest.ExposureRange{{Range: ">=3", In: append([]string{"3", "12"}, in...), Out: []string{"2", "0"}}},
			Refused: []string{"3", ">=x", "<=3"},
		}}
	}
	cases := []struct {
		name string
		f    formats.Format
		fx   formattest.Fixture
		pass bool
		// says is a part of the failure the case is about.
		says string
	}{
		{"a sound adapter", exposureFormat{testformat.New(), minimumRange{}}, fixture(), true, ""},
		{"InRange ignores the range", exposureFormat{testformat.New(), minimumRange{"admits-all"}}, fixture(), false, "places the version outside"},
		{"ValidateRange accepts every text", exposureFormat{testformat.New(), minimumRange{"accepts-all"}}, fixture(), false, "accepts a text"},
		{"a range admits what is no version", exposureFormat{testformat.New(), minimumRange{"admits-junk"}}, fixture("no version!"), false, "calls no version"},
		{"no fixture for an adapter that narrows versions", exposureFormat{testformat.New(), minimumRange{}}, formattest.Fixture{}, false, "names no ranges"},
		{"a fixture for a format without an adapter", testformat.New(), fixture(), false, "narrows no versions"},
		{"no adapter and no fixture", testformat.New(), formattest.Fixture{}, true, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res := formattest.EvaluateChecks(c.f, c.fx, formattest.CheckExposure).Result(formattest.CheckExposure)
			if res.Passed() != c.pass || !strings.Contains(strings.Join(res.Failures, "\n"), c.says) {
				t.Fatalf("passed %v, want %v failing with %q: %v", res.Passed(), c.pass, c.says, res.Failures)
			}
		})
	}
	if res := formattest.EvaluateChecks(testformat.New(), formattest.Fixture{Skip: map[formattest.Check]string{formattest.CheckExposure: "none"}},
		formattest.CheckExposure).Result(formattest.CheckExposure); res.Passed() {
		t.Fatal("a skipped check 29 passes")
	}
}
