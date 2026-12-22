package items

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The trash can (storage.md R-STOR-022, Q-STOR-744 to Q-STOR-749). A removal that asks for it (DeleteSpec.Trash, RemoveSpec.Trash:
// a person's delete, a format's protocol delete, a cleanup rule) and a person's overwrite (CommitSpec.TrashReplaced) keep the rows of a
// local repository while the trash can is enabled: the files get trashed_at, trashed_by and the id of one trash operation, the row of
// trash_operations that names the deletion, and their storage hooks learn of them with the reason "trash". A cascade of a hook joins
// the operation of the removal it follows. The purge of the collection run removes what the retention no longer keeps, with the reason
// "purge". Restore and permanent removal are R-STOR-023's.

// The trash can's defaults and bounds (Q-STOR-749).
const (
	DefaultTrashRetentionDays = 14
	MaxTrashRetentionDays     = 365
)

// The causes of a trash operation (trash_operations.cause).
const (
	CauseDelete    = "delete"    // a person's delete, through /files/, the items API or a format's protocol
	CauseOverwrite = "overwrite" // the content an overwrite replaced (Q-STOR-746)
	CauseCleanup   = "cleanup"   // a cleanup rule's removal (Q-STOR-745)
)

// The reasons of a removal's storage hooks (formats.ItemsEvent.Reason) that the item store raises.
const (
	ReasonDelete = "delete"
	ReasonTrash  = "trash"
	ReasonPurge  = "purge"
)

// TrashSettings are the trash can's member of the storage settings.
type TrashSettings struct {
	Enabled       bool
	RetentionDays int
}

// StorageSettings is the storage settings' row: the revision of the whole document (R-API-012) and its trash member.
type StorageSettings struct {
	Revision int64
	Trash    TrashSettings
}

// ValidateTrash checks a trash member a client sent (Q-STOR-749): retentionDays is 0 to 365. The answer is a 422 that names the field.
func ValidateTrash(t TrashSettings) error {
	if t.RetentionDays < 0 || t.RetentionDays > MaxTrashRetentionDays {
		return errs.E(errs.Invalid, errs.CodeValidation, "The request is invalid.", errs.WithFields(errs.Between("/trash/retentionDays", 0, MaxTrashRetentionDays, errs.UnitDays)))
	}
	return nil
}

// StorageSettings reads the storage settings' row, from PostgreSQL (R-API-052).
func (s *Store) StorageSettings(ctx context.Context) (StorageSettings, error) {
	var out StorageSettings
	err := s.read(ctx, func(qs *q.Queries) error {
		row, err := qs.StorageSettingsRead(ctx)
		out = StorageSettings{Revision: row.Version, Trash: TrashSettings{Enabled: row.TrashEnabled, RetentionDays: int(row.TrashRetentionDays)}}
		return err
	})
	return out, err
}

// StorageSettingsWrite is one write of the storage settings document (PUT /api/v1/settings/storage).
type StorageSettingsWrite struct {
	// Expected is the revision of If-Match, errs.AnyRevision for If-Match: *.
	Expected int64
	// Trash is the trash member to store, validated by the caller; nil keeps it.
	Trash *TrashSettings
	// Also writes the rest of the document in the same transaction, after the revision was compared, and reports whether it changed
	// anything (the capacity guard's levels, internal/quota); nil writes nothing else.
	Also   func(ctx context.Context, tx meta.Tx) (bool, error)
	Actor  audit.Actor
	Source audit.Source
}

// SetStorageSettings writes the storage settings in one transaction under the row's lock: the revision is compared first (412 with
// currentEtag when stale), then Also and the trash member are written, and the revision is raised once when anything changed. A change
// of the trash member records storage.trash.changed. It returns the row after the write.
func (s *Store) SetStorageSettings(ctx context.Context, w StorageSettingsWrite) (StorageSettings, error) {
	var out StorageSettings
	err := s.run.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		row, err := qs.StorageSettingsLock(ctx)
		if err != nil {
			return err
		}
		if w.Expected != errs.AnyRevision && w.Expected != row.Version {
			return errs.Stale("The storage settings", row.Version)
		}
		cur := TrashSettings{Enabled: row.TrashEnabled, RetentionDays: int(row.TrashRetentionDays)}
		out = StorageSettings{Revision: row.Version, Trash: cur}
		changed := false
		if w.Also != nil {
			if changed, err = w.Also(ctx, tx); err != nil {
				return err
			}
		}
		next := cur
		if w.Trash != nil {
			next = *w.Trash
		}
		if next != cur {
			changed = true
			if err := s.recordTrashChanged(ctx, tx, w, cur, next); err != nil {
				return err
			}
		}
		if !changed {
			return nil
		}
		rev, err := qs.StorageSettingsWrite(ctx, q.StorageSettingsWriteParams{
			TrashEnabled: next.Enabled, TrashRetentionDays: int32(next.RetentionDays), //nolint:gosec // 0 to 365, validated
			UpdatedBy: actorID(w.Actor),
		})
		out = StorageSettings{Revision: rev, Trash: next}
		return err
	})
	return out, err
}

