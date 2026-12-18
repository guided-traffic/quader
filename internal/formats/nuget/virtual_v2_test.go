package nuget

import (
	"context"
	"crypto/sha512"
	"encoding/base64"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/nuget/nugettest"
	"github.com/guided-traffic/quader/internal/formats/nuget/remote"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/repository"
)

// The v2 feed of a virtual repository (R-NUGET-047) and the merge of a remote member whose upstream speaks v2: in memory over the
// format's own merge, milliseconds, documents of a few KiB.

const v2FeedOfAll = "https://quader.test/api/nuget/it/all/v2"

// remoteMemberRepo is a remote member of the v2 upstream, as the snapshot builds it.
func remoteMemberRepo(t *testing.T, id int64, key string) repository.Repository {
	t.Helper()
	cat := catalog.NewRegistry()
	cat.Register(formats.CatalogEntry(New()))
	r, err := repository.Build(id, 1, qr(key), repository.Remote, string(ID), []byte(`{"remote":{"url":"`+v2Upstream+`"}}`), cat)
	if err != nil {
		t.Fatal(err)
	}
	r.ID, r.Lifecycle = strconv.FormatInt(id, 10), repository.Active
	return r
}

// v2VirtualHost is the virtual repository "all" over a local member "local" (id 2) and a remote member "up" (id 3) of the v2 upstream
// m, with the twin st.
func v2VirtualHost(t *testing.T, res *mergeResolver, m *formattest.MemRemote, st *nugettest.Store) *formattest.Host {
	t.Helper()
	f := New()
	res.f = f
	if res.scope == nil {
		res.scope = allScope()
	}
	res.plan = &formats.VirtualPlan{Admitted: true, Members: []formats.PlannedMember{
		memberAt(2, "local", formats.TierLocal, 0), memberAt(3, "up", formats.TierRemote, 1),
	}}
	local := repository.Repository{ID: "2", Name: qr("local"), Class: repository.Local, Format: string(ID)}
	return formattest.NewHost(f, formattest.HostOptions{
		Class: formats.Virtual, RepoKey: "all", Data: st, Resolver: res, Remote: m,
		Members: []repository.Repository{local, remoteMemberRepo(t, 3, "up")},
	})
}

// v2MemberPage is a remote member's document of the merge: the first page of the v2 upstream's feed, which v2MergedPage asks for.
func v2MemberPage(key string, position int, page []byte) formats.MemberDocument {
	return formats.MemberDocument{Member: formats.RepoRef{ID: 3, Name: qr(key), Class: formats.Remote, Format: ID}, Tier: formats.TierRemote, Position: position, Doc: page}
}

// TestR_NUGET_047_AnIDThroughTheV2FeedOfAVirtualRepositoryIsTheMergeOfItsMembers: FindPackagesById of a virtual repository answers the
// merge of R-NUGET-017 over a local member and a remote member of a v2 upstream, whose feed of two pages the merge reads whole: the
// local member's version wins its number, the remote's others follow, each with the virtual repository's addresses; a version of the
// remote not cached carries the SHA-512 its upstream announced, the local's what the local stores. The feed read whole is the
// upstream's listing of the ID, recorded for the member (R-REPO-079); the version list merges the feed too.
func TestR_NUGET_047_AnIDThroughTheV2FeedOfAVirtualRepositoryIsTheMergeOfItsMembers(t *testing.T) {
	sum := sha512.Sum512([]byte("the package 2.0.0"))
	hashes := map[string][]byte{"2.0.0": sum[:]}
	page0 := v2FeedPage("Acme.Widgets", []string{"1.0.0", "1.1.0"}, hashes, "FindPackagesById?id='Acme.Widgets'&amp;$skiptoken='1.1.0'")
	m := &formattest.MemRemote{Docs: map[string][]byte{V2PagePath("acme.widgets", 1): v2FeedPage("Acme.Widgets", []string{"2.0.0"}, hashes, "")}}
	st := nugettest.New()
	res := &mergeResolver{}
	res.docs = func(p formats.Path) []formats.MemberDocument {
		if !strings.HasPrefix(p.Path, "acme.widgets/") {
			return nil // no member holds another ID
		}
		if strings.Contains(p.Path, canonRegistration) {
			return []formats.MemberDocument{localPart(t, "local", 0, rows.RegistrationVersion{VersionEntry: rows.VersionEntry{
				LowerVersion: "1.0.0", FullVersion: "1.0.0", DeclaredID: "Acme.Widgets", Listed: true,
			}, Metadata: []byte(`{"title":"Local widgets"}`)}), v2MemberPage("up", 1, page0)}
		}
		return []formats.MemberDocument{localFlat(t, "local", 0, "1.0.0"), v2MemberPage("up", 1, page0)}
	}
	h := v2VirtualHost(t, res, m, st)
	seedV2In(t, st, 2, 1, v2Version{id: "Acme.Widgets", version: "1.0.0", title: "Local widgets", downloads: 5})

	doc := v2Query(t, h, "v2/FindPackagesById()", "id='Acme.Widgets'&semVerLevel=2.0.0")
	if got := strings.Join(versionsOfDoc(doc), " "); got != "2.0.0 1.1.0 1.0.0" {
		t.Fatalf("versions %q", got)
	}
	top, local := doc.entries[0], doc.entries[2]
	if top["PackageHash"] != base64.StdEncoding.EncodeToString(sum[:]) || top["IsLatestVersion"] != "true" || top["@src"] != v2FeedOfAll+"/package/Acme.Widgets/2.0.0" {
		t.Errorf("the remote's 2.0.0: %v", top)
	}
	if local["Title"] != "Local widgets" || local["PackageSize"] != "2048" || local["VersionDownloadCount"] != "5" {
		t.Errorf("the local's 1.0.0: %v", local)
	}
	if len(st.UpstreamVersions) != 1 || st.UpstreamVersions[0].RepoID != 3 || strings.Join(st.UpstreamVersions[0].Versions, " ") != "1.0.0 1.1.0 2.0.0" {
		t.Errorf("the member's listing: %+v", st.UpstreamVersions)
	}
	r := get(t, h, http.MethodGet, "v3/flatcontainer/acme.widgets/index.json")
	if r.Code != http.StatusOK || r.Body.String() != `{"versions":["1.0.0","1.1.0","2.0.0"]}` {
		t.Errorf("the version list: %d %s", r.Code, r.Body.String())
	}
	if d := v2Query(t, h, "v2/FindPackagesById()", "id='Unknown.Pkg'"); len(d.entries) != 0 {
		t.Errorf("an ID no member holds: %+v", d)
	}
}

