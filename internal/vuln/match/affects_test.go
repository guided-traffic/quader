package match

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/guided-traffic/quader/internal/vuln/advisory"
)

// dotted is a test adapter: versions are dotted numbers ("1.2.3"), compared field by field.
type dotted struct{}

func (dotted) Ecosystem() string                    { return "test" }
func (dotted) AdvisoryName(n string) (string, bool) { return strings.ToLower(n), n != "" }
func (dotted) AdvisoryVersion(v string) (string, bool) {
	if _, err := parse(v); err != nil {
		return "", false
	}
	return v, true
}

func parse(v string) ([]int, error) {
	var out []int
	for _, f := range strings.Split(v, ".") {
		n, err := strconv.Atoi(f)
		if err != nil {
			return nil, fmt.Errorf("not a version: %q", v)
		}
		out = append(out, n)
	}
	return out, nil
}

func (dotted) CompareVersions(a, b string) (int, error) {
	x, err := parse(a)
	if err != nil {
		return 0, err
	}
	y, err := parse(b)
	if err != nil {
		return 0, err
	}
	for i := range max(len(x), len(y)) {
		var p, q int
		if i < len(x) {
			p = x[i]
		}
		if i < len(y) {
			q = y[i]
		}
		if p != q {
			return map[bool]int{true: -1, false: 1}[p < q], nil
		}
	}
	return 0, nil
}

var _ Adapter = dotted{}

func ev(kind advisory.EventKind, v string) advisory.Event {
	return advisory.Event{Kind: kind, Version: v}
}

func rng(events ...advisory.Event) advisory.Range {
	return advisory.Range{Type: advisory.RangeEcosystem, Events: events}
}

