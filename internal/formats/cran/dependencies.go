package cran

import (
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/version"
)

var _ formats.DependencyRanges = (*Format)(nil)

// RangeHolds reads a dependency's constraint as R's installer holds a candidate to it (R-API-086, R-CRAN-003, R-CRAN-025): the conditions a
// DESCRIPTION puts on a name, written as the dependency rows keep them (`>= 1.2, < 2.0`, version.Range), every one of which must hold in
// R's order, so `== 1.0-2` holds 1.0.2. "" is a dependency without a condition, which every version meets. R has no pre-release. A
// constraint or a candidate R does not read is unknown.
func (*Format) RangeHolds(rng, v string) formats.RangeVerdict {
	ver, err := version.Parse(v)
	if err != nil {
		return formats.RangeUnknown
	}
	if rng == "" {
		return formats.RangeHolds
	}
	r, err := version.ParseRange(rng)
	if err != nil {
		return formats.RangeUnknown
	}
	if r.Holds(ver) {
		return formats.RangeHolds
	}
	return formats.RangeOutside
}
