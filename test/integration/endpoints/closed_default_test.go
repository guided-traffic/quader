//go:build integration

package endpoints

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"golang.org/x/oauth2"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_AUTH_037_AClosedInstallationLetsItsPeopleSignIn: with endpoints.default.auth.anonymous false, a request without a credential
// reaches the web interface and its sign-in and no content, a project and a repository left public included; the local administrator
// signs in and reads (R-AUTH-037, R-EP-010 item 4, R-AUTHZ-033 rule 5).
func TestR_AUTH_037_AClosedInstallationLetsItsPeopleSignIn(t *testing.T) {
	const password = "correct horse battery staple 1"
	const file = "/files/it/generic-local/a.txt"
	e := newEnv(t, false)
	e.exec("UPDATE project SET visibility = 'public' WHERE key = 'it'")
	e.exec("UPDATE repositories SET visibility_artifacts = 'public' WHERE key = 'generic-local'")
	r := e.stack.Start(t, testenv.ReplicaOptions{
		Name: "closed", Endpoints: `{"default":{"auth":{"anonymous":false}}}`,
		Env: []string{"QUADER_AUTH_BREAK_GLASS_ENABLED=true", "QUADER_AUTH_BREAK_GLASS_PASSWORD_FILE=" + testenv.WriteFile(t, t.TempDir(), "break-glass", password)},
	})
	send := func(t *testing.T, method, path, tok string, body any, hdr ...string) answer {
		t.Helper()
		return e.stack.For(t).Do(r, method, path, tok, body, hdr...)
	}
	if a := send(t, "PUT", file, e.opsPAT, []byte("hello"), "Content-Type", "application/octet-stream"); a.Status != 201 {
		t.Fatalf("PUT %s: %d %s", file, a.Status, a.Body)
	}

	t.Run("R-AUTH-037 the web interface and what its sign-in screen reads answer without a credential", func(t *testing.T) {
		for _, p := range []string{"/ui/", "/api/v1/legal?locale=en", "/api/v1/system/banner", "/api/v1/system/theme", "/api/v1/system/time-format"} {
			if a := send(t, "GET", p, "", nil); a.Status >= 400 {
				t.Errorf("%s: %d %s", p, a.Status, a.Body)
			}
		}
		a := send(t, "GET", "/api/v1/auth/login-options", "", nil)
		if a.Status != 200 || a.JSON(t)["publicContent"] != false {
			t.Errorf("login options: %d %s, want publicContent false", a.Status, a.Body)
		}
	})
	t.Run("R-EP-010 a public level opens nothing on the closed endpoint", func(t *testing.T) {
		for p, challenge := range map[string]string{
			"/api/v1/projects": `Bearer realm="quader"`, "/api/v1/projects/it": `Bearer realm="quader"`, file: `Basic realm="quader"`,
		} {
			a := send(t, "GET", p, "", nil)
			if a.Status != 401 || a.JSON(t)["code"] != "credentials_required" || a.Header.Get("WWW-Authenticate") != challenge {
				t.Errorf("%s: %d %q %s", p, a.Status, a.Header.Get("WWW-Authenticate"), a.Body)
			}
		}
	})
	t.Run("R-AUTH-037 the local administrator signs in, and no level can be public", func(t *testing.T) {
		login := send(t, "POST", "/auth/local/login", "", map[string]string{"username": "admin", "password": password}, "Origin", "http://quader.test")
		if login.Status != 204 {
			t.Fatalf("sign-in: %d %s", login.Status, login.Body)
		}
		var cookies string
		for _, c := range (&http.Response{Header: login.Header}).Cookies() {
			cookies += c.Name + "=" + c.Value + "; "
		}
		if a := send(t, "GET", "/api/v1/auth/whoami", "", nil, "Cookie", cookies); a.Status != 200 {
			t.Errorf("whoami: %d %s", a.Status, a.Body)
		}
		if a := send(t, "GET", "/api/v1/settings/visibility", "", nil, "Cookie", cookies); a.Status != 200 || a.JSON(t)["publicAvailable"] != false {
			t.Errorf("visibility settings: %d %s, want publicAvailable false", a.Status, a.Body)
		}
	})
}

// toReplica sends a client's requests to the default listener of a replica, whatever address they name, under the host they name.
type toReplica struct {
	st *testenv.Stack
	r  *testenv.Replica
}

func (rt toReplica) RoundTrip(r *http.Request) (*http.Response, error) {
	u, err := url.Parse(rt.st.Origin(rt.r.Addr("default")))
	if err != nil {
		return nil, err
	}
	out := r.Clone(r.Context())
	out.Host = r.URL.Host
	out.URL.Scheme, out.URL.Host = u.Scheme, u.Host
	return http.DefaultTransport.RoundTrip(out)
}

