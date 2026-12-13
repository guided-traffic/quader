package maven

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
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
// Plugin Portal a plugin's ID, read as its marker; anything else answers 400 validation_failed on /name. Each preset names its site's search,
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
		if got, err := lookupArtifact(c.u, c.name); err != nil || got != c.want {
			t.Errorf("lookupArtifact(%s, %q) = %q, %v; want %q", c.u, c.name, got, err, c.want)
		}
	}
	for _, c := range []struct {
		u    atBase
		name string
	}{{central, "commons-lang3"}, {central, "a:b:c:d"}, {central, "org.apache.commons:"}, {portal, "a:b:c:d"}} {
		if _, err := lookupArtifact(c.u, c.name); !isNameError(err) {
			t.Errorf("lookupArtifact(%s, %q) = %v, want 400 validation_failed on /name", c.u, c.name, err)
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
