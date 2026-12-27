package v1

import (
	"context"
	"net/http"
	"strings"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/scim"
)

// The SCIM routes (R-AUTH-039) are a protocol of their own below /api/v1/scim/v2/: the document lists them so that the route table
// and the authorization step know them, and each handler hands the request to the SCIM service, which admits the connector's token
// alone and answers in application/scim+json. The settings page's part is in the settings status and the issue of the token.

// scimPathPrefix is where the SCIM routes live; the chain's refusals below it are answered by writeSCIMError.
const scimPathPrefix = scim.PathPrefix

// writeSCIMError answers an error of the chain below scimPathPrefix in SCIM's error shape (RFC 7644 section 3.12).
func writeSCIMError(w http.ResponseWriter, r *http.Request, err error) { scim.WriteError(w, r, err) }

// GetScimServiceProviderConfig implements GET /api/v1/scim/v2/ServiceProviderConfig.
func (s *Server) GetScimServiceProviderConfig(w http.ResponseWriter, r *http.Request) {
	s.o.Auth.SCIM.Serve(w, r, scim.OpServiceProviderConfig, "")
}

// ListScimResourceTypes implements GET /api/v1/scim/v2/ResourceTypes.
func (s *Server) ListScimResourceTypes(w http.ResponseWriter, r *http.Request) {
	s.o.Auth.SCIM.Serve(w, r, scim.OpResourceTypes, "")
}

// ListScimSchemas implements GET /api/v1/scim/v2/Schemas.
func (s *Server) ListScimSchemas(w http.ResponseWriter, r *http.Request) {
	s.o.Auth.SCIM.Serve(w, r, scim.OpSchemas, "")
}

// ListScimUsers implements GET /api/v1/scim/v2/Users.
func (s *Server) ListScimUsers(w http.ResponseWriter, r *http.Request, _ gen.ListScimUsersParams) {
	s.o.Auth.SCIM.Serve(w, r, scim.OpListUsers, "")
}

// CreateScimUser implements POST /api/v1/scim/v2/Users.
func (s *Server) CreateScimUser(w http.ResponseWriter, r *http.Request) {
	s.o.Auth.SCIM.Serve(w, r, scim.OpCreateUser, "")
}

// GetScimUser implements GET /api/v1/scim/v2/Users/{id}.
func (s *Server) GetScimUser(w http.ResponseWriter, r *http.Request, id string) {
	s.o.Auth.SCIM.Serve(w, r, scim.OpGetUser, id)
}

// ReplaceScimUser implements PUT /api/v1/scim/v2/Users/{id}.
func (s *Server) ReplaceScimUser(w http.ResponseWriter, r *http.Request, id string) {
	s.o.Auth.SCIM.Serve(w, r, scim.OpReplaceUser, id)
}

// PatchScimUser implements PATCH /api/v1/scim/v2/Users/{id}.
func (s *Server) PatchScimUser(w http.ResponseWriter, r *http.Request, id string) {
	s.o.Auth.SCIM.Serve(w, r, scim.OpPatchUser, id)
}

// DeleteScimUser implements DELETE /api/v1/scim/v2/Users/{id}.
func (s *Server) DeleteScimUser(w http.ResponseWriter, r *http.Request, id string) {
	s.o.Auth.SCIM.Serve(w, r, scim.OpDeleteUser, id)
}

// ListScimGroups implements GET /api/v1/scim/v2/Groups.
func (s *Server) ListScimGroups(w http.ResponseWriter, r *http.Request, _ gen.ListScimGroupsParams) {
	s.o.Auth.SCIM.Serve(w, r, scim.OpListGroups, "")
}

// CreateScimGroup implements POST /api/v1/scim/v2/Groups.
func (s *Server) CreateScimGroup(w http.ResponseWriter, r *http.Request) {
	s.o.Auth.SCIM.Serve(w, r, scim.OpCreateGroup, "")
}

// GetScimGroup implements GET /api/v1/scim/v2/Groups/{id}.
func (s *Server) GetScimGroup(w http.ResponseWriter, r *http.Request, id string, _ gen.GetScimGroupParams) {
	s.o.Auth.SCIM.Serve(w, r, scim.OpGetGroup, id)
}

// ReplaceScimGroup implements PUT /api/v1/scim/v2/Groups/{id}.
func (s *Server) ReplaceScimGroup(w http.ResponseWriter, r *http.Request, id string) {
	s.o.Auth.SCIM.Serve(w, r, scim.OpReplaceGroup, id)
}

