package nuget

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/nuget/odata"
	"github.com/guided-traffic/quader/internal/formats/nuget/remote"
	"github.com/guided-traffic/quader/internal/upstreamurl"
	"github.com/guided-traffic/quader/internal/workmem"
)

// A remote whose upstream speaks NuGet v2 (R-NUGET-045). The upstream's address answers a service document instead of a service
// index (Q-NUGET-219); of an ID the remote reads FindPackagesById and every page its next links name, each stored as the upstream
// sent it at "{lower_id}/.v2/<n>.xml" with the format's periods. The version list and the registration are rendered from those pages
// by the renderer of every other remote (handlers_remote.go), so every v3 route of the remote works over a v2 upstream. A question about
// one version reads that version's entry alone (remote_v2_entry.go). A package is fetched from the address its entry names, which the
// fill of the page or of the entry records in the URL map, as the address of the next page; the SHA-512 the entry announces binds the
// fill (BeforeArtifact, Q-NUGET-224).
//
//	.nuget/index.json ── v2 service document ──▶ Discovery.V2
//	{id}/.v2/0.xml    ── FindPackagesById()?id='{id}'&semVerLevel=2.0.0
//	{id}/.v2/1.xml    ── the next link of page 0 (URL map) ──▶ … at most remote.MaxV2Pages
//	{id}/.v2/{v}.entry.xml ── Packages(Id='{id}',Version='{v}')
//	{id}/{v}/{id}.{v}.nupkg ── the entry's content src (URL map), its redirect followed to an extra host

const v2PageSuffix = ".xml"

// V2PagePath is the canonical path of page n of the feed of an ID at a v2 upstream.
func V2PagePath(lowerID string, n int) string {
	return lowerID + "/" + canonV2 + "/" + strconv.Itoa(n) + v2PageSuffix
}

// v2PageNumber reads the file name of a page, "<n>.xml" with n in decimal without a leading zero and below remote.MaxV2Pages.
func v2PageNumber(file string) (int, bool) {
	digits, ok := strings.CutSuffix(file, v2PageSuffix)
	if !ok || digits == "" || len(digits) > 4 || (len(digits) > 1 && digits[0] == '0') {
		return 0, false
	}
	n, err := strconv.Atoi(digits)
	if err != nil || n < 0 || n >= remote.MaxV2Pages || strconv.Itoa(n) != digits {
		return 0, false
	}
	return n, true
}

// v2UpstreamURL is the address of a document or file of a v2 upstream below its root, the remote's own URL: the first page of an
// ID's feed and a package; a later page is asked at the address the page before named (the URL map), and its derived address is the
// first page's, which the map always overrides. Every other resource of the canonical layout has no v2 counterpart: its 404.
func v2UpstreamURL(upstream *url.URL, t target) (*url.URL, error) {
	root, err := v2Root(upstream)
	if err != nil {
		return nil, err
	}
	switch t.kind {
	case kindV2Page:
		// The ID is a quoted OData string: a quote inside it is doubled (R-NUGET-042).
		u := v2Function(root, "FindPackagesById")
		u.RawQuery = "id=" + url.QueryEscape("'"+strings.ReplaceAll(t.id, "'", "''")+"'") + "&semVerLevel=2.0.0"
		return u, nil
	case kindV2Entry:
		return v2EntryURL(root, t.id, t.version), nil
	case kindPackage:
		return upstreamurl.Join(root, "package", t.id, t.version)
	}
	return nil, errs.E(errs.NotFound, errs.CodeNotFound, "A NuGet v2 upstream has no such resource; the remote renders it from the upstream's feed.")
}

// v2Root is the root of a v2 upstream, the remote's URL without credentials, query and fragment, ending in a slash.
func v2Root(upstream *url.URL) (*url.URL, error) {
	if upstream == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The NuGet v2 upstream's address is unknown.")
	}
	root := *upstream
	root.User, root.Fragment, root.RawFragment, root.RawQuery, root.ForceQuery = nil, "", "", "", false
	if !strings.HasSuffix(root.Path, "/") {
		root.Path += "/"
		if root.RawPath != "" {
			root.RawPath += "/"
		}
	}
	return &root, nil
}

