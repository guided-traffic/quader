//go:build integration

package npm

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_NPM_005_EveryRouteAnswersInTheNativeShape is the contract test of R-NPM-005 and
// R-NPM-004 over all routes of the format, with and without a credential and with a
// reader's: every error response has the three members and Content-Type
// application/json, and no WWW-Authenticate holds an otp element.
func TestR_NPM_005_EveryRouteAnswersInTheNativeShape(t *testing.T) {
	e := newEnv(t)
	a := e.replica("web-a")
	f, ok := formats.Lookup("npm")
	if !ok {
		t.Fatal("npm is not registered")
	}
	var n int
	for _, r := range f.Routes() {
		if r.Identity {
			// npm's login routes answer a caller who holds no right yet, so no 401 without a credential (R-NPM-020, R-NPM-021);
			// their answers are held by test/integration/login (cli_login_test.go).
			continue
		}
		for _, ex := range r.Examples {
			for who, tok := range map[string]string{"anonymous": "", "reader": e.tokC, "writer": e.tokA} {
				ans := e.st.Do(a, r.Method, "/api/npm/it/npm-local/"+ex, tok, []byte(`{}`))
				n++
				if h := strings.ToLower(ans.Header.Get("WWW-Authenticate")); strings.Contains(h, "otp") || strings.Contains(h, "ipaddress") {
					t.Errorf("%s %s as %s: WWW-Authenticate %q", r.Method, ex, who, h)
				}
				if ans.Status >= 400 {
					if !errorShapeOK(ans) {
						t.Errorf("%s %s as %s: %d is no npm error body: %s", r.Method, ex, who, ans.Status, ans.Body)
					}
				}
				if who == "anonymous" && ans.Status != 401 {
					t.Errorf("%s %s without a credential: %d", r.Method, ex, ans.Status)
				}
				if ans.Status == 401 && ans.Header.Get("WWW-Authenticate") == "" {
					t.Errorf("%s %s: a 401 without a challenge", r.Method, ex)
				}
				if ans.Status >= 500 && ans.Status != 501 {
					t.Errorf("%s %s as %s: %d %s", r.Method, ex, who, ans.Status, ans.Body)
				}
			}
		}
	}
	if n < 100 {
		t.Fatalf("only %d requests were made", n)
	}
}

// errorShapeOK reports whether an answer is the native error body of npm (R-NPM-005).
func errorShapeOK(a testenv.Answer) bool {
	var b map[string]string
	if json.Unmarshal(a.Body, &b) != nil {
		return false
	}
	return b["error"] != "" && b["error"] == b["message"] && b["code"] != "" && a.Header.Get("Content-Type") == "application/json"
}
