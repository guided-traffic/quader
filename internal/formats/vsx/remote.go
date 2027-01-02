package vsx

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/upstreamurl"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The class remote (R-VSX-012 to R-VSX-016): a remote reads an Open VSX registry's REST API below its URL, never its gallery. The engine
// owns the periods, the collapsing of fetches, the negative cache, the circuit, the credential and the redirect rules (a .vsix of
// open-vsx.org answers 302 to its content host, an extra host of the preset that receives no credential); this adapter is what Open VSX
// adds.
//
//	api/<ns>/<ext>                     ─▶ a document of the metadata period, an absence of the negative period; OnFill: the extension's row
//	api/v2/-/query/<ns>/<ext>/<offset> ─▶ the upstream's api/v2/-/query?…&includeAllVersions=true&size=100&offset=<offset>; PrepareFill:
//	                                      every file's address a row of the URL map; OnFill: the versions' rows (documents.go)
//	a .vsix                            ─▶ BeforeArtifact: the version listed, its .sha256, .sigzip and key stored ─▶ one fetch, held to the
//	                                      .sha256 whatever the checksum policy ─▶ InspectFill: identity and signature ─▶ OnCommit (fill.go)

// The defaults of a remote's periods: open-vsx.org's own max-age of a version list [V-live: cache-control public, max-age=600], and an
// absence remembered five minutes, so that an editor's update check of every installed extension stays cheap.
const (
	remoteMetadataTTL = 600
	remoteNotFoundTTL = 300
)

// remoteFacts are the descriptor rows of the class remote (R-VSX-001, R-VSX-012 to R-VSX-016).
func remoteFacts(d *formats.Descriptor) {
	metadataTTL, notFoundTTL := remoteMetadataTTL, remoteNotFoundTTL
	d.Classes = append(d.Classes, formats.Remote)
	// A .vsix is answered from the remote engine's answer, so the remote can pass it through (R-REPO-044, Q-REPO-595); a file inside one
	// is read from the stored .vsix alone (storedVSIX).
	d.PassThrough = true
	d.UpstreamPresets = upstreamPresets()
	// The connection test asks the registry's search with the remote's credential, which every Open VSX answers to a caller that may
	// read it and a Quader repository answers itself, so the stage Credential judges the credential (R-VSX-017, Q-VSX-109).
	d.ProbePath = probeSearch
	d.DefaultMetadataTTLSeconds, d.DefaultNotFoundTTLSeconds = &metadataTTL, &notFoundTTL
	d.MaxDocumentBytes = maxAnswerBytes
	// The .sha256 the version lists binds the fill whatever the checksum policy (R-VSX-014): ovsx checks it too [V-doc].
	d.ChecksumAlwaysVerified, d.VerifyAnnouncedDigests = true, true
	// A redirect leads to the upstream's host or an extra host, nowhere else (Q-VSX-9661): open-vsx.org's files lie on the one the preset names.
	d.RedirectsHeldToHosts = true
	// A HEAD of a .vsix names that file of one version and platform without its bytes (R-REPO-065).
	d.Probes = []formats.ProbeRoute{
		{Route: routeFile, Method: http.MethodHead, What: "a HEAD of a version's universal .vsix", File: true},
		{Route: routeTargetFile, Method: http.MethodHead, What: "a HEAD of a version's .vsix of one target platform", File: true},
	}
	d.Catalogue = formats.CatalogueDeclaration{Lookup: true, Search: true, NoLevels: noLevels}
	d.VersionCanon = versionCanon{}
	// The .vsix of one platform that a caller fetches for a version (R-OPS-049).
	d.DownloadUnit = formats.DownloadUnitVersion
	// A page's fill writes the versions' rows, which the cache's cleanup takes with the page (DropDocumentRows).
	d.DocumentRows = true
	// A fill of a document raises no package row, so it signals the merges of virtual repositories itself (R-REPO-020).
	d.NotifyAreas = []string{catalog.MetadataChangedArea}
}

// Remote returns the format's remote adapter.
func (f *Format) Remote() formats.RemoteAdapter { return remoteAdapter{f: f} }

type remoteAdapter struct {
	formats.RemoteBase
	f *Format
}

var (
	_ formats.RemoteAdapter       = remoteAdapter{}
	_ formats.VersionLister       = remoteAdapter{}
	_ formats.DocumentRowsDropper = remoteAdapter{}
)

