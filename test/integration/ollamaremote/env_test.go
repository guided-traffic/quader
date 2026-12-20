//go:build integration

// Package ollamaremote tests the remote class of the Ollama format against the integration stack and the counting test upstream of
// test/ollamastub (formats/ollama.md R-OLL-011 to R-OLL-014): the remote's own key, answered by the API and sealed in the database, and
// the signed token request of a challenge on the upstream's host, never one on another host; a manifest labelled application/json
// stored and served with the type its document names, a list's child served as a blob and recorded, a tag moved at the upstream served
// moved after the metadata period; a blob fetched through the registry's 307 to a second host that receives no credential, one wrong
// byte never stored, a blob above the remote's limit refused; and a pull through the Hugging Face view. The grammars, the documents'
// shapes, the signature's bytes and the probes are the unit tests' and the kit's (internal/formats/ollama). The stub runs in the test
// process on TLS as ollama.localhost and its other hosts; the replicas reach them through app.Options.DialOverride, and the egress
// rules admit the loopback address the stub listens on, as an operator would.
//
// What these tests do not prove, and who does: that ollama pull reads a model through a remote, which is the e2e set ollama.
package ollamaremote

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/config"
	ollamadata "github.com/guided-traffic/quader/internal/formatdata/ollama"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/ollamastub"
	"github.com/guided-traffic/quader/test/stubkit"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const project = testenv.DefaultProject

// accept is what Ollama sends for a manifest.
const accept = ollamastub.MediaList + ", " + ollamastub.MediaManifest

// tenv is one installation with one replica, a stub and an administrator's token.
type tenv struct {
	t     *testing.T
	st    *testenv.Stack
	stub  *ollamastub.Server
	run   *ollamastub.Running
	r     *testenv.Replica
	admin string
}

// at is the tenv as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *tenv) at(t *testing.T) *tenv {
	if e == nil {
		return nil
	}
	c := *e
	c.t = t
	c.st = e.st.For(t)
	return &c
}

// newEnv starts a stub and a stack with one replica of the role all; the remotes named by written are written into the database before
// the replica starts, as quader migrate writes the presets of the project upstream: without the repository service's creation hook.
func newEnv(t *testing.T, written ...string) *tenv {
	t.Helper()
	return newEnvWith(t, nil, written...)
}

// newEnvWith is newEnv with further settings of the replica.
func newEnvWith(t *testing.T, replicaEnv []string, written ...string) *tenv {
	t.Helper()
	ss, err := stubkit.NewSelfSigned("ollamaremote", ollamastub.LoopbackHosts...)
	if err != nil {
		t.Fatal(err)
	}
	e := &tenv{t: t}
	if e.stub, err = ollamastub.New(ollamastub.Config{}); err != nil {
		t.Fatal(err)
	}
	if e.run, err = e.stub.Start("127.0.0.1:0", ss.ServerConfig()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.run.Close() })

	ca := testenv.WriteFile(t, t.TempDir(), "stub-ca.pem", string(ss.CAPEM))
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "ollamaremote", Env: []string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(filepath.ToSlash(ca)) + "]",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_PROXY_LOCK_POLL_INTERVAL_MS=50",
		"QUADER_API_RATE_LIMITS_ENABLED=false",
		"QUADER_STORAGE_STATS_FLUSH_INTERVAL=1s",
	}})
	ops := e.st.User("ops")
	e.st.Bind("admin", ops)
	e.admin = e.st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	for _, key := range written {
		e.st.Repository(key, "remote", "ollama", `{"remote":{"url":"`+e.registry()+`"}}`)
	}
	e.r = e.st.Start(t, testenv.ReplicaOptions{Name: "all-1", Role: "all", DialOverride: e.run.DialOverride(), Env: replicaEnv})
	return e
}

// remote creates a remote repository through the API, as a user creates one, so that it gets its key in the transaction that creates
// it; url is the upstream and remote holds further members of the remote section.
func (e *tenv) remote(key, url string, remote map[string]any) {
	e.t.Helper()
	sec := map[string]any{"url": url}
	for k, v := range remote {
		sec[k] = v
	}
	a := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/repositories", e.admin,
		map[string]any{"key": key, "class": "remote", "format": "ollama", "remote": sec})
	if a.Status != http.StatusCreated {
		e.t.Fatalf("create %s: %d %s", key, a.Status, a.Body)
	}
}

// registry is the upstream URL of a remote of the preset ollama's shape, hub the one of the preset huggingface-gguf's.
func (e *tenv) registry() string { return e.run.URL + "/" }
func (e *tenv) hub() string      { return e.run.HubURL + "/" }

// get is a client's GET of a path below a repository's v2/, as the administrator, with Ollama's Accept.
func (e *tenv) get(repo, p string) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, http.MethodGet, "/api/ollama/"+project+"/"+repo+"/v2/"+p, e.admin, nil, "Accept", accept)
}

func manifestPath(name, tag string) string { return name + "/manifests/" + tag }
func blobPath(name, digest string) string  { return name + "/blobs/" + digest }

// manifest is a manifest of the stub as it serves it without a switch.
func (e *tenv) manifest(name, tag string) ollamastub.Manifest {
	e.t.Helper()
	m, err := e.stub.Manifest(name, tag)
	if err != nil {
		e.t.Fatal(err)
	}
	return m
}

// blob is a blob's bytes as the stub serves them without a switch.
func (e *tenv) blob(digest string) []byte {
	e.t.Helper()
	b, err := e.stub.Blob(digest)
	if err != nil {
		e.t.Fatal(err)
	}
	return b
}

// layer is the first layer of a manifest whose type is t.
func layer(m ollamastub.Manifest, t string) ollamastub.Descriptor {
	for _, l := range m.Layers {
		if l.MediaType == t {
			return l
		}
	}
	return ollamastub.Descriptor{}
}

// onHost counts the stub's requests on a host, and withAuth those of them that carried an Authorization.
func (e *tenv) onHost(host string) int { return e.stub.Counts().OnHost(host) }

func (e *tenv) withAuth(host string) int {
	return e.stub.Counts().Sum(func(en stubkit.Entry) bool { return stubkit.HostName(en.Host) == host && en.Auth != "" })
}

// stored counts the live items of a repository whose path ends in a blob's hex digest.
func (e *tenv) stored(repo, digest string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id JOIN project p ON p.id = r.project_id
		WHERE p.key = $1 AND r.key = $2 AND i.trashed_at IS NULL AND i.path LIKE $3`, project, repo, "%"+digest[len("sha256:"):]+"%")
}

// repoID is a repository's id.
func (e *tenv) repoID(t *testing.T, proj, key string) int64 {
	t.Helper()
	id, err := e.st.TryNumber(`SELECT r.id FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key = $1 AND r.key = $2`, proj, key)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// store is the Ollama data port on the stack's database, as a replica opens it, for what no request reaches directly.
func (e *tenv) store(t *testing.T) *ollamadata.Store {
	t.Helper()
	loaded, err := config.Load(config.Options{Environ: e.st.Environ(), Command: config.CommandAdmin})
	if err != nil {
		t.Fatal(err)
	}
	db, err := postgres.Open(context.Background(), loaded.Config.Database, "ollamaremote", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	st, err := ollamadata.New(ollamadata.Options{DB: db})
	if err != nil {
		t.Fatal(err)
	}
	return st
}
