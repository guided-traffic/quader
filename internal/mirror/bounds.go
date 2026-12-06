package mirror

import (
	"context"
	"sync"

	"github.com/guided-traffic/quader/internal/repository"
)

// The bounds of a mirror's additions (R-REPO-052): the bound that stopped a pass is the status's bound.reached and the data of
// mirror.bound_reached.
const (
	// BoundBytes is the bound of the repository's logical bytes, maxBytes.
	BoundBytes = "bytes"
	// BoundQuota is a storage quota: the project's (a remote repository takes none of its own, storage.md R-STOR-029).
	BoundQuota = "quota"
	// BoundCapacity is the installation's capacity guard at its warning level (R-STOR-029).
	BoundCapacity = "capacity"
)

// StorageBounds decides the storage bounds beyond the mirror's own maxBytes (storage.md R-STOR-029): the repository's project at its
// quota, or the installation at its capacity guard's warning level, for an artifact of the announced size (0: unknown). kind is ""
// when the artifact may be fetched, else BoundQuota or BoundCapacity with the bytes held and the bound's bytes. The composition root
// implements it over internal/quota; nil bounds nothing beyond maxBytes.
type StorageBounds interface {
	Bound(ctx context.Context, repo repository.Repository, size int64) (kind string, used, limit int64, err error)
}

// byteBound decides whether the pass may fetch one more artifact (R-REPO-052). Its first base is the repository's logical bytes as
// the store reads them in one snapshot: the folded counter plus the deltas the fold has not taken yet. A stored artifact is in
// exactly one of the two, whenever the fold runs, so the pass keeps no tally of its own (Q-REPO-159); what clients filled
// counts as well. Then the storage bounds: the project's quota and the capacity guard.
type byteBound struct {
	store   Store
	repoID  int64
	storage StorageBounds

	mu   sync.Mutex
	max  int64 // maxBytes; 0 for none
	repo repository.Repository
}

func newByteBound(s Store, repoID int64, maxBytes int64, storage StorageBounds, repo repository.Repository) *byteBound {
	return &byteBound{store: s, repoID: repoID, max: maxBytes, storage: storage, repo: repo}
}

// set changes the bound's maxBytes and the repository the storage bounds read: the settings may change while a pass runs.
func (b *byteBound) set(maxBytes int64, repo repository.Repository) {
	b.mu.Lock()
	b.max, b.repo = maxBytes, repo
	b.mu.Unlock()
}

// used returns the repository's logical bytes.
func (b *byteBound) used(ctx context.Context) (int64, error) {
	return b.store.UsedBytes(ctx, b.repoID)
}

// verdict is what one check found: the bound that holds ("" for none), the bytes held and the bound's bytes. For maxBytes the bytes
// are the repository's; for a quota the project's; for the capacity the installation's.
type verdict struct {
	kind        string
	used, limit int64
}

// admits checks an artifact of the announced size (0: unknown): it may not be fetched when it would cross a bound, or when a bound
// is reached already. An artifact without an announced size is fetched and counted afterwards. maxBytes is asked first, then the
// storage bounds. repoUsed is the repository's logical bytes, which the status shows.
func (b *byteBound) admits(ctx context.Context, size int64) (v verdict, repoUsed int64, err error) {
	b.mu.Lock()
	max, repo := b.max, b.repo
	b.mu.Unlock()
	if max > 0 { // without a maxBytes the repository's own figure decides nothing, and is not read
		if repoUsed, err = b.used(ctx); err != nil {
			return verdict{}, 0, err
		}
		if repoUsed >= max || (size > 0 && repoUsed+size > max) {
			return verdict{kind: BoundBytes, used: repoUsed, limit: max}, repoUsed, nil
		}
	}
	if b.storage == nil {
		return verdict{}, repoUsed, nil
	}
	kind, used, limit, err := b.storage.Bound(ctx, repo, size)
	if err != nil || kind == "" {
		return verdict{}, repoUsed, err
	}
	return verdict{kind: kind, used: used, limit: limit}, repoUsed, nil
}
