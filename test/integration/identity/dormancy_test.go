//go:build integration

package identity

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_AUTH_021_DormantUsersAreDisabledAndOneSignInEnablesThem is R-AUTH-021's acceptance criterion: a user whose last interactive
// sign-in lies 91 days back is disabled by one run of user-dormancy with reason dormant, its PAT gets 401 principal_disabled with the
// sign-in hint and works again after one OIDC sign-in; a user 80 days back is warned once, a user 10 days back is left alone.
func TestR_AUTH_021_DormantUsersAreDisabledAndOneSignInEnablesThem(t *testing.T) {
	e := newEnv(t)
	a := e.newReplica("a", replicaOpts{valkey: vkDead})
	ctx := context.Background()
	period, warning := 90*24*time.Hour, 14*24*time.Hour

	p, err := a.provisioner.SignIn(ctx, claims("dora", "sub-dora"))
	if err != nil {
		t.Fatal(err)
	}
	dora, err := a.manager.GetUser(ctx, p.Name)
	if err != nil {
		t.Fatal(err)
	}
	pat := a.pat(dora)
	warned, fresh := a.user("wanda"), a.user("fred")
	back := func(name string, days int) {
		e.exec(`UPDATE app_user SET last_interactive_auth_at = now() - make_interval(days => $2)
		         WHERE principal_id = (SELECT id FROM principal WHERE kind = 'user' AND name = $1)`, name, days)
	}
	back("dora", 91)
	back(warned.Name, 80)
	back(fresh.Name, 10)

	res, err := a.manager.RunDormancy(ctx, period, warning)
	if err != nil || res.Disabled != 1 || res.Warned != 1 {
		t.Fatalf("first run: %+v %v; want one disabled and one warned", res, err)
	}
	if again, err := a.manager.RunDormancy(ctx, period, warning); err != nil || again.Disabled != 0 || again.Warned != 0 {
		t.Fatalf("a second run: %+v %v; want nothing", again, err)
	}
	if evs := a.rec.named(audit.EventUserDormancyWarning); len(evs) != 1 || evs[0].Subject.Name != warned.Name {
		t.Fatalf("warnings: %+v", evs)
	}
	if got := e.scalar(`SELECT count(*) FROM app_user u JOIN principal p ON p.id = u.principal_id
	                     WHERE p.name = 'dora' AND p.status = 'disabled' AND u.disabled_reason = 'dormant'`); got != 1 {
		t.Fatal("dora is not disabled with reason dormant")
	}
	waitFor(t, "the PAT of the dormant user is refused with principal_disabled", 5*time.Second, func() bool {
		_, err := a.bearer(pat.Secret, "/api/v1/users/me")
		e, ok := errs.As(err)
		return ok && e.Code == errs.CodePrincipalDisabled && strings.Contains(e.Detail, "one sign-in")
	})
	if _, err := a.provisioner.SignIn(ctx, claims("dora", "sub-dora")); err != nil {
		t.Fatalf("the sign-in of the dormant user: %v", err)
	}
	waitFor(t, "the PAT works again after one sign-in", 5*time.Second, func() bool {
		_, err := a.bearer(pat.Secret, "/api/v1/users/me")
		return err == nil
	})
	back("dora", 91)
	if res, err := a.manager.RunDormancy(ctx, 0, warning); err != nil || res != (principal.DormancyResult{}) {
		t.Fatalf("dormancy_period 0: %+v %v; want the task off", res, err)
	}
}

// TestR_AUTH_021_DormancyDisablesTheLastAdministrator: the dormancy task disables a dormant administrator like every other
// user, the last holder of admin too, while no break-glass account exists (Q-AUTHZ-360).
func TestR_AUTH_021_DormancyDisablesTheLastAdministrator(t *testing.T) {
	e := newEnv(t)
	a := e.newReplica("a", replicaOpts{valkey: vkDead})
	solo := a.user("solo")
	e.bindRole("admin", solo.ID)
	e.exec(`UPDATE app_user SET last_interactive_auth_at = now() - make_interval(days => 91) WHERE principal_id = $1::uuid`, solo.ID)
	res, err := a.manager.RunDormancy(context.Background(), 90*24*time.Hour, 0)
	if err != nil || res.Disabled != 1 || res.Kept != 0 {
		t.Fatalf("%+v %v; want the last administrator disabled", res, err)
	}
	if got := e.scalar(`SELECT count(*) FROM principal WHERE id = $1::uuid AND status = 'disabled'`, solo.ID); got != 1 {
		t.Fatal("the last administrator is still active")
	}
}
