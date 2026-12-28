package conda

import (
	"context"
	"errors"
	"io"
	"net/http"

	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The classic index of a local repository (R-CONDA-007, R-CONDA-010, Q-CONDA-1590), written from its rows a page at a time and held only
// up to a bound:
//
//	repodata.json      rows ─▶ Writer ─▶ held(json) ─ fits ─▶ kept as the rendition, sent with ETag and length
//	                                        └ passes the bound ─▶ the headers, what is held, then the rest as it is written
//	repodata.json.zst  rows ─▶ Writer ─▶ held(json) ─ fits ─▶ compressed whole, as above
//	                                        └ passes it ─▶ compressor ─▶ held(zst) ─ fits ─▶ kept, sent with ETag and length
//	                                                                        └ passes it ─▶ the headers, what is held, then the rest
//
// No page is read while the client is written to, so a slow client holds no connection to the database.

// heldIndexBytes is what a request holds at most of a classic index, and of its compressed form: the size of the largest rendition the
// cache keeps by default (an eighth of cache.rendition_bytes).
const heldIndexBytes = 32 << 20

// errAnswered ends a render whose request is answered.
var errAnswered = errors.New("conda: the request is answered")

// classic renders the classic index and answers with it, holding at most limit bytes of it. A caller who reads the whole repository gets
// the ETag of the key whatever its size; past the limit any other caller gets no validator, since its ETag is the body's, and no answer
// has a length. A HEAD past the limit is answered there.
func (x *indexAnswer) classic(ctx context.Context, limit int) error {
	answer := newHeld(ctx, limit, x.stream)
	defer answer.release()
	out := answer
	var zw io.WriteCloser
	compressor := func() {}
	defer func() { compressor() }()
	if x.cp.kind == kindRepodataZst {
		out = newHeld(ctx, limit, func() (io.Writer, error) {
			if x.rq.Method == http.MethodHead {
				return x.stream()
			}
			release, err := streamRoom(ctx, x.rq.Method, true)
			if err != nil {
				return nil, err
			}
			compressor = release
			zw, err = repodata.NewCompressor(answer)
			return zw, err
		})
		defer out.release()
	}
	found, oneRevision, err := x.writeClassic(ctx, out)
	switch {
	case errors.Is(err, errAnswered):
		return nil
	case err != nil:
		return err
	case !found:
		return notFound(x.cp.path())
	}
	if zw != nil {
		if err := zw.Close(); err != nil {
			return err
		}
	}
	if answer.passed() {
		return nil
	}
	body := answer.buf
	if out != answer && !out.passed() {
		release, err := workmem.Charge(ctx, repodata.CompressorBytes(int64(len(out.buf))))
		if err != nil {
			return err
		}
		defer release()
		if body, err = repodata.Compress(out.buf); err != nil {
			return err
		}
	}
	return x.whole(body, oneRevision)
}

// streamRoom charges what the compressor of an index that is written while it is sent holds, until release (Q-CONDA-20050): called before
// the status line, so that a replica without room can still say so. The plain form and a HEAD compress nothing.
func streamRoom(ctx context.Context, method string, zst bool) (release func(), err error) {
	if !zst || method == http.MethodHead {
		return func() {}, nil
	}
	return workmem.Charge(ctx, repodata.CompressorBytes(-1))
}

// stream starts an answer whose index is not held whole and returns where the rest of it goes.
func (x *indexAnswer) stream() (io.Writer, error) {
	etag := ""
	if x.all {
		etag = keyETag(x.key, nil)
	}
	indexHeaders(x.w, etag, x.changed)
	x.w.Header().Set("Content-Type", x.media)
	x.w.WriteHeader(http.StatusOK)
	if x.rq.Method == http.MethodHead {
		return nil, errAnswered
	}
	return x.w, nil
}

// writeClassic writes the classic index of the subdir to w: the live records the caller's filter lets pass, in the form Classic, every
// .tar.bz2 file before the first .conda one, each group by file name. found is false for a subdir other than noarch without a record,
// of which nothing is written. The index is of the revision its first page was read at; oneRevision is false when a commit came between
// two pages, and then no rendition is kept: the validator it is sent with is one no later request finds current.
func (x *indexAnswer) writeClassic(ctx context.Context, w io.Writer) (found, oneRevision bool, err error) {
	begun := false
	oneRevision = true
	page := func(rev rows.Revision) error {
		if begun {
			oneRevision = oneRevision && rev.Revision == int64(x.key.RevSeq)
			return nil
		}
		begun = true
		x.at(rev)
		if etag := keyETag(x.key, nil); x.all && x.unchanged(etag) { // a commit came after openIndex read the revision
			return errors.Join(x.notModified(etag), errAnswered)
		}
		return nil
	}
	var keep func(condapkg.FileName) bool
	if x.filter != nil {
		keep = func(f condapkg.FileName) bool { return x.filter(f.Name) }
	}
	var cw *repodata.Writer
	add := func(e repodata.Entry) error {
		if cw == nil {
			cw = repodata.NewWriter(w, x.cp.subdir)
		}
		return cw.Add(e.Type, e.File, e.Record)
	}
	for _, t := range []condapkg.Type{condapkg.TarBz2, condapkg.Conda} {
		if err := eachClassic(ctx, x.st, x.key.Repo.ID, x.cp.subdir, t, page, keep, add); err != nil {
			return false, false, err
		}
	}
	if cw == nil {
		if x.cp.subdir != noarch {
			return false, oneRevision, nil
		}
		cw = repodata.NewWriter(w, x.cp.subdir)
	}
	return true, oneRevision, cw.Close()
}

// eachClassic hands add the live records of section t of a local repository's subdir that keep lets pass (nil: every one), by file name, in
// the form Classic. It reads the rows a page at a time and tells page the revision of each, when page is set.
func eachClassic(ctx context.Context, st Store, repoID int64, subdir string, t condapkg.Type, page func(rows.Revision) error,
	keep func(condapkg.FileName) bool, add func(repodata.Entry) error,
) error {
	after := ""
	for {
		p, err := st.ClassicPage(ctx, repoID, subdir, t == condapkg.Conda, after)
		if err != nil {
			return err
		}
		if page != nil {
			if err := page(p.Revision); err != nil {
				return err
			}
		}
		for _, r := range p.Records {
			after = r.File
			f, err := condapkg.ParseFileName(r.File)
			if err != nil {
				return err
			}
			if keep != nil && !keep(f) {
				continue
			}
			rec, err := condapkg.ParseRecord(r.JSON)
			if err != nil {
				return err
			}
			if err := add(repodata.Entry{Type: t, File: r.File, Record: rec.ClassicJSON()}); err != nil {
				return err
			}
		}
		if !p.More || len(p.Records) == 0 {
			return nil
		}
	}
}

// held keeps what is written to it up to a limit, charged to the replica's memory guard. The write that would pass the limit opens where
// it goes instead: what is held is written there and let go, then the write itself and everything after it.
type held struct {
	limit int
	work  *workmem.Meter
	open  func() (io.Writer, error)
	buf   []byte
	out   io.Writer
}

func newHeld(ctx context.Context, limit int, open func() (io.Writer, error)) *held {
	return &held{limit: limit, work: workmem.NewMeter(ctx, classicChargeStep), open: open}
}

// passed is whether the limit was passed, so that nothing is held.
func (h *held) passed() bool { return h.out != nil }

func (h *held) release() { h.work.Release() }

// Write implements io.Writer.
func (h *held) Write(p []byte) (int, error) {
	if h.out != nil {
		return h.out.Write(p)
	}
	if need := len(h.buf) + len(p); need <= h.limit {
		if err := h.work.Add(int64(len(p))); err != nil {
			return 0, err
		}
		if need > cap(h.buf) {
			// Doubled as append would, but never past the limit.
			grown := make([]byte, len(h.buf), min(max(need, 2*cap(h.buf), 4<<10), h.limit))
			copy(grown, h.buf)
			h.buf = grown
		}
		h.buf = append(h.buf, p...)
		return len(p), nil
	}
	out, err := h.open()
	if err != nil {
		return 0, err
	}
	h.out = out
	if len(h.buf) > 0 {
		if _, err := out.Write(h.buf); err != nil {
			return 0, err
		}
	}
	h.buf = nil
	h.release()
	return out.Write(p)
}
