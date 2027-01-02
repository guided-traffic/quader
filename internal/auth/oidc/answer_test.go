package oidc

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/audit/audittest"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/outbound"
)

// TestR_AUTH_006_TheEventSaysWhatTheProviderAnswered: auth.login.failed of a token or userinfo request that failed names the endpoint and
// either the HTTP status with the error code of the answer, where it is one by RFC 6749 section 5.2, or why there was no answer to use. No
// other byte of the answer and none of the request is in the event, and the event keeps to its schema. Unit, one loopback listener, a few
// KiB; milliseconds.
func TestR_AUTH_006_TheEventSaysWhatTheProviderAnswered(t *testing.T) {
	const unwanted = "zz-not-recorded"
	answer := func(status int, contentType, body string, header ...string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", contentType)
			for i := 0; i+1 < len(header); i += 2 {
				w.Header().Set(header[i], header[i+1])
			}
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}
	}
	const jsonType = "application/json"
	for name, c := range map[string]struct {
		userinfo bool
		handler  http.HandlerFunc // nil: nothing listens
		want     string           // the members of the details that speak of the answer
		refused  bool
	}{
		"a refused client": {
			handler: answer(401, jsonType, `{"error":"invalid_client","error_description":"`+unwanted+`"}`), refused: true,
			want: `{"idp_endpoint":"token","idp_error_code":"invalid_client","idp_status":401}`,
		},
		"an error with a character no code has": {
			handler: answer(400, jsonType, `{"error":"`+unwanted+`\u00e4\n"}`), refused: true, want: `{"idp_endpoint":"token","idp_status":400}`,
		},
		"an error longer than a code": {
			handler: answer(400, jsonType, `{"error":"`+strings.Repeat(unwanted, 700)+`"}`), refused: true, want: `{"idp_endpoint":"token","idp_status":400}`,
		},
		"a page instead of JSON": {
			handler: answer(502, "text/html", "<h1>"+unwanted+"</h1>"), want: `{"idp_endpoint":"token","idp_status":502}`,
		},
		"an answer without an ID token": {
			handler: answer(200, jsonType, `{"access_token":"`+unwanted+`"}`),
			want:    `{"idp_endpoint":"token","idp_failure":"no_id_token","idp_status":200}`,
		},
		"no connection": {want: `{"idp_endpoint":"token","idp_failure":"connection_refused"}`},
		"userinfo refused, the code in the challenge": {
			userinfo: true, refused: true,
			handler: answer(401, "text/plain", unwanted, "WWW-Authenticate", `Bearer realm="`+unwanted+`", error="invalid_token", error_description="`+unwanted+`"`),
			want:    `{"idp_endpoint":"userinfo","idp_error_code":"invalid_token","idp_status":401}`,
		},
		"userinfo that is no JSON": {
			userinfo: true, handler: answer(200, "application/jwt", unwanted),
			want: `{"idp_endpoint":"userinfo","idp_failure":"not_json","idp_status":200}`,
		},
		"userinfo that cannot be read": {
			userinfo: true, handler: answer(200, jsonType, `{"sub":"`+unwanted),
			want: `{"idp_endpoint":"userinfo","idp_failure":"answer_unreadable","idp_status":200}`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			idp := httptest.NewServer(c.handler)
			if c.handler == nil {
				idp.Close()
			}
			defer idp.Close()
			p := testProvider(t, func(c *config.AuthOIDCProvider) { c.ClientAuthMethod = "client_secret_post" })
			p.secret = &secretSource{value: unwanted}
			p.doc.TokenEndpoint, p.doc.UserinfoEndpoint = idp.URL+"/token", idp.URL+"/userinfo"
			cfg := config.Outbound{TLS: config.OutboundTLS{UseSystemRoots: true, MinVersion: "1.2"}}
			cfg.AddressPolicy.AllowCIDRs = []string{"127.0.0.0/8", "::1/128"}
			p.http = outbound.New(cfg).Client(outboundPurposeLogin)
			var lerr *loginError
			if c.userinfo {
				_, lerr = p.userinfo(t.Context(), unwanted, "sub")
			} else {
				_, _, lerr = p.exchange(t.Context(), unwanted, unwanted)
			}
			details, f := failedEvent(t, p, lerr)
			for k := range details {
				if !strings.HasPrefix(k, "idp_") {
					delete(details, k)
				}
			}
			if got, _ := json.Marshal(details); string(got) != c.want || strings.Contains(string(got), unwanted) {
				t.Errorf("the event says %s, want %s", got, c.want)
			}
			if f.Refused != c.refused || f.Unasked || f.Detail != "" {
				t.Errorf("the page is told %+v, want refused %v", f, c.refused)
			}
		})
	}
}

