package engine

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/budget"
	"github.com/guided-traffic/quader/internal/bastion/cache"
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

// budgetSite is a site harness whose requests are charged at a place whose every rule has the figures f, in the mode. cfg changes the
// Bastion's configuration file.
func budgetSite(t *testing.T, f iface.Figures, mode iface.LimitsMode, cfg ...func(*configT)) (*siteHarness, *usage.Buffer) {
	t.Helper()
	o, use := budgetOptions(t)
	o.cfg = cfg
	s := newSiteHarness(t, o)
	setFigures(t, s, f, mode)
	s.site.artifacts["/api/npm/web/npm-all/p.tgz"] = payload(64)
	s.site.docs["/api/npm/web/npm-all/p"] = `{"name":"p"}`
	return s, use
}

// budgetOptions are the options of a harness whose requests are charged, and the buffer of their usage.
func budgetOptions(t *testing.T) (options, *usage.Buffer) {
	t.Helper()
	clk := &testClock{t: epoch}
	st := shared.NewLocal(1, clk.now)
	m, err := metrics.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	use := usage.New(0)
	b := budget.New(budget.Options{Limiter: st.Limiter, Counters: st.Budget, Usage: use, Metrics: m, MaxInFlight: 1024, Now: clk.now})
	return options{clock: clk, state: st, m: m, budgets: b}, use
}

