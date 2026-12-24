//go:build integration

// Package terraformlocal tests what only the integration stack shows of the local class of the Terraform format: the publish of a module
// through the generic upload path, the module registry documents read by path, the delete that leaves a tombstone and the job
// terraform-reindex, service discovery on a host bound to the repository and the download grant of X-Terraform-Get, and the provider
// publish with the repository's signing key and the grants of a provider's download answer (formats/terraform.md R-TF-002 to R-TF-008,
// R-TF-011). The grammars, the archive and zip rules and the byte-exact documents are the unit tests' and the kit's.
package terraformlocal

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project = testenv.DefaultProject
	repo    = "tf-local"
	base    = "/api/terraform/" + project + "/" + repo + "/"
	module  = "acme/network/aws"

	// publicBase is the address of a second repository whose artifacts are public.
	publicBase = "/api/terraform/" + project + "/tf-public/"

	// boundHost is the host of the endpoint "tf", whose host_roots binds it to the repository (R-TF-002, endpoints.md R-EP-006).
	boundHost = "tf.quader.test"
	// loginHost is a second host of the default endpoint, bound to the repository: the default endpoint offers terraform login.
	loginHost = "tf-login.quader.test"
)

// env is one installation with a private local Terraform repository, a public one in the same public project, and two people: alice
// may read, deploy and delete, carol may only read the private one. ops is the administrator. Beside the default endpoint the replica serves the endpoint "tf" on boundHost, bound to the repository.
type env struct {
	t  *testing.T
	st *testenv.Stack
	r  *testenv.Replica

	tokA, tokC, tokAdmin string
}

// at is the env as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *env) at(t *testing.T) *env {
	if e == nil {
		return nil
	}
	c := *e
	c.t = t
	c.st = e.st.For(t)
	return &c
}

func newEnv(t *testing.T) *env {
	t.Helper()
	return newEnvWith(t, envOptions{})
}

// envOptions adds to the installation of newEnv: env is more of the replica's environment, seed runs on the stack before the replica
// starts.
type envOptions struct {
	env  []string
	seed func(st *testenv.Stack)
}

func newEnvWith(t *testing.T, o envOptions) *env {
	t.Helper()
	st := testenv.NewStack(t, testenv.StackOptions{Name: "terraformlocal", Env: o.env})
	e := &env{t: t, st: st}
	alice, carol := st.User("alice"), st.User("carol")
	st.Repository(repo, "local", "terraform", "")
	st.Repository("tf-public", "local", "terraform", "")
	st.Exec("UPDATE project SET visibility = 'public'")
	st.Exec("UPDATE repositories SET visibility_artifacts = 'public' WHERE key = 'tf-public'")
	st.Policy("terraform-writers", []string{"read", "deploy", "delete"}, []string{repo, "tf-public"}, alice)
	st.Policy("terraform-readers", []string{"read"}, []string{repo}, carol)
	e.tokA, e.tokC = st.Token(alice, scope.Default()), st.Token(carol, scope.Default())
	admin := st.User("ops")
	st.Bind("admin", admin)
	e.tokAdmin = st.Token(admin, scope.Scope{Inherit: true, Admin: true})
	if o.seed != nil {
		o.seed(st)
	}
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "web-1", Role: "all", Endpoints: `{"default":{"hosts":["` + loginHost +
		`"],"host_roots":{"` + loginHost + `":"` + project + `/` + repo + `"}},"tf":{"listen":"127.0.0.1:0","base_url":"http://` +
		boundHost + `","surface":["packages"],"exposure":"all","auth":{"token_types":["pat","sat","cit"],"bound_tokens_only":false},` +
		`"host_roots":{"` + boundHost + `":"` + project + `/` + repo + `"}}}`})
	return e
}

func (e *env) repoID() int64 {
	e.t.Helper()
	return e.st.Number(`SELECT r.id FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key = $1 AND r.key = $2`, project, repo)
}

// fixture reads an archive of the format's unit tests: module.tar.gz and module.zip hold main.tf and README.md, made with bsdtar and
// Info-ZIP (internal/formats/terraform/testdata), a few hundred bytes each.
func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "internal", "formats", "terraform", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// publish uploads an archive as the module at a version.
func (e *env) publish(token, version string, archive []byte) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, http.MethodPut, base+"upload/modules/"+module+"/"+version, token, archive)
}

func (e *env) mustPublish(version string, archive []byte) {
	e.t.Helper()
	if a := e.publish(e.tokA, version, archive); a.Status != http.StatusCreated {
		e.t.Fatalf("publish %s: %d %s", version, a.Status, a.Body)
	}
}

func (e *env) get(token, path string) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, http.MethodGet, base+path, token, nil)
}

// bound sends a request to the endpoint bound to the repository, with its Host.
func (e *env) bound(method, path, token string) testenv.Answer {
	e.t.Helper()
	return e.st.DoAt(e.r.Addr("tf"), boundHost, method, path, token, nil)
}

// waitFor polls until the condition holds or the time is over.
func waitFor(t *testing.T, what string, within time.Duration, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(within)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("%s did not happen within %s", what, within)
		}
		time.Sleep(200 * time.Millisecond)
	}
}
