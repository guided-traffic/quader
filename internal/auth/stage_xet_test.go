package auth

import (
	"encoding/base64"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/registrytoken"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/errs"
)

// The Xet token in the stage (formats/huggingface.md R-HF-029, R-HF-030, R-HF-034, Q-HF-69). The tests stand the dispatcher's answer in
// with a path: the routes below api/xet/read/ and api/xet/write/ declare formats.Route.XetToken.

const (
	xetRecon = "/api/huggingface/web/hf-local/api/xet/read/acme/tiny/7ae557604adf67be50417f59c2c2f167def9a775/v1/reconstructions/" +
		"4c2b0f0b5bd2b9c0bdbe5d7b9d1e3f4a5b6c7d8e9f00112233445566778899aa"
	xetModelInfo = "/api/huggingface/web/hf-local/api/models/acme/tiny"
	xetShard     = "/api/huggingface/web/hf-local/api/xet/write/acme/tiny/" +
		"00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff/v1/shards"
)

// xetRules are the default endpoint's rules with the routes below api/xet/read/ declaring the Xet token and the grant, and those below
// api/xet/write/ the Xet token.
func xetRules() EndpointRules {
	ep := defaultRules()
	ep.DownloadGrantRoute = func(r *http.Request) bool { return strings.Contains(r.URL.Path, "/api/xet/read/") }
	ep.XetTokenRoute = func(r *http.Request) bool {
		return strings.Contains(r.URL.Path, "/api/xet/read/") || strings.Contains(r.URL.Path, "/api/xet/write/")
	}
	return ep
}

