package usage

import (
	"testing"
	"time"
)

// The usage buffer of a Bastion replica (R-LIM-045, Q-LIM-308): rows of bytes, no other data.

var at = time.Date(2026, 11, 26, 12, 7, 30, 0, time.UTC)

// TestR_LIM_045_TheUsageReportIsBoundedAndFoldsTheRestIntoAnOverflowRow: a buffer of two rows keeps the first two keys, folds the
// requests of three more subjects (one of them twice) into one overflow row per repository and kind that counts three subjects, and
// the report it drains passes the interface's bounds.
func TestR_LIM_045_TheUsageReportIsBoundedAndFoldsTheRestIntoAnOverflowRow(t *testing.T) {
	b := New(2)
	for _, s := range []string{"anonymous:203.0.113.1", "user:u1", "anonymous:203.0.113.2", "anonymous:203.0.113.3", "anonymous:203.0.113.2", "anonymous:203.0.113.4"} {
		b.Add(Delta{At: at, Subject: s, Repository: "web/npm-all", Rules: []string{"r1"}, Requests: 1, Cached: 10})
	}
	b.Add(Delta{At: at, Subject: "user:u1", Repository: "web/npm-all", Rules: []string{"r1"}, Limited: "cachedBytesPerHour"})
	b.Add(Delta{At: at, Subject: "user:u1", Requests: 1}) // no repository: counted in the budgets, no row
	rep := b.Drain()
	rep.Stream, rep.Sequence = "0193a0c4-0000-4000-8000-000000000001", 1 // the reporter numbers what it sends
	if err := rep.Validate(); err != nil {
		t.Fatal(err)
	}
	if rep.BucketSeconds != 300 || len(rep.Rows) != 2 || len(rep.Overflow) != 1 {
		t.Fatalf("report %+v", rep)
	}
	o := rep.Overflow[0]
	if o.SubjectKind != "anonymous" || o.Subjects != 3 || o.Requests != 4 || o.CachedBytes != 40 || !o.BucketStart.Equal(time.Date(2026, 11, 26, 12, 5, 0, 0, time.UTC)) {
		t.Fatalf("overflow %+v", o)
	}
	for _, r := range rep.Rows {
		if r.Subject == "user:u1" && r.Limited["cachedBytesPerHour"] != 1 {
			t.Fatalf("the user's row %+v", r)
		}
	}
	if b.Len() != 0 {
		t.Fatal("a drain leaves the buffer empty")
	}
}
