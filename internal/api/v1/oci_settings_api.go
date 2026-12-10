package v1

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	ocidata "github.com/guided-traffic/quader/internal/formatdata/oci"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
)

// OCISettingsStore is the installation's retention of untagged manifests (formats/oci.md R-OCI-018); *ocidata.Store implements it.
type OCISettingsStore interface {
	UntaggedRetention(ctx context.Context) (ocidata.UntaggedRetention, error)
	SetUntaggedRetention(ctx context.Context, actor audit.Actor, source audit.Source, days int) (ocidata.UntaggedRetention, error)
}

// ociSettingsRequest is the body of PUT /api/v1/settings/oci; a pointer, so that a body without the member is told from a zero.
type ociSettingsRequest struct {
	UntaggedManifestRetentionDays *int  `json:"untaggedManifestRetentionDays"`
	Declared                      *bool `json:"declared"` // read-only, ignored
}

func (s *Server) ociSettings() (OCISettingsStore, error) {
	if s.o.OCISettings == nil {
		return nil, unavailable("The OCI settings")
	}
	return s.o.OCISettings, nil
}

func ociSettingsRep(u ocidata.UntaggedRetention) gen.OciInstanceSettings {
	declared := u.Declared
	return gen.OciInstanceSettings{UntaggedManifestRetentionDays: u.Days, Declared: &declared}
}

// GetOciSettings implements GET /api/v1/settings/oci; settings:read was decided by the shared step.
func (s *Server) GetOciSettings(w http.ResponseWriter, r *http.Request) {
	st, err := s.ociSettings()
	var u ocidata.UntaggedRetention
	if err == nil {
		u, err = st.UntaggedRetention(r.Context())
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.getOciSettings"))
		return
	}
	writeJSON(w, r, http.StatusOK, ociSettingsRep(u))
}

// PutOciSettings implements PUT /api/v1/settings/oci; settings:write was decided by the shared step.
func (s *Server) PutOciSettings(w http.ResponseWriter, r *http.Request) {
	st, err := s.ociSettings()
	var in ociSettingsRequest
	if err == nil {
		err = DecodeJSON(w, r, &in, s.bodyLimit())
	}
	if err == nil && in.UntaggedManifestRetentionDays == nil {
		err = errs.E(errs.Invalid, errs.CodeValidation, "The request is invalid.", errs.WithFields(errs.FieldError{
			Pointer: "/untaggedManifestRetentionDays", Code: "required", Detail: "untaggedManifestRetentionDays is required.",
		}))
	}
	var u ocidata.UntaggedRetention
	if err == nil {
		p := httpcaller.PrincipalFrom(r.Context())
		u, err = st.SetUntaggedRetention(r.Context(), edge.ActorFrom(p), auditSource(r), *in.UntaggedManifestRetentionDays)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, ociSettingsRep(u))
}
