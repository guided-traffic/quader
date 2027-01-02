package items

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The trash can's listing, restore and permanent removal (storage.md R-STOR-023, Q-STOR-747, Q-STOR-748, Q-STOR-767). What a request
// names (a deletion, entries, a path) is cut into units ([Store.PlanTrash]): the files of one deletion that belong to one package, or one
// file of no package. A restore brings each unit back where it was, in a savepoint of its own, or skips it whole with a code
// ([Store.Restore]); a permanent removal purges whole units ([Store.PurgeTrash]). The generic layer decides the permissions before.

// The per-unit codes of a restore (R-STOR-023).
const (
	// RestoreOccupied: a live file holds a path of the unit and overwrite is false.
	RestoreOccupied = CopyExists
	// RestoreTypeConflict: a folder holds a file's path, or a file a path a folder of the unit needs.
	RestoreTypeConflict = CopyTypeConflict
	// RestoreRepublished: the unit's version was published again while it lay in the trash.
	RestoreRepublished = "version_republished"
	// RestoreGone: the unit left the trash (restored or removed) while the request ran.
	RestoreGone = "not_in_trash"
)

// TrashJobKind restores the units of a request above storage.delete.max_sync_items items (R-STOR-023); the generic layer runs it
// (files.Service.RestoreJob) and decides every batch again. TrashPurgeJobKind empties the whole trash can (POST
// /api/v1/trash-can/purge).
const (
	TrashJobKind      = "trash-restore"
	TrashPurgeJobKind = "trash-purge"
)

// TrashJobSpec is the registration of both kinds: a restore is exclusive per request and caller (jobs.RequestKey, Q-STOR-867), emptying
// the trash can is one job for everybody, so the same request queued twice answers with the job that runs.
func TrashJobSpec(h jobs.Handler) jobs.KindSpec {
	return jobs.KindSpec{Handler: h, DedupMode: jobs.Exclusive}
}

// TrashSelection names what a restore or a permanent removal takes (R-STOR-023): one deletion, trash entries by id, or the entries of
// one repository at a path and below it. Exactly one is set.
type TrashSelection struct {
	Operation string  `json:"operation,omitempty"`
	IDs       []int64 `json:"ids,omitempty"`
	RepoID    int64   `json:"repoId,omitempty"`
	Path      string  `json:"path,omitempty"`
}

// TrashFile is one trashed file of a unit.
type TrashFile struct {
	ID        int64
	Path      string
	SHA256    []byte
	Size      int64
	Version   int64
	Generated bool
	// OwnVersion says that the file belongs to a version that is no upstream's (package_versions.upstream).
	OwnVersion bool
	// Package is the package of the version the file belongs to, "" for a file of no version.
	Package string
	// Operation is the deletion the file lies in: the unit's, but for a unit the replay completed from others (withNamed).
	Operation string
}

// TrashUnit is what a restore or a permanent removal takes whole or not at all (Q-STOR-767): the files of one deletion that belong to one
// package, which a format's cascade put there together (an image's tag, its manifest and its children), or one file of no package.
type TrashUnit struct {
	// Key names the unit in messages: "<operation>/<package>" or "<operation>/<path>".
	Key       string
	Repo      RepoRef
	Operation string
	// Package is the package the files were grouped by, "" for a unit of one file; Name is the one the unit brings back.
	Package string
	Files   []TrashFile
}

// Name is the package name the unit brings back: the one its files were grouped by, else the one of the version a file belongs to. A
// format whose files are fetched one by one has units of single files, which no name groups. "" for a file of no package.
func (u TrashUnit) Name() string {
	if u.Package != "" {
		return u.Package
	}
	for _, f := range u.Files {
		if f.Package != "" {
			return f.Package
		}
	}
	return ""
}

// RestoresOwn reports whether the unit brings back a version that is the repository's own, no upstream's a copy had brought (R-REPO-048).
func (u TrashUnit) RestoresOwn() bool {
	return slices.ContainsFunc(u.Files, func(f TrashFile) bool { return f.OwnVersion })
}

// NameOrigin is whose name the unit brings back: the repository's own, or an upstream's (R-REPO-023).
func (u TrashUnit) NameOrigin() repository.NameOrigin {
	if u.RestoresOwn() {
		return repository.OwnName
	}
	return repository.FetchedName
}

// TrashPlan is a request's units in the order of their deletion and path.
type TrashPlan struct {
	Units []TrashUnit
	// Items counts their files, the measure storage.delete.max_sync_items bounds.
	Items int
}

// maxTrashSeeds bounds the entries one selection reads before it is cut into units.
const maxTrashSeeds = 100000

// PlanTrash cuts what sel names into units: the deletions it touches are read whole, and a unit is taken when the selection names one of
// its files (every unit of a deletion named by its id).
func (s *Store) PlanTrash(ctx context.Context, sel TrashSelection) (TrashPlan, error) {
	var plan TrashPlan
	err := s.read(ctx, func(qs *q.Queries) error {
		plan = TrashPlan{}
		ops, seeds, err := trashSeeds(ctx, qs, sel)
		if err != nil || len(ops) == 0 {
			return err
		}
		repos, err := qs.TrashOperationRepos(ctx, ops)
		if err != nil {
			return err
		}
		repoOf := make(map[string]RepoRef, len(repos))
		for _, r := range repos {
			repoOf[r.ID] = RepoRef{ID: r.RepoID, Name: qname.Repo{Project: r.ProjectKey, Key: r.RepoKey}, Class: r.Class, Format: r.Format}
		}
		files, err := qs.TrashedFilesOfOperations(ctx, ops)
		if err != nil {
			return err
		}
		plan = s.cutUnits(files, repoOf, seeds)
		return nil
	})
	return plan, err
}

