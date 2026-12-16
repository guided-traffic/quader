//go:build integration

package identity

import (
	"context"
	"errors"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/config"
)

// TestR_AUTHZ_010_ADeclaredUsersRoleStaysWithThePrincipalItBound: authz.role_bindings declares `admin` for the user alice. Alice
// changes her login at the provider; her next sign-in keeps the name alice (user.rename_conflict, reason declared), so a second
// identity that presents the name alice is refused as username_taken and the next quader migrate binds nobody else. When the name
// moves anyway (a rename written around the sign-in), quader migrate refuses to move the declaration to the principal that holds the
// name now and leaves the role where it was (R-AUTH-007, R-AUTHZ-010). Integration, the identity area's PostgreSQL, under a second,
// rows of bytes.
func TestR_AUTHZ_010_ADeclaredUsersRoleStaysWithThePrincipalItBound(t *testing.T) {
	e := newEnv(t)
	a := e.newReplica("a", replicaOpts{valkey: vkDead})
	ctx := context.Background()
	svc := authz.NewService(authz.ServiceOptions{DB: a.db, Changes: a.changes, Recorder: a.recorder, Principals: a.principals})
	declared := []config.AuthzRoleBinding{{Role: "admin", User: "alice"}}
	holder := func() (id, name string) {
		t.Helper()
		row := e.admin.QueryRow(ctx, `SELECT b.principal_id::text, p.name FROM authz_role_binding b JOIN principal p ON p.id = b.principal_id
		                                   WHERE b.role = 'admin' AND b.source = 'configuration'`)
		if err := row.Scan(&id, &name); err != nil {
			t.Fatalf("the declared admin binding: %v", err)
		}
		return id, name
	}

	alice, err := a.provisioner.SignIn(ctx, claims("alice", "sub-alice"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ApplyDeclared(ctx, declared, a.manager); err != nil {
		t.Fatal(err)
	}
	if id, _ := holder(); id != alice.ID {
		t.Fatalf("the declaration bound %s, not alice %s", id, alice.ID)
	}

	t.Run("a sign-in does not rename a principal a declaration binds", func(t *testing.T) {
		p, err := a.provisioner.SignIn(ctx, claims("alice2", "sub-alice"))
		if err != nil || p.ID != alice.ID || p.Name != "alice" {
			t.Fatalf("%+v %v", p, err)
		}
		evs := a.rec.named(audit.EventUserRenameConflict)
		if len(evs) != 1 || evs[0].Reason != "declared" {
			t.Fatalf("user.rename_conflict: %+v", evs)
		}
	})
	t.Run("the declared name stays taken, so quader migrate binds nobody else", func(t *testing.T) {
		if _, err := a.provisioner.SignIn(ctx, claims("alice", "sub-mallory")); !errors.Is(err, principal.ErrUsernameTaken) {
			t.Fatalf("a second identity named alice: %v", err)
		}
		out, err := svc.ApplyDeclared(ctx, declared, a.manager)
		if err != nil || out.Changed() {
			t.Fatalf("%+v %v", out, err)
		}
		if id, name := holder(); id != alice.ID || name != "alice" {
			t.Fatalf("admin is held by %s (%s)", name, id)
		}
	})
	t.Run("a name that moved anyway is no reason to move the role", func(t *testing.T) {
		e := e.at(t)
		// A rename around the sign-in, as no code path of the product writes it.
		e.exec(`UPDATE principal SET name = 'alice2' WHERE id = $1::uuid`, alice.ID)
		mallory, err := a.provisioner.SignIn(ctx, claims("alice", "sub-mallory"))
		if err != nil || mallory.ID == alice.ID {
			t.Fatalf("%+v %v", mallory, err)
		}
		_, err = svc.ApplyDeclared(ctx, declared, a.manager)
		if !errors.Is(err, authz.ErrDeclared) {
			id, name := holder()
			t.Fatalf("quader migrate answered %v: admin is held by %s (%s), alice is %s", err, name, id, alice.ID)
		}
		if id, _ := holder(); id != alice.ID {
			t.Fatalf("admin moved to %s", id)
		}
		if n := e.scalar(`SELECT count(*) FROM authz_role_binding WHERE principal_id = $1::uuid`, mallory.ID); n != 0 {
			t.Fatalf("%d bindings of the principal that took the name", n)
		}
	})
}
