//go:build integration

// Package hexlocal tests what only the integration stack shows of the local class of the Hex format (formats/hex.md): the token as Hex
// sends it, Bearer and Basic through the dispatcher and the challenge of an anonymous caller (R-HEX-007), the publish as Mix sends it with
// each refusal in the API's term format (R-HEX-008, R-HEX-010), the deploy by path (R-HEX-011), the installs file (R-HEX-009), the rows
// PostgreSQL holds and the registry rendered from them per caller, signed with the repository's own key and not another's (R-HEX-006,
// R-HEX-012), and in files of their own the documentation (R-HEX-013), the retirement, the revert, the package's information and the
// copies (R-HEX-014, R-HEX-015). The grammar, the tarball's reader, the term codec and the registry's bytes are the unit tests' and the kit's. Tarballs of
// one module, about 5 KB, built in the test.
package hexlocal

import (
	"bytes"
	"context"
	"crypto/rsa"
	"encoding/base64"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/internal/formats/hex/etf"
	"github.com/guided-traffic/quader/internal/formats/hex/registry"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project = testenv.DefaultProject
	repo    = "hex-local"
	other   = "hex-other"
	base    = "/api/hex/" + project + "/" + repo + "/"
	files   = "/files/" + project + "/" + repo + "/"
)

// env is one installation with two private local Hex repositories, each with its own signing key: alice may read, deploy and delete
// both, carol may only read hex-local, dave may read only its package acme_tiny (a package include), ops administers the keys.
type env struct {
	t  *testing.T
	st *testenv.Stack
	r  *testenv.Replica

	alice, carol, dave, admin string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	st := testenv.NewStack(t, testenv.StackOptions{Name: "hexlocal", Env: []string{
		"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off", "QUADER_MALWARE_ENABLED=false",
	}})
	e := &env{t: t, st: st}
	alice, carol, dave, ops := st.User("alice"), st.User("carol"), st.User("dave"), st.User("ops")
	st.Repository(repo, "local", "hex", "")
	st.Repository(other, "local", "hex", "")
	st.Policy("hex-maintainers", []string{"read", "deploy", "delete"}, []string{repo, other}, alice)
	st.Policy("hex-readers", []string{"read"}, []string{repo}, carol)
	st.Policy("hex-tiny", []string{"read"}, []string{repo}, dave)
	st.Exec(`INSERT INTO authz_policy_pattern (policy_id, dimension, mode, pattern) SELECT id, 'package', 'include', 'acme_tiny'
		FROM authz_policy WHERE name = 'hex-tiny'`)
	st.Bind("admin", ops)
	e.alice, e.carol, e.dave = st.Token(alice, scope.Default()), st.Token(carol, scope.Default()), st.Token(dave, scope.Default())
	e.admin = st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "web-1", Role: "all"})
	e.primaryKey(repo)
	e.primaryKey(other)
	return e
}

// at is the env as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *env) at(t *testing.T) *env {
	c := *e
	c.t, c.st = t, e.st.For(t)
	return &c
}

// primaryKey gives a repository its first signing key. The stack seeds the repository by SQL, so the creation hook that generates the
// key did not run: a generated next key is promoted, which a repository without a primary allows (R-REPO-080).
func (e *env) primaryKey(key string) {
	e.t.Helper()
	keys := "/api/v1/projects/" + project + "/repositories/" + key + "/signing-keys"
	if a, cut := e.st.DoSetup(e.r, http.MethodPost, keys, e.admin, map[string]any{"generate": true}); !testenv.SetupDone(e.t, a, cut, "signing_key_state") {
		e.t.Fatalf("create the first key of %s: %d %s", key, a.Status, a.Body)
	}
	if a, cut := e.st.DoSetup(e.r, http.MethodPost, keys+"/promote", e.admin, nil); !testenv.SetupDone(e.t, a, cut, "signing_key_state") {
		e.t.Fatalf("promote the first key of %s: %d %s", key, a.Status, a.Body)
	}
}

