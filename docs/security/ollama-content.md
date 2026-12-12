# Ollama models: removal and restore

What a restore does about a model of a local Ollama repository that was deleted after the backup's snapshot, possibly because it was
malicious ([formats/ollama.md](../spec/formats/ollama.md) R-OLL-020). The rules of a removal itself are R-OLL-005's; the journal as
untrusted input is [backup-and-restore.md](backup-and-restore.md)'s.

| Step | Mechanism | Code |
|---|---|---|
| Removal | every manifest whose row goes writes `ollama.manifest.deleted` with the entry `{"repository", "name", "digest", "actorId"}` in the removal's transaction | [hooks_remove.go](../../internal/formats/ollama/hooks_remove.go), [deleted.go](../../internal/formatdata/ollama/deleted.go) |
| Replay | writes the mark in `ollama_tombstones`, raises the revision, deletes nothing | [journal_replay.go](../../internal/formatdata/ollama/journal_replay.go) |
| Serving | refuses the manifest, its tags and the blobs no manifest without a mark names | [delete.go](../../internal/formats/ollama/delete.go) |
| Way back | `quader admin ollama reinstate` removes the mark while the same bytes are stored | [reinstate.go](../../internal/formatdata/ollama/reinstate.go) |

## After a restore

- The entry is a claim, not a fact. The replay acts only in a local Ollama repository, only on a manifest whose row the restored
  repository holds and whose item (its own, or the blob a list's child is stored as) has exactly the entry's digest, and bounds the name
  before it reaches a statement. Any other entry is "subject unknown" and changes nothing; one that is not an entry is skipped.
- A withheld manifest answers 404 `MANIFEST_UNKNOWN` by digest and by every tag whose item holds it; a blob of the name that only withheld
  manifests name answers 404 `BLOB_UNKNOWN`, on `/v2/`, on `/files/` and to a mount into another name. A blob a kept model shares stays
  served. A push of the digest, or of a list that names it, is 409 `DENIED`. The screens list none of its tags.
- Each replica keeps the names with a mark in memory (`ollama_withheld_names`), emptied through the change area `ollama_tombstones` by the
  replay and the reinstate (R-ARCH-018); a replica that has not read the set asks the rows. A replay runs while no replica serves, so every
  replica starts with the marks it wrote; a reinstate a replica has not heard of yet costs a lookup, never a refusal.
- The reinstate removes the mark only while the row and an item with the digest are stored, so it brings back the same bytes and never
  admits new ones; it writes `ollama.reinstate`, which is not journaled because it restores access. An administrator who confirms the
  withdrawal deletes the manifest: the mark stays, and the digest stays refused.

## What this does not cover

### H-3203 · A forged journal entry withholds a model until an administrator acts

Whoever can write an object into the journal bucket can name a model of a local Ollama repository that the restored database holds, and
the replay then withholds it. This costs that model's availability (404 on every route) until `quader admin ollama reinstate` or the
confirming delete; it costs no data, no integrity and no access, because the replay deletes nothing and a reinstate brings back the same
bytes. **Dormant until a restore runs with a journal that somebody else wrote to**; the replay output lists every withheld manifest.

### H-3204 · A model deleted and pushed again after the snapshot is withheld by the replay

The journal records the deletion and not the later push of the same bytes. After a restore the replay therefore withholds a model that was
deleted and pushed again after the snapshot, although it was live in the installation that was lost. Availability is lost until the
reinstate, never integrity or access. **Live after every restore that follows a delete and a re-push** of the same model.
