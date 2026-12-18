package authz

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/formats/catalog"
)

// goishRegistry holds a Go-like format that declares the paths of its relayed checksum database that name no module as answers for the
// repository as a whole (catalog.Exposure.RepositoryPaths), as Go declares supported, latest and the tiles (formats/go.md R-GO-014).
func goishRegistry() *catalog.Registry {
	reg := catalog.NewRegistry()
	reg.Register(catalog.Entry{
		Facts: catalog.Facts{
			ID: "goish", Classes: []catalog.Class{catalog.Remote}, Layout: "goish", PatternSubject: catalog.SubjectName, PackageNames: true,
		},
		Names:        exactNames{},
		DocumentPath: func(name string) (string, bool) { return name + "/@v/list", name != "" },
		Exposure: catalog.Exposure{
			Exposable: true, Packages: true, Versions: true, Versioning: semverish{},
			RepositoryPaths: func(p string) bool { return strings.HasPrefix(p, "sumdb/") && !strings.Contains(p, "/lookup/") },
		},
	})
	return reg
}

// The relay's paths of the Go-like format that the tests ask.
const (
	sumSupported = "sumdb/sum.golang.org/supported"
	sumLatest    = "sumdb/sum.golang.org/latest"
	sumTile      = "sumdb/sum.golang.org/tile/8/0/000"
)

func sumLookup(repo, module string) Coordinate {
	return read(repo, module, "sumdb/sum.golang.org/lookup/"+module+"@v1.0.0")
}

// TestR_AUTHZ_005_APathTheFormatAnswersForTheRepositoryMatchesEveryGrantOfIt: a path without a package that the format declares an answer
// for the repository as a whole (catalog.Exposure.RepositoryPaths, Q-AUTHZ-460) matches a grant of the repository as the
// repository-level coordinate does, whatever its patterns, for a policy's grant, a token's scope and a CI mapping's grant alike: a caller
// who may read only some modules of a Go remote reads its relay's supported, latest and tiles, and may make the remote fetch them. A
// lookup names its module and is decided on it, a path without a package the format does not declare is refused to a package-limited
// grant as before (Q-AUTHZ-160), and a caller with no grant of the repository reads none of it. Microseconds, an index of two
// repositories.
func TestR_AUTHZ_005_APathTheFormatAnswersForTheRepositoryMatchesEveryGrantOfIt(t *testing.T) {
	f := newFixture().
		repo("go-remote", "remote", "goish", `{"remote":{"cacheFillAction":"read"}}`).
		repo("go-other", "remote", "goish", `{"remote":{"cacheFillAction":"read"}}`)
	f.policy(policyDef{name: "all", selectors: []string{"go-remote", "go-other"}, entries: map[string][]string{idBot: {"read"}}})
	f.policy(policyDef{name: "lib", selectors: []string{"go-remote"}, pkgInc: []string{"example.com/lib"}, entries: map[string][]string{idCarol: {"read"}}})
	e := newTestEngine(t, f, func(o *Options) { o.Formats = goishRegistry() })
	carol := bearer(carolSub)
	libScope := tokenScop(bearer(botSub), scope.Scope{Repositories: []scope.Grant{{
		Repositories: []string{"it/go-remote"}, Packages: scope.Patterns{Include: []string{"example.com/lib"}}, Actions: []string{"read"},
	}}})
	n := 0
	runAuthzCases(t, e, []authzCase{
		{"a grant limited to a module reads supported", carol, read("go-remote", "", sumSupported), Allow, ReasonAllowGrant, ""},
		{"and latest", carol, read("go-remote", "", sumLatest), Allow, ReasonAllowGrant, ""},
		{"and a tile", carol, read("go-remote", "", sumTile), Allow, ReasonAllowGrant, ""},
		{"and the lookup of its module", carol, sumLookup("go-remote", "example.com/lib"), Allow, ReasonAllowGrant, ""},
		{"not the lookup of another module", carol, sumLookup("go-remote", "example.com/tool"), DenyHidden, ReasonNoGrant, Read},
		{"not a path without a package the format does not declare", carol, read("go-remote", "", "example.com/"), DenyHidden, ReasonNoGrant, Read},
		{"not supported of a repository it has no grant of", carol, read("go-other", "", sumSupported), DenyHidden, ReasonNoGrant, Read},
		{"a token scope limited to a module reads supported", libScope, read("go-remote", "", sumSupported), Allow, ReasonAllowGrant, ""},
		{"and refuses the lookup of another module", libScope, sumLookup("go-remote", "example.com/tool"), DenyHidden, ReasonScope, Read},
		{"and supported of a repository it does not name", libScope, read("go-other", "", sumSupported), DenyHidden, ReasonScope, Read},
	}, &n)
	if n != 10 {
		t.Fatalf("%d cases ran", n)
	}
	idx, err := e.Begin(t.Context(), carolSub)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("R-AUTHZ-008 the same grant makes the remote fetch latest", func(t *testing.T) {
		if d := e.MayPopulateOn(t.Context(), idx, carol, read("go-remote", "", sumLatest)); d.Outcome != Allow {
			t.Fatalf("decision %+v", d)
		}
	})
	t.Run("R-AUTHZ-014 a CI mapping's grant limited to a module reads supported", func(t *testing.T) {
		sub := ciSubject(frozenOf("101", systemTier("gitlab-internal/lib", nil, inline([]string{"it/go-remote"}, []string{"example.com/lib"}, "", claims.Read))))
		if !ciAllows(e, idx, sub, read("go-remote", "", sumSupported)) {
			t.Error("supported refused")
		}
		if ciAllows(e, idx, sub, sumLookup("go-remote", "example.com/tool")) {
			t.Error("the lookup of another module allowed")
		}
	})
	t.Run("R-AUTHZ-024 the holders of supported are those of the repository", func(t *testing.T) {
		hs, ok := e.HoldersOn(idx, HoldersQuery{Repository: qr("go-remote"), Path: sumSupported}, nil)
		if !ok || holderOf(hs, idCarol) == nil || holderOf(hs, idBot) == nil {
			t.Fatalf("holders %+v", hs)
		}
	})
}
