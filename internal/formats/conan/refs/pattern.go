package refs

import (
	"strings"
	"unicode"
)

// Pattern is the recipe search's pattern (R-CONAN-003, Q-CONAN-18), the reference server's rule: Python's fnmatch.translate of the
// query, matched in full against each prefix of a reference that ends after one of its tokens (name, "/", version, "@", user, "/",
// channel), so that zlib, zlib/ and zlib/1.3.1 each match zlib/1.3.1. "*" matches any text, "?" one character, [seq] one of seq and
// [!seq] one not in it, a range a-z inside; there is no escape. Letters match either case unless the client sends ignorecase=False.
type Pattern struct {
	tokens     []token
	all        bool // no pattern: every reference
	never      bool // more characters than a reference has
	ignoreCase bool
}

type tokenKind uint8

const (
	star tokenKind = iota
	anyChar
	literal
	set
	nothing
)

type token struct {
	kind   tokenKind
	r      rune
	negate bool
	runes  []rune    // a set's single characters
	ranges [][2]rune // a set's ranges, lo <= hi
}

// IgnoreCase reads the search's parameter ignorecase as the reference server does: only "false", in any case, turns the fold off; no
// parameter is true.
func IgnoreCase(value string, given bool) bool { return !given || !strings.EqualFold(value, "false") }

// CompilePattern translates q. An empty q matches every reference, as the reference server answers every recipe for no pattern.
func CompilePattern(q string, ignoreCase bool) Pattern {
	p := Pattern{all: q == "", ignoreCase: ignoreCase}
	rs := []rune(q)
	fixed := 0
	for i := 0; i < len(rs); {
		c := rs[i]
		i++
		switch c {
		case '*':
			if n := len(p.tokens); n == 0 || p.tokens[n-1].kind != star {
				p.tokens = append(p.tokens, token{kind: star})
			}
			continue
		case '?':
			p.tokens = append(p.tokens, token{kind: anyChar})
		case '[':
			var t token
			t, i = bracket(rs, i)
			p.tokens = append(p.tokens, t)
		default:
			p.tokens = append(p.tokens, token{kind: literal, r: c})
		}
		fixed++
	}
	p.never = fixed > MaxLength
	return p
}

// bracket is fnmatch's translation of "[" at rs[i-1] (Python 3.14's _translate): a "[" without its "]" is a literal; else the set's
// text is split into chunks at the hyphens that make ranges, a range whose start is after its end is dropped with its hyphen, and
// what is left is a regular expression's character class. It returns the token and the index after it.
func bracket(rs []rune, i int) (token, int) {
	j := i
	if j < len(rs) && rs[j] == '!' {
		j++
	}
	if j < len(rs) && rs[j] == ']' {
		j++
	}
	for j < len(rs) && rs[j] != ']' {
		j++
	}
	if j >= len(rs) {
		return token{kind: literal, r: '['}, i
	}
	stuff := rs[i:j]
	var chunks [][]rune
	if !containsRune(stuff, '-') {
		chunks = [][]rune{stuff}
	} else {
		k := i + 1
		if rs[i] == '!' {
			k = i + 2
		}
		start := i
		for {
			k = indexRune(rs, '-', k, j)
			if k < 0 {
				break
			}
			chunks = append(chunks, rs[start:k])
			start = k + 1
			k += 3
		}
		if start < j {
			chunks = append(chunks, rs[start:j])
		} else {
			last := len(chunks) - 1
			chunks[last] = append(append([]rune{}, chunks[last]...), '-')
		}
		for k := len(chunks) - 1; k > 0; k-- {
			if a, b := chunks[k-1], chunks[k]; a[len(a)-1] > b[0] {
				chunks[k-1] = append(append([]rune{}, a[:len(a)-1]...), b[1:]...)
				chunks = append(chunks[:k], chunks[k+1:]...)
			}
		}
	}
	return classOf(chunks), j + 1
}

