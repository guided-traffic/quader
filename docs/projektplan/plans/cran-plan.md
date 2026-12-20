# CRAN · R packages in the local, remote and virtual class

> **State (2026-12-20):** specified, nothing built; to be built after Conan and after the open security gaps of the following week (the
> owner's order of 2026-12-20, "CRAN, Editor-Erweiterungen und Hex so einplanen"). Specified in this change:
> [formats/cran.md](../../spec/formats/cran.md) (R-CRAN-001 to R-CRAN-028, Q-CRAN-1 to Q-CRAN-37, H-4410 to H-4427) and on the owning
> pages the presets' rows of R-REPO-062 with their probe ([repositories-and-proxy.md](../../spec/repositories-and-proxy.md)), R-SIG-002's
> row ([signatures.md](../../spec/signatures.md)) and OSV's `CRAN` in R-VULN-003
> ([vulnerability-scanning.md](../../spec/vulnerability-scanning.md)). Twelve packages; none changes the platform's contract. No question
> for the owner is open. A package that lands is deleted here in the same commit.

Written by the development agent on 2026-12-20 against `main` at `d489f5349`. Marks: **[V]** read in this repository's code or a test's
record; **[V-doc]** read in the source of R 4.6.2 (the release tarball, SHA-256
`c297040f6392b1dac6e5c0eb398422cfdaedf540ae2205edb9ad0d10cb10ee00`: `utils` `packages.R`, `packages2.R`, `readhttp.R`,
`unix/download.file.R`; `tools` `packages.R`, `utils.R`, `sign.R`, `sha256.R`, `install.R`, `build.R`; `src/main/dcf.c`,
`src/modules/internet/libcurl.c`, `doc/NEWS.Rd`, `doc/manual/R-exts.texi`) and of renv 1.3.1, remotes 2.5.0, pak 0.11.2, pkgcache 2.2.5 and
pkgdepends 0.9.1 (each the tarball CRAN serves); **[V-live]** one request to the upstream or page named, on 2026-12-20; **[V-run]** R 4.6.2
in the official image `r-base:4.6.2` (index digest `sha256:f5160a355151f6970a71a8c21a86fce16ad01330b95e64a7b1e60b5c0f44560f`,
`linux/arm64`, libcurl 8.24.0) with renv 1.3.1, remotes 2.5.0 and pak 0.11.2, run on 2026-12-20 against a stand-in that logged every
request and served repositories `tools::write_PACKAGES` had written; **[I]** computed or inferred. Builder-days and the seconds of tests to
come are estimates [I].

## CRAN in one flow

An install through a virtual repository over a local and a remote of CRAN, an upload from CI through the same repository, and an archived
version installed by its version:

```mermaid
flowchart TB
  S["~/.Rprofile: options(repos = c(CRAN = '…/api/cran/acme/cran-all/'), netrc = '~/.netrc')<br/>~/.netrc: machine quader.example.com login ci password &lt;token&gt; (CRAN-11)"] --> I["install.packages('acmehello')"]
  I --> IX["GET src/contrib/PACKAGES.rds, Basic from the netrc file (CRAN-4)"]
  IX --> A{"may the caller read?"}
  A -- "no credential" --> CH["401 with the challenge<br/>R: HTTP status was '401 Unauthorized'"]
  A -- "yes" --> V{"virtual: a claim of the name<br/>in the local member?"}
  V -- "yes" --> L["the local's entry: the newest version,<br/>rendered from rows under the directory's revision (CRAN-5)"]
  V -- "no" --> M["the first member that lists the name (CRAN-9)"]
  M --> L & RM["the remote's stored PACKAGES.gz of cloud.r-project.org,<br/>re-rendered, held names kept (CRAN-7)"]
  L & RM --> RDS["three forms; PACKAGES.rds written by Quader (CRAN-2),<br/>kept per revision and view in the rendition cache"]
  RDS --> F["GET src/contrib/acmehello_1.0.0.tar.gz, tinystub_0.2.0.tar.gz"]
  F --> FS{"remote: stored?"}
  FS -- "no" --> UP["the upstream's file, checked against SHA256 or MD5sum (CRAN-7)"]
  FS -- "yes" --> OK["the stored file"]
  UP --> OK
  U["CI: curl --netrc -T acmehello_1.1.0.tar.gz …/cran-all/src/contrib/"] --> DT["the deploy target (CRAN-9): DESCRIPTION read (CRAN-3),<br/>path, once-rule, shadowing check (CRAN-4)"]
  DT --> NX["1.1.0 in the next index on every replica;<br/>1.0.0 also below Archive/ and in Meta/archive.rds (CRAN-5)"]
  RV["remotes::install_version('acmehello', '1.0.0') or renv::restore()"] --> AR["GET src/contrib/Meta/archive.rds<br/>→ Archive/acmehello/acmehello_1.0.0.tar.gz"]
```

## The platform, today and what CRAN needs

| Topic | Today [V] | What CRAN needs | The smallest change | Specified (package) |
|---|---|---|---|---|
| Rows and rendering | formats keep side tables in `internal/formatdata` and render from rows (R-ARCH-012); a migration per format, the last `00324_remote_download_sync_revision.sql` | a package's versions with their contrib directory, the fields of each DESCRIPTION, a revision per contrib directory | a migration `<n>_cran.sql`, the next free number when CRAN-4 lands (00325 on `d489f5349`) | R-CRAN-008 (CRAN-4) |
| Archives | the untrusted tar reader with gzip, plain, Zstandard, bzip2 and xz ([tar.go](../../../internal/formats/untrusted/tar.go), [tar_codec.go](../../../internal/formats/untrusted/tar_codec.go)); `NewZip` ([zip.go](../../../internal/formats/untrusted/zip.go)) | `.tar.gz`, `.zip`, `.tgz`, `.tar.xz`, `.tar.bz2`, `.tar.zst` [V-doc, V-run] | none | R-CRAN-004 (CRAN-3) |
| R's DCF | Debian's leaf `internal/formats/deb/control` with deb822's rules, which another format may not import (`formatAllowed` of [layers.go](../../../internal/archtest/layers.go)) | R's rules of `dcf.c` [V-doc] | a leaf `formats/cran/dcf`, Debian's design and bounds, not its code | R-CRAN-004, Q-CRAN-3 (CRAN-1) |
| R's versions | readers of npm, PEP 440, Ansible, Cargo, Composer, pub and Conan versions; `versionkey` stores a format's sort key | `package_version`'s order and R's dependency syntax [V-doc, V-run] | a leaf `formats/cran/version` | R-CRAN-003, Q-CRAN-4 (CRAN-1) |
| R's serialization | none: no reader or writer of RDS in the tree | a writer of a character matrix and of a list of data frames; a strict reader of an upstream's `archive.rds` [V-doc, V-run] | a leaf `formats/cran/rds` with R 4.6.2's fixtures | R-CRAN-005, R-CRAN-009, R-CRAN-018 (CRAN-2) |
| Rendered answers | `RenditionCache` per replica, 256 MiB by default, a document above an eighth not kept, one render per key under load ([host.go](../../../internal/formats/host.go)) | three forms per directory, revision and caller's view | none | R-CRAN-008, Q-CRAN-7 (CRAN-5) |
| The upload | `RawDeployer` takes a `PUT` through `/files/` ([rawdeploy.go](../../../internal/formats/rawdeploy.go)); Conda takes `PUT <repo>/<subdir>/<file>` on its own route as well | a `PUT` at the path R reads [V-doc curl's `-T`] | none | R-CRAN-010, Q-CRAN-13 (CRAN-4) |
| The screen's upload | `ScreenPublisher` names its routes relative to `/files/` for a `RawDeployer` ([view.go](../../../internal/formats/view.go)) | the path proposed from `Built` and the archive | none | R-CRAN-013, Q-CRAN-16 (CRAN-6) |
| A remote's documents | `PrepareFill`, `OnFill`, `Rewrite` ([remote.go](../../../internal/formats/remote.go)): stored documents rendered per answer, held versions listed from rows (Q-REPO-494) | `PACKAGES.gz` and `Meta/archive.rds` per directory [V-live] | none | R-CRAN-015, R-CRAN-016, R-CRAN-018 (CRAN-7) |
| The check of a remote's file | `BeforeArtifact` announces `Digests{SHA256, SHA512, SHA1, MD5}` ([hooks.go](../../../internal/formats/hooks.go)); `ChecksumAlwaysVerified` ([catalog.go](../../../internal/formats/catalog/catalog.go)) | the entry's `SHA256` or `MD5sum` [V-live] | none | R-CRAN-017, Q-CRAN-20 (CRAN-7) |
| The virtual | `VirtualAdapter` with `FirstMatch` and `Merge`, `MemberDocument` ([virtual.go](../../../internal/formats/virtual.go)); merged metadata cached under the members' states (R-REPO-020) | per name the first member that lists it | none | R-CRAN-020, Q-CRAN-27 (CRAN-9) |
| The connection test | stages and the format's `ProbeHinter` ([remote.go](../../../internal/formats/remote.go)) | the index, the head of a file, three hints | none | R-CRAN-019, Q-CRAN-24 (CRAN-8) |
| Advisories | `vulnerabilityEcosystems()` and the default `public_upstreams` ([vulnerabilities.go](../../../internal/config/vulnerabilities.go)) | OSV's `CRAN` [V-live] | the ecosystem, and `cran: [cloud.r-project.org, cran.r-project.org]` | R-CRAN-025, Q-CRAN-31 (CRAN-10) |
| Signatures | the OpenPGP leaf `internal/openpgp` (Terraform's) | `SHA256.sig` over `SHA256` [V-doc] | none | R-CRAN-027, Q-CRAN-34 (CRAN-6) |
| A remote's cache after a restore | a purger per format in `internal/backup/fixup` (R-BAK-008) | the CRAN remotes' rows and files | `fixup/cran.go` | R-CRAN-015 (CRAN-7) |
| Error bodies | the Bastion's shape `text` ([bastion.go](../../../internal/formats/catalog/bastion.go)) | a text body, which curl prints [V-doc] | none | R-CRAN-007, Q-CRAN-12 (CRAN-4) |
| The e2e leg's paths | the word rule `^(internal\|cmd)/(.*[/_.])?<format>([/_.]\|$)` of [e2e-legs.sh](../../../.github/scripts/e2e-legs.sh); `cran` matches no tracked file below `internal/` and `cmd/` | a list that matches CRAN's files alone | none: the word rule | R-CRAN-028, Q-CRAN-1 (CRAN-12) |
| The client in CI | client images by set in [client-images.sh](../../../.github/scripts/client-images.sh), pinned in [versions.env](../../../tools/versions.env) (`E2E_RUBYGEMSCLIENTS_IMAGE`) | R 4.6.2 with renv 1.3.1, remotes 2.5.0 and pak 0.11.2 [V-run] | the set `cran`, the pins `E2E_CRANCLIENTS_IMAGE` and one version and SHA-256 per client | R-CRAN-028, Q-CRAN-36 (CRAN-12) |

`ContractVersion` stays 28 ([formats.go](../../../internal/formats/formats.go) [V]): every hook the format uses exists. Of Debian's control
leaf the format reuses the design (a bounded reader, a renderer that writes only what it reads back, rendering from parsed fields) and the
bounds of R-DEB-034; not its code, its relations, the dpkg order, the merge of `Packages`, the `Release` files or the signed index builds
of R-REPO-081 (Q-CRAN-3, Q-CRAN-7).

**Where FULL.md, the catalog and the spec differ from the code** (FULL.md is the orchestrator's to correct; the spec is corrected in this
change):

| FULL.md or the catalog said | Read on 2026-12-20 | Verdict |
|---|---|---|
| FULL.md's row "CRAN (R)", four ⚪ | — | specified as one unit, all requirements P2 |
| PKG-CRAN-002: binaries below `bin/<distribution>/contrib/<R version>` with `linux`, `mac` and `windows` | R reads `bin/windows/contrib/<x.y>`, `bin/macosx/<build>/contrib/<x.y>` and, since R 4.6, `bin/<system>/<build>/contrib/<x.y>` [V-doc, V-run]; CRAN's `bin/linux/` holds no package binaries [V-live] | R's own directories (Q-CRAN-2, Q-CRAN-30) |
| PKG-CRAN-002, 004, 005: a file elsewhere is stored and not indexed | a file R never reads is a file nobody finds | refused with the path it belongs at (`422`, R-CRAN-010) |
| PKG-CRAN-003: credentials in the URL or `headers`, which of them R honours open | R 4.6 reads a netrc file; credentials in a URL are printed; `headers` reached the index and the files [V-run] | Basic and Bearer read; the setup writes a netrc file (Q-CRAN-11) |
| PKG-CRAN-004, 005: a deploy operation (`POST` with parameters) | a `PUT` at the path is the whole CI line | no route of its own; the screen proposes the path (Q-CRAN-13, Q-CRAN-16) |
| PKG-CRAN-007: the index recalculated asynchronously, up to about 30 s | rendered from rows at the request, as Conda's local index [V] | at once (Q-CRAN-7) |
| PKG-CRAN-008: a recalculation operation | nothing to recalculate | R-REPO-016 answers `405` (R-CRAN-008) |
| PKG-CRAN-009: an instance-wide switch for the standard archive location | Quader never stored archives elsewhere | always the standard location, no switch (Q-CRAN-8) |
| PKG-CRAN-010: moving archives to the standard location | nothing to move | deferred |
| PKG-CRAN-011: a tab of package facts, at least in a virtual repository | the DESCRIPTION is read for every class | the version's page (R-CRAN-024) |
| PKG-CRAN-012: an index period of 7,200 s; whether binaries and `Archive/` are proxied open | CRAN sends `max-age=1800` with an `ETag` [V-live] | 600 s with a renewal; binaries, `Archive/` and `archive.rds` proxied (Q-CRAN-21, Q-CRAN-22) |
| PKG-CRAN-013: a merged index period of 7,200 or 600 s; merge rules open | merged metadata is cached under the members' states (R-REPO-020) [V] | no period; the first member per name (Q-CRAN-27, Q-CRAN-28) |
| PKG-CRAN-014: `setRepositories()` and an interactive choice | pak adds a `CRAN` of its own when none is named [V-doc] | one repository named `CRAN` (Q-CRAN-35) |

## Packages

| ID | Content | Requirements | Files | Tests: tier, data, seconds [I] | Builder-days [I] | Depends on |
|---|---|---|---|---|---|---|
| CRAN-1 | The leaves of R's rules: R's DCF (reader within R-DEB-034's bounds, renderer that writes continuation lines and refuses what it would not read back) and versions and dependencies after R 4.6.2's `package_version` with `versionkey`'s key; the archtest entries of `cran/dcf`, `cran/version` and `cran/rds` | R-CRAN-003, R-CRAN-004 (DCF) | `internal/formats/cran/dcf/{dcf,render}.go`, `internal/formats/cran/version/{version,deps}.go`, `internal/archtest/layers.go` | unit (`cran/dcf`, `cran/version`): R's rules of `dcf.c`, R 4.6.2's answers as a table, every operator, about 1 s | 2 | — |
| CRAN-2 | The leaf `cran/rds`: the writer of RDS version 3 (a character matrix with row and column names; a named list of data frames with `octmode` and `POSIXct` columns), gzip; the strict reader (versions 2 and 3, gzip, bzip2, xz or none, plain vectors, lists, attributes and symbols, 256 MiB, 3,000,000 nodes, depth 16); fixtures written once by `testdata/make.R` in the pinned image | R-CRAN-005 (`.rds`), R-CRAN-009 (writer), R-CRAN-018 (reader) | `internal/formats/cran/rds/{write,read,types}.go`, `internal/formats/cran/rds/testdata/` | unit (`cran/rds`): the writer byte for byte against R's fixtures (under 2 KB each), a closure, an environment and a promise refused, the bounds by declared counts, about 1 s | 2.5 | — |
| CRAN-3 | The leaf `cran/pkgfile`: a source, Windows, macOS or R 4.6 binary read in a stream (the top directory, one `DESCRIPTION`), the encodings converted, `Built` parsed, `SHA256` held to the members, `SHA256.sig` kept for CRAN-6; its archtest entry | R-CRAN-004 | `internal/formats/cran/pkgfile/{pkgfile,built,encoding,sha256}.go`, `internal/archtest/layers.go` | unit (`cran/pkgfile`): each kind built in the test under 2 KB, `tinydep`'s DESCRIPTION with `Authors@R`, a latin1 `Title`, each refusal, a wrong sum, about 1 s | 2 | CRAN-1 |
| CRAN-4 | The format with the class local, its write path: the descriptor and every catalog fact known before a remote exists (the ecosystem `CRAN`, the scheme `r-sha256`, no runtime, the Bastion facts, `RawDeployer`), every route declared (the indexes and `archive.rds` answering `404` until CRAN-5), the grammar of R-CRAN-002, Basic and Bearer with the challenge, the store and its migration with the revision per directory, the `PUT` below `<repo>` and through `/files/`, `Built` against the directory, the once-rule, the shadowing check and auto claim, the sentences in `text`; R-ARCH-003's tree, R-ARCH-005's, R-API-079's and R-AUTH-033's rows, the format in `api/openapi.yaml`'s enums; `docs/developer/cran.md` | R-CRAN-001, R-CRAN-002, R-CRAN-006, R-CRAN-007, R-CRAN-010 to R-CRAN-012 | `internal/formats/cran/{format,routes,paths,upload,errors,bastion,store}.go`, `internal/formatdata/cran/store.go`, `internal/meta/postgres/migrations/<n>_cran.sql`, `internal/meta/postgres/queries/cran.sql`, `internal/formats/all/all.go`, `internal/app/wire_formats.go`, `api/openapi.yaml`, `test/integration/cranlocal/`, `docs/spec/architecture.md`, `docs/spec/api-and-ui.md`, `docs/spec/identity-and-authentication.md`, `docs/developer/cran.md` | kit `TestR_CRAN_001_Conformance`; unit `TestR_CRAN_002_Paths`, `TestR_CRAN_007_Sentences`; integration `cranlocal` (uploads of each kind under 1 KB, each refusal, the repeat and `409`, the challenge), about 3 s | 3 | CRAN-1, CRAN-3 |
| CRAN-5 | The local's reads: the three forms rendered from rows under the directory's revision through the rendition cache, the caller's view, `ETag` and `304`, the empty index, `Archive/` as a second address, `Meta/archive.rds`, the list filter `filter.go` | R-CRAN-005, R-CRAN-008, R-CRAN-009 | `internal/formats/cran/{index,render,archive,filter}.go`, `test/integration/cranlocal/reads_test.go` | unit `TestR_CRAN_005_ThreeForms`, 0.3 s; integration `cranlocal` (the forms byte for byte, `304`, a hidden name, an empty Windows directory, three versions and a delete, another replica's handler), about 3 s | 2.5 | CRAN-4, CRAN-2 |
| CRAN-6 | The screen's upload (`ScreenPublish` relative to `/files/`, the path proposed), delete, the trash can's restore, copy and move with the directory's revision, the signature `r-sha256` against the publishers' anchors and the receipt attestation; R-MAL-016's, R-SIG-044's, R-SIG-063's and R-STOR-071's rows | R-CRAN-013, R-CRAN-014, R-CRAN-027 | `internal/formats/cran/{screen,delete,copy,signatures}.go`, `test/integration/cranlocal/delete_test.go`, `docs/spec/malware-scanning.md`, `docs/spec/signatures.md`, `docs/spec/storage.md` | unit `TestR_CRAN_027_Signature` (a key made in the test), 0.3 s; kit: signatures and the Bastion facts; integration `cranlocal` (the proposal per kind, delete, restore, copy, move, a refused copy), about 2 s | 2.5 | CRAN-5 |
| CRAN-7 | The remote: the classes remote and virtual and every descriptor field they need (the presets, the probe path, `Digests`, `ChecksumAlwaysVerified`), the index and `archive.rds` as documents with their periods and absences, the served index re-rendered (roots, `Path` queries, held names), the files checked against `SHA256` or `MD5sum`, the strict reader joined with the stored versions; the counting stub; the restore's purger | R-CRAN-015 to R-CRAN-018 | `internal/formats/cran/{remote,served,fill,format}.go`, `internal/formatdata/cran/remote.go`, `internal/app/wire_cran_remote.go`, `internal/backup/fixup/cran.go`, `test/cranstub/` on `test/stubkit`, `test/integration/cranremote/` | unit `TestR_CRAN_016_ServedIndex` (CRAN's first 30 entries, about 9 KB), 0.3 s; integration `cranremote` (one request per period, `304`, `PACKAGES` after a `404`, a mismatch, a file once, `archive.rds` joined), about 4 s | 3.5 | CRAN-5, CRAN-2 |
| CRAN-8 | The presets' repositories in the project `upstream`, the connection test's probe, file stage and hints, the probe, the catalogue's `Lookup`, `Search` and `VersionProbe`, the shadowing check over the source index, the mirror's `names`; R-REPO-065's, R-REPO-066's and R-OPS-049's rows | R-CRAN-019 | `internal/formats/cran/{catalogue,hint,mirror}.go`, `test/integration/cranremote/catalogue_test.go`, `docs/spec/repositories-and-proxy.md`, `docs/spec/operations-and-observability.md` | unit: the three hints, the presets' registration, 0.2 s; kit: probe and catalogue; integration `cranremote` (a mirror pass, the shadowing check), about 1 s | 2 | CRAN-7 |
| CRAN-9 | The virtual: per name and directory the first member after claims, `archive.rds` by the same choice, files from the member the entry came from, merged at the request under the members' states, the restricted caller, uploads to the deploy target | R-CRAN-020, R-CRAN-021 | `internal/formats/cran/virtual.go`, `test/integration/cranvirtual/` | unit: the merge over fakes, 0.2 s; integration `cranvirtual` (the stub and a local), about 4 s | 2.5 | CRAN-6, CRAN-7 |
| CRAN-10 | The view data (the DESCRIPTION's facts, binaries by platform and R version), dependencies by kind with R's base packages named, `DependencyRanges`, `VersionLiner`, the `VulnerabilityAdapter` and the configuration's ecosystem and `public_upstreams`, `Exposure()` and the list filter's exposure view, no runtime; R-VULN-003's list and attribution, R-VULN-010's default, R-VULN-038's list, R-EP-018's formats | R-CRAN-025, R-CRAN-026 | `internal/formats/cran/{view,dependencies,cleanup,exposure,advisories}.go`, `internal/formats/cran/filter.go` (extended), `internal/formatdata/cran/facts.go`, `internal/config/vulnerabilities.go`, `internal/formats/all/runtimes_test.go`, `test/integration/cranlocal/scan_test.go`, `docs/spec/vulnerability-scanning.md`, `docs/spec/endpoints.md` | unit: the kit's ranges and lines, the adapter over the 14 records (a fixture of 11,944 bytes), about 1 s; integration `cranlocal` (`RSEC-2023-0` from the test source, an endpoint's range), about 1 s | 2.5 | CRAN-5 |
| CRAN-11 | The screens and the setup: the snippets for three classes and a public repository, the guide with its CI lines and renv's download method, `guide-titles.ts`, the client in the web's list, the three creation flows with the presets, the local's upload with the macOS build, the package and version pages (versions with **Current** and **Archived**, binaries by platform, dependencies, install), the renders, the render selection and the manual's shot | R-CRAN-023, R-CRAN-024 | `internal/formats/cran/setup.go`, `internal/formats/cran/guide/`, `web/src/app/features/setup/clients.ts`, `web/src/app/features/guides/guide-titles.ts`, `web/src/app/shared/per-format.ts`, `web/src/app/features/repositories/` (creation), `web/src/app/views/packages/` (the package blocks), `web/e2e/renders/selection.ts`, `docs/manual/` | unit `TestR_CRAN_023_Snippets`, 0.2 s; web unit under 1 s; renders `cran-*` and `setup-cran-*`, about 10 tests | 3 | CRAN-8, CRAN-10 |
| CRAN-12 | The e2e set `cran`: the client image (`test/e2e/cranclients`: `r-base` by digest, renv and remotes from CRAN's source tarballs and pak from its own binary repository, each by its SHA-256, the forwarder), the stub in the cluster, the three cases, the leg's word in `FORMATS`, `workflow_job_owner`, `pin_owner`, `e2e-cran`, the nightly's `format-cran`, the lanes' minutes, test-cost.md's section | R-CRAN-022, R-CRAN-028 | `test/e2e/cran_test.go`, `test/e2e/cranclients/`, `deploy/dev/{cranstub,cran-clients}.yaml`, `deploy/dev/e2e.sh`, `.github/scripts/{e2e-legs,client-images}.sh`, `tools/versions.env`, `.github/workflows/release.yml`, `.github/workflows/performance.yml`, `internal/tools/ciworkflows/`, `docs/developer/test-cost.md` | e2e, three cases, two source packages of a few hundred bytes built by the test; the step about 70 s, the leg about 10 runner-minutes | 2 | CRAN-9, CRAN-8 |

CRAN: 30 builder-days [I]. At most four builders, and no two at once in the same file:

| Builder | Packages, in days from the start |
|---|---|
| 1 | CRAN-1 (0 to 2), CRAN-3 (2 to 4), CRAN-4 (4 to 7), CRAN-5 (7 to 9.5), CRAN-6 (9.5 to 12), CRAN-9 (13 to 15.5) |
| 2 | CRAN-2 (0 to 2.5), CRAN-7 (9.5 to 13), CRAN-8 (13 to 15) |
| 3 | CRAN-10 (9.5 to 12), CRAN-11 (15 to 18) |
| 4 | CRAN-12 (15.5 to 17.5) |

The longest chain is CRAN-1 → CRAN-3 → CRAN-4 → CRAN-5 → CRAN-7 → CRAN-8 → CRAN-11, about 18 days. CRAN-1 and CRAN-2 are leaves of
their own and run side by side; CRAN-1 writes the archtest entries of `cran/dcf`, `cran/version` and `cran/rds`, CRAN-3 the one of
`cran/pkgfile`, so CRAN-2 does not touch `layers.go` and lands with or after CRAN-1. CRAN-4 declares every route and writes `format.go`
with the local's facts; only CRAN-7 changes `format.go` again (the classes remote and virtual, the presets, the probe path, `Digests`,
`ChecksumAlwaysVerified`); CRAN-8 and CRAN-9 add files of their own. Every list passes `filter.go`, which CRAN-5 writes with the name
rules and CRAN-10 extends with the exposure view, so CRAN-7 and CRAN-9 call it and do not change it. CRAN-6, CRAN-7 and CRAN-10 run
together and touch different files: CRAN-6 and CRAN-10 add cases to `cranlocal` in test files of their own, and of the shared pages CRAN-6
alone touches `signatures.md`, `malware-scanning.md` and `storage.md`, CRAN-8 alone `repositories-and-proxy.md` and
`operations-and-observability.md`, CRAN-10 alone `vulnerability-scanning.md` and `endpoints.md`. `web/e2e/renders/selection.ts` is
CRAN-11's alone. The word `cran` of the leg's list starts with CRAN-4's first shared file (`<n>_cran.sql`), so CRAN-12 adds no pattern
that matches no file.

**What each package must not assume.** CRAN-1 to CRAN-3 are leaves: they import only `errs`, `versionkey` (CRAN-1),
`internal/formats/untrusted` (CRAN-3), the standard library and each other, and no test runs R: R 4.6.2's answers are a table and its RDS
bytes fixtures made once by `testdata/make.R` with the pinned image. CRAN-4's tests read rows and stored files, not the index, which
answers `404` until CRAN-5. CRAN-7's stub serves two names, one archived version, one binary and an `archive.rds` written by CRAN-2's
writer; no test reads cloud.r-project.org, Bioconductor or an R-universe, and CRAN's full index and its 38 MB `archive.rds` through the
renderers are a measurement taken once by hand for test-cost.md (H-4425), never a test. CRAN-10's advisories come from the scanning's test
source with a copy of `RSEC-2023-0`, never from OSV. CRAN-11's renders use fixtures of the shapes R-CRAN-024 names, never a live remote.
CRAN-12's image fetches its clients at build time only, each checked by its SHA-256; in the cluster no request leaves it (the pod's network
policy allows the stack alone), and pak runs with the three options of R-CRAN-023.

**The shared files to schedule** with the other formats in work (Conan's remaining packages, and the editor extensions and Hex planned the
same day): the migration number (`<n>_cran.sql`, the next free one at landing); `internal/tools/coverage/coverage_test.go`'s counts change
with this specification only (2,031 requirements, 433 P2; 1,055 catalog entries listed); R-REPO-062's rows (this change) and R-REPO-066's
repositories (CRAN-8); `internal/config/vulnerabilities.go`'s ecosystems and `public_upstreams` (CRAN-10); `internal/formats/all/all.go`,
`internal/app/wire_formats.go` and `api/openapi.yaml`'s enums (CRAN-4); `internal/archtest/layers.go` (CRAN-1, CRAN-3);
`.github/scripts/{e2e-legs,client-images}.sh`, `tools/versions.env`, `release.yml`, `performance.yml` and `lanes_test.go`'s
`nightlyMinutes` (CRAN-12); `web/e2e/renders/selection.ts`'s `FORMATS`, `SCREEN_FORMATS` and budget (CRAN-11). `ContractVersion` is not
raised.

## The tests and what they cost in CI

Each behaviour once, at the cheapest tier (R-CRAN-028). Against [test-cost.md §17](../../developer/test-cost.md#17-what-a-format-costs-per-tier-2026-12-09)
(the means of five formats [V]) and §60, RubyGems' leg of the same shape measured on 2026-12-19 [V]; CRAN's numbers are estimates [I] that
the packages replace by measured ones in §17's table.

| Tier | CRAN [I] | Mean of §17 [V] | What every push gains [I] |
|---|---:|---:|---|
| Unit, package seconds | about 6 (the leaves 3, the format and the platform 3) | 88 | about 1 s of the unit job's wall time |
| Kit | 0.5 | 0.5 | under 1 s |
| Integration, package seconds | about 17: `cranlocal` 8, `cranremote` 5, `cranvirtual` 4 | 200 | about 17 s over the shards the areas go into |
| e2e leg, minutes | about 10: the step about 70 s, the image's build and load and `make dev-up` the rest (§60: `make dev-up` 2 min 48 s on a new cluster, about 8 runner-minutes with an image of 81 MB compressed), plus the larger image | 18 | 0 on a push that does not change CRAN's own files; about 10 runner-minutes on one that does |
| Client image | `r-base:4.6.2` for `linux/amd64`: 404,936,410 bytes compressed in 6 layers [V-live]; 966,910,891 bytes unpacked on `linux/arm64` [V-run]; with renv, remotes and pak a few tens of MB more [I] | — | 0 on other pushes: only CRAN's leg loads it |
| Renders, tests / runner-minutes | about 10 / 2 | 76 / 13 | at most the selection's pairs on a push that does not change the screens |
| Manual screenshots, bytes | about 110,000 (one pair) | 111,186 | — |
| Nightly set, minutes | about 10 (`format-cran`) | 18 | 0 |

- **What each e2e case shows that no cheaper tier does**: the clients' own reading of Quader. R's `readRDS` of Quader's `PACKAGES.rds`,
  its netrc file and its message on Quader's `401`; remotes' `install_version` through Quader's `Meta/archive.rds` and renv's lockfile
  without the credential and its restore of an archived version from `Archive/`; pak's own resolver over `PACKAGES.gz` with Basic from the
  netrc file, its `If-None-Match` and `304`, and no request outside Quader with the setup's options. The classes, the merges, the checks,
  the bounds and the refusals are the integration areas', with the requests as the clients sent them (logged on 2026-12-20 [V-run]).
- **No size.** Payloads are packages of one R function, tars of a few hundred bytes built at test time; the bounds (512 fields, 1 MiB, the
  index's 200,000 entries, the strict reader's nodes and depth) are unit cases of declared sizes and counts, not data.
- **The image is the cost.** The R image is about five times RubyGems' compressed (80,919,864 bytes for amd64, §60 [V]); it is pulled and
  loaded only by CRAN's leg and the nightly's `format-cran`, cached by the set's key as every client image. CRAN-12 writes its measured
  size and minutes into test-cost.md.
- **The nightly's lane**: `format-cran` joins the lane that ends first when CRAN-12 lands; on `d489f5349` lane 3 ends at 206 minutes, lane 2
  at 208 and lane 1 at 260 [V §59, §60]. pub's and Conan's sets (about 9 and 8 minutes by their plans) join first, so CRAN joins at about
  215 to 224 [I], below lane 1.

**With 25 formats.** CRAN adds constants and nothing per other format: three integration areas of about 17 s, about 6 unit seconds, one
leg of about 10 runner-minutes that only CRAN's own paths start, one client image only that leg loads, and about 10 minutes in a lane of
the nightly. Under the structure §4.4 measured (every push starting every format's leg) a mean format cost about 28.6 runner-minutes per
push and 25 formats 939 [V]; under the owner's rule of 2026-11-20 a push of shared code runs npm's leg alone, so CRAN adds 0 to such a push
and about 10 to its own.

## Screens

By the owner's "simple by default" (R-UI-067): **New CRAN repository** offers local, remote and virtual. The remote's plain path is the
key, **Upstream URL** (`https://cloud.r-project.org/` in the field; **CRAN**, **Bioconductor**, **Bioconductor annotation** and
**Bioconductor experiment** as one-click choices), **Authentication** at None and **Test connection** with its stages: the index, its
entries and the head of one file with the host a redirect names, and the hints for a web page, a missing index and a file host outside
the list. The virtual's is the key, **Members** and **Deploy target**. Access is the members and the visibility; periods, mirror and
delivery rules stay in the details. A local repository's page offers **Upload package** beside the curl line: the file, the path proposed
from it, the macOS build chosen where the file leaves it open. A package's page shows its `Title` and its versions newest first, **Current**
and **Archived** (still installable by version); a version's page shows **Package** (the DESCRIPTION's facts), **Requires** (R's version,
system requirements, compilation), **Dependencies** by kind with R's base packages named and not linked, **Binaries** named by platform and
R version (`Windows · R 4.6`, `macOS arm64 · R 4.6`) and **Install** for R, renv and pak; `MD5sum`, the SHA-256 and a signature's key
stand in the details with a copy action (R-UI-283). Rendered before landing in both schemes, wide and narrow, with a package of four
versions, a version with a long description, twelve dependencies and three binaries, a held version of a remote, the upload with a macOS
build to choose, the three creation flows and the connection test's file-host hint (hard rule 11).

## Questions for the owner

None. The nearest to one, each decided and standing until the owner objects:

- **The Bioconductor presets name one release** (Q-CRAN-23, H-4415): 3.24, the release for R 4.6, raised by the Quader release after
  Bioconductor's next one. Recommended as decided: the `release` alias would move a remote to the next R's packages on Bioconductor's
  release day, under the users of the R it served the day before; a team on an older R types its version into the field.
- **A virtual takes each name from its first member** (Q-CRAN-27, H-4423): a CRAN member ordered before an R-universe member keeps
  CRAN's releases ahead of a universe's development versions, and a later member's newer release is reached by its version, not by
  `install.packages("<pkg>")`. Recommended as decided: the order is the repository owner's choice, as in every other format of Quader.
- **The index lists the newest version of a name** (Q-CRAN-8, H-4410), as CRAN does: an R too old for the newest version installs an
  older one by its version. Recommended as decided: listing every version would let R choose by itself, but renv's and pak's handling of
  such an index is untested and no public repository serves one.
