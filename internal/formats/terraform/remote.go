package terraform

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/formats/terraform/version"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/upstreamurl"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The remote class (R-TF-015 to R-TF-019): a remote repository serves what its upstream registry serves, under the upstream's
// addresses. Every document Quader reads of the upstream is stored and revalidated by the remote engine as the remote's metadata; the
// files are its content, fetched once from the address the upstream named (the URL map, R-REPO-043) after their check passed. The
// upstream's service discovery document names the base of each registry protocol it serves.
//
// A provider keeps its origin address (Q-TF-11) and is served through the network mirror protocol, its version verified first (Q-TF-14):
//
//	client                     Quader (remote)                               upstream
//	index.json  ─────────────▶  versions ──────────────────────────────────▶  GET v1/providers/<ns>/<type>/versions
//	<version>.json ──────────▶  download/<os>/<arch>, SHA256SUMS, .sig ────▶  GET …/download/<os>/<arch>, its two URLs
//	                            verify the signature and the zip's line
//	<version>/<zip> ─────────▶  the zip, compared with the verified SHA-256 ▶  GET download_url
//
// The clients name the mirror's URL in their CLI configuration; the remote's own service discovery document names the registry
// protocols it answers (servicesOf).

// remoteAdapter is the format's [formats.RemoteAdapter].
type remoteAdapter struct{ formats.RemoteBase }

var (
	_ formats.RemoteAdapter = remoteAdapter{}
	_ formats.Discoverer    = remoteAdapter{}
	_ formats.FillInspector = remoteAdapter{}
	_ formats.Catalogue     = remoteAdapter{}
)

// Remote returns the adapter of the remote class.
func (Format) Remote() formats.RemoteAdapter { return remoteAdapter{} }

// DiscoveryDocument names the upstream's service discovery document: its providers.v1 is the base of every provider address
// (R-TF-016), its modules.v1 that of every module address. The engine stores and revalidates it like any metadata document of the remote.
func (remoteAdapter) DiscoveryDocument() (formats.Path, string, bool) {
	return formats.Path{Path: UpstreamDiscoveryPath}, "", true
}

// ParseDiscovery reads the stored discovery document. Without the upstream's URL (a document checked on its own) only an address
// relative to the upstream's host is taken, as no host can be compared.
func (remoteAdapter) ParseDiscovery(_ context.Context, rc formats.RemoteContext, doc []byte) (any, error) {
	up := rc.Upstream
	if up == nil {
		up = &url.URL{Scheme: "https", Host: "upstream.invalid"}
	}
	return parseUpstreamDiscovery(doc, up)
}

// discoveryOf is what the engine resolved for the fetch.
func discoveryOf(rc formats.RemoteContext) (*upstreamDiscovery, error) {
	d, ok := rc.Discovery.(*upstreamDiscovery)
	if !ok || d == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "terraform: an upstream address was requested before the upstream's discovery document was read")
	}
	return d, nil
}

// upstreamURL is the upstream's address of a stored path: the discovery document at the host's root, a provider's paths below the
// providers.v1 base, a module's below modules.v1 (moduleUpstreamURL). A zip, SHA256SUMS and its signature are addressed by the URL map,
// which the download answer filled; the address built here is the default the map replaces. A path of another host than the upstream's
// is no path of the remote.
func upstreamURL(rc formats.RemoteContext, p formats.Path) (*url.URL, error) {
	if p.Path == UpstreamDiscoveryPath {
		return discoveryURL(rc.Upstream), nil
	}
	if u, ok, err := moduleUpstreamURL(rc, p); ok {
		return u, err
	}
	s, ok := ParseMirrorPath(p.Path)
	host, hostOK := UpstreamHostname(rc.Upstream)
	if !ok || !hostOK || s.Provider.Hostname != host {
		return nil, notFound("The upstream of this repository serves no such path.")
	}
	d, err := discoveryOf(rc)
	if err != nil {
		return nil, err
	}
	if d.providers == nil {
		return nil, notFound("The upstream serves no providers: its service discovery document names no providers.v1.")
	}
	ns, typ := s.Provider.Namespace, s.Provider.Type
	switch s.Document {
	case fileVersions:
		return upstreamurl.Join(d.providers, ns, typ, fileVersions)
	case fileDownload:
		return upstreamurl.Join(d.providers, ns, typ, s.Version, fileDownload, s.OS, s.Arch)
	}
	return upstreamurl.Join(d.providers, ns, typ, s.Version, s.File)
}

