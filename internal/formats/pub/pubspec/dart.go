package pubspec

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

// The rules of the Loader of Dart's YAML reader for plain and tagged scalars and of Dart's int.tryParse, double.tryParse, double.toString
// and jsonEncode that they rest on, each checked against the reader in the pinned Dart image (testdata/README.md, the table of
// TestR_PUB_004_ThePubspecAsDartReadsIt).

// resolvePlain is Loader._tryParseScalar of a plain scalar without a tag: the empty scalar and "~" are null; "null", "Null" and "NULL"
// null; "true", "True", "TRUE", "false", "False" and "FALSE" booleans; a scalar that begins with a digit, ".", "+" or "-" a number where
// numberValue reads one; anything else a string.
func resolvePlain(s string) scalarValue {
	str := scalarValue{kind: kindString, s: s}
	if s == "" {
		return scalarValue{kind: kindNull}
	}
	switch c := s[0]; {
	case c == '.' || c == '+' || c == '-' || c >= '0' && c <= '9':
		if v, ok := numberValue(s, true, true); ok {
			return v
		}
	case c == 'n' || c == 'N' || c == '~':
		if v, ok := parseNull(s); ok {
			return v
		}
	case c == 't' || c == 'T' || c == 'f' || c == 'F':
		if v, ok := parseBool(s); ok {
			return v
		}
	}
	return str
}

// resolveTagged is Loader._parseByTag of a scalar tagged !!<suffix>: !!str a string; !!null, !!bool, !!int and !!float read by their
// rule; any other tag, and a value its rule does not read, refuse the pubspec.
func resolveTagged(suffix, s string) (scalarValue, bool) {
	switch suffix {
	case "str":
		return scalarValue{kind: kindString, s: s}, true
	case "null":
		return parseNull(s)
	case "bool":
		return parseBool(s)
	case "int":
		return numberValue(s, true, false)
	case "float":
		return numberValue(s, false, true)
	}
	return scalarValue{}, false
}

func parseNull(s string) (scalarValue, bool) {
	switch s {
	case "", "~", "null", "Null", "NULL":
		return scalarValue{kind: kindNull}, true
	}
	return scalarValue{}, false
}

func parseBool(s string) (scalarValue, bool) {
	switch s {
	case "true", "True", "TRUE":
		return scalarValue{kind: kindBool, b: true}, true
	case "false", "False", "FALSE":
		return scalarValue{kind: kindBool}, true
	}
	return scalarValue{}, false
}

// numberValue is Loader._parseNumberValue. A value that reads as neither is no number; where the loader reads past the end of a value
// of one character (!!float 1, an empty !!int), it fails, which refuses the pubspec as it fails pub.
func numberValue(s string, allowInt, allowFloat bool) (scalarValue, bool) {
	if s == "" {
		return scalarValue{}, false
	}
	first := s[0]
	if allowInt && utf16Len(s) == 1 {
		if first >= '0' && first <= '9' {
			return scalarValue{kind: kindInt, i: int64(first - '0')}, true
		}
		return scalarValue{}, false
	}
	if len(s) < 2 {
		return scalarValue{}, false
	}
	second := s[1]
	if allowInt && first == '0' {
		switch second {
		case 'x':
			return dartHex(s)
		case 'o':
			return dartInt(s[2:], 8)
		}
	}
	if isDigit(first) || (first == '+' || first == '-') && isDigit(second) {
		if allowInt {
			if v, ok := dartInt(s, 10); ok {
				return v, true
			}
		}
		if allowFloat {
			return dartDoubleParse(s)
		}
		return scalarValue{}, false
	}
	if !allowFloat {
		return scalarValue{}, false
	}
	if first == '.' && isDigit(second) || (first == '+' || first == '-') && second == '.' {
		switch s {
		case "+.inf", "+.Inf", "+.INF":
			return scalarValue{kind: kindFloat, f: math.Inf(1)}, true
		case "-.inf", "-.Inf", "-.INF":
			return scalarValue{kind: kindFloat, f: math.Inf(-1)}, true
		}
		return dartDoubleParse(s)
	}
	switch s {
	case ".inf", ".Inf", ".INF":
		return scalarValue{kind: kindFloat, f: math.Inf(1)}, true
	case ".nan", ".NaN", ".NAN":
		return scalarValue{kind: kindFloat, f: math.NaN()}, true
	}
	return scalarValue{}, false
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// utf16Len is the length of s in UTF-16 code units, the length a Dart string has.
func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n++
		if r > 0xFFFF {
			n++
		}
	}
	return n
}

