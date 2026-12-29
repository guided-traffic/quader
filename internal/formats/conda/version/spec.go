package version

import (
	"errors"
	"regexp"
	"slices"
	"strings"
)

// A version spec is the version part of a conda match spec ("python >=3.10,<3.11.0a0", "numpy 1.26.*"), read as conda's VersionSpec of
// conda/models/version.py reads it (formats/conda.md R-CONDA-023, Q-CONDA-59): clauses joined by "|", of which a version meets one, and by
// ",", of which it meets all; "," binds before "|", and parentheses group. A clause is
//
//	*                any version
//	1.2              exactly 1.2 by VersionOrder (1.2.0 too)
//	1.2.* 1.2* =1.2  a version that starts with 1.2 (1.2, 1.2.3, 1.2a1; not 1.20)
//	==1.2 !=1.2      exactly, and not exactly
//	!=1.2.*          a version that does not start with 1.2
//	< <= > >=        by VersionOrder; a ".*" after the version is dropped, as conda drops it
//	~=1.2.3          >=1.2.3 and starting with 1.2
//	1.*.3            a version whose text the pattern matches, each "*" any run of characters
//
// A build after the version ("1.8.*=cuda*") is left out, and before it a single "=" is no prefix: "=1.8=py_0" is exactly 1.8. A spec with
// an empty clause or group, a "*" inside a clause that starts with an operator, or a version VersionOrder does not read is refused: the
// caller reads it as unknown.

// MaxSpecLen bounds a spec read: a dependency's version part is a few dozen characters.
const MaxSpecLen = 256

// Op is the operator of a clause.
type Op uint8

// The operators of a clause.
const (
	OpAny Op = iota
	OpEq
	OpNe
	OpLt
	OpLe
	OpGt
	OpGe
	OpPrefix
	OpNotPrefix
	OpCompatible
	OpPattern
)

// Clause is one clause of a spec: its operator and the version as written without a ".*" (Text), read (V); a pattern's text is the
// clause as written.
type Clause struct {
	Op   Op
	Text string
	V    Version
	re   *regexp.Regexp
}

// Spec is a version spec read by [ParseSpec]. The zero value is no spec: no version meets it.
type Spec struct {
	root node
}

// node is a clause (no kids), or the kids a version meets one of (any) or all of.
type node struct {
	clause Clause
	any    bool
	kids   []node
}

var errSpec = errors.New("not a version spec conda reads")

// ParseSpec reads s as a version spec. Spaces are ignored, as conda strips them around "," and "|".
func ParseSpec(s string) (Spec, error) {
	s = strings.Join(strings.Fields(strings.ToLower(s)), "")
	if s == "" || len(s) > MaxSpecLen {
		return Spec{}, errSpec
	}
	p := parser{rest: cutBuild(s)}
	root, err := p.group('|')
	if err != nil || p.rest != "" {
		return Spec{}, errSpec
	}
	return Spec{root: root}, nil
}

// cutBuild drops the build a spec names after its version and a "=": characters of a build and "*" after the last "=" that is no
// operator's. A single "=" before the version goes with it, since a version named with its build is exact.
func cutBuild(s string) string {
	i := strings.LastIndexByte(s, '=')
	if i <= 0 || i == len(s)-1 || strings.IndexByte("<>=!~,|(", s[i-1]) >= 0 {
		return s
	}
	for _, c := range []byte(s[i+1:]) {
		if c != '*' && !allowed(c) {
			return s
		}
	}
	s = s[:i]
	if strings.HasPrefix(s, "=") && !strings.ContainsAny(s[1:], "=,|") {
		return s[1:]
	}
	return s
}

// parser reads a spec from its start. Its depth is bounded by [MaxSpecLen].
type parser struct{ rest string }

