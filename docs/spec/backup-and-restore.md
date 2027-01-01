# Backup and restore

Status: implemented (phase 7), the restore onto an existing blob store (R-BAK-025) with it, and the deletion pause it leaves seen and
ended on Settings › Storage (D-R1, [Q-BAK-130](#q-bak-130--the-deletion-pause-is-seen-by-every-reader-of-settings--storage-and-ended-there-by-an-instance-administrator))

This page specifies Quader's own backup (INV-19): the commands of the `backup` role
(`quader backup create`, `list`, `verify`, `delete` and `restore`), what a backup contains and how it
is laid out in an S3 target, how the PostgreSQL snapshot is taken and exported, how the blobs that
snapshot references are copied into a content-addressed pool that all backups of a target share,
how garbage collection is kept from deleting a blob that a running backup still has to copy, the
Kubernetes CronJob with its configuration, exit codes, metrics and alerts, retention and the pool
sweep, restore into an empty installation and what a restore rebuilds, and encryption, the signature of a
backup, credentials and key escrow.

The chart side (the rendered CronJob and restore Job, their values, Secrets and volumes) is
[ha-and-helm.md](ha-and-helm.md) R-HA-060; this page states what the commands require from it.
Platform-level protection stays in [ha-and-helm.md](ha-and-helm.md) R-HA-023 to R-HA-026:
PostgreSQL point-in-time recovery, bucket versioning and replication, cross-site disaster recovery
and `quader admin post-restore`. It complements this page with a shorter recovery point, and it does
not replace the consistent, portable backup the owner requires. The garbage-collection protocol
this page hooks into is [storage.md](storage.md) R-STOR-024, the stored-secret key ring is
[architecture.md](architecture.md) R-ARCH-021, the Valkey keyspace is
[architecture.md](architecture.md) R-ARCH-030, and the revocation journal is
[ha-and-helm.md](ha-and-helm.md) R-HA-054.

Covers: the backup, import and export entries of
[operations-and-monitoring.md](../features/operations-and-monitoring.md): OPS-032 (scheduled system
backups), OPS-033 (component backup and the master key, together with ha-and-helm.md), OPS-034
(system export, as the backup format), OPS-035 (system import, as restore) and OPS-039 (instance
migration by export and import, as restore into a new installation). The catalog ranks them P2,
P1, P2, P2 and P2; the owner constraint of 2026-10-28 (INV-19) makes backup creation and restore
MVP. Repository export and import (OPS-036, OPS-037) and the identity-service export (OPS-038) are
not covered here (see [Deferred](#deferred)).

## Terms

| Term | Meaning on this page |
|---|---|
| Source | The installation being backed up: its PostgreSQL database and its blob store (the connections of `storage.connections`, R-BAK-030). |
| Target | The S3 location backups are written to: endpoint, bucket and prefix under `backup.target`. One target holds the backups of one installation. |
| Backup | One restorable unit with a backup ID: a manifest, one file per exported table and a blob list. Its blobs live in the pool. |
| Signing key, trusted key | The private key a `create` signs its manifest with, and the public keys a reader accepts a backup from (R-BAK-033). |
| Refused backup | A backup that no trusted key signed, read by an installation that trusts at least one (R-BAK-034). |
| Pool | The content-addressed blob store inside the target, shared by every backup of that target. |
| Run | One execution of `create` or `delete`, recorded as a `backup_run` row in the source database; both write the target. A verification is no run: it records one `backup_verification` row at its end (R-BAK-019). |
| Snapshot | The `REPEATABLE READ` snapshot of the source database that a `create` run exports. |
| Hold, pin | What keeps garbage collection from deleting a blob that a running `create` still has to copy (R-BAK-007). |
| Incarnation | A random ID for one life of an installation's database. A restore starts a new incarnation; the installation ID stays. |

## Handover to other pages

| Topic | Owner | What this page relies on or contributes |
|---|---|---|
| PITR, bucket versioning, cross-site disaster recovery, `post-restore`, deletion pause | [ha-and-helm.md](ha-and-helm.md) R-HA-023 to R-HA-026 | Platform protection with a shorter recovery point. This page's backup is the portable, consistent copy of INV-19. |
| Garbage-collection protocol | [storage.md](storage.md) R-STOR-024 | This page adds one check to the per-blob protocol (R-BAK-007). |
| Stored-secret key ring | [architecture.md](architecture.md) R-ARCH-021 | Backups hold sealed values only; escrow is R-BAK-028. |
| Migrations, the runner and the migration lock | [architecture.md](architecture.md) R-ARCH-026, [ha-and-helm.md](ha-and-helm.md) R-HA-018, R-HA-019 | The export holds the migration lock shared (R-BAK-005). Restore migrates to the backup's step, loads, then migrates the rest (R-BAK-023). |
| Connection classes, session host | [architecture.md](architecture.md) R-ARCH-019, [ha-and-helm.md](ha-and-helm.md) R-HA-058 | Backup and restore use the `backup` class on the session host (R-BAK-005). |
| Valkey keyspace | [architecture.md](architecture.md) R-ARCH-030 | A restore writes a new keyspace ID and never touches Valkey (R-BAK-022). |
| Revocation journal | [ha-and-helm.md](ha-and-helm.md) R-HA-054 (MVP) | Replayed by every restore (R-BAK-024). |
| CronJob, restore Job, Secrets, scratch volume, chart values | [ha-and-helm.md](ha-and-helm.md) R-HA-060, R-HA-030, R-HA-031 | What the commands require from the Jobs (R-BAK-012); the `config.backup` keys are this page's (R-BAK-011). |
| NetworkPolicy, PrometheusRule, connection budget | [ha-and-helm.md](ha-and-helm.md) R-HA-042, R-HA-045, R-HA-016 | Alerts and connection counts are specified here (R-BAK-014, R-BAK-005) and rendered or counted there. |
| Metrics and audit catalogs | [operations-and-observability.md](operations-and-observability.md) R-OPS-008, R-OPS-016 | Families and events are listed in R-BAK-014. |
| Management API and UI | [api-and-ui.md](api-and-ui.md) R-API-050, R-UI-048 | Read-only run, summary and stored-backup endpoints (R-API-050) and the backups screen (R-UI-048). |

## Overview

```text
create (backup role, one pod)                                       target
────────────────────────────                                        ──────
1 insert backup_run; migration lock shared; hold 'all'  ─ PostgreSQL
2 LOCK TABLE … ACCESS SHARE; snapshot S                 ─ PostgreSQL
3 referenced digests in S, diff with previous list  ─────────────▶  backups/<id>/blobs.idx.zst
4 pin the digests to copy; hold 'all' → 'pinned'        ─ PostgreSQL
5 COPY (SELECT …) of every table in S, zstd  ────────────────────▶  backups/<id>/db/<table>.copy.zst
6 copy pinned blobs source → pool, unpin  ───────────────────────▶  pool/sha256/<h0h1>/<h2h3>/<hex>
7 hold 'none'; signature, then manifest (the commit point)  ─────▶  backups/<id>/manifest.sig, manifest.json
8 retention and pool sweep  ─────────────────────────────────────▶  deletes

restore (backup role, one pod, into an empty installation; resumes itself after an interruption)
──────────────────────────────────────────────────────────────────────────────────────────────
1 check signature, manifest, files, key ring, journal, empty database and blob prefix
2 migrate the empty database to the backup's schema step
3 copy every listed blob pool → blob prefix
4 load all tables in one transaction
5 migrate to the binary's schema; fix-ups (jobs, keyspace, incarnation, revisions)
6 purge remote caches if they were excluded; replay the revocation journal; verify; finish
```

## Backup format

### R-BAK-001 · What a backup contains
Priority: **MVP** · Covers: OPS-032, OPS-033, OPS-034

A backup MUST be restorable on its own, without the source database, the source blob store or
Valkey. It contains:

1. **Database.** Every row of every Quader table in one transactionally consistent snapshot of the
   source database (R-BAK-005), except the transient tables of R-BAK-004, plus the sequence
   values.
2. **Blobs.** Every blob that a row of that snapshot references (R-BAK-006), as an object in the
   target's pool with the same SHA-256. With `backup.exclude.remote_caches: true`, blobs referenced
   only by remote-repository caches are left out (R-BAK-008).
3. **Manifest.** Versions, schema step, snapshot time, per-table checksums and row counts, the
   blob list, options, source damage found during the run and the key IDs the sealed values need
   (R-BAK-003).

Not in a backup, by design:

| Not included | Why | On restore |
|---|---|---|
| Valkey contents | Shared ephemeral state only; losing it costs performance, never data (INV-3) | Valkey starts empty under a new keyspace (R-BAK-022) |
| Stored-secret key ring | Key material never leaves Kubernetes Secrets (R-ARCH-021) | From the operator's escrow (R-BAK-028) |
| Configuration file, Helm values, Kubernetes Secrets | Part of the release, not of the database (INV-15) | From Git and the operator's secret store |
| Transient tables (UI sessions, login flows, upload sessions, replica registry, …) | Valid for minutes or for one process; some hold live secrets | Empty (R-BAK-004) |
| Staged upload chunks (`_uploads/`), probe objects (`_probe/`), the revocation journal (`_journal/`) | Not referenced by any snapshot row; the journal lives outside the database on purpose | Clients restart uploads; the journal stays in the source bucket (R-BAK-024) |
| Audit records written after the snapshot | They exist only in the log stream | From the log pipeline |

A backup is consistent: restoring it yields the state of the snapshot, and every reference
resolves to an object with the referenced digest. A blob that was already damaged in the source
when the backup ran is recorded and restored as damaged (R-BAK-006), so the restored installation
answers for it exactly as the source did (`503`, [ha-and-helm.md](ha-and-helm.md) R-HA-024).

Acceptance criteria:

- Scenario 1 of R-BAK-029 (backup during continuous publishing) passes.
- After a restore, `SELECT count(*) FROM ui_session` and `SELECT count(*) FROM upload_sessions`
  return 0, and the restore's log reports, for every exported table, a loaded row count equal to
  the manifest's `rows` (the check of R-BAK-021 step 4; later steps add rows, for example
  `system.restored`).

### R-BAK-002 · Target layout, backup ID and target marker
Priority: **MVP** · Covers: OPS-032

Objects Quader writes below `backup.target.prefix`:

```text
<prefix>/
  quader-backup-target.json                     target marker
  pool/sha256/<h0h1>/<h2h3>/<h0…h63>           shared blob pool, same fan-out as R-STOR-001: a plain object
  pool/sha256/<h0h1>/<h2h3>/<h0…h63>.<key id>  an encrypted connection's copy, as stored, wrapped under that storage key (R-BAK-032)
  backups/<backup-id>/db/<table>.copy.zst      one file per exported table
  backups/<backup-id>/blobs.pending.zst        the provisional blob list while the run copies (R-BAK-032)
  backups/<backup-id>/blobs.idx.zst            blob list
  backups/<backup-id>/manifest.sig             signature over manifest.json, only of a signed backup (R-BAK-033)
  backups/<backup-id>/manifest.json            written last
```

- **Backup ID.** `<yyyymmdd>T<hhmmss>Z-<4 lowercase hex>`: the UTC start time of the run and 16
  random bits, for example `20261028T020000Z-7f3a` *(example)*. Lexical order is chronological
  order.
- **Completeness.** A backup exists if and only if its `manifest.json` exists. The manifest is
  written last, in one `PutObject`, after every other object of the backup and every pool object
  it lists has been confirmed. A `backups/<id>/` directory without a manifest is incomplete: it is
  never restored, listed only with `--all`, and removed by retention (R-BAK-016).
- **Immutability.** No Quader command modifies an object under `backups/<id>/` or `pool/`. A pool
  object is written only when the run does not know it to exist, or when it is marked damaged (R-BAK-032 item 8); a repeated write
  carries the same blob, because the name is the content's SHA-256 and, for an encrypted copy, the storage key that wraps it (R-BAK-032). A
  digest has at most one plain pool object and one per storage key.
- **Blob list.** zstd-compressed UTF-8 text, one line per blob, `<64 lowercase hex> <size in
  bytes> <pool>\n`, sorted ascending by digest, without duplicates; `<pool>` is `-` for the plain pool object and the storage key's
  identifier for an encrypted one, so the line names the pool object that holds the blob (R-BAK-032).
- **Table files.** zstd-compressed PostgreSQL `COPY` text format (tab delimiter, `\N` for null),
  without a header line. The manifest records each file's column list.
- **Target marker.** `{"format": 1, "installationId": "…", "incarnation": "…", "createdAt": "…",
  "adoptedAt": null}`. The first run on an empty prefix writes it. Every `create` and `delete` run
  reads it at start and again before it writes a manifest or deletes anything. If its
  `installationId` or `incarnation` differs from the source's (`system_state`, R-BAK-022), the run
  exits `4` without writing. Every reader takes at most 64 KiB of it, and a larger object is no marker.
- **Adoption after a restore.** `quader backup create --adopt-target` (chart value
  `backup.adoptTarget`, [ha-and-helm.md](ha-and-helm.md) R-HA-060, cross-page) rewrites the marker
  for this incarnation only if the marker names the installation ID and incarnation that this
  installation was restored from (`system_state` key `restored_from`, R-BAK-022). It then sets
  `adoptedAt` and writes the audit event `system.backup.target_adopted`. The condition makes
  adoption a compare-and-swap: once one restored installation has adopted the target, the marker
  names that one's incarnation, so the old installation (exit `4`) and any second installation
  restored from the same backup (a drill) can no longer write to it, and leaving the value set is
  harmless. Without `restored_from`, or with a marker of another lineage, the flag exits `4`. A
  restored installation that shall back up into its predecessor's target sets the value once
  (R-BAK-021 step 9).
  A point-in-time restore of the platform changes the incarnation too: `quader admin post-restore` records the one before it in
  `restored_from`, so the next backup into the same target needs the value once as well.
- **Empty prefix only.** The marker is written only on a prefix that holds nothing below `backups/` and `pool/`. A prefix that
  holds objects there but no marker was not written by this lane, and the run exits `4` (Q-BAK-25).
- **Separate failure domain.** At start, `create` MUST refuse with exit `2` a target on the same
  endpoint and bucket as the source blob store, unless `backup.target.allow_same_bucket: true`.
  With that setting the two prefixes still must not contain each other. A backup inside the blob
  bucket shares the bucket's failure modes, so the setting exists for single-bucket evaluation
  setups only and logs a warning on every run. The chart validates the same rule
  ([ha-and-helm.md](ha-and-helm.md) R-HA-029, R-HA-060, cross-page). The local development profile
  uses a second bucket of its S3 store (Q-BAK-9).

Acceptance criteria:

- After one `create`, `aws s3api head-object --bucket quader-backups --key
  quader/pool/sha256/<h0h1>/<h2h3>/<hex>` succeeds for the SHA-256 of a published tarball.
- A second `create` without new uploads writes no pool object (`aws s3 ls --recursive …/pool/`
  is unchanged) and a second manifest.
- A backup directory whose manifest was deleted by hand is absent from `quader backup list` and
  present in `quader backup list --all` as `incomplete`.
- Two installations configured with the same target: the second one's `create` exits `4` and
  names the marker's installation ID.
- Two installations restored from the same backup, both with `--adopt-target`: the first one's
  `create` adopts the target and completes, the second one's exits `4`, and so does the next
  `create` of the installation the backup was taken from.
- `backup.target.bucket` equal to the bucket of a connection on its endpoint without `allow_same_bucket` makes `create`
  exit `2`.

### R-BAK-003 · Manifest
Priority: **MVP** · Covers: OPS-032, OPS-034

`manifest.json` (example, abridged):

```json
{
  "format": 1,
  "backupId": "20261028T020000Z-7f3a",
  "installationId": "0191c2d4-…",
  "incarnation": "0192f0a1-…",
  "quader": {"version": "1.0.0", "revision": "3f2c1a…"},
  "schema": {"step": 57, "steps": [{"step": 1, "name": "00001_core", "sha256": "…"}]},
  "postgres": {"serverVersion": "17.6", "isolation": "repeatable read"},
  "startedAt": "2026-10-28T02:00:00.412Z",
  "snapshotAt": "2026-10-28T02:00:01.087Z",
  "completedAt": "2026-10-28T02:41:17.903Z",
  "previousBackupId": "20261027T020000Z-1c9e",
  "options": {"excludeRemoteCaches": false},
  "source": {"connections": [{"id": "default", "endpoint": "", "bucket": "quader-blobs", "prefix": "quader"}],
             "revocationJournal": true},
  "tables": [
    {"name": "items", "class": "data", "file": "db/items.copy.zst",
     "columns": [["id", "bigint"], ["repo_id", "bigint"], ["path", "text"]],
     "rows": 1843021, "bytes": 912345678, "compressedBytes": 201234567, "sha256": "…"}
  ],
  "sequences": [{"name": "items_id_seq", "lastValue": 1843377, "isCalled": true}],
  "blobs": {"file": "blobs.idx.zst", "sha256": "…", "referenced": 412907, "referencedBytes": 1873402911744,
            "copied": 2114, "copiedBytes": 9123456789,
            "damaged": [{"sha256": "5be0c1d2…", "status": "missing"}]},
  "secrets": {"keyIds": ["2026-10"]},
  "storageKeys": {"pool": [{"keyId": "sk-archive-1-3f9a0c2e", "objects": 412, "bytes": 9123456789}],
                  "sealed": ["nk-archive-71be04d9", "sk-archive-1-3f9a0c2e"],
                  "destroyed": []},
  "encryption": {"sse": "aws:kms", "clientSide": null}
}
```

- `format` is an integer. A reader MUST refuse a manifest with a higher `format` than it knows
  (exit `6`) and MUST ignore unknown fields.
- `sha256`, `bytes` and `compressedBytes` of each file are computed by Quader while the file
  streams; `sha256` and `compressedBytes` are those of the object as stored (encrypted, with R-BAK-027), `bytes` those of the
  `COPY` text; `rows` counts the rows `COPY` produced. `verify` and `restore` check them (R-BAK-019, R-BAK-020).
- Every reader of a table file MUST stop at the first decompressed byte past `bytes` and at the first stored byte past
  `compressedBytes`, and fail when fewer came, naming the file and both sizes. `secret_key_canary` and `storage_keys`, which a command
  holds in memory, MUST NOT be read past 64 MiB whatever the manifest says. A negative size is refused with the manifest
  (Q-BAK-190).
- A table's `name` MUST match `^[a-z][a-z0-9_]{0,62}$`, its `file` MUST be `db/<name>.copy.zst` and `blobs.file` MUST be `blobs.idx.zst`,
  the names a backup writes; a manifest with another one is refused (Q-BAK-900).
- `schema.steps` lists every applied migration step with its file SHA-256 from
  `schema_migration`, read inside the snapshot (R-BAK-023).
- `secrets.keyIds` is the set of key IDs referenced by sealed values and by `secret_key_canary`
  rows in the snapshot, found through the sealed-column registry of R-ARCH-021. Key material is
  never written.
- `blobs.damaged` lists digests whose source object was missing or had the wrong size during the
  run (R-BAK-006). They are in the blob list but not in the pool.
- `storageKeys` names the storage keys the backup needs and holds (R-BAK-032): `pool`, counted from the final blob list, the keys its
  encrypted pool objects are wrapped under, with their objects and bytes; `sealed` and `destroyed`, read from `storage_keys` inside the
  snapshot, the identifiers its database holds sealed and destroyed ([storage.md](storage.md) R-STOR-097). The run's retention listing
  copies `pool` and `sealed` of every retained backup (R-BAK-016), which the destruction of a retired connection's keys reads
  (storage.md R-STOR-100).
- `source` records where each connection of the source was (no credentials, R-BAK-030) and whether its revocation
  journal was enabled (`backup.revocation_journal.enabled`), so that a restore finds the journal
  it must replay (R-BAK-024).
- The manifest is the last object of a backup (R-BAK-002). Its signature is an object of its own, written right before it (R-BAK-033);
  no reader uses a field of the manifest before that signature was judged (R-BAK-034).

Acceptance criteria:

- A JSON Schema of the manifest (`internal/backup/format/manifest.schema.json`, Q-BAK-13) validates every manifest
  the test suite writes.
- A manifest edited to `"format": 2` makes `quader backup restore` and `verify` exit `6` and name
  the format.

## Database snapshot

### R-BAK-004 · Table registry and export classes
Priority: **MVP** · Covers: quader-only

Every table of Quader's schema has an export class, registered in code by its owning package with
`backup.RegisterTable(name, class, backup.TableOptions{CycleBreak: …})`, the same pattern as the
sealed-column registry of R-ARCH-021.

| Class | Exported | On restore |
|---|---|---|
| `data` (default) | Every row of the snapshot | Loaded as exported |
| `blobs` | Only for `blobs`: the rows of digests referenced in the snapshot (R-BAK-006) | Loaded; unreferenced or deleting rows never exist after a restore |
| `transient` | Not exported | Empty, but for the rows a fix-up of R-BAK-022 records: the copies of the restored blobs and their connection (`blob_copies`, `storage_connections`, R-BAK-030) |
| `schema` | Not exported; the manifest records the steps | Recreated by migrations (R-BAK-023) |

- The set of exported tables comes from the PostgreSQL catalog inside the snapshot: every ordinary
  and partitioned table in `database.schema`; partitions are exported through their parent. A
  table that the catalog shows but the registry does not know (for example one created by a newer
  migration than the running binary) is exported as `data`, and the run's result lists it under
  `unregisteredTables`. Nothing is skipped silently.
- `CycleBreak` names a nullable foreign-key column that restore loads as `NULL` and fills
  afterwards, for tables in a foreign-key cycle. Initial value: `package_versions.lead_item_id`
  ([storage.md](storage.md) R-STOR-003).
- Stored generated columns are left out of the exported column list, because `COPY FROM` cannot
  write them; the load recomputes them. Identity columns are exported.
- A migration test applies every embedded migration to an empty database and fails when a table
  is not registered, or when the foreign-key graph of the `data` and `blobs` tables has a cycle
  without a registered `CycleBreak`.

Initial `transient` and `schema` assignments. Every other table is `data`; an owning page that
moves one of its tables states it on its own page.

| Table | Owner | Class | Reason |
|---|---|---|---|
| `ui_session` | [identity-and-authentication.md](identity-and-authentication.md) | `transient` | Holds raw ID tokens for logout; a restore ends all sessions anyway |
| `cli_login` | identity-and-authentication.md | `transient` | Ten-minute command-line logins; a browser login keeps no row (Q-AUTH-611) |
| `upload_sessions`, `upload_session_parts` | [storage.md](storage.md) R-STOR-011 | `transient` | Their staged bytes under `_uploads/` are not backed up; clients restart their uploads |
| `pending_sidecars` | [storage.md](storage.md) R-STOR-010 | `transient` | Declarations are valid for at most `storage.sidecars.pending_ttl` |
| `blob_gc_queue` | storage.md | `transient` | Candidates only; a restored database has no unreferenced blob rows |
| `cluster_change` | [architecture.md](architecture.md) R-ARCH-018 | `transient` | Change rows that only running replicas read; `cluster_epoch` stays `data` |
| `ansible_version_docs`, `ansible_doc_entries`, `ansible_doc_files`, `ansible_doc_fetches`, `ansible_changelogs`, `ansible_doc_fragments`, `ansible_role_specs` | [formats/ansible.md](formats/ansible.md) R-ANS-033, R-ANS-053, R-ANS-063, R-ANS-052 | `transient` | The documentation of a collection version is derived: a restore enqueues the reindex, which regenerates a local repository's rows from the archives, reads the changelogs and the fragments of both classes and the argument specs of a remote's roles from the archives and queues the fetch of a remote's (R-ANS-044) |
| `ansible_role_archives` | [formats/ansible.md](formats/ansible.md) R-ANS-056 | `transient` | What a cached role archive says of the role; the reindex a restore enqueues reads it from the archive again (R-ANS-044) |
| `document_stamps` | [formats/alpine.md](formats/alpine.md) R-APK-018, [formats/composer.md](formats/composer.md) R-COMPOSER-005 | `transient` | The dates of documents made at the request; after a restore each is dated anew, which costs a client one full answer |
| `ci_issuer_keys` | [ci-federation.md](ci-federation.md) R-CI-003 | `transient` | A restored copy would accept keys the issuer removed (revoked) after the snapshot; the first exchange or `ci-keys-refresh` fetches the current set |
| `replica` | [operations-and-observability.md](operations-and-observability.md) R-OPS-003 | `transient` | Describes pods that do not exist after a restore |
| `upstream_download_live`, `upstream_download_finished` | [operations-and-observability.md](operations-and-observability.md) R-OPS-050, R-OPS-051 | `transient` | A live view; its 100 rows are no record |
| `support_bundle`, `support_bundle_part` | operations-and-observability.md R-OPS-027 | `transient` | Diagnostic archives with logs; their blobs are not referenced by any other row |
| `api_idempotency_keys` | [api-and-ui.md](api-and-ui.md) | `transient` | Retry protection for minutes |
| `backup_run`, `backup_blob_pin`, `backup_pool_damage` | this page | `transient` | The target, not the database, is the record of backups |
| `vuln_name_left` | vulnerability-scanning.md R-VULN-026 | `transient` | When the advisories of a package changed, as the sync saw it. The source does not hold it: after a restore it is empty, and `vuln_source_state.read_anew_at`, the end of the first import, is the time of every name |
| `vuln_advisory`, `vuln_affected`, `vuln_kev` | [vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-026 (from M4b) | `transient` | Public advisory data that the next sync fetches again, hundreds of megabytes in every export otherwise (Q-VULN-13) |
| `vuln_source_state` | vulnerability-scanning.md R-VULN-026 (from M4b) | `transient` | After a restore every ecosystem is `empty`, so the next sync slot runs a full import, from the restored mirror repository in mode `repository` |
| `vuln_pending_evaluation`, `vuln_claimed_match` | vulnerability-scanning.md R-VULN-026 (from M4b) | `transient` | Derived from the advisory data; the full evaluation after the first import recomputes them |
| `mirror_state` | [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-058 (from phase 6b) | `data` | The cursor and summary of a mirror's last complete pass describe the cache of the same snapshot; R-BAK-022 clears the pass in progress (Q-REPO-147) |
| `mirror_pending` | repositories-and-proxy.md R-REPO-058 (from phase 6b) | `transient` | The names an interrupted pass had pending; the first pass after the restore rediscovers them from the restored cursor |
| `mirror_skipped` | repositories-and-proxy.md R-REPO-056 (Q-REPO-69110) | `transient` | The versions the passes left out; a package's next plan names them again |
| `remote_check_fills` | repositories-and-proxy.md R-REPO-048 ([Q-REPO-142090](repositories-and-proxy.md#q-repo-142090--the-check-of-a-change-that-enables-a-remote-has-its-index-read-while-it-is-disabled)) | `transient` | Which disabled remote the shadowing check may have read, for minutes; the next try of the change writes it again |
| `ui_assets` | [ha-and-helm.md](ha-and-helm.md) R-HA-020 (Q-HA-121) | `transient` | Names the UI files the replicas published to the blob store; every replica that serves the UI publishes its own build again at its next start or within the hour |
| `schema_migration`, `schema_state` | [ha-and-helm.md](ha-and-helm.md) R-HA-018 | `schema` | Recreated by the migrations of R-BAK-023 |

`ci_subject_token_uses` ([ci-federation.md](ci-federation.md)) stays `data` on purpose: it
keeps a single-use subject token used before the snapshot from being exchanged again after a
restore; tokens used after the snapshot are refused through the `system_state` key `restored_at`
([ci-federation.md](ci-federation.md) R-CI-018).

`vuln_finding` and `vuln_finding_event` ([vulnerability-scanning.md](vulnerability-scanning.md)
R-VULN-026, from M4b) stay `data`: triage is work people did and cannot be fetched again, and while
the advisory tables are empty after a restore no evaluation resolves a finding, so restored blocks
hold until the first complete import (R-VULN-011).

The Terraform format's tables ([formats/terraform.md](formats/terraform.md) R-TF-008, R-TF-011) are all `data`: `tf_versions`,
`tf_files` and `tf_tombstones` because a restore must bring back the tombstones no reindex could, and `tf_signing_keys` because a
provider version's stored signature verifies only with the key of the same snapshot, so the keys go and come with the versions they
signed. The private key stays sealed in the export, as every column of R-ARCH-021 does. `tf_doc_sets` and `tf_doc_pages` (R-TF-023) go
with the versions they document: a reindex could rebuild a publish's set from its archive, but not a set a remote fetched (R-TF-024). `tf_module_views`
(R-TF-022) goes with its version: a reindex rebuilds a local module's views, not a remote's.

`quader migrate up` checks the registry after it has applied the migrations: it compares the tables of the schema with
`tables.Default()` and refuses with exit `3`, naming the unregistered tables, so an installation never runs with a
table that no backup classifies. The check is built in M0 (the `cmd/quader` binary links the blob, cluster and jobs
packages that own the tables).

Acceptance criteria:

- The migration test above runs in CI and fails on a test migration that adds an unregistered
  table.
- `quader migrate up` on a schema with an unregistered table exits `3` and names the table.

- A run against a schema with an extra table `x_new` (created by hand) exports it and lists it in
  `result.unregisteredTables`.

### R-BAK-005 · Consistent snapshot and table export
Priority: **MVP** · Covers: OPS-033, OPS-034

The export MUST read every table from one snapshot taken after the run's hold is committed
(R-BAK-007).

1. **Primary only, session host.** Every connection of the run belongs to the `backup` class of
   [architecture.md](architecture.md) R-ARCH-019 (`application_name` `quader:<pod>:backup`) and
   goes to the session host
   (`database.session_host`, or `database.host` when no transaction-mode pooler is configured;
   [ha-and-helm.md](ha-and-helm.md) R-HA-058), with the backup database credential (R-BAK-015). A
   transaction-mode pooler cannot carry the session lock and the hours-long snapshot transaction
   below. When the session host is a session-mode pooler, its idle-transaction timeout (PgBouncer
   `idle_transaction_timeout`) must be 0 or longer than the export, because the snapshot connection
   sits idle in its transaction while the export connections work. The run checks
   `SELECT pg_is_in_recovery()`; on a standby it exits `2`: the hold and the pins are writes, and
   the snapshot must follow the hold on the same timeline.
2. **Snapshot transaction.** On the snapshot connection:

   ```sql
   SET statement_timeout = 0;
   SET idle_in_transaction_session_timeout = 0;
   SET lock_timeout = '15min';                  -- backup.database.migration_wait
   SELECT pg_advisory_lock_shared(3, 0);        -- the migration lock, shared (R-HA-019, R-ARCH-017)
   SET lock_timeout = '60s';                    -- backup.database.lock_timeout
   -- control connection: hold = 'all', COMMIT (R-BAK-007 step 1)
   -- read the catalog's table list
   BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
   LOCK TABLE <every table of the catalog list> IN ACCESS SHARE MODE;
   SELECT pg_export_snapshot(), clock_timestamp(), current_setting('server_version');
   ```

   - **Session settings.** The three `SET` statements above are the settings of the snapshot and export connections. They
     travel as startup parameters of those connections, because session-level `SET` is reserved for the migration runner
     ([architecture.md](architecture.md) R-ARCH-019), and the wait for the migration lock polls `pg_try_advisory_lock_shared`
     for at most `backup.database.migration_wait` (Q-BAK-23).
   - **Migrations.** `quader migrate` takes the same advisory lock exclusively
     ([ha-and-helm.md](ha-and-helm.md) R-HA-019), so no migration step runs while the database is
     exported, and the export never sees a half-applied migration. A running migration makes the
     run wait up to `backup.database.migration_wait`, then exit `75`. A migration started during
     an export waits up to `migrate.advisory_lock_wait` and then fails naming the backup; the lock
     is released as soon as the last table is exported, not at the end of the blob copy. The lock
     is taken before `BEGIN` and as a session lock, because a `SELECT` inside the transaction would
     fix the snapshot before the table locks.
   - The table locks come before the first `SELECT`, because a `REPEATABLE READ` transaction's view
     is frozen when its first `SELECT` begins ([LOCK](https://www.postgresql.org/docs/current/sql-lock.html)).
     Holding `ACCESS SHARE` on every table blocks `TRUNCATE` and table-rewriting `ALTER TABLE`
     from outside the migration runner, which are not MVCC-safe and would otherwise make a table
     appear empty to the snapshot
     ([MVCC caveats](https://www.postgresql.org/docs/current/mvcc-caveats.html)). `ACCESS SHARE`
     needs only `SELECT`.
   - The table list is read from the catalog before `BEGIN`, and again after the locks inside
     the snapshot; a difference (a table created or dropped by hand in between) aborts the attempt
     and the run retries it once.
   - **Isolation.** The snapshot transaction and the export transactions of step 3 run at
     `REPEATABLE READ READ ONLY`. They are the one stated exception to the `READ COMMITTED` rule of
     [architecture.md](architecture.md) R-ARCH-019; every other transaction of the run, the control
     connection's included, runs at `READ COMMITTED`.
   - A table-lock wait longer than `lock_timeout` ends the run with exit `75`.
   - Inside the snapshot the run reads the schema step and step checksums, the column list of
     every table, the key IDs of R-BAK-003 and the blob list of R-BAK-006.
3. **Parallel export.** `backup.database.parallel` further connections each run
   `BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY; SET TRANSACTION SNAPSHOT '<id>';` and then
   export tables, largest first. A snapshot can be imported only while the exporting transaction
   is open ([pg_export_snapshot](https://www.postgresql.org/docs/current/functions-admin.html#FUNCTIONS-SNAPSHOT-SYNCHRONIZATION),
   [SET TRANSACTION](https://www.postgresql.org/docs/current/sql-set-transaction.html)), so the
   snapshot connection stays open until the last table is exported, and no longer.
4. **One statement per table.** `COPY (SELECT <columns> FROM <table> [WHERE <class filter>]) TO
   STDOUT`, text format. The `SELECT` form is needed for partitioned tables, which plain
   `COPY <table> TO` does not read, and for the `blobs` filter
   ([COPY](https://www.postgresql.org/docs/current/sql-copy.html)). The text format is used
   because the binary format is less portable across PostgreSQL versions (same page).
5. **Streaming.** Each table streams through a zstd encoder (`backup.compression_level`) into a
   multipart upload of `backup.database.part_size` parts, while SHA-256, byte and row counts are
   computed. Nothing is written to local disk.
6. **Sequences.** After the tables, the run reads `last_value` and `is_called` of every sequence
   in the schema. Sequences are not transactional, so the values are at least as high as every
   value used by a row in the snapshot.

- The snapshot and the shared migration lock are held only while the database is exported; the
  blob copy runs on after them (R-BAK-009). While the snapshot is open, vacuum cannot remove rows
  deleted after it began, so the export time bounds that effect. Its duration is in the run's
  progress and in `quader_backup_snapshot_open_seconds`.
- A `helm upgrade` whose migration Job starts during an export fails after
  `migrate.advisory_lock_wait` and is repeated after the export. Operators schedule backups apart
  from upgrades; the upgrade preparation of [ha-and-helm.md](ha-and-helm.md) R-HA-021 runs its
  pre-upgrade backup to completion first.
- Connections per run: one control connection (run row, heartbeat, pins), one snapshot connection
  and `backup.database.parallel` export connections, `application_name` `quader:<pod>:backup`.
  With defaults that is 4, once per cluster, because only one run is active (R-BAK-010); the
  number does not depend on the replica count. A restore uses 1: the session connection that holds the
  migration lock and runs the migration runner, the load and the fix-ups (Q-BAK-31). Both belong in the connection budget of
  [ha-and-helm.md](ha-and-helm.md) R-HA-016 (cross-page).

Acceptance criteria:

- With `backup.database.parallel: 2`, `SELECT count(*) FROM pg_stat_activity WHERE
  application_name LIKE 'quader:%:backup'` never exceeds 4 during a run.
- A run against a standby endpoint exits `2` with a message naming `pg_is_in_recovery`.
- A test holds `ACCESS EXCLUSIVE` on `items` in another session for 90 s with
  `backup.database.lock_timeout: 60s`: the run exits `75` and writes no manifest.
- During an export, a test session runs `ALTER TABLE item_properties ALTER COLUMN value TYPE text`
  (a rewrite) with `lock_timeout = '5s'`; it fails with `55P03`, and the restored row count of
  `item_properties` equals the source's count at `snapshotAt`.
- `audit_event` (partitioned) is exported with every row of every partition.
- With `migrate.advisory_lock_wait: 10s`, `quader migrate up` started during an export exits
  non-zero without applying a step and names the backup; started during the blob copy, it
  succeeds. A run started while a test session holds `pg_advisory_lock(3, 0)` waits and exits `75`
  after `backup.database.migration_wait`.
- With the local profile's transaction-mode pooler (`dev-up POOLER=1`), every backup connection in
  `pg_stat_activity` comes from the session host.

## Blobs

### R-BAK-006 · Blob list and incremental copy into the pool
Priority: **MVP** · Covers: OPS-032, OPS-033

**Referenced set.** Inside the snapshot, the run reads the digests and sizes of every `blobs` row
referenced by at least one row of a `data` table, ordered by digest. The referencing tables come
from the catalog's foreign keys to `blobs`, the same rule garbage collection uses
([storage.md](storage.md) R-STOR-003, reference rule 3), so a table added by a newer migration is
included. A referenced row in state `deleting` contradicts R-STOR-024's invariant; the run then
fails with `invariant_violation` and writes no manifest.

**Incremental by digest.** Content addressing makes a blob immutable, so a blob in the pool never
needs to be copied again, except an encrypted pool object whose storage key belongs to a connection that drains or is gone (the re-pool of
R-BAK-032).

1. The *previous backup* is the newest complete backup in the target (any incarnation). Its
   blob list minus its `blobs.damaged` is known to be in the pool, because pool objects are
   deleted only when no complete backup lists them (R-BAK-017).
   The previous list is trusted only after it matched its manifest: while the merge streams it, the run hashes it and counts its
   entries, and a mismatch of the SHA-256 or the count fails the run with `pool_damaged` before the hold turns `pinned`
   (Q-BAK-54).
2. The run merges the referenced set (a sorted stream from the snapshot) with the previous list (a
   sorted stream from the target) and produces in one pass:
   - the provisional blob list, written to `backups/<id>/blobs.pending.zst`, with the inherited pool of each previous entry and `+` for
     each digest of the to-copy set; the final `blobs.idx.zst` is written after the copies (R-BAK-032);
   - the *to-copy set*: referenced digests not in the previous list, and previous entries whose pool object is wrapped under a key of a
     connection that drains or is gone while a connection that stays holds a present copy (the re-pool, R-BAK-032), bulk-inserted in
     batches into `backup_blob_pin` on the control connection (R-BAK-007, Q-BAK-17).
   Memory stays bounded; neither list is held in full.
3. Without a previous backup, the to-copy set is the whole referenced set.

**Copy.** For each pinned digest, `backup.copy.concurrency` at a time, the run writes
`pool/sha256/<h0h1>/<h2h3>/<hex>`, reading one copy of the blob chosen by R-BAK-030 and the next one when a copy fails (a copy of an
encrypted connection goes into the pool as stored, with its record, under `pool/sha256/<h0h1>/<h2h3>/<hex>.<key id>`, and is confirmed by
size: R-BAK-031, R-BAK-032):

- **Server-side copy** (`backup.copy.server_side: auto`, `always`, `never`). `CopyObject` for
  objects up to 5 GiB, `UploadPartCopy` parts of `backup.copy.part_size` above that
  ([CopyObject](https://docs.aws.amazon.com/AmazonS3/latest/API/API_CopyObject.html)). It needs
  `s3:GetObject` on the source for the target principal (same page). `auto` probes once per run
  with the first pinned digest and falls back to streaming on `AccessDenied`, a different endpoint,
  or a store that rejects cross-bucket copies. The copy request repeats the target's encryption
  settings (R-BAK-026). S3 can report a copy error inside a `200` response (same page); the SDK's
  error handling for that case MUST stay enabled, and the run confirms every copy with
  `HeadObject`.
- **Streaming copy.** Each part is a ranged `GetObject` from the source, piped into `UploadPart`
  (or one `PutObject` for objects up to `backup.copy.part_size`); no part is buffered in full.
  The run hashes the stream and aborts the upload when the SHA-256 differs from the digest.
- **Confirmation.** A pin is confirmed only after the target object exists with the expected size, and records the pool object it
  names (`backup_blob_pin.pool`: `-` or the storage key's identifier, R-BAK-032).
  Where the store reports a full-object SHA-256 checksum for the copy, it MUST equal the digest.
  The pins stay until the final blob list is written from them, and are deleted with the run (R-BAK-032).
- **Existing objects.** `backup.copy.check_existing: auto` sends `HeadObject` before each copy only
  when the target holds an incomplete `backups/<id>/` directory newer than the previous backup (a
  resumed attempt finds the objects its predecessor copied). The decision is read from the target,
  not from `backup_run`, which is empty after a restore. A plain object counts with the blob's size, unless the store reports a
  SHA-256 that is not the digest: then the blob is copied over it (Q-BAK-191). `always` checks every time, which avoids
  extra object versions on a versioned target; `never` never checks. A repeated write is harmless
  either way, because a pool key is its content's digest and, for an encrypted copy, its storage key (R-BAK-032).
- **Source damage.** A `404` from the source, or a size that differs from `blobs.size`, is checked
  against the source database with `READ COMMITTED`:
  - **A row that is not `ok`.** The snapshot reads `blobs.content_status` with the digest and size. A referenced blob whose status is
    `missing` or `corrupt` is listed in the blob list and under `blobs.damaged` with that status, and it is not copied, even when an
    earlier backup holds a pool object for it; the next backup copies it again once the repair has set the status back to `ok`
    (Q-BAK-54);
  - row `live`: the blob is damaged in the source (R-STOR-027). It goes into `blobs.damaged`, the
    run continues and ends `completed_with_warnings`;
  - row `deleting` or gone: the hold was lost (R-BAK-007). The run fails with `hold_lost` and
    writes no manifest.
- **Throttling.** `backup.copy.bytes_per_second` (0 = unlimited) caps the transfer rate per run;
  retries follow the store settings of R-STOR-033, with the target's own client.
- **Throughput.** One pod copies. A server-side copy moves the bytes inside the store, so the pod
  only issues requests; a streaming copy is bounded by the pod's network bandwidth. The drill
  measures both (R-BAK-029 scenario 9). Sharding one run's copy over several pods is Deferred.

Acceptance criteria:

- After a first backup, a second one with 10 new tarballs reports `blobs.copied: 10` and
  `referenced` equal to the source's referenced count.
- With source and target on the local profile's S3 store and one credential that can read both,
  every pool object is copied in the mode `server` and none streamed; with a target credential
  lacking `s3:GetObject` on the source, the run falls back to streaming and completes
  (`TestR_BAK_006_ServerSideCopyAndTheStreamingFallback`, which counts the modes through the
  pipeline's `CopyCounter`; the backup pod exports no metric, Q-BAK-85).
- A 6 GiB generic upload is copied with `UploadPartCopy` and `aws s3api head-object` on the pool
  key reports 6,442,450,944 bytes.
- `aws s3 rm` of one referenced blob object in the source, then `create`: the run ends
  `completed_with_warnings`, the manifest lists the digest under `blobs.damaged`, and the restored
  blob row has `content_status = 'missing'`.

### R-BAK-007 · Garbage-collection hold
Priority: **MVP** · Covers: quader-only

Garbage collection MUST NOT delete a blob that a running `create` still has to copy, whatever
`storage.gc.grace_period` is and however long the run takes (Q-BAK-2).

**State.** The run's row carries `hold` (`all`, `pinned`, `none`) and `lease_expires_at`
(R-BAK-009); `backup_blob_pin` holds the to-copy set. A hold counts only while its lease is valid.

| Phase | `hold` | Effect on garbage collection |
|---|---|---|
| From step 1, once the shared migration lock is held, until the pins are committed | `all` | No blob moves to `deleting` |
| Pins committed, until the last pin is removed | `pinned` | Pinned digests do not move to `deleting` |
| Copy finished, failed run, expired lease | `none` | No effect |

**Protocol of the run.**

1. Once the snapshot connection holds the shared migration lock (R-BAK-005), set the run row's
   `hold = 'all'` and commit (`READ COMMITTED`). The row was inserted at the start of the run with
   `hold = 'none'`, so a wait for a migration or for a stale run's lease (R-BAK-010) never holds
   back garbage collection.
2. Take the snapshot (R-BAK-005), after that commit.
3. Insert the to-copy set into `backup_blob_pin` and commit.
4. In a separate transaction, `UPDATE backup_run SET hold = 'pinned' WHERE id = $1 AND hold =
   'all'`.
5. Record each pin's pool object after its copy is confirmed (R-BAK-006); once the final blob list is written from the pins
   (R-BAK-032), delete them and set `hold = 'none'`. Holding the copied blobs a few minutes longer than their copy is harmless.

**Check in garbage collection** ([storage.md](storage.md) R-STOR-024, cross-page). In the per-blob
transaction, after the reference check (step 2) and before the state change (step 3), as a
separate statement:

```sql
SELECT EXISTS (SELECT 1 FROM backup_run r
                WHERE r.hold = 'all' AND r.lease_expires_at > now())
    OR EXISTS (SELECT 1 FROM backup_blob_pin p JOIN backup_run r ON r.id = p.run_id
                WHERE p.sha256 = $1 AND r.hold = 'pinned' AND r.lease_expires_at > now());
```

If it returns true, the blob stays `live`, its `blob_gc_queue` entry stays, and
`quader_gc_candidates_held_total` grows. The next collection run considers it again. The orphan
sweep (R-STOR-026) needs no check: it deletes only objects without a blob row, and a row
disappears only through the protocol above.

- **Batch mode.** When the collector handles a batch in one transaction (R-STOR-024, "Deletion
  batching"), one hold-check statement covers the batch (`p.sha256 = ANY($1)`, returning the held
  digests), issued after the batch's last reference check. The proof below needs only that the
  hold check starts after the reference check of the same blob.
- **Skipping a run.** A collection run that finds a valid `all` hold before it claims candidates
  ends at once without work, so a global hold does not make the collector lock and re-check every
  candidate. The per-blob check above still guards the race; the early exit is an optimisation
  only.

**Why a completed backup is complete (safety).** A run writes its manifest only after every digest
of its to-copy set was confirmed in the pool, and every other listed digest is in the previous
backup's list, which the pool sweep never deletes while that backup exists (R-BAK-017). The
referenced set is read from the snapshot itself. Completeness therefore does not depend on the
hold at all.

**Why a running backup is not starved (liveness).** Let blob *X* be referenced in snapshot *S*.
*X* moves to `deleting` only in a collection transaction *G* that took `FOR UPDATE` on *X*'s row,
then found no reference in a statement started after the lock was granted (R-STOR-024 rule 2), and
then ran the hold check above as a later statement.

1. *G*'s hold check started before the run's `all` hold committed. Then *G*'s reference check
   started earlier still. It saw no reference, and no reference can be committed while *G* holds
   the row lock, because the guard trigger's `FOR SHARE` waits for *G* and then finds `deleting`.
   *S* is taken after the `all` hold committed, so *S* sees no reference to *X*. That contradicts
   the premise.
2. *G*'s hold check started after the `all` hold committed and before step 4. Under `READ
   COMMITTED` the statement sees `hold = 'all'` and keeps *X*.
3. *G*'s hold check started after step 4. The pins committed before step 4, so the statement sees
   *X*'s pin, unless *X* was not in the to-copy set (it is already in the pool) or its pin was
   removed after the copy. In every case the run no longer needs *X* from the source.

So, while the lease is valid, *X* stays in the source until the run has copied it.

**Lease.** The run renews `lease_expires_at = now() + backup.lease_duration` every
`backup.heartbeat_interval`, and only while it makes progress (R-BAK-013). A run that dies or
hangs leaves a hold that garbage collection ignores once the lease has expired; the next run marks
it `abandoned` (R-BAK-010). A stalled run whose lease
expired may find a blob gone; it then fails with `hold_lost` (R-BAK-006) and never writes a
manifest, so safety holds. A long global hold (`all`) delays collection only for the time it takes
to stream the referenced set and insert the pins; `QuaderBackupGlobalHoldLong` alerts when that
takes longer than 30 minutes.

Acceptance criteria:

- With `storage.gc.grace_period: 0s` and a fault-injection pause after step 4 of a run, a package
  whose only blob is pinned is deleted and `POST /api/v1/system/tasks/gc/run` runs: the blob stays
  `live`, `quader_gc_candidates_held_total` grows by 1, and the run completes. The first collection
  after the run deletes the blob.
- With a pause between steps 1 and 3, a collection run deletes no blob at all.
- The backup pod is stopped with `kill -STOP` for longer than `backup.lease_duration`; a
  collection run then deletes a pinned, unreferenced blob; after `kill -CONT` the run ends
  `failed` with `hold_lost` (or `superseded`, R-BAK-010), and no manifest exists for it.
- A property test over random interleavings of uploads, deletes, collections and a run (the race
  harness of R-STOR-005 extended with a run) never produces a completed backup whose pool lacks a
  listed, undamaged digest, and never a run that fails with `hold_lost` while its lease was valid.

### R-BAK-008 · Excluding remote-repository caches
Priority: **MVP** · Covers: OPS-032

`backup.exclude.remote_caches: true` (default `false`; `create --exclude-remote-caches` for one
run) leaves out the blobs that only remote-repository caches reference, which an upstream can
deliver again.

- The database is exported in full as usual. Only the to-copy and blob lists change: a digest is
  listed only if a row other than a remote-repository cache row references it. Cache rows are the
  `items` of repositories with `class = 'remote'` and the rows of `remote_cache_entries`
  ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-025); a blob shared with a local
  repository is always included.
- The manifest records `options.excludeRemoteCaches: true`.
- Restore loads everything, then empties every remote repository's cache (R-BAK-021 step 7): it
  deletes the cached items of each remote repository through the storage delete path with the
  trash can bypassed ([storage.md](storage.md) R-STOR-018), so format hooks update their indexes
  and `rev_seq` grows; it deletes the repository's `remote_cache_entries` and the format's index
  rows of that repository's stored documents (npm: `npm_remote_packages`, whose
  `npm_remote_versions` rows cascade; [formats/npm.md](formats/npm.md) R-NPM-024, R-NPM-047); then
  it deletes the blob rows that are neither referenced nor in the pool. The restored remote
  repositories behave like freshly created ones with their configuration, and the first request
  fetches from the upstream.
- Negative entries need no step: since [architecture.md](architecture.md) Q-ARCH-16 they live in
  Valkey under the old keyspace, which a restore neither reads nor needs
  ([architecture.md](architecture.md) R-ARCH-030, R-BAK-022).
- Content that the upstream no longer serves (a removed package version) is lost with this
  option. The option is therefore off by default, and `create` logs a warning per run while it is
  on.

Acceptance criteria:

- With the option on, a backup of an installation whose `npm-remote` cached `lodash@4.17.21` holds
  no pool object for that tarball; after restore, `npm install lodash@4.17.21 --registry
  …/api/npm/web/npm-remote/` succeeds and the upstream stub records one tarball request.
- A tarball published to `npm-local` and also cached in `npm-remote` is in the pool.

## The backup job

### R-BAK-009 · `quader backup create`: phases and run record
Priority: **MVP** · Covers: OPS-032

`quader backup create [--trigger schedule|manual] [--exclude-remote-caches] [--no-prune]
[--adopt-target] [--json]` runs one backup in the `backup` role. It never listens on a client port,
never uses Valkey, and needs no local disk beyond 64 MiB of scratch space (R-BAK-012).

While `system_state` holds `restore_in_progress` (R-BAK-021), or the schema is below the binary's
required step, `create` writes nothing and exits `75`: it must never back up, prune or adopt from
a half-restored or half-migrated installation. The chart also renders the CronJob suspended while
`restore.enabled` is set ([ha-and-helm.md](ha-and-helm.md) R-HA-060); the check covers a run
started by hand.

```sql
CREATE TABLE backup_run (
  id               uuid        PRIMARY KEY,                      -- UUIDv7
  operation        text        NOT NULL CHECK (operation IN ('create', 'delete')),
  backup_id        text,                                         -- R-BAK-002; NULL for delete runs of several backups
  state            text        NOT NULL CHECK (state IN ('starting', 'snapshot', 'copying', 'finalizing', 'pruning',
                                                         'completed', 'completed_with_warnings', 'failed', 'interrupted',
                                                         'abandoned')),
  hold             text        NOT NULL DEFAULT 'none' CHECK (hold IN ('all', 'pinned', 'none')),
  trigger          text        NOT NULL CHECK (trigger IN ('schedule', 'manual')),
  target           text        NOT NULL,                         -- 's3://<bucket>/<prefix>' and endpoint host; no credentials
  pod              text        NOT NULL,                         -- pod name (downward API)
  quader_version    text        NOT NULL,
  snapshot_at      timestamptz,
  progress         jsonb       NOT NULL DEFAULT '{}',            -- phase, tablesDone/Total, blobsToCopy, blobsCopied, bytesCopied
  result           jsonb,                                        -- manifest summary, retention outcome, warnings
  error            jsonb,                                        -- problem object (R-ARCH-023)
  started_at       timestamptz NOT NULL DEFAULT now(),
  heartbeat_at     timestamptz NOT NULL DEFAULT now(),
  lease_expires_at timestamptz NOT NULL,
  finished_at      timestamptz
);
CREATE UNIQUE INDEX backup_run_one_active ON backup_run ((1))
  WHERE operation IN ('create', 'delete')
    AND state IN ('starting', 'snapshot', 'copying', 'finalizing', 'pruning');
CREATE INDEX backup_run_hold ON backup_run (hold) WHERE hold <> 'none';

CREATE TABLE backup_blob_pin (
  run_id  uuid   NOT NULL REFERENCES backup_run (id) ON DELETE CASCADE,
  sha256  bytea  NOT NULL CHECK (octet_length(sha256) = 32),
  size    bigint NOT NULL,
  PRIMARY KEY (sha256, run_id)
);
CREATE INDEX backup_blob_pin_run ON backup_blob_pin (run_id, sha256);
```

`backup_blob_pin.sha256` deliberately has no foreign key to `blobs`: a pin is not a reference, and
it must not hold a blob row against the collector beyond the run's lease.

Phases of a `create` run:

| State | Work | `hold` |
|---|---|---|
| `starting` | Configuration check, run row, target preflight (reachable, writable, marker, encryption: R-BAK-002, R-BAK-026), shared migration lock | `none`, then `all` |
| `snapshot` | Locks and snapshot, referenced set, diff, blob list, pins | `all`, then `pinned` |
| `copying` | Table export (snapshot open) and blob copy, in parallel | `pinned`, then `none` |
| `finalizing` | Fenced lease check, spot check of the pool, signature (R-BAK-033), manifest | `none` |
| `pruning` | Retention and pool sweep (R-BAK-016, R-BAK-017), skipped with `--no-prune` | `none` |
| `completed`, `completed_with_warnings` | Result and audit event written | `none` |
| `failed` | An error the run could not handle; error written, pins deleted | `none` |
| `interrupted` | `SIGTERM` (a drain, an eviction, a deleted pod); pins deleted; not a failure for alerting (R-BAK-012, R-BAK-014) | `none` |
| `abandoned` | Set by a later run when this run's lease expired (R-BAK-010) | `none` |

- **Progress.** The heartbeat writes `progress` with the phase, tables exported, blobs and bytes
  copied, pins left, and the expected totals.
- **Every operation heartbeats.** `delete` runs renew their lease like `create`, so a dead run of
  any operation ends `abandoned` and never looks active forever.
- **Spot check.** Before the manifest, the run sends `HeadObject` for `backup.verify_sample`
  random digests of the blob list that it did not copy itself (they come from earlier backups);
  a missing object fails the run with `pool_damaged` and the advice to run `quader backup verify`.
- **Pruning failure.** The manifest is the commit point. A failure of the pruning phase after it ends the run
  `completed_with_warnings` with the cause in `result.warnings`, not `failed`; only a run that was taken over stops (Q-BAK-24).
- **History.** `backup_run` rows older than `backup.run_history` are deleted by the next run.
- `--json` prints the result object on standard output; the log stream (R-OPS-009) carries one
  record per phase change.

Acceptance criteria:

- During a run, `GET /api/v1/system/backups` shows it with state `copying` and growing
  `progress.blobsCopied`.
- A completed run's `result.backupId` names a manifest in the target, and `quader backup list`
  shows it.

### R-BAK-010 · One target-writing operation at a time
Priority: **MVP** · Covers: OPS-032

At most one `create` or `delete` run is active per installation (Q-BAK-4).

- The run row is inserted in a transaction that first ends expired runs:

  ```sql
  UPDATE backup_run SET state = 'abandoned', hold = 'none', finished_at = now(),
         error = '{"code": "lease_expired"}'
   WHERE state IN ('starting', 'snapshot', 'copying', 'finalizing', 'pruning')
     AND lease_expires_at < now();
  DELETE FROM backup_blob_pin WHERE run_id IN (SELECT id FROM backup_run WHERE state = 'abandoned');
  INSERT INTO backup_run (…) VALUES (…);
  ```

  A unique violation on `backup_run_one_active` (SQLSTATE `23505`) means another run holds the
  slot:
  - If that run belongs to the same Kubernetes Job as the starting pod (both rows carry the Job name, the
    pod's `job-name` label, which the chart passes as `QUADER_JOB_NAME`), its pod is gone: a Job with
    parallelism 1 runs one pod at a time and starts the retry pod only after the failed one has
    terminated. The command waits as in the next case, whatever the age of the heartbeat (Q-BAK-44).
  - Otherwise, if that run's `heartbeat_at` is younger than 3 × `backup.heartbeat_interval`, it is alive.
    The command exits `3`, names that run's ID, pod, state and start time, and writes nothing to the
    target. This is the answer to a run of another Job and to any run without a Job identity, such as
    a manual run of the command.
  - Otherwise that run's process has stopped renewing: a pod killed without `SIGTERM` handling
    (`OOMKilled`, `kill -9`, a lost node) or a run that lost the database in a failover. The
    command waits until that run's `lease_expires_at` has passed, polling every
    `heartbeat_interval` for at most `lease_duration` + `heartbeat_interval`, and then repeats the
    transaction above, which abandons the old run. Without this rule the Job's retry pod would
    start seconds after the crash, find the slot taken and exit `3`, which the pod failure policy
    turns into a failed Job (R-BAK-012). The Job controller creates the retry pod only after the
    failed one has terminated (`podReplacementPolicy: Failed`, the only value allowed with a pod
    failure policy), and the fencing rule below makes the takeover safe even if the old process
    still runs.
- The database decides, not Kubernetes. The CronJob's `concurrencyPolicy: Forbid` keeps the
  scheduler from starting a second Job, but a Job created by hand (`kubectl create job
  --from=cronjob/…`) bypasses it, and Kubernetes documents that a CronJob can create two Jobs for
  one schedule time ([CronJob](https://kubernetes.io/docs/concepts/workloads/controllers/cron-jobs/)).
- **Fencing.** Every heartbeat updates the row with `WHERE id = $1 AND state = $expected`; a
  heartbeat that matches no row (the run was abandoned) cancels the run, which exits `1` with
  `superseded`. Before the manifest the run executes
  `UPDATE backup_run SET state = 'finalizing' WHERE id = $1 AND state = 'copying' AND
  lease_expires_at > now() + 2 * backup.finalize_timeout`, and writes the manifest only if one
  row changed, with a request deadline of `backup.finalize_timeout`. The same check precedes every
  deletion of the pruning phase. Validation: `backup.finalize_timeout` × 2 < `backup.lease_duration`.
- Read-only commands (`list`, `verify`) are not limited; `verify` is no run: it records one row
  in `backup_verification` at its end (R-BAK-019, Q-BAK-85).

Acceptance criteria:

- Two Jobs created from the CronJob within one second: one exits `0`, the other exits `3` with a
  message naming the first run; the target holds exactly one new `backups/<id>/` directory.
- A run whose pod was deleted with `--grace-period=0 --force`: after `backup.lease_duration`, the
  next run starts, the old row is `abandoned` and its pins are gone.
- `kill -9` of the backup process during `copying`: the Job's retry pod, started at once, waits for
  the lease, the old row becomes `abandoned`, the retry completes, and the Job ends `Complete`. A pod
  of another Job started at the same moment exits `3`.
- A verify pod deleted with `--grace-period=0 --force` records nothing; `QuaderBackupVerifyStale`
  reports the gap after 1.5 times `backup.verify_expected_interval` (Q-BAK-85).

### R-BAK-011 · Configuration
Priority: **MVP** · Covers: OPS-032

Keys under `backup` in `/etc/quader/quader.yaml` (INV-15); the chart renders them from
`config.backup` ([ha-and-helm.md](ha-and-helm.md) R-HA-031). This page owns their names: the
proposals `backup.skip` and `backup.retention.max_age` in R-HA-031 become
`backup.exclude.remote_caches` and `backup.retention.keep_within` (cross-page). The keys
`backup.recovery_window` and `backup.object_versioning` of [ha-and-helm.md](ha-and-helm.md)
R-HA-023 belong to the platform protection and are unrelated; `backup.revocation_journal`
(R-HA-054) is used by the restore's journal replay (R-BAK-024).

```yaml
backup:
  target:
    endpoint: ""                    # default (proposed): empty = AWS endpoint resolution for region
    region: eu-central-1            # example
    bucket: quader-backups           # example; required by every backup command
    prefix: quader                   # default (proposed); same validation as a connection's prefix (R-STOR-030)
    force_path_style: false         # default (proposed)
    allow_insecure_endpoint: false  # default (proposed)
    ca_file: ""                     # default (proposed): system trust store
    storage_class: ""               # default (proposed): bucket default; example: STANDARD_IA
    allow_same_bucket: false        # default (proposed); R-BAK-002
    credentials:                    # the credential keys and semantics of R-STOR-031
      source: default               # default (proposed): default | webIdentity | static
      role_arn: ""                  # example: arn:aws:iam::210987654321:role/quader-backup-writer
      web_identity_token_file: ""
      sts_endpoint: ""
      access_key_id_file: ""        # example: /var/run/secrets/quader/backup-target/access-key-id (set by the chart, R-HA-030)
      secret_access_key_file: ""    # example: /var/run/secrets/quader/backup-target/secret-access-key
      session_token_file: ""
    sse:
      mode: s3                      # default (proposed): s3 | kms | none (R-BAK-026)
      kms_key_id: ""                # example: arn:aws:kms:eu-central-1:210987654321:key/9a8b…
      bucket_key: true              # default (proposed)
  database:
    parallel: 2                     # default (proposed); export connections besides the snapshot connection
    lock_timeout: 60s               # default (proposed); table-lock wait (R-BAK-005)
    migration_wait: 15m             # default (proposed); wait for a running migration's lock (R-BAK-005)
    part_size: 16MiB                # default (proposed); multipart part size of table files
  copy:
    concurrency: 16                 # default (proposed)
    server_side: auto               # default (proposed): auto | always | never
    part_size: 256MiB               # default (proposed); raised so that an object fits 10,000 parts
    check_existing: auto            # default (proposed): auto | always | never
    bytes_per_second: 0             # default (proposed): 0 = unlimited
  compression_level: 3              # default (proposed); zstd level 1–19
  encryption:
    recipients_file: ""             # default: empty, no client-side encryption; example: /etc/quader/backup-recipients/recipients.txt (R-BAK-027)
  signing:                          # R-BAK-033, R-BAK-034
    key_file: ""                    # default: empty, the backup is unsigned and warns; read by create only; example: /var/run/secrets/quader/backup-signing/signing.key
    trusted_keys: []                # default: none; the public keys a backup may be signed with, each the line quader-backup-public-key-v1:… of quader backup keygen
  exclude:
    remote_caches: false            # default (proposed); R-BAK-008
  retention:
    keep_last: 7                    # default (proposed); ≥ 1
    keep_within: 0s                 # default (proposed): 0s = count only; example: 720h
    sweep_interval: 168h            # default (proposed); full pool sweep at least this often (R-BAK-017)
  expected_interval: 24h            # default (proposed); drives QuaderBackupStale and the API's and UI's overdue mark (R-BAK-014)
  verify_expected_interval: 24h     # default; how often a verification is expected: QuaderBackupVerifyStale and the summary's verification.overdue (Q-BAK-85)
  manual_run:                       # read by web replicas for the UI's manual-run command (api-and-ui.md R-API-050, R-UI-048)
    namespace: ""                   # default (proposed): empty; the chart sets the release namespace; example: quader
    cronjob: ""                     # default (proposed): empty; the chart sets <fullname>-backup; example: quader-backup
  lease_duration: 5m                # default (proposed)
  heartbeat_interval: 15s           # default (proposed)
  stall_timeout: 30m                # default (proposed); a run without progress for this long cancels itself (R-BAK-013)
  finalize_timeout: 30s             # default (proposed); 2 × finalize_timeout < lease_duration
  verify_sample: 1000               # default (proposed); pool objects HEAD-checked before each manifest
  run_history: 2160h                # default (proposed); backup_run and backup_verification rows kept 90 days
```

- Validation at the start of every backup command; a violation exits `2` and names the key:
  `keep_last ≥ 1`; `heartbeat_interval × 4 ≤ lease_duration`; `finalize_timeout × 2 <
  lease_duration`; `database.migration_wait < stall_timeout`; `part_size ≥ 5MiB`; target prefix
  rules of R-STOR-030; R-BAK-002's bucket rule; every element of `signing.trusted_keys` a public key; the key of `signing.key_file`
  readable and its public half trusted (R-BAK-033).
- The web and worker roles read `backup.expected_interval` and `backup.verify_expected_interval` (for metrics, the API and the UI) and
  `backup.manual_run` (for the UI's manual-run command), and never the target credentials
  (`backup.target.credentials`, R-BAK-015). The chart renders the target credentials only into
  backup and restore pods.
- `backup.manual_run.namespace` and `backup.manual_run.cronjob` default to empty; the chart sets
  them to the release namespace and `<fullname>-backup` ([ha-and-helm.md](ha-and-helm.md)
  R-HA-030, R-HA-060, cross-page; [api-and-ui.md](api-and-ui.md) Q-API-10). Empty values make the
  UI show placeholders (R-UI-048).
- Every key can be overridden by an environment variable per INV-15, for example
  `QUADER_BACKUP_TARGET_BUCKET`.

Acceptance criteria:

- `backup.heartbeat_interval: 2m` with `lease_duration: 5m` makes `quader backup create` exit `2`
  and name both keys.
- A web pod rendered by the chart has no file and no environment variable carrying the target
  credentials (`kubectl exec … -- ls /var/run/secrets` and `env` checks in the chart test).

### R-BAK-012 · Kubernetes CronJob, manual runs and restore Job
Priority: **MVP** · Covers: OPS-032, OPS-035

[ha-and-helm.md](ha-and-helm.md) R-HA-060 renders the backup CronJob `<fullname>-backup` (with
`backup.enabled: true`; the backup is off by default, Q-BAK-9), the restore Job `<fullname>-restore` (with
`restore.enabled: true`; an ordinary Job, not a Helm hook, [ha-and-helm.md](ha-and-helm.md)
Q-HA-18), their ServiceAccounts, Secrets and scratch volume; R-HA-031 holds the values. This
requirement states what the commands need from those Jobs. A value of R-HA-060 that contradicts
it is listed as a cross-page change.

| Need of the command | Job field | Why |
|---|---|---|
| Retries are decided by exit code | `restartPolicy: Never`; `podFailurePolicy` with `DisruptionTarget` → `Ignore` first, then exit codes `2`, `3`, `4` and `6` → `FailJob` | An eviction must not consume `backoffLimit`; a configuration error, a live concurrent run, a foreign target or a failed restore precondition cannot be fixed by a retry. `75` and `1` are retried. `podFailurePolicy` is stable since Kubernetes 1.31 and requires `restartPolicy: Never` ([Job](https://kubernetes.io/docs/concepts/workloads/controllers/job/)) |
| Room for retries | `backoffLimit` ≥ 2: `backup.backoffLimit` (default 2) for the CronJob's Jobs, `restore.backoffLimit` (default 2) for the restore Job, which takes the same pod failure policy | A crash or a database failover (exit `75`) is followed by a retry that resumes (R-BAK-010, R-BAK-021); a restore retry continues from its anchor (Q-BAK-10) |
| No wall-clock limit shorter than a run | `activeDeadlineSeconds` not rendered by default (`backup.activeDeadlineSeconds` and `restore.activeDeadlineSeconds` 0) | A first full backup of a large installation runs longer than any fixed limit (Q-BAK-2); a hung run cancels itself (R-BAK-013, Q-BAK-11) |
| Overlap | `concurrencyPolicy: Forbid` | First line of R-BAK-010; the database decides |
| Clean shutdown | `terminationGracePeriodSeconds` ≥ 30 | Time to end the run as `interrupted` (below) |
| Scratch | `TMPDIR` on `/tmp`, R-HA-060's only volume of the chart's own (the operator's `extraVolumes` of the Job's values come on top): an `emptyDir` with `backup.tmpSizeLimit` (default 256Mi), in backup and restore pods alike | Table files and blob copies stream; the commands use at most 64 MiB of it. No ReadWriteMany or persistent volume (INV-13) |
| Memory | `limits.memory` ≥ 512 MiB | Bounded by `database.parallel × 2 × database.part_size` plus copy buffers, about 100 MiB with defaults |
| Credentials | Target credentials only in backup and restore pods; no Valkey credentials in either; the key ring only in the restore pod | R-BAK-015; the restore never touches Valkey (R-BAK-022); R-BAK-020 check 3 needs the key ring |
| Signing key | A volume of the backup pod only, from `backup.signing.existingSecret`; the public keys are configuration, so every Job has them | Whoever holds the key can make a backup a restore takes (R-BAK-033) |
| Autoscaler | Pod annotation `cluster-autoscaler.kubernetes.io/safe-to-evict: "false"` | Only the cluster autoscaler's scale-down reads it: consolidation does not restart a multi-hour run. `kubectl drain` and the Eviction API ignore it, so a drain never waits (below) |

- **Node drain.** No PodDisruptionBudget selects backup or restore pods, and they are evicted
  like any pod without one: a drain never waits for a backup. On `SIGTERM` the run stops copying,
  aborts its open multipart uploads (best effort), sets its row to `interrupted`, deletes its pins,
  sets `hold = 'none'` and exits `75` within the grace period. The Job then starts a new pod,
  whose run starts over with a new snapshot and skips the objects its predecessor already copied
  (`check_existing: auto`). A restore pod that is evicted resumes in the next pod (R-BAK-021).
- **Manual run.** `kubectl -n quader create job --from=cronjob/quader-backup quader-backup-manual-$(date +%s)`.
  The Job copies the CronJob's arguments, so the run records `trigger: schedule`; its `pod` column
  starts with the Job name, which tells manual runs apart. The UI shows this command filled from
  `backup.manual_run` (R-BAK-011) and keeps the Job name within 63 characters
  ([api-and-ui.md](api-and-ui.md) R-UI-048). No API endpoint starts a backup
  ([api-and-ui.md](api-and-ui.md) Q-API-10): the replicas hold no Kubernetes permissions (R-HA-033)
  and no target credentials.
- **Adoption.** The chart value `backup.adoptTarget` (default `false`) adds `--adopt-target` to the
  CronJob's arguments (R-BAK-002, cross-page R-HA-060, R-HA-031); `kubectl create job --from`
  cannot add an argument to a single run.
- **Restore Job** ([ha-and-helm.md](ha-and-helm.md) Q-HA-18). R-HA-060 renders it as an ordinary
  Job, not a `pre-install` or `pre-upgrade` hook, that runs `quader backup restore
  <restore.backupId>`. Helm does not wait for it, so a restore that takes many hours meets no Helm
  or GitOps timeout; the operator waits with `kubectl wait` (R-BAK-021). While `restore.enabled`
  is set:
  - both roles are at zero: the chart refuses a `web` or `worker` replica count above 0 or enabled
    autoscaling ([ha-and-helm.md](ha-and-helm.md) R-HA-029), so nothing writes to the installation
    during the restore;
  - no migration hook Job is rendered, because the restore applies the migrations itself, up to
    the backup's step before the load and the rest after it (R-BAK-021 steps 2 and 5, R-BAK-023);
  - the backup CronJob is rendered suspended.

  The Job runs as its own ServiceAccount `<fullname>-restore`, whose cloud identity holds the
  target reader, blob writer and journal reader rows of R-BAK-015; neither the backup account nor
  the replicas' account fits. It takes `restore.backoffLimit` (default 2) and the backup Job's pod
  failure policy (table above). `restore.skipRevocationJournal` (default `false`) adds
  `--skip-revocation-journal` (R-BAK-024), `restore.acceptUnauthenticated` with the backup's ID `--accept-unauthenticated`
  (R-BAK-035).

Acceptance criteria:

- `helm template` with `backup.enabled: true` and no target bucket fails and names
  `config.backup.target.bucket` and `backup.enabled`; with the default `backup.enabled: false` it
  renders no CronJob and needs no target bucket.
- `kubectl drain --ignore-daemonsets --delete-emptydir-data` of the node running a backup pod
  finishes without waiting for it; the run ends `interrupted`, the eviction does not count against
  `backoffLimit` (a test with `backoffLimit: 0` still ends `Complete`), a new pod starts, its run
  completes, and `QuaderBackupFailed` does not fire.
- In a pod of the CronJob, `quader backup create` exits `3` while another live run is active, and
  the Job ends `Failed` without a retry (`podFailurePolicy`).
- `quader backup create` started by hand while `restore_in_progress` is set exits `75` and writes
  nothing to the target.
- Draining the node of the restore pod during R-BAK-021 step 3 ends with the restore Job
  `Complete`, also with `restore.backoffLimit: 0`, and the `kubectl wait` of R-BAK-021 returning
  success.

### R-BAK-013 · Exit codes, interruption and resumption
Priority: **MVP** · Covers: OPS-032

| Code | Meaning | Commands |
|---|---|---|
| `0` | Success; also `completed_with_warnings` | all |
| `1` | Failed: an error the run could not handle (`hold_lost`, `superseded`, `pool_damaged`, store or database error after retries); details in the log and `backup_run.error` | all |
| `2` | Usage or configuration error | all |
| `3` | Refused: another target-writing run is alive (R-BAK-010) | `create`, `delete` |
| `4` | Refused: the target belongs to another installation or incarnation, or an adoption's condition does not hold | `create`, `delete` |
| `5` | Findings: `verify` found missing, damaged or mismatching objects | `verify` |
| `6` | Restore or format precondition not met (R-BAK-020; unknown manifest format; a restore of a backup no trusted key signed, `backup_not_authenticated`, or whose manifest differs from its record in the journal, `backup_record_mismatch`) | `restore`, `verify` |
| `75` | Temporary failure: database or target unreachable, lock or migration wait timed out, restore in progress, stalled, interrupted by `SIGTERM`; retrying later is useful | all |

- A failed or interrupted `create` leaves objects under `backups/<id>/` without a manifest and
  possibly new pool objects. Both are harmless: the directory is incomplete and removed by
  retention; the pool objects are reused by the next run or removed by the pool sweep.
- A run never continues another run's snapshot, which ends with its transaction. Resumption is at
  the blob level: the next run copies only what is neither in the previous complete backup nor,
  with `check_existing: auto`, already in the pool.
- A PostgreSQL failover during a run breaks its connections; the run exits `75` and the Job
  retries within `backoffLimit`. The retry waits for the broken run's lease (R-BAK-010). The hold
  row may be lost with asynchronous replication; that affects only liveness (R-BAK-007).
- **Stall detection** (Q-BAK-11). The heartbeat renews the lease only while the run makes
  progress; a renewal that could not be stored is made by the next heartbeat, and is no progress
  itself. Progress is any exported row batch, inserted pin batch, confirmed object or part
  copy, listing page or deletion batch, and any wait for a lock within its configured bound. A
  run without progress for `backup.stall_timeout` ends as `failed` with `stalled`, deletes its
  pins and exits `75`, so the Job retries it. A hung run therefore never holds pins, the slot of
  R-BAK-010 or the CronJob's `Forbid` for longer than `stall_timeout`, without a wall-clock limit
  that would also end a healthy long run. `restore` applies the same rule; `verify`, which has no
  run row, keeps it in process: a verification without progress for `stall_timeout` ends `failed`
  with `stalled` and exits `75` (Q-BAK-85).
- **A hung database connection of a restore** ends whatever hangs. The pod exits `75` and the Job's next one resumes.

  | What hangs | What ends it |
  |---|---|
  | The route or the server is gone, nothing is acknowledged | The kernel, within about 30 s (`database.keepalive`, R-HA-015) |
  | The server accepts the connection and answers nothing, while the session opens | `database.connect_timeout` per attempt, `database.retry.max_elapsed` in all |
  | The same later | The stall detection; one long statement counts as progress for four times `stall_timeout` first |

Acceptance criteria:

- A run killed during `copying` and retried copies, on the retry, only digests whose pool objects
  are missing: the S3 store's request log shows no `CopyObject` or `PutObject` for objects already
  present.
- With `backup.stall_timeout: 1m` and a fault-injected target that accepts connections but never
  answers, the run ends `failed` with `stalled` after about one minute, its pins are gone, and the
  Job's next pod starts.
- Every row of the table is produced by a test that runs the command in the matching situation.

### R-BAK-014 · Run visibility: API, metrics, alerts and audit
Priority: **MVP** · Covers: OPS-032, OPS-012

**API** ([api-and-ui.md](api-and-ui.md) R-API-050; capability `settings:read`,
[authorization.md](authorization.md) R-AUTHZ-010):

| Method and path | Result |
|---|---|
| `GET /api/v1/system/backups` | Runs from `backup_run`, newest first, cursor-paged: `id`, `operation`, `backupId`, `state`, `trigger`, `pod`, `quaderVersion`, `target`, `startedAt`, `heartbeatAt`, `leaseExpired`, `finishedAt`, `snapshotAt`, `progress`, `result`, `error` |
| `GET /api/v1/system/backups/{runId}` | One run |
| `GET /api/v1/system/backups/summary` | Status of the backup job: `expectedIntervalSeconds`, `lastSuccessAt`, `overdue`, the last failure, the active run, the stored backups and the retention that produced them (R-BAK-016), the target, the restore origin, the manual-run command (`backup.manual_run`, R-BAK-011) and `verification`, the newest verification of the target (R-BAK-019) |
| `GET /api/v1/system/backups/verifications` | The verifications from `backup_verification`, newest first, cursor-paged (Q-BAK-85); each with `blobs`, the blobs its findings name by their SHA-256, size, number of items and first item, so the screen names a blob by the file that holds it ([Q-API-525](api-and-ui.md#q-api-525--a-verifications-findings-carry-the-blobs-they-name-a-builds-version-its-build-time)) |

The replicas read only `backup_run`, `backup_verification`, `system_state` and their configuration; they never hold
target credentials, so the API shows runs and what the newest listing run recorded, not the
target's live contents (`quader backup list` does that). `leaseExpired` is true for a run in an
active state whose lease has passed (R-BAK-010). The UI ([api-and-ui.md](api-and-ui.md) R-UI-048)
shows the runs, the last success, the stored backups and an overdue mark after
1.5 × `backup.expected_interval`, the condition of `QuaderBackupStale`.

**Metrics** (families for [operations-and-observability.md](operations-and-observability.md)
R-OPS-008). Gauges are read from PostgreSQL by every web and worker replica, so every replica
reports the same value and dashboards use `max` (R-OPS-007). A replica computes all `backup_run`
gauges in one evaluation of single-row reads on that small table (Q-BAK-35) and reuses the result
for 30 s, so the database load of these gauges grows with the replica count only by one cheap
evaluation per replica and interval; no gauge counts `backup_blob_pin`, which holds one row per blob during a first backup. A backup or
verify pod opens no port (Q-BAK-85): every family is a replica's.

| Family | Type | Labels | Meaning |
|---|---|---|---|
| `quader_backup_last_success_timestamp_seconds` | gauge | — | `finished_at` of the newest `completed` or `completed_with_warnings` create run |
| `quader_backup_last_failure_timestamp_seconds` | gauge | — | The newest of: `finished_at` of a `failed` or `abandoned` create run, and `lease_expires_at` of a create run that is still in an active state with an expired lease. `interrupted` runs do not count: a drain is not a failure |
| `quader_backup_expected_interval_seconds` | gauge | — | `backup.expected_interval`, from the replica's configuration |
| `quader_backup_last_duration_seconds` | gauge | — | Duration of the newest successful create run |
| `quader_backup_last_database_bytes`, `quader_backup_last_blob_bytes`, `quader_backup_last_copied_bytes` | gauge | — | From the newest successful run's result |
| `quader_backup_running` | gauge | `operation` (`create`, `delete`), `state` | 1 for the operation and state of the active run with a valid lease, if any |
| `quader_backup_running_seconds` | gauge | — | Age of the active create or delete run with a valid lease, else 0 |
| `quader_backup_gc_hold` | gauge | `mode` (`all`, `pinned`) | 1 while a valid hold of that kind exists |
| `quader_backup_pinned_blobs` | gauge | — | Pins left, from the active run's `progress` (written by its heartbeat) |
| `quader_backup_snapshot_open_seconds` | gauge | — | Age of the active run's open snapshot, else 0 |
| `quader_backup_source_blobs_damaged` | gauge | — | `blobs.damaged` count of the newest successful run |
| `quader_backup_last_verify_timestamp_seconds`, `quader_backup_last_verify_findings` | gauge | — | `finished_at` and `findings_count` of the newest verification that ended `completed` or `failed` (`backup_verification`, Q-BAK-85); 0 before the first |
| `quader_backup_verified_snapshot_timestamp_seconds` | gauge | — | `snapshotAt` of the newest complete backup that verification found in the target; no series while it found none |
| `quader_backup_verify_expected_interval_seconds` | gauge | — | `backup.verify_expected_interval`, from the replica's configuration |
| `quader_gc_candidates_held_total` | counter | — | Collection candidates kept by a backup hold (R-BAK-007; storage.md) |

**Alerts** (PrometheusRule of [ha-and-helm.md](ha-and-helm.md) R-HA-045). The names
`QuaderBackupStale` and `QuaderBackupFailed` are R-HA-045's; this page gives their expressions, and
R-HA-045 takes them over (cross-page):

| Alert | Expression (sketch) | For |
|---|---|---|
| `QuaderBackupStale` | `time() - max(quader_backup_last_success_timestamp_seconds) > 1.5 * max(quader_backup_expected_interval_seconds)`, or `quader_backup_last_success_timestamp_seconds` absent for longer than `expected_interval` | 0m |
| `QuaderBackupFailed` | `max(quader_backup_last_failure_timestamp_seconds) > max(quader_backup_last_success_timestamp_seconds)` | 0m |
| `QuaderBackupRunningLong` | `max(quader_backup_running_seconds) > 0.5 * max(quader_backup_expected_interval_seconds)` | 0m |
| `QuaderBackupGlobalHoldLong` | `max(quader_backup_gc_hold{mode="all"}) == 1` | 30m |
| `QuaderBackupSourceDamage` | `max(quader_backup_source_blobs_damaged) > 0` | 0m |
| `QuaderBackupVerifyFindings` | `max(quader_backup_last_verify_findings) > 0` | 0m |
| `QuaderBackupVerifyStale` | `time() - (max(quader_backup_last_verify_timestamp_seconds) > 0) > 1.5 * max(quader_backup_verify_expected_interval_seconds)`, or the timestamp 0 for longer than `verify_expected_interval` | 0m |
| `QuaderBackupTargetBehind` | `max(quader_backup_last_verify_timestamp_seconds) - max(quader_backup_verified_snapshot_timestamp_seconds) > 1.5 * max(quader_backup_expected_interval_seconds)` | 0m |

- One threshold source. `QuaderBackupStale` reads `backup.expected_interval` through its gauge, the
  same value that the summary returns as `expectedIntervalSeconds`. The API's `overdue` uses the
  same condition, older than 1.5 × the expected interval ([api-and-ui.md](api-and-ui.md)
  R-API-050), and the UI's overdue mark shows it, so API, UI and alert agree. The chart values of
  R-HA-031 therefore carry no separate staleness threshold.
- `QuaderBackupFailed` needs no kube-state-metrics and resolves with the next success. R-HA-045's
  current expression, `kube_job_status_failed{…} > 0`, keeps firing for as long as the failed Job
  object is kept by `failedJobsHistoryLimit`, also after later runs succeeded (cross-page).
- Only with the backup. The chart renders these eight alerts only while `backup.enabled` is true
  ([ha-and-helm.md](ha-and-helm.md) R-HA-045, Q-BAK-9): without the CronJob no run ever succeeds,
  and the clause of `QuaderBackupStale` for a backup that never succeeded would fire on every
  installation that leaves the backup off. `QuaderBackupVerifyStale` and `QuaderBackupTargetBehind`
  are left out also while `backup.verify.suspend` is set.
- The target, not the run table. `QuaderBackupTargetBehind` compares what the verification found in
  the target with the backup's own overdue bound, so a success the run table records but the target
  does not hold (H-555) shows up within one verification (Q-BAK-85).

**Audit events** (catalog of
[operations-and-observability.md](operations-and-observability.md) R-OPS-016, cross-page), actor
`system:backup`, written to the source database by the run:
`system.backup.completed` (`backupId`, `outcome`, `databaseBytes`, `blobsCopied`, `damaged`, `snapshotAt`, `manifestSha256`),
`system.backup.failed` (`backupId`, `code`), `system.backup.deleted` (`backupId`, `reason`:
`retention` or `manual`), `system.backup.target_adopted` (`previousIncarnation`). `system.backup.completed` has the
outcome `success` for a run that ended `completed` and `warning` for one that ended `completed_with_warnings`
([Q-BAK-61](#q-bak-61--the-completed-event-of-a-run-with-warnings-is-a-warning)): the backup exists, and the audit log marks the
run as one an administrator should look at; `system.backup.failed` has the outcome `failure`. A restore writes
`system.restored` into the restored database with `source: "backup"`, `backupId`, `snapshotAt` (R-BAK-021), and what the restore knew of
the backup's maker: `signature`, `signatureKeyId` and, where the operator took it without, `acceptedUnauthenticated` (R-BAK-035),
`backupRecord` (`same`, `none`, `different`) and `newerBackups`, a number (R-BAK-020 check 8).

`system.backup.completed` is journaled (R-HA-054): its entry `{backupId, snapshotAt, manifestSha256}` is the record that a restore
compares with (R-BAK-020 check 8). `backup_record_event()` builds the entry itself from the three values, whose form it checks, for this
event alone. The replay changes nothing for it and prints no line. The run tries to record it three times, as it does its run row; after
that it still ends completed, and its log names the backup as not recorded.

Acceptance criteria:

- A completed event that fails once is recorded by the next attempt; one that always fails leaves the run completed and a log line
  that names the backup (`TestR_BAK_014_TheCompletedEventIsTriedAsOftenAsTheRunRow`).
- After a successful run, `quader_backup_last_success_timestamp_seconds` on every web and worker
  replica equals the run's `finished_at` within 30 s plus one scrape.
- With `backup.expected_interval: 1h` and the CronJob suspended, `QuaderBackupStale` fires 90
  minutes after the last success (rule test with `promtool test rules`).
- A run ended `interrupted` by a drain, followed by a successful retry, never makes
  `QuaderBackupFailed` fire; a run that ends `failed` makes it fire until the next success
  (rule test).
- While a first backup with 400,000 pins runs, no `SELECT count(*) FROM backup_blob_pin` appears in
  `pg_stat_statements`.
- `GET /api/v1/system/backups` without `settings:read` answers `403`.

### R-BAK-015 · Credentials and privileges of the backup role
Priority: **MVP** · Covers: OPS-033

| Principal | Used by | Permissions | Never |
|---|---|---|---|
| Target writer | `create`, `delete` | On `<target bucket>/<prefix>/*`: `s3:GetObject`, `s3:PutObject`, `s3:DeleteObject`, `s3:AbortMultipartUpload`, `s3:ListMultipartUploadParts`; on the bucket: `s3:ListBucket` (conditioned on the prefix), `s3:ListBucketMultipartUploads`; for server-side copy additionally `s3:GetObject` on `<blob bucket>/<blob prefix>/sha256/*`; with SSE-KMS `kms:GenerateDataKey`, `kms:Decrypt` | `s3:DeleteObjectVersion`, `s3:BypassGovernanceRetention`, `s3:PutBucket*`, `s3:PutLifecycleConfiguration` |
| Target reader | `list`, `verify`, `restore` | `s3:GetObject` on the prefix, `s3:ListBucket`; with SSE-KMS `kms:Decrypt`. The chart's `secrets.backupTargetReader` in the verify and restore pods (empty: the writer's keys) | Any write |
| Source blob reader | `create` (streaming copy) | `s3:GetObject` on `<blob prefix>/sha256/*` of each connection (R-BAK-030), and `s3:ListBucket` on its bucket, so that a missing copy is told from a refused one: the backup takes the next copy for a missing one and ends at a refused one; with SSE-KMS `kms:Decrypt` | Any write or delete on any connection's bucket |
| Blob writer | `restore` | The runtime permissions of [storage.md](storage.md) R-STOR-031 on the new installation's prefix | — |
| Journal reader | `restore` (R-BAK-024) | `s3:GetObject` on `<source blob prefix>/_journal/*` and `s3:ListBucket` conditioned on that prefix, in each of the source's connections' buckets (R-BAK-030); with versioning also `s3:ListBucketVersions` and `s3:GetObjectVersion` | Any write |
| Database: backup role | `create`, `delete` | `SELECT` on every table of the schema; `INSERT`, `UPDATE`, `DELETE` on `backup_run`, `backup_blob_pin` and `backup_pool_damage`; `EXECUTE` on `backup_record_event()` (Q-BAK-50) | DDL; DML on other tables, `backup_verification` included; `INSERT` on `audit_event` |
| Database: runtime login | `verify` of the CronJob `<fullname>-backup-verify` (Q-BAK-85) | The replicas' privileges (R-HA-014); it writes `backup_verification` and the marks of `backup_pool_damage` | — |
| Database: owner | `restore` | The migration credential of [ha-and-helm.md](ha-and-helm.md) R-HA-014 | — |

- **Separation.** Target credentials exist only in backup and restore pods. Web and worker pods
  never receive them, so a compromised replica can neither read nor delete backups. The backup
  ServiceAccount maps to its own cloud identity under workload identity, and so does the restore
  Job's ServiceAccount `<fullname>-restore`, which holds the target reader, blob writer and journal
  reader rows above ([ha-and-helm.md](ha-and-helm.md) R-HA-060, Q-HA-18): the backup account may
  not write blobs, and the replicas' account has no access to the target. The verify CronJob's
  ServiceAccount `<fullname>-backup-verify` maps to a target reader of its own (Q-BAK-85). No such
  pod holds Valkey credentials, and the backup and verify pods hold no key ring (R-BAK-012). The key that signs backups is in the
  backup pod only (R-BAK-033). The restore pod holds the key ring (R-BAK-020), and so does
  the post-restore Job of R-HA-025 when it replays the journal ([Q-HA-591](ha-and-helm.md#q-ha-591--the-post-restore-job-mounts-the-key-ring-when-it-replays-the-journal)).
- **Database role.** The backup pod's database credential is `secrets.databaseBackup`
  ([ha-and-helm.md](ha-and-helm.md) R-HA-030, R-HA-060). In two-role mode, the database
  administrator creates the login role behind it once (Quader never creates roles, R-HA-014;
  cross-page):

  ```sql
  CREATE ROLE quader_backup LOGIN PASSWORD :'backup_password';
  GRANT CONNECT ON DATABASE quader TO quader_backup;
  GRANT USAGE ON SCHEMA quader TO quader_backup;
  ```

  When `database.backup_role` names it, `quader migrate` (run as the owner) grants the rest after
  applying the steps, idempotently on every run, so tables added by later migrations are covered:

  ```sql
  GRANT SELECT ON ALL TABLES IN SCHEMA quader TO quader_backup;
  GRANT SELECT ON ALL SEQUENCES IN SCHEMA quader TO quader_backup;
  GRANT INSERT, UPDATE, DELETE ON backup_run, backup_blob_pin, backup_pool_damage TO quader_backup;
  GRANT EXECUTE ON FUNCTION backup_record_event(text, text, text, text, jsonb) TO quader_backup;
  ALTER DEFAULT PRIVILEGES IN SCHEMA quader GRANT SELECT ON TABLES TO quader_backup;
  ```

  The backup writes its audit events through `backup_record_event()`, a `SECURITY DEFINER` function of the schema owner that
  accepts the four events of R-BAK-014 with the outcome `success` or `failure`, and `system.backup.completed` also with
  `warning` (Q-BAK-61), and writes them as the actor `system:backup` (Q-BAK-50); the login has no `INSERT` on `audit_event`,
  so a compromised backup pod cannot write any other event. For `system.backup.completed` the function also writes the journal's record of
  the backup (R-BAK-014) and refuses a missing or malformed value; the login has no `INSERT` on `revocation_outbox`. The migration records the role it granted (`system_state` key `backup_role`) and, when `database.backup_role` names another
  role or none, revokes from the former role exactly what it granted.

  The default privileges cover tables the owner creates between two migration runs, such as the
  monthly `audit_event` partitions of `audit_maintain_partitions()`
  ([operations-and-observability.md](operations-and-observability.md) R-OPS-015), so the export's
  `LOCK TABLE`, which also locks every partition, never meets a partition the role cannot read.
  `SELECT` on the partitioned parent suffices for reading `audit_event`; `LOCK TABLE … IN ACCESS
  SHARE MODE` needs only `SELECT` (R-BAK-005). `create` checks these grants at start
  (`has_table_privilege`) and exits `2` naming a missing one; `quader migrate` runs the same check on `database.backup_role` after
  its grants and stops naming what did not take effect ([Q-BAK-132](#q-bak-132--one-check-holds-the-backup-role-to-its-grants-at-both-places),
  R-HA-014). In single-role mode, or when no
  backup credential is configured, the run uses the runtime credential and logs a warning.
  Restore uses the owner credential, because it runs migrations and disables triggers
  (R-BAK-021).
- **Hardening of the target** (recommended, documented, not enforced): a bucket in another account
  or project than the blob bucket; S3 Versioning with Object Lock default retention of at least
  `keep_last × expected_interval`; a lifecycle rule that expires noncurrent versions after that.
  With Object Lock a simple `DELETE` from the prune only adds a delete marker, and a locked
  version cannot be deleted without `s3:BypassGovernanceRetention`
  ([Object Lock](https://docs.aws.amazon.com/AmazonS3/latest/userguide/object-lock.html)), so a
  compromised backup role cannot destroy backups within the lock period. Use
  `backup.copy.check_existing: always` there, so re-copies do not create extra versions. A
  lifecycle rule `AbortIncompleteMultipartUpload` (7 days, *example*) removes the parts of uploads
  that an evicted or killed run could not abort.

Acceptance criteria:

- With an IAM policy limited to the target-writer row, `create`, prune and `delete` succeed, and
  `aws s3api delete-object --version-id …` with the same credential fails with `AccessDenied`.
- With the `quader_backup` role, `create` succeeds and `psql -U quader_backup -c 'DELETE FROM
  quader.items'` fails with `42501`.
- A restore started with the `quader_backup` credential exits `6` and names the missing owner
  privilege.

## Retention

### R-BAK-016 · Retention and deletion of backups
Priority: **MVP** · Covers: OPS-032

- **Policy.** A complete backup is deleted when it is not among the `backup.retention.keep_last`
  newest complete backups of the target *and* is older than `backup.retention.keep_within`. The
  newest complete backup is never deleted by retention. Backups of earlier incarnations in the
  same target are subject to the same policy. A refused backup is not complete: it fills no place of `keep_last`, and retention never
  deletes it (R-BAK-034).
- **When.** At the end of every successful `create` (state `pruning`, unless `--no-prune`), and by
  `quader backup prune`. `quader backup delete <id> [--yes]` deletes one backup regardless of the
  policy, a refused one included; a deletion that leaves the target without a complete backup needs `--allow-last`. Both are
  target-writing runs (R-BAK-010).
- **Order.** A backup is deleted manifest first, so it stops being a backup at once; then its other
  objects. Incomplete directories are deleted when they are older than the newest complete backup
  and do not belong to the active run.
- **Pool.** After any deletion, the pool sweep of R-BAK-017 runs in the same run.
- **Reporting.** The run's result carries `backupsDeleted` (IDs), `incompleteDeleted`,
  `poolObjectsDeleted` and `poolBytesReclaimed`; each deleted backup writes
  `system.backup.deleted`; a `create` records `signatureKeyId`, the key it signed with. Every create or delete run that lists the
  target also records in `result`:
  - `retention: {keepLast, keepWithinSeconds}`, as applied;
  - `retained`, the complete backups left after its deletions, each with `backupId`, `snapshotAt`,
    `quaderVersion`, `schemaStep`, `databaseBytes`, `blobCount`, `blobBytes`, `damaged`, `signature` and `signatureKeyId` (R-BAK-034), and
    `poolKeyIds` and `sealedKeyIds`, copied
    from `storageKeys.pool` and `storageKeys.sealed` of that backup's manifest (R-BAK-003); a manifest without `storageKeys` gives
    `null`, which the destruction of a retired connection's keys counts as unknown ([storage.md](storage.md) R-STOR-100, R-BAK-032);
  - `refused`, the refused backups left, each with `backupId`, `signature` and `signatureKeyId`, and one warning that names the first ten
    (R-BAK-034).

  [api-and-ui.md](api-and-ui.md) R-API-050 shows the newest such record as `storedBackups` and
  `retention` (Q-API-11). A `create` with `--no-prune` skips the pruning phase, takes no retention
  listing and records neither field.

Acceptance criteria:

- With `keep_last: 2` and three complete backups A < B < C sharing blobs, the run that creates C
  deletes A; `quader backup verify B` and `verify C` report no findings; a blob referenced only by
  A is gone from the pool.
- `quader backup delete <newest>` without `--allow-last` on a target with one backup exits `2`.

### R-BAK-017 · Pool sweep
Priority: **MVP** · Covers: OPS-032

Deleting old backups MUST NOT break the shared blobs of newer ones.

1. After the deletions of R-BAK-016, the run lists the complete backups again and merges their
   blob lists (minus their `blobs.damaged`) into one sorted stream of pool names (the digest, and for an encrypted pool object
   `.<key id>` after it, R-BAK-032): the *keep set*.
2. It lists `pool/sha256/` with `ListObjectsV2`, which returns keys in lexicographic order for
   general purpose buckets ([ListObjectsV2](https://docs.aws.amazon.com/AmazonS3/latest/API/API_ListObjectsV2.html)),
   so the listing and the keep set merge in one pass; `.` sorts before every hex digit, so a digest's plain object comes before its
   encrypted ones and both before the next digest.
3. A pool object whose pool name is not in the keep set is deleted (`DeleteObjects`, up to 1,000 keys
   per request, or `DeleteObject`).
4. A key that arrives out of order, or does not match the pool layout (a digest, optionally followed by `.` and an identifier of a storage
   key), stops the sweep: nothing
   more is deleted, foreign keys are reported, and the run ends `completed_with_warnings`.
   Directory buckets, which do not list in order, are therefore not supported as targets.
5. While the target holds a refused backup, nothing is swept: its blob list is not read, so what it needs cannot be kept, and a genuine
   backup whose signature somebody spoiled must not lose its blobs to Quader itself (R-BAK-034). A blob list is hashed against its
   manifest and read a second time for the merge; one that was written again in between stops the sweep
   ([Q-BAK-148](#q-bak-148--a-blob-list-is-held-to-its-manifest-at-every-read)).

- The sweep runs when the run deleted a backup or an incomplete directory, and otherwise at least
  every `backup.retention.sweep_interval`, so pool objects left by failed runs are reclaimed.
- **Why it is safe.** A pool object is deleted only if no remaining complete backup lists it. Every
  newer backup's list is part of the keep set, and manifests are immutable, so none of its objects
  is deleted. No `create` runs concurrently (R-BAK-010), so no run can rely on an object the sweep
  is about to delete. The keep set is read after the deletions of R-BAK-016, so a deleted backup
  protects nothing.

Acceptance criteria:

- A pool object written by hand under `pool/sha256/` with a valid key and no backup listing it is
  deleted by the next sweep; an object named `pool/sha256/junk` stops the sweep and is reported.
- The property test of R-BAK-007 extended with retention runs never produces a complete backup
  whose listed, undamaged digest is missing from the pool.

## Inspection

### R-BAK-018 · Listing backups
Priority: **MVP** · Covers: OPS-032

`quader backup list [--all] [--json]` reads the target (target-reader credential) and prints one
line per backup, newest first: ID, state (`complete`, or `incomplete` with `--all`), snapshot time,
Quader version, schema step, database bytes, referenced blob count and bytes, blobs copied by that
run, options, key IDs, incarnation, whether the backup is damaged (`blobs.damaged` not
empty), and its signature: `verified` or `not_checked` with the key's identifier, or `unsigned` (R-BAK-034). A refused backup is always
listed, as `refused` with the reason and nothing of its manifest. It writes nothing. `--json` prints the same as an array of objects
(`signature`, `signatureKeyId`, `refused`).

Acceptance criteria:

- After two runs, `quader backup list --json | jq length` is 2 and the newest entry's `schemaStep`
  equals `quader migrate status`'s highest applied step.

### R-BAK-019 · Verifying backups
Priority: **MVP** · Covers: OPS-033

`quader backup verify <id> | --latest | --all [--deep] [--identity-file <path>] [--bytes-per-second N] [--trigger schedule|manual]`
checks backups without changing them. `--latest` and `--all` select from the target's listing, never from the run table; a target
without a complete backup is a finding (`missing`, object `<prefix>/backups/`), exit `5`. `--latest` is the newest complete backup and
every refused one that is newer. Nothing of the checks reads plaintext, so a
backup encrypted client-side is verified without its key; an `--identity-file` that is given must open it (R-BAK-027). The checks:

- the manifest is signed with a trusted key, where one is trusted (R-BAK-034); otherwise that is the backup's one finding and nothing
  else of it is looked at;
- the manifest parses, has a known `format` and names the target's installation;
- every table file and the blob list exist, and their SHA-256 and sizes match the manifest
  (downloaded and hashed; table files are small next to the blobs);
- every digest of the blob list that is not in `blobs.damaged` has the pool object its line names (R-BAK-032) of the listed
  size (`HeadObject`; an encrypted one of the stored size `S(L)` of the listed size, R-BAK-031);
- with `--deep`, every such pool object is downloaded and its SHA-256 recomputed, throttled to
  `--bytes-per-second`; a pool object of an encrypted connection is checked as R-BAK-031 says, fully only
  with `--key-ring <dir>`.

Findings are printed one per line (`missing`, `size_mismatch`, `digest_mismatch`,
`file_checksum_mismatch`, `backup_not_authenticated` with the reason); a backup that retention deleted while it was verified has none, only an entry in `superseded`. At its end
the verification records one row in `backup_verification` (scope, trigger, the newest complete backup of the listing and its snapshot
time, the number of complete backups, every finding counted, the first 1,000 stored), with the database login the pod holds; every
pool object with a finding is also marked in `backup_pool_damage`, so that the next backup copies its blob again (R-BAK-032 item 8). The
command exits `5` with findings, `0` without.

**Scheduled verification** (Q-BAK-85). The CronJob `<fullname>-backup-verify` ([ha-and-helm.md](ha-and-helm.md) R-HA-060) runs
`verify --latest --trigger schedule` without a key, with the replicas' database login, which the backup's own login is not: the backup
login may read `backup_verification` and not write it, so a backup cannot record that its target is fine (H-555). A scheduled
verification that cannot be recorded fails (exit `75` for a database that does not answer, exit `2` with `record_refused` for a login
that may not write); a manual one logs it and ends by its findings. The replicas turn the newest record into the gauges and the alerts of
R-BAK-014 and the summary's `verification` (R-API-050).

Acceptance criteria:

- `aws s3 rm` of one pool object listed by the newest backup: `quader backup verify --latest`
  exits `5` and prints `missing <digest>`; `quader_backup_last_verify_findings` reports 1.
- Overwriting a pool object with other bytes of the same length: `verify` exits `0`, `verify
  --deep` exits `5` with `digest_mismatch`.
- A scheduled verification with the backup's own login exits `2` with `record_refused` and records
  nothing; with the replicas' login it records one row the gauges read
  (`TestR_BAK_019_AScheduledVerificationIsRecordedWhereTheBackupLoginCannotWrite`).
- A backup encrypted client-side verifies without `--identity-file`; a changed table file is a
  finding without the key; another recipient's identity exits `6`.

## Restore

### R-BAK-020 · Restore preconditions
Priority: **MVP** · Covers: OPS-035

`quader backup restore <backup-id> [--check] [--skip-revocation-journal]
[--journal-credentials-file <path>] [--identity-file <path>] [--existing-blobs refuse|reuse] [--deep] [--accept-unauthenticated]` restores into an empty
installation (Q-BAK-7), or with `--existing-blobs reuse` onto the blob prefixes of this installation's stopped predecessor (R-BAK-025;
`refuse` is the default), and it resumes an interrupted restore of the same backup on its own (Q-BAK-10). It first takes the migration lock
`pg_advisory_lock(3, 0)` on its session connection (R-BAK-021) and then, before writing anything
but check 7's probe object, MUST check, and exit `6` naming the first failed check:

1. The manifest exists, is signed with a key of `backup.signing.trusted_keys` or accepted with `--accept-unauthenticated` (R-BAK-035),
   has a known `format`, and every file it names exists with the recorded size (`HeadObject`).
2. The binary embeds every migration step of `manifest.schema.steps` with the same SHA-256
   (R-BAK-023). Otherwise the message names `manifest.quader.version` as a release that can
   restore it.
3. A backup encrypted client-side is opened by an identity of `--identity-file`: one of them is one of
   `manifest.encryption.recipients` (R-BAK-027); otherwise the message names those recipients' public keys.
   The configured key ring holds every key ID of `manifest.secrets.keyIds`, and it opens every
   canary row of the backup's `secret_key_canary` file (read and decrypted before any load). The
   message is `key ring does not match backup: missing key <id>`, as R-ARCH-021's start-up check
   words it. It opens every storage key of the backup's `storage_keys` file that is not destroyed, and
   refuses a manifest whose `storageKeys.pool` names a key that file lacks or holds destroyed, and a
   connection of the restoring configuration, plain or encrypted, whose id the backup holds destroyed keys of
   (R-BAK-031, storage.md R-STOR-102: the restored installation's start would refuse that id).
4. The database is empty: schema `database.schema` exists (R-HA-014; a missing schema fails this check) and contains no relation.
   **Resumption:** a schema that carries the restore anchor of the same backup ID (R-BAK-021
   step 2) is accepted whatever it contains. An anchor of another backup ID refuses and names both
   IDs.
5. The blob prefix of every configured connection is empty: `ListObjectsV2` of its `<prefix>/` returns no key outside
   `_probe/` and a marker of this installation (R-BAK-030). When check 4 accepted an anchor, objects under `sha256/` are accepted too.
   The refusal names the way out: `--existing-blobs reuse` once the installation that wrote the prefix is stopped. With
   `--existing-blobs reuse` a prefix that holds objects passes on evidence instead (R-BAK-025). A resumed restore whose
   `--existing-blobs` differs from the one its marker records refuses and names both.
6. The database server's version is supported, the database is `UTF8` and its collation and character type are `C`
   ([ha-and-helm.md](ha-and-helm.md) R-HA-013), and the credential owns the schema (owner credential).
7. The target and the blob store are reachable with the configured credentials: one `HeadObject`
   on the target, and one `PutObject` plus `DeleteObject` of `<prefix>/_probe/<pod>` on the blob
   store. A restore writes nothing to the target (Q-BAK-33).
8. **Revocation journal.** If `manifest.source.revocationJournal` is true, the journal under
   `<prefix>/_journal/revocations/` of at least one of `manifest.source.connections` can be
   listed, with the blob-store credentials or those of `--journal-credentials-file` (journal
   reader, R-BAK-015). Otherwise the restore refuses unless `--skip-revocation-journal` is given
   (R-BAK-024). The check also reads the entries a replay would apply and refuses with `key_ring_mismatch` when the key ring cannot
   authenticate one of them: the message names the key ID, how many entries name it, and the way on without them,
   `--without-journal-key <key id>` ([Q-HA-589](ha-and-helm.md#q-ha-589--the-replay-applies-signed-entries-alone-reports-every-other-object-and-stops-only-for-a-key)).

   The check also reads the journal's records of completed backups. The chosen backup's record holds the SHA-256 of its manifest: the same
   digest is one line, no record a warning, another digest (or two records that differ) refuses with `backup_record_mismatch`, which
   `--accept-unauthenticated` lifts (R-BAK-035). Records of newer backups are named with whether the target holds them (the newest 20 are
   looked up); they never refuse, since an older backup may be chosen on purpose. A manifest whose source kept no journal gets the warning
   too, and `--skip-revocation-journal` reads no record. The records are looked for from the snapshot on, or from the time in the backup's
   ID where the manifest names a much later snapshot. A record never stands in for the signature (R-BAK-034)
   ([Q-BAK-17350](#q-bak-17350--a-completed-backup-is-recorded-in-the-revocation-journal-and-a-restore-refuses-a-manifest-that-differs-from-its-record)).

`--check` runs these checks (it takes the lock too) and exits `0` or `6`, without changes. It lists the journal's objects that carry no
signature of this installation (`journalLeftOut` with `--json`). A restore's and a check's `--json` hold what the records say as
`backupRecord` and `newerBackups` (`count`, `missing`, `newest` with `id`, `snapshotAt` and `inTarget`).

Acceptance criteria:

- Restoring into a database with one row in `repositories` exits `6` and names check 4.
- Restoring with a key ring that lacks the backup's key ID exits `6` with the message above, and
  the database is still empty.
- Restoring with a key ring that lacks the key that signed an entry of the journal exits `6` and names the key at check 8, and the
  database is still empty.
- A blob bucket with one foreign object under the prefix makes the restore exit `6` (check 5).
- A database anchored by a restore of another backup ID makes the restore exit `6` and name both
  IDs.
- With the source's journal prefix unreachable, the restore exits `6` naming check 8; with
  `--skip-revocation-journal` it proceeds, prints H-37's warning and records the skip in
  `system.restored`.
- A backup whose manifest differs from its record in the journal exits `6` with `backup_record_mismatch`, and nothing is written; one
  without a record, and one older than others the journal records, is restored with a warning
  (`TestR_BAK_020_ARestoreComparesTheBackupWithItsRecord`, `TestR_BAK_020_ARestoreNamesTheNewerBackupsTheJournalRecords`).

### R-BAK-021 · Restore procedure
Priority: **MVP** · Covers: OPS-035, OPS-039

Operator steps (Helm; the restore Job is the ordinary Job of [ha-and-helm.md](ha-and-helm.md)
R-HA-060, Q-HA-18):

```shell
# values.yaml names the public key the backup was signed with in config.backup.signing.trusted_keys (R-BAK-034)
# new, empty database (R-HA-014 provisioning) and an empty blob prefix; Secrets in place (R-BAK-028), for a backup
# encrypted client-side also the age identity: kubectl -n quader create secret generic quader-backup-identity --from-file=identity.txt=key.txt
helm repo add quader https://guided-traffic.github.io/quader/
# <v>: the chart version to install; example 0.1.0
helm install quader quader/quader -n quader -f values.yaml --version <v> \
  --set api.replicaCount=0 --set api.autoscaling.enabled=false \
  --set packages.replicaCount=0 --set packages.autoscaling.enabled=false \
  --set worker.replicaCount=0 --set worker.autoscaling.enabled=false \
  --set restore.enabled=true --set restore.backupId=20261028T020000Z-7f3a \
  --set restore.identity.existingSecret=quader-backup-identity   # example ID; the identity only for an encrypted backup (R-BAK-027)
kubectl -n quader wait --for=condition=complete job/quader-restore --timeout=24h
helm repo update quader
helm upgrade quader quader/quader -n quader -f values.yaml --version <v>   # normal values
```

- The first command renders the restore Job with both roles at zero, no migration Job and a
  suspended backup CronJob (R-BAK-012). Helm does not wait for the Job, so no Helm or GitOps
  timeout limits the restore. `kubectl wait --timeout` bounds only how long the operator's shell
  waits (the drill measures the restore's duration, R-BAK-029 scenario 9); when it passes, the Job
  keeps running and the same `kubectl wait` is repeated.
- The final `helm upgrade` with normal values turns `restore.enabled` off. It renders the migration
  Job again, which finds the schema at the binary's step (step 5) and applies nothing, and starts
  both roles on the restored data.
- **A Job that failed for good** (its retries used up, or a `FailJob` exit of R-BAK-012) is
  continued after the cause is fixed: `kubectl -n quader delete job quader-restore`, then the
  `helm upgrade` with the restore values (both roles at zero, `restore.enabled`) again. Helm creates
  the Job anew, and its pod resumes the restore (below).
- **Nothing overtakes the restore.** While `restore.enabled` is set, the chart refuses a `web` or
  `worker` replica count above zero or enabled autoscaling ([ha-and-helm.md](ha-and-helm.md)
  R-HA-029, R-HA-060), so an upgrade that would start the roles fails at rendering. Turning
  `restore.enabled` off before the Job completes deletes the Job and renders the migration Job,
  and `quader migrate` refuses an anchored database ([ha-and-helm.md](ha-and-helm.md) R-HA-019), so
  that upgrade fails too and the unfinished restore is resumed instead of being migrated past.

What `quader backup restore` does:

1. **Lock and checks.** Takes `pg_advisory_lock(3, 0)` on its session connection and holds it until
   step 9 ends; the migration runner runs on that connection, so it re-enters the lock. A second
   restore process (an old pod still terminating while the Job's next pod, or a Job created anew,
   starts) and a `quader migrate` started meanwhile wait for it; a restore waits up to
   `backup.database.migration_wait` and then exits `75`, and `quader migrate` waits up to
   `migrate.advisory_lock_wait` and refuses a database that still carries the anchor when it gets
   the lock ([ha-and-helm.md](ha-and-helm.md) R-HA-019). On `SIGTERM` a restore rolls back an
   open step-4 transaction, closes its connections, which releases the lock, and exits `75`. Then
   the checks of R-BAK-020. It writes nothing until step 2 starts.
2. **Anchor and schema.** Sets `COMMENT ON SCHEMA <database.schema> IS 'quader-restore <backup-id>'`,
   the anchor that makes the database this restore's from its first write on. Applies the embedded
   migrations up to the backup's step through the runner's internal mode (R-BAK-023). The runner's
   final `schema_state` update and the insert of `system_state` key `restore_in_progress` =
   `{"backupId": …, "phase": "blobs", "startedAt": …}` commit in one transaction, so a replica's
   schema check never finds a servable schema without the marker
   ([architecture.md](architecture.md) R-ARCH-024 step 3, R-ARCH-026's restore mode).
3. **Blobs.** Copies every digest of the blob list that is not in `blobs.damaged` from the pool to
   `<prefix>/sha256/<h0h1>/<h2h3>/<hex>` of the first configured connection with `drain: false` (R-BAK-030), server-side when the credentials allow it,
   otherwise streamed and hashed (R-BAK-006 rules, `backup.copy.*` settings). Existing objects of
   the right size are kept, so a resumed restore copies only what is missing (on an encrypted connection only an object under the key
   the fix-up records; with `--deep` only one whose bytes hash to the digest, R-BAK-025). A missing pool
   object stops the restore with exit `1` and the digest; `verify` would have reported it. Blobs
   come first, so that the load in step 4 commits references only to objects that exist
   (R-STOR-005's invariant).
4. **Load,** in one transaction as the owner, skipped when the marker's phase is already `loaded`
   or later:
   - `ALTER TABLE … DISABLE TRIGGER USER` on every table, so that the guard, release, usage-delta
     and audit triggers do not fire again for effects the data already contains;
   - one `TRUNCATE` of every table except `schema_migration` and `schema_state`. The migrations of
     step 2 seed rows (for example `system_state` `installation_id` and the `cluster_epoch` rows of
     [architecture.md](architecture.md) R-ARCH-018, the `authz` row among them), and the backup holds
     these tables as of the snapshot; loading on top of the seeds would fail on their primary
     keys. Transient tables are included, because `TRUNCATE` refuses a table that a table outside
     the statement references;
   - the audit partitions that the exported rows need are created through the owner's partition
     function ([operations-and-observability.md](operations-and-observability.md) R-OPS-015,
     cross-page);
   - `COPY <table> (<manifest columns>) FROM STDIN` per table in foreign-key order computed from
     the catalog; `CycleBreak` columns (R-BAK-004) are loaded as `NULL` and set afterwards from a
     temporary table; `COPY FROM` writes identity columns as given
     ([COPY](https://www.postgresql.org/docs/current/sql-copy.html));
   - every table's column list is compared with the manifest's; a difference aborts with exit `6`;
   - `setval` for every sequence from the manifest;
   - blob rows of `blobs.damaged` get `content_status = 'missing'`;
   - every table's row count is compared with the manifest's `rows` and logged;
   - `ENABLE TRIGGER USER`; `restore_in_progress` is inserted again with phase `loaded` (the
     `TRUNCATE` removed it); `COMMIT`.
5. **Schema forward.** Applies the binary's remaining migrations (R-BAK-023), so that the code of
   steps 6 to 8 runs against the schema it was written for.
6. **Fix-ups** of R-BAK-022, in one transaction that also sets the marker's phase to `fixed`, so a
   resumed restore never applies them twice.
7. **Remote caches.** If `options.excludeRemoteCaches`, every remote repository's cache is emptied
   as R-BAK-008 describes. With `--existing-blobs reuse` the adoption walk of R-BAK-025 follows: it records the objects of live blobs
   on every connection as copies, counts what the restored database does not reference, and fails the restore when another
   installation still writes there.
8. **Revocation journal and verification.** Replays the revocation journal (R-BAK-024) unless
   `--skip-revocation-journal` was given. Then: every `live` blob row with `content_status = 'ok'`
   has a copied object (a join against the copied digests); the canary check of R-ARCH-021
   passes; `quader migrate status` shows no pending step. A failure exits `1` and leaves the anchor
   and `restore_in_progress` in place.
9. **Finish,** in one transaction: deletes `restore_in_progress`, sets the `system_state` key
   `restored_at` to the transaction's time (`now()`, R-BAK-022), removes the anchor
   (`COMMENT ON SCHEMA … IS NULL`) and writes `system.restored` (R-BAK-014); with `--existing-blobs reuse` it also sets the
   deletion pause (R-BAK-025); then releases the
   lock. It prints the summary and the next steps: if this installation shall back up into the
   old target, set `backup.adoptTarget: true` for its CronJob (R-BAK-002); review the access
   changes made after `snapshotAt` (H-37, R-BAK-024).

- **`--json`.** Standard output is the report as one JSON document; the warnings, the replay's lines and the next steps go to standard
  error ([Q-BAK-1970](#q-bak-1970--with---json-standard-output-is-the-document-and-nothing-else)).
- **No serving during a restore.** While `system_state` holds `restore_in_progress`, a `web` or
  `worker` replica that starts against the database waits at its schema check, stays not ready
  and claims no jobs ([architecture.md](architecture.md) R-ARCH-024 step 3;
  [operations-and-observability.md](operations-and-observability.md) R-OPS-001). Before the marker
  exists, the schema is not servable, so the replica waits as well. The chart keeps replicas away
  during a restore anyway: it refuses a replica count above zero while `restore.enabled` is set
  ([ha-and-helm.md](ha-and-helm.md) R-HA-060), and `quader migrate` refuses an anchored database
  (R-HA-019), so neither a replica nor a migration overtakes the restore. The guard covers
  [ha-and-helm.md](ha-and-helm.md) R-HA-025's path and pods started by hand.
- **Resumption** (Q-BAK-10). A restore that ends without finishing (evicted by a drain, killed,
  its database connection lost in a failover, exit `1`) leaves the anchor. The Job's next pod
  (R-BAK-012), or the same command run again, resumes: check 4 accepts the anchor, the runner
  applies only missing steps (each step commits with its `schema_migration` row, R-ARCH-026),
  step 3 skips objects already copied, step 4 is one transaction and is skipped once committed,
  step 6 is guarded by the phase `fixed`, and steps 5, 7 and 8 are idempotent. There is no flag. A pod that finds no anchor and no marker, and `restored_from` naming this very backup, ends with exit `0` and "already restored" (it was killed after step 9's commit, Q-BAK-53). A
  restore of another backup into the same database refuses (check 4), and so does every restore
  after step 9, which removes the anchor. To start over instead, the operator drops and recreates
  the schema and empties the blob prefix.
- **What to do with the old installation.** If it still runs and writes backups to the target
  being restored from, suspend its backup CronJob (`backup.suspend: true`) before the restore
  starts: its retention could delete the backup being restored, and the restore would then stop
  at a missing pool object. Stop its web and worker Deployments before clients are switched over,
  so that no client writes to it after the cut-over. Keep its database and bucket until the
  restored installation is verified, then remove them as [ha-and-helm.md](ha-and-helm.md) R-HA-048
  describes. The restored installation takes the old blob prefix only with `--existing-blobs reuse`, and only once the old
  installation is stopped for good: its garbage collection would delete what the restored database references (R-BAK-025). A
  shared Valkey is harmless, because the restored installation uses a new keyspace (R-BAK-022).
- **What clients see.** Tokens that existed at `snapshotAt` keep working unless the journal replay revokes them, also on a copy
  under another `server.base_url` ([Q-BAK-136](#q-bak-136--a-copy-restored-from-a-backup-keeps-the-sources-quader-tokens));
  tokens created later answer `401` and must be
  issued again; UI users sign in again; packages published after `snapshotAt` are absent. For
  NuGet, the journal replay reserves a lost version's number for its journaled bytes: the version
  can be published again only with its identical `.nupkg`, and any other build takes a new version
  number ([formats/nuget.md](formats/nuget.md) R-NUGET-033). Versions deleted after
  `snapshotAt` lie in the trash can, and those restored from it are served (R-BAK-024). Clients that cached package documents after
  `snapshotAt` revalidate and get the restored state (R-BAK-022).
- A restore is also the migration path to a new cluster, a new PostgreSQL major version or another
  S3 store (OPS-039): the blob keys depend only on content, and the database part is version
  independent (R-BAK-023).
- [ha-and-helm.md](ha-and-helm.md) R-HA-025's `post-restore` belongs to platform PITR restores.
  This procedure performs the equivalent clean-up itself (R-BAK-022, R-BAK-024), and the
  deletion pause only with `--existing-blobs reuse` (R-BAK-025): an empty blob prefix holding exactly the referenced blobs does not
  need it.
  It needs no Valkey flush either: the new keyspace makes old entries unreachable (R-BAK-022,
  [ha-and-helm.md](ha-and-helm.md) R-HA-057 rule 7).

Acceptance criteria:

- The commands above restore the newest backup of the local profile into a second namespace with a
  fresh CloudNativePG cluster and a fresh SeaweedFS bucket; afterwards `npm view` and `dotnet
  package search` through the restored installation list exactly the versions in the manifest's
  snapshot.
- `kill -9` of the restore pod during step 2, again during step 3 and again during step 4, each
  time followed by the Job's next pod, ends with the same result as an uninterrupted restore.
- A second restore pod started while the first one runs waits on the migration lock, writes
  nothing, and exits `75` after `backup.database.migration_wait`; started after the first one has
  finished, it refuses with exit `6` (check 4, no anchor).
- A `web` replica started by hand against the database during step 2 becomes ready only after
  step 9, and `SELECT count(*) FROM replica` at the end of step 4 is 0.

### R-BAK-022 · State a restore rebuilds or invalidates
Priority: **MVP** · Covers: quader-only

A restore moves the installation back to `snapshotAt`. Derived state that outlives the old
database MUST NOT be mistaken for restored state (Q-BAK-5). Transient tables are empty after the
load; the other fix-ups run in one transaction after the schema is brought forward (R-BAK-021
step 6), so that columns added by later migrations are covered too. `restored_at` and the audit
event belong to the finishing transaction of step 9 instead, as the table states.

`quader admin post-restore` cleans up after a restore of PostgreSQL by the platform to a time *t* ([ha-and-helm.md](ha-and-helm.md) R-HA-025).
It runs every fix-up but those that repair what a backup leaves out ([Q-ARCH-1543](architecture.md#q-arch-1543--post-restore-runs-every-fix-up-that-does-not-repair-the-export-the-full-index-builds-included)):

| State | Fix-up of `quader backup restore` | `quader admin post-restore` |
|---|---|---|
| Transient tables | Empty (R-BAK-004): every UI session and login flow ends; upload sessions are gone | Kept as of *t*, but `replica` is emptied and every session ended |
| `job` | Rows in `running` return to `queued` with `locked_by` and `locked_until` cleared and `attempt` unchanged; rows in `cancelling` become `cancelled`, because their cancellation was requested before the snapshot; scheduled slots keep their rows, so no slot runs twice | The same |
| `system_state` `keyspace_id` | New random UUID. Every Valkey key and channel carries its first 12 hex digits as `<ks>` ([architecture.md](architecture.md) R-ARCH-030), so entries written by the old installation, including a shared Valkey's, are never read. Replicas read it once at start-up, and they stay unready while `restore_in_progress` is set ([architecture.md](architecture.md) R-ARCH-024 step 3), so none runs with the old keyspace after a restore | The same |
| `system_state` `incarnation` | New random UUID (R-BAK-002). The keys of the registry tokens are derived with it ([formats/oci.md](formats/oci.md) R-OCI-005, Q-OCI-282), so every registry token in flight fails once and its client asks for a new one on the `401`; a copy restored with the source's key ring refuses the source's registry tokens | The same |
| `system_state` `restored_from` | `{"installationId", "incarnation", "backupId", "snapshotAt"}` of the backup; the condition of target adoption (R-BAK-002) | The installation, the incarnation the database had and *t*, without a `backupId`: the installation adopts its own target the same way |
| `system_state` `installation_id` | Kept: the installation keeps its identity for webhooks, support bundles and the target marker | Kept |
| Revision columns | Every column registered with `meta.RegisterRevisionColumn` grows by 2^32 | The same |
| Index builds of Debian, RPM and Alpine | One full build waits for every repository that keeps an index, due at once; a partial one that waited or ran in the backup becomes it (`indexjob.EnqueueFull`). Test: `TestR_BAK_022_ARestoreBuildsEveryIndexInFullWhateverBuildWaited` | The same |
| Stored index builds of Conda and RubyGems (a virtual repository, a remote with delivery rules) | None: their tables are transient, and the first request asks for the build | Kept as of *t* and served, never taken for current: the revisions a build is made from have grown, so the first request asks for the next build. Test: `TestR_BAK_022_AStoredBuildIsCheckedAgainAfterARestore` |
| `index_holds` | A row for every index unit of a Debian, RPM or Alpine repository whose build was outstanding, and its build queued: the index answers `503` until then ([Q-ARCH-1535](architecture.md#q-arch-1535--a-restore-also-withholds-every-index-whose-build-was-outstanding-in-the-backup)) | The same |
| Storage usage counters | `storage_usage_recount()` recomputes `repository_usage` and `storage_usage_totals` from `items`, `tf_doc_pages` and `blobs` and empties `storage_usage_deltas` ([storage.md](storage.md) R-STOR-003, R-STOR-047), because the `blobs` class filter drops rows that the exported physical totals still count | No: no blob row was dropped |
| `blob_copies`, `storage_connections` | The connections of the configuration and a copy row per restored blob (R-BAK-030) | No: its own rows name its copies; it reports those without an object |
| Remote caches | Emptied when the backup left them out (R-BAK-008) | No: nothing was left out |
| Deletion pause | Only with `--existing-blobs reuse` (R-BAK-025) | Always: the bucket holds objects newer than *t* |
| `mirror_state` (from phase 6b) | The pass in progress (`pass_*` columns), `pass_requested_*`, `rate_limited_until` and `bound_reached` are cleared and `next_pass_at` set to the restore time, so the first pass after the restore is due at once and continues from the last complete pass's cursor; a restore without remote caches (R-BAK-008) also clears `feed_cursor`, `last_full_pass_at` and `patterns_fingerprint`, so that pass is full ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-058, Q-REPO-147) | No: `mirror_pending` came back with it, so the pass in progress goes on |
| `system_state` `restored_at` | Set in the finishing transaction of R-BAK-021 step 9, not with the step-6 fix-ups, so it records when the restore finished and is in place before any replica starts serving. Readers: single-use CI issuers refuse subject tokens whose `iat` is not later than it plus `clock_skew` ([ci-federation.md](ci-federation.md) R-CI-018); a format's gate that asks for the document of a version no stored document listed (npm, Ansible) counts a stored document as current only if it was validated after it (`RemoteFetcher.EnsureCurrent`) | Set in its first transaction; no replica serves before its last |
| Audit | `system.restored` is written when the restore finishes (R-BAK-021 step 9) | The same, with the source `pitr` |

- **Revision columns.** Values that clients hold as `ETag` or send as `If-Match` would otherwise
  repeat with different content after the restore: a package document whose `rev_seq` was 6 in
  the old installation after the snapshot, and is 6 again after two publishes in the restored one,
  would answer a stale client with `304`. Adding 2^32 puts every restored value above anything the
  old installation can have issued. Initial registry:
  - `packages.rev_seq` ([storage.md](storage.md) R-STOR-003; registered by
    [architecture.md](architecture.md) R-ARCH-009);
  - `cluster_epoch.epoch` ([architecture.md](architecture.md) R-ARCH-018), which also carries the
    authorization epoch, the `authz` row ([authorization.md](authorization.md) R-AUTHZ-028);
  - `repositories.config_version`, `repositories.serving_version` and `repositories.claims_version`
    ([repositories-and-proxy.md](repositories-and-proxy.md)), and the revision of the
    proxy-offline setting (same page);
  - `authz_policy.version` and `project.version` ([authorization.md](authorization.md)
    R-AUTHZ-028);
  - `ci_issuers.version`, `ci_issuers.mappings_version`, `ci_mappings.version`,
    `ci_mappings.grant_version` and `ci_delegations.version` ([ci-federation.md](ci-federation.md)
    R-CI-001, R-CI-017).

  A unit test fails on a `bigint` column named `rev_seq`, `version`, `*_version`, `revision` or
  `epoch` that is not registered.
- Blob ETags are digests and need no fix-up. Remote documents' ETags derive from stored upstream
  digests and need none either.
- Valkey needs no access during a restore: nothing is flushed, the new keyspace simply starts
  empty, and stale keys of the old keyspace expire by their TTLs, because every key carries an
  expiry (R-ARCH-030). The restore Job therefore holds no Valkey credentials.

Acceptance criteria:

- An npm client fetches a package document from the old installation after `snapshotAt` and keeps
  its `ETag`; after the restore and one publish to the same package, the same conditional request
  answers `200` with the restored document, not `304`.
- The restored installation, pointed at the old installation's Valkey, never reads a key written
  by the old installation (`MONITOR` in the test shows only keys with the new keyspace ID).
- A job that was `running` at the snapshot runs again after the restore and finishes; a job that
  was `cancelling` is `cancelled` and does not run; a scheduled slot completed before the snapshot
  is not enqueued again.

### R-BAK-023 · Schema and PostgreSQL version compatibility on restore
Priority: **MVP** · Covers: OPS-035, OPS-039

- A backup is restored by any Quader binary that embeds every migration step of the backup with
  the same file SHA-256 (Q-BAK-8). The restore applies the steps up to the backup's step, loads
  the data into exactly the schema it was exported from, then applies the binary's later steps,
  expand and contract alike: no replica is registered, so R-HA-018's contract guard has nothing to
  wait for. Background data migrations that were running at the snapshot resume from their
  restored rows (R-HA-022).
- The migration runner MUST offer this "up to step N" mode to the restore; it is the runner's
  restore mode of [architecture.md](architecture.md) R-ARCH-026. It runs on a connection that
  already holds the migration lock, and it lets the caller add statements to the transaction of
  its final `schema_state` update (R-BAK-021 step 2). It is not exposed as a CLI flag of
  `quader migrate`.
- A binary older than the backup's schema step, or one whose migration files differ from the
  backup's checksums, refuses (R-BAK-020 check 2). From the first stable release on, applied
  migration files are checksummed and never edited (R-HA-018, R-ARCH-026); this page adds that
  they are not squashed or removed within a major, so every later release of a major can restore
  every earlier backup of it. A major release that drops old steps names, in its release notes,
  the last release that restores older backups. Before the first stable release a step
  may still drop or rewrite what an earlier backup holds ([Q-ARCH-340](architecture.md#q-arch-340--no-backward-compatibility-until-the-first-stable-release)).
- PostgreSQL: the table files are `COPY` text and the schema is built by Quader's migrations, so a
  backup holds nothing of the server's storage format. A restore goes onto PostgreSQL 18
  ([ha-and-helm.md](ha-and-helm.md) R-HA-013).

Acceptance criteria:

- A backup taken by release N−1 is restored by release N, and the restored installation passes
  the npm and NuGet client suites.
- A restore onto a server older than PostgreSQL 18 is refused by check 6 with the version found (R-HA-013).
- A binary built with one migration file edited refuses the restore with exit `6` and names the
  step.

### R-BAK-024 · Revocation journal replay after a restore
Priority: **MVP** · Covers: quader-only

A restore undoes every access removal made after `snapshotAt`, as a PITR restore does (H-37). The
revocation journal of [ha-and-helm.md](ha-and-helm.md) R-HA-054 is MVP, and R-HA-054 states that a
restore of a Quader backup replays it, so every restore replays it at MVP; a backup restore must not
be weaker than a PITR restore.

- In R-BAK-021 step 8, before the verification, `quader backup restore` replays the journal entries that are newer than
  `manifest.snapshotAt − backup.revocation_journal.replay_margin`, with R-HA-054's replay rules and output, and writes
  `system.restore.journal_replayed` with the counts. As after a platform restore, no changed object has an audit event of its own
  ([Q-AUTHZ-232](authorization.md#q-authz-232--what-a-replay-writes-besides-the-object-it-changes-and-how-the-comparators-compare)): which
  policy the replay suspended says only the run's output, so keep it and read its `suspended` lines.
- **Only signed entries.** An entry is applied only when its signature holds under a key of the restore's key ring and it names the
  installation of the manifest ([Q-HA-588](ha-and-helm.md#q-ha-588--an-object-of-the-revocation-journal-is-the-signed-text-of-its-entry)). Every other object below the prefix is listed with its reason, and the summary at the end of
  the restore repeats the warning ([Q-HA-589](ha-and-helm.md#q-ha-589--the-replay-applies-signed-entries-alone-reports-every-other-object-and-stops-only-for-a-key)).
- **Where the journal is.** Under `<prefix>/_journal/revocations/` of each of `manifest.source.connections`
  (R-BAK-003, R-BAK-030), not in the backup: it lives outside the database on purpose,
  and entries newer than the snapshot exist only there. The restore reads it with the journal
  reader of R-BAK-015: the blob-store credentials when they reach the source bucket, otherwise
  `--journal-credentials-file`. With bucket versioning and a credential that may list versions,
  neither delete markers nor overwritten objects hide entries (R-HA-054).
- **Version entries.** Besides access removals, the journal carries the version entries that
  format pages flag, and the replay applies them by each format's rules: NuGet's publishes and
  deletions on local repositories reserve lost version numbers for their journaled bytes or refuse
  them ([formats/nuget.md](formats/nuget.md) R-NUGET-033), and npm's
  unpublishes take their numbers again ([formats/npm.md](formats/npm.md) R-NPM-047). Replay of
  version entries only restricts, save where the source restored a version from the trash can; it deletes nothing.
- **Removals and restores of every format.** A person's removal in a local repository made after the snapshot is withheld whatever
  the format: the item store journals the files it took, and the replay moves the files the backup brought back with those digests
  into the trash can through the format's storage hooks, so they are not served, not listed and not counted; a restore from the trash
  can made after the snapshot brings them back, also what the snapshot held in the trash can ([Q-ARCH-1522](architecture.md#q-arch-1522--a-restores-entry-lifts-what-its-deletion-holds-in-the-trash-can-as-the-backup-had-it-too)). For Ansible Galaxy and Debian a publish of the
  same bytes after a deletion does so too ([Q-ARCH-1523](architecture.md#q-arch-1523--a-format-may-ask-the-platform-to-journal-each-stored-file)). A version too large for one entry is withheld whole from its parts
  ([Q-BAK-138](#q-bak-138--the-replay-applies-an-entry-cut-into-parts-once-it-holds-every-part);
  [storage.md](storage.md) R-STOR-023, [Q-STOR-792](storage.md#q-stor-792--the-platform-journals-every-formats-removal-and-restore-and-its-replay-goes-through-the-trash-can)).

  ```mermaid
  sequenceDiagram
    participant R as restore
    participant J as journal
    participant I as item store
    R->>J: artifact.deleted entry newer than snapshotAt
    R->>I: Withhold(repository, files with digests)
    I->>I: live files with the digests to the trash,<br/>the format's hooks take versions and rows
    R->>J: artifact.restored entry of the same deletion
    R->>I: Lift: the deletion's files back through OnItemsRestored
  ```
- **Repository entries.** The narrowings of a repository's content and its claims made after the snapshot
  ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-061) are re-applied to the restored repositories; where a
  part could widen, or a setting tightened since came back looser, the repository is disabled and listed `suspended`. A `vuln-rescan` that such an entry enqueues runs when
  the workers start, after the restore.
- **Destroyed storage keys.** The entries of `system.storage.keys_destroyed` newer than the snapshot destroy the keys the backup brought
  back, before any replica starts (R-HA-054, [storage.md](storage.md) R-STOR-097,
  [Q-HA-416](ha-and-helm.md#q-ha-416--a-destruction-of-storage-keys-is-journaled-and-replayed-after-a-restore)). With
  `--skip-revocation-journal`, or with entries a lifecycle rule removed, they stay, and the output says to run
  `quader admin storage keys destroy` again.
- **The public trust roots.** Where a refresh or an upgrade after the snapshot took something from the public Sigstore root or npm's keys, the replay
  holds the backup's document out of use and queues the refresh that ends it ([signatures.md](signatures.md) R-SIG-041,
  [Q-SIG-8430](signatures.md#q-sig-8430--after-a-restore-a-public-root-that-a-later-refresh-narrowed-is-out-of-use-until-a-refresh-succeeds)).
- Replay is idempotent (R-HA-054), so a resumed restore may replay again.
- **What the values file declares wins.** The replay revokes declared objects as it revokes others, and the upgrade that turns
  `restore.enabled` off runs `quader migrate`, which writes every declaration again over what the replay left; no mark holds one back
  ([Q-AUTHZ-235](authorization.md#q-authz-235--the-values-file-rules-what-it-declares-quader-migrate-applies-it-over-whatever-a-restore-left)).
  A restore runs with the values in force; an older values file brings back what it declares.
- **Journal unavailable.** R-BAK-020 check 8 refuses the restore. `--skip-revocation-journal`
  (chart value `restore.skipRevocationJournal`) is for the disaster in which the source bucket is
  gone. The restore then prints H-37's warning and the manual procedure, together with the warning
  that NuGet version numbers published after the snapshot are not reserved
  ([formats/nuget.md](formats/nuget.md) R-NUGET-033 criterion, H-50), and `system.restored`
  records `journal: "skipped"`.

Acceptance criteria:

- A token revoked after the backup's snapshot is rejected with `401` after a restore, and the
  output lists `token.revoked … applied`.
- A restore whose Job is killed during the replay and resumed lists each entry once as `applied`
  and, on the second pass, as `already in effect`; the token stays revoked.
- An object narrowed twice after the snapshot is, after a second replay, as the first pass left it, and both entries read
  `already in effect` ([Q-HA-35020](ha-and-helm.md#q-ha-35020--an-update-whose-object-is-already-within-its-after-state-is-in-effect)).
- A pending identity link removed, an exclude pattern added and a claim created after the snapshot are in effect after the
  restore, and a second replay reports each `already in effect`.
- A Hugging Face model whose commit was removed after the snapshot answers `404` after the replay of its `artifact.deleted` entries,
  and `200` again after the replay of the restore's `artifact.restored` entry; a second replay reports it `already in effect`
  (`TestR_HF_025_AModelIsWrittenThroughTheWriteRoutes`, `huggingfacelocal`).

### R-BAK-025 · Restore onto an existing blob store
Priority: **P1** · Covers: OPS-039

`quader backup restore <id> --existing-blobs reuse [--deep]` accepts the non-empty blob prefixes of this installation, typically the
old installation's buckets after its database was lost. The database must still be empty (check 4). The chart sets the flags from
`restore.existingBlobs` (`refuse` | `reuse`, default `refuse`) and `restore.deep` (default `false`, [ha-and-helm.md](ha-and-helm.md)
R-HA-060). **Built** ([reuse.go](../../internal/backup/restore/reuse.go), [claim.go](../../internal/backup/restore/claim.go),
[fence.go](../../internal/blob/fence.go), [wire_restore_adopt.go](../../internal/app/wire_restore_adopt.go)).
The flag is the operator's statement that the installation that wrote the prefixes is stopped; the restore records it in its marker,
and a resumed restore with another value refuses (exit `6`).

- **Check 5 on evidence** ([Q-BAK-120](#q-bak-120--a-reused-location-is-accepted-on-evidence-that-it-is-this-installations)). A
  connection's prefix that holds objects passes only when its marker `<prefix>/_connection` names the backup's installation and this
  connection (an absent marker with objects refuses), every key lies in a family of [storage.md](storage.md) R-STOR-059 (`sha256/`,
  `keyed/`, `_uploads/`, `_journal/`, `_probe/`), and the connection's fixed properties agree with the backup's `storage_keys`: an
  encrypted connection needs a storage key of its id in the backup, a plain one must have none, and keyed names go with a name key.
  An empty prefix passes as without the flag. `--check` prints per connection `empty` or `reused: holds this installation's objects`.
- **Step 3 fills the first connection without drain completely**
  ([Q-BAK-121](#q-bak-121--the-restore-fills-the-sink-completely-and-keeps-an-encrypted-object-only-under-the-key-it-records)): every
  listed digest gets an object there, kept or copied from the pool, also when another connection holds it. A plain object of the right
  size is kept; with `--deep` it is read and hashed first, and one whose bytes are not the blob is written again. On an encrypted
  connection an object is kept only under the storage key the fix-up records for it (the pool object's own key when it was written as
  the pool holds it, the active key otherwise); an object under another generation is written again, so that no copy row names a key
  its object does not use. The summary counts `kept`, `copied` and `written again`; Q-BAK-72 holds with `--deep` reads counting as
  hashed.
- **The adoption walk** ([Q-BAK-122](#q-bak-122--the-restore-walks-every-connection-with-deletions-forced-off-before-the-workers-start)),
  after step 7: the orphan sweep of [storage.md](storage.md) R-STOR-026 over every configured connection on the restore's session, with
  the deletion pause forced on. It records the objects of live blobs that no copy row names (present and not verified; corrupt with a
  queued repair for another size; on an encrypted connection with the key its record names), so that the reconciliation copies nothing
  again, and counts per connection the objects the restored database does not reference that are older than `storage.orphans.min_age`
  (count and bytes) and the keys outside the layout. It deletes and aborts nothing. A resumed restore walks again.
- **A live writer fails the restore** ([Q-BAK-123](#q-bak-123--an-object-written-after-the-restores-own-writing-fails-the-restore)).
  An object the walk lists in a blob family whose time is more than 5 minutes (a constant) after the end of step 3 in this pod, or
  after this pod's start when an earlier pod ran step 3, is evidence that another installation still writes there: the restore exits
  `6` (`foreign_writer`) naming the connections, the count, the first key and its time, and finishes nothing. The Job's next pod
  resumes once that installation is stopped.
- **The finish leaves deletions paused.** Step 9's transaction sets the deletion pause of [ha-and-helm.md](ha-and-helm.md) R-HA-025 with
  the reason `restore of backup <id> onto existing blob stores (R-BAK-025)` (a pause already set keeps its own), and `system.restored`
  carries `existingBlobs`, `deletionsPaused`, step 3's counts (absent when an earlier pod ran it) and the walk's counts per connection
  (`adopted`, `marked`, `orphans`, `orphanBytes`, `foreignKeys`; a resumed walk counts what it adopted itself). Beside a pause it set,
  the transaction records the backup and the walk's orphans and their bytes summed over the connections
  ([Q-BAK-131](#q-bak-131--the-restore-records-beside-its-pause-what-it-left-for-the-orphan-sweep)). The summary prints them,
  that nothing is deleted until an instance administrator resumes deletions (D-R1, [Q-BAK-130](#q-bak-130--the-deletion-pause-is-seen-by-every-reader-of-settings--storage-and-ended-there-by-an-instance-administrator):
  **Resume deletions** on Settings › Storage, or `quader admin maintenance resume-deletions`), that the orphan sweep then removes what
  the restored database does not reference, and to resume only once the old installation is stopped for good. Nothing brings the
  orphans back: they have no rows in the restored database (R-BAK-021).
- **The claim of the locations**
  ([Q-BAK-133](#q-bak-133--a-restore-writes-its-incarnation-into-every-connections-marker-before-step-3)). Step 2 draws the restored
  installation's incarnation and records it with `restore_in_progress`; before step 3 the restore writes it into the marker of every
  connection that has one. The old installation keeps the installation id, so the incarnation is what tells it apart: its start check
  refuses a marker of another incarnation, also when a GitOps controller brings it back. After claiming a reused location the restore
  waits 90 s (one interval of the marker watch and 30 s) before step 3 looks at its objects. Every restore does this, with or without
  reuse, and so does `quader admin post-restore` for the incarnation of its clean-up.
- **A predecessor that still runs writes and deletes nothing more**
  ([Q-BAK-134](#q-bak-134--a-replica-whose-marker-names-another-incarnation-deletes-nothing-and-is-not-ready),
  [Q-BAK-137](#q-bak-137--a-displaced-replica-writes-nothing-its-uploads-and-its-journal-objects-are-refused),
  [Q-BAK-139](#q-bak-139--a-displaced-replicas-shipper-stops-for-good-with-one-error-line)). Every replica reads
  its connections' markers once a minute. Once one names another incarnation, the replica is displaced until it stops: its guards refuse
  every write and every delete outside `_probe/` before a request leaves, so an upload answers `503`; its journal shipper keeps the
  outbox's rows and stops at the first refusal, with one `ERROR` line, reading the outbox no more; its orphan sweep leaves the connection,
  its readiness check `objectStoreMarker` fails, and an `ERROR` line names the marker.
- **Resume deletions waits for it**
  ([Q-BAK-135](#q-bak-135--resume-deletions-is-refused-while-a-displaced-installation-still-signals)). A displaced replica writes
  `<prefix>/_probe/predecessor-<incarnation>` on every connection each minute. A resume is refused (`409 predecessor_running`, exit `6`)
  while such an object younger than 10 minutes lies on any connection, or while a connection cannot be listed.

```mermaid
sequenceDiagram
    participant R as restore Job
    participant S as reused connection
    participant O as old installation
    participant N as restored installation
    R->>S: step 2: draw incarnation B
    R->>S: claim: _connection names B
    O->>S: watch (each minute): marker names B, not A
    O-->>O: displaced: no write, no delete, not ready
    O->>S: _probe/predecessor-A (each minute)
    R->>R: wait 90 s, then steps 3 to 9
    N->>S: start check: B passes
    O->>S: restart: start check refused
    N->>S: Resume deletions: refused while predecessor-A is fresh
```

Acceptance criteria (`TestR_BAK_025_Checks`, `TestR_BAK_025_KeepRules`, `TestR_BAK_025_Finish`,
`TestR_BAK_025_TheRestoreClaimsTheLocations` in [reuse_test.go](../../internal/backup/restore/reuse_test.go);
`TestR_BAK_025_TheMarkerNamesTheIncarnation`, `TestR_BAK_025_ADisplacedReplicaWritesAndDeletesNothing`,
`TestR_BAK_025_ThePredecessorsSignOfLife` in [fence_test.go](../../internal/blob/fence_test.go);
`TestR_BAK_025_ADisplacedReplicaShipsNoJournalEntry`, `TestR_BAK_025_ADisplacedShipperLogsOnceAndStopsRetrying` in
[connections_test.go](../../internal/journal/ship/connections_test.go);
`TestR_BAK_025_RestoreOntoAnExistingBlobStore` in [restore_reuse_test.go](../../test/integration/backup/restore_reuse_test.go)):

- After the old installation's database is dropped, `--existing-blobs reuse` against its buckets keeps the objects of the blobs present
  with the right size and copies exactly the one its garbage collection deleted and the one of another size; the second connection's
  copy is adopted, the object uploaded after `snapshotAt` is reported and still there, and deletions are paused.
- Without the flag the same prefix refuses check 5 and names `--existing-blobs reuse`; another installation's marker, objects without a
  marker, a key outside the layout and fixed properties that disagree with the backup's keys refuse with the flag.
- An object written into the reused store after step 3 fails the restore with exit `6`; the next pod resumes and finishes.
- After the restore both markers name the restored incarnation. The old installation's start check is refused, a replica of it that
  still runs is displaced and writes its sign of life, and a resume is refused while that sign is younger than 10 minutes.
- A displaced replica's upload, part, copy and journal object are refused before a request leaves, its circuit stays closed, the
  journal's row stays in its outbox, and its readiness probe's object and sign of life are still written. Its shipper logs one `ERROR`
  line, ends the run without failing the job and reads the outbox no more.

### R-BAK-030 · Backup and restore with several object-store connections
Priority: **P1** · Covers: quader-only

What the backup and the restore do when the installation keeps its blobs on several connections ([storage.md](storage.md) R-STOR-050
to R-STOR-063). **Built** (the rest of package E of the build plan, [docs/developer/backup.md](../developer/backup.md)): the backup's
copy over the copies ([copy.go](../../internal/backup/create/copy.go), [blobsource.go](../../internal/backup/blobsource.go)),
`backup.source.connections` ([internal/config/backup.go](../../internal/config/backup.go)), the manifest's `source.connections`, the
restore into the first connection without drain with checks 5 and 7 per connection
([restore/](../../internal/backup/restore)) and the fix-up `storage-copies`
([storage_copies.go](../../internal/backup/fixup/storage_copies.go)), the journal of every source connection
([replay/reader.go](../../internal/journal/replay/reader.go)) and the protection reads of `backup-check` per connection. Not here:
`restore-versions` per connection, an operator command of package D, and a restore onto existing blob stores, which is R-BAK-025 (P1);
the second half of the second criterion below needs the reconciliation (package C).

- **Which copy a backup reads** ([Q-BAK-62](#q-bak-62--a-backup-reads-one-copy-per-blob-the-one-that-allows-a-server-side-copy-first)).
  For each pinned digest the run takes the copies of `blob_copies` in state `present` on connections in its own configuration, read at
  `READ COMMITTED` once per page of 1,000 pins when the copy reaches it
  ([Q-BAK-70](#q-bak-70--a-backup-reads-the-copies-of-a-page-of-pins-when-it-copies-the-page-not-from-the-snapshot)): first a copy on a
  connection whose normalised endpoint is the target's (a server-side copy, R-BAK-006), verified before not verified, then the others in
  the order of the connections, a draining connection's last within each group, as a read orders them (storage.md R-STOR-055). *Amended on
  2026-11-22 by [Q-BAK-76](#q-bak-76--a-backup-reads-a-draining-connections-copy-after-every-other-copy), built on 2026-11-23 (package
  4 of the encryption, `order` in [copy.go](../../internal/backup/create/copy.go)): a draining connection's copies come after every copy on
  a connection that does not drain, across both groups, so that the pool takes a blob under a key that stays; they remain the fallback when
  every other copy fails.* A `404`, a
  size other than the copy's `stored_size`, or a streamed copy whose SHA-256 differs from the digest moves the run to the next copy; only
  when no copy succeeds is the blob damaged in the source (R-BAK-006's rules, `blobs.damaged`: `corrupt` when a copy had another size or
  digest, `missing` otherwise). A connection that does not answer (a timeout, `5xx`, an open circuit) moves the run to the next copy as
  well, and a blob whose every copy failed with one of them failing so ends the run with exit `75` instead of being recorded as damaged
  ([Q-BAK-71](#q-bak-71--a-blob-whose-copies-all-failed-and-one-only-because-its-connection-did-not-answer-ends-the-run-temporarily)). The
  backup pod writes no copy row and marks no copy (its role writes `backup_run` and `backup_blob_pin` only, R-BAK-015); what it found is
  counted in the run's result per connection (`sourceFailures`) and logged, and the reads and the scrub of the installation find the same
  damage (storage.md R-STOR-027). Each connection's client sits behind a circuit breaker of its own in the backup pod, so a connection that
  is down is passed over fast.
- **The source credentials per connection.** `backup.source.separate_credentials` and `backup.source.credentials` give way to
  `backup.source.connections`, a list of flat elements `{connection, credentials_source, role_arn, web_identity_token_file, sts_endpoint,
  access_key_id_file, secret_access_key_file, session_token_file}`: the read credential of the named connection, which may only read
  (R-BAK-015's row "Source blob reader", per connection). A connection without an element is read with its own credential, which is right
  for a workload identity of the backup's ServiceAccount. An element names a connection of `storage.connections`, at most one element per
  connection, and follows R-STOR-031's rules (its `sts_endpoint` is `https://`, without an exception); a violation is a configuration error naming `backup.source.connections[<n>] (<id>):`. In the
  environment the list is one JSON value, `QUADER_BACKUP_SOURCE_CONNECTIONS`. The chart renders an element from each entry's
  `backupSource` ([ha-and-helm.md](ha-and-helm.md) R-HA-072) and refuses static connection credentials without one while `backup.enabled`
  ([Q-BAK-64](#q-bak-64--the-backups-read-credential-is-an-element-per-connection)).
- **The manifest** names the source's connections: `source.connections: [{"id", "endpoint", "bucket", "prefix"}]` replaces
  `source.storage`, for the journal (below). A backup of the form before has none, and its restore finds no journal (check 8, or
  `--skip-revocation-journal`); before the first stable release no older backup needs to restore (Q-ARCH-340).
- **A restore fills the first connection** ([Q-BAK-63](#q-bak-63--a-restore-fills-the-first-connection-and-the-reconciliation-the-others)).
  Step 3 of R-BAK-021 writes every listed digest into the first connection with `drain: false` of the restoring installation's
  configuration (server-side from the pool where the endpoints allow, else streamed and hashed). The fix-up of R-BAK-022 inserts
  `storage_connections` rows for the configured connections with the bucket and the prefix their elements resolve to, and a `present` copy
  row for every restored live blob on that connection under the name of its prefix (a `missing` one for a blob listed under
  `blobs.damaged`, which has no object), and no queue row: the reconciliation's first pass (storage.md R-STOR-056) finds every other
  connection's gaps and fills them after the workers start; until then those connections show their backlog. `verified_at` is the
  restore's time when the process that ran step 3 streamed and hashed every blob it wrote and skipped none, and `NULL` otherwise (a
  server-side copy, an object a resumed restore found, a restore resumed after step 3), which the scrub reads first
  ([Q-BAK-72](#q-bak-72--the-restores-copies-are-verified-only-when-the-process-streamed-and-hashed-every-blob-of-step-3)). The blob rows
  that step 7 deletes after a purge of the remote caches take their copy rows with them.
- **R-BAK-020's checks per connection.** Check 5 requires every configured connection's prefix to be empty except `_probe/` and the
  marker `_connection` (a marker of the backup's installation that names that connection is accepted, one of another installation or
  of another connection refuses, since a replica of the restored installation would refuse it too, storage.md R-STOR-051); after an
  anchor only the connection the restore writes into may hold the blobs of the interrupted restore. Check 7 probes every configured
  connection; check 8 lists the journal on at least one of the source's connections. Each failure names the connection.
- **The revocation journal** is read from every connection of `manifest.source.connections` that can be listed and merged by key
  (storage.md R-STOR-059); a connection that cannot be listed is reported and the replay goes on, and none listed fails the replay
  ([storage.md](storage.md) Q-STOR-271). Each source connection is reached with the client settings of the restoring installation's
  connection of the same id, or of its first connection when none has that id, at the source's bucket, prefix and endpoint.
  `--journal-credentials-file` holds one credential per source connection
  ([Q-BAK-73](#q-bak-73--the-credentials-file-of-a-journal-reader-is-a-list-of-elements-keyed-by-the-connection)):
  `connections: [{connection, credentials_source, …}]`, the elements of `backup.source.connections`; a connection the file names is read
  with that credential and with the listing of object versions, any other with the blob-store credential and a plain listing.
  `--skip-revocation-journal` is for the disaster in which no source connection is left.
- **A restore onto existing blob stores** (R-BAK-025) fills the first connection without drain completely, keeping what is the blob
  there and copying the rest from the pool, also when another connection holds it; its adoption walk, the orphan sweep of every
  connection with deletions forced off, records the objects of restored blobs that have no copy row before the workers start, and the
  orphan sweep removes what the restored database does not reference once deletions resume (storage.md R-STOR-026).
- **`restore-versions` and the protection reads** work per connection ([ha-and-helm.md](ha-and-helm.md) R-HA-023, R-HA-025): the check
  of versioning and lifecycle reports each connection (built: `quader_backup_check_ok{check,connection}`), and
  `restore-versions --connection <id>` (default: every connection) removes the delete markers younger than *t* from the keys of the copies
  missing there, with that connection's element of `--credentials-file`, the journal reader's file of
  [Q-BAK-73](#q-bak-73--the-credentials-file-of-a-journal-reader-is-a-list-of-elements-keyed-by-the-connection) (storage.md Q-STOR-268;
  built).

Acceptance criteria:

- A backup of an installation whose first connection lacks one blob's object (deleted behind its back) and whose second holds it copies
  the blob from the second and reports no damage; with the object gone from both, the blob is listed under `blobs.damaged` (unit,
  `TestR_BAK_030_TheBackupReadsOneCopyPerBlob` with fakes; the lookup of the copies in PostgreSQL in the integration case
  `TestR_BAK_006_ADamagedSourceBlobIsRecordedAndTheRunCompletesWithWarnings`, a second in-memory store beside the stack's bucket, no run
  added).
- A restore into an installation with two connections writes every blob into the first, records a `present` copy row for each there and a
  `storage_connections` row for both, and no queue row (integration, `TestR_BAK_021_RestoreEndToEnd`, whose destination has a second
  connection, no run added); after one reconciliation run every blob is present on the second (the reconciliation, package C, is built; the
  test does not run it).
- A restore whose second connection holds a foreign object exits `6` naming check 5 and that connection (unit, `TestR_BAK_020_Checks`).

### R-BAK-031 · Backup and restore of encrypted connections
Priority: **P1** · Covers: quader-only

What the backup and the restore do with the copies of an encrypted connection ([storage.md](storage.md) R-STOR-075 to R-STOR-091, stage 2 of
the owner's topic of 2026-11-22). **Built** on 2026-11-23 (package 4 of [stored-content-encryption.md](../developer/stored-content-encryption.md)):
the copy of an encrypted copy into the pool ([copy.go](../../internal/backup/create/copy.go)), the backup's storage keys
([storagekeys.go](../../internal/backup/storagekeys.go)), the deep verification ([verify.go](../../internal/backup/verify/verify.go)), the
restore's table and its drawing of keys ([sealed.go](../../internal/backup/restore/sealed.go)) and the fix-up's copy rows of an encrypted sink
([storage_copies.go](../../internal/backup/fixup/storage_copies.go)), with the decisions
[Q-BAK-80](#q-bak-80--a-re-pooled-pin-starts-with-the-pool-object-it-inherits) to
[Q-BAK-83](#q-bak-83--a-deep-verification-without-the-key-ring-reads-an-encrypted-pool-objects-record-from-its-head); the refusals of the
two commands that stood in for it until then (storage.md Q-STOR-384) are gone.

- **The pool keeps the copy as stored** ([Q-BAK-65](#q-bak-65--the-pool-keeps-an-encrypted-copy-as-stored-with-its-record-under-the-digests-name)):
  when R-BAK-030 picks a copy on an encrypted connection, the pool object `pool/sha256/<h0h1>/<h2h3>/<hex>.<key id>` is that copy's
  ciphertext with its record, named by the digest and by the storage key its record names (R-BAK-032). A server-side copy keeps the metadata (`x-amz-metadata-directive: COPY`, the default, which R-BAK-006's copy sends); a streamed copy
  sets the record it read from the source's `GetObject` on its `PutObject` or `CreateMultipartUpload`; a server-side copy above the single
  copy's limit, whose multipart upload keeps no metadata, sets the record the source's `HeadObject` answered, and every request of a
  server-side copy of an encrypted copy names that `HeadObject`'s entity tag (`x-amz-copy-source-if-match`), so that no pool object takes
  its parts from two writes or the record of one write with the bytes of another. A server-side copy the store refuses on that tag, and a
  streamed copy whose later ranged reads answer another record than its first (the object was written again while the pod read it), are
  not taken, as a copy whose connection did not answer (R-BAK-030). The name of the pool object is the storage key its record names. The backup pod opens nothing and needs no
  key: it confirms the copy by its stored size (the copy row's `stored_size`) and the presence of the record's four keys, because it cannot hash
  ciphertext against the digest; its server-side copies of plain blobs were confirmed by size before as well (R-BAK-006). A pool object that
  already exists for a digest is not copied again (R-BAK-006's incremental rule), unless its storage key belongs to a connection that drains or
  is gone while a connection that stays holds the blob: then the re-pool copies it again under that connection's name (R-BAK-032). The pool
  can hold a blob as plain bytes and as the ciphertext of several encrypted connections, each under its own name.
- **What the pool needs to be read**: the backup's own database snapshot holds `storage_keys` (export class `data`, storage.md R-STOR-083),
  sealed under the root keys its manifest lists in `secrets.keyIds` (R-BAK-028). A key is destroyed only when no retained backup's pool names
  it (storage.md R-STOR-100), so every retained backup holds, sealed, the keys of the pool objects it lists, also after their connection was
  drained or forgotten; its manifest names them in `storageKeys` (R-BAK-003).
- **A rotated root** changes nothing in a backup: its storage keys stay sealed under the root keys of its time, which escrow keeps for as long
  as a retained backup lists them (R-BAK-028, unchanged).
- **Verification** ([Q-BAK-66](#q-bak-66--a-deep-verification-without-the-key-ring-checks-the-structure-and-with-it-every-segment)):
  `quader backup verify --deep` checks a pool object with a record, without a key, by the record its `HeadObject` answers: that the record has
  the format's four keys and form and names the key its pool name carries, that this key's identifier is a row of the backup's
  `storage_keys`, and that the size is `S(L)` of the blob list's size; it counts these objects as `not_authenticated` in its report
  (`notAuthenticated`, and a line `not_authenticated <n>` of the text output) and downloads none of them
  ([Q-BAK-83](#q-bak-83--a-deep-verification-without-the-key-ring-reads-an-encrypted-pool-objects-record-from-its-head)). With `--key-ring <dir>` (the key ring's files, R-ARCH-021's format) it opens the
  backup's storage keys and reads every such object as the scrub does: every segment, the final segment and the digest; a failure is
  `digest_mismatch`.
- **Restore** (R-BAK-021 step 3 into the first connection with `drain: false`, R-BAK-030). The restore Job holds the key ring (R-BAK-020
  check 3) and reads the backup's `storage_keys` table file before it writes blobs. Per listed digest, by the pool object its line names
  (the storage key's identifier, or `-` for a plain one, R-BAK-032) and the first connection:

  | Pool object | First connection | What the restore writes |
  |---|---|---|
  | plain | plain | as R-BAK-030: server-side where the endpoints allow, else streamed and hashed |
  | plain | encrypted | through the connection's write (storage.md R-STOR-080) with a new data key, streamed from the pool and hashed |
  | encrypted, its record names a key of this connection id in the backup's `storage_keys` | encrypted (the same connection id) | the object as it is, under the name of that connection's name key: a server-side copy where the endpoints allow, else streamed; confirmed by size and record |
  | encrypted, a key of another connection | encrypted | decrypted with that key and written with a new data key (storage.md R-STOR-087's rule) |
  | encrypted | plain | decrypted and streamed, hashed |

  The fix-up of R-BAK-022 records each copy with its `stored_size` and `storage_key_id` (on an encrypted connection under the name of its
  naming function, with S(L) and the key of the object's record) and every connection's `encrypted` and `keyed_names`; a connection of the
  restoring configuration that is encrypted and has no key in the backup gets its keys drawn by the restore Job before the first write
  (storage.md R-STOR-083's rule; its location is empty by check 5), kept sealed in the restore's marker until the fix-up inserts them into the
  loaded `storage_keys` ([Q-BAK-82](#q-bak-82--the-keys-a-restore-draws-lie-sealed-in-its-marker-until-the-fix-up-inserts-them)), and any
  connection of the restoring configuration, plain or encrypted, whose id the backup holds destroyed keys of is refused by check 3
  (storage.md R-STOR-102). Check 3 also opens every key of the backup that
  is not destroyed with the key ring and refuses a backup whose manifest's pool names a key its `storage_keys` lacks; step 3 refuses each
  line whose key the backup's database does not hold (exit `1`, as a missing pool object). A resumed restore keeps an object of the encrypted
  sink whose record opens with the sink's keys and binds the blob, and writes every other again. The restored installation's operator exports the storage keys again (storage.md R-STOR-090).
- **What a restore needs** beyond today: nothing new to bring; the key ring it already needs opens the storage keys the backup holds. The
  export of the storage keys is the way back only for a generation drawn after the backup (storage.md R-STOR-085).

Acceptance criteria (integration, `test/integration/backup`, one case, PostgreSQL with two in-memory stores, about 8 s):

- An installation with an encrypted connection holding three blobs is backed up: each pool object carries the record and no 16-byte run of its
  blob; `verify --deep` exits `0` and reports three `not_authenticated`; with `--key-ring` it exits `0` and none; a pool object with a flipped bit
  makes `verify --deep --key-ring` exit `5` with `digest_mismatch`.
- A restore into an installation whose first connection has the source's encrypted connection id writes the three objects unchanged (equal
  bytes) and they download; a restore into one whose first connection is another, encrypted id writes three new bodies that download.

### R-BAK-032 · The pool's keys, their record and the re-pool
Priority: **P1** · Covers: quader-only

**Built** on 2026-11-23 (package 4 of [stored-content-encryption.md](../developer/stored-content-encryption.md)): the pool names and the blob
list's column ([format/](../../internal/backup/format)), the provisional and the final list, the pins with their pool and the re-pool
([diff.go](../../internal/backup/create/diff.go), [copy.go](../../internal/backup/create/copy.go),
[finalize.go](../../internal/backup/create/finalize.go)), the migration `00111_backup_pin_pool`, the manifest's `storageKeys` and the
retained entries' key identifiers, the sweep, `verify` and the restore by pool name; with the decisions Q-BAK-80 and Q-BAK-81. Item 8
**built** on 2026-12-03: the marks ([pooldamage.go](../../internal/backup/pooldamage.go), the migration `00183_backup_pool_damage`), their
writing by `verify`, the copy again ([repair.go](../../internal/backup/create/repair.go)), with the decision Q-BAK-84. What the backup does so that
a retired connection's storage keys can be destroyed ([storage.md](storage.md) Q-STOR-309 (b), R-STOR-097 to R-STOR-103): a pool object is
written once per digest and every later backup inherits it (R-BAK-006), so a blob first pooled from an encrypted connection would name that
connection's key in every backup for as long as the blob lives, and the destruction, refused while a retained backup names a key
(storage.md R-STOR-100), would never clear.

1. **Pool names** ([Q-BAK-74](#q-bak-74--an-encrypted-pool-object-is-named-by-its-digest-and-its-key-and-is-copied-again-from-a-connection-that-stays)).
   A plain pool object stays `pool/sha256/<h0h1>/<h2h3>/<hex>`; an encrypted one is `pool/sha256/<h0h1>/<h2h3>/<hex>.<key id>`, with the
   identifier of the storage key its record names. A digest has at most one plain object and one per key; older backups keep the object they
   list, so pool objects stay immutable (R-BAK-002). `.` sorts before every hex digit, so the sweep's ordered merge holds, and its layout check
   takes the new name (R-BAK-017).
2. **The blob list names each digest's pool object** ([Q-BAK-75](#q-bak-75--the-blob-list-names-each-digests-pool-object-and-is-written-after-the-copies)):
   a line is `<64 hex> <size> <pool>\n`, `<pool>` being `-` or the key's identifier (R-BAK-002). The final list is written after the copies:
   - the merge inside the snapshot writes a provisional list `backups/<id>/blobs.pending.zst`, with the inherited pool of each previous entry
     and `+` for every digest of the to-copy set;
   - a confirmed pin records its pool object in `backup_blob_pin.pool` (`-` or a key's identifier); a re-pooled pin is inserted with the pool
     object it inherits, which its confirmed copy replaces ([Q-BAK-80](#q-bak-80--a-re-pooled-pin-starts-with-the-pool-object-it-inherits));
     the pins are deleted with the run after the final list is written, not in batches during the copy (R-BAK-006, R-BAK-007);
   - the final `blobs.idx.zst` is a streaming merge of the provisional list with the pins, ordered by `sha256`, written at the end of the
     phase `copying` once the table export and the copy are done (a `+` whose pin names no pool object is a blob the copy found damaged, listed
     `-`); then the provisional object is deleted and the hold released. The next run, the sweep, `verify` and `restore` read the one final file.
3. **The re-pool.** An entry inherited from the previous list goes into the to-copy set when both hold:
   - the connection of its key (read from the identifier with `keys.ParseID`) is not a connection of the run's configuration with
     `drain: false`;
   - the snapshot's `blob_copies` holds a `present` copy of the blob on such a connection.

   Otherwise it is inherited as before. The second condition is the copy's own read of the present copies of its page at `READ COMMITTED`
   (R-BAK-030, Q-BAK-70), not a read of the snapshot
   ([Q-BAK-81](#q-bak-81--the-re-pools-second-condition-is-the-copys-own-read-of-the-present-copies)): an entry of a departing key is
   pinned, and the copy takes only the copies of connections that stay whose pool object is another; a re-pooled entry for which no such copy
   can be read keeps its inherited pool object in the final list and is not recorded as damaged, because the pool still holds it, nor does it
   end the run. Each run's result counts `repooled`, and warns (a run completed with warnings) while the final list names keys of
   connections the configuration no longer has.
4. **The copy's order** ([Q-BAK-76](#q-bak-76--a-backup-reads-a-draining-connections-copy-after-every-other-copy)): a draining connection's
   copies come after every copy on a connection that does not drain (R-BAK-030); they remain the fallback when every other copy fails, and the
   next run's re-pool takes a blob pooled from one of them again.
5. **The manifest** gains `storageKeys` (R-BAK-003): `pool`, counted from the final list (the objects of each key and their bytes as
   stored, `S(L)`), and `sealed` and `destroyed`, read from `storage_keys` inside the snapshot. The JSON Schema
   `internal/backup/format/manifest.schema.json` gains the block, required in every manifest written.
6. **The run's result:** every `retained[]` entry gains `poolKeyIds` and `sealedKeyIds`, copied from that backup's manifest; a retained
   manifest without `storageKeys` gives `null` (R-BAK-016). A manifest with `storageKeys` gives arrays, `[]` where it pools nothing under a
   storage key or holds none sealed: the destruction's check (storage.md R-STOR-100, built with package 7 in
   [backups.go](../../internal/blob/keys/backups.go)) reads `null` or a missing member as unknown and refuses.
7. **Readers use the line's pool name:** the sweep's keep set is a set of pool names (R-BAK-017), `verify` checks each pool name
   (R-BAK-019), and the restore takes the key from the line (R-BAK-031).
8. **A damaged pool object is copied again** ([Q-BAK-84](#q-bak-84--a-pool-object-marked-damaged-is-copied-again-under-the-name-its-new-copy-gives),
   H-1440 closed on 2026-12-03). "Copied once" has one exception: an inherited entry is pinned with its pool object, as a re-pooled
   one is, when that object is marked damaged.
   - **The marks.** `verify` marks every pool object with a finding in `backup_pool_damage` (the target's location, digest, pool,
     finding, its run). A read or the scrub that finds a copy corrupt after the previous backup's snapshot (`storage_findings`,
     storage.md R-STOR-108) makes suspect the pool object it may have given: an encrypted object under a key of that copy's
     connection, the plain object for a copy on a plain connection.
   - **The copy** takes every present copy in the order of R-BAK-030. The write the damaged object was taken from (its record's wrapped
     key) goes last. The new pool object has the name its copy gives, and it replaces the damaged one when the names are equal. A
     mark ends once a manifest names its object written again.
   - **No copy, or the target refused the write over the object** (an object lock, Q-BAK-84): an object `verify` found damaged is listed damaged
     (`blobs.damaged`). A suspect one keeps its inherited object, as does an object whose copy failed because a connection did not
     answer. Either way the result names each object with its mark and the outcome, and the run completes with warnings. The result
     counts `repaired`.

   ```mermaid
   flowchart LR
     L[inherited line] --> M{marked by verify, or a corrupt copy since the last snapshot?}
     M -- no --> I[inherited]
     M -- yes --> P[pinned with its object]
     P --> C{a present copy gives it?}
     C -- yes --> W[written again, mark ends with the manifest]
     C -- "no, verify's mark" --> D[listed damaged + warning]
     C -- "no, suspect or not answered" --> K[kept + warning]
   ```

Acceptance criteria:

- Unit (`internal/backup/format`, `create`): the blob list's pool column round-trips; a merge whose previous entry names a key of a
  connection with `drain: true` puts the digest into the to-copy set when another connection holds a present copy, and inherits it otherwise;
  the final list resolves `+` from the pins; the manifest's `storageKeys` counts match the list.
- Integration (`test/integration/backup`, R-BAK-031's case extended, about 3 s more): after the encrypted connection is drained and removed,
  the next backup writes the three blobs under the other connection's names, and its result shows the older backup's `poolKeyIds`; after
  `prune` with `keep_last: 1` no retained entry names the key and the old pool objects are swept.
- Unit (`create`, `verify`, `blob/s3`), item 8: a marked plain object is written again and its mark ends; an encrypted one is taken from
  another write first; with no copy, `verify`'s mark lists the blob damaged and the result names it; a corrupt copy makes its object
  suspect; a target that refuses overwrites gives two runs completed with warnings, the blob listed damaged and the mark kept. `verify`
  marks each object with a finding once; the S3 target's refusals are `target.ErrWriteRefused`.
- Integration (`test/integration/backup`, item 8, one blob of 1 KiB on an encrypted connection, a few seconds): a pool object with a
  flipped bit is marked by `verify --deep --key-ring`; the next backup writes it again from the connection's copy and ends the mark, and a
  restore of that backup downloads the blob.

## Encryption and keys

### R-BAK-026 · Encryption in transit and at rest on the target
Priority: **MVP** · Covers: OPS-033

- **In transit.** The target's endpoint and its `sts_endpoint` are `https://` unless `allow_insecure_endpoint: true`
  (the rule of R-STOR-030 and R-STOR-031). The source database connection follows R-HA-015's TLS settings.
- **At rest.** Every `PutObject`, `CreateMultipartUpload` and `CopyObject` to the target carries the
  configured server-side encryption: `s3` (SSE-S3), or `kms` with `kms_key_id` and S3 Bucket Keys
  ([SSE-KMS](https://docs.aws.amazon.com/AmazonS3/latest/userguide/UsingKMSEncryption.html)). A
  copy request without encryption headers would take the destination bucket's default, so Quader
  always sends them ([CopyObject](https://docs.aws.amazon.com/AmazonS3/latest/API/API_CopyObject.html)).
  The preflight writes the marker (or a probe object) and checks the `ServerSideEncryption` that
  `HeadObject` reports; a mismatch exits `2`.
- `mode: none` is allowed for stores without server-side encryption. The run then logs a warning,
  and the result records `encryption.sse: none`; `quader backup list` shows it.
- The default is `s3`, unlike the blob store's `none` ([storage.md](storage.md) R-STOR-032): a
  backup is a complete copy of the database, usually kept in a second location, and SSE-S3 costs
  nothing on AWS S3. Stores that reject SSE-S3 headers fail the preflight with a message naming
  `backup.target.sse.mode`.

Acceptance criteria:

- With `mode: kms`, `aws s3api head-object` of a table file and of a pool object shows
  `ServerSideEncryption: aws:kms` and the configured key.
- Against the local profile's S3 store with `mode: s3`, either the run succeeds and the objects
  report SSE, or the preflight exits `2` naming the key; the local profile's values set the mode
  explicitly.

### R-BAK-027 · Client-side encryption of the database files
Priority: **P1** · Covers: quader-only

**Built** on 2026-11-29, optional by the owner's decision of the same day ([Q-BAK-6](#q-bak-6--encryption-of-backup-contents)):
[clientside.go](../../internal/backup/format/clientside.go) (the recipients, the identities, age), the table export
([export.go](../../internal/backup/create/export.go)), the check of restore and verify
([clientside.go](../../internal/backup/clientside.go)), the chart's `backup.encryption` and `restore.identity`
([ha-and-helm.md](ha-and-helm.md) R-HA-060). One age library, `filippo.io/age` (BSD-3-Clause), pinned in `go.mod`.

| Object in the target | Without recipients | With `backup.encryption.recipients_file` |
|---|---|---|
| Table files `db/<table>.copy.zst` | zstd | zstd, then age to every recipient |
| Blob list `blobs.idx.zst` | zstd | zstd (plain, below) |
| Manifest | JSON | JSON, `encryption.clientSide: "age"` and the recipients' public keys |
| Pool objects | as copied (R-BAK-006, R-BAK-031) | as copied |

- With `backup.encryption.recipients_file` set, every table file is encrypted to the listed [age](https://age-encryption.org/v1)
  recipients before upload, after compression. A recipient is of age's post-quantum type (`age1pq1…`, ML-KEM-768 with X25519, made by
  `age-keygen -pq` of age 1.3 or newer) and of no other: a classical X25519 recipient or identity MUST be refused with a sentence that
  says how to make one, and a refused line is never repeated (Q-BAK-192). The manifest stays unencrypted so that `list` works. Without the key a backup
  is written as before; nothing refuses a backup without encryption.
- **The blob list stays plain.** The backup pod reads the previous backup's list for its diff (R-BAK-006) and every retained list for
  the sweep (R-BAK-017), and it holds no private key (R-BAK-028). The list names only pool objects and their sizes, which a lister of
  the pool reads anyway while the pool names blobs by digest (Q-BAK-65 (a), H-1314); it adds which backup held which blob.
- The backup role needs only the public recipients. `restore` takes `--identity-file`; when none of its identities is one of the
  backup's recipients it exits `6` (`identity_mismatch`) and names the recipients' public keys, each by its first 24 and last 8
  characters. `verify` needs none: its sums are over
  the stored bytes (Q-BAK-85); an `--identity-file` that is given must open the backup, or it exits `6` the same way. The chart mounts
  the recipients in the backup pod only and the identity (`restore.identity.existingSecret`) in the restore Job only.
- Pool objects stay unencrypted client-side: they are package content, deduplication across
  backups needs stable bytes, and server-side encryption covers them.
- The identity is escrowed like the key ring (R-BAK-028); a lost identity makes every backup
  encrypted to it unrestorable. Each manifest names its own recipients, so a change of recipients applies from the next backup.

Acceptance criteria:

- With a recipients file, `aws s3 cp …/db/items.copy.zst - | zstd -d` fails, `age -d -i key.txt |
  zstd -d` prints `COPY` rows, and a restore with `--identity-file` succeeds; without it, or with another identity, the restore exits
  `6` and names the recipient (`TestR_BAK_027_*`: unit in `format`, `create`, `restore`, `verify`; integration
  `TestR_BAK_027_AnEncryptedBackupRestoresWithItsIdentityOnly`; chart `TestR_BAK_027_ChartKeys`).

### R-BAK-028 · Stored-secret key ring and key escrow
Priority: **MVP** · Covers: OPS-033

- A backup holds sealed values and never key material (R-ARCH-021). Without the key ring that
  sealed them, a restore stops before loading (R-BAK-020 check 3), and with it every upstream
  credential and webhook secret would be lost.
- **Escrow.** The operator MUST keep a copy of the key ring Secret
  (`secrets.encryption.existingSecret`, [ha-and-helm.md](ha-and-helm.md) R-HA-027) outside the
  cluster and outside the target's credential domain: a password manager or secret vault, or an
  offline copy. Storing it next to the backups would hand both halves to whoever reads the
  target.
- **Every key a retained backup needs.** The manifest lists `secrets.keyIds`; `quader backup list
  --json | jq -r '.[].keyIds[]' | sort -u` prints every key ID that retained backups need.
  After a rotation (R-HA-027) a retired key stays in escrow until no retained backup lists it.
- **Every key the journal needs.** A restore to a point in time also replays the journal's entries newer than it, and needs the keys that signed
  them. `quader admin secrets status` names per key the time of the newest entry it signed: the key is needed as long as a restore may
  go to an earlier point ([Q-HA-590](ha-and-helm.md#q-ha-590--a-retired-key-stays-until-no-restore-reaches-behind-the-newest-entry-it-signed)). A backup made while the key was in use lists it anyway; the rule matters for the platform's
  own point-in-time recovery (R-HA-025). A key that is missing stops the restore, which names it.
- **The public key of the signature** (R-BAK-033) is kept with the ring. It is no secret, but it must come from the operator's own copy:
  one read from the target proves nothing.
- The same rule covers the age identity of R-BAK-027 and the database and S3 credentials the
  restore needs; the restore itself needs no secret that the release does not already have.
- `quader backup create` warns once per run when a retained backup lists a key ID that its own
  snapshot no longer uses: a reminder that escrow must still hold that retired key. The check
  compares key IDs only; the backup pod holds no key material (R-BAK-012).

Acceptance criteria:

- After a key rotation and one more backup, `quader backup list --json` shows the old key ID for
  the older backup and the new one for the newer; restoring the older backup with a ring that
  holds only the new key exits `6` naming the old key ID.

## Signature

### R-BAK-033 · A backup is signed with a key the target never holds
Priority: **P1** · Covers: quader-only

**Built** on 2026-12-23 ([signing.go](../../internal/backup/format/signing.go), `sign` of
[finalize.go](../../internal/backup/create/finalize.go)): the answer to H-46.

Whoever can write to the target could write a backup of their own, and a restore would load it: an administrator, a token, a trusted
signer. The checksums do not help, because they stand in the manifest. So `create` signs the manifest with a key that only the backup
pod holds, and whatever reads a backup holds the public half.

```mermaid
flowchart LR
  k["signing key<br/>backup pod only"] --> c["quader backup create"]
  c -->|"manifest.sig, then manifest.json"| t[("target")]
  w["whoever else writes<br/>to the target"] -.->|"forged or changed backup"| t
  t --> r["restore, verify, list,<br/>retention, the next create"]
  p["trusted_keys<br/>configuration"] --> r
```

| Thing | Form |
|---|---|
| Signature | `backups/<id>/manifest.sig`: `{"format": 1, "keyId": "bk-…", "ed25519": "…", "mlDsa65": "…"}`, about 4.6 KiB, at most 64 KiB |
| Signed bytes | `quader-backup-manifest-v1`, a zero byte, then `manifest.json` exactly as stored. The manifest names the SHA-256 of every table file and of the blob list, and its own backup ID, so the signature covers all of them |
| Scheme | Ed25519 and ML-DSA-65 (FIPS 204), both over the same bytes, both required; Go's standard library |
| Signing key, `backup.signing.key_file` | One line `quader-backup-signing-key-v1:<base64>` of the two seeds (32 bytes each, Ed25519 first), or exactly 64 random bytes, as a secret generator writes them |
| Public key, an element of `backup.signing.trusted_keys` | One line `quader-backup-public-key-v1:<base64>` of both public keys, 2676 characters; it is no secret |
| Key ID | `bk-` and 16 hex digits of a SHA-256 over both public keys, for example `bk-874863730f33a7c2` *(example)* |

- The signature is written right before the manifest, which stays the commit point (R-BAK-002). A run that dies between the two leaves an
  incomplete directory.
- The signing key is in the backup pod only: never in the target, the database, the manifest, a log or an error. A file that holds no key
  ends the command with exit `2`, which names the file and never what it holds.
- A signing key whose public half is not in `trusted_keys` ends `create` with exit `2` before anything is written; the message prints the
  line to add ([Q-BAK-144](#q-bak-144--a-signing-key-the-installation-does-not-trust-is-refused-a-trusted-key-without-a-signing-key-is-allowed)).
- **Without a signing key** `create` works as before and writes an unsigned backup. Its result, the run history and the log carry a
  warning; the outcome stays `completed`. What that leaves open is [H-46](#h-46--backup-integrity-is-not-authenticated).
- **A change of the key:** add the new public key to `trusted_keys`, then exchange the file. The old public key stays until retention has
  deleted the last backup it signed. The first signed run of an installation that has unsigned backups treats them as refused
  (R-BAK-034): remove them with `quader backup delete <id>` once a signed one exists.

Acceptance criteria:

- A run with a key writes `manifest.sig` before `manifest.json`, and its result names the key; without one the target holds no
  `manifest.sig` and the result carries the warning (`TestR_BAK_033_ABackupIsSignedBeforeItIsOne`,
  `TestR_BAK_033_WithoutASigningKeyTheBackupIsUnsignedAndSaysSo`).
- Neither formatting, logging nor encoding a loaded key shows it, and no error about a key file repeats its content
  (`TestR_BAK_033_ASigningKeyRendersNothing`, `TestR_BAK_033_AMalformedKeyIsRefusedWithoutShowingIt`).

### R-BAK-034 · No reader uses a manifest before its signature was judged
Priority: **P1** · Covers: quader-only

**Built** on 2026-12-23. `format.OpenManifest` is the only way to a decoded manifest; every command reads through `Manifests` of
[scan.go](../../internal/backup/listing/scan.go), the restore with the strictest requirement.

| What the reader finds | `trusted_keys` empty | `trusted_keys` set |
|---|---|---|
| Both signatures of a trusted key hold, and the manifest names the directory it lies in | | `verified` |
| No `manifest.sig` | `unsigned` | `unsigned`: refused |
| A signature of another key | `not_checked` | `unknown_key`: refused |
| A signature that does not hold, is malformed, or signs another backup's manifest | `not_checked`, a malformed one `invalid` | `invalid`: refused |

What a refused backup is to each reader; without a trusted key every reader but the restore takes every backup as it is:

| Reader | A refused backup |
|---|---|
| `restore` | Exit `6`, `backup_not_authenticated` at check 1: the message says which of the three it is and names the key and the trusted keys. **A restore without a trusted key refuses every backup** (R-BAK-035) |
| `verify` | The finding `backup_not_authenticated`, exit `5`; not counted in `completeBackups`, never `newestBackup` |
| `list` | A line `refused` with the reason, always shown |
| Retention, `prune` | Fills no place of `keep_last` and is never deleted by the policy; one warning names it, and the pool is not swept while it is there (R-BAK-017) |
| `create` | Not the previous backup: the run takes from it neither what the pool holds nor a blob list |
| `delete <id>` | Deletes it: the way to remove one |

- A restore, retention and the sweep read table files and blob lists only as the signed manifest names them: each is hashed as it is read
  ([Q-BAK-148](#q-bak-148--a-blob-list-is-held-to-its-manifest-at-every-read)).
- The replicas read no backup and take no part in this.
- The screen of the backups shows the state of each stored backup and lists the refused ones ([api-and-ui.md](api-and-ui.md) R-UI-048,
  Q-UI-142330).

Acceptance criteria:

- With a trusted key, a backup without a signature, with one of another key, with a changed manifest, with one of the two signatures
  replaced, or moved to another backup's ID is refused, and the refusal names the reason and the key
  (`TestR_BAK_034_OpenManifestRefusesWhatNoTrustedKeySigned`).
- Forged backups newer than the genuine ones (unsigned, signed with another key, changed) do not make retention delete a genuine one,
  and none of them is deleted (`TestR_BAK_034_AForgedBackupNeitherCountsNorEvictsAGenuineOne`).
- A kept backup is recorded as `verified` only when a trusted key signed it
  (`TestR_BAK_034_AKeptBackupIsRecordedWithWhatIsKnownOfItsSignature`).
- A backup whose table file and manifest were replaced consistently in the target is refused by the restore with exit `6`, and the
  database stays empty (`TestR_BAK_034_RestoreRefusesAManifestTheTargetWriterMade`; with PostgreSQL and S3 in
  `TestR_BAK_021_ABackupOfTheCreatePipelineRestoresIntoAFreshInstallation`, which then restores the signed one).

### R-BAK-035 · Restoring a backup no trusted key signed
Priority: **P1** · Covers: quader-only

**Built** on 2026-12-23 ([checks.go](../../internal/backup/restore/checks.go), [restore.go](../../internal/backup/restore/restore.go)).

`quader backup restore <id> --accept-unauthenticated` restores a backup that is not `verified`, for this run only; the chart's value
`restore.acceptUnauthenticated` takes the ID of the one backup it holds for, so a value left over accepts nothing. No configuration key
does the same.

- The flag is for a backup that was made without a key, or whose public key is lost. It changes nothing for one that verifies.
  It also lifts a manifest that differs from its record in the journal; the restore prints the difference.
- The restore prints a warning before it writes anything: which of the reasons it is, and that whoever can write to the target decided
  what is loaded.
- The same warning names, before the restore asks any of them, each store the manifest makes it read the revocation journal from:
  connection, bucket, prefix and endpoint, or "the configured endpoint" where the manifest names none. The report holds them as
  `journalStores`. A restore that skips the journal names none
  ([Q-BAK-1971](#q-bak-1971--an-unauthenticated-restore-names-the-stores-it-reads-the-journal-from)).
- `system.restored` and the report record `signature` (`verified`, `unsigned`, `unknown_key`, `invalid`, `not_checked`), `signatureKeyId`
  and `acceptedUnauthenticated: true`.

Acceptance criteria:

- Without the flag an unsigned backup is refused; with it the restore finishes, prints the warning, and `system.restored` says
  `acceptedUnauthenticated` (`TestR_BAK_035_TheRestoreRecordsWhatItTookUnauthenticated`).
- The accepted restore's output and report name the journal's stores, also when check 8 then fails; a verified backup prints no such line
  (`TestR_BAK_035_AnUnauthenticatedRestoreNamesTheStoresItReadsTheJournalFrom`).
- `restore.acceptUnauthenticated` with another ID than `restore.backupId`, and a restore with neither a trusted key nor the acceptance,
  fail at rendering (`TestR_BAK_035_ChartRestore`).

### R-BAK-036 · Quader makes the signing key
Priority: **P1** · Covers: quader-only

**Built** on 2026-12-23 ([backup_keygen.go](../../cmd/quader/backup_keygen.go); chart: [ha-and-helm.md](ha-and-helm.md) R-HA-060).

| Command | Does |
|---|---|
| `quader backup keygen <file>` | Writes a new key to `<file>`, readable by its owner only (mode 0600), and prints the public key alone on standard output, what to do with both on standard error. An existing file is left as it is, exit `2` |
| `quader backup keygen --public <file>` | Prints the public key of an existing key file; `-` reads the key from standard input, for one that lies in a Secret |

Neither needs a configuration, a database or a target. The plain path is one command, one Secret and one value:

```shell
quader backup keygen signing.key          # prints quader-backup-public-key-v1:…
kubectl -n quader create secret generic quader-backup-signing --from-file=signing.key
```

```yaml
backup:
  signing:
    existingSecret: quader-backup-signing # example
config:
  backup:
    signing:
      trusted_keys:
        - quader-backup-public-key-v1:…   # the printed line
```

- **Keep the public key outside the installation**, with the escrowed key ring (R-BAK-028): a restore into a new cluster needs it. The
  signing key itself needs no escrow: a restore does not use it, and a lost one is replaced.

Acceptance criteria:

- The written file is readable by its owner only, standard output is the public key alone, `--public` prints the same line from the file
  and from a pipe, and a second run over the file fails and leaves it (`TestBackupCommands`).
- The signing Secret is mounted in the backup CronJob and in no other pod (`TestR_BAK_033_ChartSigning`).

## Verification of the design

### R-BAK-029 · Backup and restore test suite
Priority: **MVP** · Covers: OPS-032, OPS-035

Go integration tests against PostgreSQL and the per-change S3 store of
[ha-and-helm.md](ha-and-helm.md) R-HA-051, plus an end-to-end drill in kind. The suite runs on
every change; the drill runs nightly and on dispatch as the leg `e2e-backup` of HA and Performance (nightly), a dispatch on the commit that closes the phase
([ha-and-helm.md](ha-and-helm.md) Q-HA-154, the owner's rule for long legs), as the "Restore drill, Quader backup" row of [ha-and-helm.md](ha-and-helm.md) R-HA-052.
Scenarios 1, 2, 5, 7 and 10 also run per change as integration tests without a cluster (Q-BAK-47). The point-in-time
drill has no run in the pipeline.

1. **Consistency under load.** A loop publishes npm and NuGet packages, deletes some, empties the
   trash and runs garbage collection with `storage.gc.grace_period: 0s` every 10 s, while
   `quader backup create` runs. The backup is restored into a fresh database and bucket. Then, for
   every untrashed and trashed file item in the restored database, `GET /files/<projectKey>/<repoKey>/<path>`
   (or the trash API) returns bytes whose SHA-256 equals the item's digest; `npm view` lists
   exactly the versions in the restored database; and `quader backup verify --deep` exits `0`.
2. **Source blobs garbage-collected after the backup.** After backup B, every package is deleted
   and `gc-full` runs with grace `0s`, so the source bucket holds none of B's blobs. Restoring B
   succeeds and scenario 1's download check passes.
3. **Overlapping runs.** Two Jobs created from the CronJob at once: one exits `0`, the other `3`;
   the target holds one new backup.
4. **Garbage-collection hold and lease** as in R-BAK-007's criteria.
5. **Incremental and retention** as in R-BAK-006 and R-BAK-016.
6. **Restore across versions** as in R-BAK-023.
7. **Derived state** as in R-BAK-022.
8. **Drain and crash.** `kubectl drain` during a backup run and during a restore, and `kill -9`
   of each, as in R-BAK-010, R-BAK-012 and R-BAK-021: every Job ends `Complete` without manual
   steps.
9. **Recovery time.** The drill restores a reference data set (the medium profile of R-HA-050)
   and reports the restore duration per phase, and the backup's copy throughput per mode
   (`server`, `stream`); the numbers are measured, not promised.
10. **Revocations survive.** A token revoked and a user disabled after the backup's snapshot stay
    revoked and disabled after the restore (R-BAK-024).

Acceptance criteria:

- Every scenario above passes in CI; the drill publishes its timings as a job artifact of the run that closes the phase.

## Deferred

| ID | Priority | Item |
|---|---|---|
| OPS-036, OPS-037 | P2 | Repository export and import (a partial, per-repository copy); a backup restores whole installations only |
| OPS-038 | P2 | Identity-service configuration export; login providers are file configuration (INV-15) |
| OPS-032 (excluded repositories) | P2 | Excluding individual repositories from a backup; a virtual repository or permission that names an excluded one would restore dangling |
| quader-only | P1 | A scheduled deep or sampled `verify`; the schedule verifies the newest backup shallow (Q-BAK-85) |
| quader-only | P2 | Targets other than S3 (file system, Azure Blob, Google Cloud Storage native APIs) |
| quader-only | P2 | Restoring one repository or one package from a backup into a running installation |
| quader-only | P2 | Sharding one run's blob copy over several pods (an Indexed Job by digest range); one pod copies today (R-BAK-006 "Throughput") |

## Security notes

- **A backup is a full copy of the database.** It holds personal data (users, e-mail addresses,
  audit records with client addresses), token hashes, sealed secrets and the complete permission
  model. Protect the target like the database: separate account or project, server-side
  encryption, restricted readers (R-BAK-015, R-BAK-026). Transient tables with live secrets (UI
  sessions with raw ID tokens, PKCE verifiers) are never exported (R-BAK-004).
- **Credential separation.** Only backup, verify and restore pods hold target credentials; a
  compromised web or worker replica cannot read or delete backups. The backup role in turn has read
  access to the whole database and blob store and write access to the target (H-47), and cannot
  write the record of the verifications (Q-BAK-85). No such pod holds Valkey credentials.
- **Restore is a security event.** It undoes every access removal made after `snapshotAt`, as a
  PITR restore does (H-37). The restore ends all UI sessions, replays the revocation journal
  (R-BAK-024), writes `system.restored` and prints the warning. Skipping the replay takes an
  explicit flag and is recorded in the audit event.
- **Integrity and authenticity.** Checksums in the manifest detect corruption, its signature a forgery (R-BAK-033, R-BAK-034): with a
  signing key, writing to the target is not enough to decide what a restore loads. Without one it is (H-46).
- **Keys are never in the backup** (R-BAK-028), so a stolen backup does not reveal upstream
  credentials or webhook secrets; it does reveal everything else listed above unless the table files are
  encrypted to age recipients (R-BAK-027, H-48).
- **Valkey is not backed up**, so nothing cached there (including authorization decisions) can
  leak through a backup or be revived by a restore (R-BAK-022).

## Decisions

Each question below was decided by the development agent from the listed options; the choices stand until the owner objects.

### Q-BAK-1 · Form of the database part of a backup

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `pg_dump` with Quader's exported snapshot | Ship `pg_dump`/`pg_restore` in the image; dump with `--snapshot=<id>` so the GC hold and the dump share one snapshot; restore with `pg_restore` | Proven tool, parallel dump and restore, schema included | `pg_dump` refuses servers newer than its own major version ([pg_dump](https://www.postgresql.org/docs/current/app-pgdump.html)), so the image needs the newest client binary and its libpq next to the static Go binary (R-ARCH-001); the dumped schema bypasses Quader's migrations; row filters (only referenced blob rows, transient tables) and per-table checksums need extra passes |
| (b) Quader-native `COPY` export in one `REPEATABLE READ READ ONLY` snapshot | Every table via `COPY (SELECT …) TO STDOUT` from one exported snapshot; restore builds the schema with Quader's migrations and loads with `COPY FROM` | No extra binary; version-independent text format; the schema is always Quader's own; filters, checksums, GC hold and table locks sit in one code path; parallel with imported snapshots | Quader maintains the export and load code and the table registry; a migration test must keep the registry complete |
| (c) Platform PITR referenced by a manifest | The backup records a PITR timestamp of the platform (CloudNativePG, managed service) and copies only blobs | Smallest backup job; fast database restore on the same platform | Not portable across platforms or providers; the database part is not in the target, so the backup is not self-contained, which INV-19 requires; consistency with the blob copy depends on the platform's archive lag |
| (d) As (b), but `SERIALIZABLE READ ONLY DEFERRABLE` | The snapshot waits for a point free of serialization anomalies | Snapshot consistent with every later serial order | Quader's writers run at `READ COMMITTED` (R-ARCH-019), so there are no serializable transactions whose anomalies it would avoid; it can delay the start indefinitely; PostgreSQL's own documentation calls it "not beneficial for a dump which is intended only for disaster recovery" ([pg_dump](https://www.postgresql.org/docs/current/app-pgdump.html)) |

**Choice:** (b) — a Quader-native `COPY` export of every table from one `REPEATABLE READ READ ONLY`
snapshot, with the tables locked `ACCESS SHARE` before the snapshot, restored through Quader's own
migrations.

**Rationale:** The consistency of (a) and (b) is the same, one MVCC snapshot. What decides is
everything around it: the GC hold must be committed before the snapshot and the pins derived from
it, the blob rows must be filtered to the referenced set, transient tables must be left out, and
every file needs a checksum. All of that is Quader code under (a) as well, plus a second binary
whose major version must track the newest server. (b) also makes the restore independent of the
PostgreSQL major version and runs the schema through the same migrations as every installation,
which is the path the rest of the spec tests. (c) fails INV-19's "backup in S3" on its own and ties
the backup to one platform; it stays available as the complementary PITR of R-HA-023. The
development agent would revisit this if the drill (R-BAK-029 scenario 9) shows a load time that a
`pg_restore`-style parallel index build would cut by more than half, or if a table type appears
that `COPY` text cannot round-trip.

**Applied in the spec:** R-BAK-004 (registry), R-BAK-005 (snapshot, table locks and the shared
migration lock of [ha-and-helm.md](ha-and-helm.md) R-HA-019, export on the session host),
R-BAK-021 step 4 (load, including the `TRUNCATE` of migration-seeded rows), R-BAK-023 (version
independence).

### Q-BAK-2 · Keeping a running backup's blobs away from garbage collection

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Grace period longer than any backup | Require `storage.gc.grace_period` > the longest backup and abort runs that exceed it | No new mechanism | A first full backup of many terabytes takes longer than the 24 h default; tests run with grace `0s`; the bound is a guess that fails silently when wrong |
| (b) Pause all collection during a run | A run sets the deletion pause of R-HA-025 for its whole duration | Trivially correct | Reclamation stops for hours every day; a crashed run blocks collection until someone notices |
| (c) Global hold until pinned, then per-blob pins with a lease | Hold `all` from before the snapshot until the to-copy set is pinned, then only pinned digests are kept; a lease bounds a dead run's effect | Correct for any grace period and any run length (proof in R-BAK-007); the global phase lasts only as long as streaming the referenced set; pins shrink as copies finish; incremental runs pin only new blobs | One more table and one more statement in the collector's transaction; pins for a first full backup are one row per blob |
| (d) Snapshot-visibility hold | The release trigger records the removing transaction's ID; collection keeps a blob whose release is not visible in a running backup's snapshot | No pin rows | Depends on `blob_gc_queue` never losing a release: today's queue deletion in R-STOR-024 can, under `READ COMMITTED` re-evaluation, delete an entry another transaction just updated; the proof rests on transaction-ID visibility functions that are hard to test |

**Choice:** (c) — a global hold from before the snapshot until the to-copy set is pinned, then
per-blob pins, both under a lease.

**Rationale:** The safety of a completed backup does not depend on the hold at all: a run writes
its manifest only after every listed digest is confirmed in the pool. The hold's job is liveness,
that a run is not failed by collection, and (c) achieves it for every grace period with a proof
that uses only the row-lock argument R-STOR-024 already relies on. (a) is unsafe exactly where
backups matter most, large first backups. (b) is simple but turns every backup into a daily
reclamation stop. (d) avoids pin rows but moves the proof onto a queue invariant the storage page
does not guarantee today. The development agent would revisit this if pin inserts for the first
full backup of the reference data set take longer than five minutes, which would call for pinning
in key ranges.

**Applied in the spec:** R-BAK-007 (protocol, proof, lease), R-BAK-009 (`hold`,
`backup_blob_pin`), R-BAK-014 (`quader_backup_gc_hold`, `quader_gc_candidates_held_total`,
`QuaderBackupGlobalHoldLong`); cross-page: storage.md R-STOR-024 gains the hold check.

### Q-BAK-3 · Blob layout in the target and incremental backups

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Full copy per backup | `backups/<id>/blobs/…` holds every referenced blob | Each backup is independent; deletion is a prefix delete | Storage and copy time grow with every backup; the catalog's own system backups have exactly this problem and limit themselves to small installations (OPS-032) |
| (b) Shared content-addressed pool plus a sorted blob list per backup | One pool; each backup lists its digests; a run copies only digests missing from the previous backup's list; retention deletes backups and then sweeps unreferenced pool objects | Incremental by construction, because a digest never changes content; a restore needs one backup's list and the pool; deletion is provably safe (R-BAK-017) | Deleting a backup frees space only through the sweep; a damaged pool object affects every backup that lists it, which `verify` detects |
| (c) No blob copy; rely on source versioning | The backup records object versions in the source bucket | No copy at all | The backup lives in the source bucket's failure domain; a deleted bucket or account takes the backups with it; not a backup in a configurable S3 target |
| (d) One archive per backup | A tar or zip per backup, like the catalog's export format | One object per backup | Not incremental; restore of one object needs the archive; multi-terabyte archives |

**Choice:** (b) — a shared content-addressed pool in the target, one sorted blob list per backup,
incremental by digest, mark-and-sweep retention.

**Rationale:** Quader already identifies blobs by SHA-256 (INV-4), so the pool reuses the source's
layout and its immutability, and an incremental run is a sorted merge instead of a change log. A
restore still needs nothing but the target. (a) and (d) make daily backups of large installations
impractical, and (c) is not a separate copy. The cost of (b), a shared pool where one damaged
object hurts several backups, is covered by `verify` and the per-run spot check. The development
agent would revisit this if the sweep's full listing of the pool becomes the dominant cost of a
run (above about 50 million objects), which would call for per-backup delta lists.

**Applied in the spec:** R-BAK-002 (layout), R-BAK-006 (diff and copy), R-BAK-016, R-BAK-017
(retention and sweep).

### Q-BAK-4 · Where run state and the one-at-a-time rule live

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Session advisory lock | The run holds a PostgreSQL advisory lock for its duration | Released automatically when the session ends | Needs a session-mode connection for hours; gives other replicas no progress, state or hold to read; the collector would need the lock too |
| (b) Row with a partial unique index and a lease | `backup_run` with `backup_run_one_active`, heartbeat and lease | Works through any connection path; the same row carries progress, hold and result for metrics, API and the collector; abandoned runs are detected by lease | Needs the fencing rules of R-BAK-010 for a stalled process |
| (c) Lock object in the target | A conditional `PutObject` lock file in the target | Also excludes other installations | Conditional writes are not available on every S3-compatible store; invisible to the collector and the API |
| (d) CronJob `concurrencyPolicy: Forbid` only | Kubernetes prevents overlap | Nothing to build | Manual Jobs bypass it, and Kubernetes documents that a CronJob may create two Jobs for one time |

**Choice:** (b), with (d) as the first line — a `backup_run` row guarded by a partial unique index
and a lease; the CronJob still uses `Forbid`.

**Rationale:** INV-3 keeps mutual exclusion whose failure would corrupt data in PostgreSQL, and the
row is the one object that the collector, the API and the metrics all need anyway. (a) would add a
long session-bound connection and still need a row for visibility. (c) would only be a second,
store-dependent guard; the target marker (R-BAK-002) covers the cross-installation case at the
level the stores allow. The development agent would revisit this if a stalled run ever writes a
manifest after its lease expired, which would call for (c) on stores that support conditional
writes.

**Applied in the spec:** R-BAK-009 (table, `interrupted`, heartbeat for every operation),
R-BAK-010 (insert, abandonment, waiting for a stale run's lease instead of refusing, fencing),
R-BAK-012 (`Forbid`, exit `3` as `FailJob`).

### Q-BAK-5 · Derived state that outlives the old database

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Nothing | Rely on TTLs and self-validating keys | No work | Keys and `ETag`s built from `rev_seq` repeat with different content after a restore; a shared Valkey serves entries of the old installation; clients get wrong `304`s |
| (b) Flush Valkey during the restore | The restore deletes Quader's keys | Valkey starts clean | Needs Valkey access and credentials in the restore Job; a still-running old installation refills it; does nothing for client-side `ETag`s |
| (c) New Valkey keyspace plus a revision offset | Every Valkey key carries `system_state.keyspace_id`, which a restore replaces; every registered revision column grows by 2^32 | Stale Valkey entries become unreachable without touching Valkey; client `ETag`s and `If-Match` values from the old installation can never match again | Every Valkey key carries one more segment; a registry of revision columns to keep complete |
| (d) An incarnation in every key and every `ETag` | Mix the incarnation into all derived identifiers | Covers future counters automatically | Changes every format page's `ETag` rules; every client revalidates everything after each restore, even unchanged documents |

**Choice:** (c) — a new Valkey keyspace ID and an offset of 2^32 on every registered revision column.

**Rationale:** The restore moves counters backwards, and two different consumers remember them:
Valkey (inside Quader) and clients (outside). A keyspace ID handles the first without any Valkey
access from the restore Job, and it also isolates a restored installation from an old one that
still runs on the same Valkey. The offset handles the second with a fixed rule in one place, while
`ETag`s keep their format. (d) would reach the same result with edits on every format page. The
development agent would revisit this if a page adds a client-visible counter that does not fit the
naming rule of the registry test.

**Applied in the spec:** R-BAK-022 (fix-ups, registry, test); [architecture.md](architecture.md)
R-ARCH-030 carries the keyspace `<ks>` in every key and channel, and R-ARCH-009 and R-ARCH-018
register `packages.rev_seq` and `cluster_epoch.epoch`; [ha-and-helm.md](ha-and-helm.md) R-HA-057
rule 7 and R-HA-025's `post-restore` move to a new keyspace instead of a flush, and R-HA-060 and
R-HA-042 give the restore Job no Valkey credentials or egress. Cross-page: R-HA-025's
`post-restore` applies the revision offset as well.

### Q-BAK-6 · Encryption of backup contents

Status: **Decided by the owner on 2026-11-29** — option (b), with R-BAK-027 built now and optional: "Option A, ein Backup muss nicht
verschlüsselt sein." He chose it from four options (D3 of the decisions queue, H-48 and H-1314): (a) R-BAK-027 as specified, optional;
(b) mandatory, a backup without recipients refused unless `backup.encryption.allow_plaintext: true`, with the pool named by the
copies' keyed names (Q-BAK-65 (b); the development agent's recommendation); (c) (b) and every pool object encrypted under a naming key
the backup pod would hold; (d) R-BAK-027 left at P1. There is no `allow_plaintext` switch, and nothing refuses a backup without
encryption.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Server-side encryption only | SSE-S3 or SSE-KMS on the target, default `s3` | No key for Quader to manage; works with server-side copy | Anyone with read access to the target reads the database files |
| (b) (a) plus optional client-side encryption of the database files | age encryption of table files and the blob list to configured recipients (P1); pool objects stay server-side encrypted | The sensitive part (personal data, token hashes, permissions) is unreadable without an escrowed identity; the backup role needs only public keys; blobs stay deduplicated | One more secret to escrow; P1 |
| (c) Client-side encryption of everything | Pool objects encrypted too | Nothing readable in the target | No server-side copy; deduplication only with convergent encryption, which leaks equality; every restore decrypts terabytes |

**Choice:** (b) — server-side encryption with default `s3` at MVP; client-side encryption of the
database files to age recipients at P1.

**Rationale:** The database part is where the sensitive data is; package blobs are mostly content
that a registry serves to many readers anyway. Encrypting the small part client-side gives most of
the protection of (c) at none of its cost to copying and deduplication. At MVP, a default of SSE-S3
and a separate target account (R-BAK-015) are the protection, and H-48 records what stays open. The
development agent would revisit the P1 ranking if an installation must keep backups with a
provider that the owner does not trust with personal data.

**Applied in the spec:** R-BAK-026 (MVP), R-BAK-027 (built 2026-11-29), H-48.

### Q-BAK-7 · Restore target: empty installation only, or reuse of an existing blob store

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Empty database and empty blob prefix | The restore refuses anything else | Never mixes two installations' objects; no orphans afterwards; no risk from an old installation's collector | A restore copies every blob even when the old bucket survived |
| (b) Empty database, existing blob prefix reused | Present objects of the right size are kept; the rest is copied | Fast recovery when only the database was lost | Leaves orphans that need the orphan sweep (P1); an old installation still running would delete referenced objects |
| (c) In-place restore over a running installation | Replace data under live replicas | No new installation | Requires stopping everything anyway; mixes old and new state on failure |

**Choice:** (a) at MVP; (b) at P1 as `--existing-blobs reuse` (R-BAK-025), explicit and `refuse` by default: the flag is the
operator's statement that the old installation is stopped, which the restore cannot check, so a marker of this installation alone does
not switch it on. Built on 2026-12-07 with Q-BAK-120 to Q-BAK-123; check 5's refusal names the flag.

**Rationale:** INV-19 asks for restore into an empty installation, and (a) has no state that two
installations could share by accident. (b) is valuable for the database-only disaster, but it
needs the orphan sweep and the deletion pause, both P1, so it ships with them. (c) adds risk for no
gain. The development agent would revisit the P1 ranking if the drill's restore time for the
reference data set exceeds the recovery time an installation commits to.

**Applied in the spec:** R-BAK-020 checks 4 and 5, R-BAK-021, R-BAK-025. **Applied** in the code:
[reuse.go](../../internal/backup/restore/reuse.go).

### Q-BAK-8 · Restore with a newer Quader release

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Same release only | Restore requires the backup's exact version | Simplest | Operators must find and run an old image during an incident; old backups become hard to use |
| (b) Any release that embeds the backup's steps | Migrate to the backup's step, load, migrate forward | Uses the existing, tested migrations; any later release of the major restores any earlier backup | The runner needs an "up to step N" mode; a major that drops steps must say which release restores older backups |
| (c) Convert while loading | Load an old backup directly into the newest schema with per-table converters | One migration pass | A second, untested migration path per schema change |

**Choice:** (b) — any release whose embedded migrations contain every step of the backup with the
same checksums.

**Rationale:** Migrations are already append-only and checksummed (R-HA-018, R-ARCH-026), so the
data of step N always loads into the schema of step N, and the path forward is the one every
upgrade takes. (a) puts an avoidable obstacle into an incident, and (c) duplicates every
migration. The development agent would revisit this if a release has to squash migrations within a
major.

**Applied in the spec:** R-BAK-020 check 2, R-BAK-021 steps 2 and 5, R-BAK-023; cross-page:
architecture.md R-ARCH-026 (runner mode on a locked connection, with the caller's statements in
the final `schema_state` transaction).

### Q-BAK-9 · Backup CronJob off by default

Status: **Decided by the owner on 2026-11-07** — option (a), replacing the development agent's choice (b).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Off by default | `backup.enabled: false`; operators opt in | The minimal install stays minimal | An installation without backups is the default, which the owner constraint treats as a core requirement |
| (b) On by default, target required | Rendering fails without a target bucket unless backups are disabled explicitly | Nobody runs without backups by accident; the failure names the fix | One more value in the minimal install |
| (c) On by default, target in the blob bucket | Default target is a prefix of the blob bucket | Works without extra configuration | Same failure domain as the data (R-BAK-002); a bucket deletion takes the backups too |

**Choice:** (a) — the CronJob is off by default. `backup.enabled: true` turns it on, and only then
does rendering fail without `config.backup.target.bucket`.

**Rationale:** The owner decided that an installation opts in. The backup needs a bucket of its own,
which the operator has to provide anyway, so a fail-fast default forces every installation, preview
installations included, to configure or switch off something it did not ask for. Once an
installation turns the backup on, (b)'s rule holds: rendering fails without a target and names it.
(c) stays rejected: it would look like a backup without being one. The local development profile
sets `backup.enabled: true` with a second bucket of its S3 store and `allow_same_bucket` unset, so the
drill runs there and in every end-to-end set layered on it.

**Applied in the spec:** R-BAK-012 (the CronJob with `backup.enabled: true`, the render failure only
then). [ha-and-helm.md](ha-and-helm.md) R-HA-060, R-HA-029 and R-HA-031 render the CronJob only with
`backup.enabled`, fail without `config.backup.target.bucket` only then and leave the bucket out of
the minimal install; R-HA-045 renders the alerts of the backup runs only with the backup (R-BAK-014),
and R-HA-051 still creates the second bucket `quader-backups`. The chart side of this choice is
[Q-HA-17](ha-and-helm.md#q-ha-17--the-backup-cronjob-is-off-by-default), decided the same way.

### Q-BAK-10 · Resuming an interrupted restore

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

A restore of a large installation runs for hours, and a node drain may happen at any time
(INV-12). The question is what the next attempt does with a half-restored database.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) No retry | The restore Job has `backoffLimit: 0`; an interrupted restore leaves a database that is no longer empty, and the operator drops the schema, empties the blob prefix and starts again | Simplest; the "empty installation" check needs no exception | A drain during a multi-hour restore fails the restore Job and loses all progress; recovery needs manual database work during an incident |
| (b) Explicit `--resume` | The operator reruns with a flag that accepts the state the earlier attempt left | Resumption is a deliberate act | The Job's own retry pod runs without the flag and refuses, so a drain still fails the Job; the operator must edit the restore Job's arguments to continue |
| (c) Automatic resumption keyed to the backup ID | Step 2 writes a schema anchor naming the backup ID before its first change; any later attempt for the same backup ID continues where the last one stopped; any other attempt refuses | A drain or crash costs one pod restart; the Job's retry policy works as for the backup; the forgotten-`restore.enabled` protection stays, because a finished restore removes the anchor | The precondition has one documented exception; every step must be idempotent or guarded, which the procedure states step by step |

**Choice:** (c) — automatic resumption keyed to the backup ID through a schema anchor, with the
migration lock held for the whole restore.

**Rationale:** The owner requires that a node drain cause no outage. A restore is the moment when
the installation is already down, so losing hours of restore work to a routine drain prolongs the
outage directly. (c) makes the restore Job behave like the backup Job: evicted, restarted,
continued. The anchor is written before the first change, so there is no window in which a
half-written database lacks it, and the migration lock keeps a terminating old pod and its
successor from working at the same time. (b) does not help the case that matters, a retry by the
Job controller. The development agent would revisit this if a step of the procedure turns out not
to be idempotent and cannot be guarded by the marker's phase.

**Applied in the spec:** R-BAK-020 (check 4 exception, check 5), R-BAK-021 (lock, anchor, phases,
resumption), R-BAK-012 (restore Job failure policy); [ha-and-helm.md](ha-and-helm.md) R-HA-060
gives the restore Job `restore.backoffLimit: 2` and the backup Job's pod failure policy.

### Q-BAK-11 · Bounding a hung backup run

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

A run that hangs (a stuck connection, a store that accepts requests and never answers) keeps its
pins, the one-active slot of R-BAK-010 and the CronJob's `Forbid`, so no further backup starts.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Job `activeDeadlineSeconds` | Kubernetes kills the Job after a fixed time ([ha-and-helm.md](ha-and-helm.md) R-HA-060 proposed 21600 s) | Built in | Kills a healthy first backup of a large installation every time, because that takes longer than any fixed limit that still catches hangs quickly (Q-BAK-2's premise) |
| (b) Alert only | No limit; `QuaderBackupRunningLong` and `QuaderBackupStale` fire | Never kills a healthy run | A human must find and delete the pod; until then no backup runs |
| (c) Progress-based self-cancel | The heartbeat renews the lease only while the run makes progress; after `backup.stall_timeout` without progress the run fails as `stalled` and the Job retries | Catches hangs within minutes, whatever the run's total length; releases pins and the slot by itself | The progress signal must cover every phase, including bounded lock waits; one more setting |

**Choice:** (c) — the run cancels itself after `backup.stall_timeout` (30 minutes) without
progress; the Job has no `activeDeadlineSeconds` by default.

**Rationale:** Length is the wrong signal: a large first backup is long and healthy, a hung run can
be short and broken. Progress distinguishes them. The lease already expires when a process dies;
tying its renewal to progress extends the same mechanism to a process that lives but does
nothing, and the fencing of R-BAK-010 already handles a process that wakes up after its lease
ended. `QuaderBackupRunningLong` stays as the alert for a run that progresses too slowly. The
development agent would revisit this if a phase is found whose work cannot report progress
within `stall_timeout`, for example a single server-side copy that takes longer.

**Applied in the spec:** R-BAK-013 (stall detection), R-BAK-011 (`stall_timeout`), R-BAK-012
(no `activeDeadlineSeconds`); [ha-and-helm.md](ha-and-helm.md) R-HA-060 and R-HA-031 set
`backup.activeDeadlineSeconds` and `restore.activeDeadlineSeconds` to 0, not rendered.

### Q-BAK-12 · The `backup` command in M0

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Implement `quader backup` in M0 | The create and restore paths are built with the foundation | The command works from the first release | The backup needs the table export classes and the revision registry of later milestones (M5); building it now would freeze formats that are not designed yet |
| (b) Leave the command out until M5 | `quader backup` is an unknown command | Nothing half-built | Scripts and the chart cannot reference the name until M5 |
| (c) Reserve the name; every `quader backup` subcommand returns "not implemented yet" and exits non-zero (chosen) | `cmd/quader/main.go` dispatches `backup` to `errNotImplemented` | The name and the exit code are fixed now; the chart and documentation can refer to it | A command that exists and does nothing |

**Choice:** (c).

**Rationale:** The subcommand names are part of the surface of [architecture.md](architecture.md) R-ARCH-001, and
M0 must not decide the backup format. A reserved name fixes the surface without a format. The development agent
would revisit this at the start of M5, when the command is implemented and the reservation ends.

**Applied in the spec:** no requirement text changed. The backup format and procedure of this page are unchanged;
the M0 state is the command's reservation only.

### Q-BAK-13 · Where the manifest schema lives

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `internal/backup/manifest.schema.json` | The path R-BAK-003 named | Matches the text | The package that owns the Go type is `internal/backup/format`; a schema one directory up cannot be embedded by it, so the type and its schema would drift |
| (b) `internal/backup/format/manifest.schema.json`, embedded by the package (chosen) | The schema sits next to `Manifest` and is exported as `format.ManifestSchema` | One package owns the type, its encoding and its schema; a test validates every manifest it writes against it | R-BAK-003 changes its path |

**Choice:** (b).

**Rationale:** The acceptance criterion of R-BAK-003 asks that a JSON Schema validates every manifest the suite writes. That only holds if the schema cannot be forgotten when the type changes, which an embed in the owning package guarantees. The development agent would revisit this if a tool outside Go needs the file at a stable URL.

**Applied:** R-BAK-003 acceptance criterion; `internal/backup/format/schema.go`, `internal/backup/format/format_test.go`.

### Q-BAK-14 · The package cut of the backup lane

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One package `internal/backup` | Format, ports, runner, registries and commands in one package | No import questions | Eight work packages edit one directory; the format, which the sweep, verify, restore and the create pipeline all read, has no seam of its own |
| (b) `format`, `target`, `fixup` and the runner as packages, the journal as `internal/journal` (chosen) | `internal/backup/format` (ID, layout, marker, manifest, blob list and its merge), `internal/backup/target` (the port of the S3 target and an in-memory fake in `targettest`), `internal/backup/fixup` (the restore's registry), `internal/backup` (exit codes, run states, run store, lease handle, ports, operation interfaces, metrics) and `internal/journal` | Each work package owns files in directories no other package edits; the shared shapes are fixed once and have tests; the journal is used by `quader admin post-restore` without the backup | More packages than one |

**Choice:** (b).

**Rationale:** The lane is built by parallel work packages. The only way they stay out of each other's files is shared types that sit in packages none of them owns after the contracts commit. `internal/journal` is separate because the journal is MVP on its own (R-HA-054), is replayed by two commands and has producers in every domain. The development agent would revisit this if a package of the cut grows a second reason to change.

**Applied:** [ADR-157](../decisions.md#adr-157--the-backup-lane-is-cut-into-ports-formats-and-registries-that-its-work-packages-fill-in-files-of-their-own); `internal/archtest/layers.go` (journal is a domain package); [docs/developer/backup.md](../developer/backup.md).

### Q-BAK-15 · The S3 implementation of the target port is built in `internal/blob/s3`

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `internal/backup/target` imports the AWS SDK | The adapter sits with the port | One place | R-ARCH-002 allows the SDK in `internal/blob/s3` only, and the architecture test would fail |
| (b) The port `target.Store` is a leaf package; the adapter is a file of `internal/blob/s3` that implements it (chosen) | `internal/backup/target` imports only the standard library, so `internal/blob/s3` (infrastructure) may import it; the adapter is a client for a second bucket with its own credentials, SSE and part sizes; `cmd/quader` joins it with the backup code | R-ARCH-002 holds; the target client is built by the package that already knows the SDK, its retry settings and its credential chain (R-STOR-031, R-STOR-033) | The adapter's work package edits a package of the storage layer; the port may not import a domain package |

**Choice:** (b).

**Rationale:** R-ARCH-002 names `blob/s3` as the only importer of the SDK, and the backup text of the same page says the target is reached through clients built by `blob/s3`. The port in the domain package lets every other work package test against `targettest.Mem`. The development agent would revisit this if a target other than S3 is added (Deferred), which would add a second adapter behind the same port.

**Applied:** `internal/backup/target/store.go`, `internal/backup/target/targettest`; the adapter is a work package of the lane ([docs/developer/backup.md](../developer/backup.md)).

### Q-BAK-16 · The restore's fix-ups are a registry, not a list in the restore

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-157](../decisions.md#adr-157--the-backup-lane-is-cut-into-ports-formats-and-registries-that-its-work-packages-fill-in-files-of-their-own).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A function in the restore that runs every fix-up | One file lists jobs, keyspace, revisions, usage counters, mirror state | Simple | Every later page that adds derived state edits the restore; the npm and NuGet remote-cache purge, the mirror state and the storage recount belong to other pages' owners |
| (b) A registry with an order and a name, filled by the owner of the state (chosen) | `fixup.Register` for step 6 (one transaction), `fixup.RegisterPurger` for the remote caches of step 7; the restore runs what is registered in order | The same pattern as the table registry (R-BAK-004) and the revision registry (R-ARCH-009); `quader admin post-restore` runs the same fix-ups; a format adds its purger in a file of its own | A registry is package-level state that is frozen at start-up (R-ARCH-032) |

**Choice:** (b).

**Rationale:** R-BAK-022 already says the revision registry is `meta.RegisterRevisionColumn` and that no second list exists. The same argument applies to every other restore fix-up. The development agent would revisit this if the order of two fix-ups starts to matter beyond the constants of `fixup.Order*`.

**Applied:** R-BAK-021 steps 6 and 7, R-BAK-022, R-BAK-008; `internal/backup/fixup`.

### Q-BAK-17 · The to-copy set is inserted in batches with `unnest`, not with `COPY FROM STDIN`

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `COPY backup_blob_pin FROM STDIN` as R-BAK-006 wrote it | The pgx copy protocol on the control connection | Fastest bulk path | The copy protocol is pgx API; only `internal/meta/postgres` may import pgx, so the domain package would need an export API for one statement |
| (b) `INSERT … SELECT unnest($digests), unnest($sizes)` in batches of a few thousand rows (chosen) | A generated query, `RunStore.AddPins` | No driver in the domain; the same transaction semantics; the batch size is a tuning constant | Slower than `COPY` by a small factor |

**Choice:** (b), with a way out: if the pin insert of the first full backup of the reference data set takes longer than five minutes (the revisit condition of Q-BAK-2), the create work package adds a `COPY` method to `internal/meta/postgres` behind `RunStore.AddPins`.

**Rationale:** The interface stays the same either way, so the way out costs one file. The development agent would revisit this when the drill (R-BAK-029 scenario 9) measures the pin phase.

**Applied:** R-BAK-006 step 2; `internal/meta/postgres/queries/backup.sql` (`InsertBackupPins`), `internal/backup/runstore.go`.

### Q-BAK-18 · The backup commands load their configuration as `CommandBackup`, and every failure maps to one exit code and one failure code

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Load as `CommandAdmin` | The admin command set | No new command | The bucket of the target would be optional, so a misconfigured Job would fail later and with exit 1, which the pod failure policy retries |
| (b) A command of its own, `config.CommandBackup`; `backup.target.bucket` is required for it; any configuration error exits 2 naming every key (chosen) | Needs the database, the blob store and the `backup` keys; no role, no Valkey, no key ring check except where the restore opens it | R-BAK-011's "a violation exits 2 and names the key" and R-BAK-012's `FailJob` on 2 hold from the first line of every command | One more command value |

**Choice:** (b). `internal/backup/exit.go` maps every error of the lane to one of the exit codes of R-BAK-013 (`ExitCode`) and one failure code (`ErrorCode`) for `backup_run.error` and `system.backup.failed`; a command returns the error and `cmd/quader` exits with the code.

**Rationale:** A mapping in one place is the only way eight work packages agree on what "temporary" means. The development agent would revisit this when a code needs a distinction the table of R-BAK-013 does not make.

**Applied:** R-BAK-011, R-BAK-013; `internal/config/backup.go` (`ValidateFor`, `validateBackupCoupling`), `cmd/quader/backup.go`.

### Q-BAK-19 · The run store, the lease handle and the slot rule are shared contracts, built once

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Each operation writes its own `backup_run` code | create, delete, verify, the API and the collector each query the table | No coordination | Four copies of the fencing rules; the rule that makes a stalled run safe would be tested in none of them |
| (b) `RunStore` (PostgreSQL implementation `PGStore`), `Handle` (lease, heartbeat, stall) and `AcquireSlot` in `internal/backup` (chosen) | The queries are in `queries/backup.sql`; the table has CHECK constraints that only a create run holds anything and that a finished run holds nothing | R-BAK-010 and R-BAK-013 are implemented and tested once; every operation, including `verify`, heartbeats the same way | A change to the lease rules touches a package every work package imports |

**Choice:** (b).

**Rationale:** The one-active rule, the fenced heartbeat and the wait for a stale run's lease are the part of the lane whose failure corrupts a backup or blocks all of them, so they get one implementation and an integration test (`test/integration/postgres/backup_runstore_test.go`). The development agent would revisit this if the heartbeat needs a second progress signal that `Handle.Tick` cannot carry.

**Applied:** R-BAK-007, R-BAK-009, R-BAK-010, R-BAK-013; `internal/backup/runstore.go`, `handle.go`, `slot.go`, `internal/meta/postgres/migrations/00046_backup.sql`.

### Q-BAK-27 · The S3 target is a second client of the blob store's client code, and a store without conditional writes gets a HEAD check

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A separate S3 client in the backup package | `internal/backup` imports the AWS SDK | Independent of the blob store's client | R-ARCH-002 allows the SDK in `internal/blob/s3` only; the retry classification, error mapping, stall detector and credential files would be written twice |
| (b) `s3target.Target` in `internal/blob/s3` over a second `Client` built from `backup.target` (chosen) | `target.go`, `target_writer.go`, `target_copy.go` implement `target.Store`; the constructor maps `backup.target` to the object-store section and builds its own HTTP client, credential chain and retryer | One place for the SDK, one error classification, the rotation of credential files of R-STOR-031 applies unchanged | The transport and retry settings of the target are the storage.s3 defaults, since `backup.target` has no keys for them |

A conditional create sends `If-None-Match: *` (PutObject, CompleteMultipartUpload). A `412` is `ErrExists`. A store that answers `501`, `NotImplemented` or `400 InvalidArgument` is remembered for the life of the `Target`, and every later conditional create does a `HeadObject` first and writes unconditionally: not atomic, and `ErrConditionalUnsupported` is not returned. The marker and the pool never need the atomic form, because the one-run rule is held in PostgreSQL (Q-BAK-4) and every key below the target is immutable (R-BAK-002). A store that ignores the header silently gets the same guarantee as the fallback.

**Choice:** (b), with the HEAD fallback.

**Rationale:** The target needs the same classification of store answers as the blob store, and the backup lane must run against stores without conditional writes (older MinIO, Ceph, Garage). The development agent would revisit this when the lane needs an atomic create for correctness, which would make a store without conditional writes a configuration error.

**Applied:** R-BAK-002, R-BAK-015, R-BAK-026; `internal/blob/s3/target*.go`, `internal/backup/target/targettest/conformance.go`, `test/integration/backup/target_adapter_test.go`, `docs/developer/backup.md`, `docs/security/backup-and-restore.md`.

### Q-BAK-28 · `quader backup list --json` is flat: `schemaStep` and `keyIds` stand at the top of each entry

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Mirror the manifest | `schema.step`, `secrets.keyIds` nested as in `manifest.json` | The acceptance criteria of R-BAK-018 and R-BAK-028 already say `schema.step` and `secrets.keyIds` | A listing line is a summary, not a manifest; `backup.Listing` (the contract every consumer built against) is already flat; the incomplete entries would carry empty objects |
| (b) Flat summary: `schemaStep`, `keyIds`, `incarnation`, `options`, `encryption` beside `backupId` and `complete` (chosen) | `backup.Listing` as it is | One shape for the CLI and the Go callers; fields that do not exist for an incomplete directory are omitted | The two acceptance criteria are reworded |

**Choice:** (b). `databaseBytes` is the sum of the table files' `compressedBytes` (what the database part occupies on the target); `listing.DatabaseBytes` is the one definition that the listing, the `retained` records and a create run's result share. A manifest that cannot be read (unreadable, naming another backup, or of a higher format) fails the whole listing: retention and the sweep could not tell what to keep, and a listing that hid such a backup would mislead. A higher format is exit 6.

**Rationale:** Nothing reads the nested form yet, and the flat form is what the contract already is. The development agent would revisit this if a consumer wants the manifest's own shape; then `--json --manifests` is the extension, not a change of this array.

**Applied:** R-BAK-018 and R-BAK-028 acceptance criteria; `internal/backup/listing`.

### Q-BAK-29 · A verify run stays in state `starting`; what verify and delete do with what they cannot judge

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. **Superseded for
`verify` by Q-BAK-85:** a verification is no `backup_run` row any more; the rules for findings below still hold.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Give verify phases | Map checking onto `copying` and `finalizing` | The UI shows movement | The states are the phases of a create run (R-BAK-009); a verify showing `copying` would make a reader think blobs move |
| (b) One state, progress by lease renewal (chosen) | The row is `operation = 'verify'`, state `starting` until it ends `completed` (also with findings) or `failed`; its `result` is the report (`verified`, `findings`), so `quader_backup_last_verify_findings` is the number of findings | No new states; the index ignores verify | A long deep verify reads "starting" in the run list |

**Choice:** (b), and for the cases the requirement text leaves open:

- A manifest that does not parse, a table file or blob list that is missing or differs, and a manifest naming another installation than the target marker are findings (`missing`, `size_mismatch`, `file_checksum_mismatch`; `detail` says why). A manifest of a higher format is exit 6 and ends the run `failed` with `format_unknown`. After an adoption (`adoptedAt` set) the installation comparison is skipped, because the marker then names the adopting installation and the backups of its predecessor stay in the target. A blob list that failed its check is not read, so its pool entries produce no findings.
- A digest that several verified backups list is checked once (`HeadObject`, with `--deep` one download) and reported for every backup that lists it, by merging the sorted lists. `--bytes-per-second` throttles the downloads of `--deep` across all workers; the table files are not throttled.
- `delete` and `prune` are `operation = 'delete'` runs; the move to `pruning` is their only phase. A refusal (unknown ID, the only complete backup without `--allow-last`, no marker on the target) is exit 2 and leaves a `failed` row with the code, after the slot is taken and before anything is written. A foreign marker is exit 4 and writes nothing.

**Rationale:** Each rule makes the report say what is wrong without a human reading code, and none of them changes what is written to the target. The development agent would revisit the verify state when the UI wants a progress bar for deep verification.

**Applied:** R-BAK-019, R-BAK-016; `internal/backup/verify`, `internal/backup/retention`, `backup.Finding.Detail`.

### Q-BAK-30 · The sweep builds its keep set only from blob lists it has proven, and a skipped or stopped sweep is a warning

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Trust the lists | Merge the lists as they are and delete what they lack | One download per list | A list that is truncated at a line boundary or replaced would delete live pool objects of a retained backup; the damage is found by the next restore |
| (b) Prove the lists first (chosen) | Before the first delete request every retained backup's list is downloaded and hashed against `blobs.sha256`, and the entry count at the end of the merge must equal `blobs.referenced` | Silent truncation cannot reach the delete request; the cost is a second read of lists that are about 40 bytes per blob compressed | Two reads of every list per sweep |

**Choice:** (b). A list that fails the proof skips the sweep with a warning naming the backup, and the run ends `completed_with_warnings`: the backup the run wrote is complete and valid, and `quader backup verify` names the damaged list. A sweep that a foreign or out-of-order pool key stopped is also a warning, drops the batch not yet sent, and leaves `poolSweptAt` unset so that the next run sweeps again. A completed sweep records `poolSweptAt` in the result; "at least every `sweep_interval`" counts from the newest value among the last 50 successful create and delete runs (`retention.RunSweepClock`), and a pool that was never swept is swept. The sweep runs on an empty keep set (after `delete --allow-last`), which empties the pool: that is what the operator asked for.

**Rationale:** Retention deletes only what a verified manifest-and-list pair proves unreferenced, which is the property R-BAK-017 states. The development agent would revisit this if the lists grow so large that the second read matters; the manifest could then carry a per-list digest of the sorted entries to check in the same pass.

**Applied:** R-BAK-016, R-BAK-017; `internal/backup/retention/sweep.go`, `stage.go`, `marker.go`; `backup.Result.PoolSweptAt`.

### Q-BAK-31 · The restore uses one database connection

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Two: the migration runner's session and a load connection | The text of R-BAK-005 | The load transaction is on a connection that never held a lock | Two sessions to drain on `SIGTERM`; the migration lock and the load would be two sessions of one process, so a kill between them could leave one of them alive for a moment |
| (b) One session connection for the lock, the runner, the load, the fix-ups and the finish (chosen) | `postgres.RestoreSession` | The lock lives exactly as long as the one connection, so a killed process releases it with its socket; the budget of R-HA-016 is met with room | Every phase of the restore is serialised on one connection, which they are anyway |

**Choice:** (b). `COPY FROM`, the temporary tables and the advisory lock are all session state; a pooled second connection would add nothing.
**Rationale:** The restore never runs two statements at once, so a second connection can only add a way to leak the lock. Revisit when the load is parallelised per table.
**Applied:** R-BAK-005 (connection count), R-BAK-021 step 1; `internal/meta/postgres/migrate_restore.go`.

### Q-BAK-32 · The load stages the audit table and the tables with a CycleBreak column in temporary tables

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Read the file twice | A first pass over `audit_event` finds the time range, the second copies | No temporary storage | Two downloads and two decompressions of the largest table; the timestamp text depends on the exporting session's settings |
| (b) Copy into a temporary table, let PostgreSQL read the range, insert from it (chosen) | `COPY` into `_restore_stage_<table>`, `audit_create_partitions(min, max)`, `INSERT ... OVERRIDING SYSTEM VALUE SELECT`; a CycleBreak table keeps its stage until every table is loaded, then `UPDATE ... FROM` matched on the primary key | PostgreSQL parses the timestamps; one download; the same path serves both cases | Temporary disk space of the size of the staged table for the length of the transaction |

**Choice:** (b). Only `audit_event` and the tables with a registered CycleBreak (`package_versions.lead_item_id`, `principal.created_by`) take this path; the others are copied directly.
**Rationale:** The cycle partner of a table may load before or after it, so the column can only be filled once every table exists. Revisit when a staged table is too large for the temporary tablespace.
**Applied:** R-BAK-004, R-BAK-021 step 4; `internal/meta/postgres/backup_load.go`, `internal/archtest/sqlrules.go` (the restore files may create temporary tables and assemble statements from catalog names).

### Q-BAK-33 · A restore writes nothing to the target; a missing schema fails check 4

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Probe the target with a `PutObject` and `DeleteObject` as the text says | The restore credential needs write access to the target | Matches the wording | A restore Job whose target credential is read-only (the better practice, R-BAK-015) fails check 7 |
| (b) `HeadObject` on the target, `PutObject` and `DeleteObject` of `_probe/<pod>` on the blob store only (chosen) | The target is only read; the probe object is where the restore writes | The restore needs no write privilege on the backups | A target whose reads work and whose writes would not is not detected, and the restore does not need them |

**Choice:** (b). A schema that does not exist fails check 4 with the statement that creates it (R-HA-014), because creating it is a write before step 2.
**Rationale:** The restore is the one command that must work when little else does, so it asks the target for the least. Revisit if a restore ever writes to the target.
**Applied:** R-BAK-020 checks 4 and 7.

### Q-BAK-34 · The journal and the blob store enter the restore as ports; the verification merges two sorted streams

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Concrete clients in the restore package | The restore imports the journal reader and the S3 client | Fewer types | The AWS SDK may be imported in `internal/blob/s3` only (R-ARCH-002), and the replay work package would have to edit the restore |
| (b) `Session`, `BlobStore` and a `Journal` factory in `internal/backup/restore`; the verification of step 8 merges the live blob rows (digest order) with the blob list without the damaged digests (chosen) | cmd/quader joins the implementations; tests use fakes | Every phase is unit-tested without a database; the journal work package fills one function; the verification needs no temporary table and memory stays bounded | A port per collaborator |

**Choice:** (b). `restoreJournal` in `cmd/quader/backup_restore.go` is the one place the journal work package replaces.
**Rationale:** The checks and the resumption rules are the part of a restore that must not regress, and they are testable only against fakes. Revisit when a second implementation of a port appears.
**Applied:** R-BAK-020 check 8, R-BAK-021 step 8, R-BAK-024; `internal/backup/restore`, `cmd/quader/backup_restore.go`.

### Q-BAK-36 · The backups screen refreshes as one load on the status screen's interval, and keeps pages the user has loaded

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The screen's own faster interval while a run is active | 2 to 5 s polling of the summary and the active run | The blob count moves visibly | A second interval and pause rule beside the status screen's (R-UI-038); a running create changes its progress at the heartbeat, which is seconds apart anyway |
| (b) The status screen's interval and pause control; the summary and the active run are fetched together, and the first page of the list is reloaded unless the user has loaded further pages (chosen) | One `load` returns the summary and, when `active` is set, `GET /system/backups/{runId}` for its `progress`; "Refresh now" does the same | One rule for every status screen (R-UI-048 names it); the status and the progress of the active run never disagree; a list the user has paged into is not thrown away | A run is up to one interval behind; a user who wants it faster presses "Refresh now" |
| (c) Server-sent events | The API pushes progress | No polling | A streaming endpoint for a screen an administrator opens rarely; every replica would need the run's progress (R-API-050 reads PostgreSQL only) |

**Choice:** (b). The `summary` carries the active run's `id` only, so the screen reads the run once per load for the progress that R-UI-048 lists; an auto-refresh reloads the first page of the list only while the list holds at most one page.

**Rationale:** R-UI-048 says "refreshed with the status screen's interval and pause control", and the heartbeat is the resolution of the data. The development agent would revisit this when the summary carries the active run's progress itself, which would save the second request.

**Applied:** R-UI-048 (no text change; the behaviour was specified), `web/src/app/features/system/backups/backups-page.ts`.

### Q-BAK-37 · How the badge of a run reads: green only for a run that ended well, `interrupted` neutral, a lease-expired run as stopped

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One badge per state with the state's colour: green completed, red every ended state that is not completed | `interrupted` red | Two colours | A drain would look like a failure, against R-BAK-012 and R-UI-048 |
| (b) `completed` green; `completed_with_warnings` and a run whose lease has passed in the warning colour; `failed` and `abandoned` red; the five active states blue; `interrupted` neutral, with its sentence (chosen) | Icon and word on every badge; a lease-expired active run reads "Stopped" with "stopped without finishing; the next run marks it abandoned" | Follows the rule "green only for positive status" and the summary's failure rule (`interrupted` never counts; an expired lease does); the colour only reinforces the word | Seven distinct looks |

**Choice:** (b). The status uses the standard badge of the design language; the failure badge of "Last failure" repeats the summary's rule, so the screen shows a failure only where `QuaderBackupFailed` would fire. The text of a stored `error.code` comes from the table of `web/src/app/core/http/problem-messages-backup.ts`, which holds one sentence for every failure code of `internal/backup/exit.go` (R-UI-042); a code the table does not know is shown as the code alone.

**Rationale:** The state of a run is the one fact an administrator reads first, and a false red trains people to ignore the colour. The development agent would revisit this when a state is added to R-BAK-009.

**Applied:** R-UI-048 (the screen's permission is named `settings:read`, as in R-API-050 and as the System status screen has it, not `system.read`), R-UI-042, `web/src/app/features/system/backups/backups-model.ts`, `backup-state.ts`.

### Q-BAK-35 · The gauges of the job are one evaluation of single-row reads per replica and 30 seconds

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One aggregate statement | A new query returns the newest success, failure, verify, the active runs and both holds in one round trip | Literally "one query" | `RunReader` is a contract the other packages build against; a statement that returns six facts needs its own row type and tests, and the API reads the same facts separately anyway |
| (b) One evaluation of the reader's single-row reads, reused for 30 s (chosen) | `gauges.Collector.Refresh` reads the newest success, the newest ended failure, the active runs, the newest verify, both holds and the outbox backlog, then keeps the values for 30 s | The reads are the ones the API and the collector's hold check already use; one rule set (`gauges.ReadJobs`) serves the gauges, the summary and the info block, so they agree by construction | Six to eight cheap statements per replica and interval instead of one |

**Choice:** (b). R-BAK-014 says "one evaluation of single-row reads on that small table" where it said "one query".

**Rationale:** The load that the requirement protects against is a cost that grows with the pins or with the scrape rate. Neither does: no read names the pin table (a test fails if a file of the package does), the pins left come from the active run's `progress` written by its heartbeat, the table is pruned to `backup.run_history`, and the evaluation runs once per `metrics.db_gauge_interval` with a 30 s reuse floor whatever the scrape rate. The development agent would revisit this if `pg_stat_statements` on a large installation shows the eight statements as a cost.

**Applied:** R-BAK-014 (metrics paragraph); `internal/backup/gauges/jobs.go`, `collector.go`.

### Q-BAK-49 · The backup reads the blob bucket with `backup.source.credentials` when `separate_credentials` is set

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Reuse `storage.s3.credentials` and let the chart mount different files at the same paths | The backup pod gets other bytes under the paths of the runtime credential | No new key | The shared `quader.yaml` would lie about which credential a pod holds; the path names the runtime Secret in every pod |
| (b) `backup.source.separate_credentials` and `backup.source.credentials` (the keys of `storage.s3.credentials`), used by `quader backup create` for the blob client (chosen) | The chart sets both when the blob credentials are static, with files of `secrets.backupSource` | The config says what the pod reads with; no change for a workload identity, where `separate_credentials` stays `false` | A key pair more; `separate_credentials` with `static` and a missing file exits 2 naming the key |

**Choice:** (b). Only `create` reads the source blobs; the restore writes the bucket and keeps `storage.s3.credentials`.

**Rationale:** R-BAK-015 gives the backup no right to write or delete in the blob bucket. The development agent would revisit this if `verify` or `delete` need to read the source bucket.

**Applied:** R-BAK-011, R-BAK-015; `internal/config/backup.go`, `cmd/quader/backup_create.go`.

### Q-BAK-41 · The summary finds the run that last listed the target among the newest runs of each operation

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The newest successful create or delete run | One `Last` per operation | Cheapest | A `create --no-prune` records neither `retention` nor `retained` (R-BAK-016), so the newest run would blank the stored backups until the next pruning run |
| (b) The newest 25 runs of each of the two operations, the one with the newest finish that recorded a retention (chosen) | `List` per operation, decode `result`, keep the newest with `retention` | A run without pruning or a failed run never hides the last listing; `asOf` and `runId` stay honest | Two small reads with 25 results decoded; more than 25 runs of an operation in a row without a listing leave both fields `null` |
| (c) A column on `backup_run` that marks the listing run | Migration and a write by the backup pod | Exact | A schema change for a display |

**Choice:** (b).

**Rationale:** The result already carries what is needed, and the lookback is bounded by the history that the table keeps anyway. Only a successful run counts: a failed run stores no result. The development agent would revisit this if the schedule ever runs far more often than pruning.

**Applied:** R-API-050 (`storedBackups`, `retention`); `internal/api/v1/backups_api.go` (`listedTarget`).

### Q-BAK-42 · The verify gauges come from the newest finished verify run and the findings its result stores

Status: **Superseded by Q-BAK-85:** the gauges read the newest `backup_verification` row that ended `completed` or `failed` and its
`findings_count`, which counts every finding.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Any finished verify run | Includes `interrupted` and `abandoned` runs | Simple | A drained verify would reset the findings to zero and move the timestamp without having checked anything |
| (b) `completed`, `completed_with_warnings` and `failed` (chosen) | A verify that exits 5 ends `failed` with its report in `result` (R-BAK-019); the findings are `len(result.findings)` | A verify that found something keeps the alert on until a clean verify runs; interrupted and abandoned runs leave the gauges alone | A `failed` verify that stored no report (an error before the checks) reads as zero findings with a new timestamp |

**Choice:** (b).

**Rationale:** `backup.VerifyReport` is the object the verify package stores, and its `findings` array is the count the alert needs. The development agent would revisit this when the verify package records an explicit findings count or distinguishes an aborted verify from a clean one.

**Applied:** R-BAK-014 (`quader_backup_last_verify_*`); `internal/backup/gauges/collector.go`.

### Q-BAK-43 · The restore's item store publishes nothing, refuses blob and job calls, and leaves the vulnerability hook out

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Real signals, blob store and queue | Valkey, a blob client with its guard and the job queue | Identical to a replica | Needs Valkey credentials and the worker's registry in a pod that must hold neither |
| (b) Stand-ins that do nothing or refuse (chosen) | Signals that publish nothing; a blob store and a job queue that return an error; no vulnerability hook | A removal of cached files needs none of them: it releases references in the database and calls the format hooks; any other use fails loudly instead of writing | A future hook that enqueues a job on removal would fail the restore at step 7 until it is wired |

**Choice:** (b). The change log is not written either: replicas that start after the restore read the epochs and tables from the database, and the fix-up raised `cluster_epoch` (R-BAK-022). The advisory tables are empty after a restore (R-VULN-026), so the vulnerability hook would evaluate nothing.
**Rationale:** A refusing stand-in turns a wrong assumption into a failed restore with a message, which the Job reports and an operator can act on. Revisit when a storage hook enqueues a job.
**Applied:** R-BAK-008, R-BAK-021 step 7; `internal/app/wire_restore_items.go`, `test/integration/backup/restore_caches_test.go`.

### Q-BAK-23 · The database half of the snapshot is pgx code in `internal/meta/postgres`, its session settings are startup parameters, and the backup role holds one pooled connection

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The `Snapshotter` implemented in `internal/meta/postgres` as the cut said | The pgx file implements the port of `internal/backup` | One file | `internal/meta/postgres` is infrastructure and cannot import the domain package that defines the port, its exit codes and `format.BlobIterator` |
| (b) `postgres.BackupSnapshot` with plain types in `internal/meta/postgres/backup_snapshot.go`; `backup.PGSnapshotter` adapts it and maps its errors to the exit codes (chosen) | The pgx half knows connections, locks, `COPY` and the catalog; the adapter in `internal/backup` (like `PGStore`) gives it the port's shapes | Layering holds; the snapshot protocol is in one file | Two files for one port |

**Choice:** (b). The session settings of R-BAK-005 step 2 are not issued as `SET` statements: the architecture test reserves session-level `SET` for the migration runner (R-ARCH-019), so `statement_timeout = 0`, `idle_in_transaction_session_timeout = 0` and `lock_timeout = backup.database.lock_timeout` are startup parameters of the snapshot and export connections, and the wait for the migration lock polls `pg_try_advisory_lock_shared(3, 0)` for at most `backup.database.migration_wait` instead of one `pg_advisory_lock_shared` under a 15-minute `lock_timeout` (the same effect, and the wait can name the holder). For the role `backup`, `postgres.Open` opens one pooled connection of class `backup` on the session host (it serves the run row, the heartbeat and the pins) instead of the request and control pools, so a run holds `2 + backup.database.parallel` connections, all named `quader:<pod>:backup`; export connections open on first use. A server in recovery is refused before the pool opens, by a probe with any target session attribute (exit `2`, `pg_is_in_recovery`).

**Rationale:** The criterion "never more than 4 connections of the class `backup`" holds only if the pod's own pool is one of them. The development agent would revisit this if a run needs a second control connection, for example to let the heartbeat bypass a long pin insert.

**Applied:** R-BAK-005; `internal/meta/postgres/backup_snapshot.go`, `db.go`, `internal/backup/pgsnapshot.go`.

### Q-BAK-24 · A failure of the pruning phase after the manifest is a warning of the run, not a failed backup

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The run fails (exit `1`) | Retention and the sweep are part of the run | A broken retention is loud | The Job retries and writes a second, identical backup; the first is complete and stays |
| (b) `completed_with_warnings`, exit `0`, the cause in `result.warnings` (chosen) | The manifest is the commit point; what follows cannot undo it | No duplicate backups; the API and the UI show the warning | A retention that never works is only a warning, visible on the screen and in the log |

**Choice:** (b). A run that was taken over (`ErrSuperseded`) still stops: it must not delete. The next run prunes again.

**Rationale:** The completeness of a backup does not depend on the pruning (R-BAK-007 safety). The development agent would revisit this if operators report storage growing unnoticed, which would call for an alert on a warning of the pruning phase.

**Applied:** R-BAK-009 (state `pruning`); `internal/backup/create/finalize.go`.

### Q-BAK-25 · A prefix that holds backups or pool objects but no marker is exit 4

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Write the marker whenever it is missing | Any run that finds no marker writes one | Self-healing after a deleted marker | A target someone else filled is claimed silently; two installations with the same prefix and no marker both claim it |
| (b) Write it only on an empty prefix; a prefix with objects below `backups/` or `pool/` and no marker is exit `4` naming the prefix (chosen) | R-BAK-002's "the first run on an empty prefix writes it" taken literally | A foreign target is never mixed into | An operator who deleted the marker by hand writes it again by hand |

**Choice:** (b).

**Rationale:** The marker is the only guard between two installations on one target (Q-BAK-4 leaves that case to it). The development agent would revisit this if restores of hand-copied targets turn out to be common.

**Applied:** R-BAK-002; `internal/backup/create/preflight.go`.

### Q-BAK-26 · The lease handle serialises a state change with a heartbeat

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Leave the handle as the contract commit built it | A heartbeat reads the state, then writes fenced on it | No change | A `Transition` or `Fence` that commits between the read and the write makes the heartbeat match no row, which reads as a superseded run: a healthy run cancels itself (found by the integration test of the backup role, once in several runs) |
| (b) One mutex around a state change (database write and assignment) and around a heartbeat's read and write (chosen) | `Handle.move` | The fence means what R-BAK-010 says | A heartbeat waits for a state change that is a single short statement |

**Choice:** (b).

**Rationale:** The fenced heartbeat is the mechanism that cancels a stalled run; it must not fire for the run's own transitions. A unit test moves the state 400 times against a 1 ms heartbeat. The development agent would revisit this if a transition ever becomes a long operation.

**Applied:** R-BAK-010; `internal/backup/handle.go`, `internal/backup/create/run_test.go`.

### Q-BAK-44 · A retry pod of the same Job takes over a dead run at once; any other pod meets the heartbeat rule

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-BAK-010 let a starting pod treat a run with a heartbeat younger than 3 × `heartbeat_interval` (45 s by default) as alive and exit `3`. A Job's retry pod after a `kill -9` or an OOM kill starts within seconds to a minute, so it would meet exactly that heartbeat, exit `3`, and the pod failure policy would fail the Job: the takeover the requirement describes would never happen for the case it was written for.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A shorter stale threshold | 3 × heartbeat becomes 1 × or a fixed few seconds | No new input | A run that is merely slow to heartbeat (a database stall, a GC pause) is declared dead and a second Job overlaps it; the fence still protects the manifest, but the overlap is the case exit `3` exists for |
| (b) The pod failure policy retries exit `3` | `3` leaves the `FailJob` list | No new input | Kubernetes' backoff starts at 10 s and is not configurable per Job, so the retry still meets a young heartbeat; and an independent overlapping Job would retry as well instead of failing at once |
| (c) The run row records its Kubernetes Job; the same Job waits, any other pod gets exit `3` (chosen) | `backup_run.job_name`, from `QUADER_JOB_NAME` (the pod's `job-name` label through the downward API) | A Job runs one pod at a time, so a run of the same Job whose pod is not the starting one is dead by construction; an overlapping independent Job or a manual run has another or no identity and still gets exit `3` | A column and an environment variable of the chart; a Job with parallelism above 1 would break the premise (the chart renders 1) |

**Choice:** (c). The starting pod of the same Job polls every `heartbeat_interval` until the dead run's lease has passed, for at most `lease_duration` + `heartbeat_interval`, then inserts its row, which abandons the old run and deletes its pins. If the lease does not pass in that time (a run that keeps heartbeating, which a single pod of the Job cannot do), the command exits `3`. The fencing of R-BAK-010 stays the safety net should the old process still run.

**Rationale:** The Job identity is the one fact that tells a retry from an overlap, and Kubernetes guarantees the premise. The wait for the lease is kept (instead of an immediate takeover) so that nothing changes for the fencing proof: the old run's hold ends by its lease as before. The development agent would revisit this if the Job is ever rendered with parallelism above 1.

**Applied:** R-BAK-010 (text and acceptance criterion); migration `00049_backup_run_job.sql`, `queries/backup.sql`, `internal/backup/slot.go`, `internal/backup/create`, `cmd/quader/backup_create.go`; chart `templates/_backup.tpl` (`QUADER_JOB_NAME`), `test/chart/backup_test.go`.

### Q-BAK-50 · The backup login writes its audit events through a function, not through INSERT on the audit trail

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `INSERT` on `audit_event` as before | The run uses the audit writer | The writer's log copy and registry checks | The login can write any event under any actor, including `authz.*` and `system.restored` |
| (b) A `SECURITY DEFINER` function that writes the four backup events as `system:backup` (chosen) | `backup_record_event(action, outcome, replica, reason, details)`; `EXECUTE` for the backup login and the runtime role, none for PUBLIC | The login can forge a backup event at most, and only with the outcomes `success` and `failure`; no new role, no second connection | The writer's registry validation of `details` is not applied (the function does not check the schema), and the log copy is a line of the backup process |
| (c) The run writes audit through the connection of another role | A second credential in the backup pod | Full writer | A second secret in the pod that holds the target credential: more to steal, not less |

**Choice:** (b). Migration `00050_backup_audit_function.sql`; `backup.PGEvents` is the writer of the create and delete runs. Two findings of the same audit are settled with it: grants given to a role that `database.backup_role` no longer names are revoked (the migration records the role in `system_state` and revokes exactly what it granted), and `ALTER DEFAULT PRIVILEGES` without `FOR ROLE` was verified to reach the tables and audit partitions that a non-superuser migration login creates later (it applies to the login that ran it, which is also the owner of the `SECURITY DEFINER` function that attaches partitions).

**Rationale:** The remaining forgery, a false `system.backup.completed`, is the one H-555 already names for the run record. The development agent would revisit this if the events gain fields that need the registry's schema check.

Since then: the function also accepts the outcome `warning`, for `system.backup.completed` alone
([Q-BAK-61](#q-bak-61--the-completed-event-of-a-run-with-warnings-is-a-warning)), checks three values of that event and writes the
journal's record of the backup from them (Q-BAK-17350).

**Applied:** R-BAK-015; `internal/meta/postgres/backup_grants.go`, `internal/backup/pgevents.go`, `internal/backup/pgfacts.go`; `test/integration/backup/create_audit_test.go`.

### Q-BAK-51 · A server-side copy is bounded by a deadline derived from the object's size, ticks the run through a callback on the object reference, and a copy that outlasts its bound makes the caller stream

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The byte-idle watchdog judges a copy | The request is cancelled after `idle_transfer_timeout` without a body byte | Nothing new to configure | `CopyObject`, `UploadPartCopy` and the completion of a multipart upload have no body whose bytes could show progress; the store answers when the work is done, so every copy longer than 60 s was cancelled with a bare cancellation that `auto` did not read as "stream instead" |
| (b) A deadline of 2 minutes plus the size at 8 MiB/s per request; progress by callback; an expired bound is `ErrServerCopyUnavailable` (chosen) | `CopyObject` is bounded by the whole object, each `UploadPartCopy` by its part, the completion by an eighth of the object; the HTTP client of these requests has no response-header timeout; `ObjectRef.Progress(copied)` is called after each part and every 10 s while a request is outstanding; a bound that expires aborts the multipart upload within 10 s and returns `ErrServerCopyUnavailable` | The run's lease stays alive for as long as the copy is allowed to take; `auto` streams after a copy that cannot finish, `always` fails it; a stuck store cannot hold a run forever | The rate is an assumption: a store slower than 8 MiB/s inside itself falls back to streaming, which is slower still; `WithCopyBound` changes it in tests only |

Streaming uploads of unknown size take their part size from `PutOptions.SizeHint` (at least `ceil(size / 9,000)` rounded up to 1 MiB, an error up front above 5 TiB); without a hint the part size grows by the configured size every 1,000 parts, which reaches about 850 GiB instead of 156 GiB. A download's idle watchdog runs only while a read waits for the network, so a consumer that pauses cannot fail it. An abort of a multipart upload runs detached from a cancelled context but under a 10 s deadline.

**Choice:** (b).

**Rationale:** A copy is the one request the lane makes whose duration is the store's, not the network's; the only honest limit is a function of the size. The development agent would revisit the rate when a store is measured below it, and could then make it a key of `backup.copy`.

**Applied:** R-BAK-006, R-BAK-013, R-BAK-005; `internal/backup/target/store.go` (`ObjectRef.Progress`, `PutOptions.SizeHint`), `internal/blob/s3/s3target/target_copy.go`, `target_writer.go`, `idle.go`, `blobsink.go`, `client.go`.

### Q-BAK-52 · The pruning phase reports a listing page as progress, bounds every delete by `finalize_timeout`, and keeps blob-list decoders small

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Tick only on deletions | As built first | No change | A pool with many kept keys and few orphans lists for minutes without a tick; the lease is not renewed and the fence before the first delete batch fails as `superseded`, so the sweep never completes |
| (b) Tick per listing page, bound each delete, small decoders (chosen) | `listing.PageSize` (1,000 keys) is one tick in the pool listing, the scan of `backups/` and the listing of a backup directory; every delete request of the phase runs under `finalize_timeout`; blob lists are written with a 1 MiB zstd window | The fence margin of R-BAK-010 holds for the whole phase; a zombie delete run cannot finish a batch after a later run has taken the slot | The window shortens the match range of a list, which is sorted hex lines and does not need one |

**Choice:** (b). A delete that reaches its deadline is a temporary failure (exit 75), as is any database or target error that `backup.Classify` calls temporary; other errors stay exit 1. Measured: with the default window an open blob-list reader held about 10 MiB, so a sweep or `verify --all` over 100 retained backups held about 1 GB; with the 1 MiB window about 2.4 MiB (`TestR_BAK_017_OpenBlobListReadersStayInBoundedMemory`, 100 readers: 240 MB). Memory still grows with the number of retained backups.

**Rationale:** R-BAK-013 names a listing page as progress. The development agent would revisit the memory bound when retained backups reach the hundreds; the merge would then run in bounded groups of lists.

**Applied:** R-BAK-010, R-BAK-013, R-BAK-016, R-BAK-017; `internal/backup/retention`, `internal/backup/listing`, `internal/backup/classify.go`, `format.NewBlobListWriter`.

### Q-BAK-53 · A long statement of the restore is progress for a bound, the streaming sink is bounded in memory, and a finished restore of the same backup is not an error

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Progress only per file read and per phase | The text of R-BAK-013 for the restore as built | Nothing to add | A statement that reads no file (the insert from a stage table, a fix-up, `storage_usage_recount()`, a backfilling migration step, the deletion of unreferenced blob rows) can run longer than `backup.stall_timeout`; the watchdog cancels it, it rolls back, and the next pod repeats it forever |
| (b) A keepalive around exactly those statements, bounded by four times `backup.stall_timeout` (chosen) | `Restorer.whileTicking` reports progress while the statement runs, for at most the bound | A long but healthy statement is not a stall; a hung one still is, after the bound | The bound is a constant multiple, not a key |
| (c) No watchdog during the database phases | Hang detection only in the transfers | Simple | A hung database connection holds the migration lock and the Job for ever |

The streaming sink buffers an object whole only up to 8 MiB whatever `storage.s3.multipart.threshold` is, uploads larger objects in parts of `multipart.part_size`, and bounds the bytes all concurrent writes hold together by a budget of 256 MiB (a part always fits). A restore Job with 16 copy workers and a 2 GiB limit therefore cannot be pushed out of memory by many large blobs.

A pod killed after the commit of step 9 and before its exit leaves a database with no anchor, no marker and `restored_from.backupId` equal to the backup: the next pod ends with exit 0 and says "already restored". Without `restored_from` of that ID the database is a foreign one and check 4 refuses it as before. Errors of the object store are mapped like the database's: a transient one or an open circuit exits 75, a refused credential or bucket exits 2, the rest exits 1.

**Choice:** (b), the memory bound, the already-restored rule and the mapping.
**Rationale:** A restore that is retried by the Job must make progress on every attempt; each of the three cases would otherwise repeat for ever or fail a Job that succeeded. Revisit if the bound needs to be a key, or if a statement of the restore needs more than four times the stall timeout.
**Applied:** R-BAK-013, R-BAK-021; `internal/backup/restore/restore.go` (`whileTicking`, `alreadyRestored`, `classify`), `internal/meta/postgres/backup_load.go` (`LoadPlan.Keepalive`), `internal/blob/s3/s3target/blobsink.go`.

### Q-BAK-54 · A blob whose row is not ok is listed as damaged and not copied, and the previous blob list is verified while it streams

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Copy by digest only, as first built | Only a missing object or a wrong size is damage | Simple | A blob with `content_status = 'corrupt'` and the right size is copied and, via the previous list, never copied again: after the repair every later backup still points at the corrupt pool object and a restore serves it as `ok` |
| (b) The snapshot reads the status; a blob that is not `ok` goes to `blobs.damaged` with it and is not copied (chosen) | `format.BlobEntry.Status`; the diff skips the pin; the previous list's `damaged` entries are not "known", so the first backup after the repair copies the blob over the old pool object | The pool never gains a copy of a blob the installation itself calls damaged; the repair of R-STOR-027 reaches the backups | A backup of an installation with damaged blobs ends `completed_with_warnings` until they are repaired (it did already for a missing object) |

The same change checks the previous blob list the way the sweep checks the lists it merges (Q-BAK-30): the run hashes and counts it while the diff streams it, reads the rest after the merge, and fails with `pool_damaged` on a mismatch with the manifest's `blobs.sha256` and `blobs.referenced`, before the hold turns `pinned`.

**Choice:** (b) and the verification.

**Rationale:** The completeness of a backup rests on the previous list (R-BAK-007 safety); a list that is not the one its manifest names must not decide which blobs are skipped. The development agent would revisit this if the damaged set grows large enough that a per-run list in memory matters (it is the set of non-`ok` rows, normally empty).

**Applied:** R-BAK-006; `internal/backup/format/bloblist.go` (`Status`), `internal/meta/postgres/backup_snapshot.go` (`BlobStream`), `internal/backup/create/diff.go`.

### Q-BAK-55 · Shutdown and exit codes of the create run: aborts have a deadline, a stall decides its exit code, a throttled wait is progress

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) As first built | Aborts of open uploads run detached with no deadline; the error a cancelled stage ended with decides the exit code; a limiter sleeps silently; an unreadable marker is exit 1 | Nothing to change | A slow target keeps a run past the grace period of its pod, so it ends `abandoned` instead of `interrupted`; a stalled run whose last error carried an exit code of its own exits with that one and is not retried; a throttled copy longer than the lease loses it; a foreign object at the marker's key is retried instead of refused |
| (b) Each abort runs under `Deps.AbortTimeout` (8 s) and all of them in parallel; `ErrStalled` and `ErrSuperseded` decide the exit code (75 `stalled`, 1 `superseded`); the rate limiter ticks while it sleeps; a marker that does not decode is exit 4 (chosen) | | The run ends inside the grace period; the Job retries a stall; a throttled copy keeps its lease | A multipart upload whose abort timed out is left to the target's lifecycle rule (R-BAK-015) |

**Choice:** (b). The server-side copy's own progress is the callback of Q-BAK-51 (`ObjectRef.Progress`), set by the pipeline to tick the run's handle; the streaming copy passes the size of the object as `PutOptions.SizeHint`.

**Rationale:** R-BAK-013 defines progress as anything the run waits on within a bound, and R-BAK-012 gives the pod 30 s to end. The development agent would revisit the abort deadline if pods get a shorter grace period.

**Applied:** R-BAK-012, R-BAK-013, R-BAK-002; `internal/backup/create/create.go`, `run.go`, `util.go`, `copy.go`, `preflight.go`.

### Q-BAK-45 · The restore drill runs in a second namespace of the dev cluster

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-BAK-021 and R-HA-060 name the drill: "restore the newest backup of the local profile into a second namespace with a fresh CloudNativePG cluster and a fresh SeaweedFS bucket". The suite needs the pieces of a second installation and a choice of where they run.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A second kind cluster | A cluster of its own for the restored installation | Nothing is shared with the source | Two clusters on one runner; the target and the blob store would have to be reachable across the Docker network; the operators, the PKI and the images are installed twice |
| (b) A second namespace of the dev cluster, with a database, a Valkey and a bucket of its own (chosen) | `deploy/dev/restore-ns.sh`: CloudNativePG cluster, Valkey with Sentinels, an empty bucket in the dev SeaweedFS, a copy of the dev CA, of the S3 logins of its roles and of the key ring | The operators and the PKI exist once; the restore Job, the migration Job and the roles are the chart's, installed with the sequence of R-BAK-021; about 25 s to set up | The key ring is a copy of the source's (it has to be: R-BAK-020 check 3); the object store is shared, and its logins separate the two installations (Q-BAK-8520) |
| (c) The same namespace with a second release | `helm install quader2` beside `quader` | Least setup | Names collide (`quader-db`, `quader-tls`), the NetworkPolicies of the source admit the new pods, and "empty database" would be a second database of the same cluster |

**Choice:** (b). The restored installation has one replica of each role, no edge and no identity provider; the test reaches it through port-forwards to its Services and a client pod runs `npm view` against its Service name.

**Rationale:** (b) is the shortest path that still exercises everything R-BAK-021 lists: the empty database with the schema and no relation, the empty blob prefix, Secrets in place, the Job as an ordinary Job and the final `helm upgrade`.

**Applied:** `deploy/dev/restore-ns.sh`, `restore-ns.yaml`, `values-restore.yaml`; [e2e.md](../developer/e2e.md#the-backup-tests).

### Q-BAK-46 · The drill judges files by their bytes: untrashed items through the API, every referenced blob through the objects of the restored bucket

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-BAK-029 scenario 1 says that every untrashed and trashed file item returns bytes whose SHA-256 equals its digest, "`GET /files/…` (or the trash API)". The trash can's API (R-STOR-023) lists, restores and removes entries and serves no file's bytes, so a trashed item cannot be fetched.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Judge the untrashed items only | `GET /files/…` for each | Simple | The trashed item, whose blob the backup must keep, is not looked at |
| (b) `GET` for untrashed items, and a Job in the restored namespace that reads the object of every referenced blob from the restored bucket and hashes it (chosen) | The blob keys derive from the digests (R-STOR-001), so reading `sha256/<h0h1>/<h2h3>/<hex>` and hashing it is the check, whoever references the blob | Covers the trashed items and every other reference; independent of the API | The Job reads the bucket with the S3 login; a blob that is referenced twice is read once |
| (c) A debug route in the release image | A route that serves a trashed item | Direct | A route the product does not have, only for the test |

**Choice:** (b). The load deletes files into the trash can, removes some of them for good at once and empties the trash can of the rest every ninth round, through the trash can's API (since 2026-12-16; before, it set `trashed_at` by SQL), and so the garbage collector with grace period 0s meets the blobs of trashed and of emptied items.

**Rationale:** The invariant of the backup is on blobs, not on routes: a blob that an item (trashed or not) references must be in the restored bucket with its digest. (b) checks exactly that. The development agent would revisit it when the trash can serves a trashed file's bytes: then the trashed items are fetched through it as well.

**Applied:** `test/e2e/backup_drill_test.go` (`blobObjectsMatch`), `test/e2e/backup_env_test.go` (the load).

### Q-BAK-47 · The scenarios of R-BAK-029 that need no cluster run against the integration stack, the others on the cluster

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-BAK-029 lists ten scenarios and says "Go integration tests … plus an end-to-end drill in kind". The cut gave scenarios 1, 2, 5, 7 and 10 to the integration tier.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Everything on the cluster | Each scenario is a test of `test/e2e` | One place | A change that touches the lane would wait for a kind leg of 40 minutes to learn that scenario 5 broke |
| (b) Scenarios 1, 2, 5, 7 and 10 also as integration tests; 1, 3, 8, 9 and 10's journal parts on the cluster (chosen) | `test/integration/backup/scenario_*_test.go` use the real S3 store, PostgreSQL, the create pipeline, the restore and replicas started in the test process | Per-change feedback in seconds to a minute; each scenario is judged with the real adapter | Scenario 1 runs there with generic files, not packages (the drill adds npm and NuGet) |

**Choice:** (b). Scenario 4 (hold and lease) and 6 (restore across versions) are the criteria of R-BAK-007 and R-BAK-023 and keep their tests (`create_hold_test.go`; scenario 6 is H-568).

**Rationale:** The integration tier runs on every change and covers the logic; the cluster adds what only Kubernetes does: Jobs, pod failure policy, eviction, a second namespace. The development agent would revisit it if the integration stack gets a Kubernetes.

**Applied:** `test/integration/backup/scenario_{1,2,5,7,10}_test.go`, `scenario_env_test.go`; [backup.md](../developer/backup.md).

### Q-BAK-48 · The timings of scenario 9 are a JSON artifact of the drill, measured on the data of the drill

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Scenario 9 says the drill "reports the restore duration per phase, and the backup's copy throughput per mode (`server`, `stream`); the numbers are measured, not promised", and the acceptance criterion says the drill "publishes its timings as a job artifact".

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The test log | `t.Logf` | Nothing to build | Not an artifact; it is read by hand |
| (b) `backup-timings.json` in the artifact directory (chosen) | The drill writes the durations of the backup Job, of the restore Job with `phasesSeconds` of the restore's JSON output, of the final `helm upgrade` and of the drain tests; the leg uploads `.out/e2e/` | Machine-readable; one artifact per run, kept 14 days | The reference data set is small (the medium profile of R-HA-050 is not built on kind); the numbers are those of the data set the drill uses |
| (c) A metric | A gauge pushed somewhere | Trendable | A Job exits; nothing scrapes it |

**Choice:** (b). The reference data set is the drill's own; the medium profile of R-HA-050 belongs to the performance runs, not to the drill. The copy throughput per mode is measured by the Jobs of the drill with a bandwidth cap, so it is a bound check, not a throughput claim.

**Rationale:** The spec asks for measured numbers and an artifact; it does not ask for the medium profile on a laptop-class kind cluster. The development agent would revisit it when the nightly performance workflow runs the medium profile.

**Applied:** `test/e2e/backup_env_test.go` (`timings`), `.github/workflows/performance.yml` (job `e2e-backup`).

### Q-BAK-60 · E5.12's CI bullets run in the backup and restore of `TestBackupJournal`, with the issuer double started by the set, against a restored installation configured like its source

Status: Decided by the development agent — selected from the options below; it stands until the owner objects.

Context: roadmap E5.12 asks that a replayed disable of a CI mapping also suspends every later enabled mapping of its tier
([ci-federation.md](ci-federation.md) R-CI-020, Q-CI-11) and that a single-use subject token issued before the restore finished
answers `subject_token_predates_restore` (R-CI-018, R-CI-029). The integration tier covers both against a restored database; on the
cluster they need the issuer double of `deploy/dev/oidcstub.yaml`, which the sets `full`, `access`, `access-long`, `ci` and `ci-ha`
start and `backup` does not. The second installation is configured by `values-restore.yaml`, whose base URL is
`https://localhost:8080` whatever port the source's edge has (8102 in the nightly leg `e2e-backup`), and which has no copy of the dev
CA at the path the source mounted it then (`/var/run/secrets/quader-dev/keycloak-ca.crt`, named by the issuer's `caBundleRef`; since R-HA-043 both
installations mount the dev CA at `/etc/quader/ca/ca.crt` through `trustedCA`): a restored
issuer could neither accept the source's audience nor fetch its keys.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Stay at the integration tier | As today | Nothing to build | The restore Job's replay and the restored installation's exchange never run together |
| (b) A test of its own in the set `backup` | Its own backup and restore | Isolated | One more cycle of about 4 minutes |
| (c) In the cycle of `TestBackupJournal` (chosen) | The set starts the double (`QUADER_E2E_OIDCSTUB=1`). Before the snapshot: an issuer of the double with single use and a clock skew of 5 s, a read policy on `bak-npm`, four mappings of the system tier: M0 (priority 5, project R), M1 (10) and M2 (20, read and deploy) for project P, M3 (30, project Q); an exchange for P at the source matches M1. After the snapshot: M1 disabled, a token for R minted. After the restore: the replay lists M1 applied and M2 and M3 suspended, M0 stays enabled; the token minted before the restore finished answers `400 subject_token_predates_restore`; a token minted after `restored_at` plus the skew exchanges through M0, and its second use answers `subject_token_replayed`; a fresh token for P answers `no_matching_mapping` | One cycle; the setup is a few requests | `TestBackupJournal` grows by about a minute |
| (d) In the set `ci-ha` | The CI fixture is there | The double and the reference setup exist | The set has no backup harness and runs the scatter profile on a hosted runner; the second installation would join it |

**Choice:** (c). The second installation is configured like its source, as R-BAK-021 assumes: `restore-ns.sh` sets
`config.server.base_url` from the edge port of the cluster, as `up.sh` does, and `values-restore.yaml` mounts the dev CA from the
namespace's `quader-tls` at the source's path and lists it in `proxy.outbound.tls.ca_files`. The Jobs check the configured CA files at start, so
`values-restore.yaml` (and `values-dev.yaml`, where the backup runs) sets `backup.extraVolumes` and `restore.extraVolumes` with the mounts;
the global `extraVolumes` stay the Deployments' (Q-HA-149 holds). The vulnerability drill needs the same
trust for its first sync ([vulnerability-scanning.md](vulnerability-scanning.md) Q-VULN-127).

**Rationale:** the bullets are two more things a restore withholds, in the same cycle as the others of E5.12. The development agent
would revisit it if `TestBackupJournal` passes 15 minutes on the dev cluster: then the CI part moves to a test of its own (b).

**Applied:** `test/e2e/backup_journal_test.go`, `test/e2e/backup_ci_test.go`, `deploy/dev/e2e.sh` (set `backup`),
`deploy/dev/restore-ns.sh`, `deploy/dev/values-restore.yaml`; [e2e.md](../developer/e2e.md#the-backup-tests).

### Q-BAK-61 · The completed event of a run with warnings is a warning

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: a create run that ends `completed_with_warnings` left something out or could not clean up: a damaged source blob that
is not in the backup (R-BAK-006), a pruning that failed after the manifest was written (Q-BAK-24), a sweep that was skipped.
Its `system.backup.completed` was recorded with the outcome `success`, like a clean run's; only `details.outcome` told them
apart, which the audit log's list does not show. Since the audit model has the outcome `warning` for what happened and should
be looked at ([identity-and-authentication.md](identity-and-authentication.md) Q-AUTH-402), that is what such a run is.
`backup_record_event()` accepted `success` and `failure` only (Q-BAK-50).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The same event with the outcome `warning`; the function accepts `warning` for `system.backup.completed` and for no other event of the lane (chosen) | The run picks the outcome from its end state; a migration replaces the function | The list marks the run and the outcome filter finds it; the name still says that a backup exists; what a compromised backup login can forge grows by one outcome of one event | A schema step for one more accepted value |
| (b) An event of its own, `system.backup.completed_with_warnings` | A fifth event of the lane | The action filter tells the two apart | Two names for "a backup was written", so everything that looks for a backup needs both; a name in the permanent registry for what an outcome says |
| (c) Keep `success`, the run state says the rest | Nothing changes | Nothing to build | The audit log shows a green entry for a backup that lacks a blob |
| (d) The function accepts `warning` for all four events | One line less in the function | Simpler check | Widens what the backup login may write for events that have no such end |

**Choice:** (a), as migration `00084_backup_event_warning.sql`: the function is replaced with `CREATE OR REPLACE`, which keeps
its owner and its grants, and its fixed `search_path` is set again, because a replaced function loses it. `details.outcome` stays: it is the run's end state, in the words of R-BAK-009. Exit code `0`, the
metrics and `QuaderBackupFailed` are unchanged: a run with warnings is a success for alerting (R-BAK-014).

**Rationale:** "the backup exists, but look" is what the outcome `warning` means everywhere else in the log. The development
agent would revisit it if the backup lane gains events whose warnings an administrator must tell apart by more than the run's
`result.warnings`, which the backup page shows.

**Applied in the spec:** R-BAK-014, R-BAK-015; [operations-and-observability.md](operations-and-observability.md) R-OPS-016 (the
row of `system.backup.completed`). Code: `finish` in [create.go](../../internal/backup/create/create.go),
[00084_backup_event_warning.sql](../../internal/meta/postgres/migrations/00084_backup_event_warning.sql).

### Q-BAK-62 · A backup reads one copy per blob, the one that allows a server-side copy first

Status: **Decided by the planner in the owner's absence** — selected from the options below; the owner reviews it.

Context: the backup reads one `StoreSource` ([internal/backup/blobsource.go](../../internal/backup/blobsource.go)) and copies
server-side only from the target's endpoint ([internal/blob/s3/s3target/target_copy.go](../../internal/blob/s3/s3target/target_copy.go)).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Per digest, a present copy on the target's endpoint first, verified before not verified, then the others in order; the next copy on a failure (chosen) | One read per blob | Server-side copies wherever a connection shares the target's endpoint; one connection's loss or damage does not mark a blob damaged in the backup | The backup pod needs a read credential per connection |
| (b) Always the first connection | As today | One credential | A blob missing there is "damaged" in the backup although another connection holds it |
| (c) A connection named for the backup | One setting | Predictable | Breaks when that connection is the one that is down |

**Choice:** (a). *Amended on 2026-11-22 by
[Q-BAK-76](#q-bak-76--a-backup-reads-a-draining-connections-copy-after-every-other-copy): a draining connection's copies come after every
other copy, not only last within their group.* **Applied in the spec:** R-BAK-006, R-BAK-030.

### Q-BAK-63 · A restore fills the first connection and the reconciliation the others

Status: **Decided by the planner in the owner's absence** — selected from the options below; the owner reviews it.

Its entry in the decision log: [ADR-239](../decisions.md#adr-239--several-object-store-connections-every-blob-on-every-connection-a-row-per-copy-one-reconciliation-and-a-scrub-per-copy).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The restore writes into the first connection; its fix-up records the copies; the reconciliation fills the others after the workers start (chosen) | One write per blob in the restore | The restore takes as long as with one store; the replicas serve sooner | Until the reconciliation caught up, the restored blobs lie on one connection |
| (b) The restore writes into every connection | Fully redundant when it ends | No window | Restore time multiplied by the connections, from a pool that may be far away |

**Choice:** (a). **Applied in the spec:** R-BAK-021, R-BAK-022, R-BAK-030.

### Q-BAK-64 · The backup's read credential is an element per connection

Status: **Decided by the planner in the owner's absence** — selected from the options below; the owner reviews it.

Context: Q-BAK-49 gave the backup its own read credential of the one blob bucket (`backup.source.credentials`). With several
connections each has its own provider and its own credential.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `backup.source.connections`, flat elements keyed by `connection`; a connection without one is read with its own credential (chosen) | One read-only login per connection where keys are static | R-BAK-015's separation per provider | A list where there were two keys |
| (b) One read credential for every connection | One login | Shorter | Credentials are per provider; one login cannot read two |

**Choice:** (a). Supersedes the form of Q-BAK-49, whose reason stands. **Applied in the spec:** R-BAK-030,
[ha-and-helm.md](ha-and-helm.md) R-HA-072.

### Q-BAK-65 · The pool keeps an encrypted copy as stored, with its record, under the digest's name

Status: **Decided by the planner in the owner's absence** — selected from the options below; the owner reviews it. Its open question
(the names in the pool) is answered by the owner's choice of 2026-11-29 for R-BAK-027 ([Q-BAK-6](#q-bak-6--encryption-of-backup-contents)):
no keyed names now, so (a) stands.

Context: the backup pod holds no key ring and no key (R-BAK-012, R-BAK-028), and a backup reads one copy per blob, a server-side copy first
(R-BAK-030). On an encrypted connection with keyed names the provider cannot tell which file an object is; the pool names objects
`pool/sha256/<hex>` today (R-BAK-006), and the database files of a backup lie in the same target, readable to its readers until R-BAK-027
encrypts them (H-48).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The pool object is the copy as stored, ciphertext and record, named by the digest as today (chosen) | No key in the backup; server-side copies stay | Deduplication across backups and connections by digest as today; a restore and the offline tool read it with the keys of the backup's own `storage_keys` | A reader of the target confirms stored files by name (H-1314), which the database files beside it tell him anyway until R-BAK-027 is built |
| (b) As (a), named by the copy's keyed name and connection (`pool/<connection>/keyed/…`) | The backup takes the name from the copy row | No digest in a name, also once R-BAK-027 encrypts the database files | One pool object per blob and connection read; the blob list carries the pool name per digest; a format change of the backup |
| (c) Plain bytes in the pool | The backup decrypts | Restores need no storage key | The backup pod would hold the key ring and every storage key, which it deliberately never holds |

**Choice:** (a). **Rationale:** a backup that holds no key is the backup's design; the names matter once the database files beside them are
encrypted. Recommendation to the owner: (a) now, (b) together with R-BAK-027. *On 2026-11-22, the evening the development agent gave the owner
the answer (a), [Q-BAK-74](#q-bak-74--an-encrypted-pool-object-is-named-by-its-digest-and-its-key-and-is-copied-again-from-a-connection-that-stays)
changed the name of an encrypted pool object to its digest followed by its storage key's identifier, so that a retired connection's keys can
be destroyed ([storage.md](storage.md) Q-STOR-309 (b)); the pool still names blobs by their digest.*

**Applied in the spec:** R-BAK-031, R-BAK-032, [storage.md](storage.md) R-STOR-087.

### Q-BAK-66 · A deep verification without the key ring checks the structure, and with it every segment

Status: **Decided by the planner in the owner's absence** — selected from the options below; the owner reviews it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Without a key: the record's form, the key's identifier present in the backup's `storage_keys`, the stored size `S(L)`; with `--key-ring <dir>`: every segment, the final segment and the digest (chosen) | Two depths by what the caller holds | The scheduled verification stays keyless; an operator with the ring proves the pool restorable | A keyless deep verification does not prove the bytes |
| (b) The deep verification always needs the ring | One depth | Always a full proof | The verification pod would hold the key ring |
| (c) No verification of encrypted pool objects beyond their size | As a plain `verify` | Nothing to build | `--deep` would say nothing about them |

**Choice:** (a). **Rationale:** what can be checked without a key is checked without one; the proof of the bytes needs the key that opens them.

**Applied in the spec:** R-BAK-019, R-BAK-031.

### Q-BAK-70 · A backup reads the copies of a page of pins when it copies the page, not from the snapshot

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-239](../decisions.md#adr-239--several-object-store-connections-every-blob-on-every-connection-a-row-per-copy-one-reconciliation-and-a-scrub-per-copy).

Context: R-BAK-030 said the run takes "the copies of the snapshot's `blob_copies`". The snapshot ends with the export, while the copy of
a first backup runs for hours after it; copies change meanwhile: the reconciliation adds them, a read or the scrub marks one `missing`, a
drain deletes the copy of a draining connection once no backup holds the blob (R-STOR-056). A pin keeps the blob from collection
(R-BAK-007).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One read at `READ COMMITTED` of the present copies of each page of 1,000 pins, when the copy reaches the page (chosen) | `BackupPresentCopies` over the primary key of `blob_copies` | The run sees the copies as they are when it reads them: a copy added since the snapshot is used, one marked or deleted since is not tried; a blob is immutable, so any present copy is the blob | One more statement per thousand pins |
| (b) The copies inside the snapshot, carried with the pins | The diff joins `blob_copies` | One read of everything | `backup_blob_pin` would grow columns or the run would hold every copy in memory; the copies are hours old when they are used, and a drain in between turns a sound blob into a failed read |
| (c) No lookup: try every configured connection at the key of R-STOR-001 | No query | Nothing to read | Ignores what the installation knows (a `missing` copy, a detached connection), sends a request per connection and blob, and stops working when stage 2 names objects otherwise |

**Choice:** (a). **Rationale:** the copies describe the present, the snapshot describes the content; the backup needs the content of the
snapshot and the copies of now. The development agent would revisit this if a page's lookup showed up in the backup's duration.

**Applied in the spec:** R-BAK-030. Code: `PresentCopies` in [pgfacts.go](../../internal/backup/pgfacts.go),
[copy.go](../../internal/backup/create/copy.go).

### Q-BAK-71 · A blob whose copies all failed, and one only because its connection did not answer, ends the run temporarily

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-239](../decisions.md#adr-239--several-object-store-connections-every-blob-on-every-connection-a-row-per-copy-one-reconciliation-and-a-scrub-per-copy).

Context: R-BAK-030 names a `404`, a size and a digest as the reasons to take the next copy, and is silent about a connection that does
not answer. A provider's outage lasted 17.5 hours (storage.md R-STOR-055); a blob committed in the minute before it lies on that
connection alone until the reconciliation copies it (H-1251).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A timeout, `5xx` or open circuit moves the run to the next copy; when every copy failed and one of them so, the run ends with exit `75` (chosen) | No damage is claimed without evidence about the object | A backup never records a sound blob as damaged, so a restore from it never loses that blob; the Job retries and the next run copies it once the connection answers | During an outage, a backup cannot complete while a blob lies on the failed connection alone |
| (b) Record such a blob under `blobs.damaged` and complete with warnings | The backup completes | A backup exists during the outage | The restore of that backup loads the blob `missing` although the content exists; damage is a statement about the object, which a timeout is not (R-STOR-052) |
| (c) A connection that does not answer fails the run at once | As with one connection | Simple | One provider's outage stops every backup, although the other connections hold the blobs |

**Choice:** (a). **Rationale:** R-STOR-052's rule that only evidence about an object marks it holds for the backup too; the previous backup
stays restorable, and `QuaderBackupStale` says when the outage keeps a new one from completing. The development agent would revisit this if
the reconciliation's window left blobs on one connection for long enough to block backups in practice.

**Applied in the spec:** R-BAK-030. Code: `failureReason` and `one` in [copy.go](../../internal/backup/create/copy.go),
`backup.ErrCopyUnavailable`.

### Q-BAK-72 · The restore's copies are verified only when the process streamed and hashed every blob of step 3

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-239](../decisions.md#adr-239--several-object-store-connections-every-blob-on-every-connection-a-row-per-copy-one-reconciliation-and-a-scrub-per-copy).

Context: R-BAK-030 sets `verified_at` per blob: the restore's time when it was streamed and hashed, `NULL` after a server-side copy. The
fix-up runs in step 6, after the load of step 4 truncated every table, possibly in another pod than step 3 (a resumed restore); a list of
millions of digests does not fit the Job's memory and has no table that survives the load.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One flag of the process: every blob it wrote in step 3 was streamed and hashed, and it skipped none; all copies verified then, none otherwise (chosen) | `Restorer.streamedAll` into `fixup.Env.SinkVerified` | Exact in the two common cases (a target on another endpoint streams everything; a target on the same endpoint copies server-side), constant memory, nothing stored | A mixed or resumed restore records every copy unverified, which the scrub reads first |
| (b) A set of the streamed digests in memory | Per blob | Exact in one pod | Unbounded memory, and lost with the pod |
| (c) A table of the streamed digests that the load does not truncate | Per blob, across pods | Exact | A table outside the export classes of R-BAK-004 only for this, written per blob during the copy |
| (d) Never verified | All `NULL` | Nothing to track | The scrub rereads every blob of a streamed restore at once, although each was hashed |

**Choice:** (a). **Rationale:** `NULL` is never wrong, a claimed verification must be true; the flag is exact where it says verified. The
development agent would revisit this if mixed restores turned out to be common. *Extended on 2026-12-07 (R-BAK-025): an object step 3
kept after `--deep` read and hashed it counts as hashed, so a `--deep` restore that copied nothing server-side records its copies
verified.*

**Applied in the spec:** R-BAK-030. Code: [blobs.go](../../internal/backup/restore/blobs.go),
[storage_copies.go](../../internal/backup/fixup/storage_copies.go).

### Q-BAK-73 · The credentials file of a journal reader is a list of elements keyed by the connection

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-239](../decisions.md#adr-239--several-object-store-connections-every-blob-on-every-connection-a-row-per-copy-one-reconciliation-and-a-scrub-per-copy).

Context: `--journal-credentials-file` and `--credentials-file` held one credential with the keys of `storage.s3.credentials`. R-BAK-030
asks for one credential per source connection and names no form.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `connections: [{connection, credentials_source, role_arn, web_identity_token_file, sts_endpoint, access_key_id_file, secret_access_key_file, session_token_file}]`, the elements of `backup.source.connections`; a connection without an element is read with the blob-store credential and a plain listing (chosen) | One shape for every per-connection credential | The chart renders the backup's and the journal reader's elements alike; the binary checks both with one function; unknown keys are refused | A workload identity is written once per connection |
| (b) A map from the connection id to a credential | `{default: {source: …}}` | Short | A second shape for the same thing; a map key is not checked like a field |
| (c) One credential for every connection | As before | One element | Credentials are per provider (Q-BAK-64's reason) |

**Choice:** (a). **Rationale:** the same reason as Q-BAK-64; one shape, one check. The development agent would revisit this if a provider's
reader needed keys a connection's element does not have.

**Applied in the spec:** R-BAK-030; [ha-and-helm.md](ha-and-helm.md) R-HA-072. Code: `LoadCredentials` and `CredentialsFile` in
[open.go](../../internal/journal/replay/open.go), `quader.journalCredentialElements` in
[_storage.tpl](../../deploy/helm/quader/templates/_storage.tpl).

### Q-BAK-74 · An encrypted pool object is named by its digest and its key, and is copied again from a connection that stays

Status: **Decided by the development agent** — selected from the options below; the owner sees it when it is built. It touches the answer
(a) of [Q-BAK-65](#q-bak-65--the-pool-keeps-an-encrypted-copy-as-stored-with-its-record-under-the-digests-name) (the pool keeps the digest's
name), which the development agent gave the owner on the evening of 2026-11-22: an encrypted pool object's name gains its key's identifier
after the digest, and the pool still names blobs by their digest.

Context: [storage.md](storage.md) Q-STOR-309 (b) destroys a retired connection's keys once no retained backup's pool names one
(R-STOR-100). A pool object is written once per digest and every later backup inherits it (R-BAK-006).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) From the drain on, a blob pooled under a departing connection's key is copied again from a connection that stays, under a name of its own per key (chosen) | `pool/sha256/<hex>.<key id>` beside the plain `pool/sha256/<hex>`; the re-pool of R-BAK-032 | The departing key leaves the retained backups once the older ones leave retention; pool objects stay immutable | Bytes copied again, and the pool holds such blobs twice until the older backups leave retention |
| (b) No re-pool | As today | Nothing to build | The destruction is refused for as long as the blob lives |
| (c) Overwrite the pool object in place | One object per digest | No second copy | Breaks immutability, and an older backup whose snapshot lacks the new key cannot open the new object |

**Choice:** (a). **Applied in the spec:** R-BAK-002, R-BAK-006, R-BAK-017, R-BAK-031, R-BAK-032.

### Q-BAK-75 · The blob list names each digest's pool object and is written after the copies

Status: **Decided by the development agent** — selected from the options below; the owner sees it when it is built.

Its entry in the decision log: [ADR-255](../decisions.md#adr-255--the-storage-keys-of-a-retired-connection-can-be-destroyed-so-that-what-stays-at-a-provider-becomes-unreadable).

Context: with two names per digest (Q-BAK-74) the next run's inheritance, the sweep, `verify` and the restore must know which object a
backup lists. The list is written today during the merge inside the snapshot, before the copies decide which copy, and so which key, a blob
gets.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The final blob list, written after the copies, its pool column resolved from the pins (chosen) | A provisional list during the run, the final one at its end | One file for every reader | One object write more per run, and the pins live until the run's end |
| (b) A provisional list plus a separate list of the copies, kept for good | Two files per backup | No rewrite | Every reader merges two files |
| (c) A summary in the manifest only | Counts per key | Small | Cannot carry the key per digest to the next run's inheritance |

**Choice:** (a). **Applied in the spec:** R-BAK-002, R-BAK-006, R-BAK-007, R-BAK-032.

### Q-BAK-76 · A backup reads a draining connection's copy after every other copy

Status: **Decided by the development agent** — selected from the options below; the owner sees it when it is built. It amends the order of
[Q-BAK-62](#q-bak-62--a-backup-reads-one-copy-per-blob-the-one-that-allows-a-server-side-copy-first) as built (a draining connection's
copy last within each group, R-BAK-030).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A draining connection's copies after every copy on a connection that does not drain; still the fallback when those fail (chosen) | The pool takes a blob under a key that stays | Avoids pooling under a key that is about to be destroyed, and the re-pool that would follow | A server-side copy from a draining connection on the target's endpoint gives way to a stream from another |
| (b) As built: last within each group | Server-side first | Cheaper where a draining connection shares the target's endpoint | The pool takes blobs under the departing key, which the next runs must copy again |

**Choice:** (a). With the fallback over the copies (R-BAK-030, Q-BAK-71) the draining copy is read when every other copy failed, not only
when no other is present, so that a backup never records a sound blob as damaged; the re-pool takes such a blob again in a later run.
**Applied in the spec:** R-BAK-030, R-BAK-032.

### Q-BAK-80 · A re-pooled pin starts with the pool object it inherits

Status: **Decided by the builder** (package 4 of the encryption) — selected from the options below; the owner reviews it.

Its entry in the decision log: [ADR-255](../decisions.md#adr-255--the-storage-keys-of-a-retired-connection-can-be-destroyed-so-that-what-stays-at-a-provider-becomes-unreadable).

Context: R-BAK-032 keeps a re-pooled entry's inherited pool object in the final list when no copy can be read, and writes `+` for every
digest of the to-copy set into the provisional list. The final list resolves `+` from the pins alone; the copy pages through the pins and
must tell a re-pooled entry (keep the inherited object, never damaged) from a new one (damaged, or the run ends temporarily).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The pin of a re-pooled entry is inserted with the pool object it inherits in `backup_blob_pin.pool`; its confirmed copy replaces it; a new digest's pin starts empty (chosen) | One column, one meaning: the pool object the final list names | The final list is a merge of two streams; the copy knows a re-pool by its pin; a re-pooled entry whose copies all fail needs nothing written | A pin's pool is set before its copy for these entries |
| (b) The provisional list carries the inherited pool after the `+` | `+sk-…` | The pin column holds confirmed objects only | The copy reads the pins, not the list, and would need the list besides; a second form of the pending mark |

**Choice:** (a). **Applied in the spec:** R-BAK-032; code: [diff.go](../../internal/backup/create/diff.go),
[copy.go](../../internal/backup/create/copy.go), [finalize.go](../../internal/backup/create/finalize.go), migration `00111_backup_pin_pool`.

### Q-BAK-81 · The re-pool's second condition is the copy's own read of the present copies

Status: **Decided by the builder** (package 4 of the encryption) — selected from the options below; the owner reviews it.

Its entry in the decision log: [ADR-255](../decisions.md#adr-255--the-storage-keys-of-a-retired-connection-can-be-destroyed-so-that-what-stays-at-a-provider-becomes-unreadable).

Context: R-BAK-032 put an inherited entry into the to-copy set when its key's connection departs and "the snapshot's `blob_copies` holds a
`present` copy of the blob on" a connection that stays. The merge streams the referenced set on the snapshot's connection; a second stream of
`blob_copies` inside the snapshot needs another connection that imports the snapshot. The copy reads the present copies of every page of pins
at `READ COMMITTED` anyway (Q-BAK-70), and that read is the one it acts on.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Every inherited entry of a departing key is pinned; the copy takes the copies of connections that stay, and keeps the inherited object when it finds none (chosen) | The condition decided where the copy is made | No second snapshot stream; the copies are those of the moment of the copy, as for every other pin; a blob the reconciliation brought to a staying connection since the snapshot is re-pooled at once | A pin, and a page's lookup, for a blob that only a departing connection holds |
| (b) A sorted stream of the snapshot's present copies on staying connections, merged into the diff | As specified | Fewer pins | A third stream on a second connection of the snapshot, for an answer that is hours old when the copy runs |

**Choice:** (a). **Applied in the spec:** R-BAK-006, R-BAK-032; code: `departing` of [diff.go](../../internal/backup/create/diff.go), `one`
of [copy.go](../../internal/backup/create/copy.go).

### Q-BAK-82 · The keys a restore draws lie sealed in its marker until the fix-up inserts them

Status: **Decided by the builder** (package 4 of the encryption) — selected from the options below; the owner reviews it.

Its entry in the decision log: [ADR-244](../decisions.md#adr-244--encrypted-connections-quaders-own-segment-format-bound-to-the-content-the-wrapped-key-once-at-the-object-a-storage-key-per-connection-under-the-key-ring).

Context: R-BAK-031 has the restore Job draw the keys of an encrypted first connection whose id the backup holds none of, before the first
write. Step 3 writes before step 4's load truncates and reloads every table, `storage_keys` among them; a restore resumed after step 3 must
write and name under the same keys, or the objects it wrote cannot be opened by the restored installation.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The keys are drawn before step 2, sealed with the key ring under their identifiers, carried in `restore_in_progress` (the marker the first migration commits and the load commits again), and inserted by the fix-up of step 6 (chosen) | The marker as the one row that survives the load | A resumed restore finds the keys in the marker; nothing is written before they are durable; the values are the sealed form `storage_keys` holds | A sealed value lies in `system_state` for the restore's duration |
| (b) Insert them into `storage_keys` at once and keep them through the load | The table itself | No second place | The load's `TRUNCATE` would need an exception for one table |
| (c) Draw them in step 6 and write step 3 without | — | — | Step 3 needs the keys to write |

**Choice:** (a). **Applied in the spec:** R-BAK-031; code: `drawKeys` and `prepareSink` of [sealed.go](../../internal/backup/restore/sealed.go),
`RestoreMarker.StorageKeys` of [migrate_restore.go](../../internal/meta/postgres/migrate_restore.go), the fix-up `storage-copies`.

### Q-BAK-83 · A deep verification without the key ring reads an encrypted pool object's record from its head

Status: **Decided by the builder** (package 4 of the encryption) — selected from the options below; the owner reviews it.

Its entry in the decision log: [ADR-244](../decisions.md#adr-244--encrypted-connections-quaders-own-segment-format-bound-to-the-content-the-wrapped-key-once-at-the-object-a-storage-key-per-connection-under-the-key-ring).

Context: R-BAK-031 had `verify --deep` download a pool object with a record and check its record, its key against the backup's
`storage_keys` and its size, without a key. Each of these is in the `HeadObject` the check sends anyway; without a key the bytes prove nothing.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The record and the size from the `HeadObject`, no download; counted as not authenticated (chosen) | What can be checked without a key, for one request | A keyless deep run does not move the pool's encrypted bytes for nothing | — |
| (b) Download and discard the body | As written | — | Bytes moved for no check |

**Choice:** (a). **Applied in the spec:** R-BAK-019, R-BAK-031; code: `checkSealed` of [verify.go](../../internal/backup/verify/verify.go).

### Q-BAK-84 · A pool object marked damaged is copied again under the name its new copy gives

Status: **Decided by the development agent under the owner's rule of 2026-12-02** (availability of what was stored; a backup exists to
restore).

Context: H-1440. A pool object is written once per digest, so a damaged one was inherited by every later backup until its key's
connection departed. The backup pod holds no key and cannot open an encrypted copy. With one encrypted connection the only sound copy is
often under the same key, so the new object has the damaged object's name.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The marked entry is pinned and copied again into the object its copy names; an equal name replaces the damaged object (chosen) | One write of the same blob under its own name | The common case (one encrypted connection, or a plain one) is repaired, and older backups that list the object are repaired with it; no new name form | A pool object is written a second time, which R-BAK-002's immutability now names as the one exception |
| (b) A new name per repair (`<hex>.<key>.<n>`) | Pool objects never rewritten | Strict immutability | A third name form for the blob list, the sweep, `verify` and the restore, for a rare event |
| (c) Repair only when the new copy has another name | No rewrite | — | A plain object, or an encrypted connection's only key, is never repaired |

**Choice:** (a). What the rewrite meets on the target:

| Target | The write over the damaged object | Result |
|---|---|---|
| Versioning, with or without Object Lock (S3's Object Lock needs versioning) | Accepted: the new object is the current version | The damaged bytes stay as a noncurrent version, locked until their retention ends, then removed by the bucket's noncurrent-version expiry; storage, not availability |
| A store or a bucket policy that keeps existing keys (an object lock on an unversioned store, a policy that denies `s3:PutObject` over a key, H-46's mitigation) | Refused (`AccessDenied`, `ObjectLocked`, `InvalidObjectState` or `403`: `target.ErrWriteRefused`) | Never a failed run: the next copy is tried; without one, as for no copy (item 8): listed damaged with `verify`'s mark, kept when suspect. The warning names the object, the finding and the store's refusal; the run completes with warnings and the mark stays |

**Applied in the spec:** R-BAK-002, R-BAK-019, R-BAK-032 item 8; code: `repairOne` of
[repair.go](../../internal/backup/create/repair.go), `werr` of [target.go](../../internal/blob/s3/s3target/target.go), `MarkPool` of
[pooldamage.go](../../internal/backup/pooldamage.go), the migration `00183_backup_pool_damage`.

### Q-BAK-85 · A scheduled keyless verification of the newest backup, recorded where the backup's login cannot write

Status: **Decided by the development agent** under the owner's rules "neither add nor remove knobs unasked" (2026-12-03) and "no
invented options" (2026-11-29), after his go for the eight global features of 2026-12-06 ("Ja bitte plane jetzt die umsetzung der 8
Punkte"), of which #79 is "a scheduled keyless `quader backup verify --latest` that does not trust the run table". It supersedes
Q-BAK-29 and Q-BAK-42 for `verify`, and closes the record half of H-555.

Context: the summary, the overdue mark and the alerts of R-BAK-014 read rows the backup's own login writes, so that login could record a
success for a backup it never wrote (H-555); and until now a verification recorded its result in the same table, with the same login.
A scheduled verification is worth something only if its result lands where that login cannot write.

| Option (which login writes the record) | What it means | For | Against |
|---|---|---|---|
| (a) The verify CronJob holds the replicas' runtime login and writes a new table `backup_verification`, which the backup login may only read (chosen) | `secrets.database` in the verify pod; the default privileges give the runtime role the new table, the backup role's grant on all tables gives it `SELECT` only | No new login, no new setting; the backup login cannot write the record | One more pod holds the runtime login: no port, ingress denied, short-lived, no key ring, so a compromised verify pod is as bad as a compromised replica, not worse; independence holds only where `database.backup_role` is set |
| (b) A dedicated verify login `database.verify_role` with its own Secret | Granted `SELECT` on the backup tables and `INSERT`, `DELETE` on `backup_verification` | Least privilege for the verify pod | Two new settings and a third login for the database administrator; against H-555 it buys nothing more than (a) |
| (c) The worker replicas verify as a task, like `backup-check` | No second CronJob | Fewer objects | The internet-facing replicas would need read access to every backup, which R-BAK-015's split forbids; every table file hashed inside a worker |

**Choice:** (a). The rest of the shape, each by the rule named:

- **A second CronJob `<fullname>-backup-verify`**, rendered with `backup.enabled`, on its own schedule (`backup.verify.schedule`, default
  `0 7 * * *`, five hours after the backup's default), with its own ServiceAccount, so a workload identity maps it to a role that reads
  the target only; with static keys `secrets.backupTargetReader` (empty: `secrets.backupTarget`), which the restore Job takes too
  (R-BAK-015's target reader in every place that only reads). On by default with the backup (simple by default, enterprise defaults
  generous). Named by its purpose: it runs Quader's own binary (CLAUDE.md's naming rule is for third-party tools).
- **Shallow `--latest` only.** The owner's sentence names `verify --latest`; a deep or sampled schedule would be a new knob. `--deep`
  stays a manual run.
- **Keyless.** The manifest's sums are over the stored bytes, the pool check is `HeadObject` and size, so a verification without
  `--identity-file` checks a backup encrypted client-side by its stored bytes; an identity that is given must open it (a wrong one stays
  exit `6`). `--deep` without the identity checks an encrypted connection's copy of such a backup by its record and counts it
  `notAuthenticated`, as without `--key-ring`. The verify pod holds no age identity, no key ring, no Valkey Secret and no object-store
  connection Secret.
- **The selection reads the target, never the run table:** the newest complete backup of the target's listing. An empty target is a
  finding (`missing`, object `<prefix>/backups/`, "the target holds no complete backup"), exit `5`, the worst answer a verification can
  give, so it reaches `QuaderBackupVerifyFindings`.
- **A backup deleted during the run** (retention of a create that finished meanwhile): before the findings are reported, the manifest of
  every backup with a finding is looked for again; a gone one has no findings, only an entry in `superseded`, and its pool objects are
  not marked.
- **Insert-only, one row at the end**, no running state, no lease, no heartbeat: a killed verification records nothing, and
  `QuaderBackupVerifyStale` reports the gap. The stall rule of R-BAK-013 is kept in process: no progress for `backup.stall_timeout` ends
  the verification `failed` with `stalled`, exit `75`. Both times of the row are the database's. After its insert the verification
  deletes the rows older than `backup.run_history` (the key `backup_run` uses). Export class transient.
- **Recording by trigger.** `--trigger schedule` (the CronJob, and a Job made from it) fails when the record cannot be written: a
  database that does not answer is exit `75` (the Job retries), a login that may not insert (`42501`) is exit `2` with the code
  `record_refused` naming H-555 (the Job fails). `--trigger manual` (the default) logs it and ends by its findings.
- **Bounded record.** At most the first 1,000 findings are stored, `findingsTruncated` and `findings_count` say the rest; the command
  prints all.
- **The verification leaves `backup_run`**: the operation `verify` is gone from its check and its rows are deleted (no backward
  compatibility before the first stable release). `GET /api/v1/system/backups/verifications` lists the record, the summary gains
  `verification`; the operation filter of the runs loses `verify`.
- **Replicas export, no pod listens.** `quader_backup_last_verify_*` read the newest verification that ended `completed` or `failed`
  (an interrupted one says nothing about the target), its `findings_count` (all of them); `quader_backup_verified_snapshot_timestamp_seconds`
  the snapshot of the newest backup it found (no series while none); `quader_backup_verify_expected_interval_seconds` the new key
  `backup.verify_expected_interval` (24h), read by the replicas as `backup.expected_interval` is, because the chart cannot read an
  interval from a cron string. Two alerts, separate from `QuaderBackupStale`: `QuaderBackupVerifyStale` (no verification within 1.5
  verify intervals, or none in a whole interval) and `QuaderBackupTargetBehind` (the newest backup in the target was older than 1.5
  backup intervals at the newest verification's end: the run table may record a success the target does not hold). The verify pod opens
  no listener (TLS everywhere: nothing to serve), and neither does the backup pod any more: its plain-HTTP metrics listener for "clusters
  that scrape Jobs" could never be scraped, since the chart's NetworkPolicy admits nothing to a Job; the two counters it served
  (`quader_backup_copied_*_total`) are gone, the run's `blobsCopied` and `bytesCopied` are the record.
- **No audit event** for a verification (not asked; the table is the record), **no manual-verify panel** (not asked; the manual names
  `kubectl create job --from=cronjob/<fullname>-backup-verify`).

**Rationale:** (a) closes exactly the gap H-555 names, the backup login can no longer write the record the summary, the gauges and the
alerts read about the target, with no new login and no new setting. (b) protects against a compromised verify pod, which holds nothing a
replica does not already hold. (c) gives the internet-facing replicas read access to every backup, which the backup design was built to
prevent. The development agent would revisit (b) if the verify pod ever holds something a replica does not.

**Applied in the spec:** R-BAK-009, R-BAK-010, R-BAK-013, R-BAK-014, R-BAK-015, R-BAK-019, R-BAK-027, Deferred, H-555; R-API-050;
R-HA-031, R-HA-045, R-HA-060. Code: [verify.go](../../internal/backup/verify/verify.go),
[verification.go](../../internal/backup/verification.go), [backup_verify.go](../../cmd/quader/backup_verify.go),
[collector.go](../../internal/backup/gauges/collector.go), [backups_api.go](../../internal/api/v1/backups_api.go), the migration
`00208_backup_verification`, the chart's [backup.yaml](../../deploy/helm/quader/templates/backup.yaml).

### Q-BAK-120 · A reused location is accepted on evidence that it is this installation's

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: with `--existing-blobs reuse` check 5 accepts a prefix that holds objects (R-BAK-025). The flag says the old installation is
stopped; it says nothing about whose objects lie at each configured connection.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Evidence per connection: the marker names the backup's installation and this connection, every key lies in a family of R-STOR-059, and the fixed properties agree with the backup's storage keys (chosen) | Three reads per connection | Never adopts another installation's objects; an encrypted connection whose objects no restored key opens, or a plain one over encrypted objects, refuses before anything is written | A location whose marker went missing must be restored into an empty prefix |
| (b) Any non-empty prefix | No check | Simple | Adopts whatever lies there, also another installation's blobs, which its collector may delete |
| (c) The marker only | One read | Catches the common mistake | Foreign keys and objects of another form pass |

**Choice:** (a). **Rationale:** Q-STOR-262's rule that the sweep acts only on evidence a listing alone does not give; reliability first.
**Applied in the spec:** R-BAK-020 check 5, R-BAK-025. Code: `checkReusedPrefix` and `checkFixedProperties` in
[reuse.go](../../internal/backup/restore/reuse.go).

### Q-BAK-121 · The restore fills the sink completely and keeps an encrypted object only under the key it records

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Every listed digest gets an object on the first connection without drain, kept or copied from the pool; an encrypted object is kept only under the key the fix-up records (chosen) | Step 3 as without reuse | The fix-up's one-statement copy rows stay true (every live blob present on the sink, R-STOR-005); no copy row names a key its object does not use, so `storage keys destroy` (R-STOR-100) never destroys a key objects still need | A blob that only another connection holds is copied from the pool, usually server-side |
| (b) Copy only what no connection holds | Fewer copies | Saves the copies of a sink that lost objects | The fix-up must ask every connection per blob; a copy row may point at nothing |
| (c) Keep an encrypted object under any key of the sink's id | Fewer writes after a rotation | — | A copy row that names the wrong key lets a destroy lose data |

**Choice:** (a). **Applied in the spec:** R-BAK-021 step 3, R-BAK-025, R-BAK-030. Code: `sealedHas` and `sinkKey` in
[sealed.go](../../internal/backup/restore/sealed.go), the counts in [blobs.go](../../internal/backup/restore/blobs.go).

### Q-BAK-122 · The restore walks every connection with deletions forced off before the workers start

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: `storage_connections` and `blob_copies` are transient, so after the restore only the sink has copy rows. The reconciliation
does not look before it writes: without rows it copies every blob again onto every other connection.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The restore runs the orphan sweep of R-STOR-026 itself on every connection, on its session after the fix-ups, with the deletion pause forced on (chosen) | One listing per connection, one lookup per page | The reconciliation finds no gaps where objects exist; the same adoption rules as the sweep (present and not verified, corrupt for another size, the record's key on an encrypted connection); orphans counted, nothing deleted | The restore takes one listing of every connection longer |
| (b) Leave it to the first orphan sweep after the start | Nothing in the restore | Shorter restore | The reconciliation starts first and copies everything again; at enterprise scale days of copies |

**Choice:** (a). **Applied in the spec:** R-BAK-021 step 7, R-BAK-025. Code: `stepAdopt` in [reuse.go](../../internal/backup/restore/reuse.go),
`RestoreAdopt` in [wire_restore_adopt.go](../../internal/app/wire_restore_adopt.go), `SweepOptions.Observe` in
[sweep.go](../../internal/blob/sweep.go).

### Q-BAK-123 · An object written after the restore's own writing fails the restore

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The walk observes each listed object's time; one in a blob family later than the end of step 3 in this pod (else this pod's start) plus 5 minutes fails the restore with exit `6`, resumable (chosen) | No extra request | Nothing of the restored installation runs on a location another installation still writes; exit `6` fails the Job without burning its retries | An idle installation's deletions are not seen; the claim and the fence of Q-BAK-133 and Q-BAK-134 stop them since 2026-12-14; a replication destination that writes fresh times trips it, rightly |
| (b) Trust the flag | Nothing | — | A still running installation deletes what the restored database references |
| (c) A setting for the margin | A knob | — | No invented options; the margin is clock skew, not a choice |

**Choice:** (a), the margin a constant. **Applied in the spec:** R-BAK-025. Code: `writerCheck` in
[reuse.go](../../internal/backup/restore/reuse.go).

### Q-BAK-130 · The deletion pause is seen by every reader of Settings › Storage and ended there by an instance administrator

Status: **Decided by the development agent** — D-R1 of the restore onto existing blob stores, option (c), taken in the planning round of
2026-12-06 ([the plan's decisions](../projektplan/decisions.md#2026-12-06--the-planning-round-of-the-global-features)): "a restore onto existing blob stores leaves a visible deletion
pause (Settings › Storage, a gauge, an alert after 24 h) that an instance administrator ends with a confirmed "Resume deletions"". The
details below were decided by the development agent when it was built; they stand until the owner objects.

Context: before this, the pause was set and cleared only by `quader admin maintenance` in a pod and shown nowhere (Q-OPS-208). With
R-BAK-025 a pause becomes the normal end of a restore, and while it is set the cleanup rules, the untagged image retention and the remote
cache cleanup that administrators configure in the admin area stop without a visible cause. The same flag is the pause of a post-restore
([ha-and-helm.md](ha-and-helm.md) R-HA-025) and of `pause-deletions`, so everything below holds for every pause.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Read with `settings:read`, resume with the system role `admin` (chosen) | `GET /api/v1/system/maintenance/deletions` for every reader of Settings › Storage; `POST …/deletions/resume` for an instance administrator | The auditor and an administrator with a part of the capabilities see why their cleanup stopped; the act that lets deletions run again stays with the role that owns the installation, as `disable-all` of the cleanup rules does | Two permissions for one resource |
| (b) Both with the system role `admin` | One permission | — | A reader of the page sees cleanup runs stop and the storage grow, and not why |
| (c) Resume with `settings:write` | Wider | Every settings writer can end it | Resuming lets objects be deleted that a still running old installation needs; a capability holder is not the installation's owner |

**Choice:** (a), with these details:

- **The read** answers `paused`, and while it is set `since`, `reason` and, for a pause a restore onto existing blob stores set,
  `restore` (Q-BAK-131). It is read from PostgreSQL (R-API-052); a pause written by hand with a time that is not RFC 3339 is paused without
  `since`.
- **The resume** is `ResumeAs` of [internal/maintenance](../../internal/maintenance/deletions.go), the package of the CLI: it clears the
  pause and what was recorded with it and writes `system.deletions_resumed` (`pausedAt`, `reason`) as the calling administrator with the
  request's source, subject `system/deletions`, in the transaction of the change. A pause that is not set answers `{"resumed": false}`
  with `200` and writes nothing, so two screens may press it. It needs no recent authentication: the confirmation names the one condition
  that matters (the old installation stopped), and the event names who resumed. It is a write like any other in read-only mode and is
  refused there (R-OPS-024). It is refused with `409 predecessor_running` while an installation a restore displaced still signals
  ([Q-BAK-135](#q-bak-135--resume-deletions-is-refused-while-a-displaced-installation-still-signals)); the read lists those signs as
  `predecessors`, and the screen then names the last one and offers no resume.
- **Seen** on Settings › Storage ([api-and-ui.md](api-and-ui.md) R-UI-262), in the dashboard's instance bar (R-UI-266) and on a cleanup
  run it stopped; the gauge `quader_deletions_paused_since_timestamp_seconds` on every `web` and `worker` replica and the alert
  `QuaderDeletionsPaused` after 24 hours ([ha-and-helm.md](ha-and-helm.md) R-HA-045).

**Applied in the spec:** R-BAK-025, [ha-and-helm.md](ha-and-helm.md) R-HA-025 and R-HA-045, Q-HA-271 (revisited),
[operations-and-observability.md](operations-and-observability.md) R-OPS-008 and Q-OPS-208, [api-and-ui.md](api-and-ui.md) R-UI-262 and
R-UI-266. Code: [system_deletions_api.go](../../internal/api/v1/system_deletions_api.go),
[wire_deletions.go](../../internal/app/wire_deletions.go), [gauge.go](../../internal/maintenance/gauge.go),
[deletions-section.ts](../../web/src/app/features/settings/storage/deletions-section.ts).

### Q-BAK-131 · The restore records beside its pause what it left for the orphan sweep

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the confirmation of D-R1 names "the restore's orphan count". The walk counts per connection the objects older than
`storage.orphans.min_age` that the restored database does not reference (Q-BAK-122) and writes them into `system.restored` and the
Job's log; neither is where Settings › Storage reads.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A `system_state` key `deletions_paused_restore` beside the pause, `{backupId, orphans, orphanBytes}` summed over the connections (chosen) | Written in the finishing transaction when the restore set the pause; cleared with it | One read with the pause; no migration (JSON in `system_state`, R-BAK-025's "no migration" stands) | A third key of the pause |
| (b) Read the newest `system.restored` event | No new key | — | The audit trail is not a store of state; its retention and its partitions decide what the page shows |
| (c) Count the orphans live | Always current | — | A listing of every connection per read; the sweep's own counts are what it will delete |

**Choice:** (a). A pause that was set before the restore keeps its own time, reason and record (none). The figure is what the walk saw at
the restore; objects uploaded later by a still running old installation are not in it, and the resume is refused while it runs
(Q-BAK-135). **Applied in the spec:** R-BAK-025,
Q-BAK-130. Code: `setPause` in [reuse.go](../../internal/backup/restore/reuse.go), `SetRestore` in
[deletions.go](../../internal/maintenance/deletions.go), [maintenance.sql](../../internal/meta/postgres/queries/maintenance.sql).

### Q-BAK-132 · One check holds the backup role to its grants at both places

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: `quader backup create` checked its own login's grants at start; R-HA-014 wants the migration to check `database.backup_role`
after granting. A `GRANT` gives only what the granting role owns or holds with grant option and warns for the rest, so a table another
role owns stays unreadable to the backup role while the migration succeeds.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One function, `BackupRoleMissing(schema, role)`, its queries taking the role (empty: the current login); `create` calls it for itself, the migration for the configured role after its grants (chosen) | The list of grants lives once | The two checks cannot drift; the release fails at the upgrade, not the first backup at night | The queries name a role argument |
| (b) The migration counts the warnings of its `GRANT` | — | No second read | A warning is no interface; a grant missing for another reason goes unseen |
| (c) Every replica checks at its start | — | Finds a later `REVOKE` | A backup grant would stop serving; the backup's own start finds that case |

**Choice:** (a). **Applied in the spec:** R-BAK-015, [ha-and-helm.md](ha-and-helm.md) R-HA-014. Code: `BackupRoleMissing` and
`grantBackupRole` in [backup_grants.go](../../internal/meta/postgres/backup_grants.go), `CheckGrants` in
[pgfacts.go](../../internal/backup/pgfacts.go), [backup_snapshot.sql](../../internal/meta/postgres/queries/backup_snapshot.sql);
`TestR_HA_014_TheMigrationRefusesABackupRoleWithoutItsGrants`.

### Q-BAK-136 · A copy restored from a backup keeps the source's Quader tokens

Status: **Decided by the owner on 2026-12-14**: "Option b". Asked in the sweep of 2026-12-14
([H-2883](../security/backup-and-restore.md#h-2883--a-copy-restored-from-a-backup-accepts-the-originals-quader-tokens)).

Context: R-BAK-021. A restore loads the backup's token rows, so the restored installation accepts every personal, service-account, CI
and Bastion token of the source that no revocation before the snapshot or replayed from the journal ended. Registry tokens do not cross
([formats/oci.md](formats/oci.md) Q-OCI-282), and sessions do not come with a backup (R-BAK-004). Binding the Quader tokens to the
incarnation as the registry tokens are would end them after every restore, also of the source in its own place.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) End them always | The restore revokes every token it loads | No copy accepts a token of its source | A disaster-recovery restore re-issues every client's token, CI variables and Bastion Secrets included, before its clients work again |
| (b) Keep them always (chosen by the owner) | As built | A disaster-recovery copy takes over its source's clients without a change on their side | A copy the source's callers reach accepts their tokens, one revoked at the source after the restore included (H-2883) |
| (c) Decide by the base URL | Keep them for a restore in place, end them for a copy under another `server.base_url`, with a flag of the restore for the exception | Both usual cases right without a flag | A rule and a flag to build and test; a disaster-recovery copy under a new name needs the flag |

**Choice:** (b). The restore is unchanged; where the source's callers reach a copy, its operator revokes the tokens there (the manual's
[After the restore](../manual/operate/backup-and-restore.md#after-the-restore)). **Applied in the spec:** R-BAK-021;
[H-2883](../security/backup-and-restore.md#h-2883--a-copy-restored-from-a-backup-accepts-the-originals-quader-tokens) is the accepted
rest of the choice.

### Q-BAK-133 · A restore writes its incarnation into every connection's marker before step 3

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the restored installation keeps the installation id (R-BAK-022), and the marker `<prefix>/_connection` named only the
installation and the connection, so the old installation's start check accepted a location a restore had taken over (H-2750).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The marker names the incarnation; the restore draws it at step 2, records it with `restore_in_progress` and writes it into every existing marker before step 3; a marker of another incarnation refuses the start check (chosen) | One read and one write per connection and restore | The old installation cannot start again, by hand or by GitOps; the restore claims before it reads or writes an object, so the fence of Q-BAK-134 acts before step 3 | `quader admin post-restore` must claim too, or the restarted replicas of a platform restore would refuse their own locations |
| (b) Claim in the finishing transaction | — | Nothing written before the restore is sure to finish | The old installation deletes during steps 3 to 9 unnoticed |
| (c) A new installation id per restore | — | No new field | Breaks the target's lineage (R-BAK-002) and every marker check that names the installation |

**Choice:** (a), with these details:

- **What is written.** The claim keeps the marker's `createdAt` and adds `incarnation` and `claimedAt`. An absent marker stays absent (the
  first start writes one with the new incarnation); one that names the incarnation already is left, so a resumed restore claims nothing
  twice. A marker of another installation or connection was refused by check 5 already.
- **The wait.** After claiming a reused location (`backup.LocationReused`) the restore waits `blob.MarkerWatchInterval` plus 30 s
  (`DefaultClaimSettle`, 90 s), so that a predecessor that still runs has read the claim before step 3 counts on an object.
- **No incarnation.** A marker that names none, which no start check of this release and no restore wrote, refuses none. A
  `restore_in_progress` without an incarnation fails the restore with exit `6`.
- **The way back.** The start check's refusal names both incarnations and says that only if the restore was abandoned, deleting the
  marker lets the old installation start again; its next start writes a marker of its own incarnation.

**Applied in the spec:** R-BAK-025, [storage.md](storage.md) R-STOR-051 and R-STOR-059, [ha-and-helm.md](ha-and-helm.md) R-HA-025 step
4. Code: `stepClaim` in [claim.go](../../internal/backup/restore/claim.go), `ClaimMarker` and `Marker.Displaces` in
[startcheck.go](../../internal/blob/startcheck.go), `claimMarkers` in [postrestore.go](../../internal/backup/postrestore/postrestore.go).

### Q-BAK-134 · A replica whose marker names another incarnation deletes nothing and is not ready

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: Q-BAK-133 refuses the old installation's next start. A replica of it that keeps running still collects garbage, sweeps orphans
and runs the cleanup rules, and the cleanup rules delete through the collection.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Each replica reads its markers once a minute in the background; once one names another installation, connection or incarnation, its guards refuse every delete outside `_probe/` and `objectStoreMarker` fails until it stops (chosen) | One `GetObject` per connection and replica a minute | Every deleter of the blob layer stops at one place, the cleanup rules included, with no read on the request path; the error answers like an open circuit, so every caller keeps its rows and stops | Up to a minute and one request in flight; the restore's wait of Q-BAK-133 covers it |
| (b) Each deleter reads the marker before each batch | No interval | Fresh | A read per batch on every worker, in many places |
| (c) Stop the process | — | Nothing runs | A crash loop, and nothing to show the operator why |

**Choice:** (a). The fence stays for the life of the process, also when the marker changes back. A replica that could not read its
incarnation at start asks the database each round until it can. The orphan sweep also compares the incarnation when it reads the
marker before a walk (Q-STOR-262). Extended to every write on 2026-12-15 (Q-BAK-137).

**Cost, measured** on the integration stack's object store, 2026-12-14: one marker read takes 2.0 ms (median of 200,
5.3 ms at the 99th percentile), a few hundred bytes. With 2 connections and 10 replicas that is 20 reads a minute, about 864,000 a
month (derived).

**Applied in the spec:** R-BAK-025, [operations-and-observability.md](operations-and-observability.md) R-OPS-001 (`objectStoreMarker`).
Code: `MarkerWatch`, `Fence` and `WithGuardFence` in [fence.go](../../internal/blob/fence.go) and [guard.go](../../internal/blob/guard.go),
`foreignMarker` in [sweep.go](../../internal/blob/sweep.go), `wireBlob` in [wire_blob.go](../../internal/app/wire_blob.go).

### Q-BAK-135 · Resume deletions is refused while a displaced installation still signals

Status: **Decided by the development agent** — the rule from the sweep's plan of 2026-12-14 ("refused while the predecessor's heartbeat
is fresh"); the details below were decided when it was built and stand until the owner objects.

Context: once deletions resume, the orphan sweep deletes what a still running old installation uploaded after the restore.
Nothing it wrote shows that it still runs: the writer check of Q-BAK-123 lists every object once, during the restore.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A displaced replica (Q-BAK-134) writes `<prefix>/_probe/predecessor-<incarnation>` on every connection each minute; a resume lists `_probe/predecessor-` per connection and is refused while one younger than 10 minutes names another incarnation (chosen) | One `PutObject` per connection and displaced replica a minute; one `ListObjectsV2` per connection and resume | No write at all in an installation that was never displaced; the sign is what the fence already knows; `_probe/` is in the layout, and the orphan sweep removes an old one | A predecessor whose replicas cannot write cannot be seen, and cannot upload either |
| (b) Every installation writes a heartbeat beside its marker | One write a minute everywhere | Also an installation of an older release would be seen, were it to write | A write every installation pays for one rare case |
| (c) List the blob families for objects newer than the restore | No new object | — | A listing of every object per click |

**Choice:** (a). Ten minutes are five intervals beyond R-BAK-025's clock skew of 5 minutes. A connection that cannot be listed refuses the
resume, which must not pass for want of an answer (`503` `unavailable`, the command's exit `75`); the read of the pause shows no signs
then. The refusal names the connection and the time of the last sign and says to stop the old installation and what brings it back
(`409` `predecessor_running`, the command's exit `6`).

**Applied in the spec:** R-BAK-025, Q-BAK-130, [api-and-ui.md](api-and-ui.md) R-UI-262, [storage.md](storage.md) R-STOR-059. Code:
`Predecessors` in [fence.go](../../internal/blob/fence.go), `ResumeAs` and `PredecessorError` in
[deletions.go](../../internal/maintenance/deletions.go), [system_deletions_api.go](../../internal/api/v1/system_deletions_api.go),
[deletions-section.ts](../../web/src/app/features/settings/storage/deletions-section.ts).

### Q-BAK-137 · A displaced replica writes nothing: its uploads and its journal objects are refused

Status: **Decided by the development agent** on 2026-12-15 (package SW-24) — selected from the options below; it stands until the owner
objects. Closes H-3671.

Context: the fence of Q-BAK-134 stopped deletes only. A displaced replica's uploads landed in the restored installation's locations as
orphans, which its orphan sweep removes once deletions resume (Q-BAK-135), and its journal shipper wrote the old database's entries below
`_journal/`, which a later restore of the restored installation would replay there (H-3671).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The guard refuses every write outside `_probe/` as it refuses a delete: a put, a multipart upload's start, part, completion and abort, a copy; the journal shipper, which writes through the guard (R-STOR-059), fails the target as for a connection that is down and keeps the row (chosen) | One check in memory per write, at the place every writer passes | A displaced replica fails each write at once, so its clients and its operator see it; no orphan and no sweep; the old database keeps every row; the readiness probe and the sign of life under `_probe/` still pass | Its clients' writes fail until it stops; the shipping job fails each `ship_interval` while the old database still records revocations |
| (b) Fence the shipper only; it drops a row the fence refuses | The old outbox empties | Uploads keep working | The old database changes because another one was restored, and a row is lost should the restore be abandoned and the marker deleted (Q-BAK-133's way back); the uploads still become orphans |
| (c) Let it write; the sweep removes the orphans after the resume, the shipper asks the fence before each run | — | — | Bytes and requests nobody keeps, a client that believes it stored something, and a second check beside the guard's |

**Choice:** (a). The refusal answers like an open circuit (`ErrDisplaced` is `ErrCircuitOpen`): an upload falls over to the next
connection, which refuses as well, and answers `503` with nothing stored; the circuit stays closed and no request leaves. A journal row
stays as long as the database that recorded it runs displaced; if the restore is abandoned and the old installation starts again, its
next run ships it.

**Applied in the spec:** R-BAK-025, [operations-and-observability.md](operations-and-observability.md) R-OPS-001 (`objectStoreMarker`),
[ha-and-helm.md](ha-and-helm.md) R-HA-054. Code: `refuse` in [fence.go](../../internal/blob/fence.go), the writes of
[guard.go](../../internal/blob/guard.go); tests `TestR_BAK_025_ADisplacedReplicaWritesAndDeletesNothing`,
`TestR_BAK_025_ADisplacedReplicaShipsNoJournalEntry`.

### Q-BAK-138 · The replay applies an entry cut into parts once it holds every part

Status: **Decided by the development agent** on 2026-12-15 (package LO-40) — selected from the options below; it stands until the owner
objects. **Built**: `journal.Part`, `Handler.PartOf` and `Object.Parts` of [internal/journal](../../internal/journal/object.go), the
groups of [parts.go](../../internal/journal/replay/parts.go); unit `TestR_STOR_022_AVersionCutIntoPartsIsReplayedWhole`.

Context: the replay applies each entry in a transaction of its own (R-HA-054). An act whose entry passes the audit writer's 1 MiB is cut
into several entries ([storage.md](storage.md#q-stor-805--a-version-too-large-for-one-entry-is-journaled-in-parts-that-the-replay-withholds-together)
Q-STOR-805), and a handler that sees one of them acts on part of the act.

| Option | For | Against |
|---|---|---|
| (a) A handler says which part of which group an entry is (`PartOf`, which verifies the part); the replayer holds the parts until it holds every place and applies the group once, in one transaction, the parts in `Object.Parts`, with a line per part; a group the journal does not hold whole is reported `skipped`, each part, and changes nothing (chosen) | The handler acts on the whole act; the domain decides what a part is and how it is verified; entries of other domains are untouched | Parts wait for the last one: the entries of the same transaction between them are applied first |
| (b) Each handler keeps the parts it has seen between calls | No change to the replayer | State across transactions in every domain that cuts; a lost part leaves earlier parts applied |

**Choice:** (a). The parts of one act are written in one transaction, so their entries share a time and lie together in the replay's
order. A resumed replay applies the same group again and the handler answers `already in effect`.

### Q-BAK-139 · A displaced replica's shipper stops for good with one ERROR line

Status: **Decided by the development agent** on 2026-12-15 (package LO-41) — selected from the options below; it stands until the owner
objects. **Built**: `Stopped` and `displace` of [ship.go](../../internal/journal/ship/ship.go), `shipperStopped` of
[wire_journal.go](../../internal/app/wire_journal.go); unit `TestR_BAK_025_ADisplacedShipperLogsOnceAndStopsRetrying`.

Context: Q-BAK-137 lets the guard refuse a displaced replica's journal objects with `ErrDisplaced`, which is also `ErrCircuitOpen`. The
shipper took it for a connection that is down: a warning per row, a failed job each `ship_interval` (5 s by default), and the outbox
read again, for as long as the replica ran.

| Option | For | Against |
|---|---|---|
| (a) The shipper tells `ErrDisplaced` from an outage: the first refusal ends the run without an error and stops the shipper for the process's life, with one `ERROR` line; a later run returns at once, and the trigger neither reads the outbox nor enqueues (chosen) | One line where an operator looks; no job fails, nothing is read or written for an installation that is no longer the one | A restore abandoned while the replica runs leaves its rows unshipped until it restarts |
| (b) The shipper asks the fence before each run | The same stop | A second check beside the guard's, which Q-BAK-137 declined |
| (c) As before | Nothing changes | A failed job and a warning per row every 5 s until the replica is stopped |

**Choice:** (a). Displacement is the replica's and lasts until it stops (Q-BAK-134); a start that is not displaced ships the rows, so
none is lost. The rows shipped in the run before the refusal stay shipped.

### Q-BAK-140 · The signing key is a file of the backup pod, the public keys are every reader's configuration

Status: **Given to the development agent with the work on finding SR-002** on 2026-12-23, recorded with what was declined; it stands until the
owner objects.

Context: H-46. Something the writer of the target does not hold must tell a genuine backup from a forged one.

| Option | For | Against |
|---|---|---|
| (a) An asymmetric key: the private half a file in the backup pod only, the public halves configuration of whatever reads a backup (chosen) | R-BAK-027's custody turned round, one mount and one value; a reader, a replica and the target can check and cannot sign; a new cluster needs only the public half | One more Secret |
| (b) A key sealed under the key ring, in the database | No Secret to make | The backup pod holds no key ring (R-BAK-012), every replica does: each of them could forge a backup |
| (c) A MAC with the key ring | No new key at all | As (b), and whoever checks can forge |
| (d) Object Lock alone | Nothing to build | Not every store has it; it keeps old backups, not new forgeries out |

**Choice:** (a).

### Q-BAK-141 · Ed25519 and ML-DSA-65 together, over the manifest's bytes as stored

Status: **Given to the development agent with the work on finding SR-002** on 2026-12-23, recorded with what was declined; it stands until the
owner objects.

| Option | For | Against |
|---|---|---|
| (a) Both schemes over the same bytes, both required (chosen) | A backup is kept for years: ML-DSA-65 covers a quantum computer, Ed25519 a flaw in the young scheme's implementation; both in Go's standard library | 3.3 KiB more per backup |
| (b) Ed25519 alone | Small, a key fits on a line | No answer to a quantum computer |
| (c) ML-DSA-65 alone | One signature | The implementation is new |

**Choice:** (a), over a fixed context string and `manifest.json` byte for byte. The manifest already names the SHA-256 of every table file
and of the blob list, so one signature covers the backup, and no canonical form of the JSON is needed. The signature names its key by an
identifier derived from both public keys, so that readers can hold several while a key is replaced.

### Q-BAK-142 · The signature is an object beside the manifest, written right before it

Status: **Decided by the development agent** on 2026-12-23 (finding SR-002) — selected from the options below; it stands until the owner
objects.

| Option | For | Against |
|---|---|---|
| (a) `manifest.sig`, written before `manifest.json`; readers fetch it first (chosen) | The manifest stays the last object and the commit point (R-BAK-002); its bytes are signed as they are; `jq` and other tools read it as before | A second small request per backup read |
| (b) A field of the manifest | One object | The signed bytes are the manifest without the field: a canonical form that writer and reader must agree on, the classic source of forgeries |
| (c) An envelope around the manifest | One object, no canonical form | The manifest is no longer plain JSON |
| (d) Object metadata | One object | S3 bounds user metadata at 2 KB, an ML-DSA-65 signature has 3.3; a copy to another target may lose it |

**Choice:** (a). A manifest that is there has its signature unless somebody took it away: the signature is written before it and deleted
after it.

### Q-BAK-143 · A trusted key is the whole public key in the configuration, a key file the two seeds in one line

Status: **Decided by the development agent** on 2026-12-23 (finding SR-002) — selected from the options below; it stands until the owner
objects.

| Option (what `trusted_keys` holds) | For | Against |
|---|---|---|
| (a) The public key itself, one line of 2676 characters (chosen) | One value and nothing to fetch; the configuration file is what every reader has | A long line |
| (b) Its fingerprint, the public key beside the backup | A short value | The key would come from the target, or from one more file every reader mounts |
| (c) A file of public keys | Short configuration | A ConfigMap in five pods for something that is no secret |

**Choice:** (a). Prefixes name what a line is, so a private key pasted among the public ones is refused, and never shown. The key file is the
two seeds in one line, or 64 random bytes without any form, which a secret generator of the cluster can write. Quader checks a key file as
it checks its other key files: bounded, by its form, an error that names the file and not the content; none of them is refused for its
mode, because a Secret volume with an `fsGroup` is group-readable by design.

### Q-BAK-144 · A signing key the installation does not trust is refused, a trusted key without a signing key is allowed

Status: **Decided by the development agent** on 2026-12-23 (finding SR-002) — selected from the options below; it stands until the owner
objects.

| Combination | `create` | Why |
|---|---|---|
| Signing key, its public half trusted | Signs | The working state |
| Signing key, public half not trusted | Exit `2` before anything is written, with the line to add | The installation's own retention and verification would refuse every backup it writes |
| No signing key, no trusted key | Unsigned, a warning | The state without the feature |
| No signing key, a trusted key | Unsigned, a warning that says retention and verification refuse the backup, too; `completed_with_warnings` | A restored installation that has no key of its own yet; no backup at all would be worse |

Declined: to refuse the last row as well. A backup that needs `--accept-unauthenticated` is still a backup, and the run says it every time.

### Q-BAK-145 · A refused backup counts for nothing, is deleted by nobody but the operator, and stops the pool sweep

Status: **Decided by the development agent** on 2026-12-23 (finding SR-002) — selected from the options below; it stands until the owner
objects.

| Option (what retention does with a refused backup) | For | Against |
|---|---|---|
| (a) It fills no place, stays, is named in one warning, and the pool is not swept (chosen) | A forgery pushes no genuine backup out; a genuine backup whose signature was spoiled keeps its blobs | The pool grows until somebody looks |
| (b) Retention deletes it | Nothing to do by hand | Whoever spoils a signature makes Quader delete the genuine backup; the evidence goes, too |
| (c) It is ignored and the pool swept | No growth | The sweep deletes the blobs of the genuine backup whose signature was spoiled |

**Choice:** (a). `list` always shows it, `verify --latest` reports every refused backup newer than the newest genuine one, and `delete <id>`
removes it. An installation that starts to sign meets its older backups this way: they stay until it deletes them.

### Q-BAK-146 · A restore without a trusted key refuses; one flag accepts one backup for one run

Status: **Given to the development agent with the work on finding SR-002** on 2026-12-23, recorded with what was declined; it stands until the
owner objects.

| Option | For | Against |
|---|---|---|
| (a) `--accept-unauthenticated` per run, printed and in `system.restored` (chosen) | Fails closed; the exception is a decision somebody made and the audit trail shows | A backup made without a key needs the flag |
| (b) A configuration key | Nothing to type | It stays on |
| (c) A warning alone | No refusal in an emergency | Nobody reads it in an emergency |

**Choice:** (a). The chart cannot pass a flag for one run only, so its value repeats the backup's ID: left over from an earlier restore it
fails the rendering. The chart refuses a restore with neither a trusted key nor the acceptance as well, because the template of a Job that
failed cannot be changed.

### Q-BAK-147 · `keygen` writes the key to a file and prints only the public half

Status: **Decided by the development agent** on 2026-12-23 (finding SR-002) — selected from the options below; it stands until the owner
objects.

| Option | For | Against |
|---|---|---|
| (a) The key into a file of mode 0600 that must not exist, the public key on standard output (chosen) | The secret reaches no terminal and no shell history; `$(…)` takes the public key; no key that signed backups is written over | Two commands to a Secret |
| (b) The key on standard output | One pipe into `kubectl` | A secret in a scrollback or a CI log |
| (c) A Secret written by the command | One command | Quader has no access to the Kubernetes API (R-HA-033) |

**Choice:** (a), with `--public <file>` and `--public -`: the second gives the public half of a key that a generator put into a Secret,
through a pipe.

### Q-BAK-148 · A blob list is held to its manifest at every read

Status: **Decided by the development agent** on 2026-12-23 (finding SR-002) — selected from the options below; it stands until the owner
objects.

Context: the sweep checked a blob list's SHA-256 and then read it a second time to merge it, and the restore reads it three times and
checked one of them. Between two reads the target's writer can exchange the object, and a signature over a manifest helps only as far as
the files are compared with it.

| Option | For | Against |
|---|---|---|
| (a) The restore hashes every read; the sweep opens the checked object again only under the entity tag it had (chosen) | No list used that the manifest does not name; no extra request | A store that answers no entity tags compares two empty ones; every S3 store answers them |
| (b) Keep the list | One read | Millions of lines in memory or on a scratch volume |

**Choice:** (a).

### Q-BAK-190 · A table file is read up to the sizes its manifest names

Status: **Decided by the development agent** on 2026-12-24 (finding SR-159) — selected from the options below; it stands until the owner
objects.

Context: a table file was decompressed to its end before its SHA-256 was compared. Whoever writes to the target could put a file of the same
stored size there that decompresses to far more, also below a valid signature, and fill the database's disk or the Job's memory.

| Option | For | Against |
|---|---|---|
| (a) One reader for every table file, which counts against the manifest's sizes and bounds the decoder's window at 64 MiB (chosen) | The manifest holds the exact size and is signed; an inflated file ends at the first byte too many | For an unsigned backup the size is the forger's (H-46) |
| (b) The decoder's window and memory bound alone | Two lines | The database's disk can still be filled |
| (c) Hash each file before it is loaded | No foreign byte is decompressed | Every restore transfers its large tables twice |

**Choice:** (a), `backup.OpenTableFile` ([tablefile.go](../../internal/backup/tablefile.go)). A backup's own files declare windows of 4 to
8 MiB, so 64 MiB refuses none.

### Q-BAK-191 · An object with another reported checksum is not taken for a blob already copied

Status: **Decided by the development agent** on 2026-12-24 (finding SR-165) — selected from the options below; it stands until the owner
objects.

| Option (what the existence check takes for the blob) | For | Against |
|---|---|---|
| (a) An object of its size whose store reports no SHA-256 or the blob's (chosen) | The rule the run holds a copy of its own to; an interrupted large backup keeps its progress on every store | An object without a reported checksum is taken by its size (H-558) |
| (b) Only one with the blob's reported SHA-256 | Closes the case where the store reports one | Large blobs carry a composite checksum, and some stores report none: an interrupted first backup starts them again |
| (c) Check only after an unfinished run of this installation's run table | A foreign directory turns nothing on | The table is empty after a restore (R-BAK-006), and `always` stays open |

**Choice:** (a).

### Q-BAK-192 · A backup is encrypted to post-quantum age keys and to no others

Status: **Decided by the development agent** on 2026-12-24 (finding SR-161) — selected from the options below; it stands until the owner
objects.

Context: a backup is kept for years in a store others may copy, so whoever breaks X25519 later reads what was copied today. age has a type
of key against that since release 1.3, and the backup's signature is post-quantum already (Q-BAK-141).

| Option | For | Against |
|---|---|---|
| (a) The hybrid type alone, ML-KEM-768 with X25519 (chosen) | One type and nothing to explain; the policy "post-quantum where it exists" holds by construction | The key is made with age 1.3 or newer, which some distributions do not package yet; a public key has 1,959 characters |
| (b) Both types, the hybrid recommended | Works with every release of age | An administrator picks the weaker type without being told; a second type in tests and pages, which only an existing key would need |
| (c) A documented gap | No work | The linked library has the type, so nothing forces the exception |

**Choice:** (a). A message names a key by its ends, since a whole one hides the sentence around it. **Applied in the spec:** R-BAK-027.

### Q-BAK-900 · A foreign name is quoted where it is printed, and a manifest names only the files a backup writes

Status: **Decided by the development agent** on 2026-12-25 (package SRL-TERMINAL-1, finding SR-244) — selected from the options below; it
stands until the owner objects.

Context: `backup verify`, `backup list`, the restore's checks, `admin storage offline` and the import's report print names that come from a
bucket, a manifest or a source registry. A line feed in one would forge a line of the output, for example a finding that is none. A
manifest's file names are also joined into the keys `verify` and `restore` read, and any text was taken for one.

| Option | For | Against |
|---|---|---|
| (a) One function at the print, and the written names alone in a manifest (chosen) | An ordinary name looks as before; a hostile one stays on its line and can still be read; no reader joins a foreign path into a key | A new command has to call the function ([command-line.md](../developer/command-line.md) says so) |
| (b) The writer of [Q-ARCH-2670](architecture.md#q-arch-2670--one-writer-keeps-terminal-controls-out-of-what-the-administration-and-backup-commands-print) alone | Nothing to remember | It cannot tell a line feed in a name from the end of a line |
| (c) A pattern for a manifest's file names instead of equality | Allows other names later | Nothing writes another name, and a pattern still takes another table's file |

**Choice:** (a). The function returns a text as it is when it is valid UTF-8 and every character is printable, and as a quoted string
otherwise; `--json` does not use it. **Applied in the spec:** R-BAK-003. Built: [internal/termtext](../../internal/termtext/termtext.go),
`Manifest.Validate`. Tests: `TestR_BAK_019_AForeignNameForgesNoLineOfTheOutput`,
`TestR_IMP_006_TheReportShowsAForeignVersionOnItsOwnLine`, `TestR_BAK_003_AManifestNamesOnlyTheFilesABackupWrites`.

### Q-BAK-1970 · With `--json`, standard output is the document and nothing else

Status: **Decided by the development agent** on 2026-12-25 (package SRF-BAK-2) — selected from the options below; it stands until the owner
objects.

Context: `quader backup restore --json` wrote its warnings, the replay's lines and the next steps to standard output, before the report. No
JSON reader took the result, and the other commands with `--json` print the document alone.

| Option | For | Against |
|---|---|---|
| (a) The document on standard output, the text on standard error (chosen) | `restore --json` can be piped; a person still sees every warning, and the Job's log holds both | The text stands among the log records on standard error |
| (b) The text only as fields of the report | One place | A warning would come after the restore instead of before it, and none at all when the restore fails |
| (c) No text with `--json` | Nothing to sort | Hides that revocations are not in effect |

**Choice:** (a). **Applied in the spec:** R-BAK-021. Built: `backupEnv.plain` of [backup.go](../../cmd/quader/backup.go). Test: the
command's own run in `TestR_BAK_020_CommandExitCodes`.

### Q-BAK-1971 · An unauthenticated restore names the stores it reads the journal from

Status: **Decided by the development agent** on 2026-12-25 (package SRF-BAK-2, finding SR-158) — selected from the options below; it stands
until the owner objects.

Context: the restore reads the revocation journal where the manifest says the source kept it, with its blob-store credential or the one of
`--journal-credentials-file`. In a backup no trusted key signed, whoever wrote the manifest chose that endpoint and gets a signed request,
with the access key's ID and not its secret. Entries are authenticated by the key ring, so such a store can hide a revocation and invent
none.

| Option | For | Against |
|---|---|---|
| (a) Name each store in the warning before it is asked, and in the report (chosen) | The operator sees a foreign host; a real recovery goes on | It is seen, not prevented |
| (b) Refuse an endpoint the configuration does not name | No request to a foreign host | Stops a real recovery: the same credential reaches the endpoint of another region, and the source's connection may be gone |

**Choice:** (a). `--accept-unauthenticated` already hands the forger the users and tokens. The names are the manifest's, so the warning
quotes them (Q-BAK-900). **Applied in the spec:** R-BAK-035.

### Q-BAK-8520 · The dev object store has one login per role

Status: **Decided by the development agent** on 2026-12-27 (package GAP-38) — selected from the options below; it stands until the owner
objects.

Context: the drills ran with one S3 login that could do everything, so they could not show that a backup or a restore completes with the
narrow credentials of R-BAK-015, nor that the WAL archive has its own (R-HA-023).

| Option | For | Against |
|---|---|---|
| (a) Four logins: blob store, backup, restore, archive | Fewest Secrets | The backup's source reader and the target's writer stay one login, and so do the target's reader and the journal's |
| (b) One login per principal of R-BAK-015, and one each for the archive, the restored installation, the Bastion and the Jobs that make and empty buckets (chosen) | The drills run with the split the chart offers, field by field; a restored replica cannot reach the source's bucket | Nine generated Secrets in the dev namespace |
| (c) One login and a bucket policy per role | The form a cloud store uses | A policy tells logins apart, so it needs the same logins, and it is a second place to read |

**Choice:** (b). SeaweedFS binds an action to a bucket or to keys in it, in the identity file the pod's init container writes. A write
action on the whole bucket would also change its versioning and lifecycle rules, so each is bound to keys. **Limit:** the store has no
action of its own for deleting an object version, so the dev store does not show that the replicas' credential may not (R-HA-023).

**Built:** `deploy/dev/s3.yaml`, `secrets.yaml`, `values-dev.yaml`, `values-restore.yaml`, `pitr.yaml`, `restore-ns.sh`, `bastion.sh`; the
table of the logins is in [local-profile.md](../developer/local-profile.md#the-logins-of-the-object-store). Tests:
`TestR_BAK_015_EachRoleOfTheDevStoreHasALoginForItsOwnBucket`, and the drill, whose blob check also has each login of the restored
namespace refused a write to a bucket that is not its own.

### Q-BAK-17350 · A completed backup is recorded in the revocation journal, and a restore refuses a manifest that differs from its record

Status: **Decided by the development agent** on 2026-12-30 (package SRF-BACKUPWITNESS-1) — selected from the options below; it stands
until the owner objects.

Context: a signature says who made a backup, not that it is the newest one, nor that the installation completed it. The revocation journal
lies in the blob buckets, under other credentials than the target, and check 8 reads it before anything is written.

| Option | For | Against |
|---|---|---|
| (a) A record per completed backup in the journal: ID, snapshot, SHA-256 of the manifest (chosen) | Names each newer backup and tells a changed manifest from the completed one; signed with the key ring, which the backup pod does not hold | Shares the journal's fate: whoever deletes in both buckets removes it |
| (b) Compare the backup's age with the newest entry of the journal | Nothing new is written | Says that time passed, not that a backup is missing |
| (c) Each manifest names the one before | No second place | Shows a gap, not a cut at the end |
| (d) A second signature by the verifying pod | Two keys to steal | The second key vouches for the same bytes |

| A manifest that differs from its record | For | Against |
|---|---|---|
| Refuse, `--accept-unauthenticated` lifts it (chosen) | The installation's own signed record contradicts the backup | Whoever holds the backup's database role can make a genuine backup need the flag |
| Warn | Never stops a recovery | One line among many |

**Choice:** (a), and refuse. A missing record and newer backups warn: a record may be older than the journal keeps, and an older backup may
be chosen on purpose. **Applied in the spec:** R-BAK-014, R-BAK-015, R-BAK-020 check 8, R-BAK-035, R-HA-054, R-BAS-015.

**Built:** migration `00405_backup_completion_record.sql`, [create.go](../../internal/backup/create/create.go),
[witness.go](../../internal/backup/restore/witness.go), `Handler.Record` in [replay.go](../../internal/journal/replay.go). **Tests:** the two
of R-BAK-020, `TestR_BAK_015_TheBackupLoginWritesItsOwnAuditEventsAndNoOthers`, `TestR_BAK_029_RevocationsSurviveTheRestore`,
`TestR_HA_054_ARecordIsPassedOverByTheReplayAndHandedToItsReader`.

## What this does not cover

### H-46 · Backup integrity is not authenticated

Component: the target and `quader backup restore`. Subject: every principal the restored database knows. Without a signature, whoever can
write to the target can replace a manifest, table files and blob lists with a consistent forgery, and a restore of it loads, for example, an
extra `admin` role binding or a token hash whose token the forger knows. The forger also names the store the restore asks for the
revocation journal with its journal credential (Q-BAK-1971).

| Installation | State |
|---|---|
| `backup.signing.key_file` set and its public key in `trusted_keys` | **Closed** on 2026-12-23 for every backup written since (R-BAK-033, R-BAK-034); what the signature does not say is [H-4765](../security/backup-and-restore.md#h-4765--a-restore-does-not-notice-removed-newer-backups-when-the-journal-lost-their-records-too) and [H-4766](../security/backup-and-restore.md#h-4766--a-backup-pod-taken-over-during-its-run-signs-and-records-a-backup-of-its-own-making) |
| No signing key (the default) | **Live**, and real at a restore: it takes the backup only with `--accept-unauthenticated` (R-BAK-035). The sizes its table files are read up to (R-BAK-003) are the forger's, too. Every run warns, and so do the chart's notes |
| Either | A backup written before the key was set stays unsigned until it is deleted |

Mitigation where it is live: make a key (`quader backup keygen`, R-BAK-036). Without one, restrict writers to the backup role (R-BAK-015),
enable Object Lock so that existing backups cannot be replaced, and restore only a backup whose ID and time match the run history of the
source (`GET /api/v1/system/backups`) or the audit log stream.

### H-47 · The backup role can read everything and delete backups

Component: the backup pod and its credentials (R-BAK-015). Subject: all data of the installation.
The backup role reads every table (including sealed secrets, token hashes and personal data) and
every blob, and the target writer may delete objects in the target. A compromised backup image,
pod or credential can therefore exfiltrate the installation's data and destroy its backups. Live in
the MVP in every installation with backups enabled. Mitigation: a dedicated ServiceAccount and
cloud identity, restricted `get` on Secrets in the namespace, the egress NetworkPolicy of
[ha-and-helm.md](ha-and-helm.md) R-HA-042 for the backup pod (database, blob store and target
only) and Object Lock on the target so deletions only add delete markers. The release image is not signed
(owner decision of 2026-10-29), so no signature check stands behind the backup pod's image; the released chart names it by the digest
its release pushed ([R-HA-047](ha-and-helm.md#r-ha-047--images-private-registries-air-gapped-installation-and-attestations)).

### H-48 · Database files are readable to every reader of the target without recipients

Component: table files in the target (R-BAK-026, R-BAK-027). Subject: personal data, audit records, token hashes and the permission
model. Server-side encryption is transparent to any principal with `s3:GetObject` on the target (and `kms:Decrypt` with SSE-KMS).

| Installation | State |
|---|---|
| `backup.encryption.recipients_file` set | Closed for the table files of every backup written since, also against a later break of X25519 (Q-BAK-192): reading them needs the escrowed age identity |
| Not set (the default, by the owner's choice, Q-BAK-6) | Live: whoever reads the target reads the database |
| Either | Backups written before the recipients were set stay readable until retention deletes them; the blob list and the pool's names stay readable (R-BAK-027, [H-1314](../security/stored-content-visibility.md#h-1314--the-backups-pool-names-blobs-by-their-digest)) |

Mitigation where it is live: set recipients, or a target in a separate account or project, readers limited to the backup and restore
identities, and SSE-KMS with a key policy that names only those identities.

### H-558 · A server-side copy into the blob store is checked by size, not by content

Component: `quader backup restore` step 3 (R-BAK-021, Q-STOR-164). Subject: the content of every restored blob. A pool object that was
altered in place keeps its key, and when the blob store copies it server-side the restore confirms only that an object of the listed
size exists at the new key; the SHA-256 of the bytes is compared when the restore streams, not when the store copies. A restore writes one
copy per blob, so ranges and links serve the tampered bytes until a copy of the blob is verified: by the scrub (R-STOR-027), by a whole
download, or by the reconciliation's stream to a second connection, whose copy such reads then take first
([Q-STOR-15180](storage.md#q-stor-15180--a-read-quader-does-not-check-takes-a-verified-copy-first)). `quader backup verify --deep` finds them
in the pool. The signature of the backup
(R-BAK-033) covers a blob's digest and size, not the bytes in the pool. In the same way a create run that checks for objects already
copied (R-BAK-006) takes a plain one by its size where the store reports no SHA-256 for it (Q-BAK-191). Live in the MVP for
every restore that finds the server-side copy available, whenever someone can write to the pool; the clients' own digest checks
(npm integrity, NuGet package hash) catch most of it. Mitigation: Object Lock on the target, and `quader backup verify --deep` before
a restore whose source is not trusted.

### H-556 · Adopting a target and writing its marker are not atomic on a store without conditional writes

Component: the target marker and `--adopt-target` (R-BAK-002). Subject: the lineage of the backups of an installation. The marker is written with a conditional create where the store supports it; adoption rewrites it after a compare in the process, with a plain write, because the target port has no write conditional on the version of the existing object. Two restored installations that adopt the same target at the same moment can both pass the compare, and the later write wins; the first one's next run then exits `4`. On a store that answers a conditional create with `501`, two installations that start on an empty prefix at the same moment can both write a marker. Live in the MVP only for a drill that restores one backup twice and starts both `create` runs together, or for two installations configured with one empty prefix on such a store; the loser is refused by the marker check before it writes its manifest. Mitigation: start adopting runs one after the other, use a prefix per installation, and run the target on a store with conditional writes.


### H-553 · A journal object can be overwritten with the runtime credential

Component: the revocation journal in the blob bucket (R-HA-054, R-BAK-024). Subject: the access removals and version reservations recorded
after the restore point. The runtime S3 credential may write and delete objects below `_journal/`. Since every entry is signed
([Q-HA-588](ha-and-helm.md#q-ha-588--an-object-of-the-revocation-journal-is-the-signed-text-of-its-entry)), its holder can no longer make one that is replayed. They can still destroy one:

| The holder of the runtime S3 credential | With versioning and a credential that lists versions | Otherwise (the default) |
|---|---|---|
| Overwrites an entry | The entry is replayed from the older version; the overwrite is reported as a forgery | The entry is lost and its revocation is not repeated; the overwrite is reported for certain, with the object's key, which holds the day and the audit event's ID |
| Deletes an entry | The entry is replayed from the version below the delete marker | The entry is lost and **nothing reports it** |
| Took over a running pod | They also hold the key ring and can sign an entry; it removes or narrows access, never grants it | The same |

The chart's restore and post-restore Jobs list versions with `restore.journalCredentials` and `postRestore.journalCredentials` set to
`default` or `static`; the default `runtime` does not. A post-restore run that has ended does not replay again for the same point in
time, so set the credential before the first run. Live in every installation whose journal bucket has no versioning. Mitigation: bucket versioning with
noncurrent expiry longer than `backup.recovery_window` on the journal prefix, a bucket policy that denies the runtime credential
`s3:DeleteObject` and `s3:PutObject` over an existing key where the store supports it, and a comparison with the `log: audit` stream after the restore
([H-37](ha-and-helm.md#h-37--a-database-restore-revives-revoked-credentials-and-removed-grants)).

### H-554 · A compromised backup pod can hold garbage collection

Component: `backup_run` and the hold of R-BAK-007. Subject: storage reclamation. The backup role may update its own run row, so a process that keeps heartbeating with progress keeps a valid lease and, with `hold = 'all'`, keeps the collector from moving any blob to `deleting`. Live in the MVP whenever the backup credential is compromised; `QuaderBackupGlobalHoldLong` fires after 30 minutes and `QuaderBackupRunningLong` after half an expected interval. Storage grows until the run is deleted by hand. Mitigation: the alerts, and the stall detection of R-BAK-013, which ends a run that makes no progress but not one that fakes it.

### H-555 · The run history is only as trustworthy as the backup role

Component: `backup_run`, the API of R-API-050 and the alerts of R-BAK-014. Subject: the statement "the last backup succeeded". The summary, the overdue mark and `QuaderBackupStale` are computed from rows that the backup role writes, so a compromised role or a process with write access to the table can record a success for a backup that was never written. The scheduled verification (Q-BAK-85) checks that statement against the target: it selects the newest backup from the target's listing, not from the table, and records what it found in `backup_verification`, which the backup role may read and not write; `QuaderBackupTargetBehind` fires when the target's newest backup is older than the run table's bound, and `QuaderBackupVerifyFindings` when it has findings or the target holds none. What stays open, each live today: (1) **a consistent fake backup**, which passes the verification: [H-46](#h-46--backup-integrity-is-not-authenticated); (2) **installations without `database.backup_role`**: the backup pod holds the runtime login, which writes `backup_verification` too; the summary's `verification.backupLoginSeparate` is false there and the Backups tab says so; (3) **between two verifications** (a day by default) the run table alone speaks. Mitigation: set `database.backup_role` (R-BAK-015), Object Lock on the target, and the alerts above.

### H-568 · The restore across releases and across PostgreSQL major versions is not run by the drill

Component: the end-to-end suite (R-BAK-023 criteria, R-BAK-029 scenario 6). Subject: that a backup taken by release N−1 is restored by release N. Quader supports one major version of PostgreSQL, 18 (R-HA-013), so a restore across major versions has no case until a second one is supported. The drill backs up and restores with one image and one PostgreSQL version. The compatibility of the schema steps is checked by the checksums of R-BAK-020 check 2 and `TestR_BAK_023_*`/`TestR_BAK_020_Preconditions` (an edited migration refuses with exit 6); before the first stable release a changed migration file needs a new database anyway (Q-ARCH-340), so a cross-release restore has no meaning yet.
