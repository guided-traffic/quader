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

Shared: the rules without a database in the leaf `indexbuild` (time, retention, outcomes, the `waitFor` parser); the frame in
`indexjob` (Q-REPO-657); the state route, its panel and the metrics. The format's own: its job kind, its unit table with the shared
columns (`change_seq`, `built_seq`, `dirty_since`, `generation`, `state`, `reason`, `published_at`) and the statements on it, the
rendering and the signing.

## Files

| File | Responsibility |
|---|---|
| [date.go](../../internal/formats/indexbuild/date.go) | `PickDate`: an index's time is the build's PostgreSQL time minus `Trail` (60 s), at least the previous one plus a second, never before the earliest time every signing key may sign; `wait` says how long until a time the rule asks for is no longer ahead of the database's time minus `Trail` |
| [retention.go](../../internal/formats/indexbuild/retention.go) | `Generation`, `Retain`: the current generation, the superseded ones younger than the keep period and the `KeptSuperseded` (3) newest stay |
| [outcome.go](../../internal/formats/indexbuild/outcome.go) | `OutcomePublished`, `OutcomeUnchanged`, `OutcomeFailed`: the values of the label `outcome` |
| [waitfor.go](../../internal/formats/indexbuild/waitfor.go) | `ParseWaitFor`: `<unit>:<changeSeq>[,…]`, cut at the last `:` (a unit may hold `/` or be empty), at most `MaxWaitFor` (64) |
| [indexjob/frame.go](../../internal/formatdata/indexjob/frame.go) | `DedupKey` (`index:<repository id>`), `Args` (`full`, `reindex`), `KindSpec` (queue `index`, coalesced, 5 attempts, 30 min), `DeclareKind` (the same spec, for a format that writes a build outside the registry: apk, Debian, RPM), `Spec`, `Enqueue`, `Reindex` (upgrades a waiting build, meets a waiting or running reindex as a conflict), `Target` (a run's repository and arguments) |
| [indexjob/raise.go](../../internal/formatdata/indexjob/raise.go) | `Raiser`: a change adds its units in its transaction; the pre-commit step (`meta.StageRepositoryRows`) raises them per repository in id order, enqueues the build and runs the readers of the numbers; rewound with a savepoint |
| [indexjob/units.go](../../internal/formatdata/indexjob/units.go) | `StateOf` (pending, current, failed), `Wait` (the `waitFor` poll, every 250 ms), `Snapshot` (the build's `REPEATABLE READ`), `MicrosTime`, `ReasonNoSigningKey` |
| [indexjob/publish.go](../../internal/formatdata/indexjob/publish.go) | `Observer`, `Built`, `Generated`, `Publish` (one transaction per unit; a newer build's commit is `unchanged`), `Sleep`, `Reason` |
| [api/v1/index_state.go](../../internal/api/v1/index_state.go) | `GetIndexState`, `IndexStateService`, `IndexUnitState` with the format's member (`Deb *DebUnitFacts`); `400 not_applicable` for a remote and a format without a service; the wait's end (`indexWaitEnd`) |
| [app/wire_index.go](../../internal/app/wire_index.go) | `indexObserver`: the three metrics, registered once per replica, labelled with the format |
| [app/wire_deb_api.go](../../internal/app/wire_deb_api.go) | `indexStates`: the map from format to service handed to the API (`Options.IndexStates`); Debian's `debIndex`; Alpine's `apkIndex` is in [wire_apk_index.go](../../internal/app/wire_apk_index.go), RPM's `rpmIndex` in [wire_rpm_index.go](../../internal/app/wire_rpm_index.go) |
| [api/v1/index_state.go](../../internal/api/v1/index_state.go) | `GET …/index`: answers where the format keeps the repository an index of its own, by the reindex's `keepsIndex` (Q-REPO-682); a virtual apk repository and a remote answer `400 not_applicable` |
| [api/v1/repositories_api.go](../../internal/api/v1/repositories_api.go) | the catalog's `indexState`, true where `Options.IndexStates` holds the format (Q-REPO-648), and `reindex`, true where `Options.Reindexers` does (Q-UI-2407) |
| [index-state-api.ts](../../web/src/app/api/index-state-api.ts) | the web client: `state`, `reindex`, `latestReindex`, the one client of `…/reindex` (npm's and NuGet's panel too) |
| [repository-index-state.ts](../../web/src/app/features/repositories/repository-index-state.ts) | the units of the section **Indexes**, where `GET …/index` answers: the format's words (`unitWords`), the format's own columns (Debian's end of life), reread every 3 s while a unit is pending |
| [repository-index-rebuild.ts](../../web/src/app/features/repositories/repository-index-rebuild.ts) | **Rebuild all indexes** below them, or alone for a format without an index state, where `GET …/reindex` answers a holder of `manage` (Q-UI-2405, Q-UI-2407) |
| [reindex-read.ts](../../web/src/app/features/repositories/reindex-read.ts) | the page's one read of `GET …/reindex`, which the rebuild and **Package metadata** show (Q-UI-2408) |

## How to give a format an index state

1. Register the format's job with `indexjob.KindSpec` (with `indexjob.DeclareKind` and `Registry.Register` where a restore's fix-up or another
   transaction writes a build with `jobs.EnqueueTx`), raise its units through an `indexjob.Raiser` in every change, build each unit in
   the job (`indexjob.Target`, `Snapshot`, `Publish`; `PickDate` and `Retain` where its index is dated or keeps generations), and report
   each build to an `Observer` made by `app.indexObserver(<format ID>)`.
2. Implement `v1.IndexStateService` over the format's unit rows (`State`, `Wait` without a transaction, `MaxWait` from the format's
   `index_wait_max`) and add it to the map `indexStates` returns. The catalog then says `indexState: true` and the screen shows the panel.
   Its rebuild is offered where the reindex answers: implement `v1.OwnIndexer` on the data port when a class other than local keeps a
   job-built index (Q-REPO-681).
3. If a unit carries facts of the format, add a member named after the format to `IndexUnitState` and to the schema `IndexUnit` of
   [openapi.yaml](../../api/openapi.yaml), with its own schema (as `DebIndexUnit`); give the panel the format's words in `unitWords` and its
   columns where it needs them.
4. Add the format's state cases to its own integration area (one small case per thing it does differently); the shared parser and the
   route's refusals are tested once in the unit tier.

## Tests

| Tier | Where | What | Time, data |
|---|---|---|---|
| unit | [indexbuild_test.go](../../internal/formats/indexbuild/indexbuild_test.go) | the time rule against a clock and a key's earliest signature, the retention rule, the `waitFor` parser | milliseconds, no I/O |
| unit | [indexjob_test.go](../../internal/formatdata/indexjob/indexjob_test.go) | the raise's order, its slot per format, its rewind with a savepoint; the unit states | milliseconds, no I/O |
| unit | [index_state_test.go](../../internal/api/v1/index_state_test.go), [index_state_deb_test.go](../../internal/api/v1/index_state_deb_test.go) | the wait under the handler's bound, a remote and a format without an index, Debian's member releases | under 2 s |
| integration | [deblocal](../../test/integration/deblocal), [debvirtual](../../test/integration/debvirtual) | Debian's state, wait and metric cases on the shared route and metrics | unchanged |
| web unit | `repository-index-state.spec.ts` | the panel for Debian and for another format, the reasons, the reread, the rebuild and where it is offered | about 0.4 s |
