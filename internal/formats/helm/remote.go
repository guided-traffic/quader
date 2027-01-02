package helm

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/helm/index"
	"github.com/guided-traffic/quader/internal/formats/helm/rows"
	"github.com/guided-traffic/quader/internal/formats/helm/version"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/upstreamurl"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The remote class (formats/helm.md R-HELM-013, Q-HELM-13 to Q-HELM-16). The remote engine owns the request path, the freshness, the
// collapsing of fetches, the negative cache and the circuit (repositories-and-proxy.md R-REPO-025 to R-REPO-031); this file is what Helm
// adds to it. The upstream's `index.yaml` is the one document of a remote: it is parsed once, at its fill, into the rows of its entries,
// and every archive and provenance file lives at the address its entry names (the URL map, HELM-P1), checked against the entry's digest.
//
//	GET index.yaml ─▶ the stored upstream index (fresh 600 s) ─▶ <url>index.yaml
//	                  PrepareFill: at most 128 MiB, read chart by chart and charged; URL map charts/<name>/<archive>[.prov] of what changed
//	                  OnFill: their rows written, the rows of entries the upstream dropped deleted, the revision raised
//	                  the handler: Quader's index rendered from the rows (handlers_remote.go)
//	                  remote-cache-cleanup: DropDocumentRows takes every row with the removed index (R-STOR-045)
//	GET charts/<name>/<archive> ─▶ BeforeArtifact: the entry's digest ─▶ the URL map's address, the bytes checked
//	                  OnCommit: the version row (remote_fill.go)

// MaxDocumentBytes bounds the upstream index a remote reads (Q-HELM-3810): the descriptor's MaxDocumentBytes.
const MaxDocumentBytes = index.MaxUpstreamBytes

// The facts of a remote (R-HELM-001, Q-HELM-16): an index is fresh for 600 s, the max-age the measured upstreams send; an archive or a
// `.prov` the index does not name is remembered 1800 s.
const (
	remoteMetadataTTL = 600
	remoteNotFoundTTL = 1800
)

// remoteFacts are the descriptor's rows of the class remote (R-HELM-001).
func remoteFacts(d *formats.Descriptor) {
	metadataTTL, notFoundTTL := remoteMetadataTTL, remoteNotFoundTTL
	d.Classes = append(d.Classes, formats.Remote)
	// A chart's archive is answered from the remote engine's answer and never read back from the store, so the remote can pass it through
	// (R-REPO-044, Q-REPO-595).
	d.PassThrough = true
	d.UpstreamPresets = upstreamPresets()
	// The upstream test reads the index, at most 64 KiB of it (R-HELM-014, Q-HELM-18): a site's page tells itself apart at once.
	d.ProbePath = fileIndex
	d.DefaultMetadataTTLSeconds, d.DefaultNotFoundTTLSeconds = &metadataTTL, &notFoundTTL
	// An entry's digest binds its archive: a fill that disagrees answers 502 and stores nothing (R-HELM-013).
	d.ChecksumAlwaysVerified, d.VerifyAnnouncedDigests = true, true
	d.MaxDocumentBytes = MaxDocumentBytes
	d.NotifyAreas = []string{catalog.MetadataChangedArea}
	// A HEAD of a chart archive names one version; the index is no probe: a HEAD of it would start a fill of up to 128 MiB (Q-HELM-18).
	d.Probes = []formats.ProbeRoute{{Route: routeChartGet, Method: http.MethodHead, What: "a HEAD of a chart archive"}}
	// The upstream catalogue: the lookup by exact name and the search over the rows of the stored index (R-HELM-014, catalogue.go).
	d.Catalogue = formats.CatalogueDeclaration{Lookup: true, Search: true, NoLevels: noLevels}
	d.VersionCanon = versionCanon{}              // the canonical SemVer of R-HELM-004: delivery rules and the catalogue
	d.DownloadUnit = formats.DownloadUnitVersion // an archive and its .prov one caller fetches are one download (R-OPS-049)
	// A remote's fill records the entries of the index; the cache cleanup takes them with the index (storage.md R-STOR-045,
	// remote_store.go DropDocumentRows).
	d.DocumentRows = true
}

