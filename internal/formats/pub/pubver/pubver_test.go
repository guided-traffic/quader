package pubver

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// The tables below are pub_semver 2.2.1's own (dart-lang/tools at d87eaf7946e7939592c876ea6fb2fa1d72929efe, the revision the Dart SDK
// 3.14.4 pins, pkgs/pub_semver/test/version_test.dart, version_range_test.dart and version_constraint_test.dart), each case named by its
// test.

func mustVersion(t *testing.T, s string) Version {
	t.Helper()
	v, err := Parse(s)
	if err != nil {
		t.Fatalf("Parse(%q): %v", s, err)
	}
	return v
}

func mustConstraint(t *testing.T, s string) Constraint {
	t.Helper()
	c, err := ParseConstraint(s)
	if err != nil {
		t.Fatalf("ParseConstraint(%q): %v", s, err)
	}
	return c
}

func code(err error) string {
	var e *errs.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// R-PUB-003: a version is read as pub_semver reads it, kept as written, and canonical without leading zeros.
func TestR_PUB_003_VersionsAreReadAsPubSemverReadsThem(t *testing.T) {
	t.Run("parse()", func(t *testing.T) {
		for s, want := range map[string]string{
			"0.0.0": "0.0.0", "12.34.56": "12.34.56", "1.2.3-alpha.1": "1.2.3-alpha.1", "1.2.3-x.7.z-92": "1.2.3-x.7.z-92",
			"1.2.3+build.1": "1.2.3+build.1", "1.2.3+x.7.z-92": "1.2.3+x.7.z-92", "1.0.0-rc-1+build-1": "1.0.0-rc-1+build-1",
			// toString() preserves leading zeroes; canonicalizedVersion discards them.
			"001.02.0003-01.dev+pre.002": "1.2.3-1.dev+pre.2", "01.02.03-01.dev+pre.02": "1.2.3-1.dev+pre.2",
			// Quader's cases: digits alone within 63 bits are a number; a signed or a hexadecimal part and a longer run of digits are texts,
			// their leading zeros kept (Q-PUB-6).
			"1.0.0-0x10": "1.0.0-0x10", "1.0.0-0X1F": "1.0.0-0X1F", "1.0.0--1": "1.0.0--1", "1.0.0--01": "1.0.0--01",
			"1.0.0+0x01.-02.03": "1.0.0+0x01.-02.3", "1.0.0-0009223372036854775807": "1.0.0-9223372036854775807",
			"1.0.0-09223372036854775808": "1.0.0-09223372036854775808", "9223372036854775807.0.0": "9223372036854775807.0.0",
		} {
			v := mustVersion(t, s)
			if v.String() != s || v.Canonical() != want {
				t.Errorf("Parse(%q): String %q, Canonical %q, want %q", s, v.String(), v.Canonical(), want)
			}
			if c := mustVersion(t, v.Canonical()); !Equal(c, v) {
				t.Errorf("the canonical %q is not equal to %q", c, s)
			}
		}
		for _, s := range []string{
			"1.0", "1a2b3", "1.2.3.4", "1234", "-2.3.4", "1.3-pre", "1.3+build", "1.3+bu?!3ild",
			// Quader's cases: nothing around a version, numbers within Dart's int, the bound of 128 bytes (Q-PUB-37).
			"", " 1.0.0", "1.0.0 ", "v1.0.0", "1.0.0-", "1.0.0+", "1.0.0-a..b", "1.0.0-ä", "1.0.0\n", "9223372036854775808.0.0",
			"1.0.0-" + strings.Repeat("a", 123),
		} {
			if _, err := Parse(s); code(err) != errs.CodePubInvalidVersion {
				t.Errorf("Parse(%q) = %v, want pub_invalid_version", s, err)
			}
		}
		if _, err := Parse("1.0.0-" + strings.Repeat("a", 122)); err != nil {
			t.Errorf("a version of 128 bytes: %v", err)
		}
	})
	t.Run("equality", func(t *testing.T) {
		for _, p := range [][2]string{
			{"01.2.3", "1.2.3"},
			{"1.02.3", "1.2.3"},
			{"1.2.03", "1.2.3"},
			{"1.2.3-01", "1.2.3-1"},
			{"1.2.3+01", "1.2.3+1"},
		} {
			a, b := mustVersion(t, p[0]), mustVersion(t, p[1])
			if !Equal(a, b) || a.Canonical() != b.Canonical() || !bytes.Equal(Order(a), Order(b)) {
				t.Errorf("%s and %s are not one version", p[0], p[1])
			}
		}
		for _, p := range [][2]string{
			{"1.0.0", "1.0.0+1"},
			{"1.0.0-a", "1.0.0-A"},
			{"1.0.0-1", "1.0.0-1.0"},
			// "parse() equality" and "numeric vs alphanumeric prerelease identifiers".
			{"1.0.0-0xA", "1.0.0-10"},
			{"1.0.0+0xFF", "1.0.0+255"},
			{"2.0.0--1", "2.0.0-0"},
			{"1.0.0--01", "1.0.0--1"},
		} {
			if Equal(mustVersion(t, p[0]), mustVersion(t, p[1])) {
				t.Errorf("%s and %s are one version", p[0], p[1])
			}
		}
	})
	t.Run("parts", func(t *testing.T) {
		text := func(s string) Part { return Part{Text: s} }
		for s, want := range map[string][2][]Part{
			"1.0.0-0xA+0xFF":          {{text("0xA")}, {text("0xFF")}},
			"2.0.0--1+-2":             {{text("-1")}, {text("-2")}},
			"1.0.0-alpha.1.0xA.-1":    {{text("alpha"), {Num: 1, IsNum: true}, text("0xA"), text("-1")}, nil},
			"1.0.0-01+0":              {{{Num: 1, IsNum: true}}, {{IsNum: true}}},
			"1.0.0-99999999999999999": {{{Num: 99999999999999999, IsNum: true}}, nil},
		} {
			if v := mustVersion(t, s); !slices.Equal(v.Pre, want[0]) || !slices.Equal(v.Build, want[1]) {
				t.Errorf("Parse(%q): the parts %+v and %+v, want %+v", s, v.Pre, v.Build, want)
			}
		}
	})
}

// R-PUB-003: versions are ordered as pub_semver's compareTo orders them, build metadata included, and the stored key orders alike.
func TestR_PUB_003_VersionsAreInPubsOrder(t *testing.T) {
	// comparison: "A correctly sorted list of versions"; the versions of 3.0.0 are Quader's (texts above every number, in
	// code-unit order: signed, beyond 63 bits, hexadecimal).
	sorted := []string{
		"1.0.0-alpha", "1.0.0-alpha.1", "1.0.0-beta.2", "1.0.0-beta.11", "1.0.0-rc.1", "1.0.0-rc.1+build.1", "1.0.0", "1.0.0+0.3.7",
		"1.3.7+build", "1.3.7+build.2.b8f12d7", "1.3.7+build.11.e0f985a", "2.0.0", "2.1.0", "2.2.0", "2.11.0", "2.11.1",
		"3.0.0-0", "3.0.0-17", "3.0.0--1", "3.0.0-0x10", "3.0.0-99999999999999999999",
	}
	for i, a := range sorted {
		for j, b := range sorted {
			want := cmp(int64(i), int64(j))
			if i == j {
				want = 0
			}
			if got := Compare(mustVersion(t, a), mustVersion(t, b)); got != want {
				t.Errorf("Compare(%s, %s) = %d, want %d", a, b, got, want)
			}
			if got := bytes.Compare(Order(mustVersion(t, a)), Order(mustVersion(t, b))); got != want {
				t.Errorf("Order(%s) vs Order(%s) = %d, want %d", a, b, got, want)
			}
			if got := CompareStrings(a, b); got != want {
				t.Errorf("CompareStrings(%s, %s) = %d, want %d", a, b, got, want)
			}
		}
	}
	// The spec's cases: build metadata above the version without it; a pre-release below its release.
	if Compare(mustVersion(t, "1.0.0+1"), mustVersion(t, "1.0.0")) <= 0 || Compare(mustVersion(t, "2.0.0-dev"), mustVersion(t, "2.0.0")) >= 0 {
		t.Error("1.0.0+1 > 1.0.0 or 2.0.0-dev < 2.0.0 does not hold")
	}
	if CompareStrings("not-a-version", "0.0.0-0") >= 0 {
		t.Error("a string that is no version does not sort before every version")
	}
	if bytes.Equal(Key("1.0.0-01"), Key("1.0.0-1")) {
		t.Error("two strings of one version have one key")
	}
}

// R-PUB-003: the latest version is Version.primary, the highest release, else the highest version (the group "primary").
func TestR_PUB_003_TheLatestIsThePrimaryVersion(t *testing.T) {
	for _, c := range []struct {
		name string
		in   []string
		want string
	}{
		{"single", []string{"1.2.3"}, "1.2.3"},
		{"normal", []string{"1.2.3", "1.2.2"}, "1.2.3"},
		{"all prerelease", []string{"1.2.2-dev.1", "1.2.2-dev.2"}, "1.2.2-dev.2"},
		{"later prerelease", []string{"1.2.3", "1.2.3-dev"}, "1.2.3"},
		{"a release below a pre-release", []string{"2.0.0-dev", "1.0.0", "1.0.0-rc.1"}, "1.0.0"},
		{"build metadata", []string{"1.0.0+1", "1.0.0+2", "1.0.0"}, "1.0.0+2"},
		{"a hexadecimal part is a text", []string{"1.0.0-0x10", "1.0.0-17"}, "1.0.0-0x10"},
	} {
		vs := make([]Version, len(c.in))
		for i, s := range c.in {
			vs[i] = mustVersion(t, s)
		}
		if p, ok := Primary(vs); !ok || p.String() != c.want {
			t.Errorf("%s: Primary(%v) = %s, want %s", c.name, c.in, p, c.want)
		}
	}
	if _, ok := Primary(nil); ok {
		t.Error("Primary of no versions")
	}
}

// R-PUB-003: constraints are read and matched as pub_semver's VersionConstraint.parse and VersionRange.allows do, the pre-release rule
// at an exclusive release bound included.
func TestR_PUB_003_ConstraintsFollowPubSemver(t *testing.T) {
	for _, c := range []struct {
		name, constraint string
		allows, refuses  []string
	}{
		// version_constraint_test.dart, group parse().
		{"an exact version", "1.2.3-alpha", []string{"1.2.3-alpha"}, []string{"1.2.3", "1.2.3-alpha+1", "1.2.3-beta"}},
		{"any", "any", []string{"0.0.0", "1.2.3", "12345.678.90", "0.0.0-blah"}, nil},
		{`">" minimum`, ">1.2.3", []string{"1.2.3+foo", "1.2.4"}, []string{"1.2.1", "1.2.3-build", "1.2.3"}},
		{`">=" minimum`, ">=1.2.3", []string{"1.2.3", "1.2.3+foo", "1.2.4"}, []string{"1.2.1", "1.2.3-build"}},
		{`"<" maximum`, "<1.2.3", []string{"1.2.1", "1.2.2+foo"}, []string{"1.2.3", "1.2.3+foo", "1.2.4"}},
		{`"<=" maximum`, "<=1.2.3", []string{"1.2.1", "1.2.3-build", "1.2.3"}, []string{"1.2.3+foo", "1.2.4"}},
		{"a series", ">1.0.0 >=1.2.3 <1.3.0", []string{"1.2.3", "1.2.5"}, []string{"1.2.3-pre", "1.3.0", "3.4.5"}},
		{"pre-release only", ">=1.0.0-dev.2 <1.0.0", []string{"1.0.0-dev.2", "1.0.0-dev.3"}, []string{"1.0.0-dev.1", "1.0.0"}},
		{"white space around comparisons", " >1.0.0>=1.2.3 < 1.3.0", []string{"1.2.3", "1.2.5"}, []string{"1.2.3-pre", "1.3.0", "3.4.5"}},
		{"white space around ^", " ^ 1.2.3 ", []string{"1.2.3", "1.9.9"}, []string{"2.0.0", "1.2.2"}},
		// version_range_test.dart, group allows(), each range written as the constraint that makes it.
		{"greater than min", ">1.2.3", []string{"1.3.3", "2.3.3"}, []string{"1.2.2", "1.2.3"}},
		{"min or greater", ">=1.2.3", []string{"1.2.3", "1.3.3", "2.3.3", "1.2.4-dev"}, []string{"1.2.2", "1.2.3-dev"}},
		{"less than max", "<2.3.4", []string{"2.3.3", "0.0.0"}, []string{"2.3.4", "2.4.3", "2.3.4-dev", "2.3.4--1", "2.3.4-0xA"}},
		{
			"pre-releases of max with min a pre-release of it", ">2.3.4-dev.0 <2.3.4",
			[]string{"2.3.4-dev.1"},
			[]string{"2.3.3", "2.3.4-dev", "2.3.4"},
		},
		{"pre-releases of a pre-release max", "<2.3.4-dev.2", []string{"2.3.4-dev.1"}, []string{"2.3.4-dev.2", "2.3.4-dev.3"}},
		{"max or less", ">1.2.3 <=2.3.4", []string{"2.3.3", "2.3.4", "2.3.4-dev"}, []string{"2.4.3"}},
		{"no max", ">1.2.3", []string{"1.3.3", "999.3.3"}, []string{"1.2.3"}},
		// The spec's cases: ^ with the left-most non-zero number and ^0.0.3; <2.0.0 excludes 2.0.0-dev; a build bound keeps them.
		{"^1.2.3", "^1.2.3", []string{"1.2.3", "1.2.3+1", "1.99.0"}, []string{"1.2.3-dev", "2.0.0-dev", "2.0.0--1", "2.0.0-0xA", "2.0.0-0", "2.0.0"}},
		{"^0.2.3", "^0.2.3", []string{"0.2.3", "0.2.9"}, []string{"0.3.0-0", "0.3.0", "0.2.2"}},
		{"^0.0.3", "^0.0.3", []string{"0.0.3", "0.0.4", "0.0.9+1"}, []string{"0.0.2", "0.1.0-dev", "0.1.0"}},
		{"^0.7.2-pre+1", "^0.7.2-pre+1", []string{"0.7.2-pre+1", "0.7.2-pre+2", "0.7.2"}, []string{"0.7.2-pre", "0.8.0"}},
		{"<2.0.0", "<2.0.0", []string{"1.9.9", "1.0.0"}, []string{"2.0.0-dev", "2.0.0-0", "2.0.0"}},
		{"<2.0.0+1", "<2.0.0+1", []string{"2.0.0-dev", "2.0.0"}, []string{"2.0.0+1", "2.0.0+2"}},
		{"empty", ">2.0.0 <1.0.0", nil, []string{"1.5.0", "0.0.0", "3.0.0"}},
		{"one version both ways", ">=1.0.0 <=1.0.0", []string{"1.0.0"}, []string{"1.0.0+1", "1.0.1"}},
		{"one version, one bound exclusive", ">1.0.0 <=1.0.0", nil, []string{"1.0.0"}},
		{"a version beside a bound", "1.2.3 >=1.0.0", []string{"1.2.3"}, []string{"1.2.4", "1.0.0"}},
	} {
		r := mustConstraint(t, c.constraint)
		for _, s := range c.allows {
			if !r.Allows(mustVersion(t, s)) {
				t.Errorf("%s: %q does not allow %s", c.name, c.constraint, s)
			}
		}
		for _, s := range c.refuses {
			if r.Allows(mustVersion(t, s)) {
				t.Errorf("%s: %q allows %s", c.name, c.constraint, s)
			}
		}
	}
	// version_range_test.dart, group constructor: the bound that becomes the first pre-release, and those that do not.
	for s, max := range map[string]string{
		">1.2.3 <1.2.4": "1.2.4-0", "<1.2.4-pre": "1.2.4-pre", "<=1.2.4": "1.2.4", ">=1.2.4-pre <1.2.4": "1.2.4", "<1.2.4+1": "1.2.4+1",
		"^1.2.3": "2.0.0-0", "^0.7.2": "0.8.0-0", "^0.0.3": "0.1.0-0",
	} {
		if r := mustConstraint(t, s); !r.HasMax || r.Max.String() != max {
			t.Errorf("the upper bound of %q is %s, want %s", s, r.Max, max)
		}
	}
	if !mustConstraint(t, "any").IsAny() || mustConstraint(t, ">=0.0.0").IsAny() || !mustConstraint(t, "2.0.0 1.0.0").Empty {
		t.Error("any, a lower bound or two versions read wrong")
	}
	// throws FormatException on a bad string; does not allow "any" or "^" to be mixed; Quader's bound (Q-PUB-37).
	for _, s := range []string{
		"", "   ", "foo", ">foo", "^foo", "1.0.0 foo", "1.0.0foo", "anything", "<>1.0.0", "1.0.0<", "any 1.0.0", ">=1.2.3 ^1.0.0",
		"^1.0.0 <1.2.3", "=1.0.0", "~1.0.0", "1.0", ">=1.0.0,<2.0.0", "^", "9223372036854775808.0.0", "^9223372036854775807.0.0",
		">=1.0.0 " + strings.Repeat(" ", MaxConstraintLength),
	} {
		if _, err := ParseConstraint(s); code(err) != errs.CodePubInvalidConstraint {
			t.Errorf("ParseConstraint(%q) = %v, want pub_invalid_constraint", s, err)
		}
	}
}
