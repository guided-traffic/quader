// Package recipe reads the facts of a Conan recipe, its conanfile.py, as it is written and never by running it (R-CONAN-027, Q-CONAN-30
// of docs/spec/formats/conan.md).
//
// A bounded reader of Python's tokens takes the module's required_conan_version and, in the recipe's class, the attributes a page shows,
// each only when its value is a literal; the requirements are the literal entries of the requirement attributes and the calls
// self.requires("…") and its kin with a literal first argument, anywhere in the file, conditions not evaluated. A value a recipe computes
// is left out (H-4348). A recipe the reader cannot read gives no facts; it never refuses an upload, which the manifest decides
// (R-CONAN-012).
package recipe

import (
	"errors"
	"fmt"
	"slices"
	"unicode/utf8"
)

// FileName is the recipe's name in a recipe revision.
const FileName = "conanfile.py"

// MaxBytes bounds the recipe the reader reads (R-CONAN-027): ConanCenter's recipes are a few kilobytes.
const MaxBytes = 1 << 20

var (
	// ErrTooLarge is returned for a recipe past MaxBytes or a statement past the reader's bound of tokens.
	ErrTooLarge = errors.New("the recipe is larger than the reader reads")
	// ErrSyntax is returned for a recipe that is not UTF-8 or not Python's tokens: an unclosed string or bracket.
	ErrSyntax = errors.New("the recipe is not Python the reader reads")
)

// Kind is how a recipe requires another: the attribute or the method it names.
type Kind string

// The kinds of a requirement, in the order Conan reads the attributes.
const (
	Requires      Kind = "requires"
	BuildRequires Kind = "build_requires"
	TestRequires  Kind = "test_requires"
	ToolRequires  Kind = "tool_requires"
)

// kinds are the kinds in Conan's order.
func kinds() [4]Kind { return [...]Kind{Requires, BuildRequires, TestRequires, ToolRequires} }

// Requirement is one requirement as the recipe declares it: its kind and the reference with its range, as written.
type Requirement struct {
	Kind Kind   `json:"kind"`
	Ref  string `json:"ref"`
}

// Option is an option of the recipe and the values it allows, each as Python's str() writes it ("True", "None", "ANY").
type Option struct {
	Name   string   `json:"name"`
	Values []string `json:"values"`
}

// Default is an option's default value, as Python's str() writes it.
type Default struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Facts are what a recipe declares. A fact the recipe does not write, or computes, is empty. The JSON of Facts is what a recipe revision
// keeps of its recipe (formats/conan.md Q-CONAN-63): a change of its names is a change of what is stored.
type Facts struct {
	RequiredConanVersion string        `json:"requiredConanVersion,omitempty"` // the module's required_conan_version
	Name                 string        `json:"name,omitempty"`
	Version              string        `json:"version,omitempty"`
	Description          string        `json:"description,omitempty"` // with strings written side by side joined, as Python joins them
	Homepage             string        `json:"homepage,omitempty"`
	URL                  string        `json:"url,omitempty"`
	Author               string        `json:"author,omitempty"`
	PackageType          string        `json:"packageType,omitempty"`
	License              []string      `json:"license,omitempty"` // a string, or a tuple or list of them
	Topics               []string      `json:"topics,omitempty"`
	Settings             []string      `json:"settings,omitempty"`
	Options              []Option      `json:"options,omitempty"`
	DefaultOptions       []Default     `json:"defaultOptions,omitempty"`
	Deprecated           bool          `json:"deprecated,omitempty"`  // deprecated is True or names a replacement
	Replacement          string        `json:"replacement,omitempty"` // the name deprecated names
	Requirements         []Requirement `json:"requirements,omitempty"`
}

// Read reads the facts of a recipe. An error is ErrTooLarge or ErrSyntax: the recipe has no facts to show.
func Read(data []byte) (*Facts, error) {
	if len(data) > MaxBytes {
		return nil, fmt.Errorf("%w: %d bytes, past %d", ErrTooLarge, len(data), MaxBytes)
	}
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("%w: it is not UTF-8", ErrSyntax)
	}
	r := &reader{facts: &Facts{}, attrs: map[string]value{}, seen: map[Requirement]bool{}}
	if err := lex(string(data), r.line); err != nil {
		return nil, err
	}
	r.finish()
	return r.facts, nil
}

// block is what a statement of the class's body opens: nothing, a function or nested class, or a condition, loop or other compound
// statement whose assignments the reader cannot evaluate.
type block uint8

const (
	blockNone block = iota
	blockFunction
	blockCompound
)

// reader takes facts from logical lines in order.
type reader struct {
	facts *Facts
	attrs map[string]value // the class's attributes by name, a computed one absent
	calls []Requirement    // requirements of calls, in the file's order
	seen  map[Requirement]bool

	class     int // 0 before the recipe's class, 1 in it, 2 after it
	bodyLevel int // the indentation of the class's body, -1 before its first line
	open      block
}

