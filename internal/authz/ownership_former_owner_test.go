package authz

import (
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_AUTHZ_019_AnOwnerWithoutAnyRightOnTheRepositoryChangesNoOwners: an owner identity stays with a name after the principal
// lost every right on the repository (a member removed from the project keeps owning what it published through its own membership,
// a policy entry removed, the repository moved to another project). Adding an owner widens who may publish the name, removing the
// others locks the team out, so the owner path asks what a publish of the name asks, deploy on the coordinate, at the time of the
// change (AddOwnerTx and RemoveOwnerTx ask the same question while the name keeps an owner). Under a millisecond, no data.
func TestR_AUTHZ_019_AnOwnerWithoutAnyRightOnTheRepositoryChangesNoOwners(t *testing.T) {
	o, idx := newOwnershipEngine(t)
	k, _, err := o.keyOf(idx, publish("npm-internal", "@web/new-lib"))
	if err != nil {
		t.Fatal(err)
	}
	// dave published @web/new-lib while he was a member; the name's owner entry names him. No policy, role or group of the index
	// gives him anything on npm-internal any more.
	dave := userSub("user-dave", "dave")
	owners := []Owner{{Owner: "user:dave", principalID: "user-dave"}, {Owner: "group:team-web", principalID: idWeb}}

	if d := o.e.Decide(t.Context(), dave, metadata("npm-internal")); d.Outcome == Allow {
		t.Fatalf("the fixture gives dave read on npm-internal: %+v", d)
	}
	if d := o.e.Decide(t.Context(), dave, publish("npm-internal", "@web/new-lib")); d.Outcome == Allow {
		t.Fatalf("the fixture gives dave deploy on npm-internal: %+v", d)
	}
	err = o.changeAllowed(t.Context(), idx, dave, k, owners, false)
	if err == nil {
		t.Fatal("R-AUTHZ-019 a principal that can neither read nor publish to the repository adds and removes owners of a name in " +
			"it, because it is still named as an owner")
	}
	if e, ok := errs.As(err); !ok || e.Status() != 403 {
		t.Fatalf("the refusal is %v, want the 403 of any refused owner change", err)
	}
}
