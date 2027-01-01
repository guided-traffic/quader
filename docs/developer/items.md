# The item store

The format-neutral half of the files transfer: [internal/items](../../internal/items/) stores, reads and removes the items of a
repository on the blob store and the `items` tables. It makes no decision and imports no authorization. Three kinds of caller
use it: the generic layer ([files.md](files.md)) for `/files/` and the items operations, the pull-through proxy for the artifacts of
a remote fill (`Origin: fill`), and the format host for a format's publish (`Host.Ingest()` and `Host.Items()`,
[R-ARCH-009](../spec/architecture.md)). Requirements: [R-STOR-005, R-STOR-007, R-STOR-012, R-STOR-013, R-STOR-015 to
R-STOR-018](../spec/storage.md), [R-ARCH-009, R-ARCH-014, R-ARCH-019](../spec/architecture.md). Decisions:
[Q-ARCH-206, Q-ARCH-207](../spec/architecture.md#decisions), [Q-STOR-143 to Q-STOR-146](../spec/storage.md#decisions).

## What has to be in your head first

- **The store never asks who you are.** `items` does not import `internal/authz` (the architecture test `moduleBans` fails the build of
  that edge). Whoever calls has decided, and hands the store the checks that must run inside its transactions as callbacks
  (`CommitSpec.Extra`, `DeleteSpec.Check`, `DeleteSpec.Extra`).
- **One commit, one order.** `Store.Commit` runs, in one PostgreSQL transaction that also holds the blob row's lock: the ancestor
  folders and the item row, then `CommitSpec.Extra`, then `Hooks.OnCommit`, then the audit row. Any step that fails rolls the
  others back, so no item is left without the committer's rows and no row without its item.
- **A path the store writes is one a request could name.** `checkFilePath` holds the lead, every companion and every published file to
  `repository.CheckPath` (R-ARCH-005) before anything is written, and `CreateFolder` its folder: `400 invalid_path`. Removals are not
  held to it, so a file under such a path can go (Q-ARCH-1960). A copy's plan holds its targets to it (`checkTarget`, Q-STOR-3800).
- **One request, one transaction, several files.** `CommitSpec.Companions` are the other files of the same write (a package's generated manifest, a provenance bundle):
  the blobs of all files commit with one link transaction (`blob.Store.CommitAll`), the lead's link, `Extra` and hook run first, then each companion's
  link, hook (`CommitEvent.Lead` names the lead) and audit row, in the order given. A companion takes the lead's origin, actor, `CreateOnly` and `MayOverwrite`,
  and is marked `generated` when it says so (`Companion.Generated`, the `items.generated` column). A lead identical to the content at its path writes nothing, the
  companions included (`CommitResult.Companions` is then empty). `ErrOverwriteDenied` comes as an `OverwriteDeniedError` that names the path that holds the other content, which is
  a companion's when the lead's is free. A failure of any file leaves none of them ([Q-ARCH-228](../spec/architecture.md#decisions);
  `TestR_ARCH_009_ItemStoreCommitsCompanionsInOneTransaction`).
- **A fill is not an upload.** `OriginFill` stores `CommitSpec.Upstream`, the address and whether every reader may be told it
  (`upstream_url`, `upstream_public`, Q-CUR-93310), tells the hook it is a fill, and writes no `artifact.deployed`
  (Q-STOR-146). `OriginUpload` writes it.
- **The overwrite question is settled outside.** `CommitSpec.MayOverwrite` is decided by the committer before the call, never by
  a decision inside the transaction (Q-STOR-144, R-ARCH-019). A fill sets it. `CommitSpec.MayReplace` instead names the one content a
  committer decided to replace: other content at the path is `ErrOverwriteDenied` (Q-OCI-328); companions do not take it.
- **State between requests is the write-only statistics buffer.** Everything else asks PostgreSQL ([R-ARCH-032](../spec/architecture.md)).

## Files

| File | Responsibility |
|---|---|
| [items.go](../../internal/items/items.go) | `Store`, `Options`, `New`, `RepoRef` / `RepoOf`, the path helpers |
| [commit.go](../../internal/items/commit.go) | `Spool`, `CommitSpec`, `Commit`, the link protocol (`linkFile`, `ensureParents`, `lockAncestors`), `CreateFolder`, `ErrOverwriteDenied`, `PathConflict`, `CreateOnlyFailed` |
| [hooks.go](../../internal/items/hooks.go) | `Origin`, `Ref`, `CommitEvent`, `RemovedEvent` (each removed item names the package version it belonged to), `Hooks`, `NoHooks`; `internal/formathost` implements `Hooks` over the format registry ([formats.md](formats.md)) |
| [read.go](../../internal/items/read.go) | `Live` (PostgreSQL only), `ContentError`, `Open` (the verifying reader or a range), `DownloadStats` |
| [journal_links.go](../../internal/items/journal_links.go) | the replay of a format whose files name each other (`formats.ItemLinker`, Q-ARCH-1533): the pointer of a push, and what comes back with it |
| [children.go](../../internal/items/children.go) | `Children`: keyset batches, the cursor, the scan limit; visibility is a callback |
| [delete.go](../../internal/items/delete.go) | `Delete` (at once or by the job), `RunDeleteJob`, `DeleteJobKind` / `DeleteJobSpec`, `DeleteArgs`, `versionChunks` and `wholeVersions` (a version's files in one statement and one batch, Q-STOR-800) |
| [trash.go](../../internal/items/trash.go) | the trash can: `trashFor` (the decision), `trashOp` (one `trash_operations` row), `unitOf` (the package and the version an operation names: one package, a file of no version taking its neighbours', Q-API-540), `trashRows`, `trashReplaced` (the overwrite's entry), the storage settings' row (`StorageSettings`, `SetStorageSettings`, `ValidateTrash`) |
| [purge.go](../../internal/items/purge.go) | the purge of the trash can: `PurgeExpiredTrash` (the collection run), `EmptyTrash` and `RunTrashPurgeJob` (the job `trash-purge`), one walk (`purgeEach`), `purgeFailed` (the log line and the row's `purge_*` columns), `purgePause` |
| [journal.go](../../internal/items/journal.go) | the platform's journal of a removal, an overwrite, a move and a restore (Q-STOR-792, Q-STOR-800, Q-STOR-801): `FilesEntry`, `cutEntries` (whole versions per entry, on the last file of each; a version beyond an entry's bounds in parts, Q-STOR-805), `filesPart` and `changePart` (a part's place, verified by its sum), `overwriteEntry`, `storedEntry` (Q-ARCH-1523), `ChangeEntry` (`removed`, `replaced` and `stored` of `artifact.deployed`, `artifact.copied` and `artifact.moved`), the replay handlers (`artifact.deleted` withholds, `replayChange` withholds `removed` and `replaced` and brings `stored` back, `artifact.restored` lifts), `Withhold`, `Lift` and `Stored` (the `journal.Content` a restore hands the replayer) |
| [restore.go](../../internal/items/restore.go) | the restore and the permanent removal (R-STOR-023): `PlanTrash` and `cutUnits` (Q-STOR-767), `Restore` (a savepoint per unit, `withoutRepublished`, `clearPath`, `untrashVersions`, the `Restorer` hook, `artifact.restored`), `PurgeTrash` (`artifact.purged`), the listings `TrashOperations` and `TrashEntries`, `LivePackages` |
| [copy.go](../../internal/items/copy.go), [copy_report.go](../../internal/items/copy_report.go) | the copy and the move ([files.md](files.md#copy-and-move)): the plan and one transaction of units, each in a savepoint. A copy runs its versions by package name. What its files share is asked once per transaction: `shareSources` (the sources' rows and locks), `sharedFolders` (the target's folders), `copyRun.events` (the audit's rows) |
| [lock_packages.go](../../internal/items/lock_packages.go) | `inPackageOrder`: the package rows of a whole act before its first unit, by repository id, and the end of those no version uses after its last (`Copy`, `Restore`, each transaction of `PurgeTrash`; [Q-STOR-60750](../spec/storage.md#q-stor-60750--an-act-of-several-packages-takes-all-their-package-rows-before-its-first-unit)). `LockPackagesOf` of hooks.go hands the call through a wrapper |
| [stats.go](../../internal/items/stats.go) | `Stats` (the in-memory download counter and its flush), `Served` |
| [item.go](../../internal/items/item.go) | `Item`, `Root`, `ETag`, the kinds |

The statements are in [queries/files.sql](../../internal/meta/postgres/queries/files.sql) and the trash's in
[queries/trash.sql](../../internal/meta/postgres/queries/trash.sql); the package writes no SQL.

## The API

```go
// Build the store once per replica (internal/app/wire_files.go).
func New(o Options) (*Store, error)
type Options struct {
	Runner meta.Runner; Blobs Blobs; Recorder audit.Recorder; Jobs JobEnqueuer
	Hooks Hooks            // the formats' storage hooks; nil runs none
	Storage config.Storage; RecordDownloads bool
	Activity ActivitySink; Stats *Stats; Log *slog.Logger
}

// Spool reads a body into the replica-local spool and hashes it in one pass. The caller closes the result.
func (s *Store) Spool(ctx context.Context, body io.Reader, o IngestOptions) (*Spooled, error)

// Commit stores a spooled body as the file at a path. Not decided here: the committer decided before.
func (s *Store) Commit(ctx context.Context, spec CommitSpec) (CommitResult, error)
type CommitSpec struct {
	Repo      repository.Repository
	Path      repository.Cleaned   // a file path; the root and a folder are refused
	Spooled   *Spooled
	MediaType string
	Declared  Expected             // digests the committer announced, stored as the declared digests
	Verified  Expected             // digests the content was compared with before the commit; the hook's CommitEvent.Verified (Q-ARCH-1381)
	Origin    Origin               // OriginUpload | OriginFill
	UpstreamURL string             // OriginFill; user info is removed
	CreateOnly, MayOverwrite bool
	MayReplace []byte              // without MayOverwrite: the SHA-256 of the one content that may be replaced
	Actor audit.Actor; Source audit.Source; Endpoint string
	Payload any                    // handed to Hooks.OnCommit unchanged
	Extra func(ctx context.Context, tx meta.Tx, it Ref) error // in the transaction, after the row, before the hook
	BeginCommit func()             // the server may now finish the request past the shutdown deadline
	Companions []Companion         // files of the same write, one transaction with the lead (Path, Spooled, MediaType, Declared, Verified, Generated, Payload)
}
type CommitResult struct { Created, Overwritten bool; Item Item; Companions []CommitResult } // Item is read in the commit transaction, so a delete or overwrite right after it cannot empty it

// The rest of the store.
func (s *Store) CreateFolder(ctx context.Context, spec FolderSpec) (FolderResult, error)
func (s *Store) Live(ctx context.Context, repo RepoRef, path string) (Item, bool, error)
func (s *Store) Open(ctx context.Context, it Item, rng *Range) (io.ReadCloser, error)
func (s *Store) Children(ctx context.Context, repo RepoRef, cq ChildrenQuery, visible Visibility) (ChildrenPage, error)
func (s *Store) Delete(ctx context.Context, spec DeleteSpec) (DeleteResult, error)
func (s *Store) RunDeleteJob(ctx context.Context, run *jobs.Run) error
func (s *Store) RemoveIn(ctx context.Context, tx meta.Tx, spec RemoveSpec) error
func (s *Store) DownloadStats(ctx context.Context, itemID int64) (DownloadStats, error)
func (s *Store) Served(ctx context.Context, e ServedEvent)

// Hooks are the formats' storage hooks, injected by the composition root. They run in the transaction of the change.
type Hooks interface {
	OnCommit(ctx context.Context, tx meta.Tx, e CommitEvent) error
	OnItemsRemoved(ctx context.Context, tx meta.Tx, e RemovedEvent) error
}
```

### The three committers

| Committer | `Origin` | `Extra` | `MayOverwrite` | Audit row |
|---|---|---|---|---|
| The generic layer, a `PUT` on `/files/` ([files/deploy.go](../../internal/files/deploy.go)) | `OriginUpload` | `Access.RecordAllowed`: the audit row of the allowed write (R-AUTHZ-029) | decided by `PathsAllowed` for `overwrite` | `artifact.deployed` |
| A format's publish, through `Host.Ingest().Commit` (the format host, with the format contract) | `OriginUpload` | the writer's package rows | decided by the host from the request's index | `artifact.deployed` |
| The proxy's artifact fill ([R-REPO-025](../spec/repositories-and-proxy.md)) | `OriginFill` | the cache-entry upsert, which can name the new item's id | `true` | none; the proxy raises its own event |

A proxy fill, in code:

```go
sp, err := store.Spool(ctx, upstreamBody, items.IngestOptions{ContentLength: -1, Expect: expected})
if err != nil { return err }
defer sp.Close()
_, err = store.Commit(ctx, items.CommitSpec{
	Repo: repo, Path: cleaned, Spooled: sp, MediaType: mt,
	Origin: items.OriginFill, UpstreamURL: finalURL, MayOverwrite: true,
	Extra: func(ctx context.Context, tx meta.Tx, it items.Ref) error {
		return upsertCacheEntry(ctx, tx, it.ID, entry) // rolled back with the item
	},
})
```

### What a failing step leaves

| Failing step | Item row | Ancestor folders | `Extra` rows | Hook rows | Audit row |
|---|---|---|---|---|---|
| the path rules (`checkFilePath`), before the blob is written | none | none | none | none | none |
| the link step (path conflict, create-only, overwrite denied) | none | none | none | none | none |
| `Extra` | rolled back | rolled back | rolled back | not run | not written |
| `Hooks.OnCommit` | rolled back | rolled back | rolled back | rolled back | not written |
| the audit insert | rolled back | rolled back | rolled back | rolled back | not written |

Except for the first row, the blob is already in the object store when the transaction starts; a rolled-back commit leaves it unreferenced and the garbage
collection finds it ([blob-store.md](blob-store.md)). An identical commit (same content at the path) changes no row: `Extra` runs, the
hook and the audit row do not.

### The publication port

`Publish` ([publish.go](../../internal/items/publish.go), `items.Publisher`, Q-STOR-182, Q-STOR-210) is the fourth writer: the generated
items of a job-built index, for a local and for a virtual repository. It spools every file's body, then calls `blob.CommitAll`, so the objects
are written first, outside any transaction, and one link transaction holds the share lock of every blob row. Its link function is the
publication: `linkGenerated` per file (ancestor folders, then insert / touch / replace of the item with `generated` set and `modified_at` from
`GeneratedFile.ModifiedAt`), `removeGenerated` for the paths in `remove` (`DeleteGeneratedItem` and
`sweepAncestors` per path, the links of the removed files revoked at once, R-STOR-112), then the caller's `commit(ctx, tx)` for its own
rows. `commit` may run again (a restarted transaction), like every link function. `ErrSuperseded` (or any error) from `commit` rolls everything
back, and the failed commit queues the written digests for collection. It writes no audit event but
`file.link.revoked` and runs no storage hook. A quota check is not
part of the store, so there is none. Writing into a virtual repository is allowed here; the rule that only the port may do it is the virtual
class's (T-17 WP8).

A client cannot undo it: `linkFile` answers `GeneratedItem()` (409 `generated_item`) for an upload over a generated item unless the commit is a
`Companion` marked `Generated`, and `Delete` answers it before queuing or removing when the subtree holds one it may not take
(`HasGeneratedInSubtree`, and `takesGenerated` over the rows of the removing transaction): a generated item of no version, or of a version
whose lead item (`package_versions.lead_item_id`) is not in the same subtree. One whose version's lead goes in the same delete goes with it
(ADR-484: a NuGet version's folder takes the PDBs its symbol index extracted). `EraseCache` and the deletion of a repository do not go through `Delete`'s request path.

### Removal

`Store.Delete` counts the subtree. At most `storage.delete.max_sync_items` items are checked (`DeleteSpec.Check`, in batches of 1,000
paths, on the rows that are about to be removed), `DeleteSpec.Extra` runs with the paths of the files among those rows (the generic
layer records the allowed write and asks the format's `CheckRemoval`, the ownership of their packages, Q-AUTHZ-161), the files go by id,
`Hooks.OnItemsRemoved` is told per statement of at most 5,000 files, one `artifact.deleted` per file is written, then the folders
deepest first. A larger subtree is checked in full before the job `items-delete` is queued (the highest id the check saw is
`DeleteArgs.MaxID`, Q-STOR-143; its key is `deleteKey`, the whole request and the caller, Q-STOR-867), `Extra` runs in the transaction that queues it with the files the check saw, and the job
removes files in batches of `storage.delete.batch_size`, each batch in its own transaction with its own hook call, then the folders.
A hook that fails stops the batch, rolls it back, and the job is retried.

The store decides nothing in the job either; every job carries the subject that asked (`DeleteArgs.Subject`, the JSON of an
`authz.JobSubject`) and the highest item id the check saw (`DeleteArgs.MaxID`), and `RunDeleteJob` refuses, permanently, a job without
either (Q-STOR-192); `enqueueDelete` queues no job when the check listed nothing. The job is guarded by the `JobGuard` the composition
root installs (`SetJobGuard`, the files service's `DeleteJobGuard`, Q-STOR-190). Before each batch, outside its transaction,
`batchGuard` opens a `BatchGuard`: the guard finds the repository by its ID, reads what the subject holds then and takes the index
installed then; `BatchGuard.Name` is the repository's name at that moment, which the batch's hook event and audit rows use. Inside the
batch's transaction, after the rows are listed, `BatchGuard.files` decides `delete` on every listed file (`Check`) and asks the format
about them (`Removal`, the ownership of R-AUTHZ-018); the cascade guard of the hook calls `Check` too. A folder batch decides its paths
with `Check` before its transaction (`checkFolders`). `refusal` turns an error of kind `Forbidden` or `Unauthenticated` into
`jobs.Permanent`, so a refused path and a withdrawn principal or credential end the job, while a database or an index that does not
answer fails only the attempt. `ErrRepositoryGone` (the repository is gone or being deleted, Q-STOR-191) ends the job as done. A stop
by the guard records `artifact.delete_stopped` (`recordStopped`, the subject as actor, the reason code, the job, the root path, the
items removed so far in `deleteRun`); `jobFailure` reports any error that is not an `errs.Error` with a generic text, its cause in the
log (Q-STOR-193). `EraseCache` removes with the unexported `DeleteArgs.all` set: no bound and no guard, because no request asks for it;
a job's arguments never carry it. The queries take the bound as `bounded` beside `max_id`.

`Store.RemoveIn` is the same removal inside a transaction of the caller, for a format's route that removes the files of a version together with its own rows
(`PackageWriter.DeleteItems`, [formats.md](formats.md), [npm.md](npm.md)): it lists the files of the given paths (a folder path takes its subtree), removes them by id, tells
`Hooks.OnItemsRemoved` in the caller's transaction, writes the `artifact.deleted` events and removes the implicit folders that stay empty. It queues no job: the caller bounds the
number of paths. It decides nothing itself; `RemoveSpec.Check`, when set, receives the files it is about to remove, the subtree of a folder included, and an error refuses the whole
removal. The writer of `Host.Write` sets it, so every file a format's route removes is decided for the request's subject (Q-AUTHZ-257).

A removing transaction (`Delete` at once, `RemoveIn`) never waits for the lock of a folder it emptied ([sweep.go](../../internal/items/sweep.go), Q-NUGET-88). It
may hold a package row that a deploy waits for while that deploy holds the folder `FOR SHARE` (a format's route locks the row before `RemoveIn`, the generic layer
in `DeleteSpec.Extra`), so `removeEmptied` takes the folder with `LockFolderExclusiveFree` (`FOR UPDATE SKIP LOCKED`); a folder another transaction holds stays
for now, and the sweep registered with `meta.Tx.After` removes it after the commit in a transaction of its own, which holds no other lock and waits for the holder,
when it is still empty then, and walks up: through the folders of the deleted subtree (`heldFolder.removing`) as the removal would have, explicit ones
included, and above it through the implicit folders. A held folder the holder removed itself is gone, and the walk goes on from it, because the removal
kept its ancestors only for it (`removedOrGone`). The folder transactions of the job `items-delete` hold nothing else and use the waiting `removeFolderIfEmpty`. A new
removal inside a caller's transaction uses `removeEmptied` and `sweepAncestors`, never the waiting pair.

### The trash can (R-STOR-022)

```mermaid
flowchart LR
  A["Delete (DeleteSpec.Trash)<br/>RemoveIn (RemoveSpec.Trash)<br/>Commit (TrashReplaced)"] --> D{"trashFor: asked, local,<br/>storage_settings.trash_enabled"}
  D -- "no" --> X["DeleteItemsByID: rows go, reason delete"]
  D -- "yes" --> T["TrashItemsByID: rows stay with trashed_at<br/>and the operation; reason trash"]
  T --> O["trash_operations: one row, written<br/>with the first file it takes"]
  P["collection run: PurgeExpiredTrash<br/>job trash-purge: EmptyTrash"] --> R["per operation: PurgeTrashedItems,<br/>reason purge, the operation goes with its last item"]
  R -- "fails" --> F["purgeFailed: log line, purge_* of the row,<br/>next operation"]
```

The caller states whether a removal asks for the trash (Q-STOR-745): `files.Service.Delete`, `PackageWriter.DeleteItems` and a cleanup rule
ask; the remote cache, the system repositories, a format's own retention and the publication port do not. `trashFor` reads the setting in
the removing transaction (Q-STOR-758). A trashed file keeps its row and blob, its hooks are told `Reason: "trash"` with the `Operation`, its
links are revoked as at a delete, its cleanup marks end, and `artifact.deleted` carries `trashed` and `operation`. Folders are removed as
before (Q-STOR-759). The delete job puts the operation's id into `DeleteArgs.Trash` when it is queued; its first batch writes the row. A
cascade of a storage hook joins the operation (`RemoveSpec.Operation`, [formathost/hooks.go](../../internal/formathost/hooks.go)), and the
hooks' scope counts what the operation already holds (`withOperation`), so a later batch does not refuse on the rows an earlier one kept. An
overwrite through `/files/` copies the live row as a trashed entry of the cause `overwrite` before the content is replaced (Q-STOR-746).
`PurgeExpiredTrash` is installed into the collector by the composition root (`blob.Collector.SetTrashPurge`, wire_files.go) and runs at the
start of every collection run: the expired operations oldest first, each in transactions of at most 1,000 items whose hooks see the whole
operation as their scope (`TrashedPathOfOperation`); a purge's cascade (`RemoveIn` with `Reason: "purge"`) purges what the operation holds at
the paths and never a live item (Q-STOR-760). An operation that fails is recorded, logged and passed; the collection run takes it again after its
pause, 15 minutes doubled up to a day, `EmptyTrash` at once ([Q-STOR-859](../spec/storage.md#q-stor-859--a-deletion-that-cannot-be-purged-waits-and-the-others-go)). Every
event of a removal answers what a format with one row per path or per version has to ask before it drops the row: `Held` (`heldPaths`:
live files `FOR SHARE`, then trashed ones, this operation left out) and `InTrash` (`versionInTrash`). After a purge's hook
`DeleteEmptiedVersions` deletes the trashed versions no item belongs to
([Q-STOR-857](../spec/storage.md#q-stor-857--the-item-store-tells-a-hook-what-another-file-still-holds), Q-STOR-858). Every
statement over `items` names `trashed_at` or says with `-- trash:` why it reads trashed rows, held by the rule R-STOR-022 of
[sqlrules.go](../../internal/archtest/sqlrules.go).

A person's removal, a person's overwrite and a restore from the trash in a local repository are journaled whatever the trash setting
(`journals`): each removal batch writes its files, path and digest, as the entry of the last `artifact.deleted` of each slice of about
1,000 files, cut only between versions; an overwrite writes the replaced digest on its own `artifact.deployed`, `artifact.copied` or
`artifact.moved`; a move's removal of its source (`moveSources`, `who.moved`) rides on the moved files' `artifact.moved` beside it, which
`linkUnit` records after the removal (Q-STOR-801), while a file the source format's cascade takes beside them is recorded and journaled as
`artifact.deleted` (`movedEntries`, Q-OCI-57110); a restore the same on `artifact.restored`; the stored file itself rides on the same events for a format with
`Descriptor.StoredJournal` (`Options.StoredJournal`, Q-ARCH-1523), narrowed by a format's `ItemLinker` to what the write was about. The delete job's batch takes along the rest of its versions (`ListVersionFilesInRemoval`), so a version spans
two entries only beyond 10,000 files or 960 KiB of paths (Q-STOR-800); then `cutWithin` makes them the parts of one group, each with
`part: {i, sums}`, and the replayer hands `Withhold` the group as one entry (`filesPart`, `decodeEntry`, Q-STOR-805). The replay
(`Withhold`) moves the live files with the digests through `removeRows` into an operation whose `replay_of` is the deletion's. An
entry whose own audit event the restored database holds is `already in effect` before any file is looked at, in all three
([held.Event](../../internal/journal/held/held.go), Q-ARCH-1524). `Lift` restores what the deletion of the entry holds, by its own operation or by `replay_of`, and `Stored` the one file of its
path and digest (`liftSeeds`, Q-ARCH-1522), both with `RestoreSpec.replay` so they journal nothing again (Q-STOR-792).

**Cascades and links** ([Q-ARCH-1532](../spec/architecture.md#q-arch-1532--the-entry-of-a-removal-names-its-cascade-and-a-sweep-asks-for-one),
[Q-ARCH-1533](../spec/architecture.md#q-arch-1533--the-journal-names-what-a-push-was-about-and-the-replay-asks-the-format-for-the-rest)): what a storage hook's cascade removes joins the entry of the removal it follows
(`takenFiles`); a format's sweep sets `RemoveSpec.Journal` to get an entry, and `RemoveSpec.Why` for the `reason` of its audit events,
which its cascade inherits (Q-ARCH-1545). The hook reads `Replay` of the event and decides what a fact of
the past asks for. For a format with `ItemLinker`, [journal_links.go](../../internal/items/journal_links.go) links a pointer again
(`PointsAt`) and completes what comes back with what its files name (`withNamed`), all of it or nothing. A
target the repository holds only at its `Twin` (a model that is a list's child) is stored from there first (Q-ARCH-1539).

## Tests

| Tier | Where | Proves |
|---|---|---|
| unit | [items_test.go](../../internal/items/items_test.go), [buffers_test.go](../../internal/items/buffers_test.go) | path helpers and subtree bounds, `RepoOf`, the origin names, no credentials in the upstream URL, the statistics buffer keeps what it could not write |
| unit | [path_rule_test.go](../../internal/items/path_rule_test.go) | every way a file or a folder is written refuses the paths no request may name, before it begins; a removal takes them |
| architecture | [archtest_test.go](../../internal/archtest/archtest_test.go) `TestModuleBans` | `items` imports no `authz`; `files` imports no `blob` and no `meta/postgres`; `rawfiles` and `edge` import no `api/v1` |
| integration | [itempublish](../../test/integration/itempublish/publish_test.go) | the publication port: generated items, one transaction with the caller's rows, an identical file changes only `modified_at`, removals and swept folders, `ErrSuperseded` and an injected failure after the items were written roll back everything (the previous generation stays whole, the caller's row is gone), a body that fails while read publishes nothing, refusals, concurrent overlapping publications, 409 `generated_item` for a client's write and delete |
| unit | [journal_test.go](../../internal/items/journal_test.go), [journal_parts_test.go](../../internal/items/journal_parts_test.go) | the entries' slices and bounds, a malformed entry skipped before a statement, a replay without an item store skipping the entries; a version cut into parts replayed whole through the replayer, an incomplete group skipped, a forged part kept out of the group |
| unit | [trash_test.go](../../internal/items/trash_test.go) | the trash decision, the retention's bounds, an operation written once with its first file, the version an operation names, the purge's grouping by repository |
| integration | [trash_test.go](../../test/integration/files/trash_test.go) | `TestR_STOR_022_ADeletionGoesToTheTrash`: a delete, a folder's delete and an overwrite go to the trash in one operation each, no read finds them, the settings under `If-Match` (428, 412, 422), the trash off, the purge (about 2 s, files of bytes) |
| integration | [commit_test.go](../../test/integration/files/commit_test.go) | `TestR_ARCH_009_ItemStoreRunsTheStorageHooksInItsTransaction` (both origins, the order `Extra` → hook → audit, `Extra` sees the new item id, rollback leaves no item, no folder, no `Extra` row, no event; identical commit; overwrite gate; create-only), `TestR_ARCH_008_DeleteRunsOnItemsRemoved` (the hook is told in the synchronous delete and in every batch of the job; a failing hook leaves the files); [sweep_test.go](../../test/integration/files/sweep_test.go) `TestR_STOR_018_ARemovalDoesNotWaitForAFolderAnotherTransactionHolds` (the removal commits under a held folder, the sweep takes it after the holder) |

## Extending

1. A new committer: build a `CommitSpec` with its own `Origin` only if a hook must tell it apart (add the constant in
   [hooks.go](../../internal/items/hooks.go) and its name in `String`); decide before the call; put its own writes in `Extra`.
2. A new step between the hook and the audit row: only in `linkFile` ([commit.go](../../internal/items/commit.go)), with a test in
   [commit_test.go](../../test/integration/files/commit_test.go) that asserts the order.
3. A new statement: add it to `queries/files.sql` and run `make generate`; the package writes no SQL.
