package auth

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/downloadgrant"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/session"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/secrets"
)

// The download grant as a credential of the stage (endpoints.md R-EP-021). The tests stand the dispatcher's answer in with a path
// prefix: the routes below /api/terraform/ declare the grant.

const (
	grantHostName = "quader.example.com"
	grantArchive  = "/api/terraform/infra/tf-local/v1/modules/acme/network/aws/1.2.0/archive.tar.gz"
	grantOther    = "/api/npm/web/npm-local/acme/-/acme-1.0.0.tgz"
)

// idTokens is fakeTokens with the token a grant names looked up by its ID, as the token service does by the ID's hash.
type idTokens struct {
	*fakeTokens
	byID map[string]string // token ID -> value
}

func (f idTokens) CheckID(ctx context.Context, id string, binds func([32]byte) bool, req token.Request) (token.Info, error) {
	raw, ok := f.byID[id]
	bound := ok && binds(token.Hash(raw))
	if !bound && req.Throttle != nil {
		req.Throttle.Count(ctx)
	}
	switch {
	case !ok:
		return token.Info{}, token.ErrUnknown
	case !bound:
		return token.Info{}, token.ErrNotBound
	}
	return f.Check(ctx, raw, req)
}

// grantCast is the cast of the grant tests: the API-key cast's tokens by ID, a token bound to another endpoint, a signer on a clock the
// test moves, and the stage over them.
type grantCast struct {
	apiKeyCast
	tokens       idTokens
	signer       *downloadgrant.Signer
	now          *time.Time
	lim          *countingLimiter
	bound        string
	stage        *Stage
	sessionsSeen *atomic.Int64
}

func newGrantCast(t *testing.T) *grantCast {
	t.Helper()
	c := &grantCast{apiKeyCast: newAPIKeyCast(t), lim: &countingLimiter{n: map[string]int{}}, sessionsSeen: &atomic.Int64{}}
	c.bound = newToken(t, token.TypePAT)
	c.ft.known[c.bound] = token.Info{ID: "t-bound", Type: token.TypePAT, Owner: alice, Scope: token.Scope{Inherit: true, Endpoints: []string{"customers"}}}
	c.tokens = idTokens{fakeTokens: c.ft, byID: map[string]string{
		"t-pat": c.pat, "t-sat": c.sat, "t-bob": c.bobPAT, "t-bound": c.bound,
		"t-revoked": c.revoked, "t-expired": c.expired, "t-frozen": c.ownerFrozen,
	}}
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	c.now = &now
	c.signer = grantSigner(t, c.now, "k1")
	sessions := countingSessions{fakeSessions: fakeSessions{info: session.Info{ID: "s1", Principal: bob}}, n: c.sessionsSeen}
	c.stage = New(Options{
		Tokens: c.tokens, Uses: c.ft, Grants: c.signer, Sessions: sessions, Limiter: c.lim, ClientAddr: clientAddr("203.0.113.7"),
		Principals: fakeStore{groups: map[string][]principal.GroupRef{alice.ID: {{ID: "g1", Name: "team-web"}}}}, BasicEnabled: true,
	})
	return c
}

