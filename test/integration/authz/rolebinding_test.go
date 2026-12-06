//go:build integration

package authz

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/test/integration/stack"
)

// The role-binding guards against PostgreSQL (R-AUTH-019) and the unbind of the
// last administrator, which no guard keeps (Q-AUTHZ-360).

func codeOf(err error) string {
	if e, ok := errs.As(err); ok {
		return e.Code
	}
	return ""
}

// TestR_AUTHZ_022_TheLastAdministratorIsUnbound: two unbinds on two replicas at
// once remove both administrators while the break-glass administrator is
// disabled; the installation is left without one.
func TestR_AUTHZ_022_TheLastAdministratorIsUnbound(t *testing.T) {
	e := stack.New(t)
	x, y := e.User("x"), e.User("y")
	e.Admin(x)
	e.Admin(y)
	a, b := e.NewReplica("web-a", stack.Options{}), e.NewReplica("web-b", stack.Options{})
	ctx := context.Background()
	actor := authz.Subject{Kind: x.Kind, ID: x.ID, Name: x.Name}
	var wg sync.WaitGroup
	results := make([]error, 2)
	for i, c := range []struct {
		r   *stack.Replica
		ref string
	}{{a, "user:x"}, {b, "user:y"}} {
		wg.Go(func() { _, results[i] = c.r.Service.UnbindRole(ctx, actor, authz.RoleAdmin, c.ref) })
	}
	wg.Wait()
	for i, err := range results {
		if err != nil {
			t.Fatalf("unbind %d: %v", i, err)
		}
	}
	if n := e.Number("SELECT count(*) FROM authz_role_binding WHERE role = 'admin'"); n != 0 {
		t.Fatalf("%d admin bindings left", n)
	}
}

func TestR_AUTH_019_ABindingWaitsForAutoJoinOfTheGroup(t *testing.T) {
	e := stack.New(t)
	root := e.User("root")
	e.Admin(root)
	ops := e.Group("ops")
	a := e.NewReplica("web-a", stack.Options{})
	ctx := context.Background()
	// Turning on auto-join, holding the group's lock as the identity area does,
	// not committed yet.
	tx, err := a.DB.ControlPool().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "SELECT 1 FROM user_group WHERE principal_id = $1::uuid FOR UPDATE", ops.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "UPDATE user_group SET auto_join = true WHERE principal_id = $1::uuid", ops.ID); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	var berr error
	go func() {
		defer close(done)
		_, _, berr = a.Service.BindRole(ctx, authz.Subject{Kind: root.Kind, ID: root.ID, Name: root.Name}, authz.RoleAuditor, "group:ops")
	}()
	select {
	case <-done:
		t.Fatalf("the binding did not wait for the auto-join change: %v", berr)
	case <-time.After(300 * time.Millisecond):
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	<-done
	if codeOf(berr) != "auto_join_admin_conflict" {
		t.Fatalf("binding a role to a group that became auto-join: %v", berr)
	}
	if n := e.Number("SELECT count(*) FROM authz_role_binding WHERE principal_id = $1::uuid", ops.ID); n != 0 {
		t.Fatal("an auto-join group got a role binding")
	}
}
