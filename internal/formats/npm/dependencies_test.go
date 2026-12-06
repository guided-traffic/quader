package npm

import (
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_API_086_NpmRangeHoldsAsNpmInstalls: a dependency's range read as npm reads it (Q-API-490): node-semver's loose ranges, the
// pre-release rule of satisfies without includePrerelease, `""` as `*`, and a spec that is no range (a dist-tag, an address) unknown.
// Unit, microseconds, strings.
func TestR_API_086_NpmRangeHoldsAsNpmInstalls(t *testing.T) {
	f := &Format{}
	for _, c := range []struct {
		rng, v string
		want   formats.RangeVerdict
	}{
		{"^1.4.0", "1.4.0", formats.RangeHolds},
		{"^1.4.0", "1.9.3", formats.RangeHolds},
		{"^1.4.0", "2.0.0", formats.RangeOutside},
		{"^2.0.0", "1.4.0", formats.RangeOutside},
		{"~1.4.0", "1.5.0", formats.RangeOutside},
		{">=1.8.0 <3", "2.0.0", formats.RangeHolds},
		{"1.x || >=3", "3.1.0", formats.RangeHolds},
		{"1.x || >=3", "2.1.0", formats.RangeOutside},
		{"1.0.0 - 1.4.0", "1.4.0", formats.RangeHolds},
		{"", "0.1.0", formats.RangeHolds},
		{"*", "7.0.0", formats.RangeHolds},
		// The pre-release rule: a pre-release holds only beside a comparator of its release that names one.
		{"^2.0.0", "2.1.0-beta.1", formats.RangeOutside},
		{"", "2.1.0-beta.1", formats.RangeOutside},
		{"^2.1.0-beta.0", "2.1.0-beta.1", formats.RangeHolds},
		{">=2.1.0-beta.0 <3", "2.2.0-beta.1", formats.RangeOutside},
		// Loose mode, as npm-package-arg reads a spec: "=" and a space before a version, a pre-release without its hyphen.
		{"=1.4.0", "1.4.0", formats.RangeHolds},
		{">= 1.4.0", "1.5.0", formats.RangeHolds},
		{"1.4.0beta", "1.4.0-beta", formats.RangeHolds},
		// No range: a dist-tag, git, a file, a URL.
		{"latest", "1.4.0", formats.RangeUnknown},
		{"next", "1.4.0", formats.RangeUnknown},
		{"github:acme/lib#v1", "1.4.0", formats.RangeUnknown},
		{"file:../lib", "1.4.0", formats.RangeUnknown},
		{"https://example.org/lib-1.4.0.tgz", "1.4.0", formats.RangeUnknown},
		// A version on the page that is no SemVer version is held against nothing.
		{"^1.0.0", "not-a-version", formats.RangeUnknown},
	} {
		if got := f.RangeHolds(c.rng, c.v); got != c.want {
			t.Errorf("RangeHolds(%q, %q) = %v, want %v", c.rng, c.v, got, c.want)
		}
	}
}
