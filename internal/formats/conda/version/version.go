// Package version reads a conda version and orders it as conda's VersionOrder does (formats/conda.md R-CONDA-003): the class of
// conda/models/version.py, read in conda 26.9.4 and 26.11.0, whose code of the order is the same in both. A version is held to the
// characters CEP-26 allows (digits, lowercase letters, ".", "_", "+" and "!", at most 64), a stricter set than VersionOrder reads
// (Q-CONDA-24). It also reads the version part of a match spec as conda's VersionSpec does (spec.go, R-CONDA-023).
//
// The package is a leaf: it imports internal/formats/versionkey and the standard library only, so that the format, its data port and
// the grading of a runtime order a version one way.
package version

import (
	"errors"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/versionkey"
)

// MaxLen is the longest version CEP-26 allows.
const MaxLen = 64

// Version is a version conda's VersionOrder reads. The zero value is no version.
type Version struct {
	raw string
	// version is the epoch followed by the components of the main part; local the components of the part after "+".
	version, local [][]atom
}

// kind is the type of an atom in conda's comparison: a string sorts before every number, "post" after every integer.
type kind uint8

const (
	kString kind = iota
	kInt
	kPost
)

// atom is one run of digits or of other characters of a component.
type atom struct {
	k kind
	// s is a string's text ("DEV" for "dev", which sorts before every lowercase text) or an integer's digits without leading zeros
	// ("" is zero).
	s string
}

// zero is the fill value conda compares a missing atom with.
var zero = atom{k: kInt}

// Parse reads s as a version. It refuses what CEP-26 refuses and what VersionOrder refuses: an empty string, more than one "!" or
// "+", an epoch that is not a number, an empty main or local part, and an empty component (two separators in a row, a leading one).
func Parse(s string) (Version, error) {
	if s == "" || len(s) > MaxLen {
		return Version{}, errors.New("a version has 1 to 64 characters")
	}
	for i := 0; i < len(s); i++ {
		if !allowed(s[i]) {
			return Version{}, errors.New("a version has only digits, lowercase letters, dots, underscores, plus signs and exclamation marks")
		}
	}
	epoch, rest := "0", s
	if before, after, ok := strings.Cut(s, "!"); ok {
		if strings.Contains(after, "!") {
			return Version{}, errors.New("a version has at most one epoch separator")
		}
		if before == "" || strings.Trim(before, "0123456789") != "" {
			return Version{}, errors.New("the epoch of a version is a number")
		}
		epoch, rest = before, after
	}
	main, local, hasLocal := strings.Cut(rest, "+")
	if strings.Contains(local, "+") {
		return Version{}, errors.New("a version has at most one local separator")
	}
	if main == "" {
		return Version{}, errors.New("a version has a main part before its local part")
	}
	var parts []string
	if strings.HasSuffix(main, "_") {
		// conda's rule for openssl-like versions: a trailing "_" stays with the last component, which then sorts before its letters.
		parts = strings.Split(strings.ReplaceAll(main[:len(main)-1], "_", "."), ".")
		parts[len(parts)-1] += "_"
	} else {
		parts = strings.Split(strings.ReplaceAll(main, "_", "."), ".")
	}
	v := Version{raw: s}
	var err error
	if v.version, err = components(append([]string{epoch}, parts...)); err != nil {
		return Version{}, err
	}
	if hasLocal {
		if v.local, err = components(strings.Split(strings.ReplaceAll(local, "_", "."), ".")); err != nil {
			return Version{}, err
		}
	}
	return v, nil
}

// Valid reports whether s is a version.
func Valid(s string) bool {
	_, err := Parse(s)
	return err == nil
}

