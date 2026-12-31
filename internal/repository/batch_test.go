package repository

import (
	"errors"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

func TestR_REPO_014_BatchRules(t *testing.T) {
	t.Run("R-REPO-014 repositories.batch_limit bounds a batch, and a batch names at least one entry", func(t *testing.T) {
		s := &Service{batchLimit: 2}
		if err := s.CheckBatchSize("keys", 2); err != nil {
			t.Fatal(err)
		}
		if e, _ := errs.As(s.CheckBatchSize("keys", 3)); e == nil || e.Status() != 400 || e.Code != errs.CodeBatchTooLarge {
			t.Fatalf("three of two: %v", e)
		}
		if e, _ := errs.As(s.CheckBatchSize("keys", 0)); e == nil || e.Status() != 422 || e.Fields[0].Pointer != "/keys" {
			t.Fatalf("none: %v", e)
		}
	})

	t.Run("R-REPO-014 the creates of a batch take the virtual repositories last, each group in request order", func(t *testing.T) {
		docs := []Document{{Class: Virtual}, {Class: Local}, {Class: Virtual}, {Class: Remote}}
		if got := createOrder(docs); !slices.Equal(got, []int{1, 3, 0, 2}) {
			t.Fatalf("order %v", got)
		}
	})

	t.Run("R-REPO-014 R-API-023 the refusal of a batch has the first refused entry's status and points into every refused entry", func(t *testing.T) {
		f := batchFailure{member: "repositories", total: 3, verb: "created"}
		invalid := errs.E(errs.Invalid, errs.CodeValidation, "invalid", errs.WithFields(errs.InvalidValue("/format", errs.ReasonUnknown, "unknown")))
		taken := errs.E(errs.Conflict, errs.CodeAlreadyExists, "the key is taken")
		for i, err := range []error{nil, taken, invalid} {
			if err := f.add(i, err); err != nil {
				t.Fatal(err)
			}
		}
		e, _ := errs.As(f.err())
		if e == nil || e.Status() != 409 || e.Code != errs.CodeAlreadyExists {
			t.Fatalf("answer %v", e)
		}
		got := []string{e.Fields[0].Pointer, e.Fields[1].Pointer}
		if !slices.Equal(got, []string{"/repositories/1", "/repositories/2/format"}) || e.Fields[0].Rule() != errs.CodeAlreadyExists {
			t.Fatalf("fields %+v", e.Fields)
		}
		if !f.failed(2) || f.failed(0) {
			t.Fatal("failed() does not follow the refusals")
		}
	})

	t.Run("R-REPO-014 a malformed first entry keeps the batch's 400; a refusal without entries is no refusal", func(t *testing.T) {
		f := batchFailure{member: "updates", total: 1, verb: "changed"}
		_ = f.add(0, errs.E(errs.Invalid, errs.CodeInvalid, "malformed", errs.WithBadRequest(), errs.WithFields(errs.FieldError{Pointer: "/patch/x"})))
		if e, _ := errs.As(f.err()); e == nil || e.Status() != 400 || e.Fields[0].Pointer != "/updates/0/patch/x" {
			t.Fatalf("answer %v", e)
		}
		if (&batchFailure{}).err() != nil {
			t.Fatal("a batch without a refusal fails")
		}
	})

	t.Run("R-REPO-048 a shadowing refusal and an error that is no entry's refusal end the batch at once", func(t *testing.T) {
		f := batchFailure{member: "repositories", total: 2, verb: "created"}
		shadow := errs.E(errs.Conflict, errs.CodeShadowingUnconfirmed, "confirm", errs.WithExtension("confirmation", "abc"))
		e, _ := errs.As(f.add(1, shadow))
		if e == nil || e.Extensions["confirmation"] != "abc" || e.Fields[0].Pointer != "/repositories/1" {
			t.Fatalf("shadowing: %v", e)
		}
		internal := errors.New("database gone")
		for _, err := range []error{internal, errs.E(errs.Unauthenticated, errs.CodeReauthenticationRequired, "sign in again")} {
			if got := f.add(0, err); !errors.Is(got, err) {
				t.Fatalf("%v came back as %v", err, got)
			}
		}
		if f.err() != nil {
			t.Fatal("an error that ends the batch was counted as an entry's refusal")
		}
	})

	t.Run("R-REPO-048 a batch with a refused entry asks no remote member and does not run again", func(t *testing.T) {
		for _, ask := range []error{&shadowAsk{}, shadowSerial{}} {
			f := batchFailure{member: "updates", total: 3, verb: "changed"}
			if got := f.add(0, ask); !errors.Is(got, ask) {
				t.Fatalf("no entry refused: %v, want %v itself", got, ask)
			}
			if err := f.add(1, errs.E(errs.Conflict, errs.CodeAlreadyExists, "the key is taken")); err != nil {
				t.Fatal(err)
			}
			e, _ := errs.As(f.add(2, ask))
			if e == nil || e.Code != errs.CodeAlreadyExists || len(e.Fields) != 1 || e.Fields[0].Pointer != "/updates/1" {
				t.Fatalf("an entry refused before %v: %v, want its refusal", ask, e)
			}
		}
	})
}
