package pypi

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/pypi/dist"
	"github.com/guided-traffic/quader/internal/formats/pypi/index"
	"github.com/guided-traffic/quader/internal/formats/pypi/names"
	"github.com/guided-traffic/quader/internal/formats/pypi/pep440"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/upstreamurl"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The remote class (formats/pypi.md R-PYPI-013 to R-PYPI-015). The remote engine owns the request path, the freshness, the collapsing of
// fetches, the negative cache and the circuit (repositories-and-proxy.md R-REPO-025 to R-REPO-031); this file is what PyPI adds to it.
// A project's page is fetched with JSON preferred and stored as it came (Q-PYPI-11); each file it lists is recorded in the URL map at
// its canonical path, because an upstream's file lives at an address only the page names (files.pythonhosted.org/packages/<hash>/…,
// Q-REPO-552), and the page's SHA-256 binds the file's fill.
//
//	GET simple/six/ ──▶ the stored page (fresh 600 s) ──▶ pypi.org/simple/six/ (Accept: v1+json, then html)
//	                    PrepareFill: parse, URL map packages/six/<file>[.metadata] → its address
//	                    the handler: parse, held files, rules and grants, Quader's page in the asked form
//	GET packages/six/<file> ──▶ BeforeArtifact: the page's SHA-256 ──▶ the URL map's address, the bytes checked
//	                    OnCommit: the version row, the file's row, the fetch of its provenance queued (hooks_remote.go)
//	GET packages/six/<file>.provenance ──▶ a document of the page's period at the address the page's entry names (R-PYPI-029)

// pageAccept is what a remote asks an upstream for (Q-PYPI-11): JSON preferred, HTML accepted, one stored page per project.
const pageAccept = index.MediaJSON + ", " + index.MediaHTML + ";q=0.2, text/html;q=0.01"

// maxProvenanceBytes bounds an upstream's provenance (R-PYPI-029): the bound of an upload's attestations field (R-PYPI-026).
const maxProvenanceBytes = 256 << 10

// MaxDocumentBytes bounds an upstream page held in memory. The largest page found on pypi.org on 2026-12-23, ddtrace's, is 31.3 MB of
// JSON for 47,691 files: at its 656 bytes a file the bound holds about the 100,000 files a page may list (index.Parse, Q-ARCH-1583), so
// the two are raised together.
const MaxDocumentBytes = 64 << 20

// Remote returns the format's remote adapter.
func (f *Format) Remote() formats.RemoteAdapter { return remoteAdapter{f: f} }

// remoteAdapter embeds the defaults of the contract: PyPI passes no query through to an upstream.
type remoteAdapter struct {
	formats.RemoteBase
	f *Format
}

var (
	_ formats.RemoteAdapter          = remoteAdapter{}
	_ formats.DocumentNamedArtifacts = remoteAdapter{}
)

// pageOf reads a stored project page's path, `simple/<project>` (the engine's form of `simple/<project>/`), and returns the project.
func pageOf(p string) (string, bool) {
	name, ok := strings.CutPrefix(p, dirSimple+"/")
	if !ok {
		return "", false
	}
	name = strings.TrimSuffix(name, "/")
	return name, names.Valid(name) && names.Normalize(name) == name
}

// pagePath is the path a remote stores a project's page at: PackageDocumentPath's.
func pagePath(project string) formats.Path {
	return formats.Path{Path: dirSimple + "/" + project, Folder: true}
}

// remoteFile reads a canonical path of a remote's file: a distribution file, or a wheel's core metadata (metadata true).
func remoteFile(p string) (d dist.File, metadata, ok bool) {
	if d, ok := fileOf(p); ok {
		return d, false, true
	}
	d, ok = metadataOf(p)
	return d, true, ok
}

