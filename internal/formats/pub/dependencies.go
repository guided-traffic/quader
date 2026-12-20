package pub

import (
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pub/pubver"
)

var _ formats.DependencyRanges = (*Format)(nil)

// RangeHolds reads a dependency's constraint as dart pub's solver matches it (R-API-086, R-PUB-003, R-PUB-021): pub_semver's allows, so
// ^1.2.0 holds 1.9.0 and 1.3.0-dev.1 and not 2.0.0-dev.1, and a pre-release is a candidate wherever the range allows it (the solver
// prefers a release, and takes a pre-release where none fits). "" is a dependency that names no constraint, which pub reads as any. A
// constraint or a candidate pub does not read is unknown.
func (*Format) RangeHolds(rng, v string) formats.RangeVerdict {
	ver, err := pubver.Parse(v)
	if err != nil {
		return formats.RangeUnknown
	}
	c := pubver.Constraint{}
	if rng != "" {
		if c, err = pubver.ParseConstraint(rng); err != nil {
			return formats.RangeUnknown
		}
	}
	if c.Allows(ver) {
		return formats.RangeHolds
	}
	return formats.RangeOutside
}
