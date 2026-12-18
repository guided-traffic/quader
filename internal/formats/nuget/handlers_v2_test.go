package nuget

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/nuget/nugettest"
	"github.com/guided-traffic/quader/internal/formats/nuget/odata"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/formats/nuget/version"
)

// TestR_NUGET_040_TheV2Routes: every row of R-NUGET-040's table reaches its route with the ID and the version in their normal
// forms, a method the resource does not take answers 405 with the methods it does, and every other path below the v2 root, the
// requests no client of R-NUGET-052 sends among them, answers 404 nuget_unknown_path.
func TestR_NUGET_040_TheV2Routes(t *testing.T) {
	f := New()
	key := formats.Params{"id": "acme.widgets", "version": "1.2.3"}
	for _, c := range []struct {
		method, path, route string
		params              formats.Params
	}{
		{http.MethodGet, "v2", routeV2Service, formats.Params{}},
		{http.MethodGet, "v2/", routeV2Service, formats.Params{}},
		{http.MethodHead, "v2/", routeV2Service, formats.Params{}},
		{http.MethodGet, "v2/$metadata", routeV2Metadata, formats.Params{}},
		{http.MethodGet, "v2/Packages(Id='Acme.Widgets',Version='1.2.3.0')", routeV2Entry, key},
		{http.MethodGet, "v2/Packages(Id=%27acme.widgets%27,Version=%271.2.3%27)", routeV2Entry, key},
		{http.MethodGet, "v2/FindPackagesById()", routeV2FindByID, formats.Params{}},
		{http.MethodGet, "v2/FindPackagesById", routeV2FindByID, formats.Params{}},
		{http.MethodGet, "v2/Search()", routeV2Search, formats.Params{}},
		{http.MethodGet, "v2/Packages()", routeV2Packages, formats.Params{}},
		{http.MethodGet, "v2/Packages", routeV2Packages, formats.Params{}},
		{http.MethodGet, "v2/package/Acme.Widgets/1.2.3.0", routeV2Download, key},
		{http.MethodHead, "v2/package/acme.widgets/1.2.3", routeV2Download, key},
		{http.MethodPut, "v2", routeV2Push, formats.Params{}},
		{http.MethodPut, "v2/", routeV2Push, formats.Params{}},
		{http.MethodPut, "v2/package", routeV2Push, formats.Params{}},
		{http.MethodPut, "v2/package/", routeV2Push, formats.Params{}},
		{http.MethodDelete, "v2/Acme.Widgets/1.2.3.0", routeV2Delete, key},
	} {
		t.Run(c.method+" "+c.path, func(t *testing.T) {
			r, p, err := f.Match(c.method, c.path)
			if err != nil {
				t.Fatalf("Match: %v", err)
			}
			if r.Name != c.route || !reflect.DeepEqual(p, c.params) {
				t.Errorf("route %s %v, want %s %v", r.Name, p, c.route, c.params)
			}
		})
	}
	for _, c := range []struct {
		method, path string
		allow        []string
	}{
		{http.MethodDelete, "v2/", []string{"GET", "HEAD", "PUT"}},
		{http.MethodGet, "v2/package", []string{"PUT"}},
		{http.MethodPost, "v2/acme.widgets/1.2.3", []string{"DELETE"}},
		{http.MethodPut, "v2/acme.widgets/1.2.3", []string{"DELETE"}},
		{http.MethodPost, "v2/Search()", []string{"GET", "HEAD"}},
		{http.MethodDelete, "v2/package/acme.widgets/1.2.3", []string{"GET", "HEAD"}},
	} {
		t.Run("405 "+c.method+" "+c.path, func(t *testing.T) {
			_, _, err := f.Match(c.method, c.path)
			e, ok := errs.As(err)
			if !ok || e.Kind != errs.MethodNotAllowed || !reflect.DeepEqual(e.Allow, c.allow) {
				t.Fatalf("Match = %v (Allow %v), want 405 with %v", err, e.Allow, c.allow)
			}
		})
	}
	for _, p := range []string{
		"v2/GetUpdates()", "v2/Packages()/$count", "v2/Search()/$count", "v2/api/v2", "v2/api/v2/package", "v2/FindPackagesById()/",
		"v2/package/acme.widgets/1.2.3/extra", "v2/Packages(Id='acme.widgets')", "v2/$batch", "v1/FindPackagesById()", "api/v2/Search()",
	} {
		t.Run("404 "+p, func(t *testing.T) {
			_, _, err := f.Match(http.MethodGet, p)
			if e, ok := errs.As(err); !ok || e.Kind != errs.NotFound || e.Code != errs.CodeNuGetUnknownPath {
				t.Fatalf("Match(%q) = %v, want 404 nuget_unknown_path", p, err)
			}
		})
	}
}

