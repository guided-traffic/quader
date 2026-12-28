package conda

import (
	"context"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
)

// The classic index a caller whose read depends on the package gets of a remote (R-CONDA-015, Q-CONDA-36150): the stored index, or the build
// under delivery rules, filtered by what the caller reads. With a read set it is kept for every caller of that set:
//
//	key ─ If-None-Match names it? 304, nothing opened
//	    ├ a kept rendering?      ─▶ sent with its length
//	    ├ marked as too large?   ─▶ streamed while it is written, with the key's ETag
//	    └ else the caller opens the source for itself, and it is rendered once per key in flight into a hold
//	        ├ fits ─▶ kept and sent
//	        └ passes the bound, or no room for the hold ─▶ marked, streamed
//
// Without one it is streamed for its caller, without a validator.

// filteredIndex is a classic index filtered by the package, in the form it is sent in.
type filteredIndex struct {
	subdir  string
	open    func(context.Context) (io.ReadCloser, error) // the index it is filtered from, decompressed
	keep    func(condapkg.FileName) bool
	zst     bool
	changed time.Time
}

// filteredDoc is the stored classic index doc of a remote, filtered.
func filteredDoc(doc *formats.RemoteDocument, storedZst bool, cp condaPath, keep func(condapkg.FileName) bool) filteredIndex {
	return filteredIndex{
		subdir: cp.subdir, keep: keep, zst: cp.kind == kindRepodataZst, changed: doc.FetchedAt,
		open: func(ctx context.Context) (io.ReadCloser, error) { return openDoc(ctx, doc, storedZst) },
	}
}

// filteredBuild is the build b, filtered.
func filteredBuild(st Store, b rows.Build, cp condaPath, keep func(condapkg.FileName) bool) filteredIndex {
	return filteredIndex{subdir: cp.subdir, open: storedOpener(st, b.Doc, true), keep: keep, zst: cp.kind == kindRepodataZst, changed: b.BuiltAt}
}

// write writes the records keep lets pass as the source has them, compressed for a .zst. The source is read twice (repodata.Merge).
func (x filteredIndex) write(ctx context.Context, w io.Writer) error {
	_, err := writeMerged(ctx, w, x.subdir, []repodata.Member{{Open: x.open, Keep: x.keep}}, x.zst)
	return err
}

// stream answers with the index filtered while it is sent; etag is "" for one no validator names.
func (x filteredIndex) stream(ctx context.Context, method string, w http.ResponseWriter, etag string) error {
	release, err := streamRoom(ctx, method, x.zst)
	if err != nil {
		return err
	}
	defer release()
	indexHeaders(w, etag, x.changed)
	w.Header().Set("Content-Type", classicMedia(x.zst))
	w.WriteHeader(http.StatusOK)
	if method == http.MethodHead {
		return nil
	}
	return x.write(ctx, w)
}

// serve answers the request of a remote's classic index at cp from the source of the digest: kept under the caller's read set, or
// streamed for the caller alone.
func (x filteredIndex) serve(ctx context.Context, rq *formats.Request, w http.ResponseWriter, cp condaPath, source [32]byte, v *callerView, limit int) error {
	key, ok := v.key(rq, formats.RenditionKey{
		Repo: rq.RepoRef(), Variant: cp.path() + "@" + hex.EncodeToString(source[:]) + "#merge" + strconv.Itoa(buildRenderVersion),
		Encoding: "identity", RenderVersion: RenderVersion,
	})
	if !ok {
		return x.stream(ctx, rq.Method, w, "")
	}
	etag := keyETag(key, nil)
	if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		return notModified(w, etag, x.changed)
	}
	renditions, tooLarge := rq.Host.Renditions(), key
	tooLarge.Variant += "#streamed"
	body, kept := renditions.Get(key)
	if !kept {
		if _, marked := renditions.Get(tooLarge); marked || rq.Method == http.MethodHead {
			return x.stream(ctx, rq.Method, w, etag)
		}
		var release func()
		var err error
		body, release, err = x.shared(ctx, renditions, key, limit)
		defer release() // the hold stays charged until the answer that made it ends
		if errors.Is(err, errNotHeld) {
			renditions.Put(tooLarge, []byte{1})
			return x.stream(ctx, rq.Method, w, etag)
		}
		if err != nil {
			return err
		}
	}
	return writeIndex(w, rq.Method, classicMedia(x.zst), body, etag, x.changed)
}

// shared is the index rendered once for the callers who ask for the key at the same time, with the release of the hold this caller made.
// Each caller opens the source for itself first: a stored index whose object is lost is fetched again then, by the caller's own request
// (Q-REPO-203). When the render another caller made fails all the same, this one renders for itself, so an error is always its caller's own
// (Q-CONDA-44240).
func (x filteredIndex) shared(ctx context.Context, renditions formats.RenditionCache, key formats.RenditionKey, limit int) ([]byte, func(), error) {
	release, own := func() {}, false
	rc, err := x.open(ctx)
	if err != nil {
		return nil, release, err
	}
	if rc != nil {
		_ = rc.Close()
	}
	render := func(ctx context.Context) ([]byte, error) {
		own = true
		h, err := x.hold(ctx, limit)
		if err != nil {
			return nil, err
		}
		release = h.release
		return h.buf, nil
	}
	body, err := renditions.Load(ctx, key, render)
	if err != nil && !own && !errors.Is(err, errNotHeld) && ctx.Err() == nil {
		if body, err = render(ctx); err == nil {
			renditions.Put(key, body)
		}
	}
	return body, release, err
}

// errNotHeld ends a rendering that is not held whole: each request of it streams its own, so none waits for another's client.
var errNotHeld = errors.New("conda: the rendering is not held")

// hold renders the index into a hold of at most limit bytes, which the caller releases; errNotHeld says that the index passes the limit
// or that the memory guard has no room for it. Held and streamed go through one compressor path, so the bytes of a key are the same.
func (x filteredIndex) hold(ctx context.Context, limit int) (*held, error) {
	past, refused, done := false, false, false
	h := newHeld(ctx, limit, func() (io.Writer, error) {
		past = true
		return nil, errNotHeld
	})
	defer func() {
		if !done {
			h.release()
		}
	}()
	release, err := streamRoom(ctx, http.MethodGet, x.zst)
	if err != nil {
		refused = true
	} else {
		defer release()
		err = x.write(ctx, h)
		refused = h.work.Err() != nil
	}
	switch {
	case err == nil:
		done = true
		return h, nil
	case past, refused && ctx.Err() == nil:
		return nil, errNotHeld
	}
	return nil, err
}