// TestR_NUGET_047_AV2SearchOfAVirtualRepositoryMergesItsMembers: every member is asked for the first $skip+$top entries, the local
// member from its rows and the remote member's v2 upstream through its Search(); the merge takes an ID's entries from the first member
// that answered it, puts an ID the searchTerm names exactly first, pages by the virtual repository's own $skip, and counts the members'
// entries less the duplicates.
func TestR_NUGET_047_AV2SearchOfAVirtualRepositoryMergesItsMembers(t *testing.T) {
	up := &v2SearchUpstream{ids: []string{"Acme.Widgets", "Remote.Only", "Widgets"}, pageCap: 10}
	m := &formattest.MemRemote{Docs: map[string][]byte{canonDiscovery + "/" + indexFile: []byte(v2Service)}, Queries: up.answer}
	st := nugettest.New()
	h := v2VirtualHost(t, &mergeResolver{}, m, st)
	seedV2In(t, st, 2, 1,
		v2Version{id: "Acme.Widgets", version: "1.0.0", title: "Widgets", tags: "widgets"},
		v2Version{id: "Other.Widgets", version: "1.0.0", title: "Widgets", tags: "widgets"})

	doc := v2Query(t, h, "v2/Search()", "$filter=IsLatestVersion&searchTerm='widgets'&$inlinecount=allpages&$top=10")
	var got []string
	for _, e := range doc.entries {
		got = append(got, e["Id"]+" "+e["Description"])
	}
	want := []string{"Widgets Widgets from up", "Acme.Widgets Widgets for tests", "Other.Widgets Widgets for tests", "Remote.Only Remote.Only from up"}
	if strings.Join(got, "|") != strings.Join(want, "|") || doc.count != "4" {
		t.Fatalf("merged %q count %q, want %q", got, doc.count, want)
	}
	for _, e := range doc.entries {
		if !strings.HasPrefix(e["@src"], v2FeedOfAll+"/package/") {
			t.Errorf("an entry names another feed: %v", e)
		}
	}
	doc = v2Query(t, h, "v2/Search()", "$filter=IsLatestVersion&searchTerm='widgets'&$skip=2&$top=1")
	if len(doc.entries) != 1 || doc.entries[0]["Id"] != "Other.Widgets" {
		t.Errorf("the page at $skip=2: %+v", doc.entries)
	}
	asked := up.params()
	if last := asked[len(asked)-1]; last.Get("$skip") != "" || last.Get("$top") != "3" || last.Get("$inlinecount") != "allpages" {
		t.Errorf("the remote member was asked %v", last)
	}
	if r := get(t, h, http.MethodGet, "v2/Search()", withQuery("searchTerm='widgets'&$skip=6000&$top=1")); r.Code != http.StatusOK {
		t.Errorf("a page past the bound: %d %s", r.Code, r.Body.String())
	}
}

// TestR_NUGET_047_AV2MembersMergedDocumentsAreTheFirstPageOfItsFeed: the version list and the registration index a virtual repository
// asks a remote member of a v2 upstream for are the first page of FindPackagesById, checked, mapped and stored as a page of the feed,
// so that the merge reads the next page the page names. Microseconds.
func TestR_NUGET_047_AV2MembersMergedDocumentsAreTheFirstPageOfItsFeed(t *testing.T) {
	up, _ := url.Parse(v2Upstream)
	rc := formats.RemoteContext{Upstream: up, Discovery: &remote.Discovery{V2: true}}
	a := New().Remote()
	page := v2FeedPage("Acme.Widgets", []string{"1.0.0"}, nil, "FindPackagesById?id='Acme.Widgets'&amp;$skiptoken='1.0.0'")
	for _, tc := range []struct{ path, variant string }{
		{"acme.widgets/index.json", VariantFlat}, {"acme.widgets/.registration/index.json", VariantRegistration},
	} {
		p := formats.Path{Path: tc.path}
		req, err := a.UpstreamRequest(context.Background(), rc, p, tc.variant)
		if err != nil || req.URL.String() != v2Upstream+"FindPackagesById()?id=%27acme.widgets%27&semVerLevel=2.0.0" {
			t.Errorf("%s %s: %v %v", tc.path, tc.variant, req, err)
		}
		prepared, err := a.PrepareFill(context.Background(), rc, p, tc.variant, strings.NewReader(string(page)), int64(len(page)))
		maps := map[string]bool{}
		for _, m := range prepared.Mappings {
			maps[m.Path.Path] = true
		}
		if err != nil || !maps[V2PagePath("acme.widgets", 1)] {
			t.Errorf("%s %s: the fill %+v %v", tc.path, tc.variant, prepared.Mappings, err)
		}
		if !a.ExpectsType(p, "application/atom+xml") {
			t.Errorf("%s: an Atom page is blocked", tc.path)
		}
	}
}
