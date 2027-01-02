package registry

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/api/bastionmark"
	"github.com/guided-traffic/quader/internal/auth"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/maintest"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/oci"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"
)

// The main installation's side of the registry root through a Bastion (bastion.md R-BAS-051): the tests carry the decisions'
// IDs, since the requirement is proven once the Bastion's side forwards /v2/.

// noBody fails the test when the request's body is read.
type noBody struct{ t *testing.T }

func (b noBody) Read([]byte) (int, error) {
	b.t.Error("the body of a refused write was read")
	return 0, io.EOF
}

// markedChain serves the token service and the catalog behind the Mark stage and a stand-in for the recognition: a request
// with X-Test-Forward is a forward of the Bastion edge-1, any other an ordinary request. The chain's authentication sees every request as anonymous, as the stage sees /v2/_token (the token service
// presents the credential itself).
func markedChain(t *testing.T, tok *Token, cat *Catalog) http.Handler {
	t.Helper()
	return markedChainWith(t, tok, cat, func(*http.Request) (httpcaller.Principal, error) { return httpcaller.AnonymousPrincipal(), nil })
}

// markedChainWith is markedChain with the chain's authentication stage authenticate.
func markedChainWith(t *testing.T, tok *Token, cat *Catalog, authenticate func(*http.Request) (httpcaller.Principal, error)) http.Handler {
	t.Helper()
	return markedChainOf(tok, cat, authenticate, bastionmark.Options{})
}

// markedChainOf is markedChainWith with the options o of the marking.
func markedChainOf(tok *Token, cat *Catalog, authenticate func(*http.Request) (httpcaller.Principal, error), o bastionmark.Options) http.Handler {
	router := httpserver.NewClientRouter()
	router.Handle("/v2/_token", tok)
	router.Handle("/v2/_catalog", cat)
	marker := bastionmark.New(o)
	return httpserver.Chain{
		Router:       router,
		Authenticate: httpcaller.Stage(authenticate),
		Bastion: func(next http.Handler) http.Handler {
			next = marker.Stage()(next)
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				rec := bastionmain.Recognition{Bastion: "edge-1", Interface: iface.InterfaceVersion}
				if r.Header.Get("X-Test-Forward") == "" {
					next.ServeHTTP(w, r)
					return
				}
				next.ServeHTTP(w, r.WithContext(bastionmain.WithRecognition(r.Context(), rec)))
			})
		},
	}.Handler()
}

// noNames is a data port that holds no image name.
type noNames struct{}

func (noNames) CatalogNames(context.Context, int64, string, int) ([]string, error) { return nil, nil }

