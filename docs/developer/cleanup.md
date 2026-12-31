# Cleanup rules

The cleanup rules remove versions of packages (the files of a format without versions) by conditions, at once or after a scheduled
deletion a person executes or a time comes to ([storage.md](../spec/storage.md) R-STOR-037 to R-STOR-042,
[ADR-332](../decisions.md#adr-332--cleanup-rules-one-engine-over-every-formats-versions)). This page is the engine's map: what to
have in your head before you touch it, where each part lives, and how a run goes.

```mermaid
flowchart LR
  api["management API<br/>cleanup_api.go"] -->|create, trigger, keep| svc["cleanup.Service"]
  disp["task cleanup-dispatch<br/>every minute"] -->|due rules, due marks, waiting runs| svc
  svc -->|gate: lock cleanup_run_gate| job["job cleanup-run<br/>queue default"]
  job --> exec["executor<br/>run.go"]
  exec -->|select| sel["eval<br/>select.go"]
  exec -->|"RemoveIn under the package lock"| items["items.Store"]
  items -->|OnItemsRemoved| fmt["format's storage hook"]
  items -.->|blob refs released| gc["gc, oci-sweep, ollama-sweep, orphan-sweep"]
```

## What to know first

- **A unit** is a version (`package_versions`) of a format with package names, or a file (`items`) of one without (generic). A
  repository's rule that names versions in a generic repository whose setting names a module layout (`Format.Modules`, R-GENERIC-012)
  reads the files twice: `moduleFiles` gathers each module's versions and decides over them as over a package's, then `files` acts on
  the files of the selected versions. A remote OCI or Ollama repository's unit is a tag it lists, a cache entry named by its negative
  id (`cacheLayoutOf`, formats/oci.md Q-OCI-342, formats/ollama.md Q-OLL-64): `unitsOf` answers it, and `removeSelected` removes it
  as the cache evicts (`removeCached`) instead of through `pathsOf` and the trash can. A rule with `keepNewestRevisions` has a Conan
  recipe revision as its unit (`Unit.OfVersion`, `Revised`; formats/conan.md Q-CONAN-10510): the item of its manifest names it in marks
  and exceptions, `pathsOf` names its files and its binaries' one by one, as a remote's storage hook takes no more than that.
- **A rule never removes the package's latest version**, a version its format protects, one the format withholds, or one a person
  kept. Everything else is the conditions' (AND) and the patterns'.
- **Matched, then selected or kept** (Q-STOR-790): `eval.matched` is what the conditions and patterns pick (the newest N of
  `keepNewest` are not matched); `eval.Package` splits it into the selection and the `Held` units with their `Reason`s. Every run writes
  a held unit as a `kept` item with its reasons and counts it in `kept`; a marking run and an execution drop its mark.
- **Every removal is evaluated twice**: on the page the run read, then again in the transaction that holds the package's row, with the
  format's protections read again after the lock. An execution of marks removes only marked units the rule still selects.
- **Runs are rows, jobs only carry them.** A run gets its job only when a slot under `cleanup.max_concurrent_runs` is free; the start
  happens under the lock of `cleanup_run_gate`, in the transaction that queues a run, at a run's end and in the dispatch. A
  transaction that takes both the gate and a run's row takes the gate first: queueing a run of the same rule waits for that row with the
  gate held, and a run's end starts others. A change of one run's row alone that takes nothing after it (`Stop`, the progress) needs no
  gate; the disable-all takes the rows of many and locks it.
- **The projects take turns** (Q-STOR-869) at the waiting places (`CleanupRunsWaiting`), at a free slot (`CleanupRunsQueued`) and in a
  dispatch (`CleanupRulesDue`, `CleanupRulesWithDueMarks`); the order is the statements', the instance-wide rules are one project more.
  Code that ends a run passes its ID to `startQueued`, so that the slot goes to another project first.
- **A remote repository is eligible** (the owner's O2 "b"): `cleanup.Eligible` is the one function that decides which repositories have
  rules. A rule reaching a remote carries the warning `remote_cache`.

## Files

| File | Responsibility |
|---|---|
| [internal/cleanup/model.go](../../internal/cleanup/model.go) | Rule, Spec, Conditions, Run, Mark and the constants of lifetimes, actions, executions, kinds and statuses |
| [internal/cleanup/validate.go](../../internal/cleanup/validate.go) | The validation of a rule in its scope (`validate`), `Eligible`, the warnings |
| [internal/cleanup/select.go](../../internal/cleanup/select.go) | The engine's port of a format (`Format`, `NoFormat`), the order, the latest version, the conditions and the release lines: pure functions |
| [internal/cleanup/service.go](../../internal/cleanup/service.go) | Create, replace, delete, disable all (the rules, then every open run through `stopRun`, the path of a single stop), trigger, the gate (`enqueueRun`, `startQueued`), stop, the reads |
| [internal/cleanup/draft.go](../../internal/cleanup/draft.go) | The preview of an unsaved rule (`PreviewDraft`, Q-STOR-554): the executor of a stored preview with its items kept in memory, nothing written |
| [internal/cleanup/run.go](../../internal/cleanup/run.go) | The job's handler: the executor, its checks before every batch, preview, mark, the removal of a package, files, finish, the report |
| [internal/cleanup/marks.go](../../internal/cleanup/marks.go) | Marks, Keep, exceptions, the marks of versions, of a Conan version's revisions (`MarksOfRevisions`) and of files (a file's own or its version's) for their reads, the selectors of an instance-wide rule |
| [internal/cleanup/cachedtags.go](../../internal/cleanup/cachedtags.go) | A remote OCI or Ollama repository's cached tags: the units, the graph of a name's tag entries, manifests and items (`readCacheGraph`), what a removal takes and frees (`removal`, `freed`), `removeCached`; what the two formats do differently (`cacheLayouts`: OCI's attachments, Ollama's children stored as blobs and its rows) |
| [internal/cleanup/revisions.go](../../internal/cleanup/revisions.go) | A Conan version's recipe revisions: the formats that have them (`hasRevisions`), the units, the newest N per version (`matchedRevisions`), whom an exception keeps when the rule's unit changes (`keptBy`) |
| [internal/cleanup/served.go](../../internal/cleanup/served.go) | A Bastion's reports (bastion.md R-BAS-140): `skipServed` notes a repository as `skipped` while a registration that distributes it is overdue with its reports of cache hits or lost one within the rule's days (`BastionServedUnknown`), only for a rule with `notDownloadedForDays` |
| [internal/cleanup/dispatch.go](../../internal/cleanup/dispatch.go) | The task `cleanup-dispatch`: lost runs, due rules, due marks, waiting runs, the history's retention, the gauge; a rule that fails keeps no other from its time (`jobs.Failures`, Q-STOR-859) |
| [internal/meta/postgres/queries/cleanup.sql](../../internal/meta/postgres/queries/cleanup.sql) | Every statement; rows go out as JSON documents |
| [internal/meta/postgres/migrations/00204_cleanup_rules.sql](../../internal/meta/postgres/migrations/00204_cleanup_rules.sql) | `cleanup_rules`, `cleanup_runs`, `cleanup_run_items`, `cleanup_marks`, `cleanup_exceptions`, `cleanup_run_gate` |
| [internal/meta/postgres/migrations/00274_cleanup_kept.sql](../../internal/meta/postgres/migrations/00274_cleanup_kept.sql) | the run's count `kept`, an item's `reasons`, the item status `kept` |
| [internal/meta/postgres/migrations/00278_cleanup_cached_tags.sql](../../internal/meta/postgres/migrations/00278_cleanup_cached_tags.sql) | `entry_id` of `cleanup_marks` and `cleanup_exceptions`: a mark or an exception on a cached tag, deleted with its entry (Q-OCI-343) |
| [internal/meta/postgres/migrations/00384_cleanup_revisions.sql](../../internal/meta/postgres/migrations/00384_cleanup_revisions.sql) | `revised_at` of a run's item: a Conan revision's time |
| [internal/api/v1/cleanup_api.go](../../internal/api/v1/cleanup_api.go) | The operations of the tag `cleanup`, their permission decisions, the member `cleanup` of a version's, its repositories', a file's and a folder's rows' reads (storage.md Q-STOR-798); `cleanupListedRule` is an instance-wide rule in a repository's list, `csvSafeRow` a row of the report |
| [internal/app/wire_cleanup.go](../../internal/app/wire_cleanup.go) | The engine built at its first use, the bridge to the formats, the job kind and the task, the metrics |
| [internal/config/cleanup.go](../../internal/config/cleanup.go) | The keys `cleanup.*` |

## A run

1. A trigger (a person's `POST …/runs` or `…/execute`, the dispatch, a one-time rule due at its creation) inserts a `queued` run with
   the rule's snapshot, records `cleanup.run.started` or `cleanup.marks.executed`, locks the gate and starts the waiting runs a
   slot is free for, the projects in turns: each gets its job `cleanup-run` and the status `running`.
2. The job's handler (`RunJob`) reads the run, builds the executor from the snapshot and walks the repositories the rule reaches
   (one, or every eligible repository the instance-wide selectors and formats name). A rule with `notDownloadedForDays` first asks whether
   a Bastion leaves the repository's downloads unknown (`skipServed`); if so the run writes one `skipped` item with the reason and goes on
   to the next repository.
3. Per repository it reads the format's withheld versions once, then pages of packages (`cleanup.batch_size`; an execution pages the
   packages of its due marks). Before every page `check` reads the run's status, the deletion pause (a run that removes) and the bounds.
4. Per package: the units without the withheld, the rule's selection without protections, and only when it matches anything the
   format's protections (with their reasons) and the selection again; the withheld units it matches are held as `withheld`
   (`eval.Withheld`, Q-STOR-791). A preview records the selected and the kept units; a marking run writes marks and drops the marks of
   units no longer selected or now kept, one transaction and one `cleanup.version.marked` per page; a removing run calls
   `removePackage`.
5. `removePackage`: a transaction locks the package's row, reads its units and the rule's exceptions and marks again, asks the format's
   protections again, selects, and removes the selected units' files through `items.Store.RemoveIn` as `system:cleanup`; an execution
   drops the marks of units the rule no longer matches (`unmatched`) and of those a protection now keeps (`kept`). A failure is tried
   again unit by unit; a unit that fails alone is a `failed` item.
6. `finish` writes the counters and the status, records `cleanup.run.finished` and starts the next waiting run. A release for a drain
   leaves the run `running` for the next worker; a lost worker's run is failed `worker_lost` by the dispatch.

## The formats' part

The engine asks a format through its port `cleanup.Format`; [wire_cleanup.go](../../internal/app/wire_cleanup.go) builds it from the
format contract's optional `formats.VersionLiner` (release lines) and `formats.CleanupProtector` (protected versions), both found by
`CapabilitiesOf` ([internal/formats/cleanup.go](../../internal/formats/cleanup.go), package W82-B), and from the view adapter's
`Withheld`. The protector is asked once per page, for the packages the rule matches a version of (`protections` of
[run.go](../../internal/cleanup/run.go), Q-STOR-829), and again for one package under its row lock. A protector's `formats.Protection` (kind and detail) becomes a `cleanup.Reason`,
sorted by kind and detail without duplicates; a new kind is added to the enum of `CleanupKeptReason` in [api/openapi.yaml](../../api/openapi.yaml) and worded in
`keptReasonText` ([cleanup-model.ts](../../web/src/app/features/cleanup/cleanup-model.ts)), and
`TestR_STOR_042_ARunsKeptItemsSayWhyAsTheAPIDeclares` fails until the enum has it. A format without a `VersionLiner` has the two conditions of release lines refused with the contract's `NoVersionLine`
sentence (422 with the reason `not_for_kind`); without a protector it protects nothing of its own. `Modules(repo)` is the format's `formats.ModuleLayouter` read on the repository's
document, nil for none.

## Tests

| Test | Tier | Time | Data |
|---|---|---|---|
| [select_test.go](../../internal/cleanup/select_test.go): each condition, their AND, the latest, keep newest, protected and kept versions, release lines per line, patterns, the order of unranked strings, files, the versions of modules (`TestR_GENERIC_012_*`), the execution's re-check | unit | milliseconds | none |
| [kept_test.go](../../internal/cleanup/kept_test.go): a kept version of every reason kind in a preview, an apply and an execution; a withheld version matched in the order of all; a module's file with its version's reasons; the unsaved preview's kept sample; the format asked once per page (`TestR_STOR_042_*`) | unit | milliseconds | none |
| [cachedtags_test.go](../../internal/cleanup/cachedtags_test.go): a remote OCI or Ollama repository's cached tags selected by fetch date, last pull and keep newest (Ollama's unranked), kept by an exception; what a removed tag takes (its manifest, an index's or a list's children, OCI's attachments, a blob only it names, the rows that go) and keeps (a shared layer, another tag's manifest, a pin by digest, a file the eviction keeps); an Ollama row without its item holds nothing (`TestR_STOR_039_*`) | unit | milliseconds | none |
| [revisions_test.go](../../internal/cleanup/revisions_test.go): the newest N of each version kept with the other conditions, the formats and conditions it is refused with, an exception across a change of the unit, the editor's formats (`TestR_STOR_037_*`, `TestR_STOR_038_*`, `TestR_STOR_041_*`) | unit | milliseconds | none |
| [validate_test.go](../../internal/cleanup/validate_test.go): the defaults, the required condition, schedules, executions per lifetime, conditions per format, scopes, the reserved key, the remote warning | unit | milliseconds | none |
| [test/integration/cleanup](../../test/integration/cleanup): preview, mark, the badge on a version and on its tarball's read and folder, Keep, the execution with a download since; a deleting rule, a mark whose time came through the dispatch, the gate at one run, a generic repository, one in the Maven 2 layout (keep the newest two, the latest-version lookup), an instance-wide rule that marks in two repositories and what the list of one says of it, disable-all with a queued and a running run; the turns of the projects ([turns_test.go](../../test/integration/cleanup/turns_test.go)): places, slots after every end of a run, the dispatch at two rules; the kept latest version with its reasons in the items and the report, the exception after Keep | integration | about 25 s with two replica starts | 11 npm versions and 11 files of a few hundred bytes at most |
| [test/integration/conanlocal/cleanup_test.go](../../test/integration/conanlocal/cleanup_test.go): a rule that keeps the newest revision marks the older two of three (shown on a binary's file, counted as scheduled bytes), one is kept by a person, the other goes to the trash can with its binary; the rule changed to versions loses its marks | integration | about 1.5 s | six revisions of a few hundred bytes |
| [test/integration/ociremote/cleanup_test.go](../../test/integration/ociremote/cleanup_test.go), [test/integration/ollamaremote/cleanup_test.go](../../test/integration/ollamaremote/cleanup_test.go): a rule on a remote OCI or Ollama repository previews, marks and removes the older of two cached tags; the scheduled figure counts the marked tag's manifest; the shared layer stays, the other tag is served from the cache with its manifest as lead file, the removed tag is fetched again | integration | about 10 to 20 s each with one replica start | two images or models of a few hundred bytes |

## The screens

The screens of the rules (api-and-ui.md R-UI-282) are [web/src/app/features/cleanup](../../web/src/app/features/cleanup); the page
[web-ui.md](web-ui.md#the-cleanup-screens) maps them.

## Adding a condition

1. Add the member to `Conditions` ([model.go](../../internal/cleanup/model.go)) and to `any()`; decide it in `dateConditions` (a unit
   alone) or `Package` (a package's order) in [select.go](../../internal/cleanup/select.go), with a case in
   [select_test.go](../../internal/cleanup/select_test.go).
2. Refuse it in `checkConditions` ([validate.go](../../internal/cleanup/validate.go)) where a format cannot answer it, or beside a condition
   of another unit (`Conditions.revisions`).
3. Add it to `CleanupConditions` in [api/openapi.yaml](../../api/openapi.yaml) and run `make generate`.
4. Write it into R-STOR-038's table ([storage.md](../spec/storage.md)).
5. Offer it in the editor ([cleanup-rule-editor.html](../../web/src/app/features/cleanup/cleanup-rule-editor.html)), say it in
   `conditionTexts` and decide which formats offer it in `capsOf` ([cleanup-model.ts](../../web/src/app/features/cleanup/cleanup-model.ts)).
