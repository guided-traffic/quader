//go:build integration

// Package ollamavirtual tests what only the integration stack shows of the virtual class of the Ollama format (formats/ollama.md
// R-OLL-015): Ollama's request sequences, sent by the client of test/ollamaclient, on a host bound to a virtual repository over a local
// member and a remote member that reads the test upstream of test/ollamastub. A model of the local member and one of the remote's
// upstream are pulled through it, the blob's Location names the virtual repository's host and its grant reads the parts; a push lands in
// the deploy target, a push of a name the remote serves is the shadowing check's (R-REPO-048), and a host bound to a virtual repository
// without a deploy target refuses a push. The walk's order, its tiers and the probe are the unit tests' (internal/formats/ollama).
// Payloads of bytes to kilobytes. The stub runs in the test process on TLS; the replica reaches it through app.Options.DialOverride.
package ollamavirtual

import (
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/guided-traffic/quader/internal/auth/scope"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/ollamaclient"
	"github.com/guided-traffic/quader/test/ollamastub"
	"github.com/guided-traffic/quader/test/stubkit"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project = "team"
	// local and hub are the members; models is the virtual repository over both with local as its deploy target, readOnly the same
	// members without one.
	local    = "ollama-local"
	hub      = "ollama-hub"
	models   = "ollama"
	readOnly = "ollama-ro"

	// modelsHost and readOnlyHost are the hosts of the endpoint "ollama" bound to the two virtual repositories (host_roots).
	modelsHost   = "ollama.quader.test"
	readOnlyHost = "ro.quader.test"
	endpoint     = "ollama"
)

// env is one installation: alice may read every repository and deploy through models but holds no manage, maria holds manage on the
// local member as well; each has registered her Ollama server's key.
type env struct {
	t     *testing.T
	st    *testenv.Stack
	rep   *testenv.Replica
	stub  *ollamastub.Server
	alice ssh.Signer
	maria ssh.Signer
	// aliceToken is alice's personal access token, for a request by path.
	aliceToken string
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
	ss, err := stubkit.NewSelfSigned("ollamavirtual", ollamastub.LoopbackHosts...)
	if err != nil {
		t.Fatal(err)
	}
	e := &env{t: t}
	if e.stub, err = ollamastub.New(ollamastub.Config{}); err != nil {
		t.Fatal(err)
	}
	run, err := e.stub.Start("127.0.0.1:0", ss.ServerConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })

	ca := testenv.WriteFile(t, t.TempDir(), "stub-ca.pem", string(ss.CAPEM))
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "ollamavirtual", Env: []string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(filepath.ToSlash(ca)) + "]",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_API_RATE_LIMITS_ENABLED=false",
	}})
	e.st.RepositoryIn(project, local, "local", "ollama", "")
	// Written as quader migrate writes a preset: the remote gets its key at its first use (Q-OLL-29).
	e.st.RepositoryIn(project, hub, "remote", "ollama", `{"remote":{"url":"`+run.URL+`/"}}`)
	for _, v := range []string{models, readOnly} {
		e.st.RepositoryIn(project, v, "virtual", "ollama", "")
		for i, m := range []string{local, hub} {
			e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
				SELECT v.id, $3, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, v, m, i)
		}
	}
	e.st.Exec(`INSERT INTO virtual_deploy_targets (virtual_id, target_id)
		SELECT v.id, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, models, local)

	alice, maria := e.st.User("alice"), e.st.User("maria")
	all := []string{project + "/" + local, project + "/" + hub, project + "/" + models, project + "/" + readOnly}
	e.st.Policy("ollama-readers", []string{"read"}, all, alice, maria)
	e.st.Policy("ollama-writers", []string{"read", "deploy"}, []string{project + "/" + local, project + "/" + models, project + "/" + readOnly}, alice)
	e.st.Policy("ollama-managers", []string{"read", "deploy", "manage"}, []string{project + "/" + local, project + "/" + models}, maria)
	e.rep = e.st.Start(t, testenv.ReplicaOptions{Name: "web-1", Role: "web", DialOverride: run.DialOverride(), Endpoints: `{"` + endpoint +
		`":{"listen":"127.0.0.1:0","base_url":"http://` + modelsHost + `","hosts":["` + modelsHost + `","` + readOnlyHost + `"],` +
		`"surface":["packages"],"exposure":"all","cache_fill":true,"auth":{"token_types":["pat","sat","olk"],"bound_tokens_only":false,"anonymous":true},` +
		`"host_roots":{"` + modelsHost + `":"` + project + `/` + models + `","` + readOnlyHost + `":"` + project + `/` + readOnly + `"}}}`})
	e.aliceToken = e.st.Token(alice, scope.Default())
	e.alice = e.register(e.aliceToken, "alice's gpu server")
	e.maria = e.register(e.st.Token(maria, scope.Default()), "maria's gpu server")
	return e
}

// register adds the key of an Ollama server made from the phrase as an Ollama key of the token's owner (R-AUTH-049).
func (e *env) register(token, phrase string) ssh.Signer {
	e.t.Helper()
	key := ollamaclient.ServerKey(e.t, phrase)
	line := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key.PublicKey()))) + " ollama@server"
	if a := e.st.Do(e.rep, http.MethodPost, "/api/v1/ollama-keys", token, map[string]any{"publicKey": line, "description": phrase}); a.Status != http.StatusCreated {
		e.t.Fatalf("register the Ollama key: %d %s", a.Status, a.Body)
	}
	return key
}

// ollama is a client of Ollama's request sequences with the key, connected to the endpoint "ollama" whatever host a URL names.
func (e *env) ollama(key ssh.Signer) *ollamaclient.Client {
	return ollamaclient.New(e.t, e.rep.Addr(endpoint), key)
}

// on is the base URL of a host of the endpoint "ollama", as Quader's links name it.
func on(host string) string { return "http://" + host }

// stored counts the live items of a repository of the project whose path is the blob's of the name.
func (e *env) stored(repo, name, digest string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id JOIN project p ON p.id = r.project_id
		WHERE p.key = $1 AND r.key = $2 AND i.trashed_at IS NULL AND i.path = $3`, project, repo, name+"/_blobs/"+digest)
}
