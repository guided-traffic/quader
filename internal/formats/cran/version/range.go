package version

import (
	"strings"
)

// Range is a set of conditions on one package's version that must all hold: what a DESCRIPTION asks of a name it names once or more
// (`pkg (>= 1.2), pkg (< 2.0)`), and an exposure rule's range (formats/cran.md R-CRAN-025, R-CRAN-026, Q-CRAN-72).
type Range []Condition

// ParseRange reads a range: conditions of R's form without the package's name, joined by ',' (`>= 1.2, < 2.0`); a condition may stand in
// parentheses as a DESCRIPTION writes it (`(>= 1.2)`), and white space is free, also between an operator and its version, as R's own
// reading of a dependency field takes it (ParseDependencies). An empty part between two commas is passed over, as R passes over an empty
// entry. A text without a condition, an operator other than the six and a version R's package_version refuses are refused with the
// part's number and its byte.
func ParseRange(s string) (Range, error) {
	var out Range
	at := 0
	for n, part := range strings.Split(s, ",") {
		start := at
		at += len(part) + 1
		body := strings.TrimSpace(part)
		if body == "" {
			continue
		}
		if strings.HasPrefix(body, "(") {
			if !strings.HasSuffix(body, ")") {
				return nil, &Error{Input: s, Offset: start, Entry: n + 1, Reason: "a condition in parentheses ends with ')'"}
			}
			body = strings.TrimSpace(body[1 : len(body)-1])
		}
		c, reason := parseCondition(body)
		if reason != "" {
			return nil, &Error{Input: s, Offset: start, Entry: n + 1, Reason: reason}
		}
		out = append(out, c)
	}
	if len(out) == 0 {
		return nil, &Error{Input: s, Reason: "a range names at least one condition, as >= 1.0"}
	}
	return out, nil
}

// parseCondition reads one condition without its parentheses: an operator, then a version; the reason it is refused, else "".
func parseCondition(s string) (Condition, string) {
	i := 0
	for i < len(s) && strings.IndexByte("<>=!", s[i]) >= 0 {
		i++
	}
	op := Op(s[:i])
	if !op.valid() {
		return Condition{}, "a condition starts with one of the operators >=, >, ==, <=, < and !="
	}
	text := strings.TrimSpace(s[i:])
	v, err := Parse(text)
	if err != nil {
		return Condition{}, "the version " + shorten(text) + " is refused: " + err.(*Error).Reason //nolint:errorlint // Parse returns *Error itself
	}
	return Condition{Op: op, Version: v}, ""
}

// Holds reports whether v meets every condition of the range in R's order; an empty range holds every version.
func (r Range) Holds(v Version) bool {
	for _, c := range r {
		if !c.Holds(v) {
			return false
		}
	}
	return true
}

// String writes the range as ParseRange reads it: each condition's operator and version as written, joined by ", " (`>= 1.2, < 2.0`).
func (r Range) String() string {
	var b strings.Builder
	for i, c := range r {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(string(c.Op))
		b.WriteByte(' ')
		b.WriteString(c.Version.String())
	}
	return b.String()
}