// v2Function is the address of a function below a v2 upstream's root, its parentheses kept as the galleries write them in their own
// next links.
func v2Function(root *url.URL, name string) *url.URL {
	u := *root
	u.RawPath = root.EscapedPath() + name + "()"
	u.Path += name + "()"
	return &u
}

// v2SearchRequest is the request of a search passed through to a v2 upstream (R-NUGET-045): its Search() with the query the format's
// parser read, written by Quader's own writer (odata.Query.Encode), so that nothing of a client's text reaches the upstream. A v3
// upstream's search is not asked in v2 (Q-NUGET-232).
func v2SearchRequest(ctx context.Context, rc formats.RemoteContext, d *remote.Discovery, params url.Values) (*http.Request, error) {
	if !d.V2 {
		return nil, errs.E(errs.NotFound, errs.CodeNotFound, "The upstream speaks NuGet v3; its search is not asked in v2.")
	}
	q, err := odata.ParseQuery(odata.Search, params.Encode())
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The v2 search to pass through does not parse.", errs.WithCause(err))
	}
	root, err := v2Root(rc.Upstream)
	if err != nil {
		return nil, err
	}
	u := v2Function(root, "Search")
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	req.Header.Set("Accept", "application/atom+xml, application/xml")
	return req, nil
}

// v2Bounds are the bounds of the feeds the adapter reads: its format's.
func (a remoteAdapter) v2Bounds() remote.V2Bounds {
	if a.f == nil {
		return remote.DefaultV2Bounds()
	}
	return a.f.v2Feed
}

// v2PageMappings checks a fetched page of a v2 upstream's feed before it is stored and returns the URL-map rows it names: the next
// page, and the package of each entry (R-REPO-043). A page that is no feed of the ID, or exceeds a bound, is the 502
// nuget_invalid_upstream_document with the previous entry kept. The host of the next page is the engine's to judge when it is
// asked; the host of a package likewise, when it is fetched. It returns the versions of the page too, and whether they are every
// version of the ID: a first page that names no next page, the empty feed of an ID the upstream does not have included
// (R-REPO-079).
func (a remoteAdapter) v2PageMappings(rc formats.RemoteContext, t target, doc []byte, m *workmem.Meter) ([]formats.URLMapping, []string, bool, error) {
	bounds := a.v2Bounds()
	page, err := remote.ReadV2Page(doc, bounds, t.id, rc.Upstream, m)
	if err != nil {
		return nil, nil, false, err
	}
	var maps []formats.URLMapping
	if page.Next != nil && t.feedPage+1 < bounds.Pages {
		maps = append(maps, formats.URLMapping{Path: formats.Path{Path: V2PagePath(t.id, t.feedPage+1)}, Upstream: page.Next.String()})
	}
	for ver, u := range page.Packages {
		maps = append(maps, formats.URLMapping{Path: formats.Path{Path: NupkgPath(t.id, ver)}, Upstream: u.String()})
	}
	return maps, page.Versions, t.feedPage == 0 && page.Next == nil, nil
}

// upstreamSpeaksV2 reports whether the upstream of the remote rq addresses speaks NuGet v2: whether its stored discovery document is
// a service document. The answer is kept in the replica's rendition cache for the repository's configuration, so that a request
// of a v3 remote costs a cache hit and no read of the document; a changed URL is a new configuration. What a stored copy of another
// address says holds for this request alone, which reads what is stored from there by it (protocolNow).
func upstreamSpeaksV2(ctx context.Context, h formats.Host, rq *formats.Request) (bool, error) {
	v2, _, err := protocolNow(ctx, h, rq)
	return v2, err
}

