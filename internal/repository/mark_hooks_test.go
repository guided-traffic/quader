package repository

import (
	"context"
	"slices"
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

type removedHook struct {
	plainHook
	removed *[]string
}

func (h removedHook) OnRemoved(_ context.Context, _ meta.Tx, _ Caller, r Repository) error {
	*h.removed = append(*h.removed, r.ID)
	return nil
}

// TestR_AUTHZ_018_TheRemovedHookRunsForTheHooksThatHaveOne: MultiHooks hands the removal of a repository's row to every hook that
// implements RemovedHooks and skips the others, so package ownership clears the repository's domain (rule 8).
func TestR_AUTHZ_018_TheRemovedHookRunsForTheHooksThatHaveOne(t *testing.T) {
	var removed []string
	h := MultiHooks(plainHook{}, removedHook{removed: &removed}, plainHook{}, removedHook{removed: &removed})
	rh, ok := h.(RemovedHooks)
	if !ok {
		t.Fatal("MultiHooks does not pass the removal on")
	}
	if err := rh.OnRemoved(context.Background(), nil, Caller{}, Repository{ID: "42"}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(removed, []string{"42", "42"}) {
		t.Fatalf("removed = %v", removed)
	}
}
