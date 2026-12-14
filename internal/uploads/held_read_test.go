package uploads

import (
	"bytes"
	"context"
	"crypto/sha256"
	"io"
	"testing"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
)

// heldAndRead holds a blob of data under the fixture's scope through s, assembles it in parts of the fixture's size, finds it by its
// binding alone and reads it back.
func heldAndRead(t *testing.T, f *fixture, s *Service, data []byte, part int) {
	t.Helper()
	ctx := context.Background()
	sum := sha256.Sum256(data)
	sess, _, err := s.Hold(ctx, 3, f.sc, sum, int64(len(data)), 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Read(ctx, sess.ID, f.sc); errs.KindOf(err) != errs.NotFound {
		t.Fatalf("Read of an open session: %v, want not found", err)
	}
	off := 0
	for ; off+part < len(data); off += part {
		if _, err := f.append(s, sess.ID, int64(off), data[off:off+part]); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Assemble(ctx, sess.ID, f.sc, int64(off), sum, bytes.NewReader(data[off:]), 0, 0); err != nil {
		t.Fatal(err)
	}
	found, ok, err := s.FindBound(ctx, f.sc)
	if err != nil || !ok || found.ID != sess.ID || found.State != StateAssembled {
		t.Fatalf("FindBound: %+v, %v, %v", found, ok, err)
	}
	rc, err := s.Read(ctx, sess.ID, f.sc)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(rc)
	_ = rc.Close()
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("Read: %d bytes, %v", len(got), err)
	}
}

// TestR_STOR_011_AGroupedSessionIsFoundByItsBindingAndReadBack (ADR-541, formats/huggingface.md R-HF-030): a session held under a grouped
// binding is found by its binding alone, whatever SHA-256 it declared, and not by another principal; its blob reads back as often as
// asked while the session lives, not while it is open; an abort ends it. On a plain connection, and on an encrypted one both as a blob of
// one part and as one that never filled a part (its tails). GroupOf names the group. Unit tier, milliseconds; blobs of 40 bytes to 96 KiB.
func TestR_STOR_011_AGroupedSessionIsFoundByItsBindingAndReadBack(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.sc.Binding = "acme/tiny" + Unit + "upload" + Unit + "xorb"
	if g := GroupOf(f.sc.Binding); g != "acme/tiny"+Unit+"upload" || GroupOf("acme/tiny") != "" {
		t.Fatalf("GroupOf: %q", g)
	}
	s := f.replica()
	data := random(40)
	heldAndRead(t, f, s, data, int(testPart))
	other := f.sc
	other.Principal = uuid.NewString()
	if _, ok, err := s.FindBound(ctx, other); err != nil || ok {
		t.Errorf("FindBound of another principal: %v, %v", ok, err)
	}
	found, _, _ := s.FindBound(ctx, f.sc)
	rc, err := f.replica().Read(ctx, found.ID, f.sc)
	if err != nil {
		t.Fatalf("a second Read on another replica: %v", err)
	}
	_ = rc.Close()
	if err := s.Abort(ctx, found.ID, f.sc); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.FindBound(ctx, f.sc); err != nil || ok {
		t.Errorf("FindBound after the abort: %v, %v", ok, err)
	}
	if _, err := s.Read(ctx, found.ID, f.sc); errs.KindOf(err) != errs.NotFound {
		t.Errorf("Read after the abort: %v, want not found", err)
	}

	x := newSealedSessions(t, blob.Capabilities{})
	x.sc.Binding = f.sc.Binding
	heldAndRead(t, x.fixture, x.service(), random(96<<10), 32<<10)
	x.sc.Binding += "-small"
	heldAndRead(t, x.fixture, x.service(), random(1000), 1000)
}
