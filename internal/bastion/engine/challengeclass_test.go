package engine

import (
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/answers"
	"github.com/guided-traffic/quader/internal/bastion/budget"
	"github.com/guided-traffic/quader/internal/bastion/guard"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/metrics"
	"github.com/guided-traffic/quader/internal/bastion/shared"
	"github.com/guided-traffic/quader/internal/bastion/usage"
)

// The class of a request the Bastion answers with its own challenge (bastion.md R-BAS-035, R-BAS-096): the site double, the built-in
// figures, a clock the test moves; documents of a few bytes.

const (
	classDoc  = "/api/npm/web/npm-all/p"
	classAddr = "203.0.113.7" // the address of harness.get
)

// builtInSite is a site harness with the real guard and the real budgets, both at the built-in figures, over one shared state.
func builtInSite(t *testing.T) (*siteHarness, *guard.Instance, *usage.Buffer) {
	t.Helper()
	clk := &testClock{t: epoch}
	st := shared.NewLocal(1, clk.now)
	m, err := metrics.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	g, err := guard.New(guard.Options{State: st, Metrics: m, Now: clk.now})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = g.Close() })
	use := usage.New(0)
	b := budget.New(budget.Options{Limiter: st.Limiter, Counters: st.Budget, Usage: use, Metrics: m, MaxInFlight: 1024, Now: clk.now})
	s := newSiteHarness(t, options{clock: clk, state: st, m: m, budgets: b, realGuard: g})
	s.site.docs[classDoc] = `{"name":"p"}`
	return s, g, use
}

// keepRefusal keeps what the main installation's check of the anonymous caller on the site's repository answered for the address of
// harness.get: none, with the status.
func (s *siteHarness) keepRefusal(status int) {
	s.e.keepShape(s.t.Context(), credential{anonymous: true, key: anonymousKey}, classAddr, s.site.repo, &answerVal{
		Answer: answerBase(answers.Shape, s.clock.now(), iface.Subject{Kind: iface.SubjectAnonymousRefused}, s.site.repo),
		Read:   iface.ReadNone, Status: status,
	})
}

// TestR_BAS_092_ASignedInRestoreOfAThousandPackagesPassesTwiceInARow: a client that sends each request first without its credential and
// then with it, 2,001 of each, twice 14 s apart from one address, is refused nothing at the built-in figures, and its address is not
// blocked. Where another repository is public and the address holds the refusal of this one, one such restore shows it. What the Bastion answers
// with its challenge is no request of the address's budget (R-BAS-096). Unit tier, about a second, documents of 12 bytes.
func TestR_BAS_092_ASignedInRestoreOfAThousandPackagesPassesTwiceInARow(t *testing.T) {
	for name, public := range map[string]bool{"nothing is public": false, "another repository is public": true} {
		t.Run(name, func(t *testing.T) {
			s, g, use := builtInSite(t)
			rounds := 2
			if public {
				rounds = 1
				s.keepRefusal(http.StatusUnauthorized)
			} else {
				s.setAnonymous(false)
			}
			auth := bearer(s.full)
			for round := range rounds {
				for i := range 2001 {
					if w := s.get(classDoc); w.Code != http.StatusUnauthorized {
						t.Fatalf("round %d, request %d without the credential: %d %s", round+1, i+1, w.Code, w.Body)
					}
					if w := s.get(classDoc, "Authorization", auth); w.Code != http.StatusOK {
						t.Fatalf("round %d, request %d with the credential: %d %s", round+1, i+1, w.Code, w.Body)
					}
				}
				s.clock.advance(14 * time.Second)
			}
			if v := g.Blocked(t.Context(), classAddr); !v.Allowed {
				t.Errorf("the address is blocked: %+v", v)
			}
			for _, r := range use.Drain().Rows {
				if r.Subject == "anonymous:"+classAddr {
					t.Errorf("the challenges were charged to the address: %+v", r)
				}
			}
		})
	}
}

