package rpmstub

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
)

// The control API lives below /-/stub/ on any host, needs the bearer token of NewE2E and is never counted:
//
//	GET  /-/stub/counts         the counters (stubkit.Counts as JSON)
//	POST /-/stub/reset          zero them
//	GET  /-/stub/key?name=a     the armoured public key a (or b), what rpm.upstreamKeys of a remote holds
//	POST /-/stub/sign?key=a     sign repomd.xml with the key a, b, or with none (key=)
const controlPrefix = "/-/stub/"

func (s *Server) serveControl(w http.ResponseWriter, r *http.Request) {
	if s.control == "" {
		http.NotFound(w, r)
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+s.control)) != 1 {
		w.Header().Set("WWW-Authenticate", `Bearer realm="rpmstub-control"`)
		http.Error(w, "control token required", http.StatusUnauthorized)
		return
	}
	switch r.Method + " " + r.URL.Path {
	case "GET " + controlPrefix + "counts":
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(s.Counts())
	case "POST " + controlPrefix + "reset":
		s.ResetCounts()
		w.WriteHeader(http.StatusNoContent)
	case "GET " + controlPrefix + "key":
		k, ok := s.keys[r.URL.Query().Get("name")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/pgp-keys")
		_, _ = w.Write(k.public)
	case "POST " + controlPrefix + "sign":
		if err := s.SignWith(r.URL.Query().Get("key")); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		http.NotFound(w, r)
	}
}
