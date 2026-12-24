package recipe

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// maxBrackets bounds the brackets open at once, as Python's tokenizer bounds them (200, "too many nested parentheses").
	maxBrackets = 200
	// maxLineTokens bounds the tokens of one logical line, so a reader holds at most one line of a few megabytes.
	maxLineTokens = 1 << 16
	// maxFStrings bounds f-strings nested in each other's fields, as Python's tokenizer bounds them (150).
	maxFStrings = 150
	// maxCharName bounds the name of a character in \N{…}: Unicode's longest is 88 bytes.
	maxCharName = 128
)

type tokKind uint8

const (
	tName tokKind = iota + 1
	tNumber
	tString
	tOp
)

// token is one of Python's tokens a fact can need: a name, a number, a string with its value, an operator or a bracket.
type token struct {
	kind tokKind
	text string // a name, a number as written, an operator
	str  pyString
}

// pyString is a string literal: its value where it has one.
type pyString struct {
	value    string
	bytes    bool
	computed bool // an f-string with a replacement field, or a t-string: a value only running the recipe gives
}

// logicalLine is one of Python's logical lines: its indentation in columns and its tokens, at least one. Blank lines and
// comments make none.
type logicalLine struct {
	indent int
	toks   []token
}

// lexer splits a module into logical lines of tokens as Python's tokenizer does: physical lines joined inside brackets and after a
// backslash, comments left out, strings of every form read with their prefixes, f-strings with their replacement fields. It hands each
// logical line to its reader as the line ends and reuses the line's tokens after.
type lexer struct {
	s      string
	i      int
	open   []byte // the brackets open
	fields int    // the f-strings open around the one read
	line   logicalLine
	each   func(logicalLine)
}

func syntax(line int, format string, a ...any) error {
	return fmt.Errorf("%w: line %d: %s", ErrSyntax, line, fmt.Sprintf(format, a...))
}

// lineAt is the physical line of an offset, for an error.
func (l *lexer) lineAt(i int) int { return strings.Count(l.s[:min(i, len(l.s))], "\n") + 1 }

// lex reads a module and hands each logical line to each, in order.
func lex(s string, each func(logicalLine)) error {
	l := &lexer{s: strings.TrimPrefix(s, "\ufeff"), each: each}
	start := true
	for l.i < len(l.s) {
		if start {
			indent, blank := l.indentation()
			if blank {
				continue
			}
			l.line = logicalLine{indent: indent, toks: l.line.toks[:0]}
		}
		var err error
		if start, err = l.next(); err != nil {
			return err
		}
		if start {
			l.end()
		}
	}
	if len(l.open) > 0 {
		return syntax(l.lineAt(l.i), "a bracket %q is not closed", string(l.open[len(l.open)-1]))
	}
	if !start {
		l.end()
	}
	return nil
}

// end hands the logical line that ended to the reader, one without a token (a backslash before an empty line) to nobody.
func (l *lexer) end() {
	if len(l.line.toks) > 0 {
		l.each(l.line)
	}
}

// indentation reads the indentation of a physical line, tabs to the next multiple of eight as Python counts them; blank is true for
// a line of nothing but white space and a comment, which it reads to its end.
func (l *lexer) indentation() (int, bool) {
	col := 0
	for ; l.i < len(l.s); l.i++ {
		switch l.s[l.i] {
		case ' ':
			col++
		case '\t':
			col = (col/8 + 1) * 8
		case '\f':
			col = 0
		default:
			c := l.s[l.i]
			if c != '#' && c != '\n' && c != '\r' {
				return col, false
			}
			l.skipLine()
			return 0, true
		}
	}
	return 0, true
}

// skipLine reads to the end of the physical line, its newline included.
func (l *lexer) skipLine() {
	for l.i < len(l.s) && l.s[l.i] != '\n' && l.s[l.i] != '\r' {
		l.i++
	}
	l.newline()
}

// newline reads a newline: \n, \r\n or \r.
func (l *lexer) newline() {
	if strings.HasPrefix(l.s[l.i:], "\r\n") {
		l.i += 2
	} else if l.i < len(l.s) {
		l.i++
	}
}

