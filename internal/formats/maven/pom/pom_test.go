package pom

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/maven2/layout"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

func read(t *testing.T, doc string) (*Project, error) {
	t.Helper()
	return Read(strings.NewReader(doc), untrusted.DefaultLimits())
}

func coordinates(t *testing.T, doc string) layout.Coordinates {
	t.Helper()
	p, err := read(t, doc)
	if err != nil {
		t.Fatalf("Read: %v\n%s", err, doc)
	}
	c, err := p.Coordinates()
	if err != nil {
		t.Fatalf("Coordinates: %v\n%s", err, doc)
	}
	return c
}

const full = `<?xml version="1.0" encoding="UTF-8"?>
<project xmlns="http://maven.apache.org/POM/4.0.0" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"
    xsi:schemaLocation="http://maven.apache.org/POM/4.0.0 https://maven.apache.org/xsd/maven-4.0.0.xsd">
  <modelVersion>4.0.0</modelVersion>
  <groupId>
    org.acme.tools
  </groupId>
  <artifactId>http-client</artifactId>
  <version>4.2.0</version>
  <packaging>jar</packaging>
  <name>Acme HTTP client</name>
  <description>A client &amp; its tests.</description>
  <url>https://acme.example.com/http-client</url>
  <licenses>
    <license><name>Apache-2.0</name><url>https://www.apache.org/licenses/LICENSE-2.0.txt</url></license>
    <license><name>MIT</name></license>
  </licenses>
  <scm>
    <connection>scm:git:https://git.example.com/acme/http-client.git</connection>
    <developerConnection>scm:git:ssh://git@git.example.com/acme/http-client.git</developerConnection>
    <url>https://git.example.com/acme/http-client</url>
    <tag>v4.2.0</tag>
  </scm>
  <properties>
    <netty.version>4.1.115.Final</netty.version>
    <netty.version>4.1.116.Final</netty.version>
  </properties>
  <dependencyManagement><dependencies><dependency>
    <groupId>org.managed</groupId><artifactId>only-managed</artifactId><version>1</version>
  </dependency></dependencies></dependencyManagement>
  <dependencies>
    <dependency><groupId>io.netty</groupId><artifactId>netty-handler</artifactId><version>${netty.version}</version></dependency>
    <dependency>
      <groupId>${project.groupId}</groupId><artifactId>http-core</artifactId><version>[4.0,5.0)</version>
      <classifier>tests</classifier><type>test-jar</type><scope>test</scope><optional> true </optional>
    </dependency>
  </dependencies>
  <build><plugins><plugin><groupId>org.apache.maven.plugins</groupId><artifactId>maven-jar-plugin</artifactId>
    <version>3.4.2</version></plugin></plugins></build>
</project>`

// TestR_MVN_007_APOMIsReadAsMavenReadsIt: a POM with every field Quader reads, trimmed; the dependencies of <dependencies> only; a
// property given twice is the later. Unit, a POM of 2 KiB.
func TestR_MVN_007_APOMIsReadAsMavenReadsIt(t *testing.T) {
	p, err := read(t, full)
	if err != nil {
		t.Fatal(err)
	}
	want := &Project{
		GroupID: "org.acme.tools", ArtifactID: "http-client", Version: "4.2.0", Packaging: "jar",
		Name: "Acme HTTP client", Description: "A client & its tests.", URL: "https://acme.example.com/http-client",
		Licenses: []License{{"Apache-2.0", "https://www.apache.org/licenses/LICENSE-2.0.txt"}, {"MIT", ""}},
		SCM: &SCM{
			"scm:git:https://git.example.com/acme/http-client.git", "scm:git:ssh://git@git.example.com/acme/http-client.git",
			"https://git.example.com/acme/http-client", "v4.2.0",
		},
		Dependencies: []Dependency{
			{GroupID: "io.netty", ArtifactID: "netty-handler", Version: "${netty.version}"},
			{
				GroupID: "${project.groupId}", ArtifactID: "http-core", Version: "[4.0,5.0)", Type: "test-jar", Classifier: "tests",
				Scope: "test", Optional: true,
			},
		},
		Properties: map[string]string{"netty.version": "4.1.116.Final"},
	}
	if !reflect.DeepEqual(p, want) {
		t.Errorf("Read =\n%+v\nwant\n%+v", p, want)
	}
	for in, out := range map[string]string{"${netty.version}": "4.1.116.Final", "${project.groupId}": "org.acme.tools", "a${": "a${"} {
		if got, err := p.Resolve(in); err != nil || got != out {
			t.Errorf("Resolve(%q) = %q, %v; want %q", in, got, err, out)
		}
	}
}

