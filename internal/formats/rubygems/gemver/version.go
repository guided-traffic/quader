// Package gemver holds RubyGems' grammar of versions, requirements and platforms (formats/rubygems.md R-GEMS-003, Q-GEMS-7), as
// Gem::Version, Gem::Requirement and Gem::Platform of RubyGems 4.0.20 read, order and match them:
//
//	version      1.0.0, 2.0.0.rc1, 1.0-1 (read as 1.0.pre.1)   order: numbers numerically, letters below numbers, trailing zeros ignored
//	requirement  ~> 2.3, >= 1.0, != 1.0.3                       ~> 2.3 is >= 2.3, < 3; ~> 2.3.1 is >= 2.3.1, < 2.4; none is >= 0
//	platform     ruby, x86_64-linux, arm64-darwin, java         Gem::Platform's cpu, os and version, written as RubyGems writes them
//
// [Version.SortKey] is a byte string whose memcmp order is Gem::Version's, so that PostgreSQL orders a gem's versions by an index.
//
// It is a leaf: it imports errs, internal/formats/versionkey and the standard library only.
package gemver

import (
	"fmt"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/versionkey"
)

// MaxLength bounds a version string, Quader's bound: RubyGems has none.
const MaxLength = 128

// Version is a version as Gem::Version holds it: the string with every "-" read as ".pre.", and its segments.
type Version struct {
	s string
}

// Parse reads s as Gem::Version reads a version (VERSION_PATTERN): digits, then "."-separated parts of ASCII letters and digits, then
// an optional "-" and "."-separated parts of letters, digits and "-". A "-" is read as ".pre.", as RubyGems reads it, so 1.0-1 is the
// version 1.0.pre.1. Unlike RubyGems, Quader refuses surrounding white space and the empty string, which RubyGems reads as 0, and a
// version longer than [MaxLength]. The error is 422 rubygems_invalid_version.
func Parse(s string) (Version, error) {
	why := versionRule(s)
	norm := strings.ReplaceAll(s, "-", ".pre.")
	if why == "" {
		// 1.0--1 is RubyGems' 1.0.pre..pre.1, a string no version reads back.
		if r := versionRule(norm); r != "" {
			why = r + " once each - is read as .pre."
		}
	}
	if why != "" {
		return Version{}, errs.E(errs.Unprocessable, errs.CodeRubyGemsInvalidVersion, fmt.Sprintf("The gem version %q is refused: %s.", short(s), why))
	}
	return Version{s: norm}, nil
}

// MustParse is Parse for a version the caller knows to be valid; it panics on any other.
func MustParse(s string) Version {
	v, err := Parse(s)
	if err != nil {
		panic(err)
	}
	return v
}

func versionRule(s string) string {
	switch {
	case s == "":
		return "it is empty"
	case len(s) > MaxLength:
		return fmt.Sprintf("it is longer than %d characters", MaxLength)
	case !digit(s[0]):
		return "it does not start with a digit"
	}
	i := 0
	for i < len(s) && digit(s[i]) {
		i++
	}
	for i < len(s) && s[i] == '.' {
		j := i + 1
		for j < len(s) && alnum(s[j]) {
			j++
		}
		if j == i+1 {
			return "it holds an empty part"
		}
		i = j
	}
	if i == len(s) {
		return ""
	}
	if s[i] != '-' {
		return fmt.Sprintf("it holds %q, which is no letter, digit, . or -", s[i])
	}
	for part := range strings.SplitSeq(s[i+1:], ".") {
		if part == "" {
			return "it holds an empty part"
		}
		for k := 0; k < len(part); k++ {
			if !alnum(part[k]) && part[k] != '-' {
				return fmt.Sprintf("it holds %q, which is no letter, digit, . or -", part[k])
			}
		}
	}
	return ""
}

// String is the version as RubyGems writes it: every "-" as ".pre.".
func (v Version) String() string { return v.s }

// IsZero reports whether v is the zero Version, which no Parse returns.
func (v Version) IsZero() bool { return v.s == "" }

