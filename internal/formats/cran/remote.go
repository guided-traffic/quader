package cran

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/version"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/upstreamurl"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The remote class (formats/cran.md R-CRAN-015 to R-CRAN-018). The remote engine owns the request path, the freshness, the collapsing
// of fetches, the negative cache and the circuit (repositories-and-proxy.md R-REPO-025 to R-REPO-031); this file is what CRAN adds to it.
// The upstream is a repository root R names in repos (Q-CRAN-2); its indexes and archive.rds are stored as they came, its package files
// as items:
//
//	GET <dir>/PACKAGES[.gz|.rds]            ─▶ the upstream's <dir>/PACKAGES.gz, else <dir>/PACKAGES (fresh 600 s), re-rendered with the
//	                                           names the remote holds that it no longer lists (served.go, Q-CRAN-19)
//	GET src/contrib/Meta/archive.rds        ─▶ the upstream's archive.rds read by the strict reader, joined with the stored versions
//	GET <dir>/<file>                        ─▶ an item at <dir>/<file>, fetched from where the index's entry puts it, held to the
//	GET src/contrib/Archive/<pkg>/<file>       entry's SHA256, else its MD5sum (Q-CRAN-20); a file no entry lists from Archive/ where
//	GET src/contrib/<path>/<file>              archive.rds lists it, else from the path asked, unchecked (Q-CRAN-65)
//
// A file is stored once, at <dir>/<file>, whichever of its addresses was asked (Q-CRAN-65). Where its upstream address and its checks come
// from the stored documents, the gate (BeforeArtifact) reads them and hands them to the fetch it lets through (pendingFetches), so that
// the format's UpstreamRequest and InspectFill read what the gate read.

// The periods of a remote (Q-CRAN-22): an index and archive.rds are fresh for 600 s, an absence is remembered 600 s.
const (
	remoteMetadataTTL = 600
	remoteNotFoundTTL = 600
)

// remoteFacts are the descriptor's rows of the class remote (R-CRAN-001, R-CRAN-015 to R-CRAN-017).
func remoteFacts(d *formats.Descriptor) {
	metadataTTL, notFoundTTL := remoteMetadataTTL, remoteNotFoundTTL
	d.Classes = append(d.Classes, formats.Remote)
	// A package file is answered from the remote engine's answer and never read back from the store, so the remote can pass it through
	// (R-REPO-044, Q-REPO-595).
	d.PassThrough = true
	// The upstream test reads the source index every repository root has, PACKAGES where PACKAGES.gz is missing (Q-CRAN-24, Q-CRAN-76),
	// and then, in the format's own stages, the whole index and one package file (probe_hint.go).
	d.ProbePath, d.ProbeFallbackPath = dirSources+"/"+FilePackagesGz, dirSources+"/"+FilePackages
	d.DefaultMetadataTTLSeconds, d.DefaultNotFoundTTLSeconds = &metadataTTL, &notFoundTTL
	// An entry's SHA256, else its MD5sum binds its file whatever the checksum policy (Q-CRAN-20); CRAN and Bioconductor announce an MD5
	// alone, so require, which wants a SHA-256, could only ever refuse their files (R-REPO-041).
	d.ChecksumAlwaysVerified, d.VerifyAnnouncedDigests, d.ChecksumRequireUnsupported = true, true, true
	d.MaxDocumentBytes = MaxDocumentBytes
	// A HEAD of a package file names that file (R-REPO-065): a version is a source package and a binary per directory, of which a
	// client installs one.
	d.Probes = []formats.ProbeRoute{{Route: routeFileGet, Method: http.MethodHead, What: "a HEAD of a package file", File: true}}
	d.DownloadUnit = formats.DownloadUnitVersion // a package file is one download
	// The upstream catalogue: the search over the names of the source index, the lookup by exact name, no levels (Q-CRAN-25,
	// catalogue.go).
	d.Catalogue = formats.CatalogueDeclaration{Lookup: true, Search: true, NoLevels: noLevels}
	d.VersionCanon = versionCanon{} // the version as written, ordered by R's package_version (R-CRAN-003)
	d.UpstreamPresets = upstreamPresets()
}

// versionCanon is the format's version canon (remote-curation.md R-CUR-006): a version is its text as written, which R's order reads.
type versionCanon struct{}

