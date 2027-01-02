package pub

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/pub/names"
	"github.com/guided-traffic/quader/internal/formats/pub/pubver"
	"github.com/guided-traffic/quader/internal/formats/pub/rows"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/upstreamurl"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The remote class (formats/pub.md R-PUB-014 to R-PUB-016): a remote reads a hosted pub repository below its upstream URL. The remote
// engine owns the freshness, the collapsing of fetches, the negative cache and the circuit; this file is what pub adds to it.
//
//	GET api/packages/<name>                  ─▶ a document of the metadata period (120 s), asked with the API's Accept; an absence
//	                                            remembered 600 s. PrepareFill: the listing read, each version's archive_url a row of
//	                                            the URL map; OnFill: the upstream's retraction and discontinuation mirrored into the
//	                                            remote's rows. The handler: the listing rewritten, the held versions appended (held.go)
//	GET packages/<name>/versions/<v>.tar.gz  ─▶ BeforeArtifact: the listing's archive_sha256 ─▶ the URL map's address, checked whatever
//	                                            the checksum policy, stored once ─▶ InspectFill, OnCommit: the version's row (fill.go)
//	GET api/packages/<name>/versions/<v>     ─▶ the version's object of the remote's listing, never asked of the upstream

// The defaults of a remote's periods (Q-PUB-18): a listing is fresh for 120 s, pub.dev's own max-age [V-live], and an absence is
// remembered 600 s, so that a resolution's lookup of every name of a tree in every repository stays cheap.
const (
	remoteMetadataTTL = 120
	remoteNotFoundTTL = 600
)

// MaxDocumentBytes bounds an upstream listing the remote holds in memory (R-PUB-001): http's listing of 131 versions is 75 KB [V-live].
const MaxDocumentBytes = 16 << 20

// remoteFacts are the descriptor rows of the class remote (R-PUB-001, R-PUB-014 to R-PUB-017).
func remoteFacts(d *formats.Descriptor) {
	metadataTTL, notFoundTTL := remoteMetadataTTL, remoteNotFoundTTL
	d.Classes = append(d.Classes, formats.Remote)
	// An archive is answered from the remote engine's answer and never read back from the store, so the remote can pass it through
	// (R-REPO-044, Q-REPO-595).
	d.PassThrough = true
	d.UpstreamPresets = upstreamPresets()
	// The connection test reads the listing of meta, which every mirror and proxy of pub.dev holds (Q-PUB-22, probe_hint.go).
	d.ProbePath = probePath
	d.DefaultMetadataTTLSeconds, d.DefaultNotFoundTTLSeconds = &metadataTTL, &notFoundTTL
	d.MaxDocumentBytes = MaxDocumentBytes
	// dart pub checks every archive against the listing's archive_sha256, so the remote does too, whatever its policy (Q-PUB-19).
	d.ChecksumAlwaysVerified, d.VerifyAnnouncedDigests = true, true
	// A HEAD of an archive names one version without its bytes; a listing lists every version and is none (R-PUB-017).
	d.Probes = []formats.ProbeRoute{{Route: routeArchive, Method: http.MethodHead, What: "a HEAD of a version's archive"}}
	// The upstream catalogue: the lookup by exact name over the package's listing, the search through the upstream's api/search
	// (catalogue.go).
	d.Catalogue = formats.CatalogueDeclaration{Lookup: true, Search: true, NoLevels: noLevels}
	d.VersionCanon = versionCanon{} // the canonical form (R-PUB-003): delivery rules and the catalogue
	// A version is one archive (R-OPS-049).
	d.DownloadUnit = formats.DownloadUnitVersion
	// A fill of a listing replaces a stored document without raising a package row, so it signals the early eviction of merged documents
	// itself (R-REPO-020).
	d.NotifyAreas = []string{catalog.MetadataChangedArea}
}

// Remote returns the format's remote adapter.
func (f *Format) Remote() formats.RemoteAdapter { return remoteAdapter{f: f} }

// remoteAdapter is the format's [formats.RemoteAdapter].
type remoteAdapter struct {
	formats.RemoteBase
	f *Format
}

