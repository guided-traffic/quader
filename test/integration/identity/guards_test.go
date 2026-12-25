//go:build integration

package identity

import (
	"context"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/test/integration/idapi"
)

// The guards between the identity operations and the role bindings: who may
// change a principal that holds a system role (R-AUTHZ-011, Q-AUTHZ-69). None of
// them keeps the last administrator (Q-AUTHZ-360).

func (e *env) bindRole(role, principalID string) {
	e.t.Helper()
	e.exec(`INSERT INTO authz_role_binding (role, principal_id) VALUES ($1, $2::uuid) ON CONFLICT DO NOTHING`, role, principalID)
}

// securityAdministrator creates the user sec with the role security-admin and a token of it with identities:read and
// identities:write: a caller that may write identities and not role bindings. A token exercises system capabilities only through its
// system items (R-AUTHZ-013); the test replica's scope parser knows identities:read only, so the stored scope is set directly.
func (e *env) securityAdministrator(a *replica) (principal.User, string) {
	e.t.Helper()
	sec := a.user("sec")
	e.bindRole("security-admin", sec.ID)
	tok := a.pat(sec)
	e.exec(`UPDATE api_token SET scope = '{"inherit":false,"admin":false,"repositories":[],"system":["identities:read","identities:write"]}'::jsonb WHERE id = $1::uuid`, tok.Record.ID)
	return sec, tok.Secret
}

// wantGuard expects the refusal of the role-holder guard: 403 naming roles:write,
// not the operation's own identities:write.
func wantGuard(t *testing.T, rp reply) {
	t.Helper()
	want(t, rp, 403, errs.CodeForbidden)
	if d, _ := rp.json(t)["detail"].(string); !strings.Contains(d, "roles:write") {
		t.Fatalf("refused for another reason: %s", rp.Body)
	}
}

