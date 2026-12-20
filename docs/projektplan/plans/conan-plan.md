# Conan · C and C++ packages in the local, remote and virtual class

> **State (2026-12-20):** specified; CONAN-1 and CONAN-2 built (branch `conan-2`), to land with chain 55; CONAN-3 built, to land with CONAN-4 as chain 56; the third format of the owner's order of 2026-12-19, at low
> priority after every other task. Specified in this change: [formats/conan.md](../../spec/formats/conan.md) (R-CONAN-001 to R-CONAN-030,
> Q-CONAN-1 to Q-CONAN-38, H-4340 to H-4353) and on the owning pages the preset's row of R-REPO-062
> ([repositories-and-proxy.md](../../spec/repositories-and-proxy.md)), R-SIG-002's row ([signatures.md](../../spec/signatures.md)) and Conan
> in R-VULN-003's sentence of ecosystems OSV lacks ([vulnerability-scanning.md](../../spec/vulnerability-scanning.md)). Eleven packages;
> none changes the platform's contract. No question for the owner is open. A package that lands is deleted here in the same commit.

Written by the development agent on 2026-12-19 against `main` at `f5ad9cc8e`. Marks: **[V]** read in this repository's code or a test's
record; **[V-doc]** read in the source of Conan 2.35.0 (the tag `2.35.0` of conan-io/conan, commit `008987c1a5e4`) and of its reference
server conan_server 2.35.0; **[V-live]** one request to ConanCenter's remote, OSV or endoflife.date, or one read of the page named, on
2026-12-19; **[V-run]** Conan 2.35.0 under Python 3.14.11 in `python:3.14-slim` run on 2026-12-19 against the reference server behind a
logging proxy and against a stand-in that answered as the spec says; **[I]** computed or inferred. Builder-days and the seconds of tests to
come are estimates [I].

## Conan in one flow

A `conan install` from a lockfile through a virtual repository over a local and a remote of ConanCenter, and an upload through the same
repository:

```mermaid
flowchart TB
  S["conan remote add quader …/api/conan/acme/conan-all --index 0<br/>conan remote disable conancenter<br/>CONAN_LOGIN_USERNAME_QUADER / CONAN_PASSWORD_QUADER in CI"] --> P["GET v1/ping → X-Conan-Server-Capabilities: revisions (CONAN-3)"]
  P --> A{"401?"}
  A -- "yes" --> AU["GET v2/users/authenticate (Basic, the token as password)<br/>→ the same token, kept in .conan.db, sent as Bearer (CONAN-3)"]
  A -- "no" --> R
  AU --> R["GET v2/conans/zlib/1.3.1/_/_/revisions (a lockfile's pin)<br/>or …/latest (no lockfile)"]
  R --> CL{"a claim of the name<br/>in the local member?"}
  CL -- "yes" --> LL["the local's rows (CONAN-4)"]
  CL -- "no" --> MG["latest: first member that holds it<br/>revisions: union, each from its first member (CONAN-8)"]
  MG --> LL & RL["the remote's stored answers of ConanCenter,<br/>rendered anew, held revisions kept (CONAN-6)"]
  LL & RL --> F["…/revisions/&lt;rrev&gt;/files → conanmanifest.txt, conanfile.py<br/>…/packages/&lt;pkgid&gt;/latest → conaninfo.txt, conan_package.tgz"]
  F --> FL{"remote: stored?"}
  FL -- "no" --> UP["center2.conan.io; the revision checked:<br/>manifest ↔ rrev, conanfile.py ↔ manifest, members ↔ manifest (CONAN-2, CONAN-6)"]
  FL -- "yes" --> OK["the stored files"]
  UP --> OK
  U["conan upload acme-hello/1.0.0 -r quader -c"] --> UR["GET …/revisions → 404, check_credentials"]
  UR --> PUT["PUT conan_sources.tgz, conanfile.py, then conanmanifest.txt<br/>to the deploy target (CONAN-3, CONAN-8)"]
  PUT --> DONE["at the manifest: the revision checked, its rows written, listed"]
```

