package oidc

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/session"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/secrets"
)

// keyFile writes a key file of 32 random bytes for the key ID into dir.
func keyFile(t *testing.T, dir, id string) string {
	t.Helper()
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(dir, id+".key")
	if err := os.WriteFile(f, []byte(base64.StdEncoding.EncodeToString(b)), 0o600); err != nil {
		t.Fatal(err)
	}
	return f
}

// loadRing loads the key files; the last one's key is active.
func loadRing(t *testing.T, files ...string) *secrets.KeyRing {
	t.Helper()
	r, err := secrets.Load(config.Secrets{EncryptionKeyFiles: files, ActiveKeyID: config.KeyIDOf(files[len(files)-1])})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// testRing is a key ring of one new key.
func testRing(t *testing.T, id string) *secrets.KeyRing {
	t.Helper()
	return loadRing(t, keyFile(t, t.TempDir(), id))
}

func testSealer(t *testing.T, ring *secrets.KeyRing) *flowSealer {
	t.Helper()
	fs, err := newFlowSealer(ring)
	if err != nil {
		t.Fatal(err)
	}
	return fs
}

// refusingProvisioner records the logins that reached it and refuses each, so a callback ends before the session store.
type refusingProvisioner struct {
	mu       sync.Mutex
	subjects []string
}

func (r *refusingProvisioner) SignIn(_ context.Context, c principal.LoginClaims) (principal.Principal, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.subjects = append(r.subjects, c.Subject)
	return principal.Principal{}, principal.ErrNotProvisioned
}

// started is one flow a browser started: the callback's query and the two cookies.
type started struct {
	state, nonce, challenge string
	binding, flow           string
}

func start(t *testing.T, s *Service, provider, binding, returnTo string) started {
	t.Helper()
	out, err := s.StartFlow(context.Background(), StartInput{ProviderID: provider, Binding: binding, ReturnTo: returnTo})
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(out.AuthorizationURL)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if out.Flow.Name != FlowCookieName(q.Get("state")) {
		t.Fatalf("the flow cookie %q is not named after the state", out.Flow.Name)
	}
	return started{state: q.Get("state"), nonce: q.Get("nonce"), challenge: q.Get("code_challenge"), binding: out.Binding, flow: out.Flow.Value}
}

func (f started) callback(provider, code string) CallbackInput {
	return CallbackInput{ProviderID: provider, Query: url.Values{"state": {f.state}, "code": {code}}, Binding: f.binding, Flow: f.flow}
}

func reasonOf(t *testing.T, err error) string {
	t.Helper()
	var f *LoginFailure
	if !errors.As(err, &f) {
		t.Fatalf("the callback answered %v, want a login failure", err)
	}
	return f.Reason
}

// A callback opens the flow cookie the browser presents and refuses every cookie that is not the live flow of this browser
// and this state (R-AUTH-005, R-AUTH-006, Q-AUTH-611). Each refused callback ends before the token endpoint: the provider's
// endpoint is unreachable here, so reaching it would end in token_exchange_failed. Tier: unit, no network, about 2 KB of
// cookies; well under 0.1 s.
func TestR_AUTH_006_ACallbackRefusesAFlowCookieThatIsNotThisBrowsersLiveFlow(t *testing.T) {
	now := time.Now()
	clock := now
	second := testProvider(t, nil)
	second.ID = "second"
	s := &Service{
		o:   Options{Audit: &eventSpy{}, Now: func() time.Time { return clock }},
		log: quiet, byID: map[string]*Provider{"corp": testProvider(t, nil), "second": second}, flow: testSealer(t, testRing(t, "k1")),
	}
	ctx := context.Background()
	f := start(t, s, "corp", "", "/ui/repos")

	t.Run("R-AUTH-006 a flow cookie presented with another browser's binding is browser_mismatch", func(t *testing.T) {
		in := f.callback("corp", "c")
		in.Binding = session.NewSecret()
		_, err := s.Callback(ctx, in)
		if r := reasonOf(t, err); r != ReasonBrowserMismatch {
			t.Fatalf("reason %s, want %s", r, ReasonBrowserMismatch)
		}
	})
	t.Run("R-AUTH-006 a flow cookie past its 10 minutes is flow_expired, whatever the browser's Max-Age did", func(t *testing.T) {
		clock = now.Add(flowTTL + time.Second)
		defer func() { clock = now }()
		_, err := s.Callback(ctx, f.callback("corp", "c"))
		if r := reasonOf(t, err); r != ReasonFlowExpired {
			t.Fatalf("reason %s, want %s", r, ReasonFlowExpired)
		}
	})
	t.Run("R-AUTH-006 a tampered flow cookie is flow_expired", func(t *testing.T) {
		in := f.callback("corp", "c")
		kid, b64, _ := strings.Cut(in.Flow, ":")
		i := len(b64) / 2
		flip := byte('A')
		if b64[i] == 'A' {
			flip = 'B'
		}
		in.Flow = kid + ":" + b64[:i] + string(flip) + b64[i+1:]
		_, err := s.Callback(ctx, in)
		if r := reasonOf(t, err); r != ReasonFlowExpired {
			t.Fatalf("reason %s, want %s", r, ReasonFlowExpired)
		}
	})
	t.Run("R-AUTH-006 the flow cookie of one state presented with another state is flow_expired", func(t *testing.T) {
		other := start(t, s, "corp", f.binding, "/ui/")
		in := other.callback("corp", "c")
		in.Flow = f.flow
		_, err := s.Callback(ctx, in)
		if r := reasonOf(t, err); r != ReasonFlowExpired {
			t.Fatalf("reason %s, want %s", r, ReasonFlowExpired)
		}
	})
	t.Run("R-AUTH-006 a callback without a flow cookie is flow_expired", func(t *testing.T) {
		in := f.callback("corp", "c")
		in.Flow = ""
		_, err := s.Callback(ctx, in)
		if r := reasonOf(t, err); r != ReasonFlowExpired {
			t.Fatalf("reason %s, want %s", r, ReasonFlowExpired)
		}
	})
	t.Run("R-AUTH-006 a flow cookie of a key the ring no longer holds is flow_expired", func(t *testing.T) {
		rotated := &Service{o: s.o, log: quiet, byID: s.byID, flow: testSealer(t, testRing(t, "k2"))}
		_, err := rotated.Callback(ctx, f.callback("corp", "c"))
		if r := reasonOf(t, err); r != ReasonFlowExpired {
			t.Fatalf("reason %s, want %s", r, ReasonFlowExpired)
		}
	})
	t.Run("R-AUTH-006 another provider's flow cookie presented at this callback is provider_mismatch", func(t *testing.T) {
		_, err := s.Callback(ctx, start(t, s, "second", "", "/ui/").callback("corp", "c"))
		if r := reasonOf(t, err); r != ReasonProviderMismatch {
			t.Fatalf("reason %s, want %s", r, ReasonProviderMismatch)
		}
	})
}

// Two sign-ins started in one browser, as from two tabs, share the binding and keep a flow cookie each (R-AUTH-005): completed
// in the other order, each callback opens its own flow, redeems its code with its own PKCE verifier, matches its own nonce and
// keeps its own return path. The provider here checks the verifier against the challenge of the code's authorization request.
// Both reach the provisioner, the last step before the session (whose store is the integration area's); the provisioner here
// refuses, so no session store is needed. A cookie sealed before a rotation of the ring still opens afterwards. Tier: unit, one
// loopback listener, a few KB; well under 0.5 s.
func TestR_AUTH_005_TwoFlowsInOneBrowserBothComplete(t *testing.T) {
	rs := newRSASigner(t, "k1", "RS256")
	now := time.Now()
	type grant struct{ challenge, nonce, sub string }
	var (
		mu     sync.Mutex
		grants = map[string]grant{}
	)
	idp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		mu.Lock()
		g, ok := grants[r.PostForm.Get("code")]
		delete(grants, r.PostForm.Get("code")) // a code is redeemed once
		mu.Unlock()
		sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
		if !ok || base64.RawURLEncoding.EncodeToString(sum[:]) != g.challenge {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		c := goodClaims(now, g.nonce)
		c["sub"] = g.sub
		_ = json.NewEncoder(w).Encode(map[string]string{"id_token": rs.sign(t, nil, c), "access_token": "a"})
	}))
	t.Cleanup(idp.Close)

	p := testProvider(t, nil, rs)
	p.doc.TokenEndpoint = idp.URL + "/token"
	cfg := config.Outbound{TLS: config.OutboundTLS{UseSystemRoots: true, MinVersion: "1.2"}}
	cfg.AddressPolicy.AllowCIDRs = []string{"127.0.0.0/8", "::1/128"}
	p.http = outbound.New(cfg).Client(outboundPurposeLogin)
	prov := &refusingProvisioner{}
	dir := t.TempDir()
	k1 := keyFile(t, dir, "k1")
	s := &Service{
		o: Options{Audit: &eventSpy{}, Provisioner: prov}, log: quiet, byID: map[string]*Provider{"corp": p},
		flow: testSealer(t, loadRing(t, k1)),
	}

	tab1 := start(t, s, "corp", "", "/ui/one")
	tab2 := start(t, s, "corp", tab1.binding, "/ui/two")
	if tab1.binding != tab2.binding || tab1.flow == tab2.flow || FlowCookieName(tab1.state) == FlowCookieName(tab2.state) {
		t.Fatal("the two tabs do not share the binding with a flow cookie each")
	}
	mu.Lock()
	grants["code-1"] = grant{tab1.challenge, tab1.nonce, "s-one"}
	grants["code-2"] = grant{tab2.challenge, tab2.nonce, "s-two"}
	mu.Unlock()
	// The ring is rotated between start and callback: the cookies were sealed under k1, the ring now seals under k2.
	s.flow = testSealer(t, loadRing(t, k1, keyFile(t, dir, "k2")))

	for _, c := range []struct {
		tab              started
		code, sub, after string
	}{{tab2, "code-2", "s-two", "/ui/two"}, {tab1, "code-1", "s-one", "/ui/one"}} {
		done, lerr := s.callback(context.Background(), c.tab.callback("corp", c.code), p)
		if lerr == nil || lerr.reason != ReasonNotProvisioned {
			t.Fatalf("the flow of %s ended with %v before the provisioner", c.after, lerr)
		}
		if done.returnTo != c.after {
			t.Fatalf("the flow of %s returns to %q", c.after, done.returnTo)
		}
	}
	if len(prov.subjects) != 2 || prov.subjects[0] != "s-two" || prov.subjects[1] != "s-one" {
		t.Fatalf("the provisioner saw %v, want both flows in the order they completed", prov.subjects)
	}
}

