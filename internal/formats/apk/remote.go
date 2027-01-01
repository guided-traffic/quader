package apk

import (
	"context"
	"crypto/rsa"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/adb"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/apk/dirindex"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
	"github.com/guided-traffic/quader/internal/formats/apk/version"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/upstreamurl"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The remote class (formats/alpine.md R-APK-015 to R-APK-017, Q-APK-36 to Q-APK-44). The remote engine owns the request path, the
// freshness, the collapsing of fetches, the negative cache and the circuit (repositories-and-proxy.md R-REPO-025 to R-REPO-031); this
// file is what apk adds to it. Every path below remote.url is the same path upstream: Alpine's and OpenWrt's trees are passed through.
//
//	GET <dir>/APKINDEX.tar.gz, <dir>/*.adb ─▶ the stored upstream index (fresh 600 s), byte for byte (handlers_remote.go)
//	                  PrepareFill: at most 64 MiB and 64 MiB uncompressed, a signature verified with apk.upstreamKeys, then decoded
//	                  OnFill: the index's record (its sum, the keys' sum) and the rows of its packages
//	                  the handler: a key change since the record verifies the stored bytes again with the keys now in force (Q-APK-37)
//	                  remote-cache-cleanup: DropDocumentRows takes the record and the rows with the index (R-STOR-045)
//	GET <dir>/*.adb.asc ─▶ passed through beside its index, not checked (apk does not read it)
//	GET <dir>/<name>-<version>.apk ─▶ BeforeArtifact: a row of the directory's indexes names the file, or the indexes are read (Q-APK-38)
//	                  InspectFill: the package's identity is the one a row names, else 502 apk_identity_mismatch (remote_fill.go)
//	                  OnCommit: the version, the properties and the file's row (remote_fill.go)

// The facts of a remote (Q-APK-18): an index is fresh for 600 s, an absence remembered 300 s.
const (
	remoteMetadataTTL = 600
	remoteNotFoundTTL = 300
)

// ProbePath is the upstream test's probe below a remote's URL (R-APK-017): the v2 index of Alpine's newest stable main for x86_64,
// which every Alpine mirror serves.
const ProbePath = "latest-stable/main/x86_64/" + IndexV2

// indexLimits bound the reading of an upstream index (R-APK-015): 64 MiB uncompressed at most, and no compression ratio
// (Q-APK-16630). What its entries decode to has a bound of its own, apkfile.MaxDecodedBytes. A local directory's entries are held to
// them at the upload (dirindex.Bounds).
var indexLimits = dirindex.ReadLimits

// workStep is the step in which the reading of an index is charged to the replica's memory guard (workmem.Meter).
const workStep = 256 << 10

// remoteFacts are the descriptor's rows of the class remote (R-APK-001, R-APK-015, R-APK-017).
func remoteFacts(d *formats.Descriptor) {
	metadataTTL, notFoundTTL := remoteMetadataTTL, remoteNotFoundTTL
	d.Classes = append(d.Classes, formats.Remote)
	// A package file is answered from the remote engine's answer and never read back from the store (R-REPO-044, Q-REPO-595).
	d.PassThrough = true
	d.UpstreamPresets = upstreamPresets()
	d.ProbePath = ProbePath
	d.DefaultMetadataTTLSeconds, d.DefaultNotFoundTTLSeconds = &metadataTTL, &notFoundTTL
	d.SettingsSchema = settingsSchema
	// A HEAD of a package file names one version (R-APK-017); an index is no probe: it names every package of a directory.
	d.Probes = []formats.ProbeRoute{{Route: routePackageGet, Method: http.MethodHead, What: "a HEAD of a package file"}}
	// The upstream catalogue: the lookup by exact name and the search over the rows of the stored indexes (catalogue.go).
	d.Catalogue = formats.CatalogueDeclaration{Lookup: true, Search: true, Levels: []string{levelDirectory}}
	d.VersionCanon = versionCanon{}
	// The files of one version a caller fetches, one per architecture directory, are one download (R-OPS-049).
	d.DownloadUnit = formats.DownloadUnitVersion
	// A remote's fill records the packages of an index; the cache cleanup takes them with the index (storage.md R-STOR-045).
	d.DocumentRows = true
	// A package is held to the identity its directory's signed index names whatever integrity.checksumPolicy says (InspectFill); an
	// index names no digest of a package's file, so require would refuse every package before its fetch (Q-APK-78).
	d.ChecksumAlwaysVerified, d.VerifyAnnouncedDigests, d.ChecksumRequireUnsupported = true, true, true
}

// Remote returns the format's remote adapter.
func (f *Format) Remote() formats.RemoteAdapter { return remoteAdapter{f: f} }

// remoteAdapter embeds the defaults of the contract: apk passes no query through to an upstream.
type remoteAdapter struct {
	formats.RemoteBase
	f *Format
}

var (
	_ formats.RemoteAdapter       = remoteAdapter{}
	_ formats.DocumentRowsDropper = remoteAdapter{}
)

// remoteIndex reports whether a path is an index a remote verifies: APKINDEX.tar.gz, or an ADB index (Packages.adb, OpenWrt's
// packages.adb); v3 is true for the latter. An `.adb.asc` is no such index: it is passed through unchecked.
func remoteIndex(p formats.Path) (ap apkPath, v3, ok bool) {
	ap, ok = parsePath(p.Path)
	if !ok || p.Folder || ap.kind != kindIndex || strings.HasSuffix(ap.file, ".asc") {
		return apkPath{}, false, false
	}
	return ap, ap.file != IndexV2, true
}

// UpstreamRequest maps a stored path to the same path below remote.url (R-APK-015). Quader's own paths (-/keys/) are never asked.
func (remoteAdapter) UpstreamRequest(ctx context.Context, rc formats.RemoteContext, p formats.Path, _ string) (*http.Request, error) {
	if rc.Upstream == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "apk: the remote has no upstream URL")
	}
	ap, ok := parsePath(p.Path)
	if !ok || p.Folder || (ap.kind != kindIndex && ap.kind != kindPackage) {
		return nil, errs.E(errs.NotFound, errs.CodeAPKNotFound, "The upstream of an apk remote is asked for indexes and package files only.")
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

// indexTooLarge is the 502 of an index of size bytes, above the bound: nothing is stored, the stored index stays.
func indexTooLarge(size int64) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge,
		"The upstream's index is larger than "+strconv.Itoa(MaxDocumentBytes>>20)+" MiB, the most an apk remote reads; the index it stored "+
			"before, if any, is served.", errs.WithBound(errs.BoundUpstreamDocumentBytes, MaxDocumentBytes, size))
}