// protocolNow is upstreamSpeaksV2 with whether the answer is of the address the remote has now: now is false where that address could not
// be read and a stored copy of another one answers (Q-REPO-206370).
func protocolNow(ctx context.Context, h formats.Host, rq *formats.Request) (v2, now bool, err error) {
	if v2, known := knownProtocol(h, rq); known {
		return v2, true, nil
	}
	doc, err := h.Remote().Metadata(ctx, rq, formats.Path{Path: canonDiscovery + "/" + indexFile}, documentVariant)
	if errs.KindOf(err) == errs.NotFound || (err == nil && doc.Status.Negative) {
		return false, true, nil // the 404 of the service index is answered by the read that needs it
	}
	if err != nil {
		return false, false, err
	}
	raw, err := doc.Bytes(ctx)
	if err != nil {
		return false, false, err
	}
	v2 = remote.IsXML(raw)
	if doc.OfAnotherAddress {
		return v2, false, nil
	}
	protocol := "v3"
	if v2 {
		protocol = "v2"
	}
	h.Renditions().Put(protocolKey(rq), []byte(protocol))
	return v2, true, nil
}

// protocolKey is the rendition-cache key of the protocol of the remote rq addresses, for the repository's configuration.
func protocolKey(rq *formats.Request) formats.RenditionKey {
	return formats.RenditionKey{
		Repo: rq.RepoRef(), Variant: "remote/protocol", Encoding: encodingOf(false),
		Settings: strconv.FormatInt(rq.Repo.Serving, 10), RenderVersion: RenderVersion,
	}
}

// knownProtocol is the protocol of the remote rq addresses when the rendition cache holds it: whether it is v2, and whether it is known.
func knownProtocol(h formats.Host, rq *formats.Request) (v2, known bool) {
	b, ok := h.Renditions().Get(protocolKey(rq))
	return ok && string(b) == "v2", ok
}

// v2Reader reads what the v2 upstream of a remote says of one ID, through the engine, for one request: the remote's own, or the one a
// virtual repository derived for its member. Its methods are in this file and in remote_v2_entry.go.
type v2Reader struct {
	h      formats.Host
	rq     *formats.Request
	id     string // the lower-case ID
	origin *url.URL
	bounds remote.V2Bounds
}

func (a remoteAdapter) v2Reader(h formats.Host, rq *formats.Request, lowerID string) (*v2Reader, error) {
	origin, err := upstreamOf(rq)
	if err != nil {
		return nil, err
	}
	return &v2Reader{h: h, rq: rq, id: lowerID, origin: origin, bounds: a.v2Bounds()}, nil
}

// v2Reader is the adapter's for a request the format's handlers answer.
func (f *Format) v2Reader(rq *formats.Request, lowerID string) (*v2Reader, error) {
	return remoteAdapter{f: f}.v2Reader(rq.Host, rq, lowerID)
}

// budget is what the kept pages of the ID are read within and charged to.
func (r *v2Reader) budget(ctx context.Context) *remote.Budget {
	return remote.NewBudget(ctx, r.bounds.KeptBytes)
}

// feedOf reads the ID's pages within the feed's bounds and b.
func (r *v2Reader) feedOf(b *remote.Budget) *remote.V2Feed { return b.V2Feed(r.bounds, r.id, r.origin) }

// storedV2Page is a page of the feed as the remote stores it. read reads its bytes.
type storedV2Page struct {
	digest [32]byte
	size   int64
	read   func(ctx context.Context) ([]byte, error)
}

func storedPageOf(doc *formats.RemoteDocument) storedV2Page {
	return storedV2Page{digest: doc.Digest, size: doc.Size, read: doc.Bytes}
}

// text is the reduced form of a stored page (remote.V2Page.Text), kept in the rendition cache by the page's digest, so that a replica reads
// the bytes of a page once (Q-NUGET-81120). It holds what the upstream says and nothing of the request: the caller's read, the exposure and
// the rules are decided over it by who asked. A page too large for the cache is reduced again at each question. The bytes and the memory of
// the reading are given back before text returns.
func (r *v2Reader) text(ctx context.Context, p storedV2Page) ([]byte, error) {
	key := formats.RenditionKey{
		Repo: r.rq.RepoRef(), Package: r.id, Variant: "remote/v2page", Encoding: encodingOf(false),
		// The addresses of a page are resolved against the upstream's: a page of the same bytes at another address is another one.
		Settings: digestHex(p.digest) + "/" + r.origin.Redacted(), RenderVersion: RenderVersion,
	}
	return r.h.Renditions().Load(ctx, key, func(ctx context.Context) ([]byte, error) {
		if p.size > r.bounds.PageBytes {
			return nil, remote.V2PageTooLarge(r.bounds, r.id, p.size)
		}
		ctx, end := workmem.Gather(ctx)
		defer end()
		raw, err := p.read(ctx)
		if err != nil {
			return nil, err
		}
		m := remote.NewMeter(ctx)
		defer m.Release()
		page, err := remote.ReadV2Page(raw, r.bounds, r.id, r.origin, m)
		if err != nil {
			return nil, err
		}
		return page.Text(m)
	})
}

