package engine

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/answers"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/errs"
)

// What a replica's memory holds of its callers' requests (R-BAS-020, R-BAS-023, R-BAS-024): no key of a caller's length, and values up
// to a bound in bytes. Every case is a unit test of milliseconds with kilobytes.

// TestR_BAS_020_AStoreHoldsNoKeyOfItsCallersLength: a request target of 60 KiB costs a store a key of 32 bytes, in the map and in the
// entry, and two targets that differ in their last byte stay two entries.
func TestR_BAS_020_AStoreHoldsNoKeyOfItsCallersLength(t *testing.T) {
	c := newLRU[int](10, 0, nil)
	long := "/api/npm/web/npm-all/x?q=" + strings.Repeat("a", 60<<10)
	c.put(long+"1", 1, 0)
	c.put(long+"2", 2, 0)
	for k, el := range c.items {
		if e := el.Value.(*lruEntry[int]); len(k) != 32 || e.key != k {
			t.Fatalf("a target of %d bytes is held as a key of %d bytes in the map and %.40v in the entry", len(long)+1, len(k), e.key)
		}
	}
	one, _ := c.get(long + "1")
	two, _ := c.get(long + "2")
	if c.len() != 2 || one != 1 || two != 2 {
		t.Fatalf("%d entries with the values %d and %d, want two entries", c.len(), one, two)
	}
}

// refused is a refusal with a body of n bytes.
func refused(status, n int) refusal {
	return refusal{Status: status, Header: http.Header{"Content-Type": {"application/problem+json"}}, Body: make([]byte, n)}
}

// TestR_BAS_020_TheKeptRefusalsAreBoundedInBytes: URL answers whose refusals hold 1 KiB each stay below the store's bound in bytes long
// before its bound in entries; the least recently used goes first.
func TestR_BAS_020_TheKeptRefusalsAreBoundedInBytes(t *testing.T) {
	s := newSiteHarness(t, options{})
	mem := s.e.answers.mem
	if want := int64(s.cfg.Bastion.Answers.MaxEntries) * keptBytesPerEntry; mem.maxCost != want {
		t.Fatalf("the answers are bounded by %d bytes, want %d", mem.maxCost, want)
	}
	mem.maxCost = 8 << 10
	put := func(i int) {
		r := refused(http.StatusForbidden, 1<<10)
		a := answers.Answer{ObtainedAt: s.clock.now(), Repository: "web/npm-all"}
		s.e.answers.put(t.Context(), answers.URL, urlKey("cred", fmt.Sprint(i)), &answerVal{Answer: a, Refusal: &r})
	}
	has := func(i int) bool { return s.e.answers.url(t.Context(), "cred", fmt.Sprint(i)) != nil }
	put(0)
	put(1)
	for i := 2; i < 12; i++ {
		if !has(0) { // used before every write, so it is never the coldest
			t.Fatalf("the answer in use was evicted before entry %d", i)
		}
		put(i)
	}
	if mem.cost > mem.maxCost || mem.len() < 3 || mem.len() > 8 {
		t.Fatalf("%d answers of 1 KiB held at a cost of %d, the bound is %d", mem.len(), mem.cost, mem.maxCost)
	}
	if has(1) {
		t.Fatal("the least recently used answer is still held")
	}
}

// TestR_BAS_024_TheNegativeEntriesAreBoundedInBytes: the same for the 404s kept per cache key.
func TestR_BAS_024_TheNegativeEntriesAreBoundedInBytes(t *testing.T) {
	s := newSiteHarness(t, options{cfg: []func(*configT){func(c *configT) { c.Bastion.Cache.NegativeMaxEntries = 10 }}})
	if s.e.neg.maxCost != keptBytesMin {
		t.Fatalf("ten negative entries are bounded by %d bytes, want the least bound %d", s.e.neg.maxCost, keptBytesMin)
	}
	s.e.neg.maxCost = 8 << 10
	for i := range 12 {
		s.e.negPut(t.Context(), fmt.Sprint(i), &negEntry{Repository: "web/npm-all", StoredAt: s.clock.now(), Refusal: refused(http.StatusNotFound, 1<<10)})
	}
	if n := s.e.neg.len(); s.e.neg.cost > s.e.neg.maxCost || n < 3 || n > 8 {
		t.Fatalf("%d negative entries of 1 KiB held at a cost of %d, the bound is %d", n, s.e.neg.cost, s.e.neg.maxCost)
	}
	if s.e.negGet(t.Context(), "0") != nil || s.e.negGet(t.Context(), "11") == nil {
		t.Fatal("the oldest entry is held or the newest is not")
	}
}