var (
	_ formats.RemoteAdapter          = remoteAdapter{}
	_ formats.DocumentNamedArtifacts = remoteAdapter{}
	_ formats.FillInspector          = remoteAdapter{}
	_ formats.VersionLister          = remoteAdapter{}
)

// listingOf reads the name of a listing's path, api/packages/<name>.
func listingOf(p formats.Path) (string, bool) {
	if p.Folder {
		return "", false
	}
	name, tail, ok := apiPath(strings.Split(p.Path, "/"))
	if !ok || len(tail) != 0 {
		return "", false
	}
	return name, true
}

// UpstreamRequest maps a stored path to its upstream request (R-PUB-014): a listing below the upstream's URL with the API's Accept. An
// archive's address is the URL map's row its listing recorded (NamingDocument): the address built here, below the upstream's URL, is
// never asked, as the engine answers an archive without a row with 404 after it read the listing.
func (remoteAdapter) UpstreamRequest(ctx context.Context, rc formats.RemoteContext, p formats.Path, _ string) (*http.Request, error) {
	if rc.Upstream == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "pub: the remote has no upstream URL")
	}
	target, accept := "", ""
	if name, ok := listingOf(p); ok {
		target, accept = listingPath(name), mediaAPI
	} else if _, _, ok := parseArchivePath(p.Path); ok && !p.Folder {
		target = p.Path
	} else {
		return nil, notUpstreamPath()
	}
	u, err := upstreamurl.Path(rc.Upstream, target)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	return req, nil
}

// notUpstreamPath refuses a path the protocol has no upstream address for.
func notUpstreamPath() error {
	return errs.E(errs.NotFound, errs.CodeNotFound, "The upstream of a pub remote is asked for packages' listings and the archives they name only.")
}

// documentTooLarge is the 502 of an upstream listing of size bytes, above the bound: nothing is stored, the stored listing stays.
func documentTooLarge(size int64) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge,
		"The upstream's listing is larger than "+strconv.Itoa(MaxDocumentBytes>>20)+" MiB, the most a pub remote reads; the listing it "+
			"stored before, if any, is served.", errs.WithBound(errs.BoundUpstreamDocumentBytes, MaxDocumentBytes, size))
}

// AcceptResponse refuses a listing that announces more than MaxDocumentBytes before a byte is read; one of unknown length is held to the
// bound as it arrives, by the engine's bound of the document.
func (remoteAdapter) AcceptResponse(p formats.Path, resp *http.Response) error {
	if _, ok := listingOf(p); ok && resp.StatusCode == http.StatusOK && resp.ContentLength > MaxDocumentBytes {
		return documentTooLarge(resp.ContentLength)
	}
	return nil
}

// ExpectsType declares the protocol's types: a listing's JSON, which a static host serves as JSON, text or bytes, and an archive's
// gzipped tar.
func (remoteAdapter) ExpectsType(p formats.Path, mediaType string) bool {
	t := strings.ToLower(strings.TrimSpace(strings.Split(mediaType, ";")[0]))
	if _, ok := listingOf(p); ok {
		switch t {
		case mediaAPI, "application/json", "text/json", "text/plain", "application/octet-stream", "binary/octet-stream":
			return true
		}
		return false
	}
	if _, _, ok := parseArchivePath(p.Path); !ok {
		return false
	}
	switch t {
	case "application/octet-stream", "binary/octet-stream", "application/gzip", "application/x-gzip", "application/x-tar",
		"application/x-gtar", "application/x-compressed-tar":
		return true
	}
	return false
}

// listingFill is a listing's fill Data: what OnFill mirrors and what ListedVersions names.
type listingFill struct {
	name   string
	listed rows.Listed
}

