//go:build integration

// Package conanvirtual tests what only the integration stack shows of the virtual class of the Conan format (formats/conan.md
// R-CONAN-021, R-CONAN-022, R-CONAN-024): a virtual repository over a local member and a remote member over the counting upstream of
// test/conanstub, its answers merged from both, a name the local member claims served from it alone and never asked of the upstream, a
// file fetched through the remote member, the merged search, an upload in Conan's order landing in the deploy target and listed by the
// next answer, a delete reaching the deploy target and nothing else, and a virtual repository without a deploy target refusing both.
// A deployer without manage is refused the first upload of a name the remote member serves. The merge's rules, a restricted caller's merge, a held revision, a member left out and the probe's routes are the unit tests' and the
// kit's (internal/formats/conan). The stub runs in the test process on TLS as center.conan.localhost; the replica reaches it through
// app.Options.DialOverride. Recipes of one header and binaries of one file, each file below a kilobyte, built in the test.
package conanvirtual

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/internal/formats/conan/conantest"
	"github.com/guided-traffic/quader/test/conanstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project = testenv.DefaultProject
	// local is the virtual's first member and its deploy target, remote the member over the stub's registry hub, all the virtual over
	// the two, readOnly a virtual over the same members without a deploy target.
	local    = "conan-local"
	remote   = "conan-remote"
	all      = "conan-all"
	readOnly = "conan-read-only"
)

// env is one installation with one replica, the stub and a token that may read every repository and deploy and delete through the
// virtual, and holds manage of the local member.
type env struct {
	t     *testing.T
	st    *testenv.Stack
	stub  *conanstub.Server
	r     *testenv.Replica
	alice string
	// bob may read every repository and deploy through the virtual, and holds no manage: a name a remote member serves is not his to take.
	bob string
}

// at is the env as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *env) at(t *testing.T) *env {
	c := *e
	c.t, c.st = t, e.st.For(t)
	return &c
}

// newEnv makes the installation. The local member claims acme-* by hand, so that a name of it is kept from the remote member.
func newEnv(t *testing.T) *env {
	t.Helper()
	ss, err := stubkit.NewSelfSigned("conanvirtual", conanstub.Host, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, stub: conanstub.New()}
	run, err := e.stub.Start("127.0.0.1:0", ss.ServerConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	ca := testenv.WriteFile(t, t.TempDir(), "stub-ca.pem", string(ss.CAPEM))
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "conanvirtual", Env: []string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(filepath.ToSlash(ca)) + "]",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_API_RATE_LIMITS_ENABLED=false",
		"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off", "QUADER_MALWARE_ENABLED=false",
	}})
	e.st.Repository(local, "local", "conan", `{"local":{"autoClaim":false}}`)
	e.st.Exec(`INSERT INTO namespace_claims (repo_id, pattern, source, scope) SELECT id, 'acme-*', 'manual', 'members'
		FROM repositories WHERE key = $1`, local)
	e.st.Repository(remote, "remote", "conan", remoteConfig(t, run.URL("hub")))
	for _, v := range []string{all, readOnly} {
		e.st.Repository(v, "virtual", "conan", "")
		for i, m := range []string{local, remote} {
			e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
				SELECT v.id, $3, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, v, m, i)
		}
	}
	e.st.Exec(`INSERT INTO virtual_deploy_targets (virtual_id, target_id)
		SELECT v.id, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, all, local)
	alice := e.st.User("alice")
	e.st.Policy("conan-virtual-maintainers", []string{"read", "deploy", "delete", "manage"}, []string{local, remote, all, readOnly}, alice)
	e.alice = e.st.Token(alice, scope.Scope{Inherit: true})
	bob := e.st.User("bob")
	e.st.Policy("conan-virtual-deployers", []string{"read", "deploy"}, []string{local, remote, all}, bob)
	e.bob = e.st.Token(bob, scope.Scope{Inherit: true})
	e.r = e.st.Start(t, testenv.ReplicaOptions{Name: "all-1", Role: "all", DialOverride: run.DialOverride()})
	return e
}

// remoteConfig is a remote over an upstream with the format's periods.
func remoteConfig(t *testing.T, url string) string {
	t.Helper()
	doc, err := json.Marshal(map[string]any{"remote": map[string]any{
		"url": url, "authMode": "none", "username": "", "password": nil,
		"clientCertificate": nil, "headers": []any{}, "forwardAuthOnRedirect": false, "outboundProxy": map[string]any{"mode": "direct"},
		"connectTimeoutMs": 5000, "readTimeoutMs": 15000, "sourceNetwork": nil, "cacheFillAction": "read",
		"cache": map[string]any{
			"storeArtifacts": true, "metadataTtlSeconds": 300, "metadataRefreshTimeoutSeconds": 10, "notFoundTtlSeconds": 300,
			"maxStaleSeconds": 0, "unusedRetentionHours": 0,
		},
		"integrity":    map[string]any{"checksumPolicy": "verify-if-available", "blockUnexpectedContentTypes": true, "allowedContentTypes": []any{}},
		"availability": map[string]any{"mode": "online", "failureThreshold": 100, "circuitOpenSeconds": 30},
		"limits":       map[string]any{"maxArtifactBytes": nil, "maxMetadataBytes": nil, "maxConcurrentFetches": 16},
		"extraHosts":   []any{},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return string(doc)
}

// send is conan's request of a path below a repository's URL.
func (e *env) send(method, repo, p string, body []byte, hdr ...string) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, method, "/api/conan/"+project+"/"+repo+"/"+p, e.alice, body, hdr...)
}

// get is conan's GET of a path below a repository's URL.
func (e *env) get(repo, p string) testenv.Answer {
	e.t.Helper()
	return e.send(http.MethodGet, repo, p, nil)
}

// want checks an answer's status and body.
func (e *env) want(repo, p string, status int, body string) {
	e.t.Helper()
	if a := e.get(repo, p); a.Status != status || string(a.Body) != body {
		e.t.Errorf("%s %s: %d %.400s\nwant %d %.400s", repo, p, a.Status, a.Body, status, body)
	}
}

// refused checks a refusal as conan prints it: the status and one line that begins with the code.
func (e *env) refused(a testenv.Answer, status int, code string) {
	e.t.Helper()
	if a.Status != status || !strings.HasPrefix(string(a.Body), code+": ") {
		e.t.Errorf("%d %.400s, want %d %s", a.Status, a.Body, status, code)
	}
}

// put uploads one file of a revision to a repository as conan does, with its SHA-1.
func (e *env) put(repo string, r conantest.Revision, f conantest.File) testenv.Answer {
	e.t.Helper()
	return e.send(http.MethodPut, repo, r.Path(f.Name), f.Data, "Content-Type", "application/octet-stream", "X-Checksum-Sha1", f.SHA1())
}

// upload uploads the files of a revision in Conan's order through a repository and fails the test unless each is taken.
func (e *env) upload(repo string, r conantest.Revision) {
	e.t.Helper()
	for _, f := range r.Files {
		if a := e.put(repo, r, f); a.Status != http.StatusCreated {
			e.t.Fatalf("upload of %s through %s: %d %s", f.Name, repo, a.Status, a.Body)
		}
	}
}

// asked is the number of the stub's requests for a path below the registry hub.
func (e *env) asked(p string) int { return e.stub.Counts().Requests(http.MethodGet, "/hub/"+p) }

// revisions is the number of a repository's complete revisions of a name.
func (e *env) revisions(repo, name string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM conan_revisions c JOIN repositories r ON r.id = c.repo_id
		WHERE r.key = $1 AND c.name = $2 AND c.state = 'complete'`, repo, name)
}
