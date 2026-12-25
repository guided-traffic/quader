package uploads

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/errs"
)

// Q-STOR-1420: the live sessions of a principal are bounded in number across every repository, the members of a group included, which the
// cap of max_open_sessions counts once: the start at the bound answers 429 with Retry-After, a chunk of a held session, another principal
// and a start once a session ended pass. The bound is 16,384 and follows a larger max_staged_bytes. Unit, milliseconds, four bytes; the
// bound is lowered to 3 here.
func TestR_STOR_011_TheSessionsOfAPrincipalAreBoundedAcrossRepositories(t *testing.T) {
	f := newFixture(t)
	s := f.replica()
	if s.maxSessions != 16_384 || principalSessions(1<<40) != 65_536 {
		t.Fatalf("the bound: %d, at 1 TiB of staged bytes %d", s.maxSessions, principalSessions(1<<40))
	}
	s.maxSessions = 3
	ctx := context.Background()
	member := func(name string) Scope {
		sc := f.sc
		sc.Binding = "acme/tiny" + Unit + "g1" + Unit + name
		return sc
	}
	hold := func(name string) (Session, error) {
		sess, _, err := s.Hold(ctx, 3, member(name), sha256.Sum256([]byte(name)), 2, 0)
		return sess, err
	}
	first, err := hold("x1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := hold("x2"); err != nil {
		t.Fatal(err)
	}
	other := f.sc
	other.Addressed = 8
	plain, err := s.Start(ctx, 4, other, 0, 0)
	if err != nil {
		t.Fatal(err)
	}

	_, err = hold("x3")
	var e *errs.Error
	if !errors.As(err, &e) || e.Kind != errs.RateLimited || e.Code != errs.CodeRateLimited || e.RetryAfter <= 0 || !strings.Contains(e.Detail, "3 uploads open across every repository") {
		t.Fatalf("a member that joins its group at the bound: %v", err)
	}
	if _, err := s.Append(ctx, plain.ID, other, -1, bytes.NewReader([]byte("data")), 0, 0); err != nil {
		t.Fatalf("a chunk of a held session at the bound: %v", err)
	}
	if again, err := hold("x1"); err != nil || again.ID != first.ID {
		t.Fatalf("the session a blob has already, at the bound: %v %v", again.ID, err)
	}
	stranger := Scope{Addressed: f.sc.Addressed, Binding: f.sc.Binding, Principal: uuid.NewString()}
	if _, err := s.Start(ctx, 3, stranger, 0, 0); err != nil {
		t.Fatalf("another principal: %v", err)
	}
	if err := s.Abort(ctx, first.ID, member("x1")); err != nil {
		t.Fatal(err)
	}
	if _, err := hold("x3"); err != nil {
		t.Fatalf("a start once a session ended: %v", err)
	}
}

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
