//go:build integration

// Package golocal tests what only the integration stack shows of the local class of the Go format (formats/go.md): the publish by PUT
// of a module zip as curl sends it, through the authentication stage and the grants (R-GO-006), the routes and their answers with the
// go command's one line of text (R-GO-002), a version published once by its h1: hashes (R-GO-007), the deploy through /files/, the
// list, @latest, .info, .mod and .zip a local repository serves with their validators (R-GO-008), and the delete with its tombstone
// (R-GO-009), and what the package API and an endpoint with exposure rules read of the stored versions (R-GO-009, R-GO-020, R-GO-021).
// The grammars, the zip rules, the hooks and the trash's restore are the unit tests' and the kit's. Module zips of 200 to 600
// bytes are built in the test.
package golocal

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"io"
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
	repo    = "go-local"
	base    = "/api/go/" + project + "/" + repo + "/"
	files   = "/files/" + project + "/" + repo + "/"
)

// env is one installation with a private local Go repository and three people: alice may read, deploy and delete, carol may only read,
// ops is the administrator and holds overwrite.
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
	return newEnvOn(t, "")
}

// newEnvOn is newEnv with the endpoints of server.endpoints (QUADER_SERVER_ENDPOINTS) beside the default one, "" for none.
func newEnvOn(t *testing.T, endpoints string) *env {
	t.Helper()
	st := testenv.NewStack(t, testenv.StackOptions{Name: "golocal"})
	e := &env{t: t, st: st}
	alice, carol := st.User("alice"), st.User("carol")
	st.Repository(repo, "local", "go", `{"local":{"packageOwnership":"enforce"}}`)
	st.Policy("go-writers", []string{"read", "deploy", "delete"}, []string{repo}, alice)
	st.Policy("go-readers", []string{"read"}, []string{repo}, carol)
	e.tokA, e.tokC = st.Token(alice, scope.Default()), st.Token(carol, scope.Default())
	admin := st.User("ops")
	st.Bind("admin", admin)
	e.tokAdmin = st.Token(admin, scope.Scope{Inherit: true, Admin: true})
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "web-1", Role: "all", Endpoints: endpoints})
	return e
}

// send sends a request to the replica with Basic credentials as curl and the go command's .netrc send them, any user name and the token
// as the password ("" for none), and the headers of hdr in pairs.
func (e *env) send(method, path, token string, body []byte, hdr ...string) testenv.Answer {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	origin := e.st.Origin(e.r.Addr("default"))
	req, err := http.NewRequestWithContext(context.Background(), method, origin+path, rd)
	if err != nil {
		e.t.Fatal(err)
	}
	req.Host = testenv.DefaultHost
	if token != "" {
		req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("quader:"+token)))
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	c := &http.Client{Timeout: 10 * time.Second}
	if strings.HasPrefix(origin, "https:") {
		c.Transport = &http.Transport{TLSClientConfig: testenv.TLSConfig(e.t)}
	}
	res, err := c.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return testenv.Answer{Status: res.StatusCode, Header: res.Header, Body: b}
}

// put publishes a zip as R-GO-006's curl -T does: PUT <repo><emodule>/@v/<version>.zip.
func (e *env) put(token, emodule, version string, zip []byte) testenv.Answer {
	e.t.Helper()
	return e.send(http.MethodPut, base+emodule+"/@v/"+version+".zip", token, zip)
}

// get reads a path below the repository.
func (e *env) get(token, p string, hdr ...string) testenv.Answer {
	e.t.Helper()
	return e.send(http.MethodGet, base+p, token, nil, hdr...)
}

// want checks an answer's status and its one line of text/plain with the words of its detail (formats/go.md Q-GO-8).
func want(t *testing.T, a testenv.Answer, status int, words string) {
	t.Helper()
	body := string(a.Body)
	if a.Status != status || !strings.HasPrefix(a.Header.Get("Content-Type"), "text/plain") || strings.Count(strings.TrimSuffix(body, "\n"), "\n") > 0 ||
		!strings.Contains(body, words) {
		t.Fatalf("got %d %q (%s), want %d with %q", a.Status, body, a.Header.Get("Content-Type"), status, words)
	}
}

// versions counts the live versions of a module.
func (e *env) versions(module string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM package_versions pv JOIN packages p ON p.id = pv.package_id JOIN repositories r ON r.id = p.repo_id
		WHERE r.key = $1 AND p.name = $2 AND pv.trashed_at IS NULL`, repo, module)
}

// file is one file of a module zip: its name below the module's root and its text.
type file struct{ name, text string }

// gitArchive is a module zip as `git archive --format=zip --prefix=<module>@<version>/` writes it: an entry for the prefix and for every
// folder before its files, each with the time of the commit, of a few hundred bytes.
func gitArchive(t *testing.T, module, version string, at time.Time, fs ...file) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	prefix := module + "@" + version + "/"
	dirs := map[string]bool{}
	add := func(name string, body []byte) {
		h := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: at}
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(body)
	}
	add(prefix, nil)
	for _, f := range fs {
		parts := strings.Split(f.name, "/")
		for i := 1; i < len(parts); i++ {
			if d := strings.Join(parts[:i], "/") + "/"; !dirs[d] {
				dirs[d] = true
				add(prefix+d, nil)
			}
		}
		add(prefix+f.name, []byte(f.text))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// module is the zip of a small module: its go.mod, a README and one source file whose comment is seed.
func module(t *testing.T, path, version, seed string) []byte {
	t.Helper()
	return gitArchive(t, path, version, time.Date(2026, 12, 13, 10, 15, 0, 0, time.UTC),
		file{"go.mod", gomod(path)},
		file{"README.md", "# lib\n\nA library.\n"},
		file{"lib.go", "// " + seed + "\npackage lib\n"},
	)
}

// gomod is the go.mod of a module path.
func gomod(path string) string { return "module " + path + "\n\ngo 1.24\n" }
