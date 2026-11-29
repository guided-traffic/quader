package principal

import (
	"slices"
	"testing"
)

// TestR_AUTH_044_ExternalIsTheOwnFlagOrAMarkedGroup: a user is external if its own flag is set or it is a member of at least one
// group that marks its members external; otherwise internal. The break-glass account and every other kind never are.
func TestR_AUTH_044_ExternalIsTheOwnFlagOrAMarkedGroup(t *testing.T) {
	plain := memberGroup{ref: GroupRef{ID: "g1", Name: "team-web"}}
	partners := memberGroup{ref: GroupRef{ID: "g2", Name: "partners"}, external: true}
	vendors := memberGroup{ref: GroupRef{ID: "g3", Name: "vendors"}, external: true}
	partnersOff := memberGroup{ref: partners.ref} // the switch of partners turned off
	for _, c := range []struct {
		name   string
		kind   Kind
		own    bool
		groups []memberGroup
		want   bool
	}{
		{"flag off, in no group", KindUser, false, nil, false},
		{"flag off, in an unmarked group", KindUser, false, []memberGroup{plain}, false},
		{"flag off, in one marked group", KindUser, false, []memberGroup{plain, partners}, true},
		{"flag off, in two marked groups", KindUser, false, []memberGroup{partners, vendors}, true},
		{"flag off, the group's switch turned off", KindUser, false, []memberGroup{plain, partnersOff}, false},
		{"own flag set, in no group", KindUser, true, nil, true},
		{"own flag set and in a marked group", KindUser, true, []memberGroup{partners}, true},
		{"break-glass, never", KindBreakGlass, true, []memberGroup{partners}, false},
		{"service account in a marked group", KindServiceAccount, false, []memberGroup{partners}, false},
		{"CI mapping", KindCI, true, nil, false},
		{"Bastion registration", KindBastion, true, nil, false},
	} {
		if got := externalOf(c.kind, c.own, c.groups); got != c.want {
			t.Errorf("%s: external = %v, want %v", c.name, got, c.want)
		}
	}
}

// TestR_AUTH_044_ExternalViaSaysWhy: the user record names the reasons, its own flag first, then each marked group.
func TestR_AUTH_044_ExternalViaSaysWhy(t *testing.T) {
	for _, c := range []struct {
		name       string
		breakGlass bool
		own        bool
		groups     []string
		want       []string
	}{
		{"internal", false, false, nil, []string{}},
		{"own flag only", false, true, nil, []string{"direct"}},
		{"one marked group", false, false, []string{"partners"}, []string{"group:partners"}},
		{"both", false, true, []string{"partners", "vendors"}, []string{"direct", "group:partners", "group:vendors"}},
		{"break-glass", true, true, []string{"partners"}, []string{}},
	} {
		if got := ExternalVia(c.breakGlass, c.own, c.groups); !slices.Equal(got, c.want) || got == nil {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	var u User
	u.setExternal(true, []string{"partners"})
	if !u.External || !u.IsExternal || !slices.Equal(u.ExternalVia, []string{"direct", "group:partners"}) {
		t.Errorf("user: %+v", u)
	}
	bg := User{BreakGlass: true}
	bg.setExternal(true, nil)
	if bg.External || bg.IsExternal {
		t.Errorf("break-glass: %+v", bg)
	}
}
