package auth

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"golang.org/x/crypto/ssh"

	"github.com/guided-traffic/quader/internal/auth/ollamakey"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/registrytoken"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/errs"
)

// olkTokens knows Ollama keys by the hash of their public key, as the token service's cache does (R-AUTH-049), and counts lookups.
type olkTokens struct {
	keys    map[[32]byte]token.Info
	revoked map[string]bool
	lookups int
}

func (o *olkTokens) Validate(context.Context, string) (token.Info, error) {
	return token.Info{}, token.ErrMalformed
}

func (o *olkTokens) CheckSecretHash(_ context.Context, hash [32]byte, typ token.Type, req token.Request) (token.Info, error) {
	o.lookups++
	info, ok := o.keys[hash]
	if !ok || typ != token.TypeOLK {
		if req.Throttle != nil {
			req.Throttle.Count(context.Background())
		}
		return token.Info{}, token.ErrUnknown
	}
	return info, nil
}

// signedTokenRequest is Ollama's token request (server/auth.go) to the registry on host: the realm with service, scope, ts and nonce,
// signed with the server's key over "GET,<url>,<base64(hex(sha256("")))>" and sent as "Authorization: <key blob>:<signature>".
func signedTokenRequest(t *testing.T, priv ed25519.PrivateKey, ts time.Time) *http.Request {
	t.Helper()
	return signedTokenRequestTo(t, "models.test", priv, ts)
}

func signedTokenRequestTo(t *testing.T, host string, priv ed25519.PrivateKey, ts time.Time) *http.Request {
	t.Helper()
	u, _ := url.Parse("https://" + host + "/v2/_token")
	v := u.Query()
	v.Add("service", host)
	v.Add("scope", "repository:library/llama:pull")
	v.Add("ts", strconv.FormatInt(ts.Unix(), 10))
	v.Add("nonce", "bm9uY2Utb2YtdGhlLXRlc3Q=")
	u.RawQuery = v.Encode()
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := signer.Sign(nil, ollamakey.SignedData(u.String()))
	if err != nil {
		t.Fatal(err)
	}
	blob := bytes.Fields(ssh.MarshalAuthorizedKey(signer.PublicKey()))[1]
	r := httptest.NewRequest(http.MethodGet, u.String(), nil)
	r.Header.Set("Authorization", string(blob)+":"+base64.StdEncoding.EncodeToString(sig.Blob))
	return r
}

func ollamaPrivateKey(phrase string) ed25519.PrivateKey {
	seed := sha256.Sum256([]byte(phrase))
	return ed25519.NewKeyFromSeed(seed[:])
}

