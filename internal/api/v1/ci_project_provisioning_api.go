package v1

import (
	"net/http"
	"time"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/ci"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
)

// A project's provisioning choices (ci-federation.md R-CI-041): the pipelines an Owner of a project chooses to administer it. The
// reads declare {permission: ci:read, project: path.projectKey, projectRole: maintainer} and x-quader-ci: provisioning, as the
// project's mappings do; the writes {permission: ci:write, project: path.projectKey, projectRole: owner} with recent authentication
// and no x-quader-ci, so a CI token's write answers 403 ci_token_restricted whatever its rights (authorization.md Q-AUTHZ-446). The
// PUT asks besides that its caller is an Owner of the project: a choice gives its jobs its writer's Owner role, and a writer who is
// none would choose a pipeline that administers nothing (Q-CI-141).

func projectProvisioningHref(r *http.Request, project, issuer, name string) string {
	return location(r, "/api/v1/projects/"+project+"/ci/provisioning/"+issuer+"/"+name)
}

// ciChoiceWriterOut is the user a project's choice acts for (CiChoiceWriter).
type ciChoiceWriterOut struct {
	Name  string `json:"name"`
	Owner bool   `json:"owner"`
}

// ciProjectChoiceOut is a project's choice in its list: the mapping, its newest exchange and its writer.
type ciProjectChoiceOut struct {
	ciMappingOut
	LastExchangeAt *time.Time        `json:"lastExchangeAt"`
	ChosenBy       ciChoiceWriterOut `json:"chosenBy"`
}

// ListProjectCiProvisioning implements GET /api/v1/projects/{projectKey}/ci/provisioning.
func (s *Server) ListProjectCiProvisioning(w http.ResponseWriter, r *http.Request, projectKey string) {
	svc, err := s.ciMappingService()
	var list []ci.ProjectChoice
	if err == nil {
		list, err = svc.ListProvisioningIn(r.Context(), projectKey)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	items := make([]ciProjectChoiceOut, 0, len(list))
	for _, c := range list {
		items = append(items, ciProjectChoiceOut{
			ciMappingOut: mappingOut(c.Mapping, nil, false), LastExchangeAt: c.LastExchange,
			ChosenBy: ciChoiceWriterOut{Name: c.Writer, Owner: c.WriterOwns},
		})
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"items": items})
}

// GetProjectCiProvisioning implements GET /api/v1/projects/{projectKey}/ci/provisioning/{issuer}/{name}.
func (s *Server) GetProjectCiProvisioning(w http.ResponseWriter, r *http.Request, projectKey, issuer, name string) {
	svc, err := s.ciMappingService()
	var m ci.Mapping
	if err == nil {
		m, err = svc.GetProvisioningIn(r.Context(), projectKey, issuer, name)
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

// PutProjectCiProvisioning implements PUT /api/v1/projects/{projectKey}/ci/provisioning/{issuer}/{name}.
func (s *Server) PutProjectCiProvisioning(w http.ResponseWriter, r *http.Request, projectKey, issuer, name string, _ gen.PutProjectCiProvisioningParams) {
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
		err = lacks(s.requireOwner(r, projectKey), missingOwner, audit.OfProject(projectKey))
	}
	if err == nil {
		err = s.refuseInlinePaths(r.Context(), caller(r), in, projectKey)
	}
	var res ci.MappingResult
	var created bool
	if err == nil {
		res, created, err = svc.PutProvisioningIn(r.Context(), caller(r), projectKey, issuer, name, pre.Present, expectedRevision(pre), in)
	}
	if err != nil {
		s.recordRefused(r.Context(), err)
		httpserver.Problem(w, r, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
		w.Header().Set("Location", projectProvisioningHref(r, projectKey, issuer, name))
	}
	SetETag(w, res.Mapping.Version, "")
	writeJSON(w, r, status, s.savedMappingOut(r.Context(), caller(r), res))
}

// DeleteProjectCiProvisioning implements DELETE /api/v1/projects/{projectKey}/ci/provisioning/{issuer}/{name}.
func (s *Server) DeleteProjectCiProvisioning(w http.ResponseWriter, r *http.Request, projectKey, issuer, name string, _ gen.DeleteProjectCiProvisioningParams) {
	svc, err := s.ciMappingService()
	var pre Precondition
	if err == nil {
		pre, err = ParseIfMatch(r)
	}
	if err == nil {
		err = svc.DeleteProvisioningIn(r.Context(), caller(r), projectKey, issuer, name, expectedRevision(pre))
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// missingOwner is what a caller who is no Owner lacks, as the audit names a role.
var missingOwner = authz.RolePermission("owner")

// requireOwner is the PUT's second condition (Q-CI-141): the caller is an Owner of the project through a session or a token with
// admin: true. The declaration also admits a holder of ci:write, who chooses no pipeline for a project it does not own.
func (s *Server) requireOwner(r *http.Request, project string) error {
	if pa, ok := s.o.Access.(ProjectAccess); ok {
		owns, err := pa.Owns(r.Context(), project)
		if err != nil || owns {
			return err
		}
	}
	return errs.E(errs.Forbidden, errs.CodeForbidden,
		"Only an Owner of the project chooses a pipeline that administers it: the pipeline acts with the Owner role of the user who chose it.")
}
