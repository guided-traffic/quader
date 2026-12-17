// Package semver holds the version rules of the Cargo format (formats/cargo.md R-CARGO-005, Q-CARGO-7, Q-CARGO-30): a crate's
// version is a Semantic Versioning 2.0.0 version, parsed and ordered as Cargo's semver crate 1.0.27 parses and orders it, and a
// dependency's version requirement is Cargo's grammar with the crate's matching: caret by default, the left-most non-zero part as the
// caret's bound, and a pre-release only for a comparator of its own MAJOR.MINOR.PATCH that names a pre-release. Build metadata takes
// no part in an order or a match. [Key] is a byte string whose memcmp order is the precedence, so that PostgreSQL orders a crate's
// versions by an index.
//
// It is a leaf: it imports errs, internal/formats/versionkey and the standard library only.
package semver

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/versionkey"
)

// MaxLength bounds a version string (R-CARGO-005).
const MaxLength = 128

// Version is a parsed version. Pre and Build are the dot-separated identifiers as written, empty when the version has none.
type Version struct {
	Major, Minor, Patch uint64
	Pre                 string
	Build               string
}

// Parse reads s as a Semantic Versioning 2.0.0 version as the semver crate reads one: MAJOR.MINOR.PATCH, numbers without a leading
// zero within 64 bits, an optional pre-release of non-empty identifiers of [0-9A-Za-z-] (a numeric one without a leading zero), an
// optional build metadata of such identifiers (leading zeros allowed), nothing else and no leading "v". A string longer than
// [MaxLength] is refused too. The error is 400 cargo_invalid_version.
func Parse(s string) (Version, error) {
	if len(s) > MaxLength {
		return Version{}, invalidVersion(s, fmt.Sprintf("it is longer than %d bytes", MaxLength))
	}
	v, rest, err := parseVersion(s)
	if err != nil {
		return Version{}, invalidVersion(s, err.Error())
	}
	if rest != "" {
		return Version{}, invalidVersion(s, fmt.Sprintf("%q follows the version", short(rest)))
	}
	return v, nil
}

func parseVersion(s string) (Version, string, error) {
	if s == "" {
		return Version{}, "", fmt.Errorf("it is empty")
	}
	var v Version
	var err error
	if v.Major, s, err = numeric(s, "major"); err != nil {
		return Version{}, "", err
	}
	if s, err = dot(s, "major"); err != nil {
		return Version{}, "", err
	}
	if v.Minor, s, err = numeric(s, "minor"); err != nil {
		return Version{}, "", err
	}
	if s, err = dot(s, "minor"); err != nil {
		return Version{}, "", err
	}
	if v.Patch, s, err = numeric(s, "patch"); err != nil {
		return Version{}, "", err
	}
	if rest, ok := strings.CutPrefix(s, "-"); ok {
		if v.Pre, s, err = identifier(rest, true); err != nil {
			return Version{}, "", err
		}
	}
	if rest, ok := strings.CutPrefix(s, "+"); ok {
		if v.Build, s, err = identifier(rest, false); err != nil {
			return Version{}, "", err
		}
	}
	return v, s, nil
}

// numeric reads a number of the version or a comparator: digits without a leading zero, within 64 bits.
func numeric(s, part string) (uint64, string, error) {
	n := 0
	for n < len(s) && s[n] >= '0' && s[n] <= '9' {
		n++
	}
	switch {
	case n == 0 && s == "":
		return 0, "", fmt.Errorf("the %s number is missing", part)
	case n == 0:
		return 0, "", fmt.Errorf("the %s number starts with %q", part, s[:1])
	case n > 1 && s[0] == '0':
		return 0, "", fmt.Errorf("the %s number has a leading zero", part)
	}
	v, err := strconv.ParseUint(s[:n], 10, 64)
	if err != nil {
		return 0, "", fmt.Errorf("the %s number is larger than 64 bits", part)
	}
	return v, s[n:], nil
}

func dot(s, after string) (string, error) {
	if rest, ok := strings.CutPrefix(s, "."); ok {
		return rest, nil
	}
	if s == "" {
		return "", fmt.Errorf("the version ends after its %s number", after)
	}
	return "", fmt.Errorf("%q follows the %s number", s[:1], after)
}

// identifier reads the dot-separated identifiers of a pre-release (pre) or a build metadata: each non-empty, of [0-9A-Za-z-], and
// in a pre-release a numeric one without a leading zero. It ends at the first other byte.
func identifier(s string, pre bool) (string, string, error) {
	what := "build metadata"
	if pre {
		what = "pre-release"
	}
	end, seg, digitsOnly := 0, 0, true
	for {
		var c byte
		if end+seg < len(s) {
			c = s[end+seg]
		}
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c == '-':
			seg++
			digitsOnly = false
			continue
		case c >= '0' && c <= '9':
			seg++
			continue
		}
		if seg == 0 {
			return "", "", fmt.Errorf("the %s has an empty identifier", what)
		}
		if pre && seg > 1 && digitsOnly && s[end] == '0' {
			return "", "", fmt.Errorf("the %s has a numeric identifier with a leading zero", what)
		}
		end += seg
		if c != '.' {
			return s[:end], s[end:], nil
		}
		end, seg, digitsOnly = end+1, 0, true
	}
}

