package engine

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
	"github.com/guided-traffic/quader/internal/formats/huggingface/xet"
)

// together runs n requests at once and returns their answers.
func together(n int, ask func(i int) *httptest.ResponseRecorder) []*httptest.ResponseRecorder {
	out := make([]*httptest.ResponseRecorder, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { out[i] = ask(i) })
	}
	wg.Wait()
	return out
}

// gather holds every conditional request of the main installation's double until n of them have arrived, so that they are all confirmed
// before one of them opens the kept bytes, and every other request for delay.
func gather(m *fakeMain, n int, delay time.Duration) {
	do := m.doFn
	var mu sync.Mutex
	seen, all := 0, make(chan struct{})
	m.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		if f.Kind != mainclient.KindConditional {
			time.Sleep(delay)
			return do(f)
		}
		mu.Lock()
		if seen++; seen == n {
			close(all)
		}
		mu.Unlock()
		select {
		case <-all:
		case <-time.After(5 * time.Second):
			return nil, fmt.Errorf("%d conditional requests did not arrive", n)
		}
		return do(f)
	}
}

// wantRequests fails unless the main installation received the conditional requests and the transfers named since the mark.
func wantRequests(t *testing.T, m *fakeMain, mark, conditional, transfers int) {
	t.Helper()
	var c, f int
	for _, r := range m.requests()[mark:] {
		if r.Kind == mainclient.KindConditional {
			c++
		} else {
			f++
		}
	}
	if c != conditional || f != transfers {
		t.Errorf("the main installation received %d conditional requests and %d transfers, want %d and %d", c, f, conditional, transfers)
	}
}

// loseBytes takes the bytes of the content address sum away at its next open, or at each one, after the entry was looked up.
func (c *testCache) loseBytes(sum string, always bool) {
	var once sync.Once
	c.fault.SetOnRead(func(key string) {
		switch {
		case !strings.HasSuffix(key, sum):
		case always:
			c.deleteObject(sum)
		default:
			once.Do(func() { c.deleteObject(sum) })
		}
	})
}

// xetMain answers a xorb's request with the file it is synthesized from, and the validator of that file with 304.
func xetMain(m *fakeMain, file []byte) {
	etag := `"` + sha(file) + `"`
	m.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		sub := tokenSubject("gr", nil)
		if f.IfNoneMatch == etag {
			return resp(http.StatusNotModified, marking(iface.ClassArtifact, iface.ReadFull, xetRepo, sub), http.Header{"Etag": {etag}}, ""), nil
		}
		return resp(http.StatusOK, marking(iface.ClassArtifact, iface.ReadFull, xetRepo, sub),
			http.Header{"Etag": {etag}, "Content-Type": {"application/octet-stream"}}, string(file)), nil
	}
}

// grantOf is the query of a download grant of its own for every i.
func grantOf(i int) string {
	return strings.Replace(grantQuery(epoch.Add(time.Hour)), "0b6f2c1e", fmt.Sprintf("0b6f2c%02x", i), 1)
}

