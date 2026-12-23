//go:build integration

// Package composervirtual tests what only the integration stack shows of the virtual class of the Composer format (formats/composer.md
// R-COMPOSER-019, R-COMPOSER-020, the virtual's part of R-COMPOSER-021 and R-COMPOSER-022): a virtual repository over two local members and
// a remote member of the counting test upstream test/composerstub. A package of the three members listed with each version from the first
// member that has it and its archive from that member, a caller who may not fill the remote member seeing what it stored, a package the
// first local member claims served from it alone and the stub never asked, an upload through the virtual repository landing in its deploy
// target and refused without one, the root document's filter lists and advisories, and the advisories answered by the virtual repository
// with the name its member claims withheld. The merge's rule, the restricted member, the member left out, the entry left out and the
// document's addresses over fakes are the unit tests' and the kit's (internal/formats/composer). The stub runs in the test process on TLS;
// the replica reaches it through app.Options.DialOverride. Archives of one file and a few hundred bytes, built in the test.
//
// What these tests do not prove, and who does: that composer installs through a virtual repository, which is package COMPOSER-10's e2e set.
package composervirtual

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/internal/formats/composer/composertest"
	"github.com/guided-traffic/quader/internal/formats/composer/minify"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/test/composerstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project = testenv.DefaultProject
	// first and second are the local members, remote the stub's registry after them; all is the virtual repository over the three with
	// first as its deploy target and the advisories on, readOnly the same members without one.
	first    = "composer-first"
	second   = "composer-second"
	remote   = "composer-remote"
	all      = "composer-all"
	readOnly = "composer-ro"
	// reg is the stub's registry, which announces the malware list.
	reg = "packagist"
)

// tenv is one installation with one replica, the stub, an administrator's token, carol's, who reads every repository and may not fill
// the remote member (its cacheFillAction is deploy), and dave's, who reads and deploys to the first member and reads the virtual
// repositories, and manages none.
type tenv struct {
	t     *testing.T
	st    *testenv.Stack
	stub  *composerstub.Server
	r     *testenv.Replica
	admin string
	carol string
	dave  string
}

// at is the tenv as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *tenv) at(t *testing.T) *tenv {
	c := *e
	c.t = t
	c.st = e.st.For(t)
	return &c
}

// version is a version of the stub with its archive, a zip of one composer.json of a few hundred bytes.
func version(name, v string) composerstub.Version {
	return composerstub.Version{Name: name, Version: v, Body: composertest.Archive(composertest.Spec{Name: name, Version: v})}
}

