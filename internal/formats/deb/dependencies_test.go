package deb

import (
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_API_086_DebRangeHoldsAsDpkgCompares: a relation's version constraint read as dpkg reads it (Q-API-490): the five operators and
// the two obsolete ones, dpkg's order with epochs and the tilde, no constraint holding every version, a name provided without a version
// (v "") holding only a relation without one (Debian Policy 7.5), and a malformed constraint unknown. Unit, microseconds, strings.
func TestR_API_086_DebRangeHoldsAsDpkgCompares(t *testing.T) {
	f := &Format{}
	for _, c := range []struct {
		rng, v string
		want   formats.RangeVerdict
	}{
		{">= 2.0", "2.0-1", formats.RangeHolds},
		{">= 2.0", "1.9-3", formats.RangeOutside},
		{"<< 2.0", "2.0~rc1-1", formats.RangeHolds},
		{"<< 2.0", "2.0", formats.RangeOutside},
		{"<= 2.0-1", "2.0-1", formats.RangeHolds},
		{">> 2.0-1", "2.0-1", formats.RangeOutside},
		{">> 2.0-1", "2.0-1.1", formats.RangeHolds},
		{"= 2.10-3", "0:2.10-3", formats.RangeHolds},
		{"= 2.10-3", "1:2.10-3", formats.RangeOutside},
		{">= 1:1.0", "9.9", formats.RangeOutside},
		{"< 2.0", "1.0", formats.RangeHolds},
		{"> 2.0", "2.0", formats.RangeHolds},
		{"", "2.0-1", formats.RangeHolds},
		// A name provided without a version holds only a relation without a constraint.
		{"", "", formats.RangeHolds},
		{">= 1.0", "", formats.RangeOutside},
		// No constraint dpkg reads.
		{"2.0", "2.0", formats.RangeUnknown},
		{">= ", "2.0", formats.RangeUnknown},
		{">= 2.0", "not a version", formats.RangeUnknown},
	} {
		if got := f.RangeHolds(c.rng, c.v); got != c.want {
			t.Errorf("RangeHolds(%q, %q) = %v, want %v", c.rng, c.v, got, c.want)
		}
	}
}