func catalogOf(t *testing.T) *Catalog {
	t.Helper()
	c, err := NewCatalog(CatalogOptions{
		Repos: repos{}, Decider: decider{}, Store: noNames{}, Format: "oci", Documents: NewDocuments(oci.New()), WriteError: writeError,
		Bound: func(*http.Request) (qname.Repo, bool, error) { return qname.Repo{}, false, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// TestR_BAS_051_TheTokenServiceAndTheCatalogTellTheMarkingTheirKind: below /v2/ the token service and the catalog tell the
// marking stage their route before they authenticate or read a body. The token service's POST is a read route that takes a
// body, which a Bastion forwards with its form (the format table's readWithBody, R-BAS-095); a forward of a method neither route
// answers gets the route's own 405 without its body being read. A token answer is pass, never kept, and names the
// caller the service accepted (Q-BAS-187); a refused credential is invalid; the catalog is pass.
func TestR_BAS_051_TheTokenServiceAndTheCatalogTellTheMarkingTheirKind(t *testing.T) {
	f := newFixture(t, false)
	f.allow[aliceID+" web/docker-local app read"] = true
	h := markedChain(t, f.h, catalogOf(t))
	do := func(method, target string, body io.Reader, hdr ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, target, body)
		for i := 0; i+1 < len(hdr); i += 2 {
			r.Header.Set(hdr[i], hdr[i+1])
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	marking := func(t *testing.T, w *httptest.ResponseRecorder) iface.Marking {
		t.Helper()
		m, ok, err := iface.ParseMarking(w.Header())
		if !ok || err != nil {
			t.Fatalf("no marking (%v): %v", err, w.Header())
		}
		return m
	}

	t.Run("the real request with the form is served and names the caller", func(t *testing.T) {
		form := url.Values{"grant_type": {"password"}, "username": {"ci"}, "password": {f.pat}, "scope": {"repository:web/docker-local/app:pull"}}
		w := do(http.MethodPost, "/v2/_token", strings.NewReader(form.Encode()), "X-Test-Forward", "1", "Content-Type", "application/x-www-form-urlencoded")
		mk := marking(t, w)
		want := "token=t1; principal=" + aliceID + "; expires=" + strconv.FormatInt(f.expires.Unix(), 10)
		if w.Code != http.StatusOK || mk.Class != iface.ClassPass || mk.Repository != "" || w.Header().Get(iface.HeaderSubject) != want {
			t.Fatalf("%d %v", w.Code, w.Header())
		}
	})
	t.Run("a GET with Basic credentials names the caller, a refused one is invalid", func(t *testing.T) {
		w := do(http.MethodGet, "/v2/_token?scope="+url.QueryEscape("repository:web/docker-local/app:pull"), nil, "X-Test-Forward", "1", "Authorization", basic(f.pat))
		if w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get(iface.HeaderSubject), "token=t1; principal="+aliceID) {
			t.Fatalf("%d %v", w.Code, w.Header())
		}
		w = do(http.MethodGet, "/v2/_token", nil, "X-Test-Forward", "1", "Authorization", basic("qdr_pat_nottheone"))
		if w.Code != http.StatusUnauthorized || w.Header().Get(iface.HeaderSubject) != "invalid" {
			t.Fatalf("%d %v", w.Code, w.Header())
		}
	})
	t.Run("a forward of another method gets the route's 405", func(t *testing.T) {
		for _, target := range []string{"/v2/_token", "/v2/_catalog"} {
			w := do(http.MethodPut, target, noBody{t}, "X-Test-Forward", "1")
			if w.Code != http.StatusMethodNotAllowed {
				t.Errorf("%s: %d %v", target, w.Code, w.Header())
			}
		}
		if w := do(http.MethodPost, "/v2/_catalog", noBody{t}, "X-Test-Forward", "1"); w.Code != http.StatusMethodNotAllowed {
			t.Errorf("POST /v2/_catalog: %d", w.Code)
		}
	})
	t.Run("the catalog is pass", func(t *testing.T) {
		w := do(http.MethodGet, "/v2/_catalog", nil, "X-Test-Forward", "1")
		if mk := marking(t, w); w.Code != http.StatusOK || mk.Class != iface.ClassPass || mk.Repository != "" || mk.Subject.Kind != iface.SubjectAnonymous {
			t.Fatalf("%d %v", w.Code, w.Header())
		}
	})
	t.Run("an ordinary request is served as before and carries no marking", func(t *testing.T) {
		w := do(http.MethodGet, "/v2/_token", nil, "Authorization", basic(f.pat))
		if w.Code != http.StatusOK || w.Header().Get(iface.HeaderClass) != "" {
			t.Fatalf("%d %v", w.Code, w.Header())
		}
	})
}

// refusingTokens is a token store that answers every lookup with err.
type refusingTokens struct{ err error }

func (r refusingTokens) Validate(context.Context, string) (token.Info, error) {
	return token.Info{}, r.err
}

// TestR_BAS_013_TheTokenServiceStatesInvalidOnItsVerdictOnly: with the real authentication stage in the chain and behind the token
// service, a rejected token is a 401 stating invalid, by GET and by the form. A throttled address and a failing token store answer
// before that verdict and state the chain's caller, the anonymous one; the catalog, which the chain's stage authenticates, states
// invalid on all three.
func TestR_BAS_013_TheTokenServiceStatesInvalidOnItsVerdictOnly(t *testing.T) {
	for _, c := range []struct {
		name            string
		err             error
		status          int
		service, others string
	}{
		{"an unknown token", token.ErrUnknown, http.StatusUnauthorized, "invalid", "invalid"},
		{"a throttled address", &token.ThrottledError{RetryAfter: time.Minute}, http.StatusTooManyRequests, "anonymous", "invalid"},
		{"a failing token store", errors.New("connection refused"), http.StatusServiceUnavailable, "anonymous", "invalid"},
	} {
		f := newFixture(t, false)
		stage := auth.New(auth.Options{Tokens: refusingTokens{c.err}, BasicEnabled: true})
		rules := auth.EndpointRules{Name: "default", Anonymous: true}
		f.h.o.Authenticate = func(r *http.Request, p auth.Presented) (httpcaller.Principal, error) {
			_, err := stage.AuthenticateTokenRequest(r, rules, p)
			return httpcaller.Principal{}, err
		}
		h := markedChainWith(t, f.h, catalogOf(t), func(r *http.Request) (httpcaller.Principal, error) {
			_, err := stage.Authenticate(r, rules)
			return httpcaller.AnonymousPrincipal(), err
		})
		ask := func(r *http.Request, want string) {
			t.Helper()
			r.Header.Set("X-Test-Forward", "1")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != c.status || w.Header().Get(iface.HeaderSubject) != want {
				t.Errorf("%s, %s %s: %d, subject %q, want %d and %s", c.name, r.Method, r.URL.Path, w.Code, w.Header().Get(iface.HeaderSubject), c.status, want)
			}
		}
		get := httptest.NewRequest(http.MethodGet, "/v2/_token", nil)
		get.Header.Set("Authorization", basic(f.pat))
		ask(get, c.service)
		form := url.Values{"grant_type": {"password"}, "username": {"u"}, "password": {f.pat}}
		post := httptest.NewRequest(http.MethodPost, "/v2/_token", strings.NewReader(form.Encode()))
		post.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		ask(post, c.service)
		catalog := httptest.NewRequest(http.MethodGet, "/v2/_catalog", nil)
		catalog.Header.Set("Authorization", basic(f.pat))
		ask(catalog, c.others)
	}
}

// oneBastion knows one Bastion token.
type oneBastion struct{}

const theBST = "qdr_bst_registryregistryregistryregistry"

func (oneBastion) Authenticate(_ context.Context, raw string, _ bastionmain.AuthRequest) (bastionmain.BastionToken, error) {
	if raw != theBST {
		return bastionmain.BastionToken{}, bastionmain.ErrTokenInvalid
	}
	return bastionmain.BastionToken{TokenID: "t-bst", BastionID: "b-1", Name: "partners", ExpiresAt: time.Now().Add(time.Hour)}, nil
}

// TestR_BAS_051_ABastionsHostReachesTheTokenServicesServiceCheck establishes that the token service, reached by a forward,
// checks service against the Bastion's host (R-BAS-051): the recognition re-derives the forwarded headers of a recognized
// request with the Bastion's egress trusted (R-BAS-017, the composition root's bastionForwarded), and the token service reads
// the response base URL the chain hands on. The Bastion's host is accepted and the main installation's own refused; the same
// headers without a Bastion token count for nothing, and the main installation's host stays the service.
func TestR_BAS_051_ABastionsHostReachesTheTokenServicesServiceCheck(t *testing.T) {
	const egress, caller = "198.51.100.20", "203.0.113.7"
	f := newFixture(t, false)
	main, err := httpserver.NewResolver(nil, "https://quader.example.com", []string{"https://packages.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	withEgress, err := httpserver.NewResolver([]string{egress + "/32"}, "https://quader.example.com", []string{"https://packages.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	router := httpserver.NewClientRouter()
	router.Handle("/v2/_token", f.h)
	h := httpserver.Chain{
		Router: router, Resolver: main,
		Authenticate: httpcaller.Stage(func(*http.Request) (httpcaller.Principal, error) { return httpcaller.AnonymousPrincipal(), nil }),
		Bastion: bastionmain.Stages{
			Recognize: bastionmain.Recognize(bastionmain.RecognizeOptions{
				Tokens: oneBastion{}, Formats: maintest.Formats,
				Forwarded: func(r *http.Request) context.Context {
					return httpserver.WithResolved(r.Context(), withEgress.Resolve(r))
				},
				Problem: func(w http.ResponseWriter, r *http.Request, err error) { errs.Write(w, r, err, "", nil) },
			}),
			Mark: bastionmark.New(bastionmark.Options{}).Stage(),
		}.Chain(),
	}.Handler()
	token := func(service string, bastion bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "http://quader.example.com/v2/_token?service="+service, nil)
		r.RemoteAddr = egress + ":40000"
		r.Header.Set("Authorization", basic(f.pat))
		r.Header.Set("X-Forwarded-For", caller)
		r.Header.Set("X-Forwarded-Proto", "https")
		r.Header.Set("X-Forwarded-Host", "packages.example.com")
		if bastion {
			r.Header.Set(iface.HeaderAuthorization, "Bearer "+theBST)
			r.Header.Set(iface.HeaderInterface, strconv.Itoa(iface.InterfaceVersion))
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := token("packages.example.com", true); w.Code != http.StatusOK {
		t.Fatalf("the Bastion's host through a recognized forward: %d %s", w.Code, w.Body)
	}
	if w := token("quader.example.com", true); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "This token service serves packages.example.com") {
		t.Fatalf("the main installation's host through a Bastion: %d %s", w.Code, w.Body)
	}
	if w := token("packages.example.com", false); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "serves quader.example.com") {
		t.Fatalf("the forwarded host without a Bastion token: %d %s", w.Code, w.Body)
	}
}

// countedForwards records what the marking counts of the forwards: the names of repositories and how many credentials were refused.
type countedForwards struct {
	names   []string
	refused int
}

func (*countedForwards) BytesOf(bastionmain.Recognition) *atomic.Int64 { return nil }
func (c *countedForwards) CredentialRefused(bastionmain.Recognition)   { c.refused++ }
func (c *countedForwards) NotDistributed(_ bastionmain.Recognition, name qname.Repo) {
	c.names = append(c.names, name.String())
}

// TestR_BAS_9350_ATokenRequestCountsWhatItAsksFor: the token service answers 200 for a scope it leaves out of the grant, so the names of the
// scopes count by what the Bastion distributes and not by the answer. A login it refuses counts as a refused credential, with Basic and with
// the form; a request without one is challenged and counts nothing.
func TestR_BAS_9350_ATokenRequestCountsWhatItAsksFor(t *testing.T) {
	f := newFixture(t, false)
	counted := &countedForwards{}
	h := markedChainOf(f.h, catalogOf(t), func(*http.Request) (httpcaller.Principal, error) { return httpcaller.AnonymousPrincipal(), nil }, bastionmark.Options{
		Watch: counted, Distributes: func(_ string, key qname.Repo) bool { return key == local },
	})
	scopes := "?scope=" + url.QueryEscape("repository:web/nope/app:pull repository:web/docker-local/app:pull registry:catalog:*")
	form := func(password string) io.Reader {
		return strings.NewReader(url.Values{"grant_type": {"password"}, "username": {"ci"}, "password": {password}}.Encode())
	}
	for name, c := range map[string]struct {
		method, query, authorization string
		body                         io.Reader
		code, refused                int
		names                        []string
	}{
		"a login that is accepted":  {method: http.MethodGet, query: scopes, authorization: basic(f.pat), code: 200, names: []string{"web/nope"}},
		"a login that is refused":   {method: http.MethodGet, query: scopes, authorization: basic("qdr_pat_nottheone"), code: 401, refused: 1},
		"a request without a login": {method: http.MethodGet, query: scopes, code: 401},
		"a form that is accepted":   {method: http.MethodPost, body: form(f.pat), code: 200},
		"a form that is refused":    {method: http.MethodPost, body: form("qdr_pat_nottheone"), code: 401, refused: 1},
	} {
		t.Run(name, func(t *testing.T) {
			*counted = countedForwards{}
			r := httptest.NewRequest(c.method, "/v2/_token"+c.query, c.body)
			r.Header.Set("X-Test-Forward", "1")
			if c.authorization != "" {
				r.Header.Set("Authorization", c.authorization)
			}
			if c.body != nil {
				r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != c.code || counted.refused != c.refused || !slices.Equal(counted.names, c.names) {
				t.Fatalf("%d, counted %+v, want %d, %d refused and %v", w.Code, *counted, c.code, c.refused, c.names)
			}
		})
	}
}
