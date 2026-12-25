package nuget

import (
	"bytes"
	"context"
	"crypto/sha512"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/nuget/nugettest"
)

// The v2 feed of a remote repository (R-NUGET-045): an ID read from the rendered registration of a v2 or a v3 upstream, and a search
// passed through to a v2 upstream with its paging hidden, or answered from what the remote holds. In memory, milliseconds, documents of
// a few KiB.

const v2FeedOfRemote = "https://quader.example.com/api/nuget/it/main/v2"

// v2RemoteHost is a remote over the in-memory upstream m with the twin st, whose caller reads everything.
func v2RemoteHost(t *testing.T, m *formattest.MemRemote, st *nugettest.Store, res *mergeResolver) *formattest.Host {
	t.Helper()
	if res == nil {
		res = &mergeResolver{}
	}
	if res.scope == nil {
		res.scope = allScope()
	}
	h := formattest.NewHost(New(), formattest.HostOptions{
		Class: formats.Remote, Remote: m, Data: st, BaseURL: "https://quader.example.com", RemoteURL: v2Upstream, Resolver: res,
	})
	res.f = New()
	return h
}

// withQuery is a request modifier that sets the raw query.
func withQuery(raw string) func(*http.Request) { return func(r *http.Request) { r.URL.RawQuery = raw } }

// versionsOfDoc are the entries' Version properties in order.
func versionsOfDoc(d v2Doc) []string {
	out := make([]string, len(d.entries))
	for i, e := range d.entries {
		out[i] = e["Version"]
	}
	return out
}

// TestR_NUGET_045_AnIDThroughTheV2FeedOfARemoteOfAV2Upstream: FindPackagesById of a remote of a v2 upstream answers the versions of
// the ID's feed, both pages, newest first, with the remote's own addresses and the SHA-512 the upstream announced; a version whose
// package is cached is written from what Quader stores of it; Packages(Id,Version) and Chocolatey's $filter read the same model; an
// unknown ID is an empty feed and an unknown version 404 (Q-NUGET-222). The feed of two pages is recorded once as every version the
// upstream offers of the ID (R-REPO-079).
func TestR_NUGET_045_AnIDThroughTheV2FeedOfARemoteOfAV2Upstream(t *testing.T) {
	sum := sha512.Sum512([]byte("the package 2.0.0"))
	_, m := v2Remote(t, map[string][]byte{"2.0.0": sum[:]})
	st := nugettest.New()
	h := v2RemoteHost(t, m, st, nil)
	seedV2(t, h, st, v2Version{id: "Acme.Widgets", version: "1.1.0", title: "Stored title", downloads: 4})

	r := get(t, h, http.MethodGet, "v2/FindPackagesById()", withQuery("id='acme.widgets'&semVerLevel=2.0.0&$inlinecount=allpages"))
	if r.Code != http.StatusOK {
		t.Fatalf("FindPackagesById: %d %s", r.Code, r.Body.String())
	}
	doc := readV2(t, r.Body.Bytes())
	if got := strings.Join(versionsOfDoc(doc), " "); got != "2.0.0 2.0.0-RC.1 1.1.0 1.0.0" || doc.count != "4" {
		t.Fatalf("versions %q, count %q", got, doc.count)
	}
	latest, stored := doc.entries[0], doc.entries[2]
	if latest["PackageHash"] != base64.StdEncoding.EncodeToString(sum[:]) || latest["PackageSize"] != "<null>" || latest["IsLatestVersion"] != "true" ||
		latest["Id"] != "Acme.Widgets" || !strings.HasPrefix(latest["@src"], v2FeedOfRemote+"/package/") {
		t.Errorf("the entry of 2.0.0: %v", latest)
	}
	if stored["Title"] != "Stored title" || stored["PackageSize"] != "2048" || stored["DownloadCount"] != "4" || stored["VersionDownloadCount"] != "4" ||
		stored["PackageHash"] != base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{1}, 64)) {
		t.Errorf("the entry of the cached 1.1.0: %v", stored)
	}
	if doc.entries[3]["PackageHash"] != "<null>" {
		t.Errorf("a version neither cached nor hashed upstream: %v", doc.entries[3])
	}
	if strings.Contains(r.Body.String(), "up.test") {
		t.Errorf("the answer names the upstream: %s", r.Body.String())
	}
	if len(st.UpstreamVersions) != 1 || strings.Join(st.UpstreamVersions[0].Versions, " ") != "1.0.0 1.1.0 2.0.0-rc.1 2.0.0" {
		t.Errorf("the feed's listing: %+v", st.UpstreamVersions)
	}
	get(t, h, http.MethodGet, "v2/FindPackagesById()", withQuery("id='Acme.Widgets'"))
	if len(st.UpstreamVersions) != 1 {
		t.Errorf("an unchanged feed was recorded again: %+v", st.UpstreamVersions)
	}

	if r := get(t, h, http.MethodGet, "v2/Packages(Id='Acme.Widgets',Version='2.0.0-rc.1')"); r.Code != http.StatusOK ||
		!strings.Contains(r.Body.String(), "<d:Version>2.0.0-RC.1</d:Version>") {
		t.Errorf("one version: %d %s", r.Code, r.Body.String())
	}
	if r := get(t, h, http.MethodGet, "v2/Packages(Id='Acme.Widgets',Version='9.9.9')"); r.Code != http.StatusNotFound {
		t.Errorf("an unknown version: %d", r.Code)
	}
	r = get(t, h, http.MethodGet, "v2/Packages()", withQuery("$filter="+url.QueryEscape("(tolower(Id) eq 'acme.widgets') and IsLatestVersion")+"&semVerLevel=2.0.0"))
	if got := versionsOfDoc(readV2(t, r.Body.Bytes())); r.Code != http.StatusOK || strings.Join(got, " ") != "2.0.0" {
		t.Errorf("Chocolatey's latest version: %d %v", r.Code, got)
	}
	r = get(t, h, http.MethodGet, "v2/FindPackagesById()", withQuery("id='Unknown.Pkg'&$inlinecount=allpages"))
	if d := readV2(t, r.Body.Bytes()); r.Code != http.StatusOK || len(d.entries) != 0 || d.count != "0" {
		t.Errorf("an unknown ID: %d %+v", r.Code, d)
	}
}

