//go:build integration

package login

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/oauth2"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/auth/session"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// The command-line login (identity-and-authentication.md R-AUTH-034, R-AUTH-035, R-AUTH-036) on two replicas of the full stack: npm's
// web login with its address binding, its legacy login and logout, the device grant and Terraform's authorization code grant through
// golang.org/x/oauth2, with the steps of one login on alternating replicas. The approval is the API's, from a browser session. Data:
// bytes; about 12 s, most of it the 5 s interval of the device grant's first poll.

// npmLogin is where npm's web login starts for the repository key of the default project.
func npmLogin(key string) string { return "/api/npm/it/" + key + "/-/v1/login" }

type cliEnv struct {
	t      *testing.T
	st     *testenv.Stack
	a, b   *testenv.Replica
	alice  testenv.Person
	tokA   string
	aliceB testenv.Browser
	rootB  testenv.Browser // an administrator's
}

// at is the cliEnv as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *cliEnv) at(t *testing.T) *cliEnv {
	if e == nil {
		return nil
	}
	c := *e
	c.t = t
	c.st = e.st.For(t)
	return &c
}

func newCLIEnv(t *testing.T) *cliEnv {
	t.Helper()
	st := testenv.NewStack(t, testenv.StackOptions{Name: "clilogin", SignIn: true, Valkey: true, Env: []string{
		// The test's requests come from the loopback; a forwarded address stands for another network (R-ARCH-006).
		`QUADER_SERVER_TRUSTED_PROXIES=["127.0.0.1/32","::1/128"]`,
	}})
	e := &cliEnv{t: t, st: st}
	e.alice = st.User("alice")
	st.Repository("npm-local", "local", "npm", "")
	st.Policy("npm-readers", []string{"read"}, []string{"npm-local"}, e.alice)
	// Whoever signs in sees npm-local, so each person of testWithdrawnApprovals may approve a login at it; nobody but the administrator
	// sees npm-hidden.
	st.Exec("UPDATE project SET visibility = 'internal' WHERE key = 'it'")
	st.Exec("UPDATE repositories SET visibility_artifacts = 'internal' WHERE key = 'npm-local'")
	st.Repository("npm-hidden", "local", "npm", "")
	e.tokA = st.Token(e.alice, scope.Default())
	e.aliceB = st.BrowserSession(e.alice)
	root := st.User("root-admin")
	st.Bind("admin", root)
	e.rootB = st.BrowserSession(root)
	e.a = st.Start(t, testenv.ReplicaOptions{Name: "web-a"})
	e.b = st.Start(t, testenv.ReplicaOptions{Name: "web-b"})
	return e
}

func (e *cliEnv) from(addr string) []string { return []string{"X-Forwarded-For", addr} }

// startNpm starts npm's web login at npm-local on a and returns the public ID and the poll path.
func (e *cliEnv) startNpm(hdr ...string) (string, string) {
	e.t.Helper()
	return e.startNpmAt("npm-local", hdr...)
}

// startNpmAt is startNpm at the repository key, which need not exist.
func (e *cliEnv) startNpmAt(key string, hdr ...string) (string, string) {
	e.t.Helper()
	a := e.st.Do(e.a, "POST", npmLogin(key), "", "{}", hdr...)
	var urls struct{ LoginURL, DoneURL string }
	if a.Status != 200 || json.Unmarshal(a.Body, &urls) != nil {
		e.t.Fatalf("start: %d %s", a.Status, a.Body)
	}
	if !strings.HasPrefix(urls.LoginURL, "https://quader.test/ui/cli-login/") || !strings.HasPrefix(urls.DoneURL, "https://quader.test/auth/cli/") {
		e.t.Fatalf("start: %+v", urls)
	}
	pub := strings.TrimPrefix(urls.LoginURL, "https://quader.test/ui/cli-login/")
	return pub, strings.TrimPrefix(urls.DoneURL, "https://quader.test")
}

func (e *cliEnv) approve(r *testenv.Replica, pub, body string) testenv.Answer {
	e.t.Helper()
	return e.approveAs(e.aliceB, r, pub, body)
}

func (e *cliEnv) approveAs(b testenv.Browser, r *testenv.Replica, pub, body string) testenv.Answer {
	e.t.Helper()
	return e.st.Do(r, "POST", "/api/v1/auth/cli-logins/"+pub+"/approve", "", body, b.Headers()...)
}

