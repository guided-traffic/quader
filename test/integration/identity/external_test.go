//go:build integration

package identity

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_AUTH_044_TheExternalFlagReachesTheStageOfEveryReplica: an administrator flags a user external; the stage of every replica
// hands the flag to authorization with the user's status and groups, within auth.revocation_bound, with or without Valkey.
func TestR_AUTH_044_TheExternalFlagReachesTheStageOfEveryReplica(t *testing.T) {
	for _, mode := range []vkMode{vkLive, vkDead} {
		t.Run(mode.String(), func(t *testing.T) {
			e := newEnv(t)
			a, b := e.newReplica("a", replicaOpts{valkey: mode}), e.newReplica("b", replicaOpts{valkey: mode})
			ctx := context.Background()
			alice := a.user("alice")
			pat := a.pat(alice)
			external := func(r *replica) bool {
				res, err := r.bearer(pat.Secret, "/api/v1/auth/whoami")
				if err != nil {
					t.Fatal(err)
				}
				return res.Principal.External
			}
			if external(a) || external(b) {
				t.Fatal("a new user is internal by default")
			}
			before, err := a.manager.GetUser(ctx, "alice")
			if err != nil {
				t.Fatal(err)
			}
			u, err := a.manager.UpdateUser(ctx, admin, "alice", principal.UserPatch{Expected: before.Revision, External: ptr(true)})
			if err != nil {
				t.Fatal(err)
			}
			if !u.External || u.Revision <= before.Revision {
				t.Fatalf("the update answers external=%v revision %d after %d: the flag moves the ETag of the user", u.External, u.Revision, before.Revision)
			}
			waitFor(t, "external on replica B", revocationBound, func() bool { return external(b) })
			if !external(a) {
				t.Error("the replica that wrote does not see the flag")
			}
			evs := a.rec.named(audit.EventUserExternalChanged)
			if len(evs) != 1 || len(evs[0].Journal) == 0 {
				t.Fatalf("%d user.external_changed events, want 1 with a journal entry", len(evs))
			}
			var entry struct {
				PrincipalID string `json:"principalId"`
				Before      bool   `json:"before"`
				After       bool   `json:"after"`
			}
			if err := json.Unmarshal(evs[0].Journal, &entry); err != nil || entry.PrincipalID != alice.ID || entry.Before || !entry.After {
				t.Fatalf("journal entry %s: %v", evs[0].Journal, err)
			}

			t.Run("the value it has changes nothing and records nothing", func(t *testing.T) {
				if _, err := a.manager.UpdateUser(ctx, admin, "alice", principal.UserPatch{Expected: errs.AnyRevision, External: ptr(true)}); err != nil {
					t.Fatal(err)
				}
				if n := len(a.rec.named(audit.EventUserExternalChanged)); n != 1 {
					t.Errorf("%d events after a repeat", n)
				}
			})
			t.Run("clearing the flag widens and reaches the replicas as well", func(t *testing.T) {
				if _, err := a.manager.UpdateUser(ctx, admin, "alice", principal.UserPatch{Expected: errs.AnyRevision, External: ptr(false)}); err != nil {
					t.Fatal(err)
				}
				waitFor(t, "internal again on replica B", revocationBound, func() bool { return !external(b) })
			})
			t.Run("the list keeps the users of the flag", func(t *testing.T) {
				a := a.at(t)
				if _, err := a.manager.UpdateUser(ctx, admin, "alice", principal.UserPatch{Expected: errs.AnyRevision, External: ptr(true)}); err != nil {
					t.Fatal(err)
				}
				a.user("bob")
				names := func(filter string) []string {
					rows, err := a.manager.ListUsers(ctx, principal.UserFilter{External: filter, Limit: 10})
					if err != nil {
						t.Fatal(err)
					}
					var out []string
					for _, u := range rows {
						out = append(out, u.Name)
					}
					return out
				}
				if got := names("true"); len(got) != 1 || got[0] != "alice" {
					t.Errorf("external=true: %v", got)
				}
				if got := names("false"); len(got) != 1 || got[0] != "bob" {
					t.Errorf("external=false: %v", got)
				}
				if got := names(""); len(got) != 2 {
					t.Errorf("no filter: %v", got)
				}
			})
		})
	}
}

