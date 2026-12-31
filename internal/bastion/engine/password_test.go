package engine

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/bastion/forwardable"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
	"github.com/guided-traffic/quader/internal/errs"
)

// A token presented as a password at a Bastion (R-BAS-019, Q-BAS-601), over the double of the main installation: a document of two
// bytes, no waiting.

// refusePasswords makes the double refuse every password, in a Basic header and in the token form, as a main installation with
// auth.clients.basic.enabled off does: with the answer an unknown token gets.
func refusePasswords(s *siteHarness) {
	inner := s.main.doFn
	s.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		if strings.HasPrefix(f.Request.Header.Get("Authorization"), "Basic ") || f.Request.Method == http.MethodPost {
			return resp(http.StatusUnauthorized, marking(iface.ClassPass, "", "", iface.Subject{Kind: iface.SubjectInvalid}),
				http.Header{"Www-Authenticate": {`Basic realm="quader"`}}, `{"code":"invalid_token"}`), nil
		}
		return inner(f)
	}
}

// presentation is one request of a sequence and what it costs: the status, the requests at the main installation and the failed
// authentications.
type presentation struct {
	what, path, auth       string
	status, asked, counted int
}

func present(t *testing.T, s *siteHarness, seq ...presentation) {
	t.Helper()
	for i, p := range seq {
		asked, counted := s.main.count(), s.guard.failedCount()
		var code int
		if tok, form := strings.CutPrefix(p.auth, "form "); form {
			code, _, _ = askWith(s, p.path, tok)
		} else {
			code = s.get(p.path, "Authorization", p.auth).Code
		}
		asked, counted = s.main.count()-asked, s.guard.failedCount()-counted
		if code != p.status || asked != p.asked || counted != p.counted {
			t.Errorf("%d, %s: %d, %d requests, %d failed authentications, want %d, %d, %d", i+1, p.what, code, asked, counted, p.status, p.asked, p.counted)
		}
	}
}

// passwordsAsked counts the requests at the main installation that carried a token as a password: in a Basic header or in the token form.
func passwordsAsked(s *siteHarness) int {
	n := 0
	for _, r := range s.main.requests() {
		if strings.HasPrefix(r.Header.Get("Authorization"), "Basic ") || r.Method == http.MethodPost {
			n++
		}
	}
	return n
}

// TestR_BAS_019_APasswordThatIsRefusedLeavesTheTokenUsableAsBearer: where the main installation refuses passwords, a token refused once as
// a password is served as Bearer, and a token the Bastion knows as Bearer is refused as a password, for a document it holds too. The two
// forms of one sign-in are one request and one failed authentication, and neither refuses the registry token of another sign-in.
func TestR_BAS_019_APasswordThatIsRefusedLeavesTheTokenUsableAsBearer(t *testing.T) {
	s := coreSite(t, nil)
	refusePasswords(s)
	present(t, s,
		presentation{"the password on a document", npmDoc, basicOf(s.full), 401, 1, 1},
		presentation{"the password again", npmDoc, basicOf(s.full), 401, 0, 0},
		presentation{"Bearer on the document", npmDoc, bearer(s.full), 200, 1, 0},
		presentation{"Bearer on the version check", "/v2/", bearer(s.full), 200, 1, 0},
	)
	s = coreSite(t, nil)
	refusePasswords(s)
	present(t, s,
		presentation{"Bearer first", npmDoc, bearer(s.full), 200, 1, 0},
		presentation{"the password on the document the Bastion holds", npmDoc, basicOf(s.full), 401, 1, 1},
		presentation{"Bearer again", npmDoc, bearer(s.full), 200, 0, 0},
	)
	s = coreSite(t, nil)
	refusePasswords(s)
	registryToken, _ := registryTokens(t)
	s.site.addReader(registryToken, &reader{id: "full", read: iface.ReadFull})
	present(t, s,
		presentation{"the token form", tokenForm, "form " + s.full, 401, 1, 1},
		presentation{"the GET of the same sign-in", tokenForm, basicOf(s.full), 401, 0, 0},
		presentation{"a registry token", "/v2/", bearer(registryToken), 200, 1, 0},
		presentation{"another client's Bearer", npmDoc, bearer(s.full), 200, 1, 0},
	)
}

