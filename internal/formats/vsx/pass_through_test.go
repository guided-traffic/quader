package vsx

import (
	"bytes"
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
)

// unlistedManifest is the kit's upstream whose one version names no manifest among its files.
func unlistedManifest() *formattest.MemRemote {
	up := kitRemote(kitKept)
	s := kitSpec(kitKept, "")
	o := vsxtest.Object(kitUpstream, s, signer(s), kitPublished)
	delete(o["files"].(map[string]any), "manifest")
	e := extension{ns: kitNamespace, name: kitName}
	up.Docs[e.document()], up.Docs[e.page(0)] = vsxtest.Document(o), vsxtest.Page(0, 1, o)
	if l, ok := parseStored(s.VSIXPath()); ok {
		delete(up.Docs, l.as(fileManifest).stored())
	}
	return up
}

// TestR_VSX_008_ARemoteWithoutACopyReadsNoMemberOfAVSIX: on a remote with cache.storeArtifacts false a web resource, a file below unpkg/
// and the manifest of a version whose upstream lists none answer 404 and the engine is asked for no artifact; a .vsix stored before
// serves all three, and one whose object is lost is not fetched for them (R-REPO-044). The .vsix itself is passed through, and one whose
// bytes its .sha256 does not name is 502; nothing is stored. Unit tier, an archive of a few kilobytes in memory.
func TestR_VSX_008_ARemoteWithoutACopyReadsNoMemberOfAVSIX(t *testing.T) {
	s := kitSpec(kitKept, "")
	members := []string{
		assetPath(s, assetWebResources) + "/extension/package.json",
		"vscode/unpkg/kit/core/" + kitKept + "/extension/package.json",
		assetPath(s, assetManifest),
	}
	host := func(t *testing.T, up *formattest.MemRemote, stored bool) *formattest.Host {
		t.Helper()
		o := remoteOptions()
		o.Data = newTwin()
		h, err := formattest.PassHost(New(), o, up)
		if err != nil {
			t.Fatal(err)
		}
		if err := storedUpstream(up)(h); err != nil {
			t.Fatal(err)
		}
		if stored {
			if err := filledVSIX(s)(h); err != nil {
				t.Fatal(err)
			}
		}
		return h
	}
	get := func(t *testing.T, h *formattest.Host, path string, edit ...func(rq *formats.Request)) *formattest.Response {
		t.Helper()
		rq, err := h.NewRequest(context.Background(), http.MethodGet, path, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range edit {
			e(rq)
		}
		return h.ServeRequest(rq, false)
	}
	files := func(up *formattest.MemRemote) []string {
		return slices.DeleteFunc(up.Asked(), func(s string) bool { return strings.HasPrefix(s, "metadata ") })
	}
	t.Run("R-VSX-008 R-REPO-044 a member of a .vsix the remote does not hold is 404 and fetches no file", func(t *testing.T) {
		up := unlistedManifest()
		h := host(t, up, false)
		for _, p := range members {
			if r := get(t, h, p); r.Code != http.StatusNotFound {
				t.Errorf("%s: %d %.200s, want 404", p, r.Code, r.Body)
			}
		}
		if got := files(up); len(got) != 0 {
			t.Errorf("the remote asked for %v, want no file", got)
		}
	})
	t.Run("R-VSX-008 R-REPO-044 a .vsix stored before serves its members", func(t *testing.T) {
		up := unlistedManifest()
		h := host(t, up, true)
		for _, p := range members {
			if r := get(t, h, p); r.Code != http.StatusOK || !bytes.Equal(r.Body.Bytes(), vsxtest.PackageJSON(s)) {
				t.Errorf("%s: %d %.200s, want the manifest", p, r.Code, r.Body)
			}
		}
		l := &lostObject{lost: true, restores: true}
		r := get(t, h, members[0], func(rq *formats.Request) { l.Host = rq.Host; rq.Host = l })
		if r.Code != http.StatusServiceUnavailable || l.own != 0 || l.answers != 0 {
			t.Errorf("a stored .vsix whose object is lost: %d after %d fetches, want 503 and none", r.Code, l.own+l.answers)
		}
	})
	t.Run("R-VSX-014 R-REPO-044 a .vsix is checked and passed through, and nothing is stored", func(t *testing.T) {
		up := kitRemote(kitKept)
		h := host(t, up, false)
		if r := get(t, h, assetPath(s, assetVSIX)); r.Code != http.StatusOK || !bytes.Equal(r.Body.Bytes(), vsxtest.VSIX(s)) {
			t.Errorf("the .vsix: %d with %d bytes", r.Code, r.Body.Len())
		}
		up.Artifacts[s.VSIXPath()] = vsxtest.VSIX(kitSpec(kitRefused, ""))
		if r := get(t, h, assetPath(s, assetVSIX)); r.Code != http.StatusBadGateway {
			t.Errorf("a .vsix its .sha256 does not name: %d %.200s, want 502", r.Code, r.Body)
		}
		if n := h.LiveItems(""); len(n) != 0 {
			t.Errorf("the remote stored %v", n)
		}
	})
}
