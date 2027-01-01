package files

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The trash can's listing, restore and permanent removal (storage.md R-STOR-023, Q-STOR-767, Q-STOR-768): the item store cuts what a
// request names into units and runs them; this layer decides. A deletion and an entry are visible where the caller holds `deploy` or
// `manage` on their path, as if the item were live (R-STOR-022); a restore needs `deploy` and `delete` on every path it brings back, a
// permanent removal `delete` or `manage`, and a refused path refuses the whole request with 403 before anything changes. What lies in a
// repository the caller cannot see is not in the trash can for it (Q-STOR-868).

// TrashStore is the part of the item store the trash can uses; *items.Store implements it.
type TrashStore interface {
	PlanTrash(ctx context.Context, sel items.TrashSelection) (items.TrashPlan, error)
	Restore(ctx context.Context, spec items.RestoreSpec) (items.RestoreResult, error)
	PurgeTrash(ctx context.Context, spec items.PurgeSpec) (int, error)
	TrashOperations(ctx context.Context, in items.TrashOperationsQuery) ([]items.TrashOperation, error)
	TrashEntries(ctx context.Context, in items.TrashEntriesQuery) ([]items.TrashEntry, error)
	LivePackages(ctx context.Context, repoID int64, names []string) (map[string]items.LiveVersions, error)
	MaxSyncItems() int
	BatchSize() int
	EnqueueJob(ctx context.Context, e jobs.EnqueueSpec) (items.DeleteResult, error)
}

var _ TrashStore = (*items.Store)(nil)

// knower is the optional part of an [Access] that makes a repository key known to the request's index (edge.Access.Know): a listing
// across repositories learns its repositories from the rows it reads.
type knower interface {
	Know(ctx context.Context, key qname.Repo) error
}

// trashScanRounds bounds the store reads one page of a listing makes while it skips rows the caller does not see; a page that ends
// there is shorter than its limit and its cursor continues after the last row read.
const trashScanRounds = 8

func (s *Service) trashStore() (TrashStore, error) {
	st, ok := s.items.(TrashStore)
	if !ok {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "files: the item store has no trash can")
	}
	return st, nil
}

// TrashRepo resolves the repository a trash request names: a repository the caller cannot see is the 404 of a missing one, as for a
// copy's target. It asks for the repository as a whole, which a grant on some of its packages or paths passes, and not for the path a
// request narrows to: the path may be a folder above what the caller holds, and what it may see and do there is decided per entry
// (Q-STOR-9230). The write is asked without a record: its refusal is no answer.
func (s *Service) TrashRepo(ctx context.Context, c Caller, name qname.Repo) (int64, error) {
	at := coordinate(name, "", PathClass{}, authz.KindWrite, authz.Deploy)
	writes, err := c.writesOrKnows(ctx, at)
	if err != nil {
		return 0, err
	}
	repo, err := s.repos.ByName(ctx, name)
	if err != nil {
		return 0, err
	}
	if _, target := repo.DeployTarget(); repo.Class == repository.Virtual && !target && !writes {
		// A virtual repository without a deploy target takes no write of anybody its gate lets through; that refusal is the answer.
		if through, err := c.quietly(ctx, at, authz.Read); err == nil && through {
			c.Access.Decide(ctx, at) // for its record
			return 0, repository.NoDeployTarget()
		}
	}
	return repo.NumericID(), nil
}

// TrashOperationsPage is one page of the deletions the caller sees; Next is the row the next page starts after, nil on the last page.
type TrashOperationsPage struct {
	Items []items.TrashOperation
	Next  *items.TrashOperation
}

// TrashOperations reads one page of the deletions of the trash can that the caller sees (R-STOR-023, Q-STOR-768): a deletion is visible
// where the caller holds `deploy` or `manage` on the path it named.
func (s *Service) TrashOperations(ctx context.Context, c Caller, in items.TrashOperationsQuery) (TrashOperationsPage, error) {
	store, err := s.trashStore()
	if err != nil {
		return TrashOperationsPage{}, err
	}
	limit := max(in.Limit, 1)
	in.Limit = limit + 1
	var out TrashOperationsPage
	for round := 0; round < trashScanRounds; round++ {
		rows, err := store.TrashOperations(ctx, in)
		if err != nil {
			return TrashOperationsPage{}, err
		}
		refs := make([]trashRef, len(rows))
		for i, r := range rows {
			refs[i] = trashRef{repo: r.Repo, path: r.Path}
		}
		seen, err := s.trashVisible(ctx, c, refs)
		if err != nil {
			return TrashOperationsPage{}, err
		}
		for i, r := range rows {
			if !seen[i] {
				continue
			}
			if len(out.Items) == limit {
				last := out.Items[limit-1]
				out.Next = &last
				return out, nil
			}
			out.Items = append(out.Items, r)
		}
		if len(rows) < in.Limit {
			return out, nil
		}
		last := rows[len(rows)-1]
		in.AfterAt, in.AfterID = last.TrashedAt, last.ID
		if round == trashScanRounds-1 {
			out.Next = &last
		}
	}
	return out, nil
}

