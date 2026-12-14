package npm

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// fakeLogins is the host's command-line login of the identity routes: it records the calls and answers what the test set.
type fakeLogins struct {
	token     string // the one password Legacy accepts
	loggedOut []string
}

func (l *fakeLogins) StartWeb(context.Context, *formats.Request) (string, string, error) {
	return "https://quader.test/ui/cli-login/pub", "https://quader.test/auth/cli/poll", nil
}

func (l *fakeLogins) Legacy(_ context.Context, _ *formats.Request, password string) (string, error) {
	if password != l.token {
		return "", errs.E(errs.Unauthenticated, errs.CodeInvalidCredentials, "no")
	}
	return password, nil
}

func (l *fakeLogins) Logout(_ context.Context, _ *formats.Request, token string) {
	l.loggedOut = append(l.loggedOut, token)
}

func (l *fakeLogins) CodeLogin(context.Context, *formats.Request) (formats.CodeLogin, bool) {
	return formats.CodeLogin{}, false
}

func TestR_NPM_020_TheLoginRoutesAnswerThroughTheHostsLogins(t *testing.T) {
	f := New()
	logins := &fakeLogins{token: "qdr_pat_valid"}
	host := &fakeHost{logins: logins}
	t.Run("R-AUTH-034 the web login's start answers both URLs", func(t *testing.T) {
		w := serve(t, f, request(t, f, host, "POST", "-/v1/login", "{}"))
		var b map[string]string
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &b) != nil || b["loginUrl"] == "" || b["doneUrl"] == "" {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
	})
	t.Run("R-AUTH-034 a web login the host does not offer answers 404, and npm falls back to its legacy login", func(t *testing.T) {
		if w := serve(t, f, request(t, f, &fakeHost{}, "POST", "-/v1/login", "{}")); w.Code != 404 {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
	})
	t.Run("R-AUTH-035 a token as password comes back as the token npm stores", func(t *testing.T) {
		w := serve(t, f, request(t, f, host, "PUT", "-/user/org.couchdb.user:alice", `{"name":"alice","password":"qdr_pat_valid"}`))
		var b map[string]any
		if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &b) != nil || b["token"] != "qdr_pat_valid" || b["id"] != "org.couchdb.user:alice" {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
	})
	for name, body := range map[string]string{
		"a password that is no token": `{"name":"alice","password":"hunter2"}`, "no password": `{"name":"alice"}`, "no JSON": `nope`,
	} {
		t.Run("R-AUTH-035 "+name+" answers 401 in npm's shape", func(t *testing.T) {
			w := serve(t, f, request(t, f, host, "PUT", "-/user/org.couchdb.user:alice", body))
			if b := errorBodyOf(t, w); w.Code != 401 || b.Error != "use an access token as password" {
				t.Fatalf("%d %s", w.Code, w.Body.String())
			}
		})
	}
	t.Run("R-AUTH-035 logout hands the path's token to the host and answers 200 whatever happened", func(t *testing.T) {
		w := serve(t, f, request(t, f, host, "DELETE", "-/user/token/qdr_pat_valid", ""))
		if w.Code != 200 || len(logins.loggedOut) != 1 || logins.loggedOut[0] != "qdr_pat_valid" {
			t.Fatalf("%d %s, logged out %v", w.Code, w.Body.String(), logins.loggedOut)
		}
	})
	t.Run("R-NPM-021 the user document answers the caller's own name only", func(t *testing.T) {
		if w := serve(t, f, request(t, f, host, "GET", "-/user/org.couchdb.user:nobody", "")); w.Code != 404 {
			t.Fatalf("another name: %d %s", w.Code, w.Body.String())
		}
	})
	t.Run("R-NPM-020 R-NPM-021 the four login routes are identity routes", func(t *testing.T) {
		for _, p := range []struct{ method, path string }{
			{"POST", "-/v1/login"}, {"PUT", "-/user/org.couchdb.user:a"}, {"GET", "-/user/org.couchdb.user:a"}, {"DELETE", "-/user/token/x"},
		} {
			r, _, err := f.Match(p.method, p.path)
			if err != nil || !r.Identity {
				t.Errorf("%s %s: %v identity %v", p.method, p.path, err, err == nil && r.Identity)
			}
		}
	})
}
