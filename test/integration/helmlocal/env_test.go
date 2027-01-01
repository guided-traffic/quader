//go:build integration

// Package helmlocal tests what only the integration stack shows of the local class of the Helm format (formats/helm.md): the upload of
// ChartMuseum's API as the push plugin and curl send it, through the authentication stage and the grants (R-HELM-009), the routes and
// their answers (R-HELM-002), a version published once across a delete with the rows the store keeps (R-HELM-010), the deploy
// through /files/ (R-HELM-011), the index on another replica with its filter and 304 (R-HELM-006), the removal through the API
// (R-HELM-012) and a provenance file the worker verifies (R-HELM-023). The grammars, the archive reader, the refusals one by one and the
// hooks are the unit tests' and the kit's. Chart archives of 200 to 600 bytes are built in the test; the signed chart is the committed
// fixture of testdata/ (gen.go).
package helmlocal

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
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
	repo    = "helm-local"
	base    = "/api/helm/" + project + "/" + repo + "/"
	files   = "/files/" + project + "/" + repo + "/"
)

// env is one installation with a private local Helm repository and five people: alice may read, deploy and delete, carol may only
// read, dave may read all but the chart secret (a path pattern), erin may read the chart nginx alone (a package include), ops is the
// administrator and holds overwrite.
type env struct {
	t  *testing.T
	st *testenv.Stack
	r  *testenv.Replica

	tokA, tokC, tokD, tokE, tokAdmin string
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
	st := testenv.NewStack(t, testenv.StackOptions{Name: "helmlocal"})
	e := &env{t: t, st: st}
	alice, carol, dave := st.User("alice"), st.User("carol"), st.User("dave")
	st.Repository(repo, "local", "helm", `{"local":{"packageOwnership":"enforce"}}`)
	st.Policy("helm-writers", []string{"read", "deploy", "delete"}, []string{repo}, alice)
	st.Policy("helm-readers", []string{"read"}, []string{repo}, carol)
	st.Policy("helm-partial", []string{"read"}, []string{repo}, dave)
	st.Exec(`INSERT INTO authz_policy_pattern (policy_id, dimension, mode, pattern) SELECT id, 'path', 'exclude', 'charts/secret/**'
		FROM authz_policy WHERE name = 'helm-partial'`)
	erin := st.User("erin")
	st.Policy("helm-nginx", []string{"read"}, []string{repo}, erin)
	st.Exec(`INSERT INTO authz_policy_pattern (policy_id, dimension, mode, pattern) SELECT id, 'package', 'include', 'nginx'
		FROM authz_policy WHERE name = 'helm-nginx'`)
	e.tokA, e.tokC, e.tokD = st.Token(alice, scope.Default()), st.Token(carol, scope.Default()), st.Token(dave, scope.Default())
	e.tokE = st.Token(erin, scope.Default())
	admin := st.User("ops")
	st.Bind("admin", admin)
	e.tokAdmin = st.Token(admin, scope.Scope{Inherit: true, Admin: true})
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "web-1", Role: "all"})
	return e
}

// basic is the Authorization of a token as the push plugin and curl -u send it: any user name and the token as the password
// (R-AUTH-001).
func basic(token string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte("ci:"+token))
}

// send sends a request to the replica with Basic credentials ("" for none); chunked streams the body without a length, as the push plugin
// does through its pipe.
func (e *env) send(method, path, token, contentType string, body []byte, chunked bool) testenv.Answer {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
		if chunked {
			rd = io.MultiReader(rd) // no length: the client sends it chunked
		}
	}
	origin := e.st.Origin(e.r.Addr("default"))
	req, err := http.NewRequestWithContext(context.Background(), method, origin+path, rd)
	if err != nil {
		e.t.Fatal(err)
	}
	req.Host = testenv.DefaultHost
	if token != "" {
		req.Header.Set("Authorization", basic(token))
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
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

// push is the push plugin's request (helm cm-push): the archive in the form's field chart, streamed chunked, to <repo>api/charts.
func (e *env) push(token, query, filename string, archive []byte) testenv.Answer {
	e.t.Helper()
	ct, body := form(e.t, "chart", filename, archive)
	return e.send(http.MethodPost, base+"api/charts"+query, token, ct, body, true)
}

// form is a multipart form of one file part, as the push plugin and curl -F write it.
func form(t *testing.T, field, filename string, data []byte) (string, []byte) {
	t.Helper()
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	p, err := w.CreateFormFile(field, filename)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = p.Write(data)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return w.FormDataContentType(), b.Bytes()
}

// wantSaved checks ChartMuseum's answer of a stored upload.
func wantSaved(t *testing.T, a testenv.Answer) {
	t.Helper()
	if a.Status != http.StatusCreated || string(a.Body) != `{"saved":true}` {
		t.Fatalf("got %d %s, want 201 {\"saved\":true}", a.Status, a.Body)
	}
}

// wantError checks an answer's status and ChartMuseum's {"error": …} with the words of its detail (formats/helm.md Q-HELM-22).
func wantError(t *testing.T, a testenv.Answer, status int, words string) {
	t.Helper()
	var body struct {
		Error string `json:"error"`
	}
	if a.Status != status || a.Header.Get("Content-Type") != "application/json" || json.Unmarshal(a.Body, &body) != nil ||
		!strings.Contains(body.Error, words) {
		t.Fatalf("got %d %s (%s), want %d with %q", a.Status, a.Body, a.Header.Get("Content-Type"), status, words)
	}
}

// versions counts the live versions of a chart.
func (e *env) versions(name string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM package_versions pv JOIN packages p ON p.id = pv.package_id JOIN repositories r ON r.id = p.repo_id
		WHERE r.key = $1 AND p.name = $2 AND pv.trashed_at IS NULL`, repo, name)
}

// row is the state of a version's row in helm_versions, "" for none.
func (e *env) row(name, version string) string {
	e.t.Helper()
	return e.st.Text(`SELECT coalesce((SELECT v.state FROM helm_versions v JOIN repositories r ON r.id = v.repo_id
		WHERE r.key = $1 AND v.name = $2 AND v.version = $3), '')`, repo, name, version)
}

// revision is the repository's revision of its index.
func (e *env) revision() int64 {
	e.t.Helper()
	return e.st.Number(`SELECT coalesce((SELECT h.revision FROM helm_index_revisions h JOIN repositories r ON r.id = h.repo_id
		WHERE r.key = $1), 0)`, repo)
}

// chart is a chart archive as helm package writes it, of a few hundred bytes: its Chart.yaml and a values.yaml whose comment is seed.
func chart(t *testing.T, name, version, seed string) []byte {
	t.Helper()
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	for _, f := range [][2]string{
		{name + "/Chart.yaml", "apiVersion: v2\nname: " + name + "\ndescription: A Helm chart for Kubernetes\ntype: application\nversion: " +
			version + "\nappVersion: \"1.16.0\"\n"},
		{name + "/values.yaml", "# " + seed + "\nreplicaCount: 1\n"},
	} {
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
