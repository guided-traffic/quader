package v1

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/ci"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/httpserver"
)

// The delegations of an issuer's mappings (R-CI-023). The declarations are in the document: ci:read for the reads (the
// delegate reads its own delegation, ciDelegation: path.id), ci:write with recent authentication for create, replace and
// delete, x-quader-if-match required on the replace. The mappings of a delegation's tier are the issuer's mapping routes
// with ?tier=delegation:<id> (ci_mappings_api.go). The service ([ci.Delegations]) owns the rules, the transaction, the
// cascade of a delete and the audit events.

// ciDelegationIn is the request body of a create and a replace (CiDelegationInput); the members a read shows are accepted
// and ignored.
type ciDelegationIn struct {
	Delegate             string          `json:"delegate"`
	AllowedRepositoryIDs []string        `json:"allowedRepositoryIds"`
	AllowedTenantIDs     []string        `json:"allowedTenantIds"`
	AllowedRepositories  []string        `json:"allowedRepositories"`
	AllowedActions       []claims.Action `json:"allowedActions"`
	MaxTTL               *int64          `json:"maxTtlSeconds"`
	Description          string          `json:"description"`

	ReadOnlyID           json.RawMessage `json:"id"`
	ReadOnlyIssuer       json.RawMessage `json:"issuer"`
	ReadOnlyTier         json.RawMessage `json:"tier"`
	ReadOnlyMappingCount json.RawMessage `json:"mappingCount"`
	ReadOnlyVersion      json.RawMessage `json:"version"`
	ReadOnlyCreatedBy    json.RawMessage `json:"createdBy"`
	ReadOnlyCreatedAt    json.RawMessage `json:"createdAt"`
	ReadOnlyUpdatedAt    json.RawMessage `json:"updatedAt"`
	ReadOnlyProfile      json.RawMessage `json:"issuerProfile"`
}

func (s *Server) decodeDelegation(w http.ResponseWriter, r *http.Request) (ci.DelegationInput, error) {
	var body ciDelegationIn
	if err := DecodeJSON(w, r, &body, s.bodyLimit()); err != nil {
		return ci.DelegationInput{}, err
	}
	return ci.DelegationInput{
		Delegate: body.Delegate, AllowedRepositoryIDs: body.AllowedRepositoryIDs, AllowedTenantIDs: body.AllowedTenantIDs,
		AllowedRepositories: body.AllowedRepositories, AllowedActions: body.AllowedActions, MaxTTLSeconds: body.MaxTTL,
		Description: body.Description,
	}, nil
}

// ciDelegationOut is a delegation as the API shows it (CiDelegation).
type ciDelegationOut struct {
	ID     string `json:"id"`
	Issuer string `json:"issuer"`
	Tier   string `json:"tier"`
	// Delegate is null once the user or group was deleted (the delegation stays).
	Delegate             *string         `json:"delegate"`
	AllowedRepositoryIDs []string        `json:"allowedRepositoryIds"`
	AllowedTenantIDs     []string        `json:"allowedTenantIds"`
	AllowedRepositories  []string        `json:"allowedRepositories"`
	AllowedActions       []claims.Action `json:"allowedActions"`
	MaxTTLSeconds        *int64          `json:"maxTtlSeconds"`
	Description          string          `json:"description"`
	MappingCount         int             `json:"mappingCount"`
	Version              int64           `json:"version"`
	CreatedBy            string          `json:"createdBy"`
	CreatedAt            time.Time       `json:"createdAt"`
	UpdatedAt            time.Time       `json:"updatedAt"`
	// IssuerProfile is what the delegate sees of the issuer (a project Owner's view, Q-CI-26): the delegate holds no ci:read, and
	// the screens build a delegated mapping's pin from the issuer's kind and role claims (R-UI-035).
	IssuerProfile gen.CiIssuerChoice `json:"issuerProfile"`
}

func delegationOut(d ci.Delegation, profile gen.CiIssuerChoice) ciDelegationOut {
	return ciDelegationOut{
		ID: d.ID, Issuer: d.Issuer, Tier: d.Tier(), Delegate: optString(d.Delegate), AllowedRepositoryIDs: orEmpty(d.AllowedRepositoryIDs),
		AllowedTenantIDs: orEmpty(d.AllowedTenantIDs), AllowedRepositories: orEmpty(d.AllowedRepositories), AllowedActions: d.AllowedActions,
		MaxTTLSeconds: d.MaxTTLSeconds, Description: d.Description, MappingCount: d.MappingCount, Version: d.Version,
		CreatedBy: d.CreatedBy, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt, IssuerProfile: profile,
	}
}

