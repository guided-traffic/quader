package authz

import (
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
)

// TestR_AUTH_027_AnAdminParentOfANonAdministratorCannotDeriveATokenThatOutranksIt: admin: true counts only for an owner who holds
// the role admin (capabilities, R-AUTH-024 TOK-009). For an owner with another system role (an auditor here) such a token exercises
// none of that role's capabilities, and a token derived from it with the role's items would: R-AUTH-027 lets system items only be
// kept or dropped, so the derivation rule refuses that child whatever admin says.
func TestR_AUTH_027_AnAdminParentOfANonAdministratorCannotDeriveATokenThatOutranksIt(t *testing.T) {
	const capability = string(AuditRead)
	e := newTestEngine(t, newFixture().bind(RoleAuditor, "user-ann"), nil)
	owner := userSub("user-ann", "ann")

	parentScope := scope.Scope{Inherit: true, Admin: true}
	childScope := scope.Scope{Inherit: true, System: []string{capability}}

	parent := bearer(owner)
	parent.Scope = &parentScope
	child := bearer(owner)
	child.Scope = &childScope

	held, err := e.Holds(t.Context(), parent, capability)
	if err != nil {
		t.Fatal(err)
	}
	if held {
		t.Fatalf("the admin: true token of an auditor exercises %s; the premise of the test is gone", capability)
	}
	held, err = e.Holds(t.Context(), child, capability)
	if err != nil {
		t.Fatal(err)
	}
	if !held {
		t.Fatalf("a token of an auditor that names %s does not exercise it; the premise of the test is gone", capability)
	}
	if childScope.Within(parentScope) {
		t.Fatal("the derivation rule admits a child that exercises a capability its admin parent does not")
	}
}