// page reads a stored page into feed.
func (r *v2Reader) page(ctx context.Context, feed *remote.V2Feed, p storedV2Page) (*remote.V2Page, error) {
	text, err := r.text(ctx, p)
	if err != nil {
		return nil, err
	}
	return feed.Kept(ctx, text)
}

// v2Feed is the stored pages of the feed of an ID at a v2 upstream, in order.
type v2Feed struct {
	r     *v2Reader
	pages []storedV2Page
	// status is the Cache-Status of the first page.
	status string
}

// fingerprint is a function of the stored pages: the validator and the rendition key of a document rendered from them.
func (f *v2Feed) fingerprint() string {
	h := sha256.New()
	for _, p := range f.pages {
		h.Write(p.digest[:])
	}
	return hex.EncodeToString(h.Sum(nil))
}

// feed reads the pages of the feed through the engine, fresh, refreshed or stale, one after the other: page n+1 only when page n names a
// next page, within the bounds of one ID's feed. Of each page it reads the facts its kept form begins with, so a request reads no page's
// bytes when they are unchanged. The first page's 404 is the ID's; a later page the one before names and the upstream does not have is an
// upstream that contradicts itself.
func (r *v2Reader) feed(ctx context.Context) (*v2Feed, error) {
	f := &v2Feed{r: r}
	count := r.feedOf(r.budget(ctx))
	for n := 0; ; n++ {
		doc, err := r.h.Remote().Metadata(ctx, r.rq, formats.Path{Path: V2PagePath(r.id, n)}, documentVariant)
		if err == nil && doc.Status.Negative {
			err = errs.E(errs.NotFound, errs.CodeNotFound, "The resource does not exist.", errs.WithHeader("Cache-Status", doc.Status.Header))
		}
		if err != nil {
			if n > 0 && errs.KindOf(err) == errs.NotFound {
				return nil, errs.E(errs.UpstreamFailed, errs.CodeNuGetInvalidUpstreamDocument,
					"A page of the upstream's NuGet v2 feed of "+r.id+" names a next page the upstream does not have.")
			}
			return nil, err
		}
		if n == 0 {
			f.status = doc.Status.Header
		}
		page := storedPageOf(doc)
		f.pages = append(f.pages, page)
		text, err := r.text(ctx, page)
		if err != nil {
			return nil, err
		}
		facts, err := remote.ReadV2PageFacts(text)
		if err != nil {
			return nil, err
		}
		if err := count.Count(facts); err != nil || !facts.More {
			return f, err
		}
	}
}

// v2Listing is what the pages of a feed say of the ID: its versions, ascending, and by a version's URL form the SHA-512 its entry
// announces, the latest flags it states, and whether its tags were shortened. A version two pages name is the one of the first.
type v2Listing struct {
	versions  []remote.Version
	hashes    map[string][]byte
	latest    map[string]remote.V2Latest
	shortened map[string]bool
}

// v2Collector collects the pages of a feed into the listing of the ID.
type v2Collector struct {
	c *remote.Collector
	l v2Listing
}

func newV2Collector(lowerID string, b *remote.Budget) *v2Collector {
	return &v2Collector{c: remote.NewCollector(lowerID, b.Meter()), l: v2Listing{
		hashes: map[string][]byte{}, latest: map[string]remote.V2Latest{}, shortened: map[string]bool{},
	}}
}

func (c *v2Collector) add(page *remote.V2Page) error {
	if err := c.c.Add(page.Leaves); err != nil {
		return err
	}
	addNew(c.l.hashes, page.Hashes)
	addNew(c.l.latest, page.Latest)
	addNew(c.l.shortened, page.Shortened)
	return nil
}

