package vsx

import (
	"bytes"
	"context"
	"net/http"
	"net/url"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
)

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func prepare(t *testing.T, path string, doc []byte) (formats.Prepared, error) {
	t.Helper()
	return New().Remote().PrepareFill(context.Background(), formats.RemoteContext{}, formats.Path{Path: path}, "", bytes.NewReader(doc), int64(len(doc)))
}

// TestR_VSX_012_TheUpstreamIsAskedAtOpenVSXsPaths: a page of versions is the version list's query, a document, a file and a key the same
// path below the upstream's URL; a path the layout does not know is asked of no upstream. Unit, no data.
func TestR_VSX_012_TheUpstreamIsAskedAtOpenVSXsPaths(t *testing.T) {
	up, _ := url.Parse("https://open-vsx.example/registry/")
	rc := formats.RemoteContext{Upstream: up}
	e := extension{ns: "redhat", name: "vscode-yaml"}
	for _, c := range []struct{ path, want, accept string }{
		{e.document(), "https://open-vsx.example/registry/api/redhat/vscode-yaml", mediaJSON},
		{e.page(200), "https://open-vsx.example/registry/api/v2/-/query?extensionName=vscode-yaml&includeAllVersions=true&namespaceName=redhat&offset=200&size=100", mediaJSON},
		{"api/redhat/vscode-yaml/linux-x64/1.15.0/file/redhat.vscode-yaml-1.15.0@linux-x64.vsix", "https://open-vsx.example/registry/api/redhat/vscode-yaml/linux-x64/1.15.0/file/redhat.vscode-yaml-1.15.0@linux-x64.vsix", ""},
		{kitKey.Path(), "https://open-vsx.example/registry/" + kitKey.Path(), ""},
		{uuidPath(exKey), "https://open-vsx.example/registry/api/v2/-/query?extensionUuid=" + exKey + "&size=1", mediaJSON},
	} {
		req, err := New().Remote().UpstreamRequest(context.Background(), rc, formats.Path{Path: c.path}, "")
		if err != nil {
			t.Fatalf("%s: %v", c.path, err)
		}
		if req.URL.String() != c.want || req.Header.Get("Accept") != c.accept {
			t.Errorf("%s asks %s (Accept %q), want %s (%q)", c.path, req.URL, req.Header.Get("Accept"), c.want, c.accept)
		}
	}
	for _, p := range []string{"api/-/search", "api/Redhat/vscode-yaml", "api/v2/-/query/redhat/vscode-yaml/150", "vscode/item"} {
		if _, err := New().Remote().UpstreamRequest(context.Background(), rc, formats.Path{Path: p}, ""); errs.KindOf(err) != errs.NotFound {
			t.Errorf("%s: %v, want 404", p, err)
		}
	}
}

// TestR_VSX_012_APageOfOpenVSXBecomesRowsAndAddresses reads open-vsx.org's own answer of the version list [V-live, 2026-12-21]: each
// version's row, and the addresses of its files and documents as rows of the URL map. Unit, a fixture of 4.5 KB.
func TestR_VSX_012_APageOfOpenVSXBecomesRowsAndAddresses(t *testing.T) {
	e := extension{ns: "markrobbins", name: "keybindfocus"}
	prep, err := prepare(t, e.page(0), readFixture(t, "open-vsx-versions.json"))
	if err != nil {
		t.Fatal(err)
	}
	fill, ok := prep.Data.(*pageFill)
	if !ok || len(fill.versions) != 2 {
		t.Fatalf("fill data %+v", prep.Data)
	}
	v := fill.versions[0]
	if v.Version != "1.0.1" || v.Platform != "universal" || !v.SignatureListed || !v.SHA256Listed || v.KeyID != "14ccb407-4e79-41ed-be5a-6d608325c45a" ||
		v.Engine != "^1.70.0" || v.Web || v.Page != e.page(0) || v.PublishedAt.IsZero() {
		t.Errorf("version row %+v", v)
	}
	if fill.row.DisplayName != "Keybindings Focus" || !bytes.Contains(fill.row.Facts, []byte(`"license":"MIT"`)) {
		t.Errorf("extension row %+v", fill.row)
	}
	// Every file a version lists is a row: the .vsix, the .sha256, the .sigzip and the documents the gallery's assets answer (R-VSX-008),
	// eight of each of the two versions, at the names the upstream gives them.
	want := map[string]string{
		"api/markrobbins/keybindfocus/1.0.1/file/markrobbins.keybindfocus-1.0.1.vsix":   "https://open-vsx.org/api/markrobbins/keybindfocus/1.0.1/file/markrobbins.keybindfocus-1.0.1.vsix",
		"api/markrobbins/keybindfocus/1.0.1/file/markrobbins.keybindfocus-1.0.1.readme": "https://open-vsx.org/api/markrobbins/keybindfocus/1.0.1/file/readme.md",
		"api/markrobbins/keybindfocus/1.0.1/file/markrobbins.keybindfocus-1.0.1.icon":   "https://open-vsx.org/api/markrobbins/keybindfocus/1.0.1/file/icon.jpg",
	}
	found := 0
	for _, m := range prep.Mappings {
		if want[m.Path.Path] == m.Upstream {
			found++
		}
	}
	if len(prep.Mappings) != 16 || found != len(want) {
		t.Errorf("mappings %+v", prep.Mappings)
	}
	doc, err := prepare(t, e.document(), readFixture(t, "open-vsx-extension.json"))
	if err != nil {
		t.Fatal(err)
	}
	if d, ok := doc.Data.(*docFill); !ok || d.row.Namespace != "markrobbins" || d.row.DisplayName != "Keybindings Focus" {
		t.Errorf("document fill %+v", doc.Data)
	}
}