func TestR_AUTHZ_011_IdentitiesWriteDoesNotReachTheRoles(t *testing.T) {
	e := newEnv(t)
	a := e.newReplica("a", replicaOpts{valkey: vkDead})
	fx := e.newFixture(a)
	ctx := context.Background()
	sec, secPAT := e.securityAdministrator(a)
	if _, err := a.manager.CreateGroup(ctx, admin, principal.NewGroup{Name: "platform-admins", Members: []string{"root"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.manager.CreateGroup(ctx, admin, principal.NewGroup{Name: "team-web"}); err != nil {
		t.Fatal(err)
	}
	g, err := a.manager.GetGroup(ctx, "platform-admins")
	if err != nil {
		t.Fatal(err)
	}
	e.bindRole("admin", g.ID)
	mallory := a.user("mallory")
	// An administrator's token whose scope holds identities:write only.
	narrow := a.pat(principal.User{ID: fx.admin.ID, Name: fx.admin.Name})
	e.exec(`UPDATE api_token SET scope = '{"inherit":false,"admin":false,"repositories":[],"system":["identities:write"]}'::jsonb WHERE id = $1::uuid`, narrow.Record.ID)
	s := a.serve(e, nil)

	t.Run("R-AUTHZ-011 a security administrator cannot join a group that carries a role", func(t *testing.T) {
		s := s.at(t)
		e := e.at(t)
		rp := s.call(patch, "/api/v1/groups/platform-admins/members", secPAT, map[string]any{"add": []string{"sec"}})
		wantGuard(t, rp)
		rp = s.call(patch, "/api/v1/users/sec/groups", secPAT, map[string]any{"add": []string{"platform-admins"}})
		wantGuard(t, rp)
		if n := e.scalar(`SELECT count(*) FROM group_membership WHERE group_id = $1::uuid AND member_id = $2::uuid`, g.ID, sec.ID); n != 0 {
			t.Fatal("the security administrator joined the administrator group")
		}
	})
	t.Run("R-AUTHZ-011 R-AUTHZ-013 a token scoped to identities:write cannot either", func(t *testing.T) {
		s := s.at(t)
		e := e.at(t)
		rp := s.call(patch, "/api/v1/groups/platform-admins/members", narrow.Secret, map[string]any{"add": []string{"mallory"}})
		wantGuard(t, rp)
		if n := e.scalar(`SELECT count(*) FROM group_membership WHERE member_id = $1::uuid`, mallory.ID); n != 0 {
			t.Fatal("a token without roles:write made a user an administrator")
		}
	})
	t.Run("R-AUTHZ-011 an identity link on a user that holds a role is refused", func(t *testing.T) {
		s := s.at(t)
		e := e.at(t)
		rp := s.call(patch, "/api/v1/users/root", secPAT, map[string]any{"identities": []any{map[string]any{"provider": "corp", "subject": nil}}}, "If-Match", "*")
		wantGuard(t, rp)
		if n := e.scalar(`SELECT count(*) FROM user_identity WHERE user_id = $1::uuid`, fx.admin.ID); n != 0 {
			t.Fatal("a pending link was added to an administrator")
		}
	})
	t.Run("R-AUTHZ-011 renaming, deleting or disabling a role holder is refused", func(t *testing.T) {
		s := s.at(t)
		wantGuard(t, s.call(patch, "/api/v1/groups/platform-admins", secPAT, map[string]any{"name": "team-sec"}, "If-Match", "*"))
		wantGuard(t, s.call(del, "/api/v1/groups/platform-admins", secPAT, nil))
		wantGuard(t, s.call(post, "/api/v1/users/root/disable", secPAT, map[string]any{}))
		wantGuard(t, s.call(del, "/api/v1/users/root", secPAT, nil))
	})
	t.Run("R-AUTHZ-011 principals without a role stay the security administrator's to manage", func(t *testing.T) {
		s := s.at(t)
		rp := s.call(patch, "/api/v1/groups/team-web/members", secPAT, map[string]any{"add": []string{"mallory"}})
		want(t, rp, 200, "")
		rp = s.call(patch, "/api/v1/users/mallory", secPAT, map[string]any{"displayName": "Mallory"}, "If-Match", "*")
		want(t, rp, 200, "")
	})
	t.Run("R-AUTHZ-011 R-AUTH-044 a role holder becomes external or internal through a group only by roles:write", func(t *testing.T) {
		s := s.at(t)
		e := e.at(t)
		a := a.at(t)
		auditor, plain, robot := a.user("audrey"), a.user("paul"), a.serviceAccount("robot")
		e.bindRole("auditor", auditor.ID)
		e.bindRole("auditor", robot.ID)
		// A group with one member, made by an administrator, that marks its members external or not.
		group := func(name, member string, marked bool) {
			t.Helper()
			var members []string
			if member != "" {
				members = []string{member}
			}
			if _, err := a.manager.CreateGroup(ctx, admin, principal.NewGroup{Name: name, Members: members}); err != nil {
				t.Fatal(err)
			}
			if _, err := a.manager.UpdateGroup(ctx, admin, name, principal.GroupPatch{Expected: errs.AnyRevision, MembersExternal: &marked}); err != nil {
				t.Fatal(err)
			}
		}
		state := func(name string) string {
			t.Helper()
			var got string
			if err := e.admin.QueryRow(ctx, `SELECT coalesce((SELECT g.members_external || ' ' || (SELECT count(*) FROM group_membership m WHERE m.group_id = p.id)
				FROM principal p JOIN user_group g ON g.principal_id = p.id WHERE p.kind = 'group' AND p.name = $1), 'none')`, name).Scan(&got); err != nil {
				t.Fatal(err)
			}
			return got
		}
		for _, act := range []struct {
			name           string
			inside, marked bool
			after          string // the state of the group after the act
			do             func(group, member string) reply
		}{
			{"added-to-the-group", false, true, "true 1", func(g, m string) reply {
				return s.call(patch, "/api/v1/groups/"+g+"/members", secPAT, map[string]any{"add": []string{m}})
			}},
			{"group-added-to-the-user", false, true, "true 1", func(g, m string) reply {
				return s.call(patch, "/api/v1/users/"+m+"/groups", secPAT, map[string]any{"add": []string{g}})
			}},
			{"switched-on", true, false, "true 1", func(g, _ string) reply {
				return s.call(patch, "/api/v1/groups/"+g, secPAT, map[string]any{"membersExternal": true}, "If-Match", "*")
			}},
			{"switched-off", true, true, "false 1", func(g, _ string) reply {
				return s.call(patch, "/api/v1/groups/"+g, secPAT, map[string]any{"membersExternal": false}, "If-Match", "*")
			}},
			{"removed", true, true, "true 0", func(g, m string) reply {
				return s.call(patch, "/api/v1/groups/"+g+"/members", secPAT, map[string]any{"remove": []string{m}})
			}},
			{"group-deleted", true, true, "none", func(g, _ string) reply {
				return s.call(del, "/api/v1/groups/"+g, secPAT, nil)
			}},
		} {
			for _, member := range []string{auditor.Name, plain.Name} {
				g, inside := act.name+"-"+member, ""
				if act.inside {
					inside = member
				}
				group(g, inside, act.marked)
				before := state(g)
				rp := act.do(g, member)
				if member == plain.Name {
					if rp.Status >= 300 || state(g) != act.after {
						t.Errorf("%s: %d, the group is %q: %s", g, rp.Status, state(g), rp.Body)
					}
					continue
				}
				if d, _ := rp.json(t)["detail"].(string); rp.Status != 403 || !strings.Contains(d, "roles:write") || !strings.Contains(d, "holds a system role") {
					t.Errorf("%s: %d: %s", g, rp.Status, rp.Body)
				}
				if after := state(g); after != before {
					t.Errorf("%s: the refused act changed the group from %q to %q", g, before, after)
				}
			}
		}
		// A service account carries no status, whatever it holds, and a patch that does not turn the switch changes nobody's.
		group("robots", "sa:robot", true)
		want(t, s.call(patch, "/api/v1/groups/robots", secPAT, map[string]any{"membersExternal": false}, "If-Match", "*"), 200, "")
		group("auditors", auditor.Name, true)
		want(t, s.call(patch, "/api/v1/groups/auditors", secPAT, map[string]any{"membersExternal": true, "description": "partners"}, "If-Match", "*"), 200, "")
	})
	t.Run("R-AUTHZ-011 the administrator changes a role holder", func(t *testing.T) {
		s := s.at(t)
		rp := s.call(patch, "/api/v1/groups/platform-admins/members", fx.adminToken, map[string]any{"add": []string{"mallory"}})
		want(t, rp, 200, "")
	})
}

// TestR_AUTHZ_011_AnotherLoginOnAnAccountInUseNeedsRolesWrite (Q-AUTHZ-550): once a user has a linked login identity, a caller with
// identities:write and not roles:write gives it no other way to sign in: no link at a second provider, no subject for a pending link and
// no other address while a pending link waits to be claimed by it. What is stored already, a first login and a removed pending link stay
// that caller's; an administrator adds the login, and the event names it.
func TestR_AUTHZ_011_AnotherLoginOnAnAccountInUseNeedsRolesWrite(t *testing.T) {
	e := newEnv(t)
	a := e.newReplica("a", replicaOpts{valkey: vkDead})
	ctx := context.Background()
	fx := e.newFixture(a)
	_, secPAT := e.securityAdministrator(a)
	auth := idapi.AuthConfig(a.tokenCfg)
	const corp, open = "https://login.example.com/realms/acme", "https://accounts.google.com"
	auth.OIDC.Providers["open"] = config.AuthOIDCProvider{DisplayName: "Open", Issuer: open}
	h := idapi.Handler(t, idapi.Components{
		Name: a.name, DB: a.db, Changes: a.changes, Stage: a.stage, Manager: a.manager, Tokens: a.tokens, Settings: a.settings,
		Recorder: a.recorder, Auth: auth, BaseURL: baseURL,
	})
	s := &served{replica: a, srv: httptest.NewServer(h)}
	t.Cleanup(s.srv.Close)

	linked := principal.PendingIdentity{Provider: "corp", Issuer: corp, Subject: "sub-of-the-person"}
	waiting := principal.PendingIdentity{Provider: "open", Issuer: open, PublicIssuer: true}
	user := func(name string, ids ...principal.PendingIdentity) principal.User {
		t.Helper()
		for i := range ids {
			if ids[i].Subject != "" {
				ids[i].Subject += "-" + name
			}
		}
		u, err := a.manager.CreateUser(ctx, admin, principal.NewUser{Name: name, Email: name + "@example.com", EmailVerified: true, Identities: ids})
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	link := func(provider string, subject any) map[string]any {
		return map[string]any{"provider": provider, "subject": subject}
	}
	stored := func(id string) string {
		t.Helper()
		var got string
		if err := e.admin.QueryRow(ctx, `SELECT coalesce(u.email, '') || ' ' || coalesce((SELECT string_agg(i.provider_id || '=' || coalesce(i.subject, 'pending'), ',' ORDER BY i.provider_id)
			FROM user_identity i WHERE i.user_id = u.principal_id), '') FROM app_user u WHERE u.principal_id = $1::uuid`, id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		return got
	}

	for _, c := range []struct {
		name    string
		ids     []principal.PendingIdentity
		body    map[string]any
		refused bool
	}{
		{"second-provider", []principal.PendingIdentity{linked}, map[string]any{"identities": []any{link("open", nil)}}, true},
		{"second-subject", []principal.PendingIdentity{linked}, map[string]any{"identities": []any{link("open", "sub-of-another")}}, true},
		{"subject-of-a-pending-link", []principal.PendingIdentity{linked, waiting}, map[string]any{"identities": []any{link("open", "sub-of-another")}}, true},
		{"address-while-a-link-waits", []principal.PendingIdentity{linked, waiting}, map[string]any{"email": "another@example.com"}, true},
		{"address-with-the-stored-links", []principal.PendingIdentity{linked, waiting}, map[string]any{"email": "another@example.com", "identities": []any{link("open", nil)}}, true},
		{"stored-again", []principal.PendingIdentity{linked, waiting}, map[string]any{"email": "stored-again@example.com", "identities": []any{link("corp", "sub-of-the-person-stored-again"), link("open", nil)}}, false},
		{"address-and-the-pending-link-removed", []principal.PendingIdentity{linked, waiting}, map[string]any{"email": "another@example.com", "identities": []any{}}, false},
		{"address-without-a-pending-link", []principal.PendingIdentity{linked}, map[string]any{"email": "another@example.com"}, false},
		{"first-login", nil, map[string]any{"identities": []any{link("open", "sub-of-the-first")}}, false},
		{"first-pending-link", nil, map[string]any{"identities": []any{link("open", nil)}}, false},
	} {
		u := user(c.name, slices.Clone(c.ids)...)
		before := stored(u.ID)
		rp := s.call(patch, "/api/v1/users/"+c.name, secPAT, c.body, "If-Match", "*")
		if !c.refused {
			want(t, rp, 200, "")
			continue
		}
		wantGuard(t, rp)
		if d, _ := rp.json(t)["detail"].(string); !strings.Contains(d, "already signs in") {
			t.Errorf("%s: the refusal does not say what it is about: %s", c.name, d)
		}
		if after := stored(u.ID); after != before {
			t.Errorf("%s: the refused patch changed %q to %q", c.name, before, after)
		}
	}

	u := user("by-an-administrator", linked)
	want(t, s.call(patch, "/api/v1/users/"+u.Name, fx.adminToken, map[string]any{"identities": []any{link("open", "sub-of-the-second")}}, "If-Match", "*"), 200, "")
	if got := stored(u.ID); got != "by-an-administrator@example.com corp=sub-of-the-person-by-an-administrator,open=sub-of-the-second" {
		t.Errorf("the administrator's link was not stored: %q", got)
	}
	evs := a.rec.named(audit.EventUserUpdated)
	if d := string(evs[len(evs)-1].Details); !strings.Contains(d, `"identitiesAdded":[{"provider":"open","subject":"sub-of-the-second"}]`) {
		t.Errorf("the event does not name the login that was added: %s", d)
	}
}

// TestR_AUTHZ_022_TheLastAdministratorGoesLikeAnyOther: no identity operation
// keeps an administrator. Disabling, removing from its group and deleting the
// last holder, deleting its group, and disabling and deleting a service account
// that is the last holder all succeed while no break-glass account exists; the
// installation then has no administrator (Q-AUTHZ-360).
func TestR_AUTHZ_022_TheLastAdministratorGoesLikeAnyOther(t *testing.T) {
	e := newEnv(t)
	a := e.newReplica("a", replicaOpts{valkey: vkDead})
	ctx := context.Background()
	u1, u2 := a.user("u1"), a.user("u2")
	if _, err := a.manager.CreateGroup(ctx, admin, principal.NewGroup{Name: "admins", Members: []string{"u1"}}); err != nil {
		t.Fatal(err)
	}
	g, _ := a.manager.GetGroup(ctx, "admins")
	e.bindRole("admin", g.ID)
	e.bindRole("admin", u2.ID)
	holders := func() int64 {
		return e.scalar(`SELECT count(*) FROM principal p WHERE p.status = 'active' AND p.kind IN ('user', 'service_account') AND EXISTS (
			SELECT 1 FROM authz_role_binding b WHERE b.role = 'admin' AND (b.principal_id = p.id
				OR b.principal_id IN (SELECT m.group_id FROM group_membership m WHERE m.member_id = p.id)))`)
	}

	t.Run("R-AUTHZ-022 disabling the last holder succeeds", func(t *testing.T) {
		if err := a.manager.DisableUser(ctx, admin, "u2", principal.DisableOptions{}); err != nil {
			t.Fatal(err)
		}
		if err := a.manager.DisableUser(ctx, admin, "u1", principal.DisableOptions{}); err != nil {
			t.Fatalf("the last holder: %v", err)
		}
		if n := holders(); n != 0 {
			t.Fatalf("%d holders left", n)
		}
	})
	t.Run("R-AUTHZ-022 removing the last holder from its group, deleting it and its group succeed", func(t *testing.T) {
		e := e.at(t)
		if _, err := a.manager.PatchMembers(ctx, admin, "admins", "manual", nil, []string{"u1"}); err != nil {
			t.Fatalf("removing the member: %v", err)
		}
		if err := a.manager.DeleteUser(ctx, admin, "u1"); err != nil {
			t.Fatalf("deleting the user: %v", err)
		}
		if err := a.manager.DeleteGroup(ctx, admin, "admins"); err != nil {
			t.Fatalf("deleting the group: %v", err)
		}
		if n := e.scalar(`SELECT count(*) FROM principal WHERE id = ANY(ARRAY[$1::uuid, $2::uuid])`, u1.ID, g.ID); n != 0 {
			t.Fatalf("%d of the two principals left", n)
		}
	})
	t.Run("R-AUTHZ-022 a service account that is the last holder is disabled and deleted", func(t *testing.T) {
		a := a.at(t)
		e := e.at(t)
		sa := a.serviceAccount("robot")
		e.bindRole("admin", sa.ID)
		if err := a.manager.DisableServiceAccount(ctx, admin, "robot", false); err != nil {
			t.Fatalf("disabling: %v", err)
		}
		if err := a.manager.DeleteServiceAccount(ctx, admin, "robot"); err != nil {
			t.Fatalf("deleting: %v", err)
		}
		if n := e.scalar(`SELECT count(*) FROM authz_role_binding WHERE role = 'admin'`); n != 1 {
			t.Fatalf("%d admin bindings, want the one of the disabled u2", n)
		}
	})
}

func TestR_AUTH_019_AutoJoinWaitsForARoleBindingOfTheGroup(t *testing.T) {
	e := newEnv(t)
	a := e.newReplica("a", replicaOpts{valkey: vkDead})
	ctx := context.Background()
	if _, err := a.manager.CreateGroup(ctx, admin, principal.NewGroup{Name: "ops"}); err != nil {
		t.Fatal(err)
	}
	g, _ := a.manager.GetGroup(ctx, "ops")
	// A role binding of the group that holds the group's lock and has not
	// committed yet, as authz.Service.BindRole does.
	tx, err := e.conn().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT 1 FROM user_group WHERE principal_id = $1::uuid FOR UPDATE`, g.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO authz_role_binding (role, principal_id) VALUES ('auditor', $1::uuid)`, g.ID); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	var uerr error
	go func() {
		defer close(done)
		on := true
		_, uerr = a.manager.UpdateGroup(ctx, admin, "ops", principal.GroupPatch{Expected: errs.AnyRevision, AutoJoin: &on})
	}()
	if !stillRunning(done, 300*time.Millisecond) {
		t.Fatalf("turning on auto-join did not wait for the binding: %v", uerr)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	<-done
	wantCode(t, uerr, 409, errs.CodeAutoJoinAdminConflict)
	if n := e.scalar(`SELECT count(*) FROM user_group WHERE principal_id = $1::uuid AND auto_join`, g.ID); n != 0 {
		t.Fatal("a group with a role binding became an auto-join group")
	}
}
