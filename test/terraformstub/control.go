package terraformstub

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
)

// The control API lives below /-/stub/ on any host, needs the bearer token of Config.ControlToken and is not counted:
//
//	GET  /-/stub/counts              the counters (stubkit.Counts as JSON)
//	POST /-/stub/reset[?all=true]    zero the counters; with all, also the mode and the corpus changes
//	GET  /-/stub/mode                the switches
//	POST /-/stub/mode                replace them (a Mode as JSON; {} clears)
//	POST /-/stub/versions/add        {"provider":"ns/type","version":"1.2.3"}: the upstream publishes a version on the default platforms
//	POST /-/stub/versions/drop       {"provider":"ns/type","version":"1.2.3"}: the upstream removes a version
//	POST /-/stub/modules/drop        {"module":"ns/name/system","version":"1.2.3"}: the upstream forgets a module version
const maxControlBody = 1 << 16

func (s *Server) serveControl(w http.ResponseWriter, r *http.Request) {
	if s.cfg.ControlToken == "" {
		writeText(w, http.StatusNotFound, "not found")
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+s.cfg.ControlToken)) != 1 {
		w.Header().Set("WWW-Authenticate", `Bearer realm="terraformstub-control"`)
		writeText(w, http.StatusUnauthorized, "control token required")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxControlBody)
	switch r.Method + " " + r.URL.Path {
	case "GET /-/stub/counts":
		writeJSON(w, s.Counts())
	case "POST /-/stub/reset":
		if r.URL.Query().Get("all") == "true" {
			s.ResetAll()
		} else {
			s.Reset()
		}
		w.WriteHeader(http.StatusNoContent)
	case "GET /-/stub/mode":
		writeJSON(w, s.Mode())
	case "POST /-/stub/mode":
		var m Mode
		if !decodeStrict(w, r, &m) {
			return
		}
		s.SetMode(m)
		writeJSON(w, s.Mode())
	case "POST /-/stub/versions/add", "POST /-/stub/versions/drop":
		var req struct {
			Provider string `json:"provider"`
			Version  string `json:"version"`
		}
		if !decodeStrict(w, r, &req) {
			return
		}
		var err error
		if r.URL.Path == "/-/stub/versions/add" {
			err = s.AddVersion(req.Provider, req.Version)
		} else {
			err = s.DropVersion(req.Provider, req.Version)
		}
		switch {
		case errors.Is(err, ErrUnknown):
			writeText(w, http.StatusNotFound, err.Error())
		case err != nil:
			writeText(w, http.StatusBadRequest, err.Error())
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	case "POST /-/stub/modules/drop":
		var req struct {
			Module  string `json:"module"`
			Version string `json:"version"`
		}
		if !decodeStrict(w, r, &req) {
			return
		}
		if err := s.DropModuleVersion(req.Module, req.Version); err != nil {
			writeText(w, http.StatusNotFound, err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		writeText(w, http.StatusNotFound, "not found")
	}
}

func decodeStrict(w http.ResponseWriter, r *http.Request, into any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		writeText(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return false
	}
	return true
}
