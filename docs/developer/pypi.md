# The PyPI format

The format `pypi` ([formats/pypi.md](../spec/formats/pypi.md)) is registered with the classes `local`, `remote` and `virtual`: a local repository
takes Twine's upload at its URL and a deploy through `/files/`, stores the file at `packages/<project>/<file>` with a wheel's core
metadata and an upload's checked PEP 740 attestations (`<file>.provenance`) beside it, and serves them, and its simple index in HTML or JSON as `Accept` asks; a version is yanked through the management
API. A remote reads an upstream index's project pages (JSON first, PEP 691), serves them rewritten to its own addresses, and stores the
files the pages name, from wherever the page says they live; in mode mirror it lists the upstream's projects and stores their files
ahead (R-PYPI-016). A virtual repository merges its members' pages by file name and takes an upload into its deploy target. The
clients are pip with Twine, uv and Poetry ([setup.go](../../internal/formats/pypi/setup.go)). Three leaves read a name, a version and a file name one way for the format, its data port
and the grading of
`Requires-Python` (R-ARCH-003).

```mermaid
flowchart LR
  T["POST &lt;repo&gt; (Twine)<br/>PUT /files/…/&lt;file&gt;"] --> U["upload.go: form, digests,<br/>name ↔ version ↔ filetype"]
  U --> R["dist.Read: METADATA or PKG-INFO<br/>untrusted readers"]
  R --> P["publish: deploy, ownership,<br/>the attestations' check, pypi_files under the name"]
  P --> C["Commit: the file and,<br/>for a wheel, &lt;file&gt;.metadata,<br/>if attested, &lt;file&gt;.provenance"]
  C --> H["hooks.go OnCommit: version row,<br/>properties, pypi_files, event"]
  G["GET simple/&lt;project&gt;/"] --> L["handlers_local.go: pypi_files,<br/>read decision per path, yanks"]
  L --> I["index: one model, api-version 1.3,<br/>Negotiate(Accept) → HTML or JSON"]
  Y["PUT …/packages/&lt;project&gt;/yank"] --> K["yank.go: Host.Write,<br/>pypi_yanks, event, revision"]
```

The remote class runs on the remote engine; the format adds the request, the parse, the URL map and the digest:

```mermaid
flowchart LR
  G["GET simple/&lt;project&gt;/<br/>(remote)"] --> M["engine: stored page, fresh 600 s,<br/>else upstream with Accept v1+json"]
  M --> PF["remote.go PrepareFill: index.Parse,<br/>URL map packages/&lt;project&gt;/&lt;file&gt;[.metadata, .provenance]"]
  PF --> YK["remote_yank.go recordPageYanks (OnFill):<br/>pypi_yanks of the held versions"]
  M --> RH["handlers_remote.go: the page, held files,<br/>delivery rules, read decision"]
  RH --> I2["index: Quader's page,<br/>relative addresses"]
  F["GET packages/&lt;project&gt;/&lt;file&gt;<br/>(remote)"] --> BA["remote.go BeforeArtifact:<br/>cached, else the page's SHA-256"]
  BA --> FE["engine: the URL map's address,<br/>bytes checked, streamed"]
  FE --> IF["remote_fill.go InspectFill:<br/>dist.Read of the spool"]
  IF --> CF["hooks_remote.go commitFill: version,<br/>properties, pypi_files row,<br/>the provenance's fetch queued,<br/>a new version's yank (recordFileYank)"]
```

A mirror's pass (R-REPO-051) lends the lister an upstream; [mirror.go](../../internal/formats/pypi/mirror.go) sends nothing of its own:

