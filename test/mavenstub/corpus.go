package mavenstub

import (
	"archive/zip"
	"bytes"
	"strconv"
	"strings"
	"time"
)

// The bytes of the integration areas and of the e2e set: POMs, JARs and documents of a few hundred bytes, the same in every process.

// Path is the path of a version's file: `<g>/<a>/<v>/<a>-<v>[-<classifier>].<ext>`; for a snapshot build v is the folder's snapshot
// version and name the build's version, `4.3-20261213.101500-7`.
func Path(group, artifact, v, name, ext string) string {
	return strings.ReplaceAll(group, ".", "/") + "/" + artifact + "/" + v + "/" + artifact + "-" + name + "." + ext
}

// DocumentPath is the artifact's maven-metadata.xml, or with v a snapshot version's.
func DocumentPath(group, artifact, v string) string {
	p := strings.ReplaceAll(group, ".", "/") + "/" + artifact + "/"
	if v != "" {
		p += v + "/"
	}
	return p + "maven-metadata.xml"
}

// POM is a version's POM of packaging jar.
func POM(group, artifact, v string) []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<project xmlns="http://maven.apache.org/POM/4.0.0">
  <modelVersion>4.0.0</modelVersion>
  <groupId>` + group + `</groupId>
  <artifactId>` + artifact + `</artifactId>
  <version>` + v + `</version>
  <name>` + artifact + `</name>
  <description>A test artifact of the stub.</description>
</project>
`)
}

// JAR is a JAR's bytes: a zip's signature and the seed, which no client of the area opens.
func JAR(seed string) []byte { return []byte("PK\x03\x04 the classes of " + seed) }

// Document is an artifact's maven-metadata.xml over the versions, the newest last, as Maven Central writes one.
func Document(group, artifact string, versions ...string) []byte {
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<metadata>\n  <groupId>" + group + "</groupId>\n  <artifactId>" + artifact +
		"</artifactId>\n  <versioning>\n")
	if n := len(versions); n > 0 {
		b.WriteString("    <latest>" + versions[n-1] + "</latest>\n    <release>" + versions[n-1] + "</release>\n")
	}
	b.WriteString("    <versions>\n")
	for _, v := range versions {
		b.WriteString("      <version>" + v + "</version>\n")
	}
	b.WriteString("    </versions>\n    <lastUpdated>20261201100000</lastUpdated>\n  </versioning>\n</metadata>\n")
	return []byte(b.String())
}

// SnapshotDocument is a snapshot version's maven-metadata.xml naming one build, `<timestamp>-<number>`, for the extensions.
func SnapshotDocument(group, artifact, v, timestamp string, number int, exts ...string) []byte {
	base := strings.TrimSuffix(v, "-SNAPSHOT")
	value := base + "-" + timestamp + "-" + strconv.Itoa(number)
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<metadata modelVersion=\"1.1.0\">\n  <groupId>" + group + "</groupId>\n  <artifactId>" +
		artifact + "</artifactId>\n  <version>" + v + "</version>\n  <versioning>\n    <snapshot>\n      <timestamp>" + timestamp +
		"</timestamp>\n      <buildNumber>" + strconv.Itoa(number) + "</buildNumber>\n    </snapshot>\n    <lastUpdated>20261213101500</lastUpdated>\n" +
		"    <snapshotVersions>\n")
	for _, ext := range exts {
		b.WriteString("      <snapshotVersion>\n        <extension>" + ext + "</extension>\n        <value>" + value +
			"</value>\n        <updated>20261213101500</updated>\n      </snapshotVersion>\n")
	}
	b.WriteString("    </snapshotVersions>\n  </versioning>\n</metadata>\n")
	return []byte(b.String())
}

// LegacyPluginPath is the path of an sbt 1 plugin's release file by its legacy name (formats/maven.md R-MVN-029),
// `<g>/<name>_2.12_1.0/<v>/<name>-<v>.<ext>`, as Maven Central holds sbt-assembly 2.3.1.
func LegacyPluginPath(group, name, v, ext string) string {
	return strings.ReplaceAll(group, ".", "/") + "/" + name + "_2.12_1.0/" + v + "/" + name + "-" + v + "." + ext
}

// PutLegacyPlugin stores an sbt 1 plugin's POM and JAR by their legacy names alone, each with its `.sha1`; the POM names the artifact ID
// without the suffix, as sbt writes it.
func PutLegacyPlugin(s *Server, group, name, v string) {
	s.Put(LegacyPluginPath(group, name, v, "pom"), POM(group, name, v))
	s.Put(LegacyPluginPath(group, name, v, "jar"), JAR(group+":"+name+":"+v))
}

// ── the artifacts of the e2e set maven (cmd/mavenstub) ──────────────────────

// The e2e set's four artifacts, in the group E2EGroup: what a real client resolves through a remote of the stub.
const (
	E2EGroup = "org.stub"
	// E2EParent 1.0 is a POM of packaging pom, the parent of E2EDep's.
	E2EParent = "parent"
	// E2EDep 1.0 is a POM that takes its group and version from E2EParent's, and a JAR.
	E2EDep = "dep"
	// E2ERange has the versions of E2ERangeVersions, a POM and a JAR each, and the artifact's document: `1.+` is 1.2.
	E2ERange = "range"
	// E2EPlugin 1.0 is an sbt 1 plugin under its legacy names alone (LegacyPluginPath, formats/maven.md R-MVN-029): a POM and a JAR that
	// sbt puts on its build's classpath and that holds no plugin.
	E2EPlugin = "sbt-stub"
)

// E2ERangeVersions are E2ERange's versions in Maven's order.
var E2ERangeVersions = []string{"1.0", "1.2", "2.0"}

// zipTime is the time of every entry of a ZipJAR: the same seed gives the same bytes in every process.
var zipTime = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

// ZipJAR is a JAR a client may open: a zip of a manifest and one resource that holds the seed, about 400 bytes.
func ZipJAR(seed string) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range [][2]string{{"META-INF/MANIFEST.MF", "Manifest-Version: 1.0\r\nCreated-By: mavenstub\r\n\r\n"}, {"stub.txt", seed + "\n"}} {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: e[0], Method: zip.Deflate, Modified: zipTime})
		if err == nil {
			_, err = w.Write([]byte(e[1]))
		}
		if err != nil {
			panic(err) // a write into memory
		}
	}
	if err := zw.Close(); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

// SetE2ECorpus stores the e2e set's artifacts, each file with its `.sha1`, and E2ERange's document.
func SetE2ECorpus(s *Server) {
	g := E2EGroup
	s.Put(Path(g, E2EParent, "1.0", "1.0", "pom"), []byte(`<?xml version="1.0" encoding="UTF-8"?>
