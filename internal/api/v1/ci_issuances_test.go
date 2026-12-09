package v1

import (
	"encoding/json"
	"testing"

	"github.com/guided-traffic/quader/internal/ci"
)

// R-CI-020: an issuance record shows its bundle's groups with their names, null for a group deleted since, and an empty list, never
// null, for a record without a group.
func TestR_CI_020_AnIssuanceShowsItsGroupsByName(t *testing.T) {
	body := func(groups []ci.IssuanceGroup) string {
		raw, err := json.Marshal(issuanceBody(ci.Issuance{TokenID: "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a10", Groups: groups}).Groups)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	got := body([]ci.IssuanceGroup{{ID: "g1", Name: "release-managers"}, {ID: "g2"}})
	if want := `[{"fromClaim":false,"id":"g1","name":"release-managers"},{"fromClaim":false,"id":"g2","name":null}]`; got != want {
		t.Errorf("groups %s, want %s", got, want)
	}
	if got := body(nil); got != `[]` {
		t.Errorf("no group: %s", got)
	}
}