// grantSigner is a signer over a ring of one key with the ID, on the clock now.
func grantSigner(t *testing.T, now *time.Time, keyID string) *downloadgrant.Signer {
	t.Helper()
	p := filepath.Join(t.TempDir(), keyID+".key")
	if err := os.WriteFile(p, []byte(base64.StdEncoding.EncodeToString(make([]byte, 32))), 0o600); err != nil {
		t.Fatal(err)
	}
	ring, err := secrets.Load(config.Secrets{EncryptionKeyFiles: []string{p}, ActiveKeyID: keyID})
	if err != nil {
		t.Fatal(err)
	}
	s, err := downloadgrant.NewSigner(ring, 300*time.Second, func() time.Time { return *now })
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// grantRules are the default endpoint's rules with the routes below /api/terraform/ declaring the grant, counting how often the stage
// asked.
func grantRules(asked *atomic.Int64) EndpointRules {
	ep := defaultRules()
	ep.DownloadGrantRoute = func(r *http.Request) bool {
		if asked != nil {
			asked.Add(1)
		}
		return strings.HasPrefix(r.URL.Path, "/api/terraform/")
	}
	return ep
}

// grantURL is the URL of path on the host with a grant for the token ID minted for mintPath.
func (c *grantCast) grantURL(host, path, mintPath, tokenID string) string {
	return "https://" + host + path + "?" + c.signer.Mint(grantHostName, mintPath, tokenID, token.Hash(c.tokens.byID[tokenID]), 0, nil)
}

// TestR_EP_021_AGrantIsDecidedAsItsTokensOwnRequest: a grant minted for a token on a declaring route authenticates the request as that
// token presented itself - the owner with its groups read at this request, the scope, the type and the expiry - with the method grant;
// the last use is recorded and nothing is counted against the address. A port in the Host header is not part of the host name.
func TestR_EP_021_AGrantIsDecidedAsItsTokensOwnRequest(t *testing.T) {
	c := newGrantCast(t)
	presented, err := c.stage.Authenticate(req("GET", "https://"+grantHostName+grantArchive, "Authorization", "Bearer "+c.pat), grantRules(nil))
	if err != nil {
		t.Fatal(err)
	}
	for _, host := range []string{grantHostName, grantHostName + ":8443", "Quader.Example.com"} {
		res, err := c.stage.Authenticate(req("GET", c.grantURL(host, grantArchive, grantArchive, "t-pat")), grantRules(nil))
		if err != nil {
			t.Fatalf("%s: %v", host, err)
		}
		if res.Credential.Method != MethodGrant {
			t.Fatalf("%s: method %q, want grant", host, res.Credential.Method)
		}
		if res.Credential.SecretSHA256 != ([32]byte{}) || presented.Credential.SecretSHA256 != token.Hash(c.pat) {
			t.Fatalf("%s: a request carries the hash a grant is minted with only when its token was presented", host)
		}
		res.Credential.Method, res.Credential.SecretSHA256 = presented.Credential.Method, presented.Credential.SecretSHA256
		if !reflect.DeepEqual(res, presented) {
			t.Fatalf("%s: the grant's result\n%+v\ndiffers from the presented token's\n%+v", host, res, presented)
		}
	}
	if c.lim.of("203.0.113.7") != 0 || len(c.ft.noted) != 4 || c.ft.noted[3] != "t-pat@203.0.113.7" {
		t.Fatalf("counted %d, last uses %v", c.lim.of("203.0.113.7"), c.ft.noted)
	}
}

// TestR_EP_021_ATokenThatMayNoLongerReadReadsNothingThroughItsGrant: the grant carries no authority of its own. The owner's groups are
// read at the request, so a group taken away after the minting is gone from the request the decision point decides (R-AUTHZ-002); a
// SAT's grant is the SAT's request and no other token's.
func TestR_EP_021_ATokenThatMayNoLongerReadReadsNothingThroughItsGrant(t *testing.T) {
	c := newGrantCast(t)
	groups := map[string][]principal.GroupRef{alice.ID: {{ID: "g1", Name: "team-web"}}}
	c.stage.o.Principals = fakeStore{groups: groups}
	u := c.grantURL(grantHostName, grantArchive, grantArchive, "t-pat")
	delete(groups, alice.ID)
	res, err := c.stage.Authenticate(req("GET", u), grantRules(nil))
	if err != nil || res.Principal.ID != alice.ID || len(res.Groups) != 0 {
		t.Fatalf("%+v %v: want alice without the group she left after the minting", res, err)
	}
	res, err = c.stage.Authenticate(req("GET", c.grantURL(grantHostName, grantArchive, grantArchive, "t-sat")), grantRules(nil))
	if err != nil || res.Credential.TokenID != "t-sat" || res.Credential.TokenType != token.TypeSAT {
		t.Fatalf("%+v %v: want the SAT", res, err)
	}
}

// TestR_EP_021_EveryRefusalOfAGrantIsInvalidGrant: a grant that does not verify, whose token is no longer valid, that the endpoint does
// not accept, or that stands on a route that declares none answers 401 invalid_grant on an endpoint that admits anonymous requests,
// never the anonymous result; a refusal of the grant itself, which looks nothing up, counts nothing against the address (R-AUTH-038), a
// refusal of its token as the validator counts it (-1: the fake's count is not the point).
func TestR_EP_021_EveryRefusalOfAGrantIsInvalidGrant(t *testing.T) {
	type tc struct {
		name    string
		url     func(c *grantCast) string
		rules   func() EndpointRules
		counted int
	}
	// The last but one character of a signature holds six bits of the MAC that binds the token; the last one holds two.
	altered := func(u string) string {
		i, repl := len(u)-2, "A"
		if u[i] == 'A' {
			repl = "B"
		}
		return u[:i] + repl + u[i+1:]
	}
	archive := func(id string) func(c *grantCast) string {
		return func(c *grantCast) string { return c.grantURL(grantHostName, grantArchive, grantArchive, id) }
	}
	sat := func() EndpointRules {
		ep := grantRules(nil)
		ep.TokenTypes = []token.Type{token.TypeSAT}
		return ep
	}
	for _, tc := range []tc{
		{"R-EP-021 a route that declares none", func(c *grantCast) string { return c.grantURL(grantHostName, grantOther, grantOther, "t-pat") }, nil, 0},
		{"R-EP-021 another path", func(c *grantCast) string {
			return c.grantURL(grantHostName, strings.Replace(grantArchive, "1.2.0", "1.3.0", 1), grantArchive, "t-pat")
		}, nil, 0},
		{"R-EP-021 another route of the module", func(c *grantCast) string {
			return c.grantURL(grantHostName, strings.TrimSuffix(grantArchive, "archive.tar.gz")+"download", grantArchive, "t-pat")
		}, nil, 0},
		{"R-EP-021 another host", func(c *grantCast) string { return c.grantURL("evil.example.com", grantArchive, grantArchive, "t-pat") }, nil, 0},
		{"R-EP-021 another token's ID", func(c *grantCast) string {
			return strings.Replace(archive("t-pat")(c), "qdr_tid=t-pat", "qdr_tid=t-bob", 1)
		}, nil, 0},
		{"R-EP-021 an altered signature", func(c *grantCast) string {
			return altered(archive("t-pat")(c))
		}, nil, 1},
		{"R-EP-021 an altered signature that ended in AA", func(c *grantCast) string {
			for life := time.Minute; ; life += time.Second { // one in 256 ends so
				u := "https://" + grantHostName + grantArchive + "?" + c.signer.Mint(grantHostName, grantArchive, "t-pat", token.Hash(c.pat), life, nil)
				if strings.HasSuffix(u, "AA") {
					return altered(u)
				}
			}
		}, nil, 1},
		{"R-EP-021 a key the ring does not hold", func(c *grantCast) string {
			return "https://" + grantHostName + grantArchive + "?" + grantSigner(t, c.now, "k9").Mint(grantHostName, grantArchive, "t-pat", token.Hash(c.pat), 0, nil)
		}, nil, 0},
		{"R-EP-021 a grant minted with the key ring and without the token's stored hash", func(c *grantCast) string {
			return "https://" + grantHostName + grantArchive + "?" + c.signer.Mint(grantHostName, grantArchive, "t-pat", [32]byte{}, 0, nil)
		}, nil, 1},
		{"R-EP-021 a passed qdr_exp", func(c *grantCast) string {
			u := archive("t-pat")(c)
			*c.now = c.now.Add(5 * time.Minute)
			return u
		}, nil, 0},
		{"R-EP-021 a malformed query", func(c *grantCast) string {
			return "https://" + grantHostName + grantArchive + "?qdr_exp=1&qdr_tid=t-pat"
		}, nil, 0},
		{"R-EP-021 a revoked token", archive("t-revoked"), nil, 1},
		{"R-EP-021 an expired token", archive("t-expired"), nil, 1},
		{"R-EP-021 a token that no longer exists", archive("t-gone"), nil, 1},
		{"R-EP-021 a token of a disabled owner", archive("t-frozen"), nil, -1},
		{"R-EP-010 a token type the endpoint does not accept", archive("t-pat"), sat, 0},
		{"R-EP-010 a token bound to another endpoint", archive("t-bound"), nil, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newGrantCast(t)
			rules := grantRules(nil)
			if tc.rules != nil {
				rules = tc.rules()
			}
			res, err := c.stage.Authenticate(req("GET", tc.url(c)), rules)
			if err == nil {
				t.Fatalf("authenticated %+v", res)
			}
			wantErr(t, err, 401, errs.CodeInvalidGrant)
			if n := c.lim.of("203.0.113.7"); tc.counted >= 0 && n != tc.counted {
				t.Fatalf("counted %d failures against the address, want %d", n, tc.counted)
			}
			if len(c.ft.noted) != 0 {
				t.Fatalf("a refused grant recorded a use: %v", c.ft.noted)
			}
		})
	}
}

