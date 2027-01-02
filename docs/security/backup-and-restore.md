# Backup, restore and the revocation journal

Status: built ([backup.md](../developer/backup.md)), the restore onto an existing blob store (R-BAK-025) with it. The chart runs the backup only with `backup.enabled: true` (off by
default). The specification is
[backup-and-restore.md](../spec/backup-and-restore.md) and R-HA-054 in [ha-and-helm.md](../spec/ha-and-helm.md).

## Who holds what

| Principal | Holds | Never holds |
|---|---|---|
| `backup` pod | the target writer credential, a read-only login of its own per connection (the `backupSource` of the connection's entry of `secrets.storageConnections`, or the backup ServiceAccount's workload identity), the `backup` database role (`SELECT` everywhere, writes on `backup_run`, `backup_blob_pin` and `backup_pool_damage`; it cannot write `backup_verification`), the key that signs the backups (R-BAK-033) | Valkey credentials, the key ring, the age identity (it holds the recipients' public keys only, R-BAK-027), the runtime credential of a connection, any right to write or delete there |
| verify pod (CronJob `<fullname>-backup-verify`, Q-BAK-85) | the target reader (`secrets.backupTargetReader`, else the writer's keys; or its own ServiceAccount's workload identity), the replicas' runtime database login, which writes `backup_verification`, the public keys of the signature (configuration) | the key ring, the signing key, the age identity and recipients, Valkey credentials, every object-store connection credential, a listener |
| restore Job | the target reader, a blob writer (the runtime credential), the journal reader (`restore.journalCredentials`: a credential that lists object versions), the owner database credential, the key ring, the age identity of `restore.identity`, the public keys of the signature (configuration) | Valkey credentials, the signing key |
| post-restore Job | the owner database credential, the blob store's keys, the journal reader (`postRestore.journalCredentials`), the key ring, which authenticates the journal's entries (none with `postRestore.skipRevocationJournal`) | Valkey credentials, any target credential |
| `api`, `packages` and `worker` replicas | `backup.expected_interval`, `backup.verify_expected_interval` and `backup.manual_run`, read access to `backup_run` and `backup_verification` through the API | any target credential |

The configuration keeps the split: `backup.target.credentials` is a section the chart renders into backup and restore pods only
([internal/config/backup.go](../../internal/config/backup.go)); the API reads rows, never the target
([backups_api.go](../../internal/api/v1/backups_api.go) answers from `backup_run`, `system_state` and the configuration).

The target client ([target.go](../../internal/blob/s3/s3target/target.go)) is built from `backup.target` alone and signs every request with
`backup.target.credentials` or the default chain of the backup pod's environment; it has no path to the credential keys of `storage.connections`, so the
runtime blob-store credential never signs a request to the target (R-BAK-015; `TestR_BAK_015_TargetSignsWithItsOwnCredential`,
`TestR_BAK_015_TargetOwnCredentials`). `backup.target.ca_file` is the target's whole trust store, and a plain-http endpoint is refused
without `allow_insecure_endpoint` (R-BAK-026). Every write, multipart start and copy repeats `backup.target.sse`; the preflight
compares what the store reports with it (`Target.CheckSSE`). A store without a conditional create gets a `HeadObject` check before the
marker is written, which is not atomic; the one-run rule in PostgreSQL, not the store, keeps two runs apart (Q-BAK-27).

## How the chart keeps the split

The chart gives each Job its own pod template and the Secrets of its scope only ([helm-chart.md](../developer/helm-chart.md#the-backup-and-restore-jobs),
[_secrets.tpl](../../deploy/helm/quader/templates/_secrets.tpl)):

| Mechanism | Effect | Test |
|---|---|---|
| `secrets.backupTarget` and `secrets.backupTargetCA` mount in the scopes `backup`, `backup-verify` and `restore`, `secrets.backupTargetReader` in place of the writer in the last two | no `api`, `packages` or `worker` pod and not the migration Job has a file or a variable with the target's credentials; the shared `quader.yaml` names the paths and nothing exists under them there; with a reader the verify and restore pods cannot write the target | `TestR_HA_030_BackupSecrets` (every value set), `TestR_HA_060_BackupVerifyCronJob` |
| the verify pod mounts the replicas' database login, never `secrets.databaseBackup`, and no key, no Valkey and no connection Secret | the record of a verification is written with a login the backup's own login is not, and the backup login may only read it, so a compromised backup pod cannot record that its target is fine (H-555); the verify pod holds nothing a replica does not | `TestR_HA_060_BackupVerifyCronJob`, `TestR_BAK_019_AScheduledVerificationIsRecordedWhereTheBackupLoginCannotWrite` |
| the `backupSource` of a connection's entry replaces the connection's runtime keys in the backup scope (the volume `secret-s3-<id>-backup`); the chart names it in the connection's element of `backup.source.connections`, with which `quader backup create` reads that connection (R-BAK-030), and refuses static keys without one on any connection while `backup.enabled` (Q-BAK-64) | a compromised backup pod cannot write blobs or the journal on any connection (R-BAK-015); with a workload identity there is nothing to mount | `TestR_HA_030_BackupSecrets`, `TestR_HA_072_SeveralConnectionsAndAProvisioner` |
| `restore.journalCredentials` and `postRestore.journalCredentials` render the credentials file that turns the listing of object versions on | neither a delete marker nor an overwrite with the runtime credential hides a journal entry from a restore | `TestR_HA_060_RestoreJob`, `TestR_HA_025_PostRestoreJob` |
| the replica rule of `restore.enabled` also holds for `postRestore.enabled` | no replica serves the restored database before the clean-up has replayed the journal | `TestR_HA_025_PostRestoreJob` |
| Valkey Secrets mount in no Job; the key ring only in the restore Job and, while it replays the journal, in the post-restore Job ([Q-HA-591](../spec/ha-and-helm.md#q-ha-591--the-post-restore-job-mounts-the-key-ring-when-it-replays-the-journal)) | a compromised backup or verify pod holds no Valkey credential and no key ring (R-BAK-012), so it can sign no journal entry | `TestR_HA_030_BackupSecrets`, `TestR_HA_025_PostRestoreJob` |
| `backup.encryption` (public keys) only in the backup pod, `restore.identity` only in the restore Job | the pod that writes encrypted table files cannot read them back; a compromised backup pod learns no identity (R-BAK-027, R-BAK-028) | `TestR_BAK_027_ChartKeys` |
| `backup.signing.existingSecret` only in the backup pod; `config.backup.signing.trusted_keys` in the shared configuration | nothing but a backup pod can sign a backup; every pod can check one | `TestR_BAK_033_ChartSigning` |
| `secrets.databaseBackup` for the backup pod, the migration login for the restore Job | the backup pod can use the `backup` role (`database.backup_role`) and the owner credential reaches only the Job that needs it | `TestR_HA_030_BackupSecrets` |
| a ServiceAccount per Job, no token mounted | a workload identity maps each Job to a cloud role of its own; neither Job can call the Kubernetes API | `TestR_HA_060_BackupCronJob`, `TestR_HA_060_RestoreJob` |
| a NetworkPolicy per Job with `ingress: []` | no pod reaches a Job's pod | `TestR_HA_042_JobsAdmitNothing` |
| the Jobs take no global `extraEnv`, `extraVolumes` or `extraEnvFrom` | a variable or volume meant for the replicas does not reach the pods that hold the target's keys (Q-HA-149) | `TestR_HA_030_BackupSecrets` |

Verified in this repo: the render tests above. Not verified, because it needs a cluster: that a workload identity annotation maps the Job to
a role, and that a CNI enforces the empty ingress list (the profile's CNI is the only one the ingress policies are verified on, H-41). The
chart cannot see what an operator adds through `backup.extraEnv`, `backup.extraVolumes`, `restore.extraVolumes`, `postRestore.extraVolumes`, `backup.nodeSelector`, `extraObjects` or a mutating webhook of the cluster;
a Secret placed there reaches the Job as the operator wrote it.

## The run record and the hold

`backup_run` is the one place that says which backup operation is active. A partial unique index admits one `create` or `delete`
run; the lease and the fenced heartbeat stop a stalled process from writing after another run took over
([runstore.go](../../internal/backup/runstore.go), [handle.go](../../internal/backup/handle.go)). The table's CHECK constraints refuse a
hold on any run but a `create` and a finished run that still holds ([00046_backup.sql](../../internal/meta/postgres/migrations/00046_backup.sql)).

The hold keeps garbage collection from deleting a blob a running `create` still has to copy. It is a liveness mechanism: a completed
backup is complete whatever the hold did, because the manifest is written only after every listed digest is confirmed in the pool
(R-BAK-007). A hold counts only while its lease is valid, so a dead run's hold ends by itself. Verified in this repo: the integration
test [backup_runstore_test.go](../../test/integration/postgres/backup_runstore_test.go) shows that an expired lease ends the hold and
the pins and that a pin holds only its digest. Verified in this repo with the real collector, PostgreSQL and S3:
[create_hold_test.go](../../test/integration/backup/create_hold_test.go) shows that with a grace period of 0 a pinned blob stays live while
the run copies it and goes at the next collection, that a collection run ends at once under a global hold, that a run stalled past its
lease loses the hold and then fails with `hold_lost` without a manifest, and, over random interleavings of uploads, deletes,
collections and runs, that no completed backup lacks a listed digest in its pool (the test fails when the collector's check is
removed). Not verified: the proof for a collector that claims batches in one transaction, which this collector does not do.

## What a create run does to the source

The run reads the whole database in one `REPEATABLE READ READ ONLY` snapshot that it takes after the `all` hold has committed
([backup_snapshot.go](../../internal/meta/postgres/backup_snapshot.go)): the shared migration lock first, so no migration step runs while
the database is exported; then `ACCESS SHARE` on every table of the catalog before the first `SELECT`, which keeps `TRUNCATE` and
a rewriting `ALTER TABLE` from outside the runner away from the snapshot. The snapshot and the lock end with the last table, not
with the blob copy. Every connection of the run is named `quader:<pod>:backup` and goes to the session host; a standby is refused.
The statements assemble identifiers from the catalog with `pgx.Identifier`, never a value. The role writes only `backup_run` and
`backup_blob_pin`, and writes its audit events through `backup_record_event()`, which accepts the four events of the lane with the outcome `success` or
`failure`, `system.backup.completed` also with `warning`, and no other, and writes for a completed backup its record in the journal ([Q-BAK-50](../spec/backup-and-restore.md#q-bak-50--the-backup-login-writes-its-audit-events-through-a-function-not-through-insert-on-the-audit-trail)); a role that is no
longer `database.backup_role` loses what the migration granted it ([R-BAK-015](../spec/backup-and-restore.md#r-bak-015--credentials-and-privileges-of-the-backup-role)).

The target marker keeps a run from writing into another installation's target: it is read at the start and again before the
manifest, a mismatch is exit `4`, and a prefix with backups and no marker is refused as well. The marker is written only on an
empty prefix; adopting a restored installation's target is a compare in the process followed by a write
([H-556](../spec/backup-and-restore.md#h-556--adopting-a-target-and-writing-its-marker-are-not-atomic-on-a-store-without-conditional-writes)).
A blob whose row the installation calls damaged is listed as damaged and never copied, so the pool never gains a copy the
installation itself distrusts; the previous blob list is trusted only after its SHA-256 and entry count matched its manifest
([Q-BAK-54](../spec/backup-and-restore.md#q-bak-54--a-blob-whose-row-is-not-ok-is-listed-as-damaged-and-not-copied-and-the-previous-blob-list-is-verified-while-it-streams)).
A streamed blob is hashed before it becomes a pool object; a blob that does not hash to its digest is recorded as damaged and is
never copied. A blob copied inside the store is confirmed by size and, where the store reports one, its SHA-256. With several
connections the run reads one present copy per blob, a verified one first among those it copies inside the store, and takes the next
copy when one is missing, of another size, of another digest or on a connection that does not answer
([copy.go](../../internal/backup/create/copy.go), R-BAK-030); it writes no copy row and marks no copy, because its role writes only its
own two tables, and a blob that only an unanswering connection could give ends the run instead of being recorded as damaged
(Q-BAK-71). Verified in this repo: `TestR_BAK_030_TheBackupReadsOneCopyPerBlob` (fakes) and, with PostgreSQL's copies and a second
in-memory store, `TestR_BAK_006_ADamagedSourceBlobIsRecordedAndTheRunCompletesWithWarnings`.

Verified in this repo: [create_run_test.go](../../test/integration/backup/create_run_test.go) (connection count, lock timeout, the
rewrite refused during the export, the migration lock, partitioned `audit_event`),
[create_signal_test.go](../../test/integration/backup/create_signal_test.go) (the grants of the role, SIGTERM) and
[create_process_test.go](../../test/integration/backup/create_process_test.go) (the command's exit codes, `kill -9`). Not verified:
a standby (the stack has none; the mapping is unit tested) and the Kubernetes behaviour of the Job.

## An encrypted connection's copies in a backup

The requirements are R-BAK-031 and R-BAK-032.
The backup pod holds no key ring and no storage key: it copies an encrypted copy's object as stored, the ciphertext with the record in its
user metadata, into the pool object `pool/sha256/<h0h1>/<h2h3>/<hex>.<key id>`, whose name carries the storage key the record names
([copy.go](../../internal/backup/create/copy.go)). No code of the backup decrypts, so no plaintext of an encrypted connection's blob reaches
the target. What the pod checks without a key:

- the record's form (the format's four keys) and the object's size against the copy row's stored size; an object on an encrypted connection
  without a record is no copy to take, the next copy is tried, and only when none is left is the blob recorded as damaged
  (`TestR_BAK_031_ThePoolKeepsAnEncryptedCopyAsStored`);
- that the pool object it wrote has the stored size and a record of the key its name carries, so a pool object never stands under a key
  other than the one that opens it;
- that one pool object comes from one write of the source: a streamed copy refuses an object whose later ranged reads answer another record
  than its first, and a server-side copy names the entity tag of the head it read on every request (`x-amz-copy-source-if-match`), so that a
  copy the scrub's repair wrote again meanwhile is not taken as the record of one write with the bytes of another
  (`TestR_BAK_031_AServerSideCopyReadsTheSourceOnlyWhileItsEntityTagHolds`). Either is a copy whose connection did not answer, and the next
  copy is tried.

The manifest lists the pool's keys (`storageKeys`), and the backup's database holds them sealed under the key ring, so a reader of the target
without the key ring learns names, sizes and key identifiers
([H-1314](stored-content-visibility.md#h-1314--the-backups-pool-names-blobs-by-their-digest)), not content. `quader backup verify --deep`
without `--key-ring` checks such an object's record from its head and counts it `not_authenticated`; with `--key-ring <dir>` it opens the
backup's storage keys in that one process and reads each object through the format's reader (the tags, the final segment, the digest),
reporting one that does not authenticate as `digest_mismatch` ([verify.go](../../internal/backup/verify/verify.go),
`TestR_BAK_031_VerifyDeepOfEncryptedPoolObjects`).

Since the pod cannot authenticate an encrypted copy, a copy damaged at the provider before the scrub marks it (within the connection's
`scrub_period`) can become a pool object that is listed as sound. Such an object is not inherited for good (R-BAK-032
item 8, Q-BAK-84):

| Found by | Mark | The next backup |
|---|---|---|
| `verify` (`--deep --key-ring` for an encrypted object) | `backup_pool_damage`, per target location and pool object | copies the blob again from a present copy, the write the object came from last; no copy, or a target that refuses the overwrite (Q-BAK-84), lists the blob damaged and keeps the mark |
| a read or the scrub of the installation | the copy's `storage_findings` row after the previous backup's snapshot | copies again the pool object that copy may have given; no copy keeps it |

The run's result names every object it could not copy again, with the finding and the run that found it, and completes with warnings
([repair.go](../../internal/backup/create/repair.go), `TestR_BAK_032_APoolObjectMarkedDamagedIsCopiedAgain`; with PostgreSQL and the
stack's S3, `TestR_BAK_032_APoolObjectVerifyMarkedDamagedIsWrittenAgainAndRestores`: a flipped bit marked by `verify`, the object written
again, the mark ended, a restore that downloads the blob). A backup written between the damage and its finding still holds the damaged object,
unless the new copy has the same name and replaces it; how soon it is found is the cadence of `verify --deep` and the scrub.

The restore Job holds the key ring. Check 3 opens every storage key of the backup that is not destroyed and refuses a backup whose pool names
a key its database lacks or holds destroyed; step 3 refuses each pool object whose key the restored database does not hold and each one that
does not authenticate as it reads it (exit `1`). Into an encrypted first connection it writes through the format's writer with new data
keys, or copies a pool object wrapped under a key of that connection's own id as stored; the keys it draws for an encrypted connection the
backup holds none of lie sealed with the key ring in the restore's marker until the fix-up inserts them
([sealed.go](../../internal/backup/restore/sealed.go), Q-BAK-82, `TestR_BAK_031_TheRestoresTable`). Plaintext of an encrypted pool object goes
only into a plain first connection the restoring configuration names, as R-BAK-031's table says. Verified in this repo with PostgreSQL and
the stack's S3: `TestR_BAK_031_EncryptedConnectionsBackedUpAndRestored` (the pool's names and records, the manifest's keys, `verify --deep`
without and with the key ring and a flipped bit, a restore into an encrypted connection of the same id and one into another, the downloads
after both, the drain and the re-pool from the plain connection). Not verified:
`x-amz-copy-source-if-match` on `UploadPartCopy` at a real store (the multipart copy is unit tested against a fake S3; the integration blobs
are small enough for one `CopyObject`).

## The revocation journal

A restore undoes every access removal made after its point in time. The journal records them a second time outside PostgreSQL, in the
transaction of the change (`revocation_outbox`, [audit.sql](../../internal/meta/postgres/queries/audit.sql)), and a replay re-applies the
removals. Its objects are signed text, not encrypted: whoever reads the bucket reads the names, paths, patterns and addresses of the journaled
changes as they were written ([H-5096](audit.md#h-5096--a-journal-entry-holds-what-its-producer-wrote)). The entries of a disabled user
and of one marked external name the provider, the issuer and the subject of the person's logins; the database and its backups hold the same.

Anyone who holds the runtime S3 credential can write an object below `_journal/`, but only a holder of the key ring can sign one
([authenticator.go](../../internal/journal/authenticator.go), [Q-HA-588](../spec/ha-and-helm.md#q-ha-588--an-object-of-the-revocation-journal-is-the-signed-text-of-its-entry)). The replay checks the signature before it decodes anything:

```mermaid
flowchart LR
  c["change in PostgreSQL"] --> o["revocation_outbox"] --> s["shipper signs<br/>with the active key"] --> b[("bucket<br/>_journal/")]
  t["holder of the runtime<br/>S3 credential"] -.->|forged object| b
  b --> r{"replay: signature<br/>holds?"}
  r -->|yes| h["handler checks the entry<br/>against the restored database"]
  r -->|no| w["never applied:<br/>listed, counted, WARNING"]
  r -->|the ring lacks the key| x["stops before<br/>the first entry"]
```

| With the runtime S3 credential | Result at a restore |
|---|---|
| Plant an entry, or change one | Never applied; reported with its reason |
| Overwrite an entry | The entry is applied from the older version where the bucket is versioned and the reader lists versions; otherwise it is lost, and the overwrite is reported ([H-553](../spec/backup-and-restore.md#h-553--a-journal-object-can-be-overwritten-with-the-runtime-credential)) |
| Delete an entry | The same without a report where the reader lists no versions |
| Plant an object that names an unknown key | The restore stops until the operator names that key ID with `--without-journal-key` |
| Copy a signed entry to another key, or from another installation | Refused (`misplaced`, `other_installation`) |

A handler checks a signed entry all the same, because the entry may not fit the restored database and because whoever holds the key ring can
sign any ([H-4751](#h-4751--whoever-holds-the-key-ring-can-sign-an-entry-that-a-later-restore-applies)). Replay never grants access: a removal only removes, an
update is applied only when the comparator proves that it grants nothing beyond the current state, an object that already grants nothing beyond
the after-state or is switched off is left as it is, and every other narrowing fails closed: the object is suspended
([replay.go](../../internal/journal/replay.go), `ApplyUpdate`, tested in `TestApplyUpdate`). A trust anchor keeps only its own certificates
and keys that the journaled state holds too ([artifact-signatures.md](artifact-signatures.md#who-decides-what-reads-as-trusted)).

## Deleting from the target

Retention, `delete` and the pool sweep are the only code that removes objects from the target, and only under the run's lease: each
delete request is preceded by the fenced lease check ([retention/stage.go](../../internal/backup/retention/stage.go), `deleteBackup`,
and `Sweeper.Fence`), and the target marker is compared with the installation ID and incarnation first (`CheckMarker`), so a second
installation configured with the same target exits 4 before it deletes anything. The sweep deletes a pool object only if no remaining
complete backup lists it, and it builds that set only from blob lists whose SHA-256 and entry count match their manifest
(`Sweeper.Sweep`, `TestR_BAK_017_CorruptBlobListSkipsTheSweepWithAWarning`); a pool key outside the layout or out of order ends the
sweep without a further delete. With a trusted key every manifest behind that decision was signed; a target that holds a backup no
trusted key signed is not swept at all, and retention neither counts nor deletes that backup (R-BAK-034). Without one the manifest's
SHA-256 entries are in the same trust domain as the lists (H-46).

`quader backup create` warns when a retained backup lists a key ID the new backup no longer uses (`EscrowWarnings`): it compares
IDs only and says nothing about whether the key is in escrow. The listing prints `encryption` per backup, `none` included.

### What the format handlers of the journal do with an entry

The npm, NuGet and Debian handlers and the one of every format's marks ([npm](../../internal/formatdata/npm/journal_replay.go), [NuGet](../../internal/formatdata/nuget/journal_replay.go), [Debian](../../internal/formatdata/deb/journal_replay.go), [marks](../../internal/formatdata/marks/replay.go))
treat an entry as a claim about the restored database and act only on a local repository of their format, with a complete entry:
a missing member, an oversized value or a digest that is not the expected shape is skipped before any statement runs. "A wrong entry" below is
one that is signed and does not say what the source did: only a holder of the key ring can write it
([H-4751](#h-4751--whoever-holds-the-key-ring-can-sign-an-entry-that-a-later-restore-applies)).

- **npm takes and frees numbers** ([R-NPM-047](../spec/formats/npm.md#r-npm-047--npm-data-in-backups-and-restores),
  [Q-NPM-134](../spec/formats/npm.md#q-npm-134--npms-files-follow-the-platforms-journal-and-its-own-events-mirror-the-numbers-and-the-tags)). A wrong
  `npm.unpublish` can take any number of a local npm repository, for good where no version holds it; a stored version then stays
  stored below its tombstone, refused on every road that would serve it ([servecheck.go](../../internal/formats/npm/servecheck.go),
  `TestR_NPM_047_AnUnpublishWithoutItsFilesIsServedOnNoRoute`), until an administrator deletes its tarball and restores it from the trash
  can. A wrong `npm.version.restored` removes a tombstone only of exactly the integrity it names, so it admits no other bytes to a taken
  number that is still stored; it frees the number of a version that is gone. The actor an entry names is stored only when it is a UUID.
- **npm repeats tags and deprecations, every other format its listing, yanks, retirements and deprecations**
  ([Q-NPM-14280](../spec/formats/npm.md#q-npm-14280--a-restore-repeats-npms-dist-tags-and-deprecations-act-by-act),
  [Q-HA-63450](../spec/ha-and-helm.md#q-ha-63450--one-handler-repeats-the-marks-of-every-format); one handler, [marks](../../internal/formatdata/marks/replay.go)), in the order of the acts, never over a later act the database holds,
  and only on a served version whose digest the entry names, or on a package with a served version, in a local repository of the entry's own format. A wrong
  entry points an npm tag, `latest` included, to another version the repository serves or removes a tag, or marks or unmarks a version the repository
  serves; it adds no byte, and the same act by a person puts it right.
- **NuGet reserves and keeps removed numbers removed** ([R-NUGET-033](../spec/formats/nuget.md#r-nuget-033--nuget-data-in-backups-and-restores)).
  Its files follow the item store's entries below; its own act only on a version number that no version of the restored database has, live or
  in the trash can ([Q-NUGET-259](../spec/formats/nuget.md#q-nuget-259--nugets-files-follow-the-platforms-journal-and-its-own-events-decide-only-numbers-without-a-file),
  which lists what each wrong entry does). A wrong `package.published` entry can burn such a number (a `reserved` tombstone), and a wrong
  `package.deleted` can turn a reservation into a removal or write a `removed` tombstone; both cost the number, never data.
  A reserved number admits only the identical `.nupkg`. The end state of such a number does not depend on
  the order of its entries: an addition that meets a reservation for other bytes turns it into a removal and
  prints a warning naming both SHA-512s
  ([Q-NUGET-112](../spec/formats/nuget.md#q-nuget-112--two-replayed-additions-of-one-version-that-name-different-bytes-leave-its-number-refusing-every-package)).
  A refused number does not come back. The
  system principal of the restore (the nil UUID) is the actor of what the replay writes.
- **Debian lists a file where the entry says** ([R-DEB-032](../spec/formats/debian.md#r-deb-032--debian-data-in-backups-and-restores),
  [Q-DEB-302](../spec/formats/debian.md#q-deb-302--debians-files-follow-the-platforms-journal-and-its-own-event-carries-only-where-a-file-is-listed)). A
  `deb.coordinates.changed` entry sets the suites and components of a stored package file, by path and digest, within the grammar and the
  bounds an upload has. A wrong one lists a stored file in another suite of the signed index or takes it out of one; it adds no byte.
- **No index names a file the replay took out** ([Q-ARCH-1534](../spec/architecture.md#q-arch-1534--one-table-of-withheld-indexes-serves-every-format-that-builds-an-index)). The
  Debian suite, RPM root or Alpine directory a file left answers 503 until its next build published, here and in every virtual repository
  above. So does one whose build was outstanding in the backup, which no journal entry says
  ([Q-ARCH-1535](../spec/architecture.md#q-arch-1535--a-restore-also-withholds-every-index-whose-build-was-outstanding-in-the-backup)). A wrong deletion therefore also costs that index until the build; without a usable signing key, until an administrator acts.
- **The item store withholds into the trash can** ([journal.go](../../internal/items/journal.go),
  [Q-STOR-792](../spec/storage.md#q-stor-792--the-platform-journals-every-formats-removal-and-restore-and-its-replay-goes-through-the-trash-can)).
  An `artifact.deleted` entry, an overwrite's and each part of a move's `artifact.moved`
  ([Q-STOR-801](../spec/storage.md#q-stor-801--a-move-journals-its-sources-removal-on-its-own-artifactmoved)) acts only on a local
  repository, and only on live files at the paths it names that hold exactly the digests it names;
  an entry of more than 10,000 files, a path longer than the item store holds (`repository.MaxPathBytes`), an id that is no UUID or a digest that is no SHA-256 is skipped before a
  statement runs. The parts of a version too large for one entry are withheld together, and a part joins its group only when its files
  hold the SHA-256 that every part names for its place
  ([Q-STOR-805](../spec/storage.md#q-stor-805--a-version-too-large-for-one-entry-is-journaled-in-parts-that-the-replay-withholds-together)),
  so a wrong part cannot hold a group back; it is replayed alone. A wrong entry can move such files into the trash can, through the
  format's hooks; the replay's output lists each one and an administrator restores them from the trash can, but once the trash can's
  retention (14 days by default) has passed they go for good, as any deletion does. An `artifact.restored` entry
  brings back only files the deletion it names put into the trash can, or what the replay itself withheld, with the digests it names; a
  `stored` entry one file of the trash can by its path and digest, and only in a repository of a format that journals stored files (Ansible
  Galaxy, Debian, OCI, Ollama). For an OCI or Ollama tag it links the tag to the manifest it names, which the repository holds, and brings back
  what that names (Q-ARCH-1533). A wrong one of either can so make a deleted version readable again, never other bytes, to whoever may read the repository
  ([Q-ARCH-1522](../spec/architecture.md#q-arch-1522--a-restores-entry-lifts-what-its-deletion-holds-in-the-trash-can-as-the-backup-had-it-too),
  [Q-ARCH-1523](../spec/architecture.md#q-arch-1523--a-format-may-ask-the-platform-to-journal-each-stored-file)); the replay's output lists it, and
  a deleted Ansible version also needs a wrong clearing of its tombstone.
- **Remote-cache purgers** ([fixup](../../internal/backup/fixup/npm.go)) delete the cached items of the remote repositories of their format
  through the storage delete path and the cache entries and index rows of those repositories; they read the remote repositories of the
  format and nothing else, so a local repository, its tombstones and its reservations survive a purge.

### Replay rules by mechanism

- **Objects that are no entry.** [reader.go](../../internal/journal/replay/reader.go) lists the days from the restore point, reads every
  object and opens it with the key ring. An object that does not open is listed with its reason and never replayed; one signed with a key the
  ring lacks stops the replay before its first entry ([Q-HA-589](../spec/ha-and-helm.md#q-ha-589--the-replay-applies-signed-entries-alone-reports-every-other-object-and-stops-only-for-a-key),
  `TestR_HA_054_AnObjectThatDoesNotAuthenticateIsReportedAndNotReplayed`,
  `TestR_HA_054_AKeyTheRingLacksStopsTheReplayBeforeItsFirstEntry`). Every version and every connection is read on its own, so a forgery
  never hides the entry it replaced (`TestR_HA_054_TheSignedEntryUnderAForgedVersionIsReplayed`; on a versioned bucket with PostgreSQL,
  `TestR_HA_054_AForgedEntryIsNotAppliedAndTheEntryItReplacedIs`). Signed entries of one ID that differ are each replayed and flagged. A listing
  that fails ends the replay.
- **The start of the replay.** It starts at the earlier of the operator's restore point and the newest audit event of the restored
  database, so a `--restored-to` that lies too late skips no revocation
  (`TestR_HA_054_ReplayStartsAtTheEarlierOfTheRestorePointAndTheNewestAuditEvent`). The events that the migration and the clean-up write
  after the restore do not count as the newest (`TestR_HA_054_TheRestoreItselfDoesNotMoveTheStartOfTheReplay`), and a post-restore decides
  the start once: a run that is resumed starts where its first run did (`TestR_HA_054_TheStartOfAReplayIsDecidedOncePerRestorePoint`).
  Every other event counts, so the roles stay at zero until the replay has ended (R-HA-025 step 1).
- **Unknown events and panics.** An event without a handler is reported `skipped`; a handler that panics is rolled back and reported
  `skipped` ([replayer.go](../../internal/journal/replay/replayer.go)).
- **Comparators.** The policy, settings, role and anonymous-switch comparators answer true only when they can prove the after-state
  grants nothing beyond the current one, comparing IDs and patterns exactly as stored
  ([authz](../../internal/authz/journal_replay.go), [project](../../internal/project/journal_replay.go),
  [token](../../internal/auth/token/journal_replay.go)). The actions of a repository's service account (`serviceaccount.updated`
  with `actions`, R-AUTHZ-039) are set to the journaled after-set only when it holds no action the restored set lacks; a narrowing
  on top of a broadening the restored database does not hold disables the account
  ([journal_replay_actions.go](../../internal/auth/principal/journal_replay_actions.go)). Tested in `TestR_AUTHZ_031_PolicyComparator`,
  `TestR_AUTHZ_031_SettingsComparator`, `TestR_AUTHZ_031_RoleComparator` and, against PostgreSQL,
  `TestR_HA_054_ForgedEntriesCannotEscalate`.
- **Removals.** A deleted user, service account or CI owner is disabled, a moved repository is disabled and not moved, a released name
  stays claimed, a membership is never added or raised, the local administrator is never touched. A disabled or deleted Bastion
  registration is disabled in the entry's way, never more lightly, and hard for a deletion (Q-BAS-145, R-BAS-133), and a disabled or deleted repository is disabled, never deleted (Q-AUTHZ-238, Q-AUTHZ-239). An
  entry acts only on an object of its own kind: a `bastion.*` entry naming a user or a service account is `subject unknown`.
- **Tokens a disable ended.** A disable with `revokeTokens` and a deletion of a user, service account or registration journal one
  `token.revoked` per token besides the principal's own entry ([token_events.go](../../internal/auth/principal/token_events.go),
  Q-AUTH-198). Without them the replay disabled the restored principal, and an administrator who enabled it again brought every token
  back, a leaked one included; `TestR_AUTH_016_TokensADisableRevokedStayRevokedAfterARestore` enables the restored principals and finds
  every token refused. The entries are written in batches, so a principal with thousands of tokens cannot make the disable slow
  enough to hold its lock for long (14 statements for one token, 18 for 1,200).
- **Auto-join.** `group.updated` journals the flag before and after on every update; the replay clears a cleared flag and never sets
  one, so an entry can only stop new users from joining a group (Q-AUTH-198).
- **Narrowings of identity and repositories** ([principal](../../internal/auth/principal/journal_replay.go),
  [token](../../internal/auth/token/journal_replay.go) and [repository](../../internal/repository/journal_replay.go) replay handlers).
  Every replay of this group only removes or narrows, reads its entry strictly (a missing key, a wrong type or an over-long list is
  `skipped`) and, where re-applying a part could widen, fails closed.
  [What a wrong entry can do](#what-a-wrong-entry-can-do-and-how-an-administrator-recovers)
  lists it per handler. An entry that holds a value the database refuses (a NUL byte, a text beyond a limit) is rolled back and
  reported `skipped` with its subject quoted, and the replay goes on.
  - *Identity.* `user.updated` names the providers whose pending link the update removed; the replay deletes the pending link of each
    from the user of the journaled ID and never a linked identity, so an entry can remove a pending link (which only withholds a
    login) and nothing else (Q-AUTH-205). `group.updated` with `renamedFrom` detaches the group of the journaled ID from group
    synchronization and deletes its `oidc:*` memberships; it never writes the name, so no entry can hand a group's grants to the members
    of a provider group of that name (Q-AUTH-206). A person who had become external through a group gets their own `external` flag, and
    no membership comes back (Q-AUTH-27980). A disabled or external user the restored database lacks is created disabled, without a grant
    (Q-AUTH-72710). The detach of a renamed group can lock out administrators who hold `admin` only through a provider
    group: the replay prints a line for each detached group that holds a role binding, naming the roles, and its admin check counts
    `IdentityAdminHolders` (an active user or service account holding `admin` directly or through a group) and prints `no enabled
    administrator is left` otherwise. Remaining limit: a service account counts as a holder (it can act, nobody signs in as it), and a
    holder without a usable identity still counts, so the check can stay silent although no person can sign in.
    Recovery: the local administrator sign-in, then `PATCH /api/v1/groups/<name>` with `{"syncDetached": false}`. Every string of these
    entries is checked before a statement runs (a provider ID against the syntax of the configuration, a group name), so an entry
    cannot make a statement fail and stop the replay. `settings.auth.changed` carries both runtime token maxima; each is set to
    the smaller of the restored and the journaled value, `null` and a longer value change nothing, and the parts are read
    independently: a maximum under 60 seconds or over 100 years narrows nothing, and an entry without a readable part is skipped as malformed (Q-AUTH-207).
  - *Repositories* (R-REPO-061). `repository.narrowed` carries only the parts of an update that narrow (include and exclude patterns,
    `autoClaim`, virtual members, pin rules, a stronger `vulnerabilities` member) and `repository.claims_changed` the claims created or
    widened to `global`, the auto claim of a first publish included. The replay never adds a member, an include pattern or a member of a
    pin rule. A part that could widen disables the repository (`disabled: true`, outcome `suspended`, the entry printed): an include
    list that shares no pattern with the restored one (Q-REPO-247), a removal of a local member with a `members` claim while any
    other member stays (Q-REPO-248), a pin rule that a claim in effect or another rule overlaps (Q-REPO-249), a manual claim, created or
    widened, that overlaps one in effect together with it (Q-REPO-250; the update that enables the repository again answers the warning
    `claim_overlaps` while it does). The follow-up scan of a stronger `vulnerabilities` member is a
    job row the handler writes in its own transaction (`jobs.EnqueueTx`, Q-HA-180).
  - *How a repository reaches its upstream and what it takes* ([Q-REPO-61150](../spec/repositories-and-proxy.md#q-repo-61150--a-setting-tightened-after-the-backup-disables-its-repository-after-a-restore-until-an-administrator-has-looked-at-it)).
    The restored sealed credential, the address it goes to and the rules of what is accepted are those of the backup. Where an
    administrator tightened one since, the replay disables the repository, so it asks no withdrawn upstream, sends no replaced credential and
    accepts no refused upload before somebody has looked at it. An Alpine remote's list of directories that changed since is reported and closes
    only a mirror that would keep a directory taken off
    ([Q-REPO-8300](../spec/repositories-and-proxy.md#q-repo-8300--a-restored-list-of-an-alpine-remotes-directories-closes-the-remote-only-where-a-mirror-would-keep-a-directory-taken-off-and-is-reported-otherwise)).
    The entry holds the new values and, for a credential, its field and the time only. An upstream key taken out since is taken out again
    ([Q-REPO-61180](../spec/repositories-and-proxy.md#q-repo-61180--the-upstream-keys-of-every-format-are-one-part-and-a-remote-left-with-weaker-keys-is-disabled)). A setting
    loosened since comes back tight.
  - *Tests.* Through the replayer against a restored copy, with hand-written entries and a second pass:
    `TestR_AUTH_016_ARemovedPendingLinkStaysRemovedAfterARestore`, `TestR_AUTH_018_AGroupRenamedAfterTheRestorePointIsDetached`,
    `TestR_AUTH_026_ALoweredMaximumStaysLoweredAfterARestore`, and the `TestR_REPO_061_…` tests of
    [journal_repository_narrowing_test.go](../../test/integration/backup/journal_repository_narrowing_test.go) and
    [journal_repository_settings_test.go](../../test/integration/backup/journal_repository_settings_test.go).
- **Coverage.** `TestR_HA_054_EveryJournaledEventHasAReplayHandler` fails for a journaled event without a handler in the `quader` binary.
- **Exposure rules** ([journal_replay_exposure.go](../../internal/authz/journal_replay_exposure.go), R-EP-020). A deletion deletes the rule;
  deleting a rule only removes exposure, because rules add up and exclude wins inside a rule only. An update is applied only when the
  comparator proves the after-state exposes nothing the restored rule does not: the same endpoint and repository, `enabled` and
  `prereleases` never switched on, excludes kept, includes only shrunk and never emptied, a range only added or kept as text (Q-EP-79).
  The entry acts only on the rule whose endpoint, name, rule ID and repository ID it names (Q-EP-77), and a state that does not read
  exactly as the rule service writes it, or that the API would refuse for the rule's repository, proves nothing and disables the rule
  (Q-EP-78). An entry can therefore disable or delete a rule, which withholds content, and never widen one. Tested in
  `TestR_EP_020_TheComparator` and, through the shipper and the replayer against PostgreSQL, `TestR_EP_020_ExposureEntriesReplayIntoTheRestoredDatabase`.
- **CI issuers and mappings** ([journal_replay.go](../../internal/ci/journal_replay.go), R-CI-020). A disable or deletion disables, never
  deletes, and revokes the object's unexpired CI tokens as the API does. Disabling a mapping that was enabled also disables every later
  enabled mapping of its tier, so no job falls through to a mapping that grants more (Q-CI-11): without that step the deletion of a
  read-only mapping placed above a publish mapping would grant merge request pipelines a deploy. An update is applied only when the
  comparator proves a pure narrowing over a record read in full; a change of a condition, a priority, `enabled` or the subject kinds,
  which decide a tier's first match, is never one. What a provisioning choice administers is compared as a set of texts: everything
  to named projects, or a list to a part of it, is applied; a widening is never written, and any other change disables the choice
  ([Q-CI-150](../spec/ci-federation.md#q-ci-150--what-a-provisioning-choice-administers-is-compared-as-a-set-of-texts)).
  `TestR_CI_020_TheComparatorsReadEveryMemberOfTheJournaledRecords` fails for a member of a record that its comparator does not read.
  Tested in `TestR_CI_020_TheIssuerComparator`, `TestR_CI_020_TheMappingComparator`,
  `TestR_CI_020_TheComparatorOfWhatAProvisioningChoiceAdministers` and
  `TestR_CI_020_IssuerAndMappingEntriesReplayIntoTheRestoredDatabase`, which also shows that a merge request pipeline gets
  `no_matching_mapping` after a replayed deletion of the shadowing mapping.
- **Replicas during a platform restore.** `quader admin post-restore` commits `system_state.post_restore_in_progress` in its first
  transaction and deletes it in its last, after the replay and `system.restored`; the schema check of
  [gate.go](../../internal/meta/postgres/gate.go) fails with `ErrRestoreInProgress` while it exists, so no pod, running or
  started later, serves the restored database's access before the replay (`TestR_HA_025_ReplicasAreHeldUntilThePostRestoreHasReplayed`).
  The replay writes change-log rows through the command's notifier, so pods learn of what it changed. A repeat for a restore
  point that completed changes nothing; a run after a failed one resumes at the replay. The chart renders the Job with the
  owner credential: it should be switched off after the restore, and it refuses replicas while it is on (the chart's part).
  A failed post-restore leaves the installation not ready until it is run again, on purpose.
- **The backup target after a platform restore.** post-restore draws a new incarnation and records the one before it in `restored_from`
  ([system_state.go](../../internal/backup/fixup/system_state.go)), so the restored installation can adopt its target once, and from then
  on an instance that still runs on the database before the restore gets exit `4` there
  ([Q-ARCH-1543](../spec/architecture.md#q-arch-1543--post-restore-runs-every-fix-up-that-does-not-repair-the-export-the-full-index-builds-included)).
- **The shipper waits for no other job.** `revocation-journal-ship` has the queue `journal` to itself, so an orphan sweep, `gc-full`
  or a scrub holding the slot of `maintenance` for hours does not keep a removal in PostgreSQL alone: the window in which a restore
  undoes it ([H-37](../spec/ha-and-helm.md#h-37--a-database-restore-revives-revoked-credentials-and-removed-grants)) is the
  `ship_interval` (5 s by default) while the stores answer ([Q-HA-544](../spec/ha-and-helm.md#q-ha-544--the-revocation-journals-shipper-has-a-queue-of-its-own),
  `TestR_HA_054_TheShipperHasAQueueOfItsOwn`).
- **A row the shipper cannot encode** is set aside (`system_state.journal_quarantined`, `quader_revocation_journal_quarantined_total`)
  and the rows behind it ship; post-restore prints the count, because the change that row recorded is not in the journal.
- **What the values file declares wins** (the owner, 2026-11-30: "Values Datei rules them all!",
  [Q-AUTHZ-235](../spec/authorization.md#q-authz-235--the-values-file-rules-what-it-declares-quader-migrate-applies-it-over-whatever-a-restore-left)).
  The replay revokes declared objects as it revokes others; the next `quader migrate` writes every declaration again over what the
  replay left, and no mark holds one back:

  | Declared in | A replay after the restore point | The next `quader migrate` |
  |---|---|---|
  | `authz.role_bindings` | unbinds, or deletes the group | binds again, the group created anew |
  | `ci.issuers` | disables or suspends the issuer, revokes its tokens | writes the declared settings (enabled again); the revoked tokens stay revoked |
  | `bastions.declared` | removes networks; revokes a rotated token | sets the declared networks; the Secret's token value is valid, also one the replay revoked (Q-BAS-468) |
  | `signatures.anchors` | removes the anchor, or switches it off | creates it again, switched on |

  So a restore runs with the values in force: a revocation made after the restore point is also made in the values file, and an
  older values file (one kept with the backup, a GitOps revert) brings back what it declares. Tests:
  `TestR_AUTHZ_010_TheValuesBindAgainWhatAReplayRemoved` and the replayed cases of the areas `ci`, `bastionreg` and `signatures`.
- **Credential.** The shipper writes with the runtime credential of each connection without drain, through its guard, and deletes
  nothing. The reader of a restore uses, per connection, its element of the credentials file of
  [open.go](../../internal/journal/replay/open.go) and lists object versions with it; a connection the file does not name is read with
  the blob-store credential and a plain listing, which is why the chart requires a `journalReader` for every connection without drain
  when the source is `static` (Q-HA-399). The replay reads every connection on its own, so a forged or
  deleted object on one connection does not hide the entry on another (storage.md R-STOR-059).

Not verified, for the exposure and CI handlers: the restore-level runs (`npm view` on every replica of a restored installation, an
exchange against it), which are the end-to-end suite's; the handlers' outcomes, writes and change-area notes are verified against
PostgreSQL through the real shipper and replayer.

The replay of an entry that was overwritten, and of one below a delete marker, runs on the integration stack's versioned bucket
(`TestR_HA_054_AForgedEntryIsNotAppliedAndTheEntryItReplacedIs`). Not verified: an object store other than the stack's.

### What a wrong entry can do, and how an administrator recovers

Only a holder of the key ring can sign an entry ([H-4751](#h-4751--whoever-holds-the-key-ring-can-sign-an-entry-that-a-later-restore-applies)). The handlers below
bound what such an entry does: none grants a permission; each can deny something. The replay prints one line per entry with its outcome; it prints the detail of a result only when the
result is `suspended` or says that an object is switched off and still holds more than the journaled state (for a repository: the repository, the parts, the part that suspended it, the whole entry, and the ID of a later entry whose value decided).
An `applied` repository or claims result prints no detail beyond the names of the parts in the result itself, so the administrator
reads what an applied entry changed from the audit trail of the source and from the repository, not from the output. A line prints
the event name and the subject quoted, because both come from the object; the subject, the detail and the note pass the scrubber (R-OPS-013), in the output and in the stored report. Every recovery is a change that widens, which is never journaled, so a later restore does not undo it.

| Handler | The most a wrong entry does | Recovery |
|---|---|---|
| `repository.narrowed` `excludeAdded` | Adds any exclude pattern (up to 100 per repository), for example `**`: the repository serves, fetches and resolves no name that matches | Remove the pattern with a repository update |
| `repository.narrowed` `include` | Replaces the restored include list by its intersection with the entry's, or disables the repository when none is shared: names outside both lists become unreachable | Edit the list; enable the repository |
| `repository.narrowed` `vulnerabilities` | Raises a member to the more blocking of both values, for example `onMissingData: block` and `enabled: true`: versions of an ecosystem whose advisory data is incomplete are refused (`vulnerability_data_missing`), and a rescan is queued | Set the member back; lowering it needs `repositories:write-config` (R-VULN-002) |
| `repository.narrowed` `membersRemoved`, `pinsAdded`, `pinMembersRemoved` | Takes members out of a virtual repository or its pin rules, or disables it: the names of a member that is gone are unreachable through that address | Add the members back; enable the repository |
| `repository.narrowed` `settingsTightened` | Disables the repository the entry names. Dated after a genuine entry that names the same setting, it decides in that entry's place: with the restored value in it, the repository stays open with the setting an administrator had tightened. It writes no setting | Enable the repository; compare the entries of one setting in the replay's output with the `log: audit` stream |
| `repository.narrowed` `upstreamKeysRemoved` | Takes keys out of a remote's upstream keys, and disables it when it would verify less | Save the keys again; enable the repository |
| `repository.claims_changed` | Creates claims on a local repository (the limits of 1,000 manual and 10,000 automatic claims do not stop a replayed claim, and the replay warns about a repository above one): a broad `global` claim such as `**` makes the claimant the only source of every name of the format in every virtual repository and refuses every name at the remote repositories of the format; a manual claim, created or widened, that overlaps another repository's claim disables the claimant, whose claim stays in effect. It also makes a manual claim a reservation of owners the database holds, and takes owners from a reservation: new names under the pattern are then refused to them | Replace the claims with their reservations and owners (`PUT …/claims`, a `global` claim needs `repositories:write-config`) |
| `group.updated` with `renamedFrom` | Detaches any group from group synchronization and deletes its `oidc:*` memberships: the members the provider filled lose the group's grants until recovery | `PATCH /api/v1/groups/<name>` with `{"syncDetached": false}`; the next sign-in of each member refills the group |
| `group.members.changed`, `user.groups.synced`, `group.external_changed` | Marks any person but the local administrator external, or every member of a group: they read what is `public` and what a grant or a membership names | Clear **External user** of the person, or **Members are external** of the group |
| `user.disabled`, `user.external_changed` | Disables any user but the local administrator or marks them external, or creates an account of the entry's name and login identities, disabled and without a group: nobody signs in to it until an administrator enables it, and then the login identities of the entry do | Before enabling a created account, find its disable or its mark in the `log: audit` stream of the source; delete an account that has none. Clear **External user** |
| `settings.visibility.changed` | Sets the installation's default level to `private` and restricts the other levels to administrators | Change the visibility settings |
| `user.updated` | Removes the pending identity link of any user for any provider: the provider's login no longer takes the user over | Add the link again with `PATCH /api/v1/users/<username>` |
| `settings.auth.changed` | Lowers each token lifetime maximum, to 60 seconds at the least: new tokens live that long | Raise the maxima in the settings |
| `vulnerability.finding.*` with `block: set` | Blocks any version of a repository of the restored database, creating the finding when it is missing: the version is refused until the finding is triaged. An entry is found by its ID only when repository, package version and advisory match; a finding that a replay created takes the stronger kind and severity of every later copy (each raise has a history row), a finding restored from the backup is never raised | Triage the finding; the first complete import after a restore also reconciles it |
| `package.published`, `package.deleted` of a local NuGet repository | Takes a version number that the restored database does not hold out of use: reserves it for the bytes the entry names, or refuses it for every package (a removal, or an addition that names other bytes than another entry of the version, Q-NUGET-112); the genuine package cannot come back under that number, not even byte-identically | None: no operation removes a tombstone, the package takes a new version number |
| `proxy.global_offline_changed` | Switches the global offline switch on with any reason of up to 500 characters: every remote repository answers from its cache and `404 not_cached_offline` for the rest (R-REPO-031) | `PUT /api/v1/system/proxy-offline` with `enabled: false`, or **Offline** in Settings › Storage |
| `token.*`, `user.*`, `serviceaccount.*`, `bastion.*`, `ci.*`, `authz.*`, `endpoint.exposure.*`, `repository.disabled`, `repository.deleted` | Revokes, disables, deletes or narrows the object the entry names, if the restored database holds it | Create the token again, enable the object, restore the grant |
| `signature.anchor.removed`, `signature.anchor.updated` | Removes a trust anchor, takes certificates and keys from it, or switches it off; a shipped anchor stays switched off, and no certificate, key or looser restriction comes in from the journal | Add the anchor again, or switch it on |
| `signature.signer.blocked`, `signature.settings.changed`, `signature.release.withdrawn`, `signature.trust_root.updated` | Blocks a signer, switches the project anchors off, withdraws a release of the signature gate, or holds the public Sigstore root or npm's keys out of use until a refresh | Lift the block, switch the anchors on, grant the release again, or run the refresh |
| `file.link.revoked` | Revokes up to 1,000 links to files that the entry names by their IDs: a link opens nothing any more | Create new links; a revoked one does not come back |
| `malware.found` | Marks the bytes of any SHA-256 as infected under any signature's name: every repository that holds them refuses them | Look at the file, then release it in the malware view of the security dashboard |
| `malware.release.withdrawn` | Withdraws the release of a file the scanner had refused: it is refused again | Release the file again |
| `malware.settings.changed` | Switches **Only checked artifacts can be downloaded** on: a file without a finished check is refused | Switch it off in the malware settings |
| `signing.identity.removed`, `signing.identity.retired` | Withdraws the signing identity whose ID and certificate it names: Quader signs nothing with it any more. Retired, it loses its sealed key, and the signatures it made are not served | Install a signing identity; the sealed key of a retired one is gone from the database |
| `storage.download_links.changed` | Switches the delivery by signed links of the object store off: downloads go through Quader | Switch it on again in the storage settings |
| `npm.unpublish` | Takes a version number of a local npm repository, whether the restored database holds it or not | A stored version: delete its tarball and restore it from the trash can. A number no version holds: none, the package takes the next one |
| `npm.version.restored` | Frees a taken version number of a local npm repository when it names the integrity of its tombstone: who may publish the package can store other bytes under it | Publish the number once and unpublish it, which takes it again |
| `npm.dist_tag.set`, `npm.dist_tag.delete`, `npm.deprecate` | Points a tag of a local npm package at another version the repository serves, `latest` included, also at one the tag was moved off because it was bad; removes another tag; sets or clears a version's deprecation | Set the tag or the deprecation again |
| `package.metadata_changed` of a local repository | Marks or unmarks a version or a package the repository serves: unlisted, yanked, retired, retracted, discontinued, deprecated | Do the act again |
| `deb.coordinates.changed` | Lists a stored package file of a local Debian repository in other suites and components of its signed index, for example a package of `testing` in `stable`, or takes it out of one | Set the coordinates again (`PUT …/deb/coordinates`) |
| `artifact.deployed` of an OCI or Ollama tag | Points a tag of a local repository at another manifest the restored database holds under its name, live or in the trash can, also at one that was deleted because it was malicious. No byte comes in that the repository never held | Push the tag again; delete the image or model that came back |
| `artifact.deleted` | Moves the files it names of a local repository of any format to the trash can: the version, image or model answers 404 | Restore it from the trash can within its retention |
| `repository.signing_key.promoted`, `repository.signing_key.retired` | Withholds the signing key it names: the repository publishes no new index | Reinstate the key ([repository-signing-keys.md](repository-signing-keys.md#the-withheld-state-and-the-replay-of-a-restore)) |
| `system.backup.completed` | Makes check 8 refuse a genuine backup, or name one that never was | Compare with the run history, then `--accept-unauthenticated` |
| `system.storage.keys_destroyed` | Destroys the storage keys of a retired connection that the operator still kept, never of a configured one (Q-HA-417): what the provider still holds of it cannot be read any more | An export or a backup that holds the keys, read with the offline tool |

## What a restore trusts

A restore loads users, tokens, role bindings and the anchors that artifact signatures are checked with, so what it trusts decides who
rules the installation afterwards. It trusts a signature, not the target:

```mermaid
flowchart LR
  subgraph pod["backup pod"]
    k["signing key"]
  end
  subgraph tgt["target: everybody who may write there"]
    m["manifest.json"] --- s["manifest.sig"]
    f["table files, blob list"]
    p["pool objects"]
  end
  subgraph rest["restore Job"]
    t["trusted_keys from its own configuration"]
  end
  k -->|"Ed25519 and ML-DSA-65"| s
  s -->|"both must hold"| t
  m -->|"SHA-256 of each"| f
  f -->|"digest and size of each blob"| p
```

| Whoever writes to the target | With a signing key | Without one ([H-46](../spec/backup-and-restore.md#h-46--backup-integrity-is-not-authenticated)) |
|---|---|---|
| Adds a backup of their own | Refused as unsigned or by an unknown key: no restore, no place in retention, a finding of the verification | Taken with `--accept-unauthenticated` |
| Changes a manifest, a table file or a blob list | Refused, exit `6` for the manifest, exit `1` for a file that differs from it; a table file is read no further than the sizes the manifest names (Q-BAK-190) | A consistent change is taken |
| Moves a signed manifest to another backup's ID | Refused: the signed manifest names its own | Does not apply |
| Takes the signature away | Refused as unsigned; retention keeps the backup and its blobs | Does not apply |
| Puts a huge object in the marker's place | No command reads more than 64 KiB of it, and the command stops | The same |
| Makes many newer backups, so that retention deletes the genuine ones | They fill no place, and the pool sweep stops | Retention deletes the genuine ones |
| Names a store of their own as the source's journal in a manifest | Never read: no field is used before the signature held | The restore names the store in its warning and sends its journal request there, signed with its journal credential ([Q-BAK-1971](../spec/backup-and-restore.md#q-bak-1971--an-unauthenticated-restore-names-the-stores-it-reads-the-journal-from)) |
| Changes a pool object | Found where the restore streams, not where the store copies ([H-558](../spec/backup-and-restore.md#h-558--a-server-side-copy-into-the-blob-store-is-checked-by-size-not-by-content)) | The same |
| Deletes a backup, or offers an older one | The restore names the newer backups the journal records and whether the target holds them ([H-4765](#h-4765--a-restore-does-not-notice-removed-newer-backups-when-the-journal-lost-their-records-too)) | The same |

- **One gate.** `format.OpenManifest` ([signing.go](../../internal/backup/format/signing.go)) is the only way to a decoded manifest; it
  judges the signature over the stored bytes first. Every command reads through it (R-BAK-034).
- **Fail closed.** A restore without a trusted key refuses every backup. `--accept-unauthenticated` takes one for one run, prints a warning
  and stands in `system.restored`; the chart's value names the one backup it holds for (R-BAK-035).
- **The signing key** never leaves the backup pod's volume: a loaded key renders as `[REDACTED]`, an error names the file and not its
  content, `keygen` writes it readable by its owner only and never prints it. Quader does not refuse a key file for its mode, here as for
  its other key files: a Secret volume may be group-readable by design.
- **What an unsigned target can make a command print or read.** A foreign name appears quoted, on its own line and without terminal
  controls, and a manifest names only the files a backup writes, so no command reads a key the manifest made up
  ([Q-BAK-900](../spec/backup-and-restore.md#q-bak-900--a-foreign-name-is-quoted-where-it-is-printed-and-a-manifest-names-only-the-files-a-backup-writes)).
- **The public keys must come from the operator.** They are configuration, never read from the target.

What stays checked without a signature: formats, sizes, schema steps and the key ring before anything is written, and the target marker,
which ties a target to one installation and incarnation, so a second installation cannot write into it (`Marker.Check`, exit 4).

## What a restore does to the database

A restore runs as the schema owner (check 6 refuses any other credential) on one session connection that holds the migration lock
exclusively until it ends ([migrate_restore.go](../../internal/meta/postgres/migrate_restore.go)). Its first write is the anchor, a
schema comment `quader-restore <backup-id>`; from then on `quader migrate` refuses the database and a replica stays unready while
`system_state` holds `restore_in_progress` ([gate.go](../../internal/meta/postgres/gate.go), `CheckSchema`: the marker is read after the
schema state, because the restore commits it with the step that makes the schema servable). The load disables the user triggers and
truncates every table in one transaction ([backup_load.go](../../internal/meta/postgres/backup_load.go)), which is the reason for three
guards:

- The tables, columns and sequences of the load come from the manifest only after they were compared with the schema the embedded
  migrations built; a name that is not in the catalog never reaches a statement, and each identifier is quoted (`pgx.Identifier`).
  A forged manifest an operator accepted can therefore choose rows, not objects.
- A table file is hashed while it streams and compared with the manifest's size and SHA-256 before the load commits
  ([tablefile.go](../../internal/backup/tablefile.go)); a damaged file aborts the transaction, and an inflated one at the first byte past
  the manifest's size.
- The target is only read. The blob store gets one probe object under `_probe/` and the objects of the backup; an object that is
  already there with the right size is kept, a streamed one is hashed before it becomes visible, and one copied server-side is
  checked by size only (H-558).

The restore holds no Valkey credential, and the fix-ups give the installation a new keyspace and incarnation, so entries of the old
installation are never read ([system_state.go](../../internal/backup/fixup/system_state.go)). The incarnation also derives the keys of the
registry tokens, so every registry token in flight fails once after a restore, and a copy restored with the source's key ring refuses the
source's registry tokens ([oci-registry.md](oci-registry.md#keys)); the copy accepts the source's Quader tokens by the owner's choice
([H-2883](#h-2883--a-copy-restored-from-a-backup-accepts-the-originals-quader-tokens)).

## A restore onto existing blob stores

`--existing-blobs reuse` (`restore.existingBlobs: reuse`, R-BAK-025) lets the restore keep the objects of the old installation's buckets
([reuse.go](../../internal/backup/restore/reuse.go)). What keeps it from taking or destroying what is not its own:

- **Only this installation's locations.** A non-empty prefix passes check 5 only with a marker of the backup's installation and that
  connection, keys in the families of Quader's layout only, and fixed properties (encrypted, keyed names) that the backup's storage keys
  confirm; another installation's bucket refuses before anything is written (`TestR_BAK_025_Checks`).
- **Only objects that are the blob are kept.** Step 3 keeps a plain object by its size (with `--deep` by its SHA-256) and an encrypted one
  only when its record opens and names the key its copy row will name; anything else is written again from the pool, so a copy row never
  names a key that `storage keys destroy` may remove while objects need it (`TestR_BAK_025_KeepRules`).
- **Nothing is deleted.** The adoption walk runs the orphan sweep with deletions forced off, and the finish sets the deletion pause in its
  transaction; objects uploaded after the snapshot stay until an instance administrator resumes deletions.
- **A live writer stops it.** An object written into a reused blob family after the restore's own writing fails the restore with exit 6
  before anything of the restored installation runs there (`TestR_BAK_025_RestoreOntoAnExistingBlobStore`).
- **The old installation is shut out.** Before step 3 the restore writes its new incarnation into every connection's marker and waits
  90 s ([claim.go](../../internal/backup/restore/claim.go)). A replica of the old installation reads the change within a minute, refuses
  every write and every delete outside `_probe/`, its uploads and its journal objects included, and fails its readiness; its journal
  shipper stops with one `ERROR` line (Q-BAK-139); its next start is refused ([fence.go](../../internal/blob/fence.go),
  [startcheck.go](../../internal/blob/startcheck.go), `TestR_BAK_025_ADisplacedReplicaWritesAndDeletesNothing`,
  `TestR_BAK_025_ADisplacedReplicaShipsNoJournalEntry`). Who can write the
  marker with the runtime credential can do the same to a running installation: that stops its writes and deletions, not its reads, and
  needs no more than that credential already allows (it can delete every object).

## The version repair of a platform restore

Step 5 of the platform restore (R-HA-025) is `quader admin storage restore-versions --before <t>`: after a point-in-time restore of
PostgreSQL, the objects the old installation's collector deleted after *t* sit under delete markers in the versioned blob bucket, and the
command removes those markers so the restored rows find their objects again.

- **Its credential is its own.** Listing versions and deleting a version (`s3:ListBucketVersions`, `s3:DeleteObjectVersion`) are
  permissions the runtime credential deliberately lacks (R-HA-023). The operator passes a credential with them as `--credentials-file`
  (the file `post-restore` takes, one element per connection, [LoadCredentials](../../internal/journal/replay/open.go); each connection of
  the run uses its own element, storage.md Q-STOR-268); it reaches this one process and no role,
  and the chart renders no Job that calls the command.
- **It can delete only delete markers.** [restoreversions.go](../../internal/blob/restoreversions/restoreversions.go) deletes a version
  only when `ObjectVersion.Marker` is set, younger than *t*, on a key that `verify` found without an object and that has an object
  version below it; a key whose markers are older than *t* is left, and so is a key with nothing below its markers
  (`TestR_HA_025_RestoreVersionsRemovesTheDeleteMarkersYoungerThanTOfMissingBlobsOnly`,
  `TestR_HA_025_RestoreVersionsKeepsAMarkerWhenNoVersionIsBelow`). A wrong *t* removes markers of objects deleted legitimately between the
  wrong and the right time; the objects return and the orphan sweep collects them after the deletions resume. `--dry-run` shows the effect
  first.
- **The pause is the other half.** `quader admin maintenance resume-deletions` clears the deletion pause that the post-restore set, with the
  runtime database role; it is the step that lets the collector delete again, so it is run after the verification, and each change of the
  pause writes an audit event (`system.deletions_paused`, `system.deletions_resumed`), as does a repair that removed markers
  (`system.storage.versions_restored`) (`TestR_HA_025_ResumeDeletionsClearsThePauseOfAPostRestore`). Who may run the commands is whoever
  can run the binary with the release's configuration.
- **Resume deletions on the screen is the instance administrator's.** Every reader of Settings › Storage (`settings:read`) sees the pause,
  its reason and the restore's orphans (`GET /api/v1/system/maintenance/deletions`); ending it is `POST
  /api/v1/system/maintenance/deletions/resume`, declared for the system role `admin`, not a capability, and refused in read-only mode
  (backup-and-restore.md Q-BAK-130). It writes `system.deletions_resumed` as that administrator with the request's source
  (`TestR_HA_025_DeletionPauseOperations`, `TestR_BAK_025_RestoreOntoAnExistingBlobStore`). Both ways are refused while a replica the
  restore displaced wrote its sign of life (`_probe/predecessor-<incarnation>`) less than 10 minutes ago, and while a connection cannot
  be listed (backup-and-restore.md Q-BAK-135). A sign planted with the runtime credential holds the resume, never releases it.

## What this does not cover

The gaps of the backup itself:

- [H-46](../spec/backup-and-restore.md#h-46--backup-integrity-is-not-authenticated): backup integrity is not authenticated where no
  signing key is set (the default) and in backups written before one was; closed for every backup written with one.
- [H-4765](#h-4765--a-restore-does-not-notice-removed-newer-backups-when-the-journal-lost-their-records-too): a restore does not notice
  removed newer backups when the journal lost their records too.
- [H-4766](#h-4766--a-backup-pod-taken-over-during-its-run-signs-and-records-a-backup-of-its-own-making): a backup pod taken over during its
  run signs and records a backup of its own making.
- [H-47](../spec/backup-and-restore.md#h-47--the-backup-role-can-read-everything-and-delete-backups): the backup role can read everything and delete backups.
- [H-48](../spec/backup-and-restore.md#h-48--database-files-are-readable-to-every-reader-of-the-target-without-recipients): database files
  are readable to every reader of the target where `backup.encryption.recipients_file` is not set (the default), and in backups written
  before it was; closed for the table files of every backup written with recipients, which are post-quantum age keys and nothing else
  (Q-BAK-192).

The mechanisms of this page add:

- [H-37](../spec/ha-and-helm.md#h-37--a-database-restore-revives-revoked-credentials-and-removed-grants): a database restore revives revoked credentials and removed grants where the journal does not reach.
- [H-10](../spec/repositories-and-proxy.md#h-10--a-publish-the-shadowing-check-allows-or-cannot-see-shadows-public-packages-for-every-consumer):
  a first publish beside a remote member the replay closed is not compared with it; the change that enables the member asks for the names
  published meanwhile, for Alpine and Conda from the package lists it then reads with the member's stored settings
  ([H-4036](../spec/formats/alpine.md#h-4036--a-name-the-upstream-lists-only-in-a-directory-quader-does-not-ask-for-is-not-found-by-the-shadowing-check),
  [H-4110](../spec/formats/conda.md#h-4110--a-name-the-upstream-lists-only-in-a-subdir-quader-does-not-ask-for-is-not-found-by-the-shadowing-check));
  the change that enables a virtual repository the replay disabled asks for every name its local members hold in front of its remote members
  ([Q-REPO-8390](../spec/repositories-and-proxy.md#q-repo-8390--a-virtual-repository-that-is-switched-on-is-asked-about-as-one-created-with-its-members)).
- [H-50](../spec/formats/nuget.md#h-50--a-restore-revives-nuget-versions-deleted-after-the-backups-snapshot-and-can-free-lost-version-numbers): a restore that misses the journal's entry serves a deleted NuGet version again and frees a lost version number.
- [H-51](../spec/formats/npm.md#h-51--a-restore-loses-the-npm-versions-newer-than-the-backup-and-the-acts-its-journal-does-not-hold): a restore loses the npm versions newer than the backup and the acts its journal does not hold.
- [H-553](../spec/backup-and-restore.md#h-553--a-journal-object-can-be-overwritten-with-the-runtime-credential): a journal object can be overwritten or deleted with the runtime credential; a forged one is never replayed.
- [H-4749](../spec/ha-and-helm.md#h-4749--an-entry-of-a-copy-with-the-same-installation-id-is-replayed): an entry of a copy with the same installation ID is replayed.
- [H-4750](../spec/ha-and-helm.md#h-4750--after-a-restore-the-status-of-a-key-does-not-know-the-entries-signed-after-the-restore-point): after a restore the status of a key does not know the entries signed after the restore point.
- [H-4751](#h-4751--whoever-holds-the-key-ring-can-sign-an-entry-that-a-later-restore-applies): whoever holds the key ring can sign an entry that a later restore applies.
- [H-554](../spec/backup-and-restore.md#h-554--a-compromised-backup-pod-can-hold-garbage-collection): a compromised backup pod can hold garbage collection.
- [H-564](../spec/ha-and-helm.md#h-564--the-base-backup-alerts-are-tested-as-rules-on-a-metric-of-the-backup-tool-and-nothing-shows-that-a-restore-works): the alerts on base backups are tested as rules on a metric of the backup tool, and nothing shows that a restore works.
- [H-555](../spec/backup-and-restore.md#h-555--the-run-history-is-only-as-trustworthy-as-the-backup-role): the run history is only as trustworthy as the backup role. Narrowed by the scheduled verification (Q-BAK-85), which checks the newest backup in the target and records it where the backup login cannot write; still open: a consistent fake backup passes it when the backup pod itself signed it (H-4766), or anybody who writes to the target where no signing key is set (H-46), an installation without `database.backup_role` lets the backup write the record too, and between two verifications the run table alone speaks.
- [H-556](../spec/backup-and-restore.md#h-556--adopting-a-target-and-writing-its-marker-are-not-atomic-on-a-store-without-conditional-writes): adopting a target and writing its marker are not atomic on a store without conditional writes.
- [H-558](../spec/backup-and-restore.md#h-558--a-server-side-copy-into-the-blob-store-is-checked-by-size-not-by-content): a server-side copy into the blob store is checked by size, not by content.
- [H-1284](#h-1284--an-entry-only-a-connection-that-cannot-be-listed-holds-is-not-replayed): an entry only a connection that cannot be listed holds is not replayed.
- [H-568](../spec/backup-and-restore.md#h-568--the-restore-across-releases-and-across-postgresql-major-versions-is-not-run-by-the-drill): the restore across releases and across PostgreSQL major versions is not run by the drill.
- [H-2883](#h-2883--a-copy-restored-from-a-backup-accepts-the-originals-quader-tokens): a copy restored from a backup accepts the
  original's Quader tokens.
- [H-4698](#h-4698--a-replayed-entry-that-queues-an-undeclared-kind-outside-a-formats-code-stops-the-replay): a replayed entry that queues
  an undeclared kind outside a format's code stops the replay.
- [H-5278](#h-5278--a-mark-on-a-version-that-the-restored-repository-does-not-serve-is-not-repeated): a mark on a version that the
  restored repository does not serve is not repeated.

### H-4765 · A restore does not notice removed newer backups when the journal lost their records too

Component: the records of completed backups in the revocation journal (R-BAK-020 check 8) and the target. Subject: how far back a restore
goes. The signature says who made a backup, not that it is the newest. The restore names newer backups from the journal's records, which lie
under other credentials than the target. Whoever may delete in both removes backup and record. **Live** in every installation whose journal
bucket keeps no versions; also for a restore with `--skip-revocation-journal`, which reads no record, with `--without-journal-key` for the
records that key signed, and for a backup whose record was not written or not shipped before the installation was lost. What bounds it: `QuaderBackupTargetBehind` fires while the installation lives (R-BAK-014), and
with versioning and the journal's own read credential a deleted record is still read (R-HA-054). What makes it real: one person holds delete
rights on both buckets. The warning does not stop a restore.

Mitigation: Object Lock on the target (R-BAK-015), versioning on the journal's bucket, separate credentials, and the audit log stream, which
names every completed backup.

### H-4766 · A backup pod taken over during its run signs and records a backup of its own making

Component: the backup pod, which holds the signing key, the target's writer credential, read access to the whole database and the database
role that records a completed backup. Subject: every principal a later restore creates. Whoever takes over the pod during a run, or holds the
signing key, the writer credential and the database role together, can write a backup that verifies and has a matching record. With the key
and the writer credential alone the forged backup has no record or another one: the restore warns or refuses (R-BAK-020 check 8). With the
database role alone somebody can record a false digest, so that a genuine backup is refused until `--accept-unauthenticated`. **Dormant until
a restore takes such a backup.** A backup of a stolen key verifies until the key leaves `trusted_keys`.

Mitigation: restrict `get` on Secrets in the namespace. After an intrusion make a new key (`quader backup keygen`), exchange the Secret and
the element of `trusted_keys`, change the role's password, and take a backup. An older backup then needs `--accept-unauthenticated`. Its
record says that the journal holds this manifest, which whoever held the pod could write as well: take a backup completed before the
intrusion began, by the audit log stream.

### H-4751 · Whoever holds the key ring can sign an entry that a later restore applies

Component: the signature of the journal's entries ([Q-HA-588](../spec/ha-and-helm.md#q-ha-588--an-object-of-the-revocation-journal-is-the-signed-text-of-its-entry)). Subject: the accounts, tokens, repositories, tags, version numbers and signing keys
of the restored database. Every replica holds the key ring and the runtime S3 credential, so whoever took over a running pod can sign an entry and store
it. What it can do is [the table above](#what-a-wrong-entry-can-do-and-how-an-administrator-recovers): it denies, narrows or withholds, and it grants no permission. An account it creates stays disabled until an
administrator enables it. One entry keeps something open:
a `repository.narrowed` dated after a genuine one decides for the setting both name
([Q-REPO-61150](../spec/repositories-and-proxy.md#q-repo-61150--a-setting-tightened-after-the-backup-disables-its-repository-after-a-restore-until-an-administrator-has-looked-at-it)),
so a repository can keep the restored value of a setting that was tightened since the backup. The same intruder
can do more at once with the pod's database login. What the journal adds is the time: the entry acts at the next restore, and it may
name a time after the intrusion ended. **Dormant until a restore replays such an entry.**

Mitigation after an intrusion: rotate the key ring. From then on every replica signs with the new key, so an object that names the old key
(`keyId`, readable in every object) and lies under a later day is the intruder's: delete it. Compare the entries of the intrusion's own days with the
`log: audit` stream before the next restore.

### H-1284 · An entry only a connection that cannot be listed holds is not replayed

Component: the replay of the revocation journal over several connections (storage.md R-STOR-059,
[Q-STOR-271](../spec/storage.md#q-stor-271--a-replay-goes-on-without-a-connection-that-cannot-be-listed-and-fails-when-none-can),
[reader.go](../../internal/journal/replay/reader.go)). Subject: an access removal made after the restore point. The shipper keeps an outbox
row until every connection without drain holds its object, so an entry lies on one connection alone only while the others did not take it
(an outage of each of them). A restore or a post-restore that cannot list that one connection then replays the others, which lack the
entry, and the removal is undone (H-37); the output's unreadable line names the connection that could not be listed, and nothing else
does. Live only in the window of such an outage followed by a restore that cannot reach the connection that took the entry; dormant with
one connection, where a journal that cannot be listed fails the replay as before. Mitigation: read the unreadable lines of the replay, and
replay again with a credential that lists the missing connection (`--journal-credentials-file`), or review the audit trail of the source
for the removals of that window.

### H-2883 · A copy restored from a backup accepts the original's Quader tokens

Stage: the token check of the authentication stage ([stage.go](../../internal/auth/stage.go), `token.Service`) on an installation restored
from a backup ([R-BAK-021](../spec/backup-and-restore.md#r-bak-021--restore-procedure)). Subject: every Quader token of the source whose row
the backup holds and that no revocation before the snapshot or replayed from the journal ended: personal, service-account, CI and Bastion
tokens. The copy authenticates them as the source does, within its own grants, and a Bastion of the source connects to it. Registry tokens
do not cross ([Q-OCI-282](../spec/formats/oci.md#q-oci-282--a-registry-token-is-bound-to-the-installations-incarnation)), and sessions do
not come with a backup ([R-BAK-004](../spec/backup-and-restore.md#r-bak-004--table-registry-and-export-classes)).

This is the accepted rest of the owner's choice that a copy keeps its source's tokens, so that a disaster-recovery copy takes over its
clients ([Q-BAK-136](../spec/backup-and-restore.md#q-bak-136--a-copy-restored-from-a-backup-keeps-the-sources-quader-tokens)). Live where
a copy runs beside its source and the source's callers reach it (a staging copy, a test of the backup); dormant where the source is
restored in its own place. What makes it real: a token that leaked at the source, used against a copy guarded less well, or a token
revoked at the source after the restore. The copy's operator ends them there: **Revoke selected** on the Tokens screen for personal,
service-account and CI tokens, **Invalidate** on each Bastion card for a Bastion token, and a declared Bastion token by leaving it out of
the copy's `bastions.declared`, whose migration then revokes it ([declared.go](../../internal/bastionmain/declared.go)).

### H-4698 · A replayed entry that queues an undeclared kind outside a format's code stops the replay

Stage: the replay of `quader backup restore` and `quader admin post-restore`, whose handlers and the hooks they run queue follow-up work
through `jobs.DeclaredQueue` ([queue.go](../../internal/jobs/queue.go)). Subject: a job kind that no package declares. Dormant: on
2026-12-22 no replayed entry reaches one. The architecture test holds a format's code (`internal/formats`, `internal/formatdata`) to
declared kinds ([Q-ARCH-1513](../spec/architecture.md#q-arch-1513--every-job-kind-a-formats-code-enqueues-is-declared)); the item store's
own kinds (`items-delete`, `items-copy`, `items-move`, `trash-restore`, `trash-purge`), the signature fetch and the repository service's
hooks are outside it. What makes it real: a change that lets a replayed entry queue one of them. The entry then fails with
`ErrUnknownKind` and the replay stops there, also when it runs again; the operator gets past it only by skipping the journal, which leaves
every later revocation undone
([H-37](../spec/ha-and-helm.md#h-37--a-database-restore-revives-revoked-credentials-and-removed-grants)). A handler that writes its
job with `jobs.EnqueueTx` cannot cause it: that call takes only a declared kind.

### H-5278 · A mark on a version that the restored repository does not serve is not repeated

Stage: a restore with its replay (R-HA-054). Subject: a version that lies in the trash can at the restore point, or that reached its
repository after it, and was yanked, retired, retracted, unlisted or deprecated since. **Live** at every restore. The entry is reported
`subject unknown`; a version restored from the trash can afterwards is as it was at the backup.

Mitigation: repeat the act after restoring the version. The replay's output names the repository, the package and the version of each such entry.