// classOf is the character class "c0-c1-…-cn" of fnmatch's chunks: the last character of one chunk and the first of the next make a
// range, every other character stands for itself. A class that is empty matches nothing; "!" alone matches any character; a leading
// "!" negates.
func classOf(chunks [][]rune) token {
	flat := 0
	for _, c := range chunks {
		flat += len(c)
	}
	switch {
	case flat == 0 && len(chunks) <= 1:
		return token{kind: nothing}
	case len(chunks) == 1 && len(chunks[0]) == 1 && chunks[0][0] == '!':
		return token{kind: anyChar}
	}
	t := token{kind: set}
	if chunks[0][0] == '!' {
		t.negate = true
		chunks[0] = chunks[0][1:]
	}
	for n, c := range chunks {
		from, to := 0, len(c)
		if n > 0 {
			from = 1 // the end of the range before
		}
		if n < len(chunks)-1 {
			to = len(c) - 1 // the start of the range after
			t.ranges = append(t.ranges, [2]rune{c[len(c)-1], chunks[n+1][0]})
		}
		if from < to {
			t.runes = append(t.runes, c[from:to]...)
		}
	}
	return t
}

func containsRune(rs []rune, r rune) bool { return indexRune(rs, r, 0, len(rs)) >= 0 }

// indexRune is str.find(r, from, to) over runes.
func indexRune(rs []rune, r rune, from, to int) int {
	for k := max(from, 0); k < min(to, len(rs)); k++ {
		if rs[k] == r {
			return k
		}
	}
	return -1
}

// Names is the range of names, from from up to but without to, that holds the name of every reference the pattern matches; from equals to
// when it matches none. A reference the pattern matches starts with the characters before its first wildcard, so a pattern that names the
// whole name, as zlib/* does, gives that name alone.
func (p Pattern) Names() (from, to string) {
	if p.never {
		return "", ""
	}
	var lead strings.Builder
	for _, t := range p.tokens {
		// A character beyond ASCII may stand for a letter of a name by its case fold.
		if t.kind != literal || t.r >= unicode.MaxASCII {
			break
		}
		r := t.r
		if p.ignoreCase {
			r = unicode.ToLower(r)
		}
		if r == '/' {
			return lead.String(), lead.String() + "\x01"
		}
		if !nameChar(r) {
			return "", ""
		}
		lead.WriteRune(r)
	}
	return lead.String(), lead.String() + "\x7f"
}

// Match reports whether the pattern matches one of r's prefixes.
func (p Pattern) Match(r Ref) bool {
	switch {
	case p.all:
		return true
	case p.never:
		return false
	}
	full := r.String()
	ends := []int{len(r.Name), len(r.Name) + 1, len(r.Name) + 1 + len(r.Version)}
	if r.User != "" {
		ends = append(ends, ends[2]+1, ends[2]+1+len(r.User))
	}
	if r.Channel != "" {
		ends = append(ends, len(full)-len(r.Channel), len(full))
	}
	for _, e := range ends {
		if p.matches(full[:e]) {
			return true
		}
	}
	return false
}

// matches is a whole-text match of the glob over s, the iterative algorithm that returns to the last "*" on a mismatch: for these
// patterns taking each "*" as short as possible is safe, as Python's atomic groups do.
func (p Pattern) matches(s string) bool {
	text := []rune(s)
	ti, pi := 0, 0
	backP, backT := -1, 0
	for ti < len(text) {
		if pi < len(p.tokens) {
			switch t := p.tokens[pi]; {
			case t.kind == star:
				backP, backT = pi, ti
				pi++
				continue
			case p.one(t, text[ti]):
				ti++
				pi++
				continue
			}
		}
		if backP < 0 {
			return false
		}
		backT++
		ti, pi = backT, backP+1
	}
	for pi < len(p.tokens) && p.tokens[pi].kind == star {
		pi++
	}
	return pi == len(p.tokens)
}

// one reports whether token t matches the character c; under ignoreCase also when a character of c's case fold does, as Python's
// re.IGNORECASE folds a literal and a class.
func (p Pattern) one(t token, c rune) bool {
	switch t.kind {
	case anyChar:
		return true
	case literal:
		return t.r == c || p.ignoreCase && folds(c, func(f rune) bool { return f == t.r })
	case set:
		return (t.in(c) || p.ignoreCase && folds(c, t.in)) != t.negate
	}
	return false
}

// folds reports whether ok holds for a character of c's case fold other than c (K, k and the Kelvin sign K are one fold).
func folds(c rune, ok func(rune) bool) bool {
	for f := unicode.SimpleFold(c); f != c; f = unicode.SimpleFold(f) {
		if ok(f) {
			return true
		}
	}
	return false
}

func (t token) in(c rune) bool {
	for _, r := range t.runes {
		if r == c {
			return true
		}
	}
	for _, rg := range t.ranges {
		if rg[0] <= c && c <= rg[1] {
			return true
		}
	}
	return false
}
