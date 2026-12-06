package properties

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
)

// HeaderName is the request header that carries a deploy's properties (R-STOR-009).
const HeaderName = "Quader-Properties"

// ParseHeader reads the field lines of the header Quader-Properties (R-STOR-009): a structured-field dictionary (RFC 8941 § 3.2) whose
// members are the properties, each a string or an inner list of strings (`ci.run="8812", targets=("linux" "darwin")`). A value is an
// sf-string, or a display string of RFC 9651 (`%"caf%c3%a9"`) for a value outside printable ASCII; an integer, a decimal or a token
// is taken as the text it is written as, so `build.number=17` is the value "17". A member key follows RFC 8941 (lower-case letters,
// digits, `_ - . *`, starting with a letter or `*`); a key with upper-case letters is written through the properties API or the
// matrix parameters. A key named twice takes its last value, as RFC 8941 says. Parameters, booleans, byte sequences and dates are
// refused, so is a key without a value. No field line is no properties: nil and no error. Every refusal is a 400 invalid_header that
// names the offending place; a key or a value against the rules of R-STOR-020 is refused alike.
func ParseHeader(lines []string) (Set, error) {
	if len(lines) == 0 {
		return nil, nil
	}
	p := &sfParser{s: strings.Join(lines, ", ")}
	set, err := p.dictionary()
	if err != nil {
		return nil, errs.E(errs.Invalid, errs.CodeInvalidHeader, "The header "+HeaderName+" is not a dictionary of properties: "+err.Error()+".")
	}
	for _, k := range set.Keys() {
		if why := CheckKey(k); why != "" {
			return nil, errs.E(errs.Invalid, errs.CodeInvalidHeader, fmt.Sprintf("The header %s names the key %q, which %s.", HeaderName, k, why))
		}
		for _, v := range set[k] {
			if why := CheckValue(v); why != "" {
				return nil, errs.E(errs.Invalid, errs.CodeInvalidHeader, fmt.Sprintf("The header %s gives the key %q a value that %s.", HeaderName, k, why))
			}
		}
	}
	return set, nil
}

// sfParser is the part of RFC 8941's parsing algorithm (§ 4.2) that a dictionary of string values needs, with RFC 9651's display
// strings.
type sfParser struct {
	s   string
	pos int
}

func (p *sfParser) eof() bool { return p.pos >= len(p.s) }

func (p *sfParser) peek() byte {
	if p.eof() {
		return 0
	}
	return p.s[p.pos]
}

func (p *sfParser) skipSP() {
	for !p.eof() && p.s[p.pos] == ' ' {
		p.pos++
	}
}

func (p *sfParser) skipOWS() {
	for !p.eof() && (p.s[p.pos] == ' ' || p.s[p.pos] == '\t') {
		p.pos++
	}
}

func (p *sfParser) fail(what string) error {
	return fmt.Errorf("%s at character %d", what, p.pos+1)
}

func (p *sfParser) dictionary() (Set, error) {
	out := Set{}
	p.skipSP()
	if p.eof() {
		return out, nil
	}
	for {
		key, err := p.key()
		if err != nil {
			return nil, err
		}
		if p.peek() != '=' {
			return nil, p.fail(fmt.Sprintf("the key %q has no value (a property is key=\"value\")", key))
		}
		p.pos++
		var values []string
		if p.peek() == '(' {
			values, err = p.innerList()
		} else {
			var v string
			v, err = p.item()
			values = []string{v}
		}
		if err != nil {
			return nil, err
		}
		if p.peek() == ';' {
			return nil, p.fail("a parameter (;) is no part of a property")
		}
		delete(out, key) // the last value of a key wins (RFC 8941 § 4.2.2)
		for _, v := range values {
			out.add(key, v)
		}
		if len(values) == 0 {
			out[key] = nil
		}
		p.skipOWS()
		if p.eof() {
			break
		}
		if p.peek() != ',' {
			return nil, p.fail("a member is not followed by a comma")
		}
		p.pos++
		p.skipOWS()
		if p.eof() {
			return nil, p.fail("the dictionary ends with a comma")
		}
	}
	for k, v := range out {
		if len(v) == 0 {
			return nil, fmt.Errorf("the key %q has an empty list; a property has at least one value", k)
		}
	}
	return out, nil
}

func (p *sfParser) key() (string, error) {
	c := p.peek()
	if (c < 'a' || c > 'z') && c != '*' {
		if c >= 'A' && c <= 'Z' {
			return "", p.fail("a key has an upper-case letter (the header's keys are lower case; write such a key through the API or the matrix parameters)")
		}
		return "", p.fail("a key does not start with a lower-case letter or *")
	}
	start := p.pos
	for !p.eof() {
		c := p.s[p.pos]
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' || c == '-' || c == '.' || c == '*' {
			p.pos++
			continue
		}
		if c >= 'A' && c <= 'Z' {
			return "", p.fail("a key has an upper-case letter (the header's keys are lower case; write such a key through the API or the matrix parameters)")
		}
		break
	}
	return p.s[start:p.pos], nil
}

