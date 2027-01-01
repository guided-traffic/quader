package composer

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/composer/rows"
	"github.com/guided-traffic/quader/internal/formats/composer/semver"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/upstreamurl"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The remote class (formats/composer.md R-COMPOSER-014 to R-COMPOSER-017, R-COMPOSER-022): a remote reads a Composer 2 repository, the
// upstream URL the one before its packages.json (Q-COMPOSER-17). The remote engine owns the freshness, the collapsing of fetches, the
// negative cache and the circuit; this file is what Composer adds to it.
//
//	GET packages.json            ─▶ the remote's own, rendered, with the upstream's filter lists (root.go, discovery.go)
//	                                the upstream's, a discovery document of the metadata period, stored at upstream/packages.json
//	GET p2/<name>.json, ~dev.json ─▶ a document of the metadata period (600 s) at the upstream's metadata-url
//	                                PrepareFill: the entries read, each archive's address a row of the URL map; OnFill: abandoned
//	                                the handler: the entries rewritten, the held versions appended, rules and grants (handlers_remote.go)
//	GET dist/<name>/<v>/<token>.<t> ─▶ BeforeArtifact: the shasum of the version's entry ─▶ the URL map's address, redirects
//	                                followed, stored once per version
//	                                OnCommit: the version's row with the entry as it came (hooks_remote.go)

// The defaults of a remote's periods (R-COMPOSER-017): a document is fresh for 600 s (Packagist states max-age=900 [V-live]), and an
// absence is remembered 600 s, so that Composer's lookup of every name of a tree in every repository stays cheap.
const (
	remoteMetadataTTL = 600
	remoteNotFoundTTL = 600
)

// MaxDocumentBytes bounds an upstream document the remote holds in memory: Packagist's largest read was laravel/framework's, 1,032,331
// bytes minified. It is the most every class renders (maxDocumentBytes), so a remote reads each document another Quader serves
// (R-COMPOSER-005).
const MaxDocumentBytes = 64 << 20

// remoteFacts are the descriptor rows of the class remote (R-COMPOSER-001, R-COMPOSER-014 to R-COMPOSER-018).
func remoteFacts(d *formats.Descriptor) {
	metadataTTL, notFoundTTL := remoteMetadataTTL, remoteNotFoundTTL
	d.Classes = append(d.Classes, formats.Remote)
	// An archive is answered from the remote engine's answer and never read back from the store, so the remote can pass it through
	// (R-REPO-044, Q-REPO-595).
	d.PassThrough = true
	d.UpstreamPresets = upstreamPresets()
	// The connection test asks the upstream's packages.json, the document that names its metadata-url (R-COMPOSER-018).
	d.ProbePath = FileRoot
	d.DefaultMetadataTTLSeconds, d.DefaultNotFoundTTLSeconds = &metadataTTL, &notFoundTTL
	d.MaxDocumentBytes = MaxDocumentBytes
	// An upstream's shasum is a SHA-1, which require does not take (R-COMPOSER-016, Q-COMPOSER-21, R-REPO-041).
	d.ChecksumRequireUnsupported = true
	// A HEAD of an archive names one version without its bytes; a package's document lists every version and is none (R-COMPOSER-018).
	d.Probes = []formats.ProbeRoute{{Route: routeDist, Method: http.MethodHead, What: "a HEAD of an archive of a package version"}}
	// The upstream catalogue: the lookup by exact name over the package's two documents, the search through packages.json's search
	// (catalogue.go).
	d.Catalogue = formats.CatalogueDeclaration{Lookup: true, Search: true, NoLevels: noLevels}
	d.VersionCanon = versionCanon{} // the normalized version of R-COMPOSER-004 as a person reads it: delivery rules and the catalogue
	// A version is one archive (R-OPS-049).
	d.DownloadUnit = formats.DownloadUnitVersion
	// A fill of a document replaces a stored document without raising a package row, so it signals the early eviction of merged
	// documents itself (R-REPO-020).
	d.NotifyAreas = []string{catalog.MetadataChangedArea}
	d.MarksUnread = true // an archive Quader's reader refuses (remote_fill.go)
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
	_ formats.Discoverer             = remoteAdapter{}
	_ formats.DocumentNamedArtifacts = remoteAdapter{}
	_ formats.VersionLister          = remoteAdapter{}
	_ formats.StoredDeletion         = remoteAdapter{}
)

