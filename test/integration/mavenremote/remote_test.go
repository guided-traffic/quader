//go:build integration

package mavenremote

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/backup/fixup"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/mavenstub"
)

// The upstream's artifacts: lib with a release, tool whose document changes during the test, a snapshot of lib, bad, whose `.sha1`
// names other bytes, and the sbt plugin sbt-kit, whose 1.0 the upstream holds by its legacy names alone (R-MVN-029).
const (
	group    = "org.acme"
	lib      = group + ":lib"
	tool     = group + ":tool"
	snapshot = "2.0-SNAPSHOT"
	stamp    = "20261213.101500"
	plugin   = "sbt-kit"
)

// corpus puts the upstream's files into the stub.
func corpus(s *mavenstub.Server) {
	s.Put(mavenstub.Path(group, "lib", "1.0", "1.0", "pom"), mavenstub.POM(group, "lib", "1.0"))
	s.Put(mavenstub.Path(group, "lib", "1.0", "1.0", "jar"), mavenstub.JAR("lib 1.0"))
	s.PutRaw(mavenstub.DocumentPath(group, "lib", ""), mavenstub.Document(group, "lib", "1.0", snapshot))
	s.PutRaw(mavenstub.DocumentPath(group, "tool", ""), mavenstub.Document(group, "tool", "1.0"))
	s.PutRaw(mavenstub.DocumentPath(group, "lib", snapshot), mavenstub.SnapshotDocument(group, "lib", snapshot, stamp, 3, "jar", "pom"))
	s.Put(mavenstub.Path(group, "lib", snapshot, "2.0-"+stamp+"-3", "jar"), mavenstub.JAR("lib build 3"))
	s.Put(mavenstub.Path(group, "lib", snapshot, "2.0-"+stamp+"-3", "pom"), mavenstub.POM(group, "lib", snapshot))
	bad := mavenstub.Path(group, "bad", "1.0", "1.0", "jar")
	s.PutRaw(bad, mavenstub.JAR("bad 1.0"))
	s.PutRaw(bad+".sha1", mavenstub.SHA1([]byte("other bytes")))
	mavenstub.PutLegacyPlugin(s, group, plugin, "1.0")
	s.PutRaw("archetype-catalog.xml", []byte(`<?xml version="1.0" encoding="UTF-8"?>
<archetype-catalog><archetypes>
<archetype><groupId>org.acme</groupId><artifactId>lib</artifactId><version>2.0-SNAPSHOT</version></archetype>
<archetype><groupId>org.acme</groupId><artifactId>lib</artifactId><version>1.0</version><description>A library</description></archetype>
<archetype><groupId>org.acme</groupId><artifactId>tool</artifactId><version>1.0</version></archetype>
</archetypes></archetype-catalog>
`))
}

