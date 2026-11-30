//go:build integration

package backup

import (
	"fmt"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/journal"
)

// TestR_AUTHZ_010_TheValuesBindAgainWhatAReplayRemoved: a restore runs with a values file that declares two group bindings the
// journal removed after the restore point, one by authz.role.unbound and one by group.deleted. The replay removes them; quader
// migrate (ApplyDeclared) binds both again, the deleted group created anew, because the values file rules them all (Q-AUTHZ-235). A
// second run writes nothing. Integration, the backup area's stack, under a second, bytes.
func TestR_AUTHZ_010_TheValuesBindAgainWhatAReplayRemoved(t *testing.T) {
	e := newJEnv(t)
	e.stack.User("pa", "platform-admins")
	e.stack.User("keeper", "keepers")
	gid, keep := e.principalID("group", "platform-admins"), e.principalID("group", "keepers")
	e.stack.Exec("INSERT INTO authz_role_binding (role, principal_id, source, declared_name) VALUES ('admin', $1::uuid, 'configuration', 'platform-admins'), ('auditor', $2::uuid, 'configuration', 'keepers')", gid, keep)
	declared := []config.AuthzRoleBinding{{Role: "admin", Group: "platform-admins"}, {Role: "auditor", Group: "keepers"}}
	svc, groups := e.declaredServices()

	_, out := e.replayEvents(
		ev{"authz.role.unbound", fmt.Sprintf(`{"role":"admin","principalId":%q,"principal":"group:platform-admins"}`, gid)},
		ev{"group.deleted", fmt.Sprintf(`{"principalId":%q,"name":"keepers"}`, keep)},
	)
	e.want(out, journal.Applied, journal.Applied)
	bound := func(role, group string) bool {
		return e.count(`SELECT count(*)::text FROM authz_role_binding b JOIN principal p ON p.id = b.principal_id
		                WHERE b.role = $1 AND p.kind = 'group' AND p.name = $2 AND b.source = 'configuration'`, role, group) == "1"
	}
	if bound("admin", "platform-admins") || bound("auditor", "keepers") {
		t.Fatal("the replay must remove both bindings")
	}

	res, err := svc.ApplyDeclared(t.Context(), declared, groups)
	if err != nil {
		t.Fatal(err)
	}
	if !bound("admin", "platform-admins") || !bound("auditor", "keepers") {
		t.Fatalf("quader migrate did not bind the declared groups again: %+v", res)
	}
	if !slices.Contains(res.Bound, "admin/group:platform-admins") || !slices.Contains(res.Bound, "auditor/group:keepers") ||
		!slices.Equal(res.GroupsCreated, []string{"keepers"}) {
		t.Errorf("outcome = %+v", res)
	}
	if res, err = svc.ApplyDeclared(t.Context(), declared, groups); err != nil || res.Changed() {
		t.Errorf("a second run = %+v, %v; want nothing written", res, err)
	}
}
