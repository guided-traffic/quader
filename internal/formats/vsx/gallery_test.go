package vsx

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/vsx/names"
	"github.com/guided-traffic/quader/internal/formats/vsx/query"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
	"github.com/guided-traffic/quader/internal/formats/vsx/version"
	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// The gallery's answers over rows (R-VSX-007 to R-VSX-009): unit, in memory, rows of a few versions and answers of a few kilobytes.

const repoBase = "https://quader.example/api/vsx/web/vsx-remote/"

// listedRows is an extension of three versions: 2.0.0 a pre-release, universal and for linux-x64, 1.0.0 universal.
func listedRows() rows.Listed {
	at := func(day int) time.Time { return time.Date(2026, 12, day, 10, 0, 0, 0, time.UTC) }
	v := func(ver, tp string, pre bool, day int) rows.Version {
		return rows.Version{
			Version: ver, Platform: tp, SortKey: version.Key(ver), PreRelease: pre, PublishedAt: at(day), Engine: "^1.90.0",
			Dependencies: []string{"acme.base"}, Web: tp == "web",
		}
	}
	return rows.Listed{
		Extension: rows.Extension{
			Folded: "acme.hello", Namespace: "Acme", Name: "Hello", DisplayName: "Hello World",
			Facts: []byte(`{"description":"Says hello.","categories":["Other"],"tags":["greeting"],"repository":"https://git.example/hello",` +
				`"namespaceDisplayName":"Acme Inc."}`),
		},
		Versions: []rows.Version{v("1.0.0", "universal", false, 1), v("2.0.0", "linux-x64", true, 3), v("2.0.0", "universal", true, 2)},
	}
}

func render(t *testing.T, r renderer, l rows.Listed) galleryExtension {
	t.Helper()
	if r.keep == nil {
		r.keep = func(string, rows.Version) bool { return true }
	}
	c, ok := r.choose(l)
	if !ok {
		t.Fatal("the extension is left out")
	}
	return r.render(c)
}

func versionsOf(e galleryExtension) []string {
	var out []string
	for _, v := range e.Versions {
		out = append(out, v.Version+"@"+v.TargetPlatform)
	}
	return out
}

