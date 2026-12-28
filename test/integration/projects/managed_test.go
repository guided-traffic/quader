//go:build integration

package projects

import (
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/managed"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// managedEnv is a stack with an administrator, an api replica and a provisioning choice of the issuer double (test/oidcstub):
// the tokens of R-TFP-013's marking, made by the real exchange. The issuer is open to projects, so a project's CI mapping can
// name it.
type managedEnv struct {
	t           *testing.T
	s           *testenv.Stack
	r           *testenv.Replica
	admin, ci   string
	issuer      string
	choice      string
	choiceOwner string // the principal reference a marker names
}

// at is the managedEnv as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *managedEnv) at(t *testing.T) *managedEnv {
	if e == nil {
		return nil
	}
	c := *e
	c.t = t
	c.s = e.s.For(t)
	return &c
}

func newManagedEnv(t *testing.T, name string) *managedEnv {
	t.Helper()
	s := testenv.NewStack(t, testenv.StackOptions{Name: name, Env: []string{testenv.PipelineEgress}})
	admin := s.User("tfm-admin")
	s.Bind("admin", admin)
	adminToken := s.Token(admin, scope.Scope{Inherit: true, Admin: true})
	r := s.Start(t, testenv.ReplicaOptions{Name: name + "-api", Role: "api"})
	pipe := testenv.StartPipeline(t)
	pipe.Issuer(s, r, adminToken, "gitlab-main")
	s.Exec(`UPDATE ci_issuers SET available_to_projects = true WHERE name = 'gitlab-main'`)
	pipe.Choose(s, r, adminToken, "gitlab-main", "platform")
	return &managedEnv{
		t: t, s: s, r: r, admin: adminToken, ci: pipe.Token(s, r), issuer: "gitlab-main", choice: "platform",
		choiceOwner: "ci:gitlab-main/provisioning:platform",
	}
}

// do sends a request; marking adds the provider's header.
func (e *managedEnv) do(token, method, path string, body any, marking bool, hdr ...string) testenv.Answer {
	e.t.Helper()
	if marking {
		hdr = append(hdr, managed.Header, managed.HeaderTerraform)
	}
	return e.s.Do(e.r, method, path, token, body, hdr...)
}

func (e *managedEnv) want(a testenv.Answer, status int, what string) map[string]any {
	e.t.Helper()
	if a.Status != status {
		e.t.Fatalf("%s: %d %s, want %d", what, a.Status, a.Body, status)
	}
	if len(a.Body) == 0 {
		return nil
	}
	return a.JSON(e.t)
}

// marker is the managedBy of a read, nil for none.
func marker(doc map[string]any) map[string]any {
	m, _ := doc["managedBy"].(map[string]any)
	return m
}

func (e *managedEnv) wantMarked(what string, doc map[string]any) map[string]any {
	e.t.Helper()
	m := marker(doc)
	if m == nil || m["principal"] != e.choiceOwner || m["lastWrite"] == nil {
		e.t.Fatalf("%s: managedBy %v, want the choice %s with a time", what, doc["managedBy"], e.choiceOwner)
	}
	return m
}

func (e *managedEnv) wantUnmarked(what string, doc map[string]any) {
	e.t.Helper()
	if m := marker(doc); m != nil {
		e.t.Fatalf("%s: managedBy %v, want none", what, m)
	}
}

// TestR_TFP_013_AProvisioningWriteMarksAndAScreenWriteKeepsIt: a project the choice's token creates with the provider's header
// reads managedBy with the choice; an administrator's change of its display name succeeds and leaves the marker and its time.
func TestR_TFP_013_AProvisioningWriteMarksAndAScreenWriteKeepsIt(t *testing.T) {
	e := newManagedEnv(t, "tfmark")
	created := e.want(e.do(e.ci, "POST", base, map[string]any{"key": "tfm-web", "displayName": "Web"}, true), 201, "the create")
	first := e.wantMarked("the create's answer", created)

	read := e.do(e.admin, "GET", base+"/tfm-web", nil, false)
	if m := e.wantMarked("the read", e.want(read, 200, "the read")); m["lastWrite"] != first["lastWrite"] {
		t.Fatalf("the read's time %v, the create's %v", m["lastWrite"], first["lastWrite"])
	}
	changed := e.want(e.do(e.admin, "PUT", base+"/tfm-web", map[string]any{"displayName": "Web platform"}, false,
		"If-Match", read.Header.Get("ETag")), 200, "the administrator's change")
	if changed["displayName"] != "Web platform" {
		t.Fatalf("the change answered %v", changed)
	}
	if m := e.wantMarked("the change's answer", changed); m["lastWrite"] != first["lastWrite"] {
		t.Fatalf("the change moved the marker's time from %v to %v", first["lastWrite"], m["lastWrite"])
	}
}