// issuerProfile reads the issuer of a delegation's answer and shows what its delegate sees of it.
func (s *Server) issuerProfile(r *http.Request, issuer string) (gen.CiIssuerChoice, error) {
	svc, err := s.ciIssuerService()
	if err != nil {
		return gen.CiIssuerChoice{}, err
	}
	is, err := svc.Get(r.Context(), issuer)
	if err != nil {
		return gen.CiIssuerChoice{}, err
	}
	return issuerChoiceOut(ci.ChoiceOf(is)), nil
}

// ListCiDelegations implements GET /api/v1/ci/issuers/{issuer}/delegations.
func (s *Server) ListCiDelegations(w http.ResponseWriter, r *http.Request, issuer string) {
	svc, err := s.ciDelegationService()
	var list []ci.Delegation
	if err == nil {
		list, err = svc.ListDelegations(r.Context(), issuer)
	}
	var profile gen.CiIssuerChoice
	if err == nil {
		profile, err = s.issuerProfile(r, issuer)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	items := make([]ciDelegationOut, 0, len(list))
	for _, d := range list {
		items = append(items, delegationOut(d, profile))
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"items": items})
}

// CreateCiDelegation implements POST /api/v1/ci/issuers/{issuer}/delegations.
func (s *Server) CreateCiDelegation(w http.ResponseWriter, r *http.Request, issuer string) {
	svc, err := s.ciDelegationService()
	var in ci.DelegationInput
	if err == nil {
		in, err = s.decodeDelegation(w, r)
	}
	var d ci.Delegation
	if err == nil {
		d, err = svc.CreateDelegation(r.Context(), caller(r), issuer, in)
	}
	var profile gen.CiIssuerChoice
	if err == nil {
		profile, err = s.issuerProfile(r, issuer)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	w.Header().Set("Location", location(r, "/api/v1/ci/issuers/"+issuer+"/delegations/"+d.ID))
	SetETag(w, d.Version, "")
	writeJSON(w, r, http.StatusCreated, delegationOut(d, profile))
}

// GetCiDelegation implements GET /api/v1/ci/issuers/{issuer}/delegations/{id}.
func (s *Server) GetCiDelegation(w http.ResponseWriter, r *http.Request, issuer, id string) {
	svc, err := s.ciDelegationService()
	var d ci.Delegation
	if err == nil {
		d, err = svc.GetDelegation(r.Context(), issuer, id)
	}
	var profile gen.CiIssuerChoice
	if err == nil {
		profile, err = s.issuerProfile(r, issuer)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	if NotModified(w, r, ETag(d.Version, "")) {
		return
	}
	SetETag(w, d.Version, "")
	writeJSON(w, r, http.StatusOK, delegationOut(d, profile))
}

// ReplaceCiDelegation implements PUT /api/v1/ci/issuers/{issuer}/delegations/{id}.
func (s *Server) ReplaceCiDelegation(w http.ResponseWriter, r *http.Request, issuer, id string, _ gen.ReplaceCiDelegationParams) {
	svc, err := s.ciDelegationService()
	var pre Precondition
	if err == nil {
		pre, err = ParseIfMatch(r)
	}
	if err == nil {
		err = pre.Require()
	}
	var in ci.DelegationInput
	if err == nil {
		in, err = s.decodeDelegation(w, r)
	}
	var d ci.Delegation
	if err == nil {
		d, err = svc.ReplaceDelegation(r.Context(), caller(r), issuer, id, expectedRevision(pre), in)
	}
	var profile gen.CiIssuerChoice
	if err == nil {
		profile, err = s.issuerProfile(r, issuer)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	SetETag(w, d.Version, "")
	writeJSON(w, r, http.StatusOK, delegationOut(d, profile))
}

// DeleteCiDelegation implements DELETE /api/v1/ci/issuers/{issuer}/delegations/{id}.
func (s *Server) DeleteCiDelegation(w http.ResponseWriter, r *http.Request, issuer, id string, _ gen.DeleteCiDelegationParams) {
	svc, err := s.ciDelegationService()
	var pre Precondition
	if err == nil {
		pre, err = ParseIfMatch(r)
	}
	if err == nil {
		err = svc.DeleteDelegation(r.Context(), caller(r), issuer, id, expectedRevision(pre))
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
