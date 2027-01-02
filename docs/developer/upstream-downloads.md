# Downloads from upstreams

The overview of what Quader loads from the upstreams of its remote repositories: the running downloads with their progress and speed,
and the last 100 finished with their duration and average speed ([operations-and-observability.md](../spec/operations-and-observability.md)
R-OPS-049 to R-OPS-053, [ADR-279](../decisions.md#adr-279--administrators-see-the-downloads-from-upstreams-live-and-the-last-100-finished)).
A download is the unit a person asked for, an image, a version's package, a queue row's run, never one of its files
([ADR-295](../decisions.md#adr-295--a-download-is-the-unit-a-person-asked-for-not-one-of-its-files), the owner's rule of 2026-11-26).
The security view is [security/upstream-downloads.md](../security/upstream-downloads.md). Status: the backend and the API are built (T-26
package A), and so are the top bar's button and its panel (T-26 package B, [api-and-ui.md](../spec/api-and-ui.md) R-UI-210 to
R-UI-212), which read the schemas named below through `web/src/app/api/upstream-downloads-api.ts`.

## What has to be in your head first

- **Units, not files.** The engine reports files; the tracker joins the files of one key into a unit, and every list, count, metric and
  row of this page is one of units. The key is set once, at a file's begin, by `proxy.unitOf` from the cause (a queue row's run, a mirror
  pass's job and version, the database task's run) and, for a client's file, the format's `Descriptor.DownloadUnit` (R-OPS-049's tables).
- **One hook.** A file of a download is the body of an artifact after a success answer: `fetcher.artifact` in
  [artifact.go](../../internal/proxy/artifact.go) begins it after `admitBody` and ends it with the fetch's result. A metadata document goes
  through `fetcher.metadata`, a hit never reaches the fetch, a request that waits for another one's flight reaches no fetch of its own, a
  `HEAD` goes through `Engine.head`: none of them is a download, and none of them needs a check of its own.
- **The engine does not know PostgreSQL.** `proxy.DownloadTracker` ([downloads.go](../../internal/proxy/downloads.go)) is a port, like
  `proxy.ClientFailures`; the architecture test forbids `internal/proxy` to import `internal/fills`.
- **Writes grow with the replicas, not with the downloads.** A fetch adds its bytes to an atomic counter; the publisher writes one row per
  replica every `proxy.upstream_downloads.publish_interval` (2 s), whatever the number of downloads (Q-OPS-420).
- **Nothing lives in Valkey.** Both tables are PostgreSQL, export class `transient`.

## The package map

| File | Responsibility |
|---|---|
| [internal/proxy/downloads.go](../../internal/proxy/downloads.go) | The port (`DownloadTracker` with `Hold` and `Waits`, `DownloadHold`, `DownloadStart`, `DownloadCause`, `Download`), the origins, `DownloadUnit` and `UnitLinger`, `Request.download` (the facts and the unit's key), `beginDownload` (the counted body), `unitOf` (the key of R-OPS-049's table), `Engine.Downloads`, `downloadOutcome` (a fetch's result to `completed`, `cancelled`, `failed` with the class and code of `proxy.Describe`) |
| [internal/proxy/artifact.go](../../internal/proxy/artifact.go) | `fetcher.artifact`: begin after `admitBody`, `artifactBody`, end with its result |
| [internal/proxy/types.go](../../internal/proxy/types.go), [engine.go](../../internal/proxy/engine.go) | `Request.Cause` (nil is a client's), `Request.Unit` (the format's declaration, set by the host), `Options.Downloads` (nil sees none) |
| [internal/formathost/remote.go](../../internal/formathost/remote.go), [virtual_remotes.go](../../internal/formathost/virtual_remotes.go) | `downloadUnitOf`: the format's `Descriptor.DownloadUnit` on every engine request |
| [internal/formathost/mirror_host.go](../../internal/formathost/mirror_host.go) | `filler.origin`, `backgroundFacts.cause` (set by `apply` on every background request: a queue row's facts and key, a pass's job and the version of `discover.ForVersion`, the database task's run), `passUpstream.queue`; `Fill` marks the item's version |
| [internal/formathost/background_download.go](../../internal/formathost/background_download.go) | `queueCause` and `queueUnit`: a row's run hands its origin, id, version, starter and key to `downloadUpstream`; `RunDownload` holds the run's unit (`holdUnit`), names its files with their sizes (`Expect`), settles the stored and refused ones and fails the unit with the run's failure; `turnWaits` shows a wait for the pace on the unit and keeps what the run waits for, for a run that is stopped meanwhile (Q-CUR-94110) |
| [internal/mirror/discover/discover.go](../../internal/mirror/discover/discover.go), [internal/formats/oci/mirror_plan.go](../../internal/formats/oci/mirror_plan.go) | `ForVersion`, `VersionOf`: what a format reads for one version of its plan (an OCI tag's child manifests) belongs to that version's download |
| [internal/fills/types.go](../../internal/fills/types.go) | The bounds (200 per replica, 100 finished, 3 and 10 intervals, 30 s, `MergeGap` 10 s), the outcomes, `Entry` (a unit in the live row's JSON), `Finished` (a row of the finished table: a unit of one replica), `View` (what the API reads), `Interrupted` |
| [internal/fills/tracker.go](../../internal/fills/tracker.go) | `Tracker`: the running units by key with their files (`part`), the counting reader, the holds (`Hold`, `Expect`, `Settle`, `Fail`, `Release`), the waits for a turn (`Waits`), the linger, a unit's total and outcome, the buffer of ended units (the newest 100), `snapshot` and `requeue` |
| [internal/fills/merge.go](../../internal/fills/merge.go) | `Merge`: the read's records joined into units (a key of work whatever the time between them, a client's key by `MergeGap`), the sums, the outcome's rank, the newest 100 |
| [internal/fills/window.go](../../internal/fills/window.go) | The speed over 10 s from the samples of the publications (Q-OPS-421) |
| [internal/fills/publisher.go](../../internal/fills/publisher.go) | `Publisher`, a component: the loop of `Tick`, the versions of the pulls it has not resolved (`Resolver`, at most 50 a publication), the sweep at most every 30 s, `Flush` in the close step, the failure count and its warning once a minute |
| [internal/formatdata/oci/store_downloads.go](../../internal/formatdata/oci/store_downloads.go) | `DownloadVersions` (statement `OCIDownloadVersions`): the tag or digest of an image a file belongs to, the publisher's `Resolver` (`imageVersions` in the wiring) |
| [internal/fills/store_pg.go](../../internal/fills/store_pg.go) | `Store`: `Publish` (upsert or delete of the live row, insert and trim of the finished rows, one transaction), `Sweep`, `ReadUpstreamDownloads` (the live rows with their age, the newest 100, the names by id, and `Limited`: the download queues an upstream's rate limit holds, from `remote_download_limits`, remote-curation.md Q-CUR-176) |
| [internal/fills/metrics.go](../../internal/fills/metrics.go) | The four families of R-OPS-052, the label `repo` capped by R-OPS-007, `Tracker.Forget` |
| [internal/meta/postgres/migrations/00118_upstream_downloads.sql](../../internal/meta/postgres/migrations/00118_upstream_downloads.sql), [00140_upstream_download_units.sql](../../internal/meta/postgres/migrations/00140_upstream_download_units.sql), [queries/upstream_downloads.sql](../../internal/meta/postgres/queries/upstream_downloads.sql), [tables_upstream_downloads.go](../../internal/meta/postgres/tables_upstream_downloads.go) | The two tables (00140: the unit's key, its files and the failed file), their statements (rows cross as JSON text, so the package needs no driver types; the trim and the read by unit) and their export class |
| [internal/app/wire_upstream_downloads.go](../../internal/app/wire_upstream_downloads.go) | The area `upstream_downloads`: one tracker and one publisher per process, the store |
| [internal/api/v1/upstream_downloads_api.go](../../internal/api/v1/upstream_downloads_api.go) | The two handlers over the port `UpstreamDownloadReader`: `fills.Merge`, then the names, `parts` and `failure.path`; `downloadNamer` asks each listed repository's format once for the names of its versions (`refs`, `committedAt`, Q-UI-128010), the summary for none; `panelReaders` decides per repository who reads a failure's details and who caused the download |

## The life of one download

1. **A file begins.** `fetcher.artifact` admits the body, then `beginDownload` hands the tracker the facts: the repository's id, name and
   format, the request's package and version (the cause's version when the request has none: a queue row's, a mirror item's), the path,
   the announced length or -1, the cause (`Request.Cause`, or a client's with `Caller.Principal`) and, from `unitOf`, the unit's key,
   whether it is open (a client's or a mirror pass's image: it lingers and has no total) and whether its version is to be resolved.
2. **It joins its unit.** The tracker finds the running unit of the key or begins one (a UUIDv7; a file without a key is a unit of its
   own, `p|<id>`); the unit takes the first version a file names and the hold of its key, if a queue row's run took one. The file's body
   is wrapped.
3. **Reads.** Every read of the body adds its bytes to the file's atomic counter and to `quader_remote_upstream_download_bytes_total`;
   the counted reader sits under the size limit and the charge of the download limits, so the bytes are those read before the spool.
4. **A file ends.** `endDownload` maps the fetch's result: `stored` is `completed` (a duplicate flight that found it stored too); a fetch
   whose context ended (a pre-emption, a cancelled job, the shutdown) or that reports `ErrPreempted` is `cancelled`; every other result is
   `failed` with the whole failure of `Describe` (class, code, step, side, sentence), bounded by `Fit`; an empty result (the body went to its client unstored) is `failed` with the class `storage`
   and the code `object_store_unavailable`. The file leaves the unit's running set; its bytes stay the unit's.
5. **The unit ends** when no file of it runs, no hold holds it and, for an open unit, `proxy.UnitLinger` (5 s) passed since its last
   file (the publication's snapshot ends those). Its outcome is the run's failure if the run failed it, else failed by the newest attempt
   of a file that failed (with that file's path), else cancelled, else completed; its total is what the hold named, else none for an open
   unit, else the sum of its files' lengths. It joins the buffer of ended units.
6. **A queue row's run** (`RunDownload`) takes `Hold("q|<row>|<job>")` before it plans, names the files of the content with their sizes
   (`Expect`) after it, settles each file it finds stored or refused (`Settle`), fails the unit with the run's failure (`Fail`) and
   releases it at its end: the unit runs between its files, its bar has the named total, and a run that fetched nothing shows nowhere.
   A file that goes on from a cut fill's stage begins with `DownloadStart.Resumed`; the unit keeps it in `resumed`, apart from `bytes`, and
   once per path, so a file cut twice counts nothing twice. `Restarted` is why a stage was dropped.
   While the run or a further exchange of one of its fetches waits for its turn under the remote's pace, `Waits` says until when, by the
   unit's key. A publication shows it while no file of the unit runs (`Entry.WaitsUntil`). Before the run's first file there is no unit: the
   snapshot makes the entry from the hold (`unbegun`), with no file and the ID the unit then keeps.
7. **Publication.** `Publisher.Tick` takes a snapshot: the lingers that passed end, every running unit is sampled, the 200 that run longest
   go into the live row as JSON with their key, files, bytes, speed and elapsed milliseconds, the rest are counted in `omitted`. The
   versions of the pulls not yet resolved are asked of the `Resolver` in one statement. The replica's own speed goes into `bytes_per_second`. With something running the row is upserted; when
   the last unit ended it stays, without a download, until the replica's speed is 0 (about 10 s) and is then deleted; with nothing running and no row nothing is written. The ended units are inserted
   (`ON CONFLICT (id) DO UPDATE`) and the table is trimmed to the rows of the newest 100 units, in the same transaction. A publication that
   fails hands its ended units back to the buffer.
8. **The read.** `Store.ReadUpstreamDownloads` reads PostgreSQL's clock, every live row with its age on that clock, the rows of the newest
   100 units (at most 1,000), the queues an upstream's rate limit holds (`UpstreamDownloadLimited`: at most 100 rows of
   `remote_download_limits` whose time lies ahead, each with an index count of its waiting rows, the repository's name and its upstream URL,
   which the handler turns into the preset's name or the host, `waiting` of the answer) and the names of the repositories (project, key,
   format) and principals (not `anonymous`, not `authenticated`) they name. `fills.Merge` leaves out a row older than three intervals,
   adds the age to the elapsed time, joins the records of one key (a client's key while the next begins within `MergeGap` of the end of
   the ones before), leaves the outcome of a record that a later one continues out (`continued`, `shares`: its bytes count once), sums bytes, files, totals and speeds, ranks the outcomes, orders the running units by their begin and keeps the newest
   100 finished; the handler leaves out a unit whose repository is gone (it still counts in `runningCount`).

## Speed and the samples

`window.speed` keeps one sample per publication. The base of the speed is the newest sample at or before 10 s ago, so the window is
between 10 s and 10 s plus one interval; before 10 s have passed it is the begin; in the first second there is no speed. A download that
stalls for 10 s reads 0. The tracker keeps one window more over every byte of the replica, whatever its unit (`Snapshot.Speed`,
[Q-OPS-503](../spec/operations-and-observability.md#q-ops-503--a-replicas-speed-is-counted-once-for-all-its-downloads-and-published-with-them)):
downloads shorter than a publication and those beyond the 200 count there. The section **Workers** of System status shows it. Samples older than the base are dropped, so a download holds about 7 samples at the default interval.

## A replica that dies

Every publisher sweeps at most every 30 s: in one transaction `UpstreamDownloadSweep` deletes the live rows older than 10 intervals (at
least 30 s) and returns them, and `Interrupted` makes their downloads finished rows of the outcome `interrupted`, ended at the row's last
write with that write's bytes and elapsed time; `ON CONFLICT (id) DO NOTHING` never replaces a recorded end. A replica that only stalled
and later ends the download writes its end over the interrupted row, which has the same id (H-1845). The downloads a swept row left out
of its 200 get no end.

## Wiring per role

- Every serving role (`api`, `packages`, `worker`, `web`, `all`) builds the area `upstream_downloads` (it is in the common column of the
  role table): one tracker, one publisher started as a component, and the store. The engines of the process share the tracker: the
  client engine of `packages`, `web` and `all` (`wire_proxy_engine.go`) and the background engine of `worker`, `api`, `web` and `all`
  (`mirrorHostBuilder.buildEngine` in `wire_mirror_host.go`). The engine of `api` only lends the upstream catalogue its upstream, so its
  tracker stays empty and its publisher only sweeps.
- The management API of every listener reads the store (`app.go`, the `v1.Options` of each endpoint); its handlers are registered on
  every role that serves `/api/v1`.
- The publisher's `Flush` runs in the close step of the shutdown (R-ARCH-024 step 6), after the engines cancelled their fetches: it writes
  their ends and deletes the live row.

## Configuration, metrics, logs

- `proxy.upstream_downloads.publish_interval` (2 s, 1 s to 30 s, [outbound.go](../../internal/config/outbound.go)); the 100 are fixed.
- `quader_remote_upstream_downloads_running`, `quader_remote_upstream_downloads_total{repo,outcome}`,
  `quader_remote_upstream_download_bytes_total{repo}`, `quader_upstream_downloads_publish_failures_total`.
- A failed publication logs `publishing the downloads from upstreams failed` at warning, at most once a minute; a sweep that ended rows
  logs at info. The component's log field is `upstream-downloads`.

## Tests and what they cost

| Tier | Test | Data | Time |
|---|---|---|---|
| Unit | `internal/fills` `TestR_OPS_050_TheSpeedOfARunningDownload`, `TestR_OPS_050_APublicationWritesWhatRunsAndWhatEnded`, `TestR_OPS_051_AStaleLiveRowEndsInterrupted`, `TestR_OPS_049_AFinishedDownloadKeepsOnlyWhatItCanStore` (a fake clock and sink) | none | ~0.1 s |
| Unit | `internal/fills` `TestR_OPS_049_TheFilesOfOneKeyAreOneDownload` (a pull of 31 layers, the linger, a failed layer, a version's two files), `TestR_OPS_049_AQueueRowsRunIsOneDownload` (the hold, the named total, the run's failure, a run that fetched nothing), `TestR_OPS_049_APullsVersionIsResolvedByThePublication`, `TestR_OPS_049_TheReadMergesTheRecordsOfOneUnit` (two replicas, `MergeGap`, the outcome's rank, the newest 100) | a few hundred bytes | ~5 ms |
| Unit | `internal/fills` `TestR_OPS_049_AUnitSaysUntilWhenItWaitsForItsTurn`, `TestR_OPS_049_TheReadKeepsTheLaterWait`; `internal/proxy` `TestR_REPO_3270_TheDownloadOfAWaitingRequestSaysUntilWhen`; `internal/formathost` `TestR_CUR_011_ARunSaysThatItWaitsForItsTurn` | bytes | ms |
| Unit | `internal/proxy` `TestR_OPS_049_TheEngineReportsEachArtifactBody` (the begin, the unit's key of every cause and format, the counted body, every outcome) | 64 KiB | ms |
| Unit | `internal/formathost` `TestR_OPS_049_TheCauseOfABackgroundFill` (with the keys) | none | ms |
| Unit | `internal/formats` `TestR_OPS_053_RegisterRefusesARemoteFormatThatDoesNotSayWhatADownloadIs`, `internal/formats/all` `TestR_OPS_053_EveryRemoteFormatDeclaresWhatOneDownloadIs` | none | ms |
| Unit | `internal/api/v1` `TestR_OPS_052_TheDownloadsFromUpstreams` (seven callers on both operations, the shape, freshness, elapsed, gone repository and principal, the queues a limit holds with the upstream's name, a pull two replicas served as one download, the failed file); `TestR_OPS_052_R_CUR_012_TheTopBarNamesWhomTheQueueNames` (five callers, the person as the queue tells it) | in-memory view | ~0.3 s |
| Integration | area `proxy` `TestR_OPS_050_TwoReplicasShowOneRunningDownload`: the engine's path of R-OPS-049 (three concurrent misses are one file, a hit, a `HEAD`, a `404` and a document none, no length, a digest mismatch), a held 64 KiB artifact read by another replica, the trim of 101, the sweep and its replacement, the trim per unit (a unit of three replicas' rows among 100) and its merge, the cascade | one 64 KiB artifact, ~210 tiny rows | ~3 s |
| Integration | area `ociremote` `TestR_OPS_049_AnImageIsOneDownload`: a client's pull of the stub's `acme/b:1.0` (an index of two platforms, each with an attestation manifest) is one download named `1.0` with every file and no total, a download ahead of the tag one whose total is reached, both read on a replica of the role `api` | the stub's image, a few KiB | ~10 s (the 5 s linger, an interval of 1 s) |

The engine's path is tested in the integration area because the unit tier of `internal/proxy` has no item store; the mapping of every
result and the key of every cause are unit tests. No format's client and no e2e set: the hook sits in the engine every format shares, and
a format adds one row to `TestR_OPS_053_EveryRemoteFormatDeclaresWhatOneDownloadIs`. The OCI case is the one whose unit is resolved after
the begin (an image's blobs name no tag), so it is the one integration case of a format.

## The write load, measured

Measured once on 2026-11-25 at 06:30, a measurement and not a test, repeated by

```shell
QUADER_TEST_MEASURE_UPSTREAM_DOWNLOADS=4x500 test/integration/run.sh -run TestMeasureTheWriteLoadOfTheDownloadOverview -v ./test/integration/proxy/
```

([upstream_downloads_load_test.go](../../test/integration/proxy/upstream_downloads_load_test.go); without the variable it is skipped). The set-up:
instance 1 of the integration stack (PostgreSQL 18 in its container, the stack's SeaweedFS), the development host of 20 cores at a load average
of 10 rising to 20 during the run (two other builders), two in-process replicas of the area `proxy` on one upstream stub: one without the
overview (no tracker: the engine's path before T-26, `beginDownload` returns at once) and one with its tracker and its publisher at the default
interval of 2 s, a remote repository each. The reference load of [R-ARCH-027](../spec/architecture.md#r-arch-027--performance-targets) names no
rate of misses; P-10 asks 500 concurrent transfers of a replica. The run takes both ends: 2,000 misses of distinct 1 KiB artifacts per replica,
32 at a time, in four rounds alternating the two replicas, and then 300 downloads held open at once (64 KiB each, 1 KiB every 100 ms).

| What | Without the overview | With it |
|---|---|---|
| 2,000 misses, 32 at a time | 6.0 s, 333 a second | 5.6 s, 360 a second |
| A miss's latency, p50 / p95 / p99 | 85 / 126 / 374 ms | 84 / 117 / 160 ms |
| WAL per miss (the instance's `pg_current_wal_lsn`, the fill's own rows included) | 4,083 B | 3,715 B |

The overview costs a fetch nothing that shows above the host's noise: its path is a map entry and an atomic addition per read, and no statement
runs on it (the p99 without the overview is the one round whose first fetches warmed the replica). What it writes runs on its own loop:

- **Statements.** Over the 4,000 misses the publisher wrote 6 publications: 3 upserts of the live row, 2 deletes of it, 5 inserts of ended
  downloads with their trims, 1 sweep; at most 32 downloads ran in one publication. That is at most three statements (and the transaction's
  `BEGIN` and `COMMIT`) per replica every 2 s, whatever the number of downloads: Q-OPS-420's bound holds.
- **Rows.** A publication writes at most the newest 100 ended downloads (`keepNewest`): of the 2,000 misses of the replica with the overview,
  500 ended rows were written, 0.25 per miss. At 360 misses a second the list shows the last 100 of the last two seconds.
- **WAL of one publication**, measured alone (50 of each in a row, no fetch beside them): an upsert of a full live row of 200 downloads
  22,540 B; an insert of 100 ended downloads with the trim 56,008 B (560 B a row). A replica that keeps 200 downloads running and ends 100
  every 2 s writes about 39 KB of WAL a second, the most the overview can write per replica; at 360 misses a second the fills' own WAL is
  about 1.3 MB a second, so the overview's share at that bound is about 3 %.
- **The live row.** With 300 downloads held open, the row holds 200 (56 counted in `omitted` at the moment read): 48,987 B of JSON text,
  10,636 B stored (`pg_column_size`, compressed in TOAST), not the "about 100 KiB" estimated before. Every one of its 55 updates was HOT.
- **The tables' size.** After the run `upstream_download_finished` held its 100 rows in 200 KiB, and after the 50 inserts of 100 rows in a
  row 1,608 KiB with 5,300 dead rows: the trim deletes as many rows as the insert adds, and autovacuum (one run in the measurement) gives the
  space back. At the most a replica writes, 3,000 dead rows a minute, about 1.5 MiB between two runs of autovacuum at its default naptime of a
  minute. `upstream_download_live` held one row in 1,192 KiB after the 55 upserts (old TOAST chunks of the JSON until autovacuum).

Nothing is repaired: no statement runs per chunk or per fetch, both tables are bounded (200 entries per replica, 100 rows), and the indexes
serve the trim and the list. Q-OPS-420's revisit condition (the writes among PostgreSQL's top statements) is not met. Not measured: the
same on PostgreSQL of the reference environment and through PgBouncer, and with five replicas publishing at once (the bound multiplies by the
replicas, five at most about 200 KB of WAL a second).
