package nuget

import (
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/nuget/version"
)

var _ formats.DependencyRanges = (*Format)(nil)

// RangeHolds reads a dependency's range as NuGet's restore reads a `.nuspec` dependency (R-API-086, Q-API-490): the interval notation,
// a bare version a minimum, no range any version; a pre-release only for a range with a pre-release bound (version.Range.Resolves,
// verified with the .NET SDK 10.0.403). A floating or malformed range names no version the range could be held against.
func (*Format) RangeHolds(rng, v string) formats.RangeVerdict {
	ver, err := version.Parse(v)
	if err != nil {
		return formats.RangeUnknown
	}
	if strings.TrimSpace(rng) == "" {
		if ver.IsPrerelease() {
			return formats.RangeOutside
		}
		return formats.RangeHolds
	}
	r, err := version.ParseRange(rng)
	if err != nil {
		return formats.RangeUnknown
	}
	if r.Resolves(ver) {
		return formats.RangeHolds
	}
	return formats.RangeOutside
}
