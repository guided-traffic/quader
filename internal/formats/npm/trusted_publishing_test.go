package npm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// fakeExchange is the core's trusted-publishing exchange: it records the exchanges, accepts one ID token and refuses every address
// once limited is set.
type fakeExchange struct {
	idToken string
	limited bool
	seen    []formats.TrustedExchange
}

func (x *fakeExchange) Admit(context.Context, *http.Request) error {
	if x.limited {
		return errs.E(errs.RateLimited, errs.CodeRateLimited, "slow down", errs.WithRetryAfter(time.Second))
	}
	return nil
}

func (x *fakeExchange) Audience() string { return "" }

func (x *fakeExchange) Exchange(_ context.Context, _ *http.Request, p formats.TrustedExchange) (formats.TrustedToken, error) {
	x.seen = append(x.seen, p)
	if p.IDToken != x.idToken {
		return formats.TrustedToken{}, errs.E(errs.Unauthenticated, errs.CodeUnauthenticated, "no")
	}
	return formats.TrustedToken{Token: "qdr_cit_for_" + p.Package, ExpiresIn: p.TTL}, nil
}

func TestR_NPM_022_BothExchangeRoutesRunOneHandler(t *testing.T) {
	f := New()
	x := &fakeExchange{idToken: "id.token.sig"}
	mux := func(cfg config.NPMTrustedPublishing) *http.ServeMux {
		m := http.NewServeMux()
		h := f.ExchangeHandler(x, cfg)
		m.Handle(HostRootExchangePattern, h)
		m.Handle(RegistryExchangePattern, h)
		return m
	}
	on := mux(config.NPMTrustedPublishing{Enabled: true, TokenTTL: 15 * time.Minute})
	post := func(m *http.ServeMux, path string, hdr ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "http://quader.test"+path, nil)
		for i := 0; i+1 < len(hdr); i += 2 {
			r.Header.Set(hdr[i], hdr[i+1])
		}
		w := httptest.NewRecorder()
		m.ServeHTTP(w, r)
		return w
	}
	const op = "/-/npm/v1/oidc/token/exchange/package/"
	for route, prefix := range map[string]string{"host root": "", "registry URL": "/api/npm/web/npm-all"} {
		t.Run(route+": the token answers 201 for the canonical name, the scope separator as / or %2f", func(t *testing.T) {
			for _, n := range []string{"@acme%2fui", "@acme/ui"} {
				x.seen = nil
				w := post(on, prefix+op+n, "Authorization", "Bearer id.token.sig")
				var b map[string]string
				if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &b) != nil || b["token"] != "qdr_cit_for_@acme/ui" || w.Header().Get("Cache-Control") != "no-store" {
					t.Fatalf("%s: %d %s %v", n, w.Code, w.Body.String(), w.Header())
				}
				if len(x.seen) != 1 || x.seen[0] != (formats.TrustedExchange{Format: ID, Package: "@acme/ui", IDToken: "id.token.sig", TTL: 15 * time.Minute}) {
					t.Fatalf("%s: exchanges %+v", n, x.seen)
				}
			}
		})
		t.Run(route+": a name that is no new name answers 400 and asks the exchange nothing", func(t *testing.T) {
			x.seen = nil
			for _, n := range []string{"@acme%2F*", "Left-Pad", "@acme%2f.ui", "@acme", "left-pad/extra"} {
				if w := post(on, prefix+op+n, "Authorization", "Bearer id.token.sig"); w.Code != 400 || errorBodyOf(t, w).Code != errs.CodeNPMInvalidName {
					t.Fatalf("%s: %d %s", n, w.Code, w.Body.String())
				}
			}
			if len(x.seen) != 0 {
				t.Fatalf("exchanges %+v", x.seen)
			}
		})
		t.Run(route+": without an ID token the answer is 401, with a refused one the exchange's 401", func(t *testing.T) {
			for _, hdr := range [][]string{nil, {"Authorization", "Basic dXNlcjpwYXNz"}, {"Authorization", "Bearer other"}} {
				if w := post(on, prefix+op+"left-pad", hdr...); w.Code != 401 {
					t.Fatalf("%v: %d %s", hdr, w.Code, w.Body.String())
				}
			}
		})
		t.Run(route+": the address limiter runs before the name is read", func(t *testing.T) {
			x.limited = true
			defer func() { x.limited = false }()
			if w := post(on, prefix+op+"@acme%2F*"); w.Code != 429 || w.Header().Get("Retry-After") == "" {
				t.Fatalf("%d %s %v", w.Code, w.Body.String(), w.Header())
			}
		})
	}
	t.Run("switched off, the host root answers 404 and the registry URL 501, and the exchange is not asked", func(t *testing.T) {
		x.seen = nil
		off := mux(config.NPMTrustedPublishing{TokenTTL: 15 * time.Minute})
		if w := post(off, op+"left-pad", "Authorization", "Bearer id.token.sig"); w.Code != 404 {
			t.Fatalf("host root: %d %s", w.Code, w.Body.String())
		}
		if w := post(off, "/api/npm/web/npm-all"+op+"left-pad", "Authorization", "Bearer id.token.sig"); w.Code != 501 {
			t.Fatalf("registry URL: %d %s", w.Code, w.Body.String())
		}
		if len(x.seen) != 0 {
			t.Fatalf("exchanges %+v", x.seen)
		}
	})
}
