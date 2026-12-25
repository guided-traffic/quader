//go:build integration

// Package pypivirtual tests what only the integration stack shows of the virtual class of the PyPI format (formats/pypi.md R-PYPI-017,
// R-PYPI-018): a virtual repository over a local member and a remote member of the counting test upstream test/pypistub. The merged page
// in both forms, a project the local member claims served from it alone, a file through the member that holds it, the union of the
// project list, an upload as Twine sends it and a deploy through /files/ landing in the deploy target, and a grant's path pattern on a
// member hiding a project. The merge by file name, its order and the populate right are the unit tests' and the kit's
// (internal/formats/pypi). The stub runs in the test process on TLS; the replica reaches it through app.Options.DialOverride. Files of
// about 300 bytes.
//
// What these tests do not prove, and who does: that pip, uv, Poetry and Twine install and publish through a virtual repository, which is
// the e2e set pypi's (R-PYPI-019).
package pypivirtual

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/md5" //nolint:gosec // the upload form announces an MD5 (R-PYPI-009)
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/pypistub"
	"github.com/guided-traffic/quader/test/stubkit"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project = testenv.DefaultProject
	// local and remote are the members; all is the virtual repository over both with local as its deploy target, readOnly the same
	// members without one.
	local    = "py-local"
	remote   = "py-remote"
	all      = "py-all"
	readOnly = "py-ro"
	// claiming is a local repository at its default, which claims names, beside remote in claimed; second is another one.
	claiming = "py-claiming"
	claimed  = "py-claimed"
	second   = "py-second"
)

// tenv is one installation with one replica, the stub, an administrator's token and carol's, whose grant excludes the files of
// acme-tools.
type tenv struct {
	t     *testing.T
	st    *testenv.Stack
	stub  *pypistub.Server
	r     *testenv.Replica
	admin string
	carol string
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

func newEnv(t *testing.T) *tenv {
	t.Helper()
	ss, err := stubkit.NewSelfSigned("pypivirtual", pypistub.LoopbackHosts...)
	if err != nil {
		t.Fatal(err)
	}
	e := &tenv{t: t, stub: pypistub.New()}
	run, err := e.stub.Start("127.0.0.1:0", ss.ServerConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	ca := testenv.WriteFile(t, t.TempDir(), "stub-ca.pem", string(ss.CAPEM))
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "pypivirtual", Env: []string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(filepath.ToSlash(ca)) + "]",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_API_RATE_LIMITS_ENABLED=false",
	}})
	// The local member claims no name by itself, so that six is merged from both members; it claims acme-tools by hand (R-REPO-023).
	e.st.Repository(local, "local", "pypi", `{"local":{"autoClaim":false}}`)
	e.st.Exec(`INSERT INTO namespace_claims (repo_id, pattern, source, scope) SELECT id, 'acme-tools', 'manual', 'members' FROM repositories WHERE key = $1`, local)
	e.st.Repository(remote, "remote", "pypi", remoteConfig(t, run.IndexURL))
	e.st.Repository(claiming, "local", "pypi", "")
	e.st.Repository(second, "local", "pypi", "")
	for v, member := range map[string]string{all: local, readOnly: local, claimed: claiming} {
		e.st.Repository(v, "virtual", "pypi", "")
		for i, m := range []string{member, remote} {
			e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
				SELECT v.id, $3, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, v, m, i)
		}
	}
	e.st.Exec(`INSERT INTO virtual_deploy_targets (virtual_id, target_id)
		SELECT v.id, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, all, local)
	ops, carol := e.st.User("ops"), e.st.User("carol")
	e.st.Bind("admin", ops)
	e.admin = e.st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	e.st.Policy("pypi-readers", []string{"read"}, []string{local, remote, all, readOnly}, carol)
	e.st.Exec(`INSERT INTO authz_policy_pattern (policy_id, dimension, mode, pattern)
		SELECT id, 'path', 'exclude', 'packages/acme-tools/**' FROM authz_policy WHERE name = 'pypi-readers'`)
	e.carol = e.st.Token(carol, scope.Default())
	e.r = e.st.Start(t, testenv.ReplicaOptions{Name: "all-1", Role: "all", DialOverride: run.DialOverride()})
	return e
}

// remoteConfig is a remote of the stub's index whose files host is an extra host without the credential.
func remoteConfig(t *testing.T, url string) string {
	t.Helper()
	doc, err := json.Marshal(map[string]any{"remote": map[string]any{
		"url": url, "extraHosts": []any{map[string]any{"pattern": pypistub.FilesHost, "sendCredentials": false}},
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
	}})
	if err != nil {
		t.Fatal(err)
	}
	return string(doc)
}

// get is a client's GET of a path below a repository's URL with the token; hdr are name/value pairs.
func (e *tenv) get(token, repo, p string, hdr ...string) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, http.MethodGet, "/api/pypi/"+project+"/"+repo+"/"+p, token, nil, hdr...)
}

// upload posts Twine's form of a file to a repository's URL as the administrator, with the token as Basic credentials.
func (e *tenv) upload(repo, name, version, filename string, content []byte) testenv.Answer {
	e.t.Helper()
	md, sum := md5.Sum(content), sha256.Sum256(content) //nolint:gosec // see the import
	filetype := "sdist"
	if strings.HasSuffix(filename, ".whl") {
		filetype = "bdist_wheel"
	}
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	for _, kv := range [][2]string{
		{":action", "file_upload"},
		{"protocol_version", "1"},
		{"metadata_version", "2.1"},
		{"name", name},
		{"version", version},
		{"filetype", filetype},
		{"pyversion", "py3"},
		{"md5_digest", hex.EncodeToString(md[:])},
		{"sha256_digest", hex.EncodeToString(sum[:])},
	} {
		if err := w.WriteField(kv[0], kv[1]); err != nil {
			e.t.Fatal(err)
		}
	}
	p, err := w.CreateFormFile("content", filename)
	if err != nil {
		e.t.Fatal(err)
	}
	_, _ = p.Write(content)
	if err := w.Close(); err != nil {
		e.t.Fatal(err)
	}
	auth := "Basic " + base64.StdEncoding.EncodeToString([]byte("__token__:"+e.admin))
	return e.st.Do(e.r, http.MethodPost, "/api/pypi/"+project+"/"+repo+"/", "", b.Bytes(), "Content-Type", w.FormDataContentType(), "Authorization", auth)
}

// items counts the live items of a repository at a path.
func (e *tenv) items(repo, p string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1 AND i.path = $2 AND i.trashed_at IS NULL`, repo, p)
}