// addNew adds to all what it has no value for yet.
func addNew[V any](all, more map[string]V) {
	for k, v := range more {
		if _, has := all[k]; !has {
			all[k] = v
		}
	}
}

func (c *v2Collector) listing() v2Listing {
	c.l.versions = c.c.Versions()
	return c.l
}

// listing reads the kept entries of the pages into the listing of the ID, one page after the other, within b.
func (f *v2Feed) listing(ctx context.Context, b *remote.Budget) (v2Listing, error) {
	c, feed := newV2Collector(f.r.id, b), f.r.feedOf(b)
	for _, p := range f.pages {
		page, err := f.r.page(ctx, feed, p)
		if err != nil {
			return v2Listing{}, err
		}
		if err := c.add(page); err != nil {
			return v2Listing{}, err
		}
	}
	l := c.listing()
	recordV2Listing(ctx, f.r.rq, f.r.id, "v2/"+f.fingerprint(), len(f.pages), l.versions)
	return l, nil
}

// upstreamOf is the URL of the remote rq addresses.
func upstreamOf(rq *formats.Request) (*url.URL, error) {
	s, ok := rq.Repo.Remote()
	if !ok {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The repository is no remote repository.")
	}
	u, err := url.Parse(s.URL)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The remote's URL does not parse.", errs.WithCause(err))
	}
	return u, nil
}

// remoteV2Source resolves a document of the ID lowerID of a remote whose upstream speaks v2: the stored pages of its feed, whose
// versions render hands to the renderer of the document. An ID whose feed holds no entry has no document.
func (f *Format) remoteV2Source(ctx context.Context, rq *formats.Request, lowerID, heldFp string, render func(ctx context.Context, vs []remote.Version) ([]byte, bool, error)) (remoteSource, error) {
	r, err := f.v2Reader(rq, lowerID)
	if err != nil {
		return remoteSource{}, err
	}
	feed, err := r.feed(ctx)
	if err != nil {
		return remoteSource{}, err
	}
	return remoteSource{
		fingerprint: "v2/" + feed.fingerprint() + heldFp, status: feed.status,
		render: func(ctx context.Context) ([]byte, bool, error) {
			b := r.budget(ctx)
			defer b.Release()
			l, err := feed.listing(ctx, b)
			if err != nil {
				return nil, false, err
			}
			return render(ctx, l.versions)
		},
	}, nil
}

// recordV2Listing records the versions of an ID's feed of more than one page as every version the upstream offers of it
// (repositories-and-proxy.md R-REPO-079, R-NUGET-045): the fill of a page holds a part of them, a rendering every page, so the gone
// rule learns of a deleted version here. A feed of one page was recorded by its fill. It records once per replica for the pages read,
// which fingerprint names, the rendition cache remembering it; a failure is logged, and the answer does not wait for a later attempt.
func recordV2Listing(ctx context.Context, rq *formats.Request, lowerID, fingerprint string, pages int, vs []remote.Version) {
	if pages < 2 {
		return
	}
	key := formats.RenditionKey{
		Repo: rq.RepoRef(), Package: lowerID, Variant: "remote/v2listed", Encoding: encodingOf(false),
		Settings: fingerprint, RenderVersion: RenderVersion,
	}
	if _, done := rq.Host.Renditions().Get(key); done {
		return
	}
	versions := make([]string, len(vs))
	for i, v := range vs {
		versions[i] = v.Row.LowerVersion
	}
	st, err := storeOf(rq.Host.FormatData(ID))
	if err == nil {
		err = st.RecordUpstreamVersions(ctx, rq.RepoRef().ID, lowerID, versions)
	}
	if err != nil {
		logOf(rq).Warn("recording the versions a NuGet v2 upstream offers failed", "repo", rq.Repo.Name, "id", lowerID, "error", err)
		return
	}
	rq.Host.Renditions().Put(key, []byte{1})
}

