package app

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/guided-traffic/quader/internal/auth"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/session"
)

type fakeSessions struct {
	valid string
	err   error
}

func (f fakeSessions) Check(_ context.Context, cookie string, _ session.Request) (session.Info, error) {
	if f.err != nil || cookie != f.valid {
		return session.Info{}, errors.Join(session.ErrInvalid, f.err)
	}
	return session.Info{Principal: principal.Principal{ID: "u1"}}, nil
}

// unthrottled is the throttle of an address without one.
func unthrottled(*http.Request) session.Throttle { return nil }

func TestR_UI_001_StoredLocaleOfTheSignedInUser(t *testing.T) {
	stored := map[string]string{"u1": "de"}
	read := func(_ context.Context, id string) (string, error) { return stored[id], nil }
	pref := uiLocalePreference(fakeSessions{valid: "good"}, unthrottled, read, slog.Default())
	req := func(cookie string) *http.Request {
		r := httptest.NewRequestWithContext(context.Background(), "GET", "/ui/", nil)
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: cookie})
		}
		return r
	}
	if got := pref(req("good")); got != "de" {
		t.Errorf("valid session: %q, want de", got)
	}
	if got := pref(req("")); got != "" {
		t.Errorf("no cookie: %q, want the browser's language", got)
	}
	if got := pref(req("forged")); got != "" {
		t.Errorf("a cookie that is not a valid session: %q, want the browser's language", got)
	}
	stored["u1"] = ""
	if got := pref(req("good")); got != "" {
		t.Errorf("no stored locale: %q, want the browser's language", got)
	}
	failing := uiLocalePreference(fakeSessions{valid: "good"}, unthrottled, func(context.Context, string) (string, error) { return "de", errors.New("down") }, slog.Default())
	if got := failing(req("good")); got != "" {
		t.Errorf("an unreadable preference: %q, want the browser's language", got)
	}
	if uiLocalePreference(nil, unthrottled, read, slog.Default()) != nil {
		t.Error("a replica without sessions needs no preference function")
	}
}

// askedSessions records what a page asks the session store with.
type askedSessions struct{ asked *session.Request }

func (a askedSessions) Check(_ context.Context, _ string, r session.Request) (session.Info, error) {
	*a.asked = r
	return session.Info{}, session.ErrInvalid
}

type oneThrottle struct{}

func (oneThrottle) Exceeded(context.Context) bool { return false }
func (oneThrottle) Count(context.Context)         {}

// TestR_AUTH_038_APageAsksForItsSessionUnderTheThrottleAndChangesNothing: the redirect of /ui/ and a document of it hand the store the
// throttle of the request's address and never move the session's idle deadline (R-AUTH-010).
func TestR_AUTH_038_APageAsksForItsSessionUnderTheThrottleAndChangesNothing(t *testing.T) {
	var asked session.Request
	throttle := func(*http.Request) session.Throttle { return oneThrottle{} }
	read := func(context.Context, string) (string, error) { return "", nil }
	r := httptest.NewRequestWithContext(t.Context(), "GET", "/ui/", nil)
	r.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: "c"})
	for name, page := range map[string]func(*http.Request) string{
		"the redirect": uiLocalePreference(askedSessions{&asked}, throttle, read, slog.Default()),
		"a document":   uiThemeOf(askedSessions{&asked}, throttle, read, func(context.Context) string { return "" }),
	} {
		asked = session.Request{}
		if page(r); !asked.Background || asked.Throttle != (oneThrottle{}) {
			t.Errorf("%s asks with %+v", name, asked)
		}
	}
}
