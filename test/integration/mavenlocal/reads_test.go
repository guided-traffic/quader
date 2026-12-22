//go:build integration

package mavenlocal

import (
	"archive/zip"
	"bytes"
	"crypto/md5" //nolint:gosec // Maven's checksum files are SHA-1 and MD5; nothing here relies on them for security
	"encoding/hex"
	"encoding/xml"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// The coordinates of the area's documents: a release and two snapshot builds of org.acme:app, and a plugin of the group org.acme.
const (
	appDir   = "org/acme/app/"
	snapDir  = appDir + "2.0-SNAPSHOT/"
	build1   = "app-2.0-20261213.101500-1"
	build2   = "app-2.0-20261213.111500-2"
	release  = appDir + "1.0/app-1.0"
	plugin   = "org/acme/acme-maven-plugin/1.0/acme-maven-plugin-1.0"
	groupDoc = "org/acme/maven-metadata.xml"
)

// document is what the test reads of a maven-metadata.xml, Maven's model 1.1.0.
type document struct {
	Version    string `xml:"version"`
	Versioning struct {
		Latest   string   `xml:"latest"`
		Release  string   `xml:"release"`
		Versions []string `xml:"versions>version"`
		Snapshot struct {
			Timestamp   string `xml:"timestamp"`
			BuildNumber int    `xml:"buildNumber"`
		} `xml:"snapshot"`
		SnapshotVersions []struct {
			Classifier string `xml:"classifier"`
			Extension  string `xml:"extension"`
			Value      string `xml:"value"`
		} `xml:"snapshotVersions>snapshotVersion"`
	} `xml:"versioning"`
	Plugins []struct {
		Name       string `xml:"name"`
		Prefix     string `xml:"prefix"`
		ArtifactID string `xml:"artifactId"`
	} `xml:"plugins>plugin"`
}

// pomOf is the POM of org.acme:<artifact> at version v with a packaging, a few hundred bytes.
func pomOf(artifact, v, packaging string) []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<project xmlns="http://maven.apache.org/POM/4.0.0">
  <modelVersion>4.0.0</modelVersion>
  <groupId>org.acme</groupId>
  <artifactId>` + artifact + `</artifactId>
  <version>` + v + `</version>
  <packaging>` + packaging + `</packaging>
  <name>Acme ` + artifact + `</name>
</project>
`)
}

// pluginJAR is a plugin's JAR of about 300 bytes: its descriptor with the goal prefix acme.
func pluginJAR(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, err := z.Create("META-INF/maven/plugin.xml")
	if err == nil {
		_, err = w.Write([]byte("<plugin><name>Acme Maven Plugin</name><goalPrefix>acme</goalPrefix></plugin>"))
	}
	if err == nil {
		err = z.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// read reads a document as carol, a reader, and checks its checksum files and its ETag's 304.
func (e *env) read(t *testing.T, p string) document {
	t.Helper()
	a := e.get(e.tokC, p)
	if a.Status != http.StatusOK || a.Header.Get("Content-Type") != "text/xml" || a.Header.Get("ETag") == "" {
		t.Fatalf("%s: %d %s %q", p, a.Status, a.Header.Get("Content-Type"), a.Body)
	}
	if s := e.get(e.tokC, p+".sha1"); s.Status != http.StatusOK || !bytes.Equal(s.Body, sha1Hex(a.Body)) {
		t.Fatalf("%s.sha1: %d %q, want the SHA-1 of the document's bytes", p, s.Status, s.Body)
	}
	sum := md5.Sum(a.Body) //nolint:gosec // see the import
	if s := e.get(e.tokC, p+".md5"); s.Status != http.StatusOK || string(s.Body) != hex.EncodeToString(sum[:]) {
		t.Fatalf("%s.md5: %d %q, want the MD5 of the document's bytes", p, s.Status, s.Body)
	}
	if n := e.send(http.MethodGet, base+p, e.tokC, nil, "If-None-Match", a.Header.Get("ETag")); n.Status != http.StatusNotModified {
		t.Fatalf("%s with its ETag: %d, want 304", p, n.Status)
	}
	var d document
	if err := xml.Unmarshal(a.Body, &d); err != nil {
		t.Fatalf("%s: %v\n%s", p, err, a.Body)
	}
	return d
}

// snapshotValues are the snapshot document's values per classifier and extension, "-sources.jar" for a classified one.
func (d document) snapshotValues() map[string]string {
	out := map[string]string{}
	for _, s := range d.Versioning.SnapshotVersions {
		k := "." + s.Extension
		if s.Classifier != "" {
			k = "-" + s.Classifier + k
		}
		out[k] = s.Value
	}
	return out
}

// documentsOfTwoBuilds: a release and two snapshot builds, the second without sources, deployed as mvn deploy sends them; the snapshot
// version's document names the newest build and, per file kind, the newest build that has one; the artifact's document lists both
// versions; the group's names the plugin's prefix; each answers 304 to its ETag and has the checksum files of its bytes; a base-version
// name reads the newest build's file and its checksum. About twenty-five requests of files below 400 bytes.
func documentsOfTwoBuilds(t *testing.T, e *env) {
	deploy := func(p string, body []byte) {
		t.Helper()
		status(t, e.put(e.tokA, p, body), http.StatusCreated, "")
	}
	jar1, jar2, sources1 := []byte("PK\x03\x04 build 1 of app"), []byte("PK\x03\x04 build 2 of app"), []byte("PK\x03\x04 sources of build 1")
	deploy(release+".jar", []byte("PK\x03\x04 app 1.0"))
	deploy(release+".pom", pomOf("app", "1.0", "jar"))
	deploy(release+".jar.asc", []byte("-----BEGIN PGP SIGNATURE-----\n\niQ==\n-----END PGP SIGNATURE-----\n"))
	deploy(snapDir+build1+".pom", pomOf("app", "2.0-SNAPSHOT", "jar"))
	deploy(snapDir+build1+".jar", jar1)
	deploy(snapDir+build1+"-sources.jar", sources1)
	deploy(snapDir+build2+".pom", pomOf("app", "2.0-SNAPSHOT", "jar"))
	deploy(snapDir+build2+".jar", jar2)
	deploy(plugin+".pom", pomOf("acme-maven-plugin", "1.0", "maven-plugin"))
	deploy(plugin+".jar", pluginJAR(t))

	t.Run("the snapshot version's document", func(t *testing.T) {
		e := e.at(t)
		d := e.read(t, snapDir+"maven-metadata.xml")
		want := map[string]string{".pom": "2.0-20261213.111500-2", ".jar": "2.0-20261213.111500-2", "-sources.jar": "2.0-20261213.101500-1"}
		if got := d.snapshotValues(); d.Version != "2.0-SNAPSHOT" || d.Versioning.Snapshot.BuildNumber != 2 ||
			d.Versioning.Snapshot.Timestamp != "20261213.111500" || !maps.Equal(got, want) {
			t.Fatalf("the snapshot document: %+v, values %v", d, got)
		}
	})

	t.Run("the artifact's and the group's document", func(t *testing.T) {
		e := e.at(t)
		d := e.read(t, appDir+"maven-metadata.xml")
		if !slices.Equal(d.Versioning.Versions, []string{"1.0", "2.0-SNAPSHOT"}) || d.Versioning.Latest != "2.0-SNAPSHOT" || d.Versioning.Release != "1.0" {
			t.Fatalf("the artifact's document: %+v", d.Versioning)
		}
		g := e.read(t, groupDoc)
		if len(g.Plugins) != 1 || g.Plugins[0].Prefix != "acme" || g.Plugins[0].ArtifactID != "acme-maven-plugin" || g.Plugins[0].Name != "Acme acme-maven-plugin" {
			t.Fatalf("the group's document: %+v", g.Plugins)
		}
		status(t, e.get("", appDir+"maven-metadata.xml"), http.StatusUnauthorized, "")
		status(t, e.get(e.tokC, "org/acme/none/maven-metadata.xml"), http.StatusNotFound, "not_found")
	})

	t.Run("a base-version name reads the newest build that has the file", func(t *testing.T) {
		e := e.at(t)
		for name, body := range map[string][]byte{"app-2.0-SNAPSHOT.jar": jar2, "app-2.0-SNAPSHOT-sources.jar": sources1} {
			if a := e.get(e.tokC, snapDir+name); a.Status != http.StatusOK || !bytes.Equal(a.Body, body) {
				t.Fatalf("%s: %d %q, want %q", name, a.Status, a.Body, body)
			}
		}
		if a := e.get(e.tokC, snapDir+"app-2.0-SNAPSHOT.jar.sha1"); a.Status != http.StatusOK || !bytes.Equal(a.Body, sha1Hex(jar2)) {
			t.Fatalf("the base-version name's .sha1: %d %q", a.Status, a.Body)
		}
		status(t, e.get(e.tokC, snapDir+"app-2.0-SNAPSHOT-javadoc.jar"), http.StatusNotFound, "not_found")
	})
}

// aRemoval: the delete of a release's JAR through /files/ takes its .asc and leaves the version, which its POM holds; the delete of the
// POM takes the version, and the artifact's document drops it; the path then takes its own bytes again and no others; the delete of the
// newest build's files makes the snapshot document name the build before it, and the build's row goes. About fifteen requests, and
// fourteen of filesDeletedApart before them.
func aRemoval(t *testing.T, e *env) {
	filesDeletedApart(t, e)
	// A tombstone and a build row that goes are what a permanent removal leaves; the trash keeps them (storage.md R-STOR-022).
	e.st.Exec(`UPDATE storage_settings SET trash_enabled = false WHERE id = 1`)
	defer e.st.Exec(`UPDATE storage_settings SET trash_enabled = true WHERE id = 1`)
	del := func(p string) {
		t.Helper()
		if a := e.send(http.MethodDelete, files+p, e.tokA, nil); a.Status != http.StatusNoContent {
			t.Fatalf("the delete of %s: %d %s", p, a.Status, a.Body)
		}
	}
	versions := func() []string {
		t.Helper()
		return e.read(t, appDir+"maven-metadata.xml").Versioning.Versions
	}
	jar := []byte("PK\x03\x04 app 1.0")

	del(release + ".jar")
	status(t, e.get(e.tokC, release+".jar.asc"), http.StatusNotFound, "not_found")
	if got := versions(); !slices.Equal(got, []string{"1.0", "2.0-SNAPSHOT"}) {
		t.Fatalf("after the JAR the versions are %v: the POM still holds 1.0", got)
	}
	del(release + ".pom")
	if got := versions(); !slices.Equal(got, []string{"2.0-SNAPSHOT"}) {
		t.Fatalf("after the POM the versions are %v", got)
	}
	n := e.st.Number(`SELECT count(*) FROM package_versions pv JOIN packages p ON p.id = pv.package_id JOIN repositories r ON r.id = p.repo_id
		WHERE r.key = $1 AND p.name = 'org.acme:app' AND pv.version = '1.0' AND pv.trashed_at IS NULL`, repo)
	if n != 0 {
		t.Fatalf("the version 1.0 has %d rows after its last file", n)
	}
	status(t, e.put(e.tokA, release+".jar", []byte("PK\x03\x04 other classes")), http.StatusConflict, "maven_file_exists")
	status(t, e.put(e.tokA, release+".jar", jar), http.StatusCreated, "")
	if got := versions(); !slices.Equal(got, []string{"1.0", "2.0-SNAPSHOT"}) {
		t.Fatalf("after the JAR's own bytes again the versions are %v", got)
	}

	del(snapDir + build2 + ".jar")
	del(snapDir + build2 + ".pom")
	d := e.read(t, snapDir+"maven-metadata.xml")
	if d.Versioning.Snapshot.BuildNumber != 1 || d.snapshotValues()[".jar"] != "2.0-20261213.101500-1" {
		t.Fatalf("after build 2's files the snapshot document is %+v", d.Versioning)
	}
	builds := e.st.Number(`SELECT count(*) FROM maven_builds b JOIN repositories r ON r.id = b.repo_id
		WHERE r.key = $1 AND b.artifact_id = 'app' AND b.number = 2`, repo)
	if builds != 0 {
		t.Fatalf("build 2 keeps %d rows after its last file", builds)
	}
}

// filesDeletedApart: the POM and the JAR of a version go to the trash can one after the other, the POM is purged and the JAR restored. The
// release has its version row again, and the snapshot build its row, which gives the next build its number. The POM is deployed again.
func filesDeletedApart(t *testing.T, e *env) {
	for _, c := range []struct{ file, row string }{
		{release, `SELECT count(*) FROM package_versions pv JOIN packages p ON p.id = pv.package_id JOIN repositories r ON r.id = p.repo_id
			WHERE r.key = $1 AND p.name = 'org.acme:app' AND pv.version = '1.0' AND pv.trashed_at IS NULL`},
		{snapDir + build2, `SELECT count(*) FROM maven_builds b JOIN repositories r ON r.id = b.repo_id
			WHERE r.key = $1 AND b.artifact_id = 'app' AND b.number = 2`},
	} {
		pom := e.get(e.tokC, c.file+".pom")
		status(t, pom, http.StatusOK, "")
		for _, ext := range []string{".pom", ".jar"} {
			status(t, e.send(http.MethodDelete, files+c.file+ext, e.tokA, nil), http.StatusNoContent, "")
		}
		if a := e.st.Do(e.r, http.MethodDelete, "/api/v1/trash-can/items?repository="+project+"/"+repo+"&path="+c.file+".pom", e.tokA, nil); a.Status != http.StatusNoContent {
			t.Fatalf("the purge of the POM: %d %s", a.Status, a.Body)
		}
		if a := e.st.Do(e.r, http.MethodPost, "/api/v1/trash-can/restorations", e.tokA, map[string]any{
			"source": map[string]string{"repository": project + "/" + repo, "path": c.file + ".jar"},
		}); a.Status != http.StatusOK || !strings.Contains(string(a.Body), `"restored":1`) && !strings.Contains(string(a.Body), `"restored":2`) {
			t.Fatalf("the restore of the JAR: %d %s", a.Status, a.Body)
		}
		if n := e.st.Number(c.row, repo); n != 1 {
			t.Errorf("%s has %d rows after its POM was purged and its JAR restored, want 1", c.file, n)
		}
		status(t, e.put(e.tokA, c.file+".pom", pom.Body), http.StatusCreated, "")
	}
}
