# The Conda format

Status: the leaves (packages CONDA-4 and CONDA-5 of [conda-plan.md](../projektplan/plans/conda-plan.md)), the format with its class
`local` (CONDA-6) and the read path of the class `remote` (CONDA-7) are built: the descriptor, the routes, the upload by `PUT` and through
`/files/`, the record and the name's shard written at the commit, the shard index and the classic index rendered per request and filtered
by the caller, delete and restore; a remote's indexes, shards and files, its delivery rules, catalogue and probe; the remote's presets,
connection test, shadowing check and caller's filter (CONDA-8); the virtual class (CONDA-10); the built classic index and the reindex
(CONDA-9); the view data, the setup and guide, the runtime, the dependencies and the receipt attestation (CONDA-11); the screens
(CONDA-12); the e2e set `conda` (CONDA-13). The requirements are in
[spec/formats/conda.md](../spec/formats/conda.md).

## The local class

```mermaid
flowchart LR
  put["PUT &lt;subdir&gt;/&lt;file&gt;<br/>or /files/"] --> publish["upload.go<br/>read, check, admit"]
  publish -- "spool, Commit" --> hook["hooks.go OnCommit<br/>package row, then revision row"]
  hook --> rec[("conda_records")]
  hook --> shard[("conda_shards<br/>the name's shard")]
  hook --> rev[("conda_index_revisions")]
  del["delete, restore<br/>of the platform"] --> rm["delete.go<br/>OnItemsRemoved, OnItemsRestored"]
  rm --> rec
  cp["copy, move<br/>of the platform"] --> copier["copy.go<br/>OnItemsCopied"]
  copier --> rec
  rm -- "package rows held,<br/>shards noted" --> step["pending.go<br/>the transaction's last step"]
  copier -- "package rows held,<br/>shards noted" --> step
  step -- "once" --> rev
  step -- "each once" --> shard
  get["GET shard index,<br/>repodata.json[.zst]"] --> idx["index.go<br/>rendered per revision"]
  rec --> idx
  shard --> idx
  getshard["GET &lt;hex&gt;.msgpack.zst"] --> shard
```

