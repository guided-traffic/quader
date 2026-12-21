package erlterm

import (
	"fmt"
	"math"
)

// tokKind is a token of hex_core's lexer safe_erl_term.
type tokKind int

const (
	tokAtom    tokKind = iota // [a-z][A-Za-z0-9_@]* or a quoted atom
	tokString                 // "…", its escapes resolved
	tokInteger                // [0-9]+
	tokDot                    // .
	tokPunct                  // # [ ] { } , + - / << >> =>
)

type token struct {
	kind tokKind
	text string // an atom's text, an integer's digits, a punctuation's characters
	str  []rune // a string's characters
	num  int64  // an integer's value
	big  bool   // an integer outside int64
	pos  int    // the character the token starts at
}

func (t token) is(p string) bool { return t.kind == tokPunct && t.text == p }

// lex splits the characters into tokens as safe_erl_term does: the longest match of its rules at each position, whitespace (the
// characters 0 to 32) skipped. size is the file's size in bytes, which bounds the work of reading quoted text. No text reaches that
// bound, so it carries no key of errs (TestR_HEX_005_TheQuotedTextsBoundIsNeverReached): a scan that runs past its token's end would take
// the next quote of its kind that starts a token as the longer end, so each character is visited at most once for each of the two quotes.
func lex(src []rune, size int) ([]token, error) {
	l := lexer{src: src, budget: 4*size + 64}
	var toks []token
	for {
		t, ok, err := l.next()
		if err != nil {
			return nil, err
		}
		if !ok {
			return toks, nil
		}
		toks = append(toks, t)
	}
}

type lexer struct {
	src    []rune
	pos    int
	budget int // characters the scans of quoted text may still visit
}

func (l *lexer) at(i int) rune {
	if i < len(l.src) {
		return l.src[i]
	}
	return -1
}

func (l *lexer) next() (token, bool, error) {
	for l.pos < len(l.src) && l.src[l.pos] <= ' ' && l.src[l.pos] >= 0 {
		l.pos++
	}
	if l.pos >= len(l.src) {
		return token{}, false, nil
	}
	start, c := l.pos, l.src[l.pos]
	switch {
	case c >= 'a' && c <= 'z':
		l.pos++
		for atomChar(l.at(l.pos)) {
			l.pos++
		}
		if l.pos-start > maxAtomChars {
			return token{}, false, fmt.Errorf("%w: an atom of %d characters at %d, at most %d", ErrTooLarge, l.pos-start, start, maxAtomChars)
		}
		return token{kind: tokAtom, text: string(l.src[start:l.pos]), pos: start}, true, nil
	case c >= '0' && c <= '9':
		return l.integer(), true, nil
	case c == '\'' || c == '"':
		return l.quoted(c)
	case c == '.':
		l.pos++
		return token{kind: tokDot, pos: start}, true, nil
	case c == '#' || c == '[' || c == ']' || c == '{' || c == '}' || c == ',' || c == '+' || c == '-' || c == '/':
		l.pos++
		return token{kind: tokPunct, text: string(c), pos: start}, true, nil
	}
	if two := string([]rune{c, l.at(l.pos + 1)}); two == "<<" || two == ">>" || two == "=>" {
		l.pos += 2
		return token{kind: tokPunct, text: two, pos: start}, true, nil
	}
	return token{}, false, fmt.Errorf("%w: the character %q at %d", ErrSyntax, c, start)
}

func atomChar(c rune) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '@'
}

func (l *lexer) integer() token {
	t := token{kind: tokInteger, pos: l.pos}
	for ; l.at(l.pos) >= '0' && l.at(l.pos) <= '9'; l.pos++ {
		d := int64(l.src[l.pos] - '0')
		if t.num > (math.MaxInt64-d)/10 {
			t.big = true
		}
		if !t.big {
			t.num = t.num*10 + d
		}
	}
	t.text = string(l.src[t.pos:l.pos])
	return t
}

// quoted reads a quoted atom or a string. safe_erl_term's rule is '(\\\^.|\\.|\\\n|[^'\\])*' (and its kin for "): a backslash
// takes the next character, or with a caret the next two, and the token is the longest text the rule matches. Which reading of
// \^ wins can depend on a quote far ahead, so the scan follows every reading at once, as the lexer's automaton does.
func (l *lexer) quoted(q rune) (token, bool, error) {
	start := l.pos
	end := l.closing(q)
	if end < 0 {
		return token{}, false, fmt.Errorf("%w: the quote at %d is not closed", ErrSyntax, start)
	}
	if l.budget < 0 {
		return token{}, false, fmt.Errorf("%w: its quoted text takes too long to read", ErrTooLarge)
	}
	l.pos = end
	body := unescape(l.src[start+1 : end-1])
	if q == '"' {
		return token{kind: tokString, str: body, pos: start}, true, nil
	}
	if len(body) > maxAtomChars {
		return token{}, false, fmt.Errorf("%w: an atom of %d characters at %d, at most %d", ErrTooLarge, len(body), start, maxAtomChars)
	}
	return token{kind: tokAtom, text: string(body), pos: start}, true, nil
}

// closing returns the position after the closing quote of the longest match, or -1. live[j] says that the rule can be at the
// character start+1+j inside the quotes; only the three positions ahead of the scan can be live.
func (l *lexer) closing(q rune) int {
	end := -1
	var live [4]bool // live[k]: the position i+k is reachable
	live[0] = true
	for i := l.pos + 1; i < len(l.src); i++ {
		if !live[0] && !live[1] && !live[2] && !live[3] {
			break
		}
		l.budget--
		if live[0] {
			switch l.src[i] {
			case q:
				end = i + 1
			case '\\':
				if n := l.at(i + 1); n >= 0 {
					live[2] = true // \\. or \\\n
					if n == '^' && l.at(i+2) >= 0 && l.at(i+2) != '\n' {
						live[3] = true // \\\^.
					}
				}
			default:
				live[1] = true
			}
		}
		live = [4]bool{live[1], live[2], live[3], false}
	}
	return end
}

// unescape resolves the escapes of a quoted text as safe_erl_term's escape/1 does: three octal digits, a caret and a character
// (its low five bits), a character from 0 to 32 dropped, n r t v b f e s d as Erlang's, any other character itself.
func unescape(s []rune) []rune {
	out := make([]rune, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' {
			out = append(out, s[i])
			continue
		}
		i++
		if i >= len(s) {
			break
		}
		switch c := s[i]; {
		case i+2 < len(s) && octal(c) && octal(s[i+1]) && octal(s[i+2]):
			out = append(out, (c-'0')*64+(s[i+1]-'0')*8+(s[i+2]-'0'))
			i += 2
		case c == '^' && i+1 < len(s):
			out = append(out, s[i+1]&31)
			i++
		case c >= 0 && c <= ' ':
		default:
			out = append(out, escapeChar(c))
		}
	}
	return out
}

func octal(c rune) bool { return c >= '0' && c <= '7' }

func escapeChar(c rune) rune {
	switch c {
	case 'n':
		return '\n'
	case 'r':
		return '\r'
	case 't':
		return '\t'
	case 'v':
		return '\v'
	case 'b':
		return '\b'
	case 'f':
		return '\f'
	case 'e':
		return 0x1b
	case 's':
		return ' '
	case 'd':
		return 0x7f
	}
	return c
}
