package nuget

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"strings"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/nuget/id"
	"github.com/guided-traffic/quader/internal/formats/nuget/nupkg"
	"github.com/guided-traffic/quader/internal/formats/nuget/nuspec"
	"github.com/guided-traffic/quader/internal/formats/nuget/remote"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/formats/nuget/symbols"
	"github.com/guided-traffic/quader/internal/formats/nuget/version"
	"github.com/guided-traffic/quader/internal/observability"
)

// The packages a remote repository caches (R-NUGET-015). NuGet v3 announces no content digest
// (H-35), so the declared identity of the package is the one check that the upstream served the
// package that was asked for: the .nuspec inside the archive must name the ID and the version
// of the path. The check runs before anything is stored, and no byte of the package reaches a
// client before it ran (Q-ARCH-267); a package that fails it answers 502 to every request of
// the fetch and leaves no blob, no item and no row.

// InspectsFill declares the hook for the .nupkg of a version and for a symbol file fetched with checksums (R-NUGET-022).
// Nothing else a remote repository caches is read: a .nuspec has no identity check of its own (Q-NUGET-54), and a symbol
// file fetched without checksums is served to every request without them as it came (R-NUGET-021).
func (remoteAdapter) InspectsFill(p formats.Path) bool {
	t, err := parseTarget(p)
	return err == nil && (t.kind == kindPackage || (t.kind == kindSymbol && t.sums != ""))
}

// InspectFill reads the spooled package like an upload (R-NUGET-005 steps 1 to 3, with the
// upstream rule for the ID of R-NUGET-003 and without the refusal of a symbol package) and holds
// its declared identity to the path's (Q-NUGET-84):
//
//   - the content is no NuGet package for any reader - no ZIP end record at all, a ZIP archive
//     without a .nuspec at its root, or a .nuspec that is not well-formed XML: the package is
//     served and cached as the upstream sent it, logged and counted, and gets no NuGet rows (a nil
//     inspection). The bytes are never altered. A client cannot read it as a package either, so
//     nothing is served under the path that a client would take for another package;
//   - any other refusal of the reader (a limit, a name, duplicate or overlapping entries, central
//     directory and local headers that disagree, encryption, several .nuspec files, a .nuspec of
//     another encoding or shape) or an ID or version that does not parse: the identity cannot be
//     checked, so the package is answered like a mismatch, 502 upstream_package_mismatch, and
//     nothing is stored;
//   - the ID differs from the path's (SameID: lower-cased character by character, as a client
//     lower-cases an ID to build the path), or the version's URL form differs from the path's: 502
//     upstream_package_mismatch, nothing is stored;
//   - otherwise the inspection reaches OnCommit, which records the version under the path's ID,
//     the name the item is stored under (Q-NUGET-53).
//
// The archive limits are the replica's nuget.archive, the push's (ADR-326), found by the data port
// of the remote context: a remote caches what a push to a local repository accepts.
func (a remoteAdapter) InspectFill(ctx context.Context, rc formats.RemoteContext, p formats.Path, sp formats.Spooled) (*formats.Inspection, error) {
	t, err := parseTarget(p)
	if err == nil && t.kind == kindSymbol {
		return nil, inspectSymbolFill(ctx, t, sp)
	}
	if err != nil || t.kind != kindPackage {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "NuGet inspects the packages and the symbol files of a remote repository only.", errs.WithCause(err))
	}
	got, err := readCached(ctx, sp, a.f.replicaOfPort(rc.Data).archiveLimits())
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		e, ok := errs.As(err)
		if !ok || e.Kind != errs.Invalid {
			return nil, err
		}
		if notAPackage(err, sp) {
			observability.LoggerFrom(ctx).Warn("a cached NuGet package is no package; it is served as it came and gets no NuGet rows",
				"package", t.id, "version", t.version, "cause", e.Detail)
			return nil, nil //nolint:nilnil // no inspection is the answer for content that is no package, see above
		}
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamPackageMismatch,
			"The upstream answered the request for "+t.id+" "+t.version+" with a package whose identity cannot be checked ("+e.Detail+"); it is not stored.",
			errs.WithCause(err))
	}
	if !sameID(got.declaredID, t.id) || got.lowerVersion != t.version {
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamPackageMismatch,
			"The upstream answered the request for "+t.id+" "+t.version+" with a package that declares "+got.declaredID+" "+got.lowerVersion+"; it is not stored.")
	}
	// The rows are keyed by the ID of the path, which names the item and which the removal of
	// the item finds them by; the declared spelling stays the display name and the catalog
	// entry's ID.
	got.lowerID = t.id
	if d, ok := rc.Discovery.(*remote.Discovery); ok && d != nil {
		got.fromV2 = d.V2
	}
	return &formats.Inspection{
		Package: t.id, Version: t.version,
		Properties: map[string]string{"nuget.id": t.id, "nuget.version": t.version},
		Payload:    got,
	}, nil
}

