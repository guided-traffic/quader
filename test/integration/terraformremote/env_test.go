//go:build integration

// Package terraformremote tests the remote class of the Terraform format against the integration stack and the counting test upstream
// of test/terraformstub (formats/terraform.md R-TF-015 to R-TF-019): the network mirror's documents and zips of a remote, the
// verification of a version before its zip is stored and the refusal of each failure, the versions a remote holds after its upstream
// dropped them, the probe that starts the background download, the connection test of an upstream and the purger of a restore; and the
// modules of a remote, whose GitHub source is kept as a stored archive (modules_test.go). The documents' shapes, the grammars, the
// location forms and the verification's branches are the unit tests' and the kit's. The stub runs in the test process
// on TLS with its four host names; the replicas reach them through app.Options.DialOverride, and the egress rules admit the loopback
// address the stub listens on, as an operator would.
//
// What these tests do not prove, and who does: that Terraform and OpenTofu install through the mirror (`terraform init` with a
// provider_installation block) and a remote's module, which is the e2e set `terraform`.
package terraformremote

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
	"github.com/guided-traffic/quader/test/terraformstub"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const project = testenv.DefaultProject

// scratchRepos is how many repositories newEnv makes for the cases that need an empty cache.
const scratchRepos = 10

// The repositories besides the scratch ones.
const (
	// rToken sends a bearer token to its upstream: a file of the folder localhost, which holds the stub's registry host (Q-REPO-493).
	rToken      = "tf-token"
	tokenRef    = "localhost/registry-token"
	tokenSecret = "registry-token-1"
)

// The provider of the corpus the tests fetch, and its versions.
const (
	provider = "hashicorp/null"
	older    = "3.2.3"
	newer    = "3.2.4"
)

var linux = terraformstub.Platform{OS: "linux", Arch: "amd64"}

// tenv is one installation with the repositories above, a stub and an administrator's token.
type tenv struct {
	t     *testing.T
	st    *testenv.Stack
	stub  *terraformstub.Server
	run   *terraformstub.Running
	dial  map[string]string
	admin string
	// used counts the scratch repositories handed out; every view shares it.
	used *atomic.Int64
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

func newEnv(t *testing.T, env ...string) *tenv {
	t.Helper()
	ss, err := stubkit.NewSelfSigned("terraformremote", terraformstub.LoopbackHosts...)
	if err != nil {
		t.Fatal(err)
	}
	e := &tenv{t: t, used: new(atomic.Int64)}
	if e.stub, err = terraformstub.New(terraformstub.Config{}); err != nil {
		t.Fatal(err)
	}
	if e.run, err = e.stub.Start("127.0.0.1:0", ss.ServerConfig()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.run.Close() })
	e.dial = e.run.DialOverride()

	ca := testenv.WriteFile(t, t.TempDir(), "stub-ca.pem", string(ss.CAPEM))
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "terraformremote", Env: append([]string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(filepath.ToSlash(ca)) + "]",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_PROXY_LOCK_POLL_INTERVAL_MS=50",
		"QUADER_API_RATE_LIMITS_ENABLED=false",
		testenv.SecretsDir(t, map[string]string{tokenRef: tokenSecret}),
	}, env...)})

	names := []string{rToken}
	for i := 1; i <= scratchRepos; i++ {
		names = append(names, "tf-"+strconv.Itoa(i))
		e.repo("tf-"+strconv.Itoa(i), nil)
	}
	e.repo(rToken, map[string]any{"authMode": "bearer", "password": map[string]any{"secretRef": map[string]any{"file": tokenRef}}})
	e.st.Exec(`INSERT INTO repository_secrets (repo_id, field, secret_ref) SELECT id, '/remote/password', $2::text::jsonb FROM repositories WHERE key = $1`,
		rToken, `{"file":"`+tokenRef+`"}`)

	ops := e.st.User("ops")
	e.st.Bind("admin", ops)
	e.admin = e.st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	return e
}

// repo creates a remote repository of the format terraform whose upstream is the stub's registry and whose one extra host is the
// stub's release host, which receives no credential; the members of override replace those of the remote section.
func (e *tenv) repo(key string, override map[string]any) {
	e.t.Helper()
	remote := map[string]any{
		"url": e.run.URL + "/", "extraHosts": []any{map[string]any{"pattern": terraformstub.DefaultReleaseHost, "sendCredentials": false}},
		"authMode": "none", "username": "", "password": nil, "clientCertificate": nil, "headers": []any{}, "forwardAuthOnRedirect": false,
		"outboundProxy": map[string]any{"mode": "direct"}, "connectTimeoutMs": 5000, "readTimeoutMs": 15000, "sourceNetwork": nil,
		"cacheFillAction": "read", "downloadOnProbe": true,
		"cache": map[string]any{
			"storeArtifacts": true, "metadataTtlSeconds": 600, "metadataRefreshTimeoutSeconds": 10, "notFoundTtlSeconds": 300,
			"maxStaleSeconds": 0, "unusedRetentionHours": 0,
		},
		"integrity":    map[string]any{"checksumPolicy": "verify-if-available", "blockUnexpectedContentTypes": true, "allowedContentTypes": []any{}},
		"availability": map[string]any{"mode": "online", "failureThreshold": 3, "circuitOpenSeconds": 30},
		"limits":       map[string]any{"maxArtifactBytes": nil, "maxMetadataBytes": nil, "maxConcurrentFetches": 16},
	}
	for k, v := range override {
		remote[k] = v
	}
	doc, err := json.Marshal(map[string]any{"remote": remote})
	if err != nil {
		e.t.Fatal(err)
	}
	e.st.Repository(key, "remote", "terraform", string(doc))
}

