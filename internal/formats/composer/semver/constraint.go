package semver

import (
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
)

// Constraint is a parsed version constraint, composer/semver's ConstraintInterface: a [Single] operator and version, a [Multi] of
// constraints joined by and or by or, [MatchAll] ("*") or [MatchNone]. Matches reports whether the two constraints have a version in
// common, as Composer matches a requirement against a provider; a version is the provider "== <normalized>" ([Satisfies]).
type Constraint interface {
	Matches(provider Constraint) bool
	// String is composer/semver's __toString: "== 1.2.0.0", "[>= 1.0.0.0-dev < 2.0.0.0-dev]", "[a || b]", "*", "[]".
	String() string
}

type op uint8

// The operators of Constraint, in composer/semver's numbering.
const (
	opEQ op = iota
	opLT
	opLE
	opGT
	opGE
	opNE
)

// String is the operator as Constraint::__toString writes it.
func (o op) String() string {
	return [...]string{"==", "<", "<=", ">", ">=", "!="}[o]
}

func parseOp(s string) (op, bool) {
	switch s {
	case "=", "==":
		return opEQ, true
	case "<":
		return opLT, true
	case "<=":
		return opLE, true
	case ">":
		return opGT, true
	case ">=":
		return opGE, true
	case "<>", "!=":
		return opNE, true
	}
	return 0, false
}

// Single is composer/semver's Constraint: an operator and a normalized version.
type Single struct {
	op      op
	version string
}

// NewConstraint is new Constraint($operator, $version): the operator one of =, ==, <, <=, >, >=, <>, !=; the version as given, normally
// a normalized one.
func NewConstraint(operator, version string) (*Single, error) {
	o, ok := parseOp(operator)
	if !ok {
		return nil, errs.E(errs.Unprocessable, errs.CodeComposerInvalidConstraint, "The operator "+quote(operator)+
			" is none of =, ==, <, <=, >, >=, <>, !=.")
	}
	return &Single{op: o, version: version}, nil
}

// Operator is the operator as Constraint::getOperator names it.
func (c *Single) Operator() string { return c.op.String() }

// Version is the constraint's version.
func (c *Single) Version() string { return c.version }

func (c *Single) String() string { return c.op.String() + " " + c.version }

// Matches is Constraint::matches: against another Single the specific match, else the other constraint's own.
func (c *Single) Matches(provider Constraint) bool {
	if p, ok := provider.(*Single); ok {
		return c.matchSpecific(p, false)
	}
	return provider.Matches(c)
}

// matchSpecific is Constraint::matchSpecific: whether c (the requirement) and provider have a version in common. compareBranches lets
// version_compare order a dev- branch against a number, as Comparator does.
func (c *Single) matchSpecific(provider *Single, compareBranches bool) bool {
	noEqualOp := strings.ReplaceAll(c.op.String(), "=", "")
	providerNoEqualOp := strings.ReplaceAll(provider.op.String(), "=", "")
	isEqualOp, isNonEqualOp := c.op == opEQ, c.op == opNE
	isProviderEqualOp, isProviderNonEqualOp := provider.op == opEQ, provider.op == opNE

	// "!=" matches whenever the other side is no "==" of the same version: such comparisons always have a solution.
	if isNonEqualOp || isProviderNonEqualOp {
		if isNonEqualOp && !isProviderNonEqualOp && !isProviderEqualOp && IsBranch(provider.version) {
			return false
		}
		if isProviderNonEqualOp && !isNonEqualOp && !isEqualOp && IsBranch(c.version) {
			return false
		}
		if !isEqualOp && !isProviderEqualOp {
			return true
		}
		return versionCompare(provider.version, c.version, "!=", compareBranches)
	}
	// Two bounds of one direction (<= 2.0 and < 1.0) always have a solution.
	if c.op != opEQ && noEqualOp == providerNoEqualOp {
		return !IsBranch(c.version) && !IsBranch(provider.version)
	}
	version1, version2, operator := provider.version, c.version, c.op
	if isEqualOp {
		version1, version2, operator = c.version, provider.version, provider.op
	}
	if versionCompare(version1, version2, operator.String(), compareBranches) {
		// A require of >= 1.0 and a provide of < 1.0 meet at 1.0, which the provide does not hold.
		return provider.op.String() != providerNoEqualOp || c.op.String() == noEqualOp ||
			phpCompare(provider.version, c.version) != 0
	}
	return false
}

// versionCompare is Constraint::versionCompare: two branches are equal or not, a branch against a number only by "!=" unless
// compareBranches, everything else by version_compare.
func versionCompare(a, b, operator string, compareBranches bool) bool {
	aIsBranch, bIsBranch := IsBranch(a), IsBranch(b)
	if operator == "!=" && (aIsBranch || bIsBranch) {
		return a != b
	}
	if aIsBranch && bIsBranch {
		return operator == "==" && a == b
	}
	if !compareBranches && (aIsBranch || bIsBranch) {
		return false
	}
	return phpCompareOp(a, b, operator)
}

// Multi is composer/semver's MultiConstraint: two or more constraints that must all match (conjunctive) or of which one must (not).
type Multi struct {
	constraints []Constraint
	conjunctive bool
}

