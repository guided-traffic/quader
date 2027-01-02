# The key ring

The key ring seals the secrets stored in PostgreSQL and signs the revocation journal, which a restore repeats.

- **Who:** whoever runs the Helm release; the status needs `settings:read`
- **Where:** `secrets.encryption` of the Helm values; **Admin area › System › System status**, **Stored-secret keys**; `quader admin secrets status`

```mermaid
flowchart LR
  accTitle: What the key ring does
  accDescr: The active key of the key ring seals the secrets stored in PostgreSQL and signs the entries of the revocation journal in the bucket. A restore checks each entry with the key that signed it and applies only those that Quader signed.
  K["key ring<br/>active key · older keys"] -->|"active key seals"| P[("PostgreSQL<br/>stored secrets")]
  K -->|"active key signs"| J[("bucket<br/>revocation journal")]
  J --> R["restore"]
  K -->|"the key that signed checks"| R
```

| A key | Is needed for | Until |
|---|---|---|
| The active one, first in `secrets.encryption.keys` | Every new secret and journal entry | You rotate |
| An older one | The secrets sealed under it | **Re-encrypt now** has moved them: **Sealed values** is 0 |
| | The journal entries it signed | You will not restore to a point in time before the one in its row (**Needed for a restore to a point in time before …**, `JOURNAL ENTRIES UNTIL`) |
| | The restore of a backup, which asks for every key Quader ever used | For good, in your copy outside the cluster |

> [!WARNING]
> Keep a copy of every key file outside the cluster, the retired ones too. A lost key cannot be generated again.

## Rotate the key ring

Steps 1, 2 and 4 each take a `helm upgrade`; the status shows the result of every step.

1. Create a key as [at the installation](installation.md#create-the-secrets) and add its file to the Secret and to the *end* of
   `secrets.encryption.keys`.
2. When every replica lists the new key ID, move it to the front. New secrets and journal entries use it from then on. A client that may
   read only some packages of a Conda, CRAN or RubyGems repository may download its indexes once more.
3. Choose **Re-encrypt now**.
4. When its secrets have moved and no such restore is possible any more, remove the old key from the list, then from the Secret.

## Objects Quader did not write

A restore applies only journal entries that the key ring signed. Whoever holds just the bucket's credential can therefore plant nothing, but
can still overwrite or delete an entry. The restore lists each foreign object, and the last line of its output warns:

```text
refused "_journal/revocations/2026/10/28/0192f0c4-….json": signature_mismatch: the key 2026-10 did not sign it
WARNING: 1 object of the revocation journal not written by this installation (1 signature_mismatch), not applied: …
```

1. Treat it as an intrusion and replace the bucket's credential.
2. When the warning says that no signed entry was found, a removal may be missing: compare the time since the restore point with the log
   stream `audit` and repeat it.
3. For the next restore, keep the bucket versioned and set `restore.journalCredentials.source` or `postRestore.journalCredentials.source`
   to `default` or `static`: the restore then finds an overwritten or deleted entry in the object's older versions.

## A restore stops for a missing key

A restore exits `6` and names the key when an entry names one the key ring lacks, or holds with other content. No entry is applied by then.
A restore of a backup has changed nothing; after a restore to a point in time the replicas stay not ready.

| The key | Do |
|---|---|
| Is in your copy outside the cluster | Add its file to the Secret and to the end of `secrets.encryption.keys`, and repeat the restore |
| Is lost, or its ID was never yours | Set `restore.extraArgs` or `postRestore.extraArgs` to `[--without-journal-key=<key id>]` and repeat; then repeat the removals of that time from the log stream `audit` |

## Read an encrypted bucket without Quader

With the export of the storage keys, the key ring's files and read access, `quader admin storage offline` reads an
encrypted connection without a database:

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
object metadata, which holds the keys.
