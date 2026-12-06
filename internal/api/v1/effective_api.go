package v1

import (
	"net/http"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/httpserver"
)

// GetAuthzEffective implements GET /api/v1/authz/effective (R-AUTHZ-024); the read itself follows with the authorization
// service's holders.
func (s *Server) GetAuthzEffective(w http.ResponseWriter, r *http.Request, _ gen.GetAuthzEffectiveParams) {
	httpserver.Problem(w, r, unavailable("The effective read"))
}
