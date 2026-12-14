package metadata

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/maven2/layout"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// versionsOf are the versions an artifact's level is rendered from.
func versionsOf(a *Artifact) []string {
	out := make([]string, len(a.Versions))
	for i, v := range a.Versions {
		out[i] = v.Version
	}
	return out
}

// TestR_MVN_014_AnUpstreamsDocumentIsReadAsMavenReadsIt: Read takes the writer's own documents of every level back, an upstream's document with
// what Quader's writer could not carry left out (a version that is no version, a repeated one, a snapshot entry of another base version,
// a plugin without a prefix), a Maven 2 snapshot document without snapshotVersions, and refuses a body that is no metadata document.
// Microseconds; documents of a few hundred bytes.
func TestR_MVN_014_AnUpstreamsDocumentIsReadAsMavenReadsIt(t *testing.T) {
	l := untrusted.DefaultLimits()
	for name, d := range map[string]func() Document{"artifact": artifact, "snapshot": snapshot, "group": group} {
		doc := d()
		u, err := Read(render(t, doc), l)
		switch {
		case err != nil:
			t.Errorf("%s: %v", name, err)
		case doc.Artifact != nil && len(u.Versions) != len(slices.Compact(slices.Sorted(slices.Values(versionsOf(doc.Artifact))))):
			t.Errorf("%s: read %v back", name, u.Versions)
		case doc.Snapshot != nil && (u.Snapshot == nil || len(u.Snapshot.Files) == 0):
			t.Errorf("%s: read no snapshot level back", name)
		case len(doc.Plugins) > 0 && len(u.Plugins) == 0:
			t.Errorf("%s: read no plugins back", name)
		}
	}

	u, err := Read([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<metadata>
  <groupId>org.acme</groupId>
  <artifactId>lib</artifactId>
  <versioning>
    <latest>2.0</latest>
    <versions>
      <version>1.0</version>
      <version> 2.0 </version>
      <version>1.0</version>
      <version>not a/version</version>
    </versions>
    <lastUpdated>20261201100000</lastUpdated>
  </versioning>
  <plugins>
    <plugin><name>Acme</name><prefix>acme</prefix><artifactId>acme-maven-plugin</artifactId></plugin>
    <plugin><prefix></prefix><artifactId>no-prefix</artifactId></plugin>
  </plugins>
</metadata>`), l)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(u.Versions, []string{"1.0", "2.0"}) || u.GroupID != "org.acme" || u.ArtifactID != "lib" {
		t.Errorf("read %+v, want the versions 1.0 and 2.0 of org.acme:lib", u)
	}
	if !u.LastUpdated.Equal(time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)) || u.Snapshot != nil {
		t.Errorf("lastUpdated %v, snapshot %+v", u.LastUpdated, u.Snapshot)
	}
	if len(u.Plugins) != 1 || u.Plugins[0] != (Plugin{Prefix: "acme", ArtifactID: "acme-maven-plugin", Name: "Acme"}) {
		t.Errorf("plugins %+v", u.Plugins)
	}

	s, err := Read([]byte(`<metadata><groupId>org.acme</groupId><artifactId>lib</artifactId><version>4.3-SNAPSHOT</version>
<versioning><snapshot><timestamp>20261213.101500</timestamp><buildNumber>7</buildNumber></snapshot>
<snapshotVersions>
  <snapshotVersion><extension>jar</extension><value>4.3-20261213.101500-7</value><updated>20261213101500</updated></snapshotVersion>
  <snapshotVersion><classifier>sources</classifier><extension>jar</extension><value>4.3-20261212.090000-6</value></snapshotVersion>
  <snapshotVersion><extension>pom</extension><value>4.2-20261213.101500-7</value></snapshotVersion>
</snapshotVersions></versioning></metadata>`), l)
	if err != nil {
		t.Fatal(err)
	}
	b7, _ := layout.ParseBuild("20261213.101500-7")
	b6, _ := layout.ParseBuild("20261212.090000-6")
	if got, ok := s.SnapshotBuild("", "jar"); !ok || got != b7 {
		t.Errorf("the main JAR's build %v %v, want %v", got, ok, b7)
	}
	if got, ok := s.SnapshotBuild("sources", "jar"); !ok || got != b6 {
		t.Errorf("the sources' build %v %v, want %v", got, ok, b6)
	}
	if _, ok := s.SnapshotBuild("", "pom"); ok {
		t.Error("a POM of another base version names a build")
	}

	m2, err := Read([]byte(`<metadata><version>4.3-SNAPSHOT</version><versioning><snapshot><timestamp>20261213.101500</timestamp>`+
		`<buildNumber>7</buildNumber></snapshot></versioning></metadata>`), l)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := m2.SnapshotBuild("javadoc", "jar"); !ok || got != b7 {
		t.Errorf("Maven 2's document names %v %v for every file, want %v", got, ok, b7)
	}

	for _, bad := range []string{"", "<html><body>Not found</body></html>", "<metadata><versioning>", strings.Repeat("x", 64)} {
		if _, err := Read([]byte(bad), l); !errors.Is(err, ErrInvalid) {
			t.Errorf("Read(%.20q) = %v, want ErrInvalid", bad, err)
		}
	}
}
