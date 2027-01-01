package odata

import (
	"strings"

	"github.com/guided-traffic/quader/internal/formats/nuget/id"
	"github.com/guided-traffic/quader/internal/formats/nuget/version"
)

// The parser's bounds (R-NUGET-042): a $filter of more bytes, or with more parentheses open at once, answers 400.
const (
	MaxFilterBytes = 4096
	MaxDepth       = 32
)

// Property is a property of a package a $filter may name (R-NUGET-042).
type Property uint8

// The properties a $filter may name.
const (
	PropID Property = iota + 1
	PropNormalizedVersion
	PropVersion
	PropIsLatestVersion
	PropIsAbsoluteLatestVersion
	PropIsPrerelease
	PropTitle
	PropDescription
	PropTags
)

var propertyNames = [...]string{
	PropID: "Id", PropNormalizedVersion: "NormalizedVersion", PropVersion: "Version", PropIsLatestVersion: "IsLatestVersion",
	PropIsAbsoluteLatestVersion: "IsAbsoluteLatestVersion", PropIsPrerelease: "IsPrerelease", PropTitle: "Title",
	PropDescription: "Description", PropTags: "Tags",
}

func (p Property) String() string { return propertyNames[p] }

func (p Property) boolean() bool {
	return p == PropIsLatestVersion || p == PropIsAbsoluteLatestVersion || p == PropIsPrerelease
}

func (p Property) versioned() bool { return p == PropNormalizedVersion || p == PropVersion }

func propertyOf(name string) (Property, bool) {
	for p := PropID; p <= PropTags; p++ {
		if propertyNames[p] == name {
			return p, true
		}
	}
	return 0, false
}

// Row is what a $filter is evaluated on: one version of a package, with the flags the request computed for it (the latest
// versions are those of the versions the request may see, R-NUGET-041).
type Row struct {
	ID      string
	Version version.Version
	// Title and Description are "" when the .nuspec has none, which a $filter reads as null.
	Title, Description string
	Tags               []string
	// IsLatestVersion and IsAbsoluteLatestVersion are the flags the entry writes.
	IsLatestVersion, IsAbsoluteLatestVersion bool
}

// text is the value of a string property and whether it is null. The version properties are the forms the entry writes.
func (r *Row) text(p Property) (string, bool) {
	switch p {
	case PropID:
		return r.ID, r.ID == ""
	case PropNormalizedVersion:
		return r.Version.Normalized(), false
	case PropVersion:
		return r.Version.FullNormalized(), false
	case PropTitle:
		return r.Title, r.Title == ""
	case PropDescription:
		return r.Description, r.Description == ""
	case PropTags:
		return strings.Join(r.Tags, " "), len(r.Tags) == 0
	}
	return "", true
}

func (r *Row) flag(p Property) bool {
	switch p {
	case PropIsLatestVersion:
		return r.IsLatestVersion
	case PropIsAbsoluteLatestVersion:
		return r.IsAbsoluteLatestVersion
	case PropIsPrerelease:
		return r.Version.IsPrerelease()
	}
	return false
}

// fold is the one case rule of a comparison: an ID compares by R-NUGET-003's rule, every other text by Unicode's lower case, so
// tolower() changes nothing and a client's casing never decides a match (the galleries compare without case as well).
func fold(p Property, s string) string {
	if p == PropID {
		return id.Lower(s)
	}
	return strings.ToLower(s)
}

// Op is a comparison operator of a $filter.
type Op uint8

// The comparison operators.
const (
	OpEq Op = iota + 1
	OpNe
	OpGe
	OpGt
	OpLe
	OpLt
)

var opNames = [...]string{OpEq: "eq", OpNe: "ne", OpGe: "ge", OpGt: "gt", OpLe: "le", OpLt: "lt"}

func (o Op) String() string { return opNames[o] }

func opOf(s string) (Op, bool) {
	for o := OpEq; o <= OpLt; o++ {
		if opNames[o] == s {
			return o, true
		}
	}
	return 0, false
}