// TrashEntriesPage is one page of the trash entries the caller sees; Next is the id the next page starts after, 0 on the last page.
type TrashEntriesPage struct {
	Items []items.TrashEntry
	Next  int64
}

// TrashEntries reads one page of the trash entries the caller sees (R-STOR-023): an entry is visible where the caller holds `deploy` or
// `manage` on its path (R-STOR-022).
func (s *Service) TrashEntries(ctx context.Context, c Caller, in items.TrashEntriesQuery) (TrashEntriesPage, error) {
	store, err := s.trashStore()
	if err != nil {
		return TrashEntriesPage{}, err
	}
	limit := max(in.Limit, 1)
	in.Limit = limit + 1
	var out TrashEntriesPage
	for round := 0; round < trashScanRounds; round++ {
		rows, err := store.TrashEntries(ctx, in)
		if err != nil {
			return TrashEntriesPage{}, err
		}
		refs := make([]trashRef, len(rows))
		for i, r := range rows {
			refs[i] = trashRef{repo: items.RepoRef{ID: r.RepoID, Name: r.Repo}, path: r.Path}
		}
		seen, err := s.trashVisible(ctx, c, refs)
		if err != nil {
			return TrashEntriesPage{}, err
		}
		for i, r := range rows {
			if !seen[i] {
				continue
			}
			if len(out.Items) == limit {
				out.Next = out.Items[limit-1].ID
				return out, nil
			}
			out.Items = append(out.Items, r)
		}
		if len(rows) < in.Limit {
			return out, nil
		}
		in.AfterID = rows[len(rows)-1].ID
		if round == trashScanRounds-1 {
			out.Next = in.AfterID
		}
	}
	return out, nil
}

// trashRef is a path of a repository a trash decision is made on.
type trashRef struct {
	repo items.RepoRef
	path string
}

// trashVisible decides the visibility rule of R-STOR-022 for each ref: `deploy` or `manage` on its path.
func (s *Service) trashVisible(ctx context.Context, c Caller, refs []trashRef) ([]bool, error) {
	return s.trashEither(ctx, c, refs, authz.Deploy, authz.Manage)
}

// trashEither decides for each ref whether the caller holds one of two actions on its path, one decision of many paths per repository
// and action; the second is asked only where the first is refused.
func (s *Service) trashEither(ctx context.Context, c Caller, refs []trashRef, first, second authz.Action) ([]bool, error) {
	ok, err := s.trashAllowed(ctx, c, refs, first)
	if err != nil {
		return nil, err
	}
	var rest []int
	for i, allowed := range ok {
		if !allowed {
			rest = append(rest, i)
		}
	}
	if len(rest) == 0 {
		return ok, nil
	}
	sub := make([]trashRef, len(rest))
	for j, i := range rest {
		sub[j] = refs[i]
	}
	other, err := s.trashAllowed(ctx, c, sub, second)
	if err != nil {
		return nil, err
	}
	for j, i := range rest {
		ok[i] = other[j]
	}
	return ok, nil
}

// trashAllowed decides one action on each ref's path, as a write of the live item would be decided, on the coordinate the repository's
// format gives it. A repository that is gone or no longer known allows nothing.
func (s *Service) trashAllowed(ctx context.Context, c Caller, refs []trashRef, a authz.Action) ([]bool, error) {
	out := make([]bool, len(refs))
	byRepo := map[int64][]int{}
	var order []int64
	for i, r := range refs {
		if _, ok := byRepo[r.repo.ID]; !ok {
			order = append(order, r.repo.ID)
		}
		byRepo[r.repo.ID] = append(byRepo[r.repo.ID], i)
	}
	for _, id := range order {
		at := byRepo[id]
		repo, err := s.repos.ByID(ctx, id)
		switch {
		case errs.KindOf(err) == errs.NotFound:
			continue
		case err != nil:
			return nil, err
		}
		if k, ok := c.Access.(knower); ok {
			if err := k.Know(ctx, repo.Name); err != nil {
				return nil, err
			}
		}
		paths := make([]string, len(at))
		for j, i := range at {
			paths[j] = refs[i].path
		}
		allowed, err := c.Access.PathsAllowed(ctx, authz.Coordinate{Repository: repo.Name, Kind: authz.KindWrite}, a, paths, s.classifier(repo))
		if err != nil {
			return nil, err
		}
		for j, i := range at {
			out[i] = j < len(allowed) && allowed[j]
		}
	}
	return out, nil
}

