package evaluate

import (
	"context"
	"strconv"

	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/vuln"
)

// Hooks wraps the storage hooks of the item store with the evaluation (R-VULN-011): after the format's OnCommit linked the
// item to its version, the version is evaluated in the commit's transaction; after the format's OnItemsRemoved decided which
// versions are still stored, the findings of the others resolve in the removing transaction. A nil evaluator returns inner.
func Hooks(inner items.Hooks, ev vuln.Evaluator) items.Hooks {
	if ev == nil {
		return inner
	}
	return &hooks{inner: inner, ev: ev}
}

type hooks struct {
	inner items.Hooks
	ev    vuln.Evaluator
}

var (
	_ items.Hooks     = (*hooks)(nil)
	_ items.CopyHooks = (*hooks)(nil)
	_ items.Restorer  = (*hooks)(nil)
)

// OnCommit implements [items.Hooks]. An error of the evaluation rolls the commit back, as the format's own does.
func (h *hooks) OnCommit(ctx context.Context, tx meta.Tx, e items.CommitEvent) error {
	if err := h.inner.OnCommit(ctx, tx, e); err != nil {
		return err
	}
	trigger := vuln.TriggerPublish
	if e.Origin == items.OriginFill {
		trigger = vuln.TriggerFill
	}
	return h.ev.OnVersionCommitted(ctx, tx, vuln.CommittedVersion{
		RepoID: e.Repo.ID, Repo: e.Repo.Name, Format: e.Repo.Format, ItemID: e.Item.ID, Trigger: trigger,
	})
}

// OnItemsRemoved implements [items.Hooks]. The findings are read before the format's hook, since a version row it deletes takes their link
// to the version along.
func (h *hooks) OnItemsRemoved(ctx context.Context, tx meta.Tx, e items.RemovedEvent) error {
	var ids []int64
	seen := map[int64]bool{}
	for _, r := range e.Items {
		if r.Version != 0 && !seen[r.Version] {
			seen[r.Version] = true
			ids = append(ids, r.Version)
		}
	}
	var resolve func(context.Context) error
	if len(ids) > 0 {
		var err error
		if resolve, err = h.ev.VersionsRemoving(ctx, tx, ids); err != nil {
			return err
		}
	}
	if err := h.inner.OnItemsRemoved(ctx, tx, e); err != nil || resolve == nil {
		return err
	}
	return resolve(ctx)
}

// VersionClosure implements [items.CopyHooks] by handing the call to the wrapped hooks.
func (h *hooks) VersionClosure(ctx context.Context, repo items.RepoRef, v items.CopyVersionKey) ([]items.ClosurePath, bool, error) {
	return items.CopyHooksOf(h.inner).VersionClosure(ctx, repo, v)
}

// KeptByMove implements [items.CopyHooks]: the wrapped hooks' answer; a move's removal is the source format's to decide.
func (h *hooks) KeptByMove(ctx context.Context, tx meta.Tx, repo items.RepoRef, paths []string) ([]string, error) {
	return items.CopyHooksOf(h.inner).KeptByMove(ctx, tx, repo, paths)
}

// OnItemsRestored implements [items.Restorer]: after the format's restore hook, the restored versions are evaluated again in the
// restoring transaction, as a publish of them is (storage.md R-STOR-023): their findings resolved with version_removed when they went to
// the trash, and a restore that left them resolved would serve a blocked version unblocked. A companion file is passed over by the
// evaluation where the version's lead item is live.
func (h *hooks) OnItemsRestored(ctx context.Context, tx meta.Tx, e items.RestoredEvent) error {
	if err := items.RestorerOf(h.inner).OnItemsRestored(ctx, tx, e); err != nil {
		return err
	}
	for _, it := range e.Items {
		if it.Version == 0 {
			continue
		}
		if err := h.ev.OnVersionCommitted(ctx, tx, vuln.CommittedVersion{
			RepoID: e.Repo.ID, Repo: e.Repo.Name, Format: e.Repo.Format, ItemID: it.Item.ID, Trigger: vuln.TriggerPublish,
		}); err != nil {
			return err
		}
	}
	return nil
}

