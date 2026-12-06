package deb

import (
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/control"
	"github.com/guided-traffic/quader/internal/formats/deb/version"
)

var _ formats.DependencyRanges = (*Format)(nil)

// RangeHolds reads a relation's version constraint as APT and dpkg read it (R-API-086, Q-API-490): the stored form "op version" of a
// relation's parentheses, compared by dpkg's order (<< strictly earlier, <= earlier or equal, = equal, >= later or equal, >> strictly
// later); a relation without a constraint holds every version. v "" is a name a version provides without a version: by Debian Policy
// 7.5 it holds only a relation without a constraint. A constraint or a version that is no Debian version is unknown.
func (*Format) RangeHolds(rng, v string) formats.RangeVerdict {
	rng = strings.TrimSpace(rng)
	if v == "" {
		if rng == "" {
			return formats.RangeHolds
		}
		return formats.RangeOutside
	}
	if !ValidVersion(v) {
		return formats.RangeUnknown
	}
	if rng == "" {
		return formats.RangeHolds
	}
	op, want, err := control.ReadConstraint(rng)
	if err != nil || !ValidVersion(want) {
		return formats.RangeUnknown
	}
	c := version.Compare(v, want)
	var holds bool
	switch op {
	case "<<":
		holds = c < 0
	case "<=":
		holds = c <= 0
	case "=":
		holds = c == 0
	case ">=":
		holds = c >= 0
	case ">>":
		holds = c > 0
	default:
		return formats.RangeUnknown
	}
	if holds {
		return formats.RangeHolds
	}
	return formats.RangeOutside
}
