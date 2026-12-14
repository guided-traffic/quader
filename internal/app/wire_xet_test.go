package app

import (
	"crypto/rand"
	"encoding/base64"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/registrytoken"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/secrets"
)

func xetSigner(t *testing.T) *registrytoken.Signer {
	t.Helper()
	p := filepath.Join(t.TempDir(), "k1.key")
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	if err := os.WriteFile(p, []byte(base64.StdEncoding.EncodeToString(key)), 0o600); err != nil {
		t.Fatal(err)
	}
	ring, err := secrets.Load(config.Secrets{EncryptionKeyFiles: []string{p}, ActiveKeyID: "k1"})
	if err != nil {
		t.Fatal(err)
	}
	s, err := registrytoken.NewSigner(ring, "0192f0a1-6b1e-7c3d-8e4f-5a6b7c8d9e0f", 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// TestR_HF_029_AXetTokenIsIssuedForThePresentedQuaderToken (formats/huggingface.md R-HF-029): the token route's request of a PAT gets a
// Xet token of push on the addressed repository and the model, bound to that PAT, which the signer verifies; a request of a registry
// token, of a session or of an anonymous caller who asks push gets none, an anonymous caller who asks pull gets one. Unit tier,
// milliseconds, no data.
func TestR_HF_029_AXetTokenIsIssuedForThePresentedQuaderToken(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	s := xetSigner(t)
	x := xetIssuer{signer: s, now: func() time.Time { return now }}
	repo := qname.Repo{Project: "ml", Key: "hf-local"}
	pat, err := token.Generate(token.TypePAT)
	if err != nil {
		t.Fatal(err)
	}
	request := func(p caller.Principal, auth string, route formats.Route) *formats.Request {
		r := httptest.NewRequest("GET", "/api/huggingface/ml/hf-local/api/models/acme/tiny/xet-write-token/main", nil)
		if auth != "" {
			r.Header.Set("Authorization", auth)
		}
		r = r.WithContext(caller.WithPrincipal(r.Context(), p))
		return &formats.Request{Request: r, Repo: &repository.Repository{Name: repo}, Route: &route, Subject: authz.Subject{Endpoint: "default"}}
	}
	alice := caller.Principal{
		Kind: caller.KindUser, ID: "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a10",
		Credential: caller.Credential{Method: caller.MethodBearer, TokenID: "t1", TokenType: caller.TokenPAT},
	}

	tok, exp, err := x.Issue(request(alice, "Bearer "+pat, formats.Route{}), "acme/tiny", true)
	if err != nil || !exp.Equal(now.Add(registrytoken.XetLifetime)) {
		t.Fatalf("Issue = %v, %v", exp, err)
	}
	c, err := s.Verify(tok, "default", now)
	if err != nil {
		t.Fatal(err)
	}
	if !c.Xet || c.PrincipalID != alice.ID || c.Binding.TokenID != "t1" || c.Binding.SecretSHA256 != token.Hash(pat) ||
		!c.Grant.Allows(repo, "acme/tiny", registrytoken.Push) || c.Grant.Allows(repo, "acme/tiny", registrytoken.Pull) {
		t.Fatalf("claims %+v", c)
	}

	narrowed := alice
	narrowed.Credential.Registry = &caller.RegistryGrant{}
	session := caller.Principal{Kind: caller.KindUser, ID: alice.ID, Credential: caller.Credential{Method: caller.MethodSession, SessionID: "s1"}}
	for name, c := range map[string]struct {
		rq   *formats.Request
		kind errs.Kind
	}{
		"a registry token":        {request(narrowed, "Bearer "+pat, formats.Route{}), errs.Forbidden},
		"a session":               {request(session, "", formats.Route{}), errs.Forbidden},
		"an anonymous push":       {request(caller.AnonymousPrincipal(), "", formats.Route{}), errs.Unauthenticated},
		"a header of another PAT": {request(alice, "Bearer opaque", formats.Route{}), errs.Forbidden},
	} {
		if _, _, err := x.Issue(c.rq, "acme/tiny", true); errs.KindOf(err) != c.kind {
			t.Errorf("%s: %v, want %v", name, err, c.kind)
		}
	}
	if _, _, err := x.Issue(request(caller.AnonymousPrincipal(), "", formats.Route{}), "acme/tiny", false); err != nil {
		t.Errorf("an anonymous pull: %v", err)
	}
}