## The platform, today and what Conan needs

| Topic | Today [V] | What Conan needs | The smallest change | Specified (package) |
|---|---|---|---|---|
| The login | `Route.Identity` and `Host.Logins().Legacy` hand back a PAT or SAT sent as a password, npm's legacy login (R-AUTH-035; [route.go](../../../internal/formats/route.go), [logins.go](../../../internal/formats/logins.go)); the authentication stage refuses a Basic password that is no token before a route runs | `GET v2/users/authenticate` with Basic, the token as plain text [V-doc, V-run] | none | R-CONAN-008 (CONAN-3) |
| `check_credentials` | npm's `whoami` is a Volatile read route that answers by who asks ([routes.go](../../../internal/formats/npm/routes.go)) | the caller's name, `401` anonymously [V-doc] | none | R-CONAN-008 (CONAN-3) |
| Rows and rendering | formats keep side tables in `internal/formatdata`, render from rows (R-ARCH-012), a migration per format | revisions, binaries and package revisions with times and files | a migration `<n>_conan.sql`, the next free number when CONAN-3 lands (00318 on `f5ad9cc8e`) | R-CONAN-005 (CONAN-3) |
| Archives | the untrusted tar reader reads gzip, Zstandard, bzip2 and plain tars with contained links ([tar.go](../../../internal/formats/untrusted/tar.go), [tar_codec.go](../../../internal/formats/untrusted/tar_codec.go)); an xz reader exists beside it ([xz.go](../../../internal/formats/untrusted/xz.go)) | `.tgz`, `.txz` and `.tzst` [V-doc] | an `XzCompressed()` option of the tar reader, as `ZstdCompressed()` | R-CONAN-012, Q-CONAN-12 (CONAN-2) |
| Conan's versions and ranges | readers of npm, PEP 440, Ansible, Cargo and Composer versions | Conan's `Version` and `VersionRange` [V-doc] | a leaf `formats/conan/version` in [layers.go](../../../internal/archtest/layers.go) | R-CONAN-004 (CONAN-1) |
| A remote's JSON answers | `PrepareFill`, `OnFill`, `Rewrite` of [remote.go](../../../internal/formats/remote.go): stored documents rendered per answer, held versions listed from rows (Q-REPO-494) | every JSON answer of R-CONAN-006 [V-live] | none | R-CONAN-017 (CONAN-6) |
| The check of a remote's file | `AcceptResponse` may wrap the body to check bytes as they pass (OCI's tag digest); `BeforeArtifact` announces digests; `ChecksumRequireUnsupported` for formats without them ([catalog.go](../../../internal/formats/catalog/catalog.go)) | the revision chain of R-CONAN-012 and `X-Checksum-Sha256` of the answer [V-live] | none: the format declares `ChecksumRequireUnsupported` | R-CONAN-018 (CONAN-6) |
| A search passed through | `UpstreamQuery` of a Volatile route ([remote.go](../../../internal/formats/remote.go)) | `v2/conans/search?q=` [V-doc] | none | R-CONAN-019 (CONAN-6) |
| The virtual | `VirtualAdapter` with `FirstMatch` and `Merge`, `MemberDocument` with tier, position, restricted and cached versions, `ArtifactPrefix` ([virtual.go](../../../internal/formats/virtual.go)) | `latest` first-match, `revisions` and binaries merged [V-doc] | none | R-CONAN-021 (CONAN-8) |
| The connection test | stages and the format's `ProbeHinter` ([formats.go](../../../internal/formats/formats.go)) | `v1/ping` and three hints | none | R-CONAN-020 (CONAN-7) |
| Advisories | `vulnerabilityEcosystems()` lists twelve ecosystems ([vulnerabilities.go](../../../internal/config/vulnerabilities.go)) | none: OSV holds no Conan data [V-live] | none | R-CONAN-027 (CONAN-9) |
| Error bodies | the Bastion's shape `text` ([bastion.go](../../../internal/formats/catalog/bastion.go)) | a text body, which Conan prints [V-doc] | none | R-CONAN-010 (CONAN-3) |
| The e2e leg's paths | the word rule `^(internal\|cmd)/(.*[/_.])?<format>([/_.]\|$)` in `format_paths` of [e2e-legs.sh](../../../.github/scripts/e2e-legs.sh); `conan` matches no tracked file below `internal/` and `cmd/` | a list that matches Conan's files alone | none: the word rule | R-CONAN-030, Q-CONAN-1 (CONAN-11) |
| The client in CI | client images by set in [client-images.sh](../../../.github/scripts/client-images.sh); the PyPI set's Python image pinned by digest in [versions.env](../../../tools/versions.env) (`E2E_PYPICLIENTS_IMAGE`) | `conan` 2.35.0 from pip [V-run] | the set `conan`, the pin `E2E_CONANCLIENTS_CONAN_VERSION` | R-CONAN-030, Q-CONAN-37 (CONAN-11) |

