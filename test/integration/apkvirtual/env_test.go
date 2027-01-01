//go:build integration

// Package apkvirtual tests what only the integration stack shows of the virtual class of the apk format (formats/alpine.md R-APK-018,
// R-APK-019): a virtual repository over a local member and a remote of the counting tree of test/apkstub merges both indexes of a
// directory, signs them with its own key, lists a name and version once from the first member, keeps a claimed name of the local member
// from the remote, serves a package from the member whose entry won, and an upload through it reaches the deploy target. Which member
// wins in which file, what a part lets in and the byte-for-byte signing are the unit tests' (internal/formats/apk, merge_test.go). On an
// endpoint with exposure rules that does not fill, the merge lists what the rules expose and, of the remote, what it stored (R-APK-025). A second
// replica gives a merge the date the first gave it. The stub runs in the test process on plain HTTP; packages of about 600 bytes, indexes of under 1 KiB, two RSA keys of 2048 bits imported.
//
// What these tests do not prove, and who does: that apk installs through a virtual repository, which is the e2e set apk's (APK-10).
package apkvirtual

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/test/apkstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project = testenv.DefaultProject
	local   = "apk-local"
	remote  = "apk-remote"
	virtual = "apk-virtual"
)

// env is one installation with one replica: the local member, the remote of the stub's tree and the virtual repository over both, the
// local first and its deploy target. The local member claims libbar by hand and nothing by itself, so that libfoo is merged from both.
// carol reads the three repositories; ops administers the instance and publishes.
type env struct {
	t     *testing.T
	st    *testenv.Stack
	stub  *apkstub.Server
	r     *testenv.Replica
	admin string
	carol string
	// packages is a token of carol's that names the packages libfoo and tool alone.
	packages string
	// perMember is one whose grants differ: mine in the local member and through the virtual repository, libfoo in the remote alone.
	perMember string
	// virtualAlone is one that reads the virtual repository and neither member.
	virtualAlone string
	// publisher is a token of dave, who may read and deploy at the local member and manages nothing.
	publisher string
	// keeper is a token of erin, who may read, deploy and delete at the local member and manages nothing.
	keeper string
	// localKey and virtualKey are the members' and the virtual repository's signing keys, imported.
	localKey, virtualKey *rsa.PrivateKey
}