// UpstreamRequest maps a stored path to its upstream request: a project's page is `<url><project>/` (Q-PYPI-10), asked with JSON
// preferred. A file's address is the URL map's row its page recorded (NamingDocument): the address built here, below the index URL, is
// never asked, as the engine answers a file without a row with 404 after it read the page (Q-REPO-552). A provenance's is the row its
// page's entry recorded too, asked for the integrity API's type; its handler and its fetch ask only for one the stored page names
// (R-PYPI-029).
func (remoteAdapter) UpstreamRequest(ctx context.Context, rc formats.RemoteContext, p formats.Path, _ string) (*http.Request, error) {
	if rc.Upstream == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "pypi: the remote has no upstream URL")
	}
	var u *url.URL
	var err error
	accept := ""
	if project, ok := pageOf(p.Path); ok {
		u, err = upstreamurl.Dir(rc.Upstream, project)
		accept = pageAccept
	} else if _, _, ok := remoteFile(p.Path); ok {
		u, err = upstreamurl.Path(rc.Upstream, p.Path)
	} else if _, ok := provenanceOf(p.Path); ok {
		u, err = upstreamurl.Path(rc.Upstream, p.Path)
		accept = mediaProvenance
	} else {
		return nil, errs.E(errs.NotFound, errs.CodeNotFound, "The upstream of a PyPI remote is asked for project pages and their files only.")
	}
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

// isPageType reports whether t is a media type an upstream's project page may come in (PEP 691): JSON of version 1 and the two HTML
// types.
func isPageType(t string) bool {
	switch t {
	case index.MediaJSON, index.MediaLatestJSON, index.MediaHTML, index.MediaLatestHTML, index.MediaTextHTML:
		return true
	}
	return false
}

// AcceptResponse refuses a page of another type before a byte is stored (R-PYPI-013): an upstream that answers a project page with
// anything but the simple API's JSON or HTML is no simple index, 502 upstream_error. A page without a type is read by PrepareFill.
func (remoteAdapter) AcceptResponse(p formats.Path, resp *http.Response) error {
	project, page := pageOf(p.Path)
	if !page || resp.StatusCode != http.StatusOK {
		return nil
	}
	ct := resp.Header.Get("Content-Type")
	if ct == "" {
		return nil
	}
	if t, _, err := mime.ParseMediaType(ct); err == nil && isPageType(strings.ToLower(t)) {
		return nil
	}
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream answered the page of "+project+" with "+ct+
		", which is no page of a simple index.")
}

// ExpectsType declares the simple API's types for a page, among them text/html, which the default block list holds
// (repositories-and-proxy.md R-REPO-042), and the integrity API's for a provenance; a file's types are no web page.
func (remoteAdapter) ExpectsType(p formats.Path, mediaType string) bool {
	t := strings.ToLower(mediaType)
	if _, page := pageOf(p.Path); page {
		return isPageType(t)
	}
	if _, ok := provenanceOf(p.Path); ok {
		return t == mediaProvenance || t == "application/json"
	}
	switch t {
	case "application/octet-stream", "binary/octet-stream", "application/zip", "application/x-zip-compressed", "application/gzip",
		"application/x-gzip", "application/x-tar", "text/plain":
		_, _, ok := remoteFile(p.Path)
		return ok
	}
	return false
}

