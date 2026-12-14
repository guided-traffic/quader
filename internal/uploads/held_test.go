package uploads

import (
	"bytes"
	"context"
	"crypto/sha256"
	"testing"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_STOR_011_AHeldSessionIsFoundByItsDigestAndEndedByAnotherCommit is the session held for a later commit (formats/huggingface.md
// R-HF-028): a session started for a declared SHA-256 is the one live session of its scope and digest, which a second start on another
// replica returns and another principal or digest does not find; it takes its parts, Assemble refuses bytes of another digest and keeps
// the session open, assembles it with the right one, and Held hands the blob to a commit of another request, which ends the session in
// its transaction; the objects staged are removed and the session is found no more. FindMany finds the session among digests of none,
// and not for another principal. Admit refuses a declared length above the bound
// before any session exists. Unit tier, milliseconds; a blob of 40 bytes in parts of 16.
func TestR_STOR_011_AHeldSessionIsFoundByItsDigestAndEndedByAnotherCommit(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	s := f.replica()
	data := random(40)
	sum := sha256.Sum256(data)
	if part, err := s.Admit(40, 0); err != nil || part != testPart {
		t.Fatalf("Admit(40) = %d, %v", part, err)
	}
	if _, err := s.Admit(41, 40); errs.KindOf(err) != errs.TooLarge {
		t.Fatalf("Admit above the bound: %v, want too large", err)
	}

	sess, started, err := s.Hold(ctx, 3, f.sc, sum, 40, 0)
	if err != nil || !started {
		t.Fatalf("Hold = %+v, %v, %v", sess, started, err)
	}
	again, started, err := f.replica().Hold(ctx, 3, f.sc, sum, 40, 0)
	if err != nil || started || again.ID != sess.ID {
		t.Fatalf("a second Hold of the digest: %+v, started %v, %v; want the first session", again, started, err)
	}
	other := f.sc
	other.Principal = uuid.NewString()
	for name, c := range map[string]struct {
		sc  Scope
		sum [32]byte
	}{"another principal": {other, sum}, "another digest": {f.sc, sha256.Sum256([]byte("x"))}} {
		if _, found, err := s.Find(ctx, c.sc, c.sum); err != nil || found {
			t.Errorf("Find with %s: found %v, %v", name, found, err)
		}
	}

	if _, err := f.append(s, sess.ID, 0, data[:16]); err != nil {
		t.Fatal(err)
	}
	if _, err := f.append(s, sess.ID, 16, data[16:32]); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Assemble(ctx, sess.ID, f.sc, 32, sha256.Sum256([]byte("other")), bytes.NewReader(data[32:]), 0, 0); errKind(err) != errs.Invalid {
		t.Fatalf("Assemble with another digest: %v, want invalid", err)
	}
	if got := f.rows.state(sess.ID); got != StateOpen {
		t.Fatalf("after a refused digest: %s, want open", got)
	}
	got, err := s.Assemble(ctx, sess.ID, f.sc, 40, sum, bytes.NewReader(nil), 0, 0)
	if err != nil || got.State != StateAssembled || got.Received != 40 {
		t.Fatalf("Assemble = %+v, %v", got, err)
	}
	if found, ok, err := f.replica().Find(ctx, f.sc, sum); err != nil || !ok || found.State != StateAssembled {
		t.Fatalf("Find of the assembled session: %+v, %v, %v", found, ok, err)
	}
	unknown := sha256.Sum256([]byte("x"))
	if many, err := f.replica().FindMany(ctx, f.sc, [][32]byte{unknown, sum}); err != nil || len(many) != 1 || many[sum].ID != sess.ID ||
		many[sum].State != StateAssembled {
		t.Fatalf("FindMany of an unknown digest and the session's: %+v, %v", many, err)
	}
	if many, err := f.replica().FindMany(ctx, other, [][32]byte{sum}); err != nil || len(many) != 0 {
		t.Fatalf("FindMany of another principal: %+v, %v", many, err)
	}

	hb, err := f.replica().Held(ctx, sess.ID, f.sc)
	if err != nil {
		t.Fatal(err)
	}
	if hb.ID() != sess.ID || hb.Staged.Size != 40 || hb.Staged.SHA256 != sum {
		t.Fatalf("the held blob: %s, %d bytes", hb.ID(), hb.Staged.Size)
	}
	key := blob.Key(f.prefix, sum)
	if err := f.obj.Copy(ctx, hb.Staged.StagedKey(), key, hb.Staged.Size, nil); err != nil {
		t.Fatal(err)
	}
	if err := hb.End(ctx, nil, 42); err != nil {
		t.Fatal(err)
	}
	f.rows.commitTx()
	hb.Done(ctx)
	hb.Close()
	if st := f.rows.state(sess.ID); st != StateDone || !f.stored(data) {
		t.Fatalf("after the commit: %s, stored %v", st, f.stored(data))
	}
	f.nothingStaged()
	if _, found, err := s.Find(ctx, f.sc, sum); err != nil || found {
		t.Fatalf("Find after the commit: found %v, %v", found, err)
	}
	if _, err := s.Held(ctx, sess.ID, f.sc); errs.KindOf(err) != errs.NotFound {
		t.Fatalf("Held after the commit: %v, want not found", err)
	}
}
