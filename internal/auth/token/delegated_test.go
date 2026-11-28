package token

import (
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_AUTH_027_DelegatedTokenRules is the rule set of a token a project Owner
// issues (Q-AUTHZ-177, Q-AUTH-192): repository rights only, and never self-rotatable.
func TestR_AUTH_027_DelegatedTokenRules(t *testing.T) {
	cases := []struct {
		name          string
		sc            scope.Scope
		selfRotatable bool
		code, pointer string
	}{
		{"R-AUTHZ-026 repository rights only are allowed", scope.Scope{Inherit: true}, false, "", ""},
		{"R-AUTHZ-026 a system item is refused", scope.Scope{Inherit: true, System: []string{"identities:read"}}, false, errs.CodeInvalidScope, ""},
		{"R-AUTHZ-026 admin true is refused", scope.Scope{Inherit: true, Admin: true}, false, errs.CodeInvalidScope, ""},
		{"a self-rotatable token is refused", scope.Scope{Inherit: true}, true, errs.CodeValidation, "/selfRotatable"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := checkDelegated(c.sc, c.selfRotatable)
			if c.code == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			e, ok := errs.As(err)
			if !ok || e.Code != c.code || e.Status() != 422 {
				t.Fatalf("%v", err)
			}
			if c.pointer != "" && (len(e.Fields) != 1 || e.Fields[0].Pointer != c.pointer) {
				t.Fatalf("fields %+v", e.Fields)
			}
		})
	}
}

// TestR_AUTH_024_AnAccountsScopeNamesNoRepositoryOutsideIt: a token of a project's service account names repositories of that
// project only, and one of a repository's account that repository only; a class selector, another project, a glob in the project
// part and, for a repository's account, another repository are 422 invalid_scope. An instance-wide account is not checked.
func TestR_AUTH_024_AnAccountsScopeNamesNoRepositoryOutsideIt(t *testing.T) {
	grant := func(sel ...string) scope.Scope {
		return scope.Scope{Repositories: []scope.Grant{{Repositories: sel, Actions: []string{"read"}}}}
	}
	for _, c := range []struct {
		name                string
		sc                  scope.Scope
		project, repository string
		ok                  bool
	}{
		{"an inheriting scope of a project's account", scope.Scope{Inherit: true}, "web", "", true},
		{"a key and a key pattern of the project", grant("web/npm-internal", "web/npm-*:npm"), "web", "", true},
		{"a key of another project", grant("web/npm-internal", "shop/npm-internal"), "web", "", false},
		{"a glob in the project part", grant("w*/npm-internal"), "web", "", false},
		{"a class selector", grant("@any-local:npm"), "web", "", false},
		{"the repository of a repository's account", grant("web/npm-internal"), "web", "npm-internal", true},
		{"another repository of the same project for a repository's account", grant("web/npm-other"), "web", "npm-internal", false},
		{"a pattern for a repository's account", grant("web/npm-*"), "web", "npm-internal", false},
		{"an instance-wide account names any repository", grant("@any", "shop/x"), "", "", true},
	} {
		t.Run("R-AUTH-024 "+c.name, func(t *testing.T) {
			err := checkAccountScope(c.sc, c.project, c.repository)
			if c.ok {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if e, ok := errs.As(err); !ok || e.Code != errs.CodeInvalidScope || e.Status() != 422 {
				t.Fatalf("%v", err)
			}
		})
	}
}