// xetToken issues a Xet token of the fixture's PAT for the model acme/tiny: a read's, or with access XetWrite an upload's.
func (f *registryFixture) xetToken(t *testing.T, access registrytoken.XetAccess) string {
	t.Helper()
	tok, _, err := f.signer.IssueXet(registrytoken.XetRequest{
		PrincipalKind: string(alice.Kind), PrincipalID: alice.ID, Endpoint: "default", Repo: regRepo, Model: "acme/tiny",
		Binding: registrytoken.Binding{TokenID: "t1", TokenType: "pat", SecretSHA256: token.Hash(f.pat)}, Access: access,
	}, regNow)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

// TestR_HF_029_AXetTokenIsAcceptedOnAXetRouteAlone: a Xet token on a route that declares the Xet token is a request of the Quader token's
// principal with its one grant entry as the ceiling; it is refused below /v2/, on a route of the format that declares none and where the
// endpoint asks no route, and an OCI registry token is refused on a Xet route, each without a token lookup; an upload's token passes on
// a CAS write route with push as its ceiling; the revocation of its Quader token ends it (R-HF-029, R-HF-030, Q-HF-69, R-AUTH-023). Unit
// tier, milliseconds; no data.
func TestR_HF_029_AXetTokenIsAcceptedOnAXetRouteAlone(t *testing.T) {
	f := newRegistryFixture(t)
	xet := f.xetToken(t, registrytoken.XetRead)
	res, err := f.stage.Authenticate(req("GET", xetRecon, "Authorization", "Bearer "+xet), xetRules())
	if err != nil {
		t.Fatal(err)
	}
	c := res.Credential
	if res.Principal.ID != alice.ID || c.TokenID != "t1" || c.Registry == nil || !c.Registry.Allows(regRepo, "acme/tiny", registrytoken.Pull) ||
		c.Registry.Allows(regRepo, "acme/tiny", registrytoken.Push) || c.Registry.Allows(regRepo, "app", registrytoken.Pull) {
		t.Fatalf("result %+v", res)
	}
	if c.ExpiresAt == nil || !c.ExpiresAt.Equal(regNow.Add(registrytoken.XetLifetime)) {
		t.Errorf("expiry %v, want the Xet token's", c.ExpiresAt)
	}
	up, err := f.stage.Authenticate(req("POST", xetShard, "Authorization", "Bearer "+f.xetToken(t, registrytoken.XetWrite)), xetRules())
	if err != nil {
		t.Fatal(err)
	}
	if g := up.Credential.Registry; up.Principal.ID != alice.ID || g == nil || !g.Allows(regRepo, "acme/tiny", registrytoken.Push) ||
		g.Allows(regRepo, "acme/other", registrytoken.Push) {
		t.Fatalf("an upload's token: %+v", up)
	}
	calls := f.ft.calls.Load()
	for name, r := range map[string]struct {
		rq    *http.Request
		rules EndpointRules
	}{
		"below /v2/":                 {req("GET", "/v2/web/docker-local/app/manifests/1", "Authorization", "Bearer "+xet), xetRules()},
		"a route that declares none": {req("GET", xetModelInfo, "Authorization", "Bearer "+xet), xetRules()},
		"an endpoint that asks none": {req("GET", xetRecon, "Authorization", "Bearer "+xet), defaultRules()},
		"an OCI registry token":      {req("GET", xetRecon, "Authorization", "Bearer "+f.issue(t, false)), xetRules()},
		"an OCI token on a write":    {req("POST", xetShard, "Authorization", "Bearer "+f.issue(t, false)), xetRules()},
	} {
		if _, err := f.stage.Authenticate(r.rq, r.rules); err == nil {
			t.Errorf("%s: authenticated", name)
		} else {
			wantErr(t, err, 401, errs.CodeInvalidToken)
		}
	}
	if f.ft.calls.Load() != calls {
		t.Errorf("%d token lookups for refused tokens", f.ft.calls.Load()-calls)
	}
	// R-AUTH-023: the Quader token's revocation ends its Xet token.
	f.ft.mu.Lock()
	delete(f.ft.known, f.pat)
	f.ft.errFor = map[string]error{f.pat: token.ErrRevoked}
	f.ft.mu.Unlock()
	_, err = f.stage.Authenticate(req("GET", xetRecon, "Authorization", "Bearer "+xet), xetRules())
	wantErr(t, err, 401, errs.CodeInvalidToken)
}

// TestR_HF_034_AnExpiredXorbLinkAnswers403: a grant that has expired on a Xet route answers 403 invalid_grant, on which hf_xet asks for
// the reconstruction again, and counts no failure against the address; on every other route it stays R-EP-021's 401 (R-HF-034,
// R-EP-021). Unit tier, milliseconds; no data.
func TestR_HF_034_AnExpiredXorbLinkAnswers403(t *testing.T) {
	c := newGrantCast(t)
	xorb := "/api/huggingface/web/hf-local/api/xet/read/acme/tiny/7ae557604adf67be50417f59c2c2f167def9a775/xorbs/" +
		"4c2b0f0b5bd2b9c0bdbe5d7b9d1e3f4a5b6c7d8e9f00112233445566778899aa/0"
	u := "https://" + grantHostName + xorb + "?" + c.signer.Mint(grantHostName, xorb, "t-pat", token.Hash(c.pat), time.Hour, nil)
	if res, err := c.stage.Authenticate(req("GET", u), xetRules()); err != nil || res.Credential.Method != MethodGrant {
		t.Fatalf("a live link: %+v %v", res, err)
	}
	*c.now = c.now.Add(time.Hour)
	_, err := c.stage.Authenticate(req("GET", u), xetRules())
	wantErr(t, err, 403, errs.CodeInvalidGrant)
	if n := c.lim.of("203.0.113.7"); n != 0 {
		t.Errorf("counted %d failures against the address", n)
	}
	archive := c.grantURL(grantHostName, grantArchive, grantArchive, "t-pat")
	*c.now = c.now.Add(5 * time.Minute)
	_, err = c.stage.Authenticate(req("GET", archive), grantRules(nil))
	wantErr(t, err, 401, errs.CodeInvalidGrant)
}

// TestR_HF_029_TheXetTokenBindsThePresentedQuaderToken: the binding of a Xet token is the SHA-256 of the Quader token the token route's
// request presents, as Bearer, as Basic's password or in the Hub spelling; a request with no Quader token presents none. Unit tier,
// microseconds, no data.
func TestR_HF_029_TheXetTokenBindsThePresentedQuaderToken(t *testing.T) {
	pat := newToken(t, token.TypePAT)
	hub := token.HubSpelling(pat)
	for name, r := range map[string]*http.Request{
		"Bearer":           req("GET", "/x", "Authorization", "Bearer "+pat),
		"Basic":            req("GET", "/x", "Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("u:"+pat))),
		"the Hub spelling": req("GET", "/x", "Authorization", "Bearer "+hub),
	} {
		if sum, ok := PresentedTokenSHA256(r); !ok || sum != token.Hash(pat) {
			t.Errorf("%s: %x %v", name, sum, ok)
		}
	}
	for name, r := range map[string]*http.Request{
		"no header":       req("GET", "/x"),
		"no Quader token": req("GET", "/x", "Authorization", "Bearer opaque"),
	} {
		if _, ok := PresentedTokenSHA256(r); ok {
			t.Errorf("%s presents a token", name)
		}
	}
}
