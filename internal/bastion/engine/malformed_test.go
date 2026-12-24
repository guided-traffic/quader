package engine

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/metrics"
)

// A credential the Bastion refuses by its form is no failed authentication (R-BAS-036, Q-BAS-603), over the double of the main
// installation: headers of bytes, a clock that stands still, milliseconds in all.

// withoutItsChecksum is a token of the type with one wrong character.
func withoutItsChecksum(t *testing.T, typ token.Type) string {
	t.Helper()
	raw := []byte(newToken(t, typ))
	raw[20] ^= 1
	return string(raw)
}

// TestR_BAS_036_ACredentialRefusedByItsFormIsNoFailedAuthentication: whichever credential the Bastion refuses itself, 25 repeats of it
// are 25 times the same refusal, no request at the main installation and no failed authentication, and with the real guard at its
// defaults a colleague behind the address whose token the Bastion has not seen is served.
func TestR_BAS_036_ACredentialRefusedByItsFormIsNoFailedAuthentication(t *testing.T) {
	registryToken, _ := registryTokens(t)
	blob := "/v2/web/docker/app/blobs/sha256:" + strings.Repeat("a", 64)
	reconstruction := xetBase() + "v1/reconstructions/" + strings.Repeat("a", 64)
	for _, c := range []struct {
		name, path, auth, form string
		status                 int
	}{
		{name: "a variable that is not set", path: npmDoc, auth: "Bearer ${NPM_TOKEN}"},
		{name: "a client's own placeholder", path: npmDoc, auth: "Bearer unset"},
		{name: "an empty Bearer", path: npmDoc, auth: "Bearer "},
		{name: "a token with one wrong character", path: npmDoc, auth: bearer(withoutItsChecksum(t, token.TypePAT))},
		{name: "an account's password", path: npmDoc, auth: basicOf("s3cret")},
		{name: "an unreadable Basic", path: npmDoc, auth: "Basic !!!"},
		{name: "a placeholder at the token service", path: tokenForm, auth: basicOf("$REGISTRY_TOKEN")},
		{name: "a placeholder in the token form", path: tokenForm, form: "grant_type=password&username=ci&password=undefined"},
		{name: "a token without a scheme where none is read", path: npmDoc, auth: newToken(t, token.TypePAT)},
		{name: "the scheme Token where it is not read", path: "/v2/", auth: "Token " + newToken(t, token.TypePAT)},
		{name: "a Bastion token", path: npmDoc, auth: bearer(newToken(t, token.TypeBST))},
		{name: "a link's secret in a header", path: npmDoc, auth: bearer(newToken(t, "lnk"))},
		{name: "an unknown prefix", path: npmDoc, auth: bearer("qdr_xyz_" + strings.Repeat("a", 49))},
		{name: "a registry token of another form", path: "/v2/", auth: bearer(iface.RegistryTokenPrefix + "!!")},
		{name: "a link of another form", path: "/files/-/qdr_lnk_nope/a.txt", status: http.StatusNotFound},
		{name: "a download grant of another form", path: blob + "?" + strings.Replace(grantQuery(epoch.Add(time.Hour)), "=v1.", "=v2.", 1)},
		{name: "a signed token request of another form", path: tokenForm, auth: signedValue('k') + "=="},
		{name: "a registry token on a Xet read", path: reconstruction, auth: bearer(registryToken)},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := coreSite(t, nil)
			want := c.status
			if want == 0 {
				want = http.StatusUnauthorized
			}
			ask := func() string {
				t.Helper()
				method, hdr := http.MethodGet, []string{}
				if c.form != "" {
					method, hdr = http.MethodPost, append(hdr, "Content-Type", "application/x-www-form-urlencoded")
				}
				if c.auth != "" {
					hdr = append(hdr, "Authorization", c.auth)
				}
				w := s.do(method, c.path, strings.NewReader(c.form), hdr...)
				if w.Code != want {
					t.Fatalf("%d %s, want %d", w.Code, w.Body, want)
				}
				return w.Header().Get("Www-Authenticate") + problemCode(w)
			}
			first := ask()
			for range parallel - 1 {
				if again := ask(); again != first {
					t.Fatalf("the refusal changed from %q to %q", first, again)
				}
			}
			if s.main.count() != 0 || s.guard.failedCount() != 0 || counterValue(t, s.harness, "refused", metrics.RefusedInvalid) != parallel {
				t.Errorf("%d requests, %d failed authentications, %v refusals counted, want 0, 0 and %d", s.main.count(), s.guard.failedCount(),
					counterValue(t, s.harness, "refused", metrics.RefusedInvalid), parallel)
			}
			useGuard(t, s, 1)
			for range parallel {
				ask()
			}
			if w := s.get(npmDoc, "Authorization", bearer(s.full)); w.Code != http.StatusOK {
				t.Errorf("a colleague's unseen token: %d %s", w.Code, problemCode(w))
			}
		})
	}
}

// TestR_BAS_036_DifferentMalformedCredentialsLeaveTheirAddressServed: as many different values as start the timeout when they are
// guesses, the passwords of several people or a foreign token that is new for every job, start none.
func TestR_BAS_036_DifferentMalformedCredentialsLeaveTheirAddressServed(t *testing.T) {
	s := coreSite(t, nil)
	useGuard(t, s, 1)
	for i := range parallel {
		if w := s.get(npmDoc, "Authorization", basicOf("password-"+itoa(i))); w.Code != http.StatusUnauthorized {
			t.Fatalf("value %d: %d %s", i, w.Code, problemCode(w))
		}
	}
	if w := s.get(npmDoc, "Authorization", bearer(s.full)); w.Code != http.StatusOK || s.main.count() != 1 {
		t.Fatalf("a colleague's unseen token: %d %s, %d requests", w.Code, problemCode(w), s.main.count())
	}
}

// TestR_BAS_036_GuessesStartTheTimeoutWithAndWithoutJunkBetweenThem: of 30 different unknown tokens the main installation is asked about
// 20, junk between them or not. In the timeout junk stays 401, an unseen token is 429 auth_timeout and a token with an answer is served,
// all without a request.
func TestR_BAS_036_GuessesStartTheTimeoutWithAndWithoutJunkBetweenThem(t *testing.T) {
	for _, junk := range []bool{false, true} {
		s := coreSite(t, nil)
		useGuard(t, s, 1)
		s.get(npmDoc, "Authorization", bearer(s.full))
		for i := range 30 {
			if junk {
				s.get(npmDoc, "Authorization", "Bearer junk-"+itoa(i))
			}
			s.get(npmDoc, "Authorization", bearer(newToken(t, token.TypePAT)))
		}
		if n := s.main.count(); n != 1+20 {
			t.Errorf("junk %v: %d guesses reached the main installation, want 20", junk, n-1)
		}
		for _, c := range []struct {
			what, auth, code string
			status           int
		}{
			{"junk", "Bearer undefined", "invalid_token", http.StatusUnauthorized},
			{"an unseen token", bearer(s.part), iface.CodeAuthTimeout, http.StatusTooManyRequests},
			{"a token with an answer", bearer(s.full), "", http.StatusOK},
		} {
			if w := s.get(npmDoc, "Authorization", c.auth); w.Code != c.status || problemCode(w) != c.code {
				t.Errorf("junk %v, %s in the timeout: %d %s, want %d %s", junk, c.what, w.Code, problemCode(w), c.status, c.code)
			}
		}
		if n := s.main.count(); n != 1+20 {
			t.Errorf("junk %v: the timeout let %d requests through", junk, n-21)
		}
	}
}
