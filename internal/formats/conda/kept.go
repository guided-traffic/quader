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

// The classic index a caller whose read depends on the package gets (R-CONDA-015, R-CONDA-018, Q-CONDA-36150, Q-CONDA-60750): a remote's
// stored index, or its build under rules, filtered by what the caller reads; and a virtual repository's merge of a request. With a read set
// it is kept for every caller of that set:
//
//	key ─ If-None-Match names it? 304, nothing opened
//	    ├ a kept rendering?      ─▶ sent with its length
//	    ├ marked as too large, or a cache that keeps nothing? ─▶ streamed while it is written, with the key's ETag
//	    └ else rendered once per key in flight into a hold, at most maxMerges at a time (Q-CONDA-78090)
//	        ├ fits ─▶ kept and sent
//	        └ passes the bound, or no room for the hold ─▶ marked, streamed
//
// Without one it is streamed for its caller, without a validator.

// filteredIndex is a classic index filtered by the package, in the form it is sent in: the merge of its members, of which a remote's index
// and its build have one.
type filteredIndex struct {
	subdir  string
	members []repodata.Member
	zst     bool
	changed time.Time
	// moved says after a write that a member's rows were of a later state than the key names; nil for members no write can find so.
	moved func() bool
}

// filtered is the one member of an index filtered from the index open opens, decompressed.
func filtered(open func(context.Context) (io.ReadCloser, error), keep func(condapkg.FileName) bool) []repodata.Member {
	return []repodata.Member{{Open: open, Keep: keep}}
}

// filteredDoc is the stored classic index doc of a remote, filtered.
func filteredDoc(doc *formats.RemoteDocument, storedZst bool, cp condaPath, keep func(condapkg.FileName) bool) filteredIndex {
	return filteredIndex{
		subdir: cp.subdir, zst: cp.kind == kindRepodataZst, changed: doc.FetchedAt,
		members: filtered(func(ctx context.Context) (io.ReadCloser, error) { return openDoc(ctx, doc, storedZst) }, keep),
	}
}

// filteredBuild is a remote's build b under delivery rules, filtered.
func filteredBuild(st Store, b rows.Build, cp condaPath, keep func(condapkg.FileName) bool) filteredIndex {
	return filteredIndex{subdir: cp.subdir, members: filtered(storedOpener(st, b.Doc, true), keep), zst: cp.kind == kindRepodataZst, changed: b.BuiltAt}
}

// write writes the records the members keep as their sources have them, compressed for a .zst. A source is read twice (repodata.Merge).
func (x filteredIndex) write(ctx context.Context, w io.Writer) error {
	_, err := writeMerged(ctx, w, x.subdir, x.members, x.zst)
	return unreadIndex("classic index", err)
}

// opens opens the first source of the index and closes it: the answer to a HEAD, which writes nothing.
func (x filteredIndex) opens(ctx context.Context) error {
	for _, m := range x.members {
		if m.Open == nil {
			continue
		}
		rc, err := m.Open(ctx)
		if err != nil {
			return err
		}
		return rc.Close()
	}
	return nil
}

// atFirstByte is an answer whose status goes out with its first byte: until then an error is the answer.
type atFirstByte struct {
	w     io.Writer
	start func()
}

func (a *atFirstByte) Write(p []byte) (int, error) {
	if a.start != nil {
		a.start()
		a.start = nil
	}
	return a.w.Write(p)
}

// stream answers with the index filtered while it is sent; etag is "" for one no validator names. An error before the index has a byte is
// returned with nothing sent.
func (x filteredIndex) stream(ctx context.Context, method string, w http.ResponseWriter, etag string) error {
	release, err := streamRoom(ctx, method, x.zst)
	if err != nil {
		return err
	}
	defer release()
	start := func() {
		indexHeaders(w, etag, x.changed)
		w.Header().Set("Content-Type", classicMedia(x.zst))
		w.WriteHeader(http.StatusOK)
	}
	if method != http.MethodHead {
		return x.write(ctx, &atFirstByte{w: w, start: start})
	}
	if err := x.opens(ctx); err != nil {
		return err
	}
	start()
	return nil
}

