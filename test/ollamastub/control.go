package ollamastub

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
)

// The control API lives below /-/stub/ on any host of the TLS listener, needs the bearer token of Config.ControlToken and is not counted:
//
//	GET  /-/stub/counts              the counters (stubkit.Counts as JSON)
//	POST /-/stub/reset[?all=true]    zero the counters and forget the token requests; with all, also the mode, keys, tokens and tags
//	GET  /-/stub/mode                the switches
//	POST /-/stub/mode                replace them (a Mode as JSON; {} clears)
//	POST /-/stub/keys                {"publicKey":"ssh-ed25519 AAAA…"}: grant the key's signed token requests
//	GET  /-/stub/token-requests      the token requests granted since the last reset
//	POST /-/stub/tags/move           {"name":"library/smollm2","tag":"135m"}: publish a new manifest under the tag; answers its digest
const maxControlBody = 1 << 16

func (s *Server) serveControl(w http.ResponseWriter, r *http.Request) {
	if s.cfg.ControlToken == "" {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+s.cfg.ControlToken)) != 1 {
		w.Header().Set("WWW-Authenticate", `Bearer realm="ollamastub-control"`)
		http.Error(w, "control token required", http.StatusUnauthorized)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxControlBody)
	switch r.Method + " " + r.URL.Path {
	case "GET /-/stub/counts":
		writeJSON(w, http.StatusOK, "application/json", s.Counts())
	case "POST /-/stub/reset":
		if r.URL.Query().Get("all") == "true" {
			s.ResetAll()
		} else {
			s.Reset()
		}
		w.WriteHeader(http.StatusNoContent)
	case "GET /-/stub/mode":
		writeJSON(w, http.StatusOK, "application/json", s.Mode())
	case "POST /-/stub/mode":
		var m Mode
		if !decodeStrict(w, r, &m) {
			return
		}
		s.SetMode(m)
		writeJSON(w, http.StatusOK, "application/json", s.Mode())
	case "POST /-/stub/keys":
		var req struct {
			PublicKey string `json:"publicKey"`
		}
		if !decodeStrict(w, r, &req) {
			return
		}
		if err := s.AddKey(req.PublicKey); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case "GET /-/stub/token-requests":
		writeJSON(w, http.StatusOK, "application/json", s.TokenRequests())
	case "POST /-/stub/tags/move":
		var req struct {
			Name string `json:"name"`
			Tag  string `json:"tag"`
		}
		if !decodeStrict(w, r, &req) {
			return
		}
		d, err := s.MoveTag(req.Name, req.Tag)
		switch {
		case errors.Is(err, ErrUnknown):
			http.Error(w, err.Error(), http.StatusNotFound)
		case err != nil:
			http.Error(w, err.Error(), http.StatusBadRequest)
		default:
			writeJSON(w, http.StatusOK, "application/json", map[string]string{"digest": d})
		}
	default:
		http.Error(w, "not found", http.StatusNotFound)
	}
}

func decodeStrict(w http.ResponseWriter, r *http.Request, into any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		http.Error(w, "invalid JSON: "+err.Error(), http.StatusBadRequest)
		return false
	}
	return true
}
