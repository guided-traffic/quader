package maven

import (
	"bytes"
	"context"
	"crypto/sha1" //nolint:gosec // Maven's checksum file of a document, compared as a client compares it
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/repository"
)

// stamp makes the twin record p as stored at, so that a document's times are the golden file's.
func stamp(h *formattest.Host, p string, at time.Time) { twinOf(h).stamps[p] = at }

// deployAt deploys body to p as stored at.
func deployAt(t *testing.T, h *formattest.Host, p string, body []byte, at time.Time) {
	t.Helper()
	stamp(h, p, at)
	mustPut(t, h, p, body, http.StatusCreated, "")
}

// read is GET of p, held to 200; it answers the body.
func read(t *testing.T, h *formattest.Host, p string) []byte {
	t.Helper()
	r, err := get(h, p)
	if err != nil {
		t.Fatalf("GET %s: %v", p, err)
	}
	if r.Code != http.StatusOK {
		t.Fatalf("GET %s = %d %q, want 200", p, r.Code, r.Body.String())
	}
	return r.Body.Bytes()
}

// golden is a document of metadata/testdata, the bytes Maven's own writer writes of the same model.
func golden(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("metadata", "testdata", name+".xml"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// pluginRelease is a seed of a plugin's release: its POM (with name, or without one when name is empty) and its JAR whose descriptor
// names prefix and no name.
func pluginRelease(t *testing.T, h *formattest.Host, group, artifact, name, prefix string) {
	t.Helper()
	dir := folderOf(group, artifact, "1.0") + "/" + artifact + "-1.0"
	pom := pomOf(group, artifact, "1.0")
	repl := []byte("<packaging>maven-plugin</packaging>\n")
	if name != "" {
		repl = append(repl, []byte("  <name>"+name+"</name>\n")...)
	}
	pom = bytes.Replace(pom, []byte("<name>"+artifact+"</name>\n"), repl, 1)
	mustPut(t, h, dir+".pom", pom, http.StatusCreated, "")
	mustPut(t, h, dir+".jar", descriptorJAR("", prefix), http.StatusCreated, "")
}

// TestR_MVN_010_TheLocalsDocumentsAreTheWritersGoldenBytes: the three documents a local repository computes from its rows are, byte for
// byte, MVN-1's golden files, and each one's .sha1 is the digest of those bytes (R-MVN-012). Unit through the GET route over the twin;
// three repositories of 4 to 6 files of a few hundred bytes each; milliseconds.
func TestR_MVN_010_TheLocalsDocumentsAreTheWritersGoldenBytes(t *testing.T) {
	const g, a = "org.acme.tools", "http-client"
	t.Run("R-MVN-010 the artifact's level", func(t *testing.T) {
		h := newHost()
		for _, x := range []struct {
			v, file string
			at      time.Time
		}{
			{"4.1.0", "http-client-4.1.0.pom", t0.Add(-72 * time.Hour)},
			{"4.2.0", "http-client-4.2.0.pom", t0.Add(-48 * time.Hour)},
			{"4.10.0-rc-1", "http-client-4.10.0-rc-1.pom", t0.Add(-2 * time.Hour)},
			{"4.11-SNAPSHOT", "http-client-4.11-20261213.101500-7.pom", t0},
		} {
			deployAt(t, h, folderOf(g, a, x.v)+"/"+x.file, pomOf(g, a, x.v), x.at)
		}
		assertDocument(t, h, folderOf(g, a, "")+"maven-metadata.xml", golden(t, "artifact"))
	})
	t.Run("R-MVN-008 R-MVN-010 the snapshot version's level", func(t *testing.T) {
		h := newHost()
		dir := folderOf(g, a, "4.11-SNAPSHOT") + "/http-client-4.11-"
		b5, b6, b7 := "20261211.090000-5", "20261212.090000-6", "20261213.101500-7"
		at5 := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
		at6 := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
		deployAt(t, h, dir+b5+"-bin.tar.gz", []byte("build 5's archive"), at5)
		deployAt(t, h, dir+b6+".pom", pomOf(g, a, "4.11-SNAPSHOT"), at6)
		deployAt(t, h, dir+b6+".jar", jarOf("build 6"), at6)
		deployAt(t, h, dir+b6+"-sources.jar", jarOf("build 6's sources"), at6.Add(time.Second))
		deployAt(t, h, dir+b7+".pom", pomOf(g, a, "4.11-SNAPSHOT"), t0)
		deployAt(t, h, dir+b7+".jar", jarOf("build 7"), t0.Add(2*time.Second))
		assertDocument(t, h, folderOf(g, a, "4.11-SNAPSHOT")+"/maven-metadata.xml", golden(t, "snapshot"))
	})
	t.Run("R-MVN-010 the group's plugin prefixes", func(t *testing.T) {
		h := newHost()
		pluginRelease(t, h, g, "acme-maven-plugin", "Acme Maven Plugin", "acme")
		pluginRelease(t, h, g, "bare-maven-plugin", "", "bare")
		pluginRelease(t, h, g, "lint-maven-plugin", "Lint &lt;Acme&gt; &amp; Co ]]&gt;", "lint")
		assertDocument(t, h, strings.ReplaceAll(g, ".", "/")+"/maven-metadata.xml", golden(t, "group"))
	})
}

// TestR_MVN_010_AGroupsDocumentReadsAsMuchForTwentyPluginsAsForOne: the group's document of one plugin and the same group's of twenty
// cost the same reads of the data port and of the package store, so a read takes a constant number of statements whatever the group's
// size; the twenty plugins are all named. Unit through the GET route over the twin; 40 files of a few hundred bytes; milliseconds.
func TestR_MVN_010_AGroupsDocumentReadsAsMuchForTwentyPluginsAsForOne(t *testing.T) {
	const g = "org.acme.plugins"
	doc := strings.ReplaceAll(g, ".", "/") + "/maven-metadata.xml"
	h := newHost()
	tw := twinOf(h)
	reads := func() (port, packages int) {
		t.Helper()
		port, packages = tw.portReads(), h.PackageReads()
		read(t, h, doc)
		return tw.portReads() - port, h.PackageReads() - packages
	}
	pluginRelease(t, h, g, "p00-maven-plugin", "", "p00")
	port1, packages1 := reads()
	for i := 1; i < 20; i++ {
		a := fmt.Sprintf("p%02d", i)
		pluginRelease(t, h, g, a+"-maven-plugin", "", a)
	}
	port20, packages20 := reads()
	if port20 != port1 || packages20 != packages1 {
		t.Errorf("a group of 20 plugins reads the data port %d times and the package store %d times, one plugin %d and %d: a read must not grow with the group",
			port20, packages20, port1, packages1)
	}
	if got := strings.Count(string(read(t, h, doc)), "<prefix>"); got != 20 {
		t.Errorf("the group's document names %d prefixes, want 20", got)
	}
}

// assertDocument holds the document at p to want, its .sha1 to want's digest and an If-None-Match of its ETag to 304.
func assertDocument(t *testing.T, h *formattest.Host, p string, want []byte) {
	t.Helper()
	r, err := get(h, p)
	if err != nil {
		t.Fatal(err)
	}
	if r.Code != http.StatusOK || !bytes.Equal(r.Body.Bytes(), want) {
		t.Fatalf("GET %s = %d:\n%s\nwant:\n%s", p, r.Code, r.Body.String(), want)
	}
	sum := sha1.Sum(want) //nolint:gosec // as above
	if got := string(read(t, h, p+".sha1")); got != hex.EncodeToString(sum[:]) {
		t.Fatalf("%s.sha1 = %q, want the digest of the document", p, got)
	}
	etag := r.Header().Get("ETag")
	again, err := h.Serve(context.Background(), http.MethodGet, p, nil, false, func(rq *http.Request) { rq.Header.Set("If-None-Match", etag) })
	if err != nil {
		t.Fatal(err)
	}
	if again.Code != http.StatusNotModified {
		t.Fatalf("GET %s with If-None-Match %s = %d, want 304", p, etag, again.Code)
	}
}

// TestR_MVN_010_ASnapshotFolderIsReadAsItsVersionsLevel: `org/acme/lib/4.3-SNAPSHOT/maven-metadata.xml` names the snapshot version
// 4.3-SNAPSHOT of org.acme:lib and the artifact org.acme.lib:4.3-SNAPSHOT at once; the snapshot's level answers, and the artifact's
// only when the snapshot level lists nothing (Q-MVN-30). Unit, milliseconds; four files of a few hundred bytes.
func TestR_MVN_010_ASnapshotFolderIsReadAsItsVersionsLevel(t *testing.T) {
	const folder = "org/acme/lib/4.3-SNAPSHOT/maven-metadata.xml"
	h := newHost()
	mustPut(t, h, "org/acme/lib/4.3-SNAPSHOT/1.0/4.3-SNAPSHOT-1.0.pom", pomOf("org.acme.lib", "4.3-SNAPSHOT", "1.0"), http.StatusCreated, "")
	if doc := string(read(t, h, folder)); !strings.Contains(doc, "<artifactId>4.3-SNAPSHOT</artifactId>") || !strings.Contains(doc, "<version>1.0</version>") {
		t.Fatalf("with no build of org.acme:lib:4.3-SNAPSHOT the folder answers\n%s\nwant the artifact org.acme.lib:4.3-SNAPSHOT's level", doc)
	}
	mustPut(t, h, "org/acme/lib/4.3-SNAPSHOT/lib-4.3-20261213.101500-1.pom", pomOf("org.acme", "lib", "4.3-SNAPSHOT"), http.StatusCreated, "")
	if doc := string(read(t, h, folder)); !strings.Contains(doc, "<buildNumber>1</buildNumber>") || strings.Contains(doc, "<versions>") {
		t.Fatalf("with a build of org.acme:lib:4.3-SNAPSHOT the folder answers\n%s\nwant the snapshot version's level", doc)
	}
}

// TestR_MVN_008_ABaseVersionNameIsTheNewestBuildsFileOfItsKind: `lib-4.3-SNAPSHOT[-c].ext` answers the file of the newest build that
// holds one of that classifier and extension, its .sha1 that file's digest, and 404 when no build holds one. Unit, milliseconds; three
// files of a few dozen bytes.
func TestR_MVN_008_ABaseVersionNameIsTheNewestBuildsFileOfItsKind(t *testing.T) {
	const dir = "org/acme/lib/4.3-SNAPSHOT/"
	h := newHost()
	mustPut(t, h, dir+"lib-4.3-20261213.101500-1.jar", jarOf("build 1"), http.StatusCreated, "")
	mustPut(t, h, dir+"lib-4.3-20261213.101500-1-sources.jar", jarOf("build 1's sources"), http.StatusCreated, "")
	mustPut(t, h, dir+"lib-4.3-20261213.111500-2.jar", jarOf("build 2"), http.StatusCreated, "")
	if got := read(t, h, dir+"lib-4.3-SNAPSHOT.jar"); !bytes.Equal(got, jarOf("build 2")) {
		t.Fatalf("the JAR's name answers %q, want build 2's", got)
	}
	if got := read(t, h, dir+"lib-4.3-SNAPSHOT-sources.jar"); !bytes.Equal(got, jarOf("build 1's sources")) {
		t.Fatalf("the sources' name answers %q, want build 1's", got)
	}
	sum := sha1.Sum(jarOf("build 2")) //nolint:gosec // as above
	if got := string(read(t, h, dir+"lib-4.3-SNAPSHOT.jar.sha1")); got != hex.EncodeToString(sum[:]) {
		t.Fatalf("the JAR name's .sha1 = %q, want build 2's digest", got)
	}
	if r, err := get(h, dir+"lib-4.3-SNAPSHOT-javadoc.jar"); err != nil || r.Code != http.StatusNotFound {
		t.Fatalf("a kind no build holds = %v %v, want 404", r.Code, err)
	}
}

// TestR_MVN_013_ARemovalLeavesTombstonesAndRestoreLiftsThem: the delete of a release's JAR makes its row a tombstone, takes its .asc and
// keeps the version; the delete of its POM takes the version; the trash of a build's last file keeps the build's row and its restore
// names the build in the document again (R-MVN-011). Unit through the storage hooks of the twin, milliseconds; five small files.
func TestR_MVN_013_ARemovalLeavesTombstonesAndRestoreLiftsThem(t *testing.T) {
	ctx := context.Background()
	const jar, pom = "org/acme/lib/1.0/lib-1.0.jar", "org/acme/lib/1.0/lib-1.0.pom"
	h := newHost()
	if err := release("org.acme", "lib", "1.0")(h); err != nil {
		t.Fatal(err)
	}
	mustPut(t, h, jar+".asc", detachSign(t, jarOf("org.acme:lib:1.0")), http.StatusCreated, "")
	if err := h.Remove(ctx, nil, "delete", jar); err != nil {
		t.Fatal(err)
	}
	if f := twinOf(h).files[at(jar)]; !f.Removed || f.SHA256 == ([32]byte{}) {
		t.Fatalf("the JAR's row after its delete is %+v, want a tombstone of its bytes", f)
	}
	if stored(t, h, jar+".asc") {
		t.Fatal("the JAR's .asc stayed after the JAR's delete")
	}
	versionRow(t, h, "1.0")
	if err := h.Remove(ctx, nil, "delete", pom); err != nil {
		t.Fatal(err)
	}
	if vs, _, err := h.Packages().Versions(ctx, h.Ref(), "org.acme:lib"); err != nil || len(vs) != 0 {
		t.Fatalf("org.acme:lib holds %d versions after its last file's delete (%v), want none", len(vs), err)
	}

	const build = "org/acme/lib/4.3-SNAPSHOT/lib-4.3-20261213.101500-1.jar"
	mustPut(t, h, build, jarOf("build 1"), http.StatusCreated, "")
	if err := h.Remove(ctx, nil, "trash", build); err != nil {
		t.Fatal(err)
	}
	if n := len(twinOf(h).builds); n != 1 {
		t.Fatalf("%d build rows after the trash of the build's file, want the 1 a restore needs", n)
	}
	if r, err := get(h, "org/acme/lib/4.3-SNAPSHOT/maven-metadata.xml"); err != nil || r.Code != http.StatusNotFound {
		t.Fatalf("the snapshot's document with its only file in the trash = %v %v, want 404", r.Code, err)
	}
	if err := h.Restore(ctx, nil, build); err != nil {
		t.Fatal(err)
	}
	if doc := string(read(t, h, "org/acme/lib/4.3-SNAPSHOT/maven-metadata.xml")); !strings.Contains(doc, "<buildNumber>1</buildNumber>") {
		t.Fatalf("the snapshot's document after the restore is\n%s\nwant build 1", doc)
	}
}

// TestR_MVN_013_APurgeLeavesAFileDeployedAgain: a JAR the trash took with its .asc, both deployed again before the entry is purged, keep
// their rows and their bytes through the purge of the trashed files, and the purge names neither to its cascade (storage.md Q-STOR-744).
// Unit through the storage hooks of the twin, milliseconds; three small files.
func TestR_MVN_013_APurgeLeavesAFileDeployedAgain(t *testing.T) {
	ctx := context.Background()
	const jar = "org/acme/lib/1.0/lib-1.0.jar"
	h := newHost()
	if err := release("org.acme", "lib", "1.0")(h); err != nil {
		t.Fatal(err)
	}
	sig := detachSign(t, jarOf("org.acme:lib:1.0"))
	mustPut(t, h, jar+".asc", sig, http.StatusCreated, "")
	if err := h.Remove(ctx, nil, "trash", jar); err != nil {
		t.Fatal(err)
	}
	if stored(t, h, jar) || stored(t, h, jar+".asc") {
		t.Fatal("the trash of the JAR left the JAR or its .asc")
	}
	mustPut(t, h, jar, jarOf("org.acme:lib:1.0"), http.StatusCreated, "")
	mustPut(t, h, jar+".asc", sig, http.StatusCreated, "")
	if err := h.Purge(ctx, nil, jar); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{jar, jar + ".asc"} {
		if f, ok := twinOf(h).files[at(p)]; !ok || f.Removed || !stored(t, h, p) {
			t.Errorf("%s after the purge: row %+v (%v), want the live row and the file deployed again", p, f, ok)
		}
	}
}

// TestR_MVN_010_APluginsPrefixSurvivesItsPOMAndTheNewerBuildWins: a version's lead POM keeps the plugin facts the version holds, and
// a JAR's plugin facts replace those of an older build and not those of a newer one. Unit of the pure merge, microseconds.
func TestR_MVN_010_APluginsPrefixSurvivesItsPOMAndTheNewerBuildWins(t *testing.T) {
	held, changed, err := withJAR(nil, &jarFacts{prefix: "acme", name: "Acme", build: 2})
	if err != nil || !changed {
		t.Fatalf("withPlugin on no facts = %v %v", changed, err)
	}
	merged, err := withPOM([]byte(`{"packaging":"maven-plugin","name":"acme-maven-plugin"}`), held)
	if err != nil || !strings.Contains(string(merged), `"goalPrefix":"acme"`) || !strings.Contains(string(merged), `"packaging":"maven-plugin"`) {
		t.Fatalf("withPOM = %s %v, want the POM's facts with the prefix", merged, err)
	}
	if _, changed, err := withJAR(merged, &jarFacts{prefix: "old", build: 1}); err != nil || changed {
		t.Fatalf("an older build's prefix replaced build 2's (%v %v)", changed, err)
	}
	if next, changed, err := withJAR(merged, &jarFacts{prefix: "new", build: 3}); err != nil || !changed || !strings.Contains(string(next), `"goalPrefix":"new"`) {
		t.Fatalf("a newer build's prefix = %s %v %v, want it taken", next, changed, err)
	}
}

// plannedTiers is planned with the walk of the tiers.
type plannedTiers struct {
	planned
	tiers *tiers
}

func (p plannedTiers) Artifact(ctx context.Context, rq *formats.Request, at formats.Path, info formats.PathInfo, w http.ResponseWriter) error {
	return p.tiers.Artifact(ctx, rq, at, info, w)
}

// TestR_MVN_008_ABaseVersionNameIsDecidedAsTheDownloadOfItsBuild: a caller who may read no artifact gets of a snapshot's base-version name
// (and of its checksum file) the status of the build's own name, 404, from a local, a remote and a virtual repository, and nothing is served or
// fetched; the snapshot version's maven-metadata.xml answers (R-MVN-008, R-AUTHZ-010, Q-ARCH-140600). Unit, milliseconds; a file of a few
// dozen bytes.
func TestR_MVN_008_ABaseVersionNameIsDecidedAsTheDownloadOfItsBuild(t *testing.T) {
	const dir, build = "org/acme/kit/2.0-SNAPSHOT/", "org/acme/kit/2.0-SNAPSHOT/kit-2.0-20261213.101500-3.jar"
	for _, class := range []formats.Class{formats.Local, formats.Remote, formats.Virtual} {
		for _, refused := range []bool{false, true} {
			up, walk := kitRemote(), &tiers{}
			up.Docs[dir+"maven-metadata.xml"] = []byte(`<metadata><groupId>org.acme</groupId><artifactId>kit</artifactId>
<version>2.0-SNAPSHOT</version><versioning><snapshot><timestamp>20261213.101500</timestamp><buildNumber>3</buildNumber></snapshot>
<snapshotVersions><snapshotVersion><extension>jar</extension><value>2.0-20261213.101500-3</value></snapshotVersion></snapshotVersions>
</versioning></metadata>`)
			up.Artifacts[build] = jarOf("build 3")
			o := hostOptions()
			o.RefuseArtifacts = refused
			switch class {
			case formats.Remote:
				o.Class, o.RemoteURL, o.Remote = class, kitUpstream, up
			case formats.Virtual:
				// The local member holds the build in the Host's own rows, and the walk of the tiers answers its file.
				o.Class, o.Resolver, o.Remote, o.RepoID = class, plannedTiers{tiers: walk}, up, vLocal.ID
				o.Members = []repository.Repository{{
					ID: strconv.FormatInt(vLocal.ID, 10), Name: vLocal.Name, Class: vLocal.Class, Format: string(ID), Lifecycle: repository.Active, Version: 1,
				}}
			}
			h := newHostOf(o)
			if class != formats.Remote {
				mustPut(t, h, build, jarOf("build 3"), http.StatusCreated, "")
			}
			want := http.StatusOK
			if refused {
				want = http.StatusNotFound
			}
			names := []string{build, dir + "kit-2.0-SNAPSHOT.jar", dir + "kit-2.0-SNAPSHOT.jar.sha1"}
			if class != formats.Local {
				names = names[:2] // the checksum is the upstream's or the engine's, which this fixture has none of
			}
			for _, p := range names {
				resp, err := get(h, p)
				if err != nil || resp.Code != want {
					t.Errorf("%s, artifacts refused %v, %s: %v %v, want %d", class, refused, p, resp.Code, err, want)
				}
				if got := h.ServedPaths(); refused && (len(got) != 0 || len(walk.told) != 0 || slices.Contains(up.Asked(), "artifact "+build)) {
					t.Errorf("%s: %s served %v, asked the members %v and the upstream %v", class, p, got, walk.told, up.Asked())
				}
			}
			for _, a := range h.Authorizations() {
				if a.Target.Path == build && a.Target.Actions[0] == formats.ActionRead && a.Kind != formats.KindArtifact {
					t.Errorf("%s: %s asked the build's file as %s", class, a.Route, a.Kind)
				}
			}
			if class == formats.Virtual {
				continue // its document is the merge's, which TestR_MVN_016 reads
			}
			if resp, err := get(h, dir+"maven-metadata.xml"); err != nil || resp.Code != http.StatusOK {
				t.Errorf("%s, artifacts refused %v: maven-metadata.xml answers %v %v", class, refused, resp.Code, err)
			}
		}
	}
}

// TestR_MAL_013_ABaseVersionNameMeetsTheGatesOfItsBuildsDownload: a build's file asked by its base-version name is a download as by its own
// name: the host's admission is asked once for each and its refusal is the answer; the snapshot version's document asks none (R-MVN-008,
// R-LIM-007, Q-ARCH-140610). Unit, milliseconds; a file of a few dozen bytes.
func TestR_MAL_013_ABaseVersionNameMeetsTheGatesOfItsBuildsDownload(t *testing.T) {
	const dir, build = "org/acme/kit/2.0-SNAPSHOT/", "org/acme/kit/2.0-SNAPSHOT/kit-2.0-20261213.101500-3.jar"
	asked, o := 0, hostOptions()
	o.Admit = func(context.Context, *formats.Request) error {
		asked++
		return errs.E(errs.Forbidden, errs.CodeMalwareFound, "refused")
	}
	h := newHostOf(o)
	mustPut(t, h, build, jarOf("build 3"), http.StatusCreated, "")
	for _, c := range []struct {
		path         string
		status, asks int
	}{{build, http.StatusForbidden, 1}, {dir + "kit-2.0-SNAPSHOT.jar", http.StatusForbidden, 1}, {dir + "maven-metadata.xml", http.StatusOK, 0}} {
		asked = 0
		resp, err := get(h, c.path)
		if err != nil || resp.Code != c.status || asked != c.asks {
			t.Errorf("%s: %v %v, asked %d times, want %d and %d", c.path, resp.Code, err, asked, c.status, c.asks)
		}
	}
}
