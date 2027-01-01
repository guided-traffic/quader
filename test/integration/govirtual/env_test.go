//go:build integration

// Package govirtual tests what only the integration stack shows of the virtual class of the Go format (formats/go.md R-GO-014 to
// R-GO-016): a virtual repository over a local member and a remote member of the counting test upstream test/gostub, whose checksum
// database is the stub's test database. A module in both members listed from both, a module the local member claims listed from it alone
// with the stub's higher version hidden and never asked, a module without a release listed empty and its @latest from the remote member,
// @latest and a version's .info from the first member that has it, a caller who may not fill the remote seeing what it stored, a publish
// through the virtual repository landing in its deploy target and refused without one, the shadowing check of a first publish to the
// local member (R-GO-013, R-REPO-048), the checksum database relayed through the remote member with the local member's modules kept from
// it, and a copy of a version no database verified, which says so and which the same copy by an owner mends once the relayed database has
// (Q-GO-16940, Q-GO-23370 to Q-GO-23372). The merge's rule, the
// claims' decision and the fallback of @latest are the unit tests' and the kit's (internal/formats/go). The stub runs in the test process
// on TLS; the replica reaches it through app.Options.DialOverride. Modules of one file, zips of about 200 bytes.
//
// What these tests do not prove, and who does: that the go command reads a virtual repository and verifies through its relay, which is
// the e2e set go's (R-GO-017, R-GO-023).
package govirtual

import (
	"crypto/rand"
	"encoding/json"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/mod/sumdb/note"

	"github.com/guided-traffic/quader/internal/auth/scope"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/test/gostub"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project = testenv.DefaultProject
	// local and remote are the members; all is the virtual repository over both with local as its deploy target, readOnly the same
	// members without one.
	local    = "go-local"
	remote   = "go-remote"
	all      = "go-all"
	readOnly = "go-ro"
	// kept and release are local repositories at their defaults, so with local.autoClaim on; keptAll is a virtual repository over both and
	// the remote member.
	kept    = "go-kept"
	release = "go-release"
	keptAll = "go-kept-all"
	// late is a remote of the stub without a checksum database, which a test sets later.
	late = "go-late"
	// second is a remote of a second stub, whose database has the first one's name and a key of its own.
	second = "go-second"
	// lib is the local member's module, which it claims by a pattern of its prefix; the stub serves a version v9.9.9 of the same path.
	lib = "gostub.example/acme/lib"
	// untagged is a module of the stub without a release: its list is empty, its one pseudo-version only @latest names.
	untagged = "gostub.example/pub/untagged"
	pseudo   = "v0.0.0-20261201100000-0123456789ab"
	// checkedLate is a module of both stubs' databases that only late and second serve here.
	checkedLate = "gostub.example/pub/checked-late"
	// toolchain is the module of the Go toolchains, of which the stub serves two versions.
	toolchain                       = "golang.org/toolchain"
	toolchainCopied, toolchainOther = "v0.0.1-go1.27.4.linux-amd64", "v0.0.1-go1.27.3.linux-amd64"
)

// tenv is one installation with one replica, the stub with its checksum database, an administrator's token, carol's, who reads every
// repository and may not fill the remote (its cacheFillAction is deploy), and dave's, who reads and deploys to the local member, may not
// manage it and reads late and second, and erin's, who reads the virtual repository and reads and fills its remote member and may not read the local one.
type tenv struct {
	t     *testing.T
	st    *testenv.Stack
	stub  *gostub.Server
	r     *testenv.Replica
	admin string
	carol string
	dave  string
	erin  string
	// database is the stub's checksum database in the form of GOSUMDB.
	database string
}

// at is the tenv as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *tenv) at(t *testing.T) *tenv {
	if e == nil {
		return nil
	}
	c := *e
	c.t = t
	c.st = e.st.For(t)
	return &c
}

