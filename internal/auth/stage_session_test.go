package auth

import (
	"context"
	"net/http"
	"net/netip"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/session"
	"github.com/guided-traffic/quader/internal/errs"
)

// askedSessions records what the stage asks the session store with.
type askedSessions struct {
	fakeSessions
	asked *session.Request
}

func (a askedSessions) Check(ctx context.Context, cookie string, r session.Request) (session.Info, error) {
	*a.asked = r
	return a.fakeSessions.Check(ctx, cookie, r)
}

// TestR_AUTH_010_OnlyAPersonsRequestKeepsTheSessionAlive: a read the UI marks as its own is a background request for the session store,
// and nothing else is.
func TestR_AUTH_010_OnlyAPersonsRequestKeepsTheSessionAlive(t *testing.T) {
	var asked session.Request
	s := newStage(&fakeTokens{}, Options{Sessions: askedSessions{fakeSessions{info: session.Info{ID: "s1", Principal: alice}}, &asked}})
	for _, tc := range []struct {
		method, mark string
		want         bool
	}{
		{http.MethodGet, "", false},
		{http.MethodGet, "true", true},
		{http.MethodHead, "true", true},
		{http.MethodGet, "1", false},
		{http.MethodPost, "true", false},
		{http.MethodDelete, "true", false},
	} {
		t.Run("R-AUTH-010 "+tc.method+" with the mark "+tc.mark, func(t *testing.T) {
			r := withCookie(req(tc.method, "/api/v1/repositories"), "sess")
			if tc.mark != "" {
				r.Header.Set(BackgroundHeader, tc.mark)
			}
			if res, err := s.Authenticate(r, defaultRules()); err != nil || res.Credential.SessionID != "s1" {
				t.Fatalf("%+v %v", res, err)
			}
			if asked.Background != tc.want {
				t.Fatalf("background %t, want %t", asked.Background, tc.want)
			}
		})
	}
}

// TestR_AUTH_038_TheStageThrottlesSessionCookiesByTheirAddress: the store gets the throttle of the request's address, the bucket the
// rejected tokens count in, and its refusal is the 429 of a throttled token.
func TestR_AUTH_038_TheStageThrottlesSessionCookiesByTheirAddress(t *testing.T) {
	var asked session.Request
	l := NewLocalLimiter(1, failureWindow, nil, nil)
	addr := netip.MustParseAddr("192.0.2.7")
	s := newStage(&fakeTokens{}, Options{
		Sessions: askedSessions{fakeSessions{err: session.ErrThrottled}, &asked}, Limiter: l,
		ClientAddr: func(*http.Request) netip.Addr { return addr },
	})
	_, err := s.Authenticate(withCookie(req("GET", whoamiPath), "sess"), defaultRules())
	if e := wantErr(t, err, http.StatusTooManyRequests, errs.CodeRateLimited); e.RetryAfter != failureWindow {
		t.Fatalf("Retry-After %s", e.RetryAfter)
	}
	asked.Throttle.Count(t.Context())
	if !NewAddressThrottle(l, addr, nil, "").Exceeded(t.Context()) {
		t.Fatal("a rejected cookie does not count in the bucket of the rejected tokens")
	}
}