// documentOf reads the name and the stability of a package's document path.
func documentOf(p formats.Path) (name string, dev, ok bool) {
	if p.Folder {
		return "", false, false
	}
	ps, ok := metadataParts(strings.Split(p.Path, "/"))
	if !ok {
		return "", false, false
	}
	return ps.Get(paramName), ps.Get(paramDev) == "1", true
}

// UpstreamRequest maps a stored path to its upstream request (R-COMPOSER-014): packages.json below the upstream's URL, a package's
// documents at the upstream's metadata-url. An archive's address is the URL map's row its document recorded (NamingDocument): the
// address built here, below the upstream's URL, is never asked, as the engine answers an archive without a row with 404 after it read the
// document.
func (remoteAdapter) UpstreamRequest(ctx context.Context, rc formats.RemoteContext, p formats.Path, _ string) (*http.Request, error) {
	if rc.Upstream == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "composer: the remote has no upstream URL")
	}
	var u *url.URL
	var err error
	if name, dev, ok := documentOf(p); ok {
		root, rerr := rootOf(rc)
		if rerr != nil {
			return nil, rerr
		}
		u, err = root.documentURL(rc.Upstream, name, dev)
	} else {
		switch _, dist := parseDistPath(p.Path); {
		case p.Folder:
			return nil, notUpstreamPath()
		case p.Path == UpstreamDiscoveryPath:
			u, err = upstreamurl.Path(rc.Upstream, FileRoot)
		case dist:
			u, err = upstreamurl.Path(rc.Upstream, p.Path)
		default:
			return nil, notUpstreamPath()
		}
	}
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	return req, nil
}

// notUpstreamPath refuses a path the protocol has no upstream address for.
func notUpstreamPath() error {
	return errs.E(errs.NotFound, errs.CodeNotFound,
		"The upstream of a Composer remote is asked for packages.json, packages' documents and the archives they name only.")
}

// documentTooLarge is the 502 of an upstream document of size bytes, above the bound: nothing is stored, the stored document stays.
func documentTooLarge(size int64) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge,
		"The upstream's document is larger than "+strconv.Itoa(MaxDocumentBytes>>20)+" MiB, the most a Composer remote reads; the document "+
			"it stored before, if any, is served.", errs.WithBound(errs.BoundUpstreamDocumentBytes, MaxDocumentBytes, size))
}

// AcceptResponse refuses a document that announces more than MaxDocumentBytes before a byte is read; one of unknown length is held to the
// bound as it arrives, by the engine's bound of the document.
func (remoteAdapter) AcceptResponse(p formats.Path, resp *http.Response) error {
	if _, _, doc := documentOf(p); (doc || p.Path == UpstreamDiscoveryPath) && resp.StatusCode == http.StatusOK &&
		resp.ContentLength > MaxDocumentBytes {
		return documentTooLarge(resp.ContentLength)
	}
	return nil
}

// ExpectsType declares the protocol's types: a document's JSON, which static hosts serve as text or bytes, and an archive's zip or tar.
func (remoteAdapter) ExpectsType(p formats.Path, mediaType string) bool {
	t := strings.ToLower(strings.TrimSpace(strings.Split(mediaType, ";")[0]))
	if _, _, doc := documentOf(p); doc || p.Path == UpstreamDiscoveryPath {
		switch t {
		case mediaJSON, "text/json", "text/plain", "application/octet-stream", "binary/octet-stream":
			return true
		}
		return false
	}
	a, ok := parseDistPath(p.Path)
	switch {
	case !ok:
		return false
	case t == "application/octet-stream" || t == "binary/octet-stream":
		return true
	case a.typ == distZip:
		return t == mediaZip || t == "application/x-zip-compressed" || t == "application/x-zip"
	}
	return t == "application/x-tar" || t == "application/gzip" || t == "application/x-gzip" || t == "application/x-gtar" ||
		t == "application/x-compressed-tar"
}

