# Index builds shared by every format (`internal/formats/indexbuild`)

What every format that builds its index from rows shares, and what stays the format's. The requirements are
[R-REPO-081](../spec/repositories-and-proxy.md#r-repo-081--index-builds-of-a-format-that-builds-its-index),
[R-API-090](../spec/api-and-ui.md#r-api-090--the-index-state-of-a-repository) and
[R-UI-291](../spec/api-and-ui.md#r-ui-291--the-index-panel); the decisions are Q-REPO-645 to Q-REPO-648 and Q-UI-2318 to Q-UI-2320.
Debian ([deb.md](deb.md#publication-builds-and-the-reindex), one unit per suite), Alpine ([apk.md](apk.md#the-indexes-and-the-key),
one unit per architecture directory) and RPM ([rpm.md](rpm.md#the-build), one unit per metadata root) build their index on it; their signing keys are [repokeys.md](repokeys.md).

```mermaid
flowchart TB
  CH["a change's transaction<br/>(upload, delete, key change)"] -->|Raiser.Add| F[indexjob frame]
  F -->|pre-commit: raise units,<br/>enqueue index:repo id| J
  J["format's job<br/>(deb-index, apk-index, rpm-index)"] -->|Target, Snapshot,<br/>Publish, Observer| F
  J -->|PickDate, Retain| L[indexbuild leaf]
  J -->|Observer.Build, Delay| O[app.indexObserver]
  O --> M["quader_index_builds_total<br/>quader_index_build_seconds<br/>quader_index_delay_seconds<br/>{format, class}"]
  A["GET …/index<br/>api/v1 index_state.go"] -->|ParseWaitFor| L
  A -->|Options.IndexStates by format| S["format's IndexStateService<br/>(app.debIndex, app.apkIndex, app.rpmIndex)"]
  S --> R[(format's unit rows)]
  C["GET /api/v1/formats<br/>indexState"] -.->|true where a service is wired| UI[repository-index-state.ts]
  UI --> A
  UI -->|"GET …/reindex answers:<br/>offer the rebuild (Q-UI-2405)"| RX["api/v1 reindex.go<br/>reindexerOf, OwnIndexer"]
```

Shared: the rules without a database in the leaf `indexbuild` (time, retention, outcomes, the `waitFor` parser, the order of a
build's reads); the frame in `indexjob` (Q-REPO-657); the state route, its panel and the metrics. The format's own: its job kind, its unit table with the shared
columns (`change_seq`, `built_seq`, `dirty_since`, `generation`, `state`, `reason`, `published_at`) and the statements on it, the
rendering and the signing.

## After a restore: the withheld index

A restore's replay takes files out of an index the backup still holds. Until the unit's next build published, the index answers 503
([Q-ARCH-1534](../spec/architecture.md#q-arch-1534--one-table-of-withheld-indexes-serves-every-format-that-builds-an-index)).
So does a unit whose build was outstanding in the backup ([Q-ARCH-1535](../spec/architecture.md#q-arch-1535--a-restore-also-withholds-every-index-whose-build-was-outstanding-in-the-backup)).
`index_holds` has a row per withheld unit and is empty in a running installation.

```mermaid
flowchart LR
  L["replay: a file leaves a unit"] -->|"Raiser.Left<br/>(Raiser.Replay set)"| T[("index_holds<br/>repo, unit, token, reason")]
  L -->|"RaiseAbove:<br/>virtual repositories above"| T
  P["fix-up <format>-index-holds:<br/>a build was outstanding"] -->|"HoldPending"| T
  T -->|"live_item, kind index_unit"| C["indexhold.Check: 503"]
  T -->|"ReadHolds in the build's snapshot"| B["build"]
  B -->|"Publish: Hold.Lift deletes<br/>the token it read"| T
  B -->|"Failed: the reason"| T
```

The hold that `live_item` read in the item's snapshot decides. `indexhold.Check` reads the row again only for the words of its 503: when a
build has published in between, the hold is gone, but the item at hand is still the index of before.

| Format | Unit | A virtual repository above |
|---|---|---|
| Debian | suite | its stored suite is withheld too; its build refuses the member (`member_withheld`) |
| RPM | metadata root | as Debian |
| Alpine | architecture directory | stores no index: the merge answers the member's 503 |

## Files

| File | Responsibility |
|---|---|
| [date.go](../../internal/formats/indexbuild/date.go) | `PickDate`: an index's time is the build's PostgreSQL time minus `Trail` (60 s), at least the previous one plus a second, never before the earliest time every signing key may sign; `wait` says how long until a time the rule asks for is no longer ahead of the database's time minus `Trail` |
| [retention.go](../../internal/formats/indexbuild/retention.go) | `Generation`, `Retain`: the current generation, the superseded ones younger than the keep period and the `KeptSuperseded` (3) newest stay |
| [outcome.go](../../internal/formats/indexbuild/outcome.go) | `OutcomePublished`, `OutcomeUnchanged`, `OutcomeFailed`: the values of the label `outcome` |
| [waitfor.go](../../internal/formats/indexbuild/waitfor.go) | `ParseWaitFor`: `<unit>:<changeSeq>[,…]`, cut at the last `:` (a unit may hold `/` or be empty), at most `MaxWaitFor` (64) |
| [current.go](../../internal/formats/indexbuild/current.go) | `ReadCurrent`: a build reads its repository and the claims' digest between two catch-ups of the replica. Conda, Debian, RPM and RubyGems call it; [app/wire_index_source.go](../../internal/app/wire_index_source.go) is the `Catcher` of all four |
| [indexjob/frame.go](../../internal/formatdata/indexjob/frame.go) | `DedupKey` (`index:<repository id>`), `Args` (`full`, `reindex`), `DeclareKind` (queue `index`, coalesced, 5 attempts, 30 min, waits for the object store; every format's index job, Q-ARCH-1513), `Spec`, `Enqueue`, `EnqueueFull` (a restore's: upgrades a waiting partial build), `Reindex` (upgrades a waiting build, meets a waiting or running reindex as a conflict), `Target` (a run's repository and arguments) |
| [indexjob/raise.go](../../internal/formatdata/indexjob/raise.go) | `Raiser`: a change adds its units in its transaction; the pre-commit step (`meta.StageRepositoryRows`) raises them per repository in id order, enqueues the build and runs the readers of the numbers; rewound with a savepoint. `GoesBy` names a repository whose settings the change goes by: the stage before (`meta.StageRepositorySettings`) shares the settings' lock of all of them in one call, in id order, and `Settle` holds the write to what they say then |
| [indexjob/units.go](../../internal/formatdata/indexjob/units.go) | `StateOf` (pending, current, failed), `FailedSeq` (the number a failed build is recorded under, Q-REPO-111790), `Wait` (the `waitFor` poll, every 250 ms; a number above the unit's `change_seq` ends it at once, Q-API-628, and so does a `failed` unit while `BuildDue` finds no job of the repository that runs or is due, Q-API-28600), `Snapshot` (the build's `REPEATABLE READ`), `MicrosTime`, `ReasonNoSigningKey`, `ReasonMemberWithheld` |
| [indexjob/hold.go](../../internal/formatdata/indexjob/hold.go) | `Holds` (`IndexHold`, embedded by the data port), `ReadHolds`, `Hold.Lift`, `Failed`: the statements of [index_holds.sql](../../internal/meta/postgres/queries/index_holds.sql) |
| [indexjob/pending.go](../../internal/formatdata/indexjob/pending.go) | `HoldPending`: a restore's fix-up withholds the units whose build was outstanding and queues it |
| [formats/indexhold](../../internal/formats/indexhold/indexhold.go) | `Key` (the serve-facts key of a unit) and `Check` (the 503 and its sentence), called from a format's `ServeCheck` |
| [indexjob/store.go](../../internal/formatdata/indexjob/store.go) | `WaitsForStore` (the `jobs.KindSpec.Waits` of every kind that nothing starts again, R-ARCH-016, Q-STOR-15330), the reasons `store_full` and `store_unavailable`, `FirstFailure` (of the units that failed in a run, the error the job ends with: the object store's before any other) |
| [indexjob/publish.go](../../internal/formatdata/indexjob/publish.go) | `Observer`, `Built`, `Generated`, `Publish` (one transaction per unit; a newer build's commit is `unchanged`; it lifts the unit's hold), `Sleep`, `Reason` |
| [indexjob/spool.go](../../internal/formatdata/indexjob/spool.go) | `Port` (the publication port with the store's spool), `Spools` and `SpoolFile`: an index file goes into the spool as it is written, a small one with exactly its room; `Spools.Close` empties the spool on every way out; `GeneratedSpooled` publishes a spooled body, at several paths if need be. The builds of Debian and RPM use it. [indexjobtest](../../internal/formatdata/indexjob/indexjobtest/port.go) is its stand-in for unit tests, with the live heap's peak (`Peak`) |
| [indexjob/room.go](../../internal/formatdata/indexjob/room.go) | `Room`, the wait of one job for room in the spool: `Build` runs a unit's build again after each of `roomWaits` while it ends with `blob.ErrSpoolFull`; `roomWaiter` lets one build of the replica wait (Q-REPO-190590). The four builds of Debian and RPM run through it |
| [api/v1/index_state.go](../../internal/api/v1/index_state.go) | `GetIndexState`, `IndexStateService`, `IndexUnitState` with the format's member (`Deb *DebUnitFacts`); `422 not_applicable` for a remote and a format without a service, but for a service that is an `UpstreamIndexService` too (Debian's and RPM's), whose remotes list what they hold of the upstream in `upstream` (Q-DEB-30090, Q-RPM-27610); the wait's end (`indexWaitEnd`) |
| [app/wire_index.go](../../internal/app/wire_index.go) | `indexObserver`: the three metrics, registered once per replica, labelled with the format |
| [app/wire_deb_api.go](../../internal/app/wire_deb_api.go) | `indexStates`: the map from format to service handed to the API (`Options.IndexStates`); Debian's `debIndex`; Alpine's `apkIndex` is in [wire_apk_index.go](../../internal/app/wire_apk_index.go), RPM's `rpmIndex` in [wire_rpm_index.go](../../internal/app/wire_rpm_index.go) |
| [api/v1/index_state.go](../../internal/api/v1/index_state.go) | `GET …/index`: answers where the format keeps the repository an index of its own, by the reindex's `keepsIndex` (Q-REPO-682); a virtual apk repository and a remote answer `422 not_applicable`, a Debian remote its suites, an RPM remote its folders |
| [api/v1/repositories_api.go](../../internal/api/v1/repositories_api.go) | the catalog's `indexState`, true where `Options.IndexStates` holds the format (Q-REPO-648), and `reindex`, true where `Options.Reindexers` does (Q-UI-2407) |
| [index-state-api.ts](../../web/src/app/api/index-state-api.ts) | the web client: `state`, `reindex`, `latestReindex`, the one client of `…/reindex` (npm's and NuGet's panel too) |
| [repository-index-state.ts](../../web/src/app/features/repositories/repository-index-state.ts) | the units of the section **Indexes**, where `GET …/index` answers: the format's words (`unitWords`), the format's own columns (Debian's end of life), reread every 3 s while a unit is pending |
| [repository-upstream-index.ts](../../web/src/app/features/repositories/repository-upstream-index.ts) | what a remote holds of its upstream, in the same section: the formats with words for it (`upstreamWords`), each suite of a Debian remote with its end of life, each folder of an RPM remote with its revision and a refusal (`refusalText`), reread every 30 s |
| [repository-index-rebuild.ts](../../web/src/app/features/repositories/repository-index-rebuild.ts) | **Rebuild all indexes** below them, or alone for a format without an index state, where `GET …/reindex` answers a holder of `manage` (Q-UI-2405, Q-UI-2407) |
| [reindex-read.ts](../../web/src/app/features/repositories/reindex-read.ts) | the page's one read of `GET …/reindex`, which the rebuild and **Package metadata** show (Q-UI-2408) |

## How to give a format an index state

1. Declare the format's job with `indexjob.DeclareKind` in a package-level `var` and register it with `Registry.Register` (a restore's
   replay queues a build only of a declared kind, Q-ARCH-1513), raise its units through an `indexjob.Raiser` in every change, build each unit in
   the job (`indexjob.Target`, `Snapshot`, `Publish`; `Spools` for files that grow with the repository; `PickDate` and `Retain` where its
   index is dated or keeps generations), open the keys that sign after the unit was read or merged, record a failure under `FailedSeq`, and report
   each build to an `Observer` made by `app.indexObserver(<format ID>)`.
2. Withhold its index after a restore: set the raiser's `Replay` from the data port's options, call `Raiser.Left` where the hook of a removal
   raises a unit, embed `indexjob.Holds` in the data port, hand `ReadHolds`' token to `Publish`, treat a held unit as changed, and call
   `indexhold.Check` from `ServeCheck` with `indexhold.Key` in `ServeFactsKey`. Register a fix-up at `fixup.OrderFormats` that hands every
   repository with an index to `indexjob.EnqueueFull`, and one at `fixup.OrderIndexHolds` that hands
   `indexjob.HoldPending` the units whose build was outstanding: `change_seq` above `built_seq`, and for a stored merge the ones built from
   an earlier generation of a local member. `CheckIndexesWithheld`
   ([indexholds.go](../../internal/archtest/indexholds.go)) fails a format that raises units and leaves a part out.
3. Implement `v1.IndexStateService` over the format's unit rows (`State`, `Wait` without a transaction, `MaxWait` from the format's
   `index_wait_max`) and add it to the map `indexStates` returns. The catalog then says `indexState: true` and the screen shows the panel.
   Its rebuild is offered where the reindex answers: implement `v1.OwnIndexer` on the data port when a class other than local keeps a
   job-built index (Q-REPO-681).
4. If a unit carries facts of the format, add a member named after the format to `IndexUnitState` and to the schema `IndexUnit` of
   [openapi.yaml](../../api/openapi.yaml), with its own schema (as `DebIndexUnit`); give the panel the format's words in `unitWords` and its
   columns where it needs them.
5. Add the format's state cases to its own integration area (one small case per thing it does differently); the shared parser and the
   route's refusals are tested once in the unit tier.

## Tests

| Tier | Where | What | Time, data |
|---|---|---|---|
| unit | [indexbuild_test.go](../../internal/formats/indexbuild/indexbuild_test.go) | the time rule against a clock and a key's earliest signature, the retention rule, the `waitFor` parser | milliseconds, no I/O |
| unit | [indexjob_test.go](../../internal/formatdata/indexjob/indexjob_test.go) | the raise's order, its slot per format, its rewind with a savepoint; the unit states; the wait's ends | under 1 s, no I/O |
| unit | [spool_test.go](../../internal/formatdata/indexjob/spool_test.go) | a file of any size through the spool, its room, a spool that fails, `Close` | 0.1 s, 4 MiB of zeros and digits |
| unit | [room_test.go](../../internal/formatdata/indexjob/room_test.go) | the waits of a build without room, the one that waits, a file larger than the spool | milliseconds, 1 KiB, a sleep that only counts |
| unit | [store_test.go](../../internal/formatdata/indexjob/store_test.go) | which failures wait for the object store and how long, the reasons, the failure a run of several units ends with | milliseconds, no I/O |
| unit | [index_state_test.go](../../internal/api/v1/index_state_test.go), [index_state_deb_test.go](../../internal/api/v1/index_state_deb_test.go) | the wait under the handler's bound, a remote and a format without an index, Debian's member releases | under 2 s |
| unit | [indexhold_test.go](../../internal/formats/indexhold/indexhold_test.go), [indexholds_test.go](../../internal/archtest/indexholds_test.go) | the answer of a withheld index; a format that withholds none | under 0.1 s |
| integration | [rpmvirtual](../../test/integration/rpmvirtual/replay_test.go), [apkvirtual](../../test/integration/apkvirtual/replay_test.go), [deblocal](../../test/integration/deblocal/replay_test.go) | a restore through the command: no index names a file that is not served, of a file deleted before the restore point too | about 20, 19 and 15 s with their builds; 7 to 13 packages of a few hundred bytes each |
| integration | [backup](../../test/integration/backup/restore_index_builds_test.go) | the fix-ups of both restore commands leave one full build per repository, whatever build waited; a repeated post-restore queues none | 1.8 s; 21 repository and 15 job rows |
| integration | [backup](../../test/integration/backup/restore_stored_builds_test.go) | a format whose requests ask for its build (Conda, RubyGems) takes no stored build for current after a point-in-time restore; a new format's index job fails here until a restore queues its full build or it has a case | about 7 s, a format's case 0.1 s of it; one package under 1 KB per format |
| integration | [deblocal](../../test/integration/deblocal), [debvirtual](../../test/integration/debvirtual) | Debian's state, wait and metric cases on the shared route and metrics | unchanged |
| integration | [postgres](../../test/integration/postgres/failed_build_test.go) | a full build that fails, for a unit without changes of each format; a newer build that published meanwhile | about 1 s, three rows |
| web unit | `repository-index-state.spec.ts` | the panel for Debian and for another format, the reasons, the reread, the rebuild and where it is offered | about 0.4 s |
