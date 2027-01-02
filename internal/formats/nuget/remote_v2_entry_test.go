package nuget

import (
	"context"
	"crypto/sha512"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/nuget/nugettest"
	"github.com/guided-traffic/quader/internal/formats/nuget/remote"
)

// A question about one version of a v2 upstream (R-NUGET-045, Q-NUGET-66240). In memory, milliseconds, documents of a few hundred bytes.

// v2EntryDoc is the answer to Packages(Id,Version) as the galleries write it: v2FeedPage's entry as the document, with the two latest
// flags.
func v2EntryDoc(id, version string, hash map[string][]byte, latest, absolute bool) []byte {
	page := string(v2FeedPage(id, []string{version}, hash, ""))
	body := page[strings.Index(page, "<entry>")+len("<entry>") : strings.Index(page, "</entry>")]
	flags := fmt.Sprintf(`<d:IsLatestVersion m:type="Edm.Boolean">%t</d:IsLatestVersion><d:IsAbsoluteLatestVersion m:type="Edm.Boolean">%t</d:IsAbsoluteLatestVersion>`, latest, absolute)
	return []byte(`<?xml version="1.0" encoding="utf-8"?><entry xml:base="` + v2Upstream + `" xmlns="http://www.w3.org/2005/Atom"` +
		` xmlns:d="http://schemas.microsoft.com/ado/2007/08/dataservices" xmlns:m="http://schemas.microsoft.com/ado/2007/08/dataservices/metadata">` +
		strings.Replace(body, "</m:properties>", flags+"</m:properties>", 1) + `</entry>`)
}

// holdingRemote is the remote of an in-memory upstream that says which documents it holds: a held one is answered without a request, past
// its period (Stale) after one, and a document asked of the upstream is held from then on.
type holdingRemote struct {
	*formattest.MemRemote
	held    map[string]bool
	expired time.Duration // how long ago the period of a stale document ended
	asked   []string
}

func (r *holdingRemote) EntryState(_ context.Context, _ *formats.Request, p formats.Path) (formats.EntryState, error) {
	return formats.EntryState{Stored: r.held[p.Path]}, nil
}

func (r *holdingRemote) Metadata(ctx context.Context, rq *formats.Request, p formats.Path, variant string) (*formats.RemoteDocument, error) {
	switch {
	case rq.CacheView && !r.held[p.Path]:
		return nil, errs.NotFoundBecause("the remote does not hold it")
	case !rq.CacheView && (!r.held[p.Path] || r.Stale[p.Path]):
		r.asked = append(r.asked, strings.TrimPrefix(p.Path, "acme.widgets/.v2/"))
	}
	doc, err := r.MemRemote.Metadata(ctx, rq, p, variant)
	if err == nil {
		r.held[p.Path] = true
		doc.ExpiresAt = time.Now().Add(time.Minute)
		if doc.Stale {
			doc.ExpiresAt = time.Now().Add(-r.expired)
		}
	}
	return doc, err
}