// TestR_AUTH_044_TheBreakGlassAccountIsNeverExternal: the flag of the break-glass account is refused.
func TestR_AUTH_044_TheBreakGlassAccountIsNeverExternal(t *testing.T) {
	e := newEnv(t)
	a := e.newReplica("a", replicaOpts{valkey: vkDead})
	e.insertBreakGlass("breakglass")
	_, err := a.manager.UpdateUser(context.Background(), admin, "breakglass", principal.UserPatch{Expected: errs.AnyRevision, External: ptr(true)})
	if !errors.Is(err, principal.ErrBreakGlass) {
		t.Fatalf("err = %v", err)
	}
	if n := len(a.rec.named(audit.EventUserExternalChanged)); n != 0 {
		t.Errorf("%d events for a refused change", n)
	}
}

// TestR_AUTH_044_ANewUserStartsInternal: a new user's own flag is false whatever created it, unless an administrator names it in
// POST /users, which is recorded as a change of the flag with its journal entry; nothing else sets it.
func TestR_AUTH_044_ANewUserStartsInternal(t *testing.T) {
	e := newEnv(t)
	a := e.newReplica("a", replicaOpts{valkey: vkDead})
	ctx := context.Background()
	flag := func(name string) bool {
		u, err := a.manager.GetUser(ctx, name)
		if err != nil {
			t.Fatal(err)
		}
		return u.External
	}
	a.user("plain")
	if _, err := a.manager.CreateUser(ctx, admin, principal.NewUser{Name: "named", External: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.provisioner.SignIn(ctx, claims("erin", "sub-erin")); err != nil {
		t.Fatal(err)
	}
	if flag("plain") || !flag("named") || flag("erin") {
		t.Errorf("plain=%v named=%v erin=%v, want false true false", flag("plain"), flag("named"), flag("erin"))
	}
	if evs := a.rec.named(audit.EventUserExternalChanged); len(evs) != 1 || evs[0].Subject.Name != "named" || len(evs[0].Journal) == 0 {
		t.Errorf("%d changes of the flag recorded, want the one of the user created with it", len(evs))
	}
}

// TestR_AUTH_044_AGroupMarksItsMembersExternal: a user is external if its own flag is set or it is a member of at least one group
// with the switch on; the stage of every replica follows a change of the switch and of a membership within auth.revocation_bound.
// Turning the switch records group.external_changed with a journal entry and no event per member.
func TestR_AUTH_044_AGroupMarksItsMembersExternal(t *testing.T) {
	e := newEnv(t)
	a, b := e.newReplica("a", replicaOpts{valkey: vkDead}), e.newReplica("b", replicaOpts{valkey: vkDead})
	ctx := context.Background()
	for _, g := range []string{"partners", "vendors"} {
		if _, err := a.manager.CreateGroup(ctx, admin, principal.NewGroup{Name: g}); err != nil {
			t.Fatal(err)
		}
	}
	alice, bob, carol := a.user("alice"), a.user("bob"), a.user("carol")
	pats := map[string]string{"alice": a.pat(alice).Secret, "bob": a.pat(bob).Secret, "carol": a.pat(carol).Secret}
	external := func(r *replica, name string) bool {
		res, err := r.bearer(pats[name], "/api/v1/auth/whoami")
		if err != nil {
			t.Fatal(err)
		}
		return res.Principal.External
	}
	member := func(group string, add ...string) {
		if _, err := a.manager.PatchMembers(ctx, admin, group, "", add, nil); err != nil {
			t.Fatal(err)
		}
	}
	mark := func(group string, on bool) {
		if _, err := a.manager.UpdateGroup(ctx, admin, group, principal.GroupPatch{Expected: errs.AnyRevision, MembersExternal: ptr(on)}); err != nil {
			t.Fatal(err)
		}
	}
	via := func(name string) []string {
		u, err := a.manager.GetUser(ctx, name)
		if err != nil {
			t.Fatal(err)
		}
		if u.IsExternal != (len(u.ExternalVia) > 0) {
			t.Fatalf("%s: isExternal %v with reasons %q", name, u.IsExternal, u.ExternalVia)
		}
		return u.ExternalVia
	}
	member("partners", "alice", "bob")
	member("vendors", "bob")
	if external(b, "alice") || external(b, "bob") {
		t.Fatal("a member of a group without the switch is internal")
	}

	mark("partners", true)
	waitFor(t, "alice and bob external on replica B", revocationBound, func() bool { return external(b, "alice") && external(b, "bob") })
	if external(b, "carol") {
		t.Error("a user in no marked group became external")
	}
	evs := a.rec.named(audit.EventGroupExternalChanged)
	if len(evs) != 1 || len(evs[0].Journal) == 0 || len(a.rec.named(audit.EventUserExternalChanged)) != 0 {
		t.Fatalf("%d group.external_changed events, want 1 with a journal entry and no event per member", len(evs))
	}
	g, err := a.manager.GetGroup(ctx, "partners")
	if err != nil || !g.MembersExternal {
		t.Fatalf("the group record: %+v %v", g, err)
	}

	t.Run("two marked groups: one turned off leaves the member external, both off make it internal", func(t *testing.T) {
		mark("vendors", true)
		if got := via("bob"); !slices.Equal(got, []string{"group:partners", "group:vendors"}) {
			t.Errorf("bob: %q", got)
		}
		mark("partners", false)
		waitFor(t, "alice internal on replica B", revocationBound, func() bool { return !external(b, "alice") })
		if !external(b, "bob") {
			t.Error("bob is internal while vendors still marks him")
		}
		mark("vendors", false)
		waitFor(t, "bob internal on replica B", revocationBound, func() bool { return !external(b, "bob") })
	})
	t.Run("joining a marked group makes the member external", func(t *testing.T) {
		mark("partners", true)
		member("partners", "carol")
		waitFor(t, "carol external on replica B", revocationBound, func() bool { return external(b, "carol") })
		changed := a.rec.named(audit.EventGroupMembersChanged)
		var d struct {
			MembersExternal bool `json:"membersExternal"`
		}
		if err := json.Unmarshal(changed[len(changed)-1].Details, &d); err != nil || !d.MembersExternal {
			t.Errorf("the membership change of a marked group does not say so: %s", changed[len(changed)-1].Details)
		}
	})
	t.Run("own flag set in no group, flag off in a marked group, and both", func(t *testing.T) {
		a := a.at(t)
		dave := a.user("dave")
		if _, err := a.manager.UpdateUser(ctx, admin, "dave", principal.UserPatch{Expected: errs.AnyRevision, External: ptr(true)}); err != nil {
			t.Fatal(err)
		}
		if got := via("dave"); !slices.Equal(got, []string{"direct"}) {
			t.Errorf("own flag, no group: %q", got)
		}
		if got := via("carol"); !slices.Equal(got, []string{"group:partners"}) {
			t.Errorf("flag off, marked group: %q", got)
		}
		member("partners", "dave")
		if got := via("dave"); !slices.Equal(got, []string{"direct", "group:partners"}) {
			t.Errorf("both: %q", got)
		}
		pats["dave"] = a.pat(dave).Secret
		if !external(b, "dave") {
			t.Error("dave is internal")
		}
	})
	t.Run("the list filters by the status", func(t *testing.T) {
		rows, err := a.manager.ListUsers(ctx, principal.UserFilter{External: "true", Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, u := range rows {
			names = append(names, u.Name)
		}
		if !slices.Equal(names, []string{"alice", "bob", "carol", "dave"}) {
			t.Errorf("external=true: %v", names)
		}
	})
	t.Run("a group synchronized from the identity provider takes the switch, and its members follow at sign-in", func(t *testing.T) {
		sync := func(c *principal.LoginClaims) { c.Groups, c.CreateGroups = []string{"contractors"}, true }
		if _, err := a.provisioner.SignIn(ctx, claims("frank", "sub-frank", sync)); err != nil {
			t.Fatal(err)
		}
		mark("contractors", true)
		if got := via("frank"); !slices.Equal(got, []string{"group:contractors"}) {
			t.Errorf("frank: %q", got)
		}
		if _, err := a.provisioner.SignIn(ctx, claims("gina", "sub-gina", sync)); err != nil {
			t.Fatal(err)
		}
		synced := a.rec.named(audit.EventUserGroupsSynced)
		var d struct {
			ExternalAdded bool `json:"externalAdded"`
		}
		if err := json.Unmarshal(synced[len(synced)-1].Details, &d); err != nil || !d.ExternalAdded {
			t.Errorf("joining a marked group at sign-in does not say so: %s", synced[len(synced)-1].Details)
		}
	})
}

// TestR_AUTH_044_DeletingAMarkedGroupSaysSo: the deletion of a group that marks its members external makes them internal, and the
// event group.deleted says so; the deletion of any other group carries no such member.
func TestR_AUTH_044_DeletingAMarkedGroupSaysSo(t *testing.T) {
	e := newEnv(t)
	a := e.newReplica("a", replicaOpts{valkey: vkDead})
	ctx := context.Background()
	a.user("alice")
	for name, marked := range map[string]bool{"partners": true, "devs": false} {
		if _, err := a.manager.CreateGroup(ctx, admin, principal.NewGroup{Name: name}); err != nil {
			t.Fatal(err)
		}
		if _, err := a.manager.PatchMembers(ctx, admin, name, "", []string{"alice"}, nil); err != nil {
			t.Fatal(err)
		}
		if marked {
			if _, err := a.manager.UpdateGroup(ctx, admin, name, principal.GroupPatch{Expected: errs.AnyRevision, MembersExternal: ptr(true)}); err != nil {
				t.Fatal(err)
			}
		}
		if err := a.manager.DeleteGroup(ctx, admin, name); err != nil {
			t.Fatal(err)
		}
		evs := a.rec.named(audit.EventGroupDeleted)
		var d map[string]any
		if err := json.Unmarshal(evs[len(evs)-1].Details, &d); err != nil {
			t.Fatal(err)
		}
		if got, ok := d["membersExternal"]; ok != marked || marked && got != true || d["membershipsDeleted"] != 1.0 {
			t.Errorf("%s, marked %v: details %s", name, marked, evs[len(evs)-1].Details)
		}
	}
	if u, err := a.manager.GetUser(ctx, "alice"); err != nil || u.IsExternal {
		t.Errorf("alice after the deletion: external %v, %v", u.IsExternal, err)
	}
}

// TestR_AUTH_044_TheBreakGlassAccountIsInNoMarkedGroup: whatever group the break-glass account would be in, it is never external.
func TestR_AUTH_044_TheBreakGlassAccountIsInNoMarkedGroup(t *testing.T) {
	e := newEnv(t)
	a := e.newReplica("a", replicaOpts{valkey: vkDead})
	ctx := context.Background()
	bg := e.insertBreakGlass("breakglass")
	if _, err := a.manager.CreateGroup(ctx, admin, principal.NewGroup{Name: "partners"}); err != nil {
		t.Fatal(err)
	}
	e.exec("INSERT INTO group_membership (group_id, member_id, source) SELECT principal_id, $1::uuid, 'manual' FROM user_group", bg)
	if _, err := a.manager.UpdateGroup(ctx, admin, "partners", principal.GroupPatch{Expected: errs.AnyRevision, MembersExternal: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	u, err := a.manager.GetUser(ctx, "breakglass")
	if err != nil || u.IsExternal || len(u.ExternalVia) != 0 {
		t.Fatalf("the break-glass account: %+v %v", u, err)
	}
	p, err := a.principals.ByID(ctx, bg)
	if err != nil || p.External {
		t.Fatalf("the principal cache: %+v %v", p, err)
	}
}