// Remote returns the format's remote adapter.
func (f *Format) Remote() formats.RemoteAdapter { return remoteAdapter{f: f} }

// remoteAdapter embeds the defaults of the contract: Helm passes no query through to an upstream.
type remoteAdapter struct {
	formats.RemoteBase
	f *Format
}

var (
	_ formats.RemoteAdapter          = remoteAdapter{}
	_ formats.FillInspector          = remoteAdapter{}
	_ formats.FillStreamer           = remoteAdapter{}
	_ formats.LeadFillInspector      = remoteAdapter{}
	_ formats.FillBinder             = remoteAdapter{}
	_ formats.DocumentNamedArtifacts = remoteAdapter{}
)

// remoteIndexPath is the path a remote stores its upstream's index at.
func remoteIndexPath() formats.Path { return formats.Path{Path: fileIndex} }

// isIndex reports whether p is the index.
func isIndex(p formats.Path) bool { return p.Path == fileIndex && !p.Folder }

// remoteFile reads a canonical path of a remote's file: an archive, or with prov its provenance file.
func remoteFile(p string) (a archive, prov, ok bool) {
	if a, ok := archiveOf(p); ok {
		return a, false, true
	}
	a, ok = provOf(p)
	return a, true, ok
}

// UpstreamRequest maps a stored path to its upstream request: the index is `<url>index.yaml` (Q-HELM-13). An archive's address is the
// URL map's row the index recorded (NamingDocument): the address built here, below the repository's URL, is never asked, as the engine
// answers an archive without a row with 404 after it read the index (HELM-P1).
func (remoteAdapter) UpstreamRequest(ctx context.Context, rc formats.RemoteContext, p formats.Path, _ string) (*http.Request, error) {
	if rc.Upstream == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "helm: the remote has no upstream URL")
	}
	if _, _, ok := remoteFile(p.Path); !ok && !isIndex(p) {
		return nil, errs.E(errs.NotFound, errs.CodeNotFound, "The upstream of a Helm remote is asked for its index and the chart archives it names only.")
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

// indexTooLarge is the 502 of an index of size bytes, above the bound (Q-HELM-3810): nothing is stored, the stored index stays.
// It carries the bound, so a download names its numbers (remote-curation.md R-CUR-034).
func indexTooLarge(size int64) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge,
		"The upstream's index is larger than "+strconv.Itoa(MaxDocumentBytes>>20)+" MiB, the most a Helm remote reads; the index it stored "+
			"before, if any, is served.", errs.WithBound(errs.BoundHelmIndexBytes, MaxDocumentBytes, size))
}

// AcceptResponse refuses an index that announces more than MaxDocumentBytes before a byte is read (Q-HELM-3810); one of unknown length is
// held to the bound as it arrives, by the engine's bound of the document.
func (remoteAdapter) AcceptResponse(p formats.Path, resp *http.Response) error {
	if isIndex(p) && resp.StatusCode == http.StatusOK && resp.ContentLength > MaxDocumentBytes {
		return indexTooLarge(resp.ContentLength)
	}
	return nil
}

// ExpectsType declares the types an upstream serves the index, an archive and a provenance file with: GitHub Pages serves a YAML file as
// application/octet-stream, an index may be JSON, and a provenance file is text. No HTML page is an index.
func (remoteAdapter) ExpectsType(p formats.Path, mediaType string) bool {
	t := strings.ToLower(mediaType)
	if isIndex(p) {
		switch t {
		case "application/yaml", "application/x-yaml", "text/yaml", "text/x-yaml", "application/json", "text/plain", "application/octet-stream":
			return true
		}
		return false
	}
	_, prov, ok := remoteFile(p.Path)
	switch {
	case !ok:
		return false
	case prov:
		return t == "text/plain" || t == "application/pgp-signature" || t == "application/octet-stream"
	}
	switch t {
	case "application/gzip", "application/x-gzip", "application/x-tar", "application/x-compressed-tar", "application/octet-stream":
		return true
	}
	return false
}

