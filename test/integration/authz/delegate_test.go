//go:build integration

package authz

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// TestR_AUTHZ_025_ADelegateWritesThroughTheAPI: delegated policy management over HTTP on three replicas (R-AUTHZ-025).
// The Owner alice names lead-web a manager of team-web-publish by giving it manage there; lead-web, who is no member of
// the project and a member of web-pub, reads the policy, adds dave with fewer actions than it holds, and is refused
// what the fixed rule refuses. The project's list answers it its policy only, /authz/me names it, and an Owner's write
// is unaffected.
func TestR_AUTHZ_025_ADelegateWritesThroughTheAPI(t *testing.T) {
	f := newProjectAPI(t)
	lead, pub := f.e.User("lead-web"), f.e.Group("web-pub")
	f.e.Join(pub, lead)
	alice := f.alice.Name
	const web = "/api/v1/projects/web/policies"
	const policy = web + "/team-web-publish"

	wantStatus(t, f.cl.Do(alice, "POST", web, projectPolicyBody("team-web-publish", []string{"npm"},
		entry("group:web-pub", "annotate", "deploy", "read"), entry("user:lead-web", "deploy", "manage", "read"))), 201, "")
	wantStatus(t, f.cl.Do(alice, "POST", web, projectPolicyBody("other", []string{"npm"}, entry("user:carol", "read"))), 201, "")

	g := f.cl.Do(lead.Name, "GET", policy, nil, f.current()...)
	wantStatus(t, g, 200, "")
	body := func(entries ...map[string]any) map[string]any {
		b := projectPolicyBody("team-web-publish", []string{"npm"}, entries...)
		b["description"] = g.JSON(t)["description"]
		return b
	}
	own := []map[string]any{entry("group:web-pub", "annotate", "deploy", "read"), entry("user:lead-web", "deploy", "manage", "read")}

	t.Run("R-AUTHZ-025 the list answers the delegate the policies it manages, and /authz/me names them", func(t *testing.T) {
		f := f.at(t)
		list := f.cl.Do(lead.Name, "GET", web, nil)
		wantStatus(t, list, 200, "")
		if got := listNames(t, list); !slices.Equal(got, []string{"team-web-publish"}) {
			t.Fatalf("list %v", got)
		}
		raw, _ := json.Marshal(f.cl.Do(lead.Name, "GET", "/api/v1/authz/me", nil).JSON(t)["delegatedPolicies"])
		if string(raw) != `[{"name":"team-web-publish","project":"web"}]` {
			t.Fatalf("delegatedPolicies %s", raw)
		}
	})
	t.Run("R-AUTHZ-025 the delegate adds dave with deploy and read", func(t *testing.T) {
		f := f.at(t)
		r := f.cl.Do(lead.Name, "PUT", policy, body(append(slices.Clone(own), entry("user:dave", "deploy", "read"))...), "If-Match", g.Header.Get("ETag"))
		wantStatus(t, r, 200, "")
		g = r
		if n := f.e.Number("SELECT count(*) FROM audit_event WHERE action = 'authz.policy.updated' AND details->>'as' = 'delegated-manager'"); n != 1 {
			t.Fatalf("%d events of a delegated manager", n)
		}
	})
	for _, tc := range []struct {
		name string
		body map[string]any
		code string
	}{
		{"delete, which it does not hold", body(append(slices.Clone(own), entry("user:dave", "deploy", "read"), entry("user:carol", "delete"))...), "delegate_action_not_held"},
		{"manage", body(append(slices.Clone(own), entry("user:dave", "deploy", "manage", "read"))...), "delegate_action_not_held"},
		{"a change of the entry of its group", body(entry("group:web-pub", "read"), own[1], entry("user:dave", "deploy", "read")), "delegate_own_entry"},
		{"a change of the repositories", func() map[string]any {
			b := body(append(slices.Clone(own), entry("user:dave", "deploy", "read"))...)
			b["resources"] = map[string]any{"repositories": []string{"npm", "extra"}}
			return b
		}(), "delegate_policy_fixed"},
	} {
		t.Run("R-AUTHZ-025 the delegate is refused "+tc.name, func(t *testing.T) {
			f := f.at(t)
			wantStatus(t, f.cl.Do(lead.Name, "PUT", policy, tc.body, "If-Match", g.Header.Get("ETag")), 403, tc.code)
		})
	}
	t.Run("R-AUTHZ-029 a refusal is in the audit with the policy and the capability, and names nobody the change was for", func(t *testing.T) {
		f := f.at(t)
		if ev := f.e.RefusedChange(lead, "permission_policy", "web/team-web-publish", "policies:write"); strings.Contains(ev, "carol") || strings.Contains(ev, "dave") {
			t.Errorf("the event names a principal of the change: %s", ev)
		}
	})
	t.Run("R-AUTHZ-025 anonymous stays a level, never an entry", func(t *testing.T) {
		f := f.at(t)
		r := f.cl.Do(lead.Name, "PUT", policy, body(append(slices.Clone(own), entry("user:dave", "deploy", "read"), entry("anonymous", "read"))...), "If-Match", g.Header.Get("ETag"))
		wantProblem(t, r, 422, "principal_not_allowed")
	})
	t.Run("R-AUTHZ-025 the delegate validates its draft and finds people, but deletes, creates and reads no other policy", func(t *testing.T) {
		f := f.at(t)
		v := body(append(slices.Clone(own), entry("user:carol", "read"))...)
		v["project"] = "web"
		wantStatus(t, f.cl.Do(lead.Name, "POST", "/api/v1/authz/validate-policy", v), 200, "")
		wantStatus(t, f.cl.Do(lead.Name, "GET", "/api/v1/projects/web/principals?q=da", nil), 200, "")
		wantStatus(t, f.cl.Do(lead.Name, "DELETE", policy, nil), 404, "")
		wantStatus(t, f.cl.Do(lead.Name, "POST", web, projectPolicyBody("mine", []string{"npm"})), 404, "")
		wantStatus(t, f.cl.Do(lead.Name, "GET", web+"/other", nil), 404, "")
	})
	t.Run("R-AUTHZ-025 an instance-wide policy has no delegate", func(t *testing.T) {
		f := f.at(t)
		global := policyBody("global-pub", entry("user:lead-web", "manage", "read"))
		wantStatus(t, f.cl.Do(f.admin.Name, "POST", policies, global), 201, "")
		gg := f.cl.Do(f.admin.Name, "GET", policies+"/global-pub", nil)
		wantStatus(t, f.cl.Do(lead.Name, "PUT", policies+"/global-pub", policyBody("global-pub", entry("user:lead-web", "manage", "read"), entry("user:dave", "read")),
			"If-Match", gg.Header.Get("ETag")), 403, "forbidden")
	})
	t.Run("R-AUTHZ-025 the Owner is no delegate: it changes the repositories", func(t *testing.T) {
		f := f.at(t)
		g := f.cl.Do(alice, "GET", policy, nil, f.current()...)
		b := body(append(slices.Clone(own), entry("user:dave", "deploy", "read"))...)
		b["resources"] = map[string]any{"repositories": []string{"npm", "extra"}}
		wantStatus(t, f.cl.Do(alice, "PUT", policy, b, "If-Match", g.Header.Get("ETag")), 200, "")
	})
}