// TestR_BAS_025_AKeptFileThatIsRefusedIsFetchedOnce: callers whose kept file the main installation has just confirmed and whose bytes are
// refused, or gone, share one fetch of it, each on its own permission: a xorb's grant on the 304 of its own request, a full reader on its
// shape, an anonymous caller on what every anonymous caller is answered, a link on its own answer. Unit tier, milliseconds; one file of
// 300 KiB and documents of bytes.
func TestR_BAS_025_AKeptFileThatIsRefusedIsFetchedOnce(t *testing.T) {
	const callers = 8
	t.Run("a xorb's file that was changed in the store", func(t *testing.T) {
		h := newHarness(t, options{})
		file := bytes.Repeat([]byte("quader xet "), 300<<10/11)
		xetMain(h.main, file)
		_, _, xorbBytes := xet.SynthXorbSpan(int64(len(file)), 0)
		whole := xorbOfFile(t, file, 0, 0, xorbBytes-1)
		link := func(i int) string { return xetBase() + "xorbs/" + sha(file) + "/0?" + grantOf(i) }
		if w := h.get(link(callers)); w.Code != http.StatusOK {
			t.Fatalf("the fill: %d", w.Code)
		}
		eventuallyTrue(t, 10*time.Second, "the fill's entry", func() bool { return h.cache.entryCount() == 1 })
		other := bytes.Clone(file)
		other[0] ^= 0xff
		h.cache.putRaw(sha(file), other)
		mark := h.main.count()
		gather(h.main, callers, 50*time.Millisecond)
		for i, w := range together(callers, func(i int) *httptest.ResponseRecorder { return h.get(link(i)) }) {
			if w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), whole) {
				t.Errorf("caller %d: %d with %d bytes, the xorb's own: %v", i, w.Code, w.Body.Len(), bytes.Equal(w.Body.Bytes(), whole))
			}
		}
		wantRequests(t, h.main, mark, callers, 1)
	})

	for name, header := range map[string]func(s *siteHarness) []string{
		"a document of full readers": func(s *siteHarness) []string { return []string{"Authorization", bearer(s.full)} },
		"a document of anonymous callers": func(s *siteHarness) []string {
			s.site.addReader("", &reader{id: "anon", read: iface.ReadPartial, sameDoc: true})
			return nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSiteHarness(t, options{})
			s.site.docs[keptDoc] = keptBody
			hdr := header(s)
			for _, h := range [][]string{{"Authorization", bearer(s.full)}, hdr} { // the entry, and the shape of the callers
				if w := s.get(keptDoc, h...); w.Code != http.StatusOK {
					t.Fatalf("the document: %d %s", w.Code, w.Body)
				}
			}
			s.clock.advance(s.cfg.Bastion.Cache.MetadataRevalidateAfter + time.Second)
			mark := s.main.count()
			gather(s.main, callers, 50*time.Millisecond)
			s.cache.loseBytes(sha([]byte(keptBody)), false)
			for i, w := range together(callers, func(int) *httptest.ResponseRecorder { return s.get(keptDoc, hdr...) }) {
				if w.Code != http.StatusOK || w.Body.String() != keptBody {
					t.Errorf("caller %d: %d %q", i, w.Code, w.Body)
				}
			}
			wantRequests(t, s.main, mark, callers, 1)
		})
	}

	t.Run("a file of a link", func(t *testing.T) {
		h, site := newLinkHarness(t)
		const file = "a file behind a link"
		path := iface.LinkPrefix + site.add(t, "l1", "a.bin", file) + "/a.bin"
		if w := h.get(path); w.Code != http.StatusOK {
			t.Fatalf("the fill: %d %s", w.Code, w.Body)
		}
		eventuallyTrue(t, 10*time.Second, "the fill's entry", func() bool { return h.cache.entryCount() == 1 })
		h.clock.advance(h.cfg.Bastion.Cache.ArtifactRevalidateAfter + time.Second)
		h.tick()
		mark := h.main.count()
		gather(h.main, callers, 50*time.Millisecond)
		h.cache.loseBytes(sha([]byte(file)), false)
		for i, w := range together(callers, func(int) *httptest.ResponseRecorder { return h.get(path) }) {
			if w.Code != http.StatusOK || w.Body.String() != file {
				t.Errorf("caller %d: %d %q", i, w.Code, w.Body)
			}
		}
		wantRequests(t, h.main, mark, callers, 1)
	})
}

const (
	keptDoc  = "/api/npm/web/npm-all/sdk"
	keptBody = `{"name":"sdk"}`
)

