package version

import (
	"errors"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

func mustRange(t *testing.T, s string) Range {
	t.Helper()
	r, err := ParseRange(s)
	if err != nil {
		t.Fatalf("ParseRange(%q): %v", s, err)
	}
	return r
}

// rangeTable is the list values of test_version_range.py: the range, its condition sets as operator and version, versions in it and
// versions out of it, with pre-releases as the range says.
var rangeTable = []struct {
	expr    string
	sets    [][][2]string
	in, out []string
}{
	{"=1.0.0", [][][2]string{{{"=", "1.0.0"}}}, []string{"1.0.0"}, []string{"0.1"}},
	{">1.0.0", [][][2]string{{{">", "1.0.0"}}}, []string{"1.0.1"}, []string{"0.1"}},
	{"<2.0", [][][2]string{{{"<", "2.0-"}}}, []string{"1.0.1"}, []string{"2.1"}},
	{">1 <2.0", [][][2]string{{{">", "1"}, {"<", "2.0-"}}}, []string{"1.5.1"}, []string{"0.1", "2.1"}},
	// tilde
	{"~2.5", [][][2]string{{{">=", "2.5-"}, {"<", "2.6-"}}}, []string{"2.5.0", "2.5.3"}, []string{"2.7", "2.6.1"}},
	{"~2.5.1", [][][2]string{{{">=", "2.5.1-"}, {"<", "2.6.0-"}}}, []string{"2.5.1", "2.5.3"}, []string{"2.5", "2.6.1"}},
	{"~2.5.1.3", [][][2]string{{{">=", "2.5.1.3-"}, {"<", "2.6.0-"}}}, []string{"2.5.1.4", "2.5.3"}, []string{"2.5.1", "2.6.1"}},
	{"~1", [][][2]string{{{">=", "1-"}, {"<", "2-"}}}, []string{"1.3", "1.8.1"}, []string{"0.8", "2.2"}},
	// caret
	{"^1.2", [][][2]string{{{">=", "1.2-"}, {"<", "2.0-"}}}, []string{"1.2.1", "1.51"}, []string{"1", "2", "2.0.1"}},
	{"^1.2.3", [][][2]string{{{">=", "1.2.3-"}, {"<", "2.0.0-"}}}, []string{"1.2.3", "1.2.4"}, []string{"2", "2.1", "2.0.1"}},
	{"^0.1.2", [][][2]string{{{">=", "0.1.2-"}, {"<", "0.2.0-"}}}, []string{"0.1.3", "0.1.44"}, []string{"1", "0.3", "0.2.1"}},
	{"^0", [][][2]string{{{">=", "0-"}, {"<", "1-"}}}, []string{"0.3", "0.4"}, []string{"1", "2"}},
	{"^0.0", [][][2]string{{{">=", "0.0-"}, {"<", "0.1-"}}}, []string{"0.0.3", "0.0.4"}, []string{"1", "0.1", "2"}},
	// Identity
	{"1.0.0", [][][2]string{{{"=", "1.0.0"}}}, []string{"1.0.0"}, []string{"2", "1.0.1"}},
	{"=1.0.0", [][][2]string{{{"=", "1.0.0"}}}, []string{"1.0.0"}, []string{"2", "1.0.1"}},
	// Any
	{"*", [][][2]string{{{">=", "0.0.0-"}}}, []string{"1.0", "a.b"}, nil},
	// Patterns
	{"1.2.3.*", [][][2]string{{{"*", "1.2.3."}}}, []string{"1.2.3.1", "1.2.3.A"}, []string{"1.2.3", "1.2.31", "1.2.4"}},
	{"1.2.3+4.5.*", [][][2]string{{{"*", "1.2.3+4.5."}}}, []string{"1.2.3+4.5.6"}, []string{"1.2.3+4.7"}},
	// Unions
	{"1.0.0 || 2.1.3", [][][2]string{{{"=", "1.0.0"}}, {{"=", "2.1.3"}}}, []string{"1.0.0", "2.1.3"}, []string{"2", "1.0.1"}},
	{
		">1 <2.0 || ^3.2 ",
		[][][2]string{{{">", "1"}, {"<", "2.0-"}}, {{">=", "3.2-"}, {"<", "4.0-"}}},
		[]string{"1.5", "3.3"},
		[]string{"2.1", "0.1", "5"},
	},
	// pre-releases
	{"*, include_prerelease=True", [][][2]string{{{">=", "0.0.0-"}}}, []string{"1.0", "1.0-pre.1", "0.0.0", "0.0.0-pre.1"}, nil},
	{", include_prerelease=True", [][][2]string{{{">=", "0.0.0-"}}}, []string{"1.0", "1.0-pre.1", "0.0.0", "0.0.0-pre.1"}, nil},
	{">1- <2.0", [][][2]string{{{">", "1-"}, {"<", "2.0-"}}}, []string{"1.0", "1.1", "1.9"}, []string{"1-pre.1", "1.5.1-pre1", "2.1-pre1"}},
	{
		">1- <2.0 || ^3.2 ",
		[][][2]string{{{">", "1-"}, {"<", "2.0-"}}, {{">=", "3.2-"}, {"<", "4.0-"}}},
		[]string{"1.0", "1.2", "3.3"},
		[]string{"1-pre.1", "1.5-a1", "3.3-a1"},
	},
	{"^1.1.2", [][][2]string{{{">=", "1.1.2-"}, {"<", "2.0.0-"}}}, []string{"1.2.3"}, []string{"1.2.0-alpha1", "2.0.0-alpha1"}},
	{"^1.0.0, include_prerelease=True", [][][2]string{{{">=", "1.0.0-"}, {"<", "2.0.0-"}}}, []string{"1.2.3", "1.2.0-alpha1"}, []string{"2.0.0-alpha1"}},
	{"~1.1.2", [][][2]string{{{">=", "1.1.2-"}, {"<", "1.2.0-"}}}, []string{"1.1.3"}, []string{"1.1.3-alpha1", "1.2.0-alpha1"}},
	{">=2.0-pre.0 <3", [][][2]string{{{">=", "2.0-pre.0"}, {"<", "3-"}}}, []string{"2.1"}, []string{"2.0-pre.1", "2.0-alpha.1"}},
	// Build metadata
	{">=1.0.0+2", [][][2]string{{{">=", "1.0.0+2"}}}, []string{"1.0.0+2", "1.0.0+3"}, []string{"1.0.0+1"}},
	{">=1.0.0", [][][2]string{{{">=", "1.0.0-"}}}, []string{"1.0.0+2", "1.0.0+3"}, nil},
	// Build metadata and pre-releases
	{">=1.0.0-pre.1+2", [][][2]string{{{">=", "1.0.0-pre.1+2"}}}, []string{"1.0.0+1", "1.0.0+2"}, []string{"1.0.0-pre.1+3"}},
	{
		">=1.0.0-pre.1+2, include_prerelease=True",
		[][][2]string{{{">=", "1.0.0-pre.1+2"}}},
		[]string{"1.0.0+1", "1.0.0+2", "1.0.0-pre.1+3"},
		[]string{"1.0.0-pre.1+1"},
	},
	{"<1.0.1-pre.1+2", [][][2]string{{{"<", "1.0.1-pre.1+2"}}}, []string{"1.0.0+1", "1.0.0+2"}, []string{"1.0.0-pre.1+2"}},
	{
		"<1.0.1-pre.1+2, include_prerelease=True",
		[][][2]string{{{"<", "1.0.1-pre.1+2"}}},
		[]string{"1.0.0+1", "1.0.0+2", "1.0.1-pre.1+1"},
		[]string{"1.0.1-pre.1+2"},
	},
	// Or explicitly
	{">=2.0-pre.0, include_prerelease", [][][2]string{{{">=", "2.0-pre.0"}}}, []string{"2.1", "2.0-pre.1"}, []string{"1.5"}},
	{
		">=2.2.0+build.en.305 <2.2.0+build.en.306",
		[][][2]string{{{">=", "2.2.0+build.en.305"}, {"<", "2.2.0+build.en.306"}}},
		[]string{"2.2.0+build.en.305", "2.2.0+build.en.305.1", "2.2.0+build.en.305.2"},
		[]string{"2.2.0+build.en.306"},
	},
	// Tilde with build metadata, https://github.com/conan-io/conan/issues/20550
	{
		"~1.2.3+b1",
		[][][2]string{{{">=", "1.2.3+b1"}, {"<", "1.3-"}}},
		[]string{"1.2.3+b1", "1.2.3+b2", "1.2.4", "1.2.4+x"},
		[]string{"1.2.2", "1.2.3", "1.2.3+a", "1.3.0", "1.3.0+b1"},
	},
	{
		">=1.2.3+b1 <1.3-",
		[][][2]string{{{">=", "1.2.3+b1"}, {"<", "1.3-"}}},
		[]string{"1.2.3+b1", "1.2.3+b2", "1.2.4", "1.2.4+x"},
		[]string{"1.2.2", "1.2.3", "1.2.3+a", "1.3.0", "1.3.0+b1"},
	},
}

// R-CONAN-004: ranges parse into Conan's conditions and hold the versions Conan's hold (test_range of test_version_range.py).
func TestR_CONAN_004_RangesHoldWhatConansHold(t *testing.T) {
	for _, c := range rangeTable {
		r := mustRange(t, c.expr)
		sets := r.Alternatives()
		if len(sets) != len(c.sets) {
			t.Errorf("[%s]: %d condition sets, want %d", c.expr, len(sets), len(c.sets))
			continue
		}
		for i, set := range sets {
			if len(set) != len(c.sets[i]) {
				t.Errorf("[%s] set %d: %d conditions, want %d", c.expr, i, len(set), len(c.sets[i]))
				continue
			}
			for j, cond := range set {
				if want := c.sets[i][j]; cond.Op != want[0] || !Equal(cond.Version, Parse(want[1])) {
					t.Errorf("[%s] condition %d.%d: %s %s, want %s %s", c.expr, i, j, cond.Op, cond.Version, want[0], want[1])
				}
			}
		}
		for _, v := range c.in {
			if !r.Contains(Parse(v), ByRange) {
				t.Errorf("[%s] must contain %s", c.expr, v)
			}
		}
		for _, v := range c.out {
			if r.Contains(Parse(v), ByRange) {
				t.Errorf("[%s] must not contain %s", c.expr, v)
			}
		}
	}
}

// R-CONAN-004: the setting core.version_ranges:resolve_prereleases decides pre-releases over the range's option
// (test_range_prereleases_conf of test_version_range.py; True is Always, False Never, None ByRange).
func TestR_CONAN_004_PreReleasesFollowTheSettingOverTheRange(t *testing.T) {
	for _, c := range []struct {
		expr    string
		p       Prereleases
		in, out []string
	}{
		{"*", Always, []string{"1.5.1", "1.5.1-pre1", "2.1-pre1"}, nil},
		{"*", Never, []string{"1.5.1"}, []string{"1.5.1-pre1", "2.1-pre1"}},
		{"*", ByRange, []string{"1.5.1"}, []string{"1.5.1-pre1", "2.1-pre1"}},
		{"*, include_prerelease", Always, []string{"1.5.1", "1.5.1-pre1", "2.1-pre1"}, nil},
		{"*, include_prerelease", Never, []string{"1.5.1"}, []string{"1.5.1-pre1", "2.1-pre1"}},
		{"*, include_prerelease", ByRange, []string{"1.5.1", "1.5.1-pre1", "2.1-pre1"}, nil},
		{", include_prerelease", Always, []string{"1.5.1", "1.5.1-pre1", "2.1-pre1"}, nil},
		{", include_prerelease", Never, []string{"1.5.1"}, []string{"1.5.1-pre1", "2.1-pre1"}},
		{", include_prerelease", ByRange, []string{"1.5.1", "1.5.1-pre1", "2.1-pre1"}, nil},
		{">1 <2.0", Always, []string{"1.5.1", "1.5.1-pre1"}, []string{"1.0-pre.1", "2.1-pre1"}},
		{">1 <2.0", Never, []string{"1.5.1"}, []string{"1.5.1-pre1", "2.1-pre1"}},
		{">1 <2.0", ByRange, []string{"1.5.1"}, []string{"1.5.1-pre1", "2.1-pre1"}},
		{">1- <2.0", Always, []string{"1.5.1", "1.5.1-pre1"}, []string{"2.1-pre1"}},
		{">1- <2.0", Never, []string{"1.5.1"}, []string{"1.5.1-pre1", "2.1-pre1"}},
		{">1- <2.0, include_prerelease", ByRange, []string{"1.5.1", "1.5.1-pre1"}, []string{"2.1-pre1"}},
		{">1 <2.0, include_prerelease", Always, []string{"1.5.1", "1.5.1-pre1"}, []string{"1.0-pre.1", "2.1-pre1"}},
		{">1 <2.0, include_prerelease", Never, []string{"1.5.1"}, []string{"1.5.1-pre1", "2.1-pre1"}},
		{">1 <2.0, include_prerelease", ByRange, []string{"1.5.1", "1.5.1-pre1"}, []string{"2.1-pre1"}},
		// Limits
		{">=2.1.0-beta", Never, []string{"2.1.0"}, []string{"2.1.0-beta", "2.1.0-alpha"}},
		{">=2.1.0-beta", Always, []string{"2.1.0-beta", "2.1.0-gamma"}, []string{"2.1.0-alpha"}},
		// Summary of new behaviors
		{">=1 <2.0", Never, []string{"1.0", "1.1", "1.9"}, []string{"0.9", "1.0-pre.1", "1.1-pre.1", "2.0-pre", "2.0"}},
		{">=1 <2.0", Always, []string{"1.0-pre.1", "1.0", "1.1-pre.1", "1.1", "1.9"}, []string{"0.9", "2.0", "2.0-pre"}},
		{">1 <=2.0", Never, []string{"1.1", "1.9", "2.0"}, []string{"0.9", "1.0-pre.1", "1.0", "1.1-pre.1", "2.0-pre"}},
		// This should be old and new behaviors remain the same
		{">1 <=2.0", Always, []string{"1.1-pre.1", "1.1", "1.9", "2.0", "2.0-pre"}, []string{"0.9", "1.0", "1.0-pre.1"}},
	} {
		r := mustRange(t, c.expr)
		for _, v := range c.in {
			if !r.Contains(Parse(v), c.p) {
				t.Errorf("[%s] with %d must contain %s", c.expr, c.p, v)
			}
		}
		for _, v := range c.out {
			if r.Contains(Parse(v), c.p) {
				t.Errorf("[%s] with %d must not contain %s", c.expr, c.p, v)
			}
		}
	}
}

// R-CONAN-004: a condition reads back as written; Conan's wrong syntax is refused; an unknown option is ignored and include_prerelease
// in any spelling admits pre-releases; a range's build metadata bounds it (test_condition_str_can_be_parsed_back,
// test_wrong_range_syntax, test_wrong_range_option_syntax, test_version_in_range_with_build_metadata of test_version_range.py, and
// test_version_in_range of test_version_comparison.py).
func TestR_CONAN_004_RangeSyntaxIsConans(t *testing.T) {
	for _, e := range []string{"=1.0", ">1.0", ">=1.0", "<1.0", "<=1.0", "1.2.*", "1.2*", "1.2.3+4.5.*"} {
		if got := mustRange(t, e).Alternatives()[0][0].String(); got != e {
			t.Errorf("the condition of %q reads back as %q", e, got)
		}
	}
	for _, e := range []string{
		">= 1.0", ">=0.0.1 < 1.0", "==1.0", "~=1.0", "^=1.0", "v=1.0",
		// Quader's cases: what Conan's _parse_expression and VersionRange refuse, or fail on.
		"", ">", ">=", "a", "1*", "**", ">1,", ">1, 1", ">1, -x", "~a", "^a.1", "~1.a", "1.0 || =",
	} {
		_, err := ParseRange(e)
		var ee *errs.Error
		if !errors.As(err, &ee) || ee.Code != errs.CodeConanInvalidVersionRange {
			t.Errorf("ParseRange(%q) = %v, want conan_invalid_version_range", e, err)
		}
	}
	for _, e := range []string{
		">=0.1, include_prerelease", ">=0.1, include_prerelease=True", ">=0.1, include_prerelease=False",
		">=0.1, other, include_prerelease", ">=0.1,xinclude_prereleasex",
	} {
		if !mustRange(t, e).IncludesPrereleases() {
			t.Errorf("[%s] does not include pre-releases", e)
		}
	}
	if r := mustRange(t, ">=0.1, unknown"); r.IncludesPrereleases() || !r.Contains(Parse("1.0"), ByRange) {
		t.Error("an unknown option changes the range")
	}
	if r := mustRange(t, ">=0.1, include_prerelease, 5"); !r.IncludesPrereleases() {
		t.Error("the options after include_prerelease are read")
	}
	for _, e := range []string{"~1.2.3+b1", "^1.2.3+b1", ">=1.2.3+b1 <1.3.0"} {
		r := mustRange(t, e)
		if !r.Contains(Parse("1.2.3+b1"), ByRange) || r.Contains(Parse("1.2.3"), ByRange) {
			t.Errorf("[%s] with build metadata", e)
		}
	}
	if r := mustRange(t, ">1.0 <2"); r.Contains(Parse("1.0"), ByRange) || !mustRange(t, ">=1.0 <2").Contains(Parse("1.0"), ByRange) {
		t.Error("test_version_in_range: 1.0")
	}
	r := mustRange(t, ">=1.0 <2.0")
	if r.Contains(Parse("1.0-rc"), ByRange) || !r.Contains(Parse("1.0-rc"), Always) {
		t.Error("test_version_in_range: 1.0-rc")
	}
	// Quader's cases: the brackets of a requirement, a large number bumped, white space of Python's split, the expression kept.
	if e, ok := IsRange("[>=1.0 <2]"); !ok || e != ">=1.0 <2" {
		t.Errorf("IsRange: %q %v", e, ok)
	}
	for _, s := range []string{"1.0", "[", "]", "[1.0", ""} {
		if _, ok := IsRange(s); ok {
			t.Errorf("IsRange(%q) is a range", s)
		}
	}
	if got := mustRange(t, "~1.99999999999999999999.3").Alternatives()[0][1].Version.String(); got != "1.100000000000000000000-" {
		t.Errorf("the bound of ~1.99999999999999999999.3 is %s", got)
	}
	if got := mustRange(t, "^01.2").Alternatives()[0][1].Version.String(); got != "2-" {
		t.Errorf("the bound of ^01.2 is %s", got)
	}
	if r := mustRange(t, ">1\x1c<3"); len(r.Alternatives()[0]) != 2 || r.String() != ">1\x1c<3" {
		t.Errorf("U+001C does not separate conditions: %v", r.Alternatives())
	}
}