// trashSeeds reads the operations a selection touches and, unless it names a whole operation, the files it names.
func trashSeeds(ctx context.Context, qs *q.Queries, sel TrashSelection) ([]string, map[int64]bool, error) {
	if sel.Operation != "" {
		return []string{sel.Operation}, nil, nil
	}
	if len(sel.IDs) == 0 && (sel.RepoID == 0 || sel.Path == "") {
		return nil, nil, errs.E(errs.Invalid, errs.CodeValidation, "Name a deletion (operationId), trash entries (ids) or a repository and a path.",
			errs.WithFields(errs.InvalidValue("/operationId", errs.ReasonExactlyOne, "name a deletion, trash entries or a repository and a path")))
	}
	ids := sel.IDs
	if ids == nil {
		ids = []int64{} // an empty array, never NULL: the statement asks for its cardinality
	}
	rows, err := qs.TrashedSeeds(ctx, q.TrashedSeedsParams{Ids: ids, RepoID: sel.RepoID, Path: sel.Path, RowLimit: maxTrashSeeds})
	if err != nil {
		return nil, nil, err
	}
	seeds := make(map[int64]bool, len(rows))
	var ops []string
	seen := map[string]bool{}
	for _, r := range rows {
		seeds[r.ID] = true
		if !seen[r.Operation] {
			seen[r.Operation] = true
			ops = append(ops, r.Operation)
		}
	}
	return ops, seeds, nil
}

// cutUnits groups the files of the operations by unit and keeps the units seeds names one file of (all of them for nil seeds).
func (s *Store) cutUnits(files []q.TrashedFilesOfOperationsRow, repoOf map[string]RepoRef, seeds map[int64]bool) TrashPlan {
	var plan TrashPlan
	index := map[string]int{}
	taken := map[string]bool{}
	for _, f := range files {
		repo, ok := repoOf[f.Operation]
		if !ok {
			continue // a repository being deleted: its own deletion removes the rest
		}
		pkg := ""
		if s.units != nil {
			pkg = s.units(repo.Format, f.Path).Package
		}
		key := f.Operation + "/" + f.Path
		if pkg != "" {
			key = f.Operation + "/" + pkg
		}
		i, ok := index[key]
		if !ok {
			i = len(plan.Units)
			index[key] = i
			plan.Units = append(plan.Units, TrashUnit{Key: key, Repo: repo, Operation: f.Operation, Package: pkg})
		}
		plan.Units[i].Files = append(plan.Units[i].Files, TrashFile{
			ID: f.ID, Path: f.Path, SHA256: f.BlobSha256, Size: f.Size, Version: f.VersionID, Generated: f.Generated, OwnVersion: f.OwnVersion, Package: f.Package,
			Operation: f.Operation,
		})
		if seeds == nil || seeds[f.ID] {
			taken[key] = true
		}
	}
	kept := plan.Units[:0]
	for _, u := range plan.Units {
		if taken[u.Key] {
			kept = append(kept, u)
			plan.Items += len(u.Files)
		}
	}
	plan.Units = kept
	return plan
}

// RestoredEvent is what a storage hook learns of files a restore brought back (R-STOR-023), in the restoring transaction, once per unit.
type RestoredEvent struct {
	Repo  RepoRef
	Items []Removed
	// Operation is the deletion the files came back from.
	Operation string
	// Actor is the principal id behind the restore, "" for none.
	Actor  string
	By     audit.Actor
	Source audit.Source
	// Endpoint names the door the restore came through, "" for a job.
	Endpoint string
	// Replay marks a restore a backup's replay repeats: the source made it, so the hook refuses nothing of the format's own.
	Replay bool
	// Claim is what the unit claims, nil for a unit whose name was not checked.
	Claim *RestoreClaim
}

// RestoreClaim is a restored unit's claim of its package name (R-STOR-023, R-REPO-023): the repository the unit comes back to, the name,
// whose name the unit brings, and the membership the shadowing check read, which the claim's pre-commit step confirms
// (repository.Routing.AutoClaim).
type RestoreClaim struct {
	Repo    repository.Repository
	Package string
	Origin  repository.NameOrigin
	Basis   repository.ShadowBasis
	// Created is set by the hook whose claim the restore's transaction made (R-REPO-023).
	Created bool
}

// Restorer is an optional interface of [Hooks]: OnItemsRestored runs in a restore's transaction after the files and their version rows
// are live again (the format's formats.ItemsRestorer). An error of kind Conflict, Unprocessable, Forbidden or Invalid refuses the unit
// with its code; any other error rolls the transaction back, and the job goes on with the other units (Q-STOR-859). internal/formathost
// implements it.
type Restorer interface {
	OnItemsRestored(ctx context.Context, tx meta.Tx, e RestoredEvent) error
}