// TestR_EP_021_AuthorizationDecidesOverAGrant: with Authorization on the request the header decides and the grant is ignored, even an
// invalid one, and the dispatcher is not asked; a rejected header never falls through to a valid grant. Without either, a declaring
// route is anonymous as before and costs no question.
func TestR_EP_021_AuthorizationDecidesOverAGrant(t *testing.T) {
	c := newGrantCast(t)
	var asked atomic.Int64
	broken := "https://" + grantHostName + grantArchive + "?qdr_exp=1&qdr_tid=t-bob&qdr_sig=v1.k1.x"
	res, err := c.stage.Authenticate(req("GET", broken, "Authorization", "Bearer "+c.pat), grantRules(&asked))
	if err != nil || res.Principal.Name != "alice" || res.Credential.Method != MethodBearer {
		t.Fatalf("a valid header beside a broken grant: %+v %v", res, err)
	}
	_, err = c.stage.Authenticate(req("GET", c.grantURL(grantHostName, grantArchive, grantArchive, "t-bob"), "Authorization", "Bearer "+c.revoked), grantRules(&asked))
	wantErr(t, err, 401, errs.CodeInvalidToken)
	res, err = c.stage.Authenticate(req("GET", "https://"+grantHostName+grantArchive+"?qdr%5Fsig=x"), grantRules(&asked))
	if err != nil || !res.Anonymous {
		t.Fatalf("no grant: %+v %v", res, err)
	}
	if asked.Load() != 0 {
		t.Fatalf("the route was asked %d times for requests that carry no grant the stage reads", asked.Load())
	}
}

