package maven

import (
	"bytes"
	"cmp"
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/maven/archetypes"
	"github.com/guided-traffic/quader/internal/formats/maven/metadata"
	"github.com/guided-traffic/quader/internal/formats/maven2/layout"
	"github.com/guided-traffic/quader/internal/formats/maven2/version"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/sidecar"
	"github.com/guided-traffic/quader/internal/upstreamurl"
)

// The remote class (formats/maven.md R-MVN-014): a remote reads one upstream in the Maven 2 layout. The upstream path of a request is the
// request's own path, so the URL map holds no row. The remote engine owns the freshness, the collapsing of fetches, the negative cache and
// the circuit; this file is what Maven adds to it.
//
//	GET <g>/<a>/<v>/<file>             ─▶ BeforeArtifact reads <file>.sha1 (a document) ─▶ the file, fetched once, its SHA-1 checked
//	GET <g>/<a>/<v>/<file>.sha1 …      ─▶ Quader's digest of the stored file, else the upstream's checksum file (a document)
//	GET …/maven-metadata.xml[.sha1]    ─▶ the upstream's document (600 s) ─▶ rendered over the versions held and delivered (Q-MVN-31)
//	GET archetype-catalog.xml[.sha1]   ─▶ the upstream's document (600 s) ─▶ the entries the caller can fetch (R-MVN-4900)
//	GET <a>-<base>-SNAPSHOT[-<c>].<ext> ─▶ the snapshot version's document ─▶ the build it names ─▶ that build's file, fetched once

// The defaults of a remote's periods (Q-MVN-15): a document is fresh for 600 s, an absence is remembered 300 s.
const (
	remoteMetadataTTL = 600
	remoteNotFoundTTL = 300
)

// The bounds of an upstream document (R-MVN-001). MaxDocumentBytes is the descriptor's, that of the one large document, the archetype
// catalogue, which is read as a stream and never held. Every other document, a maven-metadata.xml or a checksum file, is held in memory
// and bounded by maxMetadataBytes: as it arrives (AcceptResponse), before it is stored (PrepareFill) and before it is read (documentBytes).
// The document of an artifact of thousands of versions is some hundred KiB.
const (
	MaxDocumentBytes = archetypes.MaxBytes
	maxMetadataBytes = 4 << 20
)

// probePath is the path the connection test of a remote asks (R-MVN-015): Maven's own artifact document, which every public Maven
// repository that mirrors Central holds.
const probePath = "org/apache/maven/apache-maven/maven-metadata.xml"

// remoteFacts are the descriptor rows of the class remote (R-MVN-001, R-MVN-014, R-MVN-015).
func remoteFacts(d *formats.Descriptor) {
	metadataTTL, notFoundTTL := remoteMetadataTTL, remoteNotFoundTTL
	d.Classes = append(d.Classes, formats.Remote)
	// A file is answered from the remote engine's answer and never read back from the store, so the remote can pass it through (R-REPO-044,
	// Q-REPO-595).
	d.PassThrough = true
	// The presets (Q-MVN-15, presets.go) and their repositories in the project upstream (R-REPO-066).
	d.UpstreamPresets = upstreamPresets()
	d.ProbePath = probePath
	d.DefaultMetadataTTLSeconds, d.DefaultNotFoundTTLSeconds = &metadataTTL, &notFoundTTL
	// A fetched file is checked against the SHA-1 its upstream's .sha1 announces whatever checksumPolicy says (Q-MVN-15); that SHA-1 is
	// all a Maven upstream announces, so require, which wants a SHA-256 or stronger, could only refuse every file (Q-MVN-32).
	d.ChecksumAlwaysVerified, d.VerifyAnnouncedDigests = true, true
	d.ChecksumRequireUnsupported = true
	d.MaxDocumentBytes = MaxDocumentBytes
	// A replaced artifact document changes what the catalogue and the screens read of the package.
	d.NotifyAreas = []string{catalog.MetadataChangedArea}
	// A HEAD of a version's file names one version; a document is no probe (R-REPO-065).
	d.Probes = []formats.ProbeRoute{{Route: routeFileGet, Method: http.MethodHead, What: "a HEAD of a version's file"}}
	// The upstream catalogue: the lookup by groupId:artifactId over the artifact's document; the layout has no search and lists no
	// folders (R-MVN-015, catalogue.go).
	d.Catalogue = formats.CatalogueDeclaration{Lookup: true, NoSearch: noSearch, NoLevels: noLevels}
	d.VersionCanon = versionCanon{} // the version as its folder names it (R-MVN-004): delivery rules and the catalogue
	// A version's POM, JAR and sources one caller fetches are one download (Q-MVN-24, R-OPS-049).
	d.DownloadUnit = formats.DownloadUnitVersion
}

// Remote returns the format's remote adapter.
func (f *Format) Remote() formats.RemoteAdapter { return remoteAdapter{f: f} }

// remoteAdapter is the format's [formats.RemoteAdapter].
type remoteAdapter struct {
	formats.RemoteBase
	f *Format
}

var _ formats.RemoteAdapter = remoteAdapter{}

