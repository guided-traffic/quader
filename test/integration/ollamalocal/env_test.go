//go:build integration

// Package ollamalocal tests what only the integration stack shows of the local class of the Ollama format (formats/ollama.md): Ollama's
// request sequences on a host bound to the repository, sent by the client of them (test/ollamaclient): the token handshake it signs
// with its server's key (R-OLL-006), the blob's Location whose grant authorizes the parts it reads without a credential (R-OLL-007), its
// pushes through the bound host (R-OLL-008, R-OLL-009) and the session's bound (R-OLL-010); what the package view reads of a model and
// its size through PostgreSQL (R-OLL-018, view_test.go); the malware gate on a model's blobs (R-OLL-017, R-MAL-045); the deletion, the
// journal replay of a restore and the reinstate (R-OLL-020, replay_test.go). The grammar, the reader, the hooks and the push sequences by
// path are the unit tests' and the kit's. Payloads of bytes to kilobytes, and one blob just above one part of the smallest part size the
// configuration admits.
//
// The tests of the bound host share one installation (shared_test.go), started by the first of them and stopped after the last; each
// keeps its own user, key and model names. The malware gate runs on a stack of its own, with the scanner beside it.
package ollamalocal

import (
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/guided-traffic/quader/internal/auth/scope"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/ollamaclient"
)

func TestMain(m *testing.M) {
	code := testenv.Main(m)
	if !installation.close() && code == 0 {
		code = 1
	}
	os.Exit(code)
}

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

	// A session takes more than one request may (storage.upload.max_size), in parts of the least part size, up to its own bound
	// (R-STOR-117), each at the least the configuration admits; every other upload of the area is far below all three. npm's tarball
	// bound may not exceed the request's.
	partSize, sessionBound = 5 << 20, 6 << 20
)

// env is one test's view of the shared installation: the two repositories in the public project team, alice, bob and carol who may read and
// deploy both and have each registered their Ollama server's key with their token, and the administrator ops. Beside the default
// endpoint the replica serves the endpoint "ollama". alice is TestR_OLL_006's, bob TestR_OLL_020's, carol TestR_STOR_119's.
type env struct {
	t   *testing.T
	st  *testenv.Stack
	rep *testenv.Replica

	alice string
	// key is alice's Ollama server's key, registered through the API as keyID.
	key   ssh.Signer
	keyID string
	// bob and bobKey are the token and the registered key of the replay's test.
	bob    string
	bobKey ssh.Signer
	// carol and carolKey are the token and the registered key of the copy's test.
	carol    string
	carolKey ssh.Signer
	// admin is the token of ops, an instance administrator, who deletes through /files/.
	admin string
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

// installation is the area's one installation, started by the first test that asks for it.
var installation shared

// newEnv is the shared installation for the test t: the first call starts it, every call points the installation's reports at t.
func newEnv(t *testing.T) *env {
	t.Helper()
	cp := *installation.get(t, start)
	cp.t = t
	return &cp
}

// start seeds and starts the installation on tb, which outlives every test of the package; t is the test that asked first.
func start(tb testing.TB, t *testing.T) *env {
	st := testenv.NewStack(tb, testenv.StackOptions{Name: "ollamalocal", Env: []string{
		"QUADER_STORAGE_UPLOAD_MAX_SIZE=1MiB", "QUADER_NPM_PUBLISH_MAX_TARBALL_SIZE=1MiB",
		"QUADER_STORAGE_UPLOADS_PART_SIZE=" + strconv.Itoa(partSize), "QUADER_STORAGE_UPLOADS_MAX_SIZE=" + strconv.Itoa(sessionBound),
	}})
	e := &env{st: st}
	alice, bob, carol := st.User("alice"), st.User("bob"), st.User("carol")
	st.RepositoryIn(project, private, "local", "ollama", "")
	st.RepositoryIn(project, public, "local", "ollama", "")
	st.RepositoryIn(project, oci, "local", "oci", "")
	st.Exec("UPDATE project SET visibility = 'public' WHERE key = $1", project)
	st.Exec("UPDATE repositories SET visibility_artifacts = 'public' WHERE key = $1", public)
	st.Policy("ollama-writers", []string{"read", "deploy"}, []string{project + "/" + private, project + "/" + public}, alice, bob, carol)
	e.alice, e.bob, e.carol = st.Token(alice, scope.Default()), st.Token(bob, scope.Default()), st.Token(carol, scope.Default())
	ops := st.User("ops")
	st.Bind("admin", ops)
	e.admin = st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	e.rep = st.Start(tb, testenv.ReplicaOptions{Name: "web-1", Role: "web", Endpoints: `{"` + endpoint + `":{"listen":"127.0.0.1:0",` +
		`"base_url":"http://` + boundHost + `","hosts":["` + boundHost + `","` + publicHost + `"],"surface":["packages"],"exposure":"all",` +
		`"auth":{"token_types":["pat","sat","olk"],"bound_tokens_only":false,"anonymous":true},` +
		`"host_roots":{"` + boundHost + `":"` + project + `/` + private + `","` + publicHost + `":"` + project + `/` + public + `"}}}`})
	e.key = ollamaclient.ServerKey(t, "alice's gpu server")
	e.keyID = register(tb, st, e.rep, e.alice, e.key)
	e.bobKey = ollamaclient.ServerKey(t, "bob's gpu server")
	register(tb, st, e.rep, e.bob, e.bobKey)
	e.carolKey = ollamaclient.ServerKey(t, "carol's gpu server")
	register(tb, st, e.rep, e.carol, e.carolKey)
	return e
}

// register adds the server's public key, the line of `~/.ollama/id_ed25519.pub`, as an Ollama key of the token's owner (R-AUTH-049) and
// returns its ID.
func register(tb testing.TB, st *testenv.Stack, rep *testenv.Replica, token string, key ssh.Signer) string {
	tb.Helper()
	line := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key.PublicKey()))) + " ollama@server"
	a := st.Do(rep, http.MethodPost, "/api/v1/ollama-keys", token, map[string]any{"publicKey": line, "description": "the gpu server"})
	if a.Status != http.StatusCreated {
		tb.Fatalf("register the Ollama key: %d %s", a.Status, a.Body)
	}
	id, _ := a.JSON(tb)["id"].(string)
	return id
}

// ollama is a client of Ollama's request sequences with the key, connected to the endpoint "ollama" whatever host a URL names.
func (e *env) ollama(key ssh.Signer) *ollamaclient.Client {
	return ollamaclient.New(e.t, e.rep.Addr(endpoint), key)
}

// on is the base URL of a host of the endpoint "ollama", as Quader's links name it.
func on(host string) string { return "http://" + host }
