package composer

import (
	"context"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// catalogueUpstream is the kit's fake upstream over the kit's documents with the root and the search answers given.
func catalogueUpstream(t *testing.T, root string, answers map[string]formattest.CannedAnswer) (discover.Upstream, func() int) {
	t.Helper()
	u, reads, err := formattest.CatalogueUpstream(formattest.CatalogueCase{Base: kitUpstream, Answers: answers, Documents: map[string][]byte{
		UpstreamDiscoveryPath:           []byte(root),
		documentPath(kitPackage, false): kitDocument("1.0.0", kitKept, kitRefused),
		documentPath(kitPackage, true):  kitDocument(kitDev),
	}})
	if err != nil {
		t.Fatal(err)
	}
	return u, reads
}

// TestR_COMPOSER_018_TheSearchFindsAPackageByItsName: Drupal's search finds no package by a name with its vendor [V-live]; a search
// for a package's name answers the package first from its document, then the upstream's hits without it; the hits are named in lower
// case, a virtual package left out, an abandoned one marked deprecated, a count of 0 downloads none; the upstream's next is followed on
// the search's own address, and a cursor naming another address is refused (Q-COMPOSER-40). Unit, milliseconds; answers of a few
// hundred bytes.
func TestR_COMPOSER_018_TheSearchFindsAPackageByItsName(t *testing.T) {
	ctx := context.Background()
	root := `{"metadata-url":"/p2/%package%.json","search":"/search.json?s=%query%"}`
	first := kitUpstream + "search.json?s=kit%2Fcore"
	answers := map[string]formattest.CannedAnswer{
		first: {Body: []byte(`{"results":[{"name":"kit/old","description":"Old.","downloads":0,"abandoned":true},` +
			`{"name":"kit/core","description":"Again."},{"name":"kit/virtual","virtual":true}],"total":3,"next":"` + kitUpstream + `search.json?s=kit%2Fcore&page=2"}`)},
		kitUpstream + "search.json?s=kit%2Fcore&page=2": {Body: []byte(`{"results":[{"name":"Kit/Tools","description":"Tools.","downloads":7}],"total":4}`)},
	}
	u, reads := catalogueUpstream(t, root, answers)
	caps, err := (remoteAdapter{}).CatalogueCaps(ctx, u)
	if err != nil || caps.Search != discover.SearchUpstream || caps.SearchHint != discover.SearchHintComposerSearch || caps.SearchWindow != searchWindow || caps.Hosts != nil {
		t.Fatalf("caps %+v, %v; want the upstream's search on its own host with the hint composerSearch", caps, err)
	}
	a := remoteAdapter{f: New()}
	page, err := a.Search(ctx, u, discover.SearchQuery{Text: "kit/core", Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, h := range page.Hits {
		got = append(got, h.Name)
	}
	if want := []string{kitPackage, "kit/old", "kit/tools"}; !slices.Equal(got, want) || !page.Done || page.Total != 4 {
		t.Fatalf("hits %v done %v total %d, want %v, done and the upstream's 4", got, page.Done, page.Total, want)
	}
	if h := page.Hits[0]; h.Latest != kitRefused {
		t.Errorf("the package the text names: latest %q, want %s", h.Latest, kitRefused)
	}
	if h := page.Hits[1]; !slices.Equal(h.Flags, []string{"deprecated"}) || h.Downloads != nil {
		t.Errorf("the abandoned hit %+v, want deprecated and no downloads", h)
	}
	if h := page.Hits[2]; h.Downloads == nil || *h.Downloads != 7 {
		t.Errorf("the last hit %+v, want 7 downloads", h)
	}
	// packages.json twice (caps, search), the two documents, the two pages.
	if n := reads(); n != 6 {
		t.Errorf("%d reads, want 6", n)
	}
	// A page at a time: the cursor goes on where the first call ended, the pinned package left out.
	p1, err := a.Search(ctx, u, discover.SearchQuery{Text: "kit/core", Limit: 2})
	if err != nil || len(p1.Hits) != 2 || p1.Done || p1.Cursor == nil {
		t.Fatalf("page 1 %+v, %v", p1, err)
	}
	p2, err := a.Search(ctx, u, discover.SearchQuery{Text: "kit/core", Limit: 2, Cursor: p1.Cursor})
	if err != nil || len(p2.Hits) != 1 || p2.Hits[0].Name != "kit/tools" || !p2.Done {
		t.Fatalf("page 2 %+v, %v; want kit/tools and done", p2, err)
	}
	forged := discover.Cursor(`{"page":"https://elsewhere.test/search.json?s=kit"}`)
	if _, err := a.Search(ctx, u, discover.SearchQuery{Text: "kit", Limit: 2, Cursor: forged}); err == nil {
		t.Error("a cursor naming another host was followed")
	}
	// Drupal's search does not find a name it has by that name: the package is the first hit and counted beside the upstream's.
	u, _ = catalogueUpstream(t, root, map[string]formattest.CannedAnswer{first: {Body: []byte(`{"results":[{"name":"kit/other"}],"total":1}`)}})
	if p, err := a.Search(ctx, u, discover.SearchQuery{Text: "kit/core", Limit: 10}); err != nil || len(p.Hits) != 2 || p.Hits[0].Name != kitPackage || p.Total != 2 {
		t.Errorf("a search the upstream answers without the name: %+v, %v; want kit/core first and a total of 2", p, err)
	}
	// A text that is no name reads no document.
	u, reads = catalogueUpstream(t, root, map[string]formattest.CannedAnswer{kitUpstream + "search.json?s=kit": {Body: []byte(`{"results":[],"total":0}`)}})
	if p, err := a.Search(ctx, u, discover.SearchQuery{Text: "kit", Limit: 2}); err != nil || len(p.Hits) != 0 || !p.Done {
		t.Errorf("a search of kit: %+v, %v", p, err)
	}
	if n := reads(); n != 2 {
		t.Errorf("a search of a word read %d times, want packages.json and the page", n)
	}
}

// TestR_COMPOSER_018_TheLookupNamesVersionsAsPackagistDoes: the lookup lists 1.9.7, 1.2.0, 1.0.0 and dev-main, not Composer's normalized
// 1.9.7.0, and the probe takes either form (Q-COMPOSER-41, closing H-4224). Unit, milliseconds.
func TestR_COMPOSER_018_TheLookupNamesVersionsAsPackagistDoes(t *testing.T) {
	ctx := context.Background()
	u, _ := catalogueUpstream(t, string(kitRoot), nil)
	a := remoteAdapter{f: New()}
	info, err := a.Package(ctx, u, "Kit/Core", discover.VersionsRequest{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, v := range info.Versions {
		got = append(got, v.Version)
	}
	if want := []string{kitRefused, kitKept, "1.0.0", kitDev}; !slices.Equal(got, want) {
		t.Errorf("versions %v, want %v", got, want)
	}
	for _, v := range []string{"1.2.0", "v1.2.0", "1.2.0.0"} {
		p, ok, err := a.VersionProbe(ctx, u, kitPackage, v)
		if err != nil || !ok || p.Version != kitKept || len(p.Files) != 1 || p.Files[0].Path != kitDist(kitKept) {
			t.Errorf("VersionProbe(%s) = %+v %v %v, want %s's archive", v, p, ok, err, kitKept)
		}
	}
}