// MarshalText writes the version as [Version.String] does.
func (v Version) MarshalText() ([]byte, error) { return []byte(v.s), nil }

// UnmarshalText reads a version as [Parse] does.
func (v *Version) UnmarshalText(b []byte) error {
	p, err := Parse(string(b))
	if err != nil {
		return err
	}
	*v = p
	return nil
}

// Prerelease reports whether the version holds a letter (Gem::Version#prerelease?).
func (v Version) Prerelease() bool {
	for i := 0; i < len(v.s); i++ {
		if letter(v.s[i]) {
			return true
		}
	}
	return false
}

// segment is a part of a version: a run of digits or a run of letters.
type segment struct {
	s   string
	num bool
}

func (g segment) zero() bool { return g.num && strings.TrimLeft(g.s, "0") == "" }

// segments splits s into its runs of digits and letters (Gem::Version#partition_segments).
func segments(s string) []segment {
	var out []segment
	for i := 0; i < len(s); {
		j := i
		switch {
		case digit(s[i]):
			for j < len(s) && digit(s[j]) {
				j++
			}
			out = append(out, segment{s: s[i:j], num: true})
		case letter(s[i]):
			for j < len(s) && letter(s[j]) {
				j++
			}
			out = append(out, segment{s: s[i:j]})
		default:
			j++
		}
		i = j
	}
	return out
}

// canonical is Gem::Version#canonical_segments: the trailing zeros after a letter or a "." taken off, and for a pre-release the zeros
// before its first letter, so that 1.0 and 1.0.0 are equal and 1.0.a is 1.a.
func (v Version) canonical() []segment {
	s := v.s
	// sub(/(?<=[a-zA-Z.])[.0]+\z/, ""): the leftmost start of a run of "." and "0" up to the end whose previous character is a letter
	// or a ".".
	start := len(s)
	for start > 0 && (s[start-1] == '.' || s[start-1] == '0') {
		start--
	}
	if start < len(s) {
		switch {
		case start > 0 && letter(s[start-1]):
			s = s[:start]
		default:
			if dot := strings.IndexByte(s[start:], '.'); dot >= 0 && start+dot+1 < len(s) {
				s = s[:start+dot+1]
			}
		}
	}
	if v.Prerelease() {
		// sub!(/(?<=\.|\A)[0.]+(?=[a-zA-Z])/, ""): the leftmost run of "0" and "." at the start or after a ".", followed by a letter.
		for p := 0; p < len(s); p++ {
			if p > 0 && s[p-1] != '.' || s[p] != '0' && s[p] != '.' {
				continue
			}
			e := p
			for e < len(s) && (s[e] == '0' || s[e] == '.') {
				e++
			}
			if e < len(s) && letter(s[e]) {
				s = s[:p] + s[e:]
				break
			}
		}
	}
	return segments(s)
}

// Compare orders a and b as Gem::Version#<=> does: -1, 0 or 1. Segment by segment, numbers numerically, letters by their bytes, letters
// below numbers; a version that ends compares as if it went on with zeros, so 1.0 equals 1.0.0, 1.0.a is below 1.0 and 1.0.1 above it.
func Compare(a, b Version) int {
	if a.s == b.s {
		return 0
	}
	l, r := a.canonical(), b.canonical()
	for i := 0; i < len(l) || i < len(r); i++ {
		x, y := segment{s: "0", num: true}, segment{s: "0", num: true}
		if i < len(l) {
			x = l[i]
		}
		if i < len(r) {
			y = r[i]
		}
		if c := compareSegment(x, y); c != 0 {
			return c
		}
	}
	return 0
}

func compareSegment(x, y segment) int {
	switch {
	case x.num && y.num:
		return compareNumbers(x.s, y.s)
	case x.num:
		return 1
	case y.num:
		return -1
	}
	return strings.Compare(x.s, y.s)
}

