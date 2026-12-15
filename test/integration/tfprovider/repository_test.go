//go:build integration

package tfprovider

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"

	tfconfig "github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// upstream is a stub npm registry over TLS: it answers the probe -/ping and records the Authorization of every request. No
// package is served and nothing is stored.
type upstream struct {
	srv  *httptest.Server
	mu   sync.Mutex
	auth []string
}

func newUpstream(t *testing.T) *upstream {
	t.Helper()
	u := &upstream{}
	u.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u.mu.Lock()
		u.auth = append(u.auth, r.Header.Get("Authorization"))
		u.mu.Unlock()
		if r.URL.Path != "/-/ping" {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, "{}")
	}))
	t.Cleanup(u.srv.Close)
	return u
}

// lastAuth is the Authorization of the last request, "" for none.
func (u *upstream) lastAuth() string {
	u.mu.Lock()
	defer u.mu.Unlock()
	if len(u.auth) == 0 {
		return ""
	}
	return u.auth[len(u.auth)-1]
}

// newRemoteEnv is newEnv with an upstream the replica may reach: the stub's certificate trusted, loopback allowed by the egress
// address policy.
func newRemoteEnv(t *testing.T, up *upstream) *env {
	t.Helper()
	ca := testenv.WriteFile(t, t.TempDir(), "upstream-ca.pem",
		string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: up.srv.Certificate().Raw})))
	s := testenv.NewStack(t, testenv.StackOptions{Name: "tfprepo", Env: []string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(ca) + "]",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
	}})
	admin := s.User("tf-admin")
	s.Bind("admin", admin)
	e := &env{t: t, stack: s, token: s.Token(admin, scope.Scope{Inherit: true, Admin: true})}
	e.replica = s.Start(t, testenv.ReplicaOptions{Name: "tfprepo-api", Role: "api"})
	// A local or remote repository is deleted by its job, which a worker runs (R-REPO-013); the destroy waits for it.
	s.Start(t, testenv.ReplicaOptions{Name: "tfprepo-worker", Role: "worker"})
	return e
}

// repository reads a repository through the API; a status other than 200 is returned with an empty map.
func (e *env) repository(project, key string) (int, map[string]any) {
	e.t.Helper()
	a := e.do("GET", "/api/v1/projects/"+project+"/repositories/"+key, nil)
	if a.Status != http.StatusOK {
		return a.Status, map[string]any{}
	}
	return a.Status, a.JSON(e.t)
}

// wantRepository compares members of the repository the API reads, by JSON pointer, with the values as fmt prints them.
func (e *env) wantRepository(project, key string, want map[string]string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		status, doc := e.repository(project, key)
		if status != http.StatusOK {
			return fmt.Errorf("the API answers %d for the repository %s/%s", status, project, key)
		}
		for ptr, v := range want {
			var cur any = doc
			for _, seg := range strings.Split(strings.TrimPrefix(ptr, "/"), "/") {
				switch c := cur.(type) {
				case map[string]any:
					cur = c[seg]
				case []any:
					i, err := strconv.Atoi(seg)
					if err != nil || i >= len(c) {
						return fmt.Errorf("%s/%s has no %s", project, key, ptr)
					}
					cur = c[i]
				default:
					cur = nil
				}
			}
			if got := fmt.Sprint(cur); got != v {
				return fmt.Errorf("%s/%s reads %s = %s, want %s", project, key, ptr, got, v)
			}
		}
		return nil
	}
}

// reposGone is the check of a destroy: the API answers 404 for every repository and the project.
func (e *env) reposGone(project string, keys ...string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		for _, k := range keys {
			if status, _ := e.repository(project, k); status != http.StatusNotFound {
				return fmt.Errorf("the API answers %d for the destroyed repository %s/%s, want 404", status, project, k)
			}
		}
		return e.projectGone(project)(nil)
	}
}