// TestR_AUTH_006_ATimeLimitAndTheProvidersRedirectAreToldApart: an endpoint that did not answer in time and one whose certificate Quader
// does not trust have the words of a connection test, a client secret that cannot be read says that nothing was sent, and the error code
// of the provider's redirect stands beside its description. Unit, one TLS listener; milliseconds.
func TestR_AUTH_006_ATimeLimitAndTheProvidersRedirectAreToldApart(t *testing.T) {
	tlsIDP := httptest.NewTLSServer(http.NotFoundHandler())
	defer tlsIDP.Close()
	p := testProvider(t, nil)
	cfg := config.Outbound{TLS: config.OutboundTLS{UseSystemRoots: true, MinVersion: "1.2"}}
	cfg.AddressPolicy.AllowCIDRs = []string{"127.0.0.0/8", "::1/128"}
	p.http = outbound.New(cfg).Client(outboundPurposeLogin)
	p.doc.TokenEndpoint = tlsIDP.URL
	_, _, lerr := p.exchange(t.Context(), "code", "verifier")
	if d, _ := failedEvent(t, p, lerr); d["idp_failure"] != outbound.ReasonUnknownAuthority || d["idp_status"] != nil {
		t.Errorf("a certificate Quader does not trust: %v", d)
	}

	answered := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-answered }))
	defer slow.Close()
	defer close(answered)
	p.doc.TokenEndpoint = slow.URL
	p.http = outbound.New(cfg).Client(outboundPurposeLogin, outbound.WithTimeout(20*time.Millisecond))
	_, _, lerr = p.exchange(t.Context(), "code", "verifier")
	if d, _ := failedEvent(t, p, lerr); d["idp_failure"] != outbound.ReasonTimeout {
		t.Errorf("an endpoint that does not answer in time: %v", d)
	}

	secret := testProvider(t, func(c *config.AuthOIDCProvider) { c.ClientAuthMethod = "client_secret_basic" })
	secret.secret = &secretSource{path: t.TempDir() + "/absent"}
	_, _, lerr = secret.exchange(t.Context(), "code", "verifier")
	if d, f := failedEvent(t, secret, lerr); d["idp_failure"] != failureSecretUnusable || !f.Unasked || f.Refused {
		t.Errorf("a client secret that cannot be read: %v, %+v", d, f)
	}

	redirect := &loginError{
		reason: ReasonIDPError, idp: true, cause: errors.New("x"), detail: "The user said no",
		answer: idpAnswer{endpoint: endpointAuthorization, code: errorCode("access_denied")},
	}
	if d, _ := failedEvent(t, p, redirect); d["idp_endpoint"] != "authorization" || d["idp_error_code"] != "access_denied" || d["idp_error"] != "The user said no" {
		t.Errorf("the provider's redirect: %v", d)
	}
}

// failedEvent records a failed login and returns the details of its event, checked against the schema, and what the page is told.
func failedEvent(t *testing.T, p *Provider, lerr *loginError) (map[string]any, *LoginFailure) {
	t.Helper()
	m, err := principal.NewMetrics(nil)
	if err != nil {
		t.Fatal(err)
	}
	spy := &eventSpy{}
	s := &Service{o: Options{Audit: spy}, m: m, log: quiet, byID: map[string]*Provider{p.ID: p}}
	f := s.failed(t.Context(), CallbackInput{}, p, purposeLogin, lerr)
	if len(spy.events) != 1 || spy.events[0].Type != audit.EventAuthLoginFailed {
		t.Fatalf("events %+v", spy.events)
	}
	et, _ := audit.Lookup(audit.EventAuthLoginFailed)
	if err := new(audittest.Checker).Check(et.Schema, spy.events[0].Details); err != nil {
		t.Fatalf("the event breaks its schema: %v", err)
	}
	var d map[string]any
	if err := json.Unmarshal(spy.events[0].Details, &d); err != nil {
		t.Fatal(err)
	}
	return d, f
}
