package nuget

import (
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_API_086_NuGetRangeHoldsAsRestoreResolves: a dependency's range read as NuGet's restore reads it (Q-API-490): the interval
// notation, a bare version as an inclusive minimum, no range as any version, and a pre-release only for a range with a pre-release
// bound, as the .NET SDK 10.0.403 resolved them (NU1103 for 1.5.0-beta against `[1.0,2.0)`, `1.0` and no range); a floating or
// malformed range unknown. Unit, microseconds, strings.
func TestR_API_086_NuGetRangeHoldsAsRestoreResolves(t *testing.T) {
	f := &Format{}
	for _, c := range []struct {
		rng, v string
		want   formats.RangeVerdict
	}{
		{"[1.0,2.0)", "1.4.0", formats.RangeHolds},
		{"[1.0,2.0)", "2.0.0", formats.RangeOutside},
		{"[1.0,2.0]", "2.0.0", formats.RangeHolds},
		{"(1.0,2.0)", "1.0.0", formats.RangeOutside},
		{"1.0", "3.2.1", formats.RangeHolds},
		{"1.4.0", "1.3.9", formats.RangeOutside},
		{"[1.4.0]", "1.4.0", formats.RangeHolds},
		{"(,2.0)", "1.4.0", formats.RangeHolds},
		{"[2.0, )", "1.4.0", formats.RangeOutside},
		{"", "1.4.0", formats.RangeHolds},
		{"1.0", "1.0.0.1", formats.RangeHolds},
		// The pre-release rule of the restore: only a range with a pre-release bound takes one.
		{"[1.0,2.0)", "1.5.0-beta", formats.RangeOutside},
		{"1.0", "1.5.0-beta", formats.RangeOutside},
		{"", "1.5.0-beta", formats.RangeOutside},
		{"[1.0,2.0-0)", "1.5.0-beta", formats.RangeHolds},
		{"[1.5.0-alpha,2.0)", "1.5.0-beta", formats.RangeHolds},
		{"[1.5.0-alpha,2.0)", "1.4.0-beta", formats.RangeOutside},
		// No range NuGet reads in a dependency: floating, malformed.
		{"1.*", "1.4.0", formats.RangeUnknown},
		{"[1.0,2.0", "1.4.0", formats.RangeUnknown},
		{"[2.0,1.0]", "1.4.0", formats.RangeUnknown},
		{"[1.0,2.0)", "not-a-version", formats.RangeUnknown},
	} {
		if got := f.RangeHolds(c.rng, c.v); got != c.want {
			t.Errorf("RangeHolds(%q, %q) = %v, want %v", c.rng, c.v, got, c.want)
		}
	}
}