// newEnv makes the installation. Its one replica starts after the members joined; the local member holds nothing yet: the test publishes
// through the virtual repository.
func newEnv(t *testing.T) *tenv {
	t.Helper()
	ss, err := stubkit.NewSelfSigned("govirtual", gostub.LoopbackHosts()...)
	if err != nil {
		t.Fatal(err)
	}
	e := &tenv{t: t, stub: gostub.New()}
	e.stub.Set(gostub.Corpus()...)
	e.stub.Set(gostub.Module{Path: lib, Versions: []gostub.Version{{Version: "v9.9.9"}}},
		gostub.Module{Path: untagged, Versions: []gostub.Version{{Version: pseudo, Unlisted: true}}},
		gostub.Module{Path: checkedLate, Versions: []gostub.Version{{Version: "v1.0.0"}}},
		gostub.Module{Path: toolchain, Versions: []gostub.Version{{Version: toolchainOther}, {Version: toolchainCopied}}})
	skey, vkey, err := note.GenerateKey(rand.Reader, gostub.SumHost)
	if err != nil {
		t.Fatal(err)
	}
	e.stub.EnableSumDB(skey)
	run, err := e.stub.Start("127.0.0.1:0", ss.ServerConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	other := gostub.New()
	other.Set(gostub.Module{Path: checkedLate, Versions: []gostub.Version{{Version: "v1.0.0"}}})
	otherKey, err := other.GenerateSumDB(gostub.SumHost)
	if err != nil {
		t.Fatal(err)
	}
	otherRun, err := other.Start("127.0.0.1:0", ss.ServerConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = otherRun.Close() })
	ca := testenv.WriteFile(t, t.TempDir(), "stub-ca.pem", string(ss.CAPEM))
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "govirtual", Env: []string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(filepath.ToSlash(ca)) + "]",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_API_RATE_LIMITS_ENABLED=false",
	}})
	// The local member asks who owns a module, as one made through the API does. It claims no path by itself, so that Hello is merged from
	// both members; it claims its organization's prefix by hand (R-REPO-023, H-3383).
	e.st.Repository(local, "local", "go", `{"local":{"autoClaim":false,"packageOwnership":"enforce"}}`)
	e.st.Exec(`INSERT INTO namespace_claims (repo_id, pattern, source, scope) SELECT id, 'gostub.example/acme/**', 'manual', 'members'
		FROM repositories WHERE key = $1`, local)
	e.st.Repository(remote, "remote", "go", remoteConfig(t, run.URL(), vkey+" "+run.SumURL()))
	e.st.Repository(late, "remote", "go", remoteConfig(t, run.URL(), ""))
	e.st.Repository(second, "remote", "go", remoteConfig(t, otherRun.URL(), otherKey+" "+otherRun.SumURL()))
	e.database = vkey + " " + run.SumURL()
	ops, carol, dave, erin := e.st.User("ops"), e.st.User("carol"), e.st.User("dave"), e.st.User("erin")
	e.st.Bind("admin", ops)
	e.admin = e.st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	for _, l := range []string{kept, release} {
		e.st.Repository(l, "local", "go", "")
	}
	for _, v := range []struct {
		key     string
		members []string
	}{{all, []string{local, remote}}, {readOnly, []string{local, remote}}, {keptAll, []string{release, kept, remote}}} {
		e.st.Repository(v.key, "virtual", "go", "")
		for i, m := range v.members {
			e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
				SELECT v.id, $3, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, v.key, m, i)
		}
	}
	e.st.Exec(`INSERT INTO virtual_deploy_targets (virtual_id, target_id)
		SELECT v.id, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, all, local)
	e.st.Policy("go-readers", []string{"read"}, []string{local, remote, all, readOnly}, carol)
	e.carol = e.st.Token(carol, scope.Default())
	e.st.Policy("go-deployers", []string{"read", "deploy"}, []string{local}, dave)
	e.st.Policy("go-copiers", []string{"read"}, []string{late, second}, dave)
	e.dave = e.st.Token(dave, scope.Default())
	e.st.Policy("go-fillers", []string{"read", "deploy"}, []string{remote}, erin)
	e.st.Policy("go-virtual-readers", []string{"read"}, []string{all}, erin)
	e.erin = e.st.Token(erin, scope.Default())
	dial := run.DialOverride()
	maps.Copy(dial, otherRun.DialOverride())
	e.r = e.st.Start(t, testenv.ReplicaOptions{Name: "all-1", Role: "all", DialOverride: dial})
	return e
}

// remoteConfig is a remote of the stub that checks against the stub's checksum database (the setting in the form of GOSUMDB, its host in
// extraHosts), filled only by a caller who may deploy.
func remoteConfig(t *testing.T, url, database string) string {
	t.Helper()
	doc, err := json.Marshal(map[string]any{
		"remote": map[string]any{
			"url": url, "extraHosts": []any{map[string]any{"pattern": gostub.SumHost, "sendCredentials": false}},
			"authMode": "none", "username": "", "password": nil,
			"clientCertificate": nil, "headers": []any{}, "forwardAuthOnRedirect": false, "outboundProxy": map[string]any{"mode": "direct"},
			"connectTimeoutMs": 5000, "readTimeoutMs": 15000, "sourceNetwork": nil, "cacheFillAction": "deploy",
			"cache": map[string]any{
				"storeArtifacts": true, "metadataTtlSeconds": 600, "metadataRefreshTimeoutSeconds": 10, "notFoundTtlSeconds": 600,
				"maxStaleSeconds": 0, "unusedRetentionHours": 0,
			},
			"integrity":    map[string]any{"checksumPolicy": "verify-if-available", "blockUnexpectedContentTypes": true, "allowedContentTypes": []any{}},
			"availability": map[string]any{"mode": "online", "failureThreshold": 3, "circuitOpenSeconds": 30},
			"limits":       map[string]any{"maxArtifactBytes": nil, "maxMetadataBytes": nil, "maxConcurrentFetches": 16},
		},
		"go": map[string]any{"checksumDatabase": database, "privatePaths": ""},
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(doc)
}

// do is a client's request below a repository's URL with a token, as curl and the go command's .netrc send it.
func (e *tenv) do(method, repo, p, token string, body []byte) testenv.Answer {
	e.t.Helper()
	var b any
	if body != nil {
		b = body
	}
	return e.st.Do(e.r, method, "/api/go/"+project+"/"+repo+"/"+p, token, b)
}

// get is a GET as the administrator.
func (e *tenv) get(repo, p string) testenv.Answer {
	e.t.Helper()
	return e.do(http.MethodGet, repo, p, e.admin, nil)
}

// copied is the outcome and the code of the format's note of a copy of a version of a module into the repository to through the version route as the
// token's holder, or of its dry run: "done go_copied_unverified", "unchanged" without a note.
func (e *tenv) copied(token, from, module, v, to string, dryRun bool) string {
	e.t.Helper()
	a := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/repositories/"+from+"/packages/"+strings.ReplaceAll(module, "/", "%2F")+"/versions/"+v+"/copy",
		token, map[string]any{"target": project + "/" + to, "dryRun": dryRun})
	var res struct {
		Versions []struct {
			Outcome string
			Notes   []struct{ Code string }
		}
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &res) != nil || len(res.Versions) != 1 {
		e.t.Fatalf("the copy of %s %s from %s (dry run %t): %d %s", module, v, from, dryRun, a.Status, a.Body)
	}
	said := []string{res.Versions[0].Outcome}
	for _, n := range res.Versions[0].Notes {
		if n.Code != items.NoteShadowsRemote { // of the shadowing check, which every format has
			said = append(said, n.Code)
		}
	}
	return strings.Join(said, " ")
}

// copy copies a version of a module into a local repository through the version route, as the administrator (R-STOR-119).
func (e *tenv) copy(from, module, v, to string) {
	e.t.Helper()
	a := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/repositories/"+from+"/packages/"+strings.ReplaceAll(module, "/", "%2F")+"/versions/"+v+"/copy",
		e.admin, map[string]any{"target": project + "/" + to})
	if a.Status != http.StatusOK || e.versions(to, module) != v {
		e.t.Fatalf("the copy of %s %s from %s: %d %s; %s holds %q", module, v, from, a.Status, a.Body, to, e.versions(to, module))
	}
}

// claims are the names a repository claims, by their rows.
func (e *tenv) claims(repo string) string {
	e.t.Helper()
	return e.st.Text(`SELECT coalesce(string_agg(c.pattern, ' ' ORDER BY c.pattern), '') FROM namespace_claims c
		JOIN repositories r ON r.id = c.repo_id WHERE r.key = $1`, repo)
}

// requests counts the stub's requests of a kind for paths that end in suffix.
func (e *tenv) requests(kind, suffix string) int {
	return e.stub.Counts().Sum(func(en stubkit.Entry) bool { return en.Kind == kind && strings.HasSuffix(en.Path, suffix) })
}

// versions are the live versions a repository holds of a module, by their version rows.
func (e *tenv) versions(repo, module string) string {
	e.t.Helper()
	return e.st.Text(`SELECT coalesce(string_agg(pv.version, ' ' ORDER BY pv.version), '') FROM package_versions pv
		JOIN packages p ON p.id = pv.package_id JOIN repositories r ON r.id = p.repo_id
		WHERE r.key = $1 AND p.name = $2 AND pv.trashed_at IS NULL`, repo, module)
}

// record is a remote's record of a version against its database: "<state> <zip hash> <mod hash>", "" for none.
func (e *tenv) record(repo, module, v string) string {
	e.t.Helper()
	return e.st.Text(`SELECT coalesce((SELECT s.state || ' ' || s.zip_hash || ' ' || s.mod_hash FROM gomod_sumdb_records s
		JOIN repositories r ON r.id = s.repo_id WHERE r.key = $1 AND s.module = $2 AND s.version = $3), '')`, repo, module, v)
}

// setRecord makes a repository's record of a version the one given, a verified one of the stub's database; no zip hash leaves it none.
func (e *tenv) setRecord(repo, module, v, zipHash, modHash string) {
	e.t.Helper()
	e.st.Exec(`DELETE FROM gomod_sumdb_records WHERE module = $2 AND version = $3 AND repo_id = (SELECT id FROM repositories WHERE key = $1)`, repo, module, v)
	if zipHash == "" {
		return
	}
	key, _, _ := strings.Cut(e.database, " ")
	e.st.Exec(`INSERT INTO gomod_sumdb_records (repo_id, module, version, state, zip_hash, mod_hash, database)
		SELECT id, $2, $3, 'verified', $4, $5, $6 FROM repositories WHERE key = $1`, repo, module, v, zipHash, modHash, key)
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