// Canonical implements [catalog.VersionCanon].
func (versionCanon) Canonical(v string) (string, bool) {
	v = strings.TrimSpace(v)
	if _, err := version.Parse(v); err != nil {
		return "", false
	}
	return v, true
}

// Remote returns the format's remote adapter.
func (f *Format) Remote() formats.RemoteAdapter { return remoteAdapter{f: f} }

// remoteAdapter embeds the defaults of the contract: CRAN passes no query through to an upstream.
type remoteAdapter struct {
	formats.RemoteBase
	f *Format
}

var (
	_ formats.RemoteAdapter = remoteAdapter{}
	_ formats.FillInspector = remoteAdapter{}
	_ formats.FillStreamer  = remoteAdapter{}
	_ formats.VersionLister = remoteAdapter{}
)

// fetch is what the gate read of a file a remote fetches: where its upstream keeps it, below the upstream's root.
type fetch struct{ rel string }

// pendingFetches hands what the gate read of the stored documents (BeforeArtifact) to the fetch it lets through: the engine calls the gate
// and then, on the same replica, UpstreamRequest and InspectFill of that fetch, for a client's request and a background fill alike, and
// only the gate is given the request. An entry is keyed by the repository and the path and kept pendingTTL, the longest a fetch of one
// file may take; at most maxPending are kept, a few megabytes.
type pendingFetches struct {
	mu sync.Mutex
	m  map[pendingKey]pendingEntry
}

type pendingKey struct{ repo, path string }

type pendingEntry struct {
	f  fetch
	at time.Time
}

const (
	pendingTTL = time.Hour
	maxPending = 10_000
)

func (p *pendingFetches) put(repo, path string, f fetch) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.m == nil {
		p.m = map[pendingKey]pendingEntry{}
	}
	if len(p.m) >= maxPending {
		now := time.Now()
		for k, e := range p.m {
			if now.Sub(e.at) > pendingTTL || len(p.m) >= maxPending {
				delete(p.m, k)
			}
		}
	}
	p.m[pendingKey{repo, path}] = pendingEntry{f: f, at: time.Now()}
}

func (p *pendingFetches) get(repo, path string) (fetch, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	e, ok := p.m[pendingKey{repo, path}]
	if !ok || time.Since(e.at) > pendingTTL {
		return fetch{}, false
	}
	return e.f, true
}

// UpstreamRequest maps a stored path to its upstream request (R-CRAN-015): a document at the same path below the upstream's root, a file
// where the gate found it (its entry's Path, Archive/), else at the same path.
func (a remoteAdapter) UpstreamRequest(ctx context.Context, rc formats.RemoteContext, p formats.Path, _ string) (*http.Request, error) {
	if rc.Upstream == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "cran: the remote has no upstream URL")
	}
	rel := p.Path
	if l, ok := parsePath(p.Path); !ok {
		return nil, errs.E(errs.NotFound, errs.CodeNotFound, "The upstream of a CRAN remote is asked for the paths of a repository root only.")
	} else if l.kind == kindFile && rc.Repo != nil {
		if f, found := a.f.pending.get(rc.Repo.ID, p.Path); found && f.rel != "" {
			rel = f.rel
		}
	}
	u, err := upstreamurl.Path(rc.Upstream, rel)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	return req, nil
}

// AcceptResponse refuses a document that announces more than MaxDocumentBytes before a byte is read; one of unknown length is held to the
// bound as it arrives, by the engine's bound of the document.
func (remoteAdapter) AcceptResponse(p formats.Path, resp *http.Response) error {
	if resp.StatusCode != http.StatusOK || resp.ContentLength <= MaxDocumentBytes {
		return nil
	}
	if l, ok := parsePath(p.Path); ok && (l.kind == kindIndex || l.kind == kindArchiveIndex) {
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge, "The upstream's "+l.path()+" is larger than 64 MiB, the most "+
			"a CRAN remote reads; the copy it stored before, if any, is served.",
			errs.WithBound(errs.BoundCRANDocumentBytes, MaxDocumentBytes, resp.ContentLength))
	}
	return nil
}

// ExpectsType declares the types an upstream serves a repository's files with: R names none, reads every file by its extension, and a
// web server's guess for .gz, .tgz, .zip and .rds varies. No HTML page is any of them.
func (remoteAdapter) ExpectsType(_ formats.Path, mediaType string) bool {
	t := strings.ToLower(strings.TrimSpace(mediaType))
	return t != "text/html" && t != "application/xhtml+xml"
}

