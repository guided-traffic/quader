package cluster

import (
	"math"
	"slices"
	"testing"
)

// TestR_ARCH_017_TheSettingsLocksAreTakenInOneOrder: LockSettings asks for every repository once and in ascending id order, whatever order and
// however often the caller names them, and refuses an id outside the int4 range of the lock's key. No database, microseconds.
func TestR_ARCH_017_TheSettingsLocksAreTakenInOneOrder(t *testing.T) {
	got, err := settingsKeys([]int64{9, 3, 9, math.MaxInt32, 1, 3})
	if want := []int32{1, 3, 9, math.MaxInt32}; err != nil || !slices.Equal(got, want) {
		t.Errorf("the keys are %v (%v), want %v", got, err, want)
	}
	for _, id := range []int64{0, -1, math.MaxInt32 + 1} {
		if keys, err := settingsKeys([]int64{5, id}); err == nil {
			t.Errorf("the id %d was accepted: %v", id, keys)
		}
	}
}
