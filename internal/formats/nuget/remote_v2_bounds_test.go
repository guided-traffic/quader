package nuget

import (
	"context"
	"crypto/sha512"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/nuget/nugettest"
	"github.com/guided-traffic/quader/internal/formats/nuget/remote"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The bounds of an ID's feed at a v2 upstream (R-NUGET-045, Q-NUGET-81120), each test with bounds of a few KiB of its own. In memory,
// milliseconds, a feed of three pages of under 3 KiB.

// testV2Bounds are bounds a feed of a few KiB reaches.
func testV2Bounds() remote.V2Bounds {
	return remote.V2Bounds{Pages: 8, Entries: 64, PageBytes: 8 << 10, FeedBytes: 64 << 10, KeptBytes: 4 << 10, TagBytes: 256}
}

const keptWords = "PSModule Acme PSIncludes_Cmdlet"

// commandWords are tags of n bytes or a little more: the words of a module of many commands between words that stay.
func commandWords(n int) string {
	kinds := []string{"PSCommand_", "PSCmdlet_", "PSFunction_", "PSDscResource_"}
	var b strings.Builder
	b.WriteString("PSModule")
	for i := 0; b.Len() < n; i++ {
		fmt.Fprintf(&b, " %sGet-AcmeThing%03d", kinds[i%len(kinds)], i)
	}
	return b.String() + " Acme PSIncludes_Cmdlet"
}

func tagged(doc []byte, tags string) []byte {
	return []byte(strings.ReplaceAll(string(doc), "</m:properties>", "<d:Tags>"+tags+"</d:Tags></m:properties>"))
}

// longFeed are the documents of Acme.Widgets at a v2 upstream: three pages of one version each, 1.0.0, 1.1.0 and 2.0.0, whose bytes pass
// the kept bound of testV2Bounds and whose kept text does not, and the entry of each version.
func longFeed() map[string][]byte {
	hash := map[string][]byte{}
	docs := map[string][]byte{canonDiscovery + "/" + indexFile: []byte(v2Service)}
	tags := commandWords(2 << 10)
	for n, v := range []string{"1.0.0", "1.1.0", "2.0.0"} {
		sum := sha512.Sum512([]byte("the package " + v))
		hash[v] = sum[:]
		next := "FindPackagesById?id='Acme.Widgets'&amp;$skiptoken='" + v + "'"
		if n == 2 {
			next = ""
		}
		docs[V2PagePath("acme.widgets", n)] = tagged(v2FeedPage("Acme.Widgets", []string{v}, hash, next), tags)
		docs[V2EntryPath("acme.widgets", v)] = tagged(v2EntryDoc("Acme.Widgets", v, hash, v == "2.0.0", v == "2.0.0"), tags)
	}
	return docs
}

// readingRemote counts the pages of a feed whose bytes are read and charges each read to the work of its context, as the engine does.
type readingRemote struct {
	*holdingRemote
	pages atomic.Int32
}

func (r *readingRemote) Metadata(ctx context.Context, rq *formats.Request, p formats.Path, variant string) (*formats.RemoteDocument, error) {
	doc, err := r.holdingRemote.Metadata(ctx, rq, p, variant)
	if err != nil || strings.HasSuffix(p.Path, v2EntrySuffix) || !strings.Contains(p.Path, "/"+canonV2+"/") {
		return doc, err
	}
	read := doc.Bytes
	doc.Bytes = func(ctx context.Context) ([]byte, error) {
		r.pages.Add(1)
		if _, err := workmem.Charge(ctx, doc.Size); err != nil {
			return nil, err
		}
		return read(ctx)
	}
	return doc, nil
}

// longFeedHost is a remote of a v2 upstream that answers longFeed, read within testV2Bounds; it delivers all but what blocked names.
func longFeedHost(t *testing.T, blocked ...rules.Rule) (*formattest.Host, *readingRemote) {
	t.Helper()
	r := &readingRemote{holdingRemote: &holdingRemote{
		held:      map[string]bool{canonDiscovery + "/" + indexFile: true},
		MemRemote: &formattest.MemRemote{Docs: longFeed(), Refused: map[string]error{}, Stale: map[string]bool{}},
	}}
	f := New()
	f.v2Feed = testV2Bounds()
	o := formattest.HostOptions{
		Class: formats.Remote, Remote: r, Data: nugettest.New(), BaseURL: "https://quader.example.com", RemoteURL: v2Upstream,
		Resolver: &mergeResolver{f: f, scope: allScope()},
	}
	if len(blocked) > 0 {
		o.Delivery = &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: blocked}
	}
	return formattest.NewHost(f, o), r
}

