package authz

import (
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
)

// TestR_ARCH_032_ARejectedSelectorIsNeverKept: the decision point's cache of selectors keeps no text that does not parse and none over
// the grammar's length, so a signed-in caller cannot fill a replica's memory with them (Q-AUTHZ-467): neither through the questions
// asked of a grant before it is saved, which leave nothing at all, nor through a decision on a stored scope, which keeps the
// selector that parses beside them. Unit, 5,000 texts of about 20 bytes and one of 2 KiB, milliseconds.
func TestR_ARCH_032_ARejectedSelectorIsNeverKept(t *testing.T) {
	f := newFixture().repo("apt-local", "local", "apt", "").repo("npm-local", "local", "npm", "").
		policy(policyDef{name: "all", selectors: []string{"@any"}, entries: map[string][]string{idAlice: {"read"}}})
	e := newTestEngine(t, f, nil)
	alice := userSub(idAlice, "alice")
	bad := []string{"it/" + strings.Repeat("a", 2048)}
	for i := range 5000 {
		bad = append(bad, "no selector "+strconv.Itoa(i))
	}
	kept := func() int { return len(e.compile.sels) + len(e.compile.res) }

	before := kept()
	saved := append([]string{"it/apt-*"}, bad...)
	if !e.HidesIndexFor(t.Context(), alice, instanceContext, saved, PatternLists{Include: []string{"acme-*"}}, []string{"read"}) {
		t.Error("the selector that parses does not count beside those that do not")
	}
	if got := e.PathPatternProblems(t.Context(), []Subject{alice}, instanceContext, saved, nil, []string{"x/**"}); len(got) != 1 {
		t.Errorf("problems %+v, want one", got)
	}
	if n := kept(); n != before {
		t.Errorf("the questions of a save left %d entries in the cache", n-before)
	}

	alice.Scope = &scope.Scope{Repositories: []scope.Grant{{Repositories: append(bad, inst("npm-local")), Actions: []string{"read"}}}}
	if d := e.Decide(t.Context(), alice, npmRead("npm-local", "x")); !d.Allowed() {
		t.Errorf("the scope's selector that parses does not count beside those that do not: %+v", d)
	}
	if n := kept(); n != before+1 {
		t.Errorf("a decision left %d entries in the cache, want the one selector that parses", n-before)
	}
}

// TestR_AUTHZ_013_ATokenExercisesARoleOnlyOfAnAdministrator: an operation declared {role: <role>} admits a token only with admin: true
// and an owner who holds admin, as the token's capabilities do; any other holder of the role passes it through a session alone.
// Unit, two role bindings, microseconds.
func TestR_AUTHZ_013_ATokenExercisesARoleOnlyOfAnAdministrator(t *testing.T) {
	e := newTestEngine(t, newFixture().bind(RoleAuditor, idAlice).bind(RoleAuditor, idBob).bind(RoleAdmin, idBob), nil)
	alice, bob := userSub(idAlice, "alice"), userSub(idBob, "bob")
	admin, plain := &scope.Scope{Inherit: true, Admin: true}, &scope.Scope{Inherit: true}
	for _, tc := range []struct {
		name  string
		sub   Subject
		scope *scope.Scope
		want  bool
	}{
		{"an auditor's session", alice, nil, true},
		{"an auditor's token with admin: true", alice, admin, false},
		{"an auditor's token without it", alice, plain, false},
		{"the token with admin: true of an administrator who is an auditor", bob, admin, true},
		{"an administrator's token without it", bob, plain, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.sub.Scope = tc.scope
			if got := e.HoldsOn(e.Index(), tc.sub, "role:auditor"); got != tc.want {
				t.Fatalf("role:auditor held = %v, want %v", got, tc.want)
			}
		})
	}
}
