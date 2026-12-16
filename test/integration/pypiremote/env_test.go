//go:build integration

// Package pypiremote tests the remote class of the PyPI format against the integration stack and the counting test upstream of
// test/pypistub (formats/pypi.md R-PYPI-013, R-PYPI-015, R-PYPI-012): a project page fetched once per freshness period with JSON asked
// first, a file fetched once from the address only its page names and checked against the page's SHA-256, a file asked before its page,
// an index that answers HTML only, a remembered unknown project, the delivery rules on a version, an account that never reaches the files
// host, a yank refused on a remote, and a file's provenance fetched in the background and checked (R-PYPI-029). The parse of both
// forms, the URL map, the catalogue, the probe and the rewrite are the unit tests' and the kit's (internal/formats/pypi). The stub runs
// in the test process on TLS as pypi.localhost and files.pypi.localhost; the replica reaches both through app.Options.DialOverride, and
// the egress rules admit the loopback address the stub listens on, as an operator would. Files of about 300 bytes; sampleproject's
// wheel and provenance of 14 KB.
//
// What these tests do not prove, and who does: that pip, uv and Poetry install through a remote, which is PY-7's e2e set pypi.
package pypiremote

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/pypistub"
	"github.com/guided-traffic/quader/test/stubkit"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project = testenv.DefaultProject
	// secretRef names the remote's password: a file of the folder localhost.
	secretRef = "localhost/pypi-password"
)

// tenv is one installation with one replica, the stub and an administrator's token.
type tenv struct {
	t     *testing.T
	st    *testenv.Stack
	stub  *pypistub.Server
	run   *pypistub.Running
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

// newEnv starts the stub and a stack; the remotes are written into the database by repo before start.
func newEnv(t *testing.T) *tenv {
	t.Helper()
	ss, err := stubkit.NewSelfSigned("pypiremote", pypistub.LoopbackHosts...)
	if err != nil {
		t.Fatal(err)
	}
	e := &tenv{t: t, stub: pypistub.New()}
	if e.run, err = e.stub.Start("127.0.0.1:0", ss.ServerConfig()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.run.Close() })
	// A fake account's password, assembled at run time.
	password := strings.Join([]string{"pypi", "remote", "pass"}, "-")
	ca := testenv.WriteFile(t, t.TempDir(), "stub-ca.pem", string(ss.CAPEM))
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "pypiremote", Env: []string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(filepath.ToSlash(ca)) + "]",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_PROXY_LOCK_POLL_INTERVAL_MS=50",
		"QUADER_API_RATE_LIMITS_ENABLED=false",
		testenv.SecretsDir(t, map[string]string{secretRef: password}),
	}})
	ops := e.st.User("ops")
	e.st.Bind("admin", ops)
	e.admin = e.st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	return e
}

// repo writes a remote of the stub's index whose files host is an extra host without the credential; basic gives it an account.
func (e *tenv) repo(key string, basic bool) {
	e.t.Helper()
	remote := map[string]any{
		"url": e.run.IndexURL, "extraHosts": []any{map[string]any{"pattern": pypistub.FilesHost, "sendCredentials": false}},
		"authMode": "none", "username": "", "password": nil,
		"clientCertificate": nil, "headers": []any{}, "forwardAuthOnRedirect": false, "outboundProxy": map[string]any{"mode": "direct"},
		"connectTimeoutMs": 5000, "readTimeoutMs": 15000, "sourceNetwork": nil, "cacheFillAction": "read",
		"cache": map[string]any{
			"storeArtifacts": true, "metadataTtlSeconds": 600, "metadataRefreshTimeoutSeconds": 10, "notFoundTtlSeconds": 1800,
			"maxStaleSeconds": 0, "unusedRetentionHours": 0,
		},
		"integrity":    map[string]any{"checksumPolicy": "verify-if-available", "blockUnexpectedContentTypes": true, "allowedContentTypes": []any{}},
		"availability": map[string]any{"mode": "online", "failureThreshold": 3, "circuitOpenSeconds": 30},
		"limits":       map[string]any{"maxArtifactBytes": nil, "maxMetadataBytes": nil, "maxConcurrentFetches": 16},
	}
	if basic {
		remote["authMode"], remote["username"] = "basic", "mirror"
		remote["password"] = map[string]any{"secretRef": map[string]any{"file": secretRef}}
	}
	doc, err := json.Marshal(map[string]any{"remote": remote})
	if err != nil {
		e.t.Fatal(err)
	}
	e.st.Repository(key, "remote", "pypi", string(doc))
	if basic {
		e.st.Exec(`INSERT INTO repository_secrets (repo_id, field, secret_ref) SELECT id, '/remote/password', $2::text::jsonb FROM repositories WHERE key = $1`,
			key, `{"file":"`+secretRef+`"}`)
	}
}

