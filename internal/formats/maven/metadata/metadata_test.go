package metadata

import (
	"bytes"
	"encoding/xml"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/maven2/layout"
)

var update = flag.Bool("update", false, "write the golden documents of testdata/")

var t0 = time.Date(2026, 12, 13, 10, 15, 0, 0, time.UTC)

// mavenMetadata mirrors Maven's model (maven-repository-metadata's Metadata, model 1.1.0) with the fields a resolver reads.
type mavenMetadata struct {
	XMLName      xml.Name `xml:"metadata"`
	ModelVersion string   `xml:"modelVersion,attr"`
	GroupID      string   `xml:"groupId"`
	ArtifactID   string   `xml:"artifactId"`
	Version      string   `xml:"version"`
	Versioning   *struct {
		Latest      string   `xml:"latest"`
		Release     string   `xml:"release"`
		Versions    []string `xml:"versions>version"`
		LastUpdated string   `xml:"lastUpdated"`
		Snapshot    *struct {
			Timestamp   string `xml:"timestamp"`
			BuildNumber int    `xml:"buildNumber"`
		} `xml:"snapshot"`
		SnapshotVersions []struct {
			Classifier string `xml:"classifier"`
			Extension  string `xml:"extension"`
			Value      string `xml:"value"`
			Updated    string `xml:"updated"`
		} `xml:"snapshotVersions>snapshotVersion"`
	} `xml:"versioning"`
	Plugins []struct {
		Name       string `xml:"name"`
		Prefix     string `xml:"prefix"`
		ArtifactID string `xml:"artifactId"`
	} `xml:"plugins>plugin"`
}

func build(stamp string) layout.Build {
	b, err := layout.ParseBuild(stamp)
	if err != nil {
		panic(err)
	}
	return b
}

func artifact() Document {
	return Document{Artifact: &Artifact{GroupID: "org.acme.tools", ArtifactID: "http-client", Versions: []Version{
		{"4.2.0", t0.Add(-48 * time.Hour)},
		{"4.11-SNAPSHOT", t0},
		{"4.10.0-rc-1", t0.Add(-2 * time.Hour)},
		{"4.1.0", t0.Add(-72 * time.Hour)},
		{"4.2.0", t0.Add(-50 * time.Hour)}, // a second member's row of the same version
	}}}
}

func snapshot() Document {
	b5, b6, b7 := build("20261211.090000-5"), build("20261212.090000-6"), build("20261213.101500-7")
	return Document{Snapshot: &Snapshot{GroupID: "org.acme.tools", ArtifactID: "http-client", Version: "4.11-SNAPSHOT", Files: []BuildFile{
		{"", "jar", b6, b6.Time},
		{"", "pom", b6, b6.Time},
		{"sources", "jar", b6, b6.Time.Add(time.Second)},
		{"bin", "tar.gz", b5, b5.Time},
		{"", "pom", b7, b7.Time},                      // build 7 is mid-deploy: its POM is here,
		{"", "jar", b7, b7.Time.Add(2 * time.Second)}, // its JAR too, its sources not yet
	}}}
}

func group() Document {
	return Document{Plugins: []Plugin{
		{Prefix: "lint", ArtifactID: "lint-maven-plugin", Name: "Lint <Acme> & Co ]]>"},
		{Prefix: "acme", ArtifactID: "acme-maven-plugin", Name: "Acme Maven Plugin"},
		{Prefix: "lint", ArtifactID: "other-lint-maven-plugin"}, // a later member's prefix: the first given stays
		{Prefix: "bare", ArtifactID: "bare-maven-plugin"},
	}}
}

