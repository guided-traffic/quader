package repository

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/meta"
)

type plainHook struct{}

func (plainHook) OnUpdated(context.Context, meta.Tx, Caller, Repository, Repository) error {
	return nil
}
func (plainHook) OnDelete(context.Context, meta.Tx, Caller, Repository) error { return nil }

type markingHook struct {
	plainHook
	marked *[]string
}

func (h markingHook) OnMarkedDeleting(_ context.Context, _ meta.Tx, _ Caller, r Repository) error {
	*h.marked = append(*h.marked, r.ID)
	return nil
}

// TestR_AUTH_046_TheMarkHookRunsForTheHooksThatHaveOne: MultiHooks hands the mark of a deletion to every hook that implements
// MarkHooks and skips the others, so the identity area revokes the repository accounts' tokens at the mark (R-AUTH-046).
func TestR_AUTH_046_TheMarkHookRunsForTheHooksThatHaveOne(t *testing.T) {
	var marked []string
	h := MultiHooks(plainHook{}, markingHook{marked: &marked}, plainHook{})
	mh, ok := h.(MarkHooks)
	if !ok {
		t.Fatal("MultiHooks does not pass the mark on")
	}
	if err := mh.OnMarkedDeleting(context.Background(), nil, Caller{}, Repository{ID: "42"}); err != nil {
		t.Fatal(err)
	}
	if len(marked) != 1 || marked[0] != "42" {
		t.Fatalf("marked = %v", marked)
	}
}
