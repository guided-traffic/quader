//go:build integration

package ci

import (
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/oidcstub"
)

// A project's provisioning pipeline (R-CI-041): an Owner chooses, on an issuer available to projects, a pipeline that administers
// the project, never more than the Owner's role in it, never another project, and only while its writer is an Owner (Q-CI-141).
// Integration tier (ci): a web replica for the exchange and an api replica for the management calls, two empty projects, subject
// tokens of the issuer double, no package bytes.

func projectChoiceOf(project, name string) string {
	return "/api/v1/projects/" + project + "/ci/provisioning/" + xIssuer + "/" + name
}

func TestR_CI_041_AnOwnersChoiceAdministersTheProjectWhileTheOwnerIsOne(t *testing.T) {
	x := newXEnv(t, options{})
	a := x.web("web-a")
	m := x.stack.Start(t, testenv.ReplicaOptions{Name: "api-m", Role: "api"})
	x.mu.Lock()
	x.reps = append(x.reps, m)
	x.mu.Unlock()
	x.issuer(m)
	for _, key := range []string{"web", "shop"} {
		wantStatus(t, x.do(m, "POST", "/api/v1/projects", map[string]any{"key": key, "displayName": key}), 201, "")
	}
	carol, bob := x.stack.User("owen"), x.stack.User("mara")
	x.stack.User("devon")
	carolPAT := x.stack.Token(carol, scope.Scope{Inherit: true, Admin: true})
	bobPAT := x.stack.Token(bob, scope.Scope{Inherit: true, Admin: true})
	// carol owns both projects: the choice of web still never reaches shop.
	x.addOwner("web", carol.ID)
	x.addOwner("shop", carol.ID)
	epoch := x.addMember("web", bob.ID, "maintainer")
	minEpoch := []string{"Quader-Authz-Min-Epoch", epoch}
	body := choice("1234", 10, []string{"web"})

	wantStatus(t, x.as(m, bobPAT, "PUT", projectChoiceOf("web", "provision"), body, minEpoch...), 403, "forbidden")
	wantStatus(t, x.do(m, "PUT", projectChoiceOf("web", "provision"), body), 403, "forbidden")
	// The Maintainer lacks ci:write; the administrator holds it and is no Owner, which is in the audit with the project (Q-AUTHZ-15550).
	x.stack.RefusedChange("ops", "project", "web", "role:owner")
	created := x.as(m, carolPAT, "PUT", projectChoiceOf("web", "provision"), body, minEpoch...)
	wantStatus(t, created, 201, "")
	if got := created.JSON(t)["tier"]; got != "project:web" {
		t.Errorf("the choice's tier %v, want project:web", got)
	}
	x.settled()

	tok := wantToken(t, x.exchange(a, x.mint(oidcstub.MintOptions{}), "scope", "admin")).Token
	t.Run("the job administers the Owner's project", func(t *testing.T) {
		x := x.at(t)
		wantStatus(t, x.as(m, tok, "PUT", "/api/v1/projects/web/members/user:devon", map[string]any{"role": "developer"}), 201, "")
		wantStatus(t, x.as(m, tok, "GET", "/api/v1/projects/web/ci/provisioning", nil), 200, "")
	})
	t.Run("the job writes nothing in another project, nor its own choices", func(t *testing.T) {
		x := x.at(t)
		wantStatus(t, x.as(m, tok, "PUT", "/api/v1/projects/shop/members/user:devon", map[string]any{"role": "developer"}), 403, "ci_token_restricted")
		wantStatus(t, x.as(m, tok, "PUT", projectChoiceOf("web", "provision"), body), 403, "ci_token_restricted")
		wantStatus(t, x.as(m, tok, "POST", "/api/v1/projects", map[string]any{"key": "by-job", "displayName": "by-job"}), 403, "forbidden")
	})

	t.Run("the choice stops working once its writer is no Owner", func(t *testing.T) {
		x := x.at(t)
		x.exec(`UPDATE project_member SET role = 'maintainer' WHERE principal_id = $1::uuid AND project_id = (SELECT id FROM project WHERE key = 'web')`, carol.ID)
		x.bump("authz", nil)
		x.settled()
		// The token now answers as a non-member's credential does: the project is not there for it.
		within(t, "the token loses the Owner role with its writer", 10*time.Second, func() bool {
			return x.as(m, tok, "PUT", "/api/v1/projects/web/members/user:devon", map[string]any{"role": "reader"}).Status == 404
		})
		wantOAuth(t, x.exchange(a, x.mint(oidcstub.MintOptions{}), "scope", "admin"), 400, "invalid_scope", "scope_not_granted")
		list := x.as(m, carolPAT, "GET", "/api/v1/projects/web/ci/provisioning", nil)
		wantStatus(t, list, 200, "")
		items, _ := list.JSON(t)["items"].([]any)
		if len(items) != 1 {
			t.Fatalf("the list holds %d choices, want 1: %s", len(items), list.Body)
		}
		by, _ := items[0].(map[string]any)["chosenBy"].(map[string]any)
		if by["name"] != "owen" || by["owner"] != false {
			t.Errorf("chosenBy %v, want owen, no longer an Owner", by)
		}
	})
}
