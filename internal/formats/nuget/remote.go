package nuget

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/nuget/id"
	"github.com/guided-traffic/quader/internal/formats/nuget/registration"
	"github.com/guided-traffic/quader/internal/formats/nuget/remote"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/formats/nuget/version"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/upstreamurl"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The remote class (R-NUGET-014, R-NUGET-015). The remote engine owns the request path, the
// freshness, the collapsing of concurrent fetches, the negative cache and the circuit
// (R-REPO-025 to R-REPO-031); this file is what NuGet adds to it: where the upstream's
// resources are (the service index), which request fetches a document, what a fetched document
// must be before it is stored, and what is recorded of it in the transaction that stores it.
// The documents a client sees are rendered from the stored ones (handlers_remote.go), and the
// packages are inspected before they are stored (remote_fill.go).

// documentVariant is the one variant of every metadata document a NuGet remote stores: the
// upstream's bytes as they came. The registration hive, the paging and the SemVer 2.0.0 filter
// are decided at serve time, never at fill time (R-NUGET-015). A virtual repository asks its
// remote members for the same bytes under the variants of its merged documents ([VariantFlat],
// [VariantRegistration]); they are the upstream's bytes too (Q-NUGET-67).
const documentVariant = "doc"

// storesVariant says whether a variant is one of the stored upstream documents.
func storesVariant(variant string) bool {
	return variant == documentVariant || variant == VariantFlat || variant == VariantRegistration
}

// Remote returns the format's remote adapter. It is a stable value, because Register records
// the instance it returns.
func (f *Format) Remote() formats.RemoteAdapter { return remoteAdapter{f: f} }

// remoteAdapter embeds the defaults of the contract: NuGet declares no artifact gate (NuGet v3
// announces no package digest, R-NUGET-015) and the pass-through query is the forwarded
// search's.
type remoteAdapter struct {
	formats.RemoteBase
	f *Format
}

var (
	_ formats.RemoteAdapter = remoteAdapter{}
	_ formats.Discoverer    = remoteAdapter{}
	_ formats.FillInspector = remoteAdapter{}
)

// kind is the document or file a canonical path of a remote repository addresses.
type docKind int

const (
	kindDiscovery docKind = iota + 1
	kindVersions
	kindRegIndex
	kindRegPage
	kindPackage
	kindSpec
	// kindSymbol is a symbol file of the remote's symbol server (R-NUGET-022).
	kindSymbol
	// kindVulnIndex and kindVulnPage are the upstream's vulnerability index and one of its pages (R-NUGET-023).
	kindVulnIndex
	kindVulnPage
	// kindV2Page is a page of the feed of an ID at an upstream that speaks NuGet v2 (R-NUGET-045).
	kindV2Page
	// kindV2Entry is that upstream's entry of one version (Q-NUGET-66240).
	kindV2Entry
)

// target is a canonical path taken apart.
type target struct {
	kind docKind
	// id is the lower-case ID of every kind but the discovery document and a symbol file, version the URL form of
	// a package file and of a v2 upstream's entry, lower and upper the bounds of a registration page.
	id, version, lower, upper string
	// key and sums are a symbol file's key and the checksums its fetch names, as the segment of its cache path writes them
	// (SymbolCachePath; "" for none). A text, so that a target stays comparable.
	key, sums string
	// page is the @name of a vulnerability page (vulnPagePath).
	page string
	// feedPage is the number of a page of a v2 upstream's feed, 0 for the first.
	feedPage int
}

