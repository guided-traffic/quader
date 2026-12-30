package engine

import (
	"context"
	"errors"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/answers"
	"github.com/guided-traffic/quader/internal/bastion/forwardable"
	"github.com/guided-traffic/quader/internal/bastion/guard"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
	"github.com/guided-traffic/quader/internal/bastion/shared"
)

// When a rejected credential is a failed authentication (R-BAS-036, Q-BAS-600), over the doubles of the main installation: its answers
// are held until every request that is to be under way has arrived, never for a time. Bodies of bytes, milliseconds each.

// parallel is how many requests a build sends at once in these tests: more than the 20 failures that start the timeout.
const parallel = 25

// atOnce runs ask for 0 to n-1 at the same time and lets the double answer once arrive requests have reached it and the others wait for
// another request's fetch.
func atOnce(t *testing.T, m *fakeMain, n, arrive int, ask func(i int)) {
	t.Helper()
	inner := m.doFn
	arrived, answer := make(chan struct{}, 2*n), make(chan struct{})
	m.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		arrived <- struct{}{}
		<-answer
		return inner(f)
	}
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { ask(i) })
	}
	for i := range arrive {
		select {
		case <-arrived:
		case <-time.After(10 * time.Second):
			close(answer)
			t.Fatalf("%d of %d requests reached the main installation", i, arrive)
		}
	}
	eventuallyTrue(t, 10*time.Second, "the other requests to wait for a fetch", func() bool { return waitingForAFetch() == n-arrive })
	close(answer)
	wg.Wait()
	m.doFn = inner
}

// waitingForAFetch counts the requests that wait in waitLeader or waitFirst, which nothing but their stacks tells.
func waitingForAFetch() int {
	b := make([]byte, 4<<20)
	b = b[:runtime.Stack(b, true)]
	return strings.Count(string(b), ".(*engine).waitLeader(") + strings.Count(string(b), ".(*engine).waitFirst(")
}

// buildDocs gives the site a build's documents and returns the path of the i-th.
func buildDocs(s *siteHarness) func(i int) string {
	for i := range 2 * parallel {
		s.site.docs["/api/npm/web/npm-all/d"+itoa(i)] = `{}`
	}
	return func(i int) string { return "/api/npm/web/npm-all/d" + itoa(i) }
}

// useGuard gives the engine the real guard at its defaults (20 failures in 600 s) in the local form of a Bastion of the replicas.
func useGuard(t *testing.T, s *siteHarness, replicas int) {
	t.Helper()
	g, err := guard.New(guard.Options{State: shared.NewLocal(replicas, s.clock.now), Metrics: s.m, Now: s.clock.now})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = g.Close() })
	s.e.d.Guard = g
}

// TestR_BAS_036_ARejectedCredentialUnderWayManyTimesIsOneFailedAuthentication: requests with one rejected token that are all at the main
// installation before its first answer is back are one failed authentication, on documents, the version check and both forms of a
// sign-in; as many different tokens are one each.
func TestR_BAS_036_ARejectedCredentialUnderWayManyTimesIsOneFailedAuthentication(t *testing.T) {
	for _, route := range []string{"documents", "/v2/", "GET " + tokenForm, "POST " + tokenForm} {
		for _, different := range []bool{false, true} {
			s := coreSite(t, nil)
			doc, toks := buildDocs(s), make([]string, parallel)
			for i := range toks {
				if toks[i] = s.bad; different {
					toks[i] = newToken(t, "pat")
				}
			}
			codes := make([]int, parallel)
			atOnce(t, s.main, parallel, parallel, func(i int) {
				switch route {
				case "documents":
					codes[i] = s.get(doc(i), "Authorization", bearer(toks[i])).Code
				case "GET " + tokenForm:
					codes[i] = s.get(tokenForm, "Authorization", basicOf(toks[i])).Code
				case "POST " + tokenForm:
					codes[i], _, _ = askWith(s, tokenForm, toks[i])
				default:
					codes[i] = s.get(route, "Authorization", bearer(toks[i])).Code
				}
			})
			want := 1
			if different {
				want = parallel
			}
			for i, c := range codes {
				if c != http.StatusUnauthorized {
					t.Errorf("%s, different tokens %v: request %d is %d", route, different, i, c)
				}
			}
			if s.main.count() != parallel || s.guard.failedCount() != want {
				t.Errorf("%s, different tokens %v: %d requests, %d failed authentications, want %d and %d", route, different,
					s.main.count(), s.guard.failedCount(), parallel, want)
			}
		}
	}
}