// compareNumbers orders two runs of digits by their value, of any length.
func compareNumbers(x, y string) int {
	x, y = strings.TrimLeft(x, "0"), strings.TrimLeft(y, "0")
	if len(x) != len(y) {
		if len(x) < len(y) {
			return -1
		}
		return 1
	}
	return strings.Compare(x, y)
}

// Equal reports whether a and b are equal in order (Gem::Version#==): 1.0 and 1.0.0 are.
func Equal(a, b Version) bool { return Compare(a, b) == 0 }

// Release is the version without its pre-release (Gem::Version#release): the segments up to the last letter taken off, so 1.0.0.rc1
// is 1.0.0; a release is itself.
func (v Version) Release() Version {
	if !v.Prerelease() {
		return v
	}
	segs := numericPrefix(segments(v.s))
	return Version{s: join(segs)}
}

// Bump is the next version a "~>" allows below (Gem::Version#bump): the pre-release taken off, the last segment dropped unless it is the
// only one, and the new last one raised by one, so 2.3.1 bumps to 2.4, 2.3 to 3 and 2 to 3.
func (v Version) Bump() Version {
	segs := numericPrefix(segments(v.s))
	if len(segs) > 1 {
		segs = segs[:len(segs)-1]
	}
	last := len(segs) - 1
	segs[last] = segment{s: increment(segs[last].s), num: true}
	return Version{s: join(segs)}
}

// numericPrefix drops segments from the end until none is a run of letters (segments.pop while segments.any? String).
func numericPrefix(segs []segment) []segment {
	out := append([]segment(nil), segs...)
	for {
		letters := false
		for _, g := range out {
			letters = letters || !g.num
		}
		if !letters {
			return out
		}
		out = out[:len(out)-1]
	}
}

func join(segs []segment) string {
	parts := make([]string, len(segs))
	for i, g := range segs {
		parts[i] = strings.TrimLeft(g.s, "0")
		if parts[i] == "" {
			parts[i] = "0"
		}
	}
	return strings.Join(parts, ".")
}

// increment adds one to a run of decimal digits of any length.
func increment(d string) string {
	b := []byte(strings.TrimLeft(d, "0"))
	for i := len(b) - 1; i >= 0; i-- {
		if b[i] < '9' {
			b[i]++
			return string(b)
		}
		b[i] = '0'
	}
	return "1" + string(b)
}

// The signs of a segment in a sort key: a run of letters sorts below the end of a version, a number above it (Compare).
const (
	keyLetters byte = 0x01
	keyEnd     byte = 0x02
	keyNumber  byte = 0x03
)

// SortKey is the stored sort key of v (api-and-ui.md R-API-029): its bytewise order is Compare's, and the version as written ends it, so
// that 1.0 and 1.0.0, equal in order, are two keys. A run of zero segments is written with what follows it, since a zero equals the end
// of a version: more zeros before letters sort higher, more zeros before a number lower.
func (v Version) SortKey() []byte {
	var k []byte
	zeros := 0
	for _, g := range v.canonical() {
		switch {
		case g.zero():
			zeros++
			continue
		case g.num:
			k = append(k, keyNumber, 0xFF-byte(min(zeros, 0xFF))) //nolint:gosec // bounded by the min
			k = versionkey.Number(k, g.s)
		default:
			k = append(k, keyLetters, byte(min(zeros, 0xFF))) //nolint:gosec // bounded by the min
			k = versionkey.Text(k, g.s)
		}
		zeros = 0
	}
	k = append(k, keyEnd)
	return versionkey.Of(k, true, v.s)
}

// SortKeyOf is the stored sort key of a string: [Version.SortKey] of a version, the class of a string that is no version otherwise.
func SortKeyOf(s string) []byte {
	v, err := Parse(s)
	if err != nil {
		return versionkey.Of(nil, false, s)
	}
	return v.SortKey()
}

func digit(c byte) bool  { return c >= '0' && c <= '9' }
func letter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
func alnum(c byte) bool  { return digit(c) || letter(c) }

// short cuts a string the caller sent to a length an error detail can repeat.
func short(s string) string {
	if len(s) > 80 {
		return s[:80] + "…"
	}
	return s
}