// UpstreamRequest maps a stored path to its upstream request (R-TF-016).
func (remoteAdapter) UpstreamRequest(ctx context.Context, rc formats.RemoteContext, p formats.Path, _ string) (*http.Request, error) {
	if rc.Upstream == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "terraform: the remote has no upstream URL")
	}
	if s, ok := ParsePath(p.Path); ok && (s.Archive != "" || s.Document == fileRefs) {
		// A module's archive and a Git location's refs come from where the version's stored download answer points (Q-TF-100).
		return moduleSourceRequest(ctx, rc, s)
	}
	u, err := upstreamURL(rc, p)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	if s, ok := ParseMirrorPath(p.Path); p.Path == UpstreamDiscoveryPath || (ok && s.Document != "") || isModuleDocument(p) {
		req.Header.Set("Accept", "application/json")
	}
	return req, nil
}

// AcceptResponse takes every answer the engine accepts: the documents are checked by PrepareFill, a zip against its verified SHA-256.
// A module's download answer is turned into the stored {"location": …} first, as the upstream sends it in a header (acceptLocation),
// a Git location's ls-refs answer into the refs document (acceptModuleRefs), and a module's archive is read as its source serves it
// (acceptModuleArchive).
func (remoteAdapter) AcceptResponse(p formats.Path, resp *http.Response) error {
	switch {
	case isModuleLocation(p):
		return acceptLocation(resp)
	case isModuleRefs(p):
		return acceptModuleRefs(resp)
	case isRemoteModuleArchive(p):
		return acceptModuleArchive(p, resp)
	}
	return nil
}

// maxSignatureBytes bounds the upstream's signature over SHA256SUMS.
const maxSignatureBytes = 64 << 10

// PrepareFill checks an upstream document before it is stored (R-TF-016): the discovery document, a version list and a download answer
// must be what the protocol sends, SHA256SUMS a list of digests and its signature bounded. A download answer records the addresses of
// its zip, SHA256SUMS and signature in the URL map (R-REPO-043), so that each is fetched from where the upstream said.
func (remoteAdapter) PrepareFill(ctx context.Context, rc formats.RemoteContext, p formats.Path, _ string, body io.ReaderAt, size int64) (formats.Prepared, error) {
	if size > maxUpstreamDocument {
		return formats.Prepared{}, documentRefused("a document", "at most 16 MiB", documentTooLarge(size))
	}
	doc := make([]byte, size)
	if _, err := body.ReadAt(doc, 0); err != nil && err != io.EOF {
		return formats.Prepared{}, err
	}
	if p.Path == UpstreamDiscoveryPath {
		if rc.Upstream == nil {
			return formats.Prepared{}, errs.E(errs.Internal, errs.CodeInternal, "terraform: the remote has no upstream URL")
		}
		_, err := parseUpstreamDiscovery(doc, rc.Upstream)
		return formats.Prepared{}, err
	}
	if isModuleDocument(p) {
		return prepareModule(ctx, p, doc)
	}
	s, ok := ParseMirrorPath(p.Path)
	if !ok {
		return formats.Prepared{}, nil
	}
	switch {
	case s.Document == fileVersions:
		uv, err := parseUpstreamVersions(doc)
		if err != nil {
			return formats.Prepared{}, err
		}
		l := listedVersions{pkg: s.Package}
		for _, v := range uv {
			l.versions = append(l.versions, v.Version)
		}
		return formats.Prepared{Data: l}, workmem.Hold(ctx, workmem.Texts(l.versions))
	case s.Document == fileDownload:
		return prepareDownload(rc, p, s, doc)
	case s.Kind == providerFileSums:
		_, err := parseSums(doc)
		return formats.Prepared{}, err
	case s.Kind == providerFileSumsSig && len(doc) > maxSignatureBytes:
		return formats.Prepared{}, verifyRefused("the upstream's signature over SHA256SUMS is larger than 64 KiB",
			errs.WithBound(errs.BoundSumsSignatureBytes, maxSignatureBytes, int64(len(doc))))
	}
	return formats.Prepared{}, nil
}