// requests counts the stub's requests of a kind for paths that end in suffix.
func (e *tenv) requests(kind, suffix string) int {
	return e.stub.Counts().Sum(func(en stubkit.Entry) bool { return en.Kind == kind && strings.HasSuffix(en.Path, suffix) })
}

// jsonFiles reads an answer as a page of PEP 691's JSON: each file's SHA-256 by its name, and the versions.
func jsonFiles(t *testing.T, a testenv.Answer) (map[string]string, []string) {
	t.Helper()
	var doc struct {
		Files []struct {
			Filename string            `json:"filename"`
			Hashes   map[string]string `json:"hashes"`
		} `json:"files"`
		Versions []string `json:"versions"`
	}
	if a.Status != http.StatusOK || !strings.HasPrefix(a.Header.Get("Content-Type"), pypistub.MediaJSON) || json.Unmarshal(a.Body, &doc) != nil {
		t.Fatalf("the page: %d %s %.300s", a.Status, a.Header.Get("Content-Type"), a.Body)
	}
	out := map[string]string{}
	for _, f := range doc.Files {
		out[f.Filename] = f.Hashes["sha256"]
	}
	return out, doc.Versions
}

// digest is the hexadecimal SHA-256 of b.
func digest(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// metadata is a core metadata file of the name and version.
func metadata(name, version string) string {
	return "Metadata-Version: 2.1\nName: " + name + "\nVersion: " + version + "\nSummary: A test project\nRequires-Python: >=3.8\n"
}

// wheel is a wheel of about 300 bytes whose module carries seed, so that two builds of one name differ.
func wheel(t *testing.T, name, version, seed string) []byte {
	t.Helper()
	module := strings.ReplaceAll(name, "-", "_")
	info := module + "-" + version + ".dist-info/"
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, f := range [][2]string{
		{module + "/__init__.py", "x = '" + seed + "'\n"},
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

// sdist is a source distribution of about 300 bytes whose setup.py carries seed.
func sdist(t *testing.T, name, version, seed string) []byte {
	t.Helper()
	dir := strings.ReplaceAll(name, "-", "_") + "-" + version + "/"
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	for _, f := range [][2]string{{dir + "PKG-INFO", metadata(name, version)}, {dir + "setup.py", "# " + seed + "\n"}} {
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

// upstreamFiles are a wheel with its core metadata and an sdist of each version of a project, as the stub serves them.
func upstreamFiles(t *testing.T, name string, versions ...string) []pypistub.File {
	t.Helper()
	module := strings.ReplaceAll(name, "-", "_")
	var out []pypistub.File
	for _, v := range versions {
		out = append(out,
			pypistub.File{Name: module + "-" + v + "-py3-none-any.whl", Body: wheel(t, name, v, "upstream"), CoreMetadata: []byte(metadata(name, v))},
			pypistub.File{Name: module + "-" + v + ".tar.gz", Body: sdist(t, name, v, "upstream")},
		)
	}
	return out
}
