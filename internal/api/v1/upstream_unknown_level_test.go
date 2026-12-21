package v1

import (
	"context"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	_ "github.com/guided-traffic/quader/internal/formats/all" // the formats' presets
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/qname"
)

// TestR_CUR_009_AnUnknownLevelNamesTheUpstream: a level page's `unknown` names the upstream by its preset's display name, else by its
// host, and carries the rule, the forbidden characters and the suggestion, null where the format sets none (Q-CUR-165). The host of an
// upstream that is no preset goes only to a holder of manage and to whom reads the repository's configuration; another reader's is null
// (Q-CUR-325, Q-CUR-332). Microseconds.
func TestR_CUR_009_AnUnknownLevelNamesTheUpstream(t *testing.T) {
	for _, c := range []struct {
		format, upstream, want string
	}{
		{"oci", "https://registry-1.docker.io/", "Docker Hub"},
		{"npm", "https://registry.npmjs.org/", "npm public registry"},
		{"npm", "https://npm.example.org/", "npm.example.org"},
		{"deb", "https://download.docker.com/linux/debian/", "download.docker.com"},
	} {
		if got := upstreamName(c.format, c.upstream); got != c.want {
			t.Errorf("R-CUR-009 upstreamName(%s, %s) = %q, want %q", c.format, c.upstream, got, c.want)
		}
	}
	ctx := context.Background()
	reader := New(Options{Access: holdsOnly{"repositories:read-config": false}})
	call := catalogueCall{ctx: ctx, key: qname.Repo{Project: "p", Key: "hub"}}
	call.repo.Format, call.t.Upstream = "oci", "https://registry-1.docker.io/"
	if got := reader.unknownLevel(call, nil); got != nil {
		t.Fatalf("R-CUR-009 a known level's unknown is %v, want nil", got)
	}
	got, ok := reader.unknownLevel(call, &discover.UnknownLevel{Rule: discover.NameRuleLowercaseDigits, Forbidden: "-", Suggestion: "guidedtraffic"}).(map[string]any)
	if !ok || got["upstream"] != "Docker Hub" || got["rule"] != "lowercaseDigits" || got["forbidden"] != "-" || got["suggestion"] != "guidedtraffic" {
		t.Fatalf("R-CUR-009 unknown = %v", got)
	}
	bare, ok := reader.unknownLevel(call, &discover.UnknownLevel{}).(map[string]any)
	if !ok || bare["rule"] != nil || bare["forbidden"] != nil || bare["suggestion"] != nil {
		t.Fatalf("R-CUR-009 a bare unknown = %v", bare)
	}

	internal := catalogueCall{ctx: ctx, key: qname.Repo{Project: "p", Key: "corp"}}
	internal.repo.Format, internal.t.Upstream = "oci", "https://registry.internal.example:8443/"
	for _, c := range []struct {
		who     string
		manager bool
		config  bool
		want    any
	}{
		{"a reader of the repository", false, false, nil},
		{"a reader of its configuration", false, true, "registry.internal.example:8443"},
		{"a holder of manage", true, false, "registry.internal.example:8443"},
	} {
		s := New(Options{Access: holdsOnly{"repositories:read-config": c.config}})
		call := internal
		call.manager = c.manager
		u, _ := s.unknownLevel(call, &discover.UnknownLevel{}).(map[string]any)
		if u["upstream"] != c.want {
			t.Errorf("R-CUR-009 %s reads the upstream of an internal remote as %v, want %v", c.who, u["upstream"], c.want)
		}
	}
}