// OnItemsCopied implements [items.CopyHooks]: after the format's OnItemsCopied gave the copied items their versions in the target, each
// copied item is evaluated as a commit of it there is, with the target's policy and in the copy's transaction (Q-VULN-369): a copy is a
// publish into the target, so a version a blocking policy of the target holds is held after the copy whatever the source decided. The
// evaluation of an item that leads no version returns after its one read, as for a commit, unless the version holds fetched files and has
// no open finding yet: an upstream's file may have joined a version of the target's own.
func (h *hooks) OnItemsCopied(ctx context.Context, tx meta.Tx, e items.CopiedEvent) error {
	if err := items.CopyHooksOf(h.inner).OnItemsCopied(ctx, tx, e); err != nil {
		return err
	}
	seen := make(map[int64]bool, len(e.Items))
	for _, it := range e.Items {
		if it.Target.ID == 0 || seen[it.Target.ID] {
			continue
		}
		seen[it.Target.ID] = true
		if err := h.ev.OnVersionCommitted(ctx, tx, vuln.CommittedVersion{
			RepoID: e.Target.ID, Repo: e.Target.Name, Format: e.Target.Format, ItemID: it.Target.ID, Trigger: vuln.TriggerPublish, Copied: true,
		}); err != nil {
			return err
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

// JobEnqueuer enqueues a job in the caller's transaction; *jobs.Queue implements it.
type JobEnqueuer interface {
	Enqueue(ctx context.Context, tx meta.Tx, e jobs.EnqueueSpec) (jobs.Result, error)
}

// RepositoryHook is the repository.Hooks of the scanning: a change of a repository's scanning inputs (vulnerabilities.enabled,
// matchPublicAdvisories, the upstream URL, the distribution an RPM repository names) enqueues a vuln-rescan of the repository in the same transaction (R-VULN-002).
// blockMalicious and onMissingData act without a job.
type RepositoryHook struct{ jobs JobEnqueuer }

var _ repository.Hooks = (*RepositoryHook)(nil)

// NewRepositoryHook creates the hook over the job queue.
func NewRepositoryHook(q JobEnqueuer) *RepositoryHook { return &RepositoryHook{jobs: q} }

// OnUpdated implements [repository.Hooks].
func (h *RepositoryHook) OnUpdated(ctx context.Context, tx meta.Tx, _ repository.Caller, before, after repository.Repository) error {
	// A repository that left the scanning by its upstream or its settings (an RPM remote moved to a host no ecosystem matches, ADR-714) is rescanned too,
	// so that its findings resolve.
	if h.jobs == nil || after.VulnerabilityEcosystem() == "" && before.VulnerabilityEcosystem() == "" {
		return nil
	}
	b, a := before.VulnerabilitySettings(), after.VulnerabilitySettings()
	if !b.RescanInputsDiffer(a) && upstreamOf(before) == upstreamOf(after) && before.VulnerabilityEcosystem() == after.VulnerabilityEcosystem() {
		return nil
	}
	id, ok := repoID(after)
	if !ok {
		return nil
	}
	_, err := h.jobs.Enqueue(ctx, tx, jobs.EnqueueSpec{
		Kind: vuln.KindRescan, Args: vuln.RescanArgs{Repository: after.Name.String(), RepositoryID: id}, DedupKey: vuln.RescanKey(id), TargetKind: "repository", TargetKey: after.Name.String(),
	})
	return err
}

// OnDelete implements [repository.Hooks]: the findings of a deleted repository go with its row (foreign key).
func (*RepositoryHook) OnDelete(context.Context, meta.Tx, repository.Caller, repository.Repository) error {
	return nil
}

func upstreamOf(r repository.Repository) string {
	if rs, ok := r.Remote(); ok {
		return rs.URL
	}
	return ""
}

// repoID is the row ID of a repository the scanning may read, also of one that has left every ecosystem (an RPM remote whose upstream
// moved to another host, ADR-714), so that its findings resolve; false for a virtual.
func repoID(r repository.Repository) (int64, bool) {
	if r.Class == repository.Virtual {
		return 0, false
	}
	id, err := strconv.ParseInt(r.ID, 10, 64)
	return id, err == nil
}
