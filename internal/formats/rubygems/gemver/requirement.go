package gemver

import (
	"fmt"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
)

// Op is an operator of a requirement, one of Gem::Requirement::OPS.
type Op string

// The operators of Gem::Requirement.
const (
	OpEq          Op = "="
	OpNe          Op = "!="
	OpGt          Op = ">"
	OpLt          Op = "<"
	OpGe          Op = ">="
	OpLe          Op = "<="
	OpPessimistic Op = "~>"
)

// operators are the operators, the two-character ones first so that a prefix is not taken for the operator.
func operators() []Op { return []Op{OpNe, OpGe, OpLe, OpPessimistic, OpEq, OpGt, OpLt} }

// MaxConstraints bounds the constraints of one requirement, Quader's bound: RubyGems has none.
const MaxConstraints = 32

// Constraint is one operator and version of a requirement: ~> 2.3.
type Constraint struct {
	Op      Op      `json:"op"`
	Version Version `json:"version"`
}

// ParseConstraint reads s as Gem::Requirement.parse reads one constraint (PATTERN): white space, an optional operator, white space, a
// version and white space; no operator is "=". The error is 422 rubygems_invalid_requirement.
func ParseConstraint(s string) (Constraint, error) {
	c, why := parseConstraint(s)
	if why != "" {
		return Constraint{}, invalidRequirement(s, why)
	}
	return c, nil
}

func parseConstraint(s string) (Constraint, string) {
	rest := strings.TrimLeft(s, rubySpace)
	op := OpEq
	for _, o := range operators() {
		if strings.HasPrefix(rest, string(o)) {
			op, rest = o, rest[len(o):]
			break
		}
	}
	rest = strings.Trim(rest, rubySpace)
	if rest == "" {
		return Constraint{}, "it names no version"
	}
	v, err := Parse(rest)
	if err != nil {
		return Constraint{}, fmt.Sprintf("%q is no version", short(rest))
	}
	return Constraint{Op: op, Version: v}, ""
}

// rubySpace is the white space of Ruby's \s.
const rubySpace = " \t\n\v\f\r"

// NewConstraint is the constraint of op and v; it refuses an operator outside Gem::Requirement::OPS.
func NewConstraint(op string, v Version) (Constraint, error) {
	for _, o := range operators() {
		if string(o) == op {
			return Constraint{Op: o, Version: v}, nil
		}
	}
	return Constraint{}, invalidRequirement(op+" "+v.String(), fmt.Sprintf("%q is no operator of RubyGems", short(op)))
}

// String is the constraint as RubyGems writes it: the operator, a space and the version (">= 3.2").
func (c Constraint) String() string { return string(c.Op) + " " + c.Version.String() }

// Satisfied reports whether v meets the constraint (Gem::Requirement::OPS): "~> r" is ">= r" and below r's [Version.Bump], v's
// pre-release taken off first.
func (c Constraint) Satisfied(v Version) bool {
	cmp := Compare(v, c.Version)
	switch c.Op {
	case OpEq:
		return cmp == 0
	case OpNe:
		return cmp != 0
	case OpGt:
		return cmp > 0
	case OpLt:
		return cmp < 0
	case OpGe:
		return cmp >= 0
	case OpLe:
		return cmp <= 0
	case OpPessimistic:
		return cmp >= 0 && Compare(v.Release(), c.Version.Bump()) < 0
	}
	return false
}

// Requirement is the constraints of a Gem::Requirement, all of which a version must meet, in the order they were written.
type Requirement []Constraint

// Default is Gem::Requirement.default, ">= 0": what a dependency without a requirement and a gem without a required Ruby have.
func Default() Requirement { return Requirement{{Op: OpGe, Version: Version{s: "0"}}} }