// TestR_BAS_025_AWaiterOfAnotherCallersCheckSharesTheFetch: requests of one caller the Bastion holds no answer of yet wait for the first
// one's conditional request and then, the kept bytes being gone, for one fetch. Unit tier, milliseconds; a document of bytes and a file of
// 1 KiB.
func TestR_BAS_025_AWaiterOfAnotherCallersCheckSharesTheFetch(t *testing.T) {
	const requests = 10
	s := newSiteHarness(t, options{})
	s.site.docs[keptDoc] = keptBody
	if w := s.get(keptDoc, "Authorization", bearer(s.full)); w.Code != http.StatusOK {
		t.Fatalf("the document: %d %s", w.Code, w.Body)
	}
	tok := newToken(t, "pat")
	s.site.addReader(tok, &reader{id: "new", read: iface.ReadFull})
	mark := s.main.count()
	s.main.delay = 50 * time.Millisecond
	s.cache.loseBytes(sha([]byte(keptBody)), false)
	for i, w := range together(requests, func(int) *httptest.ResponseRecorder { return s.get(keptDoc, "Authorization", bearer(tok)) }) {
		if w.Code != http.StatusOK || w.Body.String() != keptBody {
			t.Errorf("request %d: %d %q", i, w.Code, w.Body)
		}
	}
	wantRequests(t, s.main, mark, 1, 1)

	// Of one grant no answer is kept: a request that waited once asks for itself and waits for no other one's.
	h := newHarness(t, options{})
	file := bytes.Repeat([]byte("quader xet "), 100)
	xetMain(h.main, file)
	_, _, xorbBytes := xet.SynthXorbSpan(int64(len(file)), 0)
	whole := xorbOfFile(t, file, 0, 0, xorbBytes-1)
	link := xetBase() + "xorbs/" + sha(file) + "/0?" + grantOf(0)
	if w := h.get(link); w.Code != http.StatusOK {
		t.Fatalf("the fill: %d", w.Code)
	}
	eventuallyTrue(t, 10*time.Second, "the fill's entry", func() bool { return h.cache.entryCount() == 1 })
	mark = h.main.count()
	h.main.delay = 20 * time.Millisecond
	for i, w := range together(requests, func(int) *httptest.ResponseRecorder { return h.get(link) }) {
		if w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), whole) {
			t.Errorf("request %d of one grant: %d with %d bytes", i, w.Code, w.Body.Len())
		}
	}
	wantRequests(t, h.main, mark, requests, 0)
}

// TestR_BAS_025_AStoreThatLosesEveryObjectServesEveryRequest: with a store that has no bytes at any open, each request still ends with the
// document or the file, after at most three requests to the main installation. Unit tier, milliseconds; a file of 1 KiB.
func TestR_BAS_025_AStoreThatLosesEveryObjectServesEveryRequest(t *testing.T) {
	const callers = 8
	s := newSiteHarness(t, options{})
	file := payload(1 << 10)
	s.site.docs[keptDoc], s.site.artifacts[tgz] = keptBody, file
	grants := newHarness(t, options{})
	source := bytes.Repeat([]byte("quader xet "), 100)
	xetMain(grants.main, source)
	_, _, xorbBytes := xet.SynthXorbSpan(int64(len(source)), 0)
	xorb := func(i int) string { return xetBase() + "xorbs/" + sha(source) + "/0?" + grantOf(i) }
	for name, c := range map[string]struct {
		h    *harness
		path func(i int) string
		hdr  []string
		sum  string
		want []byte
	}{
		"a document": {s.harness, func(int) string { return keptDoc }, []string{"Authorization", bearer(s.full)}, sha([]byte(keptBody)), []byte(keptBody)},
		"a file":     {s.harness, func(int) string { return tgz }, []string{"Authorization", bearer(s.full)}, sha(file), file},
		"a xorb":     {grants, xorb, nil, sha(source), xorbOfFile(t, source, 0, 0, xorbBytes-1)},
	} {
		c.h.main.delay = 5 * time.Millisecond
		if w := c.h.get(c.path(callers), c.hdr...); w.Code != http.StatusOK {
			t.Fatalf("%s: %d", name, w.Code)
		}
		eventuallyTrue(t, 10*time.Second, "the entry of "+name, func() bool { _, ok := c.h.cache.object(c.sum); return ok })
		c.h.clock.advance(c.h.cfg.Bastion.Cache.ArtifactRevalidateAfter + time.Second)
		c.h.tick()
		c.h.cache.loseBytes(c.sum, true)
		mark := c.h.main.count()
		for i, w := range together(callers, func(i int) *httptest.ResponseRecorder { return c.h.get(c.path(i), c.hdr...) }) {
			if w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), c.want) {
				t.Errorf("%s, caller %d: %d with %d bytes, want %d", name, i, w.Code, w.Body.Len(), len(c.want))
			}
		}
		if n := c.h.main.count() - mark; n > 3*callers {
			t.Errorf("%s: %d requests to the main installation for %d callers", name, n, callers)
		}
	}
}