// prepareDownload checks a download answer and maps the three files it names to their addresses.
func prepareDownload(rc formats.RemoteContext, p formats.Path, s MirrorStored, doc []byte) (formats.Prepared, error) {
	base, err := upstreamURL(rc, p)
	if err != nil {
		return formats.Prepared{}, err
	}
	rel := s.Provider.Release(s.Version)
	dl, err := parseUpstreamDownload(doc, base, rel, s.OS, s.Arch)
	if err != nil {
		return formats.Prepared{}, err
	}
	return formats.Prepared{Mappings: []formats.URLMapping{
		{Path: formats.Path{Path: MirrorFilePath(s.Package, s.Version, dl.Filename)}, Upstream: dl.DownloadURL.String()},
		{Path: formats.Path{Path: MirrorFilePath(s.Package, s.Version, rel.SumsName())}, Upstream: dl.ShasumsURL.String()},
		{Path: formats.Path{Path: MirrorFilePath(s.Package, s.Version, rel.SumsSigName())}, Upstream: dl.ShasumsSignatureURL.String()},
	}}, nil
}

// OnFill keeps the engine's order of fetches and records nothing of a document. A platform's download answer names the keys its version's
// signature is checked with (signatures.md R-SIG-006, the latest answer of any platform): one stored with other content, or the first of
// its platform, has the version's signature checked again where no key verified it.
func (remoteAdapter) OnFill(ctx context.Context, tx formats.Tx, ev formats.FillEvent) (formats.FillDecision, error) {
	s, ok := ParseMirrorPath(ev.Path.Path)
	if !ok || s.Document != fileDownload || ev.Digest == ev.StoredDigest {
		return formats.FillByFetchTime, nil
	}
	st, err := portOf(ev.Data)
	if err != nil {
		return formats.FillByFetchTime, err
	}
	return formats.FillByFetchTime, st.KeysStored(ctx, tx, ev.Repo.ID, MirrorFilePath(s.Package, s.Version, ""))
}

// Rewrite returns the stored document unchanged: no upstream document is served as it is, the handlers render the mirror's own.
func (remoteAdapter) Rewrite(_ context.Context, _ formats.RemoteContext, _ formats.Path, doc []byte, _ formats.LinkBuilder) ([]byte, error) {
	return doc, nil
}

// BeforeArtifact is the gate of a zip (R-TF-016, Q-TF-14): a stored zip was verified when it was fetched and is served as it is, with
// the digest of its item and no request to the upstream; for any other the platform's download answer, SHA256SUMS and its signature are
// read through the engine and verified, the version's row records the key that signed it (the newest check's, Q-TF-14790), and the zip's SHA-256 from the verified
// SHA256SUMS is the digest the engine holds the download to. A failed check answers 502 and the zip is not fetched.
func (remoteAdapter) BeforeArtifact(ctx context.Context, h formats.Host, rq *formats.Request, p formats.Path) (formats.Digests, error) {
	if m, ok := ParsePath(p.Path); ok && m.Archive != "" {
		return moduleBeforeArtifact(ctx, h, rq, p)
	}
	s, ok := ParseMirrorPath(p.Path)
	if !ok || s.Kind != providerFileZip {
		return formats.Digests{}, nil
	}
	if it, found, err := h.Remote().Cached(ctx, rq, p); err != nil {
		return formats.Digests{}, err
	} else if found {
		return formats.Digests{SHA256: it.Digests.SHA256}, nil
	}
	v, err := verifyPlatform(ctx, h, rq, s, s.OS, s.Arch)
	if err != nil {
		return formats.Digests{}, err
	}
	st, err := hostPort(h)
	if err != nil {
		return formats.Digests{}, err
	}
	if err := st.RecordVerified(ctx, rows.Version{
		RepoID: rq.RepoRef().ID, Name: s.Package, Version: s.Version, Kind: rows.KindProvider, SortKey: version.Key(s.Version),
		PublishedBy: nobody, PublishedAt: time.Now().UTC(), Protocols: v.download.Protocols, SignedBy: v.SignedBy,
	}); err != nil {
		return formats.Digests{}, err
	}
	return formats.Digests{SHA256: v.download.Shasum}, nil
}

// verifiedPlatform is a platform's download answer with its version's verified SHA256SUMS.
type verifiedPlatform struct {
	verifiedRelease
	download upstreamDownload
}

