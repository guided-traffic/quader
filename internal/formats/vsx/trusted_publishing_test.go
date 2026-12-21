package vsx

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// fakeTrusted is a formats.TrustedPublishing that records the exchanges and answers with one token or one refusal.
type fakeTrusted struct {
	admit error
	err   error
	seen  []formats.TrustedExchange
}

func (t *fakeTrusted) Audience() string                           { return "https://quader.example.com" }
func (t *fakeTrusted) Admit(context.Context, *http.Request) error { return t.admit }
func (t *fakeTrusted) Exchange(_ context.Context, _ *http.Request, x formats.TrustedExchange) (formats.TrustedToken, error) {
	t.seen = append(t.seen, x)
	if t.err != nil {
		return formats.TrustedToken{}, t.err
	}
	return formats.TrustedToken{Token: "qdr_cit_x", ExpiresIn: 15 * time.Minute}, nil
}

// unreadable fails the test that reads it: a body the handler must not read.
type unreadable struct{ t *testing.T }

func (u unreadable) Read([]byte) (int, error) {
	u.t.Error("the body was read")
	return 0, io.EOF
}

func postExchange(t *testing.T, tp formats.TrustedPublishing, path string, body io.Reader) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle(ExchangePattern, New().ExchangeHandler(tp))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, body))
	return rec
}

const exchangePath = "/api/vsx/it/vsx-own/api/-/trusted-publishing/token"

func TestR_VSX_027_TheExchangeMintsATokenForTheExtensionInTheRepository(t *testing.T) {
	tp := &fakeTrusted{}
	before := time.Now()
	rec := postExchange(t, tp, exchangePath, strings.NewReader(`{"namespace":"acme","extension":"hello","token":"id","registrationCode":"x"}`))
	if rec.Code != http.StatusCreated || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %v %s", rec.Code, rec.Header(), rec.Body)
	}
	var got exchangeAnswer
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.Value != "qdr_cit_x" {
		t.Fatalf("%v %s", err, rec.Body)
	}
	exp, err := time.Parse(time.RFC3339, got.ExpiresTimestamp)
	if err != nil || exp.Before(before.Add(15*time.Minute-time.Second)) || exp.After(time.Now().Add(15*time.Minute+time.Second)) {
		t.Fatalf("expiresTimestamp %q: %v", got.ExpiresTimestamp, err)
	}
	if len(tp.seen) != 1 {
		t.Fatal(tp.seen)
	}
	x := tp.seen[0]
	if x.Format != ID || x.Package != "acme.hello" || x.Repository.String() != "it/vsx-own" || x.IDToken != "id" || x.TTL != 0 {
		t.Fatalf("the exchange binds the extension to the path's repository with the default lifetime: %+v", x)
	}
}

func TestR_VSX_027_TheExchangeRefusesWhatCannotSucceedBeforeTheExchange(t *testing.T) {
	for name, c := range map[string]struct {
		path, body string
		status     int
	}{
		"no JSON":                           {exchangePath, `namespace=acme`, http.StatusBadRequest},
		"a namespace outside the rule":      {exchangePath, `{"namespace":"ac me","extension":"hello","token":"id"}`, http.StatusBadRequest},
		"no extension":                      {exchangePath, `{"namespace":"acme","token":"id"}`, http.StatusBadRequest},
		"no ID token":                       {exchangePath, `{"namespace":"acme","extension":"hello"}`, http.StatusUnauthorized},
		"a body past 64 KiB":                {exchangePath, `{"token":"` + strings.Repeat("a", maxExchangeBody) + `"}`, http.StatusRequestEntityTooLarge},
		"a repository key outside the rule": {"/api/vsx/it/-x/api/-/trusted-publishing/token", `{"namespace":"acme","extension":"hello","token":"id"}`, http.StatusNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			tp := &fakeTrusted{}
			rec := postExchange(t, tp, c.path, strings.NewReader(c.body))
			var body errorBody
			if rec.Code != c.status || json.Unmarshal(rec.Body.Bytes(), &body) != nil || body.Error == "" || len(tp.seen) != 0 {
				t.Fatalf("%d %s %v", rec.Code, rec.Body, tp.seen)
			}
			if strings.HasPrefix(name, "a namespace") && body.Code != errs.CodeVSXInvalidName {
				t.Fatalf("code %q", body.Code)
			}
			if strings.Contains(rec.Body.String(), `"id"`) {
				t.Fatal("the answer echoes the ID token")
			}
		})
	}
}

