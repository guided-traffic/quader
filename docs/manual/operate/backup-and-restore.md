# Backup and restore

Back Quader up into a bucket of its own, verify the backups, and restore the whole installation from one or to a point in time.

```mermaid
flowchart TD
  accTitle: Backup and restore
  accDescr: The backup Job copies the database snapshot and every blob it references into a target bucket of its own. A restore loads a backup into a new, empty installation; a point-in-time restore recovers PostgreSQL through the platform. Both replay the revocation journal, which lies in the buckets of the object-store connections.
  DB[("PostgreSQL")] -->|snapshot| B["backup Job (CronJob)"]
  S[("object-store connections")] -->|referenced blobs| B
  B --> T[("target bucket: backups")]
  T -->|"restore Job"| N["new, empty installation"]
  P["platform archive of PostgreSQL"] -->|"point-in-time recovery"| N
  J["revocation journal in the connections' buckets"] -->|replay| N
```

| Layer | Protects | At worst you lose |
|---|---|---|
| Quader's backup | One database snapshot and every blob it references | Everything since the last backup, by default a day |
| Your platform's recovery | PostgreSQL to a chosen time (archiving); deleted blobs (bucket versioning) | Minutes |
| What you keep yourself | The stored-secret keys (`secrets.encryption`), the export of the storage keys, the backups' age identity, your Helm values and Secrets | Every sealed secret, encrypted blob or encrypted backup whose key is lost |

A restore brings back the whole installation, never one package. A backup holds no Valkey data, keys, Secrets, sessions or uploads in
progress, nor audit events after its snapshot (they are in the log stream `audit`).

## Set up the backup

```yaml
backup:
  enabled: true                # default: false; CronJob <fullname>-backup
  schedule: "0 2 * * *"        # default
config:
  backup:
    target:
      bucket: quader-backups   # example: required, a bucket of its own
    retention:
      keep_last: 7             # default
    expected_interval: 24h     # default: for Overdue and QuaderBackupStale
```

The target needs a bucket of its own: the orphan sweep would delete backups in a connection's; the chart and the commands
refuse one. Prefer another account, with Object Lock of at least `keep_last` times `expected_interval`.

| The backup pod reaches | With |
|---|---|
| The target | The ServiceAccount's workload identity, or `secrets.backupTarget` |
| The connections' blobs | Their credentials, or for a static one its read-only `backupSource` in `secrets.storageConnections` |
| PostgreSQL | `secrets.databaseBackup`, else `secrets.database` with a warning |

> [!WARNING]
> Keep a copy of `secrets.encryption` and the export of the storage keys (`quader admin storage keys export`) outside the cluster and
> away from the target. A restore stops when the key ring cannot open the backup, and without the key ring every encrypted blob is lost.