// TestR_NUGET_045_AFeedLongerThanWhatIsKeptOfItIsServed: a feed whose pages are larger together than what Quader keeps of an ID answers
// every version by every way it is read: the v2 list, its newest version, a page of it, the version list and the registration of v3, a
// mirror's plan and a lookup of the catalogue. A version the upstream does not have is missing.
func TestR_NUGET_045_AFeedLongerThanWhatIsKeptOfItIsServed(t *testing.T) {
	h, _ := longFeedHost(t)
	for query, want := range map[string]string{
		"id='Acme.Widgets'": "2.0.0 1.1.0 1.0.0",
		"id='Acme.Widgets'&$filter=IsAbsoluteLatestVersion": "2.0.0",
		"id='Acme.Widgets'&$top=2":                          "2.0.0 1.1.0",
	} {
		if got := strings.Join(versionsOfDoc(v2Query(t, h, "v2/FindPackagesById()", query)), " "); got != want {
			t.Errorf("%s: versions %q, want %q", query, got, want)
		}
	}
	if r := get(t, h, http.MethodGet, "v3/flatcontainer/acme.widgets/index.json"); r.Code != http.StatusOK || r.Body.String() != `{"versions":["1.0.0","1.1.0","2.0.0"]}` {
		t.Errorf("the version list: %d %s", r.Code, r.Body.String())
	}
	if r := get(t, h, http.MethodGet, "v3/registration-semver2/acme.widgets/index.json"); r.Code != http.StatusOK {
		t.Errorf("the registration: %d %s", r.Code, r.Body.String())
	} else if body := string(gunzipIf(t, r)); !strings.Contains(body, `"upper":"2.0.0"`) || !strings.Contains(body, `"1.1.0"`) || strings.Contains(body, "PSCommand_") {
		t.Errorf("the registration: %s", body)
	}
	if r := get(t, h, http.MethodGet, "v2/Packages(Id='Acme.Widgets',Version='9.9.9')"); r.Code != http.StatusNotFound {
		t.Errorf("a version the upstream does not have: %d %s", r.Code, r.Body.String())
	}

	a := h.Format().Remote()
	up := v2MirrorUpstream()
	for path, doc := range longFeed() {
		up.docs[path] = doc
	}
	plan, err := a.(discover.Lister).MirrorPlan(context.Background(), up, "Acme.Widgets")
	if err != nil || len(plan.Items) != 3 || plan.Items[0].Version != "2.0.0" {
		t.Errorf("the mirror's plan: %+v, %v", plan, err)
	}
	held := heldUpstream{Upstream: up, held: longFeed()}
	info, err := a.(discover.Catalogue).Package(context.Background(), held, "Acme.Widgets", discover.VersionsRequest{Limit: 10})
	if err != nil || info.Total != 3 || !slices.Equal(info.Keywords, strings.Fields(keptWords)) {
		t.Errorf("the lookup: %+v, %v", info, err)
	}
}