// UpstreamRequest maps a stored path to the upstream's request (R-VSX-012): a page of versions to the version list's query, every other
// path to the same path below the upstream's URL. A file's address is the URL map's row its page recorded where there is one, which keeps
// the upstream's spelling of the ID.
func (remoteAdapter) UpstreamRequest(ctx context.Context, rc formats.RemoteContext, p formats.Path, _ string) (*http.Request, error) {
	if rc.Upstream == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "vsx: the remote has no upstream URL")
	}
	target, query, accept := p.Path, url.Values(nil), ""
	switch {
	case p.Folder:
		return nil, notUpstreamPath()
	case isDocument(p):
		accept = mediaJSON
	case isPage(p):
		e, offset, _ := parsePage(p.Path)
		target, accept = pathQueryV2, mediaJSON
		query = url.Values{
			"namespaceName": {e.ns}, "extensionName": {e.name}, "includeAllVersions": {"true"},
			"size": {strconv.Itoa(pageSize)}, "offset": {strconv.Itoa(offset)},
		}
	case isStoredFile(p) || isKey(p):
	case isUUIDQuery(p):
		target, accept, query = pathQueryV2, mediaJSON, uuidQuery(p)
	default:
		return nil, notUpstreamPath()
	}
	u, err := upstreamurl.Path(rc.Upstream, target)
	if err != nil {
		return nil, err
	}
	u.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	return req, nil
}

func isDocument(p formats.Path) bool { _, ok := parseDocument(p.Path); return ok }
func isPage(p formats.Path) bool     { _, _, ok := parsePage(p.Path); return ok }
func isKey(p formats.Path) bool      { _, ok := parseKey(p.Path); return ok }
func isStoredFile(p formats.Path) bool {
	_, ok := parseStored(p.Path)
	return ok
}

// isJSON tells the documents that are JSON answers of the upstream.
func isJSON(p formats.Path) bool { return isDocument(p) || isPage(p) || isUUIDQuery(p) }

// isSmall tells the documents that are a line or a block: a .sha256 and a key.
func isSmall(p formats.Path) bool {
	if isKey(p) {
		return true
	}
	l, ok := parseStored(p.Path)
	return ok && l.kind == fileSHA256
}

// notUpstreamPath refuses a path the protocol has no upstream address for.
func notUpstreamPath() error {
	return errs.E(errs.NotFound, errs.CodeNotFound,
		"The upstream of a VS Code extension remote is asked for extensions' documents, their versions' files and keys only.")
}

// documentTooLarge is the 502 of an upstream document of n bytes above its bound: nothing is stored, the stored copy stays. n is its
// Content-Length or the size fetched. The bound is Quader's, which a download names as Quader's and does not retry (remote-curation.md
// R-CUR-034).
func documentTooLarge(limit, n int64) error {
	key := errs.BoundJSONDocumentBytes
	if limit == maxFileDocBytes {
		key = errs.BoundChecksumOrKeyBytes
	}
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge,
		"The upstream's document is larger than "+strconv.FormatInt(limit>>10, 10)+" KiB, the most a VS Code extension remote reads; the "+
			"copy it stored before, if any, is served.", errs.WithBound(key, limit, n))
}

// AcceptResponse refuses a document that announces more than its bound before a byte is read.
func (remoteAdapter) AcceptResponse(p formats.Path, resp *http.Response) error {
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	switch {
	case isJSON(p) && resp.ContentLength > maxAnswerBytes:
		return documentTooLarge(maxAnswerBytes, resp.ContentLength)
	case isSmall(p) && resp.ContentLength > maxFileDocBytes:
		return documentTooLarge(maxFileDocBytes, resp.ContentLength)
	}
	return nil
}

// ExpectsType declares the protocol's types, so that a web page in their place is seen as one: JSON for a document, a zip for a .vsix and
// a .sigzip, a text for a .sha256 and a key, and the bytes a store serves any of them as.
func (remoteAdapter) ExpectsType(p formats.Path, mediaType string) bool {
	t := strings.ToLower(strings.TrimSpace(strings.Split(mediaType, ";")[0]))
	if t == "application/octet-stream" || t == "binary/octet-stream" {
		return true
	}
	if isJSON(p) {
		return t == mediaJSON || t == "text/json" || t == "text/plain"
	}
	if isKey(p) {
		return t == "text/plain" || t == "application/x-pem-file" || t == "application/pkix-key"
	}
	l, ok := parseStored(p.Path)
	if !ok {
		return false
	}
	switch {
	case l.kind == fileSHA256:
		return t == "text/plain"
	case l.kind == fileSigzip:
		return t == "application/zip" || t == "application/x-zip-compressed"
	case l.kind.versionDocument():
		return documentType(l.kind, t)
	}
	return t == "application/zip" || t == "application/x-zip-compressed" || t == "application/vsix" ||
		t == "application/vnd.microsoft.visualstudio.extension"
}

// docFill is an extension's document's fill data.
type docFill struct {
	ext extension
	row rows.Extension
}

// pageFill is a page's fill data: the extension, the page's path, and what the page says of the extension and of each version; whole
// when the page is the first and lists every version the upstream offers.
type pageFill struct {
	ext      extension
	path     string
	row      rows.Extension
	versions []rows.Version
	whole    bool
}

