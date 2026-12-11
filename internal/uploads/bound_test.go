package uploads

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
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

	sess, err := s.Start(ctx, 3, f.sc)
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

	big, err := s.Start(ctx, 3, f.sc)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Finalize(ctx, big.ID, f.sc, 0, [32]byte{}, unread{t}, 128<<10, 0, f.commit)
	var e *errs.Error
	if !errors.As(err, &e) || e.Kind != errs.TooLarge || e.Code != errs.CodeOCISizeInvalid {
		t.Fatalf("a closing request declaring 128 KiB: %v", err)
	}
	if _, err := s.Get(ctx, big.ID, f.sc); errKind(err) != errs.NotFound {
		t.Fatalf("the refused session is not aborted: %v", err)
	}
	f.nothingStaged()
}
