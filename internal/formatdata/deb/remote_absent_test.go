package deb

import (
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/deb/rows"
)

// TestR_DEB_023_ARecordOfAnAbsentSuiteCountsForTheNotFoundPeriod: for a minute at least, as an RPM root's does, also where the remote keeps
// no missing file (Q-DEB-41). Microseconds, no data.
func TestR_DEB_023_ARecordOfAnAbsentSuiteCountsForTheNotFoundPeriod(t *testing.T) {
	now := time.Now()
	for _, c := range []struct {
		period, age time.Duration
		want        bool
	}{
		{0, 59 * time.Second, true},
		{0, time.Minute, false},
		{0, 48 * time.Hour, false},
		{2 * time.Second, 59 * time.Second, true},
		{5 * time.Minute, 4 * time.Minute, true},
		{5 * time.Minute, 5 * time.Minute, false},
	} {
		rel, absent := settledBy(rows.NameScope{NotFoundTTL: c.period},
			[]rows.Release{{Dir: "dists/testing", Document: rows.DocAbsent, StoredAt: now.Add(-c.age)}}, "dists/testing", now)
		if rel != nil || absent != c.want {
			t.Errorf("a period of %s, a record %s old: %+v, absent %t, want %t", c.period, c.age, rel, absent, c.want)
		}
	}
}

// TestR_DEB_023_AnAnswerWithoutATimeRecordsNoAbsentSuite: a record is as old as the upstream's answer, and an answer of no known time leaves
// none (Q-REPO-206350). Unit, microseconds, no data.
func TestR_DEB_023_AnAnswerWithoutATimeRecordsNoAbsentSuite(t *testing.T) {
	db := &states{}
	st := remoteStore{&group{o: Options{DB: db}}}
	for _, c := range []struct {
		asked time.Time
		want  int
	}{{time.Time{}, 0}, {time.Now(), 1}} {
		db.n = 0
		if err := st.RecordAbsent(t.Context(), 7, "dists/testing", "https://deb.example.com/debian/", c.asked); err != nil || db.n != c.want {
			t.Errorf("asked at %s: %v, %d transactions, want %d", c.asked, err, db.n, c.want)
		}
	}
}