// newEnv makes the installation. The first member claims acme/* by hand and nothing by itself, so that a package of every member is
// merged; the stub serves the packages of the cases; two advisory records of Packagist are seeded before the replica starts.
func newEnv(t *testing.T) *tenv {
	t.Helper()
	ss, err := stubkit.NewSelfSigned("composervirtual", composerstub.LoopbackHosts()...)
	if err != nil {
		t.Fatal(err)
	}
	e := &tenv{t: t, stub: composerstub.New()}
	e.stub.SetRegistry(reg, composerstub.Registry{Lists: true})
	e.stub.SetPackage(reg, "demo/hello", version("demo/hello", "3.0.0"), version("demo/hello", "2.0.0"), version("demo/hello", "1.0.0"))
	e.stub.SetPackage(reg, "acme/tools", version("acme/tools", "9.9.9"))
	run, err := e.stub.Start("127.0.0.1:0", ss.ServerConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	ca := testenv.WriteFile(t, t.TempDir(), "stub-ca.pem", string(ss.CAPEM))
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "composervirtual", Env: []string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(filepath.ToSlash(ca)) + "]",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_API_RATE_LIMITS_ENABLED=false",
		"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off",
	}})
	e.st.Repository(first, "local", "composer", `{"local":{"autoClaim":false}}`)
	e.st.Exec(`INSERT INTO namespace_claims (repo_id, pattern, source, scope) SELECT id, 'acme/*', 'manual', 'members'
		FROM repositories WHERE key = $1`, first)
	e.st.Repository(second, "local", "composer", `{"local":{"autoClaim":false}}`)
	e.st.Repository(remote, "remote", "composer", remoteConfig(t, run))
	e.st.Repository(all, "virtual", "composer", `{"composer":{"securityAdvisories":"local"}}`)
	e.st.Repository(readOnly, "virtual", "composer", "")
	for _, v := range []string{all, readOnly} {
		for i, m := range []string{first, second, remote} {
			e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
				SELECT v.id, $3, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, v, m, i)
		}
	}
	e.st.Exec(`INSERT INTO virtual_deploy_targets (virtual_id, target_id)
		SELECT v.id, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, all, first)
	seedAdvisories(e.st)
	ops, carol, dave := e.st.User("ops"), e.st.User("carol"), e.st.User("dave")
	e.st.Bind("admin", ops)
	e.admin = e.st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	e.st.Policy("composer-readers", []string{"read"}, []string{first, second, remote, all, readOnly}, carol)
	e.carol = e.st.Token(carol, scope.Default())
	e.st.Policy("composer-deployers", []string{"read", "deploy"}, []string{first}, dave)
	e.st.Policy("composer-virtual-readers", []string{"read"}, []string{all, readOnly}, dave)
	e.dave = e.st.Token(dave, scope.Default())
	e.r = e.st.Start(t, testenv.ReplicaOptions{Name: "all-1", Role: "all", DialOverride: run.DialOverride()})
	return e
}

// seedAdvisories writes a record of a public package and one of a name the first member claims, of a few hundred bytes each, and marks
// the data of Packagist complete.
func seedAdvisories(st *testenv.Stack) {
	for _, a := range []struct{ id, name string }{{"GHSA-aaaa-aaaa-0801", "demo/hello"}, {"GHSA-aaaa-aaaa-0802", "acme/tools"}} {
		st.Exec(`INSERT INTO vuln_advisory (ecosystem, id, canonical_id, modified, published, withdrawn, kind, aliases, summary, severity, severity_source, record_sha256)
			VALUES ('Packagist', $1, $1, now(), '2026-09-01 12:30:00+00', NULL, 'vulnerability', '{}', $2, 'high', 'advisory', '\x00')`, a.id, a.name+" before 2.0.0")
		st.Exec(`INSERT INTO vuln_affected (ecosystem, advisory_id, ord, name, ranges, versions, every_version)
			VALUES ('Packagist', $1, 0, $2, '[{"type":"ECOSYSTEM","events":[{"introduced":"0"},{"fixed":"2.0.0"}]}]'::jsonb, '{}', false)`, a.id, a.name)
	}
	st.Exec(`INSERT INTO vuln_source_state (source, ecosystem, state, data_epoch, synced_at) VALUES ('osv', 'Packagist', 'complete', 1, now())
		ON CONFLICT (source, ecosystem) DO UPDATE SET state = 'complete', data_epoch = 1, synced_at = now()`)
}

// remoteConfig is a remote of the stub's registry whose archives' hosts are extra hosts, filled only by a caller who may deploy.
func remoteConfig(t *testing.T, run *composerstub.Running) string {
	t.Helper()
	doc, err := json.Marshal(map[string]any{"remote": map[string]any{
		"url": run.URL(reg), "authMode": "none", "username": "", "password": nil,
		"extraHosts": []any{
			map[string]any{"pattern": composerstub.APIHost, "sendCredentials": false},
			map[string]any{"pattern": composerstub.FilesHost, "sendCredentials": false},
		},
		"clientCertificate": nil, "headers": []any{}, "forwardAuthOnRedirect": false, "outboundProxy": map[string]any{"mode": "direct"},
		"connectTimeoutMs": 5000, "readTimeoutMs": 15000, "sourceNetwork": nil, "cacheFillAction": "deploy",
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

// at is a path below a repository's URL; do a client's request there with a token as Bearer.
func at(repo, p string) string { return "/api/composer/" + project + "/" + repo + "/" + p }

func (e *tenv) do(method, repo, p, token string, body []byte, hdr ...string) testenv.Answer {
	e.t.Helper()
	var b any
	if body != nil {
		b = body
	}
	return e.st.Do(e.r, method, at(repo, p), token, b, hdr...)
}

// requests counts the stub's requests of a kind for paths that end in suffix.
func (e *tenv) requests(kind, suffix string) int {
	return e.stub.Counts().Sum(func(en stubkit.Entry) bool { return en.Kind == kind && strings.HasSuffix(en.Path, suffix) })
}

// dist is a version's dist as the tests read it.
type dist struct {
	URL    string `json:"url"`
	Shasum string `json:"shasum"`
}

// document reads an answer as a package's document: each version's dist, and its top-level members.
func document(t *testing.T, a testenv.Answer, name string) (map[string]dist, map[string]json.RawMessage) {
	t.Helper()
	if a.Status != http.StatusOK {
		t.Fatalf("the document of %s: %d %.300s", name, a.Status, a.Body)
	}
	var top map[string]json.RawMessage
	var packages map[string]json.RawMessage
	if err := json.Unmarshal(a.Body, &top); err != nil || json.Unmarshal(top["packages"], &packages) != nil {
		t.Fatalf("the document of %s: %v %.300s", name, err, a.Body)
	}
	out := map[string]dist{}
	err := minify.ReadList(json.NewDecoder(bytes.NewReader(packages[name])), string(top["minified"]) == `"composer/2.0"`,
		minify.Bounds{Versions: 1000, EntryBytes: 1 << 20, Members: 1_000_000, Bytes: 64 << 20, Limits: untrusted.DefaultLimits()}, func(me minify.Entry) error {
			var en struct {
				Version string `json:"version"`
				Dist    dist   `json:"dist"`
			}
			if err := json.Unmarshal(me.AppendJSON(nil), &en); err != nil {
				return err
			}
			out[en.Version] = en.Dist
			return nil
		})
	if err != nil {
		t.Fatalf("the list of %s: %v", name, err)
	}
	return out, top
}

// versions are a document's versions, sorted, space-separated.
func versions(doc map[string]dist) string {
	var vs []string
	for v := range doc {
		vs = append(vs, v)
	}
	slices.Sort(vs)
	return strings.Join(vs, " ")
}
