package v1

import (
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/ci"
	"github.com/guided-traffic/quader/internal/ci/account"
	"github.com/guided-traffic/quader/internal/ci/browse"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/httpserver"
)

// The pipeline picker (ci-federation.md R-CI-038, api-and-ui.md R-UI-281): the browse calls read one page at the provider with
// the caller's connected account, in a UI session only (accountCaller answers 403 session_required to any other credential);
// conditions:from-pick turns what was picked into a mapping's condition, storing nothing.

func (s *Server) browser(w http.ResponseWriter, r *http.Request) (*browse.Service, account.Caller, bool) {
	svc, ok := s.accounts(w, r)
	if !ok {
		return nil, account.Caller{}, false
	}
	c, err := accountCaller(r)
	if err != nil {
		httpserver.Problem(w, r, err)
		return nil, account.Caller{}, false
	}
	return browse.NewService(svc), c, true
}

func query(q, cursor, only *string) browse.Query {
	return browse.Query{Search: derefStr(q), Cursor: derefStr(cursor), Only: derefStr(only)}
}

func next(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}

// BrowseCiTenants implements GET /api/v1/users/me/ci-accounts/{id}/browse/tenants.
func (s *Server) BrowseCiTenants(w http.ResponseWriter, r *http.Request, id openapi_types.UUID, p gen.BrowseCiTenantsParams) {
	svc, a, ok := s.browser(w, r)
	if !ok {
		return
	}
	page, err := svc.Tenants(r.Context(), a, id.String(), query(p.Q, p.Cursor, p.Only))
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	out := gen.CiBrowseTenantPage{Items: make([]gen.CiBrowseTenant, 0, len(page.Items)), Next: next(page.Next)}
	for _, t := range page.Items {
		out.Items = append(out.Items, gen.CiBrowseTenant{Id: t.ID, Name: t.Name, Kind: t.Kind, Key: t.Key})
	}
	writeJSON(w, r, http.StatusOK, out)
}

// BrowseCiRepositories implements GET /api/v1/users/me/ci-accounts/{id}/browse/repositories.
func (s *Server) BrowseCiRepositories(w http.ResponseWriter, r *http.Request, id openapi_types.UUID, p gen.BrowseCiRepositoriesParams) {
	svc, a, ok := s.browser(w, r)
	if !ok {
		return
	}
	page, err := svc.Repositories(r.Context(), a, id.String(), p.Tenant, query(p.Q, p.Cursor, nil))
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	out := gen.CiBrowseRepositoryPage{Items: make([]gen.CiBrowseRepository, 0, len(page.Items)), Next: next(page.Next)}
	for _, x := range page.Items {
		out.Items = append(out.Items, gen.CiBrowseRepository{Id: x.ID, Path: x.Path, Key: x.Key, Private: x.Private, DefaultBranch: next(x.DefaultBranch)})
	}
	writeJSON(w, r, http.StatusOK, out)
}

// BrowseCiBranches implements GET /api/v1/users/me/ci-accounts/{id}/browse/branches.
func (s *Server) BrowseCiBranches(w http.ResponseWriter, r *http.Request, id openapi_types.UUID, p gen.BrowseCiBranchesParams) {
	svc, a, ok := s.browser(w, r)
	if !ok {
		return
	}
	page, err := svc.Branches(r.Context(), a, id.String(), p.Repository, query(p.Q, p.Cursor, nil))
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	out := gen.CiBrowseBranchPage{Items: make([]gen.CiBrowseBranch, 0, len(page.Items)), Next: next(page.Next)}
	for _, b := range page.Items {
		out.Items = append(out.Items, gen.CiBrowseBranch{Name: b.Name, Protected: b.Protected})
	}
	writeJSON(w, r, http.StatusOK, out)
}

// BrowseCiEnvironments implements GET /api/v1/users/me/ci-accounts/{id}/browse/environments.
func (s *Server) BrowseCiEnvironments(w http.ResponseWriter, r *http.Request, id openapi_types.UUID, p gen.BrowseCiEnvironmentsParams) {
	svc, a, ok := s.browser(w, r)
	if !ok {
		return
	}
	page, err := svc.Environments(r.Context(), a, id.String(), p.Repository, query(p.Q, p.Cursor, nil))
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	out := gen.CiBrowseEnvironmentPage{Items: make([]gen.CiBrowseEnvironment, 0, len(page.Items)), Next: next(page.Next)}
	for _, e := range page.Items {
		out.Items = append(out.Items, gen.CiBrowseEnvironment{Name: e.Name})
	}
	writeJSON(w, r, http.StatusOK, out)
}

// decodePick reads a pick body.
func (s *Server) decodePick(w http.ResponseWriter, r *http.Request) (ci.Pick, error) {
	var body gen.CiPick
	if err := DecodeJSON(w, r, &body, s.bodyLimit()); err != nil {
		return ci.Pick{}, err
	}
	p := ci.Pick{Branch: derefStr(body.Branch), Environment: derefStr(body.Environment), Write: body.Write != nil && *body.Write}
	if body.Tenant != nil {
		p.Tenant = &ci.PickedTenant{ID: body.Tenant.Id, Name: body.Tenant.Name}
	}
	if body.Repository != nil {
		p.Repository = &ci.PickedRepository{ID: body.Repository.Id, Path: body.Repository.Path}
	}
	return p, nil
}

// pickOut is the answer of conditions:from-pick: the condition in its wire form and the labels.
type pickOut struct {
	Match  claims.Node       `json:"match"`
	Labels map[string]string `json:"labels"`
}

// CiConditionFromPick implements POST /api/v1/ci/issuers/{issuer}/conditions:from-pick.
func (s *Server) CiConditionFromPick(w http.ResponseWriter, r *http.Request, issuer string) {
	svc, err := s.ciMappingService()
	var p ci.Pick
	if err == nil {
		p, err = s.decodePick(w, r)
	}
	var out ci.PickCondition
	if err == nil {
		out, err = svc.FromPick(r.Context(), issuer, p)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, pickOut{Match: out.Match, Labels: out.Labels})
}

// ProjectCiConditionFromPick implements POST /api/v1/projects/{key}/ci/issuers/{issuer}/conditions:from-pick.
func (s *Server) ProjectCiConditionFromPick(w http.ResponseWriter, r *http.Request, key, issuer string) {
	svc, err := s.projectMappings(r, "ci:read", key)
	var p ci.Pick
	if err == nil {
		p, err = s.decodePick(w, r)
	}
	var out ci.PickCondition
	if err == nil {
		out, err = svc.FromPickIn(r.Context(), key, issuer, p)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, pickOut{Match: out.Match, Labels: out.Labels})
}
