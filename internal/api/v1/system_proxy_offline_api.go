package v1

import (
	"net/http"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/proxy/offline"
)

// The global offline mode of remote repositories (repositories-and-proxy.md R-REPO-031): the runtime switch under
// /api/v1/system/proxy-offline, read by settings:read and written by settings:write under If-Match (R-API-012). The row is read from
// PostgreSQL, so an answer after a write of another replica shows it (R-API-052); fromConfiguration is the answering replica's
// proxy.global_offline, which the switch cannot lift (409 offline_by_configuration).

// proxyOffline returns the switch, or the 503 of a replica without it.
func (s *Server) proxyOffline() (*offline.Switch, error) {
	if s.o.ProxyOffline == nil {
		return nil, unavailable("The global offline switch")
	}
	return s.o.ProxyOffline, nil
}

// proxyOfflineRep is the switch; who changed it last is told where names is set (internalCaller, Q-API-15270), the reason to every reader.
func proxyOfflineRep(configured bool, st offline.State, names bool) gen.ProxyOfflineSwitch {
	return gen.ProxyOfflineSwitch{
		Enabled: st.Enabled, FromConfiguration: configured, Reason: st.Reason, ChangedAt: st.ChangedAt, ChangedBy: nameFor(names, st.ChangedBy),
	}
}

// GetProxyOffline implements GET /api/v1/system/proxy-offline; settings:read was decided by the shared step.
func (s *Server) GetProxyOffline(w http.ResponseWriter, r *http.Request) {
	sw, err := s.proxyOffline()
	var st offline.State
	if err == nil {
		st, err = sw.Read(r.Context())
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.getProxyOffline"))
		return
	}
	SetETag(w, st.Revision, "")
	writeJSON(w, r, http.StatusOK, proxyOfflineRep(sw.Configured(), st, internalCaller(r.Context())))
}

// proxyOfflineRequest is the body of the PUT: enabled is a pointer, so that a body without it is told from one that switches off.
type proxyOfflineRequest struct {
	Enabled *bool   `json:"enabled"`
	Reason  *string `json:"reason"`
}

// PutProxyOffline implements PUT /api/v1/system/proxy-offline; settings:write was decided by the shared step, and the operation declares
// x-quader-maintenance: allowed. If-Match is required: 428 without it, 412 with currentEtag when stale, * the deliberate blind write.
func (s *Server) PutProxyOffline(w http.ResponseWriter, r *http.Request, _ gen.PutProxyOfflineParams) {
	sw, err := s.proxyOffline()
	var pre Precondition
	if err == nil {
		pre, err = ParseIfMatch(r)
	}
	if err == nil {
		err = pre.Require()
	}
	var in proxyOfflineRequest
	if err == nil {
		err = DecodeJSON(w, r, &in, s.bodyLimit())
	}
	if err == nil && in.Enabled == nil {
		err = errs.E(errs.Invalid, errs.CodeValidation, "The request is invalid.",
			errs.WithFields(errs.Required("/enabled", "The switch is turned on or off: enabled is required.")))
	}
	var st offline.State
	if err == nil {
		st, err = sw.Set(r.Context(), edge.ActorFrom(httpcaller.PrincipalFrom(r.Context())), auditSource(r), offline.Input{
			Enabled: *in.Enabled, Reason: strOf(in.Reason), Revision: expectedRevision(pre),
		})
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	SetETag(w, st.Revision, "")
	writeJSON(w, r, http.StatusOK, proxyOfflineRep(sw.Configured(), st, internalCaller(r.Context())))
}
