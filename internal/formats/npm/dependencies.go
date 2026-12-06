package npm

import (
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/npm/semver"
)

var _ formats.DependencyRanges = (*Format)(nil)

// RangeHolds reads a dependency's range as npm reads a registry spec when it installs (R-API-086, Q-API-490): npm-package-arg takes a
// spec node-semver's validRange reads in loose mode as a range, and npm-pick-manifest picks a version with satisfies in loose mode,
// without includePrerelease, so a pre-release holds only where a comparator of the same release names one. An empty range is `*`. A
// spec that is no range (a dist-tag such as `latest`, a git, file or URL address) names no version the range could be held against.
func (*Format) RangeHolds(rng, v string) formats.RangeVerdict {
	r, err := semver.ParseRange(rng, semver.Options{Loose: true})
	if err != nil {
		return formats.RangeUnknown
	}
	ver, err := semver.Parse(v)
	if err != nil {
		return formats.RangeUnknown
	}
	if r.Satisfies(ver) {
		return formats.RangeHolds
	}
	return formats.RangeOutside
}
