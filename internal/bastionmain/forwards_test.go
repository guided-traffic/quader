package bastionmain

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/guided-traffic/quader/internal/auth"
	"github.com/guided-traffic/quader/internal/bastion/forwardable"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/maintest"
	"github.com/guided-traffic/quader/internal/errs"
)

// refusedCases are the cases both sides judge a forward by (internal/bastion/forwardable).
const refusedCases = "../bastion/forwardable/testdata/refused.txt"

// aForward is a forward with a valid Bastion token of this version.
func aForward(method, path string, h http.Header) *http.Request {
	r := httptest.NewRequest(method, "https://quader.example.com/", nil)
	r.URL.Path, r.URL.RawPath = unescaped(path), path
	for k, v := range h {
		r.Header[k] = v
	}
	r.Header.Set(iface.HeaderAuthorization, "Bearer "+tokValid)
	r.Header.Set(iface.HeaderInterface, version())
	return r
}

// apiKey is a header with the key of a NuGet push.
func apiKey(value string) http.Header {
	h := http.Header{}
	h.Set(auth.HeaderAPIKey, value)
	return h
}

// bindingOf answers every request with one binding.
func bindingOf(b forwardable.Binding) func(*http.Request) (forwardable.Binding, error) {
	return func(*http.Request) (forwardable.Binding, error) { return b, nil }
}

// refusal is the status and the code of each reason's answer.
var refusal = map[string]struct {
	status       int
	code, detail string
}{
	string(forwardable.ReasonPath):       {http.StatusNotFound, errs.CodeNotFound, "No route matches the request path."},
	string(forwardable.ReasonMethod):     {http.StatusForbidden, errs.CodeReadOnly, errs.ReadOnlyDetail},
	string(forwardable.ReasonCredential): {http.StatusBadRequest, errs.CodeInvalid, "The request carries a credential that a Bastion does not forward."},
}

// TestR_BAS_014_AForwardIsJudgedAsTheBastionJudgesIt: the recognition refuses a forward for what the Bastion's own classification
// refuses it, before any stage behind it runs, and serves what a Bastion forwards. The cases are the recorded ones; no body is read.
func TestR_BAS_014_AForwardIsJudgedAsTheBastionJudgesIt(t *testing.T) {
	_, cases := maintest.ForwardCases(t, refusedCases)
	for _, c := range cases {
		w, seen := run(t, RecognizeOptions{Tokens: &fakeTokens{}, Binding: bindingOf(c.Binding())}, aForward(c.Method, c.Path, c.Header()))
		if c.Verdict == maintest.ForwardServed {
			if seen == nil {
				t.Errorf("%s: a forward a Bastion sends was refused: %d %s", c.Name(), w.Code, w.Body)
			}
			continue
		}
		want := refusal[c.Verdict]
		if seen != nil {
			t.Errorf("%s: reached the stages behind the recognition, want %d %s", c.Name(), want.status, want.code)
			continue
		}
		if p := problem(t, w); w.Code != want.status || p["code"] != want.code || p["detail"] != want.detail {
			t.Errorf("%s: %d %v, want %d %s", c.Name(), w.Code, p, want.status, want.code)
		}
	}
}

// TestR_BAS_014_ACredentialNoBastionForwardsIsRefusedWhateverItsValue: the refusal names no value and does not depend on one, and the
// two names are the ones the authentication reads.
func TestR_BAS_014_ACredentialNoBastionForwardsIsRefusedWhateverItsValue(t *testing.T) {
	if forwardable.SessionCookie != auth.SessionCookie || forwardable.APIKeyHeader != auth.HeaderAPIKey {
		t.Fatalf("the classification names %q and %q, the authentication reads %q and %q",
			forwardable.SessionCookie, forwardable.APIKeyHeader, auth.SessionCookie, auth.HeaderAPIKey)
	}
	for _, c := range []struct{ method, path string }{
		{http.MethodPut, "/api/nuget/web/nuget-all/v3/package"}, {http.MethodGet, "/api/nuget/web/nuget-all/v3/index.json"},
	} {
		var first string
		for i, value := range []string{pat, "another"} {
			w, seen := run(t, RecognizeOptions{Tokens: &fakeTokens{}}, aForward(c.method, c.path, apiKey(value)))
			if seen != nil {
				t.Fatalf("%s %s reached the stages behind the recognition", c.method, c.path)
			}
			if i == 0 {
				first = w.Body.String()
			} else if w.Body.String() != first {
				t.Errorf("%s %s: %s, want %s", c.method, c.path, w.Body, first)
			}
		}
	}
}