// newEnv is the installation; settings are further environment variables of its processes.
func newEnv(t *testing.T, settings ...string) *env {
	t.Helper()
	stub, err := apkstub.New()
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(stub)
	t.Cleanup(srv.Close)
	e := &env{t: t, stub: stub}
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "apkvirtual", Env: append([]string{
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_API_RATE_LIMITS_ENABLED=false",
		"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off",
	}, settings...)})
	e.st.Repository(local, "local", "apk", `{"local":{"autoClaim":false}}`)
	e.st.Exec(`INSERT INTO namespace_claims (repo_id, pattern, source, scope) SELECT id, 'libbar', 'manual', 'members'
		FROM repositories WHERE key = $1`, local)
	e.st.Repository(remote, "remote", "apk", remoteConfig(t, srv.URL+"/", stub.KeyPEM("a")))
	e.st.Repository(virtual, "virtual", "apk", "")
	for i, m := range []string{local, remote} {
		e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
			SELECT v.id, $3, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, virtual, m, i)
	}
	e.st.Exec(`INSERT INTO virtual_deploy_targets (virtual_id, target_id)
		SELECT v.id, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, virtual, local)
	ops, carol := e.st.User("ops"), e.st.User("carol")
	e.st.Bind("admin", ops)
	e.admin = e.st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	e.st.Policy("apk-readers", []string{"read"}, []string{local, remote, virtual}, carol)
	e.carol = e.st.Token(carol, scope.Default())
	e.packages = e.st.Token(carol, scope.Scope{Repositories: []scope.Grant{{
		Repositories: []string{project + "/" + local, project + "/" + remote, project + "/" + virtual},
		Packages:     scope.Patterns{Include: []string{"libfoo", "tool"}}, Actions: []string{"read"},
	}}})
	of := func(repo, pkg string) scope.Grant {
		return scope.Grant{Repositories: []string{project + "/" + repo}, Packages: scope.Patterns{Include: []string{pkg}}, Actions: []string{"read"}}
	}
	e.perMember = e.st.Token(carol, scope.Scope{Repositories: []scope.Grant{of(local, "mine"), of(virtual, "mine"), of(remote, "libfoo")}})
	e.virtualAlone = e.st.Token(carol, scope.Scope{Repositories: []scope.Grant{{Repositories: []string{project + "/" + virtual}, Actions: []string{"read"}}}})
	dave := e.st.User("dave")
	e.st.Policy("apk-publishes", []string{"read", "deploy"}, []string{local}, dave)
	e.publisher = e.st.Token(dave, scope.Default())
	erin := e.st.User("erin")
	e.st.Policy("apk-keeps", []string{"read", "deploy", "delete"}, []string{local}, erin)
	e.keeper = e.st.Token(erin, scope.Default())
	e.r = e.st.Start(t, testenv.ReplicaOptions{Name: "all-1", Role: "all", Endpoints: customersEndpoint})
	e.localKey, e.virtualKey = e.importKey(local), e.importKey(virtual)
	return e
}

// The endpoint with exposure rules of R-APK-025: customers, with a listener and a host of its own, which accepts the tokens bound to it
// (R-EP-010) and fills no cache (R-EP-019).
const (
	customersHost     = "apk.acme.test"
	customersEndpoint = `{"customers":{"listen":"127.0.0.1:0","base_url":"https://` + customersHost + `","surface":["packages"]}}`
)

// customers reads a path below a repository through the endpoint customers, as apk with the token in .netrc, with the headers of kv.
func (e *env) customers(token, repo, p string, kv ...string) testenv.Answer {
	e.t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://"+e.r.Addr("customers")+"/api/apk/"+project+"/"+repo+"/"+p, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	req.Host = customersHost
	req.SetBasicAuth("ci", token)
	for i := 0; i+1 < len(kv); i += 2 {
		req.Header.Set(kv[i], kv[i+1])
	}
	res, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return testenv.Answer{Status: res.StatusCode, Header: res.Header, Body: b}
}

// at is the view of e for a subtest: its helpers report against t.
func (e *env) at(t *testing.T) *env {
	c := *e
	c.t = t
	c.st = e.st.For(t)
	return &c
}

// remoteConfig is a remote of the stub's tree that trusts the stub's key a and is filled by any reader.
func remoteConfig(t *testing.T, url, keys string) string {
	t.Helper()
	doc, err := json.Marshal(map[string]any{
		"remote": map[string]any{
			"url": url, "extraHosts": []any{}, "authMode": "none", "username": "", "password": nil,
			"clientCertificate": nil, "headers": []any{}, "forwardAuthOnRedirect": false, "outboundProxy": map[string]any{"mode": "direct"},
			"connectTimeoutMs": 5000, "readTimeoutMs": 15000, "sourceNetwork": nil, "cacheFillAction": "read",
			"cache": map[string]any{
				"storeArtifacts": true, "metadataTtlSeconds": 600, "metadataRefreshTimeoutSeconds": 10, "notFoundTtlSeconds": 300,
				"maxStaleSeconds": 0, "unusedRetentionHours": 0,
			},
			"integrity":    map[string]any{"checksumPolicy": "verify-if-available", "blockUnexpectedContentTypes": true, "allowedContentTypes": []any{}},
			"availability": map[string]any{"mode": "online", "failureThreshold": 3, "circuitOpenSeconds": 30},
			"limits":       map[string]any{"maxArtifactBytes": nil, "maxMetadataBytes": nil, "maxConcurrentFetches": 16},
		},
		"apk": map[string]any{"upstreamKeys": keys},
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(doc)
}

// importKey gives a repository its first signing key: a 2048-bit key made here and imported, which is cheaper than the 4096-bit key the
// custody generates. The stack seeds the repositories by SQL, so the creation hook that generates one did not run.
func (e *env) importKey(repo string) *rsa.PrivateKey {
	e.t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		e.t.Fatal(err)
	}
	private := string(pem.EncodeToMemory(&pem.Block{Type: "RSA " + "PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(k)}))
	keys := "/api/v1/projects/" + project + "/repositories/" + repo + "/signing-keys"
	if a, cut := e.st.DoSetup(e.r, http.MethodPost, keys, e.admin, map[string]any{"privateKey": private}); !testenv.SetupDone(e.t, a, cut, "signing_key_state") {
		e.t.Fatalf("import the key of %s: %d %s", repo, a.Status, a.Body)
	}
	if a, cut := e.st.DoSetup(e.r, http.MethodPost, keys+"/promote", e.admin, nil); !testenv.SetupDone(e.t, a, cut, "signing_key_state") {
		e.t.Fatalf("promote the key of %s: %d %s", repo, a.Status, a.Body)
	}
	return k
}

// get is carol's GET of a path below a repository's URL.
func (e *env) get(repo, p string, hdr ...string) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, http.MethodGet, "/api/apk/"+project+"/"+repo+"/"+p, e.carol, nil, hdr...)
}

// put publishes a package through a repository's URL as the administrator, as `curl -T` does.
func (e *env) put(repo, p string, body []byte) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, http.MethodPut, "/api/apk/"+project+"/"+repo+"/"+p, e.admin, body, "Content-Type", "application/octet-stream")
}

// waitDir waits until the local member published the directory's current change. A read the handler's bound cut is asked again.
func (e *env) waitDir(dir string) {
	e.t.Helper()
	seq := e.st.Number(`SELECT COALESCE(max(d.change_seq), 0) FROM apk_index_dirs d JOIN repositories r ON r.id = d.repo_id
		WHERE r.key = $1 AND d.dir = $2`, local, dir)
	path := "/api/v1/projects/" + project + "/repositories/" + local + "/index?waitFor=" + dir + ":" + strconv.FormatInt(seq, 10)
	for range 20 {
		a, _ := e.st.DoSetup(e.r, http.MethodGet, path, e.admin, nil)
		var body struct {
			Units []struct {
				Unit         string `json:"unit"`
				PublishedSeq int64  `json:"publishedSeq"`
				State        string `json:"state"`
			}
		}
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &body) != nil {
			e.t.Fatalf("index state = %d %s", a.Status, a.Body)
		}
		for _, u := range body.Units {
			if u.Unit == dir && u.PublishedSeq >= seq {
				return
			}
			if u.Unit == dir && u.State == "failed" {
				e.t.Fatalf("%s failed: %+v", dir, u)
			}
		}
	}
	e.t.Fatalf("%s did not publish change %d", dir, seq)
}
