package v1

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/ci"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/qname"
)

// The CI operations of a project (Q-CI-26), work packages W1 (the issuer choices), W3 (the mappings, the dry
// run and the snippet) and W5 (the issuances). The declaration is {permission: ci:read | ci:write | tokens:read,
// project: path.projectKey, projectRole: maintainer}: the shared step admits the capability holder and a Maintainer or
// an Owner of the project of the path (Q-CI-97). A Maintainer that is not the project's Owner and holds no ci:write
// writes within its own rights: the create, the replace and the delete pass ownRights to the service (Q-CI-98).
//
// What each handler does beyond the narrowing, with the service of internal/ci:
//
//   - listProjectCiIssuers: Issuers.Choices, read-only (W1).
//   - list, get, create, replace, delete of a mapping: Mappings.ListIn, GetIn, CreateIn, ReplaceIn,
//     DeleteIn with the project from the path; the bounds of a project mapping (a name within the project, no groups,
//     the project's policies and repositories) are the service's; a mapping of another tier is 404 (W3).
//   - evaluateProjectCiMappings: Mappings.EvaluateIn, the project's tier only (W3).
//   - getProjectCiSnippet: the snippet of a mapping of the project's tier, GetIn first (W3).
//   - listProjectCiIssuances: Issuances.ListForProject (W5).

// projectMappings narrows the caller to the project and returns the mapping service.
func (s *Server) projectMappings(_ *http.Request, _, _ string) (ci.Mappings, error) {
	return s.ciMappingService()
}

// ownRights are the bounds of a project mapping's write by its caller (R-CI-019, Q-CI-97, Q-CI-98): nil for the holder of
// ci:write and for an Owner of the project, who write within the rules of the tier alone; for a Maintainer, what it holds itself,
// asked of the request's index: the actions of its role on every repository of the project (ProjectWide) and, per repository a
// grant names by its key, the caller's own check (R-AUTHZ-023). The shared step admitted the caller as one of the three.
func (s *Server) ownRights(r *http.Request, project string) (*claims.Rights, error) {
	ctx := r.Context()
	if held, err := s.holds(ctx, "ci:write"); err != nil || held {
		return nil, err
	}
	if pa, ok := s.o.Access.(ProjectAccess); ok {
		if owns, err := pa.Owns(ctx, project); err != nil || owns {
			return nil, err
		}
	}
	if s.o.Authz.Engine == nil {
		return nil, errNoDecisionPoint()
	}
	acc, err := edge.Resolve(ctx, s.o.Authz.Engine, caller(r))
	if err != nil {
		return nil, err
	}
	var wide []claims.Action
	for _, a := range acc.ProjectWide(project).Strings() {
		wide = append(wide, claims.Action(a))
	}
	holds := func(key string, a claims.Action) bool {
		name := qname.Repo{Project: project, Key: key}
		if acc.Know(ctx, name) != nil {
			return false
		}
		got, err := acc.Check([]authz.CheckItem{{Repository: name, Action: authz.Action(a)}})
		return err == nil && len(got) == 1 && got[0]
	}
	return &claims.Rights{Project: project, Wide: wide, Holds: holds}, nil
}

