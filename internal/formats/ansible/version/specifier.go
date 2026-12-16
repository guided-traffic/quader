package version

import (
	"errors"
	"strconv"
	"strings"
)

// The version specifier of a collection's requires_ansible (meta/runtime.yml, R-ANS-010): a PEP 440 specifier set, "<clause>,<clause>"
// with every clause one of the operators >=, >, <=, <, ==, != (both with a trailing ".*" for a prefix), ~= and ===. ansible-core's
// releases are numbered x.y.z, so a specifier is judged on the release segments of the versions (R-VULN-038, the end of life of the
// runtime a version declares): a pre-, post- or development suffix of a clause's version is read as PEP 440 orders it against the
// release of the same segments (a pre-release before, a post-release after), and a version a specifier is asked about is a release.

// MaxSpecifierLength bounds a specifier; a longer one is no specifier.
const MaxSpecifierLength = 256

// ErrInvalidSpecifier is the error of a string that is no PEP 440 version specifier within [MaxSpecifierLength].
var ErrInvalidSpecifier = errors.New("not a PEP 440 version specifier")

// Specifier is a parsed specifier set: a version is contained when every clause contains it.
type Specifier struct {
	clauses []clause
}

type clause struct {
	op string
	// release are the clause's release segments; suffix orders a pre-release below (-1) and a post-release above (+1) the release.
	release []int
	suffix  int
	// prefix is a "==" or "!=" clause with a trailing ".*".
	prefix bool
	// literal is the version of an "===" clause as written.
	literal string
}

// The operators, the longest first so that ">=" is not read as ">".
var specifierOps = [...]string{"===", "~=", "==", "!=", ">=", "<=", ">", "<"}

// ParseSpecifier reads s as a PEP 440 specifier set. An empty set (no clause) is no specifier: a collection without requires_ansible
// declares nothing.
func ParseSpecifier(s string) (Specifier, error) {
	if strings.TrimSpace(s) == "" || len(s) > MaxSpecifierLength {
		return Specifier{}, ErrInvalidSpecifier
	}
	var out Specifier
	for _, part := range strings.Split(s, ",") {
		c, err := parseClause(strings.TrimSpace(part))
		if err != nil {
			return Specifier{}, err
		}
		out.clauses = append(out.clauses, c)
	}
	return out, nil
}

func parseClause(s string) (clause, error) {
	var c clause
	for _, op := range specifierOps {
		if rest, ok := strings.CutPrefix(s, op); ok {
			c.op, s = op, strings.TrimSpace(rest)
			break
		}
	}
	if c.op == "" || s == "" {
		return clause{}, ErrInvalidSpecifier
	}
	if c.op == "===" {
		c.literal = s
		return c, nil
	}
	if strings.HasSuffix(s, ".*") {
		if c.op != "==" && c.op != "!=" {
			return clause{}, ErrInvalidSpecifier
		}
		c.prefix, s = true, strings.TrimSuffix(s, ".*")
	}
	release, suffix, ok := pep440Release(s)
	if !ok || (c.prefix && suffix != 0) || (c.op == "~=" && len(release) < 2) {
		return clause{}, ErrInvalidSpecifier
	}
	c.release, c.suffix = release, suffix
	return c, nil
}

// pep440Release reads the release segments of a PEP 440 version ("2.9", "2.15.0rc1", "v1.0.post2"; an epoch "0!" is accepted, any
// other epoch is no version of ansible-core) and whether a suffix orders it below or above that release.
func pep440Release(s string) (release []int, suffix int, ok bool) {
	s = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s)), "v")
	if epoch, rest, found := strings.Cut(s, "!"); found {
		if epoch != "0" {
			return nil, 0, false
		}
		s = rest
	}
	if i := strings.IndexByte(s, '+'); i >= 0 { // a local version label takes no part in the order of a release
		s = s[:i]
	}
	end := 0
	for end < len(s) && (s[end] >= '0' && s[end] <= '9' || s[end] == '.') {
		end++
	}
	digits, rest := strings.TrimSuffix(s[:end], "."), strings.TrimLeft(s[end:], ".-_")
	if digits == "" {
		return nil, 0, false
	}
	for _, seg := range strings.Split(digits, ".") {
		n, err := strconv.Atoi(seg)
		if err != nil || n < 0 || len(release) == 16 {
			return nil, 0, false
		}
		release = append(release, n)
	}
	switch {
	case rest == "":
	case strings.HasPrefix(rest, "rc"), strings.HasPrefix(rest, "a"), strings.HasPrefix(rest, "b"), strings.HasPrefix(rest, "c"),
		strings.HasPrefix(rest, "pre"), strings.HasPrefix(rest, "dev"):
		suffix = -1
	case strings.HasPrefix(rest, "post"), strings.HasPrefix(rest, "rev"), strings.HasPrefix(rest, "r"):
		suffix = 1
	default:
		return nil, 0, false
	}
	return release, suffix, true
}

