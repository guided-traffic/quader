package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
)

// The SCIM routes (R-AUTH-039) are a protocol of their own below /api/v1/scim/v2/: the document lists them so that the route table
// and the authorization step know them. In this build they are declared and answer 503 in SCIM's error shape; the SCIM service
// follows. The settings status carries the configuration's part.

// scimPathPrefix is where the SCIM routes live; the chain's refusals below it are answered by writeSCIMError.
const scimPathPrefix = "/api/v1/scim/v2/"

// writeSCIMError answers an error below scimPathPrefix in SCIM's error shape (RFC 7644 section 3.12).
func writeSCIMError(w http.ResponseWriter, r *http.Request, err error) {
	status, detail := http.StatusInternalServerError, "The request could not be completed."
	if e, ok := errs.As(err); ok {
		status, detail = e.Status(), e.Detail
		if e.Challenge != "" {
			w.Header().Set("WWW-Authenticate", e.Challenge)
		}
	}
	if status == http.StatusUnauthorized && w.Header().Get("WWW-Authenticate") == "" {
		w.Header().Set("WWW-Authenticate", "Bearer")
	}
	b, _ := json.Marshal(map[string]any{
		"schemas": []string{"urn:ietf:params:scim:api:messages:2.0:Error"}, "status": strconv.Itoa(status), "detail": detail,
	})
	w.Header().Set("Content-Type", "application/scim+json")
	w.WriteHeader(status)
	_, _ = w.Write(b)
}

func scimNotYet(w http.ResponseWriter, r *http.Request) {
	httpserver.Problem(w, r, unavailable("SCIM provisioning"))
}

// GetScimServiceProviderConfig implements GET /api/v1/scim/v2/ServiceProviderConfig.
func (s *Server) GetScimServiceProviderConfig(w http.ResponseWriter, r *http.Request) {
	scimNotYet(w, r)
}

// ListScimResourceTypes implements GET /api/v1/scim/v2/ResourceTypes.
func (s *Server) ListScimResourceTypes(w http.ResponseWriter, r *http.Request) { scimNotYet(w, r) }

// ListScimSchemas implements GET /api/v1/scim/v2/Schemas.
func (s *Server) ListScimSchemas(w http.ResponseWriter, r *http.Request) { scimNotYet(w, r) }

// ListScimUsers implements GET /api/v1/scim/v2/Users.
func (s *Server) ListScimUsers(w http.ResponseWriter, r *http.Request, _ gen.ListScimUsersParams) {
	scimNotYet(w, r)
}

// CreateScimUser implements POST /api/v1/scim/v2/Users.
func (s *Server) CreateScimUser(w http.ResponseWriter, r *http.Request) { scimNotYet(w, r) }

// GetScimUser implements GET /api/v1/scim/v2/Users/{id}.
func (s *Server) GetScimUser(w http.ResponseWriter, r *http.Request, _ string) { scimNotYet(w, r) }

// ReplaceScimUser implements PUT /api/v1/scim/v2/Users/{id}.
func (s *Server) ReplaceScimUser(w http.ResponseWriter, r *http.Request, _ string) { scimNotYet(w, r) }

// PatchScimUser implements PATCH /api/v1/scim/v2/Users/{id}.
func (s *Server) PatchScimUser(w http.ResponseWriter, r *http.Request, _ string) { scimNotYet(w, r) }

// DeleteScimUser implements DELETE /api/v1/scim/v2/Users/{id}.
func (s *Server) DeleteScimUser(w http.ResponseWriter, r *http.Request, _ string) { scimNotYet(w, r) }

// ListScimGroups implements GET /api/v1/scim/v2/Groups.
func (s *Server) ListScimGroups(w http.ResponseWriter, r *http.Request, _ gen.ListScimGroupsParams) {
	scimNotYet(w, r)
}

// CreateScimGroup implements POST /api/v1/scim/v2/Groups.
func (s *Server) CreateScimGroup(w http.ResponseWriter, r *http.Request) { scimNotYet(w, r) }

// GetScimGroup implements GET /api/v1/scim/v2/Groups/{id}.
func (s *Server) GetScimGroup(w http.ResponseWriter, r *http.Request, _ string, _ gen.GetScimGroupParams) {
	scimNotYet(w, r)
}

// ReplaceScimGroup implements PUT /api/v1/scim/v2/Groups/{id}.
func (s *Server) ReplaceScimGroup(w http.ResponseWriter, r *http.Request, _ string) { scimNotYet(w, r) }

// PatchScimGroup implements PATCH /api/v1/scim/v2/Groups/{id}.
func (s *Server) PatchScimGroup(w http.ResponseWriter, r *http.Request, _ string, _ gen.PatchScimGroupParams) {
	scimNotYet(w, r)
}

// DeleteScimGroup implements DELETE /api/v1/scim/v2/Groups/{id}.
func (s *Server) DeleteScimGroup(w http.ResponseWriter, r *http.Request, _ string) { scimNotYet(w, r) }

// IssueScimToken implements POST /api/v1/settings/auth/scim/token (Q-AUTH-661).
func (s *Server) IssueScimToken(w http.ResponseWriter, r *http.Request) {
	httpserver.Problem(w, r, unavailable("The SCIM connector's token"))
}

// scimStatus is the SCIM part of the settings status (R-AUTH-040, R-AUTH-039): the configuration and the endpoint.
func (s *Server) scimStatus(ctx context.Context) (gen.AuthSettingsScim, error) {
	cfg := s.o.Auth.Config.SCIM
	linkBy := cfg.LinkBy
	if linkBy == "" {
		linkBy = "username"
	}
	return gen.AuthSettingsScim{
		Enabled: cfg.Enabled, LoginProvider: cfg.LoginProvider, LinkBy: gen.AuthSettingsScimLinkBy(linkBy),
		Endpoint: strings.TrimSuffix(httpserver.InfoFrom(ctx).BaseURL, "/") + strings.TrimSuffix(scimPathPrefix, "/"),
	}, nil
}
