package app

import (
	"fmt"
	"net/http"
	"testing"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/httpserver"
)

func TestAPISurfaceRouteCheck(t *testing.T) {
	doc, err := v1.LoadDocument([]byte(`openapi: 3.1.0
info: {title: t, version: "1"}
paths:
  /api/v1/system/ping:
    get:
      operationId: getPing
      x-quader-permission: {public: true}
      responses: {"200": {description: ok}}
  /api/v1/auth/oidc/token:
    post:
      operationId: exchangeToken
      x-quader-permission: {public: true}
      responses: {"200": {description: ok}}
`))
	if err != nil {
		t.Fatal(err)
	}
	router := func(t *testing.T, surface ...string) *httpserver.Router {
		ep, err := httpserver.NewEndpoint(config.ResolvedEndpoint{Name: "default", Default: true, Surface: surface}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return httpserver.NewEndpointRouter(ep)
	}
	ok := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})

	t.Run("R-EP-002 CR2-4 a surface with api and without ci_exchange passes the route check", func(t *testing.T) {
		r := router(t, config.SurfaceUI, config.SurfaceAPI, config.SurfacePackages, config.SurfaceFiles)
		r.Handle("GET /api/v1/system/ping", ok)
		r.Handle("POST /api/v1/auth/oidc/token", ok)
		if len(r.Dropped()) == 0 {
			t.Fatal("setup: the surface must drop the exchange route")
		}
		if err := checkAPIRoutes(doc, r); err != nil {
			t.Errorf("a valid surface fails the route check: %v", err)
		}
	})

	t.Run("R-EP-002 CR2-4 a documented operation nobody registered still stops start-up", func(t *testing.T) {
		r := router(t, config.SurfaceUI, config.SurfaceAPI)
		r.Handle("GET /api/v1/system/ping", ok)
		if err := checkAPIRoutes(doc, r); err == nil {
			t.Error("a missing route must be reported")
		}
	})
}

func TestR_API_038_AnAnonymousCallerReadsNoSystemFacts(t *testing.T) {
	t.Run("R-API-038 the system information and the replica list need settings:read on every endpoint, also one that admits anonymous requests", func(t *testing.T) {
		h := startEndpoints(t, "web", map[string]string{
			"QUADER_SERVER_BASE_URL": "http://quader.example.com",
			"QUADER_SERVER_ENDPOINTS": fmt.Sprintf(
				`{"customers":{"listen":%q,"base_url":"http://packages.example.com","surface":["api","packages"],"auth":{"anonymous":true}}}`, anyPort),
		})
		for _, ep := range []struct{ name, host string }{{"default", "quader.example.com"}, {"customers", "packages.example.com"}} {
			for _, p := range []string{"/api/v1/system/info", "/api/v1/system/replicas"} {
				if code, body := hostGet(t, h.app.EndpointAddr(ep.name), ep.host, p); code != 401 {
					t.Fatalf("%s %s: %d %s, want 401", ep.name, p, code, body)
				}
			}
		}
	})
}