// entryCase is a remote of a v2 upstream whose feed of Acme.Widgets has three pages of one entry each, 1.0.0, 1.1.0 and 2.0.0, which the
// upstream answers by Packages(Id,Version) too; the remote holds the service document alone.
func entryCase(t *testing.T) (*formattest.Host, *holdingRemote, *nugettest.Store, map[string][]byte) {
	t.Helper()
	hash := map[string][]byte{}
	for _, v := range []string{"1.0.0", "1.1.0", "2.0.0"} {
		sum := sha512.Sum512([]byte("the package " + v))
		hash[v] = sum[:]
	}
	next := func(v string) string {
		return "FindPackagesById?id='Acme.Widgets'&amp;$skiptoken='" + v + "','Acme.Widgets'"
	}
	discovery := canonDiscovery + "/" + indexFile
	r := &holdingRemote{held: map[string]bool{discovery: true}, MemRemote: &formattest.MemRemote{
		Docs: map[string][]byte{
			discovery:                          []byte(v2Service),
			V2PagePath("acme.widgets", 0):      v2FeedPage("Acme.Widgets", []string{"1.0.0"}, hash, next("1.0.0")),
			V2PagePath("acme.widgets", 1):      v2FeedPage("Acme.Widgets", []string{"1.1.0"}, hash, next("1.1.0")),
			V2PagePath("acme.widgets", 2):      v2FeedPage("Acme.Widgets", []string{"2.0.0"}, hash, ""),
			"acme.widgets/.v2/1.0.0.entry.xml": v2EntryDoc("Acme.Widgets", "1.0.0", hash, false, false),
			"acme.widgets/.v2/1.1.0.entry.xml": v2EntryDoc("Acme.Widgets", "1.1.0", hash, true, false),
			"acme.widgets/.v2/2.0.0.entry.xml": v2EntryDoc("Acme.Widgets", "2.0.0", hash, false, true),
		},
		Refused: map[string]error{}, Stale: map[string]bool{},
	}}
	st := nugettest.New()
	res := &mergeResolver{scope: allScope()}
	h := formattest.NewHost(New(), formattest.HostOptions{
		Class: formats.Remote, Remote: r, Data: st, BaseURL: "https://quader.example.com", RemoteURL: v2Upstream, Resolver: res,
	})
	res.f = New()
	return h, r, st, hash
}

// announced is the SHA-512 the gate announces for the fetch of a version.
func announced(t *testing.T, h *formattest.Host, version string) ([]byte, error) {
	t.Helper()
	p := NupkgPath("acme.widgets", version)
	rq, err := h.NewRequest(context.Background(), http.MethodGet, "v3/flatcontainer/"+p, nil)
	if err != nil {
		t.Fatal(err)
	}
	d, err := h.Format().Remote().BeforeArtifact(context.Background(), h, rq, formats.Path{Path: p})
	return d.SHA512, err
}

const pagesAsked = "0.xml 1.xml 2.xml"

