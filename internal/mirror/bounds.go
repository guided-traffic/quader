package mirror

import (
	"context"
	"sync"
)

// BoundBytes is the bound of the repository's logical bytes, maxBytes (R-REPO-052). The quota and the capacity guard are not
// built (H-506).
const BoundBytes = "bytes"

// byteBound decides whether the pass may fetch one more artifact (R-REPO-052). Its base is the repository's logical bytes as
// the store reads them in one snapshot: the folded counter plus the deltas the fold has not taken yet. A stored artifact is in
// exactly one of the two, whenever the fold runs, so the pass keeps no tally of its own (Q-REPO-159); what clients filled
// counts as well.
type byteBound struct {
	store  Store
	repoID int64

	mu  sync.Mutex
	max int64
}

func newByteBound(s Store, repoID int64, maxBytes int64) *byteBound {
	return &byteBound{store: s, repoID: repoID, max: maxBytes}
}

// setMax changes the bound: the settings may change while a pass runs.
func (b *byteBound) setMax(n int64) {
	b.mu.Lock()
	b.max = n
	b.mu.Unlock()
}

// limit returns the bound.
func (b *byteBound) limit() int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.max
}

// used returns the repository's logical bytes.
func (b *byteBound) used(ctx context.Context) (int64, error) {
	return b.store.UsedBytes(ctx, b.repoID)
}

// admits reports whether an artifact of the announced size (0: unknown) may be fetched: not when it would cross the bound,
// and not when the bound is reached already. An artifact without an announced size is fetched and counted afterwards.
func (b *byteBound) admits(ctx context.Context, size int64) (ok bool, used int64, err error) {
	used, err = b.used(ctx)
	if err != nil {
		return false, 0, err
	}
	max := b.limit()
	if used >= max || (size > 0 && used+size > max) {
		return false, used, nil
	}
	return true, used, nil
}
