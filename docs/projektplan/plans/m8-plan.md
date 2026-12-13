# M8 · Content operations: the trash can, its restore, copy and move, and promotion

> **State (2026-12-13):** nothing of it is built. Specified in [storage.md](../../spec/storage.md) R-STOR-018, R-STOR-019, R-STOR-022,
> R-STOR-023, R-STOR-119 and the decisions Q-STOR-741 to Q-STOR-750; [api-and-ui.md](../../spec/api-and-ui.md) R-API-027, R-UI-013,
> R-UI-014, Q-UI-2076, Q-UI-2077; ADR-480 and ADR-481 of [decisions.md](../../decisions.md). The owner placed promotion in M8 on 2026-12-12
> ([decisions.md](../decisions.md#2026-12-12--promotion-is-built-with-m8s-copy-and-move)); OCI's OC-P2 is M8-P3 here, OC-8 is M8-4.
> Eighteen packages, 39 builder-days. A package that lands is deleted here in the same commit.

Written by the development agent on 2026-12-13 against `main` at `2aad3a1b5`. Marks: **[V]** read in this repository's code or a test's
record; **[I]** computed or inferred. Builder-days and the seconds of tests to come are estimates [I].

## M8 in one flow

```mermaid
flowchart TB
  DEL["a person's delete, a protocol delete,<br/>a cleanup rule's removal"] --> TR{"local, trash enabled,<br/>not system, not a format's sweep?"}
  TR -- "no" --> GONE["removed for good (today's path)"]
  TR -- "yes" --> OP["one trash operation: items and version rows trashed;<br/>the hooks' cascade into the same operation (M8-P1, M8-1)"]
  OW["a person's overwrite"] --> OE["the replaced content: a trashed row of its own (M8-P1)"]
  OP --> LIST["Trash can: one row per deletion (M8-P2, M8-P5)"]
  OE --> LIST
  LIST -- "Restore" --> BACK["back where it was; version rows untrashed;<br/>OnItemsRestored (M8-P2)"]
  LIST -- "Delete permanently" --> PURGE["reason purge; blobs to the collection"]
  OP -- "retentionDays passed" --> GC["purged by the next collection run (M8-P1)"]
  CP["Copy to… on a version; Copy or Move on a folder"] --> UNIT["units: versions with their closure (M8-P3)"]
  UNIT --> CHK{"read, deploy, overwrite, patterns,<br/>shadowing, quota, per unit"}
  CHK -- "allowed" --> ROWS["item rows on the same blobs;<br/>target's OnItemsCopied (M8-2 to M8-12)"]
  ROWS -- "move" --> RMV["source's removal, reason move"]
```

## The platform, today and what M8 needs

| Topic | Today [V] | What M8 needs | The smallest change | Specified (package) |
|---|---|---|---|---|
| The schema of the trash | `items.trashed_at`, `trashed_by`, `trash_operation`; `items_live_path` and `items_children` partial on `trashed_at IS NULL`, the index `items_trash`; `package_versions.trashed_at` with `package_versions_live` ([00002_storage_core.sql](../../../internal/meta/postgres/migrations/00002_storage_core.sql)); the usage triggers count untrashed rows ([00003_storage_usage.sql](../../../internal/meta/postgres/migrations/00003_storage_usage.sql)) | a row per deletion; trashed bytes in `repository_usage` (Q-STOR-158) | one migration: `trash_operations`, `repository_usage.trashed_bytes`, the storage settings' revision and trash columns | R-STOR-022, Q-STOR-748 (M8-P1) |
| A delete | `Store.Delete` and `RemoveIn` remove for good, `removeRows` sends the reason `delete` ([delete.go](../../../internal/items/delete.go) lines 238 to 268) | a trash for a person's removal and a rule's | `DeleteSpec.Trash`, `RemoveSpec.Trash`, stated by each caller | Q-STOR-745 (M8-P1) |
| An overwrite | in place: `ReplaceFileContent` ([commit.go](../../../internal/items/commit.go) line 505) | the old content restorable | a trashed copy of the row before the replace, for a person's deploy only | Q-STOR-746 (M8-P1) |
| A hook's cascade | `ItemsEvent.Cascade` calls `RemoveIn`, permanent ([formathost/hooks.go](../../../internal/formathost/hooks.go) line 212); formats cascade only when `e.Reason != "trash"` ([helm](../../../internal/formats/helm/hooks.go), [go](../../../internal/formats/go/delete.go), [pypi](../../../internal/formats/pypi/hooks.go), [maven](../../../internal/formats/maven/hooks_remove.go)); OCI keeps a trashed manifest's tags live ([oci/hooks_remove.go](../../../internal/formats/oci/hooks_remove.go)) | a trash's cascade into the trash | `Cascade` passes the reason and the operation to `RemoveIn`; each format cascades on every reason | Q-STOR-744 (M8-P1, M8-1) |
| The restore | `OnItemsRestored` in npm, NuGet, Debian, Terraform, PyPI, Helm, Go, Maven; called only by the kit's `Host.Restore` ([formattest/store.go](../../../internal/formats/formattest/store.go) line 981); Ansible has none (H-852) | the platform's restore | the item store's restore, then the formats' hook | R-STOR-023, Q-STOR-747 (M8-P2, M8-1) |
| The purge | `GCResult.TrashPurged` exists and nothing sets it ([gc.go](../../../internal/blob/gc.go) line 42) | expired entries purged with the collection | a step before the sweep, through the item store with the reason `purge` | R-STOR-022 (M8-P1) |
| Settings | `GET` and `PUT /api/v1/settings/storage` hold `capacity` alone; `PUT` requires it; no revision, no `If-Match` ([storage_settings_api.go](../../../internal/api/v1/storage_settings_api.go)) against R-API-012 | `trash: {enabled, retentionDays}` | the member, the revision and `If-Match` for the whole document; the capacity section sends the tag | Q-STOR-749 (M8-P1) |
| Readers of items | 222 statements of `internal/meta/postgres/queries/` name `items`, 48 do not name `trashed_at` (a scan of the `.sql` files; SQL in Go strings not scanned) | no trashed row read where a live one is meant | a rule of [sqlrules.go](../../../internal/archtest/sqlrules.go); the 48 fixed or marked | Q-STOR-750 (M8-P1) |
| Copy and move | no operation; the contract's hooks are `OnCommit` and `OnItemsRemoved` ([items/hooks.go](../../../internal/items/hooks.go)); Maven's `OnCommit` refuses what is not its deploy ([maven/hooks.go](../../../internal/formats/maven/hooks.go)) | units by version, rows in the target | `ItemsCopier`, `VersionCopier`, `NoCopy`; the engine in the item store | Q-STOR-741 to Q-STOR-743, ADR-480 (M8-P3) |
| Placing an item from another repository | `Ingestor.Link` commits an item with another item's content, one at a time, through `OnCommit` ([host.go](../../../internal/formats/host.go) line 145) | many items, rows from rows | the engine inserts item rows on the same blobs itself; `Link` stays the protocol's | Q-STOR-741 (M8-P3) |
| The kit | one repository per host (`Host.ref`, [formattest/host.go](../../../internal/formats/formattest/host.go) line 125); checks up to 30; check 9 replays removal and restore | a copy into a second repository | a second repository on the kit's host; check 31 | ADR-480 (M8-P3) |
| Audit | `artifact.deployed`, `artifact.deleted`, `artifact.delete_stopped` ([events_files.go](../../../internal/audit/events_files.go)) | `trashed`, `artifact.restored`, `artifact.purged`, `artifact.copied`, `artifact.moved` | the event definitions | R-OPS-037, Q-STOR-748 (M8-P1, M8-P2, M8-P3) |
| Screens | the delete dialog says "deleted for good" ([repository-content.ts](../../../web/src/app/features/repositories/content/repository-content.ts) lines 645 to 656); the version page has no copy ([package-version-view.ts](../../../web/src/app/views/packages/package-version-view.ts)); Settings › Storage has no trash section ([storage/](../../../web/src/app/features/settings/storage)) | the dialogs and the trash pages | below | R-UI-013, R-UI-014 (M8-P4, M8-P5) |

**Where FULL.md, the catalog and the spec differed from the code** (FULL.md is the orchestrator's to correct):

| Said | Read on 2026-12-13 | Verdict |
|---|---|---|
| R-STOR-019: "move updates repository and path" | the format's rows, npm's move tombstone, file links and statistics are keyed by repository and item [V] | a copy and a removal `move` (Q-STOR-743) |
| R-STOR-019: "format plug-in hooks run for both repositories" | no copy hook in the contract [V] | `ItemsCopier` (Q-STOR-741, ADR-480) |
| R-STOR-119: "integration (generic, about 1 s): a version of two files" | generic has no versions (R-STOR-039) | the case is npm's (R-STOR-119 corrected) |
| R-STOR-022: `retention: "336h"`, "retention policies unless they bypass it" | the API's durations are integers named by unit; no rule has a bypass [V] | `retentionDays` (Q-STOR-749); a rule's removal goes to the trash (Q-STOR-745) |
| R-STOR-022/R-API-012: the storage settings carry a revision and `If-Match` | the built `PUT` has neither [V] | built with M8-P1 (Q-STOR-749) |
| R-STOR-023: a restore to another `target` | a second copy engine | dropped; a restore and then a move (Q-STOR-747) |
| `ItemsEvent`'s comment: a cascade follows the reason | `Cascade` is permanent; formats cascade only on a permanent removal [V] | Q-STOR-744, ADR-481 |
| Q-STOR-740: "when it is built is the owner's" | the owner answered on 2026-12-12 | status corrected |

## Packages

| ID | Content | Requirements | Files | Tests: tier, data, seconds [I] | Builder-days [I] | Depends on |
|---|---|---|---|---|---|---|
| **M8-P1** | The trash engine: a person's delete, a protocol delete and a rule's removal trash in a local repository; the overwrite's trashed row; `Cascade` by reason into the same operation; `trash_operations`; the purge of expired entries in the collection run; the settings member with revision and `If-Match`; trashed bytes in `repository_usage`; the SQL rule and the 48 statements; `artifact.deleted` with `trashed` | R-STOR-018, R-STOR-022, Q-STOR-744 to Q-STOR-746, Q-STOR-748 to Q-STOR-750, H-2579 | [delete.go](../../../internal/items/delete.go), [commit.go](../../../internal/items/commit.go), `internal/items/trash.go` (new), [formathost/hooks.go](../../../internal/formathost/hooks.go), [formathost/writer.go](../../../internal/formathost/writer.go), [files/delete.go](../../../internal/files/delete.go), [cleanup/run.go](../../../internal/cleanup/run.go), [gc.go](../../../internal/blob/gc.go), a migration, `queries/trash.sql` (new) and the 48 statements, [sqlrules.go](../../../internal/archtest/sqlrules.go), [storage_settings_api.go](../../../internal/api/v1/storage_settings_api.go), `api/openapi.yaml`, [capacity-section.ts](../../../web/src/app/features/settings/storage/capacity-section.ts) (sends the tag), [events_files.go](../../../internal/audit/events_files.go) | unit: the item store's trash, overwrite and cascade, the settings' validation (under 1 s); archtest: the rule (0.1 s); integration `files`: a delete and an overwrite go to the trash, the listing leaves them out, `PUT` without `If-Match` 428 (about 3 s, files under 1 KiB); `cleanup`: a rule's removal is trashed (about 1 s) | 5.5 | lands after M8-1 |
| **M8-P2** | The restore and the permanent removal: `GET /trash-can/operations` and `/items`, `POST /restorations` (whole units, skip and `overwrite`, re-published versions, the shadowing check, `OnItemsRestored`, a format's refusal), `DELETE /items`, `POST /purge`; the job `trash-restore` above the sync limit; `artifact.restored`, `artifact.purged` | R-STOR-023, Q-STOR-747, Q-STOR-748, R-API-027; closes H-3260 | `internal/items/restore.go` (new), `internal/api/v1/trash_api.go` (new), `api/openapi.yaml`, [events_files.go](../../../internal/audit/events_files.go) | unit: units, skips, version rows (0.5 s); integration `files`: restore of an operation, an occupied path skipped then replaced, a permanent removal, `retentionDays` 0 and a collection run counting `trashPurged`, the job path with the sync limit lowered (about 3 s, files under 1 KiB); `npm`: a version deleted and restored, its packument lists it, its tombstone lifted, over HTTP without the client (about 1 s) | 3.5 | M8-P1 |
| **M8-P3** | The copy and move engine: `POST /content/copy` and `/move`, the version route of R-STOR-119; units by version and closure; the checks per unit (read, deploy, overwrite, patterns, shadowing, quota) in savepoints; `dryRun` by rollback; generic as a target of every format and a generic source by the target's raw deploy; the jobs `items-copy` and `items-move`; `ItemsCopier`, `VersionCopier`, `NoCopy`, the R-ARCH-008 tables, `contract.txt`; kit check 31 with a second repository and the test format's copier; `artifact.copied`, `artifact.moved` | R-STOR-019, R-STOR-119, Q-STOR-741 to Q-STOR-743, R-API-027 | `internal/items/copy.go` (new), `internal/files/copy.go` (new), [formats.go](../../../internal/formats/formats.go), [hooks.go](../../../internal/formats/hooks.go), `internal/formats/testdata/contract.txt`, [architecture.md](../../spec/architecture.md) R-ARCH-008, `internal/formats/formattest/checks_copy.go` (new), [formattest/host.go](../../../internal/formats/formattest/host.go), [testformat](../../../internal/formats/formattest/testformat/format.go), `internal/api/v1/content_api.go` (new), `api/openapi.yaml`, `internal/audit/events_copy.go` (new), [formats.md](../../developer/formats.md) | unit: units, closure, rollback (under 1 s); kit check 31: milliseconds per format, skipped with the reason of `NoCopy`; integration `files`: a generic copy twice (`unchanged`), a move, a dry run without `deploy` (`forbidden`), `quota_exceeded`, a generic file into npm (`not_a_package`), the job path (about 3 s, files under 1 KiB) | 6 | none |
| **M8-P4** | The copy and move dialog: the target repository; the folder browse and the preview for generic; a version's **Copy to…** with **Advanced** for a format that renames; the dry run's report by version | R-UI-013, Q-UI-515, Q-UI-2077, R-STOR-119 | `web/src/app/features/repositories/content/copy-dialog.ts` (new), [repository-content.ts](../../../web/src/app/features/repositories/content/repository-content.ts) and its template, [package-version-view.ts](../../../web/src/app/views/packages/package-version-view.ts) and its template, the render screens | web unit (about 1.5 s); renders: both schemes, wide and narrow, generic and npm (about 6 tests, 1 runner-minute, only when these screens change) | 3 | M8-P3 |
| **M8-P5** | The trash screens: the repository's page and **Trash can** in its header menu, `/admin/trash` with **Empty trash can**, the section **Trash** of Settings › Storage, the delete dialog's two texts | R-UI-014, Q-UI-516, Q-UI-2076 | `web/src/app/features/repositories/trash/` (new), [repositories.routes.ts](../../../web/src/app/features/repositories/repositories.routes.ts), the admin route, `web/src/app/features/settings/storage/trash-section.ts` (new), [repository-content.ts](../../../web/src/app/features/repositories/content/repository-content.ts) (the texts) | web unit (about 1.5 s); renders: the list with an image's and a generic deletion, the details, the restore with a taken path, both schemes, wide and narrow (about 6 tests, 1 runner-minute, only when these screens change) | 2.5 | M8-P2 |
| **M8-P6** | `Register` requires `ItemsCopier` or `NoCopy` of every format with package names and a local class; Hugging Face's and ClamAV's reasons | ADR-480 | [formats.go](../../../internal/formats/formats.go), [huggingface](../../../internal/formats/huggingface), [clamav](../../../internal/formats/clamav) | unit: one case (under 0.1 s) | 0.5 | M8-2 to M8-12 |
| **M8-1** | The formats' trash: the six formats that cascade (Helm, Go, PyPI, Maven, OCI, Ollama [V]) cascade on every reason: Helm's `.prov`, Go's `.mod`, PyPI's companions, Maven's `.asc`, OCI's and Ollama's tags of a trashed manifest; OCI's sweeps count a trashed item's references as live (to verify: they may already, as the rows stay, R-OCI-007); Ansible's `OnItemsRestored` | Q-STOR-744; closes H-3320, H-3391, H-3324, H-852 | `internal/formats/{helm,go,pypi,maven,oci,ollama,ansible}/hooks*.go`, [go/delete.go](../../../internal/formats/go/delete.go), [sweep.go](../../../internal/formatdata/oci/sweep.go), [sweep_untagged.go](../../../internal/formatdata/oci/sweep_untagged.go), [checks.go](../../../internal/formats/formattest/checks.go) (check 9 asserts the companion's trash) | unit per format (about 0.05 s each); kit check 9 (milliseconds per format) | 2 | none |
| **M8-2** | npm's copier; the version route's and the shadowing case of R-STOR-019 | R-STOR-019, R-STOR-119, R-NPM-008 | `internal/formats/npm/copy.go` (new), its descriptor | kit check 31; integration `npm`: the version route, `target_path_fixed`, the shadowing case (about 1 s) | 1.5 | M8-P3 |
| **M8-3** | NuGet's copier: `nuget_version_exists`, `nuget_version_deleted`, the generated `.nuspec`, symbols | R-STOR-019, R-NUGET-005, R-NUGET-006 | `internal/formats/nuget/copy.go` (new) | kit check 31; integration `nuget`: a move leaves a tombstone, the move back is refused (about 1 s) | 1.5 | M8-P3 |
| **M8-4** | OCI's `VersionCopier` (the closure of Q-OCI-323), its copier, a rename, `oci_not_cached` (OC-8) | R-OCI-059, R-STOR-119 | `internal/formats/oci/copy.go` (new) | kit check 31; integration `oci`: R-OCI-059's case (about 2 s, an index of two platforms of tiny layers) | 2.5 | M8-P3 |
| **M8-5** | Maven's copier: a version's files and every build of a snapshot; no rename | R-MVN-011, R-MVN-025 | `internal/formats/maven/copy.go` (new) | kit check 31 | 1 | M8-P3 |
| **M8-6** | PyPI's copier: files, companions, yanks | R-PYPI-012 | `internal/formats/pypi/copy.go` (new) | kit check 31 | 1 | M8-P3 |
| **M8-7** | Helm's copier: archive and `.prov`, the target's index revision | R-HELM-012 | `internal/formats/helm/copy.go` (new) | kit check 31 | 1 | M8-P3 |
| **M8-8** | Go's copier: `.zip`, `.mod`, `.info`; the target's checksum database | R-GO-009 | `internal/formats/go/copy.go` (new) | kit check 31 | 1 | M8-P3 |
| **M8-9** | Debian's copier: the coordinates travel, the target's index build is queued | debian.md (the coordinates travel with the file) | `internal/formats/deb/copy.go` (new) | kit check 31 | 1.5 | M8-P3 |
| **M8-10** | Ansible's copier: version rows and documentation rows | R-ANS-012 | `internal/formats/ansible/copy.go` (new) | kit check 31 | 1.5 | M8-P3 |
| **M8-11** | Terraform's copier: `SHA256SUMS` signed with the target's keys, its documentation rows | R-TF-011, R-TF-021 | `internal/formats/terraform/copy.go` (new) | kit check 31 | 2 | M8-P3 |
| **M8-12** | Ollama's `VersionCopier` and copier, a closure like OCI's | R-STOR-119 | `internal/formats/ollama/copy.go` (new) | kit check 31 | 1.5 | M8-P3 |

M8: 39 builder-days [I], 21 of the platform and 18 of the formats. **Two packages can start at once: M8-P1 and M8-P3**; they share no
file but `api/openapi.yaml` (other operations) and the package `internal/items` (other files). M8-1 can start at once too and must land
before M8-P1: the trash would otherwise make H-3320, H-3391 and H-3324 live.

| Builder | Days 0 to 13.5 | Then |
|---|---|---|
| A | M8-1 (0 to 2), M8-P1 (2 to 7.5), M8-P2 (7.5 to 11), M8-P5 (11 to 13.5) | M8-3, M8-5, M8-6, M8-7, M8-8, M8-9 (13.5 to 20.5) |
| B | M8-P3 (0 to 6), M8-2 (6 to 7.5), M8-4 (7.5 to 10), M8-P4 (10 to 13) | M8-10, M8-11, M8-12 (13 to 18), M8-P6 (20.5 to 21) |

The longest chain is the trash's: M8-1, M8-P1, M8-P2, M8-P5, 13.5 days (11.5 with M8-1 on a third builder). The copier packages of the
formats share no file: with four builders M8 ends in about 12.5 days.

## The tests and what they cost in CI

| Tier | M8 [I] | Every push gains [I] |
|---|---|---|
| Unit | about 3 s of package time: the trash, the restore, the copy engine, the settings, the formats' cascades (about 0.05 s per format) | under 2 s of the unit job |
| Archtest | the SQL rule over every statement already parsed | about 0.1 s |
| Kit | check 31 (copy) and check 9's trash assertions: milliseconds per format | nothing measurable |
| Integration | `files` about 9 s (P1 3, P2 3, P3 3), `cleanup` 1, `npm` 2 (P2 1, M8-2 1), `nuget` 1, `oci` 2; payloads under 1 KiB, an image of tiny layers | about 15 s summed, spread over the shards by `weights.txt`; the most one shard gains is the 9 s of `files` |
| e2e | none: no client does anything differently for a copy or a trash; promotion's client-side copy (`oras cp -r`) stays the guide's | 0 |
| Renders | about 12 tests, about 2 runner-minutes | only in the selection of a push that changes those screens |
| Nightly | nothing new | 0 |

**With 25 formats:** a format adds its copier's kit check and its trash cascade's kit assertions (milliseconds) and nothing to another
format's area or leg; an integration case only where its spec's acceptance names one (as OCI's R-OCI-059 and NuGet's move). What is the
same for every format (the trash, the restore, units, the checks, the dry run, the job path) is tested once, in `files`, with generic.

## Screens

| Screen | Plain path | Details on demand | Package |
|---|---|---|---|
| A version's page | **Copy to…**: the target repository, **Dry run**, **Copy**; title "Copy lib 4.3" | another name and version under **Advanced**, only where the format renames (OCI) | M8-P4 |
| A folder's or a file's toolbar | **Copy**, **Move**: the target repository; for generic its folder and the preview of the full path | conflict handling (`overwrite`), the dry run's report | M8-P4 |
| The delete dialog | "goes to the trash can, restorable for 14 days", or "is deleted for good" | — | M8-P5 |
| A repository's trash can | one row per deletion, named "lib 4.3" or the path; who, when, size, days left; **Restore**, **Delete permanently** | the row's files with their hashes and a copy action; **Restore and replace** for a taken path | M8-P5 |
| `/admin/trash` | every repository's deletions | **Empty trash can** (type `empty`) | M8-P5 |
| Settings › Storage › Trash | on, 14 days, as values in the fields | — | M8-P5 |

Every list grows the page (R-UI-215), every load shows the spinner (R-UI-217), the trash list reads itself again while a restore runs
(R-UI-213), and no hash names a row (R-UI-283). Every screen is rendered in both schemes, wide and narrow, before it lands.

## Questions for the owner

None open. What could have been asked follows from his rules or from the product's purpose, and is decided and recorded:

- A cleanup rule's removal goes to the trash (Q-STOR-745): the trash is for a person's mistakes, and a rule wider than meant is the one
  that removes many versions at once; quotas free at once.
- A move ends file links and download statistics (Q-STOR-743): pre-alpha, no compatibility to keep; one engine instead of a re-keying of
  every format's rows.
- The restore to another place is dropped (Q-STOR-747): simple by default; a restore and a move do it.
- The trash can lists deletions, not items (Q-UI-2076): a hash is a detail.
- The order: M8-P1 and M8-P3 in parallel, the formats' copiers after M8-P3 — the cost (39 builder-days) is the size of what M8 asks for.
