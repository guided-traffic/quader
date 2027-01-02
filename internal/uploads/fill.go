package uploads

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
)

// A remote's fill larger than one part is staged in the object store as an upload session is (storage.md R-STOR-118, Q-STOR-711,
// ADR-390): its body passes the spool one part at a time into the multipart upload of a staging object, while the four hash functions
// run over it once. The fetch compares the digests with what the upstream announced and only then finalizes the session (the last part,
// the completion, the server-side copy to the content address, the commit in the transaction that links the item), or aborts it. The row
// is a session of origin fill with no principal: no request continues it, it counts toward no caller's bounds, and the collection run and
// the orphan sweep clean it when its fetch ends without doing so. A fill that is cut keeps its stage for the next fill of the item
// (stage.go, Q-STOR-851).

// cleanupTimeout bounds the removal of a fill's staging objects after its fetch ended, whatever ended it.
const cleanupTimeout = 30 * time.Second

// Fill is the body of one remote's fill: in the spool when it is at most one part, else staged. The caller closes it on every path; a
// staged fill that Close finds not committed is aborted and its objects removed.
type Fill struct {
	s *Service
	// spooled is the whole body of a fill of at most one part, nil for a staged one.
	spooled *blob.Spooled
	// hashed are the digests of a staged fill's body.
	hashed *blob.Spooled
	id     uuid.UUID
	ended  bool
	// keep says that the stage stays for a later fill when the commit is cut (Q-STOR-851).
	keep bool
	// unstored is the object store's error for which a fill read to its end is not stored.
	unstored error
	// undo and keepStage are the ends of an unstored fill's stage: undo aborts the multipart upload no record names, before either end, and
	// keepStage leaves the recorded parts to the next fill ([Fill.Keep]). nil for a fill that is stored.
	undo, keepStage func()
}

// Staged says that the body is in the object store, not in the spool.
func (f *Fill) Staged() bool { return f.spooled == nil }

// Unstored is the object store's error for a part it did not take of a body that was read to its end ([FillOptions].ReadOn), nil for none.
// Such a fill has the digests of the whole body and nothing to commit. The stage an outage left it is the caller's to keep ([Fill.Keep]).
func (f *Fill) Unstored() error { return f.unstored }

// Spooled is the body as the fetch reads it: the spooled body of a fill of at most one part; for a staged one its digests and size
// alone ([blob.Hashed]), which cannot be read and are never committed themselves.
func (f *Fill) Spooled() *blob.Spooled {
	if f.spooled != nil {
		return f.spooled
	}
	return f.hashed
}

// Commit finalizes a staged fill as a session (R-STOR-011 Finalize): the tail becomes the last part, the multipart upload is completed
// and commit runs on the [blob.Staged] blob, with markDone to call in the transaction that links the item. The staging objects and the
// row are removed afterwards. A commit the fetch's end or the object store cut keeps the stage of a fill that can be continued: every byte
// is in the store, and the next fill of the item commits it without asking the upstream (Q-STOR-851). Any other failure leaves the fill to
// Close, which aborts it. A fill of at most one part is not committed here.
func (f *Fill) Commit(ctx context.Context, commit CommitFunc) error {
	if !f.Staged() {
		return errs.E(errs.Internal, errs.CodeInternal, "A fill of one part is committed from the spool.")
	}
	if f.unstored != nil {
		return f.unstored
	}
	if f.ended {
		return errs.E(errs.Internal, errs.CodeInternal, "The staged fill has ended.")
	}
	r, found, err := f.s.rows.get(ctx, f.id, f.s.fillAge)
	if err == nil && (!found || r.State == StateAborted) {
		return errs.E(errs.Unavailable, errs.CodeUnavailable, "The staged fill was aborted; fetch it again.", errs.WithRetryAfter(time.Second))
	}
	if err == nil {
		_, err = f.s.complete(ctx, r, commit)
	}
	if err != nil {
		if f.keep && (ctx.Err() != nil || errs.KindOf(err) == errs.Unavailable) {
			f.ended = true
			f.s.log.Info("the commit of a staged remote fill was cut; its stage stays for the next fill of the item", "session", f.id, "bytes", f.hashed.Size, "error", err)
		}
		return err
	}
	f.ended = true
	dctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()
	if err := f.s.rows.deleteCleaned(dctx, f.id); err != nil { // the session is done and its objects are removed: the row has no use
		f.s.log.Warn("could not delete the row of a finished fill; the collection run will", "session", f.id, "error", err)
	}
	return nil
}

// Close returns the spool's budget of a fill of at most one part, and aborts a staged fill that was not committed and removes what it
// staged, with a context of its own: the fetch's may be what ended. So it does with the stage of an unstored fill that is not kept: the
// body was refused, and the next fill would only bring it again.
func (f *Fill) Close() error {
	if f.spooled != nil {
		return f.spooled.Close()
	}
	if f.ended {
		return nil
	}
	f.ended = true
	if f.undo != nil {
		f.undo()
	}
	ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cancel()
	f.s.abortFill(ctx, f.id)
	return nil
}