// PrepareFill reads a fetched document before it is stored: a JSON document that is none of its path's is 502 and the copy stored before
// stays, a .sha256 that holds no SHA-256 likewise. A page's files become rows of the URL map, the addresses the upstream names them by
// (R-REPO-043). The parse's work memory is charged to the replica's memory guard first.
func (remoteAdapter) PrepareFill(ctx context.Context, _ formats.RemoteContext, p formats.Path, _ string, body io.ReaderAt, size int64) (formats.Prepared, error) {
	switch {
	case isJSON(p) && size > maxAnswerBytes:
		return formats.Prepared{}, documentTooLarge(maxAnswerBytes, size)
	case isSmall(p) && size > maxFileDocBytes:
		return formats.Prepared{}, documentTooLarge(maxFileDocBytes, size)
	case !isJSON(p) && !isSmall(p):
		return formats.Prepared{}, nil
	}
	release, err := workmem.Charge(ctx, 3*size)
	if err != nil {
		return formats.Prepared{}, err
	}
	defer release()
	doc := make([]byte, size)
	if _, err := body.ReadAt(doc, 0); err != nil && err != io.EOF {
		return formats.Prepared{}, err
	}
	if e, ok := parseDocument(p.Path); ok {
		o, err := readObject(e, doc)
		if err != nil {
			return formats.Prepared{}, err
		}
		fill := &docFill{ext: e, row: o.extensionRow(e)}
		if err := workmem.Hold(ctx, extensionCost(fill.row)); err != nil {
			return formats.Prepared{}, err
		}
		return formats.Prepared{Data: fill}, nil
	}
	if e, offset, ok := parsePage(p.Path); ok {
		return preparePage(ctx, e, offset, p.Path, doc)
	}
	if l, ok := parseStored(p.Path); ok && l.kind == fileSHA256 {
		if _, ok := readSHA256(doc); !ok {
			return formats.Prepared{}, notADocument(".sha256 of "+l.ext.id()+" "+l.version, nil)
		}
	}
	return formats.Prepared{}, nil
}

// preparePage reads a page of versions into its rows and the URL map's rows of its files.
func preparePage(ctx context.Context, e extension, offset int, path string, doc []byte) (formats.Prepared, error) {
	pg, err := readPage(e, offset, doc)
	if err != nil {
		return formats.Prepared{}, err
	}
	fill := &pageFill{
		ext: e, path: path, row: rows.Extension{Folded: e.id(), Namespace: e.ns, Name: e.name},
		whole: offset == 0 && len(pg.Extensions) >= pg.TotalSize,
	}
	var maps []formats.URLMapping
	for i, o := range pg.Extensions {
		if i == 0 {
			fill.row = o.extensionRow(e)
		}
		fill.versions = append(fill.versions, o.versionRow(path))
		l := o.location(e)
		for _, kind := range fileKinds() {
			if u := o.Files[kind.upstreamFile()]; u != "" {
				maps = append(maps, formats.URLMapping{Path: formats.Path{Path: l.as(kind).stored()}, Upstream: u})
			}
		}
	}
	slices.SortFunc(maps, func(a, b formats.URLMapping) int { return strings.Compare(a.Path.Path, b.Path.Path) })
	if err := workmem.Hold(ctx, fill.cost()); err != nil {
		return formats.Prepared{}, err
	}
	return formats.Prepared{Mappings: maps, Data: fill}, nil
}

// rowCost is what the row of an extension or of a version costs beside its texts.
const rowCost = 384

func extensionCost(x rows.Extension) int64 {
	return rowCost + int64(len(x.Folded)+len(x.Namespace)+len(x.Name)+len(x.DisplayName)+len(x.Facts))
}

// cost is what a page's rows weigh, which its fill holds until its commit (Q-ARCH-1566).
func (f *pageFill) cost() int64 {
	n := extensionCost(f.row) + rowCost*int64(len(f.versions))
	for i := range f.versions {
		v := &f.versions[i]
		n += int64(len(v.Version)+len(v.Platform)+len(v.SortKey)+len(v.Engine)+len(v.KeyID)) + workmem.Texts(v.Dependencies) + workmem.Texts(v.Pack)
	}
	return n
}