func (s *Store) recordTrashChanged(ctx context.Context, tx meta.Tx, w StorageSettingsWrite, from, to TrashSettings) error {
	raw, err := json.Marshal(map[string]any{
		"enabled":       map[string]bool{"from": from.Enabled, "to": to.Enabled},
		"retentionDays": map[string]int{"from": from.RetentionDays, "to": to.RetentionDays},
	})
	if err != nil {
		return err
	}
	return s.rec.RecordTx(ctx, tx, audit.Event{
		Type: audit.EventStorageTrashChanged, Outcome: audit.Success, Actor: w.Actor, Source: w.Source,
		Subject: audit.Subject{Kind: "system", Name: "storage"}, Details: raw,
	})
}

// trashes is the decision of Q-STOR-745: a removal goes to the trash when its caller asked for it (a person's delete or overwrite, a
// cleanup rule), the repository is local and the trash can is enabled. A remote's cache, a virtual repository's (none), a format's own
// retention and the system's removals never ask.
func trashes(asked bool, class string, enabled bool) bool {
	return asked && class == string(repository.Local) && enabled
}

// trashFor decides in the removing transaction whether a removal of repo that asked for the trash goes there: the settings are read in
// that transaction, so a removal that commits after the trash can was switched off trashes nothing.
func trashFor(ctx context.Context, qs *q.Queries, repo RepoRef, asked bool) (bool, error) {
	if !trashes(asked, repo.Class, true) {
		return false, nil
	}
	row, err := qs.StorageSettingsRead(ctx)
	if err != nil {
		return false, err
	}
	return row.TrashEnabled, nil
}

// trashOp is the trash operation a removal trashes its files in; the zero value removes them for good.
type trashOp struct {
	id string
	// pending holds a new operation that is inserted with the first file it trashes: a removal that finds nothing writes no row.
	pending *q.InsertTrashOperationParams
}

func (o *trashOp) on() bool { return o != nil && o.id != "" }

// newTrashOp is a new operation of repo for the path a person named.
func newTrashOp(repo RepoRef, path, cause string, actor audit.Actor) *trashOp {
	id := uuid.NewString()
	if cause == "" {
		cause = CauseDelete
	}
	return &trashOp{id: id, pending: &q.InsertTrashOperationParams{ID: id, RepoID: repo.ID, Path: path, Cause: cause, Actor: actorID(actor)}}
}

// joinTrashOp is the operation of the removal a cascade follows.
func joinTrashOp(id string) *trashOp { return &trashOp{id: id} }

// ensure inserts a pending operation once.
func (o *trashOp) ensure(ctx context.Context, qs *q.Queries) error {
	if o.pending == nil {
		return nil
	}
	if err := qs.InsertTrashOperation(ctx, *o.pending); err != nil {
		return err
	}
	o.pending = nil
	return nil
}

