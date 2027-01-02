# Backup, restore and the revocation journal

Status: the contracts of the lane are built (phase 7, first step): the schema, the on-target format, the ports, the run record with
its lease, the configuration, the command tree, the API operations, the metric families, the audit events and the registries.
`create`, `list`, `verify`, `delete`, `prune`, `restore` and `admin post-restore` are built, and no constructor returns `backup.NotBuilt`
any more, the restore onto existing blob stores (R-BAK-025, [reuse.go](../../internal/backup/restore/reuse.go)) with them. The
specification is [backup-and-restore.md](../spec/backup-and-restore.md); the decisions behind the cut are
[ADR-157](../decisions.md#adr-157--the-backup-lane-is-cut-into-ports-formats-and-registries-that-its-work-packages-fill-in-files-of-their-own)
and [ADR-158](../decisions.md#adr-158--a-journal-object-is-an-envelope-around-the-producers-entry-and-replay-is-a-registry-of-handlers).

## What to have in your head first

- **A backup is a manifest plus files in an S3 target.** The manifest is written last and is the commit point; a pool of
  blobs addressed by SHA-256 is shared by all backups of a target; the database is exported table by table from one
  `REPEATABLE READ` snapshot. Nothing about this is spelled outside [internal/backup/format](../../internal/backup/format).
- **A manifest is judged before it is read.** `manifest.sig` beside it is signed with a key only the backup pod holds;
  `format.OpenManifest` is the one way to a `Manifest`, and it refuses before it decodes ([The signature](#the-signature-of-a-backup)).
- **The database decides who may write the target.** One `create` or `delete` run is active ([Q-BAK-4](../spec/backup-and-restore.md#q-bak-4--where-run-state-and-the-one-at-a-time-rule-live));
  the run row carries the lease, the progress and the garbage-collection hold. `RunStore`, `Handle` and `AcquireSlot` are the
  only code that writes it.
- **A failure is an exit code.** [internal/backup/exit.go](../../internal/backup/exit.go) maps every error to the codes of
  R-BAK-013; the Job's pod failure policy reads them (2, 3, 4 and 6 are final, 75 and 1 are retried).
- **Everything that varies by domain is a registry** filled in a file of the owning package: table classes
  (`tables.Register`), revision columns (`meta.RegisterRevisionColumn`), restore fix-ups (`fixup.Register`), remote-cache purgers
  (`fixup.RegisterPurger`), journal replay handlers (`journal.Register`), audit events with the journal flag.

## Layout

```text
cmd/quader/
  backup.go               dispatcher, backupEnv, exit mapping, output helpers (shared, stable)
  backup_create.go        create                      -> newCreator
  backup_list.go          list                        -> newLister
  backup_verify.go        verify                      -> newVerifier
  backup_delete.go        delete, prune               -> newDeleter, newPruner
  backup_restore.go       restore                     -> newRestorer
  backup_keygen.go        keygen (no configuration)
  admin_postrestore.go    admin post-restore          -> newPostRestorer
internal/backup/
  listing/                the scan of a target (complete, refused or incomplete), the one reader of manifests, the blob-list reader that checks itself, `backup.Lister`; fixture/ writes test backups
  retention/              policy, the pruning stage, the pool sweep, delete and prune runs, the marker check
  verify/                 `backup.Verifier`, the shared-digest merge, the download throttle
  runstoretest/           in-memory `RunStore` for the tests of the operations that write run rows, and `Verifications`, the in-memory record of verifications
  doc.go exit.go state.go ports.go runner.go metrics.go      the contracts
  runstore.go handle.go slot.go                              the run record, the lease, the one-active rule
  verification.go         the record of a verification (`backup_verification`), its store and reader on PGStore, VerificationNotRecorded (Q-BAK-85)
  pooldamage.go           the marks of damaged pool objects and the copies found corrupt, on PGFacts (R-BAK-032 item 8)
  format/                 backup ID, layout, marker, manifest (+ JSON Schema) and its signature, blob list and its merge, the age recipients and identities
  clientside.go           RequireIdentity (exit 6 naming the recipients), LoadIdentities of --identity-file (R-BAK-027)
  target/                 the port of the S3 target, a leaf package (standard library only) so that internal/blob/s3 implements it; targettest/ is an in-memory implementation for tests
  fixup/                  the registry of restore fix-ups and remote-cache purgers
  tables/                 the table registry (R-BAK-004)
internal/journal/         object, ports, replay handlers and the update rule, metrics
internal/config/backup.go the backup.* keys (R-BAK-011) and the journal keys (R-HA-054)
internal/meta/postgres/
  migrations/00046_backup.sql   backup_run, backup_blob_pin, storage_usage_recount()
  migrations/00183_backup_pool_damage.sql   the marks of damaged pool objects (R-BAK-032 item 8)
  migrations/00208_backup_verification.sql  the record of the verifications; verify leaves backup_run (Q-BAK-85)
  queries/backup.sql            run record, pins, hold check, outbox, the marks and the corrupt copies
  queries/backup_verification.sql  the verifications: insert at the end, history, list, the newest ended one
  tables_backup.go              export classes of the four tables
internal/audit/events_backup.go the six audit events of the lane
internal/backup/gauges/   the shared reading of the job (ReadJobs, Overdue, LastFailure) and the Collector that sets the gauges
  gaugestest/             an in-memory backup.RunReader for tests
internal/api/v1/backups_api.go  the four read-only operations and the backup block of /system/info
internal/app/wire_backup_gauges.go  registers the lane's families, the gauge source and the API's sources
internal/app/wire_deletions.go      the deletion pause's API and its gauge (R-HA-025, Q-BAK-130)
internal/api/v1/system_deletions_api.go  GET /system/maintenance/deletions and POST …/resume
```

## Responsibilities

| File | Responsibility |
|---|---|
| [format/id.go](../../internal/backup/format/id.go) | `ID`, `NewID`, `ParseID`: `<yyyymmdd>T<hhmmss>Z-<4 hex>` (R-BAK-002) |
| [format/layout.go](../../internal/backup/format/layout.go) | `Digest`, `Layout`: every key below the target prefix, `ParsePool`, `ParseBackupKey` |
| [format/marker.go](../../internal/backup/format/marker.go) | the target marker and its bound `MaxMarker`, `Check` (exit 4), the adoption compare-and-swap |
| [format/manifest.go](../../internal/backup/format/manifest.go) | `Manifest` and its types, `Encode`, the unexported `decodeManifest` (refuses a higher format: exit 6), `Validate` (also the name of every file: the one a backup writes, Q-BAK-900) |
| [format/signing.go](../../internal/backup/format/signing.go) | `SigningKey` (generate, parse, load, `SignManifest`; renders nothing), `PublicKey`, `TrustedKeys`, `OpenManifest` with the reader's `Requirement`, `Authenticity`, `AuthenticityError` (exit 6, `backup_not_authenticated`); R-BAK-033, R-BAK-034 |
| [format/manifest.schema.json](../../internal/backup/format/manifest.schema.json) | the JSON Schema a test validates every manifest against |
| [format/clientside.go](../../internal/backup/format/clientside.go) | `Recipients` (`backup.encryption.recipients_file`, `Encrypt`), `Identities` (`--identity-file`, `Opens`, `Open`), both of age's hybrid type only (Q-BAK-192), `ShortKeys` for a message: the one place that imports age (R-BAK-027) |
| [format/bloblist.go](../../internal/backup/format/bloblist.go) | `BlobListWriter`/`Reader` (zstd text), `Diff` (referenced vs known: new list and to-copy set), `Union` (the keep set), `SumWriter` |
| [tablefile.go](../../internal/backup/tablefile.go) | `OpenTableFile`, the one reader of a table file: age, zstd, held to the manifest's sizes and SHA-256 (Q-BAK-190); `OpenHeldTableFile` for one read into memory, at most 64 MiB |
| [target/store.go](../../internal/backup/target/store.go) | `target.Store`: Head, Get, Put, Writer, List (ordered), Delete, Copy, Probe; the errors |
| [target/targettest/conformance.go](../../internal/backup/target/targettest/conformance.go) | `Conformance`: the contract suite the in-memory target and the S3 adapter both run |
| [blob/s3/s3target/target.go](../../internal/blob/s3/s3target/target.go) | `s3target.Target`, `NewTarget`: Head, Get, Put (conditional create), List, Delete, Probe, `CheckSSE` |
| [blob/s3/s3target/target_writer.go](../../internal/blob/s3/s3target/target_writer.go) | the multipart streaming `Writer` |
| [blob/s3/s3target/target_copy.go](../../internal/blob/s3/s3target/target_copy.go) | `Copy`: `CopyObject`, or `UploadPartCopy` above the single-copy limit |
| [fixup/fixup.go](../../internal/backup/fixup/fixup.go) | `Register`, `RegisterPurger`, `Fixups`, `Purgers`; the orders of the core fix-ups |
| [exit.go](../../internal/backup/exit.go) | exit codes, failure codes, `ExitCode`, `ErrorCode`, `BusyError`, sentinel errors |
| [state.go](../../internal/backup/state.go) | `Operation`, `State`, `Hold`, `Trigger`, `Progress`, `Run`, `NewRun` |
| [runstore.go](../../internal/backup/runstore.go) | `RunStore`/`RunReader` and `PGStore` over `queries/backup.sql` |
| [handle.go](../../internal/backup/handle.go) | `Handle`: heartbeat, lease renewal only on progress (one that could not be stored is made by the next heartbeat), stall and supersession cancel the context, `Fence` |
| [slot.go](../../internal/backup/slot.go) | `AcquireSlot`: exit 3 for a live run, wait for a stale run's lease (R-BAK-010) |
| [ports.go](../../internal/backup/ports.go) | `Snapshotter`/`Snapshot`, `Facts`, `BlobSource`, `BlobStateReader`, `BlobSink` |
| [runner.go](../../internal/backup/runner.go) | `Creator`, `Lister`, `Verifier`, `Deleter`, `Pruner`, `PruneStage`, `Restorer`, `PostRestorer`, options, results, `NotBuilt` |
| [metrics.go](../../internal/backup/metrics.go) | the families of R-BAK-014, all set by the replicas |
| [journal/object.go](../../internal/journal/object.go) | `Object` (with `Parts`, set by the replayer), `Part`, `Key`, `ParseKey`, `DayPrefixes` |
| [journal/authenticator.go](../../internal/journal/authenticator.go) | `Authenticator` over the keys derived from the key ring: `Sign` gives the stored bytes, `Open` checks the signature and then decodes the same text ([Q-HA-588](../spec/ha-and-helm.md#q-ha-588--an-object-of-the-revocation-journal-is-the-signed-text-of-its-entry)) |
| [journal/refusal.go](../../internal/journal/refusal.go) | why an object is not replayed (`Refusal`, `Unreadable`), the closing warning, and `NeedKeys`, which stops a replay the key ring cannot authenticate ([Q-HA-589](../spec/ha-and-helm.md#q-ha-589--the-replay-applies-signed-entries-alone-reports-every-other-object-and-stops-only-for-a-key)) |
| [journal/ports.go](../../internal/journal/ports.go) | `Store`, `Outbox`, `Shipper`, `Reader` |
| [journal/replay.go](../../internal/journal/replay.go) | outcomes, `Handler` registry, `Narrower[T]`, `ApplyUpdate[T]`, `Summary`, `Replayer` |

## Architecture

`create` runs in the `backup` pod: it inserts the run row (`AcquireSlot`), sets the hold, opens the snapshot through a
`Snapshotter`, writes the blob list and the table files through `target.Store`, copies the pinned blobs from a `BlobSource`, one present
copy per blob over every connection (R-BAK-030), and finishes with the signature and the manifest. `Handle` heartbeats for the whole time and cancels the
run's context when the run is superseded or stalled. `restore` runs in the restore Job as the owner: it checks every connection, anchors,
migrates to the backup's step, copies blobs from the pool to the `BlobSink` of the first connection without drain, loads, migrates
forward, runs the fix-ups of `fixup.Fixups()` in one transaction, the purgers of `fixup.Purgers()`, replays the journal of every source
connection through a `journal.Replayer`, verifies and finishes. Both read the same `format` package.

The revocation journal is independent of the backup: the audit writer inserts a `revocation_outbox` row in the transaction of the
change, a worker job (`journal.Shipper`) signs each row and writes it to every connection without drain through its guard, and a replay
(`journal.Replayer`) applies the handlers that the domains registered to the signed entries of every connection, merged by entry. `quader backup
restore` and `quader admin post-restore` run the same replay.

### The S3 target adapter

`s3target.NewTarget(ctx, cfg config.Backup, f *outbound.Factory, opts ...s3.TargetOption) (*s3target.Target, error)` is how `cmd/quader` turns the
configuration into a `target.Store`; `NewTargetWithClient` takes an HTTP client from `internal/outbound` instead of a factory. The
`Target` builds its own client from `backup.target` only (endpoint, region, `ca_file`, credential chain, encryption): it never
reads an element of `storage.connections`, so the runtime credential of a blob-store connection cannot reach it (R-BAK-015, Q-STOR-165). `Endpoint()` and `Bucket()` give
the same-bucket check of R-BAK-002 what it compares against the source.

- **Keys** are full object keys; the caller joins `backup.target.prefix` (`format.Layout`). The adapter adds nothing.
- **Writer** collects `backup.database.part_size` bytes, uploads each full part with `UploadPart` and creates the multipart upload
  only when a second part follows; an object that fits one part is one `PutObject`. `Close` returns the object as `HeadObject` reports
  it and sets `SHA256` from the stream; `Head` reports `SHA256` only for a single-request object (a multipart checksum is composite).
- **Conditional create** (`PutOptions.IfAbsent`) sends `If-None-Match: *`; on a store that rejects it the adapter checks with a
  `HeadObject` first (Q-BAK-27). `ErrConditionalUnsupported` is not returned by this adapter.
- **Delete** sends 1,000 keys per request and accepts any number of keys; a missing key is no error.
- **Copy** is `CopyObject` up to the single-copy limit (5 GiB) and `UploadPartCopy` parts of `backup.copy.part_size` above it, both
  with the target's encryption headers. A source on another endpoint, `AccessDenied` or `NotImplemented` return
  `target.ErrServerCopyUnavailable`; the caller decides by `backup.copy.server_side` whether to stream. Tests lower the limit and the
  parts with `s3target.WithSingleCopyLimit` and `s3target.WithCopyPartSize`, and the writer's part with `s3target.WithWritePartSize`.
- **Liveness** (Q-BAK-51, Q-STOR-168). A copy request has no body, so the byte-idle watchdog cannot judge it: each request is
  bounded by `2 min + size / 8 MiB/s` (`WithCopyBound`), runs on a client without a response-header timeout, and a bound that
  expires returns `ErrServerCopyUnavailable` after aborting the multipart upload within 10 s. `ObjectRef.Progress(copied)` is called
  after each part and every 10 s meanwhile (from an adapter goroutine; wire it to `Handle.Tick`). `PutOptions.SizeHint` sizes the
  parts of `Writer`; pass the blob's size from a streaming copy. A download's idle watchdog runs only during a read.
- **Probe** writes, reads back, heads and deletes one object and returns the Head result. `CheckSSE(o)` compares it with
  `backup.target.sse` and names `backup.target.sse.mode` on a mismatch; a store that rejects the encryption headers fails the probe
  with the same hint (R-BAK-026). The stack's SeaweedFS has no KMS and answers an SSE-S3 write with a 500, so the integration tests
  use mode `none` there and `s3` against a store that encrypts (`workingSSE` in the test).
- Conformance: `targettest.Conformance` runs against `targettest.Mem` and against the adapter
  ([target_adapter_test.go](../../test/integration/backup/target_adapter_test.go), `make test-integration`).

## How to add

**A journal handler for an event of a domain.**

1. Flag the event type with `Journal: audit.JournalRevocation` in `internal/audit/events_<area>.go` (already done for the events of
   R-HA-054's table) and pass the entry with the audit event in the transaction of the change.
2. In a file `journal_replay.go` of the package that owns the object, call `journal.Register(journal.Handler{Domain, Events, Apply})`
   from `init`. `Apply` runs in its own transaction as the owner, must be idempotent and must never grant or delete.
   Where repeating an act the backup holds would undo what came after it, ask `held.Event` first ([held.go](../../internal/journal/held/held.go), Q-ARCH-1524).
3. For an update event implement `journal.Narrower[T]` for the object's access-bearing state and call `journal.ApplyUpdate`. The rule asks
   the comparator in both directions: `Narrows(current, after)` to apply, `Narrows(after, current)` to see that the object is within the
   after-state already ([Q-HA-35020](../spec/ha-and-helm.md#q-ha-35020--an-update-whose-object-is-already-within-its-after-state-is-in-effect)).
   It must answer false in either position when it cannot tell, and the state it gets holds only what the entry names. Where it takes an
   object that is switched off for narrower, the handler compares what the object stores before it reports `already in effect`. What a
   handler does beyond the two actions it does for `Applied` and `Suspended` alone.
   An object whose suspension is its switch sets `UpdateActions.Off` from the row it locked: the rule then suspends nothing that is off
   already. Where such an object still stores more than the after-state, the handler returns `Result.KeepsMore`, the note and the journaled
   state ([Q-HA-77310](../spec/ha-and-helm.md#q-ha-77310--suspended-is-said-by-the-run-that-switched-the-object-off)).
   An object that is a set of independent pieces can be cut instead: its handler keeps the object's own pieces that the journaled state holds
   too, returns the same outcomes and does not call the rule, and the writer asks the same function what to journal. The trust anchor is the
   one such object ([journal_anchor.go](../../internal/signatures/store/journal_anchor.go),
   [Q-SIG-8420](../spec/signatures.md#q-sig-8420--an-anchors-change-is-journaled-unless-it-only-adds-and-the-replay-cuts-the-anchor)).
   An object Quader fetches instead of storing a person's change is held out of use until the fetch reaches the journaled state, which the handler queues: the
   public trust roots ([roots_hold.go](../../internal/signatures/store/roots_hold.go),
   [Q-SIG-8430](../spec/signatures.md#q-sig-8430--after-a-restore-a-public-root-that-a-later-refresh-narrowed-is-out-of-use-until-a-refresh-succeeds)).
4. An act whose entry can pass the audit writer's 1 MiB is cut into parts: set `Handler.PartOf`, which verifies a part and names its
   group, and let `Apply` act on `Object.Parts` together (Q-BAK-138; the item store's `filesPart` is the example).
5. Test with the cases of the owning page's acceptance criteria: `applied`, `already in effect`, `subject unknown`, `skipped`,
   `suspended`.
6. An event whose entry is read and never replayed sets `Handler.Record` in place of `Apply`: the replay passes it over without a line or a
   count, and `Check` returns it in `CheckResult.Records`.
7. A handler that decides by a later entry sets `Handler.Survey`: it gets the handler's entries before any is applied, reads no database,
   and `Apply` finds its result in `Env.Survey`, or nil, for which it takes the careful side (`surveySettings` of
   [journal_replay_settings.go](../../internal/repository/journal_replay_settings.go) is the example).
8. Work the handler queues goes through `jobs.EnqueueTx` with a declared kind, or through a format's port, whose kinds are declared
   (Q-ARCH-1513). A kind only a registry knows stops the replay at the entry, also when it runs again.

**A restore fix-up.** Add a file to `internal/backup/fixup/` that calls `fixup.Register(fixup.Fixup{Name, Order, Apply})` from
`init`; the transaction is the one of step 6. `quader admin post-restore` runs the orders of `pitrOrders`
([postrestore.go](../../internal/backup/postrestore/postrestore.go)), `OrderFormats` among them: a fix-up of another order that does not
only repair what a backup leaves out belongs there too, and in the table of [R-BAK-022](../spec/backup-and-restore.md#r-bak-022--state-a-restore-rebuilds-or-invalidates). A remote-cache purge of a format uses `fixup.RegisterPurger`.

**A table.** `tables.Register(name, class, options)` in the package that owns it, in the same change as its migration; the migration
test fails otherwise (R-BAK-004).

**A metric or an audit event of the lane.** The families are in `backup.NewMetrics` and `journal.NewMetrics`; the events are in
`internal/audit/events_backup.go`. Names are a public contract (R-OPS-008, R-OPS-014).

## Tests

- Unit: `go test ./internal/backup/... ./internal/journal/...`. `targettest.Mem` is the in-memory target (ordered listings,
  conditional create, request counts); `format` has golden shapes and a schema check.
- Integration: [test/integration/postgres/backup_runstore_test.go](../../test/integration/postgres/backup_runstore_test.go) runs the run
  store, the hold check and `storage_usage_recount()` against the shared PostgreSQL (`make test-integration`).
- Command wiring: `TestBackupCommands` in [cmd/quader/main_test.go](../../cmd/quader/main_test.go).
- The scenarios of R-BAK-029 as a suite: `test/integration/backup/scenario_*_test.go` run scenarios 1, 2, 5, 7 and 10 against the shared stack
  with the real S3 store ([scenario_env_test.go](../../test/integration/backup/scenario_env_test.go) has the helpers: `sourceOf`,
  `deepVerify`, `downloadsMatch`). Scenario 1 (`TestR_BAK_029_ConsistencyUnderLoad`) runs a publish, delete, trash and collect loop with grace
  0s while `create` runs and judges the restored installation by the objects its items reference; scenario 2 collects every source blob after
  the backup; scenario 5 runs three backups with `keep_last 2` through the pruning stage; scenario 7 serves npm from the old and the restored
  installation and checks that the old `ETag` gets a `200`; scenario 10 ships the journal, kills the restore during the replay and resumes it.
  The cluster side (the drill into a second namespace, overlapping Jobs, drain and `kill -9`, E5.12) is the `backup` set of the end-to-end suite
  ([e2e.md](e2e.md#the-backup-tests)).

## Restore

`quader backup restore` is [internal/backup/restore](../../internal/backup/restore) over four ports; `cmd/quader/backup_restore.go` joins them.

| File | Responsibility |
|---|---|
| [restore/restore.go](../../internal/backup/restore/restore.go) | `Restorer`: the lock, the checks, the nine steps, the stall watchdog, the exit mapping, the summary |
| [restore/checks.go](../../internal/backup/restore/checks.go) | checks 1 to 8 of R-BAK-020, each an exit 6 that names its number; check 1 opens the manifest with `RequireVerified`, or with `AcceptUnauthenticated` for `--accept-unauthenticated` (R-BAK-035); `sourceJournals`: the stores the journal is read from, for the warning and the error of check 8 |
| [restore/witness.go](../../internal/backup/restore/witness.go) | the records of completed backups in the journal: the handler that only records, the entry's strict reader, and what check 8 says of the chosen backup and of newer ones |
| [restore/blobs.go](../../internal/backup/restore/blobs.go) | step 3: workers, server-side copy with the fall-back to streaming; `blobList`, which every step opens the list with and whose `Drain` compares the SHA-256 (Q-BAK-148) |
| [restore/source.go](../../internal/backup/restore/source.go) | the table files as the load's source; the canary rows of check 3 |
| [restore/ports.go](../../internal/backup/restore/ports.go) | `Session` (implemented by `postgres.RestoreSession`), `BlobStore` (`s3target.BlobSink`), `Journal`, `AdoptEnv`/`AdoptReport` |
| [restore/reuse.go](../../internal/backup/restore/reuse.go) | `--existing-blobs reuse` (R-BAK-025): check 5 on evidence, the resumed mode, the adoption walk with the writer check, the pause of the finish |
| [restore/claim.go](../../internal/backup/restore/claim.go) | the step `claim` before step 3: the restore's incarnation into every connection's marker, and the wait `DefaultClaimSettle` after a reused one (Q-BAK-133) |
| [app/wire_restore_adopt.go](../../internal/app/wire_restore_adopt.go) | `RestoreAdopt`: the orphan sweep over every connection with deletions forced off, on the restore's session |
| [meta/postgres/migrate_restore.go](../../internal/meta/postgres/migrate_restore.go) | `RestoreSession`: the lock, `MigrateTo` (the runner's restore mode, R-BAK-023), the marker |
| [meta/postgres/backup_load.go](../../internal/meta/postgres/backup_load.go) | the load transaction: order from the foreign keys, stage tables, `COPY`, sequences, damaged blobs |
| [meta/postgres/backup_restore_state.go](../../internal/meta/postgres/backup_restore_state.go) | inspection of check 4, anchor, phases, `Fix`, `Finish`, the statements of the revision and blob fix-ups |
| [fixup/](../../internal/backup/fixup) `jobs.go system_state.go revisions.go storage_usage.go mirror_state.go` | the core fix-ups of R-BAK-022 |
| [blob/s3/s3target/blobsink.go](../../internal/blob/s3/s3target/blobsink.go) | the blob sink: server-side copy from the target, streaming with hashing, the prefix listing and the probe |

**Phases and resumption.** The marker `restore_in_progress` carries the phase: `blobs` (set with the last schema step), `loaded` (set by
the load transaction), `fixed` (set with the fix-ups). A step is skipped when the phase is past it, and steps 5, 7 and 8 are idempotent.
`Deps.Hook` names the points (`step2:anchored`, `step2:migrated:<n>`, `step3:copied:<n>`, `load:<table>`, `step5` to `step7`, `adopt`,
`step8`, `step9`); the tests
stop the restore there, and the kill tests run the binary.

**The connections** (R-BAK-030). `Deps.Connections` is every connection of the restoring configuration with its `BlobSink` over the
runtime credential, its bucket and its prefix (`restoreConnections` in `cmd/quader/backup_restore.go`). Step 3 writes into the first
without drain (`Restorer.sink`); check 5 lists every prefix and accepts a marker of the backup's installation that names that
connection, and only the sink may hold blobs after an anchor; check 7 probes every connection. The fix-up `storage-copies` records a row
of `storage_connections` per connection and a copy of every live blob on the sink under its prefix, verified when this process streamed
and hashed every blob of step 3 and skipped none (`Restorer.streamedAll`, `fixup.Env.SinkVerified`, Q-BAK-72), and no queue row.
`DeleteUnreferencedBlobs` of step 7 drops the copy rows of the blob rows it deletes.

**Onto existing blob stores** (R-BAK-025). `RestoreOptions.ExistingBlobs` is recorded in the marker (`RestoreMarker.ExistingBlobs`, kept
by the load's re-insert); a resumed run with another value fails before check 5. Check 5 with `reuse` calls `checkReusedPrefix`: marker,
`FirstForeign` with the R-STOR-059 families, then `checkFixedProperties` against the backup's `storage_keys`. Step 3 decides per digest in
`copier.sealedHas` (keep, present): plain by size and with `--deep` by `BlobSink.Matches`; encrypted by record and by `Restorer.sinkKey`,
the key the fix-up records; counts land in `Restorer.counts`. Step 2 draws the restored incarnation into
`RestoreMarker.Incarnation`; the step `claim` writes it into every marker through `BlobStore.ClaimMarker`, the fix-ups and the adoption
take it from there (`Restorer.incarnation`), and `Deps.ClaimSettle` shortens the wait in tests. The step `adopt` after `caches` calls `Deps.Adopt` (`app.RestoreAdopt`:
`blob.Collector.Sweep` with `Paused` returning true and `SweepOptions.Observe` feeding `writerCheck`); `Deps.WriterSkew` is the tests'
margin, production uses `DefaultWriterSkew`. `stepFinish` sets the pause with `MaintenancePauseDeletions` in the finishing transaction.
Tests: `reuse_test.go` (unit), `test/integration/backup/restore_reuse_test.go`.

**The journal.** `restoreJournal` in `cmd/quader/backup_restore.go` points a client at each connection of `manifest.source.connections`
(`sourceLocations`: the client settings of the restoring connection of the same id, or of its first, at the source's bucket, prefix and
endpoint), opens them with `replay.OpenJournal` and the keys derived from the restore's key ring, and builds the replayer over the restore's
session. `Check` (check 8) reads the whole replay window without applying anything: it fails when no connection can be listed and when the
key ring cannot authenticate an entry, before the restore changes anything. `app.BindReplayHooks` binds the process hooks the replay reaches (the
signing-key bindings, Debian's and Hex's hooks of removed keys); the item store binds none, so a test process keeps its replica's
([Q-ARCH-1511](../spec/architecture.md#q-arch-1511--the-restores-item-store-binds-nothing-of-the-process-and-its-commands-bind-what-the-replay-reaches)).
The ports of a restore record their events as `system:restore` (`restoreActor`), for no request stands behind them; a format's port takes
the `actor` of `formatPorts` (`TestR_HA_054_EveryFormatsEventOfAReplayNamesTheRestore`).
Their ports and `app.ReplayContent`'s item store queue through `jobs.DeclaredQueue`: an index build of Debian, RPM or Alpine is a job row
of the entry's transaction, which the first replica's worker finds by polling; a kind no package declares is refused
([Q-ARCH-1512](../spec/architecture.md#q-arch-1512--the-replay-of-a-restore-queues-its-follow-up-work-as-declared-jobs)). So every kind a
format's code enqueues is declared, and `CheckEnqueuedKindsDeclared` of [internal/archtest](../../internal/archtest/enqueuedkinds.go) holds
it ([Q-ARCH-1513](../spec/architecture.md#q-arch-1513--every-job-kind-a-formats-code-enqueues-is-declared)). Test through the binary:
`TestR_DEB_032_APostRestoreReplaysAKeyPromotionWithTheCommand` of `deblocal`, `TestR_TF_021_APostRestoreQueuesTheReindexThatSignsWithTheNewKey`
of `terraformlocal`.

**The remote-cache purge (step 7).** The purgers need `fixup.Env.Items`, the storage delete path. `Deps.Items` builds it on the restore's
session; `app.RestoreItems` ([wire_restore_items.go](../../internal/app/wire_restore_items.go)) composes the item store with the format hooks
and nothing else ([Q-ARCH-347](../spec/architecture.md), [Q-BAK-43](../spec/backup-and-restore.md)). A hook that enqueues a job or reads a blob
on removal needs its stand-in replaced there. Test: `restore_caches_test.go`.

**Tests.** Unit: `go test ./internal/backup/restore/ ./internal/meta/postgres/ -run 'R_BAK'` (the checks table, the phases, the load order).
Integration, against the shared stack: `restore_full_test.go` (the end-to-end criteria and the derived state), `restore_checks_test.go`
(every check, the edited migration, the lock), `restore_kill_test.go` (`kill -9` at steps 2, 3 and 4 with the `quader` binary of
`testenv.QuaderBinary`, `.out/integration-bin/quader`, and the exit codes of the command). Each kill comes while the restore waits at a
gate the test holds: in step 2 an event trigger holds the first DDL command of a step at an advisory lock once 8 steps are recorded
(`gateSchemaSteps`); in step 3 a TLS proxy in front of the store, which the blob connection and the target both name so the copy stays
server-side, holds the 21st write into the blob prefix (`writeGate`); in step 4 the load, every table copied, waits for a sequence the
test holds with `ALTER SEQUENCE`. A backup is built by hand from the `format` package (`restore_fixture_test.go`).
## The backups screen

`/admin/system/backups` (R-UI-048), the tab **Backups** of the page **System status** (R-UI-164), renders the three operations of
R-API-050 and sends nothing but `GET`. It lives with the other system screens in
[web/src/app/features/system/backups/](../../web/src/app/features/system/backups/); the page's header
([system-page.ts](../../web/src/app/features/system/system-page.ts)) holds its **Pause automatic refresh** and **Refresh now**. The
dashboard reads the same summary for its row **Last backup** (R-UI-165) and its `verification` for the mark beside it
(`verificationMark` of [dashboard-model.ts](../../web/src/app/features/system/dashboard-model.ts), Q-UI-1742).

| File | Responsibility |
|---|---|
| [api/backups-api.ts](../../web/src/app/api/backups-api.ts) | `BackupsApi` (`runs`, `run`, `summary`, `verifications`) over the generated shapes; no method that is not a GET |
| [api/testing/fakes-backups.ts](../../web/src/app/api/testing/fakes-backups.ts) | `FakeBackupsApi`, `sampleRun`, `sampleSummary`, `sampleVerification` for the component specs |
| [backups-page.ts](../../web/src/app/features/system/backups/backups-page.ts), `.html`, `.scss` | the tab: status, the card Verification (the summary's `verification`), run in progress, runs with filters (`operation`, `state` query parameters) and "Load more", the open run, the verifications with their rows opened in place (20 findings, then **Show all**, Q-UI-1740), stored backups, restore notice; refresh on the status screen's interval (Q-BAK-36), paused and triggered by the page's header through `SystemRefresh` |
| [backups-model.ts](../../web/src/app/features/system/backups/backups-model.ts) | pure functions: `stateView` (badge tone, icon, word and hint per state, Q-BAK-37), `verificationView` (green only without a finding), `findingsText`, `triggerText`, `findingKindText`, durations, result accessors, `manualRunCommand` |
| [backup-state.ts](../../web/src/app/features/system/backups/backup-state.ts) | the state as the standard badge |
| [manual-run-panel.ts](../../web/src/app/features/system/backups/manual-run-panel.ts) | the `kubectl` command with the copy button; placeholders while `manualRun` is empty |
| [core/http/problem-messages-backup.ts](../../web/src/app/core/http/problem-messages-backup.ts) | one translated sentence per failure code of [exit.go](../../internal/backup/exit.go) (R-UI-042) |

- The Job name of the manual command is `<cronjob>-manual-<unix seconds>`; `manualRunCommand` cuts the CronJob part to 45 characters
  (and drops a trailing separator) so that the name has at most 63. `--from=cronjob/…` keeps the full name.
- A new failure code in `exit.go` needs a case in `describeBackupProblem` and a German unit in `messages.de.xlf`; the build fails
  on a missing translation, and `backups-page.spec.ts` lists the codes it expects to be translated.
- Tests: `backups-page.spec.ts` (component tier, fixtures) and the journey [16-backups.spec.ts](../../web/e2e/tests/16-backups.spec.ts),
  which asserts that every request of the visit is a `GET`. The states that need a cluster (a run in progress, an interrupted
  run, a lease-expired run) are covered by fixtures in the component tier and by the backup suite of `test/e2e`.

## The chart

The CronJob `<fullname>-backup` runs `quader backup create --trigger schedule`, the CronJob `<fullname>-backup-verify` runs
`quader backup verify --latest --trigger schedule` (Q-BAK-85), the Job `<fullname>-restore` runs `quader backup restore <id>`
(with `restore.enabled`); they read the shared `quader.yaml`, run as a ServiceAccount of their own and take the exit codes of
[exit.go](../../internal/backup/exit.go) as their failure policy (2, 3, 4 and 6 fail the Job, for the verify pod 2, 5 and 6; an eviction
is ignored, 75 and 1 are retried). None opens a port: the backup pod's metrics listener is gone (Q-BAK-85), and every family of R-BAK-014
is a replica's. Both are rendered only with their switch, `backup.enabled` (off by default, Q-HA-17) and `restore.enabled`. The alerts of R-BAK-014
(with `backup.enabled` only) and those of the journal are rules of the chart over the metric names of [metrics.go](../../internal/backup/metrics.go) and
[journal/metrics.go](../../internal/journal/metrics.go): a renamed family fails `TestPrometheusRule`. What the chart renders, the Secrets of
each Job and the tests are in [helm-chart.md](helm-chart.md#the-backup-and-restore-jobs).

## The platform check

The task `backup-check` (R-HA-023, `40 5 * * *`, queue `maintenance`) runs [platform.Checker](../../internal/backup/platform/platform.go) and stores
its report in `system_state` under `backup_check`; every replica sets `quader_backup_check_ok{check,connection}` from that row in its
database gauges (`exportBackupCheck` in [wire_backup_check.go](../../internal/app/wire_backup_check.go), Q-OPS-185). Only what
`backup.recovery_window` and `backup.object_versioning` declare is checked (`archive_mode`, `archive_outcome` from `pg_stat_archiver`, `grace_period`, and per connection
`object_versioning`, `noncurrent_expiry`, each over the bucket of every connection of the configuration, `platform.ConnectionBucket`,
with the connection in the result, its detail and the label); a setting the credential may not read is unknown and has no series
(`s3.ErrProtectionUnknown`). `base_backup` is always unknown and stands in the report while WAL is archived: no code sees PostgreSQL's base
backups, so three alerts of the chart read the backup tool's metrics ([helm-chart.md](helm-chart.md#the-prometheusrule), Q-HA-35010, Q-HA-51880). `quader admin backup check` runs the same checks on demand over every connection and exits 5 when one fails. The bucket reads are `VersioningStatus` and `NoncurrentExpiries` of
[internal/blob/s3/protection.go](../../internal/blob/s3/protection.go); a rule counts when it reaches the connection's blobs or journal (Q-HA-27140). Tests: `TestR_HA_023_*` in `internal/backup/platform` and
`test/integration/backup/platform_check_test.go`.

## Conventions

- Test names carry requirement IDs (`R-BAK-010`), never decision IDs.
- A package of the lane that needs a new shared shape changes it in `format`, `target`, `fixup` or `journal` and says so in its
  change; it does not copy the shape.
- The AWS SDK is imported in `internal/blob/s3` only (which implements `target.Store` and imports the leaf `internal/backup/target`); pgx in `internal/meta/postgres` and `internal/cluster` only.
- Migrations of the lane start at 46 and are expand steps; a table gets its export class in the same change.

## Target operations: list, verify, delete, prune

Code: [listing](../../internal/backup/listing), [retention](../../internal/backup/retention), [verify](../../internal/backup/verify);
wiring in [cmd/quader/backup_targetops.go](../../cmd/quader/backup_targetops.go) and the three command files. Decisions:
[Q-BAK-28, Q-BAK-29, Q-BAK-30](../spec/backup-and-restore.md#q-bak-28--quader-backup-list---json-is-flat-schemastep-and-keyids-stand-at-the-top-of-each-entry).

| File | Responsibility |
|---|---|
| [listing/scan.go](../../internal/backup/listing/scan.go) | `Dirs` (one listing, no manifest read), `Manifests` (`Scan`: newest first, each complete, refused or incomplete; `Read`, `Open`): the one place that fetches a manifest and its signature; `DatabaseBytes` |
| [listing/bloblist.go](../../internal/backup/listing/bloblist.go) | `CheckBlobList` (SHA-256 against the manifest) gives the `CheckedList` that `OpenBlobList` takes (another entity tag, or a wrong entry count, fails), `HashObject` |
| [listing/lister.go](../../internal/backup/listing/lister.go) | `Lister`, `Describe` (manifest to `backup.Listing`) |
| [retention/policy.go](../../internal/backup/retention/policy.go) | `Policy.Expired`: not among the newest `keep_last` and older than `keep_within`; the newest is never selected |
| [retention/stage.go](../../internal/backup/retention/stage.go) | `Stage` implements `backup.PruneStage`: marker check, deletions (manifest first, fenced), incomplete directories, sweep when due and no backup is refused, `retained`, `refused`, escrow reminder |
| [retention/sweep.go](../../internal/backup/retention/sweep.go) | `Sweeper`: proves the lists, merges keep set and pool listing in one pass, deletes in batches of 1,000 behind the fence |
| [retention/runner.go](../../internal/backup/retention/runner.go) | `Runner`: the `delete` run (`Delete`, `Pruner()`): reads the facts, takes the slot, heartbeats, ends the row |
| [retention/marker.go](../../internal/backup/retention/marker.go) | `CheckMarker` (exit 4 / exit 2), `RunSweepClock` (reads `poolSweptAt` from recorded results) |
| [verify/verify.go](../../internal/backup/verify/verify.go) | `Verifier`: one listing of the target (the selection, the newest complete backup, an empty target as a finding), manifest and file checks, then the pool check over all selected backups at once; the manifests of backups with findings looked for again (`superseded`); the in-process stall watch; one record at the end (`record`, the first 1,000 findings stored) |

How the create pipeline calls the stage: build a `retention.Stage` (store, layout, policy, `SweepInterval`, `Facts`, `Audit`, `Clock`)
and call `Prune(ctx, handle, &result)` in state `pruning`. The stage fills `Retention`, `Retained`, the deletion counters and
`PoolSweptAt`, appends warnings and sets `Outcome` to `completed_with_warnings` when there are any; `result.BackupID` must be the run's
own ID (its directory is never an "incomplete" one, and its key IDs are what the escrow reminder compares with). An error means nothing
further was deleted.

**How to add a check to verify.** Add the finding in `checkFiles` (a file of the backup) or `checkObject` (a pool object), give it a
`backup.FindingKind` only if the five of R-BAK-019 do not fit, and add a case to `verify_test.go`. A check must stay keyless: it reads
the stored bytes, and only `--deep` with `--key-ring` and an identity opens anything (Q-BAK-85).

**The record of a verification** ([Q-BAK-85](../spec/backup-and-restore.md#q-bak-85--a-scheduled-keyless-verification-of-the-newest-backup-recorded-where-the-backups-login-cannot-write)).
A verification is no `backup_run`: it holds no slot, no lease and no handle, and writes one `backup_verification` row at its end through
`backup.VerificationStore` (`PGStore.Record`), with both times taken from the database. [backup_verify.go](../../cmd/quader/backup_verify.go)
opens the database with the login the pod holds; the chart's `<fullname>-backup-verify` mounts the replicas' login, and the backup's own
login gets `42501` on the insert (H-555). What a failure to record means is the trigger's: `--trigger schedule` returns
`backup.VerificationNotRecorded` (exit 2 `record_refused` or exit 75), `manual` logs it. The stall rule of R-BAK-013 is a `stallWatch` in
the verifier (ticks from the listing, the files and the pool workers), since there is no heartbeat to stop.

**Tests.** Unit tests run against `targettest.Mem`; `listing/fixture` writes whole backups (real digests, a valid manifest) and
`runstoretest.Mem` stands in for the run table, `runstoretest.Verifications` for the record of the verifications. A store wrapper that reorders `List` produces the out-of-order key of R-BAK-017.
[test/integration/backup/target_ops_test.go](../../test/integration/backup/target_ops_test.go) runs retention, sweep, list, verify and
delete through the real adapter against the stack's S3 store (encryption mode `none`: the stack's store rejects SSE-S3).

The delete runs of [backup_targetops.go](../../cmd/quader/backup_targetops.go) read their facts through the create pipeline's
`backup.PGFacts` ([pgfacts.go](../../internal/backup/pgfacts.go), `SystemFacts`), the schema step included.
**Client-side encryption (R-BAK-027).** A table file is `COPY` text → zstd → age (with `Deps.Recipients`) → `SumWriter` → the
upload ([export.go](../../internal/backup/create/export.go)), so the manifest's `sha256` and `compressedBytes` describe the stored
object and every size check stays keyless. Every reader of a table file goes through `backup.OpenTableFile`, which hashes the stored
bytes below `Identities.Open`: the load and the canaries of the restore ([source.go](../../internal/backup/restore/source.go)) and
`backup.ReadBackupKeys` (restore check 3 and verify). `backup.RequireIdentity` runs before the first of them: in check 3, and in verify's `checkFiles` only when an
identity was given, since a verification reads no plaintext (Q-BAK-85); `--deep` without one counts an encrypted copy of such a backup as
not authenticated, because its storage keys are encrypted to the recipients. The blob
list stays plain, because the next run's diff and the sweep read it in the backup pod, which holds no identity. `quader backup list`
prints `AES256+age`. A test of a new reader encrypts with `fixture.Spec.Recipients` or `format.ParseRecipients`.

## The signature of a backup

R-BAK-033 to R-BAK-036; the choices are [Q-BAK-140](../spec/backup-and-restore.md#q-bak-140--the-signing-key-is-a-file-of-the-backup-pod-the-public-keys-are-every-readers-configuration) and the eight after it.

| Step | Code |
|---|---|
| `backup.signing.trusted_keys` becomes `format.TrustedKeys` once per command, exit 2 for an element that is no key | `openBackupEnv` in [backup.go](../../cmd/quader/backup.go) |
| `backup.signing.key_file` is loaded by `create` alone; a key the installation does not trust is exit 2 | [backup_create.go](../../cmd/quader/backup_create.go), `checkSigning` in [create.go](../../internal/backup/create/create.go) |
| The signature over the encoded manifest, right before the manifest | `sign` in [finalize.go](../../internal/backup/create/finalize.go) |
| Every read | `listing.Manifests`, then `format.OpenManifest` |

**A new reader of a manifest** goes through `listing.Manifests` with the `Trusted` of its dependencies and says what a `Refused` backup means
to it. `decodeManifest` is unexported, so there is no other way. A restore asks for `RequireVerified`, everything else for
`RequireVerifiedIfTrusting`.

**A test** signs with `fixture.SigningKey(t)`, which returns a key and the trusted keys that hold it (`fixture.Spec.SigningKey` signs the
backup it writes); the integration tests share `signing()` of
[restore_fixture_test.go](../../test/integration/backup/restore_fixture_test.go), and every backup of theirs is signed.


## The read side: API, info block and gauges

One reading of `backup_run` and `backup_verification` serves every replica-side view, so the API, the UI, the info block and the alerts agree
([Q-BAK-35](../spec/backup-and-restore.md#q-bak-35--the-gauges-of-the-job-are-one-evaluation-of-single-row-reads-per-replica-and-30-seconds)).

| File | Responsibility |
|---|---|
| [gauges/jobs.go](../../internal/backup/gauges/jobs.go) | `ReadJobs`: newest success, newest failure (an ended `failed`/`abandoned` create run, or an active create run whose lease expired; `interrupted` never), the active runs and the database's clock. `Jobs.Overdue` (1.5 x the expected interval, `nil` without a success), `Jobs.LastFailure` (only when newer than the last success), `Jobs.ActiveRun` |
| [gauges/collector.go](../../internal/backup/gauges/collector.go) | `Collector.Refresh`: one evaluation that sets `backup.Metrics` and `journal.Metrics`, reused for `gauges.Reuse` (30 s); a failed read keeps the previous values and is retried at the next call. The last-success and last-failure families are reset first, so they have no series until the event exists |
| [gauges/gaugestest/mem.go](../../internal/backup/gauges/gaugestest/mem.go) | `Mem`: an in-memory `RunReader` with the ordering, filters and keyset of the SQL, a database clock and a call counter |
| [gauges/jobs.go](../../internal/backup/gauges/jobs.go) (`VerificationOverdue`, `TargetBehind`) | the two conditions of the verification, shared by the summary and the alerts `QuaderBackupVerifyStale` and `QuaderBackupTargetBehind` (Q-BAK-85) |
| [../../internal/api/v1/backups_api.go](../../internal/api/v1/backups_api.go) | `ListBackupRuns`, `GetBackupRun`, `GetBackupSummary` (with `verificationStatus`), `ListBackupVerifications`, `backupInfo` (the `backup` block of `GET /system/info`), `BackupServices` (the options: the two readers, the two expected intervals, whether the backup has a login of its own, `manual_run`, the `restored_from` reader) |
| [../../internal/app/wire_backup_gauges.go](../../internal/app/wire_backup_gauges.go) | `laneMetrics` (registers `backup.NewMetrics` and `journal.NewMetrics` once per replica), `registerBackupGauges` (the database gauge source `backup`), `backupAPI` (the options of the API) |

- **Where the numbers come from.** The pins left (`quader_backup_pinned_blobs`) are `progress.pinsLeft` of the active run, written by
  its heartbeat; no read names the pin table, and a test of the package fails if one does. The duration is `finished_at - started_at`;
  the sizes and the damaged count are the newest successful create run's `result`.
- **Clocks.** A lease is compared with the database's clock, which `RunReader.ActiveRuns` returns
  ([Q-API-206](../spec/api-and-ui.md#q-api-206--a-runs-leaseexpired-and-the-overdue-mark-are-judged-on-the-databases-clock)). A list
  or a single run reads it only when a run of the answer is active.
- **The stored backups** of the summary are the `retained` list of the newest successful create or delete run that recorded a
  `retention`, found among the newest 25 runs of each operation (Q-BAK-41); each carries the signature's state the run found, judged
  again with the keys the replica trusts (`signatureNow`), and the summary's `refused` is the newest ten of that run's `refused` list, with
  `refusedTotal` (R-BAK-034).
- **Who registers the families.** `App.laneMetrics` is the one place; the worker job that ships the revocation journal takes
  `journal.Metrics` from it, because a second `journal.NewMetrics` on the registry panics.
- **Tests.** Unit: `go test ./internal/backup/gauges/... ./internal/api/v1/ -run 'R_API_050|R_OPS_004|R_BAK_014'`. Integration:
  [test/integration/backup/api_gauges_test.go](../../test/integration/backup/api_gauges_test.go) inserts real `backup_run` rows and
  checks the collector over `PGStore` (stepping its clock over the 30 s reuse) and a replica's API, info block and `/metrics`;
  [verification_record_test.go](../../test/integration/backup/verification_record_test.go) runs a verification with the backup's own
  login (refused, nothing recorded) and with the replicas' (one row, which the gauges read).

## npm and NuGet in backups and restores

The format parts of the lane live in the data packages of the formats and register themselves from `init`; the composition roots
link them (`internal/backup/fixup` imports both, `internal/app` binds them).

| File | Responsibility |
|---|---|
| [formatdata/npm/journal_replay.go](../../internal/formatdata/npm/journal_replay.go) | the handlers of `npm.unpublish` and `npm.version.restored` (R-NPM-047, Q-NPM-134): set and remove the tombstone of a number (`holding` is the decision by what the database holds), apply the dist-tag rule (`semver.TagsAfterRemoval`), raise `rev_seq`; the files follow the platform's entries ([items.md](items.md)) |
| [formatdata/npm/journal_replay_tags.go](../../internal/formatdata/npm/journal_replay_tags.go) | the handlers of `npm.dist_tag.set`, `npm.dist_tag.delete` and `npm.deprecate` (Q-NPM-14280): repeat the act on a version served with the entry's integrity; `tagSet` and `deprecated` are the decisions |
| [formatdata/deb/journal_replay.go](../../internal/formatdata/deb/journal_replay.go) | the handler of `deb.coordinates.changed` (R-DEB-032, Q-DEB-302): sets the coordinates of a package file and queues the index build; `crossed` is the decision over the bounds |
| [formatdata/npm/restore_purge.go](../../internal/formatdata/npm/restore_purge.go) | `PurgeRemoteCaches`: per npm remote repository the storage delete path, then `remote_cache_entries` and `npm_remote_packages` (R-BAK-008) |
| [formatdata/nuget/journal_replay.go](../../internal/formatdata/nuget/journal_replay.go) | the handler of `package.published` / `package.deleted` (R-NUGET-033, Q-NUGET-259): the number of a version the database does not hold is reserved or refused; `numberStep` is the decision as a function of the number's state alone, so that the end state does not depend on the order of its entries, and an addition or a removal that names other bytes than a reservation turns it into `removed` with a warning (Q-NUGET-112); a stored version and a `removed` tombstone stay as they are, and the files follow the platform's entries ([items.md](items.md)) |
| [formatdata/marks](../../internal/formatdata/marks/replay.go) | the one handler of `package.metadata_changed` (Q-HA-63450): the entry of a yank, a retirement, a retraction, a listing or a deprecation, and the checks before it is repeated. A format's part is `journal_marks.go` of its data package, registered with `marks.Register`: the mark it writes, `Decode`, which refuses what the operation refuses, and `Apply`, which writes the rows. `TestR_HA_054_EveryFormatThatMarksAVersionRepeatsItAfterARestore` fails for a format with a `Yanker` or a `Deprecator` that has none |
| [formatdata/nuget/restore_purge.go](../../internal/formatdata/nuget/restore_purge.go) | `PurgeRemoteCaches` for NuGet: no tombstone, no index rows beyond the cache entries |
| [formatdata/oci/restore_purge.go](../../internal/formatdata/oci/restore_purge.go) | `PurgeRemoteCaches` for OCI: the storage delete path, whose hook drops the manifest rows and references, then `remote_cache_entries` |
| [backup/fixup/npm.go](../../internal/backup/fixup/npm.go), [nuget.go](../../internal/backup/fixup/nuget.go), [oci.go](../../internal/backup/fixup/oci.go), [deb.go](../../internal/backup/fixup/deb.go), [ansible_remote.go](../../internal/backup/fixup/ansible_remote.go) | the `fixup.RegisterPurger` registrations; `TestR_BAK_008_TheFormatsRegisterTheirPurgers` fails for a format with the class `remote` that has none |
| [meta/postgres/queries/backup_formats.sql](../../internal/meta/postgres/queries/backup_formats.sql) | the statements of all of the above |
| [backup/tables/classes_test.go](../../internal/backup/tables/classes_test.go) | reads the export-class table of R-STOR-047 from the spec page and compares it with the registrations; the format tables are all `data` |

- **The storage delete path of a purger.** A purger gets `fixup.Env.Items`, a `fixup.CacheEraser`; the restore sets it to the item store
  (`App.Items()`, [wire_files.go](../../internal/app/wire_files.go)), whose `EraseCache` ([items/erase.go](../../internal/items/erase.go))
  removes every file of a remote repository in batches, each in a transaction in which the format's storage hook runs (so the cached
  version rows go and `packages.rev_seq` grows), then the folders. A purger does not delete items itself.
- **`system_state.restored_at` is an RFC 3339 string.** `packages.RestoredAt` parses it with `time.RFC3339Nano`; the finishing transaction
  of the restore must write that form (`to_jsonb(to_char(now() AT TIME ZONE 'utc', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"'))`), not PostgreSQL's
  text form. A value that does not parse makes the document revalidation fail and the stored marks decide (the "upstream unreachable"
  branch of `BeforeArtifactWith`), which hides the restore from npm's tarball gate.
- **Tests.** Unit: the entry validation of both handlers, the registrations, the table classes. Integration
  ([test/integration/backup/formats_*_test.go](../../test/integration/backup)): every outcome of both replay tables against the shared
  PostgreSQL with a replica serving the protocol routes on top, the purgers against the npm and NuGet test upstreams, and the restore bound of R-NPM-025. The restore-level client
  runs (`npm`, `dotnet`) are the end-to-end suite's.

## The revocation journal (package D)

| File | Responsibility |
|---|---|
| [journal/ship/ship.go](../../internal/journal/ship/ship.go), [outbox.go](../../internal/journal/ship/outbox.go) | `Shipper` over the `Target`s, every connection without drain (R-STOR-059): one walk of the outbox in id order per run (`Claim(after, limit)`), each row written to every target that does not hold it, a target that fails left out for the rest of the run (Q-STOR-270), a row deleted once every target holds it and its partial marks written to `revocation_outbox_shipped` otherwise (`MarkShipped`), `Discard` when the journal is off; `Options.Signer` signs each row, and the newest entry each key signed is recorded (`RecordSigned`) before a row leaves the outbox; a guard's `blob.ErrDisplaced` stops the shipper for the process's life with one `ERROR` line (`Stopped`, which the trigger of [wire_journal.go](../../internal/app/wire_journal.go) reads, Q-BAK-139); the `Outbox` over the queries of `backup.sql` |
| [journal/ship/store.go](../../internal/journal/ship/store.go) | `ConnectionStore`: the journal's store over a connection's guard, with the connection's payload checksum on every write |
| [journal/replay/reader.go](../../internal/journal/replay/reader.go) | `Reader` over one `Source` per connection (`ReaderOf`; `NewReader` for one store): day prefixes, every version of every object opened by the `Authenticator`, the signed entries merged by ID (the same entry on two connections is one), every other object returned with its reason and whether its key's entry was found, a connection that cannot be listed reported and left out, none listed an error (Q-STOR-271), sorted by time and ID |
| [journal/replay/replayer.go](../../internal/journal/replay/replayer.go) | `Replayer`: `NeedKeys` before the first entry, one transaction per entry, panic and unknown event become `skipped`, `emit` passes the subject, the detail and the note of every result through the scrubber for the output and the summary, so a handler names its subject as it is ([Q-OPS-5530](../spec/operations-and-observability.md#q-ops-5530--a-journal-entry-is-stored-as-its-producer-wrote-it)), summary event, the closing warning as the last line |
| [journal/replay/parts.go](../../internal/journal/replay/parts.go) | the groups of an act cut into parts (Q-BAK-138): held until every place is there, applied once with `Object.Parts`, a line per part; an incomplete group `skipped` |
| [journal/replay/open.go](../../internal/journal/replay/open.go) | `CredentialsFile` and `LoadCredentials` (one element per connection, Q-BAK-73), `Location` and `OpenJournal` (shared by the restore and the post-restore): a client per connection, with its element of the file and the version listing, or with the blob-store credential |
| [blob/s3/journalstore.go](../../internal/blob/s3/journalstore.go) | `JournalStore`: put, list (with versions on request), get; the reader's store |
| [jobs/journal.go](../../internal/jobs/journal.go), [app/wire_journal.go](../../internal/app/wire_journal.go) | the job kind `revocation-journal-ship` on its own queue `journal` (Q-HA-544), the timer that enqueues it, `journalTargets` (the connections without drain, each through its guard) and `journalConnections` (the label values of the backlog gauge) |
| `journal_replay.go` in `internal/auth/token`, `internal/auth/principal`, `internal/authz`, `internal/project` | the handlers and comparators of the identity and authorization events |
| [blob/restoreversions](../../internal/blob/restoreversions/restoreversions.go), [blob/s3/versions.go](../../internal/blob/s3/versions.go), [cmd/quader/admin_restoreversions.go](../../cmd/quader/admin_restoreversions.go) | `quader admin storage restore-versions`: finds the copies without an object on each connection (or the one `--connection` names), lists the versions of each such key on its connection, removes the delete markers younger than *t* |
| [maintenance](../../internal/maintenance/deletions.go), [cmd/quader/admin_maintenance.go](../../cmd/quader/admin_maintenance.go), [queries/maintenance.sql](../../internal/meta/postgres/queries/maintenance.sql) | the deletion pause in `system_state` (with what a restore onto existing blob stores left for the sweep, `SetRestore`): `quader admin maintenance pause-deletions` and `resume-deletions`, `State` and `ResumeAs` behind `GET` and `POST /api/v1/system/maintenance/deletions[/resume]`, the gauge `quader_deletions_paused_since_timestamp_seconds` ([gauge.go](../../internal/maintenance/gauge.go)); one audit event per change |
| [backup/postrestore](../../internal/backup/postrestore/postrestore.go), [cmd/quader/admin_postrestore.go](../../cmd/quader/admin_postrestore.go) | `quader admin post-restore`: replica rows, deletion pause, sessions, the fix-ups of orders jobs, system state, revisions, formats and index holds (`pitrOrders`, Q-ARCH-1543), `restored_at`, the check of the stored copies, which switches the download links off unless it found every one (`checkStorage`, Q-STOR-9110), replay, `system.restored` |

A test that plants or reads an entry signs it: a unit test with [journaltest](../../internal/journal/journaltest/journaltest.go), an
integration test with `Stack.JournalAuth` or `Stack.Journal` of [testenv](../../test/integration/testenv/journal.go).

The reader reads every version of a key (`journal.AllVersions`), the replayer
starts at `min(t, newest audit event) - margin` (`Options.Newest`; the events of the migration, the clean-up and the restore itself do
not count, so a new actor that writes before the marker exists belongs in `JournalNewestAuditEvent`; the marker keeps the start for a
resumed run, `ReplayOptions.Newest`), the shipper quarantines a row that
cannot be encoded
(`ship.Quarantiner`, `OnQuarantine`), and `postrestore` keeps two `system_state` keys: `post_restore_in_progress` (the gate,
`postgres.PostRestoreMarkerKey`) and `post_restore_done` (the last restore point that completed). Marks of declared bindings are
`<role>|<kind>:<name>` entries; `authz.suppressionKey` is the one place that builds them, and the group handler in `principal`
writes the same form by hand (keep them equal).

Queries are in [journal.sql](../../internal/meta/postgres/queries/journal.sql). A handler takes IDs only, applies a removal as recorded
or runs `journal.ApplyUpdate` with its comparator, and returns a `Result`; `ci.token.revoked` is replayed by the token package because
`RecordCIRevoked` lives there. The gauge `quader_revocation_journal_pending{connection}` is the gauge package's (`RunReader.JournalPending`
per connection without drain of the replica's configuration, `RevocationOutboxPendingByConnection`). Tests:
`go test ./internal/journal/... ./internal/authz ./internal/project ./internal/auth/token` (the shipper and the replay over two in-memory
stores in `TestR_STOR_059_*`) and the integration files `test/integration/backup/journal_*_test.go`. Post-restore refuses to run when no fix-up is registered for the orders it needs, so it
works only together with the restore package's fix-ups.

### Producers that a review found without an entry

| Change | Entry | Replay | Code |
|---|---|---|---|
| A Bastion registration disabled or deleted | `bastion.disabled`, `bastion.deleted`: `{principalId, name, mode}` | disable the registration in the entry's way, never more lightly, hard for a deletion (`replayDisable`, domain `bastion`) | [state.go](../../internal/bastionmain/state.go) (Q-BAS-145, R-BAS-133) |
| A project taken off a Bastion's list, a Bastion taken off a repository (also by a move) | `bastion.project.removed`: `{bastionId, projectId, name, project}`; `repository.bastion.removed`: `{repositoryId, bastionId, name}` | delete the allow row (its choices go with it) or the choice | [distribution.go](../../internal/bastionmain/distribution.go), [repository/bastions.go](../../internal/repository/bastions.go), [project/move.go](../../internal/project/move.go), [distribution_replay.go](../../internal/bastionmain/distribution_replay.go) (Q-BAS-521) |
| A user or service account disabled with `revokeTokens`, or deleted | one `token.revoked` `{tokenId, reason}` per token, besides the principal's own entry | the token handler, as for every revocation | `principal.RevokeAllTokensTx` and `RecordTokensRevoked` in [token_events.go](../../internal/auth/principal/token_events.go) (Q-AUTH-198) |
| A repository disabled or deleted | `repository.disabled`, `repository.deleted` (both phases): `{repositoryId, key}` | disable the repository (`replayRepositoryDisabled`, the `disableRepository` step that `repository.moved` uses too) | [repository/service.go](../../internal/repository/service.go) (`recordDisabled`, `recordAndNotify`), [project/journal_replay.go](../../internal/project/journal_replay.go) (Q-AUTHZ-238, Q-AUTHZ-239) |
| A repository's patterns, `autoClaim`, members, pin rules, `vulnerabilities` member, upstream keys or a setting of its upstream or uploads narrowed | `repository.narrowed`, beside `repository.updated`, only when the update narrows: `{repositoryId, key}` and the parts that narrowed (`include`, `excludeAdded`, `autoClaim`, `membersRemoved`, `pinsAdded`, `pinMembersRemoved`, `vulnerabilities`, `upstreamKeysRemoved`, `settingsTightened`) | the parts in order (R-REPO-061 steps 1 to 9); a part that could widen, and a setting that came back looser, disables the repository (`replayer.suspend`); the rescan is a job row written by `jobs.EnqueueTx` | [repository/narrowed.go](../../internal/repository/narrowed.go), [repository/journal_replay.go](../../internal/repository/journal_replay.go) (Q-REPO-245 to Q-REPO-249, Q-REPO-61150, Q-REPO-61180, Q-HA-180) |
| A repository's claims changed, the auto claim of a first publish included | `repository.claims_changed`, on every change: `{repositoryId, key, source, added}` with the claims created or widened to `global` (empty for a removal), and `reserved` and `ownersRemoved` for the reservations. A large change has several events, each with an entry that is applied alone, in any order; they are no parts of a group (`PartOf`), because each only narrows and one lost must not keep the others back (Q-REPO-5220) | create or widen each claim; an overlapping manual claim disables its repository (`claimReplay`) | [repository/claims_record.go](../../internal/repository/claims_record.go) (`recordClaims`, `cutClaims`), [repository/claims.go](../../internal/repository/claims.go) (`diffClaims`), [repository/routing.go](../../internal/repository/routing.go) (`AutoClaim`), [repository/journal_replay.go](../../internal/repository/journal_replay.go) (Q-REPO-250) |
| A user's pending identity link removed | `user.updated`, on every update: `{principalId, name, pendingLinksRemoved}` | delete the pending links of those providers, never a linked identity (`replayUserUpdated`) | [principal/manager.go](../../internal/auth/principal/manager.go), [principal/journal_replay.go](../../internal/auth/principal/journal_replay.go) (Q-AUTH-205) |
| A group renamed | `group.updated` gains `renamedFrom`, the name before | the group keeps its restored name, is detached from group synchronization (`sync_detached`) and loses its `oidc:` memberships (`replayRenameDetach`) | [principal/groups.go](../../internal/auth/principal/groups.go), [principal/journal_replay.go](../../internal/auth/principal/journal_replay.go) (Q-AUTH-206) |
| A user disabled, or marked external | `user.disabled` for the reasons `admin` and `scim`, and `user.external_changed` that set the flag, gain `origin` and `identities` (`[{providerId, issuer, subject}]`) | disable or mark the user; create it disabled with the reason `admin` when the restored database lacks it, never under `journal.Env.LocalAdministrator` (`createDisabledUser`) | [principal/manager.go](../../internal/auth/principal/manager.go), [principal/journal_younger.go](../../internal/auth/principal/journal_younger.go) (Q-AUTH-72710) |
| A person made external by a group | `group.members.changed` gains `externalAdded` (source to user IDs), `user.groups.synced` `externalAdded` (`[{group, groupId, source}]`), `group.external_changed` that turned the switch on `members` (source to user IDs, at most 20,000) | the person's own `external` flag, unless the restored database holds that membership in a marked group (`markJoined`) | [principal/groups.go](../../internal/auth/principal/groups.go), [principal/provisioner.go](../../internal/auth/principal/provisioner.go), [principal/journal_external.go](../../internal/auth/principal/journal_external.go) (Q-AUTH-27980) |
| The default visibility level lowered, a level restricted | `settings.visibility.changed`, only when it narrows: `{defaultLowered, levelsRestricted}` | the lower default, the levels added to the restricted ones (`narrowing.apply`) | [visibility/journal_replay.go](../../internal/visibility/journal_replay.go) (Q-AUTHZ-9160) |
| A token lifetime maximum lowered | `settings.auth.changed` gains the two maxima before and after | each maximum takes the smaller value (`null` and a longer value change nothing; a value under 60 s is malformed); a stored default above it is lowered to it | [token/settings.go](../../internal/auth/token/settings.go), [token/journal_replay.go](../../internal/auth/token/journal_replay.go) (Q-AUTH-207) |
| A group's auto-join flag cleared | `group.updated`, on every update: `{principalId, name, autoJoin: {before, after}}` | the update rule with `autoJoinOrder`: clear, never set | [groups.go](../../internal/auth/principal/groups.go), [principal/journal_replay.go](../../internal/auth/principal/journal_replay.go) (Q-AUTH-198) |

- **Cost.** A revoke-all writes its events through `audit.RecordAllTx`: one `InsertAuditEvents` and one `InsertRevocationOutbox` per 500
  events. `TestR_AUTH_016_ADisableCostsTheSameStatementsForOneTokenAndForThousands` counts 14 statements for a disable with one token
  and 18 for one with 1,200.
- **Every journaled event has a handler.** `TestR_HA_054_EveryJournaledEventHasAReplayHandler` in [cmd/quader](../../cmd/quader/journal_handlers_test.go)
  walks the audit registry in the binary that replays; an event that is flagged and has no handler fails it, unless `handlerPending`
  lists it with its gap (today none).
- **The Bastion feed.** Every new journaled event is classified in [feed.go](../../internal/bastionmain/feed.go): `repository.disabled`
  and `repository.deleted` drop every answer (`grants`), `repository.narrowed` and a `repository.claims_changed` that added members
  claims yield `content`, an added `global` claim `grants` (Q-BAS-146), the registration events, `group.updated` and `user.updated` yield none.
- **Tests.** Unit: `TestR_OPS_015_RecordAllTxBatchesWhereTheRecorderCan`, `TestR_OPS_015_RecordAllTxChecksEveryEventBeforeItWrites`,
  `TestR_AUTH_019_AutoJoinOrder`, `TestR_AUTH_019_TheUpdateRuleClearsAndNeverSetsTheFlag`, `TestR_AUTH_041_GroupUpdatedEntriesAreReadStrictly`,
  `TestR_BAS_004_ARegistrationEntryWithoutAnIDIsSkipped`, `TestR_AUTH_029_TheEventOfARevokedToken`,
  `TestR_AUTHZ_031_RepositoryEntriesAreReadStrictly`. Integration, through the services the API uses, the shipper and the replayer into
  a copy of the database made at *t* ([journal_producers_test.go](../../test/integration/backup/journal_producers_test.go)):
  `TestR_AUTH_016_TokensADisableRevokedStayRevokedAfterARestore` (enabling the restored principals again brings no token back),
  `TestR_BAS_004_ADisabledOrDeletedRegistrationStaysDisabledAfterARestore`, `TestR_AUTHZ_031_ADisabledOrDeletedRepositoryStaysDisabledAfterARestore`,
  `TestR_AUTH_019_AClearedAutoJoinStaysClearedAfterARestore`.


## Exposure and CI in the journal (package E)

| File | Responsibility |
|---|---|
| [authz/journal_replay_exposure.go](../../internal/authz/journal_replay_exposure.go) | the handler of `endpoint.exposure.updated` and `.deleted` (R-EP-020): the rule found by endpoint and name and acted on only with the entry's rule ID and repository ID (Q-EP-77), `exposureNarrower` (rules 1 to 4, package patterns folded with the format's name rule, no range or glob containment, Q-EP-79), the strict reading of a journaled state and the API's validation of an after-state (Q-EP-78), the writes through the rule's row and the change area `authz`; `JournalReplaySubject`, the caller of a replayed write that goes through a service |
| [ci/journal_replay.go](../../internal/ci/journal_replay.go) | the handlers of `ci.issuer.*` and `ci.mapping.*` updates, disables and deletions (R-CI-020): `issuerNarrower` and `mappingNarrower` over the records the producers write (`readStrict`), a deleted issuer or mapping disabled through the services' own transaction helpers (`writeUpdate`, `revokeTokens`, `setStatus`, `bump`, `applyBindings`), and `fallThrough` (Q-CI-11): every later enabled mapping of the tier suspended, each returned as a further result |
| [ci/restored.go](../../internal/ci/restored.go) | `predatesRestore`, the restore cut-off of R-CI-018, and the note of R-CI-029's restore column |
| [vuln/triage/journal_replay.go](../../internal/vuln/triage/journal_replay.go) | the handler of the download blocks (`vulnerability.finding.status_changed` and `.reopened` with `block: set`, R-VULN-013, R-VULN-026): the entry is `vuln.BlockEntry` ([block_entry.go](../../internal/vuln/block_entry.go)), which a triage and every block the evaluation sets write (`setsBlock`, `cause` in [evaluate/blocks.go](../../internal/vuln/evaluate/blocks.go), Q-VULN-130); the finding is found by ID when it has the entry's repository, ecosystem, package and version, then by the table's unique key, and is created when the restored repository can hold it; the block is set again in the shape both download gates read (linked to the stored version, or resolved with `version_removed` while blocked, which the miss and a commit count until the ecosystem has synced since the restore, Q-VULN-131, Q-VULN-132); a lift after the restore point is not journaled (Q-VULN-114); the statements of [journal_vuln.sql](../../internal/meta/postgres/queries/journal_vuln.sql) and the finding's history row |
| [journal/replay.go](../../internal/journal/replay.go) | `Result.Also` and `Result.Flat`: an entry's further results; `Summary.Add` counts each, the replayer prints each on a line of its own |

- **What a replayed write does.** The handlers write the object with the statements the API uses, under the lock it takes, and notify
  the change areas through `journal.Env` (`Env.Notify`; a restore without a change log passes no notifier and nothing is notified). They
  write no audit event (Q-AUTHZ-232); the CI services' helpers run with `audit.Nop`, so neither a disable nor its token revocation
  records `ci.*` or `ci.token.revoked`, and nothing re-enters the journal.
- **Validation before comparison.** The CI handlers merge a journaled after-state into the restored object and run the API's
  validation of a save on it (`validIssuer`, `validMapping`, with the `ci.token` ceiling left open); a record the API would refuse
  makes the update rule suspend (Q-CI-68). A lifetime bound of 0 or less reads as unbounded, as the writer stores it, and migration
  `ci_bounds` refuses a negative skew and a bound of zero in the schema (Q-CI-69).
- **The format catalog.** The exposure handler reads the name rule and the range syntax of a rule's format from `catalog.Default()`. The
  binary that replays must register the formats (`internal/formats/all`, which the `quader` binary links); without them every update of
  an exposure rule is suspended, never applied.
- **Tests.** Unit: `TestR_EP_020_TheComparator`, `TestR_EP_020_JournaledStatesAreReadStrictly`, `TestR_CI_020_TheIssuerComparator`,
  `TestR_CI_020_TheMappingComparator`, `TestR_CI_020_TheComparatorOfWhatAProvisioningChoiceAdministers`,
  `TestR_CI_020_TheComparatorsReadEveryMemberOfTheJournaledRecords` (a new member of a journaled CI record fails it until the comparator
  reads it or its list of ignored members and R-CI-020 name it), `TestR_CI_020_JournaledRecordsAreReadStrictly`, `TestR_CI_020_ADisabledMappingSuspendsTheLaterMappingsOfItsTier`,
  `TestR_CI_018_TheRestoreCutOff`, `TestR_CI_029_CIStateAcrossARestore`, and the printing of further results in
  `internal/journal` and `internal/journal/replay`. Integration ([journal_exposure_replay_test.go](../../test/integration/backup/journal_exposure_replay_test.go),
  [journal_ci_replay_test.go](../../test/integration/backup/journal_ci_replay_test.go)): a source database changed after *t* through the
  services the API uses, its outbox shipped by the journal's shipper, and the replayer applying the entries to a copy of the database made
  at *t* with `CREATE DATABASE … TEMPLATE` ([journal_ci_twin_test.go](../../test/integration/backup/journal_ci_twin_test.go)); a second
  replay, hand-written signed entries that say something wrong and a replay without a notifier. The restore-level runs (an `npm view` on every replica, a merge
  request pipeline exchanging against the restored installation) are the end-to-end suite's.

## The platform layer and the point-in-time drill

The platform layer of R-HA-023 (WAL archive and base backups through the Barman Cloud plugin) is part of the dev stack behind `QUADER_PITR=1`, and the
point-in-time restore of R-HA-025 is drilled by the set `backup-pitr`. Nothing of it is code of the product except the commands the drill calls
(`quader admin post-restore`, [internal/backup/postrestore](../../internal/backup/postrestore); `quader admin storage restore-versions`,
[internal/blob/restoreversions](../../internal/blob/restoreversions); `quader admin maintenance pause-deletions` and `resume-deletions`,
[internal/maintenance](../../internal/maintenance)) and the chart's post-restore Job; the dev stack side is
[deploy/dev/pitr.sh](../../deploy/dev/pitr.sh), [pitr.yaml](../../deploy/dev/pitr.yaml) and [pitr-restore.yaml](../../deploy/dev/pitr-restore.yaml). What the drill does, its stages
and what it leaves out: [e2e.md](e2e.md#the-point-in-time-restore-drill). `restore-versions` removes only the delete markers younger than *t* from the keys of the copies that `quader admin storage verify` finds without an
object, each on its connection ([Q-HA-270](../spec/ha-and-helm.md#q-ha-270--restore-versions-removes-the-delete-markers-younger-than-t-from-the-keys-of-referenced-blobs-without-an-object-and-nothing-else));
its tests are `internal/blob/restoreversions` (a versioned fake store) and [test/integration/restoreversions](../../test/integration/restoreversions) (the binary against the
versioned bucket of the integration stack).

## The create pipeline

`quader backup create` is [internal/backup/create](../../internal/backup/create), written against the ports of `internal/backup` and
`target.Store`; [cmd/quader/backup_create.go](../../cmd/quader/backup_create.go) joins PostgreSQL, the blob store and the S3 target and
opens the connections when the run starts, with the run's context (a SIGTERM ends it).

| File | Responsibility |
|---|---|
| [create.go](../../internal/backup/create/create.go) | `Deps`, `New`, `Create`: facts, grants, the run row, `finish` (completed, warnings, failed, interrupted; audit events, `system.backup.completed` with the outcome `warning` for a run that ended `completed_with_warnings`, which `backup_record_event()` accepts for that event alone; its `snapshotAt` and `manifestSha256` become the journal's record of the backup, R-BAK-014; hold and pins released by `Finish`) |
| [run.go](../../internal/backup/create/run.go) | the phase machine, the snapshot phase with the `all` hold in the `onLocked` callback, cleanup of open uploads and the snapshot |
| [preflight.go](../../internal/backup/create/preflight.go) | the probe and the encryption check (R-BAK-026), the marker, adoption, the listing that finds the previous backup (the newest one that is not refused, R-BAK-034) |
| [diff.go](../../internal/backup/create/diff.go) | the merge of the referenced set with the previous list: the provisional blob list (`blobs.pending.zst`, `+` for each digest the copy decides), pins in batches, a re-pooled pin with the pool object it inherits (R-BAK-032, Q-BAK-80, Q-BAK-81), the reservoir of the spot check, hold `all` to `pinned` |
| [export.go](../../internal/backup/create/export.go) | table export with `database.parallel` workers into zstd and a multipart upload, sequences, release of the lock, close of the snapshot |
| [copy.go](../../internal/backup/create/copy.go) | the blob copy: pages through the pins and reads the present copies of each page once (`BlobSource.Copies`, Q-BAK-70), takes one copy per blob in the order of R-BAK-030 (`order`: on the target's endpoint first, verified first there, a draining connection's last) and the next on a missing object, another size, another digest or a connection that does not answer (`failureReason`), server-side (refused per connection, `serverOff`) or streaming with the digest check, damage versus lost hold, a blob only an unanswering connection could give ends the run with exit 75 (Q-BAK-71), `sourceFailures` per connection; an encrypted copy taken as stored by its record (R-BAK-031); the pool object of each confirmed pin recorded in `backup_blob_pin.pool` in batches (`record`) |
| [repair.go](../../internal/backup/create/repair.go) | the pool objects marked damaged (R-BAK-032 item 8, Q-BAK-84): `poolDamage` reads `verify`'s marks and the copies found corrupt since the previous snapshot, `damageOf` decides an inherited line, `repairOne` copies the blob again (the write the damaged object came from last) or lists it damaged or keeps it, with the run's warning; `clearMarks` after the manifest |
| [finalize.go](../../internal/backup/create/finalize.go) | the final blob list from the provisional one and the pins at the end of the phase `copying`, then hold `none` (`finalList`); the fences, the spot check, the signature and the manifest with `storageKeys`, the pruning stage |
| [util.go](../../internal/backup/create/util.go) | error classification (R-BAK-013), the rate limiter, a small error group |

The database side: [backup_snapshot.go](../../internal/meta/postgres/backup_snapshot.go) (pgx: the backup role's pool, the shared migration
lock, `LOCK TABLE`, the snapshot, the export connections, `COPY`, the referenced-blob stream) and the adapters in
`internal/backup` (`pgsnapshot.go`, `pgfacts.go` with `PresentCopies`, `blobsource.go` with `StoreSource` over one
`SourceConnection` per connection: its client behind a guard, with the read credential of `backup.source.connections` or its own,
built by `backupSources` in [backup_create.go](../../cmd/quader/backup_create.go)) that give it the shapes and exit codes of the ports
([Q-BAK-23](../spec/backup-and-restore.md#q-bak-23--the-database-half-of-the-snapshot-is-pgx-code-in-internalmetapostgres-its-session-settings-are-startup-parameters-and-the-backup-role-holds-one-pooled-connection)).
Its queries are [backup_snapshot.sql](../../internal/meta/postgres/queries/backup_snapshot.sql). The collector's side of the hold is in
[blob/gc.go](../../internal/blob/gc.go) (`claim`, `globalHold`).

A retry pod after a `kill -9` meets the dead run's young heartbeat. `backup_run.job_name` (from `QUADER_JOB_NAME`, which the chart sets
from the pod's `job-name` label on the backup Job) tells `AcquireSlot` that the active run belongs to the same Job, whose pod is gone,
so it waits for the lease instead of answering exit 3; a run of another Job or without a Job name still gets exit 3 at once
([Q-BAK-44](../spec/backup-and-restore.md#q-bak-44--a-retry-pod-of-the-same-job-takes-over-a-dead-run-at-once-any-other-pod-meets-the-heartbeat-rule)).

The diff does three more things: a referenced blob whose row is not `ok` is listed and recorded as damaged with its status but
never pinned, the previous blob list is hashed and counted while it streams and compared with its manifest before the hold turns
`pinned`, and a server-side copy carries `ObjectRef.Progress` so that a long copy inside the store ticks the run
([Q-BAK-54](../spec/backup-and-restore.md#q-bak-54--a-blob-whose-row-is-not-ok-is-listed-as-damaged-and-not-copied-and-the-previous-blob-list-is-verified-while-it-streams),
[Q-BAK-55](../spec/backup-and-restore.md#q-bak-55--shutdown-and-exit-codes-of-the-create-run-aborts-have-a-deadline-a-stall-decides-its-exit-code-a-throttled-wait-is-progress)).

The order that matters, with `Deps.Fault` points for tests between the steps: shared migration lock, hold `all` committed
(`hold-all`), table locks and snapshot (`snapshot`), pins inserted and committed (`pins-committed`), hold `pinned`
(`hold-pinned`), copy, every pin decided with its pool object recorded (`copied`), the final blob list written and hold `none`, which ends the pins'
hold (their rows go with the run), fence (`finalizing`), manifest. A pause at a point is how the
integration tests hold a run between two steps of R-BAK-007.

Tests: `go test -race ./internal/backup/...` (fakes: an in-memory run store with the fencing, a fake snapshotter, `targettest.Mem`);
the integration files `test/integration/backup/create_*_test.go` run the pipeline and the real binary against PostgreSQL and the S3
store: the hold criteria and the property test over random interleavings (`create_hold_test.go`), the snapshot criteria
(`create_run_test.go`), the copy criteria (`create_copy_test.go`), exit codes, `kill -9` and a second Job (`create_process_test.go`),
SIGTERM and the backup role (`create_signal_test.go`), and a restore of a backup the pipeline wrote (`create_roundtrip_test.go`).
The stack's SeaweedFS rejects SSE-S3, so they run with `backup.target.sse.mode: none`. Nothing in the stack is a standby: the refusal
of a standby is covered by the error mapping unit tests only. The kind drain and crash criteria are the end-to-end suite's.
