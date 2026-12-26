//go:build integration

// Package mavenvirtual tests what only the integration stack shows of the virtual class of the Maven format (formats/maven.md R-MVN-016,
// R-MVN-017) over a local member and remotes of the counting test upstream test/mavenstub: a deploy through the virtual repository landing
// in its deploy target and refused without one, an artifact's document merged from the members' versions, a claimed artifact listed from
// the local member alone with the upstream never asked, a group's document whose plugin prefix the first member names, a snapshot
// version's document and its base-version name whole from the first member that has the version, a file and its checksum file from the
// member that serves it, a member skipped for the kind of version its versionPolicy does not take (R-MVN-005), and a caller who may not
// fill the remote seeing what it stored, and a group's document marked partial while the remote cannot be asked (Q-MVN-37). The merge's rule, the render and the filters are the unit tests' and the kit's
// (internal/formats/maven). The stub runs in the test process on TLS; the replica reaches it through app.Options.DialOverride. POMs, JARs
// and documents of a few hundred bytes; nothing reaches Maven Central.
//
// What these tests do not prove, and who does: that Maven and Gradle resolve through a virtual repository, which is the e2e set maven's
// (R-MVN-026).
package mavenvirtual

import (
	"archive/zip"
	"bytes"
	"crypto/sha1" //nolint:gosec // Maven's checksum files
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
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/mavenstub"
	"github.com/guided-traffic/quader/test/stubkit"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project = testenv.DefaultProject
	group   = "org.acme"
	// local is the local member; remote a remote of the stub that takes both kinds of version, releases one that takes releases alone.
	// all is the virtual repository over local and remote with local as its deploy target; ro the one over local and releases without
	// one.
	local    = "maven-local"
	remote   = "maven-remote"
	releases = "maven-releases"
	all      = "maven-all"
	ro       = "maven-ro"
	// claimed is an artifact the local member claims; the stub serves a version 9.9 of it.
	claimed = group + ":claimed"
	// longClaimed is another, of a name over 256 bytes; the stub serves a version 9.9 of it too.
	longClaimed = longGroup + ":claimed"
	longGroup   = group + longPart + longPart + longPart + longPart
	longPart    = ".generated.services.of.the.customer.portal.and.its.shared.libraries"
	// The snapshot builds: the local member's of 2.1-SNAPSHOT, the stub's of 2.1-SNAPSHOT and of 3.0-SNAPSHOT.
	localStamp = "20261212.090000"
	upStamp    = "20261213.101500"
)

