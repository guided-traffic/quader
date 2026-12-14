package uploads

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/blobcrypt"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
)

// A session held for a later commit (ADR-537, formats/huggingface.md R-HF-028): the client names the blob by its SHA-256 and length
// before it sends a byte, sends it in parts to URLs that carry no session id, completes it in a request of its own, and names it in a
// commit of yet another request, which links it with the other files of that commit.
//
//	Hold (first bytes) ──▶ Find (each part) ──▶ Append ──▶ Assemble (finalize steps 1, 2) ──▶ Held ──▶ the commit ends it (step 4)
//
// Hold records the SHA-256 as the session's digest from the start, so that every request finds the one live session of the scope that
// declares it; Assemble is a finalize without its commit; Held hands the assembled blob to the commit, whose transaction ends the session.

// Admit is the part size a session started now cuts a blob into, and the refusal of a declared length above a session's bound, before any
// session exists (R-STOR-117): an answer that names the parts of an upload ahead of it, and refuses one too large, asks it. limit is the
// repository's maximum upload size, 0 for none.
func (s *Service) Admit(declared, limit int64) (int64, error) {
	if b := s.bound(row{PartSize: s.PartSize()}, limit); declared > b.bytes {
		return 0, b.refusal()
	}
	return s.PartSize(), nil
}

// Hold opens a session of the scope for a blob whose SHA-256 sum and length declared its client names before it sends a byte: the sum
// is the session's digest from the start, and the session takes no byte beyond declared (R-STOR-117). A live session of the scope that
// declares sum is returned instead, so that there is one at a time per blob; started says which. The rest is Start's.
func (s *Service) Hold(ctx context.Context, target int64, sc Scope, sum [32]byte, declared, limit int64) (sess Session, started bool, err error) {
	for range 2 {
		var found bool
		if sess, found, err = s.Find(ctx, sc, sum); err != nil || found {
			return sess, false, err
		}
		sess, err = s.start(ctx, target, sc, declared, limit, bytes.Clone(sum[:]))
		if !errors.Is(err, errDeclaredLive) {
			return sess, err == nil, err
		}
		// a start of another request of the blob came first: its session is the one
	}
	return Session{}, false, errs.E(errs.Unavailable, errs.CodeUnavailable, "The upload is being started by another request; retry.",
		errs.WithRetryAfter(time.Second))
}

// Find reads the live session of the scope whose start declared sum (Hold): open, completing or assembled; false when there is none. A
// session past its maximum age is none, and is set to aborted as at every lookup.
func (s *Service) Find(ctx context.Context, sc Scope, sum [32]byte) (Session, bool, error) {
	return s.find(ctx, sc, sum[:])
}

// FindMany is Find for many sums of one scope (an LFS batch, formats/huggingface.md R-HF-027): the sessions are found in one statement,
// and only a session found is read and judged as Find judges it. A sum without a live session is absent.
func (s *Service) FindMany(ctx context.Context, sc Scope, sums [][32]byte) (map[[32]byte]Session, error) {
	principal, err := canonicalPrincipal(sc.Principal)
	if err != nil || len(sums) == 0 {
		return nil, err
	}
	sc.Principal = principal
	digests := make([][]byte, len(sums))
	for i := range sums {
		digests[i] = sums[i][:]
	}
	ids, err := s.rows.findDeclaredMany(ctx, sc, digests)
	if err != nil {
		return nil, err
	}
	out := make(map[[32]byte]Session, len(ids))
	for sum, id := range ids {
		r, err := s.lookup(ctx, id, sc)
		if errs.KindOf(err) == errs.NotFound {
			continue
		}
		if err != nil {
			return nil, err
		}
		out[sum] = sessionOf(r)
	}
	return out, nil
}

// FindBound is Find for a binding that names one blob of its own (a Hugging Face xorb, ADR-541): the newest live session of the scope
// that Hold opened, whatever SHA-256 it declared.
func (s *Service) FindBound(ctx context.Context, sc Scope) (Session, bool, error) {
	return s.find(ctx, sc, nil)
}

// Unit is the separator of a binding's parts (ADR-541): "<package>\x1f<group>\x1f<member>" names one blob of a group of sessions that
// count as one toward storage.uploads.max_open_sessions, decided on the package. A binding without it is a session of its own.
const Unit = "\x1f"