// unitOf is the package and the one version the trashed files belong to (Q-STOR-748, Q-API-540): the name a deletion is listed by.
// A file of the package that names no version (an image's manifest or layer) belongs to the version its siblings name, so an image's
// deletion is named by its tag and never by a digest; files of two packages or two versions name none, ("", "").
func (s *Store) unitOf(format string, paths []string) (pkg, version string) {
	if s.units == nil || len(paths) == 0 {
		return "", ""
	}
	for i, p := range paths {
		u := s.units(format, p)
		switch {
		case u.Package == "" || (i > 0 && u.Package != pkg):
			return "", ""
		case u.Version != "" && version != "" && u.Version != version:
			return "", ""
		}
		pkg = u.Package
		if u.Version != "" {
			version = u.Version
		}
	}
	return pkg, version
}

// trashRows moves live files to the trash in op and adds them to it; it returns them in the shape of a permanent removal.
func (s *Store) trashRows(ctx context.Context, qs *q.Queries, repo RepoRef, op *trashOp, actor audit.Actor, ids []int64) ([]q.DeleteItemsByIDRow, error) {
	if err := op.ensure(ctx, qs); err != nil {
		return nil, err
	}
	rows, err := qs.TrashItemsByID(ctx, q.TrashItemsByIDParams{Ids: ids, RepoID: repo.ID, Actor: actorID(actor), Operation: op.id})
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	out := make([]q.DeleteItemsByIDRow, len(rows))
	paths := make([]string, len(rows))
	var bytes int64
	for i, r := range rows {
		out[i] = q.DeleteItemsByIDRow(r)
		paths[i] = r.Path
		bytes += r.Size.Int64
	}
	pkg, ver := s.unitOf(repo.Format, paths)
	if err := qs.AddToTrashOperation(ctx, q.AddToTrashOperationParams{ID: op.id, Pkg: pkg, Ver: ver, N: int64(len(rows)), Bytes: bytes}); err != nil {
		return nil, err
	}
	trashedIDs, versions := make([]int64, len(rows)), make([]int64, 0, 1)
	for i, r := range rows {
		trashedIDs[i] = r.ID
		if r.VersionID != 0 && !slices.Contains(versions, r.VersionID) {
			versions = append(versions, r.VersionID)
		}
	}
	return out, qs.DropCleanupMarksOfTrashed(ctx, q.DropCleanupMarksOfTrashedParams{ItemIds: trashedIDs, VersionIds: versions})
}

// trashReplaced keeps the content an overwrite replaces as an entry of its own (Q-STOR-746): a trashed copy of the live row with its
// properties, in an operation of the cause overwrite, before the row's content is replaced in place.
// It returns the operation's id.
func (s *Store) trashReplaced(ctx context.Context, qs *q.Queries, repo RepoRef, id int64, path string, actor audit.Actor) (string, error) {
	op := newTrashOp(repo, path, CauseOverwrite, actor)
	if err := op.ensure(ctx, qs); err != nil {
		return "", err
	}
	rows, err := qs.InsertTrashedCopy(ctx, q.InsertTrashedCopyParams{ID: id, Actor: actorID(actor), Operation: op.id})
	if err != nil || len(rows) != 1 {
		return "", err
	}
	if err := qs.CopyPropertiesToTrashedCopy(ctx, q.CopyPropertiesToTrashedCopyParams{ToID: rows[0].ID, FromID: id}); err != nil {
		return "", err
	}
	pkg, ver := s.unitOf(repo.Format, []string{path})
	return op.id, qs.AddToTrashOperation(ctx, q.AddToTrashOperationParams{ID: op.id, Pkg: pkg, Ver: ver, N: 1, Bytes: rows[0].Size.Int64})
}

// purgeBatch is the number of trashed items one transaction of the purge removes; purgeOperations the number of expired operations one
// step reads.
const (
	purgeBatch      = 1000
	purgeOperations = 100
)

