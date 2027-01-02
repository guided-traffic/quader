package uploads

import (
	"context"
	"errors"
	"io"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/object"
)

// A part the object store does not take, because it does not answer or is full, ends the staging of a fill and not its transfer where
// somebody reads the body while it arrives (storage.md R-STOR-118, Q-REPO-15340):
//
//	part ──▶ part ──▶ refused ──▶ the rest of the body is read through the same hashes and bounds, nothing of it written
//	                    │                                                     └──▶ Fill: the digests of the whole body, Unstored
//	                    └─▶ the stage: aborted at once on a full store, whose room it holds; in an outage left until the body has
//	                        reached its client, then kept for the next fill ([Fill.Keep]), or aborted where the body was refused
//
// A store that does not answer is asked nothing in between: each answer may take its whole timeout, and the body waits for none.

// notTakenError is the object store's error for a write it did not take, with the hashes of every byte read of the body so far.
type notTakenError struct {
	error
	h *hashes
	// undo aborts the multipart upload the write created, which no record names; nil for none.
	undo func()
}

func (e *notTakenError) abort() {
	if e.undo != nil {
		e.undo()
	}
}

func (e *notTakenError) Unwrap() error { return e.error }

// notTaken is err with h where it is the object store's own ([blob.NotTaken]), else err.
func notTaken(err error, h *hashes) error {
	if blob.NotTaken(err) {
		return &notTakenError{error: err, h: h}
	}
	return err
}

// readOn ends the staging of the fill r, whose write the object store did not take, and reads rest, the body behind the bytes the fill has
// read, to its end. The fill it returns is not stored; in an outage it still has its stage, for [Fill.Keep] or [Fill.Close].
func (s *Service) readOn(ctx context.Context, r row, writer string, refused *notTakenError, rest io.Reader, o FillOptions) (*Fill, error) {
	full := object.IsFull(refused.error)
	if full {
		refused.abort()
		_ = s.cutFill(ctx, r.ID, writer, o, refused.error)
	} else {
		defer s.keepClaim(ctx, r, writer)()
	}
	d, err := s.hashRest(ctx, r, refused.h, rest, o.Declared)
	if err != nil {
		if full {
			return nil, err
		}
		refused.abort()
		return nil, s.cutFill(ctx, r.ID, writer, o, err)
	}
	f := &Fill{s: s, id: r.ID, hashed: blob.Hashed(d), ended: full, unstored: refused.error, undo: refused.abort}
	f.keepStage = func() { _ = s.cutFill(context.Background(), r.ID, writer, o, refused.error) }
	return f, nil
}

// Keep leaves the stage of an unstored fill, whose body the caller has accepted and handed on, to the next fill of the item; without a
// recorded part, or for a fill nobody can continue, it is aborted. The caller calls it after the last byte has left, since the store may not
// answer. It does nothing for a fill without a stage, and for one that is stored.
func (f *Fill) Keep() {
	if f.unstored == nil || f.ended {
		return
	}
	f.ended = true
	f.undo()
	f.keepStage()
}

// hashRest reads rest through h, within the bounds of a staged body, and returns the digests of the whole body.
func (s *Service) hashRest(ctx context.Context, r row, h *hashes, rest io.Reader, declared int64) (blob.Digests, error) {
	rest = io.LimitReader(rest, declared-h.n+1) // as in stageRest
	b := s.bound(r, 0)
	buf := make([]byte, 64<<10)
	for {
		if err := ctx.Err(); err != nil {
			return blob.Digests{}, err
		}
		n, err := rest.Read(buf)
		if h.n+int64(n) > b.bytes {
			return blob.Digests{}, b.refusal()
		}
		h.write(buf[:n])
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return blob.Digests{}, err
		}
	}
	return h.digests(), wholeBody(declared, h.n)
}
