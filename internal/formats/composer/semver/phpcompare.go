package semver

import "strings"

// phpCompare is PHP's version_compare without an operator, -1, 0 or 1: php_version_compare of ext/standard/versioning.c at php-src's
// tag php-8.5.14, the PHP of the image composer:2.11.4, which composer/semver's Constraint and Comparator compare normalized versions
// with. Each version is read as a C string (it ends at its first NUL byte) and, unless it starts with "#", canonicalized: "-", "_" and
// "+" become ".", a "." is put between a digit and a non-digit, any other character that is not a letter or a digit becomes ".", no two
// dots in a row and no dot at the end. The parts are then compared one by one: two numbers by value (leading zeros dropped, the longer
// number the greater, so a number past 64 bits too, which releases before 8.5.14 read with strtol and cut at 2^63-1), two names by their
// special form, and a number against a name as "#" against the name.
func phpCompare(a, b string) int {
	a, b = cstring(a), cstring(b)
	if a == "" || b == "" {
		switch {
		case a == "" && b == "":
			return 0
		case a != "":
			return 1
		}
		return -1
	}
	v1, v2 := a, b
	if a[0] != '#' {
		v1 = canonicalize(a)
	}
	if b[0] != '#' {
		v2 = canonicalize(b)
	}
	// p1 and p2 are the starts of the current parts; more1 and more2 are php_version_compare's n1 and n2 being non-NULL: a dot ended the
	// part before.
	p1, p2 := 0, 0
	more1, more2 := true, true
	compare := 0
	for p1 < len(v1) && p2 < len(v2) && more1 && more2 {
		part1, next1, dot1 := part(v1, p1)
		part2, next2, dot2 := part(v2, p2)
		more1, more2 = dot1, dot2
		compare = compareParts(part1, part2)
		if compare != 0 {
			break
		}
		if more1 {
			p1 = next1
		}
		if more2 {
			p2 = next2
		}
	}
	if compare != 0 {
		return compare
	}
	switch {
	case more1:
		if rest := v1[p1:]; rest != "" && isDigit(rest[0]) {
			return 1
		}
		return phpCompare(v1[p1:], "#N#")
	case more2:
		if rest := v2[p2:]; rest != "" && isDigit(rest[0]) {
			return -1
		}
		return phpCompare("#N#", v2[p2:])
	}
	return 0
}

// part is the part of v that starts at p, the start of the next and whether a dot ended it.
func part(v string, p int) (string, int, bool) {
	if i := strings.IndexByte(v[p:], '.'); i >= 0 {
		return v[p : p+i], p + i + 1, true
	}
	return v[p:], len(v), false
}

func compareParts(p1, p2 string) int {
	d1 := p1 != "" && isDigit(p1[0])
	d2 := p2 != "" && isDigit(p2[0])
	switch {
	case d1 && d2:
		return compareNumbers(p1, p2)
	case !d1 && !d2:
		return compareSpecial(p1, p2)
	case d1:
		return compareSpecial("#N#", p2)
	}
	return compareSpecial(p1, "#N#")
}

// compareNumbers is compare_numeric_version_forms: the leading zeros dropped, the leading digits compared by their count, then
// byte by byte.
func compareNumbers(n1, n2 string) int {
	n1 = strings.TrimLeft(n1, "0")
	n2 = strings.TrimLeft(n2, "0")
	l1, l2 := digits(n1), digits(n2)
	if l1 != l2 {
		return sign(l1 - l2)
	}
	return strings.Compare(n1[:l1], n2[:l2])
}

func digits(s string) int {
	n := 0
	for n < len(s) && isDigit(s[n]) {
		n++
	}
	return n
}

// specialForms are the names compare_special_version_forms knows, in its order: the first whose name starts the part gives its rank.
var specialForms = [...]struct {
	name  string
	order int
}{
	{"dev", 0}, {"alpha", 1}, {"a", 1}, {"beta", 2}, {"b", 2}, {"RC", 3}, {"rc", 3}, {"#", 4}, {"pl", 5}, {"p", 5},
}

func compareSpecial(f1, f2 string) int {
	return sign(specialOrder(f1) - specialOrder(f2))
}

func specialOrder(form string) int {
	for _, s := range specialForms {
		if strings.HasPrefix(form, s.name) {
			return s.order
		}
	}
	return -1
}

// canonicalize is php_canonicalize_version.
func canonicalize(v string) string {
	buf := make([]byte, 0, 2*len(v))
	buf = append(buf, v[0])
	lp := v[0]
	for i := 1; i < len(v); i++ {
		p := v[i]
		lq := buf[len(buf)-1]
		switch {
		case p == '-' || p == '_' || p == '+':
			if lq != '.' {
				buf = append(buf, '.')
			}
		case (isNonDigit(lp) && isDigit(p)) || (isDigit(lp) && isNonDigit(p)):
			if lq != '.' {
				buf = append(buf, '.')
			}
			buf = append(buf, p)
		case !isAlnum(p):
			if lq != '.' {
				buf = append(buf, '.')
			}
		default:
			buf = append(buf, p)
		}
		lp = p
	}
	if buf[len(buf)-1] == '.' {
		buf = buf[:len(buf)-1]
	}
	return string(buf)
}

func cstring(s string) string {
	if i := strings.IndexByte(s, 0); i >= 0 {
		return s[:i]
	}
	return s
}

func isDigit(c byte) bool    { return c >= '0' && c <= '9' }
func isNonDigit(c byte) bool { return !isDigit(c) && c != '.' }
func isAlnum(c byte) bool    { return isDigit(c) || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

func sign(n int) int {
	switch {
	case n < 0:
		return -1
	case n > 0:
		return 1
	}
	return 0
}

// phpCompareOp is version_compare with an operator, as composer/semver passes them: <, <=, >, >=, == (also =) and != (also <>).
func phpCompareOp(a, b, op string) bool {
	c := phpCompare(a, b)
	switch op {
	case "<":
		return c == -1
	case "<=":
		return c != 1
	case ">":
		return c == 1
	case ">=":
		return c != -1
	case "==", "=":
		return c == 0
	}
	return c != 0 // "!=" and "<>"
}