// TestR_NUGET_045_AVirtualRepositoryMergesALongFeed: the same feed as the remote member of a virtual repository whose local member holds
// one old version: the upstream's versions are merged, and the newest is the upstream's.
func TestR_NUGET_045_AVirtualRepositoryMergesALongFeed(t *testing.T) {
	docs := longFeed()
	res := &mergeResolver{}
	res.docs = func(formats.Path) []formats.MemberDocument {
		return []formats.MemberDocument{localFlat(t, "local", 0, "0.9.0"), v2MemberPage("up", 1, docs[V2PagePath("acme.widgets", 0)])}
	}
	h := v2VirtualHost(t, res, &formattest.MemRemote{Docs: docs}, nugettest.New())
	h.Format().(*Format).v2Feed = testV2Bounds()
	if r := get(t, h, http.MethodGet, "v3/flatcontainer/acme.widgets/index.json"); r.Code != http.StatusOK ||
		r.Body.String() != `{"versions":["0.9.0","1.0.0","1.1.0","2.0.0"]}` {
		t.Errorf("the version list: %d %s", r.Code, r.Body.String())
	}
}

// TestR_NUGET_045_AnUnchangedPageIsReadOnce: a question on pages that did not change reads no page's bytes, whoever asks and by whichever
// document, a caller who sees one version alone included; a changed page is read again.
func TestR_NUGET_045_AnUnchangedPageIsReadOnce(t *testing.T) {
	h, r := longFeedHost(t)
	ask := func() string {
		return strings.Join(versionsOfDoc(v2Query(t, h, "v2/FindPackagesById()", "id='Acme.Widgets'")), " ")
	}
	if got := ask(); got != "2.0.0 1.1.0 1.0.0" || r.pages.Load() != 3 {
		t.Fatalf("the first question: %q after %d pages read, want every version after three", got, r.pages.Load())
	}
	ask()
	get(t, h, http.MethodGet, "v3/flatcontainer/acme.widgets/index.json")
	useEndpoint(t, h, &formats.EndpointFacts{Name: "customers", Rules: true, ExposureFingerprint: "fp", Exposure: exposureView{
		packages: map[string]bool{"acme.widgets": true}, versions: map[string]bool{"1.1.0": true},
	}})
	if got := ask(); got != "1.1.0" {
		t.Errorf("a caller who sees one version: %q", got)
	}
	if r.pages.Load() != 3 {
		t.Errorf("%d pages read, want the three of the first question", r.pages.Load())
	}
	last := V2PagePath("acme.widgets", 2)
	r.Docs[last] = []byte(strings.ReplaceAll(string(r.Docs[last]), "2.0.0", "2.1.0"))
	useEndpoint(t, h, nil)
	if got := ask(); got != "2.1.0 1.1.0 1.0.0" || r.pages.Load() != 4 {
		t.Errorf("a changed page: %q after %d pages read", got, r.pages.Load())
	}
}

// chargedWork is a memory guard without a limit that remembers the most it held.
type chargedWork struct{ held, most int64 }

func (g *chargedWork) ChargeWork(_ context.Context, n int64) (func(), error) {
	g.held += n
	g.most = max(g.most, g.held)
	return func() { g.held -= n }, nil
}

// TestR_NUGET_045_TheBytesOfAPageAreGivenBackBeforeTheNext: while the pages of a feed are read, the bytes of one page at a time stay
// charged, and none once the pages are read.
func TestR_NUGET_045_TheBytesOfAPageAreGivenBackBeforeTheNext(t *testing.T) {
	h, r := longFeedHost(t)
	g := &chargedWork{}
	ctx := workmem.With(context.Background(), g)
	rq, err := h.NewRequest(ctx, http.MethodGet, "v3/flatcontainer/acme.widgets/index.json", nil)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := h.Format().(*Format).v2Reader(rq, "acme.widgets")
	if err != nil {
		t.Fatal(err)
	}
	feed, err := reader.feed(ctx)
	if err != nil || len(feed.pages) != 3 || r.pages.Load() != 3 {
		t.Fatalf("%+v, %v, %d pages read", feed, err, r.pages.Load())
	}
	// A meter charges in steps of 256 KiB: one for a page of this feed, beside the page's own bytes.
	if most := int64(256<<10) + 3<<10; g.held != 0 || g.most == 0 || g.most > most {
		t.Errorf("at most %d bytes were charged at once, %d stay; want at most %d and none", g.most, g.held, most)
	}
}