func TestR_AUTH_034_NpmWebLoginOnTwoReplicas(t *testing.T) {
	e := newCLIEnv(t)
	pub, done := e.startNpm()
	if a := e.st.Do(e.b, "GET", done, "", nil); a.Status != 202 || strings.TrimSpace(string(a.Body)) != "{}" || a.Header.Get("Retry-After") != "2" {
		t.Fatalf("a pending poll: %d %v %s", a.Status, a.Header, a.Body)
	}
	rec := e.st.Do(e.a, "GET", "/api/v1/auth/cli-logins/"+pub, "", nil, e.aliceB.Headers()...)
	var view map[string]any
	if rec.Status != 200 || json.Unmarshal(rec.Body, &view) != nil || view["kind"] != "npm" || view["registry"] != "it/npm-local" ||
		view["status"] != "pending" || view["registryFound"] != true || view["registryUrl"] != "https://quader.test/api/npm/it/npm-local/" {
		t.Fatalf("the record: %d %s", rec.Status, rec.Body)
	}
	if a := e.st.Do(e.a, "GET", "/api/v1/auth/cli-logins/"+pub, e.tokA, nil); a.Status != 403 {
		t.Fatalf("a token reads the record: %d %s", a.Status, a.Body)
	}
	if a := e.approve(e.b, pub, ""); a.Status != 200 {
		t.Fatalf("approve: %d %s", a.Status, a.Body)
	}
	if a := e.approve(e.a, pub, ""); a.Status != 409 {
		t.Fatalf("a second decision: %d %s", a.Status, a.Body)
	}
	t.Run("R-AUTH-034 a poll from another network is refused once per address and consumes nothing", func(t *testing.T) {
		e := e.at(t)
		for range 2 {
			if a := e.st.Do(e.a, "GET", done, "", nil, e.from("203.0.113.7")...); a.Status != 404 {
				t.Fatalf("a poll from 203.0.113.7: %d %s", a.Status, a.Body)
			}
		}
		if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'cli_login.poll_refused'`); n != 1 {
			t.Fatalf("%d cli_login.poll_refused events, want 1", n)
		}
		rec := e.st.Do(e.b, "GET", "/api/v1/auth/cli-logins/"+pub, "", nil, e.aliceB.Headers()...)
		if !strings.Contains(string(rec.Body), `"lastAddress":"203.0.113.7"`) || !strings.Contains(string(rec.Body), `"count":2`) {
			t.Fatalf("the record shows no refused polls: %s", rec.Body)
		}
	})
	t.Run("R-AUTH-034 two polls of one approval on two replicas mint one token", func(t *testing.T) {
		e := e.at(t)
		var wg sync.WaitGroup
		answers := make([]testenv.Answer, 2)
		for i, r := range []*testenv.Replica{e.a, e.b} {
			wg.Add(1)
			go func() { defer wg.Done(); answers[i] = e.st.Do(r, "GET", done, "", nil) }()
		}
		wg.Wait()
		var tok string
		for _, a := range answers {
			var b map[string]string
			switch {
			case a.Status == 200 && json.Unmarshal(a.Body, &b) == nil && strings.HasPrefix(b["token"], "qdr_pat_"):
				if tok != "" {
					t.Fatal("two polls received a token")
				}
				tok = b["token"]
			case a.Status != 404:
				t.Fatalf("a poll: %d %s", a.Status, a.Body)
			}
		}
		if tok == "" {
			t.Fatal("no poll received the token")
		}
		if n := e.st.Number(`SELECT count(*) FROM api_token WHERE created_via = 'npm-web-login'`); n != 1 {
			t.Fatalf("%d npm-web-login tokens", n)
		}
		if a := e.st.Do(e.a, "GET", "/api/npm/it/npm-local/-/whoami", tok, nil); a.Status != 200 || !strings.Contains(string(a.Body), "alice") {
			t.Fatalf("whoami with the minted token: %d %s", a.Status, a.Body)
		}
		if a := e.st.Do(e.b, "GET", done, "", nil); a.Status != 404 {
			t.Fatalf("a poll after the token: %d", a.Status)
		}
	})
	t.Run("R-AUTH-034 a denied login answers 403", func(t *testing.T) {
		e := e.at(t)
		pub, done := e.startNpm()
		if a := e.st.Do(e.b, "POST", "/api/v1/auth/cli-logins/"+pub+"/deny", "", nil, e.aliceB.Headers()...); a.Status != 204 {
			t.Fatalf("deny: %d %s", a.Status, a.Body)
		}
		if a := e.st.Do(e.a, "GET", done, "", nil); a.Status != 403 || !strings.Contains(string(a.Body), `"denied"`) {
			t.Fatalf("a poll of a denied login: %d %s", a.Status, a.Body)
		}
	})
	t.Run("R-AUTH-034 a login at an address the approver sees no npm repository at is told so and never approved", func(t *testing.T) {
		e := e.at(t)
		for _, key := range []string{"npm-hidden", "npm-lokal"} {
			pub, done := e.startNpmAt(key)
			path := "/api/v1/auth/cli-logins/" + pub
			rec := e.st.Do(e.b, "GET", path, "", nil, e.aliceB.Headers()...).JSON(t)
			if rec["registry"] != "it/"+key || rec["registryFound"] != false || rec["registryUrl"] != "https://quader.test/api/npm/it/"+key+"/" {
				t.Fatalf("the record of a login at %s: %v", key, rec)
			}
			if a := e.approve(e.b, pub, ""); a.Status != 422 || !strings.Contains(string(a.Body), `"login_registry_not_found"`) {
				t.Fatalf("approving a login at %s: %d %s", key, a.Status, a.Body)
			}
			if a := e.st.Do(e.a, "GET", done, "", nil); a.Status != 202 {
				t.Fatalf("the poll after the refused approval at %s: %d %s", key, a.Status, a.Body)
			}
		}
	})
	t.Run("R-ARCH-028 a login started with a User-Agent that is no UTF-8 is shown to the approver", func(t *testing.T) {
		e := e.at(t)
		pub, _ := e.startNpm("User-Agent", "npm/\xff")
		rec := e.st.Do(e.a, "GET", "/api/v1/auth/cli-logins/"+pub, "", nil, e.aliceB.Headers()...)
		if ua := rec.JSON(t)["requestedUserAgent"]; ua != "npm/\uFFFD" {
			t.Fatalf("shown as %q: %d %s", ua, rec.Status, rec.Body)
		}
	})
	t.Run("R-AUTH-034 the approver narrows the token to the registry and a shorter lifetime", func(t *testing.T) {
		e := e.at(t)
		pub, done := e.startNpm()
		body := `{"ttlSeconds":3600,"scope":{"inherit":false,"repositories":[{"repositories":["it/npm-local"],"actions":["read","deploy"]}]}}`
		if a := e.approve(e.a, pub, body); a.Status != 200 {
			t.Fatalf("approve: %d %s", a.Status, a.Body)
		}
		if a := e.st.Do(e.b, "GET", done, "", nil); a.Status != 200 {
			t.Fatalf("poll: %d %s", a.Status, a.Body)
		}
		left := e.st.Number(`SELECT extract(epoch FROM expires_at - created_at)::bigint FROM api_token WHERE created_via = 'npm-web-login' ORDER BY created_at DESC LIMIT 1`)
		if left != 3600 {
			t.Fatalf("lifetime %d s, want 3600", left)
		}
	})
	testWithdrawnApprovals(t, e)
}

// withdrawal is a person with two browsers whose approved login nobody has collected yet.
type withdrawal struct {
	*cliEnv
	who         testenv.Person
	kept, other testenv.Browser
}

func (e *cliEnv) withdrawal(name string) withdrawal {
	e.t.Helper()
	w := withdrawal{cliEnv: e, who: e.st.User(name)}
	w.kept, w.other = e.st.BrowserSession(w.who), e.st.BrowserSession(w.who)
	return w
}

// approvedNpm starts an npm login on one replica, approves it on the other through the kept browser and returns its poll path.
func (w withdrawal) approvedNpm() string {
	w.t.Helper()
	pub, done := w.startNpm()
	if a := w.approveAs(w.kept, w.b, pub, ""); a.Status != 200 {
		w.t.Fatalf("approve: %d %s", a.Status, a.Body)
	}
	return done
}

// do sends a request that must answer 204.
func (w withdrawal) do(b testenv.Browser, method, path string, body any) {
	w.t.Helper()
	if a := w.st.Do(w.a, method, path, "", body, b.Headers()...); a.Status != 204 {
		w.t.Fatalf("%s %s: %d %s", method, path, a.Status, a.Body)
	}
}

func (w withdrawal) tokens() int64 {
	w.t.Helper()
	return w.st.Number(`SELECT count(*) FROM api_token WHERE principal_id = $1::uuid`, w.who.ID)
}

// testWithdrawnApprovals is R-AUTH-034's rule that withdrawing a person's credentials ends the logins the person approved and no tool
// collected (Q-AUTH-701): one login and one act per case, each for a person of its own, on the stack of the npm test.
func testWithdrawnApprovals(t *testing.T, e *cliEnv) {
	for _, c := range []struct {
		name, user string
		act        func(w withdrawal)
	}{
		{"revoking all own tokens", "w-tokens", func(w withdrawal) { w.do(w.kept, "DELETE", "/api/v1/users/me/tokens", nil) }},
		{"ending the other sessions", "w-others", func(w withdrawal) {
			w.do(w.kept, "DELETE", "/api/v1/users/me/sessions?keepCurrent=true", nil)
		}},
		{"ending a session other than the approving one", "w-one", func(w withdrawal) {
			w.do(w.kept, "DELETE", "/api/v1/users/me/sessions/"+w.other.ID, nil)
		}},
		{"an administrator ending the sessions", "w-admin", func(w withdrawal) {
			w.do(w.rootB, "DELETE", "/api/v1/users/w-admin/sessions", nil)
		}},
		{"disabling, the tokens kept, and enabling again", "w-disabled", func(w withdrawal) {
			for _, step := range []struct{ act, body string }{{"disable", `{"revokeTokens":false}`}, {"enable", ""}} {
				a := w.st.Do(w.a, "POST", "/api/v1/users/w-disabled/"+step.act, "", step.body, w.rootB.Headers()...)
				if a.Status != 200 && a.Status != 204 {
					w.t.Fatalf("%s: %d %s", step.act, a.Status, a.Body)
				}
			}
		}},
	} {
		t.Run("R-AUTH-034 "+c.name+" ends an approved login nobody collected", func(t *testing.T) {
			e := e.at(t)
			w := e.withdrawal(c.user)
			done := w.approvedNpm()
			c.act(w)
			if a := w.st.Do(w.b, "GET", done, "", nil); a.Status != 404 {
				t.Fatalf("the poll after it: %d, want 404", a.Status)
			}
			if n := w.tokens(); n != 0 {
				t.Fatalf("%d tokens were minted", n)
			}
		})
	}
	t.Run("R-AUTH-036 revoking all own tokens ends an approved device login", func(t *testing.T) {
		e := e.at(t)
		w := e.withdrawal("w-device")
		var da struct {
			DeviceCode string `json:"device_code"`
			UserCode   string `json:"user_code"`
		}
		form := []string{"Content-Type", "application/x-www-form-urlencoded"}
		if a := w.st.Do(w.a, "POST", "/api/v1/auth/device/authorize", "", "client_id=release-script", form...); a.Status != 200 ||
			json.Unmarshal(a.Body, &da) != nil {
			t.Fatalf("authorize: %d %s", a.Status, a.Body)
		}
		var rec struct {
			PublicID string `json:"publicId"`
		}
		if a := w.st.Do(w.b, "POST", "/api/v1/auth/device/verify", "", `{"userCode":"`+da.UserCode+`"}`, w.kept.Headers()...); a.Status != 200 ||
			json.Unmarshal(a.Body, &rec) != nil {
			t.Fatalf("verify: %d %s", a.Status, a.Body)
		}
		if a := w.approveAs(w.kept, w.a, rec.PublicID, ""); a.Status != 200 {
			t.Fatalf("approve: %d %s", a.Status, a.Body)
		}
		w.do(w.kept, "DELETE", "/api/v1/users/me/tokens", nil)
		a := w.st.Do(w.b, "POST", "/api/v1/auth/device/token", "",
			"grant_type=urn%3Aietf%3Aparams%3Aoauth%3Agrant-type%3Adevice_code&device_code="+url.QueryEscape(da.DeviceCode), form...)
		if a.Status != 400 || !strings.Contains(string(a.Body), `"expired_token"`) || w.tokens() != 0 {
			t.Fatalf("the poll after it: %d, %d tokens", a.Status, w.tokens())
		}
	})

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := postgres.Open(ctx, e.st.DatabaseConfig(), "it-withdrawal", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	t.Run("R-AUTH-034 a poll whose transaction began before the withdrawal consumes nothing after it", func(t *testing.T) {
		e := e.at(t)
		w := e.withdrawal("w-early")
		w.approvedNpm()
		id := w.st.Text(`SELECT id::text FROM cli_login WHERE decided_by = $1::uuid`, w.who.ID)
		var consumed int64
		if err := db.InTx(ctx, func(tx meta.Tx) error {
			// The transaction's now(), against which a poll reads the expiry, is older than the withdrawal.
			w.do(w.kept, "DELETE", "/api/v1/users/me/tokens", nil)
			var err error
			consumed, err = principal.Queries(tx).CLILoginConsume(ctx, id)
			return err
		}); err != nil || consumed != 0 {
			t.Fatalf("%d logins consumed, %v", consumed, err)
		}
	})
	t.Run("R-AUTH-034 a sign-out keeps an approved login, the end of every session ends it", func(t *testing.T) {
		e := e.at(t)
		w := e.withdrawal("w-all")
		first, second := w.approvedNpm(), w.approvedNpm()
		if a := w.st.Do(w.a, "POST", "/auth/logout", "", nil, w.kept.Headers()...); a.Status != 200 {
			t.Fatalf("logout: %d %s", a.Status, a.Body)
		}
		if a := w.st.Do(w.b, "GET", first, "", nil); a.Status != 200 {
			t.Fatalf("the poll after a sign-out: %d", a.Status)
		}
		store, err := session.New(session.Options{DB: db})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := store.EndAll(ctx, audit.Actor{Kind: "admin-cli", Name: "it"}); err != nil {
			t.Fatal(err)
		}
		if a := w.st.Do(w.b, "GET", second, "", nil); a.Status != 404 || w.tokens() != 1 {
			t.Fatalf("the poll after the end of every session: %d, %d tokens", a.Status, w.tokens())
		}
	})
}

func TestR_AUTH_035_NpmLegacyLoginAndLogout(t *testing.T) {
	e := newCLIEnv(t)
	const path = "/api/npm/it/npm-local/-/user/org.couchdb.user:alice"
	a := e.st.Do(e.a, "PUT", path, "", `{"name":"alice","password":"`+e.tokA+`"}`)
	var b map[string]any
	if a.Status != 201 || json.Unmarshal(a.Body, &b) != nil || b["token"] != e.tokA {
		t.Fatalf("legacy login with a token: %d %s", a.Status, a.Body)
	}
	if a := e.st.Do(e.b, "PUT", path, "", `{"name":"alice","password":"hunter2"}`); a.Status != 401 ||
		!strings.Contains(string(a.Body), "use an access token as password") {
		t.Fatalf("legacy login with a password: %d %s", a.Status, a.Body)
	}
	other := e.st.Token(e.alice, scope.Default())
	if a := e.st.Do(e.a, "DELETE", "/api/npm/it/npm-local/-/user/token/"+e.tokA, e.tokA, nil); a.Status != 200 {
		t.Fatalf("logout: %d %s", a.Status, a.Body)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		a := e.st.Do(e.b, "GET", "/api/npm/it/npm-local/-/whoami", e.tokA, nil)
		if a.Status == 401 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the token still works 2 s after the logout: %d", a.Status)
		}
		time.Sleep(100 * time.Millisecond)
	}
	if n := e.st.Number(`SELECT count(*) FROM api_token WHERE revocation_reason = 'npm-logout'`); n != 1 {
		t.Fatalf("%d tokens revoked by npm-logout", n)
	}
	// The client keeps the token line and sends it with its next login and logout: neither reads it.
	if a := e.st.Do(e.b, "POST", npmLogin("npm-local"), e.tokA, "{}"); a.Status != 200 {
		t.Fatalf("the web login's start with a revoked token line: %d %s", a.Status, a.Body)
	}
	if a := e.st.Do(e.b, "PUT", path, e.tokA, `{"name":"alice","password":"`+other+`"}`); a.Status != 201 || a.JSON(t)["token"] != other {
		t.Fatalf("legacy login with a revoked token line: %d %s", a.Status, a.Body)
	}
	if a := e.st.Do(e.b, "DELETE", "/api/npm/it/npm-local/-/user/token/"+e.tokA, e.tokA, nil); a.Status != 200 {
		t.Fatalf("a second logout: %d %s", a.Status, a.Body)
	}
	if n := e.st.Number(`SELECT count(*) FROM api_token WHERE revocation_reason = 'npm-logout'`); n != 1 {
		t.Fatalf("%d tokens revoked after the second logout", n)
	}
}

// replicaTransport sends the oauth2 client's requests to the two replicas in turn, with the Host of the default endpoint.
type replicaTransport struct {
	st   *testenv.Stack
	reps []*testenv.Replica
	n    atomic.Int64
}

func (rt *replicaTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	rep := rt.reps[int(rt.n.Add(1)-1)%len(rt.reps)]
	u, _ := url.Parse(rt.st.Origin(rep.Addr("default")))
	r = r.Clone(r.Context())
	r.URL.Scheme, r.URL.Host, r.Host = u.Scheme, u.Host, testenv.DefaultHost
	return http.DefaultTransport.RoundTrip(r)
}

func TestR_AUTH_036_DeviceGrantWithAStandardClient(t *testing.T) {
	e := newCLIEnv(t)
	client := &http.Client{Transport: &replicaTransport{st: e.st, reps: []*testenv.Replica{e.a, e.b}}, Timeout: 30 * time.Second}
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, client)
	conf := &oauth2.Config{ClientID: "release-script", Endpoint: oauth2.Endpoint{
		DeviceAuthURL: "https://quader.test/api/v1/auth/device/authorize", TokenURL: "https://quader.test/api/v1/auth/device/token",
		AuthStyle: oauth2.AuthStyleInParams,
	}}
	da, err := conf.DeviceAuth(ctx)
	if err != nil {
		t.Fatalf("DeviceAuth: %v", err)
	}
	if da.VerificationURI != "https://quader.test/ui/device" || len(da.UserCode) != 9 || da.Interval != 5 {
		t.Fatalf("the device authorization: %+v", da)
	}
	poll := func(r *testenv.Replica) map[string]any {
		a := e.st.Do(r, "POST", "/api/v1/auth/device/token", "",
			"grant_type=urn%3Aietf%3Aparams%3Aoauth%3Agrant-type%3Adevice_code&device_code="+url.QueryEscape(da.DeviceCode),
			"Content-Type", "application/x-www-form-urlencoded")
		var b map[string]any
		_ = json.Unmarshal(a.Body, &b)
		return b
	}
	t.Run("R-AUTH-036 two polls 1 s apart on two replicas are pending, then too fast", func(t *testing.T) {
		if b := poll(e.a); b["error"] != "authorization_pending" {
			t.Fatalf("first poll: %v", b)
		}
		time.Sleep(time.Second)
		if b := poll(e.b); b["error"] != "slow_down" {
			t.Fatalf("second poll: %v", b)
		}
	})
	t.Run("R-AUTH-036 wrong user codes on alternating replicas: the sixth is refused with 429", func(t *testing.T) {
		e := e.at(t)
		bob := e.st.User("bob")
		bobB := e.st.BrowserSession(bob)
		// The sixth is refused from Valkey's count: the share of a replica, 5/2, would refuse the third on a replica (Q-ARCH-1321).
		defer e.st.ExpectClusterLimiter(t, "auth.device_code_failures")()
		for i := range 6 {
			r := []*testenv.Replica{e.a, e.b}[i%2]
			a := e.st.Do(r, "POST", "/api/v1/auth/device/verify", "", `{"userCode":"BCDF-GHJK"}`, bobB.Headers()...)
			want := 404
			if i == 5 {
				want = 429
			}
			if a.Status != want {
				t.Fatalf("wrong code %d: %d %s", i+1, a.Status, a.Body)
			}
		}
	})
	v := e.st.Do(e.b, "POST", "/api/v1/auth/device/verify", "", `{"userCode":"`+strings.ToLower(da.UserCode)+`"}`, e.aliceB.Headers()...)
	var rec struct {
		PublicID string `json:"publicId"`
		Client   string `json:"client"`
	}
	if v.Status != 200 || json.Unmarshal(v.Body, &rec) != nil || rec.Client != "release-script" {
		t.Fatalf("verify: %d %s", v.Status, v.Body)
	}
	if a := e.approve(e.a, rec.PublicID, ""); a.Status != 200 {
		t.Fatalf("approve: %d %s", a.Status, a.Body)
	}
	tok, err := conf.DeviceAccessToken(ctx, da)
	if err != nil {
		t.Fatalf("DeviceAccessToken: %v", err)
	}
	if !strings.HasPrefix(tok.AccessToken, "qdr_pat_") || tok.RefreshToken != "" || tok.TokenType != "Bearer" {
		t.Fatalf("the token: %+v", tok)
	}
	if a := e.st.Do(e.a, "GET", "/api/v1/auth/whoami", tok.AccessToken, nil); a.Status != 200 || !strings.Contains(string(a.Body), "alice") {
		t.Fatalf("whoami with the device token: %d %s", a.Status, a.Body)
	}
	if b := poll(e.b); b["error"] != "invalid_grant" {
		t.Fatalf("a poll after the token: %v", b)
	}
	if n := e.st.Number(`SELECT count(*) FROM api_token WHERE created_via = 'device-login'`); n != 1 {
		t.Fatalf("%d device-login tokens", n)
	}
}

// TestR_AUTH_036_TerraformLoginWithAStandardClient is the authorization code grant of `terraform login` (R-AUTH-036, "Terraform's
// login") through golang.org/x/oauth2, as both clients drive it: the authorization request with an S256 challenge and a loopback redirect,
// the approval page's decision, the redirect with the code, and the exchange with the verifier, on alternating replicas. The loopback
// itself is not listened on: the test reads the code from the approval's answer, which is where the page sends the browser.
func TestR_AUTH_036_TerraformLoginWithAStandardClient(t *testing.T) {
	e := newCLIEnv(t)
	client := &http.Client{
		Transport: &replicaTransport{st: e.st, reps: []*testenv.Replica{e.a, e.b}}, Timeout: 30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, client)
	conf := &oauth2.Config{ClientID: "terraform-cli", RedirectURL: "http://localhost:10003/login", Endpoint: oauth2.Endpoint{
		AuthURL: "https://quader.test/api/v1/auth/code/authorize", TokenURL: "https://quader.test/api/v1/auth/code/token",
		AuthStyle: oauth2.AuthStyleInParams,
	}}
	// authorize opens an authorization request as the browser does, without following the redirect: the status, the headers and the
	// error of an OAuth refusal.
	authorize := func(u string) (int, http.Header, string) {
		t.Helper()
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		res, err := client.Do(req)
		if err != nil {
			t.Fatalf("authorize: %v", err)
		}
		defer res.Body.Close()
		var b struct{ Error string }
		_ = json.NewDecoder(res.Body).Decode(&b)
		return res.StatusCode, res.Header, b.Error
	}
	// start opens the authorization request and returns the public ID of the approval page it is sent to.
	start := func(verifier, state string) string {
		t.Helper()
		status, hdr, _ := authorize(conf.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier)))
		loc := hdr.Get("Location")
		if status != http.StatusFound || !strings.HasPrefix(loc, "https://quader.test/ui/cli-login/") || hdr.Get("Cache-Control") != "no-store" {
			t.Fatalf("authorize: %d %v", status, hdr)
		}
		return strings.TrimPrefix(loc, "https://quader.test/ui/cli-login/")
	}
	// approve decides the login and returns the code of the loopback redirect the answer names.
	approve := func(pub, state string) string {
		t.Helper()
		a := e.approve(e.b, pub, "")
		var out struct {
			RedirectURL string `json:"redirectUrl"`
		}
		if a.Status != 200 || json.Unmarshal(a.Body, &out) != nil {
			t.Fatalf("approve: %d %s", a.Status, a.Body)
		}
		u, err := url.Parse(out.RedirectURL)
		if err != nil || u.Scheme != "http" || u.Host != "localhost:10003" || u.Path != "/login" || u.Query().Get("state") != state ||
			len(u.Query().Get("code")) < 43 {
			t.Fatalf("the redirect: %q", out.RedirectURL)
		}
		return u.Query().Get("code")
	}
	verifier := oauth2.GenerateVerifier()
	pub := start(verifier, "9d2c4e1a-state")
	rec := e.st.Do(e.a, "GET", "/api/v1/auth/cli-logins/"+pub, "", nil, e.aliceB.Headers()...)
	var view map[string]any
	if rec.Status != 200 || json.Unmarshal(rec.Body, &view) != nil || view["kind"] != "terraform" || view["client"] != "terraform-cli" ||
		view["host"] != "quader.test" || view["status"] != "pending" {
		t.Fatalf("the record: %d %s", rec.Status, rec.Body)
	}
	code := approve(pub, "9d2c4e1a-state")
	tok, err := conf.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		t.Fatalf("Exchange: %v", err)
	}
	if !strings.HasPrefix(tok.AccessToken, "qdr_pat_") || tok.RefreshToken != "" || tok.TokenType != "Bearer" || tok.Expiry.IsZero() {
		t.Fatalf("the token: %+v", tok)
	}
	if a := e.st.Do(e.a, "GET", "/api/v1/auth/whoami", tok.AccessToken, nil); a.Status != 200 || !strings.Contains(string(a.Body), "alice") {
		t.Fatalf("whoami with the terraform token: %d %s", a.Status, a.Body)
	}
	invalidGrant := func(err error) bool {
		var re *oauth2.RetrieveError
		return errors.As(err, &re) && re.ErrorCode == "invalid_grant"
	}
	if _, err := conf.Exchange(ctx, code, oauth2.VerifierOption(verifier)); !invalidGrant(err) {
		t.Fatalf("a second exchange: %v", err)
	}
	if n := e.st.Number(`SELECT count(*) FROM api_token WHERE created_via = 'terraform-login' AND description = ''`); n != 1 {
		t.Fatalf("%d terraform-login tokens", n)
	}
	t.Run("R-AUTH-036 a wrong verifier spends the code", func(t *testing.T) {
		e := e.at(t)
		v := oauth2.GenerateVerifier()
		code := approve(start(v, "s2"), "s2")
		db, err := postgres.Open(ctx, e.st.DatabaseConfig(), "it-refusal", meta.RoleWeb, testenv.Quiet())
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if err := db.InTx(ctx, func(tx meta.Tx) error {
			// The transaction's now(), against which an exchange reads the expiry, is older than the refusal.
			if _, err := conf.Exchange(ctx, code, oauth2.VerifierOption(oauth2.GenerateVerifier())); !invalidGrant(err) {
				t.Errorf("a wrong verifier: %v", err)
			}
			hash := sha256.Sum256([]byte(code))
			rows, err := principal.Queries(tx).CLILoginLockByCode(ctx, hash[:])
			if err == nil && (len(rows) != 1 || !rows[0].Expired) {
				t.Errorf("a transaction that began before the refusal reads %+v, want the login ended", rows)
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := conf.Exchange(ctx, code, oauth2.VerifierOption(v)); !invalidGrant(err) {
			t.Fatalf("the right verifier after a wrong one: %v", err)
		}
		if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'cli_login.poll_refused' AND reason = 'code_verifier'`); n != 1 {
			t.Fatalf("%d cli_login.poll_refused events of the verifier, want 1", n)
		}
	})
	t.Run("R-AUTH-036 a denied login sends nothing to the loopback", func(t *testing.T) {
		e := e.at(t)
		pub := start(oauth2.GenerateVerifier(), "s3")
		if a := e.st.Do(e.a, "POST", "/api/v1/auth/cli-logins/"+pub+"/deny", "", nil, e.aliceB.Headers()...); a.Status != 204 {
			t.Fatalf("deny: %d %s", a.Status, a.Body)
		}
	})
	t.Run("R-AUTH-036 the authorization request is refused in the browser, never redirected", func(t *testing.T) {
		e := e.at(t)
		challenge := oauth2.S256ChallengeFromVerifier(verifier)
		base := url.Values{
			"response_type": {"code"}, "client_id": {"terraform-cli"}, "redirect_uri": {"http://localhost:10003/login"},
			"state": {"s4"}, "code_challenge": {challenge}, "code_challenge_method": {"S256"},
		}
		for _, c := range []struct{ name, key, value, want string }{
			{"a redirect off the machine", "redirect_uri", "https://login.example/login", "invalid_request"},
			{"a port outside the range", "redirect_uri", "http://localhost:10011/login", "invalid_request"},
			{"a plain challenge", "code_challenge_method", "plain", "invalid_request"},
			{"no challenge", "code_challenge", "", "invalid_request"},
			{"another client", "client_id", "release-script", "unauthorized_client"},
		} {
			q := url.Values{}
			for k, v := range base {
				q[k] = v
			}
			q.Set(c.key, c.value)
			status, hdr, code := authorize(conf.Endpoint.AuthURL + "?" + q.Encode())
			if status != http.StatusBadRequest || hdr.Get("Location") != "" || code != c.want {
				t.Errorf("%s: %d %q %v", c.name, status, code, hdr)
			}
		}
		if n := e.st.Number(`SELECT count(*) FROM cli_login WHERE client_kind = 'terraform'`); n != 3 {
			t.Fatalf("%d terraform logins, want the three started", n)
		}
	})
}
