package v1

import (
	"net/http"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/ci"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
)

// The provisioning choices (ci-federation.md R-CI-040): the pipelines an administrator chooses to provision the installation.
// ci:read for the reads; the writes declare roles:write, which only the role admin holds and the bundle of a provisioning token
// leaves out, and the handler asks for ci:write besides, with recent authentication. No write declares x-quader-ci, so a CI
// token's write answers 403 ci_token_restricted whatever its rights (authorization.md Q-AUTHZ-446). The body of the PUT is a
// mapping (decodeMapping) with `provisioning`, which the service keeps in the mapping's options (Q-CI-127).

func provisioningHref(r *http.Request, issuer, name string) string {
	return location(r, "/api/v1/ci/issuers/"+issuer+"/provisioning/"+name)
}

// ListCiProvisioning implements GET /api/v1/ci/provisioning.
func (s *Server) ListCiProvisioning(w http.ResponseWriter, r *http.Request) {
	svc, err := s.ciMappingService()
	var list []ci.ProvisioningChoice
	if err == nil {
		list, err = svc.ListProvisioning(r.Context())
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	items := make([]ciProvisioningOut, 0, len(list))
	for _, c := range list {
		items = append(items, ciProvisioningOut{ciMappingOut: mappingOut(c.Mapping, nil, false), LastExchangeAt: c.LastExchange})
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"items": items})
}

// GetCiProvisioning implements GET /api/v1/ci/issuers/{issuer}/provisioning/{name}.
func (s *Server) GetCiProvisioning(w http.ResponseWriter, r *http.Request, issuer, name string) {
	svc, err := s.ciMappingService()
	var m ci.Mapping
	if err == nil {
		m, err = svc.GetProvisioning(r.Context(), issuer, name)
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

// PutCiProvisioning implements PUT /api/v1/ci/issuers/{issuer}/provisioning/{name}.
func (s *Server) PutCiProvisioning(w http.ResponseWriter, r *http.Request, issuer, name string, _ gen.PutCiProvisioningParams) {
	svc, err := s.ciMappingService()
	if err == nil {
		err = refuseExternalIssuer(r.Context())
	}
	var pre Precondition
	if err == nil {
		pre, err = ParseIfMatch(r)
	}
	var in ci.MappingInput
	if err == nil {
		in, err = s.decodeMapping(w, r)
	}
	if err == nil {
		err = s.requireCIWrite(r)
	}
	if err == nil {
		err = s.refuseInlinePaths(r.Context(), caller(r), in, "")
	}
	var res ci.MappingResult
	var created bool
	if err == nil {
		res, created, err = svc.PutProvisioning(r.Context(), caller(r), issuer, name, pre.Present, expectedRevision(pre), in)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
		w.Header().Set("Location", provisioningHref(r, issuer, name))
	}
	SetETag(w, res.Mapping.Version, "")
	writeJSON(w, r, status, s.savedMappingOut(r.Context(), caller(r), res))
}

// DeleteCiProvisioning implements DELETE /api/v1/ci/issuers/{issuer}/provisioning/{name}.
func (s *Server) DeleteCiProvisioning(w http.ResponseWriter, r *http.Request, issuer, name string, _ gen.DeleteCiProvisioningParams) {
	svc, err := s.ciMappingService()
	if err == nil {
		err = s.requireCIWrite(r)
	}
	var pre Precondition
	if err == nil {
		pre, err = ParseIfMatch(r)
	}
	if err == nil {
		err = svc.DeleteProvisioning(r.Context(), caller(r), issuer, name, expectedRevision(pre))
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// requireCIWrite is the second permission of a provisioning choice's write (R-CI-040): ci:write besides the declared
// roles:write.
func (s *Server) requireCIWrite(r *http.Request) error {
	if s.o.Access == nil {
		return errs.E(errs.Forbidden, errs.CodeForbidden, "The permission ci:write is required.")
	}
	return s.o.Access.Require(r.Context(), string(authz.CIWrite))
}

// provisioningOf is what the provisioning contributions of a CI token administer, as its bundle froze them, and whether it
// has one; false unless the token's scope holds admin (R-CI-040, Q-CI-121). Whether a contribution still counts is the
// decision's (the bundle's capabilities), not this.
func provisioningOf(p httpcaller.Principal) (claims.Provisioning, bool) {
	if p.Kind != httpcaller.KindCI || p.CI == nil || p.Credential.Scope == nil || !p.Credential.Scope.Admin {
		return claims.Provisioning{}, false
	}
	return p.CI.Provisioned()
}

// provisioningUnbound reports the operations a choice narrowed to projects is admitted on although their path names no
// project: the version and a job's state, which name no configuration, and the create of a project, whose key the handler
// checks against the choice (provisioningCovers).
func provisioningUnbound(operationID string) bool {
	switch operationID {
	case "getVersion", "getJob", "createProject":
		return true
	}
	return false
}

// provisioningAdmits is the gate of a provisioning token on an operation that declares x-quader-ci: provisioning
// (authorization.md Q-AUTHZ-445): a choice of every project passes; a choice narrowed to projects passes on an operation
// whose path names one of its projects and on provisioningUnbound, and answers 403 ci_token_restricted elsewhere.
func provisioningAdmits(r *http.Request, op Operation, prov claims.Provisioning) error {
	if prov.All {
		return nil
	}
	if project := r.PathValue("projectKey"); project != "" {
		if prov.Covers(project) {
			return nil
		}
		return provisioningOutside(prov, project)
	}
	if provisioningUnbound(op.ID) {
		return nil
	}
	return errs.E(errs.Forbidden, errs.CodeCITokenRestricted,
		"The provisioning choice administers the projects "+strings.Join(prov.Projects, ", ")+" only; this operation names no project.")
}

// provisioningCovers is the handler's check of a project a request names outside its path (the key of a new project, the
// target of a move): a provisioning token whose choice does not cover it answers 403 ci_token_restricted. Every other caller
// passes.
func provisioningCovers(r *http.Request, project string) error {
	prov, ok := provisioningOf(httpcaller.PrincipalFrom(r.Context()))
	if !ok || prov.Covers(project) {
		return nil
	}
	return provisioningOutside(prov, project)
}

func provisioningOutside(prov claims.Provisioning, project string) error {
	return errs.E(errs.Forbidden, errs.CodeCITokenRestricted,
		"The provisioning choice administers the projects "+strings.Join(prov.Projects, ", ")+" only, not "+project+".")
}

// ciProvisioningOut is a provisioning choice in the list: the mapping and its newest exchange, null for none.
type ciProvisioningOut struct {
	ciMappingOut
	LastExchangeAt *time.Time `json:"lastExchangeAt"`
}
