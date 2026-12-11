//go:build integration

package tfprovider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/hashicorp/go-hclog"
	"github.com/hashicorp/go-plugin"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6/tf6server"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/buildinfo"
	quaderprovider "github.com/guided-traffic/quader/internal/tfprovider"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// moduleAddress is the provider address the module's versions.tf names in the repository (Q-TFP-40).
const moduleAddress = "terraform.local/quader/quader"

// moduleSource is the absolute path of the module quader-project in this checkout.
func moduleSource(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("the source path of the test is unknown")
	}
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "terraform", "modules", "quader-project")
}

// terraformCLI runs the Terraform CLI of TF_ACC_TERRAFORM_PATH in a directory against the provider of this build in process.
// terraform-plugin-testing cannot drive a module call: it runs init before the step's configuration names the module, and its
// state checks refuse child modules and for_each instances. The module's test therefore runs the CLI itself, with the provider
// attached the way the framework attaches it (TF_REATTACH_PROVIDERS).
type terraformCLI struct {
	t        *testing.T
	dir      string
	reattach string
}

// newCLI serves the provider in process for the test's lifetime and returns the CLI for dir.
func newCLI(t *testing.T, dir string) *terraformCLI {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	reattach := make(chan *plugin.ReattachConfig, 1)
	closed := make(chan struct{})
	server := providerserver.NewProtocol6(quaderprovider.New(buildinfo.Get().Version)())
	go func() {
		err := tf6server.Serve(moduleAddress, server, tf6server.WithDebug(ctx, reattach, closed),
			tf6server.WithGoPluginLogger(hclog.NewNullLogger()), tf6server.WithLoggingSink(t), tf6server.WithoutLogStderrOverride())
		if err != nil {
			t.Errorf("the provider does not serve: %v", err)
		}
	}()
	t.Cleanup(func() {
		cancel()
		<-closed
	})
	rc := <-reattach
	if rc == nil {
		t.Fatal("the provider gave no reattach configuration")
	}
	cfg, err := json.Marshal(map[string]any{moduleAddress: map[string]any{
		"Protocol": rc.Protocol, "ProtocolVersion": rc.ProtocolVersion, "Pid": rc.Pid, "Test": true,
		"Addr": map[string]string{"Network": rc.Addr.Network(), "String": rc.Addr.String()},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return &terraformCLI{t: t, dir: dir, reattach: string(cfg)}
}

// run runs one command and returns its exit code and output; an exit code other than 0 and those of ok fails the test.
func (c *terraformCLI) run(ok []int, args ...string) (int, string) {
	c.t.Helper()
	cmd := exec.Command(os.Getenv("TF_ACC_TERRAFORM_PATH"), args...)
	cmd.Dir = c.dir
	cmd.Env = append(os.Environ(), "TF_REATTACH_PROVIDERS="+c.reattach, "TF_IN_AUTOMATION=1", "TF_INPUT=0")
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	code := 0
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		code = exit.ExitCode()
	} else if err != nil {
		c.t.Fatalf("terraform %s: %v", strings.Join(args, " "), err)
	}
	for _, o := range append([]int{0}, ok...) {
		if code == o {
			return code, out.String()
		}
	}
	c.t.Fatalf("terraform %s exited %d:\n%s", strings.Join(args, " "), code, out.String())
	return code, ""
}

// TestR_TFP_011_TheModuleCreatesAProjectWithItsRepositories: the module quader-project from its local path, the plain path of
// R-TFP-011 with formats = ["npm"] and a publisher, creates the project, its two members, the local, the remote from npm's default
// preset and the virtual over both, and one CI mapping whose condition is the server's pick, whose grant is deploy on the local
// repository and which is enabled without the module setting it (Q-TFP-43); its output is the virtual's client address as the
// formats' catalog gives it; the second plan is empty; destroy removes the repositories. The module names the development address
// of versions.tf, under which the provider of this build is served in process. On the role api, with a worker for the
// repositories' delete; no artifact is stored and the remote fetches nothing.
func TestR_TFP_011_TheModuleCreatesAProjectWithItsRepositories(t *testing.T) {
	s := testenv.NewStack(t, testenv.StackOptions{Name: "tfmod"})
	admin := s.User("tf-admin")
	s.Bind("admin", admin)
	s.User("web-lead")
	s.User("web-dev")
	e := &env{t: t, stack: s, token: s.Token(admin, scope.Scope{Inherit: true, Admin: true})}
	e.replica = s.Start(t, testenv.ReplicaOptions{Name: "tfmod-api", Role: "api"})
	s.Start(t, testenv.ReplicaOptions{Name: "tfmod-worker", Role: "worker"})
	if a := e.do("POST", "/api/v1/ci/issuers", map[string]any{
		"name": "gitlab-tfm", "kind": "gitlab", "issuer": "https://gitlab.example.com", "availableToProjects": true, "validate": false,
	}); a.Status != http.StatusCreated {
		t.Fatalf("the issuer answered %d %s", a.Status, a.Body)
	}
	const project = "web"
	dir := t.TempDir()
	cfg := config(e.endpoint(), e.token, fmt.Sprintf(`terraform {
  required_providers {
    quader = { source = %q }
  }
}

module "web" {
  source = %q

  key        = %q
  owners     = ["user:web-lead"]
  developers = ["user:web-dev"]
  formats    = ["npm"]
  publisher  = { issuer = "gitlab-tfm", repository_id = "4711", repository_path = "web/app", branch = "main" }
}

output "npm_address" {
  value = module.web.repositories["npm"].address
}
`, moduleAddress, moduleSource(t), project))
	if err := os.WriteFile(filepath.Join(dir, "main.tf"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	tf := newCLI(t, dir)
	tf.run(nil, "init", "-input=false", "-no-color")
	destroyed := false
	t.Cleanup(func() {
		if !destroyed {
			tf.run(nil, "destroy", "-auto-approve", "-input=false", "-no-color")
		}
	})
	tf.run(nil, "apply", "-auto-approve", "-input=false", "-no-color")

	var formats struct {
		BaseURL *string `json:"baseUrl"`
	}
	if a := e.do("GET", "/api/v1/formats", nil); a.Status != http.StatusOK || json.Unmarshal(a.Body, &formats) != nil {
		t.Fatalf("the formats answered %d %s", a.Status, a.Body)
	}
	base := ""
	if formats.BaseURL != nil {
		base = *formats.BaseURL
	}
	checks := []resource.TestCheckFunc{
		e.wantProject(project, map[string]string{"displayName": project}),
		e.wantRole(project, "user:web-lead", "owner"),
		e.wantRole(project, "user:web-dev", "developer"),
		e.wantRepository(project, "npm-local", map[string]string{"/class": "local"}),
		e.wantRepository(project, "npm-remote", map[string]string{"/class": "remote", "/remote/url": "https://registry.npmjs.org/"}),
		e.wantRepository(project, "npm", map[string]string{
			"/class": "virtual", "/virtual/members": "[npm-local npm-remote]", "/virtual/deployTarget": "npm-local",
		}),
		e.wantPublisher(project),
	}
	for _, check := range checks {
		if err := check(nil); err != nil {
			t.Error(err)
		}
	}
	if _, out := tf.run(nil, "output", "-raw", "npm_address"); out != base+"/api/npm/web/npm/" {
		t.Errorf("the output npm_address is %q, want %q", out, base+"/api/npm/web/npm/")
	}
	// -detailed-exitcode: 0 is an empty plan, 2 a plan with changes.
	if code, out := tf.run([]int{2}, "plan", "-detailed-exitcode", "-input=false", "-no-color"); code != 0 {
		t.Errorf("the second plan is not empty:\n%s", out)
	}
	tf.run(nil, "destroy", "-auto-approve", "-input=false", "-no-color")
	destroyed = true
	if err := e.reposGone(project, "npm", "npm-local", "npm-remote")(nil); err != nil {
		t.Error(err)
	}
}

// wantPublisher checks the project's one CI mapping: the condition is the pick's for the module's publisher, the grant is
// deploy and read on npm-local, and the mapping is enabled.
func (e *env) wantPublisher(project string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		pick := e.do("POST", "/api/v1/projects/"+project+"/ci/issuers/gitlab-tfm/conditions:from-pick",
			map[string]any{"repository": map[string]any{"id": "4711", "path": "web/app"}, "branch": "main", "write": true})
		if pick.Status != http.StatusOK {
			return fmt.Errorf("the pick answered %d %s", pick.Status, pick.Body)
		}
		a := e.do("GET", "/api/v1/projects/"+project+"/ci/mappings", nil)
		if a.Status != http.StatusOK {
			return fmt.Errorf("the mappings answered %d", a.Status)
		}
		var list struct {
			Items []struct {
				Match   json.RawMessage `json:"match"`
				Enabled bool            `json:"enabled"`
				Grants  struct {
					Inline []struct {
						Repositories []string `json:"repositories"`
						Actions      []string `json:"actions"`
					} `json:"inline"`
				} `json:"grants"`
			} `json:"items"`
		}
		var picked struct {
			Match json.RawMessage `json:"match"`
		}
		if err := json.Unmarshal(a.Body, &list); err != nil {
			return err
		}
		if err := json.Unmarshal(pick.Body, &picked); err != nil {
			return err
		}
		if len(list.Items) != 1 {
			return fmt.Errorf("the project has %d mappings, want the publisher's one: %s", len(list.Items), a.Body)
		}
		m := list.Items[0]
		if string(m.Match) != string(picked.Match) {
			return fmt.Errorf("the mapping's condition %s, want the pick's %s", m.Match, picked.Match)
		}
		if len(m.Grants.Inline) != 1 || fmt.Sprint(m.Grants.Inline[0].Repositories) != "[npm-local]" || fmt.Sprint(m.Grants.Inline[0].Actions) != "[deploy read]" {
			return fmt.Errorf("the mapping grants %+v, want deploy and read on npm-local", m.Grants.Inline)
		}
		if !m.Enabled {
			return fmt.Errorf("the mapping is disabled, want enabled: %s", a.Body)
		}
		return nil
	}
}
