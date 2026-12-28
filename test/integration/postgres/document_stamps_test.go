//go:build integration

package postgres

import (
	"bytes"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// TestR_APK_018_TheReplicaThatDatesTheSameBytesSecondTakesTheFirstOnesDate: two replicas that both found no date for a document's new bytes
// write one after the other; the second write keeps the first one's date, so both answer one (formats/alpine.md Q-APK-45390). The row is
// moved an hour back between the writes, a date no clock gives. One cloned database, one row; about 0.1 s.
func TestR_APK_018_TheReplicaThatDatesTheSameBytesSecondTakesTheFirstOnesDate(t *testing.T) {
	_, _, admin := migrated(t, getStack(t))
	mustExec(t, admin, "SET search_path = quader, public")
	put := q.DocumentStampPutParams{Document: bytes.Repeat([]byte{1}, 32), Content: bytes.Repeat([]byte{2}, 32)}
	first, err := q.New(admin).DocumentStampPut(ctxT(t, 10*time.Second), put)
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, admin, "UPDATE document_stamps SET dated_at = dated_at - interval '1 hour'")
	second, err := q.New(admin).DocumentStampPut(ctxT(t, 10*time.Second), put)
	if want := first.Time.Add(-time.Hour); err != nil || !second.Time.Equal(want) {
		t.Fatalf("the second write dates the same bytes %v (%v), want the first one's %v", second.Time, err, want)
	}
}
