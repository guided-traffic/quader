// Package version reads R's package names, versions and dependencies as R 4.6.2 does (formats/cran.md R-CRAN-003, Q-CRAN-4, Q-CRAN-39):
// the names of .standard_regexps() in ASCII, versions compared as package_version compares them, and the dependency syntax of the
// DESCRIPTION's Depends, Imports, LinkingTo, Suggests and Enhances. It is a leaf: internal/formats/versionkey and the standard library.
package version

import (
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/versionkey"
)

// The bounds of R-CRAN-003. R takes a part up to 2^31-1 (as.integer) and turns a longer one into NA; nine digits always fit.
const (
	MaxNameBytes    = 128
	MaxVersionBytes = 64
	MaxPartDigits   = 9
)

// Error is a name, a version or a dependency field that is refused. Offset is the byte of the input it concerns, counted from 0;
// Entry the dependency's place in its field, counted from 1, and 0 for a version alone.
type Error struct {
	Input  string
	Offset int
	Entry  int
	Reason string
}

func (e *Error) Error() string {
	if e.Entry > 0 {
		return "dependency " + strconv.Itoa(e.Entry) + " at byte " + strconv.Itoa(e.Offset) + ": " + e.Reason
	}
	return strconv.Quote(shorten(e.Input)) + ": " + e.Reason
}

func shorten(s string) string {
	if len(s) > 72 {
		return s[:72] + "..."
	}
	return s
}

// ValidName reports whether s is an R package name: R's "[[:alpha:]][[:alnum:].]*[[:alnum:]]" in ASCII, at most 128 bytes. In a UTF-8
// locale R's classes also take letters outside ASCII (`café` matched in R 4.6.2); Quader does not (R-CRAN-003). Names are
// case-sensitive.
func ValidName(s string) bool {
	if len(s) < 2 || len(s) > MaxNameBytes || !alpha(s[0]) || !alnum(s[len(s)-1]) {
		return false
	}
	for i := 1; i < len(s)-1; i++ {
		if !alnum(s[i]) && s[i] != '.' {
			return false
		}
	}
	return true
}

// FoldName is the key under which a local repository holds one spelling of a name (Q-CRAN-50): the name in lower case. A name is ASCII, so
// lower case is the whole fold, done here and not by the database (R-HA-013).
func FoldName(name string) string { return strings.ToLower(name) }

func alpha(c byte) bool { return c|0x20 >= 'a' && c|0x20 <= 'z' }
func digit(c byte) bool { return c >= '0' && c <= '9' }
func alnum(c byte) bool { return alpha(c) || digit(c) }

// Version is an R package version: at least two parts of digits, separated by '.' or '-' alike.
type Version struct {
	raw   string
	parts []uint32
}

// Parse reads a version of R's "([[:digit:]]+[.-]){1,}[[:digit:]]+", at most 64 bytes and each part at most nine digits (R-CRAN-003).
// A version of one part is refused, as package_version refuses it.
func Parse(s string) (Version, error) {
	if s == "" {
		return Version{}, &Error{Input: s, Reason: "a version is empty"}
	}
	if len(s) > MaxVersionBytes {
		return Version{}, &Error{Input: s, Reason: "a version is longer than 64 bytes"}
	}
	v := Version{raw: s, parts: make([]uint32, 0, 4)}
	start := 0
	for i := 0; i <= len(s); i++ {
		if i < len(s) && digit(s[i]) {
			continue
		}
		if i < len(s) && s[i] != '.' && s[i] != '-' {
			return Version{}, &Error{Input: s, Offset: i, Reason: "a version holds only digits, '.' and '-'"}
		}
		if i == start {
			return Version{}, &Error{Input: s, Offset: i, Reason: "each part of a version is a number"}
		}
		if i-start > MaxPartDigits {
			return Version{}, &Error{Input: s, Offset: start, Reason: "a part of a version has more than nine digits"}
		}
		n, _ := strconv.ParseUint(s[start:i], 10, 32) // nine digits fit
		v.parts = append(v.parts, uint32(n))
		start = i + 1
	}
	if len(v.parts) < 2 {
		return Version{}, &Error{Input: s, Reason: "a version has at least two parts, as 1.0"}
	}
	return v, nil
}

// String returns the version as written.
func (v Version) String() string { return v.raw }

// Canonical returns the version as R prints a package_version: its parts as numbers joined by '.' (`1.0-2` is `1.0.2`, `01.2` is
// `1.2`). Two versions R holds equal can still differ here by trailing zeros (`1.2`, `1.2.0`).
func (v Version) Canonical() string {
	var b strings.Builder
	for i, p := range v.parts {
		if i > 0 {
			b.WriteByte('.')
		}
		b.WriteString(strconv.FormatUint(uint64(p), 10))
	}
	return b.String()
}

// Parts returns the numbers of the version in their order.
func (v Version) Parts() []uint32 { return append([]uint32(nil), v.parts...) }

// Compare orders two versions as R's compareNumericVersion (src/main/util.c) does: part by part as numbers, a part one lacks as 0;
// -1, 0 or +1. `1.2` equals `1.2.0` and `1.0-2` equals `1.0.2`.
func Compare(a, b Version) int {
	n := max(len(a.parts), len(b.parts))
	for i := range n {
		x, y := part(a.parts, i), part(b.parts, i)
		switch {
		case x < y:
			return -1
		case x > y:
			return 1
		}
	}
	return 0
}

func part(p []uint32, i int) uint32 {
	if i < len(p) {
		return p[i]
	}
	return 0
}

// SortKey is the stored sort key of a version (api-and-ui.md R-API-029, Q-API-429): bytes.Compare of the keys of two versions has the
// sign of Compare wherever Compare is not zero, and a string that is no version is versionkey.NotVersion. The encoding is each part
// after the last that is not zero dropped, as a marker byte 1 and the number, then 0; versions R holds equal share it, and the written
// bytes after it tell them apart.
func SortKey(s string) []byte {
	v, err := Parse(s)
	if err != nil {
		return versionkey.Of(nil, false, s)
	}
	n := len(v.parts)
	for n > 0 && v.parts[n-1] == 0 {
		n--
	}
	k := make([]byte, 0, 4*n+1)
	for _, p := range v.parts[:n] {
		k = versionkey.Number(append(k, 1), strconv.FormatUint(uint64(p), 10))
	}
	return versionkey.Of(append(k, 0), true, s)
}