// ListProjectCiIssuers implements GET /api/v1/projects/{key}/ci/issuers: the issuers read-only, name,
// kind, issuer URL and public_issuer, for a project Owner who chooses one (Q-CI-26).
func (s *Server) ListProjectCiIssuers(w http.ResponseWriter, r *http.Request, _ string) {
	svc, err := s.ciIssuerService()
	var choices []ci.IssuerChoice
	if err == nil {
		choices, err = svc.Choices(r.Context())
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	items := make([]gen.CiIssuerChoice, 0, len(choices))
	for _, c := range choices {
		items = append(items, issuerChoiceOut(c))
	}
	writeJSON(w, r, http.StatusOK, gen.CiIssuerChoiceList{Items: items})
}

// issuerChoiceOut is an issuer choice as the API shows it (CiIssuerChoice): to a project Owner and to a delegate (R-CI-023).
func issuerChoiceOut(c ci.IssuerChoice) gen.CiIssuerChoice {
	item := gen.CiIssuerChoice{
		Name: c.Name, Kind: c.Kind, Issuer: c.Issuer, PublicIssuer: c.PublicIssuer, PinClaims: orEmpty(c.PinClaims),
		ProtectionClaim: refOut(c.ProtectionClaim), RepositoryClaim: refOut(c.RepositoryClaim), RefClaim: refOut(c.RefClaim),
		EnvironmentClaim: refOut(c.EnvironmentClaim),
	}
	if c.Recipe != "" {
		r := c.Recipe
		item.Recipe = &r
	}
	if c.BrowseProvider != "" {
		b := c.BrowseProvider
		item.BrowseProvider = &b
	}
	return item
}

// projectMappingHref is the absolute URL of a mapping of a project.
func projectMappingHref(r *http.Request, project, issuer, name string) string {
	return location(r, "/api/v1/projects/"+project+"/ci/mappings/"+issuer+"/"+name)
}

// ListProjectCiMappings implements GET /api/v1/projects/{key}/ci/mappings.
func (s *Server) ListProjectCiMappings(w http.ResponseWriter, r *http.Request, key string) {
	svc, err := s.projectMappings(r, "ci:read", key)
	var list []ci.Mapping
	if err == nil {
		list, err = svc.ListIn(r.Context(), key)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, mappingListOut(list))
}

// CreateProjectCiMapping implements POST /api/v1/projects/{key}/ci/mappings.
func (s *Server) CreateProjectCiMapping(w http.ResponseWriter, r *http.Request, key string, _ gen.CreateProjectCiMappingParams) {
	svc, err := s.projectMappings(r, "ci:write", key)
	if err == nil {
		err = refuseExternalIssuer(r.Context())
	}
	var in ci.MappingInput
	var body []byte
	if err == nil {
		in, body, err = s.decodeMappingBody(w, r)
	}
	if err == nil {
		err = s.refuseInlinePaths(in, key)
	}
	var rights *claims.Rights
	if err == nil {
		rights, err = s.ownRights(r, key)
	}
	if err == nil && s.idem == nil {
		err = unavailable("The idempotency store")
	}
	if err == nil {
		create := func(ctx context.Context, tx meta.Tx, actor ci.Actor) (ci.MappingResult, error) {
			return svc.CreateInTx(ctx, tx, actor, key, rights, in)
		}
		err = s.idem.Do(w, r, body, s.mappingCreate(r, create, func(m ci.Mapping) string { return projectMappingHref(r, key, m.Issuer, m.Name) }))
	}
	if err != nil {
		httpserver.Problem(w, r, err)
	}
}

// GetProjectCiMapping implements GET /api/v1/projects/{key}/ci/mappings/{issuer}/{name}.
func (s *Server) GetProjectCiMapping(w http.ResponseWriter, r *http.Request, key, issuer, name string) {
	svc, err := s.projectMappings(r, "ci:read", key)
	var m ci.Mapping
	if err == nil {
		m, err = svc.GetIn(r.Context(), key, issuer, name)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	if NotModified(w, r, ETag(m.Version, "")) {
		return
	}
	SetETag(w, m.Version, "")
	writeJSON(w, r, http.StatusOK, mappingOut(m, nil, false))
}

// ReplaceProjectCiMapping implements PUT /api/v1/projects/{key}/ci/mappings/{issuer}/{name}.
func (s *Server) ReplaceProjectCiMapping(w http.ResponseWriter, r *http.Request, key, issuer, name string, _ gen.ReplaceProjectCiMappingParams) {
	svc, err := s.projectMappings(r, "ci:write", key)
	if err == nil {
		err = refuseExternalIssuer(r.Context())
	}
	var pre Precondition
	if err == nil {
		pre, err = ParseIfMatch(r)
	}
	if err == nil {
		err = pre.Require()
	}
	var in ci.MappingInput
	if err == nil {
		in, err = s.decodeMapping(w, r)
	}
	if err == nil {
		err = s.refuseInlinePaths(in, key)
	}
	var rights *claims.Rights
	if err == nil {
		rights, err = s.ownRights(r, key)
	}
	var res ci.MappingResult
	if err == nil {
		res, err = svc.ReplaceIn(r.Context(), caller(r), key, rights, issuer, name, expectedRevision(pre), in)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	SetETag(w, res.Mapping.Version, "")
	writeJSON(w, r, http.StatusOK, mappingOut(res.Mapping, res.Warnings, true))
}

// DeleteProjectCiMapping implements DELETE /api/v1/projects/{key}/ci/mappings/{issuer}/{name}.
func (s *Server) DeleteProjectCiMapping(w http.ResponseWriter, r *http.Request, key, issuer, name string, _ gen.DeleteProjectCiMappingParams) {
	svc, err := s.projectMappings(r, "ci:write", key)
	var pre Precondition
	if err == nil {
		pre, err = ParseIfMatch(r)
	}
	var rights *claims.Rights
	if err == nil {
		rights, err = s.ownRights(r, key)
	}
	if err == nil {
		err = svc.DeleteIn(r.Context(), caller(r), key, rights, issuer, name, expectedRevision(pre))
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// EvaluateProjectCiMappings implements POST /api/v1/projects/{key}/ci/issuers/{issuer}/evaluate: the dry run
// over the project's tier only.
func (s *Server) EvaluateProjectCiMappings(w http.ResponseWriter, r *http.Request, key, issuer string) {
	svc, err := s.projectMappings(r, "ci:read", key)
	var req ci.EvaluateRequest
	if err == nil {
		req, err = s.decodeEvaluate(w, r)
	}
	var res ci.EvaluateResult
	if err == nil {
		res, err = svc.EvaluateIn(r.Context(), key, issuer, req)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, evaluateOut(res))
}

// GetProjectCiSnippet implements GET /api/v1/projects/{key}/ci/issuers/{issuer}/snippets/{kind}: the snippet
// of a mapping of the project's tier; a mapping of another tier is 404 (GetIn).
func (s *Server) GetProjectCiSnippet(w http.ResponseWriter, r *http.Request, key, issuer, kind string, params gen.GetProjectCiSnippetParams) {
	svc, err := s.projectMappings(r, "ci:read", key)
	if err == nil && params.Mapping != "" {
		_, err = svc.GetIn(r.Context(), key, issuer, params.Mapping)
	}
	var text string
	if err == nil {
		var format *string
		if params.Format != nil {
			f := string(*params.Format)
			format = &f
		}
		req := snippetRequest(r.Context(), kind, params.Mapping, format)
		req.Project = key
		text, err = svc.Snippet(r.Context(), issuer, req)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeSnippet(w, text)
}

// ListProjectCiIssuances implements GET /api/v1/projects/{key}/ci/issuances (Q-CI-26, built by W5): the records of
// tokens whose contributing mappings include a mapping of the project's tier, newest first, each showing the
// project's mappings only. A project the caller does not administer is 404 before anything is read.
func (s *Server) ListProjectCiIssuances(w http.ResponseWriter, r *http.Request, key string, _ gen.ListProjectCiIssuancesParams) {
	svc, err := s.ciIssuanceService()
	var lq ListQuery
	var f ci.IssuanceFilter
	if err == nil {
		lq, f, err = s.issuanceQuery(r, ListSpec{Filters: []string{"issuer", "jobId", "active"}})
	}
	var page ci.IssuancePage
	if err == nil {
		page, err = svc.ListForProject(r.Context(), key, f)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	WritePage(w, r, MapPage(NewPage(lq, page.Items, ci.IssuanceSortKey), issuanceBody))
}