// RestorerOf hands a restore through a wrapper of [Hooks]: the wrapped hooks' Restorer, or one that does nothing.
func RestorerOf(inner Hooks) Restorer {
	if r, ok := inner.(Restorer); ok {
		return r
	}
	return noRestorer{}
}

type noRestorer struct{}

func (noRestorer) OnItemsRestored(context.Context, meta.Tx, RestoredEvent) error { return nil }

// OwnersCheck asks in the transaction of a restore, for the files at paths of one repository, whether its caller may change the packages
// they belong to (authorization.md R-AUTHZ-018). An error is a question that could not be asked and ends the transaction.
type OwnersCheck func(ctx context.Context, tx meta.Tx, repo RepoRef, paths []string) (CheckedOwners, error)

// CheckedOwners is the answer of an [OwnersCheck].
type CheckedOwners struct {
	// Refused holds by path the refusal of every file whose package the caller may not change.
	Refused map[string]*errs.Error
	// Settle runs after the last unit and removes the package rows the question made and no version uses; nil for none.
	Settle func(ctx context.Context) error
}

// RestoreSpec is one transaction of a restore: the units the generic layer decided.
type RestoreSpec struct {
	Units []TrashUnit
	// Overwrite restores a unit whose path a live file holds: the occupant goes to the trash can as an overwrite's replaced content does
	// (Q-STOR-746), or is removed when the trash can is off.
	Overwrite bool
	// Shadow is what the shadowing check let pass for a unit (by its Key), recorded as repository.remote_package_shadowed in the unit's
	// savepoint (R-REPO-048); absent for a unit that needed no check.
	Shadow map[string]ShadowNote
	// Claims is what a unit claims (by its Key); absent for a unit that needed no check.
	Claims   map[string]RestoreClaim
	Actor    audit.Actor
	Source   audit.Source
	Endpoint string
	// Job names the restore's job in the events, "" for a request.
	Job string
	// Extra runs first in the transaction: a job holds its subject's credential with it.
	Extra func(ctx context.Context, tx meta.Tx) error
	// Owners is asked once per repository, before the first unit: a unit of a package the caller may not change stays in the trash can. nil
	// asks nothing: a repository without package names, and a backup's replay, whose journal holds what was allowed.
	Owners OwnersCheck
	// replay is the lift of a backup's replay (Q-STOR-792): it writes no entry of the revocation journal, since the entry it replays
	// stands in the journal already.
	replay bool
}

// claimOf is the claim of a unit as it comes back: where its own versions stayed in the trash can, what is left brings an upstream's name.
func (spec RestoreSpec) claimOf(u TrashUnit) *RestoreClaim {
	c, ok := spec.Claims[u.Key]
	if !ok {
		return nil
	}
	c.Origin = u.NameOrigin()
	return &c
}

// RestoreResult counts what a restore did: the files back where they were, the files of skipped units, and a message per skipped file.
type RestoreResult struct {
	Restored int           `json:"restored"`
	Skipped  int           `json:"skipped"`
	Messages []CopyMessage `json:"messages"`
	// InFront says where a package that came back stands in front of a remote repository's (Q-REPO-219780): what reads alike for several
	// packages once, at most MaxRestoredInFront of them.
	InFront []repository.InFront `json:"inFront,omitempty"`
}

// MaxRestoredInFront is the most entries RestoreResult.InFront holds.
const MaxRestoredInFront = 20

// Add adds the counts and messages of o, and what it says of a remote repository's packages.
func (r *RestoreResult) Add(o RestoreResult) {
	r.Restored += o.Restored
	r.Skipped += o.Skipped
	r.Messages = append(r.Messages, o.Messages...)
	for _, f := range o.InFront {
		r.tellInFront(f)
	}
}

// tellInFront adds f where nothing that reads alike is told yet.
func (r *RestoreResult) tellInFront(f repository.InFront) {
	said := func(o repository.InFront) bool { return o.Header() == f.Header() }
	if len(r.InFront) < MaxRestoredInFront && !slices.ContainsFunc(r.InFront, said) {
		r.InFront = append(r.InFront, f)
	}
}

// Restore brings the units of spec back where they were (R-STOR-023, Q-STOR-747), in one transaction, each in a savepoint: a unit whose
// version was published again, whose path a live item holds without overwrite, or whose format's restore hook refuses, is skipped whole
// with the code and stays in the trash can. The package rows of all units come first ([Store.inPackageOrder]), then the question of their
// owners, which skips the units it refuses (R-AUTHZ-018).
func (s *Store) Restore(ctx context.Context, spec RestoreSpec) (RestoreResult, error) {
	var res RestoreResult
	touched := map[int64]bool{}
	err := s.run.InTx(ctx, func(tx meta.Tx) error {
		res = RestoreResult{}
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		if spec.Extra != nil {
			if err := spec.Extra(ctx, tx); err != nil {
				return err
			}
		}
		act := trashPaths(spec.Units)
		return s.inPackageOrder(ctx, tx, act, func() error {
			return askOwners(ctx, tx, spec.Owners, act, func(refused refusedFiles) error {
				return s.restoreUnits(ctx, tx, qs, spec, refused, &res, touched)
			})
		})
	})
	if err != nil {
		return RestoreResult{}, err
	}
	for id := range touched {
		s.touch(id)
	}
	return res, nil
}

