# Go modules

Status: specified on 2026-12-13 for block B's F6 and built whole: GO-1 to GO-11 (the leaves, the class local, its delete, the remote,
the checksum database, the preset and catalogue, the view data and advisories, the virtual, the screens and the setup, the e2e set `go`,
the virtual's screens) and the copy and move of M8-8. Every
requirement names the package of [go-plan.md](../../projektplan/plans/go-plan.md) that builds it (`GO-<n>`); F6 needs no package of
the platform, and the plan's table says why. Facts marked [V] were read in the code at `a9524f166` (2026-12-13).

This page specifies how Quader serves Go modules: the format `go` with the classes `local`, `remote` and `virtual`; the module proxy
protocol the `go` command speaks to a `GOPROXY` (`@v/list`, `.info`, `.mod`, `.zip`, `@latest`); the upload of a module zip into a local
repository; how a remote reads proxy.golang.org and checks what it stores against the checksum database `sum.golang.org`; how Quader
relays that database to clients that reach no internet; how a virtual repository merges its members' versions; the screens, the setup
and the tests. Mechanisms shared by all formats are owned by other pages and only refined here:

| Topic | Owner |
|---|---|
| Repository model, classes, keys, patterns, the virtual resolution, claims and pins, the deploy target | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-003, R-REPO-019 to R-REPO-023) |
| Remote request path, flights, periods, the negative cache, integrity against announced digests, presets, probes, the shadowing check, mirrors | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-024 to R-REPO-029, R-REPO-041, R-REPO-048, R-REPO-050 to R-REPO-052, R-REPO-062, R-REPO-065) |
| Ingestion, items, raw deploy, the trash can, quotas | [storage.md](../storage.md) (R-STOR-003, R-STOR-007, R-STOR-015, R-STOR-022) |
| Basic credentials with any user name, the 401 challenge | [identity-and-authentication.md](../identity-and-authentication.md) (R-AUTH-001, R-AUTH-002) |
| Actions, name and path patterns, the cache fill, virtual repositories, hidden existence | [authorization.md](../authorization.md) (R-AUTHZ-005, R-AUTHZ-006, R-AUTHZ-008, R-AUTHZ-009, R-AUTHZ-016) |
| The fetch of a version, the dependencies of a version, client setup, guides | [api-and-ui.md](../api-and-ui.md) (R-API-030, R-API-079, R-API-086, R-UI-049) |
| Format contract, kit, untrusted input, the route table | [architecture.md](../architecture.md) (R-ARCH-005, R-ARCH-008, R-ARCH-010, R-ARCH-028) |
| Endpoint exposure | [endpoints.md](../endpoints.md) (R-EP-012, R-EP-018) |
| Advisories, the runtimes' end of life | [vulnerability-scanning.md](../vulnerability-scanning.md) (R-VULN-009, R-VULN-038, R-VULN-056) |
| The malware gate, signatures and receipt attestations, the Bastion | [malware-scanning.md](../malware-scanning.md) (R-MAL-013, R-MAL-016), [signatures.md](../signatures.md) (R-SIG-002, R-SIG-044), [bastion.md](../bastion.md) |

Covers: [features/formats/go.md](../../features/formats/go.md) (`PKG-GO-*`); `PKG-GO-009` to `PKG-GO-013` and `PKG-GO-015` are deferred
(the Deferred table).

External references, normative wherever this page does not say otherwise: the [Go Modules Reference](https://go.dev/ref/mod) (the GOPROXY
protocol, module zips, `go.sum`, the checksum database, private modules, `GOAUTH`), the design of the
[checksum database](https://go.dev/design/25530-sumdb), and the library [golang.org/x/mod](https://pkg.go.dev/golang.org/x/mod), whose
rules the go command applies.

## Conventions on this page

| Placeholder | Meaning |
|---|---|
| `<repo>` | The proxy URL, `https://quader.example.com/api/go/<p>/<r>` *(example)*: the value of `GOPROXY` |
| `<p>/<r>` | The project key and the repository key; `go-local`, `go-remote`, `go-all` are example keys of the three classes |
| `<module>` | A module path as written: `golang.org/x/text`, `git.example.com/acme/lib/v2` |
| `<emodule>` | Its case-encoded form in a URL and a storage path: `github.com/Azure/azure-sdk` is `github.com/!azure/azure-sdk` |
| `<version>` | A canonical version: `v1.4.0`, `v2.0.0-rc.1`, `v0.0.0-20261213101500-0123456789ab`, `v3.1.0+incompatible` |

Tags: [V] read in this repository's code at `a9524f166`; [V-doc] read on 2026-12-13 in Go 1.27.5's source of the go command
(`src/cmd/go/internal/…`) or in golang.org/x/mod v0.44.0; [V-live] one request to the upstream named, on 2026-12-13; [V-e2e] seen
in runs of the set `go` with the go command 1.27.5 on 2026-12-13; [I] inferred, proven by the test the requirement names.

## Client behaviour this page relies on

| Fact | Tag | Used by |
|---|---|---|
| The go command joins the `GOPROXY` URL with `<emodule>/@v/list`, `<emodule>/@v/<version>.info`, `.mod`, `.zip` and `<emodule>/@latest`; asked for a canonical version, `.info` must name that version | [V-doc] `modfetch/proxy.go` | R-GO-002 |
| In a `GOPROXY` list an entry followed by `,` falls through only on `404` and `410`, one followed by `\|` on any error; `direct` and `off` end the list | [V-doc] `modfetch/proxy.go` | R-GO-002, Q-GO-8 |
| An error answer's body is printed as "server response" when it is `text/plain` (charset `utf-8`, `us-ascii` or none), at most 8 lines and 648 bytes | [V-doc] `web/http.go` | Q-GO-8 |
| `@v/list` lines are `<version> [<time>]`; invalid versions and pseudo-versions are left out of the versions a query picks from; with none listed the go command asks `@latest`, and after its `404` or `410` it takes the newest pseudo-version of the list | [V-doc] `modfetch/proxy.go` | R-GO-004, R-GO-008 |
| Credentials go only over `https`: a URL's userinfo as Basic, else `GOAUTH` (default `netrc`: the file `NETRC` names, else `~/.netrc`, on Windows `_netrc` first); after a `4xx` the go command runs `GOAUTH` again and retries once | [V-doc] `auth/auth.go`, `auth/netrc.go` | R-GO-017, R-GO-018 |
| A `.netrc` line is looked up by the URL's host with its port: on a port other than 443 its `machine` is `<host>:<port>`; `machine localhost` was not sent to `https://localhost:52764/…`, `machine localhost:52764` was | [V-e2e] | R-GO-017, R-GO-018 |
| The go command asks `<proxy>/sumdb/<name>/supported` of the proxies of its list: on `200` it sends every request to that checksum database through that proxy and never directly; on `404` or `410` (or at `direct`, `off`) it connects to the database itself; on another error verification fails | [V-doc] `modfetch/sumdb.go`; [V-run] go 1.27.5: `404` sent it to `sum.golang.org:443`, `501` failed the check | R-GO-014, Q-GO-44 |
| `GOSUMDB` with a second field, `<key or known name> <URL>`, makes the go command read the database at that URL alone: it asks no proxy `supported`, never connects to the database's own address, and a `404` there fails the check; `go env -w` keeps the value with its space | [V-doc] `dbDial`, `initBase` of `modfetch/sumdb.go` in 1.27.5; [V-run] go 1.27.5 against a stand-in of a repository on loopback, every other host refused, 2026-12-15 | R-GO-018, Q-GO-43 |
| A module version is checked against the database only when `go.sum` does not list it and `GONOSUMDB` does not match its path; `GONOSUMDB` and `GONOPROXY` both default to `GOPRIVATE`, and a path `GONOPROXY` matches is fetched from its version control, never from `GOPROXY` | [V-doc] `modfetch/fetch.go`, `cfg/cfg.go` | R-GO-018, Q-GO-17 |
| A version of `golang.org/toolchain`, a Go toolchain, fetched from a proxy over the network is checked against the database `GOSUMDB` names, whatever `GONOSUMDB` and `go.sum` say, and is refused where `GOSUMDB` is `off` | [V-doc] `useSumDB` of `modfetch/sumdb.go`, `modfetch/fetch.go` in 1.27.5; [V-run] go 1.27.5 against the format's local repository in memory on loopback, every other host refused, 2026-12-25: with the setup's `GOSUMDB`, the default and `off` it took no toolchain; go 1.27.5 against a proxy and a database of the test, 2027-01-01: it asked the database `GOSUMDB` named and ran the toolchain, and with `off` it refused it | R-GO-006, R-GO-009, Q-GO-3600 |
| A zip's `h1:` hash is SHA-256 over the sorted lines `<sha256 hex>  <file name>` of its files (`dirhash.Hash1`); a `.mod`'s the same over the one file `go.mod` | [V-doc] x/mod `sumdb/dirhash` | R-GO-005, R-GO-012 |
| A module zip: every name below `<module>@<version>/`, each a valid file path, no two equal under case folding, `go.mod` only at the root, at most 500 MiB compressed and 500 MiB uncompressed, `go.mod` and `LICENSE` at most 16 MiB, no link | [V-doc] x/mod `zip` | R-GO-005 |
| `golang.org/x/mod/zip` imports `os/exec` (for `CreateFromVCS`); `module`, `semver`, `modfile`, `sumdb`, `sumdb/note`, `sumdb/tlog` and `sumdb/dirhash` do not | [V-doc] x/mod v0.44.0 | Q-GO-3 |
| Go 1.27.5 knows two keys of `sum.golang.org`, ML-DSA-44 and Ed25519, and needs both signatures; x/mod v0.44.0's `note` reads both algorithms, opens a note that one known key signed and passes over a signature by a key it does not know | [V-doc] `modfetch/key.go`, x/mod `sumdb/note` | R-GO-012, Q-GO-860 |
| proxy.golang.org: `@v/list` and `@latest` `max-age=60`; a zip `max-age=10800`, served from its own host; an unknown module `404` in `text/plain`; `404` to `sumdb/sum.golang.org/supported`, `latest` and `lookup/…` | [V-live] | R-GO-011, R-GO-014 |
| sum.golang.org: `lookup/…` `max-age=10800`, `latest` `max-age=300`, every note with two signature lines | [V-live] | R-GO-014 |
| OSV's ecosystem `Go`: `Go/all.zip` of 13,356,624 bytes | [V-live] | R-GO-020 |

## The format

### R-GO-001 · The Go format and its descriptor
Priority: **P1** · Covers: PKG-GO-001

Status: **Built** (GO-2 to GO-9): the format is registered with the classes local, remote and virtual
([format.go](../../../internal/formats/go/format.go)), the remote's rows `probePath`, the TTLs, `MaxDocumentBytes`, `VersionCanon`,
`DownloadUnit` and `Probes` ([remote.go](../../../internal/formats/go/remote.go)), its data port
([formatdata/go](../../../internal/formatdata/go/store.go)), `RawDeployer`, `ScreenPublisher`, `ItemsRestorer`, `RemovalLocker` and, on the
remote adapter, `FillInspector`, `Catalogue` and `VersionProber` (GO-4); kit `TestR_GO_001_R_GO_022_Conformance`. GO-7 added `VersionLiner`,
`DependencyRanges`, `VulnerabilityAdapter`, `Exposure` and `DeprecationFinder` (R-GO-009, R-GO-020, R-GO-021). GO-5 added the settings
schema of the member `go` ([settings.schema.json](../../../internal/formats/go/settings.schema.json)) and the catalog fact
`ChecksumFormatChecked` (R-GO-012, Q-GO-32). GO-6 added
`upstreamPresets` ([presets.go](../../../internal/formats/go/presets.go)) and, on the remote adapter, `MirrorLister` and `ProbeHinter`.
GO-8 added the class virtual with `priorityMembers` and its adapter ([virtual.go](../../../internal/formats/go/virtual.go), kit check 5);
GO-9 added `clients` and the guide ([setup.go](../../../internal/formats/go/setup.go), [guide.go](../../../internal/formats/go/guide.go))
and `PackagePrefixer` (R-GO-018).

The format `go` is registered in `internal/formats/all` ([all.go](../../../internal/formats/all/all.go) [V], after `helm`). Its package is
`internal/formats/go` with the package clause `gomod`, its data port `internal/formatdata/go` likewise (Q-GO-1). Its descriptor:

| Field | Value | Why |
|---|---|---|
| `name`, display name | `go`, `Go` | the name Go's users know |
| `classes` | `["local","remote","virtual"]` | FULL.md F6 |
| `protocolBasePath` | `/api/go/{project}/{key}/` | the URL `GOPROXY` takes (R-GO-002) |
| `upstreamPresets` | `golang`, the default | R-GO-013, Q-GO-11 |
| `probePath` | `golang.org/x/mod/@v/list` | R-GO-013 |
| `defaultMetadataTtlSeconds`, `defaultNotFoundTtlSeconds` | `600`, `600` | Q-GO-10 |
| `patternSubject`, `packageNames` | `name`, `true` | patterns, claims and rules act on the module path as written |
| `priorityMembers`, `pinsAndClaims`, `ownershipDefault` | `true`, `true`, `enforce` | a local module keeps remotes away from its path (R-GO-015) |
| `wiki`, `unlistable`, `namespaces`, `checksumSidecars` | `true`, `false`, none, `false` | the README kept from the zip is wiki content (R-GO-005, [authorization.md](../authorization.md) R-AUTHZ-034), so a repository's settings offer its wiki level; clients read `@v/list`; the `h1:` hashes are the checksum database's |
| `clients` | `go`, whose publish snippet is `git archive` and `curl` | R-GO-018 |
| `PropertyPrefix` | `go.` | `go.module`, `go.version`, `go.goVersion` on every zip (R-GO-005) |
| `settingsSchema` | the member `go`: a remote's `checksumDatabase` and `privatePaths` | R-GO-012, R-GO-014 |
| `ChecksumFormatChecked` | `true` | a remote binds a fill to the checksum database's `h1:` hashes itself, so `require` is the format's (Q-GO-32) |
| `MaxDocumentBytes` | 1 MiB | an upstream's `@v/list`, `.info`, `@latest` and a relayed answer of the checksum database |
| `VersionCanon` | the canonical version of R-GO-004 | delivery rules and the catalogue |
| `VersionFetch` | `FetchLeadFile`, the `.zip` | the module graph reads many versions' `.mod` and no zip: such a read is no fetch |
| `DownloadUnit` | `DownloadUnitVersion` | a version's `.info`, `.mod` and `.zip` one caller fetches are one download |
| `Probes` | `go.zip.get`, `HEAD` | R-GO-013 |
| `PassThrough` | `true` | a version's `.zip` and `.mod` are answered from the remote engine's answer and never read back from the store, so a remote may pass them through ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-044, Q-REPO-595); kit check 32 |
| Bastion facts | error shape `text`; no route read with a body | R-GO-022 |

