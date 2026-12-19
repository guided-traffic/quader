package maven

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// atBase is an upstream of which the lookup reads the address alone.
type atBase string

func (b atBase) Base() *url.URL          { u, _ := url.Parse(string(b)); return u }
func (atBase) Settings() json.RawMessage { return nil }
func (atBase) Get(context.Context, *url.URL, string, int64) (*discover.Response, error) {
	return &discover.Response{Status: 404}, nil
}

func (atBase) Document(context.Context, string, string) ([]byte, bool, error) { return nil, false, nil }

func (atBase) Artifact(context.Context, string, int64) ([]byte, bool, error) { return nil, false, nil }

// TestR_CUR_029_AMavenLookupTakesTheCoordinatesTheSitesShow: groupId:artifactId, the Gradle notation with its version, and on the Gradle
// Plugin Portal a plugin's ID, read as its marker; anything else answers 422 validation_failed on /name. Each preset names its site's search,
// the portal the guide of plugins; a repository without a preset none.
func TestR_CUR_029_AMavenLookupTakesTheCoordinatesTheSitesShow(t *testing.T) {
	const central, portal = atBase("https://repo.maven.apache.org/maven2/"), atBase("https://plugins.gradle.org/m2/")
	for _, c := range []struct {
		u          atBase
		name, want string
	}{
		{central, "org.apache.commons:commons-lang3", "org.apache.commons:commons-lang3"},
		{central, " org.apache.commons:commons-lang3:3.17.0 ", "org.apache.commons:commons-lang3"},
		{portal, "com.gradleup.shadow", "com.gradleup.shadow:com.gradleup.shadow.gradle.plugin"},
		{portal, "com.gradleup.shadow:com.gradleup.shadow.gradle.plugin:9.0.0", "com.gradleup.shadow:com.gradleup.shadow.gradle.plugin"},
	} {
		if got, _, err := lookupArtifact(c.u.Base(), c.name); err != nil || got != c.want {
			t.Errorf("lookupArtifact(%s, %q) = %q, %v; want %q", c.u, c.name, got, err, c.want)
		}
	}
	for _, c := range []struct {
		u    atBase
		name string
	}{{central, "commons-lang3"}, {central, "a:b:c:d"}, {central, "org.apache.commons:"}, {portal, "a:b:c:d"}} {
		if _, _, err := lookupArtifact(c.u.Base(), c.name); !isNameError(err) {
			t.Errorf("lookupArtifact(%s, %q) = %v, want 422 validation_failed on /name", c.u, c.name, err)
		}
	}
	for base, want := range map[atBase]struct {
		guide discover.NameGuide
		sites []discover.SiteSearch
	}{
		central:                     {discover.NameGuideMaven, []discover.SiteSearch{{Kind: discover.SitePackages, URL: "https://central.sonatype.com/search", Query: "q"}}},
		"https://maven.google.com/": {discover.NameGuideMaven, []discover.SiteSearch{{Kind: discover.SitePackages, URL: "https://maven.google.com/web/index.html"}}},
		portal:                      {discover.NameGuideGradlePlugin, []discover.SiteSearch{{Kind: discover.SitePackages, URL: "https://plugins.gradle.org/search", Query: "term"}}},
		kitUpstream:                 {discover.NameGuideMaven, nil},
	} {
		caps, err := (remoteAdapter{}).CatalogueCaps(context.Background(), base)
		if err != nil || caps.Guide != want.guide || !slices.Equal(caps.Sites, want.sites) {
			t.Errorf("the caps of %s = %q %+v, %v; want %q %+v", base, caps.Guide, caps.Sites, err, want.guide, want.sites)
		}
	}
}

func isNameError(err error) bool {
	e, ok := errs.As(err)
	return ok && e.Code == errs.CodeValidation && len(e.Fields) == 1 && e.Fields[0].Pointer == "/name"
}