// compound is the block a statement opens by its first word.
func compound(word string) block {
	switch word {
	case "def", "async", "class", "@":
		return blockFunction
	case "if", "elif", "else", "for", "while", "try", "except", "finally", "with", "match", "case":
		return blockCompound
	}
	return blockNone
}

// attribute reports whether the reader keeps a class attribute.
func attribute(name string) bool {
	switch name {
	case "name", "version", "license", "description", "homepage", "url", "author", "topics", "package_type", "settings", "options",
		"default_options", "deprecated", string(Requires), string(BuildRequires), string(TestRequires), string(ToolRequires):
		return true
	}
	return false
}

func (r *reader) line(l logicalLine) {
	r.requirementCalls(l.toks)
	if r.class == 1 && l.indent == 0 {
		r.class = 2
	}
	switch {
	case l.indent == 0 && r.class == 0 && recipeClass(l.toks):
		r.class, r.bodyLevel, r.open = 1, -1, blockNone
		if colon := topLevel(l.toks, ":"); len(colon) > 0 && colon[0]+1 < len(l.toks) {
			r.statements(l.toks[colon[0]+1:], r.classAttr)
		}
	case l.indent == 0:
		r.statements(l.toks, r.moduleAttr)
	case r.class == 1:
		r.classLine(l)
	}
}

// classLine reads a line of the class's body: a statement at the body's level, or a line of a block one opened.
func (r *reader) classLine(l logicalLine) {
	if r.bodyLevel < 0 {
		r.bodyLevel = l.indent
	}
	switch {
	case l.indent == r.bodyLevel:
		r.open = blockNone
		if len(l.toks) > 0 && l.toks[0].kind != tString {
			r.open = compound(l.toks[0].text)
		}
		if (l.toks[0].text == "match" || l.toks[0].text == "case") && len(topLevel(l.toks, "=")) > 0 {
			r.open = blockNone // a soft keyword used as a name
		}
		switch r.open {
		case blockNone:
			r.statements(l.toks, r.classAttr)
		case blockCompound:
			r.assignedIn(l.toks)
		}
	case l.indent > r.bodyLevel && r.open == blockCompound:
		r.assignedIn(l.toks)
	}
}

// recipeClass reports whether a line opens the recipe's class as Conan finds it: a class whose name does not start with "_" and whose
// bases name ConanFile.
func recipeClass(toks []token) bool {
	if len(toks) < 5 || toks[0].text != "class" || toks[1].kind != tName || toks[1].text[0] == '_' || toks[2].text != "(" {
		return false
	}
	for i := 3; i < len(toks); i++ {
		if toks[i].kind == tName && toks[i].text == "ConanFile" && (toks[i-1].text == "(" || toks[i-1].text == "," || toks[i-1].text == ".") {
			next := toks[min(i+1, len(toks)-1)].text
			return next == "," || next == ")"
		}
	}
	return false
}

// topLevel is the indexes of an operator outside brackets.
func topLevel(toks []token, op string) []int {
	var out []int
	depth := 0
	for i, t := range toks {
		if t.kind != tOp {
			continue
		}
		switch t.text {
		case "(", "[", "{":
			depth++
		case ")", "]", "}":
			depth--
		case op:
			if depth == 0 {
				out = append(out, i)
			}
		}
	}
	return out
}

// statements reads the simple statements of a line, separated by semicolons, and hands each assignment to a name to assign: with its
// value, or with ok false for a value that is no literal.
func (r *reader) statements(toks []token, assign func(name string, v value, ok bool)) {
	start := 0
	for _, end := range append(topLevel(toks, ";"), len(toks)) {
		statement(toks[start:end], assign)
		start = end + 1
	}
}

// augmented reports whether an operator changes a name's value in place.
func augmented(op string) bool {
	switch op {
	case "+=", "-=", "*=", "/=", "//=", "%=", "**=", ">>=", "<<=", "&=", "^=", "|=", "@=":
		return true
	}
	return false
}

func statement(toks []token, assign func(name string, v value, ok bool)) {
	eqs := topLevel(toks, "=")
	if len(eqs) == 0 {
		if len(toks) > 1 && toks[0].kind == tName && toks[1].kind == tOp && augmented(toks[1].text) {
			assign(toks[0].text, value{}, false)
		}
		return
	}
	v, ok := literal(toks[eqs[len(eqs)-1]+1:])
	start := 0
	for _, eq := range eqs {
		target := toks[start:eq]
		start = eq + 1
		switch {
		case len(target) == 1 && target[0].kind == tName:
			assign(target[0].text, v, ok)
		case len(target) > 2 && target[0].kind == tName && target[1].text == ":":
			assign(target[0].text, v, ok) // an annotated assignment
		default:
			for _, t := range target {
				if t.kind == tName {
					assign(t.text, value{}, false) // unpacking or another target: the name's value is not read
				}
			}
		}
	}
}