// fresh returns a scratch repository of the installation that nothing has been fetched through.
func (e *tenv) fresh() string {
	e.t.Helper()
	n := e.used.Add(1)
	if n > scratchRepos {
		e.t.Fatal("no scratch repository left")
	}
	return "tf-" + strconv.FormatInt(n, 10)
}

// start starts a replica of the role all, which also runs the jobs of the background downloads.
func (e *tenv) start() *testenv.Replica {
	e.t.Helper()
	return e.st.Start(e.t, testenv.ReplicaOptions{
		Name: "all-" + strconv.Itoa(len(e.st.Replicas())+1), Role: "all", DialOverride: e.dial,
		Env: []string{"QUADER_JOBS_POLL_INTERVAL=200ms"},
	})
}

// base is the path of the protocol of a repository.
func base(repo string) string { return "/api/terraform/" + project + "/" + repo + "/" }

// mirror is the path of the network mirror's provider below a repository: mirror/v1/<registry host:port>/<ns>/<type>/.
func (e *tenv) mirror(p string) string { return "mirror/v1/" + e.run.Host + "/" + p + "/" }

// do is a client's request for a path below the repository URL, as the administrator.
func (e *tenv) do(r *testenv.Replica, method, repo, p string) testenv.Answer {
	e.t.Helper()
	return e.st.Do(r, method, base(repo)+p, e.admin, nil)
}

func (e *tenv) get(r *testenv.Replica, repo, p string) testenv.Answer {
	e.t.Helper()
	return e.do(r, http.MethodGet, repo, p)
}

// archiveOf reads the version document of a provider version from a repository and returns the path below the repository of the zip of
// a platform, which the document names relative to itself, and its hashes.
func (e *tenv) archiveOf(r *testenv.Replica, repo, p, ver string, pl terraformstub.Platform) (zipPath string, hashes []string) {
	e.t.Helper()
	a := e.get(r, repo, e.mirror(p)+ver+".json")
	if a.Status != http.StatusOK {
		e.t.Fatalf("the version document of %s %s: %d %s", p, ver, a.Status, a.Body)
	}
	var doc struct {
		Archives map[string]struct {
			URL    string   `json:"url"`
			Hashes []string `json:"hashes"`
		} `json:"archives"`
	}
	if err := json.Unmarshal(a.Body, &doc); err != nil {
		e.t.Fatal(err)
	}
	arc, ok := doc.Archives[pl.String()]
	if !ok {
		e.t.Fatalf("the version document names no %s: %s", pl, a.Body)
	}
	u, err := url.Parse(arc.URL)
	if err != nil || u.IsAbs() || strings.HasPrefix(arc.URL, "/") {
		e.t.Fatalf("the archive URL %q is not relative to the document", arc.URL)
	}
	out := path.Join(path.Dir(e.mirror(p)+ver+".json"), u.Path)
	if u.RawQuery != "" {
		out += "?" + u.RawQuery
	}
	return out, arc.Hashes
}

// repoID is the database id of a repository of the default project.
func (e *tenv) repoID(key string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT r.id FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key = $1 AND r.key = $2`, project, key)
}

// pkg is the package name of a provider of the stub at a remote: its origin address, the registry's host with its port.
func (e *tenv) pkg(p string) string { return e.run.Host + "/" + p }

// zips counts the GETs of zips the stub's release host answered.
func (e *tenv) zips() int { return e.stub.Counts().OfKind(terraformstub.KindZip, http.MethodGet) }

// stored counts the live items of kind file of a repository and the rows of tf_files.
func (e *tenv) stored(repo string) (items, files int64) {
	id := e.repoID(repo)
	return e.st.Number(`SELECT count(*) FROM items WHERE repo_id = $1 AND kind = 'file' AND trashed_at IS NULL AND path LIKE '%.zip'`, id),
		e.st.Number(`SELECT count(*) FROM tf_files WHERE repo_id = $1`, id)
}

// refused reports whether an answer is the 502 of a version that did not verify (R-TF-016).
func refused(a testenv.Answer) bool {
	return a.Status == http.StatusBadGateway && strings.Contains(string(a.Body), "terraform_upstream_unverified")
}