// TestR_CUR_029_AMavenLookupReadsABuildFilesDependencyAndTheArtifactsPage: what Maven Central's, mvnrepository.com's and the Gradle
// Plugin Portal's pages show to copy, and the address of an artifact's folder, read as groupId:artifactId and the version they name.
func TestR_CUR_029_AMavenLookupReadsABuildFilesDependencyAndTheArtifactsPage(t *testing.T) {
	const central, portal = "https://repo.maven.apache.org/maven2/", "https://plugins.gradle.org/m2/"
	const marker = "com.gradleup.shadow:com.gradleup.shadow.gradle.plugin"
	for _, c := range []struct{ base, in, name, version string }{
		{central, "org.slf4j:slf4j-api:2.0.16", "org.slf4j:slf4j-api", "2.0.16"},
		{central, "https://central.sonatype.com/artifact/org.slf4j/slf4j-api", "org.slf4j:slf4j-api", ""},
		{central, "https://central.sonatype.com/artifact/org.slf4j/slf4j-api/2.0.16", "org.slf4j:slf4j-api", "2.0.16"},
		{central, "https://mvnrepository.com/artifact/org.slf4j/slf4j-api/2.0.16", "org.slf4j:slf4j-api", "2.0.16"},
		{central, "https://repo1.maven.org/maven2/org/slf4j/slf4j-api/", "org.slf4j:slf4j-api", ""},
		{central, "https://repo1.maven.org/maven2/org/slf4j/slf4j-api/2.0.16/slf4j-api-2.0.16.jar", "org.slf4j:slf4j-api", "2.0.16"},
		{central, `implementation("org.slf4j:slf4j-api:2.0.16")`, "org.slf4j:slf4j-api", "2.0.16"},
		{central, "testImplementation 'org.junit.jupiter:junit-jupiter:5.11.4'", "org.junit.jupiter:junit-jupiter", "5.11.4"},
		{central, `libraryDependencies += "org.slf4j" % "slf4j-api" % "2.0.16"`, "org.slf4j:slf4j-api", "2.0.16"},
		{central, "<dependency>\n  <groupId>org.slf4j</groupId>\n  <artifactId>slf4j-api</artifactId>\n  <version>2.0.16</version>\n</dependency>", "org.slf4j:slf4j-api", "2.0.16"},
		{portal, "com.gradleup.shadow", marker, ""},
		{portal, `id("com.gradleup.shadow") version "8.3.5"`, marker, "8.3.5"},
		{portal, "https://plugins.gradle.org/plugin/com.gradleup.shadow", marker, ""},
		{portal, "https://plugins.gradle.org/plugin/com.gradleup.shadow/8.3.5", marker, "8.3.5"},
	} {
		got, err := (remoteAdapter{}).ReadLookup(atBase(c.base).Base(), c.in)
		if err != nil || got != (discover.Typed{Name: c.name, Version: c.version}) {
			t.Errorf("ReadLookup(%s, %q) = %+v, %v; want %s %q", c.base, c.in, got, err, c.name, c.version)
		}
	}
	if _, err := (remoteAdapter{}).ReadLookup(atBase(central).Base(), "slf4j-api"); !isNameError(err) {
		t.Errorf("ReadLookup(slf4j-api) = %v, want 422 validation_failed on /name", err)
	}
}

// TestR_CUR_007_AGradlePluginsDocumentDeclaredUSASCIIIsRead: the Gradle Plugin Portal declares its maven-metadata.xml US-ASCII; the
// lookup of a plugin's ID lists the versions it holds (the answer of 2026-12-18, testdata/catalogue/README.md).
func TestR_CUR_007_AGradlePluginsDocumentDeclaredUSASCIIIsRead(t *testing.T) {
	doc, err := os.ReadFile(filepath.Join("testdata", "catalogue", "gradle-shadow-metadata.xml"))
	if err != nil {
		t.Fatal(err)
	}
	u, _, err := formattest.CatalogueUpstream(formattest.CatalogueCase{
		Base:      "https://plugins.gradle.org/m2/",
		Documents: map[string][]byte{"com/gradleup/shadow/com.gradleup.shadow.gradle.plugin/maven-metadata.xml": doc},
	})
	if err != nil {
		t.Fatal(err)
	}
	p, err := (remoteAdapter{}).Package(context.Background(), u, "com.gradleup.shadow", discover.VersionsRequest{Limit: 3})
	if err != nil || !p.Found || p.Total < 20 || len(p.Versions) != 3 || p.Versions[0].Version != "9.6.1" {
		t.Fatalf("Package(com.gradleup.shadow) = found %v, %d versions, %+v, %v; want 9.6.1 first", p.Found, p.Total, p.Versions, err)
	}
}