// PrepareFill reads a fetched document before anything is stored (R-CRAN-015, R-CRAN-018), charged as every read of it: an index R would
// not read and an archive.rds the strict reader does not take are 502, and the stored copy stays. What the source index lists travels to
// ListedVersions.
func (remoteAdapter) PrepareFill(ctx context.Context, _ formats.RemoteContext, p formats.Path, _ string, body io.ReaderAt, size int64) (formats.Prepared, error) {
	l, ok := parsePath(p.Path)
	switch {
	case !ok:
	case l.kind == kindArchiveIndex:
		_, err := readUpstreamArchive(ctx, io.NewSectionReader(body, 0, size))
		return formats.Prepared{}, err
	case l.kind == kindIndex && l.file != FilePackagesRDS:
		x, err := readUpstreamIndex(ctx, io.NewSectionReader(body, 0, size), l.file == FilePackagesGz, l.dir)
		if err != nil {
			return formats.Prepared{}, err
		}
		l := listingOf(x)
		if err := workmem.Hold(ctx, l.cost()); err != nil {
			return formats.Prepared{}, err
		}
		return formats.Prepared{Data: l}, nil
	}
	return formats.Prepared{}, errs.E(errs.Internal, errs.CodeInternal, "cran: a remote stores the indexes and archive.rds as documents only")
}

// OnFill records nothing: a remote's documents are served from their stored copies, and no row is parsed from them.
func (remoteAdapter) OnFill(context.Context, formats.Tx, formats.FillEvent) (formats.FillDecision, error) {
	return formats.FillByFetchTime, nil
}

// Rewrite renders a stored index for one response as served.go serves it, for a caller who reads every name and under no rule: every entry
// re-rendered, the entries that leave the root dropped, a Path with a query removed (Q-CRAN-19). archive.rds and every other document
// are not served as stored (served.go renders them), so they pass unchanged.
func (a remoteAdapter) Rewrite(ctx context.Context, _ formats.RemoteContext, p formats.Path, doc []byte, _ formats.LinkBuilder) ([]byte, error) {
	l, ok := parsePath(p.Path)
	if !ok || l.kind != kindIndex || l.file == FilePackagesRDS {
		return doc, nil
	}
	x, err := readUpstreamIndex(ctx, bytes.NewReader(doc), l.file == FilePackagesGz, l.dir)
	if err != nil {
		return nil, err
	}
	return servedForm(ctx, x, nil, l.file)
}

// BeforeArtifact is the road every package file of a remote takes (R-CRAN-017, Q-CRAN-65): a stored one is served as it is, with the
// digest of its item and no request to the upstream. Otherwise the stored index of its directory names where it lies and what it is held
// to: its entry's SHA256, else its MD5sum. A source file no entry lists is fetched from Archive/<pkg>/ where the stored archive.rds lists
// it or where the client asked it there, else from the path the client asked; either is stored unchecked (H-4559). What the gate read is
// handed to the fetch (pendingFetches). The engine decides the delivery rules before it asks the gate (R-CUR-003). The cache view never
// contacts the upstream and announces nothing.
func (a remoteAdapter) BeforeArtifact(ctx context.Context, h formats.Host, rq *formats.Request, p formats.Path) (formats.Digests, error) {
	l, ok := parsePath(p.Path)
	if !ok || l.kind != kindFile || rq.CacheView {
		return formats.Digests{}, nil
	}
	if it, found, err := h.Remote().Cached(ctx, rq, p); err != nil {
		return formats.Digests{}, err
	} else if found {
		return formats.Digests{SHA256: it.Digests.SHA256}, nil
	}
	// The stored documents are read through the host the engine hands the gate.
	hrq := *rq
	hrq.Host = h
	f, d, err := a.f.fetchFor(ctx, &hrq, l)
	if err != nil {
		return formats.Digests{}, err
	}
	a.f.pending.put(rq.Repo.ID, p.Path, f)
	return d, nil
}

