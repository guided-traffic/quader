//go:build integration

// Package rpmvirtual tests the virtual class of the rpm format against the integration stack (formats/rpm.md R-RPM-019 to R-RPM-022):
// a virtual repository over a local member and a remote member that reads the counting tree of test/rpmstub. It shows the roots of both
// members, the merge in the members' order with a local <NEVRA> shadowing the remote's, the member paths, a claim that hides a remote's
// name, the merged advisories and modules, the signature by the virtual repository's own key, the gate, the rebuild after a remote
// member's changed repomd.xml, a reindex that merges the roots again (R-REPO-016), the upload through the deployment target, and the shadowing check over a path of rpm.paths the upstream
// lacks (Q-RPM-70), and the cut an endpoint with rules that does not fill serves, which lists a remote member's package once its cache
// holds it (R-RPM-029, Q-RPM-96), as a reader who may not fill the remote member reads it on the default endpoint (Q-RPM-98). The merge, the relocation and the renderer are the unit tests' (internal/formats/rpm/repodata, build);
// the handlers' probes and refusals the kit's. The replica is the production composition root in the role all, so that its jobs run. Packages of a
// few hundred bytes, the stub's metadata of about 3 KB.
//
// What these tests do not prove, and who does: that dnf and zypper install through a virtual repository, which is the e2e set rpm's
// (package RPM-12); the periodic task rpm-index-refresh, which runs once a minute: its query is EnqueueVirtualsDue, and the test asks a
// remote member's changed repomd.xml, which enqueues the build at once.
package rpmvirtual

import (
	"bytes"
	"context"
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/guided-traffic/quader/internal/auth/scope"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/rpmstub"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const project = testenv.DefaultProject

// The repositories of the installation and the roots they serve.
const (
	rLocal   = "rpm-local"  // the local member and the deployment target; depth 4
	rRemote  = "rpm-remote" // the remote member: the stub, upstreamKeys [a], metadata for a second
	rVirtual = "rpm"        // virtual: rpm-local, rpm-remote; rpm.paths the stub's root and a root it lacks; deploy target rpm-local
	rNoTgt   = "rpm-ro"     // virtual: rpm-remote; no deployment target

	shared  = rpmstub.Root               // the stub's root, which the local member holds as well
	own     = "el10/AppStream/x86_64/os" // a root of the local member alone
	missing = "10/Missing/x86_64/os"     // a root of rpm.paths the stub does not have
	pathsOf = `["` + shared + `","` + missing + `"]`
)

// env is one installation.
type env struct {
	t    *testing.T
	st   *testenv.Stack
	stub *rpmstub.Server
	srv  *httptest.Server
	r    *testenv.Replica

	admin, alice, carol string
}

// at is the env as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *env) at(t *testing.T) *env {
	c := *e
	c.t = t
	c.st = e.st.For(t)
	return &c
}

// newEnv is the installation; settings are further environment variables of its processes.
func newEnv(t *testing.T, settings ...string) *env {
	t.Helper()
	stub, err := rpmstub.New()
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(stub)
	t.Cleanup(srv.Close)
	e := &env{t: t, stub: stub, srv: srv}
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "rpmvirtual", Env: append([]string{
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_PROXY_LOCK_POLL_INTERVAL_MS=50",
		"QUADER_API_RATE_LIMITS_ENABLED=false",
		"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off",
		"QUADER_RPM_INDEX_DELAY=1s",
		"QUADER_JOBS_POLL_INTERVAL=200ms",
	}, settings...)})
	e.st.Repository(rLocal, "local", "rpm", `{"local":{"packageOwnership":"off"},"rpm":{"depth":4}}`)
	e.st.Repository(rRemote, "remote", "rpm", e.remoteDoc())
	// A period of a second: a cut that follows the remote member's cache looks at it again after a second (Q-RPM-99).
	e.virtual(rVirtual, `{"rpm":{"paths":`+pathsOf+`},"virtual":{"mergedMetadataTtlSeconds":1}}`, rLocal, rLocal, rRemote)
	e.virtual(rNoTgt, `{"rpm":{"paths":["`+shared+`"]}}`, "", rRemote)

	ops, alice, carol := e.st.User("ops"), e.st.User("alice"), e.st.User("carol")
	e.st.Bind("admin", ops)
	e.st.Policy("alice-reads", []string{"read"}, []string{rLocal, rRemote, rVirtual}, alice)
	e.st.Policy("alice-deploys", []string{"deploy"}, []string{rLocal}, alice)
	e.st.Policy("carol-reads", []string{"read"}, []string{rLocal, rVirtual}, carol) // no read on the remote member
	e.admin = e.st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	e.alice, e.carol = e.st.Token(alice, scope.Default()), e.st.Token(carol, scope.Default())
	e.r = e.st.Start(t, testenv.ReplicaOptions{Name: "all-1", Role: "all", Endpoints: customersEndpoint})
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("the tail of the replica's log:\n%s", testenv.Tail(e.r.Logs.String(), 40))
		}
	})
	e.primaryKey(rLocal)
	e.primaryKey(rVirtual)
	return e
}