// TestR_BAS_020_ARequestThatWaitedForAFetchReadsItsCredentialsAnswerAgain: requests for one URL with one rejected credential are one
// request at the main installation and one failed authentication, for a document the Bastion does not hold, for one it holds and for a
// link; with different credentials each waiter still sends its own.
func TestR_BAS_020_ARequestThatWaitedForAFetchReadsItsCredentialsAnswerAgain(t *testing.T) {
	for _, held := range []bool{false, true} {
		for _, different := range []bool{false, true} {
			if held && different {
				continue // the first read of a held document is collapsed per credential: nobody waits (Q-BAS-544)
			}
			s := coreSite(t, nil)
			if held {
				s.get(npmDoc, "Authorization", bearer(s.full))
			}
			before, want := s.main.count(), 1
			toks := make([]string, parallel)
			for i := range toks {
				if toks[i] = s.bad; different {
					toks[i], want = newToken(t, "pat"), parallel
				}
			}
			codes := make([]int, parallel)
			atOnce(t, s.main, parallel, 1, func(i int) { codes[i] = s.get(npmDoc, "Authorization", bearer(toks[i])).Code })
			for i, c := range codes {
				if c != http.StatusUnauthorized {
					t.Errorf("held %v, different tokens %v: request %d is %d", held, different, i, c)
				}
			}
			if n := s.main.count() - before; n != want || s.guard.failedCount() != want {
				t.Errorf("held %v, different tokens %v: %d requests, %d failed authentications, want %d of each", held, different, n, s.guard.failedCount(), want)
			}
		}
	}

	h, _ := newLinkHarness(t)
	secret := newToken(t, "lnk")
	atOnce(t, h.main, parallel, 1, func(int) {
		assertTheRefusal(t, "a link asked many times at once", h.get("/files/-/"+secret+"/x.msi"), secret)
	})
	if h.main.count() != 1 || h.guard.failedCount() != 1 {
		t.Errorf("one refused link: %d requests, %d failed authentications, want 1 and 1", h.main.count(), h.guard.failedCount())
	}
	other := newToken(t, "lnk")
	atOnce(t, h.main, parallel, parallel, func(i int) { h.get("/files/-/" + other + "/x" + itoa(i)) })
	if h.main.count() != 1+parallel || h.guard.failedCount() != 2 {
		t.Errorf("one refused link under many names: %d requests, %d failed authentications, want %d and 1", h.main.count()-1, h.guard.failedCount()-1, parallel)
	}
}

// TestR_BAS_036_AParallelBuildWithAStaleTokenLeavesItsAddressServed: with the real guard at its defaults, in the form without Valkey in
// which a replica multiplies its count by the replicas, a colleague behind the address whose token the Bastion has not seen is served
// after a build's burst with one rejected token; 20 different unknown tokens, at once or one after another, still start the timeout.
func TestR_BAS_036_AParallelBuildWithAStaleTokenLeavesItsAddressServed(t *testing.T) {
	for _, replicas := range []int{1, 2, 3} {
		s := coreSite(t, nil)
		useGuard(t, s, replicas)
		doc := buildDocs(s)
		atOnce(t, s.main, parallel, parallel, func(i int) { s.get(doc(i), "Authorization", bearer(s.bad)) })
		if w := s.get(npmDoc, "Authorization", bearer(s.full)); w.Code != http.StatusOK {
			t.Errorf("%d replicas: the colleague's token: %d %s", replicas, w.Code, problemCode(w))
		}
	}
	for _, together := range []bool{true, false} {
		s := coreSite(t, nil)
		useGuard(t, s, 1)
		doc, toks := buildDocs(s), make([]string, 20)
		for i := range toks {
			toks[i] = newToken(t, "pat")
		}
		guess := func(i int) { s.get(doc(i), "Authorization", bearer(toks[i])) }
		if together {
			atOnce(t, s.main, len(toks), len(toks), guess)
		} else {
			for i := range toks {
				guess(i)
			}
		}
		if w := s.get(npmDoc, "Authorization", bearer(s.full)); w.Code != http.StatusTooManyRequests || problemCode(w) != iface.CodeAuthTimeout {
			t.Errorf("after 20 different unknown tokens (together %v) an unseen token is %d %s, want 429 auth_timeout", together, w.Code, problemCode(w))
		}
	}
}

