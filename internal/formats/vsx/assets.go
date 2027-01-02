package vsx

import (
	"context"
	"encoding/hex"
	"errors"
	"io"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/formats/vsx/platform"
	"github.com/guided-traffic/quader/internal/formats/vsx/vsix"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The gallery's files of a version (R-VSX-008): an asset by its type, and a member of the .vsix for the editors' web resources. The
// targetPlatform of the query names the platform, universal where it is absent; redirect and install are ignored.
//
//	VSIXPackage                       ─▶ the .vsix, as api/…/file/<…>.vsix answers it (Download, filled on the first request)
//	Manifest, VsixManifest, Content.Details, Content.Changelog, Content.License, Icons.Default
//	                                  ─▶ the version's document the upstream lists (its manifest, vsixmanifest, readme, changelog,
//	                                     license, icon), fetched once from the address its page names and kept (Q-VSX-52); a manifest
//	                                     the upstream does not list is read from the .vsix
//	WebResources/<member>, unpkg/<member>
//	                                  ─▶ the member of the stored .vsix below extension/, read through the untrusted zip reader after
//	                                     the checks of a download of the .vsix; a .vsix not yet stored is filled first (Q-VSX-53). The
//	                                     replica keeps the directory of a .vsix it read a member of (Q-VSX-16920)
//
// VsixSignature and PublicKey are not answered here (Q-VSX-13): Open VSX's REST answers carry them (R-VSX-010).

// maxWebResourceBytes bounds a member of a .vsix the gallery answers: the largest a browser loads as one script of an extension.
const maxWebResourceBytes = 16 << 20

// memberPrefix is the folder of a .vsix that holds the extension; the members outside it are the package's own.
const memberPrefix = "extension/"

// handleAsset is GET vscode/asset/<ns>/<ext>/<v>/<type>[/<path>].
func (f *Format) handleAsset(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	asset, member := rq.Params.Get(paramAsset), rq.Params.Get(paramPath)
	l, err := assetVersion(rq)
	if err != nil {
		return err
	}
	switch {
	case asset == assetVSIX && member == "":
		return f.serveVSIX(ctx, rq, w, l)
	case asset == assetWebResources && member != "":
		return f.serveMember(ctx, rq, w, l, member)
	}
	kind, ok := assetKind(asset)
	if !ok || member != "" {
		return notFound("asset " + short(asset) + " of " + l.ext.id() + " " + l.version)
	}
	return f.serveVersionDocument(ctx, rq, w, l.as(kind))
}

// handleUnpkg is GET vscode/unpkg/<ns>/<ext>/<v>/<member>: a member of the .vsix below extension/, as WebResources answers it.
func (f *Format) handleUnpkg(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	l, err := assetVersion(rq)
	if err != nil {
		return err
	}
	return f.serveMember(ctx, rq, w, l, rq.Params.Get(paramPath))
}

// assetVersion is the .vsix of the version a gallery route names, of the platform its targetPlatform names: universal where it is
// absent. An alias in the version's place names no file.
func assetVersion(rq *formats.Request) (location, error) {
	l, ok := versionVSIX(rq.Params)
	if !ok {
		return location{}, notFound("version " + short(rq.Params.Get(paramVersion)) + " of " + short(rq.Params.Get(paramID)))
	}
	tp, err := platform.ParseParam(rq.URL.Query().Get("targetPlatform"))
	if err != nil {
		return location{}, err
	}
	l.platform = tp
	return l, nil
}

// serveVSIX answers the .vsix of a version and platform as the file route does (handleFile): the gates of R-VSX-021 first, the listing,
// the .sha256 and the signature before the first byte is fetched, the bytes held to the digest; a HEAD is a probe.
func (f *Format) serveVSIX(ctx context.Context, rq *formats.Request, w http.ResponseWriter, l location) error {
	p := formats.Path{Path: l.stored()}
	if err := readable(ctx, rq, l, rules.KindArtifact); err != nil {
		return err
	}
	switch rq.RepoRef().Class {
	case formats.Local:
		return serveHeld(ctx, rq, w, l)
	case formats.Virtual:
		return f.serveVirtualVSIX(ctx, rq, w, l)
	}
	_, cached, err := rq.Host.Remote().Cached(ctx, rq, p)
	lost := errs.ContentLost(err) && !rq.CacheView // the engine fetches it again (Q-REPO-202)
	if err != nil && !lost {
		return err
	}
	var d formats.Digests
	if !cached && !rq.CacheView {
		var unprepared error
		if d, unprepared = prepareVSIX(ctx, rq.Host, rq, l); unprepared != nil {
			if lost {
				return errs.LostUnfilled(err, unprepared, true)
			}
			return unprepared
		}
	}
	if err := rq.Host.Remote().Artifact(ctx, rq, p, d, immutableWriter{w}); err != nil {
		return err
	}
	if rq.Method == http.MethodHead {
		rq.Host.Remote().Probed(ctx, rq, formats.Probe{Name: l.ext.id(), Version: l.version, Files: []formats.Path{p}})
	}
	return nil
}

// serveVersionDocument answers a document of a version the upstream lists: the stored copy, or, where none is stored, the copy fetched
// now from the address the version's page names, once the pages say the upstream lists it. A manifest the upstream does not list is read
// from the .vsix. A local's is read out of its stored .vsix. The readme is the repository's wiki: a caller who may not read it is answered
// as if the version had none (R-AUTHZ-034, Q-VSX-73). A virtual answers as the member whose version it lists.
func (f *Format) serveVersionDocument(ctx context.Context, rq *formats.Request, w http.ResponseWriter, l location) error {
	if rq.RepoRef().Class == formats.Virtual {
		return f.fromMember(ctx, rq, w, l, rules.KindDocument, func(mrq *formats.Request) error { return f.serveVersionDocument(ctx, mrq, w, l) })
	}
	if err := readable(ctx, rq, l, rules.KindDocument); err != nil {
		return err
	}
	if l.kind == fileReadme && !wikiReadable(ctx, rq, l.ext) {
		return notFound(l.kind.upstreamFile() + " of " + l.ext.id() + " " + l.version)
	}
	if rq.RepoRef().Class == formats.Local {
		return f.serveHeldDocument(ctx, rq, w, l)
	}
	p := formats.Path{Path: l.stored()}
	state, err := rq.Host.Remote().EntryState(ctx, rq, p)
	if err != nil {
		return err
	}
	if !state.Stored {
		o, err := listedObject(ctx, rq.Host, rq, l)
		if err != nil {
			return err
		}
		if held, err := objectHeldBack(ctx, rq.Host, rq, l, o); err != nil || held {
			if err == nil {
				err = notFound("version " + l.version + " of " + l.ext.id())
			}
			return err
		}
		if o.Files[l.kind.upstreamFile()] == "" {
			if l.kind == fileManifest {
				// The manifest is a document of the version, and its own read was decided above (Q-VSX-52).
				return f.answerMember(ctx, rq, w, l.as(fileVSIX), vsix.PackageMember)
			}
			return notFound(l.kind.upstreamFile() + " of " + l.ext.id() + " " + l.version)
		}
	}
	doc, err := rq.Host.Remote().Metadata(ctx, rq, p, "")
	if e, ok := errs.As(err); ok && e.Kind == errs.NotFound {
		return notFound(l.kind.upstreamFile() + " of " + l.ext.id() + " " + l.version)
	}
	if err != nil {
		return err
	}
	if doc.Status.Header != "" {
		w.Header().Set("Cache-Status", doc.Status.Header)
	}
	if doc.Status.Negative {
		return notFound(l.kind.upstreamFile() + " of " + l.ext.id() + " " + l.version)
	}
	body, err := doc.Bytes(ctx)
	if err != nil {
		return err
	}
	return writeFile(rq, w, body, `"`+hex.EncodeToString(doc.Digest[:])+`"`, documentMedia(l.kind, body))
}

// documentType reports a media type the upstream may serve a version's document as, besides the bytes a store serves anything as
// (ExpectsType): a web page in its place is none.
func documentType(k fileKind, t string) bool {
	switch k {
	case fileManifest:
		return t == mediaJSON || t == "text/json" || t == "text/plain"
	case fileVSIXManifest:
		return t == "application/xml" || t == "text/xml" || t == "text/plain"
	case fileIcon:
		return strings.HasPrefix(t, "image/")
	}
	return t == "text/plain" || t == "text/markdown" || t == "text/x-markdown"
}

// documentMedia is the type a version's document is answered with, whatever the upstream sent: an icon by its bytes, PNG, JPEG, GIF or
// WebP and bytes otherwise, so that no document is answered as a page a browser would run.
func documentMedia(k fileKind, body []byte) string {
	switch k {
	case fileManifest:
		return mediaJSON
	case fileVSIXManifest:
		return "application/xml"
	case fileReadme, fileChangelog:
		return "text/markdown; charset=utf-8"
	case fileLicense:
		return mediaText
	}
	switch t := http.DetectContentType(body); t {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		return t
	}
	return "application/octet-stream"
}

// serveMember answers a member of the .vsix below extension/: the checks of a download of the .vsix decide it, as it is read from the
// .vsix; a member that is not there, a folder and one above maxWebResourceBytes are not answered, and neither is the readme for a caller
// who may not read the repository's wiki (Q-VSX-73). A virtual answers as the member whose version it lists.
func (f *Format) serveMember(ctx context.Context, rq *formats.Request, w http.ResponseWriter, l location, member string) error {
	if !strings.HasPrefix(member, memberPrefix) || strings.HasSuffix(member, "/") {
		return notFound(memberName(l, member))
	}
	if rq.RepoRef().Class == formats.Virtual {
		return f.fromMember(ctx, rq, w, l, rules.KindArtifact, func(mrq *formats.Request) error { return f.serveMember(ctx, mrq, w, l, member) })
	}
	if err := readable(ctx, rq, l, rules.KindArtifact); err != nil {
		return err
	}
	return f.answerMember(ctx, rq, w, l, member)
}

// memberName names a member of a .vsix in a refusal.
func memberName(l location, member string) string {
	return "file " + short(member) + " in " + l.fileName()
}

// answerMember is serveMember once the read is decided, on the .vsix or on the document the member is. A stored .vsix of a remote whose
// object the read finds lost, which marks its blob, is fetched again once; a second loss is the answer (Q-REPO-202), and so is the first
// on a remote that stores no artifact.
func (f *Format) answerMember(ctx context.Context, rq *formats.Request, w http.ResponseWriter, l location, member string) error {
	it, err := storedVSIX(ctx, rq, l)
	if err != nil {
		return err
	}
	lost := f.answerMemberOf(ctx, rq, w, l, it, member)
	if !errs.ContentLost(lost) || rq.RepoRef().Class != formats.Remote || rq.CacheView || storesNone(rq) {
		return lost
	}
	d, err := prepareVSIX(ctx, rq.Host, rq, l)
	if err != nil {
		return errs.LostUnfilled(lost, err, true)
	}
	if it, err = fetchVSIX(ctx, rq, l, d); err != nil {
		return err
	}
	return f.answerMemberOf(ctx, rq, w, l, it, member)
}

// answerMemberOf answers a member of a stored .vsix after the checks of the .vsix's download. An error is returned before anything is
// written.
func (f *Format) answerMemberOf(ctx context.Context, rq *formats.Request, w http.ResponseWriter, l location, it formats.Item, member string) error {
	what := memberName(l, member)
	if err := rq.Host.Items().Check(ctx, rq, it); err != nil {
		return err
	}
	if !wikiReadable(ctx, rq, l.ext) {
		if readme, err := f.readmeMember(ctx, rq, it, member); err != nil {
			return err
		} else if readme {
			return notFound(what)
		}
	}
	body, err := f.readMember(ctx, rq, it, member)
	if err != nil {
		return err
	}
	if body == nil {
		return notFound(what)
	}
	media := mime.TypeByExtension(path.Ext(member))
	if media == "" {
		media = "application/octet-stream"
	}
	return writeFile(rq, w, body, etagOf(body), media)
}

// readMember reads a member of a stored .vsix through the untrusted zip reader within the format's bounds and maxWebResourceBytes: nil
// for a member the archive does not hold. The work memory is charged to the replica's memory guard first.
func (f *Format) readMember(ctx context.Context, rq *formats.Request, it formats.Item, member string) ([]byte, error) {
	release, err := workmem.Charge(ctx, min(it.Size, maxBlocks*readBlock)+maxWebResourceBytes)
	if err != nil {
		return nil, err
	}
	defer release()
	z, err := f.openHeld(ctx, rq, it)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	for _, e := range z.Entries() {
		if e.Name == member && !e.Dir {
			return z.ReadEntry(e, maxWebResourceBytes)
		}
	}
	return nil, nil
}

// openHeld opens a stored .vsix, which it reads by ranges, through the untrusted zip reader within the format's bounds. The replica keeps
// its directory (Q-VSX-16920), so the next member read of it costs the blocks the member lies in.
func (f *Format) openHeld(ctx context.Context, rq *formats.Request, it formats.Item) (*untrusted.ZipReader, error) {
	st, err := portOf(rq.Host.FormatData(ID))
	if err != nil {
		return nil, err
	}
	ra := &blockReader{ctx: ctx, size: it.Size, blocks: map[int64][]byte{}, open: func(ctx context.Context, off, n int64) (io.ReadCloser, error) {
		return rq.Host.Items().OpenRange(ctx, it, off, n)
	}}
	return vsix.OpenStored(ctx, ra, it.Size, it.Digests.SHA256, f.limits(), st)
}

// storedVSIX is the stored .vsix of a version and platform, filled first by a remote that has none: the listing, the .sha256 and the
// signature as the file route reads them, then the fetch of a GET whose bytes go to the store alone. The cache view fills nothing, and a
// remote that stores no artifact fetches no .vsix for a file inside it (R-REPO-044).
func storedVSIX(ctx context.Context, rq *formats.Request, l location) (formats.Item, error) {
	if rq.RepoRef().Class == formats.Local {
		return heldVSIX(ctx, rq, l)
	}
	p := formats.Path{Path: l.stored()}
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), p)
	if err != nil || found && !it.Folder {
		return it, err
	}
	if rq.CacheView || storesNone(rq) {
		return formats.Item{}, notFound("file " + l.fileName())
	}
	d, err := prepareVSIX(ctx, rq.Host, rq, l)
	if err != nil {
		return formats.Item{}, err
	}
	return fetchVSIX(ctx, rq, l, d)
}

