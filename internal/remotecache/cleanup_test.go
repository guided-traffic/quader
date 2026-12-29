package remotecache

import "testing"

// TestR_STOR_045_AChangedPeriodIsNotTheRuns: a batch is removed only while the repository's period is the one the run started it with. Unit,
// microseconds.
func TestR_STOR_045_AChangedPeriodIsNotTheRuns(t *testing.T) {
	for name, c := range map[string]struct {
		stored []int32
		want   bool
	}{
		"the same": {[]int32{48}, true}, "longer": {[]int32{200}, false}, "shorter": {[]int32{24}, false}, "none any more": {[]int32{0}, false},
		"the repository is gone": {nil, false},
	} {
		if got := samePeriod(c.stored, 48); got != c.want {
			t.Errorf("%s: %t, want %t", name, got, c.want)
		}
	}
}
