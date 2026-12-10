//go:build integration

// Package terraformlocal tests what only the integration stack shows of the local class of the Terraform format: the publish of a module
// through the generic upload path, the module registry documents read by path, the delete that leaves a tombstone and the job
// terraform-reindex (formats/terraform.md R-TF-003 to R-TF-005, R-TF-011). The grammars, the archive rules and the byte-exact documents
// are the unit tests' and the kit's.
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
)

// env is one installation with a private local Terraform repository and two people: alice may read, deploy and delete, carol may only
// read. ops is the administrator.
type env struct {
	t  *testing.T
	st *testenv.Stack
	r  *testenv.Replica

	tokA, tokC, tokAdmin string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	st := testenv.NewStack(t, testenv.StackOptions{Name: "terraformlocal", Env: []string{"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off"}})
	e := &env{t: t, st: st}
	alice, carol := st.User("alice"), st.User("carol")
	st.Repository(repo, "local", "terraform", "")
	st.Policy("terraform-writers", []string{"read", "deploy", "delete"}, []string{repo}, alice)
	st.Policy("terraform-readers", []string{"read"}, []string{repo}, carol)
	e.tokA, e.tokC = st.Token(alice, scope.Default()), st.Token(carol, scope.Default())
	admin := st.User("ops")
	st.Bind("admin", admin)
	e.tokAdmin = st.Token(admin, scope.Scope{Inherit: true, Admin: true})
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "web-1", Role: "all"})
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