// TestR_BAS_035_TheClassOfARequestTheBastionChallenges: a GET or HEAD without a credential takes the class challenge where the Bastion
// answers it with its own challenge, and every other request the class its credential gives it. A kept refusal is answered without a
// read of the cache. Unit tier, milliseconds, no data.
func TestR_BAS_035_TheClassOfARequestTheBastionChallenges(t *testing.T) {
	var constant string
	for path, rt := range constantRoutes(t, "npm-all") {
		if rt.Constant.Page == "" {
			constant = path
		}
	}
	off := func(s *siteHarness) { s.setAnonymous(false) }
	refused := func(status int) func(*siteHarness) { return func(s *siteHarness) { s.keepRefusal(status) } }
	shared := func(s *siteHarness) {
		s.keepRefusal(http.StatusUnauthorized)
		s.e.keepShape(t.Context(), credential{anonymous: true, key: anonymousKey}, classAddr, s.site.repo, &answerVal{
			Answer: answerBase(answers.Shape, s.clock.now(), iface.Subject{Kind: iface.SubjectAnonymous}, s.site.repo), Read: iface.ReadFull,
		})
	}
	disabled := func(s *siteHarness) { s.setAnonymous(false); s.setDisabled(iface.DisableSoft) }
	for _, c := range []struct {
		name         string
		set          func(*siteHarness)
		method, path string
		auth         string
		want         bool
		status       int
	}{
		{"the version check", nil, http.MethodGet, "/v2/", "", true, 401},
		{"a read where nothing is public", off, http.MethodGet, classDoc, "", true, 401},
		{"the same by HEAD", off, http.MethodHead, classDoc, "", true, 401},
		{"the token service where nothing is public", off, http.MethodGet, "/v2/_token", "", true, 401},
		{"a read of a repository that refuses the address", refused(401), http.MethodGet, classDoc, "", true, 401},
		{"a read while the replica is disabled", disabled, http.MethodGet, classDoc, "", true, 503},

		{"a read where something is public", nil, http.MethodGet, classDoc, "", false, 200},
		{"the token service where something is public", nil, http.MethodGet, "/v2/_token", "", false, 200},
		{"a path that is not served", off, http.MethodGet, "/wp-admin/admin-ajax.php", "", false, 404},
		{"a constant route where nothing is public", off, http.MethodGet, constant, "", false, 200},
		{"a constant route of a repository that refuses the address", refused(401), http.MethodGet, constant, "", false, 200},
		{"a POST", off, http.MethodPost, classDoc, "", false, 403},
		{"a credential", off, http.MethodGet, classDoc, "full", false, 200},
		{"a credential the Bastion refuses by its form", off, http.MethodGet, classDoc, "Basic !!!", false, 401},
		{"a download grant", off, http.MethodGet, classDoc + "?" + grantQuery(epoch.Add(-time.Second)), "", false, 401},
		{"a repository that hides itself from the address", refused(404), http.MethodGet, classDoc, "", false, 404},
		{"a repository the anonymous callers read", shared, http.MethodGet, classDoc, "", false, 200},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := newSiteHarness(t, options{})
			s.site.docs[classDoc] = `{"name":"p"}`
			if c.set != nil {
				c.set(s)
			}
			var hdr []string
			switch c.auth {
			case "":
			case "full":
				hdr = []string{"Authorization", bearer(s.full)}
			default:
				hdr = []string{"Authorization", c.auth}
			}
			reads := 0
			s.cache.fault.SetOnRead(func(string) { reads++ })
			if w := s.do(c.method, c.path, nil, hdr...); w.Code != c.status {
				t.Errorf("answered %d %s, want %d", w.Code, w.Body, c.status)
			}
			s.cache.fault.SetOnRead(nil)
			if got := s.guard.challenges == 1; got != c.want || s.guard.challenges+s.guard.reqs != 1 {
				t.Errorf("%d tokens of the class challenge and %d of the others, want a challenge: %v", s.guard.challenges, s.guard.reqs, c.want)
			}
			if c.want && (reads != 0 || s.main.count() != 0) {
				t.Errorf("the challenge cost %d reads of the cache and %d requests to the main installation", reads, s.main.count())
			}
		})
	}
	t.Run("before the first handshake", func(t *testing.T) {
		s := newSiteHarness(t, options{down: true})
		if w := s.get(classDoc); w.Code != http.StatusServiceUnavailable || s.guard.challenges != 0 || s.guard.reqs != 1 {
			t.Errorf("answered %d in %d challenges and %d others", w.Code, s.guard.challenges, s.guard.reqs)
		}
	})
	t.Run("a refusal of the class names its figures", func(t *testing.T) {
		s := newSiteHarness(t, options{})
		s.setAnonymous(false)
		s.guard.request = guard.Verdict{Status: 429, Code: iface.CodeRateLimited, RetryAfter: time.Second, Reason: metrics.RefusedRateLimited}
		if w := s.get(classDoc); w.Code != http.StatusTooManyRequests || w.Header().Get("RateLimit-Policy") != `"requests";q=4000;w=20` {
			t.Errorf("answered %d %v", w.Code, w.Header())
		}
	})
}

