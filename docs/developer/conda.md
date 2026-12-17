# The Conda format

Status: the leaves (packages CONDA-4 and CONDA-5 of [conda-plan.md](../projektplan/plans/conda-plan.md)) and the format with its class
`local` (CONDA-6) are built: the descriptor, the routes, the upload by `PUT` and through `/files/`, the record and the name's shard
written at the commit, the shard index and the classic index rendered per request and filtered by the caller, delete and restore. The
remote and the virtual class (CONDA-7 to CONDA-10), the setup, the runtime and the dependencies (CONDA-11), the screens (CONDA-12) and the
e2e set (CONDA-13) are not. The requirements are in [spec/formats/conda.md](../spec/formats/conda.md).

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
  rm --> shard
  rm --> rev
  get["GET shard index,<br/>repodata.json[.zst]"] --> idx["index.go<br/>rendered per revision"]
  rec --> idx
  shard --> idx
  getshard["GET &lt;hex&gt;.msgpack.zst"] --> shard
```

| File | Responsibility |
|---|---|
| [format.go](../../internal/formats/conda/format.go) | The descriptor of the class `local` (R-CONDA-001): `FetchAnyFile` and the file properties (Q-CONDA-33), the refused keys (Q-CONDA-18), `NoCopy` (Q-CONDA-38); `Inspect` for the platform's checks; the name rule of patterns |
| [routes.go](../../internal/formats/conda/routes.go) | The layout `<subdir>/<file>`, `parsePath`, `Match`, `Classify` and the five routes of R-CONDA-002 |
| [upload.go](../../internal/formats/conda/upload.go) | `PUT` and `RawDeploy`: the file read while it spools (`condapkg.Read`), its record with Quader's digests, a file once per path (Q-CONDA-6), the claim and the shadowing check, the answer `201` or `200` |
| [hooks.go](../../internal/formats/conda/hooks.go) | `OnCommit`: the name's package row, then the repository's revision row (H-4100); the version, the properties, the record, the name's shard, the removal of shards replaced seven days before (Q-CONDA-36), `package.published` |
| [delete.go](../../internal/formats/conda/delete.go) | `LockRemoval`, `OnItemsRemoved`, `OnItemsRestored`: the records to the trash and back, the versions settled, every touched name's shard written again |
| [index.go](../../internal/formats/conda/index.go) | The shard index and `repodata.json[.zst]`: rendered from rows, kept in the rendition cache under the revision for a caller who reads the whole repository, `ETag`, `304`, `Last-Modified` |
| [filter.go](../../internal/formats/conda/filter.go) | `readAccess` by the host's read scope; the caller's filter: a name passes when the caller may read every live file of it in the subdir (Q-CONDA-37) |
| [handlers_local.go](../../internal/formats/conda/handlers_local.go) | A package file as stored, a shard from its row (current or replaced within seven days), both `private, max-age=31536000, immutable` (Q-CONDA-35) |
| [store.go](../../internal/formats/conda/store.go) | The data port `Store`, implemented by [formatdata/conda](../../internal/formatdata/conda/store.go) over [conda.sql](../../internal/meta/postgres/queries/conda.sql); its row types in [rows](../../internal/formats/conda/rows/rows.go) |
| [view.go](../../internal/formats/conda/view.go), [signatures.go](../../internal/formats/conda/signatures.go), [bastion.go](../../internal/formats/conda/bastion.go) | The version screens' order (conda's `VersionOrder`), no signature (Q-CONDA-20), the Bastion's facts |
| [errors.go](../../internal/formats/conda/errors.go) | Problem details; `conda_file_exists` (`409`) beside the reader's `conda_invalid_package` (`400`) |
| [condatest](../../internal/formats/conda/condatest/condatest.go) | `Build`: a deterministic `.conda` of a few hundred bytes for the tests of the format and of the integration tier |

The migration [00298_conda.sql](../../internal/meta/postgres/migrations/00298_conda.sql) holds the three tables (Q-CONDA-34):

| Table | Key | What it holds |
|---|---|---|
| `conda_records` | the item, removed with it | one row per package file: subdir, file, name, version, build, build number, SHA-256, the stored record; `state` live or trashed |
| `conda_shards` | repository, subdir, SHA-256 | a name's shard bytes; at most one current per name (`replaced_at` null); a replaced one is served by its hash for seven days |
| `conda_index_revisions` | the repository | the revision every commit, removal and restore raises, and its time (a shard index's `created_at`) |

`conda_shards` and `conda_index_revisions` are named in `upstream_repository_purge`, which the migration recreates; `conda_records` goes
with the items.

**What CONDA-7 to CONDA-13 attach to.** The remote adapter and the virtual resolution add their classes to `Classes` in format.go and their
kinds to the routes (R-CONDA-002's table); `serveIndex` in index.go is the local branch the other classes sit beside. `OnCommit` refuses a
commit without an upload of the format, the seam of a remote's fill and of a copy (H-4102). The reindex of R-REPO-016 is a `Reindexer`
on the data port that writes every name's shard again (H-4101). The setup snippets, `VersionLiner`, `DependencyRanges` and the runtime
extractor are CONDA-11's; the screens' facts of `about.json` CONDA-12's.

## The leaves

| Package | Responsibility |
|---|---|
| [condapkg](../../internal/formats/conda/condapkg) | Names, file names and subdirs (R-CONDA-003); the bounded readers of `.conda` and `.tar.bz2` (R-CONDA-004); the record and its three forms (R-CONDA-005) |
| [version](../../internal/formats/conda/version) | conda's `VersionOrder` and the stored sort key (R-CONDA-003) |
| [repodata](../../internal/formats/conda/repodata) | The shard index and shard codecs (R-CONDA-006), the classic index's streaming writer and reader (R-CONDA-007), the merge of a virtual (R-CONDA-018) |

## Tests

| Tier | Where | Seconds | Data |
|---|---|---|---|
| Unit and kit, the format | [internal/formats/conda](../../internal/formats/conda): the kit (`TestR_CONDA_001_R_CONDA_002_Conformance`) over an in-memory twin of the data port ([mem_test.go](../../internal/formats/conda/mem_test.go)), the indexes, a file once, the old shards | about 0.6 | `condatest` packages of a few hundred bytes, the leaves' `.tar.bz2` fixture |
| Integration | [test/integration/condalocal](../../test/integration/condalocal): the routes, the publish through the authentication and the grants, a file once, the index at once, an old shard, the caller's filter, delete and restore, Bearer and Basic | 4.6 and 10.8 in two local runs | `condatest` packages of 300 to 900 bytes |

Run the integration area with `make integration-run ARGS="./test/integration/condalocal/"`. The format has no e2e leg before CONDA-13;
it is listed in [e2e-legs.sh](../../.github/scripts/e2e-legs.sh) as a format without one.
