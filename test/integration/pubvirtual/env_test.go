//go:build integration

// Package pubvirtual tests what only the integration stack shows of the virtual class of the pub format (formats/pub.md R-PUB-018,
// R-PUB-019, the virtual's part of R-PUB-020 and R-PUB-022): virtual repositories over two local members and a remote member of the
// counting test upstream test/pubstub. A package of the three members listed with each version from the first member that has it and its
// archive from that member, a caller who may not fill the remote member seeing what it stored, a caller with a pattern on a member seeing
// the rest, the three requests of a publish through the virtual landing in its deploy target and refused without one, a package the first
// member claims served from it alone and the stub never asked, a member whose upstream does not answer leaving a partial listing, an
// endpoint's range over the union, and the advisories of the virtual with the claimed name's withheld. The merge's rule, the retraction,
// the discontinuation, the 304 and the listing's rendering are the unit tests' and the kit's (internal/formats/pub). The stub runs in the
// test process on TLS; the replica reaches it through app.Options.DialOverride. Archives of about a kilobyte, built in the test.
//
// What these tests do not prove, and who does: that dart pub installs and publishes through a virtual repository, which is the
// e2e set pub (test/e2e/pub_test.go).
package pubvirtual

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
	"github.com/guided-traffic/quader/internal/formats/pub/pubtest"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/pubstub"
	"github.com/guided-traffic/quader/test/stubkit"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project = testenv.DefaultProject
	// first and second are the local members, remote the stub's registry after them; all is the virtual repository over the three with
	// first as its deploy target, readOnly the same members without one.
	first    = "pub-first"
	second   = "pub-second"
	remote   = "pub-remote"
	all      = "pub-all"
	readOnly = "pub-ro"
	// down is a remote whose upstream refuses the connection, broken the virtual repository over first and it.
	down   = "pub-down"
	broken = "pub-broken"
	// reg is the stub's registry.
	reg = "hosted"

	// The packages: demo is in every member, claimed is one the first member claims, with a record of its own.
	demo    = "demo_hello"
	claimed = "acme_tools"

	// The endpoint customers exposes a part of the virtual repository (R-EP-018).
	customersHost     = "pub.acme.test"
	customersEndpoint = `{"customers":{"listen":"127.0.0.1:0","base_url":"https://` + customersHost + `","surface":["packages"]}}`
)

// tenv is one installation with one replica, the stub and the tokens of an administrator and of three persons who manage nothing: carol
// reads every repository and may not fill the remote member (its cacheFillAction is deploy), dave reads and deploys to the first member
// and reads the virtual repositories, erin reads what carol does but 1.5.0 of demo in the second member.
type tenv struct {
	t     *testing.T
	st    *testenv.Stack
	stub  *pubstub.Server
	r     *testenv.Replica
	admin string
	carol string
	dave  string
	erin  string
}

// at is the tenv as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *tenv) at(t *testing.T) *tenv {
	c := *e
	c.t = t
	c.st = e.st.For(t)
	return &c
}

// spec is a version of a package; readme tells two archives of one version apart.
func spec(name, v, readme string) pubtest.Spec {
	return pubtest.Spec{Name: name, Version: v, Readme: readme}
}

// stubVersion is a version of the stub with its archive.
func stubVersion(name, v string) pubstub.Version {
	s := spec(name, v, "")
	return pubstub.Version{Version: v, Body: pubtest.Archive(s), Pubspec: json.RawMessage(pubtest.JSON(s))}
}

