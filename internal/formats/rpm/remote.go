package rpm

import (
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/upstreamurl"
)

// The remote class (R-RPM-015 to R-RPM-018, Q-RPM-18 to Q-RPM-22, Q-RPM-54 to Q-RPM-60, Q-RPM-680). The remote engine owns the request
// path, the freshness, the collapsing of fetches, the negative cache and the circuit (repositories-and-proxy.md R-REPO-025 to
// R-REPO-031); this file is what RPM adds to it. Every path below remote.url is the same path upstream, and every file is passed
// through byte for byte: a remote signs nothing (Q-RPM-18).
//
//	GET <root>/repodata/repomd.xml, .asc ─▶ the root's snapshot (remote_snapshot.go): both fetched in their period (600 s), the pair
//	                                        verified with rpm.upstreamKeys and stored together; a pair the keys refuse keeps the
//	                                        stored one; a changed repomd.xml enqueues rpm-remote-parse
//	GET <root>/repodata/<sha256>-<type>.<ext> ─▶ an artifact, held to the SHA-256 its name carries and to the checksum the snapshot names
//	GET <root>/repodata/<other>               ─▶ a document of the period, held to the checksum the snapshot names (PrepareFill); 404
//	                                             without asking the upstream where the snapshot names no such file (namedRepoMD)
//	                                             both refused when they send a client to another server, or are a form of
//	                                             primary that is not the list (remote_addresses.go)
//	GET <path>/<file>.rpm                     ─▶ an artifact, held to the checksum the parsed rows name (BeforeArtifact); one no row
//	                                             names yet is checked by the parse that names it (internal/formatdata/rpm),
//	                                             and its header names its version (remote_fill.go)
//	GET <root>/members/<tag>/<href>.rpm       ─▶ the same, a package of another Quader's virtual repository by the path its primary names
//	GET comps.xml, modules.yaml, updateinfo.xml ─▶ a document of the period, of its kind as an upload is (remote_files.go)
//	GET <root>/repodata/repomd.xml.key        ─▶ a document of the period, a key file as any other (remote_files.go)
//	GET any other file ─▶ a document of the period when it is a key file, .treeinfo or .discinfo, else 404 (remote_files.go)
//	GET signing-key.asc                       ─▶ rpm.upstreamKeys, 404 without (R-RPM-017)

// remoteAdapter embeds the defaults of the contract: RPM passes no query through to an upstream.
type remoteAdapter struct {
	formats.RemoteBase
	f *Format
	// port is the data port the composition root bound last (Bind): the catalogue's calls are handed an upstream and no Host.
	port *atomic.Pointer[portBox]
}

// portBox holds the bound data port for an atomic pointer.
type portBox struct{ st RemoteStore }

var (
	_ formats.RemoteAdapter       = remoteAdapter{}
	_ formats.DigestAddressed     = remoteAdapter{}
	_ formats.FactsGate           = remoteAdapter{}
	_ formats.DocumentRowsDropper = remoteAdapter{}
)

// newRemoteAdapter is the class's adapter of the format.
func newRemoteAdapter(f *Format) remoteAdapter {
	return remoteAdapter{f: f, port: &atomic.Pointer[portBox]{}}
}

// repoMDPath is the path of a root's repomd.xml.
func repoMDPath(root string) string { return underRoot(root, DirRepodata+"/"+RepoMD) }

// underRoot is the path of a file below a root.
func underRoot(root, rel string) string {
	if root == "" {
		return rel
	}
	return root + "/" + rel
}

// UpstreamRequest maps a repository path to the same path below remote.url (R-RPM-015), every segment percent-encoded again
// (R-REPO-025). The keys at the top are Quader's and never asked, nor is a member path that names no package, nor a metadata file without a
// digest in its name that the folder's stored repomd.xml does not name.
func (remoteAdapter) UpstreamRequest(ctx context.Context, rc formats.RemoteContext, p formats.Path, _ string) (*http.Request, error) {
	if rc.Upstream == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "rpm: the remote has no upstream URL")
	}
	rp, ok := parsePath(p.Path)
	if !ok || p.Folder || rp.kind == kindKey || rp.kind == kindMember && !rp.isPackage() {
		return nil, errs.E(errs.NotFound, errs.CodeRPMNotFound, "The path is not one of this RPM repository.")
	}
	if isMetadataFile(rp) && !hashedName(rp.file) {
		if _, err := namedRepoMD(ctx, rc, rp); err != nil {
			return nil, err
		}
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

// AcceptResponse refuses a repomd.xml above MaxDocumentBytes and a key file or text of the tree above maxTreeFileBytes before a byte is
// read, and bounds the body of such a file whose length is not announced; the engine bounds every other document itself.
func (remoteAdapter) AcceptResponse(p formats.Path, resp *http.Response) error {
	rp, ok := parsePath(p.Path)
	switch {
	case !ok:
	case isRepoMD(rp) && resp.StatusCode == http.StatusOK && resp.ContentLength > MaxDocumentBytes:
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge, "The upstream's "+rp.file+" is larger than 16 MiB.",
			errs.WithBound(errs.BoundUpstreamDocumentBytes, MaxDocumentBytes, resp.ContentLength))
	case isTreeFile(rp) && resp.ContentLength > maxTreeFileBytes:
		return noTreeFile()
	case isTreeFile(rp):
		resp.Body = &treeFileBody{ReadCloser: resp.Body, left: maxTreeFileBytes}
	}
	return nil
}