<project xmlns="http://maven.apache.org/POM/4.0.0">
  <modelVersion>4.0.0</modelVersion>
  <groupId>`+g+`</groupId>
  <artifactId>`+E2EParent+`</artifactId>
  <version>1.0</version>
  <packaging>pom</packaging>
</project>
`))
	s.Put(Path(g, E2EDep, "1.0", "1.0", "pom"), []byte(`<?xml version="1.0" encoding="UTF-8"?>
<project xmlns="http://maven.apache.org/POM/4.0.0">
  <modelVersion>4.0.0</modelVersion>
  <parent>
    <groupId>`+g+`</groupId>
    <artifactId>`+E2EParent+`</artifactId>
    <version>1.0</version>
  </parent>
  <artifactId>`+E2EDep+`</artifactId>
</project>
`))
	s.Put(Path(g, E2EDep, "1.0", "1.0", "jar"), ZipJAR(g+":"+E2EDep+":1.0"))
	for _, v := range E2ERangeVersions {
		s.Put(Path(g, E2ERange, v, v, "pom"), POM(g, E2ERange, v))
		s.Put(Path(g, E2ERange, v, v, "jar"), ZipJAR(g+":"+E2ERange+":"+v))
	}
	s.PutRaw(DocumentPath(g, E2ERange, ""), Document(g, E2ERange, E2ERangeVersions...))
	s.Put(LegacyPluginPath(g, E2EPlugin, "1.0", "pom"), POM(g, E2EPlugin, "1.0"))
	s.Put(LegacyPluginPath(g, E2EPlugin, "1.0", "jar"), ZipJAR(g+":"+E2EPlugin+":1.0"))
}
