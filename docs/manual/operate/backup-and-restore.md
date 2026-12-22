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

The chart and the commands refuse a connection's bucket as the target. Prefer another account, with Object Lock of at least `keep_last` times `expected_interval`.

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

![The Backups tab: the last success, the verification and the newest runs](../shots/backups.light.webp)

The read-only tab shows the last success (**Overdue** past 1.5 expected intervals), the **Last failure**, the **Run in progress**, the
**Runs** and the **Stored backups**. **Start a backup now** gives the `kubectl` command; one backup runs at a time. A drain ends a run as
**Interrupted**; the Job retries it.

**Verification** shows the newest check of the target, **Verifications** each with its findings.

## Check that a backup restores

The CronJob `quader-backup-verify` checks the newest backup daily at 07:00, without a key, recording where
the backup's login cannot write. Give it a read-only key with `secrets.backupTargetReader`. Alerts report its findings
([runbook](runbook.md)). A deep check by hand:

```shell
# example: verify the newest backup, deep
kubectl -n quader create job quader-verify-deep \
    --from=cronjob/quader-backup-verify --dry-run=client -o json \
  | jq '.spec.template.spec.containers[0].args =
        ["backup", "verify", "--latest", "--deep"]' \
  | kubectl -n quader create -f -
kubectl -n quader logs -f job/quader-verify-deep
```

`--deep` hashes every blob object, `--key-ring <dir>` decrypts encrypted ones. Findings exit `5`; the next backup copies each damaged
blob again, or names it. Only a restore into a
second namespace proves the installation comes back. `backup list` and `backup delete <id>` run as Jobs from `quader-backup`. A
backup is complete when `<prefix>/backups/<id>/manifest.json` exists.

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
| Journal | A source connection's journal can be listed, [no key of it is missing](key-ring.md#a-restore-stops-for-a-missing-key), or `restore.skipRevocationJournal: true` |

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
- Tokens newer than the snapshot answer `401`, older ones work: on a copy the source's callers reach, revoke them
  ([Tokens](../administer/tokens.md#the-tokens-screen), Bastion cards); packages published after it are gone; everyone signs in again.
- Read the [journal replay's output](#access-removed-after-the-restore-point). Upstream, storage, format settings and signing keys are
  the snapshot's ([Known limitations](limitations.md#backup-and-restore)): repeat every `*.signing_key.promoted` audited since.
- NuGet numbers published since stay reserved; files deleted since, container images and Ollama models too, are in the
  [trash can](../use/trash-can.md).

### Only the database was lost

With the old installation stopped, `--set restore.existingBlobs=reuse` keeps the objects,
[pauses deletions](storage.md#deletions-paused) and [fences the old one](monitor.md#readiness-checks).

## Restore to a point in time

This needs PostgreSQL archived to a bucket other than the connections', and each connection's bucket versioned or a
`storage.gc.grace_period` that covers the window. Declare `config.backup.recovery_window` and `object_versioning`: with neither, Quader
does not start. The daily task `backup-check` checks both (`QuaderBackupCheckFailed`).

1. Upgrade with `postRestore.hold=true` and every role and pool at zero, delete running backup Jobs, wait 30 seconds.
2. Recover PostgreSQL into a new cluster at *t* (CloudNativePG: `bootstrap.recovery` with `recoveryTarget.targetTime`).
3. Still on hold, upgrade with the new `config.database.host`, `postRestore.enabled=true` and `postRestore.restoredTo=<t>`. Its Job ends
   sessions, verifies blobs, replays the journal from *t*, pauses deletions and queues builds of the Debian, RPM and Alpine indexes.
4. If it reported missing blobs, `quader admin storage restore-versions --before <t>` removes the newer delete markers.
5. Upgrade with the normal values and the new database host. Backups exit `4` until `backup.adoptTarget: true` is set once; `apt` and
   `apk` 2 may meet a 404 until an index is built.
6. Verify, then resume deletions:

```shell
# example: a worker pod holds the release's configuration
kubectl -n quader exec deploy/quader-worker -- \
  quader admin maintenance resume-deletions
```

## Access removed after the restore point

Both restores replay the **revocation journal** (`_journal/revocations/` in the buckets): revoked tokens, disabled accounts, removed
memberships, bindings, narrowed policies and removed files stay removed. The replay never grants access or deletes.
The last upgrade applies the Helm values again: restore with them in force.

| Line | Means | Do |
|---|---|---|
| `applied`, `already in effect`, `subject unknown` | The removal holds | Nothing |
| `skipped` | An update that only added access, or a removal not replayed | Grant it or repeat the removal |
| `suspended` | Applying it could widen access: the object is disabled | Correct it and enable it ([After a restore](../administer/repositories.md#after-a-restore)) |
| `unreadable` | The object could not be read | Repeat that removal |
| `refused` | [Not written by Quader](key-ring.md#objects-quader-did-not-write), not applied | Find out who did |

Entries not shipped (`QuaderRevocationJournalBacklog`), set aside (`QuaderRevocationJournalQuarantined`) or lost with the buckets
are not replayed: repeat them from the log stream `audit`.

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