func allowed(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c == '.' || c == '_' || c == '+' || c == '!'
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// components splits each part into runs of digits and of other characters; a part that starts with a letter gets the fill value 0
// first, so that "1.1.a1" equals "1.1.0a1".
func components(parts []string) ([][]atom, error) {
	out := make([][]atom, 0, len(parts))
	for _, p := range parts {
		if p == "" {
			return nil, errors.New("a version has no empty component")
		}
		var c []atom
		if !isDigit(p[0]) {
			c = append(c, zero)
		}
		for i := 0; i < len(p); {
			j := i + 1
			for j < len(p) && isDigit(p[j]) == isDigit(p[i]) {
				j++
			}
			run := p[i:j]
			switch {
			case isDigit(run[0]):
				c = append(c, atom{k: kInt, s: strings.TrimLeft(run, "0")})
			case run == "post":
				c = append(c, atom{k: kPost})
			case run == "dev":
				c = append(c, atom{k: kString, s: "DEV"})
			default:
				c = append(c, atom{k: kString, s: run})
			}
			i = j
		}
		out = append(out, c)
	}
	return out, nil
}

// String is the version as written.
func (v Version) String() string { return v.raw }

// Compare orders a and b as conda's VersionOrder: -1, 0 or +1. Two versions conda holds equal ("1.1" and "1.1.0") compare 0.
func Compare(a, b Version) int {
	if c := compareParts(a.version, b.version); c != 0 {
		return c
	}
	return compareParts(a.local, b.local)
}

// compareParts compares two lists of components, a missing component and a missing atom read as the integer 0 (zip_longest with
// the fill values [] and 0).
func compareParts(a, b [][]atom) int {
	for i := range max(len(a), len(b)) {
		var ca, cb []atom
		if i < len(a) {
			ca = a[i]
		}
		if i < len(b) {
			cb = b[i]
		}
		for j := range max(len(ca), len(cb)) {
			x, y := zero, zero
			if j < len(ca) {
				x = ca[j]
			}
			if j < len(cb) {
				y = cb[j]
			}
			if c := compareAtoms(x, y); c != 0 {
				return c
			}
		}
	}
	return 0
}

// compareAtoms is VersionOrder.__lt__ on one pair: a string before a number, strings by their bytes, integers by value, "post"
// after every integer.
func compareAtoms(x, y atom) int {
	if x.k == kString || y.k == kString {
		switch {
		case x.k != kString:
			return 1
		case y.k != kString:
			return -1
		}
		return strings.Compare(x.s, y.s)
	}
	if x.k != y.k {
		if x.k == kPost {
			return 1
		}
		return -1
	}
	if len(x.s) != len(y.s) {
		if len(x.s) < len(y.s) {
			return -1
		}
		return 1
	}
	return strings.Compare(x.s, y.s)
}

// Key is the encoding of v's place in conda's order: bytes.Compare of two keys is Compare of their versions (two equal versions have
// the same key). Each list of components, and each component, compares as an endless sequence padded with zeros; it is written as its
// values other than zero, each with the count of zeros before it, and an end. A value below zero (a string) is written with that count
// rising and one above zero (an integer, "post") with it falling: a value met earlier decides earlier, for or against.
func (v Version) Key() []byte {
	var k []byte
	k = appendList(k, v.version)
	return appendList(k, v.local)
}

// The bytes that open a value below zero and one above, and that end a sequence. Below sorts before end before above: a sequence that
// ends is all zeros from there on.
const (
	below byte = 0x01
	end   byte = 0x02
	above byte = 0x03
)

func appendList(k []byte, comps [][]atom) []byte {
	zeros := 0
	for _, c := range comps {
		enc := appendComponent(nil, c)
		if len(enc) == 1 { // a component of zeros alone is a zero of the list
			zeros++
			continue
		}
		k = appendCount(k, enc[0], zeros)
		k = append(k, enc...)
		zeros = 0
	}
	return append(k, end)
}

func appendComponent(k []byte, c []atom) []byte {
	zeros := 0
	for _, a := range c {
		switch {
		case a.k == kString:
			k = appendCount(k, below, zeros)
			k = versionkey.Text(k, a.s)
		case a.k == kPost:
			k = appendCount(k, above, zeros)
			k = append(k, 0x02)
		case a.s == "":
			zeros++
			continue
		default:
			k = appendCount(k, above, zeros)
			k = versionkey.Number(append(k, 0x01), a.s)
		}
		zeros = 0
	}
	return append(k, end)
}

// appendCount writes the sign of a value and the zeros before it: rising for a value below zero, falling for one above. A version
// has at most 64 characters, so a count fits a byte.
func appendCount(k []byte, sign byte, zeros int) []byte {
	n := byte(min(zeros, 0xFF)) //nolint:gosec // bounded by the min
	if sign == above {
		n = 0xFF - n
	}
	return append(k, sign, n)
}

// SortKey is the stored sort key of v (api-and-ui.md R-API-029): [Version.Key] and the version as written, so that two versions conda
// holds equal still have two keys.
func (v Version) SortKey() []byte { return versionkey.Of(v.Key(), true, v.raw) }

// SortKeyOf is the stored sort key of a string: [Version.SortKey] of a version, the class of a string that is no version otherwise.
func SortKeyOf(s string) []byte {
	v, err := Parse(s)
	if err != nil {
		return versionkey.Of(nil, false, s)
	}
	return v.SortKey()
}
