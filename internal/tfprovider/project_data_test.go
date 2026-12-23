package tfprovider

import "testing"

// TestR_AUTHZ_026_WithheldOwnersReadAsAnEmptyList: the data source keeps a list where the API names no Owner, also where it answers
// null because the token is not told them; never a null list, on which a configuration's length() or for would fail.
func TestR_AUTHZ_026_WithheldOwnersReadAsAnEmptyList(t *testing.T) {
	if got := ownerValues(nil); got == nil || len(got) != 0 {
		t.Errorf("withheld: %#v, want an empty list", got)
	}
	if got := ownerValues(&[]string{}); got == nil || len(got) != 0 {
		t.Errorf("none: %#v, want an empty list", got)
	}
	if got := ownerValues(&[]string{"group:web-leads", "user:olga"}); len(got) != 2 || got[1].ValueString() != "user:olga" {
		t.Errorf("two Owners: %v", got)
	}
}