// TestR_CUR_007_TheSearchHintsOfTheAPIAreTheCatalogues: the API's enum of `searchHint` lists every code a format may name and no
// other, so that the screen has a sentence for each (Q-CUR-166). Microseconds on the shared parse.
func TestR_CUR_007_TheSearchHintsOfTheAPIAreTheCatalogues(t *testing.T) {
	prop := specDocument(t).Components.Schemas["UpstreamCatalogue"].Value.Properties["searchHint"]
	if prop == nil {
		t.Fatal("R-CUR-007 UpstreamCatalogue has no searchHint")
	}
	var got []string
	for _, v := range prop.Value.Enum {
		if s, ok := v.(string); ok {
			got = append(got, s)
		}
	}
	var want []string
	for _, h := range discover.SearchHints() {
		want = append(want, string(h))
	}
	if !slices.Equal(got, want) {
		t.Fatalf("R-CUR-007 the API's searchHint enum is %v, the catalogue's codes are %v", got, want)
	}
}

// TestR_CUR_029_TheGuidesAndSiteKindsOfTheAPIAreTheCatalogues: the API's enums of `guide` and of a site's `kind` list every code a format
// may name and no other, so that the screen has a text for each (Q-CUR-274). Microseconds on the shared parse.
func TestR_CUR_029_TheGuidesAndSiteKindsOfTheAPIAreTheCatalogues(t *testing.T) {
	schemas := specDocument(t).Components.Schemas
	enum := func(schema, prop string) []string {
		p := schemas[schema].Value.Properties[prop]
		if p == nil {
			t.Fatalf("R-CUR-029 %s has no %s", schema, prop)
		}
		var out []string
		for _, v := range p.Value.Enum {
			if s, ok := v.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	var guides []string
	for _, g := range discover.NameGuides() {
		guides = append(guides, string(g))
	}
	if got := enum("UpstreamCatalogue", "guide"); !slices.Equal(got, guides) {
		t.Errorf("R-CUR-029 the API's guide enum is %v, the catalogue's guides are %v", got, guides)
	}
	kinds := []string{string(discover.SitePackages), string(discover.SiteProviders), string(discover.SiteModules)}
	if got := enum("UpstreamSiteSearch", "kind"); !slices.Equal(got, kinds) {
		t.Errorf("R-CUR-029 the API's site kinds are %v, the catalogue's are %v", got, kinds)
	}
}

// TestR_CUR_009_ARemoteWithoutPackageNamesHasNoCatalogue: the capabilities of a generic remote search nothing and list no levels, with
// the reason, without asking an engine (the server has none here, so a call would fail), so that its tab Upstream shows the mode and the
// rules (repositories-and-proxy.md Q-REPO-545, api-and-ui.md Q-UI-2012). Microseconds.
func TestR_CUR_009_ARemoteWithoutPackageNamesHasNoCatalogue(t *testing.T) {
	var s Server
	call := catalogueCall{}
	call.repo.Format = "generic"
	caps, err := s.catalogueCaps(call)
	if err != nil {
		t.Fatalf("R-CUR-009 the capabilities of a generic remote: %v", err)
	}
	if caps.Search != discover.SearchNone || len(caps.Levels) != 0 || caps.LevelsReason == "" || caps.Sizes != "unknown" || len(caps.Hosts) != 0 {
		t.Fatalf("R-CUR-009 the capabilities of a generic remote = %+v", caps)
	}
}

// TestR_CUR_034_TheBoundKeysOfTheAPIAreTheCodes: the API's enum of a bound's key lists every key the code may name (errs.BoundKeys, which
// the census of internal/errs holds to every errs.WithBound) in its order and no other, so that the screen, whose words are typed over
// the enum, has words for each (Q-CUR-330). Microseconds on the shared parse.
func TestR_CUR_034_TheBoundKeysOfTheAPIAreTheCodes(t *testing.T) {
	s := specDocument(t).Components.Schemas["RemoteDownloadBoundKey"]
	if s == nil {
		t.Fatal("R-CUR-034 api/openapi.yaml has no RemoteDownloadBoundKey")
	}
	var got []string
	for _, v := range s.Value.Enum {
		if k, ok := v.(string); ok {
			got = append(got, k)
		}
	}
	var want []string
	for _, k := range errs.BoundKeys() {
		want = append(want, k.String())
	}
	if !slices.Equal(got, want) {
		t.Fatalf("R-CUR-034 the API's bound keys are %v, the code's are %v", got, want)
	}
}