// TestR_BAS_036_ARejectedCredentialCountsOncePerAnswerPeriod: a stale token counts once more in each answer period; a token that was
// valid and is rejected now counts once; a rejection by the background check and one by a read are one, whichever comes first.
func TestR_BAS_036_ARejectedCredentialCountsOncePerAnswerPeriod(t *testing.T) {
	s := coreSite(t, nil)
	doc := buildDocs(s)
	for period := 1; period <= 3; period++ {
		atOnce(t, s.main, 3, 3, func(i int) { s.get(doc(i), "Authorization", bearer(s.bad)) })
		s.get(doc(0), "Authorization", bearer(s.bad))
		if s.main.count() != 3*period || s.guard.failedCount() != period {
			t.Fatalf("period %d: %d requests, %d failed authentications", period, s.main.count(), s.guard.failedCount())
		}
		s.clock.advance(s.cfg.Bastion.Answers.Period + time.Second)
	}

	s = coreSite(t, nil)
	doc = buildDocs(s)
	s.get(npmDoc, "Authorization", bearer(s.full))
	s.site.mu.Lock()
	delete(s.site.readers, s.full)
	s.site.mu.Unlock()
	atOnce(t, s.main, parallel, parallel, func(i int) { s.get(doc(i), "Authorization", bearer(s.full)) })
	if s.guard.failedCount() != 1 {
		t.Fatalf("a revoked token under way %d times: %d failed authentications, want 1", parallel, s.guard.failedCount())
	}

	for _, checkFirst := range []bool{true, false} {
		s = coreSite(t, nil)
		cred, _ := parseCredential(http.Header{"Authorization": {bearer(s.bad)}}, forwardable.FamilyAPI, "npm")
		check := func() {
			s.e.recordCheck(context.Background(), cred, "web/npm-all", "203.0.113.7", checkResult{
				answer: iface.CheckAnswer{Subject: iface.Subject{Kind: iface.SubjectInvalid}}, sentAt: s.clock.now(),
			})
		}
		// The read is under way when the check's answer is recorded, or the other way round.
		if checkFirst {
			inner := s.main.doFn
			s.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) { check(); return inner(f) }
		}
		s.get(npmDoc, "Authorization", bearer(s.bad))
		if !checkFirst {
			check()
		}
		if s.guard.failedCount() != 1 {
			t.Fatalf("a check's rejection and a read's (the check first: %v): %d failed authentications, want 1", checkFirst, s.guard.failedCount())
		}
	}
}

// TestR_BAS_036_ACredentialWithoutKeptAnswersCountsEachTime: no answer is kept for a signed token request and a download grant, so each
// rejection of one is a failed authentication.
func TestR_BAS_036_ACredentialWithoutKeptAnswersCountsEachTime(t *testing.T) {
	m := &fakeMain{doFn: func(mainclient.Forward) (*mainclient.Response, error) {
		return resp(http.StatusUnauthorized, marking(iface.ClassPass, "", "", iface.Subject{Kind: iface.SubjectInvalid}), nil, `{}`), nil
	}}
	h := newHarness(t, options{main: m})
	for name, ask := range map[string]func() int{
		"a signed token request": func() int { return h.get(tokenForm, "Authorization", signedValue('k')).Code },
		"a download grant": func() int {
			return h.get("/v2/team/llama/blobs/sha256:" + sha([]byte("b")) + "?" + grantQuery(epoch.Add(time.Hour))).Code
		},
		"a Xet token": func() int {
			return h.get(xetBase()+"v1/reconstructions/"+strings.Repeat("a", 64), "Authorization", bearer(xetTokenOf(t, epoch))).Code
		},
	} {
		requests, failed := h.main.count(), h.guard.failedCount()
		for range 3 {
			if code := ask(); code != http.StatusUnauthorized {
				t.Fatalf("%s: %d", name, code)
			}
		}
		if n, f := h.main.count()-requests, h.guard.failedCount()-failed; n != 3 || f != 3 {
			t.Errorf("%s, three times: %d requests, %d failed authentications, want 3 and 3", name, n, f)
		}
	}
}