// TrashRestoreRequest is a restore (POST /api/v1/trash-can/restorations): what it takes, and whether a live file at a unit's path is
// replaced.
type TrashRestoreRequest struct {
	Selection items.TrashSelection `json:"selection"`
	Overwrite bool                 `json:"overwrite,omitempty"`
}

// TrashOutcome is the answer of a restore: its result, or the job that runs it.
type TrashOutcome struct {
	Result items.RestoreResult
	Job    items.DeleteResult
}

// RestoreTrash implements the restore of R-STOR-023: the selection is cut into units, every path is decided (`deploy` and `delete`; a
// refusal answers 403 and changes nothing), each repository's include and exclude patterns and quota admit its units, a unit that gives
// its repository a package name's first version again passes the shadowing check, and the item store restores the units in one
// transaction, each whole or skipped with a code, one of a package that has other owners among them (R-AUTHZ-018). Above storage.delete.max_sync_items files, and on a replica that contacts no upstream
// where the check has to ask one (Q-ARCH-33160), it queues the job `trash-restore` (202), which decides every batch again.
func (s *Service) RestoreTrash(ctx context.Context, c Caller, req TrashRestoreRequest) (TrashOutcome, error) {
	store, err := s.trashStore()
	if err != nil {
		return TrashOutcome{}, err
	}
	plan, err := s.planTrash(ctx, c, store, req.Selection, s.mayRestore)
	if err != nil {
		return TrashOutcome{}, err
	}
	if err := s.refuseWrite(ctx); err != nil {
		return TrashOutcome{}, err
	}
	if plan.Items > store.MaxSyncItems() {
		job, err := s.enqueueRestore(ctx, c, store, req, plan)
		return TrashOutcome{Job: job}, err
	}
	res, err := s.runRestore(ctx, c, store, req, plan.Units, nil, "", nil)
	if errs.IsUpstreamElsewhere(err) {
		job, err := s.enqueueRestore(ctx, c, store, req, plan)
		return TrashOutcome{Job: job}, err
	}
	return TrashOutcome{Result: res}, err
}

// trashRight decides what an operation needs on each ref's path; it returns the action refused there, "" where the operation is allowed.
type trashRight func(ctx context.Context, c Caller, refs []trashRef) ([]authz.Action, error)

// mayRestore is the permission of a restore (R-STOR-023): `deploy` and `delete`.
func (s *Service) mayRestore(ctx context.Context, c Caller, refs []trashRef) ([]authz.Action, error) {
	refused := make([]authz.Action, len(refs))
	for _, a := range []authz.Action{authz.Deploy, authz.Delete} {
		ok, err := s.trashAllowed(ctx, c, refs, a)
		if err != nil {
			return nil, err
		}
		for i, allowed := range ok {
			if !allowed && refused[i] == "" {
				refused[i] = a
			}
		}
	}
	return refused, nil
}

// mayRemove is the permission of a permanent removal (R-STOR-023): `delete` or `manage`.
func (s *Service) mayRemove(ctx context.Context, c Caller, refs []trashRef) ([]authz.Action, error) {
	ok, err := s.trashEither(ctx, c, refs, authz.Delete, authz.Manage)
	if err != nil {
		return nil, err
	}
	refused := make([]authz.Action, len(refs))
	for i, allowed := range ok {
		if !allowed {
			refused[i] = authz.Delete
		}
	}
	return refused, nil
}

// planTrash cuts the selection into the units the caller may take; a selection that names nothing in the trash can, or nothing but what
// lies in a repository the caller cannot see, is the 404 of a missing entry.
func (s *Service) planTrash(ctx context.Context, c Caller, store TrashStore, sel items.TrashSelection, right trashRight) (items.TrashPlan, error) {
	plan, err := store.PlanTrash(ctx, sel)
	if err != nil {
		return items.TrashPlan{}, err
	}
	units, err := s.decideTrash(ctx, c, plan.Units, right)
	if err != nil {
		return items.TrashPlan{}, err
	}
	if len(units) == 0 {
		return items.TrashPlan{}, nothingInTrash()
	}
	out := items.TrashPlan{Units: units}
	for _, u := range units {
		out.Items += len(u.Files)
	}
	return out, nil
}

