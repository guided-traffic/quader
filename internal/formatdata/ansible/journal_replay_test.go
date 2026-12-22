package ansible

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/jobs"
)

// TestR_ANS_029_TheReplayOfAClearingFreesTheNumberTheSourceFreed: the replay of ansible.tombstone.cleared decides from the digest of the
// cleared tombstone, the one the restored database holds, and the live archives of the number (Q-ANS-172). It clears the tombstone the
// source cleared and no other, lists a live archive of other bytes that the tombstone withheld, and keeps the tombstone whose own bytes
// are live: at the source they were not when it was cleared. Both events carry one entry; one without a digest is refused. Unit, no
// data; microseconds.
func TestR_ANS_029_TheReplayOfAClearingFreesTheNumberTheSourceFreed(t *testing.T) {
	x, y := bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32)
	for _, c := range []struct {
		name    string
		cleared []byte
		live    [][]byte
		want    clearing
	}{
		{"no archive is live", x, nil, clearFree},
		{"an archive of other bytes is live", x, [][]byte{y}, clearList},
		{"the deleted archive is live", x, [][]byte{x}, clearKeep},
		{"the deleted archive is live beside other bytes", x, [][]byte{y, x}, clearKeep},
		{"the tombstone is a later deletion's", y, nil, clearForeign},
	} {
		if got := clearingOf(c.cleared, x, c.live); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
	for _, c := range []struct {
		name, raw string
		ok        bool
	}{
		{"an entry", `{"repository": 1, "name": "acme.tools", "version": "1.0.0", "sha256": "` + strings.Repeat("01", 32) + `"}`, true},
		{"no digest", `{"repository": 1, "name": "acme.tools", "version": "1.0.0"}`, false},
		{"no collection", `{"repository": 1, "name": "tools", "version": "1.0.0", "sha256": "` + strings.Repeat("01", 32) + `"}`, false},
		{"no repository", `{"name": "acme.tools", "version": "1.0.0", "sha256": "` + strings.Repeat("01", 32) + `"}`, false},
	} {
		if _, why := decode(json.RawMessage(c.raw)); (why == "") != c.ok {
			t.Errorf("%s: %q", c.name, why)
		}
	}
	// The listing's job is the narrowed reindex of the repository, a kind the replay's queue takes (jobs.DeclaredQueue, Q-ARCH-1515).
	spec := missingSpec(7, "", 0)
	if spec.Kind != ReindexJobKind || spec.DedupKey != "index:7" || spec.TargetKey != "7" || spec.Args != (ReindexArgs{Missing: true}) {
		t.Errorf("the job: %+v", spec)
	}
	if !slices.ContainsFunc(jobs.Declared(), func(k jobs.Kind) bool { return k.Name() == spec.Kind }) {
		t.Errorf("%s is not declared, so the replay's queue refuses it", spec.Kind)
	}
}
