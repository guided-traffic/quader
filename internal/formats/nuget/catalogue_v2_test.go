package nuget

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/nuget/odata"
	"github.com/guided-traffic/quader/internal/formats/nuget/remote"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// v2SearchFeed is an answer of a v2 Search(): entries named by their title alone, as Chocolatey writes them, and m:count as given.
func v2SearchFeed(count int, ids ...string) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, `<feed xml:base="%s" xmlns="http://www.w3.org/2005/Atom" xmlns:d="http://schemas.microsoft.com/ado/2007/08/dataservices"`+
		` xmlns:m="http://schemas.microsoft.com/ado/2007/08/dataservices/metadata"><m:count>%d</m:count>`, v2Upstream, count)
	for _, id := range ids {
		fmt.Fprintf(&b, `<entry><title type="text">%s</title><m:properties><d:Version>1.0.0-Beta</d:Version>`+
			`<d:Description>About %s</d:Description><d:Tags> admin  tools </d:Tags><d:DownloadCount m:type="Edm.Int32">42</d:DownloadCount>`+
			`</m:properties></entry>`, id, id)
	}
	return []byte(b.String() + `</feed>`)
}

// v2CatalogueDocs are the documents of a repository whose upstream is a v2 feed: its service document and the first page of acme.a.
func v2CatalogueDocs(first []byte) map[string][]byte {
	return map[string][]byte{canonDiscovery + "/" + indexFile: []byte(v2Service), V2PagePath("acme.a", 0): first}
}

