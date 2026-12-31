package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/guided-traffic/quader/internal/api/edge/edgetest"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/ci"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// withTokenService gives the API a manager, a token service with the scope grammar of the composition root and a store that answers
// rows and runs no transaction, as the token operations need.
func withTokenService(t *testing.T, o *Options, rows map[string][][]any) {
	t.Helper()
	store := &overviewStore{db: overviewDB{rows: rows}}
	reg, err := cache.NewRegistry(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	o.API.Store = store
	o.API.Config = apiConfigForTest()
	o.API.Config.MaxRequestBodyBytes = 1 << 16
	o.Auth.Manager = principal.NewManager(principal.ManagerOptions{DB: store})
	o.Auth.Tokens = token.NewService(token.ServiceOptions{DB: store, Cache: reg, Tokens: config.AuthTokens{CacheTTL: time.Minute}, Scope: scope.Options{
		Action:     func(a string) bool { return authz.Action(a).Valid() },
		SystemItem: func(s string) bool { return authz.Capability(s).Valid() },
		Pattern: func(dimension, p string) error {
			switch dimension {
			case "repositories":
				return authz.ValidateSelector(p)
			case "packages":
				return authz.ValidatePackagePattern(p)
			}
			return authz.ValidatePathPattern(p)
		},
	}})
}

// miaPrincipal is a signed-in user without a role, a membership or a grant: she reads what is internal.
var miaPrincipal = httpcaller.Principal{Kind: httpcaller.KindUser, ID: "u-mia", Name: "mia"}

func subjectOf(p httpcaller.Principal) authz.Subject {
	return authz.Subject{Kind: principal.Kind(p.Kind), ID: p.ID, Name: p.Name}
}

// lowerCaseSource is a snapshot of repositories of a format with lower-case paths in the project ops, by key with their level.
type lowerCaseSource map[string]string

func (s lowerCaseSource) Snapshot(context.Context) (*authz.Snapshot, error) {
	out := &authz.Snapshot{Started: time.Now()}
	for key, level := range s {
		out.Repositories = append(out.Repositories, q.AuthzBuildRepositoriesRow{
			ID: int64(len(out.Repositories) + 1), Key: key, Class: "local", Format: "lowfmt", ProjectID: "p1", ProjectKey: "ops",
			VisibilityArtifacts: level, VisibilityWiki: "private",
		})
	}
	return out, nil
}

func (lowerCaseSource) Epochs(context.Context) (authz.Label, error) { return authz.Label{}, nil }

func lowerCaseServer(t *testing.T, repos lowerCaseSource, edit ...func(*catalog.Entry)) *Server {
	t.Helper()
	reg := catalog.NewRegistry()
	entry := catalog.Entry{Facts: catalog.Facts{ID: "lowfmt", Classes: []catalog.Class{catalog.Local}, Layout: "lowfmt", PatternSubject: catalog.SubjectPath, LowerCasePaths: true}}
	for _, f := range edit {
		f(&entry)
	}
	reg.Register(entry)
	e, err := authz.New(authz.Options{
		Source: repos, Changes: noChanges{}, Formats: reg, Config: config.Authz{Cache: config.AuthzCache{MaxStaleness: 10 * time.Second}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	o := Options{Authz: AuthzServices{Engine: e}}
	withTokenService(t, &o, nil)
	o.API.Paging = edgetest.Paging(o.API.Config)
	return New(o)
}

// TestR_AUTHZ_016_ACreateSaysNothingOfAHiddenRepository: a create of a personal token whose path pattern is wrong for a repository the
// caller may not read answers what it answers without that repository, and beside one the caller reads it names that one alone; a CI
// mapping's save is refused in the same way over what its saver reads (Q-AUTHZ-466). Unit, a decision point of at most two
// repositories, milliseconds.
func TestR_AUTHZ_016_ACreateSaysNothingOfAHiddenRepository(t *testing.T) {
	const scopeOf = `{"repositories":[{"repositories":["*/*"],"paths":{"include":["Acme/**"]},"actions":["read"]}]}`
	create := func(s *Server) (int, string) {
		w := httptest.NewRecorder()
		r := httptest.NewRequestWithContext(httpcaller.WithPrincipal(t.Context(), miaPrincipal), http.MethodPost, "/api/v1/tokens",
			strings.NewReader(`{"description":"probe","scope":`+scopeOf+`}`))
		r.Header.Set("Content-Type", "application/json")
		s.CreateToken(w, r, gen.CreateTokenParams{})
		return w.Code, w.Body.String()
	}
	mapping := ci.MappingInput{Grants: claims.Spec{Inline: []claims.InlineGrant{
		{Repositories: []string{"*/*"}, Paths: &claims.PatternSet{Include: []string{"Acme/**"}}, Actions: []claims.Action{claims.Read}},
	}}}
	none, hidden := lowerCaseServer(t, lowerCaseSource{}), lowerCaseServer(t, lowerCaseSource{"secret": "private"})
	both := lowerCaseServer(t, lowerCaseSource{"a-secret": "private", "open": "internal"})

	t.Run("R-AUTH-027 a create over a hidden repository", func(t *testing.T) {
		// The request passes every check of the handler and ends at the store, which runs no transaction here.
		wantCode, want := create(none)
		if wantCode != http.StatusInternalServerError {
			t.Fatalf("without a repository: %d %s, want the store's failure", wantCode, want)
		}
		if code, got := create(hidden); code != wantCode || got != want || strings.Contains(got, "ops") {
			t.Errorf("%d %s, want the answer without the repository: %d %s", code, got, wantCode, want)
		}
		ctx := httpcaller.WithPrincipal(t.Context(), miaPrincipal)
		if err := hidden.refusePathPatterns(ctx, selfOwner(miaPrincipal), []byte(scopeOf)); err != nil {
			t.Errorf("the pattern is refused for a repository the caller may not read: %v", err)
		}
	})
	t.Run("R-AUTH-027 a create over a readable repository beside a hidden one", func(t *testing.T) {
		if code, got := create(both); code != http.StatusUnprocessableEntity || !strings.Contains(got, "ops/open") || strings.Contains(got, "a-secret") {
			t.Errorf("%d %s, want 422 naming ops/open alone", code, got)
		}
	})
	t.Run("R-CI-013 a CI mapping's save", func(t *testing.T) {
		if err := hidden.refuseInlinePaths(t.Context(), subjectOf(miaPrincipal), mapping, ""); err != nil {
			t.Errorf("the pattern is refused for a repository the saver may not read: %v", err)
		}
		e, ok := errs.As(both.refuseInlinePaths(t.Context(), subjectOf(miaPrincipal), mapping, ""))
		if !ok || e.Code != errs.CodeInvalidPattern || len(e.Fields) != 1 || !strings.Contains(e.Detail, "ops/open") || e.Fields[0].Repository != "" {
			t.Errorf("got %+v, want 422 invalid_pattern naming ops/open in its sentence", e)
		}
	})
}

// TestR_AUTH_028_TheOwnerFilterTellsNoMissingAccountFromAForeignOne: a caller without tokens:read who filters the token list by a
// service account gets its own tokens, whether the account exists in a project it does not own, exists at the instance or does not
// exist (Q-AUTH-699); a holder of tokens:read gets the account's, and none for a missing one. Unit, two rows, milliseconds.
func TestR_AUTH_028_TheOwnerFilterTellsNoMissingAccountFromAForeignOne(t *testing.T) {
	at := pgtype.Timestamptz{Time: time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC), Valid: true}
	account := func(name, project string) []any {
		return []any{factAdmin, name, "active", at, int64(1), "", project, "", int64(0), []string{}, int64(1)}
	}
	list := func(t *testing.T, held grants, accounts [][]any, owner string) string {
		t.Helper()
		s := newSetup(t, func(o *Options) {
			withTokenService(t, o, map[string][][]any{
				"IdentityGetServiceAccount": accounts, "IdentityListTokens": {tokenRow(factOwn, factCaller, "alice")},
				"IdentityAdminHolderIDs": {}, "IdentityDeclaredRoles": {}, "IdentityActiveRepository": {},
			})
			o.Access = held
		}, authed)
		w := s.get("/api/v1/tokens?owner=" + owner)
		if w.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", owner, w.Code, w.Body)
		}
		var page struct{ Items []struct{ ID string } }
		if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		if len(page.Items) > 0 && page.Items[0].ID != factOwn {
			t.Fatalf("%s: %s", owner, w.Body)
		}
		return w.Body.String()
	}
	own := list(t, grants{}, nil, "me")
	for _, tc := range []struct {
		name, owner string
		accounts    [][]any
	}{
		{"a missing account of the instance", "sa:ghost", nil},
		{"a missing account of a project", "sa:ops/ghost", nil},
		{"a missing account of a repository", "sa:ops/npm/ghost", nil},
		{"a text that names no account", "sa:a/b/c/d", nil},
		{"an account of the instance", "sa:mirror", [][]any{account("mirror", "")}},
		{"an account of another project", "sa:ops/mirror", [][]any{account("ops/mirror", "ops")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := list(t, grants{}, tc.accounts, tc.owner); got != own {
				t.Errorf("%s, want the caller's own list %s", got, own)
			}
		})
	}
	t.Run("a holder of tokens:read sees that an account is missing", func(t *testing.T) {
		if got := list(t, grants{"tokens:read": true}, nil, "sa:ghost"); strings.Contains(got, factOwn) {
			t.Errorf("%s, want an empty list", got)
		}
	})
}