// docFill is a document's fill Data: what OnFill records and what ListedVersions names.
type docFill struct {
	name string
	dev  bool
	// versions are the versions the document lists that the remote serves, as written.
	versions []string
	// abandoned is the abandoned member of the newest entry of the tagged versions' document, nil for none (R-COMPOSER-012).
	abandoned json.RawMessage
}

// PrepareFill reads a fetched document before it is stored (R-COMPOSER-014, R-COMPOSER-015): packages.json must be a Composer 2
// repository's (parseRoot), a package's document a list of its versions of which an entry the remote cannot serve is left out and
// counted (readDocument); anything else is 502 upstream_error, and the stored document stays. Each entry's archive address becomes a row
// of the URL map, the only address its archive is fetched from (R-COMPOSER-016). What the reading holds is charged to the replica's
// memory guard before it is built (Q-COMPOSER-56).
func (a remoteAdapter) PrepareFill(ctx context.Context, rc formats.RemoteContext, p formats.Path, _ string, body io.ReaderAt, size int64) (formats.Prepared, error) {
	name, dev, isDoc := documentOf(p)
	if p.Path != UpstreamDiscoveryPath && !isDoc {
		return formats.Prepared{}, errs.E(errs.Internal, errs.CodeInternal, "composer: a remote fills packages.json and packages' documents only")
	}
	if size > MaxDocumentBytes {
		return formats.Prepared{}, documentTooLarge(size)
	}
	mem := newMeter(ctx)
	defer mem.Release()
	if err := mem.Add(size); err != nil {
		return formats.Prepared{}, err
	}
	doc := make([]byte, size)
	if _, err := body.ReadAt(doc, 0); err != nil && err != io.EOF {
		return formats.Prepared{}, err
	}
	if !isDoc {
		if err := mem.Add(2 * size); err != nil {
			return formats.Prepared{}, err
		}
		_, err := parseRoot(doc)
		return formats.Prepared{}, err
	}
	up, err := readDocument(ctx, mem, doc, name, dev, a.f.limits())
	if err != nil {
		return formats.Prepared{}, err
	}
	if rc.Repo != nil {
		a.f.metricsOf(rc.Data).leftOut(rc.Repo.Name.String(), up.left)
	}
	fill := &docFill{name: name, dev: dev, versions: make([]string, 0, len(up.entries))}
	maps := make([]formats.URLMapping, 0, len(up.entries))
	seen := make(map[string]bool, len(up.entries))
	for i, r := range up.entries {
		fill.versions = append(fill.versions, r.version)
		if i == 0 && !dev {
			mark, _ := r.entry.Get("abandoned")
			fill.abandoned = bytes.Clone(mark) // not the document it is a part of
		}
		path := r.path()
		if seen[path] {
			continue
		}
		seen[path] = true
		maps = append(maps, formats.URLMapping{Path: formats.Path{Path: path}, Upstream: r.url})
	}
	if err := workmem.Hold(ctx, workmem.Texts(fill.versions)+int64(len(fill.abandoned))); err != nil {
		return formats.Prepared{}, err
	}
	return formats.Prepared{Mappings: maps, Data: fill}, nil
}

// OnFill records what a package's document says of the package beyond its entries (R-COMPOSER-012): the tagged versions' document
// mirrors its newest entry's abandoned into the package's abandoned mark, which the screens show as the package's deprecation; no event
// is recorded, as no one in Quader changed anything. A document whose bytes changed is announced to the merges of virtual repositories
// (R-REPO-020). A fetch older than the stored document records nothing, as the engine keeps the newer (R-REPO-026).
func (remoteAdapter) OnFill(ctx context.Context, tx formats.Tx, ev formats.FillEvent) (formats.FillDecision, error) {
	fill, ok := ev.Prepared.Data.(*docFill)
	if !ok || ev.StoredAt.After(ev.FetchedAt) {
		return formats.FillByFetchTime, nil
	}
	if !fill.dev {
		st, err := portOf(ev.Data)
		if err != nil {
			return formats.FillByFetchTime, err
		}
		if _, err := st.MirrorAbandoned(ctx, tx, ev.Repo.ID, fill.name, upstreamAbandoned(fill.abandoned)); err != nil {
			return formats.FillByFetchTime, err
		}
	}
	if ev.Packages != nil && ev.Digest != ev.StoredDigest {
		if err := ev.Packages.Notify(catalog.MetadataChangedArea, catalog.PackageChanged(ev.Repo.ID, fill.name)); err != nil {
			return formats.FillByFetchTime, err
		}
	}
	return formats.FillByFetchTime, nil
}

