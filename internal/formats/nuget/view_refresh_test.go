package nuget

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/nuget/nugettest"
)

// What a remote of a v2 upstream holds, seen as a v3 remote's is (R-NUGET-045): its screens renew the feed's stored pages, its .nuspec
// is its cached package's, and its fill queues no description. Unit tests over fakes and the twin; documents and packages of a few KiB.

// TestR_NUGET_045_AScreenOfAV2RemoteRenewsTheFeedsStoredPages: a screen names the first page of a v2 upstream's feed beside the v3
// documents (Q-NUGET-257); its renewal reads that page and every next page the remote stores, one after the other, and records a feed of
// more pages read whole as every version the upstream offers. A next page the remote does not store ends the read unasked and records
// nothing, and a feed of one page leaves the record to its fill. Microseconds.
func TestR_NUGET_045_AScreenOfAV2RemoteRenewsTheFeedsStoredPages(t *testing.T) {
	a := remoteAdapter{}
	var paths []string
	for _, p := range a.ViewPages("Acme.Widgets", "") {
		paths = append(paths, p.Path.Path+"|"+p.Variant)
	}
	if want := V2PagePath("acme.widgets", 0) + "|" + documentVariant; !slices.Contains(paths, want) {
		t.Fatalf("the pages a screen names: %v, want %s among them", paths, want)
	}

	first := v2FeedPage("Acme.Widgets", []string{"1.0.0", "1.1.0"}, nil, "FindPackagesById?id='Acme.Widgets'&amp;$skiptoken='1.1.0','Acme.Widgets'")
	second := v2FeedPage("Acme.Widgets", []string{"2.0.0-RC.1", "2.0.0"}, nil, "")
	refresh := func(stored map[string]bool, docs map[string][]byte) (*fakeUpstream, *nugettest.Store) {
		t.Helper()
		up := newFakeUpstream(false, false)
		for p, d := range docs {
			up.docs[p] = d
		}
		st := nugettest.New()
		err := a.RefreshPage(context.Background(), formats.PageRefresh{
			Up: up, Data: st, RepoID: 7, Package: "acme.widgets",
			Page:   formats.PageRef{Path: formats.Path{Path: V2PagePath("acme.widgets", 0)}, Variant: documentVariant},
			Stored: func(_ context.Context, path, _ string) (bool, error) { return stored[path], nil },
		})
		if err != nil {
			t.Fatal(err)
		}
		return up, st
	}
	p0, p1 := V2PagePath("acme.widgets", 0), V2PagePath("acme.widgets", 1)

	up, st := refresh(map[string]bool{p0: true, p1: true}, map[string][]byte{p0: first, p1: second})
	if want := []string{p0 + "|" + documentVariant, p1 + "|" + documentVariant}; !slices.Equal(up.docReqs, want) {
		t.Errorf("the pages read: %v, want %v", up.docReqs, want)
	}
	want := []nugettest.UpstreamVersions{{RepoID: 7, LowerID: "acme.widgets", Versions: []string{"1.0.0", "1.1.0", "2.0.0-rc.1", "2.0.0"}}}
	if !slices.EqualFunc(st.UpstreamVersions, want, func(a, b nugettest.UpstreamVersions) bool {
		return a.RepoID == b.RepoID && a.LowerID == b.LowerID && slices.Equal(a.Versions, b.Versions)
	}) {
		t.Errorf("recorded %+v, want %+v", st.UpstreamVersions, want)
	}

	up, st = refresh(map[string]bool{p0: true}, map[string][]byte{p0: first, p1: second})
	if len(up.docReqs) != 1 || len(st.UpstreamVersions) != 0 {
		t.Errorf("a next page the remote does not store: read %v, recorded %+v, want the first page alone and no record", up.docReqs, st.UpstreamVersions)
	}
	up, st = refresh(map[string]bool{p0: true}, map[string][]byte{p0: second})
	if len(up.docReqs) != 1 || len(st.UpstreamVersions) != 0 {
		t.Errorf("a feed of one page: read %v, recorded %+v, want the page alone and no record of its own", up.docReqs, st.UpstreamVersions)
	}
	if up, st = refresh(nil, map[string][]byte{p0: first}); len(up.docReqs) != 0 || len(st.UpstreamVersions) != 0 {
		t.Errorf("a feed the remote does not store: read %v, recorded %+v, want nothing", up.docReqs, st.UpstreamVersions)
	}
}