// tenv is one installation with one replica, the stub, an administrator's token and carol's, who reads every repository and may not
// fill the remotes (their cacheFillAction is deploy).
type tenv struct {
	t     *testing.T
	st    *testenv.Stack
	stub  *mavenstub.Server
	r     *testenv.Replica
	admin string
	carol string
	// dan reads and fills one package of every repository, org.acme:starter.
	dan string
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

// corpus puts the upstream's files into the stub: lib's document of 1.0, 2.0, 2.5 and the two snapshots, the files of 2.0, 2.5 and the
// snapshots' builds, claimed's document, and the group's document of two plugins, one of them under the prefix the local member's plugin
// takes.
func corpus(s *mavenstub.Server) {
	s.PutRaw(mavenstub.DocumentPath(group, "lib", ""), mavenstub.Document(group, "lib", "1.0", "2.0", "2.1-SNAPSHOT", "2.5", "3.0-SNAPSHOT"))
	for _, v := range []string{"2.0", "2.5"} {
		s.Put(mavenstub.Path(group, "lib", v, v, "pom"), mavenstub.POM(group, "lib", v))
		s.Put(mavenstub.Path(group, "lib", v, v, "jar"), mavenstub.JAR("lib "+v))
	}
	for _, sv := range []struct {
		v      string
		number int
	}{{"2.1-SNAPSHOT", 5}, {"3.0-SNAPSHOT", 3}} {
		build := strings.TrimSuffix(sv.v, "-SNAPSHOT") + "-" + upStamp + "-" + strconv.Itoa(sv.number)
		s.PutRaw(mavenstub.DocumentPath(group, "lib", sv.v), mavenstub.SnapshotDocument(group, "lib", sv.v, upStamp, sv.number, "jar", "pom"))
		s.Put(mavenstub.Path(group, "lib", sv.v, build, "jar"), mavenstub.JAR("lib upstream build "+build))
		s.Put(mavenstub.Path(group, "lib", sv.v, build, "pom"), mavenstub.POM(group, "lib", sv.v))
	}
	for _, g := range []string{group, longGroup} {
		s.PutRaw(mavenstub.DocumentPath(g, "claimed", ""), mavenstub.Document(g, "claimed", "9.9"))
	}
	s.PutRaw("org/acme/maven-metadata.xml", []byte(`<?xml version="1.0" encoding="UTF-8"?>
<metadata>
  <plugins>
    <plugin><name>Another acme plugin</name><prefix>acme</prefix><artifactId>remote-acme-maven-plugin</artifactId></plugin>
    <plugin><name>The up plugin</name><prefix>up</prefix><artifactId>up-maven-plugin</artifactId></plugin>
  </plugins>
</metadata>
`))
	entry := func(artifact, v string) string {
		return "<archetype><groupId>" + group + "</groupId><artifactId>" + artifact + "</artifactId><version>" + v + "</version><description>up</description></archetype>"
	}
	s.PutRaw("archetype-catalog.xml", []byte("<archetype-catalog><archetypes>"+entry("claimed", "9.9")+entry("other", "1.0")+entry("starter", "2.0")+
		entry("starter", "1.0")+"</archetypes></archetype-catalog>"))
}

// newEnv makes the installation. Its one replica starts after the members joined; the local member holds nothing yet: the test deploys
// through the virtual repository.
func newEnv(t *testing.T) *tenv {
	t.Helper()
	ss, err := stubkit.NewSelfSigned("mavenvirtual", mavenstub.LoopbackHosts()...)
	if err != nil {
		t.Fatal(err)
	}
	e := &tenv{t: t, stub: mavenstub.New()}
	corpus(e.stub)
	run, err := e.stub.Start("127.0.0.1:0", ss.ServerConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	ca := testenv.WriteFile(t, t.TempDir(), "stub-ca.pem", string(ss.CAPEM))
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "mavenvirtual", Env: []string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(filepath.ToSlash(ca)) + "]",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_API_RATE_LIMITS_ENABLED=false",
	}})
	// The local member claims nothing by its deploys, so that lib is merged from both members; it claims two artifacts by hand
	// (R-REPO-023).
	e.st.Repository(local, "local", "maven", `{"local":{"autoClaim":false}}`)
	for _, name := range []string{claimed, longClaimed} {
		e.st.Exec(`INSERT INTO namespace_claims (repo_id, pattern, source, scope) SELECT id, $2, 'manual', 'members'
			FROM repositories WHERE key = $1`, local, name)
	}
	e.st.Repository(remote, "remote", "maven", remoteConfig(t, run.URL(), ""))
	e.st.Repository(releases, "remote", "maven", remoteConfig(t, run.URL(), "releases"))
	for _, v := range []struct{ key, second string }{{all, remote}, {ro, releases}} {
		e.st.Repository(v.key, "virtual", "maven", "")
		for i, m := range []string{local, v.second} {
			e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
				SELECT v.id, $3, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, v.key, m, i)
		}
	}
	e.st.Exec(`INSERT INTO virtual_deploy_targets (virtual_id, target_id)
		SELECT v.id, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, all, local)
	ops, carol := e.st.User("ops"), e.st.User("carol")
	e.st.Bind("admin", ops)
	e.admin = e.st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	e.st.Policy("maven-readers", []string{"read"}, []string{local, remote, releases, all, ro}, carol)
	e.carol = e.st.Token(carol, scope.Default())
	dan := e.st.User("dan")
	e.st.Policy("maven-starter", []string{"read", "deploy"}, []string{local, remote, all}, dan)
	e.st.Exec(`INSERT INTO authz_policy_pattern (policy_id, dimension, mode, pattern) SELECT id, 'package', 'include', $1
		FROM authz_policy WHERE name = 'maven-starter'`, group+":starter")
	e.dan = e.st.Token(dan, scope.Default())
	e.r = e.st.Start(t, testenv.ReplicaOptions{Name: "all-1", Role: "all", DialOverride: run.DialOverride()})
	return e
}

// remoteConfig is a remote of the stub, filled only by a caller who may deploy, with maven.versionPolicy policy ("" for the default).
func remoteConfig(t *testing.T, url, policy string) string {
	t.Helper()
	doc := map[string]any{"remote": map[string]any{
		"url": url, "extraHosts": []any{}, "authMode": "none", "username": "", "password": nil,
		"clientCertificate": nil, "headers": []any{}, "forwardAuthOnRedirect": false, "outboundProxy": map[string]any{"mode": "direct"},
		"connectTimeoutMs": 5000, "readTimeoutMs": 15000, "sourceNetwork": nil, "cacheFillAction": "deploy",
		"cache": map[string]any{
			"storeArtifacts": true, "metadataTtlSeconds": 600, "metadataRefreshTimeoutSeconds": 10, "notFoundTtlSeconds": 300,
			"maxStaleSeconds": 0, "unusedRetentionHours": 0,
		},
		"integrity":    map[string]any{"checksumPolicy": "verify-if-available", "blockUnexpectedContentTypes": true, "allowedContentTypes": []any{}},
		"availability": map[string]any{"mode": "online", "failureThreshold": 3, "circuitOpenSeconds": 30},
		"limits":       map[string]any{"maxArtifactBytes": nil, "maxMetadataBytes": nil, "maxConcurrentFetches": 16},
	}}
	if policy != "" {
		doc["maven"] = map[string]any{"versionPolicy": policy}
	}
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// do is a client's request below a repository's URL with a token.
func (e *tenv) do(method, repo, p, token string, body []byte) testenv.Answer {
	e.t.Helper()
	var b any
	if body != nil {
		b = body
	}
	return e.st.Do(e.r, method, "/api/maven/"+project+"/"+repo+"/"+p, token, b)
}

// get is a GET as the administrator.
func (e *tenv) get(repo, p string) testenv.Answer {
	e.t.Helper()
	return e.do(http.MethodGet, repo, p, e.admin, nil)
}

// requests counts the stub's requests for a path.
func (e *tenv) requests(p string) int {
	n := 0
	for _, en := range e.stub.Counts().Entries {
		if en.Path == "/"+p {
			n += en.Count
		}
	}
	return n
}

// versions are the live versions a repository holds of an artifact, by their version rows, in text order.
func (e *tenv) versions(repo, pkg string) string {
	e.t.Helper()
	return e.st.Text(`SELECT coalesce(string_agg(pv.version, ' ' ORDER BY pv.version), '') FROM package_versions pv
		JOIN packages p ON p.id = pv.package_id JOIN repositories r ON r.id = p.repo_id
		WHERE r.key = $1 AND p.name = $2 AND pv.trashed_at IS NULL`, repo, pkg)
}

// listed are the versions an artifact's document lists, in its order.
func listed(doc []byte) []string {
	var out []string
	for _, part := range strings.Split(string(doc), "<version>")[1:] {
		v, _, _ := strings.Cut(part, "</version>")
		out = append(out, v)
	}
	return out
}

// has reports whether the text holds every word.
func has(text string, words ...string) bool {
	for _, w := range words {
		if !strings.Contains(text, w) {
			return false
		}
	}
	return true
}

// sha1Hex is the text of a `.sha1`.
func sha1Hex(b []byte) string {
	sum := sha1.Sum(b) //nolint:gosec // see the import
	return hex.EncodeToString(sum[:])
}

// pluginJAR is a plugin's JAR of a few hundred bytes: its descriptor with the goal prefix and a name.
func pluginJAR(t *testing.T, prefix string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, err := z.Create("META-INF/maven/plugin.xml")
	if err == nil {
		_, err = w.Write([]byte("<plugin><name>The " + prefix + " plugin</name><goalPrefix>" + prefix + "</goalPrefix></plugin>"))
	}
	if err == nil {
		err = z.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// archetypeJAR is an archetype's JAR of about 150 bytes: its descriptor, empty.
func archetypeJAR(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	_, err := z.Create("META-INF/maven/archetype-metadata.xml")
	if err == nil {
		err = z.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// status checks an answer's status, and for a refusal its one line of text/plain that holds words (formats/maven.md Q-MVN-22).
func status(t *testing.T, a testenv.Answer, want int, words string) {
	t.Helper()
	body := string(a.Body)
	if a.Status != want {
		t.Fatalf("got %d %q, want %d", a.Status, body, want)
	}
	if want >= 400 && (!strings.HasPrefix(a.Header.Get("Content-Type"), "text/plain") || strings.Contains(strings.TrimSuffix(body, "\n"), "\n") ||
		!strings.Contains(body, words)) {
		t.Fatalf("got %d %q (%s), want one line with %q", a.Status, body, a.Header.Get("Content-Type"), words)
	}
}
