// Package version holds the versions of the VS Code extension format (formats/vsx.md R-VSX-003, Q-VSX-38): Semantic Versioning 2.0.0,
// parsed as Open VSX's server parses a version and ordered by SemVer 2.0's precedence, which Open VSX does not apply in full (its
// SemanticVersion.compareTo ranks every pre-release of a MAJOR.MINOR.PATCH alike). Build metadata takes no part in the precedence.
// [Key] is a byte string whose memcmp order is the precedence, so that PostgreSQL orders an extension's versions by an index.
//
// The grammar is Open VSX's SemanticVersion.VERSION_PARSE_PATTERN, the regular expression of semver.org, and its numbers are read by
// Java's Integer.parseInt, so none is above 2147483647 (eclipse/openvsx at tag v1.5.0, commit a2dd0d02439d,
// server/src/main/java/org/eclipse/openvsx/entities/SemanticVersion.java). A pre-release in this sense (1.2.0-beta.1) is not Open VSX's
// pre-release flag, a fact of its own that the publisher sets (R-VSX-003).
//
// It is a leaf: it imports errs, internal/formats/versionkey and the standard library only.
package version

import (
	"bytes"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/versionkey"
)

// MaxLength bounds a version string, Quader's bound (Q-VSX-38): Open VSX has none.
const MaxLength = 128

// MaxNumber is the largest major, minor and patch number, Java's Integer.MAX_VALUE, which Open VSX's Integer.parseInt reads.
const MaxNumber = math.MaxInt32

// Version is a parsed version. Pre holds the pre-release's identifiers, Build the build metadata as written; both are empty when the
// version has none.
type Version struct {
	Major, Minor, Patch uint32
	Pre                 []string
	Build               string
	text                string
}

// Parse reads s as Open VSX reads a version: MAJOR.MINOR.PATCH, numbers without a leading zero and at most [MaxNumber], an optional
// pre-release of dot-separated non-empty identifiers of [0-9A-Za-z-] (a numeric one without a leading zero), an optional build
// metadata of such identifiers (leading zeros allowed), nothing before or after it and no leading "v". A string longer than
// [MaxLength] is refused too. The error is 400 vsx_invalid_version naming what is wrong.
func Parse(s string) (Version, error) {
	if len(s) > MaxLength {
		return Version{}, invalid(s, fmt.Sprintf("it is longer than %d bytes", MaxLength))
	}
	v, err := parse(s)
	if err != nil {
		return Version{}, invalid(s, err.Error())
	}
	v.text = s
	return v, nil
}

func parse(s string) (Version, error) {
	if s == "" {
		return Version{}, fmt.Errorf("it is empty")
	}
	core, build, hasBuild := strings.Cut(s, "+")
	core, pre, hasPre := strings.Cut(core, "-")
	var v Version
	nums := strings.Split(core, ".")
	if len(nums) != 3 {
		return Version{}, fmt.Errorf("it is not MAJOR.MINOR.PATCH")
	}
	for i, dst := range [...]*uint32{&v.Major, &v.Minor, &v.Patch} {
		n, err := number(nums[i], [...]string{"major", "minor", "patch"}[i])
		if err != nil {
			return Version{}, err
		}
		*dst = n
	}
	if hasPre {
		ids, err := identifiers(pre, "pre-release")
		if err != nil {
			return Version{}, err
		}
		for _, id := range ids {
			if len(id) > 1 && id[0] == '0' && digits(id) {
				return Version{}, fmt.Errorf("the pre-release has a numeric identifier with a leading zero")
			}
		}
		v.Pre = ids
	}
	if hasBuild {
		if _, err := identifiers(build, "build metadata"); err != nil {
			return Version{}, err
		}
		v.Build = build
	}
	return v, nil
}

// number reads one of the three numbers: digits, no leading zero, at most MaxNumber.
func number(s, part string) (uint32, error) {
	switch {
	case s == "":
		return 0, fmt.Errorf("the %s number is missing", part)
	case !digits(s):
		return 0, fmt.Errorf("the %s number %q is not decimal digits", part, short(s))
	case len(s) > 1 && s[0] == '0':
		return 0, fmt.Errorf("the %s number has a leading zero", part)
	}
	n, err := strconv.ParseUint(s, 10, 31)
	if err != nil {
		return 0, fmt.Errorf("the %s number is larger than %d", part, MaxNumber)
	}
	return uint32(n), nil
}

