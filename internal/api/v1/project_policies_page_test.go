package v1

import (
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/api/edge/edgetest"
	"github.com/guided-traffic/quader/internal/authz"
)

// TestR_AUTHZ_021_PoliciesAreInTheOrderOfTheNamesTheyShow: the list of every project's policies is ordered by the name a row shows,
// then by project with the policy of no project first, not by the stored "<project>/<name>"; pages of two and the descending sort
// keep every policy once (Q-UI-2604).
func TestR_AUTHZ_021_PoliciesAreInTheOrderOfTheNamesTheyShow(t *testing.T) {
	policy := func(project, name string) authz.Policy {
		p := authz.Policy{PolicyInput: authz.PolicyInput{Name: name}}
		if project != "" {
			p = storedPolicy(p, project)
		}
		return p
	}
	want := []string{"web/admins", "readers", "web/readers", "web-shop/readers", "app/writers", "zeta"}
	for _, desc := range []bool{false, true} {
		lq, err := ParseList(httptest.NewRequest("GET", "/x?limit=2", nil), ListSpec{}, edgetest.Paging(apiCfg()))
		if err != nil {
			t.Fatal(err)
		}
		lq.Desc = desc
		var got []string
		for len(got) <= len(want) {
			page := pagePolicies(lq, []authz.Policy{
				policy("web-shop", "readers"), policy("web", "readers"), policy("", "zeta"), policy("web", "admins"), policy("app", "writers"), policy("", "readers"),
			})
			for _, p := range page.Items {
				got = append(got, p.Name)
			}
			if page.NextCursor == nil {
				break
			}
			last := viewPolicy(page.Items[len(page.Items)-1])
			lq.After = []string{last.Name, ""}
			if last.Project != nil {
				lq.After[1] = *last.Project
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("descending %t: %v, want %v", desc, got, want)
		}
		slices.Reverse(want)
	}
}