// PrepareFill reads a fetched project page before anything is stored (R-PYPI-013): a body that is no page of a simple index, or one of
// an API version above 1, is 502 upstream_error and the stored page stays. Each file of the project the page lists is recorded in the
// URL map at its canonical path with its address resolved against the page's, and a wheel's core metadata at `<file>.metadata` beside it
// (PEP 658) where the page announces one; a link whose name is no wheel or sdist of the project is left out (an egg, an .exe, another
// project's name), as pip skips it. A file's provenance is recorded at `<file>.provenance` where the entry names one (R-PYPI-029). A
// fetched provenance is held to its bound and its form before it is stored (prepareProvenance). The files with their yanks go to OnFill
// (pageFill, Q-PYPI-63).
func (remoteAdapter) PrepareFill(ctx context.Context, rc formats.RemoteContext, p formats.Path, _ string, body io.ReaderAt, size int64) (formats.Prepared, error) {
	if _, ok := provenanceOf(p.Path); ok {
		return formats.Prepared{}, prepareProvenance(p.Path, body, size)
	}
	project, ok := pageOf(p.Path)
	if !ok {
		return formats.Prepared{}, errs.E(errs.Internal, errs.CodeInternal, "pypi: a remote fills project pages and provenances only")
	}
	if size > MaxDocumentBytes {
		return formats.Prepared{}, pageRefused(project, untrusted.TooLarge("it is larger than 64 MiB",
			errs.WithBound(errs.BoundUpstreamDocumentBytes, MaxDocumentBytes, size)))
	}
	doc := make([]byte, size)
	if _, err := body.ReadAt(doc, 0); err != nil && err != io.EOF {
		return formats.Prepared{}, err
	}
	pg, _, err := index.Parse(doc)
	if err != nil {
		return formats.Prepared{}, pageRefused(project, err)
	}
	var base *url.URL
	if rc.Upstream != nil {
		if base, err = upstreamurl.Dir(rc.Upstream, project); err != nil {
			return formats.Prepared{}, err
		}
	}
	var maps []formats.URLMapping
	fill := pageFill{project: project}
	for _, e := range pg.Files {
		if _, err := dist.ParseFor(e.Filename, project); err != nil || strings.Contains(e.Filename, "/") {
			continue
		}
		fill.files = append(fill.files, e)
		u, err := url.Parse(e.URL)
		if err != nil {
			continue
		}
		if base != nil {
			u = base.ResolveReference(u)
		}
		if !u.IsAbs() {
			continue
		}
		maps = append(maps, formats.URLMapping{Path: formats.Path{Path: FilePath(project, e.Filename)}, Upstream: u.String()})
		if e.CoreMetadata != "" {
			maps = append(maps, formats.URLMapping{Path: formats.Path{Path: MetadataPath(project, e.Filename)}, Upstream: u.String() + suffixMetadata})
		}
		if pu, ok := provenanceURL(base, e.Provenance); ok {
			maps = append(maps, formats.URLMapping{Path: formats.Path{Path: ProvenancePath(project, e.Filename)}, Upstream: pu})
		}
	}
	if err := workmem.Hold(ctx, fill.cost()); err != nil {
		return formats.Prepared{}, err
	}
	return formats.Prepared{Mappings: maps, Data: fill}, nil
}

// provenanceURL resolves the provenance an entry names against the page's address; ok is false for none and for one that is no absolute
// URL then.
func provenanceURL(base *url.URL, raw string) (string, bool) {
	if raw == "" {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", false
	}
	if base != nil {
		u = base.ResolveReference(u)
	}
	return u.String(), u.IsAbs()
}

// prepareProvenance holds a fetched provenance to the bound of an upload's attestations and to PEP 740's form, an object of version 1
// with attestation_bundles, before it is stored (R-PYPI-029): anything else is 502 upstream_error and the stored copy stays.
func prepareProvenance(path string, body io.ReaderAt, size int64) error {
	file := pathBase(strings.TrimSuffix(path, suffixProvenance))
	if size > maxProvenanceBytes {
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's provenance of "+file+" is larger than 256 KiB.",
			errs.WithBound(errs.BoundProvenanceBytes, maxProvenanceBytes, size))
	}
	doc := make([]byte, size)
	if _, err := body.ReadAt(doc, 0); err != nil && err != io.EOF {
		return err
	}
	var obj struct {
		Version int               `json:"version"`
		Bundles []json.RawMessage `json:"attestation_bundles"`
	}
	if err := untrusted.UnmarshalJSON(doc, untrusted.Limits{}, &obj); err != nil || obj.Version != 1 || obj.Bundles == nil {
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's provenance of "+file+" is no provenance object of PEP 740.", errs.WithCause(err))
	}
	return nil
}

// pageRefused is the 502 of an upstream's page that err refuses: in Quader's name for a page past a bound, whose mark a failed download
// reads (remote-curation.md R-CUR-034), else that of an answer that is no project page.
func pageRefused(project string, err error) error {
	if e, ok := errs.As(err); ok && untrusted.IsTooLarge(err) {
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "Quader does not read the upstream's page of "+project+": "+e.Detail+".", errs.WithCause(err))
	}
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's page of "+project+" is no page of a simple index: "+err.Error()+".", errs.WithCause(err))
}

