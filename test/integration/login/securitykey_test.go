//go:build integration

package login

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/oidc"
	"github.com/guided-traffic/quader/internal/auth/oidc/securitykeytest"
	"github.com/guided-traffic/quader/internal/auth/session"
	"github.com/guided-traffic/quader/internal/config"
)

// keyChallenge asks for a challenge (POST /auth/local/challenge) and returns its bytes and the sealed cookie it set.
func (b *browser) keyChallenge() ([]byte, string) {
	b.t.Helper()
	resp, body := b.post("/auth/local/challenge", "", nil)
	var c struct {
		Challenge string   `json:"challenge"`
		RPID      string   `json:"rpId"`
		TimeoutMs int64    `json:"timeoutMs"`
		Keys      []string `json:"keys"`
	}
	if resp.StatusCode != http.StatusOK || json.Unmarshal([]byte(body), &c) != nil || c.RPID != oidc.RPID(b.e.baseURL) || c.TimeoutMs != 120000 {
		b.t.Fatalf("challenge: %d %s", resp.StatusCode, body)
	}
	raw, err := base64.RawURLEncoding.DecodeString(c.Challenge)
	if err != nil {
		b.t.Fatal(err)
	}
	var cookie string
	for _, sc := range resp.Header.Values("Set-Cookie") {
		if v, ok := strings.CutPrefix(sc, oidc.ChallengeCookieName+"="); ok {
			cookie, _, _ = strings.Cut(v, ";")
		}
	}
	return raw, cookie
}

// keyBody is the body of a sign-in with an assertion of a, after mut (nil: none) changed the ceremony.
func (b *browser) keyBody(a *securitykeytest.Authenticator, challenge []byte, password string, mut func(*securitykeytest.Ceremony)) string {
	b.t.Helper()
	as, err := a.Assert(challenge, oidc.RPID(b.e.baseURL), b.e.baseURL, mut)
	if err != nil {
		b.t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]any{"username": "admin", "password": password, "securityKey": as})
	return string(raw)
}

// keyLogin runs the challenge and the sign-in with the assertion of a.
func (b *browser) keyLogin(a *securitykeytest.Authenticator, password string, mut func(*securitykeytest.Ceremony)) (answer, string) {
	b.t.Helper()
	challenge, _ := b.keyChallenge()
	return b.post("/auth/local/login", b.keyBody(a, challenge, password, mut), nil)
}

