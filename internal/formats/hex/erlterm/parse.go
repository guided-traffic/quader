package erlterm

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/formats/hex/etf"
)

// parser reads the terms erl_parse:parse_term/1 makes of safe_erl_term's tokens:
//
//	term    = atom | integer | sign integer | string+ | list | tuple | map | binary
//	list    = "[" [term {"," term}] "]"
//	tuple   = "{" [term {"," term}] "}"
//	map     = "#" "{" [term "=>" term {"," term "=>" term}] "}"
//	binary  = "<<" [segment {"," segment}] ">>"
//	segment = (string+ | integer | sign integer) ["/" "utf8"]
//	sign    = "-" | "+"
//
// Strings written side by side are one string, as erl_parse joins them.
type parser struct {
	lex  lexer
	tok  token // the token to read next, while have
	have bool
	err  error // the lexer's: there is no token to read, and every fault is this one
	lim  Limits
}

func newParser(l lexer, lim Limits) *parser {
	p := &parser{lex: l, lim: lim}
	p.next()
	return p
}

func (p *parser) next() { p.tok, p.have, p.err = p.lex.next() }

func (p *parser) done() bool { return !p.have }

func (p *parser) peek() (token, bool) { return p.tok, p.have }

func (p *parser) fail(format string, a ...any) error {
	if p.err != nil {
		return p.err
	}
	where := "at the end"
	if t, ok := p.peek(); ok {
		where = fmt.Sprintf("at %d", t.pos)
	}
	return fmt.Errorf("%w: %s %s", ErrSyntax, fmt.Sprintf(format, a...), where)
}

func (p *parser) expect(k tokKind) error {
	if t, ok := p.peek(); ok && t.kind == k {
		p.next()
		return nil
	}
	if k == tokDot {
		return p.fail("a term not ended by a dot")
	}
	return p.fail("an unexpected token")
}

func (p *parser) punct(s string) bool {
	if t, ok := p.peek(); ok && t.is(s) {
		p.next()
		return true
	}
	return false
}

func (p *parser) term(depth int) (etf.Term, error) {
	t, ok := p.peek()
	if !ok {
		return nil, p.fail("no term")
	}
	switch {
	case t.kind == tokAtom:
		p.next()
		return etf.Atom(t.text), nil
	case t.kind == tokString:
		return etf.List(intList(p.strings())), nil
	case t.kind == tokInteger, t.is("-"), t.is("+"):
		return p.integer()
	case t.is("<<"):
		p.next()
		return p.binary()
	case t.is("["), t.is("{"), t.is("#"):
		if depth > p.lim.MaxDepth {
			return nil, fmt.Errorf("%w: deeper than %d at %d", ErrTooDeep, p.lim.MaxDepth, t.pos)
		}
		return p.container(depth)
	}
	return nil, p.fail("no term")
}

// strings reads one or more strings written side by side.
func (p *parser) strings() []rune {
	var s []rune
	for t, ok := p.peek(); ok && t.kind == tokString; t, ok = p.peek() {
		s = append(s, t.str...)
		p.next()
	}
	return s
}

func intList(s []rune) []etf.Term {
	l := make([]etf.Term, len(s))
	for i, c := range s {
		l[i] = int64(c)
	}
	return l
}

// integer reads an integer with at most one sign; erl_parse makes no term of two.
func (p *parser) integer() (int64, error) {
	neg := false
	if p.punct("-") {
		neg = true
	} else {
		p.punct("+")
	}
	t, ok := p.peek()
	if !ok || t.kind != tokInteger {
		return 0, p.fail("a sign without an integer")
	}
	p.next()
	switch {
	case t.big && neg && strings.TrimLeft(t.text, "0") == "9223372036854775808":
		return math.MinInt64, nil
	case t.big:
		return 0, fmt.Errorf("%w: an integer outside int64 at %d", ErrUnsupported, t.pos)
	case neg:
		return -t.num, nil
	}
	return t.num, nil
}

func (p *parser) container(depth int) (etf.Term, error) {
	open := p.tok
	p.next()
	if open.is("#") && !p.punct("{") {
		return nil, p.fail("a # without a map")
	}
	closer := "}"
	if open.is("[") {
		closer = "]"
	}
	var elems []etf.Term
	var pairs etf.Map
	for first := true; !p.punct(closer); first = false {
		if !first && !p.punct(",") {
			return nil, p.fail("an unexpected token")
		}
		e, err := p.term(depth + 1)
		if err != nil {
			return nil, err
		}
		if !open.is("#") {
			elems = append(elems, e)
			continue
		}
		if !p.punct("=>") {
			return nil, p.fail("a map key without =>")
		}
		v, err := p.term(depth + 1)
		if err != nil {
			return nil, err
		}
		pairs = append(pairs, etf.Pair{Key: e, Value: v})
	}
	switch {
	case open.is("["):
		return etf.List(nonNil(elems)), nil
	case open.is("{"):
		return etf.Tuple(nonNil(elems)), nil
	}
	return mapOf(pairs)
}

func nonNil(l []etf.Term) []etf.Term {
	if l == nil {
		return []etf.Term{}
	}
	return l
}

// mapOf refuses a key written twice, which erl_parse would read as its last value.
func mapOf(pairs etf.Map) (etf.Term, error) {
	if _, err := etf.Encode(pairs); err != nil {
		return nil, fmt.Errorf("%w: a map with a key twice", ErrUnsupported)
	}
	if pairs == nil {
		return etf.Map{}, nil
	}
	return pairs, nil
}

// binary reads the segments of a binary after its <<. A segment without a type is one byte for each integer and each
// character, its low eight bits as Erlang truncates them; with /utf8 each is its UTF-8.
func (p *parser) binary() (etf.Term, error) {
	var b []byte
	for first := true; !p.punct(">>"); first = false {
		if !first && !p.punct(",") {
			return nil, p.fail("an unexpected token in a binary")
		}
		var values []int64
		if t, ok := p.peek(); ok && t.kind == tokString {
			for _, c := range p.strings() {
				values = append(values, int64(c))
			}
		} else {
			n, err := p.integer()
			if err != nil {
				return nil, err
			}
			values = []int64{n}
		}
		utf, err := p.segmentType()
		if err != nil {
			return nil, err
		}
		for _, v := range values {
			if !utf {
				b = append(b, byte(v)) //nolint:gosec // Erlang keeps a segment's low eight bits
				continue
			}
			if v < 0 || v > utf8.MaxRune || v >= 0xd800 && v <= 0xdfff {
				return nil, p.fail("a segment /utf8 of no character")
			}
			b = utf8.AppendRune(b, rune(v))
		}
	}
	return string(b), nil
}

// segmentType reads a segment's type: none, or utf8, the one Hex's writer uses.
func (p *parser) segmentType() (bool, error) {
	if !p.punct("/") {
		return false, nil
	}
	t, ok := p.peek()
	if !ok || t.kind != tokAtom {
		return false, p.fail("a / without a type")
	}
	p.next()
	if t.text != "utf8" {
		return false, fmt.Errorf("%w: the segment type %q at %d", ErrUnsupported, t.text, t.pos)
	}
	if next, ok := p.peek(); ok && next.is("-") {
		return false, fmt.Errorf("%w: a segment type list at %d", ErrUnsupported, next.pos)
	}
	return true, nil
}
