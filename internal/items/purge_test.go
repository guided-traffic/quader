package items

import (
	"testing"
	"time"
)

// TestR_STOR_022_ThePauseAfterAFailedPurgeGrowsToADay: the next collection run tries a deletion again after its first failure, and each
// further failure doubles the pause, up to a day (Q-STOR-859).
func TestR_STOR_022_ThePauseAfterAFailedPurgeGrowsToADay(t *testing.T) {
	for n, want := range map[int]time.Duration{
		1: 15 * time.Minute, 2: 30 * time.Minute, 3: time.Hour, 7: 16 * time.Hour, 8: 24 * time.Hour, 1 << 30: 24 * time.Hour,
	} {
		if got := purgePause(n); got != want {
			t.Errorf("the pause after failure %d is %s, want %s", n, got, want)
		}
	}
}