// R-VULN-009: the OSV schema's evaluation over the format's order.
func TestR_VULN_009_Affects(t *testing.T) {
	introducedFixed := rng(ev("introduced", "1.0.0"), ev("fixed", "1.2.0"))
	cases := []struct {
		name    string
		e       advisory.Affected
		version string
		want    Result
	}{
		{"before introduced", advisory.Affected{Ranges: []advisory.Range{introducedFixed}}, "0.9.9", Result{}},
		{"at introduced", advisory.Affected{Ranges: []advisory.Range{introducedFixed}}, "1.0.0", Result{Affected: true, FixAvailable: true}},
		{"inside", advisory.Affected{Ranges: []advisory.Range{introducedFixed}}, "1.1.5", Result{Affected: true, FixAvailable: true}},
		{"at fixed", advisory.Affected{Ranges: []advisory.Range{introducedFixed}}, "1.2.0", Result{}},
		{"after fixed", advisory.Affected{Ranges: []advisory.Range{introducedFixed}}, "2.0.0", Result{}},
		{"zero introduced, last_affected: at the bound", advisory.Affected{Ranges: []advisory.Range{rng(ev("introduced", "0"), ev("last_affected", "2.0.0"))}}, "2.0.0", Result{Affected: true}},
		{"zero introduced, last_affected: above", advisory.Affected{Ranges: []advisory.Range{rng(ev("introduced", "0"), ev("last_affected", "2.0.0"))}}, "2.0.1", Result{}},
		{"introduced alone: open end", advisory.Affected{Ranges: []advisory.Range{rng(ev("introduced", "1.0.0"))}}, "9.9.9", Result{Affected: true}},
		{"limit bounds the range", advisory.Affected{Ranges: []advisory.Range{rng(ev("introduced", "1.0.0"), ev("limit", "3.0.0"))}}, "3.0.0", Result{}},
		{"limit below it", advisory.Affected{Ranges: []advisory.Range{rng(ev("introduced", "1.0.0"), ev("limit", "3.0.0"))}}, "2.9.0", Result{Affected: true}},
		{"two intervals in one range: the second", advisory.Affected{Ranges: []advisory.Range{
			rng(ev("introduced", "1.0.0"), ev("fixed", "1.1.0"), ev("introduced", "2.0.0"), ev("fixed", "2.1.0")),
		}}, "2.0.5", Result{Affected: true, FixAvailable: true}},
		{"two intervals in one range: the gap", advisory.Affected{Ranges: []advisory.Range{
			rng(ev("introduced", "1.0.0"), ev("fixed", "1.1.0"), ev("introduced", "2.0.0"), ev("fixed", "2.1.0")),
		}}, "1.5.0", Result{}},
		{"events out of order are sorted", advisory.Affected{Ranges: []advisory.Range{rng(ev("fixed", "1.2.0"), ev("introduced", "1.0.0"))}}, "1.1.0", Result{Affected: true, FixAvailable: true}},
		{"introduced and fixed at one version: empty", advisory.Affected{Ranges: []advisory.Range{rng(ev("introduced", "1.0.0"), ev("fixed", "1.0.0"))}}, "1.0.0", Result{}},
		{"two ranges in one entry", advisory.Affected{Ranges: []advisory.Range{introducedFixed, rng(ev("introduced", "3.0.0"))}}, "3.1.0", Result{Affected: true}},
		{"versions[] lists it", advisory.Affected{Versions: []string{"5.0.0", "5.0.1"}}, "5.0.1", Result{Affected: true}},
		{"versions[] does not list it", advisory.Affected{Versions: []string{"5.0.0"}}, "5.0.1", Result{}},
		{"every version matches without parsing", advisory.Affected{EveryVersion: true}, "not-a-version", Result{Affected: true}},
		{"a GIT range is ignored", advisory.Affected{Ranges: []advisory.Range{{Type: "GIT", Events: []advisory.Event{ev("introduced", "0")}}}}, "1.0.0", Result{}},
		{"a bad event version: unevaluable, matches nothing", advisory.Affected{Ranges: []advisory.Range{rng(ev("introduced", "0"), ev("fixed", "not-a-version"))}}, "1.0.0", Result{Unevaluable: 1}},
		{"a bad range does not hide versions[]", advisory.Affected{
			Ranges: []advisory.Range{rng(ev("introduced", "0"), ev("fixed", "not-a-version"))}, Versions: []string{"1.0.0"},
		}, "1.0.0", Result{Affected: true, Unevaluable: 1}},
		{"a bad range does not hide a good one", advisory.Affected{
			Ranges: []advisory.Range{rng(ev("introduced", "0"), ev("fixed", "x")), introducedFixed},
		}, "1.1.0", Result{Affected: true, FixAvailable: true, Unevaluable: 1}},
		{"a stored version that does not parse matches ranges never", advisory.Affected{Ranges: []advisory.Range{rng(ev("introduced", "0"))}}, "latest", Result{}},
		{"an unevaluable range is counted for a stored version that does not parse", advisory.Affected{Ranges: []advisory.Range{rng(ev("introduced", "0"), ev("fixed", "x"))}}, "latest", Result{Unevaluable: 1}},
		{"last_affected then a new interval", advisory.Affected{Ranges: []advisory.Range{
			rng(ev("introduced", "1.0.0"), ev("last_affected", "1.5.0"), ev("introduced", "3.0.0"), ev("fixed", "3.2.0")),
		}}, "3.1.0", Result{Affected: true, FixAvailable: true}},
		{"last_affected ends an interval without a fix", advisory.Affected{Ranges: []advisory.Range{
			rng(ev("introduced", "1.0.0"), ev("last_affected", "1.5.0")),
		}}, "1.2.0", Result{Affected: true}},
		{"a fixed range and an open one: the fix counts for the range that affects", advisory.Affected{Ranges: []advisory.Range{
			introducedFixed, rng(ev("introduced", "0")),
		}}, "1.1.0", Result{Affected: true, FixAvailable: true}},
		{"every version with a version that parses", advisory.Affected{EveryVersion: true}, "1.0.0", Result{Affected: true}},
		{"a stored version that does not parse still matches versions[]", advisory.Affected{Versions: []string{"latest"}}, "latest", Result{Affected: true}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Affects(dotted{}, c.e, c.version); got != c.want {
				t.Errorf("Affects(%s) = %+v, want %+v", c.version, got, c.want)
			}
		})
	}
}

