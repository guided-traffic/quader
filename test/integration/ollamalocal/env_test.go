//go:build integration

// Package ollamalocal tests what only the integration stack shows of the local class of the Ollama format (formats/ollama.md): Ollama's
// request sequences on a host bound to the repository, sent by the client of them (test/ollamaclient): the token handshake it signs
// with its server's key (R-OLL-006), the blob's Location whose grant authorizes the parts it reads without a credential (R-OLL-007), its
// pushes through the bound host (R-OLL-008, R-OLL-009) and the session's bound (R-OLL-010); the malware gate on a model's blobs
// (R-OLL-017, R-MAL-045); the deletion, the journal replay of a restore and the reinstate (R-OLL-020, replay_test.go). The grammar, the
// reader, the hooks and the push sequences by path are the unit tests' and the kit's. Payloads of bytes to kilobytes, and one blob just
// above one part of the smallest part size the configuration admits.
package ollamalocal

import (
	"net/http"
	"os"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/guided-traffic/quader/internal/auth/scope"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/ollamaclient"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project = "team"
	// private is the repository of boundHost, whose artifacts only its members read; public the one of publicHost, read by anyone.
	private = "ollama-local"
	public  = "ollama-public"

	// boundHost and publicHost are the hosts of the endpoint "ollama", each bound to one of the repositories (host_roots, R-EP-006):
	// the host an Ollama model's name starts with (Q-OLL-2).
	boundHost  = "ollama.quader.test"
	publicHost = "models.quader.test"
	endpoint   = "ollama"
	// oci is a repository of another format, which the reinstate refuses (R-OLL-020).
	oci = "docker-local"
)

// env is one installation with the two repositories in the public project team, alice who may read and deploy both and has
// registered her Ollama server's key with her token, and the administrator ops. Beside the default endpoint the replica serves the
// endpoint "ollama".
type env struct {
	t   *testing.T
	st  *testenv.Stack
	rep *testenv.Replica

	alice string
	// admin is the token of ops, an instance administrator, who deletes through /files/.
	admin string
	// key is alice's Ollama server's key, registered through the API as keyID.
	key   ssh.Signer
	keyID string
}

// newEnv starts the installation with more of the stack's environment.
func newEnv(t *testing.T, environ ...string) *env {
	t.Helper()
	st := testenv.NewStack(t, testenv.StackOptions{Name: "ollamalocal", Env: append([]string{"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off"}, environ...)})
	e := &env{t: t, st: st}
	alice := st.User("alice")
	st.RepositoryIn(project, private, "local", "ollama", "")
	st.RepositoryIn(project, public, "local", "ollama", "")
	st.RepositoryIn(project, oci, "local", "oci", "")
	st.Exec("UPDATE project SET visibility = 'public' WHERE key = $1", project)
	st.Exec("UPDATE repositories SET visibility_artifacts = 'public' WHERE key = $1", public)
	st.Policy("ollama-writers", []string{"read", "deploy"}, []string{project + "/" + private, project + "/" + public}, alice)
	e.alice = st.Token(alice, scope.Default())
	ops := st.User("ops")
	st.Bind("admin", ops)
	e.admin = st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	e.rep = st.Start(t, testenv.ReplicaOptions{Name: "web-1", Role: "web", Endpoints: `{"` + endpoint + `":{"listen":"127.0.0.1:0",` +
		`"base_url":"http://` + boundHost + `","hosts":["` + boundHost + `","` + publicHost + `"],"surface":["packages"],"exposure":"all",` +
		`"auth":{"token_types":["pat","sat","olk"],"bound_tokens_only":false,"anonymous":true},` +
		`"host_roots":{"` + boundHost + `":"` + project + `/` + private + `","` + publicHost + `":"` + project + `/` + public + `"}}}`})
	e.key = ollamaclient.ServerKey(t, "alice's gpu server")
	e.keyID = e.register(e.alice, e.key)
	return e
}

// register adds the server's public key, the line of `~/.ollama/id_ed25519.pub`, as an Ollama key of the token's owner (R-AUTH-049) and
// returns its ID.
func (e *env) register(token string, key ssh.Signer) string {
	e.t.Helper()
	line := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key.PublicKey()))) + " ollama@server"
	a := e.st.Do(e.rep, http.MethodPost, "/api/v1/ollama-keys", token, map[string]any{"publicKey": line, "description": "the gpu server"})
	if a.Status != http.StatusCreated {
		e.t.Fatalf("register the Ollama key: %d %s", a.Status, a.Body)
	}
	id, _ := a.JSON(e.t)["id"].(string)
	return id
}

// ollama is a client of Ollama's request sequences with the key, connected to the endpoint "ollama" whatever host a URL names.
func (e *env) ollama(key ssh.Signer) *ollamaclient.Client {
	return ollamaclient.New(e.t, e.rep.Addr(endpoint), key)
}

// on is the base URL of a host of the endpoint "ollama", as Quader's links name it.
func on(host string) string { return "http://" + host }
