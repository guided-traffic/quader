package conda

import (
	"cmp"
	"context"
	"encoding/hex"
	"io"
	"net/http"
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The answers of a remote repository (R-CONDA-012 to R-CONDA-014): the upstream's documents as the engine keeps them (fresh 1,200 s,
// revalidated by their ETag, an absence remembered 600 s, a stored copy served while the upstream fails), its shards and package files
// as items fetched once. The headers are a local's (R-CONDA-006, R-CONDA-007): an index revalidated on every use, a shard and a file
// immutable.

// absent is the 404 of a document the upstream does not have, with the engine's Cache-Status.
func absent(path string, doc *formats.RemoteDocument) error {
	return errs.NotFoundBecause("the upstream has no "+path, errs.WithHeader("Cache-Status", doc.Status.Header))
}

// cacheStatus passes the engine's Cache-Status of a document on (R-REPO-047).
func cacheStatus(w http.ResponseWriter, doc *formats.RemoteDocument) {
	if doc.Status.Header != "" {
		w.Header().Set("Cache-Status", doc.Status.Header)
	}
}

// docETag is the strong validator of a stored document as the remote serves it: its digest and the form it is served in.
func docETag(digest [32]byte, form string) string {
	return `"` + hex.EncodeToString(digest[:16]) + form + `"`
}

// handleRemoteShardIndex is GET and HEAD of `<subdir>/repodata_shards.msgpack.zst` of a remote (R-CONDA-012): the index it serves
// (servedIndex), so a revalidation costs the engine's lookup alone. An upstream without one is 404, which every client takes as a subdir
// without shards (R-CONDA-013). A caller whose read depends on the package gets that rendition without the names it may not read
// (viewedIndex), and makes the remote fetch an index it has not stored (remoteFilter, Q-CONDA-68).
func (f *Format) handleRemoteShardIndex(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	cp, ok := parsePath(rq.Path.Path)
	if !ok {
		return notFound(rq.Path.Path)
	}
	rq, view, err := remoteFilter(ctx, rq, cp.path())
	if err != nil {
		return err
	}
	s, err := f.indexDoc(ctx, rq, cp.subdir)
	if err != nil {
		return err
	}
	if s.absent() {
		return absent(cp.path(), s.doc)
	}
	cacheStatus(w, s.doc)
	ifNone, etag := rq.Header.Get("If-None-Match"), ""
	var body []byte
	if view != nil {
		body, etag, err = f.viewedIndex(ctx, rq, s, view, ifNone)
	} else if etag = keyETag(s.key); !ifNoneMatch(ifNone, etag) {
		body, err = f.indexBody(ctx, rq, s)
	}
	switch {
	case err != nil:
		return err
	case body == nil:
		return notModified(w, etag, s.doc.FetchedAt)
	}
	return writeIndex(w, rq.Method, mediaShardIndex, body, etag, s.doc.FetchedAt)
}

// viewedIndex is a remote's shard index as a caller whose read depends on the package gets it, with its ETag; the body is nil when ifNone
// names the ETag. It is kept under the caller's read set, so a revalidation reads no index and one filtering serves every caller of the
// set (Q-CONDA-36150). What it is filtered from is read, and fetched, by each caller for itself before that: a refusal of a fetch is its
// caller's own. A caller without a read set gets it filtered at the request, with the ETag of its bytes.
func (f *Format) viewedIndex(ctx context.Context, rq *formats.Request, s served, v *callerView, ifNone string) (body []byte, etag string, err error) {
	key, keyed := v.key(rq, s.key)
	if keyed {
		if etag = keyETag(key); ifNoneMatch(ifNone, etag) {
			return nil, etag, nil
		}
		if body, ok := rq.Host.Renditions().Get(key); ok {
			return body, etag, nil
		}
	}
	whole, err := f.indexBody(ctx, rq, s)
	if err != nil {
		return nil, "", err
	}
	mine := func(ctx context.Context) ([]byte, error) {
		work := workmem.NewMeter(ctx, classicChargeStep)
		defer work.Release()
		return filterIndex(ctx, work, whole, v.reads)
	}
	if keyed {
		body, err = rq.Host.Renditions().Load(ctx, key, mine)
		return body, etag, err
	}
	if body, err = mine(ctx); err != nil {
		return nil, "", err
	}
	if etag = contentETag(body); ifNoneMatch(ifNone, etag) {
		return nil, etag, nil
	}
	return body, etag, nil
}

// served is a remote's shard index of a subdir as servedIndex reads it.
type served struct {
	// subdir and doc are the stored upstream document's; doc is negative, or without Bytes, for an upstream without a shard index of it.
	subdir string
	doc    *formats.RemoteDocument
	// key is the rendition's key; body its bytes, nil for an absent document and before indexBody.
	key  formats.RenditionKey
	body []byte
}

// absent is whether the upstream has no shard index of the subdir.
func (s served) absent() bool { return s.doc.Status.Negative || s.doc.Bytes == nil }

// servedIndex is a remote's shard index of a subdir as it serves it to a caller who reads every package (R-CONDA-012, R-CONDA-015): the
// stored upstream document (indexDoc) and its rendition (indexBody).
func (f *Format) servedIndex(ctx context.Context, rq *formats.Request, subdir string) (served, error) {
	s, err := f.indexDoc(ctx, rq, subdir)
	if err != nil || s.absent() {
		return s, err
	}
	s.body, err = f.indexBody(ctx, rq, s)
	return s, err
}

// indexDoc is the stored upstream shard index of a subdir and the key of its rendition: the document's digest and the rules' fingerprint.
func (f *Format) indexDoc(ctx context.Context, rq *formats.Request, subdir string) (served, error) {
	p := subdir + "/" + FileShardIndex
	doc, err := f.shardIndexDoc(ctx, rq, subdir, needCurrent)
	if err != nil {
		return served{}, err
	}
	return served{subdir: subdir, doc: doc, key: formats.RenditionKey{
		Repo: rq.RepoRef(), Variant: p + "@" + hex.EncodeToString(doc.Digest[:]) + "#" + formats.Delivery(rq).Fingerprint(), Encoding: "identity",
		RenderVersion: RenderVersion,
	}}, nil
}

// indexBody is the rendition of s: the stored index with its bases rewritten to "" (Q-CONDA-8), without channel_relations (Q-CONDA-83)
// and, under delivery rules, with the delivered names (renderDelivered).
func (f *Format) indexBody(ctx context.Context, rq *formats.Request, s served) ([]byte, error) {
	if body, ok := rq.Host.Renditions().Get(s.key); ok {
		return body, nil
	}
	work := workmem.NewMeter(ctx, classicChargeStep)
	defer work.Release()
	stored, err := storedBytesOf(ctx, work, s.doc)
	if err != nil {
		return nil, err
	}
	var body []byte
	if set := formats.Delivery(rq); set == nil {
		body, err = rewriteIndex(ctx, work, stored)
	} else {
		var d deliveredIndex
		d, err = f.renderDelivered(ctx, rq, work, s.subdir, stored, set)
		body = d.body
	}
	if err != nil {
		return nil, err
	}
	rq.Host.Renditions().Put(s.key, body)
	return body, nil
}

// storedBytesOf reads a stored document whole, charged to work before it is read.
func storedBytesOf(ctx context.Context, work *workmem.Meter, doc *formats.RemoteDocument) ([]byte, error) {
	if err := work.Add(doc.Size); err != nil {
		return nil, err
	}
	return doc.Bytes(ctx)
}

// filterIndex is a shard index with the names filter lets pass, each with the hash it has there: a remote's as a caller whose read depends
// on the package gets it, so every shard the caller asks for is that index's (R-CONDA-015, Q-CONDA-47).
func filterIndex(ctx context.Context, work *workmem.Meter, body []byte, filter nameFilter) ([]byte, error) {
	ix, err := readIndex(ctx, work, body)
	if err != nil {
		return nil, err
	}
	if err := keepNames(work, ix); err != nil {
		return nil, err
	}
	for name := range ix.Shards {
		if !filter(name) {
			delete(ix.Shards, name)
		}
	}
	return packIndex(work, ix)
}

// handleRemoteRepodata is GET and HEAD of `<subdir>/repodata.json` and `.json.zst` of a remote (R-CONDA-013, Q-CONDA-9): the upstream's
// repodata.json.zst stored once, `.zst` served as stored and repodata.json decompressed while it is sent, never whole in memory. An
// upstream without a .zst is asked for repodata.json, which is served as stored; its .zst is then 404, as is one it refuses while another
// index of the subdir is read (classicDoc). An upstream without either is 404.
// An index that names other channels is served without that member (serveClassic). Under delivery rules the remote's build is served
// (R-CONDA-018, handlers_built.go). A caller whose read depends on the package gets either filtered (kept.go).
func (f *Format) handleRemoteRepodata(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	cp, ok := parsePath(rq.Path.Path)
	if !ok {
		return notFound(rq.Path.Path)
	}
	rq, view, err := remoteFilter(ctx, rq, cp.path())
	if err != nil {
		return err
	}
	wantZst := cp.kind == kindRepodataZst
	doc, storedZst, err := f.classicDoc(ctx, rq, cp.subdir, wantZst)
	if err != nil {
		return err
	}
	if doc.Status.Negative || doc.Open == nil {
		return absent(cp.path(), doc)
	}
	cacheStatus(w, doc)
	if set := formats.Delivery(rq); set != nil {
		// Under rules the build is served (R-CONDA-018): the stored index filtered once per state, not per request.
		b, err := remoteBuilt(ctx, rq, set, cp.subdir)
		if err != nil {
			return err
		}
		if view == nil {
			return serveBuild(ctx, rq, w, b, cp)
		}
		st, err := hostPort(rq.Host)
		if err != nil {
			return err
		}
		return filteredBuild(st, b, cp, classicKeep(nil, view.reads)).serve(ctx, rq, w, cp, b.Doc.SHA256, view.fingerprint(), f.heldFiltered(), f.merges)
	}
	if view != nil {
		return filteredDoc(doc, storedZst, cp, classicKeep(nil, view.reads)).serve(ctx, rq, w, cp, doc.Digest, view.fingerprint(), f.heldFiltered(), f.merges)
	}
	return f.serveClassic(ctx, rq, w, doc, storedZst, wantZst)
}

// classicMedia is the media type of a classic index in one of its two forms.
func classicMedia(zst bool) string {
	if zst {
		return mediaRepodataZst
	}
	return mediaRepodata
}

// serveClassic answers a remote's classic index to a caller who reads every package (R-CONDA-013): as stored, or decompressed while it is
// sent; one that names other channels as a copy without that member, compressed again for a .zst, which has no length known before it is
// sent and a validator of its own (Q-CONDA-84).
func (f *Format) serveClassic(ctx context.Context, rq *formats.Request, w http.ResponseWriter, doc *formats.RemoteDocument, storedZst, wantZst bool) error {
	cut, err := f.relationsOf(ctx, doc, storedZst)
	if err != nil {
		return err
	}
	whole := cut == repodata.Span{}
	inflate := storedZst && (!wantZst || !whole)
	form := ""
	if storedZst && !wantZst {
		form = "-json"
	}
	if !whole {
		form += "-cut"
	}
	etag := docETag(doc.Digest, form)
	if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		return notModified(w, etag, doc.FetchedAt)
	}
	release, err := streamRoom(ctx, rq.Method, wantZst && !whole)
	if err != nil {
		return err
	}
	defer release()
	indexHeaders(w, etag, doc.FetchedAt)
	h := w.Header()
	h.Set("Content-Type", classicMedia(wantZst))
	if whole && !inflate {
		h.Set("Content-Length", strconv.FormatInt(doc.Size, 10))
	}
	if rq.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return nil
	}
	rc, err := openDoc(ctx, doc, inflate)
	if err != nil {
		h.Del("Content-Length")
		return err
	}
	defer rc.Close()
	w.WriteHeader(http.StatusOK)
	if whole {
		_, err = io.Copy(w, rc)
		return err
	}
	return writeCut(w, rc, cut, wantZst)
}