// refusedFiles are the refusals of a restore's [OwnersCheck], by repository and path.
type refusedFiles map[int64]map[string]*errs.Error

// of is the refusal of a unit: that of its first refused file, nil for a unit that may come back.
func (r refusedFiles) of(u TrashUnit) *unitRefusal {
	for _, f := range u.Files {
		if e := r[u.Repo.ID][f.Path]; e != nil {
			return &unitRefusal{path: f.Path, code: e.Code, text: e.Detail}
		}
	}
	return nil
}

// askOwners runs units with what check refuses of the act's files, asked per repository in the order of their package rows; after the last
// unit the package rows the questions made and no version uses are gone.
func askOwners(ctx context.Context, tx meta.Tx, check OwnersCheck, act actPaths, units func(refusedFiles) error) error {
	if check == nil {
		return units(nil)
	}
	refused := refusedFiles{}
	var settles []func(context.Context) error
	for _, r := range act.byID() {
		got, err := check(ctx, tx, r.repo, r.paths)
		if err != nil {
			return err
		}
		refused[r.repo.ID] = got.Refused
		if got.Settle != nil {
			settles = append(settles, got.Settle)
		}
	}
	if err := units(refused); err != nil {
		return err
	}
	for _, settle := range settles {
		if err := settle(ctx); err != nil {
			return err
		}
	}
	return nil
}

// restoreUnits runs the units of spec that refused does not hold, each in its savepoint, and adds what they did to res; touched are the
// repositories a unit came back to.
func (s *Store) restoreUnits(ctx context.Context, tx meta.Tx, qs *q.Queries, spec RestoreSpec, refused refusedFiles, res *RestoreResult,
	touched map[int64]bool,
) error {
	noted := map[string]bool{}
	for _, u := range spec.Units {
		if r := refused.of(u); r != nil {
			res.Skipped += len(u.Files)
			res.Messages = append(res.Messages, skippedUnit(u, r)...)
			continue
		}
		var back unitBack
		refusal, err := inUnit(ctx, tx, unitSavepoint{qs}, func() error {
			var err error
			back, err = s.restoreUnit(ctx, tx, qs, spec, u, noted)
			return err
		})
		switch {
		case err != nil:
			return err
		case refusal != nil:
			res.Skipped += len(u.Files)
			res.Messages = append(res.Messages, skippedUnit(u, refusal)...)
		default:
			res.Restored += back.files
			res.Skipped += len(back.held)
			res.Messages = append(res.Messages, back.held...)
			touched[u.Repo.ID] = true
			sh := spec.Shadow[u.Key]
			name := u.Repo.Name.String() + "/" + sh.Package
			if sh.InFront != nil && back.files > 0 && !noted[name] {
				f := *sh.InFront
				f.Claimed = back.claimed
				res.tellInFront(f)
			}
			if len(sh.Shadowed) > 0 {
				noted[name] = true
			}
		}
	}
	return nil
}

// skippedUnit reports a skipped unit: the file the refusal concerns with its code and text, every other file with the same code.
func skippedUnit(u TrashUnit, r *unitRefusal) []CopyMessage {
	msgs := []CopyMessage{{Level: "error", Path: r.path, Code: r.code, Text: r.text}}
	for _, f := range u.Files {
		if f.Path != r.path {
			msgs = append(msgs, CopyMessage{Level: "error", Path: f.Path, Code: r.code, Text: "Not restored: " + r.path + " of the same unit was skipped."})
		}
	}
	return msgs
}

// unitBack is what the restore of a unit did: the files back where they were, a message per file that stayed in the trash can, and
// whether the repository claims the unit's name since.
type unitBack struct {
	files   int
	held    []CopyMessage
	claimed bool
}

