//go:build integration

package login

import (
	"context"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/session"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/ci/account"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/listq"
	"github.com/guided-traffic/quader/internal/secrets"
	"github.com/guided-traffic/quader/internal/tlsfiles/tlstest"
	"github.com/guided-traffic/quader/test/cistub"
)

// The connected accounts at CI providers against the provider double (identity-and-authentication.md R-AUTH-047, R-CI-037): two
// replicas behind the edge, a GitHub, a GitLab and a Bitbucket connection with an app and a Forgejo one where users paste a token.
// Each test proves one row of the threat table of docs/security/connected-accounts.md.

const ciAppSecret = "app-secret-of-the-double"

func ciEnv(t *testing.T, mut ...func(*config.Auth)) (*env, *cistub.Stub) {
	t.Helper()
	e := apiEnv(t, nil)
	stub := cistub.New("quader-app", ciAppSecret)
	srv := httptest.NewUnstartedServer(stub.Handler())
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{e.ca.Issue(t, tlstest.Options{}).TLS}, MinVersion: tls.VersionTLS12}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	secretFile := filepath.Join(t.TempDir(), "client-secret")
	writeFile(t, secretFile, ciAppSecret+"\n")
	e.ciProviders = []config.CIProvider{
		{Name: "gh", Kind: "github", WebURL: srv.URL + "/github", APIURL: srv.URL + "/github/api", ClientID: "quader-app", ClientSecretFile: secretFile},
		{Name: "gl", Kind: "gitlab", WebURL: srv.URL + "/gitlab", ClientID: "quader-app", ClientSecretFile: secretFile},
		{Name: "forge", Kind: "forgejo", WebURL: srv.URL + "/forgejo"},
		// Bitbucket's authorization request names no redirect URI: the double returns to the callback registered for its app.
		{Name: "bb", Kind: "bitbucket", WebURL: srv.URL + "/bitbucket", APIURL: srv.URL + "/bitbucket/2.0", ClientID: "quader-app", ClientSecretFile: secretFile},
	}
	stub.RegisterCallback(cistub.Bitbucket, e.baseURL+"/auth/connect/bb/callback")
	stub.SignIn(cistub.Bitbucket, cistub.User{ID: "{470c176d-3574-44ea-bb41-89e8638bcca4}", Login: "alice-bb"})
	stub.SignIn(cistub.GitHub, cistub.User{ID: "583231", Login: "octo-alice"})
	stub.SignIn(cistub.GitLab, cistub.User{ID: "77", Login: "alice-gl"})
	auth := e.defaultAuth()
	for _, m := range mut {
		m(&auth)
	}
	e.start(2, auth)
	ctx := context.Background()
	if err := e.replicas[0].db.InTx(ctx, func(tx meta.Tx) error {
		_, err := account.ApplyDeclared(ctx, tx, e.audit, audit.Actor{Kind: "system", Name: "configuration"}, e.ciProviders)
		return err
	}); err != nil {
		t.Fatalf("apply the provider connections: %v", err)
	}
	return e, stub
}

// startURL is the address of a connect at provider as the list of the connections gives it to this session.
func (b *browser) startURL(provider string) string {
	b.t.Helper()
	resp, body := b.send(http.MethodGet, "/api/v1/users/me/ci-providers", "", nil)
	if resp.StatusCode != http.StatusOK {
		b.t.Fatalf("the connections: %d %s", resp.StatusCode, body)
	}
	for _, it := range jsonOf(b.t, body)["items"].([]any) {
		if c := it.(map[string]any); c["name"] == provider {
			at, _ := c["startUrl"].(string)
			return at
		}
	}
	return ""
}

