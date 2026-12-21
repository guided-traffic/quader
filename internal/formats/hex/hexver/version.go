package hexver

import (
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"
)

// maxDigits is Elixir's @max_numeric_component_digits: a number of a version, and a numeric pre-release identifier, has at most 14
// digits.
const maxDigits = 14

// MaxPreReleaseBytes is hex.pm's @max_prerelease_length: the pre-release of a release's version, its identifiers joined by ".", is
// at most 64 bytes (lib/hexpm/ecto/version.ex at 288b29d6f772).
const MaxPreReleaseBytes = 64

// Ident is one identifier of a pre-release: a number when it is digits alone, else its text.
type Ident struct {
	Num   uint64
	Text  string
	IsNum bool
}

func (i Ident) String() string {
	if i.IsNum {
		return strconv.FormatUint(i.Num, 10)
	}
	return i.Text
}

// Version is a version as Elixir's Version struct holds it. Build is the build metadata after "+", empty without one.
type Version struct {
	Major, Minor, Patch uint64
	Pre                 []Ident
	Build               string
}

// Parse reads s as Elixir's Version.parse/1 does: MAJOR.MINOR.PATCH of at most 14 digits each without a leading zero, an optional
// pre-release after "-" of dot-separated identifiers of [0-9A-Za-z-] (one of digits alone is a number: at most 14 digits, no leading
// zero), and optional build metadata after "+" of such identifiers.
func Parse(s string) (Version, error) {
	v, hasPatch, err := parseVersion(s, false)
	if err != nil || !hasPatch {
		return Version{}, fmt.Errorf("%w: %q", ErrVersion, short(s))
	}
	return v, nil
}

// CheckRelease is the rule of a release's version (Q-HEX-50), hex.pm's Hexpm.Version.validate/1: a version of [Parse] without
// build metadata, whose pre-release is at most 64 bytes.
func CheckRelease(s string) (Version, error) {
	v, err := Parse(s)
	if err != nil {
		return Version{}, err
	}
	if v.Build != "" {
		return Version{}, fmt.Errorf("%w: %q has build metadata, which a release's version does not carry", ErrVersion, short(s))
	}
	if n := len(v.preString()); n > MaxPreReleaseBytes {
		return Version{}, fmt.Errorf("%w: the pre-release of %q is %d bytes, at most %d", ErrVersion, short(s), n, MaxPreReleaseBytes)
	}
	return v, nil
}

// parseVersion is Version.Parser.parse_version/2. With approximate the patch may be left out, as the operand of "~>" may; hasPatch
// is false then.
func parseVersion(s string, approximate bool) (v Version, hasPatch bool, err error) {
	bad := fmt.Errorf("%w: %q", ErrVersion, short(s))
	withPre, build, hasBuild := strings.Cut(s, "+")
	core, pre, hasPre := strings.Cut(withPre, "-")
	parts := strings.Split(core, ".")
	if len(parts) > 3 {
		return Version{}, false, bad
	}
	var ok bool
	if v.Major, ok = requireDigits(parts[0]); !ok {
		return Version{}, false, bad
	}
	if len(parts) < 2 {
		return Version{}, false, bad
	}
	if v.Minor, ok = requireDigits(parts[1]); !ok {
		return Version{}, false, bad
	}
	switch {
	case len(parts) == 3:
		if v.Patch, ok = requireDigits(parts[2]); !ok {
			return Version{}, false, bad
		}
		hasPatch = true
	case !approximate:
		return Version{}, false, bad
	}
	if hasPre {
		ids, ok := dotSeparated(pre)
		if !ok {
			return Version{}, false, bad
		}
		if v.Pre, ok = preIdents(ids); !ok {
			return Version{}, false, bad
		}
	}
	if hasBuild {
		if _, ok := dotSeparated(build); !ok {
			return Version{}, false, bad
		}
		v.Build = build
	}
	return v, hasPatch, nil
}

// requireDigits is require_digits/1: digits, at most 14 of them, no leading zero.
func requireDigits(s string) (uint64, bool) {
	if leadingZero(s) || len(s) > maxDigits {
		return 0, false
	}
	return parseDigits(s)
}

// leadingZero is leading_zero?/1: a "0" followed by at least one more byte.
func leadingZero(s string) bool { return len(s) >= 2 && s[0] == '0' }

// parseDigits is parse_digits/2: one digit or more and nothing else. The callers bound the length.
func parseDigits(s string) (uint64, bool) {
	if s == "" || !allDigits(s) {
		return 0, false
	}
	n, err := strconv.ParseUint(s, 10, 64)
	return n, err == nil
}

func allDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// dotSeparated is optional_dot_separated/1 for a part that is present: identifiers split at ".", each non-empty and of
// [0-9A-Za-z-].
func dotSeparated(s string) ([]string, bool) {
	ids := strings.Split(s, ".")
	for _, id := range ids {
		if id == "" {
			return nil, false
		}
		for i := 0; i < len(id); i++ {
			if c := id[i]; (c < '0' || c > '9') && (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && c != '-' {
				return nil, false
			}
		}
	}
	return ids, true
}

// preIdents is convert_parts_to_integer/2: an identifier of digits alone is a number, refused with a leading zero or past 14
// digits; a longer identifier that is not digits alone stays text.
func preIdents(ids []string) ([]Ident, bool) {
	out := make([]Ident, 0, len(ids))
	for _, id := range ids {
		if len(id) > maxDigits {
			if allDigits(id) {
				return nil, false
			}
			out = append(out, Ident{Text: id})
			continue
		}
		if n, ok := parseDigits(id); ok {
			if leadingZero(id) {
				return nil, false
			}
			out = append(out, Ident{Num: n, IsNum: true})
			continue
		}
		out = append(out, Ident{Text: id})
	}
	return out, true
}

// String is Version.to_string/1. For a version Parse returned it is the string it read.
func (v Version) String() string {
	var b strings.Builder
	b.WriteString(strconv.FormatUint(v.Major, 10))
	b.WriteByte('.')
	b.WriteString(strconv.FormatUint(v.Minor, 10))
	b.WriteByte('.')
	b.WriteString(strconv.FormatUint(v.Patch, 10))
	if len(v.Pre) > 0 {
		b.WriteByte('-')
		b.WriteString(v.preString())
	}
	if v.Build != "" {
		b.WriteByte('+')
		b.WriteString(v.Build)
	}
	return b.String()
}

func (v Version) preString() string {
	parts := make([]string, len(v.Pre))
	for i, id := range v.Pre {
		parts[i] = id.String()
	}
	return strings.Join(parts, ".")
}

// IsPreRelease reports a version with a pre-release.
func (v Version) IsPreRelease() bool { return len(v.Pre) > 0 }

// Compare is Version.compare/2: -1, 0 or 1. The three numbers decide first; then a release is after each of its pre-releases; then
// the pre-releases compare as Erlang orders the lists of their identifiers: one by one, a number before text, numbers by value,
// text by its bytes, a list before a longer one it begins. Build metadata is ignored: 1.0.0+a and 1.0.0+b compare equal.
func Compare(a, b Version) int {
	for _, c := range [...][2]uint64{{a.Major, b.Major}, {a.Minor, b.Minor}, {a.Patch, b.Patch}} {
		if c[0] != c[1] {
			return sign(c[0] < c[1])
		}
	}
	switch {
	case len(a.Pre) == 0 && len(b.Pre) == 0:
		return 0
	case len(a.Pre) == 0:
		return 1
	case len(b.Pre) == 0:
		return -1
	}
	for i := range min(len(a.Pre), len(b.Pre)) {
		if c := compareIdent(a.Pre[i], b.Pre[i]); c != 0 {
			return c
		}
	}
	if len(a.Pre) != len(b.Pre) {
		return sign(len(a.Pre) < len(b.Pre))
	}
	return 0
}

func compareIdent(a, b Ident) int {
	switch {
	case a.IsNum && b.IsNum:
		if a.Num == b.Num {
			return 0
		}
		return sign(a.Num < b.Num)
	case a.IsNum:
		return -1
	case b.IsNum:
		return 1
	}
	return strings.Compare(a.Text, b.Text)
}

func sign(less bool) int {
	if less {
		return -1
	}
	return 1
}

// The tags of Precedence, hex.pm's sort_key/1.
const (
	tagPre     = 0x00 // a pre-release, before the release of its numbers
	tagRelease = 0x01
	tagNumber  = 0x01 // a numeric identifier, before a text one
	tagText    = 0x02
	tagEnd     = 0x00 // the end of an identifier and of the list
)

// Precedence is hex.pm's Hexpm.Version.sort_key/1 (lib/hexpm/ecto/version.ex at 288b29d6f772): a byte string whose bytewise order is
// Compare's. Each number is eight big-endian bytes; a release ends with 0x01, a pre-release is 0x00, each identifier as its tag, its
// number or text and 0x00, and a closing 0x00. No key is a proper prefix of another, and build metadata is not in it.
func Precedence(v Version) []byte {
	k := make([]byte, 0, 32)
	for _, n := range [...]uint64{v.Major, v.Minor, v.Patch} {
		k = binary.BigEndian.AppendUint64(k, n)
	}
	if len(v.Pre) == 0 {
		return append(k, tagRelease)
	}
	k = append(k, tagPre)
	for _, id := range v.Pre {
		if id.IsNum {
			k = binary.BigEndian.AppendUint64(append(k, tagNumber), id.Num)
		} else {
			k = append(append(k, tagText), id.Text...)
		}
		k = append(k, tagEnd)
	}
	return append(k, tagEnd)
}
