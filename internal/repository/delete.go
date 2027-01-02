package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/wellknown"
)

// DeleteJobKind is the job kind that removes a repository's items and then its
// row (R-REPO-013). It is exclusive per repository: a second delete while the job
// runs answers with the same job.
const DeleteJobKind = "repository-delete"

// DeleteKind is the kind, declared, because quader migrate enqueues it with
// jobs.EnqueueTx (Q-ARCH-1392). The composition root registers it with the
// handler of its service (Service.RunDeleteJob).
var DeleteKind = jobs.DeclareKind(DeleteJobKind, jobs.KindSpec{DedupMode: jobs.Exclusive})

// DeleteArgs are the arguments of a deletion job. The actor is kept so that the
// completion event names who asked.
type DeleteArgs struct {
	RepoID int64       `json:"repoId"`
	Key    string      `json:"key"`
	Actor  audit.Actor `json:"actor"`
	// Reason is the reason of a deletion of the product, carried into the completion event: retired for a system repository of
	// the project upstream the catalog no longer declares (R-REPO-067 step 5, Q-REPO-490); empty for a caller's deletion.
	Reason string `json:"reason,omitempty"`
}

// DeleteResult is the outcome of [Service.Delete].
type DeleteResult struct {
	// JobID names the job to poll; empty when the delete completed at once.
	JobID string
	// JobState is the state of that job when the delete answered: queued for a
	// new one, whatever the running job is for a repeated delete.
	JobState string
	// Done is true when the repository is gone (204); false means 202 with JobID.
	Done bool
}

// Delete implements R-REPO-013. detach asks that references from virtual
// repositories (members, pin rules, deploy targets) are removed in the same
// transaction instead of refusing with 409 repository_referenced, for a
// repository of every class: a virtual one can be a member too (R-REPO-018).
//
// The first transaction sets lifecycle = 'deleting': the repository is no longer
// resolvable or addressable, its key stays taken, and the job removes the items
// in batches and the row last. A repeated delete while the job runs answers with
// the same job. A virtual repository has no content and is removed at once.
//
// The delete of a local repository whose claims decided names in virtual repositories, or of a virtual one whose members' claims
// decided names in those that list it, leaves those names to the other members:
// without the confirmation of c it answers 409 shadowing_unconfirmed, as removing the claims would (R-REPO-048 "Configuration
// changes", Q-REPO-530). DeleteTx is one run of it; a caller of DeleteTx runs it in WithShadowing.
func (s *Service) Delete(ctx context.Context, c Caller, name qname.Repo, detach bool) (DeleteResult, error) {
	var res DeleteResult
	err := s.WithShadowing(ctx, c, func(c Caller) error {
		return s.run.InTx(ctx, func(tx meta.Tx) error {
			var err error
			res, err = s.DeleteTx(ctx, tx, c, name, detach, nil)
			return err
		})
	})
	if err != nil {
		return DeleteResult{}, err
	}
	return res, nil
}

// DeleteTx is Delete in a transaction the caller owns, with the optional If-Match
// of R-API-012 (a delete honours it when it is sent): a version that differs from
// the stored one answers 412 and nothing changes. The locks of the saves the delete
// stands for come first (lockForDelete, Q-REPO-624), as a save takes them. The project
// is locked FOR SHARE before the repository, as every update does (lockForUpdate): the
// lowering of the project's level holds the project and takes its repositories in id
// order, and the detach below takes virtual repositories in key order, so without the
// project first the two could each hold a row the other waits for (Q-AUTHZ-282).
func (s *Service) DeleteTx(ctx context.Context, tx meta.Tx, c Caller, name qname.Repo, detach bool, pre *Precondition) (DeleteResult, error) {
	return s.deleteTx(ctx, tx, nil, c, name, detach, pre)
}

