package uploads

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// unread fails a test that reads the body of a request refused before its body.
type unread struct{ t *testing.T }

func (u unread) Read([]byte) (int, error) {
	u.t.Error("the body of a refused request was read")
	return 0, errors.New("read")
}

// TestR_STOR_117_ASessionIsBoundedByUploadsMaxSize: a session is bounded by storage.uploads.max_size, not by storage.upload.max_size,
// and a request whose declared length is above the bound is refused before its body is read.
func TestR_STOR_117_ASessionIsBoundedByUploadsMaxSize(t *testing.T) {
	f := newFixture(t)
	f.cfg.Upload.MaxSize = 1 << 10
	f.cfg.Uploads.MaxSize = 64 << 10
	s := f.replica()
	ctx := context.Background()

	sess, err := s.Start(ctx, 3, f.sc, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	data := random(8 << 10)
	if _, err := s.Append(ctx, sess.ID, f.sc, 0, bytes.NewReader(data[:4<<10]), 4<<10, 0); err != nil {
		t.Fatalf("a chunk above upload.max_size: %v", err)
	}
	if _, err := s.Finalize(ctx, sess.ID, f.sc, 4<<10, sha256.Sum256(data), bytes.NewReader(data[4<<10:]), 4<<10, 0, f.commit); err != nil {
		t.Fatalf("the closing chunk: %v", err)
	}
	if !f.stored(data) {
		t.Fatal("the stored blob is not the file")
	}

	big, err := s.Start(ctx, 3, f.sc, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Finalize(ctx, big.ID, f.sc, 0, [32]byte{}, unread{t}, 128<<10, 0, f.commit)
	var e *errs.Error
	if !errors.As(err, &e) || e.Kind != errs.TooLarge || e.Code != errs.CodeUploadTooLarge {
		t.Fatalf("a closing request declaring 128 KiB: %v", err)
	}
	if _, err := s.Get(ctx, big.ID, f.sc); errKind(err) != errs.NotFound {
		t.Fatalf("the refused session is not aborted: %v", err)
	}
	f.nothingStaged()
}

// tooLargeNaming fails the test unless err is the 413 of a session's bound whose message names says.
func tooLargeNaming(t *testing.T, what string, err error, says string) {
	t.Helper()
	var e *errs.Error
	if !errors.As(err, &e) || e.Kind != errs.TooLarge || e.Code != errs.CodeUploadTooLarge || !strings.Contains(e.Detail, says) {
		t.Fatalf("%s: %v, want 413 %s naming %q", what, err, errs.CodeUploadTooLarge, says)
	}
}

// sessions is the number of session rows.
func (f *fixture) sessions() int {
	f.rows.mu.Lock()
	defer f.rows.mu.Unlock()
	return len(f.rows.sessions)
}

// TestR_STOR_117_ADeclaredLengthIsReadAtTheStart: a start whose declared length is above the session's bound is refused with the 413
// that names the key raising the bound, before a session exists; one below it is admitted, and its session takes no byte beyond the
// declaration, whatever the bound would allow.
func TestR_STOR_117_ADeclaredLengthIsReadAtTheStart(t *testing.T) {
	f := newFixture(t)
	f.cfg.Uploads.MaxSize = 1 << 10
	s := f.replica()
	ctx := context.Background()

	_, err := s.Start(ctx, 3, f.sc, 1<<10+1, 0)
	tooLargeNaming(t, "a start declaring 1 KiB and a byte", err, "storage.uploads.max_size")
	_, err = s.Start(ctx, 3, f.sc, 512, 256)
	tooLargeNaming(t, "a start declaring more than the repository's limit", err, "storage.maxUploadSize")
	if n := f.sessions(); n != 0 {
		t.Fatalf("a refused start left %d sessions", n)
	}

	data := random(64)
	sess, err := s.Start(ctx, 3, f.sc, int64(len(data)), 0)
	if err != nil {
		t.Fatalf("a start declaring 64 bytes: %v", err)
	}
	if _, err := s.Append(ctx, sess.ID, f.sc, 0, bytes.NewReader(data[:40]), 40, 0); err != nil {
		t.Fatalf("a chunk within the declaration: %v", err)
	}
	if _, err := s.Finalize(ctx, sess.ID, f.sc, 40, sha256.Sum256(data), bytes.NewReader(data[40:]), -1, 0, f.commit); err != nil {
		t.Fatalf("the closing chunk: %v", err)
	}
	if !f.stored(data) {
		t.Fatal("the stored blob is not the file")
	}

	short, err := s.Start(ctx, 3, f.sc, 40, 0)
	if err != nil {
		t.Fatal(err)
	}
	// The chunk declares no length of its own: the byte past the start's declaration ends it.
	_, err = s.Append(ctx, short.ID, f.sc, 0, bytes.NewReader(random(48)), -1, 0)
	tooLargeNaming(t, "a body longer than its start declared", err, "declared, 40 bytes")
	if _, err := s.Get(ctx, short.ID, f.sc); errKind(err) != errs.NotFound {
		t.Fatalf("the session is not aborted: %v", err)
	}
	f.nothingStaged()
}
