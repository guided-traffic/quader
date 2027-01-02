package hex

import (
	"context"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/hex/hexver"
	"github.com/guided-traffic/quader/internal/formats/hex/registry"
	"github.com/guided-traffic/quader/internal/formats/hex/rows"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/upstreamurl"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The class remote (formats/hex.md R-HEX-016, R-HEX-017): a remote reads a Hex repository below its upstream URL. The remote engine owns
// the freshness, the collapsing of fetches, the negative cache and the circuit; this file is what Hex adds to it.
//
//	GET packages/<name>             ─▶ keys/intermediate, keys/signing, packages/<name> of the upstream, each a document of the metadata
//	                                   period. PrepareFill: every check of verify.go; OnFill: the key lists and the releases as rows.
//	                                   The handler renders the rows and signs with the remote's own key (remote_serve.go): no byte the
//	                                   upstream signed reaches a client
//	GET tarballs/<name>-<v>.tar     ─▶ BeforeArtifact: the outer checksum of the release's row ─▶ the upstream's tarball, checked whatever
//	                                   the checksum policy ─▶ InspectFill: its inner checksum ─▶ OnCommit: the row holds it (fill.go)
//	GET docs/<name>-<v>.tar.gz      ─▶ the same for a listed release, without a checksum: a Hex repository names none
//	a mirror's pass (mirror.go)     ─▶ the upstream's names, the list of its packages, checked as a package and stored for the pass alone:
//	                                   the remote's own names is rendered from its rows

// The paths of the upstream's key lists. No route of Quader serves them: a Quader repository signs with one key (Q-HEX-3).
const (
	pathKeysIntermediate = "keys/intermediate"
	pathKeysSigning      = "keys/signing"
)

// The periods of a remote (Q-HEX-71): a package and the key lists are fresh for 600 s, an absence is remembered 600 s.
const (
	remoteMetadataTTL = 600
	remoteNotFoundTTL = 600
)

// MaxDocumentBytes bounds a file of the upstream's registry as it comes, gzipped: the 16 MiB hex_core reads decompressed.
const MaxDocumentBytes = 16 << 20

// remoteFacts are the descriptor's rows of the class remote (R-HEX-001, R-HEX-016 to R-HEX-018).
func remoteFacts(d *formats.Descriptor) {
	metadataTTL, notFoundTTL := remoteMetadataTTL, remoteNotFoundTTL
	d.Classes = append(d.Classes, formats.Remote)
	// A tarball and a documentation file are answered from the remote engine's answer and never read back from the store, so the remote can
	// pass them through (R-REPO-044, Q-REPO-595).
	d.PassThrough = true
	d.UpstreamPresets = upstreamPresets()
	d.SettingsSchema = settingsSchema
	// The upstream test reads names, which every Hex repository has.
	d.ProbePath = pathNames
	d.DefaultMetadataTTLSeconds, d.DefaultNotFoundTTLSeconds = &metadataTTL, &notFoundTTL
	d.MaxDocumentBytes = MaxDocumentBytes
	// Every client checks a tarball against the outer checksum of the signed Package, so the remote does too, whatever its policy (Q-HEX-23).
	d.ChecksumAlwaysVerified, d.VerifyAnnouncedDigests = true, true
	// A HEAD of a tarball names one release without its bytes; packages/<name> names every release and is none (R-HEX-017).
	d.Probes = []formats.ProbeRoute{{Route: routeTarball, Method: http.MethodHead, What: "a HEAD of a release's tarball"}}
	d.DownloadUnit = formats.DownloadUnitVersion // a release is one tarball
	// The lookup by exact name over the upstream's Package and the search over its names (catalogue.go).
	d.Catalogue = formats.CatalogueDeclaration{Lookup: true, Search: true, NoLevels: noLevels}
	d.VersionCanon = versionCanon{}
	// A fill of a package writes its releases' rows, which the cache's cleanup takes with it, and signals the early eviction of merged
	// documents itself (R-REPO-020).
	d.DocumentRows = true
	d.NotifyAreas = []string{catalog.MetadataChangedArea}
	// What a remote stores of its upstream was checked with these keys; a change of one drops it at once (Q-HEX-110).
	d.UpstreamEvidence = []string{"upstreamRootKeys", "upstreamPublicKey", "upstreamRepositoryName"}
}

// Remote returns the format's remote adapter.
func (f *Format) Remote() formats.RemoteAdapter { return remoteAdapter{f: f} }

// remoteAdapter is the format's [formats.RemoteAdapter].
type remoteAdapter struct {
	formats.RemoteBase
	f *Format
}

var (
	_ formats.RemoteAdapter       = remoteAdapter{}
	_ formats.FillInspector       = remoteAdapter{}
	_ formats.VersionLister       = remoteAdapter{}
	_ formats.DocumentRowsDropper = remoteAdapter{}
)

// upstreamKind is what a path of the upstream names; name is its package's for a package, a tarball and a documentation.
func upstreamKind(p formats.Path) (kind upstreamFile, name string) {
	if p.Folder {
		return fileNone, ""
	}
	switch p.Path {
	case pathKeysIntermediate:
		return fileIntermediate, ""
	case pathKeysSigning:
		return fileSigning, ""
	case pathNames:
		return fileNames, ""
	}
	switch l := parsePath(p.Path); l.kind {
	case kindPackage:
		return filePackage, l.name
	case kindTarball:
		return fileTarball, l.name
	case kindDocs:
		return fileDocs, l.name
	}
	return fileNone, ""
}

// upstreamFile is a file a remote reads of its upstream.
type upstreamFile int

const (
	fileNone upstreamFile = iota
	fileIntermediate
	fileSigning
	fileNames
	filePackage
	fileTarball
	fileDocs
)

// UpstreamRequest maps a path to its upstream request: the same path below the upstream's URL (R-HEX-002). The client's credential is no
// part of it (R-REPO-024).
func (remoteAdapter) UpstreamRequest(ctx context.Context, rc formats.RemoteContext, p formats.Path, _ string) (*http.Request, error) {
	if rc.Upstream == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "hex: the remote has no upstream URL")
	}
	if k, _ := upstreamKind(p); k == fileNone {
		return nil, errs.E(errs.NotFound, errs.CodeNotFound, "The upstream of a Hex remote is asked for packages, their names, key lists, tarballs "+
			"and documentation only.")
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

// AcceptResponse refuses a registry file that announces more than its bound before a byte is read. It writes the upstream's
// x-hex-freshness header as one line before a package's file and before names, because the check needs both and PrepareFill sees the bytes
// alone (Q-HEX-70), and drops their validators: a 304 would renew a copy without a freshness to check, so every period reads the file anew (Q-HEX-71).
func (remoteAdapter) AcceptResponse(p formats.Path, resp *http.Response) error {
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	switch k, _ := upstreamKind(p); k {
	case fileIntermediate, fileSigning:
		if resp.ContentLength > registry.KeyListBytes {
			return tooManyBytes(p.Path, errs.BoundHexKeyListBytes, registry.KeyListBytes, resp.ContentLength, nil)
		}
	case filePackage, fileNames:
		if resp.ContentLength > MaxDocumentBytes {
			return tooManyBytes(p.Path, errs.BoundUpstreamDocumentBytes, MaxDocumentBytes, resp.ContentLength, nil)
		}
		resp.Body = struct {
			io.Reader
			io.Closer
		}{io.MultiReader(strings.NewReader(freshnessLine(resp.Header)), resp.Body), resp.Body}
		resp.ContentLength = -1
		for _, h := range [...]string{"Content-Length", "ETag", "Last-Modified"} {
			resp.Header.Del(h)
		}
	}
	return nil
}

// ExpectsType declares the types a Hex repository's files come with: bytes, which hex.pm's store names binary/octet-stream [V-live] and a
// static host may name by the extension.
func (remoteAdapter) ExpectsType(p formats.Path, mediaType string) bool {
	k, _ := upstreamKind(p)
	if k == fileNone {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(strings.Split(mediaType, ";")[0])) {
	case MediaTarball, "binary/octet-stream", "application/gzip", "application/x-gzip", "application/x-tar":
		return true
	}
	return false
}

// keyListFill is a key list's fill Data: the list and the file to keep, and the settings it was checked with.
type keyListFill struct {
	list string
	file []byte
	keys Settings
}

// packageFill is a package's fill Data: the rows its verified file writes, and the settings it was checked with.
type packageFill struct {
	up   *rows.Upstream
	keys Settings
}

// namesFill is the fill Data of names, which writes no row: the settings it was checked with.
type namesFill struct{ keys Settings }

// checkedWith names the settings a fill's file was checked with (Q-HEX-110).
func checkedWith(data any) (Settings, bool) {
	switch d := data.(type) {
	case *keyListFill:
		return d.keys, true
	case *packageFill:
		return d.keys, true
	case *namesFill:
		return d.keys, true
	}
	return Settings{}, false
}

// PrepareFill checks a file of the upstream's registry before anything of it is stored (R-HEX-016, verify.go): a key list against the root
// keys and the list kept before, a package by its signature, its freshness, its name and its repository, names likewise. An error is 502,
// stores nothing and leaves what the remote stored before. What the read holds is charged to the replica's memory guard before it is held.
func (remoteAdapter) PrepareFill(ctx context.Context, rc formats.RemoteContext, p formats.Path, _ string, body io.ReaderAt, size int64) (formats.Prepared, error) {
	kind, name := upstreamKind(p)
	limit, key := int64(MaxDocumentBytes), errs.BoundUpstreamDocumentBytes
	switch kind {
	case fileIntermediate, fileSigning:
		limit, key = registry.KeyListBytes, errs.BoundHexKeyListBytes
	case filePackage, fileNames:
		limit += maxFreshnessLine
	default:
		return formats.Prepared{}, errs.E(errs.Internal, errs.CodeInternal, "hex: a remote fills packages, names and key lists only")
	}
	if size > limit {
		return formats.Prepared{}, tooManyBytes(p.Path, key, limit, size, nil)
	}
	st, err := portOf(rc.Data)
	if err != nil {
		return formats.Prepared{}, err
	}
	work := readMeter(ctx)
	defer work.Release()
	lim, err := chargedRead(work, int(size))
	if err != nil {
		return formats.Prepared{}, err
	}
	doc := make([]byte, size)
	if _, err := body.ReadAt(doc, 0); err != nil && err != io.EOF {
		return formats.Prepared{}, err
	}
	repoID := rc.Repo.NumericID()
	settings := SettingsOf(rc.Settings)
	switch kind {
	case fileIntermediate, fileSigning:
		list, err := checkKeyList(ctx, st, repoID, settings, kind, doc)
		if err != nil {
			return formats.Prepared{}, err
		}
		list.keys = settings
		return formats.Prepared{Data: list}, nil
	case fileNames:
		// The list writes no row: a pass reads it from the stored file (mirror.go).
		if err := checkNames(ctx, st, repoID, settings, doc, lim); err != nil {
			return formats.Prepared{}, err
		}
		return formats.Prepared{Data: &namesFill{keys: settings}}, nil
	}
	up, err := readUpstreamPackage(ctx, st, repoID, settings, name, doc, lim)
	if err != nil {
		return formats.Prepared{}, err
	}
	if err := workmem.Hold(ctx, upstreamCost(up)); err != nil {
		return formats.Prepared{}, err
	}
	return formats.Prepared{Data: &packageFill{up: up, keys: settings}}, nil
}

// OnFill writes what a checked file says as rows, in the transaction that stores the file (R-HEX-016): the key list, or the package's
// releases, after the releases the upstream replaced (replaceHeld). A package that changed is announced to the merges of virtual
// repositories (R-REPO-020). A fetch older than the stored file writes nothing, as the engine keeps the newer (R-REPO-026). A file checked
// with other keys than the repository holds now is refused: an update of them committed while it was read, and dropped what was stored
// (Q-HEX-110).
func (remoteAdapter) OnFill(ctx context.Context, tx formats.Tx, ev formats.FillEvent) (formats.FillDecision, error) {
	if ev.StoredAt.After(ev.FetchedAt) {
		return formats.FillByFetchTime, nil
	}
	keys, checked := checkedWith(ev.Prepared.Data)
	if !checked {
		return formats.FillByFetchTime, nil
	}
	st, err := portOf(ev.Data)
	if err != nil {
		return formats.FillByFetchTime, err
	}
	if err := sameKeys(ctx, tx, st, ev.Repo.ID, keys, ev.Path.Path); err != nil {
		return formats.FillByFetchTime, err
	}
	switch d := ev.Prepared.Data.(type) {
	case *keyListFill:
		return formats.FillByFetchTime, st.PutKeyList(ctx, tx, ev.Repo.ID, d.list, d.file)
	case *packageFill:
		up := *d.up
		up.RepoID = ev.Repo.ID
		replaced, err := replaceHeld(ctx, tx, st, ev, up)
		if err != nil {
			return formats.FillByFetchTime, err
		}
		changed, err := st.PutUpstream(ctx, tx, up)
		if err != nil || !changed && !replaced || ev.Packages == nil {
			return formats.FillByFetchTime, err
		}
		return formats.FillByFetchTime, ev.Packages.Notify(catalog.MetadataChangedArea, catalog.PackageChanged(ev.Repo.ID, up.Name))
	}
	return formats.FillByFetchTime, nil
}

// sameKeys refuses a file checked with other keys than the repository holds now (Q-HEX-110). The fill shares the lock of
// the repository's settings, which an update takes exclusively, and reads the keys in the statement after it (proxy.SettingsChecked, the
// descriptor's UpstreamEvidence): an update of the keys committed before and is read here, or it waits for this fill and then drops what
// the fill stored.
func sameKeys(ctx context.Context, tx formats.Tx, st Store, repoID int64, used Settings, path string) error {
	raw, err := st.RemoteSettings(ctx, tx, repoID)
	if err != nil {
		return err
	}
	if SettingsOf(raw) == used {
		return nil
	}
	return errs.E(errs.Unavailable, errs.CodeUnavailable, "The keys this remote checks its upstream with changed while the upstream's "+
		short(path)+" was read, so it was not stored; try again.", errs.WithRetryAfter(time.Second))
}

// replaceHeld takes the upstream's replacement of a release the remote holds (Q-HEX-108, the owner's decision of 2026-12-21): where the
// verified Package names another outer checksum for it, the held tarball goes, in this transaction, with what hangs on it (its version,
// its documentation, its dependencies; the storage hook's cascade), proxy.upstream_replaced names both checksums, and PutUpstream then
// writes the upstream's row. The next request for the tarball fetches the new one, held to the new checksum. Taken under the package's
// lock, the order of a publish and of a tarball's fill, which then finds the new checksum and refuses the old bytes.
func replaceHeld(ctx context.Context, tx formats.Tx, st Store, ev formats.FillEvent, up rows.Upstream) (bool, error) {
	if ev.Packages == nil {
		return false, nil
	}
	if _, _, err := ev.Packages.EnsureLocked(ctx, ev.Repo, up.Name, up.Name); err != nil {
		return false, err
	}
	gone, err := st.HeldReplaced(ctx, tx, up)
	if err != nil || len(gone) == 0 {
		return false, err
	}
	if ev.DropFiles == nil {
		return false, errs.E(errs.Internal, errs.CodeInternal, "hex: the upstream replaced a held release, and this fill cannot remove its tarball")
	}
	paths := make([]string, len(gone))
	for i, r := range gone {
		paths[i] = TarballPath(up.Name, r.Version)
	}
	if err := ev.DropFiles(ctx, paths...); err != nil {
		return false, err
	}
	for i, r := range gone {
		e := rows.ReplacedEvent{RepoKey: ev.Repo.Name.String(), Name: up.Name, Version: r.Version, Path: paths[i], Held: r.Held, Listed: r.Listed}
		if err := st.RecordReplaced(ctx, tx, e); err != nil {
			return false, err
		}
	}
	return true, nil
}

// Rewrite is the identity and serves nothing: a stored file of the upstream's registry is signed by the upstream and reaches no client;
// what a remote serves is rendered from its rows and signed with its own key (R-HEX-012, Q-HEX-22).
func (remoteAdapter) Rewrite(_ context.Context, _ formats.RemoteContext, _ formats.Path, body []byte, _ formats.LinkBuilder) ([]byte, error) {
	return body, nil
}

// BeforeArtifact announces a tarball's outer checksum (R-HEX-017, Q-HEX-23): a stored file its stored SHA-256, any other the one the
// verified Package lists, which the engine holds the fetch to whatever the checksum policy. The package is read first under its period; a
// release it does not list is 404 before any request for its tarball or its documentation, for which a Hex repository names no checksum.
// The cache view never contacts the upstream.
func (remoteAdapter) BeforeArtifact(ctx context.Context, h formats.Host, rq *formats.Request, p formats.Path) (formats.Digests, error) {
	kind, _ := upstreamKind(p)
	if kind != fileTarball && kind != fileDocs || rq.CacheView {
		return formats.Digests{}, nil
	}
	if it, found, err := h.Remote().Cached(ctx, rq, p); err != nil {
		return formats.Digests{}, err
	} else if found {
		return formats.Digests{SHA256: it.Digests.SHA256}, nil
	}
	l := parsePath(p.Path)
	r, err := listedRelease(ctx, h, rq, l.name, l.version)
	if err != nil || kind == fileDocs {
		return formats.Digests{}, err
	}
	return formats.Digests{SHA256: r.OuterChecksum[:]}, nil
}

// listedRelease reads the row of a release after the upstream's Package was read under its period: 404 where the upstream has no such
// package or lists no such release.
func listedRelease(ctx context.Context, h formats.Host, rq *formats.Request, name, version string) (rows.Held, error) {
	st, err := hostPort(h)
	if err != nil {
		return rows.Held{}, err
	}
	doc, err := readPackage(ctx, h, rq, name)
	if err != nil {
		return rows.Held{}, err
	}
	if doc.Status.Negative || !doc.GoneAt.IsZero() {
		return rows.Held{}, notServed("package " + short(name))
	}
	r, found, err := st.Release(ctx, nil, rq.RepoRef().ID, name, version)
	if err != nil {
		return rows.Held{}, err
	}
	if !found {
		return rows.Held{}, notServed("release " + short(version) + " of " + short(name))
	}
	return r, nil
}

// readPackage reads the upstream's key lists and its Package of a name through the engine, each under its period (R-HEX-016). The Package's
// document is Negative where the upstream has no such package and the remote stored none, and has GoneAt set where the upstream deleted it
// (R-REPO-029). A key list that failed its check answers for the package only when the package failed too: it is then the reason.
func readPackage(ctx context.Context, h formats.Host, rq *formats.Request, name string) (*formats.RemoteDocument, error) {
	// A key list belongs to no package, so whoever may fetch any package of the remote may fetch it (R-AUTHZ-008).
	listErr := readKeyLists(ctx, h, rq.WithRepositoryFill())
	doc, err := h.Remote().Metadata(ctx, rq, formats.Path{Path: PackagePath(name)}, "")
	if err != nil {
		if e, ok := errs.As(err); ok && e.Code == errs.CodeHexUpstreamUnverified && listErr != nil {
			return nil, listErr
		}
		return nil, err
	}
	return doc, nil
}

// readKeyLists reads the key lists of an upstream with root keys, the intermediate first, which the signing key list is checked with.
func readKeyLists(ctx context.Context, h formats.Host, rq *formats.Request) error {
	if SettingsOf(hexMember(rq.Repo.Config)).RootKeys == "" {
		return nil
	}
	for _, p := range [...]string{pathKeysIntermediate, pathKeysSigning} {
		doc, err := h.Remote().Metadata(ctx, rq, formats.Path{Path: p}, "")
		if err != nil {
			return err
		}
		if doc.Status.Negative {
			return noKeyList(p)
		}
	}
	return nil
}

// ProbeContent implements [formats.RemoteAdapter]: a release is its one tarball (R-REPO-065).
func (remoteAdapter) ProbeContent(_ context.Context, _ discover.Upstream, p formats.Probe) ([]discover.Item, error) {
	return formats.ProbeFiles(p), nil
}

// ListedVersions implements [formats.VersionLister] (repositories-and-proxy.md R-REPO-079): a Package names every release the upstream
// offers that the remote lists.
func (remoteAdapter) ListedVersions(_ formats.Path, _ string, data any) (formats.VersionListing, bool) {
	fill, ok := data.(*packageFill)
	if !ok {
		return formats.VersionListing{}, false
	}
	up := fill.up
	vs := make([]string, len(up.Releases))
	for i, r := range up.Releases {
		vs[i] = r.Version
	}
	return formats.VersionListing{Packages: []formats.ListedPackage{{Name: up.Name, Versions: vs}}}, true
}

// DeletedVersions implements [formats.VersionLister]: the upstream's 404 of a Package is the package's deletion, as hex.pm answers an
// unknown one [V-live].
func (remoteAdapter) DeletedVersions(p formats.Path, _ string) (string, string, bool) {
	k, name := upstreamKind(p)
	return name, "", k == filePackage
}

// DropDocumentRows implements [formats.DocumentRowsDropper] (storage.md R-STOR-045): the cleanup took Packages, and the releases they
// listed go with them but for those whose tarballs the remote holds. A key list's row stays when its file goes: it is no copy of the
// file, it is the version the upstream's next list is held to (R-HEX-016). When the keys of the settings changed (e.Evidence, Q-HEX-110),
// the key lists go too: they were checked with the old root keys, and the next ones are read and held to the new.
func (remoteAdapter) DropDocumentRows(ctx context.Context, tx formats.Tx, e formats.RemovedDocuments) error {
	var names []string
	for _, d := range e.Documents {
		if k, name := upstreamKind(d.Path); k == filePackage {
			names = append(names, name)
		}
	}
	if len(names) == 0 && !e.Evidence {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	if e.Evidence {
		if err := st.DropKeyLists(ctx, tx, e.Repo.ID); err != nil {
			return err
		}
		if len(names) == 0 {
			return nil
		}
	}
	if err := st.DropUpstream(ctx, tx, e.Repo.ID, names); err != nil {
		return err
	}
	for _, n := range names {
		if err := e.Packages.Notify(catalog.MetadataChangedArea, catalog.PackageChanged(e.Repo.ID, n)); err != nil {
			return err
		}
	}
	return nil
}

// versionCanon is the format's version canon (remote-curation.md R-CUR-006): a version as written, which is the identity of a release in
// the upstream's Package and in the rows (R-HEX-003); anything Elixir does not read is no version.
type versionCanon struct{}

// Canonical implements [catalog.VersionCanon].
func (versionCanon) Canonical(v string) (string, bool) {
	v = strings.TrimSpace(v)
	if _, err := hexver.Parse(v); err != nil {
		return "", false
	}
	return v, true
}
