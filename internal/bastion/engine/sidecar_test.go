package engine

import (
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
)

// TestR_STOR_010_AChecksumFileThroughABastionIsForwardedAndNeverKept: a checksum file of /files/ (storage.md R-STOR-010) is a read of
// the core's family, and the main installation answers it as a download without a content address: the Bastion forwards each read and
// keeps nothing (R-BAS-058, H-2820). In process, 40 bytes, milliseconds.
func TestR_STOR_010_AChecksumFileThroughABastionIsForwardedAndNeverKept(t *testing.T) {
	s := newSiteHarness(t, options{})
	const sum = "da39a3ee5e6b4b0d3255bfef95601890afd80709"
	const path = "/files/web/npm-all/tools/w.bin.sha1"
	inner := s.main.doFn
	s.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		if f.Request.URL.Path != path {
			return inner(f)
		}
		sub, _, _ := s.site.subject(tokenOf(f.Request.Header))
		hdr := http.Header{"Content-Type": {"text/plain; charset=utf-8"}, "Content-Length": {"40"}}
		return resp(http.StatusOK, marking(iface.ClassArtifact, iface.ReadFull, "web/npm-all", sub), hdr, sum), nil
	}
	for range 2 {
		w := s.get(path, "Authorization", bearer(s.full))
		if w.Code != http.StatusOK || w.Body.String() != sum || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/plain") {
			t.Fatalf("%d %q %q", w.Code, w.Header().Get("Content-Type"), w.Body.String())
		}
	}
	if s.main.count() != 2 || s.cache.objectCount() != 0 {
		t.Fatalf("requests %d, objects %d: a checksum file is forwarded each time and never kept", s.main.count(), s.cache.objectCount())
	}
}
