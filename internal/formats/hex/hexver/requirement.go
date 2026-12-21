package hexver

import (
	"fmt"
	"strings"
)

// MaxRequirementBytes bounds a requirement: hex.pm's validate_length(:requirement, count: :bytes, max: 255) of
// lib/hexpm/repository/requirement.ex at 288b29d6f772 (Q-HEX-51).
const MaxRequirementBytes = 255

// Op is the operator of one comparison of a requirement.
type Op string

// The operators of Elixir's Version.Requirement. Elixir 1.20.5 also reads "!=" and "!", deprecated, which Hex's client does not read
// and hex.pm refuses; ParseRequirement refuses them (Q-HEX-51).
const (
	OpEq        Op = "=="
	OpGt        Op = ">"
	OpGte       Op = ">="
	OpLt        Op = "<"
	OpLte       Op = "<="
	OpPessimist Op = "~>"
)

// Clause is one comparison: an operator and its operand. HasPatch is false for the operand of "~>" written without a patch
// ("~> 2.1"), whose Patch is then 0.
type Clause struct {
	Op       Op
	Version  Version
	HasPatch bool
}

// Requirement is a parsed requirement: clauses joined by "and" inside each group, the groups joined by "or", so that "and" binds
// before "or" as Elixir's match_lexed?/3 evaluates them.
type Requirement struct {
	Any  [][]Clause
	text string
}

// String is the requirement as written.
func (r Requirement) String() string { return r.text }

// token is one token of Elixir's Version.Parser.lexer/1: an operator ("and" and "or" included) or the text of an operand.
type token struct {
	op   string
	text string
}

func (t token) isOp() bool { return t.op != "" }

// The operators of the lexer in the order its clauses try them; "!=" and "!" after them, as the deprecated clauses follow.
var lexOps = [...]struct{ text, op string }{
	{">=", ">="},
	{"<=", "<="},
	{"~>", "~>"},
	{">", ">"},
	{"<", "<"},
	{"==", "=="},
	{" or ", "or"},
	{" and ", "and"},
	{"!=", "!="},
	{"!", "!="},
}

// lex is Version.Parser.lexer/1, its tokens in the order of the string: at each byte the first operator that begins there is taken,
// a space ends an operand, every other byte joins the operand. An operand that follows "and", "or" or the start is given the
// operator "==" before it, as maybe_prepend_buffer/2 does.
func lex(s string) []token {
	var out []token
	var buf strings.Builder
	flush := func() {
		if buf.Len() == 0 {
			return
		}
		if n := len(out); n == 0 || !out[n-1].isOp() || out[n-1].op == "and" || out[n-1].op == "or" {
			out = append(out, token{op: "=="})
		}
		out = append(out, token{text: buf.String()})
		buf.Reset()
	}
next:
	for i := 0; i < len(s); {
		for _, o := range lexOps {
			if strings.HasPrefix(s[i:], o.text) {
				flush()
				out = append(out, token{op: o.op})
				i += len(o.text)
				continue next
			}
		}
		if s[i] == ' ' {
			flush()
		} else {
			buf.WriteByte(s[i])
		}
		i++
	}
	flush()
	return out
}

// ParseRequirement reads s as Elixir's Version.parse_requirement/1 does (revert_lexed/2 and validate_requirement/2): comparisons
// joined by "and" and "or", each an operator and a version, the operator "==" when none is written; the operand of "~>" may leave out
// the patch ("~> 2.1"), no other may. Beyond Elixir it refuses what Hex's client does not read and hex.pm refuses (Q-HEX-51): "!=" and
// "!", and a requirement longer than 255 bytes.
func ParseRequirement(s string) (Requirement, error) {
	bad := func(why string) (Requirement, error) {
		return Requirement{}, fmt.Errorf("%w: %q %s", ErrRequirement, short(s), why)
	}
	if len(s) > MaxRequirementBytes {
		return bad(fmt.Sprintf("is longer than %d bytes", MaxRequirementBytes))
	}
	toks := lex(s)
	var groups [][]Clause
	var group []Clause
	for i := 0; ; {
		if i+1 >= len(toks) || !toks[i].isOp() || toks[i+1].isOp() {
			return bad("is not comparisons joined by and and or")
		}
		c, err := clause(Op(toks[i].op), toks[i+1].text)
		if err != nil {
			return bad(err.Error())
		}
		group = append(group, c)
		i += 2
		if i == len(toks) {
			break
		}
		switch toks[i].op {
		case "and":
		case "or":
			groups, group = append(groups, group), nil
		default:
			return bad("is not comparisons joined by and and or")
		}
		i++
	}
	return Requirement{Any: append(groups, group), text: s}, nil
}

// clause is validate_requirement/2 for one operator and its operand.
func clause(op Op, operand string) (Clause, error) {
	switch op {
	case OpEq, OpGt, OpGte, OpLt, OpLte, OpPessimist:
	case "!=":
		return Clause{}, fmt.Errorf("uses != or !, which Hex's client does not read")
	default:
		return Clause{}, fmt.Errorf("is not comparisons joined by and and or")
	}
	v, hasPatch, err := parseVersion(operand, true)
	if err != nil {
		return Clause{}, fmt.Errorf("compares with %q, which is no version", short(operand))
	}
	if !hasPatch && op != OpPessimist {
		return Clause{}, fmt.Errorf("compares with %q, which has no patch: only ~> may leave it out", short(operand))
	}
	return Clause{Op: op, Version: v, HasPatch: hasPatch}, nil
}

// Match reports whether v meets the requirement, as Elixir's Version.match?/3 decides it. With allowPre false, Hex's setting, a
// comparison by ">", ">=" or "~>" admits a pre-release only when its own operand is a pre-release; "==", "<" and "<=" decide by the
// order alone. "~>" never admits a pre-release of its upper bound.
func (r Requirement) Match(v Version, allowPre bool) bool {
	for _, group := range r.Any {
		all := true
		for _, c := range group {
			if !c.match(v, allowPre) {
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

// match is match_op?/3 of Version.Requirement.
func (c Clause) match(v Version, allowPre bool) bool {
	pre := allowPre || len(c.Version.Pre) > 0 || len(v.Pre) == 0
	cmp := Compare(v, c.Version)
	switch c.Op {
	case OpEq:
		return cmp == 0
	case OpGt:
		return cmp > 0 && pre
	case OpGte:
		return cmp >= 0 && pre
	case OpLt:
		return cmp < 0
	case OpLte:
		return cmp <= 0
	case OpPessimist:
		// The upper bound is the lowest pre-release of the next minor, or of the next major when the patch is left out: [0], the
		// smallest list of identifiers, so that no pre-release of the bound is below it.
		upper := Version{Major: c.Version.Major, Minor: c.Version.Minor + 1, Pre: []Ident{{IsNum: true}}}
		if !c.HasPatch {
			upper = Version{Major: c.Version.Major + 1, Pre: []Ident{{IsNum: true}}}
		}
		return cmp >= 0 && Compare(v, upper) < 0 && pre
	}
	return false
}