func TestR_TFP_007_R_TFP_010_LocalRemoteAndVirtual(t *testing.T) {
	up := newUpstream(t)
	e := newRemoteEnv(t, up)
	const project = "tfp-repos"
	body := func(localDesc string, timeout int) string {
		return fmt.Sprintf(`resource "quader_project" "p" {
  key          = %q
  display_name = "Repositories"
}

resource "quader_repository" "local" {
  project     = quader_project.p.key
  key         = "npm-local"
  format      = "npm"
  class       = "local"
  description = %q
  local = {
    package_ownership = "off"
  }
  timeouts {
    delete = "2m"
  }
}

resource "quader_repository" "remote" {
  project = quader_project.p.key
  key     = "npm-remote"
  format  = "npm"
  class   = "remote"
  remote = {
    url                = %q
    connect_timeout_ms = %d
    extra_hosts        = [{ pattern = "CDN.example.com" }]
  }
  timeouts {
    delete = "2m"
  }
}

resource "quader_repository" "virtual" {
  project = quader_project.p.key
  key     = "npm"
  format  = "npm"
  class   = "virtual"
  virtual = {
    members       = [quader_repository.local.key, quader_repository.remote.key]
    deploy_target = quader_repository.local.key
  }
  npm = {
    latest_strategy = "newest-published"
  }
}

data "quader_repository_defaults" "npm" {
  project = quader_repository.remote.project # read after the remote holds npm-remote
  format  = "npm"
  class   = "remote"
}

data "quader_repository" "virtual" {
  project = quader_project.p.key
  key     = quader_repository.virtual.key
}
`, project, localDesc, strings.TrimSuffix(up.srv.URL, "/"), timeout)
	}
	first, second := config(e.endpoint(), e.token, body("Builds", 5000)), config(e.endpoint(), e.token, body("Builds of the team", 7000))
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providers(),
		CheckDestroy:             e.reposGone(project, "npm", "npm-local", "npm-remote"),
		Steps: []resource.TestStep{
			{
				// The block of another class is refused at plan, before anything is created.
				Config: second + `
resource "quader_repository" "wrong" {
  project = quader_project.p.key
  key     = "npm-wrong"
  format  = "npm"
  class   = "local"
  remote = {
    url = "https://registry.npmjs.org/"
  }
}
`,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`A remote block on a local repository`),
			},
			{
				// Create: the configured members as written, the rest the server's; the URL in its configured spelling although
				// the server stores it with a trailing slash; the next plan is empty.
				Config: first,
				Check: resource.ComposeAggregateTestCheckFunc(
					e.wantRepository(project, "npm-local", map[string]string{"/description": "Builds", "/local/packageOwnership": "off"}),
					e.wantRepository(project, "npm-remote", map[string]string{
						"/remote/url": up.srv.URL + "/", "/remote/connectTimeoutMs": "5000",
						"/remote/extraHosts/0/pattern": "cdn.example.com",
					}),
					e.wantRepository(project, "npm", map[string]string{
						"/virtual/members":      "[npm-local npm-remote]",
						"/virtual/deployTarget": "npm-local", "/npm/latestStrategy": "newest-published",
					}),
					resource.TestCheckResourceAttr("quader_repository.remote", "id", project+"/npm-remote"),
					resource.TestCheckResourceAttr("quader_repository.remote", "remote.url", strings.TrimSuffix(up.srv.URL, "/")),
					resource.TestCheckResourceAttr("quader_repository.remote", "remote.read_timeout_ms", "15000"),
					resource.TestCheckResourceAttr("quader_repository.remote", "remote.password_set", "false"),
					resource.TestCheckNoResourceAttr("quader_repository.local", "remote"),
					resource.TestCheckResourceAttr("data.quader_repository_defaults.npm", "suggested_key", "npm-remote-2"),
					resource.TestCheckResourceAttr("data.quader_repository_defaults.npm", "repository.remote.url", "https://registry.npmjs.org/"),
					resource.TestCheckResourceAttr("data.quader_repository.virtual", "class", "virtual"),
					resource.TestCheckResourceAttr("data.quader_repository.virtual", "virtual.members.1", "npm-remote"),
				),
				ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
			},
			{
				// A member the configuration does not name is changed in the screen; the next change of a named member is a merge
				// patch that leaves it as the screen set it, and the plan after is empty.
				PreConfig: func() {
					a := e.do("PATCH", "/api/v1/projects/"+project+"/repositories/npm-remote", map[string]any{"remote": map[string]any{"readTimeoutMs": 30000}},
						"Content-Type", "application/merge-patch+json", "If-Match", "*")
					if a.Status != http.StatusOK {
						t.Fatalf("the screen's change answered %d %s", a.Status, a.Body)
					}
				},
				Config: second,
				Check: resource.ComposeAggregateTestCheckFunc(
					e.wantRepository(project, "npm-local", map[string]string{"/description": "Builds of the team"}),
					e.wantRepository(project, "npm-remote", map[string]string{"/remote/connectTimeoutMs": "7000", "/remote/readTimeoutMs": "30000"}),
					resource.TestCheckResourceAttr("quader_repository.remote", "remote.read_timeout_ms", "30000"),
				),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("quader_repository.local", plancheck.ResourceActionUpdate),
						plancheck.ExpectResourceAction("quader_repository.remote", plancheck.ResourceActionUpdate),
						plancheck.ExpectResourceAction("quader_repository.virtual", plancheck.ResourceActionNoop),
					},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				// Import by <project>/<key> fills what the state holds.
				Config:                  second,
				ResourceName:            "quader_repository.remote",
				ImportState:             true,
				ImportStateId:           project + "/npm-remote",
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"remote.url", "remote.extra_hosts.0.pattern"},
			},
		},
	})
}