// GroupOf is the group a binding belongs to, its part before the last [Unit]; "" for a binding without one.
func GroupOf(binding string) string {
	if i := strings.LastIndex(binding, Unit); i >= 0 {
		return binding[:i]
	}
	return ""
}

func (s *Service) find(ctx context.Context, sc Scope, sum []byte) (Session, bool, error) {
	principal, err := canonicalPrincipal(sc.Principal)
	if err != nil {
		return Session{}, false, err
	}
	sc.Principal = principal
	id, found, err := s.rows.findDeclared(ctx, sc, sum)
	if err != nil || !found {
		return Session{}, false, err
	}
	r, err := s.lookup(ctx, id, sc)
	if errs.KindOf(err) == errs.NotFound {
		return Session{}, false, nil
	}
	if err != nil {
		return Session{}, false, err
	}
	return sessionOf(r), true, nil
}

// Assemble is a finalize without its commit (R-STOR-011 finalize steps 1 and 2): the bytes of last are handled as Finalize handles them,
// the computed SHA-256 must equal sum (else an error of kind Invalid, and the session stays open), and the staging object is assembled.
// The session then waits in assembled for the commit that names it (Held). A session completing is continued without its body, one
// assembled is returned as it is; a session that is done is unknown, since its commit took it.
func (s *Service) Assemble(ctx context.Context, id uuid.UUID, sc Scope, offset int64, sum [32]byte, last io.Reader, declared, limit int64) (Session, error) {
	r, err := s.lookup(ctx, id, sc)
	if err != nil {
		return Session{}, err
	}
	switch r.State {
	case StateOpen:
		if offset >= 0 && offset != r.Received {
			return sessionOf(r), outOfOrder("The chunk does not start at the received count.")
		}
		if err := s.admitDeclared(ctx, r, declared, limit); err != nil {
			return sessionOf(r), err
		}
		cur, err := s.closeOpen(ctx, r, sc, offset, sum, last, limit)
		if err != nil {
			return sessionOf(cur), err
		}
		r = cur
	case StateCompleting, StateAssembled:
		if !bytes.Equal(r.Digest, sum[:]) {
			return Session{}, digestInvalid()
		}
	default:
		return Session{}, unknown()
	}
	if r.State == StateAssembled {
		return sessionOf(r), nil
	}
	p, err := s.pinned(ctx, r)
	if err != nil {
		return Session{}, err
	}
	defer p.close()
	_, r, err = s.assemble(ctx, p, r)
	if errors.Is(err, errDone) {
		return Session{}, unknown()
	}
	if err != nil {
		return Session{}, err
	}
	return sessionOf(r), nil
}

// pinned is the connection of a session that finalizes, with its data key on an encrypted one; a session whose connection changed its
// encryption fails.
func (s *Service) pinned(ctx context.Context, r row) (pin, error) {
	p, err := s.connection(r)
	if err == nil {
		p, err = s.withCrypt(p, r)
	}
	if errors.Is(err, errKindChanged) {
		return pin{}, s.failSession(ctx, r, "the connection of the upload changed its encryption", err)
	}
	return p, err
}

// HeldBlob is the blob of an assembled session for the commit of another request (ADR-537): Staged is what the commit writes, with
// the server-side copy of the staging object as its object write; End ends the session in that commit's transaction.
type HeldBlob struct {
	s      *Service
	r      row
	p      pin
	Staged *blob.Spooled
}

// Held is the blob of the assembled session of the scope with the digests the session computed: a session completing is assembled
// first; one open or done is unknown. The caller commits Staged, calls End in the commit transaction, Done after it committed and Close
// whatever its outcome.
func (s *Service) Held(ctx context.Context, id uuid.UUID, sc Scope) (*HeldBlob, error) {
	r, err := s.lookup(ctx, id, sc)
	if err != nil {
		return nil, err
	}
	if r.State != StateCompleting && r.State != StateAssembled {
		return nil, unknown()
	}
	p, err := s.pinned(ctx, r)
	if err != nil {
		return nil, err
	}
	key, r, err := s.assemble(ctx, p, r)
	if err == nil {
		var h *hashes
		if h, err = restoreHashes(r.HashState); err != nil {
			err = errs.E(errs.Internal, errs.CodeInternal, "The upload session has no valid hash state.", errs.WithCause(err))
		} else if d := h.digests(); d.Size != r.Received || !bytes.Equal(d.SHA256[:], r.Digest) {
			err = errs.E(errs.Internal, errs.CodeInternal, "The hash state of the upload session differs from its record.")
		} else {
			var staged *blob.Spooled
			if staged, err = s.staged(ctx, p, r, d, key); err == nil {
				return &HeldBlob{s: s, r: r, p: p, Staged: staged}, nil
			}
		}
	}
	p.close()
	if errors.Is(err, errDone) {
		return nil, unknown()
	}
	return nil, err
}

