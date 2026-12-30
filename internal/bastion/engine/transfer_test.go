package engine

import (
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/budget"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
)

// A stored file that a document's route answers (R-BAS-013, R-BAS-023, R-BAS-096, Q-BAS-106140): who may have it and for how long is a
// document's rule, what its bytes cost its caller an artifact's.

// movingFile is what the main installation's double answers for a name of such a file: one body under its content address, marked
// with the class, the shape and whether it is a transfer. A test changes it between requests.
type movingFile struct {
	class    iface.Class
	read     iface.Read
	transfer bool
	body     string
}

// answer is the double's answer to every forward, as a caller sub: 304 to the body's own validator, 200 with a count otherwise.
func (m *movingFile) answer(sub iface.Subject) func(mainclient.Forward) (*mainclient.Response, error) {
	return func(f mainclient.Forward) (*mainclient.Response, error) {
		mk := marking(m.class, m.read, "web/npm-all", sub)
		mk.Transfer = m.transfer
		etag := `"` + sha([]byte(m.body)) + `"`
		hdr := http.Header{"Etag": {etag}, "Content-Type": {"application/octet-stream"}}
		if f.IfNoneMatch == etag {
			return resp(http.StatusNotModified, mk, hdr, ""), nil
		}
		mk.Counted = f.Request.Method == http.MethodGet
		return resp(http.StatusOK, mk, hdr, m.body), nil
	}
}

