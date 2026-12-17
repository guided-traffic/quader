# Conda · channels in the local, remote and virtual class

> **State (2026-12-17):** specified, nothing built, no package in work. Specified in this change:
> [formats/conda.md](../../spec/formats/conda.md) (R-CONDA-001 to R-CONDA-025, Q-CONDA-1 to Q-CONDA-22, H-4040 to H-4050) and on the
> owning pages the presets' rows of R-REPO-062 ([repositories-and-proxy.md](../../spec/repositories-and-proxy.md)), R-SIG-002's row
> ([signatures.md](../../spec/signatures.md)), the formats without an OSV ecosystem ([vulnerability-scanning.md](../../spec/vulnerability-scanning.md))
> and the page's rows in [spec/README.md](../../spec/README.md). Thirteen packages, three of them small changes of the platform. One
> question for the owner is open: Anaconda's own channels. A package that lands is deleted here in the same commit.

Written by the development agent on 2026-12-17 against `main` at `9c2924ad3`. Marks: **[V]** read in this repository's code or a test's
record; **[V-doc]** read in conda 26.11.0's source, mamba 2.10.0's libmamba, conda-libmamba-solver 26.12.0, rattler's `main` of
2026-12-17, pixi 0.87.0's documentation, conda-anaconda-tos 0.3.0, conda-auth 0.2.2, rattler_upload 0.18.0 or a CEP; **[V-run]** seen
with conda 26.9.4 and mamba 2.9.0 of `condaforge/miniforge3:26.9.4-2` and pixi 0.87.0 of its release container image, run offline
on 2026-12-17 against a logging server with a channel of one package; **[V-live]** one request to the host named, on 2026-12-17; **[I]**
computed or inferred. Builder-days and the seconds of tests to come are estimates [I].

## Conda in one flow

A `conda create` through a virtual repository over a local and a remote of conda-forge, and a publish through the same URL:

```mermaid
flowchart TB
  C["~/.condarc: channels [ …/api/conda/acme/conda-all ]<br/>channel_alias …/api/conda/upstream, .netrc"] --> SI["GET &lt;subdir&gt;/repodata_shards.msgpack.zst<br/>noarch and linux-64, on the virtual"]
  SI --> SEL{"each name: the first member<br/>that has it, after claims (CONDA-10)"}
  SEL --> LI["the local's names and shard hashes,<br/>shards written at the commit (CONDA-6)"]
  SEL --> RI["the remote's stored shard index, fresh 1,200 s,<br/>bases rewritten to '' (CONDA-7)"]
  LI & RI --> SH["GET &lt;subdir&gt;/&lt;hex&gt;.msgpack.zst<br/>from the member the name comes from"]
  SH --> F["GET &lt;subdir&gt;/&lt;file&gt;.conda"]
  F --> CK{"remote: the record's sha256 and size<br/>from the name's shard (CONDA-7)"}
  CK --> OK["stored once, scanned (CONDA-3), served"]
  OLD["conda before 26.5.0: GET &lt;subdir&gt;/repodata.json(.zst)"] --> B["the virtual's built classic index:<br/>a coalesced job (CONDA-9)"]
  P["curl -T acme-hello-1.0.0-0.conda"] --> UP["PUT …/conda-all/noarch/acme-hello-1.0.0-0.conda"]
  UP --> DT["the deploy target: info/index.json read and checked,<br/>a file once, the name's shard in the same transaction (CONDA-6)"]
```

## The platform, today and what Conda needs

