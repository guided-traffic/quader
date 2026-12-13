//go:build integration

package mavenlocal

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/packages/view"
)

// fileView is what the test reads of an entry of the metadata member files.
type fileView struct {
	Path  string `json:"path"`
	Build string `json:"build"`
	Size  int64  `json:"size"`
}

// versionMetadata is what the test reads of a version page's metadata.
type versionMetadata struct {
	Kind         string          `json:"kind"`
	Java         string          `json:"java"`
	Dependencies json.RawMessage `json:"dependencies"`
	Files        []fileView      `json:"files"`
}

// metadata reads the metadata of a version's page as carol, a reader.
func (e *env) metadata(t *testing.T, page string) versionMetadata {
	t.Helper()
	a := e.st.Do(e.r, http.MethodGet, page, e.tokC, nil)
	var v struct {
		Metadata versionMetadata `json:"metadata"`
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &v) != nil {
		t.Fatalf("%s: %d %s", page, a.Status, a.Body)
	}
	return v.Metadata
}

// classJAR is a JAR of one class of a major class-file version, under 300 bytes.
func classJAR(t *testing.T, major uint16) []byte {
	t.Helper()
	class := binary.BigEndian.AppendUint32(nil, 0xCAFEBABE)
	class = binary.BigEndian.AppendUint16(class, 0)
	class = binary.BigEndian.AppendUint16(class, major)
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, err := z.Create("org/acme/Facts.class")
	if err == nil {
		_, err = w.Write(append(class, 0, 2, 1, 0, 1, 'A'))
	}
	if err == nil {
		err = z.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// aVersionsFactsReachThePlatform: a deploy writes the rows the platform reads of a version, the Java its main JAR's classes need
// (package_runtimes) and its dependencies by scope (who uses a package in "Used by"); the version's page reads the POM's facts and the
// files with their sizes, a snapshot version's newest build per file kind; the search finds a version by its description
// (R-MVN-021, R-MVN-023). The unit tests run the same through the twin; this case runs the store's SQL. About a dozen requests of files
// below 600 bytes.
func aVersionsFactsReachThePlatform(t *testing.T, e *env) {
	const dir = "org/acme/facts/"
	jar := classJAR(t, 61)
	core := "org/acme/core/1.0/core-1.0"
	status(t, e.put(e.tokA, core+".pom", pomOf("core", "1.0", "jar")), http.StatusCreated, "")
	facts := strings.Replace(string(pomOf("facts", "1.0", "jar")), "</packaging>", `</packaging>
  <description>Reads stored facts</description>
  <dependencies>
    <dependency><groupId>org.acme</groupId><artifactId>core</artifactId><version>[1.0,2.0)</version></dependency>
    <dependency><groupId>org.junit</groupId><artifactId>junit-bom</artifactId><version>5.13.4</version><scope>test</scope></dependency>
  </dependencies>`, 1)
	status(t, e.put(e.tokA, dir+"1.0/facts-1.0.pom", []byte(facts)), http.StatusCreated, "")
	status(t, e.put(e.tokA, dir+"1.0/facts-1.0.jar", jar), http.StatusCreated, "")
	sources := []byte("PK\x03\x04 sources")
	status(t, e.put(e.tokA, dir+"1.0/facts-1.0-sources.jar", sources), http.StatusCreated, "")

	if got := e.st.Text(`SELECT string_agg(rt.product || ' ' || rt.declared, '; ') FROM package_runtimes rt
		JOIN package_versions pv ON pv.id = rt.version_id JOIN packages p ON p.id = pv.package_id WHERE p.name = 'org.acme:facts'`); got != "eclipse-temurin 17" {
		t.Errorf("the runtimes of org.acme:facts 1.0: %q", got)
	}
	used := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+url.PathEscape(view.ID("maven", "org.acme:core"))+"/versions/1.0/dependents", e.tokC, nil)
	if body := string(used.Body); used.Status != http.StatusOK || !strings.Contains(body, `"name":"org.acme:facts"`) ||
		!strings.Contains(body, `"kind":"compile"`) || !strings.Contains(body, `"holds":"yes"`) {
		t.Errorf("the users of org.acme:core 1.0: %d %s", used.Status, body)
	}

	page := "/api/v1/packages/" + url.PathEscape(view.ID("maven", "org.acme:facts")) + "/versions/"
	md := e.metadata(t, page+"1.0")
	if md.Kind != "maven-artifact" || md.Java != "17" || !strings.Contains(string(md.Dependencies), `"scope":"test"`) {
		t.Errorf("the version's page: kind %q, java %q, dependencies %s", md.Kind, md.Java, md.Dependencies)
	}
	want := []fileView{
		{Path: dir + "1.0/facts-1.0.pom", Size: int64(len(facts))},
		{Path: dir + "1.0/facts-1.0.jar", Size: int64(len(jar))},
		{Path: dir + "1.0/facts-1.0-sources.jar", Size: int64(len(sources))},
	}
	if !slices.Equal(md.Files, want) {
		t.Errorf("the version's files %+v, want %+v", md.Files, want)
	}

	snap := dir + "2.0-SNAPSHOT/facts-2.0-"
	for _, b := range []string{"20261213.101500-1", "20261213.111500-2"} {
		status(t, e.put(e.tokA, snap+b+".pom", pomOf("facts", "2.0-SNAPSHOT", "jar")), http.StatusCreated, "")
	}
	status(t, e.put(e.tokA, snap+"20261213.101500-1.jar", jar), http.StatusCreated, "")
	got := e.metadata(t, page+"2.0-SNAPSHOT").Files
	if len(got) != 2 || got[0].Path != snap+"20261213.111500-2.pom" || got[0].Build != "20261213.111500-2" ||
		got[1].Path != snap+"20261213.101500-1.jar" || got[1].Size != int64(len(jar)) {
		t.Errorf("the snapshot's files %+v, want the newest build's per kind", got)
	}

	if l := e.st.Do(e.r, http.MethodGet, "/api/v1/packages?format=maven&q=stored", e.tokC, nil); !strings.Contains(string(l.Body), `"name":"org.acme:facts"`) {
		t.Errorf("the search by description: %d %s", l.Status, l.Body)
	}
}
