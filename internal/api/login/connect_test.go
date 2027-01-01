package login

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/oidc"
	"github.com/guided-traffic/quader/internal/auth/session"
	"github.com/guided-traffic/quader/internal/ci/account"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/secrets"
)

// sessionsAsked records that a connect asked for the session of its cookie, the first thing account.Service.Start does for a
// provider with an app, and knows none.
type sessionsAsked struct{ asked bool }

func (s *sessionsAsked) Validate(context.Context, string) (session.Info, error) {
	s.asked = true
	return session.Info{}, session.ErrInvalid
}

// A connect starts only from a page of Quader's own origin and at the address that page was given for its session. The connect of a live session is in test/integration/login.
func TestR_AUTH_047_AConnectStartsOnlyFromQuadersOwnPages(t *testing.T) {
	keyFile := filepath.Join(t.TempDir(), "k1.key")
	if err := os.WriteFile(keyFile, []byte(base64.StdEncoding.EncodeToString(make([]byte, 32))), 0o600); err != nil {
		t.Fatal(err)
	}
	ring, err := secrets.Load(config.Secrets{EncryptionKeyFiles: []string{keyFile}, ActiveKeyID: "k1"})
	if err != nil {
		t.Fatal(err)
	}
	const own, failed, expired = "https://quader.test", account.OutcomeFailed, account.OutcomeExpired
	cookie := session.NewSecret()
	given := account.StartPath("gh", cookie)
	for _, tc := range []struct {
		name, address, origin, site string
		starts                      bool
		outcome                     string
	}{
		{"a page of Quader starts it", given, "", "same-origin", true, expired}, // the service knows no session here
		{"neither header is refused", given, "", "", false, failed},
		{"an address opened from a mail or by hand is refused", given, "", "none", false, failed},
		{"a page of the same site is refused", given, "", "same-site", false, failed},
		{"a page of another site is refused", given, "", "cross-site", false, failed},
		{"a foreign Origin is refused whatever Sec-Fetch-Site says", given, "https://evil.test", "same-origin", false, failed},
		{"an address without a key is refused", "/auth/connect/gh/start?", "", "same-origin", false, failed},
		{"the key of another session is refused", account.StartPath("gh", session.NewSecret()), "", "same-origin", false, failed},
		{"the key of another connection is refused", strings.Replace(account.StartPath("gl", cookie), "/gl/", "/gh/", 1), "", "same-origin", false, failed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sessions := &sessionsAsked{}
			accounts, err := account.New(account.Options{
				DB: &postgres.DB{}, Ring: ring, Sessions: sessions, BaseURL: own,
				Client:    func(config.CIProvider) (*http.Client, error) { return http.DefaultClient, nil },
				Providers: []config.CIProvider{{Name: "gh", Kind: "github", ClientID: "app"}},
			})
			if err != nil {
				t.Fatal(err)
			}
			h := New(&oidc.Service{}, nil, Options{Origin: func(*http.Request) string { return own }, Accounts: accounts})
			mux := http.NewServeMux()
			mux.HandleFunc(RouteConnectStart, h.HandleConnectStart)
			r := httptest.NewRequest(http.MethodGet, tc.address+"&return_to=/ui/admin/ci", nil)
			r.AddCookie(&http.Cookie{Name: session.CookieSession, Value: cookie})
			if tc.origin != "" {
				r.Header.Set("Origin", tc.origin)
			}
			if tc.site != "" {
				r.Header.Set("Sec-Fetch-Site", tc.site)
			}
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, r)
			if sessions.asked != tc.starts {
				t.Errorf("the connect was started: %t, want %t", sessions.asked, tc.starts)
			}
			want := connectedAccountsPage + "?connect=" + tc.outcome + "&provider=gh"
			if at := rec.Header().Get("Location"); rec.Code != http.StatusFound || at != want {
				t.Errorf("%d to %q, want 302 to %q", rec.Code, at, want)
			}
			if c := rec.Header().Get("Set-Cookie"); c != "" {
				t.Errorf("Set-Cookie %q", c)
			}
		})
	}
}
