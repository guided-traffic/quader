package version

import (
	"bytes"
	"slices"
	"testing"
)

// The tables of this file and of range_test.go are Conan's own, ported from the tag 2.35.0 of conan-io/conan (commit
// 008987c1a5e4555c45c8c8a9a4359b13a9096045): test/unittests/model/version/test_version_comparison.py, test_version_parse.py and
// test_version_range.py. Conan is MIT licensed (LICENSE.md of that tag). Each table names the test it comes from; what Conan checks
// through Python's operators (<, <=, ==, !=, >=, >) is checked here through Compare, whose one result decides them all.

// comparisonTable is the list d of test_version_comparison.py: each first version is less than the second.
var comparisonTable = [][2]string{
	{"1", "2"},
	{"1.0", "1.1"},
	{"1.0.2", "1.1.0"},
	{"1.3", "1.22"},
	{"1.1.3", "1.1.22"},
	{"1.1.1.3", "1.1.1.22"},
	{"1.1.1.1.3", "1.1.1.1.22"},
	// Different lengths
	{"1.0", "2"},
	{"1.2", "1.3.1"},
	{"1.0.2", "1.1"},
	{"1.2.3", "1.11"},
	{"1.2", "1.2.3"},
	{"1.2.2.2", "1.2.3"},
	{"1.2.3", "1.2.3.2"},
	{"4", "4.0.1"},
	{"4", "4.0.0.1"},
	// Now with letters
	{"1.1.a", "1.1.b"},
	{"1.1.1.abc", "1.1.1.abz"},
	{"a.b.c", "b.c"},
	{"1.1", "1.a"},
	{"1.1", "1.1a"},
	{"1.1", "1.1.a"},
	{"1.1.a", "1.2"},
	// Arterisk are before digits
	{"1.1*", "1.20"},
	{"1.1.*", "1.20"},
	{"1.2.2", "1.3.*"},
	{"1.2.2", "1.2.3*"},
	// build is easy
	{"1.1+b1", "1.1+b2"},
	{"1.1", "1.1+b2"},
	{"1.1+b1", "1.2"},
	{"1.1+b.3", "1.1+b.22"},
	// pre-release is challenging
	{"1.1-pre1", "1.1-pre2"},
	{"1.1-alpha.3", "1.1-alpha.22"},
	{"1.1-alpha.3+b1", "1.1-alpha.3+b2"},
	{"1.1-alpha.1", "1.1"},
	{"1.1", "1.2-alpha1"},
	{"1.1-alpha.1", "1.1.0"}, // pre to the generic 1.1 is earlier than 1.1.0
	{"1.0.0-", "1.0.0-alpha1"},
	{"1.2-rc1", "1.2.0"},
	{"1.1.9", "1.2-rc1"},
	// development versions
	{"1.2.1-dev", "1.2.1"},
	{"1.2.1-dev", "1.2.2"},
	{"1.2.1-dev", "1.3"},
	{"1.2.1-dev", "1.3-alpha"},
	{"1.2.0", "1.2.1-dev"},
	{"1.2", "1.2.1-dev"},
	{"1.2-alpha", "1.2.1-dev"},
	{"0.0.1-3", "0.0.1"},
	{"0.0.1-3-1", "0.0.1"},
	{"0.0.1-3-1", "0.0.1-4"},
	{"0.0.1-3", "0.0.1-3-1"}, // 3 is less than 3-1, pure alphanumeric ID "3-1"
	// build + prerelease
	{"1.1-pre.1", "1.1+b.1"},
	{"1.1-pre.1", "1.1-pre.1+b.1"},
	{"1.1-pre.1+b.1", "1.1-pre.1+b.2"},
	{"1.1+b.1", "1.2-pre.1+b.2"},
	{"1.0.0-+2", "1.0.0+2"}, // Note it is not the number, but the prerelease
	{"1.0.0-+2", "1.0.0+1"}, // Even if the build metadata is lower the first one is pre-release
	// cci. schema used in CCI
	{"cci.20230101", "cci.20240101"},
}

// equalityTable is the list e of test_version_comparison.py: each pair is one version.
var equalityTable = [][2]string{
	{"1", "1.0"},
	{"1", "1.0.0"},
	{"1.0", "1.0.0"},
	{"1.0", "1.0.0.0"},
	{"1-pre1", "1.0-pre1"},
	{"1-pre1", "1.0.0-pre1"},
	{"1.0-pre1", "1.0.0-pre1"},
	{"1.0-pre1.0", "1.0.0-pre1"},
	{"1-pre1+b1", "1.0-pre1+b1"},
	{"1-pre1+b1", "1.0.0-pre1+b1"},
	{"1.0-pre1+b1", "1.0.0-pre1+b1"},
	{"1+b1", "1.0+b1"},
	{"1+b1", "1.0+b1.0"},
	{"1+b1", "1.0.0+b1"},
	{"1.0+b1", "1.0.0+b1"},
	{"1.2.3", "1.2.3"},
}

