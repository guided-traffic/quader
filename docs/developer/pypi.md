# The PyPI format

The format `pypi` ([formats/pypi.md](../spec/formats/pypi.md)) is registered with the class `local`: a repository takes Twine's upload at
its URL and a deploy through `/files/`, stores the file at `packages/<project>/<file>` with a wheel's core metadata beside it, and serves
both, and its simple index in HTML or JSON as `Accept` asks; a version is yanked through the management API. The remote and the virtual
class, the clients' setup and the screens come later. Three leaves read a name, a version and a file name one way for the format, its data port and the grading of
`Requires-Python` (R-ARCH-003).

```mermaid
flowchart LR
  T["POST &lt;repo&gt; (Twine)<br/>PUT /files/…/&lt;file&gt;"] --> U["upload.go: form, digests,<br/>name ↔ version ↔ filetype"]
  U --> R["dist.Read: METADATA or PKG-INFO<br/>untrusted readers"]
  R --> P["publish: deploy, ownership,<br/>pypi_files under the name"]
  P --> C["Commit: the file and,<br/>for a wheel, &lt;file&gt;.metadata"]
  C --> H["hooks.go OnCommit: version row,<br/>properties, pypi_files, event"]
  G["GET simple/&lt;project&gt;/"] --> L["handlers_local.go: pypi_files,<br/>read decision per path, yanks"]
  L --> I["index: one model,<br/>Negotiate(Accept) → HTML or JSON"]
  Y["PUT …/packages/&lt;project&gt;/yank"] --> K["yank.go: Host.Write,<br/>pypi_yanks, event, revision"]
```

## Files

| File | Responsibility |
|---|---|
| [format.go](../../internal/formats/pypi/format.go) | The descriptor (R-PYPI-001), the name rule over `names`, `Inspect` of a file reached by a layout path, the error shape |
| [routes.go](../../internal/formats/pypi/routes.go) | The route table and its matchers (R-PYPI-002), the canonical paths `FilePath` and `MetadataPath`, `Classify`, `PackageDocumentPath` (`simple/<project>/`), the redirect of a page's spelling, the read of a file `immutable` |
| [handlers_local.go](../../internal/formats/pypi/handlers_local.go) | A local repository's `simple/` and `simple/<project>/`: the model from the rows, filtered by the read decision, the yanks; `ETag`, `Vary`, `304`, `406`; the files' `Cache-Control` (R-PYPI-006, R-PYPI-008, Q-PYPI-28) |
| [index/](../../internal/formats/pypi/index/index.go) | The page model and its two renderings, PEP 503 HTML and PEP 691 JSON at api-version 1.1; `Negotiate` by q-value (R-PYPI-006, R-PYPI-007); golden pages in `testdata/` (leaf) |
| [yank.go](../../internal/formats/pypi/yank.go) | `Yanker`: a version's yank and its reason in `pypi_yanks`, the event `package.metadata_changed` with `change` and `reason`, the revision (R-PYPI-012) |
| [signatures.go](../../internal/formats/pypi/signatures.go), [bastion.go](../../internal/formats/pypi/bastion.go) | The declaration (no signature kept, every distribution attested, never a `.metadata`) and the Bastion's facts (R-PYPI-024) |
| [upload.go](../../internal/formats/pypi/upload.go) | The multipart form within its bounds, the form's checks in the order of R-PYPI-009, `publish` (grants, ownership, once per file name, the shadowing check, the commit with the companion), `RawDeploy` and `ScreenPublish` (R-PYPI-011) |
| [hooks.go](../../internal/formats/pypi/hooks.go) | `OnCommit`: the version keyed by `pep440.Canonical`, the claim of a first version, the properties, the row and the event; `OnItemsRemoved`: the row to its tombstone (or the trash), the version without a live file, the companion's cascade, the refusal of a companion removed without its wheel (Q-PYPI-27); `OnItemsRestored` |
| [store.go](../../internal/formats/pypi/store.go) | `Store`, the data port, which [internal/formatdata/pypi](../../internal/formatdata/pypi/store.go) implements over [pypi.sql](../../internal/meta/postgres/queries/pypi.sql) and the tables of migrations 00246 and 00247 |
| [view.go](../../internal/formats/pypi/view.go) | The package screens' order (`pep440.CompareStrings`, `SortKey`), pre-releases, the stored versions of a local project; `Describe` from a version's facts and its yank, the README from its core metadata (R-PYPI-021, R-PYPI-012) |
| [facts.go](../../internal/formats/pypi/facts.go) | `attributesOf`: the facts of the version's first file, bounded, as `package_versions.attributes` keeps them |
| [vulnerability.go](../../internal/formats/pypi/vulnerability.go), [dependencies.go](../../internal/formats/pypi/dependencies.go), [cleanup.go](../../internal/formats/pypi/cleanup.go) | The advisories' name and version (ecosystem `PyPI`), `RangeHolds` by PEP 440, `VersionLine` (R-PYPI-023, R-PYPI-004) |
| [errors.go](../../internal/formats/pypi/errors.go), [text.go](../../internal/formats/pypi/text.go) | One line `<code>: <detail>` of text/plain with the Basic challenge on a `401` (Q-PYPI-19) |
| [rows/rows.go](../../internal/formats/pypi/rows/rows.go) | The values that cross the data port: a file's row and its states, the event of an upload (leaf) |
| [names/names.go](../../internal/formats/pypi/names/names.go) | A project name's rule and PEP 503's normalized name, `Foo.Bar` → `foo-bar` (R-PYPI-003, Q-PYPI-2) |
| [pep440/version.go](../../internal/formats/pypi/pep440/version.go) | `Parse` by the packaging project's pattern; the normal form (`String`), `Canonical` without trailing zeros (Q-PYPI-3), `Public`, `BaseVersion` |
| [pep440/order.go](../../internal/formats/pypi/pep440/order.go) | `Precedence`, the memcmp-ordered encoding of PEP 440's order; `Compare`; `SortKey`, the stored key of R-API-029 |
| [pep440/specifier.go](../../internal/formats/pypi/pep440/specifier.go) | `ParseSpecifiers`; `Match` (every clause), `Admits` and `Filter` (PEP 440's pre-release rule) |
| [dist/filename.go](../../internal/formats/pypi/dist/filename.go) | The wheel's and the sdist's file name: `Parse`, `ParseFor` a project (Q-PYPI-23), the compressed tag sets, `CompareBuild` (R-PYPI-005) |
| [dist/metadata.go](../../internal/formats/pypi/dist/metadata.go) | `Read`: the one `.dist-info/METADATA` of a wheel or the one `PKG-INFO` of an sdist through the untrusted readers; `ParseMetadata`; `Agree` (R-PYPI-005) |
| [dist/requirement.go](../../internal/formats/pypi/dist/requirement.go) | `ParseRequirement`: a `Requires-Dist` line by PEP 508 (name, extras, specifier or `@ url`, marker) |
| [formatdata/pypi/facts.go](../../internal/formatdata/pypi/facts.go) | `Runtimes` (product `python`) and `Dependencies` of a version, written in the commit and read again by the task `describe`; `CoreMetadata` from the stored blob |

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

`pypi_yanks` holds one row per yanked version, keyed by the version row's id (`ON DELETE CASCADE`), with the reason (at most 512
characters) and the time. An unyank deletes the row. The yank hangs on the version, not on a file, so a file trashed and restored keeps
it; a version whose every file is trashed does not (H-3260). The table is data for a backup.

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

