package cargo

import (
	"context"
	"encoding/hex"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
	"github.com/guided-traffic/quader/internal/formats/cargo/semver"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/upstreamurl"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The remote class (formats/cargo.md R-CARGO-015 to R-CARGO-018): a remote reads a sparse index, the upstream URL is the index's
// (Q-CARGO-15). The remote engine owns the freshness, the collapsing of fetches, the negative cache and the circuit; this file is what
// Cargo adds to it.
//
//	GET config.json          ─▶ the remote's own, rendered (R-CARGO-003)
//	                            the upstream's, a discovery document of the metadata period, stored at upstream/config.json
//	GET <dir>/<lname>        ─▶ a document of the metadata period (600 s) ─▶ <upstream><dir>/<lname>
//	                            the handler: its lines as they came, the lines the remote holds that it no longer lists, rules, grants
//	GET crates/<n>/<n>-<v>.crate ─▶ BeforeArtifact: the line's cksum ─▶ the upstream's dl expanded, the bytes checked, stored once
//	                            InspectFill: its Cargo.toml and README (remote_fill.go)
//	                            OnCommit: the version's row with the line and both (hooks_remote.go)
//	GET api/v1/crates?q=     ─▶ a Volatile query of the metadata period ─▶ <api>/api/v1/crates (search.go)

// The defaults of a remote's periods (Q-CARGO-16): an index file and config.json are fresh for 600 s, crates.io's own max-age, and an
// absence is remembered 600 s, so that Cargo's probes of the other spelling of - and _ stay cheap.
const (
	remoteMetadataTTL = 600
	remoteNotFoundTTL = 600
)

// MaxDocumentBytes bounds an upstream's index file held in memory (R-CARGO-001, Q-ARCH-1590): crates.io's largest found, swc_core's, is
// 17.0 MB [V-live].
const MaxDocumentBytes = 64 << 20

// probePath is what the connection test of a remote asks (R-CARGO-018): the upstream's config.json.
const probePath = FileConfig

// remoteFacts are the descriptor rows of the class remote (R-CARGO-001, R-CARGO-015 to R-CARGO-018).
func remoteFacts(d *formats.Descriptor) {
	metadataTTL, notFoundTTL := remoteMetadataTTL, remoteNotFoundTTL
	d.Classes = append(d.Classes, formats.Remote)
	// A .crate is answered from the remote engine's answer and never read back from the store, so the remote can pass it through
	// (R-REPO-044, Q-REPO-595).
	d.PassThrough = true
	d.UpstreamPresets = upstreamPresets()
	d.ProbePath = probePath
	d.DefaultMetadataTTLSeconds, d.DefaultNotFoundTTLSeconds = &metadataTTL, &notFoundTTL
	d.MaxDocumentBytes = MaxDocumentBytes
	// Cargo checks every .crate against its line's cksum, so a remote does too, whatever its policy (R-CARGO-017, Q-CARGO-17).
	d.ChecksumAlwaysVerified, d.VerifyAnnouncedDigests = true, true
	// A HEAD of a .crate names one version without its bytes; an index file lists every version and is none (R-CARGO-018).
	d.Probes = []formats.ProbeRoute{{Route: routeCrate, Method: http.MethodHead, What: "a HEAD of a crate file"}}
	// The upstream catalogue: the lookup by exact name over the crate's index file, the search through the upstream's web API
	// (catalogue.go).
	d.Catalogue = formats.CatalogueDeclaration{Lookup: true, Search: true, NoLevels: noLevels}
	d.VersionCanon = versionCanon{} // the canonical version of R-CARGO-005: delivery rules and the catalogue
	// A version is one .crate (R-OPS-049).
	d.DownloadUnit = formats.DownloadUnitVersion
	// A fill of an index file replaces a stored document without raising a package row unless a held version's line changed, so it
	// signals the early eviction of merged documents itself (R-REPO-020).
	d.NotifyAreas = []string{catalog.MetadataChangedArea}
	d.MarksUnread = true // a .crate a publish would refuse (remote_fill.go)
}

// Remote returns the format's remote adapter.
func (f *Format) Remote() formats.RemoteAdapter { return remoteAdapter{f: f} }

// remoteAdapter is the format's [formats.RemoteAdapter].
type remoteAdapter struct {
	formats.RemoteBase
	f *Format
}

var (
	_ formats.RemoteAdapter  = remoteAdapter{}
	_ formats.Discoverer     = remoteAdapter{}
	_ formats.VersionLister  = remoteAdapter{}
	_ formats.StoredDeletion = remoteAdapter{}
)

// UpstreamRequest maps a stored path to its upstream request (R-CARGO-015): config.json and an index file below the upstream's URL,
// a .crate at the address the upstream's dl names for it, a crate the shadowing check looks up at the upstream's api (shadow.go). Only
// the paths of the protocol are asked.
func (remoteAdapter) UpstreamRequest(ctx context.Context, rc formats.RemoteContext, p formats.Path, _ string) (*http.Request, error) {
	if rc.Upstream == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "cargo: the remote has no upstream URL")
	}
	var u *url.URL
	var err error
	switch {
	case p.Folder:
		return nil, notUpstreamPath()
	case p.Path == UpstreamDiscoveryPath:
		u, err = upstreamurl.Path(rc.Upstream, FileConfig)
	case isIndexPath(p.Path):
		u, err = upstreamurl.Path(rc.Upstream, p.Path)
	default:
		if name, ok := lookupName(p); ok {
			u, err = lookupURL(rc, name)
			break
		}
		name, v, ok := names.ParseCratePath(p.Path)
		if !ok {
			return nil, notUpstreamPath()
		}
		u, err = crateURL(ctx, rc, name, v)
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
	return errs.E(errs.NotFound, errs.CodeNotFound, "The upstream of a Cargo remote is asked for config.json, index files and .crate files only.")
}

