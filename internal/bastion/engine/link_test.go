package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/answers"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
	"github.com/guided-traffic/quader/internal/errs"
)

// linkRepo is the repository of the links' file in these tests: a private generic repository the Bastion distributes.
const linkRepo = "web/generic-private"

// linkCreator is the principal ID of the person who created every link of these tests.
const linkCreator = "0193a7c4-5e21-7c3a-9b1e-2f4d6a8c0e99"

// linkSite is the main installation's link route as a double (storage.md R-STOR-113, R-BAS-139): a link opens one file, answered with
// the marking of the link route; every refusal is the route's one 404 with the subject invalid.
type linkSite struct {
	mu    sync.Mutex
	files map[string]linkFile // by link
}

type linkFile struct {
	id, name, body string
	revoked        bool
}

// mainRefusal is the main installation's refusal of the link route as a Bastion's forward receives it: rendered by errs for a
// forward (no request ID, the type about:blank), the instance /files/-/ and the route's headers.
func mainRefusal() (http.Header, string) {
	r := httptest.NewRequest(http.MethodGet, "https://quader.example.com/files/-/", nil)
	r = r.WithContext(errs.WithBastionForward(r.Context()))
	w := httptest.NewRecorder()
	linkHeaders(w.Header())
	errs.Write(w, r, errs.E(errs.NotFound, errs.CodeNotFound, errs.DetailNotFound), "", nil)
	return w.Header(), w.Body.String()
}

func (s *linkSite) install(m *fakeMain) {
	m.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		secret, name, _ := linkParts(f.Request.URL.EscapedPath())
		s.mu.Lock()
		file, ok := s.files[secret]
		s.mu.Unlock()
		if !ok || file.revoked || file.name != name {
			h, body := mainRefusal()
			return resp(http.StatusNotFound, iface.Marking{Class: iface.ClassPass, Subject: iface.Subject{Kind: iface.SubjectInvalid}, Interface: iface.InterfaceVersion}, h, body), nil
		}
		sub := iface.Subject{Kind: iface.SubjectLink, TokenID: file.id, PrincipalID: linkCreator}
		mk := iface.Marking{Class: iface.ClassArtifact, Repository: linkRepo, Read: iface.ReadPartial, Subject: sub, Interface: iface.InterfaceVersion, Counted: true}
		h := http.Header{}
		linkHeaders(h)
		h.Set("Etag", `"`+sha([]byte(file.body))+`"`)
		h.Set("Content-Type", "application/octet-stream")
		h.Set("Content-Disposition", `attachment; filename="`+file.name+`"`)
		if f.IfNoneMatch == h.Get("Etag") {
			return resp(http.StatusNotModified, mk, h, ""), nil
		}
		return resp(http.StatusOK, mk, h, file.body), nil
	}
}

func newLinkHarness(t *testing.T) (*harness, *linkSite) {
	t.Helper()
	site := &linkSite{files: map[string]linkFile{}}
	m := &fakeMain{}
	site.install(m)
	return newHarness(t, options{main: m}), site
}

func (s *linkSite) add(t *testing.T, id, name, body string) string {
	t.Helper()
	secret := newToken(t, "lnk")
	s.mu.Lock()
	s.files[secret] = linkFile{id: id, name: name, body: body}
	s.mu.Unlock()
	return secret
}

func (s *linkSite) revoke(secret string) {
	s.mu.Lock()
	f := s.files[secret]
	f.revoked = true
	s.files[secret] = f
	s.mu.Unlock()
}

// revokeInFeed makes the feed answer the token entry of a revoked link (storage.md R-STOR-112: file.link.revoked maps to a token
// entry of the link's ID) and lets the link poll it.
func revokeInFeed(h *harness, linkID string) {
	h.main.mu.Lock()
	h.main.feedAns = iface.FeedAnswer{
		Entries: []iface.FeedEntry{{ID: "r-" + linkID, At: h.clock.now(), Kind: iface.FeedToken, Tokens: []string{linkID}}},
		Cursor:  iface.Cursor{At: epoch, ID: "r-" + linkID}.String(),
	}
	h.main.mu.Unlock()
	h.clock.advance(time.Second)
	h.tick()
}