// abortFill aborts the row of a fill and removes what it staged; the collection run removes what a failure here leaves.
func (s *Service) abortFill(ctx context.Context, id uuid.UUID) {
	r, found, err := s.rows.get(ctx, id, s.fillAge)
	if err != nil {
		s.log.Warn("could not read a staged fill to abort it; the collection run will", "session", id, "error", err)
		return
	}
	if found {
		s.abortAndClean(ctx, r, blob.SessionAborted)
	}
}

// StageFill reads a remote's fill for the repository repo (R-STOR-118). o.Path names the item, for the row; o.Declared is the body's
// announced length, -1 when unknown. A body of at most one part (storage.uploads.part_size) stays in the spool, with every digest; a
// longer one is staged, and the spool holds one part of it at a time. Either way the caller verifies the digests before it commits, and
// closes the result. Where somebody reads the body meanwhile (o.ReadOn), a part the object store does not take ends the staging alone, and
// the result is [Fill.Unstored]. A body that is longer than its declared length aborts what was staged; so does every other failure of a fill without
// facts. One with facts (o.Facts) that is cut keeps its recorded parts for the next fill of the item, and the error is a [*CutError]. The
// parts of a staged fill count on the spool's budget alone here: its caller's share is the fetch's to hold ([blob.PartHold]).
func (s *Service) StageFill(ctx context.Context, repo int64, body io.Reader, o FillOptions) (*Fill, error) {
	part := s.PartSize()
	br := bufio.NewReader(body)
	h := newHashes()
	tee := func(p []byte) error { h.write(p); return nil }
	first, err := s.spool.IngestSegment(ctx, nil, br, part, blob.SegmentOptions{Caller: o.Caller, Fill: true, Tee: tee})
	if err != nil {
		return nil, err
	}
	if first.Size < part || atEOF(br) {
		if err := lengthOf(o.Declared, h.n); err != nil {
			_ = first.Close()
			return nil, err
		}
		first.Digests = h.digests()
		return &Fill{s: s, spooled: first}, nil
	}
	defer first.Close()
	first.LeaveShare() // the body goes on: whoever gives the room counts one part for as long as the fill runs
	if err := o.ask(2 * part); err != nil {
		return nil, err
	}
	o.Room = onlyFor(o.Room, br)
	r := row{
		ID: uuid.New(), RepoID: repo, AddressedID: repo, Binding: fillBinding(o.Path), PartSize: part, State: StateOpen,
		Conn: s.startConnection(), Fill: true,
	}
	if r.FillPath, r.FillFacts, err = o.recorded(); err != nil {
		return nil, err
	}
	if r.HashState, err = newHashes().marshal(); err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	if c, ok := s.conns.Get(r.Conn); ok && c.Encrypted() {
		if r.SealedKey, err = s.newSealedKey(r.ID); err != nil { // as a session's start draws it (R-STOR-081)
			return nil, err
		}
	}
	if err := s.rows.insertFill(ctx, r); err != nil {
		return nil, err
	}
	writer := uuid.New().String()
	d, err := s.stageFirst(ctx, r, writer, h, first, br, o)
	if refused := (*notTakenError)(nil); errors.As(err, &refused) {
		if o.ReadOn && o.Declared >= 0 {
			_ = first.Close()
			return s.readOn(ctx, r, writer, refused, br, o)
		}
		refused.abort()
	}
	if err != nil {
		return nil, s.cutFill(ctx, r.ID, writer, o, err)
	}
	return &Fill{s: s, id: r.ID, hashed: blob.Hashed(d), keep: o.Facts != nil}, nil
}

