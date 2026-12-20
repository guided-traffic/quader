package conan

import (
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/refs"
)

var _ formats.DependencyRanges = (*Format)(nil)

// RangeHolds reads a requirement's version or range as Conan resolves it (R-API-086, R-CONAN-004, R-CONAN-027): "[>=1.2 <2]" by its
// conditions and its own include_prerelease, a version by its text, a requirement and a candidate of one user and channel. The range is
// what the dependency source keeps of a requirement (refs.SplitRequirement): the version or the range with "@user/channel" and without
// the revision. "" is a requirement whose text names no version, which Conan does not read; it is unknown, and so is a candidate that is
// no version of a reference.
func (*Format) RangeHolds(rng, v string) formats.RangeVerdict {
	switch refs.Holds(rng, v) {
	case refs.Inside:
		return formats.RangeHolds
	case refs.Outside:
		return formats.RangeOutside
	default:
		return formats.RangeUnknown
	}
}