// TestR_NUGET_045_TheNuspecOfAV2RemoteIsItsCachedPackages: a remote of a v2 upstream answers the .nuspec of a version it cached with the
// entry of the cached .nupkg, with a validator, a HEAD without a body and the probe of the version; a version it has not cached is a 404
// and the upstream is asked nothing, whatever the fake would answer (Q-NUGET-256). Milliseconds.
func TestR_NUGET_045_TheNuspecOfAV2RemoteIsItsCachedPackages(t *testing.T) {
	st := nugettest.New()
	decoy := []byte(`<decoy/>`)
	m := &formattest.MemRemote{
		Docs: map[string][]byte{canonDiscovery + "/" + indexFile: []byte(v2Service)},
		Artifacts: map[string][]byte{
			NuspecPath("acme.widgets", "1.2.3"): decoy, NuspecPath("acme.widgets", "9.9.9"): decoy,
		},
	}
	h := formattest.NewHost(New(), formattest.HostOptions{
		Class: formats.Remote, Remote: m, Data: st, BaseURL: "https://quader.example.com", RemoteURL: v2Upstream,
	})
	seedCached(t, h, st, h.Ref().ID)
	pkg := buildNupkg(t, "Acme.Widgets", "1.2.3")

	r := get(t, h, http.MethodGet, leafOfWidgets+"acme.widgets.nuspec")
	if want := zipNuspec(t, pkg); r.Code != http.StatusOK || !bytes.Equal(r.Body.Bytes(), want) || r.Header().Get("Content-Type") != nuspecMediaType {
		t.Fatalf("the .nuspec of the cached version: %d %q %q, want the package's", r.Code, r.Header().Get("Content-Type"), r.Body.String())
	}
	if len(m.Probes) != 1 || m.Probes[0].Version != "1.2.3" {
		t.Errorf("the probes: %+v, want the version's", m.Probes)
	}
	etag := r.Header().Get("ETag")
	if c := get(t, h, http.MethodGet, leafOfWidgets+"acme.widgets.nuspec", func(q *http.Request) { q.Header.Set("If-None-Match", etag) }); c.Code != http.StatusNotModified {
		t.Errorf("with its validator %s: %d, want 304", etag, c.Code)
	}
	if hd := get(t, h, http.MethodHead, leafOfWidgets+"acme.widgets.nuspec"); hd.Code != http.StatusOK || hd.Body.Len() != 0 {
		t.Errorf("HEAD: %d with %d bytes", hd.Code, hd.Body.Len())
	}
	if u := get(t, h, http.MethodGet, "v3/flatcontainer/acme.widgets/9.9.9/acme.widgets.nuspec"); u.Code != http.StatusNotFound {
		t.Errorf("the .nuspec of a version not cached: %d %q, want 404", u.Code, u.Body.String())
	}
}

// TestR_NUGET_036_AFillFromAV2UpstreamQueuesNoDescription: a v2 upstream's feed states no deprecation, so the fill of a package from it
// records the .nuspec's rows as every fill does and queues no nuget-remote-describe; the same package from a v3 upstream queues it.
// Milliseconds.
func TestR_NUGET_036_AFillFromAV2UpstreamQueuesNoDescription(t *testing.T) {
	for _, v2 := range []bool{true, false} {
		h, f, st := fillHost(t)
		pkg := buildNupkg(t, "Acme.Widgets", "1.2.3")
		path := NupkgPath("acme.widgets", "1.2.3")
		ins, err := f.Remote().(formats.FillInspector).InspectFill(context.Background(), formats.RemoteContext{Discovery: discoveryOf(t, v2)},
			formats.Path{Path: path}, spool{pkg})
		if err != nil {
			t.Fatal(err)
		}
		item := h.PutItem(path, "application/octet-stream", pkg)
		if err := h.Write(context.Background(), nil, func(tx formats.Tx, w formats.PackageWriter) error {
			return f.OnCommit(context.Background(), tx, formats.CommitEvent{
				Origin: formats.OriginFill, Repo: h.Ref(), Item: item, Path: formats.Path{Path: path}, Size: int64(len(pkg)),
				Digests: formats.Digests{SHA512: sha512Of(pkg)}, Inspection: ins, Packages: w, Data: st,
			})
		}); err != nil {
			t.Fatal(err)
		}
		if len(st.Cached) != 1 || st.Cached[0].DeclaredID != "Acme.Widgets" {
			t.Errorf("v2 %v: the rows of the fill %+v", v2, st.Cached)
		}
		if got := st.TakeDescribes(); len(got) != map[bool]int{true: 0, false: 1}[v2] {
			t.Errorf("v2 %v: the descriptions queued %+v", v2, got)
		}
	}
}

// discoveryOf is the discovery of a v2 upstream's service document, or of a v3 upstream's service index.
func discoveryOf(t *testing.T, v2 bool) any {
	t.Helper()
	doc := newFakeUpstream(false, false).docs[".nuget/index.json"]
	if v2 {
		doc = []byte(v2Service)
	}
	d, err := New().Remote().(formats.Discoverer).ParseDiscovery(context.Background(), formats.RemoteContext{}, doc)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// zipNuspec is the .nuspec at the root of a package.
func zipNuspec(t *testing.T, pkg []byte) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(pkg), int64(len(pkg)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if !strings.Contains(f.Name, "/") && strings.HasSuffix(f.Name, nuspecSuffix) {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			defer rc.Close()
			b, err := io.ReadAll(rc)
			if err != nil {
				t.Fatal(err)
			}
			return b
		}
	}
	t.Fatal("the package holds no .nuspec")
	return nil
}