// PrepareFill reads a fetched listing before it is stored (R-PUB-014, R-PUB-015): it must be the listing of the package asked
// (readUpstreamListing), else 502 upstream_error and the stored listing stays. Each version's archive_url becomes a row of the URL map, the
// only address its archive is fetched from (Q-PUB-17). The document and what is read of it are charged to the replica's memory guard.
func (remoteAdapter) PrepareFill(ctx context.Context, _ formats.RemoteContext, p formats.Path, _ string, body io.ReaderAt, size int64) (formats.Prepared, error) {
	name, ok := listingOf(p)
	if !ok {
		return formats.Prepared{}, errs.E(errs.Internal, errs.CodeInternal, "pub: a remote fills packages' listings only")
	}
	if size > MaxDocumentBytes {
		return formats.Prepared{}, documentTooLarge(size)
	}
	m := readMeter(ctx)
	defer m.Release()
	if err := m.Add(size); err != nil {
		return formats.Prepared{}, err
	}
	doc := make([]byte, size)
	if _, err := body.ReadAt(doc, 0); err != nil && err != io.EOF {
		return formats.Prepared{}, err
	}
	up, err := readUpstreamListing(m, doc, name)
	if err != nil {
		return formats.Prepared{}, err
	}
	maps := make([]formats.URLMapping, 0, len(up.entries))
	for _, e := range up.entries {
		maps = append(maps, formats.URLMapping{Path: formats.Path{Path: archivePath(name, e.version)}, Upstream: e.url})
	}
	fill := &listingFill{name: name, listed: up.listed()}
	if err := workmem.Hold(ctx, workmem.Texts(fill.listed.Versions)+workmem.Texts(fill.listed.Retracted)); err != nil {
		return formats.Prepared{}, err
	}
	return formats.Prepared{Mappings: maps, Data: fill}, nil
}

// OnFill mirrors what a listing says of the versions the remote holds (R-PUB-015): the upstream's retraction of each version it names and
// the package's discontinuation, into the rows a remote's archive fill wrote, which the held versions and the screens read; no event is
// recorded, as no one in Quader changed anything. A listing whose bytes changed is announced to the merges of virtual repositories
// (R-REPO-020). A fetch older than the stored listing records nothing, as the engine keeps the newer (R-REPO-026).
func (remoteAdapter) OnFill(ctx context.Context, tx formats.Tx, ev formats.FillEvent) (formats.FillDecision, error) {
	fill, ok := ev.Prepared.Data.(*listingFill)
	if !ok || ev.StoredAt.After(ev.FetchedAt) {
		return formats.FillByFetchTime, nil
	}
	st, err := portOf(ev.Data)
	if err != nil {
		return formats.FillByFetchTime, err
	}
	if err := st.MirrorListing(ctx, tx, ev.Repo.ID, names.Fold(fill.name), fill.name, fill.listed); err != nil {
		return formats.FillByFetchTime, err
	}
	if ev.Packages != nil && ev.Digest != ev.StoredDigest {
		if err := ev.Packages.Notify(catalog.MetadataChangedArea, catalog.PackageChanged(ev.Repo.ID, fill.name)); err != nil {
			return formats.FillByFetchTime, err
		}
	}
	return formats.FillByFetchTime, nil
}

// Rewrite renders a stored upstream listing as Quader serves it (R-PUB-015): archive_url on Quader, latest computed over what is served,
// advisoriesUpdated dropped, every member the specification does not name left out. It knows neither the versions the remote stored nor
// the caller: the listing's handler appends the held versions, states the stored archives' SHA-256 and keeps what the caller reads
// (held.go). Any other path is returned as stored.
func (remoteAdapter) Rewrite(ctx context.Context, _ formats.RemoteContext, p formats.Path, doc []byte, links formats.LinkBuilder) ([]byte, error) {
	name, ok := listingOf(p)
	if !ok {
		return doc, nil
	}
	m := readMeter(ctx)
	defer m.Release()
	up, err := readUpstreamListing(m, doc, name)
	if err != nil {
		return nil, err
	}
	kept := make(map[string]bool, len(up.entries))
	for _, e := range up.entries {
		kept[e.version] = true
	}
	l := rewriteListing(name, up, rows.Package{}, nil, kept, func(v string) string { return links.Path(archivePath(name, v)) })
	if len(l.Versions) == 0 {
		return nil, notFound("package " + name)
	}
	return renderListing(l)
}