// assignedIn marks every attribute a line of a compound statement assigns as computed: the reader does not evaluate the condition.
func (r *reader) assignedIn(toks []token) {
	for i := 0; i+1 < len(toks); i++ {
		if toks[i].kind == tName && toks[i+1].kind == tOp && (toks[i+1].text == "=" || augmented(toks[i+1].text)) &&
			(i == 0 || toks[i-1].text != ".") {
			r.classAttr(toks[i].text, value{}, false)
		}
	}
}

func (r *reader) moduleAttr(name string, v value, ok bool) {
	if name != "required_conan_version" {
		return
	}
	r.facts.RequiredConanVersion = ""
	if ok && v.kind == vStr {
		r.facts.RequiredConanVersion = v.s
	}
}

func (r *reader) classAttr(name string, v value, ok bool) {
	if !attribute(name) {
		return
	}
	if !ok {
		delete(r.attrs, name)
		return
	}
	r.attrs[name] = v
}

// requirementCalls takes the calls self.requires("…"), self.build_requires("…"), self.test_requires("…") and self.tool_requires("…")
// of a line whose first argument is a literal string; arguments after it are Conan's traits and do not change the reference.
func (r *reader) requirementCalls(toks []token) {
	for i := 0; i+4 < len(toks); i++ {
		if toks[i].kind != tName || toks[i].text != "self" || toks[i+1].text != "." || toks[i+2].kind != tName ||
			toks[i+3].text != "(" || toks[i+3].kind != tOp || i > 0 && toks[i-1].text == "." {
			continue
		}
		kind, all := Kind(toks[i+2].text), kinds()
		if !slices.Contains(all[:], kind) {
			continue
		}
		p := &parser{toks: toks, i: i + 4}
		if toks[p.i].kind != tString {
			continue
		}
		v, ok := p.strings()
		if !ok || v.kind != vStr || p.i >= len(toks) || toks[p.i].text != ")" && toks[p.i].text != "," {
			continue
		}
		r.calls = append(r.calls, Requirement{Kind: kind, Ref: v.s})
	}
}

// finish turns the class's attributes into facts: each of the type Conan reads, others left out.
func (r *reader) finish() {
	f := r.facts
	for name, dst := range map[string]*string{
		"name": &f.Name, "version": &f.Version, "description": &f.Description,
		"homepage": &f.Homepage, "url": &f.URL, "author": &f.Author, "package_type": &f.PackageType,
	} {
		if v, ok := r.attrs[name]; ok && v.kind == vStr {
			*dst = v.s
		}
	}
	for name, dst := range map[string]*[]string{"license": &f.License, "topics": &f.Topics, "settings": &f.Settings} {
		if v, ok := r.attrs[name]; ok {
			*dst, _ = v.strs()
		}
	}
	f.Options = options(r.attrs["options"])
	f.DefaultOptions = defaults(r.attrs["default_options"])
	if v, ok := r.attrs["deprecated"]; ok {
		f.Deprecated = v.kind == vBool && v.s == "True" || v.kind == vStr && v.s != ""
		if v.kind == vStr {
			f.Replacement = v.s
		}
	}
	for _, kind := range kinds() {
		refs, _ := r.attrs[string(kind)].strs()
		for _, ref := range refs {
			r.add(Requirement{Kind: kind, Ref: ref})
		}
	}
	for _, req := range r.calls {
		r.add(req)
	}
}

// add keeps a requirement once: a recipe that requires one reference in two branches declares it once.
func (r *reader) add(req Requirement) {
	if r.seen[req] {
		return
	}
	r.seen[req] = true
	r.facts.Requirements = append(r.facts.Requirements, req)
}

// options reads a dict of option names to a tuple or list of the values each allows.
func options(v value) []Option {
	if v.kind != vDict {
		return nil
	}
	out := make([]Option, 0, len(v.keys))
	for i, k := range v.keys {
		vals := v.items[i]
		if k.kind != vStr || vals.kind != vTuple && vals.kind != vList {
			return nil
		}
		o := Option{Name: k.s, Values: make([]string, 0, len(vals.items))}
		for _, it := range vals.items {
			s, ok := it.text()
			if !ok {
				return nil
			}
			o.Values = append(o.Values, s)
		}
		out = append(out, o)
	}
	return out
}

// defaults reads a dict of option names, or patterns of them, to a value.
func defaults(v value) []Default {
	if v.kind != vDict {
		return nil
	}
	out := make([]Default, 0, len(v.keys))
	for i, k := range v.keys {
		s, ok := v.items[i].text()
		if k.kind != vStr || !ok {
			return nil
		}
		out = append(out, Default{Name: k.s, Value: s})
	}
	return out
}