// parseTarget resolves a canonical path of a remote repository. A path no document or file of the
// remote class lives at (embedded files are read another way) is the 404 of a missing resource.
func parseTarget(p formats.Path) (target, error) {
	missing := errs.E(errs.NotFound, errs.CodeNotFound, "The resource does not exist.")
	switch p.Path {
	case canonDiscovery + "/" + indexFile:
		return target{kind: kindDiscovery}, nil
	case vulnIndexPath:
		return target{kind: kindVulnIndex}, nil
	}
	segs := strings.Split(p.Path, "/")
	if segs[0] == canonVulnerability {
		if name, ok := vulnPageTarget(segs); ok {
			return target{kind: kindVulnPage, page: name}, nil
		}
		return target{}, missing
	}
	if segs[0] == canonSymbols {
		key, sums, ok := symbolCacheTarget(segs)
		if !ok {
			return target{}, missing
		}
		return target{kind: kindSymbol, key: key, sums: sums.segment()}, nil
	}
	if len(segs) < 2 {
		return target{}, missing
	}
	name, ok := lowerID(segs[0])
	if !ok || name != segs[0] {
		return target{}, missing
	}
	t := target{id: name}
	switch {
	case len(segs) == 2 && segs[1] == indexFile:
		t.kind = kindVersions
	case segs[1] == canonRegistration && len(segs) == 3 && segs[2] == indexFile:
		t.kind = kindRegIndex
	case segs[1] == canonV2 && len(segs) == 3:
		if v, ok := v2EntryVersion(segs[2]); ok {
			t.kind, t.version = kindV2Entry, v
			break
		}
		n, ok := v2PageNumber(segs[2])
		if !ok {
			return target{}, missing
		}
		t.kind, t.feedPage = kindV2Page, n
	case segs[1] == canonRegistration && len(segs) == 5 && segs[2] == registrationPageSeg && strings.HasSuffix(segs[4], jsonSuffix):
		lo, ok1 := urlForm(segs[3])
		hi, ok2 := urlForm(strings.TrimSuffix(segs[4], jsonSuffix))
		if !ok1 || !ok2 || lo != segs[3] || hi != strings.TrimSuffix(segs[4], jsonSuffix) {
			return target{}, missing
		}
		t.kind, t.lower, t.upper = kindRegPage, lo, hi
	case len(segs) == 3:
		v, ok := urlForm(segs[1])
		if !ok || v != segs[1] {
			return target{}, missing
		}
		t.version = v
		switch segs[2] {
		case NupkgFile(name, v):
			t.kind = kindPackage
		case name + nuspecSuffix:
			t.kind = kindSpec
		default:
			return target{}, missing
		}
	default:
		return target{}, missing
	}
	return t, nil
}

// RegistrationPagePath is the canonical path of a registration page of an ID: the page is
// keyed by its bounds, which the upstream's index names, so that a page whose range changed is
// another document and a fresh stored page is never served for a range it does not hold
// (Q-NUGET-51).
func RegistrationPagePath(lowerID, lower, upper string) string {
	return lowerID + "/" + canonRegistration + "/" + registrationPageSeg + "/" + lower + "/" + upper + jsonSuffix
}

// RegistrationIndexPath is the canonical path of the registration index of an ID in the cache of
// a remote repository (R-NUGET-015).
func RegistrationIndexPath(lowerID string) string {
	return lowerID + "/" + canonRegistration + "/" + indexFile
}

// DiscoveryDocument names the service index of the upstream: a metadata document of the
// repository like any other (R-NUGET-015), resolved before the first request that needs an
// address (Q-ARCH-268).
func (remoteAdapter) DiscoveryDocument() (formats.Path, string, bool) {
	return formats.Path{Path: canonDiscovery + "/" + indexFile}, documentVariant, true
}

// ParseDiscovery reads the stored service index. A feed that lacks a required resource is the
// 502 of the first request, naming the resource (Q-NUGET-14).
func (remoteAdapter) ParseDiscovery(_ context.Context, _ formats.RemoteContext, doc []byte) (any, error) {
	return remote.ParseDiscovery(doc)
}

// discovery returns what the engine resolved for the fetch.
func discovery(rc formats.RemoteContext) (*remote.Discovery, error) {
	d, ok := rc.Discovery.(*remote.Discovery)
	if !ok || d == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The upstream addresses of the NuGet remote were requested before its service index was resolved.")
	}
	return d, nil
}

