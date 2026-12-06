package v1

import (
	"net/http"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/httpserver"
)

// The operations of the tag properties (storage.md R-STOR-020, R-STOR-021, api-and-ui.md R-API-026) are declared in api/openapi.yaml
// ahead of their handlers, so that the screens build on the contract; until the handlers land each answers 503, as an operation
// whose service a replica lacks does.

func propertiesNotBuilt(w http.ResponseWriter, r *http.Request) {
	httpserver.Problem(w, r, unavailable("The properties of items and the property sets"))
}

// GetItemProperties answers 503 until its handler lands.
func (s *Server) GetItemProperties(w http.ResponseWriter, r *http.Request, _, _ string, _ gen.GetItemPropertiesParams) {
	propertiesNotBuilt(w, r)
}

// PatchItemProperties answers 503 until its handler lands.
func (s *Server) PatchItemProperties(w http.ResponseWriter, r *http.Request, _, _ string, _ gen.PatchItemPropertiesParams) {
	propertiesNotBuilt(w, r)
}

// DeleteItemProperties answers 503 until its handler lands.
func (s *Server) DeleteItemProperties(w http.ResponseWriter, r *http.Request, _, _ string, _ gen.DeleteItemPropertiesParams) {
	propertiesNotBuilt(w, r)
}

// ListPropertySets answers 503 until its handler lands.
func (s *Server) ListPropertySets(w http.ResponseWriter, r *http.Request) { propertiesNotBuilt(w, r) }

// CreatePropertySet answers 503 until its handler lands.
func (s *Server) CreatePropertySet(w http.ResponseWriter, r *http.Request) { propertiesNotBuilt(w, r) }

// GetPropertySet answers 503 until its handler lands.
func (s *Server) GetPropertySet(w http.ResponseWriter, r *http.Request, _ string) {
	propertiesNotBuilt(w, r)
}

// ReplacePropertySet answers 503 until its handler lands.
func (s *Server) ReplacePropertySet(w http.ResponseWriter, r *http.Request, _ string, _ gen.ReplacePropertySetParams) {
	propertiesNotBuilt(w, r)
}

// DeletePropertySet answers 503 until its handler lands.
func (s *Server) DeletePropertySet(w http.ResponseWriter, r *http.Request, _ string, _ gen.DeletePropertySetParams) {
	propertiesNotBuilt(w, r)
}

// ListRepositoryPropertySets answers 503 until its handler lands.
func (s *Server) ListRepositoryPropertySets(w http.ResponseWriter, r *http.Request, _, _ string) {
	propertiesNotBuilt(w, r)
}

// SetRepositoryPropertySets answers 503 until its handler lands.
func (s *Server) SetRepositoryPropertySets(w http.ResponseWriter, r *http.Request, _, _ string) {
	propertiesNotBuilt(w, r)
}