// restoreUnit restores one unit in its savepoint and returns what it brought back. The files of a version published again while
// it lay in the trash stay there, each reported with version_republished, and the rest of the unit is restored (R-STOR-023).
func (s *Store) restoreUnit(ctx context.Context, tx meta.Tx, qs *q.Queries, spec RestoreSpec, u TrashUnit, noted map[string]bool) (unitBack, error) {
	if len(u.Files) == 0 {
		return unitBack{}, nil
	}
	paths := make([]string, len(u.Files))
	for i, f := range u.Files {
		paths[i] = f.Path
	}
	// The format's locks first, in the order its writers take them (a package row), as a removal takes them.
	if err := s.lockOfFormat(ctx, tx, u.Repo, paths); err != nil {
		return unitBack{}, err
	}
	u, held, err := withoutRepublished(ctx, qs, u)
	if err != nil || len(u.Files) == 0 {
		return unitBack{held: held}, err
	}
	ids := make([]int64, len(u.Files))
	var versions []int64
	for i, f := range u.Files {
		ids[i] = f.ID
		if f.Version != 0 && !containsID(versions, f.Version) {
			versions = append(versions, f.Version)
		}
	}
	for _, f := range u.Files {
		if err := s.clearPath(ctx, tx, qs, spec, u.Repo, f.Path); err != nil {
			return unitBack{}, err
		}
	}
	back, err := qs.UntrashItems(ctx, q.UntrashItemsParams{Ids: ids, RepoID: u.Repo.ID})
	if err != nil {
		return unitBack{}, err
	}
	if len(back) != len(ids) {
		return unitBack{}, &unitRefusal{path: u.Files[0].Path, code: RestoreGone, text: "The entry left the trash can while the restore ran."}
	}
	if err := s.untrashVersions(ctx, qs, versions); err != nil {
		return unitBack{}, err
	}
	ev := RestoredEvent{
		Repo: u.Repo, Operation: u.Operation, Actor: actorID(spec.Actor), By: spec.Actor, Source: spec.Source, Endpoint: spec.Endpoint,
		Replay: spec.replay, Claim: spec.claimOf(u),
	}
	for _, r := range back {
		it := Removed{Item: Ref{ID: r.ID, Repo: u.Repo, Path: r.Path}, Size: r.Size, Version: r.VersionID}
		copy(it.Digest[:], r.BlobSha256)
		ev.Items = append(ev.Items, it)
	}
	if err := s.restored(ctx, tx, ev); err != nil {
		return unitBack{}, err
	}
	if sh := spec.Shadow[u.Key]; len(sh.Shadowed) > 0 && !noted[u.Repo.Name.String()+"/"+sh.Package] {
		ev, err := shadowedEvent(CopySpec{To: u.Repo, Actor: spec.Actor, Source: spec.Source, Endpoint: spec.Endpoint}, sh)
		if err != nil {
			return unitBack{}, err
		}
		if err := s.rec.RecordTx(ctx, tx, ev); err != nil {
			return unitBack{}, err
		}
	}
	if err := s.leaveOperations(ctx, qs, u, back); err != nil {
		return unitBack{}, err
	}
	entries, err := s.restoreEntries(spec, u, back)
	if err != nil {
		return unitBack{}, err
	}
	for j, r := range back {
		if err := s.recordTrashEvent(ctx, tx, audit.EventArtifactRestored, spec.Actor, spec.Source, spec.Endpoint, spec.Job, u, r.Path, r.BlobSha256, r.Size, entries[j]); err != nil {
			return unitBack{}, err
		}
	}
	return unitBack{files: len(back), held: held, claimed: ev.Claim != nil && ev.Claim.Created}, nil
}

// withoutRepublished takes the files of the unit's versions that were published again out of the unit, each reported with
// version_republished: the version number holds the new one, and the old one stays in the trash can.
func withoutRepublished(ctx context.Context, qs *q.Queries, u TrashUnit) (TrashUnit, []CopyMessage, error) {
	var versions []int64
	for _, f := range u.Files {
		if f.Version != 0 && !containsID(versions, f.Version) {
			versions = append(versions, f.Version)
		}
	}
	if len(versions) == 0 {
		return u, nil, nil
	}
	again, err := qs.RepublishedVersions(ctx, versions)
	if err != nil || len(again) == 0 {
		return u, nil, err
	}
	var held []CopyMessage
	kept := make([]TrashFile, 0, len(u.Files))
	for _, f := range u.Files {
		if f.Version != 0 && containsID(again, f.Version) {
			held = append(held, CopyMessage{
				Level: "error", Path: f.Path, Code: RestoreRepublished,
				Text: "The version was published again while this one lay in the trash can; the version number holds the new one.",
			})
			continue
		}
		kept = append(kept, f)
	}
	u.Files = kept
	return u, held, nil
}

// clearPath makes a unit's path free: the folders the file needs are created as an upload creates them (Q-STOR-759), and a live file at
// the path is refused without overwrite, else it goes to the trash as an overwrite's replaced content (Q-STOR-746).
func (s *Store) clearPath(ctx context.Context, tx meta.Tx, qs *q.Queries, spec RestoreSpec, repo RepoRef, path string) error {
	refuse := func(code, text string) error { return &unitRefusal{path: path, code: code, text: text} }
	if _, err := ensureParentsN(ctx, qs, repo.ID, actorID(spec.Actor), path); codeOf(err) == errs.CodePathConflict {
		return refuse(RestoreTypeConflict, "A file is where this file's folder would be.")
	} else if err != nil {
		return err
	}
	if locked, err := lockAncestors(ctx, qs, repo.ID, path); err != nil || !locked {
		if err == nil {
			err = errs.E(errs.Unavailable, errs.CodeUnavailable, "The path is being changed by concurrent requests; retry.", errs.WithRetryAfter(retryAfter))
		}
		return err
	}
	rows, err := qs.LockLiveItem(ctx, q.LockLiveItemParams{RepoID: repo.ID, Path: path})
	switch {
	case err != nil:
		return err
	case len(rows) == 0:
		return nil
	case rows[0].Kind != KindFile:
		return refuse(RestoreTypeConflict, "A folder holds the path; a folder is never replaced by a file.")
	case rows[0].Generated:
		return refuse(errs.CodeGeneratedItem, "Quader generates the file at the path from the repository's rows; a restore never replaces it.")
	case !spec.Overwrite:
		return refuse(RestoreOccupied, "Another file holds the path and overwrite is false.")
	}
	// The occupant's removal is a person's overwrite: journaled as a removal, so a replay withholds it before it lifts the restore (Q-STOR-800).
	w := who{actor: spec.Actor, source: spec.Source, endpoint: spec.Endpoint, root: path, journal: !spec.replay && s.journals(repo, true)}
	if trash, err := trashFor(ctx, qs, repo, true); err != nil {
		return err
	} else if trash {
		w.trash = newTrashOp(repo, path, CauseOverwrite, spec.Actor)
	}
	occupant := []subtreeRow{{ID: rows[0].ID, Path: path, Kind: KindFile, Digest: rows[0].BlobSha256, Size: rows[0].Size.Int64}}
	return s.removeRows(ctx, tx, qs, w, repo, occupant, scopeOf(occupant))
}