// group reads the operands joined by sep: "|" joins groups of ",", which join clauses and groups in parentheses.
func (p *parser) group(sep byte) (node, error) {
	operand := p.operand
	if sep == '|' {
		operand = func() (node, error) { return p.group(',') }
	}
	out := node{any: sep == '|'}
	for {
		n, err := operand()
		if err != nil {
			return node{}, err
		}
		out.kids = append(out.kids, n)
		if p.rest == "" || p.rest[0] != sep {
			break
		}
		p.rest = p.rest[1:]
	}
	if len(out.kids) == 1 {
		return out.kids[0], nil
	}
	return out, nil
}

// operand reads a clause, or a group in parentheses.
func (p *parser) operand() (node, error) {
	if after, ok := strings.CutPrefix(p.rest, "("); ok {
		p.rest = after
		n, err := p.group('|')
		if err != nil || !strings.HasPrefix(p.rest, ")") {
			return node{}, errSpec
		}
		p.rest = p.rest[1:]
		return n, nil
	}
	end := strings.IndexAny(p.rest, "|,()")
	if end < 0 {
		end = len(p.rest)
	}
	c, err := parseClause(p.rest[:end])
	p.rest = p.rest[end:]
	return node{clause: c}, err
}

// operators are the operators a clause may start with, the two-character ones first.
func operators() []string { return []string{"==", "!=", "<=", ">=", "~=", "<", ">", "="} }

func parseClause(s string) (Clause, error) {
	switch {
	case s == "":
		return Clause{}, errSpec
	case s == "*":
		return Clause{Op: OpAny}, nil
	case strings.ContainsAny(s[:1], "<>=!~"):
		return operatorClause(s)
	case strings.Contains(strings.TrimRight(s, "*"), "*"):
		return patternClause(s)
	case strings.HasSuffix(s, "*"):
		return versionClause(OpPrefix, strings.TrimSuffix(strings.TrimSuffix(s, "*"), "."))
	}
	return versionClause(OpEq, s)
}

// operatorClause reads a clause that starts with an operator. A ".*" after its version is conda's: kept as a prefix by "=" and "!=",
// dropped by the others ("==1.2.*" is exactly 1.2 to conda), and refused after "~=".
func operatorClause(s string) (Clause, error) {
	var op string
	for _, o := range operators() {
		if strings.HasPrefix(s, o) {
			op = o
			break
		}
	}
	if op == "" {
		return Clause{}, errSpec
	}
	text := s[len(op):]
	star := strings.HasSuffix(text, ".*")
	text = strings.TrimSuffix(text, ".*")
	switch op {
	case "=":
		return versionClause(OpPrefix, text)
	case "!=":
		if star {
			return versionClause(OpNotPrefix, text)
		}
		return versionClause(OpNe, text)
	case "~=":
		if star || !strings.Contains(text, ".") {
			return Clause{}, errSpec
		}
		return versionClause(OpCompatible, text)
	}
	return versionClause(map[string]Op{"==": OpEq, "<": OpLt, "<=": OpLe, ">": OpGt, ">=": OpGe}[op], text)
}

func versionClause(op Op, text string) (Clause, error) {
	v, err := Parse(text)
	if err != nil {
		return Clause{}, errSpec
	}
	return Clause{Op: op, Text: text, V: v}, nil
}

// PatternPrefix is the version every version a pattern matches starts with, as the whole components before its first "*" ("3" of
// "3.1*.2"); "" for a pattern that names none, or one that is no plain release number.
func (c Clause) PatternPrefix() string {
	lit, _, _ := strings.Cut(c.Text, "*")
	i := strings.LastIndexByte(lit, '.')
	if c.Op != OpPattern || i < 0 || strings.Trim(lit, "0123456789.") != "" || !Valid(lit[:i]) {
		return ""
	}
	return lit[:i]
}

// patternClause reads a clause with a "*" inside, which conda matches against the version's text.
func patternClause(s string) (Clause, error) {
	for i := 0; i < len(s); i++ {
		if s[i] != '*' && !allowed(s[i]) {
			return Clause{}, errSpec
		}
	}
	rx := strings.NewReplacer(".", `\.`, "+", `\+`, "*", ".*").Replace(s)
	re, err := regexp.Compile("^(?:" + rx + ")$")
	if err != nil {
		return Clause{}, errSpec
	}
	return Clause{Op: OpPattern, Text: s, re: re}, nil
}