// UpstreamRequest maps a canonical path to the upstream request (R-NUGET-015): the service
// index is the remote's URL itself, every other address comes from the resource the index
// announced for it and the canonical path, never from a host a client named (R-REPO-043).
func (a remoteAdapter) UpstreamRequest(ctx context.Context, rc formats.RemoteContext, p formats.Path, variant string) (*http.Request, error) {
	t, err := parseTarget(p)
	if err != nil {
		return nil, err
	}
	if first, ok := v2MergedPage(rc, t, variant); ok {
		t = first
	}
	if t.kind == kindSymbol {
		return symbolRequest(ctx, rc, t)
	}
	var u *url.URL
	accept := "application/json"
	switch t.kind {
	case kindDiscovery:
		// The address answers a v3 service index or a v2 service document (Q-NUGET-219): the request names no type, so that it is
		// the request of the connection test's probe, whose answer decided the protocol there.
		c := *rc.Upstream
		c.User, c.Fragment, c.RawFragment = nil, "", ""
		u, accept = &c, ""
	default:
		d, err := discovery(rc)
		if err != nil {
			return nil, err
		}
		if d.V2 {
			u, err = v2UpstreamURL(rc.Upstream, t)
			accept = "application/atom+xml, application/xml"
		} else {
			u, err = upstreamURL(d, t)
		}
		if err != nil {
			return nil, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	if accept != "" && t.kind != kindPackage && t.kind != kindSpec {
		req.Header.Set("Accept", accept)
	}
	return req, nil
}

// symbolRequest is the request for a symbol file at the remote's symbol server (R-NUGET-022): nuget.symbolServerUrl and the
// lower-cased key, with the checksums of the cache path in SymbolChecksum. A remote without a symbol server has no symbol
// file: the 404 of a member that does not have it, so a virtual repository asks its next member. The host of the address is
// checked by the remote request path, which allows the upstream's origin and remote.extraHosts (R-REPO-043).
func symbolRequest(ctx context.Context, rc formats.RemoteContext, t target) (*http.Request, error) {
	server := ""
	if rc.Repo != nil {
		server = settingsOf(rc.Repo.Config).SymbolServerURL
	}
	if server == "" {
		return nil, errs.E(errs.NotFound, errs.CodeNotFound, "This remote repository asks no symbol server (nuget.symbolServerUrl).")
	}
	base, err := url.Parse(server)
	if err != nil || (base.Scheme != "https" && base.Scheme != "http") || base.Host == "" {
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "nuget.symbolServerUrl is no http(s) address.")
	}
	u, err := upstreamurl.Join(base, strings.Split(t.key, "/")...)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	if sums, ok := checksumsOfSegment(t.sums); ok {
		req.Header.Set(symbolChecksumHeader, sums.header())
	}
	return req, nil
}

// upstreamURL is the address of a document or file below the resource that serves it.
func upstreamURL(d *remote.Discovery, t target) (*url.URL, error) {
	switch t.kind {
	case kindVersions:
		return upstreamurl.Join(d.Content, t.id, indexFile)
	case kindPackage:
		return upstreamurl.Join(d.Content, t.id, t.version, NupkgFile(t.id, t.version))
	case kindSpec:
		return upstreamurl.Join(d.Content, t.id, t.version, t.id+nuspecSuffix)
	case kindRegIndex:
		return upstreamurl.Join(d.Registration, t.id, indexFile)
	case kindRegPage:
		return upstreamurl.Join(d.Registration, t.id, registrationPageSeg, t.lower, t.upper+jsonSuffix)
	case kindVulnIndex, kindVulnPage:
		return vulnUpstreamURL(d, t)
	}
	return nil, errs.E(errs.NotFound, errs.CodeNotFound, "The resource does not exist.")
}

// UpstreamQuery maps a pass-through search to the upstream request (R-NUGET-016): the search
// resource of the service index with the parameters the format cleaned, or for the path
// "v3/autocomplete" its autocomplete resource (R-NUGET-011), or for the path "v2/Search()" a v2
// upstream's Search() (R-NUGET-045). It needs the resolved service index, which the host resolves
// on the road of Query (Q-ARCH-282).
func (remoteAdapter) UpstreamQuery(ctx context.Context, rc formats.RemoteContext, q formats.Query) (*http.Request, error) {
	d, err := discovery(rc)
	if err != nil {
		return nil, err
	}
	if q.Path.Path == v2SearchPath {
		return v2SearchRequest(ctx, rc, d, q.Params)
	}
	u, ok := d.SearchURL(q.Params)
	what := "search"
	if q.Path.Path == FeedSegment+"/"+resAutocomplete {
		u, ok = d.AutocompleteURL(q.Params)
		what = "autocomplete"
	}
	if !ok {
		return nil, errs.E(errs.NotFound, errs.CodeNotFound, "The upstream announces no "+what+" resource.")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	req.Header.Set("Accept", "application/json")
	return req, nil
}

// AcceptResponse lets every 2xx response through: a media type that does not belong (an HTML
// page in place of a document) is refused by the engine's block list before a byte is stored
// (R-REPO-042), and a body that is no document by PrepareFill.
func (remoteAdapter) AcceptResponse(formats.Path, *http.Response) error { return nil }

// ExpectsType declares the media types of NuGet's resources, so that the engine does not block
// them even when the block list grows: a document is JSON, a package an octet stream or a ZIP,
// a .nuspec XML, and a v2 upstream's service document, feed pages and entries XML or Atom.
func (remoteAdapter) ExpectsType(p formats.Path, mediaType string) bool {
	t, err := parseTarget(p)
	if err != nil {
		return false
	}
	if t.kind == kindSymbol {
		// A symbol server answers with the file's bytes (nuget.org's storage as application/octet-stream); any other type
		// meets the engine's block list as it is.
		return strings.EqualFold(mediaType, "application/octet-stream")
	}
	switch strings.ToLower(mediaType) {
	case "application/json":
		return t.kind != kindPackage && t.kind != kindSpec && t.kind != kindV2Page && t.kind != kindV2Entry
	case "application/octet-stream", "application/zip", "application/x-zip-compressed":
		return t.kind == kindPackage
	case "application/xml", "text/xml", "application/octet-stream+xml":
		return t.kind == kindSpec || t.kind == kindDiscovery || v2FeedKind(t.kind)
	case "application/atom+xml":
		return v2FeedKind(t.kind)
	}
	return t.kind == kindSpec && strings.EqualFold(mediaType, "application/octet-stream")
}

// v2FeedKind reports whether a resource of the kind can be a document of a v2 upstream's feed: a page or an entry, or the version list or
// the registration index a virtual repository asks its member for (v2MergedPage).
func v2FeedKind(k docKind) bool {
	return k == kindV2Page || k == kindV2Entry || k == kindVersions || k == kindRegIndex
}

// v2MergedPage maps the documents a virtual repository asks a remote member of a v2 upstream for, the version list under the variant
// [VariantFlat] and the registration index under [VariantRegistration] (virtual.go), to the first page of the ID's feed, which the
// merge reads with the pages it names (virtual_remote.go, R-NUGET-047). Under the variant doc they stay what the remote's own routes
// never ask of a v2 upstream, a 404.
func v2MergedPage(rc formats.RemoteContext, t target, variant string) (target, bool) {
	d, ok := rc.Discovery.(*remote.Discovery)
	if !ok || d == nil || !d.V2 {
		return target{}, false
	}
	if t.kind == kindVersions && variant == VariantFlat || t.kind == kindRegIndex && variant == VariantRegistration {
		return target{kind: kindV2Page, id: t.id}, true
	}
	return target{}, false
}

// fillData is what PrepareFill checked of a document for OnFill: its kind and, for a registration index or page, the ID and the
// deprecation of each version it inlines (R-NUGET-036).
type fillData struct {
	kind docKind
	id   string
	deps map[string]*rows.Deprecation
	// versions are the versions a package's version list names, as its URL form (repositories-and-proxy.md R-REPO-079); of a page of
	// a v2 feed, the versions of the page, which are every version of the ID when complete is set.
	versions []string
	complete bool
}

// PrepareFill checks a fetched metadata document before anything is stored, outside every
// transaction (R-ARCH-019): an upstream document that is not the document its path promises is
// the 502 nuget_invalid_upstream_document with the previous entry kept. It returns the URL-map
// rows of the addresses that are not the ones derived from the service index: the pages a
// registration index does not inline, and the package content addresses of its leaves
// (R-REPO-043).
func (a remoteAdapter) PrepareFill(ctx context.Context, rc formats.RemoteContext, p formats.Path, variant string, body io.ReaderAt, size int64) (formats.Prepared, error) {
	t, err := parseTarget(p)
	if err != nil || !storesVariant(variant) {
		return formats.Prepared{}, errs.E(errs.Internal, errs.CodeInternal, "NuGet fills metadata documents of the variants doc, flat and registration only.", errs.WithCause(err))
	}
	if size > MaxDocumentBytes {
		return formats.Prepared{}, errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge, "The upstream document is larger than the limit of documents held in memory.",
			errs.WithBound(errs.BoundUpstreamDocumentBytes, MaxDocumentBytes, size))
	}
	m := remote.NewMeter(ctx)
	defer m.Release()
	if err := m.Add(size); err != nil {
		return formats.Prepared{}, err
	}
	doc, err := io.ReadAll(io.NewSectionReader(body, 0, size))
	if err != nil {
		return formats.Prepared{}, errs.E(errs.Internal, errs.CodeInternal, "The fetched document cannot be read.", errs.WithCause(err))
	}
	if first, ok := v2MergedPage(rc, t, variant); ok {
		t = first
	}
	data := fillData{kind: t.kind, id: t.id}
	var maps []formats.URLMapping
	switch t.kind {
	case kindDiscovery:
		_, err = remote.ParseDiscovery(doc)
	case kindVersions:
		var vs []string
		if vs, err = remote.VersionListBounded(doc, MaxDocumentBytes, remote.MaxLeaves, m); err == nil {
			data.versions = urlForms(vs)
		}
	case kindRegIndex:
		maps, data.deps, err = a.indexMappings(rc, t, doc, m)
	case kindRegPage:
		maps, data.deps, err = a.pageMappings(rc, t, doc, m)
	case kindVulnIndex:
		maps, err = vulnIndexMappings(doc, m)
	case kindVulnPage:
		_, err = remote.VulnPage(doc, MaxDocumentBytes, m)
	case kindV2Page:
		maps, data.versions, data.complete, err = a.v2PageMappings(rc, t, doc, m)
	case kindV2Entry:
		maps, err = v2EntryMappings(rc, t, doc, m)
	default:
		err = errs.E(errs.Internal, errs.CodeInternal, "NuGet fills metadata documents only.")
	}
	if err != nil {
		return formats.Prepared{}, err
	}
	if err := workmem.Hold(ctx, data.cost()); err != nil {
		return formats.Prepared{}, err
	}
	return formats.Prepared{Data: data, Mappings: maps}, nil
}

// depCost is what the deprecation of a version costs beside its texts: its place in the map and the values it points to.
const depCost = 256

// cost is what the fill's data weighs, which it holds until its commit (Q-ARCH-1566).
func (d fillData) cost() int64 {
	n := workmem.Texts(d.versions)
	for v, dep := range d.deps {
		n += depCost + int64(len(v))
		if dep == nil {
			continue
		}
		n += workmem.Texts(dep.Reasons) + int64(len(dep.Message))
		if a := dep.AlternatePackage; a != nil {
			n += int64(len(a.ID) + len(a.Range))
		}
	}
	return n
}

// indexMappings reads a fetched registration index: the URL-map rows of the pages it does not inline and of the packages its leaves
// name, and the deprecation of each version it inlines.
func (a remoteAdapter) indexMappings(rc formats.RemoteContext, t target, doc []byte, m *workmem.Meter) ([]formats.URLMapping, map[string]*rows.Deprecation, error) {
	idx, err := remote.ParseIndex(doc, MaxDocumentBytes, m)
	if err != nil {
		return nil, nil, err
	}
	d, err := discovery(rc)
	if err != nil {
		return nil, nil, err
	}
	var maps []formats.URLMapping
	var leaves []remote.Leaf
	for _, pg := range idx.Pages {
		if pg.Inline {
			leaves = append(leaves, pg.Leaves...)
			continue
		}
		lo, ok1 := urlForm(pg.Lower)
		hi, ok2 := urlForm(pg.Upper)
		if !ok1 || !ok2 {
			return nil, nil, errs.E(errs.UpstreamFailed, errs.CodeNuGetInvalidUpstreamDocument,
				"A page of the upstream's registration index has bounds that are no versions.")
		}
		want, err := upstreamURL(d, target{kind: kindRegPage, id: t.id, lower: lo, upper: hi})
		if err != nil {
			return nil, nil, err
		}
		got, err := remote.ContentURL(pg.ID)
		if err != nil {
			return nil, nil, errs.E(errs.UpstreamFailed, errs.CodeNuGetInvalidUpstreamDocument,
				"A page of the upstream's registration index names an address that cannot be used: "+err.Error())
		}
		if got.String() != want.String() {
			maps = append(maps, formats.URLMapping{Path: formats.Path{Path: RegistrationPagePath(t.id, lo, hi)}, Upstream: got.String()})
		}
	}
	packages, deps, err := leafFacts(d, t.id, leaves, m)
	return append(packages, maps...), deps, err
}

// pageMappings is indexMappings for a page fetched on its own.
func (a remoteAdapter) pageMappings(rc formats.RemoteContext, t target, doc []byte, m *workmem.Meter) ([]formats.URLMapping, map[string]*rows.Deprecation, error) {
	leaves, err := remote.ParsePage(doc, MaxDocumentBytes, m)
	if err != nil {
		return nil, nil, err
	}
	d, err := discovery(rc)
	if err != nil {
		return nil, nil, err
	}
	return leafFacts(d, t.id, leaves, m)
}

// leafFacts converts the leaves of a fetched document, each once: the URL-map row of its package, where it needs one, and its
// deprecation (versionDeprecation). A leaf that is no version of the ID is skipped.
func leafFacts(d *remote.Discovery, lowerID string, leaves []remote.Leaf, m *workmem.Meter) ([]formats.URLMapping, map[string]*rows.Deprecation, error) {
	var maps []formats.URLMapping
	deps := map[string]*rows.Deprecation{}
	conv := remote.NewConverter(lowerID, m)
	for _, l := range leaves {
		v, ok, err := conv.Convert(l)
		if err != nil {
			return nil, nil, err
		}
		if !ok {
			continue
		}
		if row, differs := packageMapping(d, lowerID, l, v); differs {
			maps = append(maps, row)
		}
		deps[v.Row.LowerVersion] = versionDeprecation(v)
	}
	return maps, deps, nil
}

// packageMapping records the package content address a leaf names where it is not the address
// the package content resource derives (R-NUGET-015: the leaf's packageContent is used when the
// flat container does not serve the version where it should). A leaf that names no usable
// address needs none: the derived address stays.
func packageMapping(d *remote.Discovery, lowerID string, l remote.Leaf, v remote.Version) (formats.URLMapping, bool) {
	if l.PackageContent == "" {
		return formats.URLMapping{}, false
	}
	got, err := remote.ContentURL(l.PackageContent)
	if err != nil {
		return formats.URLMapping{}, false
	}
	want, err := upstreamURL(d, target{kind: kindPackage, id: lowerID, version: v.Row.LowerVersion})
	if err != nil || got.String() == want.String() {
		return formats.URLMapping{}, false
	}
	return formats.URLMapping{Path: formats.Path{Path: NupkgPath(lowerID, v.Row.LowerVersion)}, Upstream: got.String()}, true
}

// OnFill runs in the transaction that upserts the document's cache entry. NuGet keeps no rows
// of a metadata document: the documents are served from the stored bytes. What it does is the
// early eviction of the merged documents of virtual repositories that contain the package
// (R-REPO-020), on which nothing depends for correctness, and the deprecation of each cached
// version a registration document names, written into its row so that the screens show what the
// upstream states (R-NUGET-036); a document older than the stored one changes no row.
func (remoteAdapter) OnFill(ctx context.Context, tx formats.Tx, ev formats.FillEvent) (formats.FillDecision, error) {
	t, err := parseTarget(ev.Path)
	if err != nil {
		return formats.FillByFetchTime, err
	}
	if t.kind == kindDiscovery || t.kind == kindVulnIndex || t.kind == kindVulnPage || t.kind == kindV2Entry {
		return formats.FillByFetchTime, nil // no merged document is made from it
	}
	if data, ok := ev.Prepared.Data.(fillData); ok && len(data.deps) > 0 && (ev.StoredAt.IsZero() || !ev.StoredAt.After(ev.FetchedAt)) {
		st, err := storeOf(ev.Data)
		if err != nil {
			return formats.FillByFetchTime, err
		}
		if err := st.SetRemoteDeprecations(ctx, tx, ev.Repo.ID, data.id, data.deps); err != nil {
			return formats.FillByFetchTime, err
		}
	}
	return formats.FillByFetchTime, ev.Packages.Notify(catalog.MetadataChangedArea, catalog.PackageChanged(ev.Repo.ID, t.id))
}

// Rewrite renders a stored upstream document the way the semver2 hive of the serving
// repository shows it, with the default paging: the registration index and page (inlined
// leaves only), and the version list. The request path renders with the hive and the paging of
// the request (handlers_remote.go), which this is one instance of; the service index is the
// repository's own and does not depend on the upstream's (R-NUGET-015).
func (a remoteAdapter) Rewrite(ctx context.Context, _ formats.RemoteContext, p formats.Path, doc []byte, links formats.LinkBuilder) ([]byte, error) {
	t, err := parseTarget(p)
	if err != nil {
		return nil, err
	}
	feed := registration.Feed(links.Repository() + FeedSegment + "/")
	m := remote.NewMeter(ctx)
	defer m.Release()
	switch t.kind {
	case kindDiscovery:
		return ServiceIndex(string(feed), false), nil
	case kindVulnIndex:
		entries, err := remote.ParseVulnIndex(doc, MaxDocumentBytes, m)
		if err != nil {
			return nil, err
		}
		return renderVulnIndex(string(feed), entries, nil)
	case kindVulnPage:
		return remote.VulnPage(doc, MaxDocumentBytes, m)
	case kindV2Page, kindV2Entry:
		// A document of a v2 upstream's feed names the upstream's addresses and is never served: the version list and the registration
		// are rendered from it (handlers_remote.go).
		return nil, errs.E(errs.NotFound, errs.CodeNotFound, "The resource does not exist.")
	case kindVersions:
		list, err := remote.VersionListBounded(doc, MaxDocumentBytes, remote.MaxLeaves, m)
		if err != nil {
			return nil, err
		}
		return found(renderVersionList(list, nil))
	case kindRegIndex, kindRegPage:
		var leaves []remote.Leaf
		if t.kind == kindRegIndex {
			idx, err := remote.ParseIndex(doc, MaxDocumentBytes, m)
			if err != nil {
				return nil, err
			}
			for _, pg := range idx.Pages {
				leaves = append(leaves, pg.Leaves...)
			}
		} else if leaves, err = remote.ParsePage(doc, MaxDocumentBytes, m); err != nil {
			return nil, err
		}
		vs, err := remote.Merge(leaves, t.id, m)
		if err != nil {
			return nil, err
		}
		return found(renderRegistration(ctx, registrationRender{
			feed: feed, hive: registration.SemVer2, lowerID: t.id, paging: registration.Paging{},
			versions: vs, kind: regKindOf(t.kind), lower: t.lower, upper: t.upper,
		}))
	}
	return nil, errs.E(errs.NotFound, errs.CodeNotFound, "The resource does not exist.")
}

// found turns the answer of a renderer into the result of Rewrite: a document that does not
// exist is the 404 of a missing resource.
func found(body []byte, ok bool, err error) ([]byte, error) {
	if err == nil && !ok {
		err = errs.E(errs.NotFound, errs.CodeNotFound, "The resource does not exist.")
	}
	return body, err
}

func regKindOf(k docKind) registrationKind {
	if k == kindRegPage {
		return kindPage
	}
	return kindIndex
}

// sameID reports whether the ID a package declares is the one asked for: equal once both are
// lower-cased as a client lower-cases an ID into its path (R-NUGET-003, Q-NUGET-84).
func sameID(declared, asked string) bool { return id.SameID(declared, asked) }

// sortedURLForms returns the version strings in URL form, deduplicated and ascending by
// precedence; a string that is no version is left out.
func sortedURLForms(list []string) []string {
	type entry struct {
		v   version.Version
		url string
	}
	seen := map[string]bool{}
	var es []entry
	for _, s := range list {
		v, err := version.Parse(s)
		if err != nil || seen[v.URLForm()] {
			continue
		}
		seen[v.URLForm()] = true
		es = append(es, entry{v, v.URLForm()})
	}
	sort.SliceStable(es, func(i, j int) bool { return version.Compare(es[i].v, es[j].v) < 0 })
	out := make([]string, len(es))
	for i, e := range es {
		out[i] = e.url
	}
	return out
}

// ProbeContent implements [formats.RemoteAdapter]: the content of a version is its .nupkg, which the probe names (R-REPO-065,
// Q-NUGET-124).
func (remoteAdapter) ProbeContent(_ context.Context, _ discover.Upstream, p formats.Probe) ([]discover.Item, error) {
	return formats.ProbeFiles(p), nil
}