// The endpoint with exposure rules of R-RPM-029: customers, with a listener and a host of its own, which accepts the tokens bound to it
// (R-EP-010) and fills no cache (R-EP-019, the default of a further endpoint).
const (
	customersHost     = "rpm.acme.test"
	customersEndpoint = `{"customers":{"listen":"127.0.0.1:0","base_url":"https://` + customersHost + `","surface":["packages","files"]}}`
)

// customers reads a path below a repository through the endpoint customers, as dnf with the token as the password, with the headers of
// kv.
func (e *env) customers(token, repo, p string, kv ...string) testenv.Answer {
	e.t.Helper()
	url := "http://" + e.r.Addr("customers") + "/api/rpm/" + project + "/" + repo + "/" + p
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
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

// virtual seeds a virtual repository with its members in order and its deployment target ("" for none).
func (e *env) virtual(key, cfg, target string, members ...string) {
	e.t.Helper()
	e.st.Repository(key, "virtual", "rpm", cfg)
	for i, m := range members {
		e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
			SELECT v.id, $2, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $3`, key, i, m)
	}
	if target != "" {
		e.st.Exec(`INSERT INTO virtual_deploy_targets (virtual_id, target_id) SELECT v.id, t.id FROM repositories v, repositories t
			WHERE v.key = $1 AND t.key = $2`, key, target)
	}
}

// remoteDoc is the document of the remote member: the stub's tree with its key a, metadata for a second. A missing file is remembered
// for an hour: the test counts the requests for one across several publishes.
func (e *env) remoteDoc() string {
	return `{"remote":{"url":"` + e.srv.URL + `/","extraHosts":[],"authMode":"none","username":"","password":null,` +
		`"clientCertificate":null,"headers":[],"forwardAuthOnRedirect":false,"outboundProxy":{"mode":"direct"},` +
		`"connectTimeoutMs":5000,"readTimeoutMs":15000,"sourceNetwork":null,"cacheFillAction":"read",` +
		`"cache":{"storeArtifacts":true,"metadataTtlSeconds":1,"metadataRefreshTimeoutSeconds":10,"notFoundTtlSeconds":3600,"maxStaleSeconds":0,"unusedRetentionHours":0},` +
		`"integrity":{"checksumPolicy":"verify-if-available","blockUnexpectedContentTypes":true,"allowedContentTypes":[]},` +
		`"availability":{"mode":"online","failureThreshold":3,"circuitOpenSeconds":30},` +
		`"limits":{"maxArtifactBytes":null,"maxMetadataBytes":null,"maxConcurrentFetches":16}},"rpm":{"upstreamKeys":` +
		strconv.Quote(e.stub.KeyArmored("a")) + `}}`
}

// primaryKey gives a repository its first signing key (the stack seeds repositories by SQL, so the creation hook did not run).
func (e *env) primaryKey(repo string) {
	e.t.Helper()
	keys := "/api/v1/projects/" + project + "/repositories/" + repo + "/signing-keys"
	if a, cut := e.st.DoSetup(e.r, http.MethodPost, keys, e.admin, map[string]any{"generate": true}); !testenv.SetupDone(e.t, a, cut, "signing_key_state") {
		e.t.Fatalf("create the first key of %s: %d %s", repo, a.Status, a.Body)
	}
	if a, cut := e.st.DoSetup(e.r, http.MethodPost, keys+"/promote", e.admin, nil); !testenv.SetupDone(e.t, a, cut, "signing_key_state") {
		e.t.Fatalf("promote the first key of %s: %d %s", repo, a.Status, a.Body)
	}
}

// do sends a request to a path below a repository's URL.
func (e *env) do(method, repo, p, token string, body []byte) testenv.Answer {
	e.t.Helper()
	if body == nil {
		return e.st.Do(e.r, method, "/api/rpm/"+project+"/"+repo+"/"+p, token, nil)
	}
	return e.st.Do(e.r, method, "/api/rpm/"+project+"/"+repo+"/"+p, token, body, "Content-Type", "application/octet-stream")
}

func (e *env) get(repo, p, token string) testenv.Answer {
	e.t.Helper()
	return e.do(http.MethodGet, repo, p, token, nil)
}

// status checks an answer's status, and for a refusal of the format the code its one line of text starts with (R-RPM-014).
func status(t *testing.T, a testenv.Answer, want int, code string) {
	t.Helper()
	if a.Status != want || code != "" && !strings.HasPrefix(string(a.Body), code+": ") {
		t.Fatalf("got %d %.300s, want %d %s", a.Status, a.Body, want, code)
	}
}

// pkg is a test package of a few hundred bytes; summary tells two builds of one <NEVRA> apart.
func pkg(p rpmstub.Package, summary string) []byte {
	return rpmtest.Build(rpmtest.Spec{Name: p.Name, Version: p.Version, Release: p.Release, Arch: p.Arch, Summary: summary})
}

// repomd is a root's repomd.xml as a client reads it.
type repomd struct {
	Data []struct {
		Type     string `xml:"type,attr"`
		Location struct {
			Href string `xml:"href,attr"`
		} `xml:"location"`
	} `xml:"data"`
}

func (m repomd) href(typ string) string {
	for _, d := range m.Data {
		if d.Type == typ {
			return d.Location.Href
		}
	}
	return ""
}

// file reads a file of a virtual repository's root that its repomd.xml names by type, decompressed; nil while the root has no
// generation or the type is not named.
func (e *env) file(repo, root, typ string) []byte {
	e.t.Helper()
	return e.fileBy(func(p string) testenv.Answer { return e.get(repo, p, e.admin) }, root, typ)
}

// fileBy is file, read by get.
func (e *env) fileBy(get func(p string) testenv.Answer, root, typ string) []byte {
	e.t.Helper()
	a := get(root + "/repodata/repomd.xml")
	if a.Status != http.StatusOK {
		return nil
	}
	var m repomd
	if err := xml.Unmarshal(a.Body, &m); err != nil {
		e.t.Fatal(err)
	}
	href := m.href(typ)
	if href == "" {
		return nil
	}
	f := get(root + "/" + href)
	if f.Status != http.StatusOK {
		e.t.Fatalf("%s/%s = %d %s", root, href, f.Status, f.Body)
	}
	zr, err := zstd.NewReader(bytes.NewReader(f.Body))
	if err != nil {
		e.t.Fatal(err)
	}
	defer zr.Close()
	plain, err := io.ReadAll(zr)
	if err != nil {
		e.t.Fatal(err)
	}
	return plain
}

var locationRE = regexp.MustCompile(`<location href="([^"]+)"/>`)

// listed are the hrefs the root's merged primary lists, sorted; nil before its first generation.
func (e *env) listed(repo, root string) []string {
	e.t.Helper()
	return hrefs(e.file(repo, root, "primary"))
}

// hrefs are the hrefs a primary lists, sorted.
func hrefs(primary []byte) []string {
	var out []string
	for _, s := range locationRE.FindAllSubmatch(primary, -1) {
		out = append(out, string(s[1]))
	}
	slices.Sort(out)
	return out
}

// waitListed waits until the root's merged primary lists exactly want, sorted.
func (e *env) waitListed(repo, root string, within time.Duration, want ...string) {
	e.t.Helper()
	slices.Sort(want)
	var got []string
	testenv.WaitFor(e.t, root+" of "+repo+" to list "+strings.Join(want, ", "), within, func() bool {
		got = e.listed(repo, root)
		return slices.Equal(got, want)
	})
}

// certs are the certificates a repository's signing-key.asc serves.
func (e *env) certs(repo string) []openpgp.Certificate {
	e.t.Helper()
	a := e.get(repo, "signing-key.asc", e.admin)
	cs, err := openpgp.ParseCertificates(a.Body, time.Now(), openpgp.DefaultLimits())
	if a.Status != http.StatusOK || err != nil {
		e.t.Fatalf("signing-key.asc of %s = %d: %v", repo, a.Status, err)
	}
	return cs
}

// stubGets is the number of the stub's GETs of a path.
func (e *env) stubGets(p string) int { return e.stub.Counts().Requests(http.MethodGet, "/"+p) }
