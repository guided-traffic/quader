package v1

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/meta"
)

type holdKey struct{}

// holdStore is a database that notes its transactions and runs fn with none.
type holdStore struct {
	Store
	got *[]string
}

func (s holdStore) InTx(ctx context.Context, fn func(meta.Tx) error) error {
	*s.got = append(*s.got, "begin")
	defer func() { *s.got = append(*s.got, "end") }()
	return fn(nil)
}

// notedAnswer notes when the answer is written.
type notedAnswer struct {
	*httptest.ResponseRecorder
	got *[]string
}

func (n notedAnswer) WriteHeader(status int) {
	*n.got = append(*n.got, "answer")
	n.ResponseRecorder.WriteHeader(status)
}

// TestR_API_014_AnOperationWaitsBeforeItsTransaction: what an operation waits for is taken before its transaction opens, reaches Run on its
// context and is given back before the answer is written, so neither a waiter holds a connection nor a slow reader the place
// (Q-REPO-234540). A wait that fails opens no transaction.
func TestR_API_014_AnOperationWaitsBeforeItsTransaction(t *testing.T) {
	var got []string
	over := errors.New("the request is over")
	op := IdempotentOp{
		Hold: func(ctx context.Context) (context.Context, func(), error) {
			got = append(got, "wait")
			return context.WithValue(ctx, holdKey{}, "held"), func() { got = append(got, "give") }, nil
		},
		Run: func(ctx context.Context, _ meta.Tx) (Outcome, error) {
			held, _ := ctx.Value(holdKey{}).(string)
			got = append(got, "run "+held)
			return Outcome{Status: http.StatusNoContent}, nil
		},
	}
	do := func(op IdempotentOp) error {
		got = nil
		w := notedAnswer{httptest.NewRecorder(), &got}
		return NewIdempotency(holdStore{got: &got}, time.Hour).Do(w, httptest.NewRequest(http.MethodPost, "/", http.NoBody), nil, op)
	}
	if err, want := do(op), []string{"wait", "begin", "run held", "end", "give", "answer"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("%v, %q, want %q", err, got, want)
	}
	op.Hold = func(ctx context.Context) (context.Context, func(), error) { return ctx, func() {}, over }
	if err := do(op); !errors.Is(err, over) || len(got) != 0 {
		t.Errorf("a wait that fails = %v, %q, want its error and no transaction", err, got)
	}
}