const v2FeedOfMain = "https://quader.test/api/nuget/it/main/v2"

// TestR_NUGET_040_TheServiceDocumentAndTheMetadataAreServedWithAValidator: both spellings of the root answer the same service
// document, whose base is the repository's v2 feed; $metadata is the leaf's EDMX; each carries its type and a weak validator that
// answers a repeated request 304, and HEAD sends the headers alone.
func TestR_NUGET_040_TheServiceDocumentAndTheMetadataAreServedWithAValidator(t *testing.T) {
	h := newHost(t, formattest.HostOptions{})
	first := get(t, h, http.MethodGet, "v2")
	if first.Code != http.StatusOK || first.Header().Get("Content-Type") != odata.ContentTypeXML ||
		!strings.Contains(first.Body.String(), `xml:base="`+v2FeedOfMain+`/"`) {
		t.Fatalf("status %d, type %q: %s", first.Code, first.Header().Get("Content-Type"), first.Body.String())
	}
	if again := get(t, h, http.MethodGet, "v2/"); again.Body.String() != first.Body.String() || again.Header().Get("ETag") != first.Header().Get("ETag") {
		t.Errorf("v2/ differs from v2")
	}
	meta := get(t, h, http.MethodGet, "v2/$metadata")
	if meta.Code != http.StatusOK || !bytes.Equal(meta.Body.Bytes(), odata.MetadataDocument()) || meta.Header().Get("Content-Type") != odata.ContentTypeXML {
		t.Errorf("$metadata: status %d, type %q", meta.Code, meta.Header().Get("Content-Type"))
	}
	for _, r := range []*formattest.Response{first, meta} {
		etag := r.Header().Get("ETag")
		if !strings.HasPrefix(etag, `W/"`) {
			t.Fatalf("ETag %q", etag)
		}
	}
	notModified := get(t, h, http.MethodGet, "v2/$metadata", func(r *http.Request) { r.Header.Set("If-None-Match", meta.Header().Get("ETag")) })
	if notModified.Code != http.StatusNotModified || notModified.Body.Len() != 0 {
		t.Errorf("If-None-Match: status %d, %d bytes", notModified.Code, notModified.Body.Len())
	}
	head := get(t, h, http.MethodHead, "v2")
	if head.Code != http.StatusOK || head.Body.Len() != 0 || head.Header().Get("Content-Length") != strconv.Itoa(first.Body.Len()) {
		t.Errorf("HEAD: status %d, %d bytes, Content-Length %q", head.Code, head.Body.Len(), head.Header().Get("Content-Length"))
	}
}

// v2Version is a version of the v2 fixture.
type v2Version struct {
	id, version string
	unlisted    bool
	title, tags string
	downloads   int64
}

