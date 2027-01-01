// Package storedtext is the one rule for foreign text the database takes (architecture.md Q-ARCH-1564). PostgreSQL's text holds valid
// UTF-8 without U+0000, and its jsonb refuses more than JSON does: the escape of U+0000, a surrogate escape without its other half and a
// number outside the range of numeric. A value from a client, an upstream or an artifact that holds one of these fails the whole
// statement, and with it the transaction, the batch or the run that carried it.
//
// [Clean], [Cut] and [JSON] make such text storable where it is shown and nothing rests on its bytes. [Text] and [Storable] are the
// question where a changed text would be a false one, a signature's evidence: the caller refuses the value instead. The package imports the standard
// library only (leaf layer).
package storedtext

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"unicode/utf8"
)

// replacement is U+FFFD, which stands for what the database does not take; escaped is it as a JSON escape, as long as the one it
// replaces.
const (
	replacement = "\uFFFD"
	escaped     = `\ufffd`
)

// The range of PostgreSQL's numeric, which a number in jsonb is: the digits before and after the decimal point.
const (
	maxWhole    = 131072
	maxFraction = 16383
)

// Clean is s as a text column takes it: each run of bytes that are no UTF-8 and each U+0000 become U+FFFD.
func Clean(s string) string {
	return strings.ReplaceAll(strings.ToValidUTF8(s, replacement), "\x00", replacement)
}

// Text reports whether a text column takes s as it stands: it is valid UTF-8 without U+0000.
func Text(s string) bool { return utf8.ValidString(s) && strings.IndexByte(s, 0) < 0 }

// Cut is [Clean] of s, at most n characters long.
func Cut(s string, n int) string {
	s = Clean(s)
	chars := 0
	for i := range s {
		if chars == n {
			return s[:i]
		}
		chars++
	}
	return s
}

// JSON is doc, a valid JSON document, as jsonb takes it: every string in it, a member's name included, as [Clean] leaves it, a surrogate
// escape without its other half as U+FFFD, and null in the place of a number outside the range of numeric. Null and not a text: a reader
// that expects a number takes it. A document with nothing to change is returned as it is.
func JSON(doc []byte) []byte {
	if !utf8.Valid(doc) {
		doc = bytes.ToValidUTF8(doc, []byte(replacement))
	}
	var out []byte
	eachRefusedEscape(doc, func(at int) bool {
		if out == nil {
			out = bytes.Clone(doc)
		}
		copy(out[at:], escaped)
		return true
	})
	if out == nil {
		out = doc
	}
	return fitNumbers(out)
}

// Storable reports whether jsonb takes doc as it stands: it is JSON in valid UTF-8, no escape in it is one jsonb refuses, and every
// number is in the range of numeric. A document's nesting is the caller's to bound (untrusted.CheckJSON).
func Storable(doc []byte) bool {
	if !utf8.Valid(doc) || !json.Valid(doc) {
		return false
	}
	ok := true
	eachRefusedEscape(doc, func(int) bool {
		ok = false
		return false
	})
	if ok {
		eachUnfitNumber(doc, func(int, int) bool {
			ok = false
			return false
		})
	}
	return ok
}

// eachRefusedEscape calls found with the place of each escape of doc that jsonb refuses, U+0000 and a surrogate without its other half,
// until it answers false. A backslash stands only inside the strings of valid JSON, so the scan needs no other state.
func eachRefusedEscape(doc []byte, found func(at int) bool) {
	const short, long = len(`\n`), len(`\u0000`)
	for i := 0; i < len(doc); {
		next := bytes.IndexByte(doc[i:], '\\')
		if next < 0 {
			return
		}
		i += next
		unit, ok := codeUnit(doc[i:])
		switch {
		case !ok:
			i += short
			continue
		case unit >= 0xD800 && unit < 0xDC00:
			if low, ok := codeUnit(doc[i+long:]); ok && low >= 0xDC00 && low < 0xE000 {
				i += 2 * long
				continue
			}
		case unit != 0 && (unit < 0xDC00 || unit >= 0xE000):
			i += long
			continue
		}
		if !found(i) {
			return
		}
		i += long
	}
}

// codeUnit is the UTF-16 code unit of the escape \uXXXX that b starts with; ok is false when b starts with anything else.
func codeUnit(b []byte) (unit uint64, ok bool) {
	if len(b) < 6 || b[0] != '\\' || b[1] != 'u' {
		return 0, false
	}
	unit, err := strconv.ParseUint(string(b[2:6]), 16, 16)
	return unit, err == nil
}

// fitNumbers is doc, valid JSON, with null in the place of each number outside the range of numeric.
func fitNumbers(doc []byte) []byte {
	var out []byte
	kept := 0 // the end of what out holds of doc
	eachUnfitNumber(doc, func(at, end int) bool {
		out = append(append(out, doc[kept:at]...), "null"...)
		kept = end
		return true
	})
	if kept == 0 {
		return doc
	}
	return append(out, doc[kept:]...)
}

// eachUnfitNumber calls found with the place of each number of doc, valid JSON, outside the range of numeric, until it answers false.
func eachUnfitNumber(doc []byte, found func(at, end int) bool) {
	for i := 0; i < len(doc); {
		switch c := doc[i]; {
		case c == '"':
			i = afterString(doc, i)
		case c == '-' || c >= '0' && c <= '9':
			end := i + 1
			for end < len(doc) && bytes.IndexByte([]byte("+-.0123456789eE"), doc[end]) >= 0 {
				end++
			}
			if !fits(string(doc[i:end])) && !found(i, end) {
				return
			}
			i = end
		default:
			i++
		}
	}
}

// afterString is the place behind the string that starts at doc[at].
func afterString(doc []byte, at int) int {
	for i := at + 1; i < len(doc); i++ {
		switch doc[i] {
		case '\\':
			i++
		case '"':
			return i + 1
		}
	}
	return len(doc)
}

// fits reports whether numeric takes the JSON number n: how many digits stand before and after its decimal point once its exponent has
// moved it.
func fits(n string) bool {
	mantissa, exponent := strings.TrimPrefix(n, "-"), 0
	if at := strings.IndexAny(mantissa, "eE"); at >= 0 {
		var err error
		if exponent, err = strconv.Atoi(mantissa[at+1:]); err != nil {
			return false // an exponent past the range of int
		}
		mantissa = mantissa[:at]
	}
	whole, fraction, _ := strings.Cut(mantissa, ".")
	// Compared without adding to the exponent, which may be as large as an int.
	return exponent <= maxWhole-len(whole) && exponent >= len(fraction)-maxFraction
}
