package oci

import (
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/helm/version"
)

var _ formats.DependencyRanges = (*Format)(nil)

// RangeHolds reads the `version` of a chart's dependency at oci:// against a tag as `helm dependency update` does (R-API-086, R-OCI-042,
// Q-OCI-13060). Of the format's artifacts only a Helm chart names dependencies.
//
//   - A version (`1.4.0`, `1.4`, `v1.4.0`) is the tag Helm asks for: that tag and no other, with `_` for the `+` a tag cannot hold.
//   - A range (`^1.0.0`, `>=1.2 <2`, `*`) chooses among the tags that are whole SemVer versions without a `v`; a pre-release only where the
//     range names one. A tag of any other form (`latest`, `1.4`, `v1.4.0`) is outside every range.
//   - No version, and a text Helm's library does not read (`latest`), are no constraint: unknown.
func (*Format) RangeHolds(rng, tag string) formats.RangeVerdict {
	c, err := version.ParseConstraint(rng)
	if err != nil {
		return formats.RangeUnknown
	}
	held := false
	if _, err := version.Parse(rng); err == nil {
		held = tag == strings.ReplaceAll(rng, "+", "_")
	} else {
		written := strings.ReplaceAll(tag, "_", "+")
		v, err := version.Parse(written)
		held = err == nil && v.Canonical() == written && c.Admits(v)
	}
	if held {
		return formats.RangeHolds
	}
	return formats.RangeOutside
}
