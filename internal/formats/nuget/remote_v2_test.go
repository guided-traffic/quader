package nuget

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha512"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/nuget/nugettest"
	"github.com/guided-traffic/quader/internal/formats/nuget/remote"
)

const v2Upstream = "https://up.test/api/v2/"

const v2Service = `<?xml version="1.0" encoding="utf-8"?><service xml:base="https://up.test/api/v2/" xmlns="http://www.w3.org/2007/app"` +
	` xmlns:atom="http://www.w3.org/2005/Atom"><workspace><atom:title>Default</atom:title><collection href="Packages">` +
	`<atom:title>Packages</atom:title></collection></workspace></service>`

// v2FeedPage is a page of FindPackagesById as Chocolatey writes it: no d:Id, the ID in the title, the package at a relative address,
// the dependencies without a framework, and a next link when next is set.
func v2FeedPage(id string, versions []string, hash map[string][]byte, next string) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="utf-8"?><feed xml:base="` + v2Upstream + `" xmlns="http://www.w3.org/2005/Atom"` +
		` xmlns:d="http://schemas.microsoft.com/ado/2007/08/dataservices" xmlns:m="http://schemas.microsoft.com/ado/2007/08/dataservices/metadata">`)
	for _, v := range versions {
		fmt.Fprintf(&b, `<entry><title type="text">%s</title><content type="application/zip" src="package/%s/%s"/><m:properties>`+
			`<d:Version>%s</d:Version><d:Published m:type="Edm.DateTime">2026-01-02T03:04:05</d:Published>`+
			`<d:Dependencies>acme.core:1.0.0:</d:Dependencies>`, id, id, v, v)
		if sum, ok := hash[v]; ok {
			fmt.Fprintf(&b, `<d:PackageHash>%s</d:PackageHash><d:PackageHashAlgorithm>SHA512</d:PackageHashAlgorithm>`, base64.StdEncoding.EncodeToString(sum))
		}
		b.WriteString(`</m:properties></entry>`)
	}
	if next != "" {
		b.WriteString(`<link rel="next" href="` + next + `"/>`)
	}
	b.WriteString(`</feed>`)
	return []byte(b.String())
}

// v2Remote is a remote of a v2 upstream over the in-memory upstream: the service document and the two pages of Acme.Widgets.
func v2Remote(t testing.TB, hash map[string][]byte) (*formattest.Host, *formattest.MemRemote) {
	t.Helper()
	m := &formattest.MemRemote{Docs: map[string][]byte{
		canonDiscovery + "/" + indexFile: []byte(v2Service),
		V2PagePath("acme.widgets", 0): v2FeedPage("Acme.Widgets", []string{"1.0.0", "1.1.0"}, hash,
			"FindPackagesById?id='Acme.Widgets'&amp;$skiptoken='1.1.0','Acme.Widgets'"),
		V2PagePath("acme.widgets", 1): v2FeedPage("Acme.Widgets", []string{"2.0.0-RC.1", "2.0.0"}, hash, ""),
	}}
	h := formattest.NewHost(New(), formattest.HostOptions{
		Class: formats.Remote, Remote: m, Data: nugettest.New(), BaseURL: "https://quader.example.com", RemoteURL: v2Upstream,
	})
	return h, m
}

// TestR_NUGET_045_TheUpstreamsProtocol: the upstream's address answers a v3 service index or a v2 service document, and the remote
// speaks whichever it answers (Q-NUGET-219): the upstream test passes a service document, the discovery reads it as a v2 upstream,
// and the requests of a v2 upstream are the first page of FindPackagesById with the ID quoted and a package below the root; a
// resource of the v3 layout has no v2 counterpart. Microseconds.
func TestR_NUGET_045_TheUpstreamsProtocol(t *testing.T) {
	a := New().Remote()
	pa := a.(interface {
		ProbeHint(formats.ProbeAnswer) (formats.ProbeHint, bool)
	})
	if h, hinted := pa.ProbeHint(formats.ProbeAnswer{Address: v2Upstream, Status: 200, Body: []byte(v2Service)}); hinted {
		t.Errorf("a v2 service document is hinted: %+v", h)
	}
	if h, hinted := pa.ProbeHint(formats.ProbeAnswer{Address: v2Upstream, Status: 200, Body: []byte(`<html>a site</html>`)}); !hinted ||
		h.Code != HintServiceIndexExpected || !strings.Contains(h.Message, "/api/v2/") {
		t.Errorf("a page is not hinted: %+v", h)
	}
	d, err := remote.ParseDiscovery([]byte(v2Service))
	if err != nil || !d.V2 {
		t.Fatalf("discovery of a service document: %+v %v", d, err)
	}
	up, _ := url.Parse(strings.TrimSuffix(v2Upstream, "/"))
	rc := formats.RemoteContext{Upstream: up, Discovery: d}
	for path, want := range map[string]string{
		".nuget/index.json":                           "https://up.test/api/v2",
		"acme.widgets/.v2/0.xml":                      "https://up.test/api/v2/FindPackagesById()?id=%27acme.widgets%27&semVerLevel=2.0.0",
		"acme.widgets/1.0.0/acme.widgets.1.0.0.nupkg": "https://up.test/api/v2/package/acme.widgets/1.0.0",
	} {
		req, err := a.UpstreamRequest(context.Background(), rc, formats.Path{Path: path}, documentVariant)
		if err != nil || req.URL.String() != want {
			t.Errorf("%s: %v %v, want %s", path, req, err, want)
		}
	}
	if req, _ := a.UpstreamRequest(context.Background(), rc, formats.Path{Path: "acme.widgets/.v2/0.xml"}, documentVariant); !strings.Contains(req.Header.Get("Accept"), "application/atom+xml") {
		t.Errorf("Accept of a page: %q", req.Header.Get("Accept"))
	}
	if req, _ := a.UpstreamRequest(context.Background(), rc, formats.Path{Path: ".nuget/index.json"}, documentVariant); req.Header.Get("Accept") != "" {
		t.Errorf("the discovery asks for %q, which a v2 feed may refuse", req.Header.Get("Accept"))
	}
	for _, path := range []string{"acme.widgets/index.json", "acme.widgets/.registration/index.json", "acme.widgets/1.0.0/acme.widgets.nuspec"} {
		if _, err := a.UpstreamRequest(context.Background(), rc, formats.Path{Path: path}, documentVariant); errs.KindOf(err) != errs.NotFound {
			t.Errorf("%s of a v2 upstream: %v", path, err)
		}
	}
	// A page number is decimal without a leading zero and below the bound of pages.
	for file, ok := range map[string]bool{"0.xml": true, "1023.xml": true, "1024.xml": false, "01.xml": false, "-1.xml": false, "1.json": false} {
		if _, got := v2PageNumber(file); got != ok {
			t.Errorf("%s: %v", file, got)
		}
	}
}

// TestR_NUGET_045_AFetchedPageOfAV2FeedRecordsItsNextPageAndItsPackages: the fill of a page maps the next page and every package
// the page names to the addresses the upstream gave, so that the engine asks them there and judges their hosts. Microseconds.
func TestR_NUGET_045_AFetchedPageOfAV2FeedRecordsItsNextPageAndItsPackages(t *testing.T) {
	up, _ := url.Parse(v2Upstream)
	rc := formats.RemoteContext{Upstream: up, Discovery: &remote.Discovery{V2: true}}
	page := v2FeedPage("Acme.Widgets", []string{"1.0.0"}, nil, "FindPackagesById?id='Acme.Widgets'&amp;$skiptoken='1.0.0','Acme.Widgets'")
	got, err := New().Remote().PrepareFill(context.Background(), rc, formats.Path{Path: V2PagePath("acme.widgets", 3)}, documentVariant,
		strings.NewReader(string(page)), int64(len(page)))
	if err != nil {
		t.Fatal(err)
	}
	maps := map[string]string{}
	for _, m := range got.Mappings {
		maps[m.Path.Path] = m.Upstream
	}
	want := map[string]string{
		"acme.widgets/.v2/4.xml":                      "https://up.test/api/v2/FindPackagesById?id='Acme.Widgets'&$skiptoken='1.0.0','Acme.Widgets'",
		"acme.widgets/1.0.0/acme.widgets.1.0.0.nupkg": "https://up.test/api/v2/package/Acme.Widgets/1.0.0",
	}
	if fmt.Sprint(maps) != fmt.Sprint(want) {
		t.Errorf("mappings %v, want %v", maps, want)
	}
	lister := remoteAdapter{}
	if _, listed := lister.ListedVersions(formats.Path{}, "", got.Data); listed {
		t.Error("a page of a feed of several pages lists every version of the ID")
	}
	// A first page without a next page is every version of the ID, an empty one none: the gone rule reads it (R-REPO-079).
	for _, tc := range []struct {
		versions []string
		want     string
	}{{[]string{"1.0.0", "2.0.0-Beta"}, "[1.0.0 2.0.0-beta]"}, {nil, "[]"}} {
		versions, want := tc.versions, tc.want
		page := v2FeedPage("Acme.Widgets", versions, nil, "")
		got, err := New().Remote().PrepareFill(context.Background(), rc, formats.Path{Path: V2PagePath("acme.widgets", 0)}, documentVariant,
			strings.NewReader(string(page)), int64(len(page)))
		if err != nil {
			t.Fatal(err)
		}
		l, listed := lister.ListedVersions(formats.Path{}, "", got.Data)
		if !listed || len(l.Packages) != 1 || l.Packages[0].Name != "acme.widgets" || fmt.Sprint(l.Packages[0].Versions) != want {
			t.Errorf("%q: %+v %v, want %s", versions, l, listed, want)
		}
	}
	if _, err := New().Remote().PrepareFill(context.Background(), rc, formats.Path{Path: V2PagePath("acme.widgets", 0)}, documentVariant,
		strings.NewReader(`{"versions":[]}`), 15); err == nil {
		t.Error("a JSON document was stored as a page of the feed")
	}
}

// TestR_NUGET_045_ARemoteOfAV2UpstreamRendersItsDocumentsFromTheFeed: the version list and the registration of an ID at a v2
// upstream are rendered from the pages of its feed, the second page read because the first names it; an ID the upstream does not
// have is 404. Milliseconds, two pages of two entries.
func TestR_NUGET_045_ARemoteOfAV2UpstreamRendersItsDocumentsFromTheFeed(t *testing.T) {
	h, _ := v2Remote(t, nil)
	r := rget(t, h, "v3/flatcontainer/acme.widgets/index.json")
	if r.Code != 200 || r.Body.String() != `{"versions":["1.0.0","1.1.0","2.0.0-rc.1","2.0.0"]}` {
		t.Fatalf("version list: %d %s", r.Code, r.Body.String())
	}
	r = rget(t, h, "v3/registration-semver2/acme.widgets/index.json")
	if r.Code != 200 {
		t.Fatalf("registration: %d %s", r.Code, r.Body.String())
	}
	body := r.Body.String()
	for _, want := range []string{
		`"count":4`, `"version":"2.0.0-RC.1"`, `"id":"acme.core"`, `"range":"1.0.0"`, `"packageContent":"https://quader.example.com/`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the registration lacks %s: %s", want, body)
		}
	}
	if strings.Contains(body, "up.test") {
		t.Errorf("the registration names the upstream: %s", body)
	}
	if r := rget(t, h, "v3/flatcontainer/unknown.pkg/index.json"); r.Code != 404 {
		t.Errorf("an unknown ID: %d", r.Code)
	}
}

