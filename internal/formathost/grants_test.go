package formathost

import (
	"encoding/base64"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/downloadgrant"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/secrets"
)

const grantedArchive = "https://quader.example.com/api/terraform/infra/tf-local/v1/modules/acme/network/aws/1.2.0/archive.tar.gz"

func grantSigner(t *testing.T, now time.Time) *downloadgrant.Signer {
	t.Helper()
	p := filepath.Join(t.TempDir(), "k1.key")
	if err := os.WriteFile(p, []byte(base64.StdEncoding.EncodeToString(make([]byte, 32))), 0o600); err != nil {
		t.Fatal(err)
	}
	ring, err := secrets.Load(config.Secrets{EncryptionKeyFiles: []string{p}, ActiveKeyID: "k1"})
	if err != nil {
		t.Fatal(err)
	}
	s, err := downloadgrant.NewSigner(ring, 300*time.Second, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// requestOf is a request of the format contract whose caller the authentication stage stored as p.
func requestOf(p caller.Principal) *formats.Request {
	r := httptest.NewRequest("GET", "/api/terraform/infra/tf-local/v1/modules/acme/network/aws/1.2.0/download", nil)
	return &formats.Request{Request: r.WithContext(caller.WithPrincipal(r.Context(), p))}
}

func tokenCaller(m caller.AuthMethod, typ caller.TokenType, expires *time.Time) caller.Principal {
	return caller.Principal{
		Kind: caller.KindUser, ID: "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a10", Name: "alice",
		Credential: caller.Credential{Method: m, TokenID: "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a20", TokenType: typ, ExpiresAt: expires},
	}
}

// TestR_EP_021_TheHostPutsTheRequestsTokenOnTheURL: Host.DownloadGrants().URL appends the grant of the token that authenticated the
// request to an absolute URL, which the authentication stage then verifies on that URL's host and path, the URL's own query kept; the
// expiry is never later than the token's.
func TestR_EP_021_TheHostPutsTheRequestsTokenOnTheURL(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	s := grantSigner(t, now)
	h := &Host{o: Options{Grants: s}}
	for _, m := range []caller.AuthMethod{caller.MethodBearer, caller.MethodBasic, caller.MethodAPIKey, caller.MethodGalaxyToken} {
		for _, typ := range []caller.TokenType{caller.TokenPAT, caller.TokenSAT, caller.TokenCIT} {
			got, err := h.DownloadGrants().URL(requestOf(tokenCaller(m, typ, nil)), grantedArchive+"?a=1")
			if err != nil {
				t.Fatal(err)
			}
			u, _ := url.Parse(got)
			if !strings.HasPrefix(u.RawQuery, "a=1&qdr_exp=") || u.Path != strings.TrimPrefix(grantedArchive, "https://quader.example.com") {
				t.Fatalf("%s %s: %s", m, typ, got)
			}
			id, err := s.Verify(u.Hostname(), u.EscapedPath(), u.RawQuery)
			if err != nil || id != "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a20" {
				t.Fatalf("%s %s: the stage's check of %s: %q %v", m, typ, got, id, err)
			}
		}
	}
	soon := now.Add(time.Minute)
	got, _ := h.DownloadGrants().URL(requestOf(tokenCaller(caller.MethodBearer, caller.TokenCIT, &soon)), grantedArchive)
	if !strings.Contains(got, "qdr_exp=1796904060&") {
		t.Fatalf("a CI token that expires in a minute: %s", got)
	}
}

// TestR_EP_021_ARequestNoTokenAuthenticatedGetsTheURLUnchanged: an anonymous request, a session, a client certificate, a registry token
// and a request that a grant authenticated get no grant (a grant cannot renew itself); a host without the signer hands every URL out
// unchanged; a URL that is not absolute is a programming error of the format.
func TestR_EP_021_ARequestNoTokenAuthenticatedGetsTheURLUnchanged(t *testing.T) {
	h := &Host{o: Options{Grants: grantSigner(t, time.Now())}}
	session := caller.Principal{Kind: caller.KindUser, ID: "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a10", Credential: caller.Credential{Method: caller.MethodSession, SessionID: "s1"}}
	registry := tokenCaller(caller.MethodBearer, caller.TokenPAT, nil)
	registry.Credential.Registry = &caller.RegistryGrant{}
	for name, p := range map[string]caller.Principal{
		"anonymous":          caller.AnonymousPrincipal(),
		"a session":          session,
		"a certificate":      {Kind: caller.KindCertificate, Name: "CN=x", Credential: caller.Credential{Method: caller.MethodClientCertificate}},
		"a registry token":   registry,
		"a grant":            tokenCaller(caller.MethodGrant, caller.TokenPAT, nil),
		"a link":             {Kind: caller.KindLink, Credential: caller.Credential{Method: caller.MethodLink}},
		"a token of no type": tokenCaller(caller.MethodBearer, "bst", nil),
	} {
		got, err := h.DownloadGrants().URL(requestOf(p), grantedArchive)
		if err != nil || got != grantedArchive {
			t.Errorf("%s: %q %v, want the URL unchanged", name, got, err)
		}
	}
	if got, err := (&Host{}).DownloadGrants().URL(requestOf(tokenCaller(caller.MethodBearer, caller.TokenPAT, nil)), grantedArchive); err != nil || got != grantedArchive {
		t.Errorf("a host without grants: %q %v", got, err)
	}
	if _, err := h.DownloadGrants().URL(requestOf(tokenCaller(caller.MethodBearer, caller.TokenPAT, nil)), "/api/terraform/x"); err == nil {
		t.Error("a relative URL got a grant")
	}
}