// fetchFor reads where a file lies upstream and what it is held to (R-CRAN-017, Q-CRAN-65).
func (f *Format) fetchFor(ctx context.Context, rq *formats.Request, l location) (fetch, formats.Digests, error) {
	x, _, err := f.upstreamIndexOf(ctx, rq, l.dir)
	if err != nil {
		return fetch{}, formats.Digests{}, err
	}
	if e, ok := x.lookup(l.file); ok {
		switch {
		case e.sha256 != nil:
			return fetch{rel: e.rel}, formats.Digests{SHA256: e.sha256}, nil
		case e.md5 != nil:
			return fetch{rel: e.rel}, formats.Digests{MD5: e.md5}, nil
		}
		return fetch{rel: e.rel}, formats.Digests{}, nil
	}
	asked, askedOK := parsePath(rq.Path.Path)
	if l.dir.kind == dirSource && l.name != "" {
		archived := askedOK && asked.kind == kindArchived && asked.file == l.file
		if !archived {
			arch, _, err := f.upstreamArchiveOf(ctx, rq)
			if err != nil {
				return fetch{}, formats.Digests{}, err
			}
			archived = arch.has(l.name, l.file)
		}
		if archived {
			return fetch{rel: dirSources + "/" + segArchive + "/" + l.name + "/" + l.file}, formats.Digests{}, nil
		}
	}
	if askedOK && asked.file == l.file && asked.dir == l.dir && asked.kind != kindIndex {
		return fetch{rel: asked.path()}, formats.Digests{}, nil
	}
	return fetch{rel: l.path()}, formats.Digests{}, nil
}

// ProbeContent implements [formats.RemoteAdapter]: a probe's files are all of its content; a package file names nothing else.
func (remoteAdapter) ProbeContent(_ context.Context, _ discover.Upstream, p formats.Probe) ([]discover.Item, error) {
	return formats.ProbeFiles(p), nil
}

// sourceListing is what a source index lists, for ListedVersions: each name's versions.
type sourceListing struct {
	names map[string][]string
	low   map[string]version.Version
}

// listedCost is what a package of the listing costs beside its versions' texts: its places in both maps and its lowest version.
const listedCost = 384

// cost is what the listing weighs, which its fill holds until its commit (Q-ARCH-1566).
func (l *sourceListing) cost() int64 {
	if l == nil {
		return 0
	}
	n := int64(0)
	for name, versions := range l.names {
		n += listedCost + int64(len(name)) + workmem.Texts(versions)
	}
	return n
}

// listingOf is the listing of a parsed source index; nil for another directory's, which lists what was built for it.
func listingOf(x *upstreamIndex) *sourceListing {
	if x.dir.kind != dirSource {
		return nil
	}
	out := &sourceListing{names: map[string][]string{}, low: map[string]version.Version{}}
	for _, e := range x.entries {
		out.names[e.name] = append(out.names[e.name], e.version)
		v, err := version.Parse(e.version)
		if low, seen := out.low[e.name]; err == nil && (!seen || version.Compare(v, low) < 0) {
			out.low[e.name] = v
		}
	}
	return out
}

// ListedVersions implements [formats.VersionLister] (repositories-and-proxy.md R-REPO-079): the source index names every package of
// the upstream and, of each, the versions it offers from src/contrib; a version older than the oldest it lists is archived, which the
// index does not speak for. A package the index no longer names is held (R-CRAN-016). A binary directory's index names what was built for
// it and archive.rds the archived versions; neither speaks for what is gone.
func (remoteAdapter) ListedVersions(p formats.Path, _ string, data any) (formats.VersionListing, bool) {
	l, ok := parsePath(p.Path)
	src, _ := data.(*sourceListing)
	if !ok || l.kind != kindIndex || l.dir.kind != dirSource || src == nil {
		return formats.VersionListing{}, false
	}
	out := formats.VersionListing{Every: true, Packages: make([]formats.ListedPackage, 0, len(src.names))}
	for _, name := range sortedKeys(src.names) {
		low := src.low[name]
		out.Packages = append(out.Packages, formats.ListedPackage{
			Name: name, Versions: src.names[name],
			Covers: func(v string) bool {
				pv, err := version.Parse(v)
				return err == nil && version.Compare(pv, low) >= 0
			},
		})
	}
	return out, true
}

// DeletedVersions implements [formats.VersionLister]: a 404 of an index or of archive.rds says nothing of a version; the repository root
// may have moved.
func (remoteAdapter) DeletedVersions(formats.Path, string) (string, string, bool) {
	return "", "", false
}
