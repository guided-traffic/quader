package v1

import (
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
)

// TestR_AUTHZ_019_WhoAddedAnOwnerIsNamedToInternalCallers: the owners view names who added an owner where the audience is internal
// (Q-AUTHZ-1142), and shows the rest to every reader.
func TestR_AUTHZ_019_WhoAddedAnOwnerIsNamedToInternalCallers(t *testing.T) {
	added := authz.Owner{Owner: "user:bob", Display: "bob", Reason: "added", AddedAt: time.Unix(1, 0), AddedBy: "user:ada"}
	claimed := added
	claimed.Reason, claimed.AddedBy = "first-publish", ""
	for name, c := range map[string]struct {
		owner authz.Owner
		names bool
		want  string
	}{
		"an outside reader":                  {added, false, ""},
		"an internal reader":                 {added, true, "user:ada"},
		"a claim by publish, which has none": {claimed, true, ""},
	} {
		got := packageOwnerOf(c.owner, c.names)
		by := ""
		if got.AddedBy != nil {
			by = *got.AddedBy
		}
		if by != c.want || (c.want == "") != (got.AddedBy == nil) {
			t.Errorf("%s: addedBy = %q, want %q", name, by, c.want)
		}
		if got.Owner != c.owner.Owner || got.Display != c.owner.Display || string(got.Reason) != c.owner.Reason || !got.AddedAt.Equal(c.owner.AddedAt) {
			t.Errorf("%s: %+v", name, got)
		}
	}
}
