package v1

import (
	"net/http"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/quota"
)

// The capacity guard's settings (storage.md R-STOR-029, api/openapi.yaml getStorageSettings): settings:read and settings:write, decided
// by the shared step. The levels are the quota service's; the capacity is the answering replica's configuration.

// storageCapacityRep is the member capacity as the API answers it, capacityBytes null while no connection states one.
type storageCapacityRep struct {
	WarnPercent   int    `json:"warnPercent"`
	LimitPercent  int    `json:"limitPercent"`
	Declared      levels `json:"declared"`
	CapacityBytes *int64 `json:"capacityBytes"`
	UsedBytes     int64  `json:"usedBytes"`
	State         string `json:"state"`
}

type levels struct {
	WarnPercent  bool `json:"warnPercent"`
	LimitPercent bool `json:"limitPercent"`
}

type storageSettingsRep struct {
	Capacity storageCapacityRep `json:"capacity"`
}

func storageSettingsOf(c quota.Capacity) storageSettingsRep {
	out := storageCapacityRep{
		WarnPercent: c.WarnPercent, LimitPercent: c.LimitPercent, Declared: levels{WarnPercent: c.WarnDeclared, LimitPercent: c.LimitDeclared},
		UsedBytes: c.Used, State: c.State(),
	}
	if c.Bytes > 0 {
		b := c.Bytes
		out.CapacityBytes = &b
	}
	return storageSettingsRep{Capacity: out}
}

// storageSettingsRequest is the body of PUT /api/v1/settings/storage: pointers, so that a level left out is told from a zero; the
// read-only members are taken and ignored.
type storageSettingsRequest struct {
	Capacity *struct {
		WarnPercent   *int    `json:"warnPercent"`
		LimitPercent  *int    `json:"limitPercent"`
		Declared      *levels `json:"declared"`
		CapacityBytes *int64  `json:"capacityBytes"`
		UsedBytes     *int64  `json:"usedBytes"`
		State         *string `json:"state"`
	} `json:"capacity"`
}

// GetStorageSettings implements GET /api/v1/settings/storage; settings:read was decided by the shared step.
func (s *Server) GetStorageSettings(w http.ResponseWriter, r *http.Request) {
	svc, err := s.quotaService()
	var c quota.Capacity
	if err == nil {
		c, err = svc.Capacity(r.Context())
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.getStorageSettings"))
		return
	}
	writeJSON(w, r, http.StatusOK, storageSettingsOf(c))
}

// PutStorageSettings implements PUT /api/v1/settings/storage; settings:write was decided by the shared step.
func (s *Server) PutStorageSettings(w http.ResponseWriter, r *http.Request) {
	svc, err := s.quotaService()
	var in storageSettingsRequest
	if err == nil {
		err = DecodeJSON(w, r, &in, s.bodyLimit())
	}
	if err == nil && in.Capacity == nil {
		err = errs.E(errs.Invalid, errs.CodeValidation, "The request is invalid.", errs.WithFields(errs.FieldError{
			Pointer: "/capacity", Code: "required", Detail: "capacity is required.",
		}))
	}
	var c quota.Capacity
	if err == nil {
		p := httpcaller.PrincipalFrom(r.Context())
		_, err = svc.SetLevels(r.Context(), edge.ActorFrom(p), auditSource(r), in.Capacity.WarnPercent, in.Capacity.LimitPercent)
	}
	if err == nil {
		c, err = svc.Capacity(r.Context())
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, storageSettingsOf(c))
}