// TestR_NUGET_045_AFetchOfOnePackageAsksForItsEntryAlone: the digest that binds the fetch of a package comes from the upstream's entry of
// its version, one request and no page of the feed, kept for the next question; from a page the remote holds within its period without a
// request; and from the feed, page by page, where the upstream's answer says that it has no such entry.
func TestR_NUGET_045_AFetchOfOnePackageAsksForItsEntryAlone(t *testing.T) {
	const entry = "2.0.0.entry.xml"
	hold := func(pages ...int) func(*holdingRemote) {
		return func(r *holdingRemote) {
			for _, n := range pages {
				r.held[V2PagePath("acme.widgets", n)] = true
			}
		}
	}
	refuse := func(err error) func(*holdingRemote) {
		return func(r *holdingRemote) { r.Refused["acme.widgets/.v2/"+entry] = err }
	}
	failed := func(code string, opts ...errs.Option) error {
		return errs.E(errs.UpstreamFailed, code, "The upstream answered.", opts...)
	}
	for _, c := range []struct {
		name  string
		given func(*holdingRemote)
		asked string
		code  string // the error's code, "" for the announced digest
	}{
		{name: "nothing held", given: hold(), asked: entry},
		{name: "the page of the version held", given: hold(0, 1, 2)},
		{name: "the pages before it held", given: hold(0, 1), asked: entry},
		{name: "the page held past its period", asked: entry, given: func(r *holdingRemote) {
			hold(0, 1, 2)(r)
			r.Stale[V2PagePath("acme.widgets", 2)] = true
		}},
		{name: "no such entry", given: refuse(errs.UpstreamMissing()), asked: entry + " " + pagesAsked},
		{name: "no such function", given: refuse(failed(errs.CodeUpstreamUnexpectedStatus, errs.WithCause(errs.ErrUpstreamNotServed))), asked: entry + " " + pagesAsked},
		{name: "an answer that is no entry", given: refuse(failed(errs.CodeNuGetInvalidUpstreamDocument)), asked: entry + " " + pagesAsked},
		{name: "a page of another type", given: refuse(failed(errs.CodeUpstreamContentTypeBlocked)), asked: entry + " " + pagesAsked},
		{name: "a server's failure", given: refuse(failed(errs.CodeUpstreamError)), asked: entry, code: errs.CodeUpstreamError},
		{name: "a server's other failure", given: refuse(failed(errs.CodeUpstreamUnexpectedStatus)), asked: entry, code: errs.CodeUpstreamUnexpectedStatus},
		{name: "a refused credential", given: refuse(failed(errs.CodeUpstreamAuthFailed)), asked: entry, code: errs.CodeUpstreamAuthFailed},
		{name: "a rate limit", given: refuse(errs.E(errs.Unavailable, errs.CodeUpstreamRateLimited, "Too many requests.")), asked: entry, code: errs.CodeUpstreamRateLimited},
	} {
		t.Run(c.name, func(t *testing.T) {
			h, r, _, hash := entryCase(t)
			c.given(r)
			got, err := announced(t, h, "2.0.0")
			e, _ := errs.As(err)
			if c.code == "" && (err != nil || !slices.Equal(got, hash["2.0.0"])) || c.code != "" && (e == nil || e.Code != c.code) {
				t.Errorf("announced %x, %v, want the digest of 2.0.0 or %q", got, err, c.code)
			}
			if asked := strings.Join(r.asked, " "); asked != c.asked {
				t.Errorf("asked the upstream %q, want %q", asked, c.asked)
			}
			if c.code != "" || c.asked == "" {
				return
			}
			if r.asked = nil; len(r.Stale) == 0 && len(r.Refused) == 0 {
				if _, err := announced(t, h, "2.0.0"); err != nil || len(r.asked) != 0 {
					t.Errorf("the second question asked %q, %v, want nothing", r.asked, err)
				}
			}
		})
	}
}

// TestR_NUGET_045_APageHeldPastItsPeriodAnswersWhileTheUpstreamFails: where the entry cannot be asked, a page that names the version
// answers, and the feed is not asked; as long as cache.maxStaleSeconds lets a stale document answer (R-REPO-029), 0 without end.
func TestR_NUGET_045_APageHeldPastItsPeriodAnswersWhileTheUpstreamFails(t *testing.T) {
	h, r, _, hash := entryCase(t)
	r.Stale[V2PagePath("acme.widgets", 0)], r.held[V2PagePath("acme.widgets", 0)], r.expired = true, true, 10*time.Minute
	r.Refused["acme.widgets/.v2/1.0.0.entry.xml"] = errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream answered 503.")
	if got, err := announced(t, h, "1.0.0"); err != nil || !slices.Equal(got, hash["1.0.0"]) || strings.Join(r.asked, " ") != "1.0.0.entry.xml" {
		t.Errorf("announced %x, %v, asked %q, want the digest of the held page and the entry asked alone", got, err, r.asked)
	}
	ended := &formats.RemoteDocument{ExpiresAt: time.Now().Add(-10 * time.Minute)}
	gone := &formats.RemoteDocument{ExpiresAt: ended.ExpiresAt, GoneAt: ended.ExpiresAt}
	if !withinMaxStale(0, ended) || !withinMaxStale(3600, ended) || withinMaxStale(60, ended) || !withinMaxStale(60, gone) {
		t.Error("a page that ended 10 minutes ago answers without a bound, within an hour and once it is gone, not within a minute")
	}
}