// undated is the index made for one request, for a caller who is shown a part of its sources and has no read set: it states no time, since
// that of the sources moves with what the caller is not shown (R-EP-018).
func (x filteredIndex) undated() filteredIndex {
	x.changed = time.Time{}
	return x
}

// serve answers the request of the classic index at cp from the source of the digest: kept under the caller's read set, or, with "" for
// none, streamed for the caller alone. An index it renders to hold at most limit bytes of takes a place of merges; limit is no more than the
// cache keeps, and at 0 the index is streamed at once.
func (x filteredIndex) serve(ctx context.Context, rq *formats.Request, w http.ResponseWriter, cp condaPath, source [32]byte, readSet string,
	limit int, merges chan struct{},
) error {
	key, ok := filteredKey(rq, formats.RenditionKey{
		Repo: rq.RepoRef(), Variant: cp.path() + "@" + hex.EncodeToString(source[:]) + "#merge" + strconv.Itoa(buildRenderVersion),
		Encoding: "identity", RenderVersion: RenderVersion,
	}, readSet)
	if !ok {
		return x.undated().stream(ctx, rq.Method, w, "")
	}
	etag := keyETag(key)
	if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		return notModified(w, etag, x.changed)
	}
	if limit <= 0 {
		return x.stream(ctx, rq.Method, w, etag)
	}
	renditions, tooLarge := rq.Host.Renditions(), key
	tooLarge.Variant += "#streamed"
	body, kept := renditions.Get(key)
	if !kept {
		if _, marked := renditions.Get(tooLarge); marked || rq.Method == http.MethodHead {
			return x.stream(ctx, rq.Method, w, etag)
		}
		release := func() {}
		defer func() { release() }() // the hold stays charged until the answer that made it ends
		var err error
		// The stored index is read by the request that renders: what that request alone is refused is no answer for those who wait
		// (Q-CONDA-44240), and nothing here renders after a Load that failed for another reason than its size or a commit.
		body, err = renditions.Load(ctx, key, func(ctx context.Context) ([]byte, error) {
			h, err := x.holdInTurn(ctx, limit, merges)
			if err != nil {
				return nil, err
			}
			release = h.release
			return h.buf, nil
		})
		if errors.Is(err, errNotHeld) {
			renditions.Put(tooLarge, []byte{1})
		}
		if errors.Is(err, errNotHeld) || errors.Is(err, errMoved) {
			return x.stream(ctx, rq.Method, w, etag)
		}
		if err != nil {
			return err
		}
	}
	return writeIndex(w, rq.Method, classicMedia(x.zst), body, etag, x.changed)
}

// maxMerges bounds the filtered classic indexes one replica makes to hold at once (Q-CONDA-78090): so many held renderings fit beside the
// replica's full caches.
const maxMerges = 3

// errNotHeld ends a rendering that is not held whole: each request of it streams its own, so none waits for another's client.
var errNotHeld = errors.New("conda: the rendering is not held")

// errMoved ends a rendering a commit to a member came into: it is of no one state, so it is not kept. Each request of it streams its own, as
// a local repository's does (indexAnswer.writeClassic): the validator is one no later request finds current.
var errMoved = errors.New("conda: a member changed while the index was rendered")

// holdInTurn is hold in a place of merges, taken for the rendering alone and waited for as long as ctx lasts.
func (x filteredIndex) holdInTurn(ctx context.Context, limit int, merges chan struct{}) (*held, error) {
	select {
	case merges <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-merges }()
	return x.hold(ctx, limit)
}

// hold renders the index into a hold of at most limit bytes, which the caller releases; errNotHeld says that the index passes the limit
// or that the memory guard has no room for it, errMoved that a member changed meanwhile. Held and streamed go through one compressor path,
// so the bytes of a key are the same.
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
	case err == nil && x.moved != nil && x.moved():
		return nil, errMoved
	case err == nil:
		done = true
		return h, nil
	case past, refused && ctx.Err() == nil:
		return nil, errNotHeld
	}
	return nil, err
}
