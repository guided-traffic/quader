package composer

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// keepingUpstream is an upstream whose repository stores nothing and that lends a keeper, as the catalogue's does; it counts what is read
// of each document.
type keepingUpstream struct {
	discover.Upstream
	reads map[string]int
	kept  map[string]any
}

func (u *keepingUpstream) Document(ctx context.Context, path, variant string) ([]byte, bool, error) {
	u.reads[path]++
	return u.Upstream.Document(ctx, path, variant)
}

func (u *keepingUpstream) Kept(ctx context.Context, path, variant string, parse discover.KeepParse) (any, bool, error) {
	if v, ok := u.kept[path]; ok {
		return v, true, nil
	}
	doc, found, err := u.Document(ctx, path, variant)
	if err != nil || !found {
		return nil, false, err
	}
	v, _, err := parse(ctx, doc)
	if err != nil {
		return nil, false, err
	}
	u.kept[path] = v
	return v, true, nil
}

// TestR_COMPOSER_018_TheCatalogueReadsPackagesJSONOnce: of a remote that stores no packages.json the catalogue's keeper holds it, so the
// capabilities and every search read it once; one that is no Composer 2 repository's is not kept. Unit, documents under 1 KB.
func TestR_COMPOSER_018_TheCatalogueReadsPackagesJSONOnce(t *testing.T) {
	root := map[string][]byte{UpstreamDiscoveryPath: []byte(`{"metadata-url":"/p2/%package%.json","search":"/search.json?q=tools&s=%query%"}`)}
	over := func(documents map[string][]byte) *keepingUpstream {
		u, _, err := formattest.CatalogueUpstream(formattest.CatalogueCase{Base: kitUpstream, Documents: documents, Answers: map[string]formattest.CannedAnswer{
			kitUpstream + "search.json?q=tools&s=red":  {Body: []byte(`{"total":1,"results":[{"name":"kit/red"}]}`)},
			kitUpstream + "search.json?q=tools&s=blue": {Body: []byte(`{"total":1,"results":[{"name":"kit/blue"}]}`)},
		}})
		if err != nil {
			t.Fatal(err)
		}
		return &keepingUpstream{Upstream: u, reads: map[string]int{}, kept: map[string]any{}}
	}
	u, a := over(root), remoteAdapter{f: New()}
	if caps, err := a.CatalogueCaps(t.Context(), u); err != nil || caps.Search != discover.SearchUpstream {
		t.Fatalf("the capabilities: %+v, %v", caps, err)
	}
	for _, word := range []string{"red", "blue"} {
		if p, err := a.Search(t.Context(), u, discover.SearchQuery{Text: word, Limit: 2}); err != nil || len(p.Hits) != 1 || p.Hits[0].Name != "kit/"+word {
			t.Fatalf("the search of %s: %+v, %v", word, p, err)
		}
	}
	if n := u.reads[UpstreamDiscoveryPath]; n != 1 {
		t.Errorf("packages.json was read %d times for the capabilities and two searches, want once", n)
	}

	u = over(map[string][]byte{UpstreamDiscoveryPath: []byte(`<html></html>`)})
	for range 2 {
		if _, err := a.CatalogueCaps(t.Context(), u); err == nil {
			t.Fatal("a web page is read as packages.json")
		}
	}
	if n := u.reads[UpstreamDiscoveryPath]; n != 2 || len(u.kept) != 0 {
		t.Errorf("a web page was read %d times and %d documents are kept, want it read at each call and none kept", n, len(u.kept))
	}
}