// nothingInTrash is the one answer for an entry that is not in the trash can and for one the caller may not know of.
func nothingInTrash() error {
	return errs.E(errs.NotFound, errs.CodeNotFound, "Nothing in the trash can matches the request.")
}

// decideTrash decides the right on every file of the units. A unit it refuses in a repository the caller cannot see is left out, as an
// unknown id is (Q-STOR-868); any other refused unit refuses the whole request with 403, naming the deletion's repository and never the
// refused entry, and is recorded once, for the first file the action was refused on.
func (s *Service) decideTrash(ctx context.Context, c Caller, units []items.TrashUnit, right trashRight) ([]items.TrashUnit, error) {
	var refs []trashRef
	for _, u := range units {
		refs = append(refs, trashRefs(u)...)
	}
	actions, err := right(ctx, c, refs)
	if err != nil {
		return nil, err
	}
	refused := make([]authz.Action, len(units)) // the first action refused on a file of the unit
	first := make([]trashRef, len(units))       // that file
	var asked []trashRef
	at := 0
	for i, u := range units {
		for j, a := range actions[at : at+len(u.Files)] {
			if refused[i] == "" && a != "" {
				refused[i], first[i] = a, refs[at+j]
			}
		}
		if refused[i] != "" {
			asked = append(asked, refs[at:at+len(u.Files)]...)
		}
		at += len(u.Files)
	}
	if len(asked) == 0 {
		return units, nil
	}
	listed, err := s.trashVisible(ctx, c, asked)
	if err != nil {
		return nil, err
	}
	sees := map[int64]bool{} // whether the caller sees a repository of which it holds nothing on the paths asked about
	var kept []items.TrashUnit
	at = 0
	for i, u := range units {
		if refused[i] == "" {
			kept = append(kept, u)
			continue
		}
		known := slices.Contains(listed[at:at+len(u.Files)], true)
		at += len(u.Files)
		if !known {
			seen, ok := sees[u.Repo.ID]
			if !ok {
				if seen, err = s.seesTrashed(ctx, c, trashRefs(u)[0]); err != nil {
					return nil, err
				}
				sees[u.Repo.ID] = seen
			}
			known = seen
		}
		if known {
			s.recordRefused(ctx, c, first[i], refused[i])
			return nil, errs.E(errs.Forbidden, errs.CodeForbidden,
				"The action "+string(refused[i])+" is not permitted on every entry the request names in "+u.Repo.Name.String()+".")
		}
	}
	return kept, nil
}

func trashRefs(u items.TrashUnit) []trashRef {
	refs := make([]trashRef, len(u.Files))
	for i, f := range u.Files {
		refs[i] = trashRef{repo: u.Repo, path: f.Path}
	}
	return refs
}

// recordRefused records the refusal of an action on a trashed file, as Decide records it (R-AUTHZ-029): the caller is answered 403 after
// questions that leave no record. The decision itself is not used.
func (s *Service) recordRefused(ctx context.Context, c Caller, ref trashRef, a authz.Action) {
	if repo, err := s.repos.ByID(ctx, ref.repo.ID); err == nil {
		c.Access.Decide(ctx, coordinate(repo.Name, ref.path, s.classify(repo, ref.path, false), authz.KindWrite, a))
	}
}

// seesTrashed reports whether the caller may know the repository of a trashed file ([Caller.mayKnow]); one that is gone is not there.
func (s *Service) seesTrashed(ctx context.Context, c Caller, ref trashRef) (bool, error) {
	repo, err := s.repos.ByID(ctx, ref.repo.ID)
	if err == nil {
		_, err = c.writesOrKnows(ctx, coordinate(repo.Name, ref.path, s.classify(repo, ref.path, false), authz.KindWrite, authz.Deploy))
	}
	if errs.KindOf(err) == errs.NotFound {
		return false, nil
	}
	return err == nil, err
}