// v2Fixture is three IDs of a few versions: Acme.Widgets with a release, a later release, a pre-release, an unlisted higher
// release and a SemVer 2.0.0 pre-release; Acme.Core with one release; Other.Tool with one release tagged as a PowerShell module.
var v2Fixture = []v2Version{
	{id: "Acme.Widgets", version: "1.0.0", title: "Widgets", tags: "widgets json", downloads: 3},
	{id: "Acme.Widgets", version: "1.2.3", title: "Widgets", tags: "widgets json", downloads: 5},
	{id: "Acme.Widgets", version: "2.0.0-rc", title: "Widgets", tags: "widgets json", downloads: 1},
	{id: "Acme.Widgets", version: "2.5.0-beta.1", title: "Widgets", tags: "widgets json"},
	{id: "Acme.Widgets", version: "3.0.0", unlisted: true, title: "Widgets", tags: "widgets json", downloads: 2},
	{id: "Acme.Core", version: "1.0.0", title: "Core", tags: "core"},
	{id: "Other.Tool", version: "0.1.0", title: "Other Tool", tags: "PSModule cli", downloads: 7},
}

// seedV2 stores the versions on the twin, version ids from 1, each with a .nupkg of 2 KiB.
func seedV2(t *testing.T, h *formattest.Host, st *nugettest.Store, versions ...v2Version) {
	t.Helper()
	repo := h.Ref().ID
	if st.Downloads == nil {
		st.Downloads = map[int64]int64{}
	}
	for i, s := range versions {
		v, vid := version.MustParse(s.version), int64(i+1)
		lowerID, lowerVersion := strings.ToLower(s.id), v.URLForm()
		tags := `"` + strings.Join(strings.Fields(s.tags), `","`) + `"`
		st.Seed(rows.VersionInput{
			RepoID: repo, VersionID: vid, LowerID: lowerID, DeclaredID: s.id, OriginalVersion: s.version, LowerVersion: lowerVersion,
			FullVersion: v.FullNormalized(), SortKey: v.SortKey(), IsPrerelease: v.IsPrerelease(), IsSemver2: v.IsSemver2(),
			PublishedAt: time.Date(2026, 12, 1, 9, i, 0, 0, time.UTC), Title: s.title, Tags: s.tags, Description: s.title + " for tests",
			PackageTypes: []string{"dependency"}, Origin: rows.OriginPush, SHA512: bytes.Repeat([]byte{byte(vid)}, 64),
			Files: []rows.File{{Path: NupkgPath(lowerID, lowerVersion), SHA256: strings.Repeat("0", 63) + strconv.Itoa(i), Size: 2048}},
			Metadata: []byte(`{"title":"` + s.title + `","description":"` + s.title + ` for tests","tags":[` + tags + `],"authors":"Acme",` +
				`"owners":"acme-team","projectSourceUrl":"https://example.com/src"}`),
		})
		st.Downloads[vid] = s.downloads
		if s.unlisted {
			if _, err := st.SetListed(context.Background(), nil, rows.ListingInput{VersionID: vid, LowerID: lowerID, LowerVersion: lowerVersion}); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// v2Host is a local repository holding the v2 fixture, read by a caller with the scope given.
func v2Host(t *testing.T, scope formats.ReadScope) *formattest.Host {
	t.Helper()
	st := nugettest.New()
	h := newHost(t, formattest.HostOptions{Data: st, Resolver: resolverFake{scope: scope}})
	seedV2(t, h, st, v2Fixture...)
	return h
}

// v2Doc is a feed or an entry as a client reads it: the count, the next link and each entry's properties by name, "<null>" for one
// written m:null, and "@src" for the address of its content.
type v2Doc struct {
	count, next string
	entries     []map[string]string
}

const (
	nsAtomTest     = "http://www.w3.org/2005/Atom"
	nsDataTest     = "http://schemas.microsoft.com/ado/2007/08/dataservices"
	nsMetadataTest = "http://schemas.microsoft.com/ado/2007/08/dataservices/metadata"
)

func readV2(t *testing.T, body []byte) v2Doc {
	t.Helper()
	dec := xml.NewDecoder(bytes.NewReader(body))
	var (
		doc v2Doc
		cur map[string]string
	)
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return doc
		}
		if err != nil {
			t.Fatalf("%v: %s", err, body)
		}
		switch el := tok.(type) {
		case xml.StartElement:
			attr := func(name string) string {
				for _, a := range el.Attr {
					if a.Name.Local == name {
						return a.Value
					}
				}
				return ""
			}
			switch {
			case el.Name.Space == nsAtomTest && el.Name.Local == "entry":
				cur = map[string]string{}
			case el.Name.Space == nsMetadataTest && el.Name.Local == "count":
				if err := dec.DecodeElement(&doc.count, &el); err != nil {
					t.Fatal(err)
				}
			case el.Name.Space == nsAtomTest && el.Name.Local == "link" && cur == nil && attr("rel") == "next":
				doc.next = attr("href")
			case el.Name.Space == nsAtomTest && el.Name.Local == "content" && cur != nil:
				cur["@src"] = attr("src")
			case el.Name.Space == nsDataTest && cur != nil:
				var v struct {
					Null string `xml:"http://schemas.microsoft.com/ado/2007/08/dataservices/metadata null,attr"`
					Text string `xml:",chardata"`
				}
				if err := dec.DecodeElement(&v, &el); err != nil {
					t.Fatal(err)
				}
				cur[el.Name.Local] = v.Text
				if v.Null == "true" {
					cur[el.Name.Local] = "<null>"
				}
			}
		case xml.EndElement:
			if el.Name.Space == nsAtomTest && el.Name.Local == "entry" {
				doc.entries = append(doc.entries, cur)
				cur = nil
			}
		}
	}
}

// v2Query sends a query and reads its answer, failing on any status but 200.
func v2Query(t *testing.T, h *formattest.Host, path, query string) v2Doc {
	t.Helper()
	r := get(t, h, http.MethodGet, path, func(r *http.Request) { r.URL.RawQuery = query })
	if r.Code != http.StatusOK {
		t.Fatalf("GET %s?%s: status %d: %s", path, query, r.Code, r.Body.String())
	}
	if ct := r.Header().Get("Content-Type"); ct != odata.ContentTypeAtom || r.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("Content-Type %q, Cache-Control %q", ct, r.Header().Get("Cache-Control"))
	}
	return readV2(t, r.Body.Bytes())
}