// ExpectsType declares that the files of a tree are not web pages: whatever type an upstream gives them (text/xml for repomd.xml,
// application/zstd or octet-stream for a metadata file, application/x-rpm or a CDN's own for a package) the engine does not block,
// however integrity.blockUnexpectedContentTypes is set (R-REPO-042). A page of HTML is no file of a tree.
func (remoteAdapter) ExpectsType(p formats.Path, mediaType string) bool {
	if _, ok := parsePath(p.Path); !ok {
		return false
	}
	mt := strings.ToLower(mediaType)
	return !strings.HasPrefix(mt, "text/html") && mt != "application/xhtml+xml"
}

// PrepareFill holds a metadata file whose name carries no digest to the checksum the root's snapshot names for it (R-RPM-016): an older
// upstream's repodata/primary.xml.gz is a document of the period, and a fetched copy that is not the file the stored repomd.xml names
// is not stored (502 upstream_integrity_mismatch), nor is one it does not name. It then examines the file as InspectFill does one whose
// name carries its digest (checkAddresses). A key file or one of the two texts of the tree is read as such (checkTreeFile), an attached
// document as an upload is (checkUpstreamDocument); repomd.xml and its signature are checked when the snapshot takes them
// (remote_snapshot.go).
func (remoteAdapter) PrepareFill(ctx context.Context, rc formats.RemoteContext, p formats.Path, _ string, body io.ReaderAt, size int64) (formats.Prepared, error) {
	rp, ok := parsePath(p.Path)
	whole := func() io.Reader { return io.NewSectionReader(body, 0, size) }
	switch {
	case !ok:
		return formats.Prepared{}, nil
	case isTreeFile(rp):
		return formats.Prepared{}, checkTreeFile(rp.file, body, size)
	case rp.kind == kindDocument:
		return formats.Prepared{}, checkUpstreamDocument(ctx, p.Path, rp.file, whole())
	case !isMetadataFile(rp) || hashedName(rp.file):
		return formats.Prepared{}, nil
	}
	md, err := namedRepoMD(ctx, rc, rp)
	if err != nil {
		return formats.Prepared{}, err
	}
	want := checksumOf(md.At(rp.location())[0])
	h := repodata.NewHash(want.typ)
	if _, err := io.Copy(h, whole()); err != nil {
		return formats.Prepared{}, errs.E(errs.Internal, errs.CodeInternal, "The fetched document cannot be read.", errs.WithCause(err))
	}
	if hex.EncodeToString(h.Sum(nil)) != want.sum {
		return formats.Prepared{}, digestMismatch(p.Path)
	}
	return formats.Prepared{}, checkAddresses(ctx, p.Path, md.Named(rp.location()), whole())
}

// digestMismatch is the 502 of a metadata file that is not the one the root's snapshot names (R-RPM-016).
func digestMismatch(p string) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamIntegrityMismatch,
		"The upstream's "+p+" is not the file its root's repomd.xml names; it is not stored.")
}

// snapshotRepoMD is the repomd.xml of a root's stored snapshot by the adapter's context, one that names nothing without a repository.
func snapshotRepoMD(ctx context.Context, rc formats.RemoteContext, root string) (*repodata.UpstreamRepoMD, error) {
	if rc.Repo == nil {
		return &repodata.UpstreamRepoMD{}, nil
	}
	st, err := remotePortOf(rc.Data)
	if err != nil {
		return nil, err
	}
	return storedRepoMD(ctx, st, rc.Repo.NumericID(), root)
}

