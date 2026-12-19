package composer

import (
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/semver"
)

var _ formats.DependencyRanges = (*Format)(nil)

// RangeHolds reads a dependency's constraint as Composer's solver matches it (R-API-086, R-COMPOSER-004, R-COMPOSER-026): the candidate
// normalized and matched as a provider of that version, so ^1.2 holds 1.3.0 and not 2.0.0, and a stability flag (@beta) is the solver's
// minimum stability, not a bound of the range. A constraint or a candidate composer/semver does not read is unknown; Composer writes a
// constraint for every require, so "" is one.
func (*Format) RangeHolds(rng, v string) formats.RangeVerdict {
	if strings.TrimSpace(rng) == "" {
		return formats.RangeUnknown
	}
	c, err := semver.ParseConstraints(rng)
	if err != nil {
		return formats.RangeUnknown
	}
	n, err := semver.Normalize(v)
	if err != nil {
		return formats.RangeUnknown
	}
	if semver.Satisfies(c, n) {
		return formats.RangeHolds
	}
	return formats.RangeOutside
}