// dartTrim is Dart's String.trim, which int.tryParse and double.tryParse apply first.
func dartTrim(s string) string {
	return strings.TrimFunc(s, func(r rune) bool {
		switch {
		case r >= 0x09 && r <= 0x0D, r == 0x20, r == 0x85, r == 0xA0, r == 0x1680, r >= 0x2000 && r <= 0x200A,
			r == 0x2028, r == 0x2029, r == 0x202F, r == 0x205F, r == 0x3000, r == 0xFEFF:
			return true
		}
		return false
	})
}

// dartHex is int.tryParse of a value that begins with "0x": the hexadecimal digits of up to 64 bits, which the Dart VM wraps into a
// signed int (0xFFFFFFFFFFFFFFFF is -1).
func dartHex(s string) (scalarValue, bool) {
	u, err := strconv.ParseUint(dartTrim(s)[2:], 16, 64)
	if err != nil {
		return scalarValue{}, false
	}
	return scalarValue{kind: kindInt, i: int64(u)}, true //nolint:gosec // the wrap is Dart's
}

// dartInt is int.tryParse with a radix: an optional sign and digits of a 64-bit int.
func dartInt(s string, radix int) (scalarValue, bool) {
	i, err := strconv.ParseInt(dartTrim(s), radix, 64)
	if err != nil {
		return scalarValue{}, false
	}
	return scalarValue{kind: kindInt, i: i}, true
}

// dartDouble matches what double.tryParse reads of a value that begins with a digit, a sign, or a dot: digits with an optional
// fraction, or a fraction alone, then an optional exponent.
var dartDouble = regexp.MustCompile(`^[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?$`)

// dartDoubleParse is double.tryParse: the nearest double, infinite beyond the largest.
func dartDoubleParse(s string) (scalarValue, bool) {
	s = dartTrim(s)
	if !dartDouble.MatchString(s) {
		return scalarValue{}, false
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil && !math.IsInf(f, 0) {
		return scalarValue{}, false
	}
	return scalarValue{kind: kindFloat, f: f}, true
}

// formatDouble is Dart's double.toString, which jsonEncode writes: the shortest digits that read back as f, in positional notation
// from 1e-6 up to 1e21 with ".0" after a whole number, else as d.ddde±n; false for a value that is not finite.
func formatDouble(f float64) (string, bool) {
	switch {
	case math.IsNaN(f):
		return "NaN", false
	case math.IsInf(f, 1):
		return "Infinity", false
	case math.IsInf(f, -1):
		return "-Infinity", false
	case f == 0 && math.Signbit(f):
		return "-0.0", true
	case f == 0:
		return "0.0", true
	}
	var b strings.Builder
	if f < 0 {
		b.WriteByte('-')
		f = -f
	}
	e := strconv.FormatFloat(f, 'e', -1, 64) // d.ddde±xx
	mant, exp, _ := strings.Cut(e, "e")
	digits := strings.Replace(mant, ".", "", 1)
	x, _ := strconv.Atoi(exp)
	k, n := len(digits), x+1
	switch {
	case k <= n && n <= 21:
		b.WriteString(digits + strings.Repeat("0", n-k) + ".0")
	case 0 < n && n <= 21:
		b.WriteString(digits[:n] + "." + digits[n:])
	case -6 < n && n <= 0:
		b.WriteString("0." + strings.Repeat("0", -n) + digits)
	default:
		b.WriteString(digits[:1])
		if k > 1 {
			b.WriteString("." + digits[1:])
		}
		b.WriteByte('e')
		if n-1 >= 0 {
			b.WriteByte('+')
		}
		b.WriteString(strconv.Itoa(n - 1))
	}
	return b.String(), true
}

// appendString appends s as jsonEncode writes a string: '"' and '\' escaped, \b, \t, \n, \f and \r by their letter, every other
// control character below U+0020 as \u00xx in lower case, every other character as it is.
func appendString(out []byte, s string) []byte {
	out = append(out, '"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '"' || c == '\\':
			out = append(out, '\\', c)
		case c >= 0x20:
			out = append(out, c)
		case c == '\b':
			out = append(out, '\\', 'b')
		case c == '\t':
			out = append(out, '\\', 't')
		case c == '\n':
			out = append(out, '\\', 'n')
		case c == '\f':
			out = append(out, '\\', 'f')
		case c == '\r':
			out = append(out, '\\', 'r')
		default:
			const hex = "0123456789abcdef"
			out = append(out, '\\', 'u', '0', '0', hex[c>>4], hex[c&0xF])
		}
	}
	return append(out, '"')
}