// TestR_BAS_020_AHandlers401ToAnAcceptedTokenKeepsTheTokenUsable: a 401 the main installation marks with the token it accepted, as a
// login route's to a form it does not take, keeps the token's answer and is no failed authentication, whether the Bastion has seen the
// token or not; marked invalid it is the token's rejection on every route, counted once (Q-BAS-604).
func TestR_BAS_020_AHandlers401ToAnAcceptedTokenKeepsTheTokenUsable(t *testing.T) {
	const login = "/api/conan/web/npm-all/v2/users/authenticate" // the repository the double knows, so its access check agrees
	for _, c := range []struct {
		name          string
		invalid       bool
		status, count int
	}{
		{"marked with the token", false, http.StatusOK, 0},
		{"marked invalid", true, http.StatusUnauthorized, 1},
	} {
		for _, seen := range []bool{false, true} {
			s := coreSite(t, nil)
			inner := s.main.doFn
			subject, _, _ := s.site.subject(s.full)
			if c.invalid {
				subject = iface.Subject{Kind: iface.SubjectInvalid}
			}
			s.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
				if strings.HasSuffix(f.Request.URL.Path, "/users/authenticate") {
					return resp(http.StatusUnauthorized, marking(iface.ClassPass, iface.ReadFull, "web/npm-all", subject),
						http.Header{"Www-Authenticate": {`Basic realm="quader"`}}, `{}`), nil
				}
				return inner(f)
			}
			if seen {
				s.get(npmDoc, "Authorization", bearer(s.full))
			}
			for range 2 {
				if w := s.get(login, "Authorization", bearer(s.full)); w.Code != http.StatusUnauthorized {
					t.Fatalf("%s, seen %v: the login route is %d", c.name, seen, w.Code)
				}
			}
			if w := s.get(npmDoc, "Authorization", bearer(s.full)); w.Code != c.status || s.guard.failedCount() != c.count {
				t.Errorf("%s, seen %v: the token's next document is %d with %d failed authentications, want %d and %d", c.name, seen,
					w.Code, s.guard.failedCount(), c.status, c.count)
			}
		}
	}
}

// resetFeed lets the replica's feed answer with a reset now, as after a restore of the main installation, and then go on.
func resetFeed(h *harness) {
	set := func(a iface.FeedAnswer) {
		h.main.mu.Lock()
		h.main.feedAns = a
		h.main.mu.Unlock()
	}
	cursor := iface.Cursor{At: h.clock.now()}.String()
	set(iface.FeedAnswer{Reset: true, Cursor: cursor})
	h.tick()
	set(iface.FeedAnswer{Cursor: cursor})
}

// TestR_BAS_020_ARejectionIsKeptAtOnceAfterAFeedReset: in the 15 s after a feed reset, in which no allowance is used, a rejected token is
// one request and one failed authentication like at any other time, so one build with a stale token does not lock its address out; one
// rejected before the reset is asked again (Q-BAS-605).
func TestR_BAS_020_ARejectionIsKeptAtOnceAfterAFeedReset(t *testing.T) {
	ask := func(s *siteHarness, tok string) int { return s.get(npmDoc, "Authorization", bearer(tok)).Code }
	costs := func(s *siteHarness, tok string) int {
		n := s.main.count()
		ask(s, tok)
		return s.main.count() - n
	}

	s := coreSite(t, nil)
	if first, second := costs(s, s.bad), costs(s, s.bad); first != 1 || second != 0 {
		t.Fatalf("before the reset a rejected token costs %d and %d requests", first, second)
	}
	s.clock.advance(time.Second)
	resetFeed(s.harness)
	for i, want := range []int{1, 0, 0} {
		if got := costs(s, s.bad); got != want || s.guard.failedCount() != 2 {
			t.Errorf("after the reset, request %d with the token rejected before it: %d requests, %d failed authentications in all, want %d and 2",
				i+1, got, s.guard.failedCount(), want)
		}
		s.clock.advance(4 * time.Second)
	}

	s = coreSite(t, nil)
	resetFeed(s.harness)
	for i, c := range []struct {
		after time.Duration
		want  int
	}{{time.Second, 1}, {time.Second, 1}, {14 * time.Second, 1}, {time.Second, 0}} {
		s.clock.advance(c.after)
		if got := costs(s, s.full); got != c.want {
			t.Errorf("request %d with a valid token after the reset costs %d requests, want %d", i+1, got, c.want)
		}
	}

	s = coreSite(t, nil)
	useGuard(t, s, 1)
	ask(s, s.full)
	resetFeed(s.harness)
	s.clock.advance(2 * time.Second)
	n := s.main.count()
	for range 8 * parallel {
		ask(s, s.bad)
	}
	if got := s.main.count() - n; got != 1 {
		t.Errorf("a build's %d requests with a stale token after a reset are %d requests at the main installation, want 1", 8*parallel, got)
	}
	if code := ask(s, s.full); code != http.StatusOK {
		t.Errorf("then a token known before the reset is %d", code)
	}
}