- The format implements, of R-ARCH-008's tables, `ItemsRestorer`, `RemovalLocker`, `RawDeployer`, `ScreenPublisher`, `VersionLiner`,
  `DependencyRanges`, `VulnerabilityAdapter`, `Exposure` and `DeprecationFinder` (the package list's filter `deprecated`, R-API-085); on
  its remote adapter `FillInspector`, `Catalogue`, `VersionProber`,
  `MirrorLister` and `ProbeHinter`. It implements no `Deprecator` and no `Yanker`: Go's own retractions and deprecations live in `go.mod`
  (Q-GO-21). It needs no `NameServer` and no `DocumentNamedArtifacts`: `<module>/@v/list` is a module's package document, and every file
  lies at the path the protocol derives.
- `internal/archtest` keeps the platform free of the format: no package outside `internal/formats/go`, `internal/formatdata/go` and the
  composition root names it ([imports.go](../../../internal/archtest/imports.go) [V]). The format adds to the platform only the setup's `LocalPrefixes` and the
  `PackagePrefixer` that cuts them ([api-and-ui.md](../api-and-ui.md) R-API-030, R-GO-018).

Acceptance criteria:

- Unit (`formats/all`): the descriptor registers; `TestR_API_079_…` holds `FetchLeadFile`; the kit runs over the format
  (`TestR_GO_001_R_GO_022_Conformance`).

### R-GO-002 · The repository URL and the module proxy protocol
Priority: **P1** · Covers: PKG-GO-002

Status: **Built** (GO-2, GO-4, GO-5, GO-8): the five read routes and the `PUT` of a local repository with their `Match`
([routes.go](../../../internal/formats/go/routes.go)) and the errors in one line ([errors.go](../../../internal/formats/go/errors.go));
integration `golocal`; the answers of a remote repository (GO-4, [handlers_remote.go](../../../internal/formats/go/handlers_remote.go),
integration `goremote`); `go.sumdb.get` of a remote (GO-5, [relay.go](../../../internal/formats/go/relay.go)); the answers of a
virtual repository (GO-8, [handlers_virtual.go](../../../internal/formats/go/handlers_virtual.go), integration `govirtual`).

The routes below `/api/go/{project}/{key}/`, mounted by the dispatcher as every format's (R-ARCH-005), each matched by the route's own
`Match` because a module path has any number of segments ([route.go](../../../internal/formats/route.go) [V]):

| Method and path | Route | Classes | Kind | Answer |
|---|---|---|---|---|
| `GET`, `HEAD` `<emodule>/@v/list` | `go.list.get` | all | `Metadata` | the module's versions (R-GO-008, R-GO-011, R-GO-015) |
| `GET`, `HEAD` `<emodule>/@latest` | `go.latest.get` | all | `Metadata` | the version a query without one takes |
| `GET`, `HEAD` `<emodule>/@v/<version>.info` | `go.info.get` | all | `Metadata` | `{"Version": …, "Time": …}` |
| `GET`, `HEAD` `<emodule>/@v/<version>.mod` | `go.mod.get` | all | `Download` | the version's `go.mod` |
| `GET`, `HEAD` `<emodule>/@v/<version>.zip` | `go.zip.get` | all | `Download` | the module zip |
| `PUT` `<emodule>/@v/<version>.zip` | `go.zip.put` | local, virtual | `Upload` | a version's publish (R-GO-006) |
| `GET`, `HEAD` `sumdb/<name>/<path>` | `go.sumdb.get` | all | `Volatile` | the checksum database through Quader (R-GO-014); a local answers `404` |

- A route has one kind for every class: `Metadata` is a package document rendered from rows on a local repository and fetched on a
  remote ([route.go](../../../internal/formats/route.go) [V]), which the list, `@latest` and `.info` are.
- `GOPROXY=<repo>` takes the URL with or without a last slash. A module path's first element has a dot ([V-doc] `module.CheckPath`), so
  `sumdb/…` never names a module.
- Any other path answers `404`; a method a route does not take answers `405` with `Allow`: a `PUT` of a `.mod` or an `.info` is `405`,
  both are derived (Q-GO-4).
- **Errors** are one line of `text/plain; charset=utf-8` (`catalog.ShapeText`, [bastion.go](../../../internal/formats/catalog/bastion.go)
  [V]), which the go command prints (Q-GO-8). A module or version the repository does not have answers `404`, never `403` or `500`, so that
  a `GOPROXY` list with `,` moves on.
- **Credentials**: Basic with any user name and a token as the password (R-AUTH-001); an anonymous request to a repository the caller may
  not read answers `401` with the challenge, after which the go command runs `GOAUTH` and retries once.

Acceptance criteria:

- Integration (`golocal`): each route answers its class; another path `404`; `PUT …/@v/v1.0.0.mod` `405` with `Allow: GET, HEAD`; an
  anonymous `@v/list` of a private repository `401` with `WWW-Authenticate: Basic` and one line of `text/plain`.

### R-GO-003 · Module paths
Priority: **P1** · Covers: PKG-GO-002

Status: **Built**: the rules are built (GO-1): `Check`, `Escape`, `Unescape`, `EscapeVersion`, `UnescapeVersion`, `SplitMajor`,
`Fold`, `Confused` and `MatchPrefix` of [modpath/modpath.go](../../../internal/formats/go/modpath/modpath.go); unit `TestR_GO_003_*`. The
path as the identity of patterns and claims, the case-encoded storage path and the `409` of a local repository are built (GO-2,
[upload.go](../../../internal/formats/go/upload.go), integration `golocal`). The screens show the path as written and the screen's upload
case-encodes it (GO-9, `caseEncode` of [go-api.ts](../../../web/src/app/api/go-api.ts), web unit `go-api.spec.ts`). A remote's two
spellings are built (GO-4): its storage path is the request's case-encoded path ([remote.go](../../../internal/formats/go/remote.go)) and
the check of case confusion, `admissible` of [upload.go](../../../internal/formats/go/upload.go), runs for a publish and a copy only; no
test asks a remote for both spellings.

- A module path is what `module.CheckPath` of golang.org/x/mod accepts: a valid import path whose first element is a host name in lower
  case with a dot, a major version suffix `/vN` (N ≥ 2) or gopkg.in's `.vN`, no element that begins with a dot; at most 512 bytes.
- **The path as written is the identity**, case and all: the package's name, what patterns, claims, delivery rules and exposure rules
  match, and what screens show. The URL and the storage path carry its case-encoded form (`!` and the lower-case letter, [V-doc]
  `module.EscapePath`), so two paths that differ by case never share a file on any file system.
- **Case confusion**: in a local repository a module path that differs from one the repository holds only by case is refused with `409`
  naming the one held (Q-GO-2), and a reservation or an owner of one spelling decides who starts the others
  ([authorization.md](../authorization.md) R-AUTHZ-018 rule 1). A remote stores both, as its upstream serves both (`github.com/Sirupsen/logrus` and
  `github.com/sirupsen/logrus` are two modules to Go).

Acceptance criteria:

- Unit (`go/modpath`): a dot missing in the first element, an upper-case host, `/v1`, `/v02`, `gopkg.in/yaml.v3`, 512 and 513 bytes; the
  escape and its inverse of `github.com/Azure/azure-sdk`; the case confusion found.

### R-GO-004 · Versions
Priority: **P1** · Covers: PKG-GO-002

Status: **Built**: the rules are built (GO-1): `Check`, `Canonical`, `CheckIncompatible`, `IsPseudo`, `IsPrerelease`, `Compare`,
`Sort` and `SortKey` of [version/version.go](../../../internal/formats/go/version/version.go); unit `TestR_GO_004_*`. The `404` of a read,
the `400` of an upload and a pseudo-version left out of a list are built (GO-2, integration `golocal`); the non-canonical query of a
remote is passed through as a query (GO-4, `UpstreamQuery` of [remote.go](../../../internal/formats/go/remote.go); integration
`TestR_GO_010_ARemoteSpeaksTheModuleProxyProtocolToItsUpstream/the_.info_of_a_query_is_passed_through_and_kept`).

- **Canonical only.** A version is a canonical semantic version with a leading `v` ([V-doc] `module.CanonicalVersion`, `semver`): `v1.2`,
  `1.2.3` and `v1.2.3+build` are not versions of a module and answer `404` on a read and `400` on an upload. At most 128 bytes.
- **The major version agrees with the path** ([V-doc] `module.Check`): `v0` and `v1` without a suffix, `v2` and up only below `/v2` and
  up, except `+incompatible`.
- **`+incompatible`** (`v3.1.0+incompatible`): only for a path without a suffix, a major version of 2 or more, and a zip without `go.mod`
  (Q-GO-7).
- **Pseudo-versions** (`v0.0.0-20261213101500-0123456789ab`, `v1.2.4-0.20261213101500-0123456789ab`) are versions: a local repository
  takes them, every class serves them, and no `@v/list` names them (Q-GO-6).
- **Order** is semantic version precedence ([V-doc] `semver.Compare`); a pseudo-version is a pre-release of the version it precedes.
- **A non-canonical query** (`master.info`, `v1.2.info`, a commit hash) has an answer only where an upstream resolves it (R-GO-011); a
  local repository answers `404`.

Acceptance criteria:

- Unit (`go/version`): canonical and non-canonical forms; `/v2` with `v1.0.0` refused; `+incompatible` with and without `go.mod`; the
  order of a list with releases, pre-releases and pseudo-versions.

### R-GO-005 · A module zip and what is read of it
Priority: **P1** · Covers: PKG-GO-002, PKG-GO-006

Status: **Built** (GO-1, GO-2): the read (GO-1): `Read`, `WriteZip`, `Rewritten` and `LeftOut` of
[modzip/modzip.go](../../../internal/formats/go/modzip/modzip.go), the zip written anew without folder entries (Q-GO-23) within the
format's declared bounds (Q-GO-24, Q-GO-350, Q-GO-781); `Parse`, `Synthesize` and `Hash` of [gomodfile/gomodfile.go](../../../internal/formats/go/gomodfile/gomodfile.go);
unit `TestR_GO_005_*`, each zip also given to x/mod's `zip.CheckZip`, `zip.CreateFromDir`, `zip.Unzip` and `dirhash.HashZip`. The `400`,
the answer that names what was left out and what is kept (GO-2): the items, the properties, the facts as the version's attributes and in
`gomod_versions` with the README ([00255_gomod.sql](../../../internal/meta/postgres/migrations/00255_gomod.sql)); unit
`TestR_GO_006_WhatTheGoCommandLeavesOutIsLeftOutOfThePublish`.

- **The zip** is read through `internal/formats/untrusted`'s zip reader with x/mod's rules of a module zip (Q-GO-3): every name below
  `<module>@<version>/` of the module and version the request names, a valid file path ([V-doc] `module.CheckFilePath`), no two equal
  under case folding, `go.mod` at the root spelt so, no link or other irregular file, at most 500 MiB compressed and uncompressed, `go.mod`
  and `LICENSE` at most 16 MiB. The hash pass is a streaming pass of R-ARCH-028 with the format's own declared bounds (Q-GO-24): at most
  200,000 entries (Q-GO-350), 32 MiB of entry names (Q-GO-781), the declared sizes of all files at most 500 MiB before a byte is inflated, a file's declared ratio at most 1,032:1,
  the most deflate packs, plus 128 KiB. A violation answers `400` naming the file and the rule.
- **The zip a remote fetches** is read by `ReadServed` with the rules the go command checks a zip it downloads with, not those it writes one
  with: nothing is left out, and its `go.mod` may name another module ([Q-GO-780](#q-go-780--a-remote-checks-a-zip-as-the-go-command-checks-one-it-downloads)).
  The points below on what is left out and on the `module` line are a publish's.
- **The files the go command leaves out** of a module zip are left out of a published one (Q-GO-4): a folder below the root that holds a
  `go.mod` of its own (another module) and the files of vendored packages, by the rule of the module's `go` line ([V-doc] x/mod `zip`,
  `checkFiles`, `isVendoredPackage`). When one is left out the zip is written anew without it and the answer names what was left out, so
  a version's files, and its `h1:`, are those `go mod download` gets from the same tree. A Go toolchain, whose zip holds vendored packages, is not published at all
  (R-GO-006).
- **`go.mod`** is read with x/mod's `modfile` (lax parse, as the go command reads a dependency's): its `module` line must be the module path
  of the request, else `400`; kept are the `go` and `toolchain` lines, the `require` lines (path, version, `// indirect`), the `retract`
  lines with their rationale, and the `// Deprecated:` comment of the `module` line.
- **The `.mod`** of a version is its zip's `go.mod` byte for byte; a zip without one gets `module <module>` and a newline, as the go command
  synthesizes it [I].
- **The `h1:` hashes** of the zip and of the `.mod` are computed by `dirhash.Hash1` over the files as read, and kept with the version.
- **The README** at the module's root (`README.md`, else `README`) is kept for the screen, cut at 64 KiB and marked.
- **Kept**: the items `<emodule>/@v/<version>.zip` and `.mod`; the properties `go.module`, `go.version`, `go.goVersion`; the version's
  facts above.

Acceptance criteria:

- Unit (`go/modzip`): zips of a few hundred bytes built in the test, each also given to x/mod's `zip.CheckZip` and `zip.CreateFromDir`
  in the test, which must agree: a valid zip, a wrong prefix, `GO.MOD`, `a.go` and `A.go`, a link entry, a `LICENSE` of 16 MiB plus one
  byte declared, 10,002 files and one entry above the bound; a nested module `tools/go.mod` and a `vendor/` package left out, with the file set and the `h1:` of
  `CreateFromDir`; `h1:` equal to `dirhash.HashZip` of the same file; the synthesized `.mod` of a zip without `go.mod`.

## The local class

### R-GO-006 · Publishing a module version
Priority: **P1** · Covers: PKG-GO-006

Status: **Built** (GO-2): [upload.go](../../../internal/formats/go/upload.go), [hooks.go](../../../internal/formats/go/hooks.go);
integration `TestR_GO_006_APublishByPUTOfAModuleZip` of `golocal`, unit `TestR_GO_006_*`. The screen's upload (GO-9):
[go-api.ts](../../../web/src/app/api/go-api.ts), [go-upload-dialog.ts](../../../web/src/app/features/repositories/content/go-upload-dialog.ts),
web unit `go-api.spec.ts`, `go-upload-dialog.spec.ts` and `repository-content.spec.ts`, render `repository-go-upload`.

The go command has no publish. A pipeline publishes a version by `PUT` of its module zip (Q-GO-4):

```shell
# example: the tag v1.4.0 of the module git.example.com/acme/lib, from its checkout
git -c core.autocrlf=input -c core.eol=lf archive --format=zip --prefix=git.example.com/acme/lib@v1.4.0/ -o lib.zip v1.4.0
curl --fail --config - -T lib.zip https://quader.example.com/api/go/acme/go-local/git.example.com/acme/lib/@v/v1.4.0.zip \
  <<< "user = \"quader:$QUADER_TOKEN\""
```

- **`PUT <repo>/<emodule>/@v/<version>.zip`**, the zip as the body. The `git` line is the one the go command runs to zip a tag
  ([V-doc] x/mod `zip.CreateFromVCS`). Another module's folder and vendored packages in the tree are left out by R-GO-005.
- **A module in a folder** of its repository, tagged `<folder>/<version>`, takes the folder as the tree. When the folder has no `LICENSE`
  of its own, the go command adds the repository's root `LICENSE` to the zip, which `git archive <tag>:<folder>` lacks; without it the
  zip's `h1:` is not the one `go mod download` computes. The recipe adds it below the prefix (`--add-file` after `--prefix`), as unit
  `TestR_GO_006_TheRecipeOfAModuleInAFolderAddsTheRepositorysLicense` checks against `zip.CreateFromVCS` [V]:

  ```shell
  # example: the module git.example.com/acme/repo/lib in the folder lib, its tag lib/v1.4.0; the folder holds no LICENSE
  git cat-file blob lib/v1.4.0:LICENSE > "$RUNNER_TEMP/LICENSE"
  git -c core.autocrlf=input -c core.eol=lf archive --format=zip --prefix=git.example.com/acme/repo/lib@v1.4.0/ \
    --add-file="$RUNNER_TEMP/LICENSE" -o lib.zip lib/v1.4.0:lib
  ```
- **Checks**, before anything is stored: the caller's `deploy` on the zip's path (R-AUTHZ-005, the claims of R-REPO-023); the path and the
  version by R-GO-003 and R-GO-004; the zip and its `go.mod` by R-GO-005; the version once (R-GO-007).
- **Not published: `golang.org/toolchain`** ([Q-GO-3600](#q-go-3600--a-go-toolchain-is-not-published-and-is-copied-only-with-its-verified-record)).
  Every publish of this module path, `/files/` and a virtual's deploy target included, answers `400 invalid_module` with the reason and
  the ways that work, before the body is read.
- **Derived, never uploaded**: the `.mod` (R-GO-005) and the `.info`, whose `Time` is the publish's (R-GO-008).
- **Answers**: `201` with the line `<module> <version> published`, and `; left out: <folders>` when R-GO-005 left files out, which names
  the first three and counts the others (`; left out: tools, vendor/a, vendor/b and 41 more`,
  [Q-GO-34070](#q-go-34070--the-answer-of-a-publish-names-three-of-the-folders-it-left-out)); `200` with
  `<module> <version> is published with the same files` for a repeat (R-GO-007); `400`, `403` and `409` with one line naming the reason.
- **`/files/`**: `PUT /files/<p>/<r>/<emodule>/@v/<version>.zip` (`RawDeployer`, R-STOR-007) runs the same; a `PUT` of any other path
  answers `400` with the path a zip belongs at. The screen's upload (`ScreenPublisher`, **Upload module** on a local repository's page)
  takes a zip alone: it reads the module and the version from the zip's first entry, `<module>@<version>/…`, and puts the zip at its
  path; a zip whose prefix it cannot read goes to `module.zip`, and the `400` that names the path it belongs at sends it there once
  more. The server reads the zip again and runs every check above.

Acceptance criteria:

- Integration (`golocal`, zips of a few hundred bytes built in the test): a `PUT` stores the version with its `.mod`; a zip of another
  module's prefix `400`; a `go.mod` naming another module `400`; a caller without `deploy` `403`; the `/files/` path stores it, the
  repository's root `400` naming the path.
- Unit (`go`, `TestR_GO_006_ThePublishsLineNamesThreeOfWhatItLeftOutAndCountsTheRest`): the line with no, three, four and five folders.
- Unit (`go`, `TestR_GO_006_AToolchainIsNotPublished`): `golang.org/toolchain` refused by both ways in with no byte read.

### R-GO-007 · A version is published once
Priority: **P1** · Covers: PKG-GO-006

Status: **Built** (GO-2, GO-3): the version once by its two `h1:` hashes for every caller, the holder of `overwrite` included
([upload.go](../../../internal/formats/go/upload.go) `admissible`, again under the module's lock in [hooks.go](../../../internal/formats/go/hooks.go));
integration `TestR_GO_007_AVersionIsPublishedOnce`; the rule over a trashed row and a tombstone, unit
`TestR_GO_007_AVersionIsTakenByItsHashesInEveryState`; the tombstone R-GO-009's delete writes, integration
`TestR_GO_009_ADeleteTakesTheVersionAndLeavesItsTombstone`.

- A version is published once (Q-GO-5): `go.sum` pins its `h1:` hashes in every consumer. A second `PUT` whose zip and `.mod` have the
  same `h1:` hashes answers `200` and changes nothing (a pipeline's retry); other files answer `409` `<module> <version> is published; a
  published version is never replaced`, for every caller, the holder of `overwrite` included.
- **After a delete** the version's tombstone keeps both `h1:` hashes: the same files may come back, other files answer `409` naming the
  removal.

Acceptance criteria:

- Integration (`golocal`): the same files again `200`; the same files in a zip of other timestamps `200`; another file `409`; after a
  delete the same files stored and other files `409`.

### R-GO-008 · What a local repository serves
Priority: **P1** · Covers: PKG-GO-002

Status: **Built** (GO-2): [handlers_local.go](../../../internal/formats/go/handlers_local.go), every list through
[filter.go](../../../internal/formats/go/filter.go); integration `TestR_GO_008_WhatALocalRepositoryServes`, unit
`TestR_GO_008_LatestIsTheHighestReleaseElsePreReleaseElsePseudoVersion`.

- **`@v/list`**: the module's releases and pre-releases, one per line, oldest first, no time; no pseudo-version (Q-GO-6). An unknown module
  answers `404`.
- **`@latest`** (Q-GO-6): the highest release; else the highest pre-release; else the highest pseudo-version; else `404`. The go command
  asks it only when the list is empty.
- **`.info`** of a version held: `{"Version":"<version>","Time":"<RFC 3339, UTC>"}`, the time of its publish.
- **`.mod`, `.zip`**: the stored items, with a strong `ETag` of their SHA-256 and the conditional answers of every Download (R-GO-022).
- The documents are current after every commit (R-ARCH-012): they are computed from the package's live version rows at each request, one
  statement, and name only the versions whose zip the caller may read; the `ETag` is a hash of the bytes, so it moves with what that
  caller sees. No rendition is kept: its key would need the package's revision, a read as dear as the rows, and the rendering of a few
  lines costs nothing beside it.

Acceptance criteria:

- Integration (`golocal`): a module of `v1.0.0`, `v1.1.0-rc.1` and a pseudo-version lists the first two; `@latest` is `v1.0.0`, and of a
  module of pseudo-versions alone the highest of them; `.info` names the version and its time; `If-None-Match` of a `.zip` `304`.

### R-GO-009 · Deleting a version; Go's retractions and deprecations
Priority: **P1** · Covers: PKG-GO-006

Status: **Built** (GO-3, GO-7, M8-8): the delete, its cascade, the tombstone and the restore's hook
([delete.go](../../../internal/formats/go/delete.go)); integration `TestR_GO_009_ADeleteTakesTheVersionAndLeavesItsTombstone`, unit
`TestR_GO_009_TheTrashTakesTheModAndItsRestoreBringsBothBack`, kit `TestR_GO_001_R_GO_022_Conformance` (check 9). Go's own marks are built
(GO-7): [view.go](../../../internal/formats/go/view.go) reads them with the summary, `DeprecatedVersions` answers the package list's filter
([queries/gomod_view.sql](../../../internal/meta/postgres/queries/gomod_view.sql)); unit
`TestR_GO_009_TheNewestVersionMarksRetractedVersionsAndTheDeprecatedModule`, integration
`TestR_GO_021_AnEndpointServesOnlyTheVersionsItsRuleAdmits/R_GO_009_…`. The copy and the move are built (M8-8): `OnItemsCopied` of
[copy.go](../../../internal/formats/go/copy.go) and the query `GomodCopyVersion` of
[gomod.sql](../../../internal/meta/postgres/queries/gomod.sql); unit `TestR_GO_009_ACopyIsDecidedAsAPublishOfTheSameFiles`, the kit's
check 31, integration `TestR_GO_009_ACopiedVersionKeepsItsHashesAndTheTargetRelaysNoChecksumDatabase`; the note of a version no database
verified (Q-GO-16940), unit `TestR_GO_009_ACopySaysWhatNoDatabaseVerifiedAndASecondOneBringsTheRecord` and a step of `govirtual`; which
record a copy brings, and for whom (Q-GO-23371, Q-GO-23372), unit
`TestR_GO_009_ACopyBringsARecordOnlyWhereItIsTheTargetVersionsAndTheCallerMayChangeTheModule` and the same step.

| Removal (items API, `/files/`, a cleanup rule, a move) | The `.zip` | The `.mod` | The version's row (`gomod_versions`) |
|---|---|---|---|
| delete of the `.zip`, or of the module's folder `<emodule>/` or `<emodule>/@v/` (every version) | removed | removed with it (`ItemsEvent.Cascade`) | the tombstone: both `h1:` hashes kept (R-GO-007) |
| to the trash (once R-STOR-022 exists) | in the trash | to the trash with it, in the same trash operation (Q-STOR-744) | `trashed`; a publish answers `409` |
| restore from the trash | back | back with it | `live`, listed again (`ItemsRestorer`) |
| delete of the `.mod` alone, its zip live | — | refused `409`: it goes with its zip | — |

- The caller needs `delete` (R-AUTHZ-006); the protocol has no delete. A removal takes the package rows of its modules before the item
  rows (`RemovalLocker`), the order a publish takes them in. The list, `@latest` and `.info` drop a removed version at the next request:
  they are computed from the live rows (R-GO-008). A module path is also the prefix of others': the folder `…/lib/` holds `…/lib/v2`
  too, and its delete takes both; `…/lib/@v/` is the one module's.
- **Go's own marks** (Q-GO-21): a module author retracts versions with `retract` in a later version's `go.mod` and deprecates a module
  with a `// Deprecated:` comment; the go command reads both from the newest version's `.mod`. Quader serves them as stored and shows them:
  a retracted version carries the mark **Retracted** and the rationale
  ([Q-UI-2455](../api-and-ui.md#q-ui-2455--a-go-modules-retracted-version-is-retracted)), a deprecated module the banner with the comment,
  both read from the newest version the repository holds. Quader has no deprecation or yank of its own for Go: a client would never see it.
- **How they reach the API** (Q-GO-29). The newest version is chosen as `@latest` is (Q-GO-6: the highest release, else the highest
  pre-release, else the highest pseudo-version) among the versions the caller may read. Its `Deprecated:` text is the deprecation of the
  whole module (`deprecation` with `scope: package` and the text as `message`, at most 1,024 characters, R-API-085) on every version; a
  version inside one of its `retract` intervals is `yanked` with the rationale as its `reason` (at most 512 characters), and its details
  name the retracting version (`retractedBy`). A mark in a version the repository does not hold, or the caller may not read, is not shown,
  while the go command, which reads the `go.mod` of `@latest`, honours it: a remote that stored only older versions shows no retraction a
  newer one declares. `GET /api/v1/packages?deprecated=true` keeps a module whose latest visible version's own
  `go.mod` deprecates it. The deprecation and yank operations answer `422 not_applicable`: the format has no `Deprecator` and no `Yanker`.
- **A copy is a publish of the same files** ([storage.md](../storage.md) R-STOR-019,
  [Q-GO-40](#q-go-40--a-copied-version-is-decided-as-a-publish-of-the-same-hashes-and-its-row-is-copied)). The copy of a version into a
  local repository brings the `.zip` and the `.mod`; the target's row holds the source's two `h1:` hashes, facts and README, so every
  `go.sum` line for the version holds for the target too. `.info` names the time the target took the version, as a publish's does.
  `package.published` names the source as `copiedFrom`. The target relays no checksum database; it keeps the source's `verified` record
  of the version where the record's two hashes are the version's own ([Q-GO-23371](#q-go-23371--a-copy-brings-a-record-only-of-the-target-versions-own-hashes-and-replaces-the-one-held)),
  so a virtual's relay still sends a lookup of the public module
  ([Q-GO-42](#q-go-42--a-copy-carries-the-sources-verified-record-and-a-virtuals-relay-counts-it)).

  | Target holds | Outcome |
  |---|---|
  | the version, same files | `unchanged`; only a `verified` record the target lacks is brought, over another one it holds ([Q-GO-16941](#q-go-16941--the-note-stands-at-the-version-and-the-same-copy-again-brings-the-record)), and only for an owner of the module or who manages the target ([Q-GO-23372](#q-go-23372--a-copy-again-brings-a-record-for-who-may-change-the-module)) |
  | the version, a `.zip` of the same hash and other bytes | `go_version_exists`, also with `overwrite` ([storage.md](../storage.md) Q-STOR-862) |
  | the version, other files, or its tombstone of other hashes | `go_version_exists`, also with `overwrite` |
  | a module path that differs only by case | `go_path_confused` (Q-GO-2) |
  | the module, owned by another | `package_owned_by_other_owner` (R-AUTHZ-018) |
  | nothing of the path, or only copies of fetched versions | the first own version; auto-claimed for the copy's caller; a version a remote fetched claims nothing (R-REPO-023) |
  | — (the source is a remote that cached only the `.zip` or only the `.mod`) | `go_not_cached` |
  | — (the source is a remote whose policy is `require`, and its database has not verified the version) | `go_not_verified` (Q-GO-10791) |
  | — (a version of `golang.org/toolchain` without the source's `verified` record of its own two hashes) | `conflict` (Q-GO-3600) |

  A version of an upstream's (out of a remote, or a copy of one) that the target then holds without a `verified` record of its own hashes
  carries the note `go_copied_unverified`, in the dry run too
  ([Q-GO-16940](#q-go-16940--a-copy-of-a-version-no-checksum-database-verified-is-done-and-says-so)); `go_copied_unverified_not_owner` where
  the source has the record and the caller may not bring it
  ([Q-GO-23372](#q-go-23372--a-copy-again-brings-a-record-for-who-may-change-the-module)).

  A **move** is the copy and the source's permanent removal: the source keeps the version's tombstone, which takes back only the same
  files (R-GO-007).

Acceptance criteria:

- Integration (`golocal`): the delete of `v1.0.0.zip` removes its `.mod` and the list drops it; its tombstone refuses other files and takes
  the same ones; a `.mod` alone is refused; the module's folder takes every version; a version `v1.1.0` whose `go.mod` retracts `v1.0.0`
  marks `v1.0.0` in the package API (GO-7).
- Unit (`go`, `TestR_GO_009_AToolchainIsCopiedOnlyWithItsVerifiedRecord`): a toolchain a remote did not check, one the database does not
  hold and one with a record of other hashes refused; a verified one stored byte for byte with its record.
- Unit (`go`, `TestR_GO_009_ACopySaysWhatNoDatabaseVerifiedAndASecondOneBringsTheRecord`) and integration (`govirtual`): the note on a
  version without a `verified` record, in the dry run and in the copy, and none on a verified version or a team's own; after the source
  verified the version, the same copy brings the record, carries no note, and the virtual relays the version's lookup. For a caller who
  may not bring the record, the note has its own code.
- Unit (`go`, the in-memory host until the platform's trash exists): the trash takes the `.mod` and moves the row, the restore brings both
  back.
- Integration (`golocal`): a version copied into a second local repository is listed there, serves the source's `.mod` and `.zip` byte for
  byte and holds the source's hashes; the target answers `sumdb/…/supported` `403`; a moved version leaves the source a tombstone that
  refuses other files.

## The remote class

### R-GO-010 · A remote speaks the module proxy protocol to its upstream
Priority: **P1** · Covers: PKG-GO-007, PKG-GO-008

Status: **Built** (GO-4): [remote.go](../../../internal/formats/go/remote.go) (the upstream requests),
[handlers_remote.go](../../../internal/formats/go/handlers_remote.go) (the answers), [remote_fill.go](../../../internal/formats/go/remote_fill.go)
(`InspectFill` and the version rows of a fill; `StreamsFill`, LO-89), the counting stub [test/gostub](../../../test/gostub/stub.go); unit
`TestR_GO_010_AFillIsStoredAsTheUpstreamSentItOrNotAtAll`, the engine's
`TestR_REPO_041_AFillTheFormatInspectsWhileItStreamsKeepsItsTailUntilTheHookAccepts`
([streamed_fill_test.go](../../../internal/proxy/streamed_fill_test.go)), integration
`TestR_GO_010_ARemoteSpeaksTheModuleProxyProtocolToItsUpstream`.
The lookup in the checksum database of the diagram below is R-GO-012's (GO-5); the priority member is the virtual's (GO-8, R-GO-015).

```mermaid
sequenceDiagram
    participant C as go
    participant Q as Quader (go-remote)
    participant P as proxy.golang.org
    participant S as sum.golang.org
    C->>Q: GET golang.org/x/text/@v/list
    Q->>P: GET golang.org/x/text/@v/list (fresh 600 s)
    P-->>Q: 200, one version per line
    Q-->>C: 200
    C->>Q: GET golang.org/x/text/@v/v0.3.0.zip
    Q->>S: lookup/golang.org/x/text@v0.3.0 and tiles (once per version)
    S-->>Q: the h1: lines, proven in the signed tree
    Q->>P: GET golang.org/x/text/@v/v0.3.0.zip
    P-->>Q: 200, 6.3 MB
    Q-->>C: 200, the bytes as they arrive, the last 64 KiB withheld
    Note over Q: zip rules, h1: computed and compared on the spooled whole (R-GO-012)
    Q-->>C: the last 64 KiB; stored as an item
```

- **The upstream URL is a module proxy's URL** (Q-GO-9), normalized with a trailing slash: proxy.golang.org, another Quader's repository,
  any server of the protocol. The upstream path of a request is the request's path; the format derives every address and the URL map holds
  no row. Upstream kinds that are a version control host (GitHub, GitLab, Bitbucket) are deferred (the Deferred table).
- **What a remote stores**: the `.zip` and the `.mod` as items; the `@v/list`, `@latest` and a canonical `.info` as documents of the
  metadata period (Q-GO-27); a version row with the first stored file of a version, the `.mod` or the `.zip`, so that the screens and the
  cleanup rules see a remote's versions as a local's; the facts of R-GO-005 from a stored `.zip` and `.mod`, and the version's `h1:`
  hashes once its zip is stored.
- A version leaves the package lists with its last cached file; the next fetch brings it back
  ([Q-ARCH-205420](../architecture.md#q-arch-205420--a-remotes-version-leaves-the-lists-with-its-last-cached-file)). The row with its two
  hashes stays, so the next fetch is held to them (R-GO-007).
- **A fill is stored as the upstream sent it or not at all** ([Q-GO-780](#q-go-780--a-remote-checks-a-zip-as-the-go-command-checks-one-it-downloads)):
  a zip the go command would refuse and a `.mod` that is no `go.mod` answer `502` and store nothing. A zip with vendored packages, as the Go
  toolchain's, or with folder entries, and a fork's `.mod` and zip, whose `module` line names another module, are stored as they came.
- **A zip streams** to the client that leads its fetch while it arrives; its rules and its `h1:` are read from the spooled whole before
  the last 64 KiB go out, so that client's answer of a refused zip is cut and every request that waited gets the `502`. The go command
  prints a cut answer as `stream error: … INTERNAL_ERROR` and no reason; of a zip too small to stream it prints the `502` with its detail. A `.mod` and a
  zip of at most 64 KiB are held until the check passed
  ([Q-GO-46](#q-go-46--a-remotes-zip-streams-and-is-checked-whole-before-its-last-64-kib)).
- **The list a remote answers** is the upstream's list joined with the versions the remote holds that the upstream no longer lists
  ([Q-REPO-494](../repositories-and-proxy.md#q-repo-494--every-remote-keeps-serving-what-the-upstream-deleted)), less pseudo-versions,
  held-back versions and those the caller may not read; `@latest` is the upstream's answer, or, when the version it names is held back or
  unreadable, the newest version of that list.
- **The mark of a version the proxy no longer offers** ([R-REPO-079](../repositories-and-proxy.md#r-repo-079--a-version-the-upstream-no-longer-offers-says-so)): a stored `@v/list` names every tagged version (never a pseudo-version, so
  it speaks for none), and a held tagged version it leaves out is marked, one it names again loses the mark; the proxy's 404 or 410 for
  `@v/list` marks every held version of the module, for `@v/<version>.info` that version. A person's screen of the module renews
  `@v/list` and, on a version's screen, that version's `.info`, each stored past its period, in the background ([Q-REPO-627](../repositories-and-proxy.md#q-repo-627--every-remote-format-names-the-pages-its-screens-show-the-upstreams-state-from)); the
  retractions and the deprecation the screens show are the go.mod's of the newest version the remote stores (Q-GO-21), a file no renewal
  changes.
- **Priority resolution** (R-REPO-022): a mirror remote may be a priority member, so that public modules never reach a later member.
- **Who reads what is stored** is Quader's alone: an upstream's account decides only what the remote may fetch; once stored, a module is
  read by whoever the remote's members, visibility and grants allow ([CLAUDE.md](../../../CLAUDE.md), "A remote's restrictions end where
  the data is stored").

Acceptance criteria:

- Integration (`goremote`, the counting stub `test/gostub` serving modules of one file built in code): the list twice, one upstream
  request; a zip once fetched and then served with no request; a zip with a vendored package stored as it came and verified; a `.mod`
  fetched alone creates the version's row without a download.

### R-GO-011 · Remote: periods, immutables, `404` and `410`, queries
Priority: **P1** · Covers: PKG-GO-007, PKG-GO-016

Status: **Built** (GO-4): [remote.go](../../../internal/formats/go/remote.go),
[handlers_remote.go](../../../internal/formats/go/handlers_remote.go); integration
`TestR_GO_010_ARemoteSpeaksTheModuleProxyProtocolToItsUpstream` (its subtests of absence, `410`, `500`, the query and the rule); the
kit's remote, delivery and catalogue checks (`TestR_GO_001_R_GO_022_Conformance`).

- **Periods** (Q-GO-10): `@v/list`, `@latest` and a canonical `.info` are fresh for `cache.metadataTtlSeconds` (`600`) and revalidated
  after it (Q-GO-27); a list names each version once, however often the upstream does; an answer of `404` or `410` is remembered `cache.notFoundTtlSeconds` (`600`), so that the go command's prefix probes
  (R-GO-015) stay cheap.
- **Immutables**: a `.zip` and a `.mod` never change; a stored one is never fetched again (R-REPO-041, "immutable stays immutable").
- **A non-canonical `.info`** (`master.info`) is passed through as a `Volatile` query, kept per replica for the metadata period
  (`RemoteFetcher.Query`, [remote.go](../../../internal/formats/remote.go) [V]); the version it names is then fetched as any.
- **`404` and `410`** of the upstream are the module's absence, answered `404`; any other failure answers `502` with one line naming the
  upstream, never `404`, so that a client does not move on to a `direct` it may have kept.
- **Delivery rules** (R-CUR-001) act on the module path and the canonical version: a held-back version is left out of the list and of
  `@latest`'s choice, and its `.info`, `.mod` and `.zip` answer the platform's refusal `403 not_allowed_in_repository` (R-CUR-003,
  Q-GO-28) before the upstream is asked. A non-canonical `.info` of a module the rules refuse whole answers it as well, unasked (Q-GO-1770).

Acceptance criteria:

- Integration (`goremote`): an unknown module `404`, then no request for 600 s; the stub's `410` `404`; its `500` `502`; `master.info`
  passed through and kept; a rule that holds back `v1.1.0` leaves it out of the list and of `@latest`, and its zip answers `403`.

### R-GO-012 · Remote: what Quader checks against the checksum database
Priority: **P1** · Covers: PKG-GO-007, PKG-GO-014

Status: **Built** (GO-5): the settings ([settings.go](../../../internal/formats/go/settings.go)), the lookup
([sumdb.go](../../../internal/formats/go/sumdb.go)), the gate in `BeforeArtifact` and the check in `InspectFill`
([verify.go](../../../internal/formats/go/verify.go), [remote_fill.go](../../../internal/formats/go/remote_fill.go)), the serve check
([servecheck.go](../../../internal/formats/go/servecheck.go), Q-GO-10790), the rows
`gomod_sumdb_records` and `gomod_sumdb_heads` (migrations 00258, 00424) and the tiles' cache `gomod_sumdb_tiles`
([formatdata/go/sumdb.go](../../../internal/formatdata/go/sumdb.go)), the stub's test database
([test/gostub/sumdb.go](../../../test/gostub/sumdb.go)); unit `TestR_GO_012_TheChecksumDatabasesPolicies`,
`TestR_GO_012_ALookupProvesTheRecordAgainstTheLog`, `TestR_GO_012_ALookupNeedsTheSignatureOfEveryKeyOfAKnownName`,
`TestR_GO_012_ARefetchOfAnEvictedZipTakesOnlyItsBytes`,
`TestR_GO_012_TheSettingNamesTheDatabaseAsGOSUMDBDoes`, `TestR_GO_012_TheSettingHoldsAPostQuantumKeyWithItsAddress`,
`TestR_GO_012_ARecordStandsOnlyForThePlanItWasTakenUnder`,
`TestR_GO_012_AStoredFileTheDatabaseContradictsWritesTheSecurityEvent` (LO-89),
`TestR_GO_012_RequireSaysWhyAStoredVersionIsNotServed` (GAP-18b),
`TestR_GO_012_ALookupVerifiesTheVersionAsAWhole`, `TestR_GO_012_RequireServesNoStoredFileWithoutAVerifiedRecord` (SRF-GOFILESGATE-1),
`TestR_GO_012_AQueryOfABackgroundDownloadTakesTheDownloadsPopulateCheck` (`queryChecks` of
[query.go](../../../internal/formathost/query.go)), integration
`TestR_GO_012_R_GO_014_ARemoteChecksItsModulesAgainstTheChecksumDatabaseAndRelaysIt`.
A fill through a virtual's remote member and a mirror pass reach the same `BeforeArtifact` (GO-8, GO-6; integration `govirtual` records
a fill through the virtual as verified).

R-REPO-041 applied to Go (Q-GO-12): the checksum database is where Go announces a version's digests.

```mermaid
flowchart LR
  F["fetch of .zip or .mod"] --> P{"policy and database"}
  P -- "ignore, pass-through,<br/>no database, private path" --> N["a fill stored, marked 'Not checked'"]
  P -- "verify-if-available, require" --> R{"a record that stands?<br/>(Q-GO-45)"}
  R -- "verified" --> I["a fill: InspectFill, h1: of the bytes<br/>equal to the recorded ones?"]
  R -- "absent" --> A{"require?"}
  R -- "none, 'Not checked', another<br/>database, an older absence" --> L["lookup and tiles through the remote<br/>(x/mod sumdb.Client)"]
  L -- "found, proven" --> V["recorded 'verified'"] --> I
  L -- "found, a stored file's h1: differs" --> X4["502 upstream_integrity_mismatch,<br/>security event, the record kept"]
  L -- "404 or 410" --> AR["recorded 'Not in the checksum database'"] --> A
  A -- "no" --> AB["stored or served"]
  A -- "yes" --> X1["502 upstream_digest_missing"]
  L -- "unreachable, proof fails" --> X2["502, nothing stored; a stored<br/>file served, but under require"]
  L -- "a stored file, a request<br/>that may not ask" --> X5["served; under require<br/>403 populate_not_permitted"]
  I -- "no" --> X3["502 upstream_integrity_mismatch,<br/>security event, nothing stored"]
  I -- "yes" --> S["stored"]
  E["a stored .zip or .mod,<br/>on every route"] --> C{"require, and no<br/>'verified' record?"}
  C -- "yes" --> X6["403 go_not_verified"]
  C -- "no" --> O["served"]
```

- **The database of a remote** is its setting `checksumDatabase` in the form of `GOSUMDB`: `sum.golang.org` (Go's database, whose two keys
  Quader carries [V-doc] `modfetch/key.go`), `sum.golang.org https://<mirror>/` (the same database read elsewhere), `<name>+<key> <url>`
  (another database) or empty (none). A remote made from the preset `golang` holds `sum.golang.org`; one made from any other URL holds
  none until it is set (Q-GO-13). The setting holds at most 2,600 characters, room for a post-quantum key (ML-DSA-44) with its database's
  address ([Q-GO-36600](#q-go-36600--the-setting-of-a-checksum-database-holds-2600-characters)). The database's host is reached through the
  remote's client and must be its upstream's host or in its `extraHosts`, without a credential (R-REPO-024).
- **Private paths**: the setting `privatePaths`, comma-separated patterns in the form of `GONOSUMDB`, names module paths that are never
  looked up; their files are stored as `Not checked`.
- **The lookup** runs in `BeforeArtifact` of a `.zip` or `.mod` whose version has no recorded hashes, for a client's fetch, a virtual's
  member, and a mirror pass or a background download of a file not stored yet (they ask nothing for a stored one), through x/mod's
  `sumdb.Client` whose operations read the database by `RemoteFetcher.Query`
  under the remote's egress rules, keep the newest verified tree head per database in one row of the format's store (compare and swap),
  and keep tiles in a cache of 16 MiB per replica. The lines found are recorded with the version; a `404` or `410` of the database records
  its absence, each with the database's identity: the known name, or the whole key of a database named by its key
  ([Q-GO-23370](#q-go-23370--a-record-carries-the-identity-of-the-database-that-made-it)). A background
  download's lookup is the system's, as the download's own fetches are.
- **Every key of a known name** must have signed the note of the lookup's answer
  ([Q-GO-860](#q-go-860--a-lookup-in-sumgolangorg-needs-the-signature-of-both-its-keys)): for `sum.golang.org` the ML-DSA-44 and the
  Ed25519 key. A missing or wrong signature answers `502 upstream_integrity_mismatch`, and neither a record nor a tree head is kept. A
  database named by its key is checked with that key alone, as the go command does.
- **A record stands for the plan it was taken under**
  ([Q-GO-45](#q-go-45--a-record-stands-for-the-plan-it-was-taken-under-and-a-stored-version-is-looked-up-again)): one the remote's
  database gave, `verified`, or `notInDatabase` for the remote's `cache.notFoundTtlSeconds` (`600`). A `notChecked` record under a plan
  that looks up, a record of another database (another key of the same name is another database) and an older absence are looked up again at the version's next fetch, stored or not, and
  the answer replaces the record. A stored file whose `h1:` the database contradicts is refused with `502 upstream_integrity_mismatch`,
  writes the security event `proxy.integrity_mismatch` with the stored bytes' SHA-256, as a contradicted fill does, and keeps its
  record, so every fetch of it asks again (from the replica's cache of lookups for an hour). Under `verify-if-available` a stored
  file is served when its lookup fails or the request may not make it.
- **A version is verified as a whole**
  ([Q-GO-10792](#q-go-10792--a-lookup-verifies-every-stored-file-of-the-version)): a lookup compares every stored file of the version with
  the database's lines before it records `verified`, whichever file was asked for.
- **Under `require` no route serves a stored `.zip` or `.mod` without the `verified` record of the remote's database**
  ([Q-GO-10790](#q-go-10790--the-formats-serve-check-holds-every-route-to-require)); a module under `privatePaths` is served without one. The
  format's serve check answers `403 go_not_verified`
  ([Q-GO-10791](#q-go-10791--a-stored-file-the-database-has-not-verified-is-403-go_not_verified)) on `/files/`, a signed link and a download
  link, and refuses the copy out of the remote and the deploy by checksum with it. On `/files/` of a virtual repository the next member that
  stores the version serves it; the refusal is the answer when none does
  ([Q-GO-17100](#q-go-17100--a-version-not-verified-is-held-back-so-a-virtual-repository-goes-on)).
- **Go's own addresses have the version looked up** by the next request that may fetch
  ([Q-GO-5320](#q-go-5320--under-require-the-gate-refuses-a-stored-version-without-a-verified-record)); until then:

| The lookup of a stored version | Answer under `require`; the store and the record stay as they are |
|---|---|
| fails | the lookup's own `502` or `503`, which names the database |
| may not be made: the caller may not fill the remote, or the remote is offline | `403 populate_not_permitted` with the reason and what ends it ([Q-GO-5321](#q-go-5321--a-stored-version-the-request-may-not-have-checked-is-403-populate_not_permitted)) |
| is not sent, because the delivery rules hold the module back | their `403 not_allowed_in_repository` |

  In a virtual repository each of these, and a contradicted stored file, passes the member over; the refusal is the answer only when no
  member serves the version ([R-REPO-019](../repositories-and-proxy.md#r-repo-019--virtual-resolution-algorithm) step 7).

- **`require` is the format's** (Q-GO-32): the engine leaves it to this check (`ChecksumFormatChecked`, R-REPO-041); a remote whose policy
  is `require` and that names no database refuses every module but a private one with `502 upstream_digest_missing`, and one that
  names a database refuses every version the database lacks, stored or not, and every stored one not verified (above).
- **The check** is the remote's `FillInspector` on `.zip` and `.mod`: the `h1:` hash of the spooled bytes (R-GO-005) must equal the recorded
  one, and a refetch of an evicted zip the hashes of the version's row, which the eviction leaves (R-GO-007). A version the plan looks up
  that has no record (its caller could not reach the database) is refused. A mismatch writes the security event
  `proxy.integrity_mismatch`. The zip streams to the client that leads the fetch and is checked before its last 64 KiB go out (Q-GO-46).
- **The state** of every stored version (`Verified`, `Not in the checksum database`, `Not checked`) is a row of `gomod_sumdb_records`:
  `verified` with the two lines or `notInDatabase`, written by a lookup and replaced by the next, or `notChecked`, written in the fill's
  transaction where the version has no record. The version's details carry it as `checksumDatabase`, with the state and the
  database's name ([Q-GO-36620](#q-go-36620--a-versions-details-name-the-checksum-database-and-never-its-key)); a local version has it when a
  copy brought the record.

Acceptance criteria:

- Integration (`goremote`, the stub serving a test checksum database of x/mod's `sumdb.TestServer` with an ML-DSA-44 key made in the test,
  by which the remotes name it): a zip whose
  `h1:` the database holds is stored `Verified` after one lookup; a second version of the module costs one lookup more and no tile
  already read; a zip whose bytes differ `502` and no item; a module the database lacks stored as `Not in the checksum database`, with
  `require` `502`; the database unreachable `502`; a path of `privatePaths` stored as `Not checked` with no lookup; a database note whose
  signature fails `502`; a zip of 96 KiB the database contradicts answers `200` and is cut before its last 64 KiB, and nothing is
  stored; a remote given its database and `require` after it stored three versions `Not checked` records the one the database holds
  `Verified`, refuses the one it contradicts (its record kept, its security event written) and the one it lacks; before that, the
  stored version is `502` while the database is down, and `403` with no request to the database for a caller who may not fill, directly
  and through a virtual repository of that remote alone, while one with a further member serves that member's; `/files/` of the remote and
  of the virtual and a copy into a local repository answer `go_not_verified` until the version is verified, and serve it then.
- Unit (`go`): the gate's decision over every policy, record and answer of the database, a record that no longer stands and a stored
  file among them; the reason of `require`'s refusal of a stored file; a lookup that records `verified` only when both stored files agree;
  the serve check over policy, private path, database, record and the stored zip's hash;
  a lookup over a fake log of x/mod's test server (one lookup per version, the second version's tiles from the cache, a
  broken signature recording nothing); a lookup in a database of two keys whose note lacks one's signature, or carries a wrong one; a record of the remote's settings that stands, does not, and an absence past its period; the
  refetch of an evicted zip; the setting read as `GOSUMDB`. Unit (`formathost`): a query made for a background download takes the
  download's populate check. Unit (`proxy`): a streamed fill keeps its last 64 KiB until the hook accepted it.

### R-GO-013 · Remote: the preset, the connection test, the probe, the catalogue, the shadowing check, the mirror
Priority: **P1** · Covers: PKG-GO-007, PKG-GO-008

Status: **Built** (GO-4, GO-6): `probePath` ([remote.go](../../../internal/formats/go/remote.go)), the probe's route (unit
`TestR_REPO_065_WhatAProbeOfGoIs`), the catalogue's `Lookup` and `VersionProbe` ([catalogue.go](../../../internal/formats/go/catalogue.go),
kit check 22) (GO-4); the preset and its repository in the project `upstream` ([presets.go](../../../internal/formats/go/presets.go),
`TestR_REPO_066_…`), the hint ([probe_hint.go](../../../internal/formats/go/probe_hint.go), unit `TestR_GO_013_TheHintNamesTheProxyURL`),
the mirror ([mirror.go](../../../internal/formats/go/mirror.go), unit `TestR_GO_013_AMirrorNamesTheModulePathsItsIncludeNames`, kit
check 28) and the mirror's integration case of [catalogue_test.go](../../../test/integration/goremote/catalogue_test.go) (GO-6). The preset carries
`checksumDatabase: sum.golang.org` (Q-GO-13); the shadowing check needed no code of its own, as `<module>/@v/list` is the
format's package document (R-GO-001); its integration case runs in `govirtual`, beside the virtual repository it reads (GO-8).

- **The preset** (R-REPO-062, Q-GO-11), a switched-off repository of the project `upstream` from the release that brings the format
  (R-REPO-066):

| `id` | Display name | `url` | `extraHosts` | `checksumDatabase` | Default |
|---|---|---|---|---|---|
| `golang` | Go module mirror | `https://proxy.golang.org/` | `sum.golang.org`, no credential | `sum.golang.org` | yes |

- **The connection test** asks `<url>golang.org/x/mod/@v/list` (`probePath`). The format's hint (`ProbeHinter`), each sentence after the
  address asked:

  | The answer | Code | Sentence |
  |---|---|---|
  | a web page with `2xx`, `404` or `410` | `go_proxy_expected` | "answered with a web page. A module proxy's URL is what GOPROXY takes, such as https://proxy.golang.org/." |
  | `404` or `410` in `text/plain` | `go_proxy_private` | "answered as a module proxy that does not hold golang.org/x/mod, which is expected of a proxy of private modules." |
  | a list, a refusal, a `5xx` | none | a refusal and a server's failure say nothing of the address |
- **The probe** (R-REPO-065): `HEAD` of `go.zip.get`, "a HEAD of a module zip".
- **The catalogue** (R-CUR-007): `Lookup` by exact module path (the module's `@v/list`, newest first, without pseudo-versions); no
  `Search`, as no module proxy offers one. `VersionProbe` names a listed version's `.mod` and zip. A path `modpath.Check` refuses
  answers `422 validation_failed` on `/name`, and proxy.golang.org links pkg.go.dev's search ([R-CUR-029](../remote-curation.md#r-cur-029--where-the-upstream-answers-no-search-the-tab-upstream-links-the-providers-own-search-and-says-how-to-enter-a-name)).
- **The shadowing check** (R-REPO-048) reads a module's `@v/list` as its package document.
- **The mirror** (R-REPO-051, `MirrorLister`): `names` alone, the module paths the include patterns name literally, as no module proxy
  lists its modules; a module's plan is its `@v/list` read through the remote and each listed release's `.mod` and zip, newest first,
  within the version bounds (R-REPO-052). A pseudo-version, which no list names, is never planned.

Acceptance criteria:

- Unit (`go`, `TestR_GO_013_TheHintNamesTheProxyURL`): an HTML page gives the first hint, a plain-text `404` the second, a list none.
- Kit: check 22 runs over the catalogue, check 28 over the probe's and a mirror pass's plans. Integration (`goremote`): a pass with
  `include: ["gostub.example/pub/hello"]` stores that module's versions and no other's. Integration (`govirtual`): a publish to a local
  whose virtual's remote serves the path is refused as R-REPO-048 says.

## The checksum database through Quader

### R-GO-014 · Clients reach the checksum database through Quader
Priority: **P1** · Covers: PKG-GO-014

Status: **Built** (GO-5, GO-8): the route `go.sumdb.get` of a remote ([relay.go](../../../internal/formats/go/relay.go)); unit
`TestR_GO_014_TheRelayAnswersOnlyWhatTheRemoteMayAsk`, integration
`TestR_GO_012_R_GO_014_ARemoteChecksItsModulesAgainstTheChecksumDatabaseAndRelaysIt` (GO-5); the relay of a virtual repository through
its first relaying remote member and the refusal of its local members' modules (`virtualSumDB`, Q-GO-35), integration
`TestR_GO_015_R_GO_016_R_GO_014_AVirtualRepositoryMergesItsMembersTakesPublishesAndRelaysTheDatabase` (GO-8), its hint only to a caller
who may read the module (`privateLookup`, Q-GO-39, FU-7); the go command checks a
module through a virtual's relay, its database's own name unreachable, e2e `TestR_GO_017_R_GO_023_TheGoCommand` (GO-10); `supported`
refused with `403` where nothing is relayed (`notRelayed`, Q-GO-44, LO-122); on an endpoint with exposure rules `supported`, `latest` and
the tiles decided on the repository (`ofRepository`, [endpoints.md](../endpoints.md) Q-EP-118, EP-FIX), by the grants too
([authorization.md](../authorization.md) Q-AUTHZ-460, EP-FIX), unit `TestR_GO_014_OnAnEndpointWithRulesTheRelayAnswersAsOnAnyEndpoint`,
`TestR_GO_014_ACallerWhoMayReadSomeModulesIsRelayedTheDatabase`; a local member's record counted by the database's identity (`relayedBy`,
Q-GO-23370), unit `TestR_GO_014_ARelayCountsARecordOfItsOwnDatabaseAlone`.

A go command never connects to a checksum database past Quader (the owner's rule of 2026-12-15): it reads the database at the repository,
which relays it, or its check fails. proxy.golang.org relays none [V-live] (Q-GO-14). `supported`, `latest` and the tiles name no
module and are decided on the repository, a lookup on its module: by an endpoint's rules ([endpoints.md](../endpoints.md) Q-EP-118) and
by the grants ([authorization.md](../authorization.md) Q-AUTHZ-460), so whoever may read anything of the repository is relayed the
database, on any endpoint that serves it.

```mermaid
flowchart LR
  G["go command"] -->|"GOSUMDB names the repository<br/>(R-GO-018's snippet)"| L["sumdb/&lt;name&gt;/lookup, tile, latest"]
  G -->|"default GOSUMDB"| S{"sumdb/&lt;name&gt;/supported"}
  S -->|"200"| L
  S -->|"403 go_sumdb_not_relayed"| F["the check fails"]
  L -->|"relayed"| OK["verified"]
  L -->|"404"| F
```

- **`GOSUMDB`** of the setup (R-GO-018, Q-GO-43) names `sum.golang.org` at `<repo>/sumdb/sum.golang.org`: the go command reads every path
  of the database there and asks no `supported`.
- **`sumdb/<name>/supported`** answers `200` with an empty body when the repository relays the database `<name>` (a remote whose
  `checksumDatabase` names it; a virtual one of whose remote members does) and a query of the database's `latest` that no cache answers
  goes through (Q-GO-31): the caller may fill that remote (`cacheFillAction`, R-AUTHZ-008, the engine's populate check, decided without an
  audit event) and the database answers. Otherwise it answers `403` `go_sumdb_not_relayed` with `Cache-Control: no-store`, never `404` or
  `410`, which the go command reads as leave to connect to the database itself (Q-GO-44). A local repository relays nothing, the versions
  it took by a copy included (Q-GO-41, Q-GO-42).
- **`latest`, `lookup/<emodule>@<version>`, `tile/<H>/<L>/<K>[.p/<W>]`, `tile/<H>/data/<K>[.p/<W>]`** are passed to the database's URL
  by `RemoteFetcher.Query` (`Volatile`, bounded by `MaxDocumentBytes`), kept per replica 60 s (`latest`) and one hour (the rest, the
  engine's bound); the database's `404` and `410` answer `404`, a failure answers `502`. A lookup of a module or a version the relaying remote's
  delivery rules refuse is not sent and answers their `403 not_allowed_in_repository` (Q-GO-1770). Nothing is stored. A virtual sends them
  through its first member in the resolution order that relays the database. A repository that does not relay the database, or a caller
  who may not fill and finds no cached answer, gets `404`: with the go command's database at the repository, that fails the check.
- **A lookup of a private path is not sent**: a path the remote's `privatePaths` match, a module a local member of the virtual holds,
  or one a claim, a pin rule or an exclude pattern keeps from the relaying member (no include list; that very path, not the stem of a claimed prefix, [Q-CUR-2660](../remote-curation.md#q-cur-2660--an-exact-name-is-kept-from-a-member-only-where-it-is-protected-itself)), answers `404`, and the database never sees it. The check covers every member, whatever
  the caller may read in it (Q-GO-35); a module that a local member holds is private for every version, the remote member's included,
  unless every live version the member holds carries a `verified` record of the relayed database, told by its identity
  ([Q-GO-23370](#q-go-23370--a-record-carries-the-identity-of-the-database-that-made-it)), with the version's own two
  hashes: a version copied from a remote that verified it (Q-GO-42), whose path the database's log holds already. Where two remote members
  relay two databases of one name, a version needs a record of each.
  The `404` carries the line `<module> is private to this repository: add its prefix to GONOSUMDB` only for a caller who may read the
  module in a local member that holds it (or in any local member, where none holds it); every other caller reads the answer of a missing
  module (Q-GO-39).
- The client checks every signature and proof itself; the relay changes no byte and can withhold an answer, never forge one.

Acceptance criteria:

- Unit (`go`, milliseconds): `supported` `403` `go_sumdb_not_relayed`, not kept, to a caller who may not fill and for another
  database; another database's lookup `404`; on an endpoint with a rule for one module `supported`, `latest`, a tile and that module's
  lookup relayed, another module's lookup `404` with no query, another database's `supported` `403`, and nothing of the repository
  served where the only rule is disabled (`TestR_GO_014_OnAnEndpointWithRulesTheRelayAnswersAsOnAnyEndpoint`); to a caller whose grant
  names one module `supported`, `latest`, a tile and that module's lookup relayed, another module's lookup `404` with no query
  (`TestR_GO_014_ACallerWhoMayReadSomeModulesIsRelayedTheDatabase`).
- Integration (`goremote`, `govirtual`, `golocal`): `supported` `200` on a remote with the database and on a virtual over it, `403`
  `go_sumdb_not_relayed` on a local, on a remote without one and for a caller who may not fill; a lookup and a tile relayed once and
  then from the replica's cache; a lookup of a module the virtual's local member holds answered `404` with no request to the stub's
  database, with the hint for a reader of the local member and as a missing module for a caller who reads only the remote member; a
  version copied from the remote member into the local one carries the record and is still looked up, with `local.autoClaim` on, and the
  remote member keeps answering the module's other versions. The first version published into the local member claims the path; the relay
  then answers no lookup of it, the copied versions' neither, and a client names the path in `GONOSUMDB`.
- e2e (`go`): R-GO-023's case verifies a remote module through the virtual with `GOSUMDB` in the snippet's form, the stub's database at
  the virtual repository, a name the runner cannot resolve.

## The virtual class

### R-GO-015 · Virtual: the merged list, `@latest`, the resolution order and claims
Priority: **P1** · Covers: PKG-GO-003, PKG-GO-016

Status: **Built** (GO-8): the merge ([virtual.go](../../../internal/formats/go/virtual.go), the core's merged-metadata cache), the
answers ([handlers_virtual.go](../../../internal/formats/go/handlers_virtual.go)); unit `TestR_GO_015_AVersionComesFromTheFirstMemberThatHasIt`,
`TestR_REPO_065_WhatAProbeOfGoIsThroughAVirtualRepository`, kit check 5 (`TestR_GO_001_R_GO_022_Conformance`), integration
`TestR_GO_015_R_GO_016_R_GO_014_AVirtualRepositoryMergesItsMembersTakesPublishesAndRelaysTheDatabase`.

```mermaid
flowchart LR
  C["go command"] -->|"@v/list"| V["virtual"]
  V -->|"claims first"| P["plan"]
  P --> L["local member:<br/>its version rows"]
  P --> R["remote member:<br/>stored @v/list"]
  L --> M["union, first member wins,<br/>read rules per member"]
  R --> M
  M -->|"versions, or 200 empty<br/>where a remote knows the module"| C
```

- **`@v/list`** is the union of the members' lists (strategy `Merge`, R-REPO-019), oldest first, after claims (Q-GO-16).
- **Claims decide first** (R-REPO-023): a module path first published into a local member is claimed, one it held as copies of a remote's
  versions too, so no remote member is asked for it, and a public
  module of the same path cannot add a higher version (dependency confusion). A manual claim `git.example.com/acme/**` keeps every path
  below the prefix from the remote members, the go command's prefix probes included (H-3383).
- **A canonical `.info`, `.mod` or `.zip`** comes from the first member in the resolution order (tier, position) that has the version;
  a non-canonical `.info` from the first that answers it.
- **`@latest`** is chosen from the merged list by R-GO-008's order; with nothing listed it is the first remote member's `@latest` answer
  the caller may fill. A pseudo-version that only a local member's copy of an upstream's version offers counts as nothing listed while a
  remote member answers `@latest`, so a copied commit does not hold the module back
  ([Q-REPO-233980](../repositories-and-proxy.md#q-repo-233980--a-copy-out-of-a-remote-is-not-checked-against-that-remote-where-it-hides-nothing-of-it)). A module a remote member knows with no version listed answers `@v/list` `200` with an empty body, so that the go
  command asks `@latest`; one no member knows answers `404` (Q-GO-36).
- **Prefix probes**: for `go get golang.org/x/net/html` the go command asks `golang.org/x/net/html`, `golang.org/x/net`, `golang.org/x`
  and `golang.org` ([features/formats/go.md](../../features/formats/go.md) PKG-GO-016); the absent ones end in `404` at every member and
  are remembered by each remote member for 600 s.
- A member that cannot answer is left out and the merge goes on (R-REPO-020). A caller who may not fill a remote member sees its stored
  versions only (R-AUTHZ-008); a path the caller may not read in a member is left out (R-AUTHZ-009).
- **A remote answers clients directly too** (Q-GO-15): the virtual repository is the recommended `GOPROXY`, not the only one.

Acceptance criteria:

- Integration (`govirtual`, a local and a remote on the stub): a module in both lists the local's versions and, unclaimed, the remote's;
  a module published to the local hides the stub's version `v9.9.9` of its path; `@latest` of the merge; a module without a release
  listed empty and its `@latest` from the remote; a caller who may not fill the remote sees its stored versions only.

### R-GO-016 · Virtual: uploads go to the deploy target
Priority: **P1** · Covers: PKG-GO-016

Status: **Built** (GO-8): the dispatcher sends the local route `go.zip.put` to the deploy target (R-REPO-021); integration
`TestR_GO_015_R_GO_016_R_GO_014_AVirtualRepositoryMergesItsMembersTakesPublishesAndRelaysTheDatabase`.

- `PUT <virtual>/<emodule>/@v/<version>.zip` goes to the virtual's deploy target as a publish to that local repository, with its checks;
  without a target it answers `405` (R-REPO-021). One URL serves `GOPROXY` and the publish.

Acceptance criteria:

- Integration (`govirtual`): a publish to the virtual lands in its target and is in the merged list; without a target `405`.

## Clients and screens

### R-GO-017 · The go command
Priority: **P1** · Covers: PKG-GO-004, PKG-GO-005

Status: **Built** (GO-10): the two cases of `TestR_GO_017_R_GO_023_TheGoCommand` in [go_test.go](../../../test/e2e/go_test.go), the go command of
the runner (`actions/setup-go` from `go.mod`), the stub in the cluster from [deploy/dev/gostub.yaml](../../../deploy/dev/gostub.yaml), the
leg `e2e (go)` and the nightly's `format-go` ([e2e.md](../../developer/e2e.md#the-go-tests)).

| Client | Reads | Writes | Its own difference |
|---|---|---|---|
| `go` (tested: the toolchain of [go.mod](../../../go.mod), 1.27.5 [V-e2e]) | `@v/list`, `@latest`, `.info`, `.mod`, `.zip`, `sumdb/…` | — | credentials only over `https`, from `.netrc` (its `machine` with the port, [above](#client-behaviour-this-page-relies-on)) or `GOAUTH`; the database at the repository `GOSUMDB` names, or through the proxy after `supported`; `GONOSUMDB` for private paths; prefix probes; checks `h1:` against `go.sum`; prints Quader's line of a `401` as `server response` [V-e2e] |
| `curl` | — | `PUT` of a module zip | — |

- Every Go release since 1.13 speaks this protocol and the database's [I]; `GOAUTH` exists since Go 1.24 [I].
- Tools that read a `GOPROXY` (Renovate, Dependabot, `go list -m -versions`) read the same routes [I]; Quader writes nothing beyond the
  protocol.
- Quader ships no wrapper around the go command (PKG-GO-005, Q-GO-17): the go command and `curl` are the plain path.

Acceptance criteria: R-GO-023's e2e set.

### R-GO-018 · Setup snippets and guide
Priority: **P1** · Covers: PKG-GO-004

Status: **Built** (GO-9): [setup.go](../../../internal/formats/go/setup.go), the guide ([guide.go](../../../internal/formats/go/guide.go),
[guide/](../../../internal/formats/go/guide/)), the prefixes of `GONOSUMDB` ([setup_prefixes.go](../../../internal/api/v1/setup_prefixes.go));
unit `TestR_GO_018_*` of `formats/go` and `api/v1`, kit `TestR_GO_001_R_GO_022_Conformance` (check 8); web unit `clients.spec.ts`; renders
`setup-go-local`, `setup-go-remote`, `setup-go-virtual` (GO-11); the line `GOSUMDB` (LO-122, Q-GO-43).

The client setup (R-API-030) gives each client its snippets; the token is read from the environment, never typed into a command, a URL
or `GOPROXY` (Q-GO-17):

| Client | Configure | Install | Publish |
|---|---|---|---|
| `go` | `touch ~/.netrc && chmod 600 ~/.netrc`, `printf 'machine quader.example.com:8443 login quader password %s\n' … "${QUADER_TOKEN}" >>~/.netrc`, then `go env -w GOPROXY=<repo>`, `go env -w GOSUMDB='sum.golang.org <repo>/sumdb/sum.golang.org'` and `go env -w GONOSUMDB=<prefixes>` | `go get <module>@<version>` | R-GO-006's two lines, `git archive` and `curl`, the credential on standard input |

- **The `.netrc` line** names the host with its port where the URL has one: the go command looks a credential up by the URL's host and
  port (`hostport`): go 1.27.5 sent no credential to `localhost:<port>` for a line `machine localhost` and answered the `401`, and sent
  it for `machine localhost:<port>` [V]. A URL without a port gets the bare host. The file is made readable by its owner alone before the
  line is appended.
- **One client.** `curl` is no client of its own: the publish is a snippet of `go`, as Helm's upload by curl is Helm's.
- **`GOSUMDB`** names `sum.golang.org` at the repository's relay (R-GO-014), for every class: the go command checks a module there or
  not at all, never at `sum.golang.org` itself (Q-GO-43). The guide gives the form for a remote of another database (its verifier key
  and `sumdb/<its name>`).

- **`GONOSUMDB`** names the prefixes of the modules the repository's local members hold (the first two elements of each path, such as
  `git.example.com/acme`, at most five, comma-joined, R-API-030); a repository whose locals hold none, or none the reader may read,
  shows the line with the example `git.example.com/acme` marked as the reader's part, and the guide says why it matters. A remote alone
  gets no such line. The virtual's guide adds that a module a local member holds is private to the virtual's database relay
  (R-GO-014) also where a remote member serves its path, so the go command verifies the remote's versions only with it in `GONOSUMDB`.
- **Left out of the plain path**, each with its reason in the guide: credentials in the URL (they stand in `go env` and in logs);
  `GOPRIVATE` (it also sets `GONOPROXY`, which sends those modules past Quader); `,direct` (a module no member holds would come from its
  version control, past Quader's rules and scans); `GOSUMDB=off`; `GOFLAGS=-mod=mod` (it decides whether the go command may change
  `go.mod`, not where modules come from).
- **CI**: the guide's GitLab CI and GitHub Actions lines write the `.netrc` to a file the job owns and point `NETRC` at it.
- A repository open to anonymous readers gets the configure lines without the `.netrc`.
- The guide (R-UI-049) explains the plain path once: one `GOPROXY`, `GOSUMDB` at the repository, `GONOSUMDB` for the organization's own
  modules, a publish by `git archive` and `curl`.

Acceptance criteria:

- Unit (`go`, `TestR_GO_018_…`): every snippet for the three classes, the `GOSUMDB` line among them; no snippet holds the token in a
  URL or an argument; the `GONOSUMDB` line of a virtual over a local of two modules.
- Web unit and the renders `setup-go-*` (R-GO-019).

### R-GO-019 · The screens of a Go repository
Priority: **P1** · Covers: PKG-GO-001

Status: **Built** (GO-9, GO-11): New Go repository's three classes, the preset's checksum database the value in its field and gone with
the class virtual ([repository-create.ts](../../../web/src/app/features/repositories/repository-create.ts) with `presetSettingsOf` and
`withPresetDefaults`, web unit `repository-create.spec.ts`); the version page's block **Module**, the requirements and the retraction's
link ([go-facts.ts](../../../web/src/app/views/packages/go-facts.ts), web unit `go-facts.spec.ts`); a module's other major versions
([package-detail-view.ts](../../../web/src/app/views/packages/package-detail-view.ts), web unit `package-detail.spec.ts`); renders `go-*`,
`new-go-*` and `setup-go-*`; the checksum database's name, unit `TestR_GO_019_TheDetailsNameTheDatabaseOfTheState`. The version's **Download** is the platform's **Files** tab.

By the owner's "simple by default" ([R-UI-067](../api-and-ui.md#r-ui-067--three-kinds-of-user-the-plain-user-the-power-user-and-the-administrator)):

- **New Go repository** offers local, remote and virtual. Local: the key. Remote: the key, **Upstream URL** with
  `https://proxy.golang.org/` in the field and **Go module mirror** as the one-click choice, **Authentication** at None and **Test
  connection** beside the URL, the hint of R-GO-013 under it. Virtual: the key, **Members** and **Deployment target**. **Checksum database**
  (the preset's value in the field), **Private module paths**, periods, mirror, delivery and notes stay in the details.
- **A version's page** shows **Module** (path, version, published, Go version of the `go` line, toolchain), **Requires** (each required
  module and version, indirect ones marked, linked to its page where the repository holds it), the README first where there is one,
  **Checksum database** (the state of R-GO-012, which names the database: `Verified by sum.golang.org`), **Download** of the zip; a retracted version carries the mark and its rationale, a
  deprecated module the banner (R-GO-009). The `h1:` lines stand in the version's details with a copy action, never as a column or a
  title (R-UI-283). A module's page names the module's other major versions the repository holds (`…/v2`, `…/v3`).
- Package lists, the search and the suggestions find modules by path and by the README's title (R-API-062).
- Every view reads again by itself (R-UI-213), every load shows the spinner (R-UI-217), and the page has one scrollbar (R-UI-215).

Acceptance criteria:

- Renders `go-*` (both schemes, 390, 1,024 and 1,440 px): a version with README, twelve requirements and the state `Verified by sum.golang.org`; a retracted
  version; a deprecated module; the three creation flows; the connection test's hint.

## Scanning, exposure, signatures and the Bastion

### R-GO-020 · Advisories, the runtime, dependencies, cleanup, quotas and malware
Priority: **P1** · Covers: quader-only

Status: **Built** (GO-7): the adapter ([vulnerability.go](../../../internal/formats/go/vulnerability.go)) and OSV's `Go` among the
default ecosystems ([vulnerabilities.go](../../../internal/config/vulnerabilities.go)), the dependency rows written in the publish's
transaction and a remote's fill's ([remote_fill.go](../../../internal/formats/go/remote_fill.go)) and read again by the task describe ([formatdata/go/facts.go](../../../internal/formatdata/go/facts.go)), `DependencyRanges`
([dependencies.go](../../../internal/formats/go/dependencies.go)) and `VersionLiner` ([cleanup.go](../../../internal/formats/go/cleanup.go));
unit `TestR_GO_020_AnAdvisoryNamesAModuleByItsPathAndItsVersionsWithoutV`, `TestR_GO_020_TheExtractorReadsTheRequirementsOfAGoMod`,
`TestR_API_086_ARemotesFillWritesTheRowsOfWhoItDependsOn`, kit
`TestR_GO_001_R_GO_022_Conformance` (check 11), integration `TestR_GO_021_AnEndpointServesOnlyTheVersionsItsRuleAdmits/R_GO_020_…`.

- **Advisories** (R-VULN-009): `VulnerabilityAdapter` with the OSV ecosystem `Go`; an advisory's package is the module path as written,
  its versions OSV's without `v`, normalized by adding it; compared by the order of R-GO-004. A name that is no module path (Go's own
  records of `stdlib` and `toolchain`) and a version that is then no canonical version are refused. `vulnerabilities.matching.public_upstreams` gains
  `go: [proxy.golang.org]` as its default, so a remote of the preset is matched with `matchPublicAdvisories: auto`.
- **The runtime** (R-VULN-056): none (Q-GO-19). The `go` line of `go.mod` is the oldest Go that builds the module and every newer Go
  builds it, so no version of a module runs only on a Go whose support ended. The format's row of
  `TestR_VULN_038_EveryFormatDeclaresTheRuntimeItsVersionsNeed` ([runtimes_test.go](../../../internal/formats/all/runtimes_test.go) [V]) is
  `"go": nil` with that reason.
- **Dependencies** (R-API-086): the `require` lines by module path with their version as a minimum, of the kind `indirect` for a line
  marked `// indirect` and `""` for the others; `DependencyRanges` answers `RangeHolds` for a candidate of the same path at that version or
  later, as minimal version selection admits it, `RangeOutside` for an earlier one, `RangeUnknown` where either is no canonical version.
  `replace` and `exclude` of a dependency's `go.mod` change nothing: the go command applies them only in the main module [I].
  A remote's version gets its rows in the fill's commit as a publish's, from the `.mod` that creates it and again from the zip that
  joins it (R-GO-010).
- **Cleanup rules** read the order of R-GO-004; `VersionLiner` gives major, minor and patch of the canonical version and the one line `""`
  of a format whose versions form one line (a major version 2 and up is another module path, `…/v2`, so a rule meets it as another
  package); a pre-release and a pseudo-version count in the numbers of their release, `+incompatible` in its version's; a string that is
  no canonical version has no line. No version is protected by the format. Quotas count a module's `.zip` and `.mod` as every stored file.
- **Malware**: every `.zip` and `.mod` is scanned and gated as every stored file (R-MAL-013; the `.mod` is an ordinary item, Q-GO-25);
  ClamAV reads zip. When the gate holds a file back the answer is `403` in one line of text (R-MAL-016's row, built with GO-3: the
  format's `WriteError`, kit check 17).

Acceptance criteria:

- Unit (`go`): the advisory's names and versions, the kit's ranges and lines (check 11), `DependencyRanges` over a minimum. Unit
  (`formatdata/go`): the extractor reads the requirements of a `go.mod` with a `require` block and an `// indirect`.

### R-GO-021 · Endpoint exposure
Priority: **P1** · Covers: quader-only

Status: **Built** (GO-7): [exposure.go](../../../internal/formats/go/exposure.go), the filter of every list
([filter.go](../../../internal/formats/go/filter.go)); unit `TestR_GO_021_TheRangeGrammarIsGosComparisonsJoinedBySpaces`, kit
`TestR_GO_001_R_GO_022_Conformance` (checks 29 and 35), integration `TestR_GO_021_AnEndpointServesOnlyTheVersionsItsRuleAdmits`.

The format implements `Exposure()` (R-EP-018), so its repositories can be served on an endpoint with `exposure: rules` (Q-GO-20):

| Dimension (R-EP-012) | For Go |
|---|---|
| `packages` | globs over the module path as written |
| `versions` | globs over the canonical version, and `range`: comparisons `>`, `>=`, `<`, `<=`, `=` with a canonical version, joined by single spaces, at most 256 bytes (`>=v1.2.0 <v2.0.0`), the form of Go's version queries |
| `prereleases` | a semantic version pre-release, pseudo-versions included |
| `distTags` | none: Go has no tags |

- Filtered: `@v/list`, `@latest` (chosen among the exposed versions), a canonical `.info`, `.mod` and `.zip` of a hidden version `404`, a
  non-canonical `.info` whose answer is hidden `404`; a module no rule names is `404` on every route. `supported`, `latest` and the tiles
  of `sumdb/…` are decided on the repository, a lookup on its module (R-GO-014, [endpoints.md](../endpoints.md) Q-EP-118). The list goes through the view of the request's documents (`formats.DocumentView`), which also holds a
  remote's delivery rules (R-CUR-003), so `@latest` is never a version the same caller could not download there.

Acceptance criteria:

- Unit (`go`): the range grammar's edges (`>=v1.2.0 <v2.0.0`, `>=1.2.0`, two spaces, 257 bytes); per class, `@v/list` on an endpoint whose
  view admits `v1.0.0` names it alone, in a local repository, a remote's upstream list and a virtual repository's merged list
  (`TestR_GO_021_ALocalListNamesOnlyWhatTheEndpointExposes`, `…ARemote…`, `…AVirtual…`). Integration (`golocal`): an endpoint
  whose rule admits `>=v1.1.0` lists `v1.1.0` and not `v1.0.0`, answers `@latest` with `v1.1.0` and `404` for `v1.0.0.zip`, `.mod` and
  `.info`.

### R-GO-022 · Signatures and the Bastion
Priority: **P1** · Covers: quader-only

Status: **Built** (GO-2, GO-3): the signature adapter ([signatures.go](../../../internal/formats/go/signatures.go)) and the Bastion facts
([bastion.go](../../../internal/formats/go/bastion.go)); kit `TestR_GO_001_R_GO_022_Conformance` (checks 12, 18, 19, 21, 25). The route `sumdb/…`
(GO-5) is `Volatile` and passes through a Bastion as every format's.

- **Signatures** (R-SIG-022): the format declares no kind (Q-GO-18), detects nothing, and the signature gate judges none of its items
  (`GateNone`, R-SIG-063's row). The checksum database is a transparency log of `h1:` hashes, signed by its operator, not by a module's
  author: a checksum Quader checks (R-GO-012), no signature.
- **The receipt attestation** (R-SIG-044's row): `Attests` "every module zip", each under its module path and canonical version; never
  a `.mod`, which Quader writes from the zip. Go is the first format that declares no signature kind and is attested; kit check 18 holds
  such a format to `GateCases` with an attested one.
- **The Bastion** (bastion.md) serves a Go repository by its rules alone: `.zip` and `.mod` are Downloads, immutable, with
  `Content-Length` and a strong `ETag` of their SHA-256; `@v/list`, `@latest` and `.info` are documents with an `ETag` and `304`;
  `sumdb/…` is `Volatile`, passed through to the main installation; a `PUT` is refused `403 read_only` in one line of text without its
  body being read.

Acceptance criteria:

- Kit: checks 12, 18, 19, 21 and 25 over the format's facts and declaration.

## Tests

### R-GO-023 · Test suites and their cost
Priority: **P1** · Covers: quader-only

Status: **Built** (GO-1 to GO-10). Measured on 2026-12-13 [V], each case with its
seconds in the Tests table of [go.md](../../developer/go.md#tests):

| Tier | Package | Seconds |
|---|---|---|
| Unit and kit | `internal/formats/go/...`, `internal/formatdata/go` with `-race -cover`; the kit's `TestR_GO_001_R_GO_022_Conformance` alone | 9.7 package seconds; 0.13 |
| Integration | `golocal`, `goremote`, `govirtual`, each with its installations (under a machine load of 20 to 40 on 20 cores) | about 13, 10 and 7 |
| e2e | the set `go` on the worktree's kind cluster: its go test, the step with the stub's image built ([e2e.md](../../developer/e2e.md#the-go-tests)) | 2.6 to 2.9; 26 to 46 |

GO-9's unit cases (the snippets, the guide, the prefixes) take under 0.01 s each, its 13 web unit cases 1.7 s together, and its
render screens 15 pairs of screen and kind, 182 s of worker time, of which the 8 pairs of the push's budget take 84 s (measured 2026-12-13) [V].

By the owner's rule "Tests stay runnable" ([CLAUDE.md](../../../CLAUDE.md)), each behaviour once, at the cheapest tier that shows it:

| Tier | Cases | Data | Seconds [I] |
|---|---|---|---|
| Unit and kit | paths, versions, the zip rules against x/mod's, `h1:`, `go.mod` facts, the hint, the snippets, the range grammar, the extractor; the kit's checks | strings and zips of a few hundred bytes built in the test | about 5 |
| Integration `golocal` | R-GO-002, R-GO-005 to R-GO-009 (the copy's SQL included), R-GO-021 | zips of 200 to 600 bytes built in the test | about 12 |
| Integration `goremote` | R-GO-010 to R-GO-014 | the counting stub `test/gostub` with modules of one file and a test checksum database of x/mod's `sumdb.TestServer` | about 8 |
| Integration `govirtual` | R-GO-013 (the shadowing check), R-GO-014 (the virtual's relay), R-GO-015, R-GO-016 | the same | about 4 |
| e2e `e2e (go)` | two cases, one per thing the go command does differently (R-GO-017) | the `go` of the runner; two modules of one file; the stub as upstream | the step about 40 s (26 to 46 locally [V]); the leg about 8 runner-minutes |

- **The e2e cases** (Q-GO-22), each with `HOME`, `GOPATH`, `GOMODCACHE` and `GOCACHE` in the test's directory, `GOTOOLCHAIN=local`,
  `GOFLAGS=-modcacherw`, `SSL_CERT_FILE` naming the stack's CA, `GOPROXY` naming the virtual repository over a local and a remote of the
  stub, and `NETRC` a file of the test: (1) `go get` in a new module of a module published to the local (its path in `GONOSUMDB`) and of
  the stub's module, `GOSUMDB` naming the stub's test database at an address the runner cannot reach, so that only the relay can verify;
  the `go.sum` lines equal the hashes Quader recorded; (2) the same without the `.netrc`: the go command fails and prints Quader's line
  of the `401`.
- The set is `go`; it runs on a push only when Go's own files change (an explicit path list in `.github/scripts/e2e-legs.sh`: the word
  rule would take 5,255 of the 6,229 tracked files below `internal/` and `cmd/` [V]), and in the nightly as `format-go`. It loads no client
  image: the go command is on the runner for the build (`actions/setup-go` from `go.mod`,
  [e2e-leg.yml](../../../.github/workflows/e2e-leg.yml) [V]).

## Changes to other pages

Made in this change: the preset's row in R-REPO-062's table ([repositories-and-proxy.md](../repositories-and-proxy.md)); R-SIG-002's row
([signatures.md](../signatures.md)); the page's rows in [spec/README.md](../README.md). Made by the packages that build F6 (the plan's
checklist): R-ARCH-003's tree and R-API-079's row (GO-2; R-ARCH-005's table needs no row: its row of `/api/<id>/…` mounts every
format); R-MAL-016's row, R-SIG-044's and R-SIG-063's rows (GO-3, made); R-REPO-065's probe row, R-REPO-066's preset repository and R-OPS-049's row (GO-6, made); the default of
`vulnerabilities.matching.public_upstreams` and the default ecosystems in R-VULN-003 and R-VULN-009, the formats R-EP-018 names, Go's
rows of R-API-085 and R-API-087 and the formats of the task describe (GO-7, made).

## Deferred

| Catalog ID | Priority | Note |
|---|---|---|
| PKG-GO-009, PKG-GO-011, PKG-GO-012 | P1 | A remote backed by a version control host, GitLab's subgroups included: not offered, by the owner's choice ([Q-GO-9](#q-go-9--a-remote-speaks-only-the-module-proxy-protocol)); a pipeline publishes its tagged versions to a local repository (R-GO-006) (H-3381). |
| PKG-GO-010, PKG-GO-013 | P2 | GitHub and Bitbucket as upstream kinds, after the question above. |
| PKG-GO-015 | P1 | Following `go-import` meta tags: a virtual repository would fetch from any host a module path's owner names; it needs the version control remotes above. |

## Security notes

- **Dependency confusion.** A virtual repository merges module paths; a claim of the local's module keeps every remote away from it
  (R-GO-015, R-REPO-023), and the first publish of a path a remote serves is a `manage` holder's decision (R-REPO-048). A path nobody
  claimed is merged (H-3383).
- **What a remote stores is what the public log holds.** A remote of the preset stores a zip only when its `h1:` is the one
  sum.golang.org's log proves (R-GO-012), so a client that skips the database (`GONOSUMDB=*`, `GOSUMDB=off`, a `go.sum` written through
  Quader) still gets the public bytes.
- **Private paths stay private.** A lookup of a module a local member holds or `privatePaths` names never reaches the database
  (R-GO-014); a remote of another upstream than the preset looks nothing up until it is told to (Q-GO-13).
- **A version never changes** once published (R-GO-007): every `go.sum` that pinned it stays true, and a deleted version cannot come back
  with other files.
- **Credentials stay out of URLs**: the setup writes `.netrc`, which the go command sends only over `https` [V-doc].

## Decisions

Each question below was decided by the development agent from the listed options; the choices stand until the owner objects.

### Q-GO-1 · A format of its own at `/api/go/`, its package clause `gomod`

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

Context: `TestR_ARCH_010_EveryFormatPackageIsRegistered` requires the directory `internal/formats/<id>`
([checklist_test.go](../../../internal/formats/all/checklist_test.go) [V]); `go` is a keyword and no package clause; files of shared
packages named after a format start its e2e leg by the word rule of `e2e-legs.sh` ([e2e-legs.sh](../../../.github/scripts/e2e-legs.sh) [V]).

| Option | For | Against |
|---|---|---|
| (a) ID `go`, directories `internal/formats/go` and `internal/formatdata/go`, package clause `gomod`; a shared package's file for the format carries the word `gomod` (`wire_gomod_remote.go`, `<n>_gomod.sql`), which the leg's list matches (chosen) | The ID users write in `/api/go/`; the directory the test requires; one word, matched by no other tracked file [V], for every file that is the format's | Imports name an alias; a package clause that differs from its directory |
| (b) ID `gomod` | No alias | `/api/gomod/` is a name nobody types; the catalog and the clients say Go |
| (c) ID `go`, files named `go` in shared packages | The usual rule | The word `go` matches every `.go` file |

**Choice:** (a). **Applied in the spec:** R-GO-001, R-GO-023.

### Q-GO-2 · A module path is the identity as written; the storage path is its case-encoded form

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The path as written names the package; URLs and storage carry `module.EscapePath`'s form; a local refuses a path that differs from a held one only by case, a remote stores both (chosen) | Go's own identity; no two files collide on a case-insensitive store; the upstream's two spellings stay apart | Two rules of case, one per class |
| (b) Fold paths to lower case | One spelling | Two modules of Go become one; the go command asks the encoded form and would get the other module |
| (c) Allow case confusion in a local | No rule | Two modules one person reads as one, published by mistake |

**Choice:** (a). **Applied in the spec:** R-GO-003.

### Q-GO-3 · Modules are read with golang.org/x/mod, its zip rules over Quader's bounded reader

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

Context: `golang.org/x/mod` was in [go.mod](../../../go.mod) as an indirect requirement only [V]; it stands there at v0.44.0 today. Its
package `zip` imports `os/exec`, which only the image analyser's runner may import (R-VULN-036, `CheckProcesses` of
[processes.go](../../../internal/archtest/processes.go) [V]).

| Option | For | Against |
|---|---|---|
| (a) `module`, `semver`, `modfile`, `sumdb`, `sumdb/note`, `sumdb/tlog` and `sumdb/dirhash` imported directly, one version in `go.mod`; the zip rules and omissions written over `internal/formats/untrusted`'s zip reader and tested against `zip.CheckZip` and `zip.CreateFromDir` (chosen) | The go command's own rules for paths, versions, `go.mod`, hashes and the log; no process in the product; the bounds of every other untrusted archive | A few hundred lines of zip rules to keep equal to x/mod's, held by the tests |
| (b) `zip` imported too | No rules of our own | `os/exec` in a format's imports, against R-VULN-036's check |
| (c) Our own parsers throughout | No dependency | Paths, versions, `go.mod` and the log's proofs rewritten, each a place to differ from Go |

**Choice:** (a). **Applied in the spec:** R-GO-003 to R-GO-005, R-GO-012.

### Q-GO-4 · A version is published by `PUT` of its module zip; `.mod` and `.info` are derived

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

Context: the go command has no publish; the catalog's companion client "packs the module from the project root and uploads it"
(PKG-GO-006), with the upload unspecified.

| Option | For | Against |
|---|---|---|
| (a) `PUT <repo>/<emodule>/@v/<version>.zip` of a module zip, which `git archive --prefix` writes; the files the go command leaves out of a module zip (another module's folder, vendored packages) left out, the zip then written anew; `.mod` from the zip, `.info` from the publish (chosen) | One request at the path the version is read from; the go command zips a tag with the same `git archive` [V-doc] `zip.CreateFromVCS`, so a published version has the `h1:` that `go mod download` computes from the tag; a repository of several modules needs no flag | The omission rules kept equal to x/mod's, held by a test against `CreateFromDir`; a zip with such files is stored in other bytes than it came |
| (b) The same, but such a zip refused | Stored bytes are the uploaded bytes | Every repository with a tools module or a vendor folder needs exclusions in its pipeline |
| (c) Three uploads, `.zip`, `.mod`, `.info` | Mirrors the read routes | A `.mod` that differs from the zip's `go.mod` breaks every consumer; three requests to make one version |
| (d) Any archive of the folder, Quader adds the prefix | No prefix to know | The module path and version read from elsewhere than the request; a second form of input |

**Choice:** (a). **Applied in the spec:** R-GO-002, R-GO-005, R-GO-006.

### Q-GO-5 · A version once; the same files again answer `200`; a tombstone keeps the hashes

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) A second publish with the same `h1:` hashes `200`, other files `409` for every caller; after a delete the same files may return (chosen) | `go.sum` pins the hashes, not the zip's bytes, so a re-zipped retry is the same version; a pipeline's retry succeeds | A repeat that changes nothing still answers success |
| (b) Every second publish `409` | Simplest | A retried pipeline fails on a version it published |
| (c) `overwrite` replaces | The platform's action | Every consumer's `go.sum` breaks |

**Choice:** (a). **Applied in the spec:** R-GO-007.

### Q-GO-6 · Pseudo-versions are taken and served, never listed; `@latest` follows the go command's choice

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) A local takes pseudo-versions; `@v/list` lists releases and pre-releases; `@latest` is the highest release, else pre-release, else pseudo-version (chosen) | The protocol's rule for the list; a pipeline can publish a commit's build; the go command reaches `@latest` only with an empty list [V-doc] | A pseudo-version is found only by its name |
| (b) Refuse pseudo-versions | Only tags | A module used at a commit cannot be published |
| (c) List them | Visible to tools | Against the protocol; the go command drops them anyway |

**Choice:** (a). **Applied in the spec:** R-GO-004, R-GO-008.

### Q-GO-7 · `+incompatible` only for a zip without `go.mod`

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `+incompatible` with a path without a suffix, a major version of 2 or more and no `go.mod` in the zip (chosen) | The go command refuses such a version whose module has a `go.mod` [I]; a stored version it refuses is a trap | A check beyond `module.Check` |
| (b) What `module.Check` accepts | One check | Versions the go command refuses would be published |

**Choice:** (a). **Applied in the spec:** R-GO-004.

### Q-GO-8 · Errors are one line of `text/plain`; an absent module is `404`

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `text/plain; charset=utf-8`, one line, `catalog.ShapeText`; an absent module or version `404` (chosen) | The go command prints such a body [V-doc]; `404` lets a `,` list move on; the shape PyPI uses [V] | — |
| (b) Problem details | The platform's default | The go command prints no JSON body |

**Choice:** (a). **Applied in the spec:** R-GO-002.

### Q-GO-9 · A remote speaks only the module proxy protocol

Status: **Decided by the owner on 2026-12-13**: "(a) CI publiziert", of the three ways shown for modules that live only in GitLab
(a pipeline publishes each tag to a local repository; a GitLab remote, about 6 builder-days; remotes of any forge through `go-import`,
10 or more). The options below are the development agent's, which the owner's answer confirms.

Context: FULL.md's F6 names "remote (proxy.golang.org)"; the catalog's upstream kinds include five version control hosts
(PKG-GO-007, PKG-GO-009 to PKG-GO-013).

| Option | For | Against |
|---|---|---|
| (a) Upstreams of the module proxy protocol only; the version control kinds deferred to the owner's question (chosen) | F6's scope; one fetch path whose zips the public log can check; no clone, no process, no host's API | A team's modules in GitLab reach Quader by a publish, not by themselves |
| (b) GitLab too, now | The owner's own forge | The question of go-plan.md: about six builder-days and a zip Quader builds whose hashes no database can check |

**Choice:** (a). **Applied in the spec:** R-GO-010; the Deferred table.

### Q-GO-10 · A list is fresh for 600 s and an absence is remembered 600 s

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `600` and `600` (chosen) | The catalog's shorter negative period for Go (PKG-GO-016); prefix probes stay cheap; a version asked by its name is fetched at once, as `.info` of a canonical version is no list | A new release is in `@latest` up to ten minutes later than at proxy.golang.org (`max-age=60` [V-live]) |
| (b) `60` and `60`, as proxy.golang.org | Fresh | Ten times the upstream requests for every list and probe |
| (c) The platform's `1800` for absences | One default | A module published upstream stays absent for half an hour after a miss |

**Choice:** (a). **Applied in the spec:** R-GO-001, R-GO-011.

### Q-GO-11 · One preset, proxy.golang.org, with sum.golang.org as its second host

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `golang`, "Go module mirror", `https://proxy.golang.org/`, `extraHosts: sum.golang.org` without credential, `checksumDatabase: sum.golang.org` (chosen) | Go's default `GOPROXY` and `GOSUMDB`; the mirror holds every public module | One choice in the row of one-click choices |
| (b) Also goproxy.io and goproxy.cn | Choices for regions that cannot reach Google | Third parties' mirrors as a default suggestion; a URL is typed as easily |

**Choice:** (a). **Applied in the spec:** R-GO-013; R-REPO-062's table.

### Q-GO-12 · Quader checks a remote's `.zip` and `.mod` against the checksum database

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

Context: R-REPO-041 makes `verify-if-available` the default and has the format supply the digests its upstream announces
([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-041); the owner chose that Quader verifies PyPI's attestations
([pypi.md](pypi.md) Q-PYPI-38). Go announces a version's `h1:` hashes in sum.golang.org's log, not in the proxy's answers.

| Option | For | Against |
|---|---|---|
| (a) The lookup in `BeforeArtifact`, the comparison in a `FillInspector`, with x/mod's `sumdb.Client` over the remote's client; the tree head in a row, tiles per replica (chosen) | R-REPO-041 as for every format; what is stored and scanned is what the public log holds, for clients that skip the database too; no platform change: `Query`, `BeforeArtifact`, `FillInspector` and the data port exist [V] | About 2.5 builder-days; a lookup per new version; a zip spooled whole before it is served |
| (b) No check: clients verify | Nothing to build | A client with `GOSUMDB=off`, or a `go.sum` written through Quader, takes what the upstream sent; Quader stores and scans unproven bytes |
| (c) Check the lookup's signed note, not the proofs | Fewer requests | A record outside the signed tree would pass |

**Choice:** (a). The policies map as R-REPO-041 says: `require` refuses a module the database lacks; `ignore` and `pass-through` look
nothing up. A database that cannot be reached refuses the fill. **Applied in the spec:** R-GO-012.

### Q-GO-13 · The preset's remote looks up sum.golang.org; a remote of another upstream looks up nothing until told

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

Context: a lookup sends the module path to the database's operator, which fetches an unknown module from its origin; the go command keeps
private paths from the database with `GONOSUMDB` [V-doc].

| Option | For | Against |
|---|---|---|
| (a) `checksumDatabase` comes with the preset; another URL starts with none; `privatePaths` excludes paths (chosen) | proxy.golang.org serves only public modules, so its remote reveals nothing; a company's proxy may serve private ones, whose paths would go to Google | A remote of another public mirror checks nothing until its database is set |
| (b) `sum.golang.org` for every remote | Every remote checked | A remote of a private proxy sends every private path to Google |
| (c) No database for any remote | No leak | The preset's remote stores unproven bytes |

**Choice:** (a). **Applied in the spec:** R-GO-012, R-GO-013.

### Q-GO-14 · Quader relays the checksum database to its clients

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

Context: proxy.golang.org answers `404` to `sumdb/sum.golang.org/supported` [V-live], so a client that has only Quader cannot verify a
public module; the catalog's PKG-GO-014 is P1.

| Option | For | Against |
|---|---|---|
| (a) `supported` `200` where a remote relays the database and the caller may fill it; the other paths as `Volatile` queries through that remote, kept per replica; a private path's lookup refused (chosen) | A client without internet verifies; the client checks every proof, so the relay cannot forge; the remote's egress rules, circuit and metrics apply; private paths never leave | A client committed to the relay fails verification of new modules while the relay cannot reach the database |
| (b) `supported` `404` everywhere | Nothing to build | Clients without internet must switch verification off |
| (c) A system-wide relay, as the catalog says | One setting | A second egress path outside a remote's rules and credentials |

**Choice:** (a). **Applied in the spec:** R-GO-002, R-GO-014.

### Q-GO-15 · A remote answers clients directly, as every format's remote

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

Context: the catalog's PKG-GO-003 has clients reach a remote only through a virtual repository.

| Option | For | Against |
|---|---|---|
| (a) Every class answers the protocol; the setup and the guide recommend the virtual repository (chosen) | One rule for all formats; a remote's own URL is a working `GOPROXY` for a team that needs only public modules | — |
| (b) A remote answers `404` to clients | The catalog's rule | A remote that works for a mirror pass and the virtual but not for its own URL |

**Choice:** (a). **Applied in the spec:** R-GO-015.

### Q-GO-16 · A virtual merges lists; a version comes from the first member that has it

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The union of the lists after claims; each version from the first member in the resolution order (chosen) | The go command picks among all versions; claims keep public versions off a local module's path; the core's merge [V] | A path nobody claimed takes versions from every member (H-3383) |
| (b) The first member's list alone | No merge | A module whose versions are split between a local and a remote loses one part |

**Choice:** (a). **Applied in the spec:** R-GO-015.

### Q-GO-17 · The setup writes `.netrc`, `GOPROXY` and `GONOSUMDB`, nothing else

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `.netrc` from `$QUADER_TOKEN`, `go env -w GOPROXY=<repo>`, `go env -w GONOSUMDB=<prefixes>`; no wrapper, no `GOPRIVATE`, no `,direct`, no `GOFLAGS=-mod=mod` (chosen) | The token never in a URL or `go env`'s output; `GONOSUMDB` keeps private paths from the database without sending them past Quader; every module through Quader | Two settings and a file for the user |
| (b) The token in `GOPROXY`, as the catalog recommends | One line | The token in `go env`, shell history and CI logs |
| (c) `GOPRIVATE` | One familiar setting | It sets `GONOPROXY`, so the private modules never ask Quader [V-doc] |

**Choice:** (a). **Applied in the spec:** R-GO-017, R-GO-018. **Revised on 2026-12-15** by
[Q-GO-43](#q-go-43--the-setup-names-the-checksum-database-at-the-repository): the setup writes `GOSUMDB` too.

### Q-GO-18 · The format declares no signature

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) None: the checksum database is a log of hashes signed by its operator, no publisher's signature (chosen) | R-SIG-002 names what an ecosystem knows as a signature; Go knows none of a module; the log's check is R-GO-012's | — |
| (b) The log's note as a signature of the registry | Something to show | A signed tree head signs the log, not a module, and no client reads it per module |

**Choice:** (a). **Applied in the spec:** R-GO-022; R-SIG-002's row.

### Q-GO-19 · The format declares no runtime

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) None: the `go` line is a minimum every newer Go meets (chosen) | No version runs only on an ended Go | — |
| (b) Judge the `go` line against Go's support | A grade | Every module of `go 1.16` would grade as ended, though Go 1.27 builds it |

**Choice:** (a). **Applied in the spec:** R-GO-020.

### Q-GO-20 · Exposure by module path, version and a range of Go's comparisons

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `ExposureAdapter` with packages, versions and a range of comparisons joined by spaces, OCI's grammar with Go's versions (chosen) | Go's own query form (`<v1.2.3`); one grammar Quader has [V] (oci.md R-OCI-057); a Go repository can serve customers | A grammar Go writes one comparison at a time |
| (b) Not exposable | Nothing to build | A Go repository could never be served on an endpoint with rules |

**Choice:** (a). **Applied in the spec:** R-GO-021.

### Q-GO-21 · No deprecation or yank of Quader's own; Go's are shown

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) No `Deprecator`, no `Yanker`; `retract` and `// Deprecated:` of the newest `go.mod` shown (chosen) | The go command reads only `go.mod`; a mark of Quader's own would reach no client | A user cannot mark a version deprecated in Quader |
| (b) A deprecation of Quader's own | One feature in all formats | Shown on screens, ignored by every build |

**Choice:** (a). **Applied in the spec:** R-GO-009.

### Q-GO-22 · One e2e set of two cases on the runner's go command

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The set `go`: one case through a virtual over a local and a remote with the relay, one of the anonymous `401`; the go command of the runner (chosen) | What only the go command shows (its encoding, `.netrc`, the relay, its `go.sum`) in two cases; no client image | One Go version tested, the toolchain's pin |
| (b) A case per class, as FULL.md lists | Each class by the client | The classes are the integration areas'; three cases where one shows the client's differences |
| (c) A client image of several Go versions | Old clients tested | An image to build and load for a protocol that has not changed since 1.13 |

**Choice:** (a). **Applied in the spec:** R-GO-023.

### Q-GO-23 · A published zip is stored as the go command's zip of its files, without folder entries

Status: **Decided by the development agent** on 2026-12-13 while building GO-1 — selected from the options below; it stands until the
owner objects.

Context: `git archive --format=zip --prefix=…` writes an entry for the prefix and for every folder before its files [V, run on
2026-12-13]; `dirhash.HashZip`, by which the go command hashes a zip it downloads, hashes every entry, a folder's included, and the zip
the go command writes of a tree holds files only [V-doc] x/mod `sumdb/dirhash`, `zip.Create`. Q-GO-4 writes a zip anew only when a file
is left out.

```mermaid
flowchart LR
  A["git archive zip<br/>prefix/, a/, a/b.go, go.mod"] --> R["modzip.Read: the rules,<br/>the files kept"]
  R --> H["h1: over a/b.go, go.mod"]
  R --> W["WriteZip: files only"]
  W --> S["stored zip; dirhash.HashZip = the same h1:"]
```

| Option | For | Against |
|---|---|---|
| (a) The zip is written anew, files only, when it holds a folder entry or a file left out; its `h1:` is that of the kept files (chosen) | The `h1:` Quader records is the one `go mod download` computes of the same tag and the one every client computes of the zip it gets; one tree zipped with or without folders is one version (R-GO-007) | Almost every publish from `git archive` is stored in other bytes than it came |
| (b) Folder entries kept, the `h1:` over every entry | The stored bytes are the uploaded bytes when nothing is left out | One tree has two `h1:` hashes; a version published from `git archive` disagrees with the go command's zip of the tag, and a pipeline that changes its zip tool meets R-GO-007's `409` |
| (c) Every zip written anew | One path | The go command's own zip and every fill deflated again for nothing; a fill must keep the upstream's bytes for the checksum database (R-GO-012) |

**Choice:** (a). **Applied in the spec:** R-GO-005 (the rewrite of Q-GO-4 extends to a folder's entry).

### Q-GO-24 · A module zip's hash pass is a streaming pass with the format's own declared bounds

Status: **Decided by the development agent** on 2026-12-13 while building GO-1, revised on 2026-12-13 after GO-4's measurement — it
stands until the owner objects. Its bound of 10,000 entries is replaced by 200,000 (Q-GO-350), its ratio of 1,000:1 by 1,032:1 (Q-GO-780).

Context: R-ARCH-028's limits bind what is read into memory; a format may add a streaming pass with finite limits of its own, declared
on its spec page. The `h1:` pass over a module zip keeps nothing of what it inflates; what it reads into memory (`go.mod`, the README's
cut) stays within R-ARCH-028's defaults [V]. The go command bounds a zip's declared sizes (500 MiB) and has no bound of entries or of a
ratio [V-doc] x/mod `zip`. GO-4 read the zips of 39 popular modules from proxy.golang.org once on 2026-12-13 [V-live]: under the
defaults (100:1 plus 128 KiB), klauspost/compress v1.20.2 is refused for `xpress/xpress_data_test.go` (7,766 bytes deflated to
946,933, 121.9:1); the other 38 pass, the highest ratio of a file 799.2:1 (a small one, within the allowance) and of a larger one
93.1:1 (docker v24.0.7+incompatible); the most entries 5,293 (aws-sdk-go v1.49.0, 306 MB inflated), and k8s.io/kubernetes v1.37.4
holds 9,122.

| Option | For | Against |
|---|---|---|
| (a) R-ARCH-028's defaults as they stand: at most 10,000 entries, a file past 100:1 plus 128 KiB refused before it inflates | One set of bounds for every archive Quader reads | klauspost/compress, a dependency of much of Go's ecosystem, is refused at a publish and at a remote's fill |
| (b) The hash pass is a streaming pass of R-ARCH-028 with the format's own declared bounds (`NewZipDeclared`): at most 10,000 entries, folders counted; the declared sizes of all files at most 500 MiB, checked before a byte is inflated; a file's declared ratio at most 1,000:1 plus 128 KiB (chosen) | Every measured module passes, k8s.io/kubernetes with a margin of 878 entries; a zip bomb still costs at most 500 MiB inflated, streamed into a hash, and a file that inflates past its declaration is refused | A `git archive` zip of close to 10,000 files and their folders is refused where the go command's zip of the tree would pass |

**Choice:** (b). **Applied in the spec:** R-GO-005.

### Q-GO-25 · A version's `.mod` is an ordinary item, and a delete of it alone is refused

Status: **Decided by the development agent** on 2026-12-13 while building GO-3 — selected from the options below; it stands until the
owner objects.

Context: GO-2 committed the `.mod` as a generated companion of the zip. A delete of a folder refuses the whole subtree with
`409 generated_item` when it holds an item Quader generated ([storage.md](../storage.md) R-STOR-018 [V]), so a module's folder could not be
deleted (measured in `golocal` on 2026-12-13). PyPI met the same with a wheel's core metadata and chose (a)
([Q-PYPI-27](pypi.md#q-pypi-27--a-wheels-core-metadata-is-an-ordinary-item-and-a-delete-of-it-alone-is-refused)); a decision at one
format holds for every format.

| Option | For | Against |
|---|---|---|
| (a) The `.mod` is an ordinary item; `OnCommit` refuses every write of it but the publish's, `OnItemsRemoved` a delete of it without its zip (chosen) | A module's folder is deleted in one request; the zip's delete still takes it (R-GO-009); a raw write of it is still refused | The malware gate and the signing job see it as an item: it is scanned and gated (R-MAL-016's row), and attested by no one (R-SIG-044) |
| (b) Generated, as NuGet's `.nuspec` was until Q-NUGET-185 | The platform's mark of what Quader wrote | A module can be deleted only version by version, by its zips |
| (c) The platform's folder delete skips generated items whose source goes with them | Right for NuGet too | A change of the storage contract for every format, outside F6's packages |

**Choice:** (a). **Applied in the spec:** R-GO-009, R-GO-020.

### Q-GO-27 · A remote keeps a canonical `.info` as a document of the metadata period

Status: **Decided by the development agent** on 2026-12-13 while building GO-4 — selected from the options below; it stands until the
owner objects.

Context: R-GO-010 named a canonical `.info` an item, never fetched again. The route `go.info.get` is of the kind `Metadata` for every class
(R-GO-002), and the kit refuses a `Metadata` route whose path classifies as content (`formattest`, the route rule [V]).

| Option | For | Against |
|---|---|---|
| (a) A document of the metadata period: kept `600` s, revalidated after it, served stale while the upstream fails (chosen) | The route keeps one kind; no item, no scan and no download for a few bytes of JSON; the engine's collapsing, negative cache and circuit act on it as on the list | One upstream request per version and 600 s while it is asked |
| (b) An item, as R-GO-010 said | Never asked again | The route's kind becomes `Download` for every class: each `.info` the go command reads is a download, scanned and gated |
| (c) Derived from the stored zip | No upstream request | The zip holds no commit time; the `Time` would be Quader's fetch time, not the version's |

**Choice:** (a). **Applied in the spec:** R-GO-010, R-GO-011.

### Q-GO-28 · A held-back version's files answer the platform's `403`, not `404`

Status: **Decided by the development agent** on 2026-12-13 while building GO-4 — selected from the options below; it stands until the
owner objects.

Context: R-GO-011 said a held-back version's files answer `404`. The remote engine refuses a document or file the delivery rules hold back
with `403 not_allowed_in_repository` before the upstream is asked, for every format (remote-curation.md R-CUR-003 [V]), and the kit's
delivery check expects that refusal. The go command moves on to the next entry of a `GOPROXY` list joined by `,` only on `404` and `410`
[V-doc].

| Option | For | Against |
|---|---|---|
| (a) The platform's `403 not_allowed_in_repository` (chosen) | A rule cannot be bypassed by a `GOPROXY` of `<quader>,direct`; one refusal for every format; the go command prints the line that names the rule | A build that lists Quader before another proxy stops at a held-back version |
| (b) `404` as R-GO-011 said | The go command moves on | Moving on is the rule's bypass; a format's own answer beside the engine's refusal |

**Choice:** (a). **Applied in the spec:** R-GO-011.

### Q-GO-29 · A retraction is the version's yank with its rationale, a module's deprecation the package's

Status: **Decided by the development agent** on 2026-12-13 while building GO-7 — selected from the options below; it stands until the
owner objects.

Context: Q-GO-21 shows Go's own marks and keeps Quader's away; the platform carries two marks every screen and list already shows, a
deprecation (`scope` `version` or `package`) and a yank with a reason (R-API-085), and the package list filters by the first.

| Option | For | Against |
|---|---|---|
| (a) A retracted version is `yanked` with the rationale; the `Deprecated:` text is the module's deprecation of `scope: package` (chosen) | What the go command does with a retracted version is PEP 592's yank: kept, served, chosen only when named; every list, badge and the filter show them without a screen of Go's own | The operations of R-API-085 that set them answer `409` for Go, as for every format without `Deprecator` and `Yanker` |
| (b) Both only in the version's metadata | No platform member | The lists, the filter and the version switch show nothing; GO-9 would draw marks of its own |
| (c) A state "retracted" of the platform | Go's own word | A change of the format contract and of every screen for one format, outside F6's packages |

**Choice:** (a). **Applied in the spec:** R-GO-009, [api-and-ui.md](../api-and-ui.md) R-API-085.

### Q-GO-31 · `supported` is answered by a query of the database's head that no cache answers

Status: **Decided by the development agent** on 2026-12-13 while building GO-5 — selected from the options below; it stands until the
owner objects.

Context: Q-GO-14 answers `supported` `200` only to a caller who may fill the remote, decided without an audit event. The go command, once
told `200`, sends every request of the database to the relay and fails where the relay answers `404` [V-doc]; a caller who may not fill is
served the relay's cache alone, so it must hear `404`. The format reaches the populate check only through the engine's fetches and queries;
`Host.PathsAllowed`, which the plan named, decides the read action without the endpoint's `cache_fill`, the repository's `cacheFillAction`
or the request's mode [V].

| Option | For | Against |
|---|---|---|
| (a) A `Query` of `sumdb/<name>/latest` with no cache period: the engine's populate check answers `ErrOffline` to a caller who may not fill, without a request, and sends the request for one who may (chosen) | The contract as it is; the question is the engine's own, with the endpoint, `cacheFillAction` and the mode; a database that does not answer is refused at once, not later | One request of the database per `supported`, which the go command asks once per process |
| (b) `RemoteFetcher.MayFill`, the populate question in the format contract | No request | A change of the frozen contract, which needs an ADR of its own (R-ARCH-025) |
| (c) `Host.PathsAllowed` with the read action | No request, no change | `200` to a reader the remote may not fill for, whose next lookup fails the go command |

**Choice:** (a). **Applied in the spec:** R-GO-014. **Revised on 2026-12-15** by
[Q-GO-44](#q-go-44--supported-is-refused-with-403-never-404): the refusal is `403`, no longer `404`.

### Q-GO-32 · `require` is the Go format's own; the engine leaves it to the checksum database

Status: **Decided by the development agent** on 2026-12-13 while building GO-5 — selected from the options below; it stands until the
owner objects.

Context: Q-GO-12 maps `require` to "refuses a module the database lacks". The engine refuses, under `require`, every artifact without an
announced SHA-256 or stronger before it fetches (R-REPO-041) [V]; a Go upstream announces none, and an `h1:` hash is no digest of the bytes,
so a Go remote with `require` refused every module.

| Option | For | Against |
|---|---|---|
| (a) A catalog fact `ChecksumFormatChecked`: the engine leaves `require` to a format whose fill check binds every artifact to digests it records; Go refuses a module the database lacks, and every module but a private one where no database is set (chosen) | `require` means what Q-GO-12 says; opt-in per format; the format's gate already refuses | A platform change of one field, one flag and one condition; an addition to the frozen format contract |
| (b) `ChecksumRequireUnsupported`, as Hugging Face's Q-HF-34: `require` is refused when a remote is written | No platform change | A remote cannot refuse modules the public log does not hold, the strict mode the policy exists for |

**Choice:** (a), recorded as [ADR-471](../../decisions.md#adr-471--the-catalog-says-which-formats-enforce-the-checksum-policy-require-themselves). The field is an addition to the format contract, as `ChecksumAlwaysVerified` was: its zero value is the earlier
behaviour, no other format sets it, `ContractVersion` stays 24 and the surface file
[contract.txt](../../../internal/formats/testdata/contract.txt) carries the line. **Applied in the spec:** R-GO-012,
[repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-041.

### Q-GO-35 · A virtual's relay refuses a module any member keeps private, whatever the caller reads

Status: **Decided by the development agent** on 2026-12-13 while building GO-8 — selected from the options below; it stands until the
owner objects.

Context: R-GO-014 keeps a lookup of a local member's module from the database. The core's plan of a request leaves out a member the caller
may not read [V], so a check over the plan would let a caller who reads only the remote member send the local module's path to the
database.

| Option | For | Against |
|---|---|---|
| (a) Every active member: a local member that holds a version of the module, or a claim that keeps it from the relaying member, makes it private (chosen) | The path never leaves, whoever asks; one read of the version rows per local member | A caller learns that some member holds the path; the same `404` line names no member |
| (b) Only the members of the caller's plan | The caller learns nothing of a member it may not read | A reader of the remote member alone sends every internal path to the database |

**Choice:** (a). **Applied in the spec:** R-GO-014.

### Q-GO-36 · A list a remote member knows answers `200`, empty or not

Status: **Decided by the development agent** on 2026-12-13 while building GO-8 — selected from the options below; it stands until the
owner objects.

Context: the go command reads `404` on `@v/list` as "no such module" and stops; an empty `200` makes it ask `@latest` [V-doc]. A module
of pseudo-versions alone lists nothing at its upstream.

| Option | For | Against |
|---|---|---|
| (a) `200` with an empty body where a remote member's stored list answered, `404` where no member knows the module (chosen) | An untagged module resolves through the virtual as through its remote; a prefix probe still ends in `404` | The merged document carries one flag besides the versions |
| (b) `404` whenever nothing is listed | One rule | An untagged module cannot be fetched through the virtual |

**Choice:** (a). **Applied in the spec:** R-GO-015.

### Q-GO-37 · The publish by curl is a snippet of the client `go`, not a client of its own

Status: **Decided by the development agent** on 2026-12-13 while building GO-9 — selected from the options below; it stands until the
owner objects.

Context: R-GO-018's table named `curl` a client beside `go`, with a publish alone. A client of the format list is a tab of **Set up
client**, and Helm's upload by curl is a snippet of the client Helm (R-HELM-020).

| Option | For | Against |
|---|---|---|
| (a) The publish (`git archive`, `curl`) is the publish snippet of `go` (chosen) | One tab with the whole path: the token, `GOPROXY`, `GONOSUMDB`, the get and the publish to the same host; Helm's shape | The tab's name says Go while the publish runs git and curl |
| (b) A client `curl` with the publish alone | The table as written | A second tab of one command, opened only to publish; a reader of the first tab never learns how a module gets in |

**Choice:** (a). **Applied in the spec:** R-GO-001's descriptor, R-GO-018.

### Q-GO-38 · The screen's upload reads the module and the version from the zip

Status: **Decided by the development agent** on 2026-12-13 while building GO-9 — selected from the options below; it stands until the
owner objects.

Context: R-GO-006 had the screen's upload take a zip and the version. A module zip names both in the folder of every entry,
`<module>@<version>/`, which the server checks the path against.

| Option | For | Against |
|---|---|---|
| (a) The browser reads the first entry's folder and puts the zip at its path; a zip it cannot read goes to `module.zip`, whose `400` names the path, once more (chosen) | No field to fill: the plain path is one file; a version typed apart from the zip cannot disagree with it | The browser reads the zip's first header; a zip whose first entry has another folder costs one refused request |
| (b) A field for the version | The sentence as written | A field the reader can get wrong, refused by the server with `400`; the module path would still come from the zip |

**Choice:** (a). **Applied in the spec:** R-GO-006.

### Q-GO-39 · The hint to GONOSUMDB reaches only a caller who may read the module

Status: **Decided by the development agent** on 2026-12-13 while building FU-7 — selected from the options below; it stands until the
owner objects.

Context: Q-GO-35 refuses a lookup of a module any member keeps private, whoever asks, and the refusal's line named the module as private.
A caller who reads the remote member and not the local one learned that the local member holds the path, against the one answer of a
missing or hidden resource (R-AUTHZ-016).

| Option | For | Against |
|---|---|---|
| (a) The hint for a caller who may read the module in a local member that holds it, or in any local member where none holds it (a claim or a pattern alone); every other caller reads `errs.NotFoundBecause` (chosen) | A refusal tells a reader what to do and nobody else that a module exists; a claim of the virtual's own namespace still helps its readers | One read of the version rows and of the read scope per local member, on a refusal only |
| (b) No hint for anyone | One answer | A reader of the module gets no reason why the go command reports it missing |
| (c) The hint for a caller who may read every member | Simple | A caller who reads the holding member alone loses the hint; the rule is about the module, not the repository |

**Choice:** (a). **Applied in the spec:** R-GO-014.

### Q-GO-40 · A copied version is decided as a publish of the same hashes, and its row is copied

Status: **Decided by the development agent** on 2026-12-14 — selected from the options below; it stands until the owner objects. Built
(package M8-8).

Context: R-STOR-019 has the target's format decide a copied version as a publish of the same bytes without reading a byte (storage.md
Q-STOR-741). A publish decides a version by its two `h1:` hashes (R-GO-007) and stores them with the `go.mod` facts and the README in
`gomod_versions` [V, `commitZip` of [hooks.go](../../../internal/formats/go/hooks.go)]. A remote stores the `.mod` and the `.zip` as a
client fetches each; the go command fetches a version's `.mod` alone to resolve the module graph [V-doc, Go Modules Reference].

| Option | For | Against |
|---|---|---|
| (a) The copier runs the publish's checks with the source row's hashes and copies the row by SQL (`GomodCopyVersion`); a version is copied with both files, else `go_not_cached` (chosen) | No byte read; the same version once, tombstones and case by the publish's code; the target serves what the source served | A remote's version whose `.zip` no client fetched is copied only after a download through the remote |
| (b) Read the zip again and run the publish's pass | The zip checked again | Reads every byte, which R-STOR-019 rules out |
| (c) Copy what the source holds, a `.mod` alone included | Nothing refused | A version without a zip in a local repository, which a publish cannot make and `@v/list` would list |

**Choice:** (a). `.info` names the target's time: the source's would say the version arrived before the repository held it. A move leaves
the source a tombstone, as any permanent removal. **Applied in the spec:** R-GO-009.

### Q-GO-41 · A copied version carries no checksum database record, and the target relays none

Status: **Decided by the development agent** on 2026-12-14 — selected from the options below; it stands until the owner objects. Built
(package M8-8).

Context: a remote records what the checksum database answered for each version it stored (R-GO-012, `gomod_sumdb_records`, migration
00258); a local repository answers every `sumdb/…` path `404` (R-GO-014), and a virtual's relay refuses a module any local member holds
(Q-GO-35). A copy's bytes are the source's, so the database's line for the version names the target's files too.

| Option | For | Against |
|---|---|---|
| (a) The target answers as every local repository: no record copied, `sumdb/…` `404`; the go command checks the database itself, or the path is in `GONOSUMDB` (chosen) | One rule for a local repository; the client verifies what it always verified, against the same hashes | Through a virtual over the target, the copied public module counts as private (H-3545, closed by Q-GO-42) |
| (b) Copy the source's record into the target | The screens show the remote's verdict | A local repository has no record table and no relay; a verdict of another repository's fetch shown as the target's |
| (c) A local repository relays the database for the versions it copied from a verified remote | The relay through a virtual keeps working | A relay rule per version, and a local repository that sends lookups out |

**Choice:** (a). **Applied in the spec:** R-GO-009, R-GO-014. Its record half is revised by Q-GO-42; its `supported` answers `403`
since [Q-GO-44](#q-go-44--supported-is-refused-with-403-never-404), and the go command checks through the repository or not at all.

### Q-GO-42 · A copy carries the source's verified record, and a virtual's relay counts it

Status: **Decided by the development agent** on 2026-12-14 — selected from the options below; it stands until the owner objects. Built
(package M8-L1). Revises the record half of Q-GO-41, whose option (b) it takes in a narrower form.

Context: under Q-GO-41 a public module promoted into a local member of a virtual counted as private to the relay (Q-GO-35), so a client
without internet and without a `GONOSUMDB` entry failed its check (H-3545, now closed). A `verified` record states that the database's
log proves the version's two `h1:` hashes; the copy's bytes are the source's, so the statement holds for the target as it held for the
source, and the path is in the public log already: a lookup tells the database nothing new.

```mermaid
flowchart LR
  L["lookup m@v through a virtual"] --> H{"a local member holds m?"}
  H -- no --> R["the first relaying remote asks the database"]
  H -- yes --> V{"every live version it holds has a verified<br/>record of the relayed database, by its identity<br/>(Q-GO-23370), with its own hashes?"}
  V -- yes --> R
  V -- no --> P["404: private"]
```

| Option | For | Against |
|---|---|---|
| (a) Keep Q-GO-41: no record, the module private | Nothing changes | H-3545 stays: a promotion breaks the check of every offline client |
| (b) The copy takes the source's `verified` record along (`GomodCopySumRecord`); the relay counts a local member's module as public when every live version it holds is proved by a record of the relayed database with its own hashes (`GomodHoldsUnverified`) (chosen) | Closes H-3545; one row per copied version; a published version, a fork with other bytes or a record of another database still keeps the module private | The target's screens show the record the source's fetch made |
| (c) A local repository relays the database itself | — | A local repository that sends lookups out, against R-GO-014 |

**Choice:** (b). **Applied in the spec:** R-GO-009, R-GO-014. It holds with `local.autoClaim` on, the default, since a copy of a fetched
version claims no name ([Q-REPO-5380](../repositories-and-proxy.md#q-repo-5380--a-copy-of-a-fetched-version-claims-no-name)); before, the
claim kept the relaying remote from the module. Which database a record is of, and which record a copy brings:
[Q-GO-23370](#q-go-23370--a-record-carries-the-identity-of-the-database-that-made-it),
[Q-GO-23371](#q-go-23371--a-copy-brings-a-record-only-of-the-target-versions-own-hashes-and-replaces-the-one-held).

### Q-GO-43 · The setup names the checksum database at the repository

Status: **Decided by the development agent** on 2026-12-15 — selected from the options below; it stands until the owner objects. Built
(package LO-122), by the owner's rule of 2026-12-15 that no client is sent on to a remote outside Quader.

Context: with the default `GOSUMDB` the go command asks the repository `supported` and, on `404`, connects to `sum.golang.org` itself. A
second field of `GOSUMDB` is the URL it reads the database at, in place of that question and of the database's own address [V-doc]
[V-run], so the setup can name the repository. `SetupData` carries no setting of the repository's remotes.

| Option | For | Against |
|---|---|---|
| (a) `go env -w GOSUMDB='sum.golang.org <repo>/sumdb/sum.golang.org'` for every class (chosen) | The go command reads the database at the repository or fails; Go's own database, which the preset's remote relays, needs no key in the line; one template, no new setup data | A remote of another database gets a line naming the wrong one, which fails closed; the guide gives that form |
| (b) The line names the database the repository relays (a new field of `SetupData`, read from the remote or the virtual's first relaying member) | Right for every database | A field of the shared setup data and the API for an expert's setting; a local and the guide name none and fall back to (a) |
| (c) No line; `supported` alone decides (Q-GO-44) | Nothing to write | A go command that hears `403` fails without a way to read the cached answers of a caller who may not fill |

**Choice:** (a). **Applied:** `go.sumdb.configure` of [setup.go](../../../internal/formats/go/setup.go), the guide's configure and
troubleshooting sections. Tests: `TestR_GO_018_TheSnippetsOfEveryClass` (unit, milliseconds, no data); the e2e set `go` sets `GOSUMDB` in
the snippet's form (+0 s).

### Q-GO-44 · `supported` is refused with `403`, never `404`

Status: **Decided by the development agent** on 2026-12-15 — selected from the options below; it stands until the owner objects. Built
(package LO-122), by the owner's rule of 2026-12-15. Revises Q-GO-31's and Q-GO-41's answer of a repository that does not relay.

Context: the go command reads `404` and `410` to `supported` as leave to connect to the database itself, and any other answer as a failed
check [V-doc] [V-run]. A go command without the setup's `GOSUMDB` line (an older setup, a CI image that copied only `GOPROXY`) was sent to
`sum.golang.org` by every repository that did not relay: a local, a remote without a database, a caller who may not fill, a database that
did not answer.

| Option | For | Against |
|---|---|---|
| (a) `403` `go_sumdb_not_relayed` with `Cache-Control: no-store`, the line naming `GOSUMDB` and `GONOSUMDB` (chosen) | Quader's own answer never sends the go command out, whatever it is configured with; a 4xx counts as no server fault; a Bastion keeps no 403 marked no-store | A go command with the default `GOSUMDB` on a repository that relays nothing fails where it used to verify at `sum.golang.org` |
| (b) `501` | "Not implemented" by this repository | A 5xx for a client's setting; a Bastion forward reads it as a neutral text |
| (c) `404`, as before | Unchanged | The go command leaves Quader for the database |

**Choice:** (a). Every other path of a database not relayed stays `404`, which fails the go command that reads the database there. A
caller the repository hides itself from is answered as for every route. **Applied:** `notRelayed` of
[relay.go](../../../internal/formats/go/relay.go); the code in [codes.go](../../../internal/errs/codes.go). Tests:
`TestR_GO_014_TheRelayAnswersOnlyWhatTheRemoteMayAsk` (unit, milliseconds), the kit's content case of a remote that relays none, and
the existing cases of `goremote`, `govirtual` and `golocal` (+0 s).

### Q-GO-45 · A record stands for the plan it was taken under, and a stored version is looked up again

Status: **Decided by the development agent** on 2026-12-15 — selected from the options below; it stands until the owner objects. Built
(package LO-89).

Context: a remote's record of a version (R-GO-012) was written once and never looked up again, so a database set later, a policy changed
to `require` or a module the database learned later left a stored version as first recorded. No hook of the format
contract runs when a repository's settings change; a client's fetch, a virtual's member, and a mirror pass or a probe's download of a file
not stored yet run `BeforeArtifact`.

| Option | For | Against |
|---|---|---|
| (a) The gate reads a record against the remote's current plan: it stands when the remote's database gave it, an absence for `cache.notFoundTtlSeconds`; any other is looked up at the version's next fetch, stored or not, and the answer replaces it (chosen) | No settings hook and no job; every road to a file is covered, however the setting changed; a version nobody fetches costs nothing; a database that learns a module is asked again after the negative period | A stored version is checked only when it is fetched; a stored file the database contradicts is refused at every fetch, each asking the replica's cache of lookups again |
| (b) Drop a remote's records when its `checksumDatabase` or policy changes, so the next fetch looks up | One statement at the change | Needs a new hook of the format contract at the settings' save, which every other writer of the settings would have to call too; a stored file was admitted without a lookup before, so the gate must look stored files up anyway |
| (c) A bounded background re-check of every stored version after a change | Every version is checked without a fetch | A job per change whose cost grows with the cache; it reaches the database for versions nobody reads |

**Choice:** (a). A stored file whose `h1:` (the zip's from the version's row, the `.mod`'s from its bytes) the database contradicts is
refused with `502 upstream_integrity_mismatch`, keeps its record and writes the security event of a contradicted fill through
`RemoteFetcher.IntegrityMismatch` ([ADR-636](../../decisions.md#adr-636--a-format-records-the-integrity-mismatch-of-a-stored-artifact-through-its-remote-fetcher));
a lookup that fails or that the caller may not make leaves a stored
file served, as the plan of its fill admitted it, but under `require`, where the gate and no job holds stored versions to the policy
([Q-GO-5320](#q-go-5320--under-require-the-gate-refuses-a-stored-version-without-a-verified-record)); `require` refuses
an absence whether the version is stored or not. A fill compares with
a record of the remote's database whatever its age, so that a fill that started within an absence's period is not refused at its end.
The remote's database is told by its identity ([Q-GO-23370](#q-go-23370--a-record-carries-the-identity-of-the-database-that-made-it)): after a change of
its key the stored versions are looked up again.
**Applied:** `sumPlan.holds`, `sumPlan.stands`, `sumGate.lookUp` and `storedHash` of [verify.go](../../../internal/formats/go/verify.go);
`GomodPutSumRecord` replaces, `GomodAddSumRecord` writes a fill's `notChecked` where none is
([gomod_sumdb.sql](../../../internal/meta/postgres/queries/gomod_sumdb.sql)). Tests: `TestR_GO_012_TheChecksumDatabasesPolicies` and
`TestR_GO_012_ARecordStandsOnlyForThePlanItWasTakenUnder`, `TestR_GO_012_AStoredFileTheDatabaseContradictsWritesTheSecurityEvent` (unit,
milliseconds), the step of `goremote` that sets a database and `require`
on a remote that stored three versions (integration, about 1 s, most of it the wait for the audit event).

### Q-GO-46 · A remote's zip streams and is checked whole before its last 64 KiB

Status: **Decided by the development agent** on 2026-12-15 — selected from the options below; it stands until the owner objects. Built
(package LO-89).

Context: `InspectFill` read a fetched zip for its rules and its `h1:` before the first byte went out, so a client waited for the whole
fetch of a zip of up to 500 MiB. The engine streams a fill whose hook declares `StreamsFill` and holds its last 64 KiB
until the hook accepted the spooled whole (R-REPO-041, as a Debian package file and a Python wheel do).

| Option | For | Against |
|---|---|---|
| (a) `StreamsFill` for a zip; the hook reads the spooled whole before the withheld tail (chosen) | The check is unchanged; the client's first byte comes with the upstream's; a refused zip never completes, and the waiting requests get the `502` | The leader's client of a refused zip sees a cut answer, not a `502` |
| (b) Hash the zip in stream order from its local headers, sorted at the end | The hash is ready when the body ends | A zip's central directory at its end names its files and a local header may say otherwise, so the rules of R-GO-005 and `modzip.Read`'s verdict need the directory anyway; the spool is written either way |
| (c) Hold every zip, as before | A refusal is always a `502` | A client waits for the whole fetch |

**Choice:** (a). A `.mod` (at most 16 MiB, its own check is the whole file) stays held. **Applied:** `StreamsFill` of
[remote_fill.go](../../../internal/formats/go/remote_fill.go). Tests: `TestR_GO_010_AFillIsStoredAsTheUpstreamSentItOrNotAtAll` (the
declaration), the engine's `TestR_REPO_041_AFillTheFormatInspectsWhileItStreamsKeepsItsTailUntilTheHookAccepts` (unit, bodies of
80 KiB, about 0.01 s), the step of `goremote` with a zip of 96 KiB the database contradicts (integration, about 0.02 s).

### Q-GO-350 · A module zip holds at most 200,000 entries

Status: **Decided by the development agent on 2026-12-25** (package SRF-ENTRIES-2) — selected from the options below; it stands until the
owner objects. Its 16 MiB of names are replaced by 32 MiB, and its table of memory by a lower one (Q-GO-781).

**Built:** `MaxEntries`, `candidates` and `collisions` of [modzip.go](../../../internal/formats/go/modzip/modzip.go), `prefixOf` of
[upload.go](../../../internal/formats/go/upload.go); unit `TestR_GO_005_AModuleOfManyFilesIsRead`,
`TestR_GO_005_NamesCollideAsTheGoCommandSaysTheyDo`, `TestR_GO_005_TheCheckOfTheNamesKeepsNothingPerFolder`,
`TestR_GO_006_AZipOfManyFilesAtAnotherPathIsNamedItsOwn`; integration, a step of `goremote`.

Context: a remote reads every zip it fetches, so the 10,000 entries of Q-GO-24 made a larger module impossible to fetch: the download broke
off before its last 64 KiB (Q-GO-46) and nothing was stored. The go command has no such bound. Of 31 zips read on 2026-12-25, chosen for
their size, 18 hold more [V-live]:

| Module | Entries | Unpacked | Largest entry |
|---|---|---|---|
| hashicorp/go-azure-sdk/resource-manager v0.20261120.1084759 | 166,461 | 383 MB | 0.2 MB |
| sqlc-dev/doubleclick v1.0.0 | 127,449 | 69 MB | 0.4 MB |
| hashicorp/go-azure-sdk v0.20240125.1100331 | 92,121 | 211 MB | 0.2 MB |
| huaweicloud/huaweicloud-sdk-go-v3 v0.1.229 | 56,366 | 106 MB | 0.7 MB |
| aliyun/alibaba-cloud-sdk-go v1.63.107 | 36,180 | 92 MB | 0.4 MB |
| pulumi/pulumi-azure-native/sdk v1.93.0 | 33,086 | 476 MB | 2 MB |
| microsoftgraph/msgraph-beta-sdk-go v0.171.0 | 31,172 | 241 MB | 0.4 MB |
| oracle/oci-go-sdk/v65 v65.124.2 | 26,593 | 144 MB | 1 MB |
| Azure/azure-sdk-for-go v68.0.0+incompatible | 18,327 | 521 MB | 12 MB |
| microsoftgraph/msgraph-sdk-go v1.109.0 | 17,682 | 196 MB | 63 MB |
| DataDog/datadog-api-client-go/v2 v2.69.0 | 14,598 | 94 MB | 12 MB |
| elastic/beats/v7 v7.17.29 | 13,339 | 245 MB | 12 MB |
| coder/coder/v2 v2.34.0-rc.0, a pseudo-version | 12,346 | 187 MB | 10 MB |
| golang.org/toolchain, four zips of go1.25.7 and go1.27.4 | 11,041 to 12,072 | 186 to 230 MB | 21 to 29 MB |
| tetratelabs/wazero v1.12.0 | 10,877 | 43 MB | 2 MB |

| Option | For | Against |
|---|---|---|
| (a) Keep 10,000 | Nothing to build | The modules above cannot be fetched or published |
| (b) 200,000 (chosen) | 1.2 times the most seen. The 16 MiB of names stop a zip earlier when its names average more than 84 bytes; the three largest average 100 to 139 | An entry costs memory beside its name: the figures below |
| (c) The bounds of sizes and names alone | No module is refused for its files | An entry of a short name costs about 400 bytes, which no other bound holds |

**Choice:** (b). The sizes (500 MiB), the ratio, the 16 MiB of names and the 30 seconds stay. Of the modules above all but two are read
within them, the longest in 2.6 s. resource-manager has 23 MB of names and is still refused, by the bound of the names.

An entry costs about 400 bytes in memory, the name besides. The names and the entries are charged to the request's work memory
([Q-ARCH-169330](../architecture.md#q-arch-169330--what-an-archive-reader-keeps-of-the-entries-is-charged-while-it-reads)). The largest heap a read held, measured once on a development machine:

| | doubleclick | 10,000 entries, short names | 10,000 entries, 16 MiB of names | 200,000 entries, short names | 200,000 entries, 16 MiB of names |
|---|---|---|---|---|---|
| Before, the bound lifted | 101 MiB | 6 MiB | 56 MiB | 121 MiB | 154 MiB |
| Now | 77 MiB | 4 MiB | 54 MiB | 78 MiB | 121 MiB |

Comments of 16 MiB besides, the most the reader takes, make it 148 MiB. Writing a published zip anew holds another 42 MiB.

The check for names equal under case folding kept a copy of every folder of every path. It now sorts the files and compares neighbours, and
keeps nothing.

**Applied in the spec:** R-GO-005, [R-ARCH-028](../architecture.md#r-arch-028--resource-limits-for-untrusted-package-content).

### Q-GO-780 · A remote checks a zip as the go command checks one it downloads

Status: **Decided by the development agent on 2026-12-25** (package SRF-ENTRIES-3) — selected from the options below; it stands until the
owner objects.

**Built:** `ReadServed` of [modzip.go](../../../internal/formats/go/modzip/modzip.go), `InspectFill` and `inspectMod` of
[remote_fill.go](../../../internal/formats/go/remote_fill.go); unit `TestR_GO_010_AServedZipIsReadAsTheGoCommandChecksIt`,
`TestR_GO_010_AServedZipIsRefusedWhereAPublishLeavesOut`, `TestR_GO_005_HostileZipsAreRefused`,
`TestR_GO_005_NothingDeflatePacksIsPastTheRatio`, `TestR_GO_010_AFillIsStoredAsTheUpstreamSentItOrNotAtAll`; integration, a step of
`goremote` with the checksum database.

Context: the go command has two sets of rules: `zip.Create` for a zip it writes, which leaves vendored packages out, and `zip.CheckZip` for
one it downloads, which does not ask about them [V-doc]. A remote applied the first, a publish's (Q-GO-23), to what a proxy serves. So it
refused every zip of `golang.org/toolchain`, which holds the standard library's vendored packages: a build whose `go.mod` names a newer
toolchain failed. It refused forks too, whose `go.mod` names the module they were forked from and which a build takes by a `replace` line.
The client's `go.sum` and the checksum database hold the hash of the zip as the proxy serves it, so a remote cannot write one anew.

| Option | For | Against |
|---|---|---|
| (a) One set of rules, a publish's | One reader | The toolchain, forks and renamed modules cannot be fetched |
| (b) A remote checks as `zip.CheckZip` does and hashes every entry as `dirhash.HashZip` does; a publish keeps the rules of `zip.Create` (chosen) | A remote takes what the go command takes, under the hash it verifies | Two rules for one file type |
| (c) An exception for `golang.org/toolchain` | The smallest change | Forks stay refused |

**Choice:** (b). What a remote still refuses, and whether that can meet a zip `zip.CheckZip` takes:

| Refused | Can it meet one? |
|---|---|
| A path outside `<module>@<version>/`, not clean or not valid; two names equal under case folding; a `go.mod` below the root or not spelt so; more than 500 MiB; a `go.mod` or `LICENSE` above 16 MiB | No: these are `zip.CheckZip`'s rules |
| A damaged file, one of another size than declared, a folder's entry with content | No: the go command fails on it when it hashes or unpacks the zip |
| A file declared past 1,032:1 plus 128 KiB | No: deflate packs at most 258 bytes into two bits, which is 1,032:1. The 1,000:1 before refused 20 MiB of zeros |
| More than 200,000 entries, 32 MiB of names, 16 MiB of extra fields and comments; a read of more than 30 seconds | Yes. They bound a replica's memory and time (Q-GO-350, Q-GO-781) |
| A link, an encrypted entry, a folder's entry twice, a name above 4,096 bytes, headers two readers read differently | Only one made by hand: neither `zip.Create` nor Go's release tool, which packs the toolchain, writes them. Quader takes only a zip that every reader reads alike |

A `.mod` is refused above 16 MiB and when it does not parse, where every build fails on it too. Its `module` line is the go command's to
judge, which knows the build's `replace` lines. A `go.mod` in a fetched zip that does not parse leaves the version without the facts of
R-GO-005.

Measured once [V]: of the 3,896 zips in the module cache of a development machine every one is taken, each under the hash the go command
had recorded; 27 were refused before, 20 of the toolchain and 7 of forks or renamed modules. The go command 1.27.5 fetched the toolchain
go1.27.4 and a fork behind a `replace` line through a remote with `require`, and built with that toolchain.

**Applied in the spec:** R-GO-005, R-GO-010, Q-GO-24.

### Q-GO-781 · The names of a module zip's entries may take 32 MiB

Status: **Decided by the development agent on 2026-12-25** (package SRF-ENTRIES-3) — selected from the options below; it stands until the
owner objects.

**Built:** `MaxNameBytes` of [modzip.go](../../../internal/formats/go/modzip/modzip.go), `Limits.NameBytes` of
[limits.go](../../../internal/formats/untrusted/limits.go), `openZip` of [zip.go](../../../internal/formats/untrusted/zip.go); unit
`TestR_GO_005_TheNamesOfAModuleHaveABoundOfTheirOwn`, `TestR_ARCH_028_ZipDeclaredLimits`.

Context: hashicorp/go-azure-sdk/resource-manager v0.20261120.1084759 has 22,983,285 bytes of names in 166,461 entries and was refused by
the 16 MiB every zip reader holds the names to. The reader kept each name three times while it opened a zip, and the comments twice for as
long as it was read. It now keeps a name twice at most, once after the zip is open, and drops the comments and extra fields then.

| Option | For | Against |
|---|---|---|
| (a) Keep 16 MiB | Nothing to build | The module cannot be fetched or published |
| (b) 32 MiB for Go alone (chosen) | 1.46 times the most seen; the memory below | A read of the worst zip keeps 20 MiB more than before |
| (c) 24 MiB | Less memory | 1.09 times the most seen: the module grows with every service of the cloud |

**Choice:** (b). Every other format but Maven ([Q-MVN-27750](maven.md#q-mvn-27750--a-jars-facts-are-read-up-to-200000-entries)) keeps 16 MiB. The largest heap a read held, measured once on a development machine; the comments and
extra fields are 16 MiB, the most the reader takes:

| | resource-manager | doubleclick | 200,000 entries, short names | 16 MiB of names | 16 MiB, and comments | 32 MiB of names | 32 MiB, and comments |
|---|---|---|---|---|---|---|---|
| Before, the bound lifted | 124 MiB | 77 MiB | 84 MiB | 121 MiB | 154 MiB | 161 MiB | 200 MiB |
| Now | 97 MiB | 65 MiB | 73 MiB | 98 MiB | 131 MiB | 128 MiB | 168 MiB |

resource-manager is read in 5.2 s, under the hash the go command computes of it.

**Applied in the spec:** R-GO-005, [R-ARCH-028](../architecture.md#r-arch-028--resource-limits-for-untrusted-package-content).

### Q-GO-860 · A lookup in sum.golang.org needs the signature of both its keys

Status: **Decided by the development agent on 2026-12-25** (package SRI-GOSUMDB-1) — selected from the options below; it stands until the
owner objects.

**Built:** `knownKeys` and `databaseOf` of [settings.go](../../../internal/formats/go/settings.go), `checkFurther` of
[sumdb.go](../../../internal/formats/go/sumdb.go); unit `TestR_GO_012_ALookupNeedsTheSignatureOfEveryKeyOfAKnownName`.

Context: sum.golang.org signs every note with ML-DSA-44 and Ed25519 [V-live], and the go command 1.27.5 takes a record only with both
signatures. Quader checked the Ed25519 one alone, because x/mod could not read the other before v0.44.0. x/mod's client takes one key.

| Option | For | Against |
|---|---|---|
| (a) The client keeps the oldest key; the note of every `/lookup/` answer is opened with each further key before the client sees it (chosen) | As strict as the go command. Every tree head comes out of such an answer, so none is kept that a key did not sign. One tree head per database, and no stored row changes its key | The list of keys follows Go's by hand |
| (b) One client per key, as the go command runs it | The go command's own shape | A second tree head and a second proof per lookup of the same tree, for the same guarantee |
| (c) The Ed25519 key alone, stated as a gap | Nothing to build | Whoever can forge an Ed25519 signature has forged hashes recorded as `Verified` |

**Choice:** (a). There is no fallback to Ed25519 alone: a build whose cryptographic module lacks ML-DSA would read no key of the setting and
answer `502`; Quader has no such build. The relay (R-GO-014) passes the notes on as they come, and the client verifies them.

**Applied in the spec:** R-GO-012.

### Q-GO-1770 · A branch's `.info` and a checksum lookup of what the rules refuse are not sent

Status: **Decided by the development agent on 2026-12-25** (package SRL-SEARCHGUARD-1) — selected from the options below; it stands until
the owner objects.

Context: a non-canonical `.info` (`@v/main.info`) and a lookup in the checksum database are queries, and both left the installation before
the delivery rules were asked: the upstream and the database learned the name of a blocked module.

| Option | For | Against |
|---|---|---|
| **(a) The delivery rules decide the module before the query and, for a lookup, the version too; the answer is their `403` with the reason (chosen)** | The same refusal on every road of the module; an exact name, no stem of a pattern | A module fetched past Quader, by a second proxy in `GOPROXY`, cannot be checked through the relay |
| (b) The search guard's `KeepsAway` in the relay, answered with the `404` of a private module | A few lines | It withholds stems, so a block of `github.com/acme/x-*` refuses a delivered `github.com/acme/x`; its hint to `GONOSUMDB` is wrong for a blocked module |

**Choice:** (a), the rules decide before the query. A claimed module keeps the `404` of a private one (R-GO-014). The lookup Quader makes itself for a file it stores is of a
delivered version, or background work, and is not asked again.

**Applied in the spec:** R-GO-011, R-GO-014; [remote-curation.md](../remote-curation.md) Q-CUR-1350. Code: `remoteQueryInfo` of
[handlers_remote.go](../../../internal/formats/go/handlers_remote.go), `handleSumDB` of [relay.go](../../../internal/formats/go/relay.go).
Tested by `TestR_GO_014_AModuleTheRulesRefuseIsNoQuery`.

### Q-GO-3600 · A Go toolchain is not published, and is copied only with its verified record

Status: **Decided by the development agent on 2026-12-25** (package SRF-TOOLCHAINLOCAL-1) — selected from the options below; it stands
until the owner objects.

Context: a publish of `golang.org/toolchain` answered `201` and stored a zip written anew without its vendored packages (Q-GO-23), which
no go command takes: it checks a toolchain against the checksum database `GOSUMDB` names, also where `GONOSUMDB` leaves another module
unchecked, and refuses it where `GOSUMDB` is `off`; a local repository relays no database (Q-GO-42, Q-GO-44). The failure came later, on
a developer's machine.

| Option | For | Against |
|---|---|---|
| (a) Keep a toolchain's zip byte for byte at a publish | The stored hash is the database's | The go command still cannot check it: a local repository relays no database, and a published version carries no record of one for a virtual's relay (Q-GO-42) |
| (b) As (a), and the relay never counts this path as private | Works behind a virtual with a relaying remote | A second way to what that remote serves itself; an exception in R-GO-014 |
| (c) Keep every published zip byte for byte | One rule | Reverses Q-GO-4 and Q-GO-23, which hold for every other module; for a toolchain no more than (a) |
| **(d) Refuse the publish with the reason and the ways that work; copy a version only with the source's `verified` record of its own two hashes (chosen)** | The answer comes where the question is asked; a local repository holds no toolchain the go command must refuse | A site without the internet gets no toolchain through the go command, by the go command's own rule |

**Choice:** (d), no publish, and no copy without the record.

| Site | Its toolchains |
|---|---|
| Quader reaches the public proxy and its database | through a remote (Q-GO-780), alone or in a virtual |
| The same, with versions of its own choice kept | a copy of a version the remote verified, in a local member beside that remote; the copy claims no name (R-REPO-023), so the remote keeps answering the other versions and the lookups |
| No internet | installed on the machines, `GOTOOLCHAIN=local` |

**Applied in the spec:** R-GO-005, R-GO-006, R-GO-009. Code: `publish` of [upload.go](../../../internal/formats/go/upload.go),
`toolchainProven` of [copy.go](../../../internal/formats/go/copy.go), `Toolchain` of
[modpath.go](../../../internal/formats/go/modpath/modpath.go). Tests: `TestR_GO_006_AToolchainIsNotPublished`,
`TestR_GO_009_AToolchainIsCopiedOnlyWithItsVerifiedRecord` (unit, milliseconds).

### Q-GO-5320 · Under `require` the gate refuses a stored version without a verified record

Status: **Decided by the development agent on 2026-12-26** (package GAP-18b) — selected from the options below; it stands until the owner
objects.

Context: a version stored as `Not checked` before its remote became `require` was still served, to any reader of the repository, when its
lookup could not be made. A change of the settings reaches no hook of the format, and a format has no job (Q-GO-45).

| Option | For | Against |
|---|---|---|
| **(a) The gate refuses such a version; the next request that may fetch has it looked up (chosen)** | `require` holds at Go's addresses from the moment it is saved; one function; with the default `cacheFillAction` of `read` the first download checks and serves it | Where readers may not fill, a stored version stays refused until someone who may asks for it once |
| (b) A job looks up every stored version when the setting changes | The cache turns `Verified` without a request | Needs a hook of the format contract, a job and a pace against the database; costs grow with the cache; the gate must refuse until the job ends all the same |
| (c) A reader who may not fill has it looked up with the system's rights | No reader is refused | Such a reader would cause an upstream request, against R-AUTHZ-008 |
| (d) A mirror pass runs the gate for stored files too | A pass would verify the cache | Changes the host's contract for a remote in mirror mode alone, and (a) is still needed |

**Choice:** (a). Every other option needs it as well, and alone it makes Go's addresses serve only what the database verified. A lookup
that fails refuses for the same reason: `verify-if-available` is the policy for whoever wants a stored version served while the database is
away.

The gate runs on Go's addresses alone; every other route is held to `require` by the serve check
([Q-GO-10790](#q-go-10790--the-formats-serve-check-holds-every-route-to-require)).

**Applied in the spec:** R-GO-012, [R-REPO-041](../repositories-and-proxy.md#r-repo-041--integrity-verification-against-upstream-digests).
Code: `sumGate.lookUp` of [verify.go](../../../internal/formats/go/verify.go). Tested by `TestR_GO_012_TheChecksumDatabasesPolicies` and a
step of `goremote`.

### Q-GO-5321 · A stored version the request may not have checked is `403 populate_not_permitted`

Status: **Decided by the development agent on 2026-12-26** (package GAP-18b) — selected from the options below; it stands until the owner
objects.

| Option | For | Against |
|---|---|---|
| **(a) `403 populate_not_permitted` with the reason and what ends it (chosen)** | The code of a miss the caller may not fill (R-AUTHZ-008): the right to make the remote ask is what is missing. The caller may read the repository, so it reveals nothing | The code's title speaks of the cache; the sentence says the rest |
| (b) `404` | A virtual repository answered it already | False: the version is stored and listed. A go command with a further entry in `GOPROXY` asks there after a `404` |
| (c) `502` | One answer for every version not checked | Calls it the database's failure, which was not asked |

**Choice:** (a). In a virtual repository the member counts as a miss and the walk goes on; when no member serves the version, the member's
refusal is the answer instead of `404`, as a refusal by delivery rules is (R-REPO-019 step 7).

**Applied in the spec:** R-GO-012, [R-REPO-019](../repositories-and-proxy.md#r-repo-019--virtual-resolution-algorithm),
[R-AUTHZ-008](../authorization.md#r-authz-008--remote-repositories-who-may-populate-the-cache). Code: `unverified` of
[verify.go](../../../internal/formats/go/verify.go), `errs.IsHeldBack` of [member.go](../../../internal/errs/member.go). Tested by
`TestR_GO_012_RequireSaysWhyAStoredVersionIsNotServed`, `TestR_REPO_019_NotFoundAndFailure` and the step of `goremote`.

### Q-GO-10790 · The format's serve check holds every route to `require`

Status: **Decided by the development agent on 2026-12-26** (package SRF-GOFILESGATE-1) — selected from the options below; it stands until
the owner objects.

Context: the gate of Q-GO-5320 runs where Go's own addresses fetch. `require` promises a property of the repository, whatever the address.

| Option | For | Against |
|---|---|---|
| **(a) The format's `ServeCheck` (chosen)** | The core asks it before it serves a stored item on any route, so a route added later is covered without knowing Go | A statement more per served `.zip` or `.mod` of a remote |
| (b) Each route asks the Go gate | No statement on Go's addresses | The generic layer would carry one format's rule on every route |
| (c) The item lookup reads the record along | No statement more | The lookup function changes for one format's rule |

**Choice:** (a). One statement by three primary keys (`GomodSumServed`) reads the policy, the database and the private paths from the
repository's settings, the version's record and the stored zip's `h1:`. It keeps no state, so a saved `require` holds on every replica
at once.

| A stored `.zip` or `.mod` of a remote | Statements besides the item lookup | Before |
|---|---|---|
| Go's address, a database set | 2 | 1 |
| Go's address, no database | 1 | 0 |
| Go's address of a virtual repository, a database set | 3, as the walk asks the check too | 1 |
| `/files/` | 1 | 0 |

A Bastion serves the copy it holds until it asks the main installation again
([H-385](../bastion.md#h-385--a-withdrawal-the-feed-does-not-carry-reaches-the-bastion-within-the-artifact-revalidation-period)); that request is
refused.

**Applied in the spec:** R-GO-012. Code: [servecheck.go](../../../internal/formats/go/servecheck.go). Tested by
`TestR_GO_012_RequireServesNoStoredFileWithoutAVerifiedRecord` and a step of `goremote`.

### Q-GO-10791 · A stored file the database has not verified is `403 go_not_verified`

Status: **Decided by the development agent on 2026-12-26** (package SRF-GOFILESGATE-1) — selected from the options below; it stands until
the owner objects.

| Option | For | Against |
|---|---|---|
| **(a) `403` with a code of its own (chosen)** | True on every route; a copy and a deploy by checksum handle a `403` of the source already; the sentence names the database and what ends the refusal | One code more |
| (b) `403 populate_not_permitted`, as Go's addresses answer (Q-GO-5321) | No new code | It speaks of the caller's right to fill, and no such request asks the database here |
| (c) `404` | – | False: the file is stored and listed |
| (d) Look the version up from every route | The file would be served | These routes contact no upstream; Go's addresses do |

**Choice:** (a). The sentence says that a download through the repository's Go address, by a request that may fetch, has the version checked;
without a database it names `go.checksumDatabase` as what is missing.

**Applied in the spec:** R-GO-009, R-GO-012. Code: `notVerified` of [servecheck.go](../../../internal/formats/go/servecheck.go), `CopyCode` of
[openapi.yaml](../../../api/openapi.yaml), `copyRefusals` of
[copy-model.ts](../../../web/src/app/features/repositories/content/copy-model.ts).

### Q-GO-10792 · A lookup verifies every stored file of the version

Status: **Decided by the development agent on 2026-12-26** (package SRF-GOFILESGATE-1) — selected from the options below; it stands until
the owner objects.

Context: the record is the version's, and the gate and the serve check take it for both files.

| Option | For | Against |
|---|---|---|
| **(a) The lookup compares every stored file before it records `verified` (chosen)** | The record says what it is read as; one row read, or the read of a `.mod` of some kilobytes, once per lookup | – |
| (b) Compare at every request | Holds without the record | A read of the object store per download |
| (c) A record per file | Each file speaks for itself | Two records of one line of the log, and a migration |

**Choice:** (a). A stored file that differs refuses the request with `502 upstream_integrity_mismatch` and its security event, and nothing is
recorded. A stored zip whose row's hash is not the record's is looked up again. A stored file whose object is lost counts as not stored: it
is fetched again, and the fill is compared.

**Applied in the spec:** R-GO-012. Code: `sumGate.compare`, `recordedIn` and `storedHash` of
[verify.go](../../../internal/formats/go/verify.go). Tested by `TestR_GO_012_ALookupVerifiesTheVersionAsAWhole` and a step of `goremote`.

### Q-GO-16940 · A copy of a version no checksum database verified is done and says so

Status: **Decided by the development agent on 2026-12-26** (package SRF-GOCOPYLOOKUP-1) — selected from the options below; it stands until
the owner objects.

Context: the copy carries the source's `verified` record, which a virtual's relay reads (Q-GO-42). Where the source had none, the report
said nothing of it.

| Option | For | Against |
|---|---|---|
| **(a) The copy is done and says it at the version (chosen)** | A private module out of a remote without a database is the ordinary copy and keeps working; whoever copies knows | A note can be read past |
| (b) Refuse the version | Nothing unverified becomes a local version | A private module is in no database, ever; `require` refuses already (Q-GO-10791) |
| (c) The relay counts such a version as public | No note needed | The relay would send a lookup of a module nobody proved to be public |
| (d) The manual alone | Nothing to build | Nobody reads it while they copy |

**Choice:** (a). The note, code `go_copied_unverified`:

| The version | Note |
|---|---|
| out of a remote, or a copy of a fetched version, without a `verified` record of its own two hashes in the target after the copy | yes |
| with such a record | no |
| published by a team into the local source | no: it is private by nature |
| refused | no: the refusal says why |

**Applied in the spec:** R-GO-009. Code: `noteUnverified` of [copy.go](../../../internal/formats/go/copy.go).

### Q-GO-16941 · The note stands at the version, and the same copy again brings the record

Status: **Decided by the development agent on 2026-12-26** (package SRF-GOCOPYLOOKUP-1) — selected from the options below; it stands until
the owner objects.

| Option | For | Against |
|---|---|---|
| **(a) A note in `notes` of the version's result (chosen)** | It stands at the version it is about; `done` stays `done` | One field in the API, one line in the dialog |
| (b) A message of level `info` | No new field | `info` names what a copy left out; the copy would read as incomplete |
| (c) A refusal the caller may override | Forces a look | A second step in a flow of one |

**Choice:** (a). The note is no dead end: the same copy again, by who may change the module
([Q-GO-23372](#q-go-23372--a-copy-again-brings-a-record-for-who-may-change-the-module)), reads the source's record, also where the target holds
the version already.

```mermaid
flowchart LR
  A["copy: done, note"] --> B["the remote names a database<br/>that holds the module"]
  B --> C["one download with the go command:<br/>verified at the source"]
  C --> D["the same copy again:<br/>unchanged, the record arrives, no note"]
```

**Applied in the spec:** R-GO-009, [storage.md](../storage.md) R-STOR-019, [api-and-ui.md](../api-and-ui.md) R-UI-013; the seam is
[ADR-926](../../decisions.md#adr-926--a-formats-copier-may-say-a-note-on-a-version-it-takes). Code: `CopySumRecord` of
[store.go](../../../internal/formats/go/store.go).

### Q-GO-17100 · A version not verified is held back, so a virtual repository goes on

Status: **Decided by the development agent on 2026-12-27** (package SRF-FILESWALKON-1) — selected from the options below; it stands until
the owner objects.

Context: on Go's addresses a virtual repository passes a remote whose stored version may not be checked for the caller (Q-GO-5321). On
`/files/` the same state is `403 go_not_verified`, since nothing asks the database there.

| Option | For | Against |
|---|---|---|
| **(a) The refusal carries the mark "held back", which the walk reads (chosen)** | One state, one treatment; the generic layer knows no code of Go, and a later format says the same with the mark | A field of the error that no client sees |
| (b) `go_not_verified` in the list of misses | One line | A format's code in the rule of every format |
| (c) The refusal ends the walk | No code | The two addresses of one virtual repository answer one state differently |

**Choice:** (a). The member that serves the version does so under its own policy. When none does, `go_not_verified` is the answer.

**Applied in the spec:** R-GO-012, [storage.md](../storage.md) Q-STOR-21500. Code: `errs.WithHeldBack`, `errs.IsHeldBack`, `notVerified` of
[servecheck.go](../../../internal/formats/go/servecheck.go). Tested by `TestR_GO_012_RequireServesNoStoredFileWithoutAVerifiedRecord`,
`TestR_REPO_019_AnItemHeldBackIsAnsweredByTheCodeOrTheMark`, `TestR_REPO_019_NotFoundAndFailure` and a step of `goremote`.

### Q-GO-23370 · A record carries the identity of the database that made it

Status: **Decided by the development agent on 2026-12-27** (package SRF-GOCOPYRECORD-1) — selected from the options below; it stands until
the owner objects.

Context: a `verified` record is the statement of one database about the two hashes of a version's files. The record held the database's
name; what makes a database the same one is its keys, by which its tree heads are kept already (H-3388).

| `go.checksumDatabase` | Identity in the record |
|---|---|
| `sum.golang.org`, with or without a mirror's URL | `sum.golang.org` |
| `<name>+<hash>+<key>`, with or without a URL | the whole key |

A key holds a `+` and a known name none, so neither is ever the other. Sentences name a database by its name.

| Option | For | Against |
|---|---|---|
| **(a) The known name, else the whole key (chosen)** | No new column; the records of `sum.golang.org` by its name keep their meaning | A known database's key written out is another database than its name: by name both its keys must have signed (Q-GO-860) |
| (b) The name and the key's eight-digit hash | Short | A part of the key, where the tree heads are kept by the whole one |
| (c) A column with a digest of the keys | One form for all | A migration for what (a) gives |
| (d) The name, and the relay asks its own database again before it counts a record | No record is relied on | The question itself is what the relay decides on |

**Choice:** (a). It is what a remote's plan compares (Q-GO-45) and what a virtual's relay counts (Q-GO-42): the identities of the
databases its active remote members relay under the asked name, ordinarily one, and a version needs a record of each. A record made
under a key's name alone answers for nothing: its remote looks the version up at the next fetch, and a copy is made again.
**Applied in the spec:** R-GO-012, R-GO-014. Code: `databaseOf` of [settings.go](../../../internal/formats/go/settings.go), `relayedBy` of
[relay.go](../../../internal/formats/go/relay.go).

### Q-GO-23371 · A copy brings a record only of the target version's own hashes, and replaces the one held

Status: **Decided by the development agent on 2026-12-27** (package SRF-GOCOPYRECORD-1) — selected from the options below; it stands until
the owner objects.

| Option | For | Against |
|---|---|---|
| **(a) Only a `verified` record with the two hashes of the target's live version, over any record held (chosen)** | A local repository's record is true of its files; the note's remedy, the same copy again, also works over a record of another database | The last copy's source decides which database's record the target holds |
| (b) A held record stays | The first copy decides | A record that proves nothing would keep the right one out |
| (c) Only a record of a database a virtual over the target relays | Nothing unneeded is stored | The members change after the copy, and the copier may not be allowed to know them; the relay makes that comparison at the lookup |

**Choice:** (a), for the first copy and for the copy again. **Applied in the spec:** R-GO-009. Code: `GomodCopySumRecord` of
[gomod_sumdb.sql](../../../internal/meta/postgres/queries/gomod_sumdb.sql).

### Q-GO-23372 · A copy again brings a record for who may change the module

Status: **Decided by the development agent on 2026-12-27** (package SRF-GOCOPYRECORD-1) — selected from the options below; it stands until
the owner objects.

Context: the first copy of a version asks the module's ownership (Q-GO-40). The copy again changes what the version says of itself, which
is its owners' to change (R-AUTHZ-018).

```mermaid
flowchart LR
  A["the same copy again"] --> P{"the source's record proves the<br/>version, and the target lacks it?"}
  P -- no --> U["unchanged"]
  P -- yes --> O{"an owner of the module,<br/>or who manages the target?"}
  O -- yes --> B["unchanged, the record brought"]
  O -- no --> N["unchanged, nothing written;<br/>the note says who brings it"]
```

| Option | For | Against |
|---|---|---|
| **(a) `unchanged`, nothing written, the note says who brings the record (chosen)** | The version is in the target and nothing was taken from it | Without a note, where the target holds another database's record |
| (b) `refused` with `package_owned_by_other_owner` | The code of the first copy | Reads as a failed copy of a version the target holds |
| (c) No question | Nothing to build | A module's state would not be its owners' alone |

**Choice:** (a), asked as a change that publishes and claims nothing. A target with `packageOwnership` `off` asks nothing. The note has a
code of its own, `go_copied_unverified_not_owner`, so the dialog's sentence names who helps instead of a download. **Applied in the
spec:** R-GO-009. Code: `bringRecord` of [copy.go](../../../internal/formats/go/copy.go).

### Q-GO-23373 · The note asks for any database's record, the relay for its own

Status: **Decided by the development agent on 2026-12-27** (package SRF-GOCOPYRECORD-1) — selected from the options below; it stands until
the owner objects.

| Option | For | Against |
|---|---|---|
| **(a) Both ask for a `verified` record of the version's own two hashes; the relay adds the database it relays (chosen)** | "No checksum database has verified it" is true as it reads | A record of another database than the one a virtual relays leaves the module private there without a note; the manual says it |
| (b) The note asks the databases of the virtuals over the target | It would say that too | Sentences about repositories the caller may not see; which database a client's `GOSUMDB` names the copy does not know |

**Choice:** (a). Code: `proves` of [copy.go](../../../internal/formats/go/copy.go), `GomodHoldsUnverified`; the step of `govirtual` holds the
two to the same cases.

### Q-GO-34070 · The answer of a publish names three of the folders it left out

Status: **Decided by the development agent on 2026-12-31** (package SRF-GOPUBLISHLINE-1) — selected from the options below; it stands until
the owner objects. **Built:** `outcome.line` of [upload.go](../../../internal/formats/go/upload.go).

Context: a module may hold hundreds of vendored packages and nested modules. The answer is one line a person or a pipeline's log reads
(R-GO-006).

| Option | For | Against |
|---|---|---|
| **(a) The first three in byte order, the others counted (chosen)** | One short line that still says what kind of folder is left out | The rest is not in the answer |
| (b) Every folder | Complete | Kilobytes in one line |
| (c) The number alone | Shortest | Does not say whether a folder is missed that the publisher meant to send |

**Choice:** (a). The event `package.published` keeps every name. **Applied in the spec:** R-GO-006.

### Q-GO-36600 · The setting of a checksum database holds 2,600 characters

Status: **Decided by the development agent on 2027-01-01** (package SRF-GOSUMLONGKEY-1) — selected from the options below; it stands until
the owner objects.

Context: a database Quader does not know is named by its whole key (R-GO-012), and that key is the database's identity in every record and
the key of its tree head ([Q-GO-23370](#q-go-23370--a-record-carries-the-identity-of-the-database-that-made-it)). The `note` package reads
Ed25519 and ML-DSA-44 keys: the first takes 44 characters in base64, the second 1,752, before the name, the hash and an address.

| Option | For | Against |
|---|---|---|
| **(a) 2,600 characters for the whole setting, 2,600 bytes for an identity in the tables (chosen)** | Every key `note` reads, with an address of several hundred characters; below the 2,704 bytes an entry of an index may have, also where the key does not compress | A key of a longer algorithm needs another bound |
| (b) 4,096 characters | More room | A setting the schema takes and the table's key cannot hold |
| (c) A digest of the key as the identity | Any length | Refused by Q-GO-23370 (c): a second form of an identity |

**Choice:** (a). A key whose name has letters of more than one byte each, and which is longer than 2,600 bytes for that, names no database.
**Applied in the spec:** R-GO-012. Code: [settings.schema.json](../../../internal/formats/go/settings.schema.json), `databaseOf` of
[settings.go](../../../internal/formats/go/settings.go), migration
[00424](../../../internal/meta/postgres/migrations/00424_sumdb_key_bound.sql).

### Q-GO-36620 · A version's details name the checksum database, and never its key

Status: **Decided by the development agent on 2027-01-01** (package SRF-GOSUMPAGE-1) — selected from the options below; it stands until
the owner objects.

Context: a remote's managers choose the checksum database, and a copy carries its record into a local repository. What **Verified** is
worth is the database's word, so the reader of the page needs to know whose it is.

| Option | For | Against |
|---|---|---|
| **(a) The member `checksumDatabase` is an object of the state and the database's name (chosen)** | One member, one sentence on the page: `Verified by sum.golang.org` | Two databases of one name read the same |
| (b) The identity of the record, a key where the database is named by one | Tells two keys of one name apart | A key names nothing to a reader (R-UI-283) |
| (c) A second member beside the state | The state stays a text | Two members that say one thing together |

**Choice:** (a). A version that is not checked names no database. **Applied in the spec:** R-GO-012, R-GO-019. Code: `sumView` of
[view.go](../../../internal/formats/go/view.go), `checksumRecord` of [go-facts.ts](../../../web/src/app/views/packages/go-facts.ts).

## What this does not cover

### H-3380 · A module the checksum database lacks is stored unverified

Component: the remote's fill (R-GO-012). Subject: a module of a remote whose policy is `verify-if-available` that the database answers
`404` or `410` for. Live since GO-5. The zip is stored as the upstream sent it and marked; a client that checks the database
fails on it, one with the path in `GONOSUMDB` takes it. What makes it real: an upstream that serves a module the public log does not know,
which is a private module of a proxy the remote was pointed at.

### H-3381 · Modules that live only in version control reach Quader only by a publish

Component: the remote class (R-GO-010). Subject: a team's modules in GitLab or GitHub. Live with the format. A team that does not publish
its tagged versions to a local repository sets `GOPRIVATE` or `,direct`, and those modules go past Quader's rules, scans and cache. What
makes it real: a team that keeps its modules in its forge and adds no publish job to its pipeline (the owner chose the publish, Q-GO-9).

### H-3382 · Local modules are in no checksum database

Component: the local class (R-GO-006). Subject: the first fetch of a local module by a client. Live. With the path in `GONOSUMDB` the client
trusts the first answer and `go.sum` only pins it from then on. What makes it real: a publish by a caller who should not publish; R-GO-007
keeps a published version from changing, and FULL.md's block F parks a checksum database for hosted modules.

### H-3383 · A module path no claim covers is merged from every member, and probed upstream

Component: the virtual merge (R-GO-015). Subject: an internal module path without a claim, because it was deleted or `autoClaim` is off,
and the go command's prefix probes of internal paths. Live since GO-8. A public module of the same path adds its versions, and a
probe of `git.example.com/acme/lib/sub` reaches the remote members' upstream, which learns the path. What makes it real: a virtual over a
local and a remote of proxy.golang.org; a manual claim of the organization's prefix (`git.example.com/**`) closes both.

### H-3385 · A go command fails while Quader cannot reach the database

Component: the relay (R-GO-014). Subject: every go command that checks a module new to its `go.sum`: since LO-122 none falls back to a
direct connection, as the setup's `GOSUMDB` names the repository (Q-GO-43) and a `supported` Quader cannot answer `200` is `403`
(Q-GO-44); before, a client whose `supported` was answered `200`. Every such module fails verification while the database is unreachable
or the repository relays none; nothing of the relay is stored. What makes it real: the installation's egress to sum.golang.org blocked
or the database down during a build, a remote without `checksumDatabase` (H-3386), a local repository alone as `GOPROXY`. What would
narrow it: Quader keeping, for each version it verified, the database's record and its proof under one stored head. Until then a site
without the Internet names its modules in `GONOSUMDB` and installs the toolchain itself (`GOTOOLCHAIN=local`); a build whose `go.sum` is
complete asks nothing.

### H-3386 · A remote of another upstream checks nothing until its database is set

Component: the remote's settings (R-GO-012, Q-GO-13). Subject: a remote of a public mirror other than the preset. Live since GO-5. Its
modules are stored as `Not checked`. What makes it real: a remote of goproxy.io or of another Quader without `checksumDatabase`;
setting it closes the gap per remote, and the next fetch of each stored version looks it up (Q-GO-45).

### H-3388 · A tree head of the database kept per installation, not per remote

Component: the remote's check (R-GO-012). Subject: the newest verified tree head, one row per database. Live since GO-5. Two
remotes of the same database share it, so a remote whose path to the database is another mirror is held to the same log; a mirror that
serves an older but consistent tree passes. What makes it real: two remotes reading one database through two mirrors, one of them stale.

### H-5117 · A `.mod` is compared when it is stored and at a lookup, not when it is served

Component: the remote's lookup and serve check (R-GO-012, Q-GO-10792). Subject: a `.mod` whose fill ran while the remote's settings changed,
or whose object could not be read during the version's lookup and came back later. Live since GO-5. The record of the version then speaks for
a `.mod` it was not compared with; the zip is held to the record's hash at every request. What makes it real: a change of the policy or the
database while a download of that version runs, or a repaired object store. Deleting the version closes it: the next download is compared.
