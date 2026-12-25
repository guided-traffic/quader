package repository

import (
	"encoding/json"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/qname"
)

// TestR_REPO_023_AReservationIsAManualClaimWithOwners: the reservation of a claim in a write (R-AUTHZ-018 rule 1, the owner's
// #32-D1) is parsed with its claim and bounded; the difference of a replace says which claims become and stop being reservations
// and which owners come and go; the event names them; the journal entry carries what narrows (a reservation created, an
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
		}}, 0, v)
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
			added = append(added, c.pattern+" "+strings.Join(referencesOf(c.pattern, c.owners).Owners, " "))
		}
		for _, c := range d.ownersRemoved {
			removed = append(removed, c.pattern+" "+strings.Join(referencesOf(c.pattern, c.owners).Owners, " "))
		}
		if !slices.Equal(added, []string{"@a/* group:team-web ci:gl:repo:4711", "@c/* ci:gl:repo:4711"}) || !slices.Equal(removed, []string{"@c/* user:lead"}) {
			t.Fatalf("added %v removed %v", added, removed)
		}
		if !d.changes() || (reservationDiff{gone: []string{"@x/*"}}).changes() {
			t.Fatal("changes()")
		}
		if same := diffReservations(want, stored, stored, nil); same.changes() {
			t.Fatalf("an unchanged set changes %+v", same)
		}
	})

	parts, err := cutClaims(eventBounds, Repository{ID: "7", Name: qname.Repo{Project: "it", Key: "npm"}}, claimsRecord{source: SourceManual, reservations: d})
	if err != nil || len(parts) != 1 {
		t.Fatalf("%d events, %v", len(parts), err)
	}

	t.Run("R-AUTHZ-031 the journal brings back what narrows and nothing that widens", func(t *testing.T) {
		reserved, removed := parts[0].entry.Reserved, parts[0].entry.OwnersRemoved
		if len(reserved) != 1 || reserved[0].Pattern != "@a/*" || len(reserved[0].Owners) != 2 ||
			reserved[0].Owners[1] != (journalOwner{CIIssuerID: "0198a000-0000-7000-8000-00000000000c", CIRepositoryID: "4711"}) {
			t.Fatalf("reserved %+v", reserved)
		}
		if len(removed) != 1 || removed[0].Pattern != "@c/*" || len(removed[0].Owners) != 1 ||
			removed[0].Owners[0].PrincipalID != "0198a000-0000-7000-8000-00000000000b" {
			t.Fatalf("removed %+v", removed)
		}
		raw, _ := json.Marshal(parts[0].entry)
		var back claimsEntry
		if err := json.Unmarshal(raw, &back); err != nil || readReservationsEntry(back) != "" {
			t.Fatalf("the entry does not read back: %v %q", err, readReservationsEntry(back))
		}
		for name, bad := range map[string]claimsEntry{
			"an owner with two identities":  {Reserved: []journalOwners{{Pattern: "@a/*", Owners: []journalOwner{{PrincipalID: "0198a000-0000-7000-8000-000000000001", CIIssuerID: "0198a000-0000-7000-8000-000000000002", CIRepositoryID: "1"}}}}},
			"an owner with none":            {OwnersRemoved: []journalOwners{{Pattern: "@a/*", Owners: []journalOwner{{}}}}},
			"more owners than one holds":    {OwnersRemoved: []journalOwners{{Pattern: "@a/*", Owners: slices.Repeat([]journalOwner{{PrincipalID: "0198a000-0000-7000-8000-000000000001"}}, MaxReservationOwners+1)}}},
			"more patterns than an event":   {OwnersRemoved: slices.Repeat([]journalOwners{{Pattern: "@a/*"}}, 1001)},
			"a pattern that does not parse": {Reserved: []journalOwners{{Pattern: "@a/*x*", Owners: []journalOwner{}}}},
		} {
			if readReservationsEntry(bad) == "" {
				t.Errorf("R-AUTHZ-031 %s reads as valid", name)
			}
		}
	})

	t.Run("R-REPO-023 the event names every change, the owners by pattern", func(t *testing.T) {
		want := &reservationEvent{
			Reserved: []string{"@a/*"}, Unreserved: []string{"@b/*", "@gone/*"},
			OwnersAdded:   []eventOwners{{"@a/*", []string{"group:team-web", "ci:gl:repo:4711"}}, {"@c/*", []string{"ci:gl:repo:4711"}}},
			OwnersRemoved: []eventOwners{{"@c/*", []string{"user:lead"}}},
		}
		if ev := parts[0].details.Reservations; !reflect.DeepEqual(ev, want) {
			t.Fatalf("event %+v, want %+v", ev, want)
		}
		plain, err := cutClaims(eventBounds, Repository{}, claimsRecord{added: []claimChange{{Pattern: "@a/*", Scope: ScopeMembers}}})
		if err != nil || plain[0].details.Reservations != nil {
			t.Fatalf("a write without reservations names them: %+v, %v", plain, err)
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