// TestR_VSX_012_ADocumentOfAnotherKindIsRefusedAndNotStored: an answer of another extension, of another offset, of no JSON and a
// .sha256 that holds no digest are 502 upstream_error, so the copy stored before stays. Unit, documents of bytes.
func TestR_VSX_012_ADocumentOfAnotherKindIsRefusedAndNotStored(t *testing.T) {
	e := extension{ns: kitNamespace, name: kitName}
	other := vsxtest.Object(kitUpstream, vsxtest.Spec{Namespace: "kit", Name: "other", Version: "1.0.0"}, nil, kitPublished)
	own := vsxtest.Object(kitUpstream, kitSpec(kitKept, ""), nil, kitPublished)
	badVersion := vsxtest.Object(kitUpstream, kitSpec("1.x", ""), nil, kitPublished)
	spec := kitSpec(kitKept, "")
	for _, c := range []struct {
		name, path string
		doc        []byte
	}{
		{"a page of another extension", e.page(0), vsxtest.Page(0, 1, other)},
		{"a page of another offset", e.page(100), vsxtest.Page(0, 101, own)},
		{"a page with a version Open VSX does not take", e.page(0), vsxtest.Page(0, 1, badVersion)},
		{"a page of no JSON", e.page(0), []byte("<html>")},
		{"a document of another extension", e.document(), vsxtest.Document(other)},
		{"a .sha256 of no digest", spec.Dir() + spec.FileName(".sha256"), []byte("not a digest\n")},
	} {
		_, err := prepare(t, c.path, c.doc)
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeUpstreamError || e.Kind != errs.UpstreamFailed {
			t.Errorf("%s: %v, want 502 upstream_error", c.name, err)
		}
	}
	if _, err := prepare(t, e.page(0), vsxtest.Page(0, 0)); err != nil {
		t.Errorf("an empty page: %v", err)
	}
	// The bound is marked with the size seen, so that a download names the refusal as Quader's (remote-curation.md R-CUR-034).
	big := bytes.Repeat([]byte(" "), maxAnswerBytes+1)
	_, err := prepare(t, e.page(0), big)
	if b, ok := errs.BoundOf(err); codeOf(err) != errs.CodeUpstreamItemTooLarge || !ok || b.Limit != maxAnswerBytes || b.Value != maxAnswerBytes+1 {
		t.Errorf("a page past its bound: %v (bound %+v, %v)", err, b, ok)
	}
	resp := &http.Response{StatusCode: http.StatusOK, ContentLength: maxFileDocBytes + 1}
	err = New().Remote().AcceptResponse(formats.Path{Path: kitKey.Path()}, resp)
	if b, ok := errs.BoundOf(err); codeOf(err) != errs.CodeUpstreamItemTooLarge || !ok || b.Limit != maxFileDocBytes || b.Value != maxFileDocBytes+1 {
		t.Errorf("a key that announces more than its bound: %v (bound %+v, %v)", err, b, ok)
	}
}

// TestR_VSX_012_AListPastItsPagesIsRefusedWithItsBound: an extension whose pages list more versions and platforms than maxPages hold is
// refused once the last page is read, marked with the count the upstream named, so that a download names the refusal as Quader's
// (remote-curation.md R-CUR-034); a list that ends on the last page is read whole. Unit, 50 pages of one object each.
func TestR_VSX_012_AListPastItsPagesIsRefusedWithItsBound(t *testing.T) {
	e := extension{ns: kitNamespace, name: kitName}
	own := vsxtest.Object(kitUpstream, kitSpec(kitKept, ""), nil, kitPublished)
	for _, c := range []struct {
		name  string
		total int
		bound bool
	}{
		{"a list that ends on the last page", pageSize * maxPages, false},
		{"a list past the last page", pageSize*maxPages + 1, true},
	} {
		pages := 0
		err := eachPage(e, func(string) ([]byte, bool, error) {
			pages++
			return vsxtest.Page((pages-1)*pageSize, c.total, own), true, nil
		}, func(upstreamObject) bool { return false })
		b, ok := errs.BoundOf(err)
		switch {
		case pages != maxPages:
			t.Errorf("%s: %d pages read, want %d", c.name, pages, maxPages)
		case !c.bound && err != nil:
			t.Errorf("%s: %v", c.name, err)
		case c.bound && (codeOf(err) != errs.CodeUpstreamFailed || !ok || b.Key != errs.BoundExtensionPageItems || b.Limit != pageSize*maxPages ||
			b.Value != int64(c.total)):
			t.Errorf("%s: %v (bound %+v, %v)", c.name, err, b, ok)
		}
	}
}