// TestR_NUGET_045_OneVersionThroughTheV2FeedIsTheUpstreamsEntry: Packages(Id,Version) of a remote of a v2 upstream is answered from the
// upstream's entry of the version, one request, with the latest flags the upstream states; a version the remote stores and the upstream
// has no entry of states neither; a version neither the whole held feed nor the upstream names is 404 after
// the question for its entry alone.
func TestR_NUGET_045_OneVersionThroughTheV2FeedIsTheUpstreamsEntry(t *testing.T) {
	ask := func(t *testing.T, h *formattest.Host, version string) (*formattest.Response, map[string]string) {
		t.Helper()
		r := get(t, h, http.MethodGet, "v2/Packages(Id='Acme.Widgets',Version='"+version+"')")
		if r.Code != http.StatusOK {
			return r, nil
		}
		return r, readV2(t, r.Body.Bytes()).entries[0]
	}
	t.Run("the entry with its flags", func(t *testing.T) {
		h, r, _, hash := entryCase(t)
		a, e := ask(t, h, "1.1.0")
		if a.Code != http.StatusOK || e["Version"] != "1.1.0" || e["PackageHash"] != base64.StdEncoding.EncodeToString(hash["1.1.0"]) ||
			e["IsLatestVersion"] != "true" || e["IsAbsoluteLatestVersion"] != "false" || !strings.HasPrefix(e["@src"], v2FeedOfRemote+"/package/") {
			t.Errorf("1.1.0: %d %v", a.Code, e)
		}
		if strings.Contains(a.Body.String(), "up.test") {
			t.Errorf("the answer names the upstream: %s", a.Body.String())
		}
		if _, e := ask(t, h, "2.0.0"); e["IsLatestVersion"] != "false" || e["IsAbsoluteLatestVersion"] != "true" {
			t.Errorf("2.0.0: %v", e)
		}
		if got := strings.Join(r.asked, " "); got != "1.1.0.entry.xml 2.0.0.entry.xml" {
			t.Errorf("asked the upstream %q, want the two entries alone", got)
		}
	})
	t.Run("a version only the remote stores", func(t *testing.T) {
		h, r, st, _ := entryCase(t)
		seedV2(t, h, st, v2Version{id: "Acme.Widgets", version: "0.9.0", title: "Stored title", downloads: 4},
			v2Version{id: "Acme.Widgets", version: "1.1.0", title: "Stored title", downloads: 3})
		if _, e := ask(t, h, "1.1.0"); e["Title"] != "Stored title" || e["IsLatestVersion"] != "true" || e["DownloadCount"] != "7" || e["VersionDownloadCount"] != "3" {
			t.Errorf("the entry of a version the remote stores: %v", e)
		}
		r.asked = nil
		a, e := ask(t, h, "0.9.0")
		if a.Code != http.StatusOK || e["Title"] != "Stored title" || e["IsLatestVersion"] != "false" || e["IsAbsoluteLatestVersion"] != "false" {
			t.Errorf("0.9.0: %d %v", a.Code, e)
		}
		if got := strings.Join(r.asked, " "); got != "0.9.0.entry.xml "+pagesAsked {
			t.Errorf("asked the upstream %q", got)
		}
	})
	t.Run("a version the held feed does not name", func(t *testing.T) {
		h, r, _, _ := entryCase(t)
		for n := range 3 {
			r.held[V2PagePath("acme.widgets", n)] = true
		}
		if a, _ := ask(t, h, "9.9.9"); a.Code != http.StatusNotFound || strings.Join(r.asked, " ") != "9.9.9.entry.xml" {
			t.Errorf("9.9.9: %d, asked %q, want 404 and its entry alone", a.Code, r.asked)
		}
	})
	t.Run("a version the endpoint hides", func(t *testing.T) {
		h, r, _, _ := entryCase(t)
		useEndpoint(t, h, &formats.EndpointFacts{Name: "customers", Rules: true, ExposureFingerprint: "fp", Exposure: exposureView{
			packages: map[string]bool{"acme.widgets": true}, versions: map[string]bool{"1.1.0": true},
		}})
		if a, _ := ask(t, h, "2.0.0"); a.Code != http.StatusNotFound || len(r.asked) != 0 {
			t.Errorf("2.0.0: %d, asked %q, want 404 and nothing", a.Code, r.asked)
		}
		if a, _ := ask(t, h, "1.1.0"); a.Code != http.StatusOK {
			t.Errorf("1.1.0: %d", a.Code)
		}
	})
}