// UpstreamRequest maps a path of the layout to its upstream request (R-MVN-014): the same path below the upstream's URL. A path outside
// the layout is never asked (Q-MVN-3) but the root's archetype catalogue (R-MVN-4900).
func (remoteAdapter) UpstreamRequest(ctx context.Context, rc formats.RemoteContext, p formats.Path, _ string) (*http.Request, error) {
	if _, err := layout.Parse(p.Path); (err != nil && p.Path != archetypes.Name) || p.Folder {
		return nil, errs.E(errs.NotFound, errs.CodeNotFound, "The upstream of a Maven remote is asked for paths of the Maven 2 layout only.")
	}
	if rc.Upstream == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "maven: the remote has no upstream URL")
	}
	u, err := upstreamurl.Path(rc.Upstream, p.Path)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	return req, nil
}

// documentBound is the most bytes of the upstream's document at p; ok is false for a file of the layout, which is no document.
func (f *Format) documentBound(p string) (limit int64, ok bool) {
	if p == archetypes.Name {
		return cmp.Or(f.archetypeLimits.Bytes, archetypes.MaxBytes), true
	}
	lp, err := layout.Parse(p)
	return maxMetadataBytes, err == nil && (lp.Kind == layout.KindDocument || lp.Checksum != "")
}

// documentTooLarge is the 502 of a document of size bytes, above its bound: nothing is stored, the stored document stays.
func documentTooLarge(p string, limit, size int64) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge,
		"The upstream's "+p+" is larger than "+strconv.FormatInt(limit>>20, 10)+" MiB, the most a Maven remote reads of it.",
		errs.WithBound(errs.BoundUpstreamDocumentBytes, limit, size))
}

// documentBytes reads a stored document into memory, never the archetype catalogue.
func documentBytes(ctx context.Context, doc *formats.RemoteDocument, p string) ([]byte, error) {
	if doc.Size > maxMetadataBytes {
		return nil, documentTooLarge(p, maxMetadataBytes, doc.Size)
	}
	return doc.Bytes(ctx)
}

// AcceptResponse holds a document to its bound: one that announces more is refused before a byte is read, one of unknown length as it
// arrives. What it holds is read by PrepareFill; a POM is read by InspectFill.
func (a remoteAdapter) AcceptResponse(p formats.Path, resp *http.Response) error {
	limit, ok := a.f.documentBound(p.Path)
	if !ok || resp.StatusCode != http.StatusOK {
		return nil
	}
	if resp.ContentLength > limit {
		return documentTooLarge(p.Path, limit, resp.ContentLength)
	}
	resp.Body = &boundedBody{rc: resp.Body, left: limit, path: p.Path, limit: limit}
	return nil
}

// boundedBody passes a document's body on up to its bound and refuses the rest.
type boundedBody struct {
	rc          io.ReadCloser
	left, limit int64
	path        string
}

func (b *boundedBody) Read(p []byte) (int, error) {
	n, err := b.rc.Read(p)
	if b.left -= int64(n); b.left < 0 {
		return n, documentTooLarge(b.path, b.limit, b.limit-b.left)
	}
	return n, err
}

func (b *boundedBody) Close() error { return b.rc.Close() }

// PrepareFill reads a fetched document before it is stored (R-MVN-014): a maven-metadata.xml must read as one within the XML bounds,
// else it answers 502 upstream_error and the stored document stays. A checksum file is taken as it is: one that names no digest
// announces none (H-3418), which is no reason to keep its file from a client. An archetype catalogue is read once as a stream, to its last
// entry (R-MVN-4900); its entries are read again at each request.
func (a remoteAdapter) PrepareFill(ctx context.Context, _ formats.RemoteContext, p formats.Path, _ string, body io.ReaderAt, size int64) (formats.Prepared, error) {
	if limit, ok := a.f.documentBound(p.Path); ok && size > limit {
		return formats.Prepared{}, documentTooLarge(p.Path, limit, size)
	}
	if p.Path == archetypes.Name {
		return formats.Prepared{}, a.f.checkArchetypes(ctx, io.NewSectionReader(body, 0, size))
	}
	lp, err := layout.Parse(p.Path)
	switch {
	case err != nil:
		return formats.Prepared{}, errs.E(errs.Internal, errs.CodeInternal, "maven: a remote fills documents of the Maven 2 layout only")
	case lp.Kind != layout.KindDocument || lp.Checksum != "":
		return formats.Prepared{}, nil
	}
	doc := make([]byte, size)
	if _, err := body.ReadAt(doc, 0); err != nil && err != io.EOF {
		return formats.Prepared{}, err
	}
	up, err := metadata.Read(doc, a.f.documentLimits())
	if err != nil {
		return formats.Prepared{}, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's "+p.Path+" is no Maven metadata document: "+err.Error()+".",
			errs.WithCause(err))
	}
	if pkg := documentPackage(lp.Document); pkg != "" && lp.Document.Snapshot.ArtifactID == "" {
		// The artifact level names the artifact's versions (repositories-and-proxy.md R-REPO-079).
		return formats.Prepared{Data: listedArtifact{pkg: pkg, versions: up.Versions}}, nil
	}
	return formats.Prepared{}, nil
}

