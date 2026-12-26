package auth

import (
	"net/http"
	"testing"
)

func TestR_AUTH_037_TheNpmLoginStartIsAnchored(t *testing.T) {
	for _, c := range []struct {
		path string
		open bool
	}{
		{"/-/v1/login", true},
		{"/api/npm/it/npm-local/-/v1/login", true},
		{"/api/npm/it/npm-local~cache/-/v1/login", true},
		{"/files/it/private/-/v1/login", false},
		{"/api/v1/users/-/v1/login", false},
		{"/api/npm/-/v1/login", false},
		// One segment is no address (R-REPO-001), and neither is a "%" in a named segment.
		{"/api/npm/npm-local/-/v1/login", false},
		{"/api/npm/it%2Fnpm-local/-/v1/login", false},
		{"/api/npm/i%74/npm-local/-/v1/login", false},
		{"/api/npm/it/npm-loca%6C/-/v1/login", false},
		{"/api/nuget/it/npm-local/-/v1/login", false},
		{"/api/npm/it/a/b/-/v1/login", false},
		{"/api/npm/it/npm-local/-/v1/login/x", false},
	} {
		t.Run("R-AUTH-037 "+c.path, func(t *testing.T) {
			if got := loginStart(http.MethodPost, c.path) == pollLogin; got != c.open {
				t.Fatalf("%s starts npm's login: %v, want %v", c.path, got, c.open)
			}
		})
	}
}

func TestR_AUTH_035_TheNpmLegacyLoginAndLogoutAreOpenForTheirMethodOnly(t *testing.T) {
	for _, c := range []struct {
		method, path string
		open         bool
	}{
		{http.MethodPut, "/api/npm/it/npm-local/-/user/org.couchdb.user:alice", true},
		{http.MethodPut, "/api/npm/it/npm-local/-/user/org.couchdb.user:alice%40example.com", true},
		{http.MethodGet, "/api/npm/it/npm-local/-/user/org.couchdb.user:alice", false},
		{http.MethodDelete, "/api/npm/it/npm-local/-/user/org.couchdb.user:alice", false},
		{http.MethodPut, "/api/npm/it/npm-local/-/user/org.couchdb.user:", false},
		{http.MethodPut, "/api/npm/it/npm-local/-/user/org.couchdb.user:a/b", false},
		{http.MethodPut, "/api/npm/npm-local/-/user/org.couchdb.user:alice", false},
		{http.MethodPut, "/api/nuget/it/npm-local/-/user/org.couchdb.user:alice", false},
		{http.MethodPut, "/files/it/npm-local/-/user/org.couchdb.user:alice", false},
		{http.MethodDelete, "/api/npm/it/npm-local/-/user/token/qdr_pat_x", true},
		{http.MethodGet, "/api/npm/it/npm-local/-/user/token/qdr_pat_x", false},
		{http.MethodDelete, "/api/npm/it/npm-local/-/user/token/", false},
		{http.MethodDelete, "/api/npm/it/npm-local/-/user/token/a/b", false},
		{http.MethodDelete, "/api/npm/npm-local/-/user/token/qdr_pat_x", false},
		{http.MethodDelete, "/api/nuget/it/npm-local/-/user/token/qdr_pat_x", false},
	} {
		t.Run("R-AUTH-035 "+c.method+" "+c.path, func(t *testing.T) {
			if got := alwaysOpen(c.method, c.path); got != c.open {
				t.Fatalf("alwaysOpen(%s %s) = %v, want %v", c.method, c.path, got, c.open)
			}
		})
	}
}

func TestR_AUTH_037_TheSignInScreensReadsAreOpenForReadingOnly(t *testing.T) {
	for _, c := range []struct {
		method, path string
		open         bool
	}{
		{http.MethodGet, "/api/v1/system/banner", true},
		{http.MethodHead, "/api/v1/system/theme", true},
		{http.MethodGet, "/api/v1/system/time-format", true},
		{http.MethodPut, "/api/v1/system/theme", false},
		{http.MethodOptions, "/api/v1/system/banner", false},
		{http.MethodGet, "/api/v1/system/banner/x", false},
		{http.MethodGet, "/api/v1/system/banne%72", false},
		{http.MethodGet, "/api/v1/system/maintenance", false},
	} {
		if got := alwaysOpen(c.method, c.path); got != c.open {
			t.Errorf("alwaysOpen(%s %s) = %v, want %v", c.method, c.path, got, c.open)
		}
	}
}

func TestR_AUTH_001_TheNpmExchangeRouteBelowTheRegistryIsAnAddress(t *testing.T) {
	const tail = "-/npm/v1/oidc/token/exchange/package/@acme%2Fui"
	for path, want := range map[string]bool{
		"/-/npm/v1/oidc/token/exchange/package/@acme%2Fui": true,
		"/api/npm/it/npm-all/" + tail:                      true,
		"/api/npm/npm-all/" + tail:                         false, // one segment
		"/api/npm/it%2Fnpm-all/" + tail:                    false,
		"/api/nuget/it/npm-all/" + tail:                    false,
	} {
		if got := isExchangeRoute(http.MethodPost, path); got != want {
			t.Errorf("isExchangeRoute(POST %s) = %v, want %v", path, got, want)
		}
	}
	if isExchangeRoute(http.MethodGet, "/-/npm/v1/oidc/token/exchange/package/x") {
		t.Error("a GET is no exchange")
	}
}

func TestR_AUTH_001_TheExchangeOfOvsxBelowARepositoryIsAnAddress(t *testing.T) {
	const tail = "api/-/trusted-publishing/token"
	for path, want := range map[string]bool{
		"/api/vsx/it/vsx-own/" + tail:        true,
		"/api/vsx/vsx-own/" + tail:           false, // one segment
		"/api/vsx/it/vsx-own/x/" + tail:      false,
		"/api/vsx/it/vsx-own/" + tail + "/x": false,
		"/api/npm/it/npm-local/" + tail:      false,
		"/api/vsx/it%2Fvsx-own/" + tail:      false,
	} {
		if got := isExchangeRoute(http.MethodPost, path); got != want {
			t.Errorf("isExchangeRoute(POST %s) = %v, want %v", path, got, want)
		}
	}
	if isExchangeRoute(http.MethodGet, "/api/vsx/it/vsx-own/"+tail) {
		t.Error("a GET is no exchange")
	}
}
