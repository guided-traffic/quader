package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/ci"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/ci/reason"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// wholeIndexSource is the decision point's snapshot of three repositories of the project it: two of a format whose clients need an
// index of the whole repository, as Debian's, apt-local internal (every signed-in user reads it) and apt-secret private (only the
// administrator u-root reads it), and one of a format whose clients do not.
type wholeIndexSource struct{}

func (wholeIndexSource) Snapshot(context.Context) (*authz.Snapshot, error) {
	repo := func(id int64, key, format, level string) q.AuthzBuildRepositoriesRow {
		return q.AuthzBuildRepositoriesRow{
			ID: id, Key: key, Class: "local", Format: format, ProjectID: "p1", ProjectKey: "it",
			VisibilityArtifacts: level, VisibilityWiki: "private",
		}
	}
	return &authz.Snapshot{Started: time.Now(), Repositories: []q.AuthzBuildRepositoriesRow{
		repo(1, "apt-local", "aptfmt", "internal"), repo(2, "files-local", "pathfmt", "private"), repo(3, "apt-secret", "aptfmt", "private"),
	}, Bindings: []q.AuthzBuildBindingsRow{{Role: "admin", PrincipalID: "u-root"}}}, nil
}

func (wholeIndexSource) Epochs(context.Context) (authz.Label, error) { return authz.Label{}, nil }