// TestR_NUGET_045_AFetchedEntryIsTheOneAskedFor: the address of an entry names the ID and the version as quoted texts below the root;
// its fill stores the entry of that ID and that version alone, maps its package to the address the entry names, and lists no versions.
func TestR_NUGET_045_AFetchedEntryIsTheOneAskedFor(t *testing.T) {
	a := New().Remote()
	up, _ := url.Parse(v2Upstream)
	rc := formats.RemoteContext{Upstream: up, Discovery: &remote.Discovery{V2: true}}
	path := formats.Path{Path: V2EntryPath("acme.widgets", "2.0.0-rc.1")}
	req, err := a.UpstreamRequest(context.Background(), rc, path, documentVariant)
	if err != nil || req.URL.String() != "https://up.test/api/v2/Packages(Id='acme.widgets',Version='2.0.0-rc.1')" ||
		!strings.Contains(req.Header.Get("Accept"), "application/atom+xml") {
		t.Errorf("the request of an entry: %v %v", req, err)
	}
	if u := v2EntryURL(up, "o'neil", "1.0.0"); u.String() != "https://up.test/api/v2/Packages(Id='o%27%27neil',Version='1.0.0')" {
		t.Errorf("a quote in an ID: %s", u)
	}
	if i := New().Classify(path); i.Kind != formats.PathMetadata || i.Package != "acme.widgets" || i.Version != "2.0.0-rc.1" {
		t.Errorf("classified %+v", i)
	}
	if !a.ExpectsType(path, "application/atom+xml") || a.ExpectsType(path, "application/json") {
		t.Error("an entry is an Atom document")
	}
	fill := func(doc []byte) (formats.Prepared, error) {
		return a.PrepareFill(context.Background(), rc, path, documentVariant, strings.NewReader(string(doc)), int64(len(doc)))
	}
	got, err := fill(v2EntryDoc("Acme.Widgets", "2.0.0-RC.1", nil, false, false))
	if err != nil || len(got.Mappings) != 1 || got.Mappings[0].Path.Path != NupkgPath("acme.widgets", "2.0.0-rc.1") ||
		got.Mappings[0].Upstream != "https://up.test/api/v2/package/Acme.Widgets/2.0.0-RC.1" {
		t.Fatalf("the fill: %+v %v", got, err)
	}
	if _, listed := (remoteAdapter{}).ListedVersions(path, documentVariant, got.Data); listed {
		t.Error("an entry lists the versions of its ID")
	}
	for name, doc := range map[string][]byte{
		"another ID":      v2EntryDoc("Acme.Other", "2.0.0-RC.1", nil, false, false),
		"another version": v2EntryDoc("Acme.Widgets", "2.0.0", nil, false, false),
		"a feed":          v2FeedPage("Acme.Widgets", []string{"2.0.0-RC.1"}, nil, ""),
		"no XML":          []byte(`{}`),
	} {
		if _, err := fill(doc); !isInvalidDocument(err) {
			t.Errorf("%s was stored as the entry: %v", name, err)
		}
	}
	for _, file := range []string{"2.0.entry.xml", "2.0.0-RC.1.entry.xml", ".entry.xml", "x.entry.xml"} {
		if _, err := parseTarget(formats.Path{Path: "acme.widgets/.v2/" + file}); errs.KindOf(err) != errs.NotFound {
			t.Errorf("%s names an entry: %v", file, err)
		}
	}
}

func isInvalidDocument(err error) bool {
	e, ok := errs.As(err)
	return ok && e.Code == errs.CodeNuGetInvalidUpstreamDocument
}
