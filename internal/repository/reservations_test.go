package repository

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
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

// TestR_REPO_023_AWriteResolvesAnOwnersReferenceOnce: a reference that several reservations of a write name is resolved once, a refused
// one too; each place that names it gets the owner, or the refusal at its own pointer. An error that refuses no owner ends the write.
// Unit tier, no data.
func TestR_REPO_023_AWriteResolvesAnOwnersReferenceOnce(t *testing.T) {
	want := wantClaims{
		order:   []string{"@a/*", "@b/*", "@c/*"},
		index:   map[string]int{"@a/*": 0, "@b/*": 1, "@c/*": 2},
		reserve: map[string][]string{"@a/*": {"user:lead", "user:ghost"}, "@b/*": {"user:lead"}, "@c/*": {"user:ghost", "user:lead", "user:lead"}},
	}
	asked := map[string]int{}
	resolve := func(_ context.Context, _ meta.Tx, target ReservationTarget, ref string) (ClaimOwner, error) {
		asked[ref]++
		if target.ID != 7 {
			t.Errorf("%s is resolved for repository %d, want 7", ref, target.ID)
		}
		if ref == "user:ghost" {
			return ClaimOwner{}, errs.E(errs.Invalid, errs.CodeValidation, "x", errs.WithFields(errs.InvalidValue("/owner", errs.ReasonUnknown, "No principal user:ghost exists.")))
		}
		return ClaimOwner{Owner: ref, PrincipalID: "0198a000-0000-7000-8000-00000000000b"}, nil
	}
	v := &validation{}
	got, err := resolveReservations(t.Context(), nil, v, want, nil, ReservationTarget{ID: 7}, true, resolve)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(asked, map[string]int{"user:lead": 1, "user:ghost": 1}) {
		t.Errorf("the references were resolved %v times, want each once", asked)
	}
	for _, p := range want.order {
		if len(got[p]) != 1 || got[p][0].Owner != "user:lead" {
			t.Errorf("%s has the owners %+v, want user:lead", p, got[p])
		}
	}
	var pointers []string
	for _, f := range v.fields {
		pointers = append(pointers, f.Pointer+" "+f.Rule())
	}
	if wantP := []string{
		"/claims/0/reservation/owners/1 unknown", "/claims/2/reservation/owners/0 unknown", "/claims/2/reservation/owners/2 " + errs.Duplicate("", "").Rule(),
	}; !slices.Equal(pointers, wantP) {
		t.Errorf("fields %q, want %q", pointers, wantP)
	}
	broken := errors.New("the database is gone")
	if _, err := resolveReservations(t.Context(), nil, &validation{}, want, nil, ReservationTarget{ID: 7}, true,
		func(context.Context, meta.Tx, ReservationTarget, string) (ClaimOwner, error) {
			return ClaimOwner{}, broken
		}); !errors.Is(err, broken) {
		t.Errorf("an error of the resolution ends the write with %v, want %v", err, broken)
	}
}

// TestR_REPO_023_TheNamesOfNewReservationsAreReadOnce: the ranges that the names under several patterns are read by overlap nowhere and
// leave none out, and each pattern counts the names it covers that another owner than its own holds, a name with two owners once. Unit
// tier, no data.
func TestR_REPO_023_TheNamesOfNewReservationsAreReadOnce(t *testing.T) {
	patterns := []string{"@acme/ui-*", "@acme/*", "acme-lib", "acme-lib", "acme-*", "lib", "liba*", "lib-b", "@acme"}
	names, prefixes := claimRanges(patterns)
	if want := []string{"@acme", "lib", "lib-b"}; !slices.Equal(names, want) {
		t.Errorf("names %q, want %q", names, want)
	}
	if want := []string{"@acme/", "acme-", "liba"}; !slices.Equal(prefixes, want) {
		t.Errorf("prefixes %q, want %q", prefixes, want)
	}
	if names, prefixes := claimRanges([]string{"a", "b/*", "*"}); len(names) != 0 || !slices.Equal(prefixes, []string{""}) {
		t.Errorf("under * the names are %q and the prefixes %q, want none and the empty one", names, prefixes)
	}

	rows := []q.OwnershipOwnersUnderRow{
		{PackageName: "@acme/ui-kit", PrincipalID: "ann"},
		{PackageName: "@acme/ui-kit", PrincipalID: "ben"},
		{PackageName: "@acme/x", PrincipalID: "ann"},
		{PackageName: "acme-lib", CiIssuerID: "gl", CiRepositoryID: "4711"},
	}
	wanted := map[string][]ClaimOwner{"@acme/*": {{PrincipalID: "ann"}}, "acme-lib": {{CIIssuerID: "gl", CIRepositoryID: "4711"}}}
	got := otherwiseOwned([]string{"@acme/*", "@acme/ui-*", "acme-lib", "acme-*", "lib"}, wanted, rows, asWritten)
	if want := []int{1, 1, 0, 1, 0}; !slices.Equal(got, want) {
		t.Errorf("names with other owners %v, want %v", got, want)
	}

	// A fold: a pattern counts every spelling of the names it covers; with an exact one a wildcard is compared as written.
	lower := &catalog.NameFold{Key: strings.ToLower}
	written, folded := splitByFold([]string{"Kit*", "kitpre"}, lower)
	if len(written) != 0 || !slices.Equal(folded, []string{"Kit*", "kitpre"}) {
		t.Errorf("with a fold %q are compared as written and %q by the key", written, folded)
	}
	written, folded = splitByFold([]string{"ui-*", "ui-kit"}, &catalog.NameFold{Key: strings.ToLower, Exact: true})
	if !slices.Equal(written, []string{"ui-*"}) || !slices.Equal(folded, []string{"ui-kit"}) {
		t.Errorf("with an exact fold %q are compared as written and %q by the key", written, folded)
	}
	rows = []q.OwnershipOwnersUnderRow{{PackageName: "KITCORE", PrincipalID: "ann"}, {PackageName: "KitPre", PrincipalID: "ben"}}
	got = otherwiseOwned([]string{"Kit*", "kitpre"}, map[string][]ClaimOwner{"Kit*": {{PrincipalID: "ann"}}}, rows, lower.Key)
	if want := []int{1, 1}; !slices.Equal(got, want) {
		t.Errorf("names with other owners by a fold %v, want %v", got, want)
	}
}