// assertLinkHeaders checks the headers every answer of the link route carries, and that none is a challenge.
func assertLinkHeaders(t *testing.T, what string, w *httptest.ResponseRecorder) {
	t.Helper()
	h := w.Header()
	if h.Get("Cache-Control") != "private, no-store" || h.Get("Referrer-Policy") != "no-referrer" || h.Get("X-Robots-Tag") != "noindex" {
		t.Errorf("%s: the link route's headers are missing: %v", what, h)
	}
	if h.Get("Www-Authenticate") != "" {
		t.Errorf("%s: a challenge: %q", what, h.Get("Www-Authenticate"))
	}
}

// assertTheRefusal checks that an answer is the main installation's one refusal of the link route, body and headers, and that it
// names no link.
func assertTheRefusal(t *testing.T, what string, w *httptest.ResponseRecorder, secret string) {
	t.Helper()
	want, body := mainRefusal()
	if w.Code != http.StatusNotFound || w.Body.String() != body {
		t.Fatalf("%s: %d %s, want the route's 404 %s", what, w.Code, w.Body, body)
	}
	for _, k := range []string{"Content-Type", "X-Content-Type-Options", "Cache-Control", "Referrer-Policy", "X-Robots-Tag"} {
		if w.Header().Get(k) != want.Get(k) {
			t.Errorf("%s: %s is %q, the main installation's is %q", what, k, w.Header().Get(k), want.Get(k))
		}
	}
	assertLinkHeaders(t, what, w)
	if secret != "" && strings.Contains(w.Body.String(), secret) {
		t.Errorf("%s: the answer echoes the link", what)
	}
}