// Alternatives are the spec without its parentheses: a version meets it when it meets every clause of one alternative. ok is false for a
// spec of more than limit alternatives, whose number can double with every group.
func (s Spec) Alternatives(limit int) (alts [][]Clause, ok bool) { return s.root.alternatives(limit) }

func (n node) alternatives(limit int) ([][]Clause, bool) {
	if len(n.kids) == 0 {
		return [][]Clause{{n.clause}}, limit >= 1
	}
	var out [][]Clause
	for i, k := range n.kids {
		alts, ok := k.alternatives(limit)
		switch {
		case !ok:
			return nil, false
		case i == 0:
			out = alts
		case n.any:
			out = append(out, alts...)
		case len(out)*len(alts) > limit:
			return nil, false
		default:
			out = product(out, alts)
		}
		if len(out) > limit {
			return nil, false
		}
	}
	return out, true
}

// product joins every alternative of a with every one of b.
func product(a, b [][]Clause) [][]Clause {
	out := make([][]Clause, 0, len(a)*len(b))
	for _, x := range a {
		for _, y := range b {
			out = append(out, slices.Concat(x, y))
		}
	}
	return out
}

// Holds reports whether v meets the spec.
func (s Spec) Holds(v Version) bool { return s.root.holds(v) }

func (n node) holds(v Version) bool {
	if len(n.kids) == 0 {
		return n.clause.holds(v)
	}
	for _, k := range n.kids {
		if k.holds(v) == n.any {
			return n.any
		}
	}
	return !n.any
}

func (c Clause) holds(v Version) bool {
	switch c.Op {
	case OpAny:
		return true
	case OpEq:
		return Compare(v, c.V) == 0
	case OpNe:
		return Compare(v, c.V) != 0
	case OpLt:
		return Compare(v, c.V) < 0
	case OpLe:
		return Compare(v, c.V) <= 0
	case OpGt:
		return Compare(v, c.V) > 0
	case OpGe:
		return Compare(v, c.V) >= 0
	case OpPrefix:
		return startsWith(v, c.V)
	case OpNotPrefix:
		return !startsWith(v, c.V)
	case OpCompatible:
		head, _ := cutLast(c.Text)
		p, err := Parse(head)
		return err == nil && Compare(v, c.V) >= 0 && startsWith(v, p)
	case OpPattern:
		return c.re.MatchString(v.raw)
	}
	return false
}

// cutLast drops the last "."-separated part of a version's text.
func cutLast(s string) (string, string) {
	i := strings.LastIndexByte(s, '.')
	return s[:i], s[i+1:]
}

// startsWith is VersionOrder.startswith: the components of v up to the last one of p equal p's, and the last one starts with p's last
// one, atom by atom, the last atom of a string a prefix of v's.
func startsWith(v, p Version) bool {
	t1, t2 := v.version, p.version
	if p.local != nil {
		if compareParts(v.version, p.version) != 0 {
			return false
		}
		t1, t2 = v.local, p.local
	}
	nt := len(t2) - 1
	if compareParts(head(t1, nt), t2[:nt]) != 0 {
		return false
	}
	var v1 []atom
	if len(t1) > nt {
		v1 = t1[nt]
	}
	v2 := t2[nt]
	na := len(v2) - 1
	if compareParts([][]atom{headAtoms(v1, na)}, [][]atom{v2[:na]}) != 0 {
		return false
	}
	a1, a2 := zero, v2[na]
	if len(v1) > na {
		a1 = v1[na]
	}
	if a1.k == kString || a2.k == kString {
		return a1.k == kString && a2.k == kString && strings.HasPrefix(a1.s, a2.s)
	}
	return compareAtoms(a1, a2) == 0
}

func head(c [][]atom, n int) [][]atom { return c[:min(n, len(c))] }

func headAtoms(c []atom, n int) []atom { return c[:min(n, len(c))] }