// TestR_VSX_007_TheFlagsDecideTheVersionsAndMembersOfAnAnswer renders one extension under the flags code-server sends to install (950)
// and to pin (439), and under IncludeLatestPrereleaseAndStableVersionOnly.
func TestR_VSX_007_TheFlagsDecideTheVersionsAndMembersOfAnAnswer(t *testing.T) {
	l := listedRows()
	install := render(t, renderer{flags: 950, repo: repoBase}, l)
	if got := versionsOf(install); !slices.Equal(got, []string{"2.0.0@universal", "2.0.0@linux-x64"}) {
		t.Errorf("flags 950 name %v, want the newest of each platform, universal first", got)
	}
	if install.ExtensionID != names.ExtensionUUID(names.ID{Namespace: "acme", Name: "hello"}) || install.Publisher.PublisherID != names.PublisherUUID("acme") {
		t.Errorf("identifiers %s %s, want Quader's UUIDs of the folded names", install.ExtensionID, install.Publisher.PublisherID)
	}
	if install.Publisher.PublisherName != "Acme" || install.Publisher.DisplayName != "Acme Inc." || install.ExtensionName != "Hello" ||
		install.DisplayName != "Hello World" || install.ShortDescription != "Says hello." {
		t.Errorf("extension %+v", install)
	}
	if install.PublishedDate != "2026-12-01T10:00:00.000Z" || install.LastUpdated != "2026-12-03T10:00:00.000Z" {
		t.Errorf("dates %s %s, want the first and the last version's", install.PublishedDate, install.LastUpdated)
	}
	if !slices.Equal(install.Categories, []string{"Other"}) || !slices.Equal(install.Tags, []string{"greeting"}) {
		t.Errorf("categories %v tags %v", install.Categories, install.Tags)
	}
	linux := install.Versions[1]
	base := repoBase + "vscode/asset/Acme/Hello/2.0.0"
	if linux.AssetURI != base || linux.FallbackAssetURI != base {
		t.Errorf("asset URI %s", linux.AssetURI)
	}
	wantFiles := []galleryFile{
		{assetManifest, base + "/" + assetManifest + "?targetPlatform=linux-x64"},
		{assetVSIX, base + "/" + assetVSIX + "?targetPlatform=linux-x64"},
	}
	if !slices.Equal(linux.Files, wantFiles) {
		t.Errorf("files %+v, want %+v", linux.Files, wantFiles)
	}
	props := map[string]string{}
	for _, p := range linux.Properties {
		props[p.Key] = p.Value
	}
	if props[propEngine] != "^1.90.0" || props[propDependencies] != "acme.base" || props[propPreRelease] != "true" ||
		props[propSource] != "https://git.example/hello" || props[propWeb] != "" {
		t.Errorf("properties %v", props)
	}

	pinned := render(t, renderer{flags: 439, repo: repoBase}, l)
	if got := versionsOf(pinned); !slices.Equal(got, []string{"2.0.0@universal", "2.0.0@linux-x64", "1.0.0@universal"}) {
		t.Errorf("flags 439 name %v, want every version, newest first", got)
	}
	both := render(t, renderer{flags: query.IncludeLatestPrereleaseAndStableVersionOnly | query.IncludeFiles}, l)
	if got := versionsOf(both); !slices.Equal(got, []string{"2.0.0@universal", "2.0.0@linux-x64", "1.0.0@universal"}) {
		t.Errorf("the newest stable and pre-release of each platform are %v", got)
	}
	bare := render(t, renderer{flags: query.IncludeLatestVersionOnly}, l)
	if len(bare.Versions[0].Files) != 0 || len(bare.Versions[0].Properties) != 0 || bare.Versions[0].AssetURI != "" || len(bare.Categories) != 0 {
		t.Errorf("flags without files, properties, the asset URI and categories render %+v", bare)
	}
}

// TestR_VSX_007_AnAnswerNamesWhatTheFiltersKeep holds an answer to what the delivery rules, the view and the filter keep: a version kept
// back is not named and the newest kept one stands for the platform; an extension with none is left out. The documents a version's page
// lists are its files, and an extension asked for by a UUID is named by it (R-VSX-009).
func TestR_VSX_007_AnAnswerNamesWhatTheFiltersKeep(t *testing.T) {
	l := listedRows()
	e := extension{ns: "acme", name: "hello"}
	readme := location{ext: e, version: "1.0.0", platform: "universal"}.as(fileReadme).stored()
	r := renderer{
		flags: 950, repo: repoBase, mapped: map[string]bool{readme: true}, asked: map[string]string{"acme.hello": "5f8e1f42-0000-4000-8000-000000000001"},
		keep: func(_ string, v rows.Version) bool { return v.Version != "2.0.0" },
	}
	c, ok := r.choose(l)
	if !ok {
		t.Fatal("left out")
	}
	got := r.render(c)
	if v := versionsOf(got); !slices.Equal(v, []string{"1.0.0@universal"}) {
		t.Errorf("versions %v, want 1.0.0 alone", v)
	}
	if got.ExtensionID != "5f8e1f42-0000-4000-8000-000000000001" {
		t.Errorf("extensionId %s, want the UUID asked with", got.ExtensionID)
	}
	var assets []string
	for _, f := range got.Versions[0].Files {
		assets = append(assets, f.AssetType)
	}
	if !slices.Equal(assets, []string{assetManifest, assetVSIX, assetDetails}) {
		t.Errorf("assets %v, want the manifest, the .vsix and the README the page lists", assets)
	}
	r.keep = func(string, rows.Version) bool { return false }
	if _, ok := r.choose(l); ok {
		t.Error("an extension with no version kept is answered")
	}
}

// galleryHost is a remote over the kit's upstream whose rows hold kit.core, read as the engine fills its documents.
func galleryHost(t *testing.T, up *formattest.MemRemote) *formattest.Host {
	t.Helper()
	h := testHost(up)
	if err := storedUpstream(up)(h); err != nil {
		t.Fatal(err)
	}
	return h
}

