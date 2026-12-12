# The PyPI format

The format `pypi` ([formats/pypi.md](../spec/formats/pypi.md)) is registered with the class `local`: a repository takes Twine's upload at
its URL and a deploy through `/files/`, stores the file at `packages/<project>/<file>` with a wheel's core metadata beside it, and serves
both. The pages of the simple index answer `501` until they are built; the remote and the virtual class, the clients' setup and the
screens come later. Three leaves read a name, a version and a file name one way for the format, its data port and the grading of
`Requires-Python` (R-ARCH-003).

```mermaid
flowchart LR
  T["POST &lt;repo&gt; (Twine)<br/>PUT /files/…/&lt;file&gt;"] --> U["upload.go: form, digests,<br/>name ↔ version ↔ filetype"]
  U --> R["dist.Read: METADATA or PKG-INFO<br/>untrusted readers"]
  R --> P["publish: deploy, ownership,<br/>pypi_files under the name"]
  P --> C["Commit: the file and,<br/>for a wheel, &lt;file&gt;.metadata"]
  C --> H["hooks.go OnCommit: version row,<br/>properties, pypi_files, event"]
```

## Files

| File | Responsibility |
|---|---|
| [format.go](../../internal/formats/pypi/format.go) | The descriptor (R-PYPI-001), the name rule over `names`, `Inspect` of a file reached by a layout path, the error shape |
| [routes.go](../../internal/formats/pypi/routes.go) | The route table and its matchers (R-PYPI-002), the canonical paths `FilePath` and `MetadataPath`, `Classify`, `PackageDocumentPath` (`simple/<project>/`), the redirect of a page's spelling, the read of a file |
| [upload.go](../../internal/formats/pypi/upload.go) | The multipart form within its bounds, the form's checks in the order of R-PYPI-009, `publish` (grants, ownership, once per file name, the shadowing check, the commit with the companion), `RawDeploy` and `ScreenPublish` (R-PYPI-011) |
| [hooks.go](../../internal/formats/pypi/hooks.go) | `OnCommit`: the version keyed by `pep440.Canonical`, the claim of a first version, the properties, the row and the event; `OnItemsRemoved`: the row to its tombstone (or the trash), the version without a live file, the companion's cascade; `OnItemsRestored` |
| [store.go](../../internal/formats/pypi/store.go) | `Store`, the data port, which [internal/formatdata/pypi](../../internal/formatdata/pypi/store.go) implements over [pypi.sql](../../internal/meta/postgres/queries/pypi.sql) and the table of migration 00246 |
| [view.go](../../internal/formats/pypi/view.go) | The package screens' order (`pep440.CompareStrings`, `SortKey`), pre-releases, the stored versions of a local project |
| [errors.go](../../internal/formats/pypi/errors.go), [text.go](../../internal/formats/pypi/text.go) | One line `<code>: <detail>` of text/plain with the Basic challenge on a `401` (Q-PYPI-19) |
| [rows/rows.go](../../internal/formats/pypi/rows/rows.go) | The values that cross the data port: a file's row and its states, the event of an upload (leaf) |
| [names/names.go](../../internal/formats/pypi/names/names.go) | A project name's rule and PEP 503's normalized name, `Foo.Bar` → `foo-bar` (R-PYPI-003, Q-PYPI-2) |
| [pep440/version.go](../../internal/formats/pypi/pep440/version.go) | `Parse` by the packaging project's pattern; the normal form (`String`), `Canonical` without trailing zeros (Q-PYPI-3), `Public`, `BaseVersion` |
| [pep440/order.go](../../internal/formats/pypi/pep440/order.go) | `Precedence`, the memcmp-ordered encoding of PEP 440's order; `Compare`; `SortKey`, the stored key of R-API-029 |
| [pep440/specifier.go](../../internal/formats/pypi/pep440/specifier.go) | `ParseSpecifiers`; `Match` (every clause), `Admits` and `Filter` (PEP 440's pre-release rule) |
| [dist/filename.go](../../internal/formats/pypi/dist/filename.go) | The wheel's and the sdist's file name: `Parse`, `ParseFor` a project (Q-PYPI-23), the compressed tag sets, `CompareBuild` (R-PYPI-005) |
| [dist/metadata.go](../../internal/formats/pypi/dist/metadata.go) | `Read`: the one `.dist-info/METADATA` of a wheel or the one `PKG-INFO` of an sdist through the untrusted readers; `ParseMetadata`; `Agree` (R-PYPI-005) |

## The table `pypi_files`

One row per file name a local repository took, keyed by `(repo_id, project, filename)`: the canonical version, the kind, the file's
SHA-256 and size, `Requires-Python`, a wheel's core metadata digest, and the state.

| State | Written by | The name |
|---|---|---|
| `live` | `OnCommit` (an upsert: a tombstone of the same bytes comes back) | served |
| `trashed` | `OnItemsRemoved` with the reason `trash` | taken; a restore brings it back |
| `deleted` | `OnItemsRemoved` with any other reason | taken: only the same bytes again (R-PYPI-010) |

The upload checks the row before the commit and again under the package's lock in `OnCommit`, so two uploads of one name with different
bytes cannot both pass. The table is data for a backup (`tables.Register`), and `upstream_repository_purge` deletes its rows.

## A version's sort key

`Precedence` writes one mark per phase; a lower mark sorts first, so the bytes order as packaging's comparison key does:

| Phase | Lowest | Middle | Highest |
|---|---|---|---|
| Release (epoch first, trailing zeros dropped) | end of the list | a segment | — |
| Pre-release | `.devN` of a plain release | `a`, `b`, `rc` and the number | none |
| Post-release | none | `.postN` | — |
| Development release | `.devN` | none | — |
| Local label | none | the label: alphanumeric segment, then numeric, end first | — |

`SortKey` is `versionkey.Of` over it, so `1.0` and `1.0.0` have one precedence and two keys; the version row is keyed by the canonical
form, so the key stored is the canonical form's.

## Tests

Measured on the development machine (`darwin/arm64`), package seconds of `go test` and of the integration run:

| Tier | Test | Data | Seconds |
|---|---|---|---|
| Unit, leaves | `pypi/names`, `pypi/pep440`, `pypi/dist`: the specifications' tables, the metadata reader over crafted archives (`TestR_PYPI_003_*` to `TestR_PYPI_005_*`) | strings; archives of a few hundred bytes built in the test | about 0.5 |
| Unit and kit | `pypi`: `TestR_PYPI_001_Conformance` (the kit), `TestR_PYPI_002_*`, `TestR_PYPI_008_*` to `TestR_PYPI_011_*` over the in-memory host and a twin of the data port ([mem_test.go](../../internal/formats/pypi/mem_test.go)) | wheels and sdists of 300 to 600 bytes | about 0.45 |
| Integration | [test/integration/pypilocal](../../test/integration/pypilocal/): the upload as Twine sends it, once per file name across a delete, one project per normalized name, the core metadata, the deploy through `/files/` | the same, five installations | 7 to 9 |

Agreement with the packaging project was measured once (formats/pypi.md Q-PYPI-23); it is no test. The format has no e2e leg until the
set of its clients exists (R-PYPI-025); a change of its packages renders its screens and runs the reference client's leg.
