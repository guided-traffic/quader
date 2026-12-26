package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/guided-traffic/quader/internal/auth/ollamakey"
	"github.com/guided-traffic/quader/internal/auth/registrytoken"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/errs"
)

// CheckID loads a key a grant names by its ID, as the token service does (R-EP-023); a key in revoked is refused as revoked.
func (o *olkTokens) CheckID(_ context.Context, id string, binds func([32]byte) bool, _ token.Request) (token.Info, error) {
	for hash, info := range o.keys {
		if info.ID == id {
			if !binds(hash) {
				return token.Info{}, token.ErrNotBound
			}
			if o.revoked[id] {
				return token.Info{}, token.ErrRevoked
			}
			return info, nil
		}
	}
	return token.Info{}, token.ErrUnknown
}

// TestR_EP_023_ARegistryTokensRequestGetsAGrantOfItsRoutesLife: a request a registry token issued for an Ollama key authenticated carries
// the key's expiry beside the token's own minutes, the bound of the grant its route mints; that grant names the key, admits its path as
// the key's own request long after the registry token ended, until its qdr_exp, and not after the key's revocation.
func TestR_EP_023_ARegistryTokensRequestGetsAGrantOfItsRoutesLife(t *testing.T) {
	now := regNow
	priv := ollamaPrivateKey("a server that pulls a model")
	pub, _ := ssh.NewPublicKey(priv.Public())
	key, err := ollamakey.ParsePublicKey(string(ssh.MarshalAuthorizedKey(pub)))
	if err != nil {
		t.Fatal(err)
	}
	keyEnds := now.Add(48 * time.Hour)
	keys := &olkTokens{
		keys: map[[32]byte]token.Info{key.Hash(): {
			ID: "t-olk", Type: token.TypeOLK, Scope: token.Scope{Inherit: true}, Owner: alice, ExpiresAt: &keyEnds,
		}},
		revoked: map[string]bool{},
	}
	signer := testSigner(t)
	grants := grantSigner(t, &now, "k1")
	s := New(Options{
		Tokens: keys, Principals: fakeStore{}, Registry: signer, Grants: grants, Now: func() time.Time { return now },
		ClientAddr: func(*http.Request) netip.Addr { return netip.MustParseAddr("203.0.113.9") },
	})
	rules := defaultRules()
	rules.TokenTypes = append(rules.TokenTypes, token.TypeOLK)
	rules.DownloadGrantRoute = func(r *http.Request) bool { return strings.HasPrefix(r.URL.Path, "/v2/") }
	const blob = "/v2/library/llama/blobs/sha256:0a"

	tok, err := signer.Issue(registrytoken.Claims{
		Endpoint: "default", IssuedAt: now, ExpiresAt: now.Add(5 * time.Minute),
		PrincipalKind: string(alice.Kind), PrincipalID: alice.ID,
		Binding: registrytoken.Binding{TokenID: "t-olk", TokenType: string(token.TypeOLK), SecretSHA256: key.Hash()},
	})
	if err != nil {
		t.Fatal(err)
	}
	res, err := s.Authenticate(req("GET", "https://models.test"+blob, "Authorization", "Bearer "+tok), rules)
	if err != nil {
		t.Fatal(err)
	}
	c := res.Credential
	if c.Registry == nil || c.NarrowedExpiresAt == nil || !c.NarrowedExpiresAt.Equal(keyEnds) || !c.ExpiresAt.Equal(now.Add(5*time.Minute)) ||
		c.SecretSHA256 != key.Hash() {
		t.Fatalf("the registry token's request: %+v", c)
	}

	// What formathost mints on a route of a day's life for that request.
	u := "https://models.test" + blob + "?" + grants.Mint("models.test", blob, c.TokenID, c.SecretSHA256, 24*time.Hour, c.NarrowedExpiresAt)
	now = now.Add(24*time.Hour - time.Second)
	res, err = s.Authenticate(httptest.NewRequest("GET", u, nil), rules)
	if err != nil || res.Principal.ID != alice.ID || res.Credential.Method != MethodGrant || res.Credential.TokenID != "t-olk" ||
		res.Credential.TokenType != token.TypeOLK || res.Credential.Registry != nil {
		t.Fatalf("the grant a second before its end: %+v %v", res.Credential, err)
	}
	now = now.Add(time.Second)
	_, err = s.Authenticate(httptest.NewRequest("GET", u, nil), rules)
	wantErr(t, err, 401, errs.CodeInvalidGrant)

	now = regNow.Add(time.Hour)
	keys.revoked["t-olk"] = true
	_, err = s.Authenticate(httptest.NewRequest("GET", u, nil), rules)
	wantErr(t, err, 401, errs.CodeInvalidGrant)
}