// runRestore admits the units and restores them in one transaction; hold, when set, runs first in it (a job's credential). refused are the
// names the shadowing check refused earlier in the attempt of a job (shadowTrash), nil for a request.
func (s *Service) runRestore(ctx context.Context, c Caller, store TrashStore, req TrashRestoreRequest, units []items.TrashUnit,
	hold func(context.Context, meta.Tx) error, job string, refused map[nameOf]ShadowResult,
) (items.RestoreResult, error) {
	allowed, msgs, err := s.admitTrash(ctx, units)
	if err != nil {
		return items.RestoreResult{}, err
	}
	checked, err := s.shadowTrash(ctx, c, store, allowed, refused)
	if err != nil {
		return items.RestoreResult{}, err
	}
	allowed = checked.allowed
	msgs = append(msgs, checked.skipped...)
	res := items.RestoreResult{Messages: []items.CopyMessage{}}
	for _, m := range msgs {
		res.Messages = append(res.Messages, m)
		res.Skipped++
	}
	if len(allowed) == 0 {
		return res, nil
	}
	spec := items.RestoreSpec{
		Units: allowed, Overwrite: req.Overwrite, Shadow: checked.shadow, Claims: checked.claims, Actor: c.Actor, Source: c.Source, Endpoint: c.Subject.Endpoint,
		Job: job, Extra: hold,
	}
	if s.formats != nil {
		asked, err := s.trashRemovals(ctx, c, allowed)
		if err != nil {
			return items.RestoreResult{}, err
		}
		spec.Owners = func(ctx context.Context, tx meta.Tx, repo items.RepoRef, paths []string) (items.CheckedOwners, error) {
			return s.formats.CheckRestore(ctx, tx, asked(repo, paths))
		}
	}
	out, err := store.Restore(ctx, spec)
	if err != nil {
		return items.RestoreResult{}, err
	}
	res.Add(out)
	return res, nil
}

// admitTrash applies each repository's include and exclude patterns and its quota to the units (R-REPO-005, R-STOR-029): what lies in
// the trash counts toward no quota, so a restore is admitted as an upload of its bytes is. A unit refused is skipped whole.
func (s *Service) admitTrash(ctx context.Context, units []items.TrashUnit) ([]items.TrashUnit, []items.CopyMessage, error) {
	repos := map[int64]repository.Repository{}
	admitted := map[int64]int64{}
	var allowed []items.TrashUnit
	var msgs []items.CopyMessage
	for _, u := range units {
		repo, ok := repos[u.Repo.ID]
		if !ok {
			var err error
			if repo, err = s.repos.ByID(ctx, u.Repo.ID); err != nil {
				return nil, nil, err
			}
			repos[u.Repo.ID] = repo
		}
		var size int64
		refused := false
		for _, f := range u.Files {
			size += f.Size
			if !refused && !admits(repo, f.Path, false, s.classify(repo, f.Path, false)) {
				msgs = append(msgs, trashSkipped(u, f.Path, errs.CodeNotAdmitted,
					"The path is not admitted by the include and exclude patterns of "+repo.Name.String()+".")...)
				refused = true
			}
		}
		if refused {
			continue
		}
		if size > 0 {
			if err := s.quota.Admit(ctx, repository.QuotaTarget(repo), admitted[u.Repo.ID]+size); err != nil {
				msgs = append(msgs, trashSkipped(u, u.Files[0].Path, errs.CodeQuotaExceeded, "A storage quota of the repository does not admit the restore.")...)
				continue
			}
		}
		admitted[u.Repo.ID] += size
		allowed = append(allowed, u)
	}
	return allowed, msgs, nil
}

// shadowedTrash is what shadowTrash decided: the units that may come back, by their Key what a restore records of a name's shadowing and
// what the unit claims, and a message per file of a skipped unit.
type shadowedTrash struct {
	allowed []items.TrashUnit
	shadow  map[string]items.ShadowNote
	claims  map[string]items.RestoreClaim
	skipped []items.CopyMessage
}