// TestR_BAS_139_ALinkIsServedAndKeptLikeAToken: a link through a Bastion is a credential in the path, handled as a token is. A
// malformed link is refused without a request; a well-formed one is forwarded with its path, kept under its SHA-256 and
// served from the cache without a request; nothing the Bastion keeps names the link; another link and a caller of the repository's
// own address never reach its entry; a token entry of the feed drops it and the main installation's refusal is then kept and counted;
// a download from the cache is reported by the link's ID, without the link.
func TestR_BAS_139_ALinkIsServedAndKeptLikeAToken(t *testing.T) {
	h, site := newLinkHarness(t)
	secret := site.add(t, "0193a7c4-5e21-7c3a-9b1e-2f4d6a8c0e12", "x.msi", "the file")
	path := "/files/-/" + secret + "/x.msi"

	t.Run("a malformed link is refused without a request", func(t *testing.T) {
		flipped := secret[:20] + map[bool]string{true: "a", false: "b"}[secret[20] != 'a'] + secret[21:]
		before := h.guard.failedCount()
		for _, p := range []string{"/files/-/" + flipped + "/x.msi", "/files/-/" + secret, "/files/-/" + secret + "/", "/files/-/" + secret + "/a/b", "/files/-/x/x.msi"} {
			w := h.get(p, "Authorization", "Bearer "+newToken(t, "pat"))
			assertTheRefusal(t, p, w, flipped)
		}
		if h.main.count() != 0 {
			t.Fatalf("a malformed link reached the main installation: %d requests", h.main.count())
		}
		if got := h.guard.failedCount() - before; got != 0 {
			t.Fatalf("%d failed authentications counted for links that were never sent (R-BAS-036)", got)
		}
	})
	t.Run("a link in Authorization is no credential", func(t *testing.T) {
		w := h.get("/files/web/generic-private/x.msi", "Authorization", bearer(secret))
		if w.Code != http.StatusUnauthorized || h.main.count() != 0 {
			t.Fatalf("%d, %d requests", w.Code, h.main.count())
		}
	})
	t.Run("forwarded once, then served from the cache", func(t *testing.T) {
		// The repository is private: the anonymous caller's shape on it is none, and the main installation admits no anonymous read
		// through this Bastion. Neither refuses a link, which is a credential and not the anonymous caller (R-BAS-139).
		h.setAnonymous(false)
		h.e.answers.put(context.Background(), answers.Shape, shapeKey(anonymousKey, linkRepo),
			&answerVal{Answer: answerBase(answers.Shape, h.clock.now(), iface.Subject{Kind: iface.SubjectAnonymous}, linkRepo), Read: iface.ReadNone, Status: 404})
		if w := h.get("/files/web/generic-private/x.msi"); w.Code != http.StatusUnauthorized || h.main.count() != 0 {
			t.Fatalf("the anonymous caller: %d", w.Code)
		}
		w := h.get(path)
		if w.Code != http.StatusOK || w.Body.String() != "the file" {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		assertLinkHeaders(t, "the first answer", w)
		reqs := h.main.requests()
		if len(reqs) != 1 || reqs[0].Target != path || reqs[0].Header.Get("Authorization") != "" {
			t.Fatalf("the forward: %+v", reqs)
		}
		w = h.get(path, "Authorization", "Bearer "+newToken(t, "pat"))
		if w.Code != http.StatusOK || w.Body.String() != "the file" || h.main.count() != 1 {
			t.Fatalf("the second read: %d %s, %d requests", w.Code, w.Body, h.main.count())
		}
		assertLinkHeaders(t, "a hit", w)
		evs := h.dl.list()
		if len(evs) != 1 || evs[0].LinkID != "0193a7c4-5e21-7c3a-9b1e-2f4d6a8c0e12" || evs[0].TokenID != "" || evs[0].PrincipalID != "" || evs[0].Path != "/files/-/x.msi" ||
			evs[0].Repository != linkRepo {
			t.Fatalf("the download event: %+v", evs)
		}
	})
	t.Run("nothing kept names the link", func(t *testing.T) {
		assertNothingKeptNames(t, h, secret)
	})
	t.Run("no other caller reaches the entry", func(t *testing.T) {
		before := h.main.count()
		other := site.add(t, "0193a7c4-5e21-7c3a-9b1e-2f4d6a8c0e13", "x.msi", "the file")
		if w := h.get("/files/-/" + other + "/x.msi"); w.Code != http.StatusOK {
			t.Fatalf("another link: %d", w.Code)
		}
		if h.main.count() != before+1 {
			t.Fatal("another link was served from the first link's entry")
		}
		h.main.doFn = func(mainclient.Forward) (*mainclient.Response, error) {
			return resp(http.StatusNotFound, marking(iface.ClassPass, iface.ReadNone, linkRepo, tokenSubject("other", nil)), nil, "{}"), nil
		}
		if w := h.get("/files/web/generic-private/x.msi", "Authorization", bearer(newToken(t, "pat"))); w.Code != http.StatusNotFound || h.main.count() != before+2 {
			t.Fatalf("the repository's own address: %d, %d requests", w.Code, h.main.count()-before)
		}
		site.install(h.main)
	})
	t.Run("a token entry drops it, and the refusal is kept", func(t *testing.T) {
		site.revoke(secret)
		revokeInFeed(h, "0193a7c4-5e21-7c3a-9b1e-2f4d6a8c0e12")
		before, failed := h.main.count(), h.guard.failedCount()
		assertTheRefusal(t, "after the revocation", h.get(path), secret)
		if h.main.count() != before+1 {
			t.Fatal("the revoked link was served from the cache")
		}
		assertTheRefusal(t, "within the answer period", h.get(path), secret)
		// The main installation's refusal counted once, as a token's (R-BAS-036); the kept one costs nothing more.
		if h.main.count() != before+1 || h.guard.failedCount() != failed+1 {
			t.Fatalf("the kept refusal: %d requests, %d failed", h.main.count()-before, h.guard.failedCount()-failed)
		}
	})
	t.Run("a link is only read", func(t *testing.T) {
		w := h.do(http.MethodPut, path, strings.NewReader("x"))
		if w.Code != http.StatusMethodNotAllowed || strings.Contains(w.Body.String(), secret) {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		assertLinkHeaders(t, "a PUT", w)
	})
}

// TestR_BAS_139_ASecondReadOfALinkFollowsItsRunningFill: a link names its repository only in the main installation's marking, so a
// second read of the same link, sent while the first one's fill runs, is served from the fill on the link's own kept answer, without
// a request. Once a token entry of the feed dropped that answer, the second read is the conditional request, and a revoked link is
// the route's 404. Over the double of the main installation, the fill's body held; payload 4 KiB.
func TestR_BAS_139_ASecondReadOfALinkFollowsItsRunningFill(t *testing.T) {
	for name, revoked := range map[string]bool{"a link whose answer is kept": false, "a link revoked while its fill runs": true} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) { secondReadOfALink(t, revoked) })
		})
	}
}