// TestR_VSX_013_APageWritesItsVersionsAndAVersionHeldStays: a page's fill writes its versions' rows; a later page that no longer names a
// version deletes its row unless its .vsix is stored, whose row stays without its page (R-REPO-079). Unit over the twin, documents of
// bytes.
func TestR_VSX_013_APageWritesItsVersionsAndAVersionHeldStays(t *testing.T) {
	h := testHost(kitRemote(kitKept, kitRefused))
	tw := h.FormatData(ID).(*twin)
	e := extension{ns: kitNamespace, name: kitName}
	if err := h.FillUpstream(context.Background(), e.page(0)); err != nil {
		t.Fatal(err)
	}
	id := h.Ref().ID
	for _, v := range []string{kitKept, kitRefused} {
		if _, found, _ := tw.ListedVersion(context.Background(), nil, id, "kit.core", v, "linux-x64"); !found {
			t.Fatalf("%s for linux-x64 is not listed", v)
		}
	}
	if err := tw.PutFile(context.Background(), nil, id, "kit.core", rows.File{Version: kitRefused, Platform: "universal", Signature: rows.SignatureVerified}); err != nil {
		t.Fatal(err)
	}
	h2 := testHostOver(kitRemote(kitKept), tw)
	if err := h2.FillUpstream(context.Background(), e.page(0)); err != nil {
		t.Fatal(err)
	}
	held, found, _ := tw.ListedVersion(context.Background(), nil, id, "kit.core", kitRefused, "universal")
	if !found || held.Page != "" {
		t.Errorf("the held version's row: %+v found %v, want kept without its page", held, found)
	}
	if _, found, _ := tw.ListedVersion(context.Background(), nil, id, "kit.core", kitRefused, "linux-x64"); found {
		t.Error("a version the page dropped and the remote does not hold is still listed")
	}
}

// TestR_VSX_012_AFetchOlderThanTheStoredCopyRecordsNothing: OnFill keeps the newer rows (R-REPO-026). Unit, no data.
func TestR_VSX_012_AFetchOlderThanTheStoredCopyRecordsNothing(t *testing.T) {
	now := time.Now()
	ev := formats.FillEvent{StoredAt: now, FetchedAt: now.Add(-time.Second), Prepared: formats.Prepared{Data: &pageFill{}}}
	if d, err := New().Remote().OnFill(context.Background(), nil, ev); err != nil || d != formats.FillByFetchTime {
		t.Fatalf("%v %v", d, err)
	}
}

// TestR_VSX_015_AKeyTheRemoteStoresRequeuesItsSignatures: the fill of a key document hands its ID to the data port, which makes the
// remote's No key signatures of the key due again (Q-VSX-70); a fill that keeps the same bytes, and a document that is no key, hand
// nothing. Unit over the twin, a key of a few hundred bytes.
func TestR_VSX_015_AKeyTheRemoteStoresRequeuesItsSignatures(t *testing.T) {
	h := testHost(kitRemote(kitKept))
	tw := h.FormatData(ID).(*twin)
	if err := h.FillUpstream(context.Background(), kitKey.Path()); err != nil {
		t.Fatal(err)
	}
	want := []string{repoKey(h.Ref().ID, kitKey.ID)}
	if !slices.Equal(tw.keys, want) {
		t.Fatalf("keys handed to the port %v, want %v", tw.keys, want)
	}
	ev := formats.FillEvent{Repo: h.Ref(), Path: formats.Path{Path: kitKey.Path()}, Data: tw, Digest: [32]byte{1}, StoredDigest: [32]byte{1}}
	if _, err := New().Remote().OnFill(context.Background(), nil, ev); err != nil {
		t.Fatal(err)
	}
	ev.Path = formats.Path{Path: extension{ns: kitNamespace, name: kitName}.document()}
	ev.StoredDigest = [32]byte{}
	if _, err := New().Remote().OnFill(context.Background(), nil, ev); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(tw.keys, want) {
		t.Errorf("the same bytes or another document handed a key: %v", tw.keys)
	}
}
