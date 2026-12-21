package version

import (
	"bytes"
	"errors"
	"regexp"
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

// openVSXPattern is Open VSX's SemanticVersion.VERSION_PARSE_PATTERN at tag v1.5.0, the regular expression semver.org suggests,
// copied as written; RE2 reads Java's named groups.
var openVSXPattern = regexp.MustCompile(`^(?<major>0|[1-9]\d*)\.(?<minor>0|[1-9]\d*)\.(?<patch>0|[1-9]\d*)(?:-(?<prerelease>(?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*)(?:\.(?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*))*))?(?:\+(?<buildmetadata>[0-9a-zA-Z-]+(?:\.[0-9a-zA-Z-]+)*))?$`)

// R-VSX-003: a version is what Open VSX's pattern takes, with its numbers within Java's int. The strings are the valid and invalid
// examples semver.org's regular expression is published with (regex101.com/r/vkijKf/1, the link Open VSX's source names), each held
// to the pattern itself as well, and the bounds of Quader and Java added.
func TestR_VSX_003_AVersionIsWhatOpenVSXParses(t *testing.T) {
	valid := []string{
		"0.0.4", "1.2.3", "10.20.30", "1.1.2-prerelease+meta", "1.1.2+meta", "1.1.2+meta-valid", "1.0.0-alpha", "1.0.0-beta",
		"1.0.0-alpha.beta", "1.0.0-alpha.beta.1", "1.0.0-alpha.1", "1.0.0-alpha0.valid", "1.0.0-alpha.0valid",
		"1.0.0-alpha-a.b-c-somethinglong+build.1-aef.1-its-okay", "1.0.0-rc.1+build.1", "2.0.0-rc.1+build.123", "1.2.3-beta",
		"10.2.3-DEV-SNAPSHOT", "1.2.3-SNAPSHOT-123", "1.0.0", "2.0.0", "1.1.7", "2.0.0+build.1848", "2.0.1-alpha.1227",
		"1.0.0-alpha+beta", "1.2.3----RC-SNAPSHOT.12.9.1--.12+788", "1.2.3----R-S.12.9.1--.12+meta", "1.2.3----RC-SNAPSHOT.12.9.1--.12",
		"1.0.0+0.build.1-rc.10000aaa-kk-0.1", "1.0.0-0A.is.legal", "2.1.2026121808", "2147483647.0.0",
	}
	invalid := []string{
		"1", "1.2", "1.2.3-0123", "1.2.3-0123.0123", "1.1.2+.123", "+invalid", "-invalid", "-invalid+invalid", "-invalid.01", "alpha",
		"alpha.beta", "alpha.beta.1", "alpha.1", "alpha+beta", "alpha_beta", "alpha.", "alpha..", "beta", "1.0.0-alpha_beta", "-alpha.",
		"1.0.0-alpha..", "1.0.0-alpha..1", "1.0.0-alpha...1", "01.1.1", "1.01.1", "1.1.01", "1.2.3.DEV", "1.2-SNAPSHOT",
		"1.2.31.2.3----RC-SNAPSHOT.12.09.1--..12+788", "1.2-RC-SNAPSHOT", "-1.0.3-gamma+b7718", "+justmeta", "9.8.7+meta+meta",
		"9.8.7-whatever+meta+meta", "", "v1.0.0", " 1.0.0", "1.0.0 ", "1.0.0-", "1.0.0+", "1.0.0-ä", "1.0.0\x00", "latest",
		"pre-release",
	}
	for _, s := range valid {
		if !openVSXPattern.MatchString(s) {
			t.Errorf("%q is listed valid but Open VSX's pattern refuses it", s)
		}
		v, err := Parse(s)
		if err != nil || v.String() != s {
			t.Errorf("Parse(%q) = %v, %v", s, v, err)
		}
	}
	for _, s := range invalid {
		if openVSXPattern.MatchString(s) {
			t.Errorf("%q is listed invalid but Open VSX's pattern takes it", s)
		}
		if _, err := Parse(s); code(err) != errs.CodeVSXInvalidVersion {
			t.Errorf("Parse(%q) = %v, want vsx_invalid_version", s, err)
		}
	}
	// Valid in SemVer and in the pattern, refused by Open VSX's Integer.parseInt and so here; and Quader's length bound.
	for _, s := range []string{"2147483648.0.0", "0.4294967296.0", "99999999999999999999999.999999999.99999999", "1.0.0-" + strings.Repeat("a", 123)} {
		if _, err := Parse(s); code(err) != errs.CodeVSXInvalidVersion {
			t.Errorf("Parse(%q) = %v, want vsx_invalid_version", s, err)
		}
	}
	v, _ := Parse("1.2.3-beta.11+exp.sha.5114f85")
	if v.Major != 1 || v.Minor != 2 || v.Patch != 3 || !slices.Equal(v.Pre, []string{"beta", "11"}) || v.Build != "exp.sha.5114f85" ||
		!v.IsPreRelease() {
		t.Errorf("the parts: %+v", v)
	}
	if _, err := Parse("1.0.0-01"); err == nil || !strings.Contains(err.Error(), "leading zero") {
		t.Errorf("the refusal does not say why: %v", err)
	}
}

// R-VSX-003: versions are ordered by SemVer 2.0's precedence. The chains are semver.org's, item 11: the numbers, a pre-release before
// its release, and its example of pre-releases.
func TestR_VSX_003_VersionsOrderBySemVersPrecedence(t *testing.T) {
	for _, chain := range [][]string{
		{"1.0.0", "2.0.0", "2.1.0", "2.1.1"},
		{"1.0.0-alpha", "1.0.0"},
		{"1.0.0-alpha", "1.0.0-alpha.1", "1.0.0-alpha.beta", "1.0.0-beta", "1.0.0-beta.2", "1.0.0-beta.11", "1.0.0-rc.1", "1.0.0"},
		{"0.9.9", "1.0.0-0", "1.0.0-0.0", "1.0.0-1", "1.0.0-A", "1.0.0-a", "1.0.0"},
		{"1.9.0", "1.10.0", "1.11.0", "10.0.0", "2147483647.0.0"},
	} {
		for i := 1; i < len(chain); i++ {
			a, b := mustParse(t, chain[i-1]), mustParse(t, chain[i])
			if Compare(a, b) != -1 || Compare(b, a) != 1 {
				t.Errorf("Compare(%s, %s) = %d, want -1", a, b, Compare(a, b))
			}
			if bytes.Compare(Key(a.String()), Key(b.String())) != -1 {
				t.Errorf("Key(%s) does not sort before Key(%s)", a, b)
			}
		}
	}
	// Build metadata is ignored for precedence; the key still tells the two strings apart, the plain one first.
	a, b := mustParse(t, "1.0.0+build.1"), mustParse(t, "1.0.0+build.2")
	if Compare(a, b) != 0 || Compare(mustParse(t, "1.0.0"), a) != 0 {
		t.Errorf("build metadata takes part in the precedence")
	}
	if !bytes.Equal(Precedence(a), Precedence(b)) || bytes.Equal(Key(a.String()), Key(b.String())) {
		t.Error("the precedence differs, or the keys of two strings are equal")
	}
	// A string that is no version sorts before every version.
	if CompareStrings("not-a-version", "0.0.0") != -1 || CompareStrings("1.0.0", "1.0.0") != 0 {
		t.Error("CompareStrings")
	}
}

func mustParse(t *testing.T, s string) Version {
	t.Helper()
	v, err := Parse(s)
	if err != nil {
		t.Fatalf("Parse(%q): %v", s, err)
	}
	return v
}