func (l *lexer) emit(t token) error {
	if len(l.line.toks) >= maxLineTokens {
		return fmt.Errorf("%w: line %d: a statement of more than %d tokens", ErrTooLarge, l.lineAt(l.i), maxLineTokens)
	}
	l.line.toks = append(l.line.toks, t)
	return nil
}

// next reads one token, or white space, a comment, a continuation or a newline; start is true after the newline that ends a logical
// line.
func (l *lexer) next() (bool, error) {
	c := l.s[l.i]
	switch {
	case c == ' ' || c == '\t' || c == '\f':
		l.i++
	case c == '#':
		for l.i < len(l.s) && l.s[l.i] != '\n' && l.s[l.i] != '\r' {
			l.i++
		}
	case c == '\n' || c == '\r':
		l.newline()
		return len(l.open) == 0, nil
	case c == '\\':
		l.i++
		if l.i >= len(l.s) || l.s[l.i] != '\n' && l.s[l.i] != '\r' {
			return false, syntax(l.lineAt(l.i), "a backslash outside a string is not at a line's end")
		}
		l.newline()
	case c == '\'' || c == '"':
		str, err := l.scanString("")
		if err != nil {
			return false, err
		}
		return false, l.emit(token{kind: tString, str: str})
	case c >= '0' && c <= '9' || c == '.' && l.i+1 < len(l.s) && l.s[l.i+1] >= '0' && l.s[l.i+1] <= '9':
		return false, l.emit(token{kind: tNumber, text: l.number()})
	case nameStart(l.s[l.i:]):
		name := l.name()
		if l.i < len(l.s) && (l.s[l.i] == '\'' || l.s[l.i] == '"') && stringPrefix(name) {
			str, err := l.scanString(name)
			if err != nil {
				return false, err
			}
			return false, l.emit(token{kind: tString, str: str})
		}
		return false, l.emit(token{kind: tName, text: name})
	default:
		return false, l.operator()
	}
	return false, nil
}

// opening is the bracket a closing one closes.
func opening(c byte) byte {
	switch c {
	case ')':
		return '('
	case ']':
		return '['
	}
	return '{'
}

func (l *lexer) operator() error {
	for _, op := range [...]string{
		"**=", "//=", ">>=", "<<=", "...", "!=", "%=", "&=", "**", "*=", "+=", "-=", "->", "//", "/=", ":=",
		"<<", "<=", "==", ">=", ">>", "@=", "^=", "|=",
	} {
		if strings.HasPrefix(l.s[l.i:], op) {
			l.i += len(op)
			return l.emit(token{kind: tOp, text: op})
		}
	}
	c := l.s[l.i]
	switch c {
	case '(', '[', '{':
		if len(l.open) >= maxBrackets {
			return syntax(l.lineAt(l.i), "more than %d brackets are open", maxBrackets)
		}
		l.open = append(l.open, c)
	case ')', ']', '}':
		if len(l.open) == 0 || l.open[len(l.open)-1] != opening(c) {
			return syntax(l.lineAt(l.i), "the bracket %q closes none that is open", string(c))
		}
		l.open = l.open[:len(l.open)-1]
	}
	_, n := utf8.DecodeRuneInString(l.s[l.i:])
	l.i += n
	return l.emit(token{kind: tOp, text: l.s[l.i-n : l.i]})
}

// number reads a number as written: digits, letters of a base, a fraction or an exponent, underscores, a sign after an exponent.
func (l *lexer) number() string {
	start := l.i
	hex := l.i+1 < len(l.s) && l.s[l.i] == '0' && (l.s[l.i+1] == 'x' || l.s[l.i+1] == 'X')
	for l.i < len(l.s) {
		c := l.s[l.i]
		switch {
		case c >= '0' && c <= '9', c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c == '_', c == '.':
			l.i++
		case (c == '+' || c == '-') && !hex && (l.s[l.i-1] == 'e' || l.s[l.i-1] == 'E'):
			l.i++
		default:
			return l.s[start:l.i]
		}
	}
	return l.s[start:l.i]
}

