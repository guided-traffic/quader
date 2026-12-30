package imagescan

import (
	"context"
	"strings"

	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
)

// Hooks wraps the storage hooks so that the commit of a manifest wakes the scan job in the commit's transaction: the job finds the new row
// by itself (RunScan's discovery), and the wake-up only spares waiting for the next slot of the task. A manifest whose commit does not pass
// through here is still found by that slot, which is why nothing depends on the wake-up.
func Hooks(inner items.Hooks, wake func(ctx context.Context, tx meta.Tx) error) items.Hooks {
	return &hooks{inner: inner, wake: wake}
}

type hooks struct {
	inner items.Hooks
	wake  func(ctx context.Context, tx meta.Tx) error
}

var (
	_ items.Hooks     = (*hooks)(nil)
	_ items.CopyHooks = (*hooks)(nil)
	_ items.Restorer  = (*hooks)(nil)
)

// OnCommit implements [items.Hooks].
func (h *hooks) OnCommit(ctx context.Context, tx meta.Tx, e items.CommitEvent) error {
	if err := h.inner.OnCommit(ctx, tx, e); err != nil {
		return err
	}
	if e.Repo.Format == "oci" && strings.Contains(e.Item.Path, "/_manifests/") {
		return h.wake(ctx, tx)
	}
	return nil
}

// OnItemsRemoved implements [items.Hooks].
func (h *hooks) OnItemsRemoved(ctx context.Context, tx meta.Tx, e items.RemovedEvent) error {
	return h.inner.OnItemsRemoved(ctx, tx, e)
}

// VersionClosure implements [items.CopyHooks] by handing the call to the wrapped hooks.
func (h *hooks) VersionClosure(ctx context.Context, repo items.RepoRef, v items.CopyVersionKey) ([]items.ClosurePath, bool, error) {
	return items.CopyHooksOf(h.inner).VersionClosure(ctx, repo, v)
}

// KeptByMove implements [items.CopyHooks]: the wrapped hooks' answer; a move's removal is the source format's to decide.
func (h *hooks) KeptByMove(ctx context.Context, tx meta.Tx, repo items.RepoRef, paths []string) ([]string, error) {
	return items.CopyHooksOf(h.inner).KeptByMove(ctx, tx, repo, paths)
}

// OnItemsRestored implements [items.Restorer] by handing the call to the wrapped hooks.
func (h *hooks) OnItemsRestored(ctx context.Context, tx meta.Tx, e items.RestoredEvent) error {
	return items.RestorerOf(h.inner).OnItemsRestored(ctx, tx, e)
}

// OnItemsCopied implements [items.CopyHooks]: a copy that linked a manifest into an OCI repository wakes the job as its commit would; the
// format's OnItemsCopied recorded the manifest's row in the target, which the discovery finds and scans with the target's policy
// (Q-VULN-369). The image's SBOM is shared by digest, so a copy of a scanned image costs no new scan of its bytes.
func (h *hooks) OnItemsCopied(ctx context.Context, tx meta.Tx, e items.CopiedEvent) error {
	if err := items.CopyHooksOf(h.inner).OnItemsCopied(ctx, tx, e); err != nil {
		return err
	}
	if e.Target.Format != "oci" {
		return nil
	}
	for _, it := range e.Items {
		if strings.Contains(it.Target.Path, "/_manifests/") {
			return h.wake(ctx, tx)
		}
	}
	return nil
}

// LockRemoval implements [items.RemovalLocker] by handing the call to the wrapped hooks when they implement it.
func (h *hooks) LockRemoval(ctx context.Context, tx meta.Tx, repo items.RepoRef, paths []string) error {
	if l, ok := h.inner.(items.RemovalLocker); ok {
		return l.LockRemoval(ctx, tx, repo, paths)
	}
	return nil
}

// LockPackages implements [items.PackagesLocker] by handing the call to the wrapped hooks when they implement it.
func (h *hooks) LockPackages(ctx context.Context, tx meta.Tx, repo items.RepoRef, paths []string) (func(context.Context) error, error) {
	return items.LockPackagesOf(ctx, h.inner, tx, repo, paths)
}