// TestR_TFP_013_TheHeaderMarksWithTheWriter: the header marks only with a provisioning choice's token (Q-TFP-29), and then each
// resource of the first cut; the header of another token changes no marker; deleting the choice ends its markers.
func TestR_TFP_013_TheHeaderMarksWithTheWriter(t *testing.T) {
	e := newManagedEnv(t, "tfheader")
	e.s.User("tfm-dave")

	t.Run("the header of an administrator's token marks nothing", func(t *testing.T) {
		e := e.at(t)
		e.wantUnmarked("the create", e.want(e.do(e.admin, "POST", base, map[string]any{"key": "tfm-admin", "displayName": "A"}, true), 201, "the create"))
	})
	t.Run("the choice's token without the header marks nothing", func(t *testing.T) {
		e := e.at(t)
		e.wantUnmarked("the create", e.want(e.do(e.ci, "POST", base, map[string]any{"key": "tfm-plain", "displayName": "P"}, false), 201, "the create"))
	})
	if n := e.s.Number(`SELECT count(*) FROM managed_marker`); n != 0 {
		t.Fatalf("%d markers before a marking write, want 0", n)
	}

	p := base + "/tfm-ci"
	e.wantMarked("the project", e.want(e.do(e.ci, "POST", base, map[string]any{"key": "tfm-ci", "displayName": "CI"}, true), 201, "the project"))
	e.want(e.do(e.ci, "PUT", p+"/members/user:tfm-dave", map[string]any{"role": "maintainer"}, true), 201, "the member")
	e.wantMarked("the repository", e.want(e.do(e.ci, "POST", p+"/repositories",
		map[string]any{"key": "tfm-npm", "class": "local", "format": "npm"}, true), 201, "the repository"))
	e.wantMarked("the policy", e.want(e.do(e.ci, "POST", p+"/policies",
		map[string]any{"name": "tfm-read", "resources": map[string]any{"repositories": []string{"tfm-npm"}}, "entries": []any{}}, true), 201, "the policy"))
	e.wantMarked("the mapping", e.want(e.do(e.ci, "POST", p+"/ci/mappings", map[string]any{
		"name": "tfm-build", "priority": 100, "issuer": e.issuer,
		"match":  map[string]any{"all": []any{map[string]any{"claim": "project_id", "equals": "1234"}}},
		"grants": map[string]any{"policies": []string{"tfm-read"}},
	}, true), 201, "the mapping"))

	const theme = "/api/v1/system/theme"
	e.wantMarked("the theme", e.want(e.do(e.ci, "PUT", theme, map[string]any{"theme": "warm"}, true), 200, "the theme as it is"))

	t.Run("a marking caller is told the marker and that its writes mark", func(t *testing.T) {
		e := e.at(t)
		for _, path := range []string{p, p + "/members", p + "/repositories/tfm-npm", p + "/policies/tfm-read", p + "/ci/mappings/" + e.issuer + "/tfm-build", theme} {
			a := e.do(e.ci, "GET", path, nil, true)
			doc := e.want(a, 200, path)
			if got := a.Header.Get(managed.Header); got != e.choiceOwner {
				t.Errorf("%s: the answer's %s is %q, want %s", path, managed.Header, got, e.choiceOwner)
			}
			if path != p+"/members" {
				e.wantMarked(path, doc)
			}
			if a := e.do(e.admin, "GET", path, nil, true); a.Header.Get(managed.Header) != "" {
				t.Errorf("%s: an administrator's writes mark, says the answer", path)
			}
		}
	})
	t.Run("the theme's marker is not for everyone", func(t *testing.T) {
		e := e.at(t)
		e.wantMarked("an administrator's read", e.want(e.do(e.admin, "GET", theme, nil, false), 200, "the theme"))
		e.wantUnmarked("an anonymous read", e.want(e.do("", "GET", theme, nil, false), 200, "the theme"))
		erin := e.s.Token(e.s.User("tfm-erin"), scope.Scope{Inherit: true})
		e.wantUnmarked("a user's read", e.want(e.do(erin, "GET", theme, nil, false), 200, "the theme"))
	})
	t.Run("the reads carry the marker", func(t *testing.T) {
		e := e.at(t)
		e.wantMarked("the project", e.want(e.do(e.admin, "GET", p, nil, false), 200, "the project"))
		e.wantMarked("the repository", e.want(e.do(e.admin, "GET", p+"/repositories/tfm-npm", nil, false), 200, "the repository"))
		e.wantMarked("the policy", e.want(e.do(e.admin, "GET", p+"/policies/tfm-read", nil, false), 200, "the policy"))
		e.wantMarked("the mapping", e.want(e.do(e.admin, "GET", p+"/ci/mappings/"+e.issuer+"/tfm-build", nil, false), 200, "the mapping"))
		members, _ := e.want(e.do(e.admin, "GET", p+"/members", nil, false), 200, "the members")["items"].([]any)
		found := false
		for _, m := range members {
			m := m.(map[string]any)
			if m["principal"] == "user:tfm-dave" {
				found = true
				e.wantMarked("the member", m)
			}
		}
		if !found {
			t.Fatalf("the members %v lack user:tfm-dave", members)
		}
	})
	t.Run("the header of an administrator's token changes no marker", func(t *testing.T) {
		e := e.at(t)
		before := e.s.Text(`SELECT written_at::text FROM managed_marker WHERE member_principal_id IS NOT NULL`)
		e.want(e.do(e.admin, "PUT", p+"/members/user:tfm-dave", map[string]any{"role": "developer"}, true), 200, "the role lowered")
		if after := e.s.Text(`SELECT written_at::text FROM managed_marker WHERE member_principal_id IS NOT NULL`); after != before {
			t.Fatalf("the member's marker moved from %s to %s", before, after)
		}
	})
	t.Run("deleting the choice ends its markers", func(t *testing.T) {
		e := e.at(t)
		if n := e.s.Number(`SELECT count(*) FROM managed_marker`); n != 6 {
			t.Fatalf("%d markers, want 6: the project, the member, the repository, the policy, the mapping and the theme", n)
		}
		e.want(e.do(e.admin, "DELETE", "/api/v1/ci/issuers/"+e.issuer+"/provisioning/"+e.choice, nil, false), 204, "the choice's delete")
		if n := e.s.Number(`SELECT count(*) FROM managed_marker`); n != 0 {
			t.Fatalf("%d markers after the choice's delete, want 0", n)
		}
		e.wantUnmarked("the project", e.want(e.do(e.admin, "GET", p, nil, false), 200, "the project"))
	})
}
