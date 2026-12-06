package v1

import (
	"net/http"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/httpserver"
)

// SearchItems implements GET /api/v1/search/items (R-API-028). The contract comes first, for the screens built on it; the search
// itself follows in the next change, and until then the operation answers 503.
func (s *Server) SearchItems(w http.ResponseWriter, r *http.Request, _ gen.SearchItemsParams) {
	httpserver.Problem(w, r, unavailable("The file search"))
}