// handleRemoteShard is GET and HEAD of `<subdir>/<hex>.msgpack.zst` of a remote (R-CONDA-012): the stored shard, also after the
// upstream's index stopped naming it; otherwise one fetch from the index's shards base, held to its hash and its name (Q-CONDA-42). A hash the
// stored index does not name is 404 and asks the upstream nothing (the gate, BeforeArtifact). Under rules, delivery.go answers first.
func (f *Format) handleRemoteShard(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	cp, ok := parsePath(rq.Path.Path)
	if !ok || cp.kind != kindShard {
		return notFound(rq.Path.Path)
	}
	rq, view, err := remoteFilter(ctx, rq, cp.path())
	if err != nil {
		return err
	}
	set := formats.Delivery(rq)
	if view != nil {
		if ok, err := f.shardReadable(ctx, rq, cp, set, view.reads); err != nil || !ok {
			return cmp.Or(err, notFound("shard "+cp.path()))
		}
	}
	if set != nil {
		if handled, err := f.deliveredShard(ctx, rq, w, cp, set); handled || err != nil {
			return err
		}
	}
	return rq.Host.Remote().Artifact(ctx, rq, formats.Path{Path: cp.path()}, formats.Digests{}, fileWriter{ResponseWriter: w})
}

// handleRemoteFile answers GET and HEAD of a remote's package file, whose read the caller passed (R-CONDA-014): the stored item, or one
// fetch from the index's base, held to its record (Q-CONDA-10). The engine refuses a version the rules do not deliver before it asks the
// gate. A HEAD names the file without sending it: a probe of that file (R-REPO-065), as VersionProbe names it among the version's.
func (f *Format) handleRemoteFile(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	cp, ok := parsePath(rq.Path.Path)
	if !ok || cp.kind != kindFile {
		return notFound(rq.Path.Path)
	}
	p := formats.Path{Path: cp.path()}
	if err := rq.Host.Remote().Artifact(ctx, rq, p, formats.Digests{}, fileWriter{ResponseWriter: w}); err != nil {
		return err
	}
	if rq.Method == http.MethodHead {
		rq.Host.Remote().Probed(ctx, rq, formats.Probe{Name: cp.file.Name, Version: cp.file.Version, Files: []formats.Path{p}})
	}
	return nil
}

// handleRemoteTerms is GET and HEAD of `terms.json` of a remote (R-CONDA-013, Q-CONDA-13): the upstream's terms as it serves them, so
// that conda's terms plugin sees them through Quader; an upstream without terms is 404.
func (f *Format) handleRemoteTerms(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Path: FileTerms, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	doc, err := rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: FileTerms}, "")
	if err != nil {
		return err
	}
	if doc.Status.Negative || doc.Bytes == nil {
		return absent(FileTerms, doc)
	}
	cacheStatus(w, doc)
	etag := docETag(doc.Digest, "")
	if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		return notModified(w, etag, doc.FetchedAt)
	}
	body, err := doc.Bytes(ctx)
	if err != nil {
		return err
	}
	return writeIndex(w, rq.Method, mediaRepodata, body, etag, doc.FetchedAt)
}