// OnFill writes what a document says into the rows (R-VSX-013): an extension's document its row, a page the rows of the versions it names,
// and a key the check of the signatures that waited for it (Q-VSX-70).
// A fetch older than the stored copy records nothing, as the engine keeps the newer (R-REPO-026). A document whose bytes changed is
// announced to the merges of virtual repositories (R-REPO-020).
func (remoteAdapter) OnFill(ctx context.Context, tx formats.Tx, ev formats.FillEvent) (formats.FillDecision, error) {
	if ev.StoredAt.After(ev.FetchedAt) {
		return formats.FillByFetchTime, nil
	}
	if id, ok := parseKey(ev.Path.Path); ok {
		return formats.FillByFetchTime, keyStored(ctx, tx, ev, id)
	}
	var name string
	switch fill := ev.Prepared.Data.(type) {
	case *docFill:
		st, err := portOf(ev.Data)
		if err != nil {
			return formats.FillByFetchTime, err
		}
		if err := st.MirrorExtension(ctx, tx, ev.Repo.ID, fill.row); err != nil {
			return formats.FillByFetchTime, err
		}
		name = fill.ext.id()
	case *pageFill:
		st, err := portOf(ev.Data)
		if err != nil {
			return formats.FillByFetchTime, err
		}
		if err := st.MirrorPage(ctx, tx, ev.Repo.ID, fill.row, fill.path, fill.versions); err != nil {
			return formats.FillByFetchTime, err
		}
		name = fill.ext.id()
	default:
		return formats.FillByFetchTime, nil
	}
	if ev.Packages == nil || ev.Digest == ev.StoredDigest {
		return formats.FillByFetchTime, nil
	}
	return formats.FillByFetchTime, ev.Packages.Notify(catalog.MetadataChangedArea, catalog.PackageChanged(ev.Repo.ID, name))
}

// keyStored hands a key whose bytes the fill stores for the first time, or changed, to the data port, which makes the signatures that
// read No key for want of it due again (Q-VSX-70); a revalidation that kept the same bytes changes nothing.
func keyStored(ctx context.Context, tx formats.Tx, ev formats.FillEvent, id string) error {
	if ev.Digest == ev.StoredDigest {
		return nil
	}
	st, err := portOf(ev.Data)
	if err != nil {
		return err
	}
	return st.KeyStored(ctx, tx, ev.Repo.ID, id)
}

// Rewrite returns the stored document unchanged: the documents a remote serves as they came (a .sha256, a .sigzip, a key) hold no address
// of the upstream, and the handlers render Open VSX's other answers from the rows (render.go, restrender.go).
func (remoteAdapter) Rewrite(_ context.Context, _ formats.RemoteContext, _ formats.Path, doc []byte, _ formats.LinkBuilder) ([]byte, error) {
	return doc, nil
}

// ListedVersions implements [formats.VersionLister] (R-REPO-079): a page of versions names the versions it lists; the one page of an
// extension of at most 100 versions and platforms speaks for every version, any other page for none but its own.
func (remoteAdapter) ListedVersions(_ formats.Path, _ string, data any) (formats.VersionListing, bool) {
	fill, ok := data.(*pageFill)
	if !ok || len(fill.versions) == 0 {
		return formats.VersionListing{}, false
	}
	var vs []string
	for _, v := range fill.versions {
		if !slices.Contains(vs, v.Version) {
			vs = append(vs, v.Version)
		}
	}
	return formats.VersionListing{Packages: []formats.ListedPackage{{Name: fill.ext.id(), Versions: vs}}, Partial: !fill.whole}, true
}

// DeletedVersions implements [formats.VersionLister]: the upstream's 404 of an extension's document is the extension's deletion.
func (remoteAdapter) DeletedVersions(p formats.Path, _ string) (string, string, bool) {
	e, ok := parseDocument(p.Path)
	return e.id(), "", ok
}

// DropDocumentRows implements [formats.DocumentRowsDropper] (R-STOR-045): the cleanup took pages of versions, and the versions they wrote
// whose .vsix is not stored go with them.
func (remoteAdapter) DropDocumentRows(ctx context.Context, tx formats.Tx, e formats.RemovedDocuments) error {
	var pages []string
	for _, d := range e.Documents {
		if isPage(d.Path) {
			pages = append(pages, d.Path.Path)
		}
	}
	if len(pages) == 0 {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	return st.DropPages(ctx, tx, e.Repo.ID, pages)
}

// ProbeContent implements [formats.RemoteAdapter] (R-REPO-065): a version of one platform is its one .vsix.
func (remoteAdapter) ProbeContent(_ context.Context, _ discover.Upstream, p formats.Probe) ([]discover.Item, error) {
	return formats.ProbeFiles(p), nil
}

// versionCanon is the format's version canon (remote-curation.md R-CUR-006): a version as written, which Open VSX holds once per
// extension; anything Open VSX does not parse is no version.
type versionCanon struct{}

// Canonical implements [catalog.VersionCanon].
func (versionCanon) Canonical(v string) (string, bool) {
	v = strings.TrimSpace(v)
	if !versionSegment(v) || v == aliasLatest || v == aliasPreRelease {
		return "", false
	}
	return v, true
}