// isIndexPath reports whether a canonical path is a crate's index file.
func isIndexPath(p string) bool {
	_, ok := names.ParseIndexPath(p)
	return ok
}

// crateURL is the upstream's address of a .crate (R-CARGO-015): its dl expanded with the name and the version, and with the line's
// cksum where the template names it, which the stored index file tells (BeforeArtifact filled it first).
func crateURL(ctx context.Context, rc formats.RemoteContext, name, v string) (*url.URL, error) {
	c, err := configOf(rc)
	if err != nil {
		return nil, err
	}
	cksum := ""
	if c.needsChecksum() {
		st, err := portOf(rc.Data)
		if err != nil {
			return nil, err
		}
		doc, _, found, err := st.StoredIndex(ctx, rc.Repo.NumericID(), names.IndexPath(name), MaxDocumentBytes)
		if err != nil {
			return nil, err
		}
		var l upstreamLine
		if found {
			if l, found, err = findLine(doc, name, v); err != nil {
				return nil, err
			}
		}
		if !found {
			return nil, notFound("version " + name + "@" + v)
		}
		cksum = hex.EncodeToString(l.cksum[:])
	}
	u, err := webURL(expandDL(c.dl, name, v, cksum))
	if err != nil {
		return nil, notAConfig("its dl does not expand to an absolute http or https URL")
	}
	return u, nil
}

// AcceptResponse takes every answer the engine accepts: config.json and an index file are read by PrepareFill, a .crate is checked
// against its line's cksum.
func (remoteAdapter) AcceptResponse(formats.Path, *http.Response) error { return nil }