// storesNone says that the request's repository is a remote that passes artifacts through (cache.storeArtifacts false).
func storesNone(rq *formats.Request) bool {
	s, ok := rq.Repo.Remote()
	return ok && !s.Cache.StoreArtifacts
}

// fetchVSIX has the engine store the .vsix, held to the digest, and reads the stored item.
func fetchVSIX(ctx context.Context, rq *formats.Request, l location, d formats.Digests) (formats.Item, error) {
	p := formats.Path{Path: l.stored()}
	if _, err := rq.Host.Remote().FetchOwn(ctx, rq, p, d, 0); err != nil {
		if errors.Is(err, formats.ErrOwnFetchCut) {
			return formats.Item{}, notStoredVSIX(l, err)
		}
		return formats.Item{}, err
	}
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), p)
	if err == nil && (!found || it.Folder) {
		err = notStoredVSIX(l, nil)
	}
	return it, err
}

func notStoredVSIX(l location, cause error) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The .vsix of "+l.ext.id()+" "+l.version+" could not be stored.", errs.WithCause(cause))
}

// writeFile answers a file the format read whole: its ETag and the answers of If-None-Match, immutable as a version's files are.
func writeFile(rq *formats.Request, w http.ResponseWriter, body []byte, etag, media string) error {
	h := w.Header()
	h.Set("ETag", etag)
	h.Set("Cache-Control", fileCacheControl)
	h.Set("X-Content-Type-Options", "nosniff")
	if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	h.Set("Content-Type", media)
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if rq.Method == http.MethodHead {
		return nil
	}
	_, err := w.Write(body)
	return err
}