| Topic | Today [V] | What Conda needs | The smallest change | Specified (package) |
|---|---|---|---|---|
| A large remote document | `RemoteDocument` reads a stored document only as `Bytes`, bounded by `MaxDocumentBytes` and `proxy.max_metadata_bytes` (256 MiB) ([remote.go](../../../internal/formats/remote.go)); `bytesOf` reads the blob whole ([metadata.go](../../../internal/proxy/metadata.go)); `Cached` serves artifacts only ([artifact.go](../../../internal/proxy/artifact.go)) | conda-forge's linux-64 `repodata.json.zst` (62 MB) stored, and `repodata.json` (484 MB) served by decompressing it while it is sent [V-live] | `RemoteDocument.Open(ctx) (io.ReadCloser, error)` beside `Bytes`, the stored blob's reader | R-CONDA-013, Q-CONDA-9 (CONDA-1) |
| A key a format cannot use | every format's keys pass R-REPO-002's one rule and the reserved keys ([key.go](../../../internal/repository/key.go)); no field of `catalog.Facts` refuses a key ([catalog.go](../../../internal/formats/catalog/catalog.go)) | a Conda repository keyed `noarch` or `linux-64` is read by conda as a subdir of the project [V-run] | `catalog.Facts.RefusedKeys`, checked where a repository is created or renamed; registration refuses an entry that is no key | R-CONDA-001, Q-CONDA-18 (CONDA-2) |
| A `.conda` to the malware scanner | the scanner opens `ar`, zstd, gzip, xz, bzip2 and tar, and hands a zip to ClamAV whole ([unpack.go](../../../internal/malware/unpack/unpack.go), [malware-scanning.md](../../spec/malware-scanning.md) R-MAL-007); ClamAV 1.5.5 reads no zstd | a `.conda`'s `pkg-*.tar.zst` inside a zip scanned | a zip that holds a member with zstd's magic: each such member's stream is a part, the zip handed whole as before | R-CONDA-023, Q-CONDA-22 (CONDA-3) |
| msgpack | `vmihailenco/msgpack` v4.0.4 and v5.4.1, both indirect, two versions of one library ([go.mod](../../../go.mod)); `internal/formats/untrusted` bounds JSON, tar, zip, zstd and xz ([untrusted/](../../../internal/formats/untrusted/)) | shard indexes and shards read from an upstream within R-ARCH-028's bounds, and written byte-identical on every replica | a bounded msgpack reader and a deterministic writer in `untrusted`; no direct dependency on either library | R-CONDA-006 (CONDA-5) |
| zstd and bzip2 | `klauspost/compress` v1.20.2 and `untrusted/zstd.go`; the standard library's `compress/bzip2` in the scanner ([go.mod](../../../go.mod), [unpack.go](../../../internal/malware/unpack/unpack.go)) | a `.conda`'s info member, a `.tar.bz2`, `.zst` indexes | none | R-CONDA-004 (CONDA-4) |
| An index rendered from rows | Helm's revision row and rendering under it in the rendition cache, a document above an eighth of `cache.rendition_bytes` not kept ([helm/store.go](../../../internal/formats/helm/store.go), [host.go](../../../internal/formats/host.go) `RenditionCache`); `OnCommit` in the commit's transaction ([helm/hooks.go](../../../internal/formats/helm/hooks.go)); Q-ARCH-12 option d | a local's shard index and classic index per request; a name's shard written at the commit | none: the format's own tables `conda_records`, `conda_shards`, `conda_index_revisions` | R-CONDA-010, Q-CONDA-7 (CONDA-6) |
| An index built by a job | Debian's `deb-index`: queue `index`, coalesced per repository, the old index served until the new one commits, the publication port ([wire_deb_index.go](../../../internal/app/wire_deb_index.go), [debian.md](../../spec/formats/debian.md) R-DEB-010 to R-DEB-014, Q-STOR-182) | a virtual's classic index over a remote of conda-forge's size, and a filtered remote's | none: a job kind `conda-index` of the same shape; the shared regeneration of indexes the RPM plan designs, where it lands first | R-CONDA-018, Q-CONDA-15 (CONDA-9) |
| An upstream document rewritten | `RemoteAdapter.Rewrite(doc []byte)` ([remote.go](../../../internal/formats/remote.go)) | the shard index's `base_url` and `shards_base_url` set to `""` | none | R-CONDA-012, Q-CONDA-8 (CONDA-7) |
| A fill held to an announced digest | `Artifact(…, expected Digests, …)`, `VerifyAnnouncedDigests`, the integrity event ([remote.go](../../../internal/formats/remote.go), R-REPO-041) | a file held to its record's `sha256` and size | none | R-CONDA-014, Q-CONDA-10 (CONDA-7) |
| The reindex of a virtual | `400 not_applicable` for a virtual other than Debian's ([repositories-and-proxy.md](../../spec/repositories-and-proxy.md) R-REPO-016) | a virtual Conda repository's builds started by hand | the exception names Conda too | R-CONDA-018 (CONDA-9) |
| The runtime Python | `runtimeeol.ProductPython` ([runtimeeol.go](../../../internal/vuln/runtimeeol/runtimeeol.go)); PyPI's row in [runtimes_test.go](../../../internal/formats/all/runtimes_test.go) | a file's `python` dependency judged | none | R-CONDA-023 (CONDA-11) |
| The e2e leg's paths | `format_paths` of [e2e-legs.sh](../../../.github/scripts/e2e-legs.sh); the word `conda` matches no tracked file below `internal/` and `cmd/` (one tracked file in the repository, the catalogue page) | a list that matches Conda's files alone | none: the word rule and the format's directories, as PyPI's | R-CONDA-025 (CONDA-13) |