// BeforeArtifact announces the SHA-512 a v2 upstream's entry names for a package that is not cached (R-NUGET-045, Q-NUGET-224): it
// binds the fill under integrity.checksumPolicy verify-if-available, so a package whose bytes differ is refused with 502 and nothing
// is stored. A v3 upstream announces no digest (R-NUGET-015), a cached package is served as it is cached (R-REPO-029), and the
// cache view never asks: none of them reads an entry.
func (a remoteAdapter) BeforeArtifact(ctx context.Context, h formats.Host, rq *formats.Request, p formats.Path) (formats.Digests, error) {
	t, err := parseTarget(p)
	if err != nil {
		return formats.Digests{}, nil //nolint:nilerr // a path that is no resource of the remote is no package: the fetch answers it
	}
	if t.kind != kindPackage || rq.CacheView {
		return formats.Digests{}, nil
	}
	if v2, known := knownProtocol(h, rq); known && !v2 {
		return formats.Digests{}, nil
	}
	if _, cached, err := h.Remote().Cached(ctx, rq, p); err == nil && cached {
		return formats.Digests{}, nil
	}
	v2, now, err := protocolNow(ctx, h, rq)
	switch {
	case err == nil && !now:
		return formats.Digests{}, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The service index of the upstream address "+rq.Repo.Name.String()+
			" has now could not be read, so it is not known where the package lies.")
	case err != nil || !v2:
		return formats.Digests{}, err // a service index that cannot be read fails the fetch as it would fail the fetch's own read
	}
	r, err := a.v2Reader(h, rq, t.id)
	if err != nil {
		return formats.Digests{}, err
	}
	e, err := r.entryFor(ctx, t.version, false)
	if err != nil || e == nil {
		return formats.Digests{}, err // a version the upstream's feed does not name: the fetch answers it
	}
	defer e.release()
	return formats.Digests{SHA512: e.sha512}, nil
}

// MaxShadowProbeBytes bounds what the shadowing probe reads of the first page of an ID's feed (Q-NUGET-239). A longer page is cut there and
// decided by the entries read whole.
const MaxShadowProbeBytes = 4 << 20

var _ formats.ShadowProber = remoteAdapter{}

// ShadowProbe implements [formats.ShadowProber] for a v2 upstream (R-NUGET-045, Q-NUGET-239): its feed answers 200 for any ID, so the
// probe of the ID's version list asks the first page of FindPackagesById and reads it. A v3 upstream's version list decides by its
// status (R-NUGET-015).
func (remoteAdapter) ShadowProbe(rc formats.RemoteContext, doc formats.Path) (formats.Path, int64, bool) {
	d, ok := rc.Discovery.(*remote.Discovery)
	if !ok || d == nil || !d.V2 {
		return formats.Path{}, 0, false
	}
	t, err := parseTarget(doc)
	if err != nil || t.kind != kindVersions {
		return formats.Path{}, 0, false
	}
	return formats.Path{Path: V2PagePath(t.id, 0)}, MaxShadowProbeBytes, true
}

// ReadShadowProbe implements [formats.ShadowProber]: the ID is served when the page holds an entry of it and not served when the page
// is a feed without an entry. A page that was cut can say served alone, by an entry of the ID read whole. Every doubt is undetermined:
// another status than 2xx, a cut page without such an entry, a page that is no feed, and a page whose entries are all of another ID or of
// no version.
func (a remoteAdapter) ReadShadowProbe(rc formats.RemoteContext, probe formats.Path, status int, body []byte, cut bool) formats.ShadowVerdict {
	t, err := parseTarget(probe)
	if err != nil || t.kind != kindV2Page || status < 200 || status > 299 {
		return formats.ShadowUndetermined
	}
	bounds := a.v2Bounds()
	bounds.PageBytes = MaxShadowProbeBytes
	if cut {
		if remote.CutV2PageServes(body, bounds, t.id, rc.Upstream) {
			return formats.ShadowServed
		}
		return formats.ShadowUndetermined
	}
	page, err := remote.ReadV2Page(body, bounds, t.id, rc.Upstream, remote.NewMeter(context.Background()))
	switch {
	case err != nil:
		return formats.ShadowUndetermined
	case len(page.Leaves) > 0:
		return formats.ShadowServed
	case page.Entries == 0:
		return formats.ShadowNotServed
	}
	return formats.ShadowUndetermined
}