func ask(t *testing.T, h *formattest.Host, body string) galleryAnswer {
	t.Helper()
	rq, err := h.NewRequest(context.Background(), http.MethodPost, "vscode/gallery/extensionquery", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp := h.ServeRequest(rq, false)
	if resp.Code != http.StatusOK {
		t.Fatalf("status %d: %s", resp.Code, resp.Body)
	}
	var a galleryAnswer
	if err := json.Unmarshal(resp.Body.Bytes(), &a); err != nil {
		t.Fatal(err)
	}
	return a
}

func lookupBody(flags int, criteria ...string) string {
	return `{"filters":[{"criteria":[` + strings.Join(criteria, ",") + `],"pageNumber":1,"pageSize":10}],"flags":` + strconv.Itoa(flags) + `}`
}

func crit(t query.FilterType, v string) string {
	b, _ := json.Marshal(v)
	return `{"filterType":` + strconv.Itoa(int(t)) + `,"value":` + string(b) + `}`
}

// TestR_VSX_007_ALookupLeavesOutWhatNamesNoExtension answers an update check as VS Code builds it: names and UUIDs in one filter. A name
// that is no extension ID, an extension the upstream does not know and a UUID no extension has are left out; the one known extension is
// answered once, by Quader's UUID or by name (Q-VSX-50).
func TestR_VSX_007_ALookupLeavesOutWhatNamesNoExtension(t *testing.T) {
	h := galleryHost(t, kitRemote(kitKept, kitRefused))
	own := names.ExtensionUUID(names.ID{Namespace: kitNamespace, Name: kitName})
	a := ask(t, h, lookupBody(950,
		crit(query.ExtensionName, "not an id"), crit(query.ExtensionName, "kit.absent"), crit(query.ExtensionID, own),
		crit(query.ExtensionName, "Kit.Core"), crit(query.ExtensionID, "not-a-uuid"), crit(query.Target, targetVSCode)))
	if len(a.Results) != 1 || len(a.Results[0].Extensions) != 1 {
		t.Fatalf("answer %+v", a)
	}
	got := a.Results[0].Extensions[0]
	if got.ExtensionID != own || got.ExtensionName != kitName || a.Results[0].ResultMetadata[0].MetadataItems[0].Count != 1 {
		t.Errorf("extension %s %s, count %+v", got.ExtensionID, got.ExtensionName, a.Results[0].ResultMetadata)
	}
	if v := versionsOf(got); !slices.Equal(v, []string{kitRefused + "@universal", kitRefused + "@linux-x64"}) {
		t.Errorf("versions %v", v)
	}
	other := ask(t, h, lookupBody(950, crit(query.ExtensionName, "kit.core"), crit(query.Target, "Microsoft.VisualStudio.Services")))
	if len(other.Results[0].Extensions) != 0 {
		t.Errorf("a Target other than VS Code's answers %+v", other.Results[0].Extensions)
	}
}

// TestR_VSX_007_ASearchIsPassedToTheUpstreamsSearch maps a search of the extensions view to the upstream's api/-/search and renders its
// hits from the rows in the hits' order, with the upstream's total; a remote that may not ask its upstream answers none (H-4440).
func TestR_VSX_007_ASearchIsPassedToTheUpstreamsSearch(t *testing.T) {
	up := kitRemote(kitKept, kitRefused)
	var asked url.Values
	up.Queries = func(_ context.Context, _ *formats.Request, q formats.Query) (*formats.QueryResult, error) {
		asked = q.Params
		return &formats.QueryResult{ContentType: mediaJSON, Body: []byte(
			`{"offset":50,"totalSize":51,"extensions":[{"namespace":"kit","name":"core"},{"namespace":"kit","name":"absent"}]}`)}, nil
	}
	h := galleryHost(t, up)
	body := `{"filters":[{"criteria":[{"filterType":10,"value":"core"},{"filterType":5,"value":"Themes"},{"filterType":8,"value":"Microsoft.VisualStudio.Code"}],` +
		`"pageNumber":2,"pageSize":50,"sortBy":4,"sortOrder":0}],"flags":950}`
	a := ask(t, h, body)
	want := url.Values{
		"query": {"core"}, "category": {"Themes"}, "size": {"50"}, "offset": {"50"}, "sortBy": {"downloadCount"}, "sortOrder": {"desc"},
		"includeAllVersions": {"false"},
	}
	if asked.Encode() != want.Encode() {
		t.Errorf("the upstream was asked %s, want %s", asked.Encode(), want.Encode())
	}
	if len(a.Results[0].Extensions) != 1 || a.Results[0].ResultMetadata[0].MetadataItems[0].Count != 51 {
		t.Errorf("answer %+v", a.Results[0])
	}
	offline := ask(t, galleryHost(t, kitRemote(kitKept, kitRefused)), body)
	if len(offline.Results[0].Extensions) != 0 {
		t.Errorf("an offline search answers %+v", offline)
	}
	for sortBy, want := range map[query.SortBy]string{
		query.NoneOrRelevance: "relevance", query.LastUpdatedDate: "timestamp", query.PublishedDate: "timestamp", query.AverageRating: "rating",
		query.WeightedRating: "rating", query.Title: "relevance",
	} {
		if got := searchParams(query.Filter{SortBy: sortBy, SortOrder: query.Ascending, PageSize: 5000}); got.Get("sortBy") != want ||
			got.Get("sortOrder") != "asc" || got.Get("size") != "100" || got.Get("offset") != "0" {
			t.Errorf("sortBy %d maps to %v", sortBy, got)
		}
	}
}

// TestR_VSX_009_AForeignUUIDIsReadFromTheUpstreamsAnswer resolves a UUID Quader did not issue through the upstream's stored answer and
// names the extension by it; the stored path of the answer is the UUID's in lower case.
func TestR_VSX_009_AForeignUUIDIsReadFromTheUpstreamsAnswer(t *testing.T) {
	const foreign = "5F8E1F42-AAAA-4BBB-8CCC-000000000001"
	lower := strings.ToLower(foreign)
	up := kitRemote(kitKept, kitRefused)
	up.Docs[uuidPath(lower)] = []byte(`{"offset":0,"totalSize":1,"extensions":[{"namespace":"Kit","name":"Core","version":"1.9.7"}]}`)
	h := galleryHost(t, up)
	a := ask(t, h, lookupBody(950, crit(query.ExtensionID, foreign)))
	if len(a.Results[0].Extensions) != 1 || a.Results[0].Extensions[0].ExtensionID != foreign {
		t.Fatalf("answer %+v", a)
	}
	for _, p := range []string{uuidPath(lower), "api/v2/-/query/-/uuid/" + foreign, "api/v2/-/query/kit/core/0"} {
		if _, ok := parseUUIDPath(p); ok != (p == uuidPath(lower)) {
			t.Errorf("parseUUIDPath(%s) = %v", p, ok)
		}
	}
	if _, ok := foreignExtension([]byte(`{"extensions":[]}`)); ok {
		t.Error("an answer that names nothing names an extension")
	}
}

// TestR_VSX_008_LatestAndItem answers the latest route with the newest version of each platform as one object, and the item's 302 to
// the extension's page; a version lists a document where the URL map holds it (Q-VSX-52).
func TestR_VSX_008_LatestAndItem(t *testing.T) {
	up, tw := kitRemote(kitKept, kitRefused), newTwin()
	h := testHostOver(up, tw)
	if err := storedUpstream(up)(h); err != nil {
		t.Fatal(err)
	}
	readme := location{ext: extension{ns: kitNamespace, name: kitName}, version: kitRefused, platform: "universal"}.as(fileReadme).stored()
	tw.mapPath(h.Ref().ID, readme)
	rq, err := h.NewRequest(context.Background(), http.MethodGet, "vscode/gallery/Kit/Core/latest", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp := h.ServeRequest(rq, false)
	var e galleryExtension
	if err := json.Unmarshal(resp.Body.Bytes(), &e); resp.Code != http.StatusOK || err != nil {
		t.Fatalf("status %d: %s", resp.Code, resp.Body)
	}
	if v := versionsOf(e); !slices.Equal(v, []string{kitRefused + "@universal", kitRefused + "@linux-x64"}) {
		t.Errorf("latest %+v", e)
	}
	var assets []string
	for _, f := range e.Versions[0].Files {
		assets = append(assets, f.AssetType)
	}
	if !slices.Equal(assets, []string{assetManifest, assetVSIX, assetDetails}) {
		t.Errorf("latest lists %v, want the manifest, the .vsix and the README the URL map holds", assets)
	}
	rq.Header.Set("If-None-Match", resp.Header().Get("ETag"))
	if again := h.ServeRequest(rq, false); again.Code != http.StatusNotModified {
		t.Errorf("If-None-Match answered %d", again.Code)
	}
	rq, err = h.NewRequest(context.Background(), http.MethodGet, "vscode/item?itemName=Kit.Core", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp = h.ServeRequest(rq, false)
	if loc := resp.Header().Get("Location"); resp.Code != http.StatusFound || !strings.HasSuffix(loc, "/packages/vsx/kit.core") {
		t.Errorf("item answered %d %q", resp.Code, loc)
	}
	if !bytes.Contains([]byte(resp.Header().Get("Location")), []byte("/ui/")) {
		t.Errorf("item's location %q is no page of the UI", resp.Header().Get("Location"))
	}
}

// TestR_VSX_008_AMemberIsReadFromTheStoredVSIX answers a web resource from the stored .vsix and a manifest the upstream does not list
// from the .vsix's package.json; a member the .vsix does not hold and one outside extension/ are 404.
func TestR_VSX_008_AMemberIsReadFromTheStoredVSIX(t *testing.T) {
	up := kitRemote(kitKept, kitRefused)
	e := extension{ns: kitNamespace, name: kitName}
	var objects []map[string]any
	for _, s := range kitSpecs(kitKept, kitRefused) {
		o := vsxtest.Object(kitUpstream, s, signer(s), kitPublished)
		delete(o["files"].(map[string]any), "manifest")
		objects = append(objects, o)
	}
	up.Docs[e.page(0)] = vsxtest.Page(0, len(objects), objects...)
	h := testHost(up)
	universal := kitSpec(kitKept, "")
	if err := filledVSIX(universal)(h); err != nil {
		t.Fatal(err)
	}
	get := func(p string) *formattest.Response {
		t.Helper()
		rq, err := h.NewRequest(context.Background(), http.MethodGet, p, nil)
		if err != nil {
			t.Fatal(err)
		}
		return h.ServeRequest(rq, false)
	}
	for p, want := range map[string]string{
		"vscode/unpkg/kit/core/" + kitKept + "/extension/extension.js":                           "exports.activate = () => {};\n",
		"vscode/asset/kit/core/" + kitKept + "/" + assetWebResources + "/extension/package.json": string(vsxtest.PackageJSON(universal)),
		"vscode/asset/kit/core/" + kitKept + "/" + assetManifest:                                 string(vsxtest.PackageJSON(universal)),
	} {
		if resp := get(p); resp.Code != http.StatusOK || resp.Body.String() != want || resp.Header().Get("ETag") == "" {
			t.Errorf("%s: %d %q", p, resp.Code, resp.Body)
		}
	}
	for _, p := range []string{
		"vscode/unpkg/kit/core/" + kitKept + "/extension/absent.js",
		"vscode/unpkg/kit/core/" + kitKept + "/extension.vsixmanifest",
	} {
		if resp := get(p); resp.Code != http.StatusNotFound {
			t.Errorf("%s: %d", p, resp.Code)
		}
	}
}

// TestR_VSX_012_ASearchForAProtectedExtensionStaysHere: a search of the gallery or of the REST API with a word that is an extension the
// remote's rules block finds nothing and sends the upstream nothing, wherever the word stands; a text that names no extension is sent.
// Unit, no payload.
func TestR_VSX_012_ASearchForAProtectedExtensionStaysHere(t *testing.T) {
	for _, c := range []struct {
		text string
		asks bool
	}{{"acme.secret", false}, {"python (ACME.Secret) tools", false}, {"acme secret", true}, {"kit.core", true}} {
		for _, rest := range []bool{false, true} {
			up := kitSearching(kitKept)
			h := formattest.NewHost(New(), formattest.HostOptions{
				Data: newTwin(), Class: formats.Remote, RemoteURL: kitUpstream, Remote: up,
				Delivery: &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{{Kind: rc.KindSection, Pattern: "acme.*", Effect: rc.Block}}},
			})
			if err := storedUpstream(up)(h); err != nil {
				t.Fatal(err)
			}
			if rest {
				answer(t, h, "api/-/search?"+url.Values{"query": {c.text}}.Encode(), &restPage[searchHit]{})
			} else {
				ask(t, h, `{"filters":[{"criteria":[{"filterType":8,"value":"Microsoft.VisualStudio.Code"},{"filterType":10,"value":"`+c.text+`"}]}],"flags":0}`)
			}
			if asked := slices.Contains(up.Asked(), "query "+pathSearch); asked != c.asks {
				t.Errorf("%q, REST %v: asked the upstream %v, want %v", c.text, rest, asked, c.asks)
			}
		}
	}
}

// TestR_VSX_008_AMemberIsDecidedAsTheDownloadOfItsVSIX: a caller who may read no artifact gets of a web resource and an unpkg path the
// status of the .vsix's own download, 404, in a local and a remote repository that hold it, and nothing is served; the version's documents
// answer, a manifest the upstream does not list, which is read from the .vsix, among them (R-VSX-008, R-AUTHZ-010, Q-ARCH-140600). Unit
// tier, milliseconds; one .vsix of a few kilobytes.
func TestR_VSX_008_AMemberIsDecidedAsTheDownloadOfItsVSIX(t *testing.T) {
	for _, class := range []formats.Class{formats.Local, formats.Remote} {
		for _, refused := range []bool{false, true} {
			o, s, seed := localOptions(), localSpec(kitKept, ""), publishedSpecs(localSpec(kitKept, ""))
			if class == formats.Remote {
				up := kitRemote(kitKept, kitRefused)
				object := vsxtest.Object(kitUpstream, kitSpec(kitKept, ""), signer(kitSpec(kitKept, "")), kitPublished)
				delete(object["files"].(map[string]any), "manifest")
				up.Docs[extension{ns: kitNamespace, name: kitName}.page(0)] = vsxtest.Page(0, 1, object)
				o, s = remoteOptions(), kitSpec(kitKept, "")
				o.Remote, seed = up, filledVSIX(s)
			}
			o.RefuseArtifacts = refused
			h := formattest.NewHost(New(), o)
			if err := seed(h); err != nil {
				t.Fatal(err)
			}
			answers := func(p string, want int) {
				t.Helper()
				resp, err := h.Serve(context.Background(), http.MethodGet, p, nil, false)
				if err != nil || resp.Code != want {
					t.Errorf("%s, artifacts refused %v, %s: %v %d, want %d", class, refused, p, err, resp.Code, want)
				}
				if got := h.ServedPaths(); want != http.StatusOK && len(got) != 0 {
					t.Errorf("%s: %s served %v", class, p, got)
				}
			}
			content := http.StatusOK
			if refused {
				content = http.StatusNotFound
			}
			answers(assetPath(s, assetVSIX), content)
			answers(assetPath(s, assetWebResources)+"/extension/package.json", content)
			answers("vscode/unpkg/kit/core/"+kitKept+"/extension/package.json", content)
			answers(assetPath(s, assetManifest), http.StatusOK)
			if class == formats.Local { // the fixture's upstream lists no readme
				answers(assetPath(s, assetDetails), http.StatusOK)
			}
		}
	}
}