func secondReadOfALink(t *testing.T, revoked bool) {
	h, site := newLinkHarness(t)
	file := payload(4 << 10)
	secret := site.add(t, "l-1", "report.bin", string(file))
	path := "/files/-/" + secret + "/report.bin"
	body := newGatedBody(file, 1<<10)
	answer := h.main.doFn
	h.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		r, err := answer(f)
		if err == nil && r.Status == http.StatusOK {
			r.Body = body
		}
		return r, err
	}
	first, firstDone := serveAsync(h, path)
	synctest.Wait()
	if revoked {
		site.revoke(secret)
		revokeInFeed(h, "l-1")
	}
	w, second := serveAsync(h, path)
	synctest.Wait()
	reqs := h.main.requests()
	close(body.gate)
	if waitDone(t, firstDone) || waitDone(t, second) {
		t.Fatal("a read of the link was cut")
	}
	if status, got := first.got(); status != http.StatusOK || !bytes.Equal(got, file) {
		t.Fatalf("the first read: %d with %d bytes", status, len(got))
	}
	status, got := w.got()
	if !revoked {
		if status != http.StatusOK || !bytes.Equal(got, file) || h.main.count() != 1 {
			t.Fatalf("the second read: %d with %d bytes, %d requests to the main installation, want 1", status, len(got), h.main.count())
		}
		return
	}
	if _, refusal := mainRefusal(); status != http.StatusNotFound || string(got) != refusal {
		t.Errorf("the second read of a revoked link: %d %s, want the route's 404", status, got)
	}
	if len(reqs) != 2 || reqs[1].Kind != mainclient.KindConditional || reqs[1].INM != `"`+sha(file)+`"` {
		t.Errorf("the main installation received %+v, want the conditional request with the fill's validator", reqs)
	}
}

// TestR_BAS_139_AKeptLinkIsServedWhileTheMainInstallationIsUnreachable: a link whose answer the Bastion holds is served while the main
// installation is unreachable, as a token's answer would be (R-BAS-027), and not after a token entry of the feed named it; a link it
// holds no answer for answers 503 as what it is.
func TestR_BAS_139_AKeptLinkIsServedWhileTheMainInstallationIsUnreachable(t *testing.T) {
	h, site := newLinkHarness(t)
	kept := site.add(t, "0193a7c4-5e21-7c3a-9b1e-2f4d6a8c0e21", "a.bin", "kept")
	unknown := site.add(t, "0193a7c4-5e21-7c3a-9b1e-2f4d6a8c0e22", "b.bin", "never fetched")
	if w := h.get("/files/-/" + kept + "/a.bin"); w.Code != http.StatusOK {
		t.Fatalf("warm: %d", w.Code)
	}
	h.setUnreachable(true)
	h.clock.advance(12 * time.Minute) // past the answer period and the revalidation, within the grace period
	before := h.main.count()
	if w := h.get("/files/-/" + kept + "/a.bin"); w.Code != http.StatusOK || w.Body.String() != "kept" {
		t.Fatalf("a kept link while unreachable: %d %s", w.Code, w.Body)
	}
	w := h.get("/files/-/" + unknown + "/b.bin")
	if w.Code != http.StatusServiceUnavailable || strings.Contains(w.Body.String(), unknown) || h.main.count() != before {
		t.Fatalf("a link without an answer while unreachable: %d %s", w.Code, w.Body)
	}
	assertLinkHeaders(t, "the 503", w)
	h.setUnreachable(false)
	revokeInFeed(h, "0193a7c4-5e21-7c3a-9b1e-2f4d6a8c0e21")
	h.setUnreachable(true)
	if w := h.get("/files/-/" + kept + "/a.bin"); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("a revoked link while unreachable: %d %s", w.Code, w.Body)
	}
}

