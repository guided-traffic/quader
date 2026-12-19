package rubygems

import (
	"fmt"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
)

// RubyGems on an endpoint with exposure rules (R-GEMS-026, R-EP-018, Q-GEMS-30): the rules narrow gems by their name as written and
// versions by globs and by a range, a requirement in Gem::Requirement's grammar (`~> 3.0`, `>= 2.2, < 3`) read by its constraints alone:
// the rule's prereleases, not RubyGems' rule for a pre-release, decides whether a pre-release is exposed. The decision point decides a
// .gem and a .rz with the range and the view adapter's pre-release; versions, info, names and the specs files keep only what the view
// exposes (readable, filter.go).

// maxRangeBytes is the longest range a rule holds (R-EP-012, R-GEMS-026).
const maxRangeBytes = 256

// exposure is the format's exposure adapter. It keeps no memo: a range is at most 256 bytes of a few constraints, read in a microsecond.
type exposure struct{}

var _ formats.ExposureAdapter = exposure{}

// Exposure returns the format's exposure adapter (R-GEMS-026): RubyGems repositories can be served on an endpoint with exposure rules.
func (*Format) Exposure() formats.ExposureAdapter { return exposure{} }

// Dimensions: gem names and versions; RubyGems has no tags. Documents: every path without a gem is a document readable cuts to the view
// (versions, names, the specs files) or names no gem (the push, the yank, signin), so the decision point decides it on the repository
// (endpoints.md Q-EP-115).
func (exposure) Dimensions() formats.ExposureDimensions {
	return formats.ExposureDimensions{Packages: true, Versions: true, Documents: true}
}

// ValidateRange checks the range of a rule: a requirement in RubyGems' grammar, not empty, at most 256 bytes.
func (exposure) ValidateRange(expr string) error {
	_, err := parseRange(expr)
	return err
}

// InRange reports whether a version meets every constraint of a validated range, a pre-release included; a range that does not parse
// admits nothing, and neither does a string that is no RubyGems version.
func (exposure) InRange(v, expr string) bool {
	r, err := parseRange(expr)
	if err != nil {
		return false
	}
	ver, err := gemver.Parse(v)
	return err == nil && r.Satisfied(ver)
}

// parseRange reads a rule's range.
func parseRange(expr string) (gemver.Requirement, error) {
	fail := func(why string) error {
		return fmt.Errorf("%q is not a RubyGems requirement for an exposure rule: %s; write constraints as a gemspec does, as "+
			"~> 3.0 or >= 2.2, < 3, at most %d bytes", expr, why, maxRangeBytes)
	}
	switch {
	case len(expr) > maxRangeBytes:
		return nil, fail("it is too long")
	case strings.Trim(expr, " \t") == "":
		return nil, fail("it is empty")
	}
	r, err := gemver.ParseRequirement(expr, ", ")
	if err != nil {
		return nil, fail("RubyGems does not read it")
	}
	return r, nil
}