// deleteTx is DeleteTx; held has the locks for an entry of a batch.
func (s *Service) deleteTx(ctx context.Context, tx meta.Tx, held *heldLocks, c Caller, name qname.Repo, detach bool, pre *Precondition) (DeleteResult, error) {
	if wellknown.IsProject(name.Project) {
		// A well-known repository is never deleted (R-REPO-066, R-REPO-069); the catalog retires one it no longer declares.
		return DeleteResult{}, managedByProduct("A repository of the project upstream is never deleted: it is the product's. An administrator switches it off.")
	}
	qs, err := queries(tx)
	if err != nil {
		return DeleteResult{}, err
	}
	if err := held.lockSerial(ctx, tx, c); err != nil {
		return DeleteResult{}, err
	}
	locked, err := lockForDelete(ctx, tx, qs, held, name)
	if err != nil {
		return DeleteResult{}, err
	}
	shares, err := shareProject(ctx, qs, name.Project)
	if err != nil {
		return DeleteResult{}, err
	}
	rows, err := lockRow(ctx, tx, qs, held, name, lockForDeletion)
	if err != nil {
		return DeleteResult{}, err
	}
	if len(rows) == 0 || len(shares) == 0 {
		return DeleteResult{}, notFound(name)
	}
	row := rows[0]
	if pre != nil && !pre.Any && pre.Version != row.ConfigVersion {
		return DeleteResult{}, stale(row.ConfigVersion)
	}
	return s.deleteLocked(ctx, tx, qs, c, row, name, detach, locked)
}

// deleteLocked deletes the locked row of the repository name, after lockForDelete took the locks it returned: a virtual one at once,
// any other by the deletion job after the transaction that marks it deleting and records repository.deleted with the phase started. The reconcile's removal of a system
// repository of the project upstream comes here too (Q-REPO-490), with the reason of its caller in both events.
func (s *Service) deleteLocked(ctx context.Context, tx meta.Tx, qs *q.Queries, c Caller, row q.Repository, name qname.Repo, detach bool,
	locked lockedDelete,
) (DeleteResult, error) {
	project := name.Project
	if Class(row.Class) == Virtual {
		if err := locked.check(row.ID); err != nil {
			return DeleteResult{}, err
		}
		if err := s.deleteNow(ctx, tx, qs, c, row, project, detach, locked); err != nil {
			return DeleteResult{}, err
		}
		return DeleteResult{Done: true}, nil
	}
	var res DeleteResult
	if Lifecycle(row.Lifecycle) == Active {
		// >>> M2 virtual
		claims, err := claimsOfDelete(ctx, qs, c, row, name)
		if err != nil {
			return DeleteResult{}, err
		}
		base, sc, err := s.deleteBaseline(ctx, tx, qs, c, row, claims)
		if err != nil {
			return DeleteResult{}, err
		}
		if err := s.detachReferences(ctx, tx, qs, c, row, project, detach, locked); err != nil {
			return DeleteResult{}, err
		}
		// <<< M2 virtual
		marked, err := qs.MarkRepositoryDeleting(ctx, q.MarkRepositoryDeletingParams{ID: row.ID, Actor: c.principalID()})
		if err != nil {
			return DeleteResult{}, err
		}
		if len(marked) == 0 {
			return DeleteResult{}, errors.New("repository: marking for deletion matched no row although the row was locked")
		}
		row = marked[0]
		// >>> M2 virtual
		if base != nil {
			if err := s.checkShadowing(ctx, tx, qs, c, base, sc); err != nil {
				return DeleteResult{}, err
			}
		}
		// <<< M2 virtual
		r, _ := toRepository(row, project, s.cat)
		if mh, ok := s.hooks.(MarkHooks); ok {
			if err := mh.OnMarkedDeleting(ctx, tx, c, r); err != nil {
				return DeleteResult{}, err
			}
		}
		if err := s.recordAndNotify(ctx, tx, c, EventDeleted, r, eventDetails{
			Class: r.Class, Format: r.Format, Changes: []string{"lifecycle"}, Phase: "started", Project: project, Reason: c.product.reason,
		}, ChangeOpDeleting); err != nil {
			return DeleteResult{}, err
		}
	}
	if s.jobs == nil {
		return DeleteResult{}, errors.New("repository: no job queue, so a repository cannot be deleted")
	}
	job, err := s.jobs.Enqueue(ctx, tx, jobs.EnqueueSpec{
		Kind: DeleteJobKind, DedupKey: DeleteJobKind + ":" + strconv.FormatInt(row.ID, 10),
		Args:       DeleteArgs{RepoID: row.ID, Key: name.String(), Actor: c.Actor, Reason: c.product.reason},
		TargetKind: "repository", TargetKey: name.String(), CreatedBy: c.principalID(),
	})
	if err != nil {
		return DeleteResult{}, err
	}
	res.JobID, res.JobState = job.Job.ID, job.Job.State
	return res, nil
}