| File | Responsibility |
|---|---|
| [format.go](../../internal/formats/conda/format.go) | The descriptor of the class `local` (R-CONDA-001): `FetchAnyFile` and the file properties (Q-CONDA-33), the refused keys (Q-CONDA-18); `Inspect` for the platform's checks; the name rule of patterns |
| [routes.go](../../internal/formats/conda/routes.go) | The layout `<subdir>/<file>`, `parsePath`, `Match`, `Classify` (an index and a shard `NameFiltered`, Q-CONDA-75) and the five routes of R-CONDA-002 |
| [upload.go](../../internal/formats/conda/upload.go) | `PUT` and `RawDeploy`: the file read while it spools (`condapkg.Read`), its record with Quader's digests, a file once per path (Q-CONDA-6), the claim and the shadowing check, the charge of what the commit holds (`chargeShard`, before the transaction, Q-CONDA-20050), the answer `201` or `200` |
| [hooks.go](../../internal/formats/conda/hooks.go) | `OnCommit`: the name's package row, then the repository's revision row (H-4100); the version, the properties, the record, `declareVersion` (the facts of the newest live file that has any into the version's attributes, `VersionFacts`, Q-CONDA-52490; the runtime and dependency rows through `PutVersionFacts`, Q-CONDA-62), the name's shard (`writeShard`, held to what Quader reads of one, Q-CONDA-1591), the removal of shards replaced seven days before (Q-CONDA-36), `package.published` |
| [delete.go](../../internal/formats/conda/delete.go) | `LockRemoval`, `OnItemsRemoved`, `OnItemsRestored`: the records to the trash and back, the versions settled and what they declare read again from the files left (`declareVersion`), every touched name's shard noted (`noteShards`); a restore is held to the bound of an upload (`fitsShard`), a removal and a replayed restore to none |
| [copy.go](../../internal/formats/conda/copy.go) | `OnItemsCopied`, the target's side of a copy and a move (Q-CONDA-60770): each file held to an upload's rule (`admit`), the claim, the version, the rows by one statement of the port (`CopyRecords`, facts included, in the source's order), each held to the upload's check of a record (`checkCopied`, read back with one statement per 50 files), `declareVersion`, each touched subdir's shard held to its bound (`fitsShard`) and noted (`noteShards`, before the automatic claim is asked for), `package.published` with the source |
| [scripts.go](../../internal/formats/conda/scripts.go) | The link scripts (R-CONDA-11570): `linkScripts.set` writes their names in the commit and queues the job for a file that has one, `copyScripts` gives a copy what is known of its source, `ScriptFiles` names a version's files by subdir and build |
| [scripts.go](../../internal/formatdata/conda/scripts.go) (formatdata) | The job `conda-link-scripts` (`LinkScriptsKind`, `LinkScriptsHandler`): `ReadLinkScripts` reads the texts from the stored file, a `.conda` by ranges, without a transaction, one file after the other whether one fails or not, and writes them through `scripts.Beside`; `LinkScriptsPort` queues it from the task describe |
| [pending.go](../../internal/formats/conda/pending.go) | `pendingShards`: the shards a copy, a move, a removal and a restore owe, a value of the transaction that rewinds with a savepoint; its step at `meta.StageRepositoryRows` (`BeforeRevision` of the port) raises each repository's revision once, by id, writes each shard once, a copy's charged without waiting (`chargeNow`), and removes the shards replaced seven days before (Q-CONDA-87330). `fitsShard`: the refusal of a full name in the version's savepoint |
| [facts.go](../../internal/formatdata/conda/facts.go) (formatdata) | `Runtimes` (each alternative of each live file's `python` a PEP 440 need, Q-CONDA-59, Q-CONDA-52480) and `Dependencies` (the files' `depends`, each once); `PutVersionFacts`, and `RuntimeSource` and `DependencySource` of the task describe ([wire_remote_describe.go](../../internal/app/wire_remote_describe.go)) |
| [index.go](../../internal/formats/conda/index.go) | The shard index and `repodata.json[.zst]`: rendered from rows, kept in the rendition cache under the revision for a caller who reads the whole repository, `ETag`, `304`, `Last-Modified`; any other caller's is named by its bytes and dated by the newest shard shown (Q-EP-34700). `readIndex`, `keepNames` and `packIndex`: every shard index the format reads or writes, charged to the replica's memory (Q-CONDA-111830) |
| `Bounds` of [format.go](../../internal/formats/conda/format.go) | What a request holds of a classic index, of a filtered one no more than the rendition cache keeps of one document (`KeptIndex`, set by the composition root), and what a name's shard holds; no setting of its own: `SetBounds` lets a test cross them with a few bytes |
| [index_classic.go](../../internal/formats/conda/index_classic.go) | `repodata.json[.zst]` from the pages of the port's `ClassicPage`, held up to `heldIndexBytes` (`held`, charged to the replica's memory) and past it sent while it is written (Q-CONDA-1590); `streamRoom`, the charge of the compressor of every index sent as `.zst` while it is written, before the status line (Q-CONDA-20050); `eachClassic`, which a virtual's merge reads a local member with |
| [filter.go](../../internal/formats/conda/filter.go) | `readAccess` by the host's read scope; the caller's filter: a name passes when the caller may read every live file of it in the subdir (Q-CONDA-37), and an index that lists files keeps those it decided (`readsFile`); `newest` is the time of the newest shard shown, which dates the index in every form; charged to the request until `release` |
| [handlers_local.go](../../internal/formats/conda/handlers_local.go) | A package file as stored, a shard from its row (current or replaced within seven days), both `private, max-age=31536000, immutable` (Q-CONDA-35) |
| [store.go](../../internal/formats/conda/store.go) | The data port `Store`, implemented by [formatdata/conda](../../internal/formatdata/conda/store.go) over [conda.sql](../../internal/meta/postgres/queries/conda.sql); its row types in [rows](../../internal/formats/conda/rows/rows.go) |
| [view.go](../../internal/formats/conda/view.go) | The version screens' order (conda's `VersionOrder`); a version's facts of `about.json` from its attributes, its live files with their depends and constrains from `conda_records` (`ViewFiles`), the search by summary (`ViewFind`) |
| [dependencies.go](../../internal/formats/conda/dependencies.go), [cleanup.go](../../internal/formats/conda/cleanup.go) | `DependencyRanges` by conda's match spec (`version.ParseSpec`, Q-CONDA-59), `VersionLiner` by the three numbers after the epoch (Q-CONDA-60) |
| [setup.go](../../internal/formats/conda/setup.go), [guide.go](../../internal/formats/conda/guide.go), [guide/](../../internal/formats/conda/guide/) | The clients conda, mamba and pixi; `~/.netrc`, `~/.condarc` with `custom_channels` through `formatbase` (Q-CONDA-63) for each preset that is on (`.UpstreamOn`, Q-CONDA-73), pixi's manifest and mirrors, install, the publish by curl (Q-CONDA-61) |
| [signatures.go](../../internal/formats/conda/signatures.go), [bastion.go](../../internal/formats/conda/bastion.go) | No signature (Q-CONDA-20); every package file attested under its file name's name and version (R-SIG-044); the Bastion's facts |
| [errors.go](../../internal/formats/conda/errors.go) | Problem details; `conda_file_exists` and `conda_name_full` (`409`) beside the reader's `conda_invalid_package` (`400`) |
| [condatest](../../internal/formats/conda/condatest/condatest.go) | `Build`: a deterministic `.conda` of a few hundred bytes for the tests of the format and of the integration tier; with `Spec.Paths` it carries `info/paths.json`, without which pixi links no package and conda none of its files (the e2e set's packages) |

The migration [00298_conda.sql](../../internal/meta/postgres/migrations/00298_conda.sql) holds the three tables (Q-CONDA-34):

| Table | Key | What it holds |
|---|---|---|
| `conda_records` | the item, removed with it | one row per package file: subdir, file, name, version, build, build number, SHA-256, the stored record, the facts the file gives its version (`facts`, 00399); `state` live or trashed |
| `conda_shards` | repository, subdir, SHA-256 | a name's shard bytes; at most one current per name (`replaced_at` null); a replaced one is served by its hash for seven days |
| `conda_index_revisions` | the repository | the revision every commit, copy, removal and restore raises, and its time (a shard index's `created_at`) |

`conda_shards` and `conda_index_revisions` are named in `upstream_repository_purge`, which the migration recreates; `conda_records` goes
with the items.

**The ways into a local repository** are the upload (`OnCommit`) and the copy (`OnItemsCopied`); `OnCommit` refuses a commit without an
upload of the format, whose file no index would list. A rule an upload is held to, in `publish`, `readUpload` or `commitFile`, belongs in `OnItemsCopied` too. A name
that holds only copies of a remote's versions is not the repository's own yet: `publish` and `commitFile` count `formats.OwnVersions` for
the shadowing check and the auto claim, and every live version for the ownership.

## The remote class

The remote engine owns the request path, freshness, collapsing and the circuit; the format adds where an artifact lies upstream, what it
is held to, and how a document is served. The gate (`BeforeArtifact`) reads the stored shard index, else the classic one, and hands its read to the fetch through
`pendingFetches`, keyed by repository and path (Q-CONDA-40).

```mermaid
flowchart LR
  ix["GET shard index"] --> doc[("stored document<br/>fresh 1,200 s")]
  doc -- "bases → &quot;&quot;,<br/>no channel relations" --> cl["client"]
  sh["GET &lt;hex&gt;.msgpack.zst"] --> gate["gate<br/>BeforeArtifact"]
  f["GET &lt;subdir&gt;/&lt;file&gt;"] --> gate
  gate -- "index cache" --> doc
  gate -- "base, owner, record" --> pend[("pendingFetches")]
  pend --> fetch["UpstreamRequest<br/>InspectFill"]
  fetch -- "held to hash and name,<br/>or sha256 and size" --> item[("item")]
  item --> rec[("conda_records<br/>OnCommit")]
```

| File | Responsibility |
|---|---|
| [remote.go](../../internal/formats/conda/remote.go) | The descriptor's remote rows; `UpstreamRequest` below the index's bases (`belowBase`), `PrepareFill` (a classic index read to its end by `checkClassic`, one that names an address refused, Q-CONDA-79, H-4103), `Rewrite` of the bases and without `channel_relations` (Q-CONDA-83), the gate, the shard indexes it read (`storedIndex`, kept in the reading cache, charged while read), a file's record from its shard; `unreadIndex`, which every reader of a stored classic index asks whose failure a read is (Q-CONDA-111840); the folder's other index past one the upstream refuses (`indexFor`, `classicDoc`, Q-CONDA-69390) |
| [classic_files.go](../../internal/formats/conda/classic_files.go) | Without a shard index, a file's record from the stored classic index: read once per change and replica, kept as name hash, `sha256` and size (`listedFiles`, at most 250,000 files a reading, charged while read, Q-CONDA-85); a larger index in 16 parts by the hash of the file's name (`partOf`, Q-CONDA-28100); a part past the bound scanned per file (`scanClassic`, H-5015); the read that makes a reading logs the records it left out (Q-CONDA-36220) |
| [readings.go](../../internal/formats/conda/readings.go) | What the format keeps in the replica's reading cache: the kinds `shard-index`, `classic-files`, `classic-names` and `choice`, their keys and weights (Q-CONDA-28080); the bound and the charge of a choice while it is made (`choosing`, Q-CONDA-28090) |
| [remote_fill.go](../../internal/formats/conda/remote_fill.go) | `InspectFill`: a shard held to its hash and its one name (`holdShard`, Q-CONDA-42) and refused when it names an address (Q-CONDA-80), a file to its record or marked `conda.unverified` (Q-CONDA-41); `commitFill` writes the record row |
| [handlers_remote.go](../../internal/formats/conda/handlers_remote.go) | The five routes of a remote: the shard index, `repodata.json[.zst]` as stored, inflated or cut while it is sent (`serveClassic`), a shard, a file (a `HEAD` is the probe), `terms.json`; for a package-scoped caller the shard index without the names it may not read (`viewedIndex`, `filterIndex`), kept under its read set (Q-CONDA-36150): the `ETag`, a `304`, the kept index, else the caller's own `indexBody` with its fetches, then the filtering the callers of the set share (Q-CONDA-44240) |
| [kept.go](../../internal/formats/conda/kept.go) | A classic index, stored or built, filtered for a caller (`filteredIndex`): `304` from the key, the kept rendering, else rendered once into a hold and kept, a refusal of the rendering request's own left to it (Q-CONDA-44240), at most `maxMerges` at a time over the replica (`holdInTurn`, Q-CONDA-78090), or streamed where it does not fit the hold or the cache (`serve`, Q-CONDA-36150), its status sent with its first byte (`atFirstByte`, Q-CONDA-111840); the same for the merge of a virtual's request, streamed when a commit to a local member came into it (`errMoved`); `stream` alone, without a time (`undated`), for a caller without a read set |
| [relations.go](../../internal/formats/conda/relations.go) | Where a stored classic index names other channels, kept per document digest in the replica (`relationsOf`), and the copy without that part, compressed again for `.zst` (`writeCut`, Q-CONDA-84) |
| [delivery.go](../../internal/formats/conda/delivery.go) | Delivery rules: the filtered shard index and filtered shards in the rendition cache (Q-CONDA-44); the classic index under rules is the build (below); a caller's shard by its owners' names (`shardReadable`, Q-CONDA-47) |
| [filter.go](../../internal/formats/conda/filter.go) | A caller's read of a channel's documents: `readAccess`, a local's `callerFilter` by the files it holds, read and charged a page at a time and of at most `maxNames` names (Q-CONDA-37, Q-CONDA-109730), whose `namesRead` keeps the files it decided and names itself in a virtual's key (Q-CONDA-60750), a remote's `remoteFilter` by name (Q-CONDA-47), whose `callerView` carries the read set the kept indexes are keyed by and whose request fills the remote's documents for such a caller on the repository's populate check (`WithRepositoryFill`, Q-CONDA-68) |
| [presets.go](../../internal/formats/conda/presets.go) | The five presets, Anaconda's three with their terms (Q-CONDA-13, Q-CONDA-50, R-REPO-062) |
| [probe_hint.go](../../internal/formats/conda/probe_hint.go) | The connection test's four hints (Q-CONDA-48) |
| [probe_stage.go](../../internal/formats/conda/probe_stage.go) | Its stage `index`: the shard index and the hosts it names (Q-CONDA-20060); a refused one passes (Q-CONDA-69390) |
| [probe_classic.go](../../internal/formats/conda/probe_classic.go) | The stage's count of noarch's classic index where there is no shard index (Q-CONDA-109750): the fetch's body goes through a pipe into `eachRecord` |
| [shadow.go](../../internal/formats/conda/shadow.go) | `ServesName`, the shadowing check over the indexes a remote stores, through the data port's `RemoteIndexes` and `OpenDocument` (Q-CONDA-49, Q-ARCH-1330), a shard index through its kept reading (`keptIndex` of remote.go), a classic index through that of its names (`keptNames` of [classic_names.go](../../internal/formats/conda/classic_names.go)); open while a subdir of `checkedSubdirs` (the upload's own, `noarch`, `checkedPlatforms`: those of `catalogueSubdirs` and five more, Q-CONDA-109760) has no stored index or the stored index the check reads of any subdir is lost (its blob is not `ok`), and for a path that is no package file's. `NameIndexes`: the indexes of those subdirs, a set each (`unreadSets`), which the check then has the remote fetch (Q-CONDA-36240, Q-CONDA-8170) |
| [catalogue.go](../../internal/formats/conda/catalogue.go) | The upstream catalogue over seven subdirs, the search with the hint `condaIndex`, `VersionProbe` (Q-CONDA-45); a refused or missing subdir through `discover.Folders` (Q-CONDA-69390, Q-CUR-18550), as `readHeld` of virtual.go reads a member's |
| [remote_purge.go](../../internal/formatdata/conda/remote_purge.go), [fixup/conda.go](../../internal/backup/fixup/conda.go) | The purge of a restore without the remote caches (`conda-remote`, R-BAK-008): each remote's items through the storage delete path, whose hook drops their records, then its cache entries |
| [condatest/channel.go](../../internal/formats/conda/condatest/channel.go) | `NewChannel`: an upstream channel's indexes, shards and files, with bases, channel relations, unlisted files and foreign shards, for the kit and the stub |
| [test/condastub](../../test/condastub/stub.go) | The counting upstream of the integration tier: `conda.localhost` and `cdn.conda.localhost`, `ETag` and `304`, bad shards, tampered and unlisted files, channels without shards or `.zst` |
| [test/condastub/e2e.go](../../test/condastub/e2e.go), [cmd/condastub](../../test/condastub/cmd/condastub/main.go) | The stub of the e2e set as its own process (`NewE2E`: the channel `e2e` with `stub-dep` 1.0.0 and 2.0.0), TLS from the dev CA in the cluster, no control API |

## The virtual class

A virtual repository takes each name whole from one member (R-CONDA-017, Q-CONDA-14). The core merges nothing: every route of the class
branches to the handlers of [handlers_virtual.go](../../internal/formats/conda/handlers_virtual.go), which ask the choice of the subdir.
A write route goes to the deploy target through the platform's redirect (R-CONDA-019), with no code of the format.

```mermaid
flowchart LR
  req["GET &lt;subdir&gt;/…<br/>of a virtual"] --> view["virtualView<br/>Plan, the members' states"]
  view -- "kept choice,<br/>claims still the same" --> choice["vchoice<br/>name → member, hash, inSub"]
  view -- "else" --> parts["each member's names<br/>in the subdir and noarch"]
  parts --> pick["pick<br/>first holder, claims asked"]
  pick --> choice
  choice --> ix["shard index<br/>rendered once, kept per caller's reads"]
  choice --> sh["a shard, a file<br/>from the name's member"]
  choice --> cl["repodata.json<br/>the build, or a merge<br/>kept per caller's reads"]
```

| File | Responsibility |
|---|---|
| [virtual.go](../../internal/formats/conda/virtual.go) | The class's descriptor rows and `VirtualAdapter` (`FirstMatch`, no core merge); the view of a subdir: the members in resolution order, planned anywhere in each (`Classify`'s `NameFiltered`, Q-CONDA-74, Q-CONDA-75) and fetched for by requests marked `WithRepositoryFill`, a local's names from its rows, a remote's from the index it serves (else its classic index, and then no shard index); the key of the members' states; `pick`; the choice kept in the reading cache, reused while the claims it asked answer the same and put anew when one differs (Q-CONDA-51); what it gives a caller, for every key and validator made from it (`seen`, `source`, Q-CONDA-60750); bounded in names and charged while it is made (Q-CONDA-28090) |
| [handlers_virtual.go](../../internal/formats/conda/handlers_virtual.go) | The shard index (`404` when a member has none of the subdir), a shard by its hash from the name's member, a file from the name's member when the name's plan admits it, the classic index from the build for a caller who reads every member whole, merged for every other request (`serveMerged`, Q-CONDA-57, Q-CONDA-8280, H-4130); a caller's reads of the members, as their own indexes show the names, the one value that filters, names the key, sealed by the host, and decides a shard (`vreads`, Q-CONDA-53, Q-CONDA-60750), says whether a platform subdir is empty for the caller (`404`), and is released once the answer ended; an index made for one such request states no time (Q-EP-34700); `Quader-Resolved-From` |