`ContractVersion` stays 28 ([formats.go](../../../internal/formats/formats.go) [V]): every hook the format uses exists.

**Where FULL.md, the catalog and the spec differ from the code** (FULL.md is the orchestrator's to correct; the spec is corrected in this
change):

| FULL.md or the catalog said | Read on 2026-12-19 | Verdict |
|---|---|---|
| FULL.md's row "Conan (C/C++)", four ⚪ | — | specified as one unit, all requirements P2 |
| Catalog PKG-CONAN-001 and 011: a remote reached only through a virtual repository | every format of Quader serves its remotes directly [V] | every class is a Conan remote (Q-CONAN-3) |
| Catalog PKG-CONAN-003: `conan remote login -p <token>` | the token would stand in the history and the process list | the prompt or the environment (Q-CONAN-35) |
| Catalog PKG-CONAN-004: Conan 1 as a legacy client | Conan 2 refuses remotes without revisions; its default remote is `center2.conan.io` [V-doc] | deferred (Q-CONAN-2) |
| Catalog PKG-CONAN-005: a setting "force authentication" | Quader challenges what an anonymous caller may not read (R-AUTH-002); Conan has `--force-auth` [V-doc] | no setting (Q-CONAN-6) |
| Catalog PKG-CONAN-006: whether `checksum_deploy` is announced is open | its dedup needs a SHA-1 index Quader does not keep | not announced (Q-CONAN-4) |
| Catalog PKG-CONAN-008: a marker file of the upload time per revision | the time as a row (R-ARCH-012) | rows (Q-CONAN-9) |
| Catalog PKG-CONAN-009: migration of revisionless packages | Quader never stored any | deferred (Q-CONAN-2) |
| Catalog PKG-CONAN-010: a recalculation | the answers are rendered from rows written with the items | none: R-REPO-016 answers `405` (Q-CONAN-17) |
| Catalog PKG-CONAN-011: the upstream URL's default open | Conan's own default remote [V-doc]; ConanCenter answers as a remote [V-live] | the preset `conancenter` (Q-CONAN-23) |
| Catalog PKG-CONAN-012: "latest" over several members open | the client's first remote wins without `--update` [V-doc] | first member; revisions and binaries merged (Q-CONAN-26, Q-CONAN-27) |
| Catalog PKG-CONAN-014: a companion client | `conan remote add` is the one command it would run | not offered (Q-CONAN-35) |

## Packages

