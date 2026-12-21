package ci

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/ci/reason"
	"github.com/guided-traffic/quader/internal/repository"
)

// deploysOnly is a grant index whose bundle may deploy one package of one format; with repo set, only there, which lands in target
// ("" for repo itself: a local repository).
type deploysOnly struct{ format, name, repo, target string }

func (deploysOnly) Held(claims.Action, string) bool { return false }
func (deploysOnly) PolicyItems() []string           { return nil }
func (d deploysOnly) DeploysPackage(format, name string) bool {
	return format == d.format && name == d.name
}

func (d deploysOnly) PublishesPackageIn(repository, format, name string) (string, bool) {
	if d.repo == "" || repository != d.repo || format != d.format || name != d.name {
		return "", false
	}
	if d.target != "" {
		return d.target, true
	}
	return d.repo, true
}

func TestR_NPM_022_ThePackageNameIsALiteralPatternOfTheToken(t *testing.T) {
	for _, name := range []string{"@acme/ui", "left-pad", `@acme/ui*`, `a?b[c]{d}\e`} {
		sc := scoped{}
		if ee := bindPackage(&sc, PackageBinding{Format: "npm", Name: name}, deploysOnly{format: "npm", name: name}); ee != nil {
			t.Fatalf("%s: %v", name, ee)
		}
		if len(sc.stored.Repositories) != 1 || sc.stored.Inherit {
			t.Fatalf("%s: scope %+v", name, sc.stored)
		}
		g := sc.stored.Repositories[0]
		if !slices.Equal(g.Repositories, []string{"@any:npm"}) || !slices.Equal(g.Actions, []string{"read", "deploy"}) || len(g.Packages.Include) != 1 {
			t.Fatalf("%s: grant %+v", name, g)
		}
		p, err := repository.CompilePattern(repository.SubjectName, g.Packages.Include[0])
		if err != nil {
			t.Fatalf("%s: pattern %q: %v", name, g.Packages.Include[0], err)
		}
		if !p.Match(name) {
			t.Errorf("%s: pattern %q does not match the name itself", name, g.Packages.Include[0])
		}
		for _, other := range []string{"@acme/ui-kit", "@acme/uiX", "@acme/other", "abbcd\\e", "left-pad2"} {
			if other != name && p.Match(other) {
				t.Errorf("%s: pattern %q matches %s", name, g.Packages.Include[0], other)
			}
		}
		if sc.granted != "read:@any:npm deploy:@any:npm" {
			t.Errorf("%s: granted %q", name, sc.granted)
		}
	}
}

func TestR_NPM_022_NoTokenWithoutDeployOfThePackage(t *testing.T) {
	sc := scoped{}
	ee := bindPackage(&sc, PackageBinding{Format: "npm", Name: "left-pad"}, deploysOnly{format: "npm", name: "@acme/ui"})
	if ee == nil || ee.Reason != reason.ScopeNotGranted {
		t.Fatalf("got %v, want scope_not_granted", ee)
	}
	s := &ExchangeService{}
	req := ExchangeRequest{
		GrantType: GrantTypeTokenExchange, SubjectToken: "x", SubjectTokenType: TokenTypeIDToken, Scope: "read",
		Package: &PackageBinding{Format: "npm", Name: "@acme/ui"},
	}
	if _, ee := s.checkRequest(req); ee == nil || ee.Reason != reason.MalformedRequest {
		t.Fatalf("a package-bound request with a scope: %v", ee)
	}
}

func TestR_VSX_027_TheTokenOfAnExchangeBelowARepositoryPublishesThereAlone(t *testing.T) {
	const name = "acme.hello"
	t.Run("a local repository: read and deploy of the extension there, nothing else", func(t *testing.T) {
		sc := scoped{}
		b := PackageBinding{Format: "vsx", Name: name, Repository: "it/vsx-own"}
		if ee := bindPackage(&sc, b, deploysOnly{format: "vsx", name: name, repo: "it/vsx-own"}); ee != nil {
			t.Fatal(ee)
		}
		if len(sc.stored.Repositories) != 1 || sc.stored.Inherit {
			t.Fatalf("scope %+v", sc.stored)
		}
		g := sc.stored.Repositories[0]
		if !slices.Equal(g.Repositories, []string{"it/vsx-own"}) || !slices.Equal(g.Actions, []string{"read", "deploy"}) ||
			!slices.Equal(g.Packages.Include, []string{name}) {
			t.Fatalf("grant %+v", g)
		}
		if sc.granted != "read:it/vsx-own deploy:it/vsx-own" {
			t.Fatalf("granted %q", sc.granted)
		}
	})
	t.Run("a virtual repository: read and deploy on its deploy target, read on it for the gate", func(t *testing.T) {
		sc := scoped{}
		b := PackageBinding{Format: "vsx", Name: name, Repository: "it/vsx-all"}
		if ee := bindPackage(&sc, b, deploysOnly{format: "vsx", name: name, repo: "it/vsx-all", target: "it/vsx-own"}); ee != nil {
			t.Fatal(ee)
		}
		rs := sc.stored.Repositories
		if len(rs) != 2 || !slices.Equal(rs[0].Repositories, []string{"it/vsx-own"}) || !slices.Equal(rs[0].Actions, []string{"read", "deploy"}) ||
			!slices.Equal(rs[1].Repositories, []string{"it/vsx-all"}) || !slices.Equal(rs[1].Actions, []string{"read"}) ||
			!slices.Equal(rs[1].Packages.Include, []string{name}) {
			t.Fatalf("scope %+v", rs)
		}
		if sc.granted != "read:it/vsx-own deploy:it/vsx-own read:it/vsx-all" {
			t.Fatalf("granted %q", sc.granted)
		}
	})
	t.Run("another extension, another repository and a repository that does not exist are refused alike", func(t *testing.T) {
		idx := deploysOnly{format: "vsx", name: name, repo: "it/vsx-own"}
		for _, b := range []PackageBinding{
			{Format: "vsx", Name: "acme.other", Repository: "it/vsx-own"},
			{Format: "vsx", Name: name, Repository: "it/vsx-other"},
			{Format: "vsx", Name: name, Repository: "it/no-such-repository"},
			{Format: "npm", Name: name, Repository: "it/vsx-own"},
		} {
			sc := scoped{}
			ee := bindPackage(&sc, b, idx)
			if ee == nil || ee.Reason != reason.ScopeNotGranted || ee.Description != "the matched grants do not allow a publish of the package to the repository" {
				t.Fatalf("%+v: %v", b, ee)
			}
		}
	})
}