func TestR_VSX_027_TheAddressLimiterRefusesBeforeTheBodyIsRead(t *testing.T) {
	tp := &fakeTrusted{admit: errs.E(errs.RateLimited, errs.CodeRateLimited, "slow down", errs.WithRetryAfter(3*time.Second))}
	rec := postExchange(t, tp, exchangePath, unreadable{t})
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "3" || len(tp.seen) != 0 {
		t.Fatalf("%d %v %s", rec.Code, rec.Header(), rec.Body)
	}
}

// The refusal of the exchange is the same below every repository key: the handler looks up none, so a repository that does not exist,
// one of another format and one whose mappings grant nothing answer alike.
func TestR_VSX_027_TheExchangeRefusesAlikeWhateverTheRepositoryHolds(t *testing.T) {
	refused := errs.E(errs.Forbidden, errs.CodeForbidden, "The exchange was refused; the request ID names the reason in the audit trail.")
	var first string
	for _, path := range []string{
		exchangePath, "/api/vsx/it/does-not-exist/api/-/trusted-publishing/token", "/api/vsx/other/npm-local/api/-/trusted-publishing/token",
	} {
		tp := &fakeTrusted{err: refused}
		rec := postExchange(t, tp, path, strings.NewReader(`{"namespace":"acme","extension":"hello","token":"id"}`))
		if rec.Code != http.StatusForbidden || len(tp.seen) != 1 {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
		}
		if first == "" {
			first = rec.Body.String()
		} else if rec.Body.String() != first {
			t.Fatalf("%s answers %s, %s answers %s", path, rec.Body, exchangePath, first)
		}
	}
	t.Run("an ID token the exchange does not accept is a 401 with the challenge", func(t *testing.T) {
		tp := &fakeTrusted{err: errs.E(errs.Unauthenticated, errs.CodeUnauthenticated, "The exchange was refused.")}
		rec := postExchange(t, tp, exchangePath, strings.NewReader(`{"namespace":"acme","extension":"hello","token":"id"}`))
		if rec.Code != http.StatusUnauthorized || rec.Header().Get("WWW-Authenticate") == "" {
			t.Fatalf("%d %v", rec.Code, rec.Header())
		}
	})
	t.Run("an error that is no refusal is a 500", func(t *testing.T) {
		tp := &fakeTrusted{err: errors.New("boom")}
		if rec := postExchange(t, tp, exchangePath, strings.NewReader(`{"namespace":"acme","extension":"hello","token":"id"}`)); rec.Code != http.StatusInternalServerError {
			t.Fatalf("%d", rec.Code)
		}
	})
}

// TestR_VSX_027_TheVersionNamesTheAudienceOfARepositoryThatTakesAPublish: api/version names trustedPublishingAudience on a local
// repository, where the host's trusted publishing has one, and on no remote (Q-VSX-106).
func TestR_VSX_027_TheVersionNamesTheAudienceOfARepositoryThatTakesAPublish(t *testing.T) {
	version := func(o formattest.HostOptions) string {
		t.Helper()
		resp, err := formattest.NewHost(New(), o).Serve(context.Background(), http.MethodGet, "api/version", nil, false)
		if err != nil || resp.Code != http.StatusOK {
			t.Fatalf("%v %v", resp, err)
		}
		return resp.Body.String()
	}
	o := localOptions()
	o.TrustedPublishing = &fakeTrusted{}
	if got := version(o); got != `{"version":"1.5.0","maxExtensionSize":268435456,"trustedPublishingAudience":"https://quader.example.com"}` {
		t.Errorf("local: %s", got)
	}
	if got := version(localOptions()); got != `{"version":"1.5.0","maxExtensionSize":268435456}` {
		t.Errorf("local without trusted publishing: %s", got)
	}
	r := remoteOptions()
	r.TrustedPublishing = &fakeTrusted{}
	if got := version(r); got != `{"version":"1.5.0"}` {
		t.Errorf("remote: %s", got)
	}
}