// stageFirst writes the first part and the rest of the body of a staged fill under the fill's claim ([Service.stageRest]).
func (s *Service) stageFirst(ctx context.Context, r row, writer string, h *hashes, first *blob.Spooled, rest io.Reader, o FillOptions) (blob.Digests, error) {
	claimed, ok, err := s.rows.claim(ctx, r.ID, writer, 0, s.cfg.WriterLease, s.fillAge)
	if err != nil {
		return blob.Digests{}, err
	}
	if !ok {
		return blob.Digests{}, errs.E(errs.Unavailable, errs.CodeUnavailable, "The staged fill could not be claimed; fetch it again.", errs.WithRetryAfter(time.Second))
	}
	defer s.keepClaim(ctx, claimed, writer)()
	r = claimed
	p, err := s.writable(ctx, &r, writer)
	if err == nil {
		p, err = s.withCrypt(p, r)
	}
	if err != nil {
		return blob.Digests{}, notTaken(err, h)
	}
	defer p.close()
	pt, created, err := s.sendPart(ctx, p, r.ID, "", 1, first, 0, nil, s.renewer(r, writer))
	if err != nil {
		undo := func() { s.abortUpload(ctx, p, r.ID, created) }
		if blob.NotTaken(err) {
			return blob.Digests{}, &notTakenError{error: err, h: h, undo: undo}
		}
		undo()
		return blob.Digests{}, err
	}
	hs, err := h.marshal()
	if err != nil {
		return blob.Digests{}, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	rctx, cancel := recordCtx(ctx)
	err = s.rows.recordPart(rctx, r.ID, writer, h.n, hs, s.cfg.WriterLease, pt, created)
	cancel()
	if err != nil {
		s.abortUpload(ctx, p, r.ID, created)
		return blob.Digests{}, err
	}
	if rec := o.record(); rec != nil {
		rec(h.n)
	}
	_ = first.Close() // the first part is in the store: the spool holds the next one only
	if r, err = s.claimedRow(ctx, r.ID); err != nil {
		return blob.Digests{}, err
	}
	return s.stageRest(ctx, p, r, writer, rest, o)
}

// stageRest writes the bytes of a claimed fill after those its row has recorded, and records its end with the digest it computed, which
// moves it to completing: nothing can be appended any more, and Commit finalizes it. A body that ends before the declared length records
// nothing beyond its last part.
func (s *Service) stageRest(ctx context.Context, p pin, r row, writer string, rest io.Reader, o FillOptions) (blob.Digests, error) {
	if o.Declared >= 0 {
		rest = io.LimitReader(rest, o.Declared-r.Received+1) // a body longer than declared is refused at its end, not read to its end
	}
	res, err := s.stream(ctx, p, r, writer, rest, 0, &streamState{received: r.Received, end: o.Declared, stop: o.Stop, ask: o.ask, recorded: o.record()})
	if err != nil {
		return blob.Digests{}, err
	}
	d := res.h.digests()
	if err := wholeBody(o.Declared, d.Size); err != nil {
		s.removeObjects(ctx, p, res.newObjects) // nothing records the tail of a body of another length
		return blob.Digests{}, err
	}
	e := res.e // unchanged when the body ended with a recorded part: the row records its end alone
	e.Completing, e.Digest = true, d.SHA256[:]
	rctx, cancel := recordCtx(ctx)
	err = s.rows.recordEnd(rctx, r.ID, writer, e)
	cancel()
	if err != nil {
		if errors.Is(err, errLostClaim) {
			s.removeObjects(ctx, p, res.newObjects)
		}
		return blob.Digests{}, err
	}
	s.removeObjects(ctx, p, res.oldObjects)
	return d, nil
}

// claimedRow reads the row of a fill after a record, with its parts and its tail as they stand.
func (s *Service) claimedRow(ctx context.Context, id uuid.UUID) (row, error) {
	r, found, err := s.rows.get(ctx, id, s.fillAge)
	if err != nil {
		return row{}, err
	}
	if !found || r.State != StateOpen {
		return row{}, errs.E(errs.Unavailable, errs.CodeUnavailable, "The staged fill was aborted; fetch it again.", errs.WithRetryAfter(time.Second))
	}
	return r, nil
}

// atEOF reports that the reader has no byte left; a read error other than the end counts as more to come, and the next read returns it.
func atEOF(r *bufio.Reader) bool {
	_, err := r.Peek(1)
	return errors.Is(err, io.EOF)
}

// onlyFor is room for a body that goes on: one that ended with its last part asks for none.
func onlyFor(room func(int64) error, body *bufio.Reader) func(int64) error {
	if room == nil {
		return nil
	}
	return func(n int64) error {
		if atEOF(body) {
			return nil
		}
		return room(n)
	}
}

// lengthOf refuses a body whose length differs from its announced one (declared below zero is none).
func lengthOf(declared, got int64) error {
	if declared < 0 || declared == got {
		return nil
	}
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError,
		"The upstream body has "+strconv.FormatInt(got, 10)+" bytes, its Content-Length announced "+strconv.FormatInt(declared, 10)+".",
		errs.WithCause(fmt.Errorf("%w: %d of %d bytes", blob.ErrLengthMismatch, got, declared)))
}

// wholeBody is [lengthOf] for a staged body, which one that ended short may still be continued behind ([shortBody]).
func wholeBody(declared, got int64) error {
	err := lengthOf(declared, got)
	if err != nil && got < declared {
		return &shortBody{err}
	}
	return err
}

// fillBinding is the item's path as the row's binding, cut to the column's bound at a character boundary: it names the fill for an
// operator and is matched by no request.
func fillBinding(path string) string {
	if len(path) <= maxBinding {
		return path
	}
	cut := path[:maxBinding]
	for len(cut) > 0 && !utf8.ValidString(cut) {
		cut = cut[:len(cut)-1]
	}
	return cut
}
