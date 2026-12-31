package clilogin

import (
	"net/netip"
	"net/url"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
)

// tfVerifier is a verifier of the form terraform login and tofu login make (a random UUID, a dot and nine digits, their proofKey), and
// tfChallenge its S256 digest, computed outside Go.
const (
	tfVerifier  = "9f1c2b7e-3a4d-4c5e-8f60-718293a4b5c6.123456789"
	tfChallenge = "1d-dUh0DM2TrW3Inj-roPfEuhEzmPIPJzCYMIeQDL5Q"
)

func tfStart() CodeStart {
	return CodeStart{
		ResponseType: "code", ClientID: TerraformClient, RedirectURI: "http://localhost:10003/login", State: "0b9e1c5a-77d3-4c2e-9a41-1f0e2d3c4b5a",
		CodeChallenge: tfChallenge, ChallengeMethod: "S256",
	}
}

// TestR_AUTH_036_TheTerraformLoginsChecks: the authorization request takes the loopback redirect both clients send and a port of the
// announced range, PKCE with S256 and the announced client, and refuses every other form; the exchange's verifier is compared by its
// S256 digest (R-AUTH-036, Q-AUTH-690). Unit: no I/O.
func TestR_AUTH_036_TheTerraformLoginsChecks(t *testing.T) {
	t.Run("R-AUTH-036 the loopback redirect", func(t *testing.T) {
		for raw, ok := range map[string]bool{
			"http://localhost:10000/login":             true,
			"http://localhost:10010/login":             true,
			"http://127.0.0.1:10005/login":             true,
			"http://[::1]:10005/login":                 true,
			"http://localhost:9999/login":              false,
			"http://localhost:10011/login":             false,
			"http://localhost/login":                   false,
			"https://localhost:10003/login":            false,
			"http://example.com:10003/login":           false,
			"http://localhost.example.com:10003/login": false,
			"http://10.0.0.1:10003/login":              false,
			"http://localhost:10003/":                  false,
			"http://localhost:10003/login/":            false,
			"http://localhost:10003/login?x=1":         false,
			"http://localhost:10003/login?":            false,
			"http://localhost:10003/login#f":           false,
			"http://a@localhost:10003/login":           false,
			"http:localhost:10003/login":               false,
			"":                                         false,
		} {
			if got := CheckRedirect(raw) == nil; got != ok {
				t.Errorf("CheckRedirect(%q) accepts = %v, want %v", raw, got, ok)
			}
		}
	})
	t.Run("R-AUTH-036 the authorization request", func(t *testing.T) {
		if rf := checkCodeStart(tfStart()); rf != nil {
			t.Fatalf("terraform's request is refused: %v", rf)
		}
		for name, c := range map[string]struct {
			change func(*CodeStart)
			code   string
		}{
			"another response type":      {func(s *CodeStart) { s.ResponseType = "token" }, ErrUnsupportedResponseType},
			"another client":             {func(s *CodeStart) { s.ClientID = "my-tool" }, ErrUnauthorizedClient},
			"a redirect off the machine": {func(s *CodeStart) { s.RedirectURI = "https://attacker.example/login" }, ErrInvalidRequest},
			"no PKCE":                    {func(s *CodeStart) { s.CodeChallenge, s.ChallengeMethod = "", "" }, ErrInvalidRequest},
			"plain PKCE":                 {func(s *CodeStart) { s.CodeChallenge, s.ChallengeMethod = tfVerifier, "plain" }, ErrInvalidRequest},
			"a challenge of no digest":   {func(s *CodeStart) { s.CodeChallenge = tfChallenge[:42] }, ErrInvalidRequest},
			"no state":                   {func(s *CodeStart) { s.State = "" }, ErrInvalidRequest},
			"a state with a newline":     {func(s *CodeStart) { s.State = "a\nb" }, ErrInvalidRequest},
		} {
			s := tfStart()
			c.change(&s)
			if rf := checkCodeStart(s); rf == nil || rf.Code != c.code {
				t.Errorf("%s: %v, want %s", name, rf, c.code)
			}
		}
	})
	t.Run("R-AUTH-036 the verifier", func(t *testing.T) {
		if !validVerifier(tfVerifier) || !VerifierMatches(tfVerifier, tfChallenge) {
			t.Fatal("terraform's verifier does not match its challenge")
		}
		if VerifierMatches(tfVerifier+"0", tfChallenge) || VerifierMatches(tfChallenge, tfChallenge) {
			t.Error("another verifier, or the challenge itself, matches")
		}
		for _, v := range []string{"short", tfVerifier + "/", string(make([]byte, 129))} {
			if validVerifier(v) {
				t.Errorf("verifier %q is accepted", v)
			}
		}
	})
	t.Run("R-AUTH-036 the redirect carries the code and the state", func(t *testing.T) {
		u, err := url.Parse(redirectWithCode("http://localhost:10003/login", "c0de", "a b&c"))
		if err != nil || u.Host != "localhost:10003" || u.Path != "/login" || u.Query().Get("code") != "c0de" || u.Query().Get("state") != "a b&c" {
			t.Fatalf("redirect %v: %v", u, err)
		}
	})
	t.Run("R-AUTH-036 the token reads every Terraform repository and nothing else", func(t *testing.T) {
		sc, err := scope.ParseStored(TerraformScope())
		if err != nil || sc.Inherit || sc.Admin || len(sc.Repositories) != 1 || sc.Repositories[0].Repositories[0] != "@any:terraform" ||
			len(sc.Repositories[0].Actions) != 1 || sc.Repositories[0].Actions[0] != "read" {
			t.Fatalf("scope %+v: %v", sc, err)
		}
	})
}

// TestR_AUTH_038_TheStartsBucketOfNoAddress: an IPv6 address counts as its /64, and no address has the bucket of its text. Unit: no I/O.
func TestR_AUTH_038_TheStartsBucketOfNoAddress(t *testing.T) {
	for in, want := range map[netip.Addr]string{netip.MustParseAddr("2001:db8:1:2::1"): "2001:db8:1:2::/64", {}: "invalid IP"} {
		if got := bucketOf(in); got != want {
			t.Errorf("%v: %q, want %q", in, got, want)
		}
	}
}
