package recipe

// vkind is the type of a literal value.
type vkind uint8

const (
	vStr vkind = iota + 1
	vBytes
	vNum
	vBool
	vNone
	vTuple
	vList
	vDict
	vSet
)

// value is a Python literal: a string, bytes, a number, True, False, None, or a tuple, list, dict or set of literals.
type value struct {
	kind  vkind
	s     string  // a string's value; a number as written; "True", "False" or "None"
	items []value // a tuple's, list's or set's items; a dict's values
	keys  []value // a dict's keys
}

// text is the value as Python's str() writes a scalar: a string itself, a number as written, True, False and None by name. ok is false
// for bytes and containers.
func (v value) text() (string, bool) {
	switch v.kind {
	case vStr, vNum, vBool, vNone:
		return v.s, true
	}
	return "", false
}

// strs is a string or a tuple, list or set of strings, as Conan reads license, topics, settings and the requirement attributes.
func (v value) strs() ([]string, bool) {
	if v.kind == vStr {
		return []string{v.s}, true
	}
	if v.kind != vTuple && v.kind != vList && v.kind != vSet {
		return nil, false
	}
	out := make([]string, 0, len(v.items))
	for _, it := range v.items {
		if it.kind != vStr {
			return nil, false
		}
		out = append(out, it.s)
	}
	return out, true
}

// literal reads tokens as one Python expression list that is a literal: ok is false for anything that is not, a name, a call, an
// operator, a computed string.
func literal(toks []token) (value, bool) {
	p := &parser{toks: toks}
	v, ok := p.list(len(toks))
	return v, ok && p.i == len(toks)
}

// parser reads a literal from tokens; the lexer bounds the brackets, so its recursion is bounded.
type parser struct {
	toks []token
	i    int
}

func (p *parser) peek(text string) bool {
	return p.i < len(p.toks) && p.toks[p.i].kind == tOp && p.toks[p.i].text == text
}

// items reads items separated by commas to the end index, a trailing comma allowed; comma reports whether one was written.
func (p *parser) items(end int) (items []value, comma bool, ok bool) {
	for p.i < end {
		v, ok := p.item()
		if !ok {
			return nil, false, false
		}
		items = append(items, v)
		if p.i == end {
			break
		}
		if !p.peek(",") {
			return nil, false, false
		}
		comma = true
		p.i++
	}
	return items, comma, p.i == end
}

// list reads an expression list to the end index: one item without a comma is that item, more (or a trailing comma) a tuple.
func (p *parser) list(end int) (value, bool) {
	items, comma, ok := p.items(end)
	if !ok || len(items) == 0 {
		return value{}, false
	}
	if len(items) == 1 && !comma {
		return items[0], true
	}
	return value{kind: vTuple, items: items}, true
}

// closing is the index of the bracket that closes the one at the parser's position, or -1.
func (p *parser) closing() int {
	depth := 0
	for j := p.i; j < len(p.toks); j++ {
		if p.toks[j].kind != tOp {
			continue
		}
		switch p.toks[j].text {
		case "(", "[", "{":
			depth++
		case ")", "]", "}":
			depth--
			if depth == 0 {
				return j
			}
		}
	}
	return -1
}

// item reads one literal: signs before a number, strings written side by side, a number, True, False, None, or a bracket.
func (p *parser) item() (value, bool) {
	signed, negative := false, false
	for p.peek("-") || p.peek("+") {
		signed, negative = true, negative != (p.toks[p.i].text == "-")
		p.i++
	}
	if p.i >= len(p.toks) {
		return value{}, false
	}
	t := p.toks[p.i]
	switch {
	case t.kind == tNumber:
		p.i++
		if negative {
			return value{kind: vNum, s: "-" + t.text}, true
		}
		return value{kind: vNum, s: t.text}, true
	case signed:
		return value{}, false
	case t.kind == tString:
		return p.strings()
	case t.kind == tName:
		p.i++
		switch t.text {
		case "True", "False":
			return value{kind: vBool, s: t.text}, true
		case "None":
			return value{kind: vNone, s: t.text}, true
		}
		return value{}, false
	}
	return p.bracket()
}

// bracket reads a parenthesized item or tuple, a list, a dict or a set to its closing bracket.
func (p *parser) bracket() (value, bool) {
	if !p.peek("(") && !p.peek("[") && !p.peek("{") {
		return value{}, false
	}
	end := p.closing()
	if end < 0 {
		return value{}, false
	}
	open := p.toks[p.i].text
	p.i++
	switch open {
	case "(":
		items, comma, ok := p.items(end)
		p.i = end + 1
		if !ok {
			return value{}, false
		}
		if len(items) == 1 && !comma {
			return items[0], true
		}
		return value{kind: vTuple, items: items}, true
	case "[":
		items, _, ok := p.items(end)
		p.i = end + 1
		return value{kind: vList, items: items}, ok
	case "{":
		v, ok := p.braces(end)
		p.i = end + 1
		return v, ok
	}
	return value{}, false
}

// braces reads a dict or a set to its closing brace at end.
func (p *parser) braces(end int) (value, bool) {
	if p.i == end {
		return value{kind: vDict}, true
	}
	first, ok := p.item()
	if !ok {
		return value{}, false
	}
	if !p.peek(":") {
		items := []value{first}
		if p.i < end {
			if !p.peek(",") {
				return value{}, false
			}
			p.i++
			rest, _, ok := p.items(end)
			if !ok {
				return value{}, false
			}
			items = append(items, rest...)
		}
		return value{kind: vSet, items: items}, true
	}
	d := value{kind: vDict}
	k := first
	for {
		p.i++ // the colon
		v, ok := p.item()
		if !ok {
			return value{}, false
		}
		d.keys, d.items = append(d.keys, k), append(d.items, v)
		if p.i == end {
			return d, true
		}
		if !p.peek(",") {
			return value{}, false
		}
		p.i++
		if p.i == end {
			return d, true
		}
		if k, ok = p.item(); !ok || !p.peek(":") {
			return value{}, false
		}
	}
}

// strings reads strings written side by side as Python joins them; a computed one, or bytes beside a string, makes no literal.
func (p *parser) strings() (value, bool) {
	first := p.toks[p.i].str
	v := value{kind: vStr}
	if first.bytes {
		v.kind = vBytes
	}
	// The strings are gathered and joined once: appending each to the value would copy it once per string, quadratic in a statement of
	// up to maxLineTokens strings.
	var joined []byte
	for p.i < len(p.toks) && p.toks[p.i].kind == tString {
		s := p.toks[p.i].str
		if s.computed || s.bytes != first.bytes {
			return value{}, false
		}
		joined = append(joined, s.value...)
		p.i++
	}
	v.s = string(joined)
	return v, true
}