// storedRepoMD is the repomd.xml of a root's stored snapshot, one that names nothing when the root has none.
func storedRepoMD(ctx context.Context, st RemoteStore, repoID int64, root string) (*repodata.UpstreamRepoMD, error) {
	snap, found, err := st.RemoteRoot(ctx, nil, repoID, root)
	if err != nil {
		return nil, err
	}
	if found {
		if md, err := readRepoMD(snap.RepoMD); err == nil {
			return md, nil // a stored snapshot always read; one that does not names nothing
		}
	}
	return &repodata.UpstreamRepoMD{}, nil
}

// readRepoMD reads an upstream's repomd.xml within the format's document bound. Every location is a file directly in the root's
// repodata/ that is neither repomd.xml nor its signature or key: a client reads a list of packages wherever repomd.xml says it lies, and
// a remote examines the metadata files alone (Q-RPM-212).
func readRepoMD(doc []byte) (*repodata.UpstreamRepoMD, error) {
	md, err := repodata.ReadRepoMD(doc, New().Descriptor().Limits)
	if err != nil {
		return nil, err
	}
	for _, d := range md.Data {
		if rp, ok := parsePath(d.Location); !ok || rp.root != "" || !isMetadataFile(rp) {
			return nil, &repodata.Error{File: RepoMD, Rule: "the location " + strconv.Quote(truncate(d.Location, 200)) + " of " +
				strconv.Quote(truncate(d.Type, 64)) + " is no metadata file of its " + DirRepodata + "/"}
		}
	}
	return md, nil
}

// OnFill records nothing: a remote's snapshot is taken by its handler, and its rows by the parse (R-RPM-016).
func (remoteAdapter) OnFill(context.Context, formats.Tx, formats.FillEvent) (formats.FillDecision, error) {
	return formats.FillByFetchTime, nil
}

// Rewrite returns a document unchanged: it is passed through byte for byte (Q-RPM-18).
func (remoteAdapter) Rewrite(_ context.Context, _ formats.RemoteContext, _ formats.Path, doc []byte, _ formats.LinkBuilder) ([]byte, error) {
	return doc, nil
}

// AddressedByDigest implements [formats.DigestAddressed]: a metadata file whose name carries its digest is held to it whatever
// integrity.checksumPolicy says (R-RPM-016).
func (remoteAdapter) AddressedByDigest(p formats.Path) bool {
	rp, ok := parsePath(p.Path)
	return ok && isMetadataFile(rp) && hashedName(rp.file)
}

// BeforeArtifact announces the digests an artifact is held to (R-RPM-016): a metadata file the SHA-256 or SHA-512 its name carries and the checksum
// its root's snapshot names for it; a package the checksum of the parsed rows that name its path. A package no row names yet is fetched
// without one: its header is read for its version (InspectsUnlistedFill), and the parse that names it checks it. Nothing is refused here:
// the engine refuses what does not match (502 upstream_integrity_mismatch).
func (a remoteAdapter) BeforeArtifact(ctx context.Context, h formats.Host, rq *formats.Request, p formats.Path) (formats.Digests, error) {
	d, _, err := a.BeforeArtifactWith(ctx, h, rq, p, formats.ServeFacts{})
	return d, err
}

// BeforeArtifactWith implements [formats.FactsGate]: BeforeArtifact for a caller that holds what the item lookup of the cached file read
// (have), on which a package file is decided without another statement (R-ARCH-027). The facts returned name the package and the version,
// with its epoch, the core holds the delivery rules against (R-RPM-016).
func (a remoteAdapter) BeforeArtifactWith(ctx context.Context, h formats.Host, rq *formats.Request, p formats.Path, have formats.ServeFacts) (formats.Digests, formats.ServeFacts, error) {
	rp, ok := parsePath(p.Path)
	if !ok {
		return formats.Digests{}, have, nil
	}
	if !rp.isPackage() {
		d, err := metadataDigests(ctx, h, rq.RepoRef().ID, rp)
		return d, have, err
	}
	key := a.f.ServeFactsKey(rq.RepoRef(), p)
	if !have.For(key) {
		facts, err := packageFacts(ctx, h, rq.RepoRef().ID, p.Path)
		if err != nil {
			return formats.Digests{}, have, err
		}
		have = formats.ServeFacts{Key: key, RPMRemote: facts}
	}
	var d formats.Digests
	checksum{typ: have.RPMRemote.ChecksumType, sum: have.RPMRemote.Checksum}.into(&d)
	return d, have, nil
}