func (o Op) holds(c int) bool {
	switch o {
	case OpEq:
		return c == 0
	case OpNe:
		return c != 0
	case OpGe:
		return c >= 0
	case OpGt:
		return c > 0
	case OpLe:
		return c <= 0
	case OpLt:
		return c < 0
	}
	return false
}

// Filter is a parsed $filter (R-NUGET-042): the predicate it means, evaluated on rows, never sent anywhere as the client wrote it.
type Filter struct {
	root node
}

// Match reports whether the row satisfies the filter. A nil Filter matches every row.
func (f *Filter) Match(r *Row) bool {
	if f == nil {
		return true
	}
	return f.root.match(r)
}

// String writes the filter anew in the syntax it was read in: the canonical text the parser reads back to the same filter.
func (f *Filter) String() string {
	if f == nil {
		return ""
	}
	var b strings.Builder
	f.root.write(&b, precOr)
	return b.String()
}

// ID is the package ID every matching row has, when the filter requires one (Id or tolower(Id) eq '<id>' in its conjunction of
// the outermost level), lower-cased by R-NUGET-003's rule; ok is false when the filter names none. A handler reads only that ID's
// rows then.
func (f *Filter) ID() (lowerID string, ok bool) {
	if f == nil {
		return "", false
	}
	return requiredID(f.root)
}

// OneVersion is the version every matching row has, when the filter requires one (NormalizedVersion or Version eq '<version>' in its
// conjunction of the outermost level) and asks for no latest flag: whether a version is the latest is decided over the others. ok is false
// for any other filter. A handler reads only that version then, and the filter still decides whether it matches.
func (f *Filter) OneVersion() (v version.Version, ok bool) {
	if f == nil || asksLatest(f.root) {
		return version.Version{}, false
	}
	return requiredVersion(f.root)
}

// Texts are the texts the filter compares a property with, in the order written: the string of every comparison and of every
// substringof, startswith and endswith. A remote asks the withheld-query rule about each before it sends the filter to its upstream
// (R-NUGET-045, R-NUGET-016).
func (f *Filter) Texts() []string {
	if f == nil {
		return nil
	}
	var out []string
	var walk func(n node)
	walk = func(n node) {
		switch x := n.(type) {
		case *logical:
			walk(x.left)
			walk(x.right)
		case *comparison:
			if x.lit.kind == litString {
				out = append(out, x.lit.text)
			}
		case *function:
			out = append(out, x.text)
		}
	}
	walk(f.root)
	return out
}

func requiredID(n node) (string, bool) {
	switch x := n.(type) {
	case *logical:
		if x.or {
			return "", false
		}
		if s, ok := requiredID(x.left); ok {
			return s, true
		}
		return requiredID(x.right)
	case *comparison:
		if x.prop == PropID && x.op == OpEq && x.lit.kind == litString {
			return fold(PropID, x.lit.text), true
		}
	}
	return "", false
}

func requiredVersion(n node) (version.Version, bool) {
	switch x := n.(type) {
	case *logical:
		if x.or {
			return version.Version{}, false
		}
		if v, ok := requiredVersion(x.left); ok {
			return v, true
		}
		return requiredVersion(x.right)
	case *comparison:
		if x.prop.versioned() && x.op == OpEq && x.lit.kind == litString {
			return x.lit.ver, true
		}
	}
	return version.Version{}, false
}

// asksLatest reports whether the filter names a latest flag anywhere.
func asksLatest(n node) bool {
	switch x := n.(type) {
	case *logical:
		return asksLatest(x.left) || asksLatest(x.right)
	case *comparison:
		return x.prop == PropIsLatestVersion || x.prop == PropIsAbsoluteLatestVersion
	}
	return false
}

// The precedence of the logical operators when a filter is written: and binds tighter than or.
const (
	precOr = iota
	precAnd
)

type node interface {
	match(r *Row) bool
	write(b *strings.Builder, prec int)
}

// logical is "<left> and <right>" or "<left> or <right>".
type logical struct {
	or          bool
	left, right node
}