// PurgeExpiredTrash is the purge of the collection run (R-STOR-022, R-STOR-025): it removes the trash operations whose retention has
// passed (trashed_at before now less retentionDays, the setting in force now), oldest first, each as one: its items in transactions of at
// most purgeBatch, with the reason "purge" for the storage hooks and the whole operation as their scope, and the operation with its last
// item (Q-STOR-760). Their blobs are queued for collection by the statement trigger. A dry run counts what it would purge and changes
// nothing. It returns the number of items purged (trashPurged).
func (s *Store) PurgeExpiredTrash(ctx context.Context, dryRun bool) (int, error) {
	st, err := s.StorageSettings(ctx)
	if err != nil {
		return 0, err
	}
	days := int32(st.Trash.RetentionDays) //nolint:gosec // 0 to 365
	if dryRun {
		var n int64
		err := s.read(ctx, func(qs *q.Queries) error {
			n, err = qs.CountExpiredTrash(ctx, days)
			return err
		})
		return int(n), err
	}
	purged := 0
	for {
		var ops []q.ExpiredTrashOperationsRow
		if err := s.read(ctx, func(qs *q.Queries) error {
			ops, err = qs.ExpiredTrashOperations(ctx, q.ExpiredTrashOperationsParams{Days: days, RowLimit: purgeOperations})
			return err
		}); err != nil {
			return purged, err
		}
		left := 0
		for _, op := range ops {
			n, gone, err := s.purgeOperation(ctx, op)
			purged += n
			if err != nil {
				return purged, err
			}
			if !gone {
				left++
			}
		}
		// A step whose operations all stay (an item restored or removed meanwhile keeps none) ends the run rather than reading them again.
		if len(ops) < purgeOperations || left == len(ops) {
			return purged, nil
		}
	}
}

// purgeOperation purges one expired operation in transactions of at most purgeBatch items and removes it with its last item. It
// returns the items purged and whether the operation is gone.
func (s *Store) purgeOperation(ctx context.Context, op q.ExpiredTrashOperationsRow) (int, bool, error) {
	repo := RepoRef{ID: op.RepoID, Name: qname.Repo{Project: op.ProjectKey, Key: op.RepoKey}, Class: op.Class, Format: op.Format}
	purged := 0
	for {
		if err := ctx.Err(); err != nil {
			return purged, false, err
		}
		n, more, gone := 0, false, false
		err := s.run.InTx(ctx, func(tx meta.Tx) error {
			n, more, gone = 0, false, false
			qs, err := queries(tx)
			if err != nil {
				return err
			}
			batch, err := qs.TrashedItemsOfOperation(ctx, q.TrashedItemsOfOperationParams{Operation: op.ID, RowLimit: purgeBatch})
			if err != nil {
				return err
			}
			if n, err = s.purgeRows(ctx, tx, qs, repo, op.ID, batch, nil); err != nil {
				return err
			}
			more = len(batch) == purgeBatch && n > 0
			if more {
				return nil
			}
			k, err := qs.DeleteEmptiedTrashOperations(ctx, []string{op.ID})
			gone = k > 0
			return err
		})
		purged += n
		if err != nil || !more {
			return purged, gone, err
		}
	}
}

// withOperation widens the scope of a removal into the trash by what its operation already holds: a file an earlier batch or event of
// the same deletion trashed keeps its references (R-OCI-007), and a hook judges them as the removal's own, as it judges a file a later
// batch takes. A permanent removal's scope stays as it is.
func withOperation(scope func(context.Context, string) (bool, error), qs *q.Queries, op *trashOp, repoID int64) func(context.Context, string) (bool, error) {
	if !op.on() {
		return scope
	}
	id := op.id
	return func(ctx context.Context, p string) (bool, error) {
		if scope != nil {
			if in, err := scope(ctx, p); in || err != nil {
				return in, err
			}
		}
		return qs.TrashedPathOfOperation(ctx, q.TrashedPathOfOperationParams{Operation: id, RepoID: repoID, Path: p})
	}
}

// trashedRow is a trashed item a purge removes.
type trashedRow = q.TrashedItemsOfOperationRow

// purgeIn is the cascade of a purge (RemoveSpec with the reason "purge" and an operation): it purges what the operation holds at the
// paths and below them, in the caller's transaction, and never a live item at those paths (Q-STOR-760, Q-STOR-757).
func (s *Store) purgeIn(ctx context.Context, tx meta.Tx, qs *q.Queries, spec RemoveSpec) error {
	found, err := qs.TrashedItemsOfOperationAt(ctx, q.TrashedItemsOfOperationAtParams{Operation: spec.Operation, RepoID: spec.Repo.ID, Paths: spec.Paths})
	if err != nil || len(found) == 0 {
		return err
	}
	rows := make([]trashedRow, len(found))
	for i, r := range found {
		rows[i] = trashedRow(r)
	}
	_, err = s.purgeRows(ctx, tx, qs, spec.Repo, spec.Operation, rows, spec.InScope)
	return err
}

