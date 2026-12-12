package pypi

import (
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pypi/pep440"
)

var _ formats.DependencyRanges = (*Format)(nil)

// RangeHolds reads a dependency's range as pip reads the specifier set of a Requires-Dist line (R-API-086, R-PYPI-023): PEP 440's
// match with its rule for one candidate, so a pre-release holds only where an inclusive clause names one, and no range holds every final
// release. The row of a direct reference (`name @ url`, stored as "@ <url>") names no version, and a set PEP 440 does not read holds none
// it could be judged against. A marker or an extra is not part of the range and changes nothing.
func (*Format) RangeHolds(rng, v string) formats.RangeVerdict {
	rng = strings.TrimSpace(rng)
	if strings.HasPrefix(rng, "@") {
		return formats.RangeUnknown
	}
	set, err := pep440.ParseSpecifiers(rng)
	if err != nil {
		return formats.RangeUnknown
	}
	ver, err := pep440.Parse(v)
	if err != nil {
		return formats.RangeUnknown
	}
	if set.Admits(ver) {
		return formats.RangeHolds
	}
	return formats.RangeOutside
}