// upstreamAbandoned reads an entry's abandoned member (R-COMPOSER-012): true, or the package to use instead; nil for false, none and anything
// else.
func upstreamAbandoned(raw json.RawMessage) *rows.Abandoned {
	switch {
	case bytes.Equal(raw, []byte("true")):
		return &rows.Abandoned{}
	case len(raw) > 0 && raw[0] == '"':
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return nil
		}
		if s = lowerASCII(strings.TrimSpace(s)); s == "" {
			return &rows.Abandoned{}
		}
		return &rows.Abandoned{Replacement: s}
	}
	return nil
}

// Rewrite renders a stored upstream document for a response as Quader serves it (R-COMPOSER-015): each served entry's dist on Quader,
// source and notification-url dropped, the entries left out that a client could not install through Quader, the document-level
// security-advisories dropped and filter kept. It knows neither the versions the remote stored nor the caller: the document handler
// appends the held versions, states the stored archives' SHA-1 and applies the rules and grants (handlers_remote.go). packages.json and
// any other path are returned as stored; they are never served.
func (a remoteAdapter) Rewrite(ctx context.Context, _ formats.RemoteContext, p formats.Path, doc []byte, links formats.LinkBuilder) ([]byte, error) {
	name, dev, ok := documentOf(p)
	if !ok {
		return doc, nil
	}
	mem := newMeter(ctx)
	defer mem.Release()
	up, err := readDocument(ctx, mem, doc, name, dev, a.f.limits())
	if err != nil {
		return nil, err
	}
	return renderRemote(a.f.text(mem.Add), name, up.entries, up.filter, links.Repository(), nil)
}

// BeforeArtifact announces an archive's shasum (R-COMPOSER-016, Q-COMPOSER-21): a stored archive its stored SHA-256; any other the
// upstream's SHA-1 where its entry gave one, which the engine checks under the remote's checksum policy, and nothing for an empty one. The
// entry is read from the archive's document, which is filled first under its period when it is not stored. An archive the document does
// not name is 404 before any request for it. The cache view never contacts the upstream.
func (a remoteAdapter) BeforeArtifact(ctx context.Context, h formats.Host, rq *formats.Request, p formats.Path) (formats.Digests, error) {
	d, _, err := a.BeforeArtifactWith(ctx, h, rq, p, formats.ServeFacts{})
	return d, err
}

// BeforeArtifactWith implements [formats.FactsGate]: of an archive that is not stored and whose address holds a hash in the version's place
// the facts name the version of its entry, by which the delivery rules decide the archive before its fetch (R-COMPOSER-027).
func (a remoteAdapter) BeforeArtifactWith(ctx context.Context, h formats.Host, rq *formats.Request, p formats.Path, have formats.ServeFacts) (formats.Digests, formats.ServeFacts, error) {
	addr, ok := parseDistPath(p.Path)
	if !ok || rq.CacheView {
		return formats.Digests{}, have, nil
	}
	if it, found, err := h.Remote().Cached(ctx, rq, p); err != nil {
		return formats.Digests{}, have, err
	} else if found {
		return formats.Digests{SHA256: it.Digests.SHA256}, have, nil
	}
	doc, err := h.Remote().Metadata(ctx, rq, formats.Path{Path: documentPath(addr.name, addr.dev)}, "")
	if err != nil {
		return formats.Digests{}, have, err
	}
	if doc.Status.Negative {
		return formats.Digests{}, have, notFound("package " + addr.name)
	}
	b, err := doc.Bytes(ctx)
	if err != nil {
		return formats.Digests{}, have, err
	}
	mem := newMeter(ctx)
	defer mem.Release()
	up, err := readDocument(ctx, mem, b, addr.name, addr.dev, a.f.limits())
	if err != nil {
		return formats.Digests{}, have, err
	}
	e, ok := up.archive(addr)
	if !ok {
		return formats.Digests{}, have, notFound("archive " + p.Path)
	}
	if a.f.Classify(p).VersionInRow {
		have.RowVersion = e.version
	}
	if e.shasum == "" {
		return formats.Digests{}, have, nil
	}
	sum, _ := hex.DecodeString(e.shasum) // sha1Hex kept 40 hexadecimal digits
	return formats.Digests{SHA1: sum}, have, nil
}