// verifyPlatform reads the download answer of a platform of a version, the version's SHA256SUMS and, when the upstream returned keys,
// its signature through the engine, and verifies them (R-TF-016). Each document is stored by the engine as it came.
func verifyPlatform(ctx context.Context, h formats.Host, rq *formats.Request, s MirrorStored, osName, arch string) (verifiedPlatform, error) {
	rel := s.Provider.Release(s.Version)
	raw, err := remoteDocument(ctx, h, rq, MirrorDownloadPath(s.Package, s.Version, osName, arch))
	if err != nil {
		return verifiedPlatform{}, err
	}
	dl, err := parseUpstreamDownload(raw, nil, rel, osName, arch)
	if err != nil {
		return verifiedPlatform{}, err
	}
	sums, err := remoteDocument(ctx, h, rq, MirrorFilePath(s.Package, s.Version, rel.SumsName()))
	if err != nil {
		return verifiedPlatform{}, err
	}
	var sig []byte
	if len(dl.Keys) > 0 {
		if sig, err = remoteDocument(ctx, h, rq, MirrorFilePath(s.Package, s.Version, rel.SumsSigName())); err != nil {
			return verifiedPlatform{}, err
		}
	}
	v, err := verifyRelease(dl, sums, sig, time.Now())
	if err != nil {
		return verifiedPlatform{}, err
	}
	return verifiedPlatform{verifiedRelease: v, download: dl}, nil
}

// remoteDocument reads a stored document of the remote through the engine: fresh, revalidated or stale. The negative entry of a path
// the upstream does not have is the 404 of a missing resource.
func remoteDocument(ctx context.Context, h formats.Host, rq *formats.Request, path string) ([]byte, error) {
	doc, err := h.Remote().Metadata(ctx, rq, formats.Path{Path: path}, "")
	return documentBytes(ctx, doc, err)
}

// documentBytes is the body of a document the engine answered, and not_found for one the upstream does not have.
func documentBytes(ctx context.Context, doc *formats.RemoteDocument, err error) ([]byte, error) {
	if err != nil {
		return nil, err
	}
	if doc.Status.Negative {
		return nil, errs.NotFoundBecause("the upstream does not have the document", errs.WithHeader("Cache-Status", doc.Status.Header))
	}
	b, err := doc.Bytes(ctx)
	if err != nil {
		return nil, err
	}
	return bytes.Clone(b), nil
}

// ProbeContent is the probe's files: a version's zips are all of it (R-REPO-065).
func (remoteAdapter) ProbeContent(_ context.Context, _ discover.Upstream, p formats.Probe) ([]discover.Item, error) {
	return formats.ProbeFiles(p), nil
}

// InspectsFill reads every zip and every module archive a remote stores.
func (remoteAdapter) InspectsFill(p formats.Path) bool {
	if isRemoteModuleArchive(p) {
		return true
	}
	s, ok := ParseMirrorPath(p.Path)
	return ok && s.Kind == providerFileZip
}

// InspectFill checks a fetched zip as an uploaded one is checked (R-TF-006: the provider's executable at its root, the bounds of
// providerZipLimits) and computes its h1: hash, which the version document names beside zh: once the zip is stored (R-TF-015). Its
// SHA-256 was compared with the verified SHA256SUMS while it was fetched.
func (remoteAdapter) InspectFill(ctx context.Context, rc formats.RemoteContext, p formats.Path, sp formats.Spooled) (*formats.Inspection, error) {
	if isRemoteModuleArchive(p) {
		return inspectRemoteModule(ctx, rc, sp, Format{}.Descriptor().Limits, p)
	}
	s, ok := ParseMirrorPath(p.Path)
	if !ok || s.Kind != providerFileZip {
		return nil, nil
	}
	ra, err := sp.ReaderAt()
	if err != nil {
		return nil, err
	}
	facts, err := inspectProviderZip(ctx, ra, sp.Size(), s.Provider.Release(s.Version).Type)
	if err != nil {
		var ee *errs.Error
		if asErr(err, &ee) && ee.Kind != errs.Internal {
			return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed,
				"The upstream served a zip of "+s.Provider.Display()+" "+s.Version+" that Quader refuses: "+ee.Detail, errs.WithCause(err),
				errs.WithOwnRule())
		}
		return nil, err
	}
	return &formats.Inspection{
		Package: s.Package, Version: s.Version,
		Properties: map[string]string{"terraform.os": s.OS, "terraform.arch": s.Arch},
		Payload:    &mirrorZip{stored: s, h1: facts.H1},
	}, nil
}

// mirrorZip is what InspectFill hands the commit of a fetched zip.
type mirrorZip struct {
	stored MirrorStored
	h1     string
}
