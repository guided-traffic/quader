package cargo

import (
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/semver"
)

var _ formats.DependencyRanges = (*Format)(nil)

// RangeHolds reads a dependency's requirement as Cargo's resolver reads it (R-API-086, R-CARGO-005, R-CARGO-024): the comparators of
// the semver crate's grammar, a bare version a caret, and a pre-release only where a comparator of its own MAJOR.MINOR.PATCH names one.
// A requirement or a candidate the grammar does not read is unknown; Cargo writes a requirement for every dependency, so "" is one.
func (*Format) RangeHolds(rng, v string) formats.RangeVerdict {
	req, err := semver.ParseReq(rng)
	if err != nil || rng == "" {
		return formats.RangeUnknown
	}
	ver, err := semver.Parse(v)
	if err != nil {
		return formats.RangeUnknown
	}
	if req.Matches(ver) {
		return formats.RangeHolds
	}
	return formats.RangeOutside
}