// String is the version as written.
func (v Version) String() string {
	s := v.Canon()
	if v.Build != "" {
		s += "+" + v.Build
	}
	return s
}

// Canon is the version without its build metadata: the identity of a version in a crate, since 1.0.7 and 1.0.7+extra are one
// version (R-CARGO-005).
func (v Version) Canon() string {
	s := strconv.FormatUint(v.Major, 10) + "." + strconv.FormatUint(v.Minor, 10) + "." + strconv.FormatUint(v.Patch, 10)
	if v.Pre != "" {
		s += "-" + v.Pre
	}
	return s
}

// Canon is the canonical version of s (R-CARGO-005): s without its build metadata, s itself when it is no version.
func Canon(s string) string {
	v, err := Parse(s)
	if err != nil {
		return s
	}
	return v.Canon()
}

// Compare orders two versions by precedence: the three numbers, then a release after each of its pre-releases, the pre-releases by
// their identifiers. Build metadata is ignored, so 1.0.0+a and 1.0.0+b compare equal.
func Compare(a, b Version) int {
	for _, c := range [...][2]uint64{{a.Major, b.Major}, {a.Minor, b.Minor}, {a.Patch, b.Patch}} {
		if c[0] != c[1] {
			if c[0] < c[1] {
				return -1
			}
			return 1
		}
	}
	return comparePre(a.Pre, b.Pre)
}

// comparePre is the semver crate's order of pre-releases: none after any; identifiers one by one, numeric ones by value and before
// alphanumeric ones, those in ASCII order; a list that is a prefix of another before it.
func comparePre(a, b string) int {
	switch {
	case a == b:
		return 0
	case a == "":
		return 1
	case b == "":
		return -1
	}
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := range min(len(as), len(bs)) {
		if c := compareIdentifier(as[i], bs[i]); c != 0 {
			return c
		}
	}
	switch {
	case len(as) < len(bs):
		return -1
	case len(as) > len(bs):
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

func digits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}

// The tags of the precedence encoding. A pre-release sorts before the release of its numbers (preMark < releaseMark); inside a
// pre-release a numeric identifier sorts before an alphanumeric one (numTag < alphaTag) and the end of the list before any identifier
// (endTag), so a shorter list precedes a longer one it is the prefix of.
const (
	endTag      = 0x00
	preMark     = 0x01
	releaseMark = 0x02
	numTag      = 0x02
	alphaTag    = 0x03
)

// Precedence is the self-delimiting byte string whose memcmp order is [Compare]'s.
func Precedence(v Version) []byte {
	k := make([]byte, 0, 32+len(v.Pre))
	for _, n := range [...]uint64{v.Major, v.Minor, v.Patch} {
		k = versionkey.Number(k, strconv.FormatUint(n, 10))
	}
	if v.Pre == "" {
		return append(k, releaseMark)
	}
	k = append(k, preMark)
	for _, id := range strings.Split(v.Pre, ".") {
		if digits(id) {
			k = versionkey.Number(append(k, numTag), id)
			continue
		}
		k = versionkey.Text(append(k, alphaTag), id)
	}
	return append(k, endTag)
}

// Key is the stored sort key of a version string (api-and-ui.md Q-API-429): the precedence for a version, the string alone for one
// that is not. Two versions equal but for build metadata, which one crate never holds, are told apart by their bytes.
func Key(s string) []byte {
	v, err := Parse(s)
	if err != nil {
		return versionkey.Of(nil, false, s)
	}
	return versionkey.Of(Precedence(v), true, s)
}

// CompareStrings orders two version strings by [Key]: by precedence, a string that is no version before every version.
func CompareStrings(a, b string) int { return bytes.Compare(Key(a), Key(b)) }

func invalidVersion(s, why string) *errs.Error {
	return errs.E(errs.Invalid, errs.CodeCargoInvalidVersion,
		fmt.Sprintf("The version %q is no Semantic Versioning 2.0 version: %s.", short(s), why))
}

// short cuts a string the caller sent to a length an error detail can repeat.
func short(s string) string {
	if len(s) > 64 {
		return s[:64] + "…"
	}
	return s
}

// ValidRustVersion checks a rust-version, the oldest Rust that builds a crate: a partial version MAJOR[.MINOR[.PATCH]] without an
// operator, a pre-release or build metadata, as Cargo's RustVersion reads it ("1.70", "1.70.0"). The error is 400
// cargo_invalid_version.
func ValidRustVersion(s string) error {
	if len(s) > MaxLength {
		return invalidVersion(s, fmt.Sprintf("it is longer than %d bytes", MaxLength))
	}
	rest := s
	for i, part := range [...]string{"major", "minor", "patch"} {
		var err error
		if _, rest, err = numeric(rest, part); err != nil {
			return invalidVersion(s, err.Error())
		}
		if rest == "" {
			return nil
		}
		if i == 2 || rest[0] != '.' {
			break
		}
		rest = rest[1:]
	}
	return invalidVersion(s, fmt.Sprintf("%q follows the rust-version's numbers", short(rest)))
}
