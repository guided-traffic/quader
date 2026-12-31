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

// upstream is a stub npm registry over TLS: it answers the probe -/ping and records the Authorization and the headers of every
// request. No package is served and nothing is stored.
type upstream struct {
	srv  *httptest.Server
	mu   sync.Mutex
	auth []string
	last http.Header
}

func newUpstream(t *testing.T) *upstream {
	t.Helper()
	u := &upstream{}
	u.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u.mu.Lock()
		u.auth = append(u.auth, r.Header.Get("Authorization"))
		u.last = r.Header.Clone()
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

// lastHeader is the header of the last request, "" for none.
func (u *upstream) lastHeader(name string) string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.last.Get(name)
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
	body := func(localDesc string, timeout, pace int, deployTarget string) string {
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
    limits = {
      max_artifact_bytes               = 0
      max_upstream_requests_per_minute = %d
    }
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
    deploy_target = %s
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
`, project, localDesc, strings.TrimSuffix(up.srv.URL, "/"), timeout, pace, deployTarget)
	}
	first := config(e.endpoint(), e.token, body("Builds", 5000, 600, "quader_repository.local.key"))
	second := config(e.endpoint(), e.token, body("Builds of the team", 7000, 0, "null"))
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
						// The code's 0 is the API's null.
						"/remote/limits/maxArtifactBytes": "<nil>", "/remote/limits/maxUpstreamRequestsPerMinute": "600",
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
				// patch that leaves it as the screen set it, and the plan after is empty. The deploy target the configuration no longer
				// names is cleared: the virtual repository takes no writes.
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
					e.wantRepository(project, "npm-remote", map[string]string{"/remote/connectTimeoutMs": "7000", "/remote/readTimeoutMs": "30000", "/remote/limits/maxUpstreamRequestsPerMinute": "<nil>"}),
					e.wantRepository(project, "npm", map[string]string{"/virtual/deployTarget": "<nil>"}),
					resource.TestCheckResourceAttr("quader_repository.remote", "remote.read_timeout_ms", "30000"),
				),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("quader_repository.local", plancheck.ResourceActionUpdate),
						plancheck.ExpectResourceAction("quader_repository.remote", plancheck.ResourceActionUpdate),
						plancheck.ExpectResourceAction("quader_repository.virtual", plancheck.ResourceActionUpdate),
					},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				// Import by <project>/<key> fills what the state holds; a null limit reads as null, the code's 0 comes with the next apply.
				Config:            second,
				ResourceName:      "quader_repository.remote",
				ImportState:       true,
				ImportStateId:     project + "/npm-remote",
				ImportStateVerify: true,
				ImportStateVerifyIgnore: []string{
					"remote.url", "remote.extra_hosts.0.pattern", "remote.limits.max_artifact_bytes", "remote.limits.max_upstream_requests_per_minute",
				},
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
		resp.Error = fmt.Errorf("the plan holds the write-only value")
	}
}

func (c noValue) CheckState(_ context.Context, req statecheck.CheckStateRequest, resp *statecheck.CheckStateResponse) {
	b, err := json.Marshal(req.State)
	if err != nil {
		resp.Error = err
		return
	}
	if strings.Contains(string(b), c.value) {
		resp.Error = fmt.Errorf("the state holds the write-only value")
	}
}

// TestR_TFP_008_TheSecretsAreInNoStateAndNoPlan: a remote with the write-only password and one with a plain and a sensitive header
// (Q-TFP-44), in one stack. The upstream receives each value, the plan after an apply is empty although the read never shows a value,
// a password removed in the screen is planned again, a raised version sends the new values, and an import of the headers' remote reads
// the same state; no plan and no state holds a value.
func TestR_TFP_008_TheSecretsAreInNoStateAndNoPlan(t *testing.T) {
	up := newUpstream(t)
	e := newRemoteEnv(t, up)
	const project, key, headersKey = "tfp-secret", "npm-remote", "npm-headers"
	const first, rotated = "tfp-first-password-4711", "tfp-rotated-password-0815"
	const firstHeader, rotatedHeader = "tfp-first-header-4711", "tfp-rotated-header-0815"
	repo := func(version int) string {
		return config(e.endpoint(), e.token, fmt.Sprintf(`resource "quader_project" "p" {
  key          = %q
  display_name = "Secrets"
}

# The secrets come as a pipeline gives them: ephemeral variables, which Terraform keeps out of the plan as the provider keeps the
# write-only arguments out of the plan and the state.
variable "upstream_password" {
  type      = string
  sensitive = true
  ephemeral = true
}

variable "header_secrets" {
  type      = map(string)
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

resource "quader_repository" "headers" {
  project                   = quader_project.p.key
  key                       = %q
  format                    = "npm"
  class                     = "remote"
  remote_headers_wo         = var.header_secrets
  remote_headers_wo_version = %d
  remote = {
    url     = %q
    headers = [{ name = "X-Tenant", value = "acme" }]
  }
}
`, project, key, version, up.srv.URL+"/", headersKey, version, up.srv.URL+"/"))
	}
	secrets := func(password, header string) tfconfig.Variables {
		return tfconfig.Variables{
			"upstream_password": tfconfig.StringVariable(password),
			"header_secrets":    tfconfig.MapVariable(map[string]tfconfig.Variable{"X-Api-Key": tfconfig.StringVariable(header)}),
		}
	}
	// upstreamTest asks the server to test a saved upstream, which sends its stored credentials and headers to the stub.
	upstreamTest := func(repo string) error {
		if a := e.do("POST", "/api/v1/projects/"+project+"/repositories/"+repo+"/upstream-test", nil); a.Status != http.StatusOK {
			return fmt.Errorf("the upstream test of %s answered %d %s", repo, a.Status, a.Body)
		}
		return nil
	}
	probe := func(password string) resource.TestCheckFunc {
		return func(*terraform.State) error {
			if err := upstreamTest(key); err != nil {
				return err
			}
			if got, want := up.lastAuth(), "Basic "+base64.StdEncoding.EncodeToString([]byte("ci:"+password)); got != want {
				return fmt.Errorf("the upstream received %q, want the configured password", got)
			}
			return nil
		}
	}
	probeHeaders := func(secret string) resource.TestCheckFunc {
		return func(*terraform.State) error {
			if err := upstreamTest(headersKey); err != nil {
				return err
			}
			if got, tenant := up.lastHeader("X-Api-Key"), up.lastHeader("X-Tenant"); got != secret || tenant != "acme" {
				return fmt.Errorf("the upstream received X-Api-Key %q and X-Tenant %q, want the configured values", got, tenant)
			}
			return nil
		}
	}
	checks := func(values ...string) resource.ConfigPlanChecks {
		c := resource.ConfigPlanChecks{PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}
		for _, v := range values {
			c.PreApply = append(c.PreApply, noValue{v})
			c.PostApplyPostRefresh = append(c.PostApplyPostRefresh, noValue{v})
		}
		return c
	}
	stateChecks := func(values ...string) []statecheck.StateCheck {
		var out []statecheck.StateCheck
		for _, v := range values {
			out = append(out, noValue{v})
		}
		return out
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: providers(),
		CheckDestroy:             e.reposGone(project, key, headersKey),
		Steps: []resource.TestStep{
			{
				Config:          repo(1),
				ConfigVariables: secrets(first, firstHeader),
				Check: resource.ComposeAggregateTestCheckFunc(
					probe(first), probeHeaders(firstHeader),
					resource.TestCheckResourceAttr("quader_repository.remote", "remote.password_set", "true"),
					e.wantRepository(project, headersKey, map[string]string{
						"/remote/headers/0/name": "X-Tenant", "/remote/headers/1/name": "X-Api-Key", "/remote/headers/1/value": "map[set:true version:1]",
					}),
					resource.TestCheckResourceAttr("quader_repository.headers", "remote.headers.0.value", "acme"),
					resource.TestCheckTypeSetElemAttr("quader_repository.headers", "remote.headers_set.*", "X-Api-Key"),
				),
				ConfigPlanChecks:  checks(first, firstHeader),
				ConfigStateChecks: stateChecks(first, firstHeader),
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
				ConfigVariables: secrets(first, firstHeader),
				Check:           probe(first),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("quader_repository.remote", plancheck.ResourceActionUpdate),
						plancheck.ExpectResourceAction("quader_repository.headers", plancheck.ResourceActionNoop),
						noValue{first},
					},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				ConfigStateChecks: stateChecks(first, firstHeader),
			},
			{
				// The password and the header's value replaced in the screen: the values it stored have no version, so the plan sends the
				// configuration's again.
				PreConfig: func() {
					for k, remote := range map[string]map[string]any{
						key: {"password": map[string]any{"value": "another-" + first}},
						headersKey: {"headers": []any{
							map[string]any{"name": "X-Tenant", "value": "acme"},
							map[string]any{"name": "X-Api-Key", "sensitive": true, "value": map[string]any{"value": "another-" + firstHeader}},
						}},
					} {
						if a := e.do("PATCH", "/api/v1/projects/"+project+"/repositories/"+k, map[string]any{"remote": remote},
							"Content-Type", "application/merge-patch+json", "If-Match", "*"); a.Status != http.StatusOK {
							t.Fatalf("replacing the secret of %s answered %d %s", k, a.Status, a.Body)
						}
					}
				},
				Config:          repo(1),
				ConfigVariables: secrets(first, firstHeader),
				Check:           resource.ComposeAggregateTestCheckFunc(probe(first), probeHeaders(firstHeader)),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("quader_repository.remote", plancheck.ResourceActionUpdate),
						plancheck.ExpectResourceAction("quader_repository.headers", plancheck.ResourceActionUpdate),
						noValue{first},
					},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				ConfigStateChecks: stateChecks(first, firstHeader),
			},
			{
				// A rotation is a raised version.
				Config:            repo(2),
				ConfigVariables:   secrets(rotated, rotatedHeader),
				Check:             resource.ComposeAggregateTestCheckFunc(probe(rotated), probeHeaders(rotatedHeader)),
				ConfigPlanChecks:  checks(rotated, rotatedHeader),
				ConfigStateChecks: stateChecks(rotated, rotatedHeader),
			},
			{
				// Import by <project>/<key> reads the plain list, the stored name and the version its value was stored with.
				Config:            repo(2),
				ConfigVariables:   secrets(rotated, rotatedHeader),
				ResourceName:      "quader_repository.headers",
				ImportState:       true,
				ImportStateId:     project + "/" + headersKey,
				ImportStateVerify: true,
			},
		},
	})
}