// entriesOf lists the entries as "<Id> <Version>".
func entriesOf(d v2Doc) []string {
	out := make([]string, len(d.entries))
	for i, e := range d.entries {
		out[i] = e["Id"] + " " + e["Version"]
	}
	return out
}

// TestR_NUGET_042_TheAnswersOfALocalRepository: each function answers the versions R-NUGET-042 names, in its order, with the
// latest flags over the versions the request may see (R-NUGET-041), from the forms the clients of R-NUGET-052 send.
func TestR_NUGET_042_TheAnswersOfALocalRepository(t *testing.T) {
	h := v2Host(t, allScope())
	for _, c := range []struct {
		name, path, query string
		want              []string
		count             string
	}{
		{
			"FindPackagesById: every version newest first, the unlisted one included, SemVer 2 hidden", "v2/FindPackagesById()",
			"id='Acme.Widgets'&$inlinecount=allpages",
			[]string{"Acme.Widgets 3.0.0", "Acme.Widgets 2.0.0-rc", "Acme.Widgets 1.2.3", "Acme.Widgets 1.0.0"},
			"4",
		},
		{
			"FindPackagesById with semVerLevel 2.0.0 and any casing of the ID", "v2/FindPackagesById", "id='ACME.widgets'&semVerLevel=2.0.0",
			[]string{"Acme.Widgets 3.0.0", "Acme.Widgets 2.5.0-beta.1", "Acme.Widgets 2.0.0-rc", "Acme.Widgets 1.2.3", "Acme.Widgets 1.0.0"},
			"",
		},
		{"FindPackagesById of an unknown ID is an empty feed", "v2/FindPackagesById()", "id='Nobody.Here'&$inlinecount=allpages", nil, "0"},
		{"FindPackagesById of a text that is no ID is an empty feed", "v2/FindPackagesById()", "id='a..b'", nil, ""},
		{
			"PSResourceGet's latest of an ID", "v2/FindPackagesById()",
			"$filter=Id eq 'Acme.Widgets' and IsLatestVersion eq true&$inlinecount=allpages&id='Acme.Widgets'",
			[]string{"Acme.Widgets 1.2.3"},
			"1",
		},
		{
			"PSResourceGet's range", "v2/FindPackagesById()",
			"$filter=NormalizedVersion ge '1.0.0' and NormalizedVersion lt '3.0.0' and IsPrerelease eq false and Id eq 'Acme.Widgets'" +
				"&$inlinecount=allpages&$skip=0&$orderby=NormalizedVersion desc&id='Acme.Widgets'",
			[]string{"Acme.Widgets 1.2.3", "Acme.Widgets 1.0.0"},
			"2",
		},
		{"an ID of the $filter that is not the id names nothing", "v2/FindPackagesById()", "$filter=Id eq 'Acme.Core'&id='Acme.Widgets'", nil, ""},
		{
			"Packages: the latest of every ID in ID order", "v2/Packages()", "$filter=IsLatestVersion&$inlinecount=allpages",
			[]string{"Acme.Core 1.0.0", "Acme.Widgets 1.2.3", "Other.Tool 0.1.0"},
			"3",
		},
		{
			"Packages: Chocolatey's exact form", "v2/Packages()", "$filter=(tolower(Id) eq 'acme.widgets') and IsLatestVersion&semVerLevel=2.0.0",
			[]string{"Acme.Widgets 1.2.3"},
			"",
		},
		{
			"Packages: the listed versions only", "v2/Packages", "$filter=Id eq 'Acme.Widgets'&$orderby=NormalizedVersion",
			[]string{"Acme.Widgets 1.0.0", "Acme.Widgets 1.2.3", "Acme.Widgets 2.0.0-rc"},
			"",
		},
		{
			"Packages: Chocolatey's fallback search", "v2/Packages()",
			"$filter=((((Id ne null) and substringof('acme',tolower(Id))) or ((Description ne null) and substringof('acme',tolower(Description)))) or " +
				"((Tags ne null) and substringof(' acme ',tolower(Tags)))) and IsLatestVersion&$orderby=Id&$skip=0&$top=30&semVerLevel=2.0.0",
			[]string{"Acme.Core 1.0.0", "Acme.Widgets 1.2.3"},
			"",
		},
		{
			"Search: a word, releases only", "v2/Search()",
			"$filter=IsLatestVersion&searchTerm='widgets'&targetFramework=''&includePrerelease=false&$skip=0&$top=30",
			[]string{"Acme.Widgets 1.2.3"},
			"",
		},
		{
			"Search: the absolute latest with pre-releases", "v2/Search()",
			"$filter=IsAbsoluteLatestVersion&$orderby=Id&searchTerm='acme'&targetFramework=''&includePrerelease=true&$skip=0&$top=30&semVerLevel=2.0.0",
			[]string{"Acme.Core 1.0.0", "Acme.Widgets 2.5.0-beta.1"},
			"",
		},
		{
			"Search: a tag names a tag equal to it", "v2/Search()", "$filter=IsLatestVersion&searchTerm='tag:psmodule'&$inlinecount=allpages&$skip=0&$top=6000",
			[]string{"Other.Tool 0.1.0"},
			"1",
		},
		{"Search: a tag is no part of a tag", "v2/Search()", "$filter=IsLatestVersion&searchTerm='tag:psmod'&$inlinecount=allpages", nil, "0"},
		{
			"Search: without a searchTerm, PSResourceGet's wildcard", "v2/Search()",
			"$filter=IsLatestVersion and startswith(Id, 'Acme')&$inlinecount=allpages&$skip=0&$top=100",
			[]string{"Acme.Core 1.0.0", "Acme.Widgets 1.2.3"},
			"2",
		},
		{
			"Search: tags compared by substringof", "v2/Search()",
			"$filter=IsLatestVersion and substringof('PSModule', Tags) eq true&$inlinecount=allpages&$skip=0&$top=6000",
			[]string{"Other.Tool 0.1.0"},
			"1",
		},
		{
			"$skip and $top cut the ordered answer", "v2/Packages()", "$orderby=Id desc&$skip=1&$top=2&$inlinecount=allpages",
			[]string{"Acme.Widgets 1.0.0", "Acme.Widgets 1.2.3"},
			"5",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := v2Query(t, h, c.path, c.query)
			if got := entriesOf(d); !slices.Equal(got, c.want) && (len(got) > 0 || len(c.want) > 0) {
				t.Errorf("entries %v, want %v", got, c.want)
			}
			if d.count != c.count {
				t.Errorf("m:count %q, want %q", d.count, c.count)
			}
			if d.next != "" {
				t.Errorf("a next link on an answer that is whole or whose client pages: %s", d.next)
			}
		})
	}
}