func nameStart(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return r == '_' || unicode.IsLetter(r)
}

func (l *lexer) name() string {
	start := l.i
	for l.i < len(l.s) {
		r, n := utf8.DecodeRuneInString(l.s[l.i:])
		if r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.Is(unicode.Mn, r) && !unicode.Is(unicode.Mc, r) {
			break
		}
		l.i += n
	}
	return l.s[start:l.i]
}

// stringPrefix reports whether a name standing before a quote is a string's prefix: r, u, b, f, t and their pairs br, fr, tr.
func stringPrefix(name string) bool {
	switch strings.ToLower(name) {
	case "r", "u", "b", "f", "t", "br", "rb", "fr", "rf", "tr", "rt":
		return true
	}
	return false
}

// scanString reads a string literal at its opening quote, with the prefix read before it.
func (l *lexer) scanString(prefix string) (pyString, error) {
	p := strings.ToLower(prefix)
	raw, formatted := strings.Contains(p, "r"), strings.ContainsAny(p, "ft")
	str := pyString{bytes: strings.Contains(p, "b"), computed: strings.Contains(p, "t")}
	first, q := l.i, l.s[l.i]
	quote := string(q)
	if strings.HasPrefix(l.s[l.i:], strings.Repeat(quote, 3)) {
		quote = strings.Repeat(quote, 3)
	}
	l.i += len(quote)
	var b strings.Builder
	for {
		if l.i >= len(l.s) {
			return pyString{}, syntax(l.lineAt(first), "a string is not closed")
		}
		c := l.s[l.i]
		switch {
		case strings.HasPrefix(l.s[l.i:], quote):
			l.i += len(quote)
			str.value = b.String()
			return str, nil
		case c == '\\':
			if l.i+1 >= len(l.s) {
				return pyString{}, syntax(l.lineAt(first), "a string is not closed")
			}
			if formatted && (l.s[l.i+1] == '{' || l.s[l.i+1] == '}') {
				b.WriteByte('\\') // a backslash does not escape an f-string's brace
				l.i++
				continue
			}
			if raw {
				_, n := utf8.DecodeRuneInString(l.s[l.i+1:])
				b.WriteString(l.s[l.i : l.i+1+n])
				l.i += 1 + n
				continue
			}
			l.escape(&b, &str)
		case (c == '\n' || c == '\r') && len(quote) == 1:
			return pyString{}, syntax(l.lineAt(first), "a string is not closed on its line")
		case formatted && (c == '{' || c == '}') && l.i+1 < len(l.s) && l.s[l.i+1] == c:
			b.WriteByte(c)
			l.i += 2
		case formatted && c == '{':
			str.computed = true
			if err := l.field(len(quote) == 3); err != nil {
				return pyString{}, err
			}
		case formatted && c == '}':
			return pyString{}, syntax(l.lineAt(l.i), "a single '}' in an f-string")
		default:
			b.WriteByte(c)
			l.i++
		}
	}
}

// field reads an f-string's replacement field at its "{" to its "}": the expression with its brackets and strings (in which Python 3.12
// allows the f-string's own quote), a conversion, and a format specification with its nested fields.
func (l *lexer) field(triple bool) error {
	first := l.i
	if l.fields >= maxFStrings {
		return syntax(l.lineAt(first), "more than %d f-strings are nested", maxFStrings)
	}
	l.fields++
	defer func() { l.fields-- }()
	l.i++
	depth := 0
	for l.i < len(l.s) {
		c := l.s[l.i]
		switch {
		case c == '\'' || c == '"':
			if _, err := l.scanString(""); err != nil {
				return err
			}
		case nameStart(l.s[l.i:]):
			name := l.name()
			if l.i < len(l.s) && (l.s[l.i] == '\'' || l.s[l.i] == '"') && stringPrefix(name) {
				if _, err := l.scanString(name); err != nil {
					return err
				}
			}
		case c == '(' || c == '[' || c == '{':
			depth++
			l.i++
		case c == ')' || c == ']':
			depth--
			l.i++
		case c == '}' && depth == 0:
			l.i++
			return nil
		case c == '}':
			depth--
			l.i++
		case c == ':' && depth == 0:
			l.i++
			return l.spec(triple)
		default:
			l.i++
		}
	}
	return syntax(l.lineAt(first), "an f-string's field is not closed")
}

