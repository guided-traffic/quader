package imagescan

import (
	"context"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
)

// lockInner is the hooks of the formats with a lock pass that notes what it is asked.
type lockInner struct {
	items.NoHooks
	got *[]string
}

func (h lockInner) LockPackages(_ context.Context, _ meta.Tx, repo items.RepoRef, paths []string) (func(context.Context) error, error) {
	*h.got = append(append(*h.got, repo.Format), paths...)
	return func(context.Context) error { *h.got = append(*h.got, "settled"); return nil }, nil
}

// TestR_STOR_019_TheLockPassReachesTheFormats: the wrapper hands the lock pass of an act of several packages to the hooks it wraps, with its
// settle, and answers nothing for hooks without one. Microseconds, no data.
func TestR_STOR_019_TheLockPassReachesTheFormats(t *testing.T) {
	var got []string
	repo := items.RepoRef{ID: 2, Format: "helm"}
	settle, err := items.LockPackagesOf(t.Context(), Hooks(lockInner{got: &got}, func(context.Context, meta.Tx) error { return nil }), nil, repo, []string{"a", "b"})
	if err != nil || settle == nil || settle(t.Context()) != nil {
		t.Fatalf("the wrapped hooks' answer: %v, a settle: %v", err, settle != nil)
	}
	if want := []string{"helm", "a", "b", "settled"}; !slices.Equal(got, want) {
		t.Errorf("the wrapped hooks were asked %q, want %q", got, want)
	}
	if settle, err := items.LockPackagesOf(t.Context(), Hooks(items.NoHooks{}, func(context.Context, meta.Tx) error { return nil }), nil, repo, []string{"a", "b"}); err != nil || settle != nil {
		t.Errorf("hooks without a lock pass: %v, a settle: %v", err, settle != nil)
	}
}
