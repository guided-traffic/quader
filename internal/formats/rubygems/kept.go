package rubygems

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/workmem"
)

// versions and names as a caller from whom gems or versions are hidden gets them (R-GEMS-015, R-GEMS-020, Q-GEMS-28260): a remote's stored file
// or a build's state, filtered. With a read set the filtered file is kept for every caller of that set:
//
//	key ─ If-None-Match names it? 304, nothing opened
//	    ├ a kept file?          ─▶ sent with its length and Repr-Digest; a remote's also by one range, since it grows at its end
//	    ├ marked as too large, or a cache that keeps nothing? ─▶ streamed while it is written, with the key's ETag
//	    └ else rendered once per key in flight into a hold
//	        ├ fits ─▶ kept and sent
//	        └ passes the bound, or no room for the hold ─▶ marked, streamed
//
// Without one it is streamed for its caller, without a validator.

// filteredRenderVersion is part of the key of a kept file: a change of what a filter writes of the same source raises it.
const filteredRenderVersion = 1

// maxHeldBytes is the most a request holds of a filtered file with its SHA-256 (hold), however much more the cache keeps of one document
// ([Format.SetKeptIndex]): an eighth of the default cache.rendition_bytes.
const maxHeldBytes = 32 << 20

// readMark names in a key what a caller reads: "" for every gem. ok is false for a read no read set states, whose file is kept for no one
// (Q-ARCH-80570). It is asked for a keyed answer alone (R-BAS-081).
type readMark func() (mark string, ok bool)

// everyGem is the mark of a caller who reads every gem: what narrows its file is the endpoint's, which the key names.
func everyGem() (string, bool) { return "", true }

// filteredFile is versions or names filtered for the callers of one mark.
type filteredFile struct {
	// source names what the file is written from, beside the path and the endpoint with its exposure.
	source string
	reads  readMark
	open   func(ctx context.Context) (io.ReadCloser, error)
	// write writes the file from the opened source; every call begins anew.
	write func(ctx context.Context, src io.Reader, out *bufio.Writer) error
	// grows says that a longer source gives a file that begins with this one, so that a client may ask the tail it lacks.
	grows bool
}

// key is the file's rendition key, whose hash is its ETag.
func (x filteredFile) key(rq *formats.Request) (k formats.RenditionKey, ok bool) {
	mark, ok := x.reads()
	return formats.RenditionKey{
		Repo: rq.RepoRef(), Variant: "filtered " + rq.Path.Path + "@" + x.source, Encoding: "identity", Endpoint: rq.Endpoint.Name,
		Exposure: rq.Endpoint.ExposureFingerprint, ReadSet: mark, RenderVersion: filteredRenderVersion,
	}, ok
}

// filteredETag is the strong validator of a filtered file: a hash of its key.
func filteredETag(k formats.RenditionKey) string {
	h := sha256.New()
	for _, s := range []string{
		strconv.FormatInt(k.Repo.ID, 10), k.Variant, k.Encoding, k.Endpoint, k.Exposure, k.ReadSet, strconv.Itoa(k.RenderVersion),
	} {
		_, _ = io.WriteString(h, s)
		_, _ = h.Write([]byte{0})
	}
	return `"` + hex.EncodeToString(h.Sum(nil)) + `"`
}

// serve answers the request of the file. An answer that renders it holds at most limit bytes of it with its SHA-256; at 0 the file is
// streamed at once.
func (x filteredFile) serve(ctx context.Context, w http.ResponseWriter, rq *formats.Request, limit int) error {
	key, ok := x.key(rq)
	if !ok {
		return x.stream(ctx, w, rq, "")
	}
	etag := filteredETag(key)
	if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		w.Header().Set("ETag", etag)
		w.Header().Set("Cache-Control", docCacheControl)
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	renditions, tooLarge := rq.Host.Renditions(), key
	tooLarge.Variant += "#streamed"
	kept, ok := renditions.Get(key)
	if !ok {
		if _, marked := renditions.Get(tooLarge); marked || limit == 0 || rq.Method == http.MethodHead {
			return x.stream(ctx, w, rq, etag)
		}
		work := readMeter(ctx)
		defer work.Release() // the hold stays charged until the answer that made it ends
		var err error
		// The callers of the key share what is read of the store; the upstream was asked by each of them before (Q-CONDA-44240).
		kept, err = renditions.Load(ctx, key, func(ctx context.Context) ([]byte, error) { return x.hold(ctx, work, limit) })
		if errors.Is(err, errNotHeld) {
			renditions.Put(tooLarge, []byte{1})
			return x.stream(ctx, w, rq, etag)
		}
		if err != nil {
			return err
		}
	}
	return x.send(ctx, w, rq, etag, kept)
}

// send answers with a kept file: its SHA-256, then its bytes (hold).
func (x filteredFile) send(ctx context.Context, w http.ResponseWriter, rq *formats.Request, etag string, kept []byte) error {
	body := kept[sha256.Size:]
	doc := &formats.RemoteDocument{
		Digest: [sha256.Size]byte(kept), Size: int64(len(body)),
		OpenRange: func(_ context.Context, off, n int64) (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(body[off : off+n])), nil
		},
	}
	return serveDocument(ctx, w, rq, doc, mediaText, etag, x.grows)
}

// stream answers with the file filtered while it is sent; etag is "" for one no validator names.
func (x filteredFile) stream(ctx context.Context, w http.ResponseWriter, rq *formats.Request, etag string) error {
	src, err := x.open(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()
	h := w.Header()
	if etag != "" {
		h.Set("ETag", etag)
	}
	h.Set("Content-Type", mediaText)
	h.Set("Cache-Control", docCacheControl)
	w.WriteHeader(http.StatusOK)
	if rq.Method == http.MethodHead {
		return nil
	}
	return x.writeTo(ctx, src, w)
}

func (x filteredFile) writeTo(ctx context.Context, src io.Reader, w io.Writer) error {
	out := bufio.NewWriterSize(w, 64<<10)
	if err := x.write(ctx, src, out); err != nil {
		return err
	}
	return out.Flush()
}

// errNotHeld ends a rendering that is not held whole: each request of it streams its own, so none waits for another's client.
var errNotHeld = errors.New("rubygems: the filtered file is not held")

// hold renders the file behind the place of its SHA-256; errNotHeld says that both pass limit or that the memory guard has no room for it.
func (x filteredFile) hold(ctx context.Context, work *workmem.Meter, limit int) ([]byte, error) {
	src, err := x.open(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = src.Close() }()
	h := &held{work: work, limit: limit, buf: make([]byte, sha256.Size, 4<<10)}
	if err := x.writeTo(ctx, src, h); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	sum := sha256.Sum256(h.buf[sha256.Size:])
	copy(h.buf, sum[:])
	return h.buf, nil
}

// held is what hold writes into.
type held struct {
	work  *workmem.Meter
	limit int
	buf   []byte
}

// Write implements io.Writer.
func (h *held) Write(p []byte) (int, error) {
	need := len(h.buf) + len(p)
	if need > h.limit || h.work.Add(int64(len(p))) != nil {
		return 0, errNotHeld
	}
	if need > cap(h.buf) { // doubled as append would, but never past the limit
		h.buf = append(make([]byte, 0, min(max(need, 2*cap(h.buf)), h.limit)), h.buf...)
	}
	h.buf = append(h.buf, p...)
	return len(p), nil
}
