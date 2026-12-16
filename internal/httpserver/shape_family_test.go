package httpserver

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_ARCH_005_AnUnservedFamilyBelowAFormatPrefixHasNoErrorShape: on an api replica, and on a packages replica of an endpoint whose
// surface leaves ci_exchange out, npm's exchange below /api/npm/ (served by the role packages where the surface holds ci_exchange,
// Q-HA-72 (b)) renders problem+json as a path without a route does, not npm's shape; a path of the format keeps it (R-ARCH-005).
func TestR_ARCH_005_AnUnservedFamilyBelowAFormatPrefixHasNoErrorShape(t *testing.T) {
	router := newRouter()
	router.HandleErrorShape("/api/npm/", func(w http.ResponseWriter, _ *http.Request, _ error) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTeapot)
	})
	for _, tc := range []struct {
		role, path string
		shaped     bool
		surface    []string
	}{
		{"packages", "/api/npm/it/npm-local/lodash", true, nil},
		{"packages", "/api/npm/it/npm-local/-/npm/v1/oidc/token/exchange/package/lodash", true, nil},
		{"packages", "/api/npm/it/npm-local/-/npm/v1/oidc/token/exchange/package/lodash", false, []string{"packages", "files"}},
		{"api", "/api/npm/it/npm-local/-/npm/v1/oidc/token/exchange/package/lodash", false, nil},
		{"web", "/api/npm/it/npm-local/-/npm/v1/oidc/token/exchange/package/lodash", true, nil},
	} {
		surface := tc.surface
		if surface == nil {
			surface = config.Surfaces()
		}
		ep := roleEndpoint(t, surface, tc.role)
		ctx := withEndpoint(context.WithValue(context.Background(), keyShapes, &router.shapes), ep)
		r := httptest.NewRequest(http.MethodPost, tc.path, nil).WithContext(ctx)
		w := httptest.NewRecorder()
		Problem(w, r, errs.E(errs.NotFound, errs.CodeNotFound, "No route matches the request path."))
		if shaped := w.Code == http.StatusTeapot; shaped != tc.shaped {
			t.Errorf("%s %v %s: status %d, shaped %v, want %v", tc.role, surface, tc.path, w.Code, shaped, tc.shaped)
		}
	}
}
