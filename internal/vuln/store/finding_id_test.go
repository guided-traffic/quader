package store

import (
	"testing"

	"github.com/google/uuid"
)

// TestR_VULN_020_FindingIDsRiseInTheOrderTheyAreMade holds the tie order of the findings list: the ids one replica makes, also
// within one millisecond, are UUIDv7s that rise, so findings an evaluation inserts in the order of their advisories keep that
// order where the list's sort ties.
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
