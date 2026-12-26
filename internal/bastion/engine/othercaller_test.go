package engine

import (
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
)

// TestR_BAS_020_AnAnswerForAnotherCallerIsNotKept: a marking that names a token on a request the Bastion sent without a credential,
// or the anonymous caller on a request with a token, teaches nothing about the caller of the request: no shape, no URL answer, no
// copy of a filtered document and no credential answer is kept, and the caller's next read is decided on its own rights.
// Milliseconds, bodies of a few bytes.
func TestR_BAS_020_AnAnswerForAnotherCallerIsNotKept(t *testing.T) {
	const tarball = "/api/npm/web/npm-all/lodash/-/lodash-4.17.21.tgz"
	for name, c := range map[string]struct {
		token  func(s *siteHarness) string // the credential of the request, "" for none
		marked func(s *siteHarness) string // the credential the main installation read
		path   string
		denied int
	}{
		"an artifact for a token, asked without a credential": {
			func(*siteHarness) string { return "" }, func(s *siteHarness) string { return s.full }, tarball, http.StatusNotFound,
		},
		"a filtered document for a token, asked without a credential": {
			func(*siteHarness) string { return "" }, func(s *siteHarness) string { return s.part }, doc, http.StatusNotFound,
		},
		"an artifact for the anonymous caller, asked with a token": {
			func(s *siteHarness) string { return s.none }, func(*siteHarness) string { return "" }, tarball, http.StatusNotFound,
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSiteHarness(t, options{})
			s.site.artifacts[tarball], s.site.docs[doc] = []byte("tarball"), "document"
			tok := c.token(s)
			if tok == "" {
				s.site.addReader("", &reader{id: "anon", read: iface.ReadNone})
			}
			var hdr []string
			key := anonymousKey
			if tok != "" {
				hdr, key = []string{"Authorization", bearer(tok)}, credentialKey(tok)
			}
			// Something between the two reads the credential otherwise, for this one request.
			s.main.mu.Lock()
			s.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
				f.Request.Header.Del("Authorization")
				if as := c.marked(s); as != "" {
					f.Request.Header.Set("Authorization", bearer(as))
				}
				return s.site.doFn(f)
			}
			s.main.mu.Unlock()
			if w := s.get(c.path, hdr...); w.Code != http.StatusOK {
				t.Fatalf("the first read: %d %s", w.Code, w.Body)
			}
			s.main.mu.Lock()
			s.main.doFn = s.site.doFn
			s.main.mu.Unlock()
			if v := s.e.answers.shape(t.Context(), key, "web/npm-all"); v != nil && v.Read != iface.ReadNone {
				t.Errorf("the caller's shape is kept as %q", v.Read)
			}
			for _, cacheKey := range []string{c.path, c.path + "\x00accept="} {
				if v := s.e.answers.url(t.Context(), key, cacheKey); v != nil {
					t.Errorf("a URL answer is kept: %+v", v)
				}
			}
			if n := s.e.priv.len(); n != 0 {
				t.Errorf("%d copies of a filtered document are kept", n)
			}
			if w := s.get(c.path, hdr...); w.Code != c.denied {
				t.Errorf("the next read of a caller without rights: %d %s, want %d", w.Code, w.Body, c.denied)
			}
			for _, e := range s.dl.list() {
				if e.TokenID == "full" || e.TokenID == "part" {
					t.Errorf("a download is reported for the token %s", e.TokenID)
				}
			}
		})
	}
}