// AcceptResponse refuses an index that announces more than MaxDocumentBytes before a byte is read.
func (remoteAdapter) AcceptResponse(p formats.Path, resp *http.Response) error {
	if _, _, ok := remoteIndex(p); ok && resp.StatusCode == http.StatusOK && resp.ContentLength > MaxDocumentBytes {
		return indexTooLarge(resp.ContentLength)
	}
	return nil
}

// ExpectsType declares the types an upstream serves the files with: Alpine's CDN serves both an index and a package as
// application/octet-stream [V-live]. No HTML page is any of them.
func (remoteAdapter) ExpectsType(p formats.Path, mediaType string) bool {
	ap, ok := parsePath(p.Path)
	if !ok {
		return false
	}
	t := strings.ToLower(mediaType)
	switch {
	case t == "application/octet-stream":
		return true
	case ap.kind == kindIndex && strings.HasSuffix(ap.file, ".asc"):
		return t == "text/plain" || t == "application/pgp-signature"
	case ap.kind == kindIndex:
		return t == "application/gzip" || t == "application/x-gzip" || t == "application/x-tar"
	case ap.kind == kindPackage:
		return t == MediaType || t == "application/gzip" || t == "application/x-gzip"
	}
	return false
}

// indexFill is the fill's Data: the record of the index and the rows of its packages, and what of it did not read, which has no row.
type indexFill struct {
	record  rows.RemoteIndex
	entries []rows.RemoteEntry
	skipped apkfile.Skipped
}

// PrepareFill reads a fetched upstream index before anything is stored (R-APK-015, R-APK-016): an index above MaxDocumentBytes, one that
// no key of apk.upstreamKeys verifies (502 apk_upstream_signature_invalid) and one that does not read (502 upstream_error, Q-APK-42) are
// not stored, and the stored copy is served until it expires. A single entry that does not read costs its package alone and is counted in
// the log (Q-APK-8170). What it reads and builds is charged to the fetch while it does; the rows it
// returns hold the index's text, so the charge is given back when the fetch ends, at once only where the index is refused (Q-APK-83). A
// detached `.adb.asc` is stored as it came.
func (remoteAdapter) PrepareFill(ctx context.Context, rc formats.RemoteContext, p formats.Path, _ string, body io.ReaderAt, size int64) (formats.Prepared, error) {
	ap, v3, ok := remoteIndex(p)
	if !ok {
		return formats.Prepared{}, nil
	}
	if size > MaxDocumentBytes {
		return formats.Prepared{}, indexTooLarge(size)
	}
	keys, err := keysOf(rc.Settings)
	if err != nil {
		return formats.Prepared{}, err
	}
	work := workmem.NewMeter(ctx, workStep)
	fill, err := readFill(p.Path, ap.dir, v3, keys, body, size, work.Add)
	if err != nil {
		work.Release()
		return formats.Prepared{}, err
	}
	logSkipped(ctx, rc, p, fill.skipped)
	return formats.Prepared{Data: fill}, nil
}