**Where FULL.md, the catalog and the spec differ from the code** (FULL.md is the orchestrator's to correct; the spec is corrected in this
change):

| FULL.md or the catalog said | Read on 2026-12-17 | Verdict |
|---|---|---|
| FULL.md D: Conda ⚪ in all four columns | the spec page exists now | the spec column 🟡 or 🟢 by FULL.md's rule, the others ⚪ |
| PKG-CONDA-002: sub-channels below a repository (`main/linux-64/…`) | conda reads a trailing subdir and `/t/` of a URL itself [V-doc, V-run]; labels are paths below a channel (CEP-26) | one repository one channel; labels deferred (Q-CONDA-1) |
| PKG-CONDA-003: credentials in the channel URL; the token in the path unspecified | conda, mamba and pixi all send `.netrc`'s Basic on every request [V-run]; pixi and mamba store Bearer tokens [V-doc] | `.netrc` and pixi's store; `/t/<token>/` no route (Q-CONDA-16) |
| PKG-CONDA-004: deploy by upload to `<subdir>/<file>` through `/files/`; `.conda` indexing unspecified | conda has no upload command; `rattler-build upload` and `pixi upload` have a plain `PUT` target among others [V-doc] | `PUT` on the channel's own path and `/files/`; `info/index.json` read from both file types (Q-CONDA-4, Q-CONDA-5) |
| PKG-CONDA-005, 006, 007: the index computed asynchronously after about 30 s by a worker pool of 5, recalculated by an endpoint | Q-ARCH-12 option d: per request unless the page shows a job is needed [V] | a local's indexes per request, nothing to recalculate; a job only for the classic index of a virtual and of a filtered remote, in the shared queue `index` (Q-CONDA-7, Q-CONDA-15) |
| PKG-CONDA-008: `repodata.json` and `current_repodata.json` always served | conda-libmamba-solver ignores `current_repodata.json`, conda falls back after its `404` [V-doc] | `repodata.json` and `.zst`; no `current_repodata.json` (Q-CONDA-3) |
| PKG-CONDA-009: shards behind an instance setting, off by default | conda since 26.5.0, mamba 2.9.0 and pixi 0.87.0 read shards by default [V-doc, V-run] | shards always, in every class (Q-CONDA-2) |
| PKG-CONDA-011: a remote's metadata period 7,200 s | conda-forge sends `max-age=1200` [V-live] | 1,200 s (Q-CONDA-12) |
| PKG-CONDA-012: a virtual's merge rules unspecified | bioconda prescribes strict channel priority with conda-forge first [I] | a name whole from the first member that has it (Q-CONDA-14) |
| PKG-CONDA-013: `.condarc` with `channel_alias`, `channels`, `default_channels` | Miniforge's own `.condarc` sends conda-forge to two public hosts through mamba's `mirrored_channels` [V-run] | the setup also writes `mirrored_channels` and pixi's `[mirrors]` (Q-CONDA-17) |

## Packages

