package proxy

import (
	"context"
	"errors"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
)

// ArrivingAnswer is how the host answers a request from a file that is still arriving (Request.Arriving).
type ArrivingAnswer struct {
	// Serve writes the answer to w, with the conditional headers and the range of the request, as Request.Serve does for a stored file. It
	// returns an error only when nothing was written, and ends a body that fails with http.ErrAbortHandler.
	Serve func(ctx context.Context, w http.ResponseWriter, f ArrivingFile) error
	// Tagged says that the request names an entity tag: only a file whose SHA-256 is announced and binds answers it.
	Tagged bool
	// Suffix is n of a request for the last n bytes, 0 for any other.
	Suffix int64
}

// ArrivingFile is a file that is still arriving, as far as it is known.
type ArrivingFile struct {
	MediaType string
	Size      int64
	// SHA256 is the announced digest the fetch is held to, nil when none binds it.
	SHA256 []byte
	// Open returns length bytes from offset. It waits for the first of them, so that a status line goes out with a byte; its error means
	// that the file was refused, failed or lost before, which the engine answers.
	Open func(offset, length int64) (io.ReadCloser, error)
	// Served notes that an answer that started at the first byte was written whole: a download, once the file is stored.
	Served func()
}

// A file a client's fetch is spooling is read from the spool by the other requests of the replica while it arrives (R-REPO-026, H-2927,
// H-2928): the one that fetches when it asked for a part, and every one that joins its flight.
//
//	upstream ──▶ spool ──▶ the last 64 KiB wait ──checked and stored──▶ released
//	               │                              └─refused, failed, lost─▶ withheld: who has begun is cut
//	               └──▶ reader, reader, …: the bytes before them as they come
//
// The first client's whole answer goes through the tee instead ([stream]), with the same withheld tail.

// arrivingChunk is the most one write to a reader's client carries: with writeTimeout for each, a client that stalls lets the spooled file
// go. How much one caller holds is bounded by its share of the spool (CallerFacts.SpoolKey).
const arrivingChunk = 256 << 10

// errWithheld ends a reader of a file that was refused, failed or lost to another fetch: the flight's result says which.
var errWithheld = errors.New("proxy: the end of the file is withheld")

// arriving is the file a flight receives, for its readers. Every method does nothing on nil: a fetch that offers no file.
type arriving struct {
	body      *blob.Arrival
	mediaType string
	sha256    []byte // the announced digest that binds the fetch, nil for none

	decided chan struct{} // closed once the last 64 KiB may leave, or never will
	mu      sync.Mutex
	// released, unstored and digest are written before decided closes and read after it: the last bytes may leave, of a file the object
	// store did not take, whose content is digest.
	released, unstored bool
	digest             [32]byte
	// settled says that the fate of the file is known; delivered is then what a download of it is recorded as, nil for a file that is no
	// download. downloads wait for it.
	settled   bool
	delivered *Delivered
	downloads []func(Delivered)
}

// offer hands the file a fetch is about to spool to the requests that wait for its flight, nil for a file they wait for until it is
// stored: a background fetch's (R-REPO-078 rule 1), one that is held from its first client ([fillHeld]), and the copy of a lost item,
// whose content may differ from the item's (Q-REPO-202).
func (f *fetcher) offer(resp *http.Response) func(*blob.Arrival) {
	fl := f.fl
	if fl.arrived == nil || f.rq.background() || f.st.lost || fillHeld(f.rq, resp.ContentLength) {
		return nil
	}
	return func(body *blob.Arrival) {
		if fl.arriving.Load() != nil {
			return // a flight offers one file
		}
		a := &arriving{body: body, mediaType: resp.Header.Get("Content-Type"), decided: make(chan struct{})}
		if streamedETag(f.rq) != "" {
			a.sha256 = f.rq.Expected.SHA256
		}
		f.arriving = a
		fl.arriving.Store(a)
		close(fl.arrived)
	}
}

// release lets the last bytes of the file leave; unstored says that the object store did not take it. The first decision counts.
func (a *arriving) release(digest [32]byte, unstored bool) {
	if a == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.isDecided() {
		a.released, a.unstored, a.digest = true, unstored, digest
		close(a.decided)
	}
}