// logSkipped names the entries a fetched index lost, which no answer to a client does: how many, and why the first.
func logSkipped(ctx context.Context, rc formats.RemoteContext, p formats.Path, s apkfile.Skipped) {
	if s.Count == 0 {
		return
	}
	repo := ""
	if rc.Repo != nil {
		repo = rc.Repo.Name.String()
	}
	observability.LoggerFrom(ctx).Warn("an upstream's index has entries Quader does not read: their packages are not fetched, the others are",
		"repository", repo, "path", p.Path, "entries", s.Count, "first", s.First.Error())
}

// readFill reads, verifies and decodes a fetched index of size bytes into the record and the rows of its fill.
func readFill(path, dir string, v3 bool, keys upstreamKeys, body io.ReaderAt, size int64, charge func(int64) error) (*indexFill, error) {
	if err := charge(size); err != nil {
		return nil, err
	}
	doc := make([]byte, size)
	if _, err := body.ReadAt(doc, 0); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	f, _, err := verifiedIndex(doc, v3, keys, indexLimits, charge)
	if err != nil {
		return nil, err
	}
	return &indexFill{
		record:  rows.RemoteIndex{Path: path, Dir: dir, DocSHA256: sha256Of(doc), KeysSHA256: keys.sum},
		entries: entriesOf(path, dir, f.entries()),
		skipped: f.skipped(),
	}, nil
}

// verifiedIndex reads an upstream index held to lim: it verifies the signature with the keys and only then decodes the entries (R-APK-016,
// Q-APK-81), so that nothing an entry holds is reached by an upstream whose keys the remote does not know. It returns the index and the
// key that verified it.
func verifiedIndex(doc []byte, v3 bool, keys upstreamKeys, lim untrusted.Limits, charge func(int64) error) (*indexFile, indexSigner, error) {
	frame, err := openIndex(doc, v3, lim, charge)
	if err != nil {
		return nil, indexSigner{}, err
	}
	k, err := frame.verify(keys)
	if err != nil {
		return nil, indexSigner{}, err
	}
	f, err := frame.decode(charge)
	return f, k, err
}

// indexSigner is the key of apk.upstreamKeys that verifies an index, and the file name the index gives it ("" in a v3 index, which names
// a key by its id alone): what a person recognises it by, and no proof.
type indexSigner struct {
	adb.PublicKey

	name string
}

// verify verifies an opened upstream index with the keys: a v2 index's signature members by every RSA key of the set, a v3 index's
// signature block by its key id. It returns the key that verified it.
func (f *indexFrame) verify(keys upstreamKeys) (indexSigner, error) {
	if f.v3 != nil {
		i, err := f.v3.Verify(keys.all())
		if err != nil {
			return indexSigner{}, signatureInvalid("no key of apk.upstreamKeys verifies a signature block of it" + namedKeys(blockKeys(f.v3.Signatures)))
		}
		return indexSigner{PublicKey: keys.keys[i]}, nil
	}
	var rsaKeys []*rsa.PublicKey
	var of []int // the index in keys.keys of each of rsaKeys
	for i, k := range keys.keys {
		if r, ok := k.Key.(*rsa.PublicKey); ok {
			rsaKeys, of = append(rsaKeys, r), append(of, i)
		}
	}
	i, name, err := f.v2.Verify(rsaKeys)
	if err != nil {
		names := make([]string, 0, len(f.v2.Signatures))
		for _, s := range f.v2.Signatures {
			names = append(names, s.KeyName)
		}
		return indexSigner{}, signatureInvalid("no key of apk.upstreamKeys verifies a signature member of it" + namedKeys(names))
	}
	return indexSigner{PublicKey: keys.keys[of[i]], name: name}, nil
}

// blockKeys are the key ids a v3 index's signature blocks name, in hexadecimal.
func blockKeys(sigs []adb.Signature) []string {
	out := make([]string, 0, len(sigs))
	for _, s := range sigs {
		out = append(out, hexOf(s.KeyID[:]))
	}
	return out
}