// R-VULN-009, Q-VULN-2530: a stored version is listed when a version of versions[] is the same text or equal to it in the format's
// order. A listed version the order does not read is met by its text alone, and so is a stored one.
func TestR_VULN_009_AListedVersionIsTheSameTextOrEqualInTheFormatsOrder(t *testing.T) {
	list := advisory.Affected{Versions: []string{"2.0", "latest", "1.10.0", "1.2", "1.9"}}
	withRange := advisory.Affected{Versions: []string{"1.0", "3.0"}, Ranges: []advisory.Range{rng(ev("introduced", "1.0"), ev("fixed", "2.0"))}}
	for _, c := range []struct {
		name    string
		e       advisory.Affected
		version string
		want    Result
	}{
		{"the same text", list, "1.2", Result{Affected: true}},
		{"equal in the order, a shorter text", list, "2", Result{Affected: true}},
		{"equal in the order, a longer text", list, "1.2.0", Result{Affected: true}},
		{"equal in the order, a leading zero", list, "1.09", Result{Affected: true}},
		{"between two listed versions", list, "1.9.1", Result{}},
		{"below every listed version", list, "1.1", Result{}},
		{"above every listed version", list, "2.0.1", Result{}},
		{"a listed text the order does not read", list, "latest", Result{Affected: true}},
		{"a stored version the order does not read", list, "newest", Result{}},
		{"a list the order does not read", advisory.Affected{Versions: []string{"latest"}}, "1.0", Result{}},
		{"an empty list", advisory.Affected{}, "1.0", Result{}},
		{"every version", advisory.Affected{EveryVersion: true, Versions: []string{"1.0"}}, "newest", Result{Affected: true}},
		{"in the list and in the range", withRange, "1.0.0", Result{Affected: true, FixAvailable: true}},
		{"in the range alone", withRange, "1.5", Result{Affected: true, FixAvailable: true}},
		{"in the list alone, beside a range", withRange, "3.0.0", Result{Affected: true}},
		{"in neither", withRange, "2.0", Result{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := Affects(dotted{}, c.e, c.version); got != c.want {
				t.Errorf("Affects(%s) = %+v, want %+v", c.version, got, c.want)
			}
		})
	}
	if want := []string{"2.0", "latest", "1.10.0", "1.2", "1.9"}; !slices.Equal(list.Versions, want) {
		t.Errorf("Affects changed the caller's list: %v", list.Versions)
	}
}

// counting counts the comparisons of the adapter it holds.
type counting struct {
	dotted
	compared *atomic.Int64
}

func (c counting) CompareVersions(a, b string) (int, error) {
	c.compared.Add(1)
	return c.dotted.CompareVersions(a, b)
}

// R-VULN-009, Q-VULN-2530: a prepared entry is asked by several goroutines at once, and once its list is in order a version costs a few
// comparisons, not one for each listed version.
func TestR_VULN_009_APreparedListIsSearchedNotWalked(t *testing.T) {
	const listed = 1000
	var e advisory.Affected
	for i := range listed {
		e.Versions = append(e.Versions, "1."+strconv.Itoa((i*7)%listed)+".0")
	}
	var compared atomic.Int64
	p := Prepare(counting{compared: &compared}, e)
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for i := range 20 {
				if v := "1." + strconv.Itoa(i); !p.Affects(v).Affected || p.Affects(v+".1").Affected {
					t.Errorf("%s is not listed, or %s.1 is", v, v)
				}
			}
		})
	}
	wg.Wait()
	compared.Store(0)
	if !p.Affects("1.500").Affected {
		t.Error("1.500 is not listed")
	}
	if n := compared.Load(); n > 20 {
		t.Errorf("one version of a list of %d cost %d comparisons", listed, n)
	}
}

// R-VULN-009, Q-VULN-2530: entries prepared together share the order of their lists and answer each by its own.
func TestR_VULN_009_EntriesPreparedTogetherAnswerEachByItsOwnList(t *testing.T) {
	entries := []advisory.Affected{
		{Versions: []string{"1.0", "2.0"}},
		{Versions: []string{"1.0.0", "3.0", "latest"}},
		{Ranges: []advisory.Range{rng(ev("introduced", "3.0"))}},
		{EveryVersion: true},
	}
	prepared := PrepareAll(dotted{}, entries)
	for _, v := range []string{"1", "1.0", "1.0.0", "2.0.0", "2.5", "3", "3.0", "latest", "newest"} {
		for i, e := range entries {
			if got, want := prepared[i].Affects(v), Affects(dotted{}, e, v); got != want {
				t.Errorf("entry %d, %s: %+v together, %+v alone", i, v, got, want)
			}
		}
	}
	if !prepared[1].Affects("1").Affected || prepared[1].Affects("2").Affected || prepared[2].Affects("1").Affected {
		t.Error("an entry answered by the list of another")
	}
}

func TestAffectsDoesNotChangeItsInput(t *testing.T) {
	e := advisory.Affected{Ranges: []advisory.Range{rng(ev("fixed", "1.2.0"), ev("introduced", "1.0.0"))}}
	_ = Affects(dotted{}, e, "1.1.0")
	if e.Ranges[0].Events[0].Kind != advisory.EventFixed {
		t.Error("Affects sorted the caller's events")
	}
}

func TestMatcherVersionIsPositive(t *testing.T) {
	if MatcherVersion < 1 {
		t.Fatalf("MatcherVersion = %d", MatcherVersion)
	}
}