// R-CONAN-004: versions order as Conan orders them (test_comparison, test_equality, test_build_metadata_is_not_equal,
// test_comparison_with_integer, test_elem_comparison of test_version_comparison.py).
func TestR_CONAN_004_VersionsOrderAsConanOrdersThem(t *testing.T) {
	t.Run("test_comparison", func(t *testing.T) {
		for _, p := range comparisonTable {
			a, b := Parse(p[0]), Parse(p[1])
			if Compare(a, b) != -1 || Compare(b, a) != 1 || Equal(a, b) {
				t.Errorf("%s < %s: Compare %d, reversed %d", p[0], p[1], Compare(a, b), Compare(b, a))
			}
		}
	})
	t.Run("test_equality", func(t *testing.T) {
		for _, p := range equalityTable {
			if a, b := Parse(p[0]), Parse(p[1]); !Equal(a, b) || !Equal(b, a) {
				t.Errorf("%s == %s: Compare %d", p[0], p[1], Compare(a, b))
			}
		}
	})
	t.Run("test_build_metadata_is_not_equal", func(t *testing.T) {
		if Equal(Parse("4.0.0+abc"), Parse("4.0.0+xyz")) || Equal(Parse("4.0.0+xyz"), Parse("4.0.0+abc")) {
			t.Error("4.0.0+abc equals 4.0.0+xyz")
		}
	})
	t.Run("test_comparison_with_integer", func(t *testing.T) {
		v := Parse("13.0")
		for _, c := range []struct {
			other string
			want  int
		}{{"5", 1}, {"20", -1}, {"13", 0}, {"14", -1}} {
			if got := Compare(v, Parse(c.other)); got != c.want {
				t.Errorf("13.0 vs %s: %d, want %d", c.other, got, c.want)
			}
		}
	})
	t.Run("test_elem_comparison", func(t *testing.T) {
		v := Parse("1.2.3b.4-pre.1.2b+build.1.1b")
		major, patch, micro := v.main[0], v.main[2], v.main[3]
		for _, c := range []struct {
			item  item
			other string
			want  int
		}{
			{major, "2", -1},
			{major, "1", 0},
			{major, "3", -1},
			{major, "0", 1},
			{patch, "4", -1},
			{patch, "2", 1},
			{patch, "3c", -1},
			{patch, "3a", 1},
			{patch, "3b", 0},
			{micro, "3", 1},
			{micro, "5", -1},
			{micro, "4", 0},
		} {
			if got := compareItems(c.item, newItem(c.other)); got != c.want {
				t.Errorf("item %q vs %q: %d, want %d", c.item.text, c.other, got, c.want)
			}
		}
		if major.str() != "1" {
			t.Errorf("str(major) = %q", major.str())
		}
	})
	// test_comparison_with_none has no counterpart: a Go Version is never None.
}

// R-CONAN-004: a version parses into its main items, pre-release and build metadata as Conan's does (test_parse of
// test_version_parse.py). Conan's rows with the int 9 and the float 1.2 are their str(). Where Conan's row gives the main part as one
// value, its assertion checks nothing (assert a == b if c else d), and the row here holds what Conan's Version gives: (1, 2, 3) for
// "1.2.3-pre.4-5-6+build.7-8-9".
func TestR_CONAN_004_VersionsParseAsConanParsesThem(t *testing.T) {
	none := "<none>"
	for _, c := range []struct {
		in         string
		main       []string
		pre, build string
	}{
		{"1.2.3", []string{"1", "2", "3"}, none, none},
		{"master+build2", []string{"master"}, none, "build2"},
		{"1.2.3-alpha1+build2", []string{"1", "2", "3"}, "alpha1", "build2"},
		{"1.2.3+build2", []string{"1", "2", "3"}, none, "build2"},
		{"1.2.3b.4-pre.1.2b+build.1.1b", []string{"1", "2", "3b", "4"}, "pre.1.2b", "build.1.1b"},
		{"0.2.3+b178", []string{"0", "2", "3"}, none, "b178"},
		{"1.2.3.4.5", []string{"1", "2", "3", "4", "5"}, none, none},
		{"9", []string{"9"}, none, none},
		{"1.2", []string{"1", "2"}, none, none},
		{"", []string{""}, none, none},
		{"+build2", []string{""}, none, "build2"},
		{"1.2.3-pre.4-5-6+build.7-8-9", []string{"1", "2", "3"}, "pre.4-5-6", "build.7-8-9"},
		{"1-", []string{"1"}, "", none},
	} {
		v := Parse(c.in)
		pre, ok := v.Pre()
		if !ok {
			pre = none
		}
		build, ok := v.Build()
		if !ok {
			build = none
		}
		if v.String() != c.in || pre != c.pre || build != c.build || v.IsPreRelease() != (c.pre != none) || !sameItems(v, c.main) ||
			!slices.Equal(v.Main(), c.main) {
			t.Errorf("Parse(%q): main %q, pre %q, build %q; want %q, %q, %q", c.in, v.Main(), pre, build, c.main, c.pre, c.build)
		}
	}
}