// TestR_NUGET_045_AFeedPastABoundIsRefusedWithItsFigure: one page, the pages together and what is kept of them each have a bound of their
// own, and the refusal is the upstream's item past it, with that bound and the size seen.
func TestR_NUGET_045_AFeedPastABoundIsRefusedWithItsFigure(t *testing.T) {
	for name, c := range map[string]struct {
		lower func(*remote.V2Bounds)
		limit int64
	}{
		"one page":      {func(b *remote.V2Bounds) { b.PageBytes = 2 << 10 }, 2 << 10},
		"the pages":     {func(b *remote.V2Bounds) { b.FeedBytes = 6 << 10 }, 6 << 10},
		"what is kept":  {func(b *remote.V2Bounds) { b.KeptBytes = 1 << 9 }, 1 << 9},
		"tags kept all": {func(b *remote.V2Bounds) { b.TagBytes = 4 << 10 }, 4 << 10},
	} {
		h, _ := longFeedHost(t)
		f := h.Format().(*Format)
		c.lower(&f.v2Feed)
		r := get(t, h, http.MethodGet, "v2/FindPackagesById()", withQuery("id='Acme.Widgets'"))
		if r.Code != http.StatusBadGateway {
			t.Errorf("%s: %d %s", name, r.Code, r.Body.String())
		}
		up := v2MirrorUpstream()
		for path, doc := range longFeed() {
			up.docs[path] = doc
		}
		_, err := f.Remote().(discover.Lister).MirrorPlan(context.Background(), up, "Acme.Widgets")
		if b, ok := errs.BoundOf(err); codeOfErr(err) != string(errs.CodeUpstreamItemTooLarge) || !ok || b.Key != errs.BoundUpstreamDocumentBytes ||
			b.Limit != c.limit || b.Value <= c.limit {
			t.Errorf("%s: %v with %+v, want the bound of %d", name, err, b, c.limit)
		}
	}
}

// TestR_NUGET_045_AFilterThatFixesOneVersionAsksForItsEntry: FindPackagesById with a $filter that fixes one version is answered as
// Packages(Id,Version) is, by the upstream's entry and behind the same checks, and stays a feed with its count, over which the rest of the
// filter decides. A filter that fixes no one version, or asks for a latest flag, reads the feed.
func TestR_NUGET_045_AFilterThatFixesOneVersionAsksForItsEntry(t *testing.T) {
	const pin = "NormalizedVersion eq '1.1.0'"
	for _, c := range []struct{ filter, versions, asked string }{
		{pin, "1.1.0", "1.1.0.entry.xml"},
		{"Version eq '1.1.0' and IsPrerelease eq false", "1.1.0", "1.1.0.entry.xml"},
		{pin + " and IsPrerelease eq true", "", "1.1.0.entry.xml"},
		{pin + " or NormalizedVersion eq '2.0.0'", "2.0.0 1.1.0", pagesAsked},
		{pin + " and IsLatestVersion", "", pagesAsked},
	} {
		h, r, _, _ := entryCase(t)
		d := v2Query(t, h, "v2/FindPackagesById()", "id='Acme.Widgets'&$inlinecount=allpages&$filter="+url.QueryEscape(c.filter))
		if got := strings.Join(versionsOfDoc(d), " "); got != c.versions || d.count != fmt.Sprint(len(d.entries)) {
			t.Errorf("%s: versions %q, count %s, want %q", c.filter, got, d.count, c.versions)
		}
		if got := strings.Join(r.asked, " "); got != c.asked {
			t.Errorf("%s: asked the upstream %q, want %q", c.filter, got, c.asked)
		}
	}

	query := withQuery("id='Acme.Widgets'&$filter=" + url.QueryEscape("NormalizedVersion eq '2.0.0'"))
	h, r, _, _ := entryCase(t)
	useEndpoint(t, h, &formats.EndpointFacts{Name: "customers", Rules: true, ExposureFingerprint: "fp", Exposure: exposureView{
		packages: map[string]bool{"acme.widgets": true}, versions: map[string]bool{"1.1.0": true},
	}})
	if a := get(t, h, http.MethodGet, "v2/FindPackagesById()", query); a.Code != http.StatusOK || len(readV2(t, a.Body.Bytes()).entries) != 0 || len(r.asked) != 0 {
		t.Errorf("a version the endpoint hides: %d %s, asked %q, want an empty feed and nothing", a.Code, a.Body.String(), r.asked)
	}
	refusing, lr := longFeedHost(t, blockVersion("acme.widgets", "2.0.0"))
	wantRefusal(t, get(t, refusing, http.MethodGet, "v2/FindPackagesById()", query), "it/main", "a pin of 2.0.0")
	if len(lr.asked) != 0 {
		t.Errorf("a version the rules refuse: asked %q, want nothing", lr.asked)
	}
}