// PrepareFill reads a fetched document before it is stored (R-CARGO-015, R-CARGO-016): config.json must be a registry's configuration
// (parseConfig), an index file lines of versions of the crate, of which a line Quader cannot read is left out (walkIndex). A file of no
// line read and anything else is 502 upstream_error, and the stored document stays. The lines of an index file go to OnFill, which records
// a held version's yank (hooks_remote.go).
func (remoteAdapter) PrepareFill(ctx context.Context, _ formats.RemoteContext, p formats.Path, _ string, body io.ReaderAt, size int64) (formats.Prepared, error) {
	lname, index := names.ParseIndexPath(p.Path)
	if p.Path != UpstreamDiscoveryPath && !index {
		return formats.Prepared{}, errs.E(errs.Internal, errs.CodeInternal, "cargo: a remote fills config.json and index files only")
	}
	if size > MaxDocumentBytes {
		return formats.Prepared{}, notAnIndex(p.Path, "it is larger than "+strconv.Itoa(MaxDocumentBytes>>20)+" MiB",
			errs.WithBound(errs.BoundUpstreamDocumentBytes, MaxDocumentBytes, size))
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
	if !index {
		_, err := parseConfig(doc)
		return formats.Prepared{}, err
	}
	lines, err := readIndex(m, doc, lname)
	if err != nil {
		return formats.Prepared{}, err
	}
	// The lines are parts of the document's text, which lives on with them.
	if err := workmem.Hold(ctx, size+indexLineCost*int64(len(lines))); err != nil {
		return formats.Prepared{}, err
	}
	return formats.Prepared{Data: indexFill{canonical: names.Canonical(lname), lname: lname, lines: lines}}, nil
}

// Rewrite passes a document as it is stored: the lines are served as they came (Q-CARGO-18), and config.json is never served.
func (remoteAdapter) Rewrite(_ context.Context, _ formats.RemoteContext, _ formats.Path, doc []byte, _ formats.LinkBuilder) ([]byte, error) {
	return doc, nil
}

// ExpectsType declares the protocol's types: config.json's JSON, an index file's text, a .crate's gzip.
func (remoteAdapter) ExpectsType(p formats.Path, mediaType string) bool {
	t := strings.ToLower(strings.TrimSpace(strings.Split(mediaType, ";")[0]))
	switch {
	case p.Path == UpstreamDiscoveryPath:
		return t == "application/json" || t == "text/plain"
	case isIndexPath(p.Path):
		return t == "text/plain" || t == "application/octet-stream"
	}
	if _, _, ok := names.ParseCratePath(p.Path); ok {
		return t == mediaCrate || t == "application/x-gzip" || t == "application/x-tar" || t == "application/octet-stream" ||
			t == "binary/octet-stream"
	}
	return false
}

// BeforeArtifact announces a .crate's cksum (R-CARGO-017, Q-CARGO-17): a stored .crate its stored SHA-256; any other the cksum of its
// line in the crate's index file, which is filled first under its period when it is not stored. A version the file does not list is
// 404 before any request for its .crate. The cache view never contacts the upstream.
func (remoteAdapter) BeforeArtifact(ctx context.Context, h formats.Host, rq *formats.Request, p formats.Path) (formats.Digests, error) {
	name, v, ok := names.ParseCratePath(p.Path)
	if !ok || rq.CacheView {
		return formats.Digests{}, nil
	}
	if it, found, err := h.Remote().Cached(ctx, rq, p); err != nil {
		return formats.Digests{}, err
	} else if found {
		return formats.Digests{SHA256: it.Digests.SHA256}, nil
	}
	doc, err := h.Remote().Metadata(ctx, rq, formats.Path{Path: names.IndexPath(name)}, "")
	if err != nil {
		return formats.Digests{}, err
	}
	if doc.Status.Negative {
		return formats.Digests{}, notFound("crate " + name)
	}
	b, err := doc.Bytes(ctx)
	if err != nil {
		return formats.Digests{}, err
	}
	l, listed, err := findLine(b, name, v)
	if err != nil {
		return formats.Digests{}, err
	}
	if !listed {
		return formats.Digests{}, notFound("version " + name + "@" + v)
	}
	sum := l.cksum
	return formats.Digests{SHA256: sum[:]}, nil
}

// UpstreamQuery maps the search to the upstream's web API (R-CARGO-014, R-CARGO-015): <api>/api/v1/crates with the query and the page
// size. An upstream whose config.json names no api offers no search: 404, and the handler answers from the remote's stored crates.
func (remoteAdapter) UpstreamQuery(ctx context.Context, rc formats.RemoteContext, q formats.Query) (*http.Request, error) {
	if q.Path.Path != pathCrates {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "cargo: a remote passes through the search only")
	}
	c, err := configOf(rc)
	if err != nil {
		return nil, err
	}
	if c.api == nil {
		return nil, errs.NotFoundBecause("the upstream's config.json names no api, so it offers no search")
	}
	u, err := upstreamurl.Path(c.api, pathCrates)
	if err != nil {
		return nil, err
	}
	u.RawQuery = q.Params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	req.Header.Set("Accept", mediaJSON)
	return req, nil
}