// untrashVersions makes the version rows of restored files live again and raises their packages' revisions. It takes the package rows
// before the versions, as a removal for good does (Q-ARCH-207040).
func (s *Store) untrashVersions(ctx context.Context, qs *q.Queries, versions []int64) error {
	if len(versions) == 0 {
		return nil
	}
	if _, err := qs.LockPackagesOfVersions(ctx, versions); err != nil {
		return err
	}
	pkgs, err := qs.UntrashVersions(ctx, versions)
	if err != nil {
		return err
	}
	done := map[int64]bool{}
	for _, p := range pkgs {
		if done[p] {
			continue
		}
		done[p] = true
		if _, err := qs.BumpPackageRevision(ctx, p); err != nil {
			return err
		}
	}
	return nil
}

// restored runs the format's restore hook; a refusal of kind Conflict, Unprocessable, Forbidden or Invalid skips the unit with its code.
func (s *Store) restored(ctx context.Context, tx meta.Tx, ev RestoredEvent) error {
	err := RestorerOf(s.hooks).OnItemsRestored(ctx, tx, ev)
	if e, ok := errs.As(err); ok {
		switch e.Kind {
		case errs.Conflict, errs.Unprocessable, errs.Forbidden, errs.Invalid:
			return &unitRefusal{path: ev.Items[0].Item.Path, code: e.Code, text: e.Detail}
		}
	}
	return err
}

// leaveOperation takes files out of their operation's counts and removes the operation once no item names it.
func (s *Store) leaveOperation(ctx context.Context, qs *q.Queries, op string, n int, bytes int64) error {
	if err := qs.SubtractFromTrashOperation(ctx, q.SubtractFromTrashOperationParams{ID: op, N: int64(n), Bytes: bytes}); err != nil {
		return err
	}
	_, err := qs.DeleteEmptiedTrashOperations(ctx, []string{op})
	return err
}

// leaveOperations is leaveOperation of a restored unit's files, each from the operation it lay in.
func (s *Store) leaveOperations(ctx context.Context, qs *q.Queries, u TrashUnit, back []q.UntrashItemsRow) error {
	of := make(map[int64]string, len(u.Files))
	for _, f := range u.Files {
		of[f.ID] = f.Operation
	}
	var ops []string
	n, bytes := map[string]int{}, map[string]int64{}
	for _, r := range back {
		op := of[r.ID]
		if n[op] == 0 {
			ops = append(ops, op)
		}
		n[op]++
		bytes[op] += r.Size
	}
	for _, op := range ops {
		if err := s.leaveOperation(ctx, qs, op, n[op], bytes[op]); err != nil {
			return err
		}
	}
	return nil
}

// recordTrashEvent writes artifact.restored or artifact.purged for one file (Q-STOR-748), with the revocation journal's entry the event
// carries, nil for none (Q-STOR-792).
func (s *Store) recordTrashEvent(ctx context.Context, tx meta.Tx, typ string, actor audit.Actor, src audit.Source, endpoint, job string,
	u TrashUnit, path string, digest []byte, size int64, entry json.RawMessage,
) error {
	details := map[string]any{"path": path, "sha256": hex.EncodeToString(digest), "size": size, "operation": u.Operation}
	if job != "" {
		details["job"] = job
	}
	s.nameChangeUnit(details, u.Repo.Format, path, "", false)
	raw, err := json.Marshal(details)
	if err != nil {
		return err
	}
	name := u.Repo.Name
	return s.rec.RecordTx(ctx, tx, audit.Event{
		Type: typ, Actor: actor, Outcome: audit.Success, Source: src, Endpoint: endpoint,
		Subject: audit.Subject{Kind: "repository", Name: name.String()}, Repository: name.String(), Project: name.Project, Path: path, Details: raw,
		Journal: entry,
	})
}

func containsID(ids []int64, id int64) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

// PurgeSpec is a person's permanent removal of units from the trash can (DELETE /api/v1/trash-can/items).
type PurgeSpec struct {
	Units    []TrashUnit
	Actor    audit.Actor
	Source   audit.Source
	Endpoint string
	// Check asks whether the caller may change the packages of the files at paths (R-AUTHZ-018), once per repository: in the first
	// transaction for every file of Units, so that a refusal leaves all of them, and in each later one again for its own. nil asks nothing.
	Check func(ctx context.Context, tx meta.Tx, repo RepoRef, paths []string) error
}

// act are the files one transaction asks about and takes the package rows of, part being its units: in the first one all of the spec's.
func (spec PurgeSpec) act(part []TrashUnit, first bool) actPaths {
	if first && spec.Check != nil {
		return trashPaths(spec.Units)
	}
	return trashPaths(part)
}