// indexFill is the fill's Data: every entry of the upstream's index as its row, for OnFill to write those that changed, and for each
// whether PrepareFill recorded its addresses in the URL map.
type indexFill struct {
	entries []rows.RemoteEntry
	mapped  []bool
	skipped int
}

// PrepareFill reads a fetched upstream index before anything is stored (R-HELM-013, Q-HELM-3810): an index above 128 MiB, or one that is
// no index Helm reads, is 502 and the stored index stays. The work memory is charged to the replica's memory guard first: what the read
// holds here, each parse by index.Read. Each entry becomes its row; an entry whose row changed since the stored index (or
// that has none) records its archive's address and the `.prov` beside it in the URL map, so that a refresh that changed nothing writes
// nothing.
func (remoteAdapter) PrepareFill(ctx context.Context, rc formats.RemoteContext, p formats.Path, _ string, body io.ReaderAt, size int64) (formats.Prepared, error) {
	if !isIndex(p) {
		return formats.Prepared{}, errs.E(errs.Internal, errs.CodeInternal, "helm: a remote fills its index only")
	}
	if size > MaxDocumentBytes {
		return formats.Prepared{}, indexTooLarge(size)
	}
	st, err := portOf(rc.Data)
	if err != nil {
		return formats.Prepared{}, err
	}
	release, err := workmem.Charge(ctx, index.HoldCost(size))
	if err != nil {
		return formats.Prepared{}, err
	}
	defer release()
	up, err := readUpstream(ctx, rc, body, size)
	if err != nil {
		return formats.Prepared{}, err
	}
	stored, err := st.RemoteEntrySums(ctx, nil, rc.Repo.NumericID())
	if err != nil {
		return formats.Prepared{}, err
	}
	fill := &indexFill{entries: make([]rows.RemoteEntry, 0, len(up.Entries)), mapped: make([]bool, len(up.Entries)), skipped: up.Skipped}
	var maps []formats.URLMapping
	for i := range up.Entries {
		e, err := entryRow(&up.Entries[i])
		if err != nil {
			return formats.Prepared{}, err
		}
		fill.entries = append(fill.entries, e)
		if sum, ok := stored[e.Key()]; ok && sum == e.Sum {
			continue
		}
		fill.mapped[i] = true
		archive := ArchivePath(e.Name, e.Display)
		maps = append(maps,
			formats.URLMapping{Path: formats.Path{Path: archive}, Upstream: up.Entries[i].URL},
			formats.URLMapping{Path: formats.Path{Path: archive + suffixProvenance}, Upstream: up.Entries[i].URL + suffixProvenance})
	}
	if err := workmem.Hold(ctx, fill.cost()); err != nil {
		return formats.Prepared{}, err
	}
	return formats.Prepared{Mappings: maps, Data: fill}, nil
}

// entryCost is what the row of an index's entry costs beside its texts.
const entryCost = 256

// cost is what the rows of an index weigh, which its fill holds until its commit (Q-ARCH-1566).
func (f *indexFill) cost() int64 {
	n := entryCost * len(f.entries)
	for i := range f.entries {
		e := &f.entries[i]
		n += len(e.Name) + len(e.Version) + len(e.Display) + len(e.Chart)
	}
	return int64(n)
}

// indexRefusal are the options of the error of an index index.Read refused: its cause, and the bound of Quader's it crossed, if it did
// (remote-curation.md R-CUR-034).
func indexRefusal(err error) []errs.Option {
	opts := []errs.Option{errs.WithCause(err)}
	var b *index.BoundError
	if errors.As(err, &b) {
		opts = append(opts, errs.WithBound(b.Key, b.Limit, b.Value))
	}
	return opts
}

