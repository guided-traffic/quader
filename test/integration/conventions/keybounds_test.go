//go:build integration

package conventions

import (
	"regexp"
	"regexp/syntax"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// The bound a CHECK states for a column, read from the expression as pg_get_expr writes it: every operator in parentheses of its own.

// split cuts an expression at a word (" AND ", " OR ") that stands outside its parentheses and literals.
func split(expr, word string) []string {
	var parts []string
	depth, quoted, from := 0, false, 0
	for i := 0; i < len(expr); i++ {
		switch c := expr[i]; {
		case c == '\'':
			quoted = !quoted // a doubled quote inside a literal closes and opens it again
		case quoted:
		case c == '(':
			depth++
		case c == ')':
			depth--
		case depth == 0 && strings.HasPrefix(expr[i:], word):
			parts = append(parts, expr[from:i])
			from = i + len(word)
			i = from - 1
		}
	}
	return append(parts, expr[from:])
}

// bare takes the parentheses around the whole of an expression away.
func bare(expr string) string {
	for strings.HasPrefix(expr, "(") && strings.HasSuffix(expr, ")") {
		depth, quoted, closed := 0, false, 0
		for i := 0; i < len(expr) && closed == 0; i++ {
			switch c := expr[i]; {
			case c == '\'':
				quoted = !quoted
			case quoted:
			case c == '(':
				depth++
			case c == ')':
				if depth--; depth == 0 {
					closed = i
				}
			}
		}
		if closed != len(expr)-1 {
			return expr
		}
		expr = expr[1:closed]
	}
	return expr
}

var (
	literal   = regexp.MustCompile(`'((?:[^']|'')*)'`)
	oneOf     = regexp.MustCompile(`^(\S+) = (?:ANY \(ARRAY\[((?:'(?:[^']|'')*'::text(?:, )?)+)\]\)|('(?:[^']|'')*'::text))$`)
	length    = regexp.MustCompile(`^(octet_length|length|char_length)\((.+)\) (?:(<=|<|=) (\d+)|= ANY \(ARRAY\[([\d, ]+)\]\))$`)
	matches   = regexp.MustCompile(`^(\S+) ~ '((?:[^']|'')*)'::text$`)
	unbounded = -1
)

// checked is the longest value in bytes a CHECK allows a column, unbounded where it states none.
func checked(expr, column string) int {
	expr = bare(expr)
	if parts := split(expr, " OR "); len(parts) > 1 {
		longest := 0
		for _, p := range parts {
			n := checked(p, column)
			if n == unbounded {
				return unbounded
			}
			longest = max(longest, n)
		}
		return longest
	}
	if parts := split(expr, " AND "); len(parts) > 1 {
		shortest := unbounded
		for _, p := range parts {
			if n := checked(p, column); n != unbounded && (shortest == unbounded || n < shortest) {
				shortest = n
			}
		}
		return shortest
	}
	if expr == column+" IS NULL" {
		return 0
	}
	if m := oneOf.FindStringSubmatch(expr); m != nil && m[1] == column {
		longest := 0
		for _, v := range literal.FindAllStringSubmatch(m[2]+m[3], -1) {
			longest = max(longest, len(strings.ReplaceAll(v[1], "''", "'")))
		}
		return longest
	}
	if m := length.FindStringSubmatch(expr); m != nil && (m[2] == column || m[2] == "("+column+")::text") {
		longest := 0
		for _, v := range strings.Split(m[4]+m[5], ", ") {
			n, err := strconv.Atoi(v)
			if err != nil {
				return unbounded
			}
			longest = max(longest, n)
		}
		if m[3] == "<" {
			longest--
		}
		if m[1] != "octet_length" {
			longest *= utf8.UTFMax
		}
		return longest
	}
	if m := matches.FindStringSubmatch(expr); m != nil && m[1] == column {
		return matched(strings.ReplaceAll(m[2], "''", "'"))
	}
	return unbounded
}

// matched is the longest text in bytes a regular expression matches, unbounded where it is not anchored at both ends, repeats without an
// upper number or is written in a way Go does not read (a lookahead).
func matched(expr string) int {
	re, err := syntax.Parse(expr, syntax.Perl)
	if err != nil || !anchored(re, syntax.OpBeginText) || !anchored(re, syntax.OpEndText) {
		return unbounded
	}
	return longestMatch(re)
}

// anchored reports whether every match begins (OpBeginText) or ends (OpEndText) where the text does.
func anchored(re *syntax.Regexp, op syntax.Op) bool {
	switch re.Op {
	case op:
		return true
	case syntax.OpCapture:
		return anchored(re.Sub[0], op)
	case syntax.OpConcat:
		if op == syntax.OpBeginText {
			return anchored(re.Sub[0], op)
		}
		return anchored(re.Sub[len(re.Sub)-1], op)
	case syntax.OpAlternate:
		for _, sub := range re.Sub {
			if !anchored(sub, op) {
				return false
			}
		}
		return true
	}
	return false
}

func longestMatch(re *syntax.Regexp) int {
	times := func(sub *syntax.Regexp, n int) int {
		one := longestMatch(sub)
		if one == unbounded || n < 0 && one > 0 {
			return unbounded
		}
		return max(n, 0) * one
	}
	switch re.Op {
	case syntax.OpEmptyMatch, syntax.OpBeginText, syntax.OpEndText, syntax.OpBeginLine, syntax.OpEndLine, syntax.OpWordBoundary, syntax.OpNoWordBoundary, syntax.OpNoMatch:
		return 0
	case syntax.OpLiteral:
		return len(string(re.Rune))
	case syntax.OpCharClass:
		if len(re.Rune) == 0 {
			return 0
		}
		return utf8.RuneLen(re.Rune[len(re.Rune)-1])
	case syntax.OpAnyChar, syntax.OpAnyCharNotNL:
		return utf8.UTFMax
	case syntax.OpCapture:
		return longestMatch(re.Sub[0])
	case syntax.OpQuest:
		return longestMatch(re.Sub[0])
	case syntax.OpStar, syntax.OpPlus:
		return times(re.Sub[0], unbounded)
	case syntax.OpRepeat:
		return times(re.Sub[0], re.Max)
	case syntax.OpConcat, syntax.OpAlternate:
		sum, longest := 0, 0
		for _, sub := range re.Sub {
			n := longestMatch(sub)
			if n == unbounded {
				return unbounded
			}
			sum, longest = sum+n, max(longest, n)
		}
		if re.Op == syntax.OpConcat {
			return sum
		}
		return longest
	}
	return unbounded
}

// TestR_STOR_003_TheBoundACheckStates reads the forms the schema's checks have. Microseconds, literals.
func TestR_STOR_003_TheBoundACheckStates(t *testing.T) {
	for expr, want := range map[string]int{
		`(name = ANY (ARRAY['local'::text, 'a''b'::text, 'virtual'::text]))`:                                   7,
		`(name = 'every-job'::text)`:                                                                           9,
		`(octet_length(name) <= 2048)`:                                                                         2048,
		`((length(name) >= 1) AND (length(name) <= 128))`:                                                      512,
		`((name IS NULL) OR (char_length(name) < 5))`:                                                          16,
		`((jsonb_typeof(name) = 'object'::text) AND (octet_length((name)::text) <= 8192))`:                     8192,
		`(length(name) = ANY (ARRAY[32, 40]))`:                                                                 160,
		`(name ~ '^[a-z0-9][a-z0-9._-]{0,63}$'::text)`:                                                         64,
		`(name ~ '^[0-9a-f]{40}$|^[0-9a-f]{64}$'::text)`:                                                       64,
		`((name = 'cluster'::text) OR (name ~ '^replica/[^/]{1,253}$'::text))`:                                 8 + 4*253,
		`(((kind = 'a'::text) AND (length(name) <= 2)) OR ((kind = 'b (AND '::text) AND (length(name) <= 4)))`: 16,
		`((kind <> 'a'::text) OR (length(name) <= 2))`:                                                         unbounded,
		`(length(other) <= 2)`:                                                                                 unbounded,
		`(name ~ '^https://'::text)`:                                                                           unbounded,
		`(name ~ '[a-z]{1,3}'::text)`:                                                                          unbounded,
		`(name ~ '^(repo:[0-9]+|domain:.+)$'::text)`:                                                           unbounded,
		`(name ~ '^a$|b'::text)`:                                                                               unbounded,
		`(name ~ '^(?=[a-z]{2})[a-z]{1,9}$'::text)`:                                                            unbounded,
		`CASE kind WHEN 'a'::text THEN (length(name) <= 2) ELSE true END`:                                      unbounded,
	} {
		if got := checked(expr, "name"); got != want {
			t.Errorf("%s: %d, want %d", expr, got, want)
		}
	}
}
