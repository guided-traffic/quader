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
	"github.com/guided-traffic/quader/internal/formats/huggingface"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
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
		Credential: caller.Credential{
			Method: m, TokenID: "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a20", TokenType: typ, TokenHash: caller.HashOf(tokenHash), ExpiresAt: expires,
		},
	}
}

// tokenHash stands in for the SHA-256 of the secret of the token of tokenCaller.
var tokenHash = [32]byte{1, 2, 3}

// TestR_EP_021_TheHostPutsTheRequestsTokenOnTheURL: Host.DownloadGrants().URL appends the grant of the token that authenticated the
// request to an absolute URL, which the authentication stage then verifies on that URL's host and path, the URL's own query kept; the
// expiry is never later than the token's.
func TestR_EP_021_TheHostPutsTheRequestsTokenOnTheURL(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	s := grantSigner(t, now)
	h := &Host{o: Options{Grants: s}}
	for _, m := range []caller.AuthMethod{caller.MethodBearer, caller.MethodBasic, caller.MethodAPIKey, caller.MethodGalaxyToken, caller.MethodBareToken} {
		for _, typ := range []caller.TokenType{caller.TokenPAT, caller.TokenSAT, caller.TokenCIT} {
			got, err := h.DownloadGrants().URL(requestOf(tokenCaller(m, typ, nil)), grantedArchive+"?a=1")
			if err != nil {
				t.Fatal(err)
			}
			u, _ := url.Parse(got)
			if !strings.HasPrefix(u.RawQuery, "a=1&qdr_exp=") || u.Path != strings.TrimPrefix(grantedArchive, "https://quader.example.com") {
				t.Fatalf("%s %s: %s", m, typ, got)
			}
			g, err := s.Verify(u.Hostname(), u.EscapedPath(), u.RawQuery)
			if err != nil || g.TokenID != "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a20" || !g.Binds(tokenHash) {
				t.Fatalf("%s %s: the stage's check of %s: %q %v", m, typ, got, g.TokenID, err)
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
	hashless := tokenCaller(caller.MethodBearer, caller.TokenPAT, nil)
	hashless.Credential.TokenHash = caller.TokenHash{}
	if got, err := h.DownloadGrants().URL(requestOf(hashless), grantedArchive); err == nil {
		t.Errorf("a caller without its token's hash got %q, which the stage would refuse", got)
	}
}

// TestR_EP_023_ARegistryTokensRequestGetsAGrantOfItsRoutesLife: on a route that declares RegistryTokenGrant, a request a registry token
// authenticated gets a grant for its own path that names the credential the token narrows (an Ollama key here) and lives as long as the
// route says, capped by that credential's expiry, not by the registry token's minutes; a route without the declaration, an anonymous
// registry token and a scan token get none, and a grant for another path is the format's error. A token's own request gets the route's
// life too.
func TestR_EP_023_ARegistryTokensRequestGetsAGrantOfItsRoutesLife(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	s := grantSigner(t, now)
	h := &Host{o: Options{Grants: s}}
	const blob = "https://models.example.com/v2/library/llama/blobs/sha256:0a"
	declaring := &formats.Route{DownloadGrant: true, RegistryTokenGrant: true, DownloadGrantTTL: 24 * time.Hour}
	at := func(p caller.Principal, route *formats.Route) *formats.Request {
		r := httptest.NewRequest("GET", "/v2/library/llama/blobs/sha256:0a", nil)
		return &formats.Request{Request: r.WithContext(caller.WithPrincipal(r.Context(), p)), Route: route}
	}
	registry := func(narrowedExpires *time.Time) caller.Principal {
		p := tokenCaller(caller.MethodBearer, caller.TokenOLK, nil)
		minutes := now.Add(5 * time.Minute)
		p.Credential.ExpiresAt = &minutes // the registry token's own expiry
		p.Credential.Registry = &caller.RegistryGrant{NarrowedExpiresAt: narrowedExpires}
		return p
	}
	expOf := func(t *testing.T, got string) string {
		t.Helper()
		u, _ := url.Parse(got)
		g, err := s.Verify(u.Hostname(), u.EscapedPath(), u.RawQuery)
		if err != nil || g.TokenID != "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a20" || !g.Binds(tokenHash) {
			t.Fatalf("the stage's check of %s: %q %v", got, g.TokenID, err)
		}
		return u.Query().Get(downloadgrant.ParamExpires)
	}

	got, err := h.DownloadGrants().URL(at(registry(nil), declaring), blob)
	if err != nil {
		t.Fatal(err)
	}
	if exp := expOf(t, got); exp != "1796990400" { // now + 24 h
		t.Fatalf("a key that does not expire: qdr_exp %s, want the route's day", exp)
	}
	keyEnds := now.Add(2 * time.Hour)
	got, _ = h.DownloadGrants().URL(at(registry(&keyEnds), declaring), blob)
	if exp := expOf(t, got); exp != "1796911200" { // now + 2 h
		t.Fatalf("a key that expires in two hours: qdr_exp %s", exp)
	}
	got, _ = h.DownloadGrants().URL(at(tokenCaller(caller.MethodBearer, caller.TokenPAT, nil), declaring), blob)
	if exp := expOf(t, got); exp != "1796990400" {
		t.Fatalf("a PAT's own request on the route: qdr_exp %s, want the route's day", exp)
	}

	anonymous := caller.AnonymousPrincipal()
	anonymous.Credential = caller.Credential{Method: caller.MethodBearer, Registry: &caller.RegistryGrant{}}
	scan := registry(nil)
	scan.Credential.Registry.Digest = "sha256:0a"
	for name, c := range map[string]struct {
		p     caller.Principal
		route *formats.Route
	}{
		"a route without RegistryTokenGrant": {registry(nil), &formats.Route{DownloadGrant: true}},
		"a request without a route":          {registry(nil), nil},
		"an anonymous registry token":        {anonymous, declaring},
		"a scan token":                       {scan, declaring},
	} {
		if got, err := h.DownloadGrants().URL(at(c.p, c.route), blob); err != nil || got != blob {
			t.Errorf("%s: %q %v, want the URL unchanged", name, got, err)
		}
	}
	if _, err := h.DownloadGrants().URL(at(registry(nil), declaring), "https://models.example.com/v2/library/other/blobs/sha256:0a"); err == nil {
		t.Error("a registry token's request got a grant for another path")
	}
}

// TestR_EP_023_AXetTokensRequestThroughAVirtualRepositoryGrantsLinksBelowIt: a Xet token's request that a member of a virtual
// repository serves gets grants for the links below the virtual repository the client addressed, which the format names
// (formats/huggingface.md R-HF-035, ADR-486); a link below the member, which the client never addressed, is the format's error.
func TestR_EP_023_AXetTokensRequestThroughAVirtualRepositoryGrantsLinksBelowIt(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	hf := huggingface.New()
	h := &Host{o: Options{Grants: grantSigner(t, now), Formats: func(id string) (formats.Format, bool) { return hf, id == string(huggingface.ID) }}}
	member := repository.Repository{ID: "10", Name: qname.Repo{Project: "team", Key: "hf-hub"}, Class: repository.Remote, Format: string(huggingface.ID)}
	virtual := repository.Assemble(repository.Repository{
		ID: "8", Name: qname.Repo{Project: "team", Key: "hf"}, Class: repository.Virtual, Format: string(huggingface.ID),
	}, []repository.Repository{member}, nil, 0)
	const commit = "7ae557604adf67be50417f59c2c2f167def9a775"
	const cas = "https://quader.example.com/api/huggingface/team/hf/api/xet/read/acme/tiny/" + commit
	p := tokenCaller(caller.MethodBearer, caller.TokenPAT, nil)
	p.Credential.Registry = &caller.RegistryGrant{}
	r := httptest.NewRequest("GET", "/api/huggingface/team/hf/api/xet/read/acme/tiny/"+commit+"/v1/reconstructions/"+strings.Repeat("a", 64), nil)
	ctx := httpserver.WithResolved(caller.WithPrincipal(r.Context(), p), httpserver.RequestInfo{BaseURL: "https://quader.example.com"})
	route := &formats.Route{XetToken: true, RegistryTokenGrant: true, DownloadGrant: true, DownloadGrantTTL: time.Hour}
	rq := &formats.Request{Request: r.WithContext(ctx), Route: route, Repo: &virtual, Host: h}
	mrq, err := rq.Member(&member)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := h.DownloadGrants().URL(mrq, cas+"/xorbs/"+strings.Repeat("b", 64)+"/0"); err != nil || !strings.Contains(got, downloadgrant.ParamExpires+"=") {
		t.Errorf("a xorb link below the virtual repository: %q %v, want it granted", got, err)
	}
	if _, err := h.DownloadGrants().URL(mrq, "https://quader.example.com/api/huggingface/team/hf-hub/api/xet/read/acme/tiny/"+commit+"/xorbs/"+strings.Repeat("b", 64)+"/0"); err == nil {
		t.Error("a link below the member, which the client never addressed, was granted")
	}
}
