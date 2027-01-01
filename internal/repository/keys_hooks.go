package repository

import (
	"context"
	"fmt"
	"sync"

	"github.com/guided-traffic/quader/internal/meta"
)

// KeysRemovedHook runs in the transaction of the replay that takes keys out of a remote's upstream keys again (R-REPO-061), and for Debian
// also of the update that took them out (R-DEB-020, Q-DEB-42): the format drops what those keys verified. Debian's data port clears
// verified_by of the releases and enqueues the remote's job that verifies them again from their stored bytes; Hex's stored documents go,
// as an update of its keys drops them (RemoteDeps.OnUpstreamChanged). keys names them as the entry does (upstreamKeySet.ids). An error
// rolls the transaction back.
type KeysRemovedHook func(ctx context.Context, tx meta.Tx, repo CreatedRepo, keys []string) error

var keysRemovedHooks = struct {
	mu sync.RWMutex
	by map[string]KeysRemovedHook
}{by: map[string]KeysRemovedHook{}}

// RegisterKeysRemovedHook registers the hook of a format, like [RegisterCreateHook]: a seam of the repository service that the
// composition root binds next to the format's data port. A format has at most one; a second panics.
func RegisterKeysRemovedHook(format string, fn KeysRemovedHook) {
	if fn == nil {
		panic(fmt.Sprintf("repository: nil keys-removed hook for format %q", format))
	}
	keysRemovedHooks.mu.Lock()
	defer keysRemovedHooks.mu.Unlock()
	if _, dup := keysRemovedHooks.by[format]; dup {
		panic(fmt.Sprintf("repository: a keys-removed hook is registered twice for format %q", format))
	}
	keysRemovedHooks.by[format] = fn
}

// runKeysRemovedHooks runs the hook of the repository's format; it does nothing without removed keys. Debian's releases carry the mark of
// the key that verified them, so its keys leave only where the hook is bound: a process that composes no data port fails the update.
func runKeysRemovedHooks(ctx context.Context, tx meta.Tx, repo CreatedRepo, keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	keysRemovedHooks.mu.RLock()
	fn := keysRemovedHooks.by[repo.Format]
	keysRemovedHooks.mu.RUnlock()
	if fn == nil && repo.Format == debFormat {
		return fmt.Errorf("repository: the keys removed from %s leave the releases they verified marked: the Debian data port is not composed", repo.Name)
	}
	if fn == nil {
		return nil
	}
	return fn(ctx, tx, repo, keys)
}

// ClaimsChangedHook runs in the transaction of a write of a repository's manual claims (R-REPO-023): the Debian data port enqueues the
// build of the virtual repositories whose merged index the change can alter (R-DEB-025). global says that a claim of global scope was
// added or removed, which is in effect in every virtual repository of the format. An error rolls the write back.
type ClaimsChangedHook func(ctx context.Context, tx meta.Tx, repo CreatedRepo, global bool) error

var claimsChangedHooks = struct {
	mu sync.RWMutex
	by map[string]ClaimsChangedHook
}{by: map[string]ClaimsChangedHook{}}

// RegisterClaimsChangedHook registers the hook of a format, like [RegisterKeysRemovedHook]. A format has at most one; a second panics.
func RegisterClaimsChangedHook(format string, fn ClaimsChangedHook) {
	if fn == nil {
		panic(fmt.Sprintf("repository: nil claims-changed hook for format %q", format))
	}
	claimsChangedHooks.mu.Lock()
	defer claimsChangedHooks.mu.Unlock()
	if _, dup := claimsChangedHooks.by[format]; dup {
		panic(fmt.Sprintf("repository: a claims-changed hook is registered twice for format %q", format))
	}
	claimsChangedHooks.by[format] = fn
}

// runClaimsChangedHooks runs the hook of the repository's format.
func runClaimsChangedHooks(ctx context.Context, tx meta.Tx, repo CreatedRepo, global bool) error {
	claimsChangedHooks.mu.RLock()
	fn := claimsChangedHooks.by[repo.Format]
	claimsChangedHooks.mu.RUnlock()
	if fn == nil {
		return nil
	}
	return fn(ctx, tx, repo, global)
}
