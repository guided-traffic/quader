package app

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/guided-traffic/quader/internal/httpserver"
)

// TestR_AUTH_050_ASignedRequestIsVerifiedOverAConfiguredOrigin: the origin comes from the configuration; one the resolver derived from
// the request's Host header is none. Unit, microseconds.
func TestR_AUTH_050_ASignedRequestIsVerifiedOverAConfiguredOrigin(t *testing.T) {
	for _, tc := range []struct {
		baseURL string
		want    string
		ok      bool
	}{
		{baseURL: "https://quader.example.com", want: "https://quader.example.com", ok: true},
		{baseURL: "", ok: false},
	} {
		res, err := httpserver.NewResolver(nil, tc.baseURL, nil)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("GET", "https://other.example/v2/_token", nil)
		r = r.WithContext(httpserver.WithResolved(context.Background(), res.Resolve(r)))
		if got, ok := signedOrigin(r); ok != tc.ok || ok && got != tc.want {
			t.Errorf("base URL %q: %q, %t", tc.baseURL, got, ok)
		}
	}
}