// BeforeArtifact announces an archive's SHA-256 (R-PUB-016, Q-PUB-19): a stored archive its stored SHA-256; any other the
// archive_sha256 of its version in the package's listing, which the engine checks whatever the checksum policy, and nothing where the
// listing names none. The listing is filled first under its period when it is not stored. An archive the listing does not name is 404
// before any request for it. The cache view never contacts the upstream.
func (remoteAdapter) BeforeArtifact(ctx context.Context, h formats.Host, rq *formats.Request, p formats.Path) (formats.Digests, error) {
	name, v, ok := parseArchivePath(p.Path)
	if !ok || p.Folder || rq.CacheView {
		return formats.Digests{}, nil
	}
	if it, found, err := h.Remote().Cached(ctx, rq, p); err != nil {
		return formats.Digests{}, err
	} else if found {
		return formats.Digests{SHA256: it.Digests.SHA256}, nil
	}
	e, err := listedEntry(ctx, h, rq, name, v)
	if err != nil || !e.hasSHA {
		return formats.Digests{}, err
	}
	return formats.Digests{SHA256: e.sha256[:]}, nil
}

// listedEntry reads the object of a version in the package's listing through the engine: 404 where the upstream has no listing of the
// package or the listing does not name the version.
func listedEntry(ctx context.Context, h formats.Host, rq *formats.Request, name, version string) (upstreamEntry, error) {
	doc, err := h.Remote().Metadata(ctx, rq, formats.Path{Path: listingPath(name)}, "")
	if err != nil {
		return upstreamEntry{}, err
	}
	if doc.Status.Negative {
		return upstreamEntry{}, notFound("package " + name)
	}
	b, err := doc.Bytes(ctx)
	if err != nil {
		return upstreamEntry{}, err
	}
	m := readMeter(ctx)
	defer m.Release()
	up, err := readUpstreamListing(m, b, name)
	if err != nil {
		return upstreamEntry{}, err
	}
	e, ok := up.entry(version)
	if !ok {
		return upstreamEntry{}, notFound("version " + version + " of " + name)
	}
	return e, nil
}

// NamingDocument implements [formats.DocumentNamedArtifacts]: every archive lives at the address its package's listing names
// (Q-PUB-17).
func (remoteAdapter) NamingDocument(p formats.Path) (formats.Path, bool) {
	name, _, ok := parseArchivePath(p.Path)
	if !ok || p.Folder {
		return formats.Path{}, false
	}
	return formats.Path{Path: listingPath(name)}, true
}

// ProbeContent implements [formats.RemoteAdapter]: a version is its one archive (R-REPO-065).
func (remoteAdapter) ProbeContent(_ context.Context, _ discover.Upstream, p formats.Probe) ([]discover.Item, error) {
	return formats.ProbeFiles(p), nil
}

// ListedVersions implements [formats.VersionLister] (repositories-and-proxy.md R-REPO-079): a package's listing names every version the
// upstream offers that the remote can serve; an object Quader cannot read names none.
func (remoteAdapter) ListedVersions(_ formats.Path, _ string, data any) (formats.VersionListing, bool) {
	fill, ok := data.(*listingFill)
	if !ok {
		return formats.VersionListing{}, false
	}
	return formats.VersionListing{Packages: []formats.ListedPackage{{Name: fill.name, Versions: fill.listed.Versions}}}, true
}

// DeletedVersions implements [formats.VersionLister]: the upstream's 404 of a package's listing is the package's deletion, as pub.dev
// answers an unknown package [V-live].
func (remoteAdapter) DeletedVersions(p formats.Path, _ string) (string, string, bool) {
	name, ok := listingOf(p)
	return name, "", ok
}

// versionCanon is the format's version canon (remote-curation.md R-CUR-006): pub's canonical form (R-PUB-003), so that a rule, a request
// and a question typed 0.0.01 are the version a listing names 0.0.1 (Q-PUB-2380); anything pub does not read is no version.
type versionCanon struct{}

// Canonical implements [catalog.VersionCanon].
func (versionCanon) Canonical(v string) (string, bool) {
	p, err := pubver.Parse(strings.TrimSpace(v))
	if err != nil {
		return "", false
	}
	return p.Canonical(), true
}
