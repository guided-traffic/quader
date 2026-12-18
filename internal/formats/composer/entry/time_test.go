package entry

import (
	"testing"
	"time"
)

// R-COMPOSER-005: a kept time is read in each form the check takes and written in UTC; a time without a zone is UTC. Strings only.
func TestR_COMPOSER_005_AKeptTimeIsReadInUTC(t *testing.T) {
	for _, c := range []struct {
		in   string
		want string
		ok   bool
	}{
		{"2026-12-18", "2026-12-18T00:00:00Z", true},
		{"2026-12-18 10:00", "2026-12-18T10:00:00Z", true},
		{"2026-12-18 10:00:05", "2026-12-18T10:00:05Z", true},
		{"2026-12-18T10:00:05Z", "2026-12-18T10:00:05Z", true},
		{"2026-12-18T10:00:05.250+02:00", "2026-12-18T08:00:05.25Z", true},
		{"2026-12-18 10:00:05 -0130", "2026-12-18T11:30:05Z", true},
		{"2026-12-18 10:00:05 UTC", "2026-12-18T10:00:05Z", true},
		{"2026-02-31", "2026-03-03T00:00:00Z", true},
		{"2026-13-01", "", false},
		{"tomorrow", "", false},
		{"2026-12-18T10", "", false},
	} {
		got, ok := Time(c.in)
		if ok != c.ok || (ok && got.Format(time.RFC3339Nano) != c.want) {
			t.Errorf("Time(%q) = %s, %v; want %s, %v", c.in, got.Format(time.RFC3339Nano), ok, c.want, c.ok)
		}
	}
}
