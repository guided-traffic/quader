package v1

import (
	"net/http"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/sysstate"
)

// The log levels and the temporary override (operations-and-observability.md R-OPS-012, api-and-ui.md R-API-045): the registered
// components with their configured levels from the answering replica's logging, and the override stored in system_state behind
// internal/sysstate, which every replica's follower puts in force. Read for settings:read, written for settings:write (Q-API-544).

// overrideBody is the stored override; who set it is told where names is set (internalCaller, Q-API-15270).
func overrideBody(o sysstate.LogLevelOverride, names bool) gen.LogLevelOverride {
	out := gen.LogLevelOverride{Levels: map[string]gen.LogLevelOverrideLevels{}, ExpiresAt: o.ExpiresAt.UTC(), SetAt: o.SetAt.UTC(), SetBy: nameFor(names, o.SetBy)}
	for c, l := range o.Levels {
		out.Levels[c] = gen.LogLevelOverrideLevels(l)
	}
	return out
}

// GetLogLevels implements GET /api/v1/system/log-levels (R-OPS-012).
func (s *Server) GetLogLevels(w http.ResponseWriter, r *http.Request) {
	store, err := s.systemState()
	if err == nil && s.o.Logging == nil {
		err = unavailable("The log levels")
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	o, active, err := store.LogLevelOverride(r.Context())
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.getLogLevels"))
		return
	}
	configured := s.o.Logging.ConfiguredLevels()
	out := gen.LogLevels{Level: gen.LogLevelsLevel(s.o.Logging.ConfiguredLevel()), Components: make([]gen.LogComponent, 0, len(configured))}
	for _, c := range observability.Components() {
		out.Components = append(out.Components, gen.LogComponent{Name: c, Level: gen.LogComponentLevel(configured[c])})
	}
	if active {
		body := overrideBody(o, internalCaller(r.Context()))
		out.Override = &body
	}
	writeJSON(w, r, http.StatusOK, out)
}

// logLevelRequest is the body of PUT /api/v1/system/log-levels/override; the levels stay text, so that an unknown level is refused at
// its pointer by the store's rules, not by the decoder.
type logLevelRequest struct {
	Levels   map[string]string `json:"levels"`
	Duration *string           `json:"duration"`
}

// PutLogLevelOverride implements PUT /api/v1/system/log-levels/override (R-OPS-012); settings:write was decided by the shared step, and
// the operation declares x-quader-maintenance: allowed.
func (s *Server) PutLogLevelOverride(w http.ResponseWriter, r *http.Request) {
	store, err := s.systemState()
	var in logLevelRequest
	if err == nil {
		err = DecodeJSON(w, r, &in, s.bodyLimit())
	}
	if err == nil && in.Duration == nil {
		err = errs.E(errs.Invalid, errs.CodeValidation, "The request is invalid.",
			errs.WithFields(errs.Required("/duration", `The duration is required, written like "15m".`)))
	}
	var out sysstate.LogLevelOverride
	if err == nil {
		out, err = store.SetLogLevelOverride(r.Context(), s.sysCaller(r), sysstate.LogLevelInput{Levels: in.Levels, Duration: *in.Duration})
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, overrideBody(out, internalCaller(r.Context())))
}

// DeleteLogLevelOverride implements DELETE /api/v1/system/log-levels/override (R-OPS-012).
func (s *Server) DeleteLogLevelOverride(w http.ResponseWriter, r *http.Request) {
	store, err := s.systemState()
	if err == nil {
		err = store.ClearLogLevelOverride(r.Context(), s.sysCaller(r))
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