// TestR_NUGET_045_AVersionTheHeldFeedDoesNotNameIsAskedOfTheUpstream: the upstream publishes a version after the remote read the ID's feed.
// Two questions about it in a row have the same answer, that version, by Packages(Id,Version) and by a $filter, where delivery rules narrow
// the ID and where nothing does, whether the whole feed was held before or is read by the first question; the upstream is asked for the
// entry once. The digest of its package is the entry's. While the entry cannot be asked, the held feed's word stands: a version it does not
// name is missing, and one the remote stores answers.
func TestR_NUGET_045_AVersionTheHeldFeedDoesNotNameIsAskedOfTheUpstream(t *testing.T) {
	const entry = "2.1.0.entry.xml"
	sum := sha512.Sum512([]byte("the package 2.1.0"))
	hash := map[string][]byte{"2.1.0": sum[:]}
	roads := map[string]func(t *testing.T, h *formattest.Host) *formattest.Response{
		"Packages(Id,Version)": func(t *testing.T, h *formattest.Host) *formattest.Response {
			t.Helper()
			return get(t, h, http.MethodGet, "v2/Packages(Id='Acme.Widgets',Version='2.1.0')")
		},
		"a $filter": func(t *testing.T, h *formattest.Host) *formattest.Response {
			t.Helper()
			return get(t, h, http.MethodGet, "v2/FindPackagesById()?id='Acme.Widgets'&$filter="+url.QueryEscape("Version eq '2.1.0'"))
		},
	}
	narrowings := map[string][]rules.Rule{"nothing narrows": nil, "delivery rules": {blockVersion("acme.widgets", "2.0.0")}}
	for narrowing, blocked := range narrowings {
		for road, ask := range roads {
			for _, held := range []bool{true, false} {
				t.Run(fmt.Sprintf("%s, %s, the feed held: %t", narrowing, road, held), func(t *testing.T) {
					h, r := longFeedHost(t, blocked...)
					if held {
						v2Query(t, h, "v2/FindPackagesById()", "id='Acme.Widgets'")
					}
					r.asked = nil
					r.Docs[V2EntryPath("acme.widgets", "2.1.0")] = v2EntryDoc("Acme.Widgets", "2.1.0", hash, true, false)
					for n := range 2 {
						a := ask(t, h)
						if a.Code != http.StatusOK {
							t.Fatalf("question %d: %d %s", n+1, a.Code, a.Body.String())
						}
						if got := readV2(t, a.Body.Bytes()).entries; len(got) != 1 || got[0]["Version"] != "2.1.0" {
							t.Errorf("question %d: %v, want 2.1.0", n+1, got)
						}
					}
					if got := strings.Count(strings.Join(r.asked, " "), entry); got != 1 {
						t.Errorf("asked the upstream %q, want the entry once", r.asked)
					}
				})
			}
		}
	}

	h, r := longFeedHost(t)
	v2Query(t, h, "v2/FindPackagesById()", "id='Acme.Widgets'")
	r.Docs[V2EntryPath("acme.widgets", "2.1.0")] = v2EntryDoc("Acme.Widgets", "2.1.0", hash, true, false)
	if got, err := announced(t, h, "2.1.0"); err != nil || !slices.Equal(got, sum[:]) {
		t.Errorf("announced %x, %v, want the entry's digest", got, err)
	}
	for stored, want := range map[bool]int{false: http.StatusNotFound, true: http.StatusOK} {
		h, r, st, _ := entryCase(t)
		if stored {
			seedV2(t, h, st, v2Version{id: "Acme.Widgets", version: "2.1.0"})
		}
		v2Query(t, h, "v2/FindPackagesById()", "id='Acme.Widgets'")
		r.Refused[V2EntryPath("acme.widgets", "2.1.0")] = errs.E(errs.Unavailable, errs.CodeUpstreamRateLimited, "Too many requests.")
		if a := roads["Packages(Id,Version)"](t, h); a.Code != want {
			t.Errorf("while the upstream limits requests, stored %t: %d %s, want %d", stored, a.Code, a.Body.String(), want)
		}
	}
}