// spec reads a replacement field's format specification to the field's "}": text, and fields nested in it.
func (l *lexer) spec(triple bool) error {
	first := l.i
	for l.i < len(l.s) {
		switch c := l.s[l.i]; {
		case c == '}':
			l.i++
			return nil
		case c == '{':
			if err := l.field(triple); err != nil {
				return err
			}
		case (c == '\n' || c == '\r') && !triple:
			return syntax(l.lineAt(first), "an f-string's format specification is not closed on its line")
		default:
			l.i++
		}
	}
	return syntax(l.lineAt(first), "an f-string's field is not closed")
}

// simpleEscape is what an escape of one character after the backslash stands for, "" for none.
func simpleEscape(c byte) string {
	switch c {
	case '\\', '\'', '"':
		return string(c)
	case 'a':
		return "\a"
	case 'b':
		return "\b"
	case 'f':
		return "\f"
	case 'n':
		return "\n"
	case 'r':
		return "\r"
	case 't':
		return "\t"
	case 'v':
		return "\v"
	}
	return ""
}

// hexDigits is the number of hexadecimal digits of the escapes \x, \u and \U.
func hexDigits(c byte) int {
	switch c {
	case 'x':
		return 2
	case 'u':
		return 4
	}
	return 8
}

// escape reads an escape sequence of a string that is not raw at its backslash, as Python reads it; an escape Python does not know
// stays as written. A named character (\N{…}) needs Unicode's table of names, which the reader does not carry: the string's value is
// unknown, as a computed one.
func (l *lexer) escape(b *strings.Builder, str *pyString) {
	c, bytes := l.s[l.i+1], str.bytes
	switch {
	case c == 'N' && !bytes && strings.HasPrefix(l.s[l.i+2:], "{"):
		end := strings.IndexAny(l.s[l.i+2:min(l.i+2+maxCharName, len(l.s))], "}\n\r\"'")
		if end < 0 || l.s[l.i+2+end] != '}' {
			b.WriteString(l.s[l.i : l.i+2])
			l.i += 2
			return
		}
		str.computed = true
		l.i += 3 + end
	case c == '\n':
		l.i += 2
	case c == '\r':
		l.i++
		l.newline()
	case simpleEscape(c) != "":
		b.WriteString(simpleEscape(c))
		l.i += 2
	case c >= '0' && c <= '7':
		end := l.i + 1
		for end < len(l.s) && end < l.i+4 && l.s[end] >= '0' && l.s[end] <= '7' {
			end++
		}
		n, _ := strconv.ParseUint(l.s[l.i+1:end], 8, 32)
		l.code(b, n, bytes)
		l.i = end
	case c == 'x' || !bytes && (c == 'u' || c == 'U'):
		end := l.i + 2 + hexDigits(c)
		n, err := strconv.ParseUint(l.s[l.i+2:min(end, len(l.s))], 16, 32)
		if end > len(l.s) || err != nil {
			b.WriteString(l.s[l.i : l.i+2])
			l.i += 2
			return
		}
		l.code(b, n, bytes)
		l.i = end
	default:
		_, n := utf8.DecodeRuneInString(l.s[l.i+1:])
		b.WriteString(l.s[l.i : l.i+1+n])
		l.i += 1 + n
	}
}

// code writes a character given by its code: a byte of a bytes literal, a rune of a string.
func (l *lexer) code(b *strings.Builder, n uint64, bytes bool) {
	if bytes || n < utf8.RuneSelf {
		b.WriteByte(byte(n)) //nolint:gosec // G115: an octal escape is at most 0o777; a bytes literal keeps its low byte as Python refuses more
		return
	}
	b.WriteRune(rune(n)) //nolint:gosec // G115: at most eight hexadecimal digits
}