// shadowTrash runs the shadowing check of R-REPO-048 for every unit that gives its local repository, whose format holds claims, the first
// version of a package name again, or the first one that is the repository's own while it holds none but an upstream's (R-STOR-023), once
// per name and origin, with the caller in the publisher's place and the path of the first file of the name's first unit (Q-STOR-8240); the
// name is the unit's or its files' version's (items.TrashUnit.Name). A name the check refuses skips its units; a unit that passes carries
// what the restore records and the claim of its name, which the routing makes for the repository's own and confirms for every one against
// what the check read (R-REPO-023). refused keeps the names the check refused for the later batches of a job's attempt, which skip their
// units with the first answer and ask nothing (Q-STOR-8300); nil for a request, whose units are all here.
func (s *Service) shadowTrash(ctx context.Context, c Caller, store TrashStore, units []items.TrashUnit, refused map[nameOf]ShadowResult) (shadowedTrash, error) {
	names := map[int64][]string{}
	repos := map[int64]repository.Repository{}
	for _, u := range units {
		if u.Name() == "" || u.Repo.Class != string(repository.Local) {
			continue
		}
		if _, ok := repos[u.Repo.ID]; !ok {
			repo, err := s.repos.ByID(ctx, u.Repo.ID)
			if err != nil {
				return shadowedTrash{}, err
			}
			repos[u.Repo.ID] = repo
		}
		if s.facts(repos[u.Repo.ID]).Claims {
			names[u.Repo.ID] = append(names[u.Repo.ID], u.Name())
		}
	}
	if len(names) == 0 {
		return shadowedTrash{allowed: units}, nil
	}
	seam, ok := s.formats.(CopyShadowing)
	if !ok {
		return shadowedTrash{}, errs.E(errs.Internal, errs.CodeInternal, "The shadowing check of a restore is not wired on this replica; the restore is refused.")
	}
	live := map[int64]map[string]items.LiveVersions{}
	for id, ns := range names {
		l, err := store.LivePackages(ctx, id, ns)
		if err != nil {
			return shadowedTrash{}, err
		}
		live[id] = l
	}
	checked := map[nameOf]ShadowResult{}
	maps.Copy(checked, refused)
	out := shadowedTrash{shadow: map[string]items.ShadowNote{}, claims: map[string]items.RestoreClaim{}}
	for _, u := range units {
		repo, claims := repos[u.Repo.ID]
		name := u.Name()
		held, own := live[u.Repo.ID][name], u.RestoresOwn()
		if !claims || name == "" || held.Own || held.Held && !own || !s.facts(repo).Claims {
			out.allowed = append(out.allowed, u)
			continue
		}
		key := nameOf{name: u.Repo.Name.String() + "/" + name, origin: u.NameOrigin()}
		res, ok := checked[key]
		if !ok {
			var err error
			if res, err = seam.CopyShadowCheck(ctx, repo, c.Access.Index(), c.Subject, name, u.Files[0].Path, key.origin); err != nil {
				return shadowedTrash{}, err
			}
			checked[key] = res
			if !res.Proceed && refused != nil {
				refused[key] = res
			}
		}
		if !res.Proceed {
			code, text := errs.CodeShadowCheckUnavailable, "Whether a remote repository serves "+name+" could not be determined; retry later."
			if e, ok := errs.As(res.Refusal); ok {
				code, text = e.Code, e.Detail
			}
			out.skipped = append(out.skipped, trashSkipped(u, u.Files[0].Path, code, text)...)
			continue
		}
		if len(res.Shadowed) > 0 || res.Undetermined {
			out.shadow[u.Key] = items.ShadowNote{Package: name, Shadowed: res.Shadowed, Undetermined: res.Undetermined, InFront: res.InFront}
		}
		out.claims[u.Key] = items.RestoreClaim{Repo: repo, Package: name, Origin: key.origin, Basis: res.Basis}
		out.allowed = append(out.allowed, u)
	}
	return out, nil
}

// trashSkipped reports a unit skipped before the transaction: the file the reason concerns with the code, every other file with it.
func trashSkipped(u items.TrashUnit, path, code, text string) []items.CopyMessage {
	msgs := []items.CopyMessage{{Level: "error", Path: path, Code: code, Text: text}}
	for _, f := range u.Files {
		if f.Path != path {
			msgs = append(msgs, items.CopyMessage{Level: "error", Path: f.Path, Code: code, Text: "Not restored: " + path + " of the same unit was skipped."})
		}
	}
	return msgs
}

// PurgeTrash implements the permanent removal of R-STOR-023 (DELETE /api/v1/trash-can/items): every file of the units needs `delete` or
// `manage` on its path and its package's ownership (R-AUTHZ-018), and a refused one refuses the request with 403 before anything is
// removed; each later transaction of the store asks for the owners again ([items.PurgeSpec.Check]). It returns the files removed.
func (s *Service) PurgeTrash(ctx context.Context, c Caller, sel items.TrashSelection) (int, error) {
	store, err := s.trashStore()
	if err != nil {
		return 0, err
	}
	plan, err := s.planTrash(ctx, c, store, sel, s.mayRemove)
	if err != nil {
		return 0, err
	}
	if err := s.refuseWrite(ctx); err != nil {
		return 0, err
	}
	spec := items.PurgeSpec{Units: plan.Units, Actor: c.Actor, Source: c.Source, Endpoint: c.Subject.Endpoint}
	if s.formats != nil {
		asked, err := s.trashRemovals(ctx, c, plan.Units)
		if err != nil {
			return 0, err
		}
		spec.Check = func(ctx context.Context, tx meta.Tx, repo items.RepoRef, paths []string) error {
			return s.formats.CheckRemoval(ctx, tx, asked(repo, paths))
		}
	}
	return store.PurgeTrash(ctx, spec)
}

