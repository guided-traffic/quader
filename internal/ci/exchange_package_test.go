package ci

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/ci/reason"
	"github.com/guided-traffic/quader/internal/repository"
)

// deploysOnly is a grant index whose bundle may deploy one package of one format.
type deploysOnly struct{ format, name string }

func (deploysOnly) Held(claims.Action, string) bool { return false }
func (deploysOnly) PolicyItems() []string           { return nil }
func (d deploysOnly) DeploysPackage(format, name string) bool {
	return format == d.format && name == d.name
}

func TestR_NPM_022_ThePackageNameIsALiteralPatternOfTheToken(t *testing.T) {
	for _, name := range []string{"@acme/ui", "left-pad", `@acme/ui*`, `a?b[c]{d}\e`} {
		sc := scoped{}
		if ee := bindPackage(&sc, PackageBinding{Format: "npm", Name: name}, deploysOnly{"npm", name}); ee != nil {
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
	ee := bindPackage(&sc, PackageBinding{Format: "npm", Name: "left-pad"}, deploysOnly{"npm", "@acme/ui"})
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
