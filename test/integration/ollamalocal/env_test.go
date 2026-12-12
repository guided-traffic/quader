//go:build integration

// Package ollamalocal tests what only the integration stack shows of the local class of the Ollama format (formats/ollama.md): Ollama's
// request sequences on a host bound to the repository, sent by the test's client of them (client_test.go): the token handshake it signs
// with its server's key (R-OLL-006), the blob's Location whose grant authorizes the parts it reads without a credential (R-OLL-007), its
// pushes through the bound host (R-OLL-008, R-OLL-009) and the session's bound (R-OLL-010); and the malware gate on a model's blobs
// (R-OLL-017, R-MAL-045). The grammar, the reader, the hooks and the push sequences by path are the unit tests' and the kit's. Payloads of
// bytes to kilobytes, and one blob just above one part of the smallest part size the configuration admits.
package ollamalocal

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/guided-traffic/quader/internal/auth/scope"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/test/integration/testenv"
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
)

// env is one installation with the two repositories in the public project team, alice who may read and deploy both and has
// registered her Ollama server's key with her token. Beside the default endpoint the replica serves the endpoint "ollama".
type env struct {
	t   *testing.T
	st  *testenv.Stack
	rep *testenv.Replica

	alice string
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
	st.Exec("UPDATE project SET visibility = 'public' WHERE key = $1", project)
	st.Exec("UPDATE repositories SET visibility_artifacts = 'public' WHERE key = $1", public)
	st.Policy("ollama-writers", []string{"read", "deploy"}, []string{project + "/" + private, project + "/" + public}, alice)
	e.alice = st.Token(alice, scope.Default())
	e.rep = st.Start(t, testenv.ReplicaOptions{Name: "web-1", Role: "web", Endpoints: `{"` + endpoint + `":{"listen":"127.0.0.1:0",` +
		`"base_url":"http://` + boundHost + `","hosts":["` + boundHost + `","` + publicHost + `"],"surface":["packages"],"exposure":"all",` +
		`"auth":{"token_types":["pat","sat","olk"],"bound_tokens_only":false,"anonymous":true},` +
		`"host_roots":{"` + boundHost + `":"` + project + `/` + private + `","` + publicHost + `":"` + project + `/` + public + `"}}}`})
	e.key = serverKey(t, "alice's gpu server")
	e.keyID = e.register(e.alice, e.key)
	return e
}

// serverKey is an Ollama server's key made from a phrase: `~/.ollama/id_ed25519` of a server.
func serverKey(t *testing.T, phrase string) ssh.Signer {
	t.Helper()
	seed := sha256.Sum256([]byte(phrase))
	s, err := ssh.NewSignerFromKey(ed25519.NewKeyFromSeed(seed[:]))
	if err != nil {
		t.Fatal(err)
	}
	return s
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
func (e *env) ollama(key ssh.Signer) *ollama {
	return newOllama(e.t, e.rep.Addr(endpoint), key)
}

// on is the base URL of a host of the endpoint "ollama", as Quader's links name it.
func on(host string) string { return "http://" + host }

// sha is the registry's digest of bytes, "sha256:<hex>".
func sha(b []byte) string {
	s := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(s[:])
}