// TestR_EP_021_AGrantDecidesOverTheSessionCookie: a grant ranks above the session cookie, valid or not, and the session is never
// validated beside it.
func TestR_EP_021_AGrantDecidesOverTheSessionCookie(t *testing.T) {
	c := newGrantCast(t)
	cookie := &http.Cookie{Name: SessionCookie, Value: "sess"}
	r := req("GET", c.grantURL(grantHostName, grantArchive, grantArchive, "t-pat"))
	r.AddCookie(cookie)
	res, err := c.stage.Authenticate(r, grantRules(nil))
	if err != nil || res.Principal.Name != "alice" || res.Credential.Method != MethodGrant {
		t.Fatalf("%+v %v", res, err)
	}
	r = req("GET", c.grantURL(grantHostName, grantArchive, grantArchive, "t-revoked"))
	r.AddCookie(cookie)
	_, err = c.stage.Authenticate(r, grantRules(nil))
	wantErr(t, err, 401, errs.CodeInvalidGrant)
	if c.sessionsSeen.Load() != 0 {
		t.Fatalf("the session was validated %d times beside a grant", c.sessionsSeen.Load())
	}
}

// TestR_EP_021_AStageWithoutTheSignerRefusesEveryGrant: a replica that has not wired the grants (the shell) refuses a grant as one that
// does not verify, never as anonymous.
func TestR_EP_021_AStageWithoutTheSignerRefusesEveryGrant(t *testing.T) {
	c := newGrantCast(t)
	s := New(Options{Tokens: c.tokens, Principals: fakeStore{}, ClientAddr: func(*http.Request) netip.Addr { return netip.Addr{} }})
	_, err := s.Authenticate(httptest.NewRequest("GET", c.grantURL(grantHostName, grantArchive, grantArchive, "t-pat"), nil), grantRules(nil))
	wantErr(t, err, 401, errs.CodeInvalidGrant)
}

