//go:build integration

// Package vsxlocal tests what only the integration stack shows of the local class of the VS Code extension format (formats/vsx.md
// R-VSX-027 to R-VSX-030): the publish and the unpublish as ovsx 1.5.0 sent them on 2026-12-20, chunked and with its Bearer token, the
// page's upload, the rows PostgreSQL holds, the trash, a copy and a move, the gallery as code-server asks it, Open VSX's REST answers and
// the search over the rows, the control manifest of a finding, the readme by the repository's wiki level (R-AUTHZ-034), and ovsx's
// trusted publishing with the CI federation's issuer double (Q-VSX-105). What a publish checks, the once-rule and the order of a search
// are the unit tests' and the kit's (internal/formats/vsx). .vsix files of under a kilobyte, built in the test; no upstream.
package vsxlocal

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project = testenv.DefaultProject
	repo    = "vsx-own"
	other   = "vsx-other"
	items   = "/api/v1/projects/" + project + "/repositories/"
	// openWiki has internal artifacts and an internal wiki, closedWiki the same artifacts and a private wiki.
	openWiki   = "vsx-open-wiki"
	closedWiki = "vsx-closed-wiki"
)

// env is one installation with four local repositories: alice may read, deploy, delete and manage all, carol may only read vsx-own, and
// dave reads what the level internal opens to a signed-in caller.
type env struct {
	t  *testing.T
	st *testenv.Stack
	r  *testenv.Replica

	alice, carol, dave string
	alicePerson        testenv.Person
}

func newEnv(t *testing.T) *env {
	t.Helper()
	st := testenv.NewStack(t, testenv.StackOptions{Name: "vsxlocal", SignIn: true, Env: []string{
		"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off", "QUADER_MALWARE_ENABLED=false",
	}})
	e := &env{t: t, st: st}
	alice, carol, dave := st.User("alice"), st.User("carol"), st.User("dave")
	all := []string{repo, other, openWiki, closedWiki}
	for _, key := range all {
		st.Repository(key, "local", "vsx", "")
	}
	st.Exec("UPDATE project SET visibility = 'internal' WHERE key = $1", project)
	st.Exec("UPDATE repositories SET visibility_artifacts = 'internal', visibility_wiki = 'internal' WHERE key = $1", openWiki)
	st.Exec("UPDATE repositories SET visibility_artifacts = 'internal', visibility_wiki = 'private' WHERE key = $1", closedWiki)
	st.Policy("vsx-publishers", []string{"read", "deploy", "delete", "manage"}, all, alice)
	st.Policy("vsx-readers", []string{"read"}, []string{repo}, carol)
	e.alicePerson = alice
	e.alice, e.carol, e.dave = st.Token(alice, scope.Scope{Inherit: true}), st.Token(carol, scope.Default()), st.Token(dave, scope.Default())
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "web-1", Role: "all"})
	return e
}

// at is the env as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *env) at(t *testing.T) *env {
	c := *e
	c.t, c.st = t, e.st.For(t)
	return &c
}

func hello(v, tp string) vsxtest.Spec {
	return vsxtest.Spec{
		Namespace: "acme", Name: "hello", Version: v, Platform: tp, DisplayName: "Acme Hello", Description: "Greets the reader.",
		Readme: "# Hello\n\nThe wiki of the extension.\n", Tags: []string{"greeting"}, Categories: []string{"Linters"},
	}
}

func at(key, p string) string { return "/api/vsx/" + project + "/" + key + "/" + p }

// chunked sends a body without a length, as ovsx streams its .vsix (Transfer-Encoding: chunked), with ovsx's headers.
func (e *env) chunked(path, token string, body []byte) testenv.Answer {
	e.t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, e.st.Origin(e.r.Addr("default"))+path, struct{ io.Reader }{bytes.NewReader(body)})
	if err != nil {
		e.t.Fatal(err)
	}
	req.Host = testenv.DefaultHost
	req.Header.Set("Content-Type", "application/octet-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	tr := &http.Transport{DisableKeepAlives: true}
	if req.URL.Scheme == "https" {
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

// publish publishes the versions given to a repository as alice and wants each taken.
func (e *env) publish(key string, specs ...vsxtest.Spec) {
	e.t.Helper()
	for _, s := range specs {
		if a := e.chunked(at(key, "api/-/publish"), e.alice, vsxtest.VSIX(s)); a.Status != http.StatusCreated {
			e.t.Fatalf("the publish of %s %s@%s: %d %s", s.ID(), s.Version, s.Platform, a.Status, a.Body)
		}
	}
}

// get is a client's GET below a repository's URL with a token, "" for none.
func (e *env) get(key, p, token string) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, http.MethodGet, at(key, p), token, nil)
}

// ovsxTokenQuery is the query ovsx 1.5.0 adds to every request that carries its token, as its Registry.tokenQuery decides it [V-doc]
// registry.ts: api/version read without a credential; "" where it answers a version of 1.3.0 or later, "?token=<token>" where the read
// fails or names an older one. The test sends what it returns, so a publish here takes the path ovsx takes (Q-VSX-110).
func (e *env) ovsxTokenQuery(key string) string {
	e.t.Helper()
	a := e.get(key, "api/version", "")
	var v struct{ Version string }
	if a.Status == http.StatusOK && json.Unmarshal(a.Body, &v) == nil {
		var major, minor int
		if _, err := fmt.Sscanf(v.Version, "%d.%d", &major, &minor); err == nil && (major > 1 || major == 1 && minor >= 3) {
			return ""
		}
	}
	return "?token=" + e.alice
}

// refused checks a refusal in Open VSX's shape, whose text ovsx prints.
func (e *env) refused(a testenv.Answer, what string, status int, code, text string) {
	e.t.Helper()
	var body struct{ Error, Code string }
	if a.Status != status || json.Unmarshal(a.Body, &body) != nil || body.Code != code || !strings.Contains(body.Error, text) || body.Error == "" {
		e.t.Errorf("%s: %d %.400s, want %d with the code %s and %q", what, a.Status, a.Body, status, code, text)
	}
}

// versions are the versions and platforms a repository's rows name to a query of every version of an extension, newest first.
func (e *env) versions(key, id string) string {
	e.t.Helper()
	a := e.get(key, "api/v2/-/query?extensionId="+id+"&includeAllVersions=true", e.alice)
	var out struct {
		Extensions []struct{ Version, TargetPlatform string } `json:"extensions"`
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &out) != nil {
		e.t.Fatalf("the query of %s in %s: %d %.300s", id, key, a.Status, a.Body)
	}
	var vs []string
	for _, x := range out.Extensions {
		vs = append(vs, x.Version+"@"+x.TargetPlatform)
	}
	return strings.Join(vs, " ")
}
