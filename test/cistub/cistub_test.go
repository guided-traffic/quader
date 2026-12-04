package cistub

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// TestR_AUTH_047_TheDoubleChecksPKCEAndTheClient: the double refuses a wrong verifier, a wrong client secret and a used code, so an
// integration test that connects through it proves Quader sends all three right (R-AUTH-047).
func TestR_AUTH_047_TheDoubleChecksPKCEAndTheClient(t *testing.T) {
	s := New("app", "secret")
	s.SignIn(GitLab, User{ID: "42", Login: "alice"})
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	verifier := strings.Repeat("v", 43)
	code := func() string {
		q := url.Values{
			"client_id": {"app"}, "redirect_uri": {"https://quader.example/cb"}, "state": {"s"},
			"code_challenge": {challengeOf(verifier)}, "code_challenge_method": {"S256"}, "response_type": {"code"},
		}
		resp, err := c.Get(srv.URL + "/gitlab/oauth/authorize?" + q.Encode())
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusFound {
			t.Fatalf("authorize: %d", resp.StatusCode)
		}
		u, _ := url.Parse(resp.Header.Get("Location"))
		return u.Query().Get("code")
	}
	exchange := func(code, secret, verifier string) (int, map[string]any) {
		resp, err := c.PostForm(srv.URL+"/gitlab/oauth/token", url.Values{
			"grant_type": {"authorization_code"}, "client_id": {"app"},
			"client_secret": {secret}, "code": {code}, "redirect_uri": {"https://quader.example/cb"}, "code_verifier": {verifier},
		})
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var m map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&m)
		return resp.StatusCode, m
	}
	if st, _ := exchange(code(), "secret", strings.Repeat("w", 43)); st != http.StatusBadRequest {
		t.Errorf("wrong verifier: %d", st)
	}
	if st, _ := exchange(code(), "wrong", verifier); st != http.StatusBadRequest {
		t.Errorf("wrong secret: %d", st)
	}
	c1 := code()
	st, m := exchange(c1, "secret", verifier)
	if st != http.StatusOK || m["access_token"] == nil || m["refresh_token"] == nil {
		t.Fatalf("exchange: %d %v", st, m)
	}
	if st, _ := exchange(c1, "secret", verifier); st != http.StatusBadRequest {
		t.Errorf("second use of a code: %d", st)
	}
}
