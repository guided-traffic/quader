package repository

import "testing"

// TestR_REPO_011_OnlyTheDescriptionAndTheNotesChangeNothingServed: an update of the description, of the administrator's notes or of both
// leaves serving_version; one that changes anything else beside them, or a member nobody listed, raises it. Unit, no data.
func TestR_REPO_011_OnlyTheDescriptionAndTheNotesChangeNothingServed(t *testing.T) {
	for _, c := range []struct {
		changes []string
		want    bool
	}{
		{[]string{"description"}, false},
		{[]string{"adminNotes"}, false},
		{[]string{"adminNotes", "description"}, false},
		{[]string{"description", "excludePatterns"}, true},
		{[]string{"adminNotes", "remote"}, true},
		{[]string{"visibility"}, true},
		{[]string{"bastions"}, true},
		{[]string{"a member of a later version"}, true},
	} {
		if got := changesServing(c.changes); got != c.want {
			t.Errorf("changesServing(%q) = %v, want %v", c.changes, got, c.want)
		}
	}
}
