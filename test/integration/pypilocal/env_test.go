//go:build integration

// Package pypilocal tests what only the integration stack shows of the local class of the PyPI format (formats/pypi.md): the upload as
// Twine sends it, through the authentication stage and the grants (R-PYPI-009), a file name published once across a delete (R-PYPI-010),
// one project per normalized name with the first spelling kept (R-PYPI-003), a wheel's core metadata beside it (R-PYPI-008), the
// deploy through /files/ (R-PYPI-011), the redirect of a page's spelling (R-PYPI-002) and an upload's PEP 740 attestations checked by
// the platform against a CI job of the OIDC double and a virtual Sigstore (R-PYPI-026, R-PYPI-027). The grammars, the archive reader, the
// form's checks one by one and the hooks are the unit tests' and the kit's. Wheels and source distributions of 300 to 600 bytes are built
// in the test; the attested wheel and its attestations are committed (internal/formats/pypi/testdata).
package pypilocal

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/md5" //nolint:gosec // the upload form announces an MD5 (R-PYPI-009)
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"mime/multipart"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project = testenv.DefaultProject
	repo    = "pypi-local"
	base    = "/api/pypi/" + project + "/" + repo + "/"
)

// env is one installation with two private local PyPI repositories, the second a copy's target (promoted), and three people: alice
// may read, deploy and delete, carol may only read, ops is the administrator and holds overwrite.
type env struct {
	t  *testing.T
	st *testenv.Stack
	r  *testenv.Replica

	tokA, tokC, tokAdmin string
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
	return newEnvWith(t)
}

// newEnvWith is newEnv with more settings of the replica's environment.
func newEnvWith(t *testing.T, extra ...string) *env {
	t.Helper()
	st := testenv.NewStack(t, testenv.StackOptions{Name: "pypilocal", Env: extra})
	e := &env{t: t, st: st}
	alice, carol := st.User("alice"), st.User("carol")
	st.Repository(repo, "local", "pypi", "")
	st.Repository(promoted, "local", "pypi", "")
	st.Policy("pypi-writers", []string{"read", "deploy", "delete"}, []string{repo, promoted}, alice)
	st.Policy("pypi-readers", []string{"read"}, []string{repo, promoted}, carol)
	e.tokA, e.tokC = st.Token(alice, scope.Default()), st.Token(carol, scope.Default())
	admin := st.User("ops")
	st.Bind("admin", admin)
	e.tokAdmin = st.Token(admin, scope.Scope{Inherit: true, Admin: true})
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "web-1", Role: "all"})
	return e
}

// basic is the Authorization of a token as Twine sends it: the user name __token__ and the token as the password (R-AUTH-001).
func basic(token string) []string {
	return []string{"Authorization", "Basic " + base64.StdEncoding.EncodeToString([]byte("__token__:"+token))}
}

// upload posts a form to the repository URL, with or without its slash, with the token as Basic credentials ("" for none).
func (e *env) upload(token, url string, f form) testenv.Answer {
	e.t.Helper()
	ct, body := f.encode(e.t)
	hdr := []string{"Content-Type", ct}
	if token != "" {
		hdr = append(hdr, basic(token)...)
	}
	return e.st.Do(e.r, http.MethodPost, url, "", body, hdr...)
}

func (e *env) get(token, path string) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, http.MethodGet, base+path, token, nil)
}

// redirect sends a GET that follows no redirect and returns its status and Location.
func (e *env) redirect(token, path string) (int, string) {
	e.t.Helper()
	origin := e.st.Origin(e.r.Addr("default"))
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, origin+base+path, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	req.Host = testenv.DefaultHost
	req.Header.Set("Authorization", "Bearer "+token)
	c := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if strings.HasPrefix(origin, "https:") {
		c.Transport = &http.Transport{TLSClientConfig: testenv.TLSConfig(e.t)}
	}
	res, err := c.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	return res.StatusCode, res.Header.Get("Location")
}

// items counts the live items of the repository at a path.
func (e *env) items(path string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1 AND i.path = $2 AND i.trashed_at IS NULL`, repo, path)
}

// versions counts the live versions of a project.
func (e *env) versions(name string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM package_versions pv JOIN packages p ON p.id = pv.package_id JOIN repositories r ON r.id = p.repo_id
		WHERE r.key = $1 AND p.name = $2 AND pv.trashed_at IS NULL`, repo, name)
}

// wantLine checks an answer's status and its one line "<code>: …" of text/plain (formats/pypi.md Q-PYPI-19).
func wantLine(t *testing.T, a testenv.Answer, status int, code string) {
	t.Helper()
	if a.Status != status || !strings.HasPrefix(string(a.Body), code+": ") || a.Header.Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Fatalf("got %d %q (%s), want %d %s", a.Status, a.Body, a.Header.Get("Content-Type"), status, code)
	}
}

// form is Twine's upload form of a file: its fields in order and the file.
type form struct {
	fields   [][2]string
	filename string
	content  []byte
}

// twine is the form Twine sends for a file, with both digests in hexadecimal.
func twine(name, version, filename string, content []byte) form {
	md, sum := md5.Sum(content), sha256.Sum256(content) //nolint:gosec // see the import
	filetype := "sdist"
	if strings.HasSuffix(filename, ".whl") {
		filetype = "bdist_wheel"
	}
	return form{fields: [][2]string{
		{":action", "file_upload"},
		{"protocol_version", "1"},
		{"metadata_version", "2.1"},
		{"name", name},
		{"version", version},
		{"filetype", filetype},
		{"pyversion", "py3"},
		{"md5_digest", hex.EncodeToString(md[:])},
		{"sha256_digest", hex.EncodeToString(sum[:])},
	}, filename: filename, content: content}
}

// with returns the form with a field's value replaced, or the field dropped for "-".
func (f form) with(name, value string) form {
	out := form{filename: f.filename, content: f.content}
	for _, kv := range f.fields {
		if kv[0] == name {
			if value == "-" {
				continue
			}
			kv[1] = value
		}
		out.fields = append(out.fields, kv)
	}
	return out
}

func (f form) encode(t *testing.T) (string, []byte) {
	t.Helper()
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	for _, kv := range f.fields {
		if err := w.WriteField(kv[0], kv[1]); err != nil {
			t.Fatal(err)
		}
	}
	if f.filename != "" {
		p, err := w.CreateFormFile("content", f.filename)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = p.Write(f.content)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return w.FormDataContentType(), b.Bytes()
}

// metadata is a core metadata file of the name and version.
func metadata(name, version string) string {
	return "Metadata-Version: 2.1\nName: " + name + "\nVersion: " + version + "\nSummary: A test project\nRequires-Python: >=3.9\n"
}

// escape is a name as a wheel's file name and its .dist-info carry it.
func escape(name string) string {
	return strings.NewReplacer("-", "_", ".", "_").Replace(strings.ToLower(name))
}

// wheel is a wheel of the name and version whose bytes differ by seed: its METADATA, its WHEEL and a module.
func wheel(t *testing.T, name, version, seed string) []byte {
	t.Helper()
	info := escape(name) + "-" + version + ".dist-info/"
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, f := range [][2]string{
		{escape(name) + "/__init__.py", "x = '" + seed + "'\n"},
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

// sdist is a source distribution of the name and version: its PKG-INFO and a module below <name>-<version>/.
func sdist(t *testing.T, name, version string) []byte {
	t.Helper()
	dir := escape(name) + "-" + version + "/"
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