// The blocks a read keeps of a stored .vsix while it runs: the zip reader reads the directory, every local header and a member in small
// pieces, each of which would otherwise be a ranged read of the object store.
const (
	readBlock = 256 << 10
	maxBlocks = 32
)

// blockReader reads a stored .vsix by ranged reads of readBlock bytes, at most maxBlocks of them kept.
type blockReader struct {
	ctx    context.Context
	size   int64
	blocks map[int64][]byte
	open   func(ctx context.Context, off, n int64) (io.ReadCloser, error)
}

func (b *blockReader) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 {
		return 0, errors.New("vsx: a negative offset")
	}
	n := 0
	for n < len(p) && off+int64(n) < b.size {
		at := off + int64(n)
		blk, err := b.block(at / readBlock)
		if err != nil {
			return n, err
		}
		n += copy(p[n:], blk[at%readBlock:])
	}
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

func (b *blockReader) block(i int64) ([]byte, error) {
	if blk, ok := b.blocks[i]; ok {
		return blk, nil
	}
	if len(b.blocks) >= maxBlocks {
		clear(b.blocks)
	}
	from := i * readBlock
	n := min(readBlock, b.size-from)
	rc, err := b.open(b.ctx, from, n)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	blk := make([]byte, n)
	if _, err := io.ReadFull(rc, blk); err != nil {
		return nil, err
	}
	b.blocks[i] = blk
	return blk, nil
}