// TestR_NUGET_041_AnEntryOfALocalVersion: an entry holds the version's stored facts (the owners and a Chocolatey address of its
// metadata among them), the latest flags, the ID's and the version's download counts, the hash and size of its stored package, the
// listing of an unlisted version, and the absolute addresses of the feed.
func TestR_NUGET_041_AnEntryOfALocalVersion(t *testing.T) {
	h := v2Host(t, allScope())
	d := v2Query(t, h, "v2/FindPackagesById()", "id='acme.widgets'")
	byVersion := map[string]map[string]string{}
	for _, e := range d.entries {
		byVersion[e["NormalizedVersion"]] = e
	}
	e := byVersion["1.2.3"]
	for k, want := range map[string]string{
		"Id": "Acme.Widgets", "Title": "Widgets", "Owners": "acme-team", "ProjectSourceUrl": "https://example.com/src", "Tags": "widgets json",
		"IsLatestVersion": "true", "IsAbsoluteLatestVersion": "false", "Listed": "true", "IsPrerelease": "false",
		"DownloadCount": "11", "VersionDownloadCount": "5", "PackageHashAlgorithm": "SHA512", "PackageSize": "2048",
		"PackageHash": base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{2}, 64)), "LastEdited": "<null>",
		"@src": v2FeedOfMain + "/package/Acme.Widgets/1.2.3",
	} {
		if e[k] != want {
			t.Errorf("1.2.3: %s = %q, want %q", k, e[k], want)
		}
	}
	if pre := byVersion["2.0.0-rc"]; pre["IsAbsoluteLatestVersion"] != "true" || pre["IsLatestVersion"] != "false" || pre["IsPrerelease"] != "true" {
		t.Errorf("2.0.0-rc: %v", pre)
	}
	if un := byVersion["3.0.0"]; un["Listed"] != "false" || !strings.HasPrefix(un["Published"], "1900-01-01T00:00:00") || un["IsLatestVersion"] != "false" {
		t.Errorf("3.0.0: Listed %q, Published %q, IsLatestVersion %q", un["Listed"], un["Published"], un["IsLatestVersion"])
	}
}