// TestR_BAS_096_EveryRoadOfAStoredFileOnADocumentsRouteIsAdmitted: wherever the bytes of such a file come from, they are checked before
// the first one: a kept entry, spooled or from memory, a copy of the caller's own, another caller's entry after the main installation's
// 304, by a range, while the main installation is away, against the cached bytes of the hour; an answer that is read from the main
// installation, kept or passed through, against the uncached ones. Every 304 says anew whether what is kept is a transfer, and a document
// that is none passes every byte figure. Unit tier, milliseconds a road; a file of 64 bytes.
func TestR_BAS_096_EveryRoadOfAStoredFileOnADocumentsRouteIsAdmitted(t *testing.T) {
	const cached, uncached = budget.FigureCachedBytesPerHour, budget.FigureUncachedBytesPerHour
	next := npmDoc + "2"
	shared := movingFile{class: iface.ClassShared, read: iface.ReadFull, transfer: true}
	private := movingFile{class: iface.ClassPrivate, read: iface.ReadPartial, transfer: true}
	type step struct {
		path   string
		before func(*siteHarness, *movingFile) // what changes before the read
		want   int
	}
	small := func(s *siteHarness, _ *movingFile) { s.e.docMemory = 16 }
	mark := func(on bool) func(*siteHarness, *movingFile) {
		return func(s *siteHarness, m *movingFile) {
			m.transfer = on
			s.clock.advance(s.cfg.Bastion.Cache.MetadataRevalidateAfter + time.Second)
		}
	}
	revalidated := []step{
		{npmDoc, func(_ *siteHarness, m *movingFile) { m.transfer = false }, 200},
		{npmDoc, nil, 200},
		{npmDoc, nil, 200},
		{npmDoc, nil, 200}, // past the figure: a document
		{npmDoc, mark(true), 429},
		{npmDoc, nil, 429},
		{npmDoc, mark(false), 200},
		{npmDoc, nil, 200},
	}
	hits := []step{{npmDoc, nil, 200}, {npmDoc, nil, 200}, {npmDoc, nil, 200}, {npmDoc, nil, 429}}
	misses := []step{{npmDoc, nil, 200}, {next, nil, 429}}
	for _, c := range []struct {
		name   string
		file   movingFile
		token  bool // the caller has a token of its own
		figure string
		limit  int64
		rng    string
		steps  []step
	}{
		{"the anonymous caller's copy", private, false, cached, 100, "", hits},
		{"a token's copy after its 304", private, true, cached, 100, "", hits},
		{"an entry above the memory bound", shared, false, cached, 100, "", append([]step{{npmDoc, small, 200}}, hits[1:]...)},
		{"another caller's entry after a 304", private, true, cached, 100, "", []step{
			{npmDoc, func(s *siteHarness, m *movingFile) {
				full := *m
				full.class, full.read = iface.ClassShared, iface.ReadFull
				own := s.main.doFn
				s.main.doFn = full.answer(tokenSubject("full", nil))
				s.get(npmDoc, "Authorization", bearer(s.full))
				s.main.doFn = own
			}, 200},
			{npmDoc, nil, 200},
			{npmDoc, nil, 429},
		}},
		{"a copy that became every reader's", private, true, cached, 1, "", []step{
			{npmDoc, nil, 200},
			{npmDoc, nil, 200},
			{npmDoc, func(_ *siteHarness, m *movingFile) { m.class, m.read = iface.ClassShared, iface.ReadFull }, 429},
		}},
		{"a range", shared, false, cached, 60, "bytes=8-39", []step{{npmDoc, nil, 206}, {npmDoc, nil, 206}, {npmDoc, nil, 206}, {npmDoc, nil, 429}}},
		{"an entry while the main installation is away", shared, false, cached, 1, "", []step{
			{npmDoc, nil, 200},
			{npmDoc, func(s *siteHarness, _ *movingFile) { s.setUnreachable(true) }, 200},
			{npmDoc, nil, 429},
		}},
		{"an entry whose mark comes and goes with a 304", shared, false, cached, 100, "", revalidated},
		{"a copy whose mark comes and goes with a 304", private, false, cached, 100, "", revalidated},
		{"an entry a 304 calls an artifact", movingFile{class: iface.ClassShared, read: iface.ReadFull}, false, cached, 100, "", []step{
			{npmDoc, nil, 200},
			{npmDoc, func(s *siteHarness, m *movingFile) {
				m.class = iface.ClassArtifact
				s.clock.advance(s.cfg.Bastion.Cache.MetadataRevalidateAfter + time.Second)
			}, 200},
			{npmDoc, nil, 200},
			{npmDoc, nil, 429},
		}},
		{"a miss every reader shares", shared, false, uncached, 1, "", misses},
		{"a miss every reader shares, above the memory bound", shared, false, uncached, 1, "", []step{{npmDoc, small, 200}, {next, nil, 429}}},
		{"a miss of the caller's own", private, true, uncached, 1, "", misses},
		{"a miss of the caller's own, above the memory bound", private, true, uncached, 1, "", []step{{npmDoc, small, 200}, {next, nil, 429}}},
		{"an answer nobody keeps", movingFile{class: iface.ClassPass, read: iface.ReadFull, transfer: true}, false, uncached, 1, "", misses},
		{"a miss of a document", movingFile{class: iface.ClassShared, read: iface.ReadFull}, false, uncached, 1, "", []step{{npmDoc, nil, 200}, {next, nil, 200}}},
	} {
		t.Run("R-BAS-096 "+c.name, func(t *testing.T) {
			figures, code := iface.Figures{CachedBytesPerHour: &c.limit}, budget.CodeDownloadLimitReached
			if c.figure == uncached {
				figures, code = iface.Figures{UncachedBytesPerHour: &c.limit}, budget.CodeUpstreamLimitReached
			}
			s, _ := budgetSite(t, figures, iface.ModeEnforce)
			m, hdr, sub := c.file, []string{"Range", c.rng}, iface.Subject{Kind: iface.SubjectAnonymous}
			m.body = string(payload(64))
			if c.token {
				hdr, sub = append(hdr, "Authorization", bearer(s.part)), tokenSubject("part", nil)
			}
			s.main.doFn = m.answer(sub)
			for i, st := range c.steps {
				if st.before != nil {
					st.before(s, &m)
				}
				w := s.get(st.path, hdr...)
				s.e.wg.Wait()
				switch {
				case w.Code != st.want:
					t.Fatalf("read %d: %d %s, want %d", i+1, w.Code, w.Body, st.want)
				case st.want == http.StatusTooManyRequests && problemCode(w) != code:
					t.Fatalf("read %d is refused with %q, want %s", i+1, problemCode(w), code)
				case st.want == http.StatusOK && w.Body.String() != m.body, st.want == http.StatusPartialContent && w.Body.String() != m.body[8:40]:
					t.Fatalf("read %d: %d bytes, want the file's", i+1, w.Body.Len())
				}
			}
			for _, r := range s.main.requests() {
				if h := mainclient.ForwardedHeader(r.Header, false); h.Get("Range") != "" {
					t.Fatalf("the caller's range went to the main installation: %+v", r)
				}
			}
		})
	}
}

