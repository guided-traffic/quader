package vsx

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/vsx/names"
	"github.com/guided-traffic/quader/internal/formats/vsx/query"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
)

// Open VSX's read API over rows (R-VSX-010): unit, in memory, the rows of a few versions and answers of a few kilobytes.

// restGet answers a GET of the path on the host.
func restGet(t *testing.T, h *formattest.Host, path string, hdr ...string) *formattest.Response {
	t.Helper()
	rq, err := h.NewRequest(context.Background(), http.MethodGet, path, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		rq.Header.Set(hdr[i], hdr[i+1])
	}
	return h.ServeRequest(rq, false)
}

// restDecode answers a GET of the path, which must be 200, decoded into v.
func restDecode(t *testing.T, h *formattest.Host, path string, v any) {
	t.Helper()
	resp := restGet(t, h, path)
	if resp.Code != http.StatusOK {
		t.Fatalf("GET %s: status %d: %s", path, resp.Code, resp.Body)
	}
	if err := json.Unmarshal(resp.Body.Bytes(), v); err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
}

// restWire is an object as a client decodes it: allVersions a map.
type restWire struct {
	restObject
	AllVersions map[string]string `json:"allVersions"`
}

// keysOf are the keys of a JSON object in the order the body writes them.
func keysOf(t *testing.T, raw json.RawMessage) []string {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	if _, err := dec.Token(); err != nil {
		t.Fatal(err)
	}
	var out []string
	for dec.More() {
		k, err := dec.Token()
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, k.(string))
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// TestR_VSX_010_AnObjectIsRenderedFromTheRows renders the versions of an extension as Open VSX's ExtensionJson: the upstream's spelling,
// versionAlias and allVersions in Open VSX's order, the files the rows and the URL map list, every URL Quader's.
func TestR_VSX_010_AnObjectIsRenderedFromTheRows(t *testing.T) {
	l := listedRows()
	kept := newest(l.Versions)
	readme := location{ext: folded(l), version: "2.0.0", platform: "universal", kind: fileReadme}.stored()
	r := restRenderer{repo: repoBase, mapped: map[string]bool{readme: true}}
	o := r.object(l, kept, kept[0], objectOptions{links: true, downloads: true})
	body, err := json.Marshal(o)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		AllVersions json.RawMessage `json:"allVersions"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatal(err)
	}
	if got := keysOf(t, doc.AllVersions); !slices.Equal(got, []string{"latest", "pre-release", "2.0.0", "1.0.0"}) {
		t.Errorf("allVersions %v, want latest, pre-release, then the versions newest first", got)
	}
	if o.Namespace != "Acme" || o.Name != "Hello" || o.NamespaceDisplayName != "Acme Inc." || o.Repository != "https://git.example/hello" {
		t.Errorf("object %+v does not carry the upstream's spelling and facts", o)
	}
	if !slices.Equal(o.VersionAlias, []string{"latest", "pre-release"}) || !o.PreRelease || o.TargetPlatform != "universal" {
		t.Errorf("2.0.0: versionAlias %v, preRelease %v, platform %s", o.VersionAlias, o.PreRelease, o.TargetPlatform)
	}
	wantFiles := map[string]string{
		"download": repoBase + "api/Acme/Hello/2.0.0/file/Acme.Hello-2.0.0.vsix",
		"manifest": repoBase + "api/Acme/Hello/2.0.0/file/Acme.Hello-2.0.0.manifest",
		"readme":   repoBase + "api/Acme/Hello/2.0.0/file/Acme.Hello-2.0.0.readme",
	}
	if len(o.Files) != len(wantFiles) {
		t.Errorf("files %v, want %v: no .sha256 and no signature the upstream does not list", o.Files, wantFiles)
	}
	for k, v := range wantFiles {
		if o.Files[k] != v {
			t.Errorf("files[%s] = %q, want %q", k, o.Files[k], v)
		}
	}
	if o.Downloads["linux-x64"] != repoBase+"api/Acme/Hello/linux-x64/2.0.0/file/Acme.Hello-2.0.0@linux-x64.vsix" || len(o.Downloads) != 2 {
		t.Errorf("downloads %v", o.Downloads)
	}
	if len(o.Dependencies) != 1 || o.Dependencies[0] != (restReference{URL: repoBase + "api/acme/base", Namespace: "acme", Extension: "base"}) {
		t.Errorf("dependencies %+v", o.Dependencies)
	}
	if o.Engines["vscode"] != "^1.90.0" || o.URL != "" || !o.Downloadable {
		t.Errorf("engines %v, url %q, downloadable %v", o.Engines, o.URL, o.Downloadable)
	}
	old := r.object(l, kept, kept[2], objectOptions{tp: "universal", self: true})
	if old.VersionAlias == nil || len(old.VersionAlias) != 0 || old.AllVersions != nil || old.URL != repoBase+"api/Acme/Hello/1.0.0" {
		t.Errorf("1.0.0: versionAlias %#v, allVersions %v, url %q", old.VersionAlias, old.AllVersions, old.URL)
	}
	linux := r.object(l, kept, kept[1], objectOptions{tp: "linux-x64", links: true})
	if got := linux.AllVersions; len(got) != 3 || got[0].url != repoBase+"api/Acme/Hello/linux-x64/latest" || got[2].key != "2.0.0" {
		t.Errorf("allVersions of linux-x64 %v, want latest, pre-release and 2.0.0 below the platform", got)
	}
}

// TestR_VSX_010_TheParametersOfAQueryAreOpenVSXs reads a query's parameters as Open VSX reads them, and refuses one that names no
// extension (Q-VSX-55).
func TestR_VSX_010_TheParametersOfAQueryAreOpenVSXs(t *testing.T) {
	for _, c := range []struct {
		query string
		v2    bool
		want  restQuery
		code  string
	}{
		{query: "extensionId=Kit.Core", v2: true, want: restQuery{all: allLinks, size: querySize}},
		{query: "extensionId=kit.core", want: restQuery{all: allFalse, size: querySize}},
		{
			query: "namespaceName=kit&extensionName=core&includeAllVersions=true&size=5&offset=10&targetPlatform=linux-x64", v2: true,
			want: restQuery{all: allTrue, size: 5, offset: 10, tp: "linux-x64"},
		},
		{query: "extensionId=kit.core&extensionVersion=1.2.0&includeAllVersions=true", v2: true, want: restQuery{all: allLinks, size: querySize, version: "1.2.0"}},
		{query: "extensionId=kit.core&includeAllVersions=true", want: restQuery{all: allTrue, size: querySize}},
		{query: "extensionId=kit.core&size=1000", want: restQuery{all: allFalse, size: queryPage}},
		{query: "extensionUuid=" + names.ExtensionUUID(names.ID{Namespace: "kit", Name: "core"}), v2: true, want: restQuery{all: allLinks, size: querySize}},
		{query: "namespaceName=kit", v2: true, code: errs.CodeInvalid},
		{query: "", v2: true, code: errs.CodeInvalid},
		{query: "extensionId=kit", v2: true, code: errs.CodeInvalid},
		{query: "extensionId=kit.core&namespaceName=other", v2: true, code: errs.CodeInvalid},
		{query: "extensionId=kit.core&extensionName=other", v2: true, code: errs.CodeInvalid},
		{query: "extensionId=kit.core&includeAllVersions=links", code: errs.CodeInvalid},
		{query: "extensionId=kit.core&includeAllVersions=all", v2: true, code: errs.CodeInvalid},
		{query: "extensionId=kit.core&size=1001", v2: true, code: errs.CodeInvalid},
		{query: "extensionId=kit.core&size=-1", v2: true, code: errs.CodeInvalid},
		{query: "extensionId=kit.core&offset=-1", v2: true, code: errs.CodeInvalid},
		{query: "extensionId=kit.core&offset=2147483647", want: restQuery{all: allFalse, size: querySize, offset: math.MaxInt32}},
		{query: "extensionId=kit.core&offset=2147483648", v2: true, code: errs.CodeInvalid},
		{query: "extensionId=kit.core&offset=9223372036854775807", code: errs.CodeInvalid},
		{query: "extensionId=kit.core&targetPlatform=linux-x65", v2: true, code: errs.CodeVSXInvalidPlatform},
		{query: "namespaceName=re!d&extensionName=core", v2: true, code: errs.CodeVSXInvalidName},
	} {
		q, _ := url.ParseQuery(c.query)
		got, err := parseRESTQuery(q, c.v2)
		if c.code != "" {
			if e, ok := errs.As(err); !ok || e.Code != c.code {
				t.Errorf("%s (v2 %v): %v, want %s", c.query, c.v2, err, c.code)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s (v2 %v): %v", c.query, c.v2, err)
			continue
		}
		if got.all != c.want.all || got.size != c.want.size || got.offset != c.want.offset || got.tp != c.want.tp || got.version != c.want.version {
			t.Errorf("%s (v2 %v) = %+v, want %+v", c.query, c.v2, got, c.want)
		}
	}
}

// TestR_VSX_010_AQuerySelectsVersionsInOpenVSXsOrder selects every version newest first, or the newest of each platform with universal
// first, of the version and the platform named.
func TestR_VSX_010_AQuerySelectsVersionsInOpenVSXsOrder(t *testing.T) {
	l := listedRows()
	l.Versions = append(l.Versions, rows.Version{Version: "1.0.0", Platform: "darwin-arm64"}, rows.Version{Version: "1.0.0", Platform: "alpine-x64"})
	kept := newest(l.Versions)
	keyed := func(vs []rows.Version) []string {
		var out []string
		for _, v := range vs {
			out = append(out, v.Version+"@"+v.Platform)
		}
		return out
	}
	for _, c := range []struct {
		q    restQuery
		want []string
	}{
		{restQuery{all: allTrue}, []string{"2.0.0@universal", "2.0.0@linux-x64", "1.0.0@universal", "1.0.0@alpine-x64", "1.0.0@darwin-arm64"}},
		{restQuery{all: allLinks}, []string{"2.0.0@universal", "1.0.0@alpine-x64", "1.0.0@darwin-arm64", "2.0.0@linux-x64"}},
		{restQuery{all: allFalse, version: "1.0.0"}, []string{"1.0.0@universal", "1.0.0@alpine-x64", "1.0.0@darwin-arm64"}},
		{restQuery{all: allTrue, tp: "linux-x64"}, []string{"2.0.0@linux-x64"}},
		{restQuery{all: allTrue, version: "3.0.0"}, nil},
	} {
		if got := keyed(c.q.selected(kept)); !slices.Equal(got, c.want) {
			t.Errorf("%+v selects %v, want %v", c.q, got, c.want)
		}
	}
}

// TestR_VSX_010_TheDocumentsAndQueriesAnswerFromTheRows asks a remote's extension documents and queries as Theia and ovsx ask them: the
// version a path names, a query by ID and by UUID, a page of every version, and what answers an empty page or 404.
func TestR_VSX_010_TheDocumentsAndQueriesAnswerFromTheRows(t *testing.T) {
	h := galleryHost(t, kitSearching(kitKept, kitRefused))
	var o restWire
	restDecode(t, h, "api/Kit/Core", &o)
	if o.Version != kitRefused || o.TargetPlatform != "universal" || o.Files["signature"] == "" || o.Files["publicKey"] == "" {
		t.Errorf("the extension's document %+v, want the newest version, universal and signed", o)
	}
	o = restWire{}
	restDecode(t, h, "api/kit/core/linux-x64/"+kitKept, &o)
	if o.Version != kitKept || o.TargetPlatform != "linux-x64" || o.Files["signature"] != "" {
		t.Errorf("the platform's version document %+v", o)
	}
	for _, p := range []string{"api/kit/core/pre-release", "api/kit/core/9.9.9", "api/kit/absent", "api/kit/core/win32-x64"} {
		if resp := restGet(t, h, p); resp.Code != http.StatusNotFound {
			t.Errorf("GET %s answered %d, want 404", p, resp.Code)
		}
	}
	type page struct {
		Offset, TotalSize int
		Extensions        []restWire
	}
	asked := func(query string, total int, want ...string) page {
		t.Helper()
		var p page
		restDecode(t, h, "api/v2/-/query?"+query, &p)
		var got []string
		for _, e := range p.Extensions {
			got = append(got, e.Version+"@"+e.TargetPlatform)
		}
		if p.TotalSize != total || !slices.Equal(got, want) {
			t.Errorf("query %s: totalSize %d, %v, want %d, %v", query, p.TotalSize, got, total, want)
		}
		return p
	}
	uuid := names.ExtensionUUID(names.ID{Namespace: kitNamespace, Name: kitName})
	asked("extensionUuid="+uuid, 2, kitRefused+"@universal", kitRefused+"@linux-x64")
	asked("extensionUuid="+uuid+"&namespaceUuid="+names.PublisherUUID(kitNamespace), 2, kitRefused+"@universal", kitRefused+"@linux-x64")
	asked("extensionUuid="+uuid+"&namespaceUuid="+names.PublisherUUID("other"), 0)
	asked("extensionUuid=00000000-0000-4000-8000-0000000000ff", 0)
	asked("extensionId=kit.absent", 0)
	p := asked("extensionId=kit.core&includeAllVersions=true&size=2&offset=1", 4, kitRefused+"@linux-x64", kitKept+"@universal")
	if p.Offset != 1 || p.Extensions[0].AllVersions != nil || p.Extensions[0].URL == "" {
		t.Errorf("a page of every version: offset %d, allVersions %v, url %q", p.Offset, p.Extensions[0].AllVersions, p.Extensions[0].URL)
	}
	p = asked("extensionId=kit.core&extensionVersion="+kitKept+"&includeAllVersions=true&targetPlatform=linux-x64", 1, kitKept+"@linux-x64")
	if len(p.Extensions[0].AllVersions) != 3 || len(p.Extensions[0].VersionAlias) != 0 {
		t.Errorf("a version named with every version asked: allVersions %v, versionAlias %v", p.Extensions[0].AllVersions, p.Extensions[0].VersionAlias)
	}
	asked("extensionId=kit.core&includeAllVersions=true&size=18&offset=2147483647", 4)
	if resp := restGet(t, h, "api/v2/-/query?extensionId=kit.core&offset=9223372036854775807"); resp.Code != http.StatusBadRequest ||
		!strings.Contains(resp.Body.String(), "offset: parameter must not exceed 2147483647") {
		t.Errorf("an offset near the largest integer answered %d: %s", resp.Code, resp.Body)
	}
	var v1 page
	restDecode(t, h, "api/-/query?extensionId=kit.core", &v1)
	if v1.TotalSize != 2 || v1.Extensions[0].AllVersions == nil || v1.Extensions[0].URL != "" {
		t.Errorf("the query of v1 %+v, want allVersions on every object and no url", v1)
	}
	resp := restGet(t, h, "api/kit/core")
	if again := restGet(t, h, "api/kit/core", "If-None-Match", resp.Header().Get("ETag")); again.Code != http.StatusNotModified {
		t.Errorf("If-None-Match answered %d", again.Code)
	}
	var version struct{ Version string }
	restDecode(t, h, "api/version", &version)
	if version.Version != registryVersion {
		t.Errorf("api/version %+v", version)
	}
}

// restVersionsWire is a list of versions as a client decodes it.
type restVersionsWire struct {
	Offset, TotalSize int
	Versions          json.RawMessage
}

// TestR_VSX_010_TheVersionsOfAnExtensionAreListedFromTheRows: api/<ns>/<ext>/versions lists each version once, newest first, with the URL
// of its document, and no alias; of a platform, those the platform has, below it; a page of size versions from offset; it reads
// no other document of the upstream than the extension's document reads. Unit, in memory, four versions.
func TestR_VSX_010_TheVersionsOfAnExtensionAreListedFromTheRows(t *testing.T) {
	up := kitSearching(kitKept, kitRefused)
	h := galleryHost(t, up)
	restDecode(t, h, "api/kit/core", &restWire{})
	document := up.Asked()
	list := func(path string, offset, total int, want ...string) {
		t.Helper()
		var p restVersionsWire
		restDecode(t, h, path, &p)
		if got := keysOf(t, p.Versions); p.Offset != offset || p.TotalSize != total || !slices.Equal(got, want) {
			t.Errorf("%s: offset %d, totalSize %d, versions %v, want %d, %d, %v", path, p.Offset, p.TotalSize, got, offset, total, want)
		}
	}
	list("api/Kit/Core/versions", 0, 2, kitRefused, kitKept)
	list("api/kit/core/linux-x64/versions", 0, 2, kitRefused, kitKept)
	list("api/kit/core/versions?size=1", 0, 2, kitRefused)
	list("api/kit/core/versions?size=1&offset=1", 1, 2, kitKept)
	list("api/kit/core/versions?offset=2147483647", math.MaxInt32, 2)
	list("api/kit/core/versions?size=0", 0, 2)
	list("api/kit/core/win32-x64/versions", 0, 0) // a platform the extension has no version for lists none
	var p struct{ Versions map[string]string }
	restDecode(t, h, "api/kit/core/linux-x64/versions", &p)
	if got := p.Versions[kitKept]; !strings.HasSuffix(got, "/api/kit/core/linux-x64/"+kitKept) {
		t.Errorf("the URL of the platform's version is %q", got)
	}
	for _, asked := range up.Asked() {
		if !slices.Contains(document, asked) {
			t.Errorf("a list reads %q, which the extension's document does not", asked)
		}
	}
	if resp := restGet(t, h, "api/kit/absent/versions"); resp.Code != http.StatusNotFound {
		t.Errorf("an extension the upstream does not have: %d", resp.Code)
	}
	for _, q := range []string{"size=-1", "offset=-1", "size=x", "offset=2147483648"} {
		if resp := restGet(t, h, "api/kit/core/versions?"+q); resp.Code != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400", q, resp.Code)
		}
	}
	resp := restGet(t, h, "api/kit/core/versions")
	if again := restGet(t, h, "api/kit/core/versions", "If-None-Match", resp.Header().Get("ETag")); again.Code != http.StatusNotModified {
		t.Errorf("If-None-Match answered %d", again.Code)
	}
}

// TestR_VSX_010_ASearchIsPassedToTheUpstreamAndRenderedFromTheRows passes a search's text, category, platform, page and sort to the
// upstream without asking it for versions, renders its hits from the rows and leaves out a hit the upstream does not have; a remote
// that may not ask finds nothing, and a parameter Open VSX refuses is refused before the upstream is asked.
func TestR_VSX_010_ASearchIsPassedToTheUpstreamAndRenderedFromTheRows(t *testing.T) {
	up := kitRemote(kitKept, kitRefused)
	var asked url.Values
	up.Queries = func(_ context.Context, _ *formats.Request, q formats.Query) (*formats.QueryResult, error) {
		asked = q.Params
		return &formats.QueryResult{ContentType: mediaJSON, Body: []byte(
			`{"offset":20,"totalSize":42,"extensions":[{"namespace":"kit","name":"absent"},{"namespace":"Kit","name":"Core"}]}`)}, nil
	}
	h := galleryHost(t, up)
	var p restPage[restSearchEntry]
	restDecode(t, h, "api/-/search?query=core&category=Themes&targetPlatform=linux-x64&size=500&offset=20&sortBy=timestamp&sortOrder=asc&includeAllVersions=true", &p)
	want := url.Values{
		"query": {"core"}, "category": {"Themes"}, "targetPlatform": {"linux-x64"}, "size": {"100"}, "offset": {"20"}, "sortBy": {"timestamp"},
		"sortOrder": {"asc"}, "includeAllVersions": {"false"},
	}
	if asked.Encode() != want.Encode() {
		t.Errorf("the upstream was asked %s, want %s", asked.Encode(), want.Encode())
	}
	if p.Offset != 20 || p.TotalSize != 42 || len(p.Extensions) != 1 {
		t.Fatalf("answer %+v, want the one hit the upstream has, its offset and total", p)
	}
	e := p.Extensions[0]
	if e.Version != kitRefused || !strings.HasSuffix(e.Files["download"], "@linux-x64.vsix") || len(e.AllVersions) != 2 || e.AllVersions[1].Version != kitKept {
		t.Errorf("hit %+v, want the newest version of linux-x64 and both of its versions", e)
	}
	p = restPage[restSearchEntry]{}
	restDecode(t, h, "api/-/search", &p)
	if asked.Get("size") != "18" || asked.Get("sortBy") != "relevance" || asked.Get("sortOrder") != "desc" || p.Extensions[0].AllVersions != nil {
		t.Errorf("a search without parameters asked %s, answered %+v", asked.Encode(), p.Extensions[0])
	}
	asked = nil
	for _, q := range []string{
		"sortBy=name", "sortOrder=up", "size=-1", "size=1001", "offset=x", "offset=2147483648", "offset=9223372036854775807",
		"targetPlatform=linux-x65", "includeAllVersions=links", "query=" + strings.Repeat("a", 512), "category=" + strings.Repeat("a", 512),
	} {
		if resp := restGet(t, h, "api/-/search?"+q); resp.Code != http.StatusBadRequest || asked != nil {
			t.Errorf("search %s answered %d, asked %v, want 400 and nothing asked", q, resp.Code, asked)
		}
	}
	// 511 characters, the longest value of the gallery's query, counted as characters.
	longest := strings.Repeat("ü", query.MaxValue)
	if resp := restGet(t, h, "api/-/search?"+url.Values{"query": {longest}, "category": {longest}}.Encode()); resp.Code != http.StatusOK || asked.Get("query") != longest {
		t.Errorf("a text and a category of %d characters answer %d", query.MaxValue, resp.Code)
	}
	p = restPage[restSearchEntry]{}
	restDecode(t, galleryHost(t, kitRemote(kitKept, kitRefused)), "api/-/search?query=core", &p)
	if p.TotalSize != 0 || p.Extensions == nil || len(p.Extensions) != 0 {
		t.Errorf("an offline search answers %+v, want an empty page", p)
	}
}

// TestR_VSX_010_AVersionsDocumentsAreServedUnderTheNamesOfItsFiles answers a document of a version below file/ under the name its
// object's files give it (Q-VSX-57); one the upstream does not list, and Open VSX's own name of a file read from the .vsix, are 404.
func TestR_VSX_010_AVersionsDocumentsAreServedUnderTheNamesOfItsFiles(t *testing.T) {
	h := galleryHost(t, kitRemote(kitKept, kitRefused))
	var o restWire
	restDecode(t, h, "api/kit/core/"+kitKept, &o)
	u, err := url.Parse(o.Files["manifest"])
	if err != nil {
		t.Fatal(err)
	}
	path := strings.TrimPrefix(u.Path, "/api/vsx/it/main/")
	var manifest struct{ Name, Version, Publisher string }
	restDecode(t, h, path, &manifest)
	if manifest.Name != kitName || manifest.Version != kitKept || manifest.Publisher != kitNamespace {
		t.Errorf("the manifest at %s is %+v", path, manifest)
	}
	dir := "api/kit/core/" + kitKept + "/file/"
	for _, p := range []string{dir + "kit.core-" + kitKept + ".readme", dir + "package.json", dir + "kit.core-" + kitKept + ".notes"} {
		if resp := restGet(t, h, p); resp.Code != http.StatusNotFound {
			t.Errorf("GET %s answered %d, want 404", p, resp.Code)
		}
	}
}

// TestR_VSX_008_VSCodesFormOfTheLatestPathAnswersAsTheGallerys answers vscode/gallery/vscode/<ns>/<ext>/latest, the path VS Code builds
// from the resource template of its gallery's manifest, as vscode/gallery/<ns>/<ext>/latest (Q-VSX-59).
func TestR_VSX_008_VSCodesFormOfTheLatestPathAnswersAsTheGallerys(t *testing.T) {
	h := galleryHost(t, kitRemote(kitKept, kitRefused))
	own, vscode := restGet(t, h, "vscode/gallery/kit/core/latest"), restGet(t, h, "vscode/gallery/vscode/kit/core/latest")
	if own.Code != http.StatusOK || vscode.Code != http.StatusOK || own.Body.String() != vscode.Body.String() {
		t.Errorf("the two forms answered %d and %d, with bodies equal %v", own.Code, vscode.Code, own.Body.String() == vscode.Body.String())
	}
	if resp := restGet(t, h, "vscode/gallery/vscode/kit/absent/latest"); resp.Code != http.StatusNotFound {
		t.Errorf("an extension the upstream does not have answered %d", resp.Code)
	}
}