// sameItems compares v's main items with the expected ones as Python compares a tuple of _VersionItem with a tuple of numbers or texts.
func sameItems(v Version, want []string) bool {
	return slices.EqualFunc(v.main, want, func(it item, w string) bool { return compareItems(it, newItem(w)) == 0 })
}

// R-CONAN-004: the stored sort key orders versions as Compare does on every pair of Conan's tables, equal versions alike, and places a
// text that starts with digits by its leading number where Conan's order is not transitive.
func TestR_CONAN_004_TheSortKeyFollowsConansOrder(t *testing.T) {
	for _, p := range comparisonTable {
		if bytes.Compare(Order(Parse(p[0])), Order(Parse(p[1]))) != -1 || CompareStrings(p[0], p[1]) != -1 {
			t.Errorf("the key of %s is not below the key of %s", p[0], p[1])
		}
	}
	for _, p := range equalityTable {
		if !bytes.Equal(Order(Parse(p[0])), Order(Parse(p[1]))) {
			t.Errorf("the orders of %s and %s differ", p[0], p[1])
		}
		if p[0] != p[1] && CompareStrings(p[0], p[1]) == 0 {
			t.Errorf("the keys of %s and %s are one key", p[0], p[1])
		}
	}
	// Quader's cases: numbers of any size and sign, every class of text, the documented places of digit-led texts.
	ordered := []string{
		"1.0-0", "1.0-", "1.0--", "1.0--50", "1.0--5", "1.0--5a", "1.0--x", "1.0-/x", "1.0-5", "1.0-5a", "1.0-50", "1.0-_", "1.0-a",
		"1.0", "1.0+b", "1.1.1", "1.1.1w", "1.1.2", "1.1.10", "9a", "10a", "99999999999999999999", "100000000000000000000",
		"cci.20230101",
	}
	for i := range ordered {
		for j := range ordered {
			if got := CompareStrings(ordered[i], ordered[j]); got != sign(i-j) {
				t.Errorf("CompareStrings(%s, %s) = %d, want %d", ordered[i], ordered[j], got, sign(i-j))
			}
		}
	}
	// Where the key differs from Compare, because Conan's order is not transitive there.
	for _, p := range [][2]string{{"1.1.10", "1.1.1w"}, {"10a", "9a"}, {"1.0-50", "1.0-5a"}} {
		if Compare(Parse(p[0]), Parse(p[1])) != -1 || CompareStrings(p[0], p[1]) != 1 {
			t.Errorf("%s and %s: Compare %d, the key %d", p[0], p[1], Compare(Parse(p[0]), Parse(p[1])), CompareStrings(p[0], p[1]))
		}
	}
}

// R-CONAN-004: an item is a number where Python's int() reads it (Quader's cases of _VersionItem).
func TestR_CONAN_004_ItemsAreNumbersWherePythonReadsOne(t *testing.T) {
	for in, want := range map[string]string{
		"0": "0", "007": "7", "-0": "0", "+5": "5", "-12": "-12", "1_000": "1000", " 3 ": "3", "\x1c4": "4",
		"123456789012345678901234567890": "123456789012345678901234567890",
	} {
		if it := newItem(in); !it.isNum || it.num != want {
			t.Errorf("newItem(%q) = %+v, want the number %s", in, it, want)
		}
	}
	long := make([]byte, maxIntDigits+1)
	for i := range long {
		long[i] = '1'
	}
	for _, in := range []string{"", "a", "1a", "1__0", "_1", "1_", "--1", "+", "0x10", "1.5", string(long)} {
		if it := newItem(in); it.isNum {
			t.Errorf("newItem(%q) is the number %s", in, it.num)
		}
	}
	if !newItem(string(long[:maxIntDigits])).isNum {
		t.Error("4,300 digits are no number")
	}
	for _, c := range []struct{ a, b string }{{"-5", "3"}, {"-50", "-5"}, {"99", "100"}} {
		if compareNumbers(c.a, c.b) != -1 || compareNumbers(c.b, c.a) != 1 {
			t.Errorf("%s is not below %s", c.a, c.b)
		}
	}
	if increment("199") != "200" || increment("99") != "100" || increment("0") != "1" {
		t.Error("increment")
	}
}
