package uploads

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"time"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/errs"
)

// A staged fill that is cut keeps its stage (storage.md R-STOR-118, Q-STOR-851): the row records after every part what it takes to go on,
// the multipart upload, the parts with their ETags, the byte count and the state of the four hash functions, and the row of a fill whose
// upstream gave something to check a continuation by carries the facts of the first answer. The next fill of the item, on any replica,
// finds the stage by the item's path, takes its claim and goes on behind the last recorded part:
//
//	fill ──▶ part, record ──▶ part, record ──▶ cut: the claim released (a killed replica's ends with its lease)
//	                                             │
//	next fill ──▶ FindStages ──▶ ClaimStage ──▶ the rest of the body ──▶ ContinueStage ──▶ Fill.Commit
//
// The claim is a session's (R-STOR-011 step 2): one fill leads a stage at a time, whatever the flight lock says, and a holder that lost it
// writes nothing.

// StageFacts are what a fill records of its upstream's answer for a later fill to check before it continues the stage, and what the
// commit needs when every byte is staged already.
type StageFacts struct {
	// Source is the key of the address and the account the bytes came from (the proxy's).
	Source string `json:"source"`
	// ETag and LastModified are the answer's validators as sent.
	ETag         string `json:"etag,omitempty"`
	LastModified string `json:"lastModified,omitempty"`
	// Length is the file's length; a file without an announced one is not continued.
	Length int64 `json:"length"`
	// Digest is the file's digest as the format knew it before the fetch, "sha256:<hex>" or "sha512:<hex>"; "" for none.
	Digest string `json:"digest,omitempty"`
	// MediaType and URL are the answer's media type and the item's upstream address.
	MediaType string `json:"mediaType,omitempty"`
	URL       string `json:"url,omitempty"`
}

// FillOptions are what a fill is besides its bytes.
type FillOptions struct {
	// Path is the item's path.
	Path string
	// Declared is the length of the whole file, -1 when unknown.
	Declared int64
	// Facts make the fill one a later fill may continue; nil aborts it when it is cut.
	Facts *StageFacts
	// Refused reports an error of the body that refuses the file itself (too large for the remote), after which the stage has no use.
	Refused func(error) bool
	// Stop is asked at every part boundary: true ends the fill there, its stage kept (the replica drains, R-ARCH-024).
	Stop func() bool
	// Room is asked before a fill holds more than its first part: for two parts once that part is full and the body goes on, before anything
	// is staged, then for the parts recorded and one more when the body goes on behind a part. Its error ends the fill. nil asks nobody.
	Room func(n int64) error
	// Caller is whose share of the spool the first part counts against until the body is known to go on, before Room is asked, or, of a body
	// of at most one part, until the fill is closed; "" is nobody's (R-STOR-004).
	Caller string
	// Recorded is told the bytes of every part recorded for a later fill to go on from; it is not called without Facts.
	Recorded func(n int64)
	// ReadOn says that somebody reads the body while it arrives, so a write the object store does not take ends the staging and not the
	// body: the fill reads it to its end and is [Fill.Unstored]. Without it, of a body of unknown length and of a fill that continues a
	// stage, whose first bytes nobody reads, such a write ends the fill with the store's error.
	ReadOn bool
}

// record is Recorded of a fill that can be continued, else nil.
func (o FillOptions) record() func(int64) {
	if o.Facts == nil {
		return nil
	}
	return o.Recorded
}

// ask asks Room for n bytes.
func (o FillOptions) ask(n int64) error {
	if o.Room == nil {
		return nil
	}
	return o.Room(n)
}