// OnFill keeps the engine's order of fetches and tells the merges of virtual repositories that a package's document changed
// (R-REPO-020): a document is read at each request, so no row of the format describes it.
func (remoteAdapter) OnFill(_ context.Context, _ formats.Tx, ev formats.FillEvent) (formats.FillDecision, error) {
	pkg := documentPackageAt(ev.Path.Path)
	if pkg == "" || ev.Packages == nil {
		return formats.FillByFetchTime, nil
	}
	return formats.FillByFetchTime, ev.Packages.Notify(catalog.MetadataChangedArea, catalog.PackageChanged(ev.Repo.ID, pkg))
}

// documentPackageAt is the package of a path that is a document, not its checksum file; "" for anything else.
func documentPackageAt(p string) string {
	lp, err := layout.Parse(p)
	if err != nil || lp.Kind != layout.KindDocument || lp.Checksum != "" {
		return ""
	}
	return documentPackage(lp.Document)
}

// Rewrite passes a document as it is stored: a maven-metadata.xml names versions and builds, never an address.
func (remoteAdapter) Rewrite(_ context.Context, _ formats.RemoteContext, _ formats.Path, doc []byte, _ formats.LinkBuilder) ([]byte, error) {
	return doc, nil
}

// BeforeArtifact announces the SHA-1 the upstream's `<file>.sha1` names for a file that is not stored yet (R-MVN-014, Q-MVN-15): the
// engine checks the fetched bytes against it and stores nothing on a difference (502 upstream_integrity_mismatch). An upstream without a
// `.sha1`, or with one that names no SHA-1, announces none and the file is stored with Quader's digests alone (H-3418). A file of the
// kind of version the repository does not take is not there (R-MVN-005), on every road to it.
func (a remoteAdapter) BeforeArtifact(ctx context.Context, h formats.Host, rq *formats.Request, p formats.Path) (formats.Digests, error) {
	lp, ok := fileOf(p.Path)
	if !ok {
		return formats.Digests{}, nil
	}
	if !settingsOf(rq.Repo.Config).takes(lp.File.Version) {
		return formats.Digests{}, notFound()
	}
	if rq.CacheView {
		return formats.Digests{}, nil
	}
	if _, found, err := h.Remote().Cached(ctx, rq, p); err != nil || found {
		return formats.Digests{}, err
	}
	sum, err := upstreamSum(ctx, h, rq, p.Path, sidecar.SHA1)
	if err != nil || sum == nil {
		return formats.Digests{}, err
	}
	return formats.Digests{SHA1: sum}, nil
}

// upstreamSum reads the digest of alg the upstream's checksum file of a file names, a document of the metadata period; nil when the
// upstream has none or its body names none.
func upstreamSum(ctx context.Context, h formats.Host, rq *formats.Request, file string, alg sidecar.Algorithm) ([]byte, error) {
	doc, err := h.Remote().Metadata(ctx, rq, formats.Path{Path: file + alg.Suffix()}, "")
	switch {
	case errs.IsAbsent(err):
		return nil, nil
	case err != nil:
		return nil, err
	case doc.Status.Negative:
		return nil, nil
	}
	b, err := documentBytes(ctx, doc, file+alg.Suffix())
	if err != nil {
		return nil, err
	}
	return checksumOf(alg, b), nil
}

// checksumOf reads a checksum file as Maven Resolver reads one: its first line, either the digest followed by anything (sha1sum's
// `<hex>  <name>`) or anything followed by the digest (BSD's `SHA1 (<name>) = <hex>`); nil when neither is the digest of alg.
func checksumOf(alg sidecar.Algorithm, body []byte) []byte {
	line, _, _ := bytes.Cut(bytes.TrimSpace(body), []byte("\n"))
	fields := bytes.Fields(line)
	if len(fields) == 0 {
		return nil
	}
	for _, tok := range [][]byte{fields[0], fields[len(fields)-1]} {
		if sum, err := sidecar.Parse(alg, "", tok); err == nil {
			return sum
		}
	}
	return nil
}

// leadPOM is the path of the POM of a file's build: the version's POM for a release, the build's for a snapshot build.
func leadPOM(f layout.File) string {
	f.Classifier, f.Extension = "", "pom"
	return f.Path()
}

// versionCanon is the format's version canon (remote-curation.md R-CUR-006): a version of R-MVN-004 is canonical as its folder names it,
// so a rule names it as Maven does; anything else is no version.
type versionCanon struct{}

// Canonical implements [catalog.VersionCanon].
func (versionCanon) Canonical(v string) (string, bool) {
	v = strings.TrimSpace(v)
	return v, version.Check(v) == nil
}

// documentLimits are the bounds of an upstream's maven-metadata.xml: the XML reader's, with the format's document size.
func (f *Format) documentLimits() untrusted.Limits {
	l := f.limits()
	l.DocumentBytes = maxMetadataBytes
	return l
}