// TestR_BAS_139_TheRefusalIsTheMainInstallationsBytes: the Bastion's own refusal of a link and the main installation's refusal it
// passes on are the same bytes and headers (Q-STOR-537), so a caller cannot tell where a link was refused.
func TestR_BAS_139_TheRefusalIsTheMainInstallationsBytes(t *testing.T) {
	h, site := newLinkHarness(t)
	gone := site.add(t, "0193a7c4-5e21-7c3a-9b1e-2f4d6a8c0e31", "c.bin", "x")
	site.revoke(gone)
	local := h.get("/files/-/qdr_lnk_" + strings.Repeat("0", 49) + "/c.bin")
	passed := h.get("/files/-/" + gone + "/c.bin")
	if h.main.count() != 1 {
		t.Fatalf("%d requests, want the one forward of the well-formed link", h.main.count())
	}
	assertTheRefusal(t, "the Bastion's own", local, "")
	assertTheRefusal(t, "the main installation's", passed, gone)
	var p map[string]any
	if err := json.Unmarshal(local.Body.Bytes(), &p); err != nil || p["instance"] != "/files/-/" || p["requestId"] != nil {
		t.Fatalf("the body: %s", local.Body)
	}
}

// TestR_BAS_139_AnEntryThatEndsItsCreatorsAccessDropsAKeptLinkAnswer: what a Bastion learns of a link's creator who lost access. A
// principal entry of the creator, which a disabled or deleted user, a member removed from a group and a role unbound from a user raise,
// and a grants entry, which a changed or deleted policy, a removed or re-roled project member, a deleted group, a disabled or deleted
// repository and a lowered level raise, drop the link's kept answer, so the next request asks the main installation, which decides the
// creator again; while it is unreachable the link is not served from the cache. A principal entry of another person leaves it.
func TestR_BAS_139_AnEntryThatEndsItsCreatorsAccessDropsAKeptLinkAnswer(t *testing.T) {
	h, site := newLinkHarness(t)
	secret := site.add(t, "0193a7c4-5e21-7c3a-9b1e-2f4d6a8c0e41", "d.bin", "kept")
	path := "/files/-/" + secret + "/d.bin"
	feed := func(e iface.FeedEntry) {
		h.main.mu.Lock()
		e.At = h.clock.now()
		h.main.feedAns = iface.FeedAnswer{Entries: []iface.FeedEntry{e}, Cursor: iface.Cursor{At: epoch, ID: e.ID}.String()}
		h.main.mu.Unlock()
		h.clock.advance(time.Second)
		h.tick()
	}
	forwards := func(what string) int {
		t.Helper()
		before := h.main.count()
		if w := h.get(path); w.Code != http.StatusOK || w.Body.String() != "kept" {
			t.Fatalf("%s: %d %s", what, w.Code, w.Body)
		}
		return h.main.count() - before
	}
	if n := forwards("the first read"); n != 1 {
		t.Fatalf("the first read: %d forwards", n)
	}
	feed(iface.FeedEntry{ID: "p-1", Kind: iface.FeedPrincipal, Principals: []string{"0193a7c4-5e21-7c3a-9b1e-2f4d6a8c0e98"}})
	if n := forwards("after a principal entry of another person"); n != 0 {
		t.Fatalf("a principal entry of another person dropped the link's answer: %d forwards", n)
	}
	feed(iface.FeedEntry{ID: "p-2", Kind: iface.FeedPrincipal, Principals: []string{linkCreator}})
	h.setUnreachable(true)
	if w := h.get(path); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("after a principal entry of the creator, the main installation unreachable: %d %s", w.Code, w.Body)
	}
	h.setUnreachable(false)
	if n := forwards("after a principal entry of the creator"); n != 1 {
		t.Fatalf("a principal entry of the creator left the link's answer: %d forwards", n)
	}
	// The answer obtained now lies within 15 s of the entry, which still matches it (rule 3 of R-BAS-020).
	h.clock.advance(time.Minute)
	if n := forwards("a minute later"); n != 1 {
		t.Fatalf("a minute later: %d forwards", n)
	}
	if n := forwards("a kept answer"); n != 0 {
		t.Fatalf("the answer obtained after the entry was not kept: %d forwards", n)
	}
	feed(iface.FeedEntry{ID: "g-1", Kind: iface.FeedGrants})
	if n := forwards("after a grants entry"); n != 1 {
		t.Fatalf("a grants entry left the link's answer: %d forwards", n)
	}
}
