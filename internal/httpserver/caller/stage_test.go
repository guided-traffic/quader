package caller_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
)

func newTestRouter(pattern string, h http.HandlerFunc) *httpserver.Router {
	r := httpserver.NewClientRouter()
	r.HandleFunc(pattern, h)
	return r
}

func TestAuthenticationStage(t *testing.T) {
	t.Run("R-ARCH-005 a credential that is present but invalid answers 401 before the handler, and AuthFailed learns it", func(t *testing.T) {
		called := false
		var failed error
		router := newTestRouter("GET /x", func(http.ResponseWriter, *http.Request) { called = true })
		h := httpserver.Chain{Router: router, Authenticate: caller.Stage(func(*http.Request) (caller.Principal, error) {
			return caller.Principal{}, errs.E(errs.Unauthenticated, errs.CodeUnauthenticated, "The credential is not valid.", errs.WithChallenge("Bearer"))
		}), AuthFailed: func(_ *http.Request, err error) { failed = err }}.Handler()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/x", nil))
		if w.Code != 401 || called || w.Header().Get("WWW-Authenticate") != "Bearer" {
			t.Fatalf("status %d called %v challenge %q", w.Code, called, w.Header().Get("WWW-Authenticate"))
		}
		if failed == nil {
			t.Fatal("AuthFailed did not learn the refusal")
		}
	})

	t.Run("R-ARCH-005 the handler sees the principal and the resolved request info", func(t *testing.T) {
		res, _ := httpserver.NewResolver(nil, "https://quader.example.com", nil)
		router := newTestRouter("GET /x", func(w http.ResponseWriter, r *http.Request) {
			if p := caller.PrincipalFrom(r.Context()); p.Name != "alice" {
				t.Errorf("principal = %+v", p)
			}
			if i := httpserver.InfoFrom(r.Context()); i.BaseURL != "https://quader.example.com" || i.Client.String() != "192.0.2.1" {
				t.Errorf("info = %+v", i)
			}
		})
		h := httpserver.Chain{Router: router, Resolver: res, Authenticate: caller.Stage(func(*http.Request) (caller.Principal, error) {
			return caller.Principal{Name: "alice"}, nil
		})}.Handler()
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/x", nil)) // httptest peer is 192.0.2.1
	})

	t.Run("R-ARCH-005 without an authenticator the caller is anonymous and a stage before learns it", func(t *testing.T) {
		var noted caller.Principal
		router := newTestRouter("GET /x", func(_ http.ResponseWriter, r *http.Request) {
			if p := caller.PrincipalFrom(r.Context()); !p.Anonymous {
				t.Errorf("principal = %+v", p)
			}
		})
		note := func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				next.ServeHTTP(w, r.WithContext(caller.WithPrincipalNote(r.Context(), func(p caller.Principal) { noted = p })))
			})
		}
		h := note(httpserver.Chain{Router: router, Authenticate: caller.Stage(nil)}.Handler())
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/x", nil))
		if w.Code != 200 || !noted.Anonymous {
			t.Fatalf("status %d, noted %+v", w.Code, noted)
		}
	})

	t.Run("R-ARCH-034 the request info carries the time the chain received the request, before authentication", func(t *testing.T) {
		var authAt, received time.Time
		router := newTestRouter("GET /x", func(_ http.ResponseWriter, r *http.Request) { received = httpserver.InfoFrom(r.Context()).Received })
		h := httpserver.Chain{Router: router, Authenticate: caller.Stage(func(*http.Request) (caller.Principal, error) {
			authAt = time.Now()
			time.Sleep(20 * time.Millisecond) // a token lookup that waits for the database
			return caller.Principal{Name: "alice"}, nil
		})}.Handler()
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/x", nil))
		if received.IsZero() || received.After(authAt) {
			t.Fatalf("Received = %v, authentication started %v: want a time before the authentication", received, authAt)
		}
	})

	t.Run("R-OPS-002 X-Quader-Replica follows server.replica_header", func(t *testing.T) {
		router := newTestRouter("GET /x", func(http.ResponseWriter, *http.Request) {})
		authed := caller.Stage(func(r *http.Request) (caller.Principal, error) {
			if r.Header.Get("Authorization") != "" {
				return caller.Principal{Name: "alice"}, nil
			}
			return caller.Principal{Anonymous: true}, nil
		})
		cases := []struct {
			mode        string
			auth, anon  string
			anonMissing string
		}{
			{httpserver.ReplicaAuthenticated, "quader-web-1", "", "/nope"},
			{httpserver.ReplicaAlways, "quader-web-1", "quader-web-1", "/nope"},
			{httpserver.ReplicaNever, "", "", "/nope"},
		}
		for _, c := range cases {
			h := httpserver.Chain{Router: router, Authenticate: authed, Replica: "quader-web-1", ReplicaHeader: c.mode}.Handler()
			req := httptest.NewRequest("GET", "/x", nil)
			req.Header.Set("Authorization", "Bearer x")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if got := w.Header().Get(httpserver.HeaderReplica); got != c.auth {
				t.Errorf("%s authenticated: %q, want %q", c.mode, got, c.auth)
			}
			w = httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", "/x", nil))
			if got := w.Header().Get(httpserver.HeaderReplica); got != c.anon {
				t.Errorf("%s anonymous: %q, want %q", c.mode, got, c.anon)
			}
			w = httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", c.anonMissing, nil))
			if c.mode == httpserver.ReplicaAlways && w.Header().Get(httpserver.HeaderReplica) == "" {
				t.Errorf("always: a 404 must carry the header too")
			}
		}
	})
}