// EmptyTrash queues the job `trash-purge`, which removes every entry of every repository for good (POST /api/v1/trash-can/purge); the
// operation's permission (a system administrator) is decided by the route.
func (s *Service) EmptyTrash(ctx context.Context, c Caller) (items.DeleteResult, error) {
	store, err := s.trashStore()
	if err != nil {
		return items.DeleteResult{}, err
	}
	if err := s.refuseWrite(ctx); err != nil {
		return items.DeleteResult{}, err
	}
	return store.EnqueueJob(ctx, jobs.EnqueueSpec{
		Kind: items.TrashPurgeJobKind, DedupKey: items.TrashPurgeJobKind, TargetKind: "trash-can", TargetKey: "all",
		CreatedBy: principal.IDOrEmpty(c.Actor.ID),
	})
}

// TrashJobArgs are the arguments of the job `trash-restore`: the request, the actor of its events, and the subject that asked, decided
// again on every batch.
type TrashJobArgs struct {
	Request TrashRestoreRequest `json:"request"`
	Actor   audit.Actor         `json:"actor"`
	Subject json.RawMessage     `json:"subject"`
}

// enqueueRestore queues the job of a restore that is large or has to ask an upstream elsewhere; the same request of the same caller is answered with the job that runs, any other gets
// a job of its own (Q-STOR-867). The job carries of an id selection only what the caller's plan holds, so an id it was told nothing of
// does not show in how the job ends either.
func (s *Service) enqueueRestore(ctx context.Context, c Caller, store TrashStore, req TrashRestoreRequest, plan items.TrashPlan) (items.DeleteResult, error) {
	subject, err := json.Marshal(c.Access.JobSubject())
	if err != nil {
		return items.DeleteResult{}, err
	}
	asked := req
	asked.Selection.IDs = slices.Compact(slices.Sorted(slices.Values(req.Selection.IDs)))
	key, err := jobs.RequestKey(items.TrashJobKind, asked, json.RawMessage(subject))
	if err != nil {
		return items.DeleteResult{}, err
	}
	target := selectionTarget(asked.Selection)
	req.Selection.IDs = heldIDs(req.Selection.IDs, plan.Units)
	return store.EnqueueJob(ctx, jobs.EnqueueSpec{
		Kind: items.TrashJobKind, DedupKey: key,
		Args:       TrashJobArgs{Request: req, Actor: c.Actor, Subject: subject},
		TargetKind: "trash-can", TargetKey: target, CreatedBy: principal.IDOrEmpty(c.Actor.ID),
	})
}

// heldIDs are those of ids that name a file of the units.
func heldIDs(ids []int64, units []items.TrashUnit) []int64 {
	held := map[int64]bool{}
	for _, u := range units {
		for _, f := range u.Files {
			held[f.ID] = true
		}
	}
	var out []int64
	for _, id := range ids {
		if held[id] {
			out = append(out, id)
		}
	}
	return out
}

// selectionTarget names a selection, its ids sorted, for a person who reads the job; a long list of ids is cut.
func selectionTarget(sel items.TrashSelection) string {
	switch {
	case sel.Operation != "":
		return "operation:" + sel.Operation
	case len(sel.IDs) > 0:
		parts := make([]string, len(sel.IDs))
		for i, id := range sel.IDs {
			parts[i] = strconv.FormatInt(id, 10)
		}
		key := "ids:" + strings.Join(parts, ",")
		if len(key) > 200 {
			key = key[:200]
		}
		return key
	default:
		return fmt.Sprintf("path:%d:%s", sel.RepoID, sel.Path)
	}
}

// TrashJobAccess begins the decisions of one attempt of the restore job for the subject it carries, on the index installed now; the
// composition root binds the entry points' (edge.Begin).
type TrashJobAccess = CopyJobAccess

