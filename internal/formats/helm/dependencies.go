package helm

import (
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/helm/version"
)

var _ formats.DependencyRanges = (*Format)(nil)

// RangeHolds reads a dependency's `version` as `helm dependency update` reads it (R-API-086, R-HELM-022): Helm's constraint check of
// github.com/Masterminds/semver/v3 for one candidate, so a pre-release holds only where the constraint names one. A dependency without a
// version is no constraint Helm reads (it refuses the update), and neither is a text the library does not read: both are unknown.
func (*Format) RangeHolds(rng, v string) formats.RangeVerdict {
	c, err := version.ParseConstraint(rng)
	if err != nil {
		return formats.RangeUnknown
	}
	pv, err := version.Parse(v)
	if err != nil {
		return formats.RangeUnknown
	}
	if c.Admits(pv) {
		return formats.RangeHolds
	}
	return formats.RangeOutside
}