// TestR_BAS_023_AMarkedFileStaysEachCallersOwnRendition: a name whose file depends on who asks stays a document in who is served what
// is kept: a partial reader gets the build it may read before and after a full reader's newer one was kept, although both answers are
// transfers. Unit tier, milliseconds; two bodies of a few bytes.
func TestR_BAS_023_AMarkedFileStaysEachCallersOwnRendition(t *testing.T) {
	s := newSiteHarness(t, options{})
	older := &movingFile{class: iface.ClassPrivate, read: iface.ReadPartial, transfer: true, body: "the build this caller may read"}
	newer := &movingFile{class: iface.ClassShared, read: iface.ReadFull, transfer: true, body: "the newest build"}
	s.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		if tokenOf(f.Request.Header) == s.part {
			return older.answer(tokenSubject("part", nil))(f)
		}
		return newer.answer(tokenSubject("full", nil))(f)
	}
	for i, c := range []struct{ tok, want string }{{s.part, older.body}, {s.full, newer.body}, {s.part, older.body}, {s.full, newer.body}} {
		if w := s.get(npmDoc, "Authorization", bearer(c.tok)); w.Code != http.StatusOK || w.Body.String() != c.want {
			t.Fatalf("read %d: %d %q, want %q", i+1, w.Code, w.Body, c.want)
		}
	}
}

// TestR_BAS_021_AHeadOfAMarkedFileSendsNoGet: the HEAD of a stored file on a document's route is passed on and keeps nothing, since a GET
// of it would be a download; what a GET kept answers a HEAD, and is revalidated for one by a conditional HEAD. For an entry and for a
// token's copy. Unit tier, milliseconds; a body of a few bytes.
func TestR_BAS_021_AHeadOfAMarkedFileSendsNoGet(t *testing.T) {
	for _, c := range []struct {
		name  string
		file  movingFile
		tok   func(*siteHarness) string
		sub   iface.Subject
		fresh int // requests of a HEAD while what is kept is fresh
	}{
		{"an entry", movingFile{class: iface.ClassShared, read: iface.ReadFull, transfer: true, body: "a build"}, func(s *siteHarness) string { return s.full }, tokenSubject("full", nil), 0},
		{"a copy", movingFile{class: iface.ClassPrivate, read: iface.ReadPartial, transfer: true, body: "a build"}, func(s *siteHarness) string { return s.part }, tokenSubject("part", nil), 1},
	} {
		t.Run("R-BAS-021 "+c.name, func(t *testing.T) {
			s := newSiteHarness(t, options{})
			s.main.doFn = c.file.answer(c.sub)
			auth, etag := []string{"Authorization", bearer(c.tok(s))}, `"`+sha([]byte(c.file.body))+`"`
			head := func(what string, want int) {
				t.Helper()
				for _, r := range costOf(t, s.harness, what, want, func() { headOK(t, s.harness, npmDoc, etag, c.file.body, auth...) }) {
					if r.Method != http.MethodHead || r.ForHead {
						t.Errorf("%s sent %s, for a HEAD %v; want the HEAD alone", what, r.Method, r.ForHead)
					}
				}
			}
			head("a cold HEAD", 1)
			head("the next one", 1)
			if s.cache.entryCount() != 0 {
				t.Fatal("a HEAD kept the file")
			}
			if w := s.get(npmDoc, auth...); w.Code != http.StatusOK {
				t.Fatalf("GET: %d", w.Code)
			}
			head("a HEAD of what the GET kept", c.fresh)
			s.clock.advance(s.cfg.Bastion.Cache.MetadataRevalidateAfter + time.Second)
			head("a HEAD after the period", 1)
			head("a HEAD after the 304", c.fresh)
		})
	}
}
