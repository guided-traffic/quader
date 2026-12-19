package pubver

import (
	"fmt"
	"math"
	"strings"
	"unicode"

	"github.com/guided-traffic/quader/internal/errs"
)

// MaxConstraintLength bounds a constraint string, Quader's bound (Q-PUB-37): pub_semver has none.
const MaxConstraintLength = 1024

// Constraint is a parsed version constraint, pub_semver's VersionRange: the versions between Min and Max, each bound inclusive where
// IncludeMin or IncludeMax says so, no bound where HasMin or HasMax is false. An exact version is the range of itself, both bounds
// inclusive; Empty allows no version.
type Constraint struct {
	Min, Max               Version
	HasMin, HasMax         bool
	IncludeMin, IncludeMax bool
	Empty                  bool
}

// ParseConstraint reads s as pub_semver's VersionConstraint.parse does: after white space is trimmed, "any"; or "^" and a version,
// nothing after it; or a series of versions and comparisons (<, <=, >, >= and a version), white space around each optional, whose
// highest lower bound and lowest upper bound make the range. An exclusive upper bound that is a release without build metadata
// excludes its pre-releases, unless the lower bound is a pre-release of the same MAJOR.MINOR.PATCH (`<2.0.0` is `<2.0.0-0`). A string
// longer than [MaxConstraintLength] is refused too. The error is 400 pub_invalid_constraint.
func ParseConstraint(s string) (Constraint, error) {
	if len(s) > MaxConstraintLength {
		return Constraint{}, invalidConstraint(s, fmt.Sprintf("it is longer than %d bytes", MaxConstraintLength))
	}
	c, err := parseConstraint(s)
	if err != nil {
		return Constraint{}, invalidConstraint(s, err.Error())
	}
	return c, nil
}

func parseConstraint(text string) (Constraint, error) {
	text = trim(text)
	if text == "any" {
		return Constraint{}, nil
	}
	if rest, ok := strings.CutPrefix(text, "^"); ok {
		return compatibleWith(trim(rest))
	}
	var r Constraint
	for {
		if text = trim(text); text == "" {
			break
		}
		part, rest, err := comparison(text)
		if err != nil {
			return Constraint{}, err
		}
		r.narrow(part)
		text = rest
	}
	if !r.HasMin && !r.HasMax {
		return Constraint{}, fmt.Errorf("it is empty")
	}
	if r.HasMin && r.HasMax {
		switch c := Compare(r.Min, r.Max); {
		case c > 0:
			return Constraint{Empty: true}, nil
		case c == 0 && r.IncludeMin && r.IncludeMax:
			return r, nil
		case c == 0:
			return Constraint{Empty: true}, nil
		}
	}
	r.excludeMaxPreReleases()
	return r, nil
}

// compatibleWith is "^<v>": from v, inclusive, to the first pre-release of v's next breaking version, 1.2.3 to 2.0.0-0 and 0.2.3 to
// 0.3.0-0.
func compatibleWith(text string) (Constraint, error) {
	n := match(text)
	if n < 0 {
		return Constraint{}, fmt.Errorf("no version follows ^")
	}
	if n != len(text) {
		return Constraint{}, fmt.Errorf("%q follows ^ and its version, which takes no other constraint", short(text[n:]))
	}
	v, err := build(text)
	if err != nil {
		return Constraint{}, err
	}
	next := Version{Major: v.Major + 1}
	if v.Major == 0 {
		next = Version{Minor: v.Minor + 1}
	}
	if v.Major == math.MaxInt64 || v.Major == 0 && v.Minor == math.MaxInt64 {
		return Constraint{}, fmt.Errorf("the version after ^ has no next breaking version within 63 bits")
	}
	return Constraint{Min: v, HasMin: true, IncludeMin: true, Max: firstPreRelease(next), HasMax: true}, nil
}

