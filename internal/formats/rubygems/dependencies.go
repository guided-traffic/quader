package rubygems

import (
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
)

var _ formats.DependencyRanges = (*Format)(nil)

// RangeHolds reads a dependency's requirement as Bundler and gem read it (R-API-086, R-GEMS-003, R-GEMS-025): the constraints of
// Gem::Requirement, written with ", " as a gemspec and the extractor write them (internal/formatdata/rubygems), "" being RubyGems' ">= 0";
// a pre-release only where a constraint names one (Gem::Requirement#prerelease?), since neither client picks one otherwise. A
// requirement or a candidate the grammar does not read is unknown.
func (*Format) RangeHolds(rng, v string) formats.RangeVerdict {
	req, err := gemver.ParseRequirement(rng, ", ")
	if err != nil {
		return formats.RangeUnknown
	}
	ver, err := gemver.Parse(v)
	if err != nil {
		return formats.RangeUnknown
	}
	if req.Satisfied(ver) && (!ver.Prerelease() || req.Prerelease()) {
		return formats.RangeHolds
	}
	return formats.RangeOutside
}