// settle says what a download of the file is recorded as, nil for a file that is none, and records those that wait. The first call
// counts.
func (a *arriving) settle(d *Delivered) {
	if a == nil {
		return
	}
	a.mu.Lock()
	if a.settled {
		a.mu.Unlock()
		return
	}
	a.settled, a.delivered = true, d
	waiting := a.downloads
	a.downloads = nil
	a.mu.Unlock()
	if d == nil {
		return
	}
	for _, record := range waiting {
		record(*d)
	}
}

// end is the end of the fetch: what was not released stays withheld, and what was not stored or passed on is no download.
func (a *arriving) end() {
	if a == nil {
		return
	}
	a.mu.Lock()
	if !a.isDecided() {
		close(a.decided)
	}
	a.mu.Unlock()
	a.settle(nil)
}

// isDecided reports whether decided is closed.
func (a *arriving) isDecided() bool {
	select {
	case <-a.decided:
		return true
	default:
		return false
	}
}

// download records an answer that carried the file from its first byte, now or once the fate of the file is known.
func (a *arriving) download(record func(Delivered)) {
	a.mu.Lock()
	if !a.settled {
		a.downloads = append(a.downloads, record)
		a.mu.Unlock()
		return
	}
	d := a.delivered
	a.mu.Unlock()
	if d != nil {
		record(*d)
	}
}

// mayRead says that the request can be answered while the file arrives: a GET whose headers the host can answer then, whose client neither
// a gate nor the format's hook holds until the file is stored.
func mayRead(rq Request) bool {
	return rq.Arriving != nil && !rq.HoldFill && !inspectedHeld(rq)
}

// readsPart says that the request's own fetch would send its client a part of the file while it arrives. The last bytes alone wait for the
// checks, and a tag is compared only with a digest that is known.
func readsPart(rq Request, st *reqState) bool {
	if st.reader == nil || st.stream != nil {
		return false
	}
	a := rq.Arriving
	return (a.Suffix == 0 || a.Suffix > withheldTail) && (!a.Tagged || streamedETag(rq) != "")
}

// awaitReading is awaitOrLeave for a request that entered a flight: one that can be answered while the file arrives is, and gets
// [endAnswered]. The leader of a whole answer has its tee and waits.
func (e *Engine) awaitReading(ctx context.Context, fl *flight, deadline time.Time, rq Request, st *reqState, leads bool) waitEnd {
	if st.reader == nil || fl.arrived == nil || leads && st.stream != nil {
		return e.awaitOrLeave(ctx, fl, deadline)
	}
	select {
	case <-fl.arrived:
	case <-fl.done:
	case <-ctx.Done():
	}
	select {
	case <-fl.done: // the stored entry answers
	default:
		if a := fl.arriving.Load(); a != nil && ctx.Err() == nil && e.readArriving(ctx, a, fl, rq, st) {
			return endAnswered
		}
	}
	return e.awaitOrLeave(ctx, fl, deadline)
}

// readArriving answers the request from the arriving file. It reports false when nothing was written and the flight's result is to
// answer: the file was refused, failed or lost before the first byte, does not say what the request asks, or would pass its caller's
// share of the spool (Q-STOR-21380).
func (e *Engine) readArriving(ctx context.Context, a *arriving, fl *flight, rq Request, st *reqState) bool {
	if rq.Arriving.Tagged && a.sha256 == nil || !a.body.Retain(rq.Caller.SpoolKey) {
		return false
	}
	r := &arrivingReader{ctx: ctx, a: a, rq: rq, ctl: http.NewResponseController(st.reader)}
	defer r.release()
	cs := CacheStatus{Forwarded: "uri-miss", FwdStatus: http.StatusOK, Stored: true}
	if st.collapsed {
		cs = CacheStatus{Hit: true, Collapsed: true, TTL: -1}
	}
	h := st.reader.Header()
	h.Set("Cache-Status", cs.Header())
	st.answer = rq.Arriving.Serve(ctx, st.reader, ArrivingFile{
		MediaType: a.mediaType, Size: a.body.Length(), SHA256: a.sha256, Open: r.open,
		Served: func() {
			if rq.Streamed != nil {
				a.download(func(d Delivered) { rq.Streamed(context.WithoutCancel(ctx), d) })
			}
		},
	})
	r.release()
	if r.failed {
		h.Del("Cache-Status")
		return false
	}
	if st.answer == nil && r.whole {
		// The whole file is with its client; the caller may count on the entry, as after every whole answer.
		_ = e.await(ctx, fl, time.Time{})
	}
	fl.leave()
	return true
}