// >>> M2 virtual

// claimsOfDelete reads the claims that end with the delete of the row's repository, under the lock of the row, and refuses the delete of one
// of scope global to a caller whose right does not reach beyond the project (Caller.Restricted): the claim holds in every project, and
// removing it needs repositories:write-config (R-REPO-023, Q-REPO-105, Q-AUTHZ-15370). It stands before the references and the
// shadowing check of the delete.
func claimsOfDelete(ctx context.Context, qs *q.Queries, c Caller, row q.Repository, name qname.Repo) ([]q.ListRepositoryClaimsRow, error) {
	if Class(row.Class) != Local {
		return nil, nil
	}
	claims, err := qs.ListRepositoryClaims(ctx, row.ID)
	if err != nil || !c.Restricted {
		return claims, err
	}
	var global []string
	for _, cl := range claims {
		if cl.Scope == ScopeGlobal {
			global = append(global, cl.Pattern)
		}
	}
	if len(global) > 0 {
		return nil, globalClaimDelete(name, global)
	}
	return claims, nil
}

// namedGlobalClaims is how many patterns the refusal of globalClaimDelete names.
const namedGlobalClaims = 5

func globalClaimDelete(name qname.Repo, patterns []string) error {
	more := ""
	if n := len(patterns) - namedGlobalClaims; n > 0 {
		patterns, more = patterns[:namedGlobalClaims], fmt.Sprintf(" and %d more", n)
	}
	return errs.E(errs.Forbidden, errs.CodeForbidden, "The repository holds claims of scope global ("+strings.Join(patterns, ", ")+more+
		"). They keep those names to it in every virtual repository of the format and at every remote repository. Deleting it ends them, "+
		"which needs the permission repositories:write-config for every project; the role Owner and a pipeline limited to some projects do "+
		"not give it. An administrator can delete the repository, or narrow the claims to members; then you can delete it.",
		errs.WithCause(audit.RefusedChange{Of: []audit.Changed{audit.OfRepository(name)}, Permission: permissionWriteConfig}))
}

// deleteBaseline is the routing before the delete of a local repository with claims, existing: the delete takes them out of every virtual
// repository, those of scope members with its membership, as removing them would (claimsBaseline), so the names they kept to it
// can fall to another member (R-REPO-048 "Configuration changes", Q-REPO-530). The virtual repositories that list the repository
// are named in the scope: the detach takes it out of their member lists, so the snapshot after the delete no longer names them.
// Nil for a write of the product, a repository without claims, or one whose claims are in effect in no virtual repository. A virtual
// repository holds no claims, but those of its members reach the virtual repositories that list it through it (deleteVirtualBaseline).
func (s *Service) deleteBaseline(ctx context.Context, tx meta.Tx, qs *q.Queries, c Caller, row q.Repository,
	existing []q.ListRepositoryClaimsRow,
) (*shadowBase, shadowScope, error) {
	if c.product.on || len(existing) == 0 {
		return nil, shadowScope{}, nil
	}
	base, sc, err := s.claimsBaseline(ctx, tx, qs, row, existing, nil, patternsOf(existing))
	if err != nil || base == nil {
		return nil, shadowScope{}, err
	}
	sc.cause = causeDelete
	for _, v := range base.before.containing[row.ID] {
		sc.listed = append(sc.listed, v.rid)
	}
	return base, sc, nil
}