func (x *logical) match(r *Row) bool {
	if x.or {
		return x.left.match(r) || x.right.match(r)
	}
	return x.left.match(r) && x.right.match(r)
}

func (x *logical) write(b *strings.Builder, prec int) {
	own, word := precAnd, " and "
	if x.or {
		own, word = precOr, " or "
	}
	if own < prec {
		b.WriteByte('(')
	}
	x.left.write(b, own)
	b.WriteString(word)
	// The right operand of the same operator is parenthesized: the parser reads a chain from the left, so writing
	// "a and (b and c)" keeps the tree it was read as.
	x.right.write(b, own+1)
	if own < prec {
		b.WriteByte(')')
	}
}

type litKind uint8

const (
	litString litKind = iota + 1
	litBool
	litNull
)

type literal struct {
	kind    litKind
	text    string
	boolean bool
	// ver is the parsed version of a string compared with a version property.
	ver version.Version
}

func (l literal) write(b *strings.Builder) {
	switch l.kind {
	case litString:
		b.WriteString(quote(l.text))
	case litBool:
		if l.boolean {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
	case litNull:
		b.WriteString("null")
	}
}

// operand writes a property, wrapped in tolower() when lower is set.
func writeOperand(b *strings.Builder, p Property, lower bool) {
	if lower {
		b.WriteString("tolower(")
		b.WriteString(p.String())
		b.WriteByte(')')
		return
	}
	b.WriteString(p.String())
}

// comparison is "<property> <op> <literal>", the property optionally in tolower(); a boolean property alone is a comparison
// with true that is written bare.
type comparison struct {
	prop  Property
	lower bool
	op    Op
	lit   literal
	bare  bool
}

func (x *comparison) match(r *Row) bool {
	if x.prop.boolean() {
		return x.op.holds(boolCompare(r.flag(x.prop), x.lit.boolean))
	}
	v, null := r.text(x.prop)
	if x.lit.kind == litNull {
		return (x.op == OpEq) == null
	}
	if null {
		// null against a value: unequal, and neither above nor below it (OData).
		return x.op == OpNe
	}
	if x.prop.versioned() {
		return x.op.holds(version.Compare(r.Version, x.lit.ver))
	}
	return x.op.holds(strings.Compare(fold(x.prop, v), fold(x.prop, x.lit.text)))
}

func boolCompare(a, b bool) int {
	if a == b {
		return 0
	}
	if a {
		return 1
	}
	return -1
}

func (x *comparison) write(b *strings.Builder, _ int) {
	writeOperand(b, x.prop, x.lower)
	if x.bare {
		return
	}
	b.WriteByte(' ')
	b.WriteString(x.op.String())
	b.WriteByte(' ')
	x.lit.write(b)
}

type fnName uint8

const (
	fnSubstringOf fnName = iota + 1
	fnStartsWith
	fnEndsWith
)

var fnNames = [...]string{fnSubstringOf: "substringof", fnStartsWith: "startswith", fnEndsWith: "endswith"}

func fnOf(s string) (fnName, bool) {
	for f := fnSubstringOf; f <= fnEndsWith; f++ {
		if fnNames[f] == s {
			return f, true
		}
	}
	return 0, false
}

// function is substringof('<text>', <operand>), startswith(<operand>, '<text>') or endswith(<operand>, '<text>'), alone or
// compared eq true or eq false.
type function struct {
	name     fnName
	prop     Property
	lower    bool
	text     string
	compared bool
	want     bool
}

func (x *function) match(r *Row) bool {
	v, null := r.text(x.prop)
	got := false
	if !null {
		v, t := fold(x.prop, v), fold(x.prop, x.text)
		switch x.name {
		case fnSubstringOf:
			if x.prop == PropTags {
				// The tags with a space before and after each, so that ' qdr ' finds the tag qdr (R-NUGET-042).
				v = " " + v + " "
			}
			got = strings.Contains(v, t)
		case fnStartsWith:
			got = strings.HasPrefix(v, t)
		case fnEndsWith:
			got = strings.HasSuffix(v, t)
		}
	}
	if x.compared {
		return got == x.want
	}
	return got
}

func (x *function) write(b *strings.Builder, _ int) {
	b.WriteString(fnNames[x.name])
	b.WriteByte('(')
	if x.name == fnSubstringOf {
		b.WriteString(quote(x.text))
		b.WriteString(",")
		writeOperand(b, x.prop, x.lower)
	} else {
		writeOperand(b, x.prop, x.lower)
		b.WriteString(",")
		b.WriteString(quote(x.text))
	}
	b.WriteByte(')')
	if x.compared {
		if x.want {
			b.WriteString(" eq true")
		} else {
			b.WriteString(" eq false")
		}
	}
}

// ParseFilter reads a $filter (R-NUGET-042): and, or and parentheses over comparisons eq, ne, ge, gt, le, lt of a property or
// tolower(<property>) with a string, a boolean or null; substringof, startswith and endswith, alone or compared eq true or eq
// false; a boolean property alone. Anything else, a text of more than [MaxFilterBytes] or more than [MaxDepth] parentheses open
// at once is a 400 nuget_v2_query_unsupported naming the part. An empty text is no filter (nil).
func ParseFilter(s string) (*Filter, error) {
	if len(s) > MaxFilterBytes {
		return nil, unsupported("$filter is longer than 4096 bytes")
	}
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}
	p := &parser{lex: lexer{src: s}}
	if err := p.advance(); err != nil {
		return nil, err
	}
	root, err := p.or(0)
	if err != nil {
		return nil, err
	}
	if p.tok.kind != tEOF {
		return nil, p.unexpected()
	}
	f := &Filter{root: root}
	// The bound holds for the text written anew as well (a next link, an upstream's query), which can be longer than the client's:
	// "Id eq'a'" is written "Id eq 'a'".
	if len(f.String()) > MaxFilterBytes {
		return nil, unsupported("$filter is longer than 4096 bytes")
	}
	return f, nil
}