| ID | Content | Requirements | Files | Tests: tier, data, seconds [I] | Builder-days [I] | Depends on |
|---|---|---|---|---|---|---|
| CONAN-1 | The leaves of references and versions: the reference rule and its two forms, the search's pattern rule (prefixes, fnmatch, case), Conan's `Version` (order, pre-release, build) and `VersionRange` (every operator, `\|\|`, `include_prerelease`) | R-CONAN-003, R-CONAN-004 | `internal/formats/conan/{refs,version}/`, `internal/archtest/layers.go` | unit: Conan's `test_version_comparison.py`, `test_version_parse.py` and `test_version_range.py` ported as tables, the reference examples; about 1 s | 2.5 | — |
| CONAN-2 | The leaves of a revision: the manifest (parse within bounds, the summary hash), `conaninfo.txt` (sections, the package ID), the archive check (members against the manifest, links, the three compressions; the `XzCompressed()` option of the untrusted tar reader), the recipe reader (Python's tokens, literals, single-literal calls, bounds) | R-CONAN-012 (the reads), R-CONAN-027 (the recipe reader) | `internal/formats/conan/{manifest,conaninfo,archive,recipe}/`, `internal/formats/untrusted/tar_codec.go`, `internal/formats/untrusted/tar_codec_test.go`, `internal/archtest/layers.go` | unit: ConanCenter's `zlib` manifest (189 bytes) and `conanfile.py` (4,160 bytes, MIT) as fixtures, tars of a few hundred bytes in three compressions, a ratio bomb of declared size; about 2 s | 3 | — |
| CONAN-3 | The format with the class local, its write path: descriptor and every catalog fact known before a remote exists, every route declared (the reads answering `404` until CONAN-4, the deletes `405` until CONAN-5), the ping, `authenticate` and `check_credentials`, the store and its migration, the pending files and the completion with R-CONAN-012's checks, the first upload's shadowing check and auto claim, errors in `text`, the Bastion facts; R-ARCH-003's tree, R-ARCH-005's, R-API-079's and R-AUTH-033's rows, the format in `api/openapi.yaml`'s enums; `docs/developer/conan.md` | R-CONAN-001, R-CONAN-002, R-CONAN-005, R-CONAN-007 to R-CONAN-012, R-CONAN-016 | `internal/formats/conan/{format,routes,login,upload,complete,store,paths,errors,bastion}.go`, `internal/formatdata/conan/store.go`, `internal/meta/postgres/migrations/<n>_conan.sql`, `internal/meta/postgres/queries/conan.sql`, `internal/formats/all/all.go`, `internal/app/wire_formats.go`, `api/openapi.yaml`, `test/integration/conanlocal/`, `docs/spec/architecture.md`, `docs/spec/api-and-ui.md`, `docs/spec/identity-and-authentication.md`, `docs/developer/conan.md` | kit `TestR_CONAN_001_Conformance`; integration `conanlocal` (the ping, the login, uploads in Conan's order and each refusal, the challenge), recipes and binaries under 1 KB, about 3 s | 3 | CONAN-1, CONAN-2 |
| CONAN-4 | The local's reads: the JSON answers from rows (latest, revisions, files, the recipe search with its bound, the binary searches), downloads, `ETag` and `304`, a revision once and its `metadata/` files, unfinished revisions, the list filter `filter.go` | R-CONAN-006, R-CONAN-013, R-CONAN-014, R-CONAN-024 (local) | `internal/formats/conan/{answers,search,download,metadata,pending,filter}.go`, `test/integration/conanlocal/reads_test.go` | unit: every body, the 10,001st match, 0.3 s; integration `conanlocal` (bodies, `304`, `404`, the same bytes again, metadata with `overwrite`, an unfinished upload), about 2 s | 2.5 | CONAN-3 |
| CONAN-5 | Removing (the three deletes, the cascade, the last revision), the trash can's restore, copy and move, no signatures and the receipt attestation, the signing plugin's mark; R-MAL-016's, R-SIG-044's, R-SIG-063's and R-STOR-071's rows | R-CONAN-015, R-CONAN-029 | `internal/formats/conan/{delete,copy,signatures}.go`, `test/integration/conanlocal/delete_test.go`, `docs/spec/malware-scanning.md`, `docs/spec/signatures.md`, `docs/spec/storage.md` | kit: signatures; integration `conanlocal` (three deletes, a restore, a copy, the plugin's files marked), about 1 s | 1.5 | CONAN-4 |
| CONAN-6 | The remote: the classes remote and virtual and every descriptor field they need (the preset, the probe path, `ChecksumRequireUnsupported`), the upstream's answers as documents with their periods and absences, rendered anew, held revisions, files stored once and checked against their revision and `X-Checksum-Sha256`, `metadata/` files as documents, the recipe search passed through and cached; the counting stub; the restore's purger | R-CONAN-017 to R-CONAN-019 | `internal/formats/conan/{remote,documents,fill,query,format}.go`, `internal/formatdata/conan/remote.go`, `internal/app/wire_conan_remote.go`, `internal/backup/fixup/conan.go`, `test/conanstub/` on `test/stubkit`, `test/integration/conanremote/` | unit: the rendering of ConanCenter's shapes, 0.3 s; integration `conanremote` (one request per period, `404` remembered, a mismatch, `401` upstream, held, the search and its fallback), recipes of one file, about 3 s | 3 | CONAN-4 |
| CONAN-7 | The preset's repository in the project `upstream`, the connection test's probe and hint, the probe, the catalogue's `Lookup`, `Search` and `VersionProbe`, the shadowing check over the search, the mirror's `names`; R-REPO-065's, R-REPO-066's and R-OPS-049's rows | R-CONAN-020 | `internal/formats/conan/{catalogue,hint,mirror}.go`, `test/integration/conanremote/catalogue_test.go`, `docs/spec/repositories-and-proxy.md`, `docs/spec/operations-and-observability.md` | unit: the hint, 0.2 s; kit: probe and catalogue; integration `conanremote` (a mirror pass, the shadowing check), about 1 s | 1.5 | CONAN-6 |
| CONAN-8 | The virtual: `latest` first-match after claims, `revisions` and binaries merged, files from the member that holds them, the merged search, uploads and deletes to the deploy target, the restricted caller, the merged answers dropped on a member's upload | R-CONAN-021, R-CONAN-022, R-CONAN-024 (virtual) | `internal/formats/conan/virtual.go`, `test/integration/conanvirtual/` | unit: the merges over fakes, 0.2 s; integration `conanvirtual`, the stub and a local, about 4 s | 2.5 | CONAN-5, CONAN-6 |
| CONAN-9 | The view data (recipe facts, binaries by configuration, dependencies by kind, deprecation from the recipe), `DependencyRanges`, `VersionLiner`, `Exposure()` and the list filter's exposure view, the declarations of no ecosystem and no runtime; R-VULN-038's list, R-EP-018's formats | R-CONAN-027, R-CONAN-028 | `internal/formats/conan/{view,dependencies,cleanup,exposure}.go`, `internal/formats/conan/filter.go` (extended), `internal/formatdata/conan/facts.go`, `internal/formats/all/runtimes_test.go`, `docs/spec/vulnerability-scanning.md`, `docs/spec/endpoints.md` | unit (`conan`, `formatdata/conan`): the facts of the fixture, the kit's ranges and lines, three ranges, about 1 s; integration `conanlocal` (an endpoint with a range), about 1 s | 2 | CONAN-4 |
| CONAN-10 | The screens and the setup: the snippets for three classes and a public repository, the guide with its CI lines, `guide-titles.ts`, the client in the web's list, the creation flows with the preset, the version page's blocks (revisions, binaries, dependencies, install), the renders and the manual's shot | R-CONAN-025, R-CONAN-026 | `internal/formats/conan/setup.go`, `internal/formats/conan/guide/`, `web/src/app/features/setup/clients.ts`, `web/src/app/features/guides/guide-titles.ts`, `web/src/app/shared/per-format.ts`, `web/src/app/features/repositories/` (creation), `web/src/app/views/packages/` (the package blocks), `docs/manual/` | unit (`conan`): every snippet, 0.2 s; web unit under 1 s; renders `conan-*` and `setup-conan-*`, about 10 tests | 3 | CONAN-7, CONAN-9 |
| CONAN-11 | The e2e set `conan`: the client image (`test/e2e/conanclients` from the PyPI set's Python pin, Conan and a constraints file), the stub in the cluster, the two cases, the leg's word in `FORMATS` and `format_paths`, `workflow_job_owner`, `pin_owner`, `e2e-conan`, the nightly's `format-conan`, the lanes' minutes, the screens' format list, test-cost.md's section | R-CONAN-023, R-CONAN-030 | `test/e2e/conan_test.go`, `test/e2e/conanclients/`, `deploy/dev/{conanstub,conan-clients}.yaml`, `deploy/dev/e2e.sh`, `.github/scripts/{e2e-legs,client-images}.sh`, `tools/versions.env`, `.github/workflows/release.yml`, `.github/workflows/performance.yml`, `internal/tools/ciworkflows/`, `web/e2e/renders/selection.ts`, `docs/developer/test-cost.md` | e2e, two cases, two header-only recipes; the step about 60 s, the leg about 8 runner-minutes | 2 | CONAN-8, CONAN-7 |

Conan: 26.5 builder-days [I]. At most four builders, and no two at once in the same file:

| Builder | Packages, in days from the start |
|---|---|
| 1 | CONAN-1 (0 to 2.5), CONAN-3 (3 to 6), CONAN-4 (6 to 8.5), CONAN-5 (8.5 to 10), CONAN-8 (11.5 to 14) |
| 2 | CONAN-2 (0 to 3), CONAN-6 (8.5 to 11.5), CONAN-7 (11.5 to 13) |
| 3 | CONAN-9 (8.5 to 10.5), CONAN-10 (13 to 16) |
| 4 | CONAN-11 (14 to 16) |

The longest chain is CONAN-2 → CONAN-3 → CONAN-4 → CONAN-6 → CONAN-8 → CONAN-11, about 16 days. CONAN-1 and CONAN-2 are leaves of their own
and run side by side. CONAN-3 declares every route and writes `format.go` with the local's facts; only CONAN-6 changes `format.go` again
(the classes remote and virtual, the preset, the probe path, `ChecksumRequireUnsupported`), and the remote's reads need no handler of their
own (the engine serves documents and downloads through the remote adapter). Every list passes `filter.go`, which CONAN-4 writes with the
name rules and CONAN-9 extends with the exposure view, so CONAN-6 and CONAN-8 call it and do not change it. CONAN-4, CONAN-6 and CONAN-9
start together and touch different files; CONAN-5 and CONAN-9 both add cases to `conanlocal` in test files of their own. The word `conan`
of the leg's list starts with CONAN-3's first shared file (`<n>_conan.sql`), so CONAN-11 adds no pattern that matches no file.

**Shared files to schedule** with the other formats in work (the Hugging Face datasets and pub plans of the same day touch the same):
the migration number (`<n>_conan.sql`, the next free one at landing); `internal/tools/coverage/coverage_test.go` (the counts this change
sets: 1,962 requirements, 366 P2; 1,022 catalog entries listed); R-REPO-062's table (this change) and R-REPO-066's repositories (CONAN-7);
`.github/scripts/{e2e-legs,client-images}.sh`, `tools/versions.env`, `release.yml`, `performance.yml` and `lanes_test.go`'s
`nightlyMinutes` (CONAN-11); `web/e2e/renders/selection.ts`'s `FORMATS`, `SCREEN_FORMATS` and budget (CONAN-10, CONAN-11);
`internal/formats/untrusted/tar_codec.go` (CONAN-2). `ContractVersion` is not raised.

## The tests and what they cost in CI

Each behaviour once, at the cheapest tier (R-CONAN-030). Against [test-cost.md §17](../../developer/test-cost.md#17-what-a-format-costs-per-tier-2026-12-09)
(the means of five formats [V]) and §56, Composer's leg of the same shape measured on 2026-12-19 [V]; Conan's numbers are estimates [I]
that the packages replace by measured ones in §17's table.

| Tier | Conan [I] | Mean of §17 [V] | What every push gains [I] |
|---|---:|---:|---|
| Unit, package seconds | about 5 (the leaves 3, the format and the platform 2) | 88 | about 1 s of the unit job's wall time |
| Kit | 0.1 | 0.5 | under 1 s |
| Integration, package seconds | about 14: `conanlocal` 6, `conanremote` 4, `conanvirtual` 4 | 200 | about 14 s over the shards the areas go into |
| e2e leg, minutes | about 8: the step about 60 s, the image's build and load and `make dev-up` the rest, as Composer's leg (§56: `make dev-up` 4 min 20 s, about 8 runner-minutes [I]) | 18 | 0 on a push that does not change Conan's own files; about 8 runner-minutes on one that does |
| Client image | the PyPI set's Python image with Conan 2.35.0 and its dependencies: about 180 MB unpacked [I: `python:3.14-slim` 146 MB on arm64 [V-run] and the client's packages] | — | 0 on other pushes: only Conan's leg loads it |
| Renders, tests / runner-minutes | about 10 / 2 | 76 / 13 | at most the selection's pairs on a push that does not change the screens |
| Manual screenshots, bytes | about 90,000 (one pair) | 111,186 | — |
| Nightly set, minutes | about 8 (`format-conan`) | 18 | 0 |

- **What each e2e case shows that no cheaper tier does**: the client's own reading of Quader: its login from the environment that trades
  the token for itself, the Bearer it sends after, the ping's capability, the lockfile it writes from Quader's times and the `revisions`
  read it installs from, `--update` through one remote, the files it uploads in its order and the binary it finds in another member than
  its recipe's, and its non-interactive stop on Quader's `401`. The classes, the merges, the checks, the bounds and the refusals are the
  integration areas', with the requests as Conan sends them (logged on 2026-12-19 [V-run]).
- **No size.** Payloads are header-only recipes of one file and binaries of one header, tars of a few hundred bytes built at test time;
  the bounds (1 MiB of manifest and recipe, 100,000 manifest lines, 10,000 search results, the archives' members) are unit cases of declared
  sizes and counts, not data.
- **The nightly's lane**: `format-conan` joins the lane that ends first when CONAN-11 lands; on `f5ad9cc8e` that is the lane of
  `format-conda` (about 200 minutes after Maven's sbt case, §55) against 206 after `format-composer` and 260 of lane 1 [V §55, §56], so
  about 208.

**With 25 formats.** Conan adds constants and nothing per other format: three integration areas of about 14 s, about 5 unit seconds, one
leg of about 8 runner-minutes that only Conan's own paths start, one client image only that leg loads, and about 8 minutes in a lane of the
nightly. Under the structure §4.4 measured (every push starting every format's leg) a mean format cost about 28.6 runner-minutes per push and
25 formats 939 [V]; under the owner's rule of 2026-11-20 a push of shared code runs npm's leg alone, so Conan adds 0 to such a push and
about 8 to its own.

## Screens

By the owner's "simple by default" (R-UI-067): **New Conan repository** offers local, remote and virtual. The remote's plain path is the
key, **Upstream URL** (`https://center2.conan.io/` in the field; **ConanCenter** as the one-click choice), **Authentication** at None and
**Test connection** with its stages, whose hint tells a web page, an answer without capabilities and a server without revisions. The
virtual's is the key, **Members** and **Deploy target**. Access is the members and the visibility; periods, mirror and delivery rules stay
in the details. There is no upload on the screen: the page shows the `conan upload` snippet. A version's page shows **Package** (facts
read from the recipe), **Revisions** named by their time with **Latest** marked, **Binaries** of the chosen revision named by configuration
(`Linux · x86_64 · gcc 13 · Release · shared`), **Dependencies** as the recipe declares them and **Install**; revision hashes, package IDs
and package revisions stand in the details with a copy action (R-UI-283). Rendered before landing in both schemes, wide and narrow, with a
version of three revisions and twelve binaries of ConanCenter's shape, a deprecated recipe, a version with user and channel, an unfinished
upload and the three creation flows (hard rule 11).

## Questions for the owner

None. The nearest to one is the virtual's `latest` from its first member (Q-CONAN-26): a newer revision that only a later member holds is
reached by a lockfile's pin or by name, not by a plain `conan install --update`, which keeps an organization's own revision ahead of a
public one. The second is the claim that keeps a remote's binaries away from a name a local holds (H-4341), which follows from the platform's
dependency-confusion rule (R-REPO-023); both are decided and stand until the owner objects.
