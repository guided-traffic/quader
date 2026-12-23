package v1

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/ci"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// noPathSource is the decision point's snapshot of two repositories of the project it: one of a format whose packages have no
// path, as Debian's, and one of a format whose packages have one; every signed-in user reads both.
type noPathSource struct{}

func (noPathSource) Snapshot(context.Context) (*authz.Snapshot, error) {
	repo := func(id int64, key, format string) q.AuthzBuildRepositoriesRow {
		return q.AuthzBuildRepositoriesRow{
			ID: id, Key: key, Class: "local", Format: format, ProjectID: "p1", ProjectKey: "it",
			VisibilityArtifacts: "internal", VisibilityWiki: "private",
		}
	}
	return &authz.Snapshot{Started: time.Now(), Repositories: []q.AuthzBuildRepositoriesRow{
		repo(1, "apt-local", "aptfmt"), repo(2, "files-local", "pathfmt"),
	}}, nil
}

func (noPathSource) Epochs(context.Context) (authz.Label, error) { return authz.Label{}, nil }

// noPathServer is the API over a real decision point whose index holds the two repositories of noPathSource.
func noPathServer(t *testing.T) *Server {
	t.Helper()
	reg := catalog.NewRegistry()
	reg.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "aptfmt", Classes: []catalog.Class{catalog.Local}, Layout: "aptfmt", PatternSubject: catalog.SubjectName, PackageNames: true,
		NoPackageDocument: "an APT archive has no document per package",
	}, Names: identityNames{}})
	reg.Register(catalog.Entry{Facts: catalog.Facts{ID: "pathfmt", Classes: []catalog.Class{catalog.Local}, Layout: "pathfmt", PatternSubject: catalog.SubjectPath}})
	e, err := authz.New(authz.Options{
		Source: noPathSource{}, Changes: noChanges{}, Formats: reg,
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

// identityNames is a name rule that takes every non-empty name as written.
type identityNames struct{}

func (identityNames) Normalize(n string) (string, bool) { return n, n != "" }

// TestR_AUTHZ_005_ATokenScopeAndACIInlineGrantRefuseAPathPatternWherePackagesHaveNoPath: the token API refuses a scope whose
// element restricts the paths of a repository whose packages have no path with 422 invalid_scope and the sentence (R-AUTH-027,
// Q-AUTHZ-343); the CI mapping API refuses such an inline grant with 422 invalid_pattern at each pattern that restricts, the
// repository named on the entry. An include of everything and a repository whose packages have a path pass.
func TestR_AUTHZ_005_ATokenScopeAndACIInlineGrantRefuseAPathPatternWherePackagesHaveNoPath(t *testing.T) {
	s := noPathServer(t)
	ctx, mia := httpcaller.WithPrincipal(t.Context(), miaPrincipal), subjectOf(miaPrincipal)
	for _, tc := range []struct {
		name, scope string
		refused     bool
	}{
		{"an exclude over the APT repository", `{"repositories":[{"repositories":["it/apt-local"],"paths":{"exclude":["pool/main/s/**"]},"actions":["read"]}]}`, true},
		{"an include of everything over the APT repository", `{"repositories":[{"repositories":["it/apt-local"],"paths":{"include":["**"]},"actions":["read"]}]}`, false},
		{"an exclude over the repository whose packages have a path", `{"repositories":[{"repositories":["it/files-local"],"paths":{"exclude":["secret/**"]},"actions":["read"]}]}`, false},
	} {
		t.Run("R-AUTH-027 "+tc.name, func(t *testing.T) {
			raw := []byte(tc.scope)
			err := s.refusePathPatterns(ctx, selfOwner(miaPrincipal), raw)
			if !tc.refused {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			e, ok := errs.As(err)
			if !ok || e.Code != errs.CodeInvalidScope || e.Status() != 422 || !strings.Contains(e.Detail, "an APT archive has no document per package") {
				t.Fatalf("got %v, want 422 %s with the reason", err, errs.CodeInvalidScope)
			}
		})
	}

	mapping := func(repos []string, include, exclude []string) ci.MappingInput {
		return ci.MappingInput{Grants: claims.Spec{Inline: []claims.InlineGrant{
			{Repositories: []string{"it/files-local"}, Packages: &claims.PatternSet{Include: []string{"x"}}, Actions: []claims.Action{"read"}},
			{Repositories: repos, Paths: &claims.PatternSet{Include: include, Exclude: exclude}, Actions: []claims.Action{"read"}},
		}}}
	}
	t.Run("R-CI-013 an inline grant is refused at each pattern that restricts", func(t *testing.T) {
		err := s.refuseInlinePaths(ctx, mia, mapping([]string{"@any"}, []string{"pool/**"}, []string{"pool/main/s/**"}), "")
		e, ok := errs.As(err)
		if !ok || e.Code != errs.CodeInvalidPattern || len(e.Fields) != 2 {
			t.Fatalf("got %v", err)
		}
		for i, want := range []string{"/grants/inline/1/paths/include/0", "/grants/inline/1/paths/exclude/0"} {
			if f := e.Fields[i]; f.Pointer != want || f.Repository != "it/apt-local" || f.Rule() != errs.ReasonPattern.String() {
				t.Errorf("field %d = %+v, want %s", i, f, want)
			}
		}
	})
	t.Run("R-CI-013 an inline grant with an include of everything passes", func(t *testing.T) {
		if err := s.refuseInlinePaths(ctx, mia, mapping([]string{"it/apt-local"}, []string{"**"}, nil), ""); err != nil {
			t.Fatal(err)
		}
	})
}
