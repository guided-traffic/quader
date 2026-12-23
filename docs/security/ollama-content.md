# Ollama models: what a push costs, removal, the sweep and restore

What a push of a manifest may cost a replica ([below](#what-a-push-may-cost)), and what a restore does about a model of a local Ollama repository that was deleted after the backup, possibly because it was
malicious ([formats/ollama.md](../spec/formats/ollama.md) R-OLL-020). The rules of a removal itself are R-OLL-005's; the journal as
untrusted input is [backup-and-restore.md](backup-and-restore.md)'s.

```mermaid
flowchart LR
  D["deletion after the backup"] --> J[("revocation journal:<br/>every file that went")]
  P["push after the backup"] --> J2[("revocation journal:<br/>the tag")]
  J --> T["trash can: the tag, its manifest,<br/>the layers no served model names"]
  J2 --> W{"every file it names<br/>stored?"}
  W -- yes --> S["served"]
  W -- no --> T2["stays as the backup has it"]
```

| Step | Mechanism | Code |
|---|---|---|
| Removal | the entry of `artifact.deleted` names every file the removal took, its cascade included, by path and digest (Q-ARCH-1532); `ollama.manifest.deleted` names each model in the audit log and is not journaled | [journal.go](../../internal/items/journal.go), [hooks_remove.go](../../internal/formats/ollama/hooks_remove.go) |
| Replay of a removal | moves the files to the trash can through the format's hook, deletes nothing | [hooks_replay.go](../../internal/formats/ollama/hooks_replay.go) |
| Replay of a push | points the tag at a manifest the repository holds under the name, and brings back what it names | [journal_links.go](../../internal/items/journal_links.go), [linker.go](../../internal/formats/ollama/linker.go) |
| Way back | an administrator restores the model from the trash can | [restore.go](../../internal/formats/ollama/restore.go) |

## What a push may cost

Who may deploy sends a manifest of at most 4 MiB, and a model list makes Quader read others. The work follows the different files a push
names, however often it names them (R-OLL-009, [references.go](../../internal/formats/ollama/references.go)).

```mermaid
flowchart LR
  L["list, at most 4 MiB<br/>10,000 entries"] --> D["different models<br/>at most 4,095"]
  D --> R["each read and parsed once<br/>64 MiB together"]
  R --> B["different configs and layers<br/>at most 100,000"]
  B --> C["one check, one commit"]
```

| What | Held by |
|---|---|
| The memory of a parse | 25 times the manifest, at most 32 MiB, charged to the replica's memory guard before it starts; no room within 2 s answers 503 ([Q-ARCH-1080](../spec/architecture.md#q-arch-1080--the-work-memory-of-a-request-is-charged-to-the-guard-before-the-work-starts)) |
| The memory of a list's models | twice their bytes, charged until the push ends |
| What a list names together | the bounds of [Q-OLL-82](../spec/formats/ollama.md#q-oll-82--what-a-model-list-names-together-is-bounded); nothing is stored past one |
| A false size | a stored file must have the declared size; one digest with two sizes is refused; a sum stops at the largest number ([Q-OLL-84](../spec/formats/ollama.md#q-oll-84--one-digest-has-one-size-and-a-sum-of-sizes-stops-at-the-largest-number)) |

## After a restore

- The entry is a claim, not a fact: the replay acts only in a local repository and only on files the restored database holds at the entry's
  paths with its digests. Any other entry is "subject unknown" and changes nothing.
- **A withheld model's config and layers go with it**, as an OCI image's do (Q-OCI-278): what no served manifest of the name names answers 404
  `BLOB_UNKNOWN` on `/v2/`, on `/files/` and to a mount into another name. A layer a kept model shares stays served.
- A manifest counts as served when its own item is live, or when a live list names it and its blob is live, so a model that lives on in a list
  keeps its layers.
- A model comes back from the trash can with every file it names or not at all
  ([Q-OLL-79](../spec/formats/ollama.md#q-oll-79--a-restore-that-would-serve-a-model-without-a-file-it-names-is-refused)).
- The replay writes no byte: a tag's file and a manifest stored from a list's child are linked to bytes the name already holds.

- What the sweep below removed is journaled too, so a restore does not bring it back.

## The sweep of layers no model names

The job `ollama-sweep` runs hourly on a `worker` replica ([sweep.go](../../internal/formatdata/ollama/sweep.go), Q-OLL-80) with OCI's rule and
[OCI's frame](oci-content.md#the-sweep-of-untagged-manifests-and-unreferenced-blobs), in local repositories alone.

- A candidate is older than `oci.unreferenced_blob_grace`, is named by no manifest of its model name, one in the trash can included, and is not
  the digest of an unfinished upload session of the name. It is asked again under the name's lock, and the storage hook refuses it once more.
- **Until the sweep the layer of a deleted model that another deleted model shared is readable by its digest** for who may read the repository:
  while a deletion that names it lies in the trash can, and up to an hour after the last purge. To end that at once, delete the layer or the
  name's folder on the tab **Files**; a model in the trash can does not refuse it (Q-OLL-81).
- The audit log names each file (`artifact.deleted`, `reason: unreferenced`, the system actor `removal`).
- While deletions are paused, for instance after a restore, it removes nothing (R-HA-025).
- A name that holds a model without its row is left whole, a list's child and the trash can included: the row alone says which layers the model
  names. The run writes the row of a live one again from its stored bytes
  ([OCI's rule](oci-content.md#the-sweep-of-untagged-manifests-and-unreferenced-blobs)).

## What this does not cover

- [H-4732](../spec/formats/ollama.md#h-4732--with-the-trash-can-off-deleting-a-whole-name-can-cost-an-earlier-deletion-its-restore): with the
  trash can off, the deletion of a whole name can cost an earlier deletion its restore.
- [H-4735](oci-content.md#h-4735--a-manifest-without-its-row-waits-for-a-person): a model whose row is lost and cannot be read
  again keeps its name from the sweep until somebody pushes it again.

### H-4882 · The rows of a list's models are bounded only by their manifests' bytes

A push writes one row for each file each model of a list names, so models that share their layers write a row per model and layer. The
100,000 different files do not bound that; the 64 MiB do, at about 600,000 rows [derived: 112 bytes a layer at the least], in one
transaction. The memory of the check's paths is not charged either. **Live today**, for who may deploy and has pushed those models one by
one before. What makes it real: thousands of small manifests made for it. Not measured.

### H-4883 · A manifest of bare values costs more memory than its parse is charged

The reader builds a node for each JSON value, at most 100,000, also in a field it ignores. The charge follows the bytes, so a short document
of many values is charged too little. Measured once on 2026-12-23, allocated in total, of which less is held at a time:

| Manifest with 49,000 to 99,000 values in an unknown field | Body | Charged | Ollama's reader | OCI's reader |
|---|---|---|---|---|
| zeros | 198 KB | 5.0 MB | 34 MB | 36 MB |
| empty objects | 147 KB | 3.7 MB | 18 MB | 19 MB |
| objects of one key | 392 KB | 9.8 MB | 53 MB | 56 MB |

**Live today**, in the push of an Ollama or an OCI manifest. A remote's fetch charges no parse at all. The heap gate closes one collection
later. What makes it real: many such pushes at once, by who may deploy, on a small replica.

### H-4731 · A layer reused after the grace can be swept before its manifest arrives

As [H-643](oci-content.md#h-643--a-blob-reused-after-the-grace-can-be-swept-before-its-manifest-arrives) of OCI images, by the same rule: the
grace counts from the creation of the file. `ollama push` asks with `HEAD` for a layer that no model names and that is older than the grace,
hears yes and skips the upload; a sweep in the moment before the manifest takes the layer. The push answers `MANIFEST_BLOB_UNKNOWN`, stores
nothing, and the next one uploads the layer. **Live today**, for seconds around minute 45 of an hour. What makes it real: a model pushed
again more than a day after a push that broke off, or after its last deletion was purged.
