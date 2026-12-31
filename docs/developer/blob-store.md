# Blob store

Content-addressed storage on one to eight S3-compatible object-store connections: [internal/blob](../../internal/blob/) (everything that
does not depend on an S3 client), [internal/blob/s3](../../internal/blob/s3/) (the AWS SDK adapter, the only package that imports
the SDK), [internal/blob/blobtest](../../internal/blob/blobtest/) (an in-memory store with fault injection for tests).
Requirements: R-STOR-001 to R-STOR-006, R-STOR-013, R-STOR-024 to R-STOR-028, R-STOR-030 to R-STOR-035, R-STOR-046, R-STOR-050 to
R-STOR-058, R-STOR-060 to R-STOR-062.
The row is the authority on whether a blob exists; a row per copy (`blob_copies`) says on which connection its object lies, under which
name and size, and what is known about it; the object is the content. Nothing in this tree uses Valkey or a
session-level advisory lock (R-STOR-046, enforced by [internal/archtest](../../internal/archtest/)). The first caller of `Ingest`,
`Commit` and `Open` is the files transfer ([files.md](files.md)): its link function is the item insert or replace, and a download opens
the verifying reader or a range.

## Files

| File | Responsibility |
|---|---|
| [key.go](../../internal/blob/key.go) | `Digest`, `Key(prefix, digest)`, `ParseKey`, `Digests` (the four digests and the size) |
| [objects.go](../../internal/blob/object/objects.go) | `object.Store` interface (with `Metadata` on `Put`, `CreateMultipart`, `Copy`, `Head`, `Get`; `Presign` with `PresignOptions`, answering a `Link` with its expiry), `LinkLife` (a link's life bounded by its credential, R-STOR-072), `BucketCopier` (a copy from another bucket of one endpoint), `StoreError` and its kinds, `ErrNotFound`, `ErrCircuitOpen`, `ErrCredentialExpiring` |
| [connections.go](../../internal/blob/connections.go) | `Connection` (one element: its client, prefix, naming function `ObjectKey` and `Name` (a keyed name on an encrypted connection with keyed names), `Drain`, `Encrypted`, `KeyedNames`, `Capabilities`, `Verifies`, guarded `Presign`, `HTTPClient`, `LinkCheck` with its two parts), `Connections` (the ordered set: `List`, `Get`, `First`, `Targets`, `Writable`, `Without`, the read order); the reader `Read` and `ReadBlob` is in [sealedread.go](../../internal/blob/sealedread.go), the encrypted connection's writer and client in [sealedwrite.go](../../internal/blob/sealedwrite.go) and [sealedonly.go](../../internal/blob/sealedonly.go) ([stored-content-encryption.md](stored-content-encryption.md#package-3-encrypted-connections-as-built)) |
| [copies.go](../../internal/blob/copies.go) | `Copy`, the copy and content states, `DeriveContentStatus`, `Store.Copies`, `ParseCopies` (the copies of an item lookup), `Store.Servable` and `Connections.ServableOf` (the same over copies read already, which the signed links choose from without a statement), the marks of a copy (`markCopy` with its `Damage{Source, Reason}`, `copyBack`), `DamageReason`, the daily stamp, the copy and queue rows of a commit (`recordWrites`) |
| [failurecode.go](../../internal/blob/failurecode.go) | `FailureCode`: the short code of a store's failure (`timeout`, `http_5xx`, `throttled`, `credential_rejected`, …) that the history stores instead of the store's text (Q-STOR-517) |
| [history/recorder.go](../../internal/blob/history/recorder.go), [history/pg.go](../../internal/blob/history/pg.go), [history/task.go](../../internal/blob/history/task.go) | The history of the stored content ([below](#the-history-of-the-stored-content-r-stor-108-to-r-stor-110)): the replica's `Recorder` (counts, intervals, the flush), its `PG` store, and `RunTask` of the task `storage-history` |
| [record.go](../../internal/blob/record.go) | `Store.RecordConnections` (first sight, fixed properties, retired ids, the bind of the migration's row), `RecordCapabilities`, `HoldsCopies`, `ForgetConnection`, `Refusal` |
| [startcheck.go](../../internal/blob/startcheck.go) | `CheckConnection` (the start check of one connection with the marker and the capabilities), `AwaitConnections` (the first readiness of R-STOR-060), `MarkerKey`, `Marker.Displaces`, `WriteMarker`, `ClaimMarker` (a restore's claim, Q-BAK-133) |
| [fence.go](../../internal/blob/fence.go) | `Fence` (the guards refuse every write and every delete outside `_probe/` once it is set, Q-BAK-137), `MarkerWatch` (the component `marker-watch`: reads the markers each minute, sets the fence, writes the sign of life `_probe/predecessor-<incarnation>`, the readiness check `objectStoreMarker`), `Predecessors` (the signs a resume reads, Q-BAK-134, Q-BAK-135) |
| [spool.go](../../internal/blob/spool.go) | `Spool`: admission, the budget, spool files, the single hashing pass (its file written through `syncwrite.Writer`, flushed every 32 MiB, Q-STOR-486), cleanup |
| [store.go](../../internal/blob/store.go), [commit.go](../../internal/blob/commit.go) | `Store`, `Ingest`, `Bound` (a body parsed as it arrives, held to `Ingest`'s maximum, ADR-629), `Commit` (the commit protocol), `Lookup` |
| [spool_held.go](../../internal/blob/spool_held.go) | what the spool holds by kind (`upload`, `fetch`, `window`, `other`), its export, and the warning of a full budget with the caller that holds most |
| [arrival.go](../../internal/blob/arrival.go) | `Arrival`: a body of announced length read while the spool receives it; `Retain` and `Release` count it on the reader's share |
| [window.go](../../internal/blob/window.go) | `Window`: the newest bytes of a staged fill in a ring of the spool, read while it arrives (R-STOR-118); `ErrPassed` for what the ring replaced and for a caller it let go, `ErrEnded` once the body is stored elsewhere |
| [window_lead.go](../../internal/blob/window_lead.go) | `Leader`: the one reader the writer of a led window waits for (`Spool.LedWindow`) |
| [transfer.go](../../internal/blob/transfer.go) | single `PutObject` or multipart from the spool file, part sizing, abort; `preparePart`, the checksum pass of a part that also hashes the plaintext, compared with the upload before the last part is sent |
| [staged.go](../../internal/blob/staged.go), [spool_segment.go](../../internal/blob/spool_segment.go) | the staging area of the upload sessions: `SessionKey`, `Staged` (a blob that is in the bucket already, committed by a server-side copy), `Spool.IngestSegment` (one part of a request, behind the recorded tail, through the session's hash functions) |
| [gc_uploads.go](../../internal/blob/gc_uploads.go) | the session step of a collection run: expiry, `RemoveSession`, the cleaning of each session on its own connection (R-STOR-054) |
| [sweep.go](../../internal/blob/sweep.go) | the orphan sweep (R-STOR-026): `Collector.Sweep`, `SweepOptions`, `SweepResult`, `SweepCursor`, `SweepJobArgs` and its `Validate`, the walk, the adoption, the mark, the claim of an orphan, the staging step |
| [download.go](../../internal/blob/download.go) | `Store.Open` over the copies and the verifying reader (hold-back, the copy's stored size), the mark of a copy a connection does not have (`copyGone`) and the recheck of a missing blob (`RecheckMissing`) |
| [guard.go](../../internal/blob/guard.go) | `Guard`: circuit breaker and request metrics with the label `connection` around any `object.Store`, one per connection; `Circuit`, the guarded `Presign` and `CopyFrom`; `WithGuardFence` (a refused delete answers as an open circuit) |
| [gc.go](../../internal/blob/gc.go), [gcjob.go](../../internal/blob/gcjob.go) | `Collector` (per-blob protocol, step (4) per copy with the release, hand-over, pause, hold, fault hook) and the job adapters `RunJob` and `RunSweepJob` |
| [usagefold.go](../../internal/blob/usagefold.go) | `UsageFolder`: the fold loop of the usage counters (R-STOR-003) and its `Fold` iteration |
| [conformance.go](../../internal/blob/conformance.go) | startup check, conformance checks (with the capability checks), `AwaitStartupCheck` |
| [linkcheck.go](../../internal/blob/linkcheck.go) | `CheckLink`, the link check of a connection (R-STOR-074): a probe below `_probe/`, a link to it with the three overrides fetched with the store's own HTTP client; `LinkCheck` records the link working apart from the overrides honoured (Q-STOR-346) |
| [sql.go](../../internal/blob/sql.go), [tables.go](../../internal/blob/tables.go), [metrics.go](../../internal/blob/metrics.go), [errors.go](../../internal/blob/errors.go) | the `DB` interface, the `Rows` seam (`WithRows`) and its sqlc implementation, export-class registration, metric families, `errs` mapping |
| [restoreversions/restoreversions.go](../../internal/blob/restoreversions/restoreversions.go), [s3/versions.go](../../internal/blob/s3/versions.go) | `quader admin storage restore-versions` (R-HA-025 step 5, [backup.md](backup.md#the-platform-layer-and-the-point-in-time-drill)): runs `verify` over the connections (`Conn`, or the one `Options.Connection` names), lists the versions of each missing copy's key on its connection (`Client.ListVersions`), removes the delete markers younger than *t* (`Client.DeleteVersion`); never an object version; `Report.Lost` decides the exit |
| [verify/verify.go](../../internal/blob/verify/verify.go), [verify/pg.go](../../internal/blob/verify/pg.go) | `quader admin storage verify` ([below](#storage-verify-r-stor-058-q-stor-200)): `Run` over a `Source` (the pages of live blobs with their copy rows, and the items) and the connections (`Conn`: an id and an `Objects` with `Head`), `PGSource` (`VerifyCopyPage`) |
| [scrub/scrub.go](../../internal/blob/scrub/scrub.go), [scrub/read.go](../../internal/blob/scrub/read.go), [scrub/repair.go](../../internal/blob/scrub/repair.go), [scrub/recheck.go](../../internal/blob/scrub/recheck.go) | The scrub ([below](#the-scrub-r-stor-027)): `Scrubber.Run` (one reader per connection), `readWhole` and the throttle, the repair from another connection, the recheck of one blob |
| [scrub/ledger.go](../../internal/blob/scrub/ledger.go), [scrub/damaged.go](../../internal/blob/scrub/damaged.go), [scrub/metrics.go](../../internal/blob/scrub/metrics.go), [scrub/job.go](../../internal/blob/scrub/job.go) | The scrub's `Ledger` and `PGLedger` (the due copies, the copies marked missing whose look is due, the stamps, the marks through `Store.MarkCopyDamaged`, the record of a whole copy), `ListDamaged` (the API's list), the counters and `OverdueGauge`, `Args` and `RunJob` |
| [s3/client.go](../../internal/blob/s3/client.go), [s3/copy.go](../../internal/blob/s3/copy.go) | `s3.Client` (the `object.Store` and the `BucketCopier`: `Location`, `CopyFrom`), `NewFromFactory` |
| [reconcile/](../../internal/blob/reconcile/), [reconcile_seams.go](../../internal/blob/reconcile_seams.go) | the reconciliation between the connections ([below](#the-reconciliation-r-stor-056)); the seams it needs of the store: `Store.MarkCopyDamaged` and `Store.SetGapSignal` |
| [summary/summary.go](../../internal/blob/summary/summary.go), [summary/job.go](../../internal/blob/summary/job.go), [summary/gauges.go](../../internal/blob/summary/gauges.go) | The storage summary ([below](#the-storage-summary-and-the-connections-list-r-stor-028-r-stor-061)): `Compute` (the statements in one read-only transaction), `Assemble` (the figures from the rows), `Save`, `Latest`, `RunJob`, the gauges of the snapshot |
| [summary/connections.go](../../internal/blob/summary/connections.go) | The connections' list of the API: `Rows` (the rows, the registry's live replicas, the queue, the storage keys), `Row.State` (R-STOR-051), `Views` (joined with the answering replica's connections and the latest summary), `LocalOf` |
| [offline/](../../internal/blob/offline/doc.go) | `quader admin storage offline` (R-STOR-089): the export's keys opened with the files of the key ring (`LoadKeys`), a bucket through a connection element or a directory of a pull (`OpenElement`, `Bucket`, `Dir`), `List`, `Verify`, `Locate`, `Get` and `Pull`; the second reader of the stored format, without the copy rows ([stored-content-encryption.md](stored-content-encryption.md#package-6-the-offline-tool-the-chart-the-api-and-the-documentation-as-built)) |
| [blobtest/endpoint.go](../../internal/blob/blobtest/endpoint.go) | `blobtest.NewEndpoint`: in-memory stores of the buckets of one endpoint, which copy from each other (`CopyFrom`) |
| [blobtest/presign.go](../../internal/blob/blobtest/presign.go) | the in-memory store's signed links and its `RoundTrip`, which answers them as a store does; `IgnoreOverride` (a store that ignores an override), `SetCredentialExpiry` (a temporary credential), `HTTPClient` |
| [s3/credentials.go](../../internal/blob/s3/credentials.go) | credential sources of R-STOR-031, SDK configuration |
| [s3/signer.go](../../internal/blob/s3/signer.go) | the signer of the S3 clients and of the role assumption: a new SDK signer when the secret key changes, because the SDK's keeps the derived key per access key ID and day |
| [s3/errors.go](../../internal/blob/s3/errors.go), [s3/idle.go](../../internal/blob/s3/idle.go) | SDK error classification; stall detection |

## Key layout and digests (R-STOR-001, R-STOR-002)

`blob.Key("quader", d)` is `quader/sha256/<h0h1>/<h2h3>/<hex>`; with an empty prefix the key starts at `sha256/`. The
function takes a 32-byte digest and nothing else, so no repository, path or user input reaches a key. `ParseKey` is its
inverse and refuses every key that does not follow the layout exactly (the orphan sweep reports those as foreign).

`Spool.Ingest` computes SHA-256, SHA-1, MD5 and SHA-512 and the size in one pass over the body (one `Read` loop fanning
out to four hash states and the spool file). SHA-512 is computed for every upload (Q-STOR-2). SHA-256 is the identity;
SHA-1 and MD5 are stored for client compatibility only.

## Upload pipeline (R-STOR-004)

```text
Store.Ingest(body, IngestOptions) ─▶ *Spooled ─▶ Store.Commit(spooled, link) ─▶ spooled.Close()
```

- Admission happens before the first byte is read. The maximum is `min(IngestOptions.MaxSize, storage.upload.max_size)`, for a
  remote's fill (`IngestOptions.Fill`) `MaxSize` alone, the remote's limit (R-STOR-114):

  | Declared length | Answer | Cause |
  |---|---|---|
  | above the maximum | `413` | `ErrTooLarge` |
  | above the whole budget (`Spool.Admits`, asked by the remote engine before a fill's first byte too) | `413`, final, naming `storage.spool.max_bytes` and the role's chart value (`WithBudgetSetting`) | `*BeyondSpoolError`: `ErrBeyondSpool` and `ErrTooLarge` |
  | within the budget, not its free part, or too little free space on the volume | `503` with `Retry-After` | `ErrSpoolFull` |

  `Store.Bound` holds a body that is parsed as it arrives and never spooled whole (a Hugging Face commit) to the same maximum: the
  declared length is refused first, the read that crosses it fails with the same `413`, and no budget is reserved.
  A body of unknown length reserves budget in 4 MiB steps (just what it needs when a step does not fit) and fails the same way as it
  crosses the maximum or the whole budget, or `503` when the next step cannot be reserved. The remote engine answers `ErrBeyondSpool` as
  502 `upstream_item_too_large` (`beyondSpool` of [fetch.go](../../internal/proxy/fetch.go)).
- The bodies of a caller hold at most its share of the budget, `Spool.Share`: `storage.spool.max_principal_percent` of `max_bytes`,
  raised to `storage.upload.max_size` by `WithUploadFloor` (H-14, Q-STOR-560, Q-STOR-21380). A caller whose other bodies hold nothing is
  admitted for one of any size. Above the share the reservation is `503` with `ErrSpoolShare`, which is also `ErrSpoolFull` (metric
  reason `principal_share`).

  | Body | Key (`IngestOptions.Caller`; empty: the budget alone bounds it) | Share given back |
  |---|---|---|
  | an upload, a session's segment | `authz.Subject.UploaderKey` through `blob.UploaderOf`; anonymous uploads share `anonymous` | `Spooled.Close` |
  | a remote's fill | `proxy.CallerFacts.SpoolKey`, from `spoolKey` of [formathost/remote.go](../../internal/formathost/remote.go): the uploader's key, else the anonymous address prefix; empty for a background request | `Spooled.Close`, also while readers hold the file |
  | a staged fill's part (`Spool.HoldPart`; `KeepPart` refuses nothing, `PartFits` only looks) | `SpoolKey`, on the share alone: its bytes take the budget as a segment of nobody's | `PartHold.Release`, by the fetch |
  | an arriving file | the reader's, given to `Arrival.Retain`, which refuses a reader beyond its share | `Arrival.Release` |
  | a window | the owner's, given to `Spool.Window` with what its fill's `PartHold` counts already, and each reader's, given to `Window.Retain` | `Window.Close`, `Window.Release`, `Window.End`, `Window.leave` for one caller, or `Window.drop` |
  | a report, a `Hold` | empty | — |
- Bodies of known length up to `storage.spool.memory_threshold` stay in memory and use no budget; every other body goes
  to a new file, mode `0600`, named by a random UUID, in `storage.spool.dir`.
- After the body: byte count against `Content-Length` (`400`, `ErrLengthMismatch`), declared digests (`409`,
  `ErrDigestMismatch`, `Expected` carries SHA-256, SHA-512, SHA-1, MD5).
- `NewSpool` deletes only what the spool creates (regular files named by a v4 UUID) at start and refuses to start if
  the directory holds anything else (the error names the entry; `lost+found` of a fresh volume is tolerated), so a
  misconfigured `storage.spool.dir` cannot wipe a data directory. `Spooled.Close` removes the file and returns the
  budget; it is idempotent, and `Ingest` closes its own result on every error path. The caller closes after `Commit`.
- `IngestOptions.Arriving` is called with an `Arrival` before the first byte of a body of announced length (the remote engine's readers,
  R-REPO-026). `ReadAt` waits until its bytes are there, or answers the error the body ended with. Each reader calls `Retain` before it
  reads and `Release` after: the file and the budget go when `Close` and the last `Release` have run. Bytes read this way are unverified;
  what may leave is the caller's to decide.
- `Spool.Window` is the same for a body the spool does not hold whole. The writer waits for no reader: it raises the lowest readable offset
  before it overwrites, and `ReadAt` compares it again after the read, so a reader gets `ErrPassed` and never another offset's bytes. A new
  window takes nothing from another. Its room is given back before its last holder lets go in three cases:

  | Call | When | The readers |
  |---|---|---|
  | `End`, the owner's | the body is stored elsewhere | `ErrEnded` for what the ring still held, else `ErrPassed` |
  | `drop`, from `yield` | a body finds no room on the budget or the volume | `ErrPassed` |
  | `leave`, from `yield` | a body's caller is short of its share, and the window counts on it | that caller's get `ErrPassed` (the mark `gone`, until its last `Release`), the others read on; dropped once it counts on nobody |

  `reserve` tries `take`, and before it refuses it calls `yield`, which takes the oldest windows first, and none when all of them would not
  make the room. `take` asks the caller's share, then the budget, then the volume: a body its caller's share refuses reaches no window of
  anybody else.
- What is reserved is counted by kind (`spoolKind`), under the lock and in one place (`Spool.count`): a body by `IngestOptions.Fill` or
  `SegmentOptions.Fill`, a window, and a `Hold` or an `Adopt` as `other`. The warning above `warn_percent` has the four sums and, for a
  caller that holds half of them or more, its key as `loggedCaller` gives it: a principal's or a token's ID, else only the kind of caller
  (`anonymous`, `certificate`).
- `Spool.LedWindow` is a window whose writer waits for one reader, the returned `Leader`, where it would replace a byte that reader has still
  to take (`Leader.Took` moves its place). `yield` passes it over until `Leader.LetGo` or `Release`, the end of the fetch's context, or the
  window's end. It is therefore made only within `max_principal_percent` of the budget (`Spool.part`): not raised by `WithUploadFloor`, and
  also for a caller that holds nothing.
- The lock order is `flight.mu`, `Window.mu`, `Spool.mu`; `yield` holds none of them when it calls a window.
- The free-space probe is `statfs` (`spool_unix.go`); on a platform without it the `min_free_bytes` check is skipped.

All errors are `*errs.Error` values with the sentinel as cause (`errors.Is(err, blob.ErrSpoolFull)`).

## Commit protocol (R-STOR-005)

`Store.Commit(ctx, spooled, link)` runs the loop of the specification; `link` runs in the transaction that holds the
row's `FOR SHARE` lock and adds the reference (item insert, hooks). `Store.CommitAll(ctx, []*Spooled, link)` is the same loop over several blobs
and one `link` (a request that writes more than one file, [items.md](items.md)): blobs of one content are one blob, the rows are locked and inserted in digest
order (two commits over overlapping sets never wait on each other's insert in opposite orders), a round in which any blob needs a write, a repair or a wait is rolled back and
the next round starts after all of them were served, and a failure queues every digest that was written. `Commit` is `CommitAll` of one. The statements are sqlc queries in
[queries/blob.sql](../../internal/meta/postgres/queries/blob.sql), run on the transaction behind `meta.Tx`
(`postgres.Unwrap` + `q.New`, [sql.go](../../internal/blob/sql.go)); `meta.Tx` itself cannot run SQL. `Store` needs
only `DB.InTx(ctx, func(meta.Tx) error)`, which `*postgres.DB` has. The commit and download paths reach the table
through the small `Rows` interface so that the unit tests can simulate it (`WithRows` in `export_test.go`); the
collector has no such seam.

The row is inserted for an object no row announced only within `min(commit_deadline, delete_settle / 2)` of the end
of the object write. Longer ago, a collector may have deleted the key and dropped a row we never saw, so the
object is written again. `delete_settle` therefore has a minimum of 1 s.

| Row state seen | Action |
|---|---|
| no row, object not written (or written longer than `commit_deadline` ago) | roll back, write the object to the connections, loop |
| no row, object written | `INSERT … ON CONFLICT DO NOTHING`, then a copy row per object written and a queue row per other connection without drain (`recordWrites`); 0 rows means a concurrent winner, roll back and loop |
| `deleting` | roll back, forget the writes, poll until the row is gone (`blob_wait_timeout`, else `503`), loop |
| `live`, `content_status <> 'ok'` | roll back, write the object to the connections, record their copies and let the content state follow (`repair`), loop |
| `live` | run `link`, commit (a deduplication hit when this call wrote nothing; when it wrote within the insert bound, its copy rows too) |

**The object write over the connections** (R-STOR-053, `writeObjects` in [transfer.go](../../internal/blob/transfer.go)): the content goes to
the first `storage.replication.min_copies` writable connections (`Connections.Writable`: no `drain`, the circuit closed on this replica) in
parallel, each with its own payload checksum. A write that fails with a transient error or an open circuit is started on the next writable
connection while the spool holds the bytes; fewer than `min_copies` successful writes are the `503` of R-STOR-036, and what was written is
left without a copy row for the orphan sweep. A copy row is `present`, with `stored_size` the bytes written, and `verified_at` now when the
connection enforces the payload checksum (`Connection.Verifies`, the start check's capability). The upsert of the copy row overwrites a
`missing` or `corrupt` row and leaves a `deleting` one ([Q-STOR-253](../spec/storage.md#q-stor-253--a-commits-write-overwrites-a-missing-or-corrupt-copy-row)).
The content state of a blob follows from its copies (`DeriveContentStatus`); the statements that change a copy lock the blob row `FOR NO
KEY UPDATE` first, so two marks of one blob, and a mark and a commit, never derive from each other's stale view.

SQLSTATE `AS001` from `link` (the guard trigger saw a row that is not live) restarts the loop. After
`storage.upload.commit_attempts` rounds the error is `503` (`ErrCommitAttempts`). A failure after the object write
queues the digest in `blob_gc_queue`, so the incremental collection finds the orphan. `CommitResult` says whether this
call wrote the object, inserted the row, or deduplicated.

## Transfer (R-STOR-006)

Per connection, up to `storage.object_store.multipart.threshold`: one `PutObject`. Above it, Quader's own multipart upload (Q-ARCH-4):
part size is `part_size`, raised so the content fits 10,000 parts (whole MiB, `blob.PartSize`); each part is an
`io.SectionReader` on the spool file; `multipart.concurrency` parts per upload, `multipart.max_concurrent_parts` per
`Store` over all its connections. Any failure or cancellation aborts the upload with a context of its own. After
`CompleteMultipartUpload` the object size is checked with `HeadObject`. The payload checksum is the connection's `payload_checksum`: for a
single request SHA-256 or MD5 of the whole content (known from the hashing pass), for parts the digest of the part (computed by one
extra read of the part from the spool file, in the order of the parts; the same read feeds one SHA-256 of the whole, which must be the
upload's before the last part goes out, else `ErrSpoolChanged`:
[Q-STOR-1380](../spec/storage.md#q-stor-1380--a-write-from-the-spool-is-compared-with-the-upload-before-it-completes)) and `ChecksumAlgorithm: SHA256` on `CreateMultipartUpload`. Stage 1 writes no metadata.

## Object-store client (R-STOR-030 to R-STOR-033)

The configuration is a list `storage.connections` of flat elements and the shared block `storage.object_store`
([storage.go](../../internal/config/storage.go), [storage_connections.go](../../internal/config/storage_connections.go)): the loader
validates what the configuration says (R-STOR-050), `config.ResolveConnections` reads the files of a provisioner's Secret
(`bucket_file`, `region_file`, `endpoint_file`) and checks the location rule again where the clients are built
([Q-STOR-251](../spec/storage.md#q-stor-251--the-files-of-a-connections-location-are-read-when-the-clients-are-built-not-when-the-configuration-is-loaded)),
and `config.ClientConfig(position, element, objectStore)` is the `config.StorageS3` of one connection's client, the type the backup target and the
Bastion's bucket use as well. The backup, the restore, the journal and the platform check reach every connection (package E,
[backup.md](backup.md)); `quader admin storage verify`, `restore-versions` and the post-restore's check build a client for every
connection (`connectionClients` in [admin_storage.go](../../cmd/quader/admin_storage.go)). An error that names a setting of a connection has the form of the validation,
`storage.connections[<n>] (<id>): <key>` (`StorageS3.Names`, filled by `ClientConfig`, and `Connection.Element` in the blob store);
the backup target's errors name `backup.target.<key>` and the Bastion's `bastion.cache.bucket.<key>`.

`s3.NewFromFactory(ctx, config.ClientConfig(i, el, cfg.ObjectStore), outboundFactory)` takes its HTTP client from `internal/outbound` (purpose
`objectstore`) with the connect and response-header timeouts and the proxy of `storage.object_store.http`. Retries are the SDK's
standard retryer (`retry.max_attempts`, `retry.max_backoff`). A transfer in which no byte moves for
`http.idle_transfer_timeout` is cancelled (`idle.go`). Credentials (the connection's `credentials_source`):

| Source | Behavior | Tested |
|---|---|---|
| `static` | key files read again at most once per second; a rotated Secret applies without restart | unit (rotation against a fake endpoint), integration |
| `webIdentity` | `stscreds` web identity provider at `sts_endpoint` | unit against a fake STS; not against a real STS |
| `default` | `config.LoadDefaultConfig` (environment, shared files, IRSA, Pod Identity, instance metadata); `chainSource` logs once per connection of the server which provider answered (the commands and the Bastion's cache bucket pass no logger) | unit (the log line, with a stub provider and the environment); the chain itself not |

`role_arn` with `default` or `static` assumes the role on top; that path is not tested. Errors are classified in
`s3/errors.go`: a missing key is `ErrNotFound`; `AccessDenied`, `NoSuchBucket`, bad credentials are `KindConfig`;
5xx, throttling, no answer and credential retrieval failures are `KindTransient`; other 4xx are `KindOther`. A store that refuses a
write because it is full (`XMinioStorageFull`, `XMinioAdminBucketQuotaExceeded`, `QuotaExceeded`, any 507; `fullCode`) is `KindFull`,
classified before the 403 and 5xx rules: the guard does not count it, names its connection in `StoreError.Connection`, counts
`quader_storage_upload_rejections_total{reason="store_full"}` and logs one `WARN` per minute; `fallsOver` does not move the write, and
`mapStoreErr` answers it with `storeFull`, `507 quota_exceeded` with `scope`, `connection` and `storeCode` (R-STOR-036, Q-STOR-562).

`blob.NewGuard(store, cfg.ObjectStore.CircuitBreaker, blob.WithGuardConnection(id), …)` wraps any `object.Store`, one per connection:
`failure_threshold` consecutive transient failures open the circuit for `open_duration`, then one probe request goes through. Config
errors, 404 and other 4xx are answers, not failures; a cancelled caller is no evidence. One connection's open circuit changes nothing on
another's. Metrics, each with the label `connection`: `quader_storage_s3_requests_total{connection,operation,outcome}`,
`quader_storage_s3_request_duration_seconds`, `quader_storage_s3_bytes_total{connection,direction}`,
`quader_storage_s3_circuit_open{connection}` (0 from the guard's construction); the reads add `quader_storage_copies_damaged_total{connection,status}`
and `quader_storage_reads_fallen_over_total{connection,reason}` (`not_found`, `unavailable`, `size`, `digest`, `record`,
[Q-STOR-254](../spec/storage.md#q-stor-254--the-names-the-start-check-and-the-reads-give-their-findings)). The guard's `Presign` refuses while
the circuit is open (R-STOR-062), and `CopyFrom` passes the breaker. The guard forwards its store's `HTTPClient`, which the link check
fetches with. The composition root builds `blob.NewMetrics(m)` once and passes it to
the spool, the guards and the collector.

Endpoint: a connection's `endpoint` without a scheme is a host and means `https://` (Q-STOR-15). `config.NormalizeEndpoint` does it once at
load (`Config.Finalize`, the source of `storage.connections` becomes `derived`) and again in `s3.New`, so a client built from a hand-made
config agrees. Plaintext is always spelled `http://` with `allow_insecure_endpoint`; the flag never changes a scheme-less host. A link is
signed against `PresignOptions.Address` when the caller gives one (the public address of R-STOR-074, [download-links.md](download-links.md)),
and against the connection's own endpoint otherwise.

TLS: an `https://` endpoint verifies against the factory's trust store (system roots plus
`proxy.outbound.tls.ca_files`), or, with the connection's `ca_file` set, against that bundle only: `NewFromFactory` builds a
trust store of its own (`outbound.Factory.TrustStore` + `outbound.WithRootCAs`), read again like the factory's, so a
rotated CA applies to the next connection without a restart (R-ARCH-035). A `ca_file` that does not load at start is a
configuration error naming the key. `Client.HTTPClient()` is the client the store is reached with; a caller that
fetches a presigned URL itself (the conformance check) uses it, so the fetch trusts the same CA.

The proxy's credential, `storage.object_store.http.proxy_credentials_file` (R-STOR-034), is one line `user:password` that
[proxy_credentials.go](../../internal/blob/s3/proxy_credentials.go) reads again at most once a second (`fileReread`), so a rotated
Secret applies without a restart. `factoryClient` hands it to the outbound layer as `outbound.Proxy.Credential`, which sends it as
`Proxy-Authorization: Basic` to the proxy alone, on the `CONNECT` of an `https` store and on a plain request to an `http` one. A
file without `proxy_url` is refused at construction and in the configuration's validation (Q-STOR-782); an unreadable or malformed
file fails the request, never sends it without the credential.

Gaps against the specification, all visible at construction (nothing is silently ignored):

- `http.max_connections`, `tls_handshake_timeout`, `idle_conn_timeout`: the outbound factory has
  no options for them, so its defaults apply (`proxy_url` and `no_proxy` as host patterns are passed through; CIDR
  patterns in `no_proxy` are not).
- `quader_storage_s3_requests_total` counts calls of the `object.Store` interface, not the SDK's retry attempts.

## Download verification (R-STOR-013, Q-STOR-6)

`Store.Open(ctx, digest, size, OpenOptions)` takes the blob's copies from `OpenOptions.Copies` when the caller read them
(`CopiesRead`), else reads them (`Store.Copies`, one indexed lookup). A download reads them with its item lookup: `GetLiveItem`
(the function `live_item`, [00282_live_item_by_part.sql](../../internal/meta/postgres/migrations/00282_live_item_by_part.sql)) aggregates the copy rows of the item's blob into the JSON column
`blob_copies`, `items.Item` carries them parsed (`blob.ParseCopies`), `items.Store.Open` hands them on, and `items.Store.Usable` drops them
after a recheck that set a copy present, so every route that reads its item with the lookup costs that one statement (R-ARCH-027,
Q-STOR-275). The NuGet view's ranged reader reads them once for all its ranges. `Open` returns a reader of the first copy that
answers (R-STOR-055): the `present` copies on connections this replica configures, in list order, a draining connection's last, a
connection with an open circuit left out. A read that is not verified (a range, `storage.download.verify` off) and `ServableOf` for a link
take the copies with a `VerifiedAt` first (`readOrder`, Q-STOR-15180). A copy is left for the next before the first byte when its connection answers "no such object",
fails transiently or answers with a size other than the copy's `stored_size`; after the first byte a failure aborts the response. With no
copy to take, the read is `ErrNotFound` (no present copy on a configured connection, which `items.Store.Open` answers `503
content_unavailable`), the store's `503` (the copies' connections failed), or `ErrCorrupt` (every copy it tried was damaged, which
`items.Store.Open` answers `500 blob_unreadable`). A full read is
verified unless `storage.download.verify` is false and the caller did not set `OpenOptions.Verify` (the UI's shared asset store sets it,
Q-UI-143): SHA-256 is computed while reading and the last `hold_back` bytes are not released before the body ended and the digest
matched. On a mismatch the reader returns `ErrCorrupt` instead of the held bytes (the HTTP layer aborts the response) and marks that copy
`corrupt`. A file no larger than `hold_back` is read and checked whole by `copyReader` before `Open` returns, so its mismatch falls over
like a size (Q-STOR-232); the checked bytes are served from a buffer of the file's size, within the read's charge. A match stamps the copy's `verified_at` at most once a day (`VerifiedStampInterval`, Q-STOR-233). Only evidence about an object
marks its copy; the blob's content state follows from its copies, so a copy's damage changes the blob only when no other copy is present.
A transport error aborts the read but changes no state. `WithDamageHook` is where the audit event hangs: the composition root binds
`blobDamaged` ([wire_storage_scrub.go](../../internal/app/wire_storage_scrub.go)), which writes the asynchronous `system.storage.blob_damaged`
when a mark (a read, the scrub, its recheck, the reconciliation's source) turns a blob away from `ok` (R-STOR-027). A range is returned as
stored (H-11).

A connection that answers "no such object" (`ErrNotFound`), for a full or a ranged read, marks that copy `missing` and queues its repair
(`copyGone`, `markCopy`, R-HA-024, [Q-STOR-151](../spec/storage.md#q-stor-151--a-read-that-finds-no-object-marks-the-blob-missing-and-looks-once-more-after-the-mark)):
`SetBlobCopyState` changes only a `present` copy, the change is counted (`quader_storage_copies_damaged_total`), and the blob turns
`missing` (counted by `quader_storage_blobs_damaged_total{status="missing"}`, the alert `QuaderBlobMissing`) only when no other copy is
present. Then the object is looked for once more on the same connection (`HeadObject`): a repair that wrote it again between the read and
the mark would otherwise be undone, so a copy whose object is there again with its stored size is `present` again. A read of a blob
without a present copy is `ErrNotFound`; `items.Store.Open` answers it `503 content_unavailable`, and a remote repository fills the item again
([proxy.md](proxy.md#lost-content-r-stor-027-q-repo-202-to-q-repo-204)). The mark is cleared by the commit protocol's repair (the next
commit of the same content writes the object, table above), and it heals by itself
([Q-STOR-153](../spec/storage.md#q-stor-153--a-missing-mark-heals-by-itself-a-read-asks-the-store-again-once-per-blob-and-30-s)):
`Store.RecheckMissing(digest, size)`, which every read of a blob marked `missing` calls through `items.Store.Usable` (`/files/`, the format
host's `Serve`, the remote engine), claims the one look of `MissingRecheckInterval` (30 s) with `ClaimMissingRecheck`, a conditional `UPDATE`
of the row's `checked_at` that moves it only when it is that old, so one read per blob and interval asks whatever the number of replicas.
The claimer sends one `HeadObject` per `missing` copy on a reachable connection of this replica; an object of the copy's stored size sets
that copy `present` and the blob `ok`, and the read serves it; anything else leaves the mark, and the moved `checked_at` starts the
interval again. The statement that turns a blob away from `ok` (`SetBlobContentStatus`) sets `checked_at` too, so the interval starts at the
detection. `blobs.checked_at` keeps this one meaning; the scrub orders copies by their own `verified_at` (R-STOR-052).

What a download holds ([Q-ARCH-241](../spec/architecture.md#q-arch-241--a-download-holds-one-buffer-of-its-own-size-and-the-object-store-sends-no-more-than-one-window-ahead)):

- The verifying reader has one buffer (`verifyBuffer`): `buffer_size`, at least `2 × hold_back` and 4 KiB, at most the object's
  size plus one byte (the byte that would show a longer object). It is taken on the first read from `Buffer`, pools of
  power-of-two classes from 4 KiB to 1 GiB ([buffers.go](../../internal/blob/buffers.go)), and given back by `Close`; a read after
  `Close` fails.
- `fill` moves the withheld tail to the front and reads until the buffer is full or the body ended; everything but the last
  `hold_back` bytes is then cleared. With the minimum of twice the hold-back, a refill clears at least as much as it moves. A body
  longer than the row has nothing more cleared and is read to its end, where the digest check fails.
- It implements `io.WriterTo`, and `edge.ServeItem` uses it, so a verified download needs no copy buffer. Any other body (a range,
  `verify: false`) is copied through a pooled buffer of at most `buffer_size` and its length.
- `blob.DownloadBufferBytes` is the class of the full buffer, the unit of the memory guard's request bytes;
  `blob.DownloadCost(cfg, size)` is what a download of that size holds (its buffer class plus `min(size, receive_window)`), which
  `Store.Open` hands to the request's memory charge through `blob.WithMemory` before it asks the object store
  ([architecture.md](architecture.md#stage-4-and-the-memory-guard), Q-ARCH-328).
- The object-store client's HTTP/2 receive window per stream is `storage.object_store.http.receive_window` (`outbound.WithStreamReceiveWindow`);
  without it Go's transport lets the store send 4 MiB of an object ahead of a slow reader.

## Staged blobs and the upload sessions (R-STOR-011)

The service that holds the sessions is [internal/uploads](../../internal/uploads/) (see [oci.md](oci.md#upload-sessions-r-stor-011)); this package
gives it three things. `object.Store.Copy(src, dst, size, md)` is a server-side copy (`CopyObject` up to 5 GiB, `UploadPartCopy` parts of
1 GiB above, the encryption of every write; `md` nil keeps the source's metadata, carried over by hand on the multipart copy;
[s3/copy.go](../../internal/blob/s3/copy.go)). `blob.Staged(conn, digests, key)` returns a `*Spooled` whose content is the object at `key`
on the connection `conn`: `Commit` and `CommitAll` take it like any spooled body, and the only difference is the protocol's object write
(`putStaged`: the copy to the content address on that connection, then a size check; its copy row is `present` and not verified, so the
scrub reads it first), which a deduplication hit never runs. With `min_copies` above 1 the content object is then streamed through the
spool, hashed against the session's digests, to the next writable connections. If the staging object is gone the commit fails with
`ErrStagingGone`. A staged body has no reader (its `Reader` fails) and no spool budget. `blob.Hashed(digests)` is a body of digests and a
size alone: what the engine verifies and hands a fill hook while a staged fill is not finalized yet (R-STOR-118); it is never committed.

**Sessions on their connection** (R-STOR-054). `uploads.Options.Connections` is the replica's ordered set. `Service.Start` records
`upload_sessions.connection_id` without asking a store: the first writable connection, or the first without drain when none is
writable (`startConnection`, [Q-STOR-264](../spec/storage.md#q-stor-264--a-session-starts-on-the-first-writable-connection-without-asking-the-store-and-moves-at-its-first-write-while-it-has-written-nothing)).
Every request reads the connection from the row: `Service.connection` answers `503` with the circuit's `Retry-After` while that
connection is not configured on the replica or its circuit is open, and the session stays as it is; `Service.writable`, called under the
writing request's claim, moves a session that has written nothing (`received = 0`, no upload id, no tail) to the first writable
connection first (`UploadMoveSession`, conditional on the writer token). The `pin` of a request carries the connection's client, prefix
and payload checksum to every object call (parts, tails, completion, the empty or merged staging object, the removal), and the finalize
hands the session's connection to `blob.Staged`, so the commit's server-side copy runs there; with `min_copies` above 1 `putStaged`
streams the content object to the next writable connections.
`Spool.IngestSegment(ctx, prefix, body, n, SegmentOptions)` reads at most `n` bytes into a `*Spooled` (memory below the spool's threshold, a spool file
above it, its budget reserved as the bytes arrive), the bytes of `prefix` first (the recorded tail, which the session's hash state has seen
already) and then `body`, each byte of which goes through `SegmentOptions.Tee` before it is kept; the result carries the segment's SHA-256 and MD5, the
payload checksums of a part.

## Garbage collection (R-STOR-024, R-STOR-025)

`blob.NewCollector(cfg, conns, db, opts...)` takes the storage section and the replica's ordered set of connections; one collector per
worker deletes every copy on its own connection (R-STOR-057) and runs the orphan sweep ([below](#orphan-sweep-r-stor-026)).
`Run(ctx, RunOptions{Mode, DryRun, Cursor, Checkpoint})` returns a `GCResult` (`dryRun, trashPurged, trashFailed, candidates, kept, held, deleted,
refused, bytesReclaimed, errors, paused, copiesReleased, releasedDeleted, releasedRefused`, and the counters of the session step:
`uploadSessionsAborted, uploadSessionsCleaned`). A run:

0. with `WithUploadSessions(cfg.Uploads)` set, runs the session step ([gc_uploads.go](../../internal/blob/gc_uploads.go)): it aborts the
   sessions that are idle for `session_ttl` or (open ones) older than `session_max_age`, removes the multipart upload and the objects of the
   aborted ones and, once their idle time has passed, of the finished ones, each on the session's own connection (`cleanSession`), and
   deletes their rows ([Q-STOR-170](../spec/storage.md#q-stor-170--the-collection-run-aborts-a-live-session-for-its-idle-time-and-an-open-one-for-its-age)).
   A session whose connection the replica does not configure, or whose circuit is open, keeps its row and goes to the back of the line,
   unless it is older than `session_max_age`: then its row goes and the orphan sweep of that connection removes its objects (R-STOR-054).
   The step goes on batch after batch of 200 for two minutes each, re-reads the deletion pause before every batch, stops at a batch in
   which nothing moved, and counts the sessions it expires in `quader_storage_upload_sessions_total{outcome="expired"}` ([Q-STOR-173](../spec/storage.md#q-stor-173--the-sessions-are-counted-by-quader_storage_upload_sessions_total-not-by-an-oci-metric)).
   The stage of a remote's fill (`origin` `fill` with a `fill_path`) goes by its own age, `proxy.staged_fills.stage_max_age`
   (`WithFillStages`), and the run sets `quader_storage_fill_stage_bytes`.
   What no session row stands for in a staging area is the orphan sweep's
   ([Q-STOR-263](../spec/storage.md#q-stor-263--the-staging-sweep-moves-from-the-full-collection-to-the-orphan-sweep-per-connection-without-a-cursor-of-its-own)).
   A failure of the step is counted in `errors` and logged; it does not stop the blob collection below it. A dry run counts the sessions it
   would abort and changes nothing;
1. reads the deletion pause (`system_state` key `deletions_paused_at`; see below) and ends with `paused: true` if set;
2. finishes `deleting` rows left by earlier runs: step (6) once `delete_settle` has passed since the delete, steps
   (4) to (6) for a row nobody finished within `handover_delay`. Such a row is taken over with a compare-and-set
   (`UPDATE … SET state_changed_at = now() … RETURNING`), so of two runs that read it one takes it and the other
   finds it fresh; the winner deletes under the same hand-over deadline as for its own claims.

   Then it sends the deletes of the copies earlier runs released (`releasedCopies`, [gc_released.go](../../internal/blob/gc_released.go),
   [Q-STOR-543](../spec/storage.md#q-stor-543--a-released-copy-is-recorded-and-its-delete-sent-when-its-connection-answers-again)):
   per connection whose circuit is closed, the records of `blob_released_copies` in name order, each once per run. A record is claimed as
   the sweep claims an orphan (`SweepClaimOrphan`); one whose blob is live again ends without a delete (`EndReleasedCopy`), one whose blob
   row is `deleting` waits. The outcome of the delete:

   | Outcome | Claim | Record | Counted |
   |---|---|---|---|
   | deleted, or the key is gone | finished like collection's (step 5) | ends in `DeleteCollectedCopies` | `releasedDeleted` |
   | refused by the store (any non-transient answer: Object Lock, a policy) | taken back at once (`UnclaimReleasedCopies`) | stays; a warning names connection, key and answer | `releasedRefused` |
   | never sent (the circuit opened again) | taken back; the connection's rest waits for its next close | stays | — |
   | unknown (timeout, 5xx) | kept and handed over, as collection's | ends when the later delete succeeds | warning |

3. reads candidates in keyset batches of `batch_size` (incremental: `blob_gc_queue` entries older than `grace_period`;
   full: live blobs older than the grace period, anti-joined against every table with a foreign key to `blobs`, read
   from `pg_constraint` once per batch, resuming after `Cursor`; a table added by a migration during one batch is
   seen from the next batch on) and runs the per-blob protocol, one transaction each: `FOR UPDATE`,
   then a separate reference-check statement, then `UPDATE … 'deleting'` of the blob and of its copy rows (`ClaimBlobCopies`) and the
   queue delete guarded by `$seen`;
4. reads the copy rows of the claimed blobs (`CollectCopies`: only of blobs in state `deleting`; a `deleting` copy of a live blob is a
   drain's claim, R-STOR-056) and deletes each object on its connection, the connections at once (`removeCopies`): `DeleteObjects` in
   chunks of 1,000 where the connection's `batch_delete` is true, else `delete_concurrency` parallel `DeleteObject` (`deleteOn`), only
   while less than `handover_delay − delete_settle` has passed on the collector's own clock since the reading before the earliest claim,
   with that instant as the calls' deadline. A *released* copy's row goes and the same statement records it in `blob_released_copies`
   (step 2 of a later run sends its delete). Per copy:

   | The delete | Copy | Blob | Counted |
   |---|---|---|---|
   | succeeded, or the key is gone | row deleted | `object_deleted_at` once no copy row is left (`RecordBlobsDeleted`) | `deleted` |
   | never sent: the connection is not configured, or its circuit is open (or its guard refused the request) while another connection is writable | released | as above | `copiesReleased`, `quader_gc_copies_released_total{connection}` |
   | refused: `refusedDelete` of the error, or for a key of `DeleteObjects` a `DeleteFailure.Kind` other than transient (the S3 client's `codeKind`) | released; a warning names connection, key and answer | every copy refused: dropped at once with its queue rows (`UnclaimRefusedBlobs`); else as above | `refused` |
   | unknown (timeout, 5xx) | row kept | stays claimed, handed over | `errors` |

   While no connection is writable the run stops as one store's open circuit did (Q-STOR-237,
   [Q-STOR-260](../spec/storage.md#q-stor-260--collection-releases-a-copy-on-an-open-circuit-only-while-another-connection-is-writable),
   [Q-STOR-544](../spec/storage.md#q-stor-544--a-delete-of-collection-that-the-store-refuses-releases-the-claim-and-keeps-the-duty)).
   `recordDeleted` does the bookkeeping of the copies done in one transaction (`DeleteCollectedCopies`, `UnclaimRefusedBlobs`,
   `RecordBlobsDeleted`);
5. waits up to `delete_settle` (plus two polls) to drop the rows it deleted, `batch_size` a pass; a pass that changed rows is followed by
   the next at once, and the wait ends when no row is left to settle or with a pass that started after its deadline and changed nothing
   ([Q-STOR-216](../spec/storage.md#q-stor-216--the-settle-wait-of-a-collection-run-ends-with-a-pass-that-started-after-its-deadline)).
   When `RunOptions.Draining` closes (the job's `Run.Draining()`, the replica's shutdown), the wait ends with `blob.ErrHandedOver`
   after its current pass, also while rows are still due; the job handler in [wire_jobs.go](../../internal/app/wire_jobs.go) turns that into `jobs.ErrReleased`, so
   the job is released at once and the run that continues on another worker drops the rows
   ([Q-STOR-217](../spec/storage.md#q-stor-217--a-collection-run-in-its-settle-wait-hands-the-wait-over-when-its-replica-begins-to-stop)).

On cancellation (a drain) the run cancels its S3 calls, waits for them, records the deletes that succeeded and sets
`state_changed_at = now() − (handover_delay − delete_settle)` on its other claims, so the run that continues finishes
them after `delete_settle`. A crash needs none of this: the rows wait for `handover_delay`.

Extension points on `Collector`: `Hold` (the backup hold of step 2b, runs in the claim transaction; nil holds nothing),
`Paused` (replaceable; the default reads the key-value row `system_state.deletions_paused_at` because `system_state`
in migration 00001 is key-value, not the column the sketch in R-HA-025 shows) and `Fault` (a test hook called at named
points, `claim:before|locked|checked|committed`, `delete:before|after`, `record:after`, `finish:delete`, `drop:before`, `settle:counted`;
a non-nil error ends the run at once as a process kill would, with `errors.Is(err, blob.ErrFault)`).

The trash purge that R-STOR-025 puts at the start of a run is the item store's `PurgeExpiredTrash`, installed with `SetTrashPurge`
(`TrashPurge`, a function, because this package names no domain package); `Run` calls it after the pause check and counts what it removed in
`trashPurged`, a dry run counting what it would remove. A deletion it could not remove is counted in `trashFailed` and `errors`
(Q-STOR-859); an error that ended the purge is counted in `errors` and logged. The run goes on after both. The scrub (R-STOR-027) is the package
[internal/blob/scrub](../../internal/blob/scrub/) ([below](#the-scrub-r-stor-027)).

### Job registration

[gcjob.go](../../internal/blob/gcjob.go) holds `Collector.RunJob(ctx, mode, args, run)`, the body of the handlers; it
takes the narrow `JobRun` interface (`*jobs.Run` implements it) so that this infrastructure package does not import the
domain package `internal/jobs`. The kinds and tasks are registered where both are visible, as
`jobs.RegisterCoordinationKinds` does for the cluster: the comment at the top of gcjob.go shows the four
registrations (`gc` and `gc-full`, queue `maintenance`, exclusive, both tasks with dedup key `gc`). `RunSweepJob` is the body of the
kind `orphan-sweep`, registered with its task in [wire_storage_sweep.go](../../internal/app/wire_storage_sweep.go) (queue `maintenance`,
exclusive under its own name, `Mutating`, schedule `maintenance.tasks.orphan-sweep`, by default `0 5 * * 6`); its handler turns
`ErrHandedOver` into `jobs.ErrReleased` as the collection's does. The API decodes a trigger's parameters into
`blob.NewSweepJobArgs(cfg.Storage)` ([wire_api.go](../../internal/app/wire_api.go) `TaskArgs`), whose `Validate` the generic task
trigger calls ([services.go](../../internal/api/v1/services.go) `decodeTaskParams`): a `minAge` not above twice `commit_deadline` or an
unknown `connection` answers `422`.

## Orphan sweep (R-STOR-026)

`Collector.Sweep(ctx, SweepOptions{DryRun, MinAge, Connection, Cursor, Checkpoint, Draining})` in [sweep.go](../../internal/blob/sweep.go)
walks the connections of the worker in list order (or the one named), each from the cursor on, on top of a collection `run`: the claims,
step (4) per copy, the record, the settle wait and the hand-over at the end are the collector's.

1. **Refusals first.** A `minAge` not above twice `storage.upload.commit_deadline` ends the run before any call. A connection whose
   circuit is open is skipped (`circuit_open`); one whose marker `<prefix>/_connection` names another connection, installation or
   incarnation (`WithInstallation`, `WithIncarnation`, set from the system facts in `wireBlob`) is skipped (`foreign_marker`); one whose store fails during the walk is
   named `unavailable` with what was done, and the walk goes on with the next.
2. **Foreign keys.** A walk that starts at a connection's beginning lists `<prefix>/` and `<prefix>/sha256/` with the delimiter `/` and
   reports what lies outside the families of R-STOR-059 (`sha256/`, `_uploads/`, `_probe/`, `_journal/`, the marker) and every entry of
   `sha256/` that is no two-digit prefix; the log names the first 20 per connection, `foreignKeys` counts them all.
3. **The 256 prefixes.** Each `<prefix>/sha256/<h0h1>/` is listed in pages of 1,000 (`listAll`, continuation tokens); a name that
   `ParseKey` refuses is foreign; the others of a page are looked up in one statement (`SweepLookup`: the copy by `(connection_id,
   object_key)`, the blob by the digest). Then per object (`page`):
   - a `present` copy whose listed size is not its `stored_size` is marked `corrupt` with a queued repair once a `HeadObject` confirmed the
     size (`mark`, `markCopy`); a `deleting` copy row of a live blob is a drain's and left;
   - a live blob without a copy row is adopted (`adopt`) under the mark's lock (`LockBlobForMark`, `SweepAdoptCopy`): `present` and not
     verified, or `corrupt` with a queued repair when the confirmed size differs; the blob's content state is re-derived; nothing is
     adopted on a connection with `drain: true` ([Q-STOR-262](../spec/storage.md#q-stor-262--the-sweep-acts-on-evidence-a-listing-alone-does-not-give));
   - a blob in state `deleting` is collection's or an earlier claim's;
   - no blob row and `LastModified` older than the cutoff (now minus `minAge`; an object without a time is left): `orphansFound`; then,
     unless the run is a dry run or saw the pause, `claim` (`SweepClaimOrphan`: a `deleting` blob row with zero digests and the listed size,
     and the object's copy row `deleting`, in one statement; zero means the row exists and the object is the next run's), and the page's
     claims go through `deleteObjects` under the hand-over deadline; `orphansDeleted` and `bytesReclaimed` are what that recorded.
   After each prefix one pass of `finishEligible` drops the rows whose delete has settled, so an upload of such content waits
   `delete_settle`, not the rest of the walk; the cursor `{connection, prefix}` is saved.
4. **The staging step** (`staging`, [Q-STOR-263](../spec/storage.md#q-stor-263--the-staging-sweep-moves-from-the-full-collection-to-the-orphan-sweep-per-connection-without-a-cursor-of-its-own)):
   the multipart uploads below the whole prefix initiated before now minus `storage.orphans.multipart_max_age` are aborted (paged when
   the store is a `MultipartPager`); below `_uploads/`, a directory that is no canonical session id is foreign, and the objects of a session
   without a row, over (`done`, `aborted`) or pinned to another connection (`UploadKnownSessions`) are deleted once older than
   `session_max_age`, as are the leftover objects below `_probe/` (`stagingDeleted`). Then the cursor `{connection, "staging"}`.
5. **The deletion pause** is read before every prefix (`readPause`): once seen, the run deletes and aborts nothing more, still adopts and
   marks, saves no further checkpoint and ends with `paused: true`
   ([Q-STOR-261](../spec/storage.md#q-stor-261--under-the-deletion-pause-the-sweep-walks-on-adopting-and-marking-and-a-resume-starts-where-it-stopped-deleting)).
6. **The end.** Unless it is a dry run or paused, the settle wait of a collection run; `finalize` records what succeeded and hands the
   other claims over. The result carries `dryRun`, `paused`, `resumedFrom`, `errors`, one entry per connection walked
   (`SweepConnectionResult`) and the skipped connections (`SweepSkip{connection, reason}`).

`RunSweepJob(ctx, args, run)` decodes `SweepJobArgs` (`dryRun`, `resume` true by default, `minAge`, `connection`), continues from the
checkpoint of an earlier attempt of the same job, or, with `resume`, from `SweepResumePoint`: the checkpoint of the latest `orphan-sweep`
job with the same `connection` and `dryRun` that ended `cancelled`, `failed` or paused, if it ended after the latest one that walked to its
end. The sweep counts no metric of its own (R-STOR-026 names none): its result is the record. Its end sets `quader_gc_deleting_rows` as a
collection run's does; `quader_gc_deleted_blobs_total` and `quader_gc_reclaimed_bytes_total` count collection runs only, and a copy it marks
counts in `quader_storage_copies_damaged_total{connection,status}`.

## Usage fold (R-STOR-003)

The statement-level triggers of migration 00003 append to `storage_usage_deltas`; nothing else writes `repository_usage` or
`storage_usage_totals`. [usagefold.go](../../internal/blob/usagefold.go) is the loop that folds them, built in `wireBlob`
([wire_blob.go](../../internal/app/wire_blob.go)) on every role that runs job loops (`worker`, `all`) and started as a component:

- `Fold(ctx)` is one iteration and one `InTx` on the main pool: `FoldTakeUsageDeltas` (`DELETE ... WHERE id IN (SELECT ... ORDER BY id
  LIMIT 10000 FOR UPDATE SKIP LOCKED) RETURNING`, grouped by repository, `ORDER BY repo_id NULLS LAST`), `FoldUpsertRepositoryUsage`
  (one statement over the groups in that order, joined with `repositories ... FOR KEY SHARE`, so the deltas of a deleted repository
  are dropped and the repository cannot go before the insert), then `FoldAddPhysicalUsage` for the group without a repository, last.
  The statements are in [usage.sql](../../internal/meta/postgres/queries/usage.sql). `repository_usage.updated_at` is the transaction's
  `now()`; no reader decides by it (the mirror's byte bound reads the counter and the unfolded deltas in one statement instead,
  Q-REPO-159).
- The loop runs `Fold`, runs it again at once while it took `UsageFoldBatch` (10,000) rows, and otherwise waits
  `storage.usage.fold_interval`. A failed iteration is logged at warn level and repeated at the next interval. There is no lease and
  no Valkey lock: concurrent folds of any number of replicas take disjoint rows and lock the counter rows in one order. A deadlock
  would be retried by `InTx` and not show in the loop, which is why the integration test reads `pg_stat_database.deadlocks`.
- Drain: `Drain` stops new iterations, `Settle` waits for the one in flight, `Quiesce` (5 s before the deadline) cancels it and its
  transaction rolls back; its rows are folded by another replica. The loop is watched as `blob.usage_fold`, each iteration has the
  call deadline of `cluster.CallTimeout`, and the wait beats so a long interval is no stuck loop.
- No metric: the specification names none. A failure shows in the log; the backlog is `SELECT count(*) FROM storage_usage_deltas`.
- Indexes: the primary key, which the fold walks in id order, and `storage_usage_deltas_repo` (00203, `repo_id`, partial to the logical
  rows), which the mirror's byte bound reads one repository's deltas through (`MirrorUsage`; the measurement is in Q-REPO-159 of
  [repositories-and-proxy.md](../spec/repositories-and-proxy.md#q-repo-159--the-byte-bound-reads-the-folded-counter-and-the-unfolded-deltas-in-one-statement-and-a-bound-holds-until-a-pass-completes)).
  It costs each logical delta row about 2 µs; the fold's delete leaves its entries to vacuum.
- Readers that must be exact add the unfolded deltas to the folded rows in one statement (`pgEnv.exact` in
  [usagefold_test.go](../../test/integration/blob/usagefold_test.go) is the pattern); the column Size, the mirror's byte bound and a
  quota's admission ([quota.md](quota.md)) do so, the storage summary reads the folded rows and lags by one interval plus one iteration. `storage_usage_recount()` of R-STOR-047 (migration 00046, extended by 00259 to the pages of a Terraform provider's documentation) is run by the
  restore's fix-up ([storage_usage.go](../../internal/backup/fixup/storage_usage.go)).

### The figure of a project (R-STOR-049, Q-STOR-158)

A project keeps no counter of its own. `ProjectList` and `ProjectGet` ([project.sql](../../internal/meta/postgres/queries/project.sql))
add a column `logical_bytes`: `sum(repository_usage.logical_bytes)` over the repositories whose `project_id` is the project, a join
by primary key, so no item is scanned and a repository that moves ([move.go](../../internal/project/move.go)) takes its share with
it, with no bookkeeping. `project.Project.LogicalBytes` carries it and `toProject` in
[projects_api.go](../../internal/api/v1/projects_api.go) serves it as `logicalBytes`; it lags a write like the repository counters do.
For a caller without `projects:read`, `forCaller` there replaces it and the repository count by the sum over the repositories the
caller's list shows (`visibleRepositories`, `repository.Service.LogicalBytes`, Q-STOR-545).
It counts untrashed rows; the trashed files' bytes have a counter of their own, `trashed_bytes` in the deltas and in `repository_usage`
(migration 00260, Q-STOR-158), which the fold carries and no quota reads. The physical figure of the dashboard is `storage_usage_totals`
(`OverviewStorage`), unrelated to this sum. The integration test is
[storage_test.go](../../test/integration/projects/storage_test.go): it seeds blobs and items, folds with `blob.UsageFolder` and reads
the figure over HTTP.

## The scrub (R-STOR-027)

The job `scrub` reads every `present` copy on every connection of the worker's configuration to its end once per that connection's
`scrub_period`, judges it by its bytes, marks what is damaged and replaces it from another connection
([internal/blob/scrub](../../internal/blob/scrub/), [Q-STOR-265](../spec/storage.md#q-stor-265--the-scrub-replaces-a-copy-it-found-damaged-in-the-same-run-and-reads-back-what-it-wrote-before-the-copy-counts)).
The package is infrastructure: the kind and the task are registered in [wire_storage_scrub.go](../../internal/app/wire_storage_scrub.go)
(`registerStorageScrub`: queue `maintenance`, exclusive, mutating, schedule `7 * * * *` unless `maintenance.tasks.scrub` says otherwise), with
`Scrubber.RunJob` as the handler's body; `wireStorageScrub` builds the scrubber on every role (`a.scrub`), because an `api` replica answers the
recheck, and adds the overdue gauge.

```text
Run ─▶ one reader per connection (or the one Args.Connection names), in parallel
         └─ Ledger.Due (pages of 200: never verified by digest, then verified_at older than scrub_period, oldest first)
              └─ readWhole: Connection.Read, SHA-256 and length of at most stored_size+1 bytes, throttled
                   ├─ ok        ─▶ Ledger.Verified (verified_at, checked_at; not if the row's created_at changed)
                   ├─ corrupt   ─▶ Ledger.Damaged (Store.MarkCopyDamaged: copy marked, queue row, blob state, counters, hook)
                   ├─ missing   ─▶ the same with missing      ─┬▶ repair (not on a draining connection)
                   └─ error     ─▶ counted, stays due; ErrCircuitOpen ends the reader
```

| Part | Responsibility |
|---|---|
| `Scrubber.Run` | Starts a reader per connection; a reader ends when no copy is due (`done`), after `storage.scrub.run_duration` (`duration`), when the replica drains (`draining`), when its connection's circuit is open (`circuit_open`), when the job is cancelled, or when the database does not answer (`error`, the run's error). The result per connection is the job's result (`ConnectionResult`) |
| `throttle` | After each chunk of 64 KiB, sleeps until the bytes so far would have taken that long at the connection's `scrub_bytes_per_second`; the clock is replaceable (`Options.Clock`), so the unit test measures on a fake one. The repair's reads count against the reader's throttle |
| `readWhole` | The judgement: the bytes' number against `stored_size` and their SHA-256 against the digest; "no such object" is `missing`; a transport error, a `5xx`, throttling or a cut transfer is no evidence |
| `repair` | The copy's row and its sources from `Ledger.Copies`: `present` copies on configured connections whose circuit is closed, verified first, then by list order. `write` reads the source into one buffer of at most a part (`blob.PartSize` of `storage.object_store.multipart.part_size`) and checks it against the digest: one `PutObject` up to a part with the target's payload checksum, a multipart upload of ranged reads above, aborted on any failure. A source found damaged is marked (`errSource`) and the next one tried. The written object is read back whole; only a match calls `Ledger.Whole` |
| `PGLedger.Whole` | One transaction: the blob's lock of a mark (`LockBlobForMark`, it must be live), `ScrubRecordWhole` (present, verified, the stored size, only while state and `state_changed_at` are the ones found damaged), the queue row deleted, the blob's state derived again (`DeriveContentStatus`, `SetBlobContentStatus`) |
| `Recheck` | Every copy of one blob on this replica's connections at once, unthrottled: a present copy is stamped or marked, a marked copy that reads whole is recorded whole, one that does not keeps its mark; no object is written ([Q-STOR-267](../spec/storage.md#q-stor-267--the-damaged-blobs-list-is-read-with-settingsread-and-the-recheck-writes-no-object)) |
| `ListDamaged` | The page of `GET /api/v1/storage/damaged-blobs`: `DamagedBlobsByBlob` (index `blobs_damaged`) or `DamagedBlobsByCopy` (index `blob_copies_damaged`), then the copies, the first 20 items (a lateral query) and the item counts of the page |
| `OverdueGauge` | The source of `quader_storage_scrub_overdue_copies{connection}` for the background gauges of every replica (`DBGauges`): `ScrubOverdue` per connection counts the present copies whose `verified_at`, or `created_at` when never verified, is older than `scrub_period + OverdueGrace` (one day, [Q-STOR-266](../spec/storage.md#q-stor-266--a-copy-is-overdue-one-day-after-its-period-and-every-replica-counts-the-overdue-copies-from-postgresql)) |

The statements are [queries/blob_scrub.sql](../../internal/meta/postgres/queries/blob_scrub.sql). A time a later statement compares (a copy's
`created_at`, `state_changed_at`, the cursor's `verified_at`) travels as whole microseconds since the epoch, so no driver type enters the tree
(R-ARCH-002) and an identity compares exactly. Metrics: `quader_storage_scrub_copies_total{connection,result}` (`ok`, `corrupt`, `missing`,
`error`), `quader_storage_scrub_read_bytes_total{connection}`, `quader_storage_scrub_repairs_total{connection,outcome}` (`repaired`, `failed`,
`no_source`), the overdue gauge, and the marks' `quader_storage_copies_damaged_total` and `quader_storage_blobs_damaged_total` of the store.

The API ([storage_damaged_api.go](../../internal/api/v1/storage_damaged_api.go)): `ListDamagedBlobs` (`settings:read`, cursor over the
digest, `scope`, `connection` and `status` checked by the handler, because the generated wrapper does not check enums) and
`RecheckDamagedBlob` (`settings:write`, `404` for a digest without a live blob), through `v1.StorageServices`, which `storageAPI` fills.

Before the walk, each reader reads the copies of its connection marked `missing` whose store last answered for them more than
`MissingLookInterval` (one day) ago (`Ledger.Missing`, `ScrubMissingDue`): an object that reads whole again is recorded with `Ledger.Whole`,
one still gone has its `checked_at` moved (`Ledger.Looked`); the job's result counts `missingLooked` and `missingFound`. A marked copy is not
due for the walk, so without this look a store's wrong "no such object" would leave a blob `missing` on a connection without another whole
copy. The mark itself is the store's one mark of every reader, `Store.MarkCopyDamaged` ([reconcile_seams.go](../../internal/blob/reconcile_seams.go)),
which looks for a missing object once more with `HeadObject` and reports whether the copy stands marked; only then does the scrub repair.
A repair that fails leaves the mark's queue row, which the reconciliation takes ([above](#the-reconciliation-r-stor-056)), and the
scrub's stamp of `verified_at` is the one the drain's survivor needs.

Gap: a read-back on a store with late overwrites can see the new bytes while another node still serves the old
([H-1269](../security/object-store-connections.md#h-1269--a-copy-that-read-back-whole-may-still-be-served-stale-by-a-store-that-applies-overwrites-late)).

## Storage verify (R-STOR-058, Q-STOR-200)

`quader admin storage verify [--connection <id>]` ([cmd/quader/admin_storage.go](../../cmd/quader/admin_storage.go)) asks the store of each
connection, or of the one named, for the object of every `present` copy of a `live` blob. It is a command of the binary like `admin backup
check`: it loads the configuration without a role, opens the database in the `web` role and a client per connection
(`connectionClients`, each connection's runtime credential, so it needs no permission the replicas lack), and never opens Valkey, so it runs
in any pod of the installation (`kubectl exec deploy/quader-worker -- quader admin storage verify`) and, with the replicas held not ready, in
a one-off pod of the release's configuration.

| Part | Responsibility |
|---|---|
| `verify.Run` | Pages through the live blobs by digest (`VerifyCopyPage`, 1,000 blobs with their copy rows, keyset on `sha256`), so memory is one page and the findings; runs up to `--concurrency` `Head` calls per page, one per present copy on a checked connection, with the copy's `object_key` and against its `stored_size`; three attempts with a 1 s and 2 s back-off for an error that is not "no such object"; a `KindConfig` error (`AccessDenied`) ends that connection's checks and `Run` returns that error with the whole report; `UnreachableAfter` (3) copies in a row whose every attempt found the store unreachable (`unreachable`: refused, DNS, no route, timeout; `noteReach` counts, an answer resets) end them too, marked `Unreachable`, without an error ([Q-STOR-786](../spec/storage.md#q-stor-786--the-operator-check-ends-a-connection-that-proves-unreachable)); an ended connection's remaining copies are counted as not checked, not listed |
| lost | A blob none of whose asked copies answered with its object of its size and none of whose present copies was left unasked or unanswered ([Q-STOR-269](../spec/storage.md#q-stor-269--the-operator-check-calls-a-blob-lost-when-no-copy-it-could-ask-is-there-and-no-present-copy-was-left-unasked)); a blob without a present copy is lost without a question |
| `verify.PGSource` | The two readers of the run (`db.Read`, one short read each, no transaction held over the slow checks): the page and the items of a lost blob (`VerifyBlobItems`, `VerifyBlobItemCount`, [blob.sql](../../internal/meta/postgres/queries/blob.sql)) |
| `verify.Report` | `Checked` (blobs), `Lost`, `Missing` and `SizeMismatch` (lost blobs by kind), `Copies` (every missing copy), `Findings` (lost blobs with up to `--max-items` items each, trashed ones marked), `Unchecked` (the copies whose own check went unanswered), `NotChecked` (those and the copies of an ended connection), `Connections` (the totals per connection, `unreachable` marked), `ItemsAffected`; `--json` prints it whole |
| `writeVerifyReport`, `verifyExit` | The text: one line per missing copy, one per item of a lost blob, a line for a lost blob without an item, one per copy not checked, the totals per connection, the totals last (the line the e2e tests read, unchanged in shape); the exit status |

It writes nothing: no state, no audit event. Exit codes follow [R-BAK-013](../spec/backup-and-restore.md#r-bak-013--exit-codes-interruption-and-resumption):
`5` for a lost blob or, with `--connection`, a missing copy there, `2` for usage and configuration (a store that refused a connection's checks
included), `75` when nothing is lost but a check was not answered or a store was unreachable, `1` otherwise. A caller in Go (the post-restore step of R-HA-025, which
prints a count from it) calls `verify.Run` with every connection and reads `Report.Missing` and `Report.SizeMismatch`, and `Report.Copies` and
`Report.NotChecked` for the download links (Q-STOR-9110). Tests: the unit tests in
[verify_test.go](../../internal/blob/verify/verify_test.go) (pages, findings per connection, lost, retries, the refused connection, the
unreachable connection, the cut-off) and [test/integration/storageverify](../../test/integration/storageverify/verify_test.go) (real PostgreSQL and S3: objects deleted
behind the installation's back, a trashed item, `--since`, two connections on two prefixes of the stack's bucket); the end-to-end use is
`TestColdCrash` and `TestNPMHACrash` ([e2e.md](e2e.md#a-replica-killed-during-a-cold-install)).

## Conformance check (R-STOR-035)

`blob.StartupCheck` writes, reads back, compares and deletes `<prefix>/_probe/<replica>` and lists
`<prefix>/sha256/` with one key. `blob.AwaitStartupCheck` repeats it: a configuration error (`AccessDenied`,
`NoSuchBucket`, bad credentials) is returned at once, a transient error or an open circuit is retried with exponential
backoff capped at 30 s and logged once per minute, and the call returns only when the check passed or the context ended.
`blob.RunConformance` runs `blob.ConformanceChecks()`, which also cover: a missing key reads as not found, overwrite
and delete visibility to the next read and list (A1), concurrent writes of identical bytes (A6), a ranged read, a
multipart object invisible until completion and complete after, an aborted upload leaving neither object nor listed
upload (A2), a completion that assembles the part it names and refuses an ETag the store never issued (a part number sent twice, A2), a server-side copy that replaces its destination and reports a missing source as not found (the object write of
a session's finalize, R-STOR-011), `DeleteObjects` (optional: its failure names the connection's `batch_delete`), a presigned
URL with the three overrides of R-STOR-072 (optional, the body of the link check, `linkcheck.go`), and the capability checks (`Capability`: a wrong payload checksum refused, metadata kept by a write, metadata replaced by a copy onto itself
that keeps the object's bytes, a server-side copy from each other connection on the endpoint, `ConformanceOptions.Peers`). The visibility of an overwrite and a delete is
reported as `strong` or `eventual (tolerated, A1)` in `CheckResult.Note`, never as a failure (Q-STOR-249). Everything it writes lies below
`<prefix>/_probe/` and is removed. Conditional writes are not checked: Quader uses none.

**The start check per connection** (R-STOR-035, [startcheck.go](../../internal/blob/startcheck.go)): `CheckConnection` is the startup check
with the connection's payload checksum (a refusal is a configuration error naming `payload_checksum` and `request_checksum_calculation` and
the values to try), the marker `<prefix>/_connection` (written with the incarnation when absent, refused when it names another installation, id or
incarnation, R-STOR-051),
and the capabilities, which `Store.RecordCapabilities` writes into `storage_connections.capabilities` and `Connection.SetCapabilities`
keeps for `Verifies`. `AwaitConnections` runs every connection's check at once with the backoff of `AwaitStartupCheck` and returns when the
check passed on one connection without drain and every such connection answered once
([Q-STOR-252](../spec/storage.md#q-stor-252--the-first-readiness-waits-for-each-connections-first-answer)); a configuration error of a
connection without drain is the start's error, a draining connection's is logged. Before the checks, `Store.RecordConnections` records the
connections (first sight with the audit event `system.storage.connection_added`, the fixed properties, a retired id refused, the bind of
the migration's row, [Q-STOR-250](../spec/storage.md#q-stor-250--the-blobs-that-exist-become-copies-of-the-connection-default-which-its-first-replica-binds)).
The readiness check `objectStore` asks every connection with one `HeadObject` on a sentinel key and names the failing ones
(`unavailable: secondary`); it is reported, and with `health.require_object_store` gating while no connection without drain answers
([wire_blob.go](../../internal/app/wire_blob.go) `objectStoreCheck`). Each heartbeat writes the connections, their circuits and their
drain flags into `replica.object_store` (`objectStoreView`, R-OPS-003).

`quader admin storage check [--connection <id>]` ([storage_connections.go](../../cmd/quader/storage_connections.go)) runs
`RunConformance` on every connection, or the one named, with the others as peers, reads the marker without writing one, needs no database,
prints one line per check (`ok`, `absent` for a missing capability, `FAILED`) and exits `5` when a check that is not optional failed.
`quader admin storage forget-connection <id>` is `blob.ForgetConnection` with the audit event `system.storage.connection_forgotten`: exit
`2` while its own configuration or a live replica (the registry's object-store view) has the id. It lists the connection's released copies
(`ForgetReport.Released`, a line `released <key> <sha256> <time>` each) and deletes their records: those objects are the operator's.

A circuit's close enqueues a run of `gc` when the connection has released copies: `blob.ReleasedSignal`, composed with the history's hook
into the guards' `WithGuardTransitions` in [wire_blob.go](../../internal/app/wire_blob.go), looks at most once a second per replica. A
run that is in progress then folds the enqueue (the kind is exclusive); the next scheduled run sends what it missed.

### Running it against another S3

The integration tests are the check. `TestConformance` needs only the `QUADER_TEST_S3_*` variables, no PostgreSQL and no
Valkey:

```sh
export QUADER_TEST_S3_ENDPOINT=https://s3.example.com        # example
export QUADER_TEST_S3_REGION=eu-central-1                    # example
export QUADER_TEST_S3_ACCESS_KEY=… QUADER_TEST_S3_SECRET_KEY=…
export QUADER_TEST_S3_BUCKET_BLOBS=quader-conformance         # example; the test writes below it/<run id>/ and removes it
export QUADER_TEST_S3_FORCE_PATH_STYLE=true                  # false for virtual-hosted addressing
go test -tags integration -run Conformance -v ./test/integration/blob/...
```

Store-specific settings (all optional): `QUADER_TEST_S3_PAYLOAD_CHECKSUM` (`sha256` default, `md5`, `none`),
`QUADER_TEST_S3_REQUEST_CHECKSUM` and `QUADER_TEST_S3_RESPONSE_CHECKSUM` (`when_supported` default, `when_required`),
`QUADER_TEST_S3_BATCH_DELETE` (`true` default). Against SeaweedFS (the stack) the checks pass with the defaults, with
`md5`, and with `none` plus `when_required`. The stack's gateway is https with a private CA, which the suite passes as
the connection's `ca_file`; the presigned fetch must use `Client.HTTPClient()` (or a client with `WithRootCAs`) to trust it. SeaweedFS creates a missing bucket on the first write, so a wrong bucket name is
not an error there; the credential test uses a wrong secret key instead.

## The reconciliation (R-STOR-056)

[internal/blob/reconcile](../../internal/blob/reconcile/) is the worker job `storage-reconcile` that brings every blob onto every
connection without `drain: true`. It is infrastructure and imports no domain package; [wire_storage_reconcile.go](../../internal/app/wire_storage_reconcile.go)
registers the kind (queue `maintenance`, exclusive) and the task (`* * * * *`, `maintenance.tasks.storage-reconcile`, not scheduled in
read-only maintenance mode) and binds `Reconciler.RunJob` as the handler on worker and all. Its statements are
[reconcile.sql](../../internal/meta/postgres/queries/reconcile.sql) beside `LockBlobForMark`, `BlobCopies`, `PutBlobCopy` and
`StampBlobCopyVerified` of [blob_copies.sql](../../internal/meta/postgres/queries/blob_copies.sql).

| File | Responsibility |
|---|---|
| [reconcile.go](../../internal/blob/reconcile/reconcile.go) | `Options`, `Reconciler`, `Run` (the loop of a run), `RunJob`, `Result`, the insert bound |
| [queue.go](../../internal/blob/reconcile/queue.go) | the queue step: `copyBatch` (due rows of reachable connections, `concurrency` at a time), `copyRow`, the sources in order, `copyAndRecord`, `record`, `fail` |
| [copy.go](../../internal/blob/reconcile/copy.go) | the copies themselves, object stores only: `copier.server` (`BucketCopier.CopyFrom` and `HeadObject`), `copier.stream` (one request up to a part, ranged reads into a multipart upload above), the classification of a failure as the source's (with its evidence) or the target's |
| [pass.go](../../internal/blob/reconcile/pass.go) | the pass: `passDue`, a batch of 1,000 live blobs with their present copies, the gaps queued, the wait at `queue_limit`, the end of a full pass (`last_full_pass_at`, `filled_at`) |
| [drain.go](../../internal/blob/reconcile/drain.go) | the drain's walk, the survivors, the confirmation with `HeadObject`, the claim, the deletes under the hand-over deadline, the unfinished claims, `drained_at` with the event, `retired_at` |
| [journal.go](../../internal/blob/reconcile/journal.go) | the journal pass: the listings of `<prefix>/_journal/revocations/` walked side by side, a page each, and the objects one lacks copied |
| [state.go](../../internal/blob/reconcile/state.go) | the positions of the pass and the drains in `system_state` (`storage_reconcile_state`) |
| [limiter.go](../../internal/blob/reconcile/limiter.go), [signal.go](../../internal/blob/reconcile/signal.go), [metrics.go](../../internal/blob/reconcile/metrics.go) | the throttle of the streamed bytes, the signal after a commit, the counters and the gauges |

**A run** loads its positions, clears `filled_at` of every connection with `drain: true`, finishes the drain's claims older than
`gc.handover_delay`, and then repeats one round until nothing moves, `storage.reconcile.run_duration` has passed or the replica drains:

1. **Queue.** Up to `8 × concurrency` due rows of the connections the worker configures with a closed circuit (`ReconcileDueCopies`). A row is
   deleted when its blob is not live, its connection has `drain: true`, already holds a present copy, or the blob has no present copy on any
   connection (Q-STOR-258). Otherwise the sources are the present copies on the other reachable connections, verified first, then in list
   order. A source copy is tried server-side when `server_side` is `auto`, both connections lie on one endpoint and the target's start check
   recorded `serverSideCopyFrom[source]` (Q-STOR-254); a refusal sends the pair to streaming for the rest of the run. A streamed copy holds
   one part (Q-STOR-255) and is checked against the digest before the target sees a completed object; a source found missing, of another
   size or with another digest is marked (`Store.MarkCopyDamaged`, which queues its repair) and the next source is tried. The record
   (Q-STOR-256) runs under `LockBlobForMark`, refuses a record later than `min(upload.commit_deadline, gc.delete_settle / 2)` after the write
   (the object is written again, at most three times), writes the copy `present` with `PutBlobCopy`, deletes the queue row, stamps a
   streamed copy's source verified and sets the blob `ok`. A failure counts `attempts` with the back-off of R-STOR-056 and one of five
   reasons; a write the target's breaker refused leaves the row as it is.
2. **Pass** (Q-STOR-257). A new pass starts when `ReconcilePassDue` says so (a target never ended one, is filling with an empty queue, or
   the last ended `reconcile.PassInterval`, an hour, ago). A batch queues, for each target, the live blobs it lacks while another connection
   holds them; the pass waits while a target's queue holds `queue_limit` rows. A pass that reaches the end records `last_full_pass_at` for the
   targets it had from its start, sets `filled_at` of those it found no gap on and whose queue is empty, and runs the journal pass when the
   worker reaches two targets or more.
3. **Drains** (Q-STOR-259). For each connection with `drain: true` and a closed circuit, unless the deletion pause is set, one batch of 500
   of its copies by object name: a blob a target lacks is queued there; a blob whose targets all hold it, one verified within its
   connection's `scrub_period`, has that copy confirmed with `HeadObject`, is claimed (under `LockBlobForMark`, its survivors read again) and
   its object deleted on the draining connection, `DeleteObjects` when its `batch_delete` is true, until `handover_delay − delete_settle`
   after the claims; the rows of the deletes that worked go. A walk that deleted or queued nothing is followed by the next after the pass
   interval. A draining connection without a copy is drained (`ReconcileMarkDrained`, the event `system.storage.connection_drained` with the
   copies deleted in the same transaction).

At its end a run retires every drained connection that no live replica configures (`ReconcileRetire`, with its queue rows) and saves its
positions; the result is stored with the job (`copied`, `serverSide`, `streamed`, `bytes`, `failed`, `dropped`, `queued`, `passBlobs`,
`passEnded`, `filled`, `drained`, `retired`, `copiesDeleted`, `journalCopied`, `ended`).

**The signal.** With two or more connections without drain, `wireStorageReconcile` starts a `reconcile.Signal` and gives its `Notify` to
`Store.SetGapSignal`; `CommitAll` calls it after a commit whose link round queued a gap (`signalGaps` in
[reconcile_seams.go](../../internal/blob/reconcile_seams.go)), and the repair case after it recorded its copies. The signal enqueues the kind
at most once a second per replica; the exclusive key folds the enqueue into the run that is queued or running. With one connection no commit
queues a gap and no signal is built.

**Metrics.** The run counts `quader_storage_reconcile_copied_total{connection,mode}`, `quader_storage_reconcile_copied_bytes_total{connection,mode}`
(the blob's size for both modes) and `quader_storage_reconcile_failures_total{connection,reason}`. Every replica with the main pool adds a
source of the database gauges (`ReconcileGauges`, evaluated in the background like the job gauges): `quader_storage_reconcile_queue`,
`quader_storage_reconcile_queue_oldest_seconds`, `quader_storage_connection_filling` and `quader_storage_connection_detached` per
connection that is not retired, four series each, so an empty queue shows 0. Filling is a connection without `filled_at` that a live
replica of the registry configures without drain (Q-HA-393); the alert `QuaderStorageReplicationBacklog` leaves it out. Detached is a
connection that holds a copy and that no live replica configures (R-STOR-051), which `QuaderStorageConnectionDetached` reads; the live
replicas are the registry's rows whose heartbeat is younger than `system.heartbeat_stale_after`. The backlog and the fill ratio per connection are
the storage summary's ([below](#the-storage-summary-and-the-connections-list-r-stor-028-r-stor-061)).

**What a run holds.** At most `concurrency` copies at a time, each at most one part of `object_store.multipart.part_size` in memory
(64 MiB with the defaults); the streamed bytes of a run pass one throttle of `bytes_per_second`; a server-side copy moves no byte through the
worker. The copies of a run share the replica's object-store clients and their breakers, so a run's failures open a connection's circuit for
the uploads of that replica as well.

**Contracts with the other packages.** A copy row in state `deleting` whose blob is live is the drain's claim: collection (package B) claims
copies only of a blob it claimed. The drain checks the backup hold of R-STOR-024 step 2b under the blob's lock (`BackupBlobHeld` in
`claim` of [drain.go](../../internal/blob/reconcile/drain.go)), so a running backup never finds the copy it reads gone.
The scrub (package D) is what verifies a server-side copy: it reads never-verified copies first and stamps `verified_at`, the stamp
`verifiedSurvivor` reads, so a drain beside such copies waits up to about two hours (the next hourly scrub run, then the drain's next
walk, Q-STOR-259).

## The storage summary and the connections' list (R-STOR-028, R-STOR-061)

[internal/blob/summary](../../internal/blob/summary/) is package F's: the task `storage-summary` that counts the stored content once an hour,
the read of the object-store connections for `GET /api/v1/system/storage-connections`, and since W-37's package P1 the copies of the
installation (R-STOR-106) and the storage overview (R-STOR-107, [overview.go](../../internal/blob/summary/overview.go)). It is infrastructure like the store's other
packages: sqlc statements ([storage_summary.sql](../../internal/meta/postgres/queries/storage_summary.sql)) and no domain package.

**The task.** [wire_storage_summary.go](../../internal/app/wire_storage_summary.go) registers the kind and the task (queue `maintenance`,
exclusive, three attempts, `17 * * * *` unless `maintenance.tasks.storage-summary` says otherwise, not mutating: it writes only its
snapshot, so it runs in read-only maintenance mode too). The handler passes the worker's `scrub_period` per connection and its connections
without `drain`, the target of R-STOR-106 (`copyTargets`, Q-STOR-500). `RunJob` calls `Compute`, which runs five statements one after the
other on one connection at `READ COMMITTED` (R-ARCH-019), the copies before the live blobs, so an upload between them shows as a gap of the
moment (Q-STOR-372):

| Statement | What it reads |
|---|---|
| `StorageSummaryTotals` | the live blobs as `storage_usage_totals` plus the deltas the fold has not taken; the trashed items (`items_trash`); the queue's live blobs and the rows in state `deleting` (`blobs_deleting`); the damaged blobs (`blobs_damaged`) |
| `StorageSummaryRepositories` | each repository that is not being deleted with its project, `repository_usage` plus its unfolded deltas, its packages and its untrashed versions; `Assemble` leaves out a virtual repository without items (Q-STOR-215) |
| `StorageSummaryConnections` | one pass over the copies of live blobs grouped by connection that is not retired: present, missing, corrupt, the stored bytes, the plain bytes, read within the period of the worker's `scrub_period` (720 h for a connection the worker does not configure), overdue by the period and `scrub.OverdueGrace`, and the present copies that name a storage key (`keyedCopies`) |
| `StorageSummaryCopies` | one pass over the copies of live blobs on the connections that are not retired, grouped by blob: each blob's present copies, those on the target connections and the connection of a sole copy, grouped again into a handful of rows (copies, on every target, the sole copy's connection, blobs, plain bytes). It replaced a probe of the copies' primary key per present copy (Q-STOR-501) |
| `StorageSummaryKeyCopies` | the copies per `storage_key_id` (R-STOR-088); none on a plain connection |

`Assemble` derives the logical totals (the sum of the listed repositories), `deduplicationRatio`, each repository's `shareOfLogicalBytes` and
each connection's backlog (live blobs minus present copies, live bytes minus the plain bytes of the present copies) and `fillRatio`, ratios
rounded to four decimals; `assembleCopies` folds the rows of `StorageSummaryCopies` into `copies.perBlob` (the live blobs minus those with a
present copy are the blobs under 0), `copies.belowTarget` (the live blobs minus those on every target) and each connection's `soleCopies`
and `soleBytes`. `Save` replaces the one row of `storage_summary` (migration 00109, export class transient); the member `quota` is
not built (Q-STOR-370). The result stored with the job is `computedAt`, `durationMs`, `blobs`, `connections`, `repositories`.

**The reads.** `Latest` reads the row (`ErrNone` before the first run, which `GET /api/v1/storage/summary` answers `404`); reads never compute.
`GaugeSource` reads it in the background of every replica with the main pool (`registerSummaryGauges` in [wire_gauges.go](../../internal/app/wire_gauges.go))
and exports `quader_storage_summary_age_seconds`, `quader_storage_blobs_damaged{status}`, `quader_storage_copies{connection,state}`,
`quader_storage_connection_backlog_blobs`, `quader_storage_connection_backlog_bytes` and `quader_storage_connection_fill_ratio`; before the
first summary none of them has a series. `QuaderStorageCopyDamaged` reads `quader_storage_copies`, so a damaged copy shows in it with the
next summary, up to an hour after it was marked.

**The connections' list.** `Rows` reads, at the time of the request, every row of `storage_connections` with the registry's live replicas
(heartbeat younger than `system.heartbeat_stale_after`) that report an object-store view, how many of them configure the connection, how many
have its circuit open and whether one configures it without drain (`StorageConnectionsList`), and the storage keys by identifier
(`StorageConnectionKeys`, never the sealed value). `Row.State` derives R-STOR-051's state in the order of Q-STOR-372; `LocalOf` takes the
answering replica's position, endpoint, credential source, drain flag, scrub period and non-secret settings from its resolved elements;
`Views` joins the three with the latest summary and orders the answering replica's connections by position, then the others by id. The API
maps a view in [storage_connections_api.go](../../internal/api/v1/storage_connections_api.go) (`storageConnectionView`), through
`v1.StorageServices.Connections` and `.Summary`, which `storageAPI` fills ([wire_storage_scrub.go](../../internal/app/wire_storage_scrub.go)).
`GET /api/v1/system/info` lists the answering replica's connections (`objectStoreFacts` in [facts.go](../../internal/app/facts.go)).

**What a request costs.** The list is two reads: one statement over `storage_connections` (at most eight rows plus the retired ones) with
the registry's rows and two index lookups of the queue per connection, a check of one copy per connection (`blob_copies_key`), and the
storage keys; then the snapshot's one row. The page Settings › Storage reads it every 30 seconds while it is seen (R-UI-262).

**The overview.** `GET /api/v1/storage/overview` ([storage_overview_api.go](../../internal/api/v1/storage_overview_api.go)) reads the input
through `v1.StorageServices.Overview` (`storageOverview` in [wire_storage_summary.go](../../internal/app/wire_storage_summary.go)): the list
and the snapshot once (`ListWithLatest`), the folded totals (`Stored`, `StorageStoredNow`), and the answering replica's `min_copies` and
`download.verify`; the handler adds the scrub task's last and next run from the task list's own read (`taskViews`) and calls
`DeriveOverview`, a pure function that derives every tile's state by the table of R-STOR-107 (Q-STOR-505, Q-STOR-506). It counts over no
blob or copy at the request.

**Measured** once on generated rows (`hack/storage-summary-measure/`, run with
`test/integration/locked.sh go test -count=1 -tags integration,measure -timeout 30m -run Measure -v ./hack/storage-summary-measure/`; not a
test, it asserts nothing and runs in no pipeline): 1,000,000 live blobs of 1 to 5 KiB, 2,998,766 copy
rows on three connections, 315,000 queued gaps, a snapshot of 1.9 MB with 10,000 repositories; PostgreSQL 18.6 of the integration stack
(`work_mem` 4 MB) on the development machine, beside other builders' load; the median of three runs, 2026-11-26.

| Statement | Median | What it does |
|---|---|---|
| `StorageSummaryConnections` before Q-STOR-501 | 34.1 s (26.3 s in a first run) | one probe of `blob_copies_pkey` per present copy (2,996,923 probes), an external sort of 87 MB |
| `StorageSummaryConnections` grouped by the connection's row (a draft) | 5.8 s | sorts every copy (270 MB on disk) to group three rows |
| `StorageSummaryConnections` grouped by `connection_id` (kept) | 1.36 s | a parallel hash aggregate of three groups, no sort |
| `StorageSummaryCopies` joining every copy with its blob (a draft) | 7.5 s | a probe of `blobs_pkey` per copy |
| `StorageSummaryCopies` grouped by blob, the blobs joined after (kept) | 3.41 s | sorts the copies by blob (175 MB on disk in three workers), one hash join with the blobs |
| `StorageSummaryKeyCopies` | 0.28 s | unchanged |
| `StorageSummaryTotals` | 1.2 ms | unchanged |
| `StorageSummaryLatest` read and decoded (`GET /api/v1/storage/summary`) | 68 ms | the whole 1.9 MB |
| `StorageSummaryLatestFigures` read and decoded (the list and the overview) | 2.4 ms | the snapshot without `repositories` (Q-STOR-507) |
| `StorageConnectionsList` | 238 ms | the queue counted per connection on rows never vacuumed, so without an index-only scan; at 315,000 queued gaps it is the overview's largest read |
| `StorageConnectionKeys`, `StorageStoredNow` | 1.3 ms, 1.2 ms | |

The hourly run's statements together take about 5 s at this size, against about 34 s before. The generation took 110 s (the copy rows 93 s)
and the whole run 5 minutes.

## The history of the stored content (R-STOR-108 to R-STOR-110)

What went wrong is recorded where it happens, in three tables of migration 00151 ([database.md](database.md), ADR-315), and read for the
storage page by the operations of R-STOR-111 (below, "The reads of the history").

**Findings: the triggers.** A copy that becomes `missing` or `corrupt` opens a row of `storage_findings`, and the copy leaving that state
or its row going resolves it (`rewritten`, `found_again`, `superseded`, `deleted`); the triggers of `blob_copies` do both, whatever
statement changed the row (Q-STOR-510). The reader and the reason ride on the copy row: every mark goes through `markCopy` (or the
collector's twin in [sweep.go](../../internal/blob/sweep.go)) with a `blob.Damage`, which `SetBlobCopyState` writes into `damage_source`
and `damage_reason` in the same statement (Q-STOR-511). The sources and reasons per call site:

| Call site | Source | Reason |
|---|---|---|
| `Store.Open`, a whole read ([download.go](../../internal/blob/download.go), [sealedread.go](../../internal/blob/sealedread.go)) | `download` | `not_found`, `size` (Content-Length), `digest` (the verifying reader), or the format's reason |
| `Store.Open`, a ranged read | `read` | `not_found`, `size`, or the format's reason |
| the scrub's walk and its repair's sources ([scrub/scrub.go](../../internal/blob/scrub/scrub.go), [scrub/repair.go](../../internal/blob/scrub/repair.go)) | `scrub` | the evidence `readWhole` returns: `not_found`, `digest`, `size`, or the format's reason |
| the recheck ([scrub/recheck.go](../../internal/blob/scrub/recheck.go)) | `recheck` | as the scrub |
| a source of the reconciliation's copy ([reconcile/queue.go](../../internal/blob/reconcile/queue.go)) | `reconcile` | the `sourceError`'s reason |
| the drain's survivor ([reconcile/drain.go](../../internal/blob/reconcile/drain.go)) | `drain` | `not_found`, `size` |
| the orphan sweep's mark and a corrupt adoption ([sweep.go](../../internal/blob/sweep.go), `SweepAdoptCopy`) | `sweep` | `size` |
| any other statement (the restore's fix-up, a hand-written `UPDATE`) | `other` | the status |

A new reader that marks a copy passes a `Damage`; a new statement that writes a damaged state without one is recorded as `other`. A repair
that writes the object again moves `created_at` (`ScrubRecordWhole` with `rewritten`, the commit's and the reconciliation's
`PutBlobCopy`), so its finding is `rewritten`; a copy shown whole without a write is `found_again`.

**Intervals and counts: the recorder.** [wire_blob.go](../../internal/app/wire_blob.go) builds one `history.Recorder` per replica with a
blob store and starts it before the start checks: the guards get `WithGuardTransitions(rec.Circuit)`, the start check
`StartCheckOptions.Checked = rec.Checked`, the blob store's metrics `SetHistory(rec)` and the reconciliation's metrics too
([wire_storage_reconcile.go](../../internal/app/wire_storage_reconcile.go)). Every counter of the history is counted in the function that
counts its metric ([metrics.go](../../internal/blob/metrics.go): `fellOver`, `encryptedReadFailure`, `writeFellOver`, `uploadUnavailable`,
`readUnavailable`; `failure` of [reconcile/metrics.go](../../internal/blob/reconcile/metrics.go)), so a new kind is a constant of
`metrics.go`, a value of the check of `storage_counts.kind` and a call beside its metric. The recorder only changes memory in the request
path; its loop writes the counts as one upsert (`HistoryAddCounts`) and the intervals (`HistoryOpenEvent`, `HistoryUpdateEvent`) once a
minute and at once when an interval opens, and a last time at `Stop`. An interval ends after `history.Hysteresis` (60 s) of
reachability at the time the connection became reachable.

**The task.** [wire_storage_history.go](../../internal/app/wire_storage_history.go) registers `storage-history` (queue `maintenance`,
exclusive, `37 * * * *`); `history.RunTask` deletes and resolves in pages of 10,000 rows and stores what it did as the job's result.

**What it costs.** A statement per change of a copy's state (none per stamp of `verified_at`), one upsert and one update per open interval
per replica and minute, an insert per interval; the tables hold a few rows normally, and at most about 3.2 million findings, 8 × replicas ×
100 intervals a day and the counts of 400 days under a disaster (Q-STOR-516, an estimate).

**Tests.** Unit: `TestR_STOR_108_EveryMarkCarriesItsSourceAndReason`, `TestR_STOR_110_TheStoreCountsWhatItAbsorbed`,
`TestR_STOR_109_FailureCodesAndSteps`, `TestR_STOR_035_TheStoreAppliedEncryption` (`internal/blob`, `internal/blob/s3`),
`TestR_STOR_108_TheReconciliationsMarkNamesItsReason` (`internal/blob/reconcile`), `TestR_STOR_109_AnOutageIsOneInterval` and
`TestR_STOR_110_CountsAreFlushedPerHour` (`internal/blob/history`, a fake store and clock), the
marks in the scrub's and the encrypted reads' tests. Integration (`test/integration/blob/history_test.go`):
`TestR_STOR_108_AFindingFromMarkToRepair`, `TestR_STOR_110_TheRecordAgainstTheDatabase`, `TestR_STOR_110_TheTaskKeepsTheHistoryBounded`.

### The reads of the history (R-STOR-111)

| File | Responsibility |
|---|---|
| [history/period.go](../../internal/blob/history/period.go) | The five periods (`Periods`, `ParsePeriod`) and their window back from now |
| [history/read.go](../../internal/blob/history/read.go) | `ReadProblems` and `ReadCells` (the records of a period, folded by PostgreSQL per cell and per UTC day, the intervals as rows), `ListFindings` with the first three items per page (`DamagedBlobItems`), `Acknowledge` in the caller's transaction |
| [history/derive.go](../../internal/blob/history/derive.go) | `DeriveProblems` (intervals merged across replicas, a day of findings, a day of refusals; `Worse`, `Newer`) and `DeriveCells` (the union of the intervals per cell, the counts and findings per cell, the totals, the tones); pure |
| [storage_history_read.sql](../../internal/meta/postgres/queries/storage_history_read.sql) | The statements; times travel as seconds or microseconds since the epoch (R-ARCH-002) |
| [storage_history_api.go](../../internal/api/v1/storage_history_api.go) | `getStorageHistory`, `listStorageProblems` (paged in memory, Q-API-479), `listStorageFindings`, `acknowledgeStorageFinding` with its event |
| [summary/overview.go](../../internal/blob/summary/overview.go) | The overview's `problems` of a period from `DeriveProblems`, and `providerApplied` from `capabilities.sseApplied` |

The services are wired in `storageAPI` of [wire_storage_scrub.go](../../internal/app/wire_storage_scrub.go). A finding belongs to a period
while it was unresolved at the period's start or later; a cell takes an hourly count by the hour's start (Q-STOR-527). The derivation is the
only place a problem's rule lives: the overview, the list and the page's strips read it (Q-STOR-525). **Tests.** Unit:
`TestR_STOR_111_ThePeriods`, `TestR_STOR_111_TheProblemsOfAPeriod`, `TestR_STOR_111_TheCellsOfAPeriod` (`internal/blob/history`),
`TestR_STOR_111_TheWorstProblemOfThePeriod` (`internal/blob/summary`), `TestR_STOR_111_TheHistoryInTheAPI` (`internal/api/v1`, about 0.1 s).
Integration: `TestR_STOR_111_AScrubFindingAndAnOutageReachThePage` (`test/integration/blob/history_read_test.go`, about 1.4 s, two objects
of 1 KiB). **What a read costs** [estimate, not measured]: a handful of rows on a quiet installation; at worst the rows of the caps of the
period (H-2437).

## Tests

| Tier | Where | What it proves |
|---|---|---|
| unit | [internal/blob](../../internal/blob/), [s3](../../internal/blob/s3/), [blobtest](../../internal/blob/blobtest/) | key layout, spool admission and cleanup on every error path, single pass digests, the commit protocol and its branches against a fake database, multipart (threshold, parts, concurrency, abort, checksums), the breaker, verification, the mark of a missing object, its repair and its recheck once per interval (`TestDownloadVerification`, Q-STOR-151, Q-STOR-153), conformance logic, the SDK adapter against a fake endpoint (retries, error mapping, stall, credentials, metadata `TestR_STOR_062_TheAdapterCarriesObjectMetadata`, the object store's own encryption on every request that makes an object and on no other, per `sse_mode` `TestR_STOR_032_EveryWriteCarriesTheConnectionsEncryption`); with two in-memory stores, the fault hook and the fake database ([connections_test.go](../../internal/blob/connections_test.go)): the derivation (R-STOR-052), the commit's routing, fall-over and `min_copies` (R-STOR-053), the reads, their fall-over, marks, recheck and daily stamp (R-STOR-055), `Servable` and the metadata of `blobtest` (R-STOR-062), the start check with the marker and the capabilities and `AwaitConnections` (R-STOR-035, R-STOR-060) |
| unit | [internal/config](../../internal/config/storage_connections_test.go), [internal/app](../../internal/app/wire_blob_test.go) | the configuration table of R-STOR-050 and the files of a provisioner's Secret; the readiness of R-STOR-060 and the registry's object-store view |
| unit | [internal/blob/reconcile](../../internal/blob/reconcile/) | the streamed copy in one request and in parts, its digest and size checks, the source's and the target's failures; the server-side copy, its fall-back to streaming for the run and without the start check's word; the throttle; the journal pass with an object above an entry's bound; the gauges' series; the signal folding commits into one enqueue (about 0.3 s, objects of up to 2.5 KiB) |
| integration | [reconcile_test.go](../../test/integration/blob/reconcile_test.go) | PostgreSQL of the stack with in-memory stores: the catch-up after an open circuit without spent attempts, the fill of a connection added to twenty blobs, the drain with a blob only the first holds, an unverified survivor, the deletion pause, the event, the retirement, and the insert bound (about 3.7 s, four databases, at most twenty objects of 1 KiB) |
| integration | [connections_s3_test.go](../../test/integration/blob/connections_s3_test.go) | two real buckets of the stack's SeaweedFS: the routing, a server-side and a streamed copy between them, the metadata a cross-bucket copy keeps, a read that falls over and the reconciliation's repair (about 1.1 s, one database, three objects of 1 KiB) |
| unit | [internal/blob/scrub](../../internal/blob/scrub/scrub_test.go), [internal/api/v1](../../internal/api/v1/storage_damaged_api_test.go), [internal/app](../../internal/app/wire_storage_scrub_test.go) | the scrub with two or three in-memory stores, a fake ledger and a fake clock: a replaced copy marked and repaired, a deleted one with nothing to repair from, a store answering 503 that changes nothing, the throttle (4 KiB at 1 KiB/s take four seconds of the clock), the run's duration, a drain and an open circuit, a run named for one connection, the multipart repair, a read-back that does not match, a damaged source, a draining connection; a copy marked missing read again (whole again, still gone); the recheck; the list and the recheck over HTTP against the document; the audit event of a detection (R-STOR-027) |
| integration | [test/integration/blob](../../test/integration/blob/) | SeaweedFS conformance; the 100-upload race through four replicas; the race with deletes and collection; the collector killed or cancelled at random points; the drain; hand-over; `AS001`; the usage fold (counters after uploads, an overwrite and a delete against a recount; two loops and four callers on 50,000 and 40,000 deltas with the deadlock counter of the database; a deleted repository with unfolded deltas; a backlog of 25,000 under an interval of one hour); a table added by a newer release; pause, hold, dry run; checkpoint resume; the job handler; verification of a corrupted object; the records of the connections against PostgreSQL with in-memory stores ([connections_test.go](../../test/integration/blob/connections_test.go): fixed properties, detached, forget, the bind of the migration's row, the copy and queue rows of a commit and their drop, R-STOR-051, R-STOR-052); the scrub against PostgreSQL with in-memory stores ([scrub_test.go](../../test/integration/blob/scrub_test.go): the repair and its record, a missing blob listed and healed by an upload, the order of the due copies, the overdue gauge, a copy marked missing a day ago read again, the recheck and a stale identity, R-STOR-027); collection per copy with two in-memory stores behind guards ([gc_copies_test.go](../../test/integration/blob/gc_copies_test.go): both copies collected, the release on an open circuit with an upload of the same content meanwhile and the sweep afterwards, a delete of unknown outcome finished by the next run while the reconciliation and the scrub pass over the copy it claimed, every circuit open, the session step per connection; R-STOR-057, R-STOR-054); the released copies
([gc_released_test.go](../../test/integration/blob/gc_released_test.go): the close's run deletes one without the sweep, a refusal keeps
the record and is tried once per run, content live again keeps its object, `forget-connection` lists the leftover; R-STOR-057, R-STOR-051); the orphan sweep ([sweep_test.go](../../test/integration/blob/sweep_test.go): dry run and removal after `min_age`, a foreign name, the adoption and none on a draining connection, a corrupt copy confirmed by a second look, the resume at `7f`, an open circuit, a foreign marker, the deletion pause, the staging step; R-STOR-026) |
| unit | [internal/blob](../../internal/blob/sweep_test.go), [internal/api/v1](../../internal/api/v1/services_test.go) | the orphan sweep's parameters and their `422`, the refusal of a `minAge` at the bound, the shape of its result and of `copiesReleased` (R-STOR-026, R-STOR-057) |
| unit | [internal/uploads](../../internal/uploads/connections_test.go) | sessions on their connection with two in-memory stores behind guards and the commit protocol over rows in memory: the first connection recorded, parts and tails there only, the content object there and a queue row for the second; a `503` with `Retry-After` while the connection fails and the same session finishing after it; the move of a session that has written nothing; a start while the first is not writable (R-STOR-054) |
| integration | [test/integration/uploads](../../test/integration/uploads/uploads_test.go) | the sweep's staging step against the stack's bucket, with a clock ahead of the maximum ages (`TestR_STOR_026_TheSweepRemovesWhatNoSessionStandsForInTheBucket`) |
| unit | [internal/blob/summary](../../internal/blob/summary/summary_test.go), [internal/api/v1](../../internal/api/v1/storage_connections_api_test.go) | the summary's figures from rows (a virtual repository without items, the ratios, the backlog and the fill, the copies per blob and below the target, the sole bytes, no `quota`), the states of a connection, the list's order and join, the gauges' series; the connections and the summary over HTTP against the document (order, states, figures, the additions of R-STOR-106, no secret or file path, `403`, `404`, `503`) |
| unit | [overview_test.go](../../internal/blob/summary/overview_test.go), [storage_overview_api_test.go](../../internal/api/v1/storage_overview_api_test.go) | every state of every tile of the overview from views built in memory, its figures; the operation against the document, `403`, `503`, `500`, no address, path or secret (R-STOR-107; about 0.1 s) |
| integration | [summary_test.go](../../test/integration/blob/summary_test.go) | the task against PostgreSQL: six blobs, three connections, items, a trashed item, the queue and the registry written by SQL, no object; every figure of the summary, the copies per blob and the list's states (about 0.4 s, one database); `TestR_STOR_106_TheCopiesInFigures`: three blobs of 1 KiB on a plain and an encrypted connection with two storage keys, the copies per blob, the sole bytes, the copies in the format, the list's additions and the folded totals (about 0.8 s, one database) |

`make test` runs the unit tier, `make test-integration` the integration tier (`QUADER_TEST_BLOB_RACE_SECONDS` stretches the race test from 15 s to a soak run). The
unit fake (`fakedb_test.go`) simulates only the table operations the commit protocol and the download path use; the real locking
behavior is what the integration tier checks, with the collector's reference check mutated away to see the tests fail.

`QUADER_TEST_PG_POOLED=1` runs the blob and the coordination integration suites with the main pool through PgBouncer in transaction mode
(`testenv.PgPooled`; `testenv.ThroughPgBouncer` sets the role defaults of R-HA-014 and the control host).

An object-store response without `Content-Length` has `object.Info.Size == -1` (unknown), never 0: the early size check
of a download is skipped and the digest at the end of the body decides. A caller's own deadline ending a store call
(`context.DeadlineExceeded` that is not a transient `StoreError`) is no answer for the circuit breaker.

## Several connections: the build plan

Stage 1 of the owner's topic on the stored content ([storage.md](../spec/storage.md#several-object-store-connections) R-STOR-050 to
R-STOR-063, R-STOR-026, R-STOR-027; [ha-and-helm.md](../spec/ha-and-helm.md) R-HA-072; [backup-and-restore.md](../spec/backup-and-restore.md)
R-BAK-030; [api-and-ui.md](../spec/api-and-ui.md) R-UI-196, R-UI-197;
[ADR-239](../decisions.md#adr-239--several-object-store-connections-every-blob-on-every-connection-a-row-per-copy-one-reconciliation-and-a-scrub-per-copy)).
The sections above describe what is built: packages A to F. The build came in six packages; each is a whole feature for one
builder, the directories (or, inside `internal/app` and `internal/api/v1`, the files) of packages that run at the same time are disjoint,
and at most four run at once. Package A left the hooks of B, C and D in [wire_storage_sweep.go](../../internal/app/wire_storage_sweep.go),
[wire_storage_reconcile.go](../../internal/app/wire_storage_reconcile.go) and [wire_storage_scrub.go](../../internal/app/wire_storage_scrub.go):
`register<X>(r *jobs.Registry)`, called by `jobRegistry`, and `wire<X>(ctx, blobArea) error`, called at the end of `wireBlob`; packages C
and D filled those of the reconciliation and the scrub. B's registers the kind and the task `orphan-sweep`; its `wire` has nothing to
build, the sweep runs on the collector of `wireBlob`.

| Package | After | What it builds | Owns |
|---|---|---|---|
| **A · Connections and copies** (built) | — | The configuration (`storage.connections`, `storage.object_store`, `storage.replication`, `storage.reconcile`, `storage.scrub`; `storage.s3` removed) and its validation (R-STOR-050); one client and one guard per connection, the ordered set with its naming function and `Servable` (R-STOR-062); object metadata on the interface, the S3 adapter and `blobtest`; the migrations (`storage_connections`, `blob_copies`, `blob_copy_queue`, `revocation_outbox_shipped`, `upload_sessions.connection_id`; `deep_checked_at` and `blobs_check` dropped); the commit writing copy rows and queue rows (R-STOR-053); reads over the copies (R-STOR-055); the fixed properties, the marker and `forget-connection` (R-STOR-051); the start check and the conformance check per connection with the capabilities (R-STOR-035); the breaker, the metrics with `connection`, readiness and the replica registry's object-store view (R-STOR-060); every size check on `stored_size`; empty registration files for B, C and D in `internal/app` | `internal/config`, `internal/blob` (all files but `gc*.go` and the new packages of B to D), `internal/blob/s3`, `internal/blob/blobtest`, `internal/meta/postgres/migrations` and `queries`, `internal/app/wire_blob.go`, `internal/app/wire_jobs.go`, `internal/cluster/replica_registry.go`, `cmd/quader/admin_storage.go` (`check`) |
| **B · Sessions, collection, orphan sweep** (built) | A | Sessions on their connection (R-STOR-054); collection per copy with the release (R-STOR-057); the orphan sweep per connection with the adoption, the marker's check and the staging step (R-STOR-026); decisions Q-STOR-260 to Q-STOR-264 | `internal/uploads`, `internal/blob/gc.go`, `gc_uploads.go`, `gcjob.go`, `internal/blob/sweep.go` (new), `internal/app/wire_storage_sweep.go`, `test/integration/blob/gc_*`, `sweep_test.go` |
| **C · Reconciliation** (built) | A | The job with queue, pass, server-side and streamed copies, insert bound, drain, retire, journal pass and its metrics (R-STOR-056); the integration case against two real buckets (R-STOR-063) | `internal/blob/reconcile/` (new), `internal/app/wire_storage_reconcile.go`, `test/integration/blob/reconcile_test.go`, `connections_s3_test.go` |
| **D · Scrub, damaged blobs, operator commands** (built, [above](#the-scrub-r-stor-027)) | A | The scrub per copy with repair (R-STOR-027); the damaged-blobs API with its two scopes; `admin storage verify` and `restore-versions` per connection (R-STOR-058); the renames that make R-STOR-027's evidence true (Q-STOR-240) | `internal/blob/scrub/` (new), `internal/blob/verify`, `internal/blob/restoreversions`, `internal/app/wire_storage_scrub.go`, `internal/api/v1` (the damaged-blobs files and their paths in `openapi.yaml`), `cmd/quader/admin_storage*.go` (but `check`), `cmd/quader/admin_restoreversions.go`, the five test files that name R-STOR-027, `docs/coverage/implemented.txt`, `test/integration/storageverify` |
| **E · Chart, backup and restore, journal** (built) | A | The chart's list and Secrets with the refusals and the alerts (R-HA-072, R-HA-045); the backup reading one copy per blob and the restore into the first connection with its fix-up (R-BAK-030), `backup.source.connections` and the journal credentials file of one element per connection in the binary and the chart, the platform check per connection (R-HA-023); the journal shipped per connection through the guards and replayed from every connection (R-STOR-059); the development profile and the integration stack's `QUADER_STORAGE_CONNECTIONS` ([backup.md](backup.md)) | `deploy/helm/quader`, `test/chart`, `deploy/dev`, `test/integration/testenv`, `internal/backup`, `internal/journal`, `internal/app/wire_journal.go`, `internal/app/wire_backup_check.go`, `cmd/quader/backup_*.go`, `admin_postrestore.go`, `admin_backupcheck.go`, `test/integration/backup` |
| **F · The surface and the manual** (built, [above](#the-storage-summary-and-the-connections-list-r-stor-028-r-stor-061)) | C, D | The connections' API and the system information (R-STOR-061); the storage summary per connection (R-STOR-028); the tab **Storage** and the dashboard's lines (R-UI-196, R-UI-197), rendered under rule 11; the operator manual, the README and the developer pages that describe a running installation (configuration, installation, backup and restore, TLS, the runbook, the chart, the local profile, observability, and this page's sections above) | `internal/api/v1` (the connections' files and paths), the storage summary's task, `web/src/app/features/system`, `docs/manual`, `README.md`, `docs/developer` |

The tests and their cost are R-STOR-063's table (about 30 s added to CI, nothing per format, no end-to-end leg). Nothing of it needs the
owner's provider; what only its real bucket can show is a run of `quader admin storage check` against it, which stays not verified until
someone runs it.

Stage 2, the encryption of stored content per connection, has its own build plan, which starts its packages after the packages of this
table named there: [stored-content-encryption.md](stored-content-encryption.md).