type parser struct {
	lex lexer
	tok token
}

func (p *parser) advance() error {
	t, err := p.lex.next()
	if err != nil {
		return err
	}
	p.tok = t
	return nil
}

func (p *parser) unexpected() error {
	if p.tok.kind == tEOF {
		return unsupported("$filter ends where more is needed")
	}
	return unsupported("$filter: " + clip(p.tok.text) + " is not read at byte " + itoa(p.tok.pos))
}

// isWord reports whether the current token is the identifier w.
func (p *parser) isWord(w string) bool { return p.tok.kind == tIdent && p.tok.text == w }

func (p *parser) expect(k tokKind) error {
	if p.tok.kind != k {
		return p.unexpected()
	}
	return p.advance()
}

// open consumes a "(" and counts it against the depth bound.
func (p *parser) open(depth int) (int, error) {
	if depth+1 > MaxDepth {
		return depth, unsupported("$filter is nested deeper than 32 parentheses")
	}
	return depth + 1, p.expect(tLParen)
}

func (p *parser) or(depth int) (node, error) {
	left, err := p.and(depth)
	if err != nil {
		return nil, err
	}
	for p.isWord("or") {
		if err := p.advance(); err != nil {
			return nil, err
		}
		right, err := p.and(depth)
		if err != nil {
			return nil, err
		}
		left = &logical{or: true, left: left, right: right}
	}
	return left, nil
}

func (p *parser) and(depth int) (node, error) {
	left, err := p.unary(depth)
	if err != nil {
		return nil, err
	}
	for p.isWord("and") {
		if err := p.advance(); err != nil {
			return nil, err
		}
		right, err := p.unary(depth)
		if err != nil {
			return nil, err
		}
		left = &logical{left: left, right: right}
	}
	return left, nil
}