// TestR_MVN_007_TheCoordinatesTakeTheParentsAndTheOwnProperties: inheritance, CI-friendly versions, the built-in names, a relocation,
// a POM without a namespace and one of Maven 4's model, the encodings of Q-MVN-26. Unit, a dozen POMs, one of 2 KiB, the others under 1 KiB.
func TestR_MVN_007_TheCoordinatesTakeTheParentsAndTheOwnProperties(t *testing.T) {
	const parent = `<parent><groupId>org.acme</groupId><artifactId>acme-parent</artifactId><version>7</version></parent>`
	cases := []struct {
		name, doc string
		want      layout.Coordinates
	}{
		{"own", full, layout.Coordinates{GroupID: "org.acme.tools", ArtifactID: "http-client", Version: "4.2.0"}},
		{
			"inherited", `<project>` + parent + `<artifactId>lib</artifactId></project>`,
			layout.Coordinates{GroupID: "org.acme", ArtifactID: "lib", Version: "7"},
		},
		{
			"own over the parent's", `<project>` + parent + `<groupId>org.other</groupId><artifactId>lib</artifactId><version>1.0</version></project>`,
			layout.Coordinates{GroupID: "org.other", ArtifactID: "lib", Version: "1.0"},
		},
		{
			"ci-friendly", `<project><groupId>org.acme</groupId><artifactId>lib</artifactId><version>${revision}${sha1}${changelist}</version>
			<properties><revision>4.3</revision><sha1/><changelist>-SNAPSHOT</changelist></properties></project>`,
			layout.Coordinates{GroupID: "org.acme", ArtifactID: "lib", Version: "4.3-SNAPSHOT"},
		},
		{
			"parent's version by name", `<project>` + parent + `<artifactId>lib</artifactId><version>${project.parent.version}.1</version></project>`,
			layout.Coordinates{GroupID: "org.acme", ArtifactID: "lib", Version: "7.1"},
		},
		{
			"pom. names", `<project>` + parent + `<groupId>${pom.parent.groupId}.x</groupId><artifactId>lib</artifactId></project>`,
			layout.Coordinates{GroupID: "org.acme.x", ArtifactID: "lib", Version: "7"},
		},
		{
			"a property over a property", `<project><groupId>${g}</groupId><artifactId>${project.groupId}-lib</artifactId><version>1</version>
			<properties><g>${root}.tools</g><root>org.acme</root></properties></project>`,
			layout.Coordinates{GroupID: "org.acme.tools", ArtifactID: "org.acme.tools-lib", Version: "1"},
		},
		{
			"relocation", `<project><groupId>org.old</groupId><artifactId>lib</artifactId><version>1</version><packaging>pom</packaging>
			<distributionManagement><relocation><groupId>org.new</groupId><message>moved</message></relocation></distributionManagement></project>`,
			layout.Coordinates{GroupID: "org.old", ArtifactID: "lib", Version: "1"},
		},
		{
			"maven 4", `<project xmlns="http://maven.apache.org/POM/4.1.0" root="true"><modelVersion>4.1.0</modelVersion>
			<groupId>org.acme</groupId><artifactId>lib</artifactId><version>2.0.0-rc-1</version></project>`,
			layout.Coordinates{GroupID: "org.acme", ArtifactID: "lib", Version: "2.0.0-rc-1"},
		},
		{
			"byte-order mark", "\xef\xbb\xbf<?xml version=\"1.0\" encoding=\"utf-8\"?><project><groupId>g</groupId><artifactId>a</artifactId><version>1</version></project>",
			layout.Coordinates{GroupID: "g", ArtifactID: "a", Version: "1"},
		},
		{"iso-8859-1", "<?xml version='1.0' encoding='ISO-8859-1'?><project><groupId>g</groupId><artifactId>a</artifactId><version>1</version>" +
			"<name>Caf\xe9</name></project>", layout.Coordinates{GroupID: "g", ArtifactID: "a", Version: "1"}},
		{
			"us-ascii", `<?xml version="1.0" encoding="US-ASCII"?><project><groupId>g</groupId><artifactId>a</artifactId><version>1</version></project>`,
			layout.Coordinates{GroupID: "g", ArtifactID: "a", Version: "1"},
		},
	}
	for _, c := range cases {
		if got := coordinates(t, c.doc); got != c.want {
			t.Errorf("%s: Coordinates = %+v, want %+v", c.name, got, c.want)
		}
	}
	p, _ := read(t, cases[7].doc)
	if r := p.Relocation; r == nil || *r != (Relocation{GroupID: "org.new", Message: "moved"}) || p.Packaging != "pom" {
		t.Errorf("relocation: %+v", p.Relocation)
	}
	p, _ = read(t, cases[10].doc)
	if p.Name != "Café" {
		t.Errorf("ISO-8859-1 name = %q", p.Name)
	}
}

