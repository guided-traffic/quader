package engine

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/answers"
	"github.com/guided-traffic/quader/internal/bastion/guard"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/metrics"
	"github.com/guided-traffic/quader/internal/bastion/shared"
)

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func warm(t *testing.T, s *siteHarness) {
	t.Helper()
	s.site.artifacts[tgz] = payload(1000)
	if w := s.get(tgz, "Authorization", bearer(s.full)); w.Code != http.StatusOK {
		t.Fatalf("warm: %d", w.Code)
	}
}

// TestR_BAS_020_AnAnswerObtainedBeforeARevocationIsNeverUsedAfterIt: an answer whose request left before a token
// entry arrived is not used, also when it reaches the replica (or Valkey) after the entry was applied.
func TestR_BAS_020_AnAnswerObtainedBeforeARevocationIsNeverUsedAfterIt(t *testing.T) {
	t.Run("an answer in memory", func(t *testing.T) {
		s := newSiteHarness(t, options{})
		warm(t, s)
		before := s.main.count()
		s.get(tgz, "Authorization", bearer(s.full))
		if s.main.count() != before {
			t.Fatal("the answer was not used before the revocation")
		}
		s.clock.advance(time.Second)
		s.feed.Record(iface.FeedEntry{ID: "r1", Kind: iface.FeedToken, Tokens: []string{"full"}}, s.clock.now())
		// the main installation now calls the token invalid
		s.site.mu.Lock()
		delete(s.site.readers, s.full)
		s.site.mu.Unlock()
		w := s.get(tgz, "Authorization", bearer(s.full))
		if w.Code != http.StatusUnauthorized || problemCode(w) != "invalid_token" {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		if s.main.count() == before {
			t.Fatal("the revoked token's answer was used")
		}
		if counterValue(t, s.harness, "answers", "credential", "dropped") == 0 && counterValue(t, s.harness, "answers", "shape", "dropped") == 0 {
			t.Fatal("the dropped answer is not counted")
		}
	})
	t.Run("an answer that reaches the replica after the entry", func(t *testing.T) {
		s := newSiteHarness(t, options{})
		s.clock.advance(time.Minute)
		s.feed.Record(iface.FeedEntry{ID: "r1", Kind: iface.FeedToken, Tokens: []string{"tok-1"}}, s.clock.now())
		sub := tokenSubject("tok-1", nil)
		// obtained a second before the entry was received, stored after it
		late := &answerVal{Answer: answerBase(answers.Credential, s.clock.now().Add(-time.Second), sub, ""), Subject: sub}
		s.e.answers.put(context.Background(), answers.Credential, "late", late)
		if s.e.answers.credential(context.Background(), "late") != nil {
			t.Fatal("an answer obtained before the revocation was used after it")
		}
		// an answer whose request left more than 15 s after the entry was received is fine
		fresh := &answerVal{Answer: answerBase(answers.Credential, s.clock.now().Add(16*time.Second), sub, ""), Subject: sub}
		s.clock.advance(20 * time.Second)
		s.e.answers.put(context.Background(), answers.Credential, "fresh", fresh)
		if s.e.answers.credential(context.Background(), "fresh") == nil {
			t.Fatal("a later answer was refused")
		}
	})
	t.Run("an answer that reaches Valkey after the entry", func(t *testing.T) {
		st := shared.NewLocal(1, nil)
		st.Shared = func() bool { return true }
		a := newSiteHarness(t, options{state: st})
		warm(t, a)
		b := newHarness(t, options{state: st, cache: a.cache, main: a.main, clock: a.clock})
		// replica B received the revocation after A obtained the answers
		a.clock.advance(time.Second)
		b.feed.Record(iface.FeedEntry{ID: "r1", Kind: iface.FeedToken, Tokens: []string{"full"}}, a.clock.now())
		before := a.main.count()
		b.get(tgz, "Authorization", bearer(a.full))
		if a.main.count() == before {
			t.Fatal("replica B used the revoked token's answer from Valkey")
		}
	})
}

func TestR_BAS_020_AnAnswerIsUsableForThePeriodAndThenAskedAgain(t *testing.T) {
	s := newSiteHarness(t, options{})
	warm(t, s)
	before := s.main.count()
	// Just before the last fifth of the period: a read in the last fifth renews the answer in the background
	// (R-BAS-020), and that renewal is a request to the main installation whenever its goroutine runs, so a read
	// there cannot tell a dropped answer from a renewal. Here no request at all is allowed, in the foreground or
	// behind it.
	s.clock.advance(s.cfg.Bastion.Answers.Period*4/5 - time.Second)
	s.cfg.Bastion.Cache.ArtifactRevalidateAfter = time.Hour
	s.get(tgz, "Authorization", bearer(s.full))
	s.e.wg.Wait()
	if s.main.count() != before {
		t.Fatal("the answer was dropped inside its period")
	}
	// Then let a whole period pass again.
	before = s.main.count()
	s.clock.advance(s.cfg.Bastion.Answers.Period + time.Second)
	if w := s.get(tgz, "Authorization", bearer(s.full)); w.Code != 200 {
		t.Fatal(w.Code)
	}
	reqs := s.main.requests()[before:]
	if len(reqs) == 0 {
		t.Fatal("the answer outlived its period")
	}
	if counterValue(t, s.harness, "answers", "shape", "expired") == 0 {
		t.Fatal("the expiry is not counted")
	}
}

func TestR_BAS_020_ATokenIsRefusedFromItsExpiryOnAlsoWhileTheMainInstallationIsUnreachable(t *testing.T) {
	exp := epoch.Add(30 * time.Second)
	s := newSiteHarness(t, options{})
	s.site.readers[s.full].expires = &exp
	warm(t, s)
	s.clock.advance(20 * time.Second)
	before := s.main.count()
	if w := s.get(tgz, "Authorization", bearer(s.full)); w.Code != 200 || s.main.count() != before {
		t.Fatalf("before the expiry: %d", w.Code)
	}
	s.clock.advance(11 * time.Second)
	s.setUnreachable(true)
	w := s.get(tgz, "Authorization", bearer(s.full))
	if w.Code == 200 || w.Body.Len() > 0 && w.Body.Len() == 1000 {
		t.Fatalf("an expired token read while the main installation was unreachable: %d", w.Code)
	}
	if w.Code != 503 {
		t.Fatalf("%d", w.Code)
	}
	// reachable again: the main installation is asked and says what it says
	s.setUnreachable(false)
	s.site.readers[s.full].expires = nil
	if w := s.get(tgz, "Authorization", bearer(s.full)); w.Code != 200 {
		t.Fatalf("%d", w.Code)
	}
}

func TestR_BAS_020_ARefusedAnswerIsKeptLikeAnAllowedOne(t *testing.T) {
	s := newSiteHarness(t, options{})
	warm(t, s)
	for i := 0; i < 5; i++ {
		w := s.get(tgz, "Authorization", bearer(s.bad))
		if w.Code != http.StatusUnauthorized || problemCode(w) != "invalid_token" {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
	}
	if n := s.main.count(); n != 2 {
		t.Fatalf("%d requests: an invalid token costs the main installation one request per period", n)
	}
	if n := s.guard.failedCount(); n != 1 {
		t.Fatalf("%d failed authentications counted, want the one the main installation reported", n)
	}
	s.clock.advance(s.cfg.Bastion.Answers.Period + time.Second)
	s.get(tgz, "Authorization", bearer(s.bad))
	if s.main.count() != 3 {
		t.Fatalf("%d requests after the period", s.main.count())
	}
}

func TestR_BAS_020_TheAnswersAreBoundedAndCounted(t *testing.T) {
	s := newSiteHarness(t, options{})
	s.e.answers.mem.maxItems = 5
	for i := 0; i < 20; i++ {
		tok := newToken(t, "pat")
		s.site.addReader(tok, &reader{id: "t" + itoa(i), read: iface.ReadFull})
		s.site.artifacts[tgz] = payload(100)
		if w := s.get(tgz, "Authorization", bearer(tok)); w.Code != 200 {
			t.Fatal(w.Code)
		}
	}
	if n := s.e.answers.mem.len(); n > 5 {
		t.Fatalf("%d answers held, at most 5", n)
	}
	total := 0.0
	for _, k := range []string{"credential", "shape", "url"} {
		total += readCounter(s.m.Answers.WithLabelValues(k))
	}
	if total != float64(s.e.answers.mem.len()) {
		t.Fatalf("the gauge says %v, memory holds %d", total, s.e.answers.mem.len())
	}
}

// TestR_BAS_020_AnswersAreSharedThroughTheSharedStoreAndAnUnreadableRecordIsIgnored: a second replica uses the
// answers the first one stored; a record the store hands back that the engine cannot read is ignored, counted and
// deleted. The signature of a record (a forged or a moved one) is the store's: the Valkey form signs on Put and
// verifies on Get, and its tests are in internal/bastion/shared; the engine hands it plain records.
func TestR_BAS_020_AnswersAreSharedThroughTheSharedStoreAndAnUnreadableRecordIsIgnored(t *testing.T) {
	st := shared.NewLocal(1, nil)
	st.Shared = func() bool { return true }
	a := newSiteHarness(t, options{state: st})
	warm(t, a)
	b := newHarness(t, options{state: st, cache: a.cache, main: a.main, clock: a.clock})
	before := a.main.count()
	w := b.get(tgz, "Authorization", bearer(a.full))
	if w.Code != 200 || a.main.count() != before {
		t.Fatalf("replica B did not use the answers of replica A: %d, %d new requests", w.Code, a.main.count()-before)
	}
	key := memKey(answers.Shape, shapeKey("garbled", "web/npm-all"))
	_ = st.Answers.Put(context.Background(), shared.AnswerShape, hashKey(key), []byte(`not json`), time.Hour)
	if b.e.answers.shape(context.Background(), "garbled", "web/npm-all") != nil {
		t.Fatal("an unreadable record was accepted")
	}
	if counterValue(t, b, "answers", "shape", "bad_signature") != 1 {
		t.Fatal("the unreadable record is not counted")
	}
	if _, ok, _ := st.Answers.Get(context.Background(), shared.AnswerShape, hashKey(key)); ok {
		t.Fatal("the unreadable record was not deleted")
	}
}

// listStore lists what is written to the shared store: "<key> <record>" of every answer.
type listStore struct {
	shared.AnswerStore
	mu      sync.Mutex
	written []string
}

func (l *listStore) Put(ctx context.Context, kind shared.AnswerKind, key string, record []byte, ttl time.Duration) error {
	l.mu.Lock()
	l.written = append(l.written, key+" "+string(record))
	l.mu.Unlock()
	return l.AnswerStore.Put(ctx, kind, key, record, ttl)
}

// TestR_BAS_020_TheSharedRecordOfAnAnonymousRefusalNamesNoAddress: the refusal kept for one client address (R-BAS-019) serves that
// address on every replica, and neither its key nor its record in the shared store holds the address.
func TestR_BAS_020_TheSharedRecordOfAnAnonymousRefusalNamesNoAddress(t *testing.T) {
	const addr = "198.51.100.77"
	st := shared.NewLocal(1, nil)
	st.Shared = func() bool { return true }
	list := &listStore{AnswerStore: st.Answers}
	st.Answers = list
	a := newPkgHarness(t, options{state: st})
	tag := a.site.tag("team/app", "1")
	a.askFrom(addr, http.MethodHead, tag)
	if len(list.written) == 0 {
		t.Fatal("the refusal was not shared")
	}
	for _, w := range list.written {
		if strings.Contains(w, addr) {
			t.Errorf("a shared answer holds the client address: %s", w)
		}
	}
	b := newHarness(t, options{state: st, cache: a.cache, main: a.main, clock: a.clock})
	m := a.mark()
	if w := b.doFrom(addr, http.MethodHead, tag, nil); w.Code != http.StatusUnauthorized {
		t.Fatalf("replica B: %d", w.Code)
	}
	a.wantCost(t, "the same address at replica B", m, 0, 0, 0)
}

// TestR_BAS_036_AStaleAnswerInMemoryDoesNotHideTheFreshOneAnotherReplicaShares: replica B keeps its own answers of
// $FULL from an earlier request; after the period they are stale, replica A obtains them again and shares them. B, with
// its address in the failed-authentication timeout, uses A's credential answer instead of refusing $FULL with
// auth_timeout, and sends nothing to the main installation (R-BAS-034, R-BAS-036, Q-BAS-153; seen in the e2e run
// 43698804297, where the last request of $FULL reached the replica that held the stale copy).
func TestR_BAS_036_AStaleAnswerInMemoryDoesNotHideTheFreshOneAnotherReplicaShares(t *testing.T) {
	clk := &testClock{t: epoch}
	st := shared.NewLocal(1, clk.now)
	st.Shared = func() bool { return true }
	a := newSiteHarness(t, options{state: st, clock: clk})
	b := newHarness(t, options{state: st, cache: a.cache, main: a.main, clock: clk})
	a.site.artifacts[tgz] = payload(1000)
	if w := b.get(tgz, "Authorization", bearer(a.full)); w.Code != http.StatusOK {
		t.Fatalf("replica B, first request: %d", w.Code)
	}
	clk.advance(a.cfg.Bastion.Answers.Period + time.Second)
	a.tick()
	b.tick()
	if w := a.get(tgz, "Authorization", bearer(a.full)); w.Code != http.StatusOK {
		t.Fatalf("replica A after the period: %d", w.Code)
	}
	b.guard.timeout = guard.Verdict{Status: 429, Code: iface.CodeAuthTimeout, RetryAfter: 15 * time.Minute, Reason: metrics.RefusedAuthTimeout}
	before := a.main.count()
	w := b.get(tgz, "Authorization", bearer(a.full))
	if w.Code != http.StatusOK {
		t.Fatalf("replica B in the timeout refused $FULL, whose fresh answer replica A shares: %d %s", w.Code, w.Body.String())
	}
	if n := a.main.count() - before; n != 0 {
		t.Fatalf("replica B sent %d requests to the main installation, want none: A's answers are shared", n)
	}
}

// TestR_BAS_026_AFeedEntryDeletesTheAnswersItMatchesAndAResetDeletesAll: the engine is the link's AnswerSink.
func TestR_BAS_026_AFeedEntryDeletesTheAnswersItMatchesAndAResetDeletesAll(t *testing.T) {
	s := newSiteHarness(t, options{})
	warm(t, s)
	if s.e.answers.mem.len() == 0 {
		t.Fatal("warm left no answers")
	}
	other := newToken(t, "pat")
	s.site.addReader(other, &reader{id: "other", read: iface.ReadFull})
	s.get(tgz, "Authorization", bearer(other))
	held := s.e.answers.mem.len()

	s.main.mu.Lock()
	s.main.feedAns = iface.FeedAnswer{Entries: []iface.FeedEntry{{ID: "e1", At: s.clock.now(), Kind: iface.FeedToken, Tokens: []string{"full"}}}, Cursor: iface.Cursor{At: epoch, ID: "e1"}.String()}
	s.main.mu.Unlock()
	s.clock.advance(time.Second)
	s.tick()
	if got := s.e.answers.mem.len(); got >= held || got == 0 {
		t.Fatalf("answers held %d -> %d: only those of the revoked token go", held, got)
	}
	s.main.mu.Lock()
	s.main.feedAns = iface.FeedAnswer{Reset: true, Cursor: iface.Cursor{At: epoch}.String()}
	s.main.mu.Unlock()
	s.tick()
	if got := s.e.answers.mem.len(); got != 0 {
		t.Fatalf("a reset left %d answers", got)
	}
}

// TestR_BAS_096_ARuleEntryDropsTheAnswersThatNameItsRuleAndKeepsTheOthers: a rule entry of the feed (Q-BAS-553) makes every
// answer whose subject the main installation named with one of its rules unusable, its credential, shape and package answers
// alike, so the caller's next request asks again and learns its rules; an answer that names the rule beside another (a caller in
// several groups, Q-BAS-555) goes too; an answer naming another rule, and one naming none, stay.
func TestR_BAS_096_ARuleEntryDropsTheAnswersThatNameItsRuleAndKeepsTheOthers(t *testing.T) {
	s := newSiteHarness(t, options{})
	ctx := context.Background()
	named := func(id string, rules ...string) iface.Subject {
		sub := tokenSubject(id, nil)
		if len(rules) > 0 {
			sub.Limits = &iface.SubjectLimits{Key: "user:p-" + id, Rules: rules}
		}
		return sub
	}
	o := s.clock.now()
	put := func(key string, sub iface.Subject) {
		s.e.answers.put(ctx, answers.Credential, key, &answerVal{Answer: answerBase(answers.Credential, o, sub, ""), Subject: sub})
		s.e.answers.put(ctx, answers.Shape, shapeKey(key, "web/npm-all"), &answerVal{Answer: answerBase(answers.Shape, o, sub, "web/npm-all"), Read: iface.ReadPartial})
		s.e.answers.put(ctx, answers.Package, packageKey(key, "web/npm-all", "left-pad"), &answerVal{Answer: answerBase(answers.Package, o, sub, "web/npm-all"), Read: iface.ReadFull})
	}
	put("group", named("t1", "rule-group"))
	put("groups", named("t4", "rule-another-group", "rule-group"))
	put("kind", named("t2", "rule-user"))
	put("none", named("t3"))

	s.clock.advance(time.Second)
	s.main.mu.Lock()
	s.main.feedAns = iface.FeedAnswer{
		Entries: []iface.FeedEntry{{ID: "e1", At: s.clock.now(), Kind: iface.FeedRule, Rules: []string{"rule-group"}}},
		Cursor:  iface.Cursor{At: epoch, ID: "e1"}.String(),
	}
	s.main.mu.Unlock()
	s.tick()

	usable := func(key string) [3]bool {
		return [3]bool{
			s.e.answers.credential(ctx, key) != nil,
			s.e.answers.shape(ctx, key, "web/npm-all") != nil,
			s.e.answers.pkg(ctx, key, "web/npm-all", "left-pad") != nil,
		}
	}
	if got := usable("group"); got != [3]bool{} {
		t.Errorf("the answers naming the rule (credential, shape, package) are usable: %v", got)
	}
	if got := usable("groups"); got != [3]bool{} {
		t.Errorf("the answers naming the rule beside another (credential, shape, package) are usable: %v", got)
	}
	for _, key := range []string{"kind", "none"} {
		if got := usable(key); got != [3]bool{true, true, true} {
			t.Errorf("the answers of %q (credential, shape, package) are usable: %v, want all", key, got)
		}
	}
}

func TestR_BAS_020_ANoHistoryMeansNoAnswerIsUsed(t *testing.T) {
	// A replica whose link never read the feed has no history: it is unreachable, and the answers the shared
	// cache holds are not used (rule 4) - the request is a 503, not a hit.
	a := newSiteHarness(t, options{})
	warm(t, a)
	b := newHarness(t, options{cache: a.cache, main: a.main, clock: a.clock, noFeed: true, state: shared.NewLocal(1, a.clock.now)})
	if !b.link.State().HistoryStart.IsZero() {
		t.Fatal("a link without a successful feed read has a history start")
	}
	before := a.main.count()
	if w := b.get(tgz, "Authorization", bearer(a.full)); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("an answer was used before the feed history started: %d", w.Code)
	}
	if a.main.count() != before {
		t.Fatal("a request went to the main installation while the link has no history")
	}
	// rule 4: an answer obtained before the history start plus 15 s is not used. A reset starts the history now.
	s := newSiteHarness(t, options{})
	warm(t, s)
	s.clock.advance(time.Second)
	s.main.mu.Lock()
	s.main.feedAns = iface.FeedAnswer{Reset: true, Cursor: iface.Cursor{At: s.clock.now()}.String()}
	s.main.mu.Unlock()
	s.tick()
	before = s.main.count()
	s.get(tgz, "Authorization", bearer(s.full))
	if s.main.count() == before {
		t.Fatal("an answer older than the feed history was used")
	}
}

func TestR_BAS_020_AnAnswerInTheLastFifthOfItsPeriodIsRefreshedInTheBackgroundWithOneCollapsedCheck(t *testing.T) {
	s := newSiteHarness(t, options{cfg: []func(*configT){func(c *configT) { c.Bastion.Cache.ArtifactRevalidateAfter = time.Hour }}})
	warm(t, s)
	s.clock.advance(s.cfg.Bastion.Answers.Period / 5 * 4)
	s.clock.advance(time.Second)
	before := s.main.count()
	s.main.delay = 100 * time.Millisecond
	for i := 0; i < 20; i++ {
		if w := s.get(tgz, "Authorization", bearer(s.full)); w.Code != 200 {
			t.Fatal(w.Code)
		}
	}
	waitFor(t, "the refresh", func() bool { return s.main.count() > before })
	s.e.wg.Wait()
	reqs := s.main.requests()[before:]
	if len(reqs) != 1 || reqs[0].Kind != "check" {
		t.Fatalf("%+v", reqs)
	}
	// the answer is renewed: its time is the time of the refresh
	sa := s.e.answers.shape(context.Background(), credentialKey(s.full), "web/npm-all")
	if sa == nil || !sa.ObtainedAt.Equal(s.clock.now()) {
		t.Fatalf("the shape answer was not renewed: %+v", sa)
	}
	// inside the first four fifths nothing is refreshed
	s2 := newSiteHarness(t, options{})
	warm(t, s2)
	b2 := s2.main.count()
	s2.clock.advance(time.Minute)
	s2.get(tgz, "Authorization", bearer(s2.full))
	s2.e.wg.Wait()
	if s2.main.count() != b2 {
		t.Fatal("a young answer was refreshed")
	}
}

// A request that read the shape answer before a refresh renewed it reaches refreshShape after that refresh left the
// collapse: it must not start a second check for an answer that is young again.
func TestR_BAS_020_ARequestHoldingTheShapeOfBeforeTheRefreshStartsNoSecondCheck(t *testing.T) {
	s := newSiteHarness(t, options{cfg: []func(*configT){func(c *configT) { c.Bastion.Cache.ArtifactRevalidateAfter = time.Hour }}})
	warm(t, s)
	s.clock.advance(s.cfg.Bastion.Answers.Period/5*4 + time.Second)
	key := credentialKey(s.full)
	stale := s.e.answers.shape(context.Background(), key, "web/npm-all")
	if stale == nil {
		t.Fatal("warm left no shape answer")
	}
	if w := s.get(tgz, "Authorization", bearer(s.full)); w.Code != 200 {
		t.Fatal(w.Code)
	}
	s.e.wg.Wait()
	before := s.main.count()
	q := &rq{e: s.e, cred: credential{token: s.full, key: key}, repo: "web/npm-all"}
	s.e.refreshShape(q, stale)
	s.e.wg.Wait()
	if got := s.main.count(); got != before {
		t.Fatalf("a request with the old shape started %d more checks after the refresh", got-before)
	}
}

func TestR_BAS_020_TheCounterAndTheGaugeOfTheAnswersFollowTheLookups(t *testing.T) {
	s := newSiteHarness(t, options{})
	warm(t, s)
	s.get(tgz, "Authorization", bearer(s.full))
	if counterValue(t, s.harness, "answers", "credential", metrics.AnswerHit) == 0 || counterValue(t, s.harness, "answers", "shape", metrics.AnswerMiss) == 0 {
		t.Fatal("hits and misses are not counted")
	}
	if readCounter(s.m.Answers.WithLabelValues("credential")) != 1 || readCounter(s.m.Answers.WithLabelValues("shape")) != 1 {
		t.Fatal("the gauges do not hold the answers")
	}
	// The gauge counts the answers a replica holds, not the lookups: a second lookup within the period hits the shape answer it
	// holds and adds none, and once period and grace have passed without a lookup the janitor drops it and the gauge of the kind
	// shape reads 0 while the counter keeps the hits. That is the 0 read on the development profile (period 30 s, grace 90 s):
	// a replica read two minutes after its lookups, or the other replica of the release, which served none of them.
	hits := counterValue(t, s.harness, "answers", "shape", metrics.AnswerHit)
	s.get(tgz, "Authorization", bearer(s.full))
	if got := counterValue(t, s.harness, "answers", "shape", metrics.AnswerHit); got <= hits {
		t.Fatalf("a second lookup within the period: %v shape hits, want more than %v", got, hits)
	}
	if got := readCounter(s.m.Answers.WithLabelValues("shape")); got != 1 {
		t.Fatalf("after a hit the gauge of kind shape reads %v, want the one answer it holds", got)
	}
	s.clock.advance(s.cfg.Bastion.Answers.Period + s.cfg.Bastion.Answers.GracePeriod + time.Second)
	s.e.janitor()
	if got := readCounter(s.m.Answers.WithLabelValues("shape")); got != 0 {
		t.Fatalf("after period and grace without a lookup the gauge of kind shape reads %v, want 0", got)
	}
	if got := counterValue(t, s.harness, "answers", "shape", metrics.AnswerHit); got <= hits {
		t.Fatalf("the counter of shape hits fell to %v", got)
	}
}
