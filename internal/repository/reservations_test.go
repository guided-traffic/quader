package repository

import (
	"encoding/json"
	"slices"
	"strconv"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_REPO_023_AReservationIsAManualClaimWithOwners: the reservation of a claim in a write (R-AUTHZ-018 rule 1, the owner's
// #32-D1) is parsed with its claim and bounded; the difference of a replace says which claims become and stop being reservations
// and which owners come and go; the event names them, bounded; the journal entry carries what narrows (a reservation created, an
// owner removed) and not what widens; an owner's 422 lands at its index. Unit tier, no data, under 50 ms.
func TestR_REPO_023_AReservationIsAManualClaimWithOwners(t *testing.T) {
	cat := testCatalog()
	team := ClaimOwner{Owner: "group:team-web", PrincipalID: "0198a000-0000-7000-8000-00000000000a", id: "o1"}
	lead := ClaimOwner{Owner: "user:lead", PrincipalID: "0198a000-0000-7000-8000-00000000000b", id: "o2"}
	ci := ClaimOwner{Owner: "ci:gl:repo:4711", CIIssuerID: "0198a000-0000-7000-8000-00000000000c", CIRepositoryID: "4711", id: "o3"}

	t.Run("R-REPO-023 a reservation is parsed with its claim, at most 100 owners", func(t *testing.T) {
		many := make([]string, MaxReservationOwners+1)
		for i := range many {
			many[i] = "user:u" + strconv.Itoa(i)
		}
		v := &validation{}
		w := parseClaimInput(cat, "npm", ClaimInput{Claims: []ClaimEntry{
			{Pattern: "@acme/*", Reservation: &ReservationEntry{Owners: []string{"group:team-web"}}},
			{Pattern: "@partner/*"},
			{Pattern: "@big/*", Reservation: &ReservationEntry{Owners: many}},
		}}, v)
		if got := w.reserve["@acme/*"]; !slices.Equal(got, []string{"group:team-web"}) {
			t.Fatalf("reserve %v", w.reserve)
		}
		if _, ok := w.reserve["@partner/*"]; ok {
			t.Fatal("a claim without a reservation carries one")
		}
		if len(v.fields) != 1 || v.fields[0].Pointer != "/claims/2/reservation/owners" || v.fields[0].Code != errs.FieldOutOfRange {
			t.Fatalf("fields %+v", v.fields)
		}
		if w.index["@partner/*"] != 1 {
			t.Fatalf("index %v", w.index)
		}
	})

	want := wantClaims{
		scope: map[string]string{"@a/*": ScopeMembers, "@b/*": ScopeMembers, "@c/*": ScopeMembers, "@d/*": ScopeMembers},
		order: []string{"@a/*", "@b/*", "@c/*", "@d/*"},
	}
	stored := map[string][]ClaimOwner{"@b/*": {team}, "@c/*": {team, lead}, "@gone/*": {team}}
	wanted := map[string][]ClaimOwner{"@a/*": {team, ci}, "@c/*": {team, ci}}
	d := diffReservations(want, wanted, stored, []string{"@gone/*", "@plain/*"})

	t.Run("R-REPO-023 the difference of a replace", func(t *testing.T) {
		if !slices.Equal(d.reserved, []string{"@a/*"}) || !slices.Equal(d.unreserved, []string{"@b/*"}) || !slices.Equal(d.gone, []string{"@gone/*"}) {
			t.Fatalf("reserved %v unreserved %v gone %v", d.reserved, d.unreserved, d.gone)
		}
		var added, removed []string
		for _, c := range d.ownersAdded {
			added = append(added, c.pattern+" "+c.owner.Owner)
		}
		for _, c := range d.ownersRemoved {
			removed = append(removed, c.pattern+" "+c.owner.Owner)
		}
		if !slices.Equal(added, []string{"@a/* group:team-web", "@a/* ci:gl:repo:4711", "@c/* ci:gl:repo:4711"}) || !slices.Equal(removed, []string{"@c/* user:lead"}) {
			t.Fatalf("added %v removed %v", added, removed)
		}
		if !d.changes() || (reservationDiff{gone: []string{"@x/*"}}).changes() {
			t.Fatal("changes()")
		}
		if same := diffReservations(want, stored, stored, nil); same.changes() {
			t.Fatalf("an unchanged set changes %+v", same)
		}
	})

	t.Run("R-AUTHZ-031 the journal brings back what narrows and nothing that widens", func(t *testing.T) {
		reserved, removed := d.journal()
		if len(reserved) != 1 || reserved[0].Pattern != "@a/*" || len(reserved[0].Owners) != 2 ||
			reserved[0].Owners[1] != (journalOwner{CIIssuerID: "0198a000-0000-7000-8000-00000000000c", CIRepositoryID: "4711"}) {
			t.Fatalf("reserved %+v", reserved)
		}
		if len(removed) != 1 || removed[0].Pattern != "@c/*" || removed[0].PrincipalID != "0198a000-0000-7000-8000-00000000000b" {
			t.Fatalf("removed %+v", removed)
		}
		raw, _ := json.Marshal(claimsEntry{RepositoryID: "7", Key: "it/npm", Source: SourceManual, Added: []claimChange{}, Reserved: reserved, OwnersRemoved: removed})
		var back claimsEntry
		if err := json.Unmarshal(raw, &back); err != nil || readReservationsEntry(back) != "" {
			t.Fatalf("the entry does not read back: %v %q", err, readReservationsEntry(back))
		}
		for name, bad := range map[string]claimsEntry{
			"an owner with two identities":  {Reserved: []journalReservation{{Pattern: "@a/*", Owners: []journalOwner{{PrincipalID: "0198a000-0000-7000-8000-000000000001", CIIssuerID: "0198a000-0000-7000-8000-000000000002", CIRepositoryID: "1"}}}}},
			"an owner with none":            {OwnersRemoved: []journalOwnerRemoval{{Pattern: "@a/*"}}},
			"a pattern that does not parse": {Reserved: []journalReservation{{Pattern: "@a/*x*", Owners: []journalOwner{}}}},
		} {
			if readReservationsEntry(bad) == "" {
				t.Errorf("R-AUTHZ-031 %s reads as valid", name)
			}
		}
	})

	t.Run("R-REPO-023 the event names the changes, bounded", func(t *testing.T) {
		ev := d.event()
		if ev == nil || !slices.Equal(ev.Reserved, []string{"@a/*"}) || !slices.Equal(ev.Unreserved, []string{"@b/*", "@gone/*"}) ||
			len(ev.OwnersAdded) != 3 || len(ev.OwnersRemoved) != 1 || ev.OwnersAddedOmitted != 0 {
			t.Fatalf("event %+v", ev)
		}
		if (reservationDiff{}).event() != nil {
			t.Fatal("a write without reservations names them")
		}
		big := reservationDiff{ownersAdded: make([]ownerChange, eventOwnerBound+5)}
		if ev := big.event(); len(ev.OwnersAdded) != eventOwnerBound || ev.OwnersAddedOmitted != 5 {
			t.Fatalf("bounded: %d, %d omitted", len(ev.OwnersAdded), ev.OwnersAddedOmitted)
		}
	})

	t.Run("R-AUTHZ-019 an owner's 422 lands at the owner's index, another error ends the write", func(t *testing.T) {
		v := &validation{}
		problem := errs.E(errs.Invalid, errs.CodeValidation, "x", errs.WithFields(errs.InvalidValue("/owner", errs.ReasonUnknown, "No principal user:ghost exists.")))
		if !placeOwnerProblem(v, "/claims/0/reservation/owners/1", problem) || v.fields[0].Pointer != "/claims/0/reservation/owners/1" || v.fields[0].Rule() != errs.ReasonUnknown.String() {
			t.Fatalf("fields %+v", v.fields)
		}
		if !placeOwnerProblem(v, "/claims/0/reservation/owners/2", errs.E(errs.Unprocessable, errs.CodePrincipalNotAllowed, "anonymous")) || v.fields[1].Rule() != errs.CodePrincipalNotAllowed {
			t.Fatalf("fields %+v", v.fields)
		}
		if placeOwnerProblem(v, "/x", errs.E(errs.Internal, errs.CodeInternal, "")) {
			t.Fatal("a 500 became a field")
		}
	})

	// R-API-009: the resolution refuses an owner as a whole with principal_not_allowed alone, a code the census of the screens'
	// words reads; a 422 of another code without a member is handed on as it is, never forwarded into a member it names nothing of.
	t.Run("R-API-009 an owner is refused as a whole only with principal_not_allowed", func(t *testing.T) {
		v := &validation{}
		if placeOwnerProblem(v, "/claims/0/reservation/owners/0", errs.E(errs.Unprocessable, errs.CodeReservedName, "reserved")) || len(v.fields) != 0 {
			t.Fatalf("a 422 of another code without a member became a field: %+v", v.fields)
		}
		if !placeOwnerProblem(v, "/claims/0/reservation/owners/0", errs.E(errs.Unprocessable, errs.CodePrincipalNotAllowed, "a Bastion")) ||
			len(v.fields) != 1 || v.fields[0].Problem != errs.CodePrincipalNotAllowed || v.fields[0].Pointer != "/claims/0/reservation/owners/0" {
			t.Fatalf("fields %+v", v.fields)
		}
	})
}