// send sends a request to the replica with the Authorization header auth as given ("" for none) and the headers of kv.
func (e *env) send(method, path, auth string, body []byte, kv ...string) testenv.Answer {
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
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	for i := 0; i+1 < len(kv); i += 2 {
		req.Header[http.CanonicalHeaderKey(kv[i])] = []string{kv[i+1]}
	}
	tr := &http.Transport{DisableKeepAlives: true, ExpectContinueTimeout: 5 * time.Second}
	if strings.HasPrefix(origin, "https:") {
		tr.TLSClientConfig = testenv.TLSConfig(e.t)
	}
	defer tr.CloseIdleConnections()
	res, err := (&http.Client{Timeout: 10 * time.Second, Transport: tr}).Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return testenv.Answer{Status: res.StatusCode, Header: res.Header, Body: b}
}

// get reads a path below a repository with the token as Hex sends it, without a scheme ("" for none).
func (e *env) get(key, token, p string) testenv.Answer {
	e.t.Helper()
	return e.send(http.MethodGet, "/api/hex/"+project+"/"+key+"/"+p, token, nil)
}

// publish sends the request mix hex.publish package --yes sends (formats/hex.md, the platform facts): POST with replace=false, the
// tarball as the body, its type, Expect: 100-continue, the term format accepted and the token without a scheme.
func (e *env) publish(token, name string, tarball []byte, query string) testenv.Answer {
	e.t.Helper()
	if query == "" {
		query = "replace=false"
	}
	return e.send(http.MethodPost, base+"api/packages/"+name+"/releases?"+query, token, tarball,
		"Content-Type", "application/octet-stream", "Accept", etf.ContentType, "Expect", "100-continue",
		"User-Agent", "Hex/2.8.0 (Elixir/1.20.5) (OTP/29.2)")
}

// term decodes an answer below api/ as Mix does (R-HEX-008).
func term(t *testing.T, a testenv.Answer) etf.Map {
	t.Helper()
	if ct := a.Header.Get("Content-Type"); ct != etf.ContentType {
		t.Fatalf("%d with Content-Type %q: %q", a.Status, ct, a.Body)
	}
	v, err := etf.Decode(a.Body, etf.DefaultLimits())
	if err != nil {
		t.Fatalf("the body is no term: %v", err)
	}
	m, ok := v.(etf.Map)
	if !ok {
		t.Fatalf("the answer is %T, not a map", v)
	}
	return m
}

// publicKey reads a repository's public_key and parses it.
func (e *env) publicKey(key string) *rsa.PublicKey {
	e.t.Helper()
	a := e.get(key, e.alice, "public_key")
	if a.Status != http.StatusOK || !strings.HasPrefix(a.Header.Get("Content-Type"), "text/plain") {
		e.t.Fatalf("public_key of %s: %d %s", key, a.Status, a.Header.Get("Content-Type"))
	}
	pub, err := registry.ParseRSAPublicKey(a.Body)
	if err != nil {
		e.t.Fatalf("public_key of %s: %v", key, err)
	}
	return pub
}

// open verifies a registry resource with the key and returns its payload.
func open(t *testing.T, a testenv.Answer, pub *rsa.PublicKey) []byte {
	t.Helper()
	if a.Status != http.StatusOK || a.Header.Get("ETag") == "" {
		t.Fatalf("a registry resource: %d %q", a.Status, a.Body)
	}
	payload, err := registry.OpenRSA(a.Body, pub, registry.DefaultLimits())
	if err != nil {
		t.Fatalf("the resource does not verify with the repository's key: %v", err)
	}
	return payload
}

// basic is Basic credentials with any user name and the token as the password.
func basic(token string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte("anyone:"+token))
}

// releases counts the rows of hex_releases of hex-local that match where.
func (e *env) releases(where string, args ...any) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM hex_releases h JOIN repositories r ON r.id = h.repo_id WHERE r.key = $1 AND `+where,
		append([]any{repo}, args...)...)
}
