package conda

import (
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/version"
)

var _ formats.DependencyRanges = (*Format)(nil)

// RangeHolds reads the version part of an entry of depends as conda reads it (R-API-086, R-CONDA-023, Q-CONDA-59): conda's VersionSpec
// over VersionOrder (version.ParseSpec), the build part left out where the dependency was recorded (internal/formatdata/conda). An entry
// without a version part takes every version; a spec or a candidate conda's grammar does not read is unknown.
func (*Format) RangeHolds(rng, v string) formats.RangeVerdict {
	ver, err := version.Parse(v)
	if err != nil {
		return formats.RangeUnknown
	}
	if rng == "" {
		return formats.RangeHolds
	}
	spec, err := version.ParseSpec(rng)
	if err != nil {
		return formats.RangeUnknown
	}
	if spec.Holds(ver) {
		return formats.RangeHolds
	}
	return formats.RangeOutside
}