// newEnv makes the installation. The first member claims acme_* by hand and nothing by itself, so that a package of every member is
// merged; a record of each package is seeded before the replica starts.
func newEnv(t *testing.T) *tenv {
	t.Helper()
	ss, err := stubkit.NewSelfSigned("pubvirtual", pubstub.LoopbackHosts()...)
	if err != nil {
		t.Fatal(err)
	}
	e := &tenv{t: t, stub: pubstub.New()}
	e.stub.SetPackage(reg, pubstub.Package{Name: demo, Versions: []pubstub.Version{
		stubVersion(demo, "1.0.0"), stubVersion(demo, "2.0.0"), stubVersion(demo, "3.0.0"),
	}})
	e.stub.SetPackage(reg, pubstub.Package{Name: claimed, Versions: []pubstub.Version{stubVersion(claimed, "9.9.9")}})
	run, err := e.stub.Start("127.0.0.1:0", ss.ServerConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	ca := testenv.WriteFile(t, t.TempDir(), "stub-ca.pem", string(ss.CAPEM))
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "pubvirtual", Env: []string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(filepath.ToSlash(ca)) + "]",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_API_RATE_LIMITS_ENABLED=false",
		"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off",
	}})
	e.st.Repository(first, "local", "pub", `{"local":{"autoClaim":false}}`)
	e.st.Exec(`INSERT INTO namespace_claims (repo_id, pattern, source, scope) SELECT id, 'acme_*', 'manual', 'members'
		FROM repositories WHERE key = $1`, first)
	e.st.Repository(second, "local", "pub", `{"local":{"autoClaim":false}}`)
	e.st.Repository(remote, "remote", "pub", remoteConfig(t, run.URL(reg), "deploy"))
	e.st.Repository(down, "remote", "pub", remoteConfig(t, "https://127.0.0.1:1/", "read"))
	members := map[string][]string{all: {first, second, remote}, readOnly: {first, second, remote}, broken: {first, down}}
	for _, v := range []string{all, readOnly, broken} {
		e.st.Repository(v, "virtual", "pub", "")
		for i, m := range members[v] {
			e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
				SELECT v.id, $3, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, v, m, i)
		}
	}
	e.st.Exec(`INSERT INTO virtual_deploy_targets (virtual_id, target_id)
		SELECT v.id, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, all, first)
	seedAdvisories(e.st)
	e.persons()
	e.r = e.st.Start(t, testenv.ReplicaOptions{
		Name: "all-1", Role: "all", DialOverride: run.DialOverride(), Endpoints: customersEndpoint,
		Env: []string{"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=online"},
	})
	return e
}

// persons makes the administrator and the three persons with their policies and tokens.
func (e *tenv) persons() {
	ops, carol, dave, erin := e.st.User("ops"), e.st.User("carol"), e.st.User("dave"), e.st.User("erin")
	e.st.Bind("admin", ops)
	e.admin = e.st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	read := []string{"read"}
	e.st.Policy("pub-readers", read, []string{first, second, remote, all, readOnly}, carol)
	e.st.Policy("pub-deployers", []string{"read", "deploy"}, []string{first}, dave)
	e.st.Policy("pub-virtual-readers", read, []string{all, readOnly, broken}, dave)
	e.st.Policy("pub-some-readers", read, []string{first, remote, all}, erin)
	e.st.Policy("pub-part-readers", read, []string{second}, erin)
	e.st.Exec(`INSERT INTO authz_policy_pattern (policy_id, dimension, mode, pattern)
		SELECT id, 'path', 'exclude', '**/1.5.0.tar.gz' FROM authz_policy WHERE name = 'pub-part-readers'`)
	e.carol, e.dave, e.erin = e.st.Token(carol, scope.Default()), e.st.Token(dave, scope.Default()), e.st.Token(erin, scope.Default())
}

// seedAdvisories writes a record of each package, before 2.0.0, of a few hundred bytes each, and marks the data of Pub complete.
func seedAdvisories(st *testenv.Stack) {
	for _, a := range []struct{ id, name string }{{"GHSA-aaaa-aaaa-0801", demo}, {"GHSA-aaaa-aaaa-0802", claimed}} {
		st.Exec(`INSERT INTO vuln_advisory (ecosystem, id, canonical_id, modified, published, withdrawn, kind, aliases, summary, severity, severity_source, record_sha256)
			VALUES ('Pub', $1, $1, '2026-12-01 10:00:00+00', '2026-09-01 12:30:00+00', NULL, 'vulnerability', '{}', $2, 'high', 'advisory', '\x00')`, a.id, a.name+" before 2.0.0")
		st.Exec(`INSERT INTO vuln_affected (ecosystem, advisory_id, ord, name, ranges, versions, every_version)
			VALUES ('Pub', $1, 0, $2, '[{"type":"ECOSYSTEM","events":[{"introduced":"0"},{"fixed":"2.0.0"}]}]'::jsonb, '{}', false)`, a.id, a.name)
	}
	st.Exec(`INSERT INTO vuln_source_state (source, ecosystem, state, data_epoch, synced_at) VALUES ('osv', 'Pub', 'complete', 1, now())
		ON CONFLICT (source, ecosystem) DO UPDATE SET state = 'complete', data_epoch = 1, synced_at = now()`)
}

// remoteConfig is a remote of an upstream whose archives' host is an extra host, filled by a caller who holds the action fill.
func remoteConfig(t *testing.T, upstream, fill string) string {
	t.Helper()
	doc, err := json.Marshal(map[string]any{"remote": map[string]any{
		"url": upstream, "authMode": "none", "username": "", "password": nil,
		"extraHosts":        []any{map[string]any{"pattern": pubstub.ArchiveHost, "sendCredentials": false}},
		"clientCertificate": nil, "headers": []any{}, "forwardAuthOnRedirect": false, "outboundProxy": map[string]any{"mode": "direct"},
		"connectTimeoutMs": 5000, "readTimeoutMs": 15000, "sourceNetwork": nil, "cacheFillAction": fill,
		"cache": map[string]any{
			"storeArtifacts": true, "metadataTtlSeconds": 600, "metadataRefreshTimeoutSeconds": 10, "notFoundTtlSeconds": 600,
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

// at is a path below a repository's URL.
func at(repo, p string) string { return "/api/pub/" + project + "/" + repo + "/" + p }

// get is dart pub's GET of a path below a repository's URL with a token.
func (e *tenv) get(repo, p, token string) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, http.MethodGet, at(repo, p), token, nil, "Accept", pubstub.MediaAPI)
}

// upload is dart pub's POST of an archive to a repository.
func (e *tenv) upload(repo, token string, s pubtest.Spec) testenv.Answer {
	e.t.Helper()
	body, ct := pubtest.Form(pubtest.Archive(s))
	return e.st.Do(e.r, http.MethodPost, at(repo, "api/packages/versions/upload"), token, body, "Content-Type", ct)
}

// onCustomers is a GET to the endpoint customers.
func (e *tenv) onCustomers(token, p, epoch string) testenv.Answer {
	e.t.Helper()
	return e.st.DoAt(e.r.Addr("customers"), customersHost, http.MethodGet, p, token, nil, "Accept", pubstub.MediaAPI, "Quader-Authz-Min-Epoch", epoch)
}

// requests counts the stub's requests of a kind for paths that end in suffix.
func (e *tenv) requests(kind, suffix string) int {
	return e.stub.Counts().Sum(func(en stubkit.Entry) bool { return en.Kind == kind && strings.HasSuffix(en.Path, suffix) })
}

// listing is a listing as dart pub reads it.
type listing struct {
	Name              string  `json:"name"`
	AdvisoriesUpdated *string `json:"advisoriesUpdated"`
	Latest            struct {
		Version string `json:"version"`
	} `json:"latest"`
	Versions []listed `json:"versions"`
}

type listed struct {
	Version       string `json:"version"`
	ArchiveURL    string `json:"archive_url"`
	ArchiveSHA256 string `json:"archive_sha256"`
}

// read reads an answer as a package's listing.
func read(t *testing.T, a testenv.Answer, name string) listing {
	t.Helper()
	var l listing
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &l) != nil || l.Name != name {
		t.Fatalf("the listing of %s: %d %.300s", name, a.Status, a.Body)
	}
	return l
}

// versions are a listing's versions in its order, space-separated.
func (l listing) versions() string {
	vs := make([]string, len(l.Versions))
	for i, v := range l.Versions {
		vs[i] = v.Version
	}
	return strings.Join(vs, " ")
}
