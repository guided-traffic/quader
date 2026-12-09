package v1

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/ci"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
)

// The issuance operations (R-CI-020), work package W5: tokens:read for the list and the read, tokens:revoke for
// the bulk revoke (the declarations are in the document; the auditor role holds tokens:read, R-AUTHZ-011). The
// list pages by cursor (R-API-010) newest first; the bulk revoke needs `issuer` and at least one of projectId,
// pipelineId, jobId, mapping (422 otherwise) and answers {"revoked": n}. A record holds no token, no hash and no
// claim outside the allowlist; the service ([ci.Issuances], [ci.Revoker]) owns the queries, the transaction and
// the events.

// issuanceListSpec is what the list accepts besides limit and cursor (R-API-011).
var issuanceListSpec = ListSpec{Filters: []string{"issuer", "repositoryId", "repositoryPath", "runId", "jobId", "mapping", "active", "from", "to"}}

func (s *Server) ciIssuanceService() (ci.Issuances, error) {
	if s.o.CI.Issuances == nil {
		return nil, unavailable("The CI issuance service")
	}
	return s.o.CI.Issuances, nil
}

// ListCiIssuances implements GET /api/v1/ci/issuances.
func (s *Server) ListCiIssuances(w http.ResponseWriter, r *http.Request, _ gen.ListCiIssuancesParams) {
	svc, err := s.ciIssuanceService()
	var lq ListQuery
	var f ci.IssuanceFilter
	if err == nil {
		lq, f, err = s.issuanceQuery(r, issuanceListSpec)
	}
	var page ci.IssuancePage
	if err == nil {
		page, err = svc.List(r.Context(), f)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	WritePage(w, r, MapPage(NewPage(lq, page.Items, ci.IssuanceSortKey), issuanceBody))
}

// GetCiIssuance implements GET /api/v1/ci/issuances/{tokenId}.
func (s *Server) GetCiIssuance(w http.ResponseWriter, r *http.Request, tokenID openapi_types.UUID) {
	svc, err := s.ciIssuanceService()
	var is ci.Issuance
	var use ci.Usage
	if err == nil {
		is, use, err = svc.Get(r.Context(), tokenID.String())
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	out := gen.CiIssuanceDetail{Issuance: issuanceBody(is)}
	out.Usage.Requests, out.Usage.LastUsedAt, out.Usage.PackagesDeployed = use.Requests, use.LastUsedAt, orEmpty(use.PackagesDeployed)
	writeJSON(w, r, http.StatusOK, out)
}

// RevokeCiIssuances implements POST /api/v1/ci/issuances/revoke.
func (s *Server) RevokeCiIssuances(w http.ResponseWriter, r *http.Request) {
	if s.o.CI.Revoker == nil {
		httpserver.Problem(w, r, unavailable("The CI revocation service"))
		return
	}
	var body gen.CiRevokeRequest
	err := DecodeJSON(w, r, &body, s.bodyLimit())
	var done ci.Revoked
	if err == nil {
		done, err = s.o.CI.Revoker.RevokeMatching(r.Context(), caller(r), ci.RevokeFilter{
			Issuer: body.Issuer, RepositoryID: ciOptional(body.RepositoryId), RunID: ciOptional(body.RunId), JobID: ciOptional(body.JobId),
			Mapping: ciOptional(body.Mapping),
		})
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, gen.CiRevokeResult{Revoked: len(done.TokenIDs)})
}

// issuanceQuery parses the list query: the filters, active as a boolean, from and to as RFC 3339 instants, and
// the cursor as the sort key of the last record of the previous page.
func (s *Server) issuanceQuery(r *http.Request, spec ListSpec) (ListQuery, ci.IssuanceFilter, error) {
	lq, err := ParseList(r, spec, s.o.API.Config)
	if err != nil {
		return lq, ci.IssuanceFilter{}, err
	}
	f := ci.IssuanceFilter{
		Issuer: lq.First("issuer"), RepositoryID: lq.First("repositoryId"), RepositoryPath: lq.First("repositoryPath"),
		RunID: lq.First("runId"), JobID: lq.First("jobId"), Mapping: lq.First("mapping"), Limit: lq.FetchLimit(),
	}
	switch lq.First("active") {
	case "":
	case "true", "false":
		b := lq.First("active") == "true"
		f.Active = &b
	default:
		return lq, f, errs.E(errs.Invalid, errs.CodeInvalid, "The query parameter active must be true or false.")
	}
	for name, dst := range map[string]**time.Time{"from": &f.From, "to": &f.To} {
		if lq.First(name) == "" {
			continue
		}
		t, err := time.Parse(time.RFC3339, lq.First(name))
		if err != nil {
			return lq, f, errs.E(errs.Invalid, errs.CodeInvalid, "The query parameter "+name+" must be an RFC 3339 time.")
		}
		*dst = &t
	}
	if len(lq.After) > 0 {
		if len(lq.After) != 2 {
			return lq, f, invalidCursor()
		}
		f.Cursor = strings.Join(lq.After, ",")
	}
	return lq, f, nil
}

// issuanceBody renders a record as the API shows it (CiIssuance).
func issuanceBody(is ci.Issuance) gen.CiIssuance {
	out := gen.CiIssuance{
		TokenId: parseUUID(is.TokenID), Issuer: is.Issuer, MappingNames: orEmpty(is.MappingNames),
		RepositoryId: nonEmpty(is.RepositoryID), JobId: nonEmpty(is.JobID),
		Claims: is.Claims, GrantedScope: is.GrantedScope,
		IssuedAt: is.IssuedAt, ExpiresAt: is.ExpiresAt, RevokedAt: is.RevokedAt, Active: is.Active(), State: gen.CiIssuanceState(is.State),
		Jti: nonEmpty(is.JTI), RepositoryPath: nonEmpty(is.RepositoryPath), TenantId: nonEmpty(is.TenantID),
		RunId: nonEmpty(is.RunID), Ref: nonEmpty(is.Ref), RefType: nonEmpty(is.RefType), RefProtected: is.RefProtected,
		Event: nonEmpty(is.Event), Environment: nonEmpty(is.Environment), Sha: nonEmpty(is.SHA),
		ActorId: nonEmpty(is.ActorID), ActorLogin: nonEmpty(is.ActorLogin), Workflow: nonEmpty(is.Workflow), RequestedScope: nonEmpty(is.RequestedScope),
		ClientIp: nonEmpty(is.ClientIP), UserAgent: nonEmpty(is.UserAgent),
	}
	if out.Claims == nil {
		out.Claims = map[string]any{}
	}
	// The bundle's group IDs with their names now (R-CI-020): null for a group deleted since.
	out.Groups = make([]gen.CiIssuanceGroup, 0, len(is.Groups))
	for _, g := range is.Groups {
		out.Groups = append(out.Groups, gen.CiIssuanceGroup{Id: g.ID, Name: nonEmpty(g.Name), FromClaim: g.FromClaim})
	}
	out.Derived = derivedBody(is)
	// The bundle is shown in its stored form, the JSON of claims.Frozen (Q-CI-17).
	raw, _ := json.Marshal(is.Grants)
	_ = json.Unmarshal(raw, &out.Grants)
	if out.Grants == nil {
		out.Grants = map[string]any{}
	}
	return out
}

// derivedBody is what the record's contributions derived from the job's subject (R-CI-024, Q-CI-107), with the names the
// principals have now; a project's view keeps only the bound flag (ci.IssuanceStore.ListForProject).
func derivedBody(is ci.Issuance) gen.CiIssuanceDerived {
	d := gen.CiIssuanceDerived{
		TriggeringUserBound: is.Derived.TriggeringUserBound,
		ServiceAccounts:     make([]gen.CiIssuancePrincipal, 0, len(is.Derived.ServiceAccounts)),
	}
	if u := is.Derived.TriggeringUser; u != nil {
		d.TriggeringUser = &gen.CiIssuancePrincipal{Id: u.ID, Name: nonEmpty(u.Name)}
	}
	for _, a := range is.Derived.ServiceAccounts {
		d.ServiceAccounts = append(d.ServiceAccounts, gen.CiIssuancePrincipal{Id: a.ID, Name: nonEmpty(a.Name)})
	}
	if ig := is.ClaimGroupsIgnored; ig != nil {
		names := make([]gen.CiIgnoredClaimGroup, 0, len(ig.Names))
		for _, n := range ig.Names {
			names = append(names, gen.CiIgnoredClaimGroup{Name: n.Name, Reason: gen.CiIgnoredClaimGroupReason(n.Reason)})
		}
		d.ClaimGroupsIgnored = &gen.CiClaimGroupsIgnored{Names: names, Count: ig.Count}
	}
	return d
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// ciOptional is the value of an optional string member, "" when absent.
func ciOptional(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