// TestR_NUGET_041_OneVersionHasTheLatestFlagsTheListGivesIt: where an endpoint's exposure or the delivery rules narrow the ID's versions, the
// entry of one version states the latest flags over the versions the request may see, as the list does, by Packages(Id,Version) and by a
// $filter that fixes the version alike: its tags stay whole, and a version the feed does not name yet is answered. A version the upstream
// states as the latest is answered by its entry alone.
func TestR_NUGET_041_OneVersionHasTheLatestFlagsTheListGivesIt(t *testing.T) {
	const pinned = "1.1.0.entry.xml"
	flags := func(e map[string]string) string { return e["IsLatestVersion"] + " " + e["IsAbsoluteLatestVersion"] }
	hosts := map[string]func() (*formattest.Host, *readingRemote){
		"delivery rules": func() (*formattest.Host, *readingRemote) {
			return longFeedHost(t, blockVersion("acme.widgets", "2.0.0"))
		},
		"an exposure": func() (*formattest.Host, *readingRemote) {
			h, r := longFeedHost(t)
			useEndpoint(t, h, &formats.EndpointFacts{Name: "customers", Rules: true, ExposureFingerprint: "fp", Exposure: exposureView{
				packages: map[string]bool{"acme.widgets": true}, versions: map[string]bool{"1.0.0": true, "1.1.0": true},
			}})
			return h, r
		},
	}
	roads := map[string]func(t *testing.T, h *formattest.Host, version string) []map[string]string{
		"Packages(Id,Version)": func(t *testing.T, h *formattest.Host, version string) []map[string]string {
			t.Helper()
			a := get(t, h, http.MethodGet, "v2/Packages(Id='Acme.Widgets',Version='"+version+"')")
			if a.Code != http.StatusOK {
				t.Fatalf("%s: %d %s", version, a.Code, a.Body.String())
			}
			return readV2(t, a.Body.Bytes()).entries
		},
		"a $filter": func(t *testing.T, h *formattest.Host, version string) []map[string]string {
			return v2Query(t, h, "v2/FindPackagesById()", "id='Acme.Widgets'&$filter="+url.QueryEscape("Version eq '"+version+"'")).entries
		},
	}
	for narrowing, host := range hosts {
		for road, ask := range roads {
			t.Run(narrowing+", "+road, func(t *testing.T) {
				h, r := host()
				one := ask(t, h, "1.1.0")
				if got := strings.Join(r.asked, " "); got != pinned+" "+pagesAsked {
					t.Errorf("asked the upstream %q, want the entry and the feed", got)
				}
				old := ask(t, h, "1.0.0")
				list := v2Query(t, h, "v2/FindPackagesById()", "id='Acme.Widgets'").entries
				if len(list) != 2 || len(one) != 1 || len(old) != 1 {
					t.Fatalf("the list %v, 1.1.0 %v, 1.0.0 %v", list, one, old)
				}
				if flags(list[0]) != "true true" || flags(one[0]) != flags(list[0]) || flags(old[0]) != flags(list[1]) {
					t.Errorf("the flags of 1.1.0 and 1.0.0: %q and %q, in the list %q and %q", flags(one[0]), flags(old[0]), flags(list[0]), flags(list[1]))
				}
				if one[0]["Tags"] != commandWords(2<<10) {
					t.Errorf("the tags of 1.1.0: %q", one[0]["Tags"])
				}
			})
		}
	}
	for road, ask := range roads {
		h, r := longFeedHost(t, blockVersion("acme.widgets", "2.0.0"))
		r.Docs[V2EntryPath("acme.widgets", "1.0.1")] = v2EntryDoc("Acme.Widgets", "1.0.1", nil, false, false)
		if e := ask(t, h, "1.0.1"); len(e) != 1 || flags(e[0]) != "false false" {
			t.Errorf("%s of a version the feed does not name yet: %v", road, e)
		}
		h, r = longFeedHost(t, blockVersion("acme.widgets", "1.0.0"))
		if e := ask(t, h, "2.0.0"); len(e) != 1 || flags(e[0]) != "true true" || strings.Join(r.asked, " ") != "2.0.0.entry.xml" {
			t.Errorf("%s of the upstream's latest: %v, asked %q, want its entry alone", road, e, r.asked)
		}
		h, r = longFeedHost(t)
		if e := ask(t, h, "1.1.0"); len(e) != 1 || flags(e[0]) != "false false" || strings.Join(r.asked, " ") != pinned {
			t.Errorf("%s where nothing narrows: %v, asked %q, want the entry alone", road, e, r.asked)
		}
	}
}

