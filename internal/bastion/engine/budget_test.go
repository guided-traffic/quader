package engine

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/bastion/budget"
	"github.com/guided-traffic/quader/internal/bastion/guard"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
	"github.com/guided-traffic/quader/internal/bastion/metrics"
	"github.com/guided-traffic/quader/internal/bastion/settings"
	"github.com/guided-traffic/quader/internal/bastion/shared"
	"github.com/guided-traffic/quader/internal/bastion/usage"
)

// The budgets of the Bastion's place in the request flow (R-BAS-096, R-LIM-044): the site double, the local shared state and the
// harness's clock; an artifact of 64 bytes and a document of a few bytes.

// budgetSite is a site harness whose requests are charged at a place whose every rule has the figures f, in the mode.
func budgetSite(t *testing.T, f iface.Figures, mode iface.LimitsMode) (*siteHarness, *usage.Buffer) {
	t.Helper()
	clk := &testClock{t: epoch}
	st := shared.NewLocal(1, clk.now)
	m, err := metrics.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	use := usage.New(0)
	b := budget.New(budget.Options{Limiter: st.Limiter, Counters: st.Budget, Usage: use, Metrics: m, MaxInFlight: 1024, Now: clk.now})
	s := newSiteHarness(t, options{clock: clk, state: st, m: m, budgets: b})
	c := settings.Builtin()
	c.Revision = 2
	c.Limits.Mode = mode
	for id := range c.Limits.Place.Rules {
		c.Limits.Place.Rules[id] = f
	}
	if _, err := s.link.Configuration().Apply(context.Background(), c, nil); err != nil {
		t.Fatal(err)
	}
	s.site.artifacts["/api/npm/web/npm-all/p.tgz"] = payload(64)
	s.site.docs["/api/npm/web/npm-all/p"] = `{"name":"p"}`
	return s, use
}

func limitOf(n int64) *int64 { return &n }

