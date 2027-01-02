package proxy

import (
	"context"
	"errors"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/observability"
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
	// Counted says that the client's own fetch paid for the whole answer where it read the file (R-LIM-006): the host admits it no more.
	Counted bool
	// Open returns length bytes from offset. It waits for the first of them, so that a status line goes out with a byte; its error means
	// that the file was refused, failed or lost before, which the engine answers.
	Open func(offset, length int64) (io.ReadCloser, error)
	// Served notes that an answer that started at the first byte was written whole: a download, once the file is stored.
	Served func()
}

// A file a client's fetch is spooling is read from the spool by every request of the replica that asks for it while it arrives
// (R-REPO-026, H-2927, H-2928), the one that fetches it like those that join its flight: no client's pace is the fetch's.
//
//	upstream ──▶ spool ──▶ the last 64 KiB wait ──checked and stored──▶ released
//	               │                              └─refused, failed, lost─▶ withheld: who has begun is cut
//	               └──▶ reader, reader, …: the bytes before them as they come
//
// A file that is staged in the object store cannot be read back there, so its fetch keeps the newest bytes in a window of the spool
// ([fetcher.offerWindow]), which every request reads.
//
//	upstream ──▶ window ──▶ stage ──checked and stored──▶ stored file
//	               ├──▶ the first client: the fetch waits where it would pass it
//	               ├──▶ reader inside it: the bytes as they come             │
//	               └──▶ let go: not begun ─▶ the stored file answers ◀───────┤
//	                            begun ─▶ goes on from the blob of that fetch ┘
//
// The window lets a reader go that the fetch has passed, everybody when the spool needs its room, and the readers of one caller when a
// body of that caller needs its share; never the first client of the whole file, whose window is kept, within its caller's part of the
// spool ([blob.Leader], H-5145). It ends when the file is stored: who still reads it goes on from the blob. Where the last bytes are
// released and the file is not stored it stays for the readers inside it, who have no other source.
//
// Where the caller's part has no room for such a window, or only the stored file answers the first client's request, the fetch writes to
// that client as it goes ([stream]), with the same withheld tail, and everybody else reads the window.

// arrivingChunk is the most one write to a reader's client carries: with the server's stall timeout for each (architecture.md R-ARCH-005), a
// client that stalls lets the spooled file go. How much one caller holds is bounded by its share of the spool (CallerFacts.SpoolKey).
const arrivingChunk = 256 << 10

// leadReader is the place of the request that leads a flight among the readers of its file (flight.mu guards it). The fetch holds the
// file for it from the offer on, so that the leader reads it however soon the fetch ends.
type leadReader struct {
	waits bool         // the leader reads the file once it is offered
	file  *arriving    // the file held for the leader until it claims it
	body  arrivingBody // what the leader reads it from
}

// leaderWaits says that the leader reads the file once it is offered, and has not left.
func (fl *flight) leaderWaits() bool {
	fl.mu.Lock()
	defer fl.mu.Unlock()
	return fl.lead.waits
}

// hold keeps a for the leader, who reads it from body, and reports whether the leader reads it.
func (fl *flight) hold(a *arriving, body arrivingBody, key string) bool {
	fl.mu.Lock()
	defer fl.mu.Unlock()
	if !fl.lead.waits || !body.Retain(key) {
		return false
	}
	fl.lead.file, fl.lead.body = a, body
	return true
}

// claim hands the leader the file held for it and what it reads it from, nil for none; none is held for it afterwards.
func (fl *flight) claim() (*arriving, arrivingBody) {
	fl.mu.Lock()
	defer fl.mu.Unlock()
	a, body := fl.lead.file, fl.lead.body
	fl.lead = leadReader{}
	return a, body
}

// errWithheld ends a reader of a file that was refused, failed or lost to another fetch: the flight's result says which.
var errWithheld = errors.New("proxy: the end of the file is withheld")

// arrivingBody is a file of an announced length as its readers have it while it arrives: *[blob.Arrival], every byte that has arrived,
// *[blob.Window], the newest bytes of a staged one, or [blob.Leader], the same for the one reader the fetch waits for.
type arrivingBody interface {
	Length() int64
	Arrived() int64
	// ReadAt, Retain and Release name the caller whose reader it is ([CallerFacts].SpoolKey).
	ReadAt(ctx context.Context, caller string, p []byte, off int64) (int, error)
	Retain(caller string) bool
	Release(caller string) error
}

// arriving is the file a flight receives, for its readers. Every method does nothing on nil: a fetch that offers no file.
type arriving struct {
	body      arrivingBody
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
	known     chan struct{} // closed with settled, before which delivered and refused are not read without mu
	delivered *Delivered
	refused   error // the object store's error for which the file is not stored, nil for none
	downloads []func(Delivered)
}

