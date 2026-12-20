package version

import (
	"strings"
	"unicode"
)

// item is one dot-separated part of a version, Conan's _VersionItem: a number where Python's int() reads the part, else the text as
// written. num is the number in canonical decimal (no leading zeros, "-" for a negative one), so that numbers of any size compare.
type item struct {
	text  string
	num   string
	isNum bool
}

func newItem(s string) item {
	if n, ok := pyInt(s); ok {
		return item{text: s, num: n, isNum: true}
	}
	return item{text: s}
}

// str is Python's str() of the item's value: the canonical number, or the text.
func (it item) str() string {
	if it.isNum {
		return it.num
	}
	return it.text
}

func (it item) isZero() bool { return it.isNum && it.num == "0" }

// compareItems is _VersionItem's order: two numbers by value, two texts by code point, a number and a text as Python compares
// str(number) with the text, since int < str raises TypeError and the item falls back to str(). Two items are equal only when both are
// numbers of one value or both the same text.
func compareItems(a, b item) int {
	switch {
	case a.isNum && b.isNum:
		return compareNumbers(a.num, b.num)
	case a.isNum || b.isNum:
		return strings.Compare(a.str(), b.str())
	}
	return strings.Compare(a.text, b.text)
}

// compareLists is Python's order of two tuples of items: the first unequal pair decides, and a tuple that is the prefix of the other
// is the smaller.
func compareLists(a, b []item) int {
	for i := range min(len(a), len(b)) {
		if c := compareItems(a[i], b[i]); c != 0 {
			return c
		}
	}
	return sign(len(a) - len(b))
}

func sign(n int) int {
	switch {
	case n < 0:
		return -1
	case n > 0:
		return 1
	}
	return 0
}

// compareNumbers orders two canonical decimals.
func compareNumbers(a, b string) int {
	an, bn := strings.HasPrefix(a, "-"), strings.HasPrefix(b, "-")
	switch {
	case an && !bn:
		return -1
	case !an && bn:
		return 1
	case an:
		return -compareMagnitudes(a[1:], b[1:])
	}
	return compareMagnitudes(a, b)
}

func compareMagnitudes(a, b string) int {
	if len(a) != len(b) {
		return sign(len(a) - len(b))
	}
	return strings.Compare(a, b)
}

// pyInt is Python's int() of a string in base 10, for ASCII digits: white space around it, an optional sign, then digits with single
// underscores between them ("1_000"), at most 4,300 digits (Python's limit of an integer read from a string). It returns the canonical
// decimal. Python also reads digits of other scripts ("٣"); a reference holds ASCII only, so those stay texts here.
func pyInt(s string) (string, bool) {
	s = strings.TrimFunc(s, pyIsSpace)
	neg := false
	if s != "" && (s[0] == '+' || s[0] == '-') {
		neg = s[0] == '-'
		s = s[1:]
	}
	if s == "" {
		return "", false
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= '9':
			b.WriteByte(c)
		case c == '_' && i > 0 && i+1 < len(s) && isDigit(s[i-1]) && isDigit(s[i+1]):
		default:
			return "", false
		}
	}
	if b.Len() > maxIntDigits {
		return "", false
	}
	d := strings.TrimLeft(b.String(), "0")
	switch {
	case d == "":
		return "0", true
	case neg:
		return "-" + d, true
	}
	return d, true
}

// maxIntDigits is CPython's default sys.int_info.default_max_str_digits.
const maxIntDigits = 4300

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// pyIsSpace is Python's str.isspace for one character: Go's white space and the separators U+001C to U+001F, which Python's split()
// and strip() also take for white space.
func pyIsSpace(r rune) bool { return r >= 0x1c && r <= 0x1f || unicode.IsSpace(r) }

// increment adds one to a canonical decimal that is not negative.
func increment(n string) string {
	b := []byte(n)
	for i := len(b) - 1; i >= 0; i-- {
		if b[i] < '9' {
			b[i]++
			return string(b)
		}
		b[i] = '0'
	}
	return "1" + string(b)
}