// readUpstream reads and parses the fetched index against the repository's URL; the memory guard's refusal of a parse is returned as it is.
func readUpstream(ctx context.Context, rc formats.RemoteContext, body io.ReaderAt, size int64) (*index.Upstream, error) {
	if rc.Upstream == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "helm: the remote has no upstream URL")
	}
	doc := make([]byte, size)
	if _, err := body.ReadAt(doc, 0); err != nil && err != io.EOF {
		return nil, err
	}
	base, err := upstreamurl.Join(rc.Upstream)
	if err != nil {
		return nil, err
	}
	up, err := index.Read(doc, base, func(n int64) (func(), error) { return workmem.Charge(ctx, n) })
	switch {
	case errors.Is(err, index.ErrUpstream):
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's index.yaml is no chart repository index Helm reads: "+
			strings.TrimPrefix(err.Error(), index.ErrUpstream.Error()+": ")+".", indexRefusal(err)...)
	case err != nil:
		return nil, err
	}
	return up, nil
}

// entryRow is the row of an upstream entry, with the sum of what it holds and of its archive's address.
func entryRow(e *index.UpstreamEntry) (rows.RemoteEntry, error) {
	facts, err := json.Marshal(&e.Chart)
	if err != nil {
		return rows.RemoteEntry{}, err
	}
	r := rows.RemoteEntry{
		Name: e.Chart.Name, Version: e.Version, Display: e.Chart.Version, SHA256: e.SHA256, HasDigest: e.HasDigest, Created: e.Created,
		Chart: facts,
	}
	h := sha256.New()
	for _, s := range []string{r.Name, r.Version, r.Display, e.URL} {
		_, _ = io.WriteString(h, s)
		_, _ = h.Write([]byte{0})
	}
	if r.HasDigest {
		_, _ = h.Write(r.SHA256[:])
	}
	_, _ = h.Write([]byte{0})
	var t [8]byte
	if !r.Created.IsZero() {
		binary.BigEndian.PutUint64(t[:], uint64(r.Created.UnixNano()))
	}
	_, _ = h.Write(t[:])
	_, _ = h.Write(facts)
	copy(r.Sum[:], h.Sum(nil))
	return r, nil
}

// OnFill records the rows of the stored index in the fill's transaction (R-HELM-013): the entries whose row changed are written, those
// the upstream no longer lists deleted, and the repository's revision raised when anything changed, so that Quader's index of the remote
// is rendered anew; a chart whose entries changed is announced to the merges of virtual repositories (R-REPO-020). A fetch older than the
// stored index records nothing, as the engine keeps the newer (R-REPO-026). The rows are read again in the transaction: another
// replica's fill may have committed since PrepareFill read them. Such a fill may have changed a row this fill found unchanged, and so
// recorded no address for: the URL map then holds the other fill's address of the archive. That row is written with a sum no entry has,
// so that the next fill finds it changed and records the address again; until then an archive fetched from the other address is held to
// this entry's digest (the 502 of a mismatch, Q-HELM-34).
func (a remoteAdapter) OnFill(ctx context.Context, tx formats.Tx, ev formats.FillEvent) (formats.FillDecision, error) {
	fill, ok := ev.Prepared.Data.(*indexFill)
	if !ok || !isIndex(ev.Path) || ev.StoredAt.After(ev.FetchedAt) {
		return formats.FillByFetchTime, nil
	}
	st, err := portOf(ev.Data)
	if err != nil {
		return formats.FillByFetchTime, err
	}
	stored, err := st.RemoteEntrySums(ctx, tx, ev.Repo.ID)
	if err != nil {
		return formats.FillByFetchTime, err
	}
	changed := map[string]bool{}
	var put []rows.RemoteEntry
	for i, e := range fill.entries {
		k := e.Key()
		if sum, ok := stored[k]; !ok || sum != e.Sum {
			if !fill.mapped[i] {
				e.Sum = [32]byte{}
			}
			put = append(put, e)
			changed[e.Name] = true
		}
		delete(stored, k)
	}
	drop := make([]rows.EntryKey, 0, len(stored))
	for k := range stored {
		drop = append(drop, k)
		changed[k.Name] = true
	}
	if len(put) > 0 {
		if err := st.PutRemoteEntries(ctx, tx, ev.Repo.ID, put); err != nil {
			return formats.FillByFetchTime, err
		}
	}
	if len(drop) > 0 {
		if err := st.DropRemoteEntries(ctx, tx, ev.Repo.ID, drop); err != nil {
			return formats.FillByFetchTime, err
		}
	}
	if len(changed) == 0 {
		return formats.FillByFetchTime, nil
	}
	if _, err := st.RaiseRevision(ctx, tx, ev.Repo.ID); err != nil {
		return formats.FillByFetchTime, err
	}
	if ev.Packages == nil {
		return formats.FillByFetchTime, nil
	}
	for name := range changed {
		if err := ev.Packages.Notify(catalog.MetadataChangedArea, catalog.PackageChanged(ev.Repo.ID, name)); err != nil {
			return formats.FillByFetchTime, err
		}
	}
	return formats.FillByFetchTime, nil
}

