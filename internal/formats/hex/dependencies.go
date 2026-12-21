package hex

import (
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/hex/hexver"
)

var _ formats.DependencyRanges = (*Format)(nil)

// RangeHolds reads a dependency's requirement as Mix's solver matches it (R-API-086, R-HEX-024, Q-HEX-80): by the order alone, so
// `~> 1.0` holds 1.9.0 and 1.1.0-rc.1, not 2.0.0-rc.1, and a pre-release is a candidate wherever the requirement's bounds admit it (the
// solver prefers a release, and takes a pre-release where none fits). "" is a dependency that names no requirement, which any version
// meets. A requirement or a candidate Hex does not read is unknown.
func (*Format) RangeHolds(rng, v string) formats.RangeVerdict {
	ver, err := hexver.Parse(v)
	if err != nil {
		return formats.RangeUnknown
	}
	if rng == "" {
		return formats.RangeHolds
	}
	req, err := hexver.ParseRequirement(rng)
	switch {
	case err != nil:
		return formats.RangeUnknown
	case req.Match(ver, true):
		return formats.RangeHolds
	}
	return formats.RangeOutside
}
