# Ollama models: removal and restore

What a restore does about a model of a local Ollama repository that was deleted after the backup, possibly because it was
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

## What this does not cover

- [H-4722](../spec/formats/ollama.md#h-4722--a-layer-two-deleted-models-shared-stays-stored): a layer two deleted models shared stays stored and readable by its digest; a restore's replay takes it.

### H-3203 · A forged journal entry withholds a model until an administrator acts

The journal bucket is outside Quader's own trust: whoever can write an object into it can name files of a local Ollama repository that the
restored database holds, and the replay moves them to the trash can. This costs availability of that model (404 on every route) until an
administrator restores it, within the trash can's retention; nothing is deleted and no other bytes are served. **Dormant until a restore
runs with a journal that somebody else wrote to.** The replay's output lists every entry.

### H-4723 · A forged journal entry can point a tag at another stored model of its name

Component: the replay of a push by tag (Q-OLL-77). Subject: a tag of a local repository, the example being `latest`. An entry that names the
tag and the digest of another model the restored database holds under the same name, live, in the trash can or as a list's child, moves the
tag there, also to a model that was deleted because it was malicious. It serves no bytes the repository never held. Ollama checks no
signature and pulls by tag, so the client does not notice. **Dormant until a restore runs with a journal that somebody else wrote to**, as
[H-4714](oci-content.md#h-4714--a-forged-journal-entry-can-point-a-tag-at-another-stored-image-of-its-name) of OCI images. The replay's
output lists each linked tag; the way back is a push of the tag. It closes when the journal's objects are authenticated.