// Constraints are the parts.
func (m *Multi) Constraints() []Constraint { return m.constraints }

// Conjunctive reports whether every part must match.
func (m *Multi) Conjunctive() bool { return m.conjunctive }

func (m *Multi) String() string {
	parts := make([]string, len(m.constraints))
	for i, c := range m.constraints {
		parts[i] = c.String()
	}
	sep := " || "
	if m.conjunctive {
		sep = " "
	}
	return "[" + strings.Join(parts, sep) + "]"
}

// Matches is MultiConstraint::matches: an or matches when the provider matches one part; an and is matched part by part, unless the
// provider is an or, which is then iterated instead, so that [>1 and <2] does not match [<1 or >2].
func (m *Multi) Matches(provider Constraint) bool {
	if !m.conjunctive {
		for _, c := range m.constraints {
			if provider.Matches(c) {
				return true
			}
		}
		return false
	}
	if p, ok := provider.(*Multi); ok && !p.conjunctive {
		return p.Matches(m)
	}
	for _, c := range m.constraints {
		if !provider.Matches(c) {
			return false
		}
	}
	return true
}

// newMulti is MultiConstraint::create: none is MatchAll, one is itself, and an or of adjacent ranges ([>= 1 < 2] || [>= 2 < 3]) is
// collapsed into one range before the rest is joined.
func newMulti(constraints []Constraint, conjunctive bool) Constraint {
	switch len(constraints) {
	case 0:
		return MatchAll{}
	case 1:
		return constraints[0]
	}
	if !conjunctive {
		if merged, ok := collapse(constraints); ok {
			if len(merged) == 1 {
				return merged[0]
			}
			constraints = merged
		}
	}
	return &Multi{constraints: constraints, conjunctive: conjunctive}
}

// collapse is MultiConstraint::optimizeConstraints for an or, compared by the parts' strings as composer/semver compares them.
func collapse(constraints []Constraint) ([]Constraint, bool) {
	left := constraints[0]
	var merged []Constraint
	optimized := false
	for _, right := range constraints[1:] {
		if l, r, ok := adjacent(left, right); ok {
			optimized = true
			left = &Multi{constraints: []Constraint{l.constraints[0], r.constraints[1]}, conjunctive: true}
			continue
		}
		merged = append(merged, left)
		left = right
	}
	if !optimized {
		return nil, false
	}
	return append(merged, left), true
}

// adjacent reports whether left is [>= a < b] and right [>= b < c] by the strings of their parts.
func adjacent(left, right Constraint) (*Multi, *Multi, bool) {
	l, ok := left.(*Multi)
	if !ok || !l.conjunctive || len(l.constraints) != 2 {
		return nil, nil, false
	}
	r, ok := right.(*Multi)
	if !ok || !r.conjunctive || len(r.constraints) != 2 {
		return nil, nil, false
	}
	left0, left1 := l.constraints[0].String(), l.constraints[1].String()
	right0, right1 := r.constraints[0].String(), r.constraints[1].String()
	if !strings.HasPrefix(left0, ">=") || !strings.HasPrefix(left1, "<") || !strings.HasPrefix(right0, ">=") ||
		!strings.HasPrefix(right1, "<") || len(left1) < 2 || len(right0) < 3 || left1[2:] != right0[3:] {
		return nil, nil, false
	}
	return l, r, true
}

// MatchAll is composer/semver's MatchAllConstraint, "*": every version.
type MatchAll struct{}

// Matches is always true.
func (MatchAll) Matches(Constraint) bool { return true }
func (MatchAll) String() string          { return "*" }

// MatchNone is composer/semver's MatchNoneConstraint: no version.
type MatchNone struct{}

// Matches is always false.
func (MatchNone) Matches(Constraint) bool { return false }
func (MatchNone) String() string          { return "[]" }

// Satisfies is Semver::satisfies over a parsed constraint: whether the normalized version meets it.
func Satisfies(c Constraint, normalized string) bool {
	return c.Matches(&Single{op: opEQ, version: normalized})
}

func quote(s string) string { return `"` + short(s) + `"` }

// Below reports whether no version from the normalized version on meets c: the constraint's ceiling lies at or below it. "< 9.0.0.0-dev"
// admits nothing from 9.0.0.0 on, "<= 7.4.99.0" and "== 7.4.0.0" nothing above them; ">=", ">", "!=" and "*" have no ceiling, and an or is
// below only when each of its parts is, an and when one of its parts is. A dev- branch is ordered against no number, so a part that
// names one, or a version that is one, has no ceiling here. The end-of-life verdict of a version's PHP reads it (Q-VULN-378).
func Below(c Constraint, normalized string) bool {
	if IsBranch(normalized) {
		return false
	}
	switch x := c.(type) {
	case MatchNone:
		return true
	case *Single:
		if IsBranch(x.version) {
			return false
		}
		switch x.op {
		case opLT:
			return phpCompare(normalized, x.version) >= 0
		case opLE, opEQ:
			return phpCompare(normalized, x.version) > 0
		}
		return false
	case *Multi:
		for _, part := range x.constraints {
			below := Below(part, normalized)
			if x.conjunctive && below {
				return true
			}
			if !x.conjunctive && !below {
				return false
			}
		}
		return !x.conjunctive
	}
	return false
}
