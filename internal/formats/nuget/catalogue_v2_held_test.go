package nuget

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/nuget/remote"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// heldUpstream is the catalogue's upstream of a remote that holds the documents of held: Held answers them without a request, and so
// does Document; withheld, every request is refused, as the search guard refuses a withheld call's (Q-CUR-280).
type heldUpstream struct {
	discover.Upstream
	held     map[string][]byte
	withheld bool
}

func (h heldUpstream) Held(_ context.Context, path, _ string) ([]byte, bool, error) {
	d, ok := h.held[path]
	return d, ok, nil
}

func (h heldUpstream) Document(ctx context.Context, path, variant string) ([]byte, bool, error) {
	if d, ok := h.held[path]; ok {
		return d, true, nil
	}
	if h.withheld {
		return nil, false, discover.ErrWithheld
	}
	return h.Upstream.Document(ctx, path, variant)
}

func (h heldUpstream) Get(ctx context.Context, target *url.URL, accept string, max int64) (*discover.Response, error) {
	if h.withheld {
		return nil, discover.ErrWithheld
	}
	return h.Upstream.Get(ctx, target, accept, max)
}

// acmePages are the two pages of Acme.A's feed: 1.0.0 and 1.1.0, then 2.0.0-RC.1 and 2.0.0 at the next link.
func acmePages() (first, second []byte, next string) {
	next = v2Upstream + "FindPackagesById?id='Acme.A'&$skiptoken='1.1.0','Acme.A'"
	first = v2MirrorPage("Acme.A", [][3]string{{"1.0.0", "2026", "1200"}, {"1.1.0", "2026", "1300"}},
		"FindPackagesById?id='Acme.A'&amp;$skiptoken='1.1.0','Acme.A'")
	second = v2MirrorPage("Acme.A", [][3]string{{"2.0.0-RC.1", "2026", "0"}, {"2.0.0", "2026", "1500"}}, "")
	return first, second, next
}

// TestR_NUGET_035_ALookupOnAV2UpstreamReadsThePagesTheRemoteHolds: a lookup reads the pages of the ID's feed the remote holds and asks
// the upstream nothing for them, so a lookup the search guard withholds answers every version the remote holds (Q-NUGET-255); a later page
// the remote does not hold is asked at the next link of the page before. A withheld lookup cannot ask, so it answers the versions of the
// pages held before it, marked as a part of the feed, and nothing where the first page is not held (Q-NUGET-42900). A fake upstream in
// memory, two pages of two entries; microseconds.
func TestR_NUGET_035_ALookupOnAV2UpstreamReadsThePagesTheRemoteHolds(t *testing.T) {
	first, second, next := acmePages()
	service := canonDiscovery + "/" + indexFile
	all, firstPage := []string{"2.0.0", "2.0.0-rc.1", "1.1.0", "1.0.0"}, []string{"1.1.0", "1.0.0"}
	pages := func(ps ...[]byte) map[string][]byte {
		held := map[string][]byte{service: []byte(v2Service)}
		for n, p := range ps {
			if p != nil {
				held[V2PagePath("acme.a", n)] = p
			}
		}
		return held
	}
	for _, c := range []struct {
		name     string
		held     map[string][]byte
		withheld bool
		reads    int
		want     []string
		part     bool
		err      error
	}{
		{name: "both pages held", held: pages(first, second), want: all},
		{name: "both pages held, withheld", held: pages(first, second), withheld: true, want: all},
		{name: "the first page held", held: pages(first), reads: 1, want: all},
		{name: "the first page held, withheld", held: pages(first), withheld: true, want: firstPage, part: true},
		{name: "the second page alone held, withheld", held: pages(nil, second), withheld: true, err: discover.ErrWithheld},
	} {
		t.Run(c.name, func(t *testing.T) {
			fake, reads, err := formattest.CatalogueUpstream(formattest.CatalogueCase{
				Base: v2Upstream, Answers: map[string]formattest.CannedAnswer{next: {Body: second}},
			})
			if err != nil {
				t.Fatal(err)
			}
			u := heldUpstream{Upstream: fake, held: c.held, withheld: c.withheld}
			p, err := (remoteAdapter{}).Package(context.Background(), u, "Acme.A", discover.VersionsRequest{Limit: 10})
			if !errors.Is(err, c.err) {
				t.Fatalf("Package = %+v, %v, want the error %v", p, err, c.err)
			}
			var got []string
			for _, v := range p.Versions {
				got = append(got, v.Version)
			}
			if p.Found != (c.err == nil) || !slices.Equal(got, c.want) || p.Total != len(c.want) || p.HeldPart != c.part {
				t.Fatalf("Package = %v %+v, want %v, a part %v", got, p, c.want, c.part)
			}
			if n := reads(); n != c.reads {
				t.Errorf("%d requests, want %d", n, c.reads)
			}
		})
	}
}