// RestoreJob returns the handler of the job `trash-restore` (R-STOR-023): every attempt reads what the subject that asked holds now,
// plans the units again and restores them in batches of storage.delete.batch_size files, each decided again on that standing in a
// transaction of its own that holds the subject's credential. A unit restored before is no longer in the trash can, so a repeated
// attempt continues where the last one stopped. A refusal or a withdrawn credential ends the job without a further attempt, and so does a
// caller who sees none of the repositories any more; a selection that names nothing any more ends it as done.
func (s *Service) RestoreJob(begin TrashJobAccess, st Standings) jobs.Handler {
	return func(ctx context.Context, run *jobs.Run) error {
		var a TrashJobArgs
		if err := json.Unmarshal(run.Args, &a); err != nil {
			return jobs.Permanent(fmt.Errorf("trash-restore: arguments: %w", err))
		}
		var j authz.JobSubject
		if len(a.Subject) == 0 || json.Unmarshal(a.Subject, &j) != nil {
			return jobs.Permanent(errors.New("trash-restore: the job names no subject that asked for it; it restores nothing"))
		}
		res, err := s.runRestoreJob(ctx, run.ID, run, a, j, begin, st)
		if err != nil {
			if endsRestore(err) {
				return jobs.Permanent(err)
			}
			return err
		}
		return run.SetResult(res)
	}
}

// endsRestore reports a refusal of the whole job: the subject may not do it any more, or what it asks for cannot be done.
func endsRestore(err error) bool {
	switch errs.KindOf(err) {
	case errs.Forbidden, errs.Unauthenticated, errs.Unprocessable, errs.Invalid:
		return true
	}
	return false
}

// progressWriter is the part of a job's run handle an attempt writes its progress to. *jobs.Run implements it.
type progressWriter interface {
	SaveProgress(ctx context.Context, done, total int64, unit jobs.Unit) error
}

var _ progressWriter = (*jobs.Run)(nil)

// runRestoreJob is one attempt of the job. The units of a batch that fails are restored one by one, so that a unit that cannot come back
// stays alone; the attempt goes on and fails at its end, and the next one tries what is left. A name the shadowing check refused stays
// refused for the attempt: its entries in later batches are skipped with the first answer (Q-STOR-8300).
func (s *Service) runRestoreJob(ctx context.Context, job string, run progressWriter, a TrashJobArgs, j authz.JobSubject, begin TrashJobAccess, st Standings,
) (items.RestoreResult, error) {
	store, err := s.trashStore()
	if err != nil {
		return items.RestoreResult{}, jobs.Permanent(err)
	}
	plan, err := store.PlanTrash(ctx, a.Request.Selection)
	if err != nil || len(plan.Units) == 0 {
		return items.RestoreResult{Messages: []items.CopyMessage{}}, err
	}
	now, err := st.Standing(ctx, j)
	if err != nil {
		return items.RestoreResult{}, err
	}
	sub := j.Subject(now)
	var names []qname.Repo
	known := map[int64]bool{}
	for _, u := range plan.Units {
		if !known[u.Repo.ID] {
			known[u.Repo.ID] = true
			names = append(names, u.Repo.Name)
		}
	}
	acc, err := begin(ctx, sub, names...)
	if err != nil {
		return items.RestoreResult{}, err
	}
	c := Caller{Access: acc, Subject: sub, Actor: a.Actor}
	hold := func(ctx context.Context, tx meta.Tx) error { return st.Hold(ctx, tx, j) }
	res := items.RestoreResult{Messages: []items.CopyMessage{}}
	batch, done, alone := store.BatchSize(), 0, 0 // the units before alone are restored one by one
	seen, refused := false, map[nameOf]ShadowResult{}
	var failed jobs.Failures
	for i := 0; i < len(plan.Units); {
		if err := ctx.Err(); err != nil {
			return items.RestoreResult{}, context.Cause(ctx)
		}
		n, end := 0, i
		for end < len(plan.Units) && (n == 0 || (i >= alone && n+len(plan.Units[end].Files) <= batch)) {
			n += len(plan.Units[end].Files)
			end++
		}
		part, err := s.decideTrash(ctx, c, plan.Units[i:end], s.mayRestore)
		if err != nil {
			return items.RestoreResult{}, err
		}
		if len(part) == 0 { // the caller lost sight of the repository since it asked
			done, i = done+n, end
			continue
		}
		seen = true
		out, err := s.runRestore(ctx, c, store, a.Request, part, hold, job, refused)
		if err != nil && len(part) > 1 && ctx.Err() == nil && !endsRestore(err) {
			alone = end
			continue
		}
		if err != nil && (endsRestore(err) || !failed.Add(ctx, fmt.Errorf("%s in %s: %w", part[0].Files[0].Path, part[0].Repo.Name, err))) {
			return items.RestoreResult{}, err
		}
		res.Add(out)
		done += n
		if err := run.SaveProgress(ctx, int64(done), int64(plan.Items), jobs.UnitItems); err != nil {
			return items.RestoreResult{}, err
		}
		i = end
	}
	if !seen {
		return items.RestoreResult{}, jobs.Permanent(nothingInTrash())
	}
	return res, failed.Err()
}