// TestR_NUGET_045_AnAnswerOfOneVersionCarriesItsTagsWhole: the list of a module of many commands shows each version without the words of
// its commands; an answer that holds one version alone carries every tag, from the upstream's entry of it, and where that entry cannot be
// had the shortened ones. The fetch of a package asks for no entry a held page names.
func TestR_NUGET_045_AnAnswerOfOneVersionCarriesItsTagsWhole(t *testing.T) {
	whole := commandWords(2 << 10)
	const newest = "id='Acme.Widgets'&$filter=IsAbsoluteLatestVersion"
	h, r := longFeedHost(t)
	for _, e := range v2Query(t, h, "v2/FindPackagesById()", "id='Acme.Widgets'").entries {
		if e["Tags"] != keptWords {
			t.Errorf("the list's tags of %s: %q", e["Version"], e["Tags"])
		}
	}
	if len(r.asked) != 3 {
		t.Errorf("the list asked %q, want the pages alone", r.asked)
	}
	if got, err := announced(t, h, "1.1.0"); err != nil || len(got) != sha512.Size || len(r.asked) != 3 {
		t.Errorf("the fetch of a version a held page names: %x, %v, asked %q", got, err, r.asked)
	}
	if d := v2Query(t, h, "v2/FindPackagesById()", newest); len(d.entries) != 1 || d.entries[0]["Tags"] != whole {
		t.Errorf("the newest version: %v", d.entries)
	}
	if a := get(t, h, http.MethodGet, "v2/Packages(Id='Acme.Widgets',Version='1.1.0')"); a.Code != http.StatusOK || readV2(t, a.Body.Bytes()).entries[0]["Tags"] != whole {
		t.Errorf("one version: %d %s", a.Code, a.Body.String())
	}
	if got := strings.Join(r.asked[3:], " "); got != "2.0.0.entry.xml 1.1.0.entry.xml" {
		t.Errorf("asked the upstream %q, want the two entries", got)
	}

	h, r = longFeedHost(t)
	v2Query(t, h, "v2/FindPackagesById()", "id='Acme.Widgets'")
	r.Refused[V2EntryPath("acme.widgets", "2.0.0")] = errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream answered 503.")
	if d := v2Query(t, h, "v2/FindPackagesById()", newest); len(d.entries) != 1 || d.entries[0]["Tags"] != keptWords {
		t.Errorf("the newest version while its entry fails: %v", d.entries)
	}
	if a := get(t, h, http.MethodGet, "v2/Packages(Id='Acme.Widgets',Version='2.0.0')"); a.Code != http.StatusOK || readV2(t, a.Body.Bytes()).entries[0]["Tags"] != keptWords {
		t.Errorf("one version while its entry fails: %d %s", a.Code, a.Body.String())
	}
}
