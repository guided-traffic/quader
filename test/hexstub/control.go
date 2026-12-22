package hexstub

import (
	"crypto/subtle"
	"net/http"
)

// The control API of NewE2E lives below /-/stub/ on any host, needs the bearer token and is never counted:
//
//	GET  /-/stub/root-keys   the root keys as PEM, what hex.upstreamRootKeys of a remote of the stub holds
//	POST /-/stub/replace     E2EPackage's release replaced by E2EReplaced, its Package and its tarball
//	POST /-/stub/reset       E2ESpec served again
const controlPrefix = "/-/stub/"

func (s *Server) serveControl(w http.ResponseWriter, r *http.Request) {
	if s.control == "" {
		notFound(w)
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+s.control)) != 1 {
		w.Header().Set("WWW-Authenticate", `Bearer realm="hexstub-control"`)
		http.Error(w, "control token required", http.StatusUnauthorized)
		return
	}
	switch r.Method + " " + r.URL.Path {
	case "GET " + controlPrefix + "root-keys":
		w.Header().Set("Content-Type", "application/x-pem-file")
		_, _ = w.Write([]byte(s.Keys.RootKeysPEM()))
	case "POST " + controlPrefix + "replace":
		s.Add(E2ERepo, Release{Spec: E2EReplaced(), Undated: true})
		w.WriteHeader(http.StatusNoContent)
	case "POST " + controlPrefix + "reset":
		s.Add(E2ERepo, Release{Spec: E2ESpec(), Undated: true})
		w.WriteHeader(http.StatusNoContent)
	default:
		notFound(w)
	}
}