// identifiers splits a pre-release or a build metadata at its dots and checks each identifier: non-empty, of [0-9A-Za-z-]. A "+" in a
// pre-release has been cut off before, so a second "+" lands in the build metadata and is refused there.
func identifiers(s, what string) ([]string, error) {
	ids := strings.Split(s, ".")
	for _, id := range ids {
		if id == "" {
			return nil, fmt.Errorf("the %s has an empty identifier", what)
		}
		for i := 0; i < len(id); i++ {
			if !identChar(id[i]) {
				return nil, fmt.Errorf("the %s holds a character other than ASCII letters, digits and -", what)
			}
		}
	}
	return ids, nil
}

func identChar(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c == '-'
}

func digits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}

// String is the version as written.
func (v Version) String() string { return v.text }

// IsPreRelease reports a version with a pre-release in SemVer's sense.
func (v Version) IsPreRelease() bool { return len(v.Pre) > 0 }

// Compare orders two versions by SemVer 2.0's precedence (semver.org, item 11): the three numbers; a release after each of its
// pre-releases; pre-releases by their identifiers one by one, numeric ones by value and before alphanumeric ones, those in ASCII
// order, a shorter list before a longer one it begins. Build metadata is ignored: 1.0.0+a and 1.0.0+b compare equal.
func Compare(a, b Version) int {
	for _, c := range [...][2]uint32{{a.Major, b.Major}, {a.Minor, b.Minor}, {a.Patch, b.Patch}} {
		if c[0] != c[1] {
			if c[0] < c[1] {
				return -1
			}
			return 1
		}
	}
	switch {
	case !a.IsPreRelease() && !b.IsPreRelease():
		return 0
	case !a.IsPreRelease():
		return 1
	case !b.IsPreRelease():
		return -1
	}
	for i := range min(len(a.Pre), len(b.Pre)) {
		if c := compareIdentifier(a.Pre[i], b.Pre[i]); c != 0 {
			return c
		}
	}
	switch {
	case len(a.Pre) < len(b.Pre):
		return -1
	case len(a.Pre) > len(b.Pre):
		return 1
	}
	return 0
}

func compareIdentifier(a, b string) int {
	an, bn := digits(a), digits(b)
	switch {
	case an && bn:
		if len(a) != len(b) {
			if len(a) < len(b) {
				return -1
			}
			return 1
		}
		return strings.Compare(a, b)
	case an:
		return -1
	case bn:
		return 1
	}
	return strings.Compare(a, b)
}

// The tags of the precedence encoding. A pre-release sorts before the release of its numbers (preMark < releaseMark); inside a
// pre-release a numeric identifier sorts before an alphanumeric one (numTag < alphaTag) and the end of the list before any identifier
// (endTag), so a shorter list precedes a longer one it begins.
const (
	endTag      = 0x00
	preMark     = 0x01
	releaseMark = 0x02
	numTag      = 0x02
	alphaTag    = 0x03
)

// Precedence is the self-delimiting byte string whose memcmp order is [Compare]'s.
func Precedence(v Version) []byte {
	k := make([]byte, 0, 24)
	for _, n := range [...]uint32{v.Major, v.Minor, v.Patch} {
		k = versionkey.Number(k, strconv.FormatUint(uint64(n), 10))
	}
	if !v.IsPreRelease() {
		return append(k, releaseMark)
	}
	k = append(k, preMark)
	for _, id := range v.Pre {
		if digits(id) {
			k = versionkey.Number(append(k, numTag), id)
			continue
		}
		k = versionkey.Text(append(k, alphaTag), id)
	}
	return append(k, endTag)
}

// Key is the stored sort key of a version string (api-and-ui.md Q-API-429): the precedence for a version, the string alone for one
// that is not. Two versions equal but for build metadata are told apart by their bytes.
func Key(s string) []byte {
	v, err := Parse(s)
	if err != nil {
		return versionkey.Of(nil, false, s)
	}
	return versionkey.Of(Precedence(v), true, s)
}

// CompareStrings orders two version strings by [Key]: by precedence, a string that is no version before every version.
func CompareStrings(a, b string) int { return bytes.Compare(Key(a), Key(b)) }

func invalid(s, why string) *errs.Error {
	return errs.E(errs.Invalid, errs.CodeVSXInvalidVersion,
		fmt.Sprintf("The version %q is no Semantic Versioning 2.0 version Open VSX holds: %s.", short(s), why))
}

// short cuts a string the caller sent to a length an error detail can repeat.
func short(s string) string {
	if len(s) > 64 {
		return s[:64] + "…"
	}
	return s
}