// check asks for the files of an act, by the repositories' ids.
func (spec PurgeSpec) check(ctx context.Context, tx meta.Tx, act actPaths) error {
	if spec.Check == nil {
		return nil
	}
	for _, r := range act.byID() {
		if err := spec.Check(ctx, tx, r.repo, r.paths); err != nil {
			return err
		}
	}
	return nil
}

// PurgeTrash removes the units for good (R-STOR-023), in transactions of at most storage.delete.batch_size files, each with the reason
// "purge" for the storage hooks and the whole deletion as their scope, as the expiry's purge does (Q-STOR-760); the tombstones stay. The
// audit records artifact.purged per file. The package rows of a transaction's files come first ([Store.inPackageOrder]), in the first one
// those of all units, then the question of their owners ([PurgeSpec.Check]). It returns the files removed, also beside the error that
// stopped it.
func (s *Store) PurgeTrash(ctx context.Context, spec PurgeSpec) (int, error) {
	return spec.inBatches(s.BatchSize(), func(part []TrashUnit, act actPaths) (int, error) {
		got := 0
		err := s.run.InTx(ctx, func(tx meta.Tx) error {
			got = 0
			qs, err := queries(tx)
			if err != nil {
				return err
			}
			return s.inPackageOrder(ctx, tx, act, func() error {
				if err := spec.check(ctx, tx, act); err != nil {
					return err
				}
				for _, u := range part {
					k, err := s.purgeUnit(ctx, tx, qs, spec, u)
					if err != nil {
						return err
					}
					got += k
				}
				return nil
			})
		})
		return got, err
	})
}

// inBatches hands purge the units in parts of at most size files, a larger unit alone, each with the files it asks about ([PurgeSpec.act]),
// and adds up what it removed. The first error ends it; what the parts before removed stays removed and counted.
func (spec PurgeSpec) inBatches(size int, purge func(part []TrashUnit, act actPaths) (int, error)) (int, error) {
	purged := 0
	for i := 0; i < len(spec.Units); {
		n, end := 0, i
		for end < len(spec.Units) && (n == 0 || n+len(spec.Units[end].Files) <= size) {
			n += len(spec.Units[end].Files)
			end++
		}
		part := spec.Units[i:end]
		got, err := purge(part, spec.act(part, i == 0))
		if err != nil {
			return purged, err
		}
		purged, i = purged+got, end
	}
	return purged, nil
}

func (s *Store) purgeUnit(ctx context.Context, tx meta.Tx, qs *q.Queries, spec PurgeSpec, u TrashUnit) (int, error) {
	rows := make([]trashedRow, len(u.Files))
	var bytes int64
	for i, f := range u.Files {
		rows[i] = trashedRow{ID: f.ID, Path: f.Path, Kind: KindFile, BlobSha256: f.SHA256, Size: f.Size, VersionID: f.Version}
	}
	n, err := s.purgeRows(ctx, tx, qs, u.Repo, u.Operation, rows, nil)
	if err != nil || n == 0 {
		return 0, err
	}
	for _, f := range u.Files {
		bytes += f.Size
		if err := s.recordTrashEvent(ctx, tx, audit.EventArtifactPurged, spec.Actor, spec.Source, spec.Endpoint, "", u, f.Path, f.SHA256, f.Size, nil); err != nil {
			return 0, err
		}
	}
	return n, s.leaveOperation(ctx, qs, u.Operation, n, bytes)
}

// TrashOperation is one deletion of the trash can (Q-STOR-748).
type TrashOperation struct {
	ID        string
	Repo      RepoRef
	Path      string
	Cause     string
	Package   string
	Version   string
	Items     int64
	Bytes     int64
	TrashedAt time.Time
	TrashedBy string
	ExpiresAt time.Time
	// RevisedAt is the time of the revision the deletion took, in a format whose versions have revisions (a Conan recipe revision or
	// binary, Q-UI-2432); zero for none.
	RevisedAt time.Time
	// CommittedAt is the time of the commit the deletion took, in a format whose versions are commits (formats/huggingface.md R-HF-014):
	// the one the version recorded, else when it was made; zero for none.
	CommittedAt time.Time
	// Failure is why the purge could not remove the deletion, nil for none (Q-STOR-859).
	Failure *PurgeFailure
}

// PurgeFailure is the failed purge of a deletion (Q-STOR-859): how often it failed, when it did last, when the purge tries it again, and
// the last attempt's code and reason.
type PurgeFailure struct {
	Failures int
	FailedAt time.Time
	RetryAt  time.Time
	Code     string
	Reason   string
}

// TrashOperationsQuery is one page of the deletions: of a repository (RepoID 0 for every one), at a path prefix, the one deletion
// Operation names (empty for any), only those the purge could not remove (PurgeFailed), after a cursor.
type TrashOperationsQuery struct {
	PurgeFailed bool
	RepoID      int64
	Path        string
	Operation   string
	AfterAt     time.Time
	AfterID     string
	Limit       int
}