// chocolateyEntryFixture is Chocolatey's answer of git 2.56.1.2, Packages(Id='git',Version='2.56.1.2'), captured on 2026-12-19
// (testdata/catalogue/README.md): an entry whose description is Markdown.
func chocolateyEntryFixture(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "catalogue", "git-2.56.1.2-entry.xml"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// asFeed is the page of an ID's feed that holds the one entry of doc.
func asFeed(doc []byte) []byte {
	_, entry, _ := bytes.Cut(doc, []byte("?>"))
	return []byte(`<feed xmlns="http://www.w3.org/2005/Atom">` + string(entry) + `</feed>`)
}

// TestR_NUGET_035_AChocolateyPackagesDescriptionIsItsReadmeOnTheTabUpstream: a v2 upstream's package whose entry carries one of
// Chocolatey's addresses is a Chocolatey package, its description Markdown (Q-NUGET-254): the README of the tab Upstream is the
// description, read from the pages the remote holds without a request, else with one request of Packages(Id,Version); the lookup and a
// search hit show its first paragraph. A package of the PowerShell Gallery has no README there and its description stays as written; a
// version the upstream does not have has no README; an answer that is no entry is an upstream's invalid document. git's entry as
// Chocolatey answered it (6.8 KB); microseconds.
func TestR_NUGET_035_AChocolateyPackagesDescriptionIsItsReadmeOnTheTabUpstream(t *testing.T) {
	const base = "https://community.chocolatey.org/api/v2/"
	doc := chocolateyEntryFixture(t)
	entity := base + "Packages(Id='git',Version='2.56.1.2')"
	lead := "Git for Windows focuses on offering a lightweight, native set of tools that bring the full feature set of the Git SCM to " +
		"Windows while providing appropriate user interfaces for experienced Git users and novices alike."
	service := map[string][]byte{canonDiscovery + "/" + indexFile: []byte(v2Service)}
	readme := func(t *testing.T, u discover.Upstream, ver string) discover.Readme {
		t.Helper()
		r, err := (remoteAdapter{}).Readme(context.Background(), u, "git", ver)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}

	u, reads, err := formattest.CatalogueUpstream(formattest.CatalogueCase{
		Base: base, Documents: service, Answers: map[string]formattest.CannedAnswer{entity: {Body: doc}},
	})
	if err != nil {
		t.Fatal(err)
	}
	r := readme(t, u, "2.56.1.2")
	if !r.Found || r.HTML || r.Version != "2.56.1.2" || !strings.HasPrefix(r.Text, lead+"\n\n## Features\n") ||
		!strings.Contains(r.Text, "## Package parameters") {
		t.Errorf("the README of git: %+v", r)
	}
	if n := reads(); n != 2 {
		t.Errorf("%d reads, want the service document and the entry", n)
	}
	if r := readme(t, u, "2.0.0"); r.Found {
		t.Errorf("a version the upstream does not have: %+v", r)
	}

	// The pages the remote holds name the version: no request, also withheld.
	held := map[string][]byte{canonDiscovery + "/" + indexFile: []byte(v2Service), V2PagePath("git", 0): asFeed(doc)}
	fake, reads, _ := formattest.CatalogueUpstream(formattest.CatalogueCase{Base: base})
	if r := readme(t, heldUpstream{Upstream: fake, held: held, withheld: true}, "2.56.1.2"); !r.Found || !strings.HasPrefix(r.Text, lead) {
		t.Errorf("the README from the held page: %+v", r)
	}
	p, err := (remoteAdapter{}).Package(context.Background(), heldUpstream{Upstream: fake, held: held, withheld: true}, "git",
		discover.VersionsRequest{Limit: 10})
	if err != nil || !p.Found || p.Description != lead {
		t.Errorf("the lookup's description %q, %v", p.Description, err)
	}
	if n := reads(); n != 0 {
		t.Errorf("%d requests for what the remote holds", n)
	}

	// A package of the PowerShell Gallery: plain text, no README.
	plain := regexp.MustCompile(`(</?d:)(PackageSourceUrl|ProjectSourceUrl|DocsUrl|BugTrackerUrl|MailingListUrl)\b`).ReplaceAllString(string(doc), "${1}Gallery$2")
	held[V2PagePath("git", 0)] = asFeed([]byte(plain))
	if r := readme(t, heldUpstream{Upstream: fake, held: held}, "2.56.1.2"); r.Found {
		t.Errorf("a package that is no Chocolatey package has a README: %+v", r)
	}
	if p, err := (remoteAdapter{}).Package(context.Background(), heldUpstream{Upstream: fake, held: held}, "git",
		discover.VersionsRequest{Limit: 10}); err != nil || !strings.HasPrefix(p.Description, lead+"\n\n## Features") {
		t.Errorf("a plain description is shown as written: %q, %v", p.Description, err)
	}

	// An answer that is no entry.
	u, _, _ = formattest.CatalogueUpstream(formattest.CatalogueCase{
		Base: base, Documents: service, Answers: map[string]formattest.CannedAnswer{entity: {Body: asFeed(doc)}},
	})
	if _, err := (remoteAdapter{}).Readme(context.Background(), u, "git", "2.56.1.2"); codeOfErr(err) != string(errs.CodeNuGetInvalidUpstreamDocument) {
		t.Errorf("a feed in place of an entry: %v", err)
	}

	// A search hit of a Chocolatey package shows the first paragraph.
	e, _, _, err := remote.ReadV2EntryDocument(doc, maxV2EntryBytes, "git")
	if err != nil || !rows.IsChocolatey(e.Entry) {
		t.Fatalf("the entry is not read as a Chocolatey package: %v", err)
	}
	search := strings.Replace(string(asFeed(doc)), `<feed xmlns="http://www.w3.org/2005/Atom">`,
		`<feed xmlns="http://www.w3.org/2005/Atom" xmlns:m="http://schemas.microsoft.com/ado/2007/08/dataservices/metadata"><m:count>1</m:count>`, 1)
	u, _, _ = formattest.CatalogueUpstream(formattest.CatalogueCase{
		Base: base, Documents: service, Answers: map[string]formattest.CannedAnswer{
			base + "Search()?$filter=IsAbsoluteLatestVersion&searchTerm=%27git%27&targetFramework=%27%27&includePrerelease=true" +
				"&semVerLevel=2.0.0&$inlinecount=allpages&$top=2": {Body: []byte(search)},
		},
	})
	sp, err := (remoteAdapter{}).Search(context.Background(), u, discover.SearchQuery{Text: "git", Limit: 2})
	if err != nil || len(sp.Hits) != 1 || sp.Hits[0].Description != lead {
		t.Errorf("the search hit: %+v, %v", sp, err)
	}
}

// fillingUpstream is the upstream of a mirror's pass or a download's run over a fresh remote of a v2 upstream (R-NUGET-045): Document
// fills a document as the remote engine does, at the address the URL map holds for its path, else at the one the format derives, and
// records the rows the format's fill of a page names, so a later page is asked where the page before said. answers are the upstream's,
// by address; asked the addresses asked.
type fillingUpstream struct {
	base    *url.URL
	answers map[string][]byte
	maps    map[string]string
	stored  map[string][]byte
	asked   []string
}

func (f *fillingUpstream) Base() *url.URL            { b := *f.base; return &b }
func (f *fillingUpstream) Settings() json.RawMessage { return nil }

func (f *fillingUpstream) Get(context.Context, *url.URL, string, int64) (*discover.Response, error) {
	return nil, errors.New("the plan sends no request of its own")
}

func (f *fillingUpstream) Artifact(context.Context, string, int64) ([]byte, bool, error) {
	return nil, false, nil
}

func (f *fillingUpstream) Document(ctx context.Context, path, variant string) ([]byte, bool, error) {
	if d, ok := f.stored[path]; ok {
		return d, true, nil
	}
	a := New().Remote()
	rc := formats.RemoteContext{Upstream: f.base, Discovery: &remote.Discovery{V2: true}}
	address, mapped := f.maps[path]
	if !mapped {
		req, err := a.UpstreamRequest(ctx, rc, formats.Path{Path: path}, variant)
		if err != nil {
			return nil, false, err
		}
		address = req.URL.String()
	}
	f.asked = append(f.asked, address)
	body, ok := f.answers[address]
	if !ok {
		return nil, false, nil
	}
	if strings.Contains(path, "/"+canonV2+"/") {
		got, err := a.PrepareFill(ctx, rc, formats.Path{Path: path}, variant, bytes.NewReader(body), int64(len(body)))
		if err != nil {
			return nil, false, err
		}
		for _, m := range got.Mappings {
			f.maps[m.Path.Path] = m.Upstream
		}
	}
	f.stored[path] = body
	return body, true, nil
}

// TestR_NUGET_045_AFreshV2RemotePlansALaterPageAtTheAddressThePageBeforeNamed: on a fresh remote of a v2 upstream, a mirror's plan and a
// download's probe read the feed's pages in their order through the engine, so each later page is asked at the address the fill of the
// page before recorded, and every version is found. Asked before the page before is filled, a later page has no row and its derived
// address is the first page's: the reason the catalogue, which fills nothing, reads a later page by its next link (Q-NUGET-255). A fake
// engine in memory over the format's own fill; two pages of two entries; microseconds.
func TestR_NUGET_045_AFreshV2RemotePlansALaterPageAtTheAddressThePageBeforeNamed(t *testing.T) {
	first, second, next := acmePages()
	up, _ := url.Parse(strings.TrimSuffix(v2Upstream, "/"))
	firstAddress := "https://up.test/api/v2/FindPackagesById()?id=%27acme.a%27&semVerLevel=2.0.0"
	fresh := func() *fillingUpstream {
		return &fillingUpstream{base: up, maps: map[string]string{}, stored: map[string][]byte{}, answers: map[string][]byte{
			"https://up.test/api/v2": []byte(v2Service), firstAddress: first, next: second,
		}}
	}

	f := fresh()
	plan, err := lister(t).MirrorPlan(context.Background(), f, "Acme.A")
	var got []string
	for _, it := range plan.Items {
		got = append(got, it.Version)
	}
	if err != nil || !slices.Equal(got, []string{"2.0.0", "2.0.0-rc.1", "1.1.0", "1.0.0"}) {
		t.Fatalf("plan %v, %v", got, err)
	}
	if !slices.Equal(f.asked, []string{"https://up.test/api/v2", firstAddress, next}) {
		t.Errorf("asked %v", f.asked)
	}

	f = fresh()
	p, ok, err := (remoteAdapter{}).VersionProbe(context.Background(), f, "Acme.A", "2.0.0")
	if err != nil || !ok || len(p.Files) != 1 || p.Files[0].Path != "acme.a/2.0.0/acme.a.2.0.0.nupkg" {
		t.Errorf("probe of 2.0.0: %+v %v %v", p, ok, err)
	}

	f = fresh()
	if _, _, err := f.Document(context.Background(), V2PagePath("acme.a", 1), documentVariant); err != nil ||
		!slices.Equal(f.asked, []string{firstAddress}) {
		t.Errorf("a later page asked first: %v %v", f.asked, err)
	}
}
