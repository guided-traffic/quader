package repository

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/qname"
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

	t.Run("R-AUTHZ-029 the refusal of a batch is recorded for the entry its answer names", func(t *testing.T) {
		weak := func(key string) error {
			d := Document{Project: "web", Key: key}
			return errs.E(errs.Forbidden, errs.CodeMalwareWeakeningRefused, "weakened", d.refusedFor(permissionWriteConfig))
		}
		taken := errs.E(errs.Conflict, errs.CodeAlreadyExists, "the key is taken", errs.WithCause(errors.New("held")))
		for _, c := range []struct {
			name    string
			entries []error
			want    []audit.Changed
		}{
			{"the first of two", []error{nil, weak("b"), weak("c")}, []audit.Changed{audit.OfRepository(qname.Repo{Project: "web", Key: "b"})}},
			{"none behind another refusal", []error{taken, weak("b")}, nil},
		} {
			f := batchFailure{member: "updates", total: len(c.entries), verb: "changed"}
			for i, err := range c.entries {
				if err := f.add(i, err); err != nil {
					t.Fatal(err)
				}
			}
			var got []audit.Changed
			caller := Caller{Refused: func(_ context.Context, change audit.RefusedChange) { got = append(got, change.Of...) }}
			if caller.RecordRefused(t.Context(), f.err()); !slices.Equal(got, c.want) {
				t.Errorf("%s: recorded for %v, want %v", c.name, got, c.want)
			}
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

	t.Run("R-REPO-048 an error that is no entry's refusal ends the run at once, also behind a refused entry", func(t *testing.T) {
		f := batchFailure{member: "updates", total: 2, verb: "changed"}
		if err := f.add(0, errs.E(errs.Conflict, errs.CodeAlreadyExists, "the key is taken")); err != nil {
			t.Fatal(err)
		}
		// Under the lock that shadowSerial asks for, the next run evaluates the entries behind it as well.
		for _, err := range []error{errors.New("database gone"), errs.E(errs.Unauthenticated, errs.CodeReauthenticationRequired, "sign in again"), shadowSerial{}} {
			if got := f.add(1, err); !errors.Is(got, err) {
				t.Errorf("%v came back as %v", err, got)
			}
		}
		if f.failed(1) {
			t.Error("an error that ends the run was counted as an entry's refusal")
		}
	})
}

// TestR_REPO_014_TheEndOfABatchsRun: a run answers the refusals of its entries, else the questions of all of them in one asking, else the
// first change that is not confirmed, and only then stores the batch (R-REPO-048, Q-REPO-575). Microseconds, no data.
func TestR_REPO_014_TheEndOfABatchsRun(t *testing.T) {
	refused := errs.E(errs.Conflict, errs.CodeAlreadyExists, "the key is taken")
	unconfirmed := func(confirmation string) *errs.Error {
		return errs.E(errs.Conflict, errs.CodeShadowingUnconfirmed, "confirm", errs.WithExtension("confirmation", confirmation))
	}
	question := func(name string) shadowPart { return shadowPart{cands: []ShadowCandidate{{Name: name}}} }
	// An entry is refused, or its shadowing check leaves a question or a refusal of its own.
	type entry struct {
		refused      error
		asks         string
		confirmation string
	}
	for _, c := range []struct {
		name    string
		entries []entry
		want    string // the code and the entries the answer points into, or the names that are asked about
	}{
		{"no entry", nil, "stored"},
		{"entries that need nothing", []entry{{}, {}}, "stored"},
		{"a question before a refused entry", []entry{{asks: "acme-app"}, {refused: refused}}, "already_exists /updates/1"},
		{"a question behind a refused entry", []entry{{refused: refused}, {asks: "acme-app"}}, "already_exists /updates/0"},
		{"a missing confirmation before a refused entry", []entry{{confirmation: "a"}, {}, {refused: refused}}, "already_exists /updates/2"},
		{"everything at once", []entry{{confirmation: "a"}, {asks: "acme-app"}, {refused: refused}, {refused: refused}}, "already_exists /updates/2 /updates/3"},
		{"the questions of several entries", []entry{{asks: "acme-app"}, {}, {asks: "acme-db"}, {asks: "acme-tool"}}, "asks acme-app acme-db acme-tool"},
		{"a missing confirmation before a question", []entry{{confirmation: "a"}, {asks: "acme-app"}}, "asks acme-app"},
		{"two missing confirmations", []entry{{}, {confirmation: "a"}, {confirmation: "b"}}, "shadowing_unconfirmed /updates/1 a"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := batchFailure{member: "updates", total: len(c.entries), verb: "changed"}
			for i, en := range c.entries {
				batch := f.entry(Caller{}, i).batch
				if en.asks != "" {
					batch.hold(question(en.asks))
				}
				if en.confirmation != "" {
					batch.keep(unconfirmed(en.confirmation))
				}
				if err := f.add(i, en.refused); err != nil {
					t.Fatal(err)
				}
			}
			err, got := f.end(), "stored"
			var ask *shadowAsk
			if errors.As(err, &ask) {
				got = "asks"
				for _, cd := range ask.cands() {
					got += " " + cd.Name
				}
			} else if e, ok := errs.As(err); ok {
				got = e.Code
				for _, fe := range e.Fields {
					got += " " + fe.Pointer
				}
				if confirmation, ok := e.Extensions["confirmation"].(string); ok {
					got += " " + confirmation
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Errorf("%s, want %s", got, c.want)
			}
		})
	}
}

// emptyStore is a database in which nothing is stored: no transaction of it runs.
type emptyStore struct{ meta.Runner }

func (emptyStore) InTx(context.Context, func(meta.Tx) error) error { return nil }

// TestR_REPO_048_ARunOfABatchKeepsTheQuestionsOfOneAsking: the entries of a batch leave the questions of at most MaxShadowPairs pairs in a
// run. The runs that follow ask about what was left out, the last lists what is still open, and its refusal says that the batch has more
// names than a request asks about. Milliseconds, no data.
func TestR_REPO_048_ARunOfABatchKeepsTheQuestionsOfOneAsking(t *testing.T) {
	remotes := []Repository{{ID: "2", rid: 2, Version: 3}, {ID: "3", rid: 3, Version: 1}}
	entry := func(i, names int) []ShadowCandidate {
		out := make([]ShadowCandidate, names)
		for n := range out {
			out[n] = ShadowCandidate{Name: "acme-" + strconv.Itoa(i) + "-" + strconv.Itoa(n), Remotes: remotes}
		}
		return out
	}
	pairs := func(ask *shadowAsk) (n int) {
		for _, cd := range ask.cands() {
			n += len(cd.Remotes)
		}
		return n
	}
	const half = MaxShadowPairs / 4 // the names of half the bound: each is in front of two remote members
	for _, c := range []struct {
		name    string
		entries []int // how many names each entry has
		asked   []int // the pairs of each asking
		open    int   // the names without an answer in the last run
		cut     bool  // whether the last run knows why
	}{
		{"as many as one asking is about", []int{half, half}, []int{MaxShadowPairs}, 0, false},
		{"one name more", []int{half, half, 1}, []int{MaxShadowPairs, 2}, 0, false},
		{"more than two askings are about", []int{half, 2 * half, half, 3}, []int{MaxShadowPairs, MaxShadowPairs}, 3, true},
		{"one entry with more than two askings are about", []int{4*half + 1}, []int{MaxShadowPairs, MaxShadowPairs}, 1, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			var asked []int
			open, cut := 0, false
			s := &Service{run: emptyStore{}, cat: npmCatalog(), log: slog.New(slog.DiscardHandler)}
			err := s.WithShadowing(t.Context(), Caller{}, func(caller Caller) error {
				f := batchFailure{member: "updates", total: len(c.entries), verb: "changed"}
				open, cut = 0, caller.shadowCut
				for i, names := range c.entries {
					// What checkShadowing does with the candidates of the entry.
					left := unanswered(entry(i, names), caller.shadow)
					open += len(left)
					if len(left) > 0 && !caller.shadowLast {
						f.entry(caller, i).batch.hold(shadowPart{cands: left})
					}
				}
				err := f.end()
				var ask *shadowAsk
				if errors.As(err, &ask) {
					asked = append(asked, pairs(ask))
				}
				return err
			})
			if err != nil || !slices.Equal(asked, c.asked) || open != c.open || cut != c.cut {
				t.Errorf("%v: asked about %v pairs, %d names open at the end, cut %v; want %v, %d, %v", err, asked, open, cut, c.asked, c.open, c.cut)
			}
		})
	}
	const says = "The batch has more names to check than one request asks about"
	for _, cut := range []bool{true, false} {
		e := shadowingUnconfirmed(shadowScope{cut: cut}, nil, nil, []string{"acme-app"}, uncheckedWhy{}, "x")
		if strings.Contains(e.Detail, says) != cut {
			t.Errorf("cut %v: %s", cut, e.Detail)
		}
	}
}