Every value: [`backup` keys](../reference/configuration.md#backup), [Helm values](../reference/helm-values.md#chart-quader).

### Encrypt the database files

Without age recipients, whoever reads the target reads the database. With them, every later table file is encrypted; the backup pod
holds only the public keys. The manifest, the blob digests, the blobs and older backups stay readable.

```shell
# example: the key pair, once, on a machine of yours
age-keygen -o quader-backup-identity.txt
# prints: Public key: age1ql3z7hjy54pw3hyww5ayyfg7zqgvc7w3j2elw8zmrj2kg5sfn9aqmcac8p
```

```yaml
backup:
  encryption:
    recipients:   # example; or existingConfigMap or existingSecret with the key recipients.txt
      - age1ql3z7hjy54pw3hyww5ayyfg7zqgvc7w3j2elw8zmrj2kg5sfn9aqmcac8p
```

Escrow the identity beside the key ring, never in the cluster or the target: without it these backups are lost.

## The Backups tab

**Who:** holders of `settings:read`
**Where:** **Admin area › System › System status › Backups**

![The Backups tab: the last success and the newest runs](../shots/backups.light.png)

The read-only tab shows the last success, **Overdue** past 1.5 times the expected interval, or **No backup yet**; then the
**Last failure**, the **Run in progress** with its phase, the **Runs**, and the **Stored backups** the newest run found. **Start a backup now** gives the `kubectl` command; one backup runs at a time. A drain ends a run as
**Interrupted**; the Job retries it.

## Check that a backup restores

The CronJob `quader-backup-verify` checks the newest backup in the target every day at 07:00 (`backup.verify.schedule`), without a
key: the manifest, the table files and that every blob object exists at its size. It picks the backup from the target itself, not
from the run record, and records what it found where the backup's own login cannot write, so a backup cannot claim a success the
target does not hold. Give it a read-only key with `secrets.backupTargetReader` (the restore Job uses it too), or a read-only role
through `backup.verify.serviceAccount.annotations`.

| Alert | Fires when |
|---|---|
| `QuaderBackupVerifyFindings` | the newest verification found missing or damaged objects, or no complete backup at all |
| `QuaderBackupTargetBehind` | the newest backup in the target was older than 1.5 times `config.backup.expected_interval` when it was verified |
| `QuaderBackupVerifyStale` | no verification within 1.5 times `config.backup.verify_expected_interval` (24h) |

Verify by hand from the same CronJob, deep if you like:

```shell
# example: verify the newest backup now
kubectl -n quader create job quader-verify-now --from=cronjob/quader-backup-verify
# example: verify the newest backup, deep
kubectl -n quader create job quader-verify-deep \
    --from=cronjob/quader-backup-verify --dry-run=client -o json \
  | jq '.spec.template.spec.containers[0].args =
        ["backup", "verify", "--latest", "--deep"]' \
  | kubectl -n quader create -f -
kubectl -n quader logs -f job/quader-verify-deep
```

`--deep` downloads and hashes every blob object, and `--key-ring <dir>` decrypts encrypted ones. Findings exit `5`; the next backup
copies each damaged blob again, or names it in its warnings. With the single database login (no `database.backup_role`) the backup
could write the record too; give the backup a login of its own. Only a restore into a second namespace proves the installation comes
back. `backup list` and `backup delete <id>` run as Jobs from `quader-backup`. A backup is complete when
`<prefix>/backups/<id>/manifest.json` exists.

## Restore a backup

A restore goes into a new installation with an empty schema and prefixes, and applies the migrations and the revocation journal
itself. It checks first and exits `6` naming the first check that fails:

| Check | Holds when |
|---|---|
| Backup | The manifest and every file it names are in the target |
| Version | The image embeds the backup's migrations unchanged: restore with the version `quader backup list` shows |
| Keys | `secrets.encryption` opens every key and storage key the backup needs; `restore.identity.existingSecret` holds an encrypted backup's identity |
| Database | The schema exists, is empty and owned by the login; the server and database [fit](installation.md#the-database) |
| Object store | Every connection's prefix is empty and reachable; the blobs go to the first connection without `drain: true` |
| Journal | A source connection's journal can be listed, or `restore.skipRevocationJournal: true` |

Suspend a still running old installation's backup (`backup.suspend: true`) and stop it before the switch.

```shell
# example: the backup ID; every role at zero; the identity only for an encrypted backup
kubectl -n quader create secret generic quader-backup-identity \
  --from-file=identity.txt=quader-backup-identity.txt
helm install quader quader/quader -n quader -f values.yaml \
  --version <version> \
  --set api.replicaCount=0 --set api.autoscaling.enabled=false \
  --set packages.replicaCount=0 \
  --set packages.autoscaling.enabled=false \
  --set worker.replicaCount=0 --set worker.autoscaling.enabled=false \
  --set restore.enabled=true \
  --set restore.backupId=20261028T020000Z-7f3a \
  --set restore.identity.existingSecret=quader-backup-identity
kubectl -n quader wait --for=condition=complete job/quader-restore \
  --timeout=24h
# the normal values start the roles
helm upgrade quader quader/quader -n quader -f values.yaml \
  --version <version>
```

Set the same zero on every pool. An interrupted restore resumes in the Job's next pod; `restore.extraArgs: [--check]` only checks.
After an exit that is not retried, fix the cause, delete the Job and repeat the install as `helm upgrade`: it resumes.

| Exit | Means |
|---|---|
| `0`, `1` | Success (also with warnings); failed, see the log |
| `2`, `3`, `4` | Usage error; another run writes the target; the target belongs to another installation |
| `5`, `6` | Findings; a restore precondition |
| `75` | Temporary, retried |

### After the restore

- The first backup into the old target exits `4`: set `backup.adoptTarget: true` once, or use a new target.
- Tokens created after the snapshot answer `401`; packages published after it are gone; everyone signs in again.
- Read the journal replay's output ([below](#access-removed-after-the-restore-point)). Repositories' upstream, storage and format
  settings come back as at the snapshot ([Known limitations](limitations.md#backup-and-restore)).
- NuGet versions deleted after the snapshot are back as `revived`; a number published after it stays reserved for its bytes.
- OCI images deleted after it stay withheld, layers too, until reinstated.

## Restore to a point in time

This needs PostgreSQL archived to a bucket other than the connections', and each connection's bucket versioned (or a
`storage.gc.grace_period` that covers the window). Declare the window as `config.backup.recovery_window` and `object_versioning`: a
window longer than the grace period without versioning stops the start. The daily task `backup-check` (`quader admin backup check`) reports the archive and the versioning; a failure fires
`QuaderBackupCheckFailed`.

1. Upgrade with `postRestore.hold=true` and every role and pool at zero, delete running backup Jobs, and wait 30 seconds.
2. Recover PostgreSQL into a new cluster at the time *t* (with CloudNativePG, `bootstrap.recovery` with `recoveryTarget.targetTime`).
3. Upgrade again, still on hold, with the new `config.database.host`, `postRestore.enabled=true` and `postRestore.restoredTo=<t>`. Its
   Job ends sessions, gives the installation a new keyspace, verifies every blob, replays the journal from *t* and pauses deletions.
4. If it reported missing blobs and the buckets are versioned, `quader admin storage restore-versions --before <t>` removes the newer
   delete markers.
5. Upgrade with the normal values, which keep the new database host.
6. Verify, then resume deletions:

```shell
# example: a worker pod holds the release's configuration
kubectl -n quader exec deploy/quader-worker -- \
  quader admin maintenance resume-deletions
```

## Access removed after the restore point

Both restores replay the **revocation journal** (`_journal/revocations/` in the connections' buckets), so revoked tokens, disabled
accounts, removed memberships, bindings and narrowed policies stay removed. The replay never grants access and deletes nothing.
The last upgrade applies the Helm values again: restore with them in force.

| Line | Means | Do |
|---|---|---|
| `applied`, `already in effect`, `subject unknown` | The removal holds | Nothing |
| `skipped` | An update that only added access | Grant it again if it should exist |
| `suspended` | Applying it could widen access: the object is disabled | Correct it and enable it ([After a restore](../administer/repositories.md#after-a-restore)) |
| `revived` | A deleted NuGet version is present | Delete it again |
| `unreadable` | A journal object could not be read | Repeat that removal by hand |

Entries not yet shipped (`QuaderRevocationJournalBacklog`), set aside (`QuaderRevocationJournalQuarantined`), or lost with the buckets
are not replayed: repeat those removals from the log stream `audit`.

## Read an encrypted bucket without Quader

With the export of the storage keys, the key ring's files and read access to the bucket, `quader admin storage offline` reads an
encrypted connection from any machine, without a database:

```shell
# example: one line per object, one blob by its SHA-256, a whole copy
quader admin storage offline list --connection-file archive.yaml \
  --keys quader-storage-keys.json --key-ring keyring/
quader admin storage offline get <sha256> --out artifact.tgz \
  --connection-file archive.yaml \
  --keys quader-storage-keys.json --key-ring keyring/
quader admin storage offline pull --connection-file archive.yaml \
  --to archive-copy/
```

`archive.yaml` is the connection's element of `config.storage.connections`. Copy an encrypted bucket only with `pull` or a tool that keeps
object metadata: each object's key is there.
