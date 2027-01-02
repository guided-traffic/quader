package login

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/oidc"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
)

// The HTTP level of the browser login without a database: what the edge parses,
// checks and writes. The flows that need the providers, the session store and
// PostgreSQL are in test/integration/login.

// handler is the edge over a login service without providers or break-glass
// account, which answers what the edge asks of it for an unknown provider and a
// disabled local login.
func handler() *Handler {
	return New(&oidc.Service{}, nil, Options{
		ClientAddr: func(*http.Request) string { return "192.0.2.1" },
		Origin:     func(*http.Request) string { return "https://quader.test" },
	})
}

func problemOf(t *testing.T, rec *httptest.ResponseRecorder) (int, string) {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/problem+json") {
		t.Fatalf("content type %q, want application/problem+json (body %s)", ct, rec.Body)
	}
	var p struct {
		Status int    `json:"status"`
		Code   string `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	return p.Status, p.Code
}

func TestR_AUTH_005_UnknownProviderIsA404Problem(t *testing.T) {
	h := handler()
	mux := http.NewServeMux()
	mux.HandleFunc(RouteStart, h.HandleStart)
	mux.HandleFunc(RouteCallback, h.HandleCallback)
	for _, path := range []string{"/auth/oidc/nowhere/start", "/auth/oidc/nowhere/callback?state=x&code=y"} {
		t.Run("R-AUTH-005 R-AUTH-006 GET "+path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			status, code := problemOf(t, rec)
			if rec.Code != http.StatusNotFound || status != http.StatusNotFound || code != errs.CodeNotFound {
				t.Fatalf("%d %d %q", rec.Code, status, code)
			}
			if rec.Header().Get("Set-Cookie") != "" {
				t.Fatalf("a request for an unknown provider set a cookie: %q", rec.Header().Get("Set-Cookie"))
			}
		})
	}
}

func TestR_AUTH_014_LocalLoginEdge(t *testing.T) {
	h := handler()
	post := func(mut func(*http.Request), body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/auth/local/login", strings.NewReader(body))
		if mut != nil {
			mut(r)
		}
		rec := httptest.NewRecorder()
		h.HandleLocalLogin(rec, r)
		return rec
	}

	t.Run("R-AUTH-012 R-AUTH-014 a request from another origin is refused with csrf_failed", func(t *testing.T) {
		rec := post(func(r *http.Request) { r.Header.Set("Origin", "https://evil.test") }, `{}`)
		if status, code := problemOf(t, rec); rec.Code != http.StatusForbidden || status != 403 || code != errs.CodeCSRFFailed {
			t.Fatalf("%d %d %q", rec.Code, status, code)
		}
	})

	t.Run("R-AUTH-012 R-AUTH-014 a request with neither Origin nor Sec-Fetch-Site is refused with csrf_failed", func(t *testing.T) {
		rec := post(nil, `{}`)
		if _, code := problemOf(t, rec); rec.Code != http.StatusForbidden || code != errs.CodeCSRFFailed {
			t.Fatalf("%d %q", rec.Code, code)
		}
	})

	t.Run("R-AUTH-014 a disabled local login answers 403 local_login_disabled before the body is read", func(t *testing.T) {
		rec := post(func(r *http.Request) { r.Header.Set("Origin", "https://quader.test") }, `not json`)
		if _, code := problemOf(t, rec); rec.Code != http.StatusForbidden || code != errs.CodeLocalLoginDisabled {
			t.Fatalf("%d %q", rec.Code, code)
		}
		if rec.Header().Get("Set-Cookie") != "" {
			t.Fatalf("a refused login set a cookie: %q", rec.Header().Get("Set-Cookie"))
		}
	})
}

func TestR_AUTH_048_LocalChallengeEdge(t *testing.T) {
	h := handler()
	post := func(origin string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/auth/local/challenge", nil)
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		rec := httptest.NewRecorder()
		h.HandleLocalChallenge(rec, r)
		return rec
	}
	t.Run("R-AUTH-048 R-AUTH-012 a challenge for another origin, or for none, is refused with csrf_failed", func(t *testing.T) {
		for _, origin := range []string{"https://evil.test", ""} {
			if rec := post(origin); rec.Code != http.StatusForbidden {
				t.Fatalf("%q: %d", origin, rec.Code)
			} else if _, code := problemOf(t, rec); code != errs.CodeCSRFFailed {
				t.Fatalf("%q: %s", origin, code)
			}
		}
	})
	t.Run("R-AUTH-048 a disabled local login answers 403 local_login_disabled and sets no cookie", func(t *testing.T) {
		rec := post("https://quader.test")
		if _, code := problemOf(t, rec); rec.Code != http.StatusForbidden || code != errs.CodeLocalLoginDisabled {
			t.Fatalf("%d %q", rec.Code, code)
		}
		if rec.Header().Get("Set-Cookie") != "" {
			t.Fatalf("a refused challenge set a cookie: %q", rec.Header().Get("Set-Cookie"))
		}
	})
	t.Run("R-AUTH-048 a sign-in that presents a challenge cookie removes it, whatever its answer", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "/auth/local/login", strings.NewReader(`{}`))
		r.Header.Set("Origin", "https://quader.test")
		r.AddCookie(&http.Cookie{Name: oidc.ChallengeCookieName, Value: "k1:abc"})
		rec := httptest.NewRecorder()
		h.HandleLocalLogin(rec, r)
		if c := rec.Header().Get("Set-Cookie"); !strings.Contains(c, oidc.ChallengeCookieName+"=;") || !strings.Contains(c, "Max-Age=0") {
			t.Fatalf("Set-Cookie %q", c)
		}
	})
}

// TestR_AUTH_006_AFailedRequestToTheProviderSaysWhoseTheFaultIs: the error page of a token or userinfo request that failed says in the
// visitor's language whether the provider refused Quader, gave no usable answer or was not asked, leads to the audit log and shows the
// request ID its event carries; another reason shows none. Unit, no network; milliseconds.
func TestR_AUTH_006_AFailedRequestToTheProviderSaysWhoseTheFaultIs(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	page := func(f oidc.LoginFailure, accept string) string {
		r := httptest.NewRequest(http.MethodGet, "/auth/oidc/corp/callback", nil)
		r.Header.Set("Accept-Language", accept)
		rec := httptest.NewRecorder()
		router := httpserver.NewClientRouter()
		router.HandleFunc(RouteCallback, func(w http.ResponseWriter, r *http.Request) { writeErrorPage(w, r, &f, "") })
		httpserver.Chain{Router: router, TraceID: func(context.Context) string { return id }}.Handler().ServeHTTP(rec, r)
		return rec.Body.String()
	}
	for _, reason := range []string{oidc.ReasonTokenExchange, oidc.ReasonUserinfoFailed} {
		for _, c := range []struct {
			f      oidc.LoginFailure
			en, de string
		}{
			{oidc.LoginFailure{Refused: true}, "The identity provider did not accept Quader&#39;s request.", "Der Identitätsanbieter hat die Anfrage von Quader nicht angenommen."},
			{oidc.LoginFailure{Unasked: true}, "The fault is Quader&#39;s, not yours.", "Das liegt an Quader, nicht an Ihren Eingaben."},
			{oidc.LoginFailure{}, "Quader got no usable answer from the identity provider.", "Quader hat vom Identitätsanbieter keine brauchbare Antwort bekommen."},
		} {
			c.f.Reason, c.f.Provider = reason, true
			for accept, want := range map[string]string{"en": c.en, "de": c.de} {
				if body := page(c.f, accept); !strings.Contains(body, want) || !strings.Contains(body, `<code id="request-id">`+id+`</code>`) {
					t.Errorf("%+v in %s: want %q and the request ID in %s", c.f, accept, want, body)
				}
			}
		}
	}
	if body := page(oidc.LoginFailure{Reason: oidc.ReasonFlowExpired}, "en"); strings.Contains(body, "request-id") {
		t.Errorf("an expired flow, which has no more to look up, shows a request ID: %s", body)
	}
}

func TestR_AUTH_006_ErrorPage(t *testing.T) {
	cases := []struct {
		name string
		f    oidc.LoginFailure
		want int
	}{
		{"a failure of the browser or the user is 400", oidc.LoginFailure{Reason: oidc.ReasonFlowExpired}, http.StatusBadRequest},
		{"a failure of the provider is 502", oidc.LoginFailure{Reason: oidc.ReasonTokenExchange, Provider: true}, http.StatusBadGateway},
		{"a dependency of quader that did not answer is 503", oidc.LoginFailure{Reason: oidc.ReasonUnavailable, Unavailable: true}, http.StatusServiceUnavailable},
		{"a failed provisioning is 500", oidc.LoginFailure{Reason: oidc.ReasonProvisioningFailed}, http.StatusInternalServerError},
	}
	for _, c := range cases {
		t.Run("R-AUTH-006 "+c.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			writeErrorPage(rec, httptest.NewRequest(http.MethodGet, "/auth/oidc/corp/callback", nil), &c.f, "")
			if rec.Code != c.want {
				t.Fatalf("status %d, want %d", rec.Code, c.want)
			}
			if !strings.Contains(rec.Body.String(), `<code id="reason">`+c.f.Reason+`</code>`) {
				t.Fatalf("the page does not show the reason: %s", rec.Body)
			}
		})
	}

	t.Run("R-AUTH-006 R-AUTH-012 the page escapes the provider's text and keeps out of frames and caches", func(t *testing.T) {
		rec := httptest.NewRecorder()
		writeErrorPage(rec, httptest.NewRequest(http.MethodGet, "/auth/oidc/corp/callback", nil),
			&oidc.LoginFailure{Reason: oidc.ReasonIDPError, Provider: true, Detail: `<script>alert(1)</script>`}, "")
		body := rec.Body.String()
		if strings.Contains(body, "<script>") || !strings.Contains(body, "&lt;script&gt;") {
			t.Fatalf("the provider's text is not escaped: %s", body)
		}
		h := rec.Header()
		if h.Get("X-Frame-Options") != "DENY" || h.Get("Cache-Control") != "no-store" ||
			!strings.Contains(h.Get("Content-Security-Policy"), "frame-ancestors 'none'") ||
			!strings.HasPrefix(h.Get("Content-Type"), "text/html") {
			t.Fatalf("headers %v", h)
		}
	})

	t.Run("R-AUTH-007 a pending link the sign-in may not claim says what to do, in the visitor's language", func(t *testing.T) {
		f := &oidc.LoginFailure{Reason: oidc.ReasonPendingLinkUnverified}
		for _, c := range []struct{ accept, installation, lang, sentence string }{
			{"", "", "en", "Verify your address at the identity provider"},
			{"de-DE,de;q=0.9,en;q=0.5", "", "de", "Bestätigen Sie Ihre Adresse beim Identitätsanbieter"},
			{"fr", "", "en", "ask an administrator to link your account"},
			{"fr", "de", "de", "Bestätigen Sie Ihre Adresse beim Identitätsanbieter"},
			{"en", "de", "en", "Verify your address at the identity provider"},
		} {
			r := httptest.NewRequest(http.MethodGet, "/auth/oidc/corp/callback", nil)
			r.Header.Set("Accept-Language", c.accept)
			rec := httptest.NewRecorder()
			writeErrorPage(rec, r, f, c.installation)
			body := rec.Body.String()
			if rec.Code != http.StatusBadRequest || !strings.Contains(body, `<html lang="`+c.lang+`">`) || !strings.Contains(body, c.sentence) ||
				!strings.Contains(body, `<code id="reason">pending_link_unverified</code>`) || rec.Header().Get("Content-Language") != c.lang {
				t.Fatalf("Accept-Language %q: %d %s", c.accept, rec.Code, body)
			}
		}
		rec := httptest.NewRecorder()
		writeErrorPage(rec, httptest.NewRequest(http.MethodGet, "/auth/oidc/corp/callback", nil), &oidc.LoginFailure{Reason: oidc.ReasonUsernameTaken}, "")
		if strings.Contains(rec.Body.String(), `id="hint"`) {
			t.Fatalf("a taken name got the pending link's sentence: %s", rec.Body)
		}
	})
}
