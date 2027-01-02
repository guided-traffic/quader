# CRAN repositories

Status: specified on 2026-12-20 by the owner's order of that day ("CRAN, Editor-Erweiterungen und Hex so einplanen"), to be built after
Conan and after the open security gaps of the following week. Built: the leaves of R's DCF, names, versions and dependencies (CRAN-1, in
part R-CRAN-003 to R-CRAN-005), of R's serialization (CRAN-2, in part R-CRAN-005, R-CRAN-009 and R-CRAN-018), the reader of a package
file (CRAN-3, R-CRAN-004), the format with its local class and its uploads (CRAN-4) and the local's reads: the indexes, `Archive/` and
`Meta/archive.rds` (CRAN-5, R-CRAN-005, R-CRAN-008, R-CRAN-009), the setup, the guide and the screens (CRAN-11, R-CRAN-023, R-CRAN-024), and the e2e set `cran` (CRAN-12, R-CRAN-022, R-CRAN-028). R 4.6.2 installed a package with its dependency from a local
repository by `options(repos, netrc)`, and an older version through `Meta/archive.rds` and `Archive/` (run once by hand, CRAN-5). Every
requirement names the package of [cran-plan.md](../../projektplan/plans/cran-plan.md) that builds it (`CRAN-<n>`); no package changes
the platform's contract, and the plan's table says what each shared mechanism already offers. Facts marked [V] were read in the code at `d489f5349` (2026-12-20).

This page specifies how Quader serves R packages to R: the format `cran` with the classes `local`, `remote` and `virtual`; the repository
layout R reads below a repository root (`src/contrib` with its index in three forms, `Archive/` and `Meta/archive.rds`, the binary trees
of Windows, macOS and R 4.6's own binary types); how a package is uploaded where CRAN has no upload; how a remote reads the CRAN cloud
mirror, Bioconductor or an R-universe; how a virtual repository merges indexes by name; what `install.packages`, renv, pak and remotes
send; the screens, the setup and the tests. Mechanisms shared by all formats are owned by other pages and only refined here:

| Topic | Owner |
|---|---|
| Repository model, classes, keys, patterns, the virtual resolution, claims and pins, the deploy target | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-003, R-REPO-019 to R-REPO-023) |
| Remote request path, flights, periods, the negative cache, failures, integrity, presets, probes, the shadowing check, mirrors, a version the upstream no longer offers | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-024 to R-REPO-029, R-REPO-033, R-REPO-041, R-REPO-048, R-REPO-051, R-REPO-052, R-REPO-062, R-REPO-065, R-REPO-066, R-REPO-079) |
| Recalculating an index | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-016) |
| Ingestion, items, copy and move, the trash can, quotas, signed download links | [storage.md](../storage.md) (R-STOR-003, R-STOR-007, R-STOR-014, R-STOR-019, R-STOR-022, R-STOR-023, R-STOR-029, R-STOR-071, R-STOR-072) |
| Credentials, the 401 challenge, the client authentication matrix | [identity-and-authentication.md](../identity-and-authentication.md) (R-AUTH-001, R-AUTH-002, R-AUTH-033) |
| Actions, name patterns, the cache fill, virtual repositories, hidden existence | [authorization.md](../authorization.md) (R-AUTHZ-005, R-AUTHZ-006, R-AUTHZ-008, R-AUTHZ-009) |
| The dependencies of a version, client setup, guides, suggestions, the connection test | [api-and-ui.md](../api-and-ui.md) (R-API-030, R-API-062, R-API-086, R-UI-049, R-UI-288) |
| Format contract, kit, untrusted input, the route table, rendering from rows | [architecture.md](../architecture.md) (R-ARCH-005, R-ARCH-008, R-ARCH-010, R-ARCH-012, R-ARCH-028) |
| Endpoint exposure | [endpoints.md](../endpoints.md) (R-EP-012, R-EP-018) |
| Advisories and runtimes | [vulnerability-scanning.md](../vulnerability-scanning.md) (R-VULN-003, R-VULN-009, R-VULN-010, R-VULN-038) |
| The malware gate, signatures and receipt attestations, the Bastion | [malware-scanning.md](../malware-scanning.md) (R-MAL-013, R-MAL-016), [signatures.md](../signatures.md) (R-SIG-002, R-SIG-022, R-SIG-044), [bastion.md](../bastion.md) |
| The upstream catalogue | [remote-curation.md](../remote-curation.md) (R-CUR-007) |

