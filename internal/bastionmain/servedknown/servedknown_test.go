package servedknown

import (
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
)

// TestR_BAS_140_ARegistrationLeavesDownloadsUnknownWhenOverdueOrLossy: a registration that reported within ServedOverdue and lost nothing
// within the period leaves the downloads known; one overdue, or one that lost a download at or after the period's start, does not.
// Unit, microseconds, no data.
func TestR_BAS_140_ARegistrationLeavesDownloadsUnknownWhenOverdueOrLossy(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	start := now.Add(-90 * 24 * time.Hour)
	why := Why([]Entry{
		{Bastion: "fresh", Reported: now.Add(-time.Minute), Lost: start.Add(-time.Hour)},
		{Bastion: "late", Reported: now.Add(-iface.ServedOverdue - time.Minute)},
		{Bastion: "lossy", Reported: now.Add(-time.Minute), Lost: start.Add(time.Hour)},
	}, now, start)
	if len(why) != 2 || !strings.Contains(why[0], "the Bastion late") || !strings.Contains(why[1], "the Bastion lossy distributes it and lost its count of download") {
		t.Fatalf("%q", why)
	}
	if got := Why([]Entry{{Bastion: "fresh", Reported: now}}, now, start); len(got) != 0 {
		t.Fatalf("a current registration left the downloads unknown: %q", got)
	}
}
