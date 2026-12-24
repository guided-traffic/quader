// Package pubver holds pub's versions and version constraints (formats/pub.md R-PUB-003, Q-PUB-6) as pub_semver 2.2.1 reads, orders
// and matches them, the package `dart pub` resolves with: a version is MAJOR.MINOR.PATCH with an optional pre-release and build
// metadata; build metadata takes part in the order and in equality, unlike Semantic Versioning 2.0; a constraint is `any`, `^<v>` or
// versions and comparisons joined by white space; an exclusive upper bound that is a release excludes its pre-releases. [Key] is a byte
// string whose memcmp order is the order, so that PostgreSQL orders a package's versions by an index.
//
// It is a leaf: it imports errs, internal/formats/versionkey and the standard library only.
package pubver

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/versionkey"
)

// MaxLength bounds a version string, Quader's bound (Q-PUB-37): pub_semver has none.
const MaxLength = 128

// Part is one dot-separated identifier of a pre-release or a build metadata: a number where it is digits alone (7, 01), else
// the text as written (rc, -1, 0x1f).
type Part struct {
	Num   int64
	Text  string
	IsNum bool
}

// Version is a parsed version. Pre and Build are empty when the version has none.
type Version struct {
	Major, Minor, Patch int64
	Pre, Build          []Part
	text                string
}

// Parse reads s as pub_semver's Version.parse does: ^(\d+)\.(\d+)\.(\d+)(-ident(\.ident)*)?(\+ident(\.ident)*)?$ with ident
// [0-9A-Za-z-]+, each number within 63 bits (Dart's int; leading zeros allowed), nothing before or after it. A string longer than
// [MaxLength] is refused too. The error is 400 pub_invalid_version.
func Parse(s string) (Version, error) {
	if len(s) > MaxLength {
		return Version{}, invalidVersion(s, fmt.Sprintf("it is longer than %d bytes", MaxLength))
	}
	n := match(s)
	if n < 0 {
		return Version{}, invalidVersion(s, "it is not MAJOR.MINOR.PATCH with an optional -pre-release and +build of letters, digits and -")
	}
	if n != len(s) {
		return Version{}, invalidVersion(s, fmt.Sprintf("%q follows the version", short(s[n:])))
	}
	v, err := build(s)
	if err != nil {
		return Version{}, invalidVersion(s, err.Error())
	}
	return v, nil
}

// match is pub_semver's startVersion: the length of the version at the start of s, -1 when s starts with none. Its groups are greedy
// and nothing that follows one can take back what it took, so the first match is the longest.
func match(s string) int {
	i := 0
	for part := range 3 {
		d := digitRun(s[i:])
		if d == 0 {
			return -1
		}
		i += d
		if part < 2 {
			if i == len(s) || s[i] != '.' {
				return -1
			}
			i++
		}
	}
	for _, sep := range [...]byte{'-', '+'} {
		if i < len(s) && s[i] == sep {
			if n := identifiers(s[i+1:]); n > 0 {
				i += 1 + n
			}
		}
	}
	return i
}

func digitRun(s string) int {
	n := 0
	for n < len(s) && s[n] >= '0' && s[n] <= '9' {
		n++
	}
	return n
}

func identChar(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c == '-'
}

// identifiers is the length of [0-9A-Za-z-]+(\.[0-9A-Za-z-]+)* at the start of s, 0 when there is none.
func identifiers(s string) int {
	end := 0
	for {
		n := 0
		for end+n < len(s) && identChar(s[end+n]) {
			n++
		}
		if n == 0 {
			if end == 0 {
				return 0
			}
			return end - 1 // the dot before an empty identifier is not part of the match
		}
		end += n
		if end == len(s) || s[end] != '.' {
			return end
		}
		end++
	}
}

// build splits a string match accepted whole into its numbers and parts, as Version.parse does after its match.
func build(s string) (Version, error) {
	v := Version{text: s}
	rest := s
	for i, dst := range [...]*int64{&v.Major, &v.Minor, &v.Patch} {
		d := digitRun(rest)
		n, err := strconv.ParseInt(rest[:d], 10, 64)
		if err != nil {
			return Version{}, fmt.Errorf("the %s number is larger than 63 bits", [...]string{"major", "minor", "patch"}[i])
		}
		*dst = n
		rest = strings.TrimPrefix(rest[d:], ".")
	}
	if pre, ok := strings.CutPrefix(rest, "-"); ok {
		pre, rest, _ = strings.Cut(pre, "+")
		v.Pre = splitParts(pre)
	} else {
		rest = strings.TrimPrefix(rest, "+")
	}
	if rest != "" {
		v.Build = splitParts(rest)
	}
	return v, nil
}

func splitParts(s string) []Part {
	fields := strings.Split(s, ".")
	parts := make([]Part, len(fields))
	for i, f := range fields {
		if n, ok := number(f); ok {
			parts[i] = Part{Num: n, IsNum: true}
			continue
		}
		parts[i] = Part{Text: f}
	}
	return parts
}

// number reads an identifier as pub_semver 2.2.1 does: decimal digits alone, within 63 bits, are a number. A signed or a hexadecimal
// identifier and a longer run of digits are texts.
func number(s string) (int64, bool) {
	if digitRun(s) != len(s) {
		return 0, false
	}
	n, err := strconv.ParseInt(s, 10, 64)
	return n, err == nil
}

// String is the version as written.
func (v Version) String() string { return v.text }

