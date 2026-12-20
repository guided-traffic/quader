# The Conan format

Status: the class `local` takes and serves packages (packages CONAN-1 to CONAN-4 of
[conan-plan.md](../projektplan/plans/conan-plan.md)): the ping, the login, the upload file by file, the completion of a revision, the
searches, the lists and the downloads. The deletes answer `405` until CONAN-5. The remote, the virtual, the view data, the screens and the
e2e set come with CONAN-6 to CONAN-11. The requirements are in [spec/formats/conan.md](../spec/formats/conan.md).

Three facts to have in your head first:

- **A revision is complete when its manifest is accepted.** `conan upload` sends `conanmanifest.txt` last; every file before it is
  *pending*: stored as an item without a version, served on no path (`ServeCheck`), listed nowhere.
- **One table holds both kinds of revision.** A recipe revision is a row with an empty package ID, a package revision one with it. A binary
  has no row (Q-CONAN-44).
- **Complete is not held.** `rows.Revision.Held` says that the row is complete *and* its manifest is a live item. A complete row whose
  files were removed is reopened by the next upload (`TakeRevision`). Every read answers from held revisions, and a binary needs its held
  recipe revision too.

## The write path

```mermaid
flowchart TB
  put["PUT v2/conans/…/files/&lt;file&gt;"] --> nu["upload.go newUpload<br/>paths.go locate, the file's name"]
  nu --> ad["admit<br/>recipe there, ownership, shadowing"]
  ad --> sp["Spool, X-Checksum-Sha1"] --> so{"storeOnce<br/>the revision"}
  so -- "held" --> ag["again<br/>same bytes 201, metadata/, else 400"]
  so -- "pending, a file" --> cp["hooks.go commitPending<br/>TakeRevision, PutFile"]
  so -- "pending, the manifest" --> co["complete.go<br/>manifest, conanfile.py or conaninfo.txt,<br/>each archive against the manifest"]
  co --> cr["hooks.go commitRevision<br/>package and revision locked,<br/>sameFiles, else errMoved"]
  cr -- "errMoved, at most 3 rounds" --> so
  cr --> jv["joinVersion<br/>version, lead file, auto claim,<br/>package.published"]
  cp --> rows[("conan_revisions<br/>conan_files")]
  jv --> rows
```

The checks read the pending files before the transaction, which can take seconds for a large archive; the transaction then only compares
the SHA-256 of the revision's files with the ones that were checked.

## The read path

```mermaid
flowchart LR
  ref["latest, revisions, files, search<br/>of a reference"] --> rr["filter.go readReference<br/>Authorize, then the endpoint's view"]
  rr --> port[("store.go<br/>Revisions, Files, Binaries")] --> an["answers.go render…"]
  q["v2/conans/search?q="] --> ra["filter.go readAccess<br/>all, some or no names"]
  ra --> pg[("References<br/>2,000 a page")] --> pm["refs.Pattern.Match"] --> rd["filter.go readable"] --> sr["renderReferences"]
  rd -- "next page" --> pg
  an --> wj["writeJSON<br/>ETag, 304"]
  sr --> wj
  f["GET …/files/&lt;file&gt;"] --> dl["download.go<br/>the stored item"]
```

| Question | Answer |
|---|---|
| What is "latest"? | The newest `revised_at`; of two with one time the revision whose text is later. `latest` and `revisions` share the statement |
| Who filters a list? | `readable` alone: the endpoint's exposure and delivery view, then the caller's grant on the reference's `…/latest` path. A new list calls it |
| What bounds an answer? | 10,000 references (Q-CONAN-18) and 32 MiB of `conaninfo.txt` (Q-CONAN-46), beyond it `400 conan_search_too_large` |
| What may a client keep? | A file of a revision for ever (`immutable`), a `metadata/` file and every JSON answer only by asking again |

`ConanReferences` walks the index from one reference to the next, so a search costs the references it passes, not their binaries. The walk
starts at the pattern's literal prefix (`Pattern.Names`), handed in as the pair it starts after. Measured on 2026-12-20 with 11,000
references of 21 revisions each: `q=<name>/*`, which every version range asks, reads 158 buffers in 0.2 ms; a page of 2,000 takes
25 ms.

## The files