// takesPasswords applies a configuration that says whether the main installation accepts a token as a password.
func takesPasswords(t *testing.T, s *siteHarness, takes bool) {
	t.Helper()
	c := s.link.Configuration().Current().Configuration
	c.TokenAsPassword = takes
	if _, err := s.link.Configuration().Apply(context.Background(), c, nil); err != nil {
		t.Fatal(err)
	}
}

// TestR_BAS_019_APasswordTheMainInstallationTakesNoneOfIsRefusedByItsForm: once the configuration says that the main installation accepts
// no token as a password, the Bastion refuses one in a Basic header, in the token form and in the Hub's spelling, for a file it holds
// too, without a request, a check or a failed authentication, in the anonymous request class. The same token as Bearer is served, and a
// configuration that accepts passwords again serves them from what was kept.
func TestR_BAS_019_APasswordTheMainInstallationTakesNoneOfIsRefusedByItsForm(t *testing.T) {
	const file = "/api/npm/web/npm-all/p.tgz"
	s := coreSite(t, nil)
	present(t, s,
		presentation{"the password", file, basicOf(s.full), 200, 1, 0},
		presentation{"the password again", file, basicOf(s.full), 200, 0, 0},
		presentation{"Bearer", file, bearer(s.full), 200, 1, 0},
		presentation{"the token form", tokenForm, "form " + s.full, 200, 1, 0},
	)
	passwords := passwordsAsked(s)
	if passwords != 2 {
		t.Fatalf("%d requests carried a password, want one in a header and one in the token form", passwords)
	}
	refusePasswords(s)
	takesPasswords(t, s, false)
	// In the last fifth of the period a served password would be checked again, and its answer renewed.
	s.clock.advance(s.cfg.Bastion.Answers.Period / 5 * 4)
	asked := s.main.count()
	for range 2 {
		present(t, s,
			presentation{"the password on the file the Bastion holds", file, basicOf(s.full), 401, 0, 0},
			presentation{"the password of another token", npmDoc, basicOf(s.bad), 401, 0, 0},
			presentation{"the password on the version check", "/v2/", basicOf(s.full), 401, 0, 0},
			presentation{"the GET of a sign-in", tokenForm, basicOf(s.full), 401, 0, 0},
			presentation{"the token form", tokenForm, "form " + s.full, 401, 0, 0},
			presentation{"the Hub's spelling", "/api/huggingface/web/hub/api/whoami-v2", basicOf(token.HubSpelling(s.full)), 401, 0, 0},
		)
	}
	s.e.wg.Wait()
	if n := s.main.count() - asked; n != 0 {
		t.Errorf("%d requests and checks for refused passwords", n)
	}
	if s.guard.class {
		t.Error("a refused password takes the authenticated request limit")
	}
	w := s.get("/v2/", "Authorization", basicOf(s.full))
	if got, want := w.Header().Get("Www-Authenticate"), registryChallengeOfTheBastion+`,error="invalid_token"`; got != want {
		t.Errorf("the challenge of the version check: %s, want %s", got, want)
	}
	if w := s.get(npmDoc, "Authorization", basicOf(s.full)); problemCode(w) != errs.CodeInvalidToken || w.Header().Get("Www-Authenticate") != `Basic realm="quader"` {
		t.Errorf("a refused password: %s %v", w.Body, w.Header())
	}
	// Bearer is served from what the Bastion holds and renews its answer in the background, a request that carries no password.
	failed := s.guard.failedCount()
	if w := s.get(file, "Authorization", bearer(s.full)); w.Code != http.StatusOK || s.guard.failedCount() != failed {
		t.Errorf("Bearer: %d %s, %d failed authentications", w.Code, w.Body, s.guard.failedCount()-failed)
	}
	s.e.wg.Wait()
	if n := passwordsAsked(s) - passwords; n != 0 {
		t.Errorf("%d requests carried a password the main installation takes none of", n)
	}
	// The double still refuses every password it is asked, so what is served is what the Bastion kept.
	takesPasswords(t, s, true)
	if w := s.get(file, "Authorization", basicOf(s.full)); w.Code != http.StatusOK {
		t.Errorf("the password once passwords are accepted again: %d %s", w.Code, w.Body)
	}
}