// OnFill keeps the engine's order of fetches, records the page's yanks on the versions the remote holds (recordPageYanks, Q-PYPI-63)
// and tells the merges of virtual repositories that the project's page changed (R-REPO-020). The page itself is read at each request,
// so no row describes it. A page older than the stored one, which the engine keeps, changes no row.
func (remoteAdapter) OnFill(ctx context.Context, tx formats.Tx, ev formats.FillEvent) (formats.FillDecision, error) {
	project, ok := pageOf(ev.Path.Path)
	if !ok || ev.Packages == nil {
		return formats.FillByFetchTime, nil
	}
	if pf, ok := ev.Prepared.Data.(pageFill); ok && (ev.StoredAt.IsZero() || !ev.StoredAt.After(ev.FetchedAt)) {
		st, err := portOf(ev.Data)
		if err != nil {
			return formats.FillByFetchTime, err
		}
		if err := recordPageYanks(ctx, tx, st, ev.Packages, ev.Repo, pf); err != nil {
			return formats.FillByFetchTime, err
		}
	}
	return formats.FillByFetchTime, ev.Packages.Notify(catalog.MetadataChangedArea, catalog.PackageChanged(ev.Repo.ID, project))
}

// Rewrite renders a stored upstream page as Quader's in the form it came in (R-PYPI-006, Q-PYPI-6): the project's files with their
// relative addresses below the serving repository, a provenance at the serving repository's absolute address (R-PYPI-028), every upstream
// address gone. A provenance passes as it is stored.
func (remoteAdapter) Rewrite(_ context.Context, _ formats.RemoteContext, p formats.Path, doc []byte, links formats.LinkBuilder) ([]byte, error) {
	project, ok := pageOf(p.Path)
	if !ok {
		return doc, nil
	}
	pg, form, err := upstreamPage(doc, project, links)
	if err != nil {
		return nil, err
	}
	return pg.Render(form), nil
}

// upstreamPage reads a stored upstream page into the model of Quader's page (R-PYPI-006, R-PYPI-007): the project's files, each at its
// relative address, with the facts the upstream gave it (hash, size, upload time, Requires-Python, yank, core metadata), in the
// upstream's order; the versions are those of the files, as the client spelled them in the file names. A link whose name is no wheel or
// sdist of the project is left out. A file whose entry names a provenance names it at links' absolute address of `<file>.provenance`
// (R-PYPI-028, R-PYPI-029); without links (a read that renders no page, a virtual's merge) it names that path in the repository, which
// a virtual's handler makes absolute on its own address.
func upstreamPage(doc []byte, project string, links formats.LinkBuilder) (index.Page, index.Form, error) {
	up, form, err := index.Parse(doc)
	if err != nil {
		return index.Page{}, 0, pageRefused(project, err)
	}
	pg := index.Page{Name: project, Files: make([]index.File, 0, len(up.Files))}
	seen, versions := make(map[string]bool, len(up.Files)), map[string]bool{}
	for _, f := range up.Files {
		d, err := dist.ParseFor(f.Filename, project)
		if err != nil || strings.Contains(f.Filename, "/") || seen[f.Filename] {
			continue
		}
		seen[f.Filename] = true
		f.URL = index.FileURL(project, f.Filename)
		switch {
		case f.Provenance == "":
		case links != nil:
			f.Provenance = links.Path(ProvenancePath(project, f.Filename))
		default:
			f.Provenance = ProvenancePath(project, f.Filename)
		}
		pg.Files = append(pg.Files, f)
		if v := d.Version.String(); !versions[v] {
			versions[v] = true
			pg.Versions = append(pg.Versions, v)
		}
	}
	return pg, form, nil
}

