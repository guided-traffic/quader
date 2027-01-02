# Coordination between replicas

Everything the replicas share goes through four mechanisms, each in a package of its own:

| Mechanism | Package | Spec |
|---|---|---|
| Job queue, workers, scheduler | [internal/jobs](../../internal/jobs/) | R-ARCH-016, R-HA-005 |
| Leases (advisory locks with fencing), lock categories | [internal/cluster](../../internal/cluster/) | R-ARCH-017, R-HA-006 |
| Change log, signals, in-process caches | [internal/cluster](../../internal/cluster/), [internal/cache](../../internal/cache/) | R-ARCH-018, R-HA-004 |
| Replica registry | [internal/cluster](../../internal/cluster/) | R-OPS-003, R-HA-003 |

PostgreSQL carries correctness, Valkey carries speed (INV-3). Every Valkey path has a PostgreSQL or polling fallback
with a bound (P-13, P-14, below). The Valkey client itself is the package `internal/cluster/kv` ([valkey.md](valkey.md));
this page covers what is built on it.

## Layout

| File | Responsibility |
|---|---|
| `internal/jobs/kinds.go` | `Registry`, `RegisterKind`, `Register`, `RegisterTask`, `Freeze`; `KindSpec`, `TaskSpec`, `DedupMode`; `Kind`, `DeclareKind`, `Declared` (Q-ARCH-1392) |
| `internal/jobs/queue.go` | `Queue`: `Enqueue` (in the caller's transaction), `EnqueueNow`, `Get`, `Cancel`, `Waiting` (whether a job of a key waits, by which a long run ends early); exclusive and coalesce keys. `DueTx`: whether a job of a key runs or waits to run within a time, for a caller that waits for what it writes (Q-API-28600). `EnqueueTx(ctx, tx, kind, e)`: the same insert of a declared kind for a caller that holds no queue and no registry (a replay handler of the restore commands, Q-HA-180, a store's wake-up, the reconcile of `quader migrate`); it sends no wake-up, so the workers find the row by polling `jobs.poll_interval`. `DeclaredQueue`: a queue (`Enqueue`, `Running`) that hands a declared kind to `EnqueueTx` and refuses any other, for ports a process without a registry composes (the restore commands' replay, Q-ARCH-1512) |
| `internal/jobs/worker.go` | `Worker`: claim loop, handler runs, completion, heartbeat, release; the Component phases `Start`, `Drain`, `Settle`, `Quiesce`, `Stop` |
| `internal/jobs/run.go` | `Run`, the handle a handler gets: `LoadCheckpoint`, `SaveCheckpoint`, `SaveProgress`, `SetResult`, `DB`, and the claimed `Job` with `LastAttempt` |
| `internal/jobs/failures.go` | `Failures`: what a handler that walks many repositories collects, so that one entry's failure ends neither the walk nor hides (Q-STOR-859) |
| `internal/jobs/unit.go` | `Unit`, what `SaveProgress` counts: the closed list the API sends as `progress.unit` and the screens translate (Q-UI-1885) |
| `internal/jobs/reaper.go` | Reaper pass, the kinds' hook for a job it ended, and retention of finished jobs |
| `internal/jobs/scheduler.go` | Scheduler under the `scheduler` lease; task and schedule-source resolution; `ValidateSchedules` |
| `internal/jobs/cron.go` | `ParseSchedule`, the one cron parser (Q-STOR-4, Q-OPS-7) |
| `internal/jobs/builtin.go` | `RegisterCoordinationKinds`: `cluster-change-prune`, `replica-registry-prune` |
| `internal/jobs/tables.go` | Registers the `job` table (class `data`, R-BAK-004) |
| `internal/cluster/areas.go` | Area registry: `RegisterArea`, `LookupArea`, `Areas` |
| `internal/cluster/locks.go` | Lock categories, `RegisterLease`, `LeaseScheduler`, `LockConfigObject` |
| `internal/cluster/lease_manager.go`, `lease_held.go` | `Leases` (hold loops, check loop), `Held` (writes on the lease's session) |
| `internal/cluster/lease_watch.go` | `Watchdog`, `WatchLoop`, `CallTimeout`: the liveness hooks of the loops |
| `internal/cluster/loop_stop.go` | `loopLife`: the life of the loops that run on the control connection (the change-log poll, the registry heartbeat, `FillCount`); their stop starts no further statement, waits for the one in flight and cuts it only when the stop's context ends (Q-ARCH-503) |
| `internal/cluster/changelog.go` | `Changes`: start, stop, freshness, listeners, Valkey messages |
| `internal/cluster/changelog_notify.go` | `Changes.Notify`: the two statements of R-ARCH-018 step 1, the post-commit publish |
| `internal/cluster/changelog_poll.go` | The poll and the epoch reconciliation (step 5) |
| `internal/cluster/changelog_prune.go` | `PruneChanges` |
| `internal/cluster/signal_bus.go`, `signal_coalescer.go` | `Bus` (what Valkey must offer: the Pub/Sub of the change and the signal channels, which `kv.Valkey` implements in `valkey_bus.go`), `Signals` (post-commit coalescer, subscriptions) |
| `internal/cluster/replica_registry.go`, `replica_list.go` | `Registry` (register, heartbeat, drain, delete), `ListReplicas`, `PruneReplicas` |
| `internal/cluster/scanner_replicas.go`, `scanner_tables.go` | `ScannerReplicas` (`Record`, `Remove`), `ListScannerReplicas`, `PruneScannerReplicas`: the rows of the scanner replicas (R-OPS-048) |
| `internal/cluster/replica_roles.go` | the role constants, `ValidRole`, `FillsClientMisses`, `FillCount` |
| `internal/cache/` | `Registry`, `Register[K,V]`, `Cache[K,V]`: bounded LRU, SafetyTTL, fill rule |
| `internal/meta/postgres/queries/jobs.sql`, `cluster.sql` | The sqlc queries of the above |

Tables: `job` is registered in [jobs/tables.go](../../internal/jobs/tables.go), `cluster_epoch`, `cluster_change` and
`replica` in [cluster/changelog_tables.go](../../internal/cluster/changelog_tables.go) and
[replica_tables.go](../../internal/cluster/replica_tables.go). The DDL is migration `00004_coordination.sql`; this work
needed no new migration. The revision-column registrations of `cluster_epoch.epoch` and `cluster_change.epoch` stay in
[tables_m0.go](../../internal/meta/postgres/tables_m0.go).

A binary that links `internal/jobs` and `internal/cluster` registers those tables; the registry test of
`test/integration/postgres` links them with [owners_test.go](../../test/integration/postgres/owners_test.go).

## Job framework

### Roles

A `web` replica creates a `jobs.Queue` and enqueues. Only `jobs.NewWorker` claims, and it returns `jobs.ErrNotWorker` for any role
but `worker` and `all`, so a `web` replica's instance ID never reaches `job.locked_by` (R-ARCH-001).
`locked_by` is the replica's `instance_uid`.

### How to add a job kind

1. In the owning package, register the kind at initialisation:

   ```go
   func init() {
       jobs.RegisterKind("index_rebuild", jobs.KindSpec{
           Queue:     "index",           // default "default"; one of jobs.workers.*
           DedupMode: jobs.Coalesce,     // or jobs.Exclusive, or none
           Timeout:   10 * time.Minute,  // per attempt; 0 = none
           Handler:   rebuildIndex,
       })
   }
   ```

   Name pattern `^[a-z][a-z0-9_.:-]{0,62}$`. `MaxAttempts` defaults to 10, `Priority` to 100 (lower runs first). A kind
   registered twice, without a handler, or after `jobs.Freeze()` panics. The composition root calls `jobs.Freeze()` before it
   serves. Every role registers the kinds, because a `web` replica needs them to enqueue.

   A kind that is also written outside the replica's registry, with `jobs.EnqueueTx` (a store's wake-up, a replay, `quader migrate`)
   or through a registry of its own (the end-to-end driver), is declared once, in a package-level `var`, and registered with its handler
   only (Q-ARCH-1392). A declaration inside a function would be recorded only when the function runs, after a registration it should
   check: `CheckKindDeclarations` of [internal/archtest](../../internal/archtest/kinddecl.go) refuses it. Every kind a format's code
   (`internal/formats`, `internal/formatdata`) enqueues is declared, because a restore's replay reaches its ports through
   `jobs.DeclaredQueue`: `CheckEnqueuedKindsDeclared` ([enqueuedkinds.go](../../internal/archtest/enqueuedkinds.go)) refuses an
   `EnqueueSpec` whose `Kind` is no declared name (Q-ARCH-1513).

   ```go
   var ScanKind = jobs.DeclareKind("malware-scan", jobs.KindSpec{Queue: "malware", DedupMode: jobs.Coalesce, MaxAttempts: 3})

   r.Register(malware.ScanKind, run)                                         // the composition root
   jobs.EnqueueTx(ctx, tx, malware.ScanKind, jobs.EnqueueSpec{DedupKey: key}) // a wake-up in a store's transaction
   ```

   | Writer of the row | Spec it takes |
   |---|---|
   | `Queue.Enqueue`, the scheduler | the registry's |
   | `jobs.EnqueueTx`, `jobs.DeclaredQueue` | the declaration's, the only argument it accepts |
   | `Registry.Register`, `RegisterKind` of a declared name | the declaration's; another spec panics at start-up |

2. The handler is `func(ctx context.Context, r *jobs.Run) error`. Delivery is at least once, so it must be idempotent.
   Stop when `ctx` ends; `context.Cause(ctx)` says why:

   | Cause | Meaning | What happens to the job |
   |---|---|---|
   | `jobs.ErrReleased` | shutdown (R-ARCH-024 step 4) | released: back to `queued`, `attempt` not counted, checkpoint kept |
   | `jobs.ErrCancelRequested` | `Queue.Cancel` on a running job | ends `cancelled` |
   | `jobs.ErrLeaseLost` | the heartbeat found the row taken, or could not extend it in time | nothing is written; another worker owns it |
   | `jobs.ErrTimeout` | `KindSpec.Timeout` | counts as a failed attempt |

   A returned error fails the attempt: the job goes back to `queued` after `min(2^attempt s, 1 h)` ± 20 % (computed in SQL, on the database's
   clock), or to `failed` when `attempt >= max_attempts` (`r.LastAttempt()`). `jobs.Permanent(err)` fails it at once. A panic is a failed
   attempt; the worker logs it with its stack. A goroutine your handler starts goes through `panics.Go`
   ([internal/panics](../../internal/panics/panics.go)); its `then` records the item's failure before it frees the slot or calls `Done`;
   a callback of `time.AfterFunc` or `context.AfterFunc` that does more than cancel, signal, set a flag, a gauge or its own timer, or take
   an entry out of a set runs its work through `panics.Contain`
   ([Q-ARCH-122640](../spec/architecture.md#q-arch-122640--a-panic-in-one-items-work-of-a-job-is-that-items-failure)).

3. A long handler checkpoints: `r.SaveCheckpoint(ctx, state)` after every batch, `r.LoadCheckpoint(&state)` at the start. A
   checkpoint is a cursor, not a transaction: it is saved in its own statement on the main pool. `SaveCheckpoint` returns
   `jobs.ErrLeaseLost` when the worker no longer owns the job; return then. A handler that sees `ctx` end saves its checkpoint with
   `context.WithoutCancel(ctx)` and returns `ctx.Err()`; the release follows.

4. Enqueue in the transaction of the change that causes the job:

   ```go
   err := db.InTx(ctx, func(tx meta.Tx) error {
       // ... the change ...
       res, err := queue.Enqueue(ctx, tx, jobs.EnqueueSpec{Kind: "index_rebuild", DedupKey: "index:" + repoID, Args: args})
       // res.Created == false: a job with the key exists, res.Job is that job (the API answers 409)
       return err
   })
   ```

   A rollback leaves no job and publishes no wake-up. `Enqueue` needs a `meta.Tx` created by `internal/meta/postgres`.
   `EnqueueNow` runs in a transaction of its own.

   `Exclusive`: no new job while one with the key is queued or running (Q-STOR-13); `EnqueueSpec.MoveWaiting` moves one that waits for
   a later time to the enqueue's. `Coalesce`: at most one waiting job while another
   runs; jobs with one key never run together. An enqueue with a mode and no key uses the kind's name. A key on a kind without a mode is an error.
   A job that does what one request asked takes `jobs.RequestKey(kind, parts...)` over the whole request and its subject, never a text
   put together from its paths (storage.md Q-STOR-867).

5. Progress is `r.SaveProgress(ctx, done, total, jobs.UnitItems)`. A kind that counts something no `jobs.Unit` names adds the
   constant to [unit.go](../../internal/jobs/unit.go), its code to the enum `JobProgressUnit` of `api/openapi.yaml` and its two words to
   `UNIT_WORDS` of [job-progress.ts](../../web/src/app/shared/job-progress.ts) with their German targets; a test and the type check fail
   until all three agree (Q-UI-1885).

6. Add a test that carries the requirement ID in a subtest name (Q-ROAD-4).

### How to add a periodic task

```go
jobs.RegisterKind("storage-summary", jobs.KindSpec{Queue: "maintenance", DedupMode: jobs.Exclusive, Handler: summarise})
jobs.RegisterTask("storage-summary", jobs.TaskSpec{Schedule: "17 * * * *"})
```

The task name is also its kind (override with `TaskSpec.Kind`), and its dedup key is its name unless `TaskSpec.DedupKey` says
otherwise (`gc` and `gc-full` share one). Its job carries the kind's dedup mode, `exclusive` for a kind without one (`taskJob` of
[scheduler.go](../../internal/jobs/scheduler.go), Q-ARCH-1361). `maintenance.tasks.<name>` in the configuration overrides
`enabled` and `schedule`. `Worker.Start` fails naming `maintenance.tasks.<name>.schedule` for a schedule the parser rejects;
every role can call `jobs.ValidateSchedules(cfg.Maintenance)` at configuration load. A task registered in code but absent from the
configuration uses its default. A configured task nobody registered stops the start: `checkTaskNames` of
[wire_jobs.go](../../internal/app/wire_jobs.go) names the key and lists the tasks, unless the name is in `tasksNotBuilt` (a task the
specification names whose schedule the configuration's default carries before it is registered; Q-OPS-418).

A new task also gets its row in the task table of R-OPS-019 with its default schedule, in the same change:
`TestR_OPS_019_TheTaskTableIsTheRegistry` ([task_table_test.go](../../internal/app/task_table_test.go)) fails for a registered task
without a row, for a row that still says "specified, not built" of a registered task, and for a schedule that differs from the code's.
A task that leaves `tasksNotBuilt` loses those words in its row in the same change.

Schedules that live in PostgreSQL (cleanup policies) implement `jobs.ScheduleSource` and go into `WorkerOptions.Sources`.

### Cron dialect

`jobs.ParseSchedule` is the only parser. Five fields in UTC (minute, hour, day of month, month `1-12|JAN-DEC`, day of week
`0-6|SUN-SAT` with 0 = Sunday), `*`, values, ascending ranges, `*/n`, `a-b/n`, lists, and the macros `@yearly @annually @monthly @weekly @daily @midnight @hourly`.
Day matching is POSIX: when neither day field starts with `*`, either may match; otherwise both must. Rejected with
`*jobs.ScheduleError` (its text states the dialect; the API answers it with the reason `cron`): six or seven fields, `?`, `L`, `W`, `#`, day of week `7`,
descending ranges, `a/n` on a single value, `@every`, `@reboot`, `TZ=` and `CRON_TZ=`, and an expression that does not fire within four years.

### Queues and the queues a process claims

The queues are fixed by the release: `default`, `maintenance`, `index`, `delivery`, `mirror`, `vuln`, `malware`, `signatures`, `signing`, `downloads`, `contents`, `dispatch` and `journal` ([JobsWorkers.Queues](../../internal/config/jobs.go)), each with its `jobs.workers.<queue>` slots. A kind names its queue in `KindSpec.Queue`; `Worker.Start` refuses a kind whose queue is not one of them. The three advisory sync kinds are on `vuln` (`vuln.QueueVuln`, registered in [wire_vuln_sync.go](../../internal/app/wire_vuln_sync.go)), so a long sync never holds the single `maintenance` slot. The queue `downloads` (`remotecuration.QueueDownloads`, four slots) runs the rows of the remote repositories' download queues, the kind `remote-download` (one attempt, exclusive per row, 30 minutes), so a download ahead of a client never waits behind the `default` queue; of the two tasks of the curation, `remote-downloads-dispatch` (every minute: due repositories, bulks, orphans, retention) runs on `dispatch` and `remote-examination-cleanup` (daily: what was fetched for examination and not allowed) on `maintenance` ([wire_remote_downloads.go](../../internal/app/wire_remote_downloads.go), [wire_delivery_requests.go](../../internal/app/wire_delivery_requests.go); [remote-curation.md](remote-curation.md)). The queue `dispatch` (one slot) runs the four tasks whose work is to queue other queues' jobs every minute, `mirror-dispatch`, `remote-downloads-dispatch`, `cleanup-dispatch` and `deb-index-refresh`, so that the orphan sweep, `gc-full` or a scrub holding the `maintenance` slot for hours stops none of them ([Q-ARCH-1106](../spec/architecture.md#q-arch-1106--the-tasks-that-queue-other-queues-work-have-a-queue-of-their-own), `TestR_ARCH_016_TheDispatchersHaveAQueueOfTheirOwn`). The queue `journal` (one slot) runs the revocation journal's shipper alone, so an access removal reaches object storage within `ship_interval` whatever holds `maintenance` ([Q-HA-544](../spec/ha-and-helm.md#q-ha-544--the-revocation-journals-shipper-has-a-queue-of-its-own), `TestR_HA_054_TheShipperHasAQueueOfItsOwn`).

| Rule | Where |
|---|---|
| `jobs.queues` claims only those queues; `jobs.exclude_queues` claims all but those; empty means every queue | [Jobs.ClaimedQueues](../../internal/config/jobs.go) |
| Both set, an unknown name, or every queue excluded stops start-up and names the key; a name listed twice is read once | [Jobs.Validate](../../internal/config/jobs.go) (`validateQueues`) |
| The claim's queue list is the claimed queues that have at least one slot; the slots of any other queue are never started | `Worker.resolveQueues` in [worker.go](../../internal/jobs/worker.go) |
| `$2` of the claim is every registered kind, so a row a release left in the old queue of a kind that moved runs on a process that claims that queue, in the slots of the row's queue (Q-ARCH-305) | `Worker.Start` |
| The reaper and the scheduler lease are cluster-wide and run on every worker whatever it claims | `Worker.reaperLoop`, `schedulerWork` |

Both settings are lists, so as environment variables they are one JSON list, `QUADER_JOBS_QUEUES='["index"]'` (Q-ARCH-304); a bare name or a comma-separated text is refused, naming the variable. The tests: `TestJobsQueueSettings`, `TestJobsQueuesFromTheEnvironment` ([jobs_test.go](../../internal/config/jobs_test.go)), `TestWorkerClaimsOnlyItsQueues` ([worker_test.go](../../internal/jobs/worker_test.go)) and `TestJobQueues` ([queues_test.go](../../test/integration/coordination/queues_test.go): two workers with disjoint queue sets split 50 + 50 jobs, a held `vuln` job does not delay a `maintenance` job, a row of a moved kind runs).

### The slots of the long queues follow an administrator's choice

The queues `downloads`, `mirror`, `index` and `contents` ([config.LongQueues](../../internal/config/jobs.go)) hold the work that takes
minutes to hours. For them `jobs.workers.<queue>` is a maximum, and an instance administrator chooses a number from 1 to it at run time
([architecture.md](../spec/architecture.md) R-ARCH-016, [Q-HA-583](../spec/ha-and-helm.md#q-ha-583--the-long-queues-are-downloads-mirror-index-and-contents-and-their-choice-is-one-row),
[Q-ARCH-1485](../spec/architecture.md#q-arch-1485--a-worker-takes-the-chosen-slots-over-from-the-change-log-with-a-read-a-minute-as-its-net)).

```mermaid
sequenceDiagram
  participant A as administrator
  participant P as API replica
  participant D as PostgreSQL
  participant W as each worker
  A->>P: PUT /api/v1/system/workers/slots
  P->>D: system_state worker_slots + note (area cache) + audit event, one transaction
  D-->>W: the note, within cluster.epoch_poll_interval + 1 s
  W->>D: read worker_slots
  W->>W: Worker.SetSlots: min(choice, own maximum), wake the claim loop
```

| Part | Where | What it does |
|---|---|---|
| The choice | [sysstate/worker_slots.go](../../internal/sysstate/worker_slots.go) | `SetWorkerSlots` checks 1 to the greatest maximum of the live workers and leaves a queue at its maximum out; `WorkerSlotsFollower` reads it at start, on the note, on a flush, every minute and 5 s after a failed read |
| The claim | `Worker.freeSlots` in [worker.go](../../internal/jobs/worker.go) | The slots in force less the running jobs. Above a lowered number a queue has none free; nothing cancels a run |
| The maxima | `replica.job_slots`, written by the [replica registry](../../internal/cluster/replica_registry.go) | What each worker could run, for the queues it claims |
| The load | [jobs/load.go](../../internal/jobs/load.go) | `LoadReader`: running and waiting jobs per queue and worker, each worker's speed; the answer of `GET /api/v1/system/workers` |
| The metrics | [jobs/metrics.go](../../internal/jobs/metrics.go) | `quader_jobs_slots{queue}`, `quader_jobs_slots_busy{queue}` |

More slots never press a remote harder: [BackgroundRuns](../../internal/jobs/background.go) counts the running jobs of the queues `downloads`,
`mirror` and `index` per repository, at most every 2 s, and gives a worker its part of the remote's background share
([proxy.md](proxy.md), [Q-HA-585](../spec/ha-and-helm.md#q-ha-585--the-workers-divide-a-remotes-background-share-by-the-jobs-they-run-of-it)).
A new queue whose jobs fetch from a remote is added to `backgroundQueues` there.

The tests: [slots_test.go](../../internal/jobs/slots_test.go), [worker_slots_test.go](../../internal/sysstate/worker_slots_test.go),
[slots_share_test.go](../../internal/proxy/slots_share_test.go) and, over a stack,
[mirror/slots_test.go](../../test/integration/mirror/slots_test.go).

### Claim, lease, heartbeat, reaper

| Step | Where | Behaviour |
|---|---|---|
| Claim | `Worker.claim`, query `ClaimJobs` | One statement for all queues this process claims (`jobs.queues`, `jobs.exclude_queues`) with a free slot (`jobs.workers.*`), `FOR NO KEY UPDATE SKIP LOCKED`, every kind this replica registered, jobs whose dedup key is not held by a running job. Only while `Ready()` and not draining (Q-OPS-12). A job with a dedup key then waits in `Worker.awaitEnqueuers` (query `AwaitJobEnqueuers`, its row `FOR UPDATE`) for the enqueues that shared its row before the claim, and its handler starts after their commits (Q-ARCH-1313), whatever the row's mode (Q-ARCH-1361). |
| Wake-up | signal area `jobs` | `Enqueue` publishes after commit; the claim loop also waits at most `jobs.poll_interval` |
| Heartbeat | `Worker.heartbeat`, control connection | One `UPDATE` per `jobs.heartbeat_interval` for the runs in `Worker.running`, snapshotted under `w.mu`: `WHERE locked_by = uid AND id = ANY(ids) AND attempt = the claimed attempt`. Only snapshot runs are judged: one missing from the result gets `ErrLeaseLost`, one in `cancelling` gets `ErrCancelRequested`. A job claimed while the statement is in flight is not in the snapshot, so it is neither extended nor judged by that beat. A row the replica holds without running it (a claim whose answer never arrived) is not extended: it expires and the reaper returns it. A failing heartbeat cancels a handler only when `jobs.lease_duration` since the last confirmed extension is nearly used up, measured as a duration on the replica's monotonic clock. |
| Reaper | `Worker.Reap`, every `jobs.schedule_tick` on every worker | `locked_until < now()` on the database's clock: `queued` with backoff, `failed` when attempts are used up, `cancelled` for `cancelling`. For a job it ended `failed` it calls the kind's `KindSpec.Reaped` with the job's row, after the write and best effort: a replica that dies in between calls nothing, a panic is logged (Q-VULN-16510) |
| Retention | same pass | Finished jobs older than `jobs.retention`, except the job of each task's latest slot |
| Failure | `Worker.settleFailure`, query `FailOrRetryJob` | `queued` with backoff, `failed` when the error is permanent or the attempts are used up, `superseded` for a job behind which another waits. `cancelling` ends `cancelled` whatever the error is: the handler failed before a heartbeat told it (Q-ARCH-15530) |
| Wait for the object store | `Worker.settleFailure`, query `WaitJob` | A kind with `KindSpec.Waits` is asked about each failure that is neither a timeout nor a lost lease. With a `Wait` the job returns to `queued` with `attempt - 1`, the error `waiting_for_store` (`reason`, `since`, `tries`) and a growing `run_at`; once `Wait.AtMost` has passed since `since` the attempt counts. `cancelling` ends `cancelled`, a job behind which another waits `superseded` (Q-STOR-15330) |
| Release | `Worker.Quiesce`, then `settle` | `UPDATE … attempt = attempt - 1` back to `queued`; `cancelling` ends `cancelled` |

Every write that settles or annotates a run (complete, cancel, release, fail, wait, checkpoint, progress, heartbeat) names the owner as `locked_by = uid AND attempt = the
claimed attempt`, so a worker that lost the job, or an older run of it, writes nothing. `Worker.running` is keyed by job ID; a finishing run removes its entry only
if it is still its own (a released job the same worker claims again has a new entry), and the result a handler sets lives on the run, not in a map keyed by ID.
The settle writes (complete, cancel, release, fail, wait) are retried four times with 250 ms doubling backoff inside the settle's 15 s deadline; when they still fail
the log says the write was given up and the lease is left to expire, which the reaper turns into a retry (the attempt counts).

`attempt` counts claims. A release subtracts the interrupted claim, so a drain costs a job its progress since the last checkpoint and nothing else.
A wait for the object store subtracts it too, so two runs of a waiting job have the same number: `WaitJob` also compares the error the job was
claimed with, and a repeated write leaves the next run alone. A kind sets `Waits` when nothing starts its work again once the attempts are used
up; `indexjob.WaitsForStore` is the one function for it, and `TestR_ARCH_016_EveryDeclaredKindIsRegisteredWithItsDeclaration`'s file lists the
kinds that have it ([declared_kinds_test.go](../../internal/app/declared_kinds_test.go)).
A coalesced job that would return to `queued` while another waits ends `cancelled` with `error.code = superseded`; one whose cancellation was
asked for has `error.code = cancelled`.
With `KindSpec.HandsOver` (today `vuln-evaluate` alone) the same statement (`FailOrRetryJob`, `ReleaseJob`, `ReapJobs`) gives its checkpoint to
the waiting job. A kind sets it only when its handler can tell from its own reads that the checkpoint still holds. Handing over never waits for a
lock: a waiting job whose row an enqueue holds at that moment starts at the beginning. A job that ends `failed` or is cancelled by a person hands
nothing over.

An enqueue of a `coalesce` kind that meets the waiting job of its key **adjusts** it (`insertJob` / `adjustWaiting` in
[queue.go](../../internal/jobs/queue.go), Q-ARCH-384): under the row lock it runs `AdjustWaitingJob` (`run_at = LEAST(run_at,
now() + delay)`, the arguments replaced when `EnqueueSpec.MergeArgs` returned a change), reports `Result.Moved` / `Result.Merged` and, for a
move, wakes the workers; with `EnqueueSpec.KeepRetry` (the Debian gate's parse and the shadowing check's fetches of Debian and Helm remotes, Q-DEB-163,
Q-DEB-41, Q-HELM-20) a job that waits for its retry (`attempt > 0`, or an error of a run that did not count)
keeps its run time. Nothing moves later; a running job is never touched (the enqueue waits as the one job behind it); `exclusive` returns
the existing job as before; a kind that is not `coalesce` refuses `MergeArgs`. An enqueue without `MergeArgs` is one statement,
`EnqueueCoalesced` (`enqueueCoalesced`, Q-ARCH-1310): it inserts the waiting job, or takes its row `FOR KEY SHARE` and says whether the
enqueue asks for an earlier run time; only then does it run `AdjustWaitingJob` under the row lock. Enqueuers of one key that move nothing
share the row and wait for no other's commit; they share any waiting job of the key, whatever its mode. The claim takes the job while they
hold it, and its run waits for those that took the row before the claim (`Worker.awaitEnqueuers`, Q-ARCH-1313, Q-ARCH-1361); an enqueue
after the claim finds no waiting job and queues the next one. An enqueue that shared the job reads its state once more (`JobIsQueued`,
Q-ARCH-131440) and queues the next one when it no longer waits. `Queue.Running(ctx, tx, key)` reads the running job of a key, for a caller
that must tell it from the waiting one (the Debian reindex).

An enqueue never fails because the key's jobs are claimed or end while it runs (Q-ARCH-131450). After `enqueueTurns` turns `insertOrLock`
ends the search: `InsertOrLockWaitingJob` inserts the waiting job or locks the one that waits, and the claim passes it by until the commit.
Any other enqueue of the key waits for that commit too, and fails after `database.session.lock_timeout`.
An enqueue with `MergeArgs` takes that way at once; `EnqueueNow` has no transaction to hold the lock and refuses `MergeArgs`. An
`exclusive` enqueue whose job ended before it was read, at every turn, returns the newest job of the key (`LastJobByKey`).

Liveness: the loops are watched as `jobs.claim`, `jobs.reaper`, `jobs.scheduler` (while the lease is held), `cluster.leases`, `cluster.changes`,
`cluster.signals`, `cluster.registry` and, on `worker` and `all`, `blob.usage_fold` (the usage fold of R-STOR-003, which beats while it waits, so `storage.usage.fold_interval` needs no validation against the bound). Each call carries a deadline of `min(health.watchdog_timeout / 2, 10 s)` (`cluster.CallTimeout`), and the claim
loop records progress when the replica is unready or every slot is busy. A loop that records progress once per iteration needs its cadence below
`health.watchdog_timeout`: configuration validation rejects `jobs.poll_interval`, `jobs.schedule_tick`, `cluster.epoch_poll_interval`,
`database.lease_check_interval` and `system.heartbeat_interval` at or above it, naming both keys (`Config.validateWatchedLoops` in `internal/config/cluster.go`, called
from the root `Config.Validate`). The rule is the interval alone; an iteration also spends up to one call deadline, so keep real values well below the bound.

### Scheduler

`Worker` holds the `scheduler` lease through `Leaser.Hold`. While held, every `jobs.schedule_tick` `Worker.Tick` reads the database clock, computes
each task's latest due slot with `Schedule.Prev`, and inserts it as `(task, scheduled_for)` with `ON CONFLICT DO NOTHING` on the lease connection (fenced).
A slot refused by `job_task_slot` is already enqueued; one refused by its key (an `exclusive` job queued or running, a `coalesce` job waiting) is offered again on every tick until the blocking job ended or, for `coalesce`, was claimed: a slot that comes while a coalesce task runs waits behind the run.
Missed slots are not replayed, only the latest one. A fresh installation therefore enqueues each task's most recent slot at the first tick.

## Leases and lock categories

Leases are session-level advisory locks on a connection of the lease pool (`db.LeasePool()`, `nil` on `web`; `cluster.NewLeases` returns
`ErrNoLeasePool` for it). All advisory locks use the two-`int4` form with a registered first key:

| classid | Constant | Use | Where taken |
|---|---|---|---|
| 1 | `cluster.LockLease` | Lease, second key = registered lease number (`scheduler` = 1) | `lease_manager.go` |
| 2 | `cluster.LockFetchRetired` | Retired, never reused | nowhere |
| 3 | `cluster.LockMigration` | Migration lock, second key 0 | `internal/meta/postgres/migrate.go` (its own `lockMigration`, compared by a test) |
| 4 | `cluster.LockConfig` | Transaction-scoped configuration lock; `cluster.LockConfigObject(ctx, tx, cluster.ConfigDocuments)`; object types: virtual membership 1 (the saves of virtual repositories and every change whose shadowing check compares the routing, Q-REPO-166360), documents 2, retired 3, Bastion registrations 4 (`cluster.ConfigBastionRegistrations`), automatic name claims 5 (`cluster.ConfigAutoClaims`: manual claim writes and their replay exclusively, every first publish's step shared; a save of claims checks its body and its precondition before it takes it) | callers in configuration transactions |
| 5 | `cluster.LockRepository` | Transaction-scoped repository lock, second key = the repository's id (bounded to `int4` by migration 00290); only through `cluster.LockRepositories`, which takes a set in ascending id order, each once in the strongest mode: a first publish's step shares its repository's and those of the virtual repositories above it (exclusive above a member it writes an auto claim into), a save or a replayed narrowing of a virtual repository takes its own, those above it and those of the members it adds exclusively, the delete of a virtual repository or with detach of a repository virtual repositories list takes those of the saves it stands for (Q-REPO-624) | `lockFirstPublish` ([routing.go](../../internal/repository/routing.go)), `lockVirtualSave`, `lockVirtualSaves` and `lockForDelete` ([effective.go](../../internal/repository/effective.go)), `lockAddedMembers` ([members.go](../../internal/repository/members.go)), a batch for all its entries `lockBatch` ([batch_locks.go](../../internal/repository/batch_locks.go)) |
| 6 | `cluster.LockDebCoordinates` | Transaction-scoped, second key = the repository's id; `cluster.LockRepositoryKey`: a Debian remote's fill shares it before it records a cached file's suites and components, the swap of a parsed index takes it exclusively before it writes the same records, a virtual repository's build shares it before it records where it keeps listing a file (R-DEB-025); a write that created a suite of a local Debian repository takes it exclusively in its commit step and counts the suites (R-DEB-009) | `RecordCoordinates` ([describe.go](../../internal/formatdata/deb/describe.go)), `RecordHeld` ([virtual_store.go](../../internal/formatdata/deb/virtual_store.go)), `holdSuiteCount` ([local_store.go](../../internal/formatdata/deb/local_store.go)), `swap` ([remote_parse_generation.go](../../internal/formatdata/deb/remote_parse_generation.go)) |
| 7 | `cluster.LockDebRemoteDirectory` | Transaction-scoped, exclusive, second key = the id of the release directory's row of `lock_names`; `cluster.LockRepositoryName`: the fill and the re-verification of a release, the swap of a parse and the drop of an index it lists | `lockDir` ([local_store.go](../../internal/formatdata/deb/local_store.go)) from `record` ([remote_store.go](../../internal/formatdata/deb/remote_store.go)), `swap` ([remote_parse_generation.go](../../internal/formatdata/deb/remote_parse_generation.go)) and `dropIndex` ([remote_parse.go](../../internal/formatdata/deb/remote_parse.go)) |
| 8 | `cluster.LockGoModuleFold` | Transaction-scoped, exclusive, second key = the id of the fold's row of `lock_names`; `cluster.LockRepositoryName`: the commits of the module paths of one fold in a Go repository | `LockFolded` ([store.go](../../internal/formatdata/go/store.go)) from `OnCommit` and `OnItemsCopied` |
| 9 | `cluster.LockRepositorySettings` | Transaction-scoped, second key = the repository's id; `cluster.LockSettings`, which takes a set in ascending id order: who decided by a repository's settings shares it to the commit, who changes them or deletes the repository takes it exclusively before the row ([database.md](database.md#what-a-save-of-a-repository-waits-for)) | shared: `holdSettings` and `readRemotes` ([routing.go](../../internal/repository/routing.go)), `fillLink` ([metadata.go](../../internal/proxy/metadata.go)), `sweptRepo.unchanged` ([maven/sweep.go](../../internal/formatdata/maven/sweep.go)), `untaggedRepo.unchanged` ([oci/sweep_untagged.go](../../internal/formatdata/oci/sweep_untagged.go)), `Cleaner.batch` ([cleanup.go](../../internal/remotecache/cleanup.go)); exclusive: `lockRow` and `lockRows` ([busy.go](../../internal/repository/busy.go)) |

[locks_scan_test.go](../../internal/cluster/locks_scan_test.go) scans every Go source and query under `internal/` and `cmd/` and fails on a
one-argument form, an ad-hoc first argument, category 2, a second argument that is not a placeholder, an integer or a column (a hashed
or computed key), or the shared form outside `internal/backup/` and the transaction-scoped shared locks of `locks.go`. It reads a call's
arguments to the parenthesis that closes it, counting nested ones and skipping SQL string literals, so `hashtextextended(… sqlc.arg(…) …)`
is read whole; a call whose parenthesis does not close in the source fails.

A new object type of `LockConfig`, or a new category, brings the words of its wait: a clause in `configObjects`
([lock_list.go](../../internal/cluster/lock_list.go)) or a `postgres.LockWait` in `locks.go`. On a request a wait that runs out is
`503 repository_busy` for the locks of a repository and of its settings and `503 change_in_progress` for every other
([Q-ARCH-48850](../spec/architecture.md#q-arch-48850--a-change-that-waits-too-long-for-another-one-says-so-in-one-of-two-codes));
`TestR_ARCH_019_EveryAdvisoryLockWordsItsWait` holds each to it.

No key is hashed. A lock whose subject is a name within a repository (a Debian remote's release directory, a Go module path's fold)
takes `cluster.LockRepositoryName`: the name's row of `lock_names` (migration 00291, transient in a backup) gives the second key, and the
first lock of a name inserts the row in its own transaction, where a second transaction's insert of the same name waits for the first's
commit as the lock would (Q-ARCH-1314). The lock diagnostics read the repository's id and the name from that row.

### How to add a lease

1. `var LeaseFoo = cluster.RegisterLease("foo", 2)` in the owning package (number unique; panics on a clash). Add the row to R-ARCH-017's table.
2. `leases.Hold(LeaseFoo, func(ctx context.Context, h *cluster.Held) { ... })` before or after `Start`. `ctx` ends when the lease is lost or released.
3. Write through `h.DB()` (one statement at a time on the lease connection) or `h.Tx(ctx, func(db q.DBTX) error)`. `Tx` checks the fence first
   (`pg_locks` lists the lock as granted to this backend) and fails with `cluster.ErrNotHeld` after the loss.
4. Work must restart from a persisted cursor; the next run starts fresh.

There is no fencing token. Fencing is "the singleton's writes run on the lease's own session" (R-HA-006): a holder that lost the lock has
no session to write on, and `Tx` proves the lock with `pg_locks` before the first statement. (An `xid8` token was removed: it is not
monotonic across an asynchronous failover and nothing consumed it.) The loss of a lease (failed `SELECT 1` of the check loop every `database.lease_check_interval`, or a
failing statement on a closed connection) cancels `Held.Context()`, counts `quader_lease_lost_total{task}`, and destroys the connection with `postgres.Destroy`:
its socket closes at once, without waiting for the driver's cancel request, so the server ends the session and its lock as soon as it reads the close and
another replica takes the lease at its next try ([Q-HA-582](../spec/ha-and-helm.md#q-ha-582--a-cut-transactions-socket-closes-before-its-caller-returns-so-the-server-ends-it-without-the-cancel-request),
`TestR_HA_006_ALeaseWhoseConnectionIsGivenUpOnIsFreeWithoutItsCancelRequest` in [stall_test.go](../../test/integration/postgres/stall_test.go)). A failed
unlock and a failed `pg_try_advisory_lock` destroy their connection the same way. The holder loop retries
every `cluster.lease_retry_interval`. `Leases.Release(ctx, id)` unlocks at once and stops retrying (the scheduler lease at drain); `Leases.Stop` unlocks all.

The server's side of a holder that is gone: a vanished one (its node lost, its network cut) is ended by the server keepalive
(`tcp_keepalives_*`, `database.server_keepalive`); a silent one, whose process stopped while its kernel keeps the connection and answers
every keepalive probe (a paused container, a stopped process), is ended by `idle_session_timeout`, which only the lease sessions carry,
at the same bound `idle + interval x count` (`postgres.ServerReleaseBound`, 120 s with the defaults; R-HA-006,
[Q-HA-127](../spec/ha-and-helm.md#q-ha-127--a-lease-session-that-stays-silent-is-ended-by-the-server-within-the-keepalives-bound)).
A live holder is never idle that long: its check loop sends `SELECT 1` every `database.lease_check_interval`, and the configuration
refuses a keepalive bound below three of those (`Database.Validate`). `TestLeases_R_HA_006_FrozenHolder`
([lease_frozen_test.go](../../test/integration/coordination/lease_frozen_test.go)) relays the holder's lease pool through a TCP relay that
freezes (no byte, no close, sockets open) and checks that another replica holds the lease within the bound and that two sessions never did.

## Change areas, signals and caches

### Two classes

| Class | Writes PostgreSQL | Carried by | Use |
|---|---|---|---|
| change | yes: `cluster_epoch` + `cluster_change` | poll (truth) + Valkey `inv` message (early eviction) | configuration, policies, revocations |
| signal | no | Valkey `sig` message, coalesced; consumers also poll | job wake-ups, early evictions of traffic-driven caches |

### How to add a change area

1. A migration (expand) inserts the area's `cluster_epoch` row, in the release that ships the area. `Notify` on an area without a row fails; the poll logs a warning.
2. Add `cluster.RegisterArea(cluster.Area{Name: "authz", Owner: "R-AUTHZ-028", Class: cluster.ChangeArea, PayloadVersion: 1})` to the `init` of `internal/cluster/areas.go`, the only
   place that calls it (`TestAreasAreDeclaredCentrally` fails on any other file). Name `^[a-z][a-z0-9_]{1,31}$`. `TestChangeAreasAreSeeded` (integration) fails when a registered change
   area has no `cluster_epoch` row after the migrations.
3. Write: `changes.Notify(tx, "authz", 1, payload)` inside the writing transaction (a `meta.Tx` of `db.Tx`). The payload is JSON under 1 KiB, never a secret
   (`cluster.ErrPayloadTooLarge` otherwise; send a coarse flush entry instead). The epoch update and the change row run last, just before `COMMIT`, in the stage `meta.StageChangeLog` after every other
   pre-commit step but the audit events' rows (`meta.StageAudit`); several areas in one transaction are updated in name order. A `Notify` from a pre-commit step (the auto claim's `raiseAtCommit`) registers its
   note in that stage too, which writes it the same way. A step that reads the epoch the transaction wrote (`afterEpoch` of `authz`
   and `project`, an idempotent answer's `Finish`) registers in `meta.StageChangeLog` after the `Notify`, so it runs after the notes. After commit the writer applies its own invalidation and publishes the message.
4. Read: register a cache for the area (below), or implement `cluster.Listener` and call `changes.AddListener` before `Start`. `ApplyChange` must be idempotent: it runs
   for the poll, for a Valkey message and for the writer's own commit. Only the poll advances `changes.Applied(area)`.
5. Raising `PayloadVersion` is how a new release writes a new payload shape: replicas that know less flush the area.

The poll (`changelog_poll.go`) applies rows in epoch order and flushes the area (`FlushArea`, reason in parentheses) when the row at the last applied epoch is
missing (`change_log_gap`), a row has a higher payload version (`unknown_payload`), or the history differs: the epoch is lower, equal with another `changed_at`, or the row at the
applied epoch has another `created_at` (`epoch_regressed`). After a flush it takes the database's epoch as its starting point. The poll holds no lock across a
query or a listener call: `areaState.mu` only makes (applied epoch, `changed_at`) one pair for `Changes.AreaState`, so a listener may call `AreaState` from `ApplyChange`
or `FlushArea`. One poll runs at a time (`pollMu`).

### Caches

```go
caches, err := cache.NewRegistry(changes, reg) // once per replica; changes is the cache.Epochs source
changes.AddListener(caches)

tokens := cache.Register[string, Token](caches, "token", cache.Options[string, Token]{
    MaxEntries: 10000,
    SafetyTTL:  5 * time.Minute,               // mandatory
    Areas:      []string{"auth"},
    OnChange: func(c *cache.Cache[string, Token], area string, version int, payload json.RawMessage) {
        c.Invalidate(idFrom(payload))          // without OnChange the whole cache is flushed
    },
})
v, err := tokens.Load(ctx, key, func(ctx context.Context) (Token, error) { return fromDatabase(ctx, key) })
```

`Load` implements the fill rule: it reads `Applied(area)` of every area before the loader, and inserts only if those epochs and the cache's invalidation counter are unchanged afterwards.
`Invalidate`, `InvalidateFunc` and any flush bump the counter, so an early eviction during a fill also stops the insert. `Set` inserts unconditionally (write-through of a value the caller just committed).

**Lock order: a cache's lock, then the registry's.** A fill holds its cache's lock when it reads the applied epochs through the registry. The registry
therefore lists its caches under its own lock and asks them (`Stats`, `FlushAll`, `FlushArea`, `ApplyChange`) without it. With both held, a cache that
registers at that moment stops the start-up for good: the memory guard reads `Stats` every 50 ms while the start-up still registers caches.

A cache with `MaxBytes` needs `Weigh`. Metrics: `quader_cache_requests_total{cache,result}` (`hit`, `miss`, `expired`, `fill_skipped`), `quader_cache_flushes_total{cache,reason}`, `quader_cache_entries`, `quader_cache_bytes`.

### Signals

`signals.Notify(tx, "jobs", payload)` (or `Publish` after the commit) goes to a per-area coalescer: the first signal of an idle area leaves at once, further ones within
`cluster.signal_coalesce_window` leave as one batch, which is sent as several messages of under 1 KiB when it needs them; only a signal without a payload makes it
coarse (`encodeSignal`, [Q-ARCH-1299](../spec/architecture.md#q-arch-1299--a-batch-of-signals-too-large-for-one-message-is-sent-as-several)). Subscribers on the same replica get the batch directly. Without Valkey the signal is dropped and counted
(`quader_cluster_signals_dropped_total{area}`); every consumer polls.

## Replica registry

`cluster.Registry` (one per replica, of the roles `api`, `packages`, `worker`, `web` and `all`, the constants and `ValidRole` of [replica_roles.go](../../internal/cluster/replica_roles.go); `NewRegistry` refuses any other role, Q-OPS-161, Q-OPS-166): `Start` upserts the row (retrying until PostgreSQL answers), a loop on the control connection upserts again every
`system.heartbeat_interval` with the snapshot from `RegistryOptions.Snapshot` (state, checks, Valkey view, runtime) and `RegistryOptions.Leases`. `Drain` writes `draining` and `Stop` deletes the row, both on `RegistryOptions.ShutdownDB` (the request pool, `DB.Main()`, so they do not queue behind the poll and the checks on the control connection), `Drain` within the drain step of the shutdown plan and `Stop` within the close phase's context;
`StopHeartbeat` leaves it (fault injection) and cuts a heartbeat in flight, as a kill does, while `Stop` waits for that heartbeat
until its context ends (`loopLife`, Q-ARCH-503). The heartbeat is an upsert, so a row removed by the prune or a restore comes back; the upsert
never writes over `draining` (Q-HA-308). Both shutdown writes go through `retryShutdownWrite` (Q-HA-307): 250 ms doubling to 2 s between
attempts, the mark until the drain step's context ends (the heartbeat writes `draining` after that), the deletion for at most
`deleteWindow` (15 s) inside the close phase. The first failure is logged with the write's name, the outcome after a retry, and a row left
behind with what it will be listed as (`marked`: signed off, otherwise lost). `noteHeartbeat` logs once when the row has not been written for
longer than `system.heartbeat_stale_after` and again when it is (Q-HA-309).

The job worker's shutdown phases: `Drain` stops the claims, releases the `scheduler` lease and closes `Run.Draining()`; a handler that only
waits returns an error wrapping `jobs.ErrReleased` at it and its job is released at once (Q-ARCH-501; the garbage collection's settle wait
does, Q-STOR-217). `Settle` logs the running jobs once after 5 s (`settleLogAfter`), `Quiesce` cancels the rest with `ErrReleased` and logs
them, and `Stop` ends the loops. On a replica without client listeners the composition root quiesces the engines as soon as the settle step
is over (`waitForTheRest` in [app.go](../../internal/app/app.go), Q-ARCH-502).
`upsertParams` renders one heartbeat's row; `replicaInfoOf` reads one back.

What a heartbeat writes besides the identity (Q-OPS-175; the snapshot is `App.replicaSnapshot` in
[wire_coordination.go](../../internal/app/wire_coordination.go)):

| Column | Content |
|---|---|
| `checks` | every readiness check of R-OPS-001 as `cluster.ReplicaCheck`: `status`, `reason`, `configError` and `durationMs`, the duration of the check's last run (`health.CheckResult.Latency`) in milliseconds to the microsecond. A check without a finished run has no `durationMs`: one that has not run yet, a run skipped because the previous one still hangs (recorded with latency 0), and the synthetic `draining` check. The rows of a release before it have none either. The `valkey` check reads the client's state and takes microseconds, so `App.replicaChecks` takes the round trip of the client's last passed probe instead (`ValkeyStatus.ProbeLatency`, measured in `Valkey.probe` around the write of the probe key or the PING); without a passed probe it has none |
| `valkey` | the replica's view of Valkey, rendered by the caller |
| `runtime` (migration 00044, `jsonb NOT NULL DEFAULT '{}'`) | `cluster.ReplicaRuntime`: the requests the client listener finished since the previous heartbeat, their 5xx, the latency percentiles, the requests in flight, CPU and memory, goroutines, `sampledAt` and `windowSeconds`. What is measured where is in [observability.md](observability.md#runtime-snapshot-of-the-replica-registry-q-ops-175). The JSON names are those of the API's `ReplicaRuntime`; rows are read by replicas of other releases, so a field is added, never renamed (`TestR_OPS_003_RuntimeColumnNames`) |

A release before the column neither writes nor reads `runtime`: its rows keep `'{}'`, which `ListReplicas` reads as no
runtime, and so does a value this release cannot decode (the list does not fail for a display figure); the API then
leaves `runtime` out. A heartbeat whose write fails has drained the sampler's window: the row keeps the previous
snapshot, and the next heartbeat covers only its own period. Tests: `TestR_OPS_003_RuntimeAndCheckDurationsRoundTrip`
and `TestR_OPS_003_RowsWithoutRuntime` ([replica_runtime_test.go](../../internal/cluster/replica_runtime_test.go)),
`TestR_OPS_003_HeartbeatCarriesCheckDurations` and `TestR_OPS_003_RuntimeSnapshotReachesTheAPI`
([runtime_snapshot_test.go](../../internal/app/runtime_snapshot_test.go)), `TestR_OPS_003_ReplicaRuntimeMatchesTheDocument`
(the replica list with and without a runtime against the document, [overview_api_test.go](../../internal/api/v1/overview_api_test.go)); against PostgreSQL
`TestR_OPS_003_ReplicaRuntimeColumn` ([overview_test.go](../../test/integration/postgres/overview_test.go)).

`cluster.ListReplicas(ctx, db, cfg.System)` reads the table on the request pool (`DB.Main`; there is no `Registry.List`); a lost replica lists no leases, so a lease name appears on one live row only. `Lost` is `heartbeat_at < now() - system.heartbeat_stale_after` on PostgreSQL's clock. A row that went stale in the state `draining` has signed off ([Q-OPS-210](../spec/operations-and-observability.md#q-ops-210--a-row-that-went-stale-while-draining-has-signed-off-the-list-leaves-it-out-and-the-prune-deletes-it)): the `WHERE` of the query `ListReplicas` leaves it out, so neither the API, the status screen nor the key-ring view sees it; every other reader of the table (`CountFillingReplicas`, `EndpointsCountServingReplicas`, `LiveReplicas`, `ValkeyPrimaryViews`) counts fresh rows only anyway. `PruneReplicas(ctx, db, staleFor, signedOffAfter)` and `jobs.KindReplicaRegistryPrune`
delete the rows of lost replicas stale for 24 h and signed-off rows stale for `system.heartbeat_stale_after`. The HTTP layer converts `cluster.ReplicaInfo` to its own type; `internal/cluster` imports no edge package. The role of a row is the exact
`--role` name; the API reports it in `roles` (Q-ARCH-341, [http-api.md](http-api.md)).

`cluster.FillCount` (same file) is the n of the fetch share of a remote repository (R-REPO-040, Q-ARCH-297, Q-OPS-165): the live replicas whose role fills client misses
(`FillsClientMisses`: `packages`, `web`, `all`, pools included), counted by `CountFillingReplicas` once per heartbeat interval over the control connection. A failed read keeps the
last value, n is at least 1, and `Get` is the `Replicas` function of `proxy.Options`. It is not the limiters' `replicaCount` of `internal/app`, which counts the replicas of the process's own role and pool.

### The scanner replicas beside the registry

A replica of the role `scanner` has no database connection and no `cluster.Registry`. It reports itself to the scan listener instead
(operations-and-observability.md R-OPS-048, Q-OPS-223), and `packages` writes the row of `scanner_replica` through
`cluster.ScannerReplicas` ([scanner_replicas.go](../../internal/cluster/scanner_replicas.go)): `Record` is one statement that inserts or
refreshes the row on PostgreSQL's clock, keeps `draining` as the last state as the heartbeat does, moves `state_since` only when the state
or its reason changes, and refuses a new UID beyond `MaxRows` live rows of the kind or a UID of another kind; `Remove` is the sign-off.
`ListScannerReplicas` lists by the rule of `ListReplicas` (lost, signed off), and `replica-registry-prune` runs `PruneScannerReplicas` with
the same two ages ([builtin.go](../../internal/jobs/builtin.go)). The sending side is [internal/scanreport](../../internal/scanreport/reporter.go)
and [wire_scanner_report.go](../../internal/app/wire_scanner_report.go); the route is [scanlisten/replicas.go](../../internal/api/scanlisten/replicas.go).
`Reporter.Stop` tries the sign-off again while the scan listener cannot take it (no connection, `5xx`, `429`, `408`), the pause doubling
from 250 ms to 2 s, for `SignOffWindow` (10 s) within the close phase (Q-HA-495): an upgrade rolls `packages` and the scanners at once, and
a sign-off that does not arrive leaves the row of a replica that ended in order in its last state, listed as lost for a day when its
`draining` report did not arrive either (R-OPS-048). The key of a row is the
process's UID, so two processes of one name (the two containers of a `vuln-scanner-grype` or `vuln-scanner-trivy` pod) never share a row (Q-HA-496).
Tests: `TestR_OPS_048_TheRowsOfTheScannerReplicas` against PostgreSQL ([scanner_replicas_test.go](../../test/integration/coordination/scanner_replicas_test.go)),
`TestR_OPS_048_TheSignOffIsTriedAgainWithinItsBound` with a clock of its own ([scanreport_test.go](../../internal/scanreport/scanreport_test.go)).

## Bounds P-13 and P-14

| Bound | Spec | Test | Per change | With `QUADER_PERF_GATE=1` (nightly) | Measured (this machine, `-race`) |
|---|---|---|---|---|---|
| Change propagation with Valkey | P-13 | `TestChangePropagation`, with poll 2 s, so only the message can explain it | every change reaches B; at most 20 of 200 changes take 400 ms or longer (`CheckWoken`, [Q-ARCH-495](../spec/architecture.md#q-arch-495--the-per-change-check-of-p-13-is-that-the-notification-carried-the-change-and-the-p50-bound-moves-to-the-nightly-run)) | p50 ≤ 20 ms, p99 ≤ 100 ms | p50 1.2 to 9 ms, p99 4 to 88 ms (host load 15 to 40) |
| Change propagation without Valkey | P-13 | same, Sentinel address that does not answer, poll 1 s | at most 3 of 30 changes take longer than `epoch_poll_interval` + 1 s (`CheckPolled`, [Q-ARCH-1298](../spec/architecture.md#q-arch-1298--without-valkey-the-per-change-check-of-p-13-and-p-14-is-that-the-poll-carried-the-work-and-the-p99-bound-moves-to-the-nightly-run)) | p99 ≤ `epoch_poll_interval` + 1 s | p99 about 1.0 s |
| Job pick-up with Valkey | P-14 | `TestJobPickup`, with `jobs.poll_interval` 5 s | at most 6 of 60 pick-ups take 1 s or longer (`CheckWoken`: only the poll explains those, [Q-ARCH-468](../spec/architecture.md#q-arch-468--the-per-change-check-of-p-14-is-that-the-notification-woke-the-job-and-the-p50-bound-moves-to-the-nightly-run)) | p50 ≤ 100 ms, p99 ≤ 1 s | p50 5 ms, p99 13 to 52 ms |
| Job pick-up without Valkey | P-14 | same, poll 1 s | at most 4 of 40 pick-ups take longer than `poll_interval` + 1 s (`CheckPolled`) | p99 ≤ `poll_interval` + 1 s | p99 1.0 s |
| Invalidation, with Valkey and without | R-OPS-021 | `TestInvalidationPropagation`, 10 rounds; poll 10 s with Valkey, 500 ms without | at most one round in ten past a fifth of the poll (`CheckWoken`) or past `epoch_poll_interval` + 1 s (`CheckPolled`, [Q-ARCH-1394](../spec/architecture.md#q-arch-1394--a-tail-or-a-median-of-an-integration-test-is-enforced-with-the-switch-and-a-push-checks-the-mechanism)) | the slowest ≤ 1 s with Valkey, ≤ `epoch_poll_interval` + 1 s without | with Valkey p50 11 ms, slowest 12 ms; without p50 0.36 s, slowest 0.50 s |
| A CI mapping on another replica | [R-CI-019](../spec/ci-federation.md#r-ci-019--mapping-management-api-and-dry-run-evaluation) | `TestR_CI_009_ACachedMappingSetFollowsTheChangeAreaOnEveryReplica` of [ci](../../test/integration/ci/mappings_test.go); poll 2 s with Valkey, 500 ms without | 20 mappings, at most 2 past 400 ms (`CheckWoken`); 12 without, at most one past 1.5 s (`CheckPolled`, [Q-CI-148](../spec/ci-federation.md#q-ci-148--a-ci-mappings-propagation-is-checked-per-change-its-p99-in-the-nightly-run)) | 100 mappings, p99 ≤ 1 s; 12, p99 ≤ `epoch_poll_interval` + 1 s | with Valkey p50 2.7 ms, p99 24 ms; without p50 0.48 s, slowest 0.49 s |

The p99 bounds are tail-sensitive: the runner pods keep a CPU limit, and the throttling of the Linux scheduler stalls a
process for periods of 100 ms ([Q-ARCH-220](../spec/architecture.md#q-arch-220--p-13-starts-its-clock-at-the-commit-and-its-p99-is-enforced-in-the-nightly-performance-run)),
which CI showed as p99 100 to 122 ms with p50 1.5 ms. Without the switch the tests log a p99 above the bound and pass; the switch is set by
`make test-performance`, which the workflow "HA and Performance (nightly)" runs ([releasing.md](releasing.md#ha-and-performance-nightly)):

```
make integration-up test-performance integration-down
```

All of them log p50, p99 and the maximum. The checks are in [testenv/latency.go](../../test/integration/testenv/latency.go)
(`CheckPolled`, `CheckWoken`, `CheckTail`); the switch and the percentile are those of [test/perfgate](../../test/perfgate/perfgate.go),
which `testenv.PerfGate` and `testenv.Percentile` call: the nearest rank, so that with fewer than 100 samples the p99 is the maximum and
of the propagation test's 200 the third largest.

P-13 runs from the return of the writer's `COMMIT` ([Q-ARCH-220](../spec/architecture.md#q-arch-220--p-13-starts-its-clock-at-the-commit-and-its-p99-is-enforced-in-the-nightly-performance-run)): the test registers an After hook before `Notify`, which stamps the commit and runs before the change is queued for publication. The writer's own statements and `COMMIT` are PostgreSQL latency (p99 up to 120 ms on a loaded host) and are not part of the bound. After the commit the path has no window or timer: `Changes` queues the message, one goroutine publishes it, and the subscriber's reader hands it to the cache. To find a delay, stamp the commit, the queue exit, the end of `PUBLISH` and the arrival at the subscriber; at present the `PUBLISH` round trip is the whole tail, and it follows the host's CPU scheduling.

"Valkey unavailable" is a client with a Sentinel address that refuses connections: it constructs degraded and `Available()` is false, as at a real outage.

## Tests

Unit tests next to the code (cron table, registry rules, fill rule, notify ordering, signal coalescing, lock-category scan). Integration tests in
[test/integration/coordination](../../test/integration/coordination/) (`//go:build integration`, own database per test, replicas as in-process objects with pools of their own):

```
set -a; . .dev/integration/env; set +a
go test -tags integration -race ./test/integration/coordination/...
```

| File | Covers |
|---|---|
| `leases_test.go` | one holder across two workers, web holds no lease connection, session termination, fencing, explicit release |
| `coalesce_test.go` | a coalesced enqueue moves the waiting job earlier and never later, merges arguments, leaves a running job alone, and exclusive is unchanged |
| `jobs_test.go` | web never in `locked_by`, exclusive and coalesce keys, backoff, attempts, reaper, lost lease, cancel, readiness gate, unknown kinds |
| `latency_test.go` | P-13, P-14 |
| `invalidation_test.go` | R-OPS-021: an invalidation in force on the other replica, with Valkey, without it and with a client that cannot reach it |
| `changes_test.go` | epoch order, regression, reused epoch, gap, unknown payload, prune, `PollNow`, the fill rule against the log |
| `heartbeat_test.go` | the heartbeat judges and extends only the runs of its worker: a job claimed while a heartbeat is in flight, a row held without a run |
| `areas_test.go` | every registered change area has its `cluster_epoch` row after the migrations |
| `registry_test.go` | registration, heartbeat, lost (no leases listed), replacement, draining, prune; `TestReplicaSignOff`: a replica killed while draining (`Drain`, then `StopHeartbeat`) leaves the list and the fetch share's count once stale and is pruned at the next run, one killed while ready stays listed as lost; `TestReplicaRegistryRoles`: every role value stored as given with its pool, the fetch share's count; `TestReplicaLostWithDefaults` waits 30 s with the shipped values |
| `scheduler_test.go` | one scheduler, no duplicate slot across a hand-over, retention exception, postponed slot, drain releases the lease |
| `drain_test.go` | E0.14 on two replicas: cursor every 100 ms, graceful shutdown, resume with `attempt` unchanged |
| `shutdown_failover_test.go` | `TestShutdownThroughASwitchover` (F-146, F-137): a job that only waits is released at the drain and finishes on the other worker; the replica's connections are ended and new ones refused for 2 s (`ALTER DATABASE … ALLOW_CONNECTIONS false`, `pg_terminate_backend`) inside the drain step and inside the close phase, and the row is `draining` when the step returns and gone after `Stop` |
| `watchdog_test.go` | claim held by `pg_sleep` past the watchdog bound |

## Not covered here

- The Kubernetes parts of E0.6, E0.13 and E0.14 (force-deleted pod, `dev-failover`, k6 under a node drain) belong to the e2e harness.
- A PostgreSQL failover under load and Valkey failover during propagation are not exercised at this level; the poll's behaviour after one is covered by the regression tests.