// TestR_BAS_019_ATokenIsServedInBothFormsWherePasswordsAreAccepted: with passwords accepted, the default, a token is served in both forms;
// the second form costs one request of its own per answer period, and a rejected token counts once per form.
func TestR_BAS_019_ATokenIsServedInBothFormsWherePasswordsAreAccepted(t *testing.T) {
	s := coreSite(t, nil)
	for range 2 {
		present(t, s,
			presentation{"Bearer", npmDoc, bearer(s.full), 200, 1, 0},
			presentation{"the password", npmDoc, basicOf(s.full), 200, 1, 0},
			presentation{"Bearer again", npmDoc, bearer(s.full), 200, 0, 0},
			presentation{"the password again", npmDoc, basicOf(s.full), 200, 0, 0},
			presentation{"a rejected Bearer", npmDoc, bearer(s.bad), 401, 1, 1},
			presentation{"the rejected token as a password", npmDoc, basicOf(s.bad), 401, 1, 1},
			presentation{"the rejected Bearer again", npmDoc, bearer(s.bad), 401, 0, 0},
			presentation{"the rejected password again", npmDoc, basicOf(s.bad), 401, 0, 0},
		)
		s.clock.advance(s.cfg.Bastion.Answers.Period + time.Second)
	}
}

// TestR_BAS_019_AnswersAreKeyedByThePresentation: a password has one key in a Basic header and in the token form, on every path family;
// Bearer, the scheme Token and the form without a scheme have each their own, and none is the token.
func TestR_BAS_019_AnswersAreKeyedByThePresentation(t *testing.T) {
	raw := newToken(t, "pat")
	key := func(auth string, fam forwardable.Family, format string) string {
		t.Helper()
		c, ok := parseCredential(http.Header{"Authorization": {auth}}, fam, format)
		if !ok || c.token != raw {
			t.Fatalf("%.6s… is not read as the token: %+v", auth, c)
		}
		return c.key
	}
	h := newHarness(t, options{})
	r, err := http.NewRequest(http.MethodPost, "https://packages.example.com"+tokenForm, strings.NewReader(url.Values{"password": {raw}}.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	form := &rq{e: h.e, r: r, core: forwardable.CoreToken}
	h.e.readTokenForm(form)
	if !form.credOK || form.cred.token != raw || form.cred.method != "form" {
		t.Fatalf("the token form is read as %+v", form.cred)
	}
	password := key(basicOf(raw), forwardable.FamilyAPI, "npm")
	if other := key(basicOf(raw), forwardable.FamilyRegistry, ""); other != password || form.cred.key != password {
		t.Error("the password's key differs between a package path, the registry root and the token form")
	}
	seen := map[string]string{raw: "the token"}
	for name, k := range map[string]string{
		"password": password, "Bearer": key(bearer(raw), forwardable.FamilyAPI, "npm"), "Token": key("Token "+raw, forwardable.FamilyAPI, "ansible"), "no scheme": key(raw, forwardable.FamilyAPI, "cargo"),
	} {
		if other, dup := seen[k]; dup {
			t.Errorf("%s and %s share a key", name, other)
		}
		seen[k] = name
	}
}