func render(t *testing.T, d Document) []byte {
	t.Helper()
	b, err := Render(d)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestR_MVN_010_TheWriterMatchesItsGoldenDocuments: the three levels equal testdata/'s files, written as Maven 3.10.3's own writer writes
// the same model, and the same rows in reverse order give the same bytes. Unit, three documents of 0.5 to 1.2 KiB.
func TestR_MVN_010_TheWriterMatchesItsGoldenDocuments(t *testing.T) {
	for name, d := range map[string]func() Document{"artifact": artifact, "snapshot": snapshot, "group": group} {
		got := render(t, d())
		path := filepath.Join("testdata", name+".xml")
		if *update {
			if err := os.WriteFile(path, got, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s differs from its golden file:\n%s", name, got)
		}
		r := d()
		if r.Artifact != nil {
			slices.Reverse(r.Artifact.Versions)
		}
		if r.Snapshot != nil {
			slices.Reverse(r.Snapshot.Files)
		}
		if again := render(t, r); name != "group" && !bytes.Equal(again, got) {
			t.Errorf("%s: the same rows in another order give other bytes", name)
		}
	}
}

// TestR_MVN_010_MavensModelReadsEveryLevel: each document decodes into a mirror of Maven's model with the values of Q-MVN-10 and Q-MVN-11;
// an artifact's and a group's level share a document. Unit, documents of under 1.5 KiB.
func TestR_MVN_010_MavensModelReadsEveryLevel(t *testing.T) {
	var m mavenMetadata
	if err := xml.Unmarshal(render(t, artifact()), &m); err != nil {
		t.Fatal(err)
	}
	v := m.Versioning
	if m.ModelVersion != "1.1.0" || m.GroupID != "org.acme.tools" || m.ArtifactID != "http-client" || m.Version != "" ||
		v.Latest != "4.11-SNAPSHOT" || v.Release != "4.10.0-rc-1" || v.LastUpdated != "20261213101500" ||
		!slices.Equal(v.Versions, []string{"4.1.0", "4.2.0", "4.10.0-rc-1", "4.11-SNAPSHOT"}) {
		t.Errorf("artifact: %+v %+v", m, v)
	}

	m = mavenMetadata{}
	if err := xml.Unmarshal(render(t, snapshot()), &m); err != nil {
		t.Fatal(err)
	}
	v = m.Versioning
	if m.Version != "4.11-SNAPSHOT" || v.Snapshot.Timestamp != "20261213.101500" || v.Snapshot.BuildNumber != 7 ||
		v.LastUpdated != "20261213101502" || v.Latest != "" || len(v.Versions) != 0 {
		t.Errorf("snapshot: %+v %+v", m, v)
	}
	var kinds []string
	for _, s := range v.SnapshotVersions {
		kinds = append(kinds, s.Classifier+":"+s.Extension+"="+s.Value+"@"+s.Updated)
	}
	if want := []string{
		":jar=4.11-20261213.101500-7@20261213101502",
		":pom=4.11-20261213.101500-7@20261213101500",
		"bin:tar.gz=4.11-20261211.090000-5@20261211090000",
		"sources:jar=4.11-20261212.090000-6@20261212090001",
	}; !slices.Equal(kinds, want) {
		t.Errorf("snapshotVersions = %q, want %q", kinds, want)
	}

	both := artifact()
	both.Plugins = group().Plugins
	m = mavenMetadata{}
	if err := xml.Unmarshal(render(t, both), &m); err != nil {
		t.Fatal(err)
	}
	if m.Versioning.Latest != "4.11-SNAPSHOT" || len(m.Plugins) != 3 || m.Plugins[0].Prefix != "acme" || m.Plugins[1].Name != "" ||
		m.Plugins[2].Name != "Lint <Acme> & Co ]]>" || m.Plugins[2].ArtifactID != "lint-maven-plugin" {
		t.Errorf("artifact and group: %+v", m)
	}

	only := Document{Artifact: &Artifact{GroupID: "g", ArtifactID: "a", Versions: []Version{{"1.0-SNAPSHOT", t0}}}}
	if got := string(render(t, only)); strings.Contains(got, "<release>") {
		t.Errorf("a snapshot is no release:\n%s", got)
	}
}

// TestR_MVN_010_ADocumentWithNothingOrWithWhatNoDocumentCarriesIsRefused. Unit.
func TestR_MVN_010_ADocumentWithNothingOrWithWhatNoDocumentCarriesIsRefused(t *testing.T) {
	empty := []Document{{}, {Artifact: &Artifact{GroupID: "g", ArtifactID: "a"}}, {Snapshot: &Snapshot{GroupID: "g", ArtifactID: "a"}}}
	for _, d := range empty {
		if _, err := Render(d); !errors.Is(err, ErrEmpty) {
			t.Errorf("Render(%+v): %v, want ErrEmpty", d, err)
		}
	}
	b := build("20261213.101500-7")
	vs := []Version{{"1.0", t0}}
	files := []BuildFile{{"", "jar", b, t0}}
	invalid := []Document{
		{Artifact: &Artifact{GroupID: "g", ArtifactID: "a", Versions: vs}, Snapshot: &Snapshot{GroupID: "g", ArtifactID: "a", Version: "1-SNAPSHOT", Files: files}},
		{Artifact: &Artifact{GroupID: "g", ArtifactID: "a", Versions: []Version{{"1.0.", t0}}}},
		{Artifact: &Artifact{GroupID: "g<", ArtifactID: "a", Versions: vs}},
		{Artifact: &Artifact{ArtifactID: "a", Versions: vs}},
		{Snapshot: &Snapshot{GroupID: "g", ArtifactID: "a", Version: "1.0", Files: files}},
		{Snapshot: &Snapshot{GroupID: "g", ArtifactID: "a", Version: "1-SNAPSHOT", Files: []BuildFile{{"", "jar", layout.Build{}, t0}}}},
		{Snapshot: &Snapshot{GroupID: "g", ArtifactID: "a", Version: "1-SNAPSHOT", Files: []BuildFile{{"", "", b, t0}}}},
		{Snapshot: &Snapshot{GroupID: "g", ArtifactID: "a", Version: "1-SNAPSHOT", Files: []BuildFile{{"a&b", "jar", b, t0}}}},
		{Plugins: []Plugin{{Prefix: "", ArtifactID: "x-maven-plugin"}}},
		{Plugins: []Plugin{{Prefix: "x", ArtifactID: "x-maven-plugin", Name: "bell \a"}}},
		{Plugins: []Plugin{{Prefix: "x\xff", ArtifactID: "x-maven-plugin"}}},
	}
	for _, d := range invalid {
		if _, err := Render(d); !errors.Is(err, ErrInvalid) {
			t.Errorf("Render(%+v): %v, want ErrInvalid", d, err)
		}
	}
}

// TestR_MVN_008_TheBaseVersionNameReadsTheNewestBuildOfItsKind. Unit.
func TestR_MVN_008_TheBaseVersionNameReadsTheNewestBuildOfItsKind(t *testing.T) {
	files := snapshot().Snapshot.Files
	for _, c := range []struct {
		classifier, extension, want string
	}{{"", "jar", "20261213.101500-7"}, {"sources", "jar", "20261212.090000-6"}, {"bin", "tar.gz", "20261211.090000-5"}} {
		f, ok := Newest(files, c.classifier, c.extension)
		if !ok || f.Build.String() != c.want {
			t.Errorf("Newest(%q, %q) = %+v, %v; want %s", c.classifier, c.extension, f, ok, c.want)
		}
	}
	if _, ok := Newest(files, "javadoc", "jar"); ok {
		t.Error("no build has a javadoc JAR")
	}
	b := build("20261213.101500-7")
	if f, _ := Newest([]BuildFile{{"", "jar", b, t0}, {"", "jar", b, t0.Add(time.Second)}}, "", "jar"); !f.Updated.Equal(t0.Add(time.Second)) {
		t.Error("one build's file twice: the later stored")
	}
}
