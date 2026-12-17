package version

import (
	"errors"
	"regexp"
	"strings"
)

// A version spec is the version part of a conda match spec ("python >=3.10,<3.11.0a0", "numpy 1.26.*"), read as conda's VersionSpec of
// conda/models/version.py reads it (formats/conda.md R-CONDA-023, Q-CONDA-59): alternatives joined by "|", each the clauses joined by ","
// that a version meets all of. A clause is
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
// A spec with parentheses, an empty clause or a version VersionOrder does not read is refused: the caller reads it as unknown.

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

// Spec is a version spec read by [ParseSpec]. The zero value is no spec.
type Spec struct {
	alts [][]Clause
}

var errSpec = errors.New("not a version spec conda reads")

// ParseSpec reads s as a version spec. Spaces are ignored, as conda strips them around "," and "|".
func ParseSpec(s string) (Spec, error) {
	s = strings.Join(strings.Fields(strings.ToLower(s)), "")
	if s == "" || len(s) > MaxSpecLen || strings.ContainsAny(s, "()") {
		return Spec{}, errSpec
	}
	var sp Spec
	for alt := range strings.SplitSeq(s, "|") {
		var cs []Clause
		for part := range strings.SplitSeq(alt, ",") {
			c, err := parseClause(part)
			if err != nil {
				return Spec{}, err
			}
			cs = append(cs, c)
		}
		sp.alts = append(sp.alts, cs)
	}
	return sp, nil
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

// Alternatives are the spec's alternatives, each its clauses.
func (s Spec) Alternatives() [][]Clause { return s.alts }

// Holds reports whether v meets the spec: all clauses of one alternative.
func (s Spec) Holds(v Version) bool {
	for _, alt := range s.alts {
		all := true
		for _, c := range alt {
			if !c.holds(v) {
				all = false
				break
			}
		}
		if all {
			return true
		}
	}
	return false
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