// notAPackage reports whether a refusal of the reader means that the content is no NuGet package
// for any reader, so that serving it as it came serves nothing a client would take for a package
// (Q-NUGET-84): no end record of a ZIP archive anywhere a reader looks for one, an archive without
// a .nuspec at its root, or a .nuspec that is not well-formed XML. Every other refusal is a
// package quader's reader and a client's may read differently.
func notAPackage(err error, sp formats.Spooled) bool {
	switch {
	case errors.Is(err, nuspec.ErrNotXML):
		return true
	case errors.Is(err, nupkg.ErrNotZip):
		ra, rerr := sp.ReaderAt()
		return rerr == nil && !hasEndRecord(ra, sp.Size())
	case errors.Is(err, nupkg.ErrNuspecCount):
		ra, rerr := sp.ReaderAt()
		return rerr == nil && rootNuspecs(ra, sp.Size()) == 0
	}
	return false
}

// endRecordWindow is where a ZIP reader looks for the end record: the last 22 bytes of the
// record and a comment of up to 65,535 bytes.
const endRecordWindow = 22 + 1<<16 - 1

// hasEndRecord reports whether the signature of a ZIP end record occurs anywhere in the window a
// ZIP reader searches. An archive whose record the scan refused (a comment that does not end at
// the end of the file, a damaged directory) still has one, and another reader may open it.
func hasEndRecord(ra io.ReaderAt, size int64) bool {
	n := min(size, int64(endRecordWindow))
	if n < 4 {
		return false
	}
	buf := make([]byte, n)
	if _, err := ra.ReadAt(buf, size-n); err != nil && !errors.Is(err, io.EOF) {
		return true // unreadable: not shown to be no archive
	}
	return bytes.Contains(buf, []byte("PK\x05\x06"))
}

