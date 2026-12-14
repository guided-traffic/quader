package maven

import (
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/maven2/version"
)

var _ formats.DependencyRanges = (*Format)(nil)

// RangeHolds reads a dependency's version as Maven Resolver reads it (R-API-086, R-MVN-023): ranges in Maven's syntax (`[1.0,2.0)`,
// `(,1.5]`, `[1.2]`, several joined by commas) hold a version one of them contains by Maven's order, snapshot versions and other
// pre-releases included; a plain version (`2.0.17`) is the version Maven fetches, its folder by that text, so it holds that version alone.
// A dependency without a version (one its parent's dependencyManagement names), a property the POM alone did not resolve (`${…}`), a
// text the range grammar does not read and a candidate that is no version are unknown.
func (*Format) RangeHolds(rng, v string) formats.RangeVerdict {
	rng = strings.TrimSpace(rng)
	if rng == "" || strings.Contains(rng, "${") || version.Check(v) != nil {
		return formats.RangeUnknown
	}
	c, err := version.ParseConstraint(rng)
	switch {
	case err != nil:
		return formats.RangeUnknown
	case !c.IsRange() && version.Check(c.Version) != nil:
		return formats.RangeUnknown
	case !c.IsRange() && c.Version == v, c.IsRange() && c.Contains(v):
		return formats.RangeHolds
	}
	return formats.RangeOutside
}
