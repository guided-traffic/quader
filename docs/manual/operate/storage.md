# Storage

See whether every blob survives the loss of a store, what Quader encrypts, how stored data are checked and what went wrong.

The connections are configuration, `config.storage.connections` ([Configuration keys](../reference/configuration.md#storage)); the page
shows them and changes none. Its acts (**Count now**, **Run the reconciliation now**, **Scrub now**, **Check again**, **Acknowledge**)
delete nothing and are audited; **Resume deletions** ends a [deletion pause](#deletions-paused). Adding, draining and removing a
connection: [Maintenance](maintenance.md#object-store-connections). **Trash**: [Trash can](../use/trash-can.md#settings-and-the-whole-installation).

## The summary

**Who:** `settings:read` (admin, security-admin, auditor) reads; `settings:write` (admin) runs the page's acts
**Where:** **Admin area › Settings › Storage**

![Storage: the summary tiles for connections, availability, encryption, integrity, problems and the stored bytes](../shots/storage-summary.light.webp)

| Tile | States, best first |
|---|---|
| **Connections** | **Healthy**, **Degraded** (one unreachable on some replica, or detached), **Unreachable** |
| **Availability** | **Redundant** (every blob on every connection), **Catching up**, **At risk** (blobs on one connection while another is out), **One store** |
| **Encryption** | **Encrypted** (by Quader on every connection), **Partly**, **Provider only** (server-side encryption), **Off** |
| **Integrity** | **Verified**, **Checking**, **Behind**, **Repairing**, **Damaged** (a blob without a whole copy) |
| **Problems** | **None**, **Resolved**, **Open**, **Ongoing**, over the period chosen beside the title (24 hours to a year, 30 days unless chosen) |
| **Stored** | The stored bytes and blobs; with a stated capacity against it, **Nearly full** and **Full** at the levels of [Capacity](#capacity) |

**One store** and **Off** are no faults but the plain setup. The page reads again every 30 seconds
while seen; copies, scrub coverage and damage come from the hourly task `storage-summary`, which **Count now** runs at once. The history
is kept for `storage.history.retention`.

## Connections

One row per connection in the order of the configuration, which is the order of uploads and of reads. **State** says **Active**,
**Filling** (a new connection the reconciliation fills), **Draining**, **Drained**, **Detached** or **Unreachable on *m* of *n*
replicas**. **Use** shows the stored bytes against the stated `capacity`, as the tile **Stored** does.
The chevron opens each setting of the connection with its key, never a credential.

## Availability

Quader keeps every blob on every connection without `drain`. An upload is answered once `storage.replication.min_copies` copies are
written; the task `storage-reconcile` copies the rest every minute. The section shows the copies per blob, which connection's loss would
cost most, and per connection what only it holds and its backlog. A blob no connection holds whole is listed and not served until a copy
returns; **Check again** reads its copies again, `quader admin storage verify` lists them all.

## Encryption

| Line | Shows |
|---|---|
| **Quader** | Since when Quader encrypts a connection (`encrypted: true`) and with **Keyed names**; any copy in another format is a fault |
| **Object store** | The server-side encryption asked for (`sse_mode`) against what the store reported at its start check; **Differs** warns |
| **Storage keys**, **Root key** | Identifiers and generations only; the keys never leave the database |

`encrypted: true` hides the artifacts from the provider, at the cost of signed links from that connection and of CPU per read and write;
the key ring then holds the key to its blobs, in the bucket and every backup. It is fixed once the connection holds a
copy; switching is a new connection. Keep the export of the storage keys beside the key ring's copy, after the first start and every key
change:

```shell
kubectl -n quader exec deploy/quader-api -- /usr/local/bin/quader admin storage keys export > quader-storage-keys.json
```

Leaving a provider of an encrypted connection: [Maintenance](maintenance.md#leave-a-provider). **What Quader encrypts** lists every kind
of stored data and says which stays plain, such as the spool on the pod's disk and the database outside its secrets.

## Integrity

Every upload keeps its digests, and a whole download is checked against its SHA-256 before its last bytes leave. On an encrypted
connection every read, ranges included, is authenticated. The scrub reads each copy whole within the connection's `scrub_period` and
repairs a damaged one from another connection; **Scrub now** starts it. **Findings** lists each damaged copy with its state (**Open**,
**Acknowledged**, **Repaired**, **Found again**, **Resolved**, …). **Acknowledge** only records that you know.

## Problems

A strip per connection, one cell per hour to week of the period: red where clients were refused, amber where Quader absorbed a fault.
The list below names each outage, failed start check, damaged copy or refused upload, and whether it lasts. A replica records an outage
after five failures in a row.

## Capacity

An object store reports no free space, so Quader guards the `capacity` you state per connection; the smallest of the connections without
`drain` counts, and none stated guards nothing.

| Level | Default | From it |
|---|---|---|
| **Warn at** | 80 % | Administrators see a notice on every screen; mirrors, syncs and bulk downloads add nothing; `storage.capacity.warning` is audited |
| **Refuse uploads at** | 95 % | Every upload and every new download into a remote's cache answers `507 quota_exceeded`; what is stored stays readable |

Change them in the section (after a recent sign-in), or declare `config.storage.capacity.warn_percent` and `limit_percent`: the values
win, read-only. The gauge `quader_storage_quota_used_ratio` carries the share for alerts.

## Large files

Pushes in chunks and remote files above one part hold one spool part; the rest, and packages the format reads first, are whole.

| Transfer | Bounded by | Default |
|---|---|---|
| Push in chunks | `config.storage.uploads.max_size`, at most 10,000 × `config.storage.uploads.part_size` | 150 GiB |
| Single request | `config.storage.upload.max_size` | 10 GiB |
| Either push | the repository's lower limit | none |
| Remote's file | the remote's `limits.maxArtifactBytes`, else `config.proxy.max_artifact_bytes` | 10 GiB |
| The spool | `packages.spool.sizeLimit` or `worker.spool.sizeLimit`, minus `spool.headroom` | 18 GiB, 3 GiB |
| One caller's part of it | `config.storage.spool.max_principal_percent` | 50 % |
| Large remote files, per replica (announced size, else what arrived) | `config.proxy.staged_fills.max_bytes`, a caller `max_caller_percent` | 1 TiB, 25 % |
| Fetches at once from one remote | its `limits.maxConcurrentFetches`; a caller `config.proxy.max_caller_fetch_percent` | 64, 75 % |
| A cut large file kept to continue | `config.proxy.staged_fills.stage_max_age` | 20 h |

Cut downloads continue if the upstream allows ranges.

## Deletions paused

Garbage collection, the orphan sweep, the cleanup rules and the tasks below then delete nothing.
A restore onto existing blob stores, a point-in-time restore and
`quader admin maintenance pause-deletions` pause them ([Backup and restore](backup-and-restore.md)). The page opens with a notice:
since when, why, and after a restore how many objects the restored database does not reference.

An instance administrator ends the pause with **Resume deletions**; the orphan sweep then removes those objects, and what the old
installation still uploads; until then the notice replaces the button.
`QuaderDeletionsPaused` fires after a day.

## Download links

The last section switches delivery by the object store's signed links ([Download links](../administer/download-links.md)). The page's
figures by API: `/api/v1/storage/…`, `/api/v1/system/storage-connections` and `/api/v1/system/encryption`
([Management API](../reference/api.md)).

## Unused content

Five tasks give space back:

| Task | What it removes | When |
|---|---|---|
| `oci-sweep` | In a local OCI repository, an image no tag reaches any more, once it lost its tag **and** was last pulled by digest 90 days ago (the later counts), then the layers nothing references | hourly, at most 10,000 images a run |
| `ollama-sweep` | In a local Ollama repository, a [layer no model names any more](../formats/ollama.md#delete-a-model) | hourly |
| `maven-sweep` | In a local Maven repository with `maven.snapshotBuildSweep` on, a superseded snapshot build unread for `maven.snapshotBuildRetentionDays` | hourly |
| `conan-sweep` | In a local Conan repository, an upload that was never finished, seven days after its last file; it goes to the trash can | daily, 03:35 UTC |
| `remote-cache-cleanup` | In a remote repository whose `remote.cache.unusedRetentionHours` is above 0, the cached files and documents no client used for that period; what the upstream dropped does not come back | daily, 03:00 UTC |

The 90 days are `PUT /api/v1/settings/oci` (`untaggedManifestRetentionDays`), or `oci.untagged_manifest_retention` in the values, which
wins; a repository may set its own. **Start with a dry run**:
`POST /api/v1/system/tasks/<task>/run` with `{"dryRun": true}`; `manifestsUnreachable`, `manifestsMarked`, `manifestsRemoved`,
`buildsRemoved`, `uploadsRemoved` or `removed` say what it would do, `held` what it leaves. `oci-sweep`'s first run only marks what no tag reaches.
