package npm

import (
	"strings"
	"testing"
)

// TestR_NPM_009_TheMergedRevisionIsRecognisedByItsForm: the synthetic _rev of a merged document starts with "0-", which no local
// revision does (rev_seq starts at 1), so a write recognises it without the merge (Q-NPM-68 (d)); every other revision is left to the
// exact check.
func TestR_NPM_009_TheMergedRevisionIsRecognisedByItsForm(t *testing.T) {
	merged := MergedRev([32]byte{7, 0xab})
	if merged != "0-07ab"+strings.Repeat("0", 28) || !isMergedRev(merged) {
		t.Fatalf("MergedRev = %q, recognised %v", merged, isMergedRev(merged))
	}
	for _, rev := range []string{
		Rev(1, 2, 1), Rev(1, 2, 1<<32), "1-" + merged[2:], "0-" + strings.Repeat("a", 31), "0-" + strings.Repeat("A", 32),
		"0-" + strings.Repeat("g", 32), "0-" + strings.Repeat("a", 33), "", "0-", "undefined",
	} {
		if isMergedRev(rev) {
			t.Errorf("%q is taken for a merged revision", rev)
		}
	}
}