// TestR_NUGET_035_ALookupOnAV2UpstreamReadsEveryPageOfTheIDsFeed: a lookup on a remote of a v2 upstream reads the first page of the ID's
// feed through the repository's documents and each next page at the address the page before names, one request each; it answers every
// version newest first with what its entry tells (unlisted for a date of 1900, the size and the date announced; a pre-release is the engine's flag, Q-ARCH-1507) and the
// newest entry's description, tags, links and dependencies. An ID the upstream does not have and a feed without an entry are not found
// without a request; a next page the upstream does not have is an upstream that contradicts itself.
func TestR_NUGET_035_ALookupOnAV2UpstreamReadsEveryPageOfTheIDsFeed(t *testing.T) {
	next := v2Upstream + "FindPackagesById?id='Acme.A'&$skiptoken='1.1.0','Acme.A'"
	last := strings.Replace(string(v2MirrorPage("Acme.A", [][3]string{{"2.0.0-RC.1", "2026", "0"}, {"2.0.0", "2026", "1500"}}, "")),
		`<d:Version>2.0.0</d:Version>`, `<d:Version>2.0.0</d:Version><d:Description>The newest</d:Description><d:Tags>acme tools</d:Tags>`+
			`<d:ProjectUrl>https://acme.example/a</d:ProjectUrl><d:Dependencies>Acme.B:[1.0.0, ):net8.0</d:Dependencies>`, 1)
	u, reads, err := formattest.CatalogueUpstream(formattest.CatalogueCase{
		Base: v2Upstream,
		Documents: v2CatalogueDocs(v2MirrorPage("Acme.A", [][3]string{{"1.0.0", "1900", "1200"}, {"1.1.0", "2026", "1300"}},
			"FindPackagesById?id='Acme.A'&amp;$skiptoken='1.1.0','Acme.A'")),
		Answers: map[string]formattest.CannedAnswer{next: {Body: []byte(last)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	p, err := (remoteAdapter{}).Package(context.Background(), u, "Acme.A", discover.VersionsRequest{Limit: 10})
	if err != nil || !p.Found || p.Name != "acme.a" || p.Total != 4 || !p.Done {
		t.Fatalf("Package = %+v, %v", p, err)
	}
	var got []string
	for _, v := range p.Versions {
		got = append(got, fmt.Sprintf("%s/%d/%s/%v", v.Version, v.Size, v.Published.Format(time.DateOnly), v.Flags))
	}
	want := []string{"2.0.0/1500/2026-01-02/[]", "2.0.0-rc.1/0/2026-01-02/[]", "1.1.0/1300/2026-01-02/[]", "1.0.0/1200/0001-01-01/[unlisted]"}
	if !slices.Equal(got, want) {
		t.Errorf("versions %v\nwant %v", got, want)
	}
	if p.Description != "The newest" || !slices.Equal(p.Keywords, []string{"acme", "tools"}) || p.About.Version != "2.0.0" ||
		len(p.About.Links) != 1 || p.About.Links[0].URL != "https://acme.example/a" || len(p.About.Dependencies) != 1 ||
		p.About.Dependencies[0] != (discover.Dependency{Name: "Acme.B", Range: "[1.0.0, )", Group: "net8.0"}) {
		t.Errorf("the newest entry's facts: %q %v %+v", p.Description, p.Keywords, p.About)
	}
	if n := reads(); n != 3 { // the service document, the first page and the one request of the next page
		t.Errorf("%d reads, want 3", n)
	}

	for _, name := range []string{"acme.missing", "acme.empty"} {
		docs := v2CatalogueDocs(v2MirrorPage("Acme.A", nil, ""))
		docs[V2PagePath("acme.empty", 0)] = v2MirrorPage("Acme.Empty", nil, "")
		u, reads, _ := formattest.CatalogueUpstream(formattest.CatalogueCase{Base: v2Upstream, Documents: docs})
		if p, err := (remoteAdapter{}).Package(context.Background(), u, name, discover.VersionsRequest{Limit: 10}); err != nil || p.Found {
			t.Errorf("%s: %+v, %v", name, p, err)
		}
		if n := reads(); n != 2 {
			t.Errorf("%s: %d reads, want the service document and the first page", name, n)
		}
	}

	u, _, _ = formattest.CatalogueUpstream(formattest.CatalogueCase{Base: v2Upstream, Documents: v2CatalogueDocs(
		v2MirrorPage("Acme.A", [][3]string{{"1.0.0", "2026", "10"}}, "FindPackagesById?id='Acme.A'&amp;$skip=1"))})
	if _, err := (remoteAdapter{}).Package(context.Background(), u, "acme.a", discover.VersionsRequest{Limit: 10}); codeOfErr(err) !=
		string(errs.CodeNuGetInvalidUpstreamDocument) {
		t.Errorf("a next page the upstream does not have: %v", err)
	}
}

// TestR_NUGET_035_ASearchOfAV2UpstreamAsksItsSearchForTheNewestVersionOfEachPackage: the capabilities of a v2 upstream offer its search
// with a hint of its own and the announced sizes; a page asks Search() for the newest version of each package, pre-releases included, at
// the cursor's offset. A count past the page is the total; Chocolatey's count of the page alone is no total, so a full page continues;
// a page shorter than asked ends the search and is the total.
func TestR_NUGET_035_ASearchOfAV2UpstreamAsksItsSearchForTheNewestVersionOfEachPackage(t *testing.T) {
	search := v2Upstream + "Search()?$filter=IsAbsoluteLatestVersion&searchTerm=%27git%20tools%27&targetFramework=%27%27&includePrerelease=true" +
		"&semVerLevel=2.0.0&$inlinecount=allpages"
	for _, c := range []struct {
		name    string
		answers map[string][]byte
		totals  []int
		hits    []string
	}{
		{"a count of every page", map[string][]byte{
			search + "&$top=2": v2SearchFeed(3, "git", "Git.Install"), search + "&$skip=2&$top=2": v2SearchFeed(3, "gittfs"),
		}, []int{3, 3}, []string{"git", "git.install", "gittfs"}},
		{"a count of the page alone", map[string][]byte{
			search + "&$top=2": v2SearchFeed(2, "git", "Git.Install"), search + "&$skip=2&$top=2": v2SearchFeed(1, "gittfs"),
		}, []int{-1, 3}, []string{"git", "git.install", "gittfs"}},
	} {
		answers := map[string]formattest.CannedAnswer{}
		for k, v := range c.answers {
			answers[k] = formattest.CannedAnswer{Body: v}
		}
		u, _, err := formattest.CatalogueUpstream(formattest.CatalogueCase{
			Base: v2Upstream, Documents: map[string][]byte{canonDiscovery + "/" + indexFile: []byte(v2Service)}, Answers: answers,
		})
		if err != nil {
			t.Fatal(err)
		}
		caps, err := (remoteAdapter{}).CatalogueCaps(context.Background(), u)
		if err != nil || caps.Search != discover.SearchUpstream || caps.SearchHint != discover.SearchHintNuGetV2Search || caps.Sizes != "known" {
			t.Fatalf("caps %+v, %v", caps, err)
		}
		q := discover.SearchQuery{Text: " git tools ", Limit: 2}
		var totals []int
		var hits []string
		for range 3 {
			p, err := (remoteAdapter{}).Search(context.Background(), u, q)
			if err != nil {
				t.Fatalf("%s: %v", c.name, err)
			}
			totals = append(totals, p.Total)
			for _, h := range p.Hits {
				hits = append(hits, h.Name)
				if h.Latest != "1.0.0-beta" || !strings.EqualFold(h.Description, "About "+h.Name) ||
					!slices.Equal(h.Keywords, []string{"admin", "tools"}) || h.Downloads == nil || *h.Downloads != 42 {
					t.Errorf("%s: hit %+v", c.name, h)
				}
			}
			if p.Done {
				break
			}
			q.Cursor = p.Cursor
		}
		if !slices.Equal(totals, c.totals) || !slices.Equal(hits, c.hits) {
			t.Errorf("%s: totals %v hits %v, want %v %v", c.name, totals, hits, c.totals, c.hits)
		}
	}

	u, _, _ := formattest.CatalogueUpstream(formattest.CatalogueCase{
		Base: v2Upstream, Documents: map[string][]byte{canonDiscovery + "/" + indexFile: []byte(v2Service)},
		Answers: map[string]formattest.CannedAnswer{search + "&$top=2": {Status: http.StatusServiceUnavailable}},
	})
	if _, err := (remoteAdapter{}).Search(context.Background(), u, discover.SearchQuery{Text: "git tools", Limit: 2}); codeOfErr(err) !=
		string(errs.CodeUpstreamError) {
		t.Errorf("a failed search: %v", err)
	}
}

// TestR_NUGET_045_ASearchHitReadsOnlyKeptProperties: what the catalogue's search tells of a hit comes from the properties the reader of a
// search keeps.
func TestR_NUGET_045_ASearchHitReadsOnlyKeptProperties(t *testing.T) {
	answer := []byte(strings.Replace(string(v2SearchFeed(1, "Acme.A")), "</m:properties>",
		"<d:Summary>In short</d:Summary><d:MailingListUrl>https://acme.example/list</d:MailingListUrl><d:Copyright>Acme</d:Copyright></m:properties>", 1))
	kept, err := remote.NewBudget(context.Background(), 1<<20).V2Search(answer, 1)
	if err != nil {
		t.Fatal(err)
	}
	whole, err := odata.ReadFeed(answer, 1<<20, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	a, okA := v2Hit(kept.Entries[0])
	b, okB := v2Hit(whole.Entries[0])
	if !okA || !okB || a.Description == "" || len(a.Keywords) != 2 || !reflect.DeepEqual(a, b) {
		t.Errorf("the hit read with the list: %+v\nread whole: %+v", a, b)
	}
}
