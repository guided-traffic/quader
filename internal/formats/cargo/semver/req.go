package semver

import (
	"fmt"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
)

// The bounds of a requirement. MaxComparators is the semver crate's own; MaxReqLength is Quader's, far above any requirement Cargo
// writes, so a requirement costs a parse of bounded length (Q-CARGO-30).
const (
	MaxComparators = 32
	MaxReqLength   = 1024
)

// Op is the operator of a comparator.
type Op uint8

// The operators of Cargo's grammar. OpWildcard is a comparator without an operator whose minor or patch is a wildcard (1.*, 1.2.*).
const (
	OpCaret Op = iota
	OpExact
	OpGreater
	OpGreaterEq
	OpLess
	OpLessEq
	OpTilde
	OpWildcard
)

// Comparator is one comparator of a requirement: an operator and a partial version. Minor and Patch are set when HasMinor and
// HasPatch say so; a wildcard leaves them unset. Pre is set only with a patch.
type Comparator struct {
	Op                 Op
	Major, Minor       uint64
	Patch              uint64
	HasMinor, HasPatch bool
	Pre                string
}

// Req is a version requirement: every comparator must match. A requirement without comparators is "*", which matches every release.
type Req struct {
	Comparators []Comparator
}

// ParseReq reads s as Cargo's version requirement, the grammar of the semver crate 1.0.27 (Q-CARGO-30): comparators joined by ",",
// each an operator (^, ~, =, >, >=, <, <=, none for ^) before a partial version MAJOR[.MINOR[.PATCH[-PRE][+BUILD]]], where MINOR and
// PATCH may be a wildcard (*, x, X) and nothing but a wildcard follows one; or a lone wildcard for every version. Spaces may stand
// around an operator and a comma; at most [MaxComparators] comparators and [MaxReqLength] bytes. Build metadata is read and dropped.
// The error is 400 cargo_invalid_requirement.
func ParseReq(s string) (Req, error) {
	if len(s) > MaxReqLength {
		return Req{}, invalidReq(s, fmt.Sprintf("it is longer than %d bytes", MaxReqLength))
	}
	r, err := parseReq(s)
	if err != nil {
		return Req{}, invalidReq(s, err.Error())
	}
	return r, nil
}

func parseReq(s string) (Req, error) {
	s = strings.TrimLeft(s, " ")
	if rest, ok := wildcard(s); ok {
		rest = strings.TrimLeft(rest, " ")
		switch {
		case rest == "":
			return Req{}, nil
		case strings.HasPrefix(rest, ","):
			return Req{}, fmt.Errorf("a wildcard must be the only comparator")
		}
		return Req{}, fmt.Errorf("%q follows the wildcard", short(rest))
	}
	var r Req
	for {
		c, rest, err := comparator(s)
		if err != nil {
			if w, ok := wildcard(s); ok {
				if w = strings.TrimLeft(w, " "); w == "" || strings.HasPrefix(w, ",") {
					return Req{}, fmt.Errorf("a wildcard must be the only comparator")
				}
			}
			return Req{}, err
		}
		r.Comparators = append(r.Comparators, c)
		if rest == "" {
			return r, nil
		}
		after, ok := strings.CutPrefix(rest, ",")
		if !ok {
			return Req{}, fmt.Errorf("%q follows a comparator where a comma belongs", short(rest))
		}
		if len(r.Comparators) == MaxComparators {
			return Req{}, fmt.Errorf("it has more than %d comparators", MaxComparators)
		}
		s = strings.TrimLeft(after, " ")
	}
}

func wildcard(s string) (string, bool) {
	if s != "" && (s[0] == '*' || s[0] == 'x' || s[0] == 'X') {
		return s[1:], true
	}
	return s, false
}

// comparator reads one comparator and the spaces after it, as the semver crate's comparator does.
func comparator(s string) (Comparator, string, error) {
	op, text := operator(s)
	defaultOp := len(text) == len(s)
	text = strings.TrimLeft(text, " ")
	c := Comparator{Op: op}
	var err error
	if c.Major, text, err = numeric(text, "major"); err != nil {
		return Comparator{}, "", err
	}
	minorWildcard := false
	if rest, ok := strings.CutPrefix(text, "."); ok {
		if w, ok := wildcard(rest); ok {
			minorWildcard, text = true, w
			if defaultOp {
				c.Op = OpWildcard
			}
		} else {
			if c.Minor, text, err = numeric(rest, "minor"); err != nil {
				return Comparator{}, "", err
			}
			c.HasMinor = true
		}
	}
	if rest, ok := strings.CutPrefix(text, "."); ok {
		if w, ok := wildcard(rest); ok {
			text = w
			if defaultOp {
				c.Op = OpWildcard
			}
		} else if minorWildcard {
			return Comparator{}, "", fmt.Errorf("a number follows a wildcard")
		} else {
			if c.Patch, text, err = numeric(rest, "patch"); err != nil {
				return Comparator{}, "", err
			}
			c.HasPatch = true
		}
	}
	if c.HasPatch {
		if rest, ok := strings.CutPrefix(text, "-"); ok {
			if c.Pre, text, err = identifier(rest, true); err != nil {
				return Comparator{}, "", err
			}
		}
		if rest, ok := strings.CutPrefix(text, "+"); ok {
			if _, text, err = identifier(rest, false); err != nil {
				return Comparator{}, "", err
			}
		}
	}
	return c, strings.TrimLeft(text, " "), nil
}