// recorded are the row's fill_path and fill_facts.
func (o FillOptions) recorded() (path, facts string, err error) {
	if o.Facts == nil || o.Path == "" {
		return "", "", nil
	}
	b, err := json.Marshal(o.Facts)
	if err != nil {
		return "", "", errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	return o.Path, string(b), nil
}

// Stage is the stage of a cut fill as a later fill of the item finds it.
type Stage struct {
	ID uuid.UUID
	// Received are the bytes it holds.
	Received int64
	Facts    StageFacts
	// Whole says that every byte is in the object store and only the commit is missing: nothing is asked of the upstream.
	Whole bool
	// Age is the time since its first byte.
	Age time.Duration
	// Claimed is how long another fill's claim still runs, zero for none.
	Claimed time.Duration

	state  State
	row    row
	writer string
}

// CutError is the failure of a fill whose stage stays: Kept are the bytes a later fill of the item does not fetch again.
type CutError struct {
	Kept int64
	Err  error
}

func (e *CutError) Error() string { return e.Err.Error() }
func (e *CutError) Unwrap() error { return e.Err }

var (
	// ErrStopped ends a fill at a part boundary because FillOptions.Stop asked for it.
	ErrStopped = errors.New("uploads: the fill stopped at a part boundary")
	errStopped = ErrStopped
	// ErrStageLost says that the parts of a stage are not in the object store any more; the stage is dropped.
	ErrStageLost = errors.New("uploads: the stage is not in the object store any more")
)

// FindStages are the stages of the item at path that a fill may continue, the one with the most bytes first. A row whose facts this
// release cannot read is left to the collection run.
func (s *Service) FindStages(ctx context.Context, repo int64, path string) ([]Stage, error) {
	found, err := s.rows.findFill(ctx, repo, path)
	if err != nil {
		return nil, err
	}
	out := make([]Stage, 0, len(found))
	for _, f := range found {
		st := Stage{ID: f.ID, Received: f.Received, Age: f.Age, Claimed: f.Claimed, state: f.State}
		if err := json.Unmarshal([]byte(f.Facts), &st.Facts); err != nil {
			s.log.Warn("the facts of a staged fill do not read; it is not continued", "session", f.ID, "error", err)
			continue
		}
		st.Whole = f.State != StateOpen || f.Received == st.Facts.Length
		out = append(out, st)
	}
	return out, nil
}

// StageMaxAge is the age past which a stage is not continued (proxy.staged_fills.stage_max_age).
func (s *Service) StageMaxAge() time.Duration { return s.fillAge }

// ClaimStage takes the claim of a stage for a fill that continues it; false when another fill holds it, or it moved on or ended since it
// was found. A stage that is being completed needs none: its finalize steps are a session's, each idempotent. A stage whose connection
// cannot be asked now is an error, and is not claimed.
func (s *Service) ClaimStage(ctx context.Context, st Stage) (Stage, bool, error) {
	if st.state != StateOpen {
		r, found, err := s.rows.get(ctx, st.ID, s.fillAge)
		if err != nil || !found || r.State == StateAborted || r.State == StateDone {
			return st, false, err
		}
		st.row, st.state = r, r.State
		_, err = s.connection(r)
		return st, err == nil, err
	}
	writer := uuid.New().String()
	r, ok, err := s.rows.claim(ctx, st.ID, writer, st.Received, s.cfg.WriterLease, s.fillAge)
	if err != nil || !ok {
		return st, false, err
	}
	if _, err := s.connection(r); err != nil {
		s.release(ctx, r.ID, writer)
		return st, false, err
	}
	st.row, st.writer = r, writer
	return st, true, nil
}

// ReleaseStage gives the claim of a stage back that its fill did not continue: the stage stays for the next one.
func (s *Service) ReleaseStage(ctx context.Context, st Stage) {
	if st.writer != "" {
		s.release(ctx, st.ID, st.writer)
	}
}

// DropStage ends a stage no fill continues and removes what it staged, with a context of its own.
func (s *Service) DropStage(ctx context.Context, st Stage) {
	actx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()
	s.abortFill(actx, st.ID)
}

// ContinueStage writes the rest of the file behind the bytes the claimed stage holds and returns the fill of the whole file, its digests
// computed over every byte of both. body starts at st.Received; it is not read for a stage that is Whole. A fill that is cut again keeps
// the stage with what this one added.
func (s *Service) ContinueStage(ctx context.Context, st Stage, body io.Reader, o FillOptions) (*Fill, error) {
	if st.state != StateOpen {
		h, err := restoreHashes(st.row.HashState)
		if err != nil {
			s.DropStage(ctx, st)
			return nil, errs.E(errs.Internal, errs.CodeInternal, "The staged fill has no valid hash state; fetch it again.", errs.WithCause(err))
		}
		return &Fill{s: s, id: st.ID, hashed: blob.Hashed(h.digests()), keep: true}, nil
	}
	if st.Whole {
		body = eofReader{}
	}
	d, err := s.continueStage(ctx, st, body, o)
	if err != nil {
		return nil, s.cutFill(ctx, st.ID, st.writer, o, err)
	}
	return &Fill{s: s, id: st.ID, hashed: blob.Hashed(d), keep: true}, nil
}

func (s *Service) continueStage(ctx context.Context, st Stage, body io.Reader, o FillOptions) (blob.Digests, error) {
	defer s.keepClaim(ctx, st.row, st.writer)()
	r := st.row
	p, err := s.writable(ctx, &r, st.writer)
	if err == nil {
		p, err = s.withCrypt(p, r)
	}
	if err != nil {
		return blob.Digests{}, err
	}
	defer p.close()
	return s.stageRest(ctx, p, r, st.writer, body, o)
}

type eofReader struct{}

func (eofReader) Read([]byte) (int, error) { return 0, io.EOF }

// cutFill ends a fill that failed with err: one that lost its claim leaves the stage to the fill that took it; one that can be continued
// and has recorded a part gives its claim back and keeps it, the error then a [*CutError]; any other is aborted, and so is every one a
// full store refused: its parts hold room there, and the next fill could not go on either.
func (s *Service) cutFill(ctx context.Context, id uuid.UUID, writer string, o FillOptions, err error) error {
	if errors.Is(err, errLostClaim) {
		return errs.E(errs.Unavailable, errs.CodeUnavailable, "The fill lost its hold on the staged file; retry.", errs.WithRetryAfter(time.Second), errs.WithCause(err))
	}
	cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()
	lost := blob.IsNoSuchUpload(err)
	if o.Facts != nil && !lost && !object.IsFull(err) && !refusesFile(err, o) {
		r, found, gerr := s.rows.get(cctx, id, s.fillAge)
		if gerr != nil || (found && r.State != StateAborted && r.Received > 0) {
			s.release(cctx, id, writer)
			return &CutError{Kept: r.Received, Err: err}
		}
	}
	s.abortFill(cctx, id)
	if lost {
		return errs.E(errs.Unavailable, errs.CodeUnavailable, "The part of the file fetched before is not in the object store any more; retry.",
			errs.WithRetryAfter(time.Second), errs.WithCause(errors.Join(ErrStageLost, err)))
	}
	return err
}

// shortBody is a body that ended before its announced length without an error of the connection: the rest is still to be had.
type shortBody struct{ error }

func (e *shortBody) Unwrap() error { return e.error }

// refusesFile says that a failure judges the file and not its transfer, so that its stage has no use: a body longer than announced, one
// beyond a bound, and a state of the stage that does not read.
func refusesFile(err error, o FillOptions) bool {
	var short *shortBody
	switch {
	case errors.As(err, &short):
		return false
	case errors.Is(err, blob.ErrLengthMismatch), o.Refused != nil && o.Refused(err):
		return true
	}
	e, ok := errs.As(err)
	return ok && (e.Kind == errs.TooLarge || e.Kind == errs.Internal)
}

// keepClaim renews the claim of a fill while its body arrives, every third of the lease: a part of a slow upstream may take longer than
// the lease, and only a fill that died may be replaced (Q-STOR-853). The returned function ends it and waits for it.
func (s *Service) keepClaim(ctx context.Context, r row, writer string) func() {
	every := s.cfg.WriterLease / 3
	if every <= 0 {
		return func() {}
	}
	stop, done := make(chan struct{}), make(chan struct{})
	renew := s.renewer(r, writer)
	go func() {
		defer close(done)
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				if err := renew(ctx); errors.Is(err, errLostClaim) {
					return // the next part finds it out
				}
			}
		}
	}()
	return func() { close(stop); <-done }
}
