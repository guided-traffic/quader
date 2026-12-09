package v1

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/ci"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/config"
)

// R-CI-024: a mapping's body carries the three derived grant kinds into the save, and a read shows them in the shape of
// CiGrants: serviceAccounts always, the claim groups and the triggering user when set. Microseconds.
func TestR_CI_024_AMappingBodyCarriesTheDerivedGrantKinds(t *testing.T) {
	s := &Server{}
	s.o.API.Config.MaxRequestBodyBytes = config.MiB
	body := `{"name": "m", "priority": 1, "match": {"claim": "project_id", "equals": "1"}, "grants": {"policies": ["p"],
		"serviceAccounts": ["deploy-bot"],
		"groupsFromClaim": {"claim": "groups_direct", "template": "gitlab-{{ value | slug }}", "allowed": ["gitlab-*"]},
		"triggeringUser": {"loginProvider": "gitlab"}}}`
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	in, err := s.decodeMapping(httptest.NewRecorder(), r)
	if err != nil {
		t.Fatal(err)
	}
	g := in.Grants
	if !slices.Equal(g.ServiceAccounts, []string{"deploy-bot"}) || g.GroupsFromClaim == nil || g.TriggeringUser == nil || g.TriggeringUser.LoginProvider != "gitlab" {
		t.Fatalf("decoded %+v", g)
	}
	out, _ := json.Marshal(grantsOut(g))
	for _, member := range []string{`"serviceAccounts":["deploy-bot"]`, `"groupsFromClaim":{"claim":"groups_direct"`, `"triggeringUser":{"loginProvider":"gitlab"}`} {
		if !strings.Contains(string(out), member) {
			t.Errorf("the read %s lacks %s", out, member)
		}
	}
	plain, _ := json.Marshal(grantsOut(claims.Spec{Policies: []string{"p"}}))
	if string(plain) != `{"policies":["p"],"groups":[],"inline":[],"serviceAccounts":[]}` {
		t.Errorf("a mapping without a derived kind reads %s", plain)
	}
}

// R-CI-024, Q-CI-107, Q-CI-108: the dry run lists the rendered claim names with their group or reason, always as an array, and
// an issuance record shows what its contributions derived with the names the principals have now. Microseconds.
func TestR_CI_024_TheDryRunAndTheRecordShowWhatWasDerived(t *testing.T) {
	ev, _ := json.Marshal(evaluateOut(ci.EvaluateResult{ClaimGroups: []ci.ClaimGroupOutcome{{Name: "gitlab-a", GroupID: "g1"}, {Name: "gitlab-b", Reason: ci.IgnoredNoSuchGroup}}}))
	if !strings.Contains(string(ev), `"claimGroups":[{"name":"gitlab-a","groupId":"g1"},{"name":"gitlab-b","reason":"no_such_group"}]`) {
		t.Errorf("the dry run reads %s", ev)
	}
	if none, _ := json.Marshal(evaluateOut(ci.EvaluateResult{})); !strings.Contains(string(none), `"claimGroups":[]`) {
		t.Errorf("a dry run without claim groups reads %s", none)
	}
	body := issuanceBody(ci.Issuance{
		Groups: []ci.IssuanceGroup{{ID: "g1", Name: "team-a", FromClaim: true}},
		Derived: ci.IssuanceDerived{
			TriggeringUserBound: true, TriggeringUser: &ci.IssuancePrincipal{ID: "u-7", Name: "alice"},
			ServiceAccounts: []ci.IssuancePrincipal{{ID: "sa-1"}},
		},
		ClaimGroupsIgnored: &ci.ClaimGroupsIgnored{Names: []ci.IgnoredClaimGroup{{Name: "x", Reason: ci.IgnoredNotAllowed}}, Count: 3},
	})
	d := body.Derived
	if !body.Groups[0].FromClaim || !d.TriggeringUserBound || d.TriggeringUser == nil || *d.TriggeringUser.Name != "alice" ||
		len(d.ServiceAccounts) != 1 || d.ServiceAccounts[0].Name != nil || d.ClaimGroupsIgnored == nil || d.ClaimGroupsIgnored.Count != 3 {
		t.Errorf("the record reads %+v", body)
	}
	if empty := issuanceBody(ci.Issuance{}).Derived; empty.ServiceAccounts == nil || empty.TriggeringUser != nil || empty.ClaimGroupsIgnored != nil {
		t.Errorf("a record without a derived kind reads %+v", empty)
	}
}