// TrashOperations reads one page of the deletions, newest first; the generic layer filters them by visibility.
func (s *Store) TrashOperations(ctx context.Context, in TrashOperationsQuery) ([]TrashOperation, error) {
	st, err := s.StorageSettings(ctx)
	if err != nil {
		return nil, err
	}
	var out []TrashOperation
	err = s.read(ctx, func(qs *q.Queries) error {
		p := q.ListTrashOperationsParams{
			Days: int32(st.Trash.RetentionDays), RepoID: in.RepoID, Path: in.Path, Operation: in.Operation, Failed: in.PurgeFailed, RowLimit: int32(max(in.Limit, 1)), //nolint:gosec // bounded
			AfterID: "00000000-0000-0000-0000-000000000000",
		}
		if in.AfterID != "" {
			p.After, p.AfterID = true, in.AfterID
			p.AfterAt.Time, p.AfterAt.Valid = in.AfterAt, true
		}
		rows, err := qs.ListTrashOperations(ctx, p)
		if err != nil {
			return err
		}
		out = make([]TrashOperation, len(rows))
		for i, r := range rows {
			out[i] = TrashOperation{
				ID: r.ID, Repo: RepoRef{ID: r.RepoID, Name: qname.Repo{Project: r.ProjectKey, Key: r.RepoKey}, Class: r.Class, Format: r.Format},
				Path: r.Path, Cause: r.Cause, Package: r.Package, Version: r.Version, Items: r.Items, Bytes: r.Bytes,
				TrashedAt: r.TrashedAt.Time, TrashedBy: r.TrashedBy, ExpiresAt: r.ExpiresAt.Time, RevisedAt: r.RevisedAt.Time,
				CommittedAt: commitTime(r.CommittedAt, r.CommitMadeAt.Time),
			}
			if r.PurgeFailures > 0 {
				out[i].Failure = &PurgeFailure{
					Failures: int(r.PurgeFailures), FailedAt: r.PurgeFailedAt.Time, RetryAt: r.PurgeRetryAt.Time, Code: r.PurgeCode, Reason: r.PurgeError,
				}
			}
		}
		return nil
	})
	return out, err
}

// TrashEntry is one trashed file (R-STOR-023).
type TrashEntry struct {
	ID        int64
	Repo      qname.Repo
	RepoID    int64
	Path      string
	Kind      string
	Size      int64
	SHA256    []byte
	TrashedAt time.Time
	TrashedBy string
	Operation string
	ExpiresAt time.Time
	// RevisedAt is the time of the revision the file is of (formats/conan.md R-CONAN-015), CommittedAt that of its commit
	// (formats/huggingface.md R-HF-014), as [TrashOperation] says them; zero for none.
	RevisedAt   time.Time
	CommittedAt time.Time
}

// TrashEntriesQuery is one page of the entries: one operation's, or a repository's at a path prefix, after the last id.
type TrashEntriesQuery struct {
	Operation string
	RepoID    int64
	Path      string
	AfterID   int64
	Limit     int
}

// TrashEntries reads one page of the trash entries, newest first; the generic layer filters them by visibility.
func (s *Store) TrashEntries(ctx context.Context, in TrashEntriesQuery) ([]TrashEntry, error) {
	st, err := s.StorageSettings(ctx)
	if err != nil {
		return nil, err
	}
	var out []TrashEntry
	err = s.read(ctx, func(qs *q.Queries) error {
		rows, err := qs.ListTrashedItems(ctx, q.ListTrashedItemsParams{
			Days: int32(st.Trash.RetentionDays), Operation: in.Operation, RepoID: in.RepoID, Path: in.Path, AfterID: in.AfterID, //nolint:gosec // 0 to 365
			RowLimit: int32(max(in.Limit, 1)), //nolint:gosec // bounded by the API
		})
		if err != nil {
			return err
		}
		out = make([]TrashEntry, len(rows))
		for i, r := range rows {
			out[i] = TrashEntry{
				ID: r.ID, Repo: qname.Repo{Project: r.ProjectKey, Key: r.RepoKey}, RepoID: r.RepoID, Path: r.Path, Kind: r.Kind, Size: r.Size,
				SHA256: r.BlobSha256, TrashedAt: r.TrashedAt.Time, TrashedBy: r.TrashedBy, Operation: r.OperationID, ExpiresAt: r.ExpiresAt.Time,
				RevisedAt: r.RevisedAt.Time, CommittedAt: commitTime(r.CommittedAt, r.CommitMadeAt.Time),
			}
		}
		return nil
	})
	return out, err
}

// commitTime is the time a commit's version recorded, else when it was made; zero for a version that is no commit.
func commitTime(recorded string, made time.Time) time.Time {
	if at, err := time.Parse(time.RFC3339, recorded); err == nil {
		return at
	}
	return made
}

// LiveVersions is what a repository holds of a package name: Held a live version, Own one that is no upstream's (R-REPO-048).
type LiveVersions struct{ Held, Own bool }

// LivePackages returns what the repository holds of the names, the zero value for one without a live version: a restore that gives the
// repository the name's first version again, or its first own one, is decided by the shadowing check (R-STOR-023).
func (s *Store) LivePackages(ctx context.Context, repoID int64, names []string) (map[string]LiveVersions, error) {
	out := map[string]LiveVersions{}
	if len(names) == 0 {
		return out, nil
	}
	err := s.read(ctx, func(qs *q.Queries) error {
		rows, err := qs.LivePackagesOf(ctx, q.LivePackagesOfParams{RepoID: repoID, Names: names})
		for _, r := range rows {
			out[r.Name] = LiveVersions{Held: true, Own: r.Own}
		}
		return err
	})
	return out, err
}
