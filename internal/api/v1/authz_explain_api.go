package v1

import (
	"net/http"

	"github.com/guided-traffic/quader/internal/httpserver"
)

// ExplainPermissions implements POST /api/v1/authz/explain (R-AUTHZ-024); the explanation itself follows with the authorization
// service's trace.
func (s *Server) ExplainPermissions(w http.ResponseWriter, r *http.Request) {
	httpserver.Problem(w, r, unavailable("The decision explanation"))
}