// start starts the replica of the role all once the repositories are written.
func (e *tenv) start() {
	e.t.Helper()
	e.r = e.st.Start(e.t, testenv.ReplicaOptions{Name: "all-1", Role: "all", DialOverride: e.run.DialOverride()})
}

// get is a client's GET of a path below a repository's URL, as the administrator; hdr are name/value pairs.
func (e *tenv) get(repo, p string, hdr ...string) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, http.MethodGet, "/api/pypi/"+project+"/"+repo+"/"+p, e.admin, nil, hdr...)
}

// requests counts the stub's requests of a kind for paths that end in suffix.
func (e *tenv) requests(kind, suffix string) int {
	return e.stub.Counts().Sum(func(en stubkit.Entry) bool { return en.Kind == kind && strings.HasSuffix(en.Path, suffix) })
}

// items counts the live items of a repository at a path.
func (e *tenv) items(repo, p string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1 AND i.path = $2 AND i.trashed_at IS NULL`, repo, p)
}

// jsonPage reads an answer as a page of PEP 691's JSON: its files by name with their addresses.
func jsonPage(t *testing.T, a testenv.Answer) map[string]string {
	t.Helper()
	var doc struct {
		Files []struct {
			Filename string `json:"filename"`
			URL      string `json:"url"`
		} `json:"files"`
	}
	if a.Status != http.StatusOK || !strings.HasPrefix(a.Header.Get("Content-Type"), pypistub.MediaJSON) || json.Unmarshal(a.Body, &doc) != nil {
		t.Fatalf("the page: %d %s %.300s", a.Status, a.Header.Get("Content-Type"), a.Body)
	}
	out := map[string]string{}
	for _, f := range doc.Files {
		out[f.Filename] = f.URL
	}
	return out
}

// hasReadme reads whether the version's page of a project announces a README, as the administrator.
func (e *tenv) hasReadme(name, version string) bool {
	e.t.Helper()
	a := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+view.ID("pypi", name)+"/versions/"+version, e.admin, nil)
	if a.Status != http.StatusOK {
		e.t.Fatalf("the version's details: %d %.300s", a.Status, a.Body)
	}
	return a.JSON(e.t)["hasReadme"] == true
}

// metadata is a core metadata file of the name and version, with a one-line description in its body.
func metadata(name, version string) string {
	return "Metadata-Version: 2.1\nName: " + name + "\nVersion: " + version + "\nSummary: A test project\nRequires-Python: >=3.8\nRequires-Dist: urllib3>=1.26\n" +
		"Description-Content-Type: text/markdown\n\nA test project.\n"
}

// wheel is a wheel of about 300 bytes: its METADATA, its WHEEL and a module.
func wheel(t *testing.T, name, version string) []byte {
	t.Helper()
	info := name + "-" + version + ".dist-info/"
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, f := range [][2]string{
		{name + "/__init__.py", "x = '" + version + "'\n"},
		{info + "METADATA", metadata(name, version)},
		{info + "WHEEL", "Wheel-Version: 1.0\nRoot-Is-Purelib: true\nTag: py3-none-any\n"},
	} {
		w, err := z.Create(f[0])
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(f[1]))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// sdist is a source distribution of about 300 bytes: its PKG-INFO and a module below <name>-<version>/.
func sdist(t *testing.T, name, version string) []byte {
	t.Helper()
	dir := name + "-" + version + "/"
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	for _, f := range [][2]string{{dir + "PKG-INFO", metadata(name, version)}, {dir + "setup.py", "pass\n"}} {
		if err := tw.WriteHeader(&tar.Header{Name: f[0], Mode: 0o644, Size: int64(len(f[1])), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		_, _ = tw.Write([]byte(f[1]))
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// files are a wheel with its core metadata and an sdist of each version of a project.
func files(t *testing.T, name string, versions ...string) []pypistub.File {
	t.Helper()
	var out []pypistub.File
	for _, v := range versions {
		out = append(out,
			pypistub.File{Name: name + "-" + v + "-py3-none-any.whl", Body: wheel(t, name, v), CoreMetadata: []byte(metadata(name, v))},
			pypistub.File{Name: name + "-" + v + ".tar.gz", Body: sdist(t, name, v)},
		)
	}
	return out
}