// TestR_NUGET_042_OneVersionByItsKey: Packages(Id,Version) answers one entry in any casing and spelling, listed or not and of any
// SemVer level, and an unknown version 404 (Q-NUGET-222).
func TestR_NUGET_042_OneVersionByItsKey(t *testing.T) {
	h := v2Host(t, allScope())
	for path, want := range map[string]string{
		"v2/Packages(Id='ACME.Widgets',Version='1.2.3.0')":      "Acme.Widgets 1.2.3",
		"v2/Packages(Id='acme.widgets',Version='3.0.0')":        "Acme.Widgets 3.0.0",
		"v2/Packages(Id='acme.widgets',Version='2.5.0-beta.1')": "Acme.Widgets 2.5.0-beta.1",
	} {
		d := v2Query(t, h, path, "")
		if got := entriesOf(d); len(got) != 1 || got[0] != want {
			t.Errorf("%s: %v, want %s", path, got, want)
		}
	}
	for _, path := range []string{"v2/Packages(Id='acme.widgets',Version='9.9.9')", "v2/Packages(Id='nobody',Version='1.0.0')"} {
		if r := get(t, h, http.MethodGet, path); r.Code != http.StatusNotFound {
			t.Errorf("%s: status %d", path, r.Code)
		}
	}
	if r := get(t, h, http.MethodGet, "v2/Packages(Id='acme.widgets',Version='1.2.3')", func(r *http.Request) { r.URL.RawQuery = "$filter=IsLatestVersion" }); r.Code != http.StatusBadRequest ||
		!strings.Contains(r.Body.String(), "nuget_v2_query_unsupported") {
		t.Errorf("a $filter on one version: status %d: %s", r.Code, r.Body.String())
	}
}

