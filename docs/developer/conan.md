# The Conan format

Status: the leaves (packages CONAN-1 and CONAN-2 of [conan-plan.md](../projektplan/plans/conan-plan.md)) and the write path of the class
`local` (CONAN-3) are built: the ping, the login, the upload file by file and the completion of a revision. Every route is declared; the
reads answer `404` until CONAN-4, the deletes `405` until CONAN-5. The remote, the virtual, the view data, the screens and the e2e set come
with CONAN-6 to CONAN-11. The requirements are in [spec/formats/conan.md](../spec/formats/conan.md).

Three facts to have in your head first:

- **A revision is complete when its manifest is accepted.** `conan upload` sends `conanmanifest.txt` last; every file before it is
  *pending*: stored as an item without a version, served on no path (`ServeCheck`), listed nowhere.
- **One table holds both kinds of revision.** A recipe revision is a row with an empty package ID, a package revision one with it. A binary
  has no row (Q-CONAN-44).
- **Complete is not held.** `rows.Revision.Held` says that the row is complete *and* its manifest is a live item. A complete row whose
  files were removed is reopened by the next upload (`TakeRevision`).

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

| File | Responsibility |
|---|---|
| [format.go](../../internal/formats/conan/format.go) | The descriptor of the class `local` (R-CONAN-001), the name rule, `Inspect` of a file that reaches the repository beside the upload |
| [routes.go](../../internal/formats/conan/routes.go) | Every route of R-CONAN-002 with its matcher; `Classify` of a stored and of a client path; the search path as the package's document path |
| [paths.go](../../internal/formats/conan/paths.go) | `location`: a file's place, between the client's path and the stored one (R-CONAN-005); the forms of a revision and a package ID |
| [login.go](../../internal/formats/conan/login.go) | The ping with its capabilities and `ETag`, `authenticate`, `check_credentials` (R-CONAN-007, R-CONAN-008) |
| [upload.go](../../internal/formats/conan/upload.go) | The upload of one file and its decisions; `handleAbsent`, `handleSearch` and `handleDelete`, the stand-ins CONAN-4 and CONAN-5 replace |
| [complete.go](../../internal/formats/conan/complete.go) | R-CONAN-012's checks over the pending files, with the leaves below |
| [hooks.go](../../internal/formats/conan/hooks.go) | `OnCommit` of the three kinds of file, `ServeCheck` for a pending file; `OnItemsRemoved` does nothing yet (CONAN-5) |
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
| | `conaninfo` | a package revision's `conaninfo.txt`, which the binary searches will answer from (CONAN-4) |
| | `last_file_at` | when the last file arrived |
| `conan_files` | `item_id`, `revision_id`, `path` | a file of a revision; the row goes with its item and stays while the item is in the trash |

## Tests

| Tier | Where | Data |
|---|---|---|
| Unit, the leaves | `TestR_CONAN_003_*`, `TestR_CONAN_004_*`, `TestR_CONAN_012_*`, `TestR_CONAN_027_*` in the leaves | fixtures of a few kilobytes in `testdata` |
| Kit | `TestR_CONAN_001_Conformance` ([conformance_test.go](../../internal/formats/conan/conformance_test.go)) over the in-memory twin of the data port ([mem_test.go](../../internal/formats/conan/mem_test.go)). Every read stands in `NoContent`, so check 21 compares nothing (ADR-813); the first read CONAN-4 serves has to leave that list | `conantest` |
| Unit, the write path | [upload_test.go](../../internal/formats/conan/upload_test.go): each refusal, the checks, two uploads at once, a complete revision, a pending file | `conantest` |
| Integration | [test/integration/conanlocal](../../test/integration/conanlocal/local_test.go): the requests as `conan` sends them against the stack | recipes and binaries under 1 KB |

Run the area with `make integration-run ARGS="./test/integration/conanlocal/"`. The format has no e2e leg yet (R-CONAN-030, CONAN-11).
