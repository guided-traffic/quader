package pub

import (
	"fmt"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pub/pubver"
)

// pub on an endpoint with exposure rules (R-PUB-022, R-EP-018, Q-PUB-29): the rules narrow packages by their name as written and versions
// by globs and by a range in pub's constraint grammar (`^1.2.0`, `>=1.0.0 <2.0.0`, R-PUB-003) read as pub_semver's allows. The decision
// point decides an archive with the range and the view adapter's pre-release; the listing, a version's document and the advisories keep
// only what the view exposes (readable, filter.go), and the listing's latest is chosen among what is left.

// maxRangeBytes is the longest range a rule holds (R-EP-012).
const maxRangeBytes = 256

// exposure is the format's exposure adapter. It keeps no memo: a range is at most 256 bytes, read in a microsecond.
type exposure struct{}

var _ formats.ExposureAdapter = exposure{}

// Exposure returns the format's exposure adapter (R-PUB-022): pub repositories can be served on an endpoint with exposure rules.
func (*Format) Exposure() formats.ExposureAdapter { return exposure{} }

// Dimensions: package names and versions; pub has no tags. Documents: every path without an archive is a document readable cuts to the
// view (a listing, a version's document, the advisories) or names no package (the three requests of a publish), so the decision point
// decides it on the repository (endpoints.md Q-EP-115).
func (exposure) Dimensions() formats.ExposureDimensions {
	return formats.ExposureDimensions{Packages: true, Versions: true, Documents: true}
}

// ValidateRange checks the range of a rule: a constraint in pub's grammar, not empty, at most 256 bytes.
func (exposure) ValidateRange(expr string) error {
	_, err := parseRange(expr)
	return err
}

// InRange reports whether a validated range allows a version, a pre-release included where the range allows it; a range that does not
// parse admits nothing, and neither does a string that is no pub version.
func (exposure) InRange(v, expr string) bool {
	c, err := parseRange(expr)
	if err != nil {
		return false
	}
	ver, err := pubver.Parse(v)
	return err == nil && c.Allows(ver)
}

// parseRange reads a rule's range.
func parseRange(expr string) (pubver.Constraint, error) {
	fail := func(why string) error {
		return fmt.Errorf("%q is not a pub version constraint for an exposure rule: %s; write it as a pubspec does, as ^1.2.0 or "+
			">=1.0.0 <2.0.0, at most %d bytes", expr, why, maxRangeBytes)
	}
	switch {
	case len(expr) > maxRangeBytes:
		return pubver.Constraint{}, fail("it is too long")
	case strings.TrimSpace(expr) == "":
		return pubver.Constraint{}, fail("it is empty")
	}
	c, err := pubver.ParseConstraint(expr)
	if err != nil {
		return pubver.Constraint{}, fail("pub does not read it")
	}
	return c, nil
}
