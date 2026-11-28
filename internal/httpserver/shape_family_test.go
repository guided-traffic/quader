package httpserver

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_ARCH_005_AnUnservedFamilyBelowAFormatPrefixHasNoErrorShape: on a packages replica, npm's exchange below /api/npm/ (family
// ci_exchange, which only api serves) renders problem+json as a path without a route does, not npm's shape; a path of the format
// keeps it (H-521).
func TestR_ARCH_005_AnUnservedFamilyBelowAFormatPrefixHasNoErrorShape(t *testing.T) {
	router := newRouter()
	router.HandleErrorShape("/api/npm/", func(w http.ResponseWriter, _ *http.Request, _ error) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTeapot)
	})
	for _, tc := range []struct {
		role, path string
		shaped     bool
	}{
		{"packages", "/api/npm/it/npm-local/lodash", true},
		{"packages", "/api/npm/it/npm-local/-/npm/v1/oidc/token/exchange/package/lodash", false},
		{"api", "/api/npm/it/npm-local/-/npm/v1/oidc/token/exchange/package/lodash", true},
		{"web", "/api/npm/it/npm-local/-/npm/v1/oidc/token/exchange/package/lodash", true},
	} {
		ep := roleEndpoint(t, config.Surfaces(), tc.role)
		ctx := withEndpoint(context.WithValue(context.Background(), keyShapes, &router.shapes), ep)
		r := httptest.NewRequest(http.MethodPost, tc.path, nil).WithContext(ctx)
		w := httptest.NewRecorder()
		Problem(w, r, errs.E(errs.NotFound, errs.CodeNotFound, "No route matches the request path."))
		if shaped := w.Code == http.StatusTeapot; shaped != tc.shaped {
			t.Errorf("%s %s: status %d, shaped %v, want %v", tc.role, tc.path, w.Code, shaped, tc.shaped)
		}
	}
}
