package uploads

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/errs"
)

// The bytes a principal stages in its open sessions are bounded across every repository (H-590): at or above
// storage.uploads.max_staged_bytes a start and a chunk answer 429 upload_staging_limit, another principal is not affected, and a
// finalize, which frees the staged bytes, is never refused.
func TestR_STOR_011_TheBytesAPrincipalStagesAreBoundedAcrossRepositories(t *testing.T) {
	f := newFixture(t)
	f.cfg.Uploads.MaxStagedBytes = 40
	s := f.replica()
	ctx := context.Background()
	data := random(25)

	one, err := s.Start(ctx, 3, f.sc, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.append(s, one.ID, -1, data[:20]); err != nil {
		t.Fatal(err)
	}
	other := f.sc
	other.Addressed = 8 // a session of the same principal on another repository
	two, err := s.Start(ctx, 4, other, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Append(ctx, two.ID, other, -1, bytes.NewReader(data[:20]), 0, 0); err != nil {
		t.Fatal(err)
	}

	refused := func(what string, err error) {
		t.Helper()
		var e *errs.Error
		if !errors.As(err, &e) || e.Kind != errs.RateLimited || e.Code != errs.CodeUploadStagingLimit || e.RetryAfter <= 0 {
			t.Fatalf("%s at the bound: %v", what, err)
		}
		if e.Extensions["stagedBytes"] != int64(40) || e.Extensions["limitBytes"] != int64(40) {
			t.Fatalf("%s: the members %v", what, e.Extensions)
		}
	}
	_, err = s.Start(ctx, 3, f.sc, 0, 0)
	refused("a start", err)
	_, err = f.append(s, one.ID, -1, data[20:])
	refused("a chunk", err)

	stranger := Scope{Addressed: f.sc.Addressed, Binding: f.sc.Binding, Principal: uuid.NewString()}
	if _, err := s.Start(ctx, 3, stranger, 0, 0); err != nil {
		t.Fatalf("another principal: %v", err)
	}

	if _, err := s.Finalize(ctx, one.ID, f.sc, -1, sha256.Sum256(data[:20]), nil, 0, 0, f.commit); err != nil {
		t.Fatalf("a finalize at the bound: %v", err)
	}
	if _, err := s.Start(ctx, 3, f.sc, 0, 0); err != nil {
		t.Fatalf("a start once a session ended: %v", err)
	}
}
