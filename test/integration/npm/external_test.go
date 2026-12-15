//go:build integration

package npm

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
)

// extHost is the host of the stub that serves the external tarballs: the folder /dl/ is the upstream of the generic remote.
const extHost = "ext.localhost"

// TestR_NPM_034_AVirtualRepositoryServesAnExternalTarballThroughANamedGenericRemote: a package of a local member depends on a tarball
// URL that the generic remote ext-tarballs fetches; the virtual repository npm-all, which names that remote in
// npm.externalDependencies, rewrites the dependency in its documents to its own -/external/ route, a dependency on another host stays,
// the route serves the remote's file and its second request comes from the remote's cache, a remote the setting does not name answers
// 404, a local repository has no such route, and a caller who may read the virtual repository but not the remote is refused
// (R-NPM-034, ADR-525). Integration tier, one replica, a 1 KiB tarball.
func TestR_NPM_034_AVirtualRepositoryServesAnExternalTarballThroughANamedGenericRemote(t *testing.T) {
	ss, err := stubkit.NewSelfSigned("npmext", extHost, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	widget := bytes.Repeat([]byte("w"), 1024)
	var counts stubkit.Counter
	stub := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w, done := counts.Record(w, r, "")
		defer done()
		if r.URL.EscapedPath() != "/dl/widget-1.0.0.tgz" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", strconv.Itoa(len(widget)))
		if r.Method != http.MethodHead {
			_, _ = w.Write(widget)
		}
	})
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	srv := &http.Server{Handler: stub, TLSConfig: ss.ServerConfig(), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.ServeTLS(ln, "", "") }()
	t.Cleanup(func() { _ = srv.Close() })
	upstream := "https://" + net.JoinHostPort(extHost, port) + "/dl/"

	ca := testenv.WriteFile(t, t.TempDir(), "stub-ca.pem", string(ss.CAPEM))
	st := testenv.NewStack(t, testenv.StackOptions{Name: "npmext", Env: []string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(filepath.ToSlash(ca)) + "]",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off",
	}})
	st.Repository("npm-local", "local", "npm", `{}`)
	st.Repository("ext-tarballs", "remote", "generic", genericRemoteConfig(t, upstream))
	st.Repository("ext-other", "remote", "generic", genericRemoteConfig(t, upstream))
	st.Repository("npm-all", "virtual", "npm", `{"npm":{"externalDependencies":["ext-tarballs","no-such-remote"]}}`)
	st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
		SELECT v.id, 0, m.id FROM repositories v, repositories m WHERE v.key = 'npm-all' AND m.key = 'npm-local'`)
	alice, carol, ops := st.User("alice"), st.User("carol"), st.User("ops")
	st.Bind("admin", ops)
	st.Policy("npm-writers", []string{"read", "deploy"}, []string{"npm-local"}, alice)
	st.Policy("npm-readers", []string{"read"}, []string{"npm-local", "npm-all"}, alice, carol)
	st.Policy("ext-readers", []string{"read"}, []string{"ext-tarballs", "ext-other"}, alice)
	tokA, tokC := st.Token(alice, scope.Default()), st.Token(carol, scope.Default())
	rep := st.Start(t, testenv.ReplicaOptions{Name: "web-1", DialOverride: map[string]string{
		net.JoinHostPort(extHost, port): net.JoinHostPort("127.0.0.1", port),
	}})
	createRefusesUnknownExternalKeys(t, st, st.Token(ops, scope.Scope{Inherit: true, Admin: true}))

	e := &env{t: t, st: st}
	e.mustPublish(rep, "npm-local", tokA, pkg{Name: "app", Deps: map[string]string{
		"widget": upstream + "widget-1.0.0.tgz", "other": "https://other.example.org/x-1.0.0.tgz", "left-pad": "^1.3.0",
	}})

	const external = "http://quader.test/api/npm/it/npm-all/-/external/ext-tarballs/widget-1.0.0.tgz"
	for _, accept := range []string{"application/json", abbreviatedAccept} {
		a := e.get(rep, "npm-all", "app", tokA, "Accept", accept)
		var doc struct {
			Versions map[string]struct{ Dependencies map[string]string } `json:"versions"`
		}
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &doc) != nil {
			t.Fatalf("%s: %d %.300s", accept, a.Status, a.Body)
		}
		deps := doc.Versions["1.0.0"].Dependencies
		if deps["widget"] != external || deps["other"] != "https://other.example.org/x-1.0.0.tgz" || deps["left-pad"] != "^1.3.0" {
			t.Errorf("%s: dependencies %v", accept, deps)
		}
	}
	// The local member's own document is not rewritten.
	if a := e.get(rep, "npm-local", "app", tokA); !strings.Contains(string(a.Body), upstream+"widget-1.0.0.tgz") {
		t.Errorf("the local repository's document: %d %.300s", a.Status, a.Body)
	}

	path := strings.TrimPrefix(external, "http://quader.test")
	for i := range 2 {
		a := st.Do(rep, http.MethodGet, path, tokA, nil)
		if a.Status != http.StatusOK || !bytes.Equal(a.Body, widget) {
			t.Fatalf("install %d: %d %.200s", i+1, a.Status, a.Body)
		}
	}
	if n := counts.Snapshot().Requests(http.MethodGet, "/dl/widget-1.0.0.tgz"); n != 1 {
		t.Errorf("the upstream saw %d requests for two installs, want 1: the second comes from the remote's cache", n)
	}
	// pnpm resolves a tarball URL with a HEAD first (resolving/tarball-resolver of pnpm 11).
	if a := st.Do(rep, http.MethodHead, path, tokA, nil); a.Status != http.StatusOK {
		t.Errorf("HEAD: %d", a.Status)
	}

	for _, c := range []struct{ what, path, token string }{
		{"a remote the setting does not name", "/api/npm/it/npm-all/-/external/ext-other/widget-1.0.0.tgz", tokA},
		{"a key that names no repository", "/api/npm/it/npm-all/-/external/no-such-remote/widget-1.0.0.tgz", tokA},
		{"the route of a local repository", "/api/npm/it/npm-local/-/external/ext-tarballs/widget-1.0.0.tgz", tokA},
		{"a caller without read on the remote", path, tokC},
	} {
		if a := st.Do(rep, http.MethodGet, c.path, c.token, nil); a.Status != http.StatusNotFound {
			t.Errorf("%s: %d %.200s, want 404", c.what, a.Status, a.Body)
		}
	}
}

// createRefusesUnknownExternalKeys: the management API on the role api refuses a virtual npm repository whose npm.externalDependencies
// names a key of no repository or a repository that is no generic remote, with unknown_reference at each key's pointer, and creates
// it once every key names a generic remote (Q-NPM-112). npm-all above was written around the service, so its stale key stays for the
// serve path.
func createRefusesUnknownExternalKeys(t *testing.T, st *testenv.Stack, admin string) {
	t.Helper()
	api := st.Start(t, testenv.ReplicaOptions{Name: "api-1", Role: "api"})
	create := func(keys ...string) testenv.Answer {
		return st.Do(api, http.MethodPost, "/api/v1/projects/it/repositories", admin, map[string]any{
			"key": "npm-typo", "class": "virtual", "format": "npm", "npm": map[string]any{"externalDependencies": keys},
		})
	}
	a := create("ext-tarballs", "ext-tarbals", "npm-local")
	var problem struct {
		Code   string `json:"code"`
		Errors []struct{ Pointer, Code string }
	}
	if a.Status != http.StatusUnprocessableEntity || json.Unmarshal(a.Body, &problem) != nil {
		t.Fatalf("a create with unknown keys: %d %.300s", a.Status, a.Body)
	}
	if len(problem.Errors) != 2 || problem.Errors[0].Pointer != "/npm/externalDependencies/1" || problem.Errors[1].Pointer != "/npm/externalDependencies/2" ||
		problem.Errors[0].Code != "unknown_reference" || problem.Errors[1].Code != "unknown_reference" {
		t.Errorf("the refusal: %s", a.Body)
	}
	if a := create("ext-tarballs"); a.Status != http.StatusCreated {
		t.Errorf("a create that names a generic remote: %d %.300s", a.Status, a.Body)
	}
}

// genericRemoteConfig is the canonical document of a generic remote repository whose upstream is the folder url.
func genericRemoteConfig(t *testing.T, url string) string {
	t.Helper()
	remote := map[string]any{
		"url": url, "extraHosts": []any{}, "authMode": "none", "username": "", "password": nil,
		"clientCertificate": nil, "headers": []any{}, "forwardAuthOnRedirect": false, "outboundProxy": map[string]any{"mode": "direct"},
		"connectTimeoutMs": 5000, "readTimeoutMs": 15000, "sourceNetwork": nil, "cacheFillAction": "read", "downloadOnProbe": true,
		"cache": map[string]any{
			"storeArtifacts": true, "metadataTtlSeconds": 3600, "metadataRefreshTimeoutSeconds": 10, "notFoundTtlSeconds": 1800,
			"maxStaleSeconds": 0, "unusedRetentionHours": 0,
		},
		"integrity":    map[string]any{"checksumPolicy": "verify-if-available", "blockUnexpectedContentTypes": true, "allowedContentTypes": []any{}},
		"availability": map[string]any{"mode": "online", "failureThreshold": 3, "circuitOpenSeconds": 30},
		"limits":       map[string]any{"maxArtifactBytes": nil, "maxMetadataBytes": nil, "maxConcurrentFetches": 16},
	}
	doc, err := json.Marshal(map[string]any{"remote": remote})
	if err != nil {
		t.Fatal(err)
	}
	return string(doc)
}
