package v1

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/quota"
)

// The storage settings (api/openapi.yaml getStorageSettings): the capacity guard (storage.md R-STOR-029) and the trash can (R-STOR-022,
// Q-STOR-749), one document with one revision (R-API-012); settings:read and settings:write, decided by the shared step. The levels are
// the quota service's, the trash member and the revision the item store's; the capacity is the answering replica's configuration. A GET
// answers the ETag but never 304: the stored bytes and the state move without a revision.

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

type storageTrashRep struct {
	Enabled       bool `json:"enabled"`
	RetentionDays int  `json:"retentionDays"`
}

type storageSettingsRep struct {
	Capacity storageCapacityRep `json:"capacity"`
	Trash    storageTrashRep    `json:"trash"`
}

func storageSettingsOf(c quota.Capacity, st items.StorageSettings) storageSettingsRep {
	out := storageCapacityRep{
		WarnPercent: c.WarnPercent, LimitPercent: c.LimitPercent, Declared: levels{WarnPercent: c.WarnDeclared, LimitPercent: c.LimitDeclared},
		UsedBytes: c.Used, State: c.State(),
	}
	if c.Bytes > 0 {
		b := c.Bytes
		out.CapacityBytes = &b
	}
	return storageSettingsRep{Capacity: out, Trash: storageTrashRep{Enabled: st.Trash.Enabled, RetentionDays: st.Trash.RetentionDays}}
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
	Trash *struct {
		Enabled       *bool `json:"enabled"`
		RetentionDays *int  `json:"retentionDays"`
	} `json:"trash"`
}

// trash is the request's trash member, both fields required (a PUT replaces the document, R-API-012) and the retention validated.
func (in storageSettingsRequest) trash() (items.TrashSettings, error) {
	var fields []errs.FieldError
	if in.Trash == nil {
		fields = append(fields, errs.FieldError{Pointer: "/trash", Code: "required", Detail: "trash is required."})
	} else {
		if in.Trash.Enabled == nil {
			fields = append(fields, errs.FieldError{Pointer: "/trash/enabled", Code: "required", Detail: "enabled is required."})
		}
		if in.Trash.RetentionDays == nil {
			fields = append(fields, errs.FieldError{Pointer: "/trash/retentionDays", Code: "required", Detail: "retentionDays is required."})
		}
	}
	if in.Capacity == nil {
		fields = append(fields, errs.FieldError{Pointer: "/capacity", Code: "required", Detail: "capacity is required."})
	}
	if len(fields) > 0 {
		return items.TrashSettings{}, errs.E(errs.Invalid, errs.CodeValidation, "The request is invalid.", errs.WithFields(fields...))
	}
	t := items.TrashSettings{Enabled: *in.Trash.Enabled, RetentionDays: *in.Trash.RetentionDays}
	return t, items.ValidateTrash(t)
}

// storageSettingsStore returns the item store that keeps the document's revision and trash member, or the 503 of a replica without it.
func (s *Server) storageSettingsStore() (*items.Store, error) {
	if s.o.StorageSettings == nil {
		return nil, unavailable("The storage settings")
	}
	return s.o.StorageSettings, nil
}

// storageSettingsNow reads the document after a write or for a GET.
func (s *Server) storageSettingsNow(r *http.Request, svc *quota.Service, store *items.Store) (storageSettingsRep, int64, error) {
	c, err := svc.Capacity(r.Context())
	if err != nil {
		return storageSettingsRep{}, 0, err
	}
	st, err := store.StorageSettings(r.Context())
	if err != nil {
		return storageSettingsRep{}, 0, err
	}
	return storageSettingsOf(c, st), st.Revision, nil
}

// GetStorageSettings implements GET /api/v1/settings/storage; settings:read was decided by the shared step.
func (s *Server) GetStorageSettings(w http.ResponseWriter, r *http.Request) {
	svc, err := s.quotaService()
	var store *items.Store
	if err == nil {
		store, err = s.storageSettingsStore()
	}
	var rep storageSettingsRep
	var rev int64
	if err == nil {
		rep, rev, err = s.storageSettingsNow(r, svc, store)
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.getStorageSettings"))
		return
	}
	SetETag(w, rev, "")
	writeJSON(w, r, http.StatusOK, rep)
}

// PutStorageSettings implements PUT /api/v1/settings/storage; settings:write was decided by the shared step. If-Match is required
// (428 without it, 412 with currentEtag when stale, * overwrites); the levels and the trash member are written in one transaction
// under the document's revision.
func (s *Server) PutStorageSettings(w http.ResponseWriter, r *http.Request, _ gen.PutStorageSettingsParams) {
	err := s.putStorageSettings(w, r)
	if err != nil {
		httpserver.Problem(w, r, err)
	}
}

func (s *Server) putStorageSettings(w http.ResponseWriter, r *http.Request) error {
	pre, err := ParseIfMatch(r)
	if err != nil {
		return err
	}
	if err := pre.Require(); err != nil {
		return err
	}
	svc, err := s.quotaService()
	if err != nil {
		return err
	}
	store, err := s.storageSettingsStore()
	if err != nil {
		return err
	}
	var in storageSettingsRequest
	if err := DecodeJSON(w, r, &in, s.bodyLimit()); err != nil {
		return err
	}
	trash, err := in.trash()
	if err != nil {
		return err
	}
	actor, source := edge.ActorFrom(httpcaller.PrincipalFrom(r.Context())), auditSource(r)
	_, err = store.SetStorageSettings(r.Context(), items.StorageSettingsWrite{
		Expected: expectedRevision(pre), Trash: &trash, Actor: actor, Source: source,
		Also: func(ctx context.Context, tx meta.Tx) (bool, error) {
			_, changed, err := svc.SetLevelsTx(ctx, tx, actor, source, in.Capacity.WarnPercent, in.Capacity.LimitPercent)
			return changed, err
		},
	})
	if err != nil {
		return err
	}
	rep, rev, err := s.storageSettingsNow(r, svc, store)
	if err != nil {
		return err
	}
	SetETag(w, rev, "")
	writeJSON(w, r, http.StatusOK, rep)
	return nil
}