func (p *parser) unary(depth int) (node, error) {
	switch {
	case p.tok.kind == tLParen:
		d, err := p.open(depth)
		if err != nil {
			return nil, err
		}
		n, err := p.or(d)
		if err != nil {
			return nil, err
		}
		return n, p.expect(tRParen)
	case p.tok.kind != tIdent:
		return nil, p.unexpected()
	}
	word := p.tok.text
	if f, ok := fnOf(word); ok {
		return p.function(f, depth)
	}
	if word == "tolower" {
		prop, err := p.lowered(depth)
		if err != nil {
			return nil, err
		}
		return p.comparison(prop, true)
	}
	prop, ok := propertyOf(word)
	if !ok {
		return nil, p.unknown(word)
	}
	if err := p.advance(); err != nil {
		return nil, err
	}
	if p.tok.kind == tIdent {
		if _, isOp := opOf(p.tok.text); isOp {
			return p.comparison(prop, false)
		}
		if !p.isWord("and") && !p.isWord("or") {
			return nil, unsupported("$filter: the operator " + clip(p.tok.text) + " is not read at byte " + itoa(p.tok.pos))
		}
	}
	if !prop.boolean() {
		return nil, unsupported("$filter: the property " + prop.String() + " stands alone; only a boolean property may")
	}
	return &comparison{prop: prop, op: OpEq, lit: literal{kind: litBool, boolean: true}, bare: true}, nil
}

// unknown names an identifier the parser does not read: a function when "(" follows it, a property otherwise.
func (p *parser) unknown(word string) error {
	if _, isOp := opOf(word); isOp || word == "and" || word == "or" || word == "not" {
		return unsupported("$filter: the operator " + clip(word) + " is not read at byte " + itoa(p.tok.pos))
	}
	pos := p.tok.pos
	if err := p.advance(); err == nil && p.tok.kind == tLParen {
		return unsupported("$filter: the function " + clip(word) + " is not read")
	}
	return unsupported("$filter: " + clip(word) + " at byte " + itoa(pos) + " is no property that is read")
}

// lowered reads "tolower(<property>)" and returns the property, which must be a string property.
func (p *parser) lowered(depth int) (Property, error) {
	if err := p.advance(); err != nil {
		return 0, err
	}
	if _, err := p.open(depth); err != nil {
		return 0, err
	}
	prop, err := p.stringProperty()
	if err != nil {
		return 0, err
	}
	return prop, p.expect(tRParen)
}

// stringProperty reads the name of a property that holds text.
func (p *parser) stringProperty() (Property, error) {
	if p.tok.kind != tIdent {
		return 0, p.unexpected()
	}
	prop, ok := propertyOf(p.tok.text)
	if !ok {
		return 0, p.unknown(p.tok.text)
	}
	if prop.boolean() {
		return 0, unsupported("$filter: the boolean property " + prop.String() + " is used as text")
	}
	return prop, p.advance()
}

// operand reads a string property or tolower(<string property>).
func (p *parser) operand(depth int) (Property, bool, error) {
	if p.isWord("tolower") {
		prop, err := p.lowered(depth)
		return prop, true, err
	}
	prop, err := p.stringProperty()
	return prop, false, err
}

func (p *parser) comparison(prop Property, lower bool) (node, error) {
	op, ok := opOf(p.tok.text)
	if p.tok.kind != tIdent || !ok {
		return nil, p.unexpected()
	}
	if err := p.advance(); err != nil {
		return nil, err
	}
	lit, err := p.literal()
	if err != nil {
		return nil, err
	}
	switch {
	case prop.boolean() && lit.kind != litBool, !prop.boolean() && lit.kind == litBool:
		return nil, unsupported("$filter: " + prop.String() + " is compared with a value of another type")
	case prop.boolean() && op != OpEq && op != OpNe, lit.kind == litNull && op != OpEq && op != OpNe:
		return nil, unsupported("$filter: " + prop.String() + " is compared with " + op.String() + ", which orders no such value")
	case prop.versioned() && lit.kind == litString:
		v, err := version.Parse(lit.text)
		if err != nil {
			return nil, unsupported("$filter: " + clip(lit.text) + " is no version")
		}
		lit.ver = v
	}
	return &comparison{prop: prop, lower: lower, op: op, lit: lit}, nil
}