// A return path of up to MaxReturnTo bytes is kept, a longer one ends at /ui/ like any path the sign-in refuses; with it, the
// longest provider ID, a reauth session and a key ID of 64 characters, the flow cookie's name and value stay under 2 KiB
// (R-AUTH-005). Tier: unit, in memory.
func TestR_AUTH_005_TheFlowCookieOfTheLongestReturnPathStaysUnder2KiB(t *testing.T) {
	longest := "/ui/" + strings.Repeat("a", MaxReturnTo-4)
	if got := SafeReturnTo(longest); got != longest {
		t.Fatalf("a return path of %d bytes was replaced by %q", len(longest), got)
	}
	if got := SafeReturnTo(longest + "a"); got != "/ui/" {
		t.Fatalf("a return path of %d bytes was kept", len(longest)+1)
	}
	fs := testSealer(t, testRing(t, strings.Repeat("k", 64)))
	state := session.NewSecret()
	value, err := fs.seal(state, flowState{
		ProviderID: strings.Repeat("p", 32), BindingSha256: session.Hash("b"), CodeVerifier: session.NewSecret(),
		NonceSha256: session.Hash("n"), Purpose: purposeReauth, ReauthSessionID: "01234567-89ab-cdef-0123-456789abcdef",
		ReturnTo: longest, Expires: time.Now().Add(flowTTL),
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(FlowCookieName(state)) + 1 + len(value); n > 2048 {
		t.Fatalf("the flow cookie's name and value take %d bytes", n)
	}
	got, lerr := fs.open(state, value, time.Now())
	if lerr != nil || got.ReturnTo != longest || got.Purpose != purposeReauth || got.ReauthSessionID == "" {
		t.Fatalf("the cookie opened as %+v, %v", got, lerr)
	}
}