| File | Responsibility |
|---|---|
| [format.go](../../internal/formats/conan/format.go) | The descriptor of the class `local` (R-CONAN-001), the name rule, `Inspect` of a file that reaches the repository beside the upload |
| [routes.go](../../internal/formats/conan/routes.go) | Every route of R-CONAN-002 with its matcher; `Classify` of a stored and of a client path; the search path as the package's document path |
| [paths.go](../../internal/formats/conan/paths.go) | `location`: a file's place, between the client's path and the stored one (R-CONAN-005); the forms of a revision and a package ID |
| [login.go](../../internal/formats/conan/login.go) | The ping with its capabilities and `ETag`, `authenticate`, `check_credentials` (R-CONAN-007, R-CONAN-008) |
| [upload.go](../../internal/formats/conan/upload.go) | The upload of one file and its decisions; `handleDelete`, the stand-in CONAN-5 replaces |
| [complete.go](../../internal/formats/conan/complete.go) | R-CONAN-012's checks over the pending files, with the leaves below |
| [hooks.go](../../internal/formats/conan/hooks.go) | `OnCommit` of the three kinds of file, `ServeCheck` for a pending file; `OnItemsRemoved` does nothing yet (CONAN-5) |
| [answers.go](../../internal/formats/conan/answers.go) | `latest`, `revisions`, `files` and the binary search: the renderers, `writeJSON`, the handlers (R-CONAN-006) |
| [search.go](../../internal/formats/conan/search.go) | The recipe search: its pages, its bound, its order (Q-CONAN-47) |
| [filter.go](../../internal/formats/conan/filter.go) | What a caller may read and a request may see: `readAccess`, `readReference`, `readable` |
| [download.go](../../internal/formats/conan/download.go) | A file of a revision with its `Cache-Control` (R-CONAN-005) |
| [errors.go](../../internal/formats/conan/errors.go) | Every refusal as one line `<code>: <sentence>`; the format's own with `400`, the one status whose body Conan prints without a second request (R-CONAN-010) |
| [view.go](../../internal/formats/conan/view.go) | The order of versions and the stored versions; the facts are CONAN-9's |
| [signatures.go](../../internal/formats/conan/signatures.go), [bastion.go](../../internal/formats/conan/bastion.go) | No signature Quader verifies; the Bastion's shape `text` and the replay header `X-Conan-Server-Capabilities` |
| [store.go](../../internal/formats/conan/store.go) | The data port `Store`, implemented by [formatdata/conan](../../internal/formatdata/conan/store.go) over [conan.sql](../../internal/meta/postgres/queries/conan.sql); its row types in [rows](../../internal/formats/conan/rows/rows.go) |
| [conantest](../../internal/formats/conan/conantest/conantest.go) | Recipes and binaries under 1 KB with a true manifest, revision and package ID, for the tests of the format and of the integration tier |

The leaves hold Conan's own rules and import nothing of Quader but `errs`, `untrusted` and each other:

| Leaf | What it answers |
|---|---|
| `refs` | References, their two forms, the search's pattern, the order of versions with a user and channel (R-CONAN-003) |
| `version` | Conan's versions and ranges (R-CONAN-004) |
| `manifest` | `conanmanifest.txt` and the recipe revision as its hash (R-CONAN-012) |
| `conaninfo` | `conaninfo.txt` and the package ID as its hash |
| `archive` | The members of a `.tgz`, `.txz` or `.tzst` held to the manifest in one pass, nothing unpacked |
| `recipe` | The facts of a `conanfile.py`, read as written and never run (R-CONAN-027) |

## The tables

The migration [00323_conan.sql](../../internal/meta/postgres/migrations/00323_conan.sql):

| Table | Column | What it holds |
|---|---|---|
| `conan_revisions` | `repo_id`, `name`, `version`, `rrev`, `package_id`, `prev` | the key; `version` as Quader names it (`1.3.1@acme/stable`), the last two empty for a recipe revision |
| | `state` | `pending` or `complete` |
| | `revised_at` | the revision's time, the database's clock read under the package's lock (Q-CONAN-45); "latest" is the newest |
| | `conaninfo` | a package revision's `conaninfo.txt`, which the binary searches answer from |
| | `last_file_at` | when the last file arrived |
| `conan_files` | `item_id`, `revision_id`, `path` | a file of a revision; the row goes with its item and stays while the item is in the trash |

## Tests

| Tier | Where | Data |
|---|---|---|
| Unit, the leaves | `TestR_CONAN_003_*`, `TestR_CONAN_004_*`, `TestR_CONAN_012_*`, `TestR_CONAN_027_*` in the leaves | fixtures of a few kilobytes in `testdata` |
| Kit | `TestR_CONAN_001_Conformance` ([conformance_test.go](../../internal/formats/conan/conformance_test.go)) over the in-memory twin of the data port ([mem_test.go](../../internal/formats/conan/mem_test.go)). Only the two login routes stand in `NoContent`: check 21 compares every read of the Bastion's reader | `conantest` |
| Unit, the write path | [upload_test.go](../../internal/formats/conan/upload_test.go): each refusal, the checks, two uploads at once, a complete revision, a pending file | `conantest` |
| Unit, the read path | [reads_test.go](../../internal/formats/conan/reads_test.go): every body byte for byte, what is not held, the search with its order and bound, what a caller may read, an endpoint with rules | `conantest`; 10,001 rows without files |
| Integration | [test/integration/conanlocal](../../test/integration/conanlocal/local_test.go): the requests as `conan` sends them against the stack, the uploads and, in [reads_test.go](../../test/integration/conanlocal/reads_test.go), the reads | recipes and binaries under 1 KB |

Run the area with `make integration-run ARGS="./test/integration/conanlocal/"`. The format has no e2e leg yet (R-CONAN-030, CONAN-11).
