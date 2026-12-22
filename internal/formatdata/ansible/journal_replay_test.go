package ansible

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/jobs"
)

// TestR_ANS_029_TheReplayOfAClearingLiftsWhatTheClearingLifted: the replay of ansible.tombstone.cleared decides from the archive a
// restore's clearing names, the tombstone's digest and the live archives of the number (Q-ANS-170, Q-ANS-171). A restore's clearing lifts
// the withholding of its own bytes when they are stored live and keeps the tombstone while they lie in the trash can; an administrator's
// clearing frees the number, lifts a live archive of other bytes, and never serves the deleted bytes again. Unit, no data; microseconds.
func TestR_ANS_029_TheReplayOfAClearingLiftsWhatTheClearingLifted(t *testing.T) {
	x, y := bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32)
	for _, c := range []struct {
		name     string
		restored []byte
		live     [][]byte
		want     clearing
	}{
		{"a restore's clearing, its archive live", x, [][]byte{x}, clearLift},
		{"a restore's clearing, its archive in the trash can", x, nil, clearKeepTrashed},
		{"a restore's clearing of other bytes than the tombstone's", y, [][]byte{y}, clearForeign},
		{"an administrator's clearing, the deleted archive in the trash can", nil, nil, clearFree},
		{"an administrator's clearing, the deleted archive live again", nil, [][]byte{x}, clearKeepDeleted},
		{"an administrator's clearing, other bytes published after it", nil, [][]byte{y}, clearLift},
		{"an administrator's clearing, the deleted bytes beside other bytes", nil, [][]byte{y, x}, clearKeepDeleted},
	} {
		if got := clearingOf(c.restored, x, c.live); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
	// The two entries as the clearings write them: an administrator's names no archive.
	for _, c := range []struct {
		raw  string
		want clearing
	}{
		{`{"repository": 1, "name": "acme.tools", "version": "1.0.0", "actorId": "638994ea-34b8-4b7f-a4c1-000000000001"}`, clearKeepDeleted},
		{`{"repository": 1, "name": "acme.tools", "version": "1.0.0", "stored": "1.0.0", "restored": "` + strings.Repeat("01", 32) + `"}`, clearLift},
	} {
		e, why := decode(json.RawMessage(c.raw), false)
		if why != "" {
			t.Fatalf("%s: %s", c.raw, why)
		}
		if got := clearingOf(e.restoredSum(), x, [][]byte{x}); got != c.want {
			t.Errorf("%s: %d, want %d", c.raw, got, c.want)
		}
	}
	// The lift's job is the narrowed reindex of the repository, a kind the replay's queue takes (jobs.DeclaredQueue, Q-ARCH-1515).
	spec := missingSpec(7, "", 0)
	if spec.Kind != ReindexJobKind || spec.DedupKey != "index:7" || spec.TargetKey != "7" || spec.Args != (ReindexArgs{Missing: true}) {
		t.Errorf("the lift's job: %+v", spec)
	}
	if !slices.ContainsFunc(jobs.Declared(), func(k jobs.Kind) bool { return k.Name() == spec.Kind }) {
		t.Errorf("%s is not declared, so the replay's queue refuses it", spec.Kind)
	}
}