// TestR_BAS_020_AnOrdinaryEntryCostsLessThanItsShare: an ordinary entry of every kind costs less than keptBytesPerEntry, so
// answers.max_entries and negative_max_entries are the bounds that bind. The refusals are those of a path of 150 bytes with the headers
// the main installation's answers carry.
func TestR_BAS_020_AnOrdinaryEntryCostsLessThanItsShare(t *testing.T) {
	id := strings.Repeat("i", 36)
	exp := epoch
	sub := iface.Subject{Kind: iface.SubjectToken, TokenID: id, PrincipalID: id, ExpiresAt: &exp, Limits: &iface.SubjectLimits{Key: "user:" + id, Rules: []string{id, id}}}
	path := "/api/maven/platform/maven-releases/" + strings.Repeat("p", 115)
	r := httptest.NewRequest(http.MethodGet, path, nil)
	problem, _ := errs.ProblemFor(r.WithContext(errs.WithBastionForward(r.Context())), errs.E(errs.NotFound, errs.CodeNotFound, errs.DetailNotFound), "")
	body, err := json.Marshal(problem)
	if err != nil || !strings.Contains(string(body), path) {
		t.Fatalf("the problem does not repeat the path: %s %v", body, err)
	}
	ref := refusal{Status: http.StatusNotFound, Body: body, Header: http.Header{
		"Content-Type": {"application/problem+json"}, "X-Content-Type-Options": {"nosniff"}, "Vary": {"Accept, Accept-Encoding"},
		"Cache-Control": {"private, no-cache"}, "Docker-Distribution-Api-Version": {"registry/2.0"},
	}}
	base := func(k answers.Kind) answers.Answer { return answerBase(k, epoch, sub, "platform/maven-releases") }
	for name, cost := range map[string]int64{
		"credential answer":    (&answerVal{Answer: base(answers.Credential), Subject: sub}).cost(),
		"shape answer":         (&answerVal{Answer: base(answers.Shape), Read: iface.ReadFull}).cost(),
		"URL answer":           (&answerVal{Answer: base(answers.URL), Allowed: true, SHA256: sha(nil)}).cost(),
		"refusal's URL answer": (&answerVal{Answer: base(answers.URL), Refusal: &ref}).cost(),
		"negative entry":       (&negEntry{Repository: "platform/maven-releases", StoredAt: epoch, Refusal: ref}).cost(),
	} {
		if cost < costEntry || cost > keptBytesPerEntry {
			t.Errorf("a %s costs %d bytes, its share of the bound is %d", name, cost, keptBytesPerEntry)
		}
	}
}

// TestR_BAS_023_APrivateCopyCostsItsHeadersToo: a copy's headers count against private_documents_max_bytes as its body does.
func TestR_BAS_023_APrivateCopyCostsItsHeadersToo(t *testing.T) {
	s := newSiteHarness(t, options{})
	s.e.privPut("cred", "/x", &privDoc{Header: http.Header{"Link": {strings.Repeat("l", 4<<10)}}, Body: make([]byte, 1<<10)})
	if s.e.priv.cost < 5<<10 {
		t.Fatalf("a copy with 4 KiB of headers and a body of 1 KiB costs %d", s.e.priv.cost)
	}
}

// TestR_BAS_024_TheJanitorDropsWhatRanOut: a negative entry past negative_period and a mark of a failed handover past its time leave the
// memory without being asked for again; what still holds stays.
func TestR_BAS_024_TheJanitorDropsWhatRanOut(t *testing.T) {
	s := newSiteHarness(t, options{})
	neg := func(key string) {
		s.e.negPut(t.Context(), key, &negEntry{Repository: "web/npm-all", StoredAt: s.clock.now(), Refusal: refused(http.StatusNotFound, 10)})
	}
	neg("old")
	s.e.markNoOffer("old")
	s.clock.advance(s.cfg.Bastion.Cache.ArtifactRevalidateAfter + time.Second)
	neg("new")
	s.e.markNoOffer("new")
	s.e.janitor()
	if n, m := s.e.neg.len(), s.e.noOffer.len(); n != 1 || m != 1 {
		t.Fatalf("%d negative entries and %d marks held, want the one of each that has not run out", n, m)
	}
	if s.e.negGet(t.Context(), "new") == nil || !s.e.marked("new") {
		t.Fatal("the janitor dropped what still holds")
	}
}

// assertNothingKeptNames holds that no answer, negative entry or private copy in memory and no entry of the cache names a secret of a
// request. The keys in memory are hashes, so the values are what can.
func assertNothingKeptNames(t *testing.T, h *harness, secret string) {
	t.Helper()
	check := func(what string, v any, body []byte) {
		t.Helper()
		if b, err := json.Marshal(v); err != nil || strings.Contains(string(b), secret) || strings.Contains(string(body), secret) {
			t.Errorf("%s names the secret (%v)", what, err)
		}
	}
	held := 0
	h.e.answers.mem.retain(func(_ lruKey, v *answerVal) bool {
		var body []byte
		if v.Refusal != nil {
			body = v.Refusal.Body
		}
		held++
		check("the answer of the kind "+string(v.Kind), v, body)
		return true
	})
	h.e.neg.retain(func(_ lruKey, n *negEntry) bool { check("a negative entry", n, n.Refusal.Body); return true })
	h.e.priv.retain(func(_ lruKey, d *privDoc) bool { check("a private copy", d, d.Body); return true })
	for path, rec := range h.cache.entryRecords() {
		check("the cache entry "+path, path, rec)
	}
	if held == 0 {
		t.Error("no answer is held, so nothing was checked")
	}
}