// TestR_NUGET_042_WhatTheCallerMayNotReadIsNotThere: a version the read scope refuses is in no answer and no count, the latest
// flags and the ID's download count are those of the versions the caller may read, an ID the caller reads nothing of is an empty
// feed as an unknown ID is, and its versions answer 404 by their key; a caller who reads nothing gets empty feeds.
func TestR_NUGET_042_WhatTheCallerMayNotReadIsNotThere(t *testing.T) {
	scope := scopeFake{shape: formats.ReadRows, may: func(pkg, ver string) bool { return pkg != "other.tool" && ver != "1.2.3" }}
	h := v2Host(t, scope)
	d := v2Query(t, h, "v2/FindPackagesById()", "id='acme.widgets'&$filter=IsLatestVersion&$inlinecount=allpages")
	if got := entriesOf(d); !slices.Equal(got, []string{"Acme.Widgets 1.0.0"}) || d.count != "1" || d.entries[0]["DownloadCount"] != "6" {
		t.Errorf("entries %v, m:count %q, DownloadCount %q", got, d.count, d.entries[0]["DownloadCount"])
	}
	if d := v2Query(t, h, "v2/FindPackagesById()", "id='Other.Tool'&$inlinecount=allpages"); len(d.entries) != 0 || d.count != "0" {
		t.Errorf("an unreadable ID: %v, m:count %q", entriesOf(d), d.count)
	}
	if d := v2Query(t, h, "v2/Search()", "searchTerm='tool'&$inlinecount=allpages"); len(d.entries) != 0 || d.count != "0" {
		t.Errorf("a search for an unreadable ID: %v, m:count %q", entriesOf(d), d.count)
	}
	for _, path := range []string{"v2/Packages(Id='other.tool',Version='0.1.0')", "v2/Packages(Id='acme.widgets',Version='1.2.3')"} {
		if r := get(t, h, http.MethodGet, path); r.Code != http.StatusNotFound {
			t.Errorf("%s: status %d", path, r.Code)
		}
	}
	none := v2Host(t, scopeFake{shape: formats.ReadNone})
	if d := v2Query(t, none, "v2/Packages()", "$inlinecount=allpages"); len(d.entries) != 0 || d.count != "0" {
		t.Errorf("a caller who reads nothing: %v, m:count %q", entriesOf(d), d.count)
	}
}