// TestR_BAS_008_AnInterfaceRouteAnswersItsOwnSpellingAndMethod: a path below the interface's prefix that is none of its routes as spelled
// there answers 404, another method of a route 405 with the one it has; no handler runs for either.
func TestR_BAS_008_AnInterfaceRouteAnswersItsOwnSpellingAndMethod(t *testing.T) {
	for _, c := range []struct {
		method, path string
		status       int
		allow        string
	}{
		{http.MethodGet, iface.PathHandshake, http.StatusOK, ""},
		{http.MethodPost, iface.PathCheck, http.StatusOK, ""},
		{http.MethodGet, "/api/%761/bastion/handshake", http.StatusNotFound, ""},
		{http.MethodGet, "/api/v1/bastion/handshake/", http.StatusNotFound, ""},
		{http.MethodGet, "/api/v1/bastion/unknown", http.StatusNotFound, ""},
		{http.MethodGet, "/api/v1/bastion/catalogue/document", http.StatusNotFound, ""},
		{http.MethodHead, iface.PathHandshake, http.StatusMethodNotAllowed, http.MethodGet},
		{http.MethodPost, iface.PathFeed, http.StatusMethodNotAllowed, http.MethodGet},
		{http.MethodGet, iface.PathCheck, http.StatusMethodNotAllowed, http.MethodPost},
	} {
		r := aForward(c.method, c.path, nil)
		r.Header.Del(iface.HeaderAuthorization)
		r.Header.Set("Authorization", "Bearer "+tokValid)
		w, seen := run(t, RecognizeOptions{Tokens: &fakeTokens{}}, r)
		if w.Code != c.status || w.Header().Get("Allow") != c.allow || (seen != nil) != (c.status == http.StatusOK) {
			t.Errorf("%s %s: %d, Allow %q, handler reached %v; want %d, %q", c.method, c.path, w.Code, w.Header().Get("Allow"), seen != nil, c.status, c.allow)
		}
	}
}

// TestR_BAS_014_AForwardIsJudgedByTheBindingOfItsOwnHost: the binding is read of the request as the Bastion's forwarded headers resolve it,
// and only for a path it can decide. A binding that cannot be read passes the request on, for the dispatcher to answer, but for a path
// or a credential that no binding makes a Bastion's.
func TestR_BAS_014_AForwardIsJudgedByTheBindingOfItsOwnHost(t *testing.T) {
	type key struct{}
	asked := 0
	bound := RecognizeOptions{
		Tokens:    &fakeTokens{},
		Forwarded: func(r *http.Request) context.Context { return context.WithValue(r.Context(), key{}, true) },
		Binding: func(r *http.Request) (forwardable.Binding, error) {
			asked++
			if r.Context().Value(key{}) == nil {
				return forwardable.Binding{}, nil
			}
			return forwardable.Bind(maintest.BoundRepository, "oci", maintest.Formats()), nil
		},
	}
	if w, seen := run(t, bound, aForward(http.MethodGet, "/v2/app/manifests/1", nil)); seen == nil || asked != 1 {
		t.Errorf("a path of the bound repository: %d %s, the binding was read %d times", w.Code, w.Body, asked)
	}
	for _, path := range []string{"/api/npm/web/npm-all/lodash", "/files/web/raw-all/a", "/.well-known/other"} {
		run(t, bound, aForward(http.MethodGet, path, nil))
	}
	if asked != 1 {
		t.Errorf("the binding was read %d times, want once: it decides no other path", asked)
	}

	failing := RecognizeOptions{Tokens: &fakeTokens{}, Binding: func(*http.Request) (forwardable.Binding, error) {
		return forwardable.Binding{}, errors.New("connection refused")
	}}
	for _, path := range []string{"/v2/app/manifests/1", "/.well-known/terraform.json"} {
		if w, seen := run(t, failing, aForward(http.MethodGet, path, nil)); seen == nil {
			t.Errorf("%s with a binding that cannot be read: %d %s", path, w.Code, w.Body)
		}
		if w, seen := run(t, failing, aForward(http.MethodGet, path, apiKey("x"))); seen != nil || w.Code != http.StatusBadRequest {
			t.Errorf("%s with such a credential: %d", path, w.Code)
		}
	}
	if w, seen := run(t, failing, aForward(http.MethodGet, "/.well-known/other", nil)); seen != nil || w.Code != http.StatusNotFound {
		t.Errorf("a path no format declares: %d", w.Code)
	}
}
