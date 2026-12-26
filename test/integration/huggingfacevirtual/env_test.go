//go:build integration

// Package huggingfacevirtual tests the class virtual of the Hugging Face format against the integration stack and the test upstream of
// test/hfstub (formats/huggingface.md R-HF-035): a virtual repository over a local member, its deployment target, and a remote member
// of the stub's Hub. A model created and committed through the virtual repository lands in the local member, its url and commitUrl
// naming the virtual repository, and is read back through it; a model of the remote's upstream is read through the same repository; the
// first create of a model the remote serves is refused to a writer and taken from a manager with its audit event (R-HF-022,
// R-REPO-048); a dataset does the same by its package name datasets/{id} (R-HF-046); a former name of the upstream redirects to the
// virtual repository's own address (R-HF-002). The resolution's tiers, a pin, the LFS and Xet URLs and the probe are the unit tests' (internal/formats/huggingface).
// Payloads of a few dozen bytes. The stub runs in the test process on TLS; the replica reaches it through app.Options.DialOverride.
//
// What these tests do not prove, and who does: that hf itself downloads through a virtual repository, which the set huggingface shows
// (test/e2e/huggingface_upload_test.go).
package huggingfacevirtual

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/test/hfstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project = testenv.DefaultProject
	// local and hub are the members, models the virtual repository over both with local as its deployment target.
	local  = "hf-local"
	hub    = "hf-hub"
	models = "hf"
)

// env is one installation: alice may read every repository and deploy through models, maria holds manage on the local member and
// the virtual repository as well; the names claimed/* are the local member's. The virtual repository and its local member are public, the remote member is private, so a caller
// without a credential reads the local member and not the virtual repository (R-AUTHZ-009 rule 6).
type env struct {
	t     *testing.T
	st    *testenv.Stack
	r     *testenv.Replica
	stub  *hfstub.Server
	alice string
	maria string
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
	ss, err := stubkit.NewSelfSigned("huggingfacevirtual", hfstub.LoopbackHosts...)
	if err != nil {
		t.Fatal(err)
	}
	e := &env{t: t}
	if e.stub, err = hfstub.New(hfstub.Config{}); err != nil {
		t.Fatal(err)
	}
	run, err := e.stub.Start("127.0.0.1:0", ss.ServerConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })

	ca := testenv.WriteFile(t, t.TempDir(), "stub-ca.pem", string(ss.CAPEM))
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "huggingfacevirtual", Env: []string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(filepath.ToSlash(ca)) + "]",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_API_RATE_LIMITS_ENABLED=false",
	}})
	e.st.RepositoryIn(project, local, "local", "huggingface", "")
	e.st.RepositoryIn(project, hub, "remote", "huggingface", `{"remote":{"url":"`+run.URL+`/","cache":{"metadataTtlSeconds":600}}}`)
	e.st.RepositoryIn(project, models, "virtual", "huggingface", "")
	for i, m := range []string{local, hub} {
		e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
			SELECT v.id, $3, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, models, m, i)
	}
	e.st.Exec(`INSERT INTO virtual_deploy_targets (virtual_id, target_id)
		SELECT v.id, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, models, local)
	e.st.Exec(`INSERT INTO namespace_claims (repo_id, pattern, source, scope) SELECT id, 'claimed/*', 'manual', 'members' FROM repositories WHERE key = $1`, local)
	e.st.Exec("UPDATE project SET visibility = 'public' WHERE key = $1", project)
	e.st.Exec("UPDATE repositories SET visibility_artifacts = 'public' WHERE key IN ($1, $2)", models, local)

	alice, maria := e.st.User("alice"), e.st.User("maria")
	e.st.Policy("hf-readers", []string{"read"}, []string{local, hub, models}, alice, maria)
	e.st.Policy("hf-writers", []string{"read", "deploy"}, []string{local, models}, alice)
	e.st.Policy("hf-managers", []string{"read", "deploy", "manage"}, []string{local, models}, maria)
	e.r = e.st.Start(t, testenv.ReplicaOptions{Name: "web-1", Role: "all", DialOverride: run.DialOverride()})
	e.alice, e.maria = e.st.Token(alice, scope.Default()), e.st.Token(maria, scope.Default())
	return e
}

// base is the URL of a repository of the project, a client's HF_ENDPOINT.
func base(repo string) string { return "/api/huggingface/" + project + "/" + repo + "/" }

// do is a client's request with the token for a path below the virtual repository's URL.
func (e *env) do(method, token, p string, body any) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, method, base(models)+p, token, body)
}
