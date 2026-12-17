package semver

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

func mustVersion(t *testing.T, s string) Version {
	t.Helper()
	v, err := Parse(s)
	if err != nil {
		t.Fatalf("Parse(%q): %v", s, err)
	}
	return v
}

func mustReq(t *testing.T, s string) Req {
	t.Helper()
	r, err := ParseReq(s)
	if err != nil {
		t.Fatalf("ParseReq(%q): %v", s, err)
	}
	return r
}

func code(err error) string {
	var e *errs.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// R-CARGO-005: a version is a Semantic Versioning 2.0 version as the semver crate parses one. The cases of "parse" are the crate's own,
// dtolnay/semver 1.0.27 tests/test_version.rs (test_parse), with the spec's three refusals and the bound of 128 bytes added.
func TestR_CARGO_005_AVersionIsASemanticVersion(t *testing.T) {
	t.Run("R-CARGO-005 parse", func(t *testing.T) {
		for _, s := range []string{
			"", "  ", "1", "1.2", "1.2.3-", "a.b.c", "1.2.3 abc", "1.2.3-01", "1.2.3++", "07",
			"111111111111111111111.0.0", "8\x00", "v1.0.0", "1.0", "01.0.0", "1.2.3-a..b", "1.2.3+", "1.2.3-ä",
			"1.0.0-" + strings.Repeat("a", 123),
		} {
			_, err := Parse(s)
			if code(err) != errs.CodeCargoInvalidVersion {
				t.Errorf("Parse(%q) = %v, want cargo_invalid_version", s, err)
			}
		}
		for s, want := range map[string]Version{
			"1.2.3":                             {Major: 1, Minor: 2, Patch: 3},
			"1.2.3-alpha1":                      {Major: 1, Minor: 2, Patch: 3, Pre: "alpha1"},
			"1.2.3+build5":                      {Major: 1, Minor: 2, Patch: 3, Build: "build5"},
			"1.2.3+5build":                      {Major: 1, Minor: 2, Patch: 3, Build: "5build"},
			"1.2.3-alpha1+build5":               {Major: 1, Minor: 2, Patch: 3, Pre: "alpha1", Build: "build5"},
			"1.2.3-1.alpha1.9+build5.7.3aedf":   {Major: 1, Minor: 2, Patch: 3, Pre: "1.alpha1.9", Build: "build5.7.3aedf"},
			"1.2.3-0a.alpha1.9+05build.7.3aedf": {Major: 1, Minor: 2, Patch: 3, Pre: "0a.alpha1.9", Build: "05build.7.3aedf"},
			"0.4.0-beta.1+0851523":              {Minor: 4, Pre: "beta.1", Build: "0851523"},
			"1.1.0-beta-10":                     {Major: 1, Minor: 1, Pre: "beta-10"},
			"18446744073709551615.0.0":          {Major: 1<<64 - 1},
		} {
			if got := mustVersion(t, s); got != want {
				t.Errorf("Parse(%q) = %+v, want %+v", s, got, want)
			}
			if got := mustVersion(t, s).String(); got != s {
				t.Errorf("String of %q = %q", s, got)
			}
		}
		if _, err := Parse("1.0.0-" + strings.Repeat("a", 122)); err != nil {
			t.Errorf("a version of 128 bytes: %v", err)
		}
	})
	t.Run("R-CARGO-005 the canonical version leaves out build metadata", func(t *testing.T) {
		for s, want := range map[string]string{"1.0.7": "1.0.7", "1.0.7+extra": "1.0.7", "1.0.0-rc.1+b.2": "1.0.0-rc.1", "v1": "v1"} {
			if got := Canon(s); got != want {
				t.Errorf("Canon(%q) = %q, want %q", s, got, want)
			}
		}
	})
}

// R-CARGO-005: the order is SemVer precedence, build metadata ignored. The list is semver.org 2.0.0 §11's example, which the semver
// crate 1.0.27 tests in tests/test_version.rs (test_spec_order); releases and build metadata are added around it.
func TestR_CARGO_005_VersionsAreOrderedByPrecedence(t *testing.T) {
	ordered := []string{
		"0.0.0", "0.0.1", "0.1.0", "0.9.9", "0.10.0", "1.0.0-0", "1.0.0-9", "1.0.0-10", "1.0.0-alpha", "1.0.0-alpha.1",
		"1.0.0-alpha.beta", "1.0.0-beta", "1.0.0-beta.2", "1.0.0-beta.11", "1.0.0-rc.1", "1.0.0", "1.0.1", "1.2.3-alpha1", "1.2.3",
		"2.0.0", "18446744073709551615.0.0",
	}
	for i := 1; i < len(ordered); i++ {
		a, b := mustVersion(t, ordered[i-1]), mustVersion(t, ordered[i])
		if Compare(a, b) >= 0 || Compare(b, a) <= 0 {
			t.Errorf("%s is not before %s", ordered[i-1], ordered[i])
		}
		if CompareStrings(ordered[i-1], ordered[i]) >= 0 {
			t.Errorf("the key of %s is not before the key of %s", ordered[i-1], ordered[i])
		}
	}
	if Compare(mustVersion(t, "1.2.3+23"), mustVersion(t, "1.2.3+42")) != 0 {
		t.Error("build metadata takes part in the order")
	}
	shuffled := slices.Clone(ordered)
	slices.Reverse(shuffled)
	shuffled = append(shuffled, "not-a-version")
	slices.SortFunc(shuffled, CompareStrings)
	if want := append([]string{"not-a-version"}, ordered...); !slices.Equal(shuffled, want) {
		t.Errorf("sorted by key: %v", shuffled)
	}
}

// bounded is a row of the Cargo Book's tables: a requirement and the range it stands for, lo inclusive, hi exclusive ("" none).
type bounded struct{ req, lo, hi string }

// R-CARGO-005: the Cargo Book's tables of requirements, doc/book/src/reference/specifying-dependencies.md at the tag rust-1.100.0 of
// rust-lang/cargo ("Default requirements", "Caret requirements", "Tilde requirements", "Wildcard requirements"): each row's
// requirement matches every release of a grid in its range and none outside, and its bounds are checked one by one.
func TestR_CARGO_005_TheBooksRequirementTables(t *testing.T) {
	rows := []bounded{
		// Default requirements.
		{"1.2.3", "1.2.3", "2.0.0"},
		{"1.2", "1.2.0", "2.0.0"},
		{"1", "1.0.0", "2.0.0"},
		{"0.2.3", "0.2.3", "0.3.0"},
		{"0.2", "0.2.0", "0.3.0"},
		{"0.0.3", "0.0.3", "0.0.4"},
		{"0.0", "0.0.0", "0.1.0"},
		{"0", "0.0.0", "1.0.0"},
		// Caret requirements: the same with a caret.
		{"^1.2.3", "1.2.3", "2.0.0"},
		{"^1.2", "1.2.0", "2.0.0"},
		{"^1", "1.0.0", "2.0.0"},
		{"^0.2.3", "0.2.3", "0.3.0"},
		{"^0.2", "0.2.0", "0.3.0"},
		{"^0.0.3", "0.0.3", "0.0.4"},
		{"^0.0", "0.0.0", "0.1.0"},
		{"^0", "0.0.0", "1.0.0"},
		// Tilde requirements.
		{"~1.2.3", "1.2.3", "1.3.0"},
		{"~1.2", "1.2.0", "1.3.0"},
		{"~1", "1.0.0", "2.0.0"},
		// Wildcard requirements.
		{"*", "0.0.0", ""},
		{"1.*", "1.0.0", "2.0.0"},
		{"1.2.*", "1.2.0", "1.3.0"},
		// Comparison requirements and "Multiple version requirements": the examples, their ranges by the operators' meaning.
		{">= 1.2.0", "1.2.0", ""},
		{"> 1", "2.0.0", ""},
		{"< 2", "0.0.0", "2.0.0"},
		{"= 1.2.3", "1.2.3", "1.2.4"},
		{">= 1.2, < 1.5", "1.2.0", "1.5.0"},
	}
	var grid []Version
	for ma := range uint64(4) {
		for mi := range uint64(5) {
			for pa := range uint64(6) {
				grid = append(grid, Version{Major: ma, Minor: mi, Patch: pa})
			}
		}
	}
	for _, row := range rows {
		r := mustReq(t, row.req)
		lo := mustVersion(t, row.lo)
		for _, v := range grid {
			in := Compare(v, lo) >= 0 && (row.hi == "" || Compare(v, mustVersion(t, row.hi)) < 0)
			if r.Matches(v) != in {
				t.Errorf("%q matches %s: %v, the Book's range [%s, %s) says %v", row.req, v, !in, row.lo, row.hi, in)
			}
		}
		if !r.Matches(lo) {
			t.Errorf("%q does not match its lower bound %s", row.req, row.lo)
		}
		if row.hi != "" && r.Matches(mustVersion(t, row.hi)) {
			t.Errorf("%q matches its upper bound %s", row.req, row.hi)
		}
	}
	if r := mustReq(t, "<1.2, ^1.2.2"); slices.ContainsFunc(grid, r.Matches) {
		t.Error(`"<1.2, ^1.2.2" matches a version; the Book says none`)
	}
}

// R-CARGO-005: a pre-release matches only a comparator of its own MAJOR.MINOR.PATCH that names a pre-release; build metadata is
// ignored. The first rows are the Cargo Book's "Pre-releases" section (specifying-dependencies.md, tag rust-1.100.0); the rest are
// the semver crate's own cases, dtolnay/semver 1.0.27 tests/test_version_req.rs (test_basic to test_wildcard, test_cargo3202).
func TestR_CARGO_005_RequirementsMatchAsCargoMatches(t *testing.T) {
	cases := []struct {
		req       string
		all, none []string
	}{
		// The Book.
		{"1.0", nil, []string{"1.0.0-alpha"}},
		{">=1.0.0-alpha", []string{"1.0.0-alpha", "1.0.0-beta", "1.0.0", "1.2.0"}, []string{"1.0.1-alpha", "0.9.0"}},
		{"1.0.0-alpha", []string{"1.0.0-beta", "1.0.0", "1.2.0"}, []string{"1.0.1-alpha", "1.0.1-beta", "2.0.0"}},
		{"1.0.0-beta", []string{"1.0.0-beta"}, []string{"1.0.0-alpha"}},
		{"=1.0.0", []string{"1.0.0+21AF26D3"}, nil},
		// The semver crate.
		{"1.0.0", []string{"1.0.0", "1.1.0", "1.0.1"}, []string{"0.9.9", "0.10.0", "0.1.0", "1.0.0-pre", "1.0.1-pre"}},
		{"=1.0.0", []string{"1.0.0"}, []string{"1.0.1", "0.9.9", "0.10.0", "0.1.0", "1.0.0-pre"}},
		{"=0.9.0", []string{"0.9.0"}, []string{"0.9.1", "1.9.0", "0.0.9", "0.9.0-pre"}},
		{"=0.0.2", []string{"0.0.2"}, []string{"0.0.1", "0.0.3", "0.0.2-pre"}},
		{"=0.1.0-beta2.a", []string{"0.1.0-beta2.a"}, []string{"0.9.1", "0.1.0", "0.1.1-beta2.a", "0.1.0-beta2"}},
		{"=0.1.0+meta", []string{"0.1.0", "0.1.0+meta", "0.1.0+any"}, nil},
		{">= 1.0.0", []string{"1.0.0", "2.0.0"}, []string{"0.1.0", "0.0.1", "1.0.0-pre", "2.0.0-pre"}},
		{
			">= 2.1.0-alpha2",
			[]string{"2.1.0-alpha2", "2.1.0-alpha3", "2.1.0", "3.0.0"},
			[]string{"2.0.0", "2.1.0-alpha1", "2.0.0-alpha2", "3.0.0-alpha2"},
		},
		{"< 1.0.0", []string{"0.1.0", "0.0.1"}, []string{"1.0.0", "1.0.0-beta", "1.0.1", "0.9.9-alpha"}},
		{
			"<= 2.1.0-alpha2",
			[]string{"2.1.0-alpha2", "2.1.0-alpha1", "2.0.0", "1.0.0"},
			[]string{"2.1.0", "2.2.0-alpha1", "2.0.0-alpha2", "1.0.0-alpha2"},
		},
		{">1.0.0-alpha, <1.0.0", []string{"1.0.0-beta"}, nil},
		{">1.0.0-alpha, <1.0", nil, []string{"1.0.0-beta"}},
		{">1.0.0-alpha, <1", nil, []string{"1.0.0-beta"}},
		{"> 0.0.9, <= 2.5.3", []string{"0.0.10", "1.0.0", "2.5.3"}, []string{"0.0.8", "2.5.4"}},
		{"0.3.0, 0.4.0", nil, []string{"0.0.8", "0.3.0", "0.4.0"}},
		{"<= 0.2.0, >= 0.5.0", nil, []string{"0.0.8", "0.3.0", "0.5.1"}},
		{"0.1.0, 0.1.4, 0.1.6", []string{"0.1.6", "0.1.9"}, []string{"0.1.0", "0.1.4", "0.2.0"}},
		{
			">=0.5.1-alpha3, <0.6",
			[]string{"0.5.1-alpha3", "0.5.1-alpha4", "0.5.1-beta", "0.5.1", "0.5.5"},
			[]string{"0.5.1-alpha1", "0.5.2-alpha3", "0.5.5-pre", "0.5.0-pre", "0.6.0", "0.6.0-pre"},
		},
		{"~1", []string{"1.0.0", "1.0.1", "1.1.1"}, []string{"0.9.1", "2.9.0", "0.0.9"}},
		{"~1.2", []string{"1.2.0", "1.2.1"}, []string{"1.1.1", "1.3.0", "0.0.9"}},
		{"~1.2.2", []string{"1.2.2", "1.2.4"}, []string{"1.2.1", "1.9.0", "1.0.9", "2.0.1", "0.1.3"}},
		{
			"~1.2.3-beta.2",
			[]string{"1.2.3", "1.2.4", "1.2.3-beta.2", "1.2.3-beta.4"},
			[]string{"1.3.3", "1.1.4", "1.2.3-beta.1", "1.2.4-beta.2"},
		},
		{"^1", []string{"1.1.2", "1.1.0", "1.2.1", "1.0.1"}, []string{"0.9.1", "2.9.0", "0.1.4", "1.0.0-beta1", "0.1.0-alpha", "1.0.1-pre"}},
		{"^1.1", []string{"1.1.2", "1.1.0", "1.2.1"}, []string{"0.9.1", "2.9.0", "1.0.1", "0.1.4"}},
		{
			"^1.1.2",
			[]string{"1.1.2", "1.1.4", "1.2.1"},
			[]string{"0.9.1", "2.9.0", "1.1.1", "0.0.1", "1.1.2-alpha1", "1.1.3-alpha1", "2.9.0-alpha1"},
		},
		{"^0.1.2", []string{"0.1.2", "0.1.4"}, []string{"0.9.1", "2.9.0", "1.1.1", "0.0.1", "0.1.2-beta", "0.1.3-alpha", "0.2.0-pre"}},
		{
			"^0.5.1-alpha3",
			[]string{"0.5.1-alpha3", "0.5.1-alpha4", "0.5.1-beta", "0.5.1", "0.5.5"},
			[]string{"0.5.1-alpha1", "0.5.2-alpha3", "0.5.5-pre", "0.5.0-pre", "0.6.0"},
		},
		{"^0.0.2", []string{"0.0.2"}, []string{"0.9.1", "2.9.0", "1.1.1", "0.0.1", "0.1.4"}},
		{"^0.0", []string{"0.0.2", "0.0.0"}, []string{"0.9.1", "2.9.0", "1.1.1", "0.1.4"}},
		{"^0", []string{"0.9.1", "0.0.2", "0.0.0"}, []string{"2.9.0", "1.1.1"}},
		{
			"^1.4.2-beta.5",
			[]string{"1.4.2", "1.4.3", "1.4.2-beta.5", "1.4.2-beta.6", "1.4.2-c"},
			[]string{"0.9.9", "2.0.0", "1.4.2-alpha", "1.4.2-beta.4", "1.4.3-beta.5"},
		},
		{"*", []string{"0.9.1", "2.9.0", "0.0.9", "1.0.1", "1.1.1"}, []string{"1.0.0-pre"}},
		{"x", []string{"0.9.1"}, []string{"1.0.0-pre"}},
		{"1.*", []string{"1.2.0", "1.2.1", "1.1.1", "1.3.0"}, []string{"0.0.9", "1.2.0-pre"}},
		{"1.X", []string{"1.2.0"}, []string{"2.0.0"}},
		{"1.*.*", []string{"1.2.0"}, []string{"2.0.0"}},
		{"1.2.*", []string{"1.2.0", "1.2.2", "1.2.4"}, []string{"1.9.0", "1.0.9", "2.0.1", "0.1.3", "1.2.2-pre"}},
		{"1.2.x", []string{"1.2.0"}, []string{"1.3.0"}},
		{"=2.1.1-really.0", []string{"2.1.1-really.0"}, nil},
		{"0.*.*", []string{"0.5.0"}, []string{"1.0.0"}},
		{">=1.*", []string{"1.0.0", "2.0.0"}, []string{"0.9.0"}},
	}
	for _, c := range cases {
		r := mustReq(t, c.req)
		for _, s := range c.all {
			if !r.Matches(mustVersion(t, s)) {
				t.Errorf("%q does not match %s", c.req, s)
			}
		}
		for _, s := range c.none {
			if r.Matches(mustVersion(t, s)) {
				t.Errorf("%q matches %s", c.req, s)
			}
		}
	}
}

// R-CARGO-005: what the grammar refuses is 400 cargo_invalid_requirement. The cases are the semver crate's errors, dtolnay/semver
// 1.0.27 tests/test_version_req.rs (test_multiple, test_whitespace_delimited_comparator_sets, test_wildcard, test_logical_or,
// test_parse, test_comparator_parse, test_digit_after_wildcard, test_wildcard_and_another), with Quader's length bound added.
func TestR_CARGO_005_RequirementsOutsideTheGrammarAreRefused(t *testing.T) {
	var many []string
	for i := 1; i <= 33; i++ {
		many = append(many, fmt.Sprintf(">%d", i))
	}
	for _, s := range []string{
		"> 0.1.0,", "> 0.3.0, ,", "1.2.3 - 2.3.4", strings.Join(many, ", "), "> 0.0.9 <= 2.5.3", "",
		"=1.2.3 || =2.3.4", "1.1 || =1.2.3", "6.* || 8.* || >= 10.*", "\x00", ">= >= 0.0.2", ">== 0.0.2", "a.0.0", "1.0.0-", ">=",
		"1.2.3-01", "1.2.3+4.", ">", "1.", "1.*.", "1.2.3+4ÿ", "*.1", "1.*.1", ">=1.*.1", "*, 0.20.0-any", "0.20.0-any, *",
		"0.20.0-any, *, 1.0", "1.2-alpha", "\t1.0", "~>1.0", "1.0, " + strings.Repeat(" ", MaxReqLength),
	} {
		if _, err := ParseReq(s); code(err) != errs.CodeCargoInvalidRequirement {
			t.Errorf("ParseReq(%q) = %v, want cargo_invalid_requirement", s, err)
		}
	}
	if _, err := ParseReq(strings.Join(many[:32], ", ")); err != nil {
		t.Errorf("32 comparators: %v", err)
	}
	for _, op := range []string{"=", ">", ">=", "<", "<=", "~", "^"} {
		for _, v := range []string{
			"1.2.3-1a", "1.2.3+1a", "1.2.3-01a", "1.2.3+01", "1.2.3-1+1", "1.2.3-1-1+1-1-1", "1.2.3-1a+1a",
			"1.2.3-1a-1a+1a-1a-1a",
		} {
			if _, err := ParseReq(op + " " + v); err != nil {
				t.Errorf("ParseReq(%q): %v", op+" "+v, err)
			}
		}
	}
}

// R-CARGO-005: a rust-version is a partial version without an operator, a pre-release or build metadata.
func TestR_CARGO_005_ARustVersionIsAPartialVersion(t *testing.T) {
	for _, s := range []string{"1", "1.70", "1.70.0"} {
		if err := ValidRustVersion(s); err != nil {
			t.Errorf("%q: %v", s, err)
		}
	}
	for _, s := range []string{"", "1.", "^1.70", "1.70.0-beta", "1.70.0+b", "1.70.0.1", "01.70", "v1.70"} {
		if err := ValidRustVersion(s); code(err) != errs.CodeCargoInvalidVersion {
			t.Errorf("%q = %v, want cargo_invalid_version", s, err)
		}
	}
}

// R-CARGO-005: whatever the string, the parsers return a value or an error and never panic; a requirement they accept matches every
// version without panicking, and a version they accept prints as it was written.
func FuzzR_CARGO_005_ParseReq(f *testing.F) {
	for _, s := range []string{"1.2.3", "^0.2", "~1", "*", "1.*", ">= 1.2, < 1.5", ">=1.0.0-alpha+b", "1.2.3-01", "x.1"} {
		f.Add(s, "1.2.3-alpha.1+b")
	}
	f.Fuzz(func(t *testing.T, req, ver string) {
		v, verr := Parse(ver)
		if verr == nil && v.String() != ver {
			t.Fatalf("Parse(%q).String() = %q", ver, v.String())
		}
		r, err := ParseReq(req)
		if err != nil {
			return
		}
		if len(r.Comparators) > MaxComparators {
			t.Fatalf("%q has %d comparators", req, len(r.Comparators))
		}
		if verr == nil {
			r.Matches(v)
		}
	})
}