// TestR_NUGET_045_AnIDThroughTheV2FeedOfARemoteOfAV3Upstream: the same reads over a v3 upstream render its registration's versions as
// v2 entries (Q-NUGET-218): the declared ID, the metadata and the dependencies of the catalog entries.
func TestR_NUGET_045_AnIDThroughTheV2FeedOfARemoteOfAV3Upstream(t *testing.T) {
	m := &formattest.MemRemote{Docs: registrationUpstream([]string{"1.0.0", "1.1.0"}, 64, true)}
	h := v2RemoteHost(t, m, nugettest.New(), nil)
	r := get(t, h, http.MethodGet, "v2/FindPackagesById()", withQuery("id='Acme.Widgets'"))
	doc := readV2(t, r.Body.Bytes())
	if r.Code != http.StatusOK || strings.Join(versionsOfDoc(doc), " ") != "1.1.0 1.0.0" {
		t.Fatalf("FindPackagesById: %d %v %s", r.Code, versionsOfDoc(doc), r.Body.String())
	}
	if e := doc.entries[0]; e["Authors"] != "Acme" || e["Dependencies"] != "Ünï.Dep:[1.0.0, ):net8.0" || e["IsLatestVersion"] != "true" ||
		!strings.HasPrefix(e["@src"], v2FeedOfRemote+"/package/") {
		t.Errorf("the entry of a v3 upstream's version: %v", e)
	}
}

// v2SearchUpstream answers a v2 upstream's Search() over ids, a page of at most pageCap entries whatever $top asks, with m:count and a
// skiptoken next link as Chocolatey writes them; it records the parameters it was asked with.
type v2SearchUpstream struct {
	ids     []string
	pageCap int
	// pad is the length of each entry's release notes, none for 0.
	pad   int
	mu    sync.Mutex
	asked []url.Values
}

