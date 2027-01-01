package nugetstub

import (
	"archive/zip"
	"bytes"
	"crypto/sha512"
	"encoding/base64"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/nuget/odata"
)

// TestR_NUGET_045_TheStubServesAV2Feed: the v2 face answers the service document, the feed of ManyVersionsID in pages of
// V2PageSize joined by skiptoken next links and holding every version once, entries without d:Id that name the ID in the title, a
// package whose address redirects to the content host and whose bytes have the announced SHA-512, a wrong one under BadDigest, and
// an empty feed for an ID it does not have. Milliseconds, about 200 entries of a few hundred bytes.
func TestR_NUGET_045_TheStubServesAV2Feed(t *testing.T) {
	f := newFixture(t, Config{})
	if base, err := odata.ReadService(f.get(f.api+"/api/v2/").body, 1<<16); err != nil || base != f.api+"/api/v2/" {
		t.Fatalf("service document: %q %v", base, err)
	}
	seen := map[string]bool{}
	var first odata.UpstreamEntry
	next, pages := f.api+"/api/v2/FindPackagesById()?id='"+ManyVersionsID+"'&semVerLevel=2.0.0", 0
	for next != "" {
		r := f.get(next)
		feed, err := odata.ReadFeed(r.body, 1<<20, 1000, nil)
		if r.status != http.StatusOK || err != nil {
			t.Fatalf("page %d: %d %v", pages, r.status, err)
		}
		if len(feed.Entries) > V2PageSize {
			t.Fatalf("page %d holds %d entries", pages, len(feed.Entries))
		}
		for _, e := range feed.Entries {
			if e.Title != ManyVersionsID || e.Value("Id") != "" || seen[e.Value("Version")] {
				t.Fatalf("entry %q %q %q", e.Title, e.Value("Id"), e.Value("Version"))
			}
			seen[e.Value("Version")] = true
		}
		if pages == 0 {
			first = feed.Entries[0]
		}
		next, pages = feed.Next, pages+1
	}
	if len(seen) != ManyVersions || pages != (ManyVersions+V2PageSize-1)/V2PageSize {
		t.Fatalf("%d versions in %d pages", len(seen), pages)
	}
	if c := f.counts().V2Feeds(ManyVersionsID); c != pages {
		t.Errorf("counted %d feed requests, want %d", c, pages)
	}

	pkg := f.get(first.ContentSrc)
	sum := sha512.Sum512(pkg.body)
	if pkg.status != http.StatusOK || base64.StdEncoding.EncodeToString(sum[:]) != first.Value("PackageHash") {
		t.Fatalf("the package of %s: %d, hash %s", first.ContentSrc, pkg.status, first.Value("PackageHash"))
	}
	if c := f.counts(); c.V2Packages(ManyVersionsID) != 1 || c.Nupkgs(ManyVersionsID) != 1 {
		t.Errorf("the package was not redirected to the flat container: %s", c.Summary())
	}

	if err := f.stub.SetMode(Mode{BadDigest: []string{ManyVersionsID}}); err != nil {
		t.Fatal(err)
	}
	bad, _ := odata.ReadFeed(f.get(f.api+"/api/v2/FindPackagesById()?id='"+ManyVersionsID+"'").body, 1<<20, 1000, nil)
	if len(bad.Entries) == 0 || bad.Entries[0].Value("PackageHash") == first.Value("PackageHash") {
		t.Error("BadDigest announces the package's own hash")
	}

	one := f.get(f.api + "/api/v2/Packages(Id='" + strings.ToLower(ManyVersionsID) + "',Version='" + first.Value("Version") + "')")
	if e, _, err := odata.ReadEntry(one.body, 1<<16, nil); one.status != http.StatusOK || err != nil || e.Title != ManyVersionsID ||
		e.Value("Version") != first.Value("Version") || e.ContentSrc != first.ContentSrc || f.counts().V2Entries(ManyVersionsID) != 1 {
		t.Errorf("the entry of one version: %d %v %s", one.status, err, one.body)
	}
	if none := f.get(f.api + "/api/v2/Packages(Id='" + ManyVersionsID + "',Version='99.0.0')"); none.status != http.StatusNotFound {
		t.Errorf("the entry of a version the stub does not have: %d", none.status)
	}

	empty := f.get(f.api + "/api/v2/FindPackagesById()?id='no.such.package'")
	if feed, err := odata.ReadFeed(empty.body, 1<<20, 10, nil); empty.status != http.StatusOK || err != nil || len(feed.Entries) != 0 ||
		!strings.Contains(empty.header.Get("Content-Type"), "atom") {
		t.Errorf("an unknown ID: %d %v %s", empty.status, err, empty.body)
	}
}