// connect runs a connect through the browser, from Quader's own page as a browser marks it, and returns where it ended.
func (b *browser) connect(provider string) *url.URL {
	b.t.Helper()
	at := b.startURL(provider)
	if at == "" { // no connection of that name
		at = "/auth/connect/" + provider + "/start?key="
	}
	req, _ := http.NewRequest(http.MethodGet, b.e.baseURL+at+"&return_to=/ui/user-settings/connected-accounts", nil)
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	resp, body := b.do(req)
	if resp.StatusCode != http.StatusFound {
		b.t.Fatalf("start: %d %s", resp.StatusCode, body)
	}
	at = resp.Header.Get("Location")
	if strings.HasPrefix(at, "/ui/") {
		u, _ := url.Parse(at)
		return u
	}
	resp, body = b.get(at) // the provider signs in and returns to the callback
	if resp.StatusCode != http.StatusFound {
		b.t.Fatalf("authorize: %d %s", resp.StatusCode, body)
	}
	resp, body = b.get(resp.Header.Get("Location"))
	if resp.StatusCode != http.StatusFound {
		b.t.Fatalf("callback: %d %s", resp.StatusCode, body)
	}
	u, _ := url.Parse(resp.Header.Get("Location"))
	return u
}

func (b *browser) accounts() []map[string]any {
	b.t.Helper()
	resp, body := b.send(http.MethodGet, "/api/v1/users/me/ci-accounts", "", nil)
	if resp.StatusCode != http.StatusOK {
		b.t.Fatalf("list: %d %s", resp.StatusCode, body)
	}
	var out []map[string]any
	for _, it := range jsonOf(b.t, body)["items"].([]any) {
		out = append(out, it.(map[string]any))
	}
	return out
}

// sessionOf is the session ID and principal of a browser's cookie, read as the stage would.
func (e *env) callerOf(b *browser) account.Caller {
	e.t.Helper()
	cookie := b.cookie(session.CookieSession)
	info, err := e.replicas[0].sessions.Validate(context.Background(), cookie)
	if err != nil {
		e.t.Fatalf("validate: %v", err)
	}
	return account.Caller{SessionID: info.ID, PrincipalID: info.Principal.ID, Cookie: cookie}
}

func (e *env) svc() *account.Service { return e.accounts[e.replicas[0].name] }