func (u *v2SearchUpstream) answer(_ context.Context, _ *formats.Request, q formats.Query) (*formats.QueryResult, error) {
	u.mu.Lock()
	u.asked = append(u.asked, q.Params)
	u.mu.Unlock()
	if q.Path.Path != v2SearchPath {
		return nil, fmt.Errorf("asked %s", q.Path.Path)
	}
	skip, _ := strconv.Atoi(q.Params.Get("$skip"))
	top, _ := strconv.Atoi(q.Params.Get("$top"))
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="utf-8"?><feed xml:base="` + v2Upstream + `" xmlns="http://www.w3.org/2005/Atom"` +
		` xmlns:d="http://schemas.microsoft.com/ado/2007/08/dataservices" xmlns:m="http://schemas.microsoft.com/ado/2007/08/dataservices/metadata">`)
	fmt.Fprintf(&b, `<m:count>%d</m:count>`, len(u.ids))
	end := min(skip+min(top, u.pageCap), len(u.ids))
	for _, id := range u.ids[min(skip, len(u.ids)):end] {
		fmt.Fprintf(&b, `<entry><title type="text">%s</title><content type="application/zip" src="package/%s/1.0.0"/><m:properties>`+
			`<d:Id>%s</d:Id><d:Version>1.0.0</d:Version><d:IsLatestVersion m:type="Edm.Boolean">true</d:IsLatestVersion>`+
			`<d:DownloadCount m:type="Edm.Int32">7</d:DownloadCount><d:Published m:type="Edm.DateTime">2026-01-02T03:04:05</d:Published>`+
			`<d:Description>%s from up</d:Description><d:ReleaseNotes>%s</d:ReleaseNotes></m:properties></entry>`, id, id, id, id, strings.Repeat("n", u.pad))
	}
	if end > skip && end < len(u.ids) {
		b.WriteString(`<link rel="next" href="Search?$skiptoken='` + u.ids[end-1] + `'"/>`)
	}
	b.WriteString(`</feed>`)
	return &formats.QueryResult{ContentType: "application/atom+xml", Body: []byte(b.String())}, nil
}

func (u *v2SearchUpstream) params() []url.Values {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]url.Values(nil), u.asked...)
}

// v2SearchRemote is a remote of a v2 upstream whose Search() is up.
func v2SearchRemote(t *testing.T, up *v2SearchUpstream, res *mergeResolver) (*formattest.Host, *formattest.MemRemote) {
	t.Helper()
	m := &formattest.MemRemote{Docs: map[string][]byte{canonDiscovery + "/" + indexFile: []byte(v2Service)}, Queries: up.answer}
	return v2RemoteHost(t, m, nugettest.New(), res), m
}

// TestR_NUGET_045_AV2SearchOfARemoteIsPassedThroughWithItsPagingHidden: a search goes to the v2 upstream's Search() with the query
// written anew by Quader, the count asked for and a Packages() query's pre-releases included; the entries are written anew with the
// remote's addresses. An upstream that answers fewer entries than $top asks is asked again from where its page ended, so the client's
// page is full; without $top the next link starts where the upstream's entries ended; the upstream's own next link never reaches the
// client.
func TestR_NUGET_045_AV2SearchOfARemoteIsPassedThroughWithItsPagingHidden(t *testing.T) {
	up := &v2SearchUpstream{ids: []string{"Acme.A", "Acme.B", "Acme.C", "Acme.D", "Acme.E"}, pageCap: 2}
	h, _ := v2SearchRemote(t, up, nil)

	r := get(t, h, http.MethodGet, "v2/Search()",
		withQuery("$filter=IsLatestVersion&searchTerm='acme'&targetFramework=''&includePrerelease=false&$skip=1&$top=3&$inlinecount=allpages"))
	doc := readV2(t, r.Body.Bytes())
	var ids []string
	for _, e := range doc.entries {
		ids = append(ids, e["Id"])
	}
	if r.Code != http.StatusOK || strings.Join(ids, " ") != "Acme.B Acme.C Acme.D" || doc.count != "5" || doc.next != "" {
		t.Fatalf("the page: %d %v count %q next %q", r.Code, ids, doc.count, doc.next)
	}
	asked := up.params()
	if len(asked) != 2 || asked[0].Get("$skip") != "1" || asked[0].Get("$top") != "3" || asked[1].Get("$skip") != "3" || asked[1].Get("$top") != "1" ||
		asked[0].Get("$filter") != "IsLatestVersion" || asked[0].Get("searchTerm") != "'acme'" || asked[0].Get("$inlinecount") != "allpages" ||
		asked[0].Get("targetFramework") != "''" {
		t.Errorf("asked the upstream %v", asked)
	}
	if body := r.Body.String(); strings.Contains(body, "up.test") || strings.Contains(body, "skiptoken") || doc.entries[0]["DownloadCount"] != "7" ||
		!strings.HasPrefix(doc.entries[0]["@src"], v2FeedOfRemote+"/package/") {
		t.Errorf("the entries name the upstream or lost its counts: %s", body)
	}

	up.asked = nil
	up.pageCap = 1
	up.ids = append(up.ids, "Acme.F", "Acme.G", "Acme.H", "Acme.I", "Acme.J")
	r = get(t, h, http.MethodGet, "v2/Packages()", withQuery("$filter="+url.QueryEscape("startswith(Id,'Acme')")))
	doc = readV2(t, r.Body.Bytes())
	if r.Code != http.StatusOK || len(doc.entries) != maxV2SearchAsks || doc.next != v2FeedOfRemote+"/Packages()?$filter=startswith%28Id%2C%27Acme%27%29&$skip=8" {
		t.Errorf("a page of an upstream of pages of one: %d entries, next %q", len(doc.entries), doc.next)
	}
	if asked := up.params(); len(asked) != maxV2SearchAsks || asked[0].Get("includePrerelease") != "true" || asked[0].Get("$filter") != "startswith(Id,'Acme')" {
		t.Errorf("a Packages() query asked %v", asked)
	}
}

// TestR_NUGET_045_ALargeV2SearchAnswerIsRead: the page of 6,000 entries PSResourceGet asks for is tens of MB at the PowerShell Gallery;
// an answer of 9 MB is read and passed on, what it holds charged to the memory guard and given back, and a replica without room says so
// instead of answering from what it holds. The size is what is tested: texts of 9 MB in memory, 0.1 s.
func TestR_NUGET_045_ALargeV2SearchAnswerIsRead(t *testing.T) {
	const entries = 90
	up := &v2SearchUpstream{pageCap: entries, pad: 100 << 10}
	for i := range entries {
		up.ids = append(up.ids, fmt.Sprintf("Acme.P%d", i))
	}
	h, _ := v2SearchRemote(t, up, nil)
	search := func(l *formattest.WorkLedger) *formattest.Response {
		return get(t, h, http.MethodGet, "v2/Search()", withQuery("searchTerm='tag:az'&$top=6000&$inlinecount=allpages"),
			func(r *http.Request) { *r = *r.WithContext(l.In(r.Context())) })
	}
	var guard formattest.WorkLedger
	r := search(&guard)
	if n := strings.Count(r.Body.String(), "<entry"); r.Code != http.StatusOK || n != entries {
		t.Fatalf("an answer of 9 MB: %d with %d entries, want %d", r.Code, n, entries)
	}
	if guard.Charged < 2*entries*int64(up.pad) || guard.Held != 0 {
		t.Errorf("%d bytes charged, %d still held", guard.Charged, guard.Held)
	}
	if r := search(&formattest.WorkLedger{Refuse: true}); r.Code != http.StatusServiceUnavailable {
		t.Errorf("a replica without room: %d %.200s", r.Code, r.Body.String())
	}
}

// TestR_NUGET_045_AV2SearchOfARemoteKeepsAwayWhatTheCallerMayNotSee: an entry a claim keeps away from the remote is removed and the
// count lowered by it; a query whose term is protected is not sent and the remote answers from what it holds (R-NUGET-016's withheld
// rule over the searchTerm, its tags read word by word and the texts of the $filter).
func TestR_NUGET_045_AV2SearchOfARemoteKeepsAwayWhatTheCallerMayNotSee(t *testing.T) {
	up := &v2SearchUpstream{ids: []string{"Acme.A", "Secret.B", "Acme.C"}, pageCap: 10}
	res := &mergeResolver{keeps: func(_, term string) bool { return term == "secret.b" || term == "secret" }}
	h, m := v2SearchRemote(t, up, res)
	r := get(t, h, http.MethodGet, "v2/Search()", withQuery("searchTerm='acme'&$inlinecount=allpages"))
	doc := readV2(t, r.Body.Bytes())
	if len(doc.entries) != 2 || doc.count != "2" || strings.Contains(r.Body.String(), "Secret.B") {
		t.Errorf("the kept answer: %+v", doc)
	}
	before := len(up.params())
	r = get(t, h, http.MethodGet, "v2/Search()", withQuery("$filter="+url.QueryEscape("substringof('secret',Id)")))
	if r.Code != http.StatusOK || len(up.params()) != before || len(readV2(t, r.Body.Bytes()).entries) != 0 {
		t.Errorf("a protected text of the $filter was sent: %d, asked %d times, %v", r.Code, len(up.params())-before, m.Asked())
	}
	r = get(t, h, http.MethodGet, "v2/Search()", withQuery("searchTerm="+url.QueryEscape(`'tag:secret"x'`)))
	if r.Code != http.StatusOK || len(up.params()) != before {
		t.Errorf("a protected name in a tag with a quote was sent: %d, asked %d times", r.Code, len(up.params())-before)
	}
}

// TestR_NUGET_045_ASearchInTheOtherProtocolAnswersFromWhatTheRemoteHolds: a v2 search of a remote of a v3 upstream and a v3 search of
// a remote of a v2 upstream ask no upstream and answer the versions the remote holds (Q-NUGET-232, H-4203).
func TestR_NUGET_045_ASearchInTheOtherProtocolAnswersFromWhatTheRemoteHolds(t *testing.T) {
	asked := 0
	queries := func(context.Context, *formats.Request, formats.Query) (*formats.QueryResult, error) {
		asked++
		return nil, fmt.Errorf("the upstream was asked")
	}
	st := nugettest.New()
	v3 := &formattest.MemRemote{Docs: registrationUpstream([]string{"1.0.0"}, 64, true), Queries: queries}
	h := v2RemoteHost(t, v3, st, nil)
	seedV2(t, h, st, v2Version{id: "Acme.Widgets", version: "1.0.0", title: "Widgets", tags: "widgets"})
	r := get(t, h, http.MethodGet, "v2/Search()", withQuery("searchTerm='widgets'"))
	if d := readV2(t, r.Body.Bytes()); r.Code != http.StatusOK || len(d.entries) != 1 || d.entries[0]["Id"] != "Acme.Widgets" {
		t.Errorf("a v2 search of a v3 upstream's remote: %d %+v", r.Code, d)
	}

	st2 := nugettest.New()
	v2 := &formattest.MemRemote{Docs: map[string][]byte{canonDiscovery + "/" + indexFile: []byte(v2Service)}, Queries: queries}
	h = v2RemoteHost(t, v2, st2, nil)
	seedV2(t, h, st2, v2Version{id: "Acme.Widgets", version: "1.0.0", title: "Widgets", tags: "widgets"})
	r = doSearch(t, h, "q=widgets")
	if r.Code != http.StatusOK || !strings.Contains(r.Body.String(), `"id":"Acme.Widgets"`) {
		t.Errorf("a v3 search of a v2 upstream's remote: %d %s", r.Code, r.Body.String())
	}
	if asked != 0 {
		t.Errorf("the upstream was asked %d times", asked)
	}
}
