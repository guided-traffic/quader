package ansible

import (
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/version"
)

var _ formats.DependencyRanges = (*Format)(nil)

// RangeHolds reads a collection dependency's requirement as ansible-galaxy reads it when it resolves (R-API-086, Q-API-490;
// version.RequirementHolds): a requirement it fails on, the empty one included, names no version.
func (*Format) RangeHolds(rng, v string) formats.RangeVerdict {
	holds, ok := version.RequirementHolds(rng, v)
	switch {
	case !ok:
		return formats.RangeUnknown
	case holds:
		return formats.RangeHolds
	}
	return formats.RangeOutside
}