// compareRelease orders two release segment lists, the shorter padded with zeros.
func compareRelease(a, b []int) int {
	for i := range max(len(a), len(b)) {
		var x, y int
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

// Contains reports whether the release v ("2.19.15", "2.9") is in the specifier set; text that is no version is in no set.
func (s Specifier) Contains(v string) bool {
	release, suffix, ok := pep440Release(v)
	if !ok || len(s.clauses) == 0 {
		return false
	}
	for _, c := range s.clauses {
		if !c.contains(v, release, suffix) {
			return false
		}
	}
	return true
}

func (c clause) contains(raw string, v []int, vSuffix int) bool {
	if c.op == "===" {
		return strings.EqualFold(strings.TrimSpace(raw), c.literal)
	}
	cmp := compareRelease(v, c.release)
	if cmp == 0 {
		cmp = compareSuffix(vSuffix, c.suffix)
	}
	switch c.op {
	case "==":
		if c.prefix {
			return hasPrefix(v, c.release)
		}
		return cmp == 0
	case "!=":
		if c.prefix {
			return !hasPrefix(v, c.release)
		}
		return cmp != 0
	case ">=":
		return cmp >= 0
	case ">":
		return cmp > 0
	case "<=":
		return cmp <= 0
	case "<":
		return cmp < 0
	case "~=":
		// ~=2.9.1 is >=2.9.1 and ==2.9.*: the release without its last segment is the prefix.
		return cmp >= 0 && hasPrefix(v, c.release[:len(c.release)-1])
	}
	return false
}

func compareSuffix(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// hasPrefix reports whether the release v begins with the segments of p, v padded with zeros (2.9 begins with 2.9.0's 2.9).
func hasPrefix(v, p []int) bool {
	for i, n := range p {
		x := 0
		if i < len(v) {
			x = v[i]
		}
		if x != n {
			return false
		}
	}
	return true
}

// Below reports whether no release from v on is in the set: a clause admits nothing from v on ("<w" with w at or below v; "<=w", "==w" and
// "===w" with w below v; "==w.*" and "~=w" when the release after their prefix is at or below v). The end of life of a runtime reads it:
// a requires_ansible wholly below the oldest release line of the data (vulnerability-scanning.md Q-VULN-378). Text that is no version is
// below nothing.
func (s Specifier) Below(v string) bool {
	release, suffix, ok := pep440Release(v)
	if !ok {
		return false
	}
	for _, c := range s.clauses {
		if c.below(release, suffix) {
			return true
		}
	}
	return false
}

func (c clause) below(v []int, vSuffix int) bool {
	cmp := func(release []int, suffix int) int {
		if r := compareRelease(release, v); r != 0 {
			return r
		}
		return compareSuffix(suffix, vSuffix)
	}
	switch c.op {
	case "<":
		return cmp(c.release, c.suffix) <= 0
	case "<=":
		return cmp(c.release, c.suffix) < 0
	case "==":
		if c.prefix {
			return cmp(nextPrefix(c.release, len(c.release)), 0) <= 0
		}
		return cmp(c.release, c.suffix) < 0
	case "===":
		release, suffix, ok := pep440Release(c.literal)
		return ok && cmp(release, suffix) < 0
	case "~=":
		return cmp(nextPrefix(c.release, len(c.release)-1), 0) <= 0
	}
	return false
}

// nextPrefix is the release after the first n segments of r: those segments with the last one higher ("2.9" of 2.8.*).
func nextPrefix(r []int, n int) []int {
	out := append([]int(nil), r[:n]...)
	out[n-1]++
	return out
}
