package mavenstub

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
)

// The control API lives below /-/stub/ on any host, needs the bearer token of Config.ControlToken and is never counted:
//
//	GET  /-/stub/counts   the counters (stubkit.Counts as JSON)
//	POST /-/stub/reset    zero them
const controlPrefix = "/-/stub/"

func (s *Server) serveControl(w http.ResponseWriter, r *http.Request) {
	if s.control == "" {
		http.NotFound(w, r)
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+s.control)) != 1 {
		w.Header().Set("WWW-Authenticate", `Bearer realm="mavenstub-control"`)
		http.Error(w, "control token required", http.StatusUnauthorized)
		return
	}
	switch r.Method + " " + r.URL.Path {
	case "GET " + controlPrefix + "counts":
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(s.Counts())
	case "POST " + controlPrefix + "reset":
		s.Reset()
		w.WriteHeader(http.StatusNoContent)
	default:
		http.NotFound(w, r)
	}
}
