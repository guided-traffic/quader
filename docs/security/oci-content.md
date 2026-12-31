# OCI content: deletion, the sweep and a restore

This page describes what a caller can remove from a local OCI repository, what the periodic sweep of unreferenced blobs may remove,
and what a restore does about an image that was deleted after its snapshot. The mechanisms are in
[internal/formats/oci](../../internal/formats/oci) (`handlers_delete.go`, `hooks_remove.go`) and
[internal/formatdata/oci](../../internal/formatdata/oci) (`sweep.go`, `sweep_untagged.go`); the requirements are R-OCI-018,
R-OCI-019 and R-OCI-033 of [formats/oci.md](../spec/formats/oci.md). The token service and the registry tokens are another
perspective.

## Who may remove what

- A `DELETE` of a tag, a manifest or a blob is decided for the image name as the package, for a tag the tag as the version, and for the item
  by its **path** (`delete`, R-OCI-006, R-AUTHZ-005), so a grant that excludes `**/_tags/keep` holds on the registry route as it does
  on `/files/`; it passes the ownership check of the name in the transaction that removes. A delete by digest also decides `delete` for the
  tags that point at the manifest, its referrers and the children it lists, and everything the cascade goes on to remove (a referrer's
  tags, at every depth): the host decides every path a hook cascades to with the listing form of the decision (no audit event) and refuses
  the whole removal (403, rolled back) at the first one the caller may not delete; `/files/` is guarded the same way (Q-OCI-76), and so is
  every batch of the job that finishes a large `/files/` delete, on what the caller holds when the batch begins
  ([file-transfer.md](file-transfer.md#a-delete-and-its-job), Q-STOR-190). The tags list and the referrers answer leave out the entries whose path the caller may not read, decide them in a batch that writes no
  audit event, and never name a hidden entry in a Link. Authorization runs before the
  existence check, so a caller who may not delete learns nothing of what the name holds.
- The routes serve the local and the virtual class. A remote repository is a cache and answers 405 before a handler runs; a virtual repository
  answers 405 from the handler, because the dispatcher would carry a write to its deployment target (ADR-180).
- The rules of a removal are the storage hook's, so every road takes them: the protocol, `/files/`, the items API, a retention run and
  the sweep. A manifest an index of the name lists, and a blob a manifest references, are refused (409 `DENIED`) and the whole removal
  rolls back. A removal that takes the referencing manifest in the same event is allowed.
- **The cascade of a deleted manifest is the hook's, not the caller's decision per item.** A caller who may delete the image name
  removes its tags, its referrers that no index lists and the children no other manifest and no tag names. The cascade runs as the
  actor of the removal, or as the system actor `removal` when no principal asked for it, and every item it removes writes the
  ordinary deletion events as well as `oci.manifest.deleted`.
- The deletion of a whole image name through `/files/` or the items API, even above the 5,000 files of one event or the batches of the
  job, is judged as one removal: the item store tells the hook (`ItemsEvent.InScope`) which referencing manifests belong to it, so a blob
  is not refused for a manifest the same delete takes in another event.
- Before it deletes the rows of the files of a removal the item store lets the format take its locks (`LockRemoval`): the package rows of
  the image names, in name order. Pushes lock the item first ([R-OCI-018](../spec/formats/oci.md#r-oci-018--deletion)); the transaction
  runner retries the loser of a cycle.
- Every removed manifest writes the audit event `oci.manifest.deleted` in the transaction of the removal. The journal's entry stands on
  `artifact.deleted` and names every file the removal took, its cascade included, by path and digest (Q-ARCH-1532).

## The sweep of untagged manifests and unreferenced blobs

The blob phase runs on the frame [layersweep](../../internal/formatdata/layersweep/layersweep.go), which the sweep of Ollama's layers shares
([ollama-content.md](ollama-content.md#the-sweep-of-layers-no-model-names)). While deletions are paused neither phase removes anything (R-HA-025).

- The job `oci-sweep` runs hourly on a `worker` replica, exclusive, in the queue `maintenance`. It reads the manifests and blob items of
  local OCI repositories only; a remote's manifests and blobs are cache entries and are never candidates (D11).
- Its first phase removes a manifest no tag reaches once it was unreachable and not pulled by digest for the window (90 days unless the
  configuration, an administrator or the repository sets another, [R-OCI-018](../spec/formats/oci.md#r-oci-018--deletion)): the reach
  is read under the name's package lock, the push's first lock, so a tag pushed during the run keeps its manifest; a pull by digest
  within the window keeps the whole image, children included. The removal is the item store's with the system actor `removal`, so the
  cascade and the events are the same as for a person's delete, and the journal names what went (Q-OCI-359). A run removes at most
  10,000 manifests; the dry run (`{"dryRun": true}`) counts what it would remove. The window is a safety bound for workloads that pull
  by digest: too short a value breaks a node that pulls a pinned image again.
- Every transaction of the first phase that removes reads the window again before it does: the repository's own days in the statement
  after it shared the lock of the repository's settings, and for a repository without days of its own the installation's value under a
  shared lock of its row. Where the window is no longer the one the run chose the repository by, the run removes no further untagged
  manifest there and names the repository in `held`
  ([Q-ARCH-114060](../spec/architecture.md#q-arch-114060--a-saved-retention-holds-for-the-next-removal-of-a-run)). A value the
  configuration declares is not read again; the installation's value has no row before its first save
  ([H-5221](#h-5221--the-first-save-of-the-installations-untagged-retention-is-not-ordered-with-a-removal-in-flight)).
- A candidate is older than `oci.unreferenced_blob_grace` (which must exceed the age after which an upload session expires), is
  referenced by no manifest of its own image name, and is not the digest of a session of that name that is open, completing or
  assembled. The same bytes under another image name do not protect it, and its removal does not touch the other name's item.
- It removes the loose blobs of one image name per transaction, each alone when a push refers to one of them meanwhile. When the image name has a package row the transaction locks it first, as a manifest push does; it
  reads the references and the sessions again and only then removes through the item store as the system actor `removal`. A name that
  holds only blobs has no package row and none is made for it: the rows of the blobs arbitrate, because a push holds them `FOR SHARE`
  until its own rows are written and the hook of the removal reads what the push committed. A manifest that
  commits a reference while the sweep waits for the lock keeps its blob, and the manifest push reads its layers again inside its commit
  transaction with the rows held (`ExistingItems`, `FOR SHARE`), so a layer cannot go between the check and the manifest's rows; the integration test `TestAPushThatCommitsBetweenTheScanAndTheRemovalKeepsItsBlob`
  holds this against a real database.
- **A name that holds a manifest without its row is left whole**: the row alone says which layers and images it names. The question is asked in the
  transaction of the removal, under the name's lock, and before a layer goes also for the trash can. The run warns in the log and lists the
  repository in `held` (Q-OCI-71).
- **The run then writes the lost row again, from the stored bytes alone** (Q-OCI-362): they are read against the item's digest, must be the
  manifest their file name says, and pass the parser and the reference check of a push, under the name's lock. It grants nobody anything: no
  claim, no version, no tag, no file changes, and who may read the repository is asked as before. In a local repository a manifest with the
  predicate of Quader's receipt is marked as Quader's, which only narrows what an endpoint with exposure rules serves of it (R-OCI-057) and what a copy takes
  (R-OCI-059).
- The sweep never deletes an object of the blob store: it removes items, and the garbage collection of R-STOR-024 collects the object
  once no item references it.

## After a restore

- A restore returns the repository to its backup, so an image deleted after it is stored again, and it may have been deleted because it was
  malicious. The replay of the revocation journal moves it back to the trash can with its tags, through the format's hook: nothing serves
  it, and an administrator who wants it restores it there. The replay deletes nothing (R-HA-054, [backup-and-restore.md](backup-and-restore.md)).
- The entry is a claim, not a fact: the replay acts only on files the restored database holds at the entry's paths with its digests.
- **The image's config and layers go with it** (Q-OCI-278, the owner's decision): what no live manifest of the name names answers 404
  `BLOB_UNKNOWN` on every route and mounts into no other name. A layer a kept image shares stays served. At the source such a layer is served
  until the sweep takes it, so a restored installation serves less here, never more.
- What a sweep removed is journaled too, so a restore does not bring an untagged image or a loose layer back (Q-OCI-359).
- A push is journaled by its tag or, pushed by digest, its manifest (Q-OCI-358). Its replay brings back an image from the trash can only with
  every file it names, and points the tag at a manifest the repository holds under the name, never at other bytes.
- A manifest stored before foreign layers were refused, brought back by a restore of an older backup or from the trash can, is not
  served again: a pull answers what the push would (400 `MANIFEST_INVALID` naming the layer, 502 on a remote), a copy and a restore
  from the trash can are refused with `oci_manifest_invalid` (R-OCI-056,
  [Q-OCI-346](../spec/formats/oci.md#q-oci-346--what-is-stored-already-is-refused-by-the-layers-its-row-records)). The check reads the
  layer media types the manifest's row records.

## What this does not cover

- [H-3740](../spec/formats/oci.md#h-3740--a-foreign-layer-the-manifests-row-does-not-record-is-not-seen-when-the-manifest-is-served): a
  foreign layer beyond what the row records, or an index entry of a foreign type, is not seen by that check.

- [H-2576](../spec/bastion.md#h-2576--a-bastion-reports-its-cache-hits-per-registration-and-content-not-per-replica-and-file): a Bastion's reports are per registration, so the window's sweep holds back while they are overdue or lost a download, but not while one replica alone cannot report or its end was not noticed yet; a pull through that replica then does not count as a use of an untagged image.
- [H-645](../spec/formats/oci.md#h-645--a-list-with-more-than-10000-consecutive-tags-or-names-the-caller-may-not-read-is-refused): a list with more than 10,000 consecutive tags or catalog names the caller may not read is refused.
- [H-653](../spec/formats/oci.md#h-653--the-cascade-of-a-retention-run-is-not-held-to-a-subjects-grants): the cascade of a retention run is not held to a subject's grants.

### H-643 · A blob reused after the grace can be swept before its manifest arrives

The grace of `oci.unreferenced_blob_grace` is measured from the creation of the blob item. A blob that was created long ago, stayed
unreferenced and is then reused (a client finds it with `HEAD` and skips the upload, or uploads the same bytes again: an identical
commit changes no row) can be swept before the manifest that names it arrives. The push then answers `MANIFEST_BLOB_UNKNOWN` and the
client uploads the layer again; nothing dangles and nothing is disclosed. **Live today**; real for CI that pushes a layer, fails before
the manifest, and pushes it again after more than the grace.

### H-4735 · A manifest without its row waits for a person

Component: `oci-sweep` and `ollama-sweep` (Q-OCI-362). Subject: an image or a model whose manifest is stored, whose row is lost, and whose name
the sweep has nothing to remove from, because another image of the name names all its layers; or whose manifest cannot be read again. An
image answers 404 `MANIFEST_UNKNOWN` until it is pushed again, a model is served; no bytes are lost. Every other case ends with the hourly
run. **Dormant**: the one fault known to lose a row, an image deleted twice with one deletion purged and the other restored, is fixed. What
makes it real: an installation where that happened before 2026-12-22, or a fault not known. It closes with a comparison of every stored
manifest with its row (Q-OCI-362 (b)).

### H-5221 · The first save of the installation's untagged retention is not ordered with a removal in flight

Component: the first phase of `oci-sweep` beside `PUT /api/v1/settings/oci` (R-OCI-018,
[Q-ARCH-114060](../spec/architecture.md#q-arch-114060--a-saved-retention-holds-for-the-next-removal-of-a-run)). Subject: the untagged
manifests of the local OCI repositories that set no days of their own. **Live today** on an installation whose configuration declares no
`oci.untagged_manifest_retention`, while no save has stored the value yet; a save of the default's own 90 days stores nothing. A removal
that goes by the installation's value shares the row that holds it, so a save waits for that removal and the next removal reads what was
saved. Before the first stored value there is no row: the removal goes by 90 days and shares nothing, and the save does not wait for it.
The removing transaction that is open while that save commits ends under 90 days; the next one reads the saved value, and the run leaves
the repository. What makes it real: a first save of more days in the moment a run removes untagged manifests that are due under 90 days.
What helps: the dry run of `oci-sweep` before the first save, which counts what is due; a repository's own **Keep untagged images
(days)** and every later save of the installation's value hold for the next removal in every case. What would end it: a row for the
value from the installation's first start on.

### H-756 · The memory bound of the crafted manifests is measured on the heap of the test process

The criterion of R-OCI-020 says the replica's RSS stays within 512 MiB of its baseline while crafted manifests (nested 100,000 deep, 20,000 layers, a 5 MiB index, a path as a digest) are
refused. The integration test runs the replicas inside the test process, so it samples the Go heap in use every 10 ms while a manifest is pushed and asserts that the peak stays within 512 MiB of the
heap before it; it does not see memory the runtime holds without using (stacks, released spans not yet returned) and it cannot see the RSS of a separate process. The refusal itself is structural
(the parser's bounds run before any blob is looked up, so the work is linear in a document of at most 4 MiB), and the e2e run is the place for an RSS reading of a pod. Live today as a measurement gap,
not as an observed excess.