// ParseRequirement reads the constraints of a requirement as Gem::Requirement#to_s writes them, separated by sep (", " in a gemspec's
// text, "&" in a compact index line): each as [ParseConstraint] reads it, at most [MaxConstraints]. An empty string is [Default]. The
// error is 422 rubygems_invalid_requirement.
func ParseRequirement(s, sep string) (Requirement, error) {
	if strings.Trim(s, rubySpace) == "" {
		return Default(), nil
	}
	parts := strings.Split(s, strings.TrimSpace(sep))
	if len(parts) > MaxConstraints {
		return nil, invalidRequirement(s, fmt.Sprintf("it holds more than %d constraints", MaxConstraints))
	}
	r := make(Requirement, 0, len(parts))
	for _, p := range parts {
		c, why := parseConstraint(p)
		if why != "" {
			return nil, invalidRequirement(s, why)
		}
		r = append(r, c)
	}
	return r, nil
}

// String is the requirement as Gem::Requirement#to_s writes it, the constraints joined by ", ".
func (r Requirement) String() string { return r.Join(", ") }

// Join is the constraints joined by sep: "&" writes the requirement of a compact index line.
func (r Requirement) Join(sep string) string {
	parts := make([]string, len(r))
	for i, c := range r {
		parts[i] = c.String()
	}
	return strings.Join(parts, sep)
}

// IsDefault reports whether r is ">= 0" alone (Gem::Requirement#none?), or empty.
func (r Requirement) IsDefault() bool {
	return len(r) == 0 || len(r) == 1 && r[0].Op == OpGe && r[0].Version.s == "0"
}

// Satisfied reports whether v meets every constraint of r (Gem::Requirement#satisfied_by?). An empty requirement is met by every version.
func (r Requirement) Satisfied(v Version) bool {
	for _, c := range r {
		if !c.Satisfied(v) {
			return false
		}
	}
	return true
}

// Below reports whether no version from v on meets r: one of its constraints is a ceiling at or under v ("< 2" from 2 on, "<= 2" and
// "= 2" above 2, "~> 2.3" from its bump 3 on). The grading of a gem's required Ruby reads it (vulnerability-scanning.md Q-VULN-378); a
// requirement without a ceiling is below nothing.
func (r Requirement) Below(v Version) bool {
	for _, c := range r {
		switch c.Op {
		case OpLt:
			if Compare(c.Version, v) <= 0 {
				return true
			}
		case OpLe, OpEq:
			if Compare(c.Version, v) < 0 {
				return true
			}
		case OpPessimistic:
			if Compare(c.Version.Bump(), v) <= 0 {
				return true
			}
		}
	}
	return false
}

// Series is the one release series r allows where it is exactly one "~> X.Y.0", as a build for one Ruby pins it: "X.Y". ok is false for
// any other requirement.
func (r Requirement) Series() (series string, ok bool) {
	if len(r) != 1 || r[0].Op != OpPessimistic {
		return "", false
	}
	segs := segments(r[0].Version.s)
	if len(segs) != 3 || !segs[0].num || !segs[1].num || !segs[2].zero() {
		return "", false
	}
	return join(segs[:2]), true
}

// Floored reports whether one of r's lower bounds (">=", ">", "~>", "=") is at or above v, so that r alone keeps every version below v
// out.
func (r Requirement) Floored(v Version) bool {
	for _, c := range r {
		switch c.Op {
		case OpGe, OpGt, OpPessimistic, OpEq:
			if Compare(c.Version, v) >= 0 {
				return true
			}
		}
	}
	return false
}

// Prerelease reports whether a constraint names a pre-release (Gem::Requirement#prerelease?): only then does RubyGems pick a
// pre-release for it.
func (r Requirement) Prerelease() bool {
	for _, c := range r {
		if c.Version.Prerelease() {
			return true
		}
	}
	return false
}

func invalidRequirement(s, why string) *errs.Error {
	return errs.E(errs.Unprocessable, errs.CodeRubyGemsInvalidRequirement, fmt.Sprintf("The gem requirement %q is refused: %s.", short(s), why))
}
