# Alpine and OpenWrt apk repositories

Status: specified on 2026-12-17; built are the readers and writers (APK-1), the format with its three classes, its indexes, keys, remote
and virtual repositories (APK-2 to APK-5, APK-9), its setup and screens (APK-8), the advisories (APK-6), the package signatures (APK-7)
and the e2e set (APK-10), the indexes an endpoint with exposure rules cuts (APK-EP). Every requirement names the package of
[apk-plan.md](../../projektplan/plans/apk-plan.md) that builds it (`APK-<n>`). The key custody and the index regeneration of signed
operating-system repositories are [R-REPO-080](../repositories-and-proxy.md#r-repo-080--signing-keys-of-a-repository-whose-format-signs-its-index) and [R-REPO-081](../repositories-and-proxy.md#r-repo-081--index-builds-of-a-format-that-builds-its-index) (packages RPM-1 and RPM-2), which this format uses (R-APK-009, R-APK-010). Facts marked
[V] were read in this repository's code at `9c2924ad3` (2026-12-17).

This page specifies how Quader serves apk repositories: the format `apk` with the classes `local`, `remote` and `virtual`, for Alpine
Linux and for OpenWrt from 25.12 on, which moved from opkg to apk; the repository layout apk reads (`<path>/<architecture>/`); the two
indexes apk reads, `APKINDEX.tar.gz` (v2) and `Packages.adb` (v3), which Quader builds for every architecture directory of a local or
virtual repository and signs with the repository's own RSA key; the key file a client installs in `/etc/apk/keys/`; the upload of a
`.apk` by `PUT`; how a remote passes Alpine's and OpenWrt's trees through and stores an index only when an upstream key verifies it; how a
virtual repository merges its members' indexes and signs them with its own key; advisories from OSV's ecosystem `Alpine`; the package
signature of a v2 `.apk`; the screens, the setup and the tests. Mechanisms shared by all formats are owned by other pages and only refined
here:

| Topic | Owner |
|---|---|
| Repository model, classes, keys, patterns, the virtual resolution, claims and pins, the deploy target, the reindex operation | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-003, R-REPO-016, R-REPO-019 to R-REPO-023) |
| Remote request path, flights, periods, the negative cache, presets, probes, mirrors | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-024 to R-REPO-029, R-REPO-041, R-REPO-050 to R-REPO-052, R-REPO-062, R-REPO-065) |
| Items, generated items, the publication port, the trash can, quotas | [storage.md](../storage.md) (R-STOR-003, R-STOR-005, R-STOR-007, R-STOR-012, R-STOR-022) |
| Basic credentials with any user name, the 401 challenge | [identity-and-authentication.md](../identity-and-authentication.md) (R-AUTH-001, R-AUTH-002) |
| Actions, name and path patterns, the cache fill, virtual repositories, hidden existence | [authorization.md](../authorization.md) (R-AUTHZ-005, R-AUTHZ-006, R-AUTHZ-008, R-AUTHZ-009, R-AUTHZ-016) |
| Format contract, kit, job-built indexes, the stored-secret key ring, untrusted input | [architecture.md](../architecture.md) (R-ARCH-005, R-ARCH-008, R-ARCH-010, R-ARCH-012, R-ARCH-021, R-ARCH-028) |
| The signed indexes of Debian, the model of the key and the job | [formats/debian.md](debian.md) (R-DEB-010, R-DEB-015 to R-DEB-018) |
| Advisories | [vulnerability-scanning.md](../vulnerability-scanning.md) (R-VULN-003, R-VULN-009) |
| The malware gate, signatures and the signature gate, the Bastion | [malware-scanning.md](../malware-scanning.md) (R-MAL-013, R-MAL-016), [signatures.md](../signatures.md) (R-SIG-002, R-SIG-006, R-SIG-063), [bastion.md](../bastion.md) |
| The connection test's stages | [api-and-ui.md](../api-and-ui.md) (R-UI-288) |

Covers: [features/formats/alpine.md](../../features/formats/alpine.md) (`PKG-APK-*`); `PKG-APK-010` and `PKG-APK-014` are not offered
(the Deferred table). The catalogue of opkg ([features/formats/opkg.md](../../features/formats/opkg.md)) is not covered: OpenWrt reads
apk from 25.12 on, and the owner replaced opkg by Cargo on 2026-12-17.