func TestR_AUTH_050_TheTokenServiceAuthenticatesOllamasSignedRequest(t *testing.T) {
	priv := ollamaPrivateKey("a registered server")
	pub, _ := ssh.NewPublicKey(priv.Public())
	key, err := ollamakey.ParsePublicKey(string(ssh.MarshalAuthorizedKey(pub)))
	if err != nil {
		t.Fatal(err)
	}
	exp := regNow.Add(24 * time.Hour)
	keys := &olkTokens{keys: map[[32]byte]token.Info{key.Hash(): {
		ID: "k1", Type: token.TypeOLK, Scope: token.Scope{Inherit: true}, Owner: alice, ExpiresAt: &exp,
	}}}
	lim := &countingLimiter{n: map[string]int{}}
	signer := testSigner(t)
	reg := prometheus.NewPedanticRegistry()
	metrics, err := principal.NewMetrics(reg)
	if err != nil {
		t.Fatal(err)
	}
	s := New(Options{
		Tokens: keys, Principals: fakeStore{}, Registry: signer, Now: func() time.Time { return regNow }, Limiter: lim, Metrics: metrics,
		ClientAddr: func(*http.Request) netip.Addr { return netip.MustParseAddr("203.0.113.9") },
		// The configured origin of the request's host, as the chain resolves it (R-EP-003): an endpoint with two hosts. A Bastion's
		// forward arrives on the main installation's host with the Bastion's base URL resolved (bastion.md R-BAS-017). Every other
		// host is one the request alone names.
		SignedOrigin: func(r *http.Request) (string, bool) {
			if o := r.Header.Get("Test-Base-Url"); o != "" {
				return o, true
			}
			return "https://" + r.Host, r.Host == "models.test" || r.Host == "proxy.internal"
		},
		// An endpoint that names no page of the web interface (endpoints.md Q-EP-112) builds "".
		Page: func(r *http.Request, route string) string {
			if r.Header.Get("Test-No-Pages") != "" {
				return ""
			}
			return "https://models.test/ui/" + route
		},
	})
	rules := defaultRules()
	rules.TokenTypes = append(rules.TokenTypes, token.TypeOLK)

	t.Run("a request Ollama signed with a registered key yields the key's owner", func(t *testing.T) {
		r := signedTokenRequest(t, priv, regNow)
		c := PresentedFrom(r)
		if c.Kind() != string(MethodOllamaKey) || c.SecretSHA256() != key.Hash() {
			t.Fatalf("presented %s", c.Kind())
		}
		res, err := s.AuthenticateTokenRequest(r, rules, c)
		if err != nil {
			t.Fatal(err)
		}
		if res.Principal.ID != alice.ID || res.Credential.TokenID != "k1" || res.Credential.TokenType != token.TypeOLK ||
			res.Credential.Method != MethodOllamaKey || res.Credential.ExpiresAt == nil || !res.Credential.ExpiresAt.Equal(exp) {
			t.Fatalf("%+v", res.Credential)
		}
	})
	t.Run("a request signed for a Bastion's host verifies on its forward, whose response base URL is the Bastion's", func(t *testing.T) {
		r := signedTokenRequest(t, priv, regNow)
		r.Host = "main.internal"
		r.Header.Set("Test-Base-Url", "https://models.test")
		if _, err := s.AuthenticateTokenRequest(r, rules, PresentedFrom(r)); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("a forged request is refused before any lookup and counts nothing against the address", func(t *testing.T) {
		before := keys.lookups
		changed := signedTokenRequest(t, priv, regNow)
		changed.URL.RawQuery = strings.Replace(changed.URL.RawQuery, "pull", "push", 1)
		late := signedTokenRequest(t, priv, regNow.Add(-301*time.Second))
		otherHost := signedTokenRequest(t, priv, regNow)
		otherHost.Host = "proxy.internal"
		for name, r := range map[string]*http.Request{"changed query": changed, "late ts": late, "rewritten host": otherHost} {
			_, err := s.AuthenticateTokenRequest(r, rules, PresentedFrom(r))
			wantErr(t, err, 401, errs.CodeInvalidToken)
			if keys.lookups != before {
				t.Fatalf("%s: looked up", name)
			}
		}
		if lim.of("203.0.113.9") != 0 {
			t.Fatalf("failures of the address: %d", lim.of("203.0.113.9"))
		}
	})
	t.Run("without a configured address no signed request is verified, looked up or counted", func(t *testing.T) {
		before := keys.lookups
		failures := lim.of("203.0.113.9")
		unset := New(Options{Tokens: keys, Principals: fakeStore{}, Registry: signer, Now: func() time.Time { return regNow }, Limiter: lim, Metrics: metrics})
		for name, stage := range map[string]*Stage{"the request's own host": s, "no origin wired": unset} {
			r := signedTokenRequestTo(t, "other.example", priv, regNow)
			_, err := stage.AuthenticateTokenRequest(r, rules, PresentedFrom(r))
			if e := wantErr(t, err, 401, errs.CodeInvalidToken); !strings.Contains(e.Detail, "server.base_url") {
				t.Errorf("%s: detail %q", name, e.Detail)
			}
		}
		if keys.lookups != before || lim.of("203.0.113.9") != failures {
			t.Errorf("lookups %d to %d, failures %d to %d", before, keys.lookups, failures, lim.of("203.0.113.9"))
		}
		if got := attempts(t, reg)["ollama_key/failure/no_base_url"]; got != 2 {
			t.Errorf("no_base_url counted %v times", got)
		}
	})
	t.Run("an unknown key names its fingerprint and where it is added", func(t *testing.T) {
		other := ollamaPrivateKey("an unregistered server")
		r := signedTokenRequest(t, other, regNow)
		_, err := s.AuthenticateTokenRequest(r, rules, PresentedFrom(r))
		e := wantErr(t, err, 401, errs.CodeInvalidToken)
		sig, _ := ollamakey.ParseAuthorization(r.Header.Get("Authorization"))
		if !strings.Contains(e.Detail, sig.Key.Fingerprint()) || !strings.Contains(e.Detail, "https://models.test/ui/user-settings/ollama-keys") {
			t.Fatalf("detail %q", e.Detail)
		}
	})
	t.Run("an unknown key on an endpoint without page links names the web interface without an address", func(t *testing.T) {
		r := signedTokenRequest(t, ollamaPrivateKey("an unregistered server"), regNow)
		r.Header.Set("Test-No-Pages", "1")
		_, err := s.AuthenticateTokenRequest(r, rules, PresentedFrom(r))
		if e := wantErr(t, err, 401, errs.CodeInvalidToken); !strings.HasSuffix(e.Detail, "is not registered; add it in the web interface.") {
			t.Fatalf("detail %q", e.Detail)
		}
	})
	t.Run("an endpoint that does not accept olk refuses the key without a lookup", func(t *testing.T) {
		before := keys.lookups
		r := signedTokenRequest(t, priv, regNow)
		_, err := s.AuthenticateTokenRequest(r, defaultRules(), PresentedFrom(r))
		wantErr(t, err, 401, errs.CodeInvalidToken)
		if keys.lookups != before {
			t.Fatal("looked up")
		}
	})
	t.Run("on every other route Ollama's value is no credential", func(t *testing.T) {
		r := signedTokenRequest(t, priv, regNow)
		r.URL.Path = "/v2/library/llama/manifests/latest"
		_, err := s.Authenticate(r, rules)
		wantErr(t, err, 401, errs.CodeInvalidToken)
	})
	t.Run("the registry token issued for the key is checked by the key's hash", func(t *testing.T) {
		tok, err := signer.Issue(registrytoken.Claims{
			Endpoint: "default", IssuedAt: regNow, ExpiresAt: regNow.Add(5 * time.Minute),
			PrincipalKind: string(alice.Kind), PrincipalID: alice.ID,
			Binding: registrytoken.Binding{TokenID: "k1", TokenType: string(token.TypeOLK), SecretSHA256: key.Hash()},
		})
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodGet, "https://models.test/v2/library/llama/manifests/latest", nil)
		r.Header.Set("Authorization", "Bearer "+tok)
		res, err := s.Authenticate(r, rules)
		if err != nil || res.Credential.TokenID != "k1" || res.Credential.TokenType != token.TypeOLK {
			t.Fatalf("%+v %v", res.Credential, err)
		}
	})
}
