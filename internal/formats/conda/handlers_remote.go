package conda

import (
	"context"
	"encoding/hex"
	"io"
	"net/http"
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// The answers of a remote repository (R-CONDA-012 to R-CONDA-014): the upstream's documents as the engine keeps them (fresh 1,200 s,
// revalidated by their ETag, an absence remembered 600 s, a stored copy served while the upstream fails), its shards and package files
// as items fetched once. The headers are a local's (R-CONDA-006, R-CONDA-007): an index revalidated on every use, a shard and a file
// immutable.

// remoteRead decides a caller's read of a remote's document or shard: a caller who reads every package of the repository is served; one
// whose read depends on the package gets 404 until the remote's indexes are filtered for it (R-CONDA-015, H-4104), and one who reads
// nothing the refusal of the path.
func remoteRead(ctx context.Context, rq *formats.Request, path string) error {
	all, err := readAccess(ctx, rq, path)
	if err != nil || all {
		return err
	}
	return errs.NotFoundBecause("a remote Conda repository serves its indexes and shards to a caller who may read every package of it " +
		"(formats/conda.md H-4104)")
}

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

// handleRemoteShardIndex is GET and HEAD of `<subdir>/repodata_shards.msgpack.zst` of a remote (R-CONDA-012): the stored upstream index
// with its bases rewritten to "" (Q-CONDA-8), kept in the rendition cache under the stored document's digest, so a revalidation costs the
// engine's lookup alone. An upstream without one is 404, which every client takes as a subdir without shards (R-CONDA-013).
func (f *Format) handleRemoteShardIndex(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	cp, ok := parsePath(rq.Path.Path)
	if !ok {
		return notFound(rq.Path.Path)
	}
	if err := remoteRead(ctx, rq, cp.path()); err != nil {
		return err
	}
	doc, err := rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: cp.path()}, "")
	if err != nil {
		return err
	}
	if doc.Status.Negative || doc.Bytes == nil {
		return absent(cp.path(), doc)
	}
	cacheStatus(w, doc)
	set := formats.Delivery(rq)
	key := formats.RenditionKey{
		Repo: rq.RepoRef(), Variant: cp.path() + "@" + hex.EncodeToString(doc.Digest[:]) + "#" + set.Fingerprint(), Encoding: "identity",
		RenderVersion: RenderVersion,
	}
	etag := keyETag(key, nil)
	if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		return notModified(w, etag, doc.FetchedAt)
	}
	body, ok := rq.Host.Renditions().Get(key)
	if !ok {
		stored, err := doc.Bytes(ctx)
		if err != nil {
			return err
		}
		if set == nil {
			body, err = rewriteIndex(stored)
		} else {
			var d deliveredIndex
			d, err = f.renderDelivered(ctx, rq, cp.subdir, stored, set)
			body = d.body
		}
		if err != nil {
			return err
		}
		rq.Host.Renditions().Put(key, body)
	}
	return writeIndex(w, rq.Method, mediaShardIndex, body, etag, doc.FetchedAt)
}

// handleRemoteRepodata is GET and HEAD of `<subdir>/repodata.json` and `.json.zst` of a remote (R-CONDA-013, Q-CONDA-9): the upstream's
// repodata.json.zst stored once, `.zst` served as stored and repodata.json decompressed while it is sent, never whole in memory. An
// upstream without a .zst is asked for repodata.json, which is served as stored; its .zst is then 404. An upstream without either is 404.
func (f *Format) handleRemoteRepodata(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	cp, ok := parsePath(rq.Path.Path)
	if !ok {
		return notFound(rq.Path.Path)
	}
	if err := remoteRead(ctx, rq, cp.path()); err != nil {
		return err
	}
	wantZst := cp.kind == kindRepodataZst
	doc, storedZst, err := classicDoc(ctx, rq, cp.subdir, wantZst)
	if err != nil {
		return err
	}
	if doc.Status.Negative || doc.Open == nil {
		return absent(cp.path(), doc)
	}
	cacheStatus(w, doc)
	set := formats.Delivery(rq)
	inflate := storedZst && !wantZst
	form := ""
	switch {
	case set != nil && wantZst:
		form = "-zst" + set.Fingerprint()
	case set != nil:
		form = "-json" + set.Fingerprint()
	case inflate:
		form = "-json"
	}
	etag := docETag(doc.Digest, form)
	if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		return notModified(w, etag, doc.FetchedAt)
	}
	indexHeaders(w, etag, doc.FetchedAt)
	media := mediaRepodata
	if wantZst {
		media = mediaRepodataZst
	}
	h := w.Header()
	h.Set("Content-Type", media)
	if !inflate && set == nil {
		h.Set("Content-Length", strconv.FormatInt(doc.Size, 10))
	}
	if rq.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return nil
	}
	if set != nil {
		w.WriteHeader(http.StatusOK)
		return writeDeliveredClassic(ctx, w, cp.subdir, doc, storedZst, wantZst, set)
	}
	rc, err := openDoc(ctx, doc, inflate)
	if err != nil {
		h.Del("Content-Length")
		return err
	}
	defer rc.Close()
	w.WriteHeader(http.StatusOK)
	_, err = io.Copy(w, rc)
	return err
}

// handleRemoteShard is GET and HEAD of `<subdir>/<hex>.msgpack.zst` of a remote (R-CONDA-012): the stored shard, also after the
// upstream's index stopped naming it; otherwise one fetch from the index's shards base, held to its hash and its name (Q-CONDA-42). A hash the
// stored index does not name is 404 and asks the upstream nothing (the gate, BeforeArtifact). Under rules, delivery.go answers first.
func (f *Format) handleRemoteShard(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	cp, ok := parsePath(rq.Path.Path)
	if !ok || cp.kind != kindShard {
		return notFound(rq.Path.Path)
	}
	if err := remoteRead(ctx, rq, cp.path()); err != nil {
		return err
	}
	if set := formats.Delivery(rq); set != nil {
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
