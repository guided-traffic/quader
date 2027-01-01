//go:build integration

// Package composerremote tests the remote class of the Composer format against the integration stack and the counting test upstream of
// test/composerstub (formats/composer.md R-COMPOSER-014 to R-COMPOSER-018, R-COMPOSER-022): packages.json and a package's document
// fetched once per freshness period, the rendered document without source and with every dist on Quader, an archive fetched once from
// the address its entry names, through a 302 from the stub's API host to its files host without the credential, a shasum that does not
// match, the stored SHA-1 stated, an unknown package's 404 remembered, an upstream's 500 and 429, a version the upstream drops kept, a
// delivery rule's held-back version, a metadata-url and a dist on a host outside extraHosts, checksumPolicy require refused, the
// upstream's abandoned and filter lists, the removal of a remote's archive and its next fill, a version promoted into a local, and the
// purge of a restore (R-BAK-008) with the archive asked first after it, the raw files of an endpoint with rules (R-EP-014), the discard of
// a version (R-CUR-016), an archive under a hash held to the version of its row, in a member of a
// virtual repository as well (R-COMPOSER-027), and of R-COMPOSER-018 the search packages.json names, a mirror pass and the shadowing check of a local's first
// upload (catalogue_test.go). The reading of a document, the rewrite, the tokens, the held entries of the data port, the catalogue and the
// probe are the unit tests' and the kit's (internal/formats/composer). The stub runs in
// the test process on TLS as repo.composer.localhost, api.composer.localhost, files.composer.localhost and foreign.composer.localhost;
// the replica reaches them through app.Options.DialOverride, and the egress rules admit the loopback address the stub listens on, as an
// operator would.
// Archives of one file and a few hundred bytes, built in the test.
//
// What these tests do not prove, and who does: that composer installs through a remote, which is package COMPOSER-10's e2e set.
package composerremote

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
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
	// passwordRef names the password of the remote with a credential: a file of the folder localhost.
	passwordRef = "localhost/composer-password"
	// customers is an endpoint with exposure rules that serves the raw files and the management API beside the packages (R-EP-014).
	customersHost     = "composer.acme.test"
	customersEndpoint = `{"customers":{"listen":"127.0.0.1:0","base_url":"https://` + customersHost + `","surface":["packages","files","api"]}}`
)

// tenv is one installation with one replica, the stub and an administrator's token.
type tenv struct {
	t     *testing.T
	st    *testenv.Stack
	stub  *composerstub.Server
	run   *composerstub.Running
	r     *testenv.Replica
	admin string
}

// at is the tenv as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *tenv) at(t *testing.T) *tenv {
	c := *e
	c.t = t
	c.st = e.st.For(t)
	return &c
}

// newEnv starts the stub and a stack; the repositories are written into the database by repo before start.
func newEnv(t *testing.T) *tenv {
	t.Helper()
	ss, err := stubkit.NewSelfSigned("composerremote", composerstub.LoopbackHosts()...)
	if err != nil {
		t.Fatal(err)
	}
	e := &tenv{t: t, stub: composerstub.New()}
	if e.run, err = e.stub.Start("127.0.0.1:0", ss.ServerConfig()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.run.Close() })
	// A fake password, assembled at run time.
	password := strings.Join([]string{"composer", "remote", "password"}, "-")
	ca := testenv.WriteFile(t, t.TempDir(), "stub-ca.pem", string(ss.CAPEM))
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "composerremote", Env: []string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(filepath.ToSlash(ca)) + "]",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_PROXY_LOCK_POLL_INTERVAL_MS=50",
		"QUADER_API_RATE_LIMITS_ENABLED=false",
		"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off",
		testenv.SecretsDir(t, map[string]string{passwordRef: password}),
	}})
	ops := e.st.User("ops")
	e.st.Bind("admin", ops)
	e.admin = e.st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	return e
}

// repo writes a remote of a registry of the stub whose archives' hosts are extra hosts: the API host with the remote's credential, when
// it has one, and the files host without it.
func (e *tenv) repo(key, reg string, opts ...func(remote map[string]any)) {
	e.t.Helper()
	remote := map[string]any{
		"url": e.run.URL(reg), "authMode": "none", "username": "", "password": nil,
		"clientCertificate": nil, "headers": []any{}, "forwardAuthOnRedirect": false, "outboundProxy": map[string]any{"mode": "direct"},
		"connectTimeoutMs": 5000, "readTimeoutMs": 15000, "sourceNetwork": nil, "cacheFillAction": "read",
		"cache": map[string]any{
			"storeArtifacts": true, "metadataTtlSeconds": 600, "metadataRefreshTimeoutSeconds": 10, "notFoundTtlSeconds": 600,
			"maxStaleSeconds": 0, "unusedRetentionHours": 0,
		},
		"integrity":    map[string]any{"checksumPolicy": "verify-if-available", "blockUnexpectedContentTypes": true, "allowedContentTypes": []any{}},
		"availability": map[string]any{"mode": "online", "failureThreshold": 3, "circuitOpenSeconds": 30},
		"limits":       map[string]any{"maxArtifactBytes": nil, "maxMetadataBytes": nil, "maxConcurrentFetches": 16},
	}
	for _, o := range opts {
		o(remote)
	}
	send := remote["authMode"] != "none"
	remote["extraHosts"] = []any{
		map[string]any{"pattern": composerstub.APIHost, "sendCredentials": send},
		map[string]any{"pattern": composerstub.FilesHost, "sendCredentials": false},
	}
	doc, err := json.Marshal(map[string]any{"remote": remote})
	if err != nil {
		e.t.Fatal(err)
	}
	e.st.Repository(key, "remote", "composer", string(doc))
	if send {
		e.st.Exec(`INSERT INTO repository_secrets (repo_id, field, secret_ref) SELECT id, '/remote/password', $2::text::jsonb FROM repositories WHERE key = $1`,
			key, `{"file":"`+passwordRef+`"}`)
	}
}

