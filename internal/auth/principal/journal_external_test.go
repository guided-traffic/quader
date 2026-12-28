package principal

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
)

const (
	memberA = "0192f1c4-0000-7000-8000-00000000000a"
	memberB = "0192f1c4-0000-7000-8000-00000000000b"
	memberC = "0192f1c4-0000-7000-8000-00000000000c"
)

// TestR_AUTH_044_TheEntryNamesTheUsersThatStayed: a service account is never external, and who the same request removed again did not
// join.
func TestR_AUTH_044_TheEntryNamesTheUsersThatStayed(t *testing.T) {
	change := func(id string, kind Kind, add bool, source string) memberChange {
		return memberChange{id: id, kind: kind, add: add, source: source}
	}
	got := usersJoined([]memberChange{
		change(memberA, KindUser, true, "manual"), change(memberC, KindServiceAccount, true, "manual"),
		change(memberB, KindUser, true, "manual"), change(memberB, KindUser, false, "manual"),
		change(memberB, KindUser, false, "scim"), change(memberB, KindUser, true, "scim"),
	})
	want := map[string][]string{"manual": {memberA}, "scim": {memberB}}
	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("%v, want %v", got, want)
	}
}

// TestR_AUTH_044_TheMembersOfAnEntryAreReadStrictly: a member that is no ID and a source no membership has make the entry malformed.
func TestR_AUTH_044_TheMembersOfAnEntryAreReadStrictly(t *testing.T) {
	for _, c := range []struct {
		name string
		in   map[string][]string
		n    int
		ok   bool
	}{
		{"none", nil, 0, true},
		{"two sources", map[string][]string{"manual": {memberA}, "oidc:corp": {memberA, memberB}}, 3, true},
		{"a name for an ID", map[string][]string{"manual": {"alice"}}, 0, false},
		{"an unknown source", map[string][]string{"oidc:": {memberA}}, 0, false},
		{"a source with a NUL", map[string][]string{"manual\x00": {memberA}}, 0, false},
		{"too many", map[string][]string{"scim": make([]string, maxEntryMembers+1)}, 0, false},
	} {
		if got, ok := membershipsBySource(memberC, c.in); ok != c.ok || len(got) != c.n {
			t.Errorf("%s: %d memberships, %v; want %d, %v", c.name, len(got), ok, c.n, c.ok)
		}
	}
}

// TestR_AUTH_044_AFullEntryFitsTheJournal: the most members the switch's entry names stay below the bound of an entry.
func TestR_AUTH_044_AFullEntryFitsTheJournal(t *testing.T) {
	ids := slices.Repeat([]string{memberA}, maxMarkedMembers)
	if n := len(details(groupExternalEntry{PrincipalID: memberC, Name: "partners", After: true, Members: map[string][]string{"manual": ids}})); n > audit.MaxDocument*9/10 {
		t.Errorf("%d bytes of %d", n, audit.MaxDocument)
	}
}

// TestR_AUTH_044_TheLineNamesAtMostTwentyPeople: a replayed switch can mark thousands; the line stays readable and counts the rest.
func TestR_AUTH_044_TheLineNamesAtMostTwentyPeople(t *testing.T) {
	var names []string
	for i := range maxNamedPeople + 3 {
		names = append(names, fmt.Sprint("u", i))
	}
	want := "external by their own flag: u0, u1, u2, u3, u4, u5, u6, u7, u8, u9, u10, u11, u12, u13, u14, u15, u16, u17, u18, u19 and 3 more"
	if got := ownFlagNote(names); got != want {
		t.Errorf("%q", got)
	}
}