func operator(s string) (Op, string) {
	switch {
	case strings.HasPrefix(s, ">="):
		return OpGreaterEq, s[2:]
	case strings.HasPrefix(s, "<="):
		return OpLessEq, s[2:]
	case strings.HasPrefix(s, "="):
		return OpExact, s[1:]
	case strings.HasPrefix(s, ">"):
		return OpGreater, s[1:]
	case strings.HasPrefix(s, "<"):
		return OpLess, s[1:]
	case strings.HasPrefix(s, "~"):
		return OpTilde, s[1:]
	case strings.HasPrefix(s, "^"):
		return OpCaret, s[1:]
	}
	return OpCaret, s
}

// Matches reports whether v satisfies r as Cargo decides it: every comparator matches, and a pre-release only when a comparator of
// its own MAJOR.MINOR.PATCH names a pre-release (R-CARGO-005).
func (r Req) Matches(v Version) bool {
	for _, c := range r.Comparators {
		if !c.matches(v) {
			return false
		}
	}
	if v.Pre == "" {
		return true
	}
	for _, c := range r.Comparators {
		if c.HasMinor && c.HasPatch && c.Major == v.Major && c.Minor == v.Minor && c.Patch == v.Patch && c.Pre != "" {
			return true
		}
	}
	return false
}

// Admits reports whether v lies within the bounds of every comparator of r, a pre-release included wherever its place in the order
// falls inside them: Cargo's rule for a pre-release (Matches) is left out. An exposure rule's range is read so, as its prereleases
// decides whether a pre-release is exposed (formats/cargo.md R-CARGO-025).
func (r Req) Admits(v Version) bool {
	for _, c := range r.Comparators {
		if !c.matches(v) {
			return false
		}
	}
	return true
}

func (c Comparator) matches(v Version) bool {
	switch c.Op {
	case OpExact, OpWildcard:
		return c.exact(v)
	case OpGreater:
		return c.greater(v)
	case OpGreaterEq:
		return c.exact(v) || c.greater(v)
	case OpLess:
		return c.less(v)
	case OpLessEq:
		return c.exact(v) || c.less(v)
	case OpTilde:
		return c.tilde(v)
	}
	return c.caret(v)
}

func (c Comparator) exact(v Version) bool {
	return v.Major == c.Major && (!c.HasMinor || v.Minor == c.Minor) && (!c.HasPatch || v.Patch == c.Patch) && v.Pre == c.Pre
}

func (c Comparator) greater(v Version) bool {
	switch {
	case v.Major != c.Major:
		return v.Major > c.Major
	case !c.HasMinor:
		return false
	case v.Minor != c.Minor:
		return v.Minor > c.Minor
	case !c.HasPatch:
		return false
	case v.Patch != c.Patch:
		return v.Patch > c.Patch
	}
	return comparePre(v.Pre, c.Pre) > 0
}

func (c Comparator) less(v Version) bool {
	switch {
	case v.Major != c.Major:
		return v.Major < c.Major
	case !c.HasMinor:
		return false
	case v.Minor != c.Minor:
		return v.Minor < c.Minor
	case !c.HasPatch:
		return false
	case v.Patch != c.Patch:
		return v.Patch < c.Patch
	}
	return comparePre(v.Pre, c.Pre) < 0
}

func (c Comparator) tilde(v Version) bool {
	switch {
	case v.Major != c.Major:
		return false
	case c.HasMinor && v.Minor != c.Minor:
		return false
	case c.HasPatch && v.Patch != c.Patch:
		return v.Patch > c.Patch
	}
	return comparePre(v.Pre, c.Pre) >= 0
}

// caret is the left-most non-zero part's rule: ^1.2.3 is >=1.2.3, <2.0.0; ^0.2.3 is >=0.2.3, <0.3.0; ^0.0.3 is =0.0.3.
func (c Comparator) caret(v Version) bool {
	switch {
	case v.Major != c.Major:
		return false
	case !c.HasMinor:
		return true
	case !c.HasPatch && c.Major > 0:
		return v.Minor >= c.Minor
	case !c.HasPatch:
		return v.Minor == c.Minor
	case c.Major > 0:
		if v.Minor != c.Minor {
			return v.Minor > c.Minor
		}
		if v.Patch != c.Patch {
			return v.Patch > c.Patch
		}
	case c.Minor > 0:
		if v.Minor != c.Minor {
			return false
		}
		if v.Patch != c.Patch {
			return v.Patch > c.Patch
		}
	case v.Minor != c.Minor || v.Patch != c.Patch:
		return false
	}
	return comparePre(v.Pre, c.Pre) >= 0
}

func invalidReq(s, why string) *errs.Error {
	return errs.E(errs.Invalid, errs.CodeCargoInvalidRequirement,
		fmt.Sprintf("The version requirement %q is not one Cargo reads: %s.", short(s), why))
}