// comparison reads one version or one comparison at the start of text and returns the range it alone allows and the text after it.
func comparison(text string) (Constraint, string, error) {
	if n := match(text); n > 0 {
		v, err := build(text[:n])
		if err != nil {
			return Constraint{}, "", err
		}
		return Constraint{Min: v, Max: v, HasMin: true, HasMax: true, IncludeMin: true, IncludeMax: true}, text[n:], nil
	}
	op := ""
	for _, o := range [...]string{"<=", ">=", "<", ">"} {
		if strings.HasPrefix(text, o) {
			op = o
			break
		}
	}
	if op == "" {
		return Constraint{}, "", fmt.Errorf("%q is no version and no comparison", short(text))
	}
	rest := trim(text[len(op):])
	n := match(rest)
	if n < 0 {
		return Constraint{}, "", fmt.Errorf("no version follows %q", op)
	}
	v, err := build(rest[:n])
	if err != nil {
		return Constraint{}, "", err
	}
	var c Constraint
	switch op {
	case "<=", "<":
		c = Constraint{Max: v, HasMax: true, IncludeMax: op == "<="}
	default:
		c = Constraint{Min: v, HasMin: true, IncludeMin: op == ">="}
	}
	return c, rest[n:], nil
}

// narrow takes the highest lower bound and the lowest upper bound of r and part, an exclusive bound over an inclusive one of the same
// version.
func (r *Constraint) narrow(part Constraint) {
	if part.HasMin {
		if c := Compare(part.Min, r.Min); !r.HasMin || c > 0 {
			r.Min, r.HasMin, r.IncludeMin = part.Min, true, part.IncludeMin
		} else if c == 0 && !part.IncludeMin {
			r.IncludeMin = false
		}
	}
	if part.HasMax {
		if c := Compare(part.Max, r.Max); !r.HasMax || c < 0 {
			r.Max, r.HasMax, r.IncludeMax = part.Max, true, part.IncludeMax
		} else if c == 0 && !part.IncludeMax {
			r.IncludeMax = false
		}
	}
}

// excludeMaxPreReleases is the rule of pub_semver's VersionRange constructor: an exclusive upper bound that is a release without build
// metadata becomes its first pre-release, unless the lower bound is a pre-release of the same MAJOR.MINOR.PATCH.
func (r *Constraint) excludeMaxPreReleases() {
	if !r.HasMax || r.IncludeMax || r.Max.IsPreRelease() || len(r.Max.Build) > 0 {
		return
	}
	if r.HasMin && r.Min.IsPreRelease() && r.Min.Major == r.Max.Major && r.Min.Minor == r.Max.Minor && r.Min.Patch == r.Max.Patch {
		return
	}
	r.Max = firstPreRelease(r.Max)
}

// firstPreRelease is the lowest version of v's numbers: MAJOR.MINOR.PATCH-0.
func firstPreRelease(v Version) Version {
	w := Version{Major: v.Major, Minor: v.Minor, Patch: v.Patch, Pre: []Part{{IsNum: true}}}
	w.text = w.Canonical()
	return w
}

// IsAny reports the constraint that allows every version.
func (c Constraint) IsAny() bool { return !c.Empty && !c.HasMin && !c.HasMax }

// Allows reports whether c allows v, as pub_semver's VersionRange.allows: v at or above the lower bound and at or below the upper
// bound, an exclusive bound not v itself.
func (c Constraint) Allows(v Version) bool {
	if c.Empty {
		return false
	}
	if c.HasMin {
		if k := Compare(v, c.Min); k < 0 || k == 0 && !c.IncludeMin {
			return false
		}
	}
	if c.HasMax {
		if k := Compare(v, c.Max); k > 0 || k == 0 && !c.IncludeMax {
			return false
		}
	}
	return true
}

// trim is Dart's String.trim: white space of Unicode's White_Space property and U+FEFF at both ends.
func trim(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return unicode.IsSpace(r) || r == '\uFEFF' })
}

func invalidConstraint(s, why string) *errs.Error {
	return errs.E(errs.Invalid, errs.CodePubInvalidConstraint,
		fmt.Sprintf("The version constraint %q is not one pub reads: %s.", short(s), why))
}