// archive finds the entry of the version an archive's address names (Q-COMPOSER-55): its token, its type and its version's segment. Two
// versions of one upstream archive (two tags on one commit) are two addresses, so no entry is chosen by its place in the document.
func (d *upstreamDocument) archive(a distAddr) (remoteEntry, bool) {
	for _, e := range d.entries {
		if e.token == a.token && e.typ == a.typ && versionSegment(e.version) == a.version {
			return e, true
		}
	}
	return remoteEntry{}, false
}

// NamingDocument implements [formats.DocumentNamedArtifacts]: every archive lives at the address its document names (Q-COMPOSER-20), the
// document of the tagged versions or, for an archive below ~dev, of the dev versions (Q-COMPOSER-36).
func (remoteAdapter) NamingDocument(p formats.Path) (formats.Path, bool) {
	a, ok := parseDistPath(p.Path)
	if !ok || p.Folder {
		return formats.Path{}, false
	}
	return formats.Path{Path: documentPath(a.name, a.dev)}, true
}

// ProbeContent implements [formats.RemoteAdapter]: a version is its one archive (R-REPO-065).
func (remoteAdapter) ProbeContent(_ context.Context, _ discover.Upstream, p formats.Probe) ([]discover.Item, error) {
	return formats.ProbeFiles(p), nil
}

// ListedVersions implements [formats.VersionLister] (repositories-and-proxy.md R-REPO-079): a package's document names the versions of
// its stability the upstream offers and the remote serves, and speaks for no version of the other; packages.json names none.
func (remoteAdapter) ListedVersions(_ formats.Path, _ string, data any) (formats.VersionListing, bool) {
	fill, ok := data.(*docFill)
	if !ok {
		return formats.VersionListing{}, false
	}
	dev := fill.dev
	return formats.VersionListing{Packages: []formats.ListedPackage{{
		Name: fill.name, Versions: fill.versions,
		Covers: func(v string) bool { return (semver.ParseStability(v) == semver.Dev) == dev },
	}}}, true
}

// DeletedVersions implements [formats.VersionLister]: the upstream's 404 of a document the remote never stored says nothing of a version
// it holds; a stored document's 404 is DeletedStoredVersions'.
func (remoteAdapter) DeletedVersions(formats.Path, string) (string, string, bool) {
	return "", "", false
}

// DeletedStoredVersions implements [formats.StoredDeletion] (R-COMPOSER-017): the 404 of a package's tagged document the remote had
// stored is the package's deletion, as Packagist answers a removed package; the 404 of the dev versions' document is an empty list.
func (remoteAdapter) DeletedStoredVersions(p formats.Path, _ string) (string, string, bool) {
	name, dev, ok := documentOf(p)
	if !ok || dev {
		return "", "", false
	}
	return name, "", true
}

// versionCanon is the format's version canon (remote-curation.md R-CUR-006): a version normalized by Composer's rule (R-COMPOSER-004),
// the identity of a version within its package, in the form a person reads (semver.Display, Q-COMPOSER-41): 1.2.0 and v1.2.0 are 1.2.0,
// 2.x-dev stays 2.x-dev. The display form is one to one with the normalized form, so the canon folds exactly what Composer folds; anything
// else is no version.
type versionCanon struct{}

// Canonical implements [catalog.VersionCanon].
func (versionCanon) Canonical(v string) (string, bool) {
	n, err := semver.Normalize(strings.TrimSpace(v))
	if err != nil || n == "" {
		return "", false
	}
	return semver.Display(n), true
}