| Call | What it reads | What it returns |
|---|---|---|
| `MirrorMethods` | nothing | `listing`, `names`; no feed (Q-PYPI-17) |
| `MirrorNames` `listing` | `Get` of the index URL, JSON first, at most `MaxListBytes` (128 MiB); none for a scope of exact names | the admitted names after the cursor's last one, sorted, at most `Limit` (Q-PYPI-57) |
| `MirrorNames` `names` | nothing | the include patterns without a wildcard |
| `MirrorPlan` | `Document` of `simple/<project>` (the remote's stored page) | every wheel and sdist, a yanked one too (Q-PYPI-56), newest version first; after a wheel its `.metadata` where the page announces a SHA-256 (`entryPaths`) |

`entryPaths` of [remote.go](../../internal/formats/pypi/remote.go) is the one list of a version's paths: `MirrorPlan`, `VersionProbe` and
the probes of a remote and a virtual repository name the same, so a pass and a download ahead store the same (the kit's check 28).

The virtual class runs on the virtual engine; the format adds each member's document and the merge, and decides the caller's read per
member on the merged files; a file's provenance is the one of the member the merged page takes the file from (R-PYPI-029). An upload
and a `/files/` deploy are write routes of the class local: the platform's dispatch sends them to the deploy target, and the format has
no code for it.

```mermaid
flowchart LR
  G["GET simple/&lt;project&gt;/<br/>(virtual)"] --> PL["engine: the plan (claims, pins,<br/>patterns, read), the merged cache"]
  PL --> LD["virtual.go LocalDocument:<br/>a local member's rows and yanks"]
  PL --> RD["engine: a remote member's<br/>stored page"]
  LD & RD --> MG["virtual.go Merge: by file name,<br/>first member wins, member's key kept"]
  MG --> RB["handlers_virtual.go readable:<br/>PathsAllowed per member"]
  RB --> I3["index: one model, HTML or JSON,<br/>a provenance's path made absolute"]
  F["GET packages/&lt;project&gt;/&lt;file&gt;<br/>(virtual)"] --> AR["engine: local item, remote cache,<br/>remote fetch, per member"]
  PV["GET &lt;file&gt;.provenance<br/>(virtual)"] --> RB
  RB --> VP["handlers_virtual.go virtualProvenance:<br/>the file's member: local item<br/>or remote document"]
```

## Files

| File | Responsibility |
|---|---|
| [format.go](../../internal/formats/pypi/format.go) | The descriptor (R-PYPI-001) with the remote's facts in `remoteFacts` (the preset, the periods, the probe, the catalogue, the canon, the download unit), the name rule over `names`, `Inspect` of a file reached by a layout path, the error shape |
| [remote.go](../../internal/formats/pypi/remote.go) | The remote adapter (R-PYPI-013): the upstream request with JSON first, the type check, `PrepareFill`'s URL map rows (a provenance's among them) and the bound of a fetched provenance, `OnFill` (the page's yanks), `Rewrite`, `BeforeArtifact` (the page's SHA-256 a fill is held to), `DocumentNamedArtifacts`, `ProbeContent`, the version canon |
| [remote_fill.go](../../internal/formats/pypi/remote_fill.go) | `FillInspector` and `FillStreamer`: a cached wheel's or sdist's core metadata read from the spool; a file an upload would refuse is stored and marked `pypi.unread` (R-PYPI-013, Q-STOR-2210); `commitFill` over a stored file replaces its core metadata and the version's facts (Q-STOR-8750) |
| [remote_yank.go](../../internal/formats/pypi/remote_yank.go) | The upstream's yank on a remote's versions (Q-PYPI-63): `recordPageYanks` at a page's fill under the package's lock, `recordFileYank` for a version a file's fill creates, `heldYanks` the rule the copy shares (Q-PYPI-61); `SetRemoteYanks` writes without an event |
| [handlers_remote.go](../../internal/formats/pypi/handlers_remote.go) | A remote's project page: the stored upstream page, the files it holds that the page no longer lists (Q-REPO-494), the delivery rules and the read decision (R-PYPI-015); a remote's file and the probe of a `HEAD` (Q-PYPI-15); a remote's `.provenance`, a document read only when the page names it (R-PYPI-029) |
| [signatures_fetch.go](../../internal/formats/pypi/signatures_fetch.go) | `FetchSignatures`: the job `signature-fetch` of a remote's file asks for its provenance when the stored page names one, none otherwise (R-PYPI-029, R-SIG-026); a provenance a client stored before the file is detected again by the run's read (Q-SIG-460) |
| [hooks_remote.go](../../internal/formats/pypi/hooks_remote.go) | `commitFill`: a cached file's version row with its facts and its rows of the runtime and the dependencies (`PutVersionFacts`), its properties and its `pypi_files` row; the fetch of its provenance queued (R-PYPI-029); a new version's yank from the stored page, which `InspectFill` read and whose digest the commit compares ([Q-ARCH-150040](../spec/architecture.md#q-arch-150040--what-a-hook-needs-of-a-stored-document-is-read-before-its-transaction-and-the-documents-digest-compared-in-it)) and whose row it holds before the project's (`HoldPageDigest`, [Q-ARCH-150140](../spec/architecture.md#q-arch-150140--a-file-fill-holds-the-row-of-the-document-its-facts-came-from)); no claim |
| [probe_hint.go](../../internal/formats/pypi/probe_hint.go) | `ProbeHint`: the upstream test's hint `pypi_simple_index_expected` for an address that answers a site's page or JSON without `projects` (R-PYPI-014) |
| [setup.go](../../internal/formats/pypi/setup.go) | The clients pip and Twine (one client, Q-PYPI-35), uv and Poetry, and their snippets per class; the token through `QUADER_TOKEN` into `~/.netrc`, uv's and Twine's variables, Poetry's prompt (R-PYPI-020, Q-PYPI-20) |
| [guide.go](../../internal/formats/pypi/guide.go), [guide/](../../internal/formats/pypi/guide/) | The guide's sections per class and client (R-UI-049); their headings in [guide-titles.ts](../../web/src/app/features/guides/guide-titles.ts) |
| [catalogue.go](../../internal/formats/pypi/catalogue.go) | The upstream catalogue: the lookup by exact name over the project page, no search, no levels; `VersionProbe` (R-PYPI-014) |
| [mirror.go](../../internal/formats/pypi/mirror.go) | `discover.Lister`: the methods, the listing over the project list, the exact names, the plan of a project's page (R-PYPI-016) |
| [virtual.go](../../internal/formats/pypi/virtual.go) | The virtual adapter (R-PYPI-017): `virtualFacts` (the class, `priorityMembers`), `Strategy` (a page merges, a file is the first member's), `LocalDocument` (a local member's files with their yanks and provenance paths as a document with its revision, those of copied versions marked), `Merge` (Q-PYPI-18; a copied file's upload time from the first remote member that lists it; a remote member's page and held files, its delivery rules, a restricted member's cached versions, a member left out with what it holds) |
| [handlers_virtual.go](../../internal/formats/pypi/handlers_virtual.go) | A virtual's `simple/` (the union of the members' own lists, less what claims and delivery rules keep away), `simple/<project>/` (the merged document, the caller's read per member, 404 when nothing is left), a provenance's path made absolute on the virtual's address; a file through the engine and the probe of a `HEAD` with the serving member's files of the version; `virtualProvenance`, the provenance of the member the merged page takes the file from (R-PYPI-029) |
| [routes.go](../../internal/formats/pypi/routes.go) | The route table and its matchers (R-PYPI-002), the canonical paths `FilePath`, `MetadataPath` and `ProvenancePath`, `companionOf`, `Classify`, `PackageDocumentPath` (`simple/<project>/`), the redirect of a page's spelling, the read of a file `immutable` |
| [handlers_local.go](../../internal/formats/pypi/handlers_local.go) | A local repository's `simple/` and `simple/<project>/`: the model from the rows, filtered by the read decision, the yanks, a provenance's absolute URL through `Host.Links` (R-PYPI-028); `ETag`, `Vary`, `304`, `406`; the files' `Cache-Control` (R-PYPI-006, R-PYPI-008, Q-PYPI-28) |
| [index/](../../internal/formats/pypi/index/index.go) | The page model and its two renderings, PEP 503 HTML and PEP 691 JSON at api-version 1.3 with PEP 740's `provenance`; `Negotiate` by q-value (R-PYPI-006, R-PYPI-007); `Parse` of an upstream's page in either form into the model ([parse.go](../../internal/formats/pypi/index/parse.go), R-PYPI-013);
`ParseList` of an upstream's project list, its JSON read one entry at a time ([list.go](../../internal/formats/pypi/index/list.go),
R-PYPI-016); golden pages and pypi.org's two forms of six's page in `testdata/` (leaf) |
| [copy.go](../../internal/formats/pypi/copy.go) | `VersionClosure`: a release's files and the companions the source holds (`HeldItems`), no rename (Q-PYPI-58, ADR-494); out of a remote `renewRemote` first renews a page past its period and fetches a wheel's missing `.metadata` through the remote's upstream within 30 s (Q-PYPI-62, ADR-580), and a page still past it refuses each file with `pypi_page_stale` (`staleClosure`, Q-PYPI-64), whose cause is the error of the upstream's `Renew` (`renewer`, Q-PYPI-7170; [files.md](files.md#copy-and-move)); `OnItemsCopied`: a release stored as its upload: a file name held or held with other bytes `pypi_file_exists`, the claim, a new version with the source's facts and yank (`sourceYank`: a local's row, a remote's stored page, Q-PYPI-61) or the files a held version lacks (Q-PYPI-59), the rows with the companions' digests the copy brought, also at a file the target holds (`nameCompanions`, Q-STOR-90200), `package.published` with `copiedFrom` (R-PYPI-012) |
| [yank.go](../../internal/formats/pypi/yank.go) | `Yanker`: the right a copied version's mark takes (`formats.AuthorizeMark`), a version's yank and its reason in `pypi_yanks`, the event `package.metadata_changed` with `change` and `reason`, the revision (R-PYPI-012) |
| [signatures.go](../../internal/formats/pypi/signatures.go), [bastion.go](../../internal/formats/pypi/bastion.go) | The declaration (two kinds of `pep740`, every distribution attested, never a companion), `Detect` (one candidate per attestation of a `.provenance`, located by its JSON pointer), `Gate` (R-PYPI-027) and the Bastion's facts (R-PYPI-024) |
| [attestations.go](../../internal/formats/pypi/attestations.go) | The field `attestations` split into at most 8 objects, the call of `CheckAttestations`, the answer `Attestation <n>: <detail> (<reason>).`, the provenance object assembled byte for byte (R-PYPI-026, R-PYPI-027) |
| [upload.go](../../internal/formats/pypi/upload.go) | The multipart form within its bounds (`formReader`: 16 MiB besides the file, 64 KiB before a part's content, Q-PYPI-110; the field `attestations` up to 256 KiB), the form's checks in the order of R-PYPI-009, `gate` (grants and ownership, decided once: before the file when the form names it first, Q-PYPI-111), `publish` (what the gate has not decided, the attestations' check, once per file name, the shadowing check, the commit with the companions), `RawDeploy` (the gate on the file's name before the body, Q-PYPI-112) and `ScreenPublish` (R-PYPI-011) |
| [hooks.go](../../internal/formats/pypi/hooks.go) | `OnCommit`: the version keyed by `pep440.Canonical`, the claim of a first version, the properties, the row and the event; `OnItemsRemoved`: the row to its tombstone (or the trash), unless another file holds the name (`stillHeld`), the version without a live file, the companions' cascade (`.metadata`, `.provenance`), the refusal of a companion removed without its file (Q-PYPI-27); a remote's removal moves the rows alone; `OnItemsRestored` |
| [store.go](../../internal/formats/pypi/store.go) | `Store`, the data port, which [internal/formatdata/pypi](../../internal/formatdata/pypi/store.go) implements over [pypi.sql](../../internal/meta/postgres/queries/pypi.sql) and the tables of migrations 00246, 00247 and 00250 |
| [view.go](../../internal/formats/pypi/view.go) | The package screens' order (`pep440.CompareStrings`, `SortKey`), pre-releases, the stored versions of a local project; `Describe` from a version's facts and its yank, the README from its core metadata, `ReadmeText` for any markup but Markdown (R-PYPI-021, R-PYPI-012, Q-PYPI-36) |
| [facts.go](../../internal/formats/pypi/facts.go) | `attributesOf`: the facts of the version's first file, bounded, as `package_versions.attributes` keeps them |
| [vulnerability.go](../../internal/formats/pypi/vulnerability.go), [dependencies.go](../../internal/formats/pypi/dependencies.go), [cleanup.go](../../internal/formats/pypi/cleanup.go) | The advisories' name and version (ecosystem `PyPI`), `RangeHolds` by PEP 440, `VersionLine` (R-PYPI-023, R-PYPI-004) |
| [errors.go](../../internal/formats/pypi/errors.go), [text.go](../../internal/formats/pypi/text.go) | One line `<code>: <detail>` of text/plain with the Basic challenge on a `401` (Q-PYPI-19) |
| [rows/rows.go](../../internal/formats/pypi/rows/rows.go) | The values that cross the data port: a file's row and its states, the event of an upload (leaf) |
| [names/names.go](../../internal/formats/pypi/names/names.go) | A project name's rule and PEP 503's normalized name, `Foo.Bar` → `foo-bar` (R-PYPI-003, Q-PYPI-2) |
| [pep440/version.go](../../internal/formats/pypi/pep440/version.go) | `Parse` by the packaging project's pattern; the normal form (`String`), `Canonical` without trailing zeros (Q-PYPI-3), `Public`, `BaseVersion` |
| [pep440/order.go](../../internal/formats/pypi/pep440/order.go) | `Precedence`, the memcmp-ordered encoding of PEP 440's order; `Compare`; `SortKey`, the stored key of R-API-029 |
| [pep440/specifier.go](../../internal/formats/pypi/pep440/specifier.go) | `ParseSpecifiers`; `Match` (every clause), `Admits` and `Filter` (PEP 440's pre-release rule) |
| [dist/filename.go](../../internal/formats/pypi/dist/filename.go) | The wheel's and the sdist's file name: `Parse`, `ParseFor` a project (Q-PYPI-23), the compressed tag sets, `CompareBuild` (R-PYPI-005) |
| [dist/metadata.go](../../internal/formats/pypi/dist/metadata.go) | `Read`: the one `.dist-info/METADATA` of a wheel or the one `PKG-INFO` of an sdist through the untrusted readers, of at most `MaxEntries` (150,000, Q-PYPI-380) entries, a file an sdist's tar holds twice alike read once; `ParseMetadata`; `Agree` (R-PYPI-005) |
| [dist/requirement.go](../../internal/formats/pypi/dist/requirement.go) | `ParseRequirement`: a `Requires-Dist` line by PEP 508 (name, extras, specifier or `@ url`, marker) |
| Web: [pypi-files.ts](../../web/src/app/features/packages/pypi-files.ts), `pypiFacts`, `pypiDependencies`, `pypiLinks` of [version-metadata.ts](../../web/src/app/views/packages/version-metadata.ts) | A version's **Files** in words from the tags (PEP 425, PEP 600, PEP 656), its facts, dependencies and project links (R-PYPI-021, Q-UI-2017) |
| Web: [pypi-api.ts](../../web/src/app/api/pypi-api.ts), [pypi-upload-dialog.ts](../../web/src/app/features/repositories/content/pypi-upload-dialog.ts) | **Upload package**: the file below `/files/` with an upload token (R-PYPI-011) |
| [formatdata/pypi/facts.go](../../internal/formatdata/pypi/facts.go) | `Runtimes` (product `python`) and `Dependencies` of a version, written in the commit and read again by the task `describe`; `CoreMetadata` from the stored blob, and `VersionFiles`: whether a version holds a wheel, a source distribution and a file to read the core metadata from |
| [formatdata/pypi/remote_copy.go](../../internal/formatdata/pypi/remote_copy.go) | What a copy out of a remote reads: `StoredPage`, the project page the remote stores; `StoredPageState`, whether it is current on the database clock and when it was validated; `BackgroundUpstream`, the remote's upstream (`Host.BackgroundUpstream`), bound by the composition root (`BindBackground`) |

## The table `pypi_files`

One row per file name a local repository took or a remote cached, keyed by `(repo_id, project, filename)`: the canonical version, the kind, the file's
SHA-256 and size, `Requires-Python`, a wheel's core metadata digest, the provenance's SHA-256 (`provenance_sha256`, migration 00250,
NULL for a file uploaded without attestations), and the state.

| State | Written by | The name |
|---|---|---|
| `live` | `OnCommit` (an upsert: a tombstone of the same bytes comes back) | served |
| `trashed` | `OnItemsRemoved` with the reason `trash` | taken; a restore brings it back |
| `deleted` | `OnItemsRemoved` with any other reason | taken: only the same bytes again (R-PYPI-010) |

The upload checks the row before the commit and again under the package's lock in `OnCommit`, so two uploads of one name with different
bytes cannot both pass. A remote's fill upserts its row in `commitFill`, and an eviction leaves a tombstone a later fill makes live
again. The table is data for a backup (`tables.Register`), and `upstream_repository_purge` deletes its rows; after a restore without the
remote caches the purger `pypi-remote` ([internal/backup/fixup/pypi.go](../../internal/backup/fixup/pypi.go)) empties every remote's cache
and deletes its rows (R-BAK-008).

`pypi_yanks` holds one row per yanked version, keyed by the version row's id (`ON DELETE CASCADE`), with the reason (at most 512
characters) and the time. An unyank deletes the row. The yank hangs on the version, not on a file, so a file trashed and restored keeps
it; a version whose every file is trashed keeps its row too, and the restore brings it back with the version (storage.md Q-STOR-748). The table is data for a backup.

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
| Unit, leaves | `pypi/names`, `pypi/pep440`, `pypi/dist`: the specifications' tables, the metadata reader over crafted archives (`TestR_PYPI_003_*` to `TestR_PYPI_005_*`) | strings; archives of a few hundred bytes built in the test, one of 60 KB with 10,002 entries | about 0.5 |
| Unit | `pypi/index`: the negotiation table, the golden pages, a file's entry and its provenance, the parse of pypi.org's two forms (`TestR_PYPI_006_*`, `TestR_PYPI_007_*`, `TestR_PYPI_028_*`, `TestR_PYPI_013_*`) | a model of three files; pages of a few hundred bytes; six's page as pypi.org serves it, about 1.1 KB per form | about 0.2 |
| Unit and kit | `pypi`: `TestR_PYPI_001_R_PYPI_024_Conformance` (the kit, with the yank's fixture and the remote's fixtures of [remote_conformance_test.go](../../internal/formats/pypi/remote_conformance_test.go): checks 4, 21 to 24 and 28), `TestR_REPO_065_WhatAProbeOfPyPIIs`, `TestR_PYPI_002_*`, `TestR_PYPI_006_*`, `TestR_PYPI_008_*` to `TestR_PYPI_012_*` over the in-memory host and a twin of the data port ([mem_test.go](../../internal/formats/pypi/mem_test.go)) | wheels and sdists of 300 to 600 bytes | about 0.5 |
| Unit | `pypi`: `TestR_PYPI_020_*` (every snippet of every class and client, the guide, no token on a command line), `TestR_PYPI_014_TheHintNamesTheIndexURL` | templates and bodies of a few hundred bytes | about 0.05 |
| Web unit | `pypi-files.spec.ts`, `pypi-api.spec.ts`, `pypi-upload-dialog.spec.ts`, the PyPI cases of `package-version.spec.ts`, `repository-create.spec.ts`, `remote-upstream.spec.ts`, `grade-details.spec.ts` | the fakes' project of four files | about 0.6 in all |
| Renders | `new-pypi-*`, `setup-pypi-*`, `package-pypi-versions`, `package-version-pypi-*` over the seed of [pypi.ts](../../web/e2e/renders/pypi.ts): a version of six wheels and an sdist, a yanked version, a remote that stored the sdist of one version and the yanked wheel of another (`repository-pypi-cache`, `package-version-pypi-cached-yanked`) | files of a few hundred bytes (4.6 KiB in all) | 14 screens and kinds; 3.9 to 4.9 min locally for the 11 before `setup-pypi-uv`, the seed included |
| Unit | `pypi`: `TestR_PYPI_021_*` (the view over an uploaded wheel), `TestR_PYPI_023_*` (the advisories' name and version), `TestR_PYPI_004_AnEpochIsALineOfItsOwn`, the kit's lines and ranges; `pypi/dist`: `TestR_PYPI_023_*` (PEP 508); `formatdata/pypi`: `TestR_VULN_038_*`, `TestR_API_086_*` | a core metadata file of about 700 bytes; strings | within the rows above |
| Integration | [test/integration/pypilocal](../../test/integration/pypilocal/): the upload as Twine sends it, once per file name across a delete, one project per normalized name, the core metadata, the deploy through `/files/`; the pages, the yank, a project's copy into a second repository with its core metadata and yank ([copy_test.go](../../test/integration/pypilocal/copy_test.go), 0.28 s) and the deletes ([pages_test.go](../../test/integration/pypilocal/pages_test.go), one installation, about 5 s) | the same, six installations | about 14 |
| Unit | `pypi`: `TestR_PYPI_016_*`, the list in both forms paged by the scope and what it refuses, the plan of a page with a wheel's `.metadata`, over a fake upstream ([mirror_test.go](../../internal/formats/pypi/mirror_test.go)) | lists of seven names, a page of seven entries | under 0.01 |
| Unit | `pypi`: `TestR_PYPI_017_*` (the merge over fakes in shuffled order, a restricted member, yanks; the pages of a virtual over a fake engine), `TestR_PYPI_029_AVirtualServesEachFilesProvenanceFromItsMember`, `TestR_REPO_065_WhatAProbeOfPyPIIsThroughAVirtualRepository`, the kit's check 5 with the merge fixture of [virtual_test.go](../../internal/formats/pypi/virtual_test.go) | pages and rows of a few hundred bytes | within the rows above |
| Integration | [test/integration/pypivirtual](../../test/integration/pypivirtual/): an upload in Twine's form and through `/files/` via the virtual into its target, `405` without one, the merged page in both forms, a claimed project served from its claimant alone with no stub request, files, `.metadata` and `.provenance` through their members, the list's union, a path pattern of a grant per member; against the counting stub | two projects, three local files and six of the stub of about 300 bytes, one installation | 4.4 |
| Integration | [test/integration/pypiremote](../../test/integration/pypiremote/): the page once per period, a file once, the digest and the extra hosts, a file before its page, an HTML-only index, a remembered 404, the delivery rules and the account, a yank's `422`, a yanked release marked on the remote's version and copied into a local repository with the `.metadata` the copy fetched, the yank lifted upstream and gone at the page's next fill, an offline remote's stale page refused as Quader's own doing ([copy_test.go](../../test/integration/pypiremote/copy_test.go), 0.74 s and 0.06 s), the purger, a mirror's pass and its `.metadata` served with the stub stopped ([mirror_test.go](../../test/integration/pypiremote/mirror_test.go), 0.27 s and 0.05 s); against the counting stub [test/pypistub](../../test/pypistub/stub.go) | seven projects of one to five files of about 300 bytes, one installation | about 5.2 |

| Unit and kit | `pypi`: kit check 31 over six 1.17 copied into a second repository of the twin; `TestR_PYPI_012_ACopiedReleaseKeepsItsFilesCompanionsAndYank`: the page's core metadata and yank, `package.published` with `copiedFrom`, a held version's own yank, a copy without the companion, a tombstone's `pypi_file_exists`, a rename's `422`; `TestR_PYPI_012_ACopyOutOfARemoteTakesTheUpstreamsYankAndCoreMetadata`: the stored page's yank, a lifted yank, the missing `.metadata` fetched over a fake upstream, none without one; `TestR_PYPI_012_ACopyOutOfARemoteWhoseUpstreamDoesNotAnswerRefusesAStalePage`: the refusal says what the copy lacks and carries the cause; `TestR_PYPI_012_ARemoteMarksTheVersionsItsUpstreamYanked` ([remote_yank_test.go](../../internal/formats/pypi/remote_yank_test.go)): a file's fill and a page's fill yank and unyank the held versions, no row for one not held, no event | wheels and sdists of a few hundred bytes | under 0.01 each (measured 2026-12-14 and 2026-12-15) |
| Unit and kit | `pypi`: `TestR_PYPI_026_*`, `TestR_PYPI_027_*`, `TestR_PYPI_028_*` (the page's provenance on two base URLs) ([attestations_test.go](../../internal/formats/pypi/attestations_test.go)) over the double `formattest.Attestations`; the kit's check 18 with `signatureCases` and `gateCases` | a wheel of a few hundred bytes, objects of a few hundred bytes and one field of 256 KiB | about 0.1 |
| Unit | `pypi`: a remote's provenance, `TestR_PYPI_029_*` and `TestR_SIG_026_*PyPI*` ([remote_provenance_test.go](../../internal/formats/pypi/remote_provenance_test.go)): the URL map's rows, Quader's address on the page, the client's read, the bound, the background fetch and its queueing | pages of a few hundred bytes, provenances of a few dozen bytes and one of 256 KiB | under 0.01 |
| Integration | [test/integration/pypiremote](../../test/integration/pypiremote/provenance_test.go): `TestR_PYPI_029_ARemoteFetchesAFilesProvenanceAndTheWorkerChecksIt`, the page's address, the job's fetch and the worker's `valid` under the shipped public root, the client's read from the store, `publisher_mismatch` of another publisher statement, none asked for an entry without; under a signature gate the first download waits for the fetch and the check and is served (0.3 s), also after a client read its provenance first (about 1 s) | sampleproject 4.0.0's wheel and provenance as pypi.org served them (14 KB, committed under [pep740/](../../internal/signatures/scheme/sigstore/testdata/pep740/)), an sdist of 300 bytes; one installation | 3.7 (1.2 of requests) |
| Integration | [test/integration/pypilocal](../../test/integration/pypilocal/attestations_test.go): `TestR_PYPI_026_AnUploadsAttestationsAreCheckedBeforeTheFileIsStored`, three refusals and an attested upload against an installation anchor and a CI token of the OIDC double, the provenance served and named by the page, its delete `409`, its cascade, the worker's `valid` | [testdata/](../../internal/formats/pypi/testdata/): a wheel of 564 bytes, a trusted root of 1.9 KB, three attestations of about 6.2 KB (21 KB in all), made once with `go run ./internal/tools/sigstorefixtures`; one installation | 4.9 |
| Unit | [test/pypistub](../../test/pypistub/stub_test.go): `TestStubOfTheE2ESet`, the stub as the e2e set runs it (its configured hosts, URLs without `:443`, the control API behind its token, uncounted, the corpus's wheels with their `RECORD` hashes) | the corpus's two wheels of 1.2 KB | under 0.1 |
| e2e | set `pypi` ([pypi_test.go](../../test/e2e/pypi_test.go), [e2e.md](e2e.md#the-pypi-tests)): `TestR_PYPI_019_PyPIClients`, `TestR_PYPI_019_FourClients` (Twine, Poetry, uv and pip, one case each) against a local, a remote of the stub in the cluster and a virtual repository | the stub's two wheels, six files of 311 bytes to 1.2 KB | 23.8 to 26.3; the step 79 |

Agreement with the packaging project was measured once (formats/pypi.md Q-PYPI-23); it is no test. The leg `e2e (pypi)` runs on a change
of the format's own files ([e2e-legs.sh](../../.github/scripts/e2e-legs.sh)) and as `format-pypi` in the nightly; a change of shared code
runs the reference client's leg.