// TestR_AUTH_037_TerraformLoginOnAClosedInstallation: with endpoints.default.auth.anonymous false, a standard OAuth client logs in from
// the discovery document of a host bound to a Terraform repository to a token; the document without a credential holds the login alone
// whatever the repository's level, and with the token the services. The token and the browser's session of an earlier login, both run
// out, change nothing on the way, and the token opens nothing else (R-AUTH-036, R-TF-002, R-EP-010 item 4).
func TestR_AUTH_037_TerraformLoginOnAClosedInstallation(t *testing.T) {
	const host = "tf.quader.test"
	const discovery = "/.well-known/terraform.json"
	st := testenv.NewStack(t, testenv.StackOptions{Name: "eptf", SignIn: true})
	st.Repository("tf-local", "local", "terraform", "")
	alice := st.User("alice")
	st.Policy("tf-readers", []string{"read"}, []string{"tf-local"}, alice)
	// What an earlier login left behind: the client's stored token and the browser's session, both run out.
	stale, lapsed := st.Token(alice, scope.Default()), st.BrowserSession(alice)
	st.Exec("UPDATE api_token SET created_at = now() - interval '2 days', expires_at = now() - interval '1 day'")
	st.Exec("UPDATE ui_session SET absolute_expires_at = now() - interval '1 minute'")
	browser := st.BrowserSession(alice)
	st.Exec("UPDATE project SET visibility = 'public' WHERE key = 'it'")
	st.Exec("UPDATE repositories SET visibility_artifacts = 'public' WHERE key = 'tf-local'")
	r := st.Start(t, testenv.ReplicaOptions{
		Name: "closed", Endpoints: `{"default":{"hosts":["` + testenv.DefaultHost + `","` + host + `"],"host_roots":{"` + host + `":"it/tf-local"},"auth":{"anonymous":false}}}`,
	})
	document := func(on, tok string) (testenv.Answer, map[string]json.RawMessage) {
		t.Helper()
		a := st.DoAt(r.Addr("default"), on, http.MethodGet, discovery, tok, nil)
		var doc map[string]json.RawMessage
		_ = json.Unmarshal(a.Body, &doc)
		return a, doc
	}

	a, doc := document(host, "")
	var login struct {
		Client, Authz, Token string
		Ports                [2]int
	}
	if a.Status != http.StatusOK || len(doc) != 1 || json.Unmarshal(doc["login.v1"], &login) != nil || login.Client == "" {
		t.Fatalf("the document without a credential: %d %s, want login.v1 alone", a.Status, a.Body)
	}
	if b, _ := document(host, stale); b.Status != http.StatusOK || !bytes.Equal(b.Body, a.Body) {
		t.Fatalf("the document with a token that has run out: %d %s, want the one without a credential", b.Status, b.Body)
	}
	if a, _ := document(testenv.DefaultHost, ""); a.Status != http.StatusNotFound {
		t.Errorf("a host bound to no repository: %d %s, want 404", a.Status, a.Body)
	}
	for _, p := range []string{"/api/terraform/it/tf-local" + discovery, "/api/terraform/it/tf-local/v1/modules/acme/network/aws/versions"} {
		for what, tok := range map[string]string{"without a credential": "", "with a token that has run out": stale} {
			if a := st.DoAt(r.Addr("default"), host, http.MethodGet, p, tok, nil); a.Status != http.StatusUnauthorized {
				t.Errorf("%s %s: %d %s, want 401", p, what, a.Status, a.Body)
			}
		}
	}

	client := &http.Client{
		Transport: toReplica{st, r}, Timeout: 30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, client)
	conf := &oauth2.Config{ClientID: login.Client, RedirectURL: "http://localhost:10003/login", Endpoint: oauth2.Endpoint{
		AuthURL: "https://" + host + login.Authz, TokenURL: "https://" + host + login.Token, AuthStyle: oauth2.AuthStyleInParams,
	}}
	verifier := oauth2.GenerateVerifier()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, conf.AuthCodeURL("a-state", oauth2.S256ChallengeOption(verifier)), nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Cookie", lapsed.Cookie)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	const page = "https://" + testenv.DefaultHost + "/ui/cli-login/"
	pub, ok := strings.CutPrefix(res.Header.Get("Location"), page)
	if res.StatusCode != http.StatusFound || !ok {
		t.Fatalf("the authorization request: %d %v", res.StatusCode, res.Header)
	}
	approved := st.Do(r, http.MethodPost, "/api/v1/auth/cli-logins/"+pub+"/approve", "", "", browser.Headers()...)
	var back struct {
		RedirectURL string `json:"redirectUrl"`
	}
	if approved.Status != http.StatusOK || json.Unmarshal(approved.Body, &back) != nil {
		t.Fatalf("approve: %d %s", approved.Status, approved.Body)
	}
	u, err := url.Parse(back.RedirectURL)
	if err != nil {
		t.Fatal(err)
	}
	tok, err := conf.Exchange(ctx, u.Query().Get("code"), oauth2.VerifierOption(verifier))
	if err != nil {
		t.Fatalf("the exchange of the code: %v", err)
	}
	if a, doc := document(host, tok.AccessToken); a.Status != http.StatusOK || doc["modules.v1"] == nil || doc["providers.v1"] == nil || doc["login.v1"] == nil {
		t.Errorf("the document with the token: %d %s, want the services and the login", a.Status, a.Body)
	}
}