// ProbeContent implements [formats.RemoteAdapter]: a version is its one .crate (R-REPO-065).
func (remoteAdapter) ProbeContent(_ context.Context, _ discover.Upstream, p formats.Probe) ([]discover.Item, error) {
	return formats.ProbeFiles(p), nil
}

// ListedVersions implements [formats.VersionLister] (repositories-and-proxy.md R-REPO-079): an index file names every version the
// upstream offers of the crate's spelling, a yanked one included; config.json names none.
func (remoteAdapter) ListedVersions(_ formats.Path, _ string, data any) (formats.VersionListing, bool) {
	fill, ok := data.(indexFill)
	if !ok {
		return formats.VersionListing{}, false
	}
	vs := make([]string, 0, len(fill.lines))
	for _, l := range fill.lines {
		vs = append(vs, l.vers)
	}
	return formats.VersionListing{Packages: []formats.ListedPackage{{Name: fill.canonical, Versions: vs}}}, true
}

// DeletedVersions implements [formats.VersionLister]: the upstream's 404 of an index file the remote never stored is the crate's
// deletion only where the name has one spelling. A name with - or _ is asked in both spellings by Cargo, and the upstream holds one of
// them, so the absence of another says nothing; a stored file's 404 is DeletedStoredVersions' (Q-CARGO-46).
func (remoteAdapter) DeletedVersions(p formats.Path, _ string) (string, string, bool) {
	lname, ok := names.ParseIndexPath(p.Path)
	if !ok || strings.ContainsAny(lname, "-_") {
		return "", "", false
	}
	return names.Canonical(lname), "", true
}

// DeletedStoredVersions implements [formats.StoredDeletion]: the 404 of an index file the remote had stored is the crate's deletion,
// whatever its spelling. The upstream answered for that spelling before, the one it serves of the name; Cargo's probe of another
// spelling finds no stored file and goes to DeletedVersions (Q-CARGO-46).
func (remoteAdapter) DeletedStoredVersions(p formats.Path, _ string) (string, string, bool) {
	lname, ok := names.ParseIndexPath(p.Path)
	if !ok {
		return "", "", false
	}
	return names.Canonical(lname), "", true
}

// versionCanon is the format's version canon (remote-curation.md R-CUR-006): a version of R-CARGO-005 without its build metadata, the
// identity of a version within its crate; anything else is no version.
type versionCanon struct{}

// Canonical implements [catalog.VersionCanon].
func (versionCanon) Canonical(v string) (string, bool) {
	p, err := semver.Parse(strings.TrimSpace(v))
	if err != nil {
		return "", false
	}
	return p.Canon(), true
}

// metadataTTL is the remote's metadata period, the time a search's answer is kept (R-CARGO-014).
func metadataTTL(rq *formats.Request) time.Duration {
	if st, ok := rq.Repo.Remote(); ok && st.Cache.MetadataTTLSeconds > 0 {
		return time.Duration(st.Cache.MetadataTTLSeconds) * time.Second
	}
	return remoteMetadataTTL * time.Second
}

// notAnIndex is the 502 of an upstream's document that is no index file.
func notAnIndex(path, why string, opts ...errs.Option) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's "+path+" is no index file of a sparse registry: "+why+".", opts...)
}
