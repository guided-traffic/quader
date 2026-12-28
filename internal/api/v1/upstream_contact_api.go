package v1

import (
	"net/http"

	gen "github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/httpserver"
)

// GetUpstreamContact implements GET /api/v1/system/upstream-contact (R-REPO-11280); settings:read was decided by the shared step.
func (s *Server) GetUpstreamContact(w http.ResponseWriter, r *http.Request) {
	store, err := s.systemState()
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	st, err := store.Read(r.Context())
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.getUpstreamContact"))
		return
	}
	writeJSON(w, r, http.StatusOK, upstreamContactView(st.UpstreamContact, catalog.Default().List()))
}

// upstreamContactRequest tells an absent address from the empty one, which clears the setting.
type upstreamContactRequest struct {
	Address *string `json:"address"`
}

// PutUpstreamContact implements PUT /api/v1/system/upstream-contact (R-REPO-11280); settings:write was decided by the shared step.
func (s *Server) PutUpstreamContact(w http.ResponseWriter, r *http.Request) {
	store, err := s.systemState()
	var in upstreamContactRequest
	if err == nil {
		err = DecodeJSON(w, r, &in, s.bodyLimit())
	}
	if err == nil && in.Address == nil {
		err = errs.E(errs.Invalid, errs.CodeValidation, "The request is invalid.",
			errs.WithFields(errs.Required("/address", "address is required; the empty string clears it.")))
	}
	var address string
	if err == nil {
		address, err = store.SetUpstreamContact(r.Context(), s.sysCaller(r), *in.Address)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, upstreamContactView(address, catalog.Default().List()))
}

// upstreamContactView is the answer of both operations: the address and the presets whose providers ask for one, in the formats' order.
func upstreamContactView(address string, formats []catalog.Entry) gen.UpstreamContact {
	out := gen.UpstreamContact{Address: address, Registries: []gen.UpstreamContactRegistry{}}
	for _, e := range formats {
		for _, p := range e.UpstreamPresets {
			if p.AsksContact {
				out.Registries = append(out.Registries, gen.UpstreamContactRegistry{Id: p.ID, DisplayName: p.DisplayName})
			}
		}
	}
	return out
}