## The built classic index

A virtual repository and a remote with delivery rules serve `repodata.json[.zst]` of a subdir from a build (R-CONDA-018): one job of the
kind `conda-index` in the queue `index` on the key `index:<repository id>`, the subdirs it builds in its arguments (Q-CONDA-54). The build
is a blob named by a row of `conda_builds` (transient for the backup, purged with a remote's caches, Q-CONDA-55). It makes the choice of
the shard index with the same code (`choice`, `mergeMembers` of [virtual.go](../../internal/formats/conda/virtual.go) and
[handlers_virtual.go](../../internal/formats/conda/handlers_virtual.go)) over the members' stored states, never a caller's (Q-CONDA-56). A virtual's
build is served to a caller who reads every member whole (Q-CONDA-8280):

```mermaid
sequenceDiagram
  participant C as client
  participant H as handlers_built.go
  participant S as conda_builds
  participant J as job conda-index
  C->>H: GET linux-64/repodata.json.zst
  H->>S: build of the subdir, its fingerprint
  alt the same members' states
    S-->>C: the build (ETag of its blob)
  else stale, a build exists
    H->>J: RequestBuild (after the interval)
    S-->>C: the old build
  else no build yet
    H->>J: RequestBuild (now)
    H->>S: poll every 250 ms, up to 50 s
    S-->>C: the new build, or 503 with Retry-After
  end
  J->>S: RunIndex: pick, merge, store the blob and the row
```

| File | Responsibility |
|---|---|
| [build.go](../../internal/formats/conda/build.go) | `RunIndex`: per subdir the repository and the claims' digest between two catch-ups of the replica (`readRepo`, Q-CONDA-125220), the fingerprint of the members' states (with their `Serving`, R-REPO-011, and that of the nested virtual repositories, `NestedServing`), the claims and the rules; a build only when it changed and the interval passed; a virtual's build through `choice` and `mergeMembers`, a remote's through `classicKeep`; a failure recorded with its fingerprint; `logLeftOut`, one line per member whose records a build left out (Q-CONDA-77, Q-CONDA-36220); a local's reindex writes every name's shard again under a new revision |
| [handlers_built.go](../../internal/formats/conda/handlers_built.go) | `built`: the build when it has the request's states, the old one while a new one is asked for, the first request's wait (`503` with `Retry-After` after 50 s or at once on a recorded failure); `virtualBuilt`: the build only for a caller who reads every member whole; `serveBuild` with its `ETag` and `304`; a remote's build under rules is filtered for a caller's narrower read (`filteredBuild` of `kept.go`) |
| [build.go](../../internal/formatdata/conda/build.go) (formatdata) | The job's kind and spec (queue `index`, coalesce), `RequestBuild` (the delay from `built_at` and the interval, the subdirs merged into a waiting job), the blob and the row (`PutBuild`, `FailBuild`), `Reindex` and `KeepsIndex` of R-REPO-016 (Q-REPO-668, Q-REPO-681) |
| [wire_conda_index.go](../../internal/app/wire_conda_index.go) | The job's handler, the data port's queue, blobs and interval (`conda.virtual_index_interval`, default 60 s), `BuildRepository`: a repository's rules, a virtual's direct members in resolution order and its claims |

The migration [00305_conda_builds.sql](../../internal/meta/postgres/migrations/00305_conda_builds.sql) holds `conda_builds` and
recreates `upstream_repository_purge` with it.

## The screens

```mermaid
flowchart LR
  facts["catalog.Facts.RefusedKeys"] --> api["GET /api/v1/formats<br/>refusedKeys, refusedKeysReason"]
  api --> form["New Conda repository<br/>the key refused as typed"]
  view["view.go metadata<br/>kind conda-package, files"] --> cf["conda-facts.ts"]
  cf --> files["tab Files<br/>Subdir, Build, Published, MD5"]
  cf --> details["tab Details<br/>subdirs, depends, constrains"]
  cf --> links["head<br/>home, documentation, source"]
```

| File | Responsibility |
|---|---|
| [repository-model.ts](../../web/src/app/features/repositories/repository-model.ts) | `keyRefused` and `refusedKeyText`: a key the catalog's `refusedKeys` names, with conda's reason in the reader's words (Q-UI-2371) |
| [conda-facts.ts](../../web/src/app/views/packages/conda-facts.ts) | A version's metadata read into the rows of **Files**, the facts, **Link scripts: none** among them, the links, the depends and constrains with the shared entries once and each build's own after them (Q-CONDA-66), a file's MD5 |
| [conda-upload-dialog.ts](../../web/src/app/features/repositories/content/conda-upload-dialog.ts), [conda-api.ts](../../web/src/app/api/conda-api.ts) | **Upload package**: the file and its subdir, sent through `/files/` with the upload token (Q-UI-2450) |
| [conda-unverified-mark.ts](../../web/src/app/views/packages/conda-unverified-mark.ts) | **Not checked** under a remote's file no upstream record named (Q-CONDA-65) |
| [clients.ts](../../web/src/app/features/setup/clients.ts) | The tabs **conda**, **mamba** and **pixi** and the captions of their snippets |
| [web/e2e/renders/conda.ts](../../web/e2e/renders/conda.ts) | The renders' packages: five `.conda` files of three versions published with `PUT`, one version with link scripts; the walk through its scripts (`condaScripts`) |

## The leaves

| Package | Responsibility |
|---|---|
| [condapkg](../../internal/formats/conda/condapkg) | Names, file names and subdirs (R-CONDA-003); the bounded readers of `.conda` and `.tar.bz2` (R-CONDA-004), the walk of `info/` held to `StreamBytes` and `MaxInfoEntries` in both (Q-CONDA-86), a read its deadline ends refused with the time (`refusal`), the decoder of an info member charged by the shared reader (Q-CONDA-81, Q-ARCH-219300); the link scripts of [scripts.go](../../internal/formats/conda/condapkg/scripts.go): their names from the lists of files (`linkList`, `runs` the rule), their texts from the whole payload (`ReadLinkScripts`; `payload.place` and the reserved names are what leaves every script `unread`), in the order of `SortLinkScripts` (R-CONDA-11570); the record and its three forms (R-CONDA-005), the kinds of its members (`checkKinds`, Q-CONDA-76) and, at an upload and a copy, not at a remote's fill, the record's depth and what five of them hold (`CheckStored` of [contents.go](../../internal/formats/conda/condapkg/contents.go), Q-CONDA-60790, Q-CONDA-109740); the facts of `about.json` and an entry of `depends` (`ParseAbout`, `ParseDepend`) |
| [version](../../internal/formats/conda/version) | conda's `VersionOrder` and the stored sort key (R-CONDA-003); the version part of a match spec (`ParseSpec`, a tree of its `\|` and `,`; `Alternatives` without parentheses, R-CONDA-023, Q-CONDA-52480) and a version's leading numbers (`Numbers`) |
| [repodata](../../internal/formats/conda/repodata) | The shard index and shard codecs (R-CONDA-006), the classic index's streaming writer and reader (R-CONDA-007), a record that does not read left out alone (`Next`; `NextAny` for a caller that goes by the file names; [unread.go](../../internal/formats/conda/repodata/unread.go), Q-CONDA-36220), the check for addresses (`CheckAddresses`, `Shard.Address`, Q-CONDA-79), the part that names other channels (`FindRelations`, `CopyWithout`, Q-CONDA-83), the merge of a virtual (R-CONDA-018) from its members' documents (`Open`) and a local member's rows (`Rows`, Q-CONDA-1590), each record of a document held to its file name (`recordIdentity`, Q-CONDA-77) |

## Tests

| Tier | Where | Seconds | Data |
|---|---|---|---|
| Unit and kit, the format | [internal/formats/conda](../../internal/formats/conda): the kit (`TestR_CONDA_001_R_CONDA_002_Conformance`, with the remote's checks) over an in-memory twin of the data port ([mem_test.go](../../internal/formats/conda/mem_test.go)), the indexes, a file once, the old shards, a remote's bases, checks and hand-off (`TestR_CONDA_012_*`, `TestR_CONDA_014_*`), a caller's filter over a remote's index, the hint, the shadowing check (`TestR_CONDA_015_*`, `TestR_CONDA_016_*`), a virtual's choice and its claims (`TestR_CONDA_017_*`), the probe through a virtual, the build's choice and a local's reindex (`TestR_CONDA_018_*` of [build_test.go](../../internal/formats/conda/build_test.go)) | about 4 | `condatest` packages of a few hundred bytes, the leaves' `.tar.bz2` fixture |
| Unit, old packages | [condapkg](../../internal/formats/conda/condapkg): the files of conda-package-handling 1.7.0 and 2.0.1 that [old/make-fixtures.sh](../../internal/formats/conda/condapkg/testdata/old/make-fixtures.sh) writes in the client image, read, charged and stored (`TestR_CONDA_004_*`, `TestR_CONDA_014_AFileOfAnOlderToolIsStored`) | under 0.1 | two files of about 1 kB |
| Unit, channel relations | [repodata](../../internal/formats/conda/repodata): `TestR_CONDA_013_AClassicIndexNamesNoOtherChannel`, `FuzzR_CONDA_013_NoRelationPasses`; the format: `TestR_CONDA_013_ADocumentIsReadForRelationsOnce` | under 0.1 | indexes of about 300 bytes |
| Unit, link scripts | [condapkg](../../internal/formats/conda/condapkg): `TestR_CONDA_11570_*` over `acme-tools-1.0.0-0` in both forms, written by conda-package-handling 2.6.0 ([make-fixtures.sh](../../internal/formats/conda/condapkg/testdata/make-fixtures.sh)); the format: the commit, a copy, the labels, kit checks 11 and 40 | under 0.1 | two files of 1,406 and 941 bytes, one of 349 written by Python's tarfile, packages built in the test |
| Unit, CONDA-11 | the match spec and the numbers of a version ([version](../../internal/formats/conda/version)), `about.json` and `depends` ([condapkg](../../internal/formats/conda/condapkg)), the view data, the snippets of three classes (`TestR_CONDA_021_*`, `TestR_CONDA_023_*`), a version's facts through its files' life ([hooks_facts_test.go](../../internal/formats/conda/hooks_facts_test.go)), the runtime and the dependencies of [formatdata/conda](../../internal/formatdata/conda/facts_test.go), `formatbase` of [internal/formats](../../internal/formats/setup_test.go) | under 1 | literals |
| Unit, the stub | [test/condastub](../../test/condastub): `TestR_CONDA_012_TheCountingStubServesAChannel` | about 0.25 | three packages |
| Web unit | [conda-facts.spec.ts](../../web/src/app/views/packages/conda-facts.spec.ts): the rows, the groups, the links, the MD5; `repository-create.spec.ts`: the presets and the refused key; [conda-upload-dialog.spec.ts](../../web/src/app/features/repositories/content/conda-upload-dialog.spec.ts) and `repository-content.spec.ts`: **Upload package** | under 0.5 | one version's metadata |
| Integration | [test/integration/condalocal](../../test/integration/condalocal): the routes, the publish through the authentication and the grants, a file once, the index at once, an old shard, the caller's filter, delete and restore, a version's facts after both, Bearer and Basic, the refused keys of the format catalog and the create's refusal | 4.6 and 10.8 in two local runs, 5.0 with the refused keys | `condatest` packages of 300 to 900 bytes |
| Integration | [test/integration/condaremote](../../test/integration/condaremote): one fetch for two clients, the bases, a shard held to hash and name, `.zst` and plain, no `.zst`, no shards, revalidation, a tampered and an unlisted file, `terms.json`, the delivery rules, the purge of a restore, a caller who may read one name, the shadowing check, a channel that names another one | 4.4 to 6.7 in three local runs | twelve `condatest` packages of 600 to 900 bytes |
| Integration | [test/integration/condavirtual](../../test/integration/condavirtual): a local and a remote of the stub under one virtual; uploads to the deploy target, a name from the local alone, a local `noarch` build keeping a remote's `linux-64` out, a claimed name served by no member, a shard and a file from the name's member, the classic index of the same choice, the shadowing check of a deployer's first publish: at a remote nobody read, of names the upstream lists in another subdir than the upload's, with every request counted, and of a new name beside a lost index, which is fetched again | 4.0 and 4.6 in two local runs | thirteen `condatest` packages of 600 to 900 bytes |
| Integration | [test/integration/condavirtual/build_test.go](../../test/integration/condavirtual/build_test.go): one build for two first requests and `304`, the old build while a member's change waits for the interval, the new build after it, a filtered remote's build | about 1.2 of the area's run | the area's packages and one of 700 bytes |
| e2e | [test/e2e/conda_test.go](../../test/e2e/conda_test.go), the set `conda` ([e2e.md](e2e.md#the-conda-tests)): conda and mamba of the pinned Miniforge image and pixi of its pin against a virtual repository over a local one and a remote of the stub's channel `e2e` ([e2e.go](../../test/condastub/e2e.go)); the five cases of R-CONDA-025 | go test about 20 | `acme-hello` of about 1 KiB, the stub's two versions of `stub-dep` |

Run an integration area with `make integration-run ARGS="./test/integration/condalocal/"` (or `condaremote`, `condavirtual`), the e2e set
with `make e2e SET=conda` on a cluster of `make dev-up`. CI runs the set as `e2e (conda)` when conda's own paths change
([e2e-legs.sh](../../.github/scripts/e2e-legs.sh)) and as `format-conda` in the nightly.