External references, normative wherever this page does not say otherwise: apk-tools' manual pages
[apk-repositories(5)](https://gitlab.alpinelinux.org/alpine/apk-tools/-/blob/v3.0.12/doc/apk-repositories.5.scd),
[apk-keys(5)](https://gitlab.alpinelinux.org/alpine/apk-tools/-/blob/v3.0.12/doc/apk-keys.5.scd),
[apk-package(5)](https://gitlab.alpinelinux.org/alpine/apk-tools/-/blob/v3.0.12/doc/apk-package.5.scd),
[apk-v2(5)](https://gitlab.alpinelinux.org/alpine/apk-tools/-/blob/v3.0.12/doc/apk-v2.5.scd) and
[apk-v3(5)](https://gitlab.alpinelinux.org/alpine/apk-tools/-/blob/v3.0.12/doc/apk-v3.5.scd); the
[OSV schema](https://ossf.github.io/osv-schema/) and [osv.dev's data sources](https://google.github.io/osv.dev/data/).

## Conventions on this page

| Placeholder | Meaning |
|---|---|
| `<repo>` | The repository URL, `https://quader.example.com/api/apk/<p>/<r>` *(example)* |
| `<p>/<r>` | The project key and the repository key; `alpine-local`, `alpine-remote`, `alpine` are example keys of the three classes |
| `<path>` | The directories above an architecture directory: `v3.25/main` for Alpine, `releases/25.12.6/packages/x86_64_generic` for OpenWrt *(examples)* |
| `<arch>` | An architecture directory: `x86_64`, `aarch64`, `aarch64_generic` *(examples)* |
| `<name>`, `<version>` | A package's name and version as apk writes them: `busybox`, `1.37.0-r30`, `9f-r0` *(examples)* |
| `<keyfile>` | The file name of a repository's public key (R-APK-011): `alpine-local-1a2b3c4d.rsa.pub` *(example)* |

Tags: [V] read in this repository's code at `9c2924ad3`; [V-doc] read on 2026-12-17 in apk-tools' source at the tags `v2.14.14`
(2026-12-11), `v3.0.5` and `v3.0.12` (2026-12-10), or on its `master` at `61ca2f6` (2026-12-16), or in OpenWrt's `openwrt-25.12` branch;
[V-docker] run on 2026-12-17 in the official images `alpine:3.22.8` (apk-tools 2.14.13), `alpine:3.25.1` (apk-tools 3.0.12) and
`openwrt/rootfs:armsr-armv8-25.12.6` (apk-tools 3.0.5, `apk-mbedtls`) without network, against indexes and keys made in the run, and for
the credentials against a local HTTP server; [V-live] one request to the upstream named, on 2026-12-17; [I] inferred, proven by the test
the requirement names.

## Client behaviour this page relies on

| Fact | Tag | Used by |
|---|---|---|
| A repository line is `ndx [@tag] <url>` or `[v2\|v3] [@tag] <url> [component...]`; without a type it is `v2`, or `ndx` when the URL ends in `.adb` or `.tar.gz`. A `v2` line reads `<url>/<arch>/APKINDEX.tar.gz`, a `v3` line `<url>/<arch>/Packages.adb`, an `ndx` line the file it names; `<arch>` is the database's architecture (`/etc/apk/arch`) | [V-doc] `apk-repositories(5)` of 3.0.5 and 3.0.12, `repoparser.c` | R-APK-002, R-APK-006 |
| apk 2.14 fetches a package from `<url>/<A: of its index entry>/<name>-<version>.apk` | [V-doc] `apk_repo_format_real_url` of v2.14.14 `database.c` | R-APK-007 |
| apk 3.0 fetches a package of a v2 index whose entries name one architecture from `<url>/<arch>/<name>-<version>.apk`, otherwise from `${arch}/${name}-${version}.apk` with the package's own architecture; a v3 index's `pkgname-spec` replaces either, relative to the line's URL (`v2`, `v3`) or to the index file's directory (`ndx`) | [V-doc] v3.0.12 `database.c` 931 to 940, 1544 to 1553, 1626 to 1643; [V-docker] a `Packages.adb` without `pkgname-spec` sent a `noarch` package to `<url>/noarch/` ("No such file or directory"), one with `aarch64/${name}-${version}.apk` installed it | R-APK-007, R-APK-008 |
| A `pkgname-spec` that holds `://` is an address of its own: apk 3.0.12 read the index from port 8081 and fetched the package from the server on port 8082 the spec named, through a `v3` and an `ndx` line. One with `../../../elsewhere/` was asked below the line's URL with its `..` as written | [V-docker] 2026-12-24, [make-pkgname-spec.sh](../../../internal/formats/apk/adb/testdata/make-pkgname-spec.sh); [V-doc] `apk-mkndx(8)`, v3.0.12 `database.c` 673 to 692, 1548 to 1554 | R-APK-015, Q-APK-84 |
| Alpine's own v3.25 `main/x86_64` indexes: `APKINDEX.tar.gz` writes `A:x86_64` for all 6,101 entries; `Packages.adb` keeps `arch: noarch` for 2,765 of 6,118 packages and sets `pkgname-spec: x86_64/${name}-${version}.apk` | [V-live] | R-APK-007, R-APK-008 |
| A v2 index is one or more signature gzip members, each a tar entry `.SIGN.<type>.<key file name>` without the end-of-archive blocks, followed by the index gzip member (a tar of `DESCRIPTION` and `APKINDEX`); the signature covers the bytes of that index gzip member; the types are `RSA` (SHA-1), `RSA256`, `RSA512` and `DSA`; the key is the file of exactly that name among the trusted keys | [V-doc] v2.14.14 `package.c`, v3.0.12 `extract_v2.c`; [V-live] v3.25's index | R-APK-007, R-APK-010 |
| An RSA-4096 `.SIGN.RSA256.<name>` signature of an index is accepted by apk 2.14.13 and 3.0.12. Without the key apk 2.14.13 prints `WARNING: opening <url>: UNTRUSTED signature` and exits 0, ignoring the repository; apk 3.0.12 prints `ERROR: Refusing to use untrusted repository indexes: UNTRUSTED signature` and exits 99 | [V-docker] | R-APK-010, H-4024 |
| Of several signatures (v2 members, v3 `SIG` blocks) the first one by a trusted key decides; the others are skipped | [V-doc] v2.14.14 `package.c` 581, v3.0.12 `extract_v2.c`, `adb.c` 172 to 175 | R-APK-012 |
| A v3 index is an ADB file of the schema `indx` (description, packages, `pkgname-spec`), compressed (`ADBd`) or not (`ADB.`); its signature block v0 holds the hash algorithm (SHA-512), a key id and the signature over the schema, the block's header and the SHA-512 of the ADB block; the key id is the first 16 bytes of SHA-512 over the public key (PKCS#1 `RSAPublicKey` for RSA, the uncompressed point for EC); the key's file name plays no part | [V-doc] `apk-v3(5)`, v3.0.12 `adb.c`, `crypto_openssl.c`, v3.0.5 `crypto_mbedtls.c`; [V-live] the key ids of Alpine's (RSA 4096) and OpenWrt's (ECDSA P-256) indexes computed from their keys | R-APK-008, R-APK-010 |
| An RSA-4096 v3 index signature made by `apk mkndx --sign-key` is accepted by apk 3.0.12 and by OpenWrt's `apk-mbedtls` 3.0.5, through a `v3` line and through an `ndx` line | [V-docker] | R-APK-008, R-APK-010 |
| Keys are read from every file of `/etc/apk/keys` (and `/lib/apk/keys` in 3.0); a PEM `SubjectPublicKeyInfo` file is accepted | [V-doc] v3.0.12 `context.c` 157 to 162; [V-docker] | R-APK-011 |
| A package fetched from a repository is checked against the identity its index names, not by its own signature; a package added by its file name (`apk add ./x.apk`) is checked against its own signature unless `--allow-untrusted` | [V-doc] v2.14.14 `database.c` 2951, `app_add.c` 176; v3.0.12 `database.c` 729, 3290 | R-APK-003, R-APK-024 |
| A v2 `.apk` is three or more concatenated gzip members: the signature `.SIGN.<type>.<key>`, the control part (`.PKGINFO` of `key = value` lines and install scripts), the data part; `.PKGINFO`'s `datahash` is the SHA-256 of the compressed data member; the identity is the SHA-1 of the compressed control member, written `C:Q1<base64>`; the signature covers the compressed control member when `datahash` is present | [V-doc] `apk-v2(5)`, v3.0.12 `extract_v2.c`; [V-live] Alpine's `libjpeg-9f-r0.apk`: its identity equals its index's `C:`, its `datahash` the data member's SHA-256 | R-APK-003 |
| A v3 `.apk` is an ADB file of the schema `pckg` with `DATA` blocks; its identity is the SHA-256 of its ADB block; OpenWrt's packages carry no signature | [V-doc] `apk-v3(5)`; [V-live] OpenWrt's `464xlat-13.apk`: its index hash equals its ADB block's SHA-256 | R-APK-004 |
| OpenWrt's `464xlat-13.apk` tags the arrays of its package info with the type of an object (`0xe`) where `apk-v3(5)` names an array (`0xd`) | [V-live]; [V-doc] `apk-v3(5)` | R-APK-004, Q-APK-19 |
| Each `DATA` block of a v3 package begins with two 32-bit numbers, the place of its file's directory in the package's paths and the file's place in that directory, both counted from 1; the content follows. The blocks stand in the order of the list. An empty file and one with a target (a link, a device, a pipe) have none | [V-live] `464xlat-13.apk`; [V-docker] 2026-12-26, a package of `apk mkpkg` 3.0.12 | R-APK-004, Q-APK-22660 |
| apk 3.0.12 refuses a version a number of which exceeds 2^64 − 1 (`apk version -c 1.18446744073709551616`) | [V-docker] | R-APK-005 |
| An index of Quader's writers (Alpine's `libjpeg-9f-r0.apk` and `kea-3.2.1-r1.apk`, a test key of 2,048 bits) is accepted: the v2 index by apk 2.14.13 and 3.0.12, which fetch both packages from it; the v3 index, signed by an RSA and an ECDSA P-256 key, by apk 3.0.12 through an `ndx` line with either key alone; without a key both refuse or warn as above | [V-docker] | R-APK-007, R-APK-008, R-APK-012 |
| apk 2.14.13 and 3.0.12 read a line of a v2 index of up to 127 KiB, and the lines of a letter `D:`, `p:` or `i:` as one list; Alpine's own indexes begin a further line where one would pass 32 KiB, its line feed included | [V-docker] 2026-12-25, lists of 12,000 names on several lines; [V] `community/x86_64` of v3.25 | R-APK-007, Q-APK-4660 |
| apk 3.0.12 writes a v2 index entry's fields in the order `C P V A S I T U L o m t c k D p i` (apk 2.14.13 `apk index`: the same without `k`) | [V-doc] v3.0.12 `package.c` 840; [V-docker] | R-APK-007 |
| Alpine's apk (libfetch) sends the first request without credentials; after a `401` it retries once with the URL's user information as Basic, else with `.netrc` (`NETRC`, else `$HOME/.netrc`, the line whose `machine` is the host without its port), else with `HTTP_AUTH` as the raw `Authorization`. Without any it prints `WARNING: updating <url>: HTTP 401: Unauthorized` and exits 1 | [V-doc] `libfetch/http.c` of v2.14.14, v3.0.5, v3.0.12; [V-docker] 2.14.13 and 3.0.12, `.netrc` with `machine <host>` for a URL on port 18765 | R-APK-020, R-APK-021 |
| OpenWrt's apk 3.0.5 runs `wget -q -T <t> <url> -O -`, which is `uclient-fetch`: it reads no `.netrc` and no `HTTP_AUTH`, sends the URL's user information as Basic after a `401`, and fails with `ERROR: wget: exited with error 8`; apk prints the URL with the password masked (`u:*@`) | [V-doc] v3.0.5 `io_url_wget.c`, the meson option `url_backend`; [V-docker] | R-APK-020, R-APK-021, H-4020 |
| BusyBox `wget` of Alpine 3.22 and 3.25 sends a `--header "Authorization: Basic $(printf %s '<user>:<token>' \| base64 -w0)"`, and the URL's user information, with the first request | [V-docker] | R-APK-021 |
| OpenWrt 25.12.6 lists `ndx` lines ending in `packages.adb` in `/etc/apk/repositories.d/distfeeds.list`: `<base>/targets/<target>/<subtarget>/packages/packages.adb`, `<base>/packages/<arch>/<feed>/packages.adb` for `base`, `luci`, `packages`, `routing`, `telephony` and `video`, and the kernel modules' `targets/…/kmods/<version>/packages.adb`; its architecture is `aarch64_generic` on `armsr/armv8`; it trusts `/etc/apk/keys/openwrt-25.12.pem`, an ECDSA P-256 key; apk 3.0.5 also reads `v3` lines | [V-docker]; [V-doc] `include/feeds.mk`, `package/system/openwrt-keyring` of `openwrt-25.12` | R-APK-015, R-APK-021 |
| OpenWrt's `packages.adb` lists unsigned v3 packages by SHA-256, names no `pkgname-spec`, and has a detached OpenPGP signature `packages.adb.asc` beside it, which apk does not read | [V-live] `releases/25.12.6/packages/<arch>/base/` | R-APK-015 |
| `https://cdn.alpinelinux.org/` (the lines of the `alpine:3.25.1` image) and `https://dl-cdn.alpinelinux.org/alpine/` (the lines of the images 3.21 to 3.24) serve the same tree (`edge`, `latest-stable`, `v3.0` to `v3.25`); they send `ETag` and `Last-Modified` and no `Cache-Control`; `Packages.adb` exists for `v3.25` and `edge`, not for `v3.22` to `v3.24` | [V-live], [V-docker] | R-APK-015, R-APK-017 |
| v3.25 `main/x86_64`: `APKINDEX.tar.gz` 538,946 bytes (its `APKINDEX` 2,415,947 bytes), `Packages.adb` 694,974 bytes | [V-live] | R-APK-015 |
| Alpine 3.22 ships apk-tools 2.14.13, 3.23 and 3.24 apk-tools 3.0.9, 3.25 apk-tools 3.0.12; 3.22 to 3.25 are supported (3.21 ended 2026-11-01) | [V-docker], [V-live] endoflife.date | R-APK-020 |
| On `master` after 3.0.12 the v2 index is deprecated and loading one prints a warning | [V-doc] `master` `apk-repositories(5)` | Q-APK-3 |
| OSV's ecosystem `Alpine`: `Alpine/all.zip` of 10,347,128 bytes with 12,067 records `ALPINE-CVE-…`, every entry of the ecosystem `Alpine:v3.2` to `Alpine:v3.25` (none of `edge`), named by the source package (`pkg:apk/alpine/<name>?arch=source`), `ECOSYSTEM` ranges in apk versions; from Alpine's SecDB under CC-BY-SA 4.0; OSV has no ecosystem of OpenWrt | [V-live], osv.dev `docs/data.md` | R-APK-023 |
| apk-tools is GPL-2.0-only | [V-doc] its `LICENSE` | Q-APK-13 |
| A package file answered `503` with `Retry-After: 2` is asked for once: apk ignores `Retry-After`, does not retry, and `apk add` exits 1 with `ERROR: <name>-<version>: HTTP 503: Service Unavailable` (3.0.12), `ERROR: <name>-<version>: temporary error (try again later)` (2.14.13) or `ERROR: wget: exited with error 8` and `ERROR: <name>-<version>: unexpected end of file` (OpenWrt's 3.0.5); the body is not printed. The next `apk add` asks again and installs from a `200` | [V-docker] against a local HTTP server that answered the package `503` once and always | R-MAL-016, R-APK-025 |

## The format

### R-APK-001 · The apk format and its descriptor
Priority: **P2** · Covers: PKG-APK-001

Built (2026-12-17, package APK-2): [format.go](../../../internal/formats/apk/format.go) (the descriptor of the class `local`, `Inspect`),
[store.go](../../../internal/formats/apk/store.go) and [formatdata/apk](../../../internal/formatdata/apk/store.go) (the data port and its table
`apk_packages`, Q-APK-25), [hooks.go](../../../internal/formats/apk/hooks.go) (`RemovalLocker`, `ItemsRestorer`), [view.go](../../../internal/formats/apk/view.go),
[exposure.go](../../../internal/formats/apk/exposure.go). The class `remote` with `upstreamPresets`, `probePath`, the two TTLs,
`settingsSchema`, `DownloadUnit` and `PassThrough` came with APK-4 ([remote.go](../../../internal/formats/apk/remote.go)), the class
`virtual` with APK-5 ([virtual.go](../../../internal/formats/apk/virtual.go)), the `clients` `apk` and `apk-openwrt` with APK-8
([setup.go](../../../internal/formats/apk/setup.go)), the vulnerability adapter with APK-6
([vuln.go](../../../internal/formats/apk/vuln.go), R-APK-023), the signature adapter with APK-7
([signatures.go](../../../internal/formats/apk/signatures.go), R-APK-024). A copy is refused until the indexes
exist (Q-APK-27).

The format `apk` is registered in `internal/formats/all` ([all.go](../../../internal/formats/all/all.go) [V], after `maven`). Its package
is `internal/formats/apk`, its data port `internal/formatdata/apk` (Q-APK-1). Its descriptor:

| Field | Value | Why |
|---|---|---|
| `name`, display name | `apk`, `Alpine (apk)` | the protocol's name, as `deb` is APT's; Alpine is the name its users look for, and OpenWrt's users know apk |
| `classes` | `["local","remote","virtual"]` | PKG-APK-001 |
| `protocolBasePath` | `/api/apk/{project}/{key}/` | the URL of a repository line (R-APK-002) |
| `upstreamPresets` | `alpine`, the default; `openwrt` | R-APK-017, Q-APK-17 |
| `probePath` | `latest-stable/main/x86_64/APKINDEX.tar.gz`; the preset `openwrt` its own | R-APK-017 |
| `defaultMetadataTtlSeconds`, `defaultNotFoundTtlSeconds` | `600`, `300` | as Debian's indexes (Q-APK-18) |
| `patternSubject`, `packageNames` | `name`, `true` | patterns, claims and rules act on the package name |
| `priorityMembers`, `pinsAndClaims`, `ownershipDefault` | `true`, `true`, `enforce` | a local package name keeps remotes away from it (R-APK-019) |
| `clients` | `apk` (Alpine) and `apk-openwrt` (OpenWrt) | R-APK-021 |
| `PropertyPrefix` | `apk.` | `apk.name`, `apk.version`, `apk.arch`, `apk.path`, `apk.origin` on every package (R-APK-003, R-APK-022); `apk.unread` on a remote's package an upload would refuse for its entry (R-APK-015), and `apk.unreadBy` once a later read refused it too |
| `settingsSchema` | the member `apk`: a remote's `upstreamKeys` | R-APK-016 |
| `MaxDocumentBytes` | 64 MiB | an upstream's `APKINDEX.tar.gz` or `Packages.adb` (R-APK-015) |
| `VersionFetch` | `FetchAnyFile` | a version is one `.apk` per architecture directory |
| `DownloadUnit` | `DownloadUnitVersion` | the `.apk` files of one version one caller fetches are one download |
| `PassThrough` | `true` | a remote's packages are answered from the engine's answer (R-REPO-044) |
| `Limits` | 1,000 entries, 64 MiB uncompressed, ratio 100:1, a manifest entry of 1 MiB | the control part of a v2 package and a v3 package's ADB block (R-APK-003, R-APK-004) |
| Bastion facts | error shape `problem`; no route read with a body | Q-APK-14 |

- The format implements `ItemsRestorer`, `RemovalLocker`, `RawDeployer`, `ScreenPublisher`, `VulnerabilityAdapter` with
  `match.QualifiedAdapter` (R-APK-023), `Exposure`, and the signature adapter of R-SIG-022 (R-APK-024); on its remote adapter
  `PrepareFill`, `FillInspector`, `Probes` (R-APK-015, R-APK-016) and `NameServer` (R-APK-019); its virtual adapter merges no path in
  the core, its handlers merge (R-APK-018).
- `internal/archtest` keeps the platform free of the format: no package outside `internal/formats/apk`, `internal/formatdata/apk` and the
  composition root names it ([imports.go](../../../internal/archtest/imports.go) [V]). The shared packages it adds to are the advisory keys
  (R-APK-023: `keys_apk.go`, `store/apk.go`, `vuln_apk.sql`) and the signature scheme (R-APK-024: `scheme/apkrsa/`), each in files of its
  own.

Acceptance criteria:

- Unit (`formats/all`): the descriptor registers; the kit runs over the format (`TestR_APK_001_R_APK_026_Conformance`).

### R-APK-002 · The repository URL, the layout and the routes
Priority: **P2** · Covers: PKG-APK-002

Built (2026-12-17, packages APK-2 and APK-3) for the local class: [routes.go](../../../internal/formats/apk/routes.go) (the layout, `Match`,
`Classify`), [handlers.go](../../../internal/formats/apk/handlers.go), [index.go](../../../internal/formats/apk/index.go) (the indexes) and
[handlers_keys.go](../../../internal/formats/apk/handlers_keys.go) (`-/keys/`); a remote's indexes with APK-4
([handlers_remote.go](../../../internal/formats/apk/handlers_remote.go)), a virtual repository's indexes and keys with APK-5
([virtual.go](../../../internal/formats/apk/virtual.go)).

A repository holds packages in **architecture directories**: `<path>/<arch>/`, where `<path>` is zero to six directories and `<arch>`
the last directory (Q-APK-2). Alpine's mirrors use `<branch>/<repository>/<arch>/` (`v3.25/main/x86_64/`); OpenWrt's
`releases/<version>/packages/<arch>/<feed>/`, `releases/<version>/targets/<target>/<subtarget>/packages/` and
`releases/<version>/targets/<target>/<subtarget>/kmods/<kernel>/`, seven directories [V-live]. A directory name is 1 to 64 characters of
`[A-Za-z0-9._+-]`, starts with a letter or a digit and is not `.` or `..`; `-` as the first path segment is Quader's own (`-/keys/`,
R-APK-011). A file name may also hold `~`, which a version with a commit hash carries (R-APK-005): 153 of the 743 packages of OpenWrt
25.12.6's `x86_64/base`, such as `adb-5.0.2~6fe92d1a-r5.apk` [V-live].

The routes below `/api/apk/{project}/{key}/`, each matched by the route's own `Match` because a path has any number of directories
([route.go](../../../internal/formats/route.go) [V]):

| Route | Method | Answer |
|---|---|---|
| `apk.index.get` | `GET`, `HEAD` | `<path>/<arch>/APKINDEX.tar.gz`, `<path>/<arch>/Packages.adb`; on a remote and a virtual also any other `*.adb` and its `*.adb.asc` (OpenWrt's `packages.adb`, R-APK-015, R-APK-018) |
| `apk.package.get` | `GET`, `HEAD` | `<path>/<arch>/<name>-<version>.apk` (`application/vnd.apk`, no transformation) |
| `apk.package.put` | `PUT` | the upload of R-APK-013, on a local repository and through a virtual's deploy target |
| `apk.keys.list` | `GET` | `-/keys/`: the names of the key files, one per line (`text/plain`) (R-APK-011) |
| `apk.keys.get` | `GET`, `HEAD` | `-/keys/<keyfile>` (R-APK-011) |

- `<repo>/<path>` is what a `v2` or `v3` line names, and apk appends `/<arch>/…` (Q-APK-2); `<repo>/<path>/<arch>/Packages.adb` is what an
  `ndx` line names.
- Every other path answers `404` `apk_not_found`. The protocol has no listing of directories; the screens list them (R-APK-022).

Acceptance criteria:

- Unit (`internal/formats/apk`, milliseconds): the routes match the paths of both layouts above, refuse `..`, an empty segment, a segment
  of 65 characters and `-` as a directory; `-/keys/` reaches only the key routes.

### R-APK-003 · What is read of a v2 package
Priority: **P2** · Covers: PKG-APK-005

Built (2026-12-17, package APK-1): [apkfile.go](../../../internal/formats/apk/apkfile/apkfile.go) (the one pass, the control tar, the data member's
SHA-256), [members.go](../../../internal/formats/apk/apkfile/members.go) (the member boundaries and their hashes), [pkginfo.go](../../../internal/formats/apk/apkfile/pkginfo.go)
(`.PKGINFO`), [signature.go](../../../internal/formats/apk/apkfile/signature.go) (the signature member, its check and its writing), [info.go](../../../internal/formats/apk/apkfile/info.go)
(the fields, the identity). Built (2026-12-17, package APK-2): the row, the properties and the stream into the store, `publish` and
`properties` of [upload.go](../../../internal/formats/apk/upload.go) over the data port.

A v2 `.apk` is read through the format's bounded reader (`untrusted`, R-ARCH-028) in one pass, without unpacking its data part:

- **Members.** Gzip members in order: zero to eight signature members (each one tar entry `.SIGN.<type>.<key>` of at most 64 KiB, as apk
  reads none larger [V-doc]; a key's file name has at most 255 bytes,
  [Q-APK-93760](#q-apk-93760--a-signatures-key-name-is-no-longer-than-a-file-name)), then the control member, then the data member. A member boundary is where a gzip member ends; a file
  whose signature members follow its control member, or that has no control member, is refused (`apk_package_invalid`). So is a signature
  or control member with a PAX global header, a sparse entry, an entry with two extension headers of a kind or an extension header without
  its entry ([Q-ARCH-1600](../architecture.md#q-arch-1600--an-entry-of-a-tar-has-one-extension-header-of-a-kind)), one with an entry of
  another type than `0` to `7`, the old type of a file (a zero byte) among them
  ([Q-ARCH-48930](../architecture.md#q-arch-48930--a-pax-header-is-refused-in-the-forms-that-readers-of-a-tar-do-not-read-alike)), and one
  with bytes other than zeros after the end of its tar
  ([Q-APK-4662](#q-apk-4662--the-reader-of-apkindextargz-holds-the-rules-of-the-shared-tar-reader)).
- **The control member** is a tar of at most the descriptor's limits (1,000 entries, 64 MiB uncompressed, 100:1), holding `.PKGINFO` of
  at most 1 MiB and the install scripts, whose text is kept to be shown and never run (R-APK-11560).
- **The data member** is held to `datahash` as a whole and not unpacked. Of its tar only the first header's name is looked at, so that a
  signature or control member in its place is refused with a sentence that says so; no fact of the package comes from it
  ([Q-APK-4663](#q-apk-4663--the-names-in-a-v2-packages-data-member-are-not-checked), H-5091).
- **`.PKGINFO`**: lines `key = value`, `#` comments. Read: `pkgname`, `pkgver`, `pkgdesc`, `url`, `builddate`, `packager`, `size`, `arch`,
  `origin`, `commit`, `maintainer`, `license`, `depend` (each), `provides` (each), `install_if`, `replaces` (each), `provider_priority`,
  `triggers`, `datahash`. `pkgname`, `pkgver`, `arch` and `datahash` are required (a package without `datahash` is apk-tools 1's and
  refused). The name and version follow R-APK-005.
- **The identity** is the SHA-1 of the control member's compressed bytes; the data member's SHA-256 must equal `datahash`
  (`apk_package_invalid` otherwise). Both are computed while the bytes stream into the store.
- **Kept** as the package's metadata (the data port's row, R-APK-013): directory, name, version, architecture, the format `v2`, the
  identity, `datahash`, the size of the file and `size` (installed), description, URL, license, origin, maintainer, build time, commit,
  dependencies, provides, install-if, replaces, provider priority, and each signature member's type and key name (R-APK-024). Descriptive
  text is kept with U+FFFD in place of what the database refuses, and a relation that is no valid UTF-8 refuses the package
  ([Q-APK-120](#q-apk-120--a-packages-descriptive-text-is-cleaned-where-the-package-is-read-a-relation-that-is-no-text-refuses-it)).
- **Properties** of every package: `apk.name`, `apk.version`, `apk.arch` (the directory's), `apk.path` (`<path>`), `apk.origin`
  (PKG-APK-005).

Acceptance criteria:

- Unit (`internal/formats/apk/apkfile`, about 1 s with the fuzz corpus): Alpine's `libjpeg-9f-r0.apk` (1,268 bytes, committed) reads
  `C:Q13VUldBUyZjwWS1gQKnAhPvkOhZg=`, its `datahash` checked, its signature member named; a package with a changed data byte, with its
  signature after the control member, with a 65 KiB signature, a control tar of 1,001 entries, an entry of another type than `0` to `7` or a byte other than zero after the end of a member's tar is refused; a control name in the data
  member changes no fact of the package; a fuzz target over the reader.

### R-APK-004 · What is read of a v3 package
Priority: **P2** · Covers: PKG-APK-001

Built (2026-12-17, package APK-1): [adb/read.go](../../../internal/formats/apk/adb/read.go) (the file, its blocks and their bounds),
[adb/adb.go](../../../internal/formats/apk/adb/adb.go) (the values and the schemas), [adb/decode.go](../../../internal/formats/apk/adb/decode.go) (`ReadPackage`: the package info, the
scripts, the signature blocks), [adb/files.go](../../../internal/formats/apk/adb/files.go) (the `DATA` blocks against the file
list). An array is read under the object's tag too, as OpenWrt writes it (Q-APK-19). Built (2026-12-17, package APK-2): the row, the
properties and the stream into the store, as R-APK-003's.

A v3 `.apk` (OpenWrt's, and what `apk mkpkg` writes) is an ADB file of the schema `pckg`:

- **The file** starts with `ADB.` (uncompressed) or `ADBd` (deflate) after which the blocks follow; `ADBc` (a compression named in the
  file) is refused while no client Quader serves writes it (OpenWrt builds apk without zstd [V-doc]). Blocks: one `ADB`, zero to eight
  `SIG`, then `DATA`; the reader checks each block's header and alignment and reads the `ADB` block whole, at most 64 MiB, and streams
  the `DATA` blocks to the store.
- **The `DATA` blocks are the files the ADB block lists**, whose identity the index names: each is the next file of the list that has
  content, of the size and the hash (SHA-1, SHA-256 or SHA-512) the list names, and none is missing. A package with another block is refused with the
  file's name ([Q-APK-22660](#q-apk-22660--a-v3-packages-data-are-held-to-the-file-list-of-its-adb-block)): `422 apk_package_invalid` of an
  upload, `502 apk_identity_mismatch` of a remote. Nothing is stored.
- **Read of the ADB block**: the package info (name, version, hashes, description, arch, license, origin, maintainer, url, repo-commit,
  build-time, installed-size, file-size, provider-priority, depends, provides, replaces, install-if, recommends, layer, tags), the
  scripts and the trigger's folders (R-APK-11560); the file list is walked in place for the check above and not kept. A `hashes` or a `repo-commit` of more than 64 bytes is refused, and so is a package whose info decodes to more
  than 256 MiB (Q-APK-82), or one with a dependency R-APK-005 refuses.
- **The identity** is the SHA-256 of the ADB block. A signature block of a package is recorded (its key id), not checked: OpenWrt's are
  unsigned and apk checks the index's identity (R-APK-024).
- Kept and the properties as R-APK-003, cleaned the same way, the format `v3`.
- **The memory**: the ADB block and what its package info decodes to are charged to the replica's memory guard before they are held, of an
  upload, of a check and of a remote's fetch ([Q-APK-45340](#q-apk-45340--what-a-v3-package-decodes-to-is-charged-until-its-request-ends)).
  Without room the answer is `503 server_busy`, and nothing is stored.

Acceptance criteria:

- Unit (`internal/formats/apk/adb`, about 1 s with the fuzz corpus): OpenWrt's `464xlat-13.apk` (4,751 bytes, committed) reads its
  name, version and the SHA-256 its index names; a block that overruns the file, a second `ADB` block and an ADB block of 64 MiB + 1 are
  refused; a fuzz target. `TestR_APK_004_APackagesDataAreTheFilesItsListNames`: a package of `apk mkpkg` (652 bytes, committed) reads, and
  with one byte of a file changed, or a block left out, added or in another place, it is refused;
  `TestR_APK_004_AFileListIsWalkedWithinBounds`; `TestR_APK_004_WhatAPackageKeepsIsChargedBeforeItIsRead`.
- Unit (`internal/formats/apk`, milliseconds): `TestR_APK_004_AV3PackageIsChargedWhileItIsUsed`: an upload and a fetch with room, without
  room, and a fetch that is refused.

### R-APK-005 · Names, versions and architectures
Priority: **P2** · Covers: PKG-APK-001

Built (2026-12-17, package APK-1): [version.go](../../../internal/formats/apk/version/version.go) (the grammar and the order),
[dependency.go](../../../internal/formats/apk/version/dependency.go) (a dependency `<name>[<op><version>]`, `!` for a conflict, and its v3 match bits),
[info.go](../../../internal/formats/apk/apkfile/info.go) (names and architectures). A number of a version must fit 64 bits, as apk's must [V-docker].

- **A name** is what `apk-package(5)` allows: 1 to 128 characters of `[A-Za-z0-9._+-]`, not starting with `-` or `.`. Names are compared as
  written; apk's names are case-sensitive.
- **A version** is apk's grammar: `<digits>{.<digits>}[<letter>]{_<suffix>[<digits>]}[~<hash>][-r<digits>]`, the suffixes `alpha`,
  `beta`, `pre`, `rc` (before the release) and `cvs`, `svn`, `git`, `hg`, `p` (after it). A version outside it, or longer than 128 bytes, is refused
  (`apk_package_invalid`); an entry of an index with one is left out, alone.
- **The order** of two versions is apk's, written from `apk-package(5)` and `apk-version(8)` (Q-APK-13) and held to apk's own answers by a
  table test: `apk version -t` of apk-tools 3.0.12 over 200 pairs, run once in the official image and committed as the table.
- **No version is a prerelease** on the screens or for the cleanup: apk installs the highest version an index lists, a suffix before the
  release included (Q-APK-28). The sort key the version screens order by is the order's ([sortkey.go](../../../internal/formats/apk/version/sortkey.go), APK-2).
- **A dependency's name** holds no white space and none of `! < > = ~`, and its version does not begin with `~`: a v3 file stores name,
  relation and version apart, and Quader keeps and signs the text of the three, which would read as another dependency or as none. A v3
  package or index with such a dependency is refused.
- **An architecture** of a package is its `arch`; `noarch` stands in any architecture directory (R-APK-013).

Acceptance criteria:

- Unit (`internal/formats/apk/version`, milliseconds): the 200 pairs; `1.0_rc1 < 1.0 < 1.0_p1 < 1.0a`, `1.0-r0 < 1.0-r1`, `9f-r0 < 9g-r0`;
  what is taken of a v3 file's dependency reads back from its text (`TestR_APK_005_ADependencyReadsBackAsItWasTaken`).

## Indexes and keys

### R-APK-006 · The two indexes of an architecture directory
Priority: **P2** · Covers: PKG-APK-003

Built (2026-12-17, package APK-3) for the local class: [dirindex.go](../../../internal/formats/apk/dirindex/dirindex.go) renders both
indexes of a directory from its rows, [build.go](../../../internal/formatdata/apk/build.go) publishes them,
[index.go](../../../internal/formats/apk/index.go) serves them. A directory of v3 packages only keeps a signed `APKINDEX.tar.gz` that lists
nothing (Q-APK-32).

Every architecture directory of a local repository that holds a package has two indexes, built from one snapshot of its rows and published
together (Q-APK-3):

| File | Lists | Read by |
|---|---|---|
| `APKINDEX.tar.gz` | the v2 packages of the directory | a `v2` line and a plain line (the default of Alpine 3.22 to 3.25's own lines [V-docker]); apk 2.14 and 3.0 |
| `Packages.adb` | every package of the directory, v2 and v3 | a `v3` line and an `ndx` line; apk 3.0, OpenWrt's apk |

- Both are signed with the repository's key (R-APK-010); both list a package by its identity, so apk checks every package it fetches
  against what the signed index names.
- A directory whose last package is deleted keeps no index: its two files answer `404`.
- The indexes are generated items (R-STOR-012): never scanned, never in the trash can, never counted against a quota, rebuilt on a reindex.
- Reading an index needs `read` without package restriction: its path names no package, and a signed view per caller is not built
  ([authorization.md](../authorization.md#q-authz-457--a-signed-index-of-a-whole-repository-stays-refused-to-a-caller-whose-read-depends-on-the-package)
  Q-AUTHZ-457).

Acceptance criteria:

- Integration (`apklocal`, R-APK-009's case): after an upload of one v2 and one v3 package to `v3.25/main/x86_64/`, the v2 index lists the
  v2 package and `Packages.adb` both, and both verify with the repository's public key in Go's `crypto/rsa`.
- Unit (`internal/formats/apk/dirindex`, about 0.7 s with three keys of 2048 bits): the same split of the packages, the description and the
  `pkgname-spec`; a directory of v3 packages only has an empty, signed v2 index.

### R-APK-007 · The v2 index `APKINDEX.tar.gz`
Priority: **P2** · Covers: PKG-APK-003

Built (2026-12-17, package APK-1): [apkindex.go](../../../internal/formats/apk/apkindex/apkindex.go) writes the index member, the entries and the
signature members, and reads an index for the remote in three steps: `Open`, `Verify`, `Decode` (R-APK-015, R-APK-016); an
upstream's entry that does not read is left out, alone (Q-APK-8170). Built (2026-12-17, package APK-3): the generation from the rows ([dirindex.go](../../../internal/formats/apk/dirindex/dirindex.go)) and the
route; the description is always `<project>/<repository> <path>`, never the repository's own description (Q-APK-31).

- **The index member** is a gzip of a tar of `DESCRIPTION` (`<project>/<repository> <path>`, cut to 160 bytes, Q-APK-31) and
  `APKINDEX`, with modification times 0 and owner `root`.
- **An entry** per v2 package, sorted by name and then by apk's version order, the fields in apk 3.0.12's order, each line only when the
  package has a value, `S:` and `I:` always (Q-APK-21): `C:Q1<base64 identity>`, `P:` name, `V:` version, `A:` **the directory's
  architecture** (also for a `noarch` package, as Alpine writes it, so apk 2.14 and 3.0 fetch it from the directory, R-APK-002), `S:` file
  size, `I:` installed size, `T:`
  description, `U:` URL, `L:` license, `o:` origin, `m:` maintainer, `t:` build time, `c:` commit, `k:` provider priority, `D:` dependencies,
  `p:` provides, `i:` install-if, each list space-separated; an empty line ends each entry. A list goes on at a further line of its letter
  where a line would pass 32 KiB, as Alpine's own indexes write a long one (Q-APK-24); no other line is longer than 127 KiB
  (Q-APK-4660).
- **The signature member** ahead of it: a gzip member of one tar entry `.SIGN.RSA256.<keyfile>` (R-APK-011) holding the RSA PKCS#1 v1.5
  signature over SHA-256 of the index member's bytes, the tar cut after the entry's data as `abuild-sign` cuts it; during a key rotation
  one such member per signing key, the active key's first (R-APK-012).
- **Read** (an upstream's index, and Quader's own for a merge) with the rules of the shared tar reader, stated in Q-APK-4662: an entry with
  two extension headers of a kind, a sparse one, one that is no regular file of the type `0`, or anything but zeros after the end of a
  member's tar refuses the index. An empty line ends an entry, so one that does not read costs only itself (Q-APK-8170).

Acceptance criteria:

- Unit (`internal/formats/apk/apkindex`, milliseconds): an index of two packages equals, entry for entry, what `apk index --rewrite-arch`
  of apk-tools 2.14.13 writes for the same packages (a golden made once in the official image and committed with the command); the
  signature verifies; a `noarch` package is written with the directory's architecture; a long list on several lines
  (`TestR_APK_007_NoLineIsLongerThanApkReads`); the rules of a member's tar (`TestR_APK_007_EveryMemberIsHeldToTheTarRules`); one entry that
  does not read between two that do (`TestR_APK_007_AnUnreadableEntryCostsOnlyItself`).
- e2e (`apk`, R-APK-026 cases 1 and 3): apk 3.0.12 and 2.14.13 accept the index and install from it.

### R-APK-008 · The v3 index `Packages.adb`
Priority: **P2** · Covers: PKG-APK-003

Built (2026-12-17, package APK-1 writes it, APK-3 builds it): [adb/write.go](../../../internal/formats/apk/adb/write.go) (`WriteIndex`),
[adb/decode.go](../../../internal/formats/apk/adb/decode.go) (`OpenIndex`, `Verify` and `Decode` for the remote), [adb/sign.go](../../../internal/formats/apk/adb/sign.go) (the key id, the
signature block v0 over SHA-512, RSA PKCS#1 v1.5 and ECDSA P-256, Q-APK-23). `installed-size` and `file-size` are written always, as
`S:` and `I:` are (Q-APK-21).

- **An ADB file** of the schema `indx`, compressed (`ADBd`), with `description` as R-APK-007's, `packages` sorted by name and version, and
  `pkgname-spec` `<arch>/${name}-${version}.apk`, where `<arch>` is the directory's architecture, as Alpine writes it (Q-APK-3): a `v3`
  line resolves it against `<repo>/<path>`, which is the directory.
- **A package's entry** is its package info as R-APK-004 reads it; a v2 package's `hashes` are its 20-byte identity, a v3 package's the 32
  bytes of its ADB block's SHA-256, as Alpine's index lists them [V-live]. A package keeps its own `arch` (`noarch` stays `noarch`).
- **The signature block** (v0): SHA-512, the key id of the repository's key (R-APK-010), the RSA PKCS#1 v1.5 signature over SHA-512 of the
  schema, the block header and the SHA-512 of the ADB block; during a key rotation one block per signing key, the active key's first.
- The writer serialises values as `apk-v3(5)` describes them, deduplicating nothing: an index apk reads need not be byte-equal to `apk
  mkndx`'s.

Acceptance criteria:

- Unit (`internal/formats/apk/adb`, milliseconds): a written index read back by Quader's reader gives the same entries; an index of two
  packages written by `apk mkndx --pkgname-spec` of apk-tools 3.0.12 with a test key (about 1 KiB, committed with the command that made it)
  reads, and its signature verifies with Go's `crypto/rsa` over the message Quader computes; one entry that does not read between two that
  do (`TestR_APK_008_AnUnreadableEntryCostsOnlyItself`).
- e2e (`apk`, R-APK-026 cases 2 and 5): apk 3.0.12 through a `v3` line and OpenWrt's apk through a `v3` line accept it and install from it.

### R-APK-009 · Index generation: the job, its delay, the recalculation
Priority: **P2** · Covers: PKG-APK-004

Built (2026-12-17, package APK-3) for the local class, on the shared frame of the index builds
([internal/formatdata/indexjob](../../../internal/formatdata/indexjob/frame.go), [repositories-and-proxy.md](../repositories-and-proxy.md)
R-REPO-081): the job `apk-index` ([build.go](../../../internal/formatdata/apk/build.go), [index.go](../../../internal/formatdata/apk/index.go)),
the table `apk_index_dirs` (migration 00300, Q-APK-30), the hooks that mark a directory ([hooks.go](../../../internal/formats/apk/hooks.go)),
`apk.index_delay` and `apk.index_wait_max` ([configuration.md](../../developer/configuration.md)), the index state (R-API-090) whose unit is a
directory, and the restore's fix-up `apk-index`. The withheld indexes after a restore (2026-12-22, package INDEX-WAIT):
[servecheck.go](../../../internal/formats/apk/servecheck.go), unit `TestR_APK_009_AWithheldDirectoryServesNoIndex`, integration
`TestR_APK_009_AfterARestoreNoIndexNamesAFileThatIsNotServed` (`apkvirtual`). A directory's size (2026-12-25, package SRF-APKROOTSUM-1):
[dirindex/bounds.go](../../../internal/formats/apk/dirindex/bounds.go), [formatdata/apk/bounds.go](../../../internal/formatdata/apk/bounds.go),
migration 00363.

The indexes are built by the platform's index job of signed operating-system repositories, which the RPM plan specifies after Debian's
`deb-index` ([debian.md](debian.md) R-DEB-010): coalesced per repository, enqueued in the transaction of every upload, delete and key
change, built from one snapshot of rows, published through the publication port (R-STOR-012) in one transaction, so a reader sees a
directory's previous pair of indexes or its new pair, never one of each. What apk adds to it:

- **The unit of a build** is an architecture directory: a change marks its directory, a key change every directory of the repository.
- **No clock rule.** apk's indexes carry no date and their signatures no time, so a build needs none of Debian's `Date` rules; each
  published file carries the build's time as its `modified_at`: the database's time to the second, and at least a second after the
  directory's previous pair, so that it never goes backwards for a path (R-STOR-012) and apk's `If-Modified-Since` sees every new pair
  [V-doc] (Q-APK-33).
- **A directory without a live package** loses both indexes and its row in the build after its last package left (R-APK-006).
- **A build never reads a package file**: everything it lists comes from the data port's rows. It reads, renders and publishes one directory
  after the other, so it holds the packages of one (Q-APK-1593).
- **The keys are opened for each directory after it was read**, as a local build of the other formats does: a key withdrawn meanwhile signs
  nothing ([Q-DEB-63060](debian.md#q-deb-63060--a-merge-opens-its-signing-keys-after-the-last-member)).
- **A directory has a size** (Q-APK-1590): its live packages take no more than Quader's own readers take of one directory's index. An upload
  or a restore that would pass a bound is `409` `apk_directory_full` with the members `directory`, `list` (`v2`, `v3` or `decoded`) and `limit`,
  and changes nothing. Each package's row keeps what its entries take, the directory's row the sums, written in the pre-commit step that
  raises `change_seq` (Q-APK-1591). A restore's replay counts and refuses nothing.

  | Bound of one directory | Value |
  |---|---|
  | The entries of `APKINDEX.tar.gz` as text; those of `Packages.adb` in its ADB block | 64 MiB each, less 64 KiB for what an index holds beside them |
  | What reading either builds (R-APK-015) | 256 MiB, less 64 KiB |
- **After a restore** every directory is built again in full, by `quader backup restore` and `quader admin post-restore` alike: apk 2 asks with
  the time of its last download and so keeps a newer index than the restored one ([Q-ARCH-1543](../architecture.md#q-arch-1543--post-restore-runs-every-fix-up-that-does-not-repair-the-export-the-full-index-builds-included)). Both indexes of a directory the replay took a package out of, or whose build was outstanding in the backup (Q-ARCH-1535), answer `503` until its build published
  ([Q-ARCH-1534](../architecture.md#q-arch-1534--one-table-of-withheld-indexes-serves-every-format-that-builds-an-index), Q-APK-79), and so does
  their merge in a virtual repository (Q-APK-80). Package files, `-/keys/` and every other directory are served. Without a usable signing key
  the directory stays refused, with `Retry-After: 60` and a sentence that says so; the index state reads `failed`, `no_signing_key`.
- **Delay bound**: from the answer of an upload to the commit of the generation that lists it, the platform's bound (Debian's, p99 at most
  the delay setting + 5 s while Valkey is available).
- **Recalculation** (PKG-APK-004): the platform's reindex (R-REPO-016) enqueues a full build of every directory without delay; its answer is
  `202` and the state is the platform's index state.

Acceptance criteria:

- Integration (`apklocal`, `TestR_APK_006_R_APK_009_R_APK_011_R_APK_012_TheIndexesFollowTheRowsAndTheKeys`): an upload is listed by both
  indexes within the bound; a delete removes it; a reindex rebuilds a directory whose generated items were removed; two uploads in one second
  yield one build.
- Integration (`apklocal`, `TestR_APK_009_AFullDirectoryRefuses`): the sums are those of the live rows after an upload, a trash, a restore and a
  deletion for good; an upload, one beside the write that filled the directory, and a restore past the bound are refused and leave nothing;
  the replay brings the file back. `postgres`: the migration's step; `backup`: a restored directory keeps its sums.
- Unit (`apkindex`, `adb`, `dirindex`, milliseconds): an entry's counted size is what the writer writes and the decoder spends; a directory at
  its bounds, lowered, is read, one byte past them refused.
- Unit (`internal/formats/apk`, milliseconds): an upload, a move to the trash and a restore each mark the file's directory and no other.
- Unit (`internal/formatdata/apk`, `TestR_APK_009_AKeyWithdrawnDuringABuildSignsNothing`): a key withdrawn between two directories signs the
  first alone.
- Integration (`apkvirtual`): after a restore whose replay deletes, brings back and moves packages and withholds the key, no index lists a
  package that answers `404`, before and after the builds, in the local and the virtual repository.

### R-APK-010 · The repository's signing key
Priority: **P2** · Covers: PKG-APK-006, PKG-APK-008

Built (2026-12-17, package APK-3): the key kind `rsa` of the platform's custody ([rsa.go](../../../internal/repokeys/rsa.go),
[repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-080, Q-REPO-658), declared by the format with co-signing
([format.go](../../../internal/formats/apk/format.go)). A virtual repository's key signs its merged indexes (R-APK-018, package APK-5).

Every local and virtual repository has its own key, generated when the repository is created; there is no installation-wide key store to
pick from (Q-APK-4). The key's custody (where the private key lives, sealed with the stored-secret key ring, R-ARCH-021; the states next,
active, retired; the API; the audit events; backup and restore) is the platform package's, which generalises Debian's
([debian.md](debian.md) R-DEB-015) and Terraform's per-repository keys. What apk asks of it:

| Topic | apk's need |
|---|---|
| Key type | RSA, 4096 bits, generated; PKCS#1 v1.5 signatures. Not OpenPGP: apk reads raw keys [V-doc] |
| Import | a PEM private key in PKCS#1 (`BEGIN RSA PRIVATE KEY`, what `abuild-keygen` and `openssl genrsa -traditional` write) or PKCS#8 (`BEGIN PRIVATE KEY`, or `BEGIN ENCRYPTED PRIVATE KEY` under PBES2 with PBKDF2 of at most 1,000,000 iterations and AES-CBC, its passphrase used once and not kept); RSA of 2048 to 8192 bits; anything else answers the custody's 422 `signing_key_unsupported` (Q-APK-34) |
| Key id | the first 16 bytes of SHA-512 over the PKCS#1 `RSAPublicKey` DER: the v3 signature block's key id (R-APK-008) |
| Signatures | `.SIGN.RSA256.<keyfile>` over SHA-256 (R-APK-007); the v3 signature block over SHA-512 (R-APK-008) |
| The file name | `<keyfile>` of R-APK-011 |
| Rotation | both indexes co-signed by the active and the next key (R-APK-012) |

- **Not offered** (PKG-APK-008): a key kept in an external secret manager (the stored-secret key ring is Quader's one custody of private
  keys, R-ARCH-021), a key shared by several repositories, and an unsigned repository (PKG-APK-010).

Acceptance criteria:

- Unit (`internal/repokeys`, about 1 s with the generation of a 4096-bit key): a generated key signs what its served public key verifies;
  an imported PKCS#1 key, a PKCS#8 key and an encrypted PKCS#8 key of 2,048 bits are taken; a DSA key, an EC key, a 1,024-bit RSA key, a
  wrong passphrase and a PBKDF2 count above the bound are refused; the key id equals the one `apk adbdump` printed for the same key's
  signature (`adb/testdata/keyids.txt`).

### R-APK-011 · The public key file
Priority: **P2** · Covers: PKG-APK-009

Built (2026-12-17, packages APK-3, APK-4 and APK-5; the remote's code 2026-12-19, package SPEC-FOLLOW):
[handlers_keys.go](../../../internal/formats/apk/handlers_keys.go), the name by `RSAKeyName` ([rsa.go](../../../internal/repokeys/rsa.go)).

- **The name** is `<repository key>-<the first 8 hex digits of the key id>.rsa.pub` (`alpine-local-1a2b3c4d.rsa.pub`), at most 81
  characters, so the signature entry `.SIGN.RSA256.<keyfile>` stays within a tar name of 100 bytes (Q-APK-5). apk finds a v2 index's key
  by this name in `/etc/apk/keys/` [V-doc]; the name also tells a reader of that directory which repository the file trusts.
- `GET <repo>/-/keys/` answers the names of the repository's signing keys, the active one first and the next one during a rotation, one per
  line; `GET <repo>/-/keys/<keyfile>` answers the public key as PEM `SubjectPublicKeyInfo` (`application/x-pem-file`) with its SHA-256 as
  `ETag`, and `304` to a client that holds it. Like every answer Quader computes it carries no `Content-Disposition` (R-ARCH-007): the setup's
  key command names the file it writes (Q-APK-35).
- A remote repository serves no keys (`404` `apk_no_keys`): its client trusts the upstream's keys, which Alpine's and OpenWrt's images
  already hold [V-docker] (R-APK-021).
- Permission: `read` without package restriction; anonymous where the repository allows anonymous reads. An endpoint with exposure rules
  serves the keys of a repository it exposes, which verify its cut indexes (R-APK-025).

Acceptance criteria:

- Integration (`apklocal`, in R-APK-009's case): the listed file's key verifies both indexes; a caller without `read` gets the platform's
  `401` or `404`.
- Unit (`internal/formats/apk`, milliseconds, and the kit's content headers): the list names the files in their order, a key file is its
  PEM with its ETag and `304` for a client that holds it; a remote's list and key file answer `404` `apk_no_keys`, a local's unnamed key
  the platform's `not_found`.

### R-APK-012 · Key rotation: co-signed indexes
Priority: **P2** · Covers: PKG-APK-006

Built (2026-12-17, package APK-3): the format declares the rotation `co-sign`; every build signs with the custody's signers in their order
([build.go](../../../internal/formatdata/apk/build.go)), and a change of the keys raises every directory and builds at once (`KeysChanged`).

apk has no channel through which a repository could hand clients a new key, so a new key reaches a client only when its file is copied
into `/etc/apk/keys/` (as for Debian, [debian.md](debian.md) R-DEB-017). The platform's rotation (create the next key, distribute, promote)
applies, with apk's means:

- While a next key exists, every index carries two signatures: two `.SIGN.RSA256.*` members and two signature blocks, the active key's
  first. apk takes the first signature whose key it trusts [V-doc], so a client with the old file, one with the new file and one with both
  accept every index.
- `-/keys/` lists both files; the setup's key command fetches every listed file (R-APK-021).
- After the promotion the old key stops signing; a client that never installed the new file fails `apk update` (apk 3.0) or ignores the
  repository with a warning (apk 2.14, H-4024). apk tells a server nothing of the keys it holds, so Quader cannot tell which clients
  installed the new file.

Acceptance criteria:

- Unit (`internal/formats/apk/dirindex`, in R-APK-006's time): an index co-signed by keys A and B verifies with A alone and with B alone, in
  the v2 and the v3 form, and not with a third key.
- Integration (`apklocal`, in R-APK-009's case): after a next key is generated, `-/keys/` lists both files and both indexes verify with each.

## The local class

### R-APK-013 · Publishing a package
Priority: **P2** · Covers: PKG-APK-012

Built (2026-12-17, packages APK-2, APK-3 and APK-5, the deploy through a virtual):
[upload.go](../../../internal/formats/apk/upload.go) (the read, the checks, the answer, `RawDeploy` for `/files/`),
[hooks.go](../../../internal/formats/apk/hooks.go) (the row and the version under the package's lock, the mark of the directory). The same version in several
directories is one version of the package with one file per directory (Q-APK-26).

`PUT <repo>/<path>/<arch>/<name>-<version>.apk` with the file as the body (`curl -T`), with the platform's `deploy` on the path:

- The file is read as R-APK-003 or R-APK-004 while it streams into the store; the format is told by its first bytes (gzip or `ADB`).
- **The file name** must be `<name>-<version>.apk` of the package (`apk_name_mismatch`, 422).
- **The architecture**: the package's `arch` equals `<arch>`, or is `noarch` (`apk_arch_mismatch`, 422). A `noarch` package is published to
  each architecture directory a client reads it from, as Alpine's builders place it.
- **A version once** (Q-APK-10): a second upload of the same name and version to the same directory answers `200` without a change when
  the file's SHA-256 is the stored one, else `409` `apk_package_exists`. Another directory is another package file.
- **An entry has a size**: a package whose entry in either index would take more than 1 MiB is `413` `payload_too_large`, the index named; so
  is a v2 package of which one field or one dependency would be a line of more than 127 KiB, the field named (Q-APK-4660). A remote's fetch
  is not refused for either, as its indexes are its upstream's: it marks the package and keeps none of its texts (R-APK-015).
- **A full directory** takes no further package: `409` `apk_directory_full` (R-APK-009).
- The answer is `201` with the package's metadata, its `directory` and the directory's `changeSeq`; the indexes list it within R-APK-009's
  bound, which `GET …/index?waitFor=<directory>:<changeSeq>` waits for (R-API-090).
- Through a virtual repository the upload goes to its deploy target (R-REPO-021), and a name's first version is checked against its remote
  members (R-APK-019).

Acceptance criteria:

- Integration (`apklocal`, `TestR_APK_013_R_APK_014_R_APK_022_AnUploadDeleteRestoreAndTheVersionPage`, about 8 s of which the stack's start is 7, packages of about
  575 bytes built in the test and Alpine's committed `libjpeg-9f-r0.apk`): the answers above; the metadata row and the properties; a package
  whose `datahash` does not match is refused and nothing is stored.
- Unit (`internal/formats/apk`, milliseconds): the refusals, an entry above 1 MiB and a line apk does not read among them, the same bytes again, another
  directory, a v3 package, the deploy through `/files/`.

### R-APK-014 · Deleting a package
Priority: **P2** · Covers: PKG-APK-012

Built (2026-12-17, packages APK-2 and APK-3): [hooks.go](../../../internal/formats/apk/hooks.go) (`OnItemsRemoved` trashes or drops the
row and the version without a live file, `OnItemsRestored` brings the row back; both mark the directories, whose indexes drop and list
the package again, R-APK-009).

- A package file is deleted by the platform's delete of an item or a version (R-STOR-022): it goes to the trash can, its row leaves the
  indexes in the next build, and a restore lists it again, unless its directory is full (R-APK-009): that file stays in the trash can, and the
  answer names it with `apk_directory_full`. A version's delete takes its file from every directory.
- A deleted package's name and version may be published again with any bytes: apk checks each package against the index that lists it,
  and a client that cached the old index fails on the new bytes until its next `apk update` (Q-APK-10).

Acceptance criteria:

- Integration (`apklocal`, in R-APK-013's case): delete, the row and the version trashed, restore, both live again, purge, the name and
  version published with other bytes; the indexes without the package are R-APK-009's case.

## The remote class

### R-APK-015 · A remote passes Alpine's and OpenWrt's trees through
Priority: **P2** · Covers: PKG-APK-011

Built (2026-12-17, packages APK-4 and APK-9): [remote.go](../../../internal/formats/apk/remote.go) (the request,
`PrepareFill`, `OnFill`, the package's lookup), [remote_fill.go](../../../internal/formats/apk/remote_fill.go) (the identity check and the
commit), [handlers_remote.go](../../../internal/formats/apk/handlers_remote.go) (the indexes and packages served), the rows of
[00303_apk_remote.sql](../../../internal/meta/postgres/migrations/00303_apk_remote.sql) through
[remote.go](../../../internal/formatdata/apk/remote.go) of the data port.

```mermaid
flowchart LR
  c[apk] -->|GET index| r[remote]
  r -->|fetch, period 600 s| up[(upstream)]
  up --> v{"a key of apk.upstreamKeys<br/>verifies it"}
  v -->|no| e502[502, nothing stored]
  v -->|yes| d{"an entry reads,<br/>within 256 MiB"}
  d -->|no| e502
  d -->|yes| s{"its pkgname-spec stays<br/>below the directory"}
  s -->|no| e502
  s -->|yes| ix[stored bytes + rows<br/>apk_remote_indexes, apk_remote_entries]
  c -->|GET package| r
  r -->|no row names it| ix
  r -->|fetch| up
  up --> id{"identity equals<br/>a row of its directory"}
  id -->|no| m502[502 apk_identity_mismatch]
  id -->|yes| st[stored, apk_packages row]
```

- `remote.url` is the root of a tree: `https://cdn.alpinelinux.org/`, `https://downloads.openwrt.org/` (R-APK-017). Every path below it is
  requested at the same path upstream.
- **Indexes** (`APKINDEX.tar.gz`, `Packages.adb`, OpenWrt's `packages.adb`) are metadata documents with the remote's period, **passed
  through byte for byte**: Quader never re-signs a remote's file, and its client trusts the upstream's keys. Before one is stored
  (`PrepareFill`), it is read in steps, each only after the one before (Q-APK-81):

  | Step | What is read | Bounds | Refusal |
  |---|---|---|---|
  | Open | the file's frame: the signatures and the digest they cover; of a v2 index the names in its tar and the rules of Q-APK-4662 | `MaxDocumentBytes` (64 MiB), 64 MiB uncompressed, 64 KiB for a signature; no compression ratio (Q-APK-16630) | `502 upstream_error` with the reader's reason (Q-APK-42) |
  | Verify | a signature with `apk.upstreamKeys` (R-APK-016) | R-APK-016's keys | `502 apk_upstream_signature_invalid` |
  | Decode | the entries (R-APK-007, R-APK-008); one that does not read is left out | 256 MiB of what they decode to, 64 bytes for an identity and a commit of a v3 index (Q-APK-82) | `502 upstream_error` with the reader's reason where no entry reads; past the 256 MiB it names Quader's bound `apk_decoded_bytes` (R-CUR-034) |
  | Place | the `pkgname-spec` of a v3 index | none, or a relative pattern below the directory (Q-APK-84) | `502 upstream_error` naming the value: apk would fetch the packages past Quader; a refusal of Quader's own (R-CUR-034) |

  **An entry that does not read costs only its package** (Q-APK-8170): it gets no row, its package answers `404` unless the remote stored it
  before, and the fill writes the number of such entries and the first reason to the log. The index is passed through with it, as the upstream signed it.

  After a refusal the stored copy, if any, keeps being served until it expires. What the reading holds is charged to the replica's memory
  guard while it is held (Q-APK-83), and so is what a fetched v3 package decodes to (Q-APK-45340).

  An index the upstream refuses with `403` without `Retry-After` is the remote's `404`, and absent from a virtual repository's merge, only
  while the remote reads another index of the same directory, stored and within its period or fetched for this request; else
  `502 upstream_auth_failed` (Q-APK-61900).
- **OpenWrt's detached `packages.adb.asc`** is passed through as a document beside its index; Quader does not check it (apk does not read
  it [V-docker]).
- **Packages** are content: stored only when the identity of the bytes equals the one the stored index of the directory names for that
  file name (`FillInspector`; `502` `apk_identity_mismatch` otherwise, nothing stored; `503` where the keys or the index changed during the
  fetch, so that no index names it any more); a package no stored index names makes the remote
  read the directory's `APKINDEX.tar.gz`, then its `Packages.adb`, then OpenWrt's `packages.adb` (Q-APK-52), and is refused with `404`
  when none lists it (Q-APK-38). An index the upstream refuses with `403` without `Retry-After` is passed over as one it does not have
  ([Q-APK-61900](#q-apk-61900--a-refused-index-of-a-directory-is-passed-over-and-is-missing-only-with-a-proof)); the refusal is the answer
  only if the remote reads none of the three. A client that asks for a package before its index therefore triggers the index's fill. The package's
  architecture is not held to its directory, whose name the upstream chooses (OpenWrt's `base`, Q-APK-51); a `noarch` package of such a
  feed is recorded as `noarch`, one of Alpine's under its directory's architecture (Q-APK-37452). A fetched package gets a row
  in `apk_packages` and its version, as an upload does, without a claim and without a mark of its directory, whose indexes are the
  upstream's (Q-APK-36). A v2 package's identity is a SHA-1, as apk's own check is (H-4025).
- **A package an upload would refuse for its entry** (R-APK-013: its size, or a line apk does not read) is stored and served as its
  upstream sent it. The file has the property `apk.unread` with the code of the upload's refusal, and its row keeps what names the file:
  the directory, the name, the version, the architecture, the format, the identity, `datahash`, the sizes and the signatures. Every text
  and list is empty but the origin, which is kept when it is a package's name (R-APK-005), as the advisories match by it
  ([Q-APK-16631](#q-apk-16631--a-fetched-package-an-upload-would-refuse-for-its-entry-is-served-and-marked-and-its-texts-are-not-kept)).
  A later release reads the stored package again and records all of it when it takes it
  ([Q-STOR-8750](../storage.md#q-stor-8750--a-marked-file-is-read-again-once-per-release-and-after-its-limits-changed)); it was held to
  its index when it was fetched and is not held to today's, which may list a newer version alone.
- **No checksum policy but the default** (Q-APK-78): an index names a package's identity, never a digest of its file, so the gate announces
  none, and the identity is compared whatever `integrity.checksumPolicy` says. `ignore` and `pass-through` would change nothing, and
  `require` would refuse every package before its fetch: all three answer 422 with the reason `not_for_kind` (`ChecksumAlwaysVerified`,
  `ChecksumRequireUnsupported`).
- What the remote parses of an index is kept as rows (name, version, identity per directory) for the check, the screens and the advisories;
  the cache cleanup takes them with the index's last stored copy (R-STOR-045), and a purge of the remote's caches with the rest
  (`upstream_repository_purge`, the backup's purger `apk-remote`).
- A remote serves no key files: `-/keys/` answers `404`, as its client trusts the upstream's keys (Q-APK-7).

Acceptance criteria:

- Integration (`apkremote`, about 6 s, the stub `test/apkstub` serving a tree of two directories, three packages of a few hundred bytes and
  indexes signed with a test key, every request counted): an index fetched once in the period; a package checked and stored; a package
  whose bytes differ from the index's identity refused with nothing stored; an index signed by another key refused; OpenWrt's layout of
  `packages/<arch>/<feed>/packages.adb` passed through. Built:
  `TestR_APK_015_R_APK_016_ARemoteStoresWhatItsKeysAndIndexesVouchFor` with its OpenWrt case
  ([openwrt_test.go](../../../test/integration/apkremote/openwrt_test.go): a feed signed with an ECDSA P-256 key, OpenWrt's v3 package and
  a version with `~` asked before their index, the `.asc` byte for byte, about 1 s); the adapter's refusals in
  `TestR_APK_015_AFetchedPackageIsTheOneItsIndexLists` and `TestR_APK_016_AnIndexIsStoredOnlyIfAnUpstreamKeyVerifiesIt`, the policy's facts in
  `TestR_APK_015_NoChecksumPolicyButTheDefaultApplies`, the bounds and the charge in `TestR_APK_015_ADecodeIsBoundedInWhatItBuilds`,
  `TestR_APK_015_AnIndexIsReadWithoutItsTextInMemory` and `TestR_APK_015_AnIndexIsChargedWhileItsEntriesAreUsed` (unit), the
  sizes and no ratio in `TestR_APK_015_AnIndexIsHeldToItsSizesAlone` (`apkindex`, `adb`), the
  `pkgname-spec` in `TestR_APK_015_AnIndexThatSendsApkElsewhereIsRefused` and `TestR_APK_015_APkgnameSpecStaysBelowItsDirectory` (unit), OpenWrt's feed
  in `TestR_APK_015_AnOpenWrtFeedPassesThroughARemote` (unit), a refused index in
  `TestR_APK_015_AFileIsReadFromTheIndexTheUpstreamServes` and `TestR_APK_015_ARefusedIndexIsMissingOnlyWhileAnotherIsCurrent` (unit), the mark, the row and the advisories' key of a package an upload would refuse
  for its entry in `TestR_APK_015_APackageAnUploadWouldRefuseForItsEntryIsMarked` (unit), an entry that does not read, from the fill to a virtual's merge, in
  `TestR_APK_015_R_APK_018_AnUnreadableEntryCostsOnlyItself` (unit), the delivery rules, the pass-through and the rows in the kit's checks 4,
  23, 24, 28, 32 and 34.

### R-APK-016 · Remote: the upstream keys
Priority: **P2** · Covers: PKG-APK-011

Built (2026-12-17, package APK-4): [settings.schema.json](../../../internal/formats/apk/settings.schema.json),
[keys.go](../../../internal/formats/apk/adb/keys.go) (`ParsePublicKeys`), [validate_apk.go](../../../internal/repository/validate_apk.go)
(the checks on save and `apk.upstreamKeyList`), `verifiedIndex` of [remote.go](../../../internal/formats/apk/remote.go) and `currentKeys`
of [handlers_remote.go](../../../internal/formats/apk/handlers_remote.go).

- **`apk.upstreamKeys`** holds the upstream's public keys, PEM (`SubjectPublicKeyInfo` or PKCS#1 `RSA PUBLIC KEY`), 1 to 32 keys and at most
  256 KiB, **required** for a remote (Q-APK-8): RSA of 2048 to 8192 bits, or ECDSA P-256 (Q-APK-23; P-384 is refused, Q-APK-39); a block
  that does not parse, holds a private key, holds a key twice or text around the blocks answers 422 `invalid_value` at `/apk/upstreamKeys`
  with the reason, a shorter RSA key `weak_key`
  ([Q-SIG-3440](../signatures.md#q-sig-3440--a-weak-key-is-called-weak-in-every-trust-anchor-and-a-weak-signatures-words-name-no-algorithm)).
  The presets carry them (R-APK-017), so a remote created from a preset's URL asks for nothing.
- **An index is stored only when a signature verifies** with a key of the set, and no entry of it is read before (Q-APK-81): a v2 index's `.SIGN.RSA*.<name>` member by trying each RSA
  key of the set (the name is a hint, a pasted key has none); a v3 index's signature block by its key id. `RSA` (SHA-1) signatures are
  accepted, as Alpine signs with them [V-live]; `DSA` is not (H-4027).
- **A change of the keys** verifies every stored index again when it is next served (Q-APK-37): the record of a stored index names the
  SHA-256 of its bytes and of the keys that verified it; an index served under other keys is verified with the keys now in
  force, its entries not read again, and its record takes them. One they do not verify is fetched again before the answer, once per change
  and not at the end of its period ([Q-APK-22661](#q-apk-22661--a-stored-index-the-new-keys-do-not-verify-is-fetched-again-before-the-answer)); the answer is `502 apk_upstream_signature_invalid` when
  they do not verify what the upstream serves either. A virtual repository does the same for a member its caller may fill.

  A package that is not stored yet is held to them too: an entry vouches for it only if the keys in force verified its index. Until then the
  index is verified again, or fetched again, before the package is; if the keys verify none of the directory's indexes, the answer is
  `502 apk_upstream_signature_invalid` ([Q-APK-71250](#q-apk-71250--a-package-is-fetched-only-by-an-index-the-keys-in-force-verify)).

  ```mermaid
  flowchart LR
    r[request] --> k{"the keys in force<br/>verify the stored index"}
    k -->|yes| ok[served]
    k -->|no| a{"the upstream was asked<br/>since the change"}
    a -->|yes| e[502]
    a -->|no| f[fetch] --> n{"the keys verify<br/>the fetched index"}
    n -->|yes| ok
    n -->|no| e
  ```
- **A key taken out stays out after a restore**: the removal is journaled by the key id and repeated by the replay; a remote left without
  a key is disabled ([Q-REPO-61180](../repositories-and-proxy.md#q-repo-61180--the-upstream-keys-of-every-format-are-one-part-and-a-remote-left-with-weaker-keys-is-disabled)).
- The repository document lists the keys read-only, each with its key id, its algorithm and its size; the key id is a detail
  (R-UI-283).

Acceptance criteria:

- Unit (`internal/formats/apk`, milliseconds): the checks on save, one valid and one invalid sample each.
- Integration (`apkremote`, in R-APK-015's case): a key change verifies the stored indexes again without a fetch where the new keys verify
  them, and an index of a new key is served at the first request after the change, with one fetch.

Built: `TestR_APK_016_TheUpstreamKeysAreCheckedOnSave` (`adb`), `TestR_APK_016_ARemotesKeysAreRequiredCheckedAndListed` (`repository`),
`TestR_APK_016_AnIndexIsVerifiedBeforeAnEntryOfItIsRead`, `TestR_APK_016_AKeyChangeReverifiesTheStoredIndex` and
`TestR_APK_016_AStoredIndexTheNewKeysDoNotVerifyIsFetchedAgain`, also through a virtual repository (unit), for the packages
`TestR_APK_016_AfterAKeyChangeAPackageIsFetchedOnlyByAnIndexTheNewKeysVerify` and
`TestR_APK_016_APackageFetchedWhileTheKeysChangeIsTriedAgain` (unit), and the subtest of the change in `apkremote`.

### R-APK-017 · Remote: presets, the connection test, the probe, the mirror
Priority: **P2** · Covers: PKG-APK-011

Built (2026-12-17, packages APK-4 and APK-9): [presets.go](../../../internal/formats/apk/presets.go) and the
leaves [alpinekeys](../../../internal/formats/apk/alpinekeys/alpinekeys.go) and [openwrtkeys](../../../internal/formats/apk/openwrtkeys/openwrtkeys.go), [remote_probe.go](../../../internal/formats/apk/remote_probe.go)
(the stage Signature), [probe_directories.go](../../../internal/formats/apk/probe_directories.go) (the stage Directories), [catalogue.go](../../../internal/formats/apk/catalogue.go), [mirror.go](../../../internal/formats/apk/mirror.go).

- **Presets** (R-REPO-062, Q-APK-17), each carrying `apk.upstreamKeys`:

  | `id` | Display name | `url` | Keys | Probe |
  |---|---|---|---|---|
  | `alpine` (default) | Alpine Linux | `https://cdn.alpinelinux.org/` | the 18 `*.rsa.pub` of `/usr/share/apk/keys` of `alpine:3.25.1` [V-docker] | the format's |
  | `openwrt` | OpenWrt | `https://downloads.openwrt.org/` | the ECDSA P-256 keys `openwrt-25.12.pem` (key id `026c4bef…`) and `openwrt-snapshots.pem` (`51137f08…`) of `apk/` in OpenWrt's keyring at `f0670054`, the commit 25.12's `openwrt-keyring` pins [V-live] | `releases/25.12.6/packages/x86_64/base/packages.adb` (Q-APK-53) [V-live] |

  A key change of either distribution is a release of Quader, as Debian's archive keys are (Q-REPO-379); the test pins every key id. Until
  that release a remote refuses an index only the new key signs (`502 apk_upstream_signature_invalid`), unless an administrator adds the
  key to `apk.upstreamKeys`. Where each key came from and where it was checked is in [apk.md](../../developer/apk.md#the-preset-keys).
- **The connection test** (R-UI-288) names its stages: the connection, TLS, the answer of the probe path, then **the index's signature**
  (the stage `signature`, [Q-ARCH-1335](../architecture.md#q-arch-1335--a-format-verifies-the-upstream-tests-answer-with-its-settings-in-a-stage-of-its-own)):
  a key of the form's `apk.upstreamKeys` verifies the probe index and its entries read ("Signed by a key of the upstream keys", with the
  file name a v2 index gives the key, the key's algorithm and size and the number of packages Quader reads in the index; its key id opens
  from that row as a detail, R-UI-283), or the stage fails with `apk_upstream_signature_invalid` naming the key
  the index names, or with `apk_index_unreadable` for an answer that is no index and for a verified one of which no entry reads, or with `apk_index_refused` for
  one whose `pkgname-spec` Quader refuses, which its message names (Q-APK-84). A passed stage of an index with entries Quader left out
  (Q-APK-8170) says how many (`leftOut`) and why the first (`firstLeftOut`)
  ([Q-APK-122410](#q-apk-122410--the-connection-test-says-what-quader-refuses-of-an-index-and-what-it-left-out)). The test of an unsaved section takes the form's member as `settings`
  ([Q-API-601](../api-and-ui.md#q-api-601--the-test-of-an-unsaved-upstream-takes-the-formats-settings-member)); a section without keys
  reaches the stage, which says that none verifies the index. The answer, what it inflates to and what its entries decode to are charged to
  the replica's memory guard until the test ends; without room the stage fails with `server_busy`, which says nothing about the upstream (Q-REPO-69060).
  The test reads the index of the first directory in effect that answers. Its stage `directories` names each directory as found, missing or
  refused, the first eight and the number of the rest. Only where the remote names none and the default ones are missing does it ask for
  `x86_64`, `main/x86_64` and `community/x86_64` below the address, and it offers those found for `apk.directories`. Quader itself
  asks for these three nowhere else, unless a person names one or an upload goes into it ([Q-APK-108080](#q-apk-108080--the-connection-test-reads-the-trees-directories-and-offers-likely-ones)). Where no directory answers, the stage
  Format fails with `apk_directory_missing`.
- **The probe** of a remote (R-REPO-065) is a `HEAD` of a package file.
- **The directories of the tree** (`apk.directories`, [Q-APK-108070](#q-apk-108070--the-directories-of-the-tree-and-those-a-mirror-keeps-are-two-settings)):
  an apk tree names no list of its directories, so the remote does: up to 64, else its preset's, else `latest-stable/main/x86_64` and
  `latest-stable/community/x86_64`. The upstream catalogue, the check of a name's first publish (R-APK-019) and the connection test read
  this one list. A holder of `repositories:write-config` sets it, in either mode. `apk.mirror.directories` names those a mirror keeps whole;
  each entry is one of the tree's directories, any other answers 422. A mirror stores a name's files from the directories of its own list,
  and from the tree's only where its own is empty.
- **Mirror** (R-REPO-050 to R-REPO-052): an apk tree lists neither its directories nor its changes, so a mirror lists the packages of
  the indexes of the directories `apk.mirror.directories` names (method `listing`; a pass ends with the refusal of a named directory whose
  every index the upstream refuses, Q-APK-61900), or the exact names of its include patterns (method
  `names`) (Q-APK-41); a mirror of a preset's URL without include patterns and without `maxBytes` answers 422 `mirror_unbounded`
  (Alpine's `v3.25/main/x86_64` alone lists 6,118 packages).
- **The upstream catalogue** (remote-curation.md R-CUR-007): a package is looked up by its exact name and searched by the words of its
  name over the rows of the indexes the remote has stored and those of `apk.directories`, hint `apkIndex` (Q-APK-43). A named directory of which an
  index is stored costs no request; of another it asks for the indexes in their order (Q-APK-38) until one is there. Of these a
  directory whose every index the upstream refuses is skipped where another was read, else the refusal is the answer, as for a name the read ones do not list; where the others
  are stored copies past their period, one request asks whether the upstream still serves one (Q-APK-61900). Its one
  level is a directory: those the remote names, then those it stored an index of, each with whether it is read; a directory lists its packages
  (Q-APK-77). A directory is one to seven names, the last the architecture's: `x86_64` alone where the remote's address ends at a repository
  ([Q-APK-8260](#q-apk-8260--a-directory-a-remote-names-has-one-to-seven-segments-for-the-mirror-the-lookup-and-the-comparison-alike)). The
  directories the remote names are also those a name's first publish beside it is compared with (R-APK-019).
  **Read the index** of a directory (remote-curation.md Q-CUR-297) is a queue row whose name is the directory
  (`latest-stable/main/x86_64`); its run reads the directory's index as `apk update` does (`APKINDEX.tar.gz`, else `Packages.adb`, else
  `packages.adb`), verified and written into rows by the fill, charged to who starts it. A lookup a person asks that no stored index
  answers starts it on the screen (one opened from an address offers it) for the next directory the remote names whose index is not
  stored: `apk.directories` in their order, else the preset's (Q-APK-77), else Alpine's `main` and `community` (Q-CUR-298,
  [Q-CUR-301](../remote-curation.md#q-cur-301--a-lookup-reads-the-remotes-levels-one-after-the-other-until-one-lists-the-name)).

Acceptance criteria:

- Unit (`internal/formats/apk`, milliseconds): every preset key parses and its key id is pinned.
- Integration (`apkremote`): the connection test's stages against the stub, with the right and with a wrong key.

Built: `TestR_APK_017_AlpinesKeysArePinned` (`alpinekeys`), `TestR_APK_017_OpenWrtsKeysArePinned` (`openwrtkeys`),
`TestR_APK_017_TheConnectionTestVerifiesTheProbesIndex`, `TestR_APK_017_TheOpenWrtPresetVerifiesItsProbe` and
`TestR_APK_017_AConnectionTestsIndexIsChargedToTheTest` (unit), the directories of the test in `probe_directories_test.go` (unit) and
`TestR_APK_017_TheConnectionTestReadsTheTreesDirectories` (`apkremote`),
`TestR_APK_017_TheUnsavedTestCarriesTheFormatsMember` (`repository`), `TestR_REPO_024_AFormatsSignatureStageVerifiesTheWholeAnswer`
(`proxy/upstream`), `TestR_APK_017_TheConnectionTestVerifiesTheIndexWithTheKeys` (`apkremote`); the catalogue and the plan in the kit's
checks 22 and 28, a refused directory in `TestR_APK_017_ARefusedDirectoryIsSkippedBesideAReadOne` (unit), beside stale copies
in `TestR_CONDA_016_TheCatalogueAsksOnceForAStaleCopyBesideARefusedFolder` (unit, `formathost`).

## The virtual class

### R-APK-018 · Virtual: merged and re-signed indexes
Priority: **P2** · Covers: PKG-APK-007

Built (2026-12-17, package APK-5): [virtual.go](../../../internal/formats/apk/virtual.go) (the plan, the members' files, the kept merge, the
answer), [merge.go](../../../internal/formats/apk/merge.go) (the winners, the files written or signed again), `Resign` of
[apkindex](../../../internal/formats/apk/apkindex/apkindex.go) and [adb](../../../internal/formats/apk/adb/write.go). OpenWrt's
`packages.adb` through a virtual repository is merged by the same code, as a family of its own (`TestR_APK_018_AnOpenWrtFeedIsMergedAlone`,
APK-9). APK-EP (2026-12-18) made a remote member's stored indexes readable for a caller who
may not fill it: until then the merge asked the member's cache for them as artifacts, which the engine keeps as documents, so such a
caller got nothing of the member (Q-APK-49).

```mermaid
flowchart LR
  c[apk] -->|GET dir/APKINDEX.tar.gz| v[virtual]
  v -->|plan for the caller| m["members in order:<br/>local first"]
  m --> l["local: its generated files"]
  m --> r["remote: its stored files,<br/>held to apk.upstreamKeys"]
  l --> k{"kept merge of these inputs,<br/>claims answering the same?"}
  r --> k
  k -->|yes| out[served]
  k -->|no| mg["merge: name + version once,<br/>first member, both files"]
  mg --> sg["signed with the virtual's key:<br/>one whole file signed again,<br/>else written anew"]
  sg --> out
```

A virtual repository has its own key (R-APK-010) and serves, for a requested index path, the merge of the files its members hold **at the
same path** (Q-APK-9):

- **Members** are those R-REPO-019 plans for the caller, local before remote and each in its position; a member the caller may not read is
  not planned (R-AUTHZ-009). A local member contributes its generated files of the directory, a remote member its stored files: through its
  engine (fresh within its period, fetched when it is over) for a caller who may fill it, otherwise from its cache view, which never
asks the upstream (R-REPO-032), each held to the keys of
  `apk.upstreamKeys` now in force before an entry of it is read (Q-APK-37, Q-APK-81). A member without a file at the path contributes nothing: a
  local builds `Packages.adb` in a directory named after an architecture (R-APK-013), OpenWrt's feed reads `packages.adb` in one named after
  the feed, so the feed lists no local member's package and a team's own packages take a line of their own (R-APK-021). A local member's file
  that does not read is `500`, Quader's failure and no upstream's (Q-APK-1592). A remote member
  whose upstream fails, whose file does not parse or sends apk elsewhere (Q-APK-84) or whose keys no longer verify it is left out: the answer carries
  `Cache-Status: quader; detail=partial` and is not kept (R-REPO-020); when every member is left out, the first failure answers.
- **The merge** decides each name and version once for the directory's two files together: the first member that lists it in either file,
  among the entries it lets in, is the one both files list it from and whose package a client gets (Q-APK-46). A member lets in no entry of
  a name the claims, pin rules and patterns keep away from it (R-APK-019; that very name, [Q-CUR-2660](../remote-curation.md#q-cur-2660--an-exact-name-is-kept-from-a-member-only-where-it-is-protected-itself)), no version a remote member's delivery rules hold back
  (R-CUR-003), and for a caller who may not fill a remote member nothing that member has not stored with the identity the index names
  (Q-APK-49). The merged `Packages.adb` takes the first holder's `pkgname-spec` and drops, and counts in the log, entries of a member whose
  `pkgname-spec` differs; the merged `APKINDEX.tar.gz` drops and counts one with a line past the bound of Q-APK-4660; neither lists an
  entry that does not read (Q-APK-8170). A merged
  `Packages.adb` larger than the 256 MiB its format addresses answers `409 apk_directory_full`, alone (Q-APK-4661). A file no member
  has answers `404`.
- **Signed** with the virtual's key and, during a rotation, its next key (R-APK-012); member keys are ignored (PKG-APK-007). A file one
  member alone holds, every entry of which Quader reads and won and no line of which is past that bound, is that member's file signed again: the index member (v2) or the ADB block (v3) byte for
  byte, with the virtual's signatures. Any other merge is written as R-APK-007 and R-APK-008 write a local's, described
  `<project>/<virtual> <path>` (Q-APK-31). A virtual repository without a primary key answers `503`.
- **When it is made**: on a request, and kept in the replica's rendition cache under a key of everything it was made of: the members in
  their order with their settings' versions and fill rights, the SHA-256 of their files, their delivery rules, what a restricted member
  stored, the virtual's settings and key files, the endpoint and its exposure fingerprint (Q-APK-45, Q-APK-74). A kept merge is served while the claims, pin rules and patterns answer for each
  of its names as they did, and made again otherwise. Its `ETag` is the SHA-256 of its bytes; its `Last-Modified` the second
  the database dated these bytes, one date for every replica, at least a second after the bytes served before them when they differ
  (Q-APK-47, Q-APK-45390); a client that holds it gets `304`.
- **Its memory**: the members' entries (Q-APK-83), the copies a merge makes of them and the files it writes are charged to the replica's
  memory guard before they are made ([Q-APK-45341](#q-apk-45341--the-copies-of-a-merge-are-charged-by-their-sizes-before-they-are-made)).
  Without room the answer is `503 server_busy`, and no merge is kept.
- A virtual repository serves no detached `.adb.asc` (Q-APK-48).

Acceptance criteria:

- Integration (`apkvirtual`, `TestR_APK_018_R_APK_019_AVirtualRepositoryMergesSignsAndServesItsMembers`, about 6 s of which the stack's
  start most; a local and a remote of the stub, two imported RSA keys of 2,048 bits): both indexes of `v3.25/main/x86_64` list the local's
  and the remote's packages, verify with the virtual's key and not with a member's; the same name and version in both members is listed
  once, with the first member's identity; a remote directory the local lacks is served signed again, its index member byte for byte; a
  client holding the merge gets `304`; a second replica gives the same merge the date the table holds, and `304` to a client with that date.
  `postgres`: two replicas that date the same new bytes one after the other end with the first one's date.
- Unit (`internal/formats/apk`, milliseconds): [merge_test.go](../../../internal/formats/apk/merge_test.go): the winner across both files,
  a claim keeping a member's entries out, a file signed again byte for byte, an entry of another `pkgname-spec` and one with a line apk does
  not read left out, a `Packages.adb` past its format's bound;
  `TestR_APK_018_TwoReplicasDateAMergeAlike`: one date on two replicas over one store, a second later for other bytes, a later one for bytes
  that come back;
  `TestR_APK_018_ATooLargeMergedPackagesAdbIsRefusedByName`: the answer, also from the kept merge;
  `TestR_APK_018_AnIndexIsSignedAgainByteForByte` in `apkindex` and `adb`;
  `TestR_APK_018_ACallerWhoMayNotFillARemoteMemberGetsWhatItStored` (0.12 s, two packages of about 600 bytes): for a caller who may not
  fill the remote member, both indexes list only the package the member stored; `TestR_APK_015_R_APK_018_AnIndexIsReadByItsSizesWhoeverWroteIt`.
  The charges: `TestR_APK_018_AMergesCopiesAreCharged`, `TestR_APK_018_AVirtualsAnswerGivesItsChargesBack`,
  `TestR_APK_018_ABufferIsChargedBeforeItGrows` (`apkfile`) and `TestR_APK_018_AnIndexIsWrittenIntoWhatItCharged` (`adb`, `apkindex`).

### R-APK-019 · Virtual: packages, claims and the deploy target
Priority: **P2** · Covers: PKG-APK-007

Built (2026-12-17, package APK-5): `serveVirtualPackage` of [virtual.go](../../../internal/formats/apk/virtual.go), the shadowing check's
`ServesName` of [remote_names.go](../../../internal/formats/apk/remote_names.go).

- **A package** `<path>/<arch>/<file>` is served from the member whose entry the merge of its directory kept (R-APK-018), so its identity
  is the one the client checks, and only when the package's own plan admits that member for the caller; the answer names the member in
  `Quader-Resolved-From`. A HEAD of a remote member's package is its probe (R-REPO-065).
- **A caller whose grants name packages** reads no index. Where the merge of the indexes the caller may read names no member of the package's
  plan, a second merge over that plan's members does (`packageMember`): a member the caller may not read the package in is passed over, and
  the next one that holds it serves it (R-REPO-019 step 4). A remote member's index is then read as it is stored
  ([Q-APK-29940](#q-apk-29940--a-remote-member-fetches-its-index-only-for-a-caller-who-may-read-the-index)).
- **Not found:** a package no member of its plan lists answers `404` with the plan's sentence, the same whether a member the caller may not
  read it in holds it or none does (R-AUTHZ-009 rule 8), and so does a listed version the member has not stored and the caller may not fill.
  For a caller who may not read the index, a remote member lists no package of a directory whose index nobody has read yet.
  Where a remote member of the plan could not be asked and no other member lists the package, the answer is that member's failure
  (R-REPO-019 step 7), not `404`, if the member would let the version in and the caller may fill it or it has stored the file
  ([Q-APK-93770](#q-apk-93770--a-failed-member-answers-for-a-package-it-could-hold-for-the-caller)). Else, where the delivery rules of a
  remote member of the plan hold the version back, the answer is the refusal of the first such member, `403 not_allowed_in_repository`
  (Q-CUR-8), whether or not the upstream lists the version and the member stored it
  ([Q-REPO-2271](../repositories-and-proxy.md#q-repo-2271--a-remote-members-delivery-rules-answer-before-its-cache-is-read)).
- **Claims** (R-REPO-023): a local member's package name keeps every remote member's packages of that name out of the merge, so an
  upstream cannot shadow an internal package by a higher version (the dependency-confusion rule).
- **Uploads** go to the deploy target (R-REPO-021), as R-APK-013. A name's first version is checked against the remote members
  (R-REPO-048): an apk tree has no document per package, so the check reads what a remote member stored of the name, the rows of its stored
  indexes of every directory and its stored packages (Q-APK-50). At a name's first publish the member has to have read the upload's own
  directory and the directories it names, whichever directory the upload goes to: `apk.directories`, else its preset's, else
  `latest-stable/main/x86_64` and `latest-stable/community/x86_64`, the list of the upstream catalogue (R-APK-017, Q-APK-77). Where the
  remote names none itself, the default directories are read for the upload's architecture too: beside Alpine, an upload for `aarch64` is
  compared with `latest-stable/main/aarch64` and `latest-stable/community/aarch64` as well. A configuration change has the same
  directories read for each name the local member holds, from its first file
  ([Q-REPO-8360](../repositories-and-proxy.md#q-repo-8360--a-configuration-change-has-the-directories-of-the-held-names-read-with-the-remotes-stored-settings)). For each of
  them of which it stores no index, the check asks the upstream first
  ([Q-APK-8190](#q-apk-8190--a-names-first-publish-has-the-directories-the-remote-names-and-its-own-read),
  [Q-APK-53340](#q-apk-53340--a-first-publish-asks-the-upstream-for-its-directorys-index-where-the-remote-stored-none), H-4036):

| The upstream's answer for a directory's indexes, in the order of Q-APK-38 | The check |
|---|---|
| one is there | the remote fetches, verifies and stores it as for a client (R-APK-015, R-APK-016) |
| `404` or `410` for all three | the upstream has no such directory; remembered by the replica for `notFoundTtlSeconds` (Q-REPO-8170) |
| `404`, `410` or `403` without `Retry-After` for all three, one `403` at least | the upstream has no such directory if the remote reads another index of it afterwards and the file refused last is refused again after that ([Q-REPO-153590](../repositories-and-proxy.md#q-repo-153590--a-folder-the-upstream-refuses-counts-as-missing-only-with-a-later-read-of-the-same-upstream)); else undetermined |
| anything else, an index that does not verify or read, or no end within 10 s | undetermined: `503 shadow_check_unavailable` without `manage`; the directory is asked for again after the answer's `Retry-After`, a minute at most ([Q-REPO-8240](../repositories-and-proxy.md#q-repo-8240--a-directory-the-check-could-not-settle-is-not-asked-for-again-for-the-time-its-answer-named)) |

  Once every directory is settled the names of the stored indexes decide. A remote at another address than a preset's that names no
  directory and whose tree has neither `latest-stable/main/x86_64` nor `latest-stable/community/x86_64` has no named directory to read: the
  upload's own directory and what the remote stored decide (H-4036). A directory the remote names that stays unsettled keeps the first
  publish of every name that no stored index lists and that the remote delivers undetermined, whichever directory it goes to
  ([H-5210](#h-5210--a-directory-an-apk-remote-names-that-cannot-be-settled-leaves-every-first-publish-of-a-name-undetermined)). A stored
  index past its period is renewed before a name counts as not served (R-REPO-048,
  [H-5204](../repositories-and-proxy.md#h-5204--the-shadowing-check-goes-by-an-index-as-it-is-stored-where-it-cannot-be-renewed)).

- No entry is held back by the caller's grant on one path of a member: the merged indexes list what the members let in, as a local's list
  every live package (Q-APK-29); a package file the caller may not read answers `404`.

Acceptance criteria:

- Integration (`apkvirtual`, in R-APK-018's case): three uploads through the virtual reach the local member; a remote's higher version of a
  claimed local name is not listed and its file answers `404`; each package is served from the member whose entry won. A token that names
  packages gets them, `404` for the index, and one answer for another package that is held and for a missing one; a package both members hold
  comes from the one the token may read it in. While a directory's index is not stored, that token gets `404` for its package through the
  virtual and no request reaches the upstream; once a caller who reads the index has fetched it, one request does, for the package.
- Integration (`apkvirtual`): a caller with `deploy` alone uploads into a directory nobody read through the remote. A name its upstream
  index lists is `403 shadows_remote_package`, another name of the directory is stored. A name a directory the remote names lists is `403`
  when it is uploaded into a directory the upstream lacks, while nobody has read the named one; the next first upload of another name there
  is stored and sends no request.
- Integration (`apkvirtual`): a restore of two files of one name from the trash can is compared with the upstream's index of the first file's
  directory: where that lists the name, both are skipped with `shadows_remote_package` and stay in the trash can; the second file's
  directory is not asked for ([storage.md](../storage.md) Q-STOR-8240).
- Unit (`internal/formats/apk`, milliseconds): `TestR_APK_019_APackageIsServedFromAMemberTheCallerMayReadItIn`,
  `TestR_APK_019_APackageTheCallerMayNotReadAnswersAsOneThatIsMissing`, `TestR_APK_019_AVersionTheCallerMayNotFetchAnswersAsMissing`,
  `TestR_APK_019_ACallerWhoMayNotReadTheIndexMakesNoMemberFetchIt`,
  `TestR_APK_019_AFailedMemberAnswersWhereNoOtherListsThePackage`, `TestR_APK_019_AFailedIndexKeepsNoOtherMemberFromServing`,
  `TestR_APK_019_TheShadowingCheckReadsWhatARemoteMemberHolds`,
  `TestR_APK_019_AFirstPublishHasTheNamedDirectoriesRead`,
  `TestR_REPO_065_WhatAProbeOfApkIsThroughAVirtualRepository`.

## Clients and screens

### R-APK-020 · The clients
Priority: **P2** · Covers: PKG-APK-001

Built (2026-12-18, package APK-10): the e2e set `apk` ([apk_clients_test.go](../../../test/e2e/apk_clients_test.go), the client images of
[test/e2e/apkclients](../../../test/e2e/apkclients), [deploy/dev/apk-clients.yaml](../../../deploy/dev/apk-clients.yaml), the stub's process
[test/apkstub/cmd/apkstub](../../../test/apkstub/cmd/apkstub/main.go)). Tests: `TestR_APK_020_ApkClients`, `TestR_APK_020_FiveClientCases`
(e2e). Every row below was run against Quader on 2026-12-18 [V]; the images are the official ones, OpenWrt's of the node's architecture
(Q-APK-61).

| Client | apk-tools | Indexes | Credentials | Tested |
|---|---|---|---|---|
| Alpine 3.25 | 3.0.12 | `APKINDEX.tar.gz` (plain and `v2` lines), `Packages.adb` (`v3` lines) | `.netrc` after a `401` | e2e cases 1, 2, 4 |
| Alpine 3.23, 3.24 | 3.0.9 | as 3.25 | as 3.25 | not separately: the same code paths as 3.0.12 [I] |
| Alpine 3.22 | 2.14.13 | `APKINDEX.tar.gz` | `.netrc` after a `401` | e2e case 3 |
| OpenWrt 25.12 | 3.0.5 (`apk-mbedtls`) | `Packages.adb` (`v3` lines), `packages.adb` (`ndx` lines) | the URL's user information | e2e case 5 (APK-9) |

- The catalogue's Alpine 3.9.6 and apk-tools 2.10.3 (PKG-APK-001) are out of support; Quader serves the releases that are supported.
- apk prints no body of an error, only the status (`HTTP 401: Unauthorized`) or wget's exit code (Q-APK-14).

### R-APK-021 · Setup snippets and guide
Priority: **P2** · Covers: PKG-APK-013

Built (2026-12-17, package APK-8): [setup.go](../../../internal/formats/apk/setup.go) (the clients and their templates),
[setup_dirs.go](../../../internal/formats/apk/setup_dirs.go) (the directories the lines name, 2026-12-28, package GAP-78),
[guide.go](../../../internal/formats/apk/guide.go) and [guide/](../../../internal/formats/apk/guide/) (the guide). Tests:
`TestR_APK_021_TheSnippetsOfEveryClassAndClient`, `TestR_APK_021_TheLinesNameTheDirectoriesOfTheRepository` and
`TestR_APK_021_ASetupNamesTheDirectoriesOfReadableMembersOnly` (unit), a subtest each of the integration tests of the local and the virtual
class, the kit's check 8 (every client configures and installs, every template renders
with and without credentials), `TestR_API_030_RenderedSnippetIdsMatchTheUIFixture`.

The setup of a repository (R-API-030) offers two clients (Q-APK-6), **Alpine** (`apk`) and **OpenWrt** (`apk-openwrt`). Every snippet is
run as root. Its lines name the directories the repository holds packages in, of a virtual one those of the local members the caller may
read (Q-APK-37450); its keys are every file `-/keys/` lists. The token never stands on a command line or in a file another user reads
(Q-APK-60).

| The repository holds | A line on Alpine | A line on OpenWrt |
|---|---|---|
| nothing yet | `v<the host's release>/main` | `<the host's release>/main` |
| `v3.24/main`, `v3.25/main`, `v3.25/community` | `v<the host's release>/main` and `…/community`, each once | none |
| `25.12/main` | none | `<the host's release>/main` |
| `edge/testing`, `latest-stable/main` | as it is, where no release has the same directory | none |
| `platform/tools`, a layout of its own | as it is | as it is |
| an architecture directory at the top | the repository's address | the repository's address |

A client that is left without a line gets the one of an empty repository. At most 16 lines; a comment says how many directories more there
are.

```mermaid
flowchart LR
  s[snippet] --> k["keys: every file of -/keys/<br/>into /etc/apk/keys/"]
  s --> c{class}
  c -->|local| a[add the line]
  c -->|remote| r[rewrite the distribution's lines]
  c -->|virtual| ar[rewrite and add]
  a & r & ar --> u[apk update]
```

- **Alpine** (`apk`), authenticated:

  ```sh
  touch /root/.netrc && chmod 600 /root/.netrc
  printf 'machine %s login %s password %s\n' quader.example.com <user> "${QUADER_TOKEN}" >> /root/.netrc
  for k in $(wget -qO- --header "Authorization: Basic …" <repo>-/keys/); do wget -q --header "…" -O "/etc/apk/keys/$k" "<repo>-/keys/$k"; done
  line=<repo>"v$(cut -d. -f1,2 /etc/alpine-release)/main"
  grep -qxF "$line" /etc/apk/repositories || echo "$line" >> /etc/apk/repositories   # both lines once per directory
  apk update
  ```

  The key loop is left out for a remote (R-APK-011). For a remote or a virtual the lines of Alpine's mirrors are rewritten:
  `sed -i 's#https://cdn.alpinelinux.org/#<repo>#; s#https://dl-cdn.alpinelinux.org/alpine/#<repo>#' /etc/apk/repositories`. The token
  stays out of `/etc/apk/repositories`, which every user may read.
- **OpenWrt** (`apk-openwrt`): OpenWrt's apk reads no `.netrc`, so the token stands in the URL of a file only root reads, made so before the
  token is written:

  ```sh
  repo="https://quader:${QUADER_TOKEN}@quader.example.com/api/apk/<p>/<r>/"
  for k in $(wget -qO- "${repo}-/keys/"); do wget -q -O "/etc/apk/keys/$k" "${repo}-/keys/$k"; done
  touch /etc/apk/repositories.d/quader-<p>-<r>.list && chmod 600 /etc/apk/repositories.d/quader-<p>-<r>.list
  echo "v3 ${repo}$(. /etc/openwrt_release; echo "${DISTRIB_RELEASE%.*}")/main" > /etc/apk/repositories.d/quader-<p>-<r>.list   # >> for the next
  apk update
  ```

  For a remote or a virtual over OpenWrt's downloads: `chmod 600` of `distfeeds.list`, then
  `sed -i "s#https://downloads.openwrt.org/#${repo}#" /etc/apk/repositories.d/distfeeds.list` (H-4020).
- **Publish** (local and virtual): `printf 'user = "%s:%s"\n' <user> "${QUADER_TOKEN}" | curl -fsS --config - --upload-file ./hello-1.0-r0.apk <repo>v3.25/main/x86_64/hello-1.0-r0.apk`.
- A repository that allows anonymous reads gets the snippets without credentials.
- **The guide** says why the key is needed, what apk 2.14 does without it (H-4024), how a rotation reaches the clients (R-APK-012), which
  credential each client sends, and why a virtual over a local and a remote is the recommended source.

Acceptance criteria:

- Unit (`internal/formats/apk`, milliseconds): the snippets of every class and client, with and without anonymous reads; the snippet IDs in
  the UI's fixture (R-API-030).
- e2e (`apk`, every case): the cases run these snippets as the setup renders them.

### R-APK-022 · The screens of an apk repository
Priority: **P2** · Covers: PKG-APK-005

Built (2026-12-17, package APK-8): `Describe` and `Find` of [view.go](../../../internal/formats/apk/view.go) over the rows
(`ApkViewRows`, `ApkFindVersions`), [apk-facts.ts](../../../web/src/app/views/packages/apk-facts.ts) (the facts, the relations, each file's
checksums), the key panel's kind `rsa` ([repository-signing-keys.ts](../../../web/src/app/features/repositories/repository-signing-keys.ts),
Q-UI-2365, Q-API-610), the index panel's directories with their package counts
([repository-index-state.ts](../../../web/src/app/features/repositories/repository-index-state.ts), Q-UI-2366, Q-REPO-673), the creation
form's trust hints (Q-UI-2367), the unsaved connection test's upstream keys (Q-UI-2368), the format's mark (Q-APK-58); **Upload package**
(2026-12-20, package UI-SMALL, [Q-UI-2450](../api-and-ui.md#q-ui-2450--the-upload-of-an-apk-and-a-conda-package-asks-only-for-the-directories-of-its-path)):
[apk-upload-dialog.ts](../../../web/src/app/features/repositories/content/apk-upload-dialog.ts), web unit `apk-upload-dialog.spec.ts`,
render `repository-apk-upload`. Tests: integration
`TestR_APK_013_R_APK_014_R_APK_022_AnUploadDeleteRestoreAndTheVersionPage` (the version page and the search), unit
`TestR_APK_022_AVersionNamesTheFactsOfEachFileThatDiffers` and `apk-facts.spec.ts` (a version's files that differ), integration
`TestR_APK_006_R_APK_009_R_APK_011_R_APK_012_TheIndexesFollowTheRowsAndTheKeys` (the package count); the web unit specs of the panels.

By the owner's "simple by default" (R-UI-067):

- **New Alpine (apk) repository** offers local, remote and virtual. The local's plain path is the key and the visibility; its key is generated
  and stands in the details. The remote's is the key, **Upstream URL** (`https://cdn.alpinelinux.org/` in the field; **Alpine Linux** and
  **OpenWrt** as one-click choices), **Authentication** at None and **Test connection**, which sends the form's upstream keys; the upstream
  keys come with the preset and stand behind the advanced settings. The virtual's is the key, **Members** and **Deployment target**. Remote and
  virtual say in one sentence which key their clients trust.
- **Upload package** in the toolbar of a local repository's page, and of a virtual one with a deploy target, for a caller who may deploy
  there: the `.apk`, **Directory** (what the hosts' line names after the repository's address, `v3.25/main`) and **Architecture**, both
  holding the directory published last and offering the repository's others and Alpine's architectures. The file goes through `/files/` to
  `<directory>/<architecture>/<file>` and the publish runs every check of R-APK-013; the dialog refuses before sending a directory or an
  architecture outside the layout, a file name that is not `<name>-<version>.apk` and the architecture `noarch`, which no host reads. The
  answer is the package and its directory with **Open version**.
- **The repository's index** lists the architecture directories with their package counts and the state of their indexes (the platform's
  index state), with **Rebuild all indexes**, on a local repository alone: a virtual one merges at each request, keeps no index of its
  own, and its index state and reindex answer `400`, so its settings have no section **Indexes**
  ([Q-REPO-682](../repositories-and-proxy.md#q-repo-682--the-index-state-is-read-where-the-reindex-rebuilds); rendered
  `repository-settings-apk-virtual`).
- **A package version** shows the name, the version, the description, **Origin**, the architecture directories that hold it, **License**,
  the maintainer, the installed size, the build time, the provider priority, the URL and the relations (**Depends**, **Provides**,
  **Install if**, **Replaces**) as written, a `!` marked as a conflict, none linked and no **Used by** (Q-APK-57); each file's SHA-256, index
  checksum and data hash and the commit stand in the details with a copy action (R-UI-283). A fact or a relation that differs between the
  version's files is named with the architectures that declare it (`aarch64: 4.4 MiB · x86_64: 4.6 MiB`, Q-APK-37451).
  The scripts apk runs as root are named under its links and shown in Details (R-APK-11560).
  Of a remote's package marked `apk.unread` it shows the name, the version, the architecture, the installed size, the checksums and at most
  the origin; the mark stands among the file's properties (R-APK-015).
- **The signing keys** in the repository's settings: each key by its creation, the key file's address of the primary and of a next key
  with **Copy**, the fingerprint and the key id in the details, and the platform's rotation actions.
- **Search** (PKG-APK-005): an origin is a keyword, a word of the description a text (Q-APK-56).
- Rendered before landing in both schemes, wide and narrow (hard rule 11): the three creation flows, the setup of each client, the
  package's versions, a version with ten dependencies and its details, the keys and the index of a local repository with two architecture
  directories, **Upload package** as it opens, refused and stored.

### R-APK-11560 · The scripts a package runs as root are named on its version's page and shown as text
Priority: **P1** · Covers: quader-only

Built (2026-12-31, package SRF-INSTALLSCRIPTS-4): [apkfile/scripts.go](../../../internal/formats/apk/apkfile/scripts.go) (the names, the
order, what does not fit together), `readControl` of [apkfile.go](../../../internal/formats/apk/apkfile/apkfile.go) and `scripts` of
[adb/decode.go](../../../internal/formats/apk/adb/decode.go) (the two readers), [scripts.go](../../../internal/formats/apk/scripts.go) (the
files' labels), Alpine's words in [script-words.ts](../../../web/src/app/views/packages/script-words.ts). The text's rules, the rows, the
operation and the page's rows are the host's ([api-and-ui.md](../api-and-ui.md) R-UI-221).

An apk package carries the scripts apk runs as root on the machine that installs it: a v2 package as entries of its control member
(`.post-install`), a v3 package as values of its ADB block. A version's page names them where a person decides to install and shows their
text in Details, the same for both generations, for a local package, a cached one and what a virtual repository shows of its members.

| Script | When apk runs it [V] |
|---|---|
| `pre-install`, `post-install` | before and after the package's files are installed, where no version of the package was installed |
| `pre-upgrade`, `post-upgrade` | before and after the package is upgraded, those of the new version |
| `pre-deinstall`, `post-deinstall` | before and after the package is removed |
| `trigger` | after a transaction in which a package changed a folder the trigger watches |

- **What is read**: the seven names of the table. Another entry of a control member (a build tool's `.melange.yaml`) is no
  script and is not named (Q-APK-82820). The trigger is named with the folders it watches (`triggers` of the package),
  `trigger -- /bin, /usr/bin`; a list too long for a script's name ends in "…".
- **The state** of a file's scripts is `read`, `unread` (a script stands twice or is no value of the document, a v3 package holds one Quader
  has no name for, or the scripts pass the host's bounds) or `pending` (not read yet). No script refuses a package: one above 128 KiB is `too_large`, one with a NUL byte `binary`,
  an entry that is no regular file `not_file` (Q-APK-82800).
- **Where**: the readers of R-APK-003 and R-APK-004 keep them in their one pass, and the commit of an upload and of a remote's fill store
  them with the package's row (Q-APK-82790). A package marked `apk.unread` (R-APK-015) has its scripts all the same.
- **The API** ([api-and-ui.md](../api-and-ui.md) R-API-029). `runs` has the kind `install-scripts` with the names over the version's files in
  the table's order, the trigger as `trigger`; `[]` when there is none, absent until every file is read. `…/scripts` answers those of one
  file; its label is the architecture of the file's directory, with the directory where two files have the same.
- **The page.** The note under the links reads "Runs scripts of the package as root when it is installed, upgraded or removed:", for a
  package with a trigger alone "Runs a script of the package as root when a package changes a folder it watches:". Details has a closed row
  per script with when it runs and its text; a version without one has the fact "Install scripts: none".

Acceptance criteria (unit unless another tier is named):

- A v3 package `apk mkpkg` made with every script and a trigger, and a v2 package with the same, answer the same scripts
  (`TestR_APK_11560_BothGenerationsYieldTheSameScripts`); a script past the bound, a program, a link, a file of tar type `7`, none, one
  that stands twice (`TestR_APK_11560_NoScriptRefusesAPackage`); a v3 script without a name
  (`TestR_APK_11560_AScriptWithoutANameLeavesThemUnread`); a marked package (`TestR_APK_11560_AMarkedPackageKeepsItsScripts`); the labels
  (`TestR_APK_11560_AFileIsNamedByItsDirectorysArchitecture`); kit checks 11 and 40.
- An uploaded version of two architectures, one with scripts, and one without any
  (`TestR_APK_013_R_APK_014_R_APK_022_AnUploadDeleteRestoreAndTheVersionPage`, integration, area `apklocal`); a cached one
  (area `apkremote`).
- The page: `package-scripts.spec.ts`, `version-metadata.spec.ts` and `apk-facts.spec.ts` (web unit), the renders
  `package-version-apk-details` and `package-version-apk-no-scripts`.

## Scanning, signatures and the Bastion

### R-APK-023 · Advisories from OSV's `Alpine`
Priority: **P2** · Covers: quader-only

Built (2026-12-18, package APK-6): [vuln.go](../../../internal/formats/apk/vuln.go) (the adapter),
[advisorykey](../../../internal/formats/apk/advisorykey/advisorykey.go) (the key, the leaf both sides use),
[keys_apk.go](../../../internal/vuln/evaluate/keys_apk.go) (`AlpineKeys`), [store/apk.go](../../../internal/vuln/store/apk.go) and
[vuln_apk.sql](../../../internal/meta/postgres/queries/vuln_apk.sql) (the reads), the report's `no_release` of apk
([release.go](../../../internal/vuln/report/release.go)), migration 00307 (an index row's origin, Q-APK-66). Extended (2026-12-26, package
GAP-21a): a directory names a release only where Alpine's data has an entry of its branch (Q-APK-11840).

```mermaid
flowchart LR
  O["OSV entry<br/>Alpine:v3.25, proftpd"] -->|"AdvisoryQualifiedName"| K["v3.25/proftpd"]
  S["stored file<br/>v3.25/main/x86_64/proftpd-mod_sql-1.3.9f-r0.apk<br/>origin proftpd"] -->|"AlpineKeys.Versions"| K
  M["remote miss<br/>libqta 1.0-r0"] -->|"the index row's dir and origin"| K
  K --> A["match.Affects in apk's order"]
```

- **One ecosystem, the release in the key** (Q-APK-65). `Ecosystem` and `Ecosystems` are `Alpine`; `RepositoryEcosystem` gives a remote of
  `openwrt.org` or a host below it none, which the screens say (`format_not_scanned`, H-4022), and every other repository `Alpine`.
  Through `match.QualifiedAdapter` an entry `Alpine:v3.25`, `proftpd` becomes the key `v3.25/proftpd`; a plain `Alpine` entry is refused
  and counted in `unevaluable`, an entry of a qualifier that is no branch is dropped. Names are compared as written; versions are those of
  R-APK-005, compared in its order.
- **A stored package** is matched under `<branch>/<origin>` (its name when it has no origin) and its own version, a subpackage carrying its
  origin's. `<branch>` is the first directory of the form `v<major>.<minor>` of a remote's upstream URL's path followed by the package's
  directory: `v3.25/main/x86_64` of a local repository, `x86_64` of a remote of `…/alpine/v3.25/main/`. A file in two branches is matched
  in both, its findings joined. A version none of whose directories names a branch (`edge`, `latest-stable`, OpenWrt's trees, a layout of
  its own) is not matched and says so (`no_release`, R-VULN-039; H-4021); so does a repository all of whose directories name none.
- **A branch without advisories is no release** (Q-APK-11840): once Alpine's data is complete, a version all of whose branches the data has
  no entry of (`v3.0`, `myapp/v1.4/x86_64`) says `no_release` too, since it was compared with nothing. While the data is not complete the
  form of the directory decides, and the version says `no_advisory_data`. A directory of a publisher's own that carries the number of a
  branch with entries is matched as that branch.
- **A remote miss** is keyed by the upstream index's rows of the name and version: each row's directory and origin (Q-APK-66). A version
  the rows do not list has no key until its fill stores it, as Debian's. A row without an origin is compared by the package's name, and
  the stored file, whose own data names the origin, decides before the client gets a byte (Q-APK-11880). A row whose origin differs from
  the file's is the upstream's to correct: the stored version is evaluated by the file's.
- **A stored file marked `apk.unread`** is matched by its origin like any other. Where its origin is no package's name (R-APK-005) none is
  kept, and the file is matched by its own name (Q-APK-16631).
- **A changed advisory** reaches the packages built from its source package through `apk_packages_origin`.
- **The source** of a record is "Alpine SecDB via osv.dev, CC-BY-SA 4.0", linked at osv.dev: osv.dev's data sources name the SecDB under
  CC-BY-SA 4.0 and link `https://secdb.alpinelinux.org/license.txt`, the text of CC BY-SA 4.0 International (both read 2026-12-18); the
  records state no licence of their own.
- **The defaults:** `Alpine` among the imported ecosystems (`Alpine/all.zip`, 10,347,128 bytes on 2026-12-17), and
  `vulnerabilities.matching.public_upstreams` `apk: [cdn.alpinelinux.org, dl-cdn.alpinelinux.org]`.

Acceptance criteria:

- Unit (`internal/formats/apk`, `advisorykey`, milliseconds): R-VULN-009's table of events in apk versions
  (`TestR_VULN_009_ApkRangesAreEvaluatedInApksOrder`); the key of every path shape (`TestR_APK_023_TheKeyOfEveryPathShape`); the record
  `ALPINE-CVE-2026-143862` (committed, 2.3 KB) matches `proftpd 1.3.9f-r0` and its subpackage in `v3.25/main/x86_64/` and not
  `1.3.9g-r0`, nor any version in `edge/main/x86_64/` (`TestR_APK_023_ARealAlpineRecordMatchesItsBranchBelowTheFixedVersion`); a version is
  in a release where the data covers one of its branches (`TestR_APK_023_AVersionIsReleasedInABranchTheDataCovers`), by the form alone while
  the data is not complete (`TestR_VULN_039_AnApkVersionWaitsForDataThatIsNotComplete`, `internal/vuln/report`).
- Integration (`apklocal`, about 1 s of its own): a package published to `v3.25/main/x86_64/` is evaluated against a seeded record by its
  origin, a changed advisory reaches it, one in `edge/main/x86_64/` and one in `v3.0/main/x86_64/`, of which the data has no entry, say
  `no_release` (`TestR_APK_023_APackageIsMatchedByItsOriginInTheBranchOfItsPath`); (`vulnfindings`) a remote miss is keyed by its index row's origin
  and branch, a remote of OpenWrt by nothing (`TestR_VULN_015_AnApkRemoteMissIsMatchedByTheOriginAndBranchOfItsIndexRow`); a package
  whose row names no origin is judged by its stored file (`TestR_VULN_015_AnApkPackageWithoutAnOriginInItsIndexIsJudgedBeforeItsFirstByte`).

### R-APK-024 · Signatures: a v2 package's signature, the indexes' keys, the gate
Priority: **P2** · Covers: quader-only

Built (2026-12-18, package APK-7): [signatures.go](../../../internal/formats/apk/signatures.go) (the declaration, `Detect`, `Gate`,
`AttestationSubjects`), the scheme [apkrsa](../../../internal/signatures/scheme/apkrsa/apkrsa.go)
([Q-SIG-512](../signatures.md#q-sig-512--an-apk-packages-signature-is-checked-over-its-control-member-with-the-data-held-to-its-datahash)),
the anchor `alpine-keys` of [release.go](../../../internal/signatures/shipped/release.go)
([Q-SIG-513](../signatures.md#q-sig-513--a-public-key-anchor-holds-up-to-32-keys)), the sentence of
[signature-report.html](../../../web/src/app/views/signatures/signature-report.html). Gap:
[H-4025](#h-4025--a-v2-package-is-held-to-a-sha-1-identity). Built (2026-12-18, package
SIG-UK): a remote's `apk.upstreamKeys` among the keys of the check (`SignatureUpstreamKeys` of
[signature_trust.sql](../../../internal/meta/postgres/queries/signature_trust.sql), `pemKeys` of
[settings_keys.go](../../../internal/signatures/store/settings_keys.go)); integration
`TestR_SIG_006_ARemotesUpstreamKeysCheckOnlyItsOwnPackagesSignatures`.

- **Declared** (R-SIG-002): a v2 package's signature member `.SIGN.RSA*.<key>`, scheme `apk-rsa`, role `publisher`, subject the `.apk`. A v3
  package's signature block is recorded and shown as **Scheme not supported**; OpenWrt's packages carry none.
- **The integrity check** (R-SIG-006, Q-APK-12): the RSA PKCS#1 v1.5 signature verifies, over the hash its type names (`RSA` SHA-1,
  `RSA256`, `RSA512`), the control member's compressed bytes with a key of a `public-key` anchor, and the control member's `datahash` equals
  the data member's SHA-256 (R-APK-003); `DSA` reads **Scheme not supported**. The key name in the member is a hint; every RSA key of the
  anchors and, in a remote, of its own `apk.upstreamKeys` is tried; a key of the remote's makes the signature `valid` and leaves its signer
  untrusted, so a remote of another tree than Alpine's reads **Signed · signer not trusted** until an administrator adds its keys as an
  anchor (signatures.md R-SIG-006, Q-SIG-515). The committed digest is the hash of the control member (R-SIG-006's keyless rule).
- **Shipped anchor** `alpine-keys` (`public-key`, R-SIG-017): the 18 keys of the preset `alpine` (R-APK-017), from the same leaf, so
  Alpine's packages read **Verified · public**.
- **Quader's own index signatures** are not checked by Quader (as Debian's, Q-SIG-31): the details of a package of a local or virtual
  repository say "apk checks the signature of this repository's index, which names the package's identity".
- **The signature gate** (R-SIG-061, R-SIG-063): a `.apk` is `GateArtifact`; the indexes are generated items and pass (a remote's are
  `GateNone`). A v2 package with a passing signature passes; OpenWrt's packages carry none and are refused under the gate, which the
  gate's preview shows (R-SIG-072).
- **Receipt attestations** (R-SIG-044): every `.apk`, never an index.

Acceptance criteria:

- Unit (`internal/signatures/scheme/apkrsa`, milliseconds): `libjpeg-9f-r0.apk` verifies with Alpine's key `6165ee59` and not with
  another; a changed data byte fails `datahash`.
- Integration (area `signatures`, about 1 s): an uploaded `libjpeg-9f-r0.apk` reads **Verified · public** under the shipped anchor.

### R-APK-025 · Exposure, cleanup, quotas, malware, the Bastion
Priority: **P2** · Covers: quader-only

Built (2026-12-17, package APK-2; the cut 2026-12-18, package APK-EP): [exposure.go](../../../internal/formats/apk/exposure.go) (the
dimensions, the ranges of apk's order), [exposed.go](../../../internal/formats/apk/exposed.go) (a local's cut, its key and its date),
the view as a member's filter in [virtual.go](../../../internal/formats/apk/virtual.go). Cleanup, quotas, the malware gate and the
Bastion's facts are the platform's and hold for the format through its descriptor (R-MAL-016's row). The advisories are APK-6's
(R-APK-023).

```mermaid
flowchart LR
  c[apk] -->|GET dir/APKINDEX.tar.gz<br/>on an endpoint with rules| k{class}
  k -->|local| lc["the published pair,<br/>cut by the endpoint's view"]
  k -->|virtual| vm["the merge, each member<br/>letting in what the view exposes"]
  k -->|remote| rw["the upstream's index whole,<br/>or no rule at all"]
  lc --> sg["signed with the repository's keys<br/>through the data port"]
  vm --> sg
  sg --> rc["kept per replica:<br/>sources, keys, endpoint, rules"]
```

- **Exposure** (R-EP-018): packages on an endpoint with rules by name, version and a range of apk's order, as Go's (go.md R-GO-021),
  for a local and a virtual repository (Q-APK-76). A remote is exposed whole: a rule that narrows it is refused with `422`
  `not_for_kind` and the format's words (Q-APK-75); a subset of a distribution is a virtual over the remote.
- **The indexes** of a local or virtual repository on an endpoint with rules list what the endpoint exposes, both files of a directory
  alike, signed with the repository's keys as on the default endpoint (Q-APK-74): a local's published pair is cut at the request, entry
  by entry, and signed again; a virtual's merge lets in of each member only what the view exposes, so its one signature covers the cut.
  A rule that exposes everything serves the published files byte for byte. A cut is kept in the replica's rendition cache under the
  source files' digests, the key files, the endpoint and its exposure fingerprint, so a publish, a rule change and a key change each make
  it again; it is dated as a virtual's merge is (Q-APK-47), per endpoint, and a client that holds it gets `304`. A package the cut does
  not list answers `404` on that endpoint (R-EP-018).
- **The keys** (`-/keys/`, R-APK-011) of a local or virtual repository are served on every endpoint where the repository is exposed: they
  verify the cut, which carries the same keys' signatures (H-4192).
- **A caller who may not fill** a remote member, by the endpoint's `cache_fill` or by the caller's grant, gets of that member what it
  stored, on an endpoint with rules and without (Q-APK-49): apk needs no period of its own for it (Q-RPM-96's case), since each merge
  reads the member's stored packages at the request.
- **Cleanup and quotas**: the platform's, on `.apk` files; generated indexes are never counted or cleaned.
- **Malware** (R-MAL-013, R-MAL-016): every `.apk` is scanned; the indexes are generated items and never asked about. apk asks once and
  ignores `Retry-After`, so an `apk add` of a package whose check outlasts `malware.download_wait` (Q-MAL-29) fails without the reason and
  is run again.
- **The Bastion**: the error shape `problem`; every read route is a read of the read flow; `PUT` is a write.

Acceptance criteria:

- Unit (`internal/formats/apk`, `TestR_APK_025_TheRangeOfARuleIsApksOrder`, microseconds): the exposure rules over apk versions, the
  dimensions with the remote exposed whole; the kit's Bastion checks.
- Unit (`internal/formats/apk`, `TestR_APK_025_AnEndpointWithRulesServesTheIndexesCutToWhatItExposes`, 0.02 s, three packages of a twin
  directory): on an endpoint whose rule exposes libfoo below 2, both indexes of a local list libfoo 1.0-r0 alone and verify with the
  repository's key, its other packages answer `404` and its keys `200`; a rule that exposes everything serves the published files byte for
  byte; a rule that narrows a remote is refused, a whole rule serves the upstream's index byte for byte.
- Unit (`internal/formats/apk`, `TestR_APK_025_ConcurrentFirstRequestsOfACutAreCutAndSignedOnce`, 0.04 s, two packages): a second first
  request that comes while the first cuts waits for that cut, and the repository's keys sign once for both.
- Kit (`internal/formats/apk`, the conformance fixture's `Exposure`, checks 29 and 35, 0.12 s): a range in apk's order; on an endpoint
  with rules a local's and a virtual's indexes list exactly the exposed version, served with their validators.
- Integration (`apklocal`, the subtest `R-APK-025 an endpoint with rules serves the indexes cut to what it exposes …` of
  `TestR_APK_006_R_APK_009_R_APK_011_R_APK_012_TheIndexesFollowTheRowsAndTheKeys`, about 4 s, three packages of about 575 bytes): through
  an endpoint whose rule exposes libfoo below 2, both indexes list libfoo-1.0-r0 alone and verify with each of the repository's two keys,
  which `-/keys/` lists; libfoo 2.0 and libbar answer `404`; the default endpoint lists all three.
- Integration (`apkvirtual`, the subtest `R-APK-025 an endpoint with rules that does not fill …` of
  `TestR_APK_018_R_APK_019_AVirtualRepositoryMergesSignsAndServesItsMembers`, under 1 s, the stub's packages of about 600 bytes): after
  the subtest fetches the remote's `tool-2.0-r0` through the default endpoint, the virtual's indexes on an endpoint that fills nothing list
  the exposed local package and, of the remote's community directory, `tool-2.0-r0` alone and not `tool-doc-2.0-r0`, which its index lists
  but it never stored; both verify with the virtual's key; `tool-doc-2.0-r0` and a package the rules do not name answer `404`.

## Tests

### R-APK-026 · Test suites and their cost
Priority: **P2** · Covers: quader-only

Built (2026-12-18, packages APK-1 to APK-10): every tier; the developer page's [Tests](../../developer/apk.md#tests) and [the apk tests](../../developer/e2e.md#the-apk-tests) name
each test and its time.

By the owner's rule "Tests stay runnable" ([CLAUDE.md](../../../CLAUDE.md)), each behaviour once, at the cheapest tier that shows it:

| Tier | Cases | Data | Seconds [I] |
|---|---|---|---|
| Unit and kit | the readers and writers, the version order, the key checks, the snippets, the adapter, the scheme, an endpoint's cut; the kit's checks; the fuzz targets' seeds | two real packages (1,268 and 4,751 bytes), goldens of apk-tools of at most 4 KiB each, keys of 2,048 bits generated once per test binary | about 6 |
| Integration `apklocal` | R-APK-006, R-APK-009, R-APK-011, R-APK-013, R-APK-014, R-APK-023, R-APK-025 | packages of about 575 bytes built in the test and Alpine's 1,268-byte `libjpeg-9f-r0.apk` | about 23 [V], of which the cut's subtest 4, a full directory 4 |
| Integration `apkremote` | R-APK-015 to R-APK-017 | the counting stub `test/apkstub`: two directories, four packages, indexes signed with a test key | about 8 |
| Integration `apkvirtual` | R-APK-018, R-APK-019, R-APK-025 | the same stub, three `apktest` packages, two imported keys of 2,048 bits | about 10 [V] |
| Integration `signatures` | R-APK-024 | Alpine's 1,268-byte `libjpeg-9f-r0.apk` | about 1 |
| e2e `e2e (apk)` | five cases, one per thing a client does differently (Q-APK-15) | the stub's packages and three of 300 to 600 bytes; three client images of 13.4 to 16.3 MB with the forwarder [V] | the go test 23 s, the step 72 s on a running cluster [V]; the leg about 9 runner-minutes |

- **The e2e cases**, each through the setup snippets of R-APK-021 against a virtual over a local (one published package) and a remote of
  the stub: (1) Alpine 3.25, plain lines: `apk add` of the local's and the remote's package from `APKINDEX.tar.gz`, `.netrc` after the
  `401`; (2) Alpine 3.25, a `v3` line: the same from `Packages.adb`; (3) Alpine 3.22 (apk 2.14.13), plain lines: `apk add`; (4) Alpine
  3.25 without the `.netrc`: `apk update` fails with `HTTP 401: Unauthorized`; (5) OpenWrt 25.12.6 (APK-9): a `v3` line with the token
  in the URL, `apk add` of an unsigned v3 package from the local.
- The client pods run as root in a namespace of their own at the Pod Security level `baseline`, as Debian's
  ([deploy/dev/apk-clients.yaml](../../../deploy/dev/apk-clients.yaml)); the images are the official ones pinned by digest, OpenWrt's of the
  node's architecture, with the dev CA appended to `/etc/ssl/certs/ca-certificates.crt` and the image's repository lines emptied at start
  (Q-APK-61) [V]. The local's v3 package of case 5 is made by `apk mkpkg` of the Alpine 3.25 pod (Q-APK-62).
- The set is `apk`; it runs on a push only when the format's own files change (`format_paths` in `.github/scripts/e2e-legs.sh`: the
  format's directories, its stub, clients and manifests, and the word `apk` as a part of a name below `internal/` and `cmd/`, which
  `condapkg` is not) and in the nightly as `format-apk`, after `format-maven` in lane 2.

## Changes to other pages

Made in this change: the presets' rows in R-REPO-062's table ([repositories-and-proxy.md](../repositories-and-proxy.md)); R-SIG-002's row
([signatures.md](../signatures.md)); the ecosystem `Alpine` in R-VULN-003's sources ([vulnerability-scanning.md](../vulnerability-scanning.md));
the page's rows in [spec/README.md](../README.md). Made by APK-2: R-ARCH-003's tree ([architecture.md](../architecture.md)), R-API-079's row ([api-and-ui.md](../api-and-ui.md)), R-MAL-016's
row ([malware-scanning.md](../malware-scanning.md)), R-AUTHZ-034's row ([authorization.md](../authorization.md)). Made by APK-4: R-REPO-065's probe row,
R-REPO-066's preset repositories, R-OPS-049's row, R-REPO-024's stage `signature` (Q-REPO-659), the contract's `ProbeVerifier`
([architecture.md](../architecture.md) Q-ARCH-1335), the test's member `settings` ([api-and-ui.md](../api-and-ui.md) Q-API-601). Made by APK-5:
apk among the formats R-REPO-048 asks through a `NameServer` ([repositories-and-proxy.md](../repositories-and-proxy.md)). Made by APK-9:
the preset `openwrt` in R-REPO-062's table and R-REPO-066's preset repositories. Made by APK-6: R-VULN-003's sources and attribution,
R-VULN-009's apk paragraph, R-VULN-039's `no_release` and R-VULN-021's reason of it ([vulnerability-scanning.md](../vulnerability-scanning.md)),
R-API-087's row ([api-and-ui.md](../api-and-ui.md)). Made by APK-7: R-SIG-006's scheme `apk-rsa`, R-SIG-017's anchor `alpine-keys`,
R-SIG-044's and R-SIG-063's rows, R-SIG-015's bound of 32 keys ([signatures.md](../signatures.md)). Made by APK-EP: apk among the
formats R-EP-018 cuts documents of and in its table of validators ([endpoints.md](../endpoints.md)), the kit's `ExposedVirtual.Edit`
(a virtual's members for check 35). Made by the packages that build it:
the platform's key and index requirements, which the RPM plan writes, name apk's needs of R-APK-010 and
R-APK-018.

## Deferred

| Catalog ID | Priority | Note |
|---|---|---|
| PKG-APK-010 | P2 | Not offered: every local and virtual repository signs its indexes (Q-APK-4), so no client needs `--allow-untrusted` for Quader. |
| PKG-APK-014 | P2 | Not offered: no tool of Quader's own wraps apk. The setup's snippets configure apk (R-APK-021), `curl -T` publishes (R-APK-013). |

## Security notes

- **apk trusts the index, the index names the package.** A client installs only what a signed index names by identity (R-APK-006); a
  remote stores a package only when its identity equals the verified upstream index's (R-APK-015), so a tampering upstream or path is
  refused before a byte is stored.
- **Quader signs only what it verified.** A virtual signs a remote member's entries with its own key; a remote stores an index only when an
  upstream key verifies it, and `apk.upstreamKeys` is required (Q-APK-8), so Quader's signature never covers an index nobody verified.
- **An index cannot send apk past Quader.** One whose `pkgname-spec` names another server is neither stored nor merged (Q-APK-84); apk
  would fetch every package from there, past the gates, the audit trail and the cache.
- **An endpoint's cut is signed on the request path.** On an endpoint with rules a local's indexes are signed at the request with the
  repository's private key through the data port, as a virtual's merge is (Q-APK-74); the cut carries the same keys' signatures as the
  whole directory, so a client cannot tell the two apart (H-4192). A remote's indexes keep the upstream's signature and are never cut
  (Q-APK-75).
- **Dependency confusion.** A local name claimed keeps remote members' packages of that name out of a virtual's index (R-APK-019); a
  name's first publish is checked against what the remote members stored of it and against the upstream's indexes of its own directory and
  of those the remote names, the default ones for the upload's architecture among them (Q-APK-8190), not against other directories they
  never fetched (H-4036).
- **Credentials stay out of world-readable files** on Alpine (`.netrc`, mode 0600, R-APK-021). On OpenWrt the token stands in a file
  only root reads (H-4020).
- **Untrusted input.** Packages and upstream indexes are read with bounds on members, entries and sizes, a package also on its compression
  ratio (R-APK-003, R-APK-004, R-APK-015, Q-APK-16630), and on what they decode to (Q-APK-82); an upstream's index is verified before an entry of it is read (Q-APK-81). Install scripts
  are kept to be shown as text and never run; what a package runs as root on the machine that installs it stands on its page (R-APK-11560).

## Decisions

Each question below was decided by the development agent from the listed options; the choices stand until the owner objects. Q-APK-16
is the owner's.

### Q-APK-1 · One format `apk` for Alpine and OpenWrt

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: OpenWrt 25.12 reads apk indexes and packages with apk-tools 3.0.5 [V-docker]; the word `alpine` matches two test files of the
image scanner below `internal/` and the word `apk` none [V].

| Option | For | Against |
|---|---|---|
| (a) ID `apk`, display name `Alpine (apk)`, titles "New Alpine (apk) repository", OpenWrt a client and a preset of it (chosen) | One engine for one protocol; the leg's word matches only the format's files | "apk" also names Android's packages; the display name says which |
| (b) ID `alpine`, OpenWrt inside it | The name users search for | OpenWrt users look for neither; the word matches the image scanner's test data |
| (c) Two formats `alpine` and `openwrt` | Each named for its users | The same readers, writers, keys and classes twice; a virtual cannot merge across them |

**Choice:** (a). **Applied in the spec:** R-APK-001, R-APK-020, R-APK-026.

### Q-APK-2 · A free path that ends in an architecture directory

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: apk 2.14 fetches from `<url>/<A:>/…` and apk 3.0 from `<url>/<arch>/…` or the index's `pkgname-spec` [V-doc]; Alpine's tree is
`<branch>/<repository>/<arch>/`, OpenWrt's deeper and different [V-live].

| Option | For | Against |
|---|---|---|
| (a) `<path>/<arch>/` with zero to six free directories (chosen) | Both distributions' trees; a team's own layout; the catalogue's three coordinates as the usual case | The branch is a convention, not a field (R-APK-023 reads it from the path) |
| (b) Exactly `<branch>/<repository>/<arch>/` (PKG-APK-002) | A branch for every package | OpenWrt's trees do not fit; a remote could not pass them through |
| (c) A flat repository, the architecture from each package | Nothing to lay out | No client reads it: every line appends `<arch>` |

**Choice:** (a). **Applied in the spec:** R-APK-002, R-APK-013.

### Q-APK-3 · Both indexes in every architecture directory, from one generation

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: Alpine 3.22's apk 2.14 reads only `APKINDEX.tar.gz`; Alpine's own lines are plain, so `v2`; OpenWrt's apk reads `Packages.adb`
alone in practice; apk's `master` deprecates the v2 index [V-doc, V-docker].

| Option | For | Against |
|---|---|---|
| (a) `APKINDEX.tar.gz` of the v2 packages and `Packages.adb` of all, with Alpine's `pkgname-spec`, built and published together (chosen) | Every supported client with its default line; ready when Alpine drops v2 | Two writers, two signatures per build (milliseconds) |
| (b) `APKINDEX.tar.gz` only | One writer | No OpenWrt; a deprecation warning on the next apk |
| (c) `Packages.adb` only | One writer | Alpine 3.22 and every default Alpine line fail |

**Choice:** (a). **Applied in the spec:** R-APK-006 to R-APK-008.

### Q-APK-4 · An RSA 4096 key per repository signs both indexes

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: v2 index signatures are RSA or DSA only; v3 signatures RSA or ECDSA in the released apk, Ed25519 only on `master` for packages;
an RSA-4096 `RSA256` and v3 signature are accepted by apk 2.14.13, 3.0.12 and OpenWrt's `apk-mbedtls` 3.0.5 [V-docker].

| Option | For | Against |
|---|---|---|
| (a) RSA 4096, `.SIGN.RSA256.` and SHA-512 in v3, one key per repository (chosen) | One key file for every client; Alpine's own size; SHA-1 avoided where the client allows | Larger signatures (512 bytes) |
| (b) RSA 2048 | Faster generation | Below Alpine's and OpenWrt's choices for a key that may live for years |
| (c) RSA for v2 and ECDSA P-256 for v3 | Smaller v3 signatures | Two key files to install, two rotations |
| (d) An installation-wide key store, keys assigned to repositories (PKG-APK-008) | One key for many repositories | A key reaches clients of every repository it signs; every other format's key is per repository |

**Choice:** (a). **Applied in the spec:** R-APK-007, R-APK-008, R-APK-010.

**Weighed again on 2026-12-25 (SR-121)** against the rule that Quader signs with RSA only where the ecosystem forces it: it does here. The
v2 index puts an RSA key into every Alpine repository, so (c) would not take RSA out of the repository; it would give the administrator two
keys and two rotations and the client two key files. One key signs both indexes
([H-5062](../../security/repository-signing-keys.md#h-5062--an-alpine-repositorys-v3-index-is-signed-with-its-rsa-key)).

### Q-APK-5 · The key file is `<repository key>-<8 hex digits>.rsa.pub`, below `-/keys/`

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: apk finds a v2 signature's key by its file name; a tar name holds 100 bytes; a repository key holds up to 64 characters
([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-002 [V]).

| Option | For | Against |
|---|---|---|
| (a) `<repository key>-<8 hex of the key id>.rsa.pub` (chosen) | Readable in `/etc/apk/keys/`; unique per key, so a rotation adds a file and replaces none; at most 81 characters | Two projects' repositories of the same key differ only in the digits |
| (b) `quader-<project>-<repository>.rsa.pub` | Names the project | Up to 141 characters, beyond the tar name; a rotation would replace a file still in use |
| (c) `<the key id in hex>.rsa.pub` | Short | Says nothing to a reader of the directory |

**Choice:** (a). **Applied in the spec:** R-APK-011, R-APK-012.

### Q-APK-6 · `.netrc` for Alpine, the URL for OpenWrt

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: Alpine's apk reads `.netrc` after a `401`; OpenWrt's runs `uclient-fetch`, which reads only the URL's user information
[V-doc, V-docker]. `/etc/apk/repositories` is readable by every user.

| Option | For | Against |
|---|---|---|
| (a) Alpine: `.netrc` of mode 0600; OpenWrt: the URL in a list file of mode 0600 (chosen) | The token in no world-readable file on either | Two snippets |
| (b) The URL for both (PKG-APK-013) | One snippet | The token in `/etc/apk/repositories` on Alpine |
| (c) `HTTP_AUTH` (PKG-APK-014) | No file | Every `apk` call needs the variable; OpenWrt ignores it |

**Choice:** (a). **Applied in the spec:** R-APK-021.

### Q-APK-7 · A remote passes trees through

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Indexes byte for byte, verified before they are stored; packages checked against them (chosen) | The client checks the upstream's signature itself; nothing of Quader's is signed that it did not build | A client of a remote installs the upstream's keys (the images hold them) |
| (b) A remote re-signs with a key of its own | One key for every class | A second signer of Alpine's tree; a virtual does that already |

**Choice:** (a). **Applied in the spec:** R-APK-011, R-APK-015.

### Q-APK-8 · `apk.upstreamKeys` is required; the presets carry the distributions' keys

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: Debian's `deb.upstreamKeys` is optional (debian.md R-DEB-020); a virtual signs what its members hold with its own key.

| Option | For | Against |
|---|---|---|
| (a) Required, filled by the presets (chosen) | A virtual's signature never covers an unverified index | A remote of another upstream asks for its key |
| (b) Optional, verified when set (Debian's) | No field for an unsigned upstream | A virtual would sign what nobody verified |
| (c) Never verified | Nothing to configure | The same, for every remote |

**Choice:** (a). **Applied in the spec:** R-APK-016, R-APK-017.

### Q-APK-9 · A virtual merges same-named indexes per path and signs them

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The members' files of the same path merged, first member first, signed with the virtual's key (chosen) | Clients trust one key (PKG-APK-007); OpenWrt's `packages.adb` and Alpine's two indexes each merge as they are | A member that has only one of the two index files appears only in that one |
| (b) Converted: every member's entries into both of the virtual's files | Every entry in both | A v3 package cannot stand in a v2 index; OpenWrt's directories have no `pkgname-spec` to convert to |
| (c) The first member's file, re-signed | Simple | No merge: a local and a remote of the same directory hide each other |

**Choice:** (a). **Applied in the spec:** R-APK-018, R-APK-019.

### Q-APK-10 · A package once per directory; the same bytes again answer `200`

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Once; the same SHA-256 again is `200`, other bytes `409` (chosen) | A client's cached index never names a package whose bytes changed; a retried upload succeeds | A rebuilt package needs a new `-r<n>`, which is Alpine's rule anyway |
| (b) Overwrite | A fix without a new release | A client that read the old index fails with an identity mismatch until its next update |

**Choice:** (a). **Applied in the spec:** R-APK-013, R-APK-014.

### Q-APK-11 · Advisories by the branch in the path, the origin and apk's order

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: OSV's Alpine entries name a release `Alpine:v3.N` and a source package [V-live]; Debian's key is `<codename>/<source>` (R-VULN-009).

| Option | For | Against |
|---|---|---|
| (a) The first directory `v<major>.<minor>` of the path, the origin, key `<branch>/<origin>` (chosen) | Alpine's tree and the snippet's lines name the branch; no field to fill | `edge`, `latest-stable` and own layouts are not matched (H-4021) |
| (b) A repository setting `apk.branch` | Any layout | One more field; a remote of the whole mirror holds every branch |
| (c) Every branch's records | Something always matches | Findings of other releases' versions: false positives |

**Choice:** (a). **Applied in the spec:** R-APK-023.

### Q-APK-12 · A v2 package's signature is detected as `apk-rsa`; Alpine's keys ship as an anchor

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: apk checks a package's own signature only when the package is added by its file name [V-doc]; Alpine signs every package with
the keys of its images [V-live]. R-SIG-002 asks every format to declare what its ecosystem knows as a signature.

| Option | For | Against |
|---|---|---|
| (a) Scheme `apk-rsa`, role `publisher`, `public-key` anchors; shipped anchor `alpine-keys` (chosen) | Alpine's packages read verified; the signature gate works for Alpine | One more scheme (about a day) |
| (b) Declared as "the index is signed, the package is not", as Debian | No scheme | False: the package carries a signature; the gate would refuse every Alpine package |
| (c) Detected without a shipped anchor | Smaller | Every Alpine package reads "signer not trusted" until an administrator pastes 18 keys |

**Choice:** (a). **Applied in the spec:** R-APK-024.

### Q-APK-13 · Readers and writers of Quader's own, from the documented formats

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: apk-tools is GPL-2.0-only [V-doc]; Quader is Apache-2.0 ([LICENSE](../../../LICENSE) [V]). The formats are described in
`apk-v2(5)`, `apk-v3(5)` and `apk-package(5)`.

| Option | For | Against |
|---|---|---|
| (a) Go packages of the format's own (gzip, tar, ADB, RSA from the standard library), written from the manual pages and held to apk-tools' output by goldens (chosen) | Bounded readers of Quader's convention; no new module; no GPL code | The writers are Quader's to keep right; the e2e cases prove them |
| (b) A Go module of another project for the formats [I] | Less code | A dependency for two small formats, its own bounds, a license and a version to keep [not verified] |
| (c) Port apk-tools' C code | Byte-exact | GPL-2.0 code in an Apache-2.0 product |

**Choice:** (a). **Applied in the spec:** R-APK-003 to R-APK-008.

### Q-APK-14 · Errors as problem details; apk prints only the status

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Problem details (`catalog.ShapeProblem`), as Debian's, for curl and the screens (chosen) | One shape a person reads; apk shows the status either way | — |
| (b) `text` | A line for a reader of a body | apk reads no body [V-docker] |

**Choice:** (a). **Applied in the spec:** R-APK-001, R-APK-020.

### Q-APK-15 · One e2e set `apk` of five cases on three client images

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: the brief named the set `e2e (alpine)`; every leg is named by its format's ID (`e2e-legs.sh` `FORMATS` [V]).

| Option | For | Against |
|---|---|---|
| (a) The set `apk`: Alpine 3.25 twice (v2 and v3 lines), Alpine 3.22, a `401`, OpenWrt 25.12 (chosen) | One case per client behaviour: two apk generations, two index formats, two credential paths | Three images of 8.5 to 11.4 MB to load |
| (b) Alpine 3.25 only | One image | apk 2.14's reader and OpenWrt's mbedtls and wget paths untested |
| (c) Every supported Alpine release | Every apk build | Alpine 3.23 and 3.24 share 3.0.9's code paths with 3.0.12 [I] |

**Choice:** (a). **Applied in the spec:** R-APK-020, R-APK-026.

### Q-APK-16 · OpenWrt is served in this phase

Status: **Decided by the owner on 2026-12-17**: "Ja, OpenWrt nehmen wir mit rein".

Context: the owner replaced opkg because OpenWrt moved to apk. What Alpine needs already covers most of OpenWrt: `Packages.adb`, v3
packages, deep paths. What OpenWrt adds: an ECDSA P-256 key in the remote's verification, the preset with OpenWrt's keys, the snippet with
the token in the URL, and one e2e case with an 11.4 MB image: about 1.5 builder-days [I].

| Option | For | Against |
|---|---|---|
| (a) Alpine only | 1.5 days less | OpenWrt's users, the reason opkg was dropped, get nothing; the ADB code is built anyway |
| (b) Alpine and OpenWrt in the format `apk` (chosen) | Both distributions for 1.5 days more | One more image in the leg (about 15 s) |
| (c) OpenWrt's remote only | Less | A local of a team's own OpenWrt packages is where a repository manager helps most |

**Choice:** (b). **Applied in the spec:** R-APK-015, R-APK-017, R-APK-020, R-APK-021.

### Q-APK-17 · Presets: Alpine Linux at `cdn.alpinelinux.org`, OpenWrt at `downloads.openwrt.org`

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `https://cdn.alpinelinux.org/` (default) and `https://downloads.openwrt.org/` (chosen) | The host Alpine 3.25's own lines use; the same tree as `dl-cdn` [V-live] | — |
| (b) `https://dl-cdn.alpinelinux.org/alpine/` | The older images' host | Alpine's newest image moved off it |
| (c) One preset per branch | A branch in the URL | A preset per release, aging every six months |

**Choice:** (a). **Applied in the spec:** R-APK-017.

### Q-APK-18 · Indexes fresh for 600 s, an absence remembered 300 s

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: Alpine's CDN sends no `Cache-Control` [V-live]; Debian's indexes use 600 and 300 ([format.go](../../../internal/formats/deb/format.go) [V]).

| Option | For | Against |
|---|---|---|
| (a) 600 and 300 (chosen) | A security fix reaches clients within ten minutes; one request per index and directory per ten minutes | — |
| (b) 3,600 | Fewer upstream requests | A fix an hour late |

**Choice:** (a). **Applied in the spec:** R-APK-001.

### Q-APK-19 · An array is read under the object's tag too

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: OpenWrt's `464xlat-13.apk` tags the arrays of its package info as objects (`0xe`) where `apk-v3(5)` names an array (`0xd`)
[V-live]; both are a count followed by that many slots.

| Option | For | Against |
|---|---|---|
| (a) Where the schema expects an array, a value tagged as an array or as an object is read as the array (chosen) | OpenWrt's packages read; the slots are read the same either way | A file tagged against the manual page reads |
| (b) Only the array's tag | The manual page's letter | Every OpenWrt package is refused |
| (c) The object's tag only for OpenWrt | Strict for Alpine | A package's bytes do not say which distribution built it |

**Choice:** (a). **Applied in the spec:** R-APK-004.

### Q-APK-20 · One entry outside the grammar refuses the whole index

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below. **Superseded** on 2026-12-26 by Q-APK-8170: such
an entry costs only itself.

Context: the index readers check every entry against R-APK-005 and its identity. A remote passes an index through byte for byte (Q-APK-7).

| Option | For | Against |
|---|---|---|
| (a) The whole index is refused (chosen) | What a remote passes through names nothing it could not keep; Alpine's v3.25 `main/x86_64` (6,101 and 6,118 entries) and OpenWrt's 25.12.6 `base` (743) read whole [V-live] | One bad entry costs the directory |
| (b) The entry is skipped and counted | The other packages stay | The index passed through still names it; a client fetches a package Quader refuses |
| (c) Entries read without the grammar | Nothing refused | A version the order cannot place, a name a path cannot hold |

**Choice:** (a). **Applied in the spec:** R-APK-007, R-APK-008.

### Q-APK-21 · `S:` and `I:` are written always

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: `apk index` of apk-tools 2.14.13 and 3.0.12 writes `I:0` for a package whose installed size is 0, byte-identically, and
`apk mkndx` writes `installed-size: 0` [V-docker]; R-APK-007 had said each line only when the package has a value.

| Option | For | Against |
|---|---|---|
| (a) `S:` and `I:` always, and in `Packages.adb` `file-size` and `installed-size` (chosen) | The v2 index equals `apk index`'s byte for byte (R-APK-007's golden); the v3 index writes what `apk mkndx` writes | — |
| (b) Only when not 0 | The sentence as it stood | Differs from apk's own index in a line no client needs |

**Choice:** (a). **Applied in the spec:** R-APK-007, R-APK-008.

### Q-APK-22 · A refused index answers `content_refused`, a refused package `apk_package_invalid`

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: a package comes from an upload (R-APK-013) or a remote; an index only from an upstream, read by a remote (R-APK-015). A bound
crossed answers `413` either way (`untrusted`, R-ARCH-028).

| Option | For | Against |
|---|---|---|
| (a) The format's code `apk_package_invalid` for a package, the platform's `content_refused` for an index (chosen) | The person who uploads reads what an apk package must be; the remote maps an upstream's refusal itself | Two codes for one format |
| (b) A second code `apk_index_invalid` | One code per kind | A code no client's own request produces |
| (c) `apk_package_invalid` for both | One code | The message would call an index a package |

**Choice:** (a). **Applied in the spec:** R-APK-003, R-APK-004, R-APK-007, R-APK-008.

### Q-APK-23 · RSA and ECDSA P-256 keys only

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: Alpine signs with RSA 4096 keys, OpenWrt 25.12 with an ECDSA P-256 key [V-live]; OpenWrt is served (Q-APK-16). The key id is
computed from the key's bytes (R-APK-008), differently per kind.

| Option | For | Against |
|---|---|---|
| (a) RSA and ECDSA P-256; another key has no key id and verifies nothing (chosen) | Both distributions' key kinds, each held to a real index (OpenWrt's key id) and to `apk mkndx`'s output | An upstream with another key kind is refused (H-4030) |
| (b) Every curve of `crypto/ecdsa` and Ed25519 | Broader | Key ids of kinds no known upstream uses, held to nothing apk wrote |

**Choice:** (a). **Applied in the spec:** R-APK-008, R-APK-016.

### Q-APK-24 · Unknown letters of a v2 index entry are ignored, a letter twice is refused

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: Alpine's v3.25 index uses only the 17 letters of R-APK-007 [V-live]; an index of another writer may carry others.

| Option | For | Against |
|---|---|---|
| (a) Unknown letters ignored, a letter twice refused (chosen) | A newer writer's field does not cost the package; two readers never disagree about which value counts | An unknown field is lost |
| (b) Unknown letters refused | Strict | A remote stops at the first new field |
| (c) Unknown letters kept | Nothing lost | Nothing reads them |

**Choice:** (a). **Applied in the spec:** R-APK-007. *Amended on 2026-12-23 (package SRF-APKIDX-1): the letters of a list, `D:`, `p:` and
`i:`, may stand on several lines, which are one list.* Alpine's v3.25 `community/x86_64` splits a list of more than 32 KiB that way (`p:` of
`ocaml-compiler-libs` on two lines, of `rocq` on three), and apk 3.0.12 lists all 532 and 1,184 provides of the two [V-docker]. Until then a
remote refused that whole index.

### Q-APK-25 · A package's row reaches its repository through its item

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: the table `apk_packages` holds one row per stored `.apk` (R-APK-013); a row lives exactly as long as its item, which the trash can,
the purge and a repository's deletion remove ([storage.md](../storage.md) R-STOR-022).

| Option | For | Against |
|---|---|---|
| (a) The row's key is the item, `ON DELETE CASCADE`; `repo_id` a plain column for the per-directory reads (chosen) | The item's removal takes the row in the same statement; no purge step of the format's own; a repository's deletion needs no statement of the format | The repository is not a foreign key of the row |
| (b) A foreign key to the repository besides the item | The repository named twice by the schema | A second cascade path, and a purge statement the format must keep in step |

**Choice:** (a). **Applied in the spec:** R-APK-013, R-APK-014.

### Q-APK-26 · One version across directories, one file per directory

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: Alpine places a `noarch` package in each architecture directory, and a branch's package may also stand in another branch
(R-APK-013); the platform's version screens list a package's versions with their files.

| Option | For | Against |
|---|---|---|
| (a) The first file of a name and version makes the version, every later directory's file joins it; the directory and the architecture are properties of the file (chosen) | One row of the version list per version, as Debian's architectures; a fetch of any file is a fetch of the version (R-API-079) | The version's metadata is the first file's |
| (b) A version per directory | Each directory's file on its own | The same version listed once per architecture and branch |

**Choice:** (a). **Applied in the spec:** R-APK-013, R-API-079's row.

### Q-APK-27 · No copy of a package until the indexes exist

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: the platform's copy between repositories needs a format's copier; an apk package's copy has to come with the indexes of the target
directory, which APK-3 builds.

| Option | For | Against |
|---|---|---|
| (a) The format refuses a copy with its reason until APK-3 (chosen) | No package that no index of the target lists | No copy for the time between the packages |
| (b) A copy of the item and the row now | Available at once | A copied package no client finds until APK-3, and a copier written twice |

**Choice:** (a). **Applied in the spec:** R-APK-001.

### Q-APK-28 · No apk version is a prerelease

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: apk's order has suffixes `_alpha`, `_beta`, `_pre` and `_rc` below the release (R-APK-005), but apk installs whichever version the
index lists highest; it has no notion of a prerelease that a client skips.

| Option | For | Against |
|---|---|---|
| (a) `Prerelease` is false for every version (chosen) | The screens and the cleanup treat versions as apk does | A `_rc` is not marked |
| (b) The four suffixes mark a prerelease | Marked on the screens | A setting that changes nothing a client installs |

**Choice:** (a). **Applied in the spec:** R-APK-005.

### Q-APK-29 · Exposure by name until the indexes filter versions

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below. **Superseded** on 2026-12-18 by Q-APK-76:
the indexes an endpoint serves are cut by version, so rules narrow versions and ranges.

Context: an exposure rule by version or range filters a format's listings; apk's only listing is its index (R-APK-006), which APK-3
builds. The format contract's kit holds a format that offers versions to filter a listing by them.

| Option | For | Against |
|---|---|---|
| (a) Rules by name only until APK-3, which offers versions and ranges when the index filters them (chosen) | A rule never claims more than the endpoint does | Version rules wait for APK-3 |
| (b) Versions and ranges now | The full set at once | A rule by version that filters nothing a client reads |

**Choice:** (a). The ranges of apk's order are built and tested already (`exposure.go`). **Applied in the spec:** R-APK-025 (until
Q-APK-76).

### Q-APK-30 · A row per architecture directory carries its index's sequences

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: the shared index frame needs a unit with `change_seq`, `built_seq` and a state per unit (R-REPO-081, Q-REPO-657); apk's unit is
the architecture directory (R-APK-009), whose packages are rows of `apk_packages`.

| Option | For | Against |
|---|---|---|
| (a) A table `apk_index_dirs`, one row per directory that holds or held a package, made by the first package's raise (chosen) | The frame's queries as Debian's suites have them; the index state reads one row per unit; a key change raises every row in one statement | A row to drop when the directory empties (the build does it) |
| (b) The sequences on the packages' rows | No second table | A unit's numbers spread over its rows; a directory without packages has nowhere to record that its indexes were dropped |

**Choice:** (a). **Applied in the spec:** R-APK-009.

### Q-APK-31 · An index is described by the repository and the path, always

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: both indexes carry a description that `apk update` prints per repository line [V-doc]; R-APK-007 allowed the repository's own
description or `<project>/<repository> <path>`.

| Option | For | Against |
|---|---|---|
| (a) Always `<project>/<repository> <path>`, the path the directories above the architecture (chosen) | `apk update` tells two lines of one repository apart; no text a person wrote reaches every client | A repository's description is not shown |
| (b) The repository's description when it has one | The owner's words | Every line of the repository prints the same text; a description changes every index |

**Choice:** (a). **Applied in the spec:** R-APK-007, R-APK-008.

### Q-APK-32 · A directory of v3 packages only keeps an empty, signed v2 index

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: Alpine 3.22 to 3.25 read `APKINDEX.tar.gz` by default (R-APK-006); a directory may hold v3 packages only.

| Option | For | Against |
|---|---|---|
| (a) Both files in every directory with a package; the v2 index lists nothing when no v2 package is there (chosen) | A plain line reads an empty directory instead of failing with `404`; one rule for the pair | A file that lists nothing |
| (b) No `APKINDEX.tar.gz` without a v2 package | No empty file | `apk update` fails for a plain line, and the pair is published in two shapes |

**Choice:** (a). **Applied in the spec:** R-APK-006.

### Q-APK-33 · The published pair is dated by the database, a second after the previous

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: apk asks with `If-Modified-Since` [V-doc], which compares whole seconds; two builds in one second, or replicas whose clocks
differ, could date a new pair at or before the previous.

| Option | For | Against |
|---|---|---|
| (a) The database's time to the second, at least one second after the directory's previous pair (chosen) | One clock for every replica; a new pair is never older for a client that holds the previous | A pair may be dated a second ahead of the clock |
| (b) The replica's clock | No read | Replicas disagree; a pair can go backwards |

**Choice:** (a). **Applied in the spec:** R-APK-009.

### Q-APK-34 · An import the key kind refuses is the custody's 422

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: R-APK-010 named `422 invalid_value` for a refused import; the custody answers every kind's refusal with `422
signing_key_unsupported` and a sentence of the reason (R-REPO-080), which the screen already explains.

| Option | For | Against |
|---|---|---|
| (a) The custody's `signing_key_unsupported` (chosen) | One code for every format's refusal; the screen's sentence for it applies | The page's earlier code changes |
| (b) `invalid_value` for apk | As first written | A code per kind for the same refusal |

**Choice:** (a). **Applied in the spec:** R-APK-010.

### Q-APK-35 · A key file carries no Content-Disposition

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: R-APK-011 asked for `Content-Disposition: attachment` on a key file; the platform's content wrapper gives that header to stored
downloads only and removes it from every answer Quader computes (R-ARCH-007).

| Option | For | Against |
|---|---|---|
| (a) The platform's rule: no `Content-Disposition` on a computed answer (chosen) | One header policy for every route; apk and `curl -o` name the file themselves | A browser saves the file under the URL's last segment, which is the key file's name anyway |
| (b) The key routes as downloads | The header | A key file treated as stored content by the admission and the download statistics |

**Choice:** (a). **Applied in the spec:** R-APK-011.

### Q-APK-36 · A fetched package gets its row and its version as an upload's

Status: **Decided by the development agent** on 2026-12-17 (package APK-4) — selected from the options below; it stands until the owner objects.

Context: the view, the version list and the exposure read `apk_packages` and the package's versions (R-APK-022, Q-APK-25); a remote's
own rows are per index entry.

| Option | For | Against |
|---|---|---|
| (a) The fill's commit writes the row and the version, as an upload's, without a claim and without a mark of the directory (chosen) | The screens, the cleanup and the exposure read one table for both classes | A row per stored file beside the entry rows |
| (b) The screens read the entry rows of a remote | No second row | Every reader of `apk_packages` learns a second source |

**Choice:** (a). **Applied in the spec:** R-APK-015. *Narrowed on 2026-12-26 by [Q-APK-16631](#q-apk-16631--a-fetched-package-an-upload-would-refuse-for-its-entry-is-served-and-marked-and-its-texts-are-not-kept):* the row of
a package an upload would refuse for its entry holds what names the file.

### Q-APK-37 · A change of the keys verifies the stored indexes again

Status: **Decided by the development agent** on 2026-12-17 (package APK-4) — selected from the options below; it stands until the owner objects.

Context: R-APK-016 asked that a change of `apk.upstreamKeys` expire every stored index. The shared cache has no hook of a settings change,
and a key added beside the old ones should not cost a fetch.

| Option | For | Against |
|---|---|---|
| (a) The index's record names the SHA-256 of its bytes and of the keys that verified them; an index served under other keys is verified again with the keys in force, and its record takes them (chosen) | No shared code changes; an added key costs a check of the signature (Q-APK-81) and no fetch; a removed key takes effect at the next request | A stored index the new keys do not verify needs a rule of its own (Q-APK-22661) |
| (b) The update expires the remote's indexes in the cache | A fresh fetch at once | A hook of the repository service into the remote cache for one format |

**Choice:** (a). **Applied in the spec:** R-APK-016.

### Q-APK-38 · A package no row names makes the remote read its directory's indexes

Status: **Decided by the development agent** on 2026-12-17 (package APK-4) — selected from the options below; it stands until the owner objects.

Context: apk reads the index before a package, but a client with a stale index, or a probe, asks for a package the remote has no row of.

| Option | For | Against |
|---|---|---|
| (a) `APKINDEX.tar.gz` of the directory is read through the cache, then `Packages.adb`, and the rows are read again; a package neither lists is `404` (chosen) | The identity check always has the verified entry; a directory of v3 packages only is served too | A first package request may cost two index fetches |
| (b) `404` until a client read the index | No fetch on a package request | A probe and a client with an older index fail |

**Choice:** (a). OpenWrt's `packages.adb` is read third (Q-APK-52). **Applied in the spec:** R-APK-015.

### Q-APK-39 · The upstream keys take RSA and ECDSA P-256 from the start

Status: **Decided by the development agent** on 2026-12-17 (package APK-4) — selected from the options below; it stands until the owner objects.

Context: R-APK-016 named ECDSA P-256 or P-384; Q-APK-23 verifies RSA and P-256 only; the plan had ECDSA join with OpenWrt (APK-9).

| Option | For | Against |
|---|---|---|
| (a) RSA of 2048 bits or more and ECDSA P-256 now; P-384 refused on save (chosen) | The keys a save takes are exactly those the index check verifies; the v3 reader verifies P-256 already | ECDSA is accepted before an upstream that uses it is a preset |
| (b) RSA only until APK-9 | The plan's order | A key a v3 index check verifies would be refused on save |

**Choice:** (a). **Applied in the spec:** R-APK-016.

### Q-APK-40 · A remote serves no key files

Status: **Decided by the development agent** on 2026-12-17 (package APK-4) — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `-/keys/` of a remote answers `404` (chosen) | A remote's client trusts the upstream's keys, which the distribution's image holds (Q-APK-7) | A setup that copies a key from Quader finds none for a remote |
| (b) The remote serves `apk.upstreamKeys` as key files | One address for every class | Quader would hand out keys it did not make, under names it invents |

**Choice:** (a). **Applied in the spec:** R-APK-015.

### Q-APK-41 · A mirror reads the directories `apk.mirror.directories` names

Status: **Decided by the development agent** on 2026-12-17 (package APK-4) — selected from the options below; it stands until the owner objects.

Context: an apk tree lists neither its directories nor its changes; include patterns name packages, not directories (R-REPO-050).

| Option | For | Against |
|---|---|---|
| (a) A setting of the format, `apk.mirror.directories` (at most 64 paths), whose indexes the method `listing` reads; without it only `names` (chosen) | A mirror of a whole directory is one line; the bound of R-REPO-052 still applies | A setting beside the include patterns, in the advanced settings |
| (b) Only `names`: the exact names of the include patterns | No setting | A mirror of `main/x86_64` would list 6,118 names by hand |
| (c) Crawl the tree for directories | No setting | A tree has no listing; Alpine's CDN answers none |

**Choice:** (a). The lookup and the comparison of a name's first publish read a list of their own, `apk.directories`
(Q-APK-108070), of which each of these directories is one. What counts as a directory: Q-APK-8260. **Applied in the spec:** R-APK-017.

### Q-APK-42 · An index that does not parse answers `upstream_error`

Status: **Decided by the development agent** on 2026-12-17 (package APK-4) — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `502 upstream_error` with the reader's reason, the stored copy served until it expires (chosen) | The upstream sent something broken; the code every format uses for that | No apk code to filter on |
| (b) A code of apk's own | Filterable | One more code for the same failure class |

**Choice:** (a). **Applied in the spec:** R-APK-015. *Narrowed on 2026-12-23 by Q-APK-81:* it is the answer for a file that is no index and
for a verified index of which no entry reads (Q-APK-8170). An index no key verifies answers `apk_upstream_signature_invalid`, whatever its entries hold.

### Q-APK-43 · The upstream catalogue reads the stored indexes

Status: **Decided by the development agent** on 2026-12-17 (package APK-4) — selected from the options below; it stands until the owner objects.

Context: the format contract asks every remote with package names for a catalogue (remote-curation.md R-CUR-007); the plan named none.
An apk upstream has no search and no package documents.

| Option | For | Against |
|---|---|---|
| (a) Lookup and search over the rows of the stored indexes and those of `apk.directories`, hint `apkIndex`, no levels (chosen) | No request the upstream does not answer anyway; the words of a name find a package | Finds only what a client or the mirror made the remote read |
| (b) Levels of directories, read on demand | Browsable | A tree lists no directories (Q-APK-41) |

**Choice:** (a). **Applied in the spec:** R-APK-017. Its "no levels" is revised by Q-APK-77.

The hint `apkIndex` is an addition to the format contract: [ADR-697](../../decisions.md#adr-697--the-upstream-search-of-an-apk-remote-has-a-hint-of-its-own).

### Q-APK-44 · The connection test reads the probe's index within bounds of its own

Status: **Decided by the development agent** on 2026-12-17 (package APK-4) — selected from the options below; it stands until the owner objects.

Context: a test runs while an administrator waits for it; a fill reads up to `MaxDocumentBytes` (64 MiB) and 64 MiB uncompressed (R-APK-015).

| Option | For | Against |
|---|---|---|
| (a) At most 16 MiB of the answer and 64 MiB uncompressed (chosen) | Alpine's `v3.25/community/x86_64/APKINDEX.tar.gz` is 2,513,441 bytes [V-live]; an administrator's test of a hostile address stays small | An upstream with a larger index fails the stage with `response_too_large` though its fills would pass |
| (b) The fill's bounds | One bound | 64 MiB held and 64 MiB decompressed per test |

**Choice:** (a). What a test holds within these bounds is charged to the replica's memory guard
([Q-REPO-69060](../repositories-and-proxy.md#q-repo-69060--what-a-connection-test-holds-is-charged-to-the-replicas-memory-guard)).
**Applied in the spec:** R-APK-017.

### Q-APK-45 · A virtual merges on a request and keeps the merge in the replica's rendition cache, keyed by its inputs

Status: **Decided by the development agent** on 2026-12-17 (package APK-5) — selected from the options below; it stands until the owner objects.

Context: R-APK-018 named a generated item keyed by its inputs, built by the platform's frame. The shared frame of the index builds
(`indexjob`) builds a local's directories from its rows; a remote member's index changes when a request after its period fetches it, which
no job is told of, and what a member contributes depends on the caller (R-AUTHZ-008, R-AUTHZ-009).

| Option | For | Against |
|---|---|---|
| (a) Merged on a request, kept in the replica's rendition cache under a key of every input and the claims' answers (chosen) | Follows a remote member's fetch at once; nothing stored to drop when a member changes; RSA PKCS#1 v1.5 signatures are deterministic, so every replica writes the same bytes and ETag | Each replica merges once per change; the first request after a change waits for the merge |
| (b) A generated item per virtual repository and directory, rebuilt by a job when an input changes | Served like a local's file | A remote's fetch would have to enqueue the builds of every virtual repository over it; a caller who may not fill or read a member needs another merge, which one stored file cannot be |
| (c) Merged on every request, nothing kept | Simplest | A merge and two RSA signatures per `apk update` |

**Choice:** (a). **Applied in the spec:** R-APK-018.

### Q-APK-46 · One member per name and version across both index files

Status: **Decided by the development agent** on 2026-12-17 (package APK-5) — selected from the options below; it stands until the owner objects.

Context: a package file's path names its name and version, not the index a client read it from.

| Option | For | Against |
|---|---|---|
| (a) The directory's `APKINDEX.tar.gz` and `Packages.adb` decided together: the first member that lists the name and version in either (chosen) | A package path has one member, whose identity both files name | A member that lists a package in `Packages.adb` alone hides a later member's v2 entry of it from apk 2.14 |
| (b) Each file merged on its own | Every file lists what its members list | One path can have two owners with different identities; the package's answer would depend on which file the client read |

**Choice:** (a). **Applied in the spec:** R-APK-018.

### Q-APK-47 · A merged index is dated when it is made, a second after the previous one it replaced

Status: **Decided by the development agent** on 2026-12-17 (package APK-5) — selected from the options below; it stands until the owner objects.

Context: apk asks with `If-Modified-Since` in whole seconds (Q-APK-33); a merge changes when a member's file, a claim, a pin rule, a pattern,
a delivery rule or a key changes, and only the first of these has a time of its own.

| Option | For | Against |
|---|---|---|
| (a) The second the replica made it, at least a second after the previous merge of the same files on the replica when the bytes differ; the same bytes keep their date (chosen) | Every change this replica serves is newer for a client; a merge made again with the same bytes is not | Another replica dates by its own clock (ended by Q-APK-45390) |
| (b) The newest `Last-Modified` of the members' files | One date for every replica | A claim, a rule or a key that changes the merge leaves the date, and apk keeps its old index |
| (c) No `Last-Modified` | Never a wrong `304` | apk downloads the whole index on every update |

**Choice:** (a), amended by [Q-APK-45390](#q-apk-45390--one-table-dates-the-merged-and-the-cut-indexes-for-every-replica): the date is the
database's, not the replica's. **Applied in the spec:** R-APK-018.

### Q-APK-48 · A virtual repository serves no `.adb.asc`

Status: **Decided by the development agent** on 2026-12-17 (package APK-5) — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `404` (chosen) | A member's detached signature signs the member's file, not the merge; apk does not read it (R-APK-015) | A tool that reads it finds none through a virtual repository |
| (b) The first member's passed through | One request | A signature of other bytes than those served |

**Choice:** (a). **Applied in the spec:** R-APK-018.

### Q-APK-49 · For a caller who may not fill a remote member, its part lists what it stored

Status: **Decided by the development agent** on 2026-12-17 (package APK-5) — selected from the options below; it stands until the owner objects.

Context: a caller without the right to fill a remote reads it from its cache alone (R-AUTHZ-008).

| Option | For | Against |
|---|---|---|
| (a) Only the packages the member stored with the identity its index names (chosen) | The index lists nothing the caller's download of then fails | A read of the member's stored packages of the directory per merge |
| (b) The member's whole stored index | No read | `apk update` lists packages whose download answers `404`, and `apk add` fails part of the way through |

**Choice:** (a). **Applied in the spec:** R-APK-018.

### Q-APK-50 · The shadowing check of a first publish reads what a remote member stored

Status: **Decided by the development agent** on 2026-12-17 (package APK-5) — selected from the options below; it stands until the owner objects.

Context: the check of R-REPO-048 asks a remote member whether it serves a name, through a package document or, where the format has
none, its `NameServer`. apk has neither a document per package nor a list of a tree's directories. Without a `NameServer` the platform
skipped the check and then refused the publish's commit: every first publish to a local member of a virtual repository with a remote
member answered `503 shadow_check_unavailable` (found by `apkvirtual`).

| Option | For | Against |
|---|---|---|
| (a) The rows of the member's stored indexes in any directory and its stored packages; the answer is always known (chosen) | No upstream request and no wait; what the virtual repository would list of the remote is what decides | A directory the remote never fetched is not asked (H-4036) |
| (b) The upstream's index of the publish's own directory, fetched for the check | Asks where the name would be listed | The remote's tree need not have the directory; a fetch per first publish |

**Choice:** (a), amended by [Q-APK-53340](#q-apk-53340--a-first-publish-asks-the-upstream-for-its-directorys-index-where-the-remote-stored-none).
**Applied in the spec:** R-APK-019.

### Q-APK-51 · A remote holds a fetched package to its file name and its index, not to its directory's name

Status: **Decided by the development agent** on 2026-12-17 (package APK-9) — selected from the options below; it stands until the owner objects.

Context: a remote held a fetched package's architecture to its directory's last name, as an upload is (R-APK-013). OpenWrt's directories
end in a feed (`base`), `packages` or a kernel's `kmods/<version>` [V-live], so every OpenWrt package was refused with
`apk_identity_mismatch`; `apk_packages` holds a row's architecture to the package's or `noarch`.

| Option | For | Against |
|---|---|---|
| (a) The file name and the identity a row of the directory's indexes names; the row and `apk.arch` name the directory's name when the package is built for it or for `noarch`, else the package's own architecture (chosen) | The identity is what apk checks; Alpine's rows stay as they were; no migration | A `noarch` package of an OpenWrt feed is recorded under the feed's name (changed by Q-APK-37452) |
| (b) The package's own architecture always | One rule | Alpine's `noarch` package of two architecture directories gets the same `apk.arch` and `apk.path` twice |
| (c) Lift the table's check for a remote's rows | The directory's name always | A migration; a row whose architecture is no architecture |

**Choice:** (a), amended by [Q-APK-37452](#q-apk-37452--a-noarch-package-of-a-feed-is-recorded-as-noarch). **Applied in the spec:** R-APK-015.

### Q-APK-52 · A package no row names is looked up in `packages.adb` third

Status: **Decided by the development agent** on 2026-12-17 (package APK-9) — selected from the options below; it stands until the owner objects.

Context: OpenWrt's feeds have one index, `packages.adb`; `APKINDEX.tar.gz` and `Packages.adb` answer `404` there [V-live]. A client reads
the index before its packages, so the lookup of Q-APK-38 runs for a package asked first or for one newer than the stored index.

| Option | For | Against |
|---|---|---|
| (a) `APKINDEX.tar.gz`, `Packages.adb`, then `packages.adb` (chosen) | An Alpine package its index lists is found as before; OpenWrt's cost two `404`s, remembered 300 s | Two requests more for OpenWrt's first lookup of a directory; one `404` more for an Alpine package no index lists and for each directory a mirror reads |
| (b) `packages.adb` first | OpenWrt's lookup is one request | A `404` more for every Alpine lookup, the default preset's |
| (c) The order by the remote's URL | One request for both | A rule bound to two hosts; a mirror of OpenWrt elsewhere takes the long way anyway |

**Choice:** (a). **Applied in the spec:** R-APK-015.

### Q-APK-53 · The preset `openwrt` probes a release's index

Status: **Decided by the development agent** on 2026-12-17 (package APK-9) — selected from the options below; it stands until the owner objects.

Context: the format's probe `latest-stable/main/x86_64/APKINDEX.tar.gz` is Alpine's; OpenWrt answers it `404`. A preset may name its own
probe (R-REPO-062).

| Option | For | Against |
|---|---|---|
| (a) `releases/25.12.6/packages/x86_64/base/packages.adb`: 110,925 bytes, signed by `openwrt-25.12.pem` [V-live] (chosen) | A file that never changes and a key the preset carries | Ages when OpenWrt moves old releases elsewhere; then a release of Quader changes the path |
| (b) `snapshots/packages/x86_64/base/packages.adb` | Always there | Changes every day; signed by the snapshots' key alone |

**Choice:** (a). **Applied in the spec:** R-APK-017.

### Q-APK-56 · An origin is a keyword of the search, a description a text

Status: **Decided by the development agent** on 2026-12-17 (package APK-8) — selected from the options below; it stands until the owner objects.

Context: the search of the screens (R-API-029) asks a format for the versions a keyword or a text finds beyond their names. An apk package
names its source package (`origin`) and a one-line description (R-APK-003); both are columns of `apk_packages`.

| Option | For | Against |
|---|---|---|
| (a) The keyword matches the origin exactly, the text a word of the description, case folded (chosen) | `keyword=jpeg` finds every package built from `jpeg`, as Debian's source does; one query of the rows | A word of the URL or the maintainer is not found |
| (b) The text also matches maintainer and URL | More is found | A maintainer's name finds a whole distribution |
| (c) Only names | Nothing to build | PKG-APK-005 asks for the properties |

**Choice:** (a). **Applied in the spec:** R-APK-022.

### Q-APK-57 · The version page shows the relations as written, with no "Used by" and no version line

Status: **Decided by the development agent** on 2026-12-17 (package APK-8) — selected from the options below; it stands until the owner objects.

Context: an apk dependency names a package, a shared object (`so:libssl.so.3`) or a command (`cmd:jq`), with an optional constraint, or
a conflict (`!name`); any package of any repository may provide a shared object or a command. An apk version's leading numbers are the
upstream's free text (`tzdata-2024a-r0`, a date), as Debian's are.

| Option | For | Against |
|---|---|---|
| (a) The relations as written, grouped (Depends, Provides, Install if, Replaces), none linked, `!` marked as a conflict; no "Used by" and no version line for the cleanup rules (chosen) | Says what apk reads; no link that points at the wrong provider | A name held in the same repository is not a link |
| (b) Names held in the repository linked, "Used by" over names and provides | A step to a dependency | A link to one provider among many; a shared object's provider is a guess |
| (c) A version line from the leading numbers | Cleanup rules by major and minor | `2024a` and dates give lines that mean nothing |

**Choice:** (a). **Applied in the spec:** R-APK-022.

### Q-APK-58 · apk's mark is Quader's own box with a lower-case `a`

Status: **Decided by the development agent** on 2026-12-17 (package APK-8) — selected from the options below; it stands until the owner objects.

Context: a format whose owner's logo is not cleared shows Quader's own icon, a box with the format's letter (Q-UI-225). No permission for
Alpine Linux's or OpenWrt's logo is recorded and neither lies in `web/public/formats/`; Ansible's icon shows `A`.

| Option | For | Against |
|---|---|---|
| (a) Quader's box with `a`, marked pending (chosen) | apk writes its name in lower case, as npm's `n`; not Ansible's `A` | No distribution's look |
| (b) Alpine Linux's logo | Recognised | Not cleared; OpenWrt's users would not see theirs |
| (c) Quader's box with `A` | Was APK-2's | Ansible's icon twice |

**Choice:** (a). **Applied in the spec:** R-APK-022.

### Q-APK-59 · The setup names the host's release, not the repository's directories

Status: **Decided by the development agent** on 2026-12-17 (package APK-8) — selected from the options below; it stands until the owner objects.

Context: a repository line names the directory above the architecture directories (`<repo>v3.25/main`). The setup's data names the
repository, not the directories it holds (`formats.SetupData`, R-API-030 [V]).

| Option | For | Against |
|---|---|---|
| (a) Alpine's line reads the host's branch (`v$(cut -d. -f1,2 /etc/alpine-release)/main`); OpenWrt's names `25.12/main` as the example the guide says to edit (chosen) | Right for a host of every Alpine release, with no change of the shared setup data | A local repository whose packages stand elsewhere needs its line edited |
| (b) The setup data gains the repository's directories | The real paths | A query of the format's rows in every setup of every format; a shared type's change for one format |
| (c) A fixed `v3.25/main` | Simple | Wrong on every other release |

**Choice:** (a), replaced on 2026-12-28 by [Q-APK-37450](#q-apk-37450--the-setups-lines-name-the-directories-the-repository-holds-a-release-by-the-hosts). **Applied in the spec:** R-APK-021.

### Q-APK-60 · The token stays out of files others read and off the upload's command line

Status: **Decided by the development agent** on 2026-12-17 (package APK-8) — selected from the options below; it stands until the owner objects.

Context: a process's arguments are readable by every user of the host (`/proc/<pid>/cmdline`); `/etc/apk/repositories` is mode 0644.

| Option | For | Against |
|---|---|---|
| (a) Alpine: `.netrc` made 0600 before the token is appended; the upload's `user` through `curl --config -` from standard input; OpenWrt: the list file made 0600 before the token is written (chosen) | No file another user reads holds the token, also not for the moment between the write and a `chmod`; the upload's token is in no process list | Longer snippets; the key fetch's credential stands on wget's command line while it runs |
| (b) `curl -u <user>:<token>` and `chmod` after the write | Shorter | The token in the process list and, for an instant, in a file every user reads |

**Choice:** (a). The key fetch's credential stands on wget's command line for the seconds it runs, Alpine's as the `--header` BusyBox's
wget takes [V-docker], OpenWrt's in the URL as `uclient-fetch` takes it; whether either reads one from elsewhere was not checked. **Applied in the spec:** R-APK-021.

### Q-APK-61 · The official images unchanged, OpenWrt's of the node's architecture

Status: **Decided by the development agent** on 2026-12-18 (package APK-10) — selected from the options below; it stands until the owner objects.

Context: OpenWrt publishes `openwrt/rootfs` per target: `x86-64-25.12.6` is `linux/amd64`, `armsr-armv8-25.12.6` declares
`linux/aarch64_generic` and runs on arm64 [V-docker]. CI's kind nodes are amd64, a developer's may be arm64. Alpine's images are multi-platform.

| Option | For | Against |
|---|---|---|
| (a) The official images with nothing installed; the forwarder and an entrypoint (the dev CA, the lines emptied) copied in; OpenWrt by two pins, `x86-64` and `armsr-armv8`, chosen by the node's architecture; the stub serves Alpine's tree of its own architecture (chosen) | apk runs as it ships; the set runs natively on both kinds of machine; no client contacts a distribution's mirror | Two pins of OpenWrt to keep; the arm64 one runs only on a developer's machine |
| (b) `x86-64` alone, under emulation on arm64 | One pin | Emulation on a developer's machine, slow and not what CI runs either |
| (c) Images of Quader's own with apk-tools built | One platform choice of ours | Not the apk a user runs; a build to maintain |

**Choice:** (a). **Applied in the spec:** R-APK-020, R-APK-026.

### Q-APK-62 · The OpenWrt case publishes a package made by `apk mkpkg`

Status: **Decided by the development agent** on 2026-12-18 (package APK-10) — selected from the options below; it stands until the owner objects.

Context: case 5 installs an unsigned v3 package from the local repository. OpenWrt's apk 3.0.5 has no `mkpkg` [V-docker]; the committed
`464xlat-13.apk` is `x86_64` and depends on packages the set does not serve.

| Option | For | Against |
|---|---|---|
| (a) `apk mkpkg` of the Alpine 3.25 pod makes a package of about 300 bytes for OpenWrt's architecture, which the test publishes (chosen) | apk-tools' own writer; any architecture; no fixture to keep | Case 5 needs the Alpine 3.25 pod |
| (b) A committed package per architecture | No second pod | A fixture per architecture to make and keep |

**Choice:** (a). **Applied in the spec:** R-APK-026.

### Q-APK-65 · One ecosystem `Alpine`, the branch in the key; OpenWrt's remotes in none

Status: **Decided by the development agent** on 2026-12-18 (package APK-6) — selected from the options below; it stands until the owner objects.

Context: OSV exports Alpine's records in one archive, `Alpine/all.zip`, every entry of a branch `Alpine:v3.2` to `Alpine:v3.25`, and has
stopped exporting the prefixed ecosystems (`docs/data.md` of osv.dev, read 2026-12-18) [V-live]. A repository of Alpine's tree holds
several branches. RPM-9 gave the platform several ecosystems per format and one per repository (ADR-714); Debian and RPM key a release
inside one ecosystem (`bookworm/openssl`, `9/kernel-core`).

| Option | For | Against |
|---|---|---|
| (a) One ecosystem `Alpine`, the key `<branch>/<origin>`; `RepositoryEcosystems` only to give a remote of OpenWrt none (chosen) | One archive, one sync and one data state, as OSV exports them; a repository of several branches is matched in each; the shape of Debian's and RPM's keys | A local repository of OpenWrt packages is in `Alpine` and says `no_release`, not "not scanned" |
| (b) An ecosystem per branch (`Alpine:v3.25`), one per repository | The release in the ecosystem's name | OSV exports no such archive any more; 24 ecosystems to import and keep complete; a repository holds several branches but is matched in one |
| (c) No `RepositoryEcosystems`: OpenWrt's remotes in `Alpine`, each package `no_release` | No optional interface | An OpenWrt remote reads as an Alpine repository without releases, not as one no advisory source covers |

The branch is read from a remote's upstream URL's path followed by the package's directory, so that a remote of `…/alpine/v3.25/main/`
is matched as one of the whole tree (Q-APK-11 named the path alone).

**Choice:** (a). **Applied in the spec:** R-APK-023; [vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-009.

### Q-APK-66 · A remote miss reads the origin from the upstream index's rows

Status: **Decided by the development agent** on 2026-12-18 (package APK-6) — selected from the options below; it stands until the owner objects.

Context: the check of a remote miss keys the version before it is fetched (R-VULN-015); Alpine's advisories name the source package, and a
subpackage's name is not its origin (`libcrypto3` of `openssl`). `apk_remote_entries` kept the name, version and identity, not the
origin, which the index lists (`o:`).

| Option | For | Against |
|---|---|---|
| (a) `apk_remote_entries.origin` (migration 00307), written by the index's fill, read by the miss (chosen) | A subpackage is blocked before its first fetch | One column and a migration |
| (b) The miss keys by the name | No migration | `libcrypto3` passes its first fetch unchecked; only the evaluation after the fill finds it |

**Choice:** (a). **Applied in the spec:** R-APK-023.

### Q-APK-74 · An endpoint's indexes are cut at the request and signed through the data port

Status: **Decided by the development agent** on 2026-12-18 (package APK-EP) — selected from the options below; it stands until the owner
objects. Built: `serveExposedIndex`, `cutLocal` and `exposedKey` of [exposed.go](../../../internal/formats/apk/exposed.go), the cut
kept through the rendition cache's `Load` ([architecture.md](../architecture.md) Q-ARCH-1360), the view as a member's filter (`keep`) in
[virtual.go](../../../internal/formats/apk/virtual.go). Tests: `TestR_APK_025_AnEndpointWithRulesServesTheIndexesCutToWhatItExposes`
(unit, 0.02 s), `TestR_APK_025_ConcurrentFirstRequestsOfACutAreCutAndSignedOnce` (unit, 0.04 s), the conformance fixture's `Exposure`
(kit check 35), the R-APK-025 subtests of `apklocal` (3 to 4 s) and `apkvirtual` (under 1 s).

Context: apk's only listing is the directory's pair of signed indexes (R-APK-006), which the index build publishes per repository
(R-APK-009). An endpoint with rules must list only what it exposes (R-EP-018), and apk refuses an index no key in `/etc/apk/keys/`
verifies. A virtual already merges and signs at the request through the data port (R-APK-018), and RPM cuts its metadata the same way
(rpm.md Q-RPM-93).

| Option | For | Against |
|---|---|---|
| (a) At the request: a local's published pair cut entry by entry by the endpoint's view and signed again through the data port, by the merge's own code with one part; a virtual's merge lets in of each member what the view exposes; kept per replica in the rendition cache by the sources' digests, the key files, the endpoint and its exposure fingerprint, cut once per key in flight (chosen) | No table, job or migration; a publish, a rule change and a key change each give a new key; one merge and one signature for a virtual | The first request per replica cuts and signs; the private key is opened on the request path for a local too; concurrent first merges of a virtual each merge |
| (b) As (a), but a virtual's merge cut afterwards | The merge's key stays free of the endpoint | Two passes and two signatures per request on a virtual, for the same result |
| (c) A build per endpoint and directory on the job frame | The cost is paid once per change | Pairs per endpoint and directory, stored and retained; a rule change starts builds of every directory |
| (d) The whole directory on every endpoint | Nothing to build | An endpoint lists packages it hides: R-EP-018 refused |

**Choice:** (a). The cut is dated as a virtual's merge (Q-APK-47), per endpoint, so a cut of new bytes is newer
for a client than the last. A local's cut goes through the cache's `Load`, so concurrent first requests of one key on a replica wait for
one cut and one signature. A virtual's merge keeps `Get` and `Put`: a kept merge is served only after its claim decisions are asked again,
and a merge a member was left out of is never kept, which a shared render would hand to every waiting request. A rule that exposes every entry serves the published files byte for byte, since a file every entry of which is
kept is the same file (R-APK-018's rule of one whole file). Measured once on Alpine v3.25 `main` x86_64 (6,101 entries, 539 KB v2 and 694 KB
v3, a 4,096-bit key, Apple M1 Ultra): both files kept whole 163 ms and about 31 MiB of heap above the start; half the names 190 ms and
37 MiB; one package 78 ms and 20 MiB; the v2 file alone takes about a third of the time. **Applied in the spec:** R-APK-011, R-APK-018,
R-APK-025, H-4192; [endpoints.md](../endpoints.md) R-EP-018.

### Q-APK-75 · A remote is exposed whole or not at all

Status: **Decided by the development agent** on 2026-12-18 (package APK-EP) — selected from the options below; it stands until the owner
objects. Built: `Dimensions().Whole` of [exposure.go](../../../internal/formats/apk/exposure.go), the platform's `validateWhole`
([endpoints.md](../endpoints.md) Q-EP-115). Tests: the remote case of `TestR_APK_025_AnEndpointWithRulesServesTheIndexesCutToWhatItExposes`
(unit).

Context: a remote passes its upstream's indexes, signed by keys Alpine's and OpenWrt's images already hold in `/etc/apk/keys/`
(R-APK-015, R-APK-021); a remote has no key of its own and serves no `-/keys/` (R-APK-011).

| Option | For | Against |
|---|---|---|
| (a) Cut a remote's indexes and sign the cut with a key of the remote | A remote narrowed like a local | A key per remote, its custody and rotation, and a key file on every client that trusts only the distribution's keys today |
| (b) A remote exposed whole: a rule that narrows it is refused with `422` `dimension_not_supported` and the reason (chosen) | The upstream's signature stays what a client checks; a subset is a virtual over the remote, whose indexes Quader signs (Q-APK-74) | A remote alone cannot be narrowed |
| (c) A remote not exposable | No rule to explain | An endpoint cannot serve a distribution's mirror at all |

**Choice:** (b), as RPM's (rpm.md Q-RPM-92). **Applied in the spec:** R-APK-025.

### Q-APK-76 · Rules narrow versions and ranges in apk's order

Status: **Decided by the development agent** on 2026-12-18 (package APK-EP) — selected from the options below; it stands until the owner
objects. Supersedes Q-APK-29. Built: `Dimensions` and `parseRange` of [exposure.go](../../../internal/formats/apk/exposure.go), the cut's
view `exposedKeep` of [exposed.go](../../../internal/formats/apk/exposed.go). Tests: `TestR_APK_025_TheRangeOfARuleIsApksOrder` (unit),
the conformance fixture's `Exposure` (kit checks 29 and 35).

Context: Q-APK-29 held rules to names until an index filters versions. The cut of Q-APK-74 decides each entry by its name and version on
the decision point, so the versions dimension costs nothing more than the cut already does.

| Option | For | Against |
|---|---|---|
| (a) Versions and ranges of apk's order on every class the cut serves (chosen) | A rule exposes what the requirement named; the kit's checks hold the format to it | — |
| (b) Names only, as Q-APK-29 | Fewer rule shapes | A version filter the cut would apply for free stays unoffered |

**Choice:** (a). The ranges are those Q-APK-29 already built; apk has no pre-releases (Q-APK-28). **Applied in the spec:** R-APK-025;
[endpoints.md](../endpoints.md) R-EP-013.

### Q-APK-77 · The catalogue lists directories as its levels

Status: **Decided by the development agent** on 2026-12-19 (package LOOKUP-ROOTS) — selected from the options below; it stands until the
owner objects. Revises Q-APK-43's "no levels". Built: `openwrtDirs` of [presets.go](../../../internal/formats/apk/presets.go), `namedDirs` and `indexDirs` of
[read_index.go](../../../internal/formats/apk/read_index.go), `Children` of [catalogue.go](../../../internal/formats/apk/catalogue.go),
the query `ApkRemoteDirs`. Test: `TestR_CUR_007_AnApkMissNamesTheNextDirectoryNotRead`.

Context: a tree lists no directories (Q-APK-41), so Q-APK-43 listed none. A lookup now reads the directories a remote names one after
the other ([Q-CUR-301](../remote-curation.md#q-cur-301--a-lookup-reads-the-remotes-levels-one-after-the-other-until-one-lists-the-name)), and those are what the tab can list.

| Option | For | Against |
|---|---|---|
| (a) The directories the remote names (`apk.directories`, else the preset's: Alpine `latest-stable/{main,community}/x86_64`; OpenWrt 25.12.6's feeds `base`, `luci`, `packages`, `routing`, `telephony`, `video` of `x86_64` and the target's `x86/64/packages`), then those it stored an index of (chosen) | Every directory listed is one Quader can read; each preset's measured to answer its index (sizes in Q-CUR-301) | Another branch or architecture is listed only once stored |
| (b) No levels, as Q-APK-43 | Nothing to build | A package of `community` is found only after a client's `apk update` |

**Choice:** (a). A directory opened lists its packages from the stored rows. A name's first publish beside the remote is compared with the
same directories (Q-APK-8190). What counts as a directory: Q-APK-8260. **Applied in the spec:** R-APK-017;
[remote-curation.md](../remote-curation.md) Q-CUR-298.

### Q-APK-78 · A remote holds every package to its index whatever the checksum policy

Status: **Decided by the development agent** on 2026-12-19 (package ANNOUNCE-DIGESTS) — selected from the options below; it stands until
the owner objects. Built: the facts of `remoteFacts` in [remote.go](../../../internal/formats/apk/remote.go). Tests:
`TestR_APK_015_NoChecksumPolicyButTheDefaultApplies` (unit), the kit's check 28
([architecture.md](../architecture.md#q-arch-1389--check-28-holds-a-format-that-admits-require-to-a-sha-256-for-each-planned-file)
Q-ARCH-1389).

Context: what an upstream publishes of a package is its identity in the directory's signed index: `C:Q1…` of `APKINDEX.tar.gz`, the SHA-1
of a v2 package's compressed control member, and `hashes` of `Packages.adb`, that SHA-1 for a v2 package and the SHA-256 of a v3
package's ADB block [V-doc] `apk-v2(5)`, `apk-v3(5)`; [V-live] Alpine's `libjpeg-9f-r0.apk`, OpenWrt's `464xlat-13.apk`. Neither is a digest
of the file's bytes, and no request of the protocol names one, so the gate announces nothing and the engine holds no download to a
digest. The fill inspection holds every package to its identity (R-APK-015) whatever `integrity.checksumPolicy` says; `require`, whose
engine refuses a file without an announced SHA-256 or stronger before the fetch, refused every package.

| Option | For | Against |
|---|---|---|
| (a) `ChecksumAlwaysVerified` and `ChecksumRequireUnsupported`: only `verify-if-available` is accepted, as Hugging Face's [Q-HF-34](huggingface.md#q-hf-34--checksumpolicy-require-is-not-applicable-to-the-format) (chosen) | The setting says what happens: the identity is checked always, and a policy that would refuse every package or switch off nothing is refused with the reason when the remote is written | `require` cannot be chosen, also for a remote of v3 packages, whose identity is a SHA-256 |
| (b) `ChecksumRequireUnsupported` alone | `ignore` stays writable | `ignore` and `pass-through` read as "checks off" and change nothing |
| (c) `ChecksumFormatChecked`, as Go's [Q-GO-32](go.md#q-go-32--require-is-the-go-formats-own-the-engine-leaves-it-to-the-checksum-database) | `require` writable | `require` would accept a v2 package's SHA-1 identity, below the policy's SHA-256, and add nothing the identity check does not already do |

**Choice:** (a). When the index is missing the gate reads the directory's indexes and answers `404` for a package none lists (Q-APK-38);
when it is older than the package (another identity) the fill is refused with `502 apk_identity_mismatch` and nothing is stored until a
read of the index after its period stores the new one. **Applied in the spec:** R-APK-015;
[repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-041.

### Q-APK-79 · Indexes withheld after a restore answer 503, on which apk keeps its copy

Status: **Decided by the development agent on 2026-12-22** (package INDEX-WAIT) — selected from the options below; it stands until the
owner objects. **Built:** `ServeCheck` of [servecheck.go](../../../internal/formats/apk/servecheck.go) over
[Q-ARCH-1534](../architecture.md#q-arch-1534--one-table-of-withheld-indexes-serves-every-format-that-builds-an-index). R-APK-009.

Context: what apk does when a directory's index is withheld. Run on 2026-12-22 in the images of Alpine 3.25 (apk 3.0.12) and 3.22
(apk 2.14.13) against a stub that serves a signed directory and then answers `503` with `Retry-After: 5` for both indexes [V-docker]. apk
asks once, ignores `Retry-After` and prints no body.

| Command | No copy of the index | A copy in its cache |
|---|---|---|
| `apk update` | "HTTP 503: Service Unavailable" (3.0) or "temporary error (try again later)" (2.14), "unavailable" counted, exit 1 (3.0) or 2 (2.14) | 3.0: the same line, "1 stale", exit 1; 2.14 did not ask again so soon after |
| `apk upgrade`, asking for the index | exit 99, "Not continuing due to stale/unavailable repositories" | the same |
| `apk add` | the warning, then "unable to select packages: … (no such package)", exit 1; installs nothing | the warning, then installs from its copy |

| Option | For | Against |
|---|---|---|
| (a) `503` (chosen) | apk says "try again later", keeps its copy, and never upgrades against a directory half gone | A host without a copy waits for the build, which starts with the first worker |
| (b) `404` | — | Says the directory does not exist; a virtual repository would merge it as a member without a file |
| (c) An empty index | apk goes on | Says that the packages are gone, which apk cannot tell from a deletion |

**Choice:** (a). OpenWrt's apk 3.0.5 was not run on it: a local repository serves it the same `Packages.adb`.

### Q-APK-80 · A virtual repository refuses the merge of a directory a local member has withheld

Status: **Decided by the development agent on 2026-12-22** (package INDEX-WAIT) — selected from the options below; it stands until the
owner objects. **Built:** `handleVirtualIndex` of [virtual.go](../../../internal/formats/apk/virtual.go). R-APK-009, R-APK-018.

Context: a virtual repository stores no index and merges its members' files on the request, so nothing of its own can be withheld.

| Option | For | Against |
|---|---|---|
| (a) The merge answers the member's `503` (chosen) | apk behaves as on the local repository (Q-APK-79); ends with the member's build | The other members' packages wait too, for a host without a copy |
| (b) The member is left out, as a remote whose upstream fails (R-APK-018) | The others stay | The merge lists none of the member's packages, or another member's package of the same name, which apk would install |
| (c) The withheld index is merged | Nothing waits | Names files that are gone |

**Choice:** (a). A package file is still served through the virtual repository.

### Q-APK-81 · An upstream's index is verified before an entry of it is read

Status: **Decided by the development agent on 2026-12-23** (package SRF-APKIDX-1) — selected from the options below; it stands until the
owner objects. **Built:** `openIndex` and `decode` of [merge.go](../../../internal/formats/apk/merge.go), `verifiedIndex` of
[remote.go](../../../internal/formats/apk/remote.go). R-APK-015, R-APK-016, R-APK-018.

Context: the readers decoded every entry and only then checked the signature. Whoever answers for the upstream, a mirror or a party on the
path, so reached the whole decoder without holding a key the remote trusts. A signature of either generation covers bytes, not entries: the
compressed index member of a v2 index, the ADB block of a v3 one.

```mermaid
flowchart LR
  o["Open<br/>frame, digests"] --> v["Verify<br/>apk.upstreamKeys"] --> d["Decode<br/>entries, within a budget"]
  v -. "key change: ends here" .-> s[served]
```

| Option | For | Against |
|---|---|---|
| (a) Verify first, and bound the decode as well (chosen) | The decoder reads only what a trusted key signed; the bound holds for a key an upstream lost and for an upstream that errs | An index with a broken entry that no key signs is refused for its signature, not for the entry |
| (b) Verify first alone | Less code | An upstream whose keys the remote trusts still decides how much memory a fill takes |
| (c) Bound the decode alone | The refusals stay as they are | Every entry stays in reach of an upstream nobody trusts |

**Choice:** (a). A v2 index is inflated twice for it, once to nothing. Measured once on 2026-12-23 over Alpine's v3.25 `community/x86_64`
(2.5 MB, 22,543 packages) on a developer's machine: open and verify 51 ms, decode 130 ms; as `Packages.adb` 50 to 80 ms and 50 ms. A change
of the keys now costs the first step alone. A local repository's own indexes, which Quader signed, are decoded without the check.

### Q-APK-82 · What an index decodes to has a budget of 256 MiB, and an identity or a commit at most 64 bytes

Status: **Decided by the development agent on 2026-12-23** (package SRF-APKIDX-1) — selected from the options below; it stands until the
owner objects. **Built:** [budget.go](../../../internal/formats/apk/apkfile/budget.go). R-APK-004, R-APK-015.

Context: the size of a file says little about what it decodes to. A v3 index can name one value many times and declare a list longer than
it holds; a v2 index of line feeds was one string per line. Before: 500 references to one package with a commit of 1 KiB, a file of 3 KB,
took 2.5 MB; a list of 10,000 nulls, 40 KB, took 3.8 MB before its refusal.

| Option | For | Against |
|---|---|---|
| (a) What the decode builds is spent from a budget before it is built; lists grow with what was read, not with what was declared; the v2 text is read entry by entry (chosen) | One number for both generations and every shape of a file | The sizes spent have to follow the types (`TestR_APK_015_WhatADecodeBuildsIsSpentInFull`) |
| (b) A bound on the number of packages | Simple | Says nothing about large entries; one more number to raise as Alpine grows |
| (c) A bound on the lines of the v2 text, read whole | The shared reader of upstream documents | The text of 64 MiB stays in memory beside what is decoded; nothing for v3 |

**Choice:** (a). The largest index known, Alpine's `community`, spends 40 MiB and keeps 26 MiB (measured on 2026-12-23): the budget is six
times that. 64 bytes are the longest digest apk knows, a SHA-512 (`APK_DIGEST_LENGTH_MAX` of apk-tools 3.0.8's source); every identity and
commit of Alpine's and OpenWrt's indexes has 20 or 32. A decode past the budget is a bound of Quader's own with the key `apk_decoded_bytes`
(R-CUR-034).

### Q-APK-83 · What an index decodes to stays charged while its entries are used

Status: **Decided by the development agent on 2026-12-23** (package SRF-APKIDX-1) — selected from the options below; it stands until the
owner objects. **Built:** `PrepareFill` of [remote.go](../../../internal/formats/apk/remote.go), `render` of
[virtual.go](../../../internal/formats/apk/virtual.go), `cutLocal` of [exposed.go](../../../internal/formats/apk/exposed.go). R-APK-015.

Context: the readers charged twelve times the file's size to the replica's memory guard and gave it back when the parse ended, while the
merge of a virtual repository and the cut of an endpoint went on to use the entries of every member.

| Option | For | Against |
|---|---|---|
| (a) The budget's spending is charged as it is spent, and given back when the entries are no longer used (chosen) | The guard counts what is held, for as long as it is | A fill's charge lasts until its fetch ends, since its rows hold the index's text |
| (b) A multiple of the file's size, for the length of the parse | One line | Wrong for a hostile file, and gone while the memory is held |

**Choice:** (a). When the replica has no room, the request gets the guard's own answer, not a `502` of the index.

### Q-APK-84 · An index whose `pkgname-spec` leaves its directory is refused

Status: **Decided by the development agent on 2026-12-24** (package SRF-APKSPEC-1) — selected from the options below; it stands until the
owner objects. **Built:** `checkPkgnameSpec` of [pkgname_spec.go](../../../internal/formats/apk/pkgname_spec.go), called by `decode` of
[merge.go](../../../internal/formats/apk/merge.go), which every index passes before it is stored, merged or signed. R-APK-015, R-APK-018.

Context: Quader decides on a package at its place below the directory; apk takes it where the index's `pkgname-spec` says. One with `://`
sends apk 3 to another server for every package (run on 2026-12-24, [the table above](#client-behaviour-this-page-relies-on)). Nothing read
the value but the merge of a virtual repository, which signed the first member's with its own key.

| Option | For | Against |
|---|---|---|
| (a) The index is refused with `502 upstream_error` and the reason; the stored one stays served (chosen) | The upstream's signature covers the value, so it cannot be changed; the reason stands where a failed fill is shown | A distribution that writes such a value cannot be used through Quader |
| (b) It is served with the value replaced | Works for such a distribution | Breaks the signature its clients check (R-APK-015) |
| (c) The value is dropped in the merge alone | The virtual repository is safe | The remote itself stays open |

**Choice:** (a). Taken: no value, or a relative pattern of at most 1,024 bytes without `://`, a leading `/`, a backslash, a control
character, an empty or a `..` segment. Only `://` changes the server; the rest keeps the pattern to paths of the directory. The sentence is
its own, not "no apk index Quader reads": the index reads, and Quader refuses it. Read once on 2026-12-24 with the presets' keys, none
refused, by this rule or by that of a dependency's name (R-APK-005): Alpine's `x86_64` indexes of v3.25 and edge, `main` and `community`,
and edge's `testing`, both generations, and seven of OpenWrt 25.12.6, its preset's; 17 files, 139,517 entries, 786,613 relations. Every
`Packages.adb` of Alpine names `x86_64/${name}-${version}.apk`, OpenWrt's name none.

### Q-APK-120 · A package's descriptive text is cleaned where the package is read, a relation that is no text refuses it

Status: **Decided by the development agent on 2026-12-24** (package SRL-ROWTEXT-1, SR-125) — selected from the options below; it stands
until the owner objects. **Built:** `storable` of [upload.go](../../../internal/formats/apk/upload.go), called by `readPackage`, the one
reader of an upload and of a remote's fill; for RPM `row` of [upload.go](../../../internal/formats/rpm/upload.go). R-APK-003, R-APK-004,
R-RPM-005.

Context: PostgreSQL's `text` takes valid UTF-8 without U+0000. Old packages name a maintainer in Latin-1, which apk installs and Quader
could not store.

| Option | For | Against |
|---|---|---|
| **(a) U+FFFD in descriptive text, a refusal for a relation (chosen)** | The rule of [Q-ARCH-1596](../architecture.md#q-arch-1596--what-quader-reads-out-of-a-package-is-cleaned-where-it-is-written); a changed dependency would name another package | A Latin-1 name shows U+FFFD in place of its letter |
| (b) Read such bytes as Latin-1 | The name reads right | A second rule and a guess; U+0000 needs the first anyway |
| (c) Refuse the package | Nothing is changed | Refuses what apk installs |

**Choice:** (a).

| Fact | What Quader does |
|---|---|
| apk: description, URL, licence, origin, maintainer, commit | Cleaned; the row, the properties and the page read the same text |
| apk: an entry of depends, provides, install-if or replaces that is no valid UTF-8 | `422 apk_package_invalid` naming it, at a remote `502 apk_identity_mismatch`. An upstream's index is not held to it: it lists packages nobody may ever fetch |
| RPM: the source package's file name | Cleaned in its column; the metadata reads it as Latin-1 like the other descriptive fields (R-RPM-005) |
| conda | Nothing of its own: a record is stored as bytes, its name, version and build are held to grammars, and the version's attributes are cleaned by the shared writer |

### Q-APK-1590 · A local directory lists no more than Quader's readers take of one directory's index

Status: **Decided by the development agent on 2026-12-25** (package SRF-APKROOTSUM-1) — selected from the options below; it stands until
the owner objects. **Built:** `Bounds`, `Entry` and `EntryFits` of [dirindex/bounds.go](../../../internal/formats/apk/dirindex/bounds.go),
`EntrySize` of [apkindex](../../../internal/formats/apk/apkindex/apkindex.go) and [adb](../../../internal/formats/apk/adb/write.go), `check` and
`publish` of [upload.go](../../../internal/formats/apk/upload.go). R-APK-009, R-APK-013, R-APK-014.

Context: a virtual repository's merge and an endpoint's cut read a local directory's published index whole, within bounds of memory. Nothing
held the writer to them: a holder of `deploy` on the local member could take a directory past a bound, and the virtual's indexes and
packages of that directory failed at every request, without a word to the publisher.

| Option | For | Against |
|---|---|---|
| **(a) What an entry takes is counted at the upload, kept with its row and summed with the directory; a write past a bound is refused (chosen)** | As decided for RPM ([Q-RPM-2900](rpm.md#q-rpm-2900--an-entry-is-held-to-its-readers-bounds-while-it-is-written), [Q-RPM-4250](rpm.md#q-rpm-4250--a-local-root-lists-no-more-than-quaders-readers-take-of-one-root)): the publisher holds the package and reads what helps. It bounds the build's memory too | A directory can be full |
| (b) A merge and a cut that stream | No upload is refused | An index is signed over its digest and an ADB block needs every offset: a second design of the virtual, for indexes far above the largest measured |
| (c) The merge leaves a failing local member out, as a remote | Small | A virtual that loses its own packages without a word; the cut has no member to leave out |
| (d) Higher bounds | No upload is refused soon | Moves the number; the writer still knows nothing of it |

**Choice:** (a). The bounds are the readers' whole numbers, from one source: a virtual's members share none of them, so none is halved as
RPM's are (H-5081 has what several full members do). A package's entry is held to 1 MiB of its own.

Public indexes as a local directory of Quader would hold them [V, counted 2026-12-25 with the product's `Entry` over copies fetched on
2026-12-23]:

| Index | Packages | `v2` | `v3` | Decoded, `v2` / `v3` | The nearest bound | The largest entry, `v2` / `v3` |
|---|---|---|---|---|---|---|
| Alpine `community`, x86_64 | 22,545 | 10,315,817 bytes | 12,721,391 | 41.7 / 48.0 MB | `v3`, 5.3 times | 89,776 / 112,683 bytes |
| Alpine `main`, x86_64 | 6,119 | 2,424,208 | 2,931,333 | 10.1 / 11.6 MB | `v3`, 22.9 times | 13,868 / 20,255 |
| OpenWrt 25.12.6 `packages` | 4,586 | 2,067,279 | 2,508,922 | 7.8 / 8.9 MB | `v3`, 26.7 times | 8,342 / 14,007 |

At the size of `community`'s entries a directory holds about 119,000 packages. Not measured: a team's directory after years without a cleanup
rule.

### Q-APK-1591 · The sums of a directory are written in the pre-commit step, a removal recounts

Status: **Decided by the development agent on 2026-12-25** (package SRF-APKROOTSUM-1) — selected from the options below; it stands until
the owner objects. **Built:** `DirTakes`, `DirGains`, `DirsLose` and `count` of
[formatdata/apk/bounds.go](../../../internal/formatdata/apk/bounds.go), `ApkAddToDirs` and `ApkRecountDirs`. R-APK-009.

| Option | For | Against |
|---|---|---|
| **(a) In the pre-commit step, after the raise that takes the directory's row (chosen)** | [Q-ARCH-1118](../architecture.md#q-arch-1118--a-row-every-publish-writes-is-taken-in-the-pre-commit-step-and-a-decision-on-it-is-checked-there): a row every publish writes is taken in that step and a decision on it is made there. The row is held for the commit only, the sums are exact beside any other writer | One statement more per upload |
| (b) Statement triggers on `apk_packages`, as RPM's root | Counts every path | Holds the row from the hook to the commit, the wait Q-ARCH-1118 measured |

**Choice:** (a). What came is added; a directory that lost a package is counted anew from the index `apk_packages_dir` alone, since the item's
foreign key has taken a purged row before the hook runs, and a recount corrects itself. The publish and the restore ask the same question
before, without a lock, so that a full directory costs an upload no commit and a restore only the files that go there. A restore that another
write overtakes between the two ends whole with the `409` and can be repeated.

### Q-APK-1592 · Quader reads an index it wrote itself by its sizes, not by its compression ratio

Status: **Decided by the development agent on 2026-12-25** (package SRF-APKROOTSUM-1) — selected from the options below; it stands until
the owner objects. **Built:** `readOwn` and `ownUnreadable` of [merge.go](../../../internal/formats/apk/merge.go). R-APK-018, R-APK-025.
**Amended on 2026-12-26** by [Q-APK-16630](#q-apk-16630--an-index-is-read-by-its-sizes-whoever-wrote-it): an upstream's index has no ratio either.

| Option | For | Against |
|---|---|---|
| **(a) No ratio for a local member's file and the repository's own, the sizes as before (chosen)** | The ratio guards against a file whose size nobody knows; what a directory's index decompresses to is known (Q-APK-1590) | The reader has two doors |
| (b) The ratio for every file | One door | How well a directory compresses is no sum: no upload could be told that it goes too far, and a directory within its sizes could stop its virtual |

**Choice:** (a). An own file that does not read is `500` with a sentence that names Quader and what helps
(a reindex), never `upstream_error` (R-UI-299); the memory guard's refusal and the end of a request stay what they are.

### Q-APK-1593 · A build reads one directory at a time

Status: **Decided by the development agent on 2026-12-25** (package SRF-APKROOTSUM-1) — selected from the options below; it stands until
the owner objects. **Built:** `due` and `read` of [build.go](../../../internal/formatdata/apk/build.go). R-APK-009.

| Option | For | Against |
|---|---|---|
| **(a) Each due directory in a snapshot of its own, before it is rendered (chosen)** | A full build holds the packages of one directory, which its bounds hold; each directory was published in a transaction of its own already | One read more per directory |
| (b) One snapshot of every due directory | One read | A full build holds the whole repository |
| (c) A render that streams | The least memory | A tar header needs the member's size, a signature its digest, an ADB offset the whole block |

**Choice:** (a). The keys are opened once, after the list of due directories is read; a directory is recorded as built for the change the list
names, so a change of the keys in between is built again.

### Q-APK-4660 · A long list stands on several lines of a v2 index, any other line above 127 KiB is refused at the upload

Status: **Decided by the development agent on 2026-12-25** (package BUNDLE-APK-1, SRF-APKLINE-1) — selected from the options below; it stands
until the owner objects. **Built:** `writeEntry` and `LongLine` of [apkindex.go](../../../internal/formats/apk/apkindex/apkindex.go), `LinesFit` of
[dirindex/bounds.go](../../../internal/formats/apk/dirindex/bounds.go), `mergeFile` of [merge.go](../../../internal/formats/apk/merge.go). R-APK-007,
R-APK-013, R-APK-018. Closes H-4937.

Context: a v2 index is read by the line, and apk has a longest line. Quader wrote every field on one, so one package could make its
directory's index unreadable for every client.

| Option | For | Against |
|---|---|---|
| **(a) A list is split as Alpine splits its own; a value that cannot be split is refused at the upload, and left out of a merge (chosen)** | No package with long lists is refused; the publisher of the other kind reads which field it is | Two rules |
| (b) Every line above the bound is refused | One rule | Refuses packages whose lists apk reads on several lines |
| (c) A long value is cut | No upload is refused | An index that says something else than its package |

**Choice:** (a). The bound is Quader's own, set at the longest line both versions of apk were seen to read, and the refusal says so. A merge has no publisher to tell: it leaves the entry of
a remote member out and counts it in the log, as one of another `pkgname-spec`, so the other packages stay installable; a remote itself passes
its upstream's index through unchanged. Run with the product's writer and reader over Alpine v3.25 `main` and `community` (28,645 entries): each entry
is written byte for byte as Alpine writes it, and none is refused; the longest line that is no list has 178 bytes, the longest dependency
212.

### Q-APK-4661 · A merged `Packages.adb` past its format's bound is refused alone

Status: **Decided by the development agent on 2026-12-25** (package BUNDLE-APK-1, SRF-APKV3MERGE-1) — selected from the options below; it stands
until the owner objects. **Built:** `mergeDirectory` and `mergeTooLarge` of [merge.go](../../../internal/formats/apk/merge.go), `ErrTooLarge` of
[adb/write.go](../../../internal/formats/apk/adb/write.go), `handleVirtualIndex` and `pack` of
[virtual.go](../../../internal/formats/apk/virtual.go). R-APK-018. Amends H-5081.

Context: an ADB block addresses 256 MiB. The members of a virtual repository are each within Quader's bounds, their merge need not be. The
merge then failed as a whole: `500` for both indexes and for every package of the directory, without a word of the cause.

| Option | For | Against |
|---|---|---|
| **(a) `Packages.adb` answers `409 apk_directory_full` with the directory, the limit and what helps; `APKINDEX.tar.gz` and the packages are served (chosen)** | As for CRAN's index ([Q-CRAN-123](cran.md#q-cran-123--a-virtuals-index-past-the-matrixs-bound-is-refused-as-packagesrds-alone)): what can be served is; the refusal says why | A client of `Packages.adb` has no list |
| (b) Both indexes and the packages are refused | One rule | One file's format ends the directory for every client |
| (c) The packages past the bound are left out | Every request is answered | A list that lacks packages without a word |

**Choice:** (a). `409` as at the upload, since the state of the members is what stands in the way and what the reader can change; it is no
fault of an upstream and none of Quader's. The refusal is kept with the merge, so it costs no second one. Alpine's largest directory
takes 12.7 MB of it.

### Q-APK-4662 · The reader of `APKINDEX.tar.gz` holds the rules of the shared tar reader

Status: **Decided by the development agent on 2026-12-25** (package BUNDLE-APK-1, SRF-APKTAR-1) — selected from the options below; it stands
until the owner objects. **Built:** `Open` and `Decode` of [apkindex.go](../../../internal/formats/apk/apkindex/apkindex.go), `Padding` of
[apkfile.go](../../../internal/formats/apk/apkfile/apkfile.go). R-APK-003, R-APK-007, R-APK-015.

Context: an index is gzip members of small tars, which the shared `TarReader` does not read. Its reader walked them with `archive/tar` itself and
did not say which rules of R-ARCH-028 it holds. Two were missing.

| Rule | Held by |
|---|---|
| Entries: `DESCRIPTION` and `APKINDEX`, or one signature; regular files of the type `0` ([Q-ARCH-48930](../architecture.md#q-arch-48930--a-pax-header-is-refused-in-the-forms-that-readers-of-a-tar-do-not-read-alike)), neither twice, no other name, so no path and no link | `walkMember`, `readSignature`, before |
| Sizes (Q-APK-16630) | `Open`, before |
| No bytes and no member after the index member | `Open`, before |
| One extension header of a kind before an entry, no global header, no sparse entry ([Q-ARCH-1600](../architecture.md#q-arch-1600--an-entry-of-a-tar-has-one-extension-header-of-a-kind)) | `GuardedTar`, new |
| After the end of a member's tar only zeros ([Q-ARCH-1395](../architecture.md#q-arch-1395--the-zeros-after-a-tars-end-are-held-to-the-ratio-of-an-entry-and-compared-a-chunk-at-a-time)) | `Padding`, new |

| Option | For | Against |
|---|---|---|
| **(a) The two are added (chosen)** | One rule for every archive Quader reads; the package's reader has the guard already | None found |
| (b) The difference is written down | No change | A signed index two readers may read differently, for no real file |
| (c) The shared `TarReader` reads each member | One reader | It takes one gzip stream and one archive, not a signature's tar without its end |

**Choice:** (a). Alpine v3.25 `main` and `community` (28,645 entries), which end in zeros, and the index `apk index` wrote for the golden test
are read as before. The signature and the control part of a package are held to the same rule: of 45 public packages read on 2026-12-31
(Alpine's `main` and `community`, Wolfi) each has zeros there or nothing [V].

### Q-APK-4663 · The names in a v2 package's data member are not checked

Status: **Decided by the development agent on 2026-12-25** (package BUNDLE-APK-1, SRF-APKDIGEST-1) — selected from the options below; it stands
until the owner objects. **Built:** `dataDigest` of [apkfile.go](../../../internal/formats/apk/apkfile/apkfile.go), unchanged. R-APK-003. Opens
H-5091.

Context: Quader hashes the data member and looks at the name in its first header block. A `.PKGINFO`, an install script or a signature that
stands later, or whose name an extension header gives, is not seen.

| Option | For | Against |
|---|---|---|
| **(a) Written down; the look at the first header stays, for its sentence (chosen)** | Quader takes every fact from the control member, and `datahash`, which the signature covers, makes the data the publisher's own; no harm was found that follows from such a name | A package with a misleading data part is stored |
| (b) Every header of the data member is read | Such a name is refused | Each upload, fill and signature check inflates the whole package, under bounds a large real package could cross, for no harm found |
| (c) The first entry's name is read with its extension header | One spelling more is refused | Closes nothing: the next entry is as unread as before |

**Choice:** (a).

### Q-APK-8170 · An entry of an upstream's index that does not read costs only itself

Status: **Decided by the development agent on 2026-12-26** (package GAP-51a) — selected from the options below; it stands until the owner
objects. **Built:** `Skipped` of [skipped.go](../../../internal/formats/apk/apkfile/skipped.go), `Decode` of
[apkindex.go](../../../internal/formats/apk/apkindex/apkindex.go) and [decode.go](../../../internal/formats/apk/adb/decode.go), `mergeFile` of
[merge.go](../../../internal/formats/apk/merge.go). R-APK-007, R-APK-008, R-APK-015, R-APK-018. Supersedes Q-APK-20.

Context: one entry with a version, a name, a dependency or an identity Quader does not read refused the directory's index, and no package
of the directory was served. For Cargo the owner had such a gap closed ([Q-CARGO-49](cargo.md#q-cargo-49--an-unreadable-line-of-an-upstreams-index-file-is-left-out-alone)).
As a rule the format's own client, too, goes on past an entry it does not read (measured offline on 2026-12-26 [V-docker]). A remote passes the
upstream's signed index through unchanged (Q-APK-7), so a client sees there exactly what it would see at the upstream; a virtual
repository's merge lists only entries Quader read.

| Option | For | Against |
|---|---|---|
| **(a) The entry is left out of what Quader reads, and counted in the log; a remote passes the index through with it, a virtual's merge does not list it (chosen)** | Every other package of the directory is served; nothing Quader could not read is stored, or signed with a key of Quader's | A remote's index names a package that answers `404` |
| (b) The whole index is refused (Q-APK-20) | Every package the index names can be fetched | One bad entry costs the directory |
| (c) The remote writes the index anew without the entry | The index lists what is served | It would need a key of Quader's, while a remote's clients trust the upstream's (Q-APK-7) |

**Choice:** (a). What stays a refusal of the whole index:

| Case | Why |
|---|---|
| No entry reads, of an index that has some | It is no index of apk packages |
| The bytes a decode may build are spent, or an ADB block's values refer to each other too often (Q-APK-82) | The bound is the file's, not the entry's; each entry left out is spent as one that reads |
| An entry of an index Quader built itself | Quader's failure, `500` (Q-APK-1592) |

A member's file with such an entry is never signed again byte for byte: the merge writes it anew. A name and version whose entry in one member does
not read is served from the next member that lists it.

### Q-APK-8190 · A name's first publish has the directories the remote names and its own read

Status: **Decided by the development agent on 2026-12-29** (package SRF-APKSHADOWDIR-1) — selected from the options below; it stands until
the owner objects. **Built:** `checkedDirs` of [remote_names.go](../../../internal/formats/apk/remote_names.go), `namedDirsOf` of
[read_index.go](../../../internal/formats/apk/read_index.go). Tests: `TestR_APK_019_AFirstPublishHasTheNamedDirectoriesRead` (unit), the
subtest of a first upload in `apkvirtual`.

Context: a name's first publish is the only one compared (R-REPO-048), a tree names no list of its directories (Q-APK-41), and an apk host
reads every line of its repositories together, so the directory of an upload says nothing of where the upstream lists the name.

| Option | For | Against |
|---|---|---|
| **(a) The upstream is asked for the upload's own directory and for each the remote names of which it stores no index; then the rows of every stored index decide (chosen)** | What is compared is the remote's own list, with a default for both presets; the administrator gives another with `apk.directories` | The first upload beside a new remote waits once for the named lists, about 3 MB for Alpine's two; a list replaces the default directories, so it names all that count |
| (b) A name is first per directory | One fetch per new directory | A team's build of its own package for a further branch or architecture is refused until the name is claimed, against R-REPO-048 |
| (c) An upload goes only into a directory the remote members have | No list of directories | A team's own directory, the main use of a local repository, needs `manage` |
| (d) A list of architectures of Quader's own, times the branches and repositories named | Names built for one architecture alone, whichever it is | A multiple of (a)'s fetch at every new remote, most of it for nothing: a host of one architecture never reads another's directory |
| (e) A virtual repository names the directories it serves of its remote members, as RPM's `rpm.paths` | Exact | A setting in every virtual repository, to be kept with every release of the distribution |

**Choice:** (a). The named directories are the upstream catalogue's (Q-APK-77), one list for the lookup and the check. A directory counts as
read once the remote stores an index of it. The question carries the remote's settings and its upstream's address
([ADR-946](../../decisions.md#adr-946--a-name-servers-question-carries-the-remotes-own-settings-and-its-upstreams-address)).
A question without a path asks nobody. **Applied in the spec:** R-APK-019, R-APK-017; R-REPO-048; H-4036.

Where no person named the directories, each default one is also read for the upload's architecture: a host reads the directories of its own
architecture alone, and in `latest-stable`'s `main` and `community` 78 names stand for `aarch64` alone and 197 for `x86_64` alone [V-live,
2026-12-31]. That is two small indexes more, once for a remote and an architecture in use. A list a person set is taken as it is: a
directory they did not name could leave every first publish undetermined (H-5210). OpenWrt's feeds name their architecture inside the path
and stay as the preset names them.

### Q-APK-8260 · A directory a remote names has one to seven segments, for the mirror, the lookup and the comparison alike

Status: **Decided by the development agent on 2026-12-29** (package SRF-APKSHADOWDIR-2) — selected from the options below; it stands until
the owner objects. **Built:** `indexDir`, `IndexLevel` and `namedDirsOf` of [read_index.go](../../../internal/formats/apk/read_index.go).
Tests: `TestR_CUR_007_AReadOfAnApkIndexNamesOneDirectory`, `TestR_APK_019_AFirstPublishHasTheNamedDirectoriesRead` (unit).

Context: an architecture directory has zero to six directories above it (R-APK-002), so a remote whose address ends at a repository of a
tree names its directory by one segment (`x86_64`). The settings schema and the mirror took such an entry. The upstream catalogue's level
asked for two segments, and the list of named directories was read through it: the lookup and the comparison of a name's first publish left
the entry out and read the default directories in its place, and the tab could neither open nor read a directory of one segment that the
remote had stored.

| Option | For | Against |
|---|---|---|
| **(a) One rule, the layout's (R-APK-002): a directory that holds an index is one to seven names, the last the architecture's; the catalogue's level, the list of named directories and the schema hold to it (chosen)** | The setting's three readers agree; a remote at a repository's address is looked up, opened in the tab, read and compared like any other; no entry the schema takes is dropped anywhere | The level takes one shape more |
| (b) The schema refuses an entry of one segment | A list never holds what a reader drops | Such a remote could name no directory at all: no mirror by listing, no lookup, nothing compared but the upload's own. It forbids a shape the layout has |
| (c) The list of named directories checks by the layout, the level keeps two segments | Smallest | The lookup names `x86_64` as the next directory to read, and the level refuses the read; the tab stays closed for a stored directory of one segment |

**Choice:** (a). A directory that holds an index is one to seven names of R-APK-002, the last the architecture's; the catalogue's level, the
list of named directories, `apk.directories` and `apk.mirror.directories` hold to that one rule. Nothing changes for a mirror, which read such an entry before.
**Applied in the spec:** R-APK-017, R-APK-019; Q-APK-41, Q-APK-77.

### Q-APK-11840 · A directory names a release only where Alpine's data has an entry of its branch

Status: **Decided by the development agent on 2026-12-26** (package GAP-21a) — selected from the options below; it stands until the owner
objects. **Built:** `Released` of [advisorykey.go](../../../internal/formats/apk/advisorykey/advisorykey.go), `apkBranches` of
[release.go](../../../internal/vuln/report/release.go), `ReleasesWithEntries` of [api.go](../../../internal/vuln/store/api.go) with the
statement `VulnReleasesWithEntries` of [vuln_api.sql](../../../internal/meta/postgres/queries/vuln_api.sql). R-APK-023, R-VULN-039, R-VULN-021.

Context: a branch was told by its form alone, `v<major>.<minor>`. A package in `v3.0`, in a branch Alpine released before its first
advisory reached osv.dev, or in a publisher's own `myapp/v1.4/x86_64` got a key no entry has, so nothing was compared and the version read
as checked.

| Option | For | Against |
|---|---|---|
| (a) A table of Alpine's branches in the code, as Debian's releases | No statement | A new branch says `no_release` until a release of Quader names it |
| **(b) The imported data says which branches it covers: one statement asks for the branches the answer's directories name (chosen)** | A new branch counts from its first entry on, with nothing to release; every replica reads the same | One statement more in an answer that holds an apk version in a branch |
| (c) A column of `vuln_source_state` the sync writes | Read with the state of the data | A migration, and a second record of what the entries say |

**Choice:** (b). The statement probes the index of `(ecosystem, name)` once per branch, which finds the entries below `<branch>/` because the
database orders text by its bytes ([Q-HA-510](../ha-and-helm.md#q-ha-510--quader-starts-only-on-a-database-that-orders-and-classifies-text-like-c)):
0.07 ms for eight branches over 450,000 entries, measured once. So no replica keeps the set, and an answer always reads the data as it is.
Only what the views say changed; the evaluation compares as before, and a key without entries finds nothing. The sentence of `no_release`
for apk names both cases. A repository counts as not covered, by `no_release`, when no directory that holds a package names such a branch
([Q-VULN-346](../vulnerability-scanning.md#q-vuln-346--a-repository-none-of-whose-versions-is-matched-is-counted-not-covered-by-why)).
**Applied in the spec:** R-APK-023; [vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-009, R-VULN-021, R-VULN-039;
[api-and-ui.md](../api-and-ui.md) R-UI-091.

### Q-APK-11880 · A package whose index row names no origin is judged by its stored file before the first byte

Status: **Decided by the development agent on 2026-12-26** (package GAP-21c) — selected from the options below; it stands until the owner
objects. **Built:** `alpineMiss` of [keys_apk.go](../../../internal/vuln/evaluate/keys_apk.go) (`Provisional`), `GateMiss` of
[enforce.go](../../../internal/vuln/enforce/enforce.go), `artifact` of [artifact.go](../../../internal/proxy/artifact.go), which holds the
fill.

Context: an advisory names the source package (Q-APK-66). Where an upstream's index leaves the origin (`o:`) out, only the package's own
data name it, and those are there after the fetch. The indexes `main` and `community` of Alpine v3.25 name an origin in each of their
28,645 entries [V].

| Option | For | Against |
|---|---|---|
| **(a) The check says that its answer is provisional, and the client is answered from the stored file (chosen)** | The first download and every later one answer alike, with the reason (R-VULN-016); the mechanism is the one of the strict malware gate (R-MAL-015) | With such an index the first download of a package starts after Quader has the whole file |
| (b) The name stands for the origin | Nothing waits | The check and the stored version answer differently for a subpackage |
| (c) Every first download waits | One rule | Indexes that name their origins would pay for those that do not |
| (d) The answer is cut when the evaluation of the stored file blocks it | Nothing waits | A broken transfer that does not say why |

**Choice:** (a). A package already refused by its name is not fetched, as before. A package in a directory that names no branch is compared
with nothing and holds nothing. **Applied in the spec:** R-APK-023, [vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-015.

### Q-APK-16630 · An index is read by its sizes, whoever wrote it

Status: **Decided by the development agent on 2026-12-26** (package SRF-APKREMOTERATIO-1) — selected from the options below; it stands until
the owner objects. **Built:** `Open` and `bounded` of [apkindex.go](../../../internal/formats/apk/apkindex/apkindex.go), `OpenIndex` of
[decode.go](../../../internal/formats/apk/adb/decode.go), `ReadLimits` of [dirindex/bounds.go](../../../internal/formats/apk/dirindex/bounds.go),
`readFrame` of [merge.go](../../../internal/formats/apk/merge.go). R-APK-015, R-APK-018. Amends Q-APK-1592.

Context: an upstream's index was held to a compression ratio of 100:1 beside its sizes, Quader's own no longer (Q-APK-1592). A remote of
another installation's repository could so refuse a directory that installation serves within its bounds, and with it every package of it.

| Option | For | Against |
|---|---|---|
| **(a) No ratio for an index (chosen)** | Every index within the sizes is read. The sizes hold what a read costs: 64 MiB as sent, 64 MiB uncompressed, 256 MiB decoded, each charged to the memory guard | None found |
| (b) A larger ratio | One number | Any number below what the compression can reach refuses a directory within its sizes, more rarely and harder to explain |
| (c) The ratio stays for an upstream's | No change | How well a directory compresses is no sum: nobody who publishes into it can be told that it goes too far |

**Choice:** (a). One reader opens every index. A signature member is held to a signature's 64 KiB and the end of its tar, as in a package,
no longer to the index's 64 MiB. A package keeps its ratio (R-APK-003, R-APK-004). The connection test's bounds (Q-APK-44) lose the
ratio too. Alpine v3.25 `main` and `community` and OpenWrt 25.12.6 `packages`, in the forms each has, are read as before: every entry,
none left out [V, copies of 2026-12-23].

### Q-APK-16631 · A fetched package an upload would refuse for its entry is served and marked, and its texts are not kept

Status: **Decided by the development agent on 2026-12-26** (package SRF-APKFILLINFO-1) — selected from the options below; it stands until
the owner objects. **Built:** `entry` and `named` of [upload.go](../../../internal/formats/apk/upload.go), `recorded` and `fetched` of
[remote_fill.go](../../../internal/formats/apk/remote_fill.go). R-APK-013, R-APK-015, R-APK-022, R-APK-023. Narrows Q-APK-36.

Context: an upload is held to the size of its entry and to the lines apk reads (R-APK-013). A remote's fill recorded what a package declares
without either rule.

| Option | For | Against |
|---|---|---|
| **(a) The file is stored, served and marked, and its row keeps what names it (chosen)** | A client gets what its distribution publishes. Every row of `apk_packages` stays within the rule of an upload. The mark is the one of the other formats ([Q-STOR-2210](../storage.md#q-stor-2210--a-remote-marks-a-file-an-upload-would-refuse-and-no-copy-takes-it)) | The version's page shows nothing of what such a package declares |
| (b) The fill refuses the file | One rule for both roads | The rule is about what Quader keeps and lists, not about what a client may have: the upstream's index lists the package |
| (c) The row as before, and each of its readers bounded | The page shows the whole package | Every reader of the table, now and later, needs a bound of its own |

**Choice:** (a). The mark holds the code of the upload's refusal.

**One text is kept, the origin, when it is a package's name** (R-APK-005, at most 128 bytes). The advisories name source packages: without
its origin a subpackage would be judged by another name than its source's. A name is bounded, so keeping it costs the rule nothing. An
origin of another form is left empty, and the file is matched by its own name, as one that names none (R-APK-023).

The rows of the upstream's index are not touched: an index is held to its own bounds (R-APK-015). A package stored before this rule keeps
its row until it is fetched again.

### Q-APK-22660 · A v3 package's data are held to the file list of its ADB block

Status: **Decided by the development agent on 2026-12-26** (package GAP-15) — selected from the options below; it stands until the owner
objects. **Built:** `fileList` of [files.go](../../../internal/formats/apk/adb/files.go). R-APK-004.

Context: a v3 package's identity is the SHA-256 of its ADB block, which lists the files with their hashes. The reader did not compare the
`DATA` blocks with that list, so the identity said nothing about them.

| Option | For | Against |
|---|---|---|
| **(a) Each block is the next listed file with content, of its size and hash, and none is missing (chosen)** | What is stored is what the identity stands for. One pass while the bytes stream into the store, nothing kept: the list is walked in the ADB block already in memory | A writer that orders its blocks otherwise is refused; both writers seen, OpenWrt's build and `apk mkpkg`, follow the list |
| (b) Each block's hash alone, in any order | Takes any order | A missing or a repeated block needs a note per file, up to millions of them |
| (c) A check by a job after the store | The upload is not slowed | The package is served before it is checked |

**Choice:** (a). The check costs one hash more over the content. The walk looks at no more directories and files than the ADB block has
bytes, plus 4,096.

### Q-APK-22661 · A stored index the new keys do not verify is fetched again before the answer

Status: **Decided by the development agent on 2026-12-26** (package GAP-15) — selected from the options below; it stands until the owner
objects. **Built:** `indexAgain` of [handlers_remote.go](../../../internal/formats/apk/handlers_remote.go), `RemoteFetcher.MetadataSince`
([ADR-925](../../decisions.md#adr-925--a-format-asks-for-a-document-the-upstream-was-asked-for-after-a-given-time)). R-APK-016, R-APK-018. Completes Q-APK-37.

Context: an upstream moves to a new key, and an administrator changes `apk.upstreamKeys`. The stored index is signed with the old key, and
its period (600 s by default) held the new one back.

| Option | For | Against |
|---|---|---|
| **(a) The index counts as expired until the upstream was asked for it after the change (chosen)** | The first request brings the new index. An index the new keys verify costs no fetch. Nothing new is stored: the change's time and the document's own are there | An upstream that still signs with a key taken out is asked once more per index |
| (b) The change drops the remote's documents, as Hex's does (`UpstreamEvidence`, [Q-REPO-721](../repositories-and-proxy.md#q-repo-721--only-hex-declares-settings-its-documents-are-checked-with)) | A mechanism that exists | A key added beside the old ones costs a fetch of every index, and an offline remote loses them |
| (c) Wait for the period, or an administrator's invalidation | No code | `502` for up to the period after a correct change |

**Choice:** (a). The time of the change is the repository's last update, whichever setting it changed, plus 10 seconds, in which another
replica may still check a fetch with the keys before it; until they are over, each request of an index the keys do not verify may ask the
upstream. An answer the keys refuse is not stored and is asked for again as any refused answer is ([Q-REPO-744](../repositories-and-proxy.md#q-repo-744--a-replica-remembers-for-five-minutes-that-it-refused-a-file)). A caller who may not fill the remote, and an offline remote, cause no fetch.

### Q-APK-29940 · A remote member fetches its index only for a caller who may read the index

Status: **Decided by the development agent on 2026-12-27** (package GAP-63) — selected from the options below; it stands until the owner
objects. **Built:** `packageMember` and `vmember.fetches` of [virtual.go](../../../internal/formats/apk/virtual.go). R-APK-019, R-AUTHZ-008.

Context: a package file of a virtual repository is served from the member whose index entry the merge keeps. A caller whose grants name
packages reads no index (Q-AUTHZ-457), and an index lists every package of its directory.

| Option | For | Against |
|---|---|---|
| **(a) The member's stored index, never a fetch (chosen)** | What is fetched follows the rule of the remote addressed directly: its index only for a caller who may read and fill the index's path, and the package where a stored entry lists it. The upstream gets one request, for the package the grant names | A package of a directory whose index nobody read yet is `404`, the answer of a package that does not exist |
| (b) Fetch it for a caller who may fill the package | The first request finds the package | A grant on one package makes the remote fetch and store the index of any directory the request names; the same request at the remote does not |
| (c) Ask the remote members for the file, without an index | No index needed | The entry that won is unknown, so another member's package of the same version could be served |

**Choice:** (a). An apk client reads the index before a package, so a caller who installs is one who reads the index; the grant by name serves
direct downloads. A stored index counts whatever its age, as at the remote, and the package is held to its entry (Q-APK-51). The comparison
is about what is fetched: the answer is the virtual repository's own `404`, and the remote addressed directly words its answer itself.

### Q-APK-37450 · The setup's lines name the directories the repository holds, a release by the host's

Status: **Decided by the development agent on 2026-12-28** (package GAP-78) — selected from the options below; it stands until the owner
objects. **Built:** [setup_dirs.go](../../../internal/formats/apk/setup_dirs.go), the templates of
[setup.go](../../../internal/formats/apk/setup.go), `setupUnits` of [setup_facts.go](../../../internal/api/v1/setup_facts.go).
R-APK-021. Replaces the choice of Q-APK-59.

Context: the setup's data can carry facts of the repository since Q-ARCH-1346, among them the units of its index state, which for apk are
the architecture directories.

| Option | For | Against |
|---|---|---|
| **(a) A line per directory, one of a release written with the host's release, for its own distribution alone (chosen)** | A host reads every directory meant for it and none of another release; the snippet stays right after an upgrade of the host | A host of a release the repository holds nothing for gets a line without an index (H-5174) |
| (b) Every directory as it is stored | What is written exists | A repository with `v3.24/main` and `v3.25/main` gives each host both, so a host installs packages of another release |
| (c) A choice of the directory on the page, as RPM's folder | One line, picked | A question in the plain path that the host's release answers; a repository of two directories needs two runs |

**Choice:** (a). `edge` and `latest-stable` are Alpine's rolling directories: named only where no release has the same directory, so that no
host mixes them with its release. A snippet has at most 16 lines and says in a comment how many directories it leaves out. A virtual
repository keeps no index of its own (Q-REPO-682), so its directories are those of its local members the caller may read; a remote
member's are the distribution's lines, which the snippet rewrites. No request names a directory (`SetupRoot`).
**Applied in the spec:** R-APK-021; [architecture.md](../architecture.md) R-ARCH-008 (`SetupRepo.Units`).

### Q-APK-37451 · A version names a fact once where its files agree, else per file

Status: **Decided by the development agent on 2026-12-28** (package GAP-78) — selected from the options below; it stands until the owner
objects. **Built:** `metadataOf` of [view.go](../../../internal/formats/apk/view.go),
[apk-facts.ts](../../../web/src/app/views/packages/apk-facts.ts). R-APK-022.

Context: a version has one file per architecture directory. Each is a build of its own: its size, its build time and its dependencies
(`so:libc.musl-x86_64.so.1`) differ as a rule, its origin or licence where two sources were built under one name.

| Option | For | Against |
|---|---|---|
| **(a) A fact at the top of the metadata where every file declares it alike, else in each file that declares it; of a relation the shared entries at the top, the rest in the files (chosen)** | Nothing is shown as every file's that is one file's; a version whose files agree reads as before | A reader of the metadata looks in two places |
| (b) Every fact in every file | One place | The page and the answer repeat ten facts per architecture |
| (c) The first file's facts and a mark that others differ | Small | The difference is what the reader wants to know |

**Choice:** (a). The page writes one row per fact, each value after its architectures (`aarch64: 4.4 MiB · x86_64: 4.6 MiB`), and a group
of relations per file as a conda version's page does (Q-CONDA-66); files below different directories are named by the whole directory. A
commit that differs stands behind its file's checksums button (R-UI-283). The licences are those of every file.
**Applied in the spec:** R-APK-022.

### Q-APK-37452 · A `noarch` package of a feed is recorded as `noarch`

Status: **Decided by the development agent on 2026-12-28** (package GAP-78) — selected from the options below; it stands until the owner
objects. **Built:** `recordedAt` and `isFeed` of [remote_fill.go](../../../internal/formats/apk/remote_fill.go). R-APK-015. Amends the
choice (a) of Q-APK-51.

Context: the last name of an OpenWrt directory is a feed (`base`), so a `noarch` package stood under the architecture `base` beside
neighbours of `x86_64`.

| Option | For | Against |
|---|---|---|
| **(a) `noarch`, where OpenWrt's `packages.adb` alone lists the package (chosen)** | The index names the tree: Alpine's clients never read `packages.adb`; the table allows `noarch` | An Alpine tree that serves only `packages.adb` would count as feeds; no client could use it |
| (b) `noarch`, where the directory's name is no known architecture | No look at the index | A list of architectures to keep; a new one of Alpine's would be recorded wrongly |
| (c) The architecture of the directory's neighbours | Filters by `x86_64` find it | A guess from other packages, which changes with what was fetched first |

**Choice:** (a). A stored package that is read again keeps the architecture it was recorded under, as its indexes may name it no more.
**Applied in the spec:** R-APK-015.

### Q-APK-45340 · What a v3 package decodes to is charged until its request ends

Status: **Decided by the development agent on 2026-12-28** (package GAP-55) — selected from the options below; it stands until the owner
objects. **Built:** `ReadPackage` of [decode.go](../../../internal/formats/apk/adb/decode.go), `publish` of
[upload.go](../../../internal/formats/apk/upload.go), `Inspect` of [format.go](../../../internal/formats/apk/format.go), `InspectFill` of
[remote_fill.go](../../../internal/formats/apk/remote_fill.go). R-APK-004, R-APK-013, R-APK-015.

Context: the ADB block of a v3 package may take 64 MiB and its package info decode to 256 MiB (Q-APK-82). An index was charged for the same
(Q-APK-83), a package was not. What the reader returns refers to the block, and the commit of the package reads it.

| Option | For | Against |
|---|---|---|
| **(a) Charged as it is read; given back when the upload or the check ends, for a remote when the fetch ends, at once where the package is refused (chosen)** | The guard counts what is held, for as long as it is held; the rule of an index | A commit that waits holds the charge, as it holds the memory |
| (b) Charged for the length of the read | The shortest charge | The commit goes on to use what is no longer counted |
| (c) A smaller bound for a package, no charge | No refusal for want of room | Many uploads at once still add up, and the bound would refuse packages that are read today |

**Choice:** (a). A small package is charged one step of 256 KiB. A v2 package is not charged: its reader keeps the `.PKGINFO` alone, at most
1 MiB (R-APK-003).

**Applied in the spec:** R-APK-004, R-APK-015.

### Q-APK-45341 · The copies of a merge are charged by their sizes, before they are made

Status: **Decided by the development agent on 2026-12-28** (package GAP-55) — selected from the options below; it stands until the owner
objects. **Built:** `mergeDirectory` and `fileMerge` of [merge.go](../../../internal/formats/apk/merge.go), `render` and `release` of
[virtual.go](../../../internal/formats/apk/virtual.go), `Buffer` of [buffer.go](../../../internal/formats/apk/apkfile/buffer.go), `WriteIndex`
of [adb/write.go](../../../internal/formats/apk/adb/write.go), `Write` of [apkindex.go](../../../internal/formats/apk/apkindex/apkindex.go).
R-APK-018, R-APK-025. Narrows H-5081.

Context: a merge charged the members' entries (Q-APK-83). Its own copies were not charged: which entry wins, the list of a file, the
uncompressed index and the file itself. The writers grew their buffers by copying, so an index took several times its size while it was
written.

| Option | For | Against |
|---|---|---|
| **(a) Each copy is sized from its entries, charged and then made once at that size; only the compressed file grows, and is charged as it does (chosen)** | The guard is asked before the memory is taken; an index is written without a second copy of itself; a `Packages.adb` past its format's bound is refused before anything is built | The writers walk the entries once more to add up their sizes |
| (b) A multiple of the members' files | One line | Wrong for a file that compresses well, as for the readers (Q-APK-83) |
| (c) One merge at a time in a replica | No sizes to know | Requests for unrelated directories wait for each other |

**Choice:** (a). What a file is built from is given back when the file is written; the files and the winners when the request is answered. A
merge the rendition cache keeps is a copy the cache counts within its own bound. The cut of an endpoint (R-APK-025) uses the same merge and
is charged the same way. The job that builds a local directory's indexes is charged to its run ([Q-ARCH-179560](../architecture.md#q-arch-179560--every-process-that-runs-jobs-has-a-memory-guard)).

**Applied in the spec:** R-APK-018.

### Q-APK-45390 · One table dates the merged and the cut indexes for every replica

Status: **Decided by the development agent on 2026-12-28** (package GAP-52) — selected from the options below; it stands until the owner
objects. **Built:** `serveDated` of [virtual.go](../../../internal/formats/apk/virtual.go), `docstamp.Of`
([docstamp.go](../../../internal/formats/docstamp/docstamp.go)), the table `document_stamps` (migration 00397). Amends Q-APK-47; closes the gap
that each replica dated by its own clock.

Context: each replica kept the dates of the merges it made. A client that moved between replicas got a full answer of bytes it held, or `304`
for a change another replica had dated later. A merge a replica kept also kept its first date: after an answer without a member that failed,
the full index came back with the date it had before, and the client kept the shorter one. A client may ask with a date of its own and not
with the `Last-Modified` it was given, so a date must never be older than the moment its bytes replaced others.

| Option | For | Against |
|---|---|---|
| **(a) A row per document in the database: the SHA-256 of the bytes last served and their date, by the database's clock; other bytes are dated anew, at least a second later (chosen)** | One order of dates for every replica; bytes that come back are newer than what was served in between | One read by key at each answer of an index, one write at a change |
| (b) A row per document and content, each content with one date for good | No write when bytes come back | Bytes that come back carry their old date, and the client keeps the others |
| (c) `304` only where the client's date is the document's | A date per content would do | A client that asks with a date of its own would never get `304` |

**Choice:** (a). The date is asked at the answer, not when the merge is made, so a kept merge has none of its own and a package request asks
for none. A document is a file of a directory on an endpoint and, for a virtual repository, the members the caller reads with the rights to fill
them: callers of different views would otherwise take turns in dating one row and never get `304`
([H-5185](#h-5185--a-caller-whose-view-of-a-virtual-directory-changes-may-keep-the-index-of-the-earlier-view)). The endpoint's rules are no
part of it, so a rule that is taken back dates the cut anew. A row goes 30 days after its date; the same bytes are then dated anew, which
costs a client one full answer. The table is `transient`: after a restore every document is dated anew. **Applied in the spec:** R-APK-018,
R-APK-025, H-5185; [composer.md](composer.md) Q-COMPOSER-15390.

### Q-APK-53340 · A first publish asks the upstream for its directory's index where the remote stored none

Status: **Decided by the development agent** on 2026-12-28 (package GAP-20) — selected from the options below; it stands until the owner objects.
Which directories are asked: Q-APK-8190.

Context: by Q-APK-50 the shadowing check read stored rows alone. A remote nobody had used yet answered "not served" for every name, and a
`deploy` holder's first upload of a public name passed.

| Option | For | Against |
|---|---|---|
| (a) Where no index of the upload's directory is stored, a probe of each of the directory's indexes (Q-APK-38) in turn; the first that is there is fetched through the remote and stored, and its rows decide (chosen) | Asks where the name would be listed; the index is verified, bounded and charged as every fetch of it is; of a directory the upstream lacks nothing is stored, and the replica remembers the absence ([Q-REPO-8170](../repositories-and-proxy.md#q-repo-8170--the-check-asks-for-a-directorys-indexes-once-shares-the-requests-and-remembers-a-directory-the-upstream-lacks)) | The first upload into a directory waits for one fetch; an upstream that answers `403` for a missing file makes it `503` until the name is claimed or a holder of `manage` uploads |
| (b) The fetch alone, without the probes | One request less | The engine answers a remembered `404` from Valkey, which may never admit a write (R-ARCH-030) |
| (c) A job per directory, as Helm's and CRAN's index has | The wait of Q-REPO-270 as it is | A job kind, and a table for the directories an upstream lacks |
| (d) Every directory of the tree | Finds a name anywhere | A tree has no list of its directories |

**Choice:** (a). The fill is the system's, `system:mirror` as for the other formats' index fills: the publisher needs no cache-fill right, and
its budget pays nothing. A stored index of any age counts as read; since [Q-REPO-192010](../repositories-and-proxy.md#q-repo-192010--the-check-renews-a-stored-index-before-it-answers-not-served)
it is renewed first where it is past its period. A change of the
configuration asks as a publish of the first file the local member holds of each name
([Q-REPO-8360](../repositories-and-proxy.md#q-repo-8360--a-configuration-change-has-the-directories-of-the-held-names-read-with-the-remotes-stored-settings); until 2026-12-29 it read stored rows alone). **Applied in the spec:** R-APK-019; R-REPO-048
([ADR-940](../../decisions.md#adr-940--a-name-server-names-the-indexes-beside-a-published-path), [ADR-945](../../decisions.md#adr-945--a-name-server-names-every-index-set-a-publish-has-to-have-read)).

### Q-APK-61900 · A refused index of a directory is passed over, and is missing only with a proof

Status: **Decided by the development agent** on 2026-12-29 (package SRF-INDEXFORMREFUSED-1); it stands until the owner objects.

A directory's three indexes (Q-APK-38) are read by the rule of
[Q-CONDA-69390](conda.md#q-conda-69390--a-refused-form-of-a-subdirs-index-is-passed-over-and-is-missing-only-with-a-proof), whose options
and reasons hold here.
**Choice:** (a) of that decision. None of the three is a form every client falls back to, so each may be absent with the proof;
`packages.adb.asc` is no index, and its refusal stays the answer. The catalogue reads the directories of `apk.directories` as Conda's
reads its subdirs: a refused one is skipped beside a read one, and beside stored copies past their period after the one request for the
smallest of them. A name, or a version a download asks for, that the read ones do not list is answered with the refusal. A search or a
lookup spends at most three requests of the catalogue's budget a named directory before the refusal is its answer: 192 for the 64 a remote
may name, as far as the budget reaches. Of a directory they take the index the repository stores, whichever of the three, without a
request, and one within its period before one past it. Where none is stored they ask for the three in the order of Q-APK-38 until one is
there; a mirror pass and a download's run read all three. A directory the upstream refuses or lacks is remembered as Conda's subdirs are
([Q-CUR-18550](../remote-curation.md#q-cur-18550--the-catalogue-remembers-a-folder-the-upstream-refuses-or-does-not-have)),
so a call the budget stopped is followed by one that asks for the others. A mirror pass skips none: it would keep less than its directories
name, so the refusal ends it, and it neither reads nor writes such a note. **Applied in the spec:** R-APK-015, R-APK-017.

### Q-APK-71250 · A package is fetched only by an index the keys in force verify

Status: **Decided by the development agent** on 2026-12-30 (SRF-APKSTALEROWS-1) — selected from the options below; it stands until the owner
objects. **Built.** R-APK-015, R-APK-016. Completes Q-APK-37 and Q-APK-22661.

Context: a change of `apk.upstreamKeys` held an index to the new keys when it was served. A package is vouched for by the rows the remote
keeps of an index, whose record names the keys that verified it.

| Option | For | Against |
|---|---|---|
| (a) A row counts only where the keys in force verified its index; the gate of a package holds the indexes to them as a request for an index does (chosen) | One rule for an index and a package. An added key costs no fetch, and nothing new is stored: the record has the hash of the keys | A package after a change may cost the verification of its directory's indexes |
| (b) The change drops the remote's indexes and rows | No condition at the reading | A key added beside the old ones costs a fetch of every index, and an offline remote loses them |
| (c) Leave the packages to the check of the index | Nothing to build | The packages follow other keys than the index beside them |

**Choice:** (a).

**Rationale:** the keys are the remote's whole trust in its upstream, so a package may rest on no index they do not verify. An index they do
not verify is passed over for the directory's next one; the `502` is the answer only when they verify none, since `404` would say that the
package does not exist. A package whose rows went while it was fetched is no wrong file of the upstream's: it is answered with `503` and a
`Retry-After`, and no refusal is remembered. A package the remote stored is served as before: Quader's own permissions decide on it.

**Applied:** `ApkRemoteFileEntries` of [apk_remote.sql](../../../internal/meta/postgres/queries/apk_remote.sql), `listedFile` of
[remote.go](../../../internal/formats/apk/remote.go), `verifiedNow` of [handlers_remote.go](../../../internal/formats/apk/handlers_remote.go),
`fetchedAt` of [remote_fill.go](../../../internal/formats/apk/remote_fill.go); `RefusedForms.EachFound` hands on a form's path and the
failure of its read.

### Q-APK-82790 · A package's scripts are read in the pass that reads the package

Status: **Decided by the development agent on 2026-12-31** (package SRF-INSTALLSCRIPTS-4) — selected from the options below; it stands
until the owner objects. **Built:** `Package.Scripts` of [apkfile.go](../../../internal/formats/apk/apkfile/apkfile.go) and
[adb/decode.go](../../../internal/formats/apk/adb/decode.go).

| Option | For | Against |
|---|---|---|
| **(a) Both readers keep the text in their one pass, at the upload and at the fill (chosen)** | No second read, no job and no state between; the scripts stand in the part of the file that is read whole anyway | The readers hold up to 128 KiB of each of seven scripts until the commit; of a v3 package they are charged to the replica's memory guard with the rest (Q-APK-45340) |
| (b) The names at the ingestion, the text by a job | Less is held in the pass | A job for bytes that are in hand, and a page that says for seconds that the scripts are being read |

**Choice:** (a). **Applied in the spec:** R-APK-11560, R-APK-003, R-APK-004.

### Q-APK-82800 · A script Quader cannot show refuses no package

Status: **Decided by the development agent on 2026-12-31** (package SRF-INSTALLSCRIPTS-4) — selected from the options below; it stands
until the owner objects. **Built:** `ScriptSet` of [apkfile/scripts.go](../../../internal/formats/apk/apkfile/scripts.go).

| Option | For | Against |
|---|---|---|
| **(a) A script past the bound, a program and a link are named with what they are; scripts that do not fit together are `unread` (chosen)** | What a valid package is stays R-APK-003's and R-APK-004's; the page never shows a part as the whole | The page has no text of such a script |
| (b) The package is refused | Nothing unread is stored | A display's bound would decide what may be installed |

**Choice:** (a). **Applied in the spec:** R-APK-11560.

### Q-APK-82810 · A file whose scripts nothing read is pending

Status: **Decided by the development agent on 2026-12-31** (package SRF-INSTALLSCRIPTS-4) — selected from the options below; it stands
until the owner objects. **Built:** `Describe` of [view.go](../../../internal/formats/apk/view.go).

| Option | For | Against |
|---|---|---|
| **(a) The page says nothing of the scripts until those of every file are read (chosen)** | "None" is said only of a file that was read; the rule of every format ([Q-UI-68050](../api-and-ui.md#q-ui-68050--the-scripts-a-package-file-carries-are-one-facility-of-the-host)) | A file stored without its scripts stays without them until it is stored again |
| (b) A job reads the stored files | Every file is read | A job for an installation nobody has: every upload and every fill reads the scripts |

**Choice:** (a). **Applied in the spec:** R-APK-11560.

### Q-APK-82820 · Only the scripts apk runs are named

Status: **Decided by the development agent on 2026-12-31** (package SRF-INSTALLSCRIPTS-4) — selected from the options below; it stands
until the owner objects. **Built:** `ScriptOrder` of [apkfile/scripts.go](../../../internal/formats/apk/apkfile/scripts.go).

Context: a control member may hold further entries whose names start with a dot, which are no scripts of the package [V].

| Option | For | Against |
|---|---|---|
| (a) Every entry with a dotted name is listed by its own name | Nothing of the control member is left out | The page would say of a file no machine runs that it runs as root |
| **(b) The seven names apk runs (chosen)** | What the page says is true, and both generations name the same | A name a later apk adds needs a line in Quader, as a slot of the v3 schema does |

**Choice:** (b). **Applied in the spec:** R-APK-11560.

### Q-APK-93760 · A signature's key name is no longer than a file name

Status: **Decided by the development agent on 2027-01-01** (package SRF-APKV3CHARGE-1) — selected from the options below; it stands until
the owner objects. **Built:** `ParseSignatureName` of [signature.go](../../../internal/formats/apk/apkfile/signature.go). Test (unit):
`TestR_APK_003_AKeysNameIsAFileName`. R-APK-003, R-APK-007.

Context: a v2 signature names its key in the name of its entry. Quader keeps that name with the package's row and names an index's keys in a
refusal. A v3 signature names its key by an identifier of 16 bytes.

| Option | For | Against |
|---|---|---|
| **(a) At most 255 bytes; a longer name is no signature's, and the package or the index is refused (chosen)** | The name is that of a file in `/etc/apk/keys`, and no file name on a client's disk is longer: no usable signature is refused | None found |
| (b) The name is cut where it is kept | No package is refused | A name that is no key's stands in the row |
| (c) The bound of the tar reader alone | No rule of its own | What a row holds then follows from how an archive is read |

**Choice:** (a). The package's and the index's reader share the function. Alpine's own indexes name a key of 51 bytes [V].

### Q-APK-93770 · A failed member answers for a package it could hold for the caller

Status: **Decided by the development agent on 2027-01-01** (package SRF-APKMEMBERFAIL-1) — selected from the options below; it stands until
the owner objects. **Built:** `packageMember` and `vresult.failed` of [virtual.go](../../../internal/formats/apk/virtual.go). Tests (unit):
`TestR_APK_019_AFailedMemberAnswersWhereNoOtherListsThePackage`, `TestR_APK_019_AFailedIndexKeepsNoOtherMemberFromServing`. R-APK-019,
R-REPO-019 step 7.

Context: a package file is looked up in the merge of its directory, which leaves out a remote member that could not be asked
(R-REPO-020). The merge over the indexes the caller reads can hold members the package's own plan does not have.

| Option | For | Against |
|---|---|---|
| **(a) The first failed member of the package's plan that would let the version in, and that the caller may fill or that stores the file (chosen)** | The rule of every format: a `404` is said of what every member was asked for; a failure is told of no member the caller may not read the package in | One more look at the member's cache, for a caller who may not fill it |
| (b) Every failed member of the plan | No further look | A package that a claim or the delivery rules hold back would answer a failure for as long as the upstream is away, and `404` or the rules' refusal afterwards |
| (c) Every failed member of the merge | The simplest | The answer would speak of a member the caller may not read the package in |

**Choice:** (a). Where every member of the first merge failed, the second one is made all the same: it can hold a member the first did not.

### Q-APK-108070 · The directories of the tree and those a mirror keeps are two settings

Status: **Decided by the development agent** on 2026-12-29 (package SRF-APKDIRSETTING-1) — selected from the options below; it stands until
the owner objects. **Built:** `directories` of [settings.schema.json](../../../internal/formats/apk/settings.schema.json), `namedDirsOf` of
[read_index.go](../../../internal/formats/apk/read_index.go), `MirrorPlan` of [mirror.go](../../../internal/formats/apk/mirror.go),
`validateAPKMirror` of [validate_apk.go](../../../internal/repository/validate_apk.go), `checkDelegatedAPKDirectories` of
[validate_mirror.go](../../../internal/repository/validate_mirror.go). Tests: `mirror_test.go`, `remote_test.go`, `catalogue_read_test.go`
(unit, `internal/formats/apk`), `validate_apk_test.go`, `mirror_format_test.go` (unit, `internal/repository`), `apk-directories.spec.ts`
(web unit).

Context: an apk tree names no list of its directories. Quader needs one for two purposes: what it reads of the tree (the lookup, the
comparison of a name's first publish, the connection test), and what a mirror copies whole.

| Option | For | Against |
|---|---|---|
| (a) One list, shown in both modes | One field | On a mirror a click that names a directory starts a copy of it; one list is looser for the mirror where it is longer and stricter for the check |
| **(b) Two settings: `apk.directories`, the tree's, and `apk.mirror.directories`, those a mirror keeps whole (chosen)** | One meaning per field, per rule of a restore ([Q-REPO-8300](../repositories-and-proxy.md#q-repo-8300--a-restored-list-of-an-alpine-remotes-directories-closes-the-remote-only-where-a-mirror-would-keep-a-directory-taken-off-and-is-reported-otherwise)), per sentence of the manual | A mirror of a directory outside the defaults names it twice |

**Choice:** (b). In effect is the stored list, else the preset's, else the schema's default. A preset names its list as `settingDefaults` of
`GET /api/v1/formats`, which a form shows and nothing stores, so a release that moves a preset's directories moves those of its remotes. An entry of
`apk.mirror.directories` outside the list in effect answers 422 at its pointer, also after a changed address or an emptied list. Both are
settings of a holder of `repositories:write-config`. `UpstreamPreset.SettingDefaults` is an addition to the format contract. **Applied in
the spec:** R-APK-017, R-APK-019; R-REPO-061.

### Q-APK-108080 · The connection test reads the tree's directories and offers likely ones

Status: **Decided by the development agent** on 2026-12-29 (package SRF-APKDIRSETTING-1) — selected from the options below; it stands until
the owner objects. **Built:** `ProbePaths` and `ProbeStage` of
[probe_directories.go](../../../internal/formats/apk/probe_directories.go), `ProbeHint` of
[probe_hint.go](../../../internal/formats/apk/probe_hint.go), `formats.ProbeCandidates` asked by
[probe.go](../../../internal/proxy/upstream/probe.go). Tests: `probe_directories_test.go`, `probe_candidates_test.go` (unit),
`TestR_APK_017_TheConnectionTestReadsTheTreesDirectories` (`apkremote`), `apk-directories.spec.ts` (web unit).

Context: an apk tree has no file that stands at every address. An address that ends at a release or at a repository works for a client and
has no directory of Alpine's whole tree.

| Option | For | Against |
|---|---|---|
| (a) The test tells, and offers nothing | No request beyond the probe | The person has to know the tree's layout |
| **(b) The test reads the directories in effect, lists them, and offers likely ones where none is named and the defaults are missing (chosen)** | An upstream that works is reported as one | One test asks for up to eight directories, each by up to three index names |

**Choice:** (b).

| The remote | What the test asks for, in order, until one answers |
|---|---|
| names directories | the first eight, each by its three indexes |
| names none, at a preset's address | the preset's probe |
| names none, at another address | Alpine's two, then `x86_64`, `main/x86_64`, `community/x86_64`, each by its `APKINDEX.tar.gz` |

`404`, `410` and a `403` without `Retry-After` go on to the next one; where none answers, the first answer is the test's. The one that
answers is verified and is the only one read whole. Each request has a time of its own, so several directories fail no slow upstream that
works. A named directory that is missing is shown and fails no test. An offer fills **Directories** by the person's click, never the mirror's list. The interface
`ProbeCandidates` is an addition to the format contract. **Applied in the spec:** R-APK-017; [architecture.md](../architecture.md)
R-ARCH-008; [api-and-ui.md](../api-and-ui.md) R-UI-288.

## What this does not cover

### H-5091 · The names in a v2 package's data member are not checked

Component: the v2 package reader (R-APK-003, Q-APK-4663). Subject: v2 packages uploaded to a local or fetched by a remote. Live with APK-2 and
APK-4. The data member is held to `datahash`, its tar is not read: a package whose data part names a second `.PKGINFO`, an install script or a
signature, or has an entry two programs could name differently (Q-ARCH-1600), is stored and served. What Quader shows and lists comes from
the control member alone. What makes it real: a program that takes a package's facts or scripts from its data part. What would end it:
reading every header of the data member, within bounds of its own.

### H-5081 · The local members of a virtual directory together may pass what one index can hold

Component: the merge of a virtual repository (R-APK-018). Subject: a directory several local members hold. Each member's directory is bounded
(Q-APK-1590), their sum is not: past the 256 MiB one ADB block addresses the virtual's `Packages.adb` of that directory answers
`409 apk_directory_full`, while its `APKINDEX.tar.gz`, its packages and the members go on (Q-APK-4661). What stays: a client that reads
`Packages.adb` gets no list of that directory until packages or a member are gone, and the publisher of the last package is not told. Live
since APK-5. What makes it real: a virtual repository over at least five local members whose directories of one path are nearly full, about
half a million packages of the size of Alpine's `community` together. Quader does not refuse an upload for the sum: an upload to one
repository would then depend on what its neighbours hold and would tell the uploader how full repositories are that the uploader cannot
read. What ends it: packages deleted, or a member taken out.

### H-4192 · A client cannot tell an endpoint's cut from the whole directory by its signature

Component: endpoint exposure (R-APK-025, Q-APK-74). Subject: a client of an endpoint with rules on a local or a virtual repository. The
cut indexes are signed with the keys that sign the whole directory on an endpoint without rules, so either verifies for a client of the
other; the signature binds the index to the repository, not to the endpoint. Live since APK-EP. What makes it real: an interception TLS
does not stop that hands a client the other endpoint's index; the client then lists packages the endpoint does not serve (their download
answers `404`) or misses some it does. What would end it: a key per endpoint, named by that endpoint's setup, as for RPM (rpm.md H-4178).

### H-5174 · A host of a release the repository holds nothing for gets a line without an index

Component: the setup (R-APK-021, Q-APK-37450). Subject: a host whose Alpine or OpenWrt release has no directory in a local or virtual
repository, such as an Alpine 3.25 host and packages below `v3.24/main` alone. Live since GAP-78, before it for every directory. The
snippet writes the host's release, and the API does not know the host; `apk update` reads an index the repository does not have. What
makes it real: hosts upgraded to a release before the team published for it. What would end it: a snippet that asks the repository for
the host's directory before it adds the line.

### H-4020 · On OpenWrt the token stands in a file

Component: the setup (R-APK-021). Subject: the OpenWrt client's credential. Live with APK-9. OpenWrt's apk sends only a URL's user
information, so the token stands in `/etc/apk/repositories.d/*.list`; the snippet makes the file readable by root alone, and apk masks the
password in its output [V-docker]. What makes it real: a backup or a support bundle of the router's `/etc` that carries the file.

### H-4021 · `edge`, `latest-stable` and own layouts are matched against no advisories

Component: the advisories (R-APK-023). Subject: packages whose upstream URL and directory name no `v<major>.<minor>`. Live with APK-6. OSV
has no record of `edge`, and `latest-stable` names no release. Such packages say `no_release`. What makes it real: a remote used through
`latest-stable` lines, or a local laid out without the branch.

### H-4022 · OpenWrt's packages have no advisory source

Component: the advisories (R-APK-023). Subject: every package of OpenWrt. Live with APK-9. OSV has no ecosystem of OpenWrt [V-live]. A
remote of `openwrt.org` says it is not scanned; a local repository or a mirror on another host says `no_release` (Q-APK-65). What makes it
real: a fleet of routers whose packages nobody checks elsewhere.

### H-4024 · apk 2.14 ignores an untrusted repository with a warning and exit 0

Component: the clients (R-APK-020). Subject: Alpine 3.22 hosts without the repository's key. Live with the format. `apk update` prints
`UNTRUSTED signature` and succeeds [V-docker], so a script goes on without Quader's packages, and with the distribution's where the names
overlap. What makes it real: a setup that skipped the key step, or a rotation the host missed.

### H-4025 · A v2 package is held to a SHA-1 identity

Component: the remote's check (R-APK-015), the check of the signature `apk-rsa`
([apkrsa.go](../../../internal/signatures/scheme/apkrsa/apkrsa.go),
[Q-SIG-512](../signatures.md#q-sig-512--an-apk-packages-signature-is-checked-over-its-control-member-with-the-data-held-to-its-datahash))
with the gates that pass it, and apk itself. Subject: Alpine's v2 packages, whose identity is the SHA-1 of the control member, which names
the data's SHA-256, and whose signature `.SIGN.RSA.`, the one Alpine's builders make, is over the same SHA-1. Live. A second control member
with the same SHA-1 and another `datahash` would pass apk's and Quader's check and read verified with Alpine's signature. What makes it
real: a chosen-prefix collision of SHA-1 placed in a package that Alpine's builders sign.

### H-4027 · `DSA` signatures are refused

Component: the remote's verification (R-APK-016) and the scheme (R-APK-024). Subject: an upstream index or a package signed with DSA, which
apk still accepts [V-doc]. Live with APK-4. What makes it real: an old private repository signed with a DSA key.

### H-4030 · An index signed by another key kind than RSA or ECDSA P-256 is not verified

Component: the signature check of a v3 index (R-APK-008, R-APK-016, Q-APK-23). Subject: a remote whose upstream signs `Packages.adb` with an
EC key of another curve or an Ed25519 key. Live with APK-4. Such a key has no key id in Quader, so no signature block matches and the
remote refuses the index; whether apk accepts such a key was not checked. What makes it real: an upstream that moves to another key kind.

### H-4036 · A name the upstream lists only in a directory Quader does not ask for is not found by the shadowing check

Component: the shadowing check (R-APK-019, Q-APK-8190). Subject: a local member's first publish of a name; a restore from the trash can that
gives it its first version again (compared as a publish of its first file,
[Q-STOR-8240](../storage.md#q-stor-8240--a-restore-and-a-copy-hand-the-shadowing-check-the-path-they-store)); and a configuration change
that puts a local member in front of a remote one (Q-REPO-502), which compares each held name as a publish of the first file the local
member holds of it
([Q-REPO-8360](../repositories-and-proxy.md#q-repo-8360--a-configuration-change-has-the-directories-of-the-held-names-read-with-the-remotes-stored-settings)):
where a remote member's upstream lists the name only in directories other than that file's own and those the remote names
(`apk.directories`, else its preset's, else `latest-stable/main/x86_64` and `latest-stable/community/x86_64` and the same two for the
file's architecture) and the remote has not stored such a directory's index. A remote at another address than a preset's that names no directory and whose tree has neither of those two
is compared with the file's own directory alone. Live with APK-5. apk names no list of a tree's directories. The name is not found, and the
publish or the change passes without the confirmation; the check runs at a name's first version in the repository (R-REPO-048), so a later
upload of the name is not compared, whichever directory it goes to. After a restore the directories a remote names are the backup's until
they are set again; the replay reports a list that changed since
([Q-REPO-8300](../repositories-and-proxy.md#q-repo-8300--a-restored-list-of-an-alpine-remotes-directories-closes-the-remote-only-where-a-mirror-would-keep-a-directory-taken-off-and-is-reported-otherwise)).
What makes it real: a name the upstream lists for another architecture than the upload's, or one of `edge/testing` or of an older branch, in a
directory no client has read through the remote yet; or a remote of another tree than Alpine's at its root that was saved without naming
its directories. The connection test says what a first upload is compared with until then, and offers `x86_64`, `main/x86_64` and
`community/x86_64` where it finds them. A host that reads that directory and the
local package's then gets the local package where it may have meant the upstream's. What would end it for such a remote: its directories
named in `apk.directories`.

### H-5210 · A directory an apk remote names that cannot be settled leaves every first publish of a name undetermined

Component: the shadowing check (R-APK-019, Q-APK-8190,
[Q-REPO-8240](../repositories-and-proxy.md#q-repo-8240--a-directory-the-check-could-not-settle-is-not-asked-for-again-for-the-time-its-answer-named)).
Subject: a first publish of a name, or a restore from the trash can of its first version, by a caller with `deploy` and without `manage`
into a local member that stands beside a remote member, where the upstream's answer for one of the directories the remote names, for a
default one of the upload's architecture (Q-APK-8190) or for the upload's own, is neither an index the remote verifies and reads nor `404` or `410` nor a `403` with the proof of
[Q-REPO-153590](../repositories-and-proxy.md#q-repo-153590--a-folder-the-upstream-refuses-counts-as-missing-only-with-a-later-read-of-the-same-upstream). Live with APK-5. Every first publish beside the remote
has the named directories read, so one of them that stays unsettled makes each first publish of a name that no stored index lists and that
the remote's delivery rules deliver `503 shadow_check_unavailable`, at every try and whichever directory it goes to. A restore is skipped
with the same code and its entries stay in the trash can. The package is not stored, and no name the remote delivers passes uncompared. A
holder of `manage` uploads the name, or claims it, and later versions of a name the repository holds ask nothing. With
`notFoundTtlSeconds: 0` no absence is noted (Q-REPO-8170): every first publish then asks again for each named directory the upstream lacks,
and is undetermined where they are not all answered within the check's 10 s. What makes it real: a named directory whose index no key of
`apk.upstreamKeys` verifies (a release or an architecture signed with another key than the remote holds) or whose index is larger than Quader reads; an
upstream that answers `401` for a directory, or `403` while the remote reads none of its indexes, as at an address of no preset whose tree
has neither default directory.
What would end it: a holder of `repositories:write-config` takes the directory out of `apk.directories`, adds its key to
`apk.upstreamKeys`, or names the directories the tree has.

### H-5185 · A caller whose view of a virtual directory changes may keep the index of the earlier view

Component: the dates of a virtual repository's merged indexes (R-APK-018, Q-APK-45390). Subject: a client whose caller gains or loses a
member of the virtual repository or the right to fill one, or whose repository takes a member back it had before. Live with APK-5. Each
view of the members has a date of its own, so the index of the new view can be older than the client's copy: a conditional request gets
`304` and the client keeps the earlier view until the new one changes. A request without a date ends it. Nothing is served that the caller
may not read: a package file is decided at each request. What makes it real: a client that asks with the date of its kept index right after
the change of a grant. What would end it: one date for all views of a directory, which costs a full index at each request that follows one
of another view.

### Q-APK-122410 · The connection test says what Quader refuses of an index, and what it left out

Status: **Decided by the development agent** on 2027-01-01 — selected from the options below; it stands until the owner objects.
R-APK-017.

Context: an index refused for its `pkgname-spec` reads, and apk takes it; entries that do not read are left out of an index that is taken.

| Question | Option | For | Against |
|---|---|---|---|
| The refused index | **(a) A code of its own, `apk_index_refused` (chosen)** | The sentence says that the refusal is Quader's and what it is for | One code more |
| | (b) `apk_index_unreadable` with the value in the message | No code | The screen's sentence says that apk does not read the index |
| The entries left out | **(a) Two facts of the passed stage, only where there are any (chosen)** | Whoever sets the remote up sees it; the other packages install | – |
| | (b) The stage fails | Nobody misses it | A remote that serves every other package looks broken |
| | (c) The log alone | Nothing to build | A project's Owner does not read the log |

**Choice:** (a) in each. The facts have the names CRAN's and Conda's tests use for the same. The reason of the first entry is cut at 300 bytes.

**Applied in the spec:** R-APK-017. Code: [remote_probe.go](../../../internal/formats/apk/remote_probe.go). Tests:
`TestR_APK_015_AnIndexThatSendsApkElsewhereIsRefused`, `TestR_APK_015_R_APK_018_AnUnreadableEntryCostsOnlyItself`,
`TestR_APK_017_TheConnectionTestVerifiesTheProbesIndex`, a case R-APK-017 of `connection-test.spec.ts`.