func (e *env) tokenRows(t *testing.T) int {
	t.Helper()
	var n int
	if err := e.admin.QueryRow(context.Background(), "SELECT count(*) FROM user_ci_account_token").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestR_AUTH_047_TheAccessIsSealedToTheSession: a connect through the app stores the account link and an access token sealed with
// the session's cookie, never a refresh token; the database and the key ring alone, another session of the same user and another
// user's session open nothing; a personal access token and a service account's token reach no connected-account route.
func TestR_AUTH_047_TheAccessIsSealedToTheSession(t *testing.T) {
	e, stub := ciEnv(t)
	ctx := context.Background()
	alice := e.browser()
	alice.mustLogin("corp")

	got := alice.connect("gh")
	if got.Path != "/ui/user-settings/connected-accounts" || got.Query().Get("connect") != account.OutcomeConnected || got.Query().Get("provider") != "gh" {
		t.Fatalf("connect ended at %s", got)
	}
	list := alice.accounts()
	if len(list) != 1 || list[0]["login"] != "octo-alice" || list[0]["providerAccountId"] != "583231" || list[0]["how"] != "app" ||
		list[0]["activeUntil"] == nil || list[0]["revocable"] != true {
		t.Fatalf("accounts = %v", list)
	}
	accountID := list[0]["id"].(string)
	access, refresh := stub.Issued()
	if len(access) != 1 || len(refresh) != 1 {
		t.Fatalf("the double issued %d access and %d refresh tokens", len(access), len(refresh))
	}

	t.Run("no token in clear and no refresh token anywhere in the tables", func(t *testing.T) {
		var dump string
		if err := e.admin.QueryRow(ctx, `SELECT coalesce(string_agg(t::text, '|'), '') FROM (
			SELECT a::text AS t FROM user_ci_account a UNION ALL SELECT k::text FROM user_ci_account_token k) x`).Scan(&dump); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(dump, access[0]) || strings.Contains(dump, refresh[0]) || !strings.Contains(dump, "v1:k1:") {
			t.Fatalf("the rows hold a token in clear or no envelope: %s", dump)
		}
	})

	t.Run("the session's own cookie opens it", func(t *testing.T) {
		e := e.at(t)
		a, err := e.svc().Open(ctx, e.callerOf(alice), accountID)
		if err != nil || a.Token.Reveal() != access[0] {
			t.Fatalf("open = %v", err)
		}
	})

	t.Run("the database and the key ring without the cookie open nothing", func(t *testing.T) {
		var sealed, sessionID, principalID string
		var cookieHash []byte
		if err := e.admin.QueryRow(ctx, `SELECT t.sealed, t.session_id::text, s.principal_id::text, s.secret_sha256
			FROM user_ci_account_token t JOIN ui_session s ON s.id = t.session_id`).Scan(&sealed, &sessionID, &principalID, &cookieHash); err != nil {
			t.Fatal(err)
		}
		col, row := account.TokenColumn(), secrets.Row(sessionID, accountID)
		if _, err := e.ring.Open(col, row, sealed); !errors.Is(err, secrets.ErrUnregistered) {
			t.Errorf("the key ring's open = %v", err)
		}
		sealer, err := e.ring.SessionSealer(account.AccessSealInfo)
		if err != nil {
			t.Fatal(err)
		}
		binding := []string{sessionID, principalID, "gh", accountID}
		for _, guess := range []string{string(cookieHash), hex.EncodeToString(cookieHash), strings.Repeat("A", 43)} {
			if _, err := sealer.Open(col, row, guess, binding, sealed); err == nil {
				t.Errorf("opened with what the database holds (%d bytes)", len(guess))
			}
		}
	})

	t.Run("a second session of the same user opens nothing and is sent through the connect flow", func(t *testing.T) {
		e := e.at(t)
		other := e.browser()
		other.mustLogin("corp")
		if _, err := e.svc().Open(ctx, e.callerOf(other), accountID); !errors.Is(err, account.ErrNoAccess) {
			t.Fatalf("open from another session = %v", err)
		}
		if l := other.accounts(); len(l) != 1 || l[0]["activeUntil"] != nil {
			t.Fatalf("the other session's list = %v", l)
		}
	})

	t.Run("another user's session opens nothing and cannot disconnect it", func(t *testing.T) {
		e := e.at(t)
		e.idp.set(func(f *fakeIDP) {
			f.user = idpUser{sub: "sub-bob", username: "bob", email: "bob@example.com", name: "Bob"}
		})
		bob := e.browser()
		bob.mustLogin("corp")
		if _, err := e.svc().Open(ctx, e.callerOf(bob), accountID); !errors.Is(err, account.ErrNoAccess) {
			t.Fatalf("open from bob's session = %v", err)
		}
		if resp, body := bob.send(http.MethodDelete, "/api/v1/users/me/ci-accounts/"+accountID, "", nil); resp.StatusCode != http.StatusNotFound {
			t.Fatalf("bob's disconnect: %d %s", resp.StatusCode, body)
		}
		if l := bob.accounts(); len(l) != 0 {
			t.Fatalf("bob sees %v", l)
		}
	})

	t.Run("a personal access token and a service account's token are refused with session_required", func(t *testing.T) {
		e := e.at(t)
		p := e.components[0]
		caller := principal.Caller{Actor: audit.Actor{Kind: "admin-cli", Name: "test"}}
		u, err := p.manager.GetUser(ctx, "alice")
		if err != nil {
			t.Fatal(err)
		}
		pat, err := p.tokens.Create(ctx, token.CreateRequest{
			Caller: principal.Caller{Actor: audit.Actor{Kind: "user", ID: u.ID, Name: u.Name}}, Type: token.TypePAT, OwnerID: u.ID,
			Description: "ci", Scope: []byte(`{"inherit":true}`), Via: "api",
		})
		if err != nil {
			t.Fatal(err)
		}
		var sat token.Created
		if err := p.db.InTx(ctx, func(tx meta.Tx) error {
			sa, err := p.manager.CreateServiceAccountTx(ctx, tx, caller, principal.NewServiceAccount{Name: "deployer"})
			if err != nil {
				return err
			}
			sat, err = p.tokens.CreateTechnicalTx(ctx, tx, sa, token.TechnicalCreate{Name: "ci", Request: token.CreateRequest{Caller: caller, Via: "api", Admin: true}})
			return err
		}); err != nil {
			t.Fatal(err)
		}
		for name, secret := range map[string]string{"pat": pat.Secret, "sat": sat.Secret} {
			for _, rq := range [][3]string{
				{http.MethodGet, "/api/v1/users/me/ci-accounts", ""},
				{http.MethodPost, "/api/v1/users/me/ci-accounts", `{"provider":"forge","token":"x"}`},
				{http.MethodDelete, "/api/v1/users/me/ci-accounts/" + accountID, ""},
			} {
				code, body := e.bearer(secret, rq[0], rq[1], rq[2])
				if code != http.StatusForbidden || !strings.Contains(body, "session_required") && !strings.Contains(body, "forbidden") {
					t.Errorf("%s %s %s: %d %s", name, rq[0], rq[1], code, body)
				}
			}
		}
	})

	t.Run("logout deletes the access and revokes it at the provider", func(t *testing.T) {
		alice := alice.at(t)
		if resp, body := alice.post("/auth/logout", "", nil); resp.StatusCode != http.StatusOK {
			t.Fatalf("logout: %d %s", resp.StatusCode, body)
		}
		var n int
		if err := e.admin.QueryRow(ctx, "SELECT count(*) FROM user_ci_account_token t JOIN ui_session s ON s.id = t.session_id WHERE s.ended_at IS NOT NULL").Scan(&n); err != nil || n != 0 {
			t.Fatalf("access rows of ended sessions: %d, %v", n, err)
		}
		// The revocation runs after the answer, and its event after the provider answered it: wait for both.
		deadline := time.Now().Add(10 * time.Second)
		for {
			evs := e.audit.events(audit.EventCIAccountProviderRevocation)
			if slices.Contains(stub.Revoked(), access[0]) && len(evs) > 0 {
				if !strings.Contains(string(evs[0].Details), `"revoked"`) {
					t.Errorf("revocation events = %v", evs)
				}
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("no revocation at the provider or no event; calls %v, events %v", stub.Calls(), evs)
			}
			time.Sleep(50 * time.Millisecond)
		}
	})
}

// TestR_AUTH_047_TheAccessEndsWithTheSession: the session's absolute end (4 s here) deletes the access, session-cleanup deletes an
// access whose time ran out, a failed revocation does not fail the logout, and the start-up check of the key ring counts no
// session-sealed row, also one under a key the ring lost.
func TestR_AUTH_047_TheAccessEndsWithTheSession(t *testing.T) {
	const life = 4 * time.Second
	e, stub := ciEnv(t, func(a *config.Auth) { a.Sessions.AbsoluteTimeout = life })
	ctx := context.Background()
	b := e.browser()
	b.mustLogin("corp")
	started := time.Now()
	if got := b.connect("gl"); got.Query().Get("connect") != account.OutcomeConnected {
		t.Fatalf("connect ended at %s", got)
	}
	if e.tokenRows(t) != 1 {
		t.Fatal("no access row")
	}

	t.Run("RequireKeys at start-up ignores session-sealed rows", func(t *testing.T) {
		if _, err := e.admin.Exec(ctx, "UPDATE user_ci_account_token SET sealed = 'v1:gone:AAAA'"); err != nil {
			t.Fatal(err)
		}
		st, err := e.ring.StatusWithCounts(ctx, listq.SealedCounter{DB: e.replicas[0].db.Main()})
		if err != nil {
			t.Fatal(err)
		}
		var referenced []string
		for _, k := range st.Keys {
			if k.SealedValues != nil && *k.SealedValues > 0 {
				referenced = append(referenced, k.KeyID)
			}
		}
		if err := e.ring.RequireKeys("database", referenced); err != nil || slices.Contains(st.Columns, "user_ci_account_token.sealed") {
			t.Fatalf("the start-up check = %v, columns %v", err, st.Columns)
		}
	})

	t.Run("the session's absolute end deletes the access", func(t *testing.T) {
		b := b.at(t)
		time.Sleep(time.Until(started.Add(life + 500*time.Millisecond)))
		if code, _ := b.whoami(); code != http.StatusUnauthorized {
			t.Fatalf("whoami after the end: %d", code)
		}
		if n := e.tokenRows(t); n != 0 {
			t.Fatalf("%d access rows after the session ended", n)
		}
		if l := len(stub.Revoked()); l != 0 {
			t.Errorf("an expiry revoked %d tokens; it holds no cookie", l)
		}
	})

	t.Run("session-cleanup deletes an access whose time ran out", func(t *testing.T) {
		e := e.at(t)
		b2 := e.browser()
		b2.mustLogin("corp")
		if got := b2.connect("gl"); got.Query().Get("connect") != account.OutcomeConnected {
			t.Fatalf("connect ended at %s", got)
		}
		if _, err := e.admin.Exec(ctx, "UPDATE user_ci_account_token SET expires_at = now() - interval '1 second'"); err != nil {
			t.Fatal(err)
		}
		res, err := session.Cleanup(ctx, e.replicas[0].db.Main())
		if err != nil || res.CIAccess != 1 || e.tokenRows(t) != 0 {
			t.Fatalf("cleanup = %+v, %v; %d rows", res, err, e.tokenRows(t))
		}
	})

	t.Run("a failed revocation does not fail the logout", func(t *testing.T) {
		e := e.at(t)
		b3 := e.browser()
		b3.mustLogin("corp")
		if got := b3.connect("gl"); got.Query().Get("connect") != account.OutcomeConnected {
			t.Fatalf("connect ended at %s", got)
		}
		stub.FailNext(cistub.GitLab, http.StatusServiceUnavailable)
		if resp, body := b3.post("/auth/logout", "", nil); resp.StatusCode != http.StatusOK {
			t.Fatalf("logout: %d %s", resp.StatusCode, body)
		}
		if n := e.tokenRows(t); n != 0 {
			t.Fatalf("%d access rows after logout", n)
		}
		deadline := time.Now().Add(10 * time.Second)
		for {
			evs := e.audit.events(audit.EventCIAccountProviderRevocation)
			if len(evs) > 0 && strings.Contains(string(evs[len(evs)-1].Details), `"failed"`) {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("no failed revocation recorded: %v", evs)
			}
			time.Sleep(50 * time.Millisecond)
		}
	})
}

// TestR_AUTH_047_DisconnectPasteAndRemoval: the user's disconnect revokes at the provider, an administrator's does not and sees no
// token, a pasted token is checked once and sealed the same way, and a connection removed from the values takes its accounts.
func TestR_AUTH_047_DisconnectPasteAndRemoval(t *testing.T) {
	e, stub := ciEnv(t)
	ctx := context.Background()
	root := e.adminToken()
	alice := e.browser()
	alice.mustLogin("corp")
	if got := alice.connect("gh"); got.Query().Get("connect") != account.OutcomeConnected {
		t.Fatalf("connect ended at %s", got)
	}
	access, _ := stub.Issued()

	t.Run("a pasted token is checked at the provider and sealed for this sign-in", func(t *testing.T) {
		alice := alice.at(t)
		stub.AddToken(cistub.Forgejo, "forge-token-of-alice", cistub.User{ID: "9", Login: "alice-fj"})
		if resp, body := alice.send(http.MethodPost, "/api/v1/users/me/ci-accounts", `{"provider":"forge","token":"wrong"}`, nil); resp.StatusCode != http.StatusUnprocessableEntity ||
			!strings.Contains(body, "ci_provider_token_rejected") {
			t.Fatalf("a refused token: %d %s", resp.StatusCode, body)
		}
		resp, body := alice.send(http.MethodPost, "/api/v1/users/me/ci-accounts", `{"provider":"forge","token":"forge-token-of-alice"}`, nil)
		if resp.StatusCode != http.StatusCreated || !strings.Contains(body, `"how":"token"`) || strings.Contains(body, "forge-token-of-alice") {
			t.Fatalf("paste: %d %s", resp.StatusCode, body)
		}
		var dump string
		if err := e.admin.QueryRow(ctx, "SELECT string_agg(sealed, '|') FROM user_ci_account_token").Scan(&dump); err != nil || strings.Contains(dump, "forge-token") {
			t.Fatalf("sealed rows %q, %v", dump, err)
		}
		if resp, body := alice.send(http.MethodPost, "/api/v1/users/me/ci-accounts", `{"provider":"gh","token":"x"}`, nil); resp.StatusCode != http.StatusConflict {
			t.Fatalf("a paste at an app connection: %d %s", resp.StatusCode, body)
		}
	})

	var ghID, forgeID string
	for _, a := range alice.accounts() {
		switch a["provider"] {
		case "gh":
			ghID = a["id"].(string)
		case "forge":
			forgeID = a["id"].(string)
		}
	}

	t.Run("an administrator sees the metadata and never a token", func(t *testing.T) {
		e := e.at(t)
		code, body := e.bearer(root, http.MethodGet, "/api/v1/users/alice/ci-accounts", "")
		if code != http.StatusOK || !strings.Contains(body, "octo-alice") || strings.Contains(body, access[0]) || strings.Contains(body, "sealed") ||
			strings.Contains(body, `"activeUntil":"`) {
			t.Fatalf("admin list: %d %s", code, body)
		}
	})

	t.Run("the user's disconnect forgets the account and revokes the access at the provider", func(t *testing.T) {
		alice := alice.at(t)
		if resp, body := alice.send(http.MethodDelete, "/api/v1/users/me/ci-accounts/"+ghID, "", nil); resp.StatusCode != http.StatusNoContent {
			t.Fatalf("disconnect: %d %s", resp.StatusCode, body)
		}
		if !slices.Contains(stub.Revoked(), access[0]) {
			t.Fatalf("not revoked at the provider; calls %v", stub.Calls())
		}
		if evs := e.audit.events(audit.EventCIAccountDisconnected); len(evs) != 1 || !strings.Contains(string(evs[0].Details), `"by":"user"`) {
			t.Fatalf("events %v", evs)
		}
	})

	t.Run("an administrator's disconnect forgets the account and calls no provider", func(t *testing.T) {
		e := e.at(t)
		alice := alice.at(t)
		before := len(stub.Calls())
		if code, body := e.bearer(root, http.MethodDelete, "/api/v1/users/alice/ci-accounts/"+forgeID, ""); code != http.StatusNoContent {
			t.Fatalf("admin disconnect: %d %s", code, body)
		}
		if len(stub.Calls()) != before || len(alice.accounts()) != 0 || e.tokenRows(t) != 0 {
			t.Fatalf("calls %d → %d, accounts %v", before, len(stub.Calls()), alice.accounts())
		}
	})

	t.Run("a connection removed from the values deletes its accounts", func(t *testing.T) {
		alice := alice.at(t)
		e := e.at(t)
		if got := alice.connect("gl"); got.Query().Get("connect") != account.OutcomeConnected {
			t.Fatalf("connect ended at %s", got)
		}
		code, body := e.bearer(root, http.MethodGet, "/api/v1/ci/providers", "")
		if code != http.StatusOK || !strings.Contains(body, "/auth/connect/gl/callback") || strings.Contains(body, ciAppSecret) {
			t.Fatalf("providers: %d %s", code, body)
		}
		var removed int64
		if err := e.replicas[0].db.InTx(ctx, func(tx meta.Tx) error {
			var err error
			removed, err = account.ApplyDeclared(ctx, tx, e.audit, audit.Actor{Kind: "system", Name: "configuration"}, e.ciProviders[:1])
			return err
		}); err != nil || removed != int64(len(e.ciProviders)-1) {
			t.Fatalf("apply: %d, %v", removed, err)
		}
		if l := alice.accounts(); len(l) != 0 || e.tokenRows(t) != 0 {
			t.Fatalf("accounts after the removal: %v", l)
		}
		evs := e.audit.events(audit.EventCIAccountDisconnected)
		if !strings.Contains(string(evs[len(evs)-1].Details), `"by":"configuration"`) {
			t.Fatalf("events %v", evs)
		}
	})

	t.Run("a connect at a connection the values do not declare returns failed", func(t *testing.T) {
		alice := alice.at(t)
		if got := alice.connect("nope"); got.Query().Get("connect") != account.OutcomeFailed {
			t.Fatalf("an unknown connection ended at %s", got)
		}
	})
}