// literal reads 'text', true, false or null.
func (p *parser) literal() (literal, error) {
	var l literal
	switch {
	case p.tok.kind == tString:
		l = literal{kind: litString, text: p.tok.text}
	case p.isWord("true"), p.isWord("false"):
		l = literal{kind: litBool, boolean: p.tok.text == "true"}
	case p.isWord("null"):
		l = literal{kind: litNull}
	default:
		return l, p.unexpected()
	}
	return l, p.advance()
}

func (p *parser) function(f fnName, depth int) (node, error) {
	if err := p.advance(); err != nil {
		return nil, err
	}
	d, err := p.open(depth)
	if err != nil {
		return nil, err
	}
	x := &function{name: f}
	if f == fnSubstringOf {
		if x.text, err = p.text(); err != nil {
			return nil, err
		}
		if err := p.expect(tComma); err != nil {
			return nil, err
		}
		if x.prop, x.lower, err = p.operand(d); err != nil {
			return nil, err
		}
	} else {
		if x.prop, x.lower, err = p.operand(d); err != nil {
			return nil, err
		}
		if err := p.expect(tComma); err != nil {
			return nil, err
		}
		if x.text, err = p.text(); err != nil {
			return nil, err
		}
	}
	if err := p.expect(tRParen); err != nil {
		return nil, err
	}
	if !p.isWord("eq") {
		if p.tok.kind == tIdent {
			if _, isOp := opOf(p.tok.text); isOp {
				return nil, unsupported("$filter: " + fnNames[f] + " is compared with " + p.tok.text + "; only eq true or eq false is read")
			}
		}
		return x, nil
	}
	if err := p.advance(); err != nil {
		return nil, err
	}
	lit, err := p.literal()
	if err != nil {
		return nil, err
	}
	if lit.kind != litBool {
		return nil, unsupported("$filter: " + fnNames[f] + " is compared with a value that is no boolean")
	}
	x.compared, x.want = true, lit.boolean
	return x, nil
}

// text reads a string literal.
func (p *parser) text() (string, error) {
	if p.tok.kind != tString {
		return "", p.unexpected()
	}
	s := p.tok.text
	return s, p.advance()
}

type tokKind uint8

const (
	tEOF tokKind = iota
	tLParen
	tRParen
	tComma
	tIdent
	tString
)

type token struct {
	kind tokKind
	// text is an identifier's name or a string literal's value (its quotes taken off, '' read as ').
	text string
	pos  int
}

type lexer struct {
	src string
	pos int
}

func (l *lexer) next() (token, error) {
	for l.pos < len(l.src) && isSpace(l.src[l.pos]) {
		l.pos++
	}
	start := l.pos
	if l.pos == len(l.src) {
		return token{kind: tEOF, pos: start}, nil
	}
	c := l.src[l.pos]
	switch {
	case c == '(':
		l.pos++
		return token{kind: tLParen, text: "(", pos: start}, nil
	case c == ')':
		l.pos++
		return token{kind: tRParen, text: ")", pos: start}, nil
	case c == ',':
		l.pos++
		return token{kind: tComma, text: ",", pos: start}, nil
	case c == '\'':
		s, end, ok := unquoteAt(l.src, l.pos)
		if !ok {
			return token{}, unsupported("$filter: the text at byte " + itoa(start) + " is not closed")
		}
		l.pos = end
		return token{kind: tString, text: s, pos: start}, nil
	case isIdentStart(c):
		for l.pos < len(l.src) && isIdentPart(l.src[l.pos]) {
			l.pos++
		}
		return token{kind: tIdent, text: l.src[start:l.pos], pos: start}, nil
	}
	return token{}, unsupported("$filter: " + clip(l.src[start:min(len(l.src), start+8)]) + " at byte " + itoa(start) + " is not read")
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\r' || c == '\n' }

func isIdentStart(c byte) bool { return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

func isIdentPart(c byte) bool { return isIdentStart(c) || c >= '0' && c <= '9' }