// TestR_NUGET_042_AnAnswerWithoutTopPagesByANextLink: without $top an answer holds 100 entries and a next link that a client
// follows to the end, each entry once; with $top no link is written (Q-NUGET-221). 101 versions of one ID, in memory.
func TestR_NUGET_042_AnAnswerWithoutTopPagesByANextLink(t *testing.T) {
	st := nugettest.New()
	h := newHost(t, formattest.HostOptions{Data: st, Resolver: resolverFake{scope: allScope()}})
	many := make([]v2Version, 101)
	for i := range many {
		many[i] = v2Version{id: "Many.Versions", version: "1.0." + strconv.Itoa(i)}
	}
	seedV2(t, h, st, many...)
	first := v2Query(t, h, "v2/FindPackagesById()", "id='many.versions'&$inlinecount=allpages")
	if len(first.entries) != odata.DefaultPage || first.count != "101" || first.entries[0]["Version"] != "1.0.100" {
		t.Fatalf("%d entries, m:count %q, first %q", len(first.entries), first.count, first.entries[0]["Version"])
	}
	prefix := v2FeedOfMain + "/FindPackagesById()?"
	if !strings.HasPrefix(first.next, prefix) || !strings.Contains(first.next, "$skip=100") {
		t.Fatalf("next %q", first.next)
	}
	second := v2Query(t, h, "v2/FindPackagesById()", strings.TrimPrefix(first.next, prefix))
	if got := entriesOf(second); !slices.Equal(got, []string{"Many.Versions 1.0.0"}) || second.next != "" {
		t.Errorf("second page %v, next %q", got, second.next)
	}
	if d := v2Query(t, h, "v2/FindPackagesById()", "id='many.versions'&$top=2"); len(d.entries) != 2 || d.next != "" {
		t.Errorf("$top=2: %d entries, next %q", len(d.entries), d.next)
	}
}

// TestR_NUGET_042_ASearchTermBeyondTheSearchBoundsIs400: the searchTerm is held to R-NUGET-010's bounds of a query.
func TestR_NUGET_042_ASearchTermBeyondTheSearchBoundsIs400(t *testing.T) {
	h := v2Host(t, allScope())
	for name, term := range map[string]string{
		"too long":       strings.Repeat("a", 1025),
		"too many words": strings.TrimSpace(strings.Repeat("w ", 17)),
	} {
		r := get(t, h, http.MethodGet, "v2/Search()", func(r *http.Request) { r.URL.RawQuery = "searchTerm='" + strings.ReplaceAll(term, " ", "%20") + "'" })
		if r.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d: %s", name, r.Code, r.Body.String())
		}
	}
}

// TestR_NUGET_042_HeadAnswersTheHeadersOfTheGet: a HEAD of a query sends the headers of its GET and no body.
func TestR_NUGET_042_HeadAnswersTheHeadersOfTheGet(t *testing.T) {
	h := v2Host(t, allScope())
	set := func(r *http.Request) { r.URL.RawQuery = "id='acme.core'" }
	g := get(t, h, http.MethodGet, "v2/FindPackagesById()", set)
	hd := get(t, h, http.MethodHead, "v2/FindPackagesById()", set)
	if hd.Code != http.StatusOK || hd.Body.Len() != 0 || hd.Header().Get("Content-Length") == "" || hd.Header().Get("Content-Type") != g.Header().Get("Content-Type") {
		t.Errorf("HEAD: status %d, %d bytes, Content-Length %q", hd.Code, hd.Body.Len(), hd.Header().Get("Content-Length"))
	}
}

// TestR_NUGET_040_ARemoteOrVirtualQueryIsNotServedYet: the queries of a remote and a virtual repository answer 501 until their
// answers are built (R-NUGET-045, R-NUGET-047); the service document of either is served.
func TestR_NUGET_040_ARemoteOrVirtualQueryIsNotServedYet(t *testing.T) {
	for _, class := range []formats.Class{formats.Remote, formats.Virtual} {
		h := newHost(t, formattest.HostOptions{Class: class, Resolver: resolverFake{scope: allScope()}})
		if r := get(t, h, http.MethodGet, "v2/FindPackagesById()", func(r *http.Request) { r.URL.RawQuery = "id='a'" }); r.Code != http.StatusNotImplemented {
			t.Errorf("%s: status %d: %s", class, r.Code, r.Body.String())
		}
		if r := get(t, h, http.MethodGet, "v2/"); r.Code != http.StatusOK {
			t.Errorf("%s service document: status %d", class, r.Code)
		}
	}
}