// setFigures gives every rule of the place the figures f, in the mode.
func setFigures(t *testing.T, s *siteHarness, f iface.Figures, mode iface.LimitsMode) {
	t.Helper()
	c := settings.Builtin()
	c.Revision = 2
	c.Limits.Mode = mode
	for id := range c.Limits.Place.Rules {
		c.Limits.Place.Rules[id] = f
	}
	if _, err := s.link.Configuration().Apply(context.Background(), c, nil); err != nil {
		t.Fatal(err)
	}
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

// TestR_BAS_096_AStoredFileOnADocumentsRouteIsAdmittedAsTheTransferItIs: at 100 cached bytes an hour a stored file of 64 bytes that a
// document's route answers, marked as a transfer, is served by its fill and two hits; the third hit is refused 429 download_limit_reached
// before its first byte, as an artifact's is, and the two hits are reported as the downloads they are. Unit tier, milliseconds.
func TestR_BAS_096_AStoredFileOnADocumentsRouteIsAdmittedAsTheTransferItIs(t *testing.T) {
	s, use := budgetSite(t, iface.Figures{CachedBytesPerHour: limitOf(100)}, iface.ModeEnforce)
	m := &movingFile{class: iface.ClassShared, read: iface.ReadFull, transfer: true, body: string(payload(64))}
	s.main.doFn = m.answer(iface.Subject{Kind: iface.SubjectAnonymous})
	var codes []int
	for range 4 {
		codes = append(codes, s.get(npmDoc).Code)
	}
	if want := []int{200, 200, 200, 429}; !slices.Equal(codes, want) {
		t.Errorf("answers %v, want %v", codes, want)
	}
	if n := len(s.dl.list()); n != 2 {
		t.Errorf("%d downloads reported, want the two hits", n)
	}
	if row := anonymousRow(t, use); row.CachedBytes != 128 || row.Limited[budget.FigureCachedBytesPerHour] != 1 {
		t.Errorf("the usage %+v", row)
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

// TestR_BAS_096_ADownloadPassedThroughForWantOfRoomIsCheckedAsAKeptOne: a caller over its bytes of the day is refused before the first
// byte of a file below /files/ that is kept as a document and of a xorb, also while the temporary storage has no room for them: the
// file is passed through then, and the xorb comes alone once its file is marked. Unit tier, milliseconds; a file of 100 KiB.
func TestR_BAS_096_ADownloadPassedThroughForWantOfRoomIsCheckedAsAKeptOne(t *testing.T) {
	file := payload(100 << 10)
	etag := http.Header{"Etag": {`"` + sha(file) + `"`}}
	xorb := xetBase() + "xorbs/" + sha(file) + "/0?" + grantQuery(epoch.Add(time.Hour))
	for name, c := range map[string]struct {
		path   string
		grant  bool // the path's grant is the credential
		answer func(mainclient.Forward, iface.Subject) *mainclient.Response
	}{
		"a file kept as a document": {"/files/web/npm-all/tools/w.bin", false, func(_ mainclient.Forward, sub iface.Subject) *mainclient.Response {
			return resp(http.StatusOK, marking(iface.ClassShared, iface.ReadFull, "web/npm-all", sub), etag.Clone(), string(file))
		}},
		"a xorb": {xorb, true, func(f mainclient.Forward, sub iface.Subject) *mainclient.Response {
			if f.Source.MaxSize < int64(len(file)) {
				return resp(http.StatusOK, marking(iface.ClassPass, iface.ReadFull, xetRepo, sub), nil, "the xorb alone")
			}
			return resp(http.StatusOK, marking(iface.ClassArtifact, iface.ReadFull, xetRepo, sub), etag.Clone(), string(file))
		}},
	} {
		for _, room := range []bool{true, false} {
			t.Run(name+", room "+strconv.FormatBool(room), func(t *testing.T) {
				s, _ := budgetSite(t, iface.Figures{BytesPerDay: limitOf(1)}, iface.ModeEnforce, smallSpool)
				s.e.docMemory = 512
				auth := []string{"Authorization", bearer(s.full)}
				if w := s.get("/api/npm/web/npm-all/p.tgz", auth...); w.Code != http.StatusOK {
					t.Fatalf("the download that spends the figure: %d %s", w.Code, w.Body)
				}
				s.e.wg.Wait()
				if !room {
					other, err := s.cache.NewFill(cache.EntryArtifact, s.cache.SpoolRoom())
					if err != nil {
						t.Fatal(err)
					}
					defer other.Abort()
				}
				s.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
					sub, _, _ := s.site.subject(s.full)
					return c.answer(f, sub), nil
				}
				if c.grant {
					auth = nil
				}
				for i := range 2 { // the first finds no room, the second is asked for under the mark
					if w := s.get(c.path, auth...); w.Code != http.StatusTooManyRequests {
						t.Errorf("request %d over the figure: %d with %d bytes, want 429 before the first byte", i+1, w.Code, w.Body.Len())
					}
					s.e.wg.Wait()
				}
			})
		}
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
	for _, path := range []string{npmAudit, tokenForm, npmDoc} {
		for _, c := range []struct {
			name      string
			status    int
			challenge string
			subject   iface.SubjectKind
			failed    int
		}{
			{"a rejected credential", http.StatusUnauthorized, `Basic realm="quader"`, iface.SubjectInvalid, 1},
			{"insufficient_scope", http.StatusUnauthorized, `Bearer realm="https://packages.example.com/v2/_token",error="insufficient_scope"`, iface.SubjectInvalid, 0},
			{"the throttle", http.StatusTooManyRequests, "", iface.SubjectInvalid, 0},
			{"an outage", http.StatusServiceUnavailable, "", iface.SubjectInvalid, 0},
			// What the token service states before its verdict: the chain's caller (R-BAS-013).
			{"the throttle at the token service", http.StatusTooManyRequests, "", iface.SubjectAnonymous, 0},
			{"an outage at the token service", http.StatusServiceUnavailable, "", iface.SubjectAnonymous, 0},
		} {
			s, _ := budgetSite(t, iface.Figures{}, iface.ModeEnforce)
			refuse := func() *mainclient.Response {
				return resp(c.status, marking(iface.ClassPass, "", "", iface.Subject{Kind: c.subject}), http.Header{"Www-Authenticate": {c.challenge}}, `{}`)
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

// coreRoutes are the routes of the registry root that name no repository (R-BAS-051).
var coreRoutes = []string{"/v2/", tokenForm, "/v2/_catalog"}

// coreSite is the site double with the registry root of the main installation: a credential the site knows is answered 200 with its
// subject, every other one 401 with the route's challenge, a form by its password; HEAD of the token service is its 405, which looks
// at no credential. What refuse returns while it is set answers every request.
func coreSite(t *testing.T, refuse *func() *mainclient.Response) *siteHarness {
	t.Helper()
	s, _ := budgetSite(t, iface.Figures{}, iface.ModeEnforce)
	inner := s.main.doFn
	s.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		path := f.Request.URL.Path
		switch {
		case refuse != nil && *refuse != nil:
			return (*refuse)(), nil
		case !strings.HasPrefix(path, "/v2/"):
			return inner(f)
		case path == tokenForm && f.Request.Method == http.MethodHead:
			return resp(http.StatusMethodNotAllowed, marking(iface.ClassPass, "", "", iface.Subject{Kind: iface.SubjectAnonymous}), nil, ""), nil
		}
		tok, challenge := tokenOf(f.Request.Header), registryChallengeOfTheBastion+`,error="invalid_token"`
		if path == tokenForm {
			challenge = `Basic realm="quader"`
		}
		if f.Request.Method == http.MethodPost {
			reqs := s.main.requests() // the double records a request with its body before it asks this function
			form, _ := url.ParseQuery(string(reqs[len(reqs)-1].Body))
			tok = form.Get("password")
		}
		sub, _, ok := s.site.subject(tok)
		if !ok {
			return resp(http.StatusUnauthorized, marking(iface.ClassPass, "", "", sub), http.Header{"Www-Authenticate": {challenge}}, `{"errors":[]}`), nil
		}
		return resp(http.StatusOK, marking(iface.ClassPass, "", "", sub), http.Header{"Content-Type": {"application/json"}}, `{}`), nil
	}
	return s
}

func basicOf(tok string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte("u:"+tok))
}

// TestR_BAS_036_ARejectedCredentialIsRefusedOnTheRegistrysCoreRoutes: a credential the main installation rejected on the version check,
// the token service or the catalog costs it one request and its address one failed authentication (R-BAS-020). Its repeat, by GET or
// HEAD, is the Bastion's own 401 with the challenge of the first answer, also while the address is in the failed-authentication
// timeout, which another unknown token gets.
func TestR_BAS_036_ARejectedCredentialIsRefusedOnTheRegistrysCoreRoutes(t *testing.T) {
	registryToken, _ := registryTokens(t)
	for _, path := range coreRoutes {
		for _, kind := range []string{"password", "registry token"} {
			if path == tokenForm && kind != "password" {
				continue // the token service reads a Quader token only
			}
			t.Run(path+" with a "+kind, func(t *testing.T) {
				s := coreSite(t, nil)
				auth := basicOf(s.bad)
				if kind == "registry token" {
					auth = bearer(registryToken)
				}
				first := s.get(path, "Authorization", auth)
				if first.Code != http.StatusUnauthorized || s.main.count() != 1 || s.guard.failedCount() != 1 {
					t.Fatalf("the first: %d, %d requests, %d failed authentications", first.Code, s.main.count(), s.guard.failedCount())
				}
				repeat := func(when string) {
					t.Helper()
					for _, method := range []string{http.MethodGet, http.MethodHead} {
						w := s.do(method, path, nil, "Authorization", auth)
						if got, want := w.Header().Get("Www-Authenticate"), first.Header().Get("Www-Authenticate"); w.Code != http.StatusUnauthorized || got != want {
							t.Fatalf("%s, %s: %d %q, want 401 %q", when, method, w.Code, got, want)
						}
						if s.main.count() != 1 || s.guard.failedCount() != 1 {
							t.Fatalf("%s, %s: %d requests, %d failed authentications, want 1 and 1", when, method, s.main.count(), s.guard.failedCount())
						}
						if method == http.MethodGet && registryDetail(t, w) != "invalid_token" {
							t.Fatalf("%s: %s", when, w.Body)
						}
					}
				}
				repeat("the repeat")
				s.guard.mu.Lock()
				s.guard.timeout = guard.Verdict{Status: 429, Code: iface.CodeAuthTimeout, RetryAfter: time.Second, Reason: metrics.RefusedAuthTimeout}
				s.guard.mu.Unlock()
				repeat("the repeat in the timeout")
				if w := s.get(path, "Authorization", basicOf(newToken(t, "pat"))); w.Code != http.StatusTooManyRequests || s.main.count() != 1 {
					t.Fatalf("another unknown token in the timeout: %d, %d requests", w.Code, s.main.count())
				}
			})
		}
	}
}

// TestR_BAS_027_ARejectedCredentialKeepsItsRefusalAtTheRegistrysSignInWhileTheMainInstallationIsUnreachable: past the answer period and
// inside the grace period a credential the main installation rejected before is still told so on every core route and by both forms of a
// sign-in, without a request; one the Bastion has not seen gets 503, and after the grace period both do. Back in reach, the credential is
// asked again.
func TestR_BAS_027_ARejectedCredentialKeepsItsRefusalAtTheRegistrysSignInWhileTheMainInstallationIsUnreachable(t *testing.T) {
	for _, path := range coreRoutes {
		t.Run(path, func(t *testing.T) {
			s := coreSite(t, nil)
			first := s.get(path, "Authorization", basicOf(s.bad))
			if first.Code != http.StatusUnauthorized || s.main.count() != 1 || s.guard.failedCount() != 1 {
				t.Fatalf("the rejection: %d, %d requests, %d failed authentications", first.Code, s.main.count(), s.guard.failedCount())
			}
			// ask sends the token by GET, by HEAD and, at the token service, by the form, and wants one answer of all, no request and
			// no failed authentication.
			ask := func(when, tok string, status int, header, value string) {
				t.Helper()
				answers := map[string]*httptest.ResponseRecorder{
					http.MethodGet:  s.get(path, "Authorization", basicOf(tok)),
					http.MethodHead: s.do(http.MethodHead, path, nil, "Authorization", basicOf(tok)),
				}
				if path == tokenForm {
					form := url.Values{"grant_type": {"password"}, "username": {"u"}, "password": {tok}}.Encode()
					answers[http.MethodPost] = s.do(http.MethodPost, path, strings.NewReader(form), "Content-Type", "application/x-www-form-urlencoded")
				}
				for method, w := range answers {
					if w.Code != status || w.Header().Get(header) != value {
						t.Errorf("%s, %s: %d with %s %q, want %d with %q", when, method, w.Code, header, w.Header().Get(header), status, value)
					}
				}
				if s.main.count() != 1 || s.guard.failedCount() != 1 {
					t.Errorf("%s: %d requests, %d failed authentications, want 1 and 1", when, s.main.count(), s.guard.failedCount())
				}
			}
			unseen, challenge := newToken(t, "pat"), first.Header().Get("Www-Authenticate")
			s.setUnreachable(true)
			s.clock.advance(s.cfg.Bastion.Answers.Period + time.Minute)
			ask("the rejected credential in the grace period", s.bad, http.StatusUnauthorized, "Www-Authenticate", challenge)
			ask("a credential not seen", unseen, http.StatusServiceUnavailable, "Retry-After", "30")
			timeout := func(v guard.Verdict) {
				s.guard.mu.Lock()
				defer s.guard.mu.Unlock()
				s.guard.timeout = v
			}
			// The timeout of the address stands before the outage, as while the main installation is reachable.
			timeout(guard.Verdict{Status: http.StatusTooManyRequests, Code: iface.CodeAuthTimeout, RetryAfter: time.Second, Reason: metrics.RefusedAuthTimeout})
			ask("the rejected credential in the timeout", s.bad, http.StatusUnauthorized, "Www-Authenticate", challenge)
			ask("a credential not seen in the timeout", unseen, http.StatusTooManyRequests, "Retry-After", "1")
			timeout(guard.Allow())
			s.clock.advance(s.cfg.Bastion.Answers.GracePeriod)
			ask("the rejected credential after the grace period", s.bad, http.StatusServiceUnavailable, "Retry-After", "30")

			s.setUnreachable(false)
			if w := s.get(path, "Authorization", basicOf(s.bad)); w.Code != http.StatusUnauthorized || s.main.count() != 2 || s.guard.failedCount() != 2 {
				t.Fatalf("back in reach: %d, %d requests, %d failed authentications, want 401, 2 and 2", w.Code, s.main.count(), s.guard.failedCount())
			}
		})
	}
}

// TestR_BAS_051_AUsableCredentialIsForwardedOnTheRegistrysCoreRoutes: a valid token is forwarded at every request, also after the main
// installation's throttle or an outage answered before the credential was checked, whichever subject that answer states.
func TestR_BAS_051_AUsableCredentialIsForwardedOnTheRegistrysCoreRoutes(t *testing.T) {
	for _, path := range coreRoutes {
		var refuse func() *mainclient.Response
		s := coreSite(t, &refuse)
		for _, status := range []int{http.StatusTooManyRequests, http.StatusServiceUnavailable} {
			for _, subject := range []iface.SubjectKind{iface.SubjectInvalid, iface.SubjectAnonymous} {
				before := s.main.count()
				refuse = func() *mainclient.Response {
					return resp(status, marking(iface.ClassPass, "", "", iface.Subject{Kind: subject}), nil, `{}`)
				}
				refused := s.get(path, "Authorization", basicOf(s.full))
				refuse = nil
				served := s.get(path, "Authorization", basicOf(s.full))
				if refused.Code != status || served.Code != http.StatusOK || s.main.count() != before+2 || s.guard.failedCount() != 0 {
					t.Fatalf("%s, a %d stating %s: %d, then %d, %d requests, %d failed authentications", path, status, subject,
						refused.Code, served.Code, s.main.count()-before, s.guard.failedCount())
				}
			}
		}
	}
}

// TestR_BAS_036_TheTwoFormsOfASignInAreOneFailedAuthentication: a client that sends the token form and then the GET with the same
// rejected password costs the main installation one request; a registry token it rejected says nothing about the Quader token the
// client signs in with.
func TestR_BAS_036_TheTwoFormsOfASignInAreOneFailedAuthentication(t *testing.T) {
	s := coreSite(t, nil)
	form, _, _ := askWith(s, tokenForm, s.bad)
	get := s.get(tokenForm, "Authorization", basicOf(s.bad)).Code
	if form != http.StatusUnauthorized || get != http.StatusUnauthorized || s.main.count() != 1 || s.guard.failedCount() != 1 {
		t.Fatalf("the form %d, the GET %d, %d requests, %d failed authentications", form, get, s.main.count(), s.guard.failedCount())
	}

	s = coreSite(t, nil)
	registryToken, _ := registryTokens(t)
	if w := s.get("/v2/", "Authorization", bearer(registryToken)); w.Code != http.StatusUnauthorized {
		t.Fatalf("the rejected registry token: %d", w.Code)
	}
	get = s.get(tokenForm, "Authorization", basicOf(s.full)).Code
	form, _, _ = askWith(s, tokenForm, s.full)
	if get != http.StatusOK || form != http.StatusOK {
		t.Fatalf("the sign-in after a rejected registry token: GET %d, the form %d", get, form)
	}
}

// TestR_BAS_036_OneStaleTokenDoesNotPutItsAddressIntoTheTimeout: with the real guard at its defaults (20 failures in 600 s) a client that
// repeats one rejected token 25 times leaves a colleague behind the same address served, whose token the Bastion has not seen.
func TestR_BAS_036_OneStaleTokenDoesNotPutItsAddressIntoTheTimeout(t *testing.T) {
	for _, path := range coreRoutes {
		s := coreSite(t, nil)
		g, err := guard.New(guard.Options{State: s.state, Metrics: s.m, Now: s.clock.now})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = g.Close() })
		s.e.d.Guard = g
		for range 25 {
			if w := s.get(path, "Authorization", basicOf(s.bad)); w.Code != http.StatusUnauthorized {
				t.Fatalf("%s: the stale token: %d %s", path, w.Code, w.Body)
			}
		}
		if w := s.get(npmDoc, "Authorization", bearer(s.full)); w.Code != http.StatusOK || s.main.count() != 2 {
			t.Fatalf("%s: the colleague's token: %d %s, %d requests at the main installation, want 2", path, w.Code, problemCode(w), s.main.count())
		}
	}
}
