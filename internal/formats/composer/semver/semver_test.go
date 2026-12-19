package semver

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

func code(err error) string {
	var e *errs.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// R-COMPOSER-004: a version normalizes as composer/semver 3.6.0's VersionParser::normalize normalizes it, by its own tables
// (successfulNormalizedVersions, failingNormalizedVersions and isValidVersions of tests/VersionParserTest.php).
func TestR_COMPOSER_004_VersionsNormalizeAsComposerNormalizesThem(t *testing.T) {
	for _, c := range normalizeTable {
		if got, err := Normalize(c.in); err != nil || got != c.want {
			t.Errorf("%s: Normalize(%q) = %q, %v; want %q", c.name, c.in, got, err, c.want)
		}
	}
	for _, c := range normalizeFails {
		if got, err := Normalize(c.in); code(err) != errs.CodeComposerInvalidVersion {
			t.Errorf("%s: Normalize(%q) = %q, %v; want composer_invalid_version", c.name, c.in, got, err)
		}
	}
	for _, c := range isValidTable {
		if _, err := Normalize(c.in); (err == nil) != c.want {
			t.Errorf("Normalize(%q): %v, want valid %v", c.in, err, c.want)
		}
	}
	// The spec's examples (R-COMPOSER-004) and the bound of 256 bytes.
	for in, want := range map[string]string{
		"v1.2": "1.2.0.0", "1.0.0-beta.1": "1.0.0.0-beta1", "1.0-RC2": "1.0.0.0-RC2", "1.2.3-p1": "1.2.3.0-patch1",
		"2026.12.18": "2026.12.18.0", "dev-main": "dev-main", "2.x-dev": "2.9999999.9999999.9999999-dev",
		"dev-" + strings.Repeat("a", 252): "dev-" + strings.Repeat("a", 252),
	} {
		if got, err := Normalize(in); err != nil || got != want {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := Normalize("dev-" + strings.Repeat("a", 253)); code(err) != errs.CodeComposerInvalidVersion {
		t.Errorf("a version of 257 bytes: %v, want composer_invalid_version", err)
	}
	if _, err := Normalize("1A" + strings.Repeat("0", 250)); code(err) != errs.CodeComposerInvalidVersion {
		t.Errorf("a version of 252 bytes whose normalized form has 263: %v, want composer_invalid_version", err)
	}
}

// R-COMPOSER-004: the alias messages of testNormalizeFailsAndReportsAliasIssue and testNormalizeFailsAndReportsAliaseeIssue.
func TestR_COMPOSER_004_AnAliasThatIsNoExactVersionIsNamed(t *testing.T) {
	if _, err := normalize("^2.0", "1.0.0+foo as ^2.0"); err == nil || !strings.Contains(err.Error(), "the alias must be an exact version") {
		t.Errorf("alias: %v", err)
	}
	if _, err := normalize("^2.0", "^2.0 as 1.0.0+foo"); err == nil || !strings.Contains(err.Error(), "the alias source must be an exact version") {
		t.Errorf("aliasee: %v", err)
	}
}

// R-COMPOSER-004: branches, numeric alias prefixes and stabilities by composer/semver 3.6.0's tables (successfulNormalizedBranches,
// numericAliasVersions, stabilityProvider and testNormalizeStability of tests/VersionParserTest.php).
func TestR_COMPOSER_004_BranchesAndStabilitiesAsComposerReadsThem(t *testing.T) {
	for _, c := range branchTable {
		if got := NormalizeBranch(c.in); got != c.want {
			t.Errorf("%s: NormalizeBranch(%q) = %q, want %q", c.name, c.in, got, c.want)
		}
	}
	for _, c := range aliasPrefixTable {
		got, ok := ParseNumericAliasPrefix(c.in)
		if got != c.want || ok != (c.want != "") {
			t.Errorf("ParseNumericAliasPrefix(%q) = %q, %v; want %q", c.in, got, ok, c.want)
		}
	}
	for _, c := range stabilityTable {
		if got := ParseStability(c.in); got != c.want {
			t.Errorf("ParseStability(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// R-COMPOSER-004: constraints parse into the constraints composer/semver 3.6.0's tests expect, compared by their strings as those tests
// compare them, and the constraints its tests refuse are refused; the bounds of 1,024 bytes and 64 alternatives.
func TestR_COMPOSER_004_ConstraintsParseAsComposerParsesThem(t *testing.T) {
	for _, c := range constraintTable {
		got, err := ParseConstraints(c.in)
		if err != nil {
			t.Errorf("%s: ParseConstraints(%q): %v", c.name, c.in, err)
			continue
		}
		if got.String() != c.want {
			t.Errorf("%s: ParseConstraints(%q) = %s, want %s", c.name, c.in, got, c.want)
		}
	}
	for _, c := range constraintFails {
		if got, err := ParseConstraints(c.in); code(err) != errs.CodeComposerInvalidConstraint {
			t.Errorf("%s: ParseConstraints(%q) = %v, %v; want composer_invalid_constraint", c.name, c.in, got, err)
		}
	}
	if _, err := ParseConstraints("~>1.2"); err == nil || !strings.Contains(err.Error(), `Invalid operator "~>"`) {
		t.Errorf("~>1.2: %v", err)
	}
	long := ">=1.0 <2.0 " + strings.Repeat(" ", MaxConstraintBytes-11)
	if _, err := ParseConstraints(long); err != nil {
		t.Errorf("a constraint of %d bytes: %v", len(long), err)
	}
	if _, err := ParseConstraints(long + " "); code(err) != errs.CodeComposerInvalidConstraint {
		t.Errorf("a constraint of %d bytes: %v, want composer_invalid_constraint", len(long)+1, err)
	}
	alts := strings.Repeat("1.0 || ", MaxAlternatives-1) + "1.0"
	if _, err := ParseConstraints(alts); err != nil {
		t.Errorf("%d alternatives: %v", MaxAlternatives, err)
	}
	if _, err := ParseConstraints(alts + " || 1.0"); code(err) != errs.CodeComposerInvalidConstraint {
		t.Errorf("%d alternatives: %v, want composer_invalid_constraint", MaxAlternatives+1, err)
	}
}

// R-COMPOSER-004: a constraint matches another as composer/semver 3.6.0's Constraint::matches does, both ways round
// (successfulVersionMatches and failingVersionMatches of tests/Constraint/ConstraintTest.php), and an and does not match an or that has
// no version in common with it (testConjunctiveMatchesDisjunctiveFalse of tests/Constraint/MultiConstraintTest.php,
// testComplexConjunctive of tests/VersionParserTest.php).
func TestR_COMPOSER_004_ConstraintsMatchAsComposerMatchesThem(t *testing.T) {
	for _, c := range matchTable {
		req, err := NewConstraint(c.reqOp, c.reqVersion)
		if err != nil {
			t.Fatal(err)
		}
		prov, err := NewConstraint(c.provOp, c.provVersion)
		if err != nil {
			t.Fatal(err)
		}
		if got := req.Matches(prov); got != c.want {
			t.Errorf("%s %s matches %s %s = %v, want %v", c.reqOp, c.reqVersion, c.provOp, c.provVersion, got, c.want)
		}
		if got := prov.Matches(req); got != c.want {
			t.Errorf("%s %s matches %s %s = %v, want %v", c.provOp, c.provVersion, c.reqOp, c.reqVersion, got, c.want)
		}
	}
	single := func(o, v string) Constraint { c, _ := NewConstraint(o, v); return c }
	and := &Multi{constraints: []Constraint{single(">", "1.0"), single("<", "1.2")}, conjunctive: true}
	or := &Multi{constraints: []Constraint{single("<", "1.0"), single(">", "2.0")}}
	if and.Matches(or) || or.Matches(and) {
		t.Error("[>1.0 <1.2] matches [<1.0 || >2.0]")
	}
	if !and.Matches(single("==", "1.1")) || and.Matches(single("==", "1.2")) {
		t.Error("[>1.0 <1.2] against == 1.1 and == 1.2")
	}
	parsed, err := ParseConstraints("~0.1 || ~1.0 !=1.0.1")
	if err != nil || parsed.Matches(single("=", "1.0.1.0")) {
		t.Errorf("~0.1 || ~1.0 !=1.0.1 allows 1.0.1.0 (%v)", err)
	}
	if _, err := NewConstraint("!==", "1.0"); code(err) != errs.CodeComposerInvalidConstraint {
		t.Errorf("the operator !==: %v", err)
	}
}

// R-COMPOSER-004: Comparator::compare by composer/semver 3.6.0's tables (tests/ComparatorTest.php), and whether a version satisfies a
// constraint by Semver::satisfies' table (satisfiesProvider of tests/SemverTest.php).
func TestR_COMPOSER_004_VersionsCompareAndSatisfyAsComposerDoes(t *testing.T) {
	for _, c := range compareTable {
		if got, err := CompareOp(c.v1, c.op, c.v2); err != nil || got != c.want {
			t.Errorf("%s %s %s = %v, %v; want %v", c.v1, c.op, c.v2, got, err, c.want)
		}
	}
	for _, c := range satisfiesTable {
		n, err := Normalize(c.version)
		if err != nil {
			t.Fatal(err)
		}
		con, err := ParseConstraints(c.constraint)
		if err != nil {
			t.Fatal(err)
		}
		if got := Satisfies(con, n); got != c.want {
			t.Errorf("%s satisfies %q = %v, want %v", c.version, c.constraint, got, c.want)
		}
	}
}

// R-COMPOSER-004: Quader's order: dev < alpha < beta < RC < release < patch over normalized versions, a dev- branch below every other
// version and the branches by name.
func TestR_COMPOSER_004_TheOrderOfVersions(t *testing.T) {
	in := []string{
		"dev-main", "1.0.0", "1.0.0-patch1", "1.0.0-beta", "dev-feature", "0.1", "1.0.0-RC1", "1.0.0-alpha2", "1.0.0-dev",
		"2.9999999.9999999.9999999-dev", "10.0.0", "1.0.0-alpha10",
	}
	var norm []string
	for _, v := range in {
		n, err := Normalize(v)
		if err != nil {
			t.Fatal(err)
		}
		norm = append(norm, n)
	}
	slices.SortFunc(norm, Compare)
	want := []string{
		"dev-feature", "dev-main", "0.1.0.0", "1.0.0.0-dev", "1.0.0.0-alpha2", "1.0.0.0-alpha10", "1.0.0.0-beta",
		"1.0.0.0-RC1", "1.0.0.0", "1.0.0.0-patch1", "2.9999999.9999999.9999999-dev", "10.0.0.0",
	}
	if !slices.Equal(norm, want) {
		t.Errorf("order %q,\nwant  %q", norm, want)
	}
}

// R-COMPOSER-004: PHP's version_compare where composer/semver's tables do not reach it: leading zeros, numbers past 64 bits, a NUL,
// a version that starts with "#", empty parts (checked against PHP 8.5.8, which reads a number past 64 bits as 2^63-1; 8.5.14 compares its digits, see phpCompare).
func TestR_COMPOSER_004_VersionCompareAsPHPComparesVersions(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"1.0", "1.0.0", -1},
		{"1.0.0", "1.0", 1},
		{"007", "7", 0},
		{"1.10", "1.9", 1},
		{"99999999999999999999999", "99999999999999999998", 1},
		{"1.0pl1", "1.0", 1},
		{"1.0rc1", "1.0", -1},
		{"1.0-dev", "1.0-alpha", -1},
		{"1.0a", "1.0alpha", 0},
		{"1.0\x002", "1.0", 0},
		{"", "1", -1},
		{"", "", 0},
		{"#", "1", 0},
		{".", "", 1},
		{"1..2", "1.2", 0},
		{"1-2_3+4", "1.2.3.4", 0},
		{"1.0.x", "1.0", -1},
	} {
		if got := phpCompare(c.a, c.b); got != c.want {
			t.Errorf("version_compare(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
	if got := manipulate([]string{"", "99999999999999999999", "0", "0", "0"}, 1, 1); got != "1.0E+20.0.0.0" {
		t.Errorf("a major past 64 bits plus one = %q, as PHP writes 1.0E+20", got)
	}
	if got := manipulate([]string{"", "9223372036854775807", "0", "0", "0"}, 1, 1); got != "9.2233720368548E+18.0.0.0" {
		t.Errorf("PHP_INT_MAX plus one = %q", got)
	}
}

// R-COMPOSER-004: whatever the input, the parsers answer a value or composer_invalid_version or composer_invalid_constraint and never
// panic; what Normalize gives is a version again.
func FuzzR_COMPOSER_004_ParseConstraints(f *testing.F) {
	for _, s := range []string{
		"^1.2", "~1.2.0 || >=2.0,<2.5", "1.0 - 2.0", "dev-main#abc as 1.0", ">2.0@stable,@dev", "1.*", "v1.x-dev",
		"~2.0.3.x-dev", "^0.0.3-stable", "1.0\n 2.0", "  > 2.0  ,  <=  3.0 ", "99999999999999999999.*",
	} {
		f.Add(s, "1.2.3")
	}
	f.Fuzz(func(t *testing.T, constraint, version string) {
		n, verr := Normalize(version)
		if verr != nil && code(verr) != errs.CodeComposerInvalidVersion {
			t.Fatalf("Normalize(%q): %v", version, verr)
		}
		// Composer's normalize is not idempotent ("0000:00" gives "0000.00", which gives "0000.00.0.0"), but what it gives is a version.
		if verr == nil {
			if _, err := Normalize(n); err != nil {
				t.Fatalf("Normalize(%q) = %q, which does not normalize: %v", version, n, err)
			}
		}
		c, err := ParseConstraints(constraint)
		if err != nil {
			if code(err) != errs.CodeComposerInvalidConstraint {
				t.Fatalf("ParseConstraints(%q): %v", constraint, err)
			}
			return
		}
		_ = c.String()
		if verr == nil {
			Satisfies(c, n)
		}
	})
}

// TestR_COMPOSER_018_AVersionIsShownAsPackagistShowsIt: the display form drops a classical version's fourth number where it is 0 and
// writes a numeric branch with its x; a dev- branch, a fourth number other than 0 and a form a date also normalizes to stay as normalized.
// No two normalized forms of the tables share a display form, and a shortened form normalizes back to its own (formats/composer.md
// Q-COMPOSER-41). Unit, milliseconds.
func TestR_COMPOSER_018_AVersionIsShownAsPackagistShowsIt(t *testing.T) {
	for in, want := range map[string]string{
		"1.2.0": "1.2.0", "v1.2": "1.2.0", "1.2.0.0": "1.2.0", "1.2.3.4": "1.2.3.4", "1.0.0-beta.1": "1.0.0-beta1", "1.0-RC2": "1.0.0-RC2",
		"1.2.3-p1": "1.2.3-patch1", "1.0.0-dev": "1.0.0-dev", "2.x-dev": "2.x-dev", "2.1.x-dev": "2.1.x-dev", "1.2.3.x-dev": "1.2.3.x-dev",
		"dev-main": "dev-main", "2026.12.18": "2026.12.18.0", "2026-12-18": "2026.12.18", "20261218": "20261218",
		"2024.10.0": "2024.10.0.0",
	} {
		n, err := Normalize(in)
		if err != nil {
			t.Fatalf("Normalize(%q): %v", in, err)
		}
		if got := Display(n); got != want {
			t.Errorf("Display(%q) of %q = %q, want %q", n, in, got, want)
		}
	}
	seen := map[string]string{}
	for _, c := range normalizeTable {
		d := Display(c.want)
		if back, err := Normalize(d); d != c.want && (err != nil || back != c.want) {
			t.Errorf("Display(%q) = %q normalizes to %q, %v", c.want, d, back, err)
		}
		if other, ok := seen[d]; ok && other != c.want {
			t.Errorf("%q and %q share the display form %q", other, c.want, d)
		}
		seen[d] = c.want
	}
}

// R-COMPOSER-026: a constraint's ceiling, which the end-of-life verdict of a version's PHP reads (Q-VULN-378): ^7.4 admits nothing from
// 8.0 on, an or only when every alternative is below, an and when one part is; a lower bound, "*" and a branch have none.
func TestR_COMPOSER_026_AConstraintIsBelowAVersionAtItsCeiling(t *testing.T) {
	for _, c := range []struct {
		constraint, version string
		want                bool
	}{
		{"^7.4", "8.0.0.0", true},
		{"^7.4", "7.4.0.0", false},
		{"^7.4 || ^8.0", "8.0.0.0", false},
		{"^7.4 || ^8.0", "9.0.0.0", true},
		{">=7.2 <8.1", "8.1.0.0", true},
		{">=7.2 <8.1", "8.0.0.0", false},
		{"7.4.*", "7.5.0.0", true},
		{"<=8.0.30", "8.0.30.0", false},
		{"8.0.30", "8.0.31.0", true},
		{">=8.1", "99.0.0.0", false},
		{"*", "1.0.0.0", false},
		{"!=8.0.0", "9.0.0.0", false},
		{"dev-main", "1.0.0.0", false},
		{"^8.0", "dev-main", false},
	} {
		parsed, err := ParseConstraints(c.constraint)
		if err != nil {
			t.Fatalf("%s: %v", c.constraint, err)
		}
		if got := Below(parsed, c.version); got != c.want {
			t.Errorf("Below(%s, %s) = %v, want %v", c.constraint, c.version, got, c.want)
		}
	}
}
