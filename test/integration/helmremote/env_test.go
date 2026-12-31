//go:build integration

// Package helmremote tests the remote class of the Helm format against the integration stack and the counting test upstream of
// test/helmstub (formats/helm.md R-HELM-013): the upstream's index fetched once per freshness period and rendered from the rows of its
// entries, an archive fetched once from the address only its entry names (relative on the index host or absolute on an extra host) and
// checked against the entry's digest, a refresh that changes one entry and drops another, an index above 128 MiB refused unread, and the
// purge of a restore, and another upstream address, which drops the index and its rows (R-HELM-013,
// R-REPO-048); the search's statement over the rows (R-HELM-014); the cache view of what the remote stores, the
// account sent to the index host and not to the CDN host, the shadowing check through a virtual repository, which waits for the fill it
// queued of a remote that holds no index, also of one a change enables (R-HELM-015), a mirror pass of a named chart (R-HELM-016), and the
// catalogue's lookups and search of a remote that stores no index, which read the upstream's index once and revalidate it (remote-curation.md R-CUR-008, Q-CUR-296). The parse, the changed-rows
// decision, the URL map rows, the catalogue, the probe, the search's paging, the mirror's plans and the delivery rules are the unit tests' and the
// kit's (internal/formats/helm). The stub runs in the test process on TLS as charts.localhost, cdn.charts.localhost and
// elsewhere.localhost; the replica reaches them through app.Options.DialOverride, and the egress rules admit the loopback address the stub
// listens on, as an operator would. Archives of about 300 bytes.
//
// What these tests do not prove, and who does: that helm installs through a remote, which is the e2e set helm's.
package helmremote

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/guided-traffic/quader/internal/auth/scope"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/test/helmstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project = testenv.DefaultProject
	// secretRef names the password of a remote's account: a file of the folder localhost.
	secretRef = "localhost/helm-password"
)

// tenv is one installation with one replica, the stub and an administrator's token.
type tenv struct {
	t     *testing.T
	st    *testenv.Stack
	stub  *helmstub.Server
	run   *helmstub.Running
	r     *testenv.Replica
	admin string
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

// newEnv starts the stub and a stack; the remotes are written into the database by repo before start.
func newEnv(t *testing.T) *tenv {
	t.Helper()
	ss, err := stubkit.NewSelfSigned("helmremote", helmstub.LoopbackHosts()...)
	if err != nil {
		t.Fatal(err)
	}
	e := &tenv{t: t, stub: helmstub.New()}
	if e.run, err = e.stub.Start("127.0.0.1:0", ss.ServerConfig()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.run.Close() })
	// A fake account's password, assembled at run time.
	password := strings.Join([]string{"helm", "remote", "pass"}, "-")
	ca := testenv.WriteFile(t, t.TempDir(), "stub-ca.pem", string(ss.CAPEM))
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "helmremote", Env: []string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(filepath.ToSlash(ca)) + "]",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_PROXY_LOCK_POLL_INTERVAL_MS=50",
		"QUADER_API_RATE_LIMITS_ENABLED=false",
		"QUADER_JOBS_POLL_INTERVAL=200ms",
		// The catalogue's period, short so that a lookup after it revalidates the kept index (remote-curation.md Q-CUR-296).
		"QUADER_PROXY_CATALOGUE_CACHE_TTL=2s",
		testenv.SecretsDir(t, map[string]string{secretRef: password}),
	}})
	ops := e.st.User("ops")
	e.st.Bind("admin", ops)
	e.admin = e.st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	return e
}

// repo writes a remote of a directory of the stub whose CDN host is an extra host without the credential; each option changes the
// remote's section.
func (e *tenv) repo(key, dir string, opts ...func(remote map[string]any)) {
	e.t.Helper()
	remote := map[string]any{
		"url": e.run.URL(dir), "extraHosts": []any{map[string]any{"pattern": helmstub.CDNHost, "sendCredentials": false}},
		"authMode": "none", "username": "", "password": nil,
		"clientCertificate": nil, "headers": []any{}, "forwardAuthOnRedirect": false, "outboundProxy": map[string]any{"mode": "direct"},
		"connectTimeoutMs": 5000, "readTimeoutMs": 15000, "sourceNetwork": nil, "cacheFillAction": "read",
		"cache": map[string]any{
			"storeArtifacts": true, "metadataTtlSeconds": 600, "metadataRefreshTimeoutSeconds": 10, "notFoundTtlSeconds": 1800,
			"maxStaleSeconds": 0, "unusedRetentionHours": 0,
		},
		"integrity":    map[string]any{"checksumPolicy": "verify-if-available", "blockUnexpectedContentTypes": true, "allowedContentTypes": []any{}},
		"availability": map[string]any{"mode": "online", "failureThreshold": 3, "circuitOpenSeconds": 30},
		"limits":       map[string]any{"maxArtifactBytes": nil, "maxMetadataBytes": nil, "maxConcurrentFetches": 16},
	}
	for _, o := range opts {
		o(remote)
	}
	doc, err := json.Marshal(map[string]any{"remote": remote})
	if err != nil {
		e.t.Fatal(err)
	}
	e.st.Repository(key, "remote", "helm", string(doc))
	if remote["authMode"] == "basic" {
		e.st.Exec(`INSERT INTO repository_secrets (repo_id, field, secret_ref) SELECT id, '/remote/password', $2::text::jsonb FROM repositories WHERE key = $1`,
			key, `{"file":"`+secretRef+`"}`)
	}
}