// packageFacts is what the parsed row of a package file's path says of it.
func packageFacts(ctx context.Context, h formats.Host, repoID int64, p string) (formats.ServeRPMRemoteFacts, error) {
	st, ok := h.FormatData(ID).(RemoteStore)
	if !ok || st == nil {
		return formats.ServeRPMRemoteFacts{}, nil
	}
	r, found, err := remotePackageRow(ctx, st, nil, repoID, p)
	if err != nil || !found {
		return formats.ServeRPMRemoteFacts{}, err
	}
	return formats.ServeRPMRemoteFacts{
		Listed: true, ChecksumType: r.ChecksumType, Checksum: hex.EncodeToString(r.Checksum), Package: r.Name, Version: r.EVR,
	}, nil
}

// metadataDigests are the digests a metadata file is held to: none for one whose name carries no digest.
func metadataDigests(ctx context.Context, h formats.Host, repoID int64, rp rpmPath) (formats.Digests, error) {
	if !isMetadataFile(rp) || !hashedName(rp.file) {
		return formats.Digests{}, nil
	}
	st, ok := h.FormatData(ID).(RemoteStore)
	if !ok || st == nil {
		return formats.Digests{}, nil
	}
	var d formats.Digests
	n := nameDigestLen(rp.file)
	sum, _ := hex.DecodeString(rp.file[:n]) //nolint:errcheck // hashedName checked the hex digits
	if n == sha512.Size*2 {
		d.SHA512 = sum
	} else {
		d.SHA256 = sum
	}
	md, err := storedRepoMD(ctx, st, repoID, rp.root)
	if err != nil {
		return formats.Digests{}, err
	}
	if entries := md.At(rp.location()); len(entries) > 0 {
		checksumOf(entries[0]).into(&d)
	}
	return d, nil
}

// checksum is a checksum a repomd.xml or a primary names: its type as the metadata write it and its hex.
type checksum struct{ typ, sum string }

func checksumOf(d repodata.UpstreamData) checksum {
	return checksum{typ: d.ChecksumType, sum: d.Checksum}
}

// into sets the digest of the checksum's type in d: SHA-256, SHA-512 or SHA-1, the digests the engine verifies; another SHA-2 is left.
func (c checksum) into(d *formats.Digests) {
	b, err := hex.DecodeString(c.sum)
	if err != nil {
		return
	}
	switch c.typ {
	case "sha256":
		if d.SHA256 == nil || len(b) == sha256.Size {
			d.SHA256 = b
		}
	case "sha512":
		d.SHA512 = b
	case "sha", "sha1":
		d.SHA1 = b
	}
}

// DropDocumentRows implements [formats.DocumentRowsDropper]: the cache cleanup that removes a root's stored repomd.xml takes the root's
// snapshot and rows along, in the cleanup's transaction (storage.md R-STOR-045); the next request fetches the pair again. After a change
// of the upstream address (e.Evidence) every root goes, whether its repomd.xml was still stored or not, with the records of the roots the
// upstream before did not serve (R-RPM-018).
func (remoteAdapter) DropDocumentRows(ctx context.Context, tx formats.Tx, e formats.RemovedDocuments) error {
	if e.Evidence {
		st, err := remotePortOf(e.Data)
		if err != nil {
			return err
		}
		return st.DropRemoteTree(ctx, tx, e.Repo.ID)
	}
	var roots []string
	for _, d := range e.Documents {
		if rp, ok := parsePath(d.Path.Path); ok && rp.kind == kindRepodata && rp.file == RepoMD {
			roots = append(roots, rp.root)
		}
	}
	if len(roots) == 0 {
		return nil
	}
	st, err := remotePortOf(e.Data)
	if err != nil {
		return err
	}
	return st.DropRemoteRoots(ctx, tx, e.Repo.ID, roots)
}

// ProbeContent implements [formats.RemoteAdapter]: a package file is the whole of its version for its architecture, and the probe names
// it (R-REPO-065).
func (remoteAdapter) ProbeContent(_ context.Context, _ discover.Upstream, p formats.Probe) ([]discover.Item, error) {
	return formats.ProbeFiles(p), nil
}

// rpmMember is the rpm member of a stored repository document, nil without one.
func rpmMember(config []byte) json.RawMessage {
	var doc struct {
		RPM json.RawMessage `json:"rpm"`
	}
	_ = json.Unmarshal(config, &doc) //nolint:errcheck // a document the service stored reads; one written around it has no keys
	return doc.RPM
}

// remotePackageRow is the row of a cached package's path in its first root, false when none names it.
func remotePackageRow(ctx context.Context, st RemoteStore, tx formats.Tx, repoID int64, p string) (rows.RemotePackage, bool, error) {
	rs, err := st.RemotePackageAt(ctx, tx, repoID, p)
	if err != nil || len(rs) == 0 {
		return rows.RemotePackage{}, false, err
	}
	return rs[0], true, nil
}