// offer hands the file a fetch is about to spool to the requests that wait for its flight, nil for a file they wait for until it is
// stored ([fetcher.offers]).
func (f *fetcher) offer(resp *http.Response) func(*blob.Arrival) {
	if !f.offers(resp.ContentLength) {
		return nil
	}
	return func(body *blob.Arrival) { f.arrives(body, resp, body) }
}

// offers says that a file of the announced length may be read while it arrives. None is of a background fetch (R-REPO-078 rule 1), of one
// that is held from its first client ([fillHeld]), and of the copy of a lost item, whose content may differ from the item's (Q-REPO-202);
// and a flight offers one file.
func (f *fetcher) offers(length int64) bool {
	return f.fl.arrived != nil && f.fl.arriving.Load() == nil && !f.rq.background() && !f.st.lost && !fillHeld(f.rq, length)
}

// arrives hands body to the requests that wait for the flight, and leader, nil for nothing, to the one that leads it.
func (f *fetcher) arrives(body arrivingBody, resp *http.Response, leader arrivingBody) {
	a := &arriving{body: body, mediaType: resp.Header.Get("Content-Type"), decided: make(chan struct{}), known: make(chan struct{})}
	if streamedETag(f.rq) != "" {
		a.sha256 = f.rq.Expected.SHA256
	}
	f.arriving = a
	f.leaderReads = leader != nil && f.fl.hold(a, leader, f.rq.Caller.SpoolKey)
	f.fl.arriving.Store(a)
	close(f.fl.arrived)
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

// settle says what a download of the file is recorded as, nil for a file that is none, and records those that wait; refused is the object
// store's error of a file it did not take. The first call counts.
func (a *arriving) settle(d *Delivered, refused error) {
	if a == nil {
		return
	}
	a.mu.Lock()
	if a.settled {
		a.mu.Unlock()
		return
	}
	a.settled, a.delivered, a.refused = true, d, refused
	close(a.known)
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
	a.settle(nil, nil)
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

// readsOwn says that the file the request's own fetch spools answers it while it arrives: a tag is compared only with a digest that is
// known.
func readsOwn(rq Request, st *reqState) bool {
	return st.reader != nil && (!rq.Arriving.Tagged || streamedETag(rq) != "")
}

// readsEarly says that the request's own fetch would send its client bytes of the file it spools before the commit: the last bytes alone
// wait for the checks.
func readsEarly(rq Request, st *reqState) bool {
	return readsOwn(rq, st) && (rq.Arriving.Suffix == 0 || rq.Arriving.Suffix > withheldTail)
}

// awaitReading is awaitOrLeave for a request that entered a flight: one that can be answered while the file arrives is, and gets
// [endAnswered].
func (e *Engine) awaitReading(ctx context.Context, fl *flight, deadline time.Time, rq Request, st *reqState, leads bool) waitEnd {
	if st.reader == nil || fl.arrived == nil {
		return e.awaitOrLeave(ctx, fl, deadline)
	}
	select {
	case <-fl.arrived:
	case <-fl.done:
	case <-ctx.Done():
	}
	a, body := fl.claimOrJoin(rq, leads)
	switch {
	case a == nil: // the stored entry answers
	case ctx.Err() != nil:
		_ = body.Release(rq.Caller.SpoolKey)
	case e.readArriving(ctx, a, body, fl, rq, st):
		return endAnswered
	}
	return e.awaitOrLeave(ctx, fl, deadline)
}

// claimOrJoin returns the arriving file and what the request reads it from, held for the request, or nil when the flight's result is to
// answer: no file is offered, the flight has ended, the file does not say what the request asks, or it would pass its caller's share of the
// spool (Q-STOR-21380). The leader's is held for it already, also when the flight has ended.
func (fl *flight) claimOrJoin(rq Request, leads bool) (*arriving, arrivingBody) {
	if leads {
		return fl.claim()
	}
	select {
	case <-fl.done:
		return nil, nil
	default:
	}
	a := fl.arriving.Load()
	if a == nil || rq.Arriving.Tagged && a.sha256 == nil || !a.body.Retain(rq.Caller.SpoolKey) {
		return nil, nil
	}
	return a, a.body
}

// readArriving answers the request from body, the arriving file's, which is held for it, and lets it go. It reports false when nothing was
// written and the flight's result is to answer: the file was refused, failed or lost before the first byte.
func (e *Engine) readArriving(ctx context.Context, a *arriving, body arrivingBody, fl *flight, rq Request, st *reqState) bool {
	r := &arrivingReader{ctx: ctx, a: a, body: body, rq: rq, ctl: http.NewResponseController(st.reader)}
	r.blobs = e.o.Blobs
	defer func() { e.holdCut(ctx, fl, r.broke) }() // [ArrivingAnswer.Serve] ends a body that fails with a panic
	defer r.release()                              // before the wait of holdCut: the spool is free meanwhile
	if _, window := body.(*blob.Window); window {  // a [blob.Leader] is let go by nobody, so it sizes no window
		defer e.m.windowReader(r)
	}
	cs := CacheStatus{Forwarded: "uri-miss", FwdStatus: http.StatusOK, Stored: true}
	counted := false
	if st.fromOthers() {
		cs = CacheStatus{Hit: true, Collapsed: true, TTL: -1}
	} else if st.stream != nil { // the whole file of its own fetch, which paid for it
		r.paid, counted = st.stream.charge, true
	}
	h := st.reader.Header()
	h.Set("Cache-Status", cs.Header())
	st.answer = rq.Arriving.Serve(ctx, st.reader, ArrivingFile{
		MediaType: a.mediaType, Size: body.Length(), SHA256: a.sha256, Counted: counted, Open: r.open,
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
		if e.await(ctx, fl, time.Time{}) == endDone {
			AttemptLogOf(ctx).leftUnstored(fl.res.unstored)
		}
	}
	fl.leave()
	return true
}

// holdCut keeps the cut of an answer that has begun and ended with broke until the fetch has ended: a client asks again as soon as it is
// cut, and a flight that has failed but is not over would give that request the old failure (R-REPO-041). What is left of the fetch is its
// own end, or the commit where the gate refused this client alone; a client that has gone waits for nothing. A caller inside the process
// then reads the reason in its attempt log ([AttemptLog.Cut]): what the fetch ended with, or the gate's refusal of a file the fetch stored.
func (e *Engine) holdCut(ctx context.Context, fl *flight, broke error) {
	if broke == nil {
		return
	}
	ended := e.await(ctx, fl, time.Time{}) == endDone
	l := AttemptLogOf(ctx)
	if l == nil {
		return
	}
	if ended {
		if fl.res.err != nil {
			broke = errs.ForRequest(fl.res.err, observability.RequestID(ctx))
		} else if _, gate := errs.As(broke); !gate {
			return // lost to another fetch: no reason is known
		}
	}
	l.cutBy(broke)
}

// arrivingReader is the body of one answer.
type arrivingReader struct {
	ctx  context.Context
	a    *arriving
	body arrivingBody
	rq   Request
	ctl  *http.ResponseController
	// paid is the charge of a leader whose fetch counted the bytes of this answer where it read them: the counting writer around the
	// response passes them uncounted and unpaced (R-LIM-006). Nil for every other reader.
	paid *limits.Charge

	off, end int64
	whole    bool  // the answer is the whole file
	free     bool  // the last bytes may leave to this client
	failed   bool  // no byte could be read, so nothing was written
	broke    error // what ended the body before its end, once it had begun
	let      bool  // the spooled file was let go
	passed   bool  // the window holds the reader's offset no more
	lagged   bool  // passed, and before the file was stored: not for the window's end

	first []byte // the byte open waited for, until the first Read takes it

	blobs  BlobStore
	stored io.ReadCloser // the rest of the answer once the window has let a reader go that had begun ([arrivingReader.goOn])
}

// release lets the spooled file go, once.
func (r *arrivingReader) release() {
	if !r.let {
		r.let = true
		_ = r.body.Release(r.rq.Caller.SpoolKey)
	}
}

// open begins the answer at offset once its first byte may leave, and keeps that byte for the first Read: the status line that follows goes
// out with it, also when the fetch fails in between and the file can be read no more (R-REPO-026). It is one byte, so that a reader holds
// no buffer while it waits.
func (r *arrivingReader) open(offset, length int64) (io.ReadCloser, error) {
	r.off, r.end = offset, offset+length
	r.whole = offset == 0 && length == r.body.Length()
	first := make([]byte, 1)
	n, err := r.next(first)
	if _, leads := r.body.(blob.Leader); leads && r.passed {
		// A leader that comes only after the commit has its answer, which its fetch paid for, from the stored file.
		n, err = r.beginStored(first)
	}
	if err != nil {
		r.failed = true
		return nil, err
	}
	r.first = first[:n]
	r.took(n)
	if r.a.isDecided() && r.a.unstored && r.rq.Uncounted != nil {
		r.rq.Uncounted(r.ctx) // known before the status line (Q-BAS-576)
	}
	return r, nil
}

// took moves the reader on by n bytes, which it has now: the writer of a led window may replace them.
func (r *arrivingReader) took(n int) {
	r.off += int64(n)
	if l, ok := r.body.(blob.Leader); ok {
		l.Took(r.off)
	}
}

// next reads what may leave at the reader's offset into p, which holds a byte or more, and waits for the first byte.
func (r *arrivingReader) next(p []byte) (int, error) {
	tail := r.body.Length() - withheldTail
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
	n, err := r.body.ReadAt(r.ctx, r.rq.Caller.SpoolKey, p[:min(int64(len(p)), limit-r.off)], r.off)
	r.lagged = errors.Is(err, blob.ErrPassed)
	r.passed = r.lagged || errors.Is(err, blob.ErrEnded)
	return n, err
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
	return !r.free && r.off >= r.body.Length()-withheldTail || r.body.Arrived() <= r.off
}

func (r *arrivingReader) Read(p []byte) (int, error) {
	if len(r.first) > 0 {
		n := copy(p, r.first)
		r.first = r.first[n:]
		return n, nil
	}
	if r.off >= r.end {
		return 0, io.EOF
	}
	var (
		n   int
		err error
	)
	if !r.passed {
		n, err = r.next(p)
	}
	if r.passed {
		n, err = r.goOn(p)
	}
	r.took(n)
	r.broke = err
	return n, err
}

// goOn reads on from the stored file for a reader the window has let go, once the fetch has stored it: the blob of the digest the fetch
// computed over the bytes the window was fed with, so the answer is one file (Q-REPO-77140). A file that was refused, lost or not stored
// cuts the answer, as does the gate of its body.
func (r *arrivingReader) goOn(p []byte) (int, error) {
	if r.stored == nil {
		r.flush()
		if err := r.openStored(); err != nil {
			return 0, err
		}
	}
	n, err := r.stored.Read(p[:min(int64(len(p)), r.end-r.off)])
	switch {
	case n > 0:
		return n, nil // an error comes again
	case errors.Is(err, io.EOF):
		return 0, io.ErrUnexpectedEOF
	}
	return 0, err
}

// beginStored opens the stored file and reads the byte that open keeps, so that a file that opens and cannot be read leaves the request
// without a status line too.
func (r *arrivingReader) beginStored(first []byte) (int, error) {
	if err := r.openStored(); err != nil {
		return 0, err
	}
	n, err := io.ReadFull(r.stored, first)
	if err != nil {
		_ = r.stored.Close()
		r.stored = nil
	}
	return n, err
}

// openStored lets the window go and opens the rest of the answer in the stored file, once it is stored.
func (r *arrivingReader) openStored() error {
	r.release()
	if !r.free {
		if err := r.passTail(); err != nil {
			return err
		}
	}
	select { // the last bytes may leave before the commit, the stored file is there after it
	case <-r.a.known:
	case <-r.ctx.Done():
		return r.ctx.Err()
	}
	switch d := r.a.delivered; {
	case d == nil:
		return errWithheld
	case !d.Stored:
		return unstoredAnswer(r.a.refused, "The object store did not take the file, and the rest of the answer was to come from there; retry.")
	}
	body, err := r.blobs.Open(r.ctx, r.a.digest, r.body.Length(), blob.OpenOptions{Range: &object.ByteRange{Offset: r.off, Length: r.end - r.off}})
	if err != nil {
		return err
	}
	r.stored = body
	return nil
}

// WriteTo writes the answer. What was written is flushed before the reader waits. A write the client does not take within the server's stall
// timeout fails and ends the answer.
func (r *arrivingReader) WriteTo(w io.Writer) (int64, error) {
	buf := blob.Buffer(int(min(arrivingChunk, r.end-r.off)))
	defer blob.Release(buf)
	var sent int64
	for len(r.first) > 0 || r.off < r.end {
		if sent > 0 && r.waits() {
			r.flush()
		}
		n, err := r.Read(*buf)
		if err != nil {
			r.release() // the answer is cut now: a client that takes nothing does not hold the file for the flush
			r.flush()
			return sent, err
		}
		r.paid.BeginStream()
		n, err = w.Write((*buf)[:n])
		r.paid.EndStream()
		sent += int64(n)
		if err != nil {
			return sent, err
		}
	}
	r.flush()
	return sent, nil
}

// flush hands the client what was written.
func (r *arrivingReader) flush() { flushTo(r.ctl) }

// flushTo hands a client what was written to it: before its answer waits, and before it is cut, since the server drops with the connection
// what it still buffers, the status line first.
func flushTo(ctl *http.ResponseController) { _ = ctl.Flush() }

// Close implements io.Closer: the file is let go with the answer.
func (r *arrivingReader) Close() error {
	r.release()
	if r.stored != nil {
		return r.stored.Close()
	}
	return nil
}