// purgeRows removes trashed items of one operation for good in the caller's transaction and raises the storage hooks with the reason
// "purge". Their scope is the whole operation (ItemsEvent.InScope): a hook judges a reference against everything the operation holds,
// in this batch or a later one; inScope, the scope of the purge a cascade follows, is asked too. A purge is the system's: it records no
// artifact event, and the run counts it (Q-STOR-748).
func (s *Store) purgeRows(ctx context.Context, tx meta.Tx, qs *q.Queries, repo RepoRef, op string, rows []trashedRow,
	inScope func(context.Context, string) (bool, error),
) (int, error) {
	if len(rows) == 0 {
		return 0, nil
	}
	ids := make([]int64, len(rows))
	paths := make(map[string]bool, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
		paths[r.Path] = true
	}
	removed, err := qs.PurgeTrashedItems(ctx, q.PurgeTrashedItemsParams{Ids: ids, RepoID: repo.ID})
	if err != nil || len(removed) == 0 {
		return 0, err
	}
	ev := RemovedEvent{
		Repo: repo, Reason: ReasonPurge, Operation: op, Items: make([]Removed, 0, len(removed)),
		InScope: func(ctx context.Context, p string) (bool, error) {
			if paths[p] {
				return true, nil
			}
			if inScope != nil {
				if in, err := inScope(ctx, p); in || err != nil {
					return in, err
				}
			}
			return qs.TrashedPathOfOperation(ctx, q.TrashedPathOfOperationParams{Operation: op, RepoID: repo.ID, Path: p})
		},
		Held: heldPaths(qs, repo.ID, op), InTrash: versionInTrash(qs, op),
	}
	var versions []int64
	for _, r := range removed {
		if r.VersionID != 0 {
			versions = append(versions, r.VersionID)
		}
		if r.Kind != KindFile {
			continue
		}
		it := Removed{Item: Ref{ID: r.ID, Repo: repo, Path: r.Path}, Size: r.Size.Int64, Version: r.VersionID}
		copy(it.Digest[:], r.BlobSha256)
		ev.Items = append(ev.Items, it)
	}
	if len(ev.Items) > 0 {
		if err := s.hooks.OnItemsRemoved(ctx, tx, ev); err != nil {
			return 0, err
		}
	}
	if len(versions) > 0 {
		// The version was stored again meanwhile, so no hook looks at the old row: it goes with its last file (Q-STOR-858).
		if err := qs.DeleteEmptiedVersions(ctx, versions); err != nil {
			return 0, err
		}
	}
	return len(removed), nil
}

// versionInTrash is [RemovedEvent.InTrash] of a removal in the trash operation op, "" for none.
func versionInTrash(qs *q.Queries, op string) func(context.Context, int64) (bool, error) {
	return func(ctx context.Context, version int64) (bool, error) {
		return qs.VersionInTrash(ctx, q.VersionInTrashParams{VersionID: version, Operation: op})
	}
}

// heldPaths is [RemovedEvent.Held] of a removal: the live files at the paths, locked, then the trashed ones of any other operation. The
// order matters: a removal that trashes such a live file meanwhile is waited for by the first statement and seen by the second.
func heldPaths(qs *q.Queries, repoID int64, op string) func(context.Context, ...string) (map[string]bool, error) {
	return func(ctx context.Context, paths ...string) (map[string]bool, error) {
		if len(paths) == 0 {
			return nil, nil
		}
		live, err := qs.LockLivePaths(ctx, q.LockLivePathsParams{RepoID: repoID, Paths: paths})
		if err != nil {
			return nil, err
		}
		trashed, err := qs.PathsInTrash(ctx, q.PathsInTrashParams{RepoID: repoID, Paths: paths, Operation: op})
		if err != nil {
			return nil, err
		}
		held := make(map[string]bool, len(live)+len(trashed))
		for _, p := range append(live, trashed...) {
			held[p] = true
		}
		return held, nil
	}
}