// PatchScimGroup implements PATCH /api/v1/scim/v2/Groups/{id}.
func (s *Server) PatchScimGroup(w http.ResponseWriter, r *http.Request, id string, _ gen.PatchScimGroupParams) {
	s.o.Auth.SCIM.Serve(w, r, scim.OpPatchGroup, id)
}

// DeleteScimGroup implements DELETE /api/v1/scim/v2/Groups/{id}.
func (s *Server) DeleteScimGroup(w http.ResponseWriter, r *http.Request, id string) {
	s.o.Auth.SCIM.Serve(w, r, scim.OpDeleteGroup, id)
}

// IssueScimToken implements POST /api/v1/settings/auth/scim/token (Q-AUTH-661): the connector's token from the settings page, its
// value in this answer only.
func (s *Server) IssueScimToken(w http.ResponseWriter, r *http.Request) {
	if !s.identityReady(w, r) {
		return
	}
	if !s.o.Auth.Config.SCIM.Enabled {
		failIdentity(w, r, errs.E(errs.Conflict, errs.CodeConflict, "SCIM provisioning is switched off (auth.scim.enabled of the Helm configuration)."))
		return
	}
	acct, ok, err := s.o.Auth.Manager.SCIMConnector(r.Context())
	if err == nil && !ok {
		err = errs.E(errs.Conflict, errs.CodeConflict, "The SCIM connector does not exist yet: quader migrate creates it at the next rollout with auth.scim.enabled.")
	}
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	created, err := s.o.Auth.Tokens.IssueSCIM(r.Context(), s.caller(r), acct, via(httpcaller.PrincipalFrom(r.Context())))
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	out := gen.ScimTokenIssued{Id: uuidOf(created.Record.ID), Value: created.Secret, Hint: created.Record.Hint}
	if created.Record.ExpiresAt != nil {
		out.ExpiresAt = optTime(*created.Record.ExpiresAt)
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, r, http.StatusCreated, out)
}

// scimStatus is the SCIM part of the settings status (R-AUTH-040, R-AUTH-039): the configuration, the endpoint, the connector's
// live token as a hint, the identity provider's last request and the counts.
func (s *Server) scimStatus(ctx context.Context) (gen.AuthSettingsScim, error) {
	cfg := s.o.Auth.Config.SCIM
	out := gen.AuthSettingsScim{
		Enabled: cfg.Enabled, LoginProvider: cfg.LoginProvider, LinkBy: gen.AuthSettingsScimLinkBy(scimLinkBy(cfg)),
		Endpoint: strings.TrimSuffix(s.scimOrigin(ctx), "/") + strings.TrimSuffix(scim.PathPrefix, "/"),
	}
	if s.o.Auth.Manager == nil || s.o.Auth.Tokens == nil {
		return out, nil
	}
	st, err := s.o.Auth.Manager.SCIMStatus(ctx)
	if err != nil {
		return gen.AuthSettingsScim{}, err
	}
	out.Users, out.Groups, out.LastRequestAt = int(st.Users), int(st.Groups), optTime(st.LastRequestAt)
	secrets, err := s.o.Auth.Tokens.SCIMSecrets(ctx)
	if err != nil || len(secrets) == 0 {
		return out, err
	}
	sec := secrets[0]
	tok := &gen.AuthSettingsScimToken{Declared: sec.CreatedVia == token.ViaConfiguration, Hint: sec.Hint, CreatedAt: sec.CreatedAt.Time.UTC()}
	if sec.ExpiresAt.Valid {
		tok.ExpiresAt = optTime(sec.ExpiresAt.Time.UTC())
	}
	if tok.Declared {
		tok.SecretName = optString(cfg.SecretName)
	}
	out.Token = tok
	return out, nil
}

// scimOrigin is the base URL the identity provider is given: of the first further endpoint whose surface holds scim, since an operator
// who lists the family there made that endpoint for it, else of the request (Q-EP-18010).
func (s *Server) scimOrigin(ctx context.Context) string {
	for _, e := range s.o.Endpoints.Endpoints {
		if !e.Default && e.Serves(config.SurfaceSCIM) {
			return e.BaseURL
		}
	}
	return httpserver.InfoFrom(ctx).BaseURL
}

func scimLinkBy(cfg config.AuthSCIM) string {
	if cfg.LinkBy == "" {
		return config.SCIMLinkByUsername
	}
	return cfg.LinkBy
}