// ID is the session's id.
func (h *HeldBlob) ID() uuid.UUID { return h.r.ID }

// End ends the session in tx, the transaction of the commit that links its blob (R-STOR-011 finalize step 4), recording itemID; a
// session aborted meanwhile is unknown, and the commit rolls back.
func (h *HeldBlob) End(ctx context.Context, tx meta.Tx, itemID int64) error {
	if err := h.s.rows.markDone(ctx, tx, h.r.ID, itemID); err != nil {
		if errors.Is(err, errAborted) {
			return unknown()
		}
		return err
	}
	return nil
}

// Done follows the commit that ended the session: the session counts as completed, and its staging objects are removed (the collection
// run removes what a failure leaves).
func (h *HeldBlob) Done(ctx context.Context) {
	h.s.metrics.UploadSession(blob.SessionCompleted, 1)
	if h.s.cleanup(ctx, h.r) {
		mctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		if err := h.s.rows.markCleaned(mctx, h.r.ID); err != nil {
			h.s.log.Warn("could not mark an upload session cleaned", "session", h.r.ID, "error", err)
		}
	}
}

// Close closes the staged blob and destroys the session's data key.
func (h *HeldBlob) Close() {
	_ = h.Staged.Close()
	h.p.close()
}

// Read opens the blob of the assembled session of the scope for reading (ADR-541): a session held for a later request that reads its
// bytes back, not one a commit takes (a Hugging Face xorb, read by the shard that names it, formats/huggingface.md R-HF-031). A session
// completing is assembled first; one open or done is unknown. The bytes come from the staging object: as stored on a plain connection,
// authenticated under the session's data key on an encrypted one, from its tails where it never filled a part. The session's hash state
// is checked against its record first; the caller checks what it reads (a xorb by its reader) and closes it.
func (s *Service) Read(ctx context.Context, id uuid.UUID, sc Scope) (io.ReadCloser, error) {
	r, err := s.lookup(ctx, id, sc)
	if err != nil {
		return nil, err
	}
	if r.State != StateCompleting && r.State != StateAssembled {
		return nil, unknown()
	}
	p, err := s.pinned(ctx, r)
	if err != nil {
		return nil, err
	}
	body, err := s.read(ctx, p, r)
	if err != nil {
		p.close()
		if errors.Is(err, errDone) {
			return nil, unknown()
		}
		return nil, err
	}
	return &heldReader{Reader: body, close: func() { _ = body.Close(); p.close() }}, nil
}

// read opens the staging object of an assembled session, or joins its tails.
func (s *Service) read(ctx context.Context, p pin, r row) (io.ReadCloser, error) {
	key, r, err := s.assemble(ctx, p, r)
	if err != nil {
		return nil, err
	}
	h, err := restoreHashes(r.HashState)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The upload session has no valid hash state.", errs.WithCause(err))
	}
	d := h.digests()
	if d.Size != r.Received || !bytes.Equal(d.SHA256[:], r.Digest) {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The hash state of the upload session differs from its record.")
	}
	if key == "" { // a sealed blob of less than one part: its tails, decrypted into the spool
		joined, err := s.tailsOnly(ctx, p, r, d)
		if err != nil {
			return nil, err
		}
		return readCloser{Reader: joined.Reader(), Closer: joined}, nil
	}
	body, _, err := p.conn.Objects().Get(ctx, key, nil)
	if err != nil {
		return nil, err
	}
	if p.crypt == nil {
		return body, nil
	}
	plain, err := blobcrypt.NewReader(body, blobcrypt.DataKey{Key: p.crypt.key, Digest: d.SHA256, Size: d.Size}, true)
	if err != nil {
		_ = body.Close()
		return nil, err
	}
	return readCloser{Reader: plain, Closer: body}, nil
}

// heldReader is the reader of Read: closing it closes the body and destroys the session's data key.
type heldReader struct {
	io.Reader
	close func()
}

func (h *heldReader) Close() error {
	h.close()
	return nil
}

type readCloser struct {
	io.Reader
	io.Closer
}