Covers: [features/formats/cran.md](../../features/formats/cran.md) (`PKG-CRAN-*`); `PKG-CRAN-010` is deferred ([Deferred](#deferred)).

External references, normative wherever this page does not say otherwise: R Installation and Administration,
[Setting up a package repository](https://cran.r-project.org/doc/manuals/r-release/R-admin.html#Setting-up-a-package-repository);
Writing R Extensions, [The DESCRIPTION file](https://cran.r-project.org/doc/manuals/r-release/R-exts.html#The-DESCRIPTION-file); the
help pages of [`contrib.url`](https://stat.ethz.ch/R-manual/R-devel/library/utils/html/contrib.url.html),
[`available.packages`](https://stat.ethz.ch/R-manual/R-devel/library/utils/html/available.packages.html) and
[`write_PACKAGES`](https://stat.ethz.ch/R-manual/R-devel/library/tools/html/writePACKAGES.html); and R's own source, whose readers
are the protocol (`src/library/utils/R/packages.R`, `src/library/tools/R/packages.R`, `src/main/dcf.c`).

## Conventions on this page

| Placeholder | Meaning |
|---|---|
| `<repo>` | The repository URL, `https://quader.example.com/api/cran/<p>/<r>/` *(example)*: what R takes as a repository root in `repos`; every path is below it |
| `<p>/<r>` | The project key and the repository key; `cran-local`, `cran-remote` and `cran-all` are example keys of the three classes |
| `<pkg>`, `<ver>` | A package name and a version as R writes them: `acmehello`, `1.0.0`, `1.0-2` |
| `<x.y>` | An R minor version, the directory of a binary tree: `4.6` |
| `<dir>` | A contrib directory below `<repo>`: `src/contrib`, `bin/windows/contrib/<x.y>`, `bin/macosx/<build>/contrib/<x.y>`, `bin/<system>/<build>/contrib/<x.y>` |
| `<build>` | A binary build's name as R's `contrib.url` writes it: `sonoma-arm64`, `big-sur-x86_64` (macOS), `trixie-arm64`, `noble-x86_64` (R 4.6's custom types) |

"An index" is the three files `PACKAGES`, `PACKAGES.gz` and `PACKAGES.rds` of one contrib directory. "A package file" is a source
package (`<pkg>_<ver>.tar.gz`) or a binary package (Windows `.zip`, macOS `.tgz`, an R 4.6 binary `.tar.gz`, `.tar.xz`, `.tar.bz2`,
`.tar.zst` or `.tar.zstd`).

Tags: [V] read in this repository's code at `d489f5349`; [V-doc] read on 2026-12-20 in the source of R 4.6.2 (the release tarball,
SHA-256 `c297040f6392b1dac6e5c0eb398422cfdaedf540ae2205edb9ad0d10cb10ee00`: `src/library/utils/R/{packages,packages2,readhttp}.R`,
`src/library/utils/R/unix/download.file.R`, `src/library/tools/R/{packages,utils,sign,sha256,install,build}.R`, `src/main/dcf.c`,
`src/modules/internet/libcurl.c`, `doc/NEWS.Rd`) and of the packages renv 1.3.1, remotes 2.5.0, pak 0.11.2, pkgcache 2.2.5 and
pkgdepends 0.9.1, each the tarball CRAN serves; [V-live] one request to the upstream or page named, on 2026-12-20; [V-run] R 4.6.2 in the
official image `r-base:4.6.2` (`linux/arm64`, libcurl 8.24.0) with renv 1.3.1, remotes 2.5.0 and pak 0.11.2, run on 2026-12-20 against a
stand-in that logged every request and served repositories `tools::write_PACKAGES` had written; [M] measured on 2026-12-21 by running
Quader's code over the bytes named (CRAN's `Meta/archive.rds`, fetched once); [I] inferred, proven by the test the requirement names.

## Client behaviour this page relies on

| Fact | Tag | Used by |
|---|---|---|
| `contrib.url` maps a type to a directory below the root: `source` → `src/contrib`, `win.binary` → `bin/windows/contrib/<x.y>`, `mac.binary.<build>` → `bin/macosx/<build>/contrib/<x.y>`, R 4.6's new custom type `<system>.binary.<build>` → `bin/<system>/<build>/contrib/<x.y>`; `R_PLATFORM_PKGTYPE` sets the custom type, and `type = "both"` then installs a binary where one is newer or equal | [V-doc] `packages.R`, `NEWS.Rd`; [V-run] `bin/linux/trixie-arm64/contrib/4.6` | R-CRAN-002, Q-CRAN-30 |
| `available.packages` asks `PACKAGES.rds`, then `PACKAGES.gz`, then `PACKAGES` of each directory, each with `cacheOK = FALSE`, and takes the first that reads; a directory where none reads gives the warning "unable to access index for repository <url>", and its packages are "not available" | [V-doc] `packages.R`; [V-run] with each form missing in turn | R-CRAN-005, Q-CRAN-6, Q-CRAN-10 |
| A `PACKAGES.rds` that answers `502` or `503` is passed over as one that answers `404`: R asks `PACKAGES.gz` next and lists the packages; renv 1.3.1 tries its three forms the same way | [V-run 2026-12-23] R 4.6.2 against a stand-in; [V-doc] renv's `available-packages.R` | Q-CRAN-123 |
| The index a session read is kept in the session's temporary directory as `repos_<url>.rds` for `R_AVAILABLE_PACKAGES_CACHE_CONTROL_MAX_AGE` seconds, 3,600 by default | [V-doc] `packages.R` | Q-CRAN-8 |
| The filters `R_version`, `OS_type`, `subarch` and `duplicates` run in that order; `duplicates` keeps the highest version of a name over every directory read | [V-doc] `packages.R` | Q-CRAN-8, Q-CRAN-27 |
| A package's URL is the directory, the entry's `Path` if any, and its `File` if any or `<pkg>_<ver>` with the type's extension; `MD5sum` is never checked at a download | [V-doc] `packages.R`, `packages2.R` | R-CRAN-005, Q-CRAN-19 |
| A binary's `Built` is `R <x.y.z>; <platform>; <time>; <OS type>`, the platform empty for a package without compiled code; for binaries R also compares the `Built` time at an equal version | [V-doc] `NEWS.Rd`, `packages.R`; [V-run] | R-CRAN-011, Q-CRAN-14 |
| `R CMD INSTALL --build` of R 4.6 with a custom type writes `<pkg>_<ver>_R_<system>-<build>.tar.xz`, and `write_PACKAGES` indexes it with `File:`; installing it printed "successfully unpacked and SHA256 sums checked" | [V-run] | R-CRAN-011 |
| R's DCF: a field name is everything before the first `:` of a line that does not start with a space, a tab or `#` (so `Authors@R` and `Config/testthat/edition` are names), names are case-sensitive, a continuation line starts with a space or a tab, a repeated field replaces the earlier one, a line of whitespace ends a record | [V-doc] `dcf.c` | R-CRAN-004, Q-CRAN-3 |
| A package name matches `[[:alpha:]][[:alnum:].]*[[:alnum:]]`; a version `([[:digit:]]+[.-]){1,}[[:digit:]]+`; `1.0-2` equals `1.0.2`, `01.2` equals `1.2`, `1.2` equals `1.2.0`, `1.0.10` is above `1.0.2.9000`; a version of one part is refused | [V-doc] `.standard_regexps()`; [V-run] | R-CRAN-003, Q-CRAN-4 |
| `write_PACKAGES` writes the standard fields (`Package`, `Version`, `Priority`, `Depends`, `Imports`, `LinkingTo`, `Suggests`, `Enhances`, `License`, `License_is_FOSS`, `License_restricts_use`, `OS_type`, `Archs`, `MD5sum`, and `NeedsCompilation` for sources or `Built` for binaries), the three forms, `PACKAGES.rds` a character matrix saved by `saveRDS` (version 3, the names of the packages as row names, the fields as column names); `readRDS` reads a gzip-compressed file as well | [V-doc] `tools/R/packages.R`, `utils.R`; [V-run] | R-CRAN-005, Q-CRAN-6 |
| Credentials: R 4.6's libcurl sends the user and password of a URL as preemptive Basic and prints the URL with them ("trying URL 'http://ci-user:<token>@…'"); after such a URL, later requests to the same host in the session carried Basic too; `options(netrc = <file>)` (new in R 4.6) sends a netrc file's credentials; `headers = c(Authorization = …)` given to `install.packages` reached the index and the files; no credential follows a redirect to another host | [V-doc] `NEWS.Rd`, `libcurl.c`; [V-run] | R-CRAN-006, Q-CRAN-11 |
| R sends `User-Agent: libcurl/8.24.0` (R drops its own agent string from libcurl's request), `Accept: */*`, no `Accept-Encoding` and no conditional request; on `401` it tries all three forms and says "cannot open URL '…/PACKAGES': HTTP status was '401 Unauthorized'"; a body is never shown. `install.packages` prints only "unable to access index for repository <url>: cannot open URL '…/PACKAGES'" and "package '<pkg>' is not available", without the status | [V-doc] `libcurl.c`; [V-run]; [V-run] CRAN-12's case 1 | R-CRAN-007, Q-CRAN-12 |
| remotes 2.5.0 `install_version` reads the index, then `src/contrib/Meta/archive.rds` (`readRDS`, no credential header of its own), then `src/contrib/Archive/<pkg>/<pkg>_<ver>.tar.gz`; it uses only the row names `<pkg>/<pkg>_<ver>.tar.gz` and their order; without the file it says "couldn't find package". It joins the repository and `/src/contrib/Meta/archive.rds` with a slash of its own, so a repository URL that ends in `/` asks `…//src/contrib/…`; a failed read of the file passes as an empty archive, and the install stops with "version '<ver>' is invalid for package '<pkg>'" | [V-doc] `install-version.R`; [V-run] with URL credentials and with `options(netrc)`; [V-run] CRAN-12 | R-CRAN-009, Q-CRAN-9, Q-CRAN-95 |
| renv 1.3.1 uses the `curl` program where one is installed, else R's libcurl; sends `User-Agent: renv (1.3.1); R (4.6.2 …)`; reads `PACKAGES.rds` first; tries a pinned version at `src/contrib/<pkg>_<ver>.tar.gz`, then at `src/contrib/Archive/<pkg>/`; reads `Meta/archive.rds` for a name no longer current; writes `"Repositories": [{"Name", "URL"}]` into `renv.lock` with the URL's credentials removed, and each package's `"Repository"` by name; takes custom headers from `options(renv.download.headers = function(url) …)` | [V-doc] `available-packages.R`, `download.R`; [V-run] | R-CRAN-022, R-CRAN-023 |
| renv 1.3.1's `restore` of a version the index does not list asks `https://crandb.r-pkg.org/<pkg>/<ver>` for its description before it reads the archived file (`renv_graph_description_crandb`, called whatever `crandb.enabled` says), and goes on when that fails; a version the index lists it fetched from `Archive/<pkg>/` at once | [V-doc] renv's namespace; [V-run] CRAN-12: 60 s until R's timeout where the connection is dropped | R-CRAN-022, H-4613 |
| pak 0.11.2 reads `PACKAGES.gz` (then `PACKAGES`), never `.rds`, sends `User-Agent: R (4.6.2 …)` and `Accept-Encoding: deflate, gzip`, keeps an ETag per file and asks with `If-None-Match`; a repository URL with a user name and no password takes the password from a netrc file (`PKG_NETRC_PATH`, `NETRC`, `~/.netrc`) or the system keyring and sends Basic ("Found credentials for repo … (.netrc)") | [V-doc] pkgcache `metadata-cache.R`, `auth.R`; [V-run] | R-CRAN-022, Q-CRAN-35 |
| pak adds a repository `CRAN` of its own default host whenever `options(repos)` names none, adds Bioconductor's repositories unless `pkg.use_bioconductor` is `FALSE`, asks `<pkg.cran_metadata_url>src/contrib/METADATA2.gz` for the repository named `CRAN` (another host by default; a `404` is passed over), and updates its system-requirements database from a Git repository unless `pkg.sysreqs_db_update` is `FALSE` | [V-doc] pkgcache `metadata-cache.R`, `platform.R`, pkgdepends `sysreqs2.R`, `zzz-pkgdepends-config.R`; [V-run] with the metadata URL pointed at the stand-in | R-CRAN-023, Q-CRAN-35 |
| pkgcache of pak 0.11.2 fetches `https://github.com/r-lib/pkgcache/raw/HEAD/inst/bioc-sysreqs.dcf.gz` at every metadata update, whatever `pkg.use_bioconductor` and `pkg.sysreqs_db_update` say, and goes on when that fails; it joins `pkg.cran_metadata_url` and `src/contrib/METADATA2.gz` without a slash of its own | [V-doc] pkgcache `cmc__update_replica_pkgs`, `cran_metadata_url`; [V-run] CRAN-12: 19 s where the connection is dropped | Q-CRAN-35, Q-CRAN-95, H-4614 |
| pak's worker trusts the certificate authorities of the bundle pak ships (`curl-ca-bundle.crt`), not `CURL_CA_BUNDLE`; `options(async_http_cainfo = "<file>")`, which pak hands to its worker, names another | [V-doc] pak's `.onLoad`, `remote()`; [V-run] CRAN-12 | R-CRAN-022 |
| pak tried `src/contrib/Archive/<pkg>/<pkg>_<ver>.tar.gz` before `src/contrib/<pkg>_<ver>.tar.gz` for a current version and passed over the `404`; for `<pkg>@<ver>` it fetched the archived file, and its solver then refused with "dependency conflict" against the stand-in, cause not found | [V-run] | R-CRAN-009, R-CRAN-028 |
| R 4.6 packages may carry `SHA256` (lines `<sha256> <size> <path>` for every file but itself, `SHA256.sig` and `MD5`) and `SHA256.sig`, a detached OpenPGP signature of `SHA256` made by `gpg`; R checks the sums at install and the signature against `R_HOME/etc/keyrings/*.gpg` and `~/.R/keyrings/*.gpg`; `_R_INSTALL_REQUIRE_SIGNED_` asks for one; `R CMD build` and `R CMD INSTALL --build` sign on request | [V-doc] `sign.R`, `sha256.R`, `install.R`, `build.R`, `NEWS.Rd` | R-CRAN-027, Q-CRAN-34 |
| `R CMD INSTALL --build` writes `SHA256` by default and names the binary `<pkg>_<ver>_R_<R_PLATFORM>.tar.gz` on Linux, `<pkg>_<ver>.tgz` on macOS and, on Windows, `<pkg>_<ver>.zip` with `MD5`; `R CMD build --md5 --sha256` adds both to a source package; R installs a package whose sums fail and only leaves out its line "sums checked" | [V-doc] `install.R`, `build.R`; [V-run] `pkgfile/testdata/make.sh` | R-CRAN-004, Q-CRAN-46 |
| CRAN's `src/contrib`: `PACKAGES` 7,625,452 bytes, `PACKAGES.gz` 2,013,384, `PACKAGES.rds` 1,471,896, 26,159 entries, each with `MD5sum` and `Published`, 15 recommended packages a second time with `Path: 4.7.0/Recommended`; `Cache-Control: max-age=1800` with `ETag` and `Last-Modified`; `Meta/archive.rds` 5,885,881 bytes of gzip (38,150,453 inflated), a named list of 28,856 data frames of `file.info` columns whose row names are `<pkg>/<pkg>_<ver>.tar.gz`; archived files at `Archive/<pkg>/` | [V-live] `https://cloud.r-project.org/` | R-CRAN-015, R-CRAN-018 |
| CRAN's binary trees for R 4.6: `bin/windows/contrib/4.6` (`PACKAGES.gz` 1,404,903 bytes), `bin/macosx/sonoma-arm64/contrib/4.6` (3,303,883) and `bin/macosx/big-sur-x86_64/contrib/4.6` (3,085,899); `bin/macosx/big-sur-arm64/contrib/4.6` answers `404`; `bin/linux/` holds the distributions' builds of R itself, no package binaries | [V-live] | R-CRAN-002, Q-CRAN-30 |
| Bioconductor's `config.yaml`: release 3.24 for R 4.6, devel 3.25 for R 4.7; each version has the repositories `bioc`, `data/annotation`, `data/experiment`, `workflows` and `books`, with `src/contrib` and the Windows and macOS trees for its R; `packages/release/…` is an alias of the release; indexes `Cache-Control: public, max-age=30`, files `max-age=31536000, immutable`; no `Meta/archive.rds`; `3.24/bioc`'s `PACKAGES.gz` 249,123 bytes, 2,488 entries; R 4.6.2's own `repositories` file names `bioc`, `data/annotation` and `data/experiment` at the version for its R | [V-live]; [V-run] `R_HOME/etc/repositories` | Q-CRAN-23 |
| R-universe: one host per owner (`<owner>.r-universe.dev`, `cran.r-universe.dev`), the three forms with `max-age=60`, entries with `SHA256`, `Filesize` and `Path: <file>?sha256=<hex>&file=`; a file answers `302` to `https://r2.ropensci.org/<sha256>`; Linux binaries as roots of their own (`bin/linux/<build>/<x.y>/` with a `src/contrib` below); no `Meta/archive.rds` | [V-live] | Q-CRAN-19, Q-CRAN-23, Q-CRAN-30 |
| pak's own binary repository writes `File: ../../../../../linux-gnu/<arch>/<file>`, a file outside its directory | [V-run] the client image's build | Q-CRAN-19, H-4412 |
| CRAN's source tarballs carry `MD5`, no `SHA256` and no `SHA256.sig` (renv, remotes, pak, pkgcache and pkgdepends read) | [V-live] | Q-CRAN-34 |
| OSV's `ecosystems.txt` (49 ecosystems) names `CRAN`, not Bioconductor (`Bioconductor/all.zip` `404`); `CRAN/all.zip` is 11,944 bytes with 14 records `RSEC-…` of the R Consortium's advisory database (Apache-2.0) for 10 packages, each with `ECOSYSTEM` ranges, `versions` and the purl `pkg:cran/<name>` | [V-live] | R-CRAN-025, Q-CRAN-31 |
| endoflife.date has no product of R (`r` and `r-lang` answer `404`) | [V-live] | Q-CRAN-32 |

## The format

### R-CRAN-001 · The CRAN format and its descriptor
Priority: **P2** · Covers: PKG-CRAN-001

Status: **Built in part** (2026-12-21, package CRAN-4): the format and its local class, [format.go](../../../internal/formats/cran/format.go) (the descriptor,
`RawDeployer`, no runtime), [bastion.go](../../../internal/formats/cran/bastion.go) (the shape `text`) and [view.go](../../../internal/formats/cran/view.go) (R's order and its stored
key); kit `TestR_CRAN_001_Conformance`. Since package CRAN-6 the `ScreenPublisher` ([screen.go](../../../internal/formats/cran/screen.go))
and the package signature with its check ([signatures.go](../../../internal/formats/cran/signatures.go),
[Q-CRAN-61](#q-cran-61--the-signature-is-openpgp-over-the-content-r-sha256-not-a-scheme-of-its-own)). Since package CRAN-7 the remote
class, [remote.go](../../../internal/formats/cran/remote.go) (the probe path, the digests, `ChecksumAlwaysVerified`, the probe, the download unit) and
[presets.go](../../../internal/formats/cran/presets.go). Since package CRAN-9 the virtual class, [virtual.go](../../../internal/formats/cran/virtual.go) (the
`VirtualAdapter`) and [names.go](../../../internal/formats/cran/names.go) (the remote's `NameServer`). Since package CRAN-10 the view data, the
dependencies, the version lines, the ecosystem `CRAN` of the `VulnerabilityAdapter` and the exposure (R-CRAN-025, R-CRAN-026).

- **The format** `cran` (Q-CRAN-1): repositories of the classes `local`, `remote` and `virtual`, served at `/api/cran/<p>/<r>/`; every
  class is a repository root R may name in `repos` (Q-CRAN-2). The display name is **CRAN**; a title names the thing: "New CRAN
  repository".
- **The descriptor** declares: the OSV ecosystem `CRAN` (R-CRAN-025); the probe path `src/contrib/PACKAGES.gz` and the presets of
  R-CRAN-019; the digests a remote's file is checked against before it is stored (R-CRAN-017); a `RawDeployer` for the upload of
  R-CRAN-010 and R-CRAN-011 and a `ScreenPublisher` (R-CRAN-013); the package signature, scheme `openpgp` over the content `r-sha256`
  (R-CRAN-027, Q-CRAN-61); no runtime
  (Q-CRAN-32); the Bastion's error shape `text` (R-CRAN-007).
- **The package and its versions**: a package is an R package name; a version is R's version of it; a version has one source package
  and any number of binaries, each in its contrib directory (R-CRAN-002).

Acceptance criteria:

- Kit `TestR_CRAN_001_Conformance`: the descriptor, the three classes, every path of R-CRAN-002 answered in each class.

### R-CRAN-002 · The repository URL and the paths below it
Priority: **P2** · Covers: PKG-CRAN-002, PKG-CRAN-016

Status: **Built in part** (2026-12-21, package CRAN-4): every path classified, [paths.go](../../../internal/formats/cran/paths.go) (the grammar) and
[routes.go](../../../internal/formats/cran/routes.go) (the routes, of which the indexes and `Meta/archive.rds` are of the kind Computed,
[Q-CRAN-53](#q-cran-53--the-indexes-and-metaarchiverds-are-computed-routes)); a stored file answered at its path, a `PUT` below `<repo>` and at
`/files/`, the reindex `405`, the indexes, `Meta/archive.rds` and `Archive/` of a local (CRAN-5); tests `TestR_CRAN_002_Paths`,
`TestR_CRAN_002_FileNames` and the integration area `cranlocal`; a remote's file below a `Path` and every path of a remote (CRAN-7,
integration area `cranremote`).

| Path below `<repo>` | Method | Kind | Answer |
|---|---|---|---|
| `<dir>/PACKAGES`, `<dir>/PACKAGES.gz`, `<dir>/PACKAGES.rds` | `GET`, `HEAD` | Computed | The directory's index (R-CRAN-005) |
| `src/contrib/<pkg>_<ver>.tar.gz` | `GET`, `HEAD`; `PUT` | Download; Upload | A source package, every stored version (Q-CRAN-8); its upload (R-CRAN-010) |
| `src/contrib/Archive/<pkg>/<pkg>_<ver>.tar.gz` | `GET`, `HEAD` | Download | A source package that is not the newest of its name (R-CRAN-009) |
| `src/contrib/Meta/archive.rds` | `GET`, `HEAD` | Computed | The archived versions (R-CRAN-009) |
| `bin/windows/contrib/<x.y>/<file>`, `bin/macosx/contrib/<x.y>/<file>`, `bin/macosx/<build>/contrib/<x.y>/<file>`, `bin/<system>/<build>/contrib/<x.y>/<file>` | `GET`, `HEAD`; `PUT` | Download; Upload | A binary package; its upload (R-CRAN-011) |
| `src/contrib/<path>/<file>` | `GET`, `HEAD` | Download | A remote's file below a directory its upstream's `Path` names (R-CRAN-016) |

- **The grammar** (Q-CRAN-2): `<x.y>` is `[0-9]+\.[0-9]+`; `<system>` is `[a-z][a-z0-9]{0,31}` other than `windows`; `<build>` is
  `[a-z0-9][a-z0-9._-]{0,63}` and not `contrib`; `<file>` is one segment of at most 255 bytes without `/`, `\` or a control
  character. A path of another shape, `Meta/` but `archive.rds` and `PACKAGES` outside a contrib directory answer `404` in R-CRAN-007's
  form.
- **A query string** is ignored on every path; R-universe's index sends one with each file (R-CRAN-016).
- **A well-formed contrib directory answers an index** in a local and a virtual, empty when it holds nothing (Q-CRAN-10); a remote
  answers what its upstream answers (R-CRAN-015).
- **Binaries of Linux** (Q-CRAN-30): R 4.6's own layout `bin/<system>/<build>/contrib/<x.y>` is served in every class; a binary tree
  that is a repository root of its own (R-universe's `bin/linux/<build>/<x.y>/`) is a remote of that root. A service that chooses the
  bytes of one path by the client's `User-Agent` is not (H-4411).
- The raw path `/files/<p>/<r>/…` serves the stored files, and a `PUT` there at a package's path is the same upload as below `<repo>`
  (R-STOR-007, `RawDeployer`, as Conda's); a `PUT` of another path there answers R-CRAN-010's `422` or `404`.
- The recalculation of R-REPO-016 (PKG-CRAN-008) answers `405` for the format: every index is rendered from rows or from a stored
  upstream document (R-CRAN-008, R-CRAN-016).

Acceptance criteria:

- Unit (`cran`, `TestR_CRAN_002_Paths`): every path of the table classified, the boundaries of the grammar (`4.6`, `4.10`, `4`,
  `windows` as a system, `contrib` as a build, a file with `\`, 256 bytes), `Meta/current.rds` `404`.
- Integration (`cranlocal`): each kind answered once; the reindex `405`; a raw `PUT` at a package's path listed as an upload.

### R-CRAN-003 · Names and versions
Priority: **P2** · Covers: PKG-CRAN-002

Status: **Built** (2026-12-21, packages CRAN-1 and CRAN-4): [version.go](../../../internal/formats/cran/version/version.go) (the name rule,
the grammar, R's order, the sort key) and [deps.go](../../../internal/formats/cran/version/deps.go) (the dependency syntax, Q-CRAN-39),
held to R 4.6.2's answers of [testdata/make.R](../../../internal/formats/cran/version/testdata/make.R); one spelling per name in a local
repository ([Q-CRAN-50](#q-cran-50--a-names-spelling-is-held-by-a-row-of-the-name-in-lower-case-and-another-spelling-answers-409),
[store.go](../../../internal/formatdata/cran/store.go)), one version for two R holds equal ([upload.go](../../../internal/formats/cran/upload.go)), the key stored
through the view adapter ([view.go](../../../internal/formats/cran/view.go)); integration area `cranlocal`.

- **A name** matches R's `[[:alpha:]][[:alnum:].]*[[:alnum:]]` in ASCII, at most 128 bytes [I]; names are case-sensitive, as R reads
  them (`Matrix` and `matrix` are two packages) [V-doc]. R's classes take letters outside ASCII in a UTF-8 locale (`café` in R 4.6.2);
  Quader does not. A local repository takes one spelling per name ignoring case, so that two
  packages that differ only by case never meet in one directory of a case-insensitive file system. A reservation or an owner of one
  spelling decides who starts the others ([authorization.md](../authorization.md) R-AUTHZ-018 rule 1).
- **A version** matches R's `([0-9]+[.-]){1,}[0-9]+`, at most 64 bytes, each part at most 9 digits [I] (R takes a part up to 2^31-1 and
  prints a longer one as `NA`); versions compare as R 4.6.2's
  `package_version` does (Q-CRAN-4): part by part as numbers, `-` and `.` alike, missing parts as `0` [V-run: `1.2` equals `1.2.0`].
  Two versions R holds equal are one version (Q-CRAN-15). R has no pre-release: a development version is a fourth part by convention
  (`1.0.2.9000`), ordered as any other.
- **A dependency** is R's form: `<pkg>` or `<pkg> (<op> <ver>)` with `<op>` one of `>=`, `>`, `==`, `<=`, `<` and `!=`, entries
  separated by `,`, whitespace and line breaks free, also between an operator and its version as R's `R_version` filter reads it;
  `R (>= <ver>)` names the R version; a repeated name is a second condition that must hold as well; an empty entry is passed over
  [V-doc `tools:::.split_dependencies`; every operator in R 4.6.2's answers of the leaf's table]. Anything else is refused with its entry
  and byte (Q-CRAN-39, H-4491).
- **The stored sort key** of a version (R-API-029) is `versionkey`'s encoding of R's order.

Acceptance criteria:

- Unit (`cran/version`, `TestR_CRAN_003_RVersionOrder`, `TestR_CRAN_003_Dependencies`): R 4.6.2's answers of the run as a table
  (`1.0-2` = `1.0.2`, `01.2` = `1.2`, `1.2` = `1.2.0`, `1.0.10` > `1.0.2.9000`, `1` refused), the keys' order over the same table,
  every operator, a dependency list across lines, a malformed one refused with its position.

### R-CRAN-004 · A package file and its DESCRIPTION
Priority: **P2** · Covers: PKG-CRAN-004, PKG-CRAN-005, PKG-CRAN-011

Status: **Built** (2026-12-21, packages CRAN-1 and CRAN-3): the DESCRIPTION's DCF, [dcf.go](../../../internal/formats/cran/dcf/dcf.go) (R's
rules of `dcf.c`, the bounds and the refusals of Q-CRAN-3 and Q-CRAN-38), held to R 4.6.2's `read.dcf` over the cases of
[testdata/make.R](../../../internal/formats/cran/dcf/testdata/make.R); the package file, [pkgfile/](../../../internal/formats/cran/pkgfile/)
(the archive, the encodings, `Built`, `SHA256` and `MD5`; Q-CRAN-46, Q-CRAN-47), held to the files R 4.6.2's own tools made
([testdata/make.sh](../../../internal/formats/cran/pkgfile/testdata/make.sh)). The match of `Package`, `Version` and `Built` with the file's
name and path is R-CRAN-010's and R-CRAN-011's (CRAN-4).

A package file is read in a stream through the untrusted readers (R-ARCH-028), never extracted (Q-CRAN-5): a tar is read as it arrives, a
zip from its spool. Every member is digested as it passes and kept nowhere; only the DESCRIPTION, `SHA256`, `SHA256.sig` and `MD5` are
held, each within its bound. The pass has bounds of its own: 100,000 members and 2 GiB inflated (Q-CRAN-46); a tar is held to 100:1 as a whole, beyond 64 MiB
(Q-ARCH-219290). The lines of `SHA256` and
`MD5` are counted before the file is taken apart (R-ARCH-028).

| Kind | Archive | Read |
|---|---|---|
| Source | `.tar.gz` | `<pkg>/DESCRIPTION`; `<pkg>/SHA256`, `<pkg>/SHA256.sig` and `<pkg>/MD5` where present |
| Windows binary | `.zip` | the same, below `<pkg>/` |
| macOS binary | `.tgz` | the same |
| R 4.6 binary | `.tar.gz`, `.tar.xz`, `.tar.bz2`, `.tar.zst`, `.tar.zstd` | the same |

- **The top directory** is the package's name, the one directory every member lies below; another member at the top, a name that is not a
  clean relative path or holds a backslash, a link, a name used twice, an extension header before an entry (a PAX header or a GNU long name,
  [Q-ARCH-48930](../architecture.md#q-arch-48930--a-pax-header-is-refused-in-the-forms-that-readers-of-a-tar-do-not-read-alike)), or a second spelling of `<pkg>/DESCRIPTION`
  (`description`, Q-ARCH-1586) refuse the file, naming the member. So a path must fit a plain tar header: a file whose path needs an
  extension header is answered `422 cran_invalid_package`.
- **The DESCRIPTION** is read by R's DCF rules (Q-CRAN-3) within the bounds Debian's paragraphs have ([debian.md](debian.md)
  R-DEB-034: at most 512 fields, 1 MiB a field), and 1 MiB in all; a field repeated, a name outside printable ASCII or with white space
  or `:`, a line neither a field nor a continuation, a field that ends with " .", a control character refuse it with the field's name and
  line (Q-CRAN-38, H-4490). R's comments, CR line ends and folding are read as R reads them; `Description`, `Authors@R`, `Author`,
  `Built` and `Packaged` keep their white space, as `tools:::.read_description` keeps it.
- **The encoding** (Q-CRAN-17, Q-CRAN-47): every value is kept as UTF-8. `UTF-8` and no `Encoding` are read as UTF-8, `latin1` as
  Windows-1252, `latin2` as ISO-8859-2 (the names compared without regard to case, `utf8`, `ISO-8859-1` and `ISO-8859-2` alike); bytes that
  are no character of the encoding, a C1 control character and any other encoding refuse the file, naming the field. The index and the
  screens therefore show a byte from 0x80 to 0x9F of a `latin1` value as Windows-1252's character (0x92 as `’`), where R on Linux reads a
  control character [I].
- **What must hold**: `Package` is a name and `Version` a version of R-CRAN-003, `Package` the top directory; a `.zip`, `.tgz`, `.tar.xz`,
  `.tar.bz2` or `.tar.zst` is a binary and carries `Built` of R's form (Q-CRAN-14): `R <x.y[.z]>; <platform>; <date>; <OS type>`, the
  platform empty or a triplet, the OS type `unix` or `windows`; a date R would not read is kept as text, as R passes it over.
- **What is kept** (Q-CRAN-5): every field as written, for the index (R-CRAN-005) and the screens (R-CRAN-024): `Title`,
  `Description`, `Author`, `Maintainer`, `License`, `URL`, `BugReports`, `Depends`, `Imports`, `LinkingTo`, `Suggests`, `Enhances`,
  `SystemRequirements`, `NeedsCompilation`, `Packaged`, `Built`, `Date/Publication`, `Repository`. `Authors@R` is R code and is kept as
  text, never evaluated: a built package's `Author` and `Maintainer` are what `R CMD build` derived from it [V-run]; a
  package file made by hand with `Authors@R` alone shows no authors. `SHA256` and `SHA256.sig` are kept as read for the signature check
  (R-CRAN-027).
- **The sums** where present (Q-CRAN-46): every line of `SHA256` (`<sha256> <size> <path>`) and of `MD5` (`<md5> *<path>`) is checked
  against the member it names; a member missing, another size or another sum, a file `SHA256` does not name, and a `SHA256.sig` without
  `SHA256` refuse the file as damaged. A hidden file is outside both, as R's `dir()` lists
  none: the package is taken, and a signature over `SHA256` does not verify it (R-CRAN-027).

```mermaid
flowchart LR
  f["package file<br/>.tar.gz .tgz .zip .tar.xz …"] --> u["untrusted reader<br/>100,000 members, 2 GiB"]
  u -->|"every member"| d["SHA-256, MD5, size"]
  u -->|"DESCRIPTION, SHA256,<br/>SHA256.sig, MD5"| k["held in memory"]
  k --> p["dcf.Parse → UTF-8<br/>Package, Version, Built"]
  d & k --> s["SHA256 and MD5<br/>held to the members"]
  p & s --> r["pkgfile.Package<br/>or *pkgfile.Error: rule, member"]
```

Acceptance criteria:

- Unit (`cran/pkgfile`, `TestR_CRAN_004_EachKind`): a source package, a Windows zip, a macOS tgz and R 4.6 binaries as `.tar.xz` and
  `.tar.zst` built in the test, each under 2 KB. `TestR_CRAN_004_FilesOfRsOwnTools`: `tinydep` as R 4.6.2's `R CMD build --md5 --sha256`
  and `R CMD INSTALL --build` made it, with `Authors@R` and `Config/testthat/edition`. `TestR_CRAN_004_Encodings`: a latin1 `Title`, latin2,
  UTF-8, each refusal. `TestR_CRAN_004_Refusals`: each refusal with its rule and member, a wrong sum. Unit (`cran/dcf`): R's rules of the
  table above, the bounds.

### R-CRAN-005 · The index in three forms
Priority: **P2** · Covers: PKG-CRAN-007, PKG-CRAN-016

Status: **Built** (2026-12-21, packages CRAN-1, CRAN-2 and CRAN-5): the leaf's renderer, [dcf/render.go](../../../internal/formats/cran/dcf/render.go),
whose bytes R 4.6.2 read back field for field; the writer of the `.rds` form, `Matrix` and `Write` of
[write.go](../../../internal/formats/cran/rds/write.go), unit `TestR_CRAN_005_MatrixRDS`; the entries and the three forms of a local
directory, [render.go](../../../internal/formats/cran/render.go), with their headers, [index.go](../../../internal/formats/cran/index.go)
([Q-CRAN-56](#q-cran-56--an-entry-holds-rs-standard-fields-as-write_packages-writes-them-the-license-as-written),
[Q-CRAN-59](#q-cran-59--an-entry-whose-value-would-not-read-back-is-left-out-of-every-form)); unit `TestR_CRAN_005_ThreeForms` against
the matrices R 4.6.2 wrote ([testdata/make.R](../../../internal/formats/cran/testdata/make.R)), integration area `cranlocal`. Since
package CRAN-6 a source package without `NeedsCompilation` gets it at the upload, `descriptionJSON` of
[upload.go](../../../internal/formats/cran/upload.go)
([Q-CRAN-60](#q-cran-60--a-source-package-without-needscompilation-gets-it-from-its-src-directory)); unit
`TestR_CRAN_005_NeedsCompilationDerived`. A remote's served index is R-CRAN-016's (CRAN-7).

Each contrib directory's index is rendered from one parsed form into three files that never disagree (Q-CRAN-6):

| File | Form | `Content-Type` |
|---|---|---|
| `PACKAGES` | DCF, one record per entry, a blank line between records, fields in the order of R's standard fields then the rest by name | `text/plain; charset=utf-8` |
| `PACKAGES.gz` | the same bytes, gzip | `application/gzip` |
| `PACKAGES.rds` | an RDS stream of version 3 in XDR, gzip-compressed: a character matrix with the entries as rows and the entry's fields as columns, `NA` where an entry has no such field, the package names as row names | `application/octet-stream` |

- **An entry** of a local is the newest version of a name in the directory (Q-CRAN-8) with the fields R 4.6.2's
  `write_PACKAGES` writes, in its order, read from the DESCRIPTION, then by name the fields Quader adds: `File` for every binary (as
  `write_PACKAGES` adds it), `Published` (the commit's time in UTC, `YYYY-MM-DD hh:mm:ss UTC`, as CRAN writes it [V-live]) and `SHA256`
  ([Q-CRAN-56](#q-cran-56--an-entry-holds-rs-standard-fields-as-write_packages-writes-them-the-license-as-written)):

  | Directory | Columns, in order |
  |---|---|
  | `src/contrib` | `Package`, `Version`, `Priority`, `Depends`, `Imports`, `LinkingTo`, `Suggests`, `Enhances`, `License`, `License_is_FOSS`, `License_restricts_use`, `OS_type`, `Archs`, `MD5sum`, `NeedsCompilation`, `Published`, `SHA256` |
  | a binary tree | the same to `MD5sum`, then `Built`, `File`, `Published`, `SHA256` |

  Every column is in the matrix, `NA` where the entry has none, as in R's; `PACKAGES` leaves an `NA` out. An empty value is `NA`, as
  `write_PACKAGES` makes it. A source package whose DESCRIPTION has no `NeedsCompilation` (one made without `R CMD build`) gets it at
  the upload, `yes` where the archive holds `src/` and `no` otherwise, as `write_PACKAGES` derives it (Q-CRAN-60). The entries are ordered
  by name, byte by byte.
- **The newest version alone** stands in the index, as on CRAN (Q-CRAN-8). Where it asks for a newer R (`Depends: R (>= 4.6)`), an older
  R finds the name not available although an older stored version would fit; that version is installed by its number
  (`remotes::install_version`, `renv::install("<pkg>@<ver>")`).
- **`License` is written as the DESCRIPTION has it** (Q-CRAN-56): where R's license database cannot standardize it, `write_PACKAGES`
  writes `NA` and Quader the text, which a `license/FOSS` filter reads as any license R cannot analyse [I].
- **Rendered from parsed fields**: no byte of a DESCRIPTION or an upstream index reaches an index but through the leaf's renderer, which
  writes a value's lines as continuation lines and refuses a field name or a value it would not read back (Q-CRAN-38).
- **The headers**: an `ETag` of the index's revision (R-CRAN-008) or of the stored document and the caller's view (R-CRAN-016), `304` to
  `If-None-Match` (pak sends it [V-doc]); `Last-Modified` of the revision, none on a list made for one request (R-CRAN-008); `Cache-Control`
  as R-CRAN-008 says.

Acceptance criteria:

- Unit (`cran`, `TestR_CRAN_005_ThreeForms`): package files read as the upload reads them and rendered three times, the plain form equal to
  the inflated `.gz` and read back field for field; the `.rds` equal byte for byte, before compression, to the matrix R 4.6.2's
  `tools::write_PACKAGES` wrote for the same files with `Published` and `SHA256` added (the fixtures made once by `testdata/make.R` with the
  pinned image, not in CI): the sources with an older version left out, a field with a line break, an empty field and `NA`; a macOS
  directory with `Built` and `File`; the empty index. A latin1 DESCRIPTION reaches every form as UTF-8; an entry the leaf's renderer
  refuses is in no form; a name the caller may not see is absent.
- Unit (`cran/rds`, `TestR_CRAN_005_MatrixRDS`): the writer's matrix equal byte for byte, before compression, to the `PACKAGES.rds`
  R 4.6.2's `tools::write_PACKAGES` wrote for two packages (a line break, `NA`, a UTF-8 `Title`) and to its matrix of no rows.
- e2e (`cran`): R reads Quader's `PACKAGES.rds` (R-CRAN-028's case 1).

### R-CRAN-006 · Credentials and anonymous callers
Priority: **P2** · Covers: PKG-CRAN-003

Status: **Built** (2026-12-21, package CRAN-4): the platform's credentials and the challenge of [errors.go](../../../internal/formats/cran/errors.go); tests
`TestR_CRAN_006_Challenge` and the integration area `cranlocal` (Basic with any user, Bearer, the challenge on an index and on a file, a
public repository read anonymously, an upload without `deploy` `403`).

- **Every path reads Basic and Bearer** (R-AUTH-001): `Authorization: Basic base64(<any user>:<token>)` as R, renv, remotes and pak
  send it from a netrc file or a URL, and `Authorization: Bearer <token>` as `install.packages(…, headers = …)` sends it (Q-CRAN-11).
  The user name is ignored.
- **The setup writes no credential into a URL** (R-CRAN-023): R, remotes and renv print a URL with its credentials in their progress
  lines [V-run], and renv drops them from `renv.lock` but not from its output [V-run]. A URL with credentials is still accepted: the
  client sends them as Basic (H-4418).
- **Anonymous callers**: a caller without a credential who may not read the repository is answered `401` with
  `WWW-Authenticate: Basic realm="quader"` on every path, the index included (R-AUTH-002); R tries the three forms and says
  "HTTP status was '401 Unauthorized'" [V-run]. A public repository answers its indexes and files without one; an upload always needs
  `deploy`.
- **A redirect to another host** carries no credential from any of the four clients [V-run: R, remotes, renv on libcurl; I: pak]:
  a signed link of the object store (R-STOR-014, R-STOR-072) is the way a file leaves the origin.

Acceptance criteria:

- Integration (`cranlocal`, the requests as R 4.6.2, renv, remotes and pak sent them [V-run]): Basic with any user, Bearer, anonymous
  `401` with the challenge on `PACKAGES.rds` and on a file, a public repository read anonymously, an upload without `deploy` `403`.

### R-CRAN-007 · Errors
Priority: **P2** · Covers: quader-only

Status: **Built** (2026-12-21, package CRAN-4): [errors.go](../../../internal/formats/cran/errors.go) and [place.go](../../../internal/formats/cran/place.go) (the path a file belongs at);
tests `TestR_CRAN_007_Sentences` and the integration area `cranlocal`. The line carries the code before the sentence, a missing path
answers the sentence of every missing resource, and a raw deploy at `/files/` refuses in Quader's problem document
([Q-CRAN-51](#q-cran-51--a-refusals-line-carries-its-code-and-a-missing-path-answers-as-every-missing-resource)). The `502` of an upstream
comes with the remote (CRAN-7).

- **One sentence of plain text** (Q-CRAN-12): every refusal of the format answers `text/plain; charset=utf-8` with one English sentence
  that names the package, the version or the path and what to do ("acmehello 1.0.0 is already in cran-local with other content; upload
  a new version."). R shows only the status line and curl shows the body with `--fail-with-body`; the screen's upload shows the sentence.
- **Statuses**: `404` for a path R-CRAN-002 does not serve or a package that is not there; `401` and `403` by R-AUTH-002; `405` for a
  method a path does not take; `409` for a version that exists with other bytes (R-CRAN-012); `413` for a file above the repository's
  bound; `422` for a file whose content refuses it (R-CRAN-004, R-CRAN-010, R-CRAN-011), with the path it belongs at where there is one;
  `502` for an upstream that failed (R-REPO-029).
- The Bastion answers in its shape `text` (R-CRAN-027).

Acceptance criteria:

- Unit (`cran`, `TestR_CRAN_007_Sentences`): each refusal's status and sentence. Integration (`cranlocal`): `404`, `405`, `409`, `422`
  with the path.

## The local class

### R-CRAN-008 · The index of a local repository
Priority: **P2** · Covers: PKG-CRAN-007, PKG-CRAN-008

Status: **Built** (2026-12-21, package CRAN-5): [index.go](../../../internal/formats/cran/index.go) (the answer, the rendition cache, the
revision raised by a removal and a restore), [render.go](../../../internal/formats/cran/render.go), [filter.go](../../../internal/formats/cran/filter.go)
(the caller's view), the statements `CranDirectoryRevision` and `CranDirectoryFiles` of
[queries/cran.sql](../../../internal/meta/postgres/queries/cran.sql); integration area `cranlocal`
(`TestR_CRAN_005_R_CRAN_008_R_CRAN_009_TheLocalsReads`). The rows of a removed file and its version are R-CRAN-014's (CRAN-6). A list
kept per read set (2026-12-29, package GAP-54): unit `TestR_CRAN_008_AFilteredListIsKeptPerReadSet`.

```mermaid
flowchart LR
  rq["GET &lt;dir&gt;/PACKAGES.rds"] --> v{"the caller's read<br/>(filter.go)"}
  v -- "every name,<br/>or a read set" --> rev["the directory's revision<br/>(one indexed query)"]
  rev --> e{"If-None-Match<br/>= ETag of the key?"}
  e -- "yes" --> nm["304"]
  e -- "no" --> c["the rendition cache:<br/>rendered once per key and replica"]
  v -- "by name, no read set" --> r["rendered at the request,<br/>ETag of the body"]
  c & r --> rows[("cran_files of the directory<br/>whose items are live")]
```

- **Rendered from rows at the request** (Q-CRAN-7), read-your-writes (R-ARCH-012): an upload, a delete, a restore, a copy or a move
  that commits is in the next index any replica answers; nothing runs after the commit and nothing waits about 30 seconds as the
  catalogue's entry describes. An index lists the files whose items are live in the repository: a file in the trash or removed for good
  is in none ([Q-CRAN-58](#q-cran-58--a-removal-reaches-the-lists-through-the-items-and-the-directorys-revision)).
- **A revision per directory**: each contrib directory of a repository has a row with a revision raised in the transaction of every
  change of the directory: a commit, a removal and a restore of a file in it. The three forms are rendered under that revision and kept
  in the rendition cache (`cache.rendition_bytes`, R-ARCH-018), keyed by the repository, the path, the revision, the endpoint and its
  exposure, the caller's read set, the repository's `serving_version` and the rendering's version; the `ETag` is a hash of that key.
- **The caller's view**: an index lists only the names the caller may read (R-AUTHZ-005, R-AUTHZ-009). A caller who reads every package
  gets the cached rendition; the callers of one read set share a rendition of the names they read ([Q-CRAN-21610](#q-cran-21610--a-filtered-list-is-kept-under-the-callers-read-set)).
  A caller without a read set is served an index rendered at the request, never cached, whose `ETag` is a hash of its bytes (H-4537) and which
  has no `Last-Modified` ([Q-EP-34700](../endpoints.md#q-ep-34700--a-validator-follows-what-the-caller-is-shown-or-the-state-of-its-source-by-where-the-document-is-made)).
  A caller who reads no package hears what the read of the path says: the challenge, or `404`.
  `Classify` marks the indexes and `Meta/archive.rds` `NameFiltered`, so the resolution explanation and a virtual repository's plan decide
  a caller's read of them anywhere in the repository (Q-AUTHZ-456).
- **The shared cache**: a list says `public, max-age=60` when the repository is readable without a credential, the caller sent none, the
  merge is whole and the list is not cut to what a remote stores; every other answer says `no-cache`
  ([Q-PUB-59100](pub.md#q-pub-59100--a-shared-cache-keeps-the-list-every-caller-without-a-credential-gets)). It holds for every class.
- **Nothing to recalculate** (PKG-CRAN-008): R-REPO-016 answers `405` for the format.
- **The storage layout**: each file is stored once at its upload path (`src/contrib/<file>`, `<binary dir>/<file>`); `Archive/` is an
  address of the same item, never a copy (R-CRAN-009).

Acceptance criteria:

- Integration (`cranlocal`): the three forms byte for byte after two uploads of a name and a binary; `304` on a second read; a name the
  caller may not read left out; an empty `bin/windows/contrib/4.6` answered with an empty index; an upload then a read on another
  replica's handler without a wait.
- Unit (`cran`, `TestR_CRAN_008_ASharedCacheKeepsTheListOfEveryCallerWithoutACredential`): the `Cache-Control` of an index in its three
  forms and of `Meta/archive.rds`, and of their `304`, of a remote and of a virtual, to a caller without and with a credential, to one who
  may not fill, and with a member missing.

### R-CRAN-009 · Archived versions: `Archive/` and `Meta/archive.rds`
Priority: **P2** · Covers: PKG-CRAN-009

Status: **Built** (2026-12-21, packages CRAN-2 and CRAN-5): the writer of `Meta/archive.rds`, `Archive` and `Write` of
[write.go](../../../internal/formats/cran/rds/write.go), unit `TestR_CRAN_009_ArchiveRDS`; the file rendered from rows and `Archive/`,
[archive.go](../../../internal/formats/cran/archive.go), unit `TestR_CRAN_009_ArchiveFromRows`, integration area `cranlocal`. A remote's
archive is R-CRAN-018's (CRAN-7).

- **The standard location, always** (Q-CRAN-8): a source version that is not the newest of its name is served at
  `src/contrib/Archive/<pkg>/<pkg>_<ver>.tar.gz` as CRAN lays it out, and stays at `src/contrib/<pkg>_<ver>.tar.gz` as well, so that a
  client whose index is up to an hour old (R's session cache [V-doc]) still finds the file its index names. There is no switch and no
  move (PKG-CRAN-009, PKG-CRAN-010): Quader never kept archives anywhere else.
- **`src/contrib/Meta/archive.rds`** (Q-CRAN-9): an RDS stream of version 3, gzip, as CRAN's: a list named by package, each a data
  frame of the name's archived source versions ordered by time, oldest first, with the row names `<pkg>/<pkg>_<ver>.tar.gz` and the
  columns `size` (double), `isdir` (logical), `mode` (`octmode`, `0644`), `mtime`, `ctime` and `atime` (`POSIXct` in UTC, the upload's
  time). The columns `uid`, `gid`, `uname` and `grname` of CRAN's file are left out: remotes, renv and pak read the row names, their
  order and `mtime` alone [V-doc].
- **Binaries are not archived**: a binary's older versions stay at their path, and only the newest of a name is in its directory's index,
  as CRAN keeps it.
- **`Archive/<pkg>/<file>`** answers the stored file of a version that is not the newest of its name, read as the file at
  `src/contrib/<file>`; the newest version, a file the repository does not hold and a `<pkg>` that is not the file's name answer `404`.
- Rendered from rows under the revision of `src/contrib`, with the caller's view, as R-CRAN-008; the names in order byte by byte, a name
  with one version left out, a directory without an archived version the empty named list.

Acceptance criteria:

- Unit (`cran/rds`, `TestR_CRAN_009_ArchiveRDS`): the list equal before compression to the fixture R 4.6.2 wrote from `file.info` of three
  files of two packages (`testdata/make.R`), and the empty list to R's empty named list.
- Integration (`cranlocal`): three versions of a name: the newest in the index, two in `archive.rds` oldest first, each at both paths; a
  delete of the newest brings the second back into the index.
- e2e (`cran`): remotes 2.5.0 installs an archived version through Quader's `archive.rds` (R-CRAN-028's case 2).

### R-CRAN-010 · Uploading a source package
Priority: **P2** · Covers: PKG-CRAN-004

Status: **Built** (2026-12-21, package CRAN-4): [upload.go](../../../internal/formats/cran/upload.go) (the spool, the read, the checks, the commit), the commit's
rows in [hooks.go](../../../internal/formats/cran/hooks.go) and [store.go](../../../internal/formatdata/cran/store.go); integration area `cranlocal`. The answer's
sentence names the path: "acmehello 1.0.0 is in cran-local at src/contrib/acmehello_1.0.0.tar.gz."

CRAN has no upload protocol; Quader takes a `PUT` of the file at the path R reads it from (Q-CRAN-13):

```shell
curl --fail-with-body --netrc -T acmehello_1.0.0.tar.gz "https://quader.example.com/api/cran/acme/cran-local/src/contrib/"
```

- **The path** is `src/contrib/<pkg>_<ver>.tar.gz` with the DESCRIPTION's `Package` and `Version`; curl appends the file's name to a URL
  that ends with `/` [V-doc: curl's `-T`]. Another path below `src/contrib/` (a subdirectory, `Archive/`, a name or a version that is not
  the file's) answers `422` with the path the file belongs at; a path outside R-CRAN-002's grammar `404`.
- **The request** streams into the spool (`Ingestor.Spool`, `Content-Length` stated or chunked); above the repository's bound `413`
  before more is read; then R-CRAN-004's read, `deploy` on the name (patterns, claims, R-REPO-048's shadowing check on a name's first
  upload), R-CRAN-012's once-rule and the quota; then the commit. A success answers `201` with the file's path and the sentence "acmehello
  1.0.0 is in cran-local." The malware gate and the receipt run on the committed file as on every format's (R-MAL-013, R-SIG-044).
- **No deploy route of its own**: the catalogue's "format deploy operation" (`POST` with parameters) is the same `PUT`, below `<repo>` or
  at Quader's raw deploy `/files/<p>/<r>/src/contrib/<file>` (R-STOR-007: the format is a `RawDeployer`); the screen's upload of
  R-CRAN-013 takes the file and finds the path itself.

Acceptance criteria:

- Integration (`cranlocal`, `curl -T` as the setup writes it, files under 1 KB built in the test): an upload listed at once; a wrong
  version in the path `422` with the right one; `Archive/` refused; a name that only differs by case from a stored one refused; `413`
  by a declared length.

### R-CRAN-011 · Uploading a binary package
Priority: **P2** · Covers: PKG-CRAN-005

Status: **Built** (2026-12-21, package CRAN-4): [place.go](../../../internal/formats/cran/place.go) (the directory held to `Built`); test
`TestR_CRAN_007_Sentences` and the integration area `cranlocal`. The index's `Built` and `File` come with the index (CRAN-5).

- **The path** is the binary's directory and its file name: `bin/windows/contrib/<x.y>/<pkg>_<ver>.zip`,
  `bin/macosx[/<build>]/contrib/<x.y>/<pkg>_<ver>.tgz`, `bin/<system>/<build>/contrib/<x.y>/<file>` with any file name R 4.6 writes
  (`<pkg>_<ver>_R_<system>-<build>.tar.xz` [V-run]) whose `<pkg>_<ver>` prefix is the DESCRIPTION's.
- **The directory must agree with `Built`** (Q-CRAN-14): `<x.y>` is `Built`'s R version's major and minor; the OS type is `windows` below
  `bin/windows/` and `unix` elsewhere; where `Built` names a platform, it names `mingw32` or `w64` below `bin/windows/`, `apple-darwin`
  below `bin/macosx/`, and the architecture of a `<build>` that ends in `arm64`, `aarch64` or `x86_64`. A disagreement answers `422`
  with the sentence that names both ("acmehello 1.0.0 was built for R 4.5; upload it below contrib/4.5."). A source package below
  `bin/` and a binary below `src/contrib/` are refused the same way. A `Built` without a platform (a package without compiled code) is
  taken in any directory for its archive, its R version and its OS type.
- Everything else as R-CRAN-010.

Acceptance criteria:

- Integration (`cranlocal`): a Windows zip, a macOS tgz and an R 4.6 `.tar.xz` uploaded and indexed with `Built` (and `File` for the
  last); a binary for R 4.5 below `4.6` refused; a source package below `bin/` refused.

### R-CRAN-012 · A version is uploaded once
Priority: **P2** · Covers: PKG-CRAN-004, PKG-CRAN-005

Status: **Built** (2026-12-21, packages CRAN-4 and CRAN-6): [upload.go](../../../internal/formats/cran/upload.go) and [hooks.go](../../../internal/formats/cran/hooks.go), a row per file with its
version as R orders it (`version_canon` of `cran_files`); a delete for good removes the row and frees the version, a file in the trash
answers `409` naming the trash ([delete.go](../../../internal/formats/cran/delete.go),
[Q-CRAN-64](#q-cran-64--a-version-goes-with-its-last-live-file)); integration area `cranlocal` (the repeat, the `409`, `1.0-2` after
`1.0.2`, one version for `4.5` and `4.6`, other bytes after a delete for good).

- A file, once uploaded, keeps its bytes (Q-CRAN-15): the same bytes again (the same SHA-256) answer as a first upload, so a retried CI
  step passes; other bytes `409` with R-CRAN-007's sentence. A version R holds equal to a stored one (`1.0-2` and `1.0.2`) is the same
  version: its upload is the same bytes or `409`.
- A binary's version is once per directory: the same version may be uploaded for each R minor version and platform.
- After a delete (R-CRAN-014) the same version may return with any bytes; renv records no digest of a package [V-doc], so no tombstone
  is kept.

Acceptance criteria:

- Integration (`cranlocal`): the repeat, the `409`, `1.0-2` after `1.0.2`, the same version for `4.5` and `4.6`, a delete and other bytes
  after it.

### R-CRAN-013 · The screen's upload
Priority: **P2** · Covers: PKG-CRAN-004, PKG-CRAN-005

Status: **Built** (2026-12-21, package CRAN-6): [screen.go](../../../internal/formats/cran/screen.go) names `/files/`; **Upload package**
opens the dialog **Upload R package**, which reads the file's `DESCRIPTION` in the browser and proposes the path
([Q-CRAN-62](#q-cran-62--the-screen-reads-the-description-in-the-browser-and-proposes-the-path)),
`cran-upload-dialog.ts` and `cran-api.ts` of `web/src/app/`, rendered as `repository-cran-upload`; integration `TestR_CRAN_013_R_CRAN_014_TheScreensUploadDeleteRestoreCopyAndMove`.
The package's other screens are CRAN-11's.

- **The screen's upload** (`ScreenPublisher`, Q-CRAN-16; relative to `/files/`, where the screen appends the path) takes a package file,
  reads it (R-CRAN-004) and proposes its path: a source package `src/contrib/<file>`; a binary by its `Built` and its archive (`.zip`
  below `bin/windows/contrib/<x.y>`; `.tgz` below `bin/macosx/<build>/contrib/<x.y>` with `<build>` chosen from the builds R uses for
  that minor version (`big-sur-x86_64`, `big-sur-arm64`, `sonoma-arm64`) or typed; an R 4.6 binary below
  `bin/<system>/<build>/contrib/<x.y>`, the system, `linux` until it is changed, and the build typed). The path is shown before the upload
  and can only be changed where `Built` leaves it open; the upload then runs R-CRAN-010's or R-CRAN-011's checks. An R 4.6 binary in
  `.tar.xz`, `.tar.bz2`, `.tar.zst` or `.tar.zstd` is not read in the browser (Q-CRAN-62): its file name names the package, and the R
  version is typed too. The upload's `422` names the directory that fits a wrong R version, and refuses an architecture `Built` contradicts
  (R-CRAN-011); another system or build that is typed wrong is not noticed, and the file is stored there.
- A file that is not a package file is refused with the sentence of its first failed check.

Acceptance criteria:

- Integration (`cranlocal`): the proposal for each kind of R-CRAN-004; an upload through the screen's route indexed at once.

### R-CRAN-014 · Deleting, restoring, copying and moving
Priority: **P2** · Covers: PKG-CRAN-007

Status: **Built** (2026-12-21, package CRAN-6): [delete.go](../../../internal/formats/cran/delete.go) (`LockRemoval`, `OnItemsRemoved`,
`OnItemsRestored`) and [copy.go](../../../internal/formats/cran/copy.go) (`OnItemsCopied`,
[Q-CRAN-63](#q-cran-63--a-copy-takes-a-version-whole-decided-as-an-upload-decides)); kit `TestR_CRAN_001_Conformance` (check 9 with a
delete, a trash and a restore, check 31), integration `TestR_CRAN_013_R_CRAN_014_TheScreensUploadDeleteRestoreCopyAndMove`.

```mermaid
flowchart LR
  D["delete or trash of files"] --> L["LockRemoval: the names' locks"]
  L --> R["OnItemsRemoved: rows trashed or removed"]
  R --> V["the version trashed or removed with its last live file"]
  V --> X["each directory's revision raised"]
  T["restore"] --> RL["OnItemsRestored: rows live, revisions raised"]
  C["copy or move of a version"] --> CP["OnItemsCopied: the upload's checks per file, rows and revisions in the target"]
```

- A version's delete removes the file and its row; the next index leaves it out, and the next older version becomes the newest
  (R-CRAN-008). A package's delete removes every file of the name in every directory.
- The trash can restores the file and its row (R-STOR-022, `ItemsRestorer`); a copy or a move to another local CRAN repository carries
  the row and its directory and is refused where the target holds the version with other bytes (`RemovalLocker` keeps a delete and a
  commit of one version apart).
- Each of them raises the directory's revision in its transaction, so the index of PKG-CRAN-007 follows at once.
- A copy, a move, a restore or a removal of several packages holds all their package rows before it raises the first revision
  (`PackagesLocker`, [storage.md](../storage.md#q-stor-60750--an-act-of-several-packages-takes-all-their-package-rows-before-its-first-unit) Q-STOR-60750).
  Two moves in opposite directions between the same two repositories are ended by the database and run again (R-ARCH-019). A remote is
  left out: its fill holds a file's row when it asks for the package row.

Acceptance criteria:

- Integration (`cranlocal`): delete, restore, a copy, a move, a copy refused by other bytes in the target, each followed by the index.

## The remote class

### R-CRAN-015 · A remote reads its upstream's indexes and files
Priority: **P2** · Covers: PKG-CRAN-012

Status: **Built** (2026-12-21, package CRAN-7): [remote.go](../../../internal/formats/cran/remote.go) (the adapter: the request, the document's bounds, the
digests), [upstream.go](../../../internal/formats/cran/upstream.go) (the bounded reader of an index and of `archive.rds`, `PACKAGES.gz` else `PACKAGES`),
[served.go](../../../internal/formats/cran/served.go) (the answers), [fill.go](../../../internal/formats/cran/fill.go) (the stored file's DESCRIPTION and its rows), the purger
`cran-remote` of [fixup/cran.go](../../../internal/backup/fixup/cran.go) with
[remote_purge.go](../../../internal/formatdata/cran/remote_purge.go); the counting stub [test/cranstub](../../../test/cranstub/stub.go),
the integration area [cranremote](../../../test/integration/cranremote/remote_test.go), unit `TestR_BAK_008_TheFormatsRegisterTheirPurgers`.
A file is stored once at the directory it belongs to, whichever address was asked
([Q-CRAN-65](#q-cran-65--a-remote-stores-a-file-once-at-its-directory-whichever-address-asked-for-it)); the index's bounds on its fields
([Q-CRAN-68](#q-cran-68--an-upstream-index-is-bounded-by-its-field-names-and-its-cells-too)). Proven once against CRAN [V-run 2026-12-21]:
R 4.6.2 of the pinned `r-base` read 26,133 entries with `available.packages()` and installed `here` 1.0.2 with `rprojroot` 2.1.2 ("MD5 sums
checked") and `here` 1.0.0 from `Archive/` through a remote of `https://cloud.r-project.org/`; the upstream was asked `PACKAGES.gz` once
(114 ms) and each file once, a second run of R nothing.

- **The upstream** is a repository root (Q-CRAN-2): the remote's URL is what R would name in `repos`; every path below `<repo>` maps to
  the same path below it.
- **An index** (any of the three files of a directory) is one document of the remote: the upstream's `PACKAGES.gz` of that directory,
  else its `PACKAGES` when that answers `404` (Q-CRAN-18); the upstream's `PACKAGES.rds` is never read. It is parsed within bounds
  (`PrepareFill`: 64 MiB inflated, 200,000 entries, 256 distinct field names, 8,000,000 cells, R-CRAN-004's field bounds, Q-CRAN-68) before it is stored; a document that does not parse keeps
  the previous one and answers `502` (R-REPO-029).
- **What a read holds counts against the replica's memory** (R-ARCH-005 step 4, [Q-CRAN-122](#q-cran-122--the-readers-of-an-upstreams-lists-charge-themselves-and-a-replica-parses-a-document-once-at-a-time)):
  the reader of an index and the one of `archive.rds` charge the memory guard while they build, whoever asks (a fill, a client, the
  catalogue, the mirror, the shadowing check). Requests that need one document at once wait for one parse of it. A replica without room answers `503 server_busy`.
  What was read is kept by the document's content within `cache.reading_bytes` ([Q-CRAN-13290](#q-cran-13290--a-kept-reading-weighs-what-its-reader-charged)).
- **Periods** (Q-CRAN-22): an index is fresh for 600 s and asked again with `If-None-Match` or `If-Modified-Since` where the upstream gave
  an `ETag` or a `Last-Modified` [V-live: CRAN does]; an absence (`404`) is kept 600 s. A directory the upstream does not serve is a
  `404` of the remote.
- **A file** is fetched by its path, stored once and served as every remote's (R-REPO-025): a source package, `Archive/`, a binary, a path
  below `src/contrib/` an entry's `Path` names. A redirect is followed to the upstream's host and its `extraHosts`, without the credential
  where the extra host is not marked for it (R-REPO-062).
- **Credentials** for a private upstream: Basic or Bearer from the remote's account (R-REPO-033), sent only to the upstream's host.
- **After a restore** from a backup that left the remote caches out, the format's purger empties every CRAN remote's cache through the
  storage delete path and drops its documents and rows ([backup-and-restore.md](../backup-and-restore.md) R-BAK-008).

Acceptance criteria:

- Integration (`cranremote`, the counting stub): one request per period for the index, a `304` renewing it, `PACKAGES` read where
  `PACKAGES.gz` is `404`, a `404` remembered, a document that does not parse kept out, a file fetched once. Unit (`backup/fixup`): the
  purger `cran-remote` registered.
- Unit (`cran`): `TestR_CRAN_015_EveryReadOfAnUpstreamsListIsCharged`, each way to a read charged, all of it given back, and refused as the
  guard refuses; `TestR_CRAN_015_RemotesOfOneContentShareItsReading`, `TestR_CRAN_015_AKeptReadingWeighsItsBytes`. That one request
  parses while the others wait is the core's (`TestR_ARCH_033_AReadingInFlightIsReadOnce`).

### R-CRAN-016 · Remote: the index it serves
Priority: **P2** · Covers: PKG-CRAN-012

Status: **Built** (2026-12-21, package CRAN-7): `servedIndex` and `heldFiles` of [served.go](../../../internal/formats/cran/served.go), the entry's check of
[upstream.go](../../../internal/formats/cran/upstream.go); unit `TestR_CRAN_016_ServedIndex`, integration area `cranremote`. A dropped entry is logged with the
remote; the screen that counts it is R-CRAN-024's (CRAN-11). The view of a caller who may not fill the remote: `storedOnly` of `served.go`
(2026-12-26, package GAP-36, [Q-CRAN-5271](#q-cran-5271--a-direct-remote-lists-what-it-stores-to-a-caller-who-may-not-fill-it)).

The three forms of R-CRAN-005 are rendered from the stored document per request, through the rendition cache (Q-CRAN-19):

- **Every entry is re-rendered** from its parsed fields, every field kept (R ignores the ones it does not know [V-doc]).
- **An entry that leaves the root is dropped**: a `Path` or `File` that is absolute, has a `..` segment, a `\`, a scheme or a control
  character (pak's own binary repository writes `File: ../../../../../linux-gnu/…` [V-run]), counted in the document's facts and named
  on the remote's screen (H-4412).
- **A query in `Path` is removed** with the `Path`: R-universe writes `Path: <file>?sha256=<hex>&file=` beside `File: <file>`
  [V-live], which R joins into `src/contrib/<file>?sha256=…`; Quader serves the file at `src/contrib/<file>` and checks it against the
  entry's `SHA256` (R-CRAN-017).
- **Held names**: a name the upstream's index no longer lists, of which the remote stores a version, keeps its newest stored version in
  the served index, rendered from that version's stored DESCRIPTION, and the screen marks it as no longer offered (R-REPO-079).
- **The caller's view**: a caller who may not fill the remote is listed what the remote stores, as a virtual lists its part (R-CRAN-020,
  Q-CRAN-81): the upstream's entries whose files are stored, and of another name its newest stored version. Every file it is listed can be
  downloaded; another answers `403 populate_not_permitted`, and so does an index the remote never stored (R-AUTHZ-008). A caller who may
  fill some package of the remote sees every entry. A name the caller may not read is left out (R-AUTHZ-009), and the list is kept under
  the caller's read set as a local's is (Q-CRAN-21610); each request brings the stored document up to date under its own rights first.

Acceptance criteria:

- Unit (`cran`, `TestR_CRAN_016_ServedIndex`): CRAN's first 30 entries with the 15 `Path: 4.7.0/Recommended` ones kept, R-universe's
  `Path` removed, pak's `File` dropped, a held entry appended.
- Integration (`cranremote`): the three forms from one fetch; a file below an entry's `Path` fetched there; a caller without the fill
  right is listed the stored files alone, in the index and in `archive.rds`, and downloads each.

### R-CRAN-017 · Remote: every file is checked against its entry
Priority: **P2** · Covers: PKG-CRAN-012

Status: **Built** (2026-12-21, package CRAN-7): `BeforeArtifact` and `fetchFor` of [remote.go](../../../internal/formats/cran/remote.go), `InspectFill` of
[fill.go](../../../internal/formats/cran/fill.go); the engine's `Digests` carry `MD5`, compared as every other and never strong (repositories-and-proxy.md R-REPO-041,
[Q-ARCH-1458](../architecture.md#q-arch-1458--a-remotes-file-is-held-to-an-announced-md5-and-the-search-hint-cranindex-is-added));
integration area `cranremote`.

- Before a remote's file is stored (`BeforeArtifact` announces `Digests`, Q-CRAN-20): its entry's `SHA256` where the entry has one
  (R-universe [V-live]), else its `MD5sum` (CRAN and Bioconductor [V-live]); a file whose bytes differ answers `502` and nothing is
  stored. A file without an entry (an archived version, a `Path` the index no longer names) is stored unchecked, as the upstream sent it.
- MD5 finds a damaged transfer, not a crafted collision; the upstream is trusted over TLS as the client would trust it (Security notes).
- The format declares `ChecksumAlwaysVerified`: the check runs whatever the repository's checksum policy.
- A stored source file's DESCRIPTION is read when it is stored (R-CRAN-004): the screens show it, and a name and version that disagree
  with the path refuse it (`502`, nothing stored).
- A remote with `cache.storeArtifacts: false` checks a file the same way and passes it to its client without storing it
  ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-044); kit check 32.

Acceptance criteria:

- Integration (`cranremote`): a stub file with another MD5 refused; a file checked by `SHA256`; an archived file stored unchecked.

### R-CRAN-018 · Remote: archived versions
Priority: **P2** · Covers: PKG-CRAN-009, PKG-CRAN-012

Status: **Built** (2026-12-23): the strict reader (CRAN-2), [read.go](../../../internal/formats/cran/rds/read.go), and `ReadArchive` over it
(SRF-CRAN-1), [archive.go](../../../internal/formats/cran/rds/archive.go), unit `TestR_CRAN_018_StrictReader` and
`TestR_CRAN_018_AnArchiveIsReadFrameByFrame`, fuzz `FuzzR_CRAN_018_StrictReader`; since package CRAN-7 the remote's
document with its periods and absences and the join with the stored versions, `handleRemoteArchive` and `joinedArchive` of [served.go](../../../internal/formats/cran/served.go); integration area `cranremote`.

- `src/contrib/Archive/<pkg>/<file>` is fetched as a file (R-CRAN-015).
- **`Meta/archive.rds`** is a document of the remote with the index's periods, read by the strict reader of the leaf `cran/rds`
  (Q-CRAN-21): an RDS stream of version 2 or 3, gzip, bzip2, xz or none, holding only `NULL`, lists, character, logical, integer and
  double vectors, attribute pair lists, symbols and their references; any other type (a closure, an environment, a promise, byte code,
  an external pointer, an ALTREP class other than the compact sequences and wrapped vectors) refuses the document, as do a stream
  that is not XDR, bytes after the value and text not valid in its encoding (Q-CRAN-44). Bounds: 256 MiB inflated (an expanded compact
  sequence counted in), an xz dictionary of 64 MiB
  ([Q-ARCH-1560](../architecture.md#q-arch-1560--a-foreign-stream-decodes-with-a-dictionary-or-window-of-at-most-64-mib)), 12,000,000 nodes, each object the reader builds
  (Q-CRAN-42, [Q-CRAN-45670](#q-cran-45670--the-archives-node-bound-is-12000000-what-1000000-files-make)), a depth of 16, each checked against the count a
  vector declares before it is allocated (CRAN's file is 38 MB inflated [V-live] and holds about 1.9 million nodes at a depth of 4
  [M], H-4425). It is read one data frame at a time and only each file's path, size, mode and times are kept, at most 1,000,000 files
  and 64 MiB of paths and package names ([Q-CRAN-121](#q-cran-121--an-upstreams-archiverds-is-read-one-data-frame-at-a-time-and-what-is-kept-of-it-is-bounded)). What the served file carries is rendered
  anew by R-CRAN-009's writer: the upstream's row names and times, joined with the remote's stored source versions that are not the
  newest of their name.
- An upstream without the file (Bioconductor and R-universe [V-live]) serves the stored versions alone, an empty list where there are
  none (H-4424). So is a caller who may not fill the remote
  ([Q-CRAN-5271](#q-cran-5271--a-direct-remote-lists-what-it-stores-to-a-caller-who-may-not-fill-it)).

Acceptance criteria:

- Unit (`cran/rds`, `TestR_CRAN_018_StrictReader`): the fixture of R-CRAN-009 read back, in versions 2 and 3, gzip, bzip2, xz and none;
  compact sequences and a wrapper expanded; a closure, an environment and a promise refused (fixtures written by R 4.6.2; the promise is
  the element of R's dots of a call, cut out of R's stream); the bounds by declared counts, with no allocation for them.
- Unit (`cran/rds`, `TestR_CRAN_018_AnArchiveIsReadFrameByFrame`): 100 frames charged as one and what is kept; a compact sequence charged
  before it is built; the bounds of files and paths; a wrapped list. `TestR_CRAN_018_AnArchiveOfTheMostFilesIsWithinTheNodes`: the default bounds of
  files and nodes, each a thousandth, agree for packages of six files.
- Integration (`cranremote`): the stub's `archive.rds` served with a stored version joined; an upstream `404` served as an empty list.

### R-CRAN-019 · Remote: the presets, the connection test, the probe, the catalogue, the shadowing check, the mirror
Priority: **P2** · Covers: PKG-CRAN-012

Status: **Built** (2026-12-21, packages CRAN-7 and CRAN-8): the presets, [presets.go](../../../internal/formats/cran/presets.go); the probe
path, its fallback and the probe, [remote.go](../../../internal/formats/cran/remote.go), unit `TestR_REPO_065_WhatAProbeOfCRANIs`; the catalogue,
[catalogue.go](../../../internal/formats/cran/catalogue.go), kit `TestR_CRAN_001_Conformance` (its catalogue case), unit
`TestR_CRAN_019_SearchNamesTheSpelledNameFirst` ([Q-CRAN-67](#q-cran-67--the-catalogue-is-built-with-the-remote-and-keeps-lists-of-names-and-versions));
the hints and the test's stages `index` and `file`, [probe_hint.go](../../../internal/formats/cran/probe_hint.go) (Q-CRAN-76, the engine's part
[Q-ARCH-1462](../architecture.md#q-arch-1462--a-format-adds-stages-of-its-own-to-the-upstream-test-and-a-second-probe-path)); the
shadowing check, [names.go](../../../internal/formats/cran/names.go) and the job `cran-remote-index` of
[remote_index.go](../../../internal/formatdata/cran/remote_index.go) (Q-CRAN-77); the mirror, [mirror.go](../../../internal/formats/cran/mirror.go).
Tests: unit `TestR_CRAN_019_TheHintsNameAMistypedAddress`, `…_TheIndexStageCountsTheEntries`, `…_TheFileStageHoldsTheFileToItsSum`,
`…_TheRegistrationCarriesThePresetsAndTheTest`, `…_TheShadowingCheckReadsTheSourceIndex`, `…_AnOfflineRemoteServesOnlyWhatItStores`,
`…_ALostListIsFetchedAgain`, `…_TheCheckKeepsTheNamesOfAListNotTheList`, `…_TheMirrorFetchesTheNamedSourcePackages`; the kit's check 28; the integration area `cranremote` (its five cases of R-CRAN-019).

- **The presets** (R-REPO-062, Q-CRAN-23), switched-off repositories of the project `upstream` from the release that brings the format
  (R-REPO-066):

| `id` | Display name | `url` | `extraHosts` | Default |
|---|---|---|---|---|
| `cran` | CRAN | `https://cloud.r-project.org/` | none: indexes and files on one host [V-live] | yes |
| `bioconductor` | Bioconductor | `https://bioconductor.org/packages/3.24/bioc/` | none [V-live] | |
| `bioconductor-annotation` | Bioconductor annotation | `https://bioconductor.org/packages/3.24/data/annotation/` | none | |
| `bioconductor-experiment` | Bioconductor experiment | `https://bioconductor.org/packages/3.24/data/experiment/` | none | |

None carries terms: CRAN's Mirror HOWTO explains how to mirror it and sets no rule of use [V-live], and every package carries its
authors' license; Bioconductor's packages likewise. The Bioconductor presets name the release for the newest R when the format is
released (3.24 for R 4.6 [V-live]); the release after Bioconductor's next one raises them, as R-REPO-067 moves a preset's address. A user of
an older R enters the URL of the release for it by hand (`https://bioconductor.org/packages/<release>/bioc/`). R-universe has no preset:
there is no one R-universe, one host per owner (Q-CRAN-23).
- **The connection test** (R-UI-288, Q-CRAN-24, Q-CRAN-76) shows the connection's stages, then the probe `GET <url>src/contrib/PACKAGES.gz`,
  and `PACKAGES` where that answers `404` or `410` (the probe's fallback, as the remote reads them, Q-CRAN-18), then CRAN's own two:

```mermaid
flowchart LR
  P["http: PACKAGES.gz, else PACKAGES"] --> F["format: the hints"]
  F --> I["index: the whole index read as the remote reads it (≤ 64 MiB); entries counted, the first named"]
  I --> L["file: the first entry's file fetched through the test's client, held to its SHA256, else its MD5sum (≤ 64 MiB)"]
```

| Stage | Facts | Fails with |
|---|---|---|
| `format` | `probePath` (the document that answered), `contentType` | `cran_web_page`: a `2xx`, `404` or `410` that is a web page; `cran_no_index`: a `404` or `410` of both index files |
| `index` | `packages` (the entries), `firstPackage` (name and version), `leftOut` (entries dropped or not read, where any) | `cran_index_unreadable`: no index R reads, with the reason; `response_too_large` past 64 MiB |
| `file` | `packageFile`, `request`, `status`, `size`, `checkedAgainst` (`SHA256`, `MD5sum`, `none`, or `not_checked` for a file past 64 MiB), `fileHost` (the host a redirect served it from) | `cran_file_absent`: a `404`, `410` or another status that is not `2xx`; `cran_file_mismatch`: other bytes than the sum names; a failed request with its own reason |

  A failed stage shows its last request and answer, and the stages after it are not reached. An index without an entry passes the
  stage file with `packageFile: none`. The words of the hints (English):

| Code | The words |
|---|---|
| `cran_web_page` | `<address>` answered with a web page, not as an R package repository. Use the address R takes in repos, the one with src/contrib below it, such as https://cloud.r-project.org/. |
| `cran_no_index` | `<root>` has no src/contrib/PACKAGES.gz or src/contrib/PACKAGES. Use the repository's root, the address R takes in repos, not a directory below it. |

- **A remote of an R-universe** needs no extra host: its files answer `302` to `r2.ropensci.org` [V-live], and a remote follows a
  redirect to any host the egress rules admit (R-REPO-039); the stage `file` names that host (Q-CRAN-78).
- **The probe** (R-REPO-065): a `HEAD` of a source package names its version.
- **The catalogue** (R-CUR-007, Q-CRAN-25, Q-CRAN-67): `Lookup` by exact name reads the stored source index and `Meta/archive.rds` (the
  upstream's when none is stored, kept per replica and never stored), the versions newest first; `Search` matches names containing the
  term, ignoring case, the name the term spells first, then by name, 50 to a page (the search hint `cranIndex`); `VersionProbe` names
  the source package's path of the version.
- **The shadowing check** (R-REPO-048, Q-CRAN-77) asks whether the remote holds a file of the name, else whether a package list it
  stores names it: the source list, and the list of every platform and R version its clients have read. Of each directory it reads
  `PACKAGES.gz`, else `PACKAGES`; names are compared as written. A stored list that cannot be read hides no other: a name another list
  has is served, and a name none of the others has leaves the check unknown, `503 shadow_check_unavailable`. A list whose bytes the
  object store has lost is fetched again by the job `cran-remote-index`, and the check asks again for up to 10 s; a list that is lost and
  that the upstream no longer has counts as not stored. The check keeps the names of a list, not the list (Q-CRAN-30940). The number of
  lists has no cap: the upstream's directories bound it, and each list is read alone, within its bounds and the memory guard, once per
  content, replica and hour. For a name no stored list has, without a stored source list or with a lost list:

| The remote | Answer | Why |
|---|---|---|
| offline (its mode or the global switch), every stored list readable | not served, no job | it serves only what it stores (R-REPO-048 step 3) |
| online | unknown; the job `cran-remote-index` fetches the index, the check asks again for up to 10 s | its upstream may list the name |
| online, a stored list lost | unknown; the job fetches that list again, the check asks again for up to 10 s | the list may have named it |
| offline, a stored list lost | unknown: `503 shadow_check_unavailable`, no job | the list may have named it (H-5263) |
| online, the upstream unreachable | unknown after 10 s: `503 shadow_check_unavailable`, a member with **manage** passes | fails closed (H-4591) |
- **The mirror** (R-REPO-051, Q-CRAN-26): `names` only, the names the include patterns name literally that are R package names; a pass's
  plan is each source package the upstream's index lists of the name, newest first (CRAN lists one, the current); binaries and archived
  versions are fetched by clients, not by the mirror (H-4426).

Acceptance criteria:

- Unit (`cran`): the hint for a web page and a missing index; the stages index and file (a pass, a mismatch, a missing file, a file host,
  a file past the bound); the presets' and the stages' registration; the shadowing check, online and offline; the mirror's names and plan.
- Kit: the probe, the catalogue's cases and the mirror's plan (check 28). Integration (`cranremote`): a mirror pass with
  `include: ["acmehello"]` stores its source and fetches no other name's file; a first upload of a name the remote's index lists
  `403 shadows_remote_package`, after the job filled the index; a deployer's first upload beside an offline remote that stores no index
  `201`, without a request upstream; the connection test of a root whose files come from a second host, and of
  a file that differs from its entry; a remote that fetches a file a redirect serves from another host, without an extra host.

## The virtual class

### R-CRAN-020 · Virtual: each name from the first member that lists it
Priority: **P2** · Covers: PKG-CRAN-013

Status: **Built** (2026-12-21, package CRAN-9): the choice and the merge in [virtual.go](../../../internal/formats/cran/virtual.go), the members'
parts and the kept merge in [virtual_serve.go](../../../internal/formats/cran/virtual_serve.go), the files in
[virtual_file.go](../../../internal/formats/cran/virtual_file.go); unit `TestR_CRAN_020_TheMergeTakesEachNameFromOneMember`, kit check
35's virtual case (a local member's files through the endpoint's view, `fileView` of R-CRAN-026), integration area `cranvirtual`. Run once [V-run 2026-12-21]: R 4.6.2 of the pinned `r-base`, `repos` naming a virtual over a local and a remote of the
counting stub, listed both names and installed the local's `acmegreet` with the remote's `acmetool` it imports, the stub asked once for
`acmetool`'s file. A caller who may not fill a remote member sees the entries of its stored files
([Q-CRAN-81](#q-cran-81--a-caller-who-may-not-fill-a-remote-member-sees-the-entries-of-its-stored-files)); the caller's read applies after
the choice ([Q-CRAN-82](#q-cran-82--the-choice-is-the-same-for-every-caller-the-callers-read-applies-after-it)); a file is asked of the
listing member first ([Q-CRAN-83](#q-cran-83--a-file-is-asked-of-the-member-that-lists-its-name-first-then-of-the-others)); a kept merge
holds its claim decisions ([Q-CRAN-84](#q-cran-84--a-kept-merge-holds-its-claim-decisions-and-is-served-only-while-they-stand)).

```mermaid
flowchart LR
  R["GET …/cran-all/src/contrib/PACKAGES"] --> P["plan: members the caller reads,<br/>their fill right"]
  P --> L["local: its rows"]
  P --> RM["remote: its upstream index;<br/>stored entries alone without fill"]
  L --> C{"per name: the first member<br/>that lists it, after claims"}
  RM --> C
  C --> V["the caller's read per member"]
  V --> O["index · archive.rds"]
```

After claims (R-REPO-023), in the members' resolution order (tier, position, R-REPO-019), per contrib directory (Q-CRAN-27):

| Answer | From |
|---|---|
| an index | for each name, every entry of the first member whose index of the directory lists it (a remote's `Path` entries included), rendered as R-CRAN-005 |
| `Meta/archive.rds` | for each name, the rows of the member the source index takes the name from; a name only archived, from the first member whose `archive.rds` lists it |
| a file | the first member that holds it, after claims; a name's files from the member its index entry came from first |

- **Claims decide first**: a name a local member holds is claimed, so no remote member is asked for it; a public package of the same
  name adds no entry (dependency confusion). A claimed prefix keeps the names below it, not the name beside it
  ([Q-CUR-2660](../remote-curation.md#q-cur-2660--an-exact-name-is-kept-from-a-member-only-where-it-is-protected-itself)).
- **The first member wins a name**, not the highest version: the members' order is the repository owner's choice, so a CRAN member
  before an R-universe member keeps CRAN's releases ahead of a universe's development versions (`1.0.2.9000`); a later member's newer
  version stays reachable by its path, and by `Archive/` where that member archives it, unless a claim or a rule keeps the name from that
  member; `install.packages` does not find it, nor does a lookup in `archive.rds`, which takes a name from the same member.
- **Merged at the request** (Q-CRAN-28), cached as merged metadata (R-REPO-020) under the members' states: each local member's directory
  revision and each remote member's stored document, so an upload to a local member is in the virtual's next index on every replica.
  A member that cannot answer is left out and the answer marked partial (R-REPO-020); a caller who may not fill a remote member sees
  its stored files only (R-AUTHZ-008); a name the caller may not read in a member is left out (R-AUTHZ-009). The merge of such a caller is
  kept for the callers with the same reads of every member (Q-CRAN-21610, unit
  `TestR_CRAN_020_AFilteredMergeIsKeptPerReadsOfTheMembers`).
- **A well-formed directory no member serves** answers an empty index (Q-CRAN-10).
- **Members that together have more than 256 field names or 8,000,000 cells** answer `PACKAGES.rds` with `502 upstream_item_too_large`,
  whose sentence names the members and the bound; R then reads `PACKAGES.gz`, which has every entry and field, as `PACKAGES` has
  ([Q-CRAN-123](#q-cran-123--a-virtuals-index-past-the-matrixs-bound-is-refused-as-packagesrds-alone)).

Acceptance criteria:

- Unit: the merge over fakes (a name in two members, a claimed name, a member that fails, a restricted member, `Path` entries kept);
  `TestR_CRAN_020_AUnionPastTheMatrixsBoundIsRefusedInItsRDSAlone`.
- Integration (`cranvirtual`, a local and a remote on the stub): a name of the local from the local; a name of the stub from the stub; a
  claimed name never asked of the stub; an upload to the local in the virtual's next index; `archive.rds` by the same choice.

### R-CRAN-021 · Virtual: uploads go to the deploy target
Priority: **P2** · Covers: PKG-CRAN-006

Status: **Built** (2026-12-21, package CRAN-9): the dispatcher's way to the deploy target (R-REPO-021), the refusal's sentence in
[errors.go](../../../internal/formats/cran/errors.go), the remote's `NameServer` of the shadowing check in
[names.go](../../../internal/formats/cran/names.go) over the package lists the remote stores (R-CRAN-019, Q-CRAN-77); integration area
`cranvirtual`.

- A `PUT` below `<virtual>` and the screen's upload go to the virtual's deploy target as an upload to that local repository
  (Q-CRAN-29), with its checks and the shadowing check (R-REPO-048); without a target `405` with the sentence "cran-all has no deploy
  target; upload to a local repository." (R-REPO-021).

Acceptance criteria:

- Integration (`cranvirtual`): an upload through the virtual lands in its target and is in the virtual's index; without a target `405`.

## Clients and screens

### R-CRAN-022 · The clients
Priority: **P2** · Covers: PKG-CRAN-014

Status: **Built** (2026-12-21, package CRAN-12): each difference proven on the kind cluster by the set `cran`
([cran_test.go](../../../test/e2e/cran_test.go), [test/e2e/cranclients](../../../test/e2e/cranclients),
[docs/developer/e2e.md](../../developer/e2e.md#the-cran-tests)); tests `TestR_CRAN_022_CRANClients` and `TestR_CRAN_022_CRANCases`.

| Client | Reads | Writes | Its own difference |
|---|---|---|---|
| R: `install.packages`, `available.packages`, `download.packages`, `update.packages` (tested: R 4.6.2, the pin of the client image) | `PACKAGES.rds` first, the files | — | the index from `readRDS` of Quader's writer; credentials from `options(netrc)` (R 4.6) or `headers`; the binary types by `type` and `R_PLATFORM_PKGTYPE`; a session cache of an hour |
| renv (tested: 1.3.1) | `PACKAGES.rds` first, `Meta/archive.rds`, a pinned version at `src/contrib/` then at `Archive/` | `renv.lock` with the repository's name and URL | the lockfile, whose URL carries no credential, and a restore of a pinned, archived version; for that version it asks crandb.r-pkg.org first (H-4613) |
| remotes `install_version` (tested: 2.5.0) | the index through R, `Meta/archive.rds`, `Archive/` | — | an archived version found by `archive.rds`'s row names |
| pak (tested: 0.11.2) | `PACKAGES.gz` alone, with `If-None-Match` | — | its own resolver; Basic from a netrc file for a URL that names a user; the three options of R-CRAN-023 that keep its repositories inside Quader; its own CA bundle; one file of github.com at every metadata update (H-4614) |
| curl | files | the upload (R-CRAN-010) | Basic from `--netrc` |

- R 3.6 and later read every path this page serves [I: the three forms and `contrib.url`'s directories are older than 3.6, R 4.6's
  custom binary types excepted]; the plain path names R 4.6, the first R with `options(netrc)` (Q-CRAN-11). An older R reads a private
  repository with `headers` given to each call, or with the token in the URL, which is printed (H-4418); pak reads the netrc file itself
  [V-doc].
- Quader ships no client of its own and sends no user outside Quader: BiocManager, which adds bioconductor.org's own repositories to
  `repos` whatever the session names, is not part of the plain path; a Bioconductor remote among the virtual's members serves those packages
  to `install.packages`. Two requests outside no option of the clients turns off stay: renv's to crandb.r-pkg.org (H-4613) and pak's to
  github.com (H-4614).
- **A private CA**: R and renv read `CURL_CA_BUNDLE`; pak needs `options(async_http_cainfo = "<file>")` beside the setup's options
  (the guide and the manual's CRAN page say so).

Acceptance criteria: R-CRAN-028's e2e set.

### R-CRAN-023 · Setup snippets and guide
Priority: **P2** · Covers: PKG-CRAN-014, PKG-CRAN-015

Status: **Built** (2026-12-21, package CRAN-11): [setup.go](../../../internal/formats/cran/setup.go) (the clients `r`, `renv` and
`pak`), [guide.go](../../../internal/formats/cran/guide.go) with [guide/](../../../internal/formats/cran/guide/); tests
`TestR_CRAN_023_Snippets`, `TestR_CRAN_023_TheGuideGivesACIJobItsLines` and the kit's check 8 in `TestR_CRAN_001_Conformance`. The netrc
line is appended by `printf`, as every format's (Q-CRAN-90); R's tab installs with remotes, which names a version (Q-CRAN-91).

The client setup (R-API-030) gives each class its snippets (Q-CRAN-35); the token stands in the user's netrc file and never in a URL, an
R file or a lockfile:

| Client | Configure (in `~/.Rprofile` or the project's `.Rprofile`) | Install |
|---|---|---|
| R 4.6 | `options(repos = c(CRAN = "<repo without its trailing slash>"), netrc = path.expand("~/.netrc"))` | `remotes::install_version("<pkg>")`, with `, "<ver>"` on a version's page (Q-CRAN-91); each install through `Rscript -e '…'` |
| renv | the same line in the project's `.Rprofile`, and `RENV_DOWNLOAD_METHOD=libcurl` in `~/.Renviron` | `renv::install("<pkg>")`, `renv::install("<pkg>@<ver>")` |
| pak | `options(repos = c(CRAN = "https://quader@<host>/api/cran/<p>/<r>"), pkg.use_bioconductor = FALSE, pkg.cran_metadata_url = "<repo>/", pkg.sysreqs_db_update = FALSE)` | `pak::pkg_install("<pkg>")`, `pak::pkg_install("<pkg>@<ver>")` |
| Upload (local, or a virtual with a deploy target), each client | the netrc file | `curl --fail-with-body --netrc -T <file> "<repo>src/contrib/"`, a binary to its directory |

- **The netrc line** is `machine <host> login quader password <token>`: the snippet makes `~/.netrc` its owner's alone (`chmod 600`) and
  appends the line with `printf`, a shell builtin, the token as the reference the API fills by the credential mode (Q-CRAN-90). The host
  has no port: libcurl and pak look a machine up by its name. pak reads `~/.netrc` itself [V-doc] and takes the password of the user its
  address names, so the line names the same user.
- **The repository is named `CRAN`** in `repos`: pak adds a CRAN of its own host whenever none is named, R asks for a mirror when `CRAN`
  is `@CRAN@`, and renv records the name in its lockfile [V-doc]. pak's three options keep its other requests inside Quader: no
  Bioconductor repositories of bioconductor.org, the `METADATA2.gz` it asks of Quader (which answers `404`; pak goes on [V-run] and shows
  the size of its downloads as unknown), no update of its system-requirements database from a Git repository: it uses the one of its own
  release, which may not know what a newer package needs.
- **renv and the curl program**: renv downloads with R's libcurl, which reads `options(netrc)` [V-run], unless a `curl` program is on the
  `PATH`; then it runs that program with the `~/.curlrc` it finds and no netrc file of its own [V-doc]. renv's snippet sets
  `RENV_DOWNLOAD_METHOD=libcurl` in `~/.Renviron`; the guide says why, and that `netrc` in `~/.curlrc` works as well.
- **The address** in `repos` is the repository's URL without its trailing slash, as CRAN names a mirror: remotes joins it and
  `/src/contrib/Meta/archive.rds` itself, and Quader answers the empty segment of `…//src/contrib/` with `400`; pak's
  `pkg.cran_metadata_url` keeps the slash, as pkgcache joins it and `src/contrib/METADATA2.gz` without one (Q-CRAN-95).
- **A public repository** gets the same lines without the netrc file and without `options(netrc)`; its upload writes the netrc line first.
- **Left out of the plain path**, each with its reason in the guide: credentials in the URL (R, remotes and renv print the URL with them
  [V-run]); `headers = c(Authorization = "Bearer <token>")` per call, the form for R before 4.6 (only the calls given it send it);
  BiocManager (it adds bioconductor.org).
- **CI**: the guide's GitLab CI and GitHub Actions lines write the netrc file from the CI's secret at the job's start (`printf` into
  `$HOME/.netrc`, mode 600), restore with `renv::restore()` and upload with curl.
- **The guide** (R-UI-049) explains the plain path once: one repository named `CRAN` over the virtual repository, CRAN and Bioconductor
  as its members, the organization's packages uploaded by CI, renv for reproducible installs, and why the token lives in the netrc file.

Acceptance criteria:

- Unit (`cran`, `TestR_CRAN_023_Snippets`): every snippet for the three classes and a public repository; no snippet holds a token in a
  URL, an argument or a file it writes; pak's URL names a user and no password; the key's host and path.
- Web unit and the renders `setup-cran-*` (R-CRAN-024).

### R-CRAN-024 · The screens of a CRAN repository
Priority: **P2** · Covers: PKG-CRAN-001, PKG-CRAN-011

Status: **Built** (2026-12-21, packages CRAN-6, CRAN-8 and CRAN-11): the creation flows with the presets and the connection test (CRAN-8),
the local's upload (CRAN-6), the package and version pages ([cran-facts.ts](../../../web/src/app/views/packages/cran-facts.ts), the
blocks of `package-version-view` and `package-detail-view`) over the view data of CRAN-10 (R-CRAN-025); the client setup's clients in
`clients.ts`; renders `new-cran-*`, `setup-cran-*`, `repository-cran-upload`, `package-cran-versions`, `package-cran-cached` (the one
version the remote of CRAN's cloud mirror holds, without a mark), `package-cran-current-in` (two versions Current, each mark naming its
repository, Q-UI-2576), `package-version-cran*` and `cleanup-editor-cran`; the mark by
`ViewCurrent` of [view.go](../../../internal/formats/cran/view.go) and `fillCurrent` of
[current.go](../../../internal/packages/view/current.go) (Q-CRAN-120).

By the owner's "simple by default" ([R-UI-067](../api-and-ui.md#r-ui-067--three-kinds-of-user-the-plain-user-the-power-user-and-the-administrator)):

- **New CRAN repository** offers local, remote and virtual. Local: the key. Remote: the key, **Upstream URL** with
  `https://cloud.r-project.org/` in the field and **CRAN**, **Bioconductor**, **Bioconductor annotation** and **Bioconductor experiment**
  as the one-click choices, **Authentication** at None and **Test connection** beside the URL with its stages (R-UI-288) and the hint of
  R-CRAN-019. Virtual: the key, **Members** and **Deployment target**. Periods, mirror, delivery rules and notes stay in the details.
- **A local repository's page** offers **Upload package** beside the curl line: the file, the path R-CRAN-013 proposes, the macOS build
  chosen where the file leaves it open.
- **A package's page** (`acmehello`) shows its `Title`, its versions newest first, a held one R-REPO-079's mark, and says of a version
  what `install.packages` does with it, by the repositories that hold it
  ([Q-CRAN-120](#q-cran-120--a-version-is-current-by-its-copies-a-remotes-by-the-index-the-remote-stores)):

  | The version is held by | Mark |
  |---|---|
  | a local repository, as its highest version | **Current** |
  | a local repository, below its highest | **Archived** (still installable by version) |
  | a remote, equal to the current entry of the upstream's index the remote stores | **Current** |
  | a remote, any other, or the remote stores no index | none, and no tip that says R installs it |

  A list narrowed to a virtual repository marks the copies of the member `install.packages` is answered from alone: the first local member
  that holds the package, else the first remote member that lists or holds it. Nothing is asked of an upstream for the mark.
  A **Current** mark names the repositories whose copy is current (`currentIn` of the version list): its tip always, and beside the
  badge where more than one version of the page is **Current** (**Current** in it/cran-local); a page that names no repository (a Bastion with
  **Hide repositories**, R-BAS-131) names none ([Q-UI-2576](../api-and-ui.md#q-ui-2576--a-current-mark-names-its-repository)).
- **A version's page** shows **Package** (`Title`, `Description`, `Author`, `Maintainer`, `License`, `URL`, `BugReports`, `Published`
  or the upload's time), **Requires** (the R version of `Depends`, `SystemRequirements`, whether it needs compilation),
  **Dependencies** by kind (`Depends`, `Imports`, `LinkingTo`, `Suggests`, `Enhances`), each with its constraint, linked where the
  repository holds the package, R's base packages named and not linked; **Binaries** (Windows R 4.6, macOS arm64 R 4.6, the R 4.6 builds),
  one row each named by platform and R version, the name the download, with size and time; **Install** with
  `remotes::install_version("<pkg>", "<ver>")`, `renv::install("<pkg>@<ver>")` and `pak::pkg_install("<pkg>@<ver>")` (Q-CRAN-91).
  The facts and the dependencies are those of the source package's DESCRIPTION, else of the file stored first (Q-CRAN-71): a field a
  binary's build changed is not shown, only its R version and platform. "Used by" reads the dependencies of every live file.
- **Hashes are details** (R-UI-283): `MD5sum`, the SHA-256 and a signature's key stand in the version's and the binary's details with a
  copy action, never as a column, a title or a link's text.
- Package lists, the search and the suggestions find packages by name and by `Title` (R-API-062).
- Every view reads again by itself (R-UI-213), every load shows the spinner (R-UI-217), the page has one scrollbar (R-UI-215): a package
  with many versions grows the page.

Acceptance criteria:

- Renders `cran-*` (both schemes, 390, 1,024 and 1,440 px): a package of four versions, three archived; a version with a long
  `Description`, twelve dependencies of four kinds and three binaries; a held version of a remote; the upload with a macOS build to
  choose; the three creation flows; the connection test's file-host hint.
- Unit: a remote's current version is its stored index's newest entry; a remote without an index and one whose index does not list the
  package name none (`TestR_CRAN_024_TheCurrentVersionOfARemoteIsItsStoredIndexs`); the member a virtual answers from, and the state of a
  version by its copies (`TestR_CRAN_024_AVirtualIsAnsweredByOneMember`, `TestR_CRAN_024_AVersionsStateIsItsCopies`).
- Web unit: the mark follows the state the server answers, and a version without one has no mark (`package-detail.spec.ts`,
  `cran-facts.spec.ts`).
- Integration `cranremote`: through the versions API, a remote that holds an older version than its index lists marks none, the listed one
  once it is held; a local's highest is current and its older one archived; the virtual follows the local member that holds the name
  (`R-CRAN-024 the version list marks what R installs of each repository`).

## Scanning, exposure, signatures and the Bastion

### R-CRAN-025 · Facts, dependencies, advisories, cleanup, quotas, malware; no runtime
Priority: **P2** · Covers: PKG-CRAN-011

Status: **Built in part** (2026-12-21, package CRAN-10): [view.go](../../../internal/formats/cran/view.go) (the facts, the files, the search,
[Q-CRAN-71](#q-cran-71--a-versions-facts-are-its-source-packages-description-and-its-files-are-all-of-its-copys),
[Q-CRAN-75](#q-cran-75--the-search-reads-the-title-of-the-stored-descriptions)),
[dependencies.go](../../../internal/formats/cran/dependencies.go) and [facts.go](../../../internal/formatdata/cran/facts.go) (the rows of
R-API-086, [Q-CRAN-72](#q-cran-72--a-name-a-field-names-twice-is-one-dependency-with-both-conditions)),
[cleanup.go](../../../internal/formats/cran/cleanup.go) ([Q-CRAN-74](#q-cran-74--one-release-line-the-first-three-numbers)),
[advisories.go](../../../internal/formats/cran/advisories.go) and the source `RSEC-` of
[source.go](../../../internal/vuln/advisory/source.go); unit `TestR_CRAN_025_Ranges`, `TestR_CRAN_025_Uses`,
`TestR_CRAN_025_AVersionsFactsAreItsDescriptionAndItsFiles`, `TestR_CRAN_025_TheAdvisoriesNameThePackageAsWrittenInRsOrder`,
`TestR_CRAN_025_TheDependenciesAreThePackagesOfTheFiveFields`, kit `TestR_CRAN_001_Conformance` (the ranges and the lines), integration
`TestR_CRAN_025_R_CRAN_026_AdvisoriesFactsDependenciesAndAnEndpoint`. Not built: the facts of a remote's version not yet stored, from its
index entry, which come with the remote class (package CRAN-7); a remote's stored file is read as a local's.

```mermaid
flowchart LR
  W["a file's row written<br/>(upload, copy, a remote's fill)"] --> D["the version's dependencies<br/>from every live file's DESCRIPTION"]
  X["a removal or a restore<br/>that leaves files"] --> D
  D --> U["Used by<br/>(R-API-086)"]
  F["the source's DESCRIPTION<br/>else the file stored first"] --> V["a version's page:<br/>package, requires, dependencies"]
  A["every live file"] --> B["source and binaries<br/>by platform and R version"]
```

- **Facts** are the DESCRIPTION's fields as written (R-CRAN-004), for a local's upload and a remote's stored file alike; a remote's
  version not yet stored shows its index entry's fields alone.
- **Dependencies** (R-API-086): the entries of `Depends`, `Imports`, `LinkingTo`, `Suggests` and `Enhances`, each with its kind and its
  constraint; `R` is the R requirement, not a package; the base packages R ships (`base`, `compiler`, `datasets`, `graphics`,
  `grDevices`, `grid`, `methods`, `parallel`, `splines`, `stats`, `stats4`, `tcltk`, `tools`, `utils`) are named and never looked up.
  `DependencyRanges` answers `RangeHolds` for a candidate every condition admits and `RangeOutside` for one it does not (R-CRAN-003).
- **What an installation runs** ([api-and-ui.md](../api-and-ui.md) R-UI-221): R code of a source package runs when it is installed, and its
  sources are compiled where `NeedsCompilation` is `yes`. A version with a source package says so; one with binaries alone runs nothing.
  Whether the package has a `configure` script is not read.
- **Advisories** (Q-CRAN-31): the format's `VulnerabilityAdapter` names the ecosystem `CRAN`, the package as written (R names are
  case-sensitive and OSV's records write them as R does [V-live]) and R's order of R-CRAN-003; the default `public_upstreams` gains
  `cran: [cloud.r-project.org, cran.r-project.org]` (R-VULN-010), so a remote of CRAN is matched by default and a remote of another
  mirror sets `matchPublicAdvisories: always`. A remote of Bioconductor is not covered: OSV has no Bioconductor ecosystem [V-live]
  (H-4414). A record of the R Consortium's database (`RSEC-`) names its source as "R Consortium R advisory database, Apache-2.0" and
  links the record at osv.dev; its CVEs stand in `upstream`, not in `aliases` (all 14 records [V-live]), which the import keeps as the
  record's upstream CVEs (R-VULN-006).
- **Cleanup rules** read R's order; `VersionLiner` gives the first three numbers as major, minor and patch, one line per package, so
  versions are grouped by `<major>.<minor>` (Q-CRAN-74); a rule removes a version with its source and every binary of it. Quotas count every
  file.
- **Malware**: every stored file is scanned and gated as every stored file (R-MAL-013); a held file answers `403` with R-CRAN-007's
  sentence (R-MAL-016's row).
- **No runtime** (Q-CRAN-32): `Depends: R (>= …)` names R, of which no end-of-life source has data [V-live].

Acceptance criteria:

- Unit (`cran`): the kit's ranges and lines, `DependencyRanges` over `(>= 1.2)`, `(< 2.0)` twice and `(== 1.0-2)`; the adapter's
  names and order over the 14 records' versions (a fixture of OSV's `CRAN/all.zip`, 11,944 bytes).
- Integration (`cranlocal`): a stored `readxl` 1.0.0 is affected by the test source's copy of `RSEC-2023-0`; 1.1.0 is not.

### R-CRAN-026 · Endpoint exposure
Priority: **P2** · Covers: quader-only

Status: **Built** (2026-12-21, package CRAN-10): [exposure.go](../../../internal/formats/cran/exposure.go) (the dimensions and the range) and
`fileView` of [filter.go](../../../internal/formats/cran/filter.go) (the indexes, `archive.rds` and `Archive/`,
[Q-CRAN-73](#q-cran-73--an-endpoint-cuts-a-list-by-its-files)); kit `TestR_CRAN_001_Conformance` (checks 29 and 35), integration
`TestR_CRAN_025_R_CRAN_026_AdvisoriesFactsDependenciesAndAnEndpoint`. A remote's and a virtual's lists apply the same view with their
classes (packages CRAN-7 and CRAN-9).

The format implements `Exposure()` (R-EP-018), so its repositories can be served on an endpoint with `exposure: rules` (Q-CRAN-33):

| Dimension (R-EP-012) | For CRAN |
|---|---|
| `packages` | globs over the name |
| `versions` | globs over the version as R writes it, and `range`: conditions of R's form without the name, joined by `,`, all of which must hold, at most 256 bytes (`>= 1.2, < 2.0`) |
| `prereleases` | none: R has no pre-release |
| `distTags` | none |

- Filtered: every index (a name's newest admitted version is its entry; the hidden ones are absent from the index and `archive.rds`)
  and every file below it; `Archive/` serves what that `archive.rds` lists, so the newest admitted version answers `404` there (Q-CRAN-73).

Acceptance criteria:

- Integration (`cranlocal`): an endpoint whose rule admits `< 2.0` lists `1.1.0` and not `2.0.0`, and answers `404` for `2.0.0`'s file.

### R-CRAN-027 · Signatures and the Bastion
Priority: **P2** · Covers: quader-only

Status: **Built** (2026-12-21, packages CRAN-3, CRAN-4 and CRAN-6): the `SHA256` sums held to the archive and `SHA256.sig` kept as
read, [pkgfile/sha256.go](../../../internal/formats/cran/pkgfile/sha256.go); the Bastion's facts, [bastion.go](../../../internal/formats/cran/bastion.go);
the detector, the gate's classes and the attestation's subjects, [signatures.go](../../../internal/formats/cran/signatures.go), and the
check of the content `r-sha256` in the OpenPGP scheme,
[cran.go](../../../internal/signatures/scheme/openpgp/cran.go)
([Q-CRAN-61](#q-cran-61--the-signature-is-openpgp-over-the-content-r-sha256-not-a-scheme-of-its-own)).

- **Signatures** (R-SIG-022, Q-CRAN-34): the format declares R 4.6's package signature, scheme `openpgp` over the content `r-sha256`
  (Q-CRAN-61): `SHA256.sig`, a detached OpenPGP signature of the package's `SHA256` file, whose sums R-CRAN-004 checks against the
  archive and the check holds again before it verifies. Quader verifies it with the
  OpenPGP keys an administrator trusts for publishers (R-SIG-022's trust anchors, role `publisher`): **Verified** with the key, **Not
  verified** with the reason (no trusted key, a bad signature), and a package without the files shows "This package has no signature".
  A package with hidden files, which `SHA256` never names, is not verified by a signature that holds: `unsupported`, `content_uncovered`,
  with the first three named ([Q-CRAN-5270](#q-cran-5270--a-signature-that-leaves-files-of-the-package-out-is-not-verified-and-says-which)).
  Quader ships no keyring of R's own (H-4422). R-SIG-002's row is made with this page. `Attests` "every package file": Quader's receipt
  attestation of each (R-SIG-044's row).
- **The Bastion** (bastion.md) serves a CRAN repository by its rules alone: package files are Downloads, immutable, with
  `Content-Length` and a strong `ETag` of their SHA-256; the indexes and `Meta/archive.rds` are documents with their `ETag` and `304`;
  an upload is refused `403 read_only` in the shape `text` without the body being read.

Acceptance criteria:

- Unit (`internal/signatures/scheme/openpgp`, `TestR_CRAN_027_Signature`): a package of each archive signed by a key made in the test
  (`internal/openpgp`), verified; a file changed after the signing `invalid`, `digest_mismatch`; a hidden file added `unsupported`,
  `content_uncovered`, and named, with and without the key; an unknown key `no_key`. A changed
  `SHA256` line is refused by R-CRAN-004 (`pkgfile`'s units).
- Kit: the signature declaration and the Bastion facts.

## Tests

### R-CRAN-028 · Test suites and their cost
Priority: **P2** · Covers: quader-only

Status: **Built** (2026-12-21, packages CRAN-1 to CRAN-12; the e2e set with CRAN-12): the tiers below, the set `cran` of
[deploy/dev/e2e.sh](../../../deploy/dev/e2e.sh), the leg `e2e (cran)` of Test and Release and `format-cran` of the nightly.

By the owner's rule "Tests stay runnable" of 2026-11-20 ([test-cost.md](../../developer/test-cost.md)), each behaviour once, at the cheapest tier that shows it:

| Tier | Cases | Data | Seconds [I] |
|---|---|---|---|
| Unit and kit | names, versions and dependencies (R 4.6.2's answers as a table), R's DCF, the RDS writer and the strict reader, the package files of each kind, the index's three forms, the served index of a remote, the merges, the hints, the snippets, the signature; the kit's checks | package files of a few hundred bytes built in the test; R 4.6.2's RDS fixtures (under 2 KB each, made once by `testdata/make.R`); CRAN's first 30 index entries and its 15 `Path` entries (11,661 bytes); OSV's `CRAN/all.zip` (11,944 bytes) | about 6 |
| Integration `cranlocal` | R-CRAN-002 to R-CRAN-014, R-CRAN-025 to R-CRAN-027 | package files under 1 KB built in the test | about 8 |
| Integration `cranremote` | R-CRAN-015 to R-CRAN-018 (CRAN-7), R-CRAN-019's mirror, shadowing, connection test and file host (CRAN-8), the upload beside an offline remote (CRAN-FIX) | the counting stub `test/cranstub` (Q-CRAN-37) with two names, one archived version and one binary, each file under 1 KB, and a second host name for files | 5.0, of which CRAN-8's four cases 0.32 [M, CRAN-8, one local run] and CRAN-FIX's case 0.08 [M, CRAN-FIX, one local run] |
| Integration `cranvirtual` | R-CRAN-020, R-CRAN-021 (CRAN-9) | the counting stub with five names and one archived version, and a local; three uploads under 1 KB | about 4 |
| e2e `e2e (cran)` | three cases, one per thing a client does differently (R-CRAN-022) | the client image (R 4.6.2 with renv, remotes and pak, 995 MB on `linux/arm64`); two source packages of one R function, built by the test (a few hundred bytes each); the stub as upstream | the go test 39.7 s, the step 114 s [M, CRAN-12]; the leg about 10 runner-minutes [I, [test-cost.md](../../developer/test-cost.md)] |

- **The e2e cases** (Q-CRAN-36), in the client pod with a home of its own per case, the stack's CA mounted and named in `CURL_CA_BUNDLE`
  (and in `async_http_cainfo` for pak), the netrc line and the profiles the client setup renders, and `repos = c(CRAN = <virtual>)` over
  a local (the deploy target) and a remote of the stub; what each client asked is read from Quader's request records (R-OPS-010):
  (1) **R**: the test uploads `acmehello` 1.0.0 from its own process (the upload by curl is proven in `cranlocal`, and the image carries
  no `curl` program, so renv downloads with R's libcurl as a plain installation does); `acmehello`'s `Imports` names the stub's
  `tinystub`; `install.packages("acmehello")` reads
  Quader's `PACKAGES.rds` and installs both with `options(netrc)`; with a revoked token Quader answers the index `401` and R finds no
  package (`install.packages` does not print the status).
  (2) **remotes and renv**: `acmehello` 1.1.0 uploaded; `remotes::install_version("acmehello", "1.0.0")` finds it through Quader's
  `Meta/archive.rds`; `renv::snapshot()` writes a lockfile whose `URL` is the virtual's without a credential; `renv::restore()` into an
  empty library installs 1.0.0 from `Archive/`.
  (3) **pak** with R-CRAN-023's options: `pak::pkg_install("acmehello")` reads `PACKAGES.gz` with Basic from the netrc file and takes
  both packages from Quader, and a second resolution sends `If-None-Match` and gets `304`. No request leaves the cluster (the pod's
  network policy allows the stack alone); the two hosts renv and pak ask of their own accord are refused in the pod at once (Q-CRAN-96).
- The set is `cran`; it runs on a push only when CRAN's own files or its pins change (the list `cran` of `.github/scripts/e2e-legs.sh`:
  its package and data port, its test upstream, test and client, and the word rule, which takes CRAN's wiring, backup fix-up, queries,
  migration and the OpenPGP scheme's `cran.go` and no file of another format [V]), and in the nightly as `format-cran`. Its client image is the official `r-base`
  image pinned by digest with renv, remotes and pak at the pins of `tools/versions.env`, each with its SHA-256, and the forwarder of every
  client image (`test/e2e/cranclients`, the set `cran` of `.github/scripts/client-images.sh`).
- **Not a test**: pak's `<pkg>@<ver>` (its solver refused the stand-in's archived version, cause not found [V-run]); the binary types
  and `R_PLATFORM_PKGTYPE`, whose requests R 4.6.2 sent were logged on 2026-12-20 [V-run] and are proven in the integration tier; CRAN's
  full index and `archive.rds` through the renderers, a measurement taken once by CRAN-7 and written down in H-4425, never a test.

## Changes to other pages

Made in this change: the presets' rows in R-REPO-062's table and the sentence on their probe
([repositories-and-proxy.md](../repositories-and-proxy.md)); R-SIG-002's row ([signatures.md](../signatures.md)); OSV's `CRAN` in
R-VULN-003 ([vulnerability-scanning.md](../vulnerability-scanning.md)); the page's rows in [spec/README.md](../README.md). Made by the
packages that build the format (the plan's checklist): R-ARCH-003's tree, R-ARCH-005's route row, R-API-079's row and R-AUTH-033's row
(CRAN-4); R-MAL-016's row, R-SIG-044's and R-SIG-063's rows, R-STOR-071's row (CRAN-6); R-REPO-065's probe row, R-REPO-041's MD5 and
`require` row, R-OPS-049's row, the hint `cranIndex` of Q-CUR-166's table and Q-ARCH-1458, and R-REPO-066's preset repositories, which
the registered presets bring, with their words of R-UI-272 and `cran` in the API's `RemoteFormatName` (R-ARCH-010) (CRAN-7); R-VULN-003's ecosystem list, its attribution of `RSEC-` and its acceptance list, R-VULN-010's
default `public_upstreams`, R-VULN-038's list of formats without a runtime and the formats R-EP-018 names, R-API-086's and R-API-087's
rows (CRAN-10); R-ARCH-008's contract block and table and Q-ARCH-1462, R-REPO-024's own stages, R-REPO-048's and R-REPO-051's lists of
formats and R-OPS-049's mirror column (CRAN-8).

## Deferred

| Catalog ID | Priority | Note |
|---|---|---|
| PKG-CRAN-010 | P2 | Moving archives to the standard location: Quader keeps archived versions in CRAN's standard location from the start and never stored them elsewhere (R-CRAN-009, Q-CRAN-8), so there is nothing to move and no switch to need it. |

## Security notes

- **No byte of an upstream's RDS reaches a client.** `readRDS` of a crafted stream ran code before R 4.4.0 (CVE-2024-27322) and still
  builds any object it describes. Quader never reads an upstream's `PACKAGES.rds` (R-CRAN-015), reads an upstream's `Meta/archive.rds`
  with a strict reader that refuses every type but plain vectors and lists (R-CRAN-018), and writes every RDS stream it serves itself
  (R-CRAN-005, R-CRAN-009).
- **An index says only what Quader parsed.** Every index is rendered from parsed fields (R-CRAN-005), so a DESCRIPTION or an upstream's
  entry cannot add a record or a field by a crafted line; an entry whose file would leave the repository's root is dropped (R-CRAN-016).
- **`Authors@R` is never evaluated**: it is R code; the screens show `Author` and `Maintainer` as written (R-CRAN-004).
- **The token stays out of URLs and logs.** R, remotes and renv print a URL with its credentials [V-run]; the setup puts the token in
  the user's netrc file and nowhere else (R-CRAN-023), and a credential never follows a redirect to another host (R-CRAN-006).
- **Dependency confusion.** A virtual repository answers a name a local holds from the local alone (R-CRAN-020, R-REPO-023), and the first
  upload of a name a remote serves is a `manage` holder's decision (R-REPO-048). The setup names Quader's repository `CRAN` and keeps pak
  from adding its own (R-CRAN-023).
- **A remote's file is what its index says**, by `SHA256` where the upstream gives it and by `MD5sum` otherwise (R-CRAN-017): MD5 finds
  a damaged or swapped file on the way, not a collision an attacker crafted; whoever controls the upstream's index controls its files as
  for the client itself.
- **Anonymous callers are challenged** for what they may not read (`401`, never `404`), so a private repository's names stay hidden
  (R-CRAN-006).
- **Package files are untrusted input**: read in a stream within bounds, never extracted (R-CRAN-004).

## Decisions

Each question below was decided by the development agent from the listed options; the choices stand until the owner objects.

### Q-CRAN-1 · A format of its own at `/api/cran/`

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: files of shared packages named after a format start its e2e leg by the word rule of `e2e-legs.sh`
([e2e-legs.sh](../../../.github/scripts/e2e-legs.sh) [V]); the word `cran` matches no tracked file below `internal/` and `cmd/` today [V].
R names its default repository `CRAN`, and the catalogue calls the format so.

| Option | For | Against |
|---|---|---|
| (a) ID `cran`, directories `internal/formats/cran` and `internal/formatdata/cran`; a shared package's file for the format carries the word `cran` (chosen) | The name every R user knows for the layout, the name R gives its repository; the word rule works as it is | A Bioconductor remote is a "CRAN repository" on the screen, as R itself treats every repository of this layout |
| (b) ID `r` or `rpkg` | Names the language, not one upstream | The word rule's single letter `r` would match unrelated files (`_r.go`, `/r/`) and start the leg; nobody calls the layout so |

**Choice:** (a). **Applied in the spec:** R-CRAN-001, R-CRAN-028.

### Q-CRAN-2 · Every class is a repository root R may name in `repos`

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: R takes a repository root and appends the directory `contrib.url` maps a type to (`src/contrib`, the binary trees) [V-doc];
renv, remotes and pak take the same root [V-run].

| Option | For | Against |
|---|---|---|
| (a) The repository URL is the root; the paths below it are R's and nothing else, with a strict grammar (chosen) | One URL for R, renv, remotes and pak; `type = "both"` finds a binary beside its source; a remote's URL is what R would name | The grammar must follow R's new types (R 4.6's custom binary types are already in it) |
| (b) A repository per contrib directory (sources in one, Windows binaries in another) | A smaller index per repository | R appends `src/contrib` itself; a user would list one repository per platform in `repos`, and `type = "both"` would not pair a binary with its source |

**Choice:** (a). **Applied in the spec:** R-CRAN-001, R-CRAN-002, R-CRAN-015.

### Q-CRAN-3 · R's DCF in a leaf of the format, modelled on Debian's control leaf and not shared with it

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: R's DCF and Debian's control format look alike and differ in the rules that matter for untrusted input. R takes everything
before the first `:` as a field name (`Authors@R`, `Config/testthat/edition`), compares names case-sensitively, lets a repeated field
replace the earlier one and ends a record at a line of whitespace [V-doc `dcf.c`]. Debian's leaf `internal/formats/deb/control` takes
names of `^[A-Za-z][A-Za-z0-9-]{0,63}$`, refuses a name repeated in any case and refuses a blank continuation line [V]; it is 622 lines
(`control.go`, `parse.go`, `relations.go`) and imported by Debian's format data, the architecture test and Debian's integration tests [V].
A format may not import a sibling format (`formatAllowed` of the architecture test [V]).

| Option | For | Against |
|---|---|---|
| (a) A leaf `internal/formats/cran/dcf` with R's rules: a bounded reader and a renderer that writes only what it would read back; Debian's design, bounds (R-DEB-034) and rendering from parsed fields are taken over, its code is not (chosen) | R's rules exactly, tested against R 4.6.2; Debian's built and tested code is not touched and Debian's leg does not start; the leaf is small (no relations, no ordering) | Two DCF readers in the tree, alike in about 200 lines |
| (b) Debian's leaf moved to a shared package with a dialect per format | One reader | Changes Debian's built code and starts its leg; the dialects differ in exactly the safety rules (names, case, repeats, blank lines), so a dialect flag set wrong loosens Debian's checks |
| (c) The CRAN format imports `deb/control` | No new code | Forbidden by the import rule; Debian's name rule refuses `Authors@R` |

What is not reused: Debian's relations (R's dependency syntax differs, Q-CRAN-4), the dpkg version order, the merge of `Packages`, the
`Release` files and the signed index builds of R-REPO-081. A repeated field in a DESCRIPTION is refused where R would keep the last: no
file `R CMD build` writes has one [I], and an index rendered from such a file would say what R and Quader read differently.

**Choice:** (a). **Applied in the spec:** R-CRAN-004, R-CRAN-005.

### Q-CRAN-4 · Versions and dependencies in a leaf after R 4.6.2's `package_version`

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: R compares versions part by part as numbers, `-` and `.` alike, a missing part as `0`: `1.0-2` equals `1.0.2`, `01.2` equals
`1.2`, `1.2` equals `1.2.0`, `1.0.10` is above `1.0.2.9000` [V-run]. The platform's `versionkey` leaf stores a sort key for any order a
format gives it [V].

| Option | For | Against |
|---|---|---|
| (a) A leaf `cran/version` that implements R's order and R's dependency syntax, tested against a table of R 4.6.2's answers; `versionkey` stores its key (chosen) | Exposure, advisories, cleanup and the index agree with R | One more small version leaf |
| (b) Semantic versions or Debian's order | Code that exists | `1.0-2` and `1.0.2` would be two versions, `1.2` and `1.2.0` too; an advisory's range or an exposure rule would decide otherwise than R |

**Choice:** (a). **Applied in the spec:** R-CRAN-003, R-CRAN-025, R-CRAN-026.

### Q-CRAN-5 · Facts from the DESCRIPTION as written; `Authors@R` is never evaluated

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: `Authors@R` is R code, a call of `person()` or `c(person(…), …)`; `R CMD build` derives `Author` and `Maintainer` from it and
writes them into the built DESCRIPTION [V-run]. A package file is read in a stream, never extracted (R-ARCH-028).

| Option | For | Against |
|---|---|---|
| (a) Every field kept as written; `Author` and `Maintainer` shown; `Authors@R` kept as text (chosen) | No code of an uploader is interpreted; every package `R CMD build` made shows its authors | A file made by hand with `Authors@R` alone shows no authors |
| (b) A parser of the subset of R's call syntax `person()` uses | Authors for every file | A parser of R expressions for untrusted input; the subset is open-ended (`paste0`, variables); it adds nothing for built packages |

**Choice:** (a). **Applied in the spec:** R-CRAN-004, R-CRAN-025.

### Q-CRAN-6 · Three forms rendered from one parsed form; Quader writes the RDS stream

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: R asks `PACKAGES.rds`, then `PACKAGES.gz`, then `PACKAGES` of each directory [V-doc, V-run]; pak asks `PACKAGES.gz` alone
[V-run]. `readRDS` builds whatever object a stream describes and ran code before R 4.4.0 (CVE-2024-27322). A character matrix in RDS
version 3 is a short, stable encoding; R 4.6.2's own bytes serve as fixtures [V-run]. `Meta/archive.rds` needs an RDS writer anyway
(Q-CRAN-9).

| Option | For | Against |
|---|---|---|
| (a) All three files, rendered from one parsed list; `.rds` written by Quader's writer, version 3, XDR, gzip (chosen) | R's first request is answered, no `404` per directory and session; the three never disagree; no upstream byte reaches `readRDS` | An RDS writer to keep (the format is stable since R 3.5) |
| (b) `PACKAGES` and `PACKAGES.gz` only; `.rds` answers `404` | No RDS code for the index | Every `available.packages` pays a `404` per directory first [V-run]; the writer is needed for `archive.rds` all the same |
| (c) A remote passes its upstream's `.rds` through | Cheap | Foreign RDS bytes reach every client's `readRDS`; the caller's view cannot filter it |

**Choice:** (a). **Applied in the spec:** R-CRAN-005, R-CRAN-016.

### Q-CRAN-7 · A local's index is rendered from rows at the request, through the rendition cache

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: the index job of R-REPO-081 builds signed, generational indexes for Debian, RPM and apk [V]; CRAN's index carries no signature.
Conda renders a local's index per request (Q-CONDA-7) [V]. The rendition cache keeps one render per key, per replica, 256 MiB by default,
and renders a key once under load (`RenditionCache.Load`) [V]. The catalogue entry describes a recalculation about 30 seconds later.

| Option | For | Against |
|---|---|---|
| (a) Rendered at the request under a revision per contrib directory, kept in the rendition cache (chosen) | Read-your-writes on every replica: a CI job that uploads and installs at once finds its package; no job and no state of a job | A cache miss renders the directory's entries on the request's time (a local holds hundreds to a few thousand names [I]) |
| (b) A job writes the three files after each change (R-REPO-081) | Serving is a file read | A lag after every upload; a job and its generations for an index that needs no signature |

**Choice:** (a). **Applied in the spec:** R-CRAN-008, R-CRAN-009.

### Q-CRAN-8 · The newest version of a name in the index; every version at `src/contrib/`, older ones also below `Archive/`

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: CRAN lists one version of a name per directory and keeps older sources below `Archive/<pkg>/` with `Meta/archive.rds` [V-live];
remotes, renv and pak find an older version there [V-doc, V-run]. R keeps an index it read for an hour per session [V-doc]. R's filters run
`R_version` before `duplicates` [V-doc], so an index that listed every version would let an older R pick the newest version that admits
it.

| Option | For | Against |
|---|---|---|
| (a) The newest version per name and directory in the index; every stored source at `src/contrib/<pkg>_<ver>.tar.gz`, and below `Archive/` when not the newest (chosen) | CRAN's layout, which every client's archive lookup reads; a session's index up to an hour old still finds its file | An R older than the newest version's `Depends: R (>= …)` finds the name not available, although an older version would fit |
| (b) Every version in the index | An older R installs the newest version that admits it | renv's and pak's handling of several versions of a name in one index is untested [I]; no public repository does it; the index grows with every version |
| (c) Older versions moved to `Archive/` alone | CRAN's exact behaviour | A client whose cached index names the moved file gets `404` within the hour |

**Choice:** (a). **Applied in the spec:** R-CRAN-002, R-CRAN-005, R-CRAN-008, R-CRAN-009, Deferred.

### Q-CRAN-9 · `Meta/archive.rds` is served in every class, rendered by Quader

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: `remotes::install_version` says "couldn't find package" without the file [V-run]; renv reads it for a name no longer current
[V-doc]; remotes and renv use the row names `<pkg>/<pkg>_<ver>.tar.gz` and their order, pkgcache the row names and `mtime` [V-doc]. CRAN's
file is a named list of data frames with `file.info`'s columns, `uid`, `gid`, `uname` and `grname` among them [V-live]. Nothing reads
`Meta/current.rds` but CRAN's own tools [V-doc].

| Option | For | Against |
|---|---|---|
| (a) Served, with the columns `size`, `isdir`, `mode`, `mtime`, `ctime` and `atime` (chosen) | An archived version installs by its version with remotes, renv and pak; no owner or user name of the server is invented | A writer for a list of data frames beside the matrix |
| (b) Not served | No code | `install_version` fails; renv cannot restore a name that left the index |
| (c) Every column of CRAN's file | A copy of CRAN's shape | `uid` to `grname` mean nothing for Quader and nothing reads them |

**Choice:** (a). **Applied in the spec:** R-CRAN-009, R-CRAN-018.

### Q-CRAN-10 · A well-formed contrib directory answers an empty index in a local and a virtual

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: a directory without an index gives R's warning "unable to access index for repository" in every session that reads it [V-run];
R on Windows and macOS reads a binary directory with `type = "both"` [V-doc]; a repository of source packages is the common case.

| Option | For | Against |
|---|---|---|
| (a) An empty index for every directory R-CRAN-002's grammar admits; a remote answers what its upstream answers (chosen) | No warning per session for a repository that holds sources only; `type = "both"` falls back to the source quietly | A directory nobody uploads to answers `200` |
| (b) `404` for a directory without packages | Says what is there | Every Windows and macOS user of a source repository sees a warning in each session |

**Choice:** (a). **Applied in the spec:** R-CRAN-002, R-CRAN-008, R-CRAN-020.

### Q-CRAN-11 · Basic and Bearer are read; the setup puts the token in a netrc file

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: R 4.6 reads a netrc file with `options(netrc)` [V-doc, V-run]; R, remotes and renv print a URL with its credentials [V-run];
`install.packages(…, headers = …)` sends a header to the index and the files of that call [V-run]; pak takes a password from a netrc file
for a URL that names a user [V-run]; no client sends a credential across a redirect to another host [V-run, I: pak].

| Option | For | Against |
|---|---|---|
| (a) Basic with any user and Bearer read on every path; the setup writes `machine <host> login <user> password <token>` into the user's netrc file (chosen) | Every client of R 4.6 reads it; the token stays out of URLs, commands, lockfiles and logs | R before 4.6 has no netrc |
| (b) Credentials in the repository URL as the plain path | Every R version | Printed in every progress line [V-run] (H-4418 for those who still use it) |
| (c) `headers = c(Authorization = "Bearer <token>")` as the plain path | R before 4.6 | Only the calls given it send it; renv and pak do not take it |

**Choice:** (a). **Applied in the spec:** R-CRAN-006, R-CRAN-023.

### Q-CRAN-12 · A refusal is one sentence of plain text

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: R shows the status line, never a body [V-run]; curl shows the body with `--fail-with-body`; the screen's upload shows what the
server says.

| Option | For | Against |
|---|---|---|
| (a) `text/plain` with one English sentence; the Bastion's shape `text` (chosen) | What curl and the screen show is read as it stands | R's user sees the status alone, as with any server |
| (b) A JSON problem document | Machine-readable | No R client reads it; curl prints braces |

**Choice:** (a). **Applied in the spec:** R-CRAN-007, R-CRAN-027.

*Amended on 2026-12-21 ([Q-CRAN-51](#q-cran-51--a-refusals-line-carries-its-code-and-a-missing-path-answers-as-every-missing-resource)):* the
line carries the code before the sentence, and a missing path answers as every missing resource.

### Q-CRAN-13 · An upload is a `PUT` at the path R reads; no deploy route of its own

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: CRAN has no upload protocol; packages reach CRAN by a web form and a person's review. The format contract offers a `RawDeployer`
[V]. curl appends the file's name to a URL that ends with `/` [V-doc].

| Option | For | Against |
|---|---|---|
| (a) `PUT` at `src/contrib/<file>` or the binary's directory, below `<repo>` and at `/files/` as Conda's (chosen) | `curl --netrc -T <file> <repo>src/contrib/` is the whole line; the path is the address R reads; any tool that uploads by a plain `PUT` works | A binary's uploader names its directory (the screen proposes it, Q-CRAN-16) |
| (b) A `POST` with parameters at a route of its own | Quader picks the directory | A second address to document and authorize; curl's form syntax in every CI |

**Choice:** (a). **Applied in the spec:** R-CRAN-010, R-CRAN-011.

### Q-CRAN-14 · A binary's directory must agree with its `Built`

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: a binary's `Built` is `R <x.y.z>; <platform>; <time>; <OS type>`, the platform empty for a package without compiled code
(`Built: R 4.6.2; ; …; unix` [V-run]). A binary built for another R minor version is not meant to load in this one [I].

| Option | For | Against |
|---|---|---|
| (a) The R minor version, the OS type and, where `Built` names one, the platform agree with the directory (chosen) | A misplaced binary is refused at the upload, not at every user's install | A binary without a platform is taken in any directory for its archive, R version and OS type |
| (b) The directory as the uploader names it | Nothing to check | A binary for R 4.5 below `4.6` breaks the installs of every user of that directory |

**Choice:** (a). **Applied in the spec:** R-CRAN-011, R-CRAN-013.

### Q-CRAN-15 · A version is uploaded once; versions R holds equal are one; no tombstone

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: renv records a package's repository and version, no digest [V-doc]; `1.0-2` and `1.0.2` are equal to R [V-run]; a CI step is
retried.

| Option | For | Against |
|---|---|---|
| (a) The same bytes again pass, other bytes `409`; equal versions are one; a delete frees the version (chosen) | A retried step passes; R never meets two files it cannot tell apart; a broken upload can be replaced after a delete | A client that installed the deleted bytes is not told of the new ones |
| (b) An upload replaces the stored file | Simple for the uploader | One version, two contents, and an index cached for an hour names the old `MD5sum` |
| (c) A tombstone after a delete | No version ever returns | No client would notice it; it blocks the repair of a broken upload |

**Choice:** (a). **Applied in the spec:** R-CRAN-003, R-CRAN-012.

### Q-CRAN-16 · The screen's upload proposes the path

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: a source package's path follows from its name; a binary's from its archive and `Built`, except the macOS build, which `Built`
does not name (`big-sur-x86_64`, `big-sur-arm64`, `sonoma-arm64` for R 4.6 [V-live, V-doc]).

| Option | For | Against |
|---|---|---|
| (a) The path proposed from the file; the macOS build chosen from the builds of that R minor version or typed (chosen) | A plain user drops a file and confirms | A list of macOS builds per R minor version to keep in the format's data |
| (b) A free field for the path | No data to keep | The plain user must know R's tree |

**Choice:** (a). **Applied in the spec:** R-CRAN-013, R-CRAN-024.

### Q-CRAN-17 · Encodings UTF-8, latin1 and latin2; others refused

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: a DESCRIPTION not in ASCII names its `Encoding`; R 4.6.2's manual calls `latin1` and `UTF-8` the portable names [V-doc
`R-exts.texi`]. `golang.org/x/text` is a direct dependency [V], whose `charmap` covers Latin-1 and Latin-2.

| Option | For | Against |
|---|---|---|
| (a) `UTF-8`, `latin1` and `latin2`, kept as UTF-8 (chosen) | The manual's portable names, and `latin2` for older packages that name it [I], at the cost of one table of a module the tree has | A package in another encoding is refused |
| (b) Every encoding a converter knows | Nothing refused | A converter table per encoding for untrusted input, and no test for most |
| (c) UTF-8 alone | No conversion | Older packages in latin1 refused |

**Choice:** (a). **Applied in the spec:** R-CRAN-004.

### Q-CRAN-18 · A remote reads `PACKAGES.gz`, else `PACKAGES`, never the upstream's `.rds`

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: CRAN's `src/contrib` index is 2,013,384 bytes as `.gz`, 1,471,896 as `.rds`, 7,625,452 plain [V-live]; Bioconductor and
R-universe serve all three [V-live].

| Option | For | Against |
|---|---|---|
| (a) `PACKAGES.gz`, then `PACKAGES` on `404` (chosen) | One DCF parser for every upstream; no foreign RDS stream is read | One more request for an upstream with the plain file alone |
| (b) `.rds` first, as R does | 27 % fewer bytes | An RDS reader for a foreign matrix, the input class of CVE-2024-27322 |

**Choice:** (a). **Applied in the spec:** R-CRAN-015.

### Q-CRAN-19 · A remote's served index is re-rendered: entries leaving the root dropped, a `Path` query removed, held names kept

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: R joins the directory, an entry's `Path` and its `File` [V-doc]. R-universe writes `Path: <file>?sha256=<hex>&file=` [V-live];
pak's own binary repository writes `File: ../../../../../linux-gnu/<arch>/<file>` [V-run]; CRAN writes `Path: 4.7.0/Recommended` for 15
entries [V-live].

| Option | For | Against |
|---|---|---|
| (a) Every entry re-rendered from parsed fields; a `Path` or `File` that leaves the root dropped; a query removed with the `Path`; held names kept (chosen) | No upstream byte reaches a client unparsed; no file outside the remote's root; R-universe works through Quader; the caller's view filters it | An upstream whose files truly lie outside its root cannot be served (H-4412) |
| (b) The stored document passed through | Cheap | No caller's view; a crafted entry reaches R; `?sha256=…` paths reach Quader as queries |

**Choice:** (a). **Applied in the spec:** R-CRAN-016.

### Q-CRAN-20 · A remote's file is checked against its entry's `SHA256`, else its `MD5sum`

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: R never checks `MD5sum` at a download [V-doc]; CRAN and Bioconductor give `MD5sum` alone, R-universe `SHA256` [V-live]. The
contract's `BeforeArtifact` announces `Digests{SHA256, SHA512, SHA1, MD5}` and a format may declare `ChecksumAlwaysVerified` [V].

| Option | For | Against |
|---|---|---|
| (a) `SHA256` where given, else `MD5sum`; `ChecksumAlwaysVerified` (chosen) | A damaged or swapped transfer is refused before every user installs it; CRAN's files are checked at all | MD5 finds damage, not a crafted collision; a file without an entry is stored unchecked |
| (b) No check, as R | Nothing to do | A truncated file is stored once and served to everyone |
| (c) `SHA256` alone | A strong digest | CRAN and Bioconductor unchecked |

**Choice:** (a). **Applied in the spec:** R-CRAN-017.

### Q-CRAN-21 · A remote's `Meta/archive.rds` is read by a strict, bounded reader and rendered anew

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: CRAN's file is 5,885,881 bytes of gzip, 38,150,453 inflated, a named list of 28,856 data frames [V-live]; Bioconductor and
R-universe have none [V-live]. A stream may describe closures, environments and promises; R before 4.4.0 ran code from one
(CVE-2024-27322).

| Option | For | Against |
|---|---|---|
| (a) A reader that takes only `NULL`, lists, plain vectors, attributes and symbols, within 256 MiB, 2,000,000 nodes and a depth of 16; the served file written by R-CRAN-009's writer (chosen) | Archived CRAN versions install through Quader with remotes, renv and pak; no foreign RDS byte reaches a client | An RDS reader to keep; re-rendering CRAN's file costs CPU on a cache miss (H-4425) |
| (b) The upstream's file passed through | Cheap | Foreign RDS bytes reach every client's `readRDS` |
| (c) The stored versions alone | No reader | `install_version` of a version the remote never stored fails |

**Choice:** (a). **Applied in the spec:** R-CRAN-018. The node bound and what counts as a node: Q-CRAN-42.

### Q-CRAN-22 · An index is fresh for 600 s; an absence is kept 600 s

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: CRAN's index carries `max-age=1800` with an `ETag` and `Last-Modified` [V-live]; Bioconductor's `max-age=30`, R-universe's
`max-age=60` [V-live]; R reads an index once an hour per session [V-doc].

| Option | For | Against |
|---|---|---|
| (a) 600 s, renewed with `If-None-Match` or `If-Modified-Since` (chosen) | A new release is seen within ten minutes; a renewal is a `304` | More requests than CRAN's `max-age` asks |
| (b) The upstream's `max-age` | Polite | A request every 30 s per directory to Bioconductor |
| (c) A day | Fewest requests | A new release unseen for a day |

**Choice:** (a). **Applied in the spec:** R-CRAN-015, R-CRAN-018.

### Q-CRAN-23 · Presets: the CRAN cloud mirror and three Bioconductor repositories at one release; no R-universe

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: R 4.6.2's `repositories` file names CRAN, Bioconductor's `bioc`, `data/annotation` and `data/experiment`, and three smaller
repositories (`CRANextra`, `R-Forge`, `rforge.net`) [V-run]; Bioconductor's `config.yaml` pairs release 3.24 with R 4.6 and devel 3.25
with R 4.7 [V-live]; `packages/release/` is an alias that moves with each release [V-live]. R-universe is one host per owner [V-live]. The
owner's rule offers the well-known public upstreams as one-click choices.

| Option | For | Against |
|---|---|---|
| (a) `cran` (default) at `https://cloud.r-project.org/`; `bioconductor`, `bioconductor-annotation` and `bioconductor-experiment` at 3.24, raised by the Quader release after a Bioconductor release; no R-universe preset; no terms (chosen) | The upstreams R itself names; one release that fits the R users of the day | Users of an older R need another Bioconductor version, typed by hand |
| (b) Bioconductor's `release` alias | Never stale | On Bioconductor's release day the remote serves the next R's packages to the R it served yesterday [I] |
| (c) No Bioconductor preset | Nothing to raise | Against the owner's rule for the well-known upstreams |
| (d) An R-universe preset (`cran.r-universe.dev`) | One more click | No single R-universe exists; that host holds CRAN's packages built again, beside the real CRAN preset |

`workflows` and `books` of Bioconductor stay without a preset: R's own file does not name them [V-run]. `CRANextra`, `R-Forge` and
`rforge.net`, which it does name, stay without one too: each serves few packages beside CRAN [I], and any of them is a remote by its URL.

**Choice:** (a). **Applied in the spec:** R-CRAN-019, R-CRAN-024.

### Q-CRAN-24 · The connection test asks the index, then the head of one file

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: R-UI-288 asks a test that shows its stages and ends with the protocol's own; R-universe redirects every file to
`r2.ropensci.org` [V-live], which a remote fetches only as an extra host.

| Option | For | Against |
|---|---|---|
| (a) `GET src/contrib/PACKAGES.gz` (else `PACKAGES`), parsed; then `HEAD` of the first entry's file, naming the host of a redirect (chosen) | The file host to add is named before the first install fails | One request more |
| (b) The index alone | Fewer requests | An R-universe remote passes the test and fails at every file |

**Choice:** (a). **Applied in the spec:** R-CRAN-019. The `HEAD` became a `GET` held to the entry's sum (Q-CRAN-76), and no host has to be
added (Q-CRAN-78).

### Q-CRAN-25 · The catalogue reads the stored source index

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: a CRAN mirror serves files and no search interface [I]; CRAN's index has no `Title` or `Description` [V-live].

| Option | For | Against |
|---|---|---|
| (a) `Lookup` by exact name and `Search` by a name that contains the term, ignoring case, the first 100 by name, from the stored index (chosen) | One stored document; no other upstream service | A search finds names, not titles |
| (b) A search of titles | Finds a package by its purpose | The index has no titles; a file per name would be fetched |

**Choice:** (a). **Applied in the spec:** R-CRAN-019.

### Q-CRAN-26 · A mirror takes literal names and fetches the current source

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: CRAN lists 26,159 names [V-live]; a binary exists per R minor version and platform.

| Option | For | Against |
|---|---|---|
| (a) The names the include patterns name literally; each pass the current source package of each (chosen) | Bounded; a pattern never mirrors CRAN | Binaries and archived versions come with the first client that asks (H-4426) |
| (b) Every binary of the current R as well | Windows and macOS users served from the store at once | Three more files per name, for an R minor version the mirror must guess |
| (c) Patterns over the whole index | Flexible | `*` mirrors CRAN |

**Choice:** (a). **Applied in the spec:** R-CRAN-019.

### Q-CRAN-27 · A virtual takes each name from the first member that lists it, after claims

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: R's `duplicates` filter keeps the highest version of a name over every repository a session names [V-doc]. R-universe serves
development versions such as `1.0.2.9000` above CRAN's releases [V-live]. Claims keep a remote away from a name a local holds (R-REPO-023).

| Option | For | Against |
|---|---|---|
| (a) Per name and directory, the entries of the first member in resolution order that lists the name (chosen) | The owner of the virtual decides by the order; a CRAN member before an R-universe member keeps releases ahead of development versions; claims settle dependency confusion first | A later member's newer version is not in the index |
| (b) The highest version over all members | As R treats several repositories | A development version wins over a release; an unclaimed internal name loses to a public one |
| (c) Every member's entries, R picks | No merge logic | The same as (b), with more bytes |

**Choice:** (a). **Applied in the spec:** R-CRAN-020.

### Q-CRAN-28 · A virtual's index is merged at the request and cached under its members' states

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: R-REPO-020 caches a virtual's merged metadata under its members' states [V]; Conda builds a virtual's classic index by a job
(Q-CONDA-15) [V]. CRAN's plain index is 7,625,452 bytes [V-live], below an eighth of the rendition cache's 256 MiB [V].

| Option | For | Against |
|---|---|---|
| (a) Merged at the request under each local member's directory revision and each remote member's stored document (chosen) | An upload to a local member is in the virtual's next index on every replica; no job | A cache miss merges up to CRAN's 26,159 entries on the request's time [I: a fraction of a second] |
| (b) A job per virtual and directory | Serving is a read | A lag after each upload and after each remote renewal; a job per directory |

**Choice:** (a). **Applied in the spec:** R-CRAN-020.

### Q-CRAN-29 · An upload through a virtual goes to its deploy target

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: R-REPO-021 defines a virtual's deploy target for every format [V].

| Option | For | Against |
|---|---|---|
| (a) A `PUT` and the screen's upload below the virtual go to its target (chosen) | One URL for a team's CI and its installs | — |
| (b) A virtual refuses uploads | No routing | Two URLs in every CI |

**Choice:** (a). **Applied in the spec:** R-CRAN-021.

### Q-CRAN-30 · Linux binaries: R 4.6's own layout in every class; a binary root of its own is a remote of that root

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: R 4.6 brought custom binary types, `<system>.binary.<build>` read from `bin/<system>/<build>/contrib/<x.y>` and set by
`R_PLATFORM_PKGTYPE` [V-doc, V-run]. CRAN's `bin/linux/` holds builds of R itself, no package binaries [V-live]. R-universe serves Linux
binaries as repository roots of their own [V-live]. Public services that build Linux binaries of CRAN's packages are said to choose the
bytes of one source path by the client's `User-Agent` [I: not checked].

| Option | For | Against |
|---|---|---|
| (a) R 4.6's layout served in every class and uploaded by CI; a root of its own is a remote of that root; services that choose by `User-Agent` out of scope (chosen) | What R defines is served; a team's own Linux builds work; nothing guesses an agent | A remote of such a service stores what it sends Quader's request (H-4411) |
| (b) The client's `User-Agent` forwarded and the file stored per agent | Such services' binaries through Quader | One path, several contents; a cache key per agent; the once-rule no longer holds |
| (c) Linux binaries out of scope | Less to build | R 4.6 made them part of R |

**Choice:** (a). **Applied in the spec:** R-CRAN-002, R-CRAN-011.

### Q-CRAN-31 · Advisories from OSV's `CRAN`, in R's order

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: OSV's `CRAN` holds 14 records of the R Consortium's advisory database (`RSEC-`, Apache-2.0) for 10 packages, with `ECOSYSTEM`
ranges and the purl `pkg:cran/<name>` [V-live]; OSV has no Bioconductor ecosystem [V-live].

| Option | For | Against |
|---|---|---|
| (a) The ecosystem `CRAN`, names as R writes them, ranges in R's order; the record's source named (chosen) | The one source of R advisories; R's order decides what is affected | Few records; Bioconductor not covered (H-4414) |
| (b) No advisories | Nothing to build | A known vulnerable version unmarked |

**Choice:** (a). **Applied in the spec:** R-CRAN-025.

### Q-CRAN-32 · No runtime

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: R-VULN-038 lists formats without a runtime; endoflife.date has no product of R (`r` and `r-lang` answer `404`) [V-live].

| Option | For | Against |
|---|---|---|
| (a) No runtime; `Depends: R (>= …)` is shown as a requirement (chosen) | No end-of-life source to cite | An old R requirement is not judged |
| (b) A runtime R from R's release list | R's age shown | R publishes no end-of-life policy [I]; a list to keep by hand |

**Choice:** (a). **Applied in the spec:** R-CRAN-001, R-CRAN-025.

### Q-CRAN-33 · Exposure by name, version and R's conditions

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: R-EP-012's dimensions; R writes a condition as `(>= 1.2)` [V-doc].

| Option | For | Against |
|---|---|---|
| (a) `packages` and `versions` with a `range` in R's form; no pre-releases, no tags (chosen) | An R user's own syntax | — |
| (b) Names alone | Less code | An endpoint cannot hide a version |

**Choice:** (a). **Applied in the spec:** R-CRAN-026.

### Q-CRAN-34 · R 4.6's `SHA256.sig` is verified against the publishers' keys an administrator trusts

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: R 4.6 packages may carry `SHA256` and a detached OpenPGP signature `SHA256.sig`, checked by R at install against keyrings
[V-doc]; CRAN's tarballs carry neither [V-live]; the tree has an OpenPGP leaf (`internal/openpgp`) [V].

| Option | For | Against |
|---|---|---|
| (a) The scheme `r-sha256`, verified with R-SIG-022's publisher anchors; `SHA256` sums always checked (chosen) | R's own signature shown where present; a damaged package refused | No CRAN package carries one today; an administrator trusts each key (H-4422) |
| (b) Not read | Nothing to build | A signature R checks is invisible in Quader |
| (c) Quader signs each package | Every package signed | Changes an uploaded file's bytes; R checks only keys a user installs |

**Choice:** (a). **Applied in the spec:** R-CRAN-004, R-CRAN-027.

### Q-CRAN-35 · The setup names one repository `CRAN`, keeps the token in the netrc file and sets three options of pak

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: pak adds a `CRAN` of its own default host when `repos` names none, adds Bioconductor unless `pkg.use_bioconductor = FALSE`, asks
`METADATA2.gz` of another host by default and updates its system-requirements database from a Git repository [V-doc, V-run]; renv writes
the repository's name into `renv.lock` [V-run]; R asks for a mirror when `CRAN` is `@CRAN@` [V-doc].

| Option | For | Against |
|---|---|---|
| (a) `repos = c(CRAN = "<repo>")`; the netrc file; pak's `pkg.use_bioconductor = FALSE`, `pkg.cran_metadata_url = "<repo>"`, `pkg.sysreqs_db_update = FALSE` (chosen) | Every request stays with Quader; one name in every lockfile | pak shows sizes as unknown; its system-requirements database is the one it shipped with |
| (b) A name of Quader's own (`QUADER`) | Says where it points | pak adds a public `CRAN` beside it |
| (c) pak's defaults | Fewer lines | pak sends requests outside Quader |

**Choice:** (a). **Applied in the spec:** R-CRAN-022, R-CRAN-023. The set `cran` showed later that pak still fetches one file of
github.com at every metadata update, which no option turns off (H-4614); its repositories and metadata stay with Quader.

### Q-CRAN-36 · The e2e set: three cases in the official `r-base` 4.6.2 image with renv, remotes and pak pinned

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects. Built
(2026-12-21, package CRAN-12): [test/e2e/cranclients](../../../test/e2e/cranclients), [cran_test.go](../../../test/e2e/cran_test.go);
pak's binary comes from ghcr.io by its digest, the address pak's own repository names, as that repository keeps only the current release.

Context: `r-base:4.6.2` for `linux/amd64` is 404,936,410 bytes compressed in 6 layers, `rocker/r-ver:4.6.2` 435,174,649 [V-live]; the
image has no `curl` program, so renv downloads with R's libcurl [V-run]. The owner's rule: one small case per thing a client does
differently, and a set that only the format's own files start.

| Option | For | Against |
|---|---|---|
| (a) `r-base` by digest with renv 1.3.1, remotes 2.5.0 and pak 0.11.2, each pinned with its SHA-256; three cases: R, remotes with renv, pak (chosen) | The official image, the smaller of the two; each difference once | About 405 MB on a node's first pull |
| (b) `rocker/r-ver` | A pinned R and system libraries | 30 MB more [V-live]; its default `repos` points R at a snapshot service outside Quader [I] |
| (c) One case per client and class | Wide | Twelve cases where three show every difference; against the owner's rule |

**Choice:** (a). **Applied in the spec:** R-CRAN-028.

### Q-CRAN-37 · The integration tier uses a counting stub, `test/cranstub`

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: every remote format has a stub on `test/stubkit` (`test/pubstub`, `test/condastub`, …) [V]; tests run before a release and never
against the network.

| Option | For | Against |
|---|---|---|
| (a) A stub on `test/stubkit` with two names, one archived version, one binary and `archive.rds`, counting requests (chosen) | No network; the periods and single flight asserted by counts; kilobytes | Its answers follow the live ones of 2026-12-20, not today's |
| (b) A recorded subset of CRAN | Real bytes | Megabytes, and still a recording |
| (c) The live CRAN | Real | Flaky, slow, and against the rule that nothing runs against the network |

**Choice:** (a). **Applied in the spec:** R-CRAN-015 to R-CRAN-021, R-CRAN-028.

### Q-CRAN-38 · R's DCF read as R reads it, refused where R's reading cannot be said back

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-1 — selected from the options below; it stands until
the owner objects. Built: [dcf.go](../../../internal/formats/cran/dcf/dcf.go), [render.go](../../../internal/formats/cran/dcf/render.go).

Context: R 4.6.2's `read.dcf` (`dcf.c`) maps CR and CRLF to a line feed, skips a line that starts with `#` wherever it stands, folds a
value (each continuation line without its blanks, " ." an empty line joined only before a next line of the field) unless the caller keeps
it white, and takes any bytes before the first `:` as a name. A " ." that ends a folded field is carried into the next field's first
continuation line, and a repeated field keeps the last value [V-run, the leaf's table]. Quader renders every index from parsed fields
(R-CRAN-005).

| Option | For | Against |
|---|---|---|
| (a) R's rules where they are unambiguous: CR, comments, folding and keep-white as R; refused with the field and the line: a field repeated, a name that is not 1 to 128 bytes of printable ASCII without `:`, a field that ends with " .", a control character but a tab. The renderer writes for R's default reading of an index, " ." after an empty first line (chosen) | Every value read is the value R reads, every rendered byte reads back in R [V-run]; a DESCRIPTION cannot carry a name or a value into a screen or an index that R would read otherwise | A hand-made DESCRIPTION R accepts can be refused (H-4490) |
| (b) Debian's syntax: no comments, a CR refused, names `[A-Za-z][A-Za-z0-9-]` | The rules of a built leaf | Refuses `Authors@R`, `Config/testthat/edition` and comments R ignores |
| (c) R's reading byte for byte, nothing refused | Accepts what R accepts | A repeated field, a name with spaces and a carried " ." would reach an index that R reads differently from what Quader stored |

**Choice:** (a). **Applied in the spec:** R-CRAN-004, R-CRAN-005.

### Q-CRAN-39 · A dependency field read leniently where R is lenient and refused where R is silent

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-1 — selected from the options below; it stands until
the owner objects. Built: [deps.go](../../../internal/formats/cran/version/deps.go).

Context: `tools:::.split_dependencies` splits at `,`, takes the leading `[[:alnum:].]+` as the name and needs white space after the
operator; whatever follows `)` is dropped. R's `R_version` filter removes all white space first, so `R (>=4.1)` is read there
[V-doc `tools/R/utils.R`, `utils/R/packages.R`]. `install.packages` passes over empty entries; Writing R Extensions also allows
`R (>= r56550)`, a revision of R's sources.

| Option | For | Against |
|---|---|---|
| (a) White space free, also between operator and version; empty entries passed over; refused with entry and byte: text after an entry, a name that is not a package name or `R`, an operator other than the six, a version `package_version` refuses, a revision of R; at most 1,000 entries (chosen) | Reads every field R installs from; a malformed field is named where it breaks | `R (>= r56550)` is not read (H-4491) |
| (b) `.split_dependencies`'s expressions as they are | R's own code | Refuses `(>=4.1)` that R's filter reads, accepts `pkg (>= 1.0) junk` |
| (c) Writing R Extensions' form strictly (a space after the operator, no empty entry) | One form | Refuses packages R installs, as `Imports: a, b,` |

**Choice:** (a). **Applied in the spec:** R-CRAN-003.

### Q-CRAN-42 · The strict reader counts every object it builds

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-2 — selected from the options below; it stands until
the owner objects. Built: `Limits` and `DefaultLimits` of [read.go](../../../internal/formats/cran/rds/read.go).

Context: R-CRAN-018 named 2,000,000 nodes. CRAN's `Meta/archive.rds` of 2026-12-21 (5,886,088 bytes, 28,857 packages, 185,560 files)
makes 519,446 vectors, 1,191,552 strings and 202,008 attributes; counted as every object built it holds between 1,910,000 and 1,920,000
nodes, 4 % under that bound, and counted as every item of the stream (references and the NULL that ends an attribute list included) it is
past it [M]. It grows by three strings per archived version and some 45 objects per new package [I]. The reader holds a vector in
about 150 bytes and a string in 24 bytes and its text, so the byte bound alone lets tiny items multiply the work and the memory of a read.

| Option | For | Against |
|---|---|---|
| (a) Every object the reader builds counts (a vector, a list, a NULL, each element of a character vector or a list, each attribute, each symbol; a reference to a symbol read before builds nothing), 12,000,000 ([Q-CRAN-45670](#q-cran-45670--the-archives-node-bound-is-12000000-what-1000000-files-make), chosen) | CRAN's file makes a sixth of the bound; an archive is not read whole, and what its read holds is charged as it is built (Q-CRAN-121) | The count alone does not bound the memory of a value read whole |
| (b) The same count, 2,000,000 | Less memory at the bounds | CRAN's file is refused once it grows by 4 %, and every CRAN remote loses its archived versions |
| (c) Vectors, lists and attributes only, 2,000,000; strings bounded by bytes | CRAN's file at about 721,000 | 256 MiB of empty strings is 33 million strings, about 800 MB, outside the count |

**Choice:** (a). The count bounds what the reader builds; what the decompressor holds is bounded apart, by Q-ARCH-1560. **Applied in the
spec:** R-CRAN-018.

### Q-CRAN-43 · The writer writes the bytes of R 4.6.2 in a UTF-8 locale

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-2 — selected from the options below; it stands until
the owner objects. Built: `Encode` of [write.go](../../../internal/formats/cran/rds/write.go).

Context: a stream's header names the writer's R version, the oldest R that reads it and the native encoding, and each string carries a
mark of its encoding. R 4.6.2's `saveRDS` in a UTF-8 locale writes 4.6.2, 3.5.0 and `UTF-8`, marks an ASCII string ASCII and leaves any
other string unmarked; `tools::write_PACKAGES` writes `PACKAGES.rds` so [V-run, the fixture `packages.rds`]. R reads an unmarked string in
the encoding the header names [V-doc] `serialize.c` `ReadChar`.

| Option | For | Against |
|---|---|---|
| (a) R 4.6.2's bytes: the header 4.6.2, 3.5.0, `UTF-8`; ASCII marked, other text unmarked; gzip at the default level (chosen) | Equal byte for byte to R's fixtures, so the tests compare bytes; every R since 3.5 reads it as its own | The header names an R that did not write it |
| (b) Every non-ASCII string marked UTF-8 | Independent of the header's encoding | One flag apart from R's bytes, so no byte comparison; gains nothing, as R before 3.5 reads no version 3 |
| (c) Version 2 | R before 3.5 reads it | No encoding in the header; not what R's tools write |

**Choice:** (a). **Applied in the spec:** R-CRAN-005, R-CRAN-009.

### Q-CRAN-44 · The strict reader refuses what R reads and Quader does not need

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-2 — selected from the options below; it stands until
the owner objects. Built: `Read` of [read.go](../../../internal/formats/cran/rds/read.go).

Context: R's `unserialize` also reads ASCII and native binary streams, ignores bytes after the value, takes a string marked as bytes or
invalid in its encoding and an attribute named twice [V-doc] `serialize.c`. CRAN's file, R's fixtures and Quader's own streams are XDR,
end at their value and hold ASCII or UTF-8 text [M].

| Option | For | Against |
|---|---|---|
| (a) Refused: a format other than XDR, bytes after the value, a string marked as bytes or not valid in its encoding (latin1 is converted), an attribute named twice, an object marked S4 (chosen) | One reading per stream; no text whose encoding the writer would have to guess | A stream R reads is refused when it holds one of these |
| (b) Read as R reads | Every stream R reads | Text of unknown encoding and doubled attributes reach the writer, which has to choose for them |

**Choice:** (a). **Applied in the spec:** R-CRAN-018.

### Q-CRAN-46 · A package file's sums are held to its members as R checks them, and a failure refuses the file

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-3 — selected from the options below; it stands until
the owner objects. Built: [pkgfile.go](../../../internal/formats/cran/pkgfile/pkgfile.go), [sha256.go](../../../internal/formats/cran/pkgfile/sha256.go).

Context: R 4.6.2 writes `SHA256` (`<sha256> <size> <path>`) over every file `dir(recursive = TRUE)` lists but `SHA256`, `SHA256.sig` and
`MD5`, and `MD5` (`<md5> *<path>`) over every file but itself; `checkSHA256sums` fails on a file missing, another size or sum and a file
the list does not name, `checkMD5sums` on a file missing or another sum; `dir()` lists no hidden file. R installs a package whose sums
fail and leaves out only its line "sums checked" [V-doc `tools/R/sha256.R`, `md5.R`, `install.R`]. `R CMD INSTALL --build` writes
`SHA256` by default, `R CMD build --md5 --sha256` both [V-run, `pkgfile/testdata/make.sh`]; Windows binaries carry `MD5` [V-doc
`install.R`], CRAN's sources `MD5` [V-live]. The members are digested as they stream; R's header libraries hold more files than R-ARCH-028's
default of 10,000 entries [I].

| Option | For | Against |
|---|---|---|
| (a) `SHA256` and `MD5` held as R's checks hold them, wherever present; any failure, and a `SHA256.sig` without `SHA256`, refuse the file as damaged; the pass bound by 100,000 members and 2 GiB inflated, the held members by their own bounds (1 MiB, 16 MiB, 64 KiB) (chosen) | What R's own check calls damaged is never stored; the signature of R-CRAN-027 covers every file R sums; `MD5`-only files (Windows, CRAN's sources) are checked too | A package R installs although its sums fail is refused (H-4505) |
| (b) `SHA256` alone, as the spec first said | One file to read | A Windows zip and CRAN's sources carry `MD5` alone, and their damage passes |
| (c) R's behaviour: sums read, failures passed over | Takes what R installs | A damaged or altered file is stored and served; a signature over a list that does not hold is shown |

**Choice:** (a). **Applied in the spec:** R-CRAN-004, R-CRAN-027.

### Q-CRAN-47 · A DESCRIPTION without `Encoding` is UTF-8, and `latin1` is read as Windows-1252

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-3 — selected from the options below; it stands until
the owner objects. Built: [encoding.go](../../../internal/formats/cran/pkgfile/encoding.go).

Context: `tools:::.read_description` marks `UTF-8` and `latin1` and converts any other name with `iconv`, which also takes `utf8`,
`ISO-8859-1` and `ISO-8859-2`; R CMD check calls a DESCRIPTION without `Encoding` and with non-ASCII values "Unknown encoding" and names
other than `latin1`, `latin2` and `UTF-8` non-portable [V-doc `tools/R/utils.R`, `QC.R`]. R on Windows reads `latin1` as Windows-1252, on
Linux as ISO-8859-1, whose 0x80 to 0x9F are C1 control characters the renderer refuses (`dcf.Record.Check`, Q-CRAN-38) [I].

| Option | For | Against |
|---|---|---|
| (a) No `Encoding`: UTF-8; `latin1`: Windows-1252; `latin2`: ISO-8859-2; the names compared without regard to case, with `utf8`, `ISO-8859-1` and `ISO-8859-2`; refused, naming the field: bytes that are no character of the encoding, a C1 control character (chosen) | Every value is readable text in a screen; latin1 text with typographic quotes (0x92) reads as written on Windows; a hand-made DESCRIPTION in UTF-8 without the field passes | A latin1 value shows 0x80 to 0x9F as Windows-1252's characters where R on Linux shows control characters |
| (b) R CMD check's rule: non-ASCII without `Encoding` refused; `latin1` as ISO-8859-1 | R's check exactly | A typographic quote in latin1 refuses the file; a UTF-8 DESCRIPTION R installs is refused |
| (c) The bytes kept, decoded at display | Nothing refused | Every reader of the facts decodes again; an index renders from fields that may not be text |

**Choice:** (a). **Applied in the spec:** R-CRAN-004.

### Q-CRAN-50 · A name's spelling is held by a row of the name in lower case, and another spelling answers `409`

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-4 — selected from the options below; it stands until
the owner objects. Built: `cran_names` of [00327_cran.sql](../../../internal/meta/postgres/migrations/00327_cran.sql),
[store.go](../../../internal/formatdata/cran/store.go), [hooks.go](../../../internal/formats/cran/hooks.go).

Context: R-CRAN-003 holds one spelling per name ignoring case in a local repository. Two uploads of `Acme` and `acme` may run at once on two
replicas; the check before the spool sees neither. The names are ASCII (R-CRAN-003), so lower case is the fold.

| Option | For | Against |
|---|---|---|
| (a) A row per repository and name in lower case, locked in the commit's transaction, that keeps the spelling; another spelling `409` `cran_name_taken` with the held one; the spelling given up once no file of it is left (chosen) | Two uploads at once cannot both pass; the sentence names the spelling to use; a name deleted whole may come back in another spelling | A table of its own |
| (b) A check against the stored files before the commit | No table | Two uploads at once both pass |
| (c) `422`, as a refusal of the content | One status for every refusal of a file | Nothing is wrong with the file; it is the repository's state, as R-CRAN-012's `409` |

**Choice:** (a). **Applied in the spec:** R-CRAN-003, R-CRAN-010.

### Q-CRAN-51 · A refusal's line carries its code, and a missing path answers as every missing resource

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-4 — selected from the options below; it stands until
the owner objects. Built: [errors.go](../../../internal/formats/cran/errors.go); test `TestR_CRAN_007_Sentences`. Amends Q-CRAN-12.

Context: the Bastion's shape `text` is one line `<code>: <detail>` [V: `ShapeText`], and the codes are listed in the manual's error codes.
A path that is missing and one the caller may not read answer alike (R-AUTHZ-016; the kit's check 30). `/files/` is Quader's own address
and renders its refusals as a problem document for every format [V].

| Option | For | Against |
|---|---|---|
| (a) `<code>: <sentence>` below `<repo>`; a missing path the generic `not_found` line; `/files/` in its problem document (chosen) | One line format for the format and its Bastion; the code finds the manual's entry; no answer tells a hidden package from a missing one | A `404` does not name the package |
| (b) The sentence alone, a `404` naming the package | Q-CRAN-12's wording | A different line from the Bastion's; a `404` that names what the caller may not see tells it exists |

**Choice:** (a). **Applied in the spec:** R-CRAN-007.

### Q-CRAN-52 · No signature is declared until the scheme `r-sha256` is checked

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-4 — selected from the options below; it stands until
the owner objects. Built: [signatures.go](../../../internal/formats/cran/signatures.go); R-SIG-002's row ([signatures.md](../signatures.md)).

Context: R-CRAN-001 lists the scheme `r-sha256` in the descriptor; its check against trusted keys is R-CRAN-027's (CRAN-6). A declared
candidate without its check is shown as **Scheme not supported** on every version.

| Option | For | Against |
|---|---|---|
| (a) `NoSignatures` with its reason, R-SIG-002's row marked not built, until CRAN-6 declares the scheme with its check (chosen) | No badge says something the check has not decided | The version's page shows no signature until CRAN-6 |
| (b) Declare the candidates now, unchecked | The scheme in the descriptor from the start | Every signed package shows an unsupported scheme that is supported a package later |

**Choice:** (a). **Applied in the spec:** R-CRAN-001. *Ended on 2026-12-21 by package CRAN-6, which declares the signature with its check
([Q-CRAN-61](#q-cran-61--the-signature-is-openpgp-over-the-content-r-sha256-not-a-scheme-of-its-own)).*

### Q-CRAN-53 · The indexes and `Meta/archive.rds` are Computed routes

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-4 — selected from the options below; it stands until
the owner objects. Built: [routes.go](../../../internal/formats/cran/routes.go); kit `TestR_CRAN_001_Conformance`.

Context: every index Quader serves is rendered from parsed rows, a remote's re-rendered from its stored upstream document (Q-CRAN-6,
Q-CRAN-19, Q-CRAN-21); no client ever gets an upstream's bytes of one. Conda's indexes are of the kind Computed [V].

| Option | For | Against |
|---|---|---|
| (a) Computed: rendered by Quader, never fetched as served (chosen) | Says what the answer is; the same headers and freshness as a document | — |
| (b) Metadata, as the table first said | — | Says that the answer may be an upstream's document, which it never is |

**Choice:** (a). **Applied in the spec:** R-CRAN-002.

### Q-CRAN-56 · An entry holds R's standard fields as `write_PACKAGES` writes them, the License as written

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-5 — selected from the options below; it stands until
the owner objects. Built: [render.go](../../../internal/formats/cran/render.go); unit `TestR_CRAN_005_ThreeForms`.

Context: R 4.6.2's `write_PACKAGES` reads `tools:::.get_standard_repository_db_fields` of the type from each DESCRIPTION, so its matrix has
every standard column, `NA` where a file has none; it adds `MD5sum`, `File` to every binary's entry, `NeedsCompilation` from the archive's
`src/` where a source DESCRIPTION has none, makes an empty value `NA`, and replaces `License` by its standard form or by `NA` where R's
license database cannot standardize it [V-doc `tools/R/packages.R`]. `available.packages` reads `Published` and `File`, and adds a column
it misses [V-doc `utils/R/packages.R`]. The row holds the DESCRIPTION's fields as R reads them, in UTF-8 (R-CRAN-004), not the archive's
members.

| Option | For | Against |
|---|---|---|
| (a) R's standard columns in R's order, all of them; `File` on every binary; then `Published` and `SHA256`; `License` as written; a missing `NeedsCompilation` stays `NA` (chosen) | The `.rds` equals R's own matrix byte for byte for the same files (`testdata/make.R`); no license database in Quader | A license R would drop shows its text; a hand-made source package without `NeedsCompilation` has none (H-4536, closed by Q-CRAN-60) |
| (b) The same with R's license standardization | R's exact `License` | R's license database and its analysis to keep in step with R; a license dropped to `NA` hides it from every client |
| (c) The union of the entries' fields as columns, `File` only where R needs it | Smaller matrices | Never R's bytes, so no byte comparison with R's own; the spec's first wording |

**Choice:** (a). **Applied in the spec:** R-CRAN-005. *Changed on 2026-12-21 by package CRAN-6: a source package without
`NeedsCompilation` gets it at the upload, from its `src/` directory
([Q-CRAN-60](#q-cran-60--a-source-package-without-needscompilation-gets-it-from-its-src-directory)).*

### Q-CRAN-57 · A caller whose read depends on the name gets a list rendered at the request

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-5 — selected from the options below; it stands until
the owner objects. Built: [index.go](../../../internal/formats/cran/index.go), [filter.go](../../../internal/formats/cran/filter.go).

Context: R-CRAN-008 said that such a caller is served the cached rendition filtered while it is sent. Only `PACKAGES` could be cut so;
`PACKAGES.gz` and `PACKAGES.rds` are compressed as a whole, and the `.rds` names its row count first. The read scope decides a name and
gives no fingerprint of the caller's view to key a rendition by. Conda renders such a caller's index at the request (Q-CONDA-37) [V].

| Option | For | Against |
|---|---|---|
| (a) Rendered from the rows at the request with the caller's filter, never cached; the `ETag` hashes the key and the bytes (chosen) | The three forms agree for every caller; a `304` still saves the transfer; no key per caller in a cache shared by all | Each request of such a caller reads the directory's rows and renders (H-4537) |
| (b) The cached rendition cut while sent | No render per caller | Works for `PACKAGES` alone; the other two forms would be decompressed and written again, which is a render |
| (c) A rendition per caller in the cache | Rendered once per caller and revision | No fingerprint of a view to key it; every restricted caller's copy weighs on the cache of all |

**Choice:** (a). **Applied in the spec:** R-CRAN-008, R-CRAN-009. *Changed on 2026-12-29 by package GAP-54: the read scope states a read set
since [Q-ARCH-80570](../architecture.md#q-arch-80570--a-callers-read-of-a-repository-is-a-value-a-rendition-key-can-carry), so (c) has
its key and is taken for every caller with one ([Q-CRAN-21610](#q-cran-21610--a-filtered-list-is-kept-under-the-callers-read-set));
(a) holds for a caller without one, whose `ETag` hashes the bytes alone.*

### Q-CRAN-58 · A removal reaches the lists through the items and the directory's revision

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-5 — selected from the options below; it stands until
the owner objects. Built: `OnItemsRemoved` and `OnItemsRestored` of [index.go](../../../internal/formats/cran/index.go), the statement
`CranDirectoryFiles`.

Context: the trash can sets `items.trashed_at` and keeps the row; a delete for good removes the item, and `cran_files` goes with it
(00327_cran.sql) [V]. The rows' state and a version's removal are R-CRAN-014's, package CRAN-6. A rendition is keyed by the directory's
revision, which only a commit raised.

| Option | For | Against |
|---|---|---|
| (a) The lists read only files whose items are live in the repository; the removal and restore hooks raise the revision of each directory a file was in (chosen) | A delete through the items API or `/files/` reaches the next index on every replica at once, before CRAN-6; CRAN-6 adds the rows and the versions to the same hooks | Two hooks that do part of R-CRAN-014's work until CRAN-6 |
| (b) Leave removals to CRAN-6 | One package per hook | Until then a deleted file stays in every cached index and its `304`s |
| (c) A fingerprint of the directory's live items in the key | No hook | A scan of the directory on every request, `304`s included |

**Choice:** (a). **Applied in the spec:** R-CRAN-008, R-CRAN-009.

### Q-CRAN-59 · An entry whose value would not read back is left out of every form

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-5 — selected from the options below; it stands until
the owner objects. Built: `index.add` of [render.go](../../../internal/formats/cran/render.go); unit `TestR_CRAN_005_ThreeForms`.

Context: the leaf's renderer refuses a record whose value R would read otherwise (`dcf.Record.Check`, Q-CRAN-38), and the RDS writer
refuses text that is not UTF-8. Every row comes from a DESCRIPTION the upload read with the same rules and converted to UTF-8 (R-CRAN-004),
so no row is expected to fail [I]; a row written by another path (a restore of an older backup, a bug) could.

| Option | For | Against |
|---|---|---|
| (a) The entry is left out of all three forms and the count is logged (chosen) | The other packages of the directory stay installable; the three forms agree | One package is missing without an answer that says so |
| (b) The index answers `500` | The fault is loud | One bad row takes every package of the directory away from every client |
| (c) The field is left out | The package stays | An entry without its `Depends` installs against the wrong R |

**Choice:** (a). **Applied in the spec:** R-CRAN-005.

### Q-CRAN-60 · A source package without NeedsCompilation gets it from its src/ directory

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-6 — selected from the options below; it stands until
the owner objects. Built: `descriptionJSON` of [upload.go](../../../internal/formats/cran/upload.go), `Package.Src` of
[pkgfile.go](../../../internal/formats/cran/pkgfile/pkgfile.go); unit `TestR_CRAN_005_NeedsCompilationDerived`.

Context: `R CMD build` always writes `NeedsCompilation` [V-run]; a source package made by hand may lack it, and R 4.6.2's
`write_PACKAGES` then derives it from the archive's `src/` [V-doc `tools/R/packages.R`]. The upload reads every member's name anyway
(R-CRAN-004). The gap was H-4536.

| Option | For | Against |
|---|---|---|
| (a) The upload derives it, `yes` with `src/` and `no` without, and keeps it last in the row's fields (chosen) | Every entry says what R's own index would say; R tells the user before an install whether the source needs a compiler | The row holds one field the DESCRIPTION does not |
| (b) Leave it `NA` | The row is the DESCRIPTION alone | R cannot tell whether a source needs a compiler (H-4536) |
| (c) Refuse a source package without it | A strict upload | A package R installs is refused |

**Choice:** (a). **Applied in the spec:** R-CRAN-005.

### Q-CRAN-61 · The signature is openpgp over the content r-sha256, not a scheme of its own

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-6 — selected from the options below; it stands until
the owner objects. Built: [signatures.go](../../../internal/formats/cran/signatures.go),
[cran.go](../../../internal/signatures/scheme/openpgp/cran.go), `formats.SignatureLocatorRSHA256` (ADR-868); unit
`TestR_CRAN_027_Signature`.

Context: R-CRAN-001 and R-CRAN-027 named a scheme `r-sha256`. `SHA256.sig` is a detached OpenPGP signature [V-doc `sign.R`]; Quader's
OpenPGP scheme verifies a packet over a content that a locator names, as it does an RPM package's header (`rpm-header`,
[signatures.md](../signatures.md) Q-SIG-510). A scheme is a value of the database's scheme list, the API's enum and the screens' words.

| Option | For | Against |
|---|---|---|
| (a) The scheme `openpgp` with the content locator `r-sha256`: the check reads the package, holds every file to `SHA256` and hashes `SHA256` (chosen) | One OpenPGP verifier and its anchors; no migration, no API value, no new word on the screens; a file changed after the signing is `digest_mismatch` | The scheme shown is OpenPGP, not R's name for it |
| (b) A scheme `r-sha256` of its own | R's signature named as its own | A second OpenPGP check to keep in step; a migration of the scheme list, the API's enum and the screens' words |

**Choice:** (a). **Applied in the spec:** R-CRAN-001, R-CRAN-027; [signatures.md](../signatures.md) R-SIG-002.

### Q-CRAN-62 · The screen reads the DESCRIPTION in the browser and proposes the path

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-6 — selected from the options below; it stands until
the owner objects. Built: `cran-api.ts` and `cran-upload-dialog.ts` of `web/src/app/`; their unit tests.

Context: Q-CRAN-16 has the path proposed from the file. The format contract's `ScreenPublisher` names one address and the screen appends
the path; no route answers a path for a file. The browser reads a gzip tar (the screens' `tar-gz.ts`) and a zip; it decompresses no xz,
bzip2 or Zstandard. Of the macOS builds CRAN serves for R 4.6 `sonoma-arm64` and `big-sur-x86_64`, for R 4.5 `big-sur-arm64` and
`big-sur-x86_64` [V-live].

| Option | For | Against |
|---|---|---|
| (a) The browser reads the `DESCRIPTION` of a `.tar.gz`, `.tgz` or `.zip` and proposes the path from `Package`, `Version` and `Built`; an R 4.6 binary of another archive is named by its file name, the R version, the system and the build typed (chosen) | No second transfer of the file and no new route; the upload's `422` still names the directory that fits another R version | The rare R 4.6 binary of another archive needs three typed fields, and a system or build typed wrong is not noticed |
| (b) A route that reads the uploaded file and answers its path | Every archive proposed | The file sent twice, or held between two requests; a route of the contract for one format |
| (c) A free field for the path | Nothing to read | The plain user must know R's tree (Q-CRAN-16's (b)) |

**Choice:** (a). **Applied in the spec:** R-CRAN-013.

### Q-CRAN-63 · A copy takes a version whole, decided as an upload decides

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-6 — selected from the options below; it stands until
the owner objects. Built: [copy.go](../../../internal/formats/cran/copy.go); kit check 31, integration area `cranlocal`.

Context: a version is its source package and its binaries, each in its directory (R-CRAN-002); the target's layout is the source's, so
each file keeps its path. An upload decides per file (Q-CRAN-15): the same bytes again pass, other bytes, a version R holds equal under
another file and a file in the trash refuse.

| Option | For | Against |
|---|---|---|
| (a) Each file of the version decided as its upload, the version refused whole when one file refuses (`409 cran_version_exists`); a unit that is no version refused (chosen) | The target's indexes never hold half a version; the copy's answer says why | One refused binary holds back the source package |
| (b) The files that fit copied, the rest refused | More of the version arrives | The target holds a version without the binary its users expect |

**Choice:** (a). **Applied in the spec:** R-CRAN-014.

### Q-CRAN-64 · A version goes with its last live file

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-6 — selected from the options below; it stands until
the owner objects. Built: `settleVersions` of [delete.go](../../../internal/formats/cran/delete.go); kit check 9, integration area
`cranlocal`.

Context: one version row holds every file of R's version, in every directory (R-CRAN-012). A delete removes files, and the trash keeps
them restorable (R-STOR-022); the item store restores a trashed version with its items.

| Option | For | Against |
|---|---|---|
| (a) The version stays while a file of it is live in any directory; with its last live file it goes to the trash, or is removed when no file of it is left in the trash (chosen) | The package's page lists a version while a client can install it; a delete for good frees the version for other bytes (R-CRAN-012) | A version whose last file is trashed is hidden though a restore brings it back |
| (b) A version row per directory | A binary's delete touches nothing else | A version shown once per directory; the screens and the cleanup count it several times |

**Choice:** (a). **Applied in the spec:** R-CRAN-012, R-CRAN-014.

### Q-CRAN-65 · A remote stores a file once at its directory, whichever address asked for it

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-7 — selected from the options below; it stands until
the owner objects. Built: `fetchFor` and `BeforeArtifact` of [remote.go](../../../internal/formats/cran/remote.go), `handleRemoteFile` of
[served.go](../../../internal/formats/cran/served.go); integration area `cranremote`.

Context: one source package is reachable at up to three addresses of a remote: `src/contrib/<file>`, `src/contrib/Archive/<pkg>/<file>`
once it is archived, and `src/contrib/<path>/<file>` where an entry's `Path` names a directory (CRAN's recommended packages
[V-live]). A local keeps every version at `src/contrib/` and serves older ones below `Archive/` as well (Q-CRAN-8).

| Option | For | Against |
|---|---|---|
| (a) The file is stored once, at `<dir>/<file>` of the directory it belongs to; the gate decides which upstream address to fetch (the entry's `Path`, `Archive/` for a version the index no longer lists) and which digests to hold it to (chosen) | One item and one row per file, as a local's; a client that reads an index an hour old and one that reads `archive.rds` get the same bytes; a second address is a hit | The gate has to hand the upstream's address to the request it builds |
| (b) The file is stored at the address asked | No address to work out | The same bytes stored two or three times, each fetched from the upstream once; the screens count a version per address |

**Choice:** (a). **Applied in the spec:** R-CRAN-015, R-CRAN-016, R-CRAN-018.

### Q-CRAN-66 · A direct remote's index is the stored one for every reader; the stored-files view is a virtual's

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-7 — selected from the options below; it stands until
the owner objects. Changed on 2026-12-26 (package GAP-36): a direct remote lists what it stores to a caller who may not fill it
([Q-CRAN-5271](#q-cran-5271--a-direct-remote-lists-what-it-stores-to-a-caller-who-may-not-fill-it)).

Context: R-CRAN-016 said a caller who may not fill the remote is served the entries whose files are stored. The engine serves such a
caller of a direct remote the stored document as it stands and answers an uncached file `403 populate_not_permitted` (R-AUTHZ-008); only a
virtual restricts a member's view by whether the caller may fill it (Q-REPO-113).

| Option | For | Against |
|---|---|---|
| (a) A direct remote follows R-AUTHZ-008 as every format's does; the view of stored files alone comes through a virtual (R-CRAN-020) (chosen) | One rule for every format; R's usual setup names a virtual (R-CRAN-023) | Such a caller of the remote itself sees entries whose files answer `403` |
| (b) The format filters the served index by the caller's fill right | R installs only what it can fetch | A second rule beside the engine's; each request renders per caller where the rendition cache serves one form |

**Choice:** (a). **Applied in the spec:** R-CRAN-016's caller's view and its acceptance criteria.

### Q-CRAN-67 · The catalogue is built with the remote and keeps lists of names and versions

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-7 — selected from the options below; it stands until
the owner objects. Built: [catalogue.go](../../../internal/formats/cran/catalogue.go), the hint `cranIndex` (Q-ARCH-1458); kit
`TestR_CRAN_001_Conformance`, unit `TestR_CRAN_019_SearchNamesTheSpelledNameFirst`.

Context: the plan put the catalogue, the probe and the presets in CRAN-8. The kit holds a format with the class remote to its catalogue,
its version probe and its delivery (checks 22, 23, 24), so the remote does not register without them. A catalogue that is not stored keeps
the upstream's parsed form per replica (Q-CUR-296), and a form over a quarter of the keeper's 32 MiB is answered but not kept: on CRAN, the
parsed `archive.rds` was, so every lookup fetched its 5.9 MB again [V-run 2026-12-21].

| Option | For | Against |
|---|---|---|
| (a) The catalogue in CRAN-7, keeping two lists: each name's versions of the source index (2.0 MB for CRAN's 26,163 entries) and of `archive.rds` (3.2 MB for its 185,580 files), counted by their bytes [M] (chosen) | Both stay kept; on CRAN the first lookup took 1.0 s with one fetch of `archive.rds` (342 ms), the next ones 16 to 52 ms with no request upstream [M] | A list of its own beside the served index's parsed form |
| (b) A larger keeper bound | No new form | Every format's catalogue may hold more; the parsed archive took 166 MB while it was read [M] |
| (c) The catalogue in CRAN-8 and the kit's checks skipped | The plan's cut | The format registers no remote |

**Choice:** (a). Search orders the name the term spells first, as Conan's and RubyGems' do. **Applied in the spec:** R-CRAN-019's catalogue.

### Q-CRAN-68 · An upstream index is bounded by its field names and its cells too

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-7 — selected from the options below; it stands until
the owner objects. Built: `readUpstreamIndex` of [upstream.go](../../../internal/formats/cran/upstream.go); integration area `cranremote`.

Context: the served `PACKAGES.rds` is a matrix of the entries by the union of their field names. CRAN's index holds 26,163 entries of 17
fields [M 2026-12-21]. Within 64 MiB and 200,000 entries an index that gives each entry other field names makes a matrix of billions of
cells.

| Option | For | Against |
|---|---|---|
| (a) 256 distinct field names and 8,000,000 cells besides the bytes and the entries; past one the document is refused (`502`) and the previous one kept (chosen) | The matrix stays bounded whatever the entries name; CRAN uses 17 names and 444,771 cells, far within | Two bounds more |
| (b) The bytes and the entries alone | Fewer bounds | A crafted index renders a matrix that does not fit in memory |

**Choice:** (a). **Applied in the spec:** R-CRAN-015's bounds. An index joined of several members: Q-CRAN-123.

### Q-CRAN-71 · A version's facts are its source package's DESCRIPTION, and its files are all of its copy's

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-10 — selected from the options below; it stands until
the owner objects. Built: `Describe` of [view.go](../../../internal/formats/cran/view.go), `CranViewLeads` and `CranViewFiles` of
[cran_view.sql](../../../internal/meta/postgres/queries/cran_view.sql); unit `TestR_CRAN_025_AVersionsFactsAreItsDescriptionAndItsFiles`.

Context: one version is its source package and its binaries, each with a DESCRIPTION of its own (R-CRAN-012); a binary's adds `Built` and
may differ elsewhere. A version's page shows one set of facts (R-CRAN-024), and two repositories' copies of a version share their page when
their content key is equal (api-and-ui.md Q-UI-2411).

| Option | For | Against |
|---|---|---|
| (a) The facts of the source package's DESCRIPTION, else of the file stored first; the files are every live file; the content key the SHA-256 of each file's path and digest (chosen) | The DESCRIPTION the author wrote speaks; two copies share a page only when they hold the same files | A binary's own DESCRIPTION is not shown |
| (b) The newest file's DESCRIPTION | Follows the last upload | A binary's `Built` and platform fields stand for the version |
| (c) The source package's SHA-256 as the content key | Short | A copy with a binary more shares the page of one without it |

The metadata's members: `kind` `cran-package`; `package` (name, version, `Title`, `Description`, `Author`, `Maintainer`, `License`, `URL`,
`BugReports`, `Date/Publication` as written, the speaking file's upload); `requires` (the conditions `Depends` puts on R, `SystemRequirements`,
`NeedsCompilation`); `dependencies` (each package of a kind once with its constraint, `base` for one of R's base packages, a field Quader
cannot read as its text); `source` and `binaries` (path, file, platform `windows`, `macos` or R 4.6's system, build, R version, `Built`, size,
upload, SHA-256, MD5). The description of a list is the `Title` on one line.

**Choice:** (a). **Applied in the spec:** R-CRAN-024, R-CRAN-025.

### Q-CRAN-72 · A name a field names twice is one dependency with both conditions

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-10 — selected from the options below; it stands until
the owner objects. Built: `Uses` and `Range` of [uses.go](../../../internal/formats/cran/version/uses.go) and
[range.go](../../../internal/formats/cran/version/range.go), `Dependencies` of [facts.go](../../../internal/formatdata/cran/facts.go),
`RangeHolds` of [dependencies.go](../../../internal/formats/cran/dependencies.go); unit `TestR_CRAN_025_Ranges`,
`TestR_CRAN_025_TheDependenciesAreThePackagesOfTheFiveFields`.

Context: R reads `Rcpp (>= 1.0.7), Rcpp (< 2.0)` as two conditions that must both hold (R-CRAN-003); a row of R-API-086 names a package
once per kind with one range, which "Used by" holds a candidate to.

| Option | For | Against |
|---|---|---|
| (a) One row per package and kind, the range the conditions joined by `, ` (`>= 1.0.7, < 2.0`), the form an endpoint's range takes too; `R` and the base packages no row; a version uses what any of its files names (chosen) | "Used by" holds a candidate to every condition, as R does; one grammar for the rows and the rules | — |
| (b) One row per entry | The field as written | The table keeps a row once per name and kind; the second condition would be lost |

**Choice:** (a). **Applied in the spec:** R-CRAN-025, R-CRAN-026.

### Q-CRAN-73 · An endpoint cuts a list by its files

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-10 — selected from the options below; it stands until
the owner objects. Built: `fileView` of [filter.go](../../../internal/formats/cran/filter.go), applied in
[index.go](../../../internal/formats/cran/index.go) and [archive.go](../../../internal/formats/cran/archive.go); kit check 35, integration
`TestR_CRAN_025_R_CRAN_026_AdvisoriesFactsDependenciesAndAnEndpoint`.

Context: an index names one version of a name, its newest (Q-CRAN-8); `archive.rds` lists the others and `Archive/` serves them
(R-CRAN-009). An endpoint's rule may hide the newest.

| Option | For | Against |
|---|---|---|
| (a) The view decides each file by its name and version before the list is built: the newest admitted version is the entry, the hidden ones are in no list, and `Archive/` serves what that `archive.rds` lists (chosen) | `install.packages` installs the newest version the endpoint admits; every list of one endpoint agrees; the rendition cache keeps one list per endpoint | — |
| (b) Drop a name whose newest version is hidden | Less to decide | A rule `< 2.0` would hide the whole package after a 2.0 upload |

**Choice:** (a). **Applied in the spec:** R-CRAN-026.

### Q-CRAN-74 · One release line, the first three numbers

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-10 — selected from the options below; it stands until
the owner objects. Built: [cleanup.go](../../../internal/formats/cran/cleanup.go); kit `TestR_CRAN_001_Conformance` (the lines).

Context: the contract's line names a variant of a version (an image tag's `alpine`) and groups by major and minor within it (storage.md
R-STOR-038); an R version is two to any number of numbers joined by `.` or `-` (R-CRAN-003).

| Option | For | Against |
|---|---|---|
| (a) One line per package, the first three numbers as major, minor and patch, a missing one `0`, whatever separates them (chosen) | `1.0-2` and `1.0.2` are one release; a fourth number (`1.2.0.9000`) orders within its group by R's order | — |
| (b) The line `<major>.<minor>` as the line's name | — | The contract's line is a variant; the rules would compare no two minors |

**Choice:** (a). **Applied in the spec:** R-CRAN-025.

### Q-CRAN-75 · The search reads the Title of the stored DESCRIPTIONs

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-10 — selected from the options below; it stands until
the owner objects. Built: `Find` of [view.go](../../../internal/formats/cran/view.go), `CranViewFind` of
[cran_view.sql](../../../internal/meta/postgres/queries/cran_view.sql); integration
`TestR_CRAN_025_R_CRAN_026_AdvisoriesFactsDependenciesAndAnEndpoint`.

Context: the package search finds a version by a text of its own besides the name (R-API-062, R-CRAN-024); a CRAN upload writes the
DESCRIPTION into the file's row and no attribute of the version.

| Option | For | Against |
|---|---|---|
| (a) The `Title` of every live file's DESCRIPTION, in any case, within the repositories asked (chosen) | No column and no migration; a remote's stored file is found as a local's | The rows are read without an index (H-4563) |
| (b) A column or an attribute of the version with the `Title` | An index serves the search | A migration and a second copy of a field the row holds |

**Choice:** (a). **Applied in the spec:** R-CRAN-024.

### Q-CRAN-76 · The connection test reads the whole index and fetches one file held to its sum

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-8 — selected from the options below; it stands until
the owner objects. Built: [probe_hint.go](../../../internal/formats/cran/probe_hint.go), the probe's fallback in
[remote.go](../../../internal/formats/cran/remote.go); the engine's part is Q-ARCH-1462. Tests: `TestR_CRAN_019_TheIndexStageCountsTheEntries`,
`TestR_CRAN_019_TheFileStageHoldsTheFileToItsSum`, the integration area `cranremote`.

Context: Q-CRAN-24 chose the index and a `HEAD` of one file. The test read 64 KiB of one probe path: CRAN's `PACKAGES.gz` is about 2 MB
[V-live], so its entries could not be counted, and an R-universe has no `PACKAGES.gz` [V-live]. A `HEAD` shows that a file is there, not
that it is the one the index names, which the remote refuses at every install (R-CRAN-017).

| Option | For | Against |
|---|---|---|
| (a) Two stages of the format's own: `index` reads the whole index as the remote does (64 MiB); `file` fetches the first entry's file through the test's client, hashed as it streams, held to its `SHA256`, else its `MD5sum`; a file past 64 MiB passes unchecked; `PACKAGES` asked after a `404` of `PACKAGES.gz` (chosen) | The test fails where the remote would: an index R cannot read, a file missing or other than its sum; each stage shows its own request | The test fetches one package file, a few kilobytes to megabytes on CRAN |
| (b) Q-CRAN-24 as written: the index's first 64 KiB, `HEAD` of the file | One small request | Neither the count nor the sum is checked; an R-universe fails the probe on `PACKAGES.gz` |
| (c) The index alone, whole | No file fetched | A mirror whose files are missing or tampered passes |

**Choice:** (a). The bound keeps a large data package, as Bioconductor's experiment repository holds, from being downloaded whole by a
test (H-4571). **Applied in the spec:** R-CRAN-019's connection test.

### Q-CRAN-77 · The shadowing check reads the source index the remote stores, filled by a job

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-8, the offline case added in package CRAN-FIX —
selected from the options below; it stands until the owner objects. Built: [names.go](../../../internal/formats/cran/names.go),
`RemoteIndexes`, `OpenDocument` and the job `cran-remote-index` of [formatdata/cran](../../../internal/formatdata/cran/remote_index.go),
the query `CranRemoteIndexes`. Tests: `TestR_CRAN_019_TheShadowingCheckReadsTheSourceIndex`, `…_TheShadowingCheckReadsEveryStoredList`,
`…_AnOfflineRemoteServesOnlyWhatItStores`, `…_ALostListIsFetchedAgain`, `…_TheFillAsksTheDirectoriesItIsGiven`, the integration area
`cranremote`.

Amended: every stored list decides, not the source list alone. A name can stand in the list of built packages of a platform and R
version and in no source list. The check fetches the source list where none is stored, and a stored list whose bytes are lost (package
SRF-CRANLISTREFILL-1).

Context: a CRAN root has no document per package, so the check needs a `NameServer` (R-REPO-048, Q-ARCH-1342). A remote stores its source
index when a client or the catalogue reads it; a remote nobody read yet stores none.

| Option | For | Against |
|---|---|---|
| (a) A file the remote holds, else the stored `PACKAGES.gz` or `PACKAGES`, parsed once per content; none stored: the job `cran-remote-index` fills it and the engine asks again for up to 10 s, as Helm's (chosen) | The answer is the remote's own index, as R would read it; one fetch per remote, through its client, policy and credential | A first upload beside a remote nobody read waits for the job, at most 10 s |
| (b) The stored index only, as Conda's | No job | A remote nobody read never shadows a name: the first upload of a public name passes |
| (c) The upstream asked in the check | No stored state | A request upstream inside an upload's transaction |

**Choice:** (a). An offline remote (`NameQuery.Offline`, [Q-ARCH-1470](../architecture.md#q-arch-1470--a-name-servers-question-says-whether-the-remote-is-offline))
fetches nothing, so the job could never fill its index: without a stored index it answers not served and queues nothing, as R-REPO-048
step 3 answers a format with a package document. A stored list past its period is renewed first (R-REPO-048). An online remote that
stored none and whose upstream fails stays unknown (H-4591). **Applied in the spec:**
R-CRAN-019's shadowing check; [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-048's list of formats.

### Q-CRAN-78 · No hint names a file host: a remote follows a redirect to any host

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-8 — selected from the options below; it stands until
the owner objects. Built: the stage `file` names the host as the fact `fileHost`; the stub's second host, `cranstub.FileHost`. Tests: the
integration area `cranremote` (the connection test and the fetch of a file served from the second host).

Context: R-CRAN-019 planned the hint `cran_file_host` for R-universe, whose files answer `302` to `r2.ropensci.org` [V-live], and H-4413
said a remote needs that host as an extra host. A remote follows a redirect to any host the egress rules admit (R-REPO-039); `extraHosts`
governs the URLs an upstream's documents name (R-REPO-043). The integration case fetched a file the stub redirected to a second host
through a remote without an extra host [V-run].

| Option | For | Against |
|---|---|---|
| (a) No hint; the stage `file` names the host a redirect served the file from (chosen) | Nothing to add, as nothing is needed; the operator still sees where files come from | None |
| (b) The hint `cran_file_host` as planned | The plan's word | It would ask for a setting that changes nothing |

**Choice:** (a). H-4413 is withdrawn. **Applied in the spec:** R-CRAN-019's hints and its sentence on R-universe.

### Q-CRAN-81 · A caller who may not fill a remote member sees the entries of its stored files

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-9 — selected from the options below; it stands until
the owner objects. Built: `storedIndex` of [virtual.go](../../../internal/formats/cran/virtual.go); unit
`TestR_CRAN_020_TheMergeTakesEachNameFromOneMember`, integration area `cranvirtual`.

Context: R-CRAN-020 says a caller who may not fill a remote member sees its stored files only (R-AUTHZ-008, Q-REPO-113). A remote stores
files; its stored upstream index lists versions it holds no file of, and a version it holds may have left that index.

| Option | For | Against |
|---|---|---|
| (a) The upstream entries whose files the remote stores; a name with none of them, its newest stored version rendered from its DESCRIPTION, as a held name (R-CRAN-016) (chosen) | Every entry the caller is shown can be fetched; an entry keeps the upstream's fields (`Path`, the digests) | A second merge kept beside the one of a caller who may fill |
| (b) The stored upstream index as it stands | One form for every caller | `install.packages` ends in `403` |
| (c) Every stored version rendered from its DESCRIPTION | No upstream index read | A `Path` entry and the upstream's digests are lost |

**Choice:** (a). **Applied in the spec:** R-CRAN-020.

### Q-CRAN-82 · The choice is the same for every caller; the caller's read applies after it

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-9 — selected from the options below; it stands until
the owner objects. Built: `choose`, `mergedIndex` and `mergedArchive` of [virtual.go](../../../internal/formats/cran/virtual.go), `show` of
[virtual_serve.go](../../../internal/formats/cran/virtual_serve.go); unit `TestR_CRAN_020_TheMergeTakesEachNameFromOneMember`.

Context: R-AUTHZ-009 leaves out a name the caller may not read in a member. If the choice ran over what the caller reads, a name hidden in
the first member would be taken from a later one.

| Option | For | Against |
|---|---|---|
| (a) The member of each name is chosen over the members' parts; a name the caller may not read in that member is left out (chosen) | A read rule never lets a later member's package of the name in, as a claim does not; the merge of a caller who reads every member whole is kept once for all of them | The caller gets no version of that name through the virtual |
| (b) The choice runs over what the caller reads | The caller gets the later member's version | A rule meant to hide a name lets a public package of it in (dependency confusion) |

**Choice:** (a). **Applied in the spec:** R-CRAN-020.

### Q-CRAN-83 · A file is asked of the member that lists its name first, then of the others

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-9 — selected from the options below; it stands until
the owner objects. Built: `handleVirtualFile` and `listedBy` of [virtual_file.go](../../../internal/formats/cran/virtual_file.go); integration area
`cranvirtual`.

Context: R-CRAN-020 serves a name's files from the member its index entry came from first. A path names a file, and a later member's
version stays reachable by it.

| Option | For | Against |
|---|---|---|
| (a) The member whose index of the directory lists the name first, then the name's other members of the plan in their order; a miss or a remote member's failure goes on to the next (chosen) | The file is the one its entry describes; a later member's version is reached by its path; claims and rules decide first, through the plan | A miss in the listing member costs one question more |
| (b) The plan's order alone | One walk | A file of a remote listed second is asked of the first member's remote first when both hold the version |

**Choice:** (a). **Applied in the spec:** R-CRAN-020.

### Q-CRAN-84 · A kept merge holds its claim decisions and is served only while they stand

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-9 — selected from the options below; it stands until
the owner objects. Built: `kept`, `pack` and `unpack` of [virtual_serve.go](../../../internal/formats/cran/virtual_serve.go).

Context: Q-CRAN-28 keeps the merge under the members' states. A claim (R-REPO-023) is not a member's state: a claim set after the merge
was kept would leave a remote's entry of the claimed name in the index until a member changes.

| Option | For | Against |
|---|---|---|
| (a) The kept merge holds every claim answer it asked; a hit asks them again and renders anew when one differs; a merge a member was left out of, or that a caller's read narrows, is not kept (chosen) | A new claim takes effect at the next request; a hit asks only the names two members list | A hit asks the claims of those names |
| (b) The claims in the key | No question on a hit | The key would need every claim of every member's names before the cache is read |

**Choice:** (a). **Applied in the spec:** R-CRAN-020. *Changed on 2026-12-29 by package GAP-54: a merge that a caller's read narrows is kept
as well, for the callers with the same reads of the members (Q-CRAN-21610).*

### Q-CRAN-90 · The netrc line is appended by printf, as every format's

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-11 — selected from the options below; it stands until
the owner objects. Built: `SetupTemplates` of [setup.go](../../../internal/formats/cran/setup.go).

Context: R-CRAN-023 asked for a netrc line the snippet names and never writes. The API fills the token's reference by the credential mode
(R-API-030): in the mode `env` it becomes `${QUADER_TOKEN}`, which a netrc file does not expand. Go, conda, PyPI and Ansible append the line
by `printf`, a builtin of the shell.

| Option | For | Against |
|---|---|---|
| (a) `touch ~/.netrc && chmod 600 ~/.netrc`, then `printf 'machine %s login quader password %s\n' <host> "${QUADER_TOKEN}" >>~/.netrc` (chosen) | Works in every credential mode; the file is its owner's before the token is in it; the same lines as every format's | The token stands in the shell's history in the mode `placeholder` |
| (b) The file's content with `<token>` for the reader to type | Nothing is run | Broken in the mode `env`; a hand-written file's mode is the reader's to set |

**Choice:** (a). **Applied in the spec:** R-CRAN-023.

### Q-CRAN-91 · R's tab installs with remotes, which names a version

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-11 — selected from the options below; it stands until
the owner objects. Built: the template `r.install` of [setup.go](../../../internal/formats/cran/setup.go).

Context: a version's page asks the client setup for the install with the version (R-API-030), and the API puts the version after the
package by the template's `VersionSpec`. `install.packages` takes no version: it installs the one the index lists, so on an archived
version's page it would install another. `remotes::install_version(package, version = NULL)` installs the newest without a version
[V-doc].

| Option | For | Against |
|---|---|---|
| (a) `remotes::install_version("<pkg>")`, the version as its second argument (chosen) | The right version on every page; the newest without one | needs remotes installed |
| (b) `install.packages("<pkg>")` | R alone | An archived version's page installs the current one |
| (c) A fourth client `remotes` | Each command its tab | R's tab keeps the defect of (b) |

**Choice:** (a). The guide names `install.packages` for the newest. Every client's install is a command of the terminal, as the setup
shows every install step: `Rscript -e 'remotes::install_version("<pkg>", "<ver>")'`, and the same for renv and pak. **Applied in the
spec:** R-CRAN-023, R-CRAN-024.

### Q-CRAN-95 · The setup names the repository without a trailing slash, pak's metadata address with one

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-12 — selected from the options below; it stands until
the owner objects. Built: `SetupTemplates` of [setup.go](../../../internal/formats/cran/setup.go) (`trimslash`), test
`TestR_CRAN_023_Snippets`.

Context: the set's case 2 found that remotes 2.5.0 asks `<repo>/src/contrib/Meta/archive.rds`, so the snippets' URL ending in `/` became
`…/cran-all//src/contrib/…`, which Quader answers `400` (an empty segment, R-ARCH-005); remotes then took the archive as empty and refused the version [V-run]. R's
`contrib.url` drops a trailing slash itself; pkgcache joins `pkg.cran_metadata_url` and `src/contrib/METADATA2.gz` without one [V-run].
CRAN names its mirrors without the slash (`https://cloud.r-project.org`).

| Option | For | Against |
|---|---|---|
| (a) `repos` without the trailing slash, `pkg.cran_metadata_url` with it (chosen) | Every client joins its paths right; CRAN's own form; Go, conda, Conan and Hugging Face drop the slash the same way (`trimslash`) | Two forms of one URL in pak's snippet |
| (b) Quader serves an empty segment below a CRAN repository as if it were none | Any URL a user types works | Two paths for one object; the shared path rule refuses an empty segment for every format (R-ARCH-005, `CheckPath` of [path.go](../../../internal/repository/path.go)), and would change for one client's join |
| (c) Leave the slash | No change | `remotes::install_version` of an archived version fails through the setup's own lines |

**Choice:** (a). **Applied in the spec:** R-CRAN-022, R-CRAN-023.

### Q-CRAN-96 · The client pod refuses renv's and pak's outside hosts at once

Status: **Decided by the development agent** on 2026-12-21 in building package CRAN-12 — selected from the options below; it stands until
the owner objects. Built: `hostAliases` of [deploy/dev/cran-clients.yaml](../../../deploy/dev/cran-clients.yaml).

Context: the pod's network policy drops every connection outside the stack. renv's restore of an archived version asks crandb.r-pkg.org
(H-4613) and pak's every metadata update asks github.com (H-4614); no option of theirs turns either off, and both go on when the request
fails. A dropped connection fails at the client's timeout: case 2 took 71 s and case 3 40 s, of which 60 s and twice 19 s were those waits
[V-run].

| Option | For | Against |
|---|---|---|
| (a) `hostAliases` names the two hosts `127.0.0.1`, where nothing listens on 443: the connection is refused at once (chosen) | The cases take 12 s and 14 s; no request leaves the cluster; the policy stays as it is | The two hosts are named in the manifest; another host a later release asks would wait out its timeout until it is named |
| (b) Wait out the timeouts | The pod as a user's | About 95 s more per run, every run, for no assertion |
| (c) Allow the two hosts | Fast | The set would reach the internet; a private package's name would reach crandb.r-pkg.org |

**Choice:** (a). **Applied in the spec:** R-CRAN-028.

### Q-CRAN-120 · A version is Current by its copies, a remote's by the index the remote stores

Status: **Decided by the development agent** on 2026-12-21 (LIST-JUMP) — selected from the options below; it stands until the owner
objects. Built: `ViewCurrent` of [view.go](../../../internal/formats/cran/view.go), `fillCurrent` of
[current.go](../../../internal/packages/view/current.go), `cranVersionMark` of
[cran-facts.ts](../../../web/src/app/views/packages/cran-facts.ts).

Context: the package's page marked the highest version held **Current**, with the tip that `install.packages` installs it. For a local
repository that is so: its index lists the highest version it holds. Through a remote R installs the current entry of the upstream's index,
which the remote may never have fetched: the remote of CRAN's cloud mirror held ggplot2 3.5.2, marked **Current**, while CRAN listed 4.0.5.
The remote stores that index (R-CRAN-016), parsed once per content for the merge and the checks.

| Option | For | Against |
|---|---|---|
| **(a) The server answers each version's state from its copies: a local's highest is current and its others archived; a remote's is current only where it equals the current entry of the stored index; the version list carries it as `state` (`include=state`) (chosen)** | True for every repository; no request per row, none to the upstream; the Bastion's catalogue, which asks for states already, carries it too | A hook of the format contract; the first page after a new index waits for its one parse |
| (b) The page marks nothing in a remote | No server change | A held current version loses a true mark |
| (c) The page reads the upstream's version from the tab Upstream's data | No contract change | A request per remote, and one that may ask the upstream while a person only looks |
| (d) A remote's other versions are **Archived** | Every row has a mark | Not known: a version the index does not list may be archived, or taken away by the upstream |

**Choice:** (a). **Rationale:** the fact is the server's: it holds the index and knows which copy is whose. The versions are compared as the
index writes them, so a version an upstream writes in another form (`1.0-0` against `1.0.0`) has no mark rather than a wrong one. A stored
index that cannot be read marks nothing. The mark follows the stored index as it is, also a stale one: an offline remote serves it, and an
online one, whose upstream may have moved on or been changed (R-REPO-011), reads it again at the next request for it. A virtual's mark reads members in their order, the local ones first (R-REPO-023), and no routing
rule (H-4661). **Applied in the spec:** R-CRAN-024.

### Q-CRAN-121 · An upstream's `archive.rds` is read one data frame at a time, and what is kept of it is bounded

Status: **Decided by the development agent** on 2026-12-23 in building package SRF-CRAN-1 — selected from the options below; it stands until
the owner objects. Built: `ReadArchive` of [archive.go](../../../internal/formats/cran/rds/archive.go).

Context: the reader built the whole value and took the archive from it: 160 MB held for CRAN's file, of which 21 MB were kept [M]. The bounds
of Q-CRAN-42 hold the value, not what stays. A list's names come after its elements in the stream.

| Option | For | Against |
|---|---|---|
| (a) Each data frame is turned into its files as soon as it is read and dropped, the names matched by position at the end; at most 1,000,000 files and 64 MiB of paths and package names kept (chosen) | A read of CRAN's file holds 25.5 MB at its peak [M]; CRAN has 185,695 files with 5.6 MB of paths and names and makes 1.9 million nodes: a fifth, a twelfth and a sixth of the bounds | A refused data frame is named by its place and its first file, as its package is not read yet |
| (b) The whole value, charged at the reader's bounds | No new reader | Every read of CRAN's file reserves some 700 MB [I]; a small replica refuses it |
| (c) Smaller bounds on the whole value | One number | CRAN's file needs 1.9 million nodes today |

**Choice:** (a). The strict reader's rules stay as they are. **Applied in the spec:** R-CRAN-018.

### Q-CRAN-45670 · The archive's node bound is 12,000,000, what 1,000,000 files make

Status: **Decided by the development agent** on 2027-01-01 in building package SRF-LINEBOUNDS-1 — selected from the options below; it stands
until the owner objects. Built: `DefaultLimits` of [read.go](../../../internal/formats/cran/rds/read.go).

Context: a read keeps at most 1,000,000 files of an archive (Q-CRAN-121). CRAN's archive holds six files a package and makes about ten nodes a
file, one Quader writes of such packages fewer, so the node bound has to admit what that many files make.

| Option | For | Against |
|---|---|---|
| (a) 12,000,000 nodes (chosen) | The bound of the files is the one an archive reaches; CRAN's stands at a sixth of the nodes | More work for a stream at the bound, which 256 MiB inflated bound as well |
| (b) At most 290,000 files | One fewer number to keep apart | CRAN stands at 1.6 times below it |
| (c) Each bound by itself | No change | The bound of the files says what no archive reaches |

**Choice:** (a). The count guards the work of a read, not its memory: a data frame is turned into its files and dropped, and every object is
charged to the replica's memory bound before it is built. **Applied in the spec:** R-CRAN-018, Q-CRAN-42.

### Q-CRAN-122 · The readers of an upstream's lists charge themselves, and a replica parses a document once at a time

Status: **Decided by the development agent** on 2026-12-23 in building package SRF-CRAN-1 — selected from the options below; it stands until
the owner objects. Built: `readIndexWithin` and `readArchiveWithin` of [upstream.go](../../../internal/formats/cran/upstream.go); the waiting is
the core's since [Q-CRAN-13290](#q-cran-13290--a-kept-reading-weighs-what-its-reader-charged) (`Host.Readings()`).

Context: a fill and the catalogue read an index and `archive.rds` without charging the replica's memory, and a client's request charged a
multiple of the stored bytes. That multiple says nothing of a crafted stream: 141 bytes of gzip with one compact sequence made the reader
hold 168 MB against 3,384 bytes charged [M]. Requests that came at once each parsed the document for themselves.

| Option | For | Against |
|---|---|---|
| (a) The readers charge what they build, in steps, a sequence before it is expanded; who asks for a document another request parses waits for that parse and takes its answer (chosen) | No caller can forget the charge; the charge follows the content: 30.3 MB for the 25.5 MB CRAN's archive holds, 43.0 MB for the 26.7 MB of its index [M]; ten installs at once hold one parse | A request can meet a full replica in the middle of a read |
| (b) Each caller charges the reader's bounds before the read | A refusal comes before any work | A read of 2 MB reserves hundreds of MB [I] |
| (c) Each caller charges a multiple of the stored bytes | Nothing to change in the readers | The multiple a crafted stream needs has no bound |

**Choice:** (a). When the request that parses ends, one of those who wait parses in its place. A replica without room answers `503
server_busy`, which is not a failure of the upstream: a virtual repository does not leave the member out for it. **Applied in the spec:**
R-CRAN-015, R-CRAN-018.

### Q-CRAN-123 · A virtual's index past the matrix's bound is refused as `PACKAGES.rds` alone

Status: **Decided by the development agent** on 2026-12-23 in building package SRF-CRAN-1 — selected from the options below; it stands until
the owner objects. Built: `index.columns` and `index.rds` of [render.go](../../../internal/formats/cran/render.go).

Context: Q-CRAN-68 bounds the matrix of one upstream's index. A virtual repository joins several, each within the bound, and their fields
add up. The matrix was built for every form, though only `PACKAGES.rds` needs it.

| Option | For | Against |
|---|---|---|
| (a) `PACKAGES.rds` answers `502 upstream_item_too_large` with the bound (256 field names, 8,000,000 cells); `PACKAGES` and `PACKAGES.gz` are served with every entry and field (chosen) | Clients get everything: R goes on with `PACKAGES.gz` after a `502` as after a `404` [V-run], pak asks for nothing else; the refusal says why | One failed request before the index |
| (b) The fields past the bound left out of `PACKAGES.rds` | No failed request | Two forms of one index differ without a word |
| (c) Every form refused | One rule | One member with many field names ends the repository for every client |

**Choice:** (a). The text forms never need the matrix. A local's own index has Quader's columns alone and no such bound. No real members come
near: CRAN has 17 field names and 444,771 cells. **Applied in the spec:** R-CRAN-020.

### Q-CRAN-5270 · A signature that leaves files of the package out is not verified, and says which

Status: **Decided by the development agent on 2026-12-26** (package GAP-36) — selected from the options below; it stands until the owner
objects. Built: `Package.Uncovered` of [sha256.go](../../../internal/formats/cran/pkgfile/sha256.go), `uncoveredRefusal` of
[cran.go](../../../internal/signatures/scheme/openpgp/cran.go), `unsupportedWords` and `entrySentence` of
[signature-words.ts](../../../web/src/app/views/signatures/signature-words.ts); unit `TestR_CRAN_027_Signature`.

Context: R's `dir()` lists no hidden file, so `SHA256` names none, and a hidden file added to a signed package left the signature valid.
`R CMD build` keeps hidden files authors put there, such as `.aspell/` and `vignettes/.install_extras` [I].

| Option | For | Against |
|---|---|---|
| (a) The package is taken; its signature is `unsupported` with a reason of its own, `content_uncovered`, and the verifier's note names the files (chosen) | No package R builds is refused or called forged; nothing reads **Verified** for bytes nobody signed; the screens and a gate say why | One reason more in the list and four texts |
| (b) `invalid`, `digest_mismatch`, as a collection with a file its list does not name | No new word | R's own signed packages with such a file read **Invalid signature** and record `signature.invalid`, though nothing was changed |
| (c) The upload refuses a signed package with a hidden file | The signature covers all that is stored | A package R builds and installs is refused |
| (d) `valid`, with a note | Nothing changes | The badge says more than was signed |

**Choice:** (a). The signature is verified first: a wrong one stays `invalid`. One without a known key is `content_uncovered` too, since a key
added later is matched with the signed digest alone. **Applied in the spec:** R-CRAN-004, R-CRAN-027,
[signatures.md](../signatures.md) R-SIG-003, R-SIG-006, R-SIG-009, R-SIG-035, R-SIG-068.

### Q-CRAN-5271 · A direct remote lists what it stores to a caller who may not fill it

Status: **Decided by the development agent on 2026-12-26** (package GAP-36) — selected from the options below; it stands until the owner
objects. Built: `storedOnly` of [served.go](../../../internal/formats/cran/served.go), `storedIndex` of
[virtual.go](../../../internal/formats/cran/virtual.go); integration area `cranremote`.

Context: Q-CRAN-66 left such a caller the upstream's whole index, and `install.packages` of an entry not stored ended in `403`. The virtual
has had the narrower list since (Q-CRAN-81).

| Option | For | Against |
|---|---|---|
| (a) The virtual's rule for the remote too, as a second rendition; the right asked anywhere in the repository (chosen) | One rule for both classes; every listed file can be fetched; a caller who may fill the packages of one name keeps the whole list | Two renditions of an index where both kinds of caller read it |
| (b) The right asked per name | Exact for a caller who may fill some names | A decision per entry, 26,000 for CRAN, and a rendition per caller |
| (c) As before | Nothing to build | R offers what it cannot install |

**Choice:** (a). An index the remote never stored stays `403 populate_not_permitted`: an empty list would hide why. **Applied in the spec:**
R-CRAN-016, R-CRAN-018.

### Q-CRAN-13290 · A kept reading weighs what its reader charged

Status: **Decided by the development agent on 2026-12-28** (package SRF-FORMATCACHE-1) — selected from the options below; it stands until
the owner objects. It applies [Q-ARCH-72510](../architecture.md#q-arch-72510--what-a-format-keeps-parsed-of-a-stored-document-lives-in-one-cache-of-the-core)
to this format. **Built:** `readingKey`, `loadIndex` and `chargedReader` of [upstream.go](../../../internal/formats/cran/upstream.go).

Context: a replica keeps the parsed form of a remote's lists, because every file a client fetches needs its entry. The format kept them in
caches of its own, bounded by counts. The replica's reading cache weighs bytes.

| Reading | Made from | Key beside the document's digest | Weight |
|---|---|---|---|
| `index` | a directory's stored `PACKAGES.gz` or `PACKAGES` | the directory and the form | 512 bytes an entry, 64 a field, and the text |
| `index-names` | the same documents, as the names the shadowing check asks for (Q-CRAN-30940) | the directory and the form | 64 bytes a name, and the name |
| `archive` | the stored `archive.rds` | none | what is kept of each package, 72 bytes a file, and the text |
| `catalogue-index`, `catalogue-archive` | the same documents, as the catalogue's lists of names and versions (Q-CRAN-67) | the document's path | the list's own count of its bytes |

| Option | For | Against |
|---|---|---|
| **(a) The reader's own charge for what stays: its figure for an entry and a field, and the bytes of the text (chosen)** | The figures the memory guard is charged with already (Q-CRAN-122) | An estimate: above the measured heap for an index, about equal for an archive |
| (b) A count of entries and files | Simple | The budget and the memory guard count bytes |
| (c) The bytes of the document | Nothing to compute | A document is compressed, and its fields repeat |

**Choice:** (a). The repository is not part of a key, so the remotes of one upstream share a reading. The routes, the catalogue, the
mirror, the shadowing check, which keeps a list's names and not the list, and the version page's mark (Q-CRAN-120) read through the one
cache. An installation with many platforms whose
lists do not fit together reads the one used least recently again; `cache.reading_bytes` keeps more.

**Applied in the spec:** R-CRAN-015. Tests: `TestR_CRAN_015_RemotesOfOneContentShareItsReading`, `TestR_CRAN_015_AKeptReadingWeighsItsBytes`.

### Q-CRAN-21610 · A filtered list is kept under the caller's read set

Status: **Decided by the development agent on 2026-12-29** (package GAP-54) — selected from the options below; it stands until the owner
objects. **Built:** `callerView` of [filter.go](../../../internal/formats/cran/filter.go), `list.serve` of
[index.go](../../../internal/formats/cran/index.go), `vreads`, `keptKey` and `kept` of
[virtual_serve.go](../../../internal/formats/cran/virtual_serve.go).

Context: by Q-CRAN-57 a caller whose read depends on the name had each index and each `archive.rds` rendered at every request, a `304`
included. The read scope now states such a read as a value a key can carry ([Q-ARCH-80570](../architecture.md#q-arch-80570--a-callers-read-of-a-repository-is-a-value-a-rendition-key-can-carry)).

| Option | For | Against |
|---|---|---|
| **(a) The rendition kept under the read set; without one, rendered for the request as before (chosen)** | Rendered once per read set and state of the repository; a `304` of a local or a remote renders nothing | A rendition per read set in the replica's cache |
| (b) The parsed rows kept, each caller's list rendered from them | One entry for all | The rendering is the larger part, and `PACKAGES.rds` is written anew each time |
| (c) As it was | Nothing to build | Every request of such a caller renders |

**Choice:** (a), for `PACKAGES`, `PACKAGES.gz`, `PACKAGES.rds` and `Meta/archive.rds`.

| Class | The key holds, beside the path, the endpoint with its exposure, the settings' version and the read set | Each request does for itself before |
|---|---|---|
| local | the directory's revision | the caller's read, the revision |
| remote | the digests of the stored documents, the directory's revision, the delivery rules, whether the caller may fill | the same, and the documents brought up to date through the engine |
| virtual | per member its id, tier, fill right, settings, delivery rules and state; in place of the read set one mark per member, sealed by the host ([Q-ARCH-88660](../architecture.md#q-arch-88660--the-fingerprint-of-a-read-set-is-made-with-a-key-of-the-installation)) | the plan, every member's state, a remote member's documents through its engine; a kept merge's claim decisions asked again (Q-CRAN-84) |

A virtual's merge is made from the members' parts at the request, and a name is shown by the caller's read of the member it is taken from
(Q-CRAN-82). The `ETag` is a hash of the key, a virtual's of the key and the bytes. A change of a package the caller is not shown moves the
revision or the digest, and with it the `ETag`: the caller downloads its list once more. Nothing is kept, and the `ETag` is a hash of the
bytes, where a read has no read set (H-4537), the host seals no mark, or a member was left out of the merge; such a list has no
`Last-Modified` (Q-EP-34700). The cache keeps no list above an
eighth of `cache.rendition_bytes` (default 256 MiB): with a smaller cache, or none, such a list is rendered at every download.

**Applied in the spec:** R-CRAN-008, R-CRAN-009, R-CRAN-016, R-CRAN-018, R-CRAN-020, Q-CRAN-57, Q-CRAN-84; H-4537.

### Q-CRAN-30940 · The shadowing check keeps a list's names, and the number of lists has no cap

Status: **Decided by the development agent on 2026-12-30** (package SRF-CRANLISTREFILL-1) — selected from the options below; it stands
until the owner objects. **Built:** `remoteNames` of [names.go](../../../internal/formats/cran/names.go).

Context: a name that may pass is in no list, so the check reads every list the remote stores: the source list, and one per platform and R
version its clients have. It read them as the parsed lists the routes keep, which weigh far more than the names it asks for, so the lists
of a remote with several platforms did not stay in the replica's reading cache together, and the routes' readings went with them.

| Option | For | Against |
|---|---|---|
| (a) The parsed lists, as before | Nothing to build | Lists that do not fit together are parsed at every question |
| **(b) The names of each list as a reading of its own (chosen)** | Each list is parsed once per content, replica and hour; the routes' readings stay; no upload is refused for a number | The first check after a restart, and one an hour, still reads every list; a list the routes keep is parsed once more for its names |
| (c) A cap on the number of lists | A fixed cost | Past it the check either ignores lists, and a public name passes as not served, or refuses every first upload |
| (d) One deadline for the whole check, for every format | A fixed time | A remote whose lists do not fit into it refuses every first upload |

**Choice:** (b). The names are those the parsed list answers for, kept under the list's content, directory and form, so the answer is the
same. The catalogue's list (`catalogue-index`) does not serve here: it leaves out an entry without a file, whose name the upstream serves.

**Applied in the spec:** R-CRAN-019, Q-CRAN-77, Q-CRAN-13290. Test: `TestR_CRAN_019_TheCheckKeepsTheNamesOfAListNotTheList`.

## What this does not cover

### H-4563 · The search by Title reads the DESCRIPTIONs without an index

Component: the search (R-CRAN-024, Q-CRAN-75). Subject: a search of CRAN repositories by a text. **Live**: the statement reads the `Title`
of every live file's DESCRIPTION of the repositories the caller searches, bounded by them; a repository of tens of thousands of files reads
that many rows per search. What makes it end: a column of the `Title` with an index, when a measurement shows the cost.

### H-4564 · A dependency field R refuses names no dependency

Component: the dependencies (R-CRAN-025, Q-CRAN-72). Subject: a file whose `Imports` or another dependency field Quader's reader refuses
(an operator R does not know, a revision of R's sources, H-4491). **Dormant** until such a file is stored: the upload does not read the
five fields, the version's page shows the field as its text, and the packages it names do not list the version under "Used by".

### H-4537 · A caller without a read set renders each list

Component: the caller's view (R-CRAN-008, Q-CRAN-21610). Subject: a caller on an endpoint whose exposure rule has a version range or
leaves pre-releases out. **Live**, narrowed on 2026-12-31 to these callers (the client certificate's subject and a download link's have no read set either, and read no list
of this format: the one reads ClamAV's repository alone, the other one file): every read of an index or of `archive.rds` by one renders it, also of a virtual where the read of
one member is such a read, and a `304` saves only the transfer. What would close it: the decision point stating such a rule as it states
the others ([api-and-ui.md](../api-and-ui.md) Q-API-489).

### H-4411 · A remote of a service that chooses its bytes by the client's agent stores what Quader is sent

Component: the remote (R-CRAN-015, Q-CRAN-30). Subject: an upstream that answers one source path with a Linux binary chosen by the
request's `User-Agent` [I]. **Dormant** until such a remote is configured: Quader stores the one answer its own request gets and serves it
to every client.

### H-4412 · A remote's entry whose file lies outside the root is dropped

Component: the served index of a remote (R-CRAN-016). Subject: an upstream entry with a `Path` or `File` that leaves the root, as pak's own
binary repository writes [V-run]. **Live** for such upstreams: the entry is not served and the remote's screen counts it; such a
repository is used directly by its own client or not at all.

### H-4414 · No advisories for Bioconductor

Component: advisories (R-CRAN-025, Q-CRAN-31). Subject: every package of a Bioconductor remote. **Live**: OSV has no Bioconductor
ecosystem [V-live], so no version is marked. What makes it end: OSV publishing one.

### H-4418 · A URL with credentials is printed

Component: credentials (R-CRAN-006). Subject: a user who puts the token into the repository URL despite the setup. **Live** for them: R,
remotes and renv print the URL with the token in their progress lines [V-run], so it reaches terminals and CI logs; renv's lockfile drops it
[V-run]. The setup never writes it.

### H-4613 · renv asks crandb.r-pkg.org for a version no longer current

Component: the clients (R-CRAN-022). Subject: `renv::restore` and `renv::install` of a version the index does not list. **Live**, whatever
the setup says: renv 1.3.1 asks `https://crandb.r-pkg.org/<pkg>/<ver>` for the version's description before it reads `Meta/archive.rds`
and the archived file through Quader, and no option turns that off [V-doc, V-run]. The name and version of a private package reach that
host where the network lets them; where it drops the connection, each such version waits for R's timeout (60 s by default) and is then
installed from Quader. A network that refuses the connection at once costs nothing. Quader cannot answer for that host.

### H-4614 · pak fetches Bioconductor's system requirements from github.com

Component: the clients (R-CRAN-022, Q-CRAN-35). Subject: pak's metadata update. **Live**, whatever the setup says: pkgcache of pak 0.11.2
fetches `bioc-sysreqs.dcf.gz` from github.com at every update, also with `pkg.use_bioconductor = FALSE` and `pkg.sysreqs_db_update =
FALSE`, and goes on when that fails [V-doc, V-run]. No package name is sent; where the network drops the connection, each update waits
about 19 s.

### H-4422 · A package signature is verified only against keys an administrator trusts

Component: signatures (R-CRAN-027, Q-CRAN-34). Subject: a package with `SHA256.sig`. **Live**: without a trusted publisher key the
signature is "Not verified"; Quader ships no keyring of R's own, and CRAN's packages carry no signature [V-live].

### H-4424 · Archived versions through Bioconductor and R-universe remotes are the stored ones alone

Component: the remote's archive (R-CRAN-018). Subject: an upstream without `Meta/archive.rds`, as Bioconductor and R-universe are
[V-live]. **Live** for them: `install_version` finds a version only if the remote stored it before.

### H-4425 · Re-rendering CRAN's `archive.rds` costs CPU on a cache miss

Component: the remote's archive (R-CRAN-018, Q-CRAN-21). Subject: a remote of CRAN. **Live**: a miss reads 38 MB inflated [V-live] with
the strict reader and writes it anew. The read of the file of 2026-12-23 (5,414,253 bytes, 185,695 files of 28,876 names) took 283 ms and
held 25.5 MB at its peak, 20.9 MB of it kept, with 30.3 MB charged; read whole, as before Q-CRAN-121, it held 160 MB [M]. The writer took 0.24 s for 5,189,577 bytes of gzip [M]. Measured once by CRAN-7 on the files of 2026-12-21 [M]: the read of
`archive.rds` (5,862,648 bytes, 185,580 files of 28,861 names) 309 ms; the join with the stored versions and the write 304 ms for
5,155,978 bytes; the index (26,163 entries) read in 153 ms and rendered as `PACKAGES` (7,479,335 bytes) in 33 ms, `PACKAGES.gz`
(2,061,281) in 93 ms and `PACKAGES.rds` (1,974,860) in 83 ms. Through a remote on a workstation: R's first `PACKAGES.rds` 361 ms, the
next 119 ms from the rendition cache.

### H-4559 · A remote's file without an entry is stored unchecked

Component: the remote's check (R-CRAN-017, Q-CRAN-65). Subject: an archived version, and a file below a `Path` the index no longer names.
**Live** for every archived file of a CRAN remote: `Meta/archive.rds` names no digest [V-live], so the file is stored as the upstream sent
it over TLS; its DESCRIPTION's name and version are still held to its path.

### H-4561 · An upstream file of a version R holds equal to a stored one is refused

Component: the remote's commit (R-CRAN-017, Q-CRAN-15). Subject: an upstream directory with two files of one name whose versions R holds
equal (`1.0-1` and `1.0.1`). **Dormant** until such an upstream is configured: the second is answered `502
upstream_package_mismatch` with the file the remote holds, as a second upload of an equal version is refused.

### H-4426 · A mirror fetches source packages only

Component: the mirror (R-CRAN-019, Q-CRAN-26). Subject: a mirror pass. **Live**: binaries and archived versions are stored when a client
first asks, not ahead.

### H-4490 · A DESCRIPTION R reads with a repeated field or an unusual field name is refused

Component: the DCF reader (R-CRAN-004, Q-CRAN-3, Q-CRAN-38). Subject: a package file made by hand whose DESCRIPTION repeats a field, names
a field with white space, a byte outside ASCII or more than 128 bytes, ends a field with " .", or holds a control character. **Dormant**
until such a file is uploaded or a remote's index holds such an entry: R reads it, Quader refuses it with the field and the line. A package
`R CMD build` wrote from a regular DESCRIPTION has none of these [I].

### H-4491 · A dependency on a revision of R's sources is not read

Component: the dependencies (R-CRAN-003, Q-CRAN-39). Subject: `Depends: R (>= r56550)`, which Writing R Extensions allows for R-devel
and R-patched. **Dormant** until such a package arrives: the leaf refuses the field with the entry (`TestR_CRAN_003_DependencyRefusals`).

### H-4505 · A package R installs although its sums fail is refused

Component: the package file (R-CRAN-004, Q-CRAN-46). Subject: a package file whose `SHA256` or `MD5` names a file that is missing, of
another size or with another sum, or whose `SHA256` leaves out a file. **Dormant** until such a file is uploaded or fetched: R installs it
and only leaves out its line "sums checked" [V-doc `install.R`]; Quader refuses it as damaged with the member's name. R's own tools write
sums that hold [V-run].

### H-4660 · A package's page over several repositories can mark two versions Current

Component: the version list of a package's page (R-CRAN-024, Q-CRAN-120). Subject: a package that more than one repository the reader sees
holds. **Live** where a local repository and a remote hold different versions of one name: each repository's current version is marked
**Current**, and the mark does not say of which repository. Each mark is true for the repository that holds the version; which one an
`install.packages` takes depends on the URL R is set up with. **Closed on 2026-12-22** by package POLISH-1: the API names each Current
version's repositories (`currentIn`), and the mark says "in <repository>" beside its badge where more than one version is Current
([Q-UI-2576](../api-and-ui.md#q-ui-2576--a-current-mark-names-its-repository)). A Bastion with **Hide repositories** names no repository
by R-BAS-131, so its page keeps two unnamed marks; the data it serves keep the keys, as H-2439 records.

### H-4661 · The mark of a virtual repository reads no routing rule

Component: `answering` of [current.go](../../../internal/packages/view/current.go) (Q-CRAN-120). Subject: a version list narrowed to a
virtual repository (`repository=<virtual>` with `include=state`) whose rules keep a remote member away from the name although no local
member holds it. **Live** in the API's answer only: the mark takes the first remote that lists the name, where the virtual answers from a
later one; no screen narrows an R package's list to a virtual. What would end it: the resolver's own answer for the name.

### H-4591 · A remote whose upstream cannot be reached refuses a first upload beside it until it has stored its index

Component: the shadowing check (R-REPO-048, R-CRAN-019, Q-CRAN-77, `ServesName` of [names.go](../../../internal/formats/cran/names.go)).
Subject: a local repository that a virtual shares with an online CRAN remote whose upstream cannot be reached, before the remote stored a
source index. **Live**, accepted: the job `cran-remote-index` fails, the check stays unknown, and the first upload of a name by a member
without **manage** is `503 shadow_check_unavailable` until the upstream answers; a member with **manage** passes. The upstream may list
the name the moment it is back, so "not served" would let the upload shadow it, the dependency confusion the check exists to stop
(R-REPO-048: an unreachable upstream fails closed). An offline remote is not
affected: it serves only what it stores (Q-CRAN-77).

### H-5263 · A stored list that cannot be read and cannot be fetched leaves the check of a CRAN remote unknown

Component: the shadowing check (R-REPO-048, R-CRAN-019, Q-CRAN-77, `ServesName` of [names.go](../../../internal/formats/cran/names.go)).
Subject: a remote that stores a list whose bytes are lost, while it is offline or its upstream does not answer, or a list this version does
not parse. **Live**, accepted: a first upload of a name no other list has is `503 shadow_check_unavailable` for a member without
**manage**, since the list may have named it. It ends when the list is stored again. Beside it, accepted: a list the upstream deleted whose
bytes are lost counts as not stored; where its object comes back, it counts again only once a request for that list has looked for it
(Q-STOR-153).

### H-5262 · A name an upstream lists only among built packages no client has read is not compared

Component: the shadowing check (R-REPO-048, R-CRAN-019, Q-CRAN-77, `ServesName` of [names.go](../../../internal/formats/cran/names.go)).
Subject: a caller with **deploy** on a local CRAN repository that a virtual repository shares with a CRAN remote. **Live** for a name
the upstream lists in no source list and only in the list of a platform and R version the remote has not stored. What would end it: a
list of the platforms and R versions of a tree that the remote can read.

### H-4571 · The connection test fetches one package file

Component: the connection test's stage `file` (R-CRAN-019, Q-CRAN-76). Subject: a test of a remote. **Live** on every test: it downloads
the first entry's file, up to 64 MiB, and counts it in the upstream's traffic; a file past 64 MiB is served but its sum is not checked. The
remote holds every file it fetches to its sum (R-CRAN-017), so a tampered file larger than the bound is refused at its first install,
not in the test.