// availability sets a remote's availability mode through the management API, which every replica then follows.
func (e *tenv) availability(key, mode string) {
	e.t.Helper()
	a := e.st.Do(e.r, http.MethodPatch, "/api/v1/projects/"+project+"/repositories/"+key, e.admin,
		map[string]any{"remote": map[string]any{"availability": map[string]any{"mode": mode}}},
		"Content-Type", "application/merge-patch+json", "If-Match", "*")
	if a.Status != http.StatusOK {
		e.t.Fatalf("set %s %s: %d %s", key, mode, a.Status, a.Body)
	}
}

// account gives a remote an account, whose password is the file secretRef.
func account(remote map[string]any) {
	remote["authMode"], remote["username"] = "basic", "mirror"
	remote["password"] = map[string]any{"secretRef": map[string]any{"file": secretRef}}
}

// mirrorOf makes a remote a mirror of the charts the include patterns name.
func mirrorOf(include ...string) func(map[string]any) {
	return func(remote map[string]any) {
		remote["mode"], remote["mirror"] = "mirror", map[string]any{"concurrency": 1, "include": include}
	}
}

// virtual writes a virtual repository of the members in order.
func (e *tenv) virtual(key string, members ...string) {
	e.t.Helper()
	e.st.Repository(key, "virtual", "helm", "")
	for i, m := range members {
		e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
			SELECT v.id, $2, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $3`, key, i, m)
	}
}

// start starts the replica of the role all once the repositories are written.
func (e *tenv) start() {
	e.t.Helper()
	e.r = e.st.Start(e.t, testenv.ReplicaOptions{Name: "all-1", Role: "all", DialOverride: e.run.DialOverride()})
}

// get is a client's GET of a path below a repository's URL, as the administrator.
func (e *tenv) get(repo, p string) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, http.MethodGet, "/api/helm/"+project+"/"+repo+"/"+p, e.admin, nil)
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

// expire makes the stored index of a repository stale, so that the next request fetches it again.
func (e *tenv) expire(repo string) {
	e.t.Helper()
	e.st.Exec(`UPDATE remote_cache_entries SET expires_at = now() - interval '1 hour', validated_at = now() - interval '2 hours'
	             WHERE repo_id = $1 AND kind = 'metadata'`, e.repoID(repo))
}

// index reads an answer as Quader's index.yaml: the URLs and digests of each chart's versions, "<version> <url> <digest>".
func index(t *testing.T, a testenv.Answer) map[string][]string {
	t.Helper()
	var doc struct {
		Entries map[string][]struct {
			Version string   `yaml:"version"`
			URLs    []string `yaml:"urls"`
			Digest  string   `yaml:"digest"`
		} `yaml:"entries"`
	}
	if a.Status != http.StatusOK || yaml.Unmarshal(a.Body, &doc) != nil {
		t.Fatalf("the index: %d %.300s", a.Status, a.Body)
	}
	out := map[string][]string{}
	for name, vs := range doc.Entries {
		for _, v := range vs {
			out[name] = append(out[name], v.Version+" "+strings.Join(v.URLs, ",")+" "+v.Digest)
		}
	}
	return out
}

// chart is a chart archive as helm package writes it, of about 300 bytes: its Chart.yaml and a values.yaml whose comment is seed.
func chart(t *testing.T, name, version, seed string) []byte {
	t.Helper()
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	for _, f := range [][2]string{
		{name + "/Chart.yaml", "apiVersion: v2\nname: " + name + "\ndescription: A chart of the stub\ntype: application\nversion: " + version + "\n"},
		{name + "/values.yaml", "# " + seed + "\nreplicaCount: 1\n"},
	} {
		if err := tw.WriteHeader(&tar.Header{Name: f[0], Mode: 0o644, Size: int64(len(f[1])), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		_, _ = tw.Write([]byte(f[1]))
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// provenance is the provenance file of c as `helm package --sign` writes it, signed with a key made here: a copy brings no other
// (R-HELM-023, Q-HELM-900).
func provenance(t *testing.T, c helmstub.Chart) []byte {
	t.Helper()
	created := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	secret, _, _, err := openpgp.Generate("Chart publisher", created)
	if err != nil {
		t.Fatal(err)
	}
	key, err := openpgp.ParseSecret(secret, nil, time.Now(), openpgp.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	text := "name: " + c.Name + "\nversion: " + c.Version + "\n...\nfiles:\n  " + c.File() + ": sha256:" + digest(c.Body) + "\n"
	msg, err := openpgp.ClearSign([]byte(text), []*openpgp.Key{key}, created.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	return msg
}
