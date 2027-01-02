# Cargo registries

Status: specified on 2026-12-17 for block D's Cargo row; built but for one part of R-CARGO-015 (a leading `sparse+` is not removed when
the URL is saved). The format with its class `local`: R-CARGO-001 to R-CARGO-014 and R-CARGO-026 for a local
repository; the class `remote`: R-CARGO-015 to
R-CARGO-018; the class `virtual`: R-CARGO-019, R-CARGO-020 and the virtual's search of R-CARGO-014; the view data, the
advisories, the dependencies, the cleanup's lines and the exposure: R-CARGO-024, R-CARGO-025 and R-CARGO-023's data; the
setup, the guide and the screens: R-CARGO-022 and R-CARGO-023; the e2e set `cargo`: R-CARGO-021 and R-CARGO-027.
One part changes the platform: a bare token on Cargo's routes. Facts marked [V] were read in the code at `9c2924ad3` (2026-12-17).

This page specifies how Quader serves Rust crates: the format `cargo` with the classes `local`, `remote` and `virtual`; the sparse index
Cargo reads (`config.json` and one index file per crate); the web API Cargo publishes, yanks and searches through; how a remote reads
crates.io, whose index, files and API live on three hosts; how a virtual repository merges its members' index files; the screens, the
setup and the tests. Mechanisms shared by all formats are owned by other pages and only refined here:

| Topic | Owner |
|---|---|
| Repository model, classes, keys, patterns, the virtual resolution, claims and pins, the deploy target | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-003, R-REPO-019 to R-REPO-023) |
| Remote request path, flights, periods, the negative cache, integrity against announced digests, presets, probes, the shadowing check, mirrors, a version the upstream no longer offers | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-024 to R-REPO-029, R-REPO-041, R-REPO-048, R-REPO-050 to R-REPO-052, R-REPO-062, R-REPO-065, R-REPO-079) |
| Ingestion, items, raw deploy, copy and move, the trash can, quotas, signed download links | [storage.md](../storage.md) (R-STOR-003, R-STOR-007, R-STOR-015, R-STOR-019, R-STOR-022, R-STOR-071) |
| Credentials, the 401 challenge | [identity-and-authentication.md](../identity-and-authentication.md) (R-AUTH-001, R-AUTH-002) |
| Actions, name and path patterns, the cache fill, virtual repositories, hidden existence, visibility | [authorization.md](../authorization.md) (R-AUTHZ-005, R-AUTHZ-006, R-AUTHZ-008, R-AUTHZ-009, R-AUTHZ-016, R-AUTHZ-033) |
| Yanked versions, the fetch of a version, the dependencies of a version, client setup, guides | [api-and-ui.md](../api-and-ui.md) (R-API-030, R-API-079, R-API-085, R-API-086, R-UI-049) |
| Format contract, kit, untrusted input, the route table | [architecture.md](../architecture.md) (R-ARCH-005, R-ARCH-008, R-ARCH-010, R-ARCH-028) |
| Endpoint exposure | [endpoints.md](../endpoints.md) (R-EP-012, R-EP-018) |
| Advisories, the runtimes' end of life | [vulnerability-scanning.md](../vulnerability-scanning.md) (R-VULN-003, R-VULN-009, R-VULN-038, R-VULN-056) |
| The malware gate, signatures and receipt attestations, the Bastion | [malware-scanning.md](../malware-scanning.md) (R-MAL-013, R-MAL-016), [signatures.md](../signatures.md) (R-SIG-002, R-SIG-044), [bastion.md](../bastion.md) (R-BAS-019, R-BAS-095) |

Covers: [features/formats/cargo.md](../../features/formats/cargo.md) (`PKG-CARGO-*`); `PKG-CARGO-007` and `PKG-CARGO-013` are deferred
(the Deferred table).

