package oidc

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/outbound"
)

// TestR_AUTH_006_TheTokenRequestFollowsNoRedirect: with client_secret_post the code exchange carries the client secret in its form body,
// which net/http sends again on a 307 or 308 to whatever host the Location names. The token request follows no redirect: a token
// endpoint that answers 307 to another host fails the login with token_exchange_failed, and the other host is never asked. Tier: unit,
// two loopback listeners, a few hundred bytes; well under 0.1 s.
func TestR_AUTH_006_TheTokenRequestFollowsNoRedirect(t *testing.T) {
	const secret = "client-secret-s3cret"
	var (
		mu      sync.Mutex
		atOther []string
		atIdP   int
	)
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		atOther = append(atOther, r.Method+" "+r.URL.Path+" "+string(b))
		mu.Unlock()
		_, _ = w.Write([]byte(`{"id_token":"x","access_token":"y"}`))
	}))
	t.Cleanup(other.Close)
	foreign := strings.Replace(other.URL, "127.0.0.1", "localhost", 1)
	idp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		atIdP++
		mu.Unlock()
		http.Redirect(w, r, foreign+"/collect", http.StatusTemporaryRedirect)
	}))
	t.Cleanup(idp.Close)

	p := testProvider(t, func(c *config.AuthOIDCProvider) { c.ClientAuthMethod = "client_secret_post" })
	p.secret = &secretSource{value: secret}
	p.doc.TokenEndpoint = idp.URL + "/token"
	cfg := config.Outbound{TLS: config.OutboundTLS{UseSystemRoots: true, MinVersion: "1.2"}}
	cfg.AddressPolicy.AllowCIDRs = []string{"127.0.0.0/8", "::1/128"}
	p.http = outbound.New(cfg).Client(outboundPurposeLogin)

	_, _, lerr := p.exchange(context.Background(), "the-code", "the-verifier")
	if lerr == nil || lerr.reason != ReasonTokenExchange {
		t.Fatalf("the exchange answered by a redirect: %+v, want %s", lerr, ReasonTokenExchange)
	}
	mu.Lock()
	defer mu.Unlock()
	if atIdP != 1 || len(atOther) != 0 {
		t.Fatalf("the token endpoint was asked %d times, the redirect target %v; want once and never", atIdP, atOther)
	}
}