// Integration, area mavenremote: one installation, two remotes over the stub, one whose documents are fresh for 600 s and one for 1 s
// (R-MVN-014). The stub's counts show a file and its `.sha1` asked once, a document revalidated with 304 once its period ends, an absence
// asked once per negative period; the rows show the versions, files and builds a fill gave rows; a main JAR of 160 KiB reaches its client
// before the stub sends its last 32 KiB (Q-MVN-63); one wait of 1.1 s. R-MVN-029's case
// (an sbt plugin's legacy names) and R-MVN-015's (catalogue_test.go) run in the same installation.
func TestR_MVN_014_ARemoteProxiesAnUpstreamInTheMaven2Layout(t *testing.T) {
	e := newEnv(t)
	corpus(e.stub)
	e.repo("maven-remote", 600)
	e.repo("maven-fresh", 1)
	e.repo("maven-releases", 600, map[string]any{"versionPolicy": "releases"})
	deployer := catalogueRepos(e)
	e.start()

	pom, jar := mavenstub.Path(group, "lib", "1.0", "1.0", "pom"), mavenstub.Path(group, "lib", "1.0", "1.0", "jar")

	t.Run("a file is fetched once with its .sha1, then served with Quader's checksum file", func(t *testing.T) {
		e := e.at(t)
		for _, p := range []string{pom, jar, pom, jar} {
			want := mavenstub.POM(group, "lib", "1.0")
			if p == jar {
				want = mavenstub.JAR("lib 1.0")
			}
			if a := e.get("maven-remote", p); a.Status != http.StatusOK || !bytes.Equal(a.Body, want) {
				t.Fatalf("%s: %d %.200q", p, a.Status, a.Body)
			}
		}
		for _, p := range []string{pom, jar, pom + ".sha1", jar + ".sha1"} {
			if n := e.requests(p, 0); n != 1 {
				t.Errorf("the stub was asked for %s %d times, want once", p, n)
			}
		}
		if a := e.get("maven-remote", jar+".sha1"); a.Status != http.StatusOK || !bytes.Equal(a.Body, mavenstub.SHA1(mavenstub.JAR("lib 1.0"))) {
			t.Errorf("the JAR's .sha1: %d %q", a.Status, a.Body)
		}
		if n := e.requests(jar+".sha1", 0); n != 1 {
			t.Errorf("the stored JAR's .sha1 asked the stub again: %d requests", n)
		}
		if v, f := e.versions("maven-remote", lib), e.files("maven-remote"); v != "1.0" || f != jar+" "+pom {
			t.Errorf("rows: versions %q, files %q; want 1.0 with its JAR and POM", v, f)
		}
		e.st.CopiedOut(e.r, e.admin, "maven", "maven-remote", lib, "1.0")
	})

	t.Run("a document is revalidated with the upstream's ETag once its period ends", func(t *testing.T) {
		e := e.at(t)
		libDoc, toolDoc := mavenstub.DocumentPath(group, "lib", ""), mavenstub.DocumentPath(group, "tool", "")
		for _, p := range []string{libDoc, toolDoc} {
			if a := e.get("maven-fresh", p); a.Status != http.StatusOK {
				t.Fatalf("%s: %d %q", p, a.Status, a.Body)
			}
		}
		e.stub.PutRaw(toolDoc, mavenstub.Document(group, "tool", "1.0", "1.1"))
		if a := e.get("maven-fresh", toolDoc); has(string(a.Body), "<version>1.1</version>") {
			t.Errorf("tool's document within its period lists 1.1 already: %q", a.Body)
		}
		time.Sleep(1100 * time.Millisecond)
		if a := e.get("maven-fresh", libDoc); a.Status != http.StatusOK || !has(string(a.Body), "<version>1.0</version>", "<version>"+snapshot+"</version>") {
			t.Errorf("lib's document after its period: %d %q", a.Status, a.Body)
		}
		if n := e.requests(libDoc, http.StatusNotModified); n != 1 {
			t.Errorf("lib's unchanged document was revalidated with 304 %d times, want once", n)
		}
		if a := e.get("maven-fresh", toolDoc); a.Status != http.StatusOK || !has(string(a.Body), "<version>1.1</version>") {
			t.Errorf("tool's changed document after its period: %d %q, want 1.1 listed", a.Status, a.Body)
		}
	})

	t.Run("an absence is remembered for the negative period", func(t *testing.T) {
		e := e.at(t)
		absent := mavenstub.Path(group, "none", "1.0", "1.0", "jar")
		for range 2 {
			if a := e.get("maven-remote", absent); a.Status != http.StatusNotFound {
				t.Fatalf("the absent JAR: %d %q", a.Status, a.Body)
			}
		}
		if n, m := e.requests(absent, 0), e.requests(absent+".sha1", 0); n != 1 || m != 1 {
			t.Errorf("the stub was asked for the absent JAR %d and its .sha1 %d times, want once each within 300 s", n, m)
		}
	})

	t.Run("a file its .sha1 does not match is refused and not stored", func(t *testing.T) {
		e := e.at(t)
		bad := mavenstub.Path(group, "bad", "1.0", "1.0", "jar")
		a := e.get("maven-remote", bad)
		if a.Status != http.StatusBadGateway || !has(string(a.Body), "upstream_integrity_mismatch") {
			t.Errorf("the JAR whose .sha1 lies: %d %q, want 502 upstream_integrity_mismatch", a.Status, a.Body)
		}
		if v := e.versions("maven-remote", group+":bad"); v != "" || strings.Contains(e.files("maven-remote"), bad) {
			t.Errorf("the refused JAR left rows: versions %q, files %q", v, e.files("maven-remote"))
		}
	})

	t.Run("a snapshot's base-version name is the build its upstream names", func(t *testing.T) {
		e := e.at(t)
		build := mavenstub.Path(group, "lib", snapshot, "2.0-"+stamp+"-3", "jar")
		name := mavenstub.Path(group, "lib", snapshot, snapshot, "jar")
		if a := e.get("maven-remote", name); a.Status != http.StatusOK || !bytes.Equal(a.Body, mavenstub.JAR("lib build 3")) {
			t.Fatalf("the base-version name: %d %.200q", a.Status, a.Body)
		}
		snapDoc := mavenstub.DocumentPath(group, "lib", snapshot)
		if a := e.get("maven-remote", snapDoc); a.Status != http.StatusOK ||
			!bytes.Equal(a.Body, mavenstub.SnapshotDocument(group, "lib", snapshot, stamp, 3, "jar", "pom")) {
			t.Errorf("the snapshot version's document: %d %q, want the upstream's bytes", a.Status, a.Body)
		}
		if n, m := e.requests(build, 0), e.requests(name, 0); n != 1 || m != 0 {
			t.Errorf("the stub was asked for the build %d and the base-version name %d times, want once and never", n, m)
		}
		if f := e.files("maven-remote"); !strings.Contains(f, build) {
			t.Errorf("files %q, want the build's JAR", f)
		}
		if n := e.st.Number(`SELECT count(*) FROM maven_builds b JOIN repositories r ON r.id = b.repo_id WHERE r.key = $1 AND b.number = 3`, "maven-remote"); n != 1 {
			t.Errorf("%d rows of build 3, want one", n)
		}
	})

	t.Run("R-MVN-029 an sbt plugin's legacy name is fetched once and checked by a remote and a virtual, and refused by a local", func(t *testing.T) {
		e := e.at(t)
		legacyCases(t, e, deployer)
	})

	t.Run("R-MVN-4900 the upstream's archetype catalogue is fetched once and served without what the repository refuses", func(t *testing.T) {
		e := e.at(t)
		const catalogue = "archetype-catalog.xml"
		a := e.get("maven-releases", catalogue)
		if body := string(a.Body); a.Status != http.StatusOK || strings.Count(body, "<archetype>") != 2 || strings.Contains(body, "SNAPSHOT") ||
			!has(body, "<version>1.0</version>\n      <description>A library</description>", "<artifactId>tool</artifactId>") {
			t.Fatalf("the catalogue of a remote of releases: %d %s", a.Status, a.Body)
		}
		if s := e.get("maven-releases", catalogue+".sha1"); s.Status != http.StatusOK || !bytes.Equal(s.Body, mavenstub.SHA1(a.Body)) {
			t.Errorf("its .sha1: %d %q, want the digest of the bytes served", s.Status, s.Body)
		}
		if n := e.requests(catalogue, 0); n != 1 {
			t.Errorf("the stub was asked for the catalogue %d times, want once in 600 s", n)
		}
		e.stub.PutRaw(catalogue, []byte("<html><body>moved</body></html>"))
		if a := e.get("maven-remote", catalogue); a.Status != http.StatusBadGateway || !has(string(a.Body), "upstream_error") {
			t.Errorf("a page in place of the catalogue: %d %q, want 502 upstream_error", a.Status, a.Body)
		}
	})

	catalogueCases(t, e, deployer)
	streamCase(t, e)

	// Last: the purge empties every Maven remote of the installation.
	t.Run("a restore's purge empties the cache and the rows, and the next fetch asks again", func(t *testing.T) {
		e := e.at(t)
		purgeAndRefetch(t, e, jar)
	})
}