// wholeIndexServer is the API over a real decision point whose index holds the two repositories of wholeIndexSource.
func wholeIndexServer(t *testing.T) *Server {
	t.Helper()
	reg := catalog.NewRegistry()
	reg.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "aptfmt", Classes: []catalog.Class{catalog.Local}, Layout: "aptfmt", PatternSubject: catalog.SubjectName, PackageNames: true,
		NoPackageDocument: "an APT archive has no document per package", WholeIndex: true,
	}, Names: identityNames{}})
	reg.Register(catalog.Entry{Facts: catalog.Facts{ID: "pathfmt", Classes: []catalog.Class{catalog.Local}, Layout: "pathfmt", PatternSubject: catalog.SubjectPath}})
	e, err := authz.New(authz.Options{
		Source: wholeIndexSource{}, Changes: noChanges{}, Formats: reg,
		Config: config.Authz{Cache: config.AuthzCache{MaxStaleness: 10 * time.Second}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	o := Options{Authz: AuthzServices{Engine: e}}
	withTokenService(t, &o, nil)
	return New(o)
}

// TestR_AUTHZ_045_ATokenAndACIMappingThatHideAWholeIndexAreAnsweredWithTheWarning: the answer of a token's create carries
// package_patterns_hide_index at each scope element that narrows by package the read of a repository whose clients need a whole
// index (Q-AUTHZ-459), and the answer of a CI mapping's save carries it after the save's own warnings at each such inline grant,
// its selectors read in the mapping's project. Elements and grants that read the repository whole, read another format or name
// paths are not warned; a scope without any answers an empty list. The token form asks the same of a scope before the token
// exists, and the answer of validate-token-scope carries the same warning; both count only the repositories the token's owner may
// read (Q-AUTHZ-461), so a Debian repository the caller may not read answers as one that does not exist, and another's account is
// asked only by who may issue its tokens. A mapping's save counts only what its saver may read in the same way. Unit, a decision
// point of three repositories and one role binding, milliseconds.
func TestR_AUTHZ_045_ATokenAndACIMappingThatHideAWholeIndexAreAnsweredWithTheWarning(t *testing.T) {
	s := wholeIndexServer(t)
	read := []string{"read"}
	mia, miaSubject := miaPrincipal, subjectOf(miaPrincipal)
	t.Run("R-AUTH-024 a token scope", func(t *testing.T) {
		got := s.scopeWarnings(t.Context(), &miaSubject, scope.Scope{Repositories: []scope.Grant{
			{Repositories: []string{"it/apt-local"}, Actions: read},
			{Repositories: []string{"it/files-local"}, Packages: scope.Patterns{Include: []string{"acme-*"}}, Actions: read},
			{Repositories: []string{"it/*"}, Packages: scope.Patterns{Exclude: []string{"secret-*"}}, Actions: read},
		}})
		if len(got) != 1 || got[0].Code != gen.TokenWarningCodePackagePatternsHideIndex || got[0].Pointer != "/scope/repositories/2" || got[0].Detail == "" {
			t.Fatalf("warnings %+v, want one at /scope/repositories/2", got)
		}
		if got := s.scopeWarnings(t.Context(), &miaSubject, scope.Default()); got == nil || len(got) != 0 {
			t.Fatalf("an inheriting scope: %#v, want an empty list", got)
		}
		narrowed := scope.Scope{Repositories: []scope.Grant{{Repositories: []string{"it/apt-local"}, Packages: scope.Patterns{Include: []string{"acme-*"}}, Actions: read}}}
		if got := s.scopeWarnings(t.Context(), nil, narrowed); got == nil || len(got) != 0 {
			t.Fatalf("an owner that could not be resolved: %#v, want an empty list", got)
		}
	})
	t.Run("R-AUTH-024 a token scope asked before the token exists", func(t *testing.T) {
		ask := func(body string) gen.TokenScopeValidation {
			t.Helper()
			w := httptest.NewRecorder()
			r := httptest.NewRequestWithContext(httpcaller.WithPrincipal(t.Context(), mia), http.MethodPost, "/api/v1/authz/validate-token-scope",
				strings.NewReader(body))
			r.Header.Set("Content-Type", "application/json")
			s.ValidateTokenScope(w, r)
			var out gen.TokenScopeValidation
			if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &out) != nil || out.Warnings == nil {
				t.Fatalf("%s: %d %s", body, w.Code, w.Body)
			}
			return out
		}
		got := ask(`{"scope":{"repositories":[{"repositories":["it/files-local"],"actions":["read"]},` +
			`{"repositories":["it/apt-local"],"packages":{"include":["acme-*"]},"actions":["read"]}]}}`).Warnings
		if len(got) != 1 || got[0].Code != gen.TokenWarningCodePackagePatternsHideIndex || got[0].Pointer != "/scope/repositories/1" {
			t.Fatalf("warnings %+v, want one at /scope/repositories/1", got)
		}
		for _, body := range []string{
			`{"scope":{"inherit":true}}`,
			`{"scope":{"repositories":[{"repositories":["it/apt-local"],"actions":["read"]}]}}`,
			// Q-AUTHZ-461: a Debian repository the caller may not read answers as a selector that matches nothing.
			`{"scope":{"repositories":[{"repositories":["it/apt-secret"],"packages":{"include":["acme-*"]},"actions":["read"]}]}}`,
			`{"scope":{"repositories":[{"repositories":["it/no-such-repository"],"packages":{"include":["acme-*"]},"actions":["read"]}]}}`,
			// A scope the create would refuse (Q-AUTHZ-467): the decision point is not asked, although one selector covers apt-local.
			`{"scope":{"repositories":[{"repositories":["it/apt-local","no selector"],"packages":{"include":["acme-*"]},"actions":["read"]}]}}`,
		} {
			if got := ask(body).Warnings; len(got) != 0 {
				t.Fatalf("%s: warnings %+v, want none", body, got)
			}
		}
		// A service account's reads are counted only for a caller who may issue its technical tokens: the 403 of the create.
		w := httptest.NewRecorder()
		r := httptest.NewRequestWithContext(httpcaller.WithPrincipal(t.Context(), mia), http.MethodPost, "/api/v1/authz/validate-token-scope",
			strings.NewReader(`{"scope":{"inherit":true},"account":{"name":"nightly-mirror"}}`))
		r.Header.Set("Content-Type", "application/json")
		s.ValidateTokenScope(w, r)
		if w.Code != http.StatusForbidden {
			t.Fatalf("a caller who issues no technical token of the account: %d %s, want 403", w.Code, w.Body)
		}
	})
	t.Run("R-CI-013 a CI mapping's inline grants", func(t *testing.T) {
		own := claims.Warning{Code: reason.WarnUnpinnedCondition, Pointer: "/match", Detail: "x"}
		res := ci.MappingResult{Mapping: ci.Mapping{Project: "it", Grants: claims.Spec{Inline: []claims.InlineGrant{
			{Repositories: []string{"apt-local"}, Paths: &claims.PatternSet{Include: []string{"**"}}, Actions: []claims.Action{claims.Read}},
			{Repositories: []string{"apt-local"}, Packages: &claims.PatternSet{Include: []string{"acme-*"}}, Actions: []claims.Action{claims.Read}},
			{Repositories: []string{"files-local"}, Packages: &claims.PatternSet{Include: []string{"acme-*"}}, Actions: []claims.Action{claims.Read}},
		}}}, Warnings: []claims.Warning{own}}
		out := s.savedMappingOut(t.Context(), miaSubject, res)
		if out.Warnings == nil || len(*out.Warnings) != 2 {
			t.Fatalf("warnings %+v", out.Warnings)
		}
		if w := (*out.Warnings)[1]; (*out.Warnings)[0].Code != own.Code || w.Code != reason.WarnPackagePatternsHideIndex || w.Pointer != "/grants/inline/1/packages" {
			t.Fatalf("warnings %+v, want the save's, then package_patterns_hide_index at /grants/inline/1/packages", *out.Warnings)
		}
		if len(res.Warnings) != 1 {
			t.Fatalf("the save's warnings were changed: %+v", res.Warnings)
		}
		// Q-AUTHZ-461: a grant on a Debian repository the saver may not read is answered as one on a repository that does not
		// exist; the administrator, who reads it, is warned.
		secret := ci.MappingResult{Mapping: ci.Mapping{Grants: claims.Spec{Inline: []claims.InlineGrant{
			{Repositories: []string{"it/apt-secret"}, Packages: &claims.PatternSet{Include: []string{"acme-*"}}, Actions: []claims.Action{claims.Read}},
		}}}}
		if out := s.savedMappingOut(t.Context(), miaSubject, secret); out.Warnings != nil && len(*out.Warnings) != 0 {
			t.Fatalf("a saver who may not read apt-secret: warnings %+v, want none", *out.Warnings)
		}
		root := authz.Subject{Kind: principal.KindUser, ID: "u-root", Name: "root"}
		if out := s.savedMappingOut(t.Context(), root, secret); out.Warnings == nil || len(*out.Warnings) != 1 ||
			(*out.Warnings)[0].Code != reason.WarnPackagePatternsHideIndex || (*out.Warnings)[0].Pointer != "/grants/inline/0/packages" {
			t.Fatalf("the administrator: warnings %+v, want package_patterns_hide_index at /grants/inline/0/packages", out.Warnings)
		}
	})
}