// TestR_BAS_096_ASubjectOverItsCachedBytesIsRefusedAHitBeforeItStartsAndServedADocument: at 100 cached bytes an hour an anonymous
// caller's fill and two hits of 64 bytes are served, the third hit is refused 429 download_limit_reached before its first byte with
// the figure, the limit and the wait, and a document is still served.
func TestR_BAS_096_ASubjectOverItsCachedBytesIsRefusedAHitBeforeItStartsAndServedADocument(t *testing.T) {
	s, use := budgetSite(t, iface.Figures{CachedBytesPerHour: limitOf(100)}, iface.ModeEnforce)
	var codes []int
	var refused *http.Response
	var body []byte
	for range 4 {
		w := s.get("/api/npm/web/npm-all/p.tgz")
		codes = append(codes, w.Code)
		if w.Code != http.StatusOK {
			refused, body = w.Result(), w.Body.Bytes()
		}
	}
	if want := []int{200, 200, 200, 429}; len(codes) != 4 || codes[0] != want[0] || codes[1] != want[1] || codes[2] != want[2] || codes[3] != want[3] {
		t.Fatalf("answers %v, want %v", codes, want)
	}
	// npm's shape carries the code and the detail, which names the figure's limit and the true wait (R-BAS-095, R-LIM-020).
	var p struct {
		Code  string `json:"code"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(body, &p); err != nil || p.Code != budget.CodeDownloadLimitReached || !strings.Contains(p.Error, "100 bytes per hour") {
		t.Fatalf("the refusal %s (%v)", body, err)
	}
	if refused.Header.Get("Retry-After") == "" || refused.Header.Get("RateLimit-Policy") == "" {
		t.Fatalf("the refusal's headers %v", refused.Header)
	}
	if w := s.get("/api/npm/web/npm-all/p"); w.Code != http.StatusOK {
		t.Fatalf("a document past the budget: %d %s", w.Code, w.Body)
	}
	rep := use.Drain()
	var row iface.UsageRow
	for _, r := range rep.Rows {
		if r.Subject == "anonymous:203.0.113.7" {
			row = r
		}
	}
	if row.Requests != 5 || row.CachedBytes != 128 || row.UncachedBytes < 64 || row.UpstreamRequests < 1 || row.Limited["cachedBytesPerHour"] != 1 || row.Repository != "web/npm-all" {
		t.Fatalf("the usage %+v", rep.Rows)
	}
}

// TestR_LIM_044_ABastionInAuditServesPastTheBudgetAndStillHoldsItsFloodProtection: in Audit the same hits are all served and one
// would_limit is reported, while an address the flood protection refuses is refused in either mode.
func TestR_LIM_044_ABastionInAuditServesPastTheBudgetAndStillHoldsItsFloodProtection(t *testing.T) {
	s, use := budgetSite(t, iface.Figures{CachedBytesPerHour: limitOf(100)}, iface.ModeAudit)
	for i := range 4 {
		if w := s.get("/api/npm/web/npm-all/p.tgz"); w.Code != http.StatusOK {
			t.Fatalf("request %d in Audit: %d %s", i, w.Code, w.Body)
		}
	}
	rep := use.Drain()
	if len(rep.Rows) != 1 || rep.Rows[0].WouldLimit["cachedBytesPerHour"] != 1 || len(rep.Rows[0].Limited) != 0 {
		t.Fatalf("the usage in Audit %+v", rep.Rows)
	}
	s.guard.mu.Lock()
	s.guard.request = guard.Verdict{Status: 429, Code: iface.CodeRateLimited, RetryAfter: 1e9, Reason: metrics.RefusedRateLimited}
	s.guard.mu.Unlock()
	if w := s.get("/api/npm/web/npm-all/p.tgz"); w.Code != http.StatusTooManyRequests || problemCode(w) != iface.CodeRateLimited {
		t.Fatalf("an address past the flood figure in Audit: %d %s", w.Code, w.Body)
	}
}

// TestR_BAS_096_ATokenWhoseCallerIsLearnedFromTheAnswerIsCountedThenAndChargedByItsKey: a caller with a token the Bastion holds no
// answer for is counted once the main installation's answer names it, under the users' kind rule and its principal (Q-BAS-470,
// Q-BAS-471), and its next request is charged before it is served.
func TestR_BAS_096_ATokenWhoseCallerIsLearnedFromTheAnswerIsCountedThenAndChargedByItsKey(t *testing.T) {
	s, use := budgetSite(t, iface.Figures{RequestsPerSecond: limitOf(1), RequestsBurst: limitOf(1)}, iface.ModeEnforce)
	first := s.get("/api/npm/web/npm-all/p", "Authorization", bearer(s.full))
	second := s.get("/api/npm/web/npm-all/p", "Authorization", bearer(s.full))
	if first.Code != http.StatusOK || second.Code != http.StatusTooManyRequests {
		t.Fatalf("answers %d and %d, want 200 and 429", first.Code, second.Code)
	}
	rep := use.Drain()
	if len(rep.Rows) != 1 || rep.Rows[0].Subject != "user:p-full" || rep.Rows[0].Credential == "" || rep.Rows[0].Requests != 2 {
		t.Fatalf("the usage %+v", rep.Rows)
	}
}

// What the tests of the reads with a body ask: npm's bulk advisories and the registry's token form, which take one, and a document.
const (
	npmDoc    = "/api/npm/web/npm-all/p"
	npmAudit  = "/api/npm/web/npm-all/-/npm/v1/security/advisories/bulk"
	tokenForm = "/v2/_token"
)

// answerBodyReads makes the main double answer every POST 200 with the subject of its credential, on the token service the full
// reader's, and every request with what refuse returns while it is set.
func answerBodyReads(s *siteHarness, refuse *func() *mainclient.Response) {
	inner := s.main.doFn
	s.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		if refuse != nil && *refuse != nil {
			return (*refuse)(), nil
		}
		if f.Request.Method != http.MethodPost {
			return inner(f)
		}
		tok := tokenOf(f.Request.Header)
		if f.Request.URL.Path == tokenForm {
			tok = s.full
		}
		sub, _, _ := s.site.subject(tok)
		return resp(http.StatusOK, marking(iface.ClassPass, "", "", sub), http.Header{"Content-Type": {"application/json"}}, `{}`), nil
	}
}

// askWith reads the route with the token, "" for the anonymous caller, by POST where it takes a body, and returns the answer and how
// many bytes of an audit's body the Bastion read.
func askWith(s *siteHarness, path, tok string) (status int, code string, read int) {
	if path == tokenForm {
		form := url.Values{"grant_type": {"password"}, "username": {"u"}, "password": {tok}}.Encode()
		w := s.do(http.MethodPost, path, strings.NewReader(form), "Content-Type", "application/x-www-form-urlencoded")
		return w.Code, problemCode(w), 0
	}
	var hdr []string
	if tok != "" {
		hdr = []string{"Authorization", bearer(tok)}
	}
	if path == npmDoc {
		w := s.get(path, hdr...)
		return w.Code, problemCode(w), 0
	}
	body := &countingReader{r: strings.NewReader(`{"lodash":["1.0.0"]}`)}
	w := s.do(http.MethodPost, path, body, hdr...)
	return w.Code, problemCode(w), body.n
}

// TestR_BAS_096_AReadWithABodyIsChargedToItsSubjectLikeAGet: npm's audit is a request and an upstream request of its caller, counted
// in its usage. Over the requests or the upstream requests of the hour it is refused in npm's shape before a byte of its body is read
// and without a request to the main installation; in Audit it is forwarded and reported.
func TestR_BAS_096_AReadWithABodyIsChargedToItsSubjectLikeAGet(t *testing.T) {
	for _, c := range []struct {
		name    string
		figures iface.Figures
		mode    iface.LimitsMode
		code    string
		figure  string
	}{
		{"over its requests", iface.Figures{RequestsPerHour: limitOf(1)}, iface.ModeEnforce, budget.CodeRateLimited, budget.FigureRequestsPerHour},
		{"over its upstream requests", iface.Figures{UpstreamRequestsPerHour: limitOf(1)}, iface.ModeEnforce, budget.CodeUpstreamLimitReached, budget.FigureUpstreamRequestsPerHour},
		{"over its requests in Audit", iface.Figures{RequestsPerHour: limitOf(1)}, iface.ModeAudit, "", budget.FigureRequestsPerHour},
		{"within its figures", iface.Figures{RequestsPerHour: limitOf(2), UpstreamRequestsPerHour: limitOf(2)}, iface.ModeEnforce, "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, use := budgetSite(t, c.figures, c.mode)
			answerBodyReads(s, nil)
			if w := s.get(npmDoc); w.Code != http.StatusOK {
				t.Fatalf("the first read: %d %s", w.Code, w.Body)
			}
			status, code, read := askWith(s, npmAudit, "")
			rep := use.Drain()
			if len(rep.Rows) != 1 || rep.Rows[0].Subject != "anonymous:203.0.113.7" || rep.Rows[0].Requests != 2 {
				t.Fatalf("the usage %+v", rep.Rows)
			}
			row := rep.Rows[0]
			if c.code != "" {
				if status != http.StatusTooManyRequests || code != c.code || read != 0 || s.main.count(mainclient.KindForward) != 1 || row.Limited[c.figure] != 1 {
					t.Fatalf("over the budget: %d %s, %d bytes read, %d requests at the main installation, usage %+v",
						status, code, read, s.main.count(mainclient.KindForward), row)
				}
				return
			}
			if status != http.StatusOK || s.main.count(mainclient.KindForward) != 2 || row.UpstreamRequests != 2 || len(row.Limited) != 0 {
				t.Fatalf("admitted: %d, %d requests at the main installation, usage %+v", status, s.main.count(mainclient.KindForward), row)
			}
			if c.figure != "" && row.WouldLimit[c.figure] != 1 {
				t.Fatalf("Audit reports nothing: %+v", row)
			}
		})
	}
}

// TestR_BAS_096_ATokenLearnedFromAReadWithABodyIsChargedByItsKey: a token the Bastion holds no answer for is counted under its caller
// once the answer to its audit or its token form names it, and its next one is refused (Q-BAS-471). The token service names no
// repository, so its requests count in the budgets and make no usage row.
func TestR_BAS_096_ATokenLearnedFromAReadWithABodyIsChargedByItsKey(t *testing.T) {
	for _, path := range []string{npmAudit, tokenForm} {
		s, use := budgetSite(t, iface.Figures{RequestsPerHour: limitOf(1)}, iface.ModeEnforce)
		answerBodyReads(s, nil)
		first, _, _ := askWith(s, path, s.full)
		second, code, _ := askWith(s, path, s.full)
		if first != http.StatusOK || second != http.StatusTooManyRequests || s.main.count(mainclient.KindForward) != 1 {
			t.Fatalf("%s: answers %d and %d %s, %d requests at the main installation", path, first, second, code, s.main.count(mainclient.KindForward))
		}
		rep := use.Drain()
		if path == tokenForm {
			if len(rep.Rows) != 0 {
				t.Fatalf("a request that names no repository made a usage row: %+v", rep.Rows)
			}
			continue
		}
		if len(rep.Rows) != 1 || rep.Rows[0].Subject != "user:p-full" || rep.Rows[0].Requests != 2 || rep.Rows[0].UpstreamRequests != 1 {
			t.Fatalf("%s: the usage %+v", path, rep.Rows)
		}
	}
}

// TestR_BAS_036_ACredentialAReadWithABodyShowsInvalidIsAFailedAuthentication: a credential the main installation rejects on a read
// route with a body counts one failed authentication, is kept as invalid and costs no second request, as on a GET, so passwords
// cannot be tried there past the timeout. The registry's insufficient_scope, and the main installation's throttle and an outage, which
// answer before the credential is checked, say nothing about it.
func TestR_BAS_036_ACredentialAReadWithABodyShowsInvalidIsAFailedAuthentication(t *testing.T) {
	invalid := iface.Subject{Kind: iface.SubjectInvalid}
	for _, path := range []string{npmAudit, tokenForm, npmDoc} {
		for _, c := range []struct {
			name      string
			status    int
			challenge string
			failed    int
		}{
			{"a rejected credential", http.StatusUnauthorized, `Basic realm="quader"`, 1},
			{"insufficient_scope", http.StatusUnauthorized, `Bearer realm="https://packages.example.com/v2/_token",error="insufficient_scope"`, 0},
			{"the throttle", http.StatusTooManyRequests, "", 0},
			{"an outage", http.StatusServiceUnavailable, "", 0},
		} {
			s, _ := budgetSite(t, iface.Figures{}, iface.ModeEnforce)
			refuse := func() *mainclient.Response {
				return resp(c.status, marking(iface.ClassPass, "", "", invalid), http.Header{"Www-Authenticate": {c.challenge}}, `{}`)
			}
			answerBodyReads(s, &refuse)
			if status, _, _ := askWith(s, path, s.full); status != c.status || s.guard.failedCount() != c.failed {
				t.Fatalf("%s, %s: %d, %d failed authentications, want %d", path, c.name, status, s.guard.failedCount(), c.failed)
			}
			refuse = nil
			status, code, _ := askWith(s, path, s.full)
			if c.failed == 0 {
				if status != http.StatusOK || s.main.count(mainclient.KindForward) != 2 {
					t.Fatalf("%s, %s: the next request: %d %s", path, c.name, status, code)
				}
				continue
			}
			if status != http.StatusUnauthorized || s.main.count(mainclient.KindForward) != 1 || s.guard.failedCount() != 1 {
				t.Fatalf("%s, %s: the next request: %d %s, %d requests, %d failed authentications", path, c.name, status, code,
					s.main.count(mainclient.KindForward), s.guard.failedCount())
			}
		}
	}
}
