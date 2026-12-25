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
)

type token struct {
	kind tokenKind
	r    rune
	in   ascii // a set's characters
}

// ascii is a set of ASCII characters, a bit each, so that asking for one costs the same whatever text the set was written as. No other
// character is in one: the matcher sees the text of a [Ref] alone, which [New] admits in ASCII only.
type ascii [2]uint64

func (a *ascii) has(c rune) bool { return c <= unicode.MaxASCII && a[c>>6]>>(c&63)&1 != 0 }

// add adds the ASCII characters from lo to hi.
func (a *ascii) add(lo, hi rune) {
	for w := range a {
		first := rune(w) << 6
		if from, to := max(lo, first), min(hi, first+63); from <= to {
			a[w] |= ^uint64(0) >> (63 - (to - from)) << (from - first)
		}
	}
}

// foldsToASCII is, for each letter from a to z, the character beyond ASCII of its case fold, 0 for none (the Kelvin sign for k).
var foldsToASCII = func() (beyond ['z' - 'a' + 1]rune) {
	for i := range beyond {
		c := 'a' + rune(i)
		for f := unicode.SimpleFold(c); f != c; f = unicode.SimpleFold(f) {
			if f > unicode.MaxASCII {
				beyond[i] = f
			}
		}
	}
	return beyond
}()

// IgnoreCase reads the search's parameter ignorecase as the reference server does: only "false", in any case, turns the fold off; no
// parameter is true.
func IgnoreCase(value string, given bool) bool { return !given || !strings.EqualFold(value, "false") }

// CompilePattern translates q. An empty q matches every reference, as the reference server answers every recipe for no pattern.
func CompilePattern(q string, ignoreCase bool) Pattern {
	p := Pattern{all: q == "", ignoreCase: ignoreCase}
	rs := []rune(q)
	last := len(rs) - 1
	for last >= 0 && rs[last] != ']' {
		last--
	}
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
			t, i = bracket(rs, i, last, ignoreCase)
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
// characters stand for themselves, but for the hyphens between two characters, which make ranges. last is the index of the last "]" of
// rs, -1 for none, so that a text of many "[" is not read to its end for each. It returns the token and the index after it.
func bracket(rs []rune, i, last int, ignoreCase bool) (token, int) {
	j, hyphen := i, i+1 // the set's end; where the next range's hyphen may stand
	if j < len(rs) && rs[j] == '!' {
		j, hyphen = j+1, hyphen+1
	}
	if j < len(rs) && rs[j] == ']' {
		j++
	}
	if j > last {
		return token{kind: literal, r: '['}, i
	}
	for rs[j] != ']' {
		j++
	}
	c := class{ignoreCase: ignoreCase}
	for {
		hyphen = indexRune(rs, '-', hyphen, j-1) // the set's last character makes no range
		if hyphen < 0 {
			break
		}
		c.chars(rs[i : hyphen-1])
		c.span(rs[hyphen-1], rs[hyphen+1])
		i = hyphen + 2
		hyphen += 3
	}
	c.chars(rs[i:j])
	return token{kind: set, in: c.table()}, j + 1
}

// class gathers the characters and ranges of a set in their order.
type class struct {
	in                        ascii
	begun, negate, ignoreCase bool
}

func (c *class) chars(rs []rune) {
	for _, r := range rs {
		if !c.leads(r) {
			c.add(r, r)
		}
	}
}

// span adds the range from lo to hi. One whose start is after its end is dropped, as fnmatch drops it with its hyphen; one that starts
// with the "!" that leads what is left is no range but the negation, the hyphen and hi.
func (c *class) span(lo, hi rune) {
	switch {
	case lo > hi:
	case c.leads(lo):
		c.add('-', '-')
		c.add(hi, hi)
	default:
		c.add(lo, hi)
	}
}

// leads reports whether r is the first of what the class holds and a "!", which negates it.
func (c *class) leads(r rune) bool {
	first := !c.begun
	c.begun = true
	if first && r == '!' {
		c.negate = true
		return true
	}
	return false
}

func (c *class) add(lo, hi rune) {
	c.in.add(lo, hi)
	if !c.ignoreCase {
		return
	}
	for i, f := range foldsToASCII {
		if letter := 'a' + rune(i); f != 0 && lo <= f && f <= hi {
			c.in.add(letter, letter)
		}
	}
}

// table is the set of the characters the class matches: an empty class matches none, "!" alone any.
func (c *class) table() ascii {
	in := c.in
	if c.ignoreCase {
		for r := 'a'; r <= 'z'; r++ {
			if up := unicode.ToUpper(r); c.in.has(r) || c.in.has(up) {
				in.add(r, r)
				in.add(up, up)
			}
		}
	}
	if c.negate {
		in[0], in[1] = ^in[0], ^in[1]
	}
	return in
}

// indexRune is str.find(r, from, to) over runes.
func indexRune(rs []rune, r rune, from, to int) int {
	for k := from; k < to; k++ {
		if rs[k] == r {
			return k
		}
	}
	return -1
}

// Names is the range of names, from from up to but without to, that holds the name of every reference the pattern matches; from equals to
// when it matches none. A reference the pattern matches starts with the characters before its first wildcard, so a pattern that names the
// whole name, as zlib and zlib/* do, gives that name alone.
func (p Pattern) Names() (from, to string) {
	if p.never {
		return "", ""
	}
	var lead strings.Builder
	for _, t := range p.tokens {
		// A character beyond ASCII may stand for a letter of a name by its case fold.
		if t.kind != literal || t.r >= unicode.MaxASCII {
			return lead.String(), lead.String() + "\x7f"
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
	if p.all {
		return "", "\x7f"
	}
	return lead.String(), lead.String() + "\x01"
}

// NameWords are the runs of a name's characters the pattern spells before its first "/", in lower case: what a search for it tells a
// remote's upstream of a recipe's name (R-CUR-002). A pattern that names the whole name, as zlib/* does, has that name alone.
func (p Pattern) NameWords() []string {
	var out []string
	var run strings.Builder
	end := func() {
		if run.Len() > 0 {
			out = append(out, run.String())
			run.Reset()
		}
	}
	for _, t := range p.tokens {
		if t.kind == literal && t.r == '/' {
			break
		}
		if c := unicode.ToLower(t.r); t.kind == literal && nameChar(c) {
			run.WriteRune(c)
			continue
		}
		end()
	}
	end()
	return out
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
		return t.r == c || p.ignoreCase && folds(c, t.r)
	case set:
		return t.in.has(c)
	}
	return false
}

// folds reports whether r is a character of c's case fold other than c (K, k and the Kelvin sign K are one fold).
func folds(c, r rune) bool {
	for f := unicode.SimpleFold(c); f != c; f = unicode.SimpleFold(f) {
		if f == r {
			return true
		}
	}
	return false
}
