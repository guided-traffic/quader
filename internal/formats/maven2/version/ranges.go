package version

import (
	"errors"
	"fmt"
	"strings"
)

// ErrInvalidRange is under every error of a string that is not a range or a constraint of Maven's syntax.
var ErrInvalidRange = errors.New("not a Maven version range")

// Bound is one end of a range: a version and whether the range holds it.
type Bound struct {
	Version   string
	Inclusive bool
}

// Range is one range of Maven's syntax (Maven Resolver's GenericVersionRange): `[1.0,2.0)`, `(,1.5]`, `[1.2]` (the version alone),
// `[1.2.*]` (the line: `[1.2.min,1.2.max]`). A nil bound is open.
type Range struct {
	Lower, Upper *Bound
}

// ParseRange reads one range as GenericVersionRange reads it: `[` or `(`, then one version or two separated by a comma, either of
// them empty for an open end, then `]` or `)`; each version trimmed; a lower bound above the upper one is refused. A bound is any
// string, as Maven takes it.
func ParseRange(s string) (Range, error) {
	if len(s) < 2 || (s[0] != '[' && s[0] != '(') || (s[len(s)-1] != ']' && s[len(s)-1] != ')') {
		return Range{}, fmt.Errorf("%w: %q starts with neither [ nor ( or ends with neither ] nor )", ErrInvalidRange, s)
	}
	lowerIn, upperIn := s[0] == '[', s[len(s)-1] == ']'
	inner := s[1 : len(s)-1]
	lower, upper, comma := strings.Cut(inner, ",")
	if !comma {
		if !lowerIn || !upperIn {
			return Range{}, fmt.Errorf("%w: %q: a single version is written in [ ]", ErrInvalidRange, s)
		}
		v := trim(inner)
		if prefix, ok := strings.CutSuffix(v, ".*"); ok {
			return Range{Lower: &Bound{prefix + ".min", true}, Upper: &Bound{prefix + ".max", true}}, nil
		}
		return Range{Lower: &Bound{v, true}, Upper: &Bound{v, true}}, nil
	}
	if strings.Contains(upper, ",") {
		return Range{}, fmt.Errorf("%w: %q has more than two bounds", ErrInvalidRange, s)
	}
	var r Range
	if l := trim(lower); l != "" {
		r.Lower = &Bound{l, lowerIn}
	}
	if u := trim(upper); u != "" {
		r.Upper = &Bound{u, upperIn}
	}
	if r.Lower != nil && r.Upper != nil && Order(r.Upper.Version, r.Lower.Version) < 0 {
		return Range{}, fmt.Errorf("%w: %q: the lower bound is above the upper bound", ErrInvalidRange, s)
	}
	return r, nil
}

// Contains reports whether the range holds v, by Order (GenericVersionRange.containsVersion).
func (r Range) Contains(v string) bool {
	if r.Lower != nil {
		if c := Order(r.Lower.Version, v); c > 0 || c == 0 && !r.Lower.Inclusive {
			return false
		}
	}
	if r.Upper != nil {
		if c := Order(r.Upper.Version, v); c < 0 || c == 0 && !r.Upper.Inclusive {
			return false
		}
	}
	return true
}

// String writes the range as Maven writes it: `[1.0,2.0)`, `(,1.5]`; a single version as `[1.2,1.2]`.
func (r Range) String() string {
	var b strings.Builder
	if r.Lower != nil {
		b.WriteByte(open(r.Lower.Inclusive))
		b.WriteString(r.Lower.Version)
	} else {
		b.WriteByte('(')
	}
	b.WriteByte(',')
	if r.Upper != nil {
		b.WriteString(r.Upper.Version)
		b.WriteByte(closing(r.Upper.Inclusive))
	} else {
		b.WriteByte(')')
	}
	return b.String()
}

func open(inclusive bool) byte {
	if inclusive {
		return '['
	}
	return '('
}

func closing(inclusive bool) byte {
	if inclusive {
		return ']'
	}
	return ')'
}

// Constraint is the version of a dependency (Maven Resolver's GenericVersionConstraint): either a version, which Maven may replace by
// another in its conflict resolution, or ranges, any of which admits a version.
type Constraint struct {
	// Version is the version of a constraint without ranges.
	Version string
	// Ranges are the ranges, in the order written.
	Ranges []Range
}

// ParseConstraint reads a dependency's version as VersionSchemeSupport.parseVersionConstraint reads it: ranges one after another, each
// up to the first `]` or `)`, separated by commas; a string that starts with neither `[` nor `(` is a version.
func ParseConstraint(s string) (Constraint, error) {
	var c Constraint
	rest := s
	for strings.HasPrefix(rest, "[") || strings.HasPrefix(rest, "(") {
		end := strings.IndexAny(rest, ")]")
		if end < 0 {
			return Constraint{}, fmt.Errorf("%w: %q is not closed", ErrInvalidRange, s)
		}
		r, err := ParseRange(rest[:end+1])
		if err != nil {
			return Constraint{}, err
		}
		c.Ranges = append(c.Ranges, r)
		rest = trim(rest[end+1:])
		if after, ok := strings.CutPrefix(rest, ","); ok {
			rest = trim(after)
		}
	}
	if len(c.Ranges) == 0 {
		return Constraint{Version: s}, nil
	}
	if rest != "" {
		return Constraint{}, fmt.Errorf("%w: %q: expected [ or ( but got %q", ErrInvalidRange, s, rest)
	}
	return c, nil
}

// IsRange reports whether the constraint is made of ranges.
func (c Constraint) IsRange() bool { return len(c.Ranges) > 0 }

// Contains reports whether the constraint admits v: one of its ranges holds it, or, without ranges, Order makes it equal to the version.
func (c Constraint) Contains(v string) bool {
	if !c.IsRange() {
		return Order(c.Version, v) == 0
	}
	for _, r := range c.Ranges {
		if r.Contains(v) {
			return true
		}
	}
	return false
}

// String writes the constraint as Maven writes it: the version, or the ranges joined by commas.
func (c Constraint) String() string {
	if !c.IsRange() {
		return c.Version
	}
	parts := make([]string, len(c.Ranges))
	for i, r := range c.Ranges {
		parts[i] = r.String()
	}
	return strings.Join(parts, ",")
}

// trim is Java's String.trim: every character up to U+0020 off both ends.
func trim(s string) string { return strings.TrimFunc(s, func(r rune) bool { return r <= ' ' }) }
