//go:build integration

package endpoints

import (
	"net/http"
	"testing"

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
