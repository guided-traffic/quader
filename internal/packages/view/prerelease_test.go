package view

import (
	"context"
	"testing"
)

// flaggingAdapter is the fake format whose data marks a pre-release beside its number (Open VSX's flag).
type flaggingAdapter struct{ fakeAdapter }

func (flaggingAdapter) FlagsPrereleases() bool { return true }

// TestR_API_029_AFlaggedVersionIsAPreReleaseInTheListsAndTheLatest (Q-API-433, Q-ARCH-1507): for a format whose data marks a
// pre-release, the stored flag of the version rows is the answer: a version whose number is none (1.5.1) is a pre-release where a row of
// the package says so, in either of two package rows, and the latest version passes over it for the highest release. A format whose number
// alone says it is asked without a read. Unit, microseconds, no database.
func TestR_API_029_AFlaggedVersionIsAPreReleaseInTheListsAndTheLatest(t *testing.T) {
	a := flaggingAdapter{}
	pre := flaggedOf(a, map[int64]map[string]bool{2: {"1.5.1": true}}, []int64{1, 2})
	for v, want := range map[string]bool{"1.5.1": true, "1.4.0": false, "2.0.0-pre": true} {
		if got := pre(v); got != want {
			t.Errorf("%s is a pre-release %v, want %v", v, got, want)
		}
	}
	if flaggedOf(a, map[int64]map[string]bool{3: {"1.5.1": true}}, []int64{1, 2})("1.5.1") {
		t.Error("the flag of another package's row counts")
	}
	got, ok := latestOf(prereleaseAdapter{Adapter: a, pre: pre}, rowsOf("1.5.1", "1.4.0"))
	if !ok || got.Version != "1.4.0" {
		t.Errorf("the latest is %q, want the release 1.4.0 below the flagged 1.5.1", got.Version)
	}
	// The number's answer is asked without a read: a Service without a database answers it.
	s := &Service{}
	if p, err := s.prereleaseOf(context.Background(), fakeAdapter{}, []int64{1}); err != nil || p("1.5.1") || !p("2.0.0-pre") {
		t.Errorf("the answer of a format without a flag: err %v", err)
	}
	if !flags(a) || flags(fakeAdapter{}) {
		t.Error("the flag of the adapter is not read")
	}
}
