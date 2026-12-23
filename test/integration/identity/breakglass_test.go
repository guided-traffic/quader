//go:build integration

package identity

import (
	"context"
	"errors"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// TestR_AUTH_014_NoLoginProviderReachesTheLocalAdministrator: the local administrator signs in with its own method only. Each layer
// is asked alone: the user and group operations refuse every change of it, the role-holder guard counts it, and with a link planted
// behind the database's trigger, as a restored backup could hold one, the sign-in still refuses and writes nothing. Its account is
// named rescue, a name the provisioner does not reserve, as after a change of auth.break_glass.username while it is switched off. One
// replica, rows only; well under a second beside the database.
func TestR_AUTH_014_NoLoginProviderReachesTheLocalAdministrator(t *testing.T) {
	e := newEnv(t)
	a := e.newReplica("a", replicaOpts{valkey: vkDead})
	fx := e.newFixture(a)
	ctx := context.Background()
	bg := e.insertBreakGlass("rescue")
	_, secPAT := e.securityAdministrator(a)
	if _, err := a.manager.CreateGroup(ctx, admin, principal.NewGroup{Name: "team-web"}); err != nil {
		t.Fatal(err)
	}
	s := a.serve(e, nil)

	// untouched says that nothing of the account changed: its row and its memberships.
	untouched := func(t *testing.T) {
		t.Helper()
		e := e.at(t)
		if n := e.scalar(`SELECT count(*) FROM principal p JOIN app_user u ON u.principal_id = p.id
			WHERE p.id = $1::uuid AND p.name = 'rescue' AND p.status = 'active' AND u.email IS NULL
			  AND u.display_name = 'Break-glass administrator' AND u.last_login_at IS NULL`, bg); n != 1 {
			t.Error("the local administrator's row changed")
		}
		if n := e.scalar(`SELECT count(*) FROM group_membership WHERE member_id = $1::uuid`, bg); n != 0 {
			t.Errorf("%d memberships of the local administrator", n)
		}
	}
	identity := func(subject any) map[string]any {
		return map[string]any{"identities": []any{map[string]any{"provider": "corp", "subject": subject}}}
	}
	for _, c := range []struct {
		name, method, path string
		body               map[string]any
	}{
		{"a linked identity", patch, "/api/v1/users/rescue", identity("sub-mallory")},
		{"a pending link", patch, "/api/v1/users/rescue", identity(nil)},
		{"an email address", patch, "/api/v1/users/rescue", map[string]any{"email": "mallory@example.com"}},
		{"a display name", patch, "/api/v1/users/rescue", map[string]any{"displayName": "Mallory"}},
		{"an enable", post, "/api/v1/users/rescue/enable", nil},
		{"a group", patch, "/api/v1/users/rescue/groups", map[string]any{"add": []string{"team-web"}}},
		{"a group left", patch, "/api/v1/users/rescue/groups", map[string]any{"remove": []string{"team-web"}}},
		{"a group's member", patch, "/api/v1/groups/team-web/members", map[string]any{"add": []string{"rescue"}}},
		{"a new group's member", post, "/api/v1/groups", map[string]any{"name": "team-new", "members": []string{"rescue"}}},
	} {
		t.Run("R-AUTHZ-011 R-AUTH-014 "+c.name+" of the local administrator is refused to every caller", func(t *testing.T) {
			s := s.at(t)
			e := e.at(t)
			for who, bearer := range map[string]string{"identities:write alone": secPAT, "the administrator": fx.adminToken} {
				if rp := s.call(c.method, c.path, bearer, c.body, "If-Match", "*", idemHd, who+c.name); rp.Status != 409 || rp.code() != "break_glass_immutable" {
					t.Errorf("%s: %d %s", who, rp.Status, rp.Body)
				}
			}
			untouched(t)
			if n := e.scalar(`SELECT count(*) FROM user_identity WHERE user_id = $1::uuid`, bg); n != 0 {
				t.Errorf("%d login identities of the local administrator", n)
			}
		})
	}

	t.Run("R-AUTHZ-011 the role-holder guard counts the local administrator, which no role binding names", func(t *testing.T) {
		e := e.at(t)
		qs := q.New(e.conn())
		for role, want := range map[string]bool{"": true, "admin": true, "auditor": false} {
			if held, err := qs.IdentityHoldsRole(ctx, q.IdentityHoldsRoleParams{ID: bg, Role: role}); err != nil || held != want {
				t.Errorf("role %q: held %v, want %v (%v)", role, held, want, err)
			}
		}
	})

	for _, c := range []struct {
		name, plant string
		claims      principal.LoginClaims
	}{
		{"a linked identity", `INSERT INTO user_identity (user_id, provider_id, issuer, subject, linked_at)
			VALUES ($1::uuid, 'corp', 'https://idp.example.com', 'sub-planted', now())`, claims("mallory", "sub-planted")},
		{
			"a pending link", `INSERT INTO user_identity (user_id, provider_id, issuer) VALUES ($1::uuid, 'corp', 'https://idp.example.com')`,
			claims("rescue", "sub-pending"),
		},
	} {
		t.Run("R-AUTH-014 a login that resolves to the local administrator through "+c.name+" is refused", func(t *testing.T) {
			a := a.at(t)
			e := e.at(t)
			e.exec(`ALTER TABLE user_identity DISABLE TRIGGER USER`)
			e.exec(c.plant, bg)
			e.exec(`ALTER TABLE user_identity ENABLE TRIGGER USER`)
			defer e.exec(`DELETE FROM user_identity WHERE user_id = $1::uuid`, bg)
			if c.claims.Subject == "sub-planted" { // the other statement that resolves a subject: the CI exchange refuses the marked row
				rows, err := q.New(e.conn()).CiExchangeTriggeringUser(ctx, q.CiExchangeTriggeringUserParams{Issuer: c.claims.Issuer, Subject: c.claims.Subject})
				if err != nil || len(rows) != 1 || !rows[0].IsBreakGlass {
					t.Errorf("the CI exchange reads the link as %+v, %v", rows, err)
				}
			}
			if p, err := a.provisioner.SignIn(ctx, c.claims); !errors.Is(err, principal.ErrBreakGlass) {
				t.Errorf("signed in as %+v, %v", p, err)
			}
			untouched(t)
			if n := e.scalar(`SELECT count(*) FROM user_identity WHERE user_id = $1::uuid AND subject = 'sub-pending'`, bg); n != 0 {
				t.Error("the refused login claimed the pending link")
			}
		})
	}
}