// behindAFetch has the caller lead and the caller waiter confirmed by the main installation for bytes the store has lost, the leader's
// fetch held until the waiter found them gone too, and runs meanwhile before that fetch is answered.
func behindAFetch(t *testing.T, h *harness, sum string, isWaiter func(mainclient.Forward) bool, lead, waiter func() *httptest.ResponseRecorder, meanwhile func()) (first, second *httptest.ResponseRecorder) {
	t.Helper()
	asked, fetching, answer, opened := make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{}, 8)
	var askedOnce, fetchingOnce sync.Once
	do := h.main.doFn
	h.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		switch {
		case f.Kind == mainclient.KindConditional && isWaiter(f):
			askedOnce.Do(func() { close(asked); <-fetching }) // the waiter has seen the entry; its confirmation comes after the leader's fetch began
		case f.Kind == mainclient.KindForward && !isWaiter(f):
			fetchingOnce.Do(func() { close(fetching); <-answer })
		}
		return do(f)
	}
	h.cache.fault.SetOnRead(func(key string) {
		if strings.HasSuffix(key, sum) {
			h.cache.deleteObject(sum)
			opened <- struct{}{}
		}
	})
	var wg sync.WaitGroup
	wg.Go(func() { second = waiter() })
	<-asked
	wg.Go(func() { first = lead() })
	<-opened
	<-fetching
	<-opened
	h.cache.fault.SetOnRead(nil)
	time.Sleep(20 * time.Millisecond) // the waiter joins the fetch
	meanwhile()
	close(answer)
	wg.Wait()
	return first, second
}

