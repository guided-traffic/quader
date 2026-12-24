package rubygems

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// catalogueUpstream is the kit's fake upstream over the kit gem's info file and the search answers given, by the address asked.
func catalogueUpstream(t *testing.T, answers map[string]string) (discover.Upstream, func() int) {
	t.Helper()
	canned := map[string]formattest.CannedAnswer{}
	for k, v := range answers {
		canned[kitUpstream+pathSearch+"?page=1&query="+k] = formattest.CannedAnswer{Body: []byte(v)}
	}
	u, reads, err := formattest.CatalogueUpstream(formattest.CatalogueCase{
		Base: kitUpstream, Answers: canned, Documents: map[string][]byte{names.InfoPath(kitGem): kitInfo("1.0.0", kitKept, kitRefused, "2.0.0.rc1")},
	})
	if err != nil {
		t.Fatal(err)
	}
	return u, reads
}

func hitNames(hits []discover.Hit) []string {
	var out []string
	for _, h := range hits {
		out = append(out, h.Name)
	}
	return out
}

// TestR_GEMS_018_TheSearchFindsAGemByItsName: the search reads the first page of the source's search API, a gem whose exact name is the
// text first, from the page where the page names it (its summary and downloads), else from its info file (its newest version, a
// prerelease included, and no summary); a name that is no gem name left out; the hits a call at a time by the cursor, the pinned gem
// once; a total where the page is not full; a full page ends the window; a 404 turns the search off (Q-GEMS-50). Unit, milliseconds;
// answers of a few hundred bytes.
func TestR_GEMS_018_TheSearchFindsAGemByItsName(t *testing.T) {
	ctx := context.Background()
	page := `[{"name":"kitcore-ext","info":"An extension.","version":"0.1.0","downloads":12},` +
		`{"name":"kitcore","info":"The kit's core.","version":"1.9.7","downloads":56000},{"name":"-","version":"1"},` +
		`{"name":"Kit_Tools","info":"","version":"bad version","downloads":0}]`
	u, reads := catalogueUpstream(t, map[string]string{"kitcore": page, "kit": `[{"name":"kit-tools","version":"0.3.0"}]`})
	a := remoteAdapter{}
	caps, err := a.CatalogueCaps(ctx, u)
	if err != nil || caps.Search != discover.SearchUpstream || caps.SearchHint != discover.SearchHintRubyGemsSearch ||
		caps.SearchWindow != searchWindow || caps.Hosts != nil || caps.Sites != nil || caps.Guide != discover.NameGuideRubyGems {
		t.Fatalf("caps %+v, %v; want the source's search on its own host, no site and the guide", caps, err)
	}

	got, err := a.Search(ctx, u, discover.SearchQuery{Text: " kitcore ", Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{kitGem, "kitcore-ext", "Kit_Tools"}; !slices.Equal(hitNames(got.Hits), want) || !got.Done || got.Truncated || got.Total != 3 {
		t.Fatalf("hits %v done %v truncated %v total %d, want %v, done and 3", hitNames(got.Hits), got.Done, got.Truncated, got.Total, want)
	}
	if h := got.Hits[0]; h.Description != "The kit's core." || h.Latest != kitRefused || h.Downloads == nil || *h.Downloads != 56000 {
		t.Errorf("the gem the text names %+v, want the page's hit", h)
	}
	if h := got.Hits[2]; h.Latest != "" || h.Downloads != nil {
		t.Errorf("a hit of no version and no downloads %+v", h)
	}
	if n := reads(); n != 1 {
		t.Errorf("%d reads, want the page alone: the page names the gem", n)
	}

	// The page does not name the gem the text names: its info file does.
	got, err = a.Search(ctx, u, discover.SearchQuery{Text: "kitcore", Limit: 1, Cursor: nil})
	if err != nil || len(got.Hits) != 1 || got.Done || got.Cursor == nil {
		t.Fatalf("page 1 of 1 hit %+v, %v", got, err)
	}
	next, err := a.Search(ctx, u, discover.SearchQuery{Text: "kitcore", Limit: 1, Cursor: got.Cursor})
	if err != nil || !slices.Equal(hitNames(next.Hits), []string{"kitcore-ext"}) {
		t.Fatalf("page 2 %+v, %v; want kitcore-ext", next, err)
	}
	u2, reads2 := catalogueUpstream(t, map[string]string{
		kitGem: `[{"name":"kitcore-ext","info":"An extension.","version":"0.1.0"}]`, "kit+core": `[]`,
	})
	got, err = a.Search(ctx, u2, discover.SearchQuery{Text: kitGem, Limit: 10})
	if err != nil || !slices.Equal(hitNames(got.Hits), []string{kitGem, "kitcore-ext"}) || got.Total != 2 {
		t.Fatalf("a gem the page does not name: %+v, %v", got, err)
	}
	if h := got.Hits[0]; h.Latest != "2.0.0.rc1" || h.Description != "" {
		t.Errorf("the gem from its info file %+v, want its newest version 2.0.0.rc1 and no summary", h)
	}
	if n := reads2(); n != 2 {
		t.Errorf("%d reads, want the page and the info file", n)
	}
	// A text that is no gem's name reads no info file.
	if got, err = a.Search(ctx, u2, discover.SearchQuery{Text: "kit core", Limit: 10}); err != nil || len(got.Hits) != 0 || !got.Done ||
		got.Total != 0 || reads2() != 3 {
		t.Errorf("a text that is no gem's name: %+v, %v, %d reads, want an empty page after one more read", got, err, reads2())
	}

	// A full page is the window's end: no total, truncated.
	full := "["
	for i := range searchWindow {
		if i > 0 {
			full += ","
		}
		full += `{"name":"kit` + string(rune('a'+i%26)) + string(rune('a'+i/26)) + `","version":"1.0.0"}`
	}
	u3, _ := catalogueUpstream(t, map[string]string{"kit": full + "]"})
	if got, err = a.Search(ctx, u3, discover.SearchQuery{Text: "kit", Limit: discover.MaxSearchHits}); err != nil ||
		len(got.Hits) != searchWindow || !got.Done || !got.Truncated || got.Total != -1 {
		t.Errorf("a full page: %d hits done %v truncated %v total %d, %v", len(got.Hits), got.Done, got.Truncated, got.Total, err)
	}

	// A source without the search API, and a cursor this format did not write.
	if _, err = a.Search(ctx, u3, discover.SearchQuery{Text: "absent", Limit: 10}); !isUnavailable(err) {
		t.Errorf("a 404 of the search API: %v, want unavailable", err)
	}
	if _, err = a.Search(ctx, u, discover.SearchQuery{Text: "kitcore", Limit: 10, Cursor: discover.Cursor(`{"offset":-1}`)}); err == nil {
		t.Error("a forged cursor was taken")
	}
}

func isUnavailable(err error) bool {
	_, ok := err.(*discover.UnavailableError) //nolint:errorlint // Search answers the error itself
	return ok
}

// TestR_GEMS_018_AMirrorPassReadsTheNamesItsPatternsName: a pass takes the include's patterns without a wildcard that are gem names the
// scope admits, as written and once, a page at a time; a gem's plan is every .gem its info file lists, newest version first and the pure
// gem before a platform's, none marked a pre-release (the engine marks it, Q-ARCH-1509); a gem the source does not have plans nothing (R-GEMS-018). Unit, milliseconds; an info
// file of a few lines.
func TestR_GEMS_018_AMirrorPassReadsTheNamesItsPatternsName(t *testing.T) {
	ctx := context.Background()
	a := remoteAdapter{}
	admits := func(n string) bool { return n != "refused" }
	rq := discover.PageRequest{Method: discover.MethodNames, Limit: 2, Scope: discover.Scope{
		Include: []string{"rails", "nokogiri", "rack*", "refused", "Acme_Tools", "rails", "kit core"}, Admits: admits,
	}}
	p1, err := a.MirrorNames(ctx, nil, rq)
	if err != nil || !slices.Equal(p1.Names, []string{"Acme_Tools", "nokogiri"}) || p1.Done {
		t.Fatalf("page 1 %+v, %v", p1, err)
	}
	rq.Cursor = p1.Cursor
	if p2, err := a.MirrorNames(ctx, nil, rq); err != nil || !slices.Equal(p2.Names, []string{"rails"}) || !p2.Done {
		t.Fatalf("page 2 %+v, %v", p2, err)
	}
	if _, err := a.MirrorNames(ctx, nil, discover.PageRequest{Method: discover.MethodListing}); err != discover.ErrMethodUnavailable { //nolint:errorlint // the sentinel itself
		t.Errorf("a listing: %v", err)
	}

	info := "---\n1.0.0 |checksum:aa\n1.1.0.rc1 |checksum:bb\n1.1.0-x86_64-linux |checksum:cc\n1.1.0 |checksum:dd\n"
	u, _, err := formattest.CatalogueUpstream(formattest.CatalogueCase{Base: kitUpstream, Documents: map[string][]byte{"info/nokogiri": []byte(info)}})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := a.MirrorPlan(ctx, u, "nokogiri")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, it := range plan.Items {
		mark := ""
		if it.Prerelease {
			mark = " (prerelease)"
		}
		got = append(got, it.Version+" "+it.Path+mark)
	}
	want := []string{
		"1.1.0 gems/nokogiri-1.1.0.gem", "1.1.0 gems/nokogiri-1.1.0-x86_64-linux.gem",
		"1.1.0.rc1 gems/nokogiri-1.1.0.rc1.gem", "1.0.0 gems/nokogiri-1.0.0.gem",
	}
	if !slices.Equal(got, want) {
		t.Errorf("plan %q, want %q", got, want)
	}
	if plan, err := a.MirrorPlan(ctx, u, "absent"); err != nil || len(plan.Items) != 0 {
		t.Errorf("a gem the source does not have: %+v, %v", plan, err)
	}
}

// TestR_GEMS_018_AVersionsFilesAreNamedByPlatformAndPlannedByName: the catalogue names each platform of a version once and never a
// content address, a platform whose line writes it with an operator included; a pass plans every file under the name its line lists; a
// line whose file name reads as no file or as another gem's is planned and probed by neither. Unit, milliseconds; an info file of a few
// lines.
func TestR_GEMS_018_AVersionsFilesAreNamedByPlatformAndPlannedByName(t *testing.T) {
	ctx := context.Background()
	a := remoteAdapter{}
	info := "---\n1.0 |checksum:aa\n1.0-arm64-darwin |checksum:bb\n1.0-0a6fa489 |checksum:cc,platform:arm64-darwin\n" +
		"1.0-1bc2ffee |checksum:dd,platform:= x86_64-linux\n1.0-mswin32 |checksum:ee\n1.0-java-17 |checksum:ff\n" +
		"2.0-java-17 |checksum:ab\n"
	u, _, err := formattest.CatalogueUpstream(formattest.CatalogueCase{Base: kitUpstream, Documents: map[string][]byte{"info/acme": []byte(info)}})
	if err != nil {
		t.Fatal(err)
	}
	p, err := a.Package(ctx, u, "acme", discover.VersionsRequest{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, v := range p.Versions {
		got[v.Version] = strings.Join(v.Platforms, " ")
	}
	if got["1.0"] != "ruby arm64-darwin x86_64-linux mswin32 java-17" {
		t.Errorf("the platforms of 1.0: %q", got["1.0"])
	}
	plan, err := a.MirrorPlan(ctx, u, "acme")
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, it := range plan.Items {
		paths = append(paths, it.Path)
	}
	slices.Sort(paths)
	if want := []string{
		"gems/acme-1.0-0a6fa489.gem", "gems/acme-1.0-1bc2ffee.gem", "gems/acme-1.0-arm64-darwin.gem", "gems/acme-1.0-mswin32.gem", "gems/acme-1.0.gem",
	}; !slices.Equal(paths, want) {
		t.Errorf("planned %q, want %q", paths, want)
	}
	if _, ok, err := a.VersionProbe(ctx, u, "acme", "2.0"); ok || err != nil {
		t.Errorf("a version without a file the remote serves is probed: %t %v", ok, err)
	}
}