// deleteVirtualBaseline is the routing before the delete of a virtual repository that others list: the detach takes its members out of
// each of them, as a save of their member lists would, so every name of theirs is compared. Nil for one that no other lists.
func (s *Service) deleteVirtualBaseline(ctx context.Context, tx meta.Tx, qs *q.Queries, c Caller, row q.Repository) (*shadowBase, shadowScope, error) {
	member, err := qs.RepositoryIsMember(ctx, row.ID)
	if err != nil || !member {
		return nil, shadowScope{}, err
	}
	base, err := s.shadowBaseline(ctx, tx, qs, c, Virtual, []string{"virtual"}, row.ID, false, false)
	if err != nil || base == nil {
		return nil, shadowScope{}, err
	}
	sc := shadowScope{changed: []int64{row.ID}, cause: causeDeleteVirtual}
	for _, v := range base.before.containing[row.ID] {
		sc.listed = append(sc.listed, v.rid)
	}
	return base, sc, nil
}

// <<< M2 virtual

// deleteNow removes a virtual repository, which has no content: the row goes in the transaction that decided it, after the virtual
// repositories that list it let it go (detachReferences) and the shadowing check of what they serve without it, which reads the row
// marked for deletion. project is the key of its project.
func (s *Service) deleteNow(ctx context.Context, tx meta.Tx, qs *q.Queries, c Caller, row q.Repository, project string, detach bool,
	locked lockedDelete,
) error {
	base, sc, err := s.deleteVirtualBaseline(ctx, tx, qs, c, row)
	if err != nil {
		return err
	}
	if err := s.detachReferences(ctx, tx, qs, c, row, project, detach, locked); err != nil {
		return err
	}
	if Lifecycle(row.Lifecycle) == Active {
		if _, err := qs.MarkRepositoryDeleting(ctx, q.MarkRepositoryDeletingParams{ID: row.ID, Actor: c.principalID()}); err != nil {
			return err
		}
	}
	if base != nil {
		if err := s.checkShadowing(ctx, tx, qs, c, base, sc); err != nil {
			return err
		}
	}
	r, _ := toRepository(row, project, s.cat)
	if err := s.onDelete(ctx, tx, c, r); err != nil {
		return err
	}
	reach, err := s.claimReachBefore(ctx, qs, row.Format, row.ID)
	if err != nil {
		return err
	}
	if _, err := qs.DeleteRepositoryRow(ctx, row.ID); err != nil {
		return err
	}
	if err := s.onRemoved(ctx, tx, c, r); err != nil {
		return err
	}
	if err := s.reevaluateReach(ctx, tx, qs, reach); err != nil {
		return err
	}
	return s.recordAndNotify(ctx, tx, c, EventDeleted, r,
		eventDetails{Class: r.Class, Format: r.Format, Changes: []string{"lifecycle"}, Phase: "completed", Project: project}, ChangeOpDeleted)
}

// onDelete runs the delete hook in the transaction that removes the row.
func (s *Service) onDelete(ctx context.Context, tx meta.Tx, c Caller, r Repository) error {
	if s.hooks == nil {
		return nil
	}
	return s.hooks.OnDelete(ctx, tx, c, r)
}

// onRemoved runs the hooks that implement [RemovedHooks], after the removal of the row in its transaction.
func (s *Service) onRemoved(ctx context.Context, tx meta.Tx, c Caller, r Repository) error {
	if rh, ok := s.hooks.(RemovedHooks); ok {
		return rh.OnRemoved(ctx, tx, c, r)
	}
	return nil
}

// RunDeleteJob is the handler of [DeleteJobKind]. It is idempotent and resumable:
// every batch is a transaction of its own, a replica that dies or drains leaves
// the remaining items to the next attempt, and the row goes last, which frees the
// key (R-REPO-013). Progress is read from the job resource.
func (s *Service) RunDeleteJob(ctx context.Context, run *jobs.Run) error {
	var a DeleteArgs
	if err := json.Unmarshal(run.Args, &a); err != nil {
		return jobs.Permanent(fmt.Errorf("repository-delete: arguments: %w", err))
	}
	total, err := s.countItems(ctx, a.RepoID)
	if err != nil {
		return err
	}
	var done int64
	for {
		if err := ctx.Err(); err != nil {
			return context.Cause(ctx)
		}
		n, err := s.deleteBatch(ctx, a.RepoID)
		if err != nil {
			return err
		}
		done += n
		if err := run.SaveProgress(ctx, done, max(total, done), jobs.UnitItems); err != nil {
			return err
		}
		if n < int64(s.batch) {
			break
		}
	}
	return s.finishDelete(ctx, a)
}

