# The RPM format

The format `rpm` ([formats/rpm.md](../spec/formats/rpm.md)) is registered with its class `local` (package RPM-4 of
[rpm-plan.md](../projektplan/plans/rpm-plan.md)): the descriptor of every class, the routes, the upload by `PUT`, the tables
`rpm_packages` and `rpm_roots` and their data port, delete and restore, and the key files; the signed metadata of every root, the
attached documents and the change of the folder depth (RPM-5); package signatures (RPM-10, [below](#package-signatures)); the class
`remote` with its snapshot, its parse and its catalogue (RPM-6, [below](#the-remote)); the presets with their keys and the connection
test's stage Signature (RPM-7, [below](#the-presets-keys)); the class `virtual` with its merged, signed metadata and its member paths
(RPM-8, [below](#the-virtual)); the setup, the guide and the screens (RPM-11, [below](#setup-and-screens)); the e2e set `rpm` with dnf
4.20, dnf5 and zypper (RPM-12, [e2e.md](e2e.md#the-rpm-tests)); the advisories of Rocky Linux, AlmaLinux and
openSUSE (RPM-9, GAP-21b, [vuln.go](../../internal/formats/rpm/vuln.go)); the endpoint exposure and the cut for a caller who may not fill (RPM-EP, RPM-CUT, [below](#endpoint-exposure-and-the-cut-for-a-caller-who-may-not-fill)). Below the format lie its
rule libraries (RPM-3).


## The format

```mermaid
flowchart LR
  put["PUT &lt;path&gt;/&lt;name&gt;-&lt;version&gt;-&lt;release&gt;.&lt;arch&gt;.rpm"] --> publish["upload.go<br/>path, depth, deploy;<br/>read, render, admit"]
  publish -- "spool, Commit" --> hook["hooks.go OnCommit<br/>under the package's lock"]
  hook --> row[("rpm_packages<br/>row with its three entries")]
  hook --> ver[("packages, versions,<br/>item properties")]
  hook -- "SetScripts" --> scr[("item_scripts")]
  row -- "triggers, in the commit step" --> roots[("rpm_roots<br/>change_seq")]
  keys["custody of the signing keys"] -- "KeysChanged" --> roots
  del["delete, purge, restore<br/>of the platform"] --> rm["OnItemsRemoved,<br/>OnItemsRestored"]
  rm --> row
  docs["PUT, DELETE comps.xml,<br/>modules.yaml, updateinfo.xml"] --> files[("rpm_root_files")]
  files -- "trigger, in the commit step" --> roots
  depth["update of rpm.depth"] -- "DepthChanged" --> row
  roots -- "rpm-index" --> build["repomd.xml, .asc<br/>and its files"]
```

| File | Responsibility |
|---|---|
| [format.go](../../internal/formats/rpm/format.go) | The descriptor of every class (R-RPM-001): the facts of a remote, `VersionCanon` and the probe (a `HEAD` of a package file) among them; `Inspect` for the platform's checks; `versionCanon` |
| [class_local.go](../../internal/formats/rpm/class_local.go), [settings.go](../../internal/formats/rpm/settings.go), [settings.schema.json](../../internal/formats/rpm/settings.schema.json) | The class `local`; the member `rpm` of a repository document (`depth`, `distribution`, `upstreamKeys`, `acceptExpiredKeys`, `paths`) |
| [paths.go](../../internal/formats/rpm/paths.go) | The grammar of a path (Q-RPM-41) and the dot files of a tree (Q-RPM-54), the kinds of path, the root at the folder depth, rpm's file name of a package (Q-RPM-42) |
| [routes.go](../../internal/formats/rpm/routes.go) | The route table of every class, `Match` (`404 rpm_not_found` outside the grammar), `Classify` (the package and `<version>-<release>` a canonical file name names) |
| [handlers.go](../../internal/formats/rpm/handlers.go) | The reads: a package as stored, the key files from the custody (`signing-key.asc`, `repomd.xml.key`), the published metadata (`serveGenerated`: `repomd.xml` and `.asc` `no-cache`, a content-addressed file `immutable`); the route's `DELETE` |
| [documents.go](../../internal/formats/rpm/documents.go) | The attached documents (R-RPM-011): `GET`/`HEAD` with the SHA-256 as `ETag`, `PUT` checked by `CheckAttached`, `DELETE`; `sameDepth`, the refusal of a write a change of the depth overtook (Q-RPM-45) |
| [upload.go](../../internal/formats/rpm/upload.go) | `PUT`: deploy decided on the file name before the body is read; the header read while it spools, the file name held to it (`checkVersion` keeps the name splitting one way only, Q-RPM-208, and the lengths to what `ReadPrimary` takes, Q-RPM-209), the three entries rendered and compressed once; a path once and a `<NEVRA>` once per root (`admit`); the answer |
| [servecheck.go](../../internal/formats/rpm/servecheck.go) | `ServeCheck` and `ServeFactsKey`: the facts `rpm_remote` of a remote's package file; the metadata of a root withheld after a restore answer 503, local and virtual ([index-builds.md](index-builds.md#after-a-restore-the-withheld-index), Q-RPM-203) |
| [hooks.go](../../internal/formats/rpm/hooks.go) | `OnCommit` writes the version, the properties and the row under the package's lock and records `package.published`, refuses a commit whose depth changed meanwhile and answers the root's `change_seq`; `LockRemoval`, `OnItemsRemoved`, `OnItemsRestored` keep rows and versions in step with the items; `LockPackages` takes the package rows of a restore of several packages first |
| [store.go](../../internal/formats/rpm/store.go) | The data port `Store` and `KeyStore`, implemented by [formatdata/rpm](../../internal/formatdata/rpm/store.go) over [rpm.sql](../../internal/meta/postgres/queries/rpm.sql); its row types in [rows](../../internal/formats/rpm/rows/rows.go) |
| [signatures.go](../../internal/formats/rpm/signatures.go) | The signature adapter: the header signatures of a stored package, `Gate`, `AttestationSubjects`, the property `rpm.signatureKey` ([below](#package-signatures)) |
| [view.go](../../internal/formats/rpm/view.go) | The version screens' order (rpmvercmp, its sort key) and `Describe`, a version's facts ([below](#setup-and-screens)) |
| [rpmfile/scripts.go](../../internal/formats/rpm/rpmfile/scripts.go), [scripts.go](../../internal/formats/rpm/scripts.go) | The scriptlets and triggers of a header under the names a spec file writes (`Package.Scripts`; `ScriptsRead` false where they do not fit together or pass a bound; a text is read where it lies in the header; `Rewritten` for one whose flags have rpm change it first), a version's files by architecture (`ScriptFiles`) and its `runs` (R-RPM-8530, [formats.md](formats.md#the-scripts-of-a-package-file)) |
| [errors.go](../../internal/formats/rpm/errors.go) | One line `<code>: <message>` of `text/plain`; a `401` with `Basic realm="quader"` (R-RPM-014, R-RPM-024) |

**The tables** ([00299_rpm.sql](../../internal/meta/postgres/migrations/00299_rpm.sql)). `rpm_packages` holds one row per stored package
with its root, its `<NEVRA>` and its three entries as zstd frames, keyed by its item and removed with it (Q-RPM-43); a trashed item's
row stays with `state = 'trashed'`. The unique index `rpm_packages_nevra` keeps one live `<NEVRA>` per root. `rpm_roots` holds a root's
`change_seq` and `built_seq`: a deferred trigger on `rpm_packages` raises `change_seq` of every root an insert, an update or a delete
touched, so no writer can forget it, the item's cascade included. It runs in the commit step (`Raiser.Count`, `rpm_roots_settle()`,
[00412_rpm_roots_at_the_commit.sql](../../internal/meta/postgres/migrations/00412_rpm_roots_at_the_commit.sql),
[Q-RPM-72130](../spec/formats/rpm.md#q-rpm-72130--the-roots-row-is-raised-in-the-commit-step)), and at the commit of a transaction without
one, so a statement in the body reads the root as it was. A change of the keys raises every root of the repository (`KeysChanged`). A root whose `change_seq` is above its `built_seq` is the work of the build below.
[00302_rpm_index.sql](../../internal/meta/postgres/migrations/00302_rpm_index.sql) gives `rpm_roots` the shared columns of an index unit
(`generation`, `dirty_since`, `published_at`, `state`, `reason`, `signed_by`) and `retired_at`, and adds `rpm_root_generations` (the
files of each published generation, for the retention) and `rpm_root_files` (a root's attached documents with their bytes, Q-RPM-44),
whose trigger marks the root as the packages' does.
[00361_rpm_root_sums.sql](../../internal/meta/postgres/migrations/00361_rpm_root_sums.sql) gives a package's row the uncompressed size of
each entry and what a reader keeps of it, and the root's row the sums over its live packages, their frames and their number, kept by the
same trigger (Q-RPM-4250). A backup's load runs with the triggers off, so the sums are restored, not counted again.

**A root's bounds** (R-RPM-009, Q-RPM-4250). The numbers derive from the readers' `Limits`, and `RootLimits.Excess` alone compares:

| Who | Where | When |
|---|---|---|
| an upload | `RootTakes`, then `PutPackage` | before the commit without a lock, then in the commit step (`holdRoot`) |
| a restore from the trash | `Restore` | per file in its transaction without a lock, with what the transaction itself changed (`ownChanges`), then in the commit step, whose refusal runs the restore again; a journal's replay is not refused |
| a change of the folder depth | `depthFits` | in the update's transaction, over what each new root will list |

The three and their sentences are in [formatdata/rpm/bounds.go](../../internal/formatdata/rpm/bounds.go). While a change of the depth moves
the rows, `rootTakes` also counts what will still move into the root.

## The build

```mermaid
flowchart LR
  ch["upload, delete, document,<br/>key or depth change"] -->|"Raiser.Add, Enqueue<br/>(rpm.index_delay)"| q[["queue index:&lt;repo&gt;"]]
  q --> b["rpm-index: Indexer.Build"]
  b --> mv["settledRoots: moveRows,<br/>500 rows a transaction,<br/>until every root is at the depth"]
  mv -->|"RpmDueRoots"| due{"root at the depth?"}
  due -- yes --> r["readRoot: REPEATABLE READ<br/>documents, generations, count,<br/>frames in pages (RpmRootFrames)"]
  r -->|"writeLists: a repodata.Writer<br/>per list"| sp["indexjob.Spools: primary,<br/>filelists, other"]
  sp --> g["build.Assemble: repomd.xml;<br/>DetachSign, primary key (Signers)"]
  g --> p["indexjob.Publish: files, built_seq,<br/>generation, removals"]
  due -- no --> ret["retireRoot: keep rpm.metadata_keep,<br/>then drop files and row"]
```

| File | Responsibility |
|---|---|
| [formatdata/rpm/index.go](../../internal/formatdata/rpm/index.go) | The job kind `rpm-index` on `indexjob`, the raiser of the roots' sequences, `Reindex` and `KeepsIndex` (a local and a virtual repository, Q-RPM-102), `EnqueueFullBuilds` (the restore's fixup), the index state's `Roots` and `WaitRoot` |
| [formatdata/rpm/build.go](../../internal/formatdata/rpm/build.go) | `Indexer.Build`: `settledRoots` (the move, then the depth and the due roots in one snapshot), the due roots, each read in a snapshot of its own and published in a transaction of its own (Q-RPM-47); the keys, opened once the lists are written (`withoutKey` records a root that has none by then, without a retry), the date by `indexbuild.PickDate`, the signature by the primary key, the retention, the retirement of a root the depth left, whose end a build that succeeded enqueues (`enqueueRetired`, Q-RPM-46); `BeforeCommit`, the tests' fault injection |
| [formatdata/rpm/build_lists.go](../../internal/formatdata/rpm/build_lists.go) | The lists on their way through the spool ([Q-RPM-51830](../spec/formats/rpm.md#q-rpm-51830--a-build-reads-its-packages-in-pages-and-writes-its-lists-to-the-spool)): `writeLists` from pages of frames, `listFile` (a `repodata.Writer` over an `indexjob.SpoolFile`), `spooledLists`, which holds each body to the digest its writer named. The virtual's merge uses the last two |
| [formatdata/rpm/depth.go](../../internal/formatdata/rpm/depth.go), [documents.go](../../internal/formatdata/rpm/documents.go) | `DepthChanged` in the update's transaction: `reroot` checks every row without its frames, then the new roots and the job; `moveRows` in the job ([Q-RPM-35380](../spec/formats/rpm.md#q-rpm-35380--a-change-of-the-folder-depth-is-checked-at-once-and-the-index-job-moves-the-packages)); `moveTrashed` at a restore; `heldDepth` and `settleDepth`, the depth a write goes by; the documents' statements and `HoldDepth` |
| [formats/rpm/build/build.go](../../internal/formats/rpm/build/build.go) | The leaf: the root of a path at a depth, `Assemble` (the attached documents' files and the `repomd.xml` that names them and the lists), the retention's decision for a retired root |
| [repodata/attached.go](../../internal/formats/rpm/repodata/attached.go) | The three document kinds, `CheckAttached`, `RelocatePrimary` (a stored entry at its new `href`) |
| [app/wire_rpm_index.go](../../internal/app/wire_rpm_index.go) | The indexer's wiring, the index state service `rpmIndex`, the repository hook that calls `DepthChanged`; `rpmIndex.Upstream`, what a remote holds of its upstream (Q-RPM-27610) |
| [backup/fixup/rpm.go](../../internal/backup/fixup/rpm.go) | After a restore: a full build of every local and virtual RPM repository |

**Locks.** The save of the repository does not wait for an open upload. An upload that reaches its commit after a save is held to
the saved folder depth: an upload, a document write and a restore from the trash read the depth in the body without a lock
(`heldDepth`), share the settings' lock in the commit step (`Raiser.GoesBy`,
[database.md](database.md#what-a-save-of-a-repository-waits-for)) and read the depth again (`settleDepth`). Another depth runs the
write again, whose body then answers 409 `rpm_depth_conflict`; a restore puts the package into the new root. What the request read
of the repository before its transaction (the disabled mark, the patterns, the quota) stays the request's, as in every format. A
change of the depth also raises every root, whose row a write holds for its commit only. A batch of the move shares the settings'
lock before it reads the depth, so a second change of the depth waits for one batch, and an upload waits for none but the batch that
writes its root.

**Versions.** A version is the `<EVR>` (R-RPM-004); `Classify` names the version `<version>-<release>` of the file name, which has no
epoch, and the row and the version screens carry the `<EVR>` with it. In a remote the version of a stored package is that of the row it was held to, else
its header's, else that of the row of its bytes or the file name's (`fillIdentity`, below); `rpmver.EVR.String()` spells all but the last.

## The remote

A remote passes its upstream's tree through byte for byte (R-RPM-015, Q-RPM-18); the remote engine fetches, stores and refreshes, and the
format decides what a file is held to.

```mermaid
flowchart LR
  c["GET &lt;root&gt;/repodata/repomd.xml<br/>or .asc"] --> snap["snapshot: both through the engine,<br/>verified with rpm.upstreamKeys"]
  snap -- "a new pair verifies" --> rr[("rpm_remote_roots<br/>repomd, signature, signer")]
  snap -- "refused" --> rr
  rr -- "served: the stored pair" --> c
  rr -- "repomd changed:<br/>rpm-remote-parse" --> parse["RemoteParse.Run: primary<br/>through the engine, in one transaction"]
  parse --> rows[("rpm_remote_packages<br/>name, EVR, arch, checksum")]
  parse -- "stored package differs" --> rm["removed (items.RemoveIn)"]
  p["GET &lt;path&gt;.rpm"] -- "BeforeArtifactWith:<br/>the row's checksum,<br/>name and EVR" --> eng["remote engine:<br/>502 on a mismatch"]
  rows --> p
  rows --> cat["catalogue, shadowing lookup"]
  eng -- "no row names it" --> hd["InspectFill: name and EVR<br/>of its header"]
  eng -- "a row names it" --> fill["commitFill: the EVR of the row,<br/>else the header, else the file name"]
  hd --> fill
  fill -- "rpm-remote-describe" --> desc[("rpm_remote_descriptions<br/>primary and other entries,<br/>item_scripts")]
```

| File | Responsibility |
|---|---|
| [class_remote.go](../../internal/formats/rpm/class_remote.go), [remote.go](../../internal/formats/rpm/remote.go) | The adapter: the same path upstream, the digests a file is held to (`BeforeArtifact`: a hashed metadata file its name's SHA-256 or SHA-512 and the snapshot's checksum, a package its row's), and with it the package and version the delivery rules decide a package by (`BeforeArtifactWith`, the facts `rpm_remote`, Q-RPM-85330), `UpstreamRequest`, which asks for no unhashed metadata file the snapshot does not name, `PrepareFill` for one it does, `readRepoMD` (every location a file of `repodata/`), `DropDocumentRows` for the cache cleanup |
| [remote_addresses.go](../../internal/formats/rpm/remote_addresses.go), [repodata/addresses.go](../../internal/formats/rpm/repodata/addresses.go) | No metadata file sends a client to another server (Q-RPM-212, Q-RPM-213): `inspectMetadata`, the part of `InspectFill` for a hashed file while it streams, `checkAddresses` for `PrepareFill` too; `CheckAddresses`, the scan of the decompressed stream, which also hashes the text of a form of `primary` that `repomd.xml` names beside the other (Q-RPM-216) and passes what is no XML, the SQLite form of the lists among it (Q-RPM-217), and `scanRepoMD`, which `ReadRepoMD` runs first |
| [remote_snapshot.go](../../internal/formats/rpm/remote_snapshot.go) | The root's pair (Q-RPM-55): fetched through the engine in its period, verified, stored with both bytes; a refused pair keeps the stored one and records why (`refusalOf`: the code, the sentence, the keys the signature names), until the upstream answers with the stored pair again (`keepUnchanged`); a stored pair older than the newest before it is named as such, by the statement that stores it (`RpmRemotePutRoot`, Q-RPM-60590); `FetchRoot` and `ReadRootFile` for the job |
| [remote_handlers.go](../../internal/formats/rpm/remote_handlers.go) | The reads of a remote: the snapshot, an artifact (a package, a hashed metadata file), a document of the period (`.treeinfo`, a key file, an attached document), each under Quader's media type, `signing-key.asc` from `rpm.upstreamKeys` |
| [remote_files.go](../../internal/formats/rpm/remote_files.go) | The other files of a tree (Q-RPM-680, Q-RPM-6120): what `UpstreamRequest`, `AcceptResponse` and `PrepareFill` let through (`namedRepoMD` for a file of `repodata/`, `checkTreeFile` for a key file or text, `checkUpstreamDocument` for an attached document), what of a key file is served (Q-RPM-1871), their media type, the `404` |
| [remote_fill.go](../../internal/formats/rpm/remote_fill.go) | The hook of a fill (`InspectsFill`, `InspectFill`): a hashed metadata file, and a package only where no row's checksum holds it (`InspectsUnlistedFill`, ADR-924). `commitFill` makes a cached package the version of the row it was held to, else of its header, else of the row of its bytes or its file name with the mark `rpm.unread` (Q-RPM-59, Q-RPM-20090, Q-RPM-20110), asks for the header where the row went or was replaced meanwhile (`errs.DocumentChanged`), and queues its description; `removeCached` takes the version out with its last file (`PackageWriter.KeepVersion`, Q-RPM-70720), found by the removed item's version (`PackageWriter.LockPackageOf`) |
| [remote_catalogue.go](../../internal/formats/rpm/remote_catalogue.go) | `Bind`, which also gives the data port the counter `quader_rpm_index_rollbacks_total`, the catalogue over the rows (Q-RPM-60), its level `root` (`Children`: the roots with `Unread`, a root's packages; `levelRoots` holds a search to one, Q-RPM-101) and `ServesName`, the shadowing lookup in a virtual's `rpm.paths` (Q-RPM-58) over the rows and the names of packages left out (Q-RPM-9710), both read with the state of the parses by `RemoteRootsParsed`, for an offline remote over what it stores (`storedUnparsed`, Q-RPM-200, Q-RPM-201) |
| [read_index.go](../../internal/formats/rpm/read_index.go) | `formats.IndexReader` (remote-curation.md Q-CUR-297): a root as a level (`.` the top), its snapshot by `FetchRoot` and its primary parsed in the run through the data port's `IndexStore`; `presetIndexRoots` and `namedRoots`, the roots a remote names in the order a lookup reads them (Q-RPM-101, else `.`, Q-CUR-302); `indexRoots`, those and the held ones with which are unread; `unreadIndexes`, the unread roots a miss names, in that order (Q-CUR-301, Q-CUR-9860) |
| [presets.go](../../internal/formats/rpm/presets.go), [keys/](../../internal/formats/rpm/keys/keys.go) | The six presets (R-RPM-018) and the release keys three of them carry as `rpm.upstreamKeys` ([below](#the-presets-keys)) |
| [remote_shipped.go](../../internal/formats/rpm/remote_shipped.go) | The key Quader ships with a preset that verifies the pair of a remote without keys, offered before the upstream's key file (Q-RPM-100), or of one whose keys have expired (Q-DEB-76170) |
| [state.go](../../internal/formats/rpm/state.go) | `RevisionTime`: the time a `repomd.xml`'s revision names, for the index state of a remote (Q-RPM-27610); `IndexTime`: that, or the newest time of its files (Q-RPM-60590) |
| [remote_unchecked.go](../../internal/formats/rpm/remote_unchecked.go) | The settings page's notice and the setup's comment: the roots whose stored `repomd.xml.asc` a key could check while the remote holds none (Q-UI-2379) |
| [probe_hint.go](../../internal/formats/rpm/probe_hint.go), [remote_probe.go](../../internal/formats/rpm/remote_probe.go) | The connection test: the hint on the URL (`rpm_root_expected`, `rpm_root_absent`) and the stage Signature, `repomd.xml` and `repomd.xml.asc` verified with `rpm.upstreamKeys` as the snapshot verifies them (Q-RPM-63); without keys, a signing upstream fails it and `repomd.xml.key` is offered ([below](#a-remote-without-keys)). `Facts.ProbeBelow` lets the test ask in a folder of the tree (Q-RPM-27630) |
| [probe_package_list.go](../../internal/formats/rpm/probe_package_list.go) | The connection test's own stage `packageList` (Q-RPM-99680): the `primary` of the probe's `repomd.xml` fetched through the test's client and scanned by `repodata.CheckAddresses` while it arrives, at most 64 MiB, nothing held |
| [formatdata/rpm/remote.go](../../internal/formatdata/rpm/remote.go), [remote_parse.go](../../internal/formatdata/rpm/remote_parse.go) | The statements of [rpm_remote.sql](../../internal/meta/postgres/queries/rpm_remote.sql); the job `rpm-remote-parse` (key `parse:<repository id>`, the indexer's `Remote`; `Check` names roots parsed in a read of the index whose stored mismatches it removes), `ReadRemoteRoot`, the parse of a read of the index in its run (`parsePrimary`, shared with the job), `PurgeRemoteCaches` for a restore without the remote caches |
| [formatdata/rpm/describe.go](../../internal/formatdata/rpm/describe.go) | The job `rpm-remote-describe` (Q-RPM-43190): the header of a stored file with ranged reads, one at a time per replica, its two entries by `repodata.RenderDescribed` into `rpm_remote_descriptions` and its scripts by `packages/scripts.Beside`, in one transaction; `QueueUndescribed` for the task `describe`. Raise `DescribeReader` (3) when `rpmfile` reads more: the task has every cached file read again |
| [app/wire_rpm_index.go](../../internal/app/wire_rpm_index.go) | The job's runtime: the background upstream, the format's `FetchRoot` and `ReadRootFile`, the item store that removes a refused package |

**The tables** ([00304_rpm_remote.sql](../../internal/meta/postgres/migrations/00304_rpm_remote.sql)). `rpm_remote_roots` holds one row per
root a remote served: `repomd.xml` and its signature with their SHA-256, the SHA-256 of the keys that verified them and the signer, the
`revision`, the time of the fetch, the `repomd.xml` the rows were parsed of, the refusal of a newer pair with its code and the keys its signature names (00390), and the newest time stored with when the upstream went
back from it ([00403](../../internal/meta/postgres/migrations/00403_rpm_remote_went_back.sql)). `rpm_remote_packages` holds a root's
packages, keyed by root and path, and goes with its root. The remote writes no `rpm_roots`; `upstream_repository_purge` is 00303's with
the delete of `rpm_remote_roots` added.

**What is checked where.** A package is held to its row's checksum by the engine (`integrity.checksumPolicy`, `verify-if-available` by
default; under a policy that compares none its header names it), a hashed metadata file to its name whatever the policy (`AddressedByDigest`). A package fetched before its root's rows exist is
stored unchecked, under the version of its header; the parse that names it removes it if its SHA-256 differs, and the next request fetches it
again ([H-4120](../spec/formats/rpm.md#h-4120--a-package-is-held-to-its-row-only-once-a-parse-names-it)). The parse never changes a stored
version ([H-5120](../spec/formats/rpm.md#h-5120--a-cached-package-can-keep-the-version-of-its-file-name)).

## The virtual

A virtual repository's roots are its local members' published roots and its `rpm.paths`. The job `rpm-index` builds them as a local
repository's are (the same `rpm_roots`, publication, signature and retention), but each root's files are a merge of its members' files,
not of rows (R-RPM-019 to R-RPM-021).

```mermaid
flowchart LR
  lg["a local member publishes a root"] -- "EnqueueVirtualBuilds" --> q[["queue index:&lt;virtual&gt;"]]
  rc["a remote member's changed repomd.xml<br/>(PutRemoteRoot)"] -- "enqueueVirtualsOf" --> q
  cl["claims, members, keys,<br/>the virtual's document"] --> q
  t["rpm-index-refresh<br/>every minute"] -- "RpmVirtualsDue<br/>(rpm.virtual_index_interval)" --> q
  rx["POST …/reindex"] -- "Reindex, full" --> q
  q --> b["buildVirtual: roots, inputs"]
  b -- "inputs unchanged or<br/>refused, not full" --> ck["recordInputs, recordCheck:<br/>checked_at"]
  b -- "changed" --> m["merge: primary in member order,<br/>Relocate to members/&lt;tag&gt;/&lt;href&gt;,<br/>filelists and other by pkgid,<br/>updateinfo, group, modules"]
  m -- "Chunker.To: the lists<br/>in the spool" --> r["build.Assemble, sign<br/>with the virtual's key"]
  r --> p["publishRoot: files, built_seq,<br/>generation, inputs"]
```

| File | Responsibility |
|---|---|
| [class_virtual.go](../../internal/formats/rpm/class_virtual.go) | The class `virtual`: resolution `FirstMatch`, a local member's attached document as its `LocalDocument`, no merge on the request path |
| [handlers_virtual.go](../../internal/formats/rpm/handlers_virtual.go) | The gate of the merged metadata (`rpm_members_unreadable`, Q-RPM-67), a package by its own path through the resolver's artifact tiers, a member path (`handleMember`, Q-RPM-66), any other path from the first member (Q-RPM-71), the probes |
| [paths.go](../../internal/formats/rpm/paths.go) | `kindMember`: `<root>/members/<member tag>/<href>`, its root and the member's path; `isPackage`: a package of the layout or a member path of one, at any depth |
| [repodata/upstream.go](../../internal/formats/rpm/repodata/upstream.go), [files.go](../../internal/formats/rpm/repodata/files.go) | `Relocate` (a `primary` element at its member path, its other bytes kept), `ReadPackageIDs` (the elements of `filelists` and `other` by `pkgid`), `Chunker` (the merged elements compressed in frames of about a MiB, kept or handed to `To`), `Writer.AddChunk` and `AddChunks` (a frame, or a file of them, behind the head) |
| [formatdata/rpm/virtual_build.go](../../internal/formatdata/rpm/virtual_build.go) | `readVirtual`: the repository and the claims' digest between two catch-ups of the replica (Q-RPM-98720); `buildVirtual`: the roots, the retirement of a root no longer served, each member's `repomd.xml` (a local member's published one, a remote member's snapshot through `Indexer.Snapshot`), the inputs (the fingerprint and the local members' generations, Q-RPM-204) and `inputsUnchanged`, which a full build (a reindex, a restore) and one after a failed build pass (Q-RPM-68, Q-RPM-102), the keys, opened after the merge (Q-DEB-63060), the merge (a second time without the packages whose `filelists` or `other` entry does not read, `follow`; a package whose path below `members/` passes `rows.PathFits` is left out, `primary`), whose lists go to the spool (`lists`; `primary` through a staged file, since its head states the count) and the reasons `member_unavailable`, `member_invalid` and `member_withheld`, each with the member's name (`memberFault`; a local member withheld after a restore, whose build queues this one); `stillRefused`: a root refused for its members' size is not merged again while its inputs are the same |
| [formatdata/rpm/virtual_size.go](../../internal/formatdata/rpm/virtual_size.go) | `folderSize`: what the members add to the bounds a folder shares, compared after each member (`Indexer.Limits`, which a test lowers), and the reason `members_too_large` with its detail (Q-RPM-114530) |
| [formatdata/rpm/virtual_store.go](../../internal/formatdata/rpm/virtual_store.go) | The statements of [rpm_virtual.sql](../../internal/meta/postgres/queries/rpm_virtual.sql): the virtuals of a member (nested ones included), the roots a virtual must hold, the check, the due virtuals |
| [app/wire_rpm_virtual.go](../../internal/app/wire_rpm_virtual.go) | `rpmVirtualRepos` (the members in order with their delivery rules, the packages a member may serve, the serving versions and the members' delivery rules for the fingerprint through `virtualState` of [virtual_state.go](../../internal/app/virtual_state.go)), `rpmMemberFiles` (a local member's generated files), the claims hook; a change of a member's delivery rules enqueues through `buildsOnRules` of [wire_delivery_rules.go](../../internal/app/wire_delivery_rules.go) |

**The tables** ([00306_rpm_virtual.sql](../../internal/meta/postgres/migrations/00306_rpm_virtual.sql)). `rpm_roots` gains `inputs`, what
a root's last merge read, and `checked_at`, its last check; [00438](../../internal/meta/postgres/migrations/00438_rpm_refused_inputs.sql) adds `refused_inputs`, the
fingerprint a merge was refused for, which a publication clears (Q-RPM-114530). `rpm_remote_absent_roots` records a remote's root whose upstream
answered `404` for `repomd.xml`, with the time it was asked (Q-REPO-206350) and that of its next check: the shadowing lookup counts such a root as parsed and serving nothing,
a snapshot stored later deletes the record (Q-RPM-70), and one asked before an invalidation of the remote's missing files, which a change of
the credential or the headers writes, no longer counts (Q-REPO-192010). The parse and the build pass the address that answered, and the statement
inserts nothing for one the repository has left; another `remote.url` deletes every root and record (`DropRemoteTree`, Q-REPO-85600). A
parse that runs across that delete fails once, since its rows refer to a root that is gone (`putRemotePackages`); the job is tried again and
finds nothing to do. The table is transient. `upstream_repository_purge` is 00305's with the delete
of `rpm_remote_absent_roots` added.

**A member path is below its root.** A client resolves an `href` against the root's `baseurl`, so the merged `primary` names
`members/<member tag>/<href>` (`formats.MemberTag`) and the client asks `<root>/members/<member tag>/<href>`; the handler finds the
member by its tag (`formats.MemberByTag`) and serves `<root>/<href>` of that member after the plan of R-REPO-019 admitted it, from a
local member's items, a remote member's cache or, for a caller who may fill, its upstream. The published metadata name the path in
the form of the build that wrote them, so after an update that changes the form a virtual repository is built anew within
`rpm.virtual_index_interval`; until then, and for a client until its next refresh, a path of the old form answers `404`. A remote in front of
another Quader's virtual repository takes such a path as one of its upstream (`serveRemote`): whatever asks whether a remote's path is a
package asks `isPackage`, never `kindPackage`.

## A remote's keys on save

`validateRPM` of [validate_rpm.go](../../internal/repository/validate_rpm.go) checks `rpm.upstreamKeys` when the document is written and when
an unsaved connection test is asked, with `archiveCertificates`, which `deb.upstreamKeys` passes too
([Q-RPM-1870](../spec/formats/rpm.md#q-rpm-1870--a-remotes-upstream-keys-are-checked-on-save-as-debians-are)). `ParseArchiveKeys` of
[archive.go](../../internal/openpgp/archive.go) takes the key file as published: one valid key is enough, and text around the blocks is
passed over. An update that leaves the keys as they are does not check them again (`keysStand`, set by `checkUpdate`). An unsaved
connection test takes keys that have expired (`probeOnly`): its stage Signature names them
([Q-RPM-1873](../spec/formats/rpm.md#q-rpm-1873--a-connection-test-runs-with-a-key-that-has-expired-and-its-stage-signature-names-it)). A remote reads the
saved text with `ParseStoredArchiveKeys`; no reader of the setting may use the strict `ParseCertificates` or `ParseStoredCertificates`.
A save derives the read-only `rpm.upstreamKeyList`, each key with its end (`archiveKeyListOf`, shared with Debian).

`rpm.acceptExpiredKeys` ([Q-RPM-14500](../spec/formats/rpm.md#q-rpm-14500--a-remote-of-an-archive-accepts-keys-that-have-expired-since-by-a-setting-of-its-own)) is
the `KeyPolicy` both parsers take. `keysOf` hashes it with the text, so a stored pair is verified again when it is switched.

## A remote without keys

A remote of no preset, or of a preset whose keys were removed, holds no `rpm.upstreamKeys`. Its connection test asks `repomd.xml.asc`
beside the probe as always; where that holds a signature of a version the shared verifier reads (3, 4 or 6), `shippedOffer` of
[remote_shipped.go](../../internal/formats/rpm/remote_shipped.go) first tries the presets' keys, read once from their settings: the key
that verifies the pair at the test, and that the keys field keeps, is offered with the fact `shippedWith`, the preset's name, and the
form shows "Quader ships this key for the well-known registry …" in place of the sentence to compare the fingerprint
([Q-RPM-100](../spec/formats/rpm.md#q-rpm-100--without-keys-the-test-offers-the-key-quader-ships-that-the-signature-names)). Without
one, `ProbeWantsKey` of [remote_probe.go](../../internal/formats/rpm/remote_probe.go) asks the stage for `repomd.xml.key` (the contract's `ProbeKeyFile`,
[Q-REPO-678](../spec/repositories-and-proxy.md#q-repo-678--the-stage-signature-asks-the-key-file-beside-the-signature-and-may-offer-its-key)),
through the remote's client and the test's bound of 64 KiB. `withoutKeys` fails the stage with `rpm_upstream_keys_missing`
([Q-RPM-94](../spec/formats/rpm.md#q-rpm-94--without-keys-an-upstream-that-signs-fails-the-stage-signature)); `keyOffer` offers the one
certificate of the file that verifies the pair, armored alone, with its user ID, fingerprint and creation date
([Q-RPM-95](../spec/formats/rpm.md#q-rpm-95--the-test-offers-the-key-of-repomdxmlkey-the-administrators-click-puts-it-in-the-field)). The
form's `upstream-settings.ts` shows it under the failed stage; only **Use this key** writes it into the field.

A saved remote is named on its settings page instead: `UncheckedRoots` of
[remote_unchecked.go](../../internal/formats/rpm/remote_unchecked.go) judges the stored `rpm_remote_roots.signature` of each root
(`RemoteSignatures`, at most 1,000) by the same rule (`checkableSignature`), served by `GET …/upstream-signatures` through `rpmSignatures` of
[wire_rpm_index.go](../../internal/app/wire_rpm_index.go)
([Q-UI-2379](../spec/api-and-ui.md#q-ui-2379--a-remote-whose-stored-upstream-signature-no-key-checks-says-so-under-upstream)). The client
setup reads the same rows (`setupUpstream` of [setup_facts.go](../../internal/api/v1/setup_facts.go)); `metadataRest` of
[setup.go](../../internal/formats/rpm/setup.go) turns them into the fact `metadata`, for which the snippets carry a comment
([Q-RPM-27620](../spec/formats/rpm.md#q-rpm-27620--the-setup-of-a-remote-without-keys-says-what-its-metadata-rests-on)).

```mermaid
flowchart LR
  asc["GET repomd.xml.asc"] --> v4{"a v3, v4 or v6 signature?"}
  v4 -- "no (none, another version)" --> pass["passed"]
  v4 -- yes --> shipped{"a key Quader ships verifies it?"}
  shipped -- yes --> ship["failed, rpm_upstream_keys_missing<br/>+ offer the shipped key, shippedWith"]
  shipped -- no --> key["GET repomd.xml.key<br/>≤ 64 KiB"] --> ver{"a key verifies the pair?"}
  ver -- yes --> offer["failed, rpm_upstream_keys_missing<br/>+ offer /rpm/upstreamKeys"]
  ver -- "no, absent, too large" --> plain["failed, rpm_upstream_keys_missing<br/>no offer"]
```

## The presets' keys

Rocky Linux, AlmaLinux, CentOS Stream and openSUSE sign each root's `repomd.xml` with a detached `repomd.xml.asc`; their presets carry
the release keys as `rpm.upstreamKeys`, so that a remote made from one verifies from its first request (Q-RPM-61). The same keys sign the
packages, so [release.go](../../internal/signatures/shipped/release.go) ships them as the anchors `rocky-keys`, `almalinux-keys`,
`centos-stream-keys` and `opensuse-keys` ([Q-SIG-516](../spec/signatures.md#q-sig-516--the-rpm-presets-release-keys-are-shipped-as-anchors),
[Q-SIG-517](../spec/signatures.md#q-sig-517--opensuses-key-is-shipped-as-an-anchor), with the package of each release that showed it).
openSUSE Leap carries SUSE Linux Enterprise's packages signed by SUSE and its Backports signed by openSUSE's build service, so the
preset `opensuse` carries those keys too (`SUSE` and `OpenSUSE` of [keys.go](../../internal/formats/rpm/keys/keys.go),
[Q-RPM-97](../spec/formats/rpm.md#q-rpm-97--opensuses-preset-carries-suses-and-opensuses-backports-keys)), and SUSE's ship as an anchor of
their own, `suse-keys` ([Q-SIG-519](../spec/signatures.md#q-sig-519--suses-package-keys-are-shipped-as-their-own-anchor), with the count
of Leap's packages per key). Fedora and EPEL publish no `repomd.xml.asc`: those presets carry none.

openSUSE signs its metadata and packages, and CentOS Stream 9 its packages, in version 3 signature packets, which the OpenPGP module
refuses; [packets.go](../../internal/openpgp/packets.go) reads them into the module's signature and checks them under the rules of version 4,
RSA by a version 4 key alone ([Q-RPM-89](../spec/formats/rpm.md#q-rpm-89--quader-reads-version-3-signatures-and-opensuses-preset-carries-its-key)).
A version 3 packet, and a version 4 packet without the issuer fingerprint subpacket, name the key by its key ID, the fingerprint's last
16 digits, which a refusal and `rpm.signatureKey` show
([Q-RPM-90](../spec/formats/rpm.md#q-rpm-90--a-signature-that-names-no-fingerprint-is-named-by-its-key-id)).

```mermaid
flowchart LR
  src["the distribution's HTTPS source"] -- "download, untrusted:<br/>own empty folder" --> gpg["gpg --show-keys"]
  second["a second published place"] -- "the fingerprint" --> cmp{"same?"}
  gpg --> cmp
  cmp -- "yes" --> file["keys/&lt;distribution&gt;.asc"]
  file --> test["TestR_RPM_017_TheKeysOfThePresets:<br/>fingerprint pinned, expiry 90 days ahead"]
  file --> live["checked once against the live<br/>repomd.xml.asc of every root"]
  file --> anchor["shipped anchor of the preset<br/>(internal/signatures/shipped)"]
```

| File | Fingerprint | Source | Second place |
|---|---|---|---|
| `rocky-8.asc` | `7051 C470 A929 F454 CEBE 37B7 15AF 5DAC 6D74 5A60` | `https://dl.rockylinux.org/pub/rocky/RPM-GPG-KEY-Rocky-8` | `https://rockylinux.org/keys` |
| `rocky-9.asc` | `21CB 256A E16F C54C 6E65 2949 702D 426D 350D 275D` | `https://dl.rockylinux.org/pub/rocky/RPM-GPG-KEY-Rocky-9` | `https://rockylinux.org/keys` |
| `rocky-10.asc` | `FC22 6859 C086 0BF0 DDB9 5B08 5B10 6C73 6FED FC85` | `https://dl.rockylinux.org/pub/rocky/RPM-GPG-KEY-Rocky-10` | `https://rockylinux.org/keys` |
| `almalinux-8.asc` | `BC5E DDCA DF50 2C07 7F15 8288 2AE8 1E8A CED7 258B` | `https://repo.almalinux.org/almalinux/RPM-GPG-KEY-AlmaLinux-8` | `https://almalinux.org/security/` |
| `almalinux-9.asc` | `BF18 AC28 7617 8908 D6E7 1267 D36C B86C B86B 3716` | `https://repo.almalinux.org/almalinux/RPM-GPG-KEY-AlmaLinux-9` | `https://almalinux.org/security/` |
| `almalinux-10.asc` | `EE6D B7B9 8F5B F5ED D9DA 0DE5 DEE5 C11C C2A1 E572` | `https://repo.almalinux.org/almalinux/RPM-GPG-KEY-AlmaLinux-10` | `https://almalinux.org/security/` |
| `centos-official.asc` | `99DB 70FA E1D7 CE22 7FB6 4882 05B5 55B3 8483 C65D` | `https://www.centos.org/keys/RPM-GPG-KEY-CentOS-Official-SHA256` | `https://www.centos.org/keys/`; the same bytes as `RPM-GPG-KEY-centosofficial-SHA256` of the `centos-stream-release` package's dist-git on gitlab.com |
| `opensuse.asc` | `AD48 5664 E901 B867 051A B15F 35A2 F86E 29B7 00A4` | `https://download.opensuse.org/tumbleweed/repo/oss/repodata/repomd.xml.key`, the same bytes as the content host's | `https://keys.openpgp.org` (the same fingerprint); on 2026-12-17 the same bytes as `gpg-pubkey-29b700a4-6a17fa38.asc` of the `openSUSE-build-key` package on src.opensuse.org |
| `opensuse-backports-sle15.asc` | `F044 C2C5 07A1 262B 538A AADD 8A49 EB03 25DB 7AE0` | `https://build.opensuse.org/projects/openSUSE:Backports:SLE-15-SP6/signing_keys/download?kind=gpg` | the same bytes as Leap 15.6's `update/leap/15.6/backports/repodata/repomd.xml.key` and `gpg-pubkey-25db7ae0-645bae34.asc` of Leap 16.0's `openSUSE-build-key`; on 2026-12-30 both places served the same bytes still, which expire on 2027-05-09 |
| `opensuse-backports-sle16.asc` | `BF3F 9A67 D3A2 FF98 A73F 5E07 488C 583D 287A 0027` | `https://build.opensuse.org/projects/openSUSE:Backports:SLE-16.0/signing_keys/download?kind=gpg` | the same bytes as `gpg-pubkey-287a0027-682477e3.asc` of Leap 16.0's `openSUSE-build-key` |
| `suse-sle12-sle15.asc` | `FEAB 5025 39D8 46DB 2C09 61CA 70AF 9E81 39DB 7C82` | `gpg-pubkey-39db7c82-66c5d91a.asc` of Leap 16.0's `suse-build-key`, SUSE's package | `https://www.suse.com/support/security/keys/`: the same key packets |
| `suse-sle15.asc` | `7F00 9157 B127 B994 D5CF BE76 F74F 09BC 3FA1 D6CE` | `https://updates.suse.com/SUSE/Products/SLE-BCI/15-SP6/x86_64/product/repodata/repomd.xml.key` | the same bytes as Leap 15.6's `update/leap/15.6/sle/repodata/repomd.xml.key`; the same fingerprint on SUSE's keys page |
| `suse-sle16.asc` | `1C59 D66F CD52 563A 1693 3DBC FEC2 8EAF 09D9 EA69` | `https://updates.suse.com/SUSE/Products/SLE-BCI/16.0/x86_64/product/repodata/repomd.xml.key` | the same key packets as `gpg-pubkey-09d9ea69-68595a8c.asc` of Leap 16.0's `suse-build-key` and `openSUSE-build-key`; the same fingerprint on SUSE's keys page |

Obtained and checked on 2026-12-17. Each file is the distribution's own, byte for byte, except `almalinux-8.asc`: AlmaLinux's file also
holds the key that expired on 2024-01-12 (`5E9B 8F56 17B5 066C E920 57C3 488F CF7C 3ABB 34F8`), which the strict parse of
`rpm.upstreamKeys` refuses, so the file is the one current key exported alone (`gpg --armor --export`). The live `repomd.xml` and
`repomd.xml.asc` of Rocky Linux and AlmaLinux 8, 9 and 10 and of CentOS Stream 9 and 10 were verified once with these keys by
`internal/openpgp`; openSUSE's key was obtained on 2026-12-18 and verified the version 3 signatures of Tumbleweed's, Leap 16.0's and
Leap 15.6's `repomd.xml` the same way. Leap 15.6's pair is committed under [keys/testdata](../../internal/formats/rpm/keys/testdata/)
for `TestR_RPM_017_OpenSUSEsKeyVerifiesItsVersion3Signature`. SUSE's and the Backports' keys were obtained on 2026-12-18; gpg verified
with each the header signature of one of Leap's packages, which
[TestR_SIG_017_LeapsPackagesVerifyWithTheOpenSUSEAndSUSEKeys](../../internal/signatures/scheme/openpgp/rpm_test.go) keeps, and Quader's
check the `repomd.xml` of `update/leap/15.6/sle` and `update/leap/15.6/backports`. SUSE's keys page lists the 2023 key and SUSE Linux
Enterprise 16's with expiries of 2027; SUSE's own files carry the extended ones of 2029, so the leaf takes those.

**Renewing a key.** A distribution that rotates or extends a key is a release of Quader: fetch the file again in an empty folder, read it
with `gpg --show-keys` only, check the fingerprint at the second place, replace the file and the pinned fingerprint in
[keys_test.go](../../internal/formats/rpm/keys/keys_test.go), and update this table; a key added or removed changes the anchor's count in
[snapshot_test.go](../../internal/signatures/shipped/snapshot_test.go) too. The test fails 90 days before a key expires.
A key its distribution no longer renews stays, so that what it signed keeps its signer's name; the test lists it as ended, with its date.

## Setup and screens

```mermaid
flowchart LR
  page["Set up client<br/>field Folder"] -- "client-setup?root=" --> api["setup_facts.go"]
  api -- "units of the index" --> idx[("rpm_roots")]
  api -- "SetupRepo" --> facts["setup.go SetupFacts<br/>roots, root, facts"]
  facts --> tpl["SetupTemplates<br/>dnf, zypper"]
  dlg["Upload package<br/>folder, depth"] -- "PUT &lt;folder&gt;/&lt;file&gt;.rpm<br/>upload token" --> put["upload.go"]
  ver["version page"] -- "View.Describe" --> desc["view.go, repodata/describe.go<br/>one package's stored primary and other"]
```

| File | Responsibility |
|---|---|
| [setup.go](../../internal/formats/rpm/setup.go) | The clients dnf and zypper, their snippets (Q-RPM-29, Q-RPM-30; zypper's makes the key's folder, Q-RPM-78), `SetupRoot` (a folder's shape) and `SetupFacts` (the folders offered and the one named, which keys check a remote, whether the preset's distribution signs its metadata for zypper's `repo_gpgcheck`, the dist tag and architecture of the publish example's file; Q-RPM-72, Q-RPM-79, Q-RPM-80), the preset's roots |
| [guide.go](../../internal/formats/rpm/guide.go), [guide/](../../internal/formats/rpm/guide/) | The guide's ten sections (R-RPM-025) |
| [setup_facts.go](../../internal/api/v1/setup_facts.go) | The API's side of the contract's `SetupFacter`: the query `root`, the index's units read (`setupUnits`: of a virtual repository without an index those of the local members the caller may read), `root` and `roots` of the answer |
| [upload.go](../../internal/formats/rpm/upload.go) `ScreenPublish` | The screen's upload token for the protocol's base (Q-RPM-73) |
| [view.go](../../internal/formats/rpm/view.go) `Describe`, [repodata/describe.go](../../internal/formats/rpm/repodata/describe.go) | A local version's facts from its stored entries: the first binary package's, with its requirements and provides named by its architecture, five changelog entries (Q-RPM-74). `RpmDescribe` reads the rows of a version's files, `RpmDescribeFrames` the frames of that one package, `other` for the page alone. `Summary` ends at the summary, for a list; `Describe` at the first file |
| [repodata/listed.go](../../internal/formats/rpm/repodata/listed.go) | A list of more than 200 requirements or provides cut to the package's own names and ten of a kind, with the counts, in bounded memory (Q-RPM-60600) |
| [rpm-upload-dialog.ts](../../web/src/app/features/repositories/content/rpm-upload-dialog.ts), [rpm-api.ts](../../web/src/app/api/rpm-api.ts) | The dialog: the folder with the repository's folders offered, its shape and depth checked before the `PUT` |
| [client-setup.ts](../../web/src/app/features/setup/client-setup.ts) | The field Folder of any format whose answer holds `roots` (Q-UI-2359) |
| [format-settings.ts](../../web/src/app/features/repositories/format-settings.ts) `only`, `omit` | `rpm.paths` under Members once a remote member is chosen (Q-UI-2360) |
| [repository-signing-keys.ts](../../web/src/app/features/repositories/repository-signing-keys.ts) `keyRefetchCommand` | The command that fetches the key file again while a next key is announced (Q-RPM-75) |
| [version-metadata.ts](../../web/src/app/views/packages/version-metadata.ts) | `rpmFacts`, `rpmDependencies`, `rpmChangelog`: the version page's blocks; RPM's words for its scripts are in [script-words.ts](../../web/src/app/views/packages/script-words.ts) |
| [rpm.ts](../../web/e2e/renders/rpm.ts) | The renders' seed (a local of depth 2, a remote of Rocky Linux, a virtual over both; a package written by `rpm()`) and the walks |

## Endpoint exposure and the cut for a caller who may not fill

A local or a virtual root's `repodata/` is cut from its published generations at the request on an endpoint with exposure rules
(R-RPM-029), and a virtual's for a caller who may not fill a remote member on any endpoint (Q-RPM-98); a remote is exposed whole
(Q-RPM-92). Nothing is stored and no job runs: the replica's rendition cache keeps the cut, and `RenditionCache.Load` renders each key
once while in flight (Q-ARCH-1360).

```mermaid
flowchart LR
  rq["GET repodata/repomd.xml"] --> sg["serveGenerated<br/>Authorize, virtualGate"]
  sg --> nx["newExposer: the view (rules),<br/>the remote members not filled (Plan.MayFill)"]
  nx -- "neither" --> pub["the published file"]
  nx --> sx["serveCut"]
  sx -- "tree/&lt;sha of the published repomd.xml&gt;[/cached-&lt;members, state&gt;]" --> rc[("rendition cache<br/>Load: once in flight")]
  sx -. "members not filled:<br/>CacheState once per period, CachedPackages per cut" .-> held["their cached<br/>package files"]
  held -.-> cut
  sx --> cut["build.Expose: primary rows kept,<br/>filelists and other by pkgid"]
  cut --> md["build.ExposedRepoMD<br/>revision of the source; attached<br/>documents passed without rules"]
  md --> sign["ExposedStore.SignRepoMD<br/>(data port, custody's Signers)"]
  f["GET repodata/&lt;sha&gt;-&lt;type&gt;.xml.zst"] -- "the published file, else file/&lt;path&gt;[/without-&lt;members&gt;],<br/>else the cut of each retained generation" --> rc
```

| Who | What `repomd.xml` they read |
|---|---|
| Endpoint with rules | the cut to its view, without attached documents; of a virtual also without the uncached packages of the members not filled |
| Endpoint without rules, a virtual's caller who may not fill a remote member (`cacheFillAction`, `cache_fill: false`) | the cut to what those members cache, with the published attached documents |
| Anyone else | the published file: no cut, no statement |

| File | Responsibility |
|---|---|
| [exposure.go](../../internal/formats/rpm/exposure.go) | The adapter: `Dimensions` (packages, versions, the remote whole, `Documents`), the range of rpm's comparisons (Q-RPM-91) |
| [exposed_files.go](../../internal/formats/rpm/exposed_files.go) | `Unexposed` (`formats.PathExposer`): the raw files and the items operations decide a package file by the `<EVR>` of its row, its epoch included; `Store.PathVersions` reads a page's rows in one statement, a local repository's, a remote's and the versions of the files a remote stores and its lists name no longer (Q-RPM-114800) |
| [exposed.go](../../internal/formats/rpm/exposed.go) | `serveCut`: the cut's `repomd.xml` and `.asc` of the current generation, a metadata file of any retained generation, the cache keys (Q-RPM-93); `newExposer`: the members not filled (Q-RPM-98); `holds`, `observe`, `cacheState`, `readHeld`: what they cache, its state once per period (Q-RPM-96, Q-RPM-99); `attached` |
| [handlers.go](../../internal/formats/rpm/handlers.go) `serveGenerated`, `handleFile` | Which request is cut; the other files of a tree answer `404` on an endpoint with rules |
| [build/expose.go](../../internal/formats/rpm/build/expose.go) | `Expose` (a generation's three files cut by a `Keep`, written in memory by `inMemory`, so the same input gives the same bytes) and `ExposedRepoMD` |
| [store.go](../../internal/formats/rpm/store.go) `ExposedStore`, [formatdata/rpm/exposed.go](../../internal/formatdata/rpm/exposed.go) | The published generations of a root, newest first; the signature of a `repomd.xml` by the repository's keys, which the format never holds; `CacheState` and `CachedPackages`, one statement each for every remote member of the root ([rpm_virtual.sql](../../internal/meta/postgres/queries/rpm_virtual.sql)) |
| [documents.go](../../internal/formats/rpm/documents.go) | The attached documents answer `404` on an endpoint with rules |
| [handlers_virtual.go](../../internal/formats/rpm/handlers_virtual.go) `memberVersion`, `membersVersions` | A member path decided on the member row's `<EVR>` with its epoch, and on the version a remote stored the package with where its lists name it no longer (`storedVersion`, Q-RPM-114800) |

**The ceiling.** A root's metadata name no package; `Documents` makes the decision point decide such a path as the repository's (an
enabled rule of it exposes it), while the grants still decide the path itself ([endpoints.md](endpoints.md#exposure-r-ep-012-to-r-ep-014),
Q-EP-115). Every path without a package must therefore be cut, a key, or a `404` on an endpoint with rules: a new route of the kind
keeps that.

**Members not filled.** `newExposer` takes every active remote member on an endpoint that does not fill, and on one that fills those the
plan of the root's `repomd.xml`, for every request of the root, holds without `MayFill`, decided in process. The cut keeps such a member's package element only where the
member caches the file at its member path (`parsePath` of `members/<member tag>/<href>` below the root) with the element's SHA-256. A fill
through another endpoint or a cleanup changes the cache while the published generation stays, so `observe` hashes the members' ids and
their `CacheState` (per member the count of its live `.rpm` files below the root and the sum of their ids) into the `tree/` and `files/`
keys; `cacheState` reads it once per `virtual.mergedMetadataTtlSeconds`, in periods counted from the epoch (key `cache-state/<ids>/…`);
`readHeld` reads the files themselves once per cut. A cut file's key is `file/<path>` with the set,
`/without-<ids>`, and without the state: its path names its digest, and a client that read `repomd.xml` before the caches changed finds its
files while they are kept.

**Cost.** The first request of a cut per replica reads the published `primary`, `filelists` and `other`, renders the cut and signs it:
4.4 to 12.1 s and 1.1 to 2.3 GB allocated in total, at most about 150 MiB held at once (EPEL), for every package of a root of 1,887 to
26,820 packages (measured, [Q-RPM-35381](../spec/formats/rpm.md#q-rpm-35381--a-replica-runs-at-most-three-cuts-at-a-time)).
Concurrent requests of one key wait for it. A replica runs at most `maxCuts` (3) at a time: `expose` takes a slot of the `Format` value under
the request's context. Each cut file is kept under its path and the set of members not filled; the list of a generation carries the bytes of a file
the cache did not keep (above an eighth of `cache.rendition_bytes`), so requests in flight share it and a later one cuts again. A build,
a rule change, a key change, another set of members not filled and a change of their caches (at most once per period) give new keys;
every entry lives at most an hour.

## The leaves

Four leaves under `internal/formats/rpm/` (RPM-3) read an RPM package as rpm reads it, order versions as rpm orders them, write a
repository's metadata as createrepo_c 1.2.6 writes it and read and merge an upstream's metadata within bounds, so that the format, its data
port and its jobs read a package one way. They declare themselves leaves in [layers.go](../../internal/archtest/layers.go); of Quader's
packages, `repodata` imports `rpmfile`, `rpmver` and `formats/untrusted`, `rpmfile` the leaf `workmem`, the other two none.

```mermaid
flowchart LR
  P["package bytes<br/>(an upload, a fill)"] --> R["rpmfile.Read: lead, signature header,<br/>header; every count and offset<br/>checked before it is used, what it<br/>will hold charged before it is held"]
  R --> E["repodata.Render: the three entries<br/>of the package, createrepo_c's rules,<br/>each written into its zstd frame"]
  E --> W["repodata.Writer: head frame, the<br/>package frames, tail frame"]
  W --> M["repodata.RepoMD: repomd.xml<br/>over the files' Data"]
  U["an upstream's repomd.xml<br/>and primary"] --> S["ReadRepoMD, ReadPrimary:<br/>streamed, bounded, one row per package"]
  S -- "an entry that does not read" --> X["left: counted, or nil: refused"]
  S --> G["Merge, MergeUpdateinfo,<br/>MergeComps, MergeModules"]
```

| File | Responsibility |
|---|---|
| [rpmfile/rpmfile.go](../../internal/formats/rpm/rpmfile/rpmfile.go) | `Read(ctx, r)`: the lead, the signature header and its padding, the header, each read ended by the context; the `Package` of the tags the metadata needs (identity, text, sizes, the six dependency kinds and the four weak ones, files, the newest ten changelog entries, the payload digests, the signature tags), the header's byte range; `ReadSignatures` (the lead and the signature header only) and `HeaderSignatures` (each signature packet once); the bounds of R-RPM-003 as constants; `pathBytes`, the file list's bound before a path is joined; the charges to `workmem` (R-RPM-003, R-RPM-030, Q-RPM-36, Q-RPM-37, Q-RPM-206, Q-RPM-207) |
| [rpmfile/header.go](../../internal/formats/rpm/rpmfile/header.go) | One header structure: the magic, the index read before the store, the store read as its bytes arrive, each entry's type, count, alignment and end, strings ended by NUL and, but for a script's text, at most 64 KiB, a tag with one value (an entry that repeats another is read once, Q-RPM-60580), no two entries over the same bytes, the sum of the data walked at most the store (`readIndex`); `listCost`; the typed accessors |
| [rpmver/rpmver.go](../../internal/formats/rpm/rpmver/rpmver.go) | `Compare` (rpmvercmp with `~` and `^`), `EVR`, `ParseEVR`, `CompareEVR`, `EVR.String` (the epoch only when not zero), `ValidName` (R-RPM-004) |
| [repodata/render.go](../../internal/formats/rpm/repodata/render.go), [deps.go](../../internal/formats/rpm/repodata/deps.go) | `Render`: a package's `<package>` element of `primary.xml`, `filelists.xml` and `other.xml`, byte for byte as createrepo_c writes it; the dependency filters, the changelog rules, the text cleaning and the escaping; a dependency is made as it is written and an entry goes straight into its frame (`frameOf`), so neither is held whole (R-RPM-005, Q-RPM-1750) |
| [repodata/entry.go](../../internal/formats/rpm/repodata/entry.go) | `entryWriter`: counts an entry's bytes and its current token while it is written, as `guard` of stream.go counts them when it is read; past a bound the refusal names the part of the package (`partOf`). An element that can grow long gets its words there (Q-RPM-2900) |
| [repodata/files.go](../../internal/formats/rpm/repodata/files.go) | `Frame`, `frameOf` (a frame compressed as it is written), `Writer` (a metadata file from its frames, its checksum and size), `Attached` (a group, module or advisory file), `RepoMD` (R-RPM-005) |
| [repodata/stream.go](../../internal/formats/rpm/repodata/stream.go) | `Decompress` by the location's suffix (zchunk by [zchunk.go](../../internal/formats/rpm/repodata/zchunk.go), Q-RPM-214), `Limits`, the streaming reader over `encoding/xml` with its token, element and depth bounds (R-RPM-016, Q-RPM-38): `notRead` is the fault of one entry, any other error the file's; `guard` cuts a token past its bound so that the decoder still finds the end of the entry ([Q-RPM-9710](../spec/formats/rpm.md#q-rpm-9710--an-entry-of-an-upstreams-lists-that-does-not-read-costs-only-itself)); the lengths of a package's values as constants the upload shares; `EntryBytes`, the bound of an entry Quader writes (Q-RPM-2900) |
| [repodata/names.go](../../internal/formats/rpm/repodata/names.go) | `renamer`: an entry under other prefixes written with those of a merged file (Q-RPM-9710) |
| [repodata/root.go](../../internal/formats/rpm/repodata/root.go) | `Limits.Root` and `MergedBytes`: what a local root and a merged list may hold; `RootSums` and `Excess`, the bound a root's sums pass (Q-RPM-4250) |
| [repodata/upstream.go](../../internal/formats/rpm/repodata/upstream.go) | `ReadRepoMD` (checksum kinds, relative locations, one entry per type), `Lists` (a list and its zchunk form), `Named` (what `CheckAddresses` holds a file to, Q-RPM-216) and `ReadPrimary` (a `PackageRow` per package with the element's own bytes; each element once, the lengths, and the sum of what a reader keeps, `PackageRow.KeptBytes`) (R-RPM-016, Q-RPM-209) |
| [repodata/merge.go](../../internal/formats/rpm/repodata/merge.go) | `Merge` (a NEVRA once, the first member wins, a claimed name only from its owner), `MergeUpdateinfo`, `MergeComps`; a member's document is a `Document`, opened when the merge comes to it (R-RPM-019, R-RPM-020, Q-RPM-40) |
| [repodata/modules.go](../../internal/formats/rpm/repodata/modules.go) | `eachModule`, the one reader of a modules file for `CheckAttached` and `MergeModules`: a document at a time, bounded and scanned before the YAML module sees it, its tree charged and dropped, its identity read from the nodes (Q-RPM-39, Q-RPM-210) |
| [rpmtest/rpmtree](../../internal/formats/rpm/rpmtest/rpmtree/rpmtree.go) | `Render`, a generation with its lists in memory; `Build`, a root of an upstream tree for the remote's tests: packages and attached documents, `repodata/` as the build renders it, a signed `repomd.xml`, a forged package on request |
| [rpmtest/rpmtest.go](../../internal/formats/rpm/rpmtest/rpmtest.go) | `Build` of a small package from a `Spec` (with `PayloadDigest` its payload's SHA-256 in the header), `BuildSigned` with signature tags made of the header's bytes, and `Header`, `Lead`, `Signature`, `FileOf` for hand-made broken ones; its payload is no cpio archive, so rpm installs none of them |

**What is rpm's and createrepo_c's and what is Quader's.** The header layout, the tag numbers and types, rpmvercmp and the name grammar are
rpm 6.1's. Which dependencies enter `primary.xml`, the `pre` mark, the `libc.so.6` entry, the epoch split, the primary files, the ten
changelog entries and the cleaning of text are createrepo_c 1.2.6's, read from its source and pinned by the goldens. Quader's own: the
bounds (64 KiB signature header, 32 MiB header, 1,000,000 entries and array items, 64 KiB strings but a script's text, 64 MiB of joined paths), the refusal of a
header two readers could read differently (Q-RPM-36), MD5 refused in an upstream's `repomd.xml`, the bounds of an upstream's XML (Q-RPM-38),
of a package's values and of the rows a reader keeps (Q-RPM-209), of an entry it writes (Q-RPM-2900), of what a local root lists (Q-RPM-4250), of a module document (Q-RPM-210), and the merge keys of comps and modules
(Q-RPM-39, Q-RPM-40).

**An entry that does not read.** The readers of an upstream's lists take a callback `left`. With one, the entry is left out and told to it;
with nil, the file is refused. `ReadPrimary` tells it the names the entry says for itself too (`watch`, which sees the entry to its end);
`parsePrimary` stores them with the root (`rpm_remote_roots.left_out`), and `ServesName` counts them as served. Pass nil for what Quader wrote (a local member's lists, the cut of an endpoint) and a callback that counts for
what somebody else wrote.

**Errors.** `rpmfile.Read` returns an `*Error` (`errors.Is(err, ErrMalformed)`) naming the part (lead, signature, header) and the rule,
which the format answers with `422 rpm_malformed`; the readers of `repodata` return an `*Error` under `ErrInvalid` naming the file and the
rule. A failure of the source, the end of the context and the memory guard's refusal (`503 server_busy`) pass through.

## Package signatures

A package's signatures are its publisher's, made by `rpmsign --addsign` over the header (R-RPM-030). The format names them; the platform
checks and trusts them as every format's ([signatures.md](../spec/signatures.md)).

| Step | Where | What |
|---|---|---|
| Upload | `propertiesOf` of [upload.go](../../internal/formats/rpm/upload.go) | `rpm.signatureKey`: the fingerprints the packets claim, or the key ID where a packet names no fingerprint (Q-RPM-53, Q-RPM-90) |
| Commit | `Detect` of [signatures.go](../../internal/formats/rpm/signatures.go) | `rpmfile.ReadSignatures`, then one candidate per packet of `HeaderSignatures` (Q-RPM-51): the packet as bytes, the package as the subject, the content `rpm-header` |
| Worker | `rpmHeader` of [openpgp/rpm.go](../../internal/signatures/scheme/openpgp/rpm.go) | `rpmfile.Read` of the stored package, the payload hashed against every digest the header names, then the header's bytes into the signature's digest (Q-SIG-510) |
| Download | `Gate` | a package is a `GateArtifact`; everything else `GateNone` |

## The fixtures

[testdata/](../../internal/formats/rpm/testdata/) holds one binary and one source package built by rpmbuild and the metadata createrepo_c
wrote for them (`createrepo/`, decompressed), with each package's `rpm -qp --queryformat` answer. They are rebuilt by
[make-fixtures.sh](../../internal/formats/rpm/testdata/make-fixtures.sh) in a Fedora image pinned by digest (rpm 6.1.0, createrepo_c
1.2.6), with a fixed `SOURCE_DATE_EPOCH`, build host and revision, so a rebuild changes only what a new tool version changes.
`testdata/signed/` holds the binary package signed by rpmsign (format 4, `RSAHEADER`) and an empty package of format 6 signed with two
keys (`OPENPGP`), the keys' public halves and `rpm -Kv`'s answer for each; [make-signed-fixture.sh](../../internal/formats/rpm/testdata/make-signed-fixture.sh)
makes them with new keys in the same image and keeps no private key. `createrepo/*.zck` are zchunk forms of the committed `primary`, one with a
trained dictionary, written by [make-zchunk-fixtures.sh](../../internal/formats/rpm/testdata/make-zchunk-fixtures.sh) (zchunk 1.5.5).
`createrepo/primary.sqlite.bz2` is the same list as `createrepo_c --database` writes it, kept as written.

## Tests

| Tier | Package: what | Data | Package seconds (measured 2026-12-17) |
|---|---|---|---|
| Unit | `rpmfile`: the fixtures read as `rpm -qp` reads them, the header range against createrepo_c's, truncation, the bounds refused before the bytes are read (a counting reader), an index that names the same bytes again and again, the file list at and past its bound, the charges before what they charge, every tag rule, an entry that repeats another, the test writer read back (`TestR_RPM_003_*`); `FuzzR_RPM_003_Read` with the fixtures and test packages as seeds | the two fixtures (9.4 and 11.1 KB), packages of a few hundred bytes | 0.19 |
| Unit | `rpmver`: rpm's own `tests/rpmvercmp.at` table (91 rows), the EVR order and string, the name grammar (`TestR_RPM_004_*`) | strings | 0.17 |
| Unit | `repodata`: the entries of both fixtures equal to createrepo_c's byte for byte, the frames read as one document, the dependency and text rules, `repomd.xml` (`TestR_RPM_005_*`); the upstream readers and their hostile cases, an entry that does not read and other prefixes ([unread_test.go](../../internal/formats/rpm/repodata/unread_test.go)) (`TestR_RPM_016_*`), `FuzzR_RPM_016_ReadPrimary`; the merges (`TestR_RPM_019_*`, `TestR_RPM_020_*`) | the fixtures and goldens (12.6 KB), documents of a few hundred bytes | 0.21 |
| Unit and kit | `formats/rpm`: the kit over the local class (`TestR_RPM_001_Conformance`), the paths and roots (`TestR_RPM_002_*`), the sort key (`TestR_RPM_004_TheSortKeyOrdersAsRpm`), the upload, its refusals and the file name (`TestR_RPM_009_*`), once (`TestR_RPM_010_*`), delete and restore (`TestR_RPM_013_*`), the key files (`TestR_RPM_006_*`), the errors and the `401` (`TestR_RPM_014_*`); an in-memory twin of the data port (`mem_test.go`) | packages of a few hundred bytes written by `rpmtest` | 0.37 |
| Unit | `formats/rpm` (RPM-5): the attached documents and the upload's `changeSeq` against the twin (`TestR_RPM_011_AttachedDocuments`, `TestR_RPM_012_*`), the Bastion's view of the routes (`TestR_BAS_141_*`); `rpm/build`, `repodata`, `formatdata/rpm`: a generation, the retention, `CheckAttached`, `RelocatePrimary`, the depth's check | packages of a few hundred bytes, documents of a few dozen bytes | under 1 together |
| Unit | `formats/rpm` and `signatures/scheme/openpgp`: the signatures of both signed fixtures named, verified by their keys as `rpm -Kv` named them, `no_key` with another; a packet in two tags once; the gate and the attestation; a changed payload `digest_mismatch`, a header without a payload digest `version_unsupported`, a package above the bound `limits_exceeded` (`TestR_RPM_030_*`) | the signed fixtures (9.4 and 6.6 KB), packages of a few hundred bytes signed in the test | each test under 0.01 |
| Integration | `rpmlocal`: the upload through the authentication stage, the row, the properties and the root's mark in PostgreSQL, once per root, the refusal of `/files/`, delete, restore and purge with the item's cascade, the key files from the custody (`TestR_RPM_009_R_RPM_013_*`, `TestR_RPM_007_*`); the gate passes the signed fixture and refuses an unsigned package (`TestR_RPM_030_*`, 1.2) | about twenty packages of a few hundred bytes, the signed fixture | 8.1 (RPM-4); RPM-10's case 1.2 more |
| Integration | `rpmlocal` (RPM-5): a root's signed metadata, documents, a delete and a restore in the next generation, the rotation (`TestR_RPM_005_R_RPM_006_R_RPM_008_R_RPM_011_*`, about 7 s); fifty uploads in parallel and a stopped build (`TestR_RPM_012_*`, about 7 s); the change of the depth (`TestR_RPM_002_*`, about 4.5 s) | fifty-odd packages of a few hundred bytes | about 19 more |
| Unit and kit | `formats/rpm` (RPM-6): a tree passed through, the snapshot and the digests, the upstream keys, a cached package as its version, the shadowing lookup, the probe (`TestR_RPM_015_*`, `TestR_RPM_016_*`, `TestR_RPM_017_*`, `TestR_RPM_018_*`, `TestR_REPO_065_WhatAProbeOfRPMIs`); the kit's remote checks (`TestR_RPM_001_Conformance`) | a root of up to four packages of a few hundred bytes written by `rpmtree`, its `repomd.xml` signed by a key generated once per run | each under 0.01; the kit 0.05 |
| Integration | `rpmremote` (RPM-6): the pass-through with the stub's counts, the parse's rows and the catalogue's search, a forged package refused, the upstream keys (stored pair kept, `502` without one, served without keys), a changed `repomd.xml` after its period (`TestR_RPM_015_R_RPM_016_R_RPM_017_*`) | the counting stub [test/rpmstub](../../test/rpmstub/stub.go): three packages of about 510 bytes and a fourth it publishes, 5.8 KB with the metadata | 6.7 to 16.2 for the package on four local runs, the test's body 5 to 11 |
| Unit | `formats/rpm`, `rpm/keys`, `proxy/upstream` (RPM-7): every embedded key read strictly with its pinned fingerprint and 90 days of life (`TestR_RPM_017_TheKeysOfThePresets`); the presets (`TestR_RPM_018_ThePresets`); the hint and the stage Signature's verdicts (`TestR_RPM_018_TheConnectionTestsStages`); a `repomd.xml` named by SHA-512 (`TestR_RPM_016_TheSnapshotAndTheDigests`); the stage reading a detached signature beside the probe (`TestR_REPO_024_AFormatsSignatureStageReadsTheSignatureBesideTheProbe`) | the seven key files (13 KB), a root's `repomd.xml` of a few hundred bytes signed in the test | each under 0.02 |
| Integration | `rpmremote` (RPM-7): an unsaved remote's connection test against the stub, verified and refused by another key (`TestR_RPM_015_R_RPM_016_R_RPM_017_R_RPM_018_*`, the subtest `R-RPM-018 …`); without keys failed with `rpm_upstream_keys_missing` and the stub's `repomd.xml.key` offered (RPM-KEYS-FORM) | the stub's `repomd.xml`, `.asc` and `.key`, about 3 KB a test | 0.01 the subtest |
| Unit | `formats/rpm`, `proxy/upstream`, `outbound` (RPM-KEYS-FORM): when the stage wants the key file, the offer of the key that verifies the pair and none for a foreign, broken, absent or too large file, a v3 signature failing with its key offered, a packet of version 5 passing (`TestR_RPM_018_ASigningUpstreamWithoutKeysIsNamedAndItsKeyOffered`); the stage asking the key file after the signature, its bound, an offer for another member dropped (`TestR_REPO_024_AFormatsSignatureStageOffersTheKeyBesideTheSignature`); an offer that holds a secret dropped (a subtest of `TestR_UI_288_TheStagesOfAConnection`) | keys and a `repomd.xml` of a few hundred bytes made in the test, one file of 64 KiB + 1 | each under 0.02 |
| Unit | `formats/rpm` (RPM-KEYS-FORM): the notice's rule over stored signatures, with and without keys, v3, unreadable, none (`TestR_RPM_018_ARemoteWithoutKeysWhoseStoredSignatureAKeyCouldCheckIsNamed`) | the signature of a root signed in the test and Leap 15.6's, under 1 KB each | under 0.01 |
| Unit | `formats/rpm` (RPM-KEYS-FORM): the shipped openSUSE key offered for Leap 15.6 without keys, before its expired key file and before a key file that verifies; none after the key expires (`TestR_RPM_018_AKeyQuaderShipsIsOfferedBeforeTheUpstreamsKeyFile`) | Leap 15.6's `repomd.xml`, `.asc` and `.key` of `keys/testdata`, 14 KB | 0.01 |
| Integration | `rpmremote` (RPM-KEYS-FORM): a remote without keys names no root before a fill and the stub's root after it, without asking the stub; one with keys none (the subtest "R-RPM-018 a remote without keys names the roots …") | the stub's `repomd.xml` and `.asc`, about 2 KB | 0.17 |
| Web unit | `repository-detail.spec.ts` (RPM-KEYS-FORM): the notice under Upstream, its two actions, a typed key ending it, none with keys or for another format (`R-RPM-018 R-UI-288` in the name) | fixtures of the fake API | about 0.5 |
| Web unit | `repository-create.spec.ts` (RPM-KEYS-FORM): the failed stage, its offer, **Use this key** filling the field and testing again; **Enter the keys yourself** opening the advanced settings at the field; a shipped key offered with its well-known registry and no sentence to compare; an unsigned upstream asking nothing (`R-RPM-018 R-UI-288` in the names) | fixtures of the fake API | about 0.4 together |
| Unit | `repodata`, `rpm/build`, `formatdata/rpm` (SRF-RPMMETA-1): a module document refused before a tree is charged, its identity, the merge by it (`TestR_RPM_011_AModuleDocument*`, `TestR_RPM_020_ModulesAreMergedByTheirWrittenIdentity`); the lengths, the sum and each element once (`TestR_RPM_016_APackageOfPrimaryHasThePlainValuesOfAPackage`); the longest values read back through a virtual's cut (`TestR_RPM_029_MetadataAVirtualPublishedReadBack`); the shared sum and whom a failed merge names, over a member's files in memory (`TestR_RPM_019_TheMembersOfARootShareTheSumOfTheirRows`, `TestR_RPM_020_AMembersDocumentIsReadWhenTheMergeComesToIt`) | documents of a few hundred bytes, one of 400 KB and one of 135 KB | 0.02 the documents, the others under 0.01 each |
| Unit | `repodata`, `formats/rpm`, `formatdata/rpm` (SRF-RPMBASE-1): the scan over 45 ways to write an address or to hide one, whole and byte by byte, and over createrepo_c's files, with and without `--baseurl` (`TestR_RPM_016_AFileThatNamesAnotherServerIsFound`, `TestR_RPM_016_CreaterepoFilesPassTheScan`), `FuzzR_RPM_016_CheckAddresses`; a `repomd.xml` that names another server or a file outside `repodata/`, the fixture at both fills, a list that is no XML (`TestR_RPM_016_ARepoMDThatSends…`, `…AMetadataFileThatSends…`, `…AListThatIsNoXML…`); the virtual names the member (`TestR_RPM_019_ARemoteMembersRefusedIndexFailsUnderItsName`) | documents of bytes, three of up to 260 KB made in the test, the fixtures of 2 to 4 KB | 0.05 the scan, the others about 0.01 each |
| Unit | `repodata`, `formatdata/rpm` (SRF-RPMZCK-1): zck's files read to their text and refused damaged or cut at any byte, 35 files with right checksums, most of which say other than they hold (`TestR_RPM_016_AZchunkFile*`), `FuzzR_RPM_016_Zchunk`; the form of `primary` the remote has, a member with the zchunk forms alone (`TestR_RPM_016_ThePrimaryIsReadIn…`, `TestR_RPM_019_AMemberThatNamesTheZchunk…`) | three fixtures of 1.1 to 1.8 KB, documents of bytes | 0.15 the damaged files, the others 0.01 each |
| Unit | `repodata`, `formats/rpm` (SRF-RPMZCKSAME-1): what `repomd.xml` holds each file to (`TestR_RPM_016_BothFormsOfPrimary…`), the scan with a checksum of each type over five forms of one text and three of another (`TestR_RPM_016_AListIsHeldToTheText…`), 14 roots at both fills (`TestR_RPM_016_TheTwoFormsOfPrimary…`) | the fixtures of 1 to 4 KB | 0.03 each at most |
| Unit | `formats/rpm` (SRF-RPMPRIMARYDB-1): createrepo_c's database passes as each SQLite form, in four compressions, under a name with its digest and without, held to its checksum; `repomd.xml` keeps its entries (`TestR_RPM_016_TheSQLiteFormOfAList…`) | one fixture of 2.4 KB, 104 KB decompressed | 0.04 |
| Integration | `rpmremote` (SRF-RPMBASE-1): a `primary` that names another server is `502` naming it, twice, and not stored (the subtest "R-RPM-016 a primary that sends dnf to another server …") | the stub's `primary` with a base, 2 KB | 0.13 |
| Unit | `repodata`, `formats/rpm`, `formatdata/rpm` (SRF-RPMROOTSUM-1): a root's bounds, two full roots read back and merged (`TestR_RPM_009_TheBoundsOfARoot…`, `TestR_RPM_009_TwoFullRootsMerge`); an upload and a restore into a full folder, the sentences (`TestR_RPM_009_AFullFolderTakesNoPackage`, `…SaysWhatHelps`); a member's file and a merged list past their bounds (`TestR_RPM_021_AListTooLarge…`); the rows a change of the depth moves (`TestR_RPM_002_AMovedRowIsTheOne…`) | entries of some hundred bytes, under lowered bounds | 0.04 each at most |
| Integration | `rpmlocal`, `postgres`, `backup` (SRF-RPMROOTSUM-1): the sums after every write, the refusals, an upload and a restore that wait while the folder fills, two writes beside each other in one folder, a replay (`TestR_RPM_009_AFullFolderRefuses`); the migration's step and the triggers (`TestR_RPM_012_TheSumsOfARoot`); the sums of a restored root (a subtest of `TestR_BAK_021_RestoreEndToEnd`) | packages of a few hundred bytes; a row's recorded size fills the folder | 3.3, 0.3 and under 0.1 |
| Unit | `formatdata/rpm` (SRF-RPMBUILDSTREAM-1): a published root byte for byte and its keys' order, a key withdrawn during a build, every way out with an empty spool, what a build and a merge hold, a fault of the spool in a merge (`TestR_RPM_012_APublishedRoot`, `…EveryWayOut…`, `…ABuildHoldsNoList`, `TestR_RPM_021_AMergeHoldsNoList`, `…AFaultOfTheSpool…`, `…AKeyWithdrawnDuringAMerge…`) | packages of a hundred bytes; 30 MiB of one repeated frame; 1.5 MiB of generated metadata | 0.2, 1.8 with race and coverage |
| Unit and kit | `formats/rpm`, `repodata`, `rpm/build` (RPM-8): the member path's kinds, a merged file of the fixtures' elements relocated and read back, a `location`'s other attributes dropped, a `filelists` element without `pkgid` refused (`TestR_RPM_019_*`), the probes through a virtual (`TestR_REPO_065_WhatAProbeOfRPMIsThroughAVirtualRepository`), the member route's refusal in the kit | the createrepo_c goldens, elements of a few dozen bytes | each under 0.01 |
| Integration | `rpmvirtual` (RPM-8): the roots of both members, a local `<NEVRA>` first, the member paths, the gate, the merged advisories and modules, the virtual's own key, a claim, a remote member's changed `repomd.xml`, the upload through the deployment target and `405` without one, a path of `rpm.paths` the stub lacks settling the shadowing check once; a reindex of the virtual (`202`, the job succeeds, a new generation of a root no member holds) and `422` for the remote member (RPM-REINDEX) (`TestR_RPM_019_R_RPM_020_R_RPM_021_R_RPM_022_*`) | the stub with an advisory and a module file, five packages of a few hundred bytes | 13.2 and 21.6 the package on two local runs, the second beside a lint; the test 12.0 and 20.3; the reindex's subtest 0.6 |
| Unit | `formats/rpm` (OFFLINE-NAMES): the lookup of an offline remote over what it stores, a parse that ends between two reads (`TestR_RPM_018_AnOfflineRemoteServesOnlyWhatItStores`); an offline miss serves the stored snapshot (`TestR_RPM_016_AnOfflineRemotesMissIsNoAnswerOfItsUpstream`) | the port's twin, a `repomd.xml` | each about 0.01 |
| Integration | `rpmremote`, `rpmvirtual` (OFFLINE-NAMES): the subtests "R-RPM-018 an offline remote answers …" and "R-RPM-018 an offline remote member that stores nothing …" | the stub's `repomd.xml` and `primary`, one package | 0.4 to 0.6 and 0.8 |
| Unit | `formatdata/rpm`, `api/v1` (RPM-REINDEX): `KeepsIndex` by class and a full build passing `inputsUnchanged` (`TestR_RPM_021_AReindexOfAVirtualRepositoryMergesItsRootsAgain`); `202` for a local and a virtual RPM repository, `422` for a remote, through the data port's `KeepsIndex` (`TestR_REPO_016_OnlyARepositoryWithAnIndexOfItsOwnIsReindexed`) | none | under 0.01 each |
| Unit | `formats/rpm`, `repodata`, `api/v1` (RPM-11): the snippets of every class and preset against 13 goldens, no token in a URL, a folder's shape (`TestR_RPM_025_*`); the answer's `root` and `roots` (`TestR_RPM_025_TheClientSetupNamesTheFolderAskedFor`); a version described from stored entries (`TestR_RPM_026_*`); the kit's setup check | the goldens (13 files, 22 KB), entries of a few hundred bytes | each under 0.01 |
| Integration | `rpmlocal` (RPM-11): the client setup's roots read from the index and a folder outside the grammar refused, a version's licence, requirements and architectures through the query of the version screens (`TestR_RPM_025_R_RPM_026_TheSetupsFoldersAndAVersionsFacts`) | two packages of a few hundred bytes, six requests | 1.2 (the test with its stack, one local run) |
| Unit | `formatdata/rpm`, `formats/rpm` (GAP-76): the row of a package, of a header Quader refuses and of a store that fails (`TestR_RPM_026_ACachedFileIsDescribedByItsHeader`); a cached version described from its entries (`TestR_RPM_026_ACachedVersionIsDescribedAsAnUploadedOne`) | packages of a few hundred bytes | under 0.01 each |
| Integration | `rpmremote` (GAP-76): the versions of the epoch subtest described with both architectures, a file that is no package read once, the task `describe`, the catalogue's fingerprint, the rows gone with their files | four files of a few hundred bytes | 1.0, the whole subtest |
| Web unit | the folder field, the paths under Members, the key panel's command, the index's words, the version's blocks, the upload dialog (`R-RPM-025`, `R-RPM-026` in the names) | fixtures of the fake API | about 2 together |
| Unit | `test/rpmstub` (RPM-12): the e2e stub's root with the key a and the package's bytes, its control API behind the token (the key a, the signature off, the counters reset), no control API on the integration stub (`TestTheE2EStubServesItsPackageAndItsControl`, `TestTheIntegrationStubHasNoControl`) | the embedded package of 6.6 KB, the stub's metadata | 0.3 the package |
| Unit | `internal/tools/ciworkflows` (RPM-12): the leg's paths, the client images' set, the job and its minutes in the lanes | none | part of the package's 29 s |
| Unit | `openpgp`, `signatures/scheme/openpgp`, `formats/untrusted`, `formats/rpm`, `rpm/keys` (PGP-V3): a version 3 signature verified and refused under the rules of version 4 (`TestR_RPM_017_AVersion3SignatureVerifiesUnderTheRulesOfVersion4`), openSUSE's key against Leap 15.6's `repomd.xml` (`TestR_RPM_017_OpenSUSEsKeyVerifiesItsVersion3Signature`), a version 3 RSAHEADER checked, CentOS Stream 9's among them (`TestR_SIG_006_AVersion3SignatureIsReadAsAVersion4One`); the key ID of a version 3 packet and of a version 4 packet without the issuer fingerprint subpacket read without a key, in `rpm.signatureKey` and in the stage Signature's refusal (`TestR_SIG_031_AVersion3SignatureIsReadWithoutAKey`, `TestR_SIG_031_AVersion4SignatureWithoutAFingerprintIsReadForItsKeyID`, `TestR_RPM_030_AHeaderSignatureWithoutAFingerprintIsNamedByItsKeyID`, `TestR_RPM_018_TheConnectionTestsStages`); `FuzzReadSignature` | packets of about 0.5 KB the tests sign with the RSA fixture key, Leap 15.6's pair (12 KB), CentOS Stream 9's packet (536 bytes) | 0.05 the first, each other under 0.03 |
| e2e | set `rpm` (RPM-12): the pins, dnf 4.20, dnf 4.20's `401`, dnf5, zypper through the virtual ([e2e.md](e2e.md#the-rpm-tests)) | two packages of 6.6 KB built by `rpmbuild` ([test/rpmstub/e2e](../../test/rpmstub/e2e)) | go test 19 to 33 s, the step 134 s on a running cluster |
| Unit and kit | `formats/rpm`, `rpm/build`, `authz`, `formats` (RPM-EP): the range's order and refusals (`TestR_RPM_029_TheRangeOfARuleIsRpmsOrder`), a generation's cut (`TestR_RPM_029_AnEndpointsGenerationListsWhatItExposes`), the cut served, signed once, kept per file and cut again after the cache forgot it, the hidden package, documents and whole-tree files `404` (`TestR_RPM_029_AnEndpointWithRulesServesTheRootCutToWhatItExposes`), a member path on the row's epoch, a virtual's files `404`, on an endpoint that does not fill a remote member's package listed only once its cache holds it with the element's digest, the cut made again when the cache changes (`TestR_RPM_029_AnEndpointThatDoesNotFillListsARemoteMembersPackageOnlyWhenItsCacheHoldsIt`); the kit's checks 29 and 35 over the local and the virtual class; the whole class and `Documents` in the decision point (`TestR_EP_012_ARuleExposesAClassTheFormatExposesWholeWithoutNarrowing`, `TestR_EP_013_APathWithoutAPackageOfAFormatThatCutsItsDocumentsIsDecidedOnTheRepository`) | packages of a few hundred bytes, a generation of three | each under 0.02 |
| Integration | `rpmlocal` (RPM-EP): an endpoint `customers` whose rule exposes `quader-hello <2.0` lists 1.0 and not 2.0, its `repomd.xml` verified by the repository's key, the key file the same, the 2.0 package and `comps.xml` `404` (the subtest `R-RPM-029 …`); `endpoints`: a rule narrowing an RPM remote refused (the subtest `R-EP-012 R-RPM-029 …`); `rpmvirtual`: on `customers`, which does not fill, the virtual lists the remote member's cached package and not its uncached one until a fill through the default endpoint (the subtest `R-RPM-029 an endpoint that does not fill …`) | two packages of a few hundred bytes; the stub's tree | 1.5, 0.01 and 0.19 (one local run each) |
| Unit | `formats/rpm`, `formathost` (RPM-CUT): a reader who may not fill on an endpoint that fills and every reader of an endpoint without rules that does not fill read the cut with the attached documents, one who may fill the published file with no cut, signature or statement (`TestR_RPM_019_ACallerWhoMayNotFillARemoteMemberReadsWhatItCaches`); the state read once per period (`TestR_RPM_029_AnEndpointThatDoesNotFill…`); `Load` joins a key in flight, a document above the bound, an error, a cancelled leader, a panic, a cache of no budget (`TestR_ARCH_012_ARenditionInFlightIsRenderedOnce`) | three packages of a few hundred bytes, two attached documents; documents of up to 1,100 bytes | each under 0.01 |
| Integration | `rpmvirtual` (RPM-CUT): with `cacheFillAction` `deploy`, alice reads the local package and the cached one, signed by the virtual's key, with the merged `updateinfo`, and `404` for the uncached one (the subtest `R-RPM-019 a reader who may not fill …`); the subtest of R-RPM-029 waits out a period of one second | the stub's tree | 0.15 and 0.69 (one local run) |