External references, normative wherever this page does not say otherwise: the Cargo Book's
[Registries](https://doc.rust-lang.org/cargo/reference/registries.html),
[Index Format](https://doc.rust-lang.org/cargo/reference/registry-index.html),
[Web API](https://doc.rust-lang.org/cargo/reference/registry-web-api.html),
[Registry Authentication](https://doc.rust-lang.org/cargo/reference/registry-authentication.html),
[Source Replacement](https://doc.rust-lang.org/cargo/reference/source-replacement.html) and
[Specifying Dependencies](https://doc.rust-lang.org/cargo/reference/specifying-dependencies.html), and
[Semantic Versioning 2.0.0](https://semver.org/).

## Conventions on this page

| Placeholder | Meaning |
|---|---|
| `<repo>` | The repository URL, `https://quader.example.com/api/cargo/<p>/<r>` *(example)*: the index URL without `sparse+` and its last slash, and the web API's base (`api` of `config.json`) |
| `<p>/<r>` | The project key and the repository key; `cargo-local`, `cargo-remote`, `cargo-all` are example keys of the three classes |
| `<name>` | A crate's name as it was published: `serde`, `Acme_Core` |
| `<lname>` | The name in lower case, the file name of its index file: `acme_core` |
| `<dir>` | The index directory of `<lname>`: `1` (one character), `2` (two), `3/<first>` (three), `<first two>/<third and fourth>` (more): `ac/me` |
| `<version>` | A Semantic Versioning 2.0 version as written: `0.4.35`, `1.0.0-rc.1`, `1.2.0+build.7` |

Tags: [V] read in this repository's code at `9c2924ad3`; [V-doc] read on 2026-12-17 in the source of Cargo 0.101.0 (the tag
`rust-1.100.0` of rust-lang/cargo: `src/sources/registry/{http_remote,mod,download}.rs`, `src/sources/registry/index/mod.rs`,
`src/util/auth/mod.rs`, `src/ops/registry/{mod,cargo_publish,cargo_login,cargo_search,cargo_yank,cargo_owner}.rs`,
`crates/crates-io/lib.rs`, `crates/cargo-util/src/registry.rs`) or in the Cargo Book of the same tag (`doc/book/src/reference/…`);
[V-live] one request to the upstream named, on 2026-12-17; [V-run] cargo 1.100.1 in the image `rust:1.100.1-slim-trixie`, run on
2026-12-17 against a stand-in registry that logged every request and answered as this page specifies; [I] inferred, proven by the test
the requirement names.

## Client behaviour this page relies on

| Fact | Tag | Used by |
|---|---|---|
| A sparse index URL is `sparse+<url>`; Cargo asks `<url>config.json` first and then `<url><dir>/<lname>` with the name in lower case, sending `cargo-protocol: version=1` and `Accept: text/plain` | [V-doc] `http_remote.rs`, `cargo-util/src/registry.rs`; [V-run] | R-CARGO-002, R-CARGO-006 |
| Only `404` is an absent crate to the sparse reader; `410` and `451`, which the Book names, end in an error | [V-doc] `http_remote.rs` | R-CARGO-006, R-CARGO-016 |
| After a miss Cargo asks at most two more spellings of the name (`-` for `_` and `_` for `-`) and names the one found | [V-doc] `sources/registry/mod.rs` | R-CARGO-004 |
| An index file is revalidated with `If-None-Match` when it carried an `ETag`, else `If-Modified-Since`; `304` keeps the cached file | [V-doc] `http_remote.rs`; [V-run] | R-CARGO-006 |
| A line's `cksum` is the SHA-256 of the `.crate`; Cargo checks every download against it; `v` above 2 is skipped; only `yanked` may change after a line is written; a version is unique ignoring build metadata | [V-doc] `download.rs`, Book `registry-index.md` | R-CARGO-005, R-CARGO-006, R-CARGO-017 |
| `dl` without markers gets `/{crate}/{version}/download` appended; with markers `{crate}`, `{version}`, `{prefix}`, `{lowerprefix}`, `{sha256-checksum}` it is expanded; `{crate}` keeps the case of the line's `name` (`/crates/Acme_Core/Acme_Core-0.1.0.crate`) | [V-doc] `download.rs`; [V-run] | R-CARGO-003, R-CARGO-015 |
| `config.json` answered `401` without a token: Cargo asks again with the token and keeps `auth-required` from the stored file; with `auth-required` it sends `Authorization` on every index file and download, without it on none | [V-doc] `http_remote.rs`; [V-run] | R-CARGO-009 |
| `Authorization` carries the stored token verbatim, without a scheme: `cargo login` stores `token = "<token>"`, and `CARGO_REGISTRIES_<NAME>_TOKEN="Bearer <t>"` is sent as `Bearer <t>` | [V-doc] `util/auth/mod.rs`; [V-run] | R-CARGO-009, Q-CARGO-5 |
| A registry with `auth-required` needs a credential provider configured; `credential-provider = "cargo:token"` per registry suffices, and that provider reads `CARGO_REGISTRIES_<NAME>_TOKEN` | [V-doc] `util/auth/mod.rs`, Book `registry-authentication.md`; [V-run] | R-CARGO-022 |
| A rejected token without a space draws "note: the token does not include an authentication scheme"; a `WWW-Authenticate: Cargo login_url="…"` challenge on a `401` is read and named in the error | [V-doc] `util/auth/mod.rs`, `http_remote.rs` | R-CARGO-008, Q-CARGO-5 |
| `cargo login` without a token prints "please paste the token found on `<api>/me`" and reads it from standard input | [V-doc] `cargo_login.rs`; [V-run] | R-CARGO-014 |
| Publish: `PUT <api>/api/v1/crates/new`, `Content-Type: application/octet-stream`, the body a 32-bit little-endian length, the JSON, a 32-bit little-endian length, the `.crate`; any `2xx` is success, an empty body counts as `{}`, and `warnings.other` is printed | [V-doc] `crates-io/lib.rs`; [V-run] | R-CARGO-010 |
| Before a publish Cargo reads the crate's index file and stops with "crate `<name>@<version>` already exists" when the version is listed; after it Cargo reads the index file again every second for up to 60 s until the version is listed | [V-doc] `cargo_publish.rs`; [V-run] | R-CARGO-010, R-CARGO-011 |
| The publish JSON: a dependency of the same registry has no `registry`; one of crates.io has `registry: "https://github.com/rust-lang/crates.io-index"`, also while crates-io is replaced by the registry published to; a renamed one has the package's name in `name` and the key in `explicit_name_in_toml`; `features` holds `dep:` and `?/` forms; `readme` holds the file's text; `artifact`, `bindep_target` and `lib` appear only with unstable features | [V-doc] `crates-io/lib.rs`; [V-run] | R-CARGO-010 |
| Yank is `DELETE <api>/api/v1/crates/<name>/<version>/yank`, unyank `PUT …/unyank`; both must answer `{"ok":true}`, which Cargo asserts | [V-doc] `crates-io/lib.rs`; [V-run] | R-CARGO-012 |
| A dependency locked in `Cargo.lock` resolves to its version yanked or not; `cargo update --precise <yanked>` takes it with a warning; a new resolution skips yanked lines | [V-doc] `sources/registry/mod.rs`, `index/mod.rs` | R-CARGO-012 |
| Search is `GET <api>/api/v1/crates?q=<q>&per_page=<n>` and needs `crates[].name`, `crates[].max_version` and `meta.total`; it sends `Authorization` only with `auth-required`. Owners are `GET`, `PUT` and `DELETE <api>/api/v1/crates/<name>/owners` | [V-doc] `crates-io/lib.rs`, `cargo_search.rs`; [V-run] | R-CARGO-014 |
| An error answer `{"errors":[{"detail":"…"}]}` is printed as "the remote server responded with an error (status 401 Unauthorized): <detail>"; fields beside `detail` are ignored | [V-doc] `crates-io/lib.rs`; [V-run] | R-CARGO-008 |
| A redirect of a `.crate` is followed; to the same host with `Authorization`, to another host without it | [V-run] | R-CARGO-002, R-CARGO-026 |
| `cargo fetch`, `build` and a verified `publish` need `rustc`; `generate-lockfile` and `publish --no-verify` do not | [V-run] | R-CARGO-027 |
| With one registry `q` that is also the replacement of crates-io, `Cargo.lock` records the registry's crates with `source = "sparse+<url>"` and crates.io's with `source = "registry+https://github.com/rust-lang/crates.io-index"`, both fetched from `q`; a second `cargo fetch` with a lock and a warm cache sends no request | [V-run] | R-CARGO-019, R-CARGO-022, H-4060 |
| index.crates.io: `config.json` is `{"dl": "https://static.crates.io/crates", "api": "https://crates.io"}` without `auth-required`; index files `text/plain`, `cache-control: public,max-age=600`, `ETag` and `Last-Modified`, `304`; an unknown crate `404`; lines leave out `v` and `links` when they hold the default and carry `pubtime` and `rust_version`; `3/l/log` 65 lines, `aw/s-/aws-sdk-ec2` 1,530,742 bytes | [V-live] | R-CARGO-015, R-CARGO-016 |
| static.crates.io: `/crates/log/0.4.35/download` `200 application/gzip`, `cache-control: public,max-age=31536000,immutable`, 54,093 bytes | [V-live] | R-CARGO-015 |
| crates.io's search `api/v1/crates?q=log&per_page=1` answers `crates[]` and `meta.total` | [V-live] | R-CARGO-014 |
| OSV's ecosystem `crates.io`: `crates.io/all.zip` of 4,136,242 bytes (`Last-Modified` 2026-12-17 13:33:48 GMT, measured once); a record of `time` 0.1.43 is RUSTSEC-2020-0071 with a `SEMVER` range and the purl `pkg:cargo/time` | [V-live] | R-CARGO-024 |

## The format

### R-CARGO-001 · The Cargo format and its descriptor
Priority: **P2** · Covers: PKG-CARGO-001

Status: **Built** (the format registered with the class `local`, `name`, display name, `protocolBasePath`,
`patternSubject`, `packageNames`, `priorityMembers`, `pinsAndClaims`, `ownershipDefault`, `PropertyPrefix`, `VersionFetch`, the Bastion
facts, [format.go](../../../internal/formats/cargo/format.go), kit `TestR_CARGO_001_Conformance`; the class `remote`,
`upstreamPresets`, `probePath`, the periods, `MaxDocumentBytes`, `VersionCanon`, `DownloadUnit`, `ChecksumAlwaysVerified`, `Probes`, and
on the remote adapter `Discoverer`, `Catalogue` (the lookup) and `VersionProber`, [remote.go](../../../internal/formats/cargo/remote.go);
`cargo` among `RemoteFormatName` of the API;
`MirrorLister`, `ProbeHinter`, the catalogue's search, `DocumentSpeller` and `StoredDeletion`
([catalogue.go](../../../internal/formats/cargo/catalogue.go), [mirror.go](../../../internal/formats/cargo/mirror.go),
[probe_hint.go](../../../internal/formats/cargo/probe_hint.go)); the class `virtual` and its adapter
([virtual.go](../../../internal/formats/cargo/virtual.go)), `cargo` among `VirtualFormatName` of the API, the kit's check 5 over a local
and two remote members; `Ecosystem` and the format's `VulnerabilityAdapter`, `VersionLiner`, `DependencyRanges`, `Exposure` and
the view data ([vulnerability.go](../../../internal/formats/cargo/vulnerability.go),
[cleanup.go](../../../internal/formats/cargo/cleanup.go), [dependencies.go](../../../internal/formats/cargo/dependencies.go),
[exposure.go](../../../internal/formats/cargo/exposure.go), [view.go](../../../internal/formats/cargo/view.go)); `clients`,
[setup.go](../../../internal/formats/cargo/setup.go)).

The format `cargo` is registered in `internal/formats/all` ([all.go](../../../internal/formats/all/all.go) [V]). Its package is
`internal/formats/cargo`, its data port `internal/formatdata/cargo` (Q-CARGO-1). Its descriptor:

| Field | Value | Why |
|---|---|---|
| `name`, display name | `cargo`, `Cargo` | the name Rust's users know |
| `classes` | `["local","remote","virtual"]` | Q-CARGO-20 |
| `protocolBasePath` | `/api/cargo/{project}/{key}/` | the index URL after `sparse+` (R-CARGO-002) |
| `upstreamPresets` | `crates-io`, the default | R-CARGO-018, Q-CARGO-19 |
| `probePath` | `config.json` | R-CARGO-018 |
| `defaultMetadataTtlSeconds`, `defaultNotFoundTtlSeconds` | `600`, `600` | Q-CARGO-16 |
| `patternSubject`, `packageNames` | `name`, `true` | patterns, claims and rules act on the canonical name (R-CARGO-004) |
| `priorityMembers`, `pinsAndClaims`, `ownershipDefault` | `true`, `true`, `enforce` | a local crate keeps remotes away from its name (R-CARGO-019) |
| `wiki`, `unlistable`, `namespaces`, `checksumSidecars` | `false`, `false`, none, `false` | the README comes with the publish or out of a remote's `.crate`; Cargo reads index files; crates have no namespace; the checksum is in the line |
| `clients` | `cargo` | R-CARGO-021, R-CARGO-022 |
| `PropertyPrefix` | `cargo.` | `cargo.name`, `cargo.version`, `cargo.rustVersion`, `cargo.links` on every `.crate`; `cargo.unread` on a remote's that Quader did not read (R-CARGO-015) |
| `Ecosystem` | `crates.io` | OSV's name (R-CARGO-024) |
| `MaxDocumentBytes` | 64 MiB | an upstream's index file; crates.io's largest found, `swc_core`'s, is 17.0 MB [V-live] ([Q-ARCH-1590](../architecture.md#q-arch-1590--a-cargo-remote-reads-an-index-file-of-up-to-64-mib)) |
| `VersionCanon` | the version without build metadata (R-CARGO-005) | delivery rules and the catalogue |
| `VersionFetch` | `FetchLeadFile`, the `.crate` | a resolution reads many index files and no `.crate`: such a read is no fetch |
| `DownloadUnit` | `DownloadUnitVersion` | a version is one `.crate` |
| `ChecksumAlwaysVerified` | `true` | Cargo checks every `.crate` against `cksum`, so the policies `ignore` and `pass-through` would do nothing (Q-CARGO-17) |
| `Probes` | `cargo.crate.get`, `HEAD` | R-CARGO-018 |
| Bastion facts | error shape `galaxy`; the publish read with a body is refused | R-CARGO-008, R-CARGO-026 |

- The format implements, of R-ARCH-008's tables, `ItemsRestorer`, `RemovalLocker`, `ItemsCopier`, `Yanker`, `VersionLiner`,
  `DependencyRanges`, `VulnerabilityAdapter` and `Exposure`; on its remote adapter `Discoverer` (the upstream's `config.json`),
  `Catalogue`, `VersionProber`, `MirrorLister` and `ProbeHinter`, and `FillInspector` with `FillStreamer`: the fill reads the `.crate`
  for the screens while it streams to its client (R-CARGO-015, Q-CARGO-20420). It implements no `RawDeployer` and no `ScreenPublisher`
  (Q-CARGO-8) and no `Deprecator`: Cargo knows no deprecation, and a mark Cargo never reads would reach no client. It needs no `NameServer` and no
  `DocumentNamedArtifacts`: an index file is a crate's package document, and the upstream's `dl` template derives every `.crate`'s
  address (R-CARGO-015).
- `internal/archtest` keeps the platform free of the format: no package outside `internal/formats/cargo`, `internal/formatdata/cargo`
  and the composition root names it ([imports.go](../../../internal/archtest/imports.go) [V]). The format's only change of the platform
  is the bare token (R-CARGO-009).

Acceptance criteria:

- Unit (`formats/all`): the descriptor registers; `TestR_API_079_…` holds `FetchLeadFile`; the kit runs over the format
  (`TestR_CARGO_001_Conformance`).

### R-CARGO-002 · The repository URL, the sparse index and the web API below it
Priority: **P2** · Covers: PKG-CARGO-002, PKG-CARGO-003

Status: **Built** for the class `local`: [routes.go](../../../internal/formats/cargo/routes.go), every route with its own matcher
and `AuthScheme: formats.AuthSchemeBare`, `cargo.crate.get` with `ClientDigest` (Q-CARGO-42); integration `cargolocal`. The remote's routes: one kind per
route in every class (Q-CARGO-44); integration `cargoremote`. The virtual's: the same routes, the publish, the yank and the
unyank serving the class `virtual` for its deploy target (Q-CARGO-56); integration `cargovirtual`.

The routes below `/api/cargo/{project}/{key}/`, mounted by the dispatcher as every format's (R-ARCH-005), each matched by the route's own
`Match` ([route.go](../../../internal/formats/route.go) [V]):

| Method and path below `<repo>/` | Route | Classes | Kind | Answer |
|---|---|---|---|---|
| `GET`, `HEAD` `config.json` | `cargo.config.get` | all | `Computed` | R-CARGO-003 |
| `GET`, `HEAD` `<dir>/<lname>` | `cargo.index.get` | all | `Metadata` (Q-CARGO-44) | the crate's index file (R-CARGO-006, R-CARGO-016, R-CARGO-019) |
| `GET`, `HEAD` `crates/<name>/<name>-<version>.crate` | `cargo.crate.get` | all | `Download` | the `.crate` |
| `PUT` `api/v1/crates/new` | `cargo.publish` | local, virtual | `Upload` | R-CARGO-010 |
| `DELETE` `api/v1/crates/<name>/<version>/yank`, `PUT` `…/unyank` | `cargo.yank`, `cargo.unyank` | local, virtual | `Admin` | R-CARGO-012 |
| `GET` `api/v1/crates` | `cargo.search` | all | `Volatile` (Q-CARGO-44) | R-CARGO-014 |
| `GET` `api/v1/crates/<name>/owners` | `cargo.owners.get` | all | `Computed` | R-CARGO-014 |
| `PUT` `api/v1/crates/<name>/owners` | `cargo.owners.add` | all | `Admin`, the action `read` (Q-CARGO-36) | R-CARGO-014 |
| `DELETE` `api/v1/crates/<name>/owners` | `cargo.owners.remove` | all | `Admin`, the action `read` (Q-CARGO-36) | R-CARGO-014 |
| `GET` `me` | `cargo.me` | all | `Computed`, a constant answer | `303` to the token page (R-CARGO-014) |

- **The sparse index only** (Q-CARGO-2): the index URL is `sparse+<repo>/`; no git index is served, and no setting switches one on. Cargo
  stores the URL in `Cargo.lock`, so one repository offers one protocol.
- No path collides: an index file is `1/…`, `2/…`, `3/<c>/…` or two segments of two characters before the name, so `api/`, `crates/`,
  `config.json` and `me` (one segment) are never one.
- `<dir>` must be the directory of `<lname>`, and `<lname>` must be in lower case; any other path answers `404` (crates.io answers `404`
  for `3/L/Log` [V-live]). Any path no route matches answers `404`; a method a route does not take answers `405` with `Allow`.
- **The `.crate`'s URL is its storage path** (Q-CARGO-3): `crates/<name>/<name>-<version>.crate`, the path the `/files/` address shows. A
  signed download link of the object store may serve it (R-STOR-071): Cargo checks the `cksum` itself and follows a redirect to another
  host without `Authorization` [V-run], so the route declares `ClientDigest.Checks`.
- **Absolute URLs** (`dl`, `api`) are rendered from the base URL of the endpoint the request came on (R-OPS-005, R-EP-003), so a Bastion's
  client is sent to the Bastion.

Acceptance criteria:

- Integration (`cargolocal`): each route answers its class; `3/L/Log`, `ab/cd/xyz`, `ac/me/Acme_core` `404`; `PUT config.json` `405` with
  `Allow: GET, HEAD`.

### R-CARGO-003 · `config.json`
Priority: **P2** · Covers: PKG-CARGO-002, PKG-CARGO-005

Status: **Built**: [config.go](../../../internal/formats/cargo/config.go); integration `cargolocal` (the second
endpoint's base URL is not part of the case) and `cargovirtual`.

Every repository, of every class, answers its own `config.json` (Q-CARGO-3, Q-CARGO-67):

```json
{
  "dl": "https://quader.example.com/api/cargo/acme/cargo-all/crates/{crate}/{crate}-{version}.crate",
  "api": "https://quader.example.com/api/cargo/acme/cargo-all",
  "auth-required": true
}
```

- **`dl`** names the storage path of R-CARGO-002 with Cargo's markers; **`api`** is `<repo>` without a last slash, so Cargo's
  `<api>/api/v1/…` and `<api>/me` fall below the repository.
- **`auth-required`** is `false` when a caller without a credential may read the repository on the endpoint the request came on, and
  `true` otherwise: the coarse check's read for an anonymous caller, which the setup's login asks too (R-AUTHZ-033, R-AUTHZ-009 rule 6),
  and never on an endpoint that refuses a request without a credential (R-EP-010). A public local or remote repository is read by Cargo
  without a token; a private or internal one, a public virtual one over a member that is not public, and any on such an endpoint, with it.
  There is no setting of its own (PKG-CARGO-005's anonymous download is the visibility `public`). Cargo then sends no token on any read
  (Q-CARGO-4, Q-CARGO-67), so a crate a public repository hides from anonymous readers is absent for its members too; restricted crates
  belong in a private repository beside it.
- A caller who may not read the repository gets `401` with the challenge of R-CARGO-009 for `config.json` as for every route, after which
  Cargo asks again with its token.
- The document is `application/json`, `Cache-Control: no-cache`, with a strong `ETag` and `304`.
- A remote serves its own `config.json`, never its upstream's: its `dl` and `api` name the remote (R-CARGO-015).

Acceptance criteria:

- Integration (`cargolocal`): a private repository's `config.json` `401` anonymously and the document above with a token; a public one's
  `auth-required` `false` anonymously; `dl` and `api` on the base URL of a second endpoint when asked there.
- Integration (`cargovirtual`): a public virtual repository over members that are not public answers `401` anonymously and
  `auth-required` `true` with a token.

### R-CARGO-004 · Crate names
Priority: **P2** · Covers: PKG-CARGO-002

Status: **Built** (the rules, the canonical name, the index path and the storage path,
[names.go](../../../internal/formats/cargo/names/names.go), unit `TestR_CARGO_004_*`; the refusal of a second spelling,
`409 cargo_name_taken`, in [publish.go](../../../internal/formats/cargo/publish.go), the spelling kept by the version rows in every state
(Q-CARGO-34); integration `cargolocal`).

- **A name** is what crates.io allows (Q-CARGO-6), the Book's list [V-doc] `registry-index.md`: ASCII letters, digits, `-` and `_`, the
  first a letter, at most 64 characters, and not a reserved name of Windows (`con`, `prn`, `aux`, `nul`, `com1` to `com9`, `lpt1` to
  `lpt9`, in any case). Anything else is refused at a publish with `400 cargo_invalid_name`.
- **The canonical name** is the name in lower case with every `-` read as `_` (`Acme-Core` is `acme_core`). It is the identity of the
  package row: one crate per canonical name in a repository, the patterns, claims, pins, delivery and exposure rules, the vulnerability
  match; a rule written with another spelling is canonicalized when it is stored.
- **The spelling** of the first publish (a local) or of the upstream's lines (a remote) is the crate's name everywhere Cargo reads it: the
  lines' `name`, the `.crate`'s path, the screens. A local refuses a publish whose name has the canonical name of a held crate but another
  spelling with `409 cargo_name_taken`, naming the held one.
- **The index file** of a crate is `<dir>/<lname>` of its spelling in lower case. Cargo, after a miss, asks the other spellings of `-` and
  `_` itself and names the one found [V-doc], so Quader answers only the exact path.

Acceptance criteria:

- Unit (`cargo/names`, `TestR_CARGO_004_…`): the Book's rules case by case (`1a`, `a.b`, `ä`, 64 and 65 characters, `Nul`); the canonical
  name of `Acme-Core`; the directories of `a`, `ab`, `abc`, `cargo` (`ca/rg`) and `Acme_Core` (`ac/me`).
- Integration (`cargolocal`): `Acme_Core` published, `acme-core` refused `409` naming `Acme_Core`.

### R-CARGO-005 · Versions and version requirements
Priority: **P2** · Covers: PKG-CARGO-002

Status: **Built**: [version.go](../../../internal/formats/cargo/semver/version.go),
[req.go](../../../internal/formats/cargo/semver/req.go); unit `TestR_CARGO_005_*`.

- **A version** is a Semantic Versioning 2.0 version: `MAJOR.MINOR.PATCH`, a pre-release and build metadata as SemVer allows, no leading
  `v`, no leading zero, at most 128 bytes. Anything else answers `400 cargo_invalid_version` at a publish.
- **Unique ignoring build metadata** ([V-doc] `registry-index.md`): `1.0.7` and `1.0.7+extra` are one version of a crate; the canonical
  version (`VersionCanon`) is the version without its build metadata.
- **Order** is SemVer precedence; versions equal but for build metadata do not occur in one crate.
- **A version requirement** is Cargo's grammar ([V-doc] `specifying-dependencies.md`), parsed by the format's own leaf (Q-CARGO-7):
  comparators joined by `,`, each one of `^`, `~`, `=`, `>`, `>=`, `<`, `<=` and a partial version, a bare partial version read as `^`,
  and the wildcards `*`, `1.*`, `1.2.*`; the caret's bound is the left-most non-zero part (`^0.2.3` is `>=0.2.3, <0.3.0`). A pre-release
  matches only a comparator of the same `MAJOR.MINOR.PATCH` that names a pre-release; build metadata is ignored. The grammar and the
  matching are those of the semver crate 1.0.27, which Cargo 0.101.0 pins ([V-doc] `Cargo.toml`; Q-CARGO-30): `x` and `X` as wildcards,
  spaces only, at most 32 comparators, and an operator before a wildcard keeps the operator (`>=1.*` is `>=1`); Quader adds a bound of
  1,024 bytes. A rust-version is a partial version without an operator, a pre-release or build metadata (`1.70`).
- **The sort key** of a version (R-API-029) encodes the precedence, so a byte comparison of two keys orders the versions.

Acceptance criteria:

- Unit (`cargo/semver`, `TestR_CARGO_005_…`): the Book's tables of default, caret, tilde, wildcard and comparison requirements, each
  bound; `1.0.0-alpha` against `1.0`, `>=1.0.0-alpha` and `1.0.0-beta`; the order of a list of releases, pre-releases and build metadata;
  `v1.0.0`, `1.0`, `01.0.0` refused; the semver crate 1.0.27's own cases of `tests/test_version.rs` and `tests/test_version_req.rs`; a
  fuzz target of both parsers.

### R-CARGO-006 · An index file
Priority: **P2** · Covers: PKG-CARGO-002, PKG-CARGO-012

Status: **Built** for the class `local` (the line, its encoding and its reading,
[line.go](../../../internal/formats/cargo/index/line.go), unit `TestR_CARGO_006_*`; the index file, its answer and its filter,
[index.go](../../../internal/formats/cargo/index.go), [filter.go](../../../internal/formats/cargo/filter.go), integration `cargolocal`).
The reindex's answer is the platform's.

- **One line per version**, a JSON object and `\n`, the versions in the order they were published. The fields are the Book's
  ([V-doc] `registry-index.md`): `name`, `vers`, `deps` (each `name`, `req`, `features`, `optional`, `default_features`, `target`,
  `kind`, and `registry` and `package` where they are set), `cksum`, `features`, `yanked`, `links`, `rust_version` and `pubtime`; no `v`
  and no `features2`, as a registry other than crates.io need not split the extended feature syntax ([V-doc] `registry-index.md`; Cargo
  1.100 resolved a `dep:` feature read from `features` [V-run]).
- **A line never changes** but for `yanked` (R-CARGO-012). It is written once, at the publish (R-CARGO-010), and kept with the version.
- **The answer**: `200` `text/plain; charset=utf-8`, `Cache-Control: no-cache`, a strong `ETag` of the body's SHA-256 and `Last-Modified`
  of the newest change of a line it lists (a publish, a yank, a restore); `If-None-Match` answers `304`. A crate the repository does
  not hold, or that the caller may not read (R-AUTHZ-016), answers `404`, never `403`, `410` or `451`, which Cargo would take as an error ([V-doc] `http_remote.rs`).
- **No recalculation** (PKG-CARGO-012): the file is read per request from the version rows, one indexed query of the crate's lines
  (Q-CARGO-35), so it is current after every commit and has nothing to rebuild; the reindex of R-REPO-016 answers a Cargo
  repository `405` as it answers every local repository whose metadata is rendered from rows, and `400` a remote or a virtual one.
- **Delivery and exposure** (R-CUR-001, R-EP-012) leave a held-back or hidden version's line out of the file, and its `.crate` answers
  `404`; every class passes its lines through one filter.

Acceptance criteria:

- Unit (`cargo/index`): a line of every field encoded and read back; a `features` map with `dep:` and `chrono?/serde`.
- Integration (`cargolocal`): a crate of two versions answers two lines in publish order; `If-None-Match` `304`; a publish changes the
  `ETag`; an unknown crate `404`.

### R-CARGO-007 · A `.crate` and what is read of it
Priority: **P2** · Covers: PKG-CARGO-006

Status: **Built** (the reader, its bounds, `Cargo.toml` and its check,
[crate.go](../../../internal/formats/cargo/crate/crate.go), [manifest.go](../../../internal/formats/cargo/crate/manifest.go), unit
`TestR_CARGO_007_*`; what the publish keeps, [publish.go](../../../internal/formats/cargo/publish.go),
[hooks.go](../../../internal/formats/cargo/hooks.go); what of it runs at a build,
[code.go](../../../internal/formats/cargo/crate/code.go), unit `TestR_CARGO_007_WhatOfACrateRunsAtABuildIsRead`,
`TestR_CARGO_007_APublishKeepsWhatABuildRuns`).

- **The `.crate`** is a gzipped tar, read through `internal/formats/untrusted`'s tar reader (`NewTarGz`,
  [tar.go](../../../internal/formats/untrusted/tar.go) [V]) within R-ARCH-028's bounds: every entry below `<name>-<version>/` of the
  publish's name and version as sent, no link, at most 50,000 entries
  ([Q-CARGO-15590](#q-cargo-15590--a-crate-holds-at-most-50000-entries)), at most 100:1 as a whole beyond 64 MiB
  ([Q-ARCH-219290](../architecture.md#q-arch-219290--an-archive-is-held-to-one-ratio-as-a-whole-whatever-is-done-with-what-it-unpacks-to)),
  `Cargo.toml` at that folder's root of at most 1 MiB (Q-CARGO-32),
  spelled once: `cargo.toml` beside it is refused (Q-ARCH-1586), and
  so is an entry with two extension headers of a kind (Q-ARCH-1600). A violation answers `400 cargo_invalid_crate` naming the entry and the rule.
- **A remote's `.crate`** is read within the same bounds, for the screens alone (R-CARGO-015).
- **`Cargo.toml`** is read with BurntSushi/toml (Q-CARGO-9), after a scan that bounds what the parser keeps (Q-CARGO-31): arrays and inline
  tables nested at most 32 deep, keys and table headers of at most 32 parts, at most 32,768 parts in the paths of all keys. Its `package.name` and `package.version` must equal the publish's `name` and
  `vers`, else `400 cargo_manifest_mismatch`; its `package.links` and `package.rust-version` must equal the JSON's `links` and
  `rust_version` where either is set. Its dependencies (`[dependencies]`, `[dev-dependencies]`, `[build-dependencies]` and those of
  `[target.*]`, `dev_dependencies` and `build_dependencies` too) and `[features]` are read for the publish (R-CARGO-010), every key by its
  exact spelling. A value of another type than Cargo's, and a target or a feature Cargo's grammar does not have (Q-CARGO-5752), answers
  `400 cargo_invalid_crate`.
- **The `cksum`** is the SHA-256 of the `.crate`'s bytes, computed by Quader; the publish carries none.
- **Kept**: the item `crates/<name>/<name>-<version>.crate` (`application/gzip`, [content_types.go](../../../internal/items/content_types.go)
  [V]); the line; the properties `cargo.name`, `cargo.version`, `cargo.rustVersion`, `cargo.links`; for the screens the publish's
  `description`, `license`, `license_file`, `keywords`, `categories`, `authors`, `homepage`, `documentation`, `repository` and the
  `readme` text, cut at 64 KiB and marked; the crate's build script and whether it is a procedural macro.
- **The build script and the procedural macro** ([Q-CARGO-8430](#q-cargo-8430--a-crates-build-script-is-the-manifests-key-else-the-file-at-its-root))
  are read from `Cargo.toml` and the names in the `.crate`: the file `package.build` names, `build.rs` for `true`, none for `false`,
  and where the key is absent `build.rs` if it lies at the package's root; a library whose `crate-type` is `proc-macro`, or that has no `crate-type` and
  `proc-macro = true`. A value of another type is left out and refuses nothing.
- **A `.crate` that reaches a repository by its path** (`Inspect`, which no route of the format reaches: `/files/` answers `409`) is read
  against the path's name and version; its `Cargo.toml` must set neither `links` nor `rust-version`, which only a publish's JSON names,
  else `422 content_refused`.

Acceptance criteria:

- Unit (`cargo/crate`, `.crate` files of a few hundred bytes built in the test): a valid crate; an entry outside the folder; a link; a
  `cargo.toml` beside `Cargo.toml`; a `Cargo.toml` naming another version; a missing `Cargo.toml`; 10,001 entries read and 50,001 refused; a `Cargo.toml` past each bound of the scan, and
  strings, comments and quoted keys that hold what the scan counts; each form of `build`, with and without a `build.rs` at the root and
  in a folder, and of a procedural macro; the dependencies of every table and their forms, a wrong type, targets and
  features in and outside the grammar. Fuzz targets of the reader and of the manifest.

### R-CARGO-008 · Errors in Cargo's form
Priority: **P2** · Covers: PKG-CARGO-009

Status: **Built**: [errors.go](../../../internal/formats/cargo/errors.go), the codes `cargo_name_taken` and
`cargo_version_exists` in [codes.go](../../../internal/errs/codes.go); integration `cargolocal`.

- **Every error** of a Cargo route, the chain's refusals included (`registerShape`, [errors.go](../../../internal/api/dispatch/errors.go)
  [V]), is `application/json` `{"errors":[{"status":"<code>","code":"<code>","title":"<status text>.","detail":"<text>"}]}`: the body of
  the shape `galaxy` ([shape.go](../../../internal/bastion/engine/shape.go) [V]), whose `detail` Cargo prints and whose other fields it
  ignores (Q-CARGO-11).
- **A `401`** carries two challenges: `Basic realm="quader"` for `curl` and `Cargo login_url="<repo>/me"`, which Cargo names in its
  error [V-doc]. The format writes them itself, as a format with a fixed challenge does ([errors.go](../../../internal/api/dispatch/errors.go)
  `challenged` [V]).
- The codes of the format are `cargo_invalid_name`, `cargo_name_taken`, `cargo_invalid_version`, `cargo_invalid_requirement`,
  `cargo_invalid_publish` (the frame or the JSON), `cargo_invalid_crate`, `cargo_manifest_mismatch`, `cargo_unsupported_dependency` and
  `cargo_version_exists`; the platform's codes keep theirs.

Acceptance criteria:

- Integration (`cargolocal`): a `401` with both challenges and the body above; a `409` of a version published with other bytes.

### R-CARGO-009 · Credentials and `auth-required`
Priority: **P2** · Covers: PKG-CARGO-004, PKG-CARGO-005

Status: **Built** (the scheme `formats.AuthSchemeBare` of `Route.AuthScheme`, the stage's reading of it in
`credentialHeader` of [stage.go](../../../internal/auth/stage.go) and the Bastion's in `parseCredential` of
[credential.go](../../../internal/bastion/engine/credential.go), unit `TestR_CARGO_009_*` and
`TestR_BAS_019_ABareTokenIsReadOnThePathsOfTheFormatsThatDeclareIt`, which holds the Bastion's list to the formats that declare the
scheme; every route declares it in [routes.go](../../../internal/formats/cargo/routes.go), `auth-required` in [config.go](../../../internal/formats/cargo/config.go),
integration `cargolocal`; Cargo's bare token after the `401` of `config.json`, kept by `cargo login` and given by
`CARGO_REGISTRIES_<NAME>_TOKEN`, in the e2e set `cargo` ([cargo_test.go](../../../test/e2e/cargo_test.go)).

- **A bare token** (Q-CARGO-5): on every Cargo route, `Authorization: <token>` without a scheme is a Quader token, with the checks of a
  `Bearer` token (syntax, checksum, lookup, type, binding, scope) and the method `bare_token`, shared with RubyGems' push and yank
  ([formats/rubygems.md](rubygems.md) R-GEMS-008, ADR-740). The route declares the scheme
  (`Route.AuthScheme`, [ADR-693](../../decisions.md#adr-693--a-route-names-the-authorization-scheme-it-reads-and-the-format-contract-rises-to-27));
  the stage learns it from the dispatcher's own match, as for Galaxy's `Token` (R-AUTH-001, Q-ANS-4), and everywhere else a header
  without a scheme is no Quader token and is rejected without a lookup (Q-AUTH-693).
- **`Bearer` and `Basic`** with any user name and the token as the password are accepted as on every route (R-AUTH-001).
- **Reads** send the token only when `config.json` says `auth-required` (R-CARGO-003); publish, yank and owners always send it. A
  missing or refused token answers `401` with R-CARGO-008's challenges; a token without the right answers `403`.
- **The Bastion** reads a bare token on `/api/cargo/…` (and RubyGems' paths) only, checks it as any, keys its answers apart from the same token's under another
  scheme and forwards the header unchanged (R-BAS-019, Q-BAS-589).

Acceptance criteria:

- Unit (`auth`): a bare well-formed token on a route that declares the scheme is the token, method `bare_token`; on any other route
  `unsupported_scheme` without a lookup; a bare value that fails the syntax is refused without a lookup. A path below `<repo>/` that no
  route matches is no Cargo route: a bare token there answers `401` (Cargo asks no such path). Unit (`bastion/engine`): the same
  split on `/api/cargo/…` and `/api/npm/…`.
- Integration (`cargolocal`): a bare token, `Bearer` and `Basic` read a private repository's index file; none answers `401`.
- e2e (`cargo`): R-CARGO-027's cases authenticate with a bare token.

## The local class

### R-CARGO-010 · Publishing a crate version
Priority: **P2** · Covers: PKG-CARGO-006

Status: **Built** for the class `local` (the frame, the JSON's checks and the line,
[frame.go](../../../internal/formats/cargo/index/frame.go), [publish.go](../../../internal/formats/cargo/index/publish.go),
[line.go](../../../internal/formats/cargo/index/line.go), unit `TestR_CARGO_010_*`; the route, the checks of `deploy`, claims,
shadowing and a version once, the store and the answer, [publish.go](../../../internal/formats/cargo/publish.go),
[hooks.go](../../../internal/formats/cargo/hooks.go), integration `cargolocal`; the dependencies and features held to
`Cargo.toml`, [manifest.go](../../../internal/formats/cargo/manifest.go), unit `TestR_CARGO_010_*` over a publish Cargo 1.100.1 wrote;
the line held to what is read back of one, [publish.go](../../../internal/formats/cargo/publish.go)).

`cargo publish --registry <name>` sends the publish of the Web API (Q-CARGO-8):

- **`PUT <repo>/api/v1/crates/new`**, the body as the Book frames it: a 32-bit little-endian length, the JSON, a 32-bit little-endian
  length, the `.crate`. The lengths must add up to the body exactly; the JSON is at most 2 MiB. A frame that does not answers
  `400 cargo_invalid_publish`. The JSON is read into memory; the `.crate` streams on to the spool, and a body that ends before its length
  or holds a byte after it fails that read. A publish whose index line would be longer than 2 MiB is refused with
  `400 cargo_invalid_publish`: the line writes every default of a dependency, so it can be longer than the JSON that names it.
- **Checks**, before anything is stored: the caller's `deploy` on the crate's path (R-AUTHZ-005, the claims of R-REPO-023, the shadowing
  check of R-REPO-048 for a crate's first version); the name (R-CARGO-004); the version (R-CARGO-005); every dependency's `version_req`
  (R-CARGO-005, else `400 cargo_invalid_requirement`), name and renamed key (R-CARGO-004) and `kind` (`normal`, `dev` or `build`); the
  `rust_version` (R-CARGO-005); the `.crate` (R-CARGO-007); the version once (R-CARGO-011). A dependency with `artifact`, `bindep_target`
  or `lib`, which only Cargo's unstable artifact dependencies send, answers `400 cargo_unsupported_dependency`, and so does one of
  `Cargo.toml` with `artifact`. The screens' texts are taken as sent (Q-CARGO-33).
- **The `Cargo.toml` decides** (Q-CARGO-5750): each dependency of the JSON is one of the `.crate`'s `Cargo.toml` and the reverse, by its
  table, its target and its key, with the same package, requirement, registry (Q-CARGO-5751), features, `optional` and
  `default-features`; each feature enables the same. The first difference answers `400 cargo_manifest_mismatch` naming the dependency or
  the feature and both sides.
- **The line** is written from the JSON as the Book maps it ([V-doc] `registry-index.md`): `vers` as sent; each dependency's
  `version_req` as `req`; a renamed one's `explicit_name_in_toml` as `name` and its `name` as `package`; `registry` as sent, except an
  index URL of this repository on any endpoint, or of the virtual repository the publish came through (Q-CARGO-5751), with or without
  `sparse+` and a last `/`, which becomes none (Cargo already sends none for the same registry [V-run]); `features` as `Cargo.toml` has
  them; `links`
  and `rust_version` as sent; `cksum` of R-CARGO-007; `pubtime` the publish's time in UTC, `yyyy-mm-ddThh:mm:ssZ`; `yanked` `false`.
- **The answer** is `200` `{"warnings":{"invalid_categories":[],"invalid_badges":[],"other":[]}}`. The version's line is in the index file
  when the answer is sent, so Cargo's wait after the publish ends at its first read [V-doc].
- **A virtual repository** takes the publish for its deploy target (R-CARGO-020).
- **No `/files/` deploy and no upload on the screen**: a `PUT` of a `.crate` to `/files/<p>/<r>/…` answers `409` naming the protocol's
  address, as for every format without a `RawDeployer` (R-STOR-007), and the repository's screen offers R-CARGO-022's `cargo publish`
  line in place of an upload: only Cargo's JSON makes the line (Q-CARGO-8); PKG-CARGO-007 is deferred.

Acceptance criteria:

- Unit (`cargo/index`): the frame exact, a byte short and a byte over, with and without a known length; each check of the JSON with its
  code; the line of a publish byte for byte, a renamed dependency, crates.io's `registry` kept and the repository's own dropped; a fuzz
  target of the frame and the JSON.
- Unit (`cargo`): a publish of Cargo with 24 dependencies and 6 features is taken; a JSON that differs from `Cargo.toml` in each compared
  part `400`, with nothing stored; a line past its bound, lowered, `400`, with nothing stored, and one within it takes a yank.
- Integration (`cargolocal`, `.crate` files of a few hundred bytes and publish bodies built in the test): a publish stores the crate and its
  line; a body one byte short `400`; a manifest naming another version `400`; a caller without `deploy` `403`; a dependency with
  `artifact` `400`; a renamed dependency's line has `name` and `package`; a dependency naming the repository's own URL, on
  the publish's endpoint or on another, has no `registry`.

### R-CARGO-011 · A version is published once
Priority: **P2** · Covers: PKG-CARGO-006

Status: **Built** (a version once and the repeat, [publish.go](../../../internal/formats/cargo/publish.go), checked again in
`OnCommit` of [hooks.go](../../../internal/formats/cargo/hooks.go), the tombstone's states kept by the table, Q-CARGO-34; the
delete that writes the tombstone, [delete.go](../../../internal/formats/cargo/delete.go); integration `cargolocal`).

- A version is published once (Q-CARGO-10): `Cargo.lock` pins its `cksum` in every consumer. A second publish of the same version (build
  metadata ignored) whose `.crate` has the same SHA-256 answers `200` with `other: ["<name>@<version> is published with the same file"]`
  and changes nothing; another file answers `409 cargo_version_exists` "crate <name>@<version> is published; a published version is never
  replaced", for every caller, the holder of `overwrite` included. Cargo itself stops before such a publish when the index lists the
  version [V-doc].
- **After a delete** the version's tombstone keeps its `cksum`: the same file may come back, listed last as a new publish (Q-CARGO-40),
  another answers `409` naming the removal.

Acceptance criteria:

- Integration (`cargolocal`): the same file again `200`; `1.0.0+other` with another file `409`; after a delete the same file stored and
  another `409`.

### R-CARGO-012 · Yank and unyank
Priority: **P2** · Covers: PKG-CARGO-008

Status: **Built** ([yank.go](../../../internal/formats/cargo/yank.go), the `Yanker` held by the kit's fixture, the
version's details marked by `Describe` of [view.go](../../../internal/formats/cargo/view.go); integration `cargolocal` on the line;
`cargo yank` and a locked build of the yanked version in the e2e set `cargo`; the remote's recorded yank, `OnFill` of
[hooks_remote.go](../../../internal/formats/cargo/hooks_remote.go), integration `TestR_CARGO_015_To_R_CARGO_017_ARemoteReadsASparseIndex`).

- **One operation** (Q-CARGO-12): `cargo yank` and the platform's operation of yanked versions ([api-and-ui.md](../api-and-ui.md)
  R-API-085) both run the format's `Yanker` ([yank.go](../../../internal/formats/yank.go) [V]) on a version of a local repository, by a
  holder of `deploy` on the crate, and of `manage` too where the version is a copy of an upstream's
  ([Q-REPO-233980](../repositories-and-proxy.md#q-repo-233980--a-copy-out-of-a-remote-is-not-checked-against-that-remote-where-it-hides-nothing-of-it));
  the audit event is `package.metadata_changed` with the change `yank` or `unyank`.
- **`DELETE <repo>/api/v1/crates/<name>/<version>/yank`** sets the line's `yanked` to `true`, **`PUT …/unyank`** to `false`; both
  answer `200 {"ok":true}`, also when the version already was in that state, which changes nothing; Cargo's yank of a version the
  platform yanked keeps the reason (Q-CARGO-39). An unknown crate or version answers `404`. A yank or an unyank whose line, written again,
  would be longer than 2 MiB is refused with `409 conflict`, and the version stays as it is: a line another registry wrote can grow when
  Quader writes it.
- **A reason**: the platform's operation takes one of at most 512 characters (`MaxYankReason` [V]) for the screens; Cargo's protocol has
  none, and the line carries none.
- **What clients do** ([V-doc] `sources/registry/mod.rs`): a new resolution skips a yanked version; a version locked in `Cargo.lock`
  resolves and downloads as before; the `.crate` stays downloadable.
- **A remote's yank is its upstream's**: the lines a remote serves carry the upstream's `yanked` as stored (R-CARGO-016), and each fill of
  an index file records it on the versions the remote holds for the screens, as a PyPI remote does (pypi.md Q-PYPI-63). The operation
  answers `422 not_applicable` on a remote; a virtual's protocol yank goes to its deploy target (R-CARGO-020), its platform operation
  answers `422 not_applicable`.

Acceptance criteria:

- Unit (`cargo`), the bound of a line lowered: a yank and an unyank whose line would pass it are refused and the line stays
  (`TestR_CARGO_012_AYankWhoseLineWouldNotReadBackIsRefused`).
- Integration (`cargolocal`): the yank by a holder of `deploy` sets `yanked` in the line and the version's details, `403` for a reader,
  the unyank clears it; a yanked version's `.crate` `200`.
- e2e (`cargo`): R-CARGO-027's first case yanks and builds from the lock.

### R-CARGO-013 · Deleting, restoring and copying a version
Priority: **P2** · Covers: quader-only

Status: **Built**: [delete.go](../../../internal/formats/cargo/delete.go), [copy.go](../../../internal/formats/cargo/copy.go),
the statements `CargoRemoveVersion`, `CargoRestoreVersion` and `CargoCopyVersion` of
[cargo.sql](../../../internal/meta/postgres/queries/cargo.sql); kit checks 9 and 31; integration `cargolocal`.

```mermaid
stateDiagram-v2
  [*] --> live: publish, copy
  live --> trashed: delete into the trash
  trashed --> live: restore, the line at its place
  live --> deleted: delete for good, move out
  trashed --> deleted: purge
  deleted --> live: the same .crate published or copied, listed last
```

- The platform's delete of a version, of a crate's folder or of the `.crate` removes the `.crate` and its line together, in one
  transaction; the index file drops the line, and the tombstone of R-CARGO-011 stays. The caller needs `delete` (R-AUTHZ-006). The
  protocol has no delete; Cargo's answer to a removed version is the yank.
- The trash's restore brings the `.crate` back with its line at its place in the publish order (`ItemsRestorer`, Q-CARGO-40).
- **A copy is a publish of the same line** (R-STOR-019): the target's copier writes the version's row with the source's line, its `cksum`
  its yank, its facts and its README, without reading a byte; a name the target holds in another spelling answers `cargo_name_taken`, a version it holds or
  held with another `cksum`, or holds in the trash, `cargo_version_exists`, the publish's own checks and codes (Q-CARGO-41). A move
  leaves the source's tombstone. Out of a remote the line is the upstream's, and nothing compares its dependencies with the `.crate`'s
  ([H-5049](../../security/file-transfer.md#h-5049--a-version-copied-out-of-an-npm-cargo-or-composer-remote-keeps-the-facts-its-upstream-stated)).

Acceptance criteria:

- Kit: a delete, a trash and a restore each raise the crate's revision (check 9); a copy into an empty repository writes the target's
  rows (check 31).
- Integration (`cargolocal`): the delete of a version's `.crate` drops its line, the restore lists it again; a delete for good leaves the
  tombstone, which takes the same `.crate` back last; a yanked version copied to a second local serves the same line and `cksum`; a copy
  of another spelling is refused; a move leaves the source's tombstone.

### R-CARGO-014 · Search, owners and `/me`
Priority: **P2** · Covers: PKG-CARGO-009

Status: **Built** for the class `local`: [search.go](../../../internal/formats/cargo/search.go),
[owners.go](../../../internal/formats/cargo/owners.go), integration `cargolocal`; the remote's search, integration
`cargoremote`, kit `TestR_CARGO_001_Conformance`; the virtual's search,
[search_virtual.go](../../../internal/formats/cargo/search_virtual.go), integration `cargovirtual`; its members for a caller whose grant
names crates (CONDA-VN, [Q-AUTHZ-456](../authorization.md#q-authz-456--a-virtuals-member-is-decided-anywhere-in-it-for-a-document-the-format-filters-by-name)),
integration `cargovirtual`.

- **Search** (Q-CARGO-14): `GET <repo>/api/v1/crates?q=<q>&per_page=<n>`, `per_page` 10 by default and at most 100, unknown parameters
  ignored. A local answers the crates whose canonical name contains the canonical form of `q`, an exact name first, then by name:
  `{"crates":[{"name","max_version","description"}],"meta":{"total":<n>}}`, `max_version` the highest version that is not yanked, else
  the highest, and `description` that version's; a `per_page` that is no number is the default. A local reads at most the first 1,000
  matching crates (Q-CARGO-37, H-4068). A remote passes the query to its upstream's `api` (R-CARGO-015) as a `Volatile` query, kept per replica for the metadata
  period, for a caller who may fill the remote; a caller who may not gets the remote's stored crates as a local answers them, and so does
  everyone for a query with a word a rule or a claim protects, or of more than 16 words (Q-CARGO-1650). A virtual
  answers its local members' matches first and then its remote members', each name once, a remote member's crate in place of a local
  member's whose `max_version` is a copy of an upstream's version and no higher, and counted once in
  `total` ([Q-CARGO-2760](#q-cargo-2760--total-counts-what-the-answer-could-list), H-4133); a name a claim or a pin rule keeps from a member is not taken from it, the stem of a claimed prefix is ([Q-CUR-2660](../remote-curation.md#q-cur-2660--an-exact-name-is-kept-from-a-member-only-where-it-is-protected-itself)), and a remote member whose upstream fails answers from
  its stored crates (Q-CARGO-57).
  The search reads what the caller may read: a caller whose grant names crates gets the crates it names, counted in `total`, not a
  refusal (Q-CARGO-37), through a virtual too, whose members are planned anywhere in each, not on the search's path (Q-AUTHZ-456);
  delivery rules leave a name out whose every version is held back (H-4064), and out of `total` where the upstream's page shows it.
- **Owners** (Q-CARGO-13, Q-CARGO-36): Quader has no crate owners; who may publish a crate is decided by the repository's members and
  their roles. `GET`, `PUT` and `DELETE <repo>/api/v1/crates/<name>/owners` answer every caller who may read the repository `403` with the detail "Quader has no crate owners: who may publish
  <name> is decided by the members of <p>/<r>, <members URL>", which `cargo owner` prints [V-run].
- **`/me`**: `GET <repo>/me` answers `303` to the token page of the person's settings (`<base>/ui/user-settings/tokens`), so the URL
  `cargo login` prints opens the place a token is made. It reads no credential and no repository: every name, also one that does not
  exist, gets the same answer
  ([Q-ARCH-1602](../architecture.md#q-arch-1602--a-route-without-an-allowing-decision-answers-every-repository-name-alike-a-login-aside)).
  On an endpoint that names no page of the web interface (Q-EP-112), and at a Bastion
  ([R-BAS-019](../bastion.md#r-bas-019--credentials-at-the-bastion)), it is `404`.

Acceptance criteria:

- Integration (`cargolocal`): a search for `acme` finds `acme-core` and `Acme_Tools`, `per_page=1` one with `total` 2; `cargo owner`'s
  three requests `403` with the detail; `/me` `303` to the same page for the repository, a missing one and a missing project. Integration (`cargoremote`, `cargovirtual`): the stub's search passed through once and
  kept; the virtual's merged answer names a crate of three members once, with the first member's `max_version` and `total` 1, and
  neither names nor counts the stub's crate that a claim keeps away; a caller who reads one crate of the members finds it through the virtual,
  with the first member's `max_version`, and not a crate it may not read.

## The remote class

### R-CARGO-015 · A remote reads a sparse index and its `config.json`
Priority: **P2** · Covers: PKG-CARGO-010, PKG-CARGO-011

Status: **Partly built**: [discovery.go](../../../internal/formats/cargo/discovery.go) (the upstream's `config.json`, the `dl`
expansion), [remote.go](../../../internal/formats/cargo/remote.go) (the addresses),
[hooks_remote.go](../../../internal/formats/cargo/hooks_remote.go) (the version row of a fill); what the fill reads of the `.crate`,
[remote_fill.go](../../../internal/formats/cargo/remote_fill.go) and [about.go](../../../internal/formats/cargo/crate/about.go); unit
`TestR_CARGO_015_*`, the kit's check 39, integration `cargoremote`, kit `TestR_CARGO_001_Conformance`. Not built: removing a
leading `sparse+` when the URL is saved; such a URL is refused as no `http` or `https` URL ([validate_remote.go](../../../internal/repository/validate_remote.go)
`NormalizeUpstreamURL`), which needs a hook of the format the platform does not offer.

```mermaid
sequenceDiagram
    participant C as cargo
    participant Q as Quader (cargo-remote)
    participant I as index.crates.io
    participant S as static.crates.io
    C->>Q: GET config.json
    Q-->>C: 200, dl and api of the remote
    Q->>I: GET config.json (the discovery document, fresh 600 s)
    I-->>Q: dl https://static.crates.io/crates, api https://crates.io
    C->>Q: GET 3/l/log
    Q->>I: GET 3/l/log (fresh 600 s)
    I-->>Q: 200, one line per version
    Q-->>C: 200, the stored lines and the held ones
    C->>Q: GET crates/log/log-0.4.35.crate
    Q->>S: GET /crates/log/0.4.35/download
    S-->>Q: 200, 54,093 bytes
    Note over Q: SHA-256 = the line's cksum, else 502 and nothing stored
    Q-->>C: 200, stored as an item
```

- **The upstream URL is a sparse index's URL** (Q-CARGO-15), normalized with a last slash and without `sparse+` (a leading `sparse+` is
  removed when the URL is saved): `https://index.crates.io/`, another Quader's Cargo repository, any sparse registry. A git index's URL
  is named as such by the connection test's hint (R-CARGO-018).
- **The upstream's `config.json`** is the remote's discovery document (`Discoverer`, [remote.go](../../../internal/formats/remote.go)
  [V]): stored, revalidated under the metadata period, parsed into its `dl` template, its `api` and its `auth-required`. Every other
  request of a fetch reads it. A `config.json` without a `dl`, a `dl` that expands to no absolute `http` or `https` URL, or an `api` with
  a query answers `502` and is not stored (Q-CARGO-45).
- **Addresses** (Q-CARGO-45): an index file is `<upstream><dir>/<lname>`; a `.crate` is the upstream's `dl` expanded with the line's
  name, version, prefixes and `cksum` (R-CARGO-002's markers, `/{crate}/{version}/download` appended when there is none), the `cksum` read
  from the stored index file only when the template names it; a search is `<api>/api/v1/crates`. A host other than the upstream's must be in the remote's `extraHosts` (R-REPO-024), with or without the
  credential.
- **Credentials to the upstream**: an upstream with `auth-required` gets the remote's credential on every request to a host that receives
  it. Another Quader takes the remote's `bearer` (R-CARGO-009); an upstream that wants a bare token gets it as the remote's custom
  `Authorization` header with `authMode` none ([validate_headers.go](../../../internal/repository/validate_headers.go) [V]).
- **What a remote stores**: the `.crate` as an item at its storage path; the index file as the crate's metadata document; a version row
  with the line as it came when the version's `.crate` is first stored, so the screens and the cleanup rules see a remote's versions as a
  local's (Q-CARGO-47). An index file the upstream no longer lists the fetched version in refuses the fill with `502`. The purge of a
  restore that left the remote caches out removes the `.crate` items, the stored documents and the version rows
  ([cargo.go](../../../internal/backup/fixup/cargo.go), R-BAK-008).
- **What a remote reads of a `.crate`** (Q-CARGO-20420): once, at the fill, the `[package]` table of its `Cargo.toml` (`description`,
  `license`, `license-file`, `keywords`, `categories`, `authors`, `homepage`, `documentation`, `repository`) and its README, at most 64 KiB:
  the file `readme` names, `README.md`, `README.txt` or `README` where it names none, none where it is `false`; its build script and
  whether it is a procedural macro (R-CARGO-007), which the line does not say. The name, the version, the
  Rust version, `links`, the dependencies and the features stay the line's, which Cargo resolves by. The `.crate` streams to its client
  meanwhile, and nothing in it refuses the fill. One a publish would refuse for its archive, its `Cargo.toml` or the name and version
  in it is served, shows what its line tells, and carries `cargo.unread`, so no copy takes it (R-STOR-019).
- **The lines are served as they came** (Q-CARGO-18): a line of crates.io names a dependency of crates.io with no `registry`, which Cargo
  then reads from the registry it read the line from, the remote or the virtual over it, and that is where the setup sends crates.io's
  crates (R-CARGO-022).
- **Who reads what is stored** is Quader's alone: an upstream's account decides only what the remote may fetch; once stored, a crate is
  read by whoever the remote's members, visibility and grants allow ([CLAUDE.md](../../../CLAUDE.md), "A remote's restrictions end where
  the data is stored").

Acceptance criteria:

- Integration (`cargoremote`, the counting stub `test/cargostub` serving crates of one file built in code, its `dl` on a second host):
  `config.json` and an index file twice, one upstream request each; a `.crate` fetched from the second host once and then served with no
  request; the remote's own `config.json` names the remote; an upstream with `auth-required` answered with the remote's credential; the
  purge of a restore leaves no row and the next read asks the upstream again; a fetched crate's page shows its description, license and
  README, and the search finds it by its description.
- Unit (`cargo`): the facts and the README of a fetched `.crate`; one that is no archive and one of another version stored with the line's
  facts and marked; each way a `Cargo.toml` names its README.

### R-CARGO-016 · Remote: periods, immutables, absences and held lines
Priority: **P2** · Covers: PKG-CARGO-010

Status: **Built**: [remote_index.go](../../../internal/formats/cargo/remote_index.go) (the index file read whole and served with
its held lines), [hooks_remote.go](../../../internal/formats/cargo/hooks_remote.go) (an upstream's change of a held version recorded);
unit `TestR_CARGO_016_AnUnreadableLineCostsOnlyItsVersion`, `TestR_CARGO_016_HeldLinesStayInTheIndexFile`,
`TestR_REPO_079_AStoredIndexFilesDeletionMarksItsCrate`, integration `cargoremote`, kit `TestR_CARGO_001_Conformance`. An
unreadable line costs only its version (Q-CARGO-49), and a stored file's `404` marks a crate of any spelling (Q-CARGO-46). The
bound of lines, unit `TestR_CARGO_016_*`. The members by their exact names, `ParseLine` of
[line.go](../../../internal/formats/cargo/index/line.go).

- **Periods** (Q-CARGO-16): an index file and `config.json` are fresh for `cache.metadataTtlSeconds` (`600`, crates.io's `max-age`
  [V-live]) and revalidated after it with `If-None-Match`; an answer of `404` is remembered `cache.notFoundTtlSeconds` (`600`), so that
  Cargo's spelling probes of `-` and `_` stay cheap.
- **Immutables**: a `.crate` never changes; a stored one is never fetched again (R-REPO-041).
- **Absences**: the upstream's `404` and `410` of an index file are the crate's absence, answered `404`; any other failure answers `502`
  with R-CARGO-008's body naming the upstream, never `404`. An absence marks the versions the remote holds as gone from the upstream
  (R-REPO-079) when the remote had stored that spelling's file, which the upstream served before, or when the name has neither `-` nor
  `_`; Cargo's probe of a spelling the upstream never served marks nothing (Q-CARGO-46).
- **An unreadable line costs only its version** (Q-CARGO-49): a line is read when it is a JSON object of the file's name in any case, a
  SemVer `vers` and a `cksum` of 64 hexadecimal digits. Its members are read by their exact names, as Cargo reads them; a line that names
  one twice is not read, and one spelled otherwise (`Vers`) decides nothing (Q-CARGO-740). A line that is not read is left out of the served file, the held line of its version
  takes its place where the remote holds it, and the crate's other versions stay served; Cargo itself skips a line it cannot parse
  (`Summaries::parse` of `src/sources/registry/index/mod.rs` [V-doc]). A file of which no line is read is no index file: `502`, and a
  stored file stays.
- **An index file has at most 100,000 lines** ([Q-ARCH-1588](../architecture.md#q-arch-1588--a-remote-reads-100000-lines-of-a-gems-or-a-crates-index-file-and-50000-versions-of-a-pub-listing));
  `swc_core`'s, the longest found on crates.io, has 1,520 [V-live]. The lines are counted before the first is read. A longer file is refused
  whole, `502 upstream_error` with the bound `upstream_document_lines` (R-CUR-034), and the file stored before stays. The lines are then
  read one at a time (`walkIndex`): a `.crate`'s check ends at its line, and the lines a caller keeps are charged to the replica's memory
  (R-ARCH-005).
- **Held lines** (Q-CARGO-18, R-REPO-079): the index file a remote serves is the stored one's lines and, appended, the line of every version
  the remote holds that the stored file no longer lists; such a version carries R-REPO-079's mark, and a client's `Cargo.lock` keeps
  resolving it.
- **Yank**: the stored lines carry the upstream's `yanked`; a yank, an unyank or a new version upstream reaches clients with the next fill
  of the file, a period late at most (Q-CARGO-16); a smaller `cache.metadataTtlSeconds` shortens it per remote. The fill also writes a
  changed line and its `yanked` onto the version row of a held version, so the screens and the held line say what the upstream says
  (Q-CARGO-47), also of a version whose `.crate` is being stored at that moment.
- **Delivery rules** (R-CUR-001) act on the canonical name and version: a held-back version's line is left out and its `.crate` answers
  `403 not_allowed_in_repository` without a request to the upstream.

Acceptance criteria:

- Integration (`cargoremote`): an unknown crate `404`, then no request for 600 s; the stub's `500` `502`; a version the stub drops after
  the remote stored it stays a line; the stub's yank shows after the period and on the version row; a rule that holds back `1.1.0` leaves
  its line out and answers its `.crate` `403`.
- Integration (`cargoremote`): a file with one unreadable line serves the other version and its `.crate`; a crate with `_` the stub
  deletes after the remote stored it is marked, while the `404` of the other spelling of a crate the stub serves marks nothing.
- Unit (`cargo`): each kind of unreadable line is left out alone, a file of no readable line is refused; a held line is appended once, in
  the stored spelling; a stored file's `404` names its crate in every spelling; a file at the bound of lines is read by the fill, the served
  file and the `.crate`'s check, one above it is `502` to each; what is kept is charged and given back.

### R-CARGO-017 · Remote: every `.crate` is checked against its line
Priority: **P2** · Covers: PKG-CARGO-010

Status: **Built**: `BeforeArtifact` of [remote.go](../../../internal/formats/cargo/remote.go), `ChecksumAlwaysVerified` of the
descriptor; integration `cargoremote`, kit `TestR_CARGO_001_Conformance`.

- R-REPO-041 applied to Cargo (Q-CARGO-17): the remote's `BeforeArtifact` of a `.crate` reads the version's line from the index file (filled
  first under its period when it is not stored) and announces its `cksum` as the SHA-256; the engine compares the spooled bytes and refuses
  a difference with `502 upstream_integrity_mismatch`, a security event and nothing stored.
- **Always**: the format declares `ChecksumAlwaysVerified` ([catalog.go](../../../internal/formats/catalog/catalog.go) [V]), so a remote
  cannot be set to `ignore` or `pass-through` (422 with the reason `not_for_kind`): Cargo checks the same `cksum` of every download [V-doc], and a file
  that fails it would be stored, scanned and served for nothing. `require` is what the format does anyway: every line has a `cksum`.
- A version without a line in the index file answers `404` before any request for its `.crate`.

Acceptance criteria:

- Integration (`cargoremote`): a `.crate` whose bytes differ from the stub's line `502` and no item; a version the index file lacks `404`
  without a request; creating a remote with `checksumPolicy: ignore` `422`.

### R-CARGO-018 · Remote: the preset, the connection test, the probe, the catalogue, the shadowing check, the mirror
Priority: **P2** · Covers: PKG-CARGO-010, PKG-CARGO-011

Status: **Built**: the preset ([presets.go](../../../internal/formats/cargo/presets.go)), the probe path, the probe,
the catalogue's lookup, search and `VersionProbe` ([catalogue.go](../../../internal/formats/cargo/catalogue.go), Q-CARGO-48, Q-CARGO-51),
the hint ([probe_hint.go](../../../internal/formats/cargo/probe_hint.go), Q-CARGO-50), the shadowing check's other spellings
([shadow.go](../../../internal/formats/cargo/shadow.go), Q-CARGO-52, Q-CARGO-28420),
the mirror ([mirror.go](../../../internal/formats/cargo/mirror.go), Q-CARGO-53); unit `TestR_REPO_065_WhatAProbeOfCargoIs`,
`TestR_CARGO_018_TheHintNamesTheSparseIndex`, `TestR_REPO_048_ACratesIndexFileIsAlsoAskedWithHyphens`, kit
`TestR_CARGO_001_Conformance`, integration `cargoremote`.

- **The preset** (R-REPO-062, Q-CARGO-19), a switched-off repository of the project `upstream` from the release that brings the format
  (R-REPO-066):

| `id` | Display name | `url` | `extraHosts` | Default |
|---|---|---|---|---|
| `crates-io` | crates.io | `https://index.crates.io/` | `static.crates.io` (the `.crate` files) and `crates.io` (the search), no credential | yes |

- **The connection test** (R-UI-288) ends with the format's probe, `GET <url>config.json` (`probePath`): it passes when the answer is a
  JSON object with a `dl`. The format's hint (`ProbeHinter`, Q-CARGO-50) reads an answer that is no such `config.json`:

| Code | When | The words (English) |
|---|---|---|
| `cargo_git_index` | the answer is a success, `404` or `410`, and the address is a git index's (a folder ending in `.git` or named `crates.io-index`) | The address is a git index. Quader reads sparse indexes only: crates.io's is https://index.crates.io/. |
| `cargo_sparse_index_expected` | the answer is a success, `404` or `410` that is a web page | The address answered with a web page, not as a sparse index. A sparse index's URL is what Cargo's index = "sparse+…" takes, such as https://index.crates.io/. |
| `cargo_config_unreadable` | another success | The address answered, but not with a sparse index's config.json, which names dl. |

- **The probe** (R-REPO-065): `HEAD` of `cargo.crate.get`, "a HEAD of a crate file".
- **The catalogue** (R-CUR-007): `Lookup` by exact name (Q-CARGO-48: the crate's index file in the spelling asked, all `_` and all `-`), a
  name of no crate's shape refused as `422 validation_failed` before any request. `Search` (Q-CARGO-51) where the upstream's `config.json`
  names an `api`: `GET <api>/api/v1/crates?q=&per_page=`, the Book's web API, within a window of the first 100 hits, past which the answer
  says `Truncated` and a narrower word or the lookup finds the crate; a hit is named by its canonical name with its `max_version`, its
  description and its downloads; the hint `cargoSearch`. An upstream without an `api` searches `none` with the guide `cargo` ("A crate",
  `serde`); one whose `api` answers the search `404`, `405` or `501` is `UnavailableError`. `VersionProbe` names a version's `.crate`.
- **The shadowing check** (R-REPO-048, Q-CARGO-52) reads a crate's index file as its package document, in the canonical spelling and,
  for a name with `_`, the spelling with every `_` written `-` (`DocumentSpeller`): crates.io serves only the spelling a crate was
  published under [V-live], so the first publish of `acme_core` is held to `acme-core` on a remote. A name with two or more `_` can mix
  both (`a-b_c`); where neither file is there, the check asks the crate itself, `GET <api>/api/v1/crates/<name>` at the `api` of the
  upstream's `config.json`, which answers every spelling
  ([Q-CARGO-28420](#q-cargo-28420--a-crate-of-mixed-spellings-is-asked-of-the-upstreams-api)):

| The upstream's `api` | The check |
|---|---|
| `200` whose `crate` is the name, in any spelling and case | served |
| `404`, `410`; `405`, `501` (no such route); no `api` in `config.json` (no request) | not served (H-4123) |
| anything else | undetermined: `503 shadow_check_unavailable` without `manage` |

- **The mirror** (R-REPO-051, Q-CARGO-53): `names` only, the crate names the include patterns name literally, canonical and admitted by
  the scope; a pass's plan is every version the index file lists, yanked ones included, newest first, each its `.crate`, within the
  version bounds (R-REPO-052).

Acceptance criteria:

- Unit (`cargo`, `TestR_CARGO_018_TheHintNamesTheSparseIndex`): a web page gives `cargo_sparse_index_expected`, a git index's address
  `cargo_git_index`, a JSON answer without `dl` `cargo_config_unreadable`, a `config.json` and a failure none.
- Kit: the probe and the catalogue's three cases (crates.io's shape, no `api`, an `api` without the route).
- Integration (`cargoremote`): a pass with `include: ["hello"]` stores that crate's versions and asks for no other crate; a publish of
  `acme_core` to a local whose virtual's remote serves `acme-core` is refused with `403 shadows_remote_package`, and one of a name no
  remote serves is published. A publish of `acme_core_util` beside the remote's `acme-core_util` is refused too, after one lookup at the
  `api`, and one of a name with two `_` that no crate has is published.
- Unit (`cargo`): `TestR_REPO_048_ANameWithTwoSeparatorsIsAlsoAskedOfTheAPI`, `TestR_REPO_048_TheAPIsAnswerNamesTheCrate`.

## The virtual class

### R-CARGO-019 · Virtual: merged index files, the first member wins a version, claims
Priority: **P2** · Covers: PKG-CARGO-001

Status: **Built**: [virtual.go](../../../internal/formats/cargo/virtual.go) (the adapter, the merge, the spelling, the
`.crate`), unit `TestR_CARGO_019_EachVersionComesFromTheFirstMemberThatHasIt`, `TestR_CARGO_019_TheFirstMembersSpellingIsTheCrates` and the
probe of a `.crate` through the virtual (`TestR_REPO_065_WhatAProbeOfCargoIsThroughAVirtualRepository`), kit `TestR_CARGO_001_Conformance` (check 5), integration `cargovirtual`.

The catalogue rules out a virtual Cargo repository because lines name their dependencies' registries; they need no rewriting (Q-CARGO-20):
a dependency of the same registry has no `registry` and is read from the registry its line was read from, a dependency of crates.io names
crates.io's index, which the setup replaces with the same virtual repository [V-run]. So a crate published through a virtual is read
through it: a consumer of the local member's own URL does not find the dependencies another member holds.

- **An index file** is the union of the members' lines for `<lname>` (strategy `Merge`, R-REPO-019), after claims, in the members'
  resolution order (tier, position) and each member's own order.
- **Claims decide first** (R-REPO-023): a crate a local member holds is claimed by its canonical name, so no remote member is asked for
  it, and a public crate of the same name cannot add a version (dependency confusion); a manual claim `acme_*` keeps every such name from
  the remote members (H-4064).
- **The same version in two members** (build metadata ignored): the line of the first member in the resolution order is served, the
  others' are left out. A remote member's stored version, its version row, ranks as a cached version (tier `remote cached`), so the line
  comes from the member the `.crate` will come from (Q-CARGO-55); a remote member's lines are read as its own index file reads them, a
  line Quader cannot read left out alone (R-CARGO-016) and a held line of a version the upstream dropped kept.
- **Two spellings** of one canonical name: the lines of the first member's spelling are served and the other spelling's are left out, a
  version only the other member holds among them, and no answer says so; a single local refuses the second spelling (R-CARGO-004).
  The index file of the spelling asked is merged; when it lists a line, the files of the name with every `_` written `-` and with every
  `-` written `_` are merged too, a remote member asked as the shadowing check asks it (Q-CARGO-52). The spelling whose first line comes
  from the first member in (tier, position) is served; the other answers `404`, which sends Cargo on to the next spelling (Q-CARGO-54,
  H-4132). A merge of another spelling that fails marks the answer partial.
- **A `.crate`** comes from the member whose line the index file served, by the same rule, so its bytes are the `cksum` the client read.
- **`config.json`** names the virtual (R-CARGO-003); its `auth-required` is `false` only when the virtual and every member are public.
- A member that cannot answer is left out and the merge goes on (R-REPO-020). A caller who may not fill a remote member sees its stored
  versions only (R-AUTHZ-008); a crate the caller may not read in a member is left out (R-AUTHZ-009).
- **A remote answers clients directly too**: the virtual repository is the recommended registry, not the only one.

Acceptance criteria:

- Unit: each version from the first member over parts in any order, a local's version over a remote's with build metadata, a remote's
  stored version over an earlier remote's line, a line Quader cannot read, a held version, a member the caller may not fill; the spelling
  of the first member served and the other `404`, one merge for a name without `-` and `_`. Kit: check 5.
- Integration (`cargovirtual`, two locals and a remote on the stub): a crate of the three lists the locals' `1.0.0` and the remote's other
  versions, `1.0.0` from the first local with its `.crate`, the stub's `2.0.0` from the remote; a caller who may not fill the remote sees
  its stored versions only; a crate published to the first local, which claims `acme_*`, hides the stub's `9.9.9` of its name and the stub
  is never asked; the second local's `dual-name` served and the stub's `dual_name` `404`.

### R-CARGO-020 · Virtual: publish and yank go to the deploy target
Priority: **P2** · Covers: PKG-CARGO-006, PKG-CARGO-008

Status: **Built**: `writeTarget` of [virtual.go](../../../internal/formats/cargo/virtual.go), the routes of
[routes.go](../../../internal/formats/cargo/routes.go), [publish.go](../../../internal/formats/cargo/publish.go),
[yank.go](../../../internal/formats/cargo/yank.go); integration `cargovirtual`.

- `PUT <virtual>/api/v1/crates/new` goes to the virtual's deploy target as a publish to that local repository, with its checks, the
  shadowing check over both spellings included (R-REPO-048, Q-CARGO-52); without a target it answers `405` (R-REPO-021). The line's
  `registry` rule of R-CARGO-010 compares the virtual's URL too: the routes serve the class `virtual` and the handler names the target
  (Q-CARGO-56).
- `DELETE …/yank` and `PUT …/unyank` on the virtual act on the deploy target's version, `404` when the target does not hold it.
- One registry name in Cargo serves resolution, publish and yank.

Acceptance criteria:

- Integration (`cargovirtual`): a publish to the virtual lands in its target, its dependency that names the virtual's index without
  `registry`, and is in the merged file; its yank and unyank through the virtual; without a target `405` for a publish and a yank; a first
  publish of `core_kit` through the virtual, whose remote serves `core-kit`, `403 shadows_remote_package`.

## Clients and screens

### R-CARGO-021 · Cargo
Priority: **P2** · Covers: PKG-CARGO-004, PKG-CARGO-014

Status: **Built** (the e2e set `cargo`, [cargo_test.go](../../../test/e2e/cargo_test.go), the client image
[test/e2e/cargoclients](../../../test/e2e/cargoclients), the stub in the cluster [cmd/cargostub](../../../test/cargostub/cmd/cargostub);
Cargo 1 among the format's clients in [setup.go](../../../internal/formats/cargo/setup.go)). Search and unyank are the integration tier's.

| Client | Reads | Writes | Its own difference |
|---|---|---|---|
| `cargo` (tested: 1.100.1, the pin of the client image) | `config.json`, index files, `.crate` files, search | publish, yank, unyank | the token verbatim in `Authorization`, only with `auth-required` on reads; `401` on `config.json` before the token; the index URL in `Cargo.lock`; source replacement of crates-io; `cksum` checked on every download; polls the index after a publish |
| `curl` | — | — | the Web API by hand, with `Bearer` |

- The sparse protocol is stable since Cargo 1.68 (the catalogue's PKG-CARGO-001) and authenticated reads (`auth-required`, credential
  providers) since 1.74 [I]; a private repository needs 1.74 or later, a public one 1.68.
- Tools that read a sparse index (Renovate, Dependabot, `cargo-audit` with a registry) read the same routes [I]; Quader writes nothing beyond
  the protocol.
- Quader ships no wrapper around Cargo and keeps no build record of it (PKG-CARGO-014, Q-CARGO-26): Cargo and `curl` are the plain path.

Acceptance criteria: R-CARGO-027's e2e set.

### R-CARGO-022 · Setup snippets and guide
Priority: **P2** · Covers: PKG-CARGO-004

Status: **Built** ([setup.go](../../../internal/formats/cargo/setup.go), [guide.go](../../../internal/formats/cargo/guide.go)
and its sections in [guide/](../../../internal/formats/cargo/guide/), the template functions `registryname` and `envname` of
[setup.go](../../../internal/formats/setup.go); unit `TestR_CARGO_022_…` in both packages, the kit's check 8; web unit `clients.spec.ts`;
the renders `setup-cargo-*` and `guides-class-cargo`).

The client setup (R-API-030) gives each client its snippets (Q-CARGO-21); the token is read from standard input or the environment,
never typed into a command, a URL or a configuration file the snippet writes:

| Client | Configure (`~/.cargo/config.toml`) | Token | Install | Publish |
|---|---|---|---|---|
| `cargo`, virtual or remote | `[registries.quader]` `index = "sparse+<repo>/"`, `credential-provider = "cargo:token"`; `[source.crates-io]` `replace-with = "quader"` | `printf '%s\n' "$QUADER_TOKEN" \| cargo login --registry quader`; in CI `CARGO_REGISTRIES_QUADER_TOKEN` | `cargo add <crate>` (from crates.io through Quader), `cargo add <crate> --registry quader` (the organization's), `cargo build` | `cargo publish --registry quader` (a virtual with a deploy target) |
| `cargo`, local | `[registries.quader-local]` with the same two keys, no replacement | the same with `quader-local` | `cargo add <crate> --registry quader-local` | `cargo publish --registry quader-local` |

- **The registry's name** is the repository key with every character but letters, digits, `-` and `_` replaced by `-`, and `quader-`
  before a key that starts with a digit, which Cargo refuses as a name's first character (Q-CARGO-62) *(example: `quader` stands for it
  above)*; the environment variable is Cargo's form of it (`CARGO_REGISTRIES_<NAME>_TOKEN`, upper case, `-` as `_`). The guide of a
  format, which names no repository, calls it `quader`. Two repositories of one key in two projects get one name, and a `config.toml`
  takes it once: who uses both renames one registry there, in `--registry`, in `publish = [...]` and in its variable.
- **Install** names the registry on a local and a virtual repository (`cargo add <crate> --registry <name>`, the organization's crates)
  and not on a remote, whose crates the replacement serves (Q-CARGO-64); the guide gives the plain `cargo add` of crates.io's crates
  through a virtual one.
- **The organization's crates with `registry = "<name>"`**: the guide says why: a dependency without it is a crates.io dependency in
  `Cargo.lock` and in the line Quader stores, which a machine without the replacement fetches from crates.io (H-4060). The snippet of
  `Cargo.toml` adds `publish = ["<name>"]`, so `cargo publish` cannot reach crates.io by mistake.
- **A public repository** (`auth-required` `false`) gets the configure lines without the token line; a publish still needs it.
- **Left out of the plain path**, each with its reason in the guide: the token in `credentials.toml` written by the snippet (it is
  `cargo login`'s to write), `--token` on the command line (shell history), `[registry] global-credential-providers` (the per-registry
  key is narrower), the git index (Q-CARGO-2).
- **Credential providers**: the guide names `cargo:libsecret`, `cargo:macos-keychain` and `cargo:wincred` as the place for the token
  instead of `credentials.toml`, which `cargo:token` writes in plain text ([V-doc] `registry-authentication.md`).
- **CI**: the guide's GitLab CI and GitHub Actions lines set `CARGO_REGISTRIES_<NAME>_TOKEN` from the CI's secret and write the
  `config.toml` lines into the job's `CARGO_HOME`, the whole file, so a cached `CARGO_HOME` never holds a table twice (Q-CARGO-65).
- The guide (R-UI-049) explains the plain path once: one registry over the virtual repository, crates-io replaced by it, the organization's
  crates with `registry =`, `cargo publish --registry`.

Acceptance criteria:

- Unit (`cargo`, `TestR_CARGO_022_…`): every snippet for the three classes and a public repository; no snippet holds the token in a URL, an
  argument or a written file; the registry name of the key `cargo.all`.
- Web unit and the renders `setup-cargo-*` (R-CARGO-023).

### R-CARGO-023 · The screens of a Cargo repository
Priority: **P2** · Covers: PKG-CARGO-001

Status: **Built** (the data the screens read, `Describe` and `Find` of [view.go](../../../internal/formats/cargo/view.go):
the members `kind` (`cargo-crate`), `crate`, `dependencies`, `features`, `checksum`, `yankedUpstream` and `readmeCut` of a version's
metadata, the README with its file's name, the search by description and keyword; unit `TestR_CARGO_023_…`, integration `cargolocal`.
The screens, [cargo-facts.ts](../../../web/src/app/views/packages/cargo-facts.ts) read by the version's page, the publish line
of the repository's page (Q-UI-2351), the source RustSec of R-VULN-003 (Q-CARGO-63) with the record's own licence (Q-CARGO-13021); web unit `cargo-facts.spec.ts`; the renders
`new-cargo-*`, `setup-cargo-*`, `package-version-cargo*`, `package-cargo-versions` and `repository-cargo-local` of
[cargo.ts](../../../web/e2e/renders/cargo.ts)). A remote's crate is described as a published one, by what its fill read
(Q-CARGO-20420); integration `cargoremote`. A crate names its
content by the line's `cksum`, and a remote's copy that Quader did not read is incomplete, so its page takes the README, the license and the keywords of the oldest
local copy of the same `.crate` the reader may read ([api-and-ui.md Q-UI-2413](../api-and-ui.md#q-ui-2413--an-incomplete-copy-is-described-by-a-complete-copy-of-the-same-content));
unit `TestR_CARGO_023_AVersionIsDescribedByItsPublishItsLineAndItsReadme`.

By the owner's "simple by default" ([R-UI-067](../api-and-ui.md#r-ui-067--three-kinds-of-user-the-plain-user-the-power-user-and-the-administrator)):

- **New Cargo repository** offers local, remote and virtual. Local: the key. Remote: the key, **Upstream URL** with
  `https://index.crates.io/` in the field and **crates.io** as the one-click choice, **Authentication** at None and **Test connection**
  beside the URL with its stages (R-UI-288) and the hint of R-CARGO-018. Virtual: the key, **Members** and **Deployment target**. Periods,
  mirror, delivery and notes stay in the details.
- **A version's page** shows **Crate** in its details (name as published, Rust version, the native library of `links`, licence file,
  authors, categories, the `cksum`; the version, its date and its license stand in the page's facts as for every format, Q-CARGO-66),
  **Dependencies** grouped as Cargo's tables `dependencies`, `build-dependencies` and `dev-dependencies`, each with its requirement, optional ones and a target marked, a renamed one with its package, linked to its page where
  the repository holds it, **Features** (each and what it enables), the README first where there is one, and **Download** of the
  `.crate`; a yanked version carries the mark with its reason, a remote's **Yanked upstream.**, a held one R-REPO-079's mark. The `cksum`
  stands in the version's details with a copy action, never as a column or a title (R-UI-283). A crate's page shows its description,
  keywords, categories and its repository, homepage and documentation links.
- **What a build runs** ([api-and-ui.md](../api-and-ui.md) R-UI-221): a crate with a build script and a procedural macro say so under the
  links, and **Crate** names the build script's file and the crate type `proc-macro`. A crate whose `.crate` Quader did not read says
  nothing of it.
- Package lists, the search and the suggestions find crates by name, by canonical name and by description (R-API-062), a remote's among
  them.
- **A repository's page** shows, where an upload would stand, `cargo publish --registry <name>` with its copy action to a caller who holds
  `deploy` on a local or virtual repository (Q-UI-2351). The command names no address, so a sentence under it names the host where that
  is not the page's ([endpoints.md](../endpoints.md) Q-EP-64020).
- Every view reads again by itself (R-UI-213), every load shows the spinner (R-UI-217), and the page has one scrollbar (R-UI-215).

Acceptance criteria:

- Renders `cargo-*` (both schemes, 390, 1,024 and 1,440 px): a version with README, twelve dependencies of three kinds and five features;
  a yanked version; the three creation flows; the connection test's hint.

## Scanning, exposure, signatures and the Bastion

### R-CARGO-024 · Advisories, the runtime, dependencies, cleanup, quotas and malware
Priority: **P2** · Covers: quader-only

Status: **Built** ([vulnerability.go](../../../internal/formats/cargo/vulnerability.go),
[dependencies.go](../../../internal/formats/cargo/dependencies.go), [cleanup.go](../../../internal/formats/cargo/cleanup.go), the extractor
of [facts.go](../../../internal/formatdata/cargo/facts.go) and its source of the task describe, `crates.io` in `vulnerabilityEcosystems()`
and the default of `public_upstreams`; unit `TestR_CARGO_024_…` in both packages, the kit's lines and ranges, integration `cargolocal` on
a dependent).

- **Advisories** (R-VULN-009, Q-CARGO-24): `VulnerabilityAdapter` with the OSV ecosystem `crates.io` [V-live]; an advisory's package is
  matched by its canonical name (R-CARGO-004), its ranges by R-CARGO-005's order. `crates.io` joins the ecosystems of
  `vulnerabilityEcosystems()` ([vulnerabilities.go](../../../internal/config/vulnerabilities.go) [V], R-VULN-003), and
  `vulnerabilities.matching.public_upstreams` gains `cargo: [index.crates.io, static.crates.io]` as its default, so a remote of the
  preset is matched with `matchPublicAdvisories: auto`.
- **The runtime** (R-VULN-056): none (Q-CARGO-23). `rust_version` is the oldest Rust that builds the crate and every newer Rust builds it.
  The format's row of `TestR_VULN_038_EveryFormatDeclaresTheRuntimeItsVersionsNeed`
  ([runtimes_test.go](../../../internal/formats/all/runtimes_test.go) [V]) is `"cargo": nil` with that reason.
- **Dependencies** (R-API-086): the line's `deps` of the kinds normal and build, by `package` (else `name`) with their requirement;
  `DependencyRanges` answers `RangeHolds` for a candidate the requirement admits and `RangeOutside` for one it does not (R-CARGO-005), and
  `RangeUnknown` for a requirement or a version Cargo does not read. A dev dependency is shown and never matched. A dependency of another
  registry is matched only when that registry is crates.io's index (its git or its sparse URL); a renamed one by its package.
- **Cleanup rules** read the order of R-CARGO-005; `VersionLiner` gives major, minor and patch of the version, build metadata ignored and
  a pre-release in its release's numbers, in one line, a major of 0 included (Q-CARGO-58). No version is protected by the format. Quotas count a `.crate` as every
  stored file.
- **Malware**: every `.crate` is scanned and gated as every stored file (R-MAL-013); ClamAV reads gzip and tar. When the gate holds a file
  back the answer is `403` with R-CARGO-008's body, and a pending check `503` with `Retry-After` (R-MAL-016's row).

Acceptance criteria:

- Unit (`cargo`): the advisory's names and ranges, the kit's ranges and lines (`0.2.3` is major 0, minor 2, patch 3 of the one line),
  `DependencyRanges` over `^0.2`, `~1.2` and `>=1, <1.5`. Unit (`formatdata/cargo`): the extractor reads the requirements of a line with a renamed and a target dependency.

### R-CARGO-025 · Endpoint exposure
Priority: **P2** · Covers: quader-only

Status: **Built** ([exposure.go](../../../internal/formats/cargo/exposure.go), the view of
[filter.go](../../../internal/formats/cargo/filter.go) and the search of [search.go](../../../internal/formats/cargo/search.go); unit
`TestR_CARGO_025_…`, the kit's checks 29 and 35, integration `cargolocal`).

The format implements `Exposure()` (R-EP-018), so its repositories can be served on an endpoint with `exposure: rules` (Q-CARGO-25):

| Dimension (R-EP-012) | For Cargo |
|---|---|
| `packages` | globs over the canonical name |
| `versions` | globs over the version as published, build metadata included (Q-CARGO-60); an entry without wildcards names one version so (`0.1.0+zstd.1.5.6`, [Q-CARGO-13020](#q-cargo-13020--a-rule-names-a-version-with-its-build-metadata)); and `range`: a version requirement of R-CARGO-005, at most 256 bytes (`>=1.2, <2`), read by its comparators' bounds (Q-CARGO-59) |
| `prereleases` | a SemVer pre-release; the rule's `prereleases` decides one the range's bounds hold (Q-CARGO-59) |
| `distTags` | none: Cargo has no tags |

- Filtered: index files (a hidden version's line left out, a crate with none left `404`), `.crate` files of hidden versions `404`, the
  search; a remote's search on such an endpoint answers from its rows, since its upstream's `max_version` is a version the endpoint's rules
  never judged (R-CARGO-014).

Acceptance criteria:

- Unit (`cargo`): the range's edges (`>=1.2, <2`, `^0.2`, 257 bytes); a rule that lists `1.0.1+build.5` decides that version alone, in the
  index file and for its `.crate`. Integration (`cargolocal`): an endpoint whose rule admits `>=1.1`
  lists `1.1.0` and not `1.0.0`, and answers `404` for `1.0.0`'s `.crate`.

### R-CARGO-026 · Signatures and the Bastion
Priority: **P2** · Covers: quader-only

Status: **Built** (the Bastion facts, [bastion.go](../../../internal/formats/cargo/bastion.go); no signature and
`Attests`, [signatures.go](../../../internal/formats/cargo/signatures.go)).

- **Signatures** (R-SIG-022): the format declares none (Q-CARGO-22). Neither crates.io nor Cargo knows a signature of a crate; Cargo checks
  the `cksum` of the index line, which is no signature. R-SIG-002's row is made with this page. `Attests` "every `.crate`": Quader's receipt
  attestation of each stored `.crate`, under the crate's canonical name and its version as published (R-SIG-044's row, Q-CARGO-43); the
  gate judges no item (R-SIG-063's row).
- **The Bastion** (bastion.md) serves a Cargo repository by its rules alone: `.crate` files are Downloads, immutable, with
  `Content-Length` and a strong `ETag` of their SHA-256; `config.json` and index files are documents with an `ETag` and `304`, rendered
  for the Bastion's base URL (R-CARGO-002); the search is `Volatile`, passed through; the owners' `GET` and `/me` are passed through; a
  publish, a yank, an unyank and the owners' `PUT` and `DELETE` are refused `403 read_only` with the shape `galaxy` without the body being
  read (Q-CARGO-36).

Acceptance criteria:

- Kit: the signature declaration, a `.crate` attested and judged by no gate, and the Bastion facts.

## Tests

### R-CARGO-027 · Test suites and their cost
Priority: **P2** · Covers: quader-only

Status: **Built** (each package its own tier's cases; the e2e set `cargo`, the leg `e2e (cargo)` and the nightly's
`format-cargo`).

By the owner's rule "Tests stay runnable" ([CLAUDE.md](../../../CLAUDE.md)), each behaviour once, at the cheapest tier that shows it:

| Tier | Cases | Data | Seconds [I] |
|---|---|---|---|
| Unit and kit | names, versions, requirements, the `.crate` reader, the frame, the line, the bare token, the hint, the snippets, the range, the extractor; the kit's checks | strings and `.crate` files of a few hundred bytes built in the test | about 5 |
| Integration `cargolocal` | R-CARGO-002 to R-CARGO-014, R-CARGO-023's data, R-CARGO-024's dependent, R-CARGO-025 | publish bodies of 300 to 900 bytes built in the test | about 6 to 8 (measured 7.6 s for the area) [V-run] |
| Integration `cargoremote` | R-CARGO-014 to R-CARGO-018 | the counting stub `test/cargostub` with crates of two files and about 300 bytes, its `dl` on a second host | about 9, of which about 5 the stack (measured 8.6 s for the area) [V-run] |
| Integration `cargovirtual` | R-CARGO-014, R-CARGO-019, R-CARGO-020 | the same; three publishes and four further crates on the stub | 5 to 11 for the area (measured 5.1 s and 11.1 s), most of it the stack; the eight cases 1.5 [V-run] |
| e2e `e2e (cargo)` | two cases, one per thing Cargo does differently (R-CARGO-021), and R-STOR-071's case of a link | the image `rust:1.100.1-slim-trixie`; three crates of one line built in the pod and the test; the stub as upstream | go test 10.2 (the smoke test 1.1, the installation about 2.4, the cases 2.7 and 0.8, the link case 2.8); the step 58 on a running cluster, 116 on a new one [V-run]; the leg about 9 runner-minutes [I] |

- **The e2e cases** (Q-CARGO-28, Q-CARGO-68), in the client pod with a `CARGO_HOME` of each case's own below `/tmp`, `CARGO_HTTP_CAINFO`
  naming the stack's CA, and the registry `cargo-all` (Q-CARGO-62) over the virtual repository (a local as deploy target and a remote of the
  stub) that also replaces crates-io, configured by the snippets `client-setup` renders: (1) the login snippet's `cargo login`; `cargo
  publish --registry cargo-all` of a crate of one line whose `Cargo.toml` starts with the publish snippet; `cargo add` of it by the install
  snippet and of the stub's crate through the replacement, and `cargo run` of the consumer prints both; the `Cargo.lock` sources and
  checksums equal the lines Quader serves; `cargo yank --registry cargo-all` of the published version and `cargo build --locked` from an
  empty cache; (2) a revoked token in `CARGO_REGISTRIES_CARGO_ALL_TOKEN`, as CI gives it (Q-CARGO-65): Cargo fails and prints Quader's
  detail of the `401`. R-STOR-071's case (Q-CARGO-42): `cargo fetch` of a fresh crate of a local repository through a `307` to a link of
  the object store, and after the object was altered in the bucket Cargo refuses it on the line's `cksum`.
- The set is `cargo`; it runs on a push only when Cargo's own files change (the word rule of `.github/scripts/e2e-legs.sh`, which takes
  Cargo's own files of the shared packages and no other format's [V]), and in the nightly as `format-cargo`. Its client image is the
  official Rust image pinned by digest, `docker.io/library/rust:1.100.1-slim-trixie@sha256:996ea1f6b13cbc7c6af06cca5e109a178aadc9717bfcd58ca64240f9bbc15e7c`
  [V-live, 2026-12-18], 338,237,799 bytes compressed for amd64 and 298,633,521 for arm64 [V-live], 877 MB unpacked for arm64 [V-run], with
  the forwarder of every client image (`test/e2e/cargoclients`, the set `cargo` of `.github/scripts/client-images.sh`). The pod runs as a
  user without privileges under the Pod Security level `restricted`: Cargo writes nothing outside its `CARGO_HOME` and the crate's
  directory.

## Changes to other pages

Other pages hold what this format adds to them: the preset's row in R-REPO-062's table
([repositories-and-proxy.md](../repositories-and-proxy.md)); R-SIG-002's row
([signatures.md](../signatures.md)); the page's rows in [spec/README.md](../README.md); R-AUTH-001's paragraph and client table, R-ARCH-008's
route field, R-BAS-019's credential (with its ADR);
R-ARCH-003's tree, R-ARCH-005's route row and R-API-079's row; R-MAL-016's row, R-SIG-044's and R-SIG-063's rows, R-STOR-071's
row, the two codes of `CopyCode`; R-REPO-065's probe row, R-REPO-066's preset repository, R-REPO-048's other spellings and
R-REPO-079's stored deletion (Q-REPO-660, Q-REPO-661), R-OPS-049's row, the search hint `cargoSearch` of Q-CUR-166's table, the
contract's `DocumentSpeller` and `StoredDeletion` (Q-ARCH-1338, ADR-701), the probe's three reason codes in the API; the
ecosystems of R-VULN-003, the default of `vulnerabilities.matching.public_upstreams` of R-VULN-010, the formats R-EP-018 names,
R-API-087's row and R-STOR-038's row; R-VULN-003's source RustSec and R-UI-012's publish line.

## Deferred

| Catalog ID | Priority | Note |
|---|---|---|
| PKG-CARGO-007 | P2 | A `.crate` deployed by path, or uploaded on the screen, its line read from the manifest: Cargo's publish JSON is the line's source (Q-CARGO-8). The publish compares the dependencies and features of both (Q-CARGO-5750); the README and the texts of the screens come from the JSON alone. |
| PKG-CARGO-013 | Later | Source replacement across federated members: Quader has no federated class ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-001), and a virtual repository serves what the workaround was for (R-CARGO-019). |

## Security notes

- **Dependency confusion.** A virtual repository merges crate names; a claim of the local's crate keeps every remote away from its
  canonical name, its other spelling of `-` and `_` included (R-CARGO-019, R-REPO-023), and the first publish of a name a remote serves is
  a `manage` holder's decision (R-REPO-048), the check reading a remote's index file in both spellings of an all-`-` or all-`_` name
  and asking the upstream's `api` for a mixed one (Q-CARGO-52, Q-CARGO-28420, H-4123). A name nobody claimed is merged (H-4064), and through the virtual a crate has the first
  member's spelling alone, so a public crate of the other spelling does not resolve beside it (Q-CARGO-54). Outside Quader, a dependency written without
  `registry =` becomes a crates.io dependency (H-4060).
- **What a remote stores is what its line names.** Every `.crate` is held to the `cksum` of the line the client will read, whatever the
  policy, and again to that of the line its row is written from (R-CARGO-017).
- **A version never changes** once published (R-CARGO-011): every `Cargo.lock` that pinned it stays true, and a deleted version cannot
  come back with other bytes.
- **Credentials stay out of URLs and files the setup writes**: the token goes to `cargo login` on standard input or to Cargo's variable;
  the bare token is a credential only on Cargo's routes (R-CARGO-009). `cargo:token` keeps it in plain text, which the guide says and for
  which it names the system's stores.
- **A repository an anonymous caller reads** answers `auth-required: false`, so Cargo sends no token on reads; what it holds is read
  anonymously by design (R-CARGO-003). Every other one answers `true`, a public virtual repository over a member that is not public included.

## Decisions

Each question below was decided by the development agent from the listed options; the choices stand until the owner objects.

### Q-CARGO-1 · A format of its own at `/api/cargo/`

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: files of shared packages named after a format start its e2e leg by the word rule of `e2e-legs.sh`
([e2e-legs.sh](../../../.github/scripts/e2e-legs.sh) [V]); the word `cargo` matches no tracked file below `internal/` and `cmd/` today [V].

| Option | For | Against |
|---|---|---|
| (a) ID `cargo`, directories `internal/formats/cargo` and `internal/formatdata/cargo`; a shared package's file for the format carries the word `cargo` (`wire_cargo_remote.go`, `<n>_cargo.sql`) (chosen) | The name Cargo's users know and the Book uses; the word rule works as it is | — |
| (b) ID `crates` | crates.io's word | The client is Cargo; the catalogue says Cargo |

**Choice:** (a). **Applied in the spec:** R-CARGO-001, R-CARGO-027.

### Q-CARGO-2 · The sparse index only

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: Cargo stores the registry's URL in `Cargo.lock`, and the Book advises against offering both protocols ([V-doc]
`registry-index.md`, "Sparse Limitations"); the sparse protocol is crates.io's default.

| Option | For | Against |
|---|---|---|
| (a) The sparse index only, no setting (chosen) | Plain files over HTTP, one request per crate, served from rows; no git server, no clone, no background build | Cargo before 1.68 cannot read it |
| (b) A git index beside it | Old Cargo | A git server in Quader; two URLs for one repository in lockfiles |
| (c) The catalogue's switch per repository | — | A setting whose one value works |

**Choice:** (a). **Applied in the spec:** R-CARGO-002, R-CARGO-022.

### Q-CARGO-3 · The repository URL is the index; `config.json` names the storage path and the repository

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `sparse+<repo>/` is the index; `dl` is `<repo>/crates/{crate}/{crate}-{version}.crate`, `api` is `<repo>` (chosen) | One URL per repository for the index, the API and the files; the `.crate`'s protocol path is its storage path, which `/files/`, the copy and the signed link share | `{crate}` keeps the line's spelling in the path (one per crate, R-CARGO-004) |
| (b) The catalogue's `<repo>/index/` with the API at `<repo>` | Index and API apart | Two URLs to tell apart in every snippet |
| (c) `dl` `{crate}/{version}/download`, crates.io's | crates.io's path | A protocol path that is no storage path |

**Choice:** (a). **Applied in the spec:** R-CARGO-002, R-CARGO-003.

### Q-CARGO-4 · `auth-required` follows the visibility

Status: **Superseded by [Q-CARGO-67](#q-cargo-67--auth-required-follows-the-anonymous-read-of-the-repository)** on 2026-12-18: a public
virtual repository over members that are not public answered `false`, which no anonymous caller can use (R-AUTHZ-009 rule 6). The
decision as it stood follows.

Context: with `auth-required` Cargo sends the token on every read, without it on none, and a registry with `auth-required` needs a
credential provider on every machine [V-doc]. The catalogue's PKG-CARGO-005 asks for a switch "anonymous download and search".

| Option | For | Against |
|---|---|---|
| (a) `true` unless the visibility is `public` (chosen) | The access the owner's simple path already has (members and visibility, R-UI-067); a public repository works without any credential | A public repository's crates hidden from anonymous readers cannot be read with Cargo |
| (b) Always `true` | Every read authenticated | An anonymous reader of a public repository fails |
| (c) A switch per repository | The catalogue's | A second access setting beside the visibility, in the standard flow or hidden |

**Choice:** (a). **Applied in the spec:** R-CARGO-003, R-CARGO-009.

### Q-CARGO-5 · A bare token is a Quader token on Cargo's routes

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: Cargo sends the stored token verbatim; the Book says "the header value is the API token"; `cargo login` asks for the token found
on `<api>/me` [V-doc]. Quader's stage reads `Bearer`, `Basic` and, on Galaxy's routes, `Token`; a header without a scheme is rejected
([stage.go](../../../internal/auth/stage.go) `credentialHeader` [V]). Q-ANS-4 foresaw that a second scheme would make the route's flag name
the scheme (ansible.md Q-ANS-4). Cargo 1.100 prints "note: the token does not include an authentication scheme" when a registry refuses a
token without one [V-doc], and sends `Bearer <t>` when that is the stored value [V-run].

| Option | For | Against |
|---|---|---|
| (a) The route declares its scheme: Galaxy's `Token` and Cargo's bare token are values of one field of `formats.Route`; the stage and the Bastion read a bare well-formed token on a route that declares it, method `cargo_token` (chosen) | The token the person pastes from the page Cargo names works; CI sets the token as it is; scoped to Cargo's routes; Q-ANS-4's own path | A contract change (ADR) of the route and the stage, the Galaxy routes renamed with it; about 1.5 builder-days |
| (b) A second flag beside `TokenScheme` | Galaxy untouched | Two booleans for one fact, against Q-ANS-4's word |
| (c) The setup writes `Bearer <token>` and Quader changes nothing | No platform change; Cargo sends it verbatim | Every person who pastes the token from the token page, as `cargo login` asks, gets a `401`; every CI line carries `Bearer ` |

**Choice:** (a). **Applied in the spec:** R-CARGO-009; Changes to other pages (identity-and-authentication.md, architecture.md,
bastion.md).

### Q-CARGO-6 · crates.io's name rules; one crate per canonical name

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: Cargo allows any alphanumeric, `-` and `_`; the Book lists crates.io's stricter rules and asks registries to consider them
([V-doc] `registry-index.md`, "Name restrictions").

| Option | For | Against |
|---|---|---|
| (a) crates.io's rules; the identity the lower-case name with `-` as `_`; a second spelling refused in a local (chosen) | A crate that may move between Quader and crates.io; `acme-core` and `Acme_Core` cannot be two crates of one repository, which a reader takes for one; patterns written in any spelling hold | A name Cargo allows (non-ASCII) is refused |
| (b) Cargo's rules, the name as written | Anything Cargo publishes | Look-alike names side by side |
| (c) Case folded only | Fewer refusals | `acme-core` and `acme_core` side by side |

**Choice:** (a). **Applied in the spec:** R-CARGO-004.

### Q-CARGO-7 · Versions and requirements in a leaf of the format

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: Masterminds/semver v3.5.0 is a direct requirement for Helm ([go.mod](../../../go.mod) [V]); its constraints read `1.2.3` as `=1.2.3`
and its pre-release rule differs from Cargo's [I].

| Option | For | Against |
|---|---|---|
| (a) `internal/formats/cargo/semver`: SemVer 2.0 versions and Cargo's requirement grammar, tested against the Book's tables (chosen) | Cargo's meaning, caret by default, the left-most non-zero part, its pre-release rule; a leaf like Helm's | Some 300 lines to keep equal to Cargo's, held by the tables |
| (b) Masterminds/semver | A library already in `go.mod` | Another default operator and another pre-release rule: a range would admit what Cargo refuses |

**Choice:** (a). **Applied in the spec:** R-CARGO-005, R-CARGO-024, R-CARGO-025.

### Q-CARGO-8 · A version is published through the Web API; its line is Cargo's JSON

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.
Superseded in part by [Q-CARGO-5750](#q-cargo-5750--the-dependencies-and-features-of-a-publish-are-those-of-its-cargotoml): the JSON's dependencies and features are compared with the manifest's.

Context: Cargo sends the line's facts as JSON beside the `.crate`, renamed dependencies, other registries and features resolved
([V-doc] `crates-io/lib.rs`); the `.crate` holds the normalized manifest from which a registry could derive them too.

| Option | For | Against |
|---|---|---|
| (a) The line from the JSON; the manifest checked for name, version, `links` and `rust-version`; no deploy by path and no upload on the screen (chosen) | The line is what Cargo itself computed for the index; no manifest normalization to repeat; a crate whose manifest names another crate or version is refused | A client other than Cargo can send dependencies the manifest does not have (until Q-CARGO-5750); PKG-CARGO-007 deferred |
| (b) The line from the manifest, which also allows a deploy by path | One source of truth; `curl -T` works | Cargo's mapping of `[target]`, renamed, workspace and registry dependencies rewritten in Go, each a place to differ from Cargo |
| (c) Both, compared | A mismatch found | (b)'s cost for a check |

**Choice:** (a). Unstable artifact dependencies are refused. **Applied in the spec:** R-CARGO-007, R-CARGO-010; the Deferred table.

### Q-CARGO-9 · `Cargo.toml` read with BurntSushi/toml v1.6.0

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: github.com/BurntSushi/toml is in [go.mod](../../../go.mod) as an indirect requirement at `v1.4.1-0.20240526193622-a339e1f7089c`
[V], through tooling; its newest release is v1.6.0 [V-live, proxy.golang.org].

| Option | For | Against |
|---|---|---|
| (a) BurntSushi/toml direct at v1.6.0, one version in `go.mod` for the tooling too (chosen) | A library the module graph has; the newest release everywhere (one version of every dependency) | The tooling's pseudo-version moves forward with it |
| (b) Another TOML library | — | A second TOML parser in the module graph |
| (c) A reader of `[package]` alone | No dependency | TOML's four string forms and its tables written again for untrusted input |

**Choice:** (a). **Applied in the spec:** R-CARGO-007.

### Q-CARGO-10 · A version once; the same file again answers `200`; a tombstone keeps the checksum

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The same `.crate` again `200` with a warning, another `409` for every caller; after a delete the same file may return (chosen) | `Cargo.lock` pins the `cksum`; a script's retry succeeds; Go's rule (go.md Q-GO-5) | A repeat that changes nothing still answers success |
| (b) Every second publish `409` | crates.io's answer | A retried pipeline fails on a version it published |
| (c) `overwrite` replaces | The platform's action | Every consumer's `Cargo.lock` breaks |

**Choice:** (a). **Applied in the spec:** R-CARGO-011.

### Q-CARGO-11 · Errors are Cargo's error list in the Galaxy shape; a `401` names `/me`

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: Cargo prints `errors[].detail` and ignores other fields ([V-doc] `crates-io/lib.rs`, `ApiError` has `detail` alone and no
`deny_unknown_fields`); the Bastion's shape `galaxy` writes `errors[]` with `status`, `code`, `title` and `detail`, and answers a gateway
failure `503` ([shape.go](../../../internal/bastion/engine/shape.go) [V]).

| Option | For | Against |
|---|---|---|
| (a) The shape `galaxy`'s body at the main installation and the Bastion; `Basic` and `Cargo login_url` challenges on a `401` (chosen) | One body Cargo prints, with Quader's code for `curl` and logs; no new shape at the Bastion; Cargo names the token page in its error | A `502` of the Bastion reaches Cargo as `503`, which Cargo retries as any `5xx` [I] |
| (b) A shape `cargo` of `detail` alone | The Book's minimum | A new shape in the Bastion's engine for fewer facts |
| (c) Problem details | The platform's default | Cargo prints a debugging message instead of the reason |

**Choice:** (a). **Applied in the spec:** R-CARGO-008, R-CARGO-026.

### Q-CARGO-12 · Yank through the platform's `Yanker`

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: the `Yanker` names Cargo as a coming implementer ([yank.go](../../../internal/formats/yank.go) [V], architecture.md
Q-ARCH-1178); a PyPI remote records its upstream's yank (pypi.md Q-PYPI-63).

| Option | For | Against |
|---|---|---|
| (a) Cargo's routes and the screens run the format's `Yanker`; a remote records its upstream's yank; a virtual's protocol yank goes to its deploy target (chosen) | One state, one audit event, one mark on the screens; one registry name in Cargo serves yank too | A reason given on the screen is not in the line |
| (b) Cargo's routes only | Less to build | The screens cannot yank |

**Choice:** (a). **Applied in the spec:** R-CARGO-012, R-CARGO-020.

### Q-CARGO-13 · Owners are Quader's members

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: Cargo's owners answer needs each owner's numeric `id` and `login` ([V-doc] `crates-io/lib.rs`, `User`); who may publish is
Quader's members and roles (R-UI-067).

| Option | For | Against |
|---|---|---|
| (a) `403` with a detail that names the repository's members page (chosen) | One place decides who publishes; the detail tells the person where | `cargo owner --list` lists nothing |
| (b) The list from the members who may publish, numbered | `--list` answers | Member names to every reader; numbers that are no Quader identity; add and remove still impossible |
| (c) Owners of Quader's own per crate | crates.io's model | A second access model beside members, against the simple path |

**Choice:** (a). **Applied in the spec:** R-CARGO-014.

### Q-CARGO-14 · Search from rows, a remote's upstream, a virtual's members

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) A local from its rows, a remote through its upstream's `api` as a `Volatile` query kept per replica, a virtual its members' answers in order (chosen) | `cargo search` finds crates.io's crates through Quader as it does without it; the remote's egress rules apply | A remote's answer is the upstream's ranking (H-4064) |
| (b) Stored crates only | No egress for a search | `cargo search` through a remote finds what someone fetched before |

**Choice:** (a). **Applied in the spec:** R-CARGO-014.

### Q-CARGO-15 · A remote reads a sparse index; the upstream's `config.json` is its discovery document

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: the catalogue's PKG-CARGO-010 and PKG-CARGO-011 give a remote two URLs, an upstream URL and a registry URL; the `Discoverer`
exists for a format whose addresses follow a document ([remote.go](../../../internal/formats/remote.go) [V], NuGet's service index).

| Option | For | Against |
|---|---|---|
| (a) One URL, the sparse index's; `dl` and `api` from its `config.json` (chosen) | What Cargo itself reads; crates.io, another Quader and any sparse registry alike; the `.crate`'s host follows `dl` | A `dl` host must be added to `extraHosts` |
| (b) The catalogue's two URLs | — | A second URL that `config.json` already names |

**Choice:** (a). **Applied in the spec:** R-CARGO-015.

### Q-CARGO-16 · An index file is fresh for 600 s and an absence is remembered 600 s

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `600` and `600` (chosen) | crates.io's own `max-age` [V-live]; Cargo's spelling probes stay cheap | A new release or a yank reaches clients up to ten minutes late |
| (b) `60` and `60` | Fresher | Ten times the upstream requests for every resolution |
| (c) The platform's `1800` for absences | One default | A crate published upstream stays absent for half an hour after a miss |

**Choice:** (a). **Applied in the spec:** R-CARGO-001, R-CARGO-016.

### Q-CARGO-17 · Every `.crate` is checked against its line, whatever the policy

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The line's `cksum` announced in `BeforeArtifact`; `ChecksumAlwaysVerified`, as npm (chosen) | What is stored and scanned is what Cargo will accept; npm's precedent (R-NPM-025) | The `.crate`'s line is read before its fill |
| (b) The policy decides | One rule for all | `ignore` stores files every client refuses |

**Choice:** (a). **Applied in the spec:** R-CARGO-017.

### Q-CARGO-18 · A remote serves its upstream's lines and holds the lines of versions it stored

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: the catalogue's PKG-CARGO-010 leaves open how a remote rewrites the upstream's `config.json`; every remote keeps serving what its
upstream deleted ([repositories-and-proxy.md](../repositories-and-proxy.md) Q-REPO-494, R-REPO-079).

| Option | For | Against |
|---|---|---|
| (a) Lines as they came, the remote's own `config.json`, held lines appended (chosen) | A line's `registry` of none means "where it was read", which is the remote or its virtual; the `cksum` stays crates.io's; a locked version keeps resolving | — |
| (b) Lines rewritten to name the remote | — | Nothing to gain; a line that differs from crates.io's |

**Choice:** (a). **Applied in the spec:** R-CARGO-015, R-CARGO-016.

### Q-CARGO-19 · One preset, crates.io, with its file and API hosts

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `crates-io`, "crates.io", `https://index.crates.io/`, `extraHosts: static.crates.io, crates.io` without credential (chosen) | Cargo's default registry; the hosts its `config.json` names [V-live] | — |
| (b) Also a mirror of another region | — | A third party's mirror as a suggestion; a URL is typed as easily |

**Choice:** (a). **Applied in the spec:** R-CARGO-018; R-REPO-062's table.

### Q-CARGO-20 · A virtual repository, which the catalogue rules out

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: the catalogue's PKG-CARGO-001 says a virtual repository "would have to rewrite" the dependencies' registries, changing the
checksum. Read in Cargo: a line's `registry` of none means the registry the line was read from, a crates.io dependency names crates.io's
index, and the `cksum` covers the `.crate` alone [V-doc]; one registry that is also crates-io's replacement resolves and builds both
[V-run].

| Option | For | Against |
|---|---|---|
| (a) A virtual repository that merges index files after claims, the first member winning a version (chosen) | One registry for the organization's crates and crates.io's, one token, one setup; claims keep crates.io off the organization's names | A crate read outside the virtual may miss dependencies another member holds |
| (b) Local and remote only, two registries in every setup | The catalogue's | Two registries, two tokens; no claim protects a name across them |

**Choice:** (a). **Applied in the spec:** R-CARGO-001, R-CARGO-019, R-CARGO-020.

### Q-CARGO-21 · The setup writes the registry, the provider and the replacement; the token goes to `cargo login`

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `[registries.<name>]` with `index` and `credential-provider = "cargo:token"`, `[source.crates-io] replace-with`, the token by `cargo login` from standard input or `CARGO_REGISTRIES_<NAME>_TOKEN` (chosen) | Every crate through Quader; the token never in a written file of the snippet, a URL or an argument; the narrowest provider setting | The organization's crates still need `registry =` in `Cargo.toml` (H-4060) |
| (b) The catalogue's `[registry] default` and `global-credential-providers` | Fewer `--registry` flags | `cargo publish` without a flag goes to Quader only by the default; every registry gets the provider |
| (c) The token in `credentials.toml` written by the snippet | One step | The token in a file the snippet shows |

**Choice:** (a). **Applied in the spec:** R-CARGO-022.

### Q-CARGO-22 · The format declares no signature

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) None: neither crates.io nor Cargo knows a signature of a crate (chosen) | R-SIG-002 names what an ecosystem knows; the `cksum` is a checksum | — |
| (b) The index line's `cksum` as a registry signature | Something to show | A digest signs nothing |

**Choice:** (a). **Applied in the spec:** R-CARGO-026; R-SIG-002's row.

### Q-CARGO-23 · The format declares no runtime

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) None: `rust_version` is a minimum every newer Rust meets (chosen) | No version runs only on an ended Rust | — |
| (b) Judge `rust_version` against Rust's support | A grade | Every crate of `1.60` would grade as ended, though Rust 1.100 builds it |

**Choice:** (a). **Applied in the spec:** R-CARGO-024.

### Q-CARGO-24 · Advisories from OSV's `crates.io`, matched by the canonical name

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) OSV's `crates.io` (RustSec and GitHub's advisories), the canonical name, Cargo's order (chosen) | The source the platform reads for every format [V-live]; a name OSV writes in another spelling of `-` still matches | — |
| (b) The RustSec database itself | Its own fields | A second import path for the same records |

**Choice:** (a). **Applied in the spec:** R-CARGO-024.

### Q-CARGO-25 · Exposure by name, version and Cargo's requirement

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `ExposureAdapter` with packages, versions and a range in Cargo's requirement grammar (chosen) | The grammar a Cargo user writes in `Cargo.toml`; R-CARGO-005's leaf | — |
| (b) Not exposable | Nothing to build | A Cargo repository could never be served on an endpoint with rules |

**Choice:** (a). **Applied in the spec:** R-CARGO-025.

### Q-CARGO-26 · No wrapper and no build record

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: the catalogue's PKG-CARGO-014 describes a companion client that writes the configuration and records builds.

| Option | For | Against |
|---|---|---|
| (a) No wrapper: the setup's snippets and Cargo itself (chosen) | Cargo's configuration is three lines; Go's choice (go.md Q-GO-17) | No build record of Cargo |
| (b) A companion command | One command for the setup | A client to build, ship and keep in step with Cargo |

**Choice:** (a). **Applied in the spec:** R-CARGO-021.

### Q-CARGO-27 · `cksum` and `pubtime` are Quader's

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Quader computes `cksum` from the bytes it stores and writes `pubtime` at the publish (chosen) | The checksum is of what is served; the time is the registry's, as the Book says | — |
| (b) No `pubtime` | Less | Cargo's resolver and tools that read the time get none |

**Choice:** (a). **Applied in the spec:** R-CARGO-007, R-CARGO-010.

### Q-CARGO-28 · One e2e set of two cases in the official Rust image

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: `cargo build` and a verified publish need `rustc` [V-run]; the runner has no Rust; every format with a client of its own runs it in
a pinned image ([client-images.sh](../../../.github/scripts/client-images.sh) [V]).

| Option | For | Against |
|---|---|---|
| (a) The set `cargo`: one case of publish, build through the virtual, yank and a locked build, one of a refused token; the image `rust:1.100.1-slim-trixie` by digest (chosen) | What only Cargo shows (the bare token, `auth-required`, the frame, the poll, the lock, the replacement, the yank) in two cases; the pattern of every client image | 329 MB compressed to pull per leg |
| (b) Rust installed on the runner per leg | No image | A second way to pin a tool, a download from the Rust project per leg |
| (c) A case per class | Each class by the client | The classes are the integration areas'; three cases where one shows the client's differences |

**Choice:** (a). **Applied in the spec:** R-CARGO-027.

### Q-CARGO-29 · The rule libraries are four leaves below the format

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: R-ARCH-008 keeps a format out of its own data port ([imports.go](../../../internal/archtest/imports.go) [V]) and a data port, a
domain package, out of an edge package ([layers.go](../../../internal/archtest/layers.go) [V]); the publish reads names, versions and the
`.crate`, the data port the lines and the versions' order.

| Option | For | Against |
|---|---|---|
| (a) Leaves `internal/formats/cargo/names`, `semver`, `index` and `crate` (chosen) | The format and its data port import them, as PyPI's `pep440` and Conda's `condapkg`; only `crate` imports the TOML module | Four rows in the layer table |
| (b) One leaf for all of it | One row | Every importer of a name rule imports the TOML module and the tar reader |
| (c) `internal/formatdata/cargo` | One package for the format's data | The format could not read a publish without its data port |

**Choice:** (a). **Applied in the spec:** R-CARGO-004 to R-CARGO-007, R-CARGO-010; R-ARCH-002's layer list ([architecture.md](../architecture.md)).

### Q-CARGO-30 · Requirements are the semver crate 1.0.27's grammar and matching

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: Cargo 0.101.0 parses requirements with the semver crate `1.0.27` ([V-doc] `Cargo.toml` of the tag `rust-1.100.0`); the Book's
tables ([V-doc] `specifying-dependencies.md`) show its meaning, not its grammar: neither `x` nor `>=1.*`, nor what a space may stand.

| Option | For | Against |
|---|---|---|
| (a) The crate's grammar and matching, as `src/parse.rs` and `src/eval.rs` of 1.0.27 write them; a bound of 1,024 bytes (chosen) | Every requirement Cargo writes reads, and means what Cargo makes of it: `x` and `X`, spaces only, 32 comparators, an operator before a wildcard kept; the crate's own test cases hold the leaf | A port of some 300 lines to keep equal when Cargo moves to another major version of the crate |
| (b) The Book's tables alone | A shorter reader | A requirement Cargo writes (`1.x`, `>= 1.2`) refused or read otherwise |

**Choice:** (a). **Applied in the spec:** R-CARGO-005.

### Q-CARGO-31 · `Cargo.toml` is scanned for its nesting and its keys before BurntSushi/toml parses it

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: BurntSushi/toml v1.6.0 has no bound of its own and keeps the whole path of every key it reads. Measured on 2026-12-17 (a development
machine, one run each): 24 KiB of nested inline tables cost it 1.8 GB of allocations in 0.86 s, a dotted key of 4,000 parts 643 MB in 0.36 s,
and 1 MiB of nested inline tables did not finish within 60 s. A manifest `cargo package` writes nests two levels and has keys of up to
five parts.

| Option | For | Against |
|---|---|---|
| (a) One linear scan of keys, strings, comments, arrays and inline tables: 32 levels, 32 parts a key, 32,768 parts in the paths of all keys (chosen) | Measured on the same day, the worst document within the bounds cost 50 ms and 90 MB of allocations, a megabyte past a bound is refused by the scan within 15 ms; any manifest Cargo writes passes | About 150 lines that follow TOML's four string forms; a document it reads otherwise than the parser is one the parser refuses |
| (b) A smaller bound on the bytes of `Cargo.toml` | No scan | 24 KiB already costs 1.8 GB; a crate with thousands of features has a large manifest |
| (c) A reader of `[package]` alone | No parser | Q-CARGO-9's option (c), declined: TOML's string forms and tables written again for untrusted input |

**Choice:** (a). **Applied in the spec:** R-CARGO-007.

### Q-CARGO-32 · A `.crate` holds no link

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: `cargo package` writes every file as a regular entry, the content of a symbolic link's target included, below
`<name>-<version>` with the version as written ([V-doc] `src/ops/cargo_package/mod.rs`, `fn tar`); the untrusted tar reader admits
links inside an archive only when a format asks for it ([tar.go](../../../internal/formats/untrusted/tar.go) [V]).

| Option | For | Against |
|---|---|---|
| (a) No link of any kind; directories and files below the folder only (chosen) | Nothing Cargo writes is refused; a link is a name that two extractors may resolve differently | A hand-made `.crate` with a link is refused |
| (b) Links inside the folder admitted | A hand-made archive's links kept | A reading of the archive Cargo never needs |

**Choice:** (a). **Applied in the spec:** R-CARGO-007.

### Q-CARGO-33 · The publish JSON is checked where a value names a crate, a version or a kind

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.
Superseded in part by [Q-CARGO-5752](#q-cargo-5752--a-target-and-a-feature-are-read-in-cargos-grammar-and-what-newer-versions-of-it-may-add): targets and features are checked in `Cargo.toml`.

Context: the line is written from the JSON (Q-CARGO-8); Cargo checks a feature name and a `target` when it parses the manifest it
publishes, and the Book leaves a registry to check what it wants ([V-doc] `registry-web-api.md`).

| Option | For | Against |
|---|---|---|
| (a) The name, the version, each dependency's name, renamed key, requirement and kind, and `rust_version`; feature names, `target` and the screens' texts as sent (chosen) | What a resolution, a claim, a pattern and the advisory match read is checked; nothing of Cargo's `cfg()` grammar or feature syntax written again | A hand-made publish can write a feature or a `target` Cargo does not read (until Q-CARGO-5752) |
| (b) Also feature names and `cfg()` targets | No line Cargo cannot read | Cargo's feature and platform grammars written again in Go |
| (c) Only what the Book's examples call required | Less to keep | A dependency's kind or key that no client reads would stand in the line |

**Choice:** (a). **Applied in the spec:** R-CARGO-010.

### Q-CARGO-34 · One row per crate version holds its line, its texts, its yank and its tombstone

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: an index file lists every version of a crate in publish order and changes only by a yank (R-CARGO-006); a removed version keeps
its `cksum` and the crate keeps its spelling (R-CARGO-004, R-CARGO-011); the platform's package rows hold versions, not lines.

| Option | For | Against |
|---|---|---|
| (a) `cargo_versions` keyed by repository, canonical name and canonical version, with the spelling, the version, `seq`, `cksum`, the line, the yank, the publish's texts and a `state` of `live`, `trashed` or `deleted`; a foreign key to the repository, named in the purge function (chosen) | One indexed read gives a crate's lines in order; the spelling and the tombstone stay when the `.crate` goes; a yank is one row's update | The line's `yanked` and the column are written together |
| (b) The line kept as an item beside the `.crate` | Served like a file | A crate's index file is many items; a yank rewrites a file |
| (c) The line rebuilt from the package version's attributes | No table of the format | The JSON's dependencies would have to be kept anyway; a tombstone has no version row |

**Choice:** (a). **Applied in the spec:** R-CARGO-004, R-CARGO-006, R-CARGO-011.

### Q-CARGO-35 · An index file is read from the rows on every request

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: R-CARGO-006 named a rendition per package revision (R-ARCH-012). A local's index file is the concatenation of its crate's lines,
which one indexed query returns in order; Cargo revalidates it with `If-None-Match` on every resolution.

| Option | For | Against |
|---|---|---|
| (a) Read per request, the `ETag` the SHA-256 of the body, `304` on a match (chosen) | Current at once after a commit and a yank on every replica; no cache to invalidate; the same path for a caller whose read is filtered | Every read costs the query and the filter, also when the answer is `304` (H-4108) |
| (b) A rendition per package revision | A repeated read costs a cache lookup | The rendition key must carry the caller's filter and the endpoint's view; a yank must raise the revision before the next read on every replica |

**Choice:** (a). **Applied in the spec:** R-CARGO-006.

### Q-CARGO-36 · Owners are three routes, and every reader of the repository gets their `403`

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: `cargo owner` sends `GET`, `PUT` and `DELETE` to one path (R-CARGO-014); a route has one kind, and a route of the kind `Admin`
asks the action its declaration names. Q-CARGO-13 answers all three with a sentence about members.

| Option | For | Against |
|---|---|---|
| (a) `cargo.owners.get` (`Computed`), `cargo.owners.add` (`PUT`) and `cargo.owners.remove` (`DELETE`), both `Admin` with the action `read` (chosen) | Each method one route, as every other route of the format; the sentence reaches every reader, who is the person `cargo owner` would help; the Bastion refuses the two writes `403 read_only` without asking | Two route names for one refusal |
| (b) One route `cargo.owners.change` for `PUT` and `DELETE`, the action `deploy` | The spec's first table | A reader gets a bare `403` without the sentence |

**Choice:** (a). **Applied in the spec:** R-CARGO-002, R-CARGO-014, R-CARGO-026.

### Q-CARGO-37 · The search is the repository's read; its crates are filtered; it reads at most 1,000 crates

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: a search answers from many crates (R-BAS-081); a caller's grant may name crates alone (R-AUTHZ-016), as a conda channel's does
([conda.md](conda.md) Q-CONDA-37); `per_page` is at most 100 and Cargo shows one page.

| Option | For | Against |
|---|---|---|
| (a) Decided by the host's read scope: a reader of the whole repository is answered without a per-crate check; a reader of some crates gets the crates whose versions it may read, counted in `total`; at most the first 1,000 matching crates are read, the exact name first (chosen) | A package-scoped reader finds its crates; the work of a search is bounded | `total` and the page stop at the 1,000 crates read (H-4068) |
| (b) The read of the search path alone | One decision | A reader of some crates is refused the search |
| (c) Every matching crate read | An exact `total` | A one-letter query reads every version of the repository |

**Choice:** (a). **Applied in the spec:** R-CARGO-014.

### Q-CARGO-38 · The repository's own index URL is the one of the endpoint the publish came on

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.
Superseded by [Q-CARGO-5751](#q-cargo-5751--this-registry-is-the-repository-on-every-endpoint-an-address-quader-does-not-know-is-taken-as-cargo-sends-it): the repository's URL counts on every endpoint.

Context: Cargo sends no `registry` for a dependency of the registry it publishes to [V-run]; a hand-made publish or a crate published
through one registry name and depending through another may send the repository's URL; R-CARGO-010 named every endpoint's URL.

| Option | For | Against |
|---|---|---|
| (a) The repository's URL on the endpoint of the request, with or without `sparse+` and a last `/` (chosen) | The URL the request itself proves; no list of endpoints read in the publish | The same repository's URL on another endpoint stays in the line (until Q-CARGO-5751) |
| (b) Every endpoint's URL of the repository | The spec's first text | The publish reads the endpoint configuration and every host root to rebuild each URL |

**Choice:** (a). **Applied in the spec:** R-CARGO-010.

### Q-CARGO-39 · A yank in the state it asks for changes nothing; Cargo's yank keeps the platform's reason

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: Cargo asserts `{"ok":true}` and sends no reason (R-CARGO-012); the platform's operation takes a reason for the screens.

| Option | For | Against |
|---|---|---|
| (a) The same state again answers `200` and writes no row, event or revision; Cargo's yank of a version the platform yanked keeps its reason; the platform's yank with another reason changes the reason (chosen) | A repeated `cargo yank` is harmless; the reason a person wrote is not erased by a client that cannot send one | — |
| (b) Every yank writes the row | One path | An audit event and a revision for nothing; Cargo's yank clears the reason |

**Choice:** (a). **Applied in the spec:** R-CARGO-012.

### Q-CARGO-40 · A restored line keeps its place; a tombstone published again is listed last

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: an index file lists its lines in the order of `seq` (R-CARGO-006); a trashed row keeps its `seq`, and the upsert of a publish
gives a tombstone a new one (`seq = DEFAULT`, `CargoPutVersion`). Cargo selects a version by its number, not by its line's place [I].

| Option | For | Against |
|---|---|---|
| (a) The restore keeps `seq`; a publish or a copy of a tombstone takes a new one (chosen) | A restore undoes the delete; a version taken back is a publish, which the order is of | The order of a file then is not the order of first publishes |
| (b) Both take a new `seq` | One rule | A restore reorders a file that changed only by a mistake undone |
| (c) Both keep `seq` | A version's first place | A publish after a delete is not where a publish goes |

**Choice:** (a). **Applied in the spec:** R-CARGO-011, R-CARGO-013.

### Q-CARGO-41 · A copy is decided by the publish's own check and answers its codes

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: a copy's per-item codes are the closed list `CopyCode` of the API, which the copy dialog says in a sentence each
([storage.md](../storage.md) R-STOR-019); the publish refuses a second spelling with `cargo_name_taken` and a version taken with another
file with `cargo_version_exists` (`admissible` of [publish.go](../../../internal/formats/cargo/publish.go)).

| Option | For | Against |
|---|---|---|
| (a) The copier calls `admissible` with the source row's spelling and `cksum`; the two codes join `CopyCode` (chosen) | One rule for a version entering a repository; the dialog names Cargo's reason, as it does Helm's and Go's | Two codes and two sentences more |
| (b) The platform's `conflict` | No list change | A refusal the reader cannot tell from any other |

**Choice:** (a). **Applied in the spec:** R-CARGO-013.

### Q-CARGO-42 · `cargo.crate.get` declares that Cargo checks a `.crate`, on the evidence of its source

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: a route that declares `ClientDigest.Checks` may hand a download to a signed link of the object store, on the evidence of the
client's source or of an e2e case (storage.md R-STOR-071). Cargo compares every downloaded `.crate` with the line's `cksum` ([V-doc]
`download.rs`) and follows a redirect to another host without `Authorization` [V-run].

| Option | For | Against |
|---|---|---|
| (a) Declare on the source's evidence; the e2e case runs the client against a link (chosen) | The rule's first form of evidence; a large crate leaves the replica's path as an image layer does | The evidence is read, not run |
| (b) Declare once an e2e case shows it | The client shown | Every download passes the replica until then |

**Choice:** (a). **Applied in the spec:** R-CARGO-002; [storage.md](../storage.md) R-STOR-071's row.

### Q-CARGO-43 · A `.crate` is attested under its canonical name and its version as published

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The canonical name and the version as published, the package row's (chosen) | The names the version's screen and the API show; one crate per canonical name (R-CARGO-004) | The crate's spelling is not in the statement |
| (b) The spelling and the version as published | The name `Cargo.toml` writes | Two spellings of one crate would read as two subjects across repositories |

**Choice:** (a). **Applied in the spec:** R-CARGO-026; [signatures.md](../signatures.md) R-SIG-044's row.

### Q-CARGO-44 · A route has one kind in every class: the index file `Metadata`, the search `Volatile`

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: a route declares one `Kind` ([route.go](../../../internal/formats/route.go) [V]); the class decides only which handler answers.
A remote's index file is a stored document of its upstream and its search a query of it, which the engine reaches through the kinds
`Metadata` and `Volatile` (`Classify` of [routes.go](../../../internal/formats/cargo/routes.go)).

| Option | For | Against |
|---|---|---|
| (a) `Metadata` and `Volatile` for every class, as NuGet's routes do (chosen) | One route, one kind; a remote's request path and the limits read the kind of what a client asks | A local's index file and search count as metadata and volatile reads in the limits and the metrics |
| (b) Two routes per path, one per class | Each class its own kind | Two matchers for one path; the route table no longer names one route per request |

**Choice:** (a). **Applied in the spec:** R-CARGO-002.

### Q-CARGO-45 · The `.crate`'s address is expanded from `dl` when it is fetched

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: a remote fetches a `.crate` at the address the upstream's `dl` names for the line (R-CARGO-015). The platform offers a map of
URLs a document names (`DocumentNamedArtifacts`, the URL map's rows) and the discovery document every request of a fetch reads.

| Option | For | Against |
|---|---|---|
| (a) `UpstreamRequest` expands the discovery document's `dl` with the name and version of the path; the line's `cksum` read from the stored index file only when the template names `{sha256-checksum}` (chosen) | No rows per version; crates.io's template needs no index read; the address follows the upstream's `dl` when it changes | A template with the checksum reads the stored index file once per fetch |
| (b) The URL map's rows, written for each line when an index file is filled | The platform's way for a document that names its files | A row per version of every crate read, for an address one template derives |

**Choice:** (a). **Applied in the spec:** R-CARGO-015.

### Q-CARGO-46 · An index file's `404` is a deletion where the remote stored that spelling's file, or the name has one spelling

Status: **Decided by the development agent** on 2026-12-17 (option (c) by the owner's order of 2026-12-17 to close the gap of
option (a)) — selected from the options below; it stands until the owner objects.

Context: the engine asks a format which versions an absent document means are gone upstream (`DeletedVersions`, R-REPO-079). A crate's
index file is named by its spelling in lower case, while Quader keys a crate by its canonical name, which folds `-` and `_` (R-CARGO-004);
Cargo asks the other spellings of a name it does not find [V-doc]. The engine knows at the `404` whether it held the document, which the
upstream answered for before ([fetch.go](../../../internal/proxy/fetch.go) `haveStored` [V]).

| Option | For | Against |
|---|---|---|
| (a) A `404` marks the crate's held versions only when its name has neither `-` nor `_` | A probe of another spelling never marks a crate gone that the upstream serves under its own | A crate with `-` or `_` deleted upstream keeps no mark |
| (b) Every `404` marks the canonical name's versions | Every deletion marked | Cargo's probe of `acme-core` marks `acme_core` gone while the upstream serves it |
| (c) (a), and a `404` of an index file the remote had stored marks the crate in any spelling (`StoredDeletion`, Q-REPO-661) (chosen) | The spelling the upstream answered for is the one whose `404` counts; a probe of another spelling finds no stored file | A small optional interface in the contract and an argument of the engine's deletion hook; a crate whose stored file the cache cleanup removed is marked by none of its `404`s |

**Choice:** (c). **Applied in the spec:** R-CARGO-016; [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-079.

### Q-CARGO-47 · A fill writes the version row from its line, and an upstream's change of a held line is recorded without an event

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The `.crate`'s fill writes the version row from the line it was checked against (name, version, `rust_version`, `links`, the line); a later fill of the index file writes a changed line and its `yanked` onto the held rows and raises the revision (chosen) | A remote's versions are a local's to the screens, the cleanup and the held lines; a yank upstream reaches the row with the file | The change is no yank event of Quader's: no audit entry names it |
| (b) Rows only from the `.crate`'s manifest | The file's own facts | The manifest has no `cksum` and no `yanked`; Cargo resolves by the line |

**Choice:** (a). **Applied in the spec:** R-CARGO-015, R-CARGO-016.

### Q-CARGO-48 · A remote's catalogue looks a crate up by its name and names the guide `cargo`

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: the catalogue's search needs a `searchHint` of the closed list `discover.SearchHints` ([catalogue.go](../../../internal/mirror/discover/catalogue.go)
[V]), which the screen words; a search `none` needs a guide of `discover.NameGuides`, and kit check 22 holds both. The search through the
upstream's `api` is R-CARGO-018's.

| Option | For | Against |
|---|---|---|
| (a) The lookup by exact name now, search `none` with a new guide `cargo`; the search with the mirror (chosen) | A remote can be curated from its first package; the guide says where crates.io shows a crate's name | A value added to the frozen contract (Q-ARCH-1337) and the screen's words for it |
| (b) The search now, with a new hint | The whole catalogue at once | A hint and its words that the mirror decides |

**Choice:** (a). **Applied in the spec:** R-CARGO-018; [remote-curation.md](../remote-curation.md) R-CUR-029.

### Q-CARGO-49 · An unreadable line of an upstream's index file is left out, alone

Status: **Decided by the development agent** on 2026-12-17 (option (b) by the owner's order of 2026-12-17 to close the gap of
option (a)) — selected from the options below; it stands until the owner objects.

Context: Cargo skips a line it cannot parse and reads the others (`Summaries::parse` of `src/sources/registry/index/mod.rs`, "Attempt
forwards-compatibility on the index by ignoring everything that we ourselves don't understand" [V-doc]). Quader needs a line's name and
version for the delivery rules and the reader's right to each version, and its `cksum` to check the `.crate` (R-CARGO-017).

| Option | For | Against |
|---|---|---|
| (a) One line Quader cannot read (no JSON, another crate's name, no SemVer `vers`, no `cksum` of 64 hexadecimal digits) refuses the file with `502` | What is stored is read the same by every reader | One bad line makes the whole crate unreadable through the remote until the upstream mends it |
| (b) The line is left out of the served file and of the lines a fill records; the others are served; a file of no line read stays `502` (chosen) | The crate's other versions stay served; Cargo resolves as against the upstream, which it would read the same way | The left-out version is missing without a word to the client; a held version whose line went bad counts as no longer listed (R-REPO-079) and is served from its held line |
| (c) The line passed through verbatim | Cargo sees what the upstream wrote | A line whose version Quader cannot read escapes the delivery rules and the read check; its `.crate` has no `cksum` to be held to |

**Choice:** (b). A line that names a member twice is one Quader cannot read (Q-CARGO-740). A file of more than 100,000 lines is refused whole, readable or not
([Q-ARCH-1588](../architecture.md#q-arch-1588--a-remote-reads-100000-lines-of-a-gems-or-a-crates-index-file-and-50000-versions-of-a-pub-listing)).
**Applied in the spec:** R-CARGO-016.

### Q-CARGO-50 · The hint names a web page, a git index and an unreadable answer; a `401` is the stage Credential's

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: R-CARGO-018 planned a hint for a `401` of a registry with `auth-required`. The connection test's stage Credential answers a
`401` or `403` as `login_required` or `credential_refused` before the stage Format runs ([conntest.go](../../../internal/outbound/conntest.go)
[V]), so a format's hint for it is never shown.

| Option | For | Against |
|---|---|---|
| (a) Three hints: a web page, a git index's address, a success that is no `config.json` (chosen) | Each names what the administrator entered and what to enter instead; the `401` keeps the platform's words | A third code and its words in two languages |
| (b) The planned three, with the `401` | As planned | A hint no test ever shows |

**Choice:** (a). **Applied in the spec:** R-CARGO-018; [remote-curation.md](../remote-curation.md)'s reason codes (Q-CUR-166).

### Q-CARGO-51 · The catalogue searches through the upstream's `api` within its first 100 hits

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: the Book's web API has `q` and `per_page` (at most 100) [V-doc]; crates.io also takes `page`, and answers a deep page `400`
"Page N is unavailable for performance reasons" (page 6 of 50 answered, pages 199 to 201 of 50 and page 101 of 100 refused [V-live]).
The catalogue's search is a person's (R-CUR-007), and a hit is named as kit check 22 demands, by the normalized name.

| Option | For | Against |
|---|---|---|
| (a) `per_page` alone, the first 100 hits, `Truncated` past them; a hit by its canonical name with `max_version`, the description and the downloads; the hint `cargoSearch` (chosen) | Every registry of the Book answers it; one request a page | A hit past the hundredth is reached by a narrower word or the lookup |
| (b) crates.io's `page` | Deeper pages on crates.io | Not the Book's; a deep page is refused there anyway |

**Choice:** (a). **Applied in the spec:** R-CARGO-018; [remote-curation.md](../remote-curation.md) Q-CUR-166's table.

### Q-CARGO-52 · The shadowing check also reads the spelling of a name with every `_` written `-`

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: the shadowing check reads a remote's package document at `PackageDocumentPath(canonical)`, the canonical spelling with `_`.
crates.io serves an index file only under the spelling the crate was published with: `se/rd/serde_json` answers `200` and
`se/rd/serde-json` `404` [V-live]. A crate published as `acme-core` is not found at `ac/me/acme_core`, and the first publish of
`acme_core` to a local would pass: dependency confusion.

| Option | For | Against |
|---|---|---|
| (a) The format names the further spelling with every `_` written `-` (`DocumentSpeller`, Q-REPO-660); the check reads and probes both (chosen) | crates.io's two common spellings both held; one request more for a name with `_`, none for one without | A name of mixed spellings (`a-b_c`) is checked in two of its spellings |
| (b) Every spelling of the name | Complete | `2^n` requests for `n` separators, a crate of eight a 256-request check |
| (c) The upstream's search | One request | Not every registry has an `api`; the search is fuzzy and windowed |

**Choice:** (a), with the mixed spellings of [Q-CARGO-28420](#q-cargo-28420--a-crate-of-mixed-spellings-is-asked-of-the-upstreams-api).
**Applied in the spec:** R-CARGO-018; [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-048.

### Q-CARGO-53 · A mirror pass names crates by the include's literal names and plans every listed version

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Method `names` only: the literal names of the include patterns, canonical, admitted by the scope; a plan of every version the index file lists, yanked ones included, newest first (chosen) | A `Cargo.lock` that pinned a version yanked since still resolves; no listing of the upstream needed | A pattern without a literal name mirrors nothing |
| (b) A listing of every crate | Patterns of any shape | A sparse index has no list of its crates; crates.io's search is windowed (Q-CARGO-51) |
| (c) Skip yanked versions | Less to store | A locked build of a yanked version fails offline |

**Choice:** (a). **Applied in the spec:** R-CARGO-018.

### Q-CARGO-54 · The crate's spelling is the first member's, decided over the merges of its spellings

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: an index file's path is the name in lower case, so `acme-core` and `acme_core` are two files of one canonical name. Cargo asks
the spelling `Cargo.toml` names and, after a `404`, at most two more spellings (`-` for `_`, `_` for `-`) [V-doc]. A remote serves a crate
under the spelling it was published with (Q-CARGO-52).

| Option | For | Against |
|---|---|---|
| (a) The file asked is merged; when it lists a line, the files of the name's other spellings are merged too, and the spelling whose first line comes from the first member in (tier, position) is served, the other `404`; within one file the first member's spelling of its case (chosen) | One spelling per crate through the virtual, the first member's, as one version is; Cargo's own fallback finds it; a name without `-` and `_` costs nothing more | One or two more merges for a name with `-` or `_` whose file lists a line (H-4132) |
| (b) Each spelling's file merged on its own | One merge per request | A local's `acme-core` and the remote's `acme_core` both resolve: a public crate of the other spelling is one `Cargo.toml` away from the organization's (dependency confusion across spellings) |
| (c) One file per canonical name, every spelling's lines in it | One merge | A line whose name is not the spelling asked; the `.crate`'s name in `dl` follows the line's name, and which spelling a lock records is no longer the one written |

**Choice:** (a). **Applied in the spec:** R-CARGO-019.

### Q-CARGO-55 · A remote member's stored versions are its version rows, ranked as cached

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: the engine finds a `.crate` local first, then in the remote members that store it, then by a fetch (R-REPO-019). The merge must
pick each version's line from the member the `.crate` will come from, or the `cksum` the client read is not the file it gets.

| Option | For | Against |
|---|---|---|
| (a) The remote member's version rows of the crate, read with its held lines in one query; a stored version ranks in the cached tier (chosen) | The line and the `.crate` come from one member; the rows carry the canonical version and the held line | One read of the rows per remote member and merge, which the merged-metadata cache keeps |
| (b) The engine's listing of the member's cached items by a path prefix | No read of the format's own | A `.crate`'s path is per name and version, the version read back from the path; the held lines would still need the rows |

**Choice:** (a). **Applied in the spec:** R-CARGO-019.

### Q-CARGO-56 · A write through a virtual repository is served by the virtual's route, which names the deploy target

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The publish, the yank and the unyank serve the class `virtual`; the handler asks for the deploy target and acts on it, knowing the virtual's URL (chosen) | A dependency that names the virtual's index loses its `registry`, as one of the same registry does (R-CARGO-010): the crate reads the same through the virtual and its target | Three routes name the class `virtual` |
| (b) The dispatcher's redirect of a write to the target | Nothing in the format | The handler sees the target alone: such a dependency keeps the virtual's URL as `registry`, so the line differs from a publish to the target's, and a client of the target's URL is sent to the virtual for that dependency |

**Choice:** (a). **Applied in the spec:** R-CARGO-002, R-CARGO-020.

### Q-CARGO-57 · The virtual's search asks each member in order; a failing upstream answers from the member's rows

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Each member the caller may read, local members first and each tier by position, as its own search answers; a name once, by the first member, unless a claim, a pin rule or a pattern keeps it from that member; `total` the sum (since Q-CARGO-2760 what the answer could list); a remote member whose upstream fails answers from its rows (chosen) | `cargo search` through the virtual finds what it finds through each member; a claim keeps the remote's name away as in the index file; one upstream down costs its live answer, not the search | `total` counts a name once per member, until Q-CARGO-2760 |
| (b) A failing member fails the search | Says that something is missing | One remote's outage ends every search through the virtual |
| (c) A ranking across the members by exact name and downloads | One order | Cargo shows the order it gets; the members' answers carry no common measure |

**Choice:** (a). **Applied in the spec:** R-CARGO-014.

### Q-CARGO-58 · The cleanup reads one release line, a major of 0 included

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: the spec named the line `0.<minor>` for a major of 0, Cargo's unit of compatible versions. The two conditions compare a version
only with the versions of its own line (`formats.VersionLiner`): in a line `0.2` every version has major 0 and minor 2.

| Option | For | Against |
|---|---|---|
| (a) One line, major, minor and patch as written, as npm's (chosen) | "older patch of an older minor" keeps the newest `0.1.x` once `0.2` is out, Cargo's compatible versions; "not in the current major" selects every `0.x` once `1.0.0` is out | Under a newest `0.x` "not in the current major" selects nothing |
| (b) The line `0.<minor>` for a major of 0, `""` for the rest | The compatibility unit as Cargo resolves it | Inside `0.2` the major is the current one and the minor too: neither condition ever selects a `0.x` version, and `0.x` is never compared with `1.x` |

**Choice:** (a). **Applied in the spec:** R-CARGO-024; R-STOR-038's row.

### Q-CARGO-59 · An exposure range is read by its comparators' bounds; the rule decides pre-releases

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: Cargo's resolution passes over a pre-release unless a comparator names one of the same `major.minor.patch` (R-CARGO-005). An
exposure rule has its own `prereleases` (R-EP-012).

| Option | For | Against |
|---|---|---|
| (a) The range admits a version within every comparator's bounds, a pre-release included; the rule's `prereleases` decides whether a pre-release shows (chosen) | One switch for pre-releases on every format, as npm's range (formats/npm.md); `>=1.2, <2` with `prereleases: true` shows `1.5.0-rc.1` | A rule writer who reads the range as Cargo would expects no pre-release without `prereleases` set |
| (b) Cargo's own matching | The range means what it means in `Cargo.toml` | `prereleases: true` would show no pre-release under a range that names none |

**Choice:** (a). **Applied in the spec:** R-CARGO-025.

### Q-CARGO-60 · The versions dimension matches the version as published

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: the decision point judges a `.crate` by the version its path names, as published; a `-sys` crate often carries build metadata
(`0.1.0+zstd.1.5.6`).

| Option | For | Against |
|---|---|---|
| (a) The index file's view asks about the version as published, as the decision point of the `.crate` does (chosen) | The line a client reads and the `.crate` it fetches are decided alike, so a listed version always downloads and a hidden one never | A literal `0.1.0` does not name `0.1.0+zstd.1.5.6`: the literal carries the build metadata (Q-CARGO-13020) |
| (b) The view asks about the version without build metadata | Literals work for every version | The `.crate`'s decision reads the path's version: a literal `0.1.0` would list the line and refuse its `.crate` |

**Choice:** (a). **Applied in the spec:** R-CARGO-025.

### Q-CARGO-61 · A remote's crate is described by its line

Status: **Superseded** by [Q-CARGO-20420](#q-cargo-20420--a-remotes-crate-is-described-by-its-own-cargotoml-and-readme-read-once-at-the-fill) on 2026-12-27. Decided by the
development agent on 2026-12-17.

Context: a publish sends the description, the license, the keywords and the README (R-CARGO-007); a remote reads an upstream's line,
which carries none of them, and the `.crate`, whose `Cargo.toml` and README hold them.

| Option | For | Against |
|---|---|---|
| (a) The line alone: dependencies, features, the checksum, the Rust version and the upstream's yank (chosen) | Nothing more of an upstream's file is read than its frame and its `Cargo.toml`'s identity (R-CARGO-007) | A remote's crate shows no description, license or README, and the search by description does not find it |
| (b) A `FillInspector` that reads the `.crate`'s `Cargo.toml` and README before it is stored | The remote's crate reads like a published one | Every fill reads the archive a second time, and the manifest reader reads fields of an upstream's file it refuses to read today |
| (c) crates.io's web API per version | The registry's own metadata | A request per version, an upstream other than the index, crates.io alone |

**Choice:** (a), until Q-CARGO-20420.

### Q-CARGO-62 · The registry's name is the repository key as Cargo takes it

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: every snippet names the registry (`[registries.<name>]`, `--registry <name>`, `publish = ["<name>"]`) and Cargo derives the
token's variable from it. Cargo takes letters, digits, `-` and `_`, the first character no digit and no `-`
(`restricted_names.rs` of Cargo [V-doc]); a repository key is lower case, digits, `.`, `_` and `-`, and may start with a digit (R-REPO-002).

| Option | For | Against |
|---|---|---|
| (a) The key, each other character written `-`, `quader-` before a leading digit; `quader` in the format's guide (chosen) | The name a person reads in the snippet is the repository's; a local and a virtual repository of one project get two names, so both can be configured | Two repositories of one key in two projects get one name |
| (b) `quader` for every repository | One name in every guide and CI file | A second repository in the same `config.toml` repeats the table; Cargo refuses it |
| (c) The project's key and the repository's key (`platform-crates`) | Unique on the installation | Long in every `--registry` and every variable; the key alone is what the person chose |

**Choice:** (a). **Applied in the spec:** R-CARGO-022.

### Q-CARGO-63 · A RUSTSEC- record names the RustSec Advisory Database and both of its licences

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.
Superseded in part by [Q-CARGO-13021](#q-cargo-13021--a-rustsec--record-names-the-licence-it-states): a record names the licence it states.

Context: OSV's `crates.io` holds RustSec's own records (`RUSTSEC-`) and GitHub's (`GHSA-`); a prefix without an entry of its own is named
`osv.dev` (R-VULN-003). RustSec's `LICENSE.txt` and `README.md` (rustsec/advisory-db, read 2026-12-17 [V-live]) dedicate its advisories to the
public
domain under CC0 1.0, except those imported from the GitHub Advisory Database, which stay under CC-BY 4.0; a record says which in
`database_specific.license` (`CC0-1.0` for RUSTSEC-2023-0001 [V-live]). Its page is `https://rustsec.org/advisories/<id>.html` [V-live].

| Option | For | Against |
|---|---|---|
| (a) By the prefix: `RustSec Advisory Database`, `CC0 1.0; advisories imported from the GitHub Advisory Database CC-BY 4.0`, the record at rustsec.org (chosen) | The source named and linked, as GHSA- and MAL- are; nothing stored that the import does not store today | The licence names both, not the record's own (since [Q-CARGO-13021](#q-cargo-13021--a-rustsec--record-names-the-licence-it-states) only where a record states none) |
| (b) The record's `database_specific.license` stored by the import and shown | The exact licence of each record | A column of the advisory rows and its migration for a value that is CC0 for nearly every record |
| (c) `osv.dev`, as before | Nothing to build | RustSec's records are attributed to their aggregator, and the link leads past their source |

**Choice:** (a). **Applied in the spec:** R-CARGO-023, [vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-003.

### Q-CARGO-64 · The install line names the registry where the organization's crates are

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: a crate added without `--registry` is a crates.io dependency in `Cargo.toml`, `Cargo.lock` and the line Quader stores, even when the
replacement of crates-io serves it (H-4060). A local repository holds the organization's crates; a remote holds crates.io's; a virtual both.

| Option | For | Against |
|---|---|---|
| (a) `cargo add <crate> --registry <name>` on a local and a virtual repository, `cargo add <crate>` on a remote; the guide gives crates.io's plain line through a virtual (chosen) | The one line of each class is the right one for what it mostly holds; no organization's crate becomes a crates.io dependency by the snippet | Through a virtual, crates.io's crates take the guide's line, not the snippet's |
| (b) Both lines on a virtual | Each case in the snippets | Two install lines in the plain path, which the person has to tell apart |
| (c) `cargo add <crate>` everywhere | One line | The organization's crates resolve only through the replacement (H-4060) |

**Choice:** (a). **Applied in the spec:** R-CARGO-022.

### Q-CARGO-65 · CI writes the job's whole config.toml and gives the token by Cargo's variable

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: a CI job has no `cargo login`; Cargo reads a registry's token from `CARGO_REGISTRIES_<NAME>_TOKEN` [V-doc]. Runners often cache
`CARGO_HOME`, and Cargo refuses a `config.toml` that defines a table twice.

| Option | For | Against |
|---|---|---|
| (a) The guide's lines write `${CARGO_HOME:-$HOME/.cargo}/config.toml` whole and set the variable from the CI's secret (chosen) | The same file on every run, cached or not; the token in no file | A job's own lines in that file are replaced: the guide says so |
| (b) Append the lines | The job's own lines kept | A cached `CARGO_HOME` gets the table twice on the second run and Cargo stops |
| (c) Everything in variables (`CARGO_REGISTRIES_<NAME>_INDEX` and the replacement) | No file | The replacement of crates-io by a variable was not verified with the tested Cargo |

**Choice:** (a). **Applied in the spec:** R-CARGO-022.

### Q-CARGO-66 · The block Crate holds what only a crate has, its checksum a detail with a copy action

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: every format's version page shows the version, its date, its license, its description and its links in facts of its own
(R-UI-221); a crate adds its spelling, `rust_version`, `links`, authors, categories, a licence file, its features and the `cksum`. A hash is
a detail and never names anything ([R-UI-283](../api-and-ui.md#r-ui-283--a-hash-is-a-detail)).

| Option | For | Against |
|---|---|---|
| (a) **Crate** in the details with the crate's own facts and the `cksum` with its copy action, wrapped anywhere; **Features** under it, each with what it enables or "Enables nothing"; `links` labelled **Native library** (chosen) | Nothing of the common facts twice; the checksum where a person who needs it looks, and copied whole | The `cksum` is the `.crate`'s SHA-256, which the file's details give too |
| (b) The `cksum` in the file's details alone | One place for the hash | The value Cargo checks against `Cargo.lock` would not stand beside the crate's facts |
| (c) `links` labelled **Links** | Cargo's word | Read as the version's web links, and German has one word for both |

**Choice:** (a). **Applied in the spec:** R-CARGO-023.

### Q-CARGO-67 · `auth-required` follows the anonymous read of the repository

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: Q-CARGO-4 read `auth-required` from the repository's visibility. An anonymous read through a virtual repository needs the virtual
and every member public (R-AUTHZ-009 rule 6), so a public virtual over a private member said no token is needed and refused Cargo, which
then sent none. An anonymous read is also narrowed by the endpoint's exposure and a Bastion's distribution.

| Option | For | Against |
|---|---|---|
| (a) `false` exactly when the decision point lets an anonymous caller read the repository, asked through `Host.ReadableAnonymously` (chosen) | The coarse check's own decision, the one the setup's login already asks; rule 6, the exposure and the distribution in one place | A host question more in the format contract (ADR-709) |
| (b) The format compares the visibility of the virtual and its members | No change of the contract | Rule 6 written a second time in a format, without the exposure and the distribution |
| (c) Always `true` on a virtual repository | Simple | An all-public virtual needs a credential provider on every machine for nothing |

**Choice:** (a). **Applied in the spec:** R-CARGO-003, R-CARGO-019.

### Q-CARGO-68 · The e2e cases give Cargo the token both ways the setup does

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: the registry is named after the repository key (Q-CARGO-62), the configure snippet logs in with `cargo login` on standard input
(Q-CARGO-21), and the guide's
CI lines give the token by Cargo's variable (Q-CARGO-65). Each is a path a user takes, and only Cargo shows that it works.

| Option | For | Against |
|---|---|---|
| (a) Case 1 runs the snippets as `client-setup` renders them, `cargo login` included; case 2 gives the revoked token by `CARGO_REGISTRIES_CARGO_ALL_TOKEN` (chosen) | Both ways a token reaches Cargo run with the real client, in the two cases that were there; a snippet that stops working fails the set | Case 2's refusal is shown for the variable only |
| (b) The variable in both cases, as Q-CARGO-28 wrote | One way | The login snippet, the plain path, never runs with Cargo |
| (c) The login snippet in both cases | The plain path twice | CI's variable never runs with Cargo |

**Choice:** (a). **Applied in the spec:** R-CARGO-027.

### Q-CARGO-740 · A line of an index file is read by its members' exact names, each once

Status: **Decided by the development agent** on 2026-12-25 — selected from the options below; it stands until
the owner objects. Built: `ParseLine` of [line.go](../../../internal/formats/cargo/index/line.go).

Context: a remote decides a line by what Quader reads of it and serves the line as it came. The delivery rules judge the version Cargo reads
only where both read the members alike: a name in its exact case, and each once.

Cargo's `IndexPackage` (`crates/cargo-util-schemas/src/index.rs`, read on 2026-12-25, not run) is a derived `serde` structure without
aliases and without a rule on unknown members: it takes exact names, passes unknown ones and has no place for a second value of a known one.

| Option | For | Against |
|---|---|---|
| (a) The members by their exact names, each once; a line that names one twice is unreadable (chosen) | Quader decides on what Cargo reads; the line is served as it came, with members a newer Cargo adds | None for a real registry |
| (b) Serve the line as Quader writes it | What was decided and what is served cannot differ | Members Quader does not know vanish, so new features of the index break through a remote |

**Choice:** (a). Any member named twice counts, a known one or not. What stands inside `deps` and `features` is read as before: no
delivery rule reads it.
**Applied in the spec:** R-CARGO-016, Q-CARGO-49.

### Q-CARGO-1650 · A search with a word a rule or a claim protects is not sent

Status: **Decided by the development agent on 2026-12-25** — selected from the options below; it stands until
the owner objects.

Context: a Cargo search goes to the upstream, on a remote and through a virtual repository, and may name a crate a claim or a block protects
(R-CUR-002).

| Option | For | Against |
|---|---|---|
| (a) The guard for a text moves into the one place every query passes | No format can forget it | A change of the format contract over 15 callers, and a member's request that carries its virtual repository |
| **(b) The format asks `Resolver.KeepsAway` for each word before it queries (chosen)** | The contract as it stands; a virtual repository's claims and pin rules count | One call per format, which kit check 23 holds it to |
| (c) A setting like NuGet's `forwardSearch` | No search leaves at all | Open by default, one more setting |

**Choice:** (b), the format asks the guard for each word. The words are the runs of ASCII letters, digits, `-` and `_` of `q`, each also without `-` and `_` at its ends. A query
of more than 16 words is not sent. A kept word sends nothing, and the stored crates answer, as for a caller who may not fill the remote.

**Applied in the spec:** R-CARGO-014, H-4064; [remote-curation.md](../remote-curation.md) Q-CUR-1350. Code: `keptAway` of
[search.go](../../../internal/formats/cargo/search.go), asked by [search_virtual.go](../../../internal/formats/cargo/search_virtual.go).
Tested by `TestR_CARGO_014_ASearchForAProtectedCrateStaysHere`.

### Q-CARGO-2760 · `total` counts what the answer could list

Status: **Decided by the development agent on 2026-12-25** — selected from the options below; it stands until
the owner objects.

Context: a virtual repository leaves names out of its members' answers: a crate a claim keeps from its member, one that three members hold, one
a rule refuses. A `total` added up before that would count what is not listed.

| Option | For | Against |
|---|---|---|
| **(a) Rows are read whole and counted by name; an upstream's total loses what its page shows and the answer leaves out (chosen)** | Exact for everything Quader holds; the rule of NuGet's virtual search (R-NUGET-018) for an upstream | An upstream's crates beyond its page are counted unseen (H-4133) |
| (b) `total` is the length of the page | Counts nothing unseen | `cargo search` no longer says that more crates match |
| (c) Every page of every upstream is read | Exact | Many requests to the upstream for one search |
| (d) The largest page, 100 crates, is asked whatever the client asks (weighed on 2026-12-27) | One request; exact up to 100 matches | Up to ten times the upstream's answer for every search, for a number a client only prints; past 100 it is as in (a) |

**Choice:** (a), what the answer could list.

| A crate that matches | In `total` |
|---|---|
| in a member's rows, readable and not kept from the member | once, whatever the page holds of it |
| in a member's rows, kept from the member, or named by an earlier member | no |
| on an upstream's page, refused by the rules, claimed or a duplicate | no |
| past an upstream's page | as the upstream states |

**Applied in the spec:** R-CARGO-014, H-4133. Code: `virtualSearch` of [search_virtual.go](../../../internal/formats/cargo/search_virtual.go),
`countLess` of [search.go](../../../internal/formats/cargo/search.go). Tested by `TestR_CARGO_014_TheTotalCountsWhatTheSearchCouldList` (unit)
and integration `cargovirtual`.

### Q-CARGO-5750 · The dependencies and features of a publish are those of its `Cargo.toml`

Status: **Decided by the development agent on 2026-12-25** — selected from the options below; it stands until the owner
objects.

Context: Cargo resolves by the index line and builds by the manifest in the `.crate`. The client sends the JSON beside the `.crate`; the
advisory match and the dependents read the line.

| Option | For | Against |
|---|---|---|
| **(a) Both read and compared; a difference is refused; the features of the line are `Cargo.toml`'s (chosen)** | The line, the build and the advisory match name the same crates; the refusal says what differs; Cargo's own words stay in the line's requirements | A publisher that writes the JSON by hand has to write it like the manifest |
| (b) The line written from `Cargo.toml` alone, the JSON's dependencies ignored | One source | A client that sends something else gets a `200` and another line than it sent |
| (c) A warning in the publish's answer | Nobody is refused | The line still misleads every resolution |

**Choice:** (a). `Cargo.toml` is the one `cargo package` normalized; Cargo 1.100.1 writes some values in other words than the JSON, so
these count as the same [V-run]:

| Part | Compared as |
|---|---|
| the requirement | its comparators: `1` and `^1`, `1.2.x` and `1.2.*` |
| the target | in Cargo's own spelling: `cfg( unix )` and `cfg(unix)` |
| the features, of a dependency and of a feature | a set, without order or repetition |
| a feature's value naming a dependency `Cargo.toml` does not have | left out of the comparison and of the line, which names only dependencies it has |

Whether a version before 1.100 leaves such a value in one of the two, for a development dependency it drops, is not verified; the publish
takes it either way.

**Applied in the spec:** R-CARGO-007, R-CARGO-010. Code: `agree` of [manifest.go](../../../internal/formats/cargo/manifest.go). Tested by
`TestR_CARGO_010_APublishOfCargoIsTaken` and `TestR_CARGO_010_ThePublishNamesTheManifestsDependencies`.

### Q-CARGO-5751 · "This registry" is the repository on every endpoint; an address Quader does not know is taken as Cargo sends it

Status: **Decided by the development agent on 2026-12-25** — selected from the options below; it stands until the owner
objects.

Context: Cargo names no `registry` in the JSON for a dependency of the registry it publishes to, and that registry's address in
`Cargo.toml`: the address of its own configuration, which may be another endpoint's, or a proxy's that Quader never sees [V-run].

| Option | For | Against |
|---|---|---|
| **(a) The repository's URL on every endpoint is its own; an address of `Cargo.toml` no endpoint has is taken where the JSON names no registry (chosen)** | A publish through any address that reaches Quader is taken; a dependency of another repository or of crates.io never passes as this one's | The address itself is not checked; the line names this registry, which is the one a client asks |
| (b) Only the addresses of the endpoints | Nothing is taken on trust | Every publish through an address the configuration does not name is refused, though Cargo wrote it |
| (c) The registry not compared | Simple | A dependency of crates.io could be listed as this registry's |

**Choice:** (a).

| `Cargo.toml` | The JSON | |
|---|---|---|
| this repository, on any endpoint | none, or this repository on any endpoint | one registry; the line names none |
| the virtual repository the publish came through | none, or the same | one registry; the line names none |
| an address no endpoint has | none | taken; the line names none |
| no registry, or crates.io's index | crates.io's index | taken; the line names crates.io |
| another repository or registry | the same address | taken; the line names it |
| anything else | | `400 cargo_manifest_mismatch` |

**Applied in the spec:** R-CARGO-010; [endpoints.md](../endpoints.md) Q-EP-3280. Code: `registries` of
[manifest.go](../../../internal/formats/cargo/manifest.go). Tested by `TestR_CARGO_010_*` and integration `cargolocal`.

### Q-CARGO-5752 · A target and a feature are read in Cargo's grammar and what newer versions of it may add

Status: **Decided by the development agent on 2026-12-25** — selected from the options below; it stands until the owner
objects.

Context: the line's target and features came from the JSON as sent, and a line Cargo cannot read serves nobody (Q-CARGO-33 left it open).

| Option | For | Against |
|---|---|---|
| **(a) The forms checked in `Cargo.toml`, a target's names and functions open (chosen)** | A broken line is refused at the publish, where someone reads the answer; a platform a new compiler knows is taken | A name no compiler has is taken too: it matches no platform |
| (b) Cargo's grammar of today exactly | The strictest | A publish of a newer Cargo would be refused until Quader learns the form |
| (c) As sent | Nothing to keep | A version is published that its users cannot resolve |

**Choice:** (a). A target is a triple's name or `cfg(...)` of `all`, `any`, `not`, names, `name = "value"` and calls, nested at most 32
deep; a feature's name begins with a letter, a digit or `_` and goes on with letters, digits and marks of any
script, `_`, `-`, `+` and `.`; a value is a feature, `dep:<key>`, `<key>/<feature>` or `<key>?/<feature>`.

**Applied in the spec:** R-CARGO-007. Code: [grammar.go](../../../internal/formats/cargo/crate/grammar.go). Tested by
`TestR_CARGO_007_APlatformIsWrittenAsCargoWritesIt` and `TestR_CARGO_007_TheDependenciesAreReadAsCargoReadsThem`.

### Q-CARGO-8430 · A crate's build script is the manifest's key, else the file at its root

Status: **Decided by the development agent** on 2026-12-29 — selected from the options below; it stands
until the owner objects. **Built:** `codeOf` of
[code.go](../../../internal/formats/cargo/crate/code.go), `runsOf` of [view.go](../../../internal/formats/cargo/view.go).

Context: a build script runs at every build of a project that depends on the crate, and neither the index line nor the publish's JSON
names it. The key `package.build` names it or says `false`; a `.crate` may lack the key, and `build.rs` at the package's root is the
build script then.

| Option | For | Against |
|---|---|---|
| **(a) The key where it is stated, else the file at the root (chosen)** | Right for both forms; the walk over the `.crate` meets the name anyway | Two sources |
| (b) The key alone | One line | Says "none" for a crate that has one and lacks the key |

**Choice:** (a). The page names the file and shows nothing of its content. **Applied in the spec:** R-CARGO-007, R-CARGO-015, R-CARGO-023.

### Q-CARGO-13020 · A rule names a version with its build metadata

Status: **Decided by the development agent on 2026-12-27** — selected from the options below; it stands until the owner
objects.

Context: the rules match a version as published (Q-CARGO-60), while the format's canonical form leaves the build metadata out. A check of a rule
against that form would refuse `0.1.0+zstd.1.5.6` and advise `0.1.0`, which matches nothing of it.

| Option | For | Against |
|---|---|---|
| **(a) The format says in which form the rules are asked, and a literal is held to that form (chosen)** | A literal names the version a person reads on its page; only Cargo's two forms differ, so no other format changes | One field more in the format contract ([ADR-932](../../decisions.md#adr-932--a-format-says-in-which-form-its-exposure-rules-name-a-version)) |
| (b) The canonical form keeps the build metadata | No new field | A delivery rule for `0.1.0` would no longer meet `0.1.0+zstd.1.5.6`, though a crate holds one of the two only (R-CARGO-005) |
| (c) A literal matches with and without build metadata | `0.1.0` names both | A rule that lists one published version decides another spelling too; a list is compared letter by letter (Q-EP-69) |

**Choice:** (a).

| A rule's entry | Meets |
|---|---|
| `0.1.0+zstd.1.5.6` | that version alone |
| `0.1.0` | the version published without build metadata |
| `0.1.0+*` | `0.1.0` with any build metadata |
| the range `=0.1.0` | all of them |

**Applied in the spec:** R-CARGO-025; [endpoints.md](../endpoints.md) R-EP-012, Q-EP-69. Code: `publishedVersion` of
[exposure.go](../../../internal/formats/cargo/exposure.go). Tested by `TestR_CARGO_025_ALiteralNamesAVersionWithItsBuildMetadata`.

### Q-CARGO-13021 · A RUSTSEC- record names the licence it states

Status: **Decided by the development agent on 2026-12-27** — selected from the options below; it stands until the owner
objects.

Context: RustSec publishes its own records under CC0 1.0 and those it imported from the GitHub Advisory Database under CC-BY 4.0, and a
record says which in `database_specific.license` (Q-CARGO-63). The page of an advisory named both for every record.

| Option | For | Against |
|---|---|---|
| **(a) The import keeps the statement of a `RUSTSEC-` record; the attribution names it, and both where a record states none (chosen)** | The licence of the one record a person reads; the one source with two licences pays for it | A column, and one full import of `crates.io` after the update |
| (b) The statement of every record is kept and named | One rule | Every ecosystem is imported again, and a record could name another licence than the source publishes it under |
| (c) Both licences, as before | Nothing stored | The reader has to open the record at rustsec.org |

**Choice:** (a). What is kept is an SPDX identifier of at most 64 characters; anything else counts as no statement and refuses no record.

**Applied in the spec:** R-CARGO-023, [vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-003, R-VULN-006. Code:
`RecordLicense` and `SourceOfRecord` of [source.go](../../../internal/vuln/advisory/source.go), migration 00381. Tested by
`TestR_VULN_003_ARustSecRecordNamesItsOwnLicense`, `TestR_VULN_006_TheLicenseOfARustSecRecordIsKept` and integration `vulnapi`.

### Q-CARGO-15590 · A `.crate` holds at most 50,000 entries

Status: **Decided by the development agent on 2027-01-02** — selected from the options below; it stands until
the owner objects. **Built:** `MaxEntries` of [crate.go](../../../internal/formats/cargo/crate/crate.go), handed to both walks of a `.crate`
as `untrusted.PassBounds` ([about.go](../../../internal/formats/cargo/crate/about.go) reads the README); unit
`TestR_CARGO_007_ACrateOfManyFilesIsRead`, `TestR_CARGO_007_ACrateIsReadWithinItsBounds`.

Context: a crate that carries a C or C++ library's sources passes the 10,000 entries of R-ARCH-028. Its publish was refused, and a remote
served it without its README and its `Cargo.toml`'s facts. Of 40 crates of crates.io chosen for their many files, the largest is `v8` 158.1.0
with 16,316 entries; two pass 10,000 [V-live].

| Option | For | Against |
|---|---|---|
| (a) 10,000 entries | The shared default | Real crates cannot be published |
| (b) 50,000 entries (chosen) | Three times the most seen | An entry costs memory beside its name: the figures below |

**Choice:** (b). Every other bound stays: 16 MiB of names, 2 GiB unpacked, the ratio, 1 MiB of `Cargo.toml`, the read's 30 seconds. A walk keeps
the names alone and charges them to the request's work memory
([Q-ARCH-169330](../architecture.md#q-arch-169330--what-an-archive-reader-keeps-of-the-entries-is-charged-while-it-reads)). Measured once on a
development machine, a `.crate` of 50,000 entries holds 4 MiB of heap with short names and 20 MiB with 16 MiB of them; 8 and 23 MiB are charged.

A remote's `.crate` stored before under the lower bound carries `cargo.unread`. The next release reads it once more from the store, and its
README and facts appear then ([Q-STOR-8750](../storage.md#q-stor-8750--a-marked-file-is-read-again-once-per-release-and-after-its-limits-changed)).
**Applied in the spec:** R-CARGO-007, [R-ARCH-028](../architecture.md#r-arch-028--resource-limits-for-untrusted-package-content).

### Q-CARGO-20420 · A remote's crate is described by its own `Cargo.toml` and README, read once at the fill

Status: **Decided by the development agent on 2026-12-27** — selected from the options below; it stands until the owner
objects. It supersedes Q-CARGO-61.

Context: the index line a remote's version is built from has no description, license or README. The `.crate` has them, and the remote
fetches it anyway.

| Option | For | Against |
|---|---|---|
| **(a) The fill reads the spooled `.crate`'s `Cargo.toml` and README into the version's row (chosen)** | The page, the lists and the search show a remote's crate as a published one, with no request more and no read of the store | A `.crate` is read twice from the spool; one larger than an upload's part is spooled whole and no longer staged (R-STOR-118), and a remote that stores nothing holds it back until it has read it |
| (b) The page reads the stored `.crate` when it is opened | Nothing at the fill | Each view reads the object store, and neither a list nor the search shows the description |
| (c) The registry's web API | The registry's own words | A request per version, and only crates.io's kind of registry has one |
| (d) The line alone, as before | Nothing is read | A crate of a remote says nothing about itself |

**Choice:** (a). The line stays what Cargo gets and what the dependencies are read from: `Cargo.toml` adds what the line lacks and corrects
nothing. A value of another type than Cargo's is left out alone. A `.crate` a publish would refuse is marked `cargo.unread`
([storage.md](../storage.md) Q-STOR-2210) and read again by a later release (Q-STOR-8750); its `links` and `rust-version` are not compared
with the line, since lines written before those members existed lack them. A crate stored before this is described at its next fetch.

**Applied in the spec:** R-CARGO-001, R-CARGO-007, R-CARGO-013, R-CARGO-015, R-CARGO-023; [storage.md](../storage.md) Q-STOR-741,
Q-STOR-2210, Q-STOR-8750; [api-and-ui.md](../api-and-ui.md) R-API-029.

### Q-CARGO-28420 · A crate of mixed spellings is asked of the upstream's API

Status: **Decided by the development agent** on 2026-12-28 — selected from the options below; it stands until the owner objects.

Context: the shadowing check read a crate's index file all `_` and all `-` (Q-CARGO-52), so the first publish of `a_b_c` passed beside a
remote's `a-b_c`. crates.io's API answers `/api/v1/crates/<name>` for the other spelling of `-` and `_` and for another case of the letters
with `200` and the crate under its own name (`crate.id`, `crate.name`); its index answers the other spelling `404`
[V-live 2026-12-28, two crates].

| Option | For | Against |
|---|---|---|
| (a) The API's lookup as the last path of a name with two or more `_`, the crate's name in the answer compared by its canonical form (chosen) | One request more, and only for a name that can mix the spellings; every spelling is asked at once | A registry without the lookup is checked in two spellings (H-4123) |
| (b) The lookup for every name | One rule | A request more for each name whose two index files already say everything, and a private registry's `api` asked for no gain |
| (c) Every spelling's index file | Works at every registry | `2^n` requests |
| (d) The search | Every registry of the Book has it | Fuzzy and windowed: a crate past the window reads as absent |

**Choice:** (a). The request is the remote's own, with its account, egress rules and limits; an `api` on another host needs that host among
the remote's `extraHosts`, as the search does, and without it the check stays undetermined. The probe reads at most 4 MiB of the
answer and needs its member `crate` alone; an answer without a readable `crate` in them is undetermined. `405` and
`501` say that the registry has no such route, as the search reads them (Q-CARGO-51). **Applied in the spec:** R-CARGO-018.

## What this does not cover

### H-4060 · A dependency written without `registry =` is a crates.io dependency outside Quader

Component: the setup (R-CARGO-022). Subject: a crate of the organization that names another of its crates without `registry =`. Live. Through the replacement of crates-io it resolves to the organization's crate, but Cargo publishes the dependency as
crates.io's and records it so in `Cargo.lock` [V-run]; a machine without the replacement fetches crates.io's crate of that name. What makes
it real: a name the organization uses that is free or taken on crates.io, and one machine or CI image without the replacement. The guide's
`registry =` and `publish = [...]` close it per crate.

### H-4064 · A crate name no claim covers is merged from every member; a remote's search is its upstream's

Component: the virtual merge and the search (R-CARGO-019, R-CARGO-014). Subject: an internal crate name without a claim, because it was
deleted or `autoClaim` is off, and the search through a remote. Live. A public crate of the same name adds its
versions, and a miss of an internal name reaches the remote's upstream, which learns the name; a remote's search answers the upstream's
list and its `max_version`, which can name a version a delivery rule holds back. What makes it real: a virtual over a local and a remote of
crates.io; a manual claim of the organization's names (`acme_*`) closes the first and keeps a search for such a name here (Q-CARGO-1650);
any other search still tells the upstream its text.

### H-4068 · A search reads at most 1,000 crates

Component: the search of a local (R-CARGO-014, Q-CARGO-37). Subject: a query that matches more than 1,000 crates of one repository. Live. `meta.total` counts only the crates read, and a crate past the first 1,000 by name is not found by that query. What makes
it real: a repository of more than 1,000 crates and a short query; a longer query finds the crate.

### H-4108 · Every read of an index file reads its crate's rows

Component: the index file (R-CARGO-006, Q-CARGO-35). Subject: a crate with many versions read by many clients. Live. Each
request, a `304` included, reads the crate's lines and asks the caller's read of each version's `.crate`. What makes it real: a crate of
thousands of versions in a busy repository; the measurement that would show it is not made.

### H-4123 · A crate name of mixed spellings is not found at a registry without the crate lookup

Component: the shadowing check (R-REPO-048, Q-CARGO-28420) and the remote's lookup (Q-CARGO-48). Subject: a crate such as `a-b_c` at an
upstream whose `config.json` names no `api`, or whose `api` has no lookup of a crate or answers it in the crate's own spelling only. Live; crates.io is no such upstream. The check reads the index files `a_b_c` and `a-b-c`, both `404`, and the first publish of
`a_b_c` to a local passes beside the remote's crate. The catalogue's lookup of `a_b_c` finds no such crate at any upstream; it decides
nothing. What makes it real: a private registry that holds a crate whose name mixes `-` and `_`.

### H-4132 · A name with `-` or `_` costs a virtual one or two more merges

Component: the virtual's index file (R-CARGO-019, Q-CARGO-54). Subject: an index file of a crate whose name has `-` or `_`, read through a
virtual repository. Live. When the file asked lists a line, the files of the other spellings are merged too; a remote member
is asked for each of them, and its `404` is remembered for the remote's negative period (Q-CARGO-16). A name of mixed spellings (`a-b_c`)
is compared with its all-`_` and its all-`-` spelling only. What makes it real: a cold cache and
a build that resolves many such crates; the merged-metadata cache answers the next reads.

### H-4133 · A virtual's search counts the crates past an upstream's page as the upstream does

Component: the virtual's search (R-CARGO-014, Q-CARGO-2760). Subject: a query that matches more crates of a remote member's upstream than
the page the client asked for (10 by default, at most 100). Live. An accepted limit: the upstream states how many crates match
and names those of the page alone, so telling which of the others a claim or a rule keeps away, or another member holds too, would take
every page. They stay in `total`, which can be too high by them; `cargo search` prints it as the number of further crates [I]. What makes it
real: a broad query. The number is the upstream's own and tells nothing of a crate Quader holds.