// arrivingReader is the body of one answer.
type arrivingReader struct {
	ctx context.Context
	a   *arriving
	rq  Request
	ctl *http.ResponseController

	off, end int64
	whole    bool // the answer is the whole file
	free     bool // the last bytes may leave to this client
	failed   bool // no byte could be read, so nothing was written
	let      bool // the spooled file was let go
}

// release lets the spooled file go, once.
func (r *arrivingReader) release() {
	if !r.let {
		r.let = true
		_ = r.a.body.Release(r.rq.Caller.SpoolKey)
	}
}

// open begins the answer at offset once its first byte may leave.
func (r *arrivingReader) open(offset, length int64) (io.ReadCloser, error) {
	r.off, r.end = offset, offset+length
	r.whole = offset == 0 && length == r.a.body.Length()
	var first [1]byte
	if _, err := r.next(first[:]); err != nil {
		r.failed = true
		return nil, err
	}
	if r.a.isDecided() && r.a.unstored && r.rq.Uncounted != nil {
		r.rq.Uncounted(r.ctx) // known before the status line (Q-BAS-576)
	}
	return r, nil
}

// next reads what may leave at the reader's offset into p, which holds a byte or more, and waits for the first byte.
func (r *arrivingReader) next(p []byte) (int, error) {
	tail := r.a.body.Length() - withheldTail
	if r.a.isDecided() && !r.a.released {
		return 0, errWithheld
	}
	if !r.free && r.off >= tail {
		if err := r.passTail(); err != nil {
			return 0, err
		}
	}
	limit := r.end
	if !r.free {
		limit = min(limit, tail)
	}
	return r.a.body.ReadAt(r.ctx, p[:min(int64(len(p)), limit-r.off)], r.off)
}

// passTail waits until the last bytes of the file may leave, and asks the gate of a body that has no verdict of its own for this request
// (Request.BodyGate, R-MAL-013).
func (r *arrivingReader) passTail() error {
	select {
	case <-r.a.decided:
	case <-r.ctx.Done():
		return r.ctx.Err()
	}
	if !r.a.released {
		return errWithheld
	}
	if r.rq.BodyGate != nil {
		if err := r.rq.BodyGate(r.ctx, r.a.digest); err != nil {
			return err
		}
	}
	r.free = true
	return nil
}

// waits says that the next read waits.
func (r *arrivingReader) waits() bool {
	return !r.free && r.off >= r.a.body.Length()-withheldTail || r.a.body.Arrived() <= r.off
}

func (r *arrivingReader) Read(p []byte) (int, error) {
	if r.off >= r.end {
		return 0, io.EOF
	}
	n, err := r.next(p)
	r.off += int64(n)
	return n, err
}

// WriteTo writes the answer. What was written is flushed before the reader waits, and a client that does not take a write within
// writeTimeout is dropped.
func (r *arrivingReader) WriteTo(w io.Writer) (int64, error) {
	buf := blob.Buffer(int(min(arrivingChunk, r.end-r.off)))
	defer blob.Release(buf)
	var sent int64
	for r.off < r.end {
		if sent > 0 && r.waits() {
			r.flush()
		}
		n, err := r.Read(*buf)
		if err != nil {
			return sent, err
		}
		_ = r.ctl.SetWriteDeadline(time.Now().Add(writeTimeout))
		n, err = w.Write((*buf)[:n])
		sent += int64(n)
		if err != nil {
			return sent, err
		}
	}
	r.flush()
	return sent, nil
}

func (r *arrivingReader) flush() {
	_ = r.ctl.SetWriteDeadline(time.Now().Add(writeTimeout))
	_ = r.ctl.Flush()
}

// Close implements io.Closer: the file is let go with the answer.
func (r *arrivingReader) Close() error {
	r.release()
	return nil
}