// rootNuspecs counts the .nuspec files at the root of an archive as the standard library reads
// it, with backslashes read as separators as NuGet reads them. It is asked only after the reader
// checked every name and found no .nuspec; -1 when the archive does not open.
func rootNuspecs(ra io.ReaderAt, size int64) int {
	zr, err := zip.NewReader(ra, size)
	if err != nil {
		return -1
	}
	n := 0
	for _, f := range zr.File {
		name := strings.ReplaceAll(f.Name, `\`, "/")
		if !strings.Contains(name, "/") && strings.HasSuffix(strings.ToLower(name), ".nuspec") {
			n++
		}
	}
	return n
}

// readCached runs the reading steps of an upload on a package a remote cached, within lim.
func readCached(ctx context.Context, sp formats.Spooled, lim nupkg.Limits) (*incoming, error) {
	ra, err := sp.ReaderAt()
	if err != nil {
		return nil, err
	}
	res, err := nupkg.Inspect(ctx, ra, sp.Size(), lim)
	if err != nil {
		return nil, err
	}
	m := res.Metadata
	if err := id.ValidateUpstream(m.ID); err != nil {
		return nil, err
	}
	v, err := version.Parse(m.Version)
	if err != nil {
		return nil, err
	}
	within, err := withinLimits(ctx, res)
	if err != nil {
		return nil, err
	}
	return &incoming{
		result: res, meta: m, declaredID: m.ID, lowerID: id.Lower(m.ID), version: v, lowerVersion: v.URLForm(), within: within,
	}, nil
}

// commitFill records a package a remote repository cached (R-NUGET-015): the package row, the
// version with the .nupkg as its lead item, and the NuGet row with origin cache, in the
// transaction that stored the item. No claim, no tombstone and no event: no request published
// anything, and a remote has neither owners nor deletes of its own. A version that is recorded
// already (the item was evicted and fetched again) keeps its row and takes the item back. Either
// way the fill queues the job that reads the ID's registration through the remote and writes the
// deprecation of the versions the remote holds (R-NUGET-036): a restore reads no registration. A
// fill from a v2 upstream queues none: its feed states no deprecation, and the rows the screens
// read are the .nuspec's, written here (R-NUGET-045).
func (f *Format) commitFill(ctx context.Context, tx formats.Tx, c formats.CommitEvent, in *incoming) error {
	st, err := storeOf(c.Data)
	if err != nil {
		return err
	}
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, in.lowerID, in.declaredID)
	if err != nil {
		return err
	}
	if !in.fromV2 {
		if err := st.QueueDescribe(ctx, tx, c.Repo.ID, in.lowerID); err != nil {
			return err
		}
	}
	props := map[string]string{"nuget.id": in.lowerID, "nuget.version": in.lowerVersion}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	for _, v := range live {
		if v.Version == in.lowerVersion {
			if err := c.Packages.LinkItem(ctx, c.Item, v.ID, true); err != nil {
				return err
			}
			return c.Packages.SetProperties(ctx, c.Item, props)
		}
	}
	vid, err := c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{
		Version: in.lowerVersion, DisplayVersion: in.version.FullNormalized(), LeadItem: &c.Item,
	})
	if err != nil {
		return err
	}
	_, at, err := c.Packages.BumpRevision(ctx, pkg)
	if err != nil {
		return err
	}
	if err := c.Packages.SetProperties(ctx, c.Item, props); err != nil {
		return err
	}
	vi, err := in.versionInput(c.Repo, int64(vid), &pushCommit{origin: rows.OriginCache, digests: c.Digests, size: c.Size})
	if err != nil {
		return err
	}
	vi.PublishedAt = at
	return st.InsertVersion(ctx, tx, vi)
}

// uncounted notes a cached package that got no rows: it is logged where it is found
// (InspectFill) and counted where the replica is known (OnCommit).
func (f *Format) uncounted(c formats.CommitEvent) {
	if m := f.replicaOfPort(c.Data).remote; m != nil {
		m.unparseable(c.Repo.Name.String())
	}
}

// remoteMetrics are the families of R-NUGET-028 that the remote class counts.
type remoteMetrics struct {
	repos *observability.CappedLabels
	// unreadable counts cached packages that were served without NuGet rows.
	unreadable *prometheus.CounterVec
}

func newRemoteMetrics(m *observability.Metrics) *remoteMetrics {
	r := &remoteMetrics{
		repos: m.Repos(),
		unreadable: m.NewCounterVec("quader_nuget_remote_unparseable_packages_total",
			"Packages cached by a remote repository that could not be read as a NuGet package and were served without NuGet rows (R-NUGET-015).", "repo"),
	}
	r.repos.DeleteOnForget(r.unreadable) // the series leave with the repository (R-OPS-007)
	return r
}

func (m *remoteMetrics) unparseable(repoKey string) {
	m.unreadable.WithLabelValues(m.repos.Value("quader_nuget_remote_unparseable_packages_total", repoKey)).Inc()
}

// fillPayload returns the package the inspection of a fill accepted.
func fillPayload(c formats.CommitEvent) (*incoming, bool) {
	if c.Inspection == nil {
		return nil, false
	}
	in, ok := c.Inspection.Payload.(*incoming)
	return in, ok
}

// onCacheRemoved runs when items of a remote repository's cache are removed (an eviction, a
// delete through the items API): the version a removed .nupkg belonged to leaves the packages
// and the NuGet rows with it, because the cache holds no version without its package. No
// tombstone is written: a remote repository can fetch the version again (R-NUGET-015).
func (f *Format) onCacheRemoved(ctx context.Context, e formats.ItemsEvent) error {
	byPackage := map[string][]formats.RemovedItem{}
	for _, it := range e.Items {
		info := f.Classify(formats.Path{Path: it.Item.Path})
		if info.Kind != formats.Content || info.Package == "" || info.Version == "" || it.Version == 0 {
			continue
		}
		if it.Item.Path == NupkgPath(info.Package, info.Version) {
			byPackage[info.Package] = append(byPackage[info.Package], it)
		}
	}
	names := make([]string, 0, len(byPackage))
	for n := range byPackage {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, name := range names {
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, name, name)
		if err != nil {
			return err
		}
		for _, it := range byPackage[name] {
			if err := e.Packages.TrashOrDeleteVersion(ctx, it.Version, e.Reason != "trash"); err != nil {
				return err
			}
		}
		if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
			return err
		}
	}
	return nil
}

// checksumsOrNone reads the checksums of a cache path's segment; none for "" or a segment that does not read.
func checksumsOrNone(seg string) symbolChecksums {
	sums, _ := checksumsOfSegment(seg)
	return sums
}

// inspectSymbolFill holds a symbol file fetched for a set of checksums to them before it is stored (R-NUGET-022, Q-NUGET-176):
// a Portable PDB whose checksum is none of the path's, or that cannot be read, is the upstream's mistake, answered 502 to every
// request of the fetch and not stored, so the cache path of a set of checksums never holds a file they do not name. A Windows
// PDB, whose checksum R-NUGET-021 does not check, and a file that is no PDB (a compressed or a pointer file) are stored as they
// came.
func inspectSymbolFill(ctx context.Context, t target, sp formats.Spooled) error {
	ra, err := sp.ReaderAt()
	if err != nil {
		return err
	}
	head := make([]byte, min(sp.Size(), symbols.HeadBytes))
	if _, err := ra.ReadAt(head, 0); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	if kind, ok := symbols.Sniff(head); !ok || kind != symbols.Portable {
		return nil
	}
	id, err := symbols.Identify(ctx, ra, sp.Size())
	switch {
	case errors.Is(err, symbols.ErrUnparseable):
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamPackageMismatch,
			"The symbol server answered the request for "+t.key+" with a Portable PDB that cannot be read; it is not stored.", errs.WithCause(err))
	case err != nil:
		return err
	case !checksumsOrNone(t.sums).admits(string(symbols.Portable), id.Checksum):
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamPackageMismatch,
			"The symbol server answered the request for "+t.key+" with a Portable PDB whose checksum is none the request named; it is not stored.")
	}
	return nil
}