// namedKeys is the clause that names the keys an index's signatures name: the connection test and the 502 say which key the upstream
// signs with (R-APK-017).
func namedKeys(names []string) string {
	if len(names) == 0 {
		return " (it carries no signature)"
	}
	if len(names) > 4 {
		names = append(names[:4:4], "…")
	}
	return " (it names the key " + strings.Join(names, ", ") + ")"
}

// saysNothing reports whether a read of an index ended for a reason that is none of the index's: the memory guard's refusal, a failure of
// Quader's, the end of the request.
func saysNothing(err error) bool {
	if e, ok := errs.As(err); ok && (e.Kind == errs.Internal || e.Kind == errs.Unavailable) {
		return true
	}
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

// unreadableIndex is the 502 of an index that does not read (Q-APK-42): the reader's refusal, named. The memory guard's refusal
// and the end of the request say nothing about the index and stay as they are.
func unreadableIndex(err error) error {
	if saysNothing(err) {
		return err
	}
	detail := err.Error()
	if e, ok := errs.As(err); ok && e.Detail != "" {
		detail = e.Detail
	}
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's index is no apk index Quader reads: "+detail, errs.WithCause(err))
}

// entriesOf are the rows of an index's packages; a name and version listed twice keeps its first entry, as the table's key does.
func entriesOf(indexPath, dir string, pkgs []apkfile.Info) []rows.RemoteEntry {
	out := make([]rows.RemoteEntry, 0, len(pkgs))
	seen := make(map[string]bool, len(pkgs))
	for _, i := range pkgs {
		k := i.Name + "\x00" + i.Version
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, rows.RemoteEntry{
			IndexPath: indexPath, Dir: dir, Name: i.Name, Version: i.Version, PackageArch: i.Arch, Identity: i.Hash, Size: max(i.FileSize, 0),
			Origin: i.Origin,
		})
	}
	return out
}

// OnFill records the index and the rows of its packages in the fill's transaction (R-APK-015): the record names the stored bytes and
// the keys that verified them (Q-APK-37). A fetch older than the stored index records nothing, as the engine keeps the newer (R-REPO-026).
func (remoteAdapter) OnFill(ctx context.Context, tx formats.Tx, ev formats.FillEvent) (formats.FillDecision, error) {
	fill, ok := ev.Prepared.Data.(*indexFill)
	if !ok || ev.StoredAt.After(ev.FetchedAt) {
		return formats.FillByFetchTime, nil
	}
	st, err := portOf(ev.Data)
	if err != nil {
		return formats.FillByFetchTime, err
	}
	return formats.FillByFetchTime, st.PutRemoteIndex(ctx, tx, ev.Repo.ID, fill.record, fill.entries)
}

// DropDocumentRows implements [formats.DocumentRowsDropper]: the cache cleanup that removes stored upstream indexes takes their records
// and rows, in the cleanup's transaction (storage.md R-STOR-045). The packages the remote stored keep their own rows.
func (remoteAdapter) DropDocumentRows(ctx context.Context, tx formats.Tx, e formats.RemovedDocuments) error {
	var paths []string
	for _, d := range e.Documents {
		if _, _, ok := remoteIndex(d.Path); ok {
			paths = append(paths, d.Path.Path)
		}
	}
	if len(paths) == 0 {
		return nil
	}
	st, err := portOf(e.Data)
	if err != nil {
		return err
	}
	return st.DropRemoteIndexes(ctx, tx, e.Repo.ID, paths)
}

// Rewrite returns an index unchanged: it is passed through byte for byte, its signature the upstream's (R-APK-015).
func (remoteAdapter) Rewrite(_ context.Context, _ formats.RemoteContext, _ formats.Path, doc []byte, _ formats.LinkBuilder) ([]byte, error) {
	return doc, nil
}

// directoryIndexes are the indexes of a directory a package file is looked up in, in the order they are read (Q-APK-38): the v2 index
// first, which every Alpine branch serves, then the v3 index, then OpenWrt's packages.adb, the one index of its feeds (Q-APK-52). An
// index the upstream does not have costs one request, whose absence the engine remembers 300 s.
func directoryIndexes(dir string) []string {
	return []string{dir + "/" + IndexV2, dir + "/" + IndexV3, dir + "/" + IndexOpenWrt}
}