// noValue fails a plan or a state whose JSON (terraform show -json) holds the value.
type noValue struct{ value string }

func (c noValue) CheckPlan(_ context.Context, req plancheck.CheckPlanRequest, resp *plancheck.CheckPlanResponse) {
	b, err := json.Marshal(req.Plan)
	if err != nil {
		resp.Error = err
		return
	}
	if strings.Contains(string(b), c.value) {
		resp.Error = fmt.Errorf("the plan holds the write-only password")
	}
}

func (c noValue) CheckState(_ context.Context, req statecheck.CheckStateRequest, resp *statecheck.CheckStateResponse) {
	b, err := json.Marshal(req.State)
	if err != nil {
		resp.Error = err
		return
	}
	if strings.Contains(string(b), c.value) {
		resp.Error = fmt.Errorf("the state holds the write-only password")
	}
}

func TestR_TFP_008_ThePasswordIsInNoStateAndNoPlan(t *testing.T) {
	up := newUpstream(t)
	e := newRemoteEnv(t, up)
	const project, key = "tfp-secret", "npm-remote"
	const first, rotated = "tfp-first-password-4711", "tfp-rotated-password-0815"
	repo := func(version int) string {
		return config(e.endpoint(), e.token, fmt.Sprintf(`resource "quader_project" "p" {
  key          = %q
  display_name = "Secrets"
}

# The password comes as a pipeline gives it: an ephemeral variable, which Terraform keeps out of the plan as the provider keeps
# the write-only argument out of the plan and the state.
variable "upstream_password" {
  type      = string
  sensitive = true
  ephemeral = true
}

resource "quader_repository" "remote" {
  project                    = quader_project.p.key
  key                        = %q
  format                     = "npm"
  class                      = "remote"
  remote_password_wo         = var.upstream_password
  remote_password_wo_version = %d
  remote = {
    url       = %q
    auth_mode = "basic"
    username  = "ci"
  }
}
`, project, key, version, up.srv.URL+"/"))
	}
	password := func(v string) tfconfig.Variables {
		return tfconfig.Variables{"upstream_password": tfconfig.StringVariable(v)}
	}
	// probe asks the server to test the saved upstream, which sends the stored credentials to the stub.
	probe := func(password string) resource.TestCheckFunc {
		return func(*terraform.State) error {
			if a := e.do("POST", "/api/v1/projects/"+project+"/repositories/"+key+"/upstream-test", nil); a.Status != http.StatusOK {
				return fmt.Errorf("the upstream test answered %d %s", a.Status, a.Body)
			}
			if got, want := up.lastAuth(), "Basic "+base64.StdEncoding.EncodeToString([]byte("ci:"+password)); got != want {
				return fmt.Errorf("the upstream received %q, want the configured password", got)
			}
			return nil
		}
	}
	checks := func(password string) resource.ConfigPlanChecks {
		return resource.ConfigPlanChecks{
			PreApply:             []plancheck.PlanCheck{noValue{password}},
			PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan(), noValue{password}},
		}
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providers(),
		CheckDestroy:             e.reposGone(project, key),
		Steps: []resource.TestStep{
			{
				Config:            repo(1),
				ConfigVariables:   password(first),
				Check:             resource.ComposeAggregateTestCheckFunc(probe(first), resource.TestCheckResourceAttr("quader_repository.remote", "remote.password_set", "true")),
				ConfigPlanChecks:  checks(first),
				ConfigStateChecks: []statecheck.StateCheck{noValue{first}},
			},
			{
				// The password removed in the screen: the refresh reads no stored value, the plan sends it again.
				PreConfig: func() {
					a := e.do("PATCH", "/api/v1/projects/"+project+"/repositories/"+key,
						map[string]any{"remote": map[string]any{"password": nil}},
						"Content-Type", "application/merge-patch+json", "If-Match", "*")
					if a.Status != http.StatusOK {
						t.Fatalf("removing the password answered %d %s", a.Status, a.Body)
					}
				},
				Config:          repo(1),
				ConfigVariables: password(first),
				Check:           probe(first),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply:             []plancheck.PlanCheck{plancheck.ExpectResourceAction("quader_repository.remote", plancheck.ResourceActionUpdate), noValue{first}},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				ConfigStateChecks: []statecheck.StateCheck{noValue{first}},
			},
			{
				// A rotation is a raised version.
				Config:            repo(2),
				ConfigVariables:   password(rotated),
				Check:             probe(rotated),
				ConfigPlanChecks:  checks(rotated),
				ConfigStateChecks: []statecheck.StateCheck{noValue{rotated}},
			},
		},
	})
}