// TestR_NUGET_045_TheSHA512OfAV2EntryBindsTheFillOfItsPackage: the gate announces the SHA-512 the entry of the version names, so
// that the engine stores nothing of a package whose bytes differ (Q-NUGET-224); a version whose entry names none announces none.
// Milliseconds.
func TestR_NUGET_045_TheSHA512OfAV2EntryBindsTheFillOfItsPackage(t *testing.T) {
	sum := sha512.Sum512([]byte("the package"))
	h, _ := v2Remote(t, map[string][]byte{"2.0.0": sum[:]})
	announce := func(v string) []byte {
		p := NupkgPath("acme.widgets", v)
		rq, err := h.NewRequest(context.Background(), http.MethodGet, "v3/flatcontainer/"+p, nil)
		if err != nil {
			t.Fatal(err)
		}
		d, err := h.Format().Remote().BeforeArtifact(context.Background(), h, rq, formats.Path{Path: p})
		if err != nil {
			t.Fatal(err)
		}
		return d.SHA512
	}
	if got := announce("2.0.0"); string(got) != string(sum[:]) {
		t.Errorf("2.0.0 announces %x", got)
	}
	if got := announce("1.0.0"); got != nil {
		t.Errorf("1.0.0 announces %x", got)
	}
}

// TestR_NUGET_045_TheShadowingProbeOfAV2UpstreamReadsTheFirstPageOfTheFeed: the shadowing probe of an ID at a v2 upstream asks the
// first page of its feed in place of the version list, which a v2 upstream has no address for, and reads it (Q-NUGET-239): an entry of
// the ID is served, a feed without an entry not served, and every doubt undetermined: another status, a body past the bound, a page
// that is no feed, a page whose entries are all of another ID. A v3 upstream's probe is left to the status of its version list.
// Microseconds, pages of a few hundred bytes.
func TestR_NUGET_045_TheShadowingProbeOfAV2UpstreamReadsTheFirstPageOfTheFeed(t *testing.T) {
	a := remoteAdapter{}
	up, _ := url.Parse(v2Upstream)
	rc := formats.RemoteContext{Upstream: up, Discovery: &remote.Discovery{V2: true}}
	probe, maxBody, ok := a.ShadowProbe(rc, formats.Path{Path: "acme.widgets/index.json"})
	if !ok || probe.Path != "acme.widgets/.v2/0.xml" || maxBody != MaxShadowProbeBytes {
		t.Fatalf("probe %q %d %v", probe.Path, maxBody, ok)
	}
	if _, _, ok := a.ShadowProbe(testDiscovery(t), formats.Path{Path: "acme.widgets/index.json"}); ok {
		t.Error("a v3 upstream's probe is the format's")
	}
	if _, _, ok := a.ShadowProbe(rc, formats.Path{Path: "acme.widgets/1.0.0/acme.widgets.1.0.0.nupkg"}); ok {
		t.Error("a package file is probed as a feed")
	}
	served := v2FeedPage("Acme.Widgets", []string{"1.0.0"}, nil, "")
	for name, tc := range map[string]struct {
		status int
		body   []byte
		cut    bool
		want   formats.ShadowVerdict
	}{
		"an entry of the ID":          {200, served, false, formats.ShadowServed},
		"a feed without an entry":     {200, v2FeedPage("Acme.Widgets", nil, nil, ""), false, formats.ShadowNotServed},
		"entries of another ID alone": {200, v2FeedPage("Other.Thing", []string{"1.0.0"}, nil, ""), false, formats.ShadowUndetermined},
		"a body past the bound":       {200, served[:len(served)/2], true, formats.ShadowUndetermined},
		"a page that is no feed":      {200, []byte(`<html><body>maintenance</body></html>`), false, formats.ShadowUndetermined},
		"a 404":                       {404, nil, false, formats.ShadowUndetermined},
		"a 500 with a feed":           {500, served, false, formats.ShadowUndetermined},
	} {
		if got := a.ReadShadowProbe(rc, probe, tc.status, tc.body, tc.cut); got != tc.want {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}

// TestR_NUGET_045_TheShadowingProbeReadsAPageThatIsCut: a first page longer than the probe reads decides by the entries that were read
// whole (Q-NUGET-239): one of the ID says served, wherever behind it the page ends; none, be it that the page ends inside its first entry or
// shows entries of another ID alone, is undetermined, and so is a page without an entry so far, a compressed one and one that breaks before
// its end. A cut page never says not served. Microseconds, a page of 2 KB.
func TestR_NUGET_045_TheShadowingProbeReadsAPageThatIsCut(t *testing.T) {
	up, _ := url.Parse(v2Upstream)
	rc := formats.RemoteContext{Upstream: up, Discovery: &remote.Discovery{V2: true}}
	probe := formats.Path{Path: V2PagePath("acme.widgets", 0)}
	versions := []string{"1.0.0", "1.1.0", "1.2.0", "2.0.0-é"}
	page := string(v2FeedPage("Acme.Widgets", versions, nil, "FindPackagesById?$skip=4"))
	other := string(v2FeedPage("Other.Thing", versions, nil, ""))
	const end = "</entry>"
	first := strings.Index(page, end) + len(end)
	for n := strings.Index(page, "<feed"); n < len(page); n++ {
		want := formats.ShadowUndetermined
		if n >= first {
			want = formats.ShadowServed
		}
		if got := (remoteAdapter{}).ReadShadowProbe(rc, probe, http.StatusOK, []byte(page[:n]), true); got != want {
			t.Fatalf("a page cut after %d bytes, its first entry ends at %d: %v, want %v", n, first, got, want)
		}
	}
	var coded bytes.Buffer
	zw := gzip.NewWriter(&coded)
	if _, err := zw.Write([]byte(page)); err != nil || zw.Close() != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"entries of another ID":          other[:len(other)-20],
		"another ID, every entry whole":  other,
		"no entry, the feed whole":       string(v2FeedPage("Acme.Widgets", nil, nil, "")),
		"a compressed page":              coded.String()[:coded.Len()-1],
		"a compressed page, all of it":   coded.String(),
		"a page broken before it is cut": page[:first] + "<a></b>" + page[first:len(page)-20],
		"a page of something else":       "<html><body><p>maintenance</p>",
		"nothing":                        "",
	} {
		if got := (remoteAdapter{}).ReadShadowProbe(rc, probe, http.StatusOK, []byte(body), true); got != formats.ShadowUndetermined {
			t.Errorf("%s: %v, want undetermined", name, got)
		}
	}
	if got := (remoteAdapter{}).ReadShadowProbe(rc, probe, http.StatusServiceUnavailable, []byte(page[:first]), true); got != formats.ShadowUndetermined {
		t.Errorf("a 503: %v", got)
	}
}

// TestR_NUGET_045_TheProtocolIsOfTheAddressTheRemoteHas (Q-NUGET-219): a stored service index of another address of the repository decides
// how what is stored is read, and nothing beyond that request: once the address the remote has now is read, its protocol holds. What is not
// stored is not fetched by it. Unit, microseconds, documents of a few KiB.
func TestR_NUGET_045_TheProtocolIsOfTheAddressTheRemoteHas(t *testing.T) {
	discovery := canonDiscovery + "/" + indexFile
	_, v2 := v2Remote(t, nil)
	v3 := registrationUpstream([]string{"1.0.0"}, 64, true)
	v3[discovery] = []byte(`{"version":"3.0.0","resources":[]}`)
	v3[PackageDocumentPath("acme.widgets")] = []byte(`{"versions":["1.0.0"]}`)
	for name, c := range map[string]struct {
		former, now map[string][]byte
		held, want  int
	}{
		"v3 to v2": {former: v3, now: v2.Docs, held: 1, want: 4},
		"v2 to v3": {former: v2.Docs, now: v3, held: 4, want: 1},
	} {
		t.Run(name, func(t *testing.T) {
			m := &formattest.MemRemote{Docs: c.former, Moved: map[string]bool{discovery: true}}
			h := v2RemoteHost(t, m, nugettest.New(), nil)
			versions := func(what string, want int) {
				t.Helper()
				r := rget(t, h, "v3/flatcontainer/acme.widgets/index.json")
				if list, _ := jsonOf(t, r)["versions"].([]any); r.Code != http.StatusOK || len(list) != want {
					t.Errorf("%s: %d %v, want %d versions", what, r.Code, list, want)
				}
			}
			versions("the stored list while the address the remote has cannot be read", c.held)
			p := formats.Path{Path: NupkgPath("acme.widgets", "1.0.0")}
			rq, err := h.NewRequest(context.Background(), http.MethodGet, "v3/flatcontainer/"+p.Path, nil)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := h.Format().Remote().BeforeArtifact(context.Background(), h, rq, p); errs.KindOf(err) != errs.UpstreamFailed {
				t.Errorf("a package that is not stored: %v, want the upstream's failure", err)
			}
			m.Docs, m.Moved = c.now, nil
			versions("the list once it was read", c.want)
		})
	}
}
