# Protect the backups

Sign the backups, so that nobody else decides what a restore loads, and encrypt their database files, so that nobody else reads them.

```mermaid
flowchart LR
  accTitle: What a signature protects
  accDescr: The backup Job signs each backup with a key that it alone holds and writes it to the target bucket. Whoever else can write to the target can put a forged backup there. The restore, the verification and the retention hold every backup to the public keys of the configuration, take the signed one and refuse the forged one.
  K["signing key<br/>backup pod only"] --> B["backup Job"]
  B -->|signed backup| T[("target bucket")]
  X["anybody else who may<br/>write to the target"] -->|forged backup| T
  T --> R["restore, verification,<br/>retention"]
  P["public keys<br/>Helm values"] -->|"refuse what they<br/>did not sign"| R
```

| Without | Whoever can | Can |
|---|---|---|
| A signing key | write to the target | decide which users, tokens and permissions a restore loads |
| Age recipients | read the target | read the database |

## Sign the backups

```shell
# example: writes signing.key and prints the public key, one long line
docker run --rm -u "$(id -u)" -v "$PWD:/key" -w /key \
  guidedtraffic/quader:v<version> backup keygen signing.key
kubectl -n quader create secret generic quader-backup-signing \
  --from-file=signing.key
```

```yaml
backup:
  signing:
    existingSecret: quader-backup-signing   # example: the backup pod alone mounts it
config:
  backup:
    signing:
      trusted_keys:
        - quader-backup-public-key-v1:…     # the printed line
```

- Keep the public key beside the copy of the key ring: a new installation needs it to restore. `backup keygen --public signing.key` prints
  it again.
- Delete `signing.key` from your machine. A lost one is replaced by a new one.
- To change the key, add the new public key to the list and exchange the Secret. Take the old one off once no backup it signed is left.

## A backup no trusted key signed

A restore refuses it, and the retention neither counts nor deletes it. Backups made before you set the key are among them.

| Where | What you see |
|---|---|
| The next backup | It ends **with warnings** and names the backup; unused blobs stay in the target until it is gone |
| The verification | The finding **Not signed with a trusted key** |
| `quader backup list` | The state `refused` with the reason |
| **System status › Backups** | Below **Stored backups**, with the reason |

Find out who wrote it, then remove it with `quader backup delete <id>`, your own older ones once a signed backup is there.

### Restore it all the same

A backup made without a key, or one whose public key is lost, is restored only when you say so for that one backup:

```shell
# example: the ID of restore.backupId once more
  --set restore.acceptUnauthenticated=20261028T020000Z-7f3a
```

> [!WARNING]
> Whoever can write to the target then decides what is loaded. Compare the backup's ID and time with the runs of the old installation or
> its log stream `audit` first, and look through the administrators and tokens afterwards.

The Job's log names the stores the revocation journal is read from, as the backup names them: one you do not know means a forged backup.
The audit event `system.restored` records the acceptance. The restore still prints when the journal
[records the backup with another manifest](#what-the-restore-knows-of-the-backup): then choose another one.

## What the restore knows of the backup

The revocation journal records every completed backup. A restore, also one with `--check`, compares the chosen backup with its record
before anything is written. The log says one of the first three lines, and the fourth when there are newer backups:

| Line | Do |
|---|---|
| **is recorded … with this manifest** | Nothing more where the signature verified. Without a verified signature it says only that the installation's database recorded this manifest: compare its ID and time with the runs |
| **is not recorded** | Compare its ID and time with the runs or the log stream `audit`: the journal lost its record or never got one, or somebody else wrote it |
| **with another manifest**, exit `6`; a `WARNING` line where the backup was accepted without a signature | Choose another backup: this one was changed, or somebody else wrote it. [Accept it](#restore-it-all-the-same) only when you know why |
| **newer backups were completed** | Restore the newest unless you want an older one. If the target does not hold it, find out who deleted it |

With `restore.skipRevocationJournal: true` it compares nothing.

## Watch PostgreSQL's base backups

[Recovery to a point in time](backup-and-restore.md#restore-to-a-point-in-time) needs PostgreSQL's base backups, which Quader cannot see.
With `config.backup.recovery_window` declared, three alerts read the backup tool's metrics:

| Alert | Fires when |
|---|---|
| `QuaderDatabaseBaseBackupStale` | The newest base backup is older than the window, or none exists |
| `QuaderDatabaseRecoveryWindowShort` | The oldest point you can recover to moved inside the window |
| `QuaderDatabaseBaseBackupUnwatched` | One of the two metrics is missing; the label `value` names the chart value that reads it |

- Let your Prometheus scrape the PostgreSQL pods: the defaults read CloudNativePG's Barman Cloud plugin. For another tool, set
  `metrics.prometheusRule.baseBackupTimestamp` and `metrics.prometheusRule.firstRecoverabilityPoint`.
- Set the backup tool's retention to at least `recovery_window`. The documentation of the Barman Cloud plugin (v0.15.1) says that the
  newest base backup from before the retention's start is kept. If `QuaderDatabaseRecoveryWindowShort` still fires, make the retention
  longer by one interval of the base backups.
- After a recovery into a cluster of the same name, `QuaderDatabaseRecoveryWindowShort` fires for up to eight days and ends by itself.
- `QuaderDatabaseRecoveryWindowShort` ends eight days after the point last moved, also while the point is still inside the window: act while
  it fires.
- None of the three checks that a restore works.

## Encrypt the database files

With age recipients, every later table file is encrypted; the backup pod holds only the public keys. The manifest, the blob digests, the
blobs and older backups stay readable. Quader takes only age's post-quantum keys, which `age-keygen` makes with `-pq` from age 1.3 on
(`age-keygen --version`); a key that begins with `age1` but not with `age1pq1` is refused.

```shell
# example: the key pair, once, on a machine of yours
age-keygen -pq -o quader-backup-identity.txt
# prints: Public key: age1pq1t2avuw5tg7w9v…   1,959 characters; copy all of them
age-keygen -y quader-backup-identity.txt
# prints the public key once more
```

```yaml
backup:
  encryption:
    recipients:   # example; or existingConfigMap or existingSecret with the key recipients.txt
      - age1pq1t2avuw5tg7w9v…   # the whole key
```

Escrow the identity beside the key ring, never in the cluster or the target: without it these backups are lost.