// legacyCases are R-MVN-029's: the remote answers the plugin's Maven-valid name 404 as its upstream does, fetches the legacy POM and JAR
// once each with their `.sha1` and records them as a version of the folder's coordinates; the virtual over the local and a second remote
// reads the JAR through that remote; the local refuses a deploy of the legacy name with 400 invalid_path.
func legacyCases(t *testing.T, e *tenv, deployer string) {
	t.Helper()
	pom, jar := mavenstub.LegacyPluginPath(group, plugin, "1.0", "pom"), mavenstub.LegacyPluginPath(group, plugin, "1.0", "jar")
	jarBytes := mavenstub.JAR(group + ":" + plugin + ":1.0")
	if a := e.get("maven-remote", mavenstub.Path(group, plugin+"_2.12_1.0", "1.0", "1.0", "pom")); a.Status != http.StatusNotFound {
		t.Errorf("the Maven-valid name the upstream does not hold: %d %.200q, want 404", a.Status, a.Body)
	}
	for _, p := range []string{pom, jar, pom, jar} {
		want := mavenstub.POM(group, plugin, "1.0")
		if p == jar {
			want = jarBytes
		}
		if a := e.get("maven-remote", p); a.Status != http.StatusOK || !bytes.Equal(a.Body, want) {
			t.Fatalf("%s: %d %.200q", p, a.Status, a.Body)
		}
	}
	for _, p := range []string{pom, jar, pom + ".sha1", jar + ".sha1"} {
		if n := e.requests(p, 0); n != 1 {
			t.Errorf("the stub was asked for %s %d times, want once", p, n)
		}
	}
	if v, f := e.versions("maven-remote", group+":"+plugin+"_2.12_1.0"), e.files("maven-remote"); v != "1.0" || !has(f, pom, jar) {
		t.Errorf("rows: versions %q, files %q; want 1.0 with the legacy POM and JAR", v, f)
	}
	if a := e.get("maven-v", jar); a.Status != http.StatusOK || !bytes.Equal(a.Body, jarBytes) {
		t.Errorf("the legacy JAR through the virtual: %d %.200q", a.Status, a.Body)
	}
	if n := e.requests(jar, 0); n != 2 {
		t.Errorf("the stub was asked for the JAR %d times, want once more for the virtual's remote member", n)
	}
	a := e.st.Do(e.r, http.MethodPut, "/api/maven/"+project+"/maven-local/"+jar, deployer, jarBytes)
	if a.Status != http.StatusBadRequest || !has(string(a.Body), "invalid_path") {
		t.Errorf("a deploy of the legacy name to the local: %d %q, want 400 invalid_path", a.Status, a.Body)
	}
}