// BeforeArtifact is the road every file of a remote takes (R-PYPI-013): a file the remote holds is served as it is stored, with the
// digest of its item and no request to the upstream; for any other the project's page is read through the engine (fresh, revalidated
// or fetched, which records the file's address), and its SHA-256 is the digest the fill is held to, the core metadata's for a
// `.metadata`. A file the page does not list, and a core metadata it does not announce, is 404. An entry without a SHA-256 announces
// none (H-3250). The cache view never contacts the upstream and announces nothing.
func (remoteAdapter) BeforeArtifact(ctx context.Context, h formats.Host, rq *formats.Request, p formats.Path) (formats.Digests, error) {
	d, metadata, ok := remoteFile(p.Path)
	if !ok || rq.CacheView {
		return formats.Digests{}, nil
	}
	if it, found, err := h.Remote().Cached(ctx, rq, p); err != nil {
		return formats.Digests{}, err
	} else if found {
		return formats.Digests{SHA256: it.Digests.SHA256}, nil
	}
	doc, err := h.Remote().Metadata(ctx, rq, pagePath(d.Project), "")
	if err != nil {
		return formats.Digests{}, err
	}
	if doc.Status.Negative {
		return formats.Digests{}, notFound(pathBase(p.Path))
	}
	b, err := doc.Bytes(ctx)
	if err != nil {
		return formats.Digests{}, err
	}
	pg, _, err := upstreamPage(b, d.Project, nil)
	if err != nil {
		return formats.Digests{}, err
	}
	name := pathBase(p.Path)
	if metadata {
		name = strings.TrimSuffix(name, suffixMetadata)
	}
	for _, f := range pg.Files {
		if f.Filename != name {
			continue
		}
		sum := f.SHA256
		if metadata {
			if f.CoreMetadata == "" {
				return formats.Digests{}, notFound(pathBase(p.Path))
			}
			sum = f.CoreMetadata
		}
		if sum == "" {
			return formats.Digests{}, nil
		}
		raw, err := hex.DecodeString(sum)
		if err != nil {
			return formats.Digests{}, nil //nolint:nilerr // index.Parse keeps only valid hex; an entry without one announces nothing
		}
		return formats.Digests{SHA256: raw}, nil
	}
	return formats.Digests{}, notFound(pathBase(p.Path))
}

// NamingDocument implements [formats.DocumentNamedArtifacts]: every file and core metadata of a remote lives at the address its
// project's page names (Q-REPO-552).
func (remoteAdapter) NamingDocument(p formats.Path) (formats.Path, bool) {
	d, _, ok := remoteFile(p.Path)
	if !ok {
		return formats.Path{}, false
	}
	return pagePath(d.Project), true
}

// ProbeContent implements [formats.RemoteAdapter]: the probe names the files of a version, which are all of it (R-REPO-065).
func (remoteAdapter) ProbeContent(_ context.Context, _ discover.Upstream, p formats.Probe) ([]discover.Item, error) {
	return formats.ProbeFiles(p), nil
}

// entryPaths are the paths a page's entry adds to its version (R-PYPI-016): the file, and beside a wheel the core metadata the page
// announces with a SHA-256 (PEP 658, PEP 714), which BeforeArtifact holds its fill to. An sdist has none. A download ahead, a probe and
// a mirror pass name a version by these paths, so an installer that reads the announcement finds the `.metadata` stored.
func entryPaths(project string, f index.File) []formats.Path {
	out := []formats.Path{{Path: FilePath(project, f.Filename)}}
	if d, err := dist.ParseFor(f.Filename, project); err == nil && d.Kind == dist.Wheel && f.CoreMetadata != "" {
		out = append(out, formats.Path{Path: MetadataPath(project, f.Filename)})
	}
	return out
}

// canonicalOf is the canonical form of a file's version (R-PYPI-004), "" for a file name that is none of the project's.
func canonicalOf(project, filename string) string {
	d, err := dist.ParseFor(filename, project)
	if err != nil {
		return ""
	}
	return d.Version.Canonical()
}

// versionCanon is the format's version canon (remote-curation.md R-CUR-006): PEP 440's normal form without trailing zeros, the form a
// version row is keyed by (Q-PYPI-3).
type versionCanon struct{}

// Canonical implements [catalog.VersionCanon].
func (versionCanon) Canonical(v string) (string, bool) {
	pv, err := pep440.Parse(strings.TrimSpace(v))
	if err != nil {
		return "", false
	}
	return pv.Canonical(), true
}