func (p *sfParser) innerList() ([]string, error) {
	p.pos++ // (
	var out []string
	for {
		p.skipSP()
		if p.eof() {
			return nil, p.fail("an inner list is not closed")
		}
		if p.peek() == ')' {
			p.pos++
			return out, nil
		}
		v, err := p.item()
		if err != nil {
			return nil, err
		}
		if p.peek() == ';' {
			return nil, p.fail("a parameter (;) is no part of a property")
		}
		out = append(out, v)
		if c := p.peek(); c != ' ' && c != ')' {
			return nil, p.fail("the items of an inner list are not separated by a space")
		}
	}
}

// item reads a bare item as the text of a property value.
func (p *sfParser) item() (string, error) {
	switch c := p.peek(); {
	case c == '"':
		return p.str()
	case c == '%':
		return p.displayString()
	case c == '-' || (c >= '0' && c <= '9'):
		return p.number()
	case (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '*':
		return p.token(), nil
	case c == '?':
		return "", p.fail("a boolean is no property value; quote it")
	case c == ':':
		return "", p.fail("a byte sequence is no property value")
	case c == '@':
		return "", p.fail("a date is no property value; quote it")
	}
	return "", p.fail("a value is not a string")
}

func (p *sfParser) str() (string, error) {
	p.pos++ // "
	var b strings.Builder
	for !p.eof() {
		c := p.s[p.pos]
		p.pos++
		switch {
		case c == '\\':
			if p.eof() || (p.s[p.pos] != '"' && p.s[p.pos] != '\\') {
				return "", p.fail("a string has an escape other than \\\" or \\\\")
			}
			b.WriteByte(p.s[p.pos])
			p.pos++
		case c == '"':
			return b.String(), nil
		case c < 0x20 || c > 0x7e:
			return "", p.fail("a string holds a character outside printable ASCII (use a display string, %\"…\")")
		default:
			b.WriteByte(c)
		}
	}
	return "", p.fail("a string is not closed")
}

// displayString reads RFC 9651's %"…": printable ASCII with lower-case percent-encoded UTF-8.
func (p *sfParser) displayString() (string, error) {
	p.pos++ // %
	if p.peek() != '"' {
		return "", p.fail("a display string does not start with %\"")
	}
	p.pos++
	var b []byte
	for !p.eof() {
		c := p.s[p.pos]
		p.pos++
		switch {
		case c == '%':
			if p.pos+2 > len(p.s) {
				return "", p.fail("a display string ends inside a percent-encoding")
			}
			h, ok1 := lowerHex(p.s[p.pos])
			l, ok2 := lowerHex(p.s[p.pos+1])
			if !ok1 || !ok2 {
				return "", p.fail("a display string has a percent-encoding that is not two lower-case hex digits")
			}
			b = append(b, h<<4|l)
			p.pos += 2
		case c == '"':
			if !utf8.Valid(b) {
				return "", p.fail("a display string is not valid UTF-8")
			}
			return string(b), nil
		case c < 0x20 || c > 0x7e:
			return "", p.fail("a display string holds a character outside printable ASCII")
		default:
			b = append(b, c)
		}
	}
	return "", p.fail("a display string is not closed")
}

func lowerHex(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	}
	return 0, false
}

// number reads an sf-integer or an sf-decimal and returns it as written.
func (p *sfParser) number() (string, error) {
	start := p.pos
	if p.peek() == '-' {
		p.pos++
	}
	digits, dot := 0, false
	for !p.eof() {
		c := p.s[p.pos]
		switch {
		case c >= '0' && c <= '9':
			digits++
			p.pos++
			continue
		case c == '.' && !dot && digits > 0:
			dot = true
			p.pos++
			continue
		}
		break
	}
	text := p.s[start:p.pos]
	if digits == 0 || strings.HasSuffix(text, ".") || (!dot && digits > 15) || (dot && digits > 15) {
		return "", p.fail("a number is not an RFC 8941 integer or decimal (quote the value)")
	}
	return text, nil
}

// token reads an sf-token as written.
func (p *sfParser) token() string {
	start := p.pos
	for !p.eof() {
		c := p.s[p.pos]
		if c > 0x20 && c < 0x7f && !strings.ContainsRune(`"(),;<=>?@[\]{}`, rune(c)) {
			p.pos++
			continue
		}
		break
	}
	return p.s[start:p.pos]
}