## A version's facts

The commit writes them once, from the first file's core metadata; nothing reads an archive again for them.

| Fact | Kept in | Read by |
|---|---|---|
| Summary, license, keywords, links, author, maintainer, `Requires-Python`, `Requires-Dist`, extras, README type | `package_versions.attributes` (each value at most 1 KiB, a list at most 500) | `Describe`, the runtimes and the dependents |
| `Requires-Python` | `package_runtimes`, product `python` | the end-of-life verdict (R-VULN-056) |
| `Requires-Dist` | `package_dependencies`, the name per PEP 503 | **Used by**, `dependsOn` (R-API-086) |
| README | the stored core metadata: a wheel's `<file>.metadata`, an sdist's `PKG-INFO` from the `.tar.gz` | `Describe` with `ViewReadme`, at most 64 KiB |

## Tests

Measured on the development machine (`darwin/arm64`), package seconds of `go test` and of the integration run:

| Tier | Test | Data | Seconds |
|---|---|---|---|
| Unit, leaves | `pypi/names`, `pypi/pep440`, `pypi/dist`: the specifications' tables, the metadata reader over crafted archives (`TestR_PYPI_003_*` to `TestR_PYPI_005_*`) | strings; archives of a few hundred bytes built in the test | about 0.5 |
| Unit | `pypi/index`: the negotiation table, the golden pages, a file's entry (`TestR_PYPI_006_*`, `TestR_PYPI_007_*`) | a model of three files; pages of a few hundred bytes | about 0.2 |
| Unit and kit | `pypi`: `TestR_PYPI_001_Conformance` (the kit, with the yank's fixture), `TestR_PYPI_002_*`, `TestR_PYPI_006_*`, `TestR_PYPI_008_*` to `TestR_PYPI_012_*` over the in-memory host and a twin of the data port ([mem_test.go](../../internal/formats/pypi/mem_test.go)) | wheels and sdists of 300 to 600 bytes | about 0.5 |
| Unit | `pypi`: `TestR_PYPI_021_*` (the view over an uploaded wheel), `TestR_PYPI_023_*` (the advisories' name and version), `TestR_PYPI_004_AnEpochIsALineOfItsOwn`, the kit's lines and ranges; `pypi/dist`: `TestR_PYPI_023_*` (PEP 508); `formatdata/pypi`: `TestR_VULN_038_*`, `TestR_API_086_*` | a core metadata file of about 700 bytes; strings | within the rows above |
| Integration | [test/integration/pypilocal](../../test/integration/pypilocal/): the upload as Twine sends it, once per file name across a delete, one project per normalized name, the core metadata, the deploy through `/files/`; the pages, the yank and the deletes ([pages_test.go](../../test/integration/pypilocal/pages_test.go), one installation, about 5 s) | the same, six installations | about 14 |

Agreement with the packaging project was measured once (formats/pypi.md Q-PYPI-23); it is no test. The format has no e2e leg until the
set of its clients exists (R-PYPI-025); a change of its packages renders its screens and runs the reference client's leg.