func (s *Service) countItems(ctx context.Context, id int64) (int64, error) {
	var n int64
	err := s.run.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		n, err = qs.CountRepositoryItems(ctx, id)
		return err
	})
	return n, err
}

func (s *Service) deleteBatch(ctx context.Context, id int64) (int64, error) {
	var n int64
	err := s.run.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		n, err = s.deleteItems(ctx, qs, id)
		return err
	})
	return n, err
}

func (s *Service) deleteItems(ctx context.Context, qs *q.Queries, id int64) (int64, error) {
	return qs.DeleteRepositoryItemsBatch(ctx, q.DeleteRepositoryItemsBatchParams{ID: id, Batch: int32(s.batch)}) //nolint:gosec // bounded by Options
}

// finishDelete removes the row and records the completion in one transaction,
// which also tells every replica that the key is free and that the row is gone
// from the grant index (R-REPO-013: the row's removal calls Notify("repo_config")).
func (s *Service) finishDelete(ctx context.Context, a DeleteArgs) error {
	return s.run.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		rows, err := qs.GetRepositoryByID(ctx, a.RepoID)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil // an earlier attempt finished
		}
		project, err := projectKeyOf(ctx, qs, rows[0])
		if err != nil {
			return err
		}
		r, _ := toRepository(rows[0], project, s.cat)
		if err := s.onDelete(ctx, tx, Caller{Actor: a.Actor}, r); err != nil {
			return err
		}
		// >>> M2 virtual
		// The claims go with the row (ON DELETE CASCADE). Every replica drops them
		// from its index within the change-log bound; until then a global claim of
		// the deleted repository would keep refusing its names (R-REPO-013).
		claims, err := qs.CountRepositoryClaims(ctx, a.RepoID)
		if err != nil {
			return err
		}
		// A global claim made its names internal in every repository of the format (R-VULN-010); one of scope members reaches no other
		// repository any more, since the detach took this one out of the virtual repositories.
		global, err := qs.ClaimPatternsOf(ctx, q.ClaimPatternsOfParams{RepoIds: []int64{a.RepoID}, Scopes: []string{ScopeGlobal}})
		if err != nil {
			return err
		}
		// <<< M2 virtual
		// A system repository of the project upstream that the catalog no longer declares (Q-REPO-490): its row of
		// upstream_repository, whose key restricts the deletion, goes first; no other repository has one.
		if err := qs.DeleteUpstreamRepositoryRow(ctx, a.RepoID); err != nil {
			return err
		}
		n, err := qs.DeleteRepositoryRow(ctx, a.RepoID)
		if err != nil {
			return err
		}
		if n == 0 {
			return errors.New("repository-delete: the row is not marked for deletion")
		}
		if err := s.onRemoved(ctx, tx, Caller{Actor: a.Actor}, r); err != nil {
			return err
		}
		// >>> M2 virtual
		if claims > 0 {
			if err := s.notif.Notify(tx, cluster.AreaClaims, 1, claimsPayload{ID: r.ID, Key: r.Name.String(), Op: "deleted"}); err != nil {
				return err
			}
			if err := s.queueClaimedNames(ctx, tx, qs, rows[0].Format, global); err != nil {
				return err
			}
		}
		// <<< M2 virtual
		return s.recordAndNotify(ctx, tx, Caller{Actor: a.Actor}, EventDeleted, r, eventDetails{
			Class: r.Class, Format: r.Format, Changes: []string{"lifecycle"}, Phase: "completed", Project: project, Reason: a.Reason,
		}, ChangeOpDeleted)
	})
}
