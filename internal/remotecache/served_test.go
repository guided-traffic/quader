package remotecache

import (
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// TestR_STOR_045_TheCacheCleanupHoldsWhileABastionsDownloadsAreUnknown: remote-cache-cleanup leaves a repository a Bastion distributes while that Bastion's reports are overdue,
// with the reason it reports; a row of a registration that reported in time and lost nothing within the period holds nothing (the
// statement only answers rows that hold, but the reason is decided again). Unit, microseconds, no data.
func TestR_STOR_045_TheCacheCleanupHoldsWhileABastionsDownloadsAreUnknown(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	start := now.Add(-90 * 24 * time.Hour)
	overdue := q.BastionServedUnknownRow{Bastion: "dmz-berlin", ReportedUs: now.Add(-iface.ServedOverdue - time.Minute).UnixMicro()}
	why := heldReason([]q.BastionServedUnknownRow{overdue}, now, start)
	if !strings.HasPrefix(why, "Cached files not removed: the Bastion dmz-berlin distributes it and last reported") {
		t.Fatalf("%q", why)
	}
	fresh := q.BastionServedUnknownRow{Bastion: "dmz-berlin", ReportedUs: now.Add(-time.Minute).UnixMicro()}
	if why := heldReason([]q.BastionServedUnknownRow{fresh}, now, start); why != "" {
		t.Fatalf("a current Bastion held the repository: %q", why)
	}
}