// TestR_BAS_096_ARequestTakenForAChallengeIsChargedOnceWhenItIsAnsweredOtherwise: when what the replica held for the address changes
// between the limit and the read, the request is answered as any anonymous one and charged to the address once, and one the budget then
// refuses is answered 429 and serves nothing. Unit tier, milliseconds, a document of 12 bytes.
func TestR_BAS_096_ARequestTakenForAChallengeIsChargedOnceWhenItIsAnsweredOtherwise(t *testing.T) {
	for _, c := range []struct {
		name, path string
		before     func(*siteHarness) // what makes the request a challenge
		meanwhile  func(*siteHarness) // what changes after the limit
		status     int
	}{
		{"the refusal ended", classDoc, func(s *siteHarness) { s.keepRefusal(401) }, func(s *siteHarness) { s.e.answers.DropAll() }, 200},
		{"the repository hides itself now", classDoc, func(s *siteHarness) { s.keepRefusal(401) }, func(s *siteHarness) { s.keepRefusal(404) }, 404},
		{"something became public, a read", classDoc, func(s *siteHarness) { s.setAnonymous(false) }, func(s *siteHarness) { s.setAnonymous(true) }, 200},
		{"something became public, the token service", "/v2/_token", func(s *siteHarness) { s.setAnonymous(false) }, func(s *siteHarness) { s.setAnonymous(true) }, 200},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, use := budgetSite(t, iface.Figures{RequestsPerHour: limitOf(1)}, iface.ModeEnforce)
			s.main.hs.Configuration = s.link.Configuration().Current().Configuration // a later handshake keeps the figure
			for i, want := range []int{c.status, http.StatusTooManyRequests} {
				c.before(s)
				s.guard.challengeHook = func() { c.meanwhile(s) }
				asked := s.main.count()
				if w := s.get(c.path); w.Code != want {
					t.Fatalf("request %d: %d %s, want %d", i+1, w.Code, w.Body, want)
				}
				s.e.wg.Wait()
				if got := s.guard.challenges; got != i+1 {
					t.Fatalf("request %d: %d tokens of the class challenge", i+1, got)
				}
				if i == 1 && s.main.count() != asked {
					t.Errorf("the refused request reached the main installation")
				}
			}
			if c.path != classDoc {
				return // the usage names repositories, and a core route has none
			}
			if row := anonymousRow(t, use); row.Requests != 2 || row.Limited[budget.FigureRequestsPerHour] != 1 {
				t.Errorf("the usage %+v, want two requests, one of them refused", row)
			}
		})
	}
}