// TestR_AUTH_048_ASecurityKeySignsInOnEveryReplica: two replicas with two declared keys behind the edge that sends every request to
// the next replica, so each challenge is drawn on one replica and answered on the other. Data: bytes; about 15 Argon2id
// verifications.
func TestR_AUTH_048_ASecurityKeySignsInOnEveryReplica(t *testing.T) {
	safe, err := securitykeytest.New(config.SecurityKeyES256)
	if err != nil {
		t.Fatal(err)
	}
	phone, err := securitykeytest.New(config.SecurityKeyEdDSA)
	if err != nil {
		t.Fatal(err)
	}
	passkey, err := securitykeytest.New(config.SecurityKeyES256)
	if err != nil {
		t.Fatal(err)
	}
	e, auth, _ := breakGlassEnv(t, 2, func(bg *config.AuthBreakGlass) {
		bg.SecurityKeys = []config.AuthSecurityKey{safe.Declared("safe-a"), phone.Declared("phone"), passkey.Declared("passkey")}
	})
	ctx := context.Background()

	b := e.browser()
	t.Run("R-AUTH-048 the challenge of one replica signs in on the next with either key; whoami names the key on every replica", func(t *testing.T) {
		e := e.at(t)
		b := b.at(t)
		resp, body := b.keyLogin(safe, bgPassword, nil)
		if resp.StatusCode != http.StatusNoContent || b.cookie(session.CookieSession) == "" {
			t.Fatalf("%d %s", resp.StatusCode, body)
		}
		if served := e.servedBy(2); served[0] == served[1] {
			t.Fatalf("the challenge and the sign-in both went to %s", served[0])
		}
		for range 2 {
			if code, m := b.whoami(); code != 200 || m["kind"] != "break_glass" || m["securityKey"] != "safe-a" {
				t.Fatalf("whoami %d %v", code, m)
			}
		}
		if resp, body := e.browser().keyLogin(phone, bgPassword, nil); resp.StatusCode != http.StatusNoContent {
			t.Fatalf("the second key: %d %s", resp.StatusCode, body)
		}
		evs := e.audit.events(audit.EventAuthBreakGlassLogin)
		if len(evs) != 2 || evs[0].Outcome != audit.Warning || !strings.Contains(string(evs[0].Details), `"securityKey":"safe-a"`) {
			t.Fatalf("events %+v", evs)
		}
	})

	t.Run("R-AUTH-048 the password alone gets 401 security_key_required", func(t *testing.T) {
		e := e.at(t)
		resp, body := e.browser().localLogin("admin", bgPassword)
		if resp.StatusCode != http.StatusUnauthorized || !strings.Contains(body, "security_key_required") {
			t.Fatalf("%d %s", resp.StatusCode, body)
		}
	})

	t.Run("R-AUTH-048 an accepted assertion sent again, to the other replica, gets 401 invalid_credentials", func(t *testing.T) {
		e := e.at(t)
		first := e.browser()
		challenge, cookie := first.keyChallenge()
		body := first.keyBody(safe, challenge, bgPassword, nil)
		if resp, out := first.post("/auth/local/login", body, nil); resp.StatusCode != http.StatusNoContent {
			t.Fatalf("first use: %d %s", resp.StatusCode, out)
		}
		again := e.browser()
		again.setCookie(oidc.ChallengeCookieName, cookie)
		if resp, out := again.post("/auth/local/login", body, nil); resp.StatusCode != http.StatusUnauthorized || !strings.Contains(out, "invalid_credentials") {
			t.Fatalf("replay: %d %s", resp.StatusCode, out)
		}
		evs := e.audit.events(audit.EventAuthBreakGlassLogin)
		if last := evs[len(evs)-1]; last.Outcome != audit.Failure || !strings.Contains(string(last.Details), `"check":"replayed"`) {
			t.Fatalf("event %+v %s", last, last.Details)
		}
	})

	t.Run("R-AUTH-048 a counter that does not grow signs in and is named in the audit event; 0 from a key without a counter is not", func(t *testing.T) {
		e := e.at(t)
		signIn := func(a *securitykeytest.Authenticator, count uint32) string {
			t.Helper()
			if resp, out := e.browser().keyLogin(a, bgPassword, func(c *securitykeytest.Ceremony) { c.SignCount = count }); resp.StatusCode != http.StatusNoContent {
				t.Fatalf("%d %s", resp.StatusCode, out)
			}
			evs := e.audit.events(audit.EventAuthBreakGlassLogin)
			return string(evs[len(evs)-1].Details)
		}
		const mark = `"signatureCounter":"not_grown"`
		for _, tc := range []struct {
			name    string
			a       *securitykeytest.Authenticator
			count   uint32
			stalled bool
		}{
			{"a grown counter", safe, 40, false},
			{"the same counter", safe, 40, true},
			{"a lower counter", safe, 39, true},
			{"0 after a counter", safe, 0, true},
			{"grown over the highest", safe, 41, false},
			{"the first 0", passkey, 0, false},
			{"0 after 0", passkey, 0, false},
		} {
			if d := signIn(tc.a, tc.count); strings.Contains(d, mark) != tc.stalled {
				t.Errorf("%s (%d): %s, want marked %t", tc.name, tc.count, d, tc.stalled)
			}
		}
	})

	t.Run("R-AUTH-048 R-AUTH-038 ten wrong keys with the right password lock nothing; a wrong password with the right key is counted", func(t *testing.T) {
		e := e.at(t)
		var keyAnswer, passwordAnswer string
		for range 10 {
			resp, body := e.browser().keyLogin(safe, bgPassword, func(c *securitykeytest.Ceremony) { c.Signer = safe.Other() })
			if resp.StatusCode != http.StatusUnauthorized || !strings.Contains(body, "invalid_credentials") {
				t.Fatalf("a wrong key: %d %s", resp.StatusCode, body)
			}
			keyAnswer = detail(body)
		}
		var failures int
		if err := e.admin.QueryRow(ctx, `SELECT coalesce((SELECT failures FROM auth_lockout WHERE account_key = 'break-glass'), 0)`).Scan(&failures); err != nil {
			t.Fatal(err)
		}
		if failures != 0 {
			t.Fatalf("the wrong keys counted %d failures toward the lockout", failures)
		}
		resp, body := e.browser().keyLogin(safe, "wrong-password-1", nil)
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("a wrong password: %d %s", resp.StatusCode, body)
		}
		passwordAnswer = detail(body)
		if keyAnswer != passwordAnswer {
			t.Fatalf("the answers differ by the factor that failed: %q and %q", keyAnswer, passwordAnswer)
		}
		if err := e.admin.QueryRow(ctx, `SELECT failures FROM auth_lockout WHERE account_key = 'break-glass'`).Scan(&failures); err != nil || failures != 1 {
			t.Fatalf("failures %d (%v), want the wrong password counted once", failures, err)
		}
	})

	t.Run("R-AUTH-048 a replica whose configuration no longer declares the key refuses its session, and its start ends it", func(t *testing.T) {
		e := e.at(t)
		b := b.at(t)
		removed := auth
		removed.BreakGlass.SecurityKeys = []config.AuthSecurityKey{phone.Declared("phone")}
		r := e.addReplica("web-without-safe-a", removed)
		e.mu.Lock()
		e.replicas = []*replica{r}
		e.mu.Unlock()
		if code, m := b.whoami(); code != http.StatusUnauthorized {
			t.Fatalf("the session of the removed key: %d %v, want 401", code, m)
		}
		var live, phoneLive int
		if err := e.admin.QueryRow(ctx, `SELECT count(*) FILTER (WHERE break_glass_key = 'safe-a' AND ended_at IS NULL),
		                                        count(*) FILTER (WHERE break_glass_key = 'phone' AND ended_at IS NULL)
		                                   FROM ui_session WHERE auth_method = 'break_glass'`).Scan(&live, &phoneLive); err != nil {
			t.Fatal(err)
		}
		if live != 0 || phoneLive != 1 {
			t.Fatalf("live sessions: safe-a %d, phone %d; want 0 and 1", live, phoneLive)
		}
	})
}

// detail is the detail of a problem body.
func detail(body string) string {
	var p struct {
		Detail string `json:"detail"`
	}
	_ = json.Unmarshal([]byte(body), &p)
	return p.Detail
}