// TestR_MVN_007_APOMQuaderCannotReadIsRefused: not a project, an identity element twice, coordinates missing or unresolved, another
// encoding. Unit, POMs of under 1 KiB.
func TestR_MVN_007_APOMQuaderCannotReadIsRefused(t *testing.T) {
	read := []string{
		`<settings><groupId>g</groupId></settings>`,
		`<project><groupId>g</groupId>`,
		`<project><groupId>g</groupId><artifactId>a</artifactId><version>1</version><version>2</version></project>`,
		`<project><parent><groupId>g</groupId></parent><parent><groupId>h</groupId></parent><artifactId>a</artifactId></project>`,
		`<project><parent><version>1</version><version>2</version></parent><groupId>g</groupId><artifactId>a</artifactId></project>`,
		`<?xml version="1.0" encoding="windows-1252"?><project/>`,
		`<?xml version="1.0" encoding="UTF-16"?><project/>`,
		"<?xml version=\"1.0\" encoding=\"US-ASCII\"?><project><name>Caf\xe9</name></project>",
	}
	for _, doc := range read {
		if _, err := Read(strings.NewReader(doc), untrusted.Limits{}); !errors.Is(err, ErrInvalid) {
			t.Errorf("Read(%q): %v, want ErrInvalid", doc, err)
		}
	}
	coords := []string{
		`<project><artifactId>a</artifactId><version>1</version></project>`,
		`<project><groupId>g</groupId><version>1</version></project>`,
		`<project><parent><groupId>g</groupId></parent><artifactId>a</artifactId></project>`,
		`<project><groupId>g</groupId><artifactId>a</artifactId><version>${revision}</version></project>`,
		`<project><groupId>g</groupId><artifactId>a</artifactId><version>${project.parent.version}</version></project>`,
		`<project><groupId>g</groupId><artifactId>a</artifactId><version>${env.VERSION}</version></project>`,
		`<project><groupId>g</groupId><artifactId>a</artifactId><version>${}</version></project>`,
		`<project><groupId>g</groupId><artifactId>a</artifactId><version>${project.version}</version></project>`,
		`<project><groupId>g</groupId><artifactId>a</artifactId><version>${a}</version><properties><a>${b}</a><b>x${a}</b></properties></project>`,
	}
	for _, doc := range coords {
		p, err := Read(strings.NewReader(doc), untrusted.Limits{})
		if err != nil {
			t.Fatalf("Read(%q): %v", doc, err)
		}
		if c, err := p.Coordinates(); !errors.Is(err, ErrInvalid) {
			t.Errorf("Coordinates of %q = %+v, %v; want ErrInvalid", doc, c, err)
		}
	}
}

// TestR_MVN_007_AHostilePOMIsRefusedByTheBounds: an entity, a nesting of 65 levels, a description past the 1 MiB bound, and properties
// that double each other 40 times, with a text and with nothing at the bottom. Unit, POMs of under 2 KiB but the one of 1 MiB.
func TestR_MVN_007_AHostilePOMIsRefusedByTheBounds(t *testing.T) {
	entity := `<?xml version="1.0"?><!DOCTYPE project [<!ENTITY x "org.acme">]><project><groupId>&x;</groupId></project>`
	if _, err := read(t, entity); !errors.Is(err, ErrInvalid) || !untrusted.IsRefused(err) {
		t.Errorf("an entity: %v", err)
	}
	deep := "<project>" + strings.Repeat("<x>", 64) + strings.Repeat("</x>", 64) + "</project>"
	if _, err := read(t, deep); !errors.Is(err, ErrInvalid) || !untrusted.IsTooLarge(err) {
		t.Errorf("65 levels: %v", err)
	}
	long := "<project><description>" + strings.Repeat("a", 1<<20) + "</description></project>"
	if _, err := read(t, long); !errors.Is(err, ErrInvalid) || !untrusted.IsTooLarge(err) {
		t.Errorf("a POM past 1 MiB: %v", err)
	}
	for _, bottom := range []string{"x", ""} {
		var b strings.Builder
		fmt.Fprintf(&b, "<project><groupId>g</groupId><artifactId>a</artifactId><version>${p40}</version><properties><p0>%s</p0>", bottom)
		for i := 1; i <= 40; i++ {
			fmt.Fprintf(&b, "<p%d>${p%d}${p%d}</p%d>", i, i-1, i-1, i)
		}
		b.WriteString("</properties></project>")
		p, err := read(t, b.String())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.Coordinates(); !errors.Is(err, ErrInvalid) {
			t.Errorf("properties doubling 40 times over %q: %v", bottom, err)
		}
	}
	var chain strings.Builder
	chain.WriteString("<project><groupId>g</groupId><artifactId>a</artifactId><version>${q0}</version><properties>")
	for i := range MaxDepth + 1 {
		fmt.Fprintf(&chain, "<q%d>${q%d}</q%d>", i, i+1, i)
	}
	chain.WriteString("</properties></project>")
	p, _ := read(t, chain.String())
	if _, err := p.Coordinates(); !errors.Is(err, ErrInvalid) {
		t.Errorf("a chain of %d properties: %v", MaxDepth+1, err)
	}
}
