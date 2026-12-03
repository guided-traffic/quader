package repository

import (
	"regexp"
	"strings"
)

// The compiled form of a pattern list for a statement of the database (api-and-ui.md Q-API-165, R-AUTHZ-005): a listing passes the
// patterns of grants, token scopes, exposure rules and repositories into its statement, so that the database returns only the rows the
// caller may read. The text is a regular expression that Go's regexp (RE2) and PostgreSQL's advanced regular expressions read alike:
// the embedded option (?s) at the start (in both "." then matches a newline), non-capturing groups, the class [^/], and a literal
// character as it is, or with a backslash where either syntax gives it a meaning (regexp.QuoteMeta's set, PostgreSQL's as well).

// Regexp returns one regular expression that matches what any of the patterns matches, "" for none. The patterns share one subject.
// A name pattern applies to the normalized name; a path pattern applies to "/" followed by the path ([RegexpSubject]), so that a "**"
// segment, which matches no segment as well, needs no case of its own at the start. A path is never empty where it is matched: a
// coordinate without one does not reach a path pattern (Q-AUTHZ-250).
func Regexp(patterns []*Pattern) string {
	if len(patterns) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("(?s)^(?:")
	for i, p := range patterns {
		if i > 0 {
			b.WriteByte('|')
		}
		p.writeRegexp(&b)
	}
	b.WriteString(")$")
	return b.String()
}

// RegexpSubject is the text a regular expression of [Regexp] is matched against: the name for a name pattern, "/" and the path for a
// path pattern.
func RegexpSubject(subject PatternSubject, s string) string {
	if subject == SubjectPath {
		return "/" + s
	}
	return s
}

// NameRegexps returns the include and the exclude list of a repository's patterns as regular expressions of [Regexp] over the
// normalized name, "" for an empty list; ok is false for patterns whose subject is the path, which a listing applies to the name
// (view.Topology.Admits) and which no expression over the name states. The view passes them into its statements (Q-API-165).
func (r Repository) NameRegexps() (include, exclude string, ok bool) {
	a := r.adm
	if a == nil {
		return "", "", true
	}
	for _, p := range append(append([]*Pattern(nil), a.include...), a.exclude...) {
		if p.subject != SubjectName {
			return "", "", false
		}
	}
	return Regexp(a.include), Regexp(a.exclude), true
}

// writeRegexp writes the body of the pattern's regular expression.
func (p *Pattern) writeRegexp(b *strings.Builder) {
	if p.subject == SubjectName {
		writeTokens(b, p.segs[0].toks, false)
		return
	}
	for _, s := range p.segs {
		if s.globstar {
			// Any number of whole segments, none included.
			b.WriteString("(?:/[^/]*)*")
			continue
		}
		b.WriteByte('/')
		writeTokens(b, s.toks, true)
	}
}

// writeTokens writes the tokens of a name or of one path segment. An escaped "/" inside a path segment is a character no segment holds,
// so the pattern matches nothing: it is written as "/" followed by the anchor of the start, which no position after a character is.
func writeTokens(b *strings.Builder, toks []tok, segment bool) {
	for _, t := range toks {
		switch t.kind {
		case tokLit:
			if segment && t.r == '/' {
				b.WriteString("/^")
				continue
			}
			b.WriteString(regexp.QuoteMeta(string(t.r)))
		case tokOne:
			b.WriteString("[^/]")
		case tokStar:
			b.WriteString("[^/]*")
		case tokAny:
			b.WriteString(".*")
		}
	}
}