// grantLFSPart is a part of a Hugging Face LFS object, a route that declares the upload grant (ADR-486, formats/huggingface.md R-HF-028).
const grantLFSPart = "/api/huggingface/ml/hf-local/acme/tiny.git/info/lfs/objects/4c2b0f0b5bd2b9c0bdbe5d7b9d1e3f4a5b6c7d8e9f00112233445566778899aa/10485760/1"

// TestR_HF_028_TheStageTakesAnUploadGrantOnlyOnAnUploadRoute: an upload grant on a route that declares it is decided as its token's own
// request with the method grant; a download grant there, an upload grant on a route of the download grant, and an upload grant on a
// stage that has not wired the upload grants are each 401 invalid_grant. Unit tier, milliseconds, no data.
func TestR_HF_028_TheStageTakesAnUploadGrantOnlyOnAnUploadRoute(t *testing.T) {
	c := newGrantCast(t)
	p := filepath.Join(t.TempDir(), "k1.key")
	if err := os.WriteFile(p, []byte(base64.StdEncoding.EncodeToString(make([]byte, 32))), 0o600); err != nil {
		t.Fatal(err)
	}
	ring, err := secrets.Load(config.Secrets{EncryptionKeyFiles: []string{p}, ActiveKeyID: "k1"})
	if err != nil {
		t.Fatal(err)
	}
	up, err := downloadgrant.NewUploadSigner(ring, time.Hour, func() time.Time { return *c.now })
	if err != nil {
		t.Fatal(err)
	}
	opts := Options{
		Tokens: c.tokens, Uses: c.ft, Grants: c.signer, UploadGrants: up, Limiter: c.lim, ClientAddr: clientAddr("203.0.113.7"),
		Principals: fakeStore{}, BasicEnabled: true,
	}
	stage := New(opts)
	rules := grantRules(nil)
	rules.UploadGrantRoute = func(r *http.Request) bool { return strings.HasPrefix(r.URL.Path, "/api/huggingface/") }
	at := func(path string, s interface {
		Mint(string, string, string, [32]byte, time.Duration, *time.Time) string
	},
	) string {
		return "https://" + grantHostName + path + "?" + s.Mint(grantHostName, path, "t-pat", token.Hash(c.pat), 0, nil)
	}
	res, err := stage.Authenticate(req("PUT", at(grantLFSPart, up)), rules)
	if err != nil || res.Principal.Name != "alice" || res.Credential.Method != MethodGrant {
		t.Fatalf("an upload grant on its part: %+v %v", res, err)
	}
	opts.UploadGrants = nil
	for name, c := range map[string]struct {
		stage *Stage
		url   string
	}{
		"a download grant on an upload route": {stage, at(grantLFSPart, c.signer)},
		"an upload grant on a download route": {stage, at(grantArchive, up)},
		"a stage without the upload grants":   {New(opts), at(grantLFSPart, up)},
	} {
		_, err := c.stage.Authenticate(req("PUT", c.url), rules)
		wantErr(t, err, 401, errs.CodeInvalidGrant)
		if e, ok := errs.As(err); !ok || (strings.Contains(c.url, "/lfs/") != strings.Contains(e.Detail, "upload grant")) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