// DropDocumentRows implements [formats.DocumentRowsDropper]: the cache cleanup that removes the stored upstream index takes its rows,
// in the cleanup's transaction (storage.md R-STOR-045, Q-STOR-787). Every entry goes, the revision is raised so that Quader's index of
// the remote is rendered anew from the versions the remote stored, which stay, and each chart is announced to the merges of virtual
// repositories (R-REPO-020). The index is the remote's one document: any other path recorded no row.
func (a remoteAdapter) DropDocumentRows(ctx context.Context, tx formats.Tx, e formats.RemovedDocuments) error {
	if !slices.ContainsFunc(e.Documents, func(d formats.RemovedDocument) bool { return isIndex(d.Path) }) {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	stored, err := st.RemoteEntrySums(ctx, tx, e.Repo.ID)
	if err != nil || len(stored) == 0 {
		return err
	}
	drop := make([]rows.EntryKey, 0, len(stored))
	names := map[string]bool{}
	for k := range stored {
		drop = append(drop, k)
		names[k.Name] = true
	}
	if err := st.DropRemoteEntries(ctx, tx, e.Repo.ID, drop); err != nil {
		return err
	}
	if _, err := st.RaiseRevision(ctx, tx, e.Repo.ID); err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(names)) {
		if err := e.Packages.Notify(catalog.MetadataChangedArea, catalog.PackageChanged(e.Repo.ID, name)); err != nil {
			return err
		}
	}
	return nil
}

// Rewrite returns the stored upstream index unchanged: it is never served. Quader's index of a remote is rendered from its rows
// (handlers_remote.go, Q-HELM-13).
func (remoteAdapter) Rewrite(_ context.Context, _ formats.RemoteContext, _ formats.Path, doc []byte, _ formats.LinkBuilder) ([]byte, error) {
	return doc, nil
}