// purgeAndRefetch is the purge of a restore that left the remote caches out (R-BAK-008, R-MVN-014): the cached files, the stored
// documents and the rows of maven_files and maven_builds are gone, a second purge finds nothing, and the next request of the JAR asks
// the upstream again, as on an empty remote.
func purgeAndRefetch(t *testing.T, e *tenv, jar string) {
	t.Helper()
	const repo = "maven-remote"
	id := e.st.Number(`SELECT r.id FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key = $1 AND r.key = $2`, project, repo)
	count := func(table string) int64 { return e.st.Number(`SELECT count(*) FROM `+table+` WHERE repo_id = $1`, id) }
	items := func() int64 {
		return e.st.Number(`SELECT count(*) FROM items WHERE repo_id = $1 AND path = $2 AND trashed_at IS NULL`, id, jar)
	}
	if count("remote_cache_entries") == 0 || count("maven_files") == 0 || count("maven_builds") == 0 || items() != 1 {
		t.Fatalf("the cache before the purge: %d entries, %d file rows, %d build rows, %d items",
			count("remote_cache_entries"), count("maven_files"), count("maven_builds"), items())
	}
	loaded, err := config.Load(config.Options{Environ: e.st.Environ(), Command: config.CommandAdmin})
	if err != nil {
		t.Fatal(err)
	}
	db, err := postgres.Open(context.Background(), loaded.Config.Database, "maven-purge", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	purge := func() {
		t.Helper()
		for _, p := range fixup.Purgers() {
			if p.Name == "maven-remote" {
				if err := p.Purge(context.Background(), db, fixup.Env{ExcludeRemoteCaches: true, Items: e.r.App.Items()}); err != nil {
					t.Fatalf("purge: %v", err)
				}
				return
			}
		}
		t.Fatal("no purger maven-remote")
	}
	purge()
	if n, f, b, k := count("remote_cache_entries"), count("maven_files"), count("maven_builds"), items(); n != 0 || f != 0 || b != 0 || k != 0 {
		t.Errorf("left after the purge: %d cache entries, %d file rows, %d build rows, %d items", n, f, b, k)
	}
	purge() // repeatable

	e.stub.Reset()
	if a := e.get(repo, jar); a.Status != http.StatusOK {
		t.Fatalf("the JAR after the purge: %d %.200s", a.Status, a.Body)
	}
	if n := e.requests(jar, 0); n != 1 {
		t.Errorf("after the purge the stub was asked for the JAR %d times, want once", n)
	}
}