| ID | Content | Requirements | Files | Tests: tier, data, seconds [I] | Builder-days [I] | Depends on |
|---|---|---|---|---|---|---|
| CONDA-1 | Platform: a stored remote document read by stream, `RemoteDocument.Open`, beside `Bytes`; R-ARCH-008's contract text | R-CONDA-013 (the platform's part) | `internal/formats/remote.go`, `internal/proxy/metadata.go`, `internal/proxy/metadata_test.go`, `docs/spec/architecture.md` | unit (`proxy`): a stored document of 3 MB streamed, its digest checked, a lost blob `503`; about 0.5 s | 0.5 | — |
| CONDA-2 | Platform: `catalog.Facts.RefusedKeys`, checked at a repository's create and rename with the reason; registration refuses an entry that is no key; R-REPO-002's sentence | Q-CONDA-18 (the platform's part) | `internal/formats/catalog/catalog.go`, `internal/repository/key.go`, `internal/repository/validate_test.go`, `docs/spec/repositories-and-proxy.md` | unit (`catalog`, `repository`): a refused key, a valid one, a bad entry; about 0.2 s | 0.5 | — |
| CONDA-3 | Platform: the scanner opens a zip that holds a zstd member and hands each such member's stream as a part, the zip whole as before; R-MAL-007's row | R-CONDA-023 (malware), Q-CONDA-22 | `internal/malware/unpack/unpack.go`, `internal/malware/unpack/unpack_test.go`, `docs/spec/malware-scanning.md` | unit (`unpack`): a `.conda` of 2 KB with the EICAR string in its `pkg-*.tar.zst`, a jar left whole, a zip bomb's bound; about 0.5 s | 1 | — |
| CONDA-4 | The leaves: names, versions and builds of CEP-26, conda's `VersionOrder`, file names, subdirs; the readers of `.conda` and `.tar.bz2` over `untrusted` with the bounds; the record | R-CONDA-003, R-CONDA-004, R-CONDA-005 (the model) | `internal/formatdata/conda/{names,version,filename,package,record}.go` and their tests | unit: strings, a version table read from conda's tests, files of a few hundred bytes built in the test; about 2 s | 2.5 | — |
| CONDA-5 | The codecs: a bounded msgpack reader and a deterministic writer in `untrusted`; the shard index and shard read and written; the classic index's streaming writer and streaming reader; the merge of members by name over streams | R-CONDA-006, R-CONDA-007 (the codecs), R-CONDA-018 (the merge) | `internal/formats/untrusted/msgpack.go` and test, `internal/formatdata/conda/{shards,repodata,merge}.go` and tests | unit: a shard of conda-forge's `rich` (4,316 bytes [V-live]) read, same bytes twice, the merge over three members of a few records, depth and size bounds; about 2 s | 2.5 | CONDA-4 |
| CONDA-6 | The format with the class local: descriptor, routes, the `PUT` and `/files/` (`RawDeployer`, `ScreenPublisher`), `OnCommit` with the record, the name's shard and the revision, the indexes per request, the caller's filter, the old shards' cleanup, the delete and restore, the Bastion facts, the store and its migration; R-ARCH-003's tree, R-ARCH-005's, R-API-079's and R-MAL-016's rows; `docs/developer/conda.md` | R-CONDA-001, R-CONDA-002, R-CONDA-006 to R-CONDA-011, R-CONDA-020, R-CONDA-024 (the Bastion) | `internal/formats/conda/{format,routes,upload,hooks,store,handlers_local,index,filter,delete,errors,bastion}.go`, `internal/formatdata/conda/store.go`, `internal/meta/postgres/migrations/<n>_conda.sql`, `internal/meta/postgres/queries/conda.sql`, `internal/formats/all/all.go`, `internal/app/wire_formats.go`, `test/integration/condalocal/`, `docs/spec/architecture.md`, `docs/spec/api-and-ui.md`, `docs/spec/malware-scanning.md`, `docs/developer/conda.md` | kit (checks 12, 18, 19, 21, 25); integration `condalocal` (routes, publish, once, the index at once, the old shard, the caller's filter, delete, Bearer and Basic), files of 300 to 900 bytes; about 6 s | 4 | CONDA-2, CONDA-5 |
| CONDA-7 | The remote's read path: the shard index with its bases, shards by hash and their check, the classic index fetched as `.zst` and served in both forms, `terms.json`, periods and absence, a file held to its record, an unlisted file marked; the descriptor fields of the classes remote and virtual; the counting stub | R-CONDA-012, R-CONDA-013, R-CONDA-014 | `internal/formats/conda/{remote,handlers_remote,remote_fill,format}.go`, `internal/formatdata/conda/remote.go`, `internal/app/wire_conda_remote.go`, `test/condastub/` on `test/stubkit`, `test/integration/condaremote/` | unit: the stub's channel, 0.3 s; integration `condaremote` (one fetch for two clients, a bad shard `502`, bases, `.zst` and plain, no `.zst`, revalidation, a bad file `502`, no shards upstream, an unlisted file), about 5 s | 3.5 | CONDA-6, CONDA-1 |
| CONDA-8 | The remote's rules and its catalogue: the filtered shard index and shards, the caller's filter, the presets and their repositories in the project `upstream`, the connection test's request and hint, the catalogue, the shadowing check; R-REPO-065's `NoProbe` row and R-REPO-066's repositories | R-CONDA-015, R-CONDA-016 | `internal/formats/conda/{delivery,presets,hint,catalogue}.go`, `test/integration/condaremote/{delivery,catalogue}_test.go`, `docs/spec/repositories-and-proxy.md` | unit: the hint, the filter over a fake index, 0.3 s; kit checks 19, 22, 23; integration `condaremote` (a version rule, a name blocked, a caller of one name, the catalogue, the shadowing check), about 3 s | 2.5 | CONDA-7 |
| CONDA-9 | The built classic index: the job `conda-index` in the queue `index`, coalesced per repository and subdir, the old build served, the first request's wait, `conda.virtual_index_interval`, the reindex; R-REPO-016's exception | R-CONDA-018 | `internal/formats/conda/{build,handlers_built}.go`, `internal/app/wire_conda_index.go`, `internal/config/conda.go`, `test/integration/condavirtual/build_test.go`, `docs/spec/repositories-and-proxy.md` | integration `condavirtual` (one build for two requests, a member's change after the interval, the old build while a new one runs, a filtered remote's build), about 4 s | 3 | CONDA-8, CONDA-10 |
| CONDA-10 | The virtual: a name from the first member after claims, `noarch` counted, the shard index from the members' indexes, a shard and a file from the chosen member, the deploy target's publish | R-CONDA-017, R-CONDA-019 | `internal/formats/conda/{virtual,handlers_virtual}.go`, `test/integration/condavirtual/` | unit: the choice over fakes, 0.2 s; integration `condavirtual`, a local and the stub, about 3 s | 2 | CONDA-7 |
| CONDA-11 | The view data (`about.json`'s facts, files per version, depends and constrains), match-spec ranges and `DependencyRanges`, `VersionLiner`, the runtime `python` and its row, the setup snippets of conda, mamba, pixi and curl for three classes and the guide; R-VULN-056's list and R-SIG-044's row | R-CONDA-021, R-CONDA-023 (but malware), R-CONDA-024 (the signatures) | `internal/formats/conda/{view,dependencies,cleanup,runtimes,setup}.go`, `internal/formats/conda/guide/`, `internal/formatdata/conda/facts.go`, `internal/formats/all/runtimes_test.go`, `docs/spec/vulnerability-scanning.md`, `docs/spec/signatures.md` | unit (`conda`, `formatdata/conda`): the snippets, match-spec ranges, the runtime of three specs, the kit's lines; about 1 s | 2 | CONDA-6 |
| CONDA-12 | The screens: the creation flows with the presets and the refused keys, the version page's blocks (Package, Files, Depends, Constrains, Download; the hashes in the details), the unverified mark, the clients in the web's list, the renders and the manual's shot | R-CONDA-022 | `web/src/app/features/setup/clients.ts`, `web/src/app/shared/per-format.ts`, `web/src/app/features/repositories/` (creation), `web/src/app/views/packages/` (the conda blocks), `web/e2e/renders/`, `docs/manual/` | web unit under 1 s; renders `conda-*` and `setup-conda-*`, about 10 tests | 2 | CONDA-8, CONDA-11 |
| CONDA-13 | The e2e set `conda`: the client image (Miniforge pinned by digest, pixi's binary pinned by version and SHA-256), the stub in the cluster, the five cases, the leg's paths, `e2e-conda`, the nightly's `format-conda`, test-cost.md's column | R-CONDA-020, R-CONDA-025 | `test/e2e/conda_test.go`, `test/e2e/condaclients/{Dockerfile,build.sh}`, `deploy/dev/condastub.yaml`, `deploy/dev/conda-clients.yaml`, `deploy/dev/e2e.sh`, `tools/versions.env`, `.github/scripts/e2e-legs.sh`, `.github/scripts/client-images.sh`, `internal/tools/e2elegs/e2elegs_test.go`, `.github/workflows/release.yml`, `.github/workflows/performance.yml`, `web/e2e/renders/selection.ts`, `docs/developer/test-cost.md` | e2e, five cases, three files under 1 KB; the step about 90 s, the leg about 9 runner-minutes | 3 | CONDA-9, CONDA-10 |

Conda: 29 builder-days [I]. At most four builders, and no two at once in the same file:

| Builder | Packages, in days from the start |
|---|---|
| 1 | CONDA-4 (0 to 2.5), CONDA-5 (2.5 to 5), CONDA-6 (5 to 9), CONDA-11 (9 to 11) |
| 2 | CONDA-1 (0 to 0.5), CONDA-2 (0.5 to 1), CONDA-3 (1 to 2), CONDA-7 (9 to 12.5), CONDA-8 (12.5 to 15) |
| 3 | CONDA-10 (12.5 to 14.5), CONDA-9 (15 to 18) |
| 4 | CONDA-12 (15 to 17), CONDA-13 (18 to 21) |

The longest chain is CONDA-4 → CONDA-5 → CONDA-6 → CONDA-7 → CONDA-8 → CONDA-9 → CONDA-13, about 21 days. The three platform packages run
first, each in files of its own; CONDA-2 lands before CONDA-6 registers `RefusedKeys`, CONDA-1 before CONDA-7 serves the plain classic
index. The descriptor fields of the classes remote and virtual are CONDA-7's alone, so CONDA-8, CONDA-9 and CONDA-10 touch no `format.go`;
CONDA-11 runs beside CONDA-7 in files of its own. CONDA-8 and CONDA-10 add cases to `condaremote` and `condavirtual` in test files of their
own. The `conda` word of the leg's list starts with CONDA-6's first files, so CONDA-13 adds no pattern that matches no file.

**Shared files other format plans may touch too**: R-REPO-062's table and R-REPO-066's repositories (presets); R-SIG-002's and R-SIG-044's
tables; R-MAL-016's and R-MAL-007's tables (CONDA-3 changes the scanner's `unpack.go`, which every format's scan passes); R-REPO-016's
exception list and the job queue `index` (CONDA-9, beside Debian's job and whatever the RPM plan's shared regeneration of indexes makes of
it); `catalog.Facts` (CONDA-2) and `RemoteDocument` (CONDA-1); `internal/formats/untrusted/` (CONDA-5's msgpack); `e2e-legs.sh`,
`client-images.sh`, `tools/versions.env`, `release.yml`, `performance.yml`, `selection.ts` and test-cost.md §17 (CONDA-13);
`runtimes_test.go` and R-VULN-056's list (CONDA-11); spec/README.md's two tables and `coverage_test.go`'s counts (this change).

## The tests and what they cost in CI

Each behaviour once, at the cheapest tier (R-CONDA-025). Against [test-cost.md §17](../../developer/test-cost.md#17-what-a-format-costs-per-tier-2026-12-09)
(the means of five formats [V]); Conda's numbers are estimates [I] that the packages replace by measured ones in §17's Conda column.

| Tier | Conda [I] | Mean of §17 [V] | What every push gains [I] |
|---|---:|---:|---|
| Unit, package seconds | about 6 (the leaves and codecs 4, the format 1, the platform's three 1) | 88 | about 1 s of the unit job's wall time |
| Kit | 0.1 | 0.5 | under 1 s |
| Integration, package seconds | about 21: `condalocal` 6, `condaremote` 8, `condavirtual` 7 | 200 | about 21 s over the shards the areas go into |
| e2e leg, minutes | about 9: the step about 90 s, the image's pull and `make dev-up` the rest, as PyPI's leg with its client pod | 18 | 0 on a push that does not change Conda's own files; about 9 runner-minutes on one that does |
| Client image | Miniforge 205 MB compressed for amd64 [V-live] and pixi's binary of about 25 MB [I]; PyPI's image of four clients is 323 MB [V, test-cost.md] | — | 0 on other pushes |
| Renders, tests / runner-minutes | about 10 / 2 | 76 / 13 | at most the selection's pairs on a push that does not change the screens |
| Manual screenshots, bytes | about 90,000 (one pair) | 111,186 | — |
| Nightly set, minutes | about 9 (`format-conda`) | 18 | 0 |

- **What each e2e case shows that no cheaper tier does**: three independent readers of Quader's indexes. conda's Python reading of the
  shard index and shards, and with shards off of the virtual's built classic index; libmamba's `HEAD` probes through curl and its own
  shard reader; rattler's reading in pixi with its check of every shard's hash; and what conda prints of Quader's `401`. The classes, the
  choice of a name's member, the rules, the bounds and the hashes are the integration areas', with the requests as the clients send them
  [V-run].
- **No size.** Payloads are three packages of under 1 KB built at test time (`acme-hello` in the local depends on `stub-dep` of the stub,
  `stub-dep` has two versions); the 62 MB of conda-forge's index are a unit case of a declared size and a streamed 3 MB document, never
  data the tests move.
- **The image** writes its own empty `/opt/conda/.condarc`: Miniforge's sends `conda-forge` to two public hosts for mamba [V-run], which
  the offline leg cannot reach.

**With 25 formats.** Conda adds constants and nothing per other format: three integration areas of about 21 s, about 6 unit seconds, one
leg of about 9 runner-minutes that only Conda's own paths start, and about 9 minutes in a lane of the nightly. Under the structure §4.4
measured (every push starting every format's leg) a mean format cost about 28.5 runner-minutes per push and 25 formats 939 [V]; under the
owner's rule of 2026-11-20 a push of shared code runs npm's leg alone, so Conda adds 0 to such a push and about 9 to its own. CONDA-3's
scanner change runs in the unit job of every push, under a second.

## Screens

By the owner's "simple by default" (R-UI-067): **New Conda repository** offers local, remote and virtual. The remote's plain path is the
key, **Upstream URL** (`https://conda.anaconda.org/conda-forge/` in the field; **conda-forge** and **bioconda** as one-click choices),
**Authentication** at None and **Test connection**, whose hint tells a channel's web page and a URL with a subdir from a channel URL and
names Anaconda's terms for `repo.anaconda.com`. Periods, delivery rules, the build interval and notes stand in the details. The virtual's
plain path is the key, **Members** and **Deploy target**. A key that is a subdir is refused under the field. A version's page shows
**Package** (license, summary, links of `about.json`), **Files** (subdir, build, type, size, published), **Depends**, **Constrains** and
**Download** per file; `md5` and `sha256` stand in a file's details (R-UI-283). Rendered before landing in both schemes, wide and narrow,
with a version of three files in two subdirs, twelve dependencies and a long summary, an unverified remote file, the three creation flows
and the hint (hard rule 11).

## Questions for the owner

### Anaconda's own channels: a preset, a URL a person may enter, or refused?

conda's default channels are Anaconda's (`https://repo.anaconda.com/pkgs/main`, `…/r`, on Windows `…/msys2` [V-doc conda
`base/constants.py`]); Anaconda Distribution and Miniconda point there. Anaconda's terms of service (15 July 2025, read 2026-12-17) require
a paid "Business Plan" for a for-profit organisation of more than 200 employees or contractors, affiliates included (§1(b)); forbid to
"Frame or Mirror the Platform or any Offering, either directly or via a proxy, unless authorized by Anaconda" (§3(d)(iv)); count CI jobs
and each unidentified download as users (§5). anaconda.org's terms exclude community and third-party channels such as conda-forge and
bioconda from these restrictions and payments (§2.2, §2.3). `repo.anaconda.com` serves a `terms.json` that conda's terms plugin reads
[V-live, V-doc]. The spec is written with (a) (Q-CONDA-13).

| Option | For | Against |
|---|---|---|
| (a) No preset; the URL accepted; the connection test's hint names §1(b) and §3(d)(iv); `terms.json` passed through (recommended) | Quader leads no one into a licence they may not hold; a team with Anaconda's authorization types the URL; conda's terms plugin still sees the terms | Such a team has no one-click choice; Anaconda's acceptance header does not reach Anaconda through Quader (H-4048) |
| (b) Anaconda's `main` as a preset beside conda-forge and bioconda, with a note | One click for licensed teams; the channel most conda users know | One click does what §3(d)(iv) forbids without Anaconda's authorization, for every team that does not read the note |
| (c) `repo.anaconda.com` refused as an upstream | No accidental proxy of Anaconda's channels | A team with Anaconda's authorization to mirror cannot use Quader for it |

**Recommendation: (a).** conda-forge holds the packages most teams install from `main`, under no such terms, and is the preset by default;
a proxy of Anaconda's channels is a contract question each organisation answers for itself, and a URL it types is that answer, while a
preset would be Quader's. (b) becomes right only if Quader's users are organisations that already hold Anaconda's authorization to mirror.