// TestR_BAS_025_AWaiterOfASharedFetchIsServedOnItsOwnPermission: a caller that waits for another caller's fetch of a kept file is served
// what its own request was answered. One whose filtered rendition was the kept document receives its own rendition of a newer one and no
// byte of the full reader's; one whose token was revoked while it waited is refused, a xorb's grant as well as a token. Unit tier,
// milliseconds; documents of bytes and a file of 1 KiB.
func TestR_BAS_025_AWaiterOfASharedFetchIsServedOnItsOwnPermission(t *testing.T) {
	const newer = `{"name":"sdk","private":true}`
	revoke := func(h *harness, id string) {
		h.feed.Record(iface.FeedEntry{ID: "r1", Kind: iface.FeedToken, Tokens: []string{id}}, h.clock.now())
	}
	document := func(t *testing.T, meanwhile func(s *siteHarness, tok string)) (first, second *httptest.ResponseRecorder) {
		s := newSiteHarness(t, options{})
		s.site.docs[keptDoc] = keptBody
		tok := newToken(t, "pat")
		s.site.addReader(tok, &reader{id: "same", read: iface.ReadPartial, sameDoc: true})
		if w := s.get(keptDoc, "Authorization", bearer(s.full)); w.Code != http.StatusOK {
			t.Fatalf("the document: %d %s", w.Code, w.Body)
		}
		s.clock.advance(s.cfg.Bastion.Cache.MetadataRevalidateAfter + time.Second)
		return behindAFetch(t, s.harness, sha([]byte(keptBody)), func(f mainclient.Forward) bool { return tokenOf(f.Request.Header) == tok },
			func() *httptest.ResponseRecorder { return s.get(keptDoc, "Authorization", bearer(s.full)) },
			func() *httptest.ResponseRecorder { return s.get(keptDoc, "Authorization", bearer(tok)) },
			func() { meanwhile(s, tok) })
	}
	t.Run("the same rendition", func(t *testing.T) {
		first, second := document(t, func(*siteHarness, string) {})
		if first.Body.String() != keptBody || second.Body.String() != keptBody {
			t.Errorf("the full reader: %q, the waiter: %q", first.Body, second.Body)
		}
	})
	t.Run("another rendition of a newer document", func(t *testing.T) {
		first, second := document(t, func(s *siteHarness, tok string) {
			s.site.addReader(tok, &reader{id: "same", read: iface.ReadPartial})
			s.site.mu.Lock()
			s.site.docs[keptDoc] = newer
			s.site.mu.Unlock()
			s.site.bump()
		})
		if first.Body.String() != newer || second.Code != http.StatusOK || second.Body.String() != "filtered:"+newer {
			t.Errorf("the full reader: %q, the waiter: %d %q", first.Body, second.Code, second.Body)
		}
	})
	t.Run("a revoked token", func(t *testing.T) {
		first, second := document(t, func(s *siteHarness, tok string) {
			s.site.mu.Lock()
			delete(s.site.readers, tok)
			s.site.mu.Unlock()
			revoke(s.harness, "same")
		})
		if first.Body.String() != keptBody || second.Code != http.StatusUnauthorized || strings.Contains(second.Body.String(), "sdk") {
			t.Errorf("the full reader: %q, the waiter: %d %q", first.Body, second.Code, second.Body)
		}
	})

	for _, c := range []struct {
		name           string
		revoked, ended bool
	}{{name: "a xorb's grant"}, {name: "a xorb's grant, revoked", revoked: true}, {name: "a xorb's grant that ended while it waited", ended: true}} {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t, options{})
			file := bytes.Repeat([]byte("quader xet "), 100)
			xetMain(h.main, file)
			source := h.main.doFn
			refused := false
			var mu sync.Mutex
			isWaiter := func(f mainclient.Forward) bool { return strings.Contains(f.Request.URL.RawQuery, "0b6f2c01") }
			h.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
				mu.Lock()
				defer mu.Unlock()
				r, err := source(f)
				if isWaiter(f) {
					invalid := marking(iface.ClassPass, "", xetRepo, iface.Subject{Kind: iface.SubjectInvalid})
					switch {
					case refused && c.ended:
						return resp(http.StatusForbidden, invalid, nil, `{"code":"invalid_grant"}`), nil
					case refused:
						return resp(http.StatusUnauthorized, invalid, nil, `{"code":"invalid_token"}`), nil
					}
					r.Marking.Subject = tokenSubject("waiter", nil)
				}
				return r, err
			}
			link := func(i int) string { return xetBase() + "xorbs/" + sha(file) + "/0?" + grantOf(i) }
			waiter := link(1)
			if c.ended {
				waiter = xetBase() + "xorbs/" + sha(file) + "/0?" + strings.Replace(grantQuery(epoch.Add(2*time.Second)), "0b6f2c1e", "0b6f2c01", 1)
			}
			_, _, xorbBytes := xet.SynthXorbSpan(int64(len(file)), 0)
			whole := xorbOfFile(t, file, 0, 0, xorbBytes-1)
			if w := h.get(link(2)); w.Code != http.StatusOK {
				t.Fatalf("the fill: %d", w.Code)
			}
			eventuallyTrue(t, 10*time.Second, "the fill's entry", func() bool { return h.cache.entryCount() == 1 })
			mark := h.main.count()
			first, second := behindAFetch(t, h, sha(file), isWaiter,
				func() *httptest.ResponseRecorder { return h.get(link(0)) }, func() *httptest.ResponseRecorder { return h.get(waiter) },
				func() {
					mu.Lock()
					refused = c.revoked || c.ended
					mu.Unlock()
					switch {
					case c.revoked:
						revoke(h, "waiter")
					case c.ended:
						h.clock.advance(3 * time.Second)
					}
				})
			if !bytes.Equal(first.Body.Bytes(), whole) {
				t.Errorf("the leader: %d, %d bytes", first.Code, first.Body.Len())
			}
			if c.ended {
				if second.Code != http.StatusForbidden || bytes.Contains(second.Body.Bytes(), []byte("quader xet")) {
					t.Errorf("the waiter: %d with %d bytes", second.Code, second.Body.Len())
				}
				wantRequests(t, h.main, mark, 3, 1) // the waiter's second conditional request is the one that is refused
				return
			}
			if c.revoked {
				if second.Code != http.StatusUnauthorized || bytes.Contains(second.Body.Bytes(), []byte("quader xet")) {
					t.Errorf("the waiter: %d with %d bytes", second.Code, second.Body.Len())
				}
				return
			}
			if !bytes.Equal(second.Body.Bytes(), whole) {
				t.Errorf("the waiter: %d, %d bytes", second.Code, second.Body.Len())
			}
			wantRequests(t, h.main, mark, 2, 1)
		})
	}
}
