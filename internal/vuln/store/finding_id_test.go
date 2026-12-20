package store

import (
	"testing"

	"github.com/google/uuid"
)

// TestR_VULN_020_FindingIDsRiseInTheOrderTheyAreMade holds the order of findings that tie in the list's sort: the ids one replica
// makes, also within one millisecond, are UUIDv7s that rise.
func TestR_VULN_020_FindingIDsRiseInTheOrderTheyAreMade(t *testing.T) {
	last := ""
	for i := range 2000 {
		id := NewFindingID()
		u, err := uuid.Parse(id)
		if err != nil || u.Version() != 7 || u.Variant() != uuid.RFC4122 {
			t.Fatalf("id %d %q: not a UUIDv7 (%v)", i, id, err)
		}
		if id <= last {
			t.Fatalf("id %d %q does not follow %q", i, id, last)
		}
		last = id
	}
}
