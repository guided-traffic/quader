package reread

import (
	"regexp"
	"slices"
	"testing"
)

// TestR_STOR_019_AMarkedFileIsDueForEachReleaseAndItsLimitsOnce: a file without a stamp is due; one this reader stamped is not; other limits
// and an older release's stamp are due, a newer release's is left alone, so that the replicas of two releases do not take turns while an
// upgrade rolls out. A build that is no release is equal to itself alone. The selection leaves out exactly the stamps that are not due.
// Unit, microseconds.
func TestR_STOR_019_AMarkedFileIsDueForEachReleaseAndItsLimitsOnce(t *testing.T) {
	type limits struct{ Entries int }
	r := NewReader("v0.412.0", limits{10})
	if !regexp.MustCompile(`^v0\.412\.0 [0-9a-f]{8}$`).MatchString(r.Stamp()) || r.Stamp() != NewReader("v0.412.0", limits{10}).Stamp() {
		t.Errorf("the stamp %q, want the release and the same eight digits for the same limits", r.Stamp())
	}
	dev := NewReader("dev", limits{10})
	for _, c := range []struct {
		name   string
		reader Reader
		stamp  string
		due    bool
	}{
		{"no stamp", r, "", true},
		{"its own", r, r.Stamp(), false},
		{"other limits", r, NewReader("v0.412.0", limits{11}).Stamp(), true},
		{"an older release", r, NewReader("v0.411.9", limits{10}).Stamp(), true},
		{"a newer release", r, NewReader("v0.413.0", limits{10}).Stamp(), false},
		{"a newer release with other limits", r, NewReader("v0.413.0", limits{11}).Stamp(), false},
		{"a build that is no release", r, dev.Stamp(), true},
		{"such a build and its own", dev, dev.Stamp(), false},
		{"such a build and a release's", dev, r.Stamp(), true},
	} {
		if got := c.reader.Due(c.stamp); got != c.due {
			t.Errorf("%s: due %t, want %t", c.name, got, c.due)
		}
		if got := c.reader.Settled([]string{c.stamp}); slices.Contains(got, c.stamp) == c.due {
			t.Errorf("%s: settled %q beside due %t", c.name, got, c.due)
		}
	}
}