// TestR_NUGET_045_TheStubsV2SearchCapsItsPages: Search() answers the newest version of every matching package with the count of all,
// at most V2PageSize entries whatever $top asks, and a next link while more follow, as the galleries answer it. Milliseconds, about
// 50 entries of a few hundred bytes.
func TestR_NUGET_045_TheStubsV2SearchCapsItsPages(t *testing.T) {
	f := newFixture(t, Config{})
	r := f.get(f.api + "/api/v2/Search()?searchTerm='contoso.core'&$skip=10&$top=100&$inlinecount=allpages")
	feed, err := odata.ReadFeed(r.body, 1<<20, 1000, nil)
	if r.status != http.StatusOK || err != nil || !feed.HasCount || feed.Count != 18 || len(feed.Entries) != 8 || feed.Next != "" {
		t.Fatalf("a search of 18 packages from 10: %d %v count %d, %d entries, next %q", r.status, err, feed.Count, len(feed.Entries), feed.Next)
	}
	if e := feed.Entries[0]; !strings.HasPrefix(e.Title, "Contoso.Core.") || e.Value("PackageHash") == "" {
		t.Errorf("entry %q %v", e.Title, e.Value("PackageHash"))
	}
	r = f.get(f.api + "/api/v2/Search()?searchTerm='contoso'&$top=100")
	if feed, err = odata.ReadFeed(r.body, 1<<20, 1000, nil); err != nil || len(feed.Entries) != V2PageSize || feed.Next == "" || feed.HasCount {
		t.Errorf("a capped page: %v, %d entries, next %q, count %v", err, len(feed.Entries), feed.Next, feed.HasCount)
	}
	if c := f.counts().V2Searches(); c != 2 {
		t.Errorf("counted %d searches, want 2", c)
	}
}

// TestR_NUGET_052_TheStubServesAPowerShellModule: a version published as a module through the control API is an archive with the
// module's manifest and script at its root and the tag PSModule, served through the v2 face; a module's version has no label, a
// module takes no dependencies, a package stays what it was published as, and a search by tag finds the module alone. Milliseconds, two archives of about 1 KiB.
func TestR_NUGET_052_TheStubServesAPowerShellModule(t *testing.T) {
	f := newFixture(t, Config{ControlToken: "s3cret"})
	auth := map[string]string{"Authorization": "Bearer s3cret"}
	post := func(body string) int {
		t.Helper()
		return f.do(http.MethodPost, f.api+"/-/stub/publish", auth, strings.NewReader(body)).status
	}
	if s := post(`{"name":"Northwind.Tools","version":"1.2.0","module":true}`); s != http.StatusNoContent {
		t.Fatalf("publish of a module: %d", s)
	}
	feed, err := odata.ReadFeed(f.get(f.api+"/api/v2/FindPackagesById()?id='Northwind.Tools'").body, 1<<20, 10, nil)
	if err != nil || len(feed.Entries) != 1 {
		t.Fatalf("the module's feed: %v %+v", err, feed.Entries)
	}
	pkg := f.get(feed.Entries[0].ContentSrc)
	zr, err := zip.NewReader(bytes.NewReader(pkg.body), int64(len(pkg.body)))
	if pkg.status != http.StatusOK || err != nil {
		t.Fatalf("the module's package: %d %v", pkg.status, err)
	}
	files := map[string]string{}
	for _, zf := range zr.File {
		rc, err := zf.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		files[zf.Name] = string(b)
	}
	fn := ModuleFunction("Northwind.Tools")
	if fn != "Get-NorthwindTools" ||
		!strings.Contains(files["Northwind.Tools.psd1"], "ModuleVersion = '1.2.0'") ||
		!strings.Contains(files["Northwind.Tools.psd1"], "FunctionsToExport = @('"+fn+"')") ||
		files["Northwind.Tools.psm1"] != "function "+fn+" { 'Northwind.Tools 1.2.0' }\n" ||
		!strings.Contains(files["Northwind.Tools.nuspec"], "<tags>PSModule</tags>") {
		t.Fatalf("the module's files: %q", files)
	}
	for name := range files {
		if strings.HasPrefix(name, "lib/") {
			t.Errorf("a module holds a library: %s", name)
		}
	}
	if got := feed.Entries[0].Value("Tags"); got != "PSModule" {
		t.Errorf("the module's entry has the tags %q", got)
	}
	// A search by tag answers the modules alone, as Find-PSResource -Tag asks for them.
	for filter, want := range map[string]int{
		"IsLatestVersion and substringof('PSModule', Tags) eq true":                                        1,
		"IsLatestVersion and substringof('PSModule', Tags) eq true and substringof('other', Tags) eq true": 0,
	} {
		found, err := odata.ReadFeed(f.get(f.api+"/api/v2/Search()?$filter="+url.QueryEscape(filter)+"&searchTerm=''&$top=6000").body, 1<<20, 100, nil)
		if err != nil || len(found.Entries) != want || (want == 1 && found.Entries[0].Title != "Northwind.Tools") {
			t.Errorf("a search with %s: %v %d entries, want %d", filter, err, len(found.Entries), want)
		}
	}

	for body, want := range map[string]int{
		`{"name":"Northwind.Tools","version":"2.0.0-beta.1","module":true}`:                                  http.StatusBadRequest,
		`{"name":"Northwind.Other","version":"1.0.0","module":true,"dependencies":{"Contoso.Util":"2.0.0"}}`: http.StatusBadRequest,
		`{"name":"Northwind.Tools","version":"1.3.0"}`:                                                       http.StatusBadRequest,
		`{"name":"` + UtilID + `","version":"9.0.0","module":true}`:                                          http.StatusBadRequest,
	} {
		if s := post(body); s != want {
			t.Errorf("%s: %d, want %d", body, s, want)
		}
	}
}