// BeforeArtifact is the road every archive and provenance file of a remote takes (R-HELM-013): a file the remote holds is served as it
// is stored, with the digest of its item and no request to the upstream; for any other the index is read through the engine (fresh,
// revalidated or fetched, which records the file's address), and the entry's digest is the one an archive's fill is held to. A version
// the index does not list is 404, its archive and its `.prov`; but while the remote holds the archive, its `.prov` is asked for at the
// address the index last named, which the URL map keeps (Q-HELM-15280). An entry without a digest announces none (H-3300), nor does a
// `.prov`, which names the archive's digest itself and is held to it under the checksum policy require (heldProvenance); with that policy
// the `.prov` of an entry without a digest is refused before it is asked for, as its archive is. The cache view never contacts the
// upstream and announces nothing.
func (remoteAdapter) BeforeArtifact(ctx context.Context, h formats.Host, rq *formats.Request, p formats.Path) (formats.Digests, error) {
	a, prov, ok := remoteFile(p.Path)
	if !ok || rq.CacheView {
		return formats.Digests{}, nil
	}
	if it, found, err := h.Remote().Cached(ctx, rq, p); err != nil {
		return formats.Digests{}, err
	} else if found {
		return formats.Digests{SHA256: it.Digests.SHA256}, nil
	}
	e, found, err := listedEntry(ctx, h, rq, a)
	switch {
	case err != nil:
		return formats.Digests{}, err
	case !found:
		return formats.Digests{}, droppedFile(ctx, h, rq, a, prov, p)
	case prov && !e.HasDigest && requiresDigest(formats.RemoteContext{Repo: rq.Repo}):
		return formats.Digests{}, errs.E(errs.UpstreamFailed, errs.CodeUpstreamDigestMissing, "The checksum policy of the remote requires a "+
			"SHA-256 the upstream announces, and its index names none for the chart, so Quader did not ask for the file.")
	case prov || !e.HasDigest:
		return formats.Digests{}, nil
	}
	return formats.Digests{SHA256: e.SHA256[:]}, nil
}

// droppedFile decides a file of a version the index does not list: nil for the provenance file of an archive the remote holds, which the
// engine then asks for at its recorded address, else the 404.
func droppedFile(ctx context.Context, h formats.Host, rq *formats.Request, a archive, prov bool, p formats.Path) error {
	if prov {
		st, err := hostPort(h)
		if err != nil {
			return err
		}
		if _, held, err := heldArchive(ctx, st, rq.RepoRef().ID, a); err != nil || held {
			return err
		}
	}
	return notFound(pathBase(p.Path))
}

// listedEntry reads the index through the engine and the row of the archive's version; found is false for a version the index does not
// list, or lists under another spelling (the archive's name is the version as its entry writes it).
func listedEntry(ctx context.Context, h formats.Host, rq *formats.Request, a archive) (rows.RemoteEntry, bool, error) {
	doc, err := h.Remote().Metadata(ctx, rq, remoteIndexPath(), "")
	if err != nil {
		return rows.RemoteEntry{}, false, err
	}
	if doc.Status.Negative {
		return rows.RemoteEntry{}, false, nil
	}
	st, err := hostPort(h)
	if err != nil {
		return rows.RemoteEntry{}, false, err
	}
	e, found, err := st.RemoteEntry(ctx, nil, rq.RepoRef().ID, a.name, canonical(a.version))
	if err != nil || !found || e.Display != a.version {
		return rows.RemoteEntry{}, false, err
	}
	return e, true, nil
}

// NamingDocument implements [formats.DocumentNamedArtifacts]: every archive and provenance file of a remote lives at the address the
// index names (Q-HELM-15, HELM-P1).
func (remoteAdapter) NamingDocument(p formats.Path) (formats.Path, bool) {
	if _, _, ok := remoteFile(p.Path); !ok {
		return formats.Path{}, false
	}
	return remoteIndexPath(), true
}

// ProbeContent implements [formats.RemoteAdapter]: the probe names the files of a version, which are all of it (R-REPO-065).
func (remoteAdapter) ProbeContent(_ context.Context, _ discover.Upstream, p formats.Probe) ([]discover.Item, error) {
	return formats.ProbeFiles(p), nil
}

// pathBase is the last segment of a path.
func pathBase(p string) string {
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[i+1:]
	}
	return p
}

// versionCanon is the format's version canon (remote-curation.md R-CUR-006): the canonical SemVer of R-HELM-004, the form a version row
// is keyed by.
type versionCanon struct{}

// Canonical implements [catalog.VersionCanon].
func (versionCanon) Canonical(v string) (string, bool) {
	pv, err := version.Parse(strings.TrimSpace(v))
	if err != nil {
		return "", false
	}
	return pv.Canonical(), true
}