// TestR_BAS_034_ARejectionAnotherReplicaKeptIsJudgedByTheOwnHistory: of two replicas that share their answers one uses the rejection the
// other kept after this one's feed reset, also within the 15 s, and not one kept before it.
func TestR_BAS_034_ARejectionAnotherReplicaKeptIsJudgedByTheOwnHistory(t *testing.T) {
	for _, before := range []bool{false, true} {
		clk := &testClock{t: epoch}
		st := shared.NewLocal(1, clk.now)
		st.Shared = func() bool { return true }
		a := newSiteHarness(t, options{state: st, clock: clk})
		b := newHarness(t, options{state: st, clock: clk, main: a.main})
		ask := func(h *harness) { h.get(npmDoc, "Authorization", bearer(a.bad)) }
		if before {
			ask(a.harness)
			clk.advance(time.Second)
		}
		resetFeed(b)
		clk.advance(time.Second)
		if !before {
			ask(a.harness)
		}
		n := a.main.count()
		ask(b)
		want := 0
		if before {
			want = 1
		}
		if got, f := a.main.count()-n, b.guard.failedCount(); got != want || f != want {
			t.Errorf("a rejection the other replica kept before the reset (%v): %d requests, %d failed authentications, want %d and %d",
				before, got, f, want, want)
		}
	}
}

// swapStore is the shared answer store with a hook before the write of a rejection.
type swapStore struct {
	shared.AnswerStore
	before func() error
}

func (a *swapStore) Swap(ctx context.Context, kind shared.AnswerKind, key string, record []byte, ttl time.Duration) ([]byte, bool, error) {
	if err := a.before(); err != nil {
		return nil, false, err
	}
	return a.AnswerStore.Swap(ctx, kind, key, record, ttl)
}

// TestR_BAS_034_TheReplicasCountOneRejectedCredentialOnce: requests with one rejected token under way at two replicas that share their
// answers are one failed authentication in all; while the store fails each replica counts one.
func TestR_BAS_034_TheReplicasCountOneRejectedCredentialOnce(t *testing.T) {
	for _, c := range []struct {
		name string
		err  error
		want int
	}{{"the store works", nil, 1}, {"the store fails", errors.New("valkey is away"), 2}} {
		t.Run(c.name, func(t *testing.T) {
			clk := &testClock{t: epoch}
			st := shared.NewLocal(1, clk.now)
			st.Answers = &swapStore{AnswerStore: st.Answers, before: func() error { return c.err }}
			st.Shared = func() bool { return true }
			a := newSiteHarness(t, options{state: st, clock: clk})
			replicas := []*harness{a.harness, newHarness(t, options{state: st, clock: clk, main: a.main})}
			doc := buildDocs(a)
			atOnce(t, a.main, 2*parallel, 2*parallel, func(i int) {
				if w := replicas[i%2].get(doc(i), "Authorization", bearer(a.bad)); w.Code != http.StatusUnauthorized {
					t.Errorf("request %d: %d", i, w.Code)
				}
			})
			if n := replicas[0].guard.failedCount() + replicas[1].guard.failedCount(); n != c.want {
				t.Fatalf("%d failed authentications, want %d", n, c.want)
			}
		})
	}
}

// TestR_BAS_034_ALateWriteOfTheFirstRejectionStillCounts: a second rejection at the same replica that is handled while the first one's
// write to the shared store is on its way counts nothing and leaves no record the first one would take for another replica's.
func TestR_BAS_034_ALateWriteOfTheFirstRejectionStillCounts(t *testing.T) {
	clk := &testClock{t: epoch}
	st := shared.NewLocal(1, clk.now)
	var writes atomic.Int64
	writing, write := make(chan struct{}), make(chan struct{})
	st.Answers = &swapStore{AnswerStore: st.Answers, before: func() error {
		if writes.Add(1) == 1 {
			close(writing)
			<-write
		}
		return nil
	}}
	st.Shared = func() bool { return true }
	h := newHarness(t, options{state: st, clock: clk})
	reject := func() bool {
		sub := iface.Subject{Kind: iface.SubjectInvalid}
		return h.e.answers.putInvalid(context.Background(), "k", &answerVal{Answer: answerBase(answers.Credential, clk.now(), sub, ""), Subject: sub})
	}
	first := make(chan bool, 1)
	go func() { first <- reject() }()
	<-writing
	second := reject()
	close(write)
	if f := <-first; !f || second {
		t.Fatalf("the first rejection counts %v, the second %v, want true and false", f, second)
	}
}
