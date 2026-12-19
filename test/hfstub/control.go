package hfstub

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/guided-traffic/quader/test/stubkit"
)

// The control API lives below /-/stub/ on any host, needs the bearer token of Config.ControlToken and is not counted:
//
//	GET  /-/stub/counts              the counters (stubkit.Counts as JSON)
//	GET  /-/stub/inflight            the requests open now, the most open at once since the last reset and their number
//	POST /-/stub/reset[?all=true]    zero the counters; with all, also the mode, the throttle and the moved branches
//	GET  /-/stub/mode                the switches
//	POST /-/stub/mode                replace them (a Mode as JSON; {} clears)
//	GET  /-/stub/throttle            the rate-limit switch with the requests it counted and throttled
//	POST /-/stub/throttle            replace it (a stubkit.Throttle as JSON; {} clears)
//	POST /-/stub/branch              {"model":"t/tiny","branch":"main"}: the upstream pushes a commit; answers {"commit":"<sha>"}; a
//	                                 dataset by its package name, datasets/t/tickets
//	GET  /-/stub/models              the corpus: every model and dataset with its refs, commits and files (path, size, oid, lfs)
const maxControlBody = 1 << 16

func (s *Server) serveControl(w http.ResponseWriter, r *http.Request) {
	if s.cfg.ControlToken == "" {
		writeError(w, true, http.StatusNotFound, "", "Not Found", "")
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+s.cfg.ControlToken)) != 1 {
		w.Header().Set("WWW-Authenticate", `Bearer realm="hfstub-control"`)
		writeError(w, true, http.StatusUnauthorized, "", "control token required", "")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxControlBody)
	switch r.Method + " " + r.URL.Path {
	case "GET /-/stub/counts":
		writeJSON(w, s.Counts())
	case "GET /-/stub/inflight":
		writeJSON(w, s.Inflight())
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
		if decodeStrict(w, r, &m) {
			s.SetMode(m)
			writeJSON(w, s.Mode())
		}
	case "GET /-/stub/throttle":
		writeJSON(w, s.ThrottleState())
	case "POST /-/stub/throttle":
		var t stubkit.Throttle
		if !decodeStrict(w, r, &t) {
			return
		}
		if err := s.SetThrottle(t); err != nil {
			writeError(w, true, http.StatusBadRequest, "", err.Error(), "")
			return
		}
		writeJSON(w, s.ThrottleState())
	case "POST /-/stub/branch":
		var req struct {
			Model  string `json:"model"`
			Branch string `json:"branch"`
		}
		if !decodeStrict(w, r, &req) {
			return
		}
		sha, err := s.MoveBranch(req.Model, req.Branch)
		switch {
		case errors.Is(err, ErrUnknown):
			writeError(w, true, http.StatusNotFound, "", err.Error(), "")
		case err != nil:
			writeError(w, true, http.StatusBadRequest, "", err.Error(), "")
		default:
			writeJSON(w, map[string]string{"commit": sha})
		}
	case "GET /-/stub/models":
		writeJSON(w, s.Models())
	default:
		writeError(w, true, http.StatusNotFound, "", "Not Found", "")
	}
}

func decodeStrict(w http.ResponseWriter, r *http.Request, into any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		writeError(w, true, http.StatusBadRequest, "", "invalid JSON: "+err.Error(), "")
		return false
	}
	return true
}
