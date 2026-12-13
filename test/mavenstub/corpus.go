package mavenstub

import (
	"strconv"
	"strings"
)

// The bytes of the area mavenremote: POMs, JARs and documents of a few hundred bytes, the same in every process.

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
