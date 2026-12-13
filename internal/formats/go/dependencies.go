package gomod

import (
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/go/version"
)

var _ formats.DependencyRanges = (*Format)(nil)

// RangeHolds reads a `require` line's version as minimal version selection reads it (R-API-086, R-GO-020): a minimum, so a candidate of
// the same module path at that version or later holds, pre-releases and pseudo-versions included, and an earlier one is outside. A range
// or a candidate that is no canonical version is unknown; a requirement always names a version, so "" is one.
func (*Format) RangeHolds(rng, v string) formats.RangeVerdict {
	if !version.Canonical(rng) || !version.Canonical(v) {
		return formats.RangeUnknown
	}
	if version.Compare(v, rng) >= 0 {
		return formats.RangeHolds
	}
	return formats.RangeOutside
}