// Canonical is pub_semver's canonicalizedVersion: the numbers and the numeric parts without leading zeros, a text as written.
// Two versions are equal ([Equal]) exactly when their canonical strings are: 1.0.0-01 and 1.0.0-1 are one version (R-PUB-003). It is the
// form a local repository records a version in (Q-PUB-61).
func (v Version) Canonical() string {
	var b strings.Builder
	b.WriteString(strconv.FormatInt(v.Major, 10) + "." + strconv.FormatInt(v.Minor, 10) + "." + strconv.FormatInt(v.Patch, 10))
	for _, list := range [...]struct {
		sep   byte
		parts []Part
	}{{'-', v.Pre}, {'+', v.Build}} {
		for i, p := range list.parts {
			if i == 0 {
				b.WriteByte(list.sep)
			} else {
				b.WriteByte('.')
			}
			if p.IsNum {
				b.WriteString(strconv.FormatInt(p.Num, 10))
			} else {
				b.WriteString(p.Text)
			}
		}
	}
	return b.String()
}

// IsPreRelease reports a version with a pre-release.
func (v Version) IsPreRelease() bool { return len(v.Pre) > 0 }

// Compare is pub_semver's compareTo: the three numbers; a pre-release before its release; pre-release parts one by one, a missing part
// before a present one, numbers before texts, numbers by value, texts in code-unit order; then a version without build metadata before
// one with it, build parts compared alike.
func Compare(a, b Version) int {
	for _, c := range [...][2]int64{{a.Major, b.Major}, {a.Minor, b.Minor}, {a.Patch, b.Patch}} {
		if c[0] != c[1] {
			return cmp(c[0], c[1])
		}
	}
	switch {
	case !a.IsPreRelease() && b.IsPreRelease():
		return 1
	case a.IsPreRelease() && !b.IsPreRelease():
		return -1
	}
	if c := compareParts(a.Pre, b.Pre); c != 0 {
		return c
	}
	switch {
	case len(a.Build) == 0 && len(b.Build) > 0:
		return -1
	case len(a.Build) > 0 && len(b.Build) == 0:
		return 1
	}
	return compareParts(a.Build, b.Build)
}

// Equal is pub_semver's equality: the numbers and every part equal, build metadata included.
func Equal(a, b Version) bool { return Compare(a, b) == 0 }

func compareParts(a, b []Part) int {
	for i := range max(len(a), len(b)) {
		switch {
		case i >= len(a):
			return -1
		case i >= len(b):
			return 1
		}
		x, y := a[i], b[i]
		switch {
		case x.IsNum && y.IsNum:
			if x.Num != y.Num {
				return cmp(x.Num, y.Num)
			}
		case x.IsNum:
			return -1
		case y.IsNum:
			return 1
		default:
			if c := strings.Compare(x.Text, y.Text); c != 0 {
				return c
			}
		}
	}
	return 0
}

func cmp(a, b int64) int {
	if a < b {
		return -1
	}
	return 1
}

// Primary is pub_semver's Version.primary: the highest release, else the highest version. ok is false for no versions. A listing's
// latest is Primary over the versions not retracted (R-PUB-003).
func Primary(versions []Version) (p Version, ok bool) {
	if len(versions) == 0 {
		return Version{}, false
	}
	p = versions[0]
	for _, v := range versions[1:] {
		if !v.IsPreRelease() && p.IsPreRelease() || v.IsPreRelease() == p.IsPreRelease() && Compare(v, p) > 0 {
			p = v
		}
	}
	return p, true
}

// The tags of the order's encoding. A pre-release sorts before the release of its numbers (preMark < releaseMark); a version without
// build metadata before one with it (noBuild < hasBuild); inside a list a number before a text (numTag < textTag) and the end of the
// list before any part (endTag), so a list sorts before a longer one it is the prefix of.
const (
	endTag      = 0x00
	preMark     = 0x01
	releaseMark = 0x02
	noBuild     = 0x01
	hasBuild    = 0x02
	numTag      = 0x02
	textTag     = 0x03
)

// Order is the self-delimiting byte string whose memcmp order is [Compare]'s; equal versions have equal strings.
func Order(v Version) []byte {
	k := make([]byte, 0, 32+len(v.text))
	for _, n := range [...]int64{v.Major, v.Minor, v.Patch} {
		k = signed(k, n)
	}
	if len(v.Pre) == 0 {
		k = append(k, releaseMark)
	} else {
		k = parts(append(k, preMark), v.Pre)
	}
	if len(v.Build) == 0 {
		return append(k, noBuild)
	}
	return parts(append(k, hasBuild), v.Build)
}

func parts(k []byte, ps []Part) []byte {
	for _, p := range ps {
		if p.IsNum {
			k = signed(append(k, numTag), p.Num)
			continue
		}
		k = versionkey.Text(append(k, textTag), p.Text)
	}
	return append(k, endTag)
}

// signed appends n as eight bytes whose memcmp order is the numbers' signed order.
func signed(k []byte, n int64) []byte {
	return binary.BigEndian.AppendUint64(k, uint64(n)^1<<63) //nolint:gosec // the sign bit flipped: the bits, not the value
}

// Key is the stored sort key of a version string (api-and-ui.md Q-API-429): the order for a version, the string alone for one that is
// not. Two strings of one version (1.0.0-01 and 1.0.0-1), which one package never holds, are told apart by their bytes.
func Key(s string) []byte {
	v, err := Parse(s)
	if err != nil {
		return versionkey.Of(nil, false, s)
	}
	return versionkey.Of(Order(v), true, s)
}

// CompareStrings orders two version strings by [Key]: in pub's order, a string that is no version before every version.
func CompareStrings(a, b string) int { return bytes.Compare(Key(a), Key(b)) }

func invalidVersion(s, why string) *errs.Error {
	return errs.E(errs.Invalid, errs.CodePubInvalidVersion, fmt.Sprintf("The version %q is not one pub reads: %s.", short(s), why))
}

// short cuts a string the caller sent to a length an error detail can repeat.
func short(s string) string {
	if len(s) > 64 {
		return s[:64] + "…"
	}
	return s
}