// virtual writes a virtual repository over the members, in their order.
func (e *tenv) virtual(key string, members ...string) {
	e.t.Helper()
	e.st.Repository(key, "virtual", "composer", "")
	for i, m := range members {
		e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
			SELECT v.id, $2, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $3`, key, i, m)
	}
}

// withPassword gives a remote a user name and the password file passwordRef, sent as Basic.
func withPassword(remote map[string]any) {
	remote["authMode"] = "basic"
	remote["username"] = "quader"
	remote["password"] = map[string]any{"secretRef": map[string]any{"file": passwordRef}}
}

// start starts the replica of the role all once the repositories are written.
func (e *tenv) start() {
	e.t.Helper()
	e.r = e.st.Start(e.t, testenv.ReplicaOptions{Name: "all-1", Role: "all", DialOverride: e.run.DialOverride(), Endpoints: customersEndpoint})
}

// get is a client's GET of a path below a repository's URL, as the administrator.
func (e *tenv) get(repo, p string) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, http.MethodGet, "/api/composer/"+project+"/"+repo+"/"+p, e.admin, nil)
}

// requests counts the stub's requests of a kind for paths that end in suffix.
func (e *tenv) requests(kind, suffix string) int {
	return e.stub.Counts().Sum(func(en stubkit.Entry) bool { return en.Kind == kind && strings.HasSuffix(en.Path, suffix) })
}

// repoID is the database id of a repository of the default project.
func (e *tenv) repoID(key string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT r.id FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key = $1 AND r.key = $2`, project, key)
}

// count is the number of a table's rows of a repository.
func (e *tenv) count(table, repo string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM `+table+` WHERE repo_id = $1`, e.repoID(repo))
}

// items is the number of live items of a repository at a path.
func (e *tenv) items(repo, p string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1 AND i.path = $2 AND i.trashed_at IS NULL`, repo, p)
}

// expire makes the stored documents of a repository stale, so that the next request fetches them again.
func (e *tenv) expire(repo string) {
	e.t.Helper()
	e.st.Exec(`UPDATE remote_cache_entries SET expires_at = now() - interval '1 hour', validated_at = now() - interval '2 hours'
	             WHERE repo_id = $1 AND kind = 'metadata'`, e.repoID(repo))
}

// version is a version of the stub with its archive, a zip of one composer.json of a few hundred bytes.
func version(name, v string) composerstub.Version {
	return composerstub.Version{Name: name, Version: v, Body: composertest.Archive(composertest.Spec{Name: name, Version: v})}
}

// dist is a remote's address of a version's archive below the repository; a version that is no token stands in it as its hash
// (R-COMPOSER-006).
func dist(v composerstub.Version) string {
	name, segment := v.Name, v.Version
	if strings.Contains(segment, "/") {
		sum := sha256.Sum256([]byte(segment))
		segment = "h-" + hex.EncodeToString(sum[:])[:40]
	}
	if strings.HasPrefix(v.Version, "dev-") {
		name += "~dev"
	}
	return "dist/" + name + "/" + segment + "/" + v.Reference() + ".zip"
}

// entry is an entry of a rendered document as the test reads it.
type entry struct {
	members map[string]json.RawMessage
	dist    struct {
		URL       string `json:"url"`
		Reference string `json:"reference"`
		Shasum    string `json:"shasum"`
	}
}

// document reads an answer as a package's document: its entries, expanded, by version, and its top-level members.
func document(t *testing.T, a testenv.Answer, name string) (map[string]entry, map[string]json.RawMessage) {
	t.Helper()
	if a.Status != http.StatusOK {
		t.Fatalf("the document of %s: %d %.300s", name, a.Status, a.Body)
	}
	var top map[string]json.RawMessage
	var packages map[string]json.RawMessage
	if err := json.Unmarshal(a.Body, &top); err != nil || json.Unmarshal(top["packages"], &packages) != nil {
		t.Fatalf("the document of %s: %v %.300s", name, err, a.Body)
	}
	out := map[string]entry{}
	err := minify.ReadList(json.NewDecoder(bytes.NewReader(packages[name])), string(top["minified"]) == `"composer/2.0"`,
		minify.Bounds{Versions: 1000, EntryBytes: 1 << 20, Members: 1_000_000, Bytes: 64 << 20, Limits: untrusted.DefaultLimits()}, func(me minify.Entry) error {
			var en entry
			b := me.AppendJSON(nil)
			if err := json.Unmarshal(b, &en.members); err != nil {
				return err
			}
			if raw, ok := en.members["dist"]; ok {
				if err := json.Unmarshal(raw, &en.dist); err != nil {
					return err
				}
			}
			var v string
			_ = json.Unmarshal(en.members["version"], &v)
			out[v] = en
			return nil
		})
	if err != nil {
		t.Fatalf("the list of %s: %v", name, err)
	}
	return out, top
}
