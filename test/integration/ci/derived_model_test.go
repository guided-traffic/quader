//go:build integration

package ci

import (
	"errors"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/ci"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// R-CI-024's model through the mapping service, in process: the API refuses the derived grant kinds until the exchange
// applies them (internal/api/v1, TestR_CI_024_TheDerivedGrantKindsAreRefusedUntilBuilt), so the test calls the service the
// way the API's handler does. It holds what only the database and the wiring show: a service account is stored by its
// principal ID and read by its name, an unknown one is unknown_service_account, a deleted one drops out of the list, a
// project's tier refuses service accounts by its tier before it looks for them (Q-CI-99, Q-CI-101); and the login providers of
// auth.oidc.providers reach the save of a triggering user (Q-CI-103). One web replica, rows of bytes; about 2 s, most of it
// the replica's start.
func TestR_CI_024_TheMappingServiceStoresServiceAccountsAndChecksLoginProviders(t *testing.T) {
	e := newEnv(t, options{signIn: true})
	a := e.web("web-a")
	e.issuer(t, a, "gitlab-main", false)
	wantStatus(t, e.do(a, "POST", issuersPath, map[string]any{
		"name": "gitlab-sso", "kind": "gitlab", "issuer": "https://sso.invalid", "publicIssuer": false, "validate": false, "availableToProjects": true,
	}), 201, "")
	bot := e.stack.ServiceAccount("deploy-bot")
	svc := a.App.CIMappings()
	caller := authz.Subject{Kind: principal.KindUser, Name: "ops"}
	pinned, err := claims.ParseCondition([]byte(`{"all": [{"claim": "project_id", "equals": "1"}, {"claim": "ref_protected", "equals": true}]}`))
	if err != nil {
		t.Fatal(err)
	}
	in := func(name string, priority int, g claims.Spec) ci.MappingInput {
		return ci.MappingInput{Name: name, Priority: priority, Match: pinned, Grants: g}
	}
	refusedWith := func(t *testing.T, err error, code, pointer string) {
		t.Helper()
		var pe *errs.Error
		if !errors.As(err, &pe) || pe.Code != code || len(pe.Fields) == 0 || pe.Fields[0].Pointer != pointer {
			t.Fatalf("%v, want %s at %s", err, code, pointer)
		}
	}

	t.Run("R-CI-024 an unknown service account is refused at its member", func(t *testing.T) {
		_, err := svc.Create(t.Context(), caller, "gitlab-main", in("accounts", 1, claims.Spec{ServiceAccounts: []string{"deploy-bot", "nobody"}}))
		refusedWith(t, err, errs.CodeUnknownServiceAccount, "/grants/serviceAccounts/1")
	})
	t.Run("R-CI-024 a service account is stored by its ID, read by its name and drops out when deleted", func(t *testing.T) {
		e := e.at(t)
		res, err := svc.Create(t.Context(), caller, "gitlab-main", in("accounts", 1, claims.Spec{ServiceAccounts: []string{"deploy-bot"}}))
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(res.Mapping.Grants.ServiceAccounts, []string{"deploy-bot"}) || !slices.Equal(res.Mapping.ServiceAccountIDs, []string{bot.ID}) {
			t.Fatalf("saved %v %v", res.Mapping.Grants.ServiceAccounts, res.Mapping.ServiceAccountIDs)
		}
		if stored := e.text(`SELECT grants->'serviceAccounts'->>0 FROM ci_mappings WHERE name = 'accounts'`); stored != bot.ID {
			t.Fatalf("the row stores %q, want the account's ID", stored)
		}
		e.exec(`DELETE FROM principal WHERE id = $1::uuid`, bot.ID)
		m, err := svc.Get(t.Context(), "gitlab-main", "accounts")
		if err != nil || len(m.Grants.ServiceAccounts) != 0 || len(m.ServiceAccountIDs) != 0 {
			t.Fatalf("after the account's deletion: %v %v, %v", m.Grants.ServiceAccounts, m.ServiceAccountIDs, err)
		}
	})
	t.Run("R-CI-024 a project's tier refuses service accounts by its tier, before it looks for them", func(t *testing.T) {
		g := in("accounts", 1, claims.Spec{ServiceAccounts: []string{"nobody"}})
		g.Issuer = "gitlab-main"
		_, err := svc.CreateIn(t.Context(), caller, testenv.DefaultProject, nil, g)
		refusedWith(t, err, errs.CodeDerivedGrantNotAllowedInTier, "/grants/serviceAccounts")
	})
	t.Run("R-CI-024 the triggering user's login provider is configured and has the CI issuer's issuer", func(t *testing.T) {
		readAll := claims.Spec{Inline: []claims.InlineGrant{{
			Repositories: []string{"*/*"}, Packages: &claims.PatternSet{Include: []string{"*"}}, Actions: []claims.Action{claims.Read},
		}}}
		bound := func(provider string) claims.Spec {
			g := readAll
			g.TriggeringUser = &claims.TriggeringUser{LoginProvider: provider}
			return g
		}
		_, err := svc.Create(t.Context(), caller, "gitlab-main", in("bound", 2, bound(testenv.LoginProvider)))
		refusedWith(t, err, errs.CodeLoginProviderIssuerMismatch, "/grants/triggeringUser/loginProvider")
		_, err = svc.Create(t.Context(), caller, "gitlab-sso", in("bound", 2, bound("keycloak")))
		refusedWith(t, err, errs.CodeUnknownLoginProvider, "/grants/triggeringUser/loginProvider")
		res, err := svc.Create(t.Context(), caller, "gitlab-sso", in("bound", 2, bound(testenv.LoginProvider)))
		if err != nil {
			t.Fatal(err)
		}
		if tu := res.Mapping.Grants.TriggeringUser; tu == nil || tu.LoginProvider != testenv.LoginProvider || tu.IfUnknown != claims.IfUnknownDeny {
			t.Fatalf("saved %+v", tu)
		}
	})
}
