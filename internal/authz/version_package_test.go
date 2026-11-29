package authz

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
)

// TestR_AUTHZ_005_AVersionIsDecidedAsItsPackage: a listing row with a version is decided on the package document's path, as its
// package is, so a path pattern that names the package hides the package and every version of it, and one that names the package
// of another leaves every version readable; no grant and no token scope tells one version from another, so a scope without exposure
// rules is version independent (R-AUTHZ-005, Q-AUTHZ-255).
func TestR_AUTHZ_005_AVersionIsDecidedAsItsPackage(t *testing.T) {
	f := newFixture().repo("npm-local", "local", "npm", "").repo("nuget-local", "local", "nuget", "")
	repos := []string{"npm-local", "nuget-local"}
	f.policy(policyDef{name: "package-excluder", selectors: repos, pathExc: []string{"hidden", "acme.secret/**"}, entries: map[string][]string{idAlice: {"read"}}})
	f.policy(policyDef{name: "whole", selectors: repos, entries: map[string][]string{idBob: {"read"}}})
	e := newTestEngine(t, f, nil)
	ctx := context.Background()
	scoped := userSub(idBob, "bob")
	scoped.Scope = &scope.Scope{Repositories: []scope.Grant{{
		Repositories: []string{inst("npm-local"), inst("nuget-local")}, Paths: scope.Patterns{Exclude: []string{"hidden", "acme.secret/**"}}, Actions: []string{"read"},
	}}}
	keys := qrs(repos)
	for _, tc := range []struct {
		who  string
		sub  Subject
		hide bool
	}{
		{"a grant whose path pattern names the package", userSub(idAlice, "alice"), true},
		{"a grant without patterns", userSub(idBob, "bob"), false},
		{"a token scope whose path pattern names the package", scoped, true},
	} {
		t.Run("R-AUTHZ-005 "+tc.who, func(t *testing.T) {
			s, err := e.ReadScopeOn(ctx, e.Index(), tc.sub, qr(""), keys)
			if err != nil {
				t.Fatal(err)
			}
			for _, c := range []struct{ repo, hidden, other string }{{"npm-local", "hidden", "open"}, {"nuget-local", "acme.secret", "acme.open"}} {
				for _, v := range []string{"", "1.0.0", "2.0.0"} {
					if got := s.MayRead(qr(c.repo), c.hidden, v); got == tc.hide {
						t.Errorf("%s: MayRead(%s, %q) = %v, want %v", c.repo, c.hidden, v, got, !tc.hide)
					}
					if !s.MayRead(qr(c.repo), c.other, v) {
						t.Errorf("%s: MayRead(%s, %q) is refused", c.repo, c.other, v)
					}
				}
			}
			if vi, ok := s.(VersionIndependent); !ok || !vi.VersionIndependent() {
				t.Error("a scope without exposure rules is not version independent")
			}
		})
	}
}

// TestR_EP_018_TheViewDecidesAVersionAsItsPackage: an exposure rule's path pattern decides a package on its document's path and every
// version with it; only the rule's versions dimension tells one version from another (R-EP-012, Q-AUTHZ-255).
func TestR_EP_018_TheViewDecidesAVersionAsItsPackage(t *testing.T) {
	f := exposureFixture()
	f.repo("npm-pver", "local", "npm", "")
	f.policy(policyDef{name: "pver-read", selectors: []string{"npm-pver"}, entries: map[string][]string{idBot: {"read"}}})
	f.exposure(ruleDef{endpoint: "customers", name: "pver", repo: "npm-pver", dims: ruleDims{Paths: PatternLists{Exclude: []string{"secret"}}}})
	e := newTestEngine(t, f, func(o *Options) { o.Ceiling = exposureCeiling() })
	v := exposureCeiling().View(e.Index(), "customers", qr("npm-pver"))
	for _, ver := range []string{"1.0.0", "2.0.0"} {
		if !v.Version("tool", ver) || !v.Tag("tool", "latest", ver) {
			t.Errorf("the version %s of a package the rule does not name is hidden", ver)
		}
		if v.Version("secret", ver) {
			t.Errorf("the version %s of the package the rule excludes is exposed", ver)
		}
	}
	if v.Package("secret") || !v.Package("tool") {
		t.Error("the rule does not decide the packages on their documents' paths")
	}
}

// TestR_OCI_040_AFileOfAVersionIsDecidedOnItsPath: the read scope's question of one file by its path (PathReader) is the protocol's
// decision of a read of that path, so a grant whose path pattern excludes a file refuses what a management answer read from it (an OCI
// image's configuration, formats/oci.md R-OCI-040) while the version stays readable.
func TestR_OCI_040_AFileOfAVersionIsDecidedOnItsPath(t *testing.T) {
	f := newFixture().repo("npm-local", "local", "npm", "")
	f.policy(policyDef{name: "no-readme", selectors: []string{"npm-local"}, pathExc: []string{"pkg/-/blobs/**"}, entries: map[string][]string{idAlice: {"read"}}})
	f.policy(policyDef{name: "whole", selectors: []string{"npm-local"}, entries: map[string][]string{idBob: {"read"}}})
	e := newTestEngine(t, f, nil)
	keys := qrs([]string{"npm-local"})
	for who, want := range map[string]bool{"alice": false, "bob": true} {
		sub := userSub(idAlice, "alice")
		if who == "bob" {
			sub = userSub(idBob, "bob")
		}
		s, err := e.ReadScopeOn(t.Context(), e.Index(), sub, qr(""), keys)
		if err != nil {
			t.Fatal(err)
		}
		pr, ok := s.(PathReader)
		if !ok {
			t.Fatal("the read scope answers no question of a path")
		}
		if !s.MayRead(qr("npm-local"), "pkg", "1.0.0") {
			t.Errorf("%s: the version is hidden", who)
		}
		if got := pr.MayReadPath(qr("npm-local"), "pkg", "1.0.0", "pkg/-/blobs/config"); got != want {
			t.Errorf("%s: MayReadPath = %v, want %v", who, got, want)
		}
		if pr.MayReadPath(qr("npm-local"), "pkg", "1.0.0", "") || pr.MayReadPath(qr("unasked"), "pkg", "1.0.0", "pkg/-/blobs/config") {
			t.Errorf("%s: an empty path or a repository the scope did not classify is read", who)
		}
	}
}