// BeforeArtifact is the road every package file of a remote takes (R-APK-015, Q-APK-38): a file the remote holds is served as it is
// stored; for any other a row of the directory's stored indexes must name it, and when none does the directory's indexes are read
// through the engine (fresh, revalidated or fetched and verified), which writes their rows. A file no index of its directory lists is
// 404, and so is one whose entry does not read (Q-APK-8170); a client that asks for a package before its index triggers the index's fill.
// The identity is checked by InspectFill. The cache view never contacts the upstream.
func (a remoteAdapter) BeforeArtifact(ctx context.Context, h formats.Host, rq *formats.Request, p formats.Path) (formats.Digests, error) {
	ap, ok := parsePath(p.Path)
	if !ok || ap.kind != kindPackage || rq.CacheView {
		return formats.Digests{}, nil
	}
	if _, found, err := h.Remote().Cached(ctx, rq, p); err != nil || found {
		return formats.Digests{}, err
	}
	listed, err := a.f.listedFile(ctx, h, rq, ap)
	if err != nil || listed {
		return formats.Digests{}, err
	}
	return formats.Digests{}, errs.E(errs.NotFound, errs.CodeNotFound, "No index of the directory "+ap.dir+" lists "+ap.file+
		" in an entry Quader reads.", errs.WithCause(errors.New("apk: no upstream index lists the file")))
}

// listedFile reports whether a row of the directory's stored indexes names the file, reading the indexes through the engine until one
// does. A row counts only where the keys in force verified its index (Q-APK-71250): an index read under other keys is held to them first, as
// for a client that asks for it (verifiedNow). An index the upstream refuses is passed over as one it does not have, unless it has none of
// the others (Q-APK-61900); one the keys do not verify is passed over too, and its refusal is the answer when they verify none.
func (f *Format) listedFile(ctx context.Context, h formats.Host, rq *formats.Request, ap apkPath) (bool, error) {
	if ap.name == "" {
		return false, nil
	}
	st, err := hostPort(h)
	if err != nil {
		return false, err
	}
	keys, err := keysOf(apkMember(rq.Repo.Config))
	if err != nil {
		return false, err
	}
	repoID := rq.RepoRef().ID
	listed := func() (bool, error) {
		es, err := st.RemoteFileEntries(ctx, nil, repoID, keys.sum, ap.dir, ap.name, ap.version)
		return len(es) > 0, err
	}
	if ok, err := listed(); err != nil || ok {
		return ok, err
	}
	var unverified error
	verified := false
	ok, err := f.refused.EachFound(ctx, rq, directoryIndexes(ap.dir), func(path string, doc *formats.RemoteDocument, err error) (bool, error) {
		if err == nil {
			_, err = verifiedNow(ctx, rq, path, doc)
		}
		switch {
		case notVerified(err):
			if unverified == nil {
				unverified = err
			}
			return false, nil
		case err != nil:
			return false, err
		}
		verified = true
		return listed()
	})
	if err == nil && !ok && !verified {
		err = unverified
	}
	return ok, err
}

// indexForm reads the index at p of a remote through the engine. One the upstream refuses is absent, a negative document, only while
// another index of its directory is current: that proves that the upstream refused the path and not the credential (Q-APK-61900). A
// detached `.adb.asc` is no index and is read as it is.
func (f *Format) indexForm(ctx context.Context, rq *formats.Request, p formats.Path) (*formats.RemoteDocument, error) {
	ap, _, ok := remoteIndex(p)
	if !ok {
		return rq.Host.Remote().Metadata(ctx, rq, p, "")
	}
	return f.refused.Document(ctx, rq, p.Path, func(ctx context.Context) (bool, error) {
		for _, ix := range directoryIndexes(ap.dir) {
			if ix == p.Path || f.refused.Refused(rq, ix) {
				continue
			}
			if doc, err := rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: ix}, ""); err == nil && doc.Current() {
				return true, nil
			}
		}
		return false, nil
	})
}

func isNotFound(err error) bool {
	e, ok := errs.As(err)
	return ok && e.Kind == errs.NotFound
}

// ProbeContent implements [formats.RemoteAdapter]: the probe names the files of a version, which are all of it (R-REPO-065).
func (remoteAdapter) ProbeContent(_ context.Context, _ discover.Upstream, p formats.Probe) ([]discover.Item, error) {
	return formats.ProbeFiles(p), nil
}

// versionCanon is the format's version canon (remote-curation.md R-CUR-006): a version of R-APK-005 as written.
type versionCanon struct{}

// Canonical implements [catalog.VersionCanon].
func (versionCanon) Canonical(v string) (string, bool) {
	v = strings.TrimSpace(v)
	return v, version.Valid(v)
}

// sortedByVersion orders entries newest first by apk's order (R-APK-005), then by directory.
func sortedByVersion(es []rows.RemoteEntry) {
	slices.SortStableFunc(es, func(a, b rows.RemoteEntry) int {
		if c := version.Compare(b.Version, a.Version); c != 0 {
			return c
		}
		return strings.Compare(a.Dir, b.Dir)
	})
}
